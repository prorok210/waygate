package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultExecTimeout           = 15 * time.Second
	defaultHealthCheckAttempts   = 3
	defaultHealthCheckInterval   = 150 * time.Millisecond
	defaultReadinessTimeout      = 5 * time.Second
	defaultReadinessProbeTimeout = 1 * time.Second
	defaultRollbackTimeout       = 10 * time.Second
	maxExecOutputBytes           = 4096
)

var (
	// ErrInvalidXrayConfig indicates malformed config JSON, wrong top-level type, or SHA-256 hash mismatch.
	ErrInvalidXrayConfig = errors.New("agent: invalid xray config")

	// ErrInvalidRunnerConfig indicates invalid XrayRunner configuration.
	ErrInvalidRunnerConfig = errors.New("agent: invalid xray runner config")
)

// XrayRunner abstracts native xray binary validation and service lifecycle operations.
type XrayRunner interface {
	TestConfig(ctx context.Context, configPath string) error
	Restart(ctx context.Context) error
	IsRunning(ctx context.Context) (bool, error)
	Version(ctx context.Context) (string, error)
}

// XrayInstanceInspector aliases InstanceInspector for backward compatibility.
type XrayInstanceInspector = InstanceInspector

// ExecXrayRunnerConfig configures the embedded-supervisor XrayRunner implementation.
type ExecXrayRunnerConfig struct {
	XrayBin        string
	CoresDir       string
	ConfigPath     string
	WorkDir        string
	Supervisor     *ProcessSupervisor
	CommandTimeout time.Duration
}

// ExecXrayRunner executes native xray validation/version commands and delegates
// process lifecycle operations to the shared ProcessSupervisor.
type ExecXrayRunner struct {
	xrayBin        string
	coresDir       string
	configPath     string
	workDir        string
	supervisor     *ProcessSupervisor
	commandTimeout time.Duration
	versionCache   binaryVersionCache
}

// NewExecXrayRunner validates cfg and constructs an ExecXrayRunner.
func NewExecXrayRunner(cfg ExecXrayRunnerConfig) (*ExecXrayRunner, error) {
	if strings.TrimSpace(cfg.XrayBin) == "" {
		cfg.XrayBin = "xray"
	}
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = defaultExecTimeout
	}

	if err := validateExecutableToken(cfg.XrayBin); err != nil {
		return nil, fmt.Errorf("%w: xray binary: %w", ErrInvalidRunnerConfig, err)
	}
	var cleanCoresDir string
	if strings.TrimSpace(cfg.CoresDir) != "" {
		var err error
		cleanCoresDir, err = validateDirPath(cfg.CoresDir)
		if err != nil {
			return nil, fmt.Errorf("%w: cores_dir: %w", ErrInvalidRunnerConfig, err)
		}
	}
	var cleanCfg string
	if strings.TrimSpace(cfg.ConfigPath) != "" {
		var err error
		cleanCfg, err = validateFilePath(cfg.ConfigPath)
		if err != nil {
			return nil, fmt.Errorf("%w: config_path: %w", ErrInvalidRunnerConfig, err)
		}
	}
	var cleanWorkDir string
	if strings.TrimSpace(cfg.WorkDir) != "" {
		var err error
		cleanWorkDir, err = validateDirPath(cfg.WorkDir)
		if err != nil {
			return nil, fmt.Errorf("%w: work_dir: %w", ErrInvalidRunnerConfig, err)
		}
	}

	return &ExecXrayRunner{
		xrayBin:        cfg.XrayBin,
		coresDir:       cleanCoresDir,
		configPath:     cleanCfg,
		workDir:        cleanWorkDir,
		supervisor:     cfg.Supervisor,
		commandTimeout: cfg.CommandTimeout,
	}, nil
}

func (r *ExecXrayRunner) processSpec() (CoreProcessSpec, bool) {
	if strings.TrimSpace(r.configPath) == "" {
		return CoreProcessSpec{}, false
	}
	return CoreProcessSpec{
		CoreType:     CoreTypeXray,
		BinaryPath:   r.effectiveXrayBin(),
		Args:         []string{"run", "-c", r.configPath},
		ConfigPath:   r.configPath,
		WorkDir:      r.workDir,
		ReloadSignal: 0,
	}, true
}

func (r *ExecXrayRunner) effectiveXrayBin() string {
	if r.coresDir != "" {
		if managed, ok := ResolveManagedXrayBinary(r.coresDir); ok {
			return managed
		}
	}
	return r.xrayBin
}

// TestConfig validates an Xray config file using `xray run -test -c <configPath>`.
func (r *ExecXrayRunner) TestConfig(ctx context.Context, configPath string) error {
	clean, err := validateFilePath(configPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return err
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.effectiveXrayBin(), "run", "-test", "-c", clean)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("xray config test failed: %s", msg)
		}
		return fmt.Errorf("xray config test failed: %w", err)
	}
	return nil
}

// Restart restarts the supervised Xray process cleanly.
func (r *ExecXrayRunner) Restart(ctx context.Context) error {
	if r.supervisor == nil {
		return fmt.Errorf("%w: xray supervisor is not configured", ErrCoreUnavailable)
	}
	spec, ok := r.processSpec()
	if !ok {
		return fmt.Errorf("%w: xray config path is not configured", ErrInvalidRunnerConfig)
	}
	return r.supervisor.Restart(ctx, spec)
}

// Stop stops the supervised Xray process and cancels any pending crash backoff.
func (r *ExecXrayRunner) Stop(ctx context.Context) error {
	if r.supervisor == nil {
		return nil
	}
	return r.supervisor.StopCore(ctx, CoreTypeXray)
}

// BinaryPath returns the active managed xray binary path when present, or the configured fallback token.
func (r *ExecXrayRunner) BinaryPath() string {
	return r.effectiveXrayBin()
}

// IsRunning checks whether the supervised Xray process is alive.
func (r *ExecXrayRunner) IsRunning(_ context.Context) (bool, error) {
	if r.supervisor == nil {
		return false, nil
	}
	return r.supervisor.IsRunning(CoreTypeXray), nil
}

// Version parses the installed Xray version via `xray version`, caching the
// subprocess output by resolved binary (canonical path, mtime, size).
func (r *ExecXrayRunner) Version(ctx context.Context) (string, error) {
	bin := r.effectiveXrayBin()
	resolved, id, statOK := statBinaryIdentity(bin, nil)
	if statOK {
		if cached, ok := r.versionCache.Lookup(resolved, id); ok {
			return parseXrayVersionOutput(cached), nil
		}
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, bin, "version")
	if err != nil {
		return "", fmt.Errorf("xray version failed: %w", err)
	}
	if statOK {
		r.versionCache.Store(resolved, id, out)
	}
	return parseXrayVersionOutput(out), nil
}

// InstanceID returns the unique runtime instance identity for the running Xray process.
func (r *ExecXrayRunner) InstanceID(_ context.Context) (string, error) {
	if r.supervisor == nil {
		return "", nil
	}
	return r.supervisor.InstanceID(CoreTypeXray), nil
}

func parseXrayVersionOutput(out string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) >= 2 && strings.EqualFold(fields[0], "xray") {
		return SanitizeText(fields[1], 64)
	}
	return SanitizeText(firstLine, 64)
}

// XrayManagerConfig configures XrayManager.
type XrayManagerConfig struct {
	ConfigPath          string
	LastGoodPath        string
	TempBaseDir         string
	Runner              XrayRunner
	GRPCClient          GRPCClient
	UserSyncer          *UserSyncer
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	ReadinessCheck      func(ctx context.Context) error
	ReadinessTimeout    time.Duration
	RollbackTimeout     time.Duration
	OnConfigApplied     func(inbounds map[string][]proto.XrayUser)
}

// XrayManager handles fail-closed atomic Xray config application, validation,
// service restarts, automatic rollback to last-good.json, live user sync, and traffic collection.
type XrayManager struct {
	engine               *GenericCoreManager
	runner               XrayRunner
	onConfigApplied      func(inbounds map[string][]proto.XrayUser)
	extraOnConfigApplied []func(inbounds map[string][]proto.XrayUser)

	telemetryMu         sync.Mutex
	grpcClient          GRPCClient
	userSyncer          *UserSyncer
	trafficTracker      *TrafficDeltaTracker
	lastMetricsInstance string
}

var (
	_ CoreManager                = (*XrayManager)(nil)
	_ LiveUserSyncer             = (*XrayManager)(nil)
	_ TrafficCollector           = (*XrayManager)(nil)
	_ CumulativeTrafficCollector = (*XrayManager)(nil)
	_ CoreSwapHooks              = (*XrayManager)(nil)
)

// NewXrayManager validates cfg, ensures the config directory exists with mode 0700
// without following symlinks, and loads any pre-existing config metadata.
func NewXrayManager(cfg XrayManagerConfig) (*XrayManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	configPath := cfg.ConfigPath
	if strings.TrimSpace(configPath) == "" {
		configPath = "/var/lib/waygate-agent/runtime/xray/config.json"
	}
	cleanConfigPath, cleanLastGoodPath, err := resolveManagerPaths(configPath, cfg.LastGoodPath, "last-good.json")
	if err != nil {
		return nil, err
	}

	if err := ensureManagerDirs(cleanConfigPath, cleanLastGoodPath, dirMode); err != nil {
		return nil, err
	}

	m, err := newXrayManagerInstance(cfg, cleanConfigPath, cleanLastGoodPath, dirMode, fileMode)
	if err != nil {
		return nil, err
	}
	if err := m.ConfigureLiveTelemetry(cfg.GRPCClient, cfg.UserSyncer); err != nil {
		return nil, err
	}
	if err := m.loadPreexistingConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

func newXrayManagerInstance(
	cfg XrayManagerConfig,
	cleanConfigPath, cleanLastGoodPath string,
	maxDirPerm, maxFilePerm os.FileMode,
) (*XrayManager, error) {
	readinessTimeout := cfg.ReadinessTimeout
	if readinessTimeout <= 0 {
		readinessTimeout = defaultReadinessTimeout
	}
	tracker := NewTrafficDeltaTracker()
	m := &XrayManager{
		runner:          cfg.Runner,
		onConfigApplied: cfg.OnConfigApplied,
		trafficTracker:  tracker,
	}

	var readinessFn func(context.Context) error
	if cfg.ReadinessCheck != nil {
		readinessFn = func(verifyCtx context.Context) error {
			probeTimeout := defaultReadinessProbeTimeout
			if readinessTimeout < probeTimeout {
				probeTimeout = readinessTimeout
			}
			probeCtx, probeCancel := context.WithTimeout(verifyCtx, probeTimeout)
			rerr := cfg.ReadinessCheck(probeCtx)
			probeCancel()
			if rerr != nil {
				return fmt.Errorf("xray grpc api not ready: %w", rerr)
			}
			return nil
		}
	}

	engine, err := NewGenericCoreManager(GenericCoreConfig{
		ConfigPath:          cleanConfigPath,
		LastGoodPath:        cleanLastGoodPath,
		TempBaseDir:         cfg.TempBaseDir,
		DirPerm:             maxDirPerm,
		FilePerm:            maxFilePerm,
		LastGoodFilePerm:    maxFilePerm,
		Runner:              cfg.Runner,
		HealthCheckAttempts: cfg.HealthCheckAttempts,
		HealthCheckInterval: cfg.HealthCheckInterval,
		ReadinessTimeout:    readinessTimeout,
		RollbackTimeout:     cfg.RollbackTimeout,
		Hooks:               m.buildGenericHooks(readinessFn, cfg.ReadinessCheck != nil),
	})
	if err != nil {
		return nil, err
	}
	m.engine = engine
	m.AddOnConfigApplied(func(map[string][]proto.XrayUser) {
		tracker.Reset()
	})
	return m, nil
}

func (m *XrayManager) buildGenericHooks(readinessFn func(context.Context) error, hasReadiness bool) GenericCoreHooks {
	return GenericCoreHooks{
		CoreType:             CoreTypeXray,
		DisplayName:          CoreTypeXray,
		InvalidConfigErr:     ErrInvalidXrayConfig,
		ValidateTempPrefix:   "waygate-xray-validate-",
		ValidateTempFilename: "config.json",
		SwapInConfigDir:      true,
		SeedLastGoodOnly:     true,
		ReloadOnApply:        false,
		AllowGracefulReload:  false,
		ReloadUnsupportedMsg: "xray does not support graceful reload",
		PreTestValidate: func(raw []byte) error {
			_, _, perr := parseXrayConfigMetadata(raw)
			return perr
		},
		ValidateApply: func(raw []byte, expectedHash string) (string, error) {
			actualHash, verr := validateCoreApplyBytesAndHash(raw, expectedHash, ErrInvalidXrayConfig)
			if verr != nil {
				return "", verr
			}
			if _, _, perr := parseXrayConfigMetadata(raw); perr != nil {
				return "", fmt.Errorf("%w: %w", ErrInvalidXrayConfig, perr)
			}
			return actualHash, nil
		},
		ParseInbounds: func(raw []byte) ([]string, error) {
			inbounds, _, _ := parseXrayConfigMetadata(raw)
			return inbounds, nil
		},
		ReadinessCheck:       readinessFn,
		ReadinessHasDeadline: hasReadiness,
		OnStateCommitted: func(raw []byte, noRestart bool) {
			if !noRestart {
				if _, usersByTag, perr := parseXrayConfigMetadata(raw); perr == nil {
					m.notifyConfigApplied(usersByTag)
				}
			}
		},
		OnRestartReloaded: func(data []byte, _ bool) error {
			inbounds, usersByTag, perr := parseXrayConfigMetadata(data)
			if perr != nil {
				return perr
			}
			m.engine.SetState(sha256Hex(data), inbounds)
			m.notifyConfigApplied(usersByTag)
			return nil
		},
		OnRestartMissing: func() {
			m.notifyConfigApplied(nil)
		},
		OnRolledBack: func(raw []byte) {
			if _, rbUsers, perr := parseXrayConfigMetadata(raw); perr == nil {
				m.notifyConfigApplied(rbUsers)
			}
		},
		OnStopped: func() {
			m.telemetryMu.Lock()
			if m.trafficTracker != nil {
				m.trafficTracker.Reset()
			}
			m.lastMetricsInstance = ""
			m.telemetryMu.Unlock()
		},
	}
}

// ConfigureLiveTelemetry wires gRPC traffic polling and live UserSyncer tracking onto XrayManager.
func (m *XrayManager) ConfigureLiveTelemetry(grpcClient GRPCClient, syncer *UserSyncer) error {
	if m == nil {
		return nil
	}
	m.telemetryMu.Lock()
	defer m.telemetryMu.Unlock()

	if grpcClient != nil {
		m.grpcClient = grpcClient
	}
	if syncer == nil && m.grpcClient != nil && m.userSyncer == nil {
		var err error
		syncer, err = NewUserSyncer(
			m.grpcClient,
			WithInstanceInspector(m, m.InitialUsers),
		)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidRunnerConfig, err)
		}
		if initUsers := m.InitialUsers(); len(initUsers) > 0 {
			syncer.ResetFromConfig(initUsers)
		}
	}
	if syncer != nil {
		syncer.SetInstanceInspector(m, m.InitialUsers)
		m.userSyncer = syncer
		m.SetOnConfigApplied(syncer.ResetFromConfig)
	}
	return nil
}

func (m *XrayManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.engine.configPath, proto.MaxCoreConfigBodyBytes, m.engine.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	inbounds, usersByTag, perr := parseXrayConfigMetadata(data)
	if perr == nil {
		m.engine.SetState(sha256Hex(data), inbounds)
		m.notifyConfigApplied(usersByTag)
		// Seed last-good.json if absent so the first apply always has a rollback baseline.
		if _, lerr := os.Lstat(m.engine.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
			return writeFileAtomicWithMode(m.engine.lastGoodPath, data, m.engine.dirPerm, m.engine.filePerm)
		}
	}
	return nil
}

// CoreType returns "xray".
func (m *XrayManager) CoreType() string {
	return CoreTypeXray
}

// Capabilities returns the runtime capabilities supported by XrayManager.
func (m *XrayManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{
		SupportsClientTermination: true,
		SupportsL4Passthrough:     false,
		SupportsLiveUserSync:      true,
		SupportsTrafficStats:      true,
		SupportsGracefulReload:    false,
		SupportsRawConfig:         true,
		SupportsTemplateMode:      true,
	}
}

// SetOnConfigApplied registers a callback invoked whenever active config state changes
// (after successful apply, restart, or rollback) if no callback is already set.
func (m *XrayManager) SetOnConfigApplied(fn func(inbounds map[string][]proto.XrayUser)) {
	_ = m.engine.WithLock(func() error {
		if m.onConfigApplied == nil {
			m.onConfigApplied = fn
		}
		return nil
	})
}

// AddOnConfigApplied registers an additional listener invoked whenever active config
// state changes (after successful apply, restart, or rollback).
func (m *XrayManager) AddOnConfigApplied(fn func(inbounds map[string][]proto.XrayUser)) {
	if fn == nil {
		return
	}
	_ = m.engine.WithLock(func() error {
		m.extraOnConfigApplied = append(m.extraOnConfigApplied, fn)
		return nil
	})
}

func (m *XrayManager) notifyConfigApplied(usersByTag map[string][]proto.XrayUser) {
	if m.onConfigApplied != nil {
		m.onConfigApplied(usersByTag)
	}
	for _, fn := range m.extraOnConfigApplied {
		if fn != nil {
			fn(usersByTag)
		}
	}
}

// RLockLifecycle acquires a shared lock over Xray lifecycle operations (ApplyConfig/Restart)
// so concurrent live user syncs wait until any in-flight config swap or restart finishes.
func (m *XrayManager) RLockLifecycle() func() {
	if m == nil {
		return func() {}
	}
	return m.engine.RLockLifecycle()
}

// InstanceID queries the underlying XrayRunner for the active Xray instance
// identifier if the runner implements InstanceInspector.
func (m *XrayManager) InstanceID(ctx context.Context) (string, error) {
	return m.engine.InstanceID(ctx)
}

// InitialUsers reads the current active config from disk (if present) and returns
// its parsed per-inbound VLESS users for initializing live user sync tracking.
func (m *XrayManager) InitialUsers() map[string][]proto.XrayUser {
	data, err := readFileNoSymlinkWithMaxPerm(m.engine.configPath, proto.MaxCoreConfigBodyBytes, m.engine.filePerm)
	if err != nil {
		return nil
	}
	_, usersByTag, err := parseXrayConfigMetadata(data)
	if err != nil {
		return nil
	}
	return usersByTag
}

// Status returns the current active config hash, inbound tags, capabilities, and live Xray process status.
func (m *XrayManager) Status(ctx context.Context) proto.CoreStatus {
	hash, inbounds := m.engine.StateSnapshot()
	running, err := m.runner.IsRunning(ctx)
	if err != nil {
		running = false
	}
	ver, err := m.runner.Version(ctx)
	if err != nil {
		ver = ""
	}
	instID, _ := m.InstanceID(ctx)
	caps := m.Capabilities()
	return proto.CoreStatus{
		CoreType:         CoreTypeXray,
		CoreVersion:      ver,
		CoreRunning:      running,
		ConfigHash:       hash,
		ActiveInbounds:   inbounds,
		Capabilities:     &caps,
		InstanceID:       instID,
		TrafficStatsMode: proto.TrafficStatsModeV2RayAPI,
	}
}

// ValidateConfig writes a candidate Xray JSON config to a 0600 temp file, runs `xray run -test`,
// and always removes the temporary file.
func (m *XrayManager) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	return m.engine.ValidateConfig(ctx, req)
}

// GetConfig safely reads the active Xray config (refusing symlinks) along with SHA-256 and metadata.
func (m *XrayManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	return m.engine.GetConfig(ctx)
}

// ApplyConfig validates ExpectedHash and JSON syntax, runs `xray run -test` on a temp file,
// atomically swaps the active config, and by default restarts Xray, verifies health/gRPC readiness,
// and automatically rolls back to last-good.json if any post-swap step fails.
func (m *XrayManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	return m.engine.ApplyConfig(ctx, req)
}

// Restart performs a serialized restart of Xray, verifies that it comes back healthy,
// and reloads active config metadata and live user baseline from disk so UserSyncer
// stays synchronized with the restarted Xray process.
func (m *XrayManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	return m.engine.Restart(ctx, req)
}

// Reload reports that graceful reload is unsupported by Xray-core.
func (m *XrayManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	return m.engine.Reload(ctx)
}

// Stop stops the managed Xray process serialized against config/restart locks.
func (m *XrayManager) Stop(ctx context.Context) error {
	return m.engine.Stop(ctx)
}

// ExecuteUnderLock serializes managed Xray binary swaps with XrayManager's apply/restart lock.
func (m *XrayManager) ExecuteUnderLock(_ context.Context, fn func(sctx CoreSwapContext) error) error {
	return m.engine.WithLock(func() error {
		return fn(&xrayManagerSwapCtx{mgr: m})
	})
}

type xrayManagerSwapCtx struct {
	mgr *XrayManager
}

func (s *xrayManagerSwapCtx) IsXrayActiveAndRunning(ctx context.Context) bool {
	probeCtx, cancel := context.WithTimeout(ctx, coreProbeTimeout)
	defer cancel()
	running, err := s.mgr.runner.IsRunning(probeCtx)
	return err == nil && running
}

func (s *xrayManagerSwapCtx) RestartAndVerifyXray(ctx context.Context) error {
	if err := s.mgr.runner.Restart(ctx); err != nil {
		return err
	}
	return s.mgr.engine.VerifyRunning(ctx)
}

func (s *xrayManagerSwapCtx) RestartXrayOnly(ctx context.Context) error {
	return s.mgr.runner.Restart(ctx)
}

// SyncUsers implements LiveUserSyncer via the configured UserSyncer serialized against lifecycle locks.
func (m *XrayManager) SyncUsers(ctx context.Context, req proto.SyncUsersRequest) (proto.SyncUsersResponse, error) {
	m.telemetryMu.Lock()
	syncer := m.userSyncer
	m.telemetryMu.Unlock()
	if syncer == nil {
		return proto.SyncUsersResponse{}, ErrLiveUserSyncUnavailable
	}
	unlock := m.RLockLifecycle()
	defer unlock()
	return syncer.Sync(ctx, req)
}

// CollectTraffic implements TrafficCollector via Xray gRPC StatsService and TrafficDeltaTracker.
func (m *XrayManager) CollectTraffic(ctx context.Context) (TrafficMetrics, error) {
	m.telemetryMu.Lock()
	grpcClient := m.grpcClient
	syncer := m.userSyncer
	tracker := m.trafficTracker
	m.telemetryMu.Unlock()

	if grpcClient == nil || !m.isRunningOnce(ctx) {
		return TrafficMetrics{UserTraffic: []proto.UserTrafficDelta{}}, nil
	}

	m.syncMetricsInstance(ctx, tracker)

	totals, terr := grpcClient.QueryUserTraffic(ctx, false)
	if terr != nil {
		if !m.isRunningOnce(ctx) {
			return TrafficMetrics{UserTraffic: []proto.UserTrafficDelta{}}, nil
		}
		return TrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, terr)
	}

	snap := tracker.Prepare(totals)
	onlineIPs, onlineIPErr := collectXrayOnlineIPs(ctx, grpcClient, syncer, totals)
	return TrafficMetrics{
		UserTraffic:      snap.Deltas,
		UserOnlineIPs:    onlineIPs,
		OnlineIPError:    onlineIPErr,
		TrafficStatsMode: proto.TrafficStatsModeV2RayAPI,
		Commit: func() {
			tracker.Commit(snap)
		},
	}, nil
}

// CollectCumulativeTraffic implements CumulativeTrafficCollector via a stateless
// QueryStats(reset=false) read bracketed by InstanceID checks under RLockLifecycle.
// It never mutates TrafficDeltaTracker or requires two-phase Commit.
func (m *XrayManager) CollectCumulativeTraffic(ctx context.Context) (CumulativeTrafficMetrics, error) {
	m.telemetryMu.Lock()
	grpcClient := m.grpcClient
	syncer := m.userSyncer
	m.telemetryMu.Unlock()

	if grpcClient == nil {
		return CumulativeTrafficMetrics{}, nil
	}

	unlock := m.RLockLifecycle()
	defer unlock()

	if !m.isRunningOnce(ctx) {
		return CumulativeTrafficMetrics{}, nil
	}

	idBefore, errBefore := m.InstanceID(ctx)

	totals, terr := grpcClient.QueryUserTraffic(ctx, false)
	if terr != nil {
		if !m.isRunningOnce(ctx) {
			return CumulativeTrafficMetrics{}, nil
		}
		return CumulativeTrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, terr)
	}

	idAfter, errAfter := m.InstanceID(ctx)
	instanceID, ok, err := reconcileBracketedInstanceID(idBefore, errBefore, idAfter, errAfter)
	if err != nil {
		return CumulativeTrafficMetrics{}, err
	}
	if !ok {
		return CumulativeTrafficMetrics{}, nil
	}

	onlineIPs, onlineIPErr := collectXrayOnlineIPs(ctx, grpcClient, syncer, totals)
	return CumulativeTrafficMetrics{
		Supported:         true,
		CoreInstanceID:    instanceID,
		TrafficStatsMode:  proto.TrafficStatsModeV2RayAPI,
		UserTrafficTotals: totals,
		UserOnlineIPs:     onlineIPs,
		OnlineIPError:     onlineIPErr,
	}, nil
}

func reconcileBracketedInstanceID(idBefore string, errBefore error, idAfter string, errAfter error) (string, bool, error) {
	idBefore = strings.TrimSpace(idBefore)
	idAfter = strings.TrimSpace(idAfter)

	if idBefore != "" && idAfter != "" {
		if idBefore != idAfter {
			return "", false, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, ErrTrafficInstanceChanged)
		}
		return idAfter, true, nil
	}
	if idBefore == "" && idAfter != "" {
		// Cannot guarantee totals came from idAfter rather than a prior instance before restart.
		return "", false, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, ErrTrafficInstanceChanged)
	}
	if idBefore != "" && idAfter == "" {
		if errAfter == nil {
			// Systemd inspect succeeded and reported MainPID=0: Xray stopped mid-query.
			return "", false, nil
		}
		// Transient inspect failure after query prevents verifying the same instance served totals.
		return "", false, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, ErrTrafficInstanceChanged)
	}
	// Both IDs are empty.
	if errBefore != nil && errAfter == nil {
		// Pre-query inspect failed transiently, then post-query succeeded with MainPID=0 (Xray stopped).
		return "", false, nil
	}
	if errBefore == nil && errAfter != nil {
		// Cannot verify post-query state after an asymmetric inspect failure.
		return "", false, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, ErrTrafficInstanceChanged)
	}
	// Both succeeded with "" (unsupervised runner) or both errored consistently (sustained inspection outage).
	return "", true, nil
}

func (m *XrayManager) isRunningOnce(ctx context.Context) bool {
	running, err := m.runner.IsRunning(ctx)
	return err == nil && running
}

func (m *XrayManager) syncMetricsInstance(ctx context.Context, tracker *TrafficDeltaTracker) {
	curID, ierr := m.InstanceID(ctx)
	if ierr != nil || curID == "" {
		return
	}
	m.telemetryMu.Lock()
	defer m.telemetryMu.Unlock()
	if m.lastMetricsInstance != "" && curID != m.lastMetricsInstance {
		tracker.Reset()
	}
	m.lastMetricsInstance = curID
}

func collectXrayOnlineIPs(
	ctx context.Context,
	grpcClient GRPCClient,
	syncer *UserSyncer,
	totals []proto.UserTrafficDelta,
) ([]proto.UserOnlineIP, string) {
	querier, ok := grpcClient.(OnlineIPQuerier)
	if !ok {
		return nil, ""
	}
	candidates := make([]string, 0, len(totals))
	for _, item := range totals {
		if item.Email != "" {
			candidates = append(candidates, item.Email)
		}
	}
	if syncer != nil {
		for _, users := range syncer.Snapshot() {
			for email := range users {
				candidates = append(candidates, email)
			}
		}
	}
	onlineIPs, err := querier.QueryUserOnlineIPs(ctx, candidates)
	if err != nil {
		return nil, SanitizeError(err)
	}
	return onlineIPs, ""
}

type xrayConfigEnvelope struct {
	Inbounds []xrayInboundEnvelope `json:"inbounds"`
}

type xrayInboundEnvelope struct {
	Tag      string               `json:"tag"`
	Protocol string               `json:"protocol"`
	Settings xraySettingsEnvelope `json:"settings"`
}

type xraySettingsEnvelope struct {
	Clients []xrayClientEnvelope `json:"clients"`
}

type xrayClientEnvelope struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Flow  string `json:"flow"`
}

func parseXrayConfigMetadata(raw []byte) ([]string, map[string][]proto.XrayUser, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, nil, errors.New("config_json must be a JSON object")
	}
	if !json.Valid(trimmed) {
		return nil, nil, errors.New("config_json is not valid JSON")
	}
	var env xrayConfigEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, nil, errors.New("failed to parse xray config structure")
	}

	seen := make(map[string]struct{}, len(env.Inbounds))
	tags := make([]string, 0, len(env.Inbounds))
	usersByTag := make(map[string][]proto.XrayUser)

	for _, inb := range env.Inbounds {
		tag := strings.TrimSpace(inb.Tag)
		if tag == "" {
			continue
		}
		if _, dup := seen[tag]; !dup {
			seen[tag] = struct{}{}
			tags = append(tags, tag)
		}
		if strings.EqualFold(inb.Protocol, "vless") && !isProtectedInboundTag(tag) {
			users := make([]proto.XrayUser, 0, len(inb.Settings.Clients))
			for _, c := range inb.Settings.Clients {
				if c.Email == "" || c.ID == "" {
					continue
				}
				users = append(users, proto.XrayUser{
					UUID:  c.ID,
					Email: c.Email,
					Flow:  c.Flow,
				})
			}
			usersByTag[tag] = users
		}
	}
	return tags, usersByTag, nil
}
