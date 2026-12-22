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
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	_ "github.com/prorok210/waygate/internal/driver" // register default core drivers
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/web"
)

// Server implements the Admin/UI HTTP API (/api/v1/*) and embedded SPA handler.
// It is strictly isolated from the public Subscription listener.
type Server struct {
	store                *store.Store
	auth                 *auth.Manager
	cipher               auth.Cipher
	rateLimiter          *auth.RateLimiter
	trustProxyClient     bool
	trustedProxies       []netip.Prefix
	secureCookies        string
	allowUnsafeRawConfig bool

	nodes                NodeController
	gateways             GatewayService
	chains               ChainService
	mirrors              MirrorService
	tlsCerts             NodeTLSCertService
	ip                   IPService
	notify               NotifyTester
	alertNotifier        AlertNotifier
	securityWebhook      config.SecurityWebhookConfig
	webhookLimiter       *auth.RateLimiter
	subPreviewer         SubPreviewer
	settings             SettingsService
	catalog              ProviderCatalog
	providerResolver     ProviderResolver
	coreRegistry         *core.Registry
	pkiDir               string
	tunnelStatus         TunnelStatusProvider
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
	latestMetricOverride any

	serverDiscoveryMu    sync.Mutex
	serverDiscoveryCache map[int64]providerServersCacheEntry

	apiMux *http.ServeMux
	spa    http.Handler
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

	nowFn := resolveServerNowFn(cfg.Now)
	authMgr, err := resolveAuthManager(cfg, nowFn)
	if err != nil {
		return nil, err
	}
	settingsSvc, subPrev, err := resolveServerSettingsAndPreviewer(cfg)
	if err != nil {
		return nil, err
	}

	fsys, embedded := resolveServerWebFS(cfg)
	catalog := resolveServerCatalog(cfg.ProviderCatalog)

	s := &Server{
		store:                cfg.Store,
		auth:                 authMgr,
		cipher:               cfg.Cipher,
		rateLimiter:          resolveServerRateLimiter(cfg.RateLimiter, nowFn),
		trustProxyClient:     cfg.TrustProxyClient,
		trustedProxies:       trustedProxies,
		secureCookies:        secureCookies,
		allowUnsafeRawConfig: cfg.AllowUnsafeRawConfig,
		nodes:                cfg.Nodes,
		gateways:             cfg.Gateways,
		chains:               cfg.Chains,
		mirrors:              cfg.Mirrors,
		tlsCerts:             cfg.TLSCerts,
		ip:                   cfg.IP,
		notify:               cfg.Notify,
		alertNotifier:        cfg.AlertNotifier,
		securityWebhook:      cfg.SecurityWebhook,
		webhookLimiter:       newSecurityWebhookLimiter(cfg.SecurityWebhook, nowFn),
		subPreviewer:         subPrev,
		settings:             settingsSvc,
		catalog:              catalog,
		providerResolver:     resolveServerProviderResolver(cfg, catalog),
		coreRegistry:         resolveCoreRegistry(cfg.CoreRegistry),
		pkiDir:               strings.TrimSpace(cfg.PKIDir),
		tunnelStatus:         cfg.TunnelStatus,
		agentTunnelEnabled:   cfg.AgentTunnelEnabled,
		agentTunnelListen:    strings.TrimSpace(cfg.AgentTunnelListen),
		agentTunnelPublicURL: strings.TrimSpace(cfg.AgentTunnelPublicURL),
		resolveIPs:           cfg.ResolveIPs,
		resetMonitorTarget:   cfg.ResetMonitorTarget,
		webEmbedded:          embedded,
		now:                  nowFn,
		logger:               cfg.Logger,
		reconcileMu:          cfg.ReconcileMu,
		sseHub:               resolveServerSSEHub(cfg.SSEHub, nowFn),
		connectedIPs:         cfg.ConnectedIPs,
		latestNodeSnapshot:   cfg.LatestNodeSnapshot,
		apiMux:               http.NewServeMux(),
		spa:                  newSPAHandler(fsys),
	}

	s.registerRoutes()
	return s, nil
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
	return auth.NewRateLimiter(auth.RateLimiterConfig{Now: nowFn})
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
	return core.DefaultRegistry()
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

func resolveServerSettingsAndPreviewer(cfg Config) (SettingsService, SubPreviewer, error) {
	settingsSvc := cfg.Settings
	var defaultMgr *RuntimeSettingsManager
	if settingsSvc == nil {
		var err error
		defaultMgr, err = NewRuntimeSettingsManager(RuntimeSettingsConfig{
			Store:           cfg.Store,
			Cipher:          cfg.Cipher,
			ProviderCatalog: resolveServerCatalog(cfg.ProviderCatalog),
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
	if r.URL.Path == "/api" {
		s.handleAPINotFound(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		setAPISecurityHeaders(w.Header())
		s.apiMux.ServeHTTP(w, r)
		return
	}
	s.spa.ServeHTTP(w, r)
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
	m.HandleFunc("/api/v1/events/stream", s.routeEventsStream)
}

func (s *Server) registerAuthRoutes(m *http.ServeMux) {
	m.HandleFunc("/api/v1/health", s.routeHealth)
	m.HandleFunc("/api/v1/ready", s.routeReady)
	m.HandleFunc("/api/v1/auth/login", s.routeLogin)
	m.HandleFunc("/api/v1/auth/totp", s.routeTOTPVerify)
	m.HandleFunc("/api/v1/auth/logout", s.routeLogout)
	m.HandleFunc("/api/v1/auth/me", s.routeMe)
	m.HandleFunc("/api/v1/auth/step-up", s.routeAuthStepUp)
	m.HandleFunc("/api/v1/auth/totp/setup", s.routeTOTPSetup)
	m.HandleFunc("/api/v1/auth/totp/enable", s.routeTOTPEnable)
	m.HandleFunc("/api/v1/auth/totp/disable", s.routeTOTPDisable)
	m.HandleFunc("/api/v1/auth/sessions", s.routeAuthSessions)
	m.HandleFunc("/api/v1/auth/sessions/revoke-others", s.routeAuthSessionsRevokeOthers)
	m.HandleFunc("/api/v1/auth/sessions/{id}", s.routeAuthSessionByID)
	m.HandleFunc("/api/v1/auth/change-password", s.routeAuthChangePassword)
}

func (s *Server) registerClusterRoutes(m *http.ServeMux) {
	m.HandleFunc("/api/v1/cluster/pending", s.routeClusterPending)
	m.HandleFunc("/api/v1/cluster/apply", s.routeClusterApply)
	m.HandleFunc("/api/v1/cores", s.routeCores)
	m.HandleFunc("/api/v1/nodes", s.routeNodes)
	m.HandleFunc("/api/v1/node-join-tokens", s.routeNodeJoinTokens)
	m.HandleFunc("/api/v1/node-join-tokens/{id}", s.routeNodeJoinTokenByID)
	m.HandleFunc("/api/v1/nodes/probe-agent", s.routeNodesProbeAgent)
	m.HandleFunc("/api/v1/nodes/reality-keygen", s.routeNodesRealityKeygen)
	m.HandleFunc("/api/v1/nodes/{id}", s.routeNodeByID)
	m.HandleFunc("/api/v1/nodes/{id}/core/switch", s.routeNodeCoreSwitch)
	m.HandleFunc("/api/v1/nodes/{id}/core/install", s.routeNodeCoreInstall)
	m.HandleFunc("/api/v1/nodes/{id}/core/install/status", s.routeNodeCoreInstallStatus)
	m.HandleFunc("/api/v1/nodes/{id}/core/releases", s.routeNodeCoreReleases)
	m.HandleFunc("/api/v1/nodes/{id}/hostinfo", s.routeNodeHostInfo)
	m.HandleFunc("/api/v1/nodes/{id}/detail", s.routeNodeDetail)
	m.HandleFunc("/api/v1/nodes/{id}/config", s.routeNodeConfig)
	m.HandleFunc("/api/v1/nodes/{id}/config/reveal-secrets", s.routeNodeConfigRevealSecrets)
	m.HandleFunc("/api/v1/nodes/{id}/config/preview", s.routeNodeConfigPreview)
	m.HandleFunc("/api/v1/nodes/{id}/config/validate", s.routeNodeConfigValidate)
	m.HandleFunc("/api/v1/nodes/{id}/config/reset", s.routeNodeConfigReset)
	m.HandleFunc("/api/v1/nodes/{id}/rotate-ip", s.routeNodeRotateIP)
	m.HandleFunc("/api/v1/nodes/{id}/reboot", s.routeNodeReboot)
	m.HandleFunc("/api/v1/nodes/{id}/dns/sync", s.routeNodeDNSSync)
	m.HandleFunc("/api/v1/nodes/{id}/provider-info", s.routeNodeProviderInfo)
	m.HandleFunc("/api/v1/nodes/{id}/sync", s.routeNodeSync)
	m.HandleFunc("/api/v1/nodes/{id}/restart", s.routeNodeRestart)
	m.HandleFunc("/api/v1/nodes/{id}/tls-certs", s.routeNodeTLSCerts)
	m.HandleFunc("/api/v1/nodes/{id}/tls-certs/{certId}/renew", s.routeNodeTLSCertRenew)

	m.HandleFunc("/api/v1/users", s.routeUsers)
	m.HandleFunc("/api/v1/users/{id}", s.routeUserByID)
	m.HandleFunc("/api/v1/subscriptions", s.routeSubscriptions)
	m.HandleFunc("/api/v1/subscriptions/{id}", s.routeSubscriptionByID)
	m.HandleFunc("/api/v1/subscriptions/{id}/rotate-token", s.routeSubscriptionRotateToken)
	m.HandleFunc("/api/v1/subscriptions/{id}/subscription", s.routeSubscriptionLinks)

	m.HandleFunc("/api/v1/metrics/summary", s.routeMetricsSummary)
	m.HandleFunc("/api/v1/metrics/timeseries", s.routeMetricsTimeseries)
	m.HandleFunc("/api/v1/alerts/rules", s.routeAlertRules)
	m.HandleFunc("/api/v1/alerts/rules/{id}", s.routeAlertRuleByID)
	m.HandleFunc("/api/v1/alerts/events", s.routeAlertEvents)
	m.HandleFunc("/api/v1/alerts/mutes", s.routeAlertMutes)
	m.HandleFunc("/api/v1/alerts/mutes/{id}", s.routeAlertMuteByID)
	m.HandleFunc("/api/v1/alerts/webhook/security", s.routeSecurityWebhook)
	m.HandleFunc("/api/v1/alerts/webhook/security/status", s.routeSecurityWebhookStatus)
}

func (s *Server) registerOpsAndSettingsRoutes(m *http.ServeMux) {
	m.HandleFunc("/api/v1/gateways", s.routeGateways)
	m.HandleFunc("/api/v1/gateways/probe", s.routeGatewayRawProbe)
	m.HandleFunc("/api/v1/gateways/{id}", s.routeGatewayByID)
	m.HandleFunc("/api/v1/gateways/{id}/probe", s.routeGatewayProbe)
	m.HandleFunc("/api/v1/chains", s.routeChains)
	m.HandleFunc("/api/v1/chains/{id}", s.routeChainByID)
	m.HandleFunc("/api/v1/chains/{id}/probe", s.routeChainProbe)

	m.HandleFunc("/api/v1/mirrors", s.routeMirrors)
	m.HandleFunc("/api/v1/mirrors/preflight", s.routeMirrorPreflight)
	m.HandleFunc("/api/v1/mirrors/{id}", s.routeMirrorByID)
	m.HandleFunc("/api/v1/mirrors/{id}/check", s.routeMirrorCheck)
	m.HandleFunc("/api/v1/mirrors/{id}/renew", s.routeMirrorRenew)

	m.HandleFunc("/api/v1/ip/checks", s.routeIPChecks)
	m.HandleFunc("/api/v1/ip/checks/run", s.routeIPChecksRun)
	m.HandleFunc("/api/v1/providers", s.routeProviders)
	m.HandleFunc("/api/v1/providers/catalog", s.routeProvidersCatalog)
	m.HandleFunc("/api/v1/providers/test", s.routeProvidersTest)
	m.HandleFunc("/api/v1/providers/zones", s.routeProvidersZones)
	m.HandleFunc("/api/v1/providers/{id}", s.routeProviderByID)
	m.HandleFunc("/api/v1/providers/{id}/servers", s.routeProviderServers)
	m.HandleFunc("/api/v1/providers/{id}/test", s.routeProviderTestByID)
	m.HandleFunc("/api/v1/ip/rotations", s.routeIPRotations)
	m.HandleFunc("/api/v1/ip/rotations/plan", s.routeIPRotationsPlan)
	m.HandleFunc("/api/v1/ip/rotations/{id}/gate", s.routeIPRotationAction("gate"))
	m.HandleFunc("/api/v1/ip/rotations/{id}/cutover", s.routeIPRotationAction("cutover"))
	m.HandleFunc("/api/v1/ip/rotations/{id}/verify", s.routeIPRotationAction("verify"))
	m.HandleFunc("/api/v1/ip/rotations/{id}/rollback", s.routeIPRotationAction("rollback"))

	m.HandleFunc("/api/v1/admins", s.routeAdmins)
	m.HandleFunc("/api/v1/admins/{id}", s.routeAdminByID)
	m.HandleFunc("/api/v1/admins/{id}/reset-password", s.routeAdminResetPassword)
	m.HandleFunc("/api/v1/settings", s.routeSettingsCore)
	m.HandleFunc("/api/v1/settings/general", s.routeSettingsGeneral)
	m.HandleFunc("/api/v1/settings/mirrors", s.routeSettingsMirrors)
	m.HandleFunc("/api/v1/settings/telegram", s.routeSettingsTelegram)
	m.HandleFunc("/api/v1/settings/subscription-page", s.routeSettingsSubscriptionPage)
	m.HandleFunc("/api/v1/settings/subscription-page/preview", s.routeSettingsSubscriptionPagePreview)
	m.HandleFunc("/api/v1/settings/subscription-page/reset", s.routeSettingsSubscriptionPageReset)

	m.HandleFunc("/api/v1/audit", s.routeAudit)
	m.HandleFunc("/api/v1/notify/test", s.routeNotifyTest)
	m.HandleFunc("/api/v1/system/database", s.routeSystemDatabase)
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
}

// requireAuth verifies the session cookie and, on unsafe HTTP methods, enforces
// both same-origin Origin/Sec-Fetch-Site validation and constant-time X-Waygate-CSRF matching.
func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (*auth.AuthContext, bool) {
	ac, err := s.auth.AuthenticateRequest(r.Context(), r)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		} else {
			writeError(w, http.StatusInternalServerError, "internal_error", "authentication check failed")
		}
		return nil, false
	}

	if auth.IsUnsafeMethod(r.Method) {
		if err := auth.ValidateCSRF(r, ac.Session.CSRFToken, s.trustProxyClient, s.trustedProxies...); err != nil {
			if errors.Is(err, auth.ErrCrossSiteRequest) {
				writeError(w, http.StatusForbidden, "csrf_failed", "cross-site request blocked")
			} else {
				writeError(w, http.StatusForbidden, "csrf_failed", "invalid or missing CSRF token")
			}
			return nil, false
		}
	}
	return ac, true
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

// enforceRawConfigPolicy gates raw proxy core config mode behind the explicit
// opt-in AllowUnsafeRawConfig setting and (on mutations) an active step-up window.
func (s *Server) enforceRawConfigPolicy(w http.ResponseWriter, ac *auth.AuthContext, configMode string, requireStepUpOnWrite bool) bool {
	if strings.ToLower(strings.TrimSpace(configMode)) != core.ConfigModeRaw {
		return true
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
		plain, err := r.cipher.DecryptString(p.ConfigEnc)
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
