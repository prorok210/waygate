package agent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/version"
)

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
	defaultMaxHeaderBytes    = 1 << 16 // 64 KiB
)

var (
	// ErrInvalidServerConfig indicates invalid mTLS, role, listen address, or dependency config.
	ErrInvalidServerConfig = errors.New("agent: invalid server configuration")
)

// ServerConfig configures the waygate-agent mTLS HTTP/JSON server.
type ServerConfig struct {
	ListenAddr     string
	TunnelOnly     bool
	Role           string
	AgentVersion   string
	TLSConfig      *tls.Config
	CoreManager    CoreManager
	CoreInstaller  *CoreInstaller
	XrayManager    *XrayManager
	GRPCClient     GRPCClient
	UserSyncer     *UserSyncer
	SysMetrics     *SysMetricsCollector
	HostInfo       HostInfoCollector
	Prober         *Prober
	TransitProber  TransitProber
	CertExpiryFn   func() *float64
	Clock          func() time.Time
	MaxBodyBytes   int64
	ErrorLog       *log.Logger
	MirrorServer   *MirrorServer
	TLSCertStore   *TLSCertStore
	TLSCertsDir    string
	ACMEChallenge  *MirrorServer
	SelfUpdater    *SelfUpdater
	KeepCoreOnExit bool
	RequestRestart func()
}

// ConnectionCloser is an optional capability interface implemented by core managers
// (such as SingboxManager) that can terminate active client connections by email.
type ConnectionCloser interface {
	CloseConnections(ctx context.Context, emails []string) (proto.CloseConnectionsResponse, error)
}

// Server serves the /agent/v1/* mTLS HTTPS API for waygated.
type Server struct {
	listenAddr         string
	tunnelOnly         bool
	role               string
	agentVersion       string
	tlsConfig          *tls.Config
	core               CoreManager
	coreInstaller      *CoreInstaller
	sysMetrics         *SysMetricsCollector
	hostInfo           HostInfoCollector
	prober             *Prober
	transitProber      TransitProber
	certExpiryFn       func() *float64
	clock              func() time.Time
	startedAt          time.Time
	maxBodyBytes       int64
	maxConfigBodyBytes int64
	errorLog           *log.Logger
	mirrorServer       *MirrorServer
	acmeChallenge      *MirrorServer
	tlsCertStore       *TLSCertStore
	tlsCertsDir        string
	tlsCertMu          sync.Mutex
	selfUpdater        *SelfUpdater
	keepCoreOnExit     bool
	requestRestart     func()
	restartMu          sync.Mutex
	restartQueued      bool
	handler            http.Handler
	trafficPollMu      sync.Mutex
}

// NewServer validates cfg fail-closed and initializes the mTLS agent server.
func NewServer(cfg ServerConfig) (*Server, error) {
	listenAddr, role, coreMgr, err := validateServerBasics(cfg)
	if err != nil {
		return nil, err
	}
	if err := configureCoreLiveTelemetry(coreMgr, cfg); err != nil {
		return nil, err
	}
	prober, err := initServerProber(cfg)
	if err != nil {
		return nil, err
	}

	sysMetrics := cfg.SysMetrics
	if sysMetrics == nil {
		sysMetrics = NewSysMetricsCollector(SysMetricsConfig{})
	}
	agentVer := strings.TrimSpace(cfg.AgentVersion)
	if agentVer == "" {
		agentVer = version.Version
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	hostInfo := cfg.HostInfo
	if hostInfo == nil {
		hostInfo = NewHostInfoCollector(HostInfoConfig{Clock: clock})
	}
	maxBody := cfg.MaxBodyBytes
	maxConfigBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = proto.DefaultMaxBodyBytes
		maxConfigBody = proto.MaxCoreConfigBodyBytes
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}

	var tlsCfg *tls.Config
	if cfg.TLSConfig != nil {
		tlsCfg = cfg.TLSConfig.Clone()
	}

	s := &Server{
		listenAddr:         listenAddr,
		tunnelOnly:         cfg.TunnelOnly,
		role:               role,
		agentVersion:       agentVer,
		tlsConfig:          tlsCfg,
		core:               coreMgr,
		coreInstaller:      cfg.CoreInstaller,
		sysMetrics:         sysMetrics,
		hostInfo:           hostInfo,
		prober:             prober,
		transitProber:      cfg.TransitProber,
		certExpiryFn:       cfg.CertExpiryFn,
		clock:              clock,
		startedAt:          clock(),
		maxBodyBytes:       maxBody,
		maxConfigBodyBytes: maxConfigBody,
		errorLog:           errLog,
		mirrorServer:       cfg.MirrorServer,
		acmeChallenge:      cfg.ACMEChallenge,
		tlsCertStore:       cfg.TLSCertStore,
		tlsCertsDir:        strings.TrimSpace(cfg.TLSCertsDir),
		selfUpdater:        cfg.SelfUpdater,
		keepCoreOnExit:     cfg.KeepCoreOnExit,
		requestRestart:     cfg.RequestRestart,
	}
	s.handler = s.buildHandler()
	return s, nil
}

func configureCoreLiveTelemetry(coreMgr CoreManager, cfg ServerConfig) error {
	if xm, ok := coreMgr.(*XrayManager); ok {
		if err := xm.ConfigureLiveTelemetry(cfg.GRPCClient, cfg.UserSyncer); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
		}
		return nil
	}
	if ctrl, ok := coreMgr.(*CoreController); ok && (cfg.GRPCClient != nil || cfg.UserSyncer != nil) {
		if err := ctrl.ConfigureLiveTelemetry(cfg.GRPCClient, cfg.UserSyncer); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
		}
	}
	return nil
}

func validateServerBasics(cfg ServerConfig) (string, string, CoreManager, error) {
	var listenAddr string
	if !cfg.TunnelOnly {
		if containsControl(cfg.ListenAddr) {
			return "", "", nil, fmt.Errorf("%w: %w: listen address must not contain control characters", ErrInvalidServerConfig, ErrInvalidListenAddr)
		}
		listenAddr = strings.Trim(cfg.ListenAddr, " ")
		if listenAddr == "" {
			listenAddr = DefaultListenAddr
		}
		if err := ValidateListenAddr(listenAddr); err != nil {
			return "", "", nil, fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
		}
	}

	role := strings.ToLower(strings.TrimSpace(cfg.Role))
	if role == "" {
		role = "node"
	}
	if role != "node" && role != "exit" && role != "relay" {
		return "", "", nil, fmt.Errorf("%w: role must be node, exit, or relay", ErrInvalidServerConfig)
	}

	if !cfg.TunnelOnly {
		if err := validateServerTLSConfig(cfg.TLSConfig); err != nil {
			return "", "", nil, fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
		}
	}

	coreMgr := cfg.CoreManager
	if coreMgr == nil && cfg.XrayManager != nil {
		coreMgr = cfg.XrayManager
	}
	if coreMgr == nil {
		return "", "", nil, fmt.Errorf("%w: CoreManager or XrayManager is required", ErrInvalidServerConfig)
	}
	return listenAddr, role, coreMgr, nil
}

func initServerProber(cfg ServerConfig) (*Prober, error) {
	if cfg.Prober != nil {
		return cfg.Prober, nil
	}
	prober, err := NewProber(ProberConfig{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
	}
	return prober, nil
}

// ListenAddr returns the validated configured listen address.
func (s *Server) ListenAddr() string {
	return s.listenAddr
}

// Handler returns the HTTP handler serving all /agent/v1/* routes.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe binds the validated listen address and serves mTLS HTTPS until ctx is canceled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if s.tunnelOnly {
		return fmt.Errorf("%w: ListenAndServe is disabled in tunnel-only reverse mode", ErrInvalidServerConfig)
	}
	if err := ValidateListenAddr(s.listenAddr); err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.listenAddr)
	if err != nil {
		return fmt.Errorf("agent: listen %s: %w", s.listenAddr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve validates the bound listener address, wraps it in TLS 1.3 mTLS, and serves
// until ctx is canceled or the server fails.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if s.tunnelOnly || s.tlsConfig == nil {
		if ln != nil {
			_ = ln.Close()
		}
		return fmt.Errorf("%w: Serve requires mTLS listener configuration", ErrInvalidServerConfig)
	}
	if ln == nil {
		return fmt.Errorf("%w: listener is nil", ErrInvalidServerConfig)
	}
	if err := ValidateListenAddr(ln.Addr().String()); err != nil {
		_ = ln.Close()
		return err
	}

	tlsLn := tls.NewListener(ln, s.tlsConfig.Clone())
	return s.serveHTTP(ctx, tlsLn, s.newHTTPServer())
}

// ServeTunnel serves the /agent/v1/* HTTP/JSON API over an already-authenticated
// mTLS 1.3 reverse-tunnel listener (e.g. a yamux.Session net.Listener) until ctx
// is canceled or the tunnel session closes.
func (s *Server) ServeTunnel(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return fmt.Errorf("%w: tunnel listener is nil", ErrInvalidServerConfig)
	}
	httpSrv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
		MaxHeaderBytes:    defaultMaxHeaderBytes,
		ErrorLog:          s.errorLog,
	}
	return s.serveHTTP(ctx, ln, httpSrv)
}

func (s *Server) serveHTTP(ctx context.Context, ln net.Listener, httpSrv *http.Server) error {
	serveErrCh := make(chan error, 1)
	go func() {
		err := httpSrv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			serveErrCh <- nil
			return
		}
		serveErrCh <- err
	}()

	select {
	case err := <-serveErrCh:
		return err
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer cancel()
		shutErr := httpSrv.Shutdown(shutCtx)
		serveErr := <-serveErrCh
		if shutErr != nil {
			return shutErr
		}
		return serveErr
	}
}

func (s *Server) newHTTPServer() *http.Server {
	return &http.Server{
		Addr:              s.listenAddr,
		Handler:           s.handler,
		TLSConfig:         s.tlsConfig.Clone(),
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
		MaxHeaderBytes:    defaultMaxHeaderBytes,
		ErrorLog:          s.errorLog,
	}
}

func (s *Server) buildHandler() http.Handler {
	type routeSpec struct {
		method  string
		handler http.HandlerFunc
	}
	routes := map[string]routeSpec{
		proto.PathHealth:                 {http.MethodGet, s.handleHealth},
		proto.PathMetrics:                {http.MethodGet, s.handleMetrics},
		proto.PathHostInfo:               {http.MethodGet, s.handleHostInfo},
		proto.PathCoreValidate:           {http.MethodPost, s.handleValidateCoreConfig},
		proto.PathCoreRestart:            {http.MethodPost, s.handleRestartCore},
		proto.PathCoreActivate:           {http.MethodPost, s.handleActivateCore},
		proto.PathCoreStop:               {http.MethodPost, s.handleStopCore},
		proto.PathCoreConnectionsClose:   {http.MethodPost, s.handleCloseCoreConnections},
		proto.PathCoreInstall:            {http.MethodPost, s.handleInstallCore},
		proto.PathCoreInstallUpload:      {http.MethodPost, s.handleInstallCoreUpload},
		proto.PathCoreInstallStatus:      {http.MethodGet, s.handleInstallCoreStatus},
		proto.PathXrayConfig:             {http.MethodPut, s.handleApplyXrayConfig},
		proto.PathXrayUsersSync:          {http.MethodPost, s.handleSyncUsers},
		proto.PathProbeUpstream:          {http.MethodPost, s.handleProbeUpstream},
		proto.PathProbeTransit:           {http.MethodPost, s.handleProbeTransit},
		proto.PathXrayRestart:            {http.MethodPost, s.handleRestartXray},
		proto.PathMirrorsSync:            {http.MethodPut, s.handleSyncMirrors},
		proto.PathMirrorsACMEChallenge:   {http.MethodPost, s.handleMirrorACMEChallenge},
		proto.PathMirrorsCacheInvalidate: {http.MethodPost, s.handleInvalidateMirrorCache},
		proto.PathTLSCertsSync:           {http.MethodPost, s.handleSyncTLSCerts},
		"/v1/tls-certs/sync":             {http.MethodPost, s.handleSyncTLSCerts},
		proto.PathSelfUpdate:             {http.MethodPost, s.handleSelfUpdate},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.errorLog.Printf("http: panic recovered: %s", SanitizeText(fmt.Sprint(rec), 200))
				proto.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()

		if r.URL.Path == proto.PathCoreConfig {
			s.dispatchCoreConfig(w, r)
			return
		}
		if spec, ok := routes[r.URL.Path]; ok {
			dispatchMethod(w, r, spec.method, spec.handler)
			return
		}
		proto.WriteError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
}

func (s *Server) dispatchCoreConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleGetCoreConfig(w, r)
	case http.MethodPut:
		s.handleApplyCoreConfig(w, r)
	default:
		writeMethodNotAllowed(w, http.MethodGet+", "+http.MethodPut)
	}
}

func dispatchMethod(w http.ResponseWriter, r *http.Request, allow string, h http.HandlerFunc) {
	if r.Method != allow {
		writeMethodNotAllowed(w, allow)
		return
	}
	h(w, r)
}

func (s *Server) enrichCapabilities(caps proto.CoreCapabilities) proto.CoreCapabilities {
	caps.SupportsTransitProbe = s.transitProber != nil
	caps.SupportsUpstreamProbe = s.prober != nil && s.prober.Available()
	_, hasCtrl := s.core.(CoreLifecycleController)
	caps.SupportsCoreSwitch = hasCtrl
	caps.SupportsCoreInstall = s.coreInstaller != nil
	return caps
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := s.core.Status(r.Context())
	var caps proto.CoreCapabilities
	if status.Capabilities != nil {
		caps = *status.Capabilities
	} else {
		caps = s.core.Capabilities()
	}
	caps = s.enrichCapabilities(caps)

	uptime := int64(s.clock().Sub(s.startedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	activeInbounds := status.ActiveInbounds
	if activeInbounds == nil {
		activeInbounds = []string{}
	}
	resp := proto.HealthResponse{
		AgentVersion:   s.agentVersion,
		CoreType:       status.CoreType,
		CoreVersion:    status.CoreVersion,
		CoreRunning:    status.CoreRunning,
		CoreConfigured: status.CoreType != "" && status.CoreType != CoreTypeNone,
		Capabilities:   &caps,
		ConfigHash:     status.ConfigHash,
		UptimeSec:      uptime,
		ActiveInbounds: activeInbounds,
		Role:           s.role,
		TLSCertsDir:    s.effectiveTLSCertsDir(),
	}
	s.populateHealthExtras(r, status, &resp)
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) populateHealthExtras(r *http.Request, status proto.CoreStatus, resp *proto.HealthResponse) {
	if ctrl, ok := s.core.(CoreLifecycleController); ok {
		cores := ctrl.InstalledCores(r.Context())
		if !wantsBuildTags(r) {
			cores = stripInstalledCoreBuildTags(cores)
		}
		resp.InstalledCores = cores
	}
	if wantsBuildTags(r) && status.TrafficStatsMode != "" {
		resp.TrafficStatsMode = status.TrafficStatsMode
	}
	if status.CoreType == CoreTypeXray {
		resp.XrayVersion = status.CoreVersion
		resp.XrayRunning = status.CoreRunning
	}
	if s.certExpiryFn != nil {
		if days := s.certExpiryFn(); days != nil && !math.IsNaN(*days) && !math.IsInf(*days, 0) {
			v := *days
			resp.CertExpiryDays = &v
		}
	}
	if s.mirrorServer != nil {
		resp.MirrorSupported = true
		resp.CanBindPrivilegedPort = CanBindPrivilegedPort()
		resp.Mirrors = s.mirrorServer.Statuses()
	}
	if wantsHostIPs(r) {
		ips := s.detectHostPublicIPs()
		resp.DetectedIPv4 = ips.IPv4
		resp.DetectedIPv6 = ips.IPv6
	}
	if wantsUsersHash(r) {
		resp.UsersHash = s.activeUsersHash(r.Context())
	}
}

func wantsUsersHash(r *http.Request) bool {
	if r == nil {
		return false
	}
	val := strings.TrimSpace(r.Header.Get(proto.HeaderIncludeUsersHash))
	return val == "1" || strings.EqualFold(val, "true")
}

func (s *Server) activeUsersHash(ctx context.Context) string {
	switch m := s.core.(type) {
	case *XrayManager:
		return xrayManagerUsersHash(ctx, m)
	case *CoreController:
		m.opMu.RLock()
		xm := m.xrayMgr
		active := m.activeType
		m.opMu.RUnlock()
		if active == CoreTypeXray && xm != nil {
			return xrayManagerUsersHash(ctx, xm)
		}
	}
	return ""
}

func xrayManagerUsersHash(ctx context.Context, xm *XrayManager) string {
	if xm == nil {
		return ""
	}
	xm.telemetryMu.Lock()
	syncer := xm.userSyncer
	xm.telemetryMu.Unlock()
	if syncer == nil {
		return ""
	}
	return syncer.UsersHash(ctx)
}

func (s *Server) handleCloseCoreConnections(w http.ResponseWriter, r *http.Request) {
	var req proto.CloseConnectionsRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	hasNonEmpty := false
	for _, raw := range req.Emails {
		if strings.TrimSpace(raw) != "" {
			hasNonEmpty = true
			break
		}
	}
	if !hasNonEmpty {
		proto.WriteError(w, http.StatusBadRequest, "invalid_request", "emails must contain at least one non-empty email")
		return
	}
	resp, err := s.closeCoreConnections(r.Context(), req.Emails)
	if err != nil {
		if errors.Is(err, ErrUnsupportedCoreOperation) {
			proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(err))
			return
		}
		s.errorLog.Printf("core: close connections failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "close_connections_error", "failed to close active connections")
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, resp)
}

func (s *Server) closeCoreConnections(ctx context.Context, emails []string) (proto.CloseConnectionsResponse, error) {
	if closer, ok := s.core.(ConnectionCloser); ok {
		return closer.CloseConnections(ctx, emails)
	}
	if ctrl, ok := s.core.(*CoreController); ok {
		ctrl.opMu.RLock()
		activeMgr := ctrl.activeMgr
		activeType := ctrl.activeType
		ctrl.opMu.RUnlock()
		if closer, ok := activeMgr.(ConnectionCloser); ok {
			return closer.CloseConnections(ctx, emails)
		}
		return proto.CloseConnectionsResponse{}, fmt.Errorf("%w: active core_type is %q, not singbox", ErrUnsupportedCoreOperation, activeType)
	}
	return proto.CloseConnectionsResponse{}, fmt.Errorf("%w: closing active connections is not supported by this core", ErrUnsupportedCoreOperation)
}

func (s *Server) handleSyncMirrors(w http.ResponseWriter, r *http.Request) {
	if s.mirrorServer == nil {
		proto.WriteError(w, http.StatusNotImplemented, "mirrors_unsupported", "mirror listener is not enabled on this agent")
		return
	}
	var req proto.SyncMirrorsRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	if rawEpoch := strings.TrimSpace(r.Header.Get(proto.HeaderMirrorCacheEpoch)); rawEpoch != "" {
		epoch, perr := strconv.ParseUint(rawEpoch, 10, 64)
		if perr != nil {
			proto.WriteError(w, http.StatusBadRequest, "invalid_mirror_config", "invalid mirror cache epoch header")
			return
		}
		req.CacheEpoch = epoch
	}
	if rawFlush := strings.TrimSpace(r.Header.Get(proto.HeaderMirrorCacheFlush)); rawFlush == "1" || strings.EqualFold(rawFlush, "true") {
		req.FlushCache = true
	}
	statuses, err := s.mirrorServer.ApplyWithConfig(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrMirrorValidation):
			proto.WriteError(w, http.StatusBadRequest, "invalid_mirror_config", SanitizeError(err))
		case errors.Is(err, ErrMirrorBind):
			proto.WriteError(w, http.StatusUnprocessableEntity, "mirror_bind_failed", SanitizeError(err))
		default:
			s.errorLog.Printf("mirrors: sync failed: %s", SanitizeError(err))
			proto.WriteError(w, http.StatusInternalServerError, "mirror_sync_error", SanitizeError(err))
		}
		return
	}
	proto.WriteJSON(w, http.StatusOK, proto.SyncMirrorsResponse{Mirrors: statuses})
}

func (s *Server) handleMirrorACMEChallenge(w http.ResponseWriter, r *http.Request) {
	challenger := s.mirrorServer
	if challenger == nil {
		challenger = s.acmeChallenge
	}
	if challenger == nil {
		proto.WriteError(w, http.StatusNotImplemented, "mirrors_unsupported", "mirror listener is not enabled on this agent")
		return
	}
	var req proto.MirrorACMEChallengeRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	resp, err := challenger.SetACMEChallenge(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrMirrorValidation):
			proto.WriteError(w, http.StatusBadRequest, "invalid_acme_challenge", SanitizeError(err))
		case errors.Is(err, ErrMirrorBind):
			proto.WriteError(w, http.StatusUnprocessableEntity, "mirror_bind_failed", SanitizeError(err))
		default:
			s.errorLog.Printf("mirrors: acme challenge failed: %s", SanitizeError(err))
			proto.WriteError(w, http.StatusInternalServerError, "acme_challenge_error", SanitizeError(err))
		}
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleInvalidateMirrorCache(w http.ResponseWriter, r *http.Request) {
	if s.mirrorServer == nil {
		proto.WriteError(w, http.StatusNotImplemented, "mirrors_unsupported", "mirror listener is not enabled on this agent")
		return
	}
	var req proto.InvalidateMirrorCacheRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := s.mirrorServer.InvalidateTokenHash(req.TokenHash); err != nil {
		if errors.Is(err, ErrMirrorValidation) {
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
			return
		}
		s.errorLog.Printf("mirrors: cache invalidate failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "mirror_cache_error", "failed to invalidate mirror cache")
		return
	}
	proto.WriteJSON(w, http.StatusOK, proto.InvalidateMirrorCacheResponse{OK: true})
}

func (s *Server) effectiveTLSCertsDir() string {
	if s.tlsCertStore != nil {
		return s.tlsCertStore.Dir()
	}
	if s.tlsCertsDir != "" {
		return s.tlsCertsDir
	}
	return proto.DefaultTLSCertsDir
}

func (s *Server) resolveTLSCertStore() (*TLSCertStore, error) {
	s.tlsCertMu.Lock()
	defer s.tlsCertMu.Unlock()
	if s.tlsCertStore != nil {
		return s.tlsCertStore, nil
	}
	store, err := NewTLSCertStore(TLSCertStoreConfig{
		CertsDir: s.tlsCertsDir,
	})
	if err != nil {
		return nil, err
	}
	s.tlsCertStore = store
	return store, nil
}

func (s *Server) handleSyncTLSCerts(w http.ResponseWriter, r *http.Request) {
	var req proto.SyncTLSCertsRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	certStore, err := s.resolveTLSCertStore()
	if err != nil {
		s.errorLog.Printf("tls_certs: resolve store failed: %s", SanitizeError(err))
		writeTLSCertSyncError(w, err)
		return
	}
	resp, err := certStore.Sync(req)
	if err != nil {
		s.errorLog.Printf("tls_certs: sync failed: %s", SanitizeError(err))
		writeTLSCertSyncError(w, err)
		return
	}
	if resp.Changed && !req.SkipCoreReload {
		s.reloadActiveCoreForTLSCertRotation(r.Context(), &resp)
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) reloadActiveCoreForTLSCertRotation(ctx context.Context, resp *proto.SyncTLSCertsResponse) {
	status := s.core.Status(ctx)
	if status.CoreType == "" || status.CoreType == CoreTypeNone || !status.CoreRunning {
		return
	}
	reloadResp, err := s.core.Reload(ctx)
	if errors.Is(err, ErrUnsupportedCoreOperation) {
		reloadResp, err = s.core.Restart(ctx, proto.RestartCoreRequest{GracefulReload: true})
	}
	if err != nil {
		resp.CoreReloadError = SanitizeError(err)
		return
	}
	if !reloadResp.Restarted && !reloadResp.Reloaded {
		if reloadResp.Error != "" {
			resp.CoreReloadError = reloadResp.Error
		}
		return
	}
	resp.CoreReloaded = true
}

func writeTLSCertSyncError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidTLSCert), errors.Is(err, ErrInvalidPath):
		proto.WriteError(w, http.StatusBadRequest, "invalid_tls_cert", SanitizeError(err))
	case errors.Is(err, ErrSymlink), errors.Is(err, ErrInsecurePermissions):
		proto.WriteError(w, http.StatusUnprocessableEntity, "tls_cert_security_error", SanitizeError(err))
	default:
		proto.WriteError(w, http.StatusInternalServerError, "tls_cert_sync_error", SanitizeError(err))
	}
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	sys, err := s.sysMetrics.Collect()
	if err != nil {
		s.errorLog.Printf("metrics: collect host metrics failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "metrics_error", "failed to collect host metrics")
		return
	}

	if wantsCumulativeTrafficMode(r) {
		if collector, ok := s.core.(CumulativeTrafficCollector); ok {
			s.handleCumulativeMetrics(w, r, sys, collector)
			return
		}
	}

	collector, ok := s.core.(TrafficCollector)
	if !ok {
		s.writeEmptyTrafficMetrics(w, sys, "")
		return
	}

	s.trafficPollMu.Lock()
	defer s.trafficPollMu.Unlock()

	tm, terr := collector.CollectTraffic(r.Context())
	if terr != nil {
		sanitized := SanitizeError(terr)
		s.errorLog.Printf("metrics: traffic collect failed: %s", sanitized)
		s.writeEmptyTrafficMetrics(w, sys, sanitized)
		return
	}
	s.writeCommittedMetrics(w, r, sys, tm)
}

func wantsCumulativeTrafficMode(r *http.Request) bool {
	return strings.EqualFold(
		strings.TrimSpace(r.Header.Get(proto.HeaderTrafficMode)),
		proto.TrafficAccountingModeCumulative,
	)
}

func (s *Server) handleCumulativeMetrics(
	w http.ResponseWriter,
	r *http.Request,
	sys proto.SystemMetrics,
	collector CumulativeTrafficCollector,
) {
	cm, terr := collector.CollectCumulativeTraffic(r.Context())
	if terr != nil {
		sanitized := SanitizeError(terr)
		s.errorLog.Printf("metrics: cumulative traffic collect failed: %s", sanitized)
		s.writeEmptyTrafficMetrics(w, sys, sanitized)
		return
	}
	if cm.OnlineIPError != "" {
		s.errorLog.Printf("metrics: online IP collect failed: %s", SanitizeText(cm.OnlineIPError, 256))
	}
	if !cm.Supported {
		var statsMode string
		if wantsBuildTags(r) {
			statsMode = cm.TrafficStatsMode
		}
		proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
			Timestamp:        s.clock().UTC().Unix(),
			System:           sys,
			UserTraffic:      []proto.UserTrafficDelta{},
			UserOnlineIPs:    cm.UserOnlineIPs,
			TrafficStatsMode: statsMode,
		})
		return
	}

	var statsMode string
	if wantsBuildTags(r) {
		statsMode = cm.TrafficStatsMode
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, proto.MetricsResponse{
		Timestamp:             s.clock().UTC().Unix(),
		System:                sys,
		UserTraffic:           []proto.UserTrafficDelta{},
		UserOnlineIPs:         cm.UserOnlineIPs,
		TrafficAccountingMode: proto.TrafficAccountingModeCumulative,
		TrafficStatsMode:      statsMode,
		CoreInstanceID:        cm.CoreInstanceID,
		UserTrafficTotals:     cm.UserTrafficTotals,
	})
}

func (s *Server) handleHostInfo(w http.ResponseWriter, r *http.Request) {
	info, err := s.hostInfo.Collect(r.Context())
	if err != nil {
		s.errorLog.Printf("hostinfo: collect failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "hostinfo_error", "failed to collect host info")
		return
	}
	if info.Timestamp == 0 {
		info.Timestamp = s.clock().UTC().Unix()
	}
	if info.Disks == nil {
		info.Disks = []proto.HostDiskInfo{}
	}
	if info.Interfaces == nil {
		info.Interfaces = []proto.HostInterfaceInfo{}
	}
	if !wantsHostIPs(r) {
		info.DetectedIPv4 = ""
		info.DetectedIPv6 = ""
	}
	proto.WriteJSON(w, http.StatusOK, info)
}

func (s *Server) writeEmptyTrafficMetrics(w http.ResponseWriter, sys proto.SystemMetrics, trafficErr string) {
	proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
		Timestamp:    s.clock().UTC().Unix(),
		System:       sys,
		UserTraffic:  []proto.UserTrafficDelta{},
		TrafficError: trafficErr,
	})
}

func (s *Server) writeCommittedMetrics(
	w http.ResponseWriter,
	r *http.Request,
	sys proto.SystemMetrics,
	tm TrafficMetrics,
) {
	if tm.OnlineIPError != "" {
		s.errorLog.Printf("metrics: online IP collect failed: %s", SanitizeText(tm.OnlineIPError, 256))
	}
	userTraffic := tm.UserTraffic
	if userTraffic == nil {
		userTraffic = []proto.UserTrafficDelta{}
	}
	var statsMode string
	if wantsBuildTags(r) {
		statsMode = tm.TrafficStatsMode
	}
	buf, merr := json.Marshal(proto.MetricsResponse{
		Timestamp:        s.clock().UTC().Unix(),
		System:           sys,
		UserTraffic:      userTraffic,
		UserOnlineIPs:    tm.UserOnlineIPs,
		TrafficStatsMode: statsMode,
	})
	if merr != nil {
		s.errorLog.Printf("metrics: marshal response failed: %s", SanitizeError(merr))
		proto.WriteError(w, http.StatusInternalServerError, "internal_error", "failed to encode response")
		return
	}

	buf = append(buf, '\n')
	out, gzipped := proto.EncodeJSONForRequest(r, buf)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r != nil {
		w.Header().Add("Vary", "Accept-Encoding")
	}
	if gzipped {
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.WriteHeader(http.StatusOK)
	written, werr := w.Write(out)
	if werr == nil {
		if ferr := http.NewResponseController(w).Flush(); ferr != nil && !errors.Is(ferr, http.ErrNotSupported) {
			werr = ferr
		}
	}
	if werr == nil && written == len(out) && r.Context().Err() == nil && tm.Commit != nil {
		tm.Commit()
	}
}

func (s *Server) handleGetCoreConfig(w http.ResponseWriter, r *http.Request) {
	resp, err := s.core.GetConfig(r.Context())
	if err != nil {
		s.errorLog.Printf("core: get config failed: %s", SanitizeError(err))
		writeCoreConfigError(w, err, "config_error", "failed to read core configuration")
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, resp)
}

func (s *Server) handleApplyCoreConfig(w http.ResponseWriter, r *http.Request) {
	var req proto.ApplyCoreConfigRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxConfigBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	resp, err := s.core.ApplyConfig(r.Context(), req)
	if err != nil {
		s.errorLog.Printf("core: apply config failed: %s", SanitizeError(err))
		writeCoreConfigError(w, err, "apply_error", "failed to apply core configuration")
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, resp)
}

func (s *Server) handleValidateCoreConfig(w http.ResponseWriter, r *http.Request) {
	var req proto.ValidateCoreConfigRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxConfigBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	resp, err := s.core.ValidateConfig(r.Context(), req)
	if err != nil {
		s.errorLog.Printf("core: validate config failed: %s", SanitizeError(err))
		writeCoreConfigError(w, err, "validate_error", "failed to validate core configuration")
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, resp)
}

func (s *Server) handleRestartCore(w http.ResponseWriter, r *http.Request) {
	req, err := decodeOptionalRestartCoreRequest(r, s.maxBodyBytes)
	if err != nil {
		writeDecodeError(w, err)
		return
	}
	resp, rerr := s.core.Restart(r.Context(), req)
	if rerr != nil {
		if errors.Is(rerr, ErrUnsupportedCoreOperation) {
			proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(rerr))
			return
		}
		s.errorLog.Printf("core: restart failed: %s", SanitizeError(rerr))
		proto.WriteError(w, http.StatusInternalServerError, "restart_error", "failed to restart core")
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleActivateCore(w http.ResponseWriter, r *http.Request) {
	var req proto.ActivateCoreRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	ctrl, ok := s.core.(CoreLifecycleController)
	if !ok {
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", "core switching is not supported by this agent")
		return
	}
	resp, err := ctrl.Activate(r.Context(), req.CoreType)
	if err != nil {
		s.errorLog.Printf("core: activate %q failed: %s", SanitizeText(req.CoreType, 32), SanitizeError(err))
		writeCoreActivateError(w, err)
		return
	}
	if resp.Capabilities != nil {
		enriched := s.enrichCapabilities(*resp.Capabilities)
		resp.Capabilities = &enriched
	}
	if !wantsBuildTags(r) {
		resp.InstalledCores = stripInstalledCoreBuildTags(resp.InstalledCores)
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func wantsBuildTags(r *http.Request) bool {
	if r == nil {
		return false
	}
	val := strings.TrimSpace(r.Header.Get(proto.HeaderIncludeBuildTags))
	return val == "1" || strings.EqualFold(val, "true")
}

func wantsHostIPs(r *http.Request) bool {
	if r == nil {
		return false
	}
	val := strings.TrimSpace(r.Header.Get(proto.HeaderIncludeHostIPs))
	return val == "1" || strings.EqualFold(val, "true")
}

func (s *Server) detectHostPublicIPs() HostPublicIPs {
	if s == nil || s.hostInfo == nil {
		return HostPublicIPs{}
	}
	if detector, ok := s.hostInfo.(publicIPDetector); ok {
		return detector.DetectPublicIPs()
	}
	return HostPublicIPs{}
}

func stripInstalledCoreBuildTags(cores []proto.InstalledCoreInfo) []proto.InstalledCoreInfo {
	if len(cores) == 0 {
		return cores
	}
	out := make([]proto.InstalledCoreInfo, len(cores))
	copy(out, cores)
	for i := range out {
		out[i].BuildTags = nil
	}
	return out
}

func (s *Server) handleStopCore(w http.ResponseWriter, r *http.Request) {
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1024))
	}
	if ctrl, ok := s.core.(CoreLifecycleController); ok {
		resp, err := ctrl.Stop(r.Context())
		if err != nil {
			if errors.Is(err, ErrUnsupportedCoreOperation) {
				proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(err))
				return
			}
			s.errorLog.Printf("core: stop failed: %s", SanitizeError(err))
			proto.WriteError(w, http.StatusInternalServerError, "stop_error", "failed to stop core")
			return
		}
		proto.WriteJSON(w, http.StatusOK, resp)
		return
	}
	if stopper, ok := s.core.(ServiceStopper); ok {
		coreType := s.core.CoreType()
		if err := stopper.Stop(r.Context()); err != nil {
			if errors.Is(err, ErrUnsupportedCoreOperation) {
				proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(err))
				return
			}
			proto.WriteJSON(w, http.StatusOK, proto.StopCoreResponse{
				Stopped:  false,
				CoreType: coreType,
				Error:    SanitizeError(err),
			})
			return
		}
		proto.WriteJSON(w, http.StatusOK, proto.StopCoreResponse{
			Stopped:  true,
			CoreType: coreType,
		})
		return
	}
	proto.WriteError(w, http.StatusConflict, "unsupported_operation", "stopping active core is not supported by this agent")
}

func (s *Server) handleInstallCore(w http.ResponseWriter, r *http.Request) {
	if s.coreInstaller == nil {
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", "core binary installation is not configured on this agent")
		return
	}
	var req proto.InstallCoreRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	resp, err := s.coreInstaller.StartURLInstall(req)
	if err != nil {
		s.errorLog.Printf("core: install %q failed: %s", SanitizeText(req.CoreType, 32), SanitizeError(err))
		writeCoreInstallError(w, err)
		return
	}
	proto.WriteJSON(w, http.StatusAccepted, resp)
}

func (s *Server) handleInstallCoreUpload(w http.ResponseWriter, r *http.Request) {
	if s.coreInstaller == nil {
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", "core binary installation is not configured on this agent")
		return
	}
	// Extend per-request read/write deadlines beyond defaultReadTimeout/WriteTimeout
	// so streaming up to 64 MiB over high-latency wg0 links succeeds reliably.
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(defaultUploadReadTimeout)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)

	params, err := proto.ParseInstallCoreUploadHeaders(r.Header)
	if err != nil {
		proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
		return
	}

	limitedBody := http.MaxBytesReader(w, r.Body, maxCoreArtifactBytes)
	resp, err := s.coreInstaller.StartUploadInstall(params, limitedBody)
	if err != nil {
		s.errorLog.Printf("core: upload install failed: %s", SanitizeError(err))
		writeCoreInstallError(w, err)
		return
	}
	proto.WriteJSON(w, http.StatusAccepted, resp)
}

func (s *Server) handleInstallCoreStatus(w http.ResponseWriter, _ *http.Request) {
	if s.coreInstaller == nil {
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", "core binary installation is not configured on this agent")
		return
	}
	proto.WriteJSON(w, http.StatusOK, s.coreInstaller.Status())
}

func (s *Server) handleSelfUpdate(w http.ResponseWriter, r *http.Request) {
	if s.selfUpdater == nil {
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", "self-update is not configured on this agent")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(defaultSelfUpdateTimeout))

	var req proto.SelfUpdateRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}
	res, err := s.selfUpdater.Update(r.Context(), req)
	if err != nil {
		s.errorLog.Printf("self-update failed: %s", SanitizeError(err))
		writeSelfUpdateError(w, err)
		return
	}

	shouldRestart := false
	if res.Updated && !res.AlreadyCurrent && req.Restart {
		shouldRestart = s.applySelfUpdateRestartPolicy(r.Context(), &res)
	}
	proto.WriteJSON(w, http.StatusOK, res)
	if shouldRestart {
		_ = rc.Flush()
		s.triggerDelayedRestart()
	}
}

func (s *Server) applySelfUpdateRestartPolicy(ctx context.Context, res *proto.SelfUpdateResponse) bool {
	if !s.keepCoreOnExit && s.core.Status(ctx).CoreRunning {
		res.RestartScheduled = false
		res.Error = "restart deferred: keep-core-on-exit is disabled while proxy core is running"
		return false
	}
	if s.requestRestart == nil {
		res.RestartScheduled = false
		res.Error = "restart unavailable: server restart hook is not configured"
		return false
	}
	res.RestartScheduled = true
	return true
}

func (s *Server) triggerDelayedRestart() {
	s.restartMu.Lock()
	if s.restartQueued || s.requestRestart == nil {
		s.restartMu.Unlock()
		return
	}
	s.restartQueued = true
	fn := s.requestRestart
	s.restartMu.Unlock()

	go func() {
		timer := time.NewTimer(defaultSelfUpdateRestartDelay)
		defer timer.Stop()
		<-timer.C
		statusCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		coreRunning := !s.keepCoreOnExit && s.core.Status(statusCtx).CoreRunning
		cancel()
		if coreRunning {
			s.restartMu.Lock()
			s.restartQueued = false
			s.restartMu.Unlock()
			s.errorLog.Printf("self-update: restart aborted because proxy core started while keep-core-on-exit is disabled")
			return
		}
		fn()
	}()
}

func writeSelfUpdateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrSelfUpdateTooLarge):
		proto.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "self-update artifact exceeds size limit")
	case errors.Is(err, ErrSelfUpdateSHA256Mismatch):
		proto.WriteError(w, http.StatusBadRequest, "sha256_mismatch", SanitizeError(err))
	case errors.Is(err, ErrSelfUpdateInvalidRequest):
		proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
	case errors.Is(err, ErrSelfUpdateInProgress):
		proto.WriteError(w, http.StatusConflict, "self_update_in_progress", SanitizeError(err))
	case errors.Is(err, ErrSelfUpdateNotWritable):
		proto.WriteError(w, http.StatusUnprocessableEntity, "target_not_writable", SanitizeError(err))
	case errors.Is(err, ErrSelfUpdatePlatformMismatch):
		proto.WriteError(w, http.StatusUnprocessableEntity, "platform_mismatch", SanitizeError(err))
	case errors.Is(err, ErrSymlink):
		proto.WriteError(w, http.StatusUnprocessableEntity, "fs_error", "refusing to follow symlink")
	default:
		proto.WriteError(w, http.StatusInternalServerError, "self_update_error", SanitizeError(err))
	}
}

func writeCoreInstallError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.Is(err, ErrArtifactTooLarge), errors.As(err, &maxBytesErr):
		proto.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "uploaded artifact exceeds 64 MiB limit")
	case errors.Is(err, ErrInstallSHA256Mismatch):
		proto.WriteError(w, http.StatusBadRequest, "sha256_mismatch", SanitizeError(err))
	case errors.Is(err, ErrInvalidInstallRequest):
		proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
	case errors.Is(err, ErrInstallInProgress):
		proto.WriteError(w, http.StatusConflict, "install_in_progress", SanitizeError(err))
	case errors.Is(err, ErrVersionAlreadyInstalled):
		proto.WriteError(w, http.StatusConflict, "version_already_installed", SanitizeError(err))
	case errors.Is(err, ErrUnsupportedCoreInstall):
		proto.WriteError(w, http.StatusConflict, "unsupported_core", SanitizeError(err))
	case errors.Is(err, ErrSymlink):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "refusing to follow symlink")
	case errors.Is(err, ErrInsecurePermissions):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "insecure file or directory permissions")
	default:
		proto.WriteError(w, http.StatusInternalServerError, "install_error", SanitizeError(err))
	}
}

func writeCoreActivateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidCoreType):
		proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
	case errors.Is(err, ErrCoreUnavailable):
		proto.WriteError(w, http.StatusConflict, "core_unavailable", SanitizeError(err))
	case errors.Is(err, ErrUnsupportedCoreOperation):
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(err))
	case errors.Is(err, ErrSymlink):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "refusing to follow symlink")
	case errors.Is(err, ErrInsecurePermissions):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "insecure file or directory permissions")
	default:
		var (
			pathErr *os.PathError
			linkErr *os.LinkError
		)
		if errors.As(err, &pathErr) || errors.As(err, &linkErr) {
			proto.WriteError(w, http.StatusInternalServerError, "activate_error", "core activation filesystem error")
			return
		}
		proto.WriteError(w, http.StatusInternalServerError, "activate_error", SanitizeError(err))
	}
}

func decodeOptionalRestartCoreRequest(r *http.Request, maxBytes int64) (proto.RestartCoreRequest, error) {
	if r == nil || r.Body == nil || r.Body == http.NoBody {
		return proto.RestartCoreRequest{}, nil
	}
	var req proto.RestartCoreRequest
	if err := proto.DecodeStrictHTTP(r, &req, maxBytes); err != nil {
		if errors.Is(err, proto.ErrEmptyBody) {
			return proto.RestartCoreRequest{}, nil
		}
		return proto.RestartCoreRequest{}, err
	}
	return req, nil
}

func (s *Server) handleApplyXrayConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireXrayCore(w, "use /agent/v1/core/config") {
		return
	}
	var req proto.ApplyConfigRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxConfigBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.core.ApplyConfig(r.Context(), proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeXray,
		Config:       string(req.ConfigJSON),
		ExpectedHash: req.ExpectedHash,
		NoRestart:    req.NoRestart,
	})
	if err != nil {
		s.errorLog.Printf("xray: apply config failed: %s", SanitizeError(err))
		writeCoreConfigError(w, err, "apply_error", "failed to apply xray configuration")
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, proto.ApplyConfigResponse{
		Applied:     resp.Applied,
		ConfigHash:  resp.ConfigHash,
		XrayVersion: resp.CoreVersion,
		RolledBack:  resp.RolledBack,
		Error:       resp.Error,
	})
}

func (s *Server) handleSyncUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireXrayCore(w, "live xray user sync is unavailable") {
		return
	}
	syncer, ok := s.core.(LiveUserSyncer)
	if !ok {
		proto.WriteError(w, http.StatusServiceUnavailable, "grpc_unavailable", "xray user sync is not configured")
		return
	}

	var req proto.SyncUsersRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxConfigBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := syncer.SyncUsers(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrCoreTypeMismatch):
			proto.WriteError(w, http.StatusConflict, "core_type_mismatch", SanitizeError(err))
		case errors.Is(err, ErrLiveUserSyncUnavailable):
			proto.WriteError(w, http.StatusServiceUnavailable, "grpc_unavailable", "xray user sync is not configured")
		case errors.Is(err, ErrProtectedInbound):
			proto.WriteError(w, http.StatusBadRequest, "protected_inbound", SanitizeError(err))
		case errors.Is(err, ErrInvalidSyncRequest):
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
		default:
			s.errorLog.Printf("xray: sync users failed: %s", SanitizeError(err))
			proto.WriteError(w, http.StatusInternalServerError, "sync_error", "failed to sync xray users")
		}
		return
	}
	proto.WriteJSONForRequest(w, r, http.StatusOK, resp)
}

func (s *Server) handleProbeUpstream(w http.ResponseWriter, r *http.Request) {
	if s.prober == nil {
		proto.WriteError(w, http.StatusServiceUnavailable, "probe_unavailable", "upstream prober is not configured")
		return
	}
	var req proto.ProbeUpstreamRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.prober.Probe(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidProbeRequest) {
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
			return
		}
		if errors.Is(err, ErrProbeUnavailable) {
			proto.WriteError(w, http.StatusServiceUnavailable, "probe_unavailable", SanitizeError(err))
			return
		}
		s.errorLog.Printf("probe: upstream failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "probe_error", "failed to execute upstream probe")
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleProbeTransit(w http.ResponseWriter, r *http.Request) {
	if s.transitProber == nil {
		proto.WriteError(w, http.StatusServiceUnavailable, "transit_prober_unavailable", "transit prober is not configured")
		return
	}

	var req proto.ProbeTransitRequest
	if err := proto.DecodeStrictHTTP(r, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.transitProber.ProbeTransit(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidTransitProbeRequest) {
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
			return
		}
		s.errorLog.Printf("probe: transit failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "probe_error", "failed to execute transit probe")
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRestartXray(w http.ResponseWriter, r *http.Request) {
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1024))
	}
	var (
		resp proto.RestartCoreResponse
		err  error
	)
	if tr, ok := s.core.(TargetedCoreRestarter); ok {
		resp, err = tr.RestartForCoreType(r.Context(), CoreTypeXray, proto.RestartCoreRequest{})
	} else {
		if !s.requireXrayCore(w, "use /agent/v1/core/restart") {
			return
		}
		resp, err = s.core.Restart(r.Context(), proto.RestartCoreRequest{})
	}
	if err != nil {
		if errors.Is(err, ErrCoreTypeMismatch) {
			proto.WriteError(w, http.StatusConflict, "core_type_mismatch", SanitizeError(err))
			return
		}
		s.errorLog.Printf("xray: restart failed: %s", SanitizeError(err))
		proto.WriteError(w, http.StatusInternalServerError, "restart_error", "failed to restart xray")
		return
	}
	proto.WriteJSON(w, http.StatusOK, proto.RestartResponse{
		Restarted:   resp.Restarted,
		XrayVersion: resp.CoreVersion,
		Error:       resp.Error,
	})
}

func (s *Server) requireXrayCore(w http.ResponseWriter, hint string) bool {
	coreType := s.core.CoreType()
	if coreType == CoreTypeXray {
		return true
	}
	proto.WriteError(
		w,
		http.StatusConflict,
		"core_type_mismatch",
		fmt.Sprintf("node core_type is %q, not xray; %s", coreType, hint),
	)
	return false
}

func writeCoreConfigError(w http.ResponseWriter, err error, defaultCode, defaultMsg string) {
	switch {
	case errors.Is(err, ErrCoreTypeMismatch):
		proto.WriteError(w, http.StatusConflict, "core_type_mismatch", SanitizeError(err))
	case errors.Is(err, ErrUnsupportedCoreOperation):
		proto.WriteError(w, http.StatusConflict, "unsupported_operation", SanitizeError(err))
	case errors.Is(err, ErrInvalidCoreConfig), errors.Is(err, ErrInvalidXrayConfig), errors.Is(err, ErrInvalidHAProxyConfig):
		proto.WriteError(w, http.StatusBadRequest, "invalid_config", SanitizeError(err))
	case errors.Is(err, ErrSymlink):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "refusing to follow symlink")
	case errors.Is(err, ErrInsecurePermissions):
		proto.WriteError(w, http.StatusInternalServerError, "fs_error", "insecure file or directory permissions")
	default:
		proto.WriteError(w, http.StatusInternalServerError, defaultCode, defaultMsg)
	}
}

func writeMethodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	proto.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}

func writeDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, proto.ErrBodyTooLarge) {
		proto.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds size limit")
		return
	}
	if errors.Is(err, proto.ErrUnsupportedEncoding) {
		proto.WriteError(w, http.StatusUnsupportedMediaType, "unsupported_encoding", SanitizeError(err))
		return
	}
	proto.WriteError(w, http.StatusBadRequest, "bad_request", SanitizeError(err))
}

func validateServerTLSConfig(cfg *tls.Config) error {
	if cfg == nil {
		return errors.New("TLS configuration is required")
	}
	if cfg.ClientAuth != tls.RequireAndVerifyClientCert {
		return errors.New("mTLS ClientAuth must be RequireAndVerifyClientCert")
	}
	if cfg.MinVersion < tls.VersionTLS13 {
		return errors.New("TLS MinVersion must be at least TLS 1.3")
	}
	if cfg.ClientCAs == nil {
		return errors.New("ClientCAs must be configured")
	}
	if cfg.VerifyConnection == nil && cfg.VerifyPeerCertificate == nil {
		return errors.New("client identity verification hook (VerifyConnection or VerifyPeerCertificate) is required")
	}
	return nil
}
