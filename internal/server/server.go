package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/webhooks"
	"github.com/prorok210/waygate/web"
)

// Server implements the Admin/UI HTTP API (/api/v1/*) and embedded SPA handler.
// It is strictly isolated from the public Subscription listener.
type Server struct {
	store                     *store.Store
	auth                      *auth.Manager
	cipher                    auth.Cipher
	rateLimiter               *auth.RateLimiter
	loginBackoff              *auth.AccountBackoff
	loginGlobalBackoff        *auth.AccountBackoff
	loginGlobalIPsMu          sync.Mutex
	loginGlobalIPs            map[string]map[string]time.Time
	stepUpLimiter             *auth.RateLimiter
	notifyTestLimiter         *auth.RateLimiter
	probeAgentLimiter         *auth.RateLimiter
	mirrorOpLimiter           *auth.RateLimiter
	gatewayProbeLimiter       *auth.RateLimiter
	providerZonesLimiter      *auth.RateLimiter
	trustProxyClient          bool
	trustedProxies            []netip.Prefix
	secureCookies             string
	allowUnsafeRawConfig      bool
	allowedCustomAPIOrigins   []string
	allowedCustomAPIOriginSet map[string]struct{}

	nodes                NodeController
	gateways             GatewayService
	chains               ChainService
	mirrors              MirrorService
	tlsCerts             NodeTLSCertService
	ip                   IPService
	notify               NotifyTester
	alertNotifier        AlertNotifier
	eventEmitter         EventEmitter
	webhookTester        WebhookTester
	webhookTestLimiter   *auth.RateLimiter
	securityWebhook      config.SecurityWebhookConfig
	webhookLimiter       *auth.RateLimiter
	subPreviewer         SubPreviewer
	settings             SettingsService
	catalog              ProviderCatalog
	providerResolver     ProviderResolver
	coreRegistry         *core.Registry
	pkiDir               string
	tunnelStatus         TunnelStatusProvider
	evictNodeMTLSClient  func(node store.Node, serialHex string)
	agentTunnelEnabled   bool
	agentTunnelListen    string
	agentTunnelPublicURL string
	resolveIPs           func(ctx context.Context, host string) ([]netip.Addr, error)
	resetMonitorTarget   func(nodeID int64, ip string)

	webEmbedded bool
	now         func() time.Time
	logger      *slog.Logger
	reconcileMu *sync.Mutex

	sseHub               *SSEHub
	connectedIPs         ConnectedIPProvider
	latestNodeSnapshot   func(nodeID int64) (metrics.NodeSnapshot, bool)
	onTopologyChanged    func()
	isLeader             func() bool
	latestMetricOverride any
	totpAlertMu          sync.Mutex
	totpAlertLastAt      map[int64]time.Time

	apiMux        *http.ServeMux
	routePolicies map[string]routePolicy
	spa           http.Handler
}

// New validates dependencies and builds a ready-to-serve Admin/UI HTTP Server.
func New(cfg Config) (*Server, error) {
	if cfg.Store == nil {
		return nil, errors.New("server: store is required")
	}
	secureCookies, err := normalizeSecureCookies(cfg.SecureCookies)
	if err != nil {
		return nil, err
	}
	trustedProxies, err := normalizeTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}
	allowedOrigins, allowedOriginSet, err := normalizeServerAllowedCustomAPIOrigins(cfg.AllowedCustomAPIOrigins)
	if err != nil {
		return nil, err
	}

	nowFn := resolveServerNowFn(cfg.Now)
	authMgr, err := resolveAuthManager(cfg, nowFn)
	if err != nil {
		return nil, err
	}
	settingsSvc, subPrev, err := resolveServerSettingsAndPreviewer(cfg, allowedOrigins)
	if err != nil {
		return nil, err
	}

	fsys, embedded := resolveServerWebFS(cfg)
	catalog := resolveServerCatalog(cfg.ProviderCatalog)

	s := &Server{
		store:                     cfg.Store,
		auth:                      authMgr,
		cipher:                    cfg.Cipher,
		trustProxyClient:          cfg.TrustProxyClient,
		trustedProxies:            trustedProxies,
		secureCookies:             secureCookies,
		allowUnsafeRawConfig:      cfg.AllowUnsafeRawConfig,
		allowedCustomAPIOrigins:   allowedOrigins,
		allowedCustomAPIOriginSet: allowedOriginSet,
		nodes:                     cfg.Nodes,
		gateways:                  cfg.Gateways,
		chains:                    cfg.Chains,
		mirrors:                   cfg.Mirrors,
		tlsCerts:                  cfg.TLSCerts,
		ip:                        cfg.IP,
		notify:                    cfg.Notify,
		alertNotifier:             cfg.AlertNotifier,
		eventEmitter:              cfg.EventEmitter,
		webhookTester:             cfg.WebhookTester,
		securityWebhook:           cfg.SecurityWebhook,
		subPreviewer:              subPrev,
		settings:                  settingsSvc,
		catalog:                   catalog,
		providerResolver:          resolveServerProviderResolver(cfg, catalog),
		coreRegistry:              resolveCoreRegistry(cfg.CoreRegistry),
		pkiDir:                    strings.TrimSpace(cfg.PKIDir),
		tunnelStatus:              cfg.TunnelStatus,
		evictNodeMTLSClient:       cfg.EvictNodeMTLSClient,
		agentTunnelEnabled:        cfg.AgentTunnelEnabled,
		agentTunnelListen:         strings.TrimSpace(cfg.AgentTunnelListen),
		agentTunnelPublicURL:      strings.TrimSpace(cfg.AgentTunnelPublicURL),
		resolveIPs:                cfg.ResolveIPs,
		resetMonitorTarget:        cfg.ResetMonitorTarget,
		webEmbedded:               embedded,
		now:                       nowFn,
		logger:                    cfg.Logger,
		reconcileMu:               cfg.ReconcileMu,
		sseHub:                    resolveServerSSEHub(cfg.SSEHub, nowFn),
		connectedIPs:              cfg.ConnectedIPs,
		latestNodeSnapshot:        cfg.LatestNodeSnapshot,
		onTopologyChanged:         cfg.OnTopologyChanged,
		isLeader:                  cfg.IsLeader,
		apiMux:                    http.NewServeMux(),
		spa:                       newSPAHandler(fsys),
	}

	s.initLimiters(cfg, nowFn)
	s.auth.SetOnTOTPBackoff(s.handleTOTPBackoffAlert)
	s.registerRoutes()
	return s, nil
}

func (s *Server) initLimiters(cfg Config, nowFn func() time.Time) {
	s.rateLimiter = resolveServerRateLimiter(cfg.RateLimiter, nowFn)
	s.loginBackoff = resolveServerLoginBackoff(cfg.LoginBackoff, nowFn)
	s.loginGlobalBackoff = resolveServerLoginGlobalBackoff(cfg.LoginGlobalBackoff, nowFn)
	s.loginGlobalIPs = make(map[string]map[string]time.Time)
	s.stepUpLimiter = resolveServerStepUpLimiter(cfg.StepUpLimiter, nowFn)
	s.notifyTestLimiter = resolveServerNotifyTestLimiter(cfg.NotifyTestLimiter, nowFn)
	s.probeAgentLimiter = resolveServerProbeAgentLimiter(cfg.ProbeAgentLimiter, nowFn)
	s.mirrorOpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 20, Window: time.Minute, Now: nowFn})
	s.gatewayProbeLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 15, Window: time.Minute, Now: nowFn})
	s.providerZonesLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 15, Window: time.Minute, Now: nowFn})
	s.webhookTestLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 10, Window: time.Minute, Now: nowFn})
	s.webhookLimiter = newSecurityWebhookLimiter(cfg.SecurityWebhook, nowFn)
}

func resolveServerNowFn(fn func() time.Time) func() time.Time {
	if fn != nil {
		return fn
	}
	return func() time.Time { return time.Now().UTC() }
}

func resolveServerRateLimiter(rl *auth.RateLimiter, nowFn func() time.Time) *auth.RateLimiter {
	if rl != nil {
		return rl
	}
	return auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  20,
		Window: time.Minute,
		Now:    nowFn,
	})
}

func resolveServerLoginBackoff(b *auth.AccountBackoff, nowFn func() time.Time) *auth.AccountBackoff {
	if b != nil {
		return b
	}
	return auth.NewAccountBackoff(auth.AccountBackoffConfig{Now: nowFn})
}

func resolveServerLoginGlobalBackoff(b *auth.AccountBackoff, nowFn func() time.Time) *auth.AccountBackoff {
	if b != nil {
		return b
	}
	return auth.NewAccountBackoff(auth.AccountBackoffConfig{
		Threshold:  15,
		BaseDelay:  2 * time.Second,
		Multiplier: 2,
		MaxDelay:   30 * time.Second,
		Now:        nowFn,
	})
}

func resolveServerStepUpLimiter(rl *auth.RateLimiter, nowFn func() time.Time) *auth.RateLimiter {
	if rl != nil {
		return rl
	}
	return auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		Now:    nowFn,
	})
}

func resolveServerNotifyTestLimiter(rl *auth.RateLimiter, nowFn func() time.Time) *auth.RateLimiter {
	if rl != nil {
		return rl
	}
	return auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  5,
		Window: time.Minute,
		Now:    nowFn,
	})
}

func resolveServerProbeAgentLimiter(rl *auth.RateLimiter, nowFn func() time.Time) *auth.RateLimiter {
	if rl != nil {
		return rl
	}
	return auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  15,
		Window: time.Minute,
		Now:    nowFn,
	})
}

func normalizeServerAllowedCustomAPIOrigins(raw []string) ([]string, map[string]struct{}, error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	norm, err := config.ValidateAllowedCustomAPIOrigins(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("server: %w", err)
	}
	set := make(map[string]struct{}, len(norm))
	for _, o := range norm {
		set[o] = struct{}{}
	}
	return norm, set, nil
}

func resolveServerCatalog(cat ProviderCatalog) ProviderCatalog {
	if cat != nil {
		return cat
	}
	return ipmgmt.DefaultCatalog()
}

func resolveServerSSEHub(hub *SSEHub, nowFn func() time.Time) *SSEHub {
	if hub != nil {
		return hub
	}
	return NewSSEHub(SSEHubConfig{Now: nowFn})
}

func normalizeTrustedProxies(prefixes []netip.Prefix) ([]netip.Prefix, error) {
	if prefixes == nil {
		return nil, nil
	}
	cp := make([]netip.Prefix, 0, len(prefixes))
	for _, pfx := range prefixes {
		if !pfx.IsValid() || pfx.Bits() == 0 || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() || pfx != pfx.Masked() {
			return nil, errors.New("server: trusted_proxies must contain valid canonical non-/0 IPv4 or IPv6 CIDRs")
		}
		cp = append(cp, pfx)
	}
	return cp, nil
}

func (s *Server) effectiveLogger() *slog.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

func (s *Server) lockReconcile() func() {
	if s == nil || s.reconcileMu == nil {
		return func() {}
	}
	s.reconcileMu.Lock()
	return s.reconcileMu.Unlock
}

func normalizeSecureCookies(raw string) (string, error) {
	sc := strings.ToLower(strings.TrimSpace(raw))
	if sc == "" {
		return auth.SecureCookiesAuto, nil
	}
	switch sc {
	case auth.SecureCookiesAuto, auth.SecureCookiesAlways, auth.SecureCookiesNever:
		return sc, nil
	default:
		return "", errors.New("server: secure_cookies must be auto, always, or never")
	}
}

func resolveAuthManager(cfg Config, nowFn func() time.Time) (*auth.Manager, error) {
	if cfg.Auth != nil {
		return cfg.Auth, nil
	}
	return auth.NewManager(auth.ManagerConfig{
		Store:  cfg.Store,
		Cipher: cfg.Cipher,
		Now:    nowFn,
	})
}

func newSecurityWebhookLimiter(cfg config.SecurityWebhookConfig, nowFn func() time.Time) *auth.RateLimiter {
	limit := cfg.RateLimitPerMin
	if limit <= 0 {
		limit = config.DefaultSecurityWebhookRateLimitPerMin
	}
	return auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  limit,
		Window: time.Minute,
		Now:    nowFn,
	})
}

func resolveCoreRegistry(reg *core.Registry) *core.Registry {
	if reg != nil {
		return reg
	}
	return driver.DefaultRegistry()
}

func (s *Server) effectiveCoreRegistry() *core.Registry {
	if s == nil {
		return resolveCoreRegistry(nil)
	}
	return resolveCoreRegistry(s.coreRegistry)
}

func resolveServerProviderResolver(cfg Config, catalog ProviderCatalog) ProviderResolver {
	if cfg.ProviderResolver != nil {
		return cfg.ProviderResolver
	}
	return defaultProviderResolver{
		cipher:     cfg.Cipher,
		catalog:    catalog,
		httpClient: ipmgmt.NewHTTPClient(ipmgmt.DefaultHTTPTimeout),
	}
}

func resolveServerSettingsAndPreviewer(cfg Config, allowedOrigins []string) (SettingsService, SubPreviewer, error) {
	settingsSvc := cfg.Settings
	var defaultMgr *RuntimeSettingsManager
	if settingsSvc == nil {
		var err error
		defaultMgr, err = NewRuntimeSettingsManager(RuntimeSettingsConfig{
			Store:                   cfg.Store,
			Cipher:                  cfg.Cipher,
			ProviderCatalog:         resolveServerCatalog(cfg.ProviderCatalog),
			AllowedCustomAPIOrigins: append([]string(nil), allowedOrigins...),
			General: clustersync.GeneralSettings{
				SubBaseURL:         cfg.SubBaseURL,
				SubMirrorURLs:      append([]string(nil), cfg.SubMirrorURLs...),
				SubPrefix:          cfg.SubPrefix,
				ProfileTitle:       cfg.ProfileTitle,
				ProfileUpdateHours: cfg.ProfileUpdateHours,
			},
			SubPageTemplateHTML: cfg.SubPageTemplateHTML,
		})
		if err != nil {
			return nil, nil, err
		}
		settingsSvc = defaultMgr
	}
	subPrev := cfg.SubPreviewer
	if subPrev == nil {
		if defaultMgr != nil {
			subPrev = defaultMgr
		} else {
			subPrev = DefaultSubPreviewer{
				BaseURL:    cfg.SubBaseURL,
				MirrorURLs: append([]string(nil), cfg.SubMirrorURLs...),
				Prefix:     cfg.SubPrefix,
			}
		}
	}
	return settingsSvc, subPrev, nil
}

func resolveServerWebFS(cfg Config) (fs.FS, bool) {
	var fsys fs.FS
	embedded := web.Embedded()
	if cfg.WebFS != nil {
		fsys = cfg.WebFS
		embedded = true
	} else if d, err := web.DistFS(); err == nil {
		fsys = d
	}
	if cfg.WebEmbedded != nil {
		embedded = *cfg.WebEmbedded
	}
	return fsys, embedded
}

// Auth returns the server's authentication manager.
func (s *Server) Auth() *auth.Manager {
	return s.auth
}

func (s *Server) emitWebhookEvent(eventType string, data map[string]any) {
	if s != nil && s.eventEmitter != nil && webhooks.IsValidEventType(eventType) {
		s.eventEmitter.Emit(eventType, data)
	}
}

// SSEHub returns the Server-Sent Events broadcaster used by /api/v1/events/stream.
func (s *Server) SSEHub() *SSEHub {
	return s.sseHub
}

// Close closes the server's SSE hub so active event streams exit promptly during shutdown.
func (s *Server) Close() {
	if s != nil && s.sseHub != nil {
		s.sseHub.Close()
	}
}

// ServeHTTP routes /api and /api/* strictly to the JSON API mux (never falling
// through to SPA index.html) and serves all other routes via the embedded SPA handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if auth.IsSecureRequest(r, s.trustProxyClient, s.trustedProxies...) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	if r.URL.Path == "/api" {
		s.handleAPINotFound(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		setAPISecurityHeaders(w.Header())
		if s.isStandbyWriteBlocked(r) {
			w.Header().Set("Retry-After", "2")
			writeError(w, http.StatusServiceUnavailable, "standby_read_only", "control plane replica is in standby mode")
			return
		}
		s.apiMux.ServeHTTP(w, r)
		return
	}
	s.spa.ServeHTTP(w, r)
}

func (s *Server) isStandbyWriteBlocked(r *http.Request) bool {
	if s.isLeader == nil || s.isLeader() {
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func (s *Server) registerRoutes() {
	m := s.apiMux
	s.registerAuthRoutes(m)
	s.registerClusterRoutes(m)
	s.registerEventRoutes(m)
	s.registerOpsAndSettingsRoutes(m)

	// Catch-all for unknown /api/* routes (must always return JSON 404, never SPA HTML).
	m.HandleFunc("/api/", s.handleAPINotFound)
}

func (s *Server) registerEventRoutes(m *http.ServeMux) {
	s.handleRoute(m, "/api/v1/events/stream", routePolicy{http.MethodGet: auth.RoleViewer}, s.routeEventsStream)
}

func (s *Server) registerAuthRoutes(m *http.ServeMux) {
	s.handleRoute(m, "/api/v1/health", routePolicy{http.MethodGet: rolePublic}, s.routeHealth)
	s.handleRoute(m, "/api/v1/ready", routePolicy{http.MethodGet: rolePublic}, s.routeReady)
	s.handleRoute(m, "/api/v1/auth/login", routePolicy{http.MethodPost: rolePublic}, s.routeLogin)
	s.handleRoute(m, "/api/v1/auth/totp", routePolicy{http.MethodPost: rolePublic}, s.routeTOTPVerify)
	s.handleRoute(m, "/api/v1/auth/logout", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeLogout)
	s.handleRoute(m, "/api/v1/auth/me", routePolicy{http.MethodGet: auth.RoleViewer}, s.routeMe)
	s.handleRoute(m, "/api/v1/auth/step-up", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeAuthStepUp)
	s.handleRoute(m, "/api/v1/auth/step-up/lock", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeAuthStepUpLock)
	s.handleRoute(m, "/api/v1/auth/totp/setup", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeTOTPSetup)
	s.handleRoute(m, "/api/v1/auth/totp/enable", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeTOTPEnable)
	s.handleRoute(m, "/api/v1/auth/totp/disable", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeTOTPDisable)
	s.handleRoute(m, "/api/v1/auth/totp/recovery-codes/regenerate", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeTOTPRecoveryCodesRegenerate)
	s.handleRoute(m, "/api/v1/auth/sessions", routePolicy{http.MethodGet: auth.RoleViewer}, s.routeAuthSessions)
	s.handleRoute(m, "/api/v1/auth/sessions/revoke-others", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeAuthSessionsRevokeOthers)
	s.handleRoute(m, "/api/v1/auth/sessions/{id}", routePolicy{http.MethodDelete: auth.RoleViewer}, s.routeAuthSessionByID)
	s.handleRoute(m, "/api/v1/auth/change-password", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeAuthChangePassword)
	s.handleRoute(m, "/api/v1/auth/passkeys", routePolicy{http.MethodGet: auth.RoleViewer}, s.routePasskeys)
	s.handleRoute(m, "/api/v1/auth/passkeys/{id}", routePolicy{http.MethodDelete: auth.RoleViewer}, s.routePasskeyByID)
	s.handleRoute(m, "/api/v1/auth/passkeys/register/begin", routePolicy{http.MethodPost: auth.RoleViewer}, s.routePasskeyRegisterBegin)
	s.handleRoute(m, "/api/v1/auth/passkeys/register/finish", routePolicy{http.MethodPost: auth.RoleViewer}, s.routePasskeyRegisterFinish)
	s.handleRoute(m, "/api/v1/auth/passkeys/login/begin", routePolicy{http.MethodPost: rolePublic}, s.routePasskeyLoginBegin)
	s.handleRoute(m, "/api/v1/auth/passkeys/login/finish", routePolicy{http.MethodPost: rolePublic}, s.routePasskeyLoginFinish)
	s.handleRoute(m, "/api/v1/auth/passkeys/step-up/begin", routePolicy{http.MethodPost: auth.RoleViewer}, s.routePasskeyStepUpBegin)
	s.handleRoute(m, "/api/v1/auth/passkeys/step-up/finish", routePolicy{http.MethodPost: auth.RoleViewer}, s.routePasskeyStepUpFinish)
}

func (s *Server) registerClusterRoutes(m *http.ServeMux) {
	readOnly := routePolicy{http.MethodGet: auth.RoleViewer}
	opPost := routePolicy{http.MethodPost: auth.RoleOperator}
	opDelete := routePolicy{http.MethodDelete: auth.RoleOperator}

	s.handleRoute(m, "/api/v1/cluster/pending", readOnly, s.routeClusterPending)
	s.handleRoute(m, "/api/v1/cluster/apply", opPost, s.routeClusterApply)
	s.handleRoute(m, "/api/v1/cores", readOnly, s.routeCores)
	s.handleRoute(m, "/api/v1/nodes", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeNodes)
	s.handleRoute(m, "/api/v1/node-join-tokens", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeNodeJoinTokens)
	s.handleRoute(m, "/api/v1/node-join-tokens/{id}", opDelete, s.routeNodeJoinTokenByID)
	s.handleRoute(m, "/api/v1/nodes/probe-agent", opPost, s.routeNodesProbeAgent)
	s.handleRoute(m, "/api/v1/nodes/reality-keygen", opPost, s.routeNodesRealityKeygen)
	s.handleRoute(m, "/api/v1/nodes/{id}", routePolicy{http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeNodeByID)
	s.handleRoute(m, "/api/v1/nodes/{id}/core/switch", opPost, s.routeNodeCoreSwitch)
	s.handleRoute(m, "/api/v1/nodes/{id}/core/install", opPost, s.routeNodeCoreInstall)
	s.handleRoute(m, "/api/v1/nodes/{id}/core/install/status", readOnly, s.routeNodeCoreInstallStatus)
	s.handleRoute(m, "/api/v1/nodes/{id}/core/releases", readOnly, s.routeNodeCoreReleases)
	s.handleRoute(m, "/api/v1/nodes/{id}/hostinfo", readOnly, s.routeNodeHostInfo)
	s.handleRoute(m, "/api/v1/nodes/{id}/detail", readOnly, s.routeNodeDetail)
	s.handleRoute(m, "/api/v1/nodes/{id}/config", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPut: auth.RoleOperator}, s.routeNodeConfig)
	s.handleRoute(m, "/api/v1/nodes/{id}/config/reveal-secrets", routePolicy{http.MethodPost: auth.RoleOwner}, s.routeNodeConfigRevealSecrets)
	s.handleRoute(m, "/api/v1/nodes/{id}/config/preview", opPost, s.routeNodeConfigPreview)
	s.handleRoute(m, "/api/v1/nodes/{id}/config/validate", opPost, s.routeNodeConfigValidate)
	s.handleRoute(m, "/api/v1/nodes/{id}/config/reset", opPost, s.routeNodeConfigReset)
	s.handleRoute(m, "/api/v1/nodes/{id}/dns/sync", opPost, s.routeNodeDNSSync)
	s.handleRoute(m, "/api/v1/nodes/{id}/sync", opPost, s.routeNodeSync)
	s.handleRoute(m, "/api/v1/nodes/{id}/restart", opPost, s.routeNodeRestart)
	s.handleRoute(m, "/api/v1/nodes/{id}/pki/revoke", routePolicy{http.MethodPost: auth.RoleOwner}, s.routeNodePKIRevoke)
	s.handleRoute(m, "/api/v1/nodes/{id}/tls-certs", readOnly, s.routeNodeTLSCerts)
	s.handleRoute(m, "/api/v1/nodes/{id}/tls-certs/{certId}/renew", opPost, s.routeNodeTLSCertRenew)
	s.handleRoute(m, "/api/v1/nodes/{id}/routing-profiles", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPut: auth.RoleOperator}, s.routeNodeRoutingProfiles)

	s.handleRoute(m, "/api/v1/users", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeUsers)
	s.handleRoute(m, "/api/v1/users/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeUserByID)
	s.handleRoute(m, "/api/v1/users/{id}/ip-history", readOnly, s.routeUserIPHistory)
	s.handleRoute(m, "/api/v1/subscriptions", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeSubscriptions)
	s.handleRoute(m, "/api/v1/subscriptions/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeSubscriptionByID)
	s.handleRoute(m, "/api/v1/subscriptions/{id}/rotate-token", opPost, s.routeSubscriptionRotateToken)
	s.handleRoute(m, "/api/v1/subscriptions/{id}/subscription", routePolicy{http.MethodGet: auth.RoleOperator}, s.routeSubscriptionLinks)
	s.handleRoute(m, "/api/v1/subscriptions/bulk", opPost, s.routeSubscriptionsBulk)
	s.handleRoute(m, "/api/v1/subscriptions/{id}/devices", readOnly, s.routeSubscriptionDevices)
	s.handleRoute(m, "/api/v1/subscriptions/{id}/devices/{deviceId}", opDelete, s.routeSubscriptionDeviceByID)
	s.handleRoute(m, "/api/v1/subscriptions/{id}/ip-history", readOnly, s.routeSubscriptionIPHistory)
	s.handleRoute(m, "/api/v1/access-groups", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeAccessGroups)
	s.handleRoute(m, "/api/v1/access-groups/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeAccessGroupByID)

	s.handleRoute(m, "/api/v1/metrics/summary", readOnly, s.routeMetricsSummary)
	s.handleRoute(m, "/api/v1/metrics/timeseries", readOnly, s.routeMetricsTimeseries)
	s.handleRoute(m, "/api/v1/alerts/rules", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeAlertRules)
	s.handleRoute(m, "/api/v1/alerts/rules/{id}", routePolicy{http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeAlertRuleByID)
	s.handleRoute(m, "/api/v1/alerts/events", readOnly, s.routeAlertEvents)
	s.handleRoute(m, "/api/v1/alerts/mutes", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeAlertMutes)
	s.handleRoute(m, "/api/v1/alerts/mutes/{id}", opDelete, s.routeAlertMuteByID)
	s.handleRoute(m, "/api/v1/alerts/webhook/security", routePolicy{http.MethodPost: rolePublic}, s.routeSecurityWebhook)
	s.handleRoute(m, "/api/v1/alerts/webhook/security/status", readOnly, s.routeSecurityWebhookStatus)
}

func (s *Server) registerOpsAndSettingsRoutes(m *http.ServeMux) {
	readOnly := routePolicy{http.MethodGet: auth.RoleViewer}
	opPost := routePolicy{http.MethodPost: auth.RoleOperator}
	ownerPost := routePolicy{http.MethodPost: auth.RoleOwner}
	readOwnerWrite := routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPut: auth.RoleOwner}

	s.handleRoute(m, "/api/v1/gateways", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeGateways)
	s.handleRoute(m, "/api/v1/gateways/probe", opPost, s.routeGatewayRawProbe)
	s.handleRoute(m, "/api/v1/gateways/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeGatewayByID)
	s.handleRoute(m, "/api/v1/gateways/{id}/probe", opPost, s.routeGatewayProbe)
	s.handleRoute(m, "/api/v1/chains", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeChains)
	s.handleRoute(m, "/api/v1/chains/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeChainByID)
	s.handleRoute(m, "/api/v1/chains/{id}/probe", opPost, s.routeChainProbe)
	s.handleRoute(m, "/api/v1/chains/validate", routePolicy{http.MethodPost: auth.RoleViewer}, s.routeValidateChainTopology)
	s.handleRoute(m, "/api/v1/routing-profiles", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeRoutingProfiles)
	s.handleRoute(m, "/api/v1/routing-profiles/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeRoutingProfileByID)

	s.handleRoute(m, "/api/v1/mirrors", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOperator}, s.routeMirrors)
	s.handleRoute(m, "/api/v1/mirrors/preflight", opPost, s.routeMirrorPreflight)
	s.handleRoute(m, "/api/v1/mirrors/{id}", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPatch: auth.RoleOperator, http.MethodDelete: auth.RoleOperator}, s.routeMirrorByID)
	s.handleRoute(m, "/api/v1/mirrors/{id}/check", opPost, s.routeMirrorCheck)
	s.handleRoute(m, "/api/v1/mirrors/{id}/renew", opPost, s.routeMirrorRenew)

	s.handleRoute(m, "/api/v1/ip/checks", readOnly, s.routeIPChecks)
	s.handleRoute(m, "/api/v1/ip/checks/run", opPost, s.routeIPChecksRun)
	s.handleRoute(m, "/api/v1/providers", routePolicy{http.MethodGet: auth.RoleViewer, http.MethodPost: auth.RoleOwner}, s.routeProviders)
	s.handleRoute(m, "/api/v1/providers/catalog", readOnly, s.routeProvidersCatalog)
	s.handleRoute(m, "/api/v1/providers/test", ownerPost, s.routeProvidersTest)
	s.handleRoute(m, "/api/v1/providers/zones", opPost, s.routeProvidersZones)
	s.handleRoute(m, "/api/v1/providers/{id}", routePolicy{http.MethodPatch: auth.RoleOwner, http.MethodDelete: auth.RoleOwner}, s.routeProviderByID)
	s.handleRoute(m, "/api/v1/providers/{id}/test", ownerPost, s.routeProviderTestByID)

	s.handleRoute(m, "/api/v1/admins", routePolicy{http.MethodGet: auth.RoleOwner, http.MethodPost: auth.RoleOwner}, s.routeAdmins)
	s.handleRoute(m, "/api/v1/admins/{id}", routePolicy{http.MethodPatch: auth.RoleOwner, http.MethodDelete: auth.RoleOwner}, s.routeAdminByID)
	s.handleRoute(m, "/api/v1/admins/{id}/reset-password", ownerPost, s.routeAdminResetPassword)
	s.handleRoute(m, "/api/v1/api-tokens", routePolicy{http.MethodGet: auth.RoleOwner, http.MethodPost: auth.RoleOwner}, s.routeAPITokens)
	s.handleRoute(m, "/api/v1/api-tokens/{id}", routePolicy{http.MethodDelete: auth.RoleOwner}, s.routeAPITokenByID)
	s.handleRoute(m, "/api/v1/webhooks", routePolicy{http.MethodGet: auth.RoleOwner, http.MethodPost: auth.RoleOwner}, s.routeWebhooks)
	s.handleRoute(m, "/api/v1/webhooks/{id}", routePolicy{http.MethodGet: auth.RoleOwner, http.MethodPatch: auth.RoleOwner, http.MethodDelete: auth.RoleOwner}, s.routeWebhookByID)
	s.handleRoute(m, "/api/v1/webhooks/{id}/rotate-secret", ownerPost, s.routeWebhookRotateSecret)
	s.handleRoute(m, "/api/v1/webhooks/{id}/test", ownerPost, s.routeWebhookTest)
	s.handleRoute(m, "/api/v1/webhooks/{id}/deliveries", routePolicy{http.MethodGet: auth.RoleOwner}, s.routeWebhookDeliveries)
	s.handleRoute(m, "/api/v1/settings", readOwnerWrite, s.routeSettingsCore)
	s.handleRoute(m, "/api/v1/settings/general", readOwnerWrite, s.routeSettingsGeneral)
	s.handleRoute(m, "/api/v1/settings/mirrors", readOwnerWrite, s.routeSettingsMirrors)
	s.handleRoute(m, "/api/v1/settings/telegram", readOwnerWrite, s.routeSettingsTelegram)
	s.handleRoute(m, "/api/v1/settings/subscription-page", readOwnerWrite, s.routeSettingsSubscriptionPage)
	s.handleRoute(m, "/api/v1/settings/subscription-page/preview", opPost, s.routeSettingsSubscriptionPagePreview)
	s.handleRoute(m, "/api/v1/settings/subscription-page/reset", ownerPost, s.routeSettingsSubscriptionPageReset)

	s.handleRoute(m, "/api/v1/audit", readOnly, s.routeAudit)
	s.handleRoute(m, "/api/v1/search", readOnly, s.routeSearchEntities)
	s.handleRoute(m, "/api/v1/notify/test", opPost, s.routeNotifyTest)
	s.handleRoute(m, "/api/v1/system/database", readOnly, s.routeSystemDatabase)
	s.handleRoute(m, "/api/v1/system/proxy-check", routePolicy{http.MethodGet: auth.RoleOperator}, s.routeSystemProxyCheck)
	s.handleRoute(m, "/api/v1/system/encryption-health", routePolicy{http.MethodGet: auth.RoleOperator}, s.routeSystemEncryptionHealth)
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
}

// requireAuth verifies either a scoped Bearer PAT or the session cookie and, on unsafe HTTP
// methods using cookie auth, enforces both same-origin validation and constant-time CSRF matching.
func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (*auth.AuthContext, bool) {
	if ac, ok := r.Context().Value(authContextKey{}).(*auth.AuthContext); ok && ac != nil {
		return ac, true
	}
	clientAddr := ratelimit.ExactClientAddr(r, s.trustProxyClient, s.trustedProxies...)
	ac, err := s.auth.AuthenticateRequestWithClientAddr(r.Context(), r, clientAddr)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAPITokenCIDRDenied):
			writeError(w, http.StatusForbidden, "forbidden", "API token is not allowed from this IP address")
		case errors.Is(err, auth.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "authentication check failed")
		}
		return nil, false
	}

	if !ac.IsPAT && auth.IsUnsafeMethod(r.Method) {
		if err := auth.ValidateCSRF(r, ac.Session.CSRFToken, s.trustProxyClient, s.trustedProxies...); err != nil {
			if errors.Is(err, auth.ErrCrossSiteRequest) {
				writeError(w, http.StatusForbidden, "csrf_failed", "cross-site request blocked")
			} else {
				writeError(w, http.StatusForbidden, "csrf_failed", "invalid or missing CSRF token")
			}
			return nil, false
		}
	}
	if !ac.IsPAT && ac.SessionExtended {
		if cookie, err := r.Cookie(auth.SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			auth.SetSessionCookie(w, r, cookie.Value, ac.Session.ExpiresAt, s.now(), s.cookieOptions())
			auth.SetCSRFCookie(w, r, ac.Session.CSRFToken, ac.Session.ExpiresAt, s.now(), s.cookieOptions())
		}
	}
	return ac, true
}

// UnlockAdminByUsername clears in-memory login, TOTP, and step-up backoff counters for username.
func (s *Server) UnlockAdminByUsername(ctx context.Context, username string) {
	normUser := strings.ToLower(strings.TrimSpace(username))
	if normUser == "" {
		return
	}
	if s.loginGlobalBackoff != nil {
		s.loginGlobalBackoff.Reset(normUser)
	}
	s.loginGlobalIPsMu.Lock()
	ips := s.loginGlobalIPs[normUser]
	delete(s.loginGlobalIPs, normUser)
	s.loginGlobalIPsMu.Unlock()
	if s.loginBackoff != nil {
		for ipBucket := range ips {
			s.loginBackoff.Reset(loginBackoffPairKey(ipBucket, normUser))
		}
	}
	if s.store != nil && s.auth != nil {
		if adm, err := s.store.GetAdminByUsername(ctx, normUser); err == nil && adm != nil {
			s.auth.UnlockAdmin(adm.ID)
			if s.stepUpLimiter != nil {
				s.stepUpLimiter.Reset("admin:" + strconv.FormatInt(adm.ID, 10))
			}
		}
	}
}

// requireStepUp enforces an active step-up verification grace window on ac.Session,
// failing closed with 403 step_up_required when re-authentication is needed.
func (s *Server) requireStepUp(w http.ResponseWriter, ac *auth.AuthContext) bool {
	if ac != nil && s.auth.HasActiveStepUp(ac.Session) {
		return true
	}
	writeError(w, http.StatusForbidden, "step_up_required", "step-up verification required for this operation")
	return false
}

// enforceRawConfigPolicy gates raw proxy core config mode behind the owner role,
// the explicit opt-in AllowUnsafeRawConfig setting, and (on mutations) an active step-up window.
func (s *Server) enforceRawConfigPolicy(w http.ResponseWriter, ac *auth.AuthContext, configMode string, requireStepUpOnWrite bool) bool {
	if strings.ToLower(strings.TrimSpace(configMode)) != core.ConfigModeRaw {
		return true
	}
	if !s.requireRole(w, ac, auth.RoleOwner) {
		return false
	}
	if !s.allowUnsafeRawConfig {
		writeError(w, http.StatusForbidden, "raw_config_disabled", "raw core config mode is disabled; enable allow_unsafe_raw_config or --allow-unsafe-raw-config")
		return false
	}
	if requireStepUpOnWrite {
		return s.requireStepUp(w, ac)
	}
	return true
}

func (s *Server) clientIP(r *http.Request) string {
	return auth.ClientIP(r, s.trustProxyClient, s.trustedProxies...)
}

func (s *Server) cookieOptions() auth.CookieOptions {
	return auth.CookieOptions{
		SecurePolicy:   s.secureCookies,
		TrustProxy:     s.trustProxyClient,
		TrustedProxies: s.trustedProxies,
	}
}

type providerContextCatalog interface {
	NewProviderContext(ctx context.Context, kind string, cfg map[string]string, opts ...ipmgmt.ProviderOption) (ipmgmt.Provider, error)
}

type defaultProviderResolver struct {
	cipher     auth.Cipher
	catalog    ProviderCatalog
	httpClient *http.Client
}

func (r defaultProviderResolver) ResolveProvider(ctx context.Context, p store.Provider) (ipmgmt.Provider, error) {
	cfgMap := map[string]string{}
	if p.ConfigEnc != "" {
		if r.cipher == nil {
			return nil, errors.New("server: encryption cipher is not configured")
		}
		plain, err := crypto.DecryptField(r.cipher, p.ConfigEnc, store.AADProviderConfig(p.ID))
		if err != nil {
			return nil, fmt.Errorf("server: decrypt provider %d config failed", p.ID)
		}
		rawBuf := []byte(plain)
		uErr := json.Unmarshal(rawBuf, &cfgMap)
		crypto.SecureZero(rawBuf)
		if uErr != nil {
			return nil, fmt.Errorf("server: parse provider %d config failed", p.ID)
		}
	}
	return r.ResolveProviderConfig(ctx, p.Kind, cfgMap)
}

func (r defaultProviderResolver) ResolveProviderConfig(ctx context.Context, kind string, cfgMap map[string]string) (ipmgmt.Provider, error) {
	if r.catalog == nil {
		return nil, errors.New("server: provider catalog is not configured")
	}
	var opts []ipmgmt.ProviderOption
	if r.httpClient != nil {
		opts = append(opts, ipmgmt.WithHTTPClient(r.httpClient))
	}
	if ctxCat, ok := r.catalog.(providerContextCatalog); ok {
		return ctxCat.NewProviderContext(ctx, kind, cfgMap, opts...)
	}
	return r.catalog.NewProvider(kind, cfgMap, opts...)
}
