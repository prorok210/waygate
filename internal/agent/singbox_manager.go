package agent

import (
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

var (
	// ErrInvalidSingboxConfig indicates malformed or empty sing-box JSON config or SHA-256 mismatch.
	ErrInvalidSingboxConfig = errors.New("agent: invalid singbox config")
)

// SingboxRunner abstracts native sing-box binary validation and systemd lifecycle operations.
type SingboxRunner interface {
	TestConfig(ctx context.Context, configPath string) error
	Reload(ctx context.Context) error
	Restart(ctx context.Context) error
	IsRunning(ctx context.Context) (bool, error)
	Version(ctx context.Context) (string, error)
}

// ExecSingboxRunnerConfig configures the real exec/systemd SingboxRunner implementation.
type ExecSingboxRunnerConfig struct {
	SingboxBin     string
	CoresDir       string
	SystemctlBin   string
	ServiceName    string
	CommandTimeout time.Duration
}

// ExecSingboxRunner executes native sing-box validation/version commands and manages the systemd unit.
type ExecSingboxRunner struct {
	singboxBin     string
	coresDir       string
	systemctlBin   string
	serviceName    string
	commandTimeout time.Duration
}

// NewExecSingboxRunner validates cfg and constructs an ExecSingboxRunner.
func NewExecSingboxRunner(cfg ExecSingboxRunnerConfig) (*ExecSingboxRunner, error) {
	if strings.TrimSpace(cfg.SingboxBin) == "" {
		cfg.SingboxBin = "sing-box"
	}
	if strings.TrimSpace(cfg.SystemctlBin) == "" {
		cfg.SystemctlBin = "systemctl"
	}
	if strings.TrimSpace(cfg.ServiceName) == "" {
		cfg.ServiceName = "sing-box"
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
	if err := validateExecutableToken(cfg.SystemctlBin); err != nil {
		return nil, fmt.Errorf("%w: systemctl binary: %w", ErrInvalidRunnerConfig, err)
	}
	if err := validateServiceName(cfg.ServiceName); err != nil {
		return nil, fmt.Errorf("%w: service name: %w", ErrInvalidRunnerConfig, err)
	}

	return &ExecSingboxRunner{
		singboxBin:     cfg.SingboxBin,
		coresDir:       cleanCoresDir,
		systemctlBin:   cfg.SystemctlBin,
		serviceName:    cfg.ServiceName,
		commandTimeout: cfg.CommandTimeout,
	}, nil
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

// Reload gracefully reloads the configured sing-box systemd service (`systemctl reload <service>`).
func (r *ExecSingboxRunner) Reload(ctx context.Context) error {
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.systemctlBin, "reload", r.serviceName)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("singbox service reload failed: %s", msg)
		}
		return fmt.Errorf("singbox service reload failed: %w", err)
	}
	return nil
}

// Restart restarts the configured sing-box systemd service (`systemctl restart <service>`).
func (r *ExecSingboxRunner) Restart(ctx context.Context) error {
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.systemctlBin, "restart", r.serviceName)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("singbox service restart failed: %s", msg)
		}
		return fmt.Errorf("singbox service restart failed: %w", err)
	}
	return nil
}

// Stop stops the configured sing-box systemd service (`systemctl stop <service>`).
func (r *ExecSingboxRunner) Stop(ctx context.Context) error {
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.systemctlBin, "stop", r.serviceName)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("singbox service stop failed: %s", msg)
		}
		return fmt.Errorf("singbox service stop failed: %w", err)
	}
	return nil
}

// BinaryPath returns the configured or managed sing-box executable path or token.
func (r *ExecSingboxRunner) BinaryPath() string {
	return r.effectiveSingboxBin()
}

// IsRunning checks whether the configured sing-box systemd service is active.
func (r *ExecSingboxRunner) IsRunning(ctx context.Context) (bool, error) {
	return checkSystemdServiceActive(ctx, r.commandTimeout, r.systemctlBin, r.serviceName)
}

// Version parses the installed sing-box version via `sing-box version`.
func (r *ExecSingboxRunner) Version(ctx context.Context) (string, error) {
	out, err := runBoundedCommand(ctx, r.commandTimeout, r.effectiveSingboxBin(), "version")
	if err != nil {
		return "", fmt.Errorf("singbox version failed: %w", err)
	}
	return parseSingboxVersionOutput(out), nil
}

// InstanceID inspects the configured sing-box systemd unit for a unique runtime
// invocation identity (InvocationID, MainPID, ExecMainStartTimestampMonotonic).
func (r *ExecSingboxRunner) InstanceID(ctx context.Context) (string, error) {
	id, err := inspectSystemdInstanceID(ctx, r.commandTimeout, r.systemctlBin, r.serviceName)
	if err != nil {
		return "", fmt.Errorf("singbox %w", err)
	}
	return id, nil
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
	AllowGroupRead      bool
	Runner              SingboxRunner
	ReadinessCheck      func(ctx context.Context) error
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	RollbackTimeout     time.Duration
}

// SingboxManager handles fail-closed validation, atomic 0600/0640 config writes,
// graceful reload/restart, and automatic rollback to last-good.json for sing-box nodes.
type SingboxManager struct {
	configPath          string
	lastGoodPath        string
	tempBaseDir         string
	dirPerm             os.FileMode
	filePerm            os.FileMode
	lastGoodFilePerm    os.FileMode
	runner              SingboxRunner
	readinessCheck      func(ctx context.Context) error
	healthCheckAttempts int
	healthCheckInterval time.Duration
	rollbackTimeout     time.Duration

	applyMu sync.RWMutex
	state   coreStateStore
}

var _ CoreManager = (*SingboxManager)(nil)

// NewSingboxManager validates cfg, checks parent directories for symlinks and safe
// permissions (max 0700 or 0750 when AllowGroupRead), and loads any pre-existing config.json metadata.
func NewSingboxManager(cfg SingboxManagerConfig) (*SingboxManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	configPath := cfg.ConfigPath
	if strings.TrimSpace(configPath) == "" {
		configPath = "/etc/sing-box/config.json"
	}
	cleanConfigPath, cleanLastGoodPath, err := resolveManagerPaths(configPath, cfg.LastGoodPath, "last-good.json")
	if err != nil {
		return nil, err
	}

	dPerm := dirMode
	fPerm := fileMode
	if cfg.AllowGroupRead {
		dPerm = groupReadDirMode
		fPerm = groupReadFileMode
	}
	if err := ensureManagerDirs(cleanConfigPath, cleanLastGoodPath, dPerm); err != nil {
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

	m := &SingboxManager{
		configPath:          cleanConfigPath,
		lastGoodPath:        cleanLastGoodPath,
		tempBaseDir:         cfg.TempBaseDir,
		dirPerm:             dPerm,
		filePerm:            fPerm,
		lastGoodFilePerm:    fileMode,
		runner:              cfg.Runner,
		readinessCheck:      cfg.ReadinessCheck,
		healthCheckAttempts: attempts,
		healthCheckInterval: interval,
		rollbackTimeout:     rollbackTimeout,
	}
	if err := m.loadPreexistingConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *SingboxManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	inbounds, err := parseSingboxConfigMetadata(data)
	if err != nil {
		return err
	}
	m.state.set(sha256Hex(data), inbounds)
	if _, lerr := os.Lstat(m.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
		return writeFileAtomicWithMode(m.lastGoodPath, data, m.dirPerm, m.lastGoodFilePerm)
	}
	return nil
}

// CoreType returns "singbox".
func (m *SingboxManager) CoreType() string {
	return CoreTypeSingbox
}

// Capabilities returns the runtime capabilities supported by SingboxManager.
func (m *SingboxManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{
		SupportsClientTermination: true,
		SupportsL4Passthrough:     false,
		SupportsLiveUserSync:      false,
		SupportsTrafficStats:      false,
		SupportsGracefulReload:    true,
		SupportsRawConfig:         true,
		SupportsTemplateMode:      true,
	}
}

// InstanceID queries the underlying SingboxRunner for the active systemd invocation identity.
func (m *SingboxManager) InstanceID(ctx context.Context) (string, error) {
	inspector, ok := m.runner.(InstanceInspector)
	if !ok {
		return "", nil
	}
	return inspector.InstanceID(ctx)
}

// Status returns the current active config hash, inbound tags, capabilities,
// `sing-box version`, `systemctl is-active` status, and systemd InvocationID/MainPID.
func (m *SingboxManager) Status(ctx context.Context) proto.CoreStatus {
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
		CoreType:       CoreTypeSingbox,
		CoreVersion:    ver,
		CoreRunning:    running,
		ConfigHash:     hash,
		ActiveInbounds: inbounds,
		Capabilities:   &caps,
		InstanceID:     instID,
	}
}

// ValidateConfig validates candidate JSON via a 0600 temp file and `sing-box check -c <tmp>`.
func (m *SingboxManager) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, CoreTypeSingbox); err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := validateCoreJSONBytes(rawConfig, ErrInvalidSingboxConfig)
	if err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}

	ver, _ := m.runner.Version(ctx)
	if terr := m.validateCandidateBytes(ctx, rawConfig); terr != nil {
		return proto.ValidateCoreConfigResponse{
			Valid:       false,
			CoreType:    CoreTypeSingbox,
			CoreVersion: ver,
			ConfigHash:  actualHash,
			Error:       SanitizeError(terr),
		}, nil
	}
	return proto.ValidateCoreConfigResponse{
		Valid:       true,
		CoreType:    CoreTypeSingbox,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}, nil
}

func (m *SingboxManager) validateCandidateBytes(ctx context.Context, rawConfig []byte) error {
	tmpDir, tmpPath, err := writeCandidateTempFile0600(m.tempBaseDir, "waygate-singbox-validate-", "config.json", rawConfig)
	if err != nil {
		return err
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()
	return m.runner.TestConfig(ctx, tmpPath)
}

// GetConfig safely reads the active sing-box JSON configuration (refusing symlinks) along with metadata.
func (m *SingboxManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	m.applyMu.RLock()
	defer m.applyMu.RUnlock()

	ver, _ := m.runner.Version(ctx)
	running, _ := m.runner.IsRunning(ctx)
	lastGoodHash := readHashNoSymlinkIfExists(m.lastGoodPath, m.filePerm)

	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return proto.GetCoreConfigResponse{
				CoreType:       CoreTypeSingbox,
				CoreVersion:    ver,
				CoreRunning:    running,
				ActiveInbounds: []string{},
				LastGoodHash:   lastGoodHash,
			}, nil
		}
		return proto.GetCoreConfigResponse{}, err
	}

	inbounds, err := parseSingboxConfigMetadata(data)
	if err != nil {
		return proto.GetCoreConfigResponse{}, err
	}
	return proto.GetCoreConfigResponse{
		CoreType:       CoreTypeSingbox,
		CoreVersion:    ver,
		CoreRunning:    running,
		Config:         string(data),
		ConfigHash:     sha256Hex(data),
		ActiveInbounds: inbounds,
		LastGoodHash:   lastGoodHash,
	}, nil
}

// ApplyConfig validates candidate JSON via `sing-box check -c <tmp>`, backs up any existing config
// to last-good.json, atomically writes config.json, reloads/restarts sing-box, verifies health,
// and rolls back to last-good.json on failure.
func (m *SingboxManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, CoreTypeSingbox); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := validateCoreApplyJSONAndHash(rawConfig, req.ExpectedHash, ErrInvalidSingboxConfig)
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

func (m *SingboxManager) executeApplySwap(
	ctx context.Context,
	rawConfig []byte,
	actualHash, prevHash string,
	prevInbounds []string,
	noRestart bool,
) (proto.ApplyCoreConfigResponse, error) {
	if err := m.validateCandidateBytes(ctx, rawConfig); err != nil {
		if errors.Is(err, ErrSymlink) || errors.Is(err, ErrInsecurePermissions) || errors.Is(err, ErrInvalidPath) {
			return proto.ApplyCoreConfigResponse{}, err
		}
		ver, _ := m.runner.Version(ctx)
		return proto.ApplyCoreConfigResponse{
			Applied:     false,
			CoreType:    CoreTypeSingbox,
			CoreVersion: ver,
			ConfigHash:  prevHash,
			RolledBack:  false,
			Error:       SanitizeError(err),
		}, nil
	}

	if err := m.backupExistingToLastGood(); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	if err := writeFileAtomicWithMode(m.configPath, rawConfig, m.dirPerm, m.filePerm); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	if !noRestart {
		if resp, failed := m.reloadAndVerifyOrRollback(ctx, prevHash, prevInbounds); failed {
			return resp, nil
		}
	}
	return m.finalizeAppliedConfig(ctx, rawConfig, actualHash), nil
}

func (m *SingboxManager) checkNoRestartRunning(ctx context.Context, prevHash string) (proto.ApplyCoreConfigResponse, bool) {
	running, rerr := m.runner.IsRunning(ctx)
	if rerr == nil && running {
		return proto.ApplyCoreConfigResponse{}, false
	}
	ver, _ := m.runner.Version(ctx)
	msg := "no_restart apply refused: sing-box is not running"
	if rerr != nil {
		msg = SanitizeText(msg+": "+SanitizeError(rerr), 200)
	}
	return proto.ApplyCoreConfigResponse{
		Applied:     false,
		CoreType:    CoreTypeSingbox,
		CoreVersion: ver,
		ConfigHash:  prevHash,
		RolledBack:  false,
		Error:       msg,
	}, true
}

func (m *SingboxManager) backupExistingToLastGood() error {
	existing, rerr := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			return nil
		}
		return rerr
	}
	return writeFileAtomicWithMode(m.lastGoodPath, existing, m.dirPerm, m.lastGoodFilePerm)
}

func (m *SingboxManager) reloadAndVerifyOrRollback(ctx context.Context, prevHash string, prevInbounds []string) (proto.ApplyCoreConfigResponse, bool) {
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
		CoreType:    CoreTypeSingbox,
		CoreVersion: ver,
		ConfigHash:  rbHash,
		RolledBack:  rolledBack,
		Error:       msg,
	}, true
}

func (m *SingboxManager) finalizeAppliedConfig(ctx context.Context, rawConfig []byte, actualHash string) proto.ApplyCoreConfigResponse {
	err := writeFileAtomicWithMode(m.lastGoodPath, rawConfig, m.dirPerm, m.lastGoodFilePerm)
	inbounds, _ := parseSingboxConfigMetadata(rawConfig)
	m.state.set(actualHash, inbounds)
	ver, _ := m.runner.Version(ctx)
	resp := proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    CoreTypeSingbox,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}
	if err != nil {
		resp.Error = "applied config but failed to update last-good snapshot"
	}
	return resp
}

// Restart restarts sing-box (or gracefully reloads when req.GracefulReload is true and sing-box is active).
func (m *SingboxManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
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
			CoreType:    CoreTypeSingbox,
			CoreVersion: ver,
			Error:       SanitizeError(opErr),
		}, nil
	}
	if err := m.verifyRunning(ctx); err != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    CoreTypeSingbox,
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
				CoreType:    CoreTypeSingbox,
				CoreVersion: ver,
				Reloaded:    reloaded,
			}, nil
		}
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    CoreTypeSingbox,
			CoreVersion: ver,
			Error:       "singbox restarted but failed to reload config state: " + SanitizeError(err),
		}, nil
	}
	inbounds, metaErr := parseSingboxConfigMetadata(data)
	if metaErr == nil {
		m.state.set(sha256Hex(data), inbounds)
	}
	return proto.RestartCoreResponse{
		Restarted:   true,
		CoreType:    CoreTypeSingbox,
		CoreVersion: ver,
		Reloaded:    reloaded,
	}, nil
}

// Reload gracefully reloads sing-box when active, or restarts it if inactive.
func (m *SingboxManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	return m.Restart(ctx, proto.RestartCoreRequest{GracefulReload: true})
}

// Stop stops the managed sing-box systemd unit serialized against config/restart locks.
func (m *SingboxManager) Stop(ctx context.Context) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	stopper, ok := m.runner.(ServiceStopper)
	if !ok {
		return fmt.Errorf("%w: singbox runner does not support stop", ErrUnsupportedCoreOperation)
	}
	return stopper.Stop(ctx)
}

func (m *SingboxManager) reloadOrRestart(ctx context.Context) (bool, error) {
	active, err := m.runner.IsRunning(ctx)
	if err == nil && active {
		return true, m.runner.Reload(ctx)
	}
	return false, m.runner.Restart(ctx)
}

func (m *SingboxManager) rollback(ctx context.Context, prevHash string, prevInbounds []string) (bool, string, error) {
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
	rbInbounds, _ := parseSingboxConfigMetadata(lastGoodData)
	if len(rbInbounds) == 0 && len(prevInbounds) > 0 {
		rbInbounds = prevInbounds
	}
	m.state.set(rbHash, rbInbounds)
	return true, rbHash, nil
}

func (m *SingboxManager) verifyRunning(ctx context.Context) error {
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
				return errors.New("sing-box process is not running")
			}
			if m.readinessCheck != nil {
				return m.readinessCheck(verifyCtx)
			}
			return nil
		},
	)
}

func validateCoreJSONBytes(rawConfig []byte, errSentinel error) (string, error) {
	actualHash, err := validateCoreValidateBytes(rawConfig, errSentinel)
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
	actualHash, err := validateCoreApplyBytesAndHash(rawConfig, expectedHash, errSentinel)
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
