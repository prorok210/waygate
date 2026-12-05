package tunnel

import (
	"context"
	"net"
	"sync"
	"time"
)

// SessionInfo is an immutable snapshot of an active reverse-tunnel session for a node.
type SessionInfo struct {
	NodeID      int64
	AgentID     string
	Connected   bool
	Transport   string // "mtls" | "wss"
	RemoteAddr  string
	ConnectedAt time.Time
	UptimeSec   int64
}

type sessionEntry struct {
	token       uint64
	nodeID      int64
	agentID     string
	transport   string
	remoteAddr  string
	connectedAt time.Time
	session     *Session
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
	now := r.clock().UTC()

	r.mu.Lock()
	r.nextToken++
	token := r.nextToken
	prev := r.sessions[nodeID]
	entry := &sessionEntry{
		token:       token,
		nodeID:      nodeID,
		agentID:     agentID,
		transport:   transport,
		remoteAddr:  remoteAddr,
		connectedAt: now,
		session:     sess,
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
	if r == nil {
		return
	}
	r.mu.Lock()
	cur := r.sessions[nodeID]
	if cur != nil {
		delete(r.sessions, nodeID)
	}
	r.mu.Unlock()

	if cur != nil && cur.session != nil {
		_ = cur.session.Close()
		if r.onChange != nil {
			r.onChange(nodeID, false, SessionInfo{
				NodeID:    nodeID,
				AgentID:   cur.agentID,
				Connected: false,
			})
		}
	}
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
		NodeID:      e.nodeID,
		AgentID:     e.agentID,
		Connected:   true,
		Transport:   e.transport,
		RemoteAddr:  e.remoteAddr,
		ConnectedAt: e.connectedAt,
		UptimeSec:   uptime,
	}
}
