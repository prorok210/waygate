package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// XrayInstanceInspector is an optional interface that an XrayRunner may implement
// to expose a unique runtime instance identifier for the active Xray process
// (such as systemd InvocationID + MainPID + start timestamp), enabling detection
// of external Xray restarts or crashes.
type XrayInstanceInspector interface {
	InstanceID(ctx context.Context) (string, error)
}

// ExecXrayRunnerConfig configures the real exec/systemd XrayRunner implementation.
type ExecXrayRunnerConfig struct {
	XrayBin        string
	SystemctlBin   string
	ServiceName    string
	CommandTimeout time.Duration
}

// ExecXrayRunner executes native xray validation/version commands and manages the systemd unit.
type ExecXrayRunner struct {
	xrayBin        string
	systemctlBin   string
	serviceName    string
	commandTimeout time.Duration
}

// NewExecXrayRunner validates cfg and constructs an ExecXrayRunner.
func NewExecXrayRunner(cfg ExecXrayRunnerConfig) (*ExecXrayRunner, error) {
	if strings.TrimSpace(cfg.XrayBin) == "" {
		cfg.XrayBin = "xray"
	}
	if strings.TrimSpace(cfg.SystemctlBin) == "" {
		cfg.SystemctlBin = "systemctl"
	}
	if strings.TrimSpace(cfg.ServiceName) == "" {
		cfg.ServiceName = "xray"
	}
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = defaultExecTimeout
	}

	if err := validateExecutableToken(cfg.XrayBin); err != nil {
		return nil, fmt.Errorf("%w: xray binary: %w", ErrInvalidRunnerConfig, err)
	}
	if err := validateExecutableToken(cfg.SystemctlBin); err != nil {
		return nil, fmt.Errorf("%w: systemctl binary: %w", ErrInvalidRunnerConfig, err)
	}
	if err := validateServiceName(cfg.ServiceName); err != nil {
		return nil, fmt.Errorf("%w: service name: %w", ErrInvalidRunnerConfig, err)
	}

	return &ExecXrayRunner{
		xrayBin:        cfg.XrayBin,
		systemctlBin:   cfg.SystemctlBin,
		serviceName:    cfg.ServiceName,
		commandTimeout: cfg.CommandTimeout,
	}, nil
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
	out, err := r.runBounded(ctx, r.xrayBin, "run", "-test", "-c", clean)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("xray config test failed: %s", msg)
		}
		return fmt.Errorf("xray config test failed: %w", err)
	}
	return nil
}

// Restart restarts the configured systemd service for Xray.
func (r *ExecXrayRunner) Restart(ctx context.Context) error {
	out, err := r.runBounded(ctx, r.systemctlBin, "restart", r.serviceName)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("xray service restart failed: %s", msg)
		}
		return fmt.Errorf("xray service restart failed: %w", err)
	}
	return nil
}

// IsRunning checks whether the configured Xray systemd service is active.
func (r *ExecXrayRunner) IsRunning(ctx context.Context) (bool, error) {
	_, err := r.runBounded(ctx, r.systemctlBin, "is-active", "--quiet", r.serviceName)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, err
}

// Version parses the installed Xray version via `xray version`.
func (r *ExecXrayRunner) Version(ctx context.Context) (string, error) {
	out, err := r.runBounded(ctx, r.xrayBin, "version")
	if err != nil {
		return "", fmt.Errorf("xray version failed: %w", err)
	}
	return parseXrayVersionOutput(out), nil
}

// InstanceID inspects the configured Xray systemd unit for a unique runtime
// invocation identity (InvocationID, MainPID, ExecMainStartTimestampMonotonic)
// so callers can detect external Xray crashes/restarts.
func (r *ExecXrayRunner) InstanceID(ctx context.Context) (string, error) {
	out, err := r.runBounded(
		ctx,
		r.systemctlBin,
		"show",
		"-p", "InvocationID",
		"-p", "MainPID",
		"-p", "ExecMainStartTimestampMonotonic",
		r.serviceName,
	)
	if err != nil {
		return "", fmt.Errorf("xray instance inspect failed: %w", err)
	}
	return parseSystemdInstanceID(out), nil
}

func parseSystemdInstanceID(out string) string {
	var invID, mainPID, startMono string
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "InvocationID":
			invID = v
		case "MainPID":
			mainPID = v
		case "ExecMainStartTimestampMonotonic":
			startMono = v
		}
	}
	if mainPID == "" || mainPID == "0" {
		return ""
	}
	return SanitizeText(fmt.Sprintf("%s:%s:%s", invID, mainPID, startMono), 160)
}

func (r *ExecXrayRunner) runBounded(ctx context.Context, bin string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, r.commandTimeout)
	defer cancel()

	//nolint:gosec // G204: bin and args are validated against strict executable, service-name, and symlink-checked path rules
	cmd := exec.CommandContext(runCtx, bin, args...)
	var out limitedBuffer
	out.limit = maxExecOutputBytes
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}

func parseXrayVersionOutput(out string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) >= 2 && strings.EqualFold(fields[0], "xray") {
		return SanitizeText(fields[1], 64)
	}
	return SanitizeText(firstLine, 64)
}

func validateExecutableToken(s string) error {
	if strings.TrimSpace(s) == "" || strings.TrimSpace(s) != s || containsControl(s) || strings.ContainsRune(s, 0) {
		return errors.New("must be non-empty without control characters")
	}
	return nil
}

func validateServiceName(s string) error {
	if s == "" || len(s) > 128 || strings.HasPrefix(s, "-") {
		return errors.New("must be 1..128 chars and not start with '-'")
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '@' {
			continue
		}
		return errors.New("contains forbidden characters")
	}
	return nil
}

// XrayManagerConfig configures XrayManager.
type XrayManagerConfig struct {
	ConfigPath          string
	LastGoodPath        string
	AllowGroupRead      bool
	Runner              XrayRunner
	HealthCheckAttempts int
	HealthCheckInterval time.Duration
	ReadinessCheck      func(ctx context.Context) error
	ReadinessTimeout    time.Duration
	RollbackTimeout     time.Duration
	OnConfigApplied     func(inbounds map[string][]proto.XrayUser)
}

// XrayStatus captures a point-in-time summary of the managed Xray state.
type XrayStatus struct {
	XrayVersion    string
	XrayRunning    bool
	ConfigHash     string
	ActiveInbounds []string
}

// XrayManager handles fail-closed atomic Xray config application, validation,
// service restarts, and automatic rollback to last-good.json.
type XrayManager struct {
	configPath           string
	lastGoodPath         string
	dirPerm              os.FileMode
	filePerm             os.FileMode
	runner               XrayRunner
	healthCheckAttempts  int
	healthCheckInterval  time.Duration
	readinessCheck       func(ctx context.Context) error
	readinessTimeout     time.Duration
	rollbackTimeout      time.Duration
	onConfigApplied      func(inbounds map[string][]proto.XrayUser)
	extraOnConfigApplied []func(inbounds map[string][]proto.XrayUser)

	applyMu sync.RWMutex

	stateMu        sync.RWMutex
	activeHash     string
	activeInbounds []string
}

// NewXrayManager validates cfg, ensures the config directory exists with mode 0700
// (or 0750 when AllowGroupRead is enabled) without following symlinks, and loads
// any pre-existing config metadata.
func NewXrayManager(cfg XrayManagerConfig) (*XrayManager, error) {
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: runner is required", ErrInvalidRunnerConfig)
	}
	cleanConfigPath, cleanLastGoodPath, err := resolveXrayManagerPaths(cfg)
	if err != nil {
		return nil, err
	}

	maxDirPerm, maxFilePerm := resolveXrayPerms(cfg.AllowGroupRead)
	if err := ensureXrayManagerDirs(cleanConfigPath, cleanLastGoodPath, maxDirPerm); err != nil {
		return nil, err
	}

	m := newXrayManagerInstance(cfg, cleanConfigPath, cleanLastGoodPath, maxDirPerm, maxFilePerm)
	if err := m.loadPreexistingConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

func resolveXrayManagerPaths(cfg XrayManagerConfig) (string, string, error) {
	cleanConfigPath, err := validateFilePath(cfg.ConfigPath)
	if err != nil {
		return "", "", fmt.Errorf("agent: config path: %w", err)
	}
	lastGoodPath := cfg.LastGoodPath
	if strings.TrimSpace(lastGoodPath) == "" {
		lastGoodPath = filepath.Join(filepath.Dir(cleanConfigPath), "last-good.json")
	}
	cleanLastGoodPath, err := validateFilePath(lastGoodPath)
	if err != nil {
		return "", "", fmt.Errorf("agent: last-good path: %w", err)
	}
	if cleanConfigPath == cleanLastGoodPath {
		return "", "", fmt.Errorf("%w: config_path and last_good_path must differ", ErrInvalidPath)
	}
	return cleanConfigPath, cleanLastGoodPath, nil
}

func resolveXrayPerms(allowGroupRead bool) (os.FileMode, os.FileMode) {
	if allowGroupRead {
		return groupReadDirMode, groupReadFileMode
	}
	return dirMode, fileMode
}

func ensureXrayManagerDirs(cleanConfigPath, cleanLastGoodPath string, maxDirPerm os.FileMode) error {
	if err := checkNoSymlinkPath(cleanConfigPath, true); err != nil {
		return err
	}
	if err := checkNoSymlinkPath(cleanLastGoodPath, true); err != nil {
		return err
	}
	if err := ensureDirNoSymlinkWithMaxPerm(filepath.Dir(cleanConfigPath), maxDirPerm); err != nil {
		return err
	}
	return ensureDirNoSymlinkWithMaxPerm(filepath.Dir(cleanLastGoodPath), maxDirPerm)
}

func newXrayManagerInstance(
	cfg XrayManagerConfig,
	cleanConfigPath, cleanLastGoodPath string,
	maxDirPerm, maxFilePerm os.FileMode,
) *XrayManager {
	attempts := cfg.HealthCheckAttempts
	if attempts <= 0 && cfg.ReadinessCheck == nil {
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
	return &XrayManager{
		configPath:          cleanConfigPath,
		lastGoodPath:        cleanLastGoodPath,
		dirPerm:             maxDirPerm,
		filePerm:            maxFilePerm,
		runner:              cfg.Runner,
		healthCheckAttempts: attempts,
		healthCheckInterval: interval,
		readinessCheck:      cfg.ReadinessCheck,
		readinessTimeout:    readinessTimeout,
		rollbackTimeout:     rollbackTimeout,
		onConfigApplied:     cfg.OnConfigApplied,
	}
}

func (m *XrayManager) loadPreexistingConfig() error {
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	inbounds, usersByTag, perr := parseXrayConfigMetadata(data)
	if perr == nil {
		m.activeHash = sha256Hex(data)
		m.activeInbounds = inbounds
		m.notifyConfigApplied(usersByTag)
		// Seed last-good.json if absent so the first apply always has a rollback baseline.
		if _, lerr := os.Lstat(m.lastGoodPath); errors.Is(lerr, os.ErrNotExist) {
			return writeFileAtomicWithMode(m.lastGoodPath, data, m.dirPerm, m.filePerm)
		}
	}
	return nil
}

// SetOnConfigApplied registers a callback invoked whenever active config state changes
// (after successful apply, restart, or rollback) if no callback is already set.
func (m *XrayManager) SetOnConfigApplied(fn func(inbounds map[string][]proto.XrayUser)) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	if m.onConfigApplied == nil {
		m.onConfigApplied = fn
	}
}

// AddOnConfigApplied registers an additional listener invoked whenever active config
// state changes (after successful apply, restart, or rollback).
func (m *XrayManager) AddOnConfigApplied(fn func(inbounds map[string][]proto.XrayUser)) {
	if fn == nil {
		return
	}
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	m.extraOnConfigApplied = append(m.extraOnConfigApplied, fn)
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
	m.applyMu.RLock()
	return m.applyMu.RUnlock
}

// InstanceID queries the underlying XrayRunner for the active Xray instance
// identifier if the runner implements XrayInstanceInspector.
func (m *XrayManager) InstanceID(ctx context.Context) (string, error) {
	inspector, ok := m.runner.(XrayInstanceInspector)
	if !ok {
		return "", nil
	}
	return inspector.InstanceID(ctx)
}

// InitialUsers reads the current active config from disk (if present) and returns
// its parsed per-inbound VLESS users for initializing live user sync tracking.
func (m *XrayManager) InitialUsers() map[string][]proto.XrayUser {
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		return nil
	}
	_, usersByTag, err := parseXrayConfigMetadata(data)
	if err != nil {
		return nil
	}
	return usersByTag
}

// Status returns the current active config hash, inbound tags, and live Xray process status.
func (m *XrayManager) Status(ctx context.Context) XrayStatus {
	m.stateMu.RLock()
	hash := m.activeHash
	inbounds := slices.Clone(m.activeInbounds)
	m.stateMu.RUnlock()

	if inbounds == nil {
		inbounds = []string{}
	}

	running, err := m.runner.IsRunning(ctx)
	if err != nil {
		running = false
	}
	ver, err := m.runner.Version(ctx)
	if err != nil {
		ver = ""
	}
	return XrayStatus{
		XrayVersion:    ver,
		XrayRunning:    running,
		ConfigHash:     hash,
		ActiveInbounds: inbounds,
	}
}

// ApplyConfig validates ExpectedHash and JSON syntax, runs `xray run -test` on a 0600 temp file,
// atomically swaps the active config, and by default restarts Xray, verifies health, and
// automatically rolls back to last-good.json if any post-swap step fails.
//
// When req.NoRestart is true, ApplyConfig verifies that Xray is currently running, validates
// the candidate config via `xray run -test`, atomically persists config.json and last-good.json,
// and updates tracked config hash/inbounds WITHOUT restarting Xray or firing OnConfigApplied
// listeners (preserving active VPN connections, live UserSyncer state, and TrafficDeltaTracker
// baselines). If Xray is not running, NoRestart fails closed without modifying disk state.
//
// Validation/request errors (invalid JSON, hash mismatch) return a non-nil error wrapping
// ErrInvalidXrayConfig so the HTTP handler can respond with HTTP 400.
// Runtime failures (xray -test rejection, restart/health failure, rollback outcome) return
// a structured proto.ApplyConfigResponse and a nil error.
func (m *XrayManager) ApplyConfig(ctx context.Context, req proto.ApplyConfigRequest) (proto.ApplyConfigResponse, error) {
	rawConfig, actualHash, newInbounds, newUsersByTag, err := validateApplyConfigRequest(req)
	if err != nil {
		return proto.ApplyConfigResponse{}, err
	}

	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if err := checkNoSymlinkPath(m.configPath, true); err != nil {
		return proto.ApplyConfigResponse{}, err
	}
	if err := checkNoSymlinkPath(m.lastGoodPath, true); err != nil {
		return proto.ApplyConfigResponse{}, err
	}

	prevHash, prevInbounds := m.snapshotState()

	if req.NoRestart {
		if resp, failed := m.checkNoRestartRunning(ctx, prevHash); failed {
			return resp, nil
		}
	}

	tmpPath, err := writeTempFileWithMode(filepath.Dir(m.configPath), filepath.Base(m.configPath), rawConfig, m.dirPerm, m.filePerm)
	if err != nil {
		return proto.ApplyConfigResponse{}, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	// Step 1: validate candidate config before touching active config.
	if err := m.runner.TestConfig(ctx, tmpPath); err != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.ApplyConfigResponse{
			Applied:     false,
			ConfigHash:  prevHash,
			XrayVersion: ver,
			RolledBack:  false,
			Error:       SanitizeError(err),
		}, nil
	}

	if err := m.seedLastGoodIfMissing(); err != nil {
		return proto.ApplyConfigResponse{}, err
	}

	// Step 2: atomically swap candidate into active config path.
	if err := atomicSwapFile(tmpPath, m.configPath); err != nil {
		return proto.ApplyConfigResponse{}, err
	}
	tmpPath = ""

	// Step 3: reload/restart Xray and verify running health unless NoRestart was requested.
	if !req.NoRestart {
		if resp, failed := m.restartAndVerifyOrRollback(ctx, prevHash, prevInbounds); failed {
			return resp, nil
		}
	}

	// Step 4: persist new last-good.json and update tracked state.
	return m.finalizeAppliedConfig(ctx, rawConfig, actualHash, newInbounds, newUsersByTag, req.NoRestart), nil
}

func validateApplyConfigRequest(req proto.ApplyConfigRequest) ([]byte, string, []string, map[string][]proto.XrayUser, error) {
	rawConfig := []byte(req.ConfigJSON)
	if len(bytes.TrimSpace(rawConfig)) == 0 {
		return nil, "", nil, nil, fmt.Errorf("%w: config_json is required", ErrInvalidXrayConfig)
	}
	if int64(len(rawConfig)) > proto.DefaultMaxBodyBytes {
		return nil, "", nil, nil, fmt.Errorf("%w: config_json exceeds size limit", ErrInvalidXrayConfig)
	}
	newInbounds, newUsersByTag, err := parseXrayConfigMetadata(rawConfig)
	if err != nil {
		return nil, "", nil, nil, fmt.Errorf("%w: %w", ErrInvalidXrayConfig, err)
	}

	expectedHash, err := normalizeSHA256Hex(req.ExpectedHash)
	if err != nil {
		return nil, "", nil, nil, fmt.Errorf("%w: %w", ErrInvalidXrayConfig, err)
	}
	actualHash := sha256Hex(rawConfig)
	if subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actualHash)) != 1 {
		return nil, "", nil, nil, fmt.Errorf("%w: expected_hash does not match SHA-256 of config_json", ErrInvalidXrayConfig)
	}
	return rawConfig, actualHash, newInbounds, newUsersByTag, nil
}

func (m *XrayManager) checkNoRestartRunning(ctx context.Context, prevHash string) (proto.ApplyConfigResponse, bool) {
	running, rerr := m.runner.IsRunning(ctx)
	if rerr == nil && running {
		return proto.ApplyConfigResponse{}, false
	}
	ver, _ := m.runner.Version(ctx)
	msg := "no_restart apply refused: xray is not running"
	if rerr != nil {
		msg = SanitizeText(msg+": "+SanitizeError(rerr), 200)
	}
	return proto.ApplyConfigResponse{
		Applied:     false,
		ConfigHash:  prevHash,
		XrayVersion: ver,
		RolledBack:  false,
		Error:       msg,
	}, true
}

func (m *XrayManager) seedLastGoodIfMissing() error {
	if _, lerr := os.Lstat(m.lastGoodPath); !errors.Is(lerr, os.ErrNotExist) {
		return nil
	}
	existing, rerr := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			return nil
		}
		return rerr
	}
	return writeFileAtomicWithMode(m.lastGoodPath, existing, m.dirPerm, m.filePerm)
}

func (m *XrayManager) restartAndVerifyOrRollback(ctx context.Context, prevHash string, prevInbounds []string) (proto.ApplyConfigResponse, bool) {
	applyErr := m.runner.Restart(ctx)
	if applyErr == nil {
		applyErr = m.verifyRunning(ctx)
	}
	if applyErr == nil {
		return proto.ApplyConfigResponse{}, false
	}

	rolledBack, rbHash, rbErr := m.rollback(ctx, prevHash, prevInbounds)
	verCtx, verCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	ver, _ := m.runner.Version(verCtx)
	verCancel()
	msg := "apply failed: " + SanitizeError(applyErr)
	if rbErr != nil {
		msg = SanitizeText(msg+"; rollback failed: "+SanitizeError(rbErr), 200)
	}
	return proto.ApplyConfigResponse{
		Applied:     false,
		ConfigHash:  rbHash,
		XrayVersion: ver,
		RolledBack:  rolledBack,
		Error:       msg,
	}, true
}

func (m *XrayManager) finalizeAppliedConfig(
	ctx context.Context,
	rawConfig []byte,
	actualHash string,
	newInbounds []string,
	newUsersByTag map[string][]proto.XrayUser,
	noRestart bool,
) proto.ApplyConfigResponse {
	err := writeFileAtomicWithMode(m.lastGoodPath, rawConfig, m.dirPerm, m.filePerm)
	m.setState(actualHash, newInbounds)
	if !noRestart {
		m.notifyConfigApplied(newUsersByTag)
	}
	ver, _ := m.runner.Version(ctx)
	resp := proto.ApplyConfigResponse{
		Applied:     true,
		ConfigHash:  actualHash,
		XrayVersion: ver,
	}
	if err != nil {
		// Active config has already been swapped; report sanitized warning.
		resp.Error = "applied config but failed to update last-good snapshot"
	}
	return resp
}

// Restart performs a serialized restart of Xray, verifies that it comes back healthy,
// and reloads active config metadata and live user baseline from disk so UserSyncer
// stays synchronized with the restarted Xray process.
func (m *XrayManager) Restart(ctx context.Context) proto.RestartResponse {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	if err := m.runner.Restart(ctx); err != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.RestartResponse{
			Restarted:   false,
			XrayVersion: ver,
			Error:       SanitizeError(err),
		}
	}
	if err := m.verifyRunning(ctx); err != nil {
		ver, _ := m.runner.Version(ctx)
		return proto.RestartResponse{
			Restarted:   false,
			XrayVersion: ver,
			Error:       SanitizeError(err),
		}
	}

	ver, _ := m.runner.Version(ctx)
	data, err := readFileNoSymlinkWithMaxPerm(m.configPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.setState("", nil)
			m.notifyConfigApplied(nil)
			return proto.RestartResponse{
				Restarted:   true,
				XrayVersion: ver,
			}
		}
		return proto.RestartResponse{
			Restarted:   false,
			XrayVersion: ver,
			Error:       "xray restarted but failed to reload config state: " + SanitizeError(err),
		}
	}
	inbounds, usersByTag, perr := parseXrayConfigMetadata(data)
	if perr != nil {
		return proto.RestartResponse{
			Restarted:   false,
			XrayVersion: ver,
			Error:       "xray restarted but failed to parse config metadata: " + SanitizeError(perr),
		}
	}
	m.setState(sha256Hex(data), inbounds)
	m.notifyConfigApplied(usersByTag)
	return proto.RestartResponse{
		Restarted:   true,
		XrayVersion: ver,
	}
}

func (m *XrayManager) rollback(ctx context.Context, prevHash string, prevInbounds []string) (bool, string, error) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.rollbackTimeout)
	defer cancel()

	lastGoodData, err := readFileNoSymlinkWithMaxPerm(m.lastGoodPath, proto.DefaultMaxBodyBytes, m.filePerm)
	if err != nil {
		return false, prevHash, fmt.Errorf("read last-good config: %w", err)
	}
	if err := writeFileAtomicWithMode(m.configPath, lastGoodData, m.dirPerm, m.filePerm); err != nil {
		return false, prevHash, fmt.Errorf("restore active config: %w", err)
	}
	if err := m.runner.Restart(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("restart after restore: %w", err)
	}
	if err := m.verifyRunning(rbCtx); err != nil {
		return false, prevHash, fmt.Errorf("health check after restore: %w", err)
	}

	rbHash := sha256Hex(lastGoodData)
	rbInbounds, rbUsers, perr := parseXrayConfigMetadata(lastGoodData)
	if perr != nil {
		rbInbounds = prevInbounds
	}
	m.setState(rbHash, rbInbounds)
	if perr == nil {
		m.notifyConfigApplied(rbUsers)
	}
	return true, rbHash, nil
}

func (m *XrayManager) verifyRunning(ctx context.Context) error {
	verifyCtx := ctx
	var cancel context.CancelFunc
	if m.readinessCheck != nil || m.healthCheckAttempts <= 0 {
		verifyCtx, cancel = context.WithTimeout(ctx, m.readinessTimeout)
		defer cancel()
	}

	var lastErr error
	for attempt := 0; m.healthCheckAttempts <= 0 || attempt < m.healthCheckAttempts; attempt++ {
		if verifyCtx.Err() != nil {
			break
		}
		err := m.probeRunningOnce(verifyCtx)
		if err == nil {
			return nil
		}
		lastErr = err

		if m.healthCheckAttempts > 0 && attempt+1 >= m.healthCheckAttempts {
			break
		}
		if err := m.waitHealthCheckInterval(ctx, verifyCtx, lastErr); err != nil {
			return err
		}
	}
	return resolveVerifyError(ctx, verifyCtx, lastErr)
}

func (m *XrayManager) probeRunningOnce(verifyCtx context.Context) error {
	running, err := m.runner.IsRunning(verifyCtx)
	switch {
	case err != nil:
		return err
	case !running:
		return errors.New("xray process is not running")
	case m.readinessCheck == nil:
		return nil
	default:
		probeTimeout := defaultReadinessProbeTimeout
		if m.readinessTimeout > 0 && m.readinessTimeout < probeTimeout {
			probeTimeout = m.readinessTimeout
		}
		probeCtx, probeCancel := context.WithTimeout(verifyCtx, probeTimeout)
		rerr := m.readinessCheck(probeCtx)
		probeCancel()
		if rerr != nil {
			return fmt.Errorf("xray grpc api not ready: %w", rerr)
		}
		return nil
	}
}

func (m *XrayManager) waitHealthCheckInterval(parentCtx, verifyCtx context.Context, lastErr error) error {
	timer := time.NewTimer(m.healthCheckInterval)
	select {
	case <-verifyCtx.Done():
		timer.Stop()
		return resolveVerifyError(parentCtx, verifyCtx, lastErr)
	case <-timer.C:
		return nil
	}
}

func resolveVerifyError(parentCtx, verifyCtx context.Context, lastErr error) error {
	if parentCtx.Err() != nil {
		return parentCtx.Err()
	}
	if lastErr != nil {
		return lastErr
	}
	return verifyCtx.Err()
}

func (m *XrayManager) snapshotState() (string, []string) {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.activeHash, slices.Clone(m.activeInbounds)
}

func (m *XrayManager) setState(hash string, inbounds []string) {
	m.stateMu.Lock()
	m.activeHash = hash
	m.activeInbounds = slices.Clone(inbounds)
	m.stateMu.Unlock()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func normalizeSHA256Hex(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if len(h) != 64 {
		return "", errors.New("expected_hash must be a 64-character SHA-256 hex digest")
	}
	if _, err := hex.DecodeString(h); err != nil {
		return "", errors.New("expected_hash must be valid hex")
	}
	return h, nil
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
