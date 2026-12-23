package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/ratelimit"
)

const (
	maxEnrollBodyBytes         = 64 << 10 // 64 KiB
	wsHandshakeReadLimit       = 64 << 10 // 64 KiB cap until inner mTLS handshake succeeds
	wsAuthenticatedReadLimit   = 4 << 20  // 4 MiB cap after inner mTLS handshake succeeds
	defaultEnrollRatePerMin    = 10
	defaultMaxPendingHandshk   = 64
	defaultMaxPendingPerIP     = 4
	defaultMaxUnauthHTTPConns  = 128
	defaultMaxUnauthHTTPPerIP  = 16
	defaultHTTPReadHeader      = 5 * time.Second
	defaultHTTPIdleTimeout     = 60 * time.Second
	defaultSubProxyIdleTimeout = 15 * time.Second
	defaultEnrollDeadline      = 15 * time.Second
)

// NodeResolver resolves a verified mTLS client certificate identity (e.g. agent_id)
// to a persisted reverse-mode node_id. Returning an error rejects the tunnel fail-closed.
type NodeResolver func(ctx context.Context, agentIdentity string) (int64, error)

// EnrollHandler validates a one-time join token, signs the CSR, creates the reverse node,
// and returns the signed certificate bundle.
type EnrollHandler func(ctx context.Context, req EnrollRequest, remoteIP string) (*EnrollResponse, int, string, error)

// SubProxyHandlerFactory returns an isolated HTTP handler bound strictly to the verified
// nodeID for reverse subscription proxy streams initiated by waygate-agent.
type SubProxyHandlerFactory func(nodeID int64) http.Handler

// ServerConfig configures the isolated reverse-tunnel and enrollment TLS 1.3 listener.
type ServerConfig struct {
	ListenAddr                string
	CACertPEM                 []byte
	ServerCertPEM             []byte
	ServerKeyPEM              []byte
	Registry                  *Registry
	ResolveNode               NodeResolver
	EnrollHandler             EnrollHandler
	SubProxyHandler           SubProxyHandlerFactory
	CertRenewHandler          CertRenewHandler
	IsCertRevoked             func(ctx context.Context, serialHex string) (bool, error)
	TrustProxyClient          bool
	TrustedProxies            []netip.Prefix
	KeepAliveInterval         time.Duration
	HandshakeTimeout          time.Duration
	MaxStreamsPerNode         int
	MaxSubProxyStreamsPerNode int
	MaxGlobalSubProxyStreams  int
	MaxPendingHandshakes      int
	MaxPendingPerIP           int
	EnrollRateLimitMin        int
	Clock                     func() time.Time
	Logger                    *slog.Logger
}

type serverTLSSnapshot struct {
	caPool        *x509.CertPool
	serverCert    tls.Certificate
	caCertPEM     []byte
	enrollCertPEM []byte
	caFP          string
}

// Server serves authenticated reverse-tunnel agent connections (both direct mTLS+yamux
// and WebSocket wss:// with end-to-end inner mTLS+yamux) plus rate-limited enrollment.
type Server struct {
	listenAddr                string
	registry                  *Registry
	resolveNode               NodeResolver
	enrollHandler             EnrollHandler
	subProxyHandler           SubProxyHandlerFactory
	certRenewHandler          CertRenewHandler
	isCertRevoked             func(ctx context.Context, serialHex string) (bool, error)
	trustProxyClient          bool
	trustedProxies            []netip.Prefix
	keepAliveInterval         time.Duration
	handshakeTimeout          time.Duration
	maxStreamsPerNode         int
	maxSubProxyStreamsPerNode int
	globalSubProxyBudget      *StreamBudget
	enrollLimiter             *ratelimit.Limiter
	logger                    *slog.Logger
	directHandshakeSem        chan struct{}
	wssHandshakeSem           chan struct{}
	maxPendingPerIP           int
	pendingPerIPMu            sync.Mutex
	pendingPerIP              map[string]int
	maxUnauthHTTPConns        int
	maxUnauthHTTPPerIP        int
	unauthHTTPMu              sync.Mutex
	unauthHTTPConns           map[net.Conn]string
	unauthHTTPByIP            map[string]int

	tlsSnap atomic.Pointer[serverTLSSnapshot]

	mu       sync.Mutex
	httpSrv  *http.Server
	chanLn   *chanListener
	listener net.Listener
	cancel   context.CancelFunc
	closing  bool
	wg       sync.WaitGroup
}

// NewServer validates cfg fail-closed and constructs a reverse-tunnel Server.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Registry == nil {
		return nil, fmt.Errorf("%w: tunnel registry is required", ErrInvalidConfig)
	}
	if cfg.ResolveNode == nil {
		return nil, fmt.Errorf("%w: node resolver is required", ErrInvalidConfig)
	}
	snap, err := buildServerTLSSnapshot(cfg.CACertPEM, cfg.ServerCertPEM, cfg.ServerKeyPEM)
	if err != nil {
		return nil, err
	}
	cfg = normalizeTunnelServerConfig(cfg)

	s := &Server{
		listenAddr:                strings.TrimSpace(cfg.ListenAddr),
		registry:                  cfg.Registry,
		resolveNode:               cfg.ResolveNode,
		enrollHandler:             cfg.EnrollHandler,
		subProxyHandler:           cfg.SubProxyHandler,
		certRenewHandler:          cfg.CertRenewHandler,
		isCertRevoked:             cfg.IsCertRevoked,
		trustProxyClient:          cfg.TrustProxyClient,
		trustedProxies:            slices.Clone(cfg.TrustedProxies),
		keepAliveInterval:         cfg.KeepAliveInterval,
		handshakeTimeout:          cfg.HandshakeTimeout,
		maxStreamsPerNode:         cfg.MaxStreamsPerNode,
		maxSubProxyStreamsPerNode: cfg.MaxSubProxyStreamsPerNode,
		globalSubProxyBudget:      NewStreamBudget(cfg.MaxGlobalSubProxyStreams),
		enrollLimiter: ratelimit.New(ratelimit.Config{
			Limit:  cfg.EnrollRateLimitMin,
			Window: time.Minute,
			Now:    cfg.Clock,
		}),
		logger:             cfg.Logger,
		directHandshakeSem: make(chan struct{}, cfg.MaxPendingHandshakes),
		wssHandshakeSem:    make(chan struct{}, cfg.MaxPendingHandshakes),
		maxPendingPerIP:    cfg.MaxPendingPerIP,
		pendingPerIP:       make(map[string]int),
		maxUnauthHTTPConns: defaultMaxUnauthHTTPConns,
		maxUnauthHTTPPerIP: defaultMaxUnauthHTTPPerIP,
		unauthHTTPConns:    make(map[net.Conn]string),
		unauthHTTPByIP:     make(map[string]int),
	}
	s.tlsSnap.Store(snap)
	return s, nil
}

func normalizeTunnelServerConfig(cfg ServerConfig) ServerConfig {
	if cfg.HandshakeTimeout <= 0 {
		cfg.HandshakeTimeout = DefaultHandshakeTimeout
	}
	if cfg.MaxStreamsPerNode <= 0 {
		cfg.MaxStreamsPerNode = DefaultMaxConcurrentStreams
	}
	if cfg.MaxSubProxyStreamsPerNode <= 0 {
		cfg.MaxSubProxyStreamsPerNode = DefaultMaxReverseStreams
	}
	if cfg.MaxGlobalSubProxyStreams <= 0 {
		cfg.MaxGlobalSubProxyStreams = DefaultMaxGlobalSubProxyStreams
	}
	if cfg.MaxPendingHandshakes <= 0 {
		cfg.MaxPendingHandshakes = defaultMaxPendingHandshk
	}
	if cfg.MaxPendingPerIP <= 0 {
		cfg.MaxPendingPerIP = defaultMaxPendingPerIP
	}
	if cfg.EnrollRateLimitMin <= 0 {
		cfg.EnrollRateLimitMin = defaultEnrollRatePerMin
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return cfg
}

// SubProxyBudgetStats returns live occupancy and cumulative rejections of the
// server-wide SubProxy data-plane stream budget across all reverse-tunnel nodes.
func (s *Server) SubProxyBudgetStats() StreamBudgetStats {
	if s == nil {
		return StreamBudgetStats{}
	}
	return s.globalSubProxyBudget.Stats()
}

// ReloadCredentials validates and atomically swaps CA and tunnel server TLS credentials.
// Existing active yamux sessions remain connected; new handshakes immediately use the rotated certs.
func (s *Server) ReloadCredentials(caCertPEM, serverCertPEM, serverKeyPEM []byte) error {
	snap, err := buildServerTLSSnapshot(caCertPEM, serverCertPEM, serverKeyPEM)
	if err != nil {
		return err
	}
	s.tlsSnap.Store(snap)
	return nil
}

// ReloadCredentialsFromFiles safely reads CA and tunnel server cert/key PEM files from disk,
// zeroes key PEM bytes, and atomically swaps the active TLS snapshot.
func (s *Server) ReloadCredentialsFromFiles(caCertPath, serverCertPath, serverKeyPath string) error {
	caPEM, err := pki.LoadCertPEM(caCertPath)
	if err != nil {
		return fmt.Errorf("tunnel: load CA cert: %w", err)
	}
	certPEM, err := pki.LoadCertPEM(serverCertPath)
	if err != nil {
		return fmt.Errorf("tunnel: load server cert: %w", err)
	}
	keyPEM, err := pki.LoadKeyPEM(serverKeyPath)
	if err != nil {
		return fmt.Errorf("tunnel: load server key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)
	return s.ReloadCredentials(caPEM, certPEM, keyPEM)
}

// ListenAndServe binds ListenAddr and serves until ctx is canceled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.listenAddr)
	if err != nil {
		return fmt.Errorf("tunnel: listen %s: %w", s.listenAddr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve accepts connections on ln until ctx is canceled, then drains gracefully.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return fmt.Errorf("%w: listener is nil", ErrInvalidConfig)
	}
	runCtx, cancel := context.WithCancel(ctx)
	chanLn := newChanListener(ln.Addr())
	httpSrv := &http.Server{
		Handler:           s.buildHTTPMux(runCtx),
		ReadHeaderTimeout: defaultHTTPReadHeader,
		IdleTimeout:       defaultHTTPIdleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
		ConnState:         s.trackUnauthHTTPConn,
	}
	httpSrv.SetKeepAlivesEnabled(false)

	s.mu.Lock()
	s.listener = ln
	s.chanLn = chanLn
	s.httpSrv = httpSrv
	s.cancel = cancel
	s.closing = false
	s.mu.Unlock()

	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		_ = httpSrv.Serve(chanLn)
	}()

	go func() {
		defer s.wg.Done()
		<-runCtx.Done()
		s.mu.Lock()
		s.closing = true
		s.mu.Unlock()
		_ = ln.Close()
		_ = chanLn.Close()
		shutCtx, shutCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer shutCancel()
		if err := httpSrv.Shutdown(shutCtx); err != nil {
			_ = httpSrv.Close()
		}
		s.registry.CloseAll()
	}()

	var acceptErr error
	for {
		rawConn, err := ln.Accept()
		if err != nil {
			if runCtx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				acceptErr = err
			}
			break
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleRawConn(runCtx, c, chanLn)
		}(rawConn)
	}

	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	cancel()
	s.wg.Wait()
	return acceptErr
}

func (s *Server) acquirePendingHandshake(pool chan struct{}, remoteIP string, exemptPerIP bool) (func(), bool) {
	key := handshakeIPBucketKey(remoteIP)
	if !exemptPerIP {
		s.pendingPerIPMu.Lock()
		if s.pendingPerIP[key] >= s.maxPendingPerIP {
			s.pendingPerIPMu.Unlock()
			return nil, false
		}
		s.pendingPerIP[key]++
		s.pendingPerIPMu.Unlock()
	}

	select {
	case pool <- struct{}{}:
	default:
		if !exemptPerIP {
			s.releasePendingIP(key)
		}
		return nil, false
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			<-pool
			if !exemptPerIP {
				s.releasePendingIP(key)
			}
		})
	}, true
}

func (s *Server) releasePendingIP(key string) {
	s.pendingPerIPMu.Lock()
	if cur := s.pendingPerIP[key]; cur <= 1 {
		delete(s.pendingPerIP, key)
	} else {
		s.pendingPerIP[key] = cur - 1
	}
	s.pendingPerIPMu.Unlock()
}

func handshakeIPBucketKey(remoteIP string) string {
	ip, err := netip.ParseAddr(strings.TrimSpace(remoteIP))
	if err != nil || !ip.IsValid() {
		return "unknown"
	}
	ip = ip.Unmap()
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

func (s *Server) handleRawConn(ctx context.Context, rawConn net.Conn, chanLn *chanListener) {
	remoteIP := remoteIPString(rawConn.RemoteAddr())
	// Behind an explicitly trusted reverse proxy, all agents share the proxy socket
	// address, so exempt the proxy from the per-IP pending handshake cap while
	// retaining the global directHandshakeSem cap (matching trackUnauthHTTPConn).
	exemptPerIP := s.trustProxyClient && ratelimit.IsTrustedProxyRemote(remoteIP, s.trustedProxies)
	releaseHS, ok := s.acquirePendingHandshake(s.directHandshakeSem, remoteIP, exemptPerIP)
	if !ok {
		_ = rawConn.Close()
		return
	}

	tlsConn := tls.Server(rawConn, s.outerTLSConfig())
	hsCtx, hsCancel := context.WithTimeout(ctx, s.handshakeTimeout)
	err := tlsConn.HandshakeContext(hsCtx)
	hsCancel()
	releaseHS()

	if err != nil {
		_ = tlsConn.Close()
		return
	}

	cs := tlsConn.ConnectionState()
	if cs.NegotiatedProtocol == ALPNTunnel {
		s.serveVerifiedTunnelConn(ctx, tlsConn, cs, TransportMTLS, remoteIP)
		return
	}
	if cs.NegotiatedProtocol == ALPNTunnelProbe {
		s.serveMTLSProbeConn(ctx, tlsConn, cs, TransportMTLS, remoteIP)
		return
	}

	if err := chanLn.Enqueue(tlsConn); err != nil {
		_ = tlsConn.Close()
	}
}

func extractPeerCertInfo(cs tls.ConnectionState) (string, time.Time) {
	if len(cs.PeerCertificates) == 0 {
		return "", time.Time{}
	}
	leaf := cs.PeerCertificates[0]
	var serial string
	if leaf.SerialNumber != nil {
		serial = normalizePeerCertSerial(leaf.SerialNumber.Text(16))
	}
	var expiresAt time.Time
	if !leaf.NotAfter.IsZero() {
		expiresAt = leaf.NotAfter.UTC()
	}
	return serial, expiresAt
}

func (s *Server) checkPeerCertRevoked(ctx context.Context, cs tls.ConnectionState, transport, remoteIP, agentIdentity string) bool {
	if s.isCertRevoked == nil || len(cs.PeerCertificates) == 0 || cs.PeerCertificates[0].SerialNumber == nil {
		return false
	}
	serialHex := strings.ToLower(cs.PeerCertificates[0].SerialNumber.Text(16))
	revCtx, revCancel := context.WithTimeout(ctx, s.handshakeTimeout)
	revoked, revErr := s.isCertRevoked(revCtx, serialHex)
	revCancel()
	if revErr != nil || revoked {
		s.logger.Warn("tunnel peer rejected by certificate revocation check", "transport", transport, "remote_ip", remoteIP, "agent_id", agentIdentity, "revoked", revoked)
		return true
	}
	return false
}

func (s *Server) startSubProxyServer(nodeID int64, agentIdentity, peerSerial string, yamuxSess *yamux.Session) (*http.Server, chan struct{}) {
	var subHandler http.Handler
	if s.subProxyHandler != nil {
		subHandler = s.subProxyHandler(nodeID)
	}
	if subHandler == nil && s.certRenewHandler == nil {
		return nil, nil
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == PathTunnelCertRenew {
			s.handleCertRenewHTTP(w, r, nodeID, agentIdentity, peerSerial)
			return
		}
		if subHandler != nil {
			subHandler.ServeHTTP(w, r)
			return
		}
		writeTunnelJSONError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
	perNodeSubProxyBudget := NewStreamBudget(s.maxSubProxyStreamsPerNode)
	subLn := NewBoundedListenerWithBudgets(yamuxSess, perNodeSubProxyBudget, s.globalSubProxyBudget)
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: defaultHTTPReadHeader,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       defaultSubProxyIdleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(subLn)
	}()
	return srv, done
}

func (s *Server) handleCertRenewHTTP(w http.ResponseWriter, r *http.Request, nodeID int64, agentIdentity, peerSerial string) {
	setTunnelSecurityHeaders(w)
	if s.certRenewHandler == nil {
		writeTunnelJSONError(w, http.StatusServiceUnavailable, "renew_unavailable", "certificate renewal is not enabled")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeTunnelJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCertRenewBodyBytes))
	if err != nil {
		writeTunnelJSONError(w, http.StatusBadRequest, "bad_request", "request body unreadable or exceeds limit")
		return
	}
	var req CertRenewRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeTunnelJSONError(w, http.StatusBadRequest, "bad_request", "malformed JSON request body")
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeTunnelJSONError(w, http.StatusBadRequest, "bad_request", "unexpected trailing JSON data")
		return
	}
	resp, statusCode, errCode, herr := s.certRenewHandler(r.Context(), nodeID, agentIdentity, peerSerial, req)
	if herr != nil {
		if statusCode == 0 {
			statusCode = http.StatusForbidden
		}
		if errCode == "" {
			errCode = "renew_rejected"
		}
		writeTunnelJSONError(w, statusCode, errCode, herr.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) serveVerifiedTunnelConn(
	ctx context.Context,
	conn net.Conn,
	cs tls.ConnectionState,
	transport string,
	remoteIP string,
) {
	defer func() { _ = conn.Close() }()

	agentIdentity, err := ExtractVerifiedAgentIdentity(cs)
	if err != nil {
		s.logger.Warn("tunnel peer rejected", "transport", transport, "remote_ip", remoteIP, "error", err.Error())
		return
	}
	if s.checkPeerCertRevoked(ctx, cs, transport, remoteIP, agentIdentity) {
		return
	}

	resolveCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
	nodeID, err := s.resolveNode(resolveCtx, agentIdentity)
	cancel()
	if err != nil || nodeID <= 0 {
		s.logger.Warn("tunnel node resolution failed", "transport", transport, "remote_ip", remoteIP, "agent_id", agentIdentity)
		return
	}

	yamuxSess, err := yamux.Client(conn, NewYamuxConfig(s.keepAliveInterval))
	if err != nil {
		s.logger.Warn("tunnel yamux init failed", "node_id", nodeID, "transport", transport, "error", err.Error())
		return
	}
	peerSerial, peerExpiresAt := extractPeerCertInfo(cs)
	bounded := NewSession(yamuxSess, s.maxStreamsPerNode)
	subProxySrv, subProxyDone := s.startSubProxyServer(nodeID, agentIdentity, peerSerial, yamuxSess)

	token := s.registry.RegisterWithCertInfo(nodeID, agentIdentity, transport, remoteIP, peerSerial, peerExpiresAt, bounded)
	connected := false

	defer func() {
		if s.registry.Unregister(nodeID, token) && connected {
			s.logger.Info("reverse tunnel disconnected", "node_id", nodeID, "agent_id", agentIdentity, "transport", transport)
		}
		if subProxySrv != nil {
			shutCtx, shutCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			if err := subProxySrv.Shutdown(shutCtx); err != nil {
				_ = subProxySrv.Close()
			}
			shutCancel()
		}
		_ = bounded.Close()
		if subProxyDone != nil {
			<-subProxyDone
		}
	}()

	// Re-check revocation after registration so any revocation committed between
	// the initial handshake check and RegisterWithSerial drops synchronously with zero window.
	if s.checkPeerCertRevoked(ctx, cs, transport, remoteIP, agentIdentity) {
		return
	}
	connected = true
	s.logger.Info("reverse tunnel connected", "node_id", nodeID, "agent_id", agentIdentity, "transport", transport, "remote_ip", remoteIP, "cert_serial", peerSerial)

	select {
	case <-bounded.CloseChan():
	case <-ctx.Done():
	}
}

func (s *Server) serveMTLSProbeConn(
	ctx context.Context,
	conn net.Conn,
	cs tls.ConnectionState,
	transport string,
	remoteIP string,
) {
	defer func() { _ = conn.Close() }()

	agentIdentity, err := ExtractVerifiedAgentIdentity(cs)
	if err != nil {
		s.logger.Warn("tunnel probe peer rejected", "transport", transport, "remote_ip", remoteIP, "error", err.Error())
		return
	}
	if s.checkPeerCertRevoked(ctx, cs, transport, remoteIP, agentIdentity) {
		return
	}
	resolveCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
	nodeID, err := s.resolveNode(resolveCtx, agentIdentity)
	cancel()
	if err != nil || nodeID <= 0 {
		s.logger.Warn("tunnel probe node resolution failed", "transport", transport, "remote_ip", remoteIP, "agent_id", agentIdentity)
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(s.handshakeTimeout))
	_, _ = conn.Write([]byte{1})
}

func (s *Server) outerTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			snap := s.tlsSnap.Load()
			if snap == nil {
				return nil, fmt.Errorf("%w: tunnel TLS credentials not loaded", ErrInvalidConfig)
			}
			if slices.Contains(hello.SupportedProtos, ALPNTunnel) {
				return s.strictMTLSConfig(snap, []string{ALPNTunnel}), nil
			}
			if slices.Contains(hello.SupportedProtos, ALPNTunnelProbe) {
				return s.strictMTLSConfig(snap, []string{ALPNTunnelProbe}), nil
			}
			return &tls.Config{
				MinVersion:             tls.VersionTLS13,
				Certificates:           []tls.Certificate{snap.serverCert},
				ClientAuth:             tls.NoClientCert,
				NextProtos:             []string{"http/1.1"},
				SessionTicketsDisabled: true,
			}, nil
		},
	}
}

func (s *Server) strictMTLSConfig(snap *serverTLSSnapshot, nextProtos []string) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{snap.serverCert},
		ClientCAs:              snap.caPool,
		ClientAuth:             tls.RequireAndVerifyClientCert,
		NextProtos:             nextProtos,
		SessionTicketsDisabled: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			_, err := ExtractVerifiedAgentIdentity(cs)
			return err
		},
	}
}

func (s *Server) buildHTTPMux(runCtx context.Context) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(PathTunnelWS, func(w http.ResponseWriter, r *http.Request) {
		s.handleWebSocketTunnel(runCtx, w, r)
	})
	mux.HandleFunc(PathEnroll, s.handleEnrollHTTP)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeTunnelJSONError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
	return mux
}

func (s *Server) handleWebSocketTunnel(runCtx context.Context, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeTunnelJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	// Register on s.wg under s.mu BEFORE websocket.Accept hijacks the connection so
	// Server.Serve drains active WSS tunnel sessions cleanly without racing s.wg.Wait().
	s.mu.Lock()
	if s.closing || runCtx.Err() != nil {
		s.mu.Unlock()
		writeTunnelJSONError(w, http.StatusServiceUnavailable, "tunnel_unavailable", "tunnel server is shutting down")
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	snap := s.tlsSnap.Load()
	if snap == nil {
		writeTunnelJSONError(w, http.StatusServiceUnavailable, "tunnel_unavailable", "tunnel TLS credentials unavailable")
		return
	}

	remoteIP := s.clientIPFromRequest(r)
	releaseHS, ok := s.acquirePendingHandshake(s.wssHandshakeSem, remoteIP, false)
	if !ok {
		writeTunnelJSONError(w, http.StatusServiceUnavailable, "tunnel_busy", "too many concurrent tunnel handshakes")
		return
	}
	defer releaseHS()

	wsConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return
	}
	// Cap incoming WebSocket message size strictly during unauthenticated inner mTLS
	// handshake to prevent single-frame OOM amplification; lift only after mTLS succeeds.
	wsConn.SetReadLimit(wsHandshakeReadLimit)

	sessCtx, cancelSess := context.WithCancel(runCtx)
	defer cancelSess()
	wsNetConn := websocket.NetConn(sessCtx, wsConn, websocket.MessageBinary)
	defer func() { _ = wsNetConn.Close() }()

	// Run end-to-end TLS 1.3 mTLS inside the WebSocket stream so intermediate L7
	// proxies (nginx/CDN) cannot inspect traffic or forge agent identities.
	innerTLS := tls.Server(wsNetConn, s.strictMTLSConfig(snap, nil))
	hsCtx, hsCancel := context.WithTimeout(sessCtx, s.handshakeTimeout)
	err = innerTLS.HandshakeContext(hsCtx)
	hsCancel()
	releaseHS()
	if err != nil {
		s.logger.Warn("wss inner mTLS handshake failed", "remote_ip", remoteIP, "error", err.Error())
		return
	}
	wsConn.SetReadLimit(wsAuthenticatedReadLimit)
	if r.URL.Query().Get("probe") == "1" {
		s.serveMTLSProbeConn(sessCtx, innerTLS, innerTLS.ConnectionState(), TransportWSS, remoteIP)
		return
	}
	s.serveVerifiedTunnelConn(sessCtx, innerTLS, innerTLS.ConnectionState(), TransportWSS, remoteIP)
}

func (s *Server) trackUnauthHTTPConn(conn net.Conn, state http.ConnState) {
	if conn == nil {
		return
	}
	switch state {
	case http.StateNew:
		remoteIP := remoteIPString(conn.RemoteAddr())
		// Behind an explicitly trusted reverse proxy, all peers share the proxy socket
		// address, so exempt the proxy from the per-IP socket cap while retaining the
		// global cap and the post-header enrollLimiter keyed on the real client IP.
		exemptPerIP := s.trustProxyClient && ratelimit.IsTrustedProxyRemote(remoteIP, s.trustedProxies)
		key := handshakeIPBucketKey(remoteIP)
		s.unauthHTTPMu.Lock()
		if len(s.unauthHTTPConns) >= s.maxUnauthHTTPConns || (!exemptPerIP && s.unauthHTTPByIP[key] >= s.maxUnauthHTTPPerIP) {
			s.unauthHTTPMu.Unlock()
			_ = conn.Close()
			return
		}
		s.unauthHTTPConns[conn] = key
		s.unauthHTTPByIP[key]++
		s.unauthHTTPMu.Unlock()
	case http.StateHijacked, http.StateClosed:
		s.unauthHTTPMu.Lock()
		if key, ok := s.unauthHTTPConns[conn]; ok {
			delete(s.unauthHTTPConns, conn)
			if cur := s.unauthHTTPByIP[key]; cur <= 1 {
				delete(s.unauthHTTPByIP, key)
			} else {
				s.unauthHTTPByIP[key] = cur - 1
			}
		}
		s.unauthHTTPMu.Unlock()
	}
}

func (s *Server) handleEnrollHTTP(w http.ResponseWriter, r *http.Request) {
	setTunnelSecurityHeaders(w)
	w.Header().Set("Connection", "close")
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(defaultEnrollDeadline)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)

	remoteIP := s.clientIPFromRequest(r)
	if allowed, retryAfter := s.enrollLimiter.Allow(remoteIP); !allowed {
		secs := int(retryAfter.Seconds())
		if retryAfter > 0 && time.Duration(secs)*time.Second < retryAfter {
			secs++
		}
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
		writeTunnelJSONError(w, http.StatusTooManyRequests, "rate_limited", "too many enrollment attempts")
		return
	}
	if s.enrollHandler == nil {
		writeTunnelJSONError(w, http.StatusServiceUnavailable, "enrollment_unavailable", "agent enrollment is not enabled")
		return
	}
	if r.Method == http.MethodGet {
		snap := s.tlsSnap.Load()
		if snap == nil || len(snap.caCertPEM) == 0 || len(snap.enrollCertPEM) == 0 {
			writeTunnelJSONError(w, http.StatusServiceUnavailable, "enrollment_unavailable", "enrollment certificates unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(EnrollInfoResponse{
			CACertPEM:     string(snap.caCertPEM),
			EnrollCertPEM: string(snap.enrollCertPEM),
		})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		writeTunnelJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	req, err := s.decodeEnrollRequest(w, r)
	if err != nil {
		writeTunnelJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	resp, statusCode, errCode, err := s.enrollHandler(r.Context(), req, remoteIP)
	if err != nil {
		if statusCode == 0 {
			statusCode = http.StatusUnauthorized
		}
		if errCode == "" {
			errCode = "unauthorized"
		}
		writeTunnelJSONError(w, statusCode, errCode, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) decodeEnrollRequest(w http.ResponseWriter, r *http.Request) (EnrollRequest, error) {
	limited := http.MaxBytesReader(w, r.Body, maxEnrollBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return EnrollRequest{}, errors.New("request body unreadable or exceeds limit")
	}

	var encWire encryptedEnrollRequestWire
	if encDec := json.NewDecoder(bytes.NewReader(raw)); encDec.Decode(&encWire) == nil && encWire.EncryptedEnvelope != nil {
		// Ensure strict top-level JSON with no extra fields or trailing tokens.
		var strictEnc encryptedEnrollRequestWire
		sdec := json.NewDecoder(bytes.NewReader(raw))
		sdec.DisallowUnknownFields()
		if err := sdec.Decode(&strictEnc); err != nil {
			return EnrollRequest{}, errors.New("malformed encrypted enrollment envelope")
		}
		var trailing any
		if err := sdec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return EnrollRequest{}, errors.New("unexpected trailing JSON data")
		}
		snap := s.tlsSnap.Load()
		if snap == nil {
			return EnrollRequest{}, errors.New("server enrollment key unavailable")
		}
		plain, err := OpenEnrollRequest(strictEnc.EncryptedEnvelope, snap.serverCert.PrivateKey, snap.caFP)
		if err != nil {
			return EnrollRequest{}, err
		}
		defer crypto.SecureZero(plain)
		raw = plain
	}

	var req EnrollRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return EnrollRequest{}, errors.New("malformed JSON request body")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return EnrollRequest{}, errors.New("unexpected trailing JSON data")
	}
	return req, nil
}

func (s *Server) clientIPFromRequest(r *http.Request) string {
	return ratelimit.ClientIP(r, s.trustProxyClient, s.trustedProxies...)
}

func buildServerTLSSnapshot(caCertPEM, serverCertPEM, serverKeyPEM []byte) (*serverTLSSnapshot, error) {
	keyCopy := append([]byte(nil), serverKeyPEM...)
	defer crypto.SecureZero(keyCopy)

	caPool := x509.NewCertPool()
	var caDERs [][]byte
	rest := caCertPEM
	for len(bytes.TrimSpace(rest)) > 0 {
		block, next := parseNextCertBlock(rest)
		if block == nil {
			return nil, fmt.Errorf("%w: invalid CA PEM", pki.ErrInvalidPEM)
		}
		rest = next
		cert, err := x509.ParseCertificate(block)
		if err != nil || !cert.IsCA {
			return nil, fmt.Errorf("%w: invalid CA certificate", pki.ErrInvalidConfig)
		}
		caPool.AddCert(cert)
		caDERs = append(caDERs, block)
	}
	if len(caDERs) == 0 {
		return nil, fmt.Errorf("%w: empty CA bundle", pki.ErrInvalidPEM)
	}

	certPair, err := tls.X509KeyPair(serverCertPEM, keyCopy)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid tunnel server cert/key pair", pki.ErrInvalidPEM)
	}
	// Append CA certificate(s) to the presented server chain so direct enrollment
	// clients can cryptographically verify the pinned CA SHA-256 fingerprint.
	certPair.Certificate = append(certPair.Certificate, caDERs...)
	caFP, err := pki.CAFingerprintSHA256FromPEM(caCertPEM)
	if err != nil {
		return nil, err
	}
	return &serverTLSSnapshot{
		caPool:        caPool,
		serverCert:    certPair,
		caCertPEM:     append([]byte(nil), caCertPEM...),
		enrollCertPEM: append([]byte(nil), serverCertPEM...),
		caFP:          caFP,
	}, nil
}

func setTunnelSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeTunnelJSONError(w http.ResponseWriter, status int, code, msg string) {
	setTunnelSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": msg,
	})
}

func remoteIPString(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

type chanListener struct {
	addr   net.Addr
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newChanListener(addr net.Addr) *chanListener {
	return &chanListener{
		addr:   addr,
		conns:  make(chan net.Conn, 64),
		closed: make(chan struct{}),
	}
}

func (l *chanListener) Enqueue(c net.Conn) error {
	select {
	case <-l.closed:
		return net.ErrClosed
	case l.conns <- c:
		return nil
	default:
		return errors.New("tunnel http accept queue full")
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case c := <-l.conns:
		return c, nil
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() {
		close(l.closed)
		for {
			select {
			case c := <-l.conns:
				_ = c.Close()
			default:
				return
			}
		}
	})
	return nil
}

func (l *chanListener) Addr() net.Addr {
	return l.addr
}
