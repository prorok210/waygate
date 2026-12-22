package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

const (
	// DefaultKeepAliveInterval is the default yamux keepalive cadence for fast dead-peer detection.
	DefaultKeepAliveInterval = 20 * time.Second
	// MinKeepAliveInterval is the lower bound for configurable yamux keepalive intervals.
	MinKeepAliveInterval = 5 * time.Second
	// MaxKeepAliveInterval is the upper bound for configurable yamux keepalive intervals.
	MaxKeepAliveInterval = 120 * time.Second
	// DefaultMaxStreamWindowSize caps per-stream receive buffers to bound memory per node.
	DefaultMaxStreamWindowSize = 256 * 1024
	// DefaultMaxConcurrentStreams caps simultaneous in-flight HTTP RPC streams per node session.
	DefaultMaxConcurrentStreams = 64
	// DefaultMaxReverseStreams caps simultaneous reverse subscription proxy streams from agent to CP.
	DefaultMaxReverseStreams = 32
	// DefaultMaxGlobalSubProxyStreams caps aggregate reverse subscription proxy streams across all nodes
	// on the control plane so a multi-node mirror traffic spike cannot starve control-plane RPCs or FDs.
	DefaultMaxGlobalSubProxyStreams = 128
	// DefaultAcceptBacklog bounds queued incoming yamux streams awaiting Accept.
	DefaultAcceptBacklog = 64
	// DefaultHandshakeTimeout bounds outer and inner TLS handshakes on tunnel connections.
	DefaultHandshakeTimeout = 10 * time.Second
)

var (
	// ErrNodeTunnelOffline indicates the target reverse-tunnel node has no active session.
	ErrNodeTunnelOffline = errors.New("tunnel: node reverse tunnel is offline")
	// ErrNodeDisabled indicates a disabled node attempted to connect over reverse tunnel.
	ErrNodeDisabled = errors.New("tunnel: node is disabled")
	// ErrStreamLimitReached indicates the per-node concurrent yamux stream limit is exhausted.
	ErrStreamLimitReached = errors.New("tunnel: concurrent stream limit reached")
	// ErrInvalidConfig indicates invalid tunnel client or server configuration.
	ErrInvalidConfig = errors.New("tunnel: invalid configuration")
)

// NewYamuxConfig returns a hardened yamux.Config with bounded windows, timeouts,
// keepalive enabled, and discarded internal logs so no peer details leak to stderr.
func NewYamuxConfig(keepAlive time.Duration) *yamux.Config {
	if keepAlive <= 0 {
		keepAlive = DefaultKeepAliveInterval
	}
	if keepAlive < MinKeepAliveInterval {
		keepAlive = MinKeepAliveInterval
	}
	if keepAlive > MaxKeepAliveInterval {
		keepAlive = MaxKeepAliveInterval
	}
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = DefaultAcceptBacklog
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = keepAlive
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.StreamOpenTimeout = 15 * time.Second
	cfg.StreamCloseTimeout = 30 * time.Second
	cfg.MaxStreamWindowSize = DefaultMaxStreamWindowSize
	cfg.LogOutput = io.Discard
	return cfg
}

// Session wraps a *yamux.Session with an isolated StreamBudget so one traffic class
// cannot exhaust file descriptors or starve another over the same multiplexed link.
type Session struct {
	inner  *yamux.Session
	budget *StreamBudget
}

// NewSession wraps a yamux session with a dedicated bounded concurrent stream budget.
func NewSession(inner *yamux.Session, maxStreams int) *Session {
	if maxStreams <= 0 {
		maxStreams = DefaultMaxConcurrentStreams
	}
	return NewSessionWithBudget(inner, NewStreamBudget(maxStreams))
}

// NewSessionWithBudget wraps a yamux session using a caller-owned StreamBudget.
func NewSessionWithBudget(inner *yamux.Session, budget *StreamBudget) *Session {
	if budget == nil {
		budget = NewStreamBudget(DefaultMaxConcurrentStreams)
	}
	return &Session{
		inner:  inner,
		budget: budget,
	}
}

// BudgetStats returns live occupancy and rejection statistics for this session's stream budget.
func (s *Session) BudgetStats() StreamBudgetStats {
	if s == nil {
		return StreamBudgetStats{}
	}
	return s.budget.Stats()
}

// DialContext opens a multiplexed stream over the yamux session while enforcing
// the per-node concurrent stream cap and honoring ctx cancellation.
func (s *Session) DialContext(ctx context.Context) (net.Conn, error) {
	if s == nil || s.inner == nil || s.inner.IsClosed() {
		return nil, ErrNodeTunnelOffline
	}
	if ctx == nil {
		ctx = context.Background()
	}
	release, err := s.budget.Acquire(ctx, s.inner.CloseChan())
	if err != nil {
		return nil, err
	}
	return s.openBoundedStream(ctx, release)
}

// TryDialContext opens a multiplexed stream only if a stream budget slot is immediately available.
// When the budget is saturated it fails fast with ErrStreamLimitReached so data-plane spikes
// shed promptly instead of queuing behind slow upstream streams.
func (s *Session) TryDialContext(ctx context.Context) (net.Conn, error) {
	if s == nil || s.inner == nil || s.inner.IsClosed() {
		return nil, ErrNodeTunnelOffline
	}
	if ctx == nil {
		ctx = context.Background()
	}
	release, ok := s.budget.TryAcquire()
	if !ok {
		return nil, ErrStreamLimitReached
	}
	return s.openBoundedStream(ctx, release)
}

func (s *Session) openBoundedStream(ctx context.Context, release func()) (net.Conn, error) {
	conn, err := s.openStreamWithContext(ctx)
	if err != nil {
		release()
		if s.inner.IsClosed() {
			return nil, ErrNodeTunnelOffline
		}
		return nil, err
	}
	return &boundedConn{Conn: conn, release: release}, nil
}

func (s *Session) openStreamWithContext(ctx context.Context) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		c, err := s.inner.Open()
		ch <- result{conn: c, err: err}
	}()
	select {
	case res := <-ch:
		return res.conn, res.err
	case <-ctx.Done():
		// If Open eventually succeeds after ctx cancellation, close the orphaned stream.
		go func() {
			res := <-ch
			if res.conn != nil {
				_ = res.conn.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// CloseChan returns a channel closed when the underlying yamux session terminates.
func (s *Session) CloseChan() <-chan struct{} {
	if s == nil || s.inner == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return s.inner.CloseChan()
}

// IsClosed reports whether the underlying yamux session is closed.
func (s *Session) IsClosed() bool {
	return s == nil || s.inner == nil || s.inner.IsClosed()
}

// Close terminates the underlying yamux session and its transport connection.
func (s *Session) Close() error {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.Close()
}

type boundedConn struct {
	net.Conn
	release func()
	once    sync.Once
}

func (c *boundedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		if c.release != nil {
			c.release()
		}
	})
	return err
}

// BoundedListener wraps a yamux.Session net.Listener to cap simultaneous accepted streams
// across one or more isolated StreamBudgets (for example per-node and server-wide caps).
type BoundedListener struct {
	net.Listener
	budgets []*StreamBudget
}

// NewBoundedListener wraps ln with a single concurrent active-connection StreamBudget.
func NewBoundedListener(ln net.Listener, maxStreams int) *BoundedListener {
	if maxStreams <= 0 {
		maxStreams = DefaultMaxConcurrentStreams
	}
	return NewBoundedListenerWithBudgets(ln, NewStreamBudget(maxStreams))
}

// NewBoundedListenerWithBudgets wraps ln enforcing every supplied non-nil StreamBudget.
func NewBoundedListenerWithBudgets(ln net.Listener, budgets ...*StreamBudget) *BoundedListener {
	filtered := make([]*StreamBudget, 0, len(budgets))
	for _, b := range budgets {
		if b != nil {
			filtered = append(filtered, b)
		}
	}
	if len(filtered) == 0 {
		filtered = append(filtered, NewStreamBudget(DefaultMaxConcurrentStreams))
	}
	return &BoundedListener{
		Listener: ln,
		budgets:  filtered,
	}
}

// Accept waits for the next stream and bounds concurrent active streams.
// Excess streams beyond any concurrency cap are immediately closed without returning
// a fatal listener error to http.Server.Serve, keeping the reverse-tunnel session alive.
func (l *BoundedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		release, ok := TryAcquireAll(l.budgets...)
		if ok {
			return &boundedConn{Conn: conn, release: release}, nil
		}
		_ = conn.Close()
	}
}
