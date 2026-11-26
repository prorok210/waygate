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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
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
)

type appOptions struct {
	logger                 *slog.Logger
	clock                  func() time.Time
	adminLn                net.Listener
	subLn                  net.Listener
	agentClientFactory     clustersync.AgentClientFactory
	ipProber               ipmgmt.Prober
	providerOpts           []ipmgmt.ProviderOption
	telegramBaseURL        string
	telegramPollTimeout    time.Duration
	sessionCleanupInterval time.Duration
	driftReconcileInterval time.Duration
	resolveIPs             func(ctx context.Context, host string) ([]netip.Addr, error)
	webFS                  fs.FS
	webEmbedded            bool
	hasWebFS               bool
	strictSingBoxTransport bool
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
	pkiFactory         *reloadableAgentClientFactory
	agentClientFactory clustersync.AgentClientFactory
	syncer             *clustersync.ClusterSyncer
	upstreamMgr        *upstream.Manager
	alertEngine        *metrics.AlertEngine
	collector          *metrics.Collector
	telegramBot        *notify.TelegramBot
	ipMonitor          *ipmgmt.Monitor
	rotationMgr        *ipmgmt.RotationManager
	providerHTTPClient *http.Client

	adminServer *http.Server
	subServer   *http.Server
	preAdminLn  net.Listener
	preSubLn    net.Listener

	sessionCleanupInterval time.Duration
	driftReconcileInterval time.Duration

	mu        sync.Mutex
	started   bool
	closed    bool
	adminAddr string
	subAddr   string
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	errCh     chan error
}

// NewApp validates cfg fail-closed and initializes all control plane dependencies
// without yet opening listening sockets or spawning background goroutines.
func NewApp(cfg *config.Config, opts ...AppOption) (*App, error) {
	if cfg == nil {
		return nil, errors.New("waygated: config is required")
	}

	var o appOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	if (o.adminLn != nil) != (o.subLn != nil) {
		return nil, errors.New("waygated: both admin and subscription listeners must be provided together")
	}

	cfgCopy := *cfg
	if cfg.Telegram.AllowedChatIDs != nil {
		cfgCopy.Telegram.AllowedChatIDs = append([]int64(nil), cfg.Telegram.AllowedChatIDs...)
	}
	if o.adminLn != nil && o.subLn != nil {
		aAddr := o.adminLn.Addr().String()
		sAddr := o.subLn.Addr().String()
		if err := config.ValidateListenAddr(aAddr); err != nil {
			return nil, fmt.Errorf("waygated: admin listener address: %w", err)
		}
		if err := server.ValidateAdminListenAddr(aAddr); err != nil {
			return nil, fmt.Errorf("waygated: admin listener address: %w", err)
		}
		if err := config.ValidateListenAddr(sAddr); err != nil {
			return nil, fmt.Errorf("waygated: subscription listener address: %w", err)
		}
		if aAddr == sAddr {
			return nil, errors.New("waygated: admin and subscription listeners must be distinct")
		}
		cfgCopy.AdminListen = aAddr
		cfgCopy.SubListen = sAddr
	}
	if err := cfgCopy.Validate(); err != nil {
		return nil, err
	}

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
		driftReconcileInterval = cfgCopy.MetricsInterval() * 4
		if driftReconcileInterval < defaultMinDriftReconcileInterval {
			driftReconcileInterval = defaultMinDriftReconcileInterval
		}
	}
	resolveIPs := o.resolveIPs
	if resolveIPs == nil {
		resolveIPs = clustersync.NewBoundedDNSResolver(defaultDNSResolveTimeout)
	}

	// Track resources to close on partial initialization failure.
	var cleanups []func()
	cleanupAll := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}
	ok := false
	defer func() {
		if !ok {
			cleanupAll()
		}
	}()

	// 1. Load or atomically create master.key (0600 in 0700 dir, symlink-safe).
	masterKey, err := crypto.LoadOrCreateKey(cfgCopy.MasterKeyPath)
	if err != nil {
		return nil, fmt.Errorf("waygated: load master key: %w", err)
	}
	box, err := crypto.NewBox(masterKey)
	crypto.SecureZero(masterKey)
	if err != nil {
		return nil, fmt.Errorf("waygated: initialize crypto box: %w", err)
	}

	// 2. Open SQLite WAL and run schema migrations + seed default egress slot 0.
	st, err := store.Open(cfgCopy.DBPath)
	if err != nil {
		return nil, fmt.Errorf("waygated: open store: %w", err)
	}
	cleanups = append(cleanups, func() { _ = st.Close() })

	if err := ensureDefaultEgressSlot(context.Background(), st, clock()); err != nil {
		return nil, err
	}

	// 3. Initialize authentication & session manager.
	authMgr, err := auth.NewManager(auth.ManagerConfig{
		Store:      st,
		Cipher:     box,
		SessionTTL: cfgCopy.SessionTTL(),
		Now:        clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init auth manager: %w", err)
	}

	// 4. Initialize mTLS agent client factory & ClusterSyncer.
	var (
		clientFactory = o.agentClientFactory
		pkiFactory    *reloadableAgentClientFactory
	)
	if clientFactory == nil {
		f, err := loadAgentClientFactory(cfgCopy.PKIDir, cfgCopy.AgentTimeout(), logger)
		if err != nil {
			return nil, err
		}
		pkiFactory = f
		clientFactory = f
	}

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:             st,
		Box:               box,
		ClientFactory:     clientFactory,
		DefaultProbeURL:   cfgCopy.ProbeURL,
		AgentTimeout:      cfgCopy.AgentTimeout(),
		Clock:             clock,
		DefaultRelayLabel: cfgCopy.DefaultRelayLabel,
		DefaultExitLabel:  cfgCopy.DefaultExitLabel,
		ResolveIPs:        resolveIPs,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init cluster syncer: %w", err)
	}
	cleanups = append(cleanups, func() { syncer.Close() })

	// 5. Initialize upstream lifecycle manager.
	upstreamRepo := &upstreamRepoAdapter{store: st}
	upstreamMgr, err := upstream.NewManager(upstream.ManagerConfig{
		Repo:       upstreamRepo,
		Cipher:     box,
		Prober:     syncer,
		Reconciler: syncer,
		Audit:      authMgr.Audit(),
		ClusterIPsFunc: func(ctx context.Context) ([]netip.Addr, error) {
			return collectClusterIPs(ctx, st)
		},
		ResolveIPs: func(host string) ([]netip.Addr, error) {
			rCtx, cancel := context.WithTimeout(context.Background(), defaultDNSResolveTimeout)
			defer cancel()
			return resolveIPs(rCtx, host)
		},
		DefaultProbeURL: cfgCopy.ProbeURL,
		Now:             clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init upstream manager: %w", err)
	}

	// 6. Initialize Telegram bot when enabled (token already loaded symlink-safely with mode <= 0600).
	var (
		telegramBot *notify.TelegramBot
		notifier    metrics.Notifier
	)
	if cfgCopy.Telegram.Enabled {
		token := cfgCopy.Telegram.BotToken()
		if token == "" {
			var tErr error
			token, tErr = cfgCopy.Telegram.LoadBotToken()
			if tErr != nil {
				return nil, fmt.Errorf("waygated: load telegram bot token: %w", tErr)
			}
		}
		tgBaseURL := cfgCopy.Telegram.APIBaseURL
		if o.telegramBaseURL != "" {
			tgBaseURL = o.telegramBaseURL
		}
		statusProvider := &telegramStatusProvider{store: st, now: clock}
		bot, err := notify.NewTelegramBot(notify.TelegramConfig{
			Token:             token,
			BaseURL:           tgBaseURL,
			AllowLoopbackHTTP: o.telegramBaseURL != "",
			AllowedChatIDs:    cfgCopy.Telegram.AllowedChatIDs,
			PollTimeout:       o.telegramPollTimeout,
			OnError: func(bgErr error) {
				logger.Warn("telegram bot error", "error", bgErr.Error())
			},
		}, statusProvider)
		if err != nil {
			return nil, fmt.Errorf("waygated: init telegram bot: %w", err)
		}
		telegramBot = bot
		notifier = bot
		cleanups = append(cleanups, func() { bot.CloseIdleConnections() })
	}

	// 7. Initialize AlertEngine & Metrics Collector.
	metricsAdapter := &metricsStoreAdapter{store: st}
	alertEngine, err := metrics.NewAlertEngine(metricsAdapter, notifier, metrics.WithClock(clock))
	if err != nil {
		return nil, fmt.Errorf("waygated: init alert engine: %w", err)
	}

	pollInterval := clampDuration(cfgCopy.MetricsInterval(), metrics.MinPollInterval, metrics.MaxPollInterval)
	nodeTimeout := cfgCopy.AgentTimeout()
	if nodeTimeout > pollInterval {
		nodeTimeout = pollInterval
	}
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{
			PollInterval: pollInterval,
			NodeTimeout:  nodeTimeout,
			Retention:    cfgCopy.MetricsRetention(),
			Clock:        clock,
			OnError: func(bgErr error) {
				logger.Warn("metrics collection error", "error", bgErr.Error())
			},
		},
		syncer,
		metricsAdapter,
		syncer,
		alertEngine,
	)
	if err != nil {
		return nil, fmt.Errorf("waygated: init metrics collector: %w", err)
	}

	// 8. Initialize IP Health Monitor & Rotation Manager.
	ipProber := o.ipProber
	if ipProber == nil {
		p, err := ipmgmt.NewNetProber(ipmgmt.NetProberConfig{
			Timeout: ipmgmt.DefaultProbeTimeout,
			Now:     clock,
		})
		if err != nil {
			return nil, fmt.Errorf("waygated: init ip prober: %w", err)
		}
		ipProber = p
	}
	ipMonitor, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{
		Prober:   ipProber,
		Store:    &ipCheckStoreAdapter{store: st},
		Interval: cfgCopy.IPCheckInterval(),
		OnDegradation: func(_ context.Context, ev ipmgmt.DegradationEvent) {
			if ev.Degraded {
				logger.Warn("node IP degraded", "node_id", ev.NodeID, "node", ev.NodeName, "ip", ev.IP, "failures", ev.ConsecutiveFailures)
			} else {
				logger.Info("node IP recovered", "node_id", ev.NodeID, "node", ev.NodeName, "ip", ev.IP)
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init ip monitor: %w", err)
	}

	providerHTTPClient := ipmgmt.NewHTTPClient(ipmgmt.DefaultHTTPTimeout)
	cleanups = append(cleanups, func() { providerHTTPClient.CloseIdleConnections() })

	rotationMgr, err := ipmgmt.NewRotationManager(ipmgmt.RotationManagerConfig{
		Store:      &ipRotationStoreAdapter{store: st},
		Nodes:      &ipNodeUpdaterAdapter{store: st, monitor: ipMonitor},
		Reconciler: syncer,
		Prober:     ipProber,
		Providers: &ipProviderResolverAdapter{
			store:      st,
			box:        box,
			httpClient: providerHTTPClient,
			opts:       append([]ipmgmt.ProviderOption(nil), o.providerOpts...),
		},
		Audit: authMgr.Audit(),
		Now:   clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init ip rotation manager: %w", err)
	}

	// 9. Resolve canonical subscription prefix and embedded Web UI FS.
	subPrefix := strings.TrimSpace(cfgCopy.SubPrefix)
	if subPrefix == "" {
		subPrefix = "sub"
	}

	var webFS fs.FS
	webEmbedded := web.Embedded()
	if o.hasWebFS {
		webFS = o.webFS
		webEmbedded = o.webEmbedded
	} else if webEmbedded {
		d, err := web.DistFS()
		if err != nil {
			return nil, fmt.Errorf("waygated: load embedded web assets: %w", err)
		}
		webFS = d
	} else if d, err := web.DistFS(); err == nil {
		webFS = d
		webEmbedded = true
	}

	// 10. Wire Admin/UI HTTP server (/api/v1/* + embedded SPA).
	subPreviewer := subPreviewerAdapter{
		baseURL: cfgCopy.SubBaseURL,
		prefix:  subPrefix,
	}
	var notifyTester server.NotifyTester
	if telegramBot != nil {
		notifyTester = telegramBot
	}
	adminSrv, err := server.New(server.Config{
		Store:            st,
		Auth:             authMgr,
		Cipher:           box,
		TrustProxyClient: cfgCopy.TrustProxyClient,
		SecureCookies:    cfgCopy.SecureCookies,
		Nodes:            &nodeControllerAdapter{syncer: syncer},
		Upstreams: &upstreamServiceAdapter{
			mgr:   upstreamMgr,
			store: st,
			audit: authMgr.Audit(),
		},
		IP: &ipServiceAdapter{
			store:    st,
			monitor:  ipMonitor,
			rotation: rotationMgr,
		},
		Notify:             notifyTester,
		BackupDir:          filepath.Join(cfgCopy.DataDir, "backups"),
		SubPreviewer:       subPreviewer,
		SubBaseURL:         cfgCopy.SubBaseURL,
		SubPrefix:          subPrefix,
		WebFS:              webFS,
		WebEmbedded:        &webEmbedded,
		ResolveIPs:         resolveIPs,
		ResetMonitorTarget: ipMonitor.ResetTarget,
		Now:                clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init admin server: %w", err)
	}

	adminListen := cfgCopy.AdminListen
	if o.adminLn != nil {
		adminListen = o.adminLn.Addr().String()
	}
	adminHTTPServer, err := server.NewHTTPServer(adminListen, adminSrv)
	if err != nil {
		return nil, fmt.Errorf("waygated: configure admin HTTP server: %w", err)
	}
	adminHTTPServer.ErrorLog = slogErrorLogger(logger, "admin_http")

	// 11. Wire physically isolated Subscription HTTP server (ONLY /<prefix>/<token> + /healthz).
	subProvider, err := clustersync.NewSubProvider(clustersync.SubProviderConfig{
		Store:              st,
		SubBaseURL:         cfgCopy.SubBaseURL,
		SubPrefix:          subPrefix,
		ProfileTitle:       cfgCopy.ProfileTitle,
		ProfileUpdateHours: cfgCopy.ProfileUpdateHours,
		DefaultRelayLabel:  cfgCopy.DefaultRelayLabel,
		DefaultExitLabel:   cfgCopy.DefaultExitLabel,
		Clock:              clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init subscription provider: %w", err)
	}

	subOpts := []sub.Option{
		sub.WithClock(clock),
		sub.WithLogger(logger),
		sub.WithTrustProxy(cfgCopy.TrustProxyClient),
	}
	if o.strictSingBoxTransport {
		subOpts = append(subOpts, sub.WithStrictSingBoxTransport(true))
	}
	if cfgCopy.SubBaseURL != "" {
		subOpts = append(subOpts, sub.WithBaseURL(cfgCopy.SubBaseURL))
	}
	subHandler, err := sub.NewHandler(subPrefix, subProvider, subOpts...)
	if err != nil {
		return nil, fmt.Errorf("waygated: init subscription handler: %w", err)
	}

	subListen := cfgCopy.SubListen
	if o.subLn != nil {
		subListen = o.subLn.Addr().String()
	}
	subHTTPServer := &http.Server{
		Addr:              subListen,
		Handler:           subHandler,
		ReadHeaderTimeout: defaultSubReadHeaderTimeout,
		ReadTimeout:       defaultSubReadTimeout,
		WriteTimeout:      defaultSubWriteTimeout,
		IdleTimeout:       defaultSubIdleTimeout,
		MaxHeaderBytes:    defaultSubMaxHeaderBytes,
		ErrorLog:          slogErrorLogger(logger, "sub_http"),
	}

	ok = true
	return &App{
		cfg:                    cfgCopy,
		logger:                 logger,
		clock:                  clock,
		store:                  st,
		box:                    box,
		authMgr:                authMgr,
		pkiFactory:             pkiFactory,
		agentClientFactory:     clientFactory,
		syncer:                 syncer,
		upstreamMgr:            upstreamMgr,
		alertEngine:            alertEngine,
		collector:              collector,
		telegramBot:            telegramBot,
		ipMonitor:              ipMonitor,
		rotationMgr:            rotationMgr,
		providerHTTPClient:     providerHTTPClient,
		adminServer:            adminHTTPServer,
		subServer:              subHTTPServer,
		preAdminLn:             o.adminLn,
		preSubLn:               o.subLn,
		sessionCleanupInterval: sessionCleanupInterval,
		driftReconcileInterval: driftReconcileInterval,
		errCh:                  make(chan error, 2),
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

	var (
		adminLn net.Listener
		subLn   net.Listener
		err     error
	)
	if a.preAdminLn != nil {
		adminLn = a.preAdminLn
		a.preAdminLn = nil
	} else {
		adminLn, err = net.Listen("tcp", a.adminServer.Addr)
		if err != nil {
			return fmt.Errorf("waygated: listen admin %s: %w", a.adminServer.Addr, err)
		}
	}

	if a.preSubLn != nil {
		subLn = a.preSubLn
		a.preSubLn = nil
	} else {
		subLn, err = net.Listen("tcp", a.subServer.Addr)
		if err != nil {
			_ = adminLn.Close()
			return fmt.Errorf("waygated: listen sub %s: %w", a.subServer.Addr, err)
		}
	}

	if adminLn.Addr().String() == subLn.Addr().String() {
		_ = adminLn.Close()
		_ = subLn.Close()
		return errors.New("waygated: admin and subscription listeners bound to identical address")
	}

	a.adminAddr = adminLn.Addr().String()
	a.subAddr = subLn.Addr().String()

	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	a.started = true

	// Serve Admin/UI HTTP.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		if sErr := a.adminServer.Serve(adminLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			a.reportFatal(fmt.Errorf("admin server: %w", sErr))
		}
	}()

	// Serve isolated Subscription HTTP.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		if sErr := a.subServer.Serve(subLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			a.reportFatal(fmt.Errorf("subscription server: %w", sErr))
		}
	}()

	// Background loop 1: Metrics collection + alert evaluation + retention cleanup.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		_ = a.collector.Run(runCtx)
	}()

	// Background loop 2: Periodic IPv4/IPv6 health monitoring.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		_ = a.ipMonitor.Run(runCtx, a.listMonitoredNodes)
	}()

	// Background loop 3: Periodic expired-session & IP-check retention cleanup.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.runSessionCleanupLoop(runCtx)
	}()

	// Background loop 4: Periodic config & live-user drift reconciliation.
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.runDriftReconcileLoop(runCtx)
	}()

	// Background loop 5: Telegram read-only command polling (when enabled).
	if a.telegramBot != nil {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			_ = a.telegramBot.Run(runCtx)
		}()
	}

	a.logger.Info("waygated started",
		"admin_addr", a.adminAddr,
		"sub_addr", a.subAddr,
		"telegram_enabled", a.telegramBot != nil,
	)
	return nil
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
	a.preAdminLn = nil
	a.preSubLn = nil
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	var errs []error
	if preAdminLn != nil {
		_ = preAdminLn.Close()
	}
	if preSubLn != nil {
		_ = preSubLn.Close()
	}

	if started {
		shutCtx := ctx
		var shutCancel context.CancelFunc
		if shutCtx == nil || shutCtx.Err() != nil {
			shutCtx, shutCancel = context.WithTimeout(context.Background(), defaultShutdownTimeout)
			defer shutCancel()
		}
		if err := a.adminServer.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs = append(errs, fmt.Errorf("shutdown admin server: %w", err))
			_ = a.adminServer.Close()
		}
		if err := a.subServer.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs = append(errs, fmt.Errorf("shutdown sub server: %w", err))
			_ = a.subServer.Close()
		}
		a.wg.Wait()
	}

	if a.syncer != nil {
		a.syncer.Close()
	}
	if a.telegramBot != nil {
		a.telegramBot.CloseIdleConnections()
	}
	if a.providerHTTPClient != nil {
		a.providerHTTPClient.CloseIdleConnections()
	}
	if a.store != nil {
		if err := a.store.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close store: %w", err))
		}
	}
	return errors.Join(errs...)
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

// Err returns a channel receiving fatal HTTP server errors while running.
func (a *App) Err() <-chan error {
	return a.errCh
}

// Store returns the underlying SQLite store.
func (a *App) Store() *store.Store { return a.store }

// Syncer returns the mTLS cluster syncer.
func (a *App) Syncer() *clustersync.ClusterSyncer { return a.syncer }

// Collector returns the metrics collector.
func (a *App) Collector() *metrics.Collector { return a.collector }

// AlertEngine returns the threshold alert engine.
func (a *App) AlertEngine() *metrics.AlertEngine { return a.alertEngine }

// TelegramBot returns the configured Telegram bot (or nil when disabled).
func (a *App) TelegramBot() *notify.TelegramBot { return a.telegramBot }

// IPMonitor returns the IPv4/IPv6 health monitor.
func (a *App) IPMonitor() *ipmgmt.Monitor { return a.ipMonitor }

// ReconcileDriftOnce executes a single cluster config and live-user drift
// reconciliation pass across all enabled nodes (exits strictly before relays).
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
		return a.pkiFactory.Reload()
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
	nodes, err := a.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return nil, err
	}
	out := make([]ipmgmt.MonitoredNode, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, toMonitoredNode(n, false))
	}
	return out, nil
}

func (a *App) runSessionCleanupLoop(ctx context.Context) {
	cleanup := func() {
		if _, err := a.authMgr.CleanupExpiredSessions(ctx); err != nil && ctx.Err() == nil {
			a.logger.Warn("expired session cleanup failed", "error", err.Error())
		}
		retention := a.cfg.MetricsRetention()
		if retention <= 0 {
			retention = time.Duration(config.DefaultMetricsRetentionDays) * 24 * time.Hour
		}
		cutoff := a.clock().UTC().Add(-retention)
		if _, err := a.store.PruneIPChecks(ctx, cutoff); err != nil && ctx.Err() == nil {
			a.logger.Warn("ip checks retention cleanup failed", "error", err.Error())
		}
	}
	cleanup()

	ticker := time.NewTicker(a.sessionCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup()
		}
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

func loadAgentClientFactory(pkiDir string, timeout time.Duration, logger *slog.Logger) (*reloadableAgentClientFactory, error) {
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
		return newReloadableAgentClientFactory(pkiDir, timeout, nil), nil
	}

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("waygated: load mTLS PKI from %s: %w", pkiDir, err)
	}
	factory, err := clustersync.NewMTLSClientFactoryFromReloader(reloader, timeout)
	if err != nil {
		return nil, fmt.Errorf("waygated: init mTLS client factory from %s: %w", pkiDir, err)
	}
	return newReloadableAgentClientFactory(pkiDir, timeout, factory), nil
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
