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
	ListenAddr    string
	Role          string
	AgentVersion  string
	TLSConfig     *tls.Config
	XrayManager   *XrayManager
	GRPCClient    GRPCClient
	UserSyncer    *UserSyncer
	SysMetrics    *SysMetricsCollector
	HostInfo      HostInfoCollector
	Prober        *Prober
	TransitProber TransitProber
	CertExpiryFn  func() *float64
	Clock         func() time.Time
	MaxBodyBytes  int64
	ErrorLog      *log.Logger
}

// Server serves the /agent/v1/* mTLS HTTPS API for waygated.
type Server struct {
	listenAddr          string
	role                string
	agentVersion        string
	tlsConfig           *tls.Config
	xray                *XrayManager
	grpcClient          GRPCClient
	syncer              *UserSyncer
	sysMetrics          *SysMetricsCollector
	hostInfo            HostInfoCollector
	prober              *Prober
	transitProber       TransitProber
	certExpiryFn        func() *float64
	clock               func() time.Time
	startedAt           time.Time
	maxBodyBytes        int64
	errorLog            *log.Logger
	handler             http.Handler
	trafficPollMu       sync.Mutex
	trafficTracker      *TrafficDeltaTracker
	lastMetricsInstance string
}

// NewServer validates cfg fail-closed and initializes the mTLS agent server.
func NewServer(cfg ServerConfig) (*Server, error) {
	listenAddr, role, err := validateServerBasics(cfg)
	if err != nil {
		return nil, err
	}
	syncer, err := initServerUserSyncer(cfg)
	if err != nil {
		return nil, err
	}
	prober, err := initServerProber(cfg)
	if err != nil {
		return nil, err
	}

	trafficTracker := NewTrafficDeltaTracker()
	cfg.XrayManager.AddOnConfigApplied(func(map[string][]proto.XrayUser) {
		trafficTracker.Reset()
	})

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
	if maxBody <= 0 {
		maxBody = proto.DefaultMaxBodyBytes
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}

	s := &Server{
		listenAddr:     listenAddr,
		role:           role,
		agentVersion:   agentVer,
		tlsConfig:      cfg.TLSConfig.Clone(),
		xray:           cfg.XrayManager,
		grpcClient:     cfg.GRPCClient,
		syncer:         syncer,
		sysMetrics:     sysMetrics,
		hostInfo:       hostInfo,
		prober:         prober,
		transitProber:  cfg.TransitProber,
		certExpiryFn:   cfg.CertExpiryFn,
		clock:          clock,
		startedAt:      clock(),
		maxBodyBytes:   maxBody,
		errorLog:       errLog,
		trafficTracker: trafficTracker,
	}
	s.handler = s.buildHandler()
	return s, nil
}

func validateServerBasics(cfg ServerConfig) (string, string, error) {
	listenAddr := strings.TrimSpace(cfg.ListenAddr)
	if listenAddr == "" {
		listenAddr = DefaultListenAddr
	}
	if err := ValidateListenAddr(listenAddr); err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
	}

	role := strings.ToLower(strings.TrimSpace(cfg.Role))
	if role == "" {
		role = "node"
	}
	if role != "node" && role != "exit" && role != "relay" {
		return "", "", fmt.Errorf("%w: role must be node, exit, or relay", ErrInvalidServerConfig)
	}

	if err := validateServerTLSConfig(cfg.TLSConfig); err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
	}
	if cfg.XrayManager == nil {
		return "", "", fmt.Errorf("%w: XrayManager is required", ErrInvalidServerConfig)
	}
	return listenAddr, role, nil
}

func initServerUserSyncer(cfg ServerConfig) (*UserSyncer, error) {
	syncer := cfg.UserSyncer
	if syncer == nil && cfg.GRPCClient != nil {
		var err error
		syncer, err = NewUserSyncer(
			cfg.GRPCClient,
			WithInstanceInspector(cfg.XrayManager, cfg.XrayManager.InitialUsers),
		)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidServerConfig, err)
		}
		if initUsers := cfg.XrayManager.InitialUsers(); len(initUsers) > 0 {
			syncer.ResetFromConfig(initUsers)
		}
	}
	if syncer != nil {
		syncer.SetInstanceInspector(cfg.XrayManager, cfg.XrayManager.InitialUsers)
		cfg.XrayManager.SetOnConfigApplied(syncer.ResetFromConfig)
	}
	return syncer, nil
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
	if ln == nil {
		return fmt.Errorf("%w: listener is nil", ErrInvalidServerConfig)
	}
	if err := ValidateListenAddr(ln.Addr().String()); err != nil {
		_ = ln.Close()
		return err
	}

	tlsLn := tls.NewListener(ln, s.tlsConfig.Clone())
	httpSrv := s.newHTTPServer()

	serveErrCh := make(chan error, 1)
	go func() {
		err := httpSrv.Serve(tlsLn)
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				proto.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()

		switch r.URL.Path {
		case proto.PathHealth:
			dispatchMethod(w, r, http.MethodGet, s.handleHealth)
		case proto.PathMetrics:
			dispatchMethod(w, r, http.MethodGet, s.handleMetrics)
		case proto.PathHostInfo:
			dispatchMethod(w, r, http.MethodGet, s.handleHostInfo)
		case proto.PathXrayConfig:
			dispatchMethod(w, r, http.MethodPut, s.handleApplyConfig)
		case proto.PathXrayUsersSync:
			dispatchMethod(w, r, http.MethodPost, s.handleSyncUsers)
		case proto.PathProbeUpstream:
			dispatchMethod(w, r, http.MethodPost, s.handleProbeUpstream)
		case proto.PathProbeTransit:
			dispatchMethod(w, r, http.MethodPost, s.handleProbeTransit)
		case proto.PathXrayRestart:
			dispatchMethod(w, r, http.MethodPost, s.handleRestartXray)
		default:
			proto.WriteError(w, http.StatusNotFound, "not_found", "endpoint not found")
		}
	})
}

func dispatchMethod(w http.ResponseWriter, r *http.Request, allow string, h http.HandlerFunc) {
	if r.Method != allow {
		writeMethodNotAllowed(w, allow)
		return
	}
	h(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := s.xray.Status(r.Context())
	uptime := int64(s.clock().Sub(s.startedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	resp := proto.HealthResponse{
		AgentVersion:   s.agentVersion,
		XrayVersion:    status.XrayVersion,
		XrayRunning:    status.XrayRunning,
		ConfigHash:     status.ConfigHash,
		UptimeSec:      uptime,
		ActiveInbounds: status.ActiveInbounds,
		Role:           s.role,
	}
	if s.certExpiryFn != nil {
		if days := s.certExpiryFn(); days != nil && !math.IsNaN(*days) && !math.IsInf(*days, 0) {
			v := *days
			resp.CertExpiryDays = &v
		}
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	sys, err := s.sysMetrics.Collect()
	if err != nil {
		proto.WriteError(w, http.StatusInternalServerError, "metrics_error", "failed to collect host metrics")
		return
	}

	if s.grpcClient == nil || !s.isXrayRunning(r.Context()) {
		s.writeEmptyTrafficMetrics(w, sys)
		return
	}

	s.trafficPollMu.Lock()
	defer s.trafficPollMu.Unlock()

	s.syncMetricsInstanceLocked(r.Context())

	totals, terr := s.grpcClient.QueryUserTraffic(r.Context(), false)
	if terr != nil {
		if !s.isXrayRunning(r.Context()) {
			s.writeEmptyTrafficMetrics(w, sys)
			return
		}
		s.errorLog.Printf("metrics: xray QueryUserTraffic failed: %s", SanitizeError(terr))
		proto.WriteError(w, http.StatusBadGateway, "xray_grpc_error", "failed to query xray traffic stats")
		return
	}

	snap := s.trafficTracker.Prepare(totals)
	onlineIPs := s.collectUserOnlineIPs(r.Context(), totals)
	s.writeCommittedMetrics(w, r, sys, snap, onlineIPs)
}

func (s *Server) collectUserOnlineIPs(ctx context.Context, totals []proto.UserTrafficDelta) []proto.UserOnlineIP {
	querier, ok := s.grpcClient.(OnlineIPQuerier)
	if !ok {
		return nil
	}
	candidates := make([]string, 0, len(totals))
	for _, item := range totals {
		if item.Email != "" {
			candidates = append(candidates, item.Email)
		}
	}
	if s.syncer != nil {
		for _, users := range s.syncer.Snapshot() {
			for email := range users {
				candidates = append(candidates, email)
			}
		}
	}
	onlineIPs, err := querier.QueryUserOnlineIPs(ctx, candidates)
	if err != nil {
		s.errorLog.Printf("metrics: xray QueryUserOnlineIPs failed: %s", SanitizeError(err))
		return nil
	}
	return onlineIPs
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
	proto.WriteJSON(w, http.StatusOK, info)
}

func (s *Server) isXrayRunning(ctx context.Context) bool {
	return s.xray == nil || s.xray.Status(ctx).XrayRunning
}

func (s *Server) writeEmptyTrafficMetrics(w http.ResponseWriter, sys proto.SystemMetrics) {
	proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
		Timestamp:   s.clock().UTC().Unix(),
		System:      sys,
		UserTraffic: []proto.UserTrafficDelta{},
	})
}

func (s *Server) syncMetricsInstanceLocked(ctx context.Context) {
	curID, ierr := s.xray.InstanceID(ctx)
	if ierr != nil || curID == "" {
		return
	}
	if s.lastMetricsInstance != "" && curID != s.lastMetricsInstance {
		s.trafficTracker.Reset()
	}
	s.lastMetricsInstance = curID
}

func (s *Server) writeCommittedMetrics(
	w http.ResponseWriter,
	r *http.Request,
	sys proto.SystemMetrics,
	snap TrafficDeltaSnapshot,
	onlineIPs []proto.UserOnlineIP,
) {
	buf, merr := json.Marshal(proto.MetricsResponse{
		Timestamp:     s.clock().UTC().Unix(),
		System:        sys,
		UserTraffic:   snap.Deltas,
		UserOnlineIPs: onlineIPs,
	})
	if merr != nil {
		proto.WriteError(w, http.StatusInternalServerError, "internal_error", "failed to encode response")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	buf = append(buf, '\n')
	written, werr := w.Write(buf)
	if werr == nil {
		if ferr := http.NewResponseController(w).Flush(); ferr != nil && !errors.Is(ferr, http.ErrNotSupported) {
			werr = ferr
		}
	}
	if werr == nil && written == len(buf) && r.Context().Err() == nil {
		s.trafficTracker.Commit(snap)
	}
}

func (s *Server) handleApplyConfig(w http.ResponseWriter, r *http.Request) {
	var req proto.ApplyConfigRequest
	if err := proto.DecodeStrict(r.Body, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.xray.ApplyConfig(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidXrayConfig):
			proto.WriteError(w, http.StatusBadRequest, "invalid_config", SanitizeError(err))
		case errors.Is(err, ErrSymlink):
			proto.WriteError(w, http.StatusInternalServerError, "fs_error", "refusing to follow symlink")
		case errors.Is(err, ErrInsecurePermissions):
			proto.WriteError(w, http.StatusInternalServerError, "fs_error", "insecure file or directory permissions")
		default:
			proto.WriteError(w, http.StatusInternalServerError, "apply_error", "failed to apply xray configuration")
		}
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSyncUsers(w http.ResponseWriter, r *http.Request) {
	if s.syncer == nil {
		proto.WriteError(w, http.StatusServiceUnavailable, "grpc_unavailable", "xray user sync is not configured")
		return
	}

	var req proto.SyncUsersRequest
	if err := proto.DecodeStrict(r.Body, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	unlock := s.xray.RLockLifecycle()
	defer unlock()

	resp, err := s.syncer.Sync(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrProtectedInbound):
			proto.WriteError(w, http.StatusBadRequest, "protected_inbound", SanitizeError(err))
		case errors.Is(err, ErrInvalidSyncRequest):
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
		default:
			proto.WriteError(w, http.StatusInternalServerError, "sync_error", "failed to sync xray users")
		}
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleProbeUpstream(w http.ResponseWriter, r *http.Request) {
	var req proto.ProbeUpstreamRequest
	if err := proto.DecodeStrict(r.Body, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.prober.Probe(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidProbeRequest) {
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
			return
		}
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
	if err := proto.DecodeStrict(r.Body, &req, s.maxBodyBytes); err != nil {
		writeDecodeError(w, err)
		return
	}

	resp, err := s.transitProber.ProbeTransit(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidTransitProbeRequest) {
			proto.WriteError(w, http.StatusBadRequest, "invalid_request", SanitizeError(err))
			return
		}
		proto.WriteError(w, http.StatusInternalServerError, "probe_error", "failed to execute transit probe")
		return
	}
	proto.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRestartXray(w http.ResponseWriter, r *http.Request) {
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1024))
	}
	resp := s.xray.Restart(r.Context())
	proto.WriteJSON(w, http.StatusOK, resp)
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
	proto.WriteError(w, http.StatusBadRequest, "bad_request", SanitizeError(err))
}

func validateServerTLSConfig(cfg *tls.Config) error {
	if cfg == nil {
		return errors.New("TLS configuration is required")
	}
	if cfg.MinVersion < tls.VersionTLS13 {
		return errors.New("TLS MinVersion must be TLS 1.3")
	}
	if cfg.ClientAuth != tls.RequireAndVerifyClientCert {
		return errors.New("TLS ClientAuth must be RequireAndVerifyClientCert")
	}
	if cfg.ClientCAs == nil {
		return errors.New("TLS ClientCAs pool is required")
	}
	if cfg.VerifyConnection == nil && cfg.VerifyPeerCertificate == nil {
		return errors.New("TLS client identity verification hook (VerifyConnection or VerifyPeerCertificate) is required")
	}
	if len(cfg.Certificates) == 0 && cfg.GetCertificate == nil {
		return errors.New("TLS server certificate is required")
	}
	return nil
}
