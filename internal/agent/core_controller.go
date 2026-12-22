package agent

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
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	// DefaultAgentStatePath is the default persistent state path for active core selection.
	DefaultAgentStatePath = "/var/lib/waygate-agent/state.json"

	persistedStateVersion  = 1
	maxStateFileBytes      = 4096
	coreProbeTimeout       = 5 * time.Second
	activateRollbackWindow = 5 * time.Second
)

type persistedAgentState struct {
	Version        int    `json:"version"`
	ActiveCoreType string `json:"active_core_type"`
	Stopped        bool   `json:"stopped,omitempty"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

// CoreControllerConfig configures a thread-safe multi-core CoreController managing
// none, xray, haproxy, and singbox lifecycles with lazy manager initialization,
// embedded process supervision, and atomic 0600 state persistence.
type CoreControllerConfig struct {
	InitialCoreType string
	StatePath       string
	CoresDir        string
	Supervisor      *ProcessSupervisor
	ErrorLog        *log.Logger
	Clock           func() time.Time

	XrayRunner              XrayRunner
	XrayBin                 string
	XrayConfigPath          string
	XrayLastGoodPath        string
	XrayTempBaseDir         string
	XrayGRPCAddr            string
	XrayGRPCClient          GRPCClient
	XrayUserSyncer          *UserSyncer
	XrayReadinessCheck      func(ctx context.Context) error
	XrayHealthCheckAttempts int
	XrayHealthCheckInterval time.Duration
	XrayManager             *XrayManager

	HAProxyRunner              HAProxyRunner
	HAProxyBin                 string
	HAProxyConfigPath          string
	HAProxyLastGoodPath        string
	HAProxyTempBaseDir         string
	HAProxyHealthCheckAttempts int
	HAProxyHealthCheckInterval time.Duration
	HAProxyManager             *HAProxyManager

	SingboxRunner              SingboxRunner
	SingboxBin                 string
	SingboxConfigPath          string
	SingboxLastGoodPath        string
	SingboxTempBaseDir         string
	SingboxReadinessCheck      func(ctx context.Context) error
	SingboxHealthCheckAttempts int
	SingboxHealthCheckInterval time.Duration
	SingboxManager             *SingboxManager

	// LookPathFn overrides exec.LookPath for deterministic binary detection in tests.
	LookPathFn func(file string) (string, error)
}

// CoreController manages runtime core selection ("none", "xray", "haproxy", "singbox"),
// installed-core detection, serialized switching/stopping, and atomic state persistence.
type CoreController struct {
	cfg       CoreControllerConfig
	statePath string
	errorLog  *log.Logger
	clock     func() time.Time

	opMu            sync.RWMutex
	activeType      string
	stopped         bool
	activeMgr       CoreManager
	noneMgr         *NoneCoreManager
	xrayMgr         *XrayManager
	haproxyMgr      *HAProxyManager
	singboxMgr      *SingboxManager
	ownedGRPCClient io.Closer
	probeCache      coreProbeCache
}

var (
	_ CoreManager                = (*CoreController)(nil)
	_ LiveUserSyncer             = (*CoreController)(nil)
	_ TrafficCollector           = (*CoreController)(nil)
	_ CumulativeTrafficCollector = (*CoreController)(nil)
	_ CoreLifecycleController    = (*CoreController)(nil)
	_ TargetedCoreRestarter      = (*CoreController)(nil)
	_ CoreSwapHooks              = (*CoreController)(nil)
)

// NewCoreController validates cfg, loads persisted state.json if present, and
// initializes only the active CoreManager so startup succeeds in "none" mode
// without requiring Xray or HAProxy binaries or directories.
func NewCoreController(cfg CoreControllerConfig) (*CoreController, error) {
	var cleanStatePath string
	if strings.TrimSpace(cfg.StatePath) != "" {
		var err error
		cleanStatePath, err = validateFilePath(cfg.StatePath)
		if err != nil {
			return nil, fmt.Errorf("agent: state path: %w", err)
		}
	}

	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}

	initialType, stopped, err := resolveStartupCoreState(cleanStatePath, cfg.InitialCoreType)
	if err != nil {
		return nil, err
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}

	noneMgr := NewNoneCoreManager()
	c := &CoreController{
		cfg:        cfg,
		statePath:  cleanStatePath,
		errorLog:   errLog,
		clock:      clock,
		activeType: CoreTypeNone,
		stopped:    stopped,
		activeMgr:  noneMgr,
		noneMgr:    noneMgr,
		xrayMgr:    cfg.XrayManager,
		haproxyMgr: cfg.HAProxyManager,
		singboxMgr: cfg.SingboxManager,
	}

	if initialType != CoreTypeNone {
		mgr, initErr := c.ensureManagerLocked(initialType)
		if initErr != nil {
			_ = c.Close()
			return nil, initErr
		}
		c.activeType = initialType
		c.activeMgr = mgr
	}
	return c, nil
}

func resolveStartupCoreState(statePath, configuredCoreType string) (string, bool, error) {
	// Precedence: persisted state.json (if present and valid) > explicit config > "none".
	persisted, stopped, found, err := loadPersistedCoreState(statePath)
	if err != nil {
		return "", false, err
	}
	if found {
		return persisted, stopped, nil
	}
	if strings.TrimSpace(configuredCoreType) != "" {
		ct, err := NormalizeCoreType(configuredCoreType)
		return ct, false, err
	}
	return CoreTypeNone, false, nil
}

// StartRuntime re-attaches to any surviving supervised core process from proc.json
// or auto-starts the active core on boot when it was not intentionally stopped.
// Errors are logged and never fail agent startup so the control plane remains reachable.
func (c *CoreController) StartRuntime(ctx context.Context) {
	if c == nil || c.cfg.Supervisor == nil {
		return
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()

	expected := c.activeType
	if c.stopped {
		expected = CoreTypeNone
	}
	reattached, err := c.cfg.Supervisor.Reattach(ctx, expected, c.processSpecForCore)
	if err != nil {
		c.errorLog.Printf("core runtime: reattach warning: %s", SanitizeError(err))
	}
	if reattached || c.activeType == CoreTypeNone || c.stopped {
		return
	}
	cfgPath := c.activeConfigPathLocked()
	if !isNonEmptyRegularFile(cfgPath) {
		return
	}
	info := c.probeCoreLocked(ctx, c.activeType, c.activeType)
	if !info.Available {
		return
	}
	startCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, rerr := c.activeMgr.Restart(startCtx, proto.RestartCoreRequest{})
	if rerr != nil {
		c.errorLog.Printf("core runtime: boot auto-start %s failed: %s", c.activeType, SanitizeError(rerr))
	} else if !resp.Restarted && resp.Error != "" {
		c.errorLog.Printf("core runtime: boot auto-start %s failed: %s", c.activeType, SanitizeText(resp.Error, 200))
	}
}

func (c *CoreController) processSpecForCore(coreType string) (CoreProcessSpec, bool) {
	switch coreType {
	case CoreTypeXray:
		if r, ok := c.effectiveXrayRunnerLocked().(*ExecXrayRunner); ok {
			return r.processSpec()
		}
	case CoreTypeSingbox:
		if r, ok := c.effectiveSingboxRunnerLocked().(*ExecSingboxRunner); ok {
			return r.processSpec()
		}
	case CoreTypeHAProxy:
		if r, ok := c.effectiveHAProxyRunnerLocked().(*ExecHAProxyRunner); ok {
			return r.processSpec()
		}
	}
	return CoreProcessSpec{}, false
}

func (c *CoreController) activeConfigPathLocked() string {
	switch c.activeType {
	case CoreTypeXray:
		return c.cfg.XrayConfigPath
	case CoreTypeSingbox:
		return c.cfg.SingboxConfigPath
	case CoreTypeHAProxy:
		return c.cfg.HAProxyConfigPath
	default:
		return ""
	}
}

func isNonEmptyRegularFile(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return false
	}
	return fi.Size() > 0
}

// ConfigureLiveTelemetry attaches gRPC traffic polling and live UserSyncer tracking
// for Xray (both immediately if XrayManager exists and on future lazy initialization).
func (c *CoreController) ConfigureLiveTelemetry(grpcClient GRPCClient, syncer *UserSyncer) error {
	if c == nil {
		return nil
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()

	if grpcClient != nil {
		c.cfg.XrayGRPCClient = grpcClient
	}
	if syncer != nil {
		c.cfg.XrayUserSyncer = syncer
	}
	if c.xrayMgr != nil {
		return c.xrayMgr.ConfigureLiveTelemetry(c.cfg.XrayGRPCClient, c.cfg.XrayUserSyncer)
	}
	return nil
}

// Close releases any internally created gRPC or stats clients owned by CoreController.
func (c *CoreController) Close() error {
	if c == nil {
		return nil
	}
	c.opMu.Lock()
	closer := c.ownedGRPCClient
	c.ownedGRPCClient = nil
	sbMgr := c.singboxMgr
	c.opMu.Unlock()
	var firstErr error
	if closer != nil {
		firstErr = closer.Close()
	}
	if sbMgr != nil {
		if err := sbMgr.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// CoreType returns the currently active core type ("none", "xray", or "haproxy").
func (c *CoreController) CoreType() string {
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	return c.activeType
}

// Capabilities returns the runtime capabilities of the active core with SupportsCoreSwitch enabled.
func (c *CoreController) Capabilities() proto.CoreCapabilities {
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	return c.capabilitiesLocked()
}

func (c *CoreController) capabilitiesLocked() proto.CoreCapabilities {
	caps := c.activeMgr.Capabilities()
	caps.SupportsCoreSwitch = true
	return caps
}

// Status returns the current point-in-time status of the active core.
func (c *CoreController) Status(ctx context.Context) proto.CoreStatus {
	c.opMu.RLock()
	defer c.opMu.RUnlock()

	st := c.activeMgr.Status(ctx)
	caps := c.capabilitiesLocked()
	if st.Capabilities != nil {
		caps = *st.Capabilities
		caps.SupportsCoreSwitch = true
	}
	st.Capabilities = &caps
	return st
}

// GetConfig reads the active core's configuration.
func (c *CoreController) GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error) {
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	return c.activeMgr.GetConfig(ctx)
}

// ValidateConfig validates a candidate configuration against the active core.
func (c *CoreController) ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	return c.activeMgr.ValidateConfig(ctx, req)
}

// ApplyConfig applies a configuration to the active core, serialized against core switches.
func (c *CoreController) ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	resp, err := c.activeMgr.ApplyConfig(ctx, req)
	if err == nil && resp.Applied && !req.NoRestart && c.activeType != CoreTypeNone {
		c.clearStoppedFlagLocked()
	}
	return resp, err
}

// Restart restarts the active core, serialized against core switches.
func (c *CoreController) Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	resp, err := c.activeMgr.Restart(ctx, req)
	if err == nil && resp.Restarted && c.activeType != CoreTypeNone {
		c.clearStoppedFlagLocked()
	}
	return resp, err
}

// RestartForCoreType atomically verifies that the active core matches expectedCoreType
// under the controller's lifecycle lock before restarting, preventing TOCTOU races
// with concurrent Activate calls.
func (c *CoreController) RestartForCoreType(ctx context.Context, expectedCoreType string, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	if err := checkTargetCoreType(expectedCoreType, c.activeType); err != nil {
		return proto.RestartCoreResponse{}, err
	}
	resp, err := c.activeMgr.Restart(ctx, req)
	if err == nil && resp.Restarted && c.activeType != CoreTypeNone {
		c.clearStoppedFlagLocked()
	}
	return resp, err
}

func (c *CoreController) clearStoppedFlagLocked() {
	if !c.stopped {
		return
	}
	if err := savePersistedCoreState(c.statePath, c.activeType, false, c.clock()); err != nil {
		c.errorLog.Printf("core runtime: clear stopped flag failed: %s", SanitizeError(err))
		return
	}
	c.stopped = false
}

// Reload gracefully reloads the active core, serialized against core switches.
func (c *CoreController) Reload(ctx context.Context) (proto.RestartCoreResponse, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	return c.activeMgr.Reload(ctx)
}

// SyncUsers delegates live Xray user synchronization when Xray is the active core.
func (c *CoreController) SyncUsers(ctx context.Context, req proto.SyncUsersRequest) (proto.SyncUsersResponse, error) {
	c.opMu.RLock()
	defer c.opMu.RUnlock()

	if c.activeType != CoreTypeXray {
		return proto.SyncUsersResponse{}, fmt.Errorf("%w: active core_type is %q, not xray", ErrCoreTypeMismatch, c.activeType)
	}
	syncer, ok := c.activeMgr.(LiveUserSyncer)
	if !ok {
		return proto.SyncUsersResponse{}, ErrLiveUserSyncUnavailable
	}
	return syncer.SyncUsers(ctx, req)
}

// CollectTraffic delegates per-user traffic collection to the active core if supported.
func (c *CoreController) CollectTraffic(ctx context.Context) (TrafficMetrics, error) {
	c.opMu.RLock()
	defer c.opMu.RUnlock()

	collector, ok := c.activeMgr.(TrafficCollector)
	if !ok {
		return TrafficMetrics{UserTraffic: []proto.UserTrafficDelta{}}, nil
	}
	return collector.CollectTraffic(ctx)
}

// CollectCumulativeTraffic delegates stateless cumulative per-user traffic collection
// to the active core if supported (returning Supported=false for non-Xray cores).
func (c *CoreController) CollectCumulativeTraffic(ctx context.Context) (CumulativeTrafficMetrics, error) {
	c.opMu.RLock()
	defer c.opMu.RUnlock()

	collector, ok := c.activeMgr.(CumulativeTrafficCollector)
	if !ok {
		return CumulativeTrafficMetrics{}, nil
	}
	return collector.CollectCumulativeTraffic(ctx)
}

// InstalledCores probes the host for supported cores (xray, haproxy, singbox) without mutating state.
func (c *CoreController) InstalledCores(ctx context.Context) []proto.InstalledCoreInfo {
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	return c.installedCoresLocked(ctx)
}

func (c *CoreController) installedCoresLocked(ctx context.Context) []proto.InstalledCoreInfo {
	return []proto.InstalledCoreInfo{
		c.probeCoreLocked(ctx, CoreTypeXray, c.activeType),
		c.probeCoreLocked(ctx, CoreTypeHAProxy, c.activeType),
		c.probeCoreLocked(ctx, CoreTypeSingbox, c.activeType),
	}
}

// Activate switches the active core ("none", "xray", or "haproxy") atomically and
// fail-closed, verifying binary availability, stopping the previous active core if running,
// and persisting the active core selection to state.json (0600, no symlinks).
func (c *CoreController) Activate(ctx context.Context, targetCore string) (proto.ActivateCoreResponse, error) {
	target, err := NormalizeCoreType(targetCore)
	if err != nil {
		return proto.ActivateCoreResponse{}, err
	}

	c.opMu.Lock()
	defer c.opMu.Unlock()

	prevType := c.activeType

	var targetMgr CoreManager
	if target == CoreTypeNone {
		targetMgr = c.noneMgr
	} else {
		info := c.probeCoreLocked(ctx, target, prevType)
		if !info.Available {
			return proto.ActivateCoreResponse{}, fmt.Errorf("%w: %s binary is not installed or executable", ErrCoreUnavailable, target)
		}
		targetMgr, err = c.ensureManagerLocked(target)
		if err != nil {
			return proto.ActivateCoreResponse{}, err
		}
	}

	if target == prevType {
		if err := savePersistedCoreState(c.statePath, target, c.stopped, c.clock()); err != nil {
			return proto.ActivateCoreResponse{}, err
		}
		return c.buildActivateResponseLocked(ctx, target, prevType, false), nil
	}

	stoppedPrevious, err := c.stopPreviousIfRunningLocked(ctx, prevType)
	if err != nil {
		return proto.ActivateCoreResponse{}, err
	}

	if err := savePersistedCoreState(c.statePath, target, false, c.clock()); err != nil {
		// Fail closed: keep previous active core and attempt best-effort restart if we stopped it.
		if stoppedPrevious {
			c.rollbackRestartLocked(ctx, prevType)
		}
		return proto.ActivateCoreResponse{}, err
	}

	c.activeType = target
	c.stopped = false
	c.activeMgr = targetMgr
	return c.buildActivateResponseLocked(ctx, target, prevType, stoppedPrevious), nil
}

// Stop stops the currently active core process without changing active core_type,
// persisting stopped=true so agent restarts do not auto-start an intentionally stopped core.
func (c *CoreController) Stop(ctx context.Context) (proto.StopCoreResponse, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	if c.activeType == CoreTypeNone {
		return proto.StopCoreResponse{
			Stopped:  true,
			CoreType: CoreTypeNone,
		}, nil
	}
	if err := c.stopCoreLocked(ctx, c.activeType); err != nil {
		c.errorLog.Printf("core runtime: stop %s failed: %s", c.activeType, SanitizeError(err))
		resp := proto.StopCoreResponse{
			Stopped:  false,
			CoreType: c.activeType,
			Error:    SanitizeError(err),
		}
		if errors.Is(err, ErrUnsupportedCoreOperation) {
			return resp, err
		}
		return resp, nil
	}
	if err := savePersistedCoreState(c.statePath, c.activeType, true, c.clock()); err != nil {
		c.errorLog.Printf("core runtime: persist stopped flag failed: %s", SanitizeError(err))
	} else {
		c.stopped = true
	}
	return proto.StopCoreResponse{
		Stopped:  true,
		CoreType: c.activeType,
	}, nil
}

// ExecuteUnderLock serializes managed core binary swaps and restarts under CoreController's
// exclusive lifecycle lock, preventing races with ApplyConfig, Restart, Activate, and Stop.
func (c *CoreController) ExecuteUnderLock(_ context.Context, fn func(sctx CoreSwapContext) error) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	return fn(&coreControllerSwapCtx{ctrl: c})
}

type coreControllerSwapCtx struct {
	ctrl *CoreController
}

func (s *coreControllerSwapCtx) IsXrayActiveAndRunning(ctx context.Context) bool {
	return s.IsCoreActiveAndRunning(ctx, CoreTypeXray)
}

func (s *coreControllerSwapCtx) RestartAndVerifyXray(ctx context.Context) error {
	return s.RestartAndVerifyCore(ctx, CoreTypeXray)
}

func (s *coreControllerSwapCtx) RestartXrayOnly(ctx context.Context) error {
	return s.RestartCoreOnly(ctx, CoreTypeXray)
}

func (s *coreControllerSwapCtx) IsCoreActiveAndRunning(ctx context.Context, coreType string) bool {
	return s.ctrl.activeType == coreType && s.ctrl.isCoreRunningLocked(ctx, coreType)
}

func (s *coreControllerSwapCtx) RestartAndVerifyCore(ctx context.Context, coreType string) error {
	if coreType == CoreTypeSingbox {
		return s.restartSingbox(ctx, true)
	}
	if s.ctrl.xrayMgr != nil {
		resp, err := s.ctrl.xrayMgr.Restart(ctx, proto.RestartCoreRequest{})
		if err != nil {
			return err
		}
		if !resp.Restarted {
			if resp.Error != "" {
				return errors.New(resp.Error)
			}
			return errors.New("xray restart failed")
		}
		return nil
	}
	runner := s.ctrl.effectiveXrayRunnerLocked()
	if runner == nil {
		return ErrCoreUnavailable
	}
	if err := runner.Restart(ctx); err != nil {
		return err
	}
	running, err := runner.IsRunning(ctx)
	if err != nil {
		return err
	}
	if !running {
		return errors.New("xray service is not active after restart")
	}
	return nil
}

func (s *coreControllerSwapCtx) RestartCoreOnly(ctx context.Context, coreType string) error {
	if coreType == CoreTypeSingbox {
		return s.restartSingbox(ctx, false)
	}
	if s.ctrl.xrayMgr != nil {
		resp, err := s.ctrl.xrayMgr.Restart(ctx, proto.RestartCoreRequest{})
		if err != nil {
			return err
		}
		if !resp.Restarted {
			if resp.Error != "" {
				return errors.New(resp.Error)
			}
			return errors.New("xray rollback restart failed")
		}
		return nil
	}
	runner := s.ctrl.effectiveXrayRunnerLocked()
	if runner == nil {
		return nil
	}
	return runner.Restart(ctx)
}

func (s *coreControllerSwapCtx) restartSingbox(ctx context.Context, verify bool) error {
	if s.ctrl.singboxMgr != nil {
		resp, err := s.ctrl.singboxMgr.Restart(ctx, proto.RestartCoreRequest{})
		if err != nil {
			return err
		}
		if !resp.Restarted {
			if resp.Error != "" {
				return errors.New(resp.Error)
			}
			return errors.New("singbox restart failed")
		}
		return nil
	}
	runner := s.ctrl.effectiveSingboxRunnerLocked()
	if runner == nil {
		if !verify {
			return nil
		}
		return ErrCoreUnavailable
	}
	if err := runner.Restart(ctx); err != nil {
		return err
	}
	if !verify {
		return nil
	}
	running, err := runner.IsRunning(ctx)
	if err != nil {
		return err
	}
	if !running {
		return errors.New("singbox service is not active after restart")
	}
	return nil
}

func (c *CoreController) buildActivateResponseLocked(
	ctx context.Context,
	target, prevType string,
	stoppedPrevious bool,
) proto.ActivateCoreResponse {
	installed := c.installedCoresLocked(ctx)
	var coreVersion string
	if target != CoreTypeNone {
		for _, item := range installed {
			if item.Type == target {
				coreVersion = item.Version
				break
			}
		}
	}
	caps := c.capabilitiesLocked()
	return proto.ActivateCoreResponse{
		CoreType:         target,
		PreviousCoreType: prevType,
		StoppedPrevious:  stoppedPrevious,
		Active:           true,
		CoreVersion:      coreVersion,
		Capabilities:     &caps,
		InstalledCores:   installed,
	}
}

func (c *CoreController) stopPreviousIfRunningLocked(ctx context.Context, prevType string) (bool, error) {
	if prevType == CoreTypeNone {
		return false, nil
	}
	wasRunning := c.isCoreRunningLocked(ctx, prevType)
	// Always call stopCoreLocked even when not currently running so any pending
	// crash-backoff auto-restart timer for prevType is unconditionally canceled.
	if err := c.stopCoreLocked(ctx, prevType); err != nil {
		if wasRunning || !errors.Is(err, ErrUnsupportedCoreOperation) {
			return false, fmt.Errorf("agent: stop previous core %s: %w", prevType, err)
		}
		return false, nil
	}
	return wasRunning, nil
}

func (c *CoreController) rollbackRestartLocked(ctx context.Context, prevType string) {
	mgr := c.managerForTypeLocked(prevType)
	if mgr == nil {
		return
	}
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), activateRollbackWindow)
	defer cancel()
	_, _ = mgr.Restart(rbCtx, proto.RestartCoreRequest{})
}

func (c *CoreController) managerForTypeLocked(coreType string) CoreManager {
	switch coreType {
	case CoreTypeXray:
		if c.xrayMgr != nil {
			return c.xrayMgr
		}
	case CoreTypeHAProxy:
		if c.haproxyMgr != nil {
			return c.haproxyMgr
		}
	case CoreTypeSingbox:
		if c.singboxMgr != nil {
			return c.singboxMgr
		}
	case CoreTypeNone:
		return c.noneMgr
	}
	return nil
}

func (c *CoreController) isCoreRunningLocked(ctx context.Context, coreType string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, coreProbeTimeout)
	defer cancel()

	switch coreType {
	case CoreTypeXray:
		runner := c.effectiveXrayRunnerLocked()
		if runner == nil {
			return false
		}
		running, err := runner.IsRunning(probeCtx)
		return err == nil && running
	case CoreTypeHAProxy:
		runner := c.effectiveHAProxyRunnerLocked()
		if runner == nil {
			return false
		}
		running, err := runner.IsRunning(probeCtx)
		return err == nil && running
	case CoreTypeSingbox:
		runner := c.effectiveSingboxRunnerLocked()
		if runner == nil {
			return false
		}
		running, err := runner.IsRunning(probeCtx)
		return err == nil && running
	default:
		return false
	}
}

func (c *CoreController) stopCoreLocked(ctx context.Context, coreType string) error {
	switch coreType {
	case CoreTypeNone:
		return nil
	case CoreTypeXray:
		if c.xrayMgr != nil {
			return c.xrayMgr.Stop(ctx)
		}
		if stopper, ok := c.cfg.XrayRunner.(ServiceStopper); ok {
			return stopper.Stop(ctx)
		}
		return fmt.Errorf("%w: xray runner does not support stop", ErrUnsupportedCoreOperation)
	case CoreTypeHAProxy:
		if c.haproxyMgr != nil {
			return c.haproxyMgr.Stop(ctx)
		}
		if stopper, ok := c.cfg.HAProxyRunner.(ServiceStopper); ok {
			return stopper.Stop(ctx)
		}
		return fmt.Errorf("%w: haproxy runner does not support stop", ErrUnsupportedCoreOperation)
	case CoreTypeSingbox:
		if c.singboxMgr != nil {
			return c.singboxMgr.Stop(ctx)
		}
		if stopper, ok := c.cfg.SingboxRunner.(ServiceStopper); ok {
			return stopper.Stop(ctx)
		}
		return fmt.Errorf("%w: singbox runner does not support stop", ErrUnsupportedCoreOperation)
	default:
		return fmt.Errorf("%w: %s", ErrInvalidCoreType, coreType)
	}
}

func (c *CoreController) ensureManagerLocked(coreType string) (CoreManager, error) {
	switch coreType {
	case CoreTypeNone:
		return c.noneMgr, nil
	case CoreTypeXray:
		return c.ensureXrayManagerLocked()
	case CoreTypeHAProxy:
		return c.ensureHAProxyManagerLocked()
	case CoreTypeSingbox:
		return c.ensureSingboxManagerLocked()
	default:
		return nil, fmt.Errorf("%w: %s", ErrInvalidCoreType, coreType)
	}
}

func (c *CoreController) ensureXrayManagerLocked() (*XrayManager, error) {
	if c.xrayMgr != nil {
		return c.xrayMgr, nil
	}
	if c.cfg.XrayRunner == nil {
		return nil, fmt.Errorf("%w: xray runner is not configured", ErrCoreUnavailable)
	}

	grpcClient := c.cfg.XrayGRPCClient
	var newlyOwned io.Closer
	if grpcClient == nil && strings.TrimSpace(c.cfg.XrayGRPCAddr) != "" {
		cli, err := NewXrayGRPCClient(c.cfg.XrayGRPCAddr)
		if err != nil {
			return nil, err
		}
		grpcClient = cli
		newlyOwned = cli
	}

	readiness := c.cfg.XrayReadinessCheck
	if readiness == nil && grpcClient != nil {
		gc := grpcClient
		readiness = func(ctx context.Context) error {
			_, qerr := gc.QueryUserTraffic(ctx, false)
			return qerr
		}
	}

	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          c.cfg.XrayConfigPath,
		LastGoodPath:        c.cfg.XrayLastGoodPath,
		TempBaseDir:         c.cfg.XrayTempBaseDir,
		Runner:              c.cfg.XrayRunner,
		GRPCClient:          grpcClient,
		UserSyncer:          c.cfg.XrayUserSyncer,
		ReadinessCheck:      readiness,
		HealthCheckAttempts: c.cfg.XrayHealthCheckAttempts,
		HealthCheckInterval: c.cfg.XrayHealthCheckInterval,
	})
	if err != nil {
		if newlyOwned != nil {
			_ = newlyOwned.Close()
		}
		return nil, err
	}
	if newlyOwned != nil {
		c.ownedGRPCClient = newlyOwned
	}
	c.xrayMgr = mgr
	return mgr, nil
}

func (c *CoreController) ensureHAProxyManagerLocked() (*HAProxyManager, error) {
	if c.haproxyMgr != nil {
		return c.haproxyMgr, nil
	}
	if c.cfg.HAProxyRunner == nil {
		return nil, fmt.Errorf("%w: haproxy runner is not configured", ErrCoreUnavailable)
	}
	mgr, err := NewHAProxyManager(HAProxyManagerConfig{
		ConfigPath:          c.cfg.HAProxyConfigPath,
		LastGoodPath:        c.cfg.HAProxyLastGoodPath,
		TempBaseDir:         c.cfg.HAProxyTempBaseDir,
		Runner:              c.cfg.HAProxyRunner,
		HealthCheckAttempts: c.cfg.HAProxyHealthCheckAttempts,
		HealthCheckInterval: c.cfg.HAProxyHealthCheckInterval,
	})
	if err != nil {
		return nil, err
	}
	c.haproxyMgr = mgr
	return mgr, nil
}

func (c *CoreController) effectiveXrayRunnerLocked() XrayRunner {
	if c.xrayMgr != nil && c.xrayMgr.runner != nil {
		return c.xrayMgr.runner
	}
	return c.cfg.XrayRunner
}

func (c *CoreController) effectiveHAProxyRunnerLocked() HAProxyRunner {
	if c.haproxyMgr != nil && c.haproxyMgr.runner != nil {
		return c.haproxyMgr.runner
	}
	return c.cfg.HAProxyRunner
}

func (c *CoreController) ensureSingboxManagerLocked() (*SingboxManager, error) {
	if c.singboxMgr != nil {
		return c.singboxMgr, nil
	}
	if c.cfg.SingboxRunner == nil {
		return nil, fmt.Errorf("%w: singbox runner is not configured", ErrCoreUnavailable)
	}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          c.cfg.SingboxConfigPath,
		LastGoodPath:        c.cfg.SingboxLastGoodPath,
		TempBaseDir:         c.cfg.SingboxTempBaseDir,
		Runner:              c.cfg.SingboxRunner,
		ReadinessCheck:      c.cfg.SingboxReadinessCheck,
		HealthCheckAttempts: c.cfg.SingboxHealthCheckAttempts,
		HealthCheckInterval: c.cfg.SingboxHealthCheckInterval,
	})
	if err != nil {
		return nil, err
	}
	c.singboxMgr = mgr
	return mgr, nil
}

func (c *CoreController) effectiveSingboxRunnerLocked() SingboxRunner {
	if c.singboxMgr != nil && c.singboxMgr.runner != nil {
		return c.singboxMgr.runner
	}
	return c.cfg.SingboxRunner
}

type coreProbeDeps struct {
	coreType      string
	binToken      string
	isExec        bool
	isRunningFn   func(context.Context) (bool, error)
	versionFn     func(context.Context) (string, error)
	versionTagsFn func(context.Context) (string, *proto.CoreBuildTags, error)
}

type coreProbeRunner interface {
	IsRunning(context.Context) (bool, error)
	Version(context.Context) (string, error)
}

func (c *CoreController) probeDepsLocked(coreType string) (coreProbeDeps, bool) {
	switch coreType {
	case CoreTypeXray:
		runner := c.effectiveXrayRunnerLocked()
		if runner == nil {
			return coreProbeDeps{}, false
		}
		_, isExec := runner.(*ExecXrayRunner)
		return buildCoreProbeDeps(
			CoreTypeXray, c.cfg.XrayBin, runner, isExec, c.cfg.CoresDir,
			ResolveManagedXrayBinary, parseXrayVersionOutput,
		), true
	case CoreTypeHAProxy:
		runner := c.effectiveHAProxyRunnerLocked()
		if runner == nil {
			return coreProbeDeps{}, false
		}
		_, isExec := runner.(*ExecHAProxyRunner)
		return buildCoreProbeDeps(
			CoreTypeHAProxy, c.cfg.HAProxyBin, runner, isExec, "",
			nil, nil,
		), true
	case CoreTypeSingbox:
		runner := c.effectiveSingboxRunnerLocked()
		if runner == nil {
			return coreProbeDeps{}, false
		}
		execRunner, isExec := runner.(*ExecSingboxRunner)
		deps := buildCoreProbeDeps(
			CoreTypeSingbox, c.cfg.SingboxBin, runner, isExec, c.cfg.CoresDir,
			ResolveManagedSingboxBinary, parseSingboxVersionOutput,
		)
		deps.versionTagsFn = buildSingboxVersionTagsProbeFn(execRunner, runner, deps.binToken, deps.versionFn)
		return deps, true
	default:
		return coreProbeDeps{}, false
	}
}

func buildCoreProbeDeps(
	coreType, cfgBin string,
	runner coreProbeRunner,
	isExec bool,
	coresDir string,
	resolveManagedFn func(string) (string, bool),
	parseVerFn func(string) string,
) coreProbeDeps {
	bin := strings.TrimSpace(cfgBin)
	if bp, ok := runner.(BinaryPathProvider); ok && strings.TrimSpace(bp.BinaryPath()) != "" {
		bin = strings.TrimSpace(bp.BinaryPath())
	}
	versionFn := runner.Version
	if resolveManagedFn != nil {
		if managedBin, ok := resolveManagedFn(coresDir); ok {
			prevBin := bin
			bin = managedBin
			if isExec && managedBin != prevBin {
				versionFn = func(vctx context.Context) (string, error) {
					out, err := runBoundedCommand(vctx, coreProbeTimeout, managedBin, "version")
					if err != nil {
						return "", err
					}
					return parseVerFn(out), nil
				}
			}
		}
	}
	return coreProbeDeps{
		coreType:    coreType,
		binToken:    bin,
		isExec:      isExec,
		isRunningFn: runner.IsRunning,
		versionFn:   versionFn,
	}
}

func (c *CoreController) probeCoreLocked(ctx context.Context, coreType, activeType string) proto.InstalledCoreInfo {
	hasManagedBinary := false
	switch coreType {
	case CoreTypeXray:
		_, hasManagedBinary = ResolveManagedXrayBinary(c.cfg.CoresDir)
	case CoreTypeSingbox:
		_, hasManagedBinary = ResolveManagedSingboxBinary(c.cfg.CoresDir)
	}
	info := proto.InstalledCoreInfo{
		Type:    coreType,
		Managed: activeType == coreType || hasManagedBinary,
	}
	deps, ok := c.probeDepsLocked(coreType)
	if !ok {
		return info
	}

	runningCtx, cancelRunning := context.WithTimeout(ctx, coreProbeTimeout)
	if active, err := deps.isRunningFn(runningCtx); err == nil {
		info.ServiceActive = active
	}
	cancelRunning()

	versionCtx, cancelVersion := context.WithTimeout(ctx, coreProbeTimeout)
	defer cancelVersion()

	if deps.isExec || c.cfg.LookPathFn != nil {
		c.probeResolvedCoreLocked(versionCtx, coreType, deps, &info)
		return info
	}

	// Non-exec test runners without LookPathFn: rely on runner.Version directly.
	ver, tags, verr := runCoreVersionTagsProbe(versionCtx, deps)
	if verr != nil || strings.TrimSpace(ver) == "" {
		return info
	}
	info.Available = true
	info.Version = ver
	info.BinaryPath = deps.binToken
	info.BuildTags = tags
	return info
}

func (c *CoreController) probeResolvedCoreLocked(
	ctx context.Context,
	coreType string,
	deps coreProbeDeps,
	info *proto.InstalledCoreInfo,
) {
	lookPath := c.cfg.LookPathFn
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if deps.binToken == "" || validateExecutableToken(deps.binToken) != nil {
		return
	}
	resolved, lerr := lookPath(deps.binToken)
	if lerr != nil {
		return
	}
	info.BinaryPath = resolved

	var (
		id     binaryStatIdentity
		statOK bool
	)
	if deps.isExec {
		id, statOK = statResolvedBinaryIdentity(resolved)
		if statOK {
			if ver, tags, hit := c.probeCache.Lookup(coreType, resolved, id); hit {
				info.Available = true
				info.Version = ver
				info.BuildTags = tags
				return
			}
		}
	}
	ver, tags, verr := runCoreVersionTagsProbe(ctx, deps)
	if verr != nil {
		return
	}
	if deps.isExec && statOK {
		c.probeCache.Store(coreType, resolved, id, ver, tags)
	}
	info.Available = true
	info.Version = ver
	info.BuildTags = tags
}

func runCoreVersionTagsProbe(ctx context.Context, deps coreProbeDeps) (string, *proto.CoreBuildTags, error) {
	if deps.versionTagsFn != nil {
		return deps.versionTagsFn(ctx)
	}
	ver, err := deps.versionFn(ctx)
	return ver, nil, err
}

func buildSingboxVersionTagsProbeFn(
	execRunner *ExecSingboxRunner,
	runner SingboxRunner,
	binToken string,
	fallbackVersionFn func(context.Context) (string, error),
) func(context.Context) (string, *proto.CoreBuildTags, error) {
	if execRunner != nil && strings.TrimSpace(binToken) != "" {
		if strings.TrimSpace(binToken) == strings.TrimSpace(execRunner.BinaryPath()) {
			return func(vctx context.Context) (string, *proto.CoreBuildTags, error) {
				ver, tags, err := execRunner.VersionAndBuildTags(vctx)
				if err != nil {
					return "", nil, err
				}
				return ver, &proto.CoreBuildTags{
					Known:       tags.Known,
					HasV2RayAPI: tags.HasV2RayAPI,
					HasClashAPI: tags.HasClashAPI,
				}, nil
			}
		}
		return func(vctx context.Context) (string, *proto.CoreBuildTags, error) {
			out, err := runBoundedCommand(vctx, coreProbeTimeout, binToken, "version")
			if err != nil {
				return "", nil, err
			}
			ver, tags := parseSingboxVersionAndBuildTags(out)
			return ver, &proto.CoreBuildTags{
				Known:       tags.Known,
				HasV2RayAPI: tags.HasV2RayAPI,
				HasClashAPI: tags.HasClashAPI,
			}, nil
		}
	}
	if inspector, ok := runner.(SingboxVersionTagsInspector); ok {
		return func(vctx context.Context) (string, *proto.CoreBuildTags, error) {
			ver, tags, err := inspector.VersionAndBuildTags(vctx)
			if err != nil {
				return "", nil, err
			}
			return ver, &proto.CoreBuildTags{
				Known:       tags.Known,
				HasV2RayAPI: tags.HasV2RayAPI,
				HasClashAPI: tags.HasClashAPI,
			}, nil
		}
	}
	inspector, ok := runner.(SingboxBuildTagInspector)
	if !ok {
		return nil
	}
	return func(vctx context.Context) (string, *proto.CoreBuildTags, error) {
		ver, err := fallbackVersionFn(vctx)
		if err != nil {
			return "", nil, err
		}
		tags, terr := inspector.BuildTags(vctx)
		if terr == nil {
			return ver, &proto.CoreBuildTags{
				Known:       tags.Known,
				HasV2RayAPI: tags.HasV2RayAPI,
				HasClashAPI: tags.HasClashAPI,
			}, nil
		}
		return ver, nil, nil
	}
}

func loadPersistedCoreState(statePath string) (string, bool, bool, error) {
	if strings.TrimSpace(statePath) == "" {
		return "", false, false, nil
	}
	data, err := readFileNoSymlinkWithMaxPerm(statePath, maxStateFileBytes, fileMode)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, false, nil
		}
		return "", false, false, fmt.Errorf("agent: read state file: %w", err)
	}
	var st persistedAgentState
	if err := proto.DecodeStrict(bytes.NewReader(data), &st, maxStateFileBytes); err != nil {
		return "", false, false, fmt.Errorf("agent: parse state file: %w", err)
	}
	if st.Version != persistedStateVersion {
		return "", false, false, fmt.Errorf("agent: unsupported state file version %d", st.Version)
	}
	coreType, err := NormalizeCoreType(st.ActiveCoreType)
	if err != nil {
		return "", false, false, fmt.Errorf("agent: invalid state file core_type: %w", err)
	}
	return coreType, st.Stopped, true, nil
}

func savePersistedCoreState(statePath, coreType string, stopped bool, now time.Time) error {
	if strings.TrimSpace(statePath) == "" {
		return nil
	}
	payload := persistedAgentState{
		Version:        persistedStateVersion,
		ActiveCoreType: coreType,
		Stopped:        stopped,
		UpdatedAt:      now.UTC().Format(time.RFC3339),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("agent: encode state file: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomicWithMode(statePath, data, dirMode, fileMode); err != nil {
		return fmt.Errorf("agent: persist state file: %w", err)
	}
	return nil
}
