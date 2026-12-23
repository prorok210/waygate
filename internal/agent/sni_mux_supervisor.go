package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	sniMuxRuntimeSubdir   = "sni-mux"
	sniMuxLogsSubdir      = "sni-mux"
	sniMuxConfigFileName  = "sni-mux.json"
	sniMuxLastGoodName    = "sni-mux.last-good.json"
	sniMuxTempFilePattern = "sni-mux-*.tmp"
)

// SidecarConfig specifies the managed SNI-mux sidecar process and config validation hook.
type SidecarConfig struct {
	CoreType   string
	BinaryPath string
	Args       []string
	WorkDir    string
	ConfigPath string
	ValidateFn func(ctx context.Context, configPath string) error
}

// DualProcessSupervisor coordinates a primary proxy core ProcessSupervisor alongside
// an optional managed SNI-mux sidecar ProcessSupervisor with atomic config validation,
// rollback to last-good on validation or startup failure, and graceful coordinated shutdown.
type DualProcessSupervisor struct {
	mu             sync.Mutex
	primary        *ProcessSupervisor
	sidecar        *ProcessSupervisor
	sidecarCfg     SidecarConfig
	sidecarEnabled bool
	sidecarCfgPath string
	lastGoodPath   string
	sidecarRunDir  string
}

// NewDualProcessSupervisor creates a DualProcessSupervisor wrapping primary.
// Sidecar state and logs live under isolated <RuntimeDir>/sni-mux and <LogsDir>/sni-mux
// directories (0700, refusing symlinks).
func NewDualProcessSupervisor(primary *ProcessSupervisor) (*DualProcessSupervisor, error) {
	if primary == nil {
		return nil, errors.New("agent: primary ProcessSupervisor is required")
	}
	sidecarRunDir := filepath.Join(primary.runtimeDir, sniMuxRuntimeSubdir)
	sidecarLogDir := filepath.Join(primary.logsDir, sniMuxLogsSubdir)
	sidecar, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:           sidecarRunDir,
		LogsDir:              sidecarLogDir,
		ProcRoot:             primary.procRoot,
		KeepCoreOnExit:       primary.keepCoreOnExit,
		StopTimeout:          primary.stopTimeout,
		StartupGrace:         primary.startupGrace,
		ReloadGrace:          primary.reloadGrace,
		InitialBackoff:       primary.initialBackoff,
		MaxBackoff:           primary.maxBackoff,
		StableRunReset:       primary.stableRunReset,
		AllowSidecarCoreType: true,
		ErrorLog:             primary.errorLog,
		Clock:                primary.clock,
	})
	if err != nil {
		return nil, fmt.Errorf("agent: create sni-mux sidecar supervisor: %w", err)
	}
	return &DualProcessSupervisor{
		primary:        primary,
		sidecar:        sidecar,
		sidecarRunDir:  sidecarRunDir,
		sidecarCfgPath: filepath.Join(sidecarRunDir, sniMuxConfigFileName),
		lastGoodPath:   filepath.Join(sidecarRunDir, sniMuxLastGoodName),
	}, nil
}

// Primary returns the underlying primary core ProcessSupervisor.
func (d *DualProcessSupervisor) Primary() *ProcessSupervisor {
	return d.primary
}

// Sidecar returns the underlying SNI-mux sidecar ProcessSupervisor.
func (d *DualProcessSupervisor) Sidecar() *ProcessSupervisor {
	return d.sidecar
}

// ApplySidecar atomically validates and writes configBytes (0600, refusing symlinks),
// swaps it into place, and starts or restarts the managed SNI-mux sidecar.
// On validation or startup failure, the previous last-good config and process state
// are explicitly restored.
func (d *DualProcessSupervisor) ApplySidecar(ctx context.Context, cfg SidecarConfig, configBytes []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(configBytes) == 0 {
		return errors.New("agent: sni-mux sidecar config is empty")
	}
	if cfg.CoreType == "" {
		cfg.CoreType = "sni-mux"
	}
	cfgPath := cfg.ConfigPath
	if cfgPath == "" {
		cfgPath = d.sidecarCfgPath
	}
	cfgDir := filepath.Dir(cfgPath)
	if err := ensureDirNoSymlink(cfgDir); err != nil {
		return fmt.Errorf("agent: sni-mux config dir: %w", err)
	}

	tmpPath, err := writeTempFileWithMode(cfgDir, sniMuxTempFilePattern, configBytes, 0o700, 0o600)
	if err != nil {
		return fmt.Errorf("agent: write sni-mux candidate config: %w", err)
	}
	defer func() { _ = os.Remove(tmpPath) }()

	if cfg.ValidateFn != nil {
		if err := cfg.ValidateFn(ctx, tmpPath); err != nil {
			return fmt.Errorf("agent: sni-mux config validation failed: %w", err)
		}
	}

	prevBytes, hadPrev, err := readRegularFileIfExists(cfgPath)
	if err != nil {
		return fmt.Errorf("agent: read current sni-mux config: %w", err)
	}
	if err := atomicSwapFile(tmpPath, cfgPath); err != nil {
		return fmt.Errorf("agent: swap sni-mux config: %w", err)
	}

	spec := CoreProcessSpec{
		CoreType:   cfg.CoreType,
		BinaryPath: cfg.BinaryPath,
		Args:       append([]string(nil), cfg.Args...),
		ConfigPath: cfgPath,
		WorkDir:    cfg.WorkDir,
	}
	if err := d.sidecar.Restart(ctx, spec); err != nil {
		rollbackErr := d.rollbackSidecarLocked(ctx, cfgPath, prevBytes, hadPrev)
		return errors.Join(fmt.Errorf("agent: start sni-mux sidecar failed: %w", err), rollbackErr)
	}

	if err := writeFileAtomic0600(d.lastGoodPath, configBytes); err != nil {
		rollbackErr := d.rollbackSidecarLocked(ctx, cfgPath, prevBytes, hadPrev)
		return errors.Join(fmt.Errorf("agent: persist sni-mux last-good config: %w", err), rollbackErr)
	}
	d.sidecarCfg = cfg
	d.sidecarEnabled = true
	return nil
}

func (d *DualProcessSupervisor) rollbackSidecarLocked(ctx context.Context, cfgPath string, prevBytes []byte, hadPrev bool) error {
	if !hadPrev {
		_ = os.Remove(cfgPath)
		return d.sidecar.StopAny(ctx)
	}
	if err := writeFileAtomic0600(cfgPath, prevBytes); err != nil {
		return fmt.Errorf("agent: rollback sni-mux config restore: %w", err)
	}
	if !d.sidecarEnabled {
		return nil
	}
	spec := CoreProcessSpec{
		CoreType:   d.sidecarCfg.CoreType,
		BinaryPath: d.sidecarCfg.BinaryPath,
		Args:       append([]string(nil), d.sidecarCfg.Args...),
		ConfigPath: cfgPath,
		WorkDir:    d.sidecarCfg.WorkDir,
	}
	if err := d.sidecar.Restart(ctx, spec); err != nil {
		return fmt.Errorf("agent: rollback sni-mux restart: %w", err)
	}
	return nil
}

// StopSidecar stops the managed SNI-mux sidecar without affecting the primary proxy core.
func (d *DualProcessSupervisor) StopSidecar(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sidecarEnabled = false
	return d.sidecar.StopAny(ctx)
}

// RestartAll restarts the sidecar (when enabled) and primary core together.
func (d *DualProcessSupervisor) RestartAll(ctx context.Context, primarySpec CoreProcessSpec) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.primary.Restart(ctx, primarySpec); err != nil {
		return err
	}
	if d.sidecarEnabled {
		cfgPath := d.sidecarCfg.ConfigPath
		if cfgPath == "" {
			cfgPath = d.sidecarCfgPath
		}
		if err := d.sidecar.Restart(ctx, CoreProcessSpec{
			CoreType:   d.sidecarCfg.CoreType,
			BinaryPath: d.sidecarCfg.BinaryPath,
			Args:       append([]string(nil), d.sidecarCfg.Args...),
			ConfigPath: cfgPath,
			WorkDir:    d.sidecarCfg.WorkDir,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SidecarRunning reports whether the managed SNI-mux sidecar is currently alive.
func (d *DualProcessSupervisor) SidecarRunning() bool {
	d.mu.Lock()
	coreType := d.sidecarCfg.CoreType
	if coreType == "" {
		coreType = "sni-mux"
	}
	d.mu.Unlock()
	return d.sidecar.IsRunning(coreType)
}

// Close gracefully shuts down the sidecar first and then the primary supervisor.
func (d *DualProcessSupervisor) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	sideErr := d.sidecar.Close()
	primErr := d.primary.Close()
	return errors.Join(sideErr, primErr)
}

func readRegularFileIfExists(path string) ([]byte, bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	b, err := ReadRegularFileNoSymlink(path, 1<<20)
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}
