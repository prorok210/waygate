package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

var (
	// ErrInvalidHAProxyConfig indicates malformed or empty HAProxy config input or SHA-256 mismatch.
	ErrInvalidHAProxyConfig = errors.New("agent: invalid haproxy config")
)

// HAProxyRunner abstracts native haproxy binary validation and systemd lifecycle operations.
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
	configPath          string
	lastGoodPath        string
	tempBaseDir         string
	dirPerm             os.FileMode
	filePerm            os.FileMode
	lastGoodFilePerm    os.FileMode
	runner              HAProxyRunner
	healthCheckAttempts int
	healthCheckInterval time.Duration
	rollbackTimeout     time.Duration

	applyMu sync.RWMutex
	state   coreStateStore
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

	attempts := cfg.HealthCheckAttempts
	if attempts <= 0 {
		attempts = defaultHealthCheckAttempts
	}
	interval := cfg.HealthCheckInterval
	if interval <= 0 {
		interval = defaultHealthCheckInterval
	}
	rollbackTimeout := cfg.RollbackTimeout
	if rollbackTimeout <= 0 {
		rollbackTimeout = defaultRollbackTimeout
	}

	m := &HAProxyManager{
		configPath:          cleanConfigPath,
		lastGoodPath:        cleanLastGoodPath,
		tempBaseDir:         cfg.TempBaseDir,
		dirPerm:             dirMode,
		filePerm:            fileMode,
		lastGoodFilePerm:    fileMode,
		runner:              cfg.Runner,
		healthCheckAttempts: attempts,
		healthCheckInterval: interval,
		rollbackTimeout:     rollbackTimeout,
	}
	if err := m.loadPreexistingConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *HAProxyManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	inbounds := parseHAProxyConfigMetadata(data)
	m.state.set(sha256Hex(data), inbounds)
	if _, lerr := os.Lstat(m.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
		return writeFileAtomicWithMode(m.lastGoodPath, data, m.dirPerm, m.lastGoodFilePerm)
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

// InstanceID queries the underlying HAProxyRunner for the active systemd invocation identity.
func (m *HAProxyManager) InstanceID(ctx context.Context) (string, error) {
	inspector, ok := m.runner.(InstanceInspector)
	if !ok {
		return "", nil
	}
	return inspector.InstanceID(ctx)
}

// Status returns the current active config hash, frontend/listen tags, capabilities,
// `haproxy -v` version, supervised running status, and process InstanceID.
func (m *HAProxyManager) Status(ctx context.Context) proto.CoreStatus {
	hash, inbounds := m.state.snapshot()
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
	if err := checkTargetCoreType(req.CoreType, CoreTypeHAProxy); err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := validateCoreValidateBytes(rawConfig, ErrInvalidHAProxyConfig)
	if err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}

	ver, _ := m.runner.Version(ctx)
	if terr := m.validateCandidateBytes(ctx, rawConfig); terr != nil {
		return proto.ValidateCoreConfigResponse{
			Valid:       false,
			CoreType:    CoreTypeHAProxy,
			CoreVersion: ver,
			ConfigHash:  actualHash,
			Error:       SanitizeError(terr),
		}, nil
	}
	return proto.ValidateCoreConfigResponse{
		Valid:       true,
		CoreType:    CoreTypeHAProxy,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}, nil
}

func (m *HAProxyManager) validateCandidateBytes(ctx context.Context, rawConfig []byte) error {
	tmpDir, tmpPath, err := writeCandidateTempFile0600(m.tempBaseDir, "waygate-haproxy-validate-", "haproxy.cfg", rawConfig)
	if err != nil {
		return err
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()
	return m.runner.TestConfig(ctx, tmpPath)
}

// GetConfig safely reads the active HAProxy configuration (refusing symlinks) along with SHA-256 and frontend/listen metadata.
func (m *HAProxyManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	m.applyMu.RLock()
	defer m.applyMu.RUnlock()

	ver, _ := m.runner.Version(ctx)
	running, _ := m.runner.IsRunning(ctx)
	lastGoodHash := readHashNoSymlinkIfExists(m.lastGoodPath, m.filePerm)

	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return proto.GetCoreConfigResponse{
				CoreType:       CoreTypeHAProxy,
				CoreVersion:    ver,
				CoreRunning:    running,
				ActiveInbounds: []string{},
				LastGoodHash:   lastGoodHash,
			}, nil
		}
		return proto.GetCoreConfigResponse{}, err
	}

	inbounds := parseHAProxyConfigMetadata(data)
	return proto.GetCoreConfigResponse{
		CoreType:       CoreTypeHAProxy,
		CoreVersion:    ver,
		CoreRunning:    running,
		Config:         string(data),
		ConfigHash:     sha256Hex(data),
		ActiveInbounds: inbounds,
		LastGoodHash:   lastGoodHash,
	}, nil
}

// ApplyConfig validates the candidate via `haproxy -c -f <tmp>`, refuses symlinks,
// backs up any existing active config to last-good.cfg, atomically writes the active
// config with 0600 permissions, gracefully reloads (when active) or restarts the process,
// verifies running health, and immediately rolls back to last-good.cfg on failure.
func (m *HAProxyManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, CoreTypeHAProxy); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := validateCoreApplyBytesAndHash(rawConfig, req.ExpectedHash, ErrInvalidHAProxyConfig)
	if err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if err := ensureManagerDirs(m.configPath, m.lastGoodPath, m.dirPerm); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	prevHash, prevInbounds := m.state.snapshot()
	if req.NoRestart {
		if resp, failed := m.checkNoRestartRunning(ctx, prevHash); failed {
			return resp, nil
		}
	}

	return m.executeApplySwap(ctx, rawConfig, actualHash, prevHash, prevInbounds, req.NoRestart)
}

func (m *HAProxyManager) executeApplySwap(
	ctx context.Context,
	rawConfig []byte,
	actualHash, prevHash string,
	prevInbounds []string,
	noRestart bool,
) (proto.ApplyCoreConfigResponse, error) {
	// Step 1: dry-run validate candidate in a 0600 temp file before touching active config.
	if err := m.validateCandidateBytes(ctx, rawConfig); err != nil {
		if errors.Is(err, ErrSymlink) || errors.Is(err, ErrInsecurePermissions) || errors.Is(err, ErrInvalidPath) {
			return proto.ApplyCoreConfigResponse{}, err
		}
		ver, _ := m.runner.Version(ctx)
		return proto.ApplyCoreConfigResponse{
			Applied:     false,
			CoreType:    CoreTypeHAProxy,
			CoreVersion: ver,
			ConfigHash:  prevHash,
			RolledBack:  false,
			Error:       SanitizeError(err),
		}, nil
	}

	// Step 2: back up existing config to last-good.cfg before swapping.
	if err := m.backupExistingToLastGood(); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	// Step 3: atomically write active config with 0600 permissions.
	if err := writeFileAtomicWithMode(m.configPath, rawConfig, m.dirPerm, m.filePerm); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	// Step 4: gracefully reload when active (else restart) and verify health.
	if !noRestart {
		if resp, failed := m.reloadAndVerifyOrRollback(ctx, prevHash, prevInbounds); failed {
			return resp, nil
		}
	}

	// Step 5: update last-good snapshot and tracked state.
	return m.finalizeAppliedConfig(ctx, rawConfig, actualHash), nil
}

func (m *HAProxyManager) checkNoRestartRunning(ctx context.Context, prevHash string) (proto.ApplyCoreConfigResponse, bool) {
	running, rerr := m.runner.IsRunning(ctx)
	if rerr == nil && running {
		return proto.ApplyCoreConfigResponse{}, false
	}
	ver, _ := m.runner.Version(ctx)
	msg := "no_restart apply refused: haproxy is not running"
	if rerr != nil {
		msg = SanitizeText(msg+": "+SanitizeError(rerr), 200)
	}
	return proto.ApplyCoreConfigResponse{
		Applied:     false,
		CoreType:    CoreTypeHAProxy,
		CoreVersion: ver,
		ConfigHash:  prevHash,
		RolledBack:  false,
		Error:       msg,
	}, true
}

func (m *HAProxyManager) backupExistingToLastGood() error {
	existing, rerr := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			return nil
		}
		return rerr
	}
	return writeFileAtomicWithMode(m.lastGoodPath, existing, m.dirPerm, m.lastGoodFilePerm)
}

func (m *HAProxyManager) reloadAndVerifyOrRollback(ctx context.Context, prevHash string, prevInbounds []string) (proto.ApplyCoreConfigResponse, bool) {
	_, applyErr := m.reloadOrRestart(ctx)
	if applyErr == nil {
		applyErr = m.verifyRunning(ctx)
	}
	if applyErr == nil {
		return proto.ApplyCoreConfigResponse{}, false
	}

	rolledBack, rbHash, rbErr := m.rollback(ctx, prevHash, prevInbounds)
	verCtx, verCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	ver, _ := m.runner.Version(verCtx)
	verCancel()
	msg := "apply failed: " + SanitizeError(applyErr)
	if rbErr != nil {
		msg = SanitizeText(msg+"; rollback failed: "+SanitizeError(rbErr), 200)
	}
	return proto.ApplyCoreConfigResponse{
		Applied:     false,
		CoreType:    CoreTypeHAProxy,
		CoreVersion: ver,
		ConfigHash:  rbHash,
		RolledBack:  rolledBack,
		Error:       msg,
	}, true
}

func (m *HAProxyManager) finalizeAppliedConfig(ctx context.Context, rawConfig []byte, actualHash string) proto.ApplyCoreConfigResponse {
	err := writeFileAtomicWithMode(m.lastGoodPath, rawConfig, m.dirPerm, m.lastGoodFilePerm)
	m.state.set(actualHash, parseHAProxyConfigMetadata(rawConfig))
	ver, _ := m.runner.Version(ctx)
	resp := proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    CoreTypeHAProxy,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}
	if err != nil {
		resp.Error = "applied config but failed to update last-good snapshot"
	}
	return resp
}

// Restart restarts HAProxy (or gracefully reloads when req.GracefulReload is true and HAProxy is active),
// verifies running health, and refreshes active config metadata from disk.
func (m *HAProxyManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	var (
		reloaded bool
		opErr    error
	)
	if req.GracefulReload {
		reloaded, opErr = m.reloadOrRestart(ctx)
	} else {
		opErr = m.runner.Restart(ctx)
	}
	if opErr != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    CoreTypeHAProxy,
			CoreVersion: ver,
			Error:       SanitizeError(opErr),
		}, nil
	}
	if err := m.verifyRunning(ctx); err != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    CoreTypeHAProxy,
			CoreVersion: ver,
			Error:       SanitizeError(err),
		}, nil
	}

	ver, _ := m.runner.Version(ctx)
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.state.set("", nil)
			return proto.RestartCoreResponse{
				Restarted:   true,
				CoreType:    CoreTypeHAProxy,
				CoreVersion: ver,
				Reloaded:    reloaded,
			}, nil
		}
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    CoreTypeHAProxy,
			CoreVersion: ver,
			Error:       "haproxy restarted but failed to reload config state: " + SanitizeError(err),
		}, nil
	}
	m.state.set(sha256Hex(data), parseHAProxyConfigMetadata(data))
	return proto.RestartCoreResponse{
		Restarted:   true,
		CoreType:    CoreTypeHAProxy,
		CoreVersion: ver,
		Reloaded:    reloaded,
	}, nil
}

// Reload gracefully reloads HAProxy when active, or restarts it if inactive.
func (m *HAProxyManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	return m.Restart(ctx, proto.RestartCoreRequest{GracefulReload: true})
}

// Stop stops the managed HAProxy systemd unit serialized against config/restart locks.
func (m *HAProxyManager) Stop(ctx context.Context) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	stopper, ok := m.runner.(ServiceStopper)
	if !ok {
		return fmt.Errorf("%w: haproxy runner does not support stop", ErrUnsupportedCoreOperation)
	}
	return stopper.Stop(ctx)
}

func (m *HAProxyManager) reloadOrRestart(ctx context.Context) (bool, error) {
	active, err := m.runner.IsRunning(ctx)
	if err == nil && active {
		return true, m.runner.Reload(ctx)
	}
	return false, m.runner.Restart(ctx)
}

func (m *HAProxyManager) rollback(ctx context.Context, prevHash string, prevInbounds []string) (bool, string, error) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.rollbackTimeout)
	defer cancel()

	lastGoodData, err := readFileNoSymlinkWithMaxPerm(m.lastGoodPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		return false, prevHash, fmt.Errorf("read last-good config: %w", err)
	}
	if err := writeFileAtomicWithMode(m.configPath, lastGoodData, m.dirPerm, m.filePerm); err != nil {
		return false, prevHash, fmt.Errorf("restore active config: %w", err)
	}
	if _, err := m.reloadOrRestart(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("reload/restart after restore: %w", err)
	}
	if err := m.verifyRunning(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("health check after restore: %w", err)
	}

	rbHash := sha256Hex(lastGoodData)
	rbInbounds := parseHAProxyConfigMetadata(lastGoodData)
	if len(rbInbounds) == 0 && len(prevInbounds) > 0 {
		rbInbounds = prevInbounds
	}
	m.state.set(rbHash, rbInbounds)
	return true, rbHash, nil
}

func (m *HAProxyManager) verifyRunning(ctx context.Context) error {
	return verifyServiceWithRetries(
		ctx,
		m.healthCheckAttempts,
		m.healthCheckInterval,
		defaultReadinessTimeout,
		false,
		func(verifyCtx context.Context) error {
			running, err := m.runner.IsRunning(verifyCtx)
			if err != nil {
				return err
			}
			if !running {
				return errors.New("haproxy process is not running")
			}
			return nil
		},
	)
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
