package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

// CoreRunner is the minimal process lifecycle interface required by GenericCoreManager.
type CoreRunner interface {
	TestConfig(ctx context.Context, configPath string) error
	Restart(ctx context.Context) error
	IsRunning(ctx context.Context) (bool, error)
	Version(ctx context.Context) (string, error)
}

// ReloadableCoreRunner is implemented by runners supporting signal-based reloads.
type ReloadableCoreRunner interface {
	Reload(ctx context.Context) error
}

// GenericCoreHooks customizes core-specific parsing, readiness, and side-effect hooks
// on top of the shared fail-closed validate/backup/atomic-swap/restart/verify/rollback engine.
type GenericCoreHooks struct {
	CoreType             string
	DisplayName          string
	InvalidConfigErr     error
	ValidateTempPrefix   string
	ValidateTempFilename string
	SwapInConfigDir      bool
	SeedLastGoodOnly     bool
	ReloadOnApply        bool
	AllowGracefulReload  bool
	ReloadUnsupportedMsg string
	EnsureDirsOnApply    bool

	ValidateBytes        func(raw []byte) (string, error)
	ValidateApply        func(raw []byte, expectedHash string) (string, error)
	PreTestValidate      func(raw []byte) error
	PreStartVerify       func(raw []byte) error
	ParseInbounds        func(raw []byte) ([]string, error)
	FormatTestErr        func(ctx context.Context, raw []byte, err error) string
	ReadinessCheck       func(ctx context.Context) error
	ReadinessHasDeadline bool
	OnStateCommitted     func(raw []byte, noRestart bool)
	OnRestartReloaded    func(raw []byte, reloaded bool) error
	OnRestartMissing     func()
	OnRolledBack         func(raw []byte)
	OnStopped            func()
}

// GenericCoreConfig configures GenericCoreManager.
type GenericCoreConfig struct {
	ConfigPath          string
	LastGoodPath        string
	TempBaseDir         string
	DirPerm             os.FileMode
	FilePerm            os.FileMode
	LastGoodFilePerm    os.FileMode
	Runner              CoreRunner
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	ReadinessTimeout    time.Duration
	RollbackTimeout     time.Duration
	Hooks               GenericCoreHooks
}

// GenericCoreManager implements the shared fail-closed config validation, atomic 0600
// disk persistence, supervised restart/reload, readiness verification, and automatic
// rollback to last-good for Xray, sing-box, and HAProxy managers.
type GenericCoreManager struct {
	configPath          string
	lastGoodPath        string
	tempBaseDir         string
	dirPerm             os.FileMode
	filePerm            os.FileMode
	lastGoodFilePerm    os.FileMode
	runner              CoreRunner
	healthCheckAttempts int
	healthCheckInterval time.Duration
	readinessTimeout    time.Duration
	rollbackTimeout     time.Duration
	hooks               GenericCoreHooks

	applyMu sync.RWMutex
	state   coreStateStore
}

// NewGenericCoreManager constructs a GenericCoreManager with normalized defaults.
func NewGenericCoreManager(cfg GenericCoreConfig) (*GenericCoreManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	if cfg.DirPerm == 0 {
		cfg.DirPerm = dirMode
	}
	if cfg.FilePerm == 0 {
		cfg.FilePerm = fileMode
	}
	if cfg.LastGoodFilePerm == 0 {
		cfg.LastGoodFilePerm = cfg.FilePerm
	}
	attempts := cfg.HealthCheckAttempts
	if attempts <= 0 && !cfg.Hooks.ReadinessHasDeadline {
		attempts = defaultHealthCheckAttempts
	}
	interval := cfg.HealthCheckInterval
	if interval <= 0 {
		interval = defaultHealthCheckInterval
	}
	readinessTimeout := cfg.ReadinessTimeout
	if readinessTimeout <= 0 {
		readinessTimeout = defaultReadinessTimeout
	}
	rollbackTimeout := cfg.RollbackTimeout
	if rollbackTimeout <= 0 {
		rollbackTimeout = defaultRollbackTimeout
	}
	if cfg.Hooks.DisplayName == "" {
		cfg.Hooks.DisplayName = cfg.Hooks.CoreType
	}
	return &GenericCoreManager{
		configPath:          cfg.ConfigPath,
		lastGoodPath:        cfg.LastGoodPath,
		tempBaseDir:         cfg.TempBaseDir,
		dirPerm:             cfg.DirPerm,
		filePerm:            cfg.FilePerm,
		lastGoodFilePerm:    cfg.LastGoodFilePerm,
		runner:              cfg.Runner,
		healthCheckAttempts: attempts,
		healthCheckInterval: interval,
		readinessTimeout:    readinessTimeout,
		rollbackTimeout:     rollbackTimeout,
		hooks:               cfg.Hooks,
	}, nil
}

// RLockLifecycle acquires a shared lock over config apply/restart operations.
func (g *GenericCoreManager) RLockLifecycle() func() {
	if g == nil {
		return func() {}
	}
	g.applyMu.RLock()
	return g.applyMu.RUnlock
}

// WithLock executes fn while holding the exclusive apply/restart lifecycle lock.
func (g *GenericCoreManager) WithLock(fn func() error) error {
	g.applyMu.Lock()
	defer g.applyMu.Unlock()
	return fn()
}

// StateSnapshot returns the current tracked config hash and active inbound tags.
func (g *GenericCoreManager) StateSnapshot() (string, []string) {
	return g.state.snapshot()
}

// SetState replaces the tracked config hash and active inbound tags.
func (g *GenericCoreManager) SetState(hash string, inbounds []string) {
	g.state.set(hash, inbounds)
}

// InstanceID queries the underlying runner for the supervised process instance identity.
func (g *GenericCoreManager) InstanceID(ctx context.Context) (string, error) {
	inspector, ok := g.runner.(InstanceInspector)
	if !ok {
		return "", nil
	}
	return inspector.InstanceID(ctx)
}

// ValidateConfig validates candidate bytes in a 0600 temp file using runner.TestConfig.
func (g *GenericCoreManager) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, g.hooks.CoreType); err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := g.validateBytes(rawConfig)
	if err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}

	ver, _ := g.runner.Version(ctx)
	if g.hooks.PreTestValidate != nil {
		if perr := g.hooks.PreTestValidate(rawConfig); perr != nil {
			return proto.ValidateCoreConfigResponse{
				Valid:       false,
				CoreType:    g.hooks.CoreType,
				CoreVersion: ver,
				ConfigHash:  actualHash,
				Error:       SanitizeError(perr),
			}, nil
		}
	}

	if terr := g.validateCandidateBytes(ctx, rawConfig); terr != nil {
		if errors.Is(terr, ErrSymlink) || errors.Is(terr, ErrInsecurePermissions) || errors.Is(terr, ErrInvalidPath) {
			return proto.ValidateCoreConfigResponse{}, terr
		}
		return proto.ValidateCoreConfigResponse{
			Valid:       false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			ConfigHash:  actualHash,
			Error:       g.formatTestError(ctx, rawConfig, terr),
		}, nil
	}
	return proto.ValidateCoreConfigResponse{
		Valid:       true,
		CoreType:    g.hooks.CoreType,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}, nil
}

// GetConfig safely reads the active config from disk (refusing symlinks) with SHA-256 and metadata.
func (g *GenericCoreManager) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	g.applyMu.RLock()
	defer g.applyMu.RUnlock()

	ver, _ := g.runner.Version(ctx)
	running, _ := g.runner.IsRunning(ctx)
	lastGoodHash := readCoreConfigHashNoSymlinkIfExists(g.lastGoodPath, g.filePerm)

	data, err := readFileNoSymlinkWithMaxPerm(g.configPath, proto.MaxCoreConfigBodyBytes, g.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return proto.GetCoreConfigResponse{
				CoreType:       g.hooks.CoreType,
				CoreVersion:    ver,
				CoreRunning:    running,
				ActiveInbounds: []string{},
				LastGoodHash:   lastGoodHash,
			}, nil
		}
		return proto.GetCoreConfigResponse{}, err
	}

	inbounds, perr := g.parseInbounds(data)
	if perr != nil {
		return proto.GetCoreConfigResponse{}, perr
	}
	if inbounds == nil {
		inbounds = []string{}
	}
	return proto.GetCoreConfigResponse{
		CoreType:       g.hooks.CoreType,
		CoreVersion:    ver,
		CoreRunning:    running,
		Config:         string(data),
		ConfigHash:     sha256Hex(data),
		ActiveInbounds: inbounds,
		LastGoodHash:   lastGoodHash,
	}, nil
}

// ApplyConfig validates candidate bytes, backs up last-good, atomically writes the active config,
// restarts/reloads the core, verifies health/readiness, and automatically rolls back on failure.
func (g *GenericCoreManager) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, g.hooks.CoreType); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	rawConfig := []byte(req.Config)
	actualHash, err := g.validateApply(rawConfig, req.ExpectedHash)
	if err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	g.applyMu.Lock()
	defer g.applyMu.Unlock()

	if err := g.checkApplyPaths(); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}

	prevHash, prevInbounds := g.state.snapshot()
	if req.NoRestart {
		if resp, failed := g.checkNoRestartRunning(ctx, prevHash); failed {
			return resp, nil
		}
	}

	return g.executeApplySwap(ctx, rawConfig, actualHash, prevHash, prevInbounds, req.NoRestart)
}

func (g *GenericCoreManager) checkApplyPaths() error {
	if g.hooks.EnsureDirsOnApply {
		return ensureManagerDirs(g.configPath, g.lastGoodPath, g.dirPerm)
	}
	if err := checkNoSymlinkPath(g.configPath, true); err != nil {
		return err
	}
	return checkNoSymlinkPath(g.lastGoodPath, true)
}

func (g *GenericCoreManager) executeApplySwap(
	ctx context.Context,
	rawConfig []byte,
	actualHash, prevHash string,
	prevInbounds []string,
	noRestart bool,
) (proto.ApplyCoreConfigResponse, error) {
	if g.hooks.SwapInConfigDir {
		return g.executeApplySwapInPlace(ctx, rawConfig, actualHash, prevHash, prevInbounds, noRestart)
	}
	if err := g.validateCandidateBytes(ctx, rawConfig); err != nil {
		if errors.Is(err, ErrSymlink) || errors.Is(err, ErrInsecurePermissions) || errors.Is(err, ErrInvalidPath) {
			return proto.ApplyCoreConfigResponse{}, err
		}
		ver, _ := g.runner.Version(ctx)
		return proto.ApplyCoreConfigResponse{
			Applied:     false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			ConfigHash:  prevHash,
			RolledBack:  false,
			Error:       g.formatTestError(ctx, rawConfig, err),
		}, nil
	}
	if err := g.backupLastGoodBeforeSwap(); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	if err := writeFileAtomicWithMode(g.configPath, rawConfig, g.dirPerm, g.filePerm); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	return g.postSwapRestartAndFinalize(ctx, rawConfig, actualHash, prevHash, prevInbounds, noRestart), nil
}

func (g *GenericCoreManager) executeApplySwapInPlace(
	ctx context.Context,
	rawConfig []byte,
	actualHash, prevHash string,
	prevInbounds []string,
	noRestart bool,
) (proto.ApplyCoreConfigResponse, error) {
	tmpPath, err := writeTempFileWithMode(filepath.Dir(g.configPath), filepath.Base(g.configPath), rawConfig, g.dirPerm, g.filePerm)
	if err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := g.runner.TestConfig(ctx, tmpPath); err != nil {
		ver, _ := g.runner.Version(ctx)
		return proto.ApplyCoreConfigResponse{
			Applied:     false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			ConfigHash:  prevHash,
			RolledBack:  false,
			Error:       g.formatTestError(ctx, rawConfig, err),
		}, nil
	}
	if err := g.backupLastGoodBeforeSwap(); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	if err := atomicSwapFile(tmpPath, g.configPath); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	tmpPath = ""
	return g.postSwapRestartAndFinalize(ctx, rawConfig, actualHash, prevHash, prevInbounds, noRestart), nil
}

func (g *GenericCoreManager) postSwapRestartAndFinalize(
	ctx context.Context,
	rawConfig []byte,
	actualHash, prevHash string,
	prevInbounds []string,
	noRestart bool,
) proto.ApplyCoreConfigResponse {
	if !noRestart {
		if resp, failed := g.applyRestartAndVerifyOrRollback(ctx, prevHash, prevInbounds); failed {
			return resp
		}
	}
	return g.finalizeAppliedConfig(ctx, rawConfig, actualHash, noRestart)
}

func (g *GenericCoreManager) checkNoRestartRunning(ctx context.Context, prevHash string) (proto.ApplyCoreConfigResponse, bool) {
	running, rerr := g.runner.IsRunning(ctx)
	if rerr == nil && running {
		return proto.ApplyCoreConfigResponse{}, false
	}
	ver, _ := g.runner.Version(ctx)
	msg := fmt.Sprintf("no_restart apply refused: %s is not running", g.hooks.DisplayName)
	if rerr != nil {
		msg = SanitizeText(msg+": "+SanitizeError(rerr), 200)
	}
	return proto.ApplyCoreConfigResponse{
		Applied:     false,
		CoreType:    g.hooks.CoreType,
		CoreVersion: ver,
		ConfigHash:  prevHash,
		RolledBack:  false,
		Error:       msg,
	}, true
}

func (g *GenericCoreManager) backupLastGoodBeforeSwap() error {
	if g.hooks.SeedLastGoodOnly {
		if _, lerr := os.Lstat(g.lastGoodPath); !errors.Is(lerr, os.ErrNotExist) {
			return nil
		}
	}
	existing, rerr := readFileNoSymlinkWithMaxPerm(g.configPath, proto.MaxCoreConfigBodyBytes, g.filePerm)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			return nil
		}
		return rerr
	}
	return writeFileAtomicWithMode(g.lastGoodPath, existing, g.dirPerm, g.lastGoodFilePerm)
}

func (g *GenericCoreManager) applyRestartAndVerifyOrRollback(ctx context.Context, prevHash string, prevInbounds []string) (proto.ApplyCoreConfigResponse, bool) {
	var applyErr error
	if g.hooks.ReloadOnApply {
		_, applyErr = g.reloadOrRestart(ctx)
	} else {
		applyErr = g.runner.Restart(ctx)
	}
	if applyErr == nil {
		applyErr = g.VerifyRunning(ctx)
	}
	if applyErr == nil {
		return proto.ApplyCoreConfigResponse{}, false
	}

	rolledBack, rbHash, rbErr := g.rollback(ctx, prevHash, prevInbounds)
	verCtx, verCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	ver, _ := g.runner.Version(verCtx)
	verCancel()
	msg := "apply failed: " + SanitizeError(applyErr)
	if rbErr != nil {
		msg = SanitizeText(msg+"; rollback failed: "+SanitizeError(rbErr), 200)
	}
	return proto.ApplyCoreConfigResponse{
		Applied:     false,
		CoreType:    g.hooks.CoreType,
		CoreVersion: ver,
		ConfigHash:  rbHash,
		RolledBack:  rolledBack,
		Error:       msg,
	}, true
}

func (g *GenericCoreManager) finalizeAppliedConfig(ctx context.Context, rawConfig []byte, actualHash string, noRestart bool) proto.ApplyCoreConfigResponse {
	err := writeFileAtomicWithMode(g.lastGoodPath, rawConfig, g.dirPerm, g.lastGoodFilePerm)
	inbounds, _ := g.parseInbounds(rawConfig)
	g.state.set(actualHash, inbounds)
	if g.hooks.OnStateCommitted != nil {
		g.hooks.OnStateCommitted(rawConfig, noRestart)
	}
	ver, _ := g.runner.Version(ctx)
	resp := proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    g.hooks.CoreType,
		CoreVersion: ver,
		ConfigHash:  actualHash,
	}
	if err != nil {
		resp.Error = "applied config but failed to update last-good snapshot"
	}
	return resp
}

func (g *GenericCoreManager) verifyDiskConfigBeforeStart() error {
	if g.hooks.PreStartVerify == nil {
		return nil
	}
	data, err := readFileNoSymlinkWithMaxPerm(g.configPath, proto.DefaultMaxBodyBytes, g.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return g.hooks.PreStartVerify(data)
}

// Restart restarts or reloads the core process, verifies readiness, and syncs tracked disk state.
func (g *GenericCoreManager) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	g.applyMu.Lock()
	defer g.applyMu.Unlock()

	if err := g.verifyDiskConfigBeforeStart(); err != nil {
		ver, _ := g.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			Error:       SanitizeError(err),
		}, nil
	}

	var (
		reloaded bool
		opErr    error
	)
	if req.GracefulReload && g.hooks.AllowGracefulReload {
		reloaded, opErr = g.reloadOrRestart(ctx)
	} else {
		opErr = g.runner.Restart(ctx)
	}
	if opErr != nil {
		ver, _ := g.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			Error:       SanitizeError(opErr),
		}, nil
	}
	if err := g.VerifyRunning(ctx); err != nil {
		ver, _ := g.runner.Version(ctx)
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			Error:       SanitizeError(err),
		}, nil
	}
	return g.reloadDiskStateAfterRestart(ctx, reloaded), nil
}

func (g *GenericCoreManager) reloadDiskStateAfterRestart(ctx context.Context, reloaded bool) proto.RestartCoreResponse {
	ver, _ := g.runner.Version(ctx)
	data, err := readFileNoSymlinkWithMaxPerm(g.configPath, proto.MaxCoreConfigBodyBytes, g.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			g.state.set("", nil)
			if g.hooks.OnRestartMissing != nil {
				g.hooks.OnRestartMissing()
			}
			return proto.RestartCoreResponse{
				Restarted:   true,
				CoreType:    g.hooks.CoreType,
				CoreVersion: ver,
				Reloaded:    reloaded,
			}
		}
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			Error:       fmt.Sprintf("%s restarted but failed to reload config state: %s", g.hooks.CoreType, SanitizeError(err)),
		}
	}

	if g.hooks.OnRestartReloaded != nil {
		if err := g.hooks.OnRestartReloaded(data, reloaded); err != nil {
			return proto.RestartCoreResponse{
				Restarted:   false,
				CoreType:    g.hooks.CoreType,
				CoreVersion: ver,
				Error:       fmt.Sprintf("%s restarted but failed to parse config metadata: %s", g.hooks.CoreType, SanitizeError(err)),
			}
		}
	} else {
		inbounds, perr := g.parseInbounds(data)
		if perr == nil {
			g.state.set(sha256Hex(data), inbounds)
		}
	}
	return proto.RestartCoreResponse{
		Restarted:   true,
		CoreType:    g.hooks.CoreType,
		CoreVersion: ver,
		Reloaded:    reloaded,
	}
}

// Reload reloads the core process when supported, or returns ErrUnsupportedCoreOperation.
func (g *GenericCoreManager) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	if !g.hooks.AllowGracefulReload {
		ver, _ := g.runner.Version(ctx)
		msg := g.hooks.ReloadUnsupportedMsg
		if msg == "" {
			msg = g.hooks.CoreType + " does not support graceful reload"
		}
		return proto.RestartCoreResponse{
			Restarted:   false,
			CoreType:    g.hooks.CoreType,
			CoreVersion: ver,
			Reloaded:    false,
			Error:       msg,
		}, fmt.Errorf("%w: %s", ErrUnsupportedCoreOperation, msg)
	}
	return g.Restart(ctx, proto.RestartCoreRequest{GracefulReload: true})
}

// Stop stops the supervised core process under the exclusive lifecycle lock.
func (g *GenericCoreManager) Stop(ctx context.Context) error {
	g.applyMu.Lock()
	defer g.applyMu.Unlock()

	stopper, ok := g.runner.(ServiceStopper)
	if !ok {
		return fmt.Errorf("%w: %s runner does not support stop", ErrUnsupportedCoreOperation, g.hooks.CoreType)
	}
	if err := stopper.Stop(ctx); err != nil {
		return err
	}
	if g.hooks.OnStopped != nil {
		g.hooks.OnStopped()
	}
	return nil
}

// VerifyRunning verifies that the supervised core process is active (and passes optional readiness checks).
func (g *GenericCoreManager) VerifyRunning(ctx context.Context) error {
	return verifyServiceWithRetries(
		ctx,
		g.healthCheckAttempts,
		g.healthCheckInterval,
		g.readinessTimeout,
		g.hooks.ReadinessHasDeadline,
		func(verifyCtx context.Context) error {
			running, err := g.runner.IsRunning(verifyCtx)
			if err != nil {
				return err
			}
			if !running {
				return fmt.Errorf("%s process is not running", g.hooks.DisplayName)
			}
			if g.hooks.ReadinessCheck != nil {
				return g.hooks.ReadinessCheck(verifyCtx)
			}
			return nil
		},
	)
}

func (g *GenericCoreManager) reloadOrRestart(ctx context.Context) (bool, error) {
	reloader, canReload := g.runner.(ReloadableCoreRunner)
	if canReload {
		active, err := g.runner.IsRunning(ctx)
		if err == nil && active {
			return true, reloader.Reload(ctx)
		}
	}
	return false, g.runner.Restart(ctx)
}

func (g *GenericCoreManager) rollback(ctx context.Context, prevHash string, prevInbounds []string) (bool, string, error) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), g.rollbackTimeout)
	defer cancel()

	lastGoodData, err := readFileNoSymlinkWithMaxPerm(g.lastGoodPath, proto.MaxCoreConfigBodyBytes, g.filePerm)
	if err != nil {
		return false, prevHash, fmt.Errorf("read last-good config: %w", err)
	}
	if g.hooks.PreStartVerify != nil {
		if perr := g.hooks.PreStartVerify(lastGoodData); perr != nil {
			return false, prevHash, fmt.Errorf("verify last-good config: %w", perr)
		}
	}
	if err := writeFileAtomicWithMode(g.configPath, lastGoodData, g.dirPerm, g.filePerm); err != nil {
		return false, prevHash, fmt.Errorf("restore active config: %w", err)
	}
	if g.hooks.ReloadOnApply {
		if _, err := g.reloadOrRestart(rbCtx); err != nil {
			return false, prevHash, fmt.Errorf("reload/restart after restore: %w", err)
		}
	} else if err := g.runner.Restart(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("restart after restore: %w", err)
	}
	if err := g.VerifyRunning(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("health check after restore: %w", err)
	}

	rbHash := sha256Hex(lastGoodData)
	rbInbounds, _ := g.parseInbounds(lastGoodData)
	if len(rbInbounds) == 0 && len(prevInbounds) > 0 {
		rbInbounds = prevInbounds
	}
	g.state.set(rbHash, rbInbounds)
	if g.hooks.OnRolledBack != nil {
		g.hooks.OnRolledBack(lastGoodData)
	}
	return true, rbHash, nil
}

func (g *GenericCoreManager) validateCandidateBytes(ctx context.Context, rawConfig []byte) error {
	tmpDir, tmpPath, err := writeCandidateTempFile0600(g.tempBaseDir, g.hooks.ValidateTempPrefix, g.hooks.ValidateTempFilename, rawConfig)
	if err != nil {
		return err
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()
	return g.runner.TestConfig(ctx, tmpPath)
}

func (g *GenericCoreManager) validateBytes(raw []byte) (string, error) {
	if g.hooks.ValidateBytes != nil {
		return g.hooks.ValidateBytes(raw)
	}
	return validateCoreValidateBytesWithLimit(raw, proto.MaxCoreConfigBodyBytes, g.hooks.InvalidConfigErr)
}

func (g *GenericCoreManager) validateApply(raw []byte, expectedHash string) (string, error) {
	if g.hooks.ValidateApply != nil {
		return g.hooks.ValidateApply(raw, expectedHash)
	}
	return validateCoreApplyBytesAndHashWithLimit(raw, expectedHash, proto.MaxCoreConfigBodyBytes, g.hooks.InvalidConfigErr)
}

func readCoreConfigHashNoSymlinkIfExists(path string, maxPerm os.FileMode) string {
	return readHashNoSymlinkIfExists(path, maxPerm)
}

func validateCoreValidateBytesWithLimit(rawConfig []byte, maxBytes int64, invalidSentinel error) (string, error) {
	if len(trimASCIIWhitespace(rawConfig)) == 0 {
		return "", fmt.Errorf("%w: config is required", invalidSentinel)
	}
	if int64(len(rawConfig)) > maxBytes {
		return "", fmt.Errorf("%w: config exceeds size limit", invalidSentinel)
	}
	return sha256Hex(rawConfig), nil
}

func validateCoreApplyBytesAndHashWithLimit(rawConfig []byte, expectedHashRaw string, maxBytes int64, invalidSentinel error) (string, error) {
	actualHash, err := validateCoreValidateBytesWithLimit(rawConfig, maxBytes, invalidSentinel)
	if err != nil {
		return "", err
	}
	expectedHash, err := normalizeSHA256Hex(expectedHashRaw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", invalidSentinel, err)
	}
	if !constantTimeEqualStrings(expectedHash, actualHash) {
		return "", fmt.Errorf("%w: expected_hash does not match SHA-256 of config", invalidSentinel)
	}
	return actualHash, nil
}

func trimASCIIWhitespace(b []byte) []byte {
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == '\t' || b[start] == '\r' || b[start] == '\n') {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\r' || b[end-1] == '\n') {
		end--
	}
	return b[start:end]
}

func constantTimeEqualStrings(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range len(a) {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func (g *GenericCoreManager) parseInbounds(raw []byte) ([]string, error) {
	if g.hooks.ParseInbounds != nil {
		return g.hooks.ParseInbounds(raw)
	}
	return []string{}, nil
}

func (g *GenericCoreManager) formatTestError(ctx context.Context, raw []byte, err error) string {
	if g.hooks.FormatTestErr != nil {
		return g.hooks.FormatTestErr(ctx, raw, err)
	}
	return SanitizeError(err)
}
