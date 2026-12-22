package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/redact"
)

const (
	// DefaultSSEMaxClients caps concurrent active SSE connections on the Admin listener.
	DefaultSSEMaxClients = 64
	// DefaultSSEMaxClientsPerSession caps concurrent SSE tabs per authenticated session.
	DefaultSSEMaxClientsPerSession = 8
	// DefaultSSEMaxClientsPerAdmin caps concurrent SSE connections per admin account.
	DefaultSSEMaxClientsPerAdmin = 24
	// DefaultSSEClientBuffer bounds queued frames per SSE subscriber before eviction.
	DefaultSSEClientBuffer = 32
	// DefaultSSEHeartbeatInterval controls periodic SSE keepalive comment cadence.
	DefaultSSEHeartbeatInterval = 25 * time.Second
	// DefaultSSEFrameWriteTimeout bounds a single SSE frame write and flush so stalled TCP readers exit promptly.
	DefaultSSEFrameWriteTimeout = 2 * time.Second
	// DefaultSSERetryMS is advertised to browsers via the initial SSE retry directive.
	DefaultSSERetryMS = 3000
	// DefaultSSERetryAfterSec is returned in Retry-After when the SSE client cap is reached.
	DefaultSSERetryAfterSec = 5

	// SSEEventMetricTick is the event name for periodic metrics ticks.
	SSEEventMetricTick = "metric_tick"
	// SSEEventNodeStatus is the event name for node status transitions.
	SSEEventNodeStatus = "node_status"
	// SSEEventAlertTransition is the event name for alert rule and webhook transitions.
	SSEEventAlertTransition = "alert_transition"
	// SSEEventMirrorsUpdated is the event name emitted when managed subscription mirrors change.
	SSEEventMirrorsUpdated = "mirrors.updated"
	// SSEEventNodeTLSCertsUpdated is the event name emitted when managed node TLS certificates change.
	SSEEventNodeTLSCertsUpdated = "node_tls_certs.updated"
	// SSEEventClusterPending is the event name emitted when cluster pending-apply state changes.
	SSEEventClusterPending = "cluster_pending"
	// SSEEventSessionExpired is emitted immediately before closing a revoked or expired SSE stream.
	SSEEventSessionExpired = "session_expired"

	defaultSanitizedSSERunes = 256
)

var (
	// ErrSSETooManyClients indicates the bounded active SSE subscriber cap has been reached.
	ErrSSETooManyClients = errors.New("server: too many active SSE clients")
	// ErrSSEHubClosed indicates the SSE hub has been closed for shutdown.
	ErrSSEHubClosed = errors.New("server: SSE hub closed")
)

// SSEHubConfig configures the thread-safe SSE broadcaster.
type SSEHubConfig struct {
	MaxClients           int
	MaxClientsPerSession int
	MaxClientsPerAdmin   int
	ClientBuffer         int
	HeartbeatInterval    time.Duration
	FrameWriteTimeout    time.Duration
	RetryMS              int
	Now                  func() time.Time
}

// SSEClientMeta binds an SSE stream to its authenticated admin session and expiry.
type SSEClientMeta struct {
	AdminID   int64
	SessionID int64
	ExpiresAt time.Time
}

// SSEClient represents a single subscribed SSE stream consumer.
type SSEClient struct {
	adminID   int64
	sessionID int64
	expiresAt time.Time

	ch        chan []byte
	evictOnce sync.Once
	evicted   chan struct{}

	reasonMu         sync.Mutex
	disconnectReason string
}

// Events returns the read-only channel of framed SSE payloads for this subscriber.
func (c *SSEClient) Events() <-chan []byte {
	if c == nil {
		return nil
	}
	return c.ch
}

// ExpiresAt returns the bound session expiration timestamp (zero if unbounded).
func (c *SSEClient) ExpiresAt() time.Time {
	if c == nil {
		return time.Time{}
	}
	return c.expiresAt
}

// DisconnectReason returns the non-empty termination reason if evicted by an explicit session/admin revocation.
func (c *SSEClient) DisconnectReason() string {
	if c == nil {
		return ""
	}
	c.reasonMu.Lock()
	r := c.disconnectReason
	c.reasonMu.Unlock()
	return r
}

func (c *SSEClient) evict() {
	c.evictWithReason("")
}

func (c *SSEClient) evictWithReason(reason string) {
	if c == nil {
		return
	}
	c.evictOnce.Do(func() {
		if reason != "" {
			c.reasonMu.Lock()
			c.disconnectReason = reason
			c.reasonMu.Unlock()
		}
		close(c.evicted)
	})
}

// SSEHub manages bounded, non-blocking fan-out of Server-Sent Events to Admin clients.
type SSEHub struct {
	maxClients           int
	maxClientsPerSession int
	maxClientsPerAdmin   int
	clientBuffer         int
	heartbeatInterval    time.Duration
	frameWriteTimeout    time.Duration
	retryMS              int
	now                  func() time.Time

	mu        sync.Mutex
	clients   map[*SSEClient]struct{}
	closed    bool
	closeOnce sync.Once
	done      chan struct{}
}

// NewSSEHub constructs an SSEHub with safe normalized defaults.
func NewSSEHub(cfg SSEHubConfig) *SSEHub {
	if cfg.MaxClients <= 0 {
		cfg.MaxClients = DefaultSSEMaxClients
	}
	if cfg.MaxClientsPerSession <= 0 {
		cfg.MaxClientsPerSession = DefaultSSEMaxClientsPerSession
	}
	if cfg.MaxClientsPerAdmin <= 0 {
		cfg.MaxClientsPerAdmin = DefaultSSEMaxClientsPerAdmin
	}
	if cfg.ClientBuffer <= 0 {
		cfg.ClientBuffer = DefaultSSEClientBuffer
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = DefaultSSEHeartbeatInterval
	}
	if cfg.FrameWriteTimeout <= 0 {
		cfg.FrameWriteTimeout = DefaultSSEFrameWriteTimeout
	}
	if cfg.RetryMS <= 0 {
		cfg.RetryMS = DefaultSSERetryMS
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &SSEHub{
		maxClients:           cfg.MaxClients,
		maxClientsPerSession: cfg.MaxClientsPerSession,
		maxClientsPerAdmin:   cfg.MaxClientsPerAdmin,
		clientBuffer:         cfg.ClientBuffer,
		heartbeatInterval:    cfg.HeartbeatInterval,
		frameWriteTimeout:    cfg.FrameWriteTimeout,
		retryMS:              cfg.RetryMS,
		now:                  nowFn,
		clients:              make(map[*SSEClient]struct{}),
		done:                 make(chan struct{}),
	}
}

// Subscribe registers a new unbound SSE client (primarily for direct hub unit tests).
func (h *SSEHub) Subscribe() (*SSEClient, error) {
	return h.SubscribeWithMeta(SSEClientMeta{})
}

// SubscribeWithMeta registers a new SSE client bound to an admin session while enforcing
// global, per-admin, and per-session connection caps.
func (h *SSEHub) SubscribeWithMeta(meta SSEClientMeta) (*SSEClient, error) {
	if h == nil {
		return nil, ErrSSEHubClosed
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrSSEHubClosed
	}
	if !h.withinClientLimitsLocked(meta) {
		return nil, ErrSSETooManyClients
	}
	exp := time.Time{}
	if !meta.ExpiresAt.IsZero() {
		exp = meta.ExpiresAt.UTC()
	}
	c := &SSEClient{
		adminID:   meta.AdminID,
		sessionID: meta.SessionID,
		expiresAt: exp,
		ch:        make(chan []byte, h.clientBuffer),
		evicted:   make(chan struct{}),
	}
	h.clients[c] = struct{}{}
	return c, nil
}

func (h *SSEHub) withinClientLimitsLocked(meta SSEClientMeta) bool {
	if len(h.clients) >= h.maxClients {
		return false
	}
	if meta.AdminID <= 0 && meta.SessionID <= 0 {
		return true
	}
	var adminCount, sessionCount int
	for existing := range h.clients {
		if meta.AdminID > 0 && existing.adminID == meta.AdminID {
			adminCount++
		}
		if meta.SessionID > 0 && existing.sessionID == meta.SessionID {
			sessionCount++
		}
	}
	if meta.SessionID > 0 && sessionCount >= h.maxClientsPerSession {
		return false
	}
	return meta.AdminID <= 0 || adminCount < h.maxClientsPerAdmin
}

// DisconnectSession immediately disconnects all active SSE streams bound to sessionID.
func (h *SSEHub) DisconnectSession(sessionID int64, reason string) int {
	if h == nil || sessionID <= 0 {
		return 0
	}
	return h.disconnectMatching(reason, func(c *SSEClient) bool {
		return c.sessionID == sessionID
	})
}

// DisconnectAdmin immediately disconnects all active SSE streams belonging to adminID.
func (h *SSEHub) DisconnectAdmin(adminID int64, reason string) int {
	if h == nil || adminID <= 0 {
		return 0
	}
	return h.disconnectMatching(reason, func(c *SSEClient) bool {
		return c.adminID == adminID
	})
}

// DisconnectOtherSessions immediately disconnects all active SSE streams for adminID
// except those bound to keepSessionID.
func (h *SSEHub) DisconnectOtherSessions(adminID, keepSessionID int64, reason string) int {
	if h == nil || adminID <= 0 {
		return 0
	}
	return h.disconnectMatching(reason, func(c *SSEClient) bool {
		return c.adminID == adminID && c.sessionID != keepSessionID
	})
}

func (h *SSEHub) disconnectMatching(reason string, match func(*SSEClient) bool) int {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "session_revoked"
	}
	h.mu.Lock()
	var victims []*SSEClient
	for c := range h.clients {
		if match(c) {
			delete(h.clients, c)
			victims = append(victims, c)
		}
	}
	h.mu.Unlock()

	for _, c := range victims {
		c.evictWithReason(cleanReason)
	}
	return len(victims)
}

// Unsubscribe removes a client from the hub without closing its channel,
// preventing send-on-closed-channel races during concurrent broadcasts.
func (h *SSEHub) Unsubscribe(c *SSEClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

// ClientCount returns the number of currently active SSE subscribers.
func (h *SSEHub) ClientCount() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	count := len(h.clients)
	h.mu.Unlock()
	return count
}

// Done is closed when Close() is invoked on the hub.
func (h *SSEHub) Done() <-chan struct{} {
	if h == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return h.done
}

// HeartbeatInterval returns the configured keepalive comment interval.
func (h *SSEHub) HeartbeatInterval() time.Duration {
	if h == nil || h.heartbeatInterval <= 0 {
		return DefaultSSEHeartbeatInterval
	}
	return h.heartbeatInterval
}

// FrameWriteTimeout returns the bounded per-frame write/flush deadline for SSE streams.
func (h *SSEHub) FrameWriteTimeout() time.Duration {
	if h == nil || h.frameWriteTimeout <= 0 {
		return DefaultSSEFrameWriteTimeout
	}
	return h.frameWriteTimeout
}

// RetryMS returns the configured browser reconnect delay in milliseconds.
func (h *SSEHub) RetryMS() int {
	if h == nil || h.retryMS <= 0 {
		return DefaultSSERetryMS
	}
	return h.retryMS
}

// Close marks the hub closed, clears all tracked subscribers, and signals active streams to exit.
func (h *SSEHub) Close() {
	if h == nil {
		return
	}
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		clear(h.clients)
		h.mu.Unlock()
		close(h.done)
	})
}

// Publish marshals payload once and performs a non-blocking broadcast to all connected subscribers.
// Slow clients whose buffers are full are evicted immediately without blocking publishers or peers.
func (h *SSEHub) Publish(eventName string, payload any) {
	if h == nil {
		return
	}
	cleanName := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(eventName))
	if cleanName == "" {
		return
	}

	h.mu.Lock()
	if h.closed || len(h.clients) == 0 {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return
	}
	jsonBytes := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", cleanName, jsonBytes))

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	for c := range h.clients {
		select {
		case c.ch <- frame:
		default:
			delete(h.clients, c)
			c.evict()
		}
	}
	h.mu.Unlock()
}

// PublishMetricTick emits a sanitized metric_tick event.
func (h *SSEHub) PublishMetricTick(ev SSEMetricTickEvent) {
	if ev.Nodes == nil {
		ev.Nodes = []NodeMetricSummaryDTO{}
	} else {
		nodes := make([]NodeMetricSummaryDTO, len(ev.Nodes))
		for i, n := range ev.Nodes {
			n.Name = SanitizeSSEText(n.Name, defaultSanitizedSSERunes)
			n.CPUPct = FiniteOrZero(n.CPUPct)
			n.DiskUsedPct = FiniteOrZero(n.DiskUsedPct)
			n.Load1 = FiniteOrZero(n.Load1)
			n.LastXrayVersion = SanitizeSSEText(n.LastXrayVersion, defaultSanitizedSSERunes)
			n.LastError = SanitizeSSEText(n.LastError, defaultSanitizedSSERunes)
			nodes[i] = n
		}
		ev.Nodes = nodes
	}
	h.Publish(SSEEventMetricTick, ev)
}

// SSEMirrorsUpdatedEvent is emitted on SSE event "mirrors.updated" whenever managed mirrors change state.
type SSEMirrorsUpdatedEvent struct {
	Timestamp int64 `json:"timestamp"`
}

// PublishMirrorsUpdated emits a sanitized mirrors.updated SSE notification.
func (h *SSEHub) PublishMirrorsUpdated(ts int64) {
	if ts <= 0 {
		ts = time.Now().UTC().Unix()
	}
	h.Publish(SSEEventMirrorsUpdated, SSEMirrorsUpdatedEvent{Timestamp: ts})
}

// SSENodeTLSCertsUpdatedEvent is emitted on SSE event "node_tls_certs.updated" whenever managed node TLS certificates change state.
type SSENodeTLSCertsUpdatedEvent struct {
	NodeID    int64 `json:"node_id"`
	Timestamp int64 `json:"timestamp"`
}

// PublishNodeTLSCertsUpdated emits a sanitized node_tls_certs.updated SSE notification.
func (h *SSEHub) PublishNodeTLSCertsUpdated(nodeID, ts int64) {
	if ts <= 0 {
		ts = time.Now().UTC().Unix()
	}
	h.Publish(SSEEventNodeTLSCertsUpdated, SSENodeTLSCertsUpdatedEvent{
		NodeID:    nodeID,
		Timestamp: ts,
	})
}

// SSEClusterPendingEvent is emitted on SSE event "cluster_pending" when pending-apply state changes.
type SSEClusterPendingEvent struct {
	Timestamp int64 `json:"timestamp"`
}

// PublishClusterPending emits a cluster_pending SSE notification.
func (h *SSEHub) PublishClusterPending(ts int64) {
	if ts <= 0 {
		ts = time.Now().UTC().Unix()
	}
	h.Publish(SSEEventClusterPending, SSEClusterPendingEvent{Timestamp: ts})
}

// PublishNodeStatus emits a sanitized node_status event.
func (h *SSEHub) PublishNodeStatus(ev SSENodeStatusEvent) {
	ev.Name = SanitizeSSEText(ev.Name, defaultSanitizedSSERunes)
	ev.LastXrayVersion = SanitizeSSEText(ev.LastXrayVersion, defaultSanitizedSSERunes)
	ev.LastError = SanitizeSSEText(ev.LastError, defaultSanitizedSSERunes)
	h.Publish(SSEEventNodeStatus, ev)
}

// PublishAlertTransition emits a sanitized alert_transition event.
func (h *SSEHub) PublishAlertTransition(ev SSEAlertTransitionEvent) {
	sanitizedMeta := make(map[string]string, len(ev.Event.Meta))
	for k, v := range ev.Event.Meta {
		cleanKey := SanitizeSSEText(k, maxSecurityMetaKeyLen)
		if cleanKey == "" {
			continue
		}
		if isForbiddenMetaKey(k) || isForbiddenMetaKey(cleanKey) {
			sanitizedMeta[cleanKey] = "[redacted]"
			continue
		}
		sanitizedMeta[cleanKey] = SanitizeSSEText(v, maxSecurityMetaValueRunes)
	}
	ev.Event.Meta = sanitizedMeta
	ev.Event.RuleName = SanitizeSSEText(ev.Event.RuleName, defaultSanitizedSSERunes)
	ev.Event.NodeName = SanitizeSSEText(ev.Event.NodeName, defaultSanitizedSSERunes)
	ev.Event.Value = FiniteOrZero(ev.Event.Value)
	ev.Event.Message = SanitizeSSEText(ev.Event.Message, 512)
	h.Publish(SSEEventAlertTransition, ev)
}

// SanitizeSSEText normalizes control characters, surgically masks secret-like
// substrings, and bounds text length for safe inclusion in SSE events.
func SanitizeSSEText(s string, maxRunes int) string {
	if s == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = defaultSanitizedSSERunes
	}
	return redact.MaskDiagnostic(s, maxRunes)
}

// FiniteOrZero replaces NaN or Inf values with 0 so JSON marshaling never fails.
func FiniteOrZero(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// ClampUint64ToInt64 safely clamps uint64 counters to int64 range.
func ClampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}
