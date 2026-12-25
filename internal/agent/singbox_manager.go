package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

var (
	// ErrInvalidSingboxConfig indicates malformed or empty sing-box JSON config or SHA-256 mismatch.
	ErrInvalidSingboxConfig = errors.New("agent: invalid singbox config")
)

// SingboxRunner abstracts native sing-box binary validation and supervised process lifecycle operations.
type SingboxRunner interface {
	TestConfig(ctx context.Context, configPath string) error
	Reload(ctx context.Context) error
	Restart(ctx context.Context) error
	IsRunning(ctx context.Context) (bool, error)
	Version(ctx context.Context) (string, error)
}

// ExecSingboxRunnerConfig configures the embedded-supervisor SingboxRunner implementation.
type ExecSingboxRunnerConfig struct {
	SingboxBin     string
	CoresDir       string
	ConfigPath     string
	WorkDir        string
	Supervisor     *ProcessSupervisor
	CommandTimeout time.Duration
}

// ExecSingboxRunner executes native sing-box validation/version commands and delegates
// process lifecycle operations to the shared ProcessSupervisor.
type ExecSingboxRunner struct {
	singboxBin     string
	coresDir       string
	configPath     string
	workDir        string
	supervisor     *ProcessSupervisor
	commandTimeout time.Duration
	versionCache   binaryVersionCache
}

// NewExecSingboxRunner validates cfg and constructs an ExecSingboxRunner.
func NewExecSingboxRunner(cfg ExecSingboxRunnerConfig) (*ExecSingboxRunner, error) {
	if strings.TrimSpace(cfg.SingboxBin) == "" {
		cfg.SingboxBin = "sing-box"
	}
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = defaultExecTimeout
	}

	if err := validateExecutableToken(cfg.SingboxBin); err != nil {
		return nil, fmt.Errorf("%w: sing-box binary: %w", ErrInvalidRunnerConfig, err)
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

	return &ExecSingboxRunner{
		singboxBin:     cfg.SingboxBin,
		coresDir:       cleanCoresDir,
		configPath:     cleanCfg,
		workDir:        cleanWorkDir,
		supervisor:     cfg.Supervisor,
		commandTimeout: cfg.CommandTimeout,
	}, nil
}

func (r *ExecSingboxRunner) processSpec() (CoreProcessSpec, bool) {
	if strings.TrimSpace(r.configPath) == "" {
		return CoreProcessSpec{}, false
	}
	return CoreProcessSpec{
		CoreType:     CoreTypeSingbox,
		BinaryPath:   r.effectiveSingboxBin(),
		Args:         []string{"run", "-c", r.configPath},
		ConfigPath:   r.configPath,
		WorkDir:      r.workDir,
		ReloadSignal: 0, // sing-box uses full process restart; SIGHUP leaves zombie AnyTLS TCP sockets
	}, true
}

func (r *ExecSingboxRunner) effectiveSingboxBin() string {
	if r.coresDir != "" {
		if managed, ok := ResolveManagedSingboxBinary(r.coresDir); ok {
			return managed
		}
	}
	return r.singboxBin
}

// TestConfig validates a sing-box configuration file using `sing-box check -c <configPath>`.
func (r *ExecSingboxRunner) TestConfig(ctx context.Context, configPath string) error {
	clean, err := validateFilePath(configPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return err
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.effectiveSingboxBin(), "check", "-c", clean)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("singbox config check failed: %s", msg)
		}
		return fmt.Errorf("singbox config check failed: %w", err)
	}
	return nil
}

// Reload performs a full restart of the supervised sing-box process (stop + start, new PID)
// instead of sending SIGHUP, so the OS closes established AnyTLS TCP sockets cleanly.
func (r *ExecSingboxRunner) Reload(ctx context.Context) error {
	return r.Restart(ctx)
}

// Restart restarts the supervised sing-box process cleanly.
func (r *ExecSingboxRunner) Restart(ctx context.Context) error {
	if r.supervisor == nil {
		return fmt.Errorf("%w: singbox supervisor is not configured", ErrCoreUnavailable)
	}
	spec, ok := r.processSpec()
	if !ok {
		return fmt.Errorf("%w: singbox config path is not configured", ErrInvalidRunnerConfig)
	}
	return r.supervisor.Restart(ctx, spec)
}

// Stop stops the supervised sing-box process and cancels any pending crash backoff.
func (r *ExecSingboxRunner) Stop(ctx context.Context) error {
	if r.supervisor == nil {
		return nil
	}
	return r.supervisor.StopCore(ctx, CoreTypeSingbox)
}

// BinaryPath returns the configured or managed sing-box executable path or token.
func (r *ExecSingboxRunner) BinaryPath() string {
	return r.effectiveSingboxBin()
}

// IsRunning checks whether the supervised sing-box process is alive.
func (r *ExecSingboxRunner) IsRunning(_ context.Context) (bool, error) {
	if r.supervisor == nil {
		return false, nil
	}
	return r.supervisor.IsRunning(CoreTypeSingbox), nil
}

func (r *ExecSingboxRunner) versionOutput(ctx context.Context) (string, error) {
	bin := r.effectiveSingboxBin()
	resolved, id, statOK := statBinaryIdentity(bin, nil)
	if statOK {
		if cached, ok := r.versionCache.Lookup(resolved, id); ok {
			return cached, nil
		}
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, bin, "version")
	if err != nil {
		return "", err
	}
	if statOK {
		r.versionCache.Store(resolved, id, out)
	}
	return out, nil
}

// VersionAndBuildTags inspects both version and compile-time build tags from a single
// cached `sing-box version` execution keyed by resolved binary (canonical path, mtime, size).
func (r *ExecSingboxRunner) VersionAndBuildTags(ctx context.Context) (string, SingboxBuildTags, error) {
	out, err := r.versionOutput(ctx)
	if err != nil {
		return "", SingboxBuildTags{}, fmt.Errorf("singbox version failed: %w", err)
	}
	ver, tags := parseSingboxVersionAndBuildTags(out)
	return ver, tags, nil
}

// Version parses the installed sing-box version via `sing-box version`.
func (r *ExecSingboxRunner) Version(ctx context.Context) (string, error) {
	ver, _, err := r.VersionAndBuildTags(ctx)
	if err != nil {
		return "", err
	}
	return ver, nil
}

// BuildTags inspects compile-time tags (`with_v2ray_api`, `with_clash_api`) from `sing-box version`.
func (r *ExecSingboxRunner) BuildTags(ctx context.Context) (SingboxBuildTags, error) {
	out, err := r.versionOutput(ctx)
	if err != nil {
		return SingboxBuildTags{}, fmt.Errorf("singbox version tags failed: %w", err)
	}
	return parseSingboxBuildTagsOutput(out), nil
}

// InstanceID returns the unique runtime instance identity for the running sing-box process.
func (r *ExecSingboxRunner) InstanceID(_ context.Context) (string, error) {
	if r.supervisor == nil {
		return "", nil
	}
	return r.supervisor.InstanceID(CoreTypeSingbox), nil
}

func parseSingboxVersionAndBuildTags(out string) (string, SingboxBuildTags) {
	return parseSingboxVersionOutput(out), parseSingboxBuildTagsOutput(out)
}

func parseSingboxVersionOutput(out string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) >= 3 && strings.EqualFold(fields[0], "sing-box") && strings.EqualFold(fields[1], "version") {
		return SanitizeText(fields[2], 64)
	}
	return SanitizeText(firstLine, 64)
}

// SingboxManagerConfig configures SingboxManager.
type SingboxManagerConfig struct {
	ConfigPath          string
	LastGoodPath        string
	TempBaseDir         string
	Runner              SingboxRunner
	StatsClient         SingboxStatsClient
	ReadinessCheck      func(ctx context.Context) error
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	RollbackTimeout     time.Duration
}

// SingboxManager handles fail-closed validation, atomic 0600 config writes,
// reload/restart, automatic rollback to last-good.json, and telemetry
// collection via loopback v2ray_api/clash_api for sing-box nodes.
type SingboxManager struct {
	engine *GenericCoreManager
	runner SingboxRunner

	telemetryMu         sync.Mutex
	statsClient         SingboxStatsClient
	ownedStatsCloser    io.Closer
	apiConfig           singboxAPIConfig
	trafficTracker      *TrafficDeltaTracker
	clashCumTracker     *clashConnectionTrafficTracker
	clashDeltaTracker   *clashConnectionTrafficTracker
	lastMetricsInstance string
}

var (
	_ CoreManager                = (*SingboxManager)(nil)
	_ TrafficCollector           = (*SingboxManager)(nil)
	_ CumulativeTrafficCollector = (*SingboxManager)(nil)
)

// NewSingboxManager validates cfg, checks parent directories for symlinks and safe
// permissions (max 0700), and loads any pre-existing config.json metadata.
func NewSingboxManager(cfg SingboxManagerConfig) (*SingboxManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	configPath := cfg.ConfigPath
	if strings.TrimSpace(configPath) == "" {
		configPath = "/var/lib/waygate-agent/runtime/singbox/config.json"
	}
	cleanConfigPath, cleanLastGoodPath, err := resolveManagerPaths(configPath, cfg.LastGoodPath, "last-good.json")
	if err != nil {
		return nil, err
	}

	dPerm := dirMode
	fPerm := fileMode
	if err := ensureManagerDirs(cleanConfigPath, cleanLastGoodPath, dPerm); err != nil {
		return nil, err
	}

	statsClient := cfg.StatsClient
	var ownedCloser io.Closer
	if statsClient == nil {
		def := newDefaultSingboxStatsClient()
		statsClient = def
		ownedCloser = def
	}

	m := &SingboxManager{
		runner:            cfg.Runner,
		statsClient:       statsClient,
		ownedStatsCloser:  ownedCloser,
		trafficTracker:    NewTrafficDeltaTracker(),
		clashCumTracker:   newClashConnectionTrafficTracker(),
		clashDeltaTracker: newClashConnectionTrafficTracker(),
	}

	engine, err := NewGenericCoreManager(GenericCoreConfig{
		ConfigPath:          cleanConfigPath,
		LastGoodPath:        cleanLastGoodPath,
		TempBaseDir:         cfg.TempBaseDir,
		DirPerm:             dPerm,
		FilePerm:            fPerm,
		LastGoodFilePerm:    fileMode,
		Runner:              cfg.Runner,
		HealthCheckAttempts: cfg.HealthCheckAttempts,
		HealthCheckInterval: cfg.HealthCheckInterval,
		RollbackTimeout:     cfg.RollbackTimeout,
		Hooks:               m.buildGenericHooks(cfg.ReadinessCheck),
	})
	if err != nil {
		_ = m.Close()
		return nil, err
	}
	m.engine = engine

	if err := m.loadPreexistingConfig(); err != nil {
		_ = m.Close()
		return nil, err
	}
	return m, nil
}

func (m *SingboxManager) buildGenericHooks(readinessCheck func(context.Context) error) GenericCoreHooks {
	return GenericCoreHooks{
		CoreType:             CoreTypeSingbox,
		DisplayName:          "sing-box",
		InvalidConfigErr:     ErrInvalidSingboxConfig,
		ValidateTempPrefix:   "waygate-singbox-validate-",
		ValidateTempFilename: "config.json",
		ReloadOnApply:        false,
		AllowGracefulReload:  false,
		EnsureDirsOnApply:    true,
		ValidateBytes: func(raw []byte) (string, error) {
			hash, err := validateCoreJSONBytes(raw, ErrInvalidSingboxConfig)
			if err != nil {
				return "", err
			}
			if err := verifySingboxMasqueradeConfig(raw); err != nil {
				return "", fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
			}
			return hash, nil
		},
		ValidateApply: func(raw []byte, expectedHash string) (string, error) {
			hash, err := validateCoreApplyJSONAndHash(raw, expectedHash, ErrInvalidSingboxConfig)
			if err != nil {
				return "", err
			}
			if err := verifySingboxMasqueradeConfig(raw); err != nil {
				return "", fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
			}
			return hash, nil
		},
		PreStartVerify: func(raw []byte) error {
			if err := verifySingboxMasqueradeConfig(raw); err != nil {
				return fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
			}
			return nil
		},
		ParseInbounds:  parseSingboxConfigMetadata,
		FormatTestErr:  m.enrichConfigCheckError,
		ReadinessCheck: readinessCheck,
		OnStateCommitted: func(raw []byte, _ bool) {
			if _, apiCfg, perr := parseSingboxConfigMetadataAndAPIs(raw); perr == nil {
				m.setAPIConfig(apiCfg)
			}
			m.resetTelemetryTracker(false)
		},
		OnRestartReloaded: func(data []byte, reloaded bool) error {
			if inbounds, apiCfg, metaErr := parseSingboxConfigMetadataAndAPIs(data); metaErr == nil {
				m.engine.SetState(sha256Hex(data), inbounds)
				m.setAPIConfig(apiCfg)
			}
			m.resetTelemetryTracker(!reloaded)
			return nil
		},
		OnRolledBack: func(raw []byte) {
			if _, apiCfg, perr := parseSingboxConfigMetadataAndAPIs(raw); perr == nil {
				m.setAPIConfig(apiCfg)
			}
			m.resetTelemetryTracker(false)
		},
		OnStopped: func() {
			m.resetTelemetryTracker(true)
		},
	}
}

// Close releases any internally owned sing-box stats client connections and stops WS stream.
func (m *SingboxManager) Close() error {
	if m == nil {
		return nil
	}
	m.stopClashStreamIfSupported()
	if m.ownedStatsCloser == nil {
		return nil
	}
	return m.ownedStatsCloser.Close()
}

func (m *SingboxManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.engine.configPath, proto.MaxCoreConfigBodyBytes, m.engine.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := verifySingboxMasqueradeConfig(data); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
	}
	inbounds, apiCfg, err := parseSingboxConfigMetadataAndAPIs(data)
	if err != nil {
		return err
	}
	m.engine.SetState(sha256Hex(data), inbounds)
	m.setAPIConfig(apiCfg)
	if _, lerr := os.Lstat(m.engine.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
		return writeFileAtomicWithMode(m.engine.lastGoodPath, data, m.engine.dirPerm, m.engine.lastGoodFilePerm)
	}
	return nil
}

func (m *SingboxManager) setAPIConfig(cfg singboxAPIConfig) {
	m.telemetryMu.Lock()
	m.apiConfig = cfg
	client := m.statsClient
	m.telemetryMu.Unlock()
	if stream, ok := client.(SingboxClashStreamClient); ok {
		if cfg.clashController == "" {
			stream.StopClashStream()
		} else {
			instID, _ := m.InstanceID(context.Background())
			stream.EnsureClashStream(cfg.clashController, cfg.clashSecret, instID)
		}
	}
}

func (m *SingboxManager) stopClashStreamIfSupported() {
	m.telemetryMu.Lock()
	client := m.statsClient
	m.telemetryMu.Unlock()
	if stream, ok := client.(SingboxClashStreamClient); ok {
		stream.StopClashStream()
	}
}

// CloseConnections kicks active sing-box client sessions matching the provided emails via clash_api.
func (m *SingboxManager) CloseConnections(ctx context.Context, emails []string) (proto.CloseConnectionsResponse, error) {
	m.telemetryMu.Lock()
	client := m.statsClient
	apiCfg := m.apiConfig
	m.telemetryMu.Unlock()
	if client == nil || apiCfg.clashController == "" {
		return proto.CloseConnectionsResponse{}, fmt.Errorf("%w: sing-box clash_api is not configured", ErrUnsupportedCoreOperation)
	}
	closer, ok := client.(SingboxClashConnectionCloser)
	if !ok {
		return proto.CloseConnectionsResponse{}, fmt.Errorf("%w: sing-box stats client cannot close active connections", ErrUnsupportedCoreOperation)
	}
	closed, err := closer.CloseClashConnectionsByEmail(ctx, apiCfg.clashController, apiCfg.clashSecret, emails)
	resp := proto.CloseConnectionsResponse{Closed: closed}
	if err != nil {
		resp.Errors = []string{SanitizeError(err)}
	}
	return resp, nil
}

func (m *SingboxManager) resetTelemetryTracker(forceResetClash bool) {
	m.telemetryMu.Lock()
	if m.trafficTracker != nil {
		m.trafficTracker.Reset()
	}
	if forceResetClash {
		if m.clashCumTracker != nil {
			m.clashCumTracker.Reset()
		}
		if m.clashDeltaTracker != nil {
			m.clashDeltaTracker.Reset()
		}
	}
	client := m.statsClient
	m.lastMetricsInstance = ""
	m.telemetryMu.Unlock()
	if forceResetClash {
		if stream, ok := client.(SingboxClashStreamClient); ok {
			stream.StopClashStream()
		}
	}
}

// CoreType returns "singbox".
func (m *SingboxManager) CoreType() string {
	return CoreTypeSingbox
}

// Capabilities returns the runtime capabilities supported by SingboxManager.
// SupportsGracefulReload is false because sing-box performs a full process restart (stop + start)
// rather than SIGHUP reload so old client TCP sockets (e.g. AnyTLS) are closed cleanly.
func (m *SingboxManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{
		SupportsClientTermination: true,
		SupportsL4Passthrough:     false,
		SupportsLiveUserSync:      false,
		SupportsTrafficStats:      true,
		SupportsGracefulReload:    false,
		SupportsRawConfig:         true,
		SupportsTemplateMode:      true,
	}
}

// InstanceID queries the underlying SingboxRunner for the active supervised process invocation identity.
func (m *SingboxManager) InstanceID(ctx context.Context) (string, error) {
	return m.engine.InstanceID(ctx)
}

// Status returns the current active config hash, inbound tags, capabilities,
// `sing-box version`, supervised running status, build-tag diagnostics, and process InstanceID.
func (m *SingboxManager) Status(ctx context.Context) proto.CoreStatus {
	hash, inbounds := m.engine.StateSnapshot()
	running, err := m.runner.IsRunning(ctx)
	if err != nil {
		running = false
	}
	ver, tags := m.inspectVersionAndBuildTags(ctx)
	instID, _ := m.InstanceID(ctx)
	caps := m.Capabilities()
	m.telemetryMu.Lock()
	apiCfg := m.apiConfig
	clashCapable := m.supportsClashTraffic()
	m.telemetryMu.Unlock()
	statsMode := resolveSingboxTrafficStatsMode(apiCfg, tags, hash != "", clashCapable)
	caps.SupportsTrafficStats = statsMode != proto.TrafficStatsModeUnavailable
	return proto.CoreStatus{
		CoreType:         CoreTypeSingbox,
		CoreVersion:      ver,
		CoreRunning:      running,
		ConfigHash:       hash,
		ActiveInbounds:   inbounds,
		Capabilities:     &caps,
		InstanceID:       instID,
		Diagnostics:      m.buildDiagnostics(tags, statsMode),
		TrafficStatsMode: statsMode,
	}
}

func (m *SingboxManager) inspectVersionAndBuildTags(ctx context.Context) (string, SingboxBuildTags) {
	if inspector, ok := m.runner.(SingboxVersionTagsInspector); ok {
		ver, tags, err := inspector.VersionAndBuildTags(ctx)
		if err != nil {
			return "", SingboxBuildTags{}
		}
		return ver, tags
	}
	ver, err := m.runner.Version(ctx)
	if err != nil {
		ver = ""
	}
	return ver, m.inspectBuildTags(ctx)
}

func (m *SingboxManager) inspectBuildTags(ctx context.Context) SingboxBuildTags {
	inspector, ok := m.runner.(SingboxBuildTagInspector)
	if !ok {
		return SingboxBuildTags{}
	}
	tags, err := inspector.BuildTags(ctx)
	if err != nil {
		return SingboxBuildTags{}
	}
	return tags
}

func (m *SingboxManager) buildDiagnostics(tags SingboxBuildTags, statsMode string) []string {
	if !tags.Known {
		return nil
	}
	var diags []string
	if !tags.HasV2RayAPI {
		msg := "sing-box binary lacks with_v2ray_api build tag; per-user traffic stats unavailable"
		if tags.HasClashAPI && statsMode == proto.TrafficStatsModeClashAPI {
			msg = "sing-box binary lacks with_v2ray_api build tag; using clash_api /connections for per-user traffic stats and online client IPs"
		} else if tags.HasClashAPI {
			msg += " (online client IPs remain active via clash_api)"
		}
		diags = append(diags, msg)
	}
	if !tags.HasClashAPI {
		diags = append(diags, "sing-box binary lacks with_clash_api build tag; online client IP tracking unavailable")
	}
	return diags
}

// ValidateConfig validates candidate JSON via a 0600 temp file and `sing-box check -c <tmp>`.
func (m *SingboxManager) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	return m.engine.ValidateConfig(ctx, req)
}

// GetConfig safely reads the active sing-box JSON configuration (refusing symlinks) along with metadata.
func (m *SingboxManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	return m.engine.GetConfig(ctx)
}

// ApplyConfig validates candidate JSON via `sing-box check -c <tmp>`, backs up any existing config
// to last-good.json, atomically writes config.json, restarts sing-box (stop + start), verifies health,
// and rolls back to last-good.json on failure.
func (m *SingboxManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	return m.engine.ApplyConfig(ctx, req)
}

// Restart performs a full process restart of sing-box (stop + start, new PID).
func (m *SingboxManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	return m.engine.Restart(ctx, req)
}

// Reload performs a full process restart of sing-box (stop + start, new PID) instead of sending SIGHUP,
// so the OS closes established client TCP sockets (e.g. AnyTLS) cleanly.
func (m *SingboxManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	return m.engine.Restart(ctx, proto.RestartCoreRequest{})
}

// Stop stops the managed sing-box process serialized against config/restart locks.
func (m *SingboxManager) Stop(ctx context.Context) error {
	return m.engine.Stop(ctx)
}

// CollectTraffic implements TrafficCollector via loopback v2ray_api StatsService
// (primary when available) or clash_api /connections fallback with bounded monotonic tracking.
func (m *SingboxManager) CollectTraffic(ctx context.Context) (TrafficMetrics, error) {
	m.telemetryMu.Lock()
	client := m.statsClient
	tracker := m.trafficTracker
	clashTracker := m.clashDeltaTracker
	apiCfg := m.apiConfig
	m.telemetryMu.Unlock()

	if client == nil || !m.isRunningOnce(ctx) {
		return TrafficMetrics{
			UserTraffic:      []proto.UserTrafficDelta{},
			TrafficStatsMode: resolveSingboxTrafficStatsMode(apiCfg, m.inspectBuildTags(ctx), m.hasActiveConfig(), supportsClashConnectionsClient(client)),
		}, nil
	}
	tags := m.inspectBuildTags(ctx)
	if isSingboxV2RayStatsActive(apiCfg, tags) {
		return m.collectV2RayTraffic(ctx, client, tracker, apiCfg, tags)
	}
	if isSingboxClashTrafficStatsActive(apiCfg, tags) {
		if clashClient, ok := client.(SingboxClashConnectionsClient); ok {
			return m.collectClashTraffic(ctx, clashClient, clashTracker, apiCfg)
		}
	}
	onlineIPs, onlineIPErr := m.collectOnlineIPsBestEffort(ctx, client, apiCfg, tags)
	return TrafficMetrics{
		UserTraffic:      []proto.UserTrafficDelta{},
		UserOnlineIPs:    onlineIPs,
		OnlineIPError:    onlineIPErr,
		TrafficStatsMode: proto.TrafficStatsModeUnavailable,
	}, nil
}

func (m *SingboxManager) collectV2RayTraffic(
	ctx context.Context,
	client SingboxStatsClient,
	tracker *TrafficDeltaTracker,
	apiCfg singboxAPIConfig,
	tags SingboxBuildTags,
) (TrafficMetrics, error) {
	onlineIPs, onlineIPErr := m.collectOnlineIPsBestEffort(ctx, client, apiCfg, tags)
	m.syncMetricsInstance(ctx, tracker, nil)

	totals, terr := client.QueryUserTraffic(ctx, apiCfg.v2rayListen)
	if terr != nil {
		if !m.isRunningOnce(ctx) {
			return TrafficMetrics{
				UserTraffic:      []proto.UserTrafficDelta{},
				TrafficStatsMode: proto.TrafficStatsModeV2RayAPI,
			}, nil
		}
		return TrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, terr)
	}

	snap := tracker.Prepare(totals)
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

func (m *SingboxManager) collectClashTraffic(
	ctx context.Context,
	clashClient SingboxClashConnectionsClient,
	clashTracker *clashConnectionTrafficTracker,
	apiCfg singboxAPIConfig,
) (TrafficMetrics, error) {
	m.syncMetricsInstance(ctx, nil, clashTracker)
	if stream, ok := clashClient.(SingboxClashStreamClient); ok {
		instID, _ := m.InstanceID(ctx)
		stream.EnsureClashStream(apiCfg.clashController, apiCfg.clashSecret, instID)
		totals, onlineIPs, epoch, active := stream.ClashStreamSnapshot(instID)
		if !active {
			samples, err := clashClient.QueryClashConnections(ctx, apiCfg.clashController, apiCfg.clashSecret)
			if err != nil {
				if !m.isRunningOnce(ctx) {
					return TrafficMetrics{
						UserTraffic:      []proto.UserTrafficDelta{},
						TrafficStatsMode: proto.TrafficStatsModeClashAPI,
					}, nil
				}
				return TrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, err)
			}
			totals, onlineIPs, epoch = stream.ObserveClashFallbackSamples(instID, samples)
		}
		snap := stream.PrepareClashStreamDeltas(instID, totals, epoch)
		return TrafficMetrics{
			UserTraffic:      snap.deltas,
			UserOnlineIPs:    onlineIPs,
			TrafficStatsMode: proto.TrafficStatsModeClashAPI,
			Commit: func() {
				stream.CommitClashStreamDeltas(snap)
			},
		}, nil
	}
	samples, err := clashClient.QueryClashConnections(ctx, apiCfg.clashController, apiCfg.clashSecret)
	if err != nil {
		if !m.isRunningOnce(ctx) {
			return TrafficMetrics{
				UserTraffic:      []proto.UserTrafficDelta{},
				TrafficStatsMode: proto.TrafficStatsModeClashAPI,
			}, nil
		}
		return TrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, err)
	}
	snap := clashTracker.PrepareDeltas(samples)
	return TrafficMetrics{
		UserTraffic:      snap.deltas,
		UserOnlineIPs:    aggregateClashOnlineIPsFromSamples(samples),
		TrafficStatsMode: proto.TrafficStatsModeClashAPI,
		Commit: func() {
			clashTracker.Commit(snap)
		},
	}, nil
}

// CollectCumulativeTraffic implements CumulativeTrafficCollector via v2ray_api StatsService
// QueryStats(reset=false) when available, falling back to clash_api /connections monotonic
// per-connection tracking bracketed by InstanceID checks under applyMu.RLock.
func (m *SingboxManager) CollectCumulativeTraffic(ctx context.Context) (CumulativeTrafficMetrics, error) {
	m.telemetryMu.Lock()
	client := m.statsClient
	clashTracker := m.clashCumTracker
	apiCfg := m.apiConfig
	m.telemetryMu.Unlock()

	if client == nil {
		return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeUnavailable}, nil
	}

	unlock := m.engine.RLockLifecycle()
	defer unlock()

	if !m.isRunningOnce(ctx) {
		return CumulativeTrafficMetrics{
			TrafficStatsMode: resolveSingboxTrafficStatsMode(apiCfg, m.inspectBuildTags(ctx), m.hasActiveConfig(), supportsClashConnectionsClient(client)),
		}, nil
	}
	tags := m.inspectBuildTags(ctx)
	if isSingboxV2RayStatsActive(apiCfg, tags) {
		return m.collectV2RayCumulativeTraffic(ctx, client, apiCfg, tags)
	}
	if isSingboxClashTrafficStatsActive(apiCfg, tags) {
		if clashClient, ok := client.(SingboxClashConnectionsClient); ok {
			return m.collectClashCumulativeTraffic(ctx, clashClient, clashTracker, apiCfg)
		}
	}
	onlineIPs, onlineIPErr := m.collectOnlineIPsBestEffort(ctx, client, apiCfg, tags)
	return CumulativeTrafficMetrics{
		Supported:        false,
		TrafficStatsMode: proto.TrafficStatsModeUnavailable,
		UserOnlineIPs:    onlineIPs,
		OnlineIPError:    onlineIPErr,
	}, nil
}

func (m *SingboxManager) collectV2RayCumulativeTraffic(
	ctx context.Context,
	client SingboxStatsClient,
	apiCfg singboxAPIConfig,
	tags SingboxBuildTags,
) (CumulativeTrafficMetrics, error) {
	idBefore, errBefore := m.InstanceID(ctx)
	totals, terr := client.QueryUserTraffic(ctx, apiCfg.v2rayListen)
	if terr != nil {
		if !m.isRunningOnce(ctx) {
			return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeV2RayAPI}, nil
		}
		return CumulativeTrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, terr)
	}
	idAfter, errAfter := m.InstanceID(ctx)
	instanceID, ok, err := reconcileBracketedInstanceID(idBefore, errBefore, idAfter, errAfter)
	if err != nil {
		return CumulativeTrafficMetrics{}, err
	}
	if !ok {
		return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeV2RayAPI}, nil
	}
	onlineIPs, onlineIPErr := m.collectOnlineIPsBestEffort(ctx, client, apiCfg, tags)
	return CumulativeTrafficMetrics{
		Supported:         true,
		CoreInstanceID:    instanceID,
		TrafficStatsMode:  proto.TrafficStatsModeV2RayAPI,
		UserTrafficTotals: totals,
		UserOnlineIPs:     onlineIPs,
		OnlineIPError:     onlineIPErr,
	}, nil
}

func (m *SingboxManager) collectClashCumulativeTraffic(
	ctx context.Context,
	clashClient SingboxClashConnectionsClient,
	clashTracker *clashConnectionTrafficTracker,
	apiCfg singboxAPIConfig,
) (CumulativeTrafficMetrics, error) {
	idBefore, errBefore := m.InstanceID(ctx)
	if stream, ok := clashClient.(SingboxClashStreamClient); ok {
		stream.EnsureClashStream(apiCfg.clashController, apiCfg.clashSecret, idBefore)
		totals, onlineIPs, _, active := stream.ClashStreamSnapshot(idBefore)
		if !active {
			samples, cerr := clashClient.QueryClashConnections(ctx, apiCfg.clashController, apiCfg.clashSecret)
			if cerr != nil {
				if !m.isRunningOnce(ctx) {
					return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeClashAPI}, nil
				}
				return CumulativeTrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, cerr)
			}
			idAfter, errAfter := m.InstanceID(ctx)
			instanceID, okID, err := reconcileBracketedInstanceID(idBefore, errBefore, idAfter, errAfter)
			if err != nil {
				return CumulativeTrafficMetrics{}, err
			}
			if !okID {
				return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeClashAPI}, nil
			}
			totals, onlineIPs, _ = stream.ObserveClashFallbackSamples(instanceID, samples)
			return CumulativeTrafficMetrics{
				Supported:         true,
				CoreInstanceID:    instanceID,
				TrafficStatsMode:  proto.TrafficStatsModeClashAPI,
				UserTrafficTotals: totals,
				UserOnlineIPs:     onlineIPs,
			}, nil
		}
		idAfter, errAfter := m.InstanceID(ctx)
		instanceID, okID, err := reconcileBracketedInstanceID(idBefore, errBefore, idAfter, errAfter)
		if err != nil {
			return CumulativeTrafficMetrics{}, err
		}
		if !okID {
			return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeClashAPI}, nil
		}
		return CumulativeTrafficMetrics{
			Supported:         true,
			CoreInstanceID:    instanceID,
			TrafficStatsMode:  proto.TrafficStatsModeClashAPI,
			UserTrafficTotals: totals,
			UserOnlineIPs:     onlineIPs,
		}, nil
	}
	samples, cerr := clashClient.QueryClashConnections(ctx, apiCfg.clashController, apiCfg.clashSecret)
	if cerr != nil {
		if !m.isRunningOnce(ctx) {
			return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeClashAPI}, nil
		}
		return CumulativeTrafficMetrics{}, fmt.Errorf("%w: %w", ErrTrafficQueryFailed, cerr)
	}
	idAfter, errAfter := m.InstanceID(ctx)
	instanceID, ok, err := reconcileBracketedInstanceID(idBefore, errBefore, idAfter, errAfter)
	if err != nil {
		return CumulativeTrafficMetrics{}, err
	}
	if !ok {
		return CumulativeTrafficMetrics{TrafficStatsMode: proto.TrafficStatsModeClashAPI}, nil
	}
	totals := clashTracker.ObserveCumulative(instanceID, samples)
	return CumulativeTrafficMetrics{
		Supported:         true,
		CoreInstanceID:    instanceID,
		TrafficStatsMode:  proto.TrafficStatsModeClashAPI,
		UserTrafficTotals: totals,
		UserOnlineIPs:     aggregateClashOnlineIPsFromSamples(samples),
	}, nil
}

func (m *SingboxManager) hasActiveConfig() bool {
	hash, _ := m.engine.StateSnapshot()
	return hash != ""
}

func (m *SingboxManager) supportsClashTraffic() bool {
	return supportsClashConnectionsClient(m.statsClient)
}

func supportsClashConnectionsClient(client SingboxStatsClient) bool {
	_, ok := client.(SingboxClashConnectionsClient)
	return ok
}

func resolveSingboxTrafficStatsMode(apiCfg singboxAPIConfig, tags SingboxBuildTags, hasConfig, clashCapable bool) string {
	if hasConfig {
		if isSingboxV2RayStatsActive(apiCfg, tags) {
			return proto.TrafficStatsModeV2RayAPI
		}
		if clashCapable && isSingboxClashTrafficStatsActive(apiCfg, tags) {
			return proto.TrafficStatsModeClashAPI
		}
		return proto.TrafficStatsModeUnavailable
	}
	if tags.Known {
		if tags.HasV2RayAPI {
			return proto.TrafficStatsModeV2RayAPI
		}
		if clashCapable && tags.HasClashAPI {
			return proto.TrafficStatsModeClashAPI
		}
		return proto.TrafficStatsModeUnavailable
	}
	if clashCapable {
		return proto.TrafficStatsModeClashAPI
	}
	return proto.TrafficStatsModeUnavailable
}

func isSingboxClashTrafficStatsActive(apiCfg singboxAPIConfig, tags SingboxBuildTags) bool {
	if apiCfg.clashController == "" {
		return false
	}
	if tags.Known && !tags.HasClashAPI {
		return false
	}
	return true
}

func isSingboxV2RayStatsActive(apiCfg singboxAPIConfig, tags SingboxBuildTags) bool {
	if apiCfg.v2rayListen == "" || !apiCfg.v2rayStatsOn {
		return false
	}
	if tags.Known && !tags.HasV2RayAPI {
		return false
	}
	return true
}

func (m *SingboxManager) collectOnlineIPsBestEffort(
	ctx context.Context,
	client SingboxStatsClient,
	apiCfg singboxAPIConfig,
	tags SingboxBuildTags,
) ([]proto.UserOnlineIP, error) {
	if client == nil || apiCfg.clashController == "" {
		return nil, nil
	}
	if tags.Known && !tags.HasClashAPI {
		return nil, nil
	}
	onlineIPs, err := client.QueryUserOnlineIPs(ctx, apiCfg.clashController, apiCfg.clashSecret)
	return onlineIPs, err
}

func (m *SingboxManager) isRunningOnce(ctx context.Context) bool {
	running, err := m.runner.IsRunning(ctx)
	return err == nil && running
}

func (m *SingboxManager) syncMetricsInstance(ctx context.Context, tracker *TrafficDeltaTracker, clashTracker *clashConnectionTrafficTracker) {
	curID, ierr := m.InstanceID(ctx)
	if ierr != nil || curID == "" {
		return
	}
	m.telemetryMu.Lock()
	defer m.telemetryMu.Unlock()
	if m.lastMetricsInstance != "" && curID != m.lastMetricsInstance {
		if tracker != nil {
			tracker.Reset()
		}
		if clashTracker != nil {
			clashTracker.Reset()
		}
	} else if clashTracker != nil {
		clashTracker.SyncInstance(curID)
	}
	m.lastMetricsInstance = curID
}

func (m *SingboxManager) enrichConfigCheckError(ctx context.Context, rawConfig []byte, err error) string {
	msg := SanitizeError(err)
	tags := m.inspectBuildTags(ctx)
	if !tags.Known {
		return msg
	}
	_, apiCfg, perr := parseSingboxConfigMetadataAndAPIs(rawConfig)
	if perr != nil {
		return msg
	}
	if apiCfg.v2rayListen != "" && !tags.HasV2RayAPI {
		return SanitizeText(msg+" (sing-box binary lacks with_v2ray_api build tag)", 200)
	}
	if apiCfg.clashController != "" && !tags.HasClashAPI {
		return SanitizeText(msg+" (sing-box binary lacks with_clash_api build tag)", 200)
	}
	return msg
}

func validateCoreJSONBytes(rawConfig []byte, errSentinel error) (string, error) {
	actualHash, err := validateCoreValidateBytesWithLimit(rawConfig, proto.MaxCoreConfigBodyBytes, errSentinel)
	if err != nil {
		return "", err
	}
	var top map[string]any
	if err := json.Unmarshal(rawConfig, &top); err != nil || top == nil {
		return "", fmt.Errorf("%w: config must be a JSON object", errSentinel)
	}
	return actualHash, nil
}

func validateCoreApplyJSONAndHash(rawConfig []byte, expectedHash string, errSentinel error) (string, error) {
	actualHash, err := validateCoreApplyBytesAndHashWithLimit(rawConfig, expectedHash, proto.MaxCoreConfigBodyBytes, errSentinel)
	if err != nil {
		return "", err
	}
	var top map[string]any
	if err := json.Unmarshal(rawConfig, &top); err != nil || top == nil {
		return "", fmt.Errorf("%w: config must be a JSON object", errSentinel)
	}
	return actualHash, nil
}

func parseSingboxConfigMetadata(raw []byte) ([]string, error) {
	var parsed struct {
		Inbounds []struct {
			Tag string `json:"tag"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
	}
	seen := make(map[string]struct{}, len(parsed.Inbounds))
	inbounds := make([]string, 0, len(parsed.Inbounds))
	for _, inb := range parsed.Inbounds {
		tag := strings.TrimSpace(inb.Tag)
		if tag == "" {
			continue
		}
		if _, dup := seen[tag]; !dup {
			seen[tag] = struct{}{}
			inbounds = append(inbounds, tag)
		}
	}
	return inbounds, nil
}
