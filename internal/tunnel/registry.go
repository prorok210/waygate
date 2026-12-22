package tunnel

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// SessionInfo is an immutable snapshot of an active reverse-tunnel session for a node.
type SessionInfo struct {
	NodeID            int64
	AgentID           string
	Connected         bool
	Transport         string // "mtls" | "wss"
	RemoteAddr        string
	PeerCertSerial    string
	PeerCertExpiresAt time.Time
	ConnectedAt       time.Time
	UptimeSec         int64
}

type sessionEntry struct {
	token             uint64
	nodeID            int64
	agentID           string
	transport         string
	remoteAddr        string
	peerCertSerial    string
	peerCertExpiresAt time.Time
	connectedAt       time.Time
	session           *Session
}

func normalizePeerCertSerial(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, ":", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.TrimPrefix(cleaned, "0x")
	return strings.TrimLeft(cleaned, "0")
}

// OnChangeFunc is invoked asynchronously (outside Registry locks) whenever a node's
// reverse-tunnel session connects, is replaced, or disconnects.
type OnChangeFunc func(nodeID int64, connected bool, info SessionInfo)

// Registry manages active reverse-tunnel yamux sessions indexed by node_id.
// Reconnecting agents atomically replace stale sessions without races using monotonic
// session tokens so closing an old session can never evict its replacement.
type Registry struct {
	clock    func() time.Time
	onChange OnChangeFunc

	mu        sync.RWMutex
	nextToken uint64
	sessions  map[int64]*sessionEntry
}

// NewRegistry creates an empty reverse-tunnel session registry.
func NewRegistry(clock func() time.Time, onChange OnChangeFunc) *Registry {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &Registry{
		clock:    clock,
		onChange: onChange,
		sessions: make(map[int64]*sessionEntry),
	}
}

// Register stores sess as the active tunnel for nodeID, atomically replacing and
// closing any prior session for the same node. The returned token must be passed to
// Unregister when this specific session exits.
func (r *Registry) Register(nodeID int64, agentID, transport, remoteAddr string, sess *Session) uint64 {
	return r.RegisterWithSerial(nodeID, agentID, transport, remoteAddr, "", sess)
}

// RegisterWithSerial stores sess as the active tunnel for nodeID along with its
// normalized lowercase hex peer certificate serial number, atomically replacing and
// closing any prior session for the same node.
func (r *Registry) RegisterWithSerial(nodeID int64, agentID, transport, remoteAddr, peerCertSerial string, sess *Session) uint64 {
	return r.RegisterWithCertInfo(nodeID, agentID, transport, remoteAddr, peerCertSerial, time.Time{}, sess)
}

// RegisterWithCertInfo stores sess as the active tunnel for nodeID along with its
// normalized lowercase hex peer certificate serial and expiry timestamp, atomically
// replacing and closing any prior session for the same node.
func (r *Registry) RegisterWithCertInfo(nodeID int64, agentID, transport, remoteAddr, peerCertSerial string, peerCertExpiresAt time.Time, sess *Session) uint64 {
	now := r.clock().UTC()
	normSerial := normalizePeerCertSerial(peerCertSerial)
	if !peerCertExpiresAt.IsZero() {
		peerCertExpiresAt = peerCertExpiresAt.UTC()
	}

	r.mu.Lock()
	r.nextToken++
	token := r.nextToken
	prev := r.sessions[nodeID]
	entry := &sessionEntry{
		token:             token,
		nodeID:            nodeID,
		agentID:           agentID,
		transport:         transport,
		remoteAddr:        remoteAddr,
		peerCertSerial:    normSerial,
		peerCertExpiresAt: peerCertExpiresAt,
		connectedAt:       now,
		session:           sess,
	}
	r.sessions[nodeID] = entry
	r.mu.Unlock()

	if prev != nil && prev.session != nil && prev.session != sess {
		_ = prev.session.Close()
	}

	if r.onChange != nil {
		r.onChange(nodeID, true, r.entryToInfo(entry, now))
	}
	return token
}

// Unregister removes the active session for nodeID only if its token matches,
// preventing a dying stale session from racing and removing a newly reconnected one.
func (r *Registry) Unregister(nodeID int64, token uint64) bool {
	now := r.clock().UTC()

	r.mu.Lock()
	cur := r.sessions[nodeID]
	if cur == nil || cur.token != token {
		r.mu.Unlock()
		return false
	}
	delete(r.sessions, nodeID)
	r.mu.Unlock()

	if cur.session != nil {
		_ = cur.session.Close()
	}
	if r.onChange != nil {
		r.onChange(nodeID, false, SessionInfo{
			NodeID:    nodeID,
			AgentID:   cur.agentID,
			Connected: false,
		})
	}
	_ = now
	return true
}

// DialContext opens a multiplexed stream to nodeID over its active reverse tunnel.
func (r *Registry) DialContext(ctx context.Context, nodeID int64) (net.Conn, error) {
	if r == nil {
		return nil, ErrNodeTunnelOffline
	}
	r.mu.RLock()
	cur := r.sessions[nodeID]
	r.mu.RUnlock()
	if cur == nil || cur.session == nil || cur.session.IsClosed() {
		return nil, ErrNodeTunnelOffline
	}
	return cur.session.DialContext(ctx)
}

// GetSessionInfo returns a snapshot of the active session for nodeID.
func (r *Registry) GetSessionInfo(nodeID int64) (SessionInfo, bool) {
	if r == nil {
		return SessionInfo{}, false
	}
	r.mu.RLock()
	cur := r.sessions[nodeID]
	r.mu.RUnlock()
	if cur == nil || cur.session == nil || cur.session.IsClosed() {
		return SessionInfo{}, false
	}
	return r.entryToInfo(cur, r.clock().UTC()), true
}

// ListSessions returns snapshots of all currently connected reverse-tunnel sessions.
func (r *Registry) ListSessions() map[int64]SessionInfo {
	if r == nil {
		return nil
	}
	now := r.clock().UTC()
	r.mu.RLock()
	out := make(map[int64]SessionInfo, len(r.sessions))
	for id, cur := range r.sessions {
		if cur != nil && cur.session != nil && !cur.session.IsClosed() {
			out[id] = r.entryToInfo(cur, now)
		}
	}
	r.mu.RUnlock()
	return out
}

// CloseNode immediately disconnects and removes any active tunnel for nodeID
// (e.g., when a node is deleted from the cluster).
func (r *Registry) CloseNode(nodeID int64) {
	_ = r.CloseNodeOrSerial(nodeID, "")
}

// CloseByCertSerial immediately disconnects and removes every active reverse-tunnel
// session authenticated with the given certificate serial number (lowercase hex).
func (r *Registry) CloseByCertSerial(serialHex string) int {
	norm := normalizePeerCertSerial(serialHex)
	if norm == "" {
		return 0
	}
	return r.CloseNodeOrSerial(0, norm)
}

// CloseNodeOrSerial immediately disconnects and removes every active reverse-tunnel
// session matching nodeID (when > 0) or peerCertSerial (when non-empty).
// Returns the number of closed sessions.
func (r *Registry) CloseNodeOrSerial(nodeID int64, serialHex string) int {
	if r == nil {
		return 0
	}
	norm := normalizePeerCertSerial(serialHex)
	if nodeID <= 0 && norm == "" {
		return 0
	}

	var matched []*sessionEntry
	r.mu.Lock()
	for id, cur := range r.sessions {
		if cur == nil {
			continue
		}
		if (nodeID > 0 && id == nodeID) || (norm != "" && cur.peerCertSerial == norm) {
			matched = append(matched, cur)
			delete(r.sessions, id)
		}
	}
	r.mu.Unlock()

	closed := 0
	for _, cur := range matched {
		if cur.session != nil {
			_ = cur.session.Close()
			closed++
			if r.onChange != nil {
				r.onChange(cur.nodeID, false, SessionInfo{
					NodeID:    cur.nodeID,
					AgentID:   cur.agentID,
					Connected: false,
				})
			}
		}
	}
	return closed
}

// CloseAll terminates every active reverse-tunnel session (used on waygated shutdown).
func (r *Registry) CloseAll() {
	if r == nil {
		return
	}
	r.mu.Lock()
	entries := make([]*sessionEntry, 0, len(r.sessions))
	for id, cur := range r.sessions {
		entries = append(entries, cur)
		delete(r.sessions, id)
	}
	r.mu.Unlock()

	for _, cur := range entries {
		if cur != nil && cur.session != nil {
			_ = cur.session.Close()
		}
	}
}

func (r *Registry) entryToInfo(e *sessionEntry, now time.Time) SessionInfo {
	uptime := int64(now.Sub(e.connectedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	return SessionInfo{
		NodeID:            e.nodeID,
		AgentID:           e.agentID,
		Connected:         true,
		Transport:         e.transport,
		RemoteAddr:        e.remoteAddr,
		PeerCertSerial:    e.peerCertSerial,
		PeerCertExpiresAt: e.peerCertExpiresAt,
		ConnectedAt:       e.connectedAt,
		UptimeSec:         uptime,
	}
}
