package agent

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/subutil"
)

const (
	// MaxMirrorsPerNode caps simultaneously managed mirrors per node agent.
	MaxMirrorsPerNode = 16

	defaultMirrorRateRPS        = 60.0
	defaultMirrorRateBurst      = 120.0
	defaultProxyTimeout         = 30 * time.Second
	defaultUpstreamSemWait      = 2 * time.Second
	defaultMaxUpstreamInFlight  = 24
	defaultMaxSubProxyIdleConns = 4
	defaultSubProxyIdleTimeout  = 10 * time.Second
	mirrorRateTTL               = 5 * time.Minute
	maxMirrorRateEntries        = 4096
	headerHWID                  = "X-HWID"
	headerDeviceWarning         = "X-Waygate-Device-Warning"
	maxMirrorHWIDHeaderLen      = 256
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
	StateDir          string
	ListenHost        string
	DialSubProxy      MirrorDialFunc
	ListenFn          MirrorListenFunc
	LoopbackListenFn  MirrorListenFunc
	HAProxyMirrorPort int
	Clock             func() time.Time
	ErrorLog          *log.Logger
	RateLimitRPS      float64
	RateLimitBurst    float64
	ProxyTimeout      time.Duration
	UpstreamSemWait   time.Duration
	MaxUpstreamConns  int
	StaleCache        *MirrorStaleCacheConfig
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

type acmeChallengeEntry struct {
	listenMode string
	port       int
	cert       *tls.Certificate
	expiresAt  time.Time
	gen        uint64
}

// MirrorServer hosts multi-domain TLS 1.2+ subscription mirror listeners on dedicated TCP ports
// or behind HAProxy (haproxy_sni), and reverse-proxies allowed subscription and /healthz requests
// back to waygated over DialSubProxy.
type MirrorServer struct {
	stateDir           string
	listenHost         string
	dialSubProxy       MirrorDialFunc
	listenFn           MirrorListenFunc
	loopbackListenFn   MirrorListenFunc
	defaultHAProxyPort int
	clock              func() time.Time
	errorLog           *log.Logger
	proxyTimeout       time.Duration
	upstreamSemWait    time.Duration

	transport   *http.Transport
	httpClient  *http.Client
	upstreamSem chan struct{}
	limiter     *mirrorIPRateLimiter
	cache       *mirrorStaleCache

	applyMu sync.Mutex

	mu             sync.RWMutex
	orderedMirrors []*compiledMirror
	mirrorsByPort  map[int]map[string]*compiledMirror
	acmeChallenges map[string]acmeChallengeEntry
	challengeSeq   uint64
	listeners      map[int]*mirrorPortServer
	portErrors     map[int]string
	haProxySrv     *mirrorPortServer
	haProxyPort    int
	haProxyErr     string
	cacheEpoch     uint64
	closed         bool
}

// NewMirrorServer constructs an agent-side HTTPS mirror manager.
func NewMirrorServer(cfg MirrorServerConfig) *MirrorServer {
	cfg = normalizeMirrorServerConfig(cfg)
	dialFn := cfg.DialSubProxy
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			if dialFn == nil {
				return nil, errors.New("mirror reverse proxy dialer is not configured")
			}
			return dialFn(ctx)
		},
		MaxIdleConns:          defaultMaxSubProxyIdleConns * 2,
		MaxIdleConnsPerHost:   defaultMaxSubProxyIdleConns,
		IdleConnTimeout:       defaultSubProxyIdleTimeout,
		ResponseHeaderTimeout: cfg.ProxyTimeout,
		DisableCompression:    true,
	}

	return &MirrorServer{
		stateDir:           strings.TrimSpace(cfg.StateDir),
		listenHost:         strings.TrimSpace(cfg.ListenHost),
		dialSubProxy:       dialFn,
		listenFn:           cfg.ListenFn,
		loopbackListenFn:   cfg.LoopbackListenFn,
		defaultHAProxyPort: cfg.HAProxyMirrorPort,
		clock:              cfg.Clock,
		errorLog:           cfg.ErrorLog,
		proxyTimeout:       cfg.ProxyTimeout,
		upstreamSemWait:    cfg.UpstreamSemWait,
		transport:          tr,
		httpClient:         &http.Client{Transport: tr},
		upstreamSem:        make(chan struct{}, cfg.MaxUpstreamConns),
		limiter:            newMirrorIPRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst),
		cache:              newMirrorStaleCache(cfg.StaleCache),
		mirrorsByPort:      make(map[int]map[string]*compiledMirror),
		acmeChallenges:     make(map[string]acmeChallengeEntry),
		listeners:          make(map[int]*mirrorPortServer),
		portErrors:         make(map[int]string),
	}
}

func normalizeMirrorServerConfig(cfg MirrorServerConfig) MirrorServerConfig {
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.ErrorLog == nil {
		cfg.ErrorLog = log.New(io.Discard, "", 0)
	}
	if cfg.ListenFn == nil {
		cfg.ListenFn = func(ctx context.Context, network, address string) (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, network, address) // #nosec G102 -- explicit external HTTPS mirror bind on configured port
		}
	}
	if cfg.LoopbackListenFn == nil {
		cfg.LoopbackListenFn = func(ctx context.Context, network, address string) (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, network, address)
		}
	}
	if cfg.HAProxyMirrorPort <= 0 || cfg.HAProxyMirrorPort > 65535 {
		cfg.HAProxyMirrorPort = proto.DefaultHAProxyMirrorLoopbackPort
	}
	if cfg.RateLimitRPS <= 0 {
		cfg.RateLimitRPS = defaultMirrorRateRPS
	}
	if cfg.RateLimitBurst <= 0 {
		cfg.RateLimitBurst = defaultMirrorRateBurst
	}
	if cfg.ProxyTimeout <= 0 {
		cfg.ProxyTimeout = defaultProxyTimeout
	}
	if cfg.UpstreamSemWait <= 0 {
		cfg.UpstreamSemWait = defaultUpstreamSemWait
	}
	if cfg.MaxUpstreamConns <= 0 {
		cfg.MaxUpstreamConns = defaultMaxUpstreamInFlight
	}
	return cfg
}

// Start restores previously persisted mirrors from StateDir and starts listeners independently per port/mode.
func (m *MirrorServer) Start(ctx context.Context) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	persisted, err := loadPersistedMirrorState(m.stateDir)
	if err != nil {
		return err
	}
	if len(persisted.Mirrors) == 0 && persisted.HAProxyMirrorPort == 0 {
		return nil
	}
	return m.restorePersistedLocked(ctx, persisted)
}

// ReloadFromDisk reloads persisted mirrors.json and updates routing/certificates in-place.
func (m *MirrorServer) ReloadFromDisk(ctx context.Context) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	persisted, err := loadPersistedMirrorState(m.stateDir)
	if err != nil {
		return err
	}
	if len(persisted.Mirrors) == 0 && len(m.orderedMirrors) == 0 {
		return nil
	}
	_, err = m.applyLocked(ctx, persisted, false)
	return err
}

func (m *MirrorServer) bindPlanBestEffort(
	ctx context.Context,
	plan mirrorBindPlan,
	portErrs map[int]string,
) (bound *preBoundMirrors, haErr string) {
	bound = &preBoundMirrors{
		dedicated:   make(map[int]net.Listener),
		haProxyPort: plan.haProxyPort,
	}
	for port := range plan.dedicatedPorts {
		ln, bindErr := m.listenFn(ctx, "tcp", m.bindAddress(port))
		if bindErr != nil {
			portErrs[port] = SanitizeError(bindErr)
			continue
		}
		bound.dedicated[port] = ln
	}
	if plan.needHAProxy {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(plan.haProxyPort))
		ln, lerr := m.loopbackListenFn(ctx, "tcp", addr)
		if lerr != nil {
			haErr = SanitizeError(lerr)
		} else {
			bound.haProxyLoopbackLn = ln
		}
	}
	return bound, haErr
}

func (m *MirrorServer) restorePersistedLocked(ctx context.Context, persisted proto.SyncMirrorsRequest) error {
	compiled, byPort, portErrs := compileMirrorsBestEffort(persisted.Mirrors)
	m.mu.RLock()
	plan := m.planBindingsLocked(byPort, persisted.HAProxyMirrorPort)
	m.mu.RUnlock()

	bound, haErr := m.bindPlanBestEffort(ctx, plan, portErrs)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		bound.closeAll()
		return nil
	}
	m.orderedMirrors = compiled
	m.mirrorsByPort = byPort
	m.portErrors = portErrs
	m.haProxyErr = haErr
	for port, ln := range bound.dedicated {
		m.listeners[port] = m.startPortServerLocked(port, ln)
	}
	if bound.haProxyLoopbackLn != nil {
		m.startHAProxyLoopbackLocked(plan.haProxyPort, bound.haProxyLoopbackLn)
	}
	m.mu.Unlock()
	return nil
}

// Apply validates the desired mirror set, pre-binds any newly needed ports before mutating
// running listeners or persisted disk state, and rolls back automatically on failure.
func (m *MirrorServer) Apply(ctx context.Context, items []proto.MirrorSyncItem) ([]proto.MirrorRuntimeStatus, error) {
	return m.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{Mirrors: items})
}

// ApplyWithConfig validates and applies mirrors plus optional haproxy_sni loopback settings.
func (m *MirrorServer) ApplyWithConfig(ctx context.Context, req proto.SyncMirrorsRequest) ([]proto.MirrorRuntimeStatus, error) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	return m.applyLocked(ctx, req, true)
}

func (m *MirrorServer) applyLocked(ctx context.Context, req proto.SyncMirrorsRequest, persist bool) ([]proto.MirrorRuntimeStatus, error) {
	compiled, byPort, err := normalizeMirrorItems(req.Mirrors)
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
	hasHAProxy := m.haProxySrv != nil
	curHAProxyPort := m.haProxyPort
	plan := m.planBindingsLocked(byPort, req.HAProxyMirrorPort)
	m.mu.RUnlock()

	bound, err := m.preBindPlan(ctx, plan, existingPorts, hasHAProxy, curHAProxyPort)
	if err != nil {
		return nil, err
	}

	normReq := proto.SyncMirrorsRequest{
		Mirrors:           make([]proto.MirrorSyncItem, len(compiled)),
		HAProxyMirrorPort: plan.haProxyPort,
	}
	for i, cm := range compiled {
		normReq.Mirrors[i] = cm.item
	}
	if persist {
		if err := persistMirrorState(m.stateDir, normReq); err != nil {
			bound.closeAll()
			return nil, err
		}
	}

	staleServers := m.swapListenersAndConfig(compiled, byPort, plan, bound, req.CacheEpoch, req.FlushCache)
	shutdownPortServers(staleServers)
	return m.Statuses(), nil
}

// SetACMEChallenge installs or clears an ephemeral in-memory TLS-ALPN-01 challenge certificate.
// It is never written to mirrors.json and binds ListenPort temporarily if no mirror uses it yet.
func (m *MirrorServer) SetACMEChallenge(
	ctx context.Context,
	req proto.MirrorACMEChallengeRequest,
) (proto.MirrorACMEChallengeResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	domain := normalizeMirrorDomain(req.Domain)
	if !isValidMirrorDomain(domain) {
		return proto.MirrorACMEChallengeResponse{}, fmt.Errorf("%w: invalid domain %q", ErrMirrorValidation, req.Domain)
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case proto.ACMEChallengeActionSet:
		return m.setACMEChallenge(ctx, domain, req)
	case proto.ACMEChallengeActionClear:
		return m.clearACMEChallenge(domain)
	default:
		return proto.MirrorACMEChallengeResponse{}, fmt.Errorf("%w: unsupported challenge action %q", ErrMirrorValidation, req.Action)
	}
}

func parseACMEChallengeInput(req proto.MirrorACMEChallengeRequest) (port int, ttlSec int, pair tls.Certificate, err error) {
	port = req.ListenPort
	if port == 0 {
		port = 443
	}
	if port < 1 || port > 65535 {
		return 0, 0, tls.Certificate{}, fmt.Errorf("%w: listen_port must be in 1..65535", ErrMirrorValidation)
	}
	ttlSec = req.TTLSec
	if ttlSec == 0 {
		ttlSec = proto.MaxACMEChallengeTTLSec
	}
	if ttlSec < 1 || ttlSec > proto.MaxACMEChallengeTTLSec {
		return 0, 0, tls.Certificate{}, fmt.Errorf("%w: ttl_sec must be in 1..%d", ErrMirrorValidation, proto.MaxACMEChallengeTTLSec)
	}
	certPEM := strings.TrimSpace(req.CertPEM)
	keyPEM := strings.TrimSpace(req.KeyPEM)
	if certPEM == "" || keyPEM == "" {
		return 0, 0, tls.Certificate{}, fmt.Errorf("%w: cert_pem and key_pem are required", ErrMirrorValidation)
	}
	pair, parseErr := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if parseErr != nil {
		return 0, 0, tls.Certificate{}, fmt.Errorf("%w: parse challenge TLS keypair: %s", ErrMirrorValidation, SanitizeError(parseErr))
	}
	return port, ttlSec, pair, nil
}

type acmeChallengePlan struct {
	listenMode     string
	bind           mirrorBindPlan
	existingPorts  map[int]struct{}
	hasHAProxy     bool
	curHAProxyPort int
}

func (m *MirrorServer) planACMEChallengeLocked(req proto.MirrorACMEChallengeRequest, port int) (acmeChallengePlan, error) {
	if m.closed {
		return acmeChallengePlan{}, errors.New("mirror server is closed")
	}
	listenMode := strings.TrimSpace(req.ListenMode)
	if listenMode == "" {
		listenMode = m.effectiveChallengeModeLocked(acmeChallengeEntry{port: port})
	}
	if listenMode != proto.MirrorListenModeDedicatedPort &&
		listenMode != proto.MirrorListenModeHAProxySNI {
		return acmeChallengePlan{}, fmt.Errorf("%w: unsupported listen_mode %q", ErrMirrorValidation, listenMode)
	}
	if listenMode == proto.MirrorListenModeHAProxySNI && port != 443 {
		return acmeChallengePlan{}, fmt.Errorf("%w: listen_port must be 443 for %s", ErrMirrorValidation, listenMode)
	}
	bind := mirrorBindPlan{
		dedicatedPorts: make(map[int]struct{}),
		needHAProxy:    listenMode == proto.MirrorListenModeHAProxySNI,
		haProxyPort:    m.resolveHAProxyMirrorPortLocked(req.HAProxyMirrorPort),
	}
	if listenMode == proto.MirrorListenModeDedicatedPort {
		bind.dedicatedPorts[port] = struct{}{}
	}
	return acmeChallengePlan{
		listenMode:     listenMode,
		bind:           bind,
		existingPorts:  m.dedicatedPortSetLocked(),
		hasHAProxy:     m.haProxySrv != nil,
		curHAProxyPort: m.haProxyPort,
	}, nil
}

func (m *MirrorServer) installACMEChallengeLocked(
	domain string,
	listenMode string,
	port, ttlSec int,
	pair tls.Certificate,
	bound *preBoundMirrors,
) (expiresAt time.Time, gen uint64, staleServers []*mirrorPortServer, err error) {
	if m.closed {
		return time.Time{}, 0, nil, errors.New("mirror server is closed")
	}
	if ln := bound.dedicated[port]; ln != nil {
		delete(m.portErrors, port)
		m.listeners[port] = m.startPortServerLocked(port, ln)
	}
	if bound.haProxyLoopbackLn != nil {
		if m.haProxySrv != nil {
			staleServers = append(staleServers, m.haProxySrv)
		}
		m.startHAProxyLoopbackLocked(bound.haProxyPort, bound.haProxyLoopbackLn)
	}
	now := m.clock().UTC()
	expiresAt = now.Add(time.Duration(ttlSec) * time.Second)
	m.challengeSeq++
	gen = m.challengeSeq
	m.pruneExpiredChallengesLocked(now)
	m.acmeChallenges[domain] = acmeChallengeEntry{
		listenMode: listenMode,
		port:       port,
		cert:       &pair,
		expiresAt:  expiresAt,
		gen:        gen,
	}
	return expiresAt, gen, staleServers, nil
}

func (m *MirrorServer) setACMEChallenge(
	ctx context.Context,
	domain string,
	req proto.MirrorACMEChallengeRequest,
) (proto.MirrorACMEChallengeResponse, error) {
	port, ttlSec, pair, err := parseACMEChallengeInput(req)
	if err != nil {
		return proto.MirrorACMEChallengeResponse{}, err
	}

	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	m.mu.RLock()
	plan, err := m.planACMEChallengeLocked(req, port)
	m.mu.RUnlock()
	if err != nil {
		return proto.MirrorACMEChallengeResponse{}, err
	}

	bound, err := m.preBindPlan(ctx, plan.bind, plan.existingPorts, plan.hasHAProxy, plan.curHAProxyPort)
	if err != nil {
		return proto.MirrorACMEChallengeResponse{}, err
	}

	m.mu.Lock()
	expiresAt, gen, staleServers, err := m.installACMEChallengeLocked(domain, plan.listenMode, port, ttlSec, pair, bound)
	m.mu.Unlock()
	if err != nil {
		bound.closeAll()
		return proto.MirrorACMEChallengeResponse{}, err
	}

	shutdownPortServers(staleServers)
	time.AfterFunc(time.Duration(ttlSec)*time.Second, func() {
		m.expireACMEChallenge(domain, gen)
	})

	expStr := expiresAt.Format(time.RFC3339)
	return proto.MirrorACMEChallengeResponse{
		Active:    true,
		Domain:    domain,
		ExpiresAt: &expStr,
	}, nil
}

func (m *MirrorServer) clearACMEChallenge(domain string) (proto.MirrorACMEChallengeResponse, error) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	m.mu.Lock()
	delete(m.acmeChallenges, domain)
	m.pruneExpiredChallengesLocked(m.clock().UTC())
	staleServers := m.reapUnusedChallengeListenersLocked()
	m.mu.Unlock()

	shutdownPortServers(staleServers)
	return proto.MirrorACMEChallengeResponse{
		Active: false,
		Domain: domain,
	}, nil
}

func (m *MirrorServer) expireACMEChallenge(domain string, gen uint64) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	var staleServers []*mirrorPortServer
	entry, ok := m.acmeChallenges[domain]
	if ok && entry.gen == gen {
		delete(m.acmeChallenges, domain)
		staleServers = m.reapUnusedChallengeListenersLocked()
	}
	m.mu.Unlock()

	shutdownPortServers(staleServers)
}

func (m *MirrorServer) reapUnusedChallengeListenersLocked() []*mirrorPortServer {
	plan := m.planBindingsLocked(m.mirrorsByPort, m.haProxyPort)
	var stale []*mirrorPortServer
	for port, ps := range m.listeners {
		if _, needed := plan.dedicatedPorts[port]; !needed {
			stale = append(stale, ps)
			delete(m.listeners, port)
			delete(m.portErrors, port)
		}
	}
	if !plan.needHAProxy && m.haProxySrv != nil {
		stale = append(stale, m.haProxySrv)
		m.haProxySrv = nil
		m.haProxyPort = 0
		m.haProxyErr = ""
	}
	return stale
}

func (m *MirrorServer) pruneExpiredChallengesLocked(now time.Time) {
	for dom, entry := range m.acmeChallenges {
		if !now.Before(entry.expiresAt) {
			delete(m.acmeChallenges, dom)
		}
	}
}

// Statuses returns runtime status entries for all mirrors currently managed by MirrorServer.
func (m *MirrorServer) Statuses() []proto.MirrorRuntimeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]proto.MirrorRuntimeStatus, 0, len(m.orderedMirrors))
	for _, cm := range m.orderedMirrors {
		port := cm.item.ListenPort
		var (
			running bool
			lastErr string
		)
		switch cm.item.ListenMode {
		case proto.MirrorListenModeHAProxySNI:
			running = m.haProxySrv != nil
			lastErr = m.haProxyErr
		default:
			_, running = m.listeners[port]
			lastErr = m.portErrors[port]
		}
		if !running && lastErr == "" {
			lastErr = "listener not running"
		}
		out = append(out, proto.MirrorRuntimeStatus{
			ID:           cm.item.ID,
			Domain:       cm.item.Domain,
			ListenMode:   cm.item.ListenMode,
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

// HAProxyLoopbackAddr returns the loopback PROXY v2 address serving haproxy_sni mirrors, if active.
func (m *MirrorServer) HAProxyLoopbackAddr() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.haProxySrv == nil || m.haProxySrv.rawLn == nil {
		return ""
	}
	return m.haProxySrv.rawLn.Addr().String()
}

// CacheStats returns current occupancy and limits of MirrorServer's bounded stale-if-error cache.
func (m *MirrorServer) CacheStats() MirrorStaleCacheStats {
	if m == nil {
		return MirrorStaleCacheStats{}
	}
	return m.cache.Stats()
}

// FlushCache immediately clears all cached stale mirror responses and bumps in-flight
// token generations so pre-reconnect upstream responses cannot repopulate the cache.
func (m *MirrorServer) FlushCache() {
	if m != nil && m.cache != nil {
		m.cache.Clear()
	}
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
	toStop := make([]*mirrorPortServer, 0, len(m.listeners)+1)
	for port, ps := range m.listeners {
		toStop = append(toStop, ps)
		delete(m.listeners, port)
	}
	if m.haProxySrv != nil {
		toStop = append(toStop, m.haProxySrv)
		m.haProxySrv = nil
	}
	m.mirrorsByPort = make(map[int]map[string]*compiledMirror)
	m.acmeChallenges = make(map[string]acmeChallengeEntry)
	m.orderedMirrors = nil
	m.cache.Clear()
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

func (m *MirrorServer) swapListenersAndConfig(
	compiled []*compiledMirror,
	byPort map[int]map[string]*compiledMirror,
	plan mirrorBindPlan,
	bound *preBoundMirrors,
	cacheEpoch uint64,
	flushCache bool,
) []*mirrorPortServer {
	m.mu.Lock()
	defer m.mu.Unlock()

	invalidatedMirrors := diffInvalidatedMirrorIDs(m.orderedMirrors, compiled)
	var stale []*mirrorPortServer
	m.pruneExpiredChallengesLocked(m.clock().UTC())
	for port, ps := range m.listeners {
		if _, needed := plan.dedicatedPorts[port]; !needed {
			stale = append(stale, ps)
			delete(m.listeners, port)
			delete(m.portErrors, port)
		}
	}
	if (!plan.needHAProxy || (bound != nil && bound.haProxyLoopbackLn != nil)) && m.haProxySrv != nil {
		stale = append(stale, m.haProxySrv)
		m.haProxySrv = nil
		m.haProxyPort = 0
		m.haProxyErr = ""
	}

	m.orderedMirrors = compiled
	m.mirrorsByPort = byPort
	m.applyCacheInvalidationLocked(invalidatedMirrors, cacheEpoch, flushCache)

	if bound != nil {
		for port, ln := range bound.dedicated {
			delete(m.portErrors, port)
			m.listeners[port] = m.startPortServerLocked(port, ln)
		}
		if bound.haProxyLoopbackLn != nil {
			m.startHAProxyLoopbackLocked(bound.haProxyPort, bound.haProxyLoopbackLn)
		}
	}
	return stale
}

func (m *MirrorServer) applyCacheInvalidationLocked(invalidatedMirrors []int64, cacheEpoch uint64, flushCache bool) {
	if flushCache || (cacheEpoch > 0 && m.cacheEpoch > 0 && cacheEpoch != m.cacheEpoch) {
		m.cache.Clear()
	} else {
		for _, mirrorID := range invalidatedMirrors {
			m.cache.DeleteMirror(mirrorID)
		}
	}
	if cacheEpoch > 0 {
		m.cacheEpoch = cacheEpoch
	}
}

func (m *MirrorServer) startPortServerLocked(port int, ln net.Listener) *mirrorPortServer {
	var ps *mirrorPortServer
	ps = m.startHTTPOnListenerLocked(port, ln, ln, func(err error) {
		m.mu.Lock()
		if cur, ok := m.listeners[port]; ok && cur == ps {
			delete(m.listeners, port)
			m.portErrors[port] = SanitizeError(err)
		}
		m.mu.Unlock()
	})
	return ps
}

func (m *MirrorServer) startHTTPOnListenerLocked(
	port int,
	serveLn net.Listener,
	rawLn net.Listener,
	onStopped func(error),
) *mirrorPortServer {
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1", proto.ACMEALPNProto},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			return m.lookupCertificate(port, hello)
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
	ps := &mirrorPortServer{port: port, rawLn: rawLn, httpSrv: httpSrv}
	tlsLn := tls.NewListener(serveLn, tlsCfg)
	go func() {
		if err := httpSrv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			if onStopped != nil {
				onStopped(err)
			}
			m.errorLog.Printf("mirror listener port %d stopped: %s", port, SanitizeError(err))
		}
	}()
	return ps
}

func (m *MirrorServer) lookupCertificate(port int, hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if hello == nil {
		return nil, errors.New("mirror TLS ClientHello is required")
	}
	domain := normalizeMirrorDomain(hello.ServerName)
	if domain == "" {
		return nil, errors.New("mirror TLS SNI server name is required")
	}
	if slices.Contains(hello.SupportedProtos, proto.ACMEALPNProto) {
		cert := m.lookupACMEChallenge(port, domain)
		if cert == nil {
			return nil, fmt.Errorf("no active TLS-ALPN-01 challenge for domain %q on port %d", domain, port)
		}
		return cert, nil
	}
	cm := m.lookupMirror(port, domain)
	if cm == nil {
		return nil, fmt.Errorf("unknown mirror domain %q on port %d", domain, port)
	}
	return cm.tlsCert, nil
}

func (m *MirrorServer) lookupACMEChallenge(port int, domain string) *tls.Certificate {
	m.mu.RLock()
	entry, ok := m.acmeChallenges[domain]
	m.mu.RUnlock()
	if !ok || entry.port != port || entry.cert == nil {
		return nil
	}
	if !m.clock().UTC().Before(entry.expiresAt) {
		return nil
	}
	return entry.cert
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
	if subutil.HasUnsafePath(r.URL) || !isAllowedMirrorPath(r.URL.Path, cm.item.SubPrefix) {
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
	if _, _, err := validateMirrorHWIDHeader(r.Header); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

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

	op := m.beginCacheOp(r, cm)
	defer op.release()

	semTimer := time.NewTimer(m.upstreamSemWait)
	select {
	case m.upstreamSem <- struct{}{}:
		semTimer.Stop()
		defer func() { <-m.upstreamSem }()
	case <-upCtx.Done():
		semTimer.Stop()
		http.Error(w, "mirror upstream busy", http.StatusServiceUnavailable)
		return
	case <-semTimer.C:
		http.Error(w, "mirror upstream busy", http.StatusServiceUnavailable)
		return
	}

	resp, err := m.httpClient.Do(upReq) // #nosec G704 -- httpClient.Transport uses dialSubProxy over yamux rather than arbitrary outbound hosts
	if err != nil {
		m.handleUpstreamError(w, r, op)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	m.handleUpstreamResponse(w, r, resp, op)
}

type mirrorCacheOp struct {
	cm     *compiledMirror
	lookup mirrorCacheLookup
	lease  *mirrorTokenLease
}

func (op *mirrorCacheOp) release() {
	if op != nil && op.lease != nil {
		op.lease.Release()
	}
}

func (m *MirrorServer) beginCacheOp(r *http.Request, cm *compiledMirror) *mirrorCacheOp {
	op := &mirrorCacheOp{cm: cm}
	if m.cache == nil {
		return op
	}
	op.lookup = buildMirrorCacheLookup(r, cm)
	if op.lookup.hasToken {
		op.lease = m.cache.BeginInFlight(op.lookup.tokenHash)
	}
	return op
}

func (m *MirrorServer) handleUpstreamError(w http.ResponseWriter, r *http.Request, op *mirrorCacheOp) {
	if r.Context().Err() == nil && m.serveStaleIfAvailable(w, r, op) {
		return
	}
	http.Error(w, "mirror upstream unavailable", http.StatusBadGateway)
}

func (m *MirrorServer) handleUpstreamResponse(
	w http.ResponseWriter,
	r *http.Request,
	resp *http.Response,
	op *mirrorCacheOp,
) {
	tokenInactive := strings.TrimSpace(resp.Header.Get(subutil.HeaderTokenInactive)) == "1"
	if m.cache != nil && op != nil && op.lookup.hasToken {
		if tokenInactive || isMirrorCacheInvalidatingStatus(resp.StatusCode) {
			m.cache.InvalidateToken(op.lookup.tokenHash)
			writeLiveMirrorResponse(w, r, resp)
			return
		}
		if isMirrorStaleFallbackStatus(resp.StatusCode) && r.Context().Err() == nil && m.serveStaleIfAvailable(w, r, op) {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
			return
		}
		if resp.StatusCode == http.StatusOK && op.lookup.canCache && r.Method == http.MethodGet {
			m.handleCacheableOKResponse(w, r, resp, op)
			return
		}
	}
	writeLiveMirrorResponse(w, r, resp)
}

// InvalidateTokenHash immediately evicts all cached stale responses across all mirrors
// for the given 64-character hex SHA-256 subscription token digest.
func (m *MirrorServer) InvalidateTokenHash(tokenHashHex string) error {
	clean := strings.ToLower(strings.TrimSpace(tokenHashHex))
	if len(clean) != sha256.Size*2 {
		return fmt.Errorf("%w: token_hash must be a 64-character hex sha256 digest", ErrMirrorValidation)
	}
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != sha256.Size {
		return fmt.Errorf("%w: token_hash must be valid hex", ErrMirrorValidation)
	}
	if m == nil || m.cache == nil {
		return nil
	}
	var hash [sha256.Size]byte
	copy(hash[:], raw)
	m.cache.InvalidateToken(hash)
	return nil
}

func (m *MirrorServer) handleCacheableOKResponse(
	w http.ResponseWriter,
	r *http.Request,
	resp *http.Response,
	op *mirrorCacheOp,
) {
	if isHWIDBoundResponse(resp.Header) || strings.TrimSpace(resp.Header.Get("Content-Encoding")) != "" {
		m.cache.DeleteKey(op.lookup.key)
		writeLiveMirrorResponse(w, r, resp)
		return
	}
	maxEntryBytes := m.cache.MaxEntryBytes()
	buf, err := io.ReadAll(io.LimitReader(resp.Body, maxEntryBytes+1))
	if err != nil {
		m.handleUpstreamError(w, r, op)
		return
	}
	if int64(len(buf)) > maxEntryBytes {
		m.cache.DeleteKey(op.lookup.key)
		copyLiveMirrorResponseHeaders(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	m.putCachedResponse(op, resp.Header, buf)
	copyLiveMirrorResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(buf)
}

func (m *MirrorServer) putCachedResponse(op *mirrorCacheOp, headers http.Header, body []byte) {
	if m.cache == nil || op == nil || op.cm == nil {
		return
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed || !m.isMirrorConfigCurrentLocked(op.cm) {
		return
	}
	m.cache.PutIfValid(op.lookup.key, headers, body, m.clock(), op.lease)
}

func (m *MirrorServer) getCachedResponse(op *mirrorCacheOp) (http.Header, []byte, bool) {
	if m.cache == nil || op == nil || op.cm == nil {
		return nil, nil, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed || !m.isMirrorConfigCurrentLocked(op.cm) {
		return nil, nil, false
	}
	return m.cache.GetIfValid(op.lookup.key, m.clock(), op.lease)
}

func (m *MirrorServer) isMirrorConfigCurrentLocked(cm *compiledMirror) bool {
	portMap, ok := m.mirrorsByPort[cm.item.ListenPort]
	if !ok {
		return false
	}
	cur, ok := portMap[cm.item.Domain]
	if !ok || cur == nil {
		return false
	}
	return cur.item.ID == cm.item.ID && cur.item.SubPrefix == cm.item.SubPrefix
}

func (m *MirrorServer) serveStaleIfAvailable(w http.ResponseWriter, r *http.Request, op *mirrorCacheOp) bool {
	if m.cache == nil || op == nil || !op.lookup.canCache {
		return false
	}
	headers, body, ok := m.getCachedResponse(op)
	if !ok {
		return false
	}
	writeStaleMirrorResponse(w, r, headers, body)
	return true
}

func writeLiveMirrorResponse(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	copyLiveMirrorResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func copyLiveMirrorResponseHeaders(dst, src http.Header) {
	copyMirrorResponseHeaders(dst, src)
	dst.Del(HeaderMirrorCache)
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

func validateAndNormalizeMirrorMeta(raw proto.MirrorSyncItem) (domain, mode, subPrefix string, err error) {
	domain = normalizeMirrorDomain(raw.Domain)
	if raw.ID <= 0 || !isValidMirrorDomain(domain) {
		return "", "", "", fmt.Errorf("%w: invalid mirror id or domain", ErrMirrorValidation)
	}
	mode = strings.TrimSpace(raw.ListenMode)
	if mode == "" {
		mode = proto.MirrorListenModeDedicatedPort
	}
	switch mode {
	case proto.MirrorListenModeDedicatedPort, proto.MirrorListenModeHAProxySNI:
	default:
		return "", "", "", fmt.Errorf("%w: unsupported listen_mode %q", ErrMirrorValidation, mode)
	}
	if raw.ListenPort < 1 || raw.ListenPort > 65535 {
		return "", "", "", fmt.Errorf("%w: invalid listen_port %d", ErrMirrorValidation, raw.ListenPort)
	}
	if mode != proto.MirrorListenModeDedicatedPort && raw.ListenPort != 443 {
		return "", "", "", fmt.Errorf("%w: listen_port must be 443 for %s", ErrMirrorValidation, mode)
	}
	subPrefix = strings.Trim(strings.TrimSpace(raw.SubPrefix), "/")
	if subPrefix == "" || strings.Contains(subPrefix, "..") || strings.ContainsAny(subPrefix, " \t\r\n?\\") {
		return "", "", "", fmt.Errorf("%w: invalid sub_prefix", ErrMirrorValidation)
	}
	return domain, mode, subPrefix, nil
}

func compileMirrorItem(raw proto.MirrorSyncItem) (*compiledMirror, error) {
	domain, mode, subPrefix, err := validateAndNormalizeMirrorMeta(raw)
	if err != nil {
		return nil, err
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

func validateMirrorHWIDHeader(src http.Header) (value string, present bool, err error) {
	if src == nil {
		return "", false, nil
	}
	vals := src.Values(headerHWID)
	if len(vals) == 0 {
		return "", false, nil
	}
	if len(vals) > 1 {
		return "", true, errors.New("duplicate X-HWID header")
	}
	trimmed := strings.TrimSpace(vals[0])
	if trimmed == "" {
		return "", false, nil
	}
	if len(trimmed) > maxMirrorHWIDHeaderLen {
		return "", true, errors.New("invalid X-HWID header")
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return "", true, errors.New("invalid X-HWID header")
		}
	}
	return trimmed, true, nil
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
	if hwid, present, err := validateMirrorHWIDHeader(src); err == nil && present {
		dst.Set(headerHWID, hwid)
	}
}

func copyMirrorResponseHeaders(dst, src http.Header) {
	for k, vals := range src {
		if isHopByHopHeader(k) || strings.EqualFold(k, subutil.HeaderTokenInactive) {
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
	if parsed := ratelimit.ParseRemoteIP(ip); parsed.IsValid() {
		ip = ratelimit.FormatClientIPKey(parsed)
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
