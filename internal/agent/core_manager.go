package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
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
	// CoreTypeNone indicates agent-first mode with no active proxy/routing core.
	CoreTypeNone = proto.CoreTypeNone

	// CoreTypeXray identifies the Xray-core node manager.
	CoreTypeXray = proto.CoreTypeXray

	// CoreTypeHAProxy identifies the HAProxy L4 passthrough node manager.
	CoreTypeHAProxy = proto.CoreTypeHAProxy

	// CoreTypeSingbox identifies the sing-box multiprotocol node manager.
	CoreTypeSingbox = proto.CoreTypeSingbox
)

var (
	// ErrInvalidCoreConfig indicates malformed core config input or SHA-256 mismatch.
	ErrInvalidCoreConfig = errors.New("agent: invalid core config")

	// ErrCoreTypeMismatch indicates a request targeting a different core_type than the node runs.
	ErrCoreTypeMismatch = errors.New("agent: core_type mismatch")

	// ErrInvalidCoreType indicates an unsupported core_type value.
	ErrInvalidCoreType = errors.New("agent: invalid core_type")

	// ErrCoreUnavailable indicates the requested core binary/runtime is not available on the host.
	ErrCoreUnavailable = errors.New("agent: requested core is not available on host")

	// ErrUnsupportedCoreOperation indicates a requested operation is unsupported by the active core.
	ErrUnsupportedCoreOperation = errors.New("agent: unsupported core operation")

	// ErrLiveUserSyncUnavailable indicates live user sync is not configured or unavailable.
	ErrLiveUserSyncUnavailable = errors.New("agent: live user sync is not configured")

	// ErrTrafficQueryFailed indicates querying live per-user traffic stats failed while the core is running.
	ErrTrafficQueryFailed = errors.New("agent: failed to query live user traffic stats")

	// ErrTrafficInstanceChanged indicates the proxy core process restarted while querying cumulative traffic stats.
	ErrTrafficInstanceChanged = errors.New("agent: core instance changed during traffic query")
)

// CoreManager abstracts config validation, atomic apply/rollback, lifecycle control,
// and runtime status reporting for a managed node core (xray or haproxy).
type CoreManager interface {
	CoreType() string
	Capabilities() proto.CoreCapabilities
	ApplyConfig(ctx context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error)
	ValidateConfig(ctx context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error)
	GetConfig(ctx context.Context) (proto.GetCoreConfigResponse, error)
	Restart(ctx context.Context, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error)
	Reload(ctx context.Context) (proto.RestartCoreResponse, error)
	Status(ctx context.Context) proto.CoreStatus
}

// LiveUserSyncer is an optional capability interface implemented by CoreManager
// implementations that support incremental live user sync without restarting.
type LiveUserSyncer interface {
	SyncUsers(ctx context.Context, req proto.SyncUsersRequest) (proto.SyncUsersResponse, error)
}

// TrafficMetrics holds a prepared user traffic delta snapshot and a Commit callback
// invoked only after the HTTP metrics response has been written cleanly.
type TrafficMetrics struct {
	UserTraffic   []proto.UserTrafficDelta
	UserOnlineIPs []proto.UserOnlineIP
	Commit        func()
}

// TrafficCollector is an optional capability interface implemented by CoreManager
// implementations that expose per-user traffic deltas and active client IPs.
type TrafficCollector interface {
	CollectTraffic(ctx context.Context) (TrafficMetrics, error)
}

// CumulativeTrafficMetrics holds a stateless raw cumulative counter snapshot together
// with the running core's process instance ID and currently observed active client IPs.
type CumulativeTrafficMetrics struct {
	Supported         bool
	CoreInstanceID    string
	UserTrafficTotals []proto.UserTrafficDelta
	UserOnlineIPs     []proto.UserOnlineIP
}

// CumulativeTrafficCollector is an optional capability interface implemented by CoreManager
// implementations that expose stateless raw cumulative per-user traffic totals.
type CumulativeTrafficCollector interface {
	CollectCumulativeTraffic(ctx context.Context) (CumulativeTrafficMetrics, error)
}

// InstanceInspector is an optional runner interface exposing a unique systemd/process
// invocation identity so callers can detect external restarts or crashes.
type InstanceInspector interface {
	InstanceID(ctx context.Context) (string, error)
}

// ServiceStopper is an optional interface implemented by runners and core managers
// that support stopping the underlying systemd unit (`systemctl stop <service>`).
type ServiceStopper interface {
	Stop(ctx context.Context) error
}

// BinaryPathProvider is an optional interface implemented by exec runners exposing
// their configured binary path or executable token.
type BinaryPathProvider interface {
	BinaryPath() string
}

// CoreLifecycleController is an optional interface implemented by multi-core managers
// (such as CoreController) supporting dynamic core switching, stopping the active core,
// and reporting installed cores on the host.
type CoreLifecycleController interface {
	Activate(ctx context.Context, targetCore string) (proto.ActivateCoreResponse, error)
	Stop(ctx context.Context) (proto.StopCoreResponse, error)
	InstalledCores(ctx context.Context) []proto.InstalledCoreInfo
}

// TargetedCoreRestarter is an optional interface implemented by multi-core managers
// that atomically verify the active core_type under their lifecycle lock before restarting.
type TargetedCoreRestarter interface {
	RestartForCoreType(ctx context.Context, expectedCoreType string, req proto.RestartCoreRequest) (proto.RestartCoreResponse, error)
}

// NormalizeCoreType validates and normalizes a core_type string ("none", "xray", "haproxy", or "singbox").
func NormalizeCoreType(raw string) (string, error) {
	coreType := strings.ToLower(strings.TrimSpace(raw))
	switch coreType {
	case CoreTypeNone, CoreTypeXray, CoreTypeHAProxy, CoreTypeSingbox:
		return coreType, nil
	default:
		return "", fmt.Errorf("%w: must be none, xray, haproxy, or singbox", ErrInvalidCoreType)
	}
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

func runBoundedCommand(ctx context.Context, timeout time.Duration, bin string, args ...string) (string, error) {
	if timeout <= 0 {
		timeout = defaultExecTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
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

func checkSystemdServiceActive(ctx context.Context, timeout time.Duration, systemctlBin, serviceName string) (bool, error) {
	_, err := runBoundedCommand(ctx, timeout, systemctlBin, "is-active", "--quiet", serviceName)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, err
}

func inspectSystemdInstanceID(ctx context.Context, timeout time.Duration, systemctlBin, serviceName string) (string, error) {
	out, err := runBoundedCommand(
		ctx,
		timeout,
		systemctlBin,
		"show",
		"-p", "InvocationID",
		"-p", "MainPID",
		"-p", "ExecMainStartTimestampMonotonic",
		serviceName,
	)
	if err != nil {
		return "", fmt.Errorf("instance inspect failed: %w", err)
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

func checkTargetCoreType(requested, actual string) error {
	reqType := strings.ToLower(strings.TrimSpace(requested))
	if reqType != "" && reqType != actual {
		return fmt.Errorf("%w: target core_type %q does not match node core_type %q", ErrCoreTypeMismatch, reqType, actual)
	}
	return nil
}

func validateCoreApplyBytesAndHash(rawConfig []byte, expectedHashRaw string, invalidSentinel error) (string, error) {
	if len(bytes.TrimSpace(rawConfig)) == 0 {
		return "", fmt.Errorf("%w: config is required", invalidSentinel)
	}
	if int64(len(rawConfig)) > proto.DefaultMaxBodyBytes {
		return "", fmt.Errorf("%w: config exceeds size limit", invalidSentinel)
	}
	expectedHash, err := normalizeSHA256Hex(expectedHashRaw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", invalidSentinel, err)
	}
	actualHash := sha256Hex(rawConfig)
	if subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actualHash)) != 1 {
		return "", fmt.Errorf("%w: expected_hash does not match SHA-256 of config", invalidSentinel)
	}
	return actualHash, nil
}

func validateCoreValidateBytes(rawConfig []byte, invalidSentinel error) (string, error) {
	if len(bytes.TrimSpace(rawConfig)) == 0 {
		return "", fmt.Errorf("%w: config is required", invalidSentinel)
	}
	if int64(len(rawConfig)) > proto.DefaultMaxBodyBytes {
		return "", fmt.Errorf("%w: config exceeds size limit", invalidSentinel)
	}
	return sha256Hex(rawConfig), nil
}

func writeCandidateTempFile0600(tempBaseDir, prefix, base string, data []byte) (string, string, error) {
	tmpDir, err := mkdirTemp0700(tempBaseDir, prefix)
	if err != nil {
		return "", "", err
	}
	tmpPath, err := writeTempFileWithMode(tmpDir, base, data, dirMode, fileMode)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "", err
	}
	return tmpDir, tmpPath, nil
}

func readHashNoSymlinkIfExists(path string, maxPerm os.FileMode) string {
	data, err := readFileNoSymlinkWithMaxPerm(path, proto.DefaultMaxBodyBytes, maxPerm)
	if err != nil {
		return ""
	}
	return sha256Hex(data)
}

func resolveManagerPaths(configPath, lastGoodPath, defaultLastGoodName string) (string, string, error) {
	cleanConfigPath, err := validateFilePath(configPath)
	if err != nil {
		return "", "", fmt.Errorf("agent: config path: %w", err)
	}
	if strings.TrimSpace(lastGoodPath) == "" {
		lastGoodPath = filepath.Join(filepath.Dir(cleanConfigPath), defaultLastGoodName)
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

func ensureManagerDirs(cleanConfigPath, cleanLastGoodPath string, maxDirPerm os.FileMode) error {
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

type coreStateStore struct {
	mu             sync.RWMutex
	activeHash     string
	activeInbounds []string
}

func (s *coreStateStore) snapshot() (string, []string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inbounds := slices.Clone(s.activeInbounds)
	if inbounds == nil {
		inbounds = []string{}
	}
	return s.activeHash, inbounds
}

func (s *coreStateStore) set(hash string, inbounds []string) {
	s.mu.Lock()
	s.activeHash = hash
	s.activeInbounds = slices.Clone(inbounds)
	s.mu.Unlock()
}

func verifyServiceWithRetries(
	ctx context.Context,
	attempts int,
	interval time.Duration,
	timeout time.Duration,
	hasReadiness bool,
	probeOnce func(context.Context) error,
) error {
	verifyCtx := ctx
	var cancel context.CancelFunc
	if hasReadiness || attempts <= 0 {
		verifyCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	var lastErr error
	for attempt := 0; attempts <= 0 || attempt < attempts; attempt++ {
		if verifyCtx.Err() != nil {
			break
		}
		err := probeOnce(verifyCtx)
		if err == nil {
			return nil
		}
		lastErr = err

		if attempts > 0 && attempt+1 >= attempts {
			break
		}
		if err := waitHealthCheckInterval(ctx, verifyCtx, interval, lastErr); err != nil {
			return err
		}
	}
	return resolveVerifyError(ctx, verifyCtx, lastErr)
}

func waitHealthCheckInterval(parentCtx, verifyCtx context.Context, interval time.Duration, lastErr error) error {
	timer := time.NewTimer(interval)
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
