package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

var (
	// ErrInvalidHAProxyConfig indicates malformed or empty HAProxy config input or SHA-256 mismatch.
	ErrInvalidHAProxyConfig = errors.New("agent: invalid haproxy config")
)

// HAProxyRunner abstracts native haproxy binary validation and supervised process lifecycle operations.
type HAProxyRunner interface {
	TestConfig(ctx context.Context, configPath string) error
	Reload(ctx context.Context) error
	Restart(ctx context.Context) error
	IsRunning(ctx context.Context) (bool, error)
	Version(ctx context.Context) (string, error)
}

// ExecHAProxyRunnerConfig configures the embedded-supervisor HAProxyRunner implementation.
type ExecHAProxyRunnerConfig struct {
	HAProxyBin     string
	ConfigPath     string
	WorkDir        string
	Supervisor     *ProcessSupervisor
	CommandTimeout time.Duration
}

// ExecHAProxyRunner executes native haproxy validation/version commands and delegates
// process lifecycle operations to the shared ProcessSupervisor.
type ExecHAProxyRunner struct {
	haproxyBin     string
	configPath     string
	workDir        string
	supervisor     *ProcessSupervisor
	commandTimeout time.Duration
	versionCache   binaryVersionCache
}

// NewExecHAProxyRunner validates cfg and constructs an ExecHAProxyRunner.
func NewExecHAProxyRunner(cfg ExecHAProxyRunnerConfig) (*ExecHAProxyRunner, error) {
	if strings.TrimSpace(cfg.HAProxyBin) == "" {
		cfg.HAProxyBin = "haproxy"
	}
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = defaultExecTimeout
	}

	if err := validateExecutableToken(cfg.HAProxyBin); err != nil {
		return nil, fmt.Errorf("%w: haproxy binary: %w", ErrInvalidRunnerConfig, err)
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

	return &ExecHAProxyRunner{
		haproxyBin:     cfg.HAProxyBin,
		configPath:     cleanCfg,
		workDir:        cleanWorkDir,
		supervisor:     cfg.Supervisor,
		commandTimeout: cfg.CommandTimeout,
	}, nil
}

func (r *ExecHAProxyRunner) processSpec() (CoreProcessSpec, bool) {
	if strings.TrimSpace(r.configPath) == "" {
		return CoreProcessSpec{}, false
	}
	return CoreProcessSpec{
		CoreType:       CoreTypeHAProxy,
		BinaryPath:     r.haproxyBin,
		Args:           []string{"-W", "-f", r.configPath},
		ConfigPath:     r.configPath,
		WorkDir:        r.workDir,
		ReloadSignal:   syscall.SIGUSR2,
		StopMasterOnly: true,
	}, true
}

// TestConfig validates an HAProxy configuration file using `haproxy -c -f <configPath>`.
func (r *ExecHAProxyRunner) TestConfig(ctx context.Context, configPath string) error {
	clean, err := validateFilePath(configPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlinkPath(clean, false); err != nil {
		return err
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.haproxyBin, "-c", "-f", clean)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("haproxy config check failed: %s", msg)
		}
		return fmt.Errorf("haproxy config check failed: %w", err)
	}
	return nil
}

// Reload gracefully reloads the supervised HAProxy master process via SIGUSR2.
func (r *ExecHAProxyRunner) Reload(ctx context.Context) error {
	if r.supervisor == nil {
		return fmt.Errorf("%w: haproxy supervisor is not configured", ErrCoreUnavailable)
	}
	return r.supervisor.Reload(ctx, CoreTypeHAProxy)
}

// Restart restarts the supervised HAProxy master-worker process cleanly.
func (r *ExecHAProxyRunner) Restart(ctx context.Context) error {
	if r.supervisor == nil {
		return fmt.Errorf("%w: haproxy supervisor is not configured", ErrCoreUnavailable)
	}
	spec, ok := r.processSpec()
	if !ok {
		return fmt.Errorf("%w: haproxy config path is not configured", ErrInvalidRunnerConfig)
	}
	return r.supervisor.Restart(ctx, spec)
}

// Stop stops the supervised HAProxy process and cancels any pending crash backoff.
func (r *ExecHAProxyRunner) Stop(ctx context.Context) error {
	if r.supervisor == nil {
		return nil
	}
	return r.supervisor.StopCore(ctx, CoreTypeHAProxy)
}

// BinaryPath returns the configured haproxy executable path or token.
func (r *ExecHAProxyRunner) BinaryPath() string {
	return r.haproxyBin
}

// IsRunning checks whether the supervised HAProxy process is alive.
func (r *ExecHAProxyRunner) IsRunning(_ context.Context) (bool, error) {
	if r.supervisor == nil {
		return false, nil
	}
	return r.supervisor.IsRunning(CoreTypeHAProxy), nil
}

// Version parses the installed HAProxy version via `haproxy -v`, caching the
// subprocess output by resolved binary (canonical path, mtime, size).
func (r *ExecHAProxyRunner) Version(ctx context.Context) (string, error) {
	resolved, id, statOK := statBinaryIdentity(r.haproxyBin, nil)
	if statOK {
		if cached, ok := r.versionCache.Lookup(resolved, id); ok {
			return parseHAProxyVersionOutput(cached), nil
		}
	}
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.haproxyBin, "-v")
	if err != nil {
		return "", fmt.Errorf("haproxy version failed: %w", err)
	}
	if statOK {
		r.versionCache.Store(resolved, id, out)
	}
	return parseHAProxyVersionOutput(out), nil
}

// InstanceID returns the unique runtime instance identity for the running HAProxy process.
func (r *ExecHAProxyRunner) InstanceID(_ context.Context) (string, error) {
	if r.supervisor == nil {
		return "", nil
	}
	return r.supervisor.InstanceID(CoreTypeHAProxy), nil
}

func parseHAProxyVersionOutput(out string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) >= 3 && (strings.EqualFold(fields[0], "haproxy") || strings.EqualFold(fields[0], "ha-proxy")) && strings.EqualFold(fields[1], "version") {
		return SanitizeText(fields[2], 64)
	}
	return SanitizeText(firstLine, 64)
}

// HAProxyManagerConfig configures HAProxyManager.
type HAProxyManagerConfig struct {
	ConfigPath          string
	LastGoodPath        string
	TempBaseDir         string
	Runner              HAProxyRunner
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	RollbackTimeout     time.Duration
}

// HAProxyManager handles fail-closed validation, atomic 0600 config writes,
// graceful reload/restart, and automatic rollback to last-good.cfg for HAProxy nodes.
type HAProxyManager struct {
	engine *GenericCoreManager
	runner HAProxyRunner
}

var _ CoreManager = (*HAProxyManager)(nil)

// NewHAProxyManager validates cfg, checks parent directories for symlinks and safe
// permissions (max 0700), and loads any pre-existing haproxy.cfg metadata.
func NewHAProxyManager(cfg HAProxyManagerConfig) (*HAProxyManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	configPath := cfg.ConfigPath
	if strings.TrimSpace(configPath) == "" {
		configPath = "/var/lib/waygate-agent/runtime/haproxy/haproxy.cfg"
	}
	cleanConfigPath, cleanLastGoodPath, err := resolveManagerPaths(configPath, cfg.LastGoodPath, "last-good.cfg")
	if err != nil {
		return nil, err
	}
	if err := ensureManagerDirs(cleanConfigPath, cleanLastGoodPath, dirMode); err != nil {
		return nil, err
	}

	engine, err := NewGenericCoreManager(GenericCoreConfig{
		ConfigPath:          cleanConfigPath,
		LastGoodPath:        cleanLastGoodPath,
		TempBaseDir:         cfg.TempBaseDir,
		DirPerm:             dirMode,
		FilePerm:            fileMode,
		LastGoodFilePerm:    fileMode,
		Runner:              cfg.Runner,
		HealthCheckAttempts: cfg.HealthCheckAttempts,
		HealthCheckInterval: cfg.HealthCheckInterval,
		RollbackTimeout:     cfg.RollbackTimeout,
		Hooks: GenericCoreHooks{
			CoreType:             CoreTypeHAProxy,
			DisplayName:          CoreTypeHAProxy,
			InvalidConfigErr:     ErrInvalidHAProxyConfig,
			ValidateTempPrefix:   "waygate-haproxy-validate-",
			ValidateTempFilename: "haproxy.cfg",
			ReloadOnApply:        true,
			AllowGracefulReload:  true,
			EnsureDirsOnApply:    true,
			ParseInbounds: func(raw []byte) ([]string, error) {
				return parseHAProxyConfigMetadata(raw), nil
			},
		},
	})
	if err != nil {
		return nil, err
	}

	m := &HAProxyManager{
		engine: engine,
		runner: cfg.Runner,
	}
	if err := m.loadPreexistingConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *HAProxyManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.engine.configPath, proto.MaxCoreConfigBodyBytes, m.engine.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	inbounds := parseHAProxyConfigMetadata(data)
	m.engine.SetState(sha256Hex(data), inbounds)
	if _, lerr := os.Lstat(m.engine.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
		return writeFileAtomicWithMode(m.engine.lastGoodPath, data, m.engine.dirPerm, m.engine.lastGoodFilePerm)
	}
	return nil
}

// CoreType returns "haproxy".
func (m *HAProxyManager) CoreType() string {
	return CoreTypeHAProxy
}

// Capabilities returns the runtime capabilities supported by HAProxyManager.
func (m *HAProxyManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{
		SupportsClientTermination: false,
		SupportsL4Passthrough:     true,
		SupportsLiveUserSync:      false,
		SupportsTrafficStats:      false,
		SupportsGracefulReload:    true,
		SupportsRawConfig:         true,
		SupportsTemplateMode:      true,
	}
}

// InstanceID queries the underlying HAProxyRunner for the active supervised process invocation identity.
func (m *HAProxyManager) InstanceID(ctx context.Context) (string, error) {
	return m.engine.InstanceID(ctx)
}

// Status returns the current active config hash, frontend/listen tags, capabilities,
// `haproxy -v` version, supervised running status, and process InstanceID.
func (m *HAProxyManager) Status(ctx context.Context) proto.CoreStatus {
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
		CoreType:         CoreTypeHAProxy,
		CoreVersion:      ver,
		CoreRunning:      running,
		ConfigHash:       hash,
		ActiveInbounds:   inbounds,
		Capabilities:     &caps,
		InstanceID:       instID,
		TrafficStatsMode: proto.TrafficStatsModeUnavailable,
	}
}

// ValidateConfig writes a candidate HAProxy config to a 0600 temp file, runs `haproxy -c -f <tmp>`,
// and always removes the temporary file.
func (m *HAProxyManager) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	return m.engine.ValidateConfig(ctx, req)
}

// GetConfig safely reads the active HAProxy configuration (refusing symlinks) along with SHA-256 and frontend/listen metadata.
func (m *HAProxyManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	return m.engine.GetConfig(ctx)
}

// ApplyConfig validates the candidate via `haproxy -c -f <tmp>`, refuses symlinks,
// backs up any existing active config to last-good.cfg, atomically writes the active
// config with 0600 permissions, gracefully reloads (when active) or restarts the process,
// verifies running health, and immediately rolls back to last-good.cfg on failure.
func (m *HAProxyManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	return m.engine.ApplyConfig(ctx, req)
}

// Restart restarts HAProxy (or gracefully reloads when req.GracefulReload is true and HAProxy is active),
// verifies running health, and refreshes active config metadata from disk.
func (m *HAProxyManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	return m.engine.Restart(ctx, req)
}

// Reload gracefully reloads HAProxy when active, or restarts it if inactive.
func (m *HAProxyManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	return m.engine.Reload(ctx)
}

// Stop stops the managed HAProxy process serialized against config/restart locks.
func (m *HAProxyManager) Stop(ctx context.Context) error {
	return m.engine.Stop(ctx)
}

func parseHAProxyConfigMetadata(raw []byte) []string {
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line, _, _ := strings.Cut(rawLine, "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kw := strings.ToLower(fields[0])
		if kw != "frontend" && kw != "listen" {
			continue
		}
		name := strings.TrimSpace(fields[1])
		if name == "" {
			continue
		}
		if _, dup := seen[name]; !dup {
			seen[name] = struct{}{}
			names = append(names, name)
		}
	}
	return names
}
