package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
)

var (
	// ErrInvalidCoreType indicates an unsupported core_type value.
	ErrInvalidCoreType = errors.New("agent: invalid core_type")

	// ErrCoreUnavailable indicates the requested core binary/runtime is not available on the host.
	ErrCoreUnavailable = errors.New("agent: requested core is not available on host")

	// ErrUnsupportedCoreOperation indicates a requested operation is unsupported by the active core.
	ErrUnsupportedCoreOperation = errors.New("agent: unsupported core operation")
)

// NormalizeCoreType validates and normalizes a proxy core type identifier.
func NormalizeCoreType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case proto.CoreTypeNone, proto.CoreTypeXray, proto.CoreTypeHAProxy, proto.CoreTypeSingbox:
		return strings.ToLower(strings.TrimSpace(raw)), nil
	default:
		return "", fmt.Errorf("%w: must be none, xray, haproxy, or singbox", ErrInvalidCoreType)
	}
}

const (
	persistedProcVersion           = 1
	maxProcDescFileBytes     int64 = 4096
	defaultMaxCoreLogBytes   int64 = 10 << 20 // 10 MiB
	maxErrorLogSnippetBytes  int64 = 4096
	defaultStopTimeout             = 5 * time.Second
	defaultStartupGrace            = 150 * time.Millisecond
	defaultReloadGrace             = 200 * time.Millisecond
	defaultInitialBackoff          = 2 * time.Second
	defaultMaxBackoff              = 30 * time.Second
	defaultStableRunReset          = 30 * time.Second
	defaultExternalPoll            = 500 * time.Millisecond
	defaultLogRotateInterval       = 5 * time.Minute
	stopPollInterval               = 25 * time.Millisecond
	procFileName                   = "proc.json"
	coreLogFileName                = "core.log"
	coreLogBackupFileName          = "core.log.1"
)

// persistedCoreProcess stores the active core process identity in runtime/proc.json (0600).
type persistedCoreProcess struct {
	Version    int    `json:"version"`
	CoreType   string `json:"core_type"`
	PID        int    `json:"pid"`
	PGID       int    `json:"pgid"`
	StartTicks uint64 `json:"start_ticks"`
	BinaryPath string `json:"binary_path"`
	ConfigPath string `json:"config_path"`
	ReloadGen  uint64 `json:"reload_gen"`
	StartedAt  string `json:"started_at"`
}

// ProcessSupervisorConfig configures an embedded ProcessSupervisor.
type ProcessSupervisorConfig struct {
	RuntimeDir           string
	LogsDir              string
	ProcRoot             string
	KeepCoreOnExit       bool
	StopTimeout          time.Duration
	StartupGrace         time.Duration
	ReloadGrace          time.Duration
	InitialBackoff       time.Duration
	MaxBackoff           time.Duration
	StableRunReset       time.Duration
	ExternalPollInterval time.Duration
	LogRotateInterval    time.Duration
	MaxLogBytes          int64
	ErrorLog             *log.Logger
	Clock                func() time.Time
}

// CoreProcessSpec defines how to launch, reload, and stop a managed proxy core process.
type CoreProcessSpec struct {
	CoreType       string
	BinaryPath     string
	Args           []string
	ConfigPath     string
	WorkDir        string
	ReloadSignal   syscall.Signal
	StopMasterOnly bool
}

type managedProcState struct {
	gen            uint64
	coreType       string
	pid            int
	pgid           int
	startTicks     uint64
	binaryPath     string
	configPath     string
	reloadGen      uint64
	startedAt      time.Time
	spec           CoreProcessSpec
	owned          bool
	waitDone       chan struct{}
	desiredRunning bool
	backoffAttempt int
	stopWatch      chan struct{}
}

// ProcessSupervisor manages at most one active proxy core process directly inside
// the agent's private data directory with crash recovery, zero-downtime re-attach,
// graceful signal reloads, and size-rotated logging.
type ProcessSupervisor struct {
	runtimeDir     string
	logsDir        string
	procPath       string
	logPath        string
	logBackupPath  string
	procRoot       string
	keepCoreOnExit bool
	stopTimeout    time.Duration
	startupGrace   time.Duration
	reloadGrace    time.Duration
	initialBackoff time.Duration
	maxBackoff     time.Duration
	stableRunReset time.Duration
	externalPoll   time.Duration
	logRotateInt   time.Duration
	maxLogBytes    int64
	errorLog       *log.Logger
	clock          func() time.Time

	supCtx    context.Context
	supCancel context.CancelFunc
	bgWg      sync.WaitGroup

	opMu    sync.Mutex
	logMu   sync.Mutex
	stateMu sync.RWMutex
	cur     *managedProcState
	nextGen uint64
	closed  bool
	// backoffCancel cancels any pending crash auto-restart timer (protected by opMu).
	backoffCancel   context.CancelFunc
	backoffGen      uint64
	backoffCoreType string
}

// NewProcessSupervisor validates cfg, ensures runtime and log directories exist with 0700
// permissions (refusing symlinks), and starts background log rotation.
func NewProcessSupervisor(cfg ProcessSupervisorConfig) (*ProcessSupervisor, error) {
	rtDir, err := safeio.ValidateDirPath(cfg.RuntimeDir)
	if err != nil {
		return nil, fmt.Errorf("supervisor: runtime_dir: %w", err)
	}
	logsDir, err := safeio.ValidateDirPath(cfg.LogsDir)
	if err != nil {
		return nil, fmt.Errorf("supervisor: logs_dir: %w", err)
	}
	if err := safeio.EnsureDirNoSymlink(rtDir); err != nil {
		return nil, fmt.Errorf("supervisor: runtime_dir: %w", err)
	}
	if err := safeio.EnsureDirNoSymlink(logsDir); err != nil {
		return nil, fmt.Errorf("supervisor: logs_dir: %w", err)
	}
	s := buildProcessSupervisor(cfg, rtDir, logsDir)
	s.startLogRotator()
	return s, nil
}

func buildProcessSupervisor(cfg ProcessSupervisorConfig, rtDir, logsDir string) *ProcessSupervisor {
	procRoot := strings.TrimSpace(cfg.ProcRoot)
	if procRoot == "" {
		procRoot = "/proc"
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	supCtx, supCancel := context.WithCancel(context.Background())
	return &ProcessSupervisor{
		runtimeDir:     rtDir,
		logsDir:        logsDir,
		procPath:       filepath.Join(rtDir, procFileName),
		logPath:        filepath.Join(logsDir, coreLogFileName),
		logBackupPath:  filepath.Join(logsDir, coreLogBackupFileName),
		procRoot:       procRoot,
		keepCoreOnExit: cfg.KeepCoreOnExit,
		stopTimeout:    positiveOr(cfg.StopTimeout, defaultStopTimeout),
		startupGrace:   positiveOr(cfg.StartupGrace, defaultStartupGrace),
		reloadGrace:    positiveOr(cfg.ReloadGrace, defaultReloadGrace),
		initialBackoff: positiveOr(cfg.InitialBackoff, defaultInitialBackoff),
		maxBackoff:     positiveOr(cfg.MaxBackoff, defaultMaxBackoff),
		stableRunReset: positiveOr(cfg.StableRunReset, defaultStableRunReset),
		externalPoll:   positiveOr(cfg.ExternalPollInterval, defaultExternalPoll),
		logRotateInt:   positiveOr(cfg.LogRotateInterval, defaultLogRotateInterval),
		maxLogBytes:    positiveInt64Or(cfg.MaxLogBytes, defaultMaxCoreLogBytes),
		errorLog:       errLog,
		clock:          clock,
		supCtx:         supCtx,
		supCancel:      supCancel,
	}
}

func positiveOr(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

func positiveInt64Or(v, fallback int64) int64 {
	if v > 0 {
		return v
	}
	return fallback
}

// Start stops any existing core process and launches spec, waiting StartupGrace
// to catch immediate crashes before arming crash auto-restart.
func (s *ProcessSupervisor) Start(ctx context.Context, spec CoreProcessSpec) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.closed {
		return errors.New("supervisor: closed")
	}
	s.cancelBackoffLocked()
	return s.startLocked(ctx, spec, 0)
}

// Restart stops any active core process and starts spec cleanly.
func (s *ProcessSupervisor) Restart(ctx context.Context, spec CoreProcessSpec) error {
	return s.Start(ctx, spec)
}

func (s *ProcessSupervisor) startLocked(ctx context.Context, spec CoreProcessSpec, backoffAttempt int) error {
	validated, err := s.validateAndPrepareSpec(spec)
	if err != nil {
		return err
	}
	if err := s.stopCurrentLocked(ctx); err != nil {
		return err
	}
	logFile, startOffset, err := s.openCoreLogForStart()
	if err != nil {
		return err
	}
	cmd, waitDone, err := s.spawnProcess(ctx, validated, logFile)
	_ = logFile.Close()
	if err != nil {
		return err
	}
	if err := s.awaitStartupGrace(ctx, waitDone, validated.CoreType, startOffset); err != nil {
		if !isWaitClosed(waitDone) {
			pid := cmd.Process.Pid
			if safeSignalTarget(-pid, pid, pid) {
				_ = syscall.Kill(-pid, syscall.SIGTERM)
			}
			if !waitChanWithTimeout(context.Background(), waitDone, 2*time.Second) {
				if safeSignalTarget(-pid, pid, pid) {
					_ = syscall.Kill(-pid, syscall.SIGKILL)
				}
				waitChanWithTimeout(context.Background(), waitDone, 1*time.Second)
			}
		}
		return err
	}
	st := s.registerOwnedProcessLocked(validated, cmd.Process.Pid, waitDone, backoffAttempt)
	if err := s.persistProcFile(st); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.stopTimeout+2*time.Second)
		s.signalAndWaitOwned(cleanupCtx, st)
		cancel()
		s.clearCurrentIfMatchLocked(st.gen)
		s.removeProcFileBestEffort()
		return err
	}
	s.startOwnedWatcher(st)
	return nil
}

func (s *ProcessSupervisor) normalizeSupervisedCoreType(raw string) (string, error) {
	coreType, err := NormalizeCoreType(raw)
	if err != nil || coreType == proto.CoreTypeNone {
		return "", fmt.Errorf("%w: invalid supervised core type %q", ErrInvalidCoreType, raw)
	}
	return coreType, nil
}

func (s *ProcessSupervisor) validateAndPrepareSpec(spec CoreProcessSpec) (CoreProcessSpec, error) {
	coreType, err := s.normalizeSupervisedCoreType(spec.CoreType)
	if err != nil {
		return CoreProcessSpec{}, err
	}
	if err := safeio.ValidateExecutableToken(spec.BinaryPath); err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: binary path: %w", err)
	}
	absBin, err := exec.LookPath(spec.BinaryPath)
	if err != nil {
		return CoreProcessSpec{}, fmt.Errorf("%w: %s binary not found: %s", ErrCoreUnavailable, coreType, safeio.SanitizeError(err))
	}
	absBin, err = filepath.Abs(absBin)
	if err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: resolve binary path: %w", err)
	}
	cleanCfg, err := safeio.ValidateFilePath(spec.ConfigPath)
	if err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: config path: %w", err)
	}
	if err := safeio.CheckNoSymlinkPath(cleanCfg, false); err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: config path: %w", err)
	}
	workDir := strings.TrimSpace(spec.WorkDir)
	if workDir == "" {
		workDir = filepath.Join(s.runtimeDir, coreType)
	}
	cleanWorkDir, err := safeio.ValidateDirPath(workDir)
	if err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: work dir: %w", err)
	}
	if err := safeio.EnsureDirNoSymlink(cleanWorkDir); err != nil {
		return CoreProcessSpec{}, fmt.Errorf("supervisor: work dir: %w", err)
	}
	spec.CoreType = coreType
	spec.BinaryPath = absBin
	spec.ConfigPath = cleanCfg
	spec.WorkDir = cleanWorkDir
	return spec, nil
}

func (s *ProcessSupervisor) spawnProcess(ctx context.Context, spec CoreProcessSpec, logFile *os.File) (*exec.Cmd, chan struct{}, error) {
	var cmd *exec.Cmd
	err := safeio.RetryTextFileBusy(ctx, func() error {
		//nolint:gosec,noctx // G204: binary resolved via LookPath; supervised child intentionally outlives caller ctx and stops via StopCore/SIGTERM
		candidate := exec.Command(spec.BinaryPath, spec.Args...)
		candidate.Dir = spec.WorkDir
		candidate.Env = BuildCoreChildEnv(os.Environ())
		candidate.Stdout = logFile
		candidate.Stderr = logFile
		candidate.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := candidate.Start(); err != nil {
			return err
		}
		cmd = candidate
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("supervisor: start %s: %w", spec.CoreType, err)
	}
	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()
	return cmd, waitDone, nil
}

func (s *ProcessSupervisor) awaitStartupGrace(
	ctx context.Context,
	waitDone <-chan struct{},
	coreType string,
	startOffset int64,
) error {
	timer := time.NewTimer(s.startupGrace)
	defer timer.Stop()
	select {
	case <-waitDone:
		snippet := s.readLogSince(startOffset)
		if snippet != "" {
			return fmt.Errorf("supervisor: %s exited during startup: %s", coreType, snippet)
		}
		return fmt.Errorf("supervisor: %s exited immediately during startup", coreType)
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *ProcessSupervisor) registerOwnedProcessLocked(
	spec CoreProcessSpec,
	pid int,
	waitDone chan struct{},
	backoffAttempt int,
) *managedProcState {
	insp := inspectProcess(pid, s.procRoot)
	now := s.clock().UTC()
	startTicks := insp.startTicks
	if startTicks == 0 {
		// Fallback on platforms without kernel start ticks to avoid InstanceID collisions.
		//nolint:gosec // G115: UnixNano is always positive for current wall clock
		startTicks = uint64(now.UnixNano())
	}
	s.nextGen++
	st := &managedProcState{
		gen:            s.nextGen,
		coreType:       spec.CoreType,
		pid:            pid,
		pgid:           pid,
		startTicks:     startTicks,
		binaryPath:     spec.BinaryPath,
		configPath:     spec.ConfigPath,
		reloadGen:      0,
		startedAt:      now,
		spec:           spec,
		owned:          true,
		waitDone:       waitDone,
		desiredRunning: true,
		backoffAttempt: backoffAttempt,
		stopWatch:      make(chan struct{}),
	}
	s.stateMu.Lock()
	s.cur = st
	s.stateMu.Unlock()
	return st
}

// Reload sends the configured reload signal to the running coreType process,
// increments reload_gen, persists proc.json, and waits ReloadGrace to verify stability.
func (s *ProcessSupervisor) Reload(ctx context.Context, coreType string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.closed {
		return errors.New("supervisor: closed")
	}
	target, err := NormalizeCoreType(coreType)
	if err != nil {
		return err
	}
	st := s.snapshotLocked()
	if st == nil || st.coreType != target || !s.isStateAlive(st) {
		return fmt.Errorf("%w: %s is not running", ErrCoreUnavailable, target)
	}
	if st.spec.ReloadSignal == 0 {
		return fmt.Errorf("%w: %s does not support graceful reload", ErrUnsupportedCoreOperation, target)
	}
	if !st.owned && !s.verifyExternalIdentity(st) {
		s.clearCurrentIfMatchLocked(st.gen)
		s.removeProcFileBestEffort()
		return fmt.Errorf("%w: %s process identity mismatch", ErrCoreUnavailable, target)
	}
	if !safeSignalTarget(st.pid, st.pid, st.pgid) {
		return fmt.Errorf("%w: unsafe %s reload target", ErrCoreUnavailable, target)
	}
	startOffset := s.currentLogSize()
	if err := syscall.Kill(st.pid, st.spec.ReloadSignal); err != nil {
		return fmt.Errorf("supervisor: signal %s reload: %w", target, err)
	}
	s.stateMu.Lock()
	st.reloadGen++
	s.stateMu.Unlock()
	if err := s.persistProcFile(st); err != nil {
		s.errorLog.Printf("supervisor: persist proc.json after reload failed: %s", safeio.SanitizeError(err))
	}
	return s.awaitReloadStability(ctx, st, startOffset)
}

func (s *ProcessSupervisor) awaitReloadStability(
	ctx context.Context,
	st *managedProcState,
	startOffset int64,
) error {
	deadline := time.NewTimer(s.reloadGrace)
	defer deadline.Stop()
	if st.owned && st.waitDone != nil {
		select {
		case <-st.waitDone:
			return s.handleReloadCrashLocked(st, startOffset)
		case <-deadline.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ticker := time.NewTicker(stopPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if !s.isStateAlive(st) {
				return s.handleReloadCrashLocked(st, startOffset)
			}
		}
	}
}

func (s *ProcessSupervisor) handleReloadCrashLocked(st *managedProcState, startOffset int64) error {
	s.clearCurrentIfMatchLocked(st.gen)
	s.removeProcFileBestEffort()
	snippet := s.readLogSince(startOffset)
	if snippet != "" {
		return fmt.Errorf("supervisor: %s exited during reload: %s", st.coreType, snippet)
	}
	return fmt.Errorf("supervisor: %s exited during reload", st.coreType)
}

// StopCore unconditionally cancels any pending crash backoff and stops the process
// only if it matches coreType (no-op if another core is currently tracked).
func (s *ProcessSupervisor) StopCore(ctx context.Context, coreType string) error {
	target, err := NormalizeCoreType(coreType)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.backoffCoreType == target {
		s.cancelBackoffLocked()
	}
	st := s.snapshotLocked()
	if st == nil || st.coreType != target {
		return nil
	}
	s.cancelBackoffLocked()
	return s.stopCurrentLocked(ctx)
}

// StopAny unconditionally cancels pending backoff and stops whichever core is tracked.
func (s *ProcessSupervisor) StopAny(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.cancelBackoffLocked()
	return s.stopCurrentLocked(ctx)
}

func (s *ProcessSupervisor) stopCurrentLocked(ctx context.Context) error {
	st := s.snapshotLocked()
	if st == nil {
		s.removeProcFileBestEffort()
		return nil
	}
	s.stateMu.Lock()
	st.desiredRunning = false
	s.stateMu.Unlock()
	closeChannelOnce(st.stopWatch)

	if st.owned {
		s.signalAndWaitOwned(ctx, st)
	} else {
		s.signalAndWaitExternal(ctx, st)
	}
	s.clearCurrentIfMatchLocked(st.gen)
	s.removeProcFileBestEffort()
	return nil
}

func closeChannelOnce(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}

func (s *ProcessSupervisor) signalAndWaitOwned(ctx context.Context, st *managedProcState) {
	if !isWaitClosed(st.waitDone) {
		termTarget := -st.pgid
		if st.spec.StopMasterOnly {
			termTarget = st.pid
		}
		if safeSignalTarget(termTarget, st.pid, st.pgid) {
			_ = syscall.Kill(termTarget, syscall.SIGTERM)
		}
		if !waitChanWithTimeout(ctx, st.waitDone, s.stopTimeout) {
			if safeSignalTarget(-st.pgid, st.pid, st.pgid) {
				_ = syscall.Kill(-st.pgid, syscall.SIGKILL)
			}
			// Always reap briefly after SIGKILL.
			waitChanWithTimeout(context.Background(), st.waitDone, 2*time.Second)
		}
	}
}

func (s *ProcessSupervisor) signalAndWaitExternal(ctx context.Context, st *managedProcState) {
	if !s.verifyExternalIdentity(st) {
		return
	}
	termTarget := -st.pgid
	if st.spec.StopMasterOnly {
		termTarget = st.pid
	}
	if safeSignalTarget(termTarget, st.pid, st.pgid) {
		_ = syscall.Kill(termTarget, syscall.SIGTERM)
	}
	if s.waitExternalExit(ctx, st, s.stopTimeout) {
		return
	}
	// Re-verify identity right before SIGKILL.
	if s.verifyExternalIdentity(st) && safeSignalTarget(-st.pgid, st.pid, st.pgid) {
		_ = syscall.Kill(-st.pgid, syscall.SIGKILL)
	}
	s.waitExternalExit(context.Background(), st, 2*time.Second)
}

func (s *ProcessSupervisor) waitExternalExit(ctx context.Context, st *managedProcState, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(stopPollInterval)
	defer ticker.Stop()
	for {
		if !s.verifyExternalIdentity(st) {
			return true
		}
		select {
		case <-timer.C:
			return false
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func waitChanWithTimeout(ctx context.Context, ch <-chan struct{}, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		return false
	case <-ctx.Done():
		return false
	}
}

// IsRunning reports whether coreType is the tracked core and its process is alive.
func (s *ProcessSupervisor) IsRunning(coreType string) bool {
	target, err := s.normalizeSupervisedCoreType(coreType)
	if err != nil {
		return false
	}
	st := s.snapshot()
	if st == nil || st.coreType != target {
		return false
	}
	return s.isStateAlive(st)
}

// InstanceID returns a unique instance string for the running coreType, or "".
func (s *ProcessSupervisor) InstanceID(coreType string) string {
	target, err := NormalizeCoreType(coreType)
	if err != nil || target == proto.CoreTypeNone {
		return ""
	}
	s.stateMu.RLock()
	st := s.cur
	if st == nil || st.coreType != target {
		s.stateMu.RUnlock()
		return ""
	}
	id := fmt.Sprintf("%s:%d:%d:%d", st.coreType, st.pid, st.startTicks, st.reloadGen)
	s.stateMu.RUnlock()
	if !s.isStateAlive(st) {
		return ""
	}
	return id
}

func (s *ProcessSupervisor) isStateAlive(st *managedProcState) bool {
	if st == nil {
		return false
	}
	if st.owned {
		return !isWaitClosed(st.waitDone)
	}
	return s.verifyExternalIdentity(st)
}

func isWaitClosed(ch <-chan struct{}) bool {
	if ch == nil {
		return true
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Reattach inspects runtime/proc.json on startup, re-adopting a matching live core
// process without downtime or stopping a stale mismatched one.
func (s *ProcessSupervisor) Reattach(
	ctx context.Context,
	expectedCoreType string,
	specFn func(coreType string) (CoreProcessSpec, bool),
) (bool, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.closed {
		return false, errors.New("supervisor: closed")
	}
	desc, found, err := s.loadAndValidateProcFile()
	if err != nil {
		s.errorLog.Printf("supervisor: ignoring invalid proc.json: %s", safeio.SanitizeError(err))
		s.removeProcFileBestEffort()
		return false, nil
	}
	if !found {
		return false, nil
	}
	if !s.matchesKernelIdentity(desc.PID, desc.PGID, desc.StartTicks) {
		s.removeProcFileBestEffort()
		return false, nil
	}
	st := s.buildExternalStateLocked(desc, specFn)
	if expectedCoreType == proto.CoreTypeNone || desc.CoreType != expectedCoreType {
		s.signalAndWaitExternal(ctx, st)
		s.clearCurrentIfMatchLocked(st.gen)
		s.removeProcFileBestEffort()
		return false, nil
	}
	s.stateMu.Lock()
	s.cur = st
	s.stateMu.Unlock()
	s.startExternalWatcher(st)
	return true, nil
}

func (s *ProcessSupervisor) buildExternalStateLocked(
	desc persistedCoreProcess,
	specFn func(coreType string) (CoreProcessSpec, bool),
) *managedProcState {
	var spec CoreProcessSpec
	if specFn != nil {
		if resolved, ok := specFn(desc.CoreType); ok {
			spec = resolved
		}
	}
	if spec.CoreType == "" {
		spec.CoreType = desc.CoreType
		spec.BinaryPath = desc.BinaryPath
		spec.ConfigPath = desc.ConfigPath
	}
	startedAt, err := time.Parse(time.RFC3339Nano, desc.StartedAt)
	if err != nil {
		startedAt = s.clock().UTC()
	}
	s.nextGen++
	return &managedProcState{
		gen:            s.nextGen,
		coreType:       desc.CoreType,
		pid:            desc.PID,
		pgid:           desc.PGID,
		startTicks:     desc.StartTicks,
		binaryPath:     desc.BinaryPath,
		configPath:     desc.ConfigPath,
		reloadGen:      desc.ReloadGen,
		startedAt:      startedAt,
		spec:           spec,
		owned:          false,
		desiredRunning: true,
		stopWatch:      make(chan struct{}),
	}
}

func (s *ProcessSupervisor) loadAndValidateProcFile() (persistedCoreProcess, bool, error) {
	data, err := safeio.ReadFileNoSymlinkWithMaxPerm(s.procPath, maxProcDescFileBytes, safeio.FileMode)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return persistedCoreProcess{}, false, nil
		}
		return persistedCoreProcess{}, false, err
	}
	var desc persistedCoreProcess
	if err := proto.DecodeStrict(bytes.NewReader(data), &desc, maxProcDescFileBytes); err != nil {
		return persistedCoreProcess{}, false, err
	}
	if err := validatePersistedProcDesc(desc); err != nil {
		return persistedCoreProcess{}, false, err
	}
	return desc, true, nil
}

func validatePersistedProcDesc(desc persistedCoreProcess) error {
	if desc.Version != persistedProcVersion {
		return fmt.Errorf("unsupported proc.json version %d", desc.Version)
	}
	ct, err := NormalizeCoreType(desc.CoreType)
	if err != nil || ct == proto.CoreTypeNone {
		return fmt.Errorf("invalid proc.json core_type %q", desc.CoreType)
	}
	selfPID := os.Getpid()
	selfPGID := syscall.Getpgrp()
	if desc.PID <= 1 || desc.PID == selfPID {
		return fmt.Errorf("unsafe proc.json pid %d", desc.PID)
	}
	if desc.PGID != desc.PID || desc.PGID <= 1 || desc.PGID == selfPGID {
		return fmt.Errorf("unsafe proc.json pgid %d", desc.PGID)
	}
	if desc.StartTicks == 0 {
		return errors.New("proc.json start_ticks must be positive")
	}
	return nil
}

func (s *ProcessSupervisor) verifyExternalIdentity(st *managedProcState) bool {
	if st == nil {
		return false
	}
	return s.matchesKernelIdentity(st.pid, st.pgid, st.startTicks)
}

func (s *ProcessSupervisor) matchesKernelIdentity(pid, pgid int, startTicks uint64) bool {
	if pid <= 1 || pid == os.Getpid() || pgid != pid || pgid <= 1 || pgid == syscall.Getpgrp() {
		return false
	}
	insp := inspectProcess(pid, s.procRoot)
	if !insp.alive {
		return false
	}
	if insp.uid != os.Getuid() {
		return false
	}
	if insp.pgid != pgid {
		return false
	}
	if startTicks > 0 {
		if supportsStartTicks && insp.startTicks == 0 {
			return false
		}
		if insp.startTicks > 0 && insp.startTicks != startTicks {
			return false
		}
	}
	return true
}

func safeSignalTarget(target, pid, pgid int) bool {
	if pid <= 1 || pid == os.Getpid() || pgid != pid || pgid <= 1 || pgid == syscall.Getpgrp() {
		return false
	}
	if target == pid || target == -pgid {
		return true
	}
	return false
}

// Close cancels background watchers/rotators. When KeepCoreOnExit is false, it also
// gracefully stops the active core. When KeepCoreOnExit is true, it leaves the core
// alive with proc.json intact and never blocks on the child's cmd.Wait().
func (s *ProcessSupervisor) Close() error {
	s.opMu.Lock()
	if s.closed {
		s.opMu.Unlock()
		return nil
	}
	s.closed = true
	s.cancelBackoffLocked()
	s.supCancel()
	if !s.keepCoreOnExit {
		ctx, cancel := context.WithTimeout(context.Background(), s.stopTimeout+2*time.Second)
		_ = s.stopCurrentLocked(ctx)
		cancel()
	} else if st := s.snapshotLocked(); st != nil {
		closeChannelOnce(st.stopWatch)
	}
	s.opMu.Unlock()
	s.bgWg.Wait()
	return nil
}

func (s *ProcessSupervisor) startOwnedWatcher(st *managedProcState) {
	s.bgWg.Add(1)
	go func() {
		defer s.bgWg.Done()
		select {
		case <-st.waitDone:
			s.handleUnexpectedExit(st)
		case <-st.stopWatch:
		case <-s.supCtx.Done():
		}
	}()
}

func (s *ProcessSupervisor) startExternalWatcher(st *managedProcState) {
	s.bgWg.Add(1)
	go func() {
		defer s.bgWg.Done()
		ticker := time.NewTicker(s.externalPoll)
		defer ticker.Stop()
		for {
			select {
			case <-st.stopWatch:
				return
			case <-s.supCtx.Done():
				return
			case <-ticker.C:
				if !s.verifyExternalIdentity(st) {
					s.handleUnexpectedExit(st)
					return
				}
			}
		}
	}()
}

func (s *ProcessSupervisor) handleUnexpectedExit(st *managedProcState) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	cur := s.snapshotLocked()
	if s.closed || cur == nil || cur.gen != st.gen || !cur.desiredRunning {
		return
	}
	s.removeProcFileBestEffort()
	uptime := s.clock().UTC().Sub(st.startedAt)
	attempt := st.backoffAttempt
	if uptime >= s.stableRunReset {
		attempt = 0
	}
	delay := s.computeBackoff(attempt)
	s.errorLog.Printf("supervisor: %s exited unexpectedly after %s; restarting in %s", st.coreType, uptime.Round(time.Millisecond), delay)
	s.backoffGen++
	gen := s.backoffGen
	s.backoffCoreType = st.coreType
	s.scheduleRestartLocked(st.spec, gen, attempt, delay)
}

func (s *ProcessSupervisor) scheduleRestartLocked(spec CoreProcessSpec, gen uint64, attempt int, delay time.Duration) {
	if s.closed || s.backoffGen != gen {
		return
	}
	if s.backoffCancel != nil {
		s.backoffCancel()
		s.backoffCancel = nil
	}
	bCtx, bCancel := context.WithCancel(s.supCtx)
	s.backoffCancel = bCancel
	nextAttempt := attempt + 1

	s.bgWg.Add(1)
	go func() {
		defer s.bgWg.Done()
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-bCtx.Done():
			return
		}
		s.opMu.Lock()
		defer s.opMu.Unlock()
		if s.closed || bCtx.Err() != nil || s.backoffGen != gen {
			return
		}
		startCtx, cancel := context.WithTimeout(s.supCtx, s.stopTimeout+s.startupGrace+5*time.Second)
		defer cancel()
		if err := s.startLocked(startCtx, spec, nextAttempt); err != nil {
			s.errorLog.Printf("supervisor: auto-restart %s failed: %s", spec.CoreType, safeio.SanitizeError(err))
			s.scheduleRestartLocked(spec, gen, nextAttempt, s.computeBackoff(nextAttempt))
			return
		}
		s.backoffCancel = nil
		s.backoffCoreType = ""
	}()
}

func (s *ProcessSupervisor) computeBackoff(attempt int) time.Duration {
	delay := s.initialBackoff
	for range attempt {
		if delay >= s.maxBackoff || delay > s.maxBackoff/2 {
			return s.maxBackoff
		}
		delay *= 2
	}
	if delay > s.maxBackoff {
		return s.maxBackoff
	}
	return delay
}

func (s *ProcessSupervisor) cancelBackoffLocked() {
	s.backoffGen++
	s.backoffCoreType = ""
	if s.backoffCancel != nil {
		s.backoffCancel()
		s.backoffCancel = nil
	}
}

func (s *ProcessSupervisor) snapshotLocked() *managedProcState {
	s.stateMu.RLock()
	st := s.cur
	s.stateMu.RUnlock()
	return st
}

func (s *ProcessSupervisor) snapshot() *managedProcState {
	s.stateMu.RLock()
	st := s.cur
	s.stateMu.RUnlock()
	return st
}

func (s *ProcessSupervisor) clearCurrentIfMatchLocked(gen uint64) {
	s.stateMu.Lock()
	if s.cur != nil && s.cur.gen == gen {
		s.cur = nil
	}
	s.stateMu.Unlock()
}

func (s *ProcessSupervisor) persistProcFile(st *managedProcState) error {
	desc := persistedCoreProcess{
		Version:    persistedProcVersion,
		CoreType:   st.coreType,
		PID:        st.pid,
		PGID:       st.pgid,
		StartTicks: st.startTicks,
		BinaryPath: st.binaryPath,
		ConfigPath: st.configPath,
		ReloadGen:  st.reloadGen,
		StartedAt:  st.startedAt.UTC().Format(time.RFC3339Nano),
	}
	raw, err := protoEncodeJSON(desc)
	if err != nil {
		return err
	}
	return safeio.WriteFileAtomic0600(s.procPath, raw)
}

func (s *ProcessSupervisor) removeProcFileBestEffort() {
	_ = os.Remove(s.procPath)
}

func (s *ProcessSupervisor) openCoreLogForStart() (*os.File, int64, error) {
	s.logMu.Lock()
	defer s.logMu.Unlock()

	if err := safeio.EnsureDirNoSymlink(s.logsDir); err != nil {
		return nil, 0, fmt.Errorf("supervisor: logs dir: %w", err)
	}
	if err := safeio.CheckNoSymlinkPath(s.logPath, true); err != nil {
		return nil, 0, fmt.Errorf("supervisor: core.log: %w", err)
	}
	if s.currentLogSizeLocked() >= s.maxLogBytes {
		s.rotateCoreLogRenameLocked()
	}
	//nolint:gosec // G304: logPath is inside validated 0700 logsDir and checked with O_NOFOLLOW|O_NONBLOCK
	f, err := os.OpenFile(s.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND|safeio.OpenNoFollow|syscall.O_NONBLOCK, safeio.FileMode)
	if err != nil {
		return nil, 0, fmt.Errorf("supervisor: open core.log: %w", err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, 0, fmt.Errorf("%w: core.log is not a regular file", safeio.ErrInvalidPath)
	}
	if err := f.Chmod(safeio.FileMode); err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("supervisor: chmod core.log: %w", err)
	}
	return f, fi.Size(), nil
}

func (s *ProcessSupervisor) rotateCoreLogRenameLocked() {
	if err := safeio.CheckNoSymlinkPath(s.logBackupPath, true); err != nil {
		return
	}
	if err := safeio.CheckTargetRegularOrMissing(s.logBackupPath); err != nil {
		return
	}
	if err := safeio.CheckTargetRegularOrMissing(s.logPath); err != nil {
		return
	}
	_ = os.Rename(s.logPath, s.logBackupPath)
}

func (s *ProcessSupervisor) startLogRotator() {
	s.bgWg.Add(1)
	go func() {
		defer s.bgWg.Done()
		ticker := time.NewTicker(s.logRotateInt)
		defer ticker.Stop()
		for {
			select {
			case <-s.supCtx.Done():
				return
			case <-ticker.C:
				s.rotateCoreLogCopyTruncate()
			}
		}
	}()
}

// rotateCoreLogCopyTruncate safely rotates an actively appended core.log without pipes.
func (s *ProcessSupervisor) rotateCoreLogCopyTruncate() {
	s.logMu.Lock()
	defer s.logMu.Unlock()

	if s.currentLogSizeLocked() < s.maxLogBytes {
		return
	}
	if err := safeio.CheckNoSymlinkPath(s.logPath, false); err != nil {
		return
	}
	if err := safeio.CheckNoSymlinkPath(s.logBackupPath, true); err != nil {
		return
	}
	//nolint:gosec // G304: validated non-symlink regular file opened O_NOFOLLOW
	src, err := os.OpenFile(s.logPath, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return
	}
	if err := safeio.ValidateOpenedRegularFile(src, s.logPath, safeio.FileMode); err != nil {
		_ = src.Close()
		return
	}
	tmpPath, err := safeio.BuildRandomTempPath(s.logsDir, coreLogBackupFileName)
	if err != nil {
		_ = src.Close()
		return
	}
	//nolint:gosec // G304: random temp path inside validated 0700 dir opened O_EXCL|O_NOFOLLOW
	dst, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|safeio.OpenNoFollow, safeio.FileMode)
	if err != nil {
		_ = src.Close()
		return
	}
	chmodErr := dst.Chmod(safeio.FileMode)
	var copyErr error
	if chmodErr == nil {
		_, copyErr = io.Copy(dst, io.LimitReader(src, s.maxLogBytes*2))
	} else {
		copyErr = chmodErr
	}
	_ = src.Close()
	if copyErr == nil {
		copyErr = dst.Sync()
	}
	_ = dst.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return
	}
	if err := safeio.AtomicSwapFile(tmpPath, s.logBackupPath); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	//nolint:gosec // G304: validated non-symlink regular file opened O_NOFOLLOW for truncation
	tf, err := os.OpenFile(s.logPath, os.O_WRONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return
	}
	defer func() { _ = tf.Close() }()
	if safeio.ValidateOpenedRegularFile(tf, s.logPath, safeio.FileMode) == nil {
		_ = tf.Truncate(0)
	}
}

func (s *ProcessSupervisor) currentLogSize() int64 {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return s.currentLogSizeLocked()
}

func (s *ProcessSupervisor) currentLogSizeLocked() int64 {
	fi, err := os.Lstat(s.logPath)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return 0
	}
	return fi.Size()
}

func (s *ProcessSupervisor) readLogSince(offset int64) string {
	s.logMu.Lock()
	defer s.logMu.Unlock()

	if err := safeio.CheckNoSymlinkPath(s.logPath, false); err != nil {
		return ""
	}
	//nolint:gosec // G304: validated logPath inside 0700 logsDir opened O_NOFOLLOW
	f, err := os.OpenFile(s.logPath, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	if err := safeio.ValidateOpenedRegularFile(f, s.logPath, safeio.FileMode); err != nil {
		return ""
	}
	fi, err := f.Stat()
	if err != nil || fi.Size() <= offset {
		return ""
	}
	start := offset
	if fi.Size()-start > maxErrorLogSnippetBytes {
		start = fi.Size() - maxErrorLogSnippetBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return ""
	}
	buf, err := io.ReadAll(io.LimitReader(f, maxErrorLogSnippetBytes))
	if err != nil {
		return ""
	}
	return safeio.SanitizeText(string(buf), 240)
}

func BuildCoreChildEnv(parent []string) []string {
	allowedExact := map[string]bool{
		"PATH":                true,
		"HOME":                true,
		"USER":                true,
		"LANG":                true,
		"TZ":                  true,
		"SSL_CERT_FILE":       true,
		"SSL_CERT_DIR":        true,
		"XRAY_LOCATION_ASSET": true,
		"TMPDIR":              true,
		"GOGC":                true,
		"GOMEMLIMIT":          true,
		"GOMAXPROCS":          true,
	}
	out := make([]string, 0, len(allowedExact))
	for _, entry := range parent {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "WAYGATE_") {
			continue
		}
		if allowedExact[k] || strings.HasPrefix(k, "LC_") {
			out = append(out, entry)
		}
	}
	return out
}

func protoEncodeJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
