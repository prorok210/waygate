package tunnel

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/prorok210/waygate/internal/pki"
)

var errIntentionalReconnect = errors.New("tunnel: intentional reconnect")

const (
	defaultInitialBackoff        = 1 * time.Second
	defaultMaxBackoff            = 30 * time.Second
	defaultStableSession         = 30 * time.Second
	defaultStableReconnectMaxJit = 5 * time.Second
	defaultSubProxyDialTimout    = 5 * time.Second
)

// ClientTLSProvider returns a fresh strict TLS 1.3 mTLS client config for connecting
// to waygated (satisfied by *pki.ClientTLSReloader or a static wrapper).
type ClientTLSProvider func(serverName string) (*tls.Config, error)

// ClientConfig configures the agent-side outbound reverse-tunnel connector.
type ClientConfig struct {
	ServerAddr               string
	TLSProvider              ClientTLSProvider
	OuterRootCAs             *x509.CertPool
	KeepAliveInterval        time.Duration
	HandshakeTimeout         time.Duration
	MaxStreams               int
	MaxReverseStreams        int
	SubProxyDialTimeout      time.Duration
	InitialBackoff           time.Duration
	MaxBackoff               time.Duration
	StableSession            time.Duration
	StableReconnectMaxJitter time.Duration
	Logger                   *slog.Logger
	OnConnected              func(transport string)
	OnDisconnected           func(err error)
}

// Client maintains a persistent outbound mTLS (or WSS+inner-mTLS) yamux reverse tunnel
// from waygate-agent to waygated with exponential backoff + jitter reconnection.
type Client struct {
	endpoint                 ServerEndpoint
	tlsProvider              ClientTLSProvider
	outerRootCAs             *x509.CertPool
	keepAliveInterval        time.Duration
	handshakeTimeout         time.Duration
	maxStreams               int
	maxReverseStreams        int
	subProxyBudget           *StreamBudget
	subProxyDialTimeout      time.Duration
	initialBackoff           time.Duration
	maxBackoff               time.Duration
	stableSession            time.Duration
	stableReconnectMaxJitter time.Duration
	logger                   *slog.Logger
	onConnected              func(transport string)
	onDisconnected           func(err error)
	reconnectCh              chan struct{}

	activeMu   sync.RWMutex
	activeSess *Session
}

// NewClient validates cfg fail-closed and constructs a reverse-tunnel Client.
func NewClient(cfg ClientConfig) (*Client, error) {
	ep, err := ParseServerEndpoint(cfg.ServerAddr)
	if err != nil {
		return nil, err
	}
	if cfg.TLSProvider == nil {
		return nil, fmt.Errorf("%w: TLS provider is required", ErrInvalidConfig)
	}
	hsTimeout := cfg.HandshakeTimeout
	if hsTimeout <= 0 {
		hsTimeout = DefaultHandshakeTimeout
	}
	maxStreams := cfg.MaxStreams
	if maxStreams <= 0 {
		maxStreams = DefaultMaxConcurrentStreams
	}
	maxReverseStreams := cfg.MaxReverseStreams
	if maxReverseStreams <= 0 {
		maxReverseStreams = DefaultMaxReverseStreams
	}
	subProxyDialTimeout := cfg.SubProxyDialTimeout
	if subProxyDialTimeout <= 0 {
		subProxyDialTimeout = defaultSubProxyDialTimout
	}
	initBackoff := cfg.InitialBackoff
	if initBackoff <= 0 {
		initBackoff = defaultInitialBackoff
	}
	maxBackoff := cfg.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}
	if maxBackoff < initBackoff {
		maxBackoff = initBackoff
	}
	stable := cfg.StableSession
	if stable <= 0 {
		stable = defaultStableSession
	}
	stableMaxJitter := cfg.StableReconnectMaxJitter
	if stableMaxJitter <= 0 {
		stableMaxJitter = defaultStableReconnectMaxJit
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return &Client{
		endpoint:                 ep,
		tlsProvider:              cfg.TLSProvider,
		outerRootCAs:             cfg.OuterRootCAs,
		keepAliveInterval:        cfg.KeepAliveInterval,
		handshakeTimeout:         hsTimeout,
		maxStreams:               maxStreams,
		maxReverseStreams:        maxReverseStreams,
		subProxyBudget:           NewStreamBudget(maxReverseStreams),
		subProxyDialTimeout:      subProxyDialTimeout,
		initialBackoff:           initBackoff,
		maxBackoff:               maxBackoff,
		stableSession:            stable,
		stableReconnectMaxJitter: stableMaxJitter,
		logger:                   logger,
		onConnected:              cfg.OnConnected,
		onDisconnected:           cfg.OnDisconnected,
		reconnectCh:              make(chan struct{}, 1),
	}, nil
}

// SubProxyBudgetStats returns live occupancy and cumulative rejections for the agent-side
// reverse subscription proxy stream budget (isolated from inbound control-plane RPC streams).
func (c *Client) SubProxyBudgetStats() StreamBudgetStats {
	if c == nil {
		return StreamBudgetStats{}
	}
	return c.subProxyBudget.Stats()
}

// DialSubProxy opens an outbound reverse proxy stream from waygate-agent to waygated
// over the currently active mTLS+yamux session, enforcing an isolated fail-fast stream budget
// so mirror data-plane spikes return ErrStreamLimitReached immediately without starving RPCs.
func (c *Client) DialSubProxy(ctx context.Context) (net.Conn, error) {
	if c == nil {
		return nil, ErrNodeTunnelOffline
	}
	sess := c.getActiveSession()
	if sess == nil || sess.IsClosed() {
		return nil, ErrNodeTunnelOffline
	}
	if ctx == nil {
		ctx = context.Background()
	}
	dialCtx := ctx
	var cancel context.CancelFunc
	if c.subProxyDialTimeout > 0 {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > c.subProxyDialTimeout {
			dialCtx, cancel = context.WithTimeout(ctx, c.subProxyDialTimeout)
		}
	}
	if cancel != nil {
		defer cancel()
	}
	return sess.TryDialContext(dialCtx)
}

func (c *Client) setActiveSession(sess *Session) {
	c.activeMu.Lock()
	c.activeSess = sess
	c.activeMu.Unlock()
}

func (c *Client) clearActiveSession(sess *Session) {
	c.activeMu.Lock()
	if c.activeSess == sess {
		c.activeSess = nil
	}
	c.activeMu.Unlock()
}

func (c *Client) getActiveSession() *Session {
	c.activeMu.RLock()
	sess := c.activeSess
	c.activeMu.RUnlock()
	return sess
}

// TriggerReconnect signals the active tunnel session to recycle cleanly (e.g. after SIGHUP PKI reload).
func (c *Client) TriggerReconnect() {
	if c == nil {
		return
	}
	select {
	case c.reconnectCh <- struct{}{}:
	default:
	}
}

// Run maintains the reverse tunnel until ctx is canceled. For each connected session it
// invokes serveFn(sessionCtx, listener), where listener is a stream-bounded yamux net.Listener.
// Disconnects never interrupt the caller's running proxy core; Run reconnects with backoff + jitter.
func (c *Client) Run(ctx context.Context, serveFn func(ctx context.Context, ln net.Listener) error) error {
	if serveFn == nil {
		return fmt.Errorf("%w: serve function is required", ErrInvalidConfig)
	}
	backoff := c.initialBackoff

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		started := time.Now()
		err := c.runOnce(ctx, serveFn)
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		if errors.Is(err, errIntentionalReconnect) {
			backoff = c.initialBackoff
			c.logger.Info("reverse tunnel recycling immediately on reload", "server", c.endpoint.DialAddr)
			continue
		}
		if c.onDisconnected != nil {
			c.onDisconnected(err)
		}

		var wait time.Duration
		if time.Since(started) >= c.stableSession {
			backoff = c.initialBackoff
			wait = randomUniformDuration(c.stableReconnectMaxJitter)
		} else {
			wait = jitteredBackoff(backoff)
		}
		c.logger.Warn("reverse tunnel disconnected; scheduling reconnect",
			"server", c.endpoint.DialAddr,
			"backoff", wait.Round(time.Millisecond).String(),
			"error", errString(err),
		)

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-c.reconnectCh:
			timer.Stop()
			backoff = c.initialBackoff
		case <-timer.C:
			backoff = min(backoff*2, c.maxBackoff)
		}
	}
}

func (c *Client) runOnce(ctx context.Context, serveFn func(ctx context.Context, ln net.Listener) error) error {
	sessCtx, cancelSess := context.WithCancel(ctx)
	defer cancelSess()

	yamuxSess, transport, cleanup, err := c.dialSession(sessCtx)
	if err != nil {
		return err
	}
	defer cleanup()
	defer func() { _ = yamuxSess.Close() }()

	revSess := NewSessionWithBudget(yamuxSess, c.subProxyBudget)
	c.setActiveSession(revSess)
	defer c.clearActiveSession(revSess)

	if c.onConnected != nil {
		c.onConnected(transport)
	}
	c.logger.Info("reverse tunnel connected", "server", c.endpoint.DialAddr, "transport", transport)

	// Watch for SIGHUP-triggered reconnects or underlying yamux closure.
	var triggered atomic.Bool
	go func() {
		select {
		case <-sessCtx.Done():
		case <-yamuxSess.CloseChan():
			cancelSess()
		case <-c.reconnectCh:
			triggered.Store(true)
			cancelSess()
		}
	}()

	ln := NewBoundedListener(yamuxSess, c.maxStreams)
	err = serveFn(sessCtx, ln)
	if triggered.Load() && ctx.Err() == nil {
		return errIntentionalReconnect
	}
	return err
}

func (c *Client) dialSession(ctx context.Context) (*yamux.Session, string, func(), error) {
	if c.endpoint.Scheme == "wss" {
		return c.dialWSSSession(ctx)
	}
	return c.dialMTLSSession(ctx)
}

// VerifyCredentials performs a live TLS 1.3 mTLS handshake against the control plane using the
// credentials currently returned by tlsProvider without disturbing any active reverse tunnel session.
func (c *Client) VerifyCredentials(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("%w: tunnel client is required", ErrInvalidConfig)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, c.handshakeTimeout)
	defer cancel()

	var (
		conn    *tls.Conn
		cleanup func()
		err     error
	)
	if c.endpoint.Scheme == "wss" {
		conn, cleanup, err = c.dialWSSMTLSConn(probeCtx, true)
	} else {
		conn, err = c.dialDirectMTLSConn(probeCtx, ALPNTunnelProbe)
		cleanup = func() { _ = conn.Close() }
	}
	if err != nil {
		return err
	}
	defer cleanup()

	deadline, ok := probeCtx.Deadline()
	if !ok {
		deadline = time.Now().Add(c.handshakeTimeout)
	}
	_ = conn.SetReadDeadline(deadline)
	var ack [1]byte
	if _, err := io.ReadFull(conn, ack[:]); err != nil {
		return fmt.Errorf("tunnel: verify credentials ack failed: %w", err)
	}
	if ack[0] != 1 {
		return errors.New("tunnel: verify credentials received unexpected response")
	}
	return nil
}

func (c *Client) dialDirectMTLSConn(ctx context.Context, alpn string) (*tls.Conn, error) {
	tlsCfg, err := c.tlsProvider(c.endpoint.ServerName)
	if err != nil {
		return nil, fmt.Errorf("tunnel: load mTLS config: %w", err)
	}
	if tlsCfg == nil || tlsCfg.RootCAs == nil {
		return nil, fmt.Errorf("%w: internal CA roots are required for mTLS dial", ErrInvalidConfig)
	}
	cloned := buildDirectTunnelTLSConfig(tlsCfg, c.endpoint.ServerName, alpn)

	dialCtx, cancel := context.WithTimeout(ctx, c.handshakeTimeout)
	defer cancel()

	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{
			Timeout:   c.handshakeTimeout,
			KeepAlive: 30 * time.Second,
		},
		Config: cloned,
	}
	rawConn, err := dialer.DialContext(dialCtx, "tcp", c.endpoint.DialAddr)
	if err != nil {
		return nil, fmt.Errorf("tunnel: mTLS dial %s: %w", c.endpoint.DialAddr, err)
	}
	tlsConn, ok := rawConn.(*tls.Conn)
	if !ok {
		_ = rawConn.Close()
		return nil, errors.New("tunnel: unexpected non-TLS connection from dialer")
	}
	return tlsConn, nil
}

func (c *Client) dialMTLSSession(ctx context.Context) (*yamux.Session, string, func(), error) {
	conn, err := c.dialDirectMTLSConn(ctx, ALPNTunnel)
	if err != nil {
		return nil, "", nil, err
	}

	sess, err := yamux.Server(conn, NewYamuxConfig(c.keepAliveInterval))
	if err != nil {
		_ = conn.Close()
		return nil, "", nil, fmt.Errorf("tunnel: start yamux server: %w", err)
	}
	return sess, TransportMTLS, func() { _ = conn.Close() }, nil
}

func buildDirectTunnelTLSConfig(base *tls.Config, serverName, alpn string) *tls.Config {
	cloned := base.Clone()
	roots := cloned.RootCAs
	origVerify := cloned.VerifyConnection
	cloned.MinVersion = tls.VersionTLS13
	cloned.ServerName = serverName
	cloned.SessionTicketsDisabled = true
	cloned.NextProtos = []string{alpn}
	//nolint:gosec // G402: VerifyConnection enforces full X.509 verification against internal CA with SAN/DefaultTunnelServerCN check.
	cloned.InsecureSkipVerify = true
	cloned.VerifyConnection = func(cs tls.ConnectionState) error {
		if err := verifyDirectTunnelServerChain(cs, roots, serverName); err != nil {
			return err
		}
		if origVerify != nil {
			return origVerify(cs)
		}
		return nil
	}
	return cloned
}

func verifyDirectTunnelServerChain(cs tls.ConnectionState, roots *x509.CertPool, serverName string) error {
	if cs.Version < tls.VersionTLS13 {
		return fmt.Errorf("%w: TLS version below 1.3", pki.ErrUnauthorizedPeer)
	}
	if roots == nil || len(cs.PeerCertificates) == 0 {
		return fmt.Errorf("%w: missing server certificate or internal CA roots", pki.ErrUnauthorizedPeer)
	}
	leaf := cs.PeerCertificates[0]
	inter := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		inter.AddCert(c)
	}
	if !verifyInternalTunnelServerLeaf(leaf, inter, roots, serverName, time.Now().UTC()) {
		return fmt.Errorf("%w: server certificate failed internal CA tunnel verification", pki.ErrUnauthorizedPeer)
	}
	return nil
}

func verifyInternalTunnelServerLeaf(leaf *x509.Certificate, inter, roots *x509.CertPool, serverName string, now time.Time) bool {
	if roots == nil || leaf == nil {
		return false
	}
	if serverName != "" {
		if _, err := leaf.Verify(x509.VerifyOptions{
			Roots:         roots,
			Intermediates: inter,
			DNSName:       serverName,
			CurrentTime:   now,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}); err == nil {
			return true
		}
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: inter,
		DNSName:       pki.DefaultTunnelServerCN,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err == nil
}

func (c *Client) dialWSSMTLSConn(ctx context.Context, probe bool) (*tls.Conn, func(), error) {
	// Inner mTLS config verifies waygated's internal tunnel certificate strictly against internal CA.
	innerTLS, err := c.tlsProvider(pki.DefaultTunnelServerCN)
	if err != nil {
		return nil, nil, fmt.Errorf("tunnel: load inner mTLS config: %w", err)
	}
	innerClone := innerTLS.Clone()
	innerClone.MinVersion = tls.VersionTLS13
	innerClone.InsecureSkipVerify = false

	// Outer TLS verifies either system WebPKI (behind nginx/CDN) or internal CA (direct WSS).
	outerTLS := buildOuterWSSTLSConfig(c.endpoint.ServerName, innerClone.RootCAs, c.outerRootCAs)
	outerTransport := &http.Transport{
		TLSClientConfig:     outerTLS,
		TLSHandshakeTimeout: c.handshakeTimeout,
		DialContext: (&net.Dialer{
			Timeout:   c.handshakeTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}
	outerClient := &http.Client{Transport: outerTransport}

	wsURL := c.endpoint.WSURL
	if wsURL == "" {
		wsURL = "wss://" + c.endpoint.DialAddr + c.endpoint.WSPath
	}
	if probe {
		parsed, perr := url.Parse(wsURL)
		if perr != nil {
			outerTransport.CloseIdleConnections()
			return nil, nil, fmt.Errorf("tunnel: parse wss probe URL: %w", perr)
		}
		q := parsed.Query()
		q.Set("probe", "1")
		parsed.RawQuery = q.Encode()
		wsURL = parsed.String()
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, c.handshakeTimeout)
	defer cancelDial()

	//nolint:bodyclose // websocket.Dial closes the HTTP upgrade response body internally on completion.
	wsConn, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPClient:      outerClient,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		outerTransport.CloseIdleConnections()
		return nil, nil, fmt.Errorf("tunnel: wss dial %s: %w", c.endpoint.DialAddr, err)
	}
	wsConn.SetReadLimit(-1)

	wsNetConn := websocket.NetConn(ctx, wsConn, websocket.MessageBinary)
	tlsConn := tls.Client(wsNetConn, innerClone)

	hsCtx, hsCancel := context.WithTimeout(ctx, c.handshakeTimeout)
	err = tlsConn.HandshakeContext(hsCtx)
	hsCancel()
	if err != nil {
		_ = tlsConn.Close()
		outerTransport.CloseIdleConnections()
		return nil, nil, fmt.Errorf("tunnel: wss inner mTLS handshake: %w", err)
	}

	cleanup := func() {
		_ = tlsConn.Close()
		outerTransport.CloseIdleConnections()
	}
	return tlsConn, cleanup, nil
}

func (c *Client) dialWSSSession(ctx context.Context) (*yamux.Session, string, func(), error) {
	tlsConn, cleanup, err := c.dialWSSMTLSConn(ctx, false)
	if err != nil {
		return nil, "", nil, err
	}

	sess, err := yamux.Server(tlsConn, NewYamuxConfig(c.keepAliveInterval))
	if err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("tunnel: start yamux over wss: %w", err)
	}

	return sess, TransportWSS, cleanup, nil
}

func buildOuterWSSTLSConfig(serverName string, internalRoots, outerRoots *x509.CertPool) *tls.Config {
	// Combine system (or configured) root pool (for L7 proxy / Let's Encrypt) with internal CA fallback
	// via VerifyConnection, keeping strict TLS 1.3 and disabling session ticket bypasses.
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		ServerName:             serverName,
		SessionTicketsDisabled: true,
		//nolint:gosec // G402: VerifyConnection enforces full X.509 verification against internal CA or system root CAs.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			rawCerts := make([][]byte, len(cs.PeerCertificates))
			for i, c := range cs.PeerCertificates {
				rawCerts[i] = c.Raw
			}
			return verifyCertChainWithInternalOrSystem(rawCerts, serverName, internalRoots, outerRoots)
		},
	}
}

func verifyCertChainWithInternalOrSystem(rawCerts [][]byte, serverName string, internalRoots, outerRoots *x509.CertPool) error {
	if len(rawCerts) == 0 {
		return errors.New("server presented no certificates")
	}
	certs := make([]*x509.Certificate, 0, len(rawCerts))
	for _, raw := range rawCerts {
		c, err := x509.ParseCertificate(raw)
		if err != nil {
			return fmt.Errorf("malformed server certificate: %w", err)
		}
		certs = append(certs, c)
	}
	leaf := certs[0]
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	now := time.Now().UTC()
	if verifyInternalTunnelServerLeaf(leaf, inter, internalRoots, serverName, now) {
		return nil
	}
	if serverName == "" {
		return errors.New("server certificate failed verification: missing server name")
	}
	fallbackRoots := outerRoots
	if fallbackRoots == nil {
		var err error
		fallbackRoots, err = x509.SystemCertPool()
		if err != nil || fallbackRoots == nil {
			return errors.New("server certificate failed internal CA verification")
		}
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:         fallbackRoots,
		Intermediates: inter,
		DNSName:       serverName,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		return fmt.Errorf("server certificate failed verification: %w", err)
	}
	return nil
}

// randomUniformDuration returns a uniform cryptographically random duration in [0, maxWait].
// Used after a stable session disconnects so a fleet restarting against waygated spreads
// reconnect handshakes across a 0-5s window instead of forming a thundering herd.
func randomUniformDuration(maxWait time.Duration) time.Duration {
	if maxWait <= 0 {
		return 0
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return maxWait / 2
	}
	unit := float64(binary.BigEndian.Uint64(b[:])>>11) / float64(1<<53)
	return time.Duration(float64(maxWait) * unit)
}

// jitteredBackoff applies +/- 25% uniform jitter using crypto/rand so reconnecting
// fleets do not thundering-herd waygated after a restart.
func jitteredBackoff(base time.Duration) time.Duration {
	if base <= 0 {
		return defaultInitialBackoff
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return base
	}
	// Map uint64 to [0.75, 1.25].
	unit := float64(binary.BigEndian.Uint64(b[:])>>11) / float64(1<<53)
	factor := 0.75 + 0.5*unit
	return time.Duration(float64(base) * factor)
}

func parseNextCertBlock(data []byte) ([]byte, []byte) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, nil
	}
	return block.Bytes, rest
}

func errString(err error) string {
	if err == nil {
		return "session closed"
	}
	return err.Error()
}
