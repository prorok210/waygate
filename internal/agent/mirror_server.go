package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	// MaxMirrorsPerNode caps simultaneously managed mirrors per node agent.
	MaxMirrorsPerNode = 16

	defaultMirrorRateRPS   = 60.0
	defaultMirrorRateBurst = 120.0
	defaultProxyTimeout    = 30 * time.Second
	mirrorRateTTL          = 5 * time.Minute
	maxMirrorRateEntries   = 4096
)

var (
	// ErrMirrorValidation is returned when a mirror sync payload contains invalid domain, port, prefix, or certificate inputs.
	ErrMirrorValidation = errors.New("mirror validation failed")
	// ErrMirrorBind is returned when pre-binding a dedicated mirror port fails (triggering rollback).
	ErrMirrorBind = errors.New("mirror listener bind failed")
)

// MirrorDialFunc opens a reverse-proxy stream from waygate-agent to waygated.
type MirrorDialFunc func(ctx context.Context) (net.Conn, error)

// MirrorListenFunc optionally overrides net.Listen for deterministic tests.
type MirrorListenFunc func(ctx context.Context, network, address string) (net.Listener, error)

// MirrorServerConfig configures the agent-side HTTPS subscription mirror listener manager.
type MirrorServerConfig struct {
	StateDir       string
	ListenHost     string
	DialSubProxy   MirrorDialFunc
	ListenFn       MirrorListenFunc
	Clock          func() time.Time
	ErrorLog       *log.Logger
	RateLimitRPS   float64
	RateLimitBurst float64
	ProxyTimeout   time.Duration
}

type compiledMirror struct {
	item            proto.MirrorSyncItem
	tlsCert         *tls.Certificate
	certNotAfter    *string
	canonicalOrigin string
	hostHeader      string
}

type mirrorPortServer struct {
	port    int
	rawLn   net.Listener
	httpSrv *http.Server
}

// MirrorServer hosts multi-domain TLS 1.2+ subscription mirror listeners on dedicated TCP ports
// and reverse-proxies allowed subscription and /healthz requests back to waygated over DialSubProxy.
type MirrorServer struct {
	stateDir     string
	listenHost   string
	dialSubProxy MirrorDialFunc
	listenFn     MirrorListenFunc
	clock        func() time.Time
	errorLog     *log.Logger
	proxyTimeout time.Duration

	transport  *http.Transport
	httpClient *http.Client
	limiter    *mirrorIPRateLimiter

	applyMu sync.Mutex

	mu             sync.RWMutex
	orderedMirrors []*compiledMirror
	mirrorsByPort  map[int]map[string]*compiledMirror
	listeners      map[int]*mirrorPortServer
	portErrors     map[int]string
	closed         bool
}

// NewMirrorServer constructs an agent-side HTTPS mirror manager.
func NewMirrorServer(cfg MirrorServerConfig) *MirrorServer {
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}
	listenFn := cfg.ListenFn
	if listenFn == nil {
		listenFn = func(ctx context.Context, network, address string) (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, network, address) // #nosec G102 -- explicit external HTTPS mirror bind on configured port
		}
	}
	rps := cfg.RateLimitRPS
	if rps <= 0 {
		rps = defaultMirrorRateRPS
	}
	burst := cfg.RateLimitBurst
	if burst <= 0 {
		burst = defaultMirrorRateBurst
	}
	proxyTimeout := cfg.ProxyTimeout
	if proxyTimeout <= 0 {
		proxyTimeout = defaultProxyTimeout
	}

	dialFn := cfg.DialSubProxy
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			if dialFn == nil {
				return nil, errors.New("mirror reverse proxy dialer is not configured")
			}
			return dialFn(ctx)
		},
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: proxyTimeout,
		DisableCompression:    true,
	}

	return &MirrorServer{
		stateDir:      strings.TrimSpace(cfg.StateDir),
		listenHost:    strings.TrimSpace(cfg.ListenHost),
		dialSubProxy:  dialFn,
		listenFn:      listenFn,
		clock:         clock,
		errorLog:      errLog,
		proxyTimeout:  proxyTimeout,
		transport:     tr,
		httpClient:    &http.Client{Transport: tr},
		limiter:       newMirrorIPRateLimiter(rps, burst),
		mirrorsByPort: make(map[int]map[string]*compiledMirror),
		listeners:     make(map[int]*mirrorPortServer),
		portErrors:    make(map[int]string),
	}
}

// Start restores previously persisted mirrors from StateDir and starts listeners independently per port.
func (m *MirrorServer) Start(ctx context.Context) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	items, err := loadPersistedMirrorItems(m.stateDir)
	if err != nil || len(items) == 0 {
		return err
	}
	compiled, byPort, portErrs := compileMirrorsBestEffort(items)
	bound := make(map[int]net.Listener)
	for port := range byPort {
		ln, bindErr := m.listenFn(ctx, "tcp", m.bindAddress(port))
		if bindErr != nil {
			portErrs[port] = SanitizeError(bindErr)
			continue
		}
		bound[port] = ln
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		closeRawListeners(bound)
		return nil
	}
	m.orderedMirrors = compiled
	m.mirrorsByPort = byPort
	m.portErrors = portErrs
	for port, ln := range bound {
		m.listeners[port] = m.startPortServerLocked(port, ln)
	}
	m.mu.Unlock()
	return nil
}

// Apply validates the desired mirror set, pre-binds any newly needed ports before mutating
// running listeners or persisted disk state, and rolls back automatically on failure.
func (m *MirrorServer) Apply(ctx context.Context, items []proto.MirrorSyncItem) ([]proto.MirrorRuntimeStatus, error) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	compiled, byPort, err := compileMirrorsStrict(items)
	if err != nil {
		return nil, err
	}

	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return nil, errors.New("mirror server is closed")
	}
	existingPorts := make(map[int]struct{}, len(m.listeners))
	for port := range m.listeners {
		existingPorts[port] = struct{}{}
	}
	m.mu.RUnlock()

	newListeners, err := m.preBindMissingPorts(ctx, byPort, existingPorts)
	if err != nil {
		return nil, err
	}

	normItems := make([]proto.MirrorSyncItem, len(compiled))
	for i, cm := range compiled {
		normItems[i] = cm.item
	}
	if err := persistMirrorState(m.stateDir, normItems); err != nil {
		closeRawListeners(newListeners)
		return nil, err
	}

	staleServers := m.swapListenersAndConfig(compiled, byPort, newListeners)
	shutdownPortServers(staleServers)
	return m.Statuses(), nil
}

// Statuses returns runtime status entries for all mirrors currently managed by MirrorServer.
func (m *MirrorServer) Statuses() []proto.MirrorRuntimeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]proto.MirrorRuntimeStatus, 0, len(m.orderedMirrors))
	for _, cm := range m.orderedMirrors {
		port := cm.item.ListenPort
		_, running := m.listeners[port]
		lastErr := m.portErrors[port]
		if !running && lastErr == "" {
			lastErr = "listener not running"
		}
		out = append(out, proto.MirrorRuntimeStatus{
			ID:           cm.item.ID,
			Domain:       cm.item.Domain,
			ListenPort:   port,
			Running:      running,
			CertNotAfter: cm.certNotAfter,
			LastError:    lastErr,
		})
	}
	return out
}

// BoundAddr returns the actual bound TCP address (host:port) for the requested logical listen port.
func (m *MirrorServer) BoundAddr(port int) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if ps, ok := m.listeners[port]; ok && ps.rawLn != nil {
		return ps.rawLn.Addr().String()
	}
	return ""
}

// CloseUpstreamIdleConnections closes cached reverse-proxy HTTP connections over yamux,
// ensuring stale sockets are dropped immediately when the tunnel session reconnects.
func (m *MirrorServer) CloseUpstreamIdleConnections() {
	if m != nil && m.transport != nil {
		m.transport.CloseIdleConnections()
	}
}

// Close shuts down all mirror HTTPS listeners and closes upstream idle proxy connections.
func (m *MirrorServer) Close(ctx context.Context) {
	if m == nil {
		return
	}
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	m.mu.Lock()
	m.closed = true
	toStop := make([]*mirrorPortServer, 0, len(m.listeners))
	for port, ps := range m.listeners {
		toStop = append(toStop, ps)
		delete(m.listeners, port)
	}
	m.mirrorsByPort = make(map[int]map[string]*compiledMirror)
	m.orderedMirrors = nil
	m.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	for _, ps := range toStop {
		_ = ps.httpSrv.Shutdown(ctx)
	}
	m.CloseUpstreamIdleConnections()
}

func (m *MirrorServer) bindAddress(port int) string {
	if m.listenHost == "" {
		return fmt.Sprintf(":%d", port)
	}
	return net.JoinHostPort(m.listenHost, strconv.Itoa(port))
}

func (m *MirrorServer) preBindMissingPorts(
	ctx context.Context,
	byPort map[int]map[string]*compiledMirror,
	existing map[int]struct{},
) (map[int]net.Listener, error) {
	bound := make(map[int]net.Listener)
	for port := range byPort {
		if _, ok := existing[port]; ok {
			continue
		}
		ln, err := m.listenFn(ctx, "tcp", m.bindAddress(port))
		if err != nil {
			closeRawListeners(bound)
			return nil, fmt.Errorf("%w: port %d: %s", ErrMirrorBind, port, SanitizeError(err))
		}
		bound[port] = ln
	}
	return bound, nil
}

func (m *MirrorServer) swapListenersAndConfig(
	compiled []*compiledMirror,
	byPort map[int]map[string]*compiledMirror,
	newListeners map[int]net.Listener,
) []*mirrorPortServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	var stale []*mirrorPortServer
	for port, ps := range m.listeners {
		if _, needed := byPort[port]; !needed {
			stale = append(stale, ps)
			delete(m.listeners, port)
			delete(m.portErrors, port)
		}
	}
	m.orderedMirrors = compiled
	m.mirrorsByPort = byPort
	for port, ln := range newListeners {
		delete(m.portErrors, port)
		m.listeners[port] = m.startPortServerLocked(port, ln)
	}
	return stale
}

func (m *MirrorServer) startPortServerLocked(port int, ln net.Listener) *mirrorPortServer {
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			return m.lookupCertificate(port, hello.ServerName)
		},
	}
	httpSrv := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { m.servePortHTTP(port, w, r) }),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          m.errorLog,
	}
	ps := &mirrorPortServer{port: port, rawLn: ln, httpSrv: httpSrv}
	tlsLn := tls.NewListener(ln, tlsCfg)
	go func() {
		if err := httpSrv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			if cur, ok := m.listeners[port]; ok && cur == ps {
				delete(m.listeners, port)
				m.portErrors[port] = SanitizeError(err)
			}
			m.mu.Unlock()
			m.errorLog.Printf("mirror listener port %d stopped: %s", port, SanitizeError(err))
		}
	}()
	return ps
}

func (m *MirrorServer) lookupCertificate(port int, serverName string) (*tls.Certificate, error) {
	domain := normalizeMirrorDomain(serverName)
	if domain == "" {
		return nil, errors.New("mirror TLS SNI server name is required")
	}
	cm := m.lookupMirror(port, domain)
	if cm == nil {
		return nil, fmt.Errorf("unknown mirror domain %q on port %d", domain, port)
	}
	return cm.tlsCert, nil
}

func (m *MirrorServer) lookupMirror(port int, domain string) *compiledMirror {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if portMap, ok := m.mirrorsByPort[port]; ok {
		return portMap[domain]
	}
	return nil
}

func (m *MirrorServer) servePortHTTP(port int, w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil {
		http.Error(w, "tls required", http.StatusUpgradeRequired)
		return
	}
	sni := normalizeMirrorDomain(r.TLS.ServerName)
	cm := m.lookupMirror(port, sni)
	if cm == nil {
		http.NotFound(w, r)
		return
	}
	if !hostHeaderMatchesMirror(r.Host, sni, port) {
		http.Error(w, "misdirected request", http.StatusMisdirectedRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !isAllowedMirrorPath(r.URL.Path, cm.item.SubPrefix) {
		http.NotFound(w, r)
		return
	}

	clientIP := extractClientPeerIP(r.RemoteAddr)
	if !m.limiter.Allow(clientIP, m.clock()) {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	m.forwardOverTunnel(w, r, cm, clientIP)
}

func (m *MirrorServer) forwardOverTunnel(w http.ResponseWriter, r *http.Request, cm *compiledMirror, clientIP string) {
	upCtx, cancel := context.WithTimeout(r.Context(), m.proxyTimeout)
	defer cancel()

	upReq, err := http.NewRequestWithContext(upCtx, r.Method, "http://mirror.internal/", nil)
	if err != nil {
		http.Error(w, "invalid proxy request", http.StatusBadRequest)
		return
	}
	upReq.URL = &url.URL{
		Scheme:   "http",
		Host:     cm.hostHeader,
		Path:     r.URL.Path,
		RawPath:  r.URL.RawPath,
		RawQuery: r.URL.RawQuery,
	}
	upReq.Host = cm.hostHeader

	copyMirrorRequestHeaders(upReq.Header, r.Header)
	upReq.Header.Set("X-Waygate-Mirror-Origin", cm.canonicalOrigin)
	upReq.Header.Set("X-Forwarded-Proto", "https")
	upReq.Header.Set("X-Forwarded-Host", cm.hostHeader)
	if clientIP != "" {
		upReq.Header.Set("X-Forwarded-For", clientIP)
	}

	resp, err := m.httpClient.Do(upReq) // #nosec G704 -- httpClient.Transport uses dialSubProxy over yamux rather than arbitrary outbound hosts
	if err != nil {
		http.Error(w, "mirror upstream unavailable", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	copyMirrorResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func compileMirrorsStrict(items []proto.MirrorSyncItem) ([]*compiledMirror, map[int]map[string]*compiledMirror, error) {
	if len(items) > MaxMirrorsPerNode {
		return nil, nil, fmt.Errorf("%w: exceeds max %d mirrors per node", ErrMirrorValidation, MaxMirrorsPerNode)
	}
	compiled := make([]*compiledMirror, 0, len(items))
	byPort := make(map[int]map[string]*compiledMirror)
	seenIDs := make(map[int64]struct{}, len(items))

	for _, raw := range items {
		cm, err := compileMirrorItem(raw)
		if err != nil {
			return nil, nil, err
		}
		if _, dup := seenIDs[cm.item.ID]; dup {
			return nil, nil, fmt.Errorf("%w: duplicate mirror id %d", ErrMirrorValidation, cm.item.ID)
		}
		seenIDs[cm.item.ID] = struct{}{}

		portMap := byPort[cm.item.ListenPort]
		if portMap == nil {
			portMap = make(map[string]*compiledMirror)
			byPort[cm.item.ListenPort] = portMap
		}
		if _, dup := portMap[cm.item.Domain]; dup {
			return nil, nil, fmt.Errorf("%w: duplicate domain %s on port %d", ErrMirrorValidation, cm.item.Domain, cm.item.ListenPort)
		}
		portMap[cm.item.Domain] = cm
		compiled = append(compiled, cm)
	}
	return compiled, byPort, nil
}

func compileMirrorsBestEffort(items []proto.MirrorSyncItem) ([]*compiledMirror, map[int]map[string]*compiledMirror, map[int]string) {
	compiled := make([]*compiledMirror, 0, len(items))
	byPort := make(map[int]map[string]*compiledMirror)
	portErrs := make(map[int]string)
	for _, raw := range items {
		cm, err := compileMirrorItem(raw)
		if err != nil {
			if raw.ListenPort > 0 {
				portErrs[raw.ListenPort] = SanitizeError(err)
			}
			continue
		}
		portMap := byPort[cm.item.ListenPort]
		if portMap == nil {
			portMap = make(map[string]*compiledMirror)
			byPort[cm.item.ListenPort] = portMap
		}
		portMap[cm.item.Domain] = cm
		compiled = append(compiled, cm)
	}
	return compiled, byPort, portErrs
}

func compileMirrorItem(raw proto.MirrorSyncItem) (*compiledMirror, error) {
	domain := normalizeMirrorDomain(raw.Domain)
	if raw.ID <= 0 || !isValidMirrorDomain(domain) {
		return nil, fmt.Errorf("%w: invalid mirror id or domain", ErrMirrorValidation)
	}
	mode := strings.TrimSpace(raw.ListenMode)
	if mode == "" {
		mode = proto.MirrorListenModeDedicatedPort
	}
	if mode != proto.MirrorListenModeDedicatedPort {
		return nil, fmt.Errorf("%w: unsupported listen_mode %q", ErrMirrorValidation, mode)
	}
	if raw.ListenPort < 1 || raw.ListenPort > 65535 {
		return nil, fmt.Errorf("%w: invalid listen_port %d", ErrMirrorValidation, raw.ListenPort)
	}
	subPrefix := strings.Trim(strings.TrimSpace(raw.SubPrefix), "/")
	if subPrefix == "" || strings.Contains(subPrefix, "..") || strings.ContainsAny(subPrefix, " \t\r\n?\\") {
		return nil, fmt.Errorf("%w: invalid sub_prefix", ErrMirrorValidation)
	}

	tlsCert, err := tls.X509KeyPair([]byte(raw.CertPEM), []byte(raw.KeyPEM))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cert/key PEM: %s", ErrMirrorValidation, SanitizeError(err))
	}
	var certNotAfter *string
	if len(tlsCert.Certificate) > 0 {
		leaf, perr := x509.ParseCertificate(tlsCert.Certificate[0])
		if perr != nil {
			return nil, fmt.Errorf("%w: invalid X.509 leaf cert: %s", ErrMirrorValidation, SanitizeError(perr))
		}
		tlsCert.Leaf = leaf
		ts := leaf.NotAfter.UTC().Format(time.RFC3339)
		certNotAfter = &ts
	}

	hostHeader := domain
	canonicalOrigin := "https://" + domain
	if raw.ListenPort != 443 {
		hostHeader = net.JoinHostPort(domain, strconv.Itoa(raw.ListenPort))
		canonicalOrigin = "https://" + hostHeader
	}

	return &compiledMirror{
		item: proto.MirrorSyncItem{
			ID:         raw.ID,
			Domain:     domain,
			ListenMode: mode,
			ListenPort: raw.ListenPort,
			CertPEM:    raw.CertPEM,
			KeyPEM:     raw.KeyPEM,
			SubPrefix:  subPrefix,
		},
		tlsCert:         &tlsCert,
		certNotAfter:    certNotAfter,
		canonicalOrigin: canonicalOrigin,
		hostHeader:      hostHeader,
	}, nil
}

func normalizeMirrorDomain(raw string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
}

func isValidMirrorDomain(domain string) bool {
	if domain == "" || len(domain) > 253 || !strings.Contains(domain, ".") {
		return false
	}
	if strings.ContainsAny(domain, "/*: \t\r\n?#") {
		return false
	}
	return net.ParseIP(domain) == nil
}

func hostHeaderMatchesMirror(rawHost, expectedDomain string, listenPort int) bool {
	trimmed := strings.TrimSpace(rawHost)
	if trimmed == "" {
		return false
	}
	host := trimmed
	portPart := ""
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		host = h
		portPart = p
	}
	if normalizeMirrorDomain(host) != expectedDomain {
		return false
	}
	if portPart == "" || portPart == "443" {
		return true
	}
	return portPart == strconv.Itoa(listenPort)
}

func isAllowedMirrorPath(reqPath, subPrefix string) bool {
	if reqPath == "" || strings.Contains(reqPath, "..") || strings.ContainsRune(reqPath, '\\') {
		return false
	}
	if reqPath == "/healthz" {
		return true
	}
	base := "/" + subPrefix
	return reqPath == base || strings.HasPrefix(reqPath, base+"/")
}

func extractClientPeerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return ""
}

func copyMirrorRequestHeaders(dst, src http.Header) {
	for _, key := range []string{
		"Accept",
		"Accept-Encoding",
		"Accept-Language",
		"User-Agent",
		"If-None-Match",
		"If-Modified-Since",
	} {
		for _, v := range src.Values(key) {
			dst.Add(key, v)
		}
	}
}

func copyMirrorResponseHeaders(dst, src http.Header) {
	for k, vals := range src {
		if isHopByHopHeader(k) {
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func isHopByHopHeader(k string) bool {
	switch strings.ToLower(k) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}

func closeRawListeners(listeners map[int]net.Listener) {
	for _, ln := range listeners {
		_ = ln.Close()
	}
}

func shutdownPortServers(servers []*mirrorPortServer) {
	if len(servers) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, ps := range servers {
		_ = ps.httpSrv.Shutdown(ctx)
	}
}

type ipRateBucket struct {
	tokens   float64
	lastTick time.Time
}

type mirrorIPRateLimiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	buckets map[string]*ipRateBucket
}

func newMirrorIPRateLimiter(rate, burst float64) *mirrorIPRateLimiter {
	return &mirrorIPRateLimiter{
		rate:    rate,
		burst:   burst,
		buckets: make(map[string]*ipRateBucket),
	}
}

func (l *mirrorIPRateLimiter) Allow(ip string, now time.Time) bool {
	if l == nil || ip == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) >= maxMirrorRateEntries {
		for k, b := range l.buckets {
			if now.Sub(b.lastTick) > mirrorRateTTL {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) >= maxMirrorRateEntries {
			for k := range l.buckets {
				delete(l.buckets, k)
				break
			}
		}
	}

	b, ok := l.buckets[ip]
	if !ok {
		l.buckets[ip] = &ipRateBucket{tokens: l.burst - 1, lastTick: now}
		return true
	}
	elapsed := now.Sub(b.lastTick).Seconds()
	if elapsed > 0 {
		b.tokens = min(l.burst, b.tokens+elapsed*l.rate)
		b.lastTick = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
