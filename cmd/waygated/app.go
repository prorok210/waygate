package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/certs"
	clusterelect "github.com/prorok210/waygate/internal/cluster"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/tunnel"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/webhooks"
	"github.com/prorok210/waygate/web"
)

const (
	defaultSubReadHeaderTimeout      = 5 * time.Second
	defaultSubReadTimeout            = 15 * time.Second
	defaultSubWriteTimeout           = 30 * time.Second
	defaultSubIdleTimeout            = 60 * time.Second
	defaultSubMaxHeaderBytes         = 16 * 1024
	defaultSessionCleanupInterval    = 15 * time.Minute
	defaultMinDriftReconcileInterval = 60 * time.Second
	defaultDNSResolveTimeout         = 5 * time.Second
	defaultShutdownTimeout           = 10 * time.Second
	defaultInitialElectionWait       = 2 * time.Second
)

type appOptions struct {
	logger                   *slog.Logger
	clock                    func() time.Time
	adminLn                  net.Listener
	subLn                    net.Listener
	tunnelLn                 net.Listener
	agentClientFactory       clustersync.AgentClientFactory
	ipProber                 ipmgmt.Prober
	providerOpts             []ipmgmt.ProviderOption
	telegramBaseURL          string
	telegramPollTimeout      time.Duration
	sessionCleanupInterval   time.Duration
	driftReconcileInterval   time.Duration
	revocationSyncInterval   time.Duration
	resolveIPs               func(ctx context.Context, host string) ([]netip.Addr, error)
	webFS                    fs.FS
	webEmbedded              bool
	hasWebFS                 bool
	strictSingBoxTransport   bool
	allowPrivateMirrorHealth bool
	mirrorCheckInterval      time.Duration
	mirrorProbeDialFn        func(ctx context.Context, network, addr string) (net.Conn, error)
	acmeDirectoryURL         string
	acmeHTTPClient           *http.Client
	acmeDNSWait              time.Duration
	disableMetricsCollector  bool
}

func withDisableMetricsCollector() AppOption {
	return func(o *appOptions) {
		o.disableMetricsCollector = true
	}
}

func withRevocationSyncInterval(d time.Duration) AppOption {
	return func(o *appOptions) {
		o.revocationSyncInterval = d
	}
}

// AppOption customizes waygated App wiring (primarily for logging and tests).
type AppOption func(*appOptions)

// WithLogger attaches a structured logger to the control plane App.
func WithLogger(logger *slog.Logger) AppOption {
	return func(o *appOptions) {
		o.logger = logger
	}
}

// WithClock overrides the UTC clock across all App subsystems.
func WithClock(fn func() time.Time) AppOption {
	return func(o *appOptions) {
		o.clock = fn
	}
}

// WithListeners supplies pre-bound Admin and Subscription TCP listeners (e.g. 127.0.0.1:0 in tests).
func WithListeners(adminLn, subLn net.Listener) AppOption {
	return func(o *appOptions) {
		o.adminLn = adminLn
		o.subLn = subLn
	}
}

// WithTunnelListener supplies a pre-bound TCP listener for the reverse-tunnel server in tests.
func WithTunnelListener(tunnelLn net.Listener) AppOption {
	return func(o *appOptions) {
		o.tunnelLn = tunnelLn
	}
}

// WithAgentClientFactory overrides the mTLS agent client factory.
func WithAgentClientFactory(f clustersync.AgentClientFactory) AppOption {
	return func(o *appOptions) {
		o.agentClientFactory = f
	}
}

// WithIPProber overrides the TCP/TLS IP health prober (defaults to ipmgmt.NewNetProber).
func WithIPProber(p ipmgmt.Prober) AppOption {
	return func(o *appOptions) {
		o.ipProber = p
	}
}

// WithProviderOptions passes extra ipmgmt.ProviderOption values when instantiating providers.
func WithProviderOptions(opts ...ipmgmt.ProviderOption) AppOption {
	return func(o *appOptions) {
		o.providerOpts = append(o.providerOpts, opts...)
	}
}

// WithTelegramBaseURL overrides the Telegram Bot API endpoint (loopback http:// allowed in tests).
func WithTelegramBaseURL(baseURL string) AppOption {
	return func(o *appOptions) {
		o.telegramBaseURL = strings.TrimSpace(baseURL)
	}
}

// WithTelegramPollTimeout overrides the Telegram long-polling wait timeout.
func WithTelegramPollTimeout(d time.Duration) AppOption {
	return func(o *appOptions) {
		o.telegramPollTimeout = d
	}
}

// WithSessionCleanupInterval overrides the background expired-session and retention cleanup cadence.
func WithSessionCleanupInterval(d time.Duration) AppOption {
	return func(o *appOptions) {
		o.sessionCleanupInterval = d
	}
}

// WithDriftReconcileInterval overrides the periodic config/live-user drift reconciliation cadence.
func WithDriftReconcileInterval(d time.Duration) AppOption {
	return func(o *appOptions) {
		o.driftReconcileInterval = d
	}
}

// WithResolveIPs overrides the DNS resolver hook used for fail-closed SSRF/loop
// validation of upstream hostnames and external REALITY destinations.
// Defaults to clustersync.NewBoundedDNSResolver(5 * time.Second) in production.
func WithResolveIPs(fn func(ctx context.Context, host string) ([]netip.Addr, error)) AppOption {
	return func(o *appOptions) {
		o.resolveIPs = fn
	}
}

// WithWebFS overrides the embedded SPA filesystem.
func WithWebFS(fsys fs.FS, embedded bool) AppOption {
	return func(o *appOptions) {
		o.webFS = fsys
		o.webEmbedded = embedded
		o.hasWebFS = true
	}
}

// WithStrictSingBoxTransport configures strict sing-box transport enforcement on the
// isolated subscription listener (rejecting XHTTP endpoints with 422 while serving
// native Vision endpoints with 200 and no compatibility warning).
func WithStrictSingBoxTransport(strict bool) AppOption {
	return func(o *appOptions) {
		o.strictSingBoxTransport = strict
	}
}

// App encapsulates the complete waygated control plane: storage, crypto, auth,
// mTLS cluster sync, upstreams, metrics/alerts, Telegram bot, IP management,
// and the two physically isolated Admin/UI and Subscription HTTP servers.
type App struct {
	cfg    config.Config
	logger *slog.Logger
	clock  func() time.Time

	store              *store.Store
	box                *crypto.Box
	authMgr            *auth.Manager
	coreRegistry       *core.Registry
	pkiFactory         *cluster.ReloadableAgentClientFactory
	hybridFactory      *clustersync.HybridClientFactory
	agentClientFactory clustersync.AgentClientFactory
	tunnelRegistry     *tunnel.Registry
	tunnelServer       *tunnel.Server
	syncer             *clustersync.ClusterSyncer
	acmeMgr            *certs.Manager
	acmeHTTPClient     *http.Client
	mirrorMgr          *clustersync.MirrorManager
	tlsCertMgr         *clustersync.NodeTLSCertManager
	settingsMgr        *server.RuntimeSettingsManager
	telegramMgr        *reloadableTelegramManager
	alertEngine        *metrics.AlertEngine
	collector          *metrics.Collector
	ipMonitor          *ipmgmt.Monitor
	leaderElector      *clusterelect.LeaderElector
	providerRegistry   *ipmgmt.Registry
	providerResolver   *ipProviderResolverAdapter
	providerHTTPClient *http.Client
	sseHub             *server.SSEHub
	webhookDisp        *webhooks.Dispatcher
	connectedIPs       *server.ConnectedIPTracker
	ipHistory          *ipHistoryRecorder
	adminSrv           *server.Server
	subProvidersMu     sync.Mutex
	subProviders       []*clustersync.SubProvider

	adminServer *http.Server
	subServer   *http.Server
	preAdminLn  net.Listener
	preSubLn    net.Listener
	preTunnelLn net.Listener

	sessionCleanupInterval  time.Duration
	driftReconcileInterval  time.Duration
	revocationSyncInterval  time.Duration
	disableMetricsCollector bool

	revocationWatcher   *pki.RevocationWatcher
	certRenewLimiter    *ratelimit.Limiter
	observedCertMu      sync.Mutex
	observedCertSerials map[int64]string

	mu              sync.Mutex
	reconcileMu     *sync.Mutex
	nodeStatusMu    sync.Mutex
	nodeStatusState map[int64]trackedNodeStatus
	started         bool
	closed          bool
	adminAddr       string
	subAddr         string
	tunnelAddr      string
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	errCh           chan error
}

type appDefaults struct {
	logger                 *slog.Logger
	clock                  func() time.Time
	sessionCleanupInterval time.Duration
	driftReconcileInterval time.Duration
	revocationSyncInterval time.Duration
	resolveIPs             func(ctx context.Context, host string) ([]netip.Addr, error)
}

// NewApp validates cfg fail-closed and initializes all control plane dependencies
// without yet opening listening sockets or spawning background goroutines.
func NewApp(cfg *config.Config, opts ...AppOption) (*App, error) {
	o := collectAppOptions(opts)
	cfgCopy, err := normalizeAppConfig(cfg, &o)
	if err != nil {
		return nil, err
	}
	defaults := resolveAppDefaults(cfgCopy, &o)
	a := newBaseApp(cfgCopy, &o, defaults)

	var cleanups []func()
	ok := false
	defer func() {
		if ok {
			return
		}
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}()

	if err := a.initCoreStorage(); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { _ = a.store.Close() })
	if err := a.initEventWebhooks(); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { _ = a.webhookDisp.Stop(context.Background()) })
	if err := a.initLeaderElector(); err != nil {
		return nil, err
	}
	a.initPKIRevocationWatcher()

	if err := a.initSettingsAndTelegram(&o); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { a.telegramMgr.Stop() })

	if err := a.initReverseTunnel(&o); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { a.tunnelRegistry.CloseAll() })

	if err := a.initSyncAndUpstreams(&o, defaults.resolveIPs); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { a.syncer.Close() })

	if err := a.initMetricsAndAlerts(a.telegramMgr); err != nil {
		return nil, err
	}

	if err := a.initIPSubsystems(&o); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { a.providerHTTPClient.CloseIdleConnections() })

	if err := a.initMirrors(context.Background(), &o, defaults.resolveIPs); err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() {
		a.mirrorMgr.Close()
		if a.acmeHTTPClient != nil {
			a.acmeHTTPClient.CloseIdleConnections()
		}
	})

	if err := a.initHTTPServers(&o, defaults.resolveIPs); err != nil {
		return nil, err
	}
	a.wireTelegramAlertMuter()

	ok = true
	return a, nil
}

func newBaseApp(cfgCopy config.Config, o *appOptions, defaults appDefaults) *App {
	return &App{
		cfg:                     cfgCopy,
		logger:                  defaults.logger,
		clock:                   defaults.clock,
		coreRegistry:            driver.DefaultRegistry(),
		sseHub:                  server.NewSSEHub(server.SSEHubConfig{Now: defaults.clock}),
		connectedIPs:            server.NewConnectedIPTracker(),
		ipHistory:               newIPHistoryRecorder(defaultIPHistoryFlushInterval),
		reconcileMu:             &sync.Mutex{},
		nodeStatusState:         make(map[int64]trackedNodeStatus),
		preAdminLn:              o.adminLn,
		preSubLn:                o.subLn,
		sessionCleanupInterval:  defaults.sessionCleanupInterval,
		driftReconcileInterval:  defaults.driftReconcileInterval,
		revocationSyncInterval:  defaults.revocationSyncInterval,
		disableMetricsCollector: o.disableMetricsCollector,
		certRenewLimiter:        ratelimit.New(ratelimit.Config{Limit: 3, Window: time.Hour, Now: defaults.clock}),
		observedCertSerials:     make(map[int64]string),
		errCh:                   make(chan error, 3),
	}
}

func collectAppOptions(opts []AppOption) appOptions {
	var o appOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

func normalizeAppConfig(cfg *config.Config, o *appOptions) (config.Config, error) {
	if cfg == nil {
		return config.Config{}, errors.New("waygated: config is required")
	}
	if (o.adminLn != nil) != (o.subLn != nil) {
		return config.Config{}, errors.New("waygated: both admin and subscription listeners must be provided together")
	}

	cfgCopy := *cfg
	if cfg.TrustedProxies != nil {
		cfgCopy.TrustedProxies = append([]string{}, cfg.TrustedProxies...)
	}
	if cfg.AllowedCustomAPIOrigins != nil {
		cfgCopy.AllowedCustomAPIOrigins = append([]string{}, cfg.AllowedCustomAPIOrigins...)
	}
	if cfg.Telegram.AllowedChatIDs != nil {
		cfgCopy.Telegram.AllowedChatIDs = append([]int64(nil), cfg.Telegram.AllowedChatIDs...)
	}
	if cfg.Telegram.AllowedUserIDs != nil {
		cfgCopy.Telegram.AllowedUserIDs = append([]int64(nil), cfg.Telegram.AllowedUserIDs...)
	}
	if o.adminLn != nil && o.subLn != nil {
		aAddr := o.adminLn.Addr().String()
		sAddr := o.subLn.Addr().String()
		if err := validatePreboundListeners(aAddr, sAddr); err != nil {
			return config.Config{}, err
		}
		cfgCopy.AdminListen = aAddr
		cfgCopy.SubListen = sAddr
	}
	if err := cfgCopy.Validate(); err != nil {
		return config.Config{}, err
	}
	return cfgCopy, nil
}

func validatePreboundListeners(adminAddr, subAddr string) error {
	if err := config.ValidateListenAddr(adminAddr); err != nil {
		return fmt.Errorf("waygated: admin listener address: %w", err)
	}
	if err := server.ValidateAdminListenAddr(adminAddr); err != nil {
		return fmt.Errorf("waygated: admin listener address: %w", err)
	}
	if err := config.ValidateListenAddr(subAddr); err != nil {
		return fmt.Errorf("waygated: subscription listener address: %w", err)
	}
	if adminAddr == subAddr {
		return errors.New("waygated: admin and subscription listeners must be distinct")
	}
	return nil
}

func resolveAppDefaults(cfgCopy config.Config, o *appOptions) appDefaults {
	logger := o.logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	clock := o.clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	sessionCleanupInterval := o.sessionCleanupInterval
	if sessionCleanupInterval <= 0 {
		sessionCleanupInterval = defaultSessionCleanupInterval
	}
	driftReconcileInterval := o.driftReconcileInterval
	if driftReconcileInterval <= 0 {
		driftReconcileInterval = max(cfgCopy.MetricsInterval()*4, defaultMinDriftReconcileInterval)
	}
	revocationSyncInterval := o.revocationSyncInterval
	if revocationSyncInterval <= 0 {
		revocationSyncInterval = pki.DefaultRevocationSyncInterval
	}
	resolveIPs := o.resolveIPs
	if resolveIPs == nil {
		resolveIPs = clustersync.NewBoundedDNSResolver(defaultDNSResolveTimeout)
	}
	return appDefaults{
		logger:                 logger,
		clock:                  clock,
		sessionCleanupInterval: sessionCleanupInterval,
		driftReconcileInterval: driftReconcileInterval,
		revocationSyncInterval: revocationSyncInterval,
		resolveIPs:             resolveIPs,
	}
}

func openStoreFromConfig(ctx context.Context, cfg *config.Config, autoMigrate bool) (*store.Store, error) {
	return openStoreFromConfigWithLogger(ctx, cfg, autoMigrate, nil)
}

func openStoreFromConfigWithLogger(ctx context.Context, cfg *config.Config, autoMigrate bool, logger *slog.Logger) (*store.Store, error) {
	dsn := cfg.Database.URL()
	if dsn == "" && strings.TrimSpace(cfg.Database.URLFile) != "" {
		var err error
		dsn, err = cfg.Database.LoadURL()
		if err != nil {
			return nil, err
		}
	}
	warnInsecureRemotePostgresDSN(logger, dsn)
	return store.Open(ctx, store.OpenOptions{
		DSN:             dsn,
		MaxConns:        int32(cfg.Database.MaxConns), //nolint:gosec // G115: validated within [1..500]
		MinConns:        int32(cfg.Database.MinConns), //nolint:gosec // G115: validated within [0..MaxConns]
		MaxConnLifetime: cfg.Database.MaxConnLifetime(),
		MaxConnIdleTime: cfg.Database.MaxConnIdleTime(),
		ConnectTimeout:  cfg.Database.ConnectTimeout(),
		AutoMigrate:     autoMigrate,
	})
}

func warnInsecureRemotePostgresDSN(logger *slog.Logger, dsn string) {
	if logger == nil {
		return
	}
	u, err := url.Parse(strings.TrimSpace(dsn))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return
	}
	sslMode := strings.ToLower(strings.TrimSpace(u.Query().Get("sslmode")))
	if sslMode != "disable" {
		return
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasPrefix(host, "/") {
		return
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsLoopback() {
		return
	}
	logger.Warn(
		"PostgreSQL connection to non-loopback host uses sslmode=disable; use sslmode=require or sslmode=verify-full over untrusted networks",
		"host", host,
	)
}

func (a *App) initCoreStorage() error {
	box, err := loadAppCryptoBox(a.cfg.MasterKeyPath, a.cfg.Crypto.StrictV2, os.LookupEnv)
	if err != nil {
		return err
	}

	st, err := openStoreFromConfigWithLogger(context.Background(), &a.cfg, a.cfg.Database.AutoMigrate, a.logger)
	if err != nil {
		return fmt.Errorf("waygated: open store: %w", err)
	}

	if shouldAutoEnforceStrictV2(a.cfg.Crypto, os.LookupEnv) {
		migCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		autoMigrateLegacyV1AndEnforceStrictV2(migCtx, st, box, a.logger)
		cancel()
	}

	authMgr, err := auth.NewManager(auth.ManagerConfig{
		Store:             st,
		Cipher:            box,
		SessionTTL:        a.cfg.SessionTTL(),
		SessionMaxTTL:     a.cfg.SessionMaxTTL(),
		WebAuthnRPID:      a.cfg.WebAuthnRPID,
		WebAuthnRPOrigins: a.cfg.WebAuthnRPOrigins,
		WebAuthnRPName:    a.cfg.WebAuthnRPName,
		Now:               a.clock,
	})
	if err != nil {
		_ = st.Close()
		return fmt.Errorf("waygated: init auth manager: %w", err)
	}

	a.box = box
	a.store = st
	a.authMgr = authMgr
	return nil
}

func (a *App) initEventWebhooks() error {
	disp, err := webhooks.NewDispatcher(webhooks.Config{
		Store:  a.store,
		Cipher: a.box,
		Logger: a.logger,
		Now:    a.clock,
	})
	if err != nil {
		return fmt.Errorf("waygated: init event webhooks: %w", err)
	}
	a.webhookDisp = disp
	return nil
}

func (a *App) initSyncAndUpstreams(o *appOptions, resolveIPs func(context.Context, string) ([]netip.Addr, error)) error {
	clientFactory := o.agentClientFactory
	if clientFactory == nil {
		f, err := loadAgentClientFactory(a.cfg.PKIDir, a.cfg.AgentTimeout(), a.logger)
		if err != nil {
			return err
		}
		if a.store != nil {
			f.SetRevocationChecker(a.store.IsCertSerialRevoked)
			f.SetOnPeerCertObserved(a.handleDirectPeerCertObserved)
		}
		a.pkiFactory = f
		if a.tunnelRegistry != nil {
			a.hybridFactory = clustersync.NewHybridClientFactory(f, a.tunnelRegistry, a.cfg.AgentTimeout())
			clientFactory = a.hybridFactory
		} else {
			clientFactory = f
		}
	}
	a.agentClientFactory = clientFactory

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:                       a.store,
		Box:                         a.box,
		ClientFactory:               clientFactory,
		Registry:                    a.coreRegistry,
		DefaultProbeURL:             a.cfg.ProbeURL,
		TransitPayloadProbeInterval: a.cfg.TransitPayloadProbeInterval(),
		TransitPayloadProbeBytes:    a.cfg.TransitPayloadProbeBytes,
		TransitPayloadProbeURL:      a.cfg.TransitPayloadProbeURL,
		AgentTimeout:                a.cfg.AgentTimeout(),
		Clock:                       a.clock,
		CoreDefaultsFunc: func() clustersync.CoreDefaults {
			if a.settingsMgr == nil {
				return clustersync.CoreDefaults{}
			}
			return a.settingsMgr.CurrentCoreDefaults()
		},
		ResolveIPs:        resolveIPs,
		TunnelPeerIP:      a.tunnelPeerIPForNode,
		OnNodeStatus:      a.handleSyncerNodeStatus,
		OnTopologyChanged: a.invalidateSubTopologyCache,
		OnPendingChanged:  a.publishClusterPending,
		Logger:            a.logger,
	})
	if err != nil {
		return fmt.Errorf("waygated: init cluster syncer: %w", err)
	}
	a.syncer = syncer
	return nil
}

func shouldAutoEnforceStrictV2(c config.CryptoConfig, lookupEnv func(string) (string, bool)) bool {
	if c.StrictV2 || c.StrictV2Explicit {
		return false
	}
	return !strictV2ExplicitlyDisabled(lookupEnv)
}

func strictV2ExplicitlyDisabled(lookupEnv func(string) (string, bool)) bool {
	if lookupEnv == nil {
		return false
	}
	raw, ok := lookupEnv("WAYGATE_CRYPTO_STRICT_V2")
	if !ok || strings.TrimSpace(raw) == "" {
		return false
	}
	val, err := strconv.ParseBool(strings.TrimSpace(raw))
	return err == nil && !val
}

func autoMigrateLegacyV1AndEnforceStrictV2(ctx context.Context, st *store.Store, box *crypto.Box, logger *slog.Logger) {
	if st == nil || box == nil || box.StrictV2() {
		return
	}
	dryReport, err := st.RotateEncryptionKey(ctx, box, box, store.RotateKeyOptions{DryRun: true})
	if err != nil {
		if logger != nil {
			logger.Warn("legacy v1 encryption scan failed; strict_v2 remains disabled",
				"error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes),
			)
		}
		return
	}
	if dryReport.LegacyV1Remaining > 0 {
		rotReport, rotErr := st.RotateEncryptionKey(ctx, box, box, store.RotateKeyOptions{DryRun: false})
		if rotErr != nil {
			if logger != nil {
				logger.Warn("legacy v1 to v2 auto-migration failed; strict_v2 remains disabled",
					"error", redact.MaskDiagnostic(rotErr.Error(), redact.DefaultMaxRunes),
				)
			}
			return
		}
		verifyReport, verifyErr := st.RotateEncryptionKey(ctx, box, box, store.RotateKeyOptions{DryRun: true})
		if verifyErr != nil || verifyReport.LegacyV1Remaining > 0 {
			remaining := -1
			if verifyReport != nil {
				remaining = verifyReport.LegacyV1Remaining
			}
			if logger != nil {
				logger.Warn("legacy v1 rows remain after auto-migration; strict_v2 remains disabled", "remaining", remaining)
			}
			return
		}
		if logger != nil {
			logger.Info("auto-migrated legacy encrypted rows to v2", "rotated", rotReport.TotalRotated)
		}
	}
	box.SetStrictV2(true)
	if logger != nil {
		logger.Info("crypto strict_v2 enforced automatically (0 legacy v1 rows remain)")
	}
}

func (a *App) initSettingsAndTelegram(o *appOptions) error {
	subPrefix := strings.TrimSpace(a.cfg.SubPrefix)
	if subPrefix == "" {
		subPrefix = "sub"
	}
	redact.SetSubPrefix(subPrefix)
	templateHTML, err := a.cfg.LoadSubPageTemplate()
	if err != nil {
		return fmt.Errorf("waygated: load sub_page_template_file: %w", err)
	}

	token := a.cfg.Telegram.BotToken()
	if a.cfg.Telegram.Enabled && token == "" {
		token, err = a.cfg.Telegram.LoadBotToken()
		if err != nil {
			return fmt.Errorf("waygated: load telegram bot token: %w", err)
		}
	}
	tgBaseURL := a.cfg.Telegram.APIBaseURL
	if o.telegramBaseURL != "" {
		tgBaseURL = o.telegramBaseURL
	}

	tgMgr := newReloadableTelegramManager(&telegramStatusProvider{
		store:          a.store,
		latestSnapshot: a.latestNodeSnapshot,
		now:            a.clock,
	}, o.telegramPollTimeout, func(bgErr error) {
		a.logger.Warn("telegram bot error", "error", bgErr.Error())
	})
	settingsMgr, err := server.NewRuntimeSettingsManager(server.RuntimeSettingsConfig{
		Store:  a.store,
		Cipher: a.box,
		General: clustersync.GeneralSettings{
			SubBaseURL:         a.cfg.SubBaseURL,
			SubMirrorURLs:      append([]string(nil), a.cfg.SubMirrorURLs...),
			SubPrefix:          subPrefix,
			ProfileTitle:       a.cfg.ProfileTitle,
			ProfileUpdateHours: a.cfg.ProfileUpdateHours,
		},
		Telegram: server.TelegramRuntimeConfig{
			Enabled:           a.cfg.Telegram.Enabled,
			BotToken:          token,
			AllowedChatIDs:    a.cfg.Telegram.AllowedChatIDs,
			AllowedUserIDs:    a.cfg.Telegram.AllowedUserIDs,
			APIBaseURL:        tgBaseURL,
			AllowLoopbackHTTP: o.telegramBaseURL != "",
		},
		SubPageTemplateHTML:       templateHTML,
		AllowLoopbackTelegramHTTP: o.telegramBaseURL != "",
		AllowedCustomAPIOrigins:   append([]string(nil), a.cfg.AllowedCustomAPIOrigins...),
		ValidateTelegram:          tgMgr.ValidateConfig,
		OnTelegramReload:          tgMgr.Reload,
	})
	if err != nil {
		return fmt.Errorf("waygated: init runtime settings manager: %w", err)
	}
	if err := tgMgr.Reload(context.Background(), settingsMgr.CurrentTelegramConfig()); err != nil {
		return err
	}

	a.telegramMgr = tgMgr
	a.settingsMgr = settingsMgr
	return nil
}

func (a *App) initMetricsAndAlerts(notifier metrics.Notifier) error {
	metricsAdapter := cluster.NewMetricsStore(a.store)
	alertEngine, err := metrics.NewAlertEngine(
		metricsAdapter,
		notifier,
		metrics.WithClock(a.clock),
		metrics.WithOnNotifyError(func(notifyErr error) {
			a.logger.Warn("alert notification error", "error", notifyErr.Error())
		}),
	)
	if err != nil {
		return fmt.Errorf("waygated: init alert engine: %w", err)
	}

	pollInterval := clampDuration(a.cfg.MetricsInterval(), metrics.MinPollInterval, metrics.MaxPollInterval)
	nodeTimeout := min(a.cfg.AgentTimeout(), pollInterval)
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{
			PollInterval: pollInterval,
			NodeTimeout:  nodeTimeout,
			Retention:    a.cfg.MetricsRetention(),
			Clock:        a.clock,
			OnError: func(bgErr error) {
				a.logger.Warn("metrics collection error", "error", bgErr.Error())
			},
			OnCycleComplete: a.handleCollectorCycle,
			SnapshotEnricher: func(enrichCtx context.Context, snap *metrics.NodeSnapshot) {
				clustersync.PopulateMirrorSnapshotMetrics(enrichCtx, a.store, a.clock().UTC(), snap)
			},
		},
		a.syncer,
		metricsAdapter,
		a.syncer,
		alertEngine,
	)
	if err != nil {
		return fmt.Errorf("waygated: init metrics collector: %w", err)
	}

	a.alertEngine = alertEngine
	a.collector = collector
	return nil
}

func (a *App) initIPSubsystems(o *appOptions) error {
	ipProber := o.ipProber
	if ipProber == nil {
		p, err := ipmgmt.NewNetProber(ipmgmt.NetProberConfig{
			Timeout: ipmgmt.DefaultProbeTimeout,
			Now:     a.clock,
		})
		if err != nil {
			return fmt.Errorf("waygated: init ip prober: %w", err)
		}
		ipProber = p
	}
	ipMonitor, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{
		Prober:   ipProber,
		Store:    &ipCheckStoreAdapter{store: a.store},
		Interval: a.cfg.IPCheckInterval(),
		OnDegradation: func(_ context.Context, ev ipmgmt.DegradationEvent) {
			if ev.Degraded {
				a.logger.Warn("node IP degraded", "node_id", ev.NodeID, "node", ev.NodeName, "ip", ev.IP, "port", ev.Port, "failures", ev.ConsecutiveFailures)
			} else {
				a.logger.Info("node IP recovered", "node_id", ev.NodeID, "node", ev.NodeName, "ip", ev.IP, "port", ev.Port)
			}
		},
	})
	if err != nil {
		return fmt.Errorf("waygated: init ip monitor: %w", err)
	}

	providerRegistry := ipmgmt.NewRegistry()
	providerHTTPClient := ipmgmt.NewHTTPClient(ipmgmt.DefaultHTTPTimeout)
	providerResolver := &ipProviderResolverAdapter{
		store:      a.store,
		box:        a.box,
		registry:   providerRegistry,
		httpClient: providerHTTPClient,
		opts:       append([]ipmgmt.ProviderOption(nil), o.providerOpts...),
	}

	a.ipMonitor = ipMonitor
	a.providerRegistry = providerRegistry
	a.providerResolver = providerResolver
	a.providerHTTPClient = providerHTTPClient
	return nil
}

func resolveWebAssets(o *appOptions) (fs.FS, bool, error) {
	if o.hasWebFS {
		return o.webFS, o.webEmbedded, nil
	}
	if web.Embedded() {
		d, err := web.DistFS()
		if err != nil {
			return nil, false, fmt.Errorf("waygated: load embedded web assets: %w", err)
		}
		return d, true, nil
	}
	if d, err := web.DistFS(); err == nil {
		return d, true, nil
	}
	return nil, false, nil
}

func (a *App) initHTTPServers(o *appOptions, resolveIPs func(context.Context, string) ([]netip.Addr, error)) error {
	subPrefix := strings.TrimSpace(a.cfg.SubPrefix)
	if subPrefix == "" {
		subPrefix = "sub"
	}
	trustedProxies, err := a.cfg.ParsedTrustedProxies()
	if err != nil {
		return fmt.Errorf("waygated: parse trusted_proxies: %w", err)
	}

	adminHTTPServer, err := a.initAdminHTTPServer(o, subPrefix, trustedProxies, resolveIPs)
	if err != nil {
		return err
	}
	subHTTPServer, err := a.initSubHTTPServer(o, subPrefix, trustedProxies)
	if err != nil {
		return err
	}
	a.adminServer = adminHTTPServer
	a.subServer = subHTTPServer
	return nil
}

func (a *App) sharedReconcileMu() *sync.Mutex {
	if a.reconcileMu == nil {
		a.reconcileMu = &sync.Mutex{}
	}
	return a.reconcileMu
}

func (a *App) initAdminHTTPServer(o *appOptions, subPrefix string, trustedProxies []netip.Prefix, resolveIPs func(context.Context, string) ([]netip.Addr, error)) (*http.Server, error) {
	webFS, webEmbedded, err := resolveWebAssets(o)
	if err != nil {
		return nil, err
	}

	adminSrv, err := server.New(a.buildAdminServerConfig(subPrefix, trustedProxies, webFS, webEmbedded, resolveIPs))
	if err != nil {
		return nil, fmt.Errorf("waygated: init admin server: %w", err)
	}
	a.adminSrv = adminSrv

	adminListen := a.cfg.AdminListen
	if o.adminLn != nil {
		adminListen = o.adminLn.Addr().String()
	}
	adminHTTPServer, err := server.NewHTTPServer(adminListen, adminSrv)
	if err != nil {
		return nil, fmt.Errorf("waygated: configure admin HTTP server: %w", err)
	}
	adminHTTPServer.ErrorLog = slogErrorLogger(a.logger, "admin_http")
	adminHTTPServer.RegisterOnShutdown(adminSrv.Close)
	return adminHTTPServer, nil
}

func (a *App) buildAdminServerConfig(subPrefix string, trustedProxies []netip.Prefix, webFS fs.FS, webEmbedded bool, resolveIPs func(context.Context, string) ([]netip.Addr, error)) server.Config {
	if a.settingsMgr != nil && a.providerRegistry != nil {
		a.settingsMgr.SetProviderCatalog(a.providerRegistry)
	}
	reconcileMu := a.sharedReconcileMu()
	var isLeaderFn func() bool
	if a.leaderElector != nil {
		isLeaderFn = a.leaderElector.IsLeader
	}
	return server.Config{
		Store:                   a.store,
		Auth:                    a.authMgr,
		Cipher:                  a.box,
		IsLeader:                isLeaderFn,
		TrustProxyClient:        a.cfg.TrustProxyClient,
		TrustedProxies:          trustedProxies,
		SecureCookies:           a.cfg.SecureCookies,
		AllowUnsafeRawConfig:    a.cfg.AllowUnsafeRawConfig,
		AllowedCustomAPIOrigins: append([]string(nil), a.cfg.AllowedCustomAPIOrigins...),
		ReconcileMu:             reconcileMu,
		Nodes:                   cluster.NewNodeController(a.syncer, reconcileMu),
		Gateways: &chains.GatewayService{
			Store:             a.store,
			Cipher:            a.box,
			Syncer:            a.syncer,
			Audit:             a.authMgr.Audit(),
			ResolveIPs:        resolveIPs,
			DefaultProbeURL:   a.cfg.ProbeURL,
			ProbeTimeout:      upstream.DefaultProbeTimeout,
			Now:               a.clock,
			ReconcileMu:       reconcileMu,
			OnPendingChanged:  a.publishClusterPending,
			OnTopologyChanged: a.invalidateSubTopologyCache,
		},
		Chains:   a.newChainServiceAdapter(reconcileMu, resolveIPs),
		Mirrors:  a.mirrorMgr,
		TLSCerts: a.tlsCertMgr,
		IP: &cluster.IPService{
			Store:     a.store,
			Box:       a.box,
			Monitor:   a.ipMonitor,
			Providers: a.providerResolver,
			Audit:     a.authMgr.Audit(),
			Registry:  a.coreRegistry,
		},
		Notify:               a.telegramMgr,
		AlertNotifier:        a.telegramMgr,
		EventEmitter:         a.webhookDisp,
		WebhookTester:        a.webhookDisp,
		SecurityWebhook:      a.cfg.SecurityWebhook,
		SubPreviewer:         a.settingsMgr,
		Settings:             a.settingsMgr,
		ProviderCatalog:      a.providerRegistry,
		ProviderResolver:     a.providerResolver,
		CoreRegistry:         a.coreRegistry,
		PKIDir:               a.cfg.PKIDir,
		TunnelStatus:         tunnelStatusAdapter{reg: a.tunnelRegistry},
		EvictNodeMTLSClient:  a.evictNodeMTLSClient,
		AgentTunnelEnabled:   a.tunnelServer != nil,
		AgentTunnelListen:    a.effectiveTunnelListenAddr(),
		AgentTunnelPublicURL: a.cfg.AgentTunnelPublicURL,
		SubBaseURL:           a.cfg.SubBaseURL,
		SubMirrorURLs:        append([]string(nil), a.cfg.SubMirrorURLs...),
		SubPrefix:            subPrefix,
		ProfileTitle:         a.cfg.ProfileTitle,
		ProfileUpdateHours:   a.cfg.ProfileUpdateHours,
		WebFS:                webFS,
		WebEmbedded:          &webEmbedded,
		ResolveIPs:           resolveIPs,
		ResetMonitorTarget:   a.ipMonitor.ResetTarget,
		Logger:               a.logger,
		SSEHub:               a.sseHub,
		ConnectedIPs:         a.connectedIPs,
		LatestNodeSnapshot:   a.latestNodeSnapshot,
		OnTopologyChanged:    a.invalidateSubTopologyCache,
		Now:                  a.clock,
	}
}

func (a *App) latestNodeSnapshot(nodeID int64) (metrics.NodeSnapshot, bool) {
	if a == nil || a.collector == nil {
		return metrics.NodeSnapshot{}, false
	}
	return a.collector.LatestSnapshot(nodeID)
}

func (a *App) registerSubProvider(sp *clustersync.SubProvider) {
	if a == nil || sp == nil {
		return
	}
	a.subProvidersMu.Lock()
	a.subProviders = append(a.subProviders, sp)
	a.subProvidersMu.Unlock()
}

func (a *App) invalidateSubTopologyCache() {
	if a == nil {
		return
	}
	if a.syncer != nil {
		a.syncer.InvalidatePendingCache()
	}
	a.subProvidersMu.Lock()
	providers := append([]*clustersync.SubProvider(nil), a.subProviders...)
	a.subProvidersMu.Unlock()
	for _, sp := range providers {
		sp.Invalidate()
	}
}

func (a *App) publishClusterPending() {
	a.invalidateSubTopologyCache()
	if a == nil || a.sseHub == nil {
		return
	}
	ts := time.Now().UTC().Unix()
	if a.clock != nil {
		ts = a.clock().UTC().Unix()
	}
	a.sseHub.PublishClusterPending(ts)
}

func (a *App) newChainServiceAdapter(reconcileMu *sync.Mutex, resolveIPs func(context.Context, string) ([]netip.Addr, error)) *chains.Service {
	return &chains.Service{
		Store:                      a.store,
		Cipher:                     a.box,
		Syncer:                     a.syncer,
		Registry:                   a.coreRegistry,
		Audit:                      a.authMgr.Audit(),
		ResolveIPs:                 resolveIPs,
		DefaultProbeURL:            a.cfg.ProbeURL,
		DefaultTransitPayloadURL:   a.cfg.TransitPayloadProbeURL,
		DefaultTransitPayloadBytes: a.cfg.TransitPayloadProbeBytes,
		ProbeTimeout:               upstream.DefaultProbeTimeout,
		RevertTimeout:              upstream.DefaultRevertTimeout,
		Now:                        a.clock,
		ReconcileMu:                reconcileMu,
		OnChainsChanged:            a.reconcileIPMonitorTargets,
		OnPendingChanged:           a.publishClusterPending,
	}
}

func (a *App) initSubHTTPServer(o *appOptions, subPrefix string, trustedProxies []netip.Prefix) (*http.Server, error) {
	subHandler, err := a.buildSubHandler(o, subPrefix, trustedProxies, a.cfg.TrustProxyClient)
	if err != nil {
		return nil, err
	}

	subListen := a.cfg.SubListen
	if o.subLn != nil {
		subListen = o.subLn.Addr().String()
	}
	return &http.Server{
		Addr:              subListen,
		Handler:           subHandler,
		ReadHeaderTimeout: defaultSubReadHeaderTimeout,
		ReadTimeout:       defaultSubReadTimeout,
		WriteTimeout:      defaultSubWriteTimeout,
		IdleTimeout:       defaultSubIdleTimeout,
		MaxHeaderBytes:    defaultSubMaxHeaderBytes,
		ErrorLog:          slogErrorLogger(a.logger, "sub_http"),
	}, nil
}

// Start binds the Admin/UI and Subscription listeners, starts both isolated HTTP servers,
// and launches all background loops (metrics + retention, IP health monitor, expired-session
// and IP-check retention cleanup, periodic drift reconciliation, and Telegram long-polling).
func (a *App) Start(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.closed {
		return errors.New("waygated: app is already closed")
	}
	if a.started {
		return errors.New("waygated: app is already started")
	}

	adminLn, subLn, err := a.bindListeners(ctx)
	if err != nil {
		return err
	}
	tunnelLn, err := a.bindTunnelListener(ctx, adminLn, subLn)
	if err != nil {
		_ = adminLn.Close()
		_ = subLn.Close()
		return err
	}

	a.adminAddr = adminLn.Addr().String()
	a.subAddr = subLn.Addr().String()
	if tunnelLn != nil {
		a.tunnelAddr = tunnelLn.Addr().String()
	}

	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	a.started = true
	if a.revocationWatcher != nil {
		a.revocationWatcher.Seed(runCtx)
	}
	if a.shouldRunLeaderGatedLoops() {
		a.spawnLoop(func() { a.runLeaderGatedLoops(runCtx) })
		if a.leaderElector != nil {
			waitCtx, waitCancel := context.WithTimeout(ctx, defaultInitialElectionWait)
			_ = a.leaderElector.WaitInitialElection(waitCtx)
			waitCancel()
		}
	}
	a.launchBackgroundLoops(runCtx, adminLn, subLn, tunnelLn)

	a.logger.Info("waygated started",
		"admin_addr", a.adminAddr,
		"sub_addr", a.subAddr,
		"agent_tunnel_addr", a.tunnelAddr,
		"telegram_enabled", a.TelegramBot() != nil,
	)
	return nil
}

func (a *App) bindTunnelListener(ctx context.Context, adminLn, subLn net.Listener) (net.Listener, error) {
	if a.tunnelServer == nil {
		return nil, nil
	}
	if a.preTunnelLn != nil {
		ln := a.preTunnelLn
		a.preTunnelLn = nil
		return ln, nil
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", a.cfg.AgentTunnelListen)
	if err != nil {
		return nil, fmt.Errorf("waygated: listen agent_tunnel %s: %w", a.cfg.AgentTunnelListen, err)
	}
	addr := ln.Addr().String()
	if addr == adminLn.Addr().String() || addr == subLn.Addr().String() {
		_ = ln.Close()
		return nil, errors.New("waygated: agent_tunnel listener must be distinct from admin and subscription listeners")
	}
	return ln, nil
}

func (a *App) effectiveTunnelListenAddr() string {
	if a.preTunnelLn != nil {
		return a.preTunnelLn.Addr().String()
	}
	return strings.TrimSpace(a.cfg.AgentTunnelListen)
}

func (a *App) bindListeners(ctx context.Context) (net.Listener, net.Listener, error) {
	var (
		lc      net.ListenConfig
		adminLn net.Listener
		subLn   net.Listener
		err     error
	)
	if a.preAdminLn != nil {
		adminLn = a.preAdminLn
		a.preAdminLn = nil
	} else {
		adminLn, err = lc.Listen(ctx, "tcp", a.adminServer.Addr)
		if err != nil {
			return nil, nil, fmt.Errorf("waygated: listen admin %s: %w", a.adminServer.Addr, err)
		}
	}

	if a.preSubLn != nil {
		subLn = a.preSubLn
		a.preSubLn = nil
	} else {
		subLn, err = lc.Listen(ctx, "tcp", a.subServer.Addr)
		if err != nil {
			_ = adminLn.Close()
			return nil, nil, fmt.Errorf("waygated: listen sub %s: %w", a.subServer.Addr, err)
		}
	}

	if adminLn.Addr().String() == subLn.Addr().String() {
		_ = adminLn.Close()
		_ = subLn.Close()
		return nil, nil, errors.New("waygated: admin and subscription listeners bound to identical address")
	}
	return adminLn, subLn, nil
}

func (a *App) spawnLoop(fn func()) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		fn()
	}()
}

func (a *App) launchBackgroundLoops(runCtx context.Context, adminLn, subLn, tunnelLn net.Listener) {
	a.spawnLoop(func() {
		if sErr := a.adminServer.Serve(adminLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			a.reportFatal(fmt.Errorf("admin server: %w", sErr))
		}
	})
	a.spawnLoop(func() {
		if sErr := a.subServer.Serve(subLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			a.reportFatal(fmt.Errorf("subscription server: %w", sErr))
		}
	})
	if a.tunnelServer != nil && tunnelLn != nil {
		a.spawnLoop(func() {
			if tErr := a.tunnelServer.Serve(runCtx, tunnelLn); tErr != nil && runCtx.Err() == nil {
				a.reportFatal(fmt.Errorf("reverse tunnel server: %w", tErr))
			}
		})
	}
	if a.revocationWatcher != nil {
		a.spawnLoop(func() { a.revocationWatcher.Run(runCtx) })
	}
	if a.store != nil {
		a.spawnLoop(func() {
			_ = a.store.WatchAdminUnlocks(runCtx, func(username string) {
				if a.adminSrv != nil {
					a.adminSrv.UnlockAdminByUsername(runCtx, username)
				}
			})
		})
	}
	if a.webhookDisp != nil {
		a.webhookDisp.Start(runCtx)
	}
}

func (a *App) shouldRunLeaderGatedLoops() bool {
	return !a.disableMetricsCollector || a.ipMonitor != nil || a.mirrorMgr != nil || a.tlsCertMgr != nil || a.telegramMgr != nil || a.webhookDisp != nil || a.store != nil
}

func (a *App) initLeaderElector() error {
	if a.leaderElector != nil || a.store == nil || a.store.Pool() == nil {
		return nil
	}
	// Leader election holds a pinned session-level advisory lock on the shared pool;
	// requires session-mode PostgreSQL (not transaction pooling) and max_conns >= 2.
	elector, err := clusterelect.NewLeaderElector(clusterelect.LeaderConfig{
		Pool:   a.store.Pool(),
		Logger: a.logger,
	})
	if err != nil {
		return fmt.Errorf("waygated: init leader elector: %w", err)
	}
	a.leaderElector = elector
	return nil
}

func (a *App) runLeaderGatedLoops(runCtx context.Context) {
	runLoops := func(leaderCtx context.Context) {
		var wg sync.WaitGroup
		launch := func(fn func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				fn()
			}()
		}
		if !a.disableMetricsCollector {
			launch(func() { _ = a.collector.Run(leaderCtx) })
		}
		if a.ipMonitor != nil {
			launch(func() { _ = a.ipMonitor.Run(leaderCtx, a.listMonitoredNodes) })
		}
		launch(func() { a.runSessionCleanupLoop(leaderCtx) })
		launch(func() { a.runDriftReconcileLoop(leaderCtx) })
		if a.mirrorMgr != nil {
			launch(func() { a.mirrorMgr.RunHealthLoop(leaderCtx) })
			launch(func() { a.mirrorMgr.RunRenewalLoop(leaderCtx) })
		}
		if a.tlsCertMgr != nil {
			launch(func() { a.tlsCertMgr.RunRenewalLoop(leaderCtx) })
		}
		if a.telegramMgr != nil {
			launch(func() {
				a.telegramMgr.Start(leaderCtx)
				<-leaderCtx.Done()
				a.telegramMgr.Stop()
			})
		}
		if a.webhookDisp != nil {
			launch(func() { a.webhookDisp.RunDeliveryLoop(leaderCtx) })
		}
		wg.Wait()
	}

	if a.leaderElector == nil {
		runLoops(runCtx)
		return
	}
	_ = a.leaderElector.RunWhenLeader(runCtx, runLoops)
}

// Close gracefully stops background loops, shuts down both HTTP servers, waits for
// every goroutine to exit, and releases all database and network resources.
func (a *App) Close(ctx context.Context) error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	started := a.started
	cancel := a.cancel
	preAdminLn := a.preAdminLn
	preSubLn := a.preSubLn
	preTunnelLn := a.preTunnelLn
	a.preAdminLn = nil
	a.preSubLn = nil
	a.preTunnelLn = nil
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if a.sseHub != nil {
		a.sseHub.Close()
	}
	if a.tunnelRegistry != nil {
		a.tunnelRegistry.CloseAll()
	}
	closeIfNonNil(preAdminLn)
	closeIfNonNil(preSubLn)
	closeIfNonNil(preTunnelLn)

	var errs []error
	if started {
		errs = append(errs, a.shutdownHTTPServers(ctx)...)
		a.wg.Wait()
	}
	if err := a.closeResources(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func closeIfNonNil(c io.Closer) {
	if c != nil {
		_ = c.Close()
	}
}

func (a *App) shutdownHTTPServers(ctx context.Context) []error {
	shutCtx := ctx
	if shutCtx == nil || shutCtx.Err() != nil {
		var shutCancel context.CancelFunc
		shutCtx, shutCancel = context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer shutCancel()
	}

	var (
		adminErr error
		subErr   error
		wg       sync.WaitGroup
	)
	shutdownOne := func(name string, srv *http.Server, dst *error) {
		if srv == nil {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				*dst = fmt.Errorf("shutdown %s server: %w", name, err)
				_ = srv.Close()
			}
		}()
	}
	shutdownOne("admin", a.adminServer, &adminErr)
	shutdownOne("sub", a.subServer, &subErr)
	wg.Wait()

	var errs []error
	if adminErr != nil {
		errs = append(errs, adminErr)
	}
	if subErr != nil {
		errs = append(errs, subErr)
	}
	return errs
}

func (a *App) drainShutdownContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx != nil && ctx.Err() == nil {
		return ctx, func() {}
	}
	return context.WithTimeout(context.Background(), defaultShutdownTimeout)
}

func (a *App) drainBackgroundWorkers(ctx context.Context) {
	if a.alertEngine == nil && a.webhookDisp == nil {
		return
	}
	drainCtx, drainCancel := a.drainShutdownContext(ctx)
	defer drainCancel()
	if a.alertEngine != nil {
		if err := a.alertEngine.Close(drainCtx); err != nil && a.logger != nil {
			a.logger.Warn("alert engine notification drain interrupted", "error", err.Error())
		}
	}
	if a.webhookDisp != nil {
		if err := a.webhookDisp.Stop(drainCtx); err != nil && a.logger != nil {
			a.logger.Warn("webhook enqueue worker drain interrupted", "error", err.Error())
		}
	}
}

func (a *App) closeResources(ctx context.Context) error {
	a.drainBackgroundWorkers(ctx)
	if a.mirrorMgr != nil {
		a.mirrorMgr.Close()
	}
	if a.syncer != nil {
		a.syncer.Close()
	}
	if a.telegramMgr != nil {
		a.telegramMgr.Stop()
	}
	if a.providerHTTPClient != nil {
		a.providerHTTPClient.CloseIdleConnections()
	}
	if a.acmeHTTPClient != nil {
		a.acmeHTTPClient.CloseIdleConnections()
	}
	if a.store != nil {
		if err := a.store.Close(); err != nil {
			return fmt.Errorf("close store: %w", err)
		}
	}
	return nil
}

// AdminAddr returns the bound Admin/UI TCP listener address once started.
func (a *App) AdminAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.adminAddr
}

// SubAddr returns the bound isolated Subscription TCP listener address once started.
func (a *App) SubAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.subAddr
}

// TunnelAddr returns the bound isolated reverse-tunnel TCP listener address once started.
func (a *App) TunnelAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tunnelAddr
}

// TunnelRegistry returns the active reverse-tunnel session registry.
func (a *App) TunnelRegistry() *tunnel.Registry { return a.tunnelRegistry }

// Err returns a channel receiving fatal HTTP server errors while running.
func (a *App) Err() <-chan error {
	return a.errCh
}

// Store returns the underlying PostgreSQL store.
func (a *App) Store() *store.Store { return a.store }

// Syncer returns the mTLS cluster syncer.
func (a *App) Syncer() *clustersync.ClusterSyncer { return a.syncer }

// Collector returns the metrics collector.
func (a *App) Collector() *metrics.Collector { return a.collector }

// SSEHub returns the Server-Sent Events broadcaster.
func (a *App) SSEHub() *server.SSEHub { return a.sseHub }

// AlertEngine returns the threshold alert engine.
func (a *App) AlertEngine() *metrics.AlertEngine { return a.alertEngine }

// TelegramBot returns the configured Telegram bot (or nil when disabled).
func (a *App) TelegramBot() *notify.TelegramBot { return a.telegramMgr.Bot() }

// IPMonitor returns the IPv4/IPv6 health monitor.
func (a *App) IPMonitor() *ipmgmt.Monitor { return a.ipMonitor }

// ReconcileDriftOnce executes a single cluster config and live-user drift
// reconciliation pass across all enabled nodes (in reverse topological order).
func (a *App) ReconcileDriftOnce(ctx context.Context) error {
	if a == nil || a.syncer == nil {
		return errors.New("waygated: cluster syncer is not initialized")
	}
	return a.syncer.ReconcileDrift(ctx)
}

// ReloadPKI hot-reloads mTLS CA and client credentials from pki_dir without
// interrupting active listeners. On reload failure, previously valid credentials
// remain active and the error is returned to the caller.
func (a *App) ReloadPKI() error {
	if a == nil {
		return errors.New("waygated: app is not initialized")
	}
	a.mu.Lock()
	closed := a.closed
	a.mu.Unlock()
	if closed {
		return errors.New("waygated: app is closed")
	}
	if a.pkiFactory != nil {
		if err := a.pkiFactory.Reload(); err != nil {
			return err
		}
		if a.tunnelServer != nil {
			caPath := filepath.Join(a.cfg.PKIDir, "ca.crt")
			certPath := filepath.Join(a.cfg.PKIDir, "tunnel.crt")
			keyPath := filepath.Join(a.cfg.PKIDir, "tunnel.key")
			if err := a.tunnelServer.ReloadCredentialsFromFiles(caPath, certPath, keyPath); err != nil {
				return err
			}
		}
		return nil
	}
	if reloader, ok := a.agentClientFactory.(interface{ ReloadReloader() error }); ok {
		return reloader.ReloadReloader()
	}
	return errors.New("waygated: mTLS PKI reload is unavailable for custom agent client factory")
}

func (a *App) reportFatal(err error) {
	select {
	case a.errCh <- err:
	default:
	}
}

func (a *App) listMonitoredNodes(ctx context.Context) ([]ipmgmt.MonitoredNode, error) {
	nodes, err := a.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	chains, err := a.store.ListChains(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ipmgmt.MonitoredNode, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, toMonitoredNodeWithCluster(n, chains, nodes, false))
	}
	return out, nil
}

func (a *App) reconcileIPMonitorTargets(ctx context.Context) {
	a.invalidateSubTopologyCache()
	if a == nil || a.ipMonitor == nil {
		return
	}
	nodes, err := a.listMonitoredNodes(ctx)
	if err != nil {
		if a.logger != nil && ctx.Err() == nil {
			a.logger.Warn("reconcile ip monitor targets failed", "error", err.Error())
		}
		return
	}
	a.ipMonitor.ReconcileTargets(nodes)
}

const (
	defaultAuditLogRetention            = 90 * 24 * time.Hour
	defaultResolvedAlertEventsRetention = 30 * 24 * time.Hour
)

func (a *App) runSessionCleanupLoop(ctx context.Context) {
	a.runPeriodicRetentionCleanup(ctx)

	ticker := time.NewTicker(a.sessionCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.runPeriodicRetentionCleanup(ctx)
		}
	}
}

func (a *App) runPeriodicRetentionCleanup(ctx context.Context) {
	now := a.clock().UTC()
	if _, err := a.authMgr.CleanupExpiredSessions(ctx); err != nil && ctx.Err() == nil {
		a.logger.Warn("expired session cleanup failed", "error", err.Error())
	}
	retention := a.cfg.MetricsRetention()
	if retention <= 0 {
		retention = time.Duration(config.DefaultMetricsRetentionDays) * 24 * time.Hour
	}
	cutoff := now.Add(-retention)
	if _, err := a.store.PruneIPChecks(ctx, cutoff); err != nil && ctx.Err() == nil {
		a.logger.Warn("ip checks retention cleanup failed", "error", err.Error())
	}
	tokenCutoff := now.Add(-24 * time.Hour)
	if _, err := a.store.PruneExpiredNodeJoinTokens(ctx, tokenCutoff); err != nil && ctx.Err() == nil {
		a.logger.Warn("expired join tokens cleanup failed", "error", err.Error())
	}
	if _, err := a.store.PruneAuditLog(ctx, now.Add(-defaultAuditLogRetention)); err != nil && ctx.Err() == nil {
		a.logger.Warn("audit log retention cleanup failed", "error", err.Error())
	}
	if _, err := a.store.PruneResolvedAlertEvents(ctx, now.Add(-defaultResolvedAlertEventsRetention)); err != nil && ctx.Err() == nil {
		a.logger.Warn("resolved alert events retention cleanup failed", "error", err.Error())
	}
	if _, err := a.store.PruneSubscriptionIPHistory(ctx, now.Add(-defaultSubscriptionIPHistoryRetention)); err != nil && ctx.Err() == nil {
		a.logger.Warn("subscription ip history retention cleanup failed", "error", err.Error())
	}
}

func (a *App) runDriftReconcileLoop(ctx context.Context) {
	ticker := time.NewTicker(a.driftReconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.ReconcileDriftOnce(ctx); err != nil && ctx.Err() == nil {
				a.logger.Warn("periodic drift reconciliation failed", "error", err.Error())
			}
		}
	}
}

func loadAgentClientFactory(pkiDir string, timeout time.Duration, logger *slog.Logger) (*cluster.ReloadableAgentClientFactory, error) {
	if err := checkNoSymlinkComponents(filepath.Clean(pkiDir), true); err != nil {
		return nil, fmt.Errorf("waygated: pki_dir: %w", err)
	}
	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "waygated.crt")
	keyPath := filepath.Join(pkiDir, "waygated.key")

	missingCount := 0
	for _, p := range []string{caPath, certPath, keyPath} {
		_, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			missingCount++
		}
	}
	if missingCount == 3 {
		logger.Warn("mTLS PKI not initialized; agent operations will fail closed until 'waygated pki init' is run", "pki_dir", pkiDir)
		return cluster.NewReloadableAgentClientFactory(pkiDir, timeout, nil, func(dir string) error { return checkNoSymlinkComponents(dir, false) }), nil
	}

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("waygated: load mTLS PKI from %s: %w", pkiDir, err)
	}
	factory, err := clustersync.NewMTLSClientFactoryFromReloader(reloader, timeout)
	if err != nil {
		return nil, fmt.Errorf("waygated: init mTLS client factory from %s: %w", pkiDir, err)
	}
	return cluster.NewReloadableAgentClientFactory(pkiDir, timeout, factory, func(dir string) error { return checkNoSymlinkComponents(dir, false) }), nil
}

func clampDuration(d, minVal, maxVal time.Duration) time.Duration {
	if d < minVal {
		return minVal
	}
	if d > maxVal {
		return maxVal
	}
	return d
}

func slogErrorLogger(logger *slog.Logger, component string) *log.Logger {
	return log.New(&slogWriter{logger: logger, component: component}, "", 0)
}

type slogWriter struct {
	logger    *slog.Logger
	component string
}

func (w *slogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	if msg != "" && w.logger != nil {
		w.logger.Warn("http server error", "component", w.component, "detail", msg)
	}
	return len(p), nil
}
