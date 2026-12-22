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

// Session wraps a control-plane *yamux.Session with a concurrency semaphore so a
// single node cannot exhaust file descriptors or memory via unbounded streams.
type Session struct {
	inner *yamux.Session
	sem   chan struct{}
}

// NewSession wraps a yamux client session with a bounded concurrent stream limit.
func NewSession(inner *yamux.Session, maxStreams int) *Session {
	if maxStreams <= 0 {
		maxStreams = DefaultMaxConcurrentStreams
	}
	return &Session{
		inner: inner,
		sem:   make(chan struct{}, maxStreams),
	}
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
	select {
	case s.sem <- struct{}{}:
	case <-s.inner.CloseChan():
		return nil, ErrNodeTunnelOffline
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	conn, err := s.openStreamWithContext(ctx)
	if err != nil {
		<-s.sem
		if s.inner.IsClosed() {
			return nil, ErrNodeTunnelOffline
		}
		return nil, err
	}
	return &boundedConn{Conn: conn, sem: s.sem}, nil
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
	sem  chan struct{}
	once sync.Once
}

func (c *boundedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		<-c.sem
	})
	return err
}

// BoundedListener wraps an agent-side yamux.Session net.Listener to cap simultaneous
// accepted streams handled by agent.Server.
type BoundedListener struct {
	net.Listener
	sem chan struct{}
}

// NewBoundedListener wraps ln with a concurrent active-connection semaphore.
func NewBoundedListener(ln net.Listener, maxStreams int) *BoundedListener {
	if maxStreams <= 0 {
		maxStreams = DefaultMaxConcurrentStreams
	}
	return &BoundedListener{
		Listener: ln,
		sem:      make(chan struct{}, maxStreams),
	}
}

// Accept waits for the next stream and bounds concurrent active streams.
// Excess streams beyond the concurrency cap are immediately closed without returning
// a fatal listener error to http.Server.Serve, keeping the reverse-tunnel session alive.
func (l *BoundedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case l.sem <- struct{}{}:
			return &boundedConn{Conn: conn, sem: l.sem}, nil
		default:
			_ = conn.Close()
		}
	}
}
