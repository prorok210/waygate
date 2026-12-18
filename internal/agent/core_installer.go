package agent

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	// DefaultCoresDir is the default non-root directory storing agent-managed core binaries.
	DefaultCoresDir = "/var/lib/waygate-agent/cores"

	maxCoreArtifactBytes           int64 = 64 << 20  // 64 MiB download / upload hard cap
	maxCoreBinaryUncompressedBytes int64 = 128 << 20 // 128 MiB extracted xray binary hard cap
	maxDownloadRedirects                 = 5
	defaultInstallDownloadTimeout        = 5 * time.Minute
	defaultInstallDialTimeout            = 10 * time.Second
	defaultInstallExecTimeout            = 15 * time.Second
	defaultUploadReadTimeout             = 5 * time.Minute

	managedCoreDirMode os.FileMode = 0o750
	managedCoreBinMode os.FileMode = 0o750

	githubXrayReleasesPrefix    = "/XTLS/Xray-core/releases/download/"
	githubSingboxReleasesPrefix = "/SagerNet/sing-box/releases/download/"
)

var (
	// ErrInvalidInstallRequest indicates malformed core installation parameters, version, SHA-256, or URL.
	ErrInvalidInstallRequest = errors.New("agent: invalid core install request")

	// ErrUnsupportedCoreInstall indicates binary installation was requested for an unsupported core.
	ErrUnsupportedCoreInstall = errors.New("agent: core binary installation is only supported for xray and singbox")

	// ErrInstallInProgress indicates another installation job is already active on this agent.
	ErrInstallInProgress = errors.New("agent: core installation already in progress")

	// ErrInstallSHA256Mismatch indicates the downloaded or uploaded artifact failed SHA-256 verification.
	ErrInstallSHA256Mismatch = errors.New("agent: artifact SHA-256 mismatch")

	// ErrVersionAlreadyInstalled indicates the requested version is already active and reinstall is false.
	ErrVersionAlreadyInstalled = errors.New("agent: requested version is already installed")

	// ErrArtifactTooLarge indicates an uploaded or downloaded artifact exceeded the hard byte cap.
	ErrArtifactTooLarge = errors.New("agent: artifact exceeds size limit")

	coreVersionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z]+)*$`)
)

// CoreSwapContext provides lock-free lifecycle helpers inside CoreSwapHooks.ExecuteUnderLock.
type CoreSwapContext interface {
	IsXrayActiveAndRunning(ctx context.Context) bool
	RestartAndVerifyXray(ctx context.Context) error
	RestartXrayOnly(ctx context.Context) error
}

// CoreSwapHooks serializes atomic binary swaps and restarts with CoreController/XrayManager locks.
type CoreSwapHooks interface {
	ExecuteUnderLock(ctx context.Context, fn func(sctx CoreSwapContext) error) error
}

type multiCoreSwapContext interface {
	IsCoreActiveAndRunning(ctx context.Context, coreType string) bool
	RestartAndVerifyCore(ctx context.Context, coreType string) error
	RestartCoreOnly(ctx context.Context, coreType string) error
}

// CoreInstallerConfig configures CoreInstaller.
type CoreInstallerConfig struct {
	CoresDir          string
	XrayConfigPath    string
	SingboxConfigPath string
	SwapHooks         CoreSwapHooks
	DownloadTimeout   time.Duration
	ExecTimeout       time.Duration
	Clock             func() time.Time
	ErrorLog          *log.Logger

	// Test-only hooks (never configurable via HTTP API, config file, env, or CLI).
	AllowPrivateDownload bool
	DownloadTLSConfig    *tls.Config
	DownloadURLValidator func(*url.URL) error
	LookupIP             func(ctx context.Context, host string) ([]netip.Addr, error)
}

type installJobTracker struct {
	mu     sync.Mutex
	active bool
	status proto.InstallCoreStatusResponse
}

// CoreInstaller safely downloads/receives, verifies (SHA-256 + version + config check),
// atomically swaps, and restarts/rolls back managed Xray and sing-box binaries without root privileges.
type CoreInstaller struct {
	coresDir             string
	xrayConfigPath       string
	singboxConfigPath    string
	swapHooks            CoreSwapHooks
	downloadTimeout      time.Duration
	execTimeout          time.Duration
	clock                func() time.Time
	errorLog             *log.Logger
	allowPrivateDownload bool
	downloadTLSConfig    *tls.Config
	downloadURLValidator func(*url.URL) error
	lookupIP             func(ctx context.Context, host string) ([]netip.Addr, error)

	baseCtx context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	tracker *installJobTracker
}

// NewCoreInstaller validates cfg and constructs a CoreInstaller ready to manage Xray binaries.
func NewCoreInstaller(cfg CoreInstallerConfig) (*CoreInstaller, error) {
	coresDir := strings.TrimSpace(cfg.CoresDir)
	if coresDir == "" {
		coresDir = DefaultCoresDir
	}
	cleanCoresDir, err := validateDirPath(coresDir)
	if err != nil {
		return nil, fmt.Errorf("agent: cores_dir: %w", err)
	}

	var cleanXrayCfg string
	if strings.TrimSpace(cfg.XrayConfigPath) != "" {
		cleanXrayCfg, err = validateFilePath(cfg.XrayConfigPath)
		if err != nil {
			return nil, fmt.Errorf("agent: xray_config_path: %w", err)
		}
	}
	var cleanSingboxCfg string
	if strings.TrimSpace(cfg.SingboxConfigPath) != "" {
		cleanSingboxCfg, err = validateFilePath(cfg.SingboxConfigPath)
		if err != nil {
			return nil, fmt.Errorf("agent: singbox_config_path: %w", err)
		}
	}

	dlTimeout := cfg.DownloadTimeout
	if dlTimeout <= 0 {
		dlTimeout = defaultInstallDownloadTimeout
	}
	execTimeout := cfg.ExecTimeout
	if execTimeout <= 0 {
		execTimeout = defaultInstallExecTimeout
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}
	lookupIP := cfg.LookupIP
	if lookupIP == nil {
		lookupIP = defaultProbeLookupIP
	}
	var dlTLS *tls.Config
	if cfg.DownloadTLSConfig != nil {
		dlTLS = cfg.DownloadTLSConfig.Clone()
	}

	baseCtx, cancel := context.WithCancel(context.Background())
	return &CoreInstaller{
		coresDir:             cleanCoresDir,
		xrayConfigPath:       cleanXrayCfg,
		singboxConfigPath:    cleanSingboxCfg,
		swapHooks:            cfg.SwapHooks,
		downloadTimeout:      dlTimeout,
		execTimeout:          execTimeout,
		clock:                clock,
		errorLog:             errLog,
		allowPrivateDownload: cfg.AllowPrivateDownload,
		downloadTLSConfig:    dlTLS,
		downloadURLValidator: cfg.DownloadURLValidator,
		lookupIP:             lookupIP,
		baseCtx:              baseCtx,
		cancel:               cancel,
		tracker: &installJobTracker{
			status: proto.InstallCoreStatusResponse{
				State: proto.CoreInstallStateIdle,
			},
		},
	}, nil
}

// Close cancels any in-flight background install job and waits for it to exit cleanly.
func (ci *CoreInstaller) Close() error {
	if ci == nil {
		return nil
	}
	ci.cancel()
	ci.wg.Wait()
	return nil
}

// Status returns a snapshot of the current or most recent installation job.
func (ci *CoreInstaller) Status() proto.InstallCoreStatusResponse {
	ci.tracker.mu.Lock()
	defer ci.tracker.mu.Unlock()
	return ci.tracker.status
}

// ManagedXrayCurrentPath returns the canonical symlink path `<cores_dir>/xray/current`.
func ManagedXrayCurrentPath(coresDir string) string {
	return managedCoreCurrentPath(coresDir, false)
}

// ManagedSingboxCurrentPath returns the canonical symlink path `<cores_dir>/singbox/current`.
func ManagedSingboxCurrentPath(coresDir string) string {
	return managedCoreCurrentPath(coresDir, true)
}

func (ci *CoreInstaller) resolveCoreDir(isSingbox bool) string {
	if isSingbox {
		return filepath.Join(ci.coresDir, CoreTypeSingbox)
	}
	return filepath.Join(ci.coresDir, CoreTypeXray)
}

func managedCoreCurrentPath(coresDir string, isSingbox bool) string {
	trimmed := strings.TrimSpace(coresDir)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return ""
	}
	if isSingbox {
		return filepath.Join(filepath.Clean(trimmed), CoreTypeSingbox, "current")
	}
	return filepath.Join(filepath.Clean(trimmed), CoreTypeXray, "current")
}

// ResolveManagedXrayBinary returns `<cores_dir>/xray/current` when a valid, symlink-safe
// managed Xray executable exists under coresDir. Otherwise it returns ("", false).
func ResolveManagedXrayBinary(coresDir string) (string, bool) {
	return resolveManagedCoreBinary(coresDir, false)
}

// ResolveManagedSingboxBinary returns `<cores_dir>/singbox/current` when a valid, symlink-safe
// managed sing-box executable exists under coresDir. Otherwise it returns ("", false).
func ResolveManagedSingboxBinary(coresDir string) (string, bool) {
	return resolveManagedCoreBinary(coresDir, true)
}

func resolveManagedCoreBinary(coresDir string, isSingbox bool) (string, bool) {
	trimmed := strings.TrimSpace(coresDir)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", false
	}
	cleanCores := filepath.Clean(trimmed)
	coreDir := filepath.Join(cleanCores, CoreTypeXray)
	if isSingbox {
		coreDir = filepath.Join(cleanCores, CoreTypeSingbox)
	}
	if err := checkNoSymlinkPath(coreDir, false); err != nil {
		return "", false
	}
	var (
		exists bool
		err    error
	)
	if isSingbox {
		_, _, exists, err = inspectManagedSingboxSymlink(coreDir, "current")
	} else {
		_, _, exists, err = inspectManagedXraySymlink(coreDir, "current")
	}
	if err != nil || !exists {
		return "", false
	}
	return filepath.Join(coreDir, "current"), true
}

// StartURLInstall validates req, checks concurrency/idempotency, and launches an asynchronous
// HTTPS download + verification + atomic swap job.
func (ci *CoreInstaller) StartURLInstall(req proto.InstallCoreRequest) (proto.InstallCoreResponse, error) {
	norm, err := ci.validateURLInstallReq(req)
	if err != nil {
		return proto.InstallCoreResponse{}, err
	}

	if !ci.tryAcquireActiveSlot() {
		return proto.InstallCoreResponse{}, ErrInstallInProgress
	}

	prevVer, err := ci.preflightVersionCheck(norm.CoreType == CoreTypeSingbox, norm.Version, norm.Reinstall)
	if err != nil {
		ci.releaseActiveSlot()
		return proto.InstallCoreResponse{}, err
	}

	jobID, err := generateInstallJobID()
	if err != nil {
		ci.releaseActiveSlot()
		return proto.InstallCoreResponse{}, err
	}

	ci.setJobStartedLockedAlreadyActive(jobID, norm.CoreType, norm.Version, prevVer, norm.Reinstall, proto.CoreInstallStateDownloading, 5)

	ci.wg.Add(1)
	go func() {
		defer ci.wg.Done()
		ci.runURLInstallJob(norm)
	}()

	return proto.InstallCoreResponse{
		JobID:    jobID,
		CoreType: norm.CoreType,
		Version:  norm.Version,
		State:    proto.CoreInstallStateDownloading,
	}, nil
}

// StartUploadInstall validates metadata headers, streams body to a 0600 temp file while
// computing SHA-256 (failing closed before 202 Accepted on size/hash mismatch), and then
// launches the asynchronous extraction + test + swap job.
func (ci *CoreInstaller) StartUploadInstall(
	params proto.InstallCoreUploadParams,
	body io.Reader,
) (proto.InstallCoreResponse, error) {
	if body == nil {
		return proto.InstallCoreResponse{}, fmt.Errorf("%w: artifact body is required", ErrInvalidInstallRequest)
	}
	norm, err := validateUploadParams(params)
	if err != nil {
		return proto.InstallCoreResponse{}, err
	}

	if !ci.tryAcquireActiveSlot() {
		return proto.InstallCoreResponse{}, ErrInstallInProgress
	}

	isSingbox := norm.CoreType == CoreTypeSingbox
	prevVer, err := ci.preflightVersionCheck(isSingbox, norm.Version, norm.Reinstall)
	if err != nil {
		ci.releaseActiveSlot()
		return proto.InstallCoreResponse{}, err
	}

	stagingDir, artifactPath, err := ci.streamVerifiedUpload(isSingbox, body, norm.SHA256)
	if err != nil {
		ci.releaseActiveSlot()
		return proto.InstallCoreResponse{}, err
	}

	jobID, err := generateInstallJobID()
	if err != nil {
		_ = os.RemoveAll(stagingDir)
		ci.releaseActiveSlot()
		return proto.InstallCoreResponse{}, err
	}

	ci.setJobStartedLockedAlreadyActive(jobID, norm.CoreType, norm.Version, prevVer, norm.Reinstall, proto.CoreInstallStateVerifying, 50)

	ci.wg.Add(1)
	go func() {
		defer ci.wg.Done()
		ci.runStagedInstallJob(isSingbox, stagingDir, artifactPath, norm.Version, norm.Format, norm.Reinstall)
	}()

	return proto.InstallCoreResponse{
		JobID:    jobID,
		CoreType: norm.CoreType,
		Version:  norm.Version,
		State:    proto.CoreInstallStateVerifying,
	}, nil
}

func (ci *CoreInstaller) validateURLInstallReq(req proto.InstallCoreRequest) (proto.InstallCoreRequest, error) {
	coreType, err := validateInstallCoreType(req.CoreType)
	if err != nil {
		return proto.InstallCoreRequest{}, err
	}
	ver, err := validateInstallVersion(req.Version)
	if err != nil {
		return proto.InstallCoreRequest{}, err
	}
	sha, err := sanitizeInstallSHA256(req.SHA256)
	if err != nil {
		return proto.InstallCoreRequest{}, fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
	}
	parsedURL, err := validateInstallSourceURLForCore(coreType, req.SourceURL, ci.downloadURLValidator)
	if err != nil {
		return proto.InstallCoreRequest{}, err
	}
	format, err := validateInstallFormat(coreType, req.Format, parsedURL.Path)
	if err != nil {
		return proto.InstallCoreRequest{}, err
	}
	return proto.InstallCoreRequest{
		CoreType:  coreType,
		Version:   ver,
		SHA256:    sha,
		SourceURL: parsedURL.String(),
		Format:    format,
		Reinstall: req.Reinstall,
	}, nil
}

func validateUploadParams(params proto.InstallCoreUploadParams) (proto.InstallCoreUploadParams, error) {
	coreType, err := validateInstallCoreType(params.CoreType)
	if err != nil {
		return proto.InstallCoreUploadParams{}, err
	}
	ver, err := validateInstallVersion(params.Version)
	if err != nil {
		return proto.InstallCoreUploadParams{}, err
	}
	sha, err := sanitizeInstallSHA256(params.SHA256)
	if err != nil {
		return proto.InstallCoreUploadParams{}, fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
	}
	format, err := validateInstallFormat(coreType, params.Format, "")
	if err != nil {
		return proto.InstallCoreUploadParams{}, err
	}
	return proto.InstallCoreUploadParams{
		CoreType:  coreType,
		Version:   ver,
		SHA256:    sha,
		Format:    format,
		Reinstall: params.Reinstall,
	}, nil
}

func (ci *CoreInstaller) preflightVersionCheck(isSingbox bool, version string, reinstall bool) (string, error) {
	coreDir := ci.resolveCoreDir(isSingbox)
	if err := checkNoSymlinkPath(coreDir, true); err != nil {
		return "", err
	}
	var (
		existingVer string
		exists      bool
		err         error
	)
	if isSingbox {
		_, existingVer, exists, err = inspectManagedSingboxSymlink(coreDir, "current")
	} else {
		_, existingVer, exists, err = inspectManagedXraySymlink(coreDir, "current")
	}
	if err != nil {
		return "", err
	}
	if exists && existingVer == version && !reinstall {
		return existingVer, fmt.Errorf("%w: version %s is already active (set reinstall=true to force)", ErrVersionAlreadyInstalled, version)
	}
	return existingVer, nil
}

func (ci *CoreInstaller) tryAcquireActiveSlot() bool {
	ci.tracker.mu.Lock()
	defer ci.tracker.mu.Unlock()
	if ci.tracker.active {
		return false
	}
	ci.tracker.active = true
	return true
}

func (ci *CoreInstaller) releaseActiveSlot() {
	ci.tracker.mu.Lock()
	ci.tracker.active = false
	ci.tracker.mu.Unlock()
}

func (ci *CoreInstaller) setJobStartedLockedAlreadyActive(
	jobID, coreType, version, prevVer string,
	reinstall bool,
	initialState string,
	progressPct int,
) {
	ci.tracker.mu.Lock()
	ci.tracker.status = proto.InstallCoreStatusResponse{
		JobID:           jobID,
		CoreType:        coreType,
		State:           initialState,
		Version:         version,
		PreviousVersion: prevVer,
		Reinstall:       reinstall,
		ProgressPct:     progressPct,
		StartedAt:       ci.clock().UTC().Format(time.RFC3339),
	}
	ci.tracker.mu.Unlock()
}

func (ci *CoreInstaller) updateJobState(state string, progressPct int) {
	ci.tracker.mu.Lock()
	ci.tracker.status.State = state
	ci.tracker.status.ProgressPct = progressPct
	ci.tracker.mu.Unlock()
}

func (ci *CoreInstaller) finishJob(state string, errMsg string) {
	ci.tracker.mu.Lock()
	ci.tracker.status.State = state
	ci.tracker.status.ProgressPct = 100
	ci.tracker.status.Error = SanitizeText(errMsg, 200)
	ci.tracker.status.FinishedAt = ci.clock().UTC().Format(time.RFC3339)
	ci.tracker.active = false
	ci.tracker.mu.Unlock()
}

func (ci *CoreInstaller) streamVerifiedUpload(isSingbox bool, body io.Reader, expectedSHA string) (string, string, error) {
	stagingDir, err := ci.createStagingDir(isSingbox)
	if err != nil {
		return "", "", err
	}
	artifactPath := filepath.Join(stagingDir, "artifact.tmp")
	actualSHA, written, err := writeStreamToFile0600(artifactPath, body, maxCoreArtifactBytes, nil)
	if err != nil {
		_ = os.RemoveAll(stagingDir)
		return "", "", err
	}
	if written == 0 {
		_ = os.RemoveAll(stagingDir)
		return "", "", fmt.Errorf("%w: uploaded artifact is empty", ErrInvalidInstallRequest)
	}
	if subtle.ConstantTimeCompare([]byte(expectedSHA), []byte(actualSHA)) != 1 {
		_ = os.RemoveAll(stagingDir)
		return "", "", ErrInstallSHA256Mismatch
	}
	return stagingDir, artifactPath, nil
}

func (ci *CoreInstaller) runURLInstallJob(req proto.InstallCoreRequest) {
	coreType, err := validateInstallCoreType(req.CoreType)
	if err != nil {
		ci.finishJob(proto.CoreInstallStateFailed, "invalid core type: "+SanitizeError(err))
		return
	}
	isSingbox := coreType == CoreTypeSingbox
	version, err := validateInstallVersion(req.Version)
	if err != nil {
		ci.finishJob(proto.CoreInstallStateFailed, "invalid version: "+SanitizeError(err))
		return
	}
	stagingDir, err := ci.createStagingDir(isSingbox)
	if err != nil {
		ci.finishJob(proto.CoreInstallStateFailed, "prepare staging dir: "+SanitizeError(err))
		return
	}

	artifactPath := filepath.Join(stagingDir, "artifact.tmp")
	actualSHA, err := ci.downloadArtifact(ci.baseCtx, req.SourceURL, artifactPath)
	if err != nil {
		_ = os.RemoveAll(stagingDir)
		ci.finishJob(proto.CoreInstallStateFailed, "download failed: "+SanitizeError(err))
		return
	}

	ci.updateJobState(proto.CoreInstallStateVerifying, 50)
	if subtle.ConstantTimeCompare([]byte(req.SHA256), []byte(actualSHA)) != 1 {
		_ = os.RemoveAll(stagingDir)
		ci.finishJob(proto.CoreInstallStateFailed, ErrInstallSHA256Mismatch.Error())
		return
	}

	var format string
	switch req.Format {
	case proto.CoreInstallFormatBinary:
		format = proto.CoreInstallFormatBinary
	case proto.CoreInstallFormatZip:
		format = proto.CoreInstallFormatZip
	case proto.CoreInstallFormatTarGz:
		format = proto.CoreInstallFormatTarGz
	default:
		_ = os.RemoveAll(stagingDir)
		ci.finishJob(proto.CoreInstallStateFailed, "invalid artifact format")
		return
	}

	ci.runStagedInstallJob(isSingbox, stagingDir, artifactPath, version, format, req.Reinstall)
}

func (ci *CoreInstaller) runStagedInstallJob(
	isSingbox bool,
	stagingDir, artifactPath, version, format string,
	reinstall bool,
) {
	defer func() {
		_ = os.RemoveAll(stagingDir)
	}()

	coreType := CoreTypeXray
	if isSingbox {
		coreType = CoreTypeSingbox
	}

	candidateBin, err := prepareCandidateBinary(coreType, stagingDir, artifactPath, format)
	if err != nil {
		ci.finishJob(proto.CoreInstallStateFailed, "verify artifact: "+SanitizeError(err))
		return
	}

	ci.updateJobState(proto.CoreInstallStateTesting, 65)
	if err := ci.verifyCandidateBinary(ci.baseCtx, coreType, candidateBin); err != nil {
		ci.finishJob(proto.CoreInstallStateFailed, "pre-swap test failed: "+SanitizeError(err))
		return
	}

	ci.updateJobState(proto.CoreInstallStateSwitching, 80)
	rolledBack, err := ci.swapAndRestart(ci.baseCtx, isSingbox, candidateBin, version, reinstall)
	if err != nil {
		if rolledBack {
			ci.finishJob(proto.CoreInstallStateRolledBack, SanitizeError(err))
			return
		}
		ci.finishJob(proto.CoreInstallStateFailed, SanitizeError(err))
		return
	}

	ci.finishJob(proto.CoreInstallStateSucceeded, "")
}

func prepareCandidateBinary(_, stagingDir, artifactPath, format string) (string, error) {
	candidateBin := artifactPath
	switch format {
	case proto.CoreInstallFormatZip:
		extracted := filepath.Join(stagingDir, CoreTypeXray)
		if err := extractXrayFromZip(artifactPath, extracted); err != nil {
			return "", err
		}
		candidateBin = extracted
	case proto.CoreInstallFormatTarGz:
		extracted := filepath.Join(stagingDir, "sing-box")
		if err := extractSingboxFromTarGz(artifactPath, extracted); err != nil {
			return "", err
		}
		candidateBin = extracted
	}
	if err := chmodRegularFileNoFollow(candidateBin, managedCoreBinMode); err != nil {
		return "", err
	}
	return candidateBin, nil
}

func (ci *CoreInstaller) verifyCandidateBinary(ctx context.Context, coreType, candidateBin string) error {
	out, err := runBoundedCommand(ctx, ci.execTimeout, candidateBin, "version")
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("candidate %s version failed: %s", coreType, msg)
		}
		return fmt.Errorf("candidate %s version failed: %w", coreType, err)
	}
	verOut := parseXrayVersionOutput(out)
	if coreType == CoreTypeSingbox {
		verOut = parseSingboxVersionOutput(out)
	}
	if verOut == "" {
		return fmt.Errorf("candidate %s version returned empty output", coreType)
	}

	cfgPath := ci.xrayConfigPath
	if coreType == CoreTypeSingbox {
		cfgPath = ci.singboxConfigPath
	}
	if cfgPath == "" {
		return nil
	}
	info, lerr := os.Lstat(cfgPath)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat active %s config: %w", coreType, lerr)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cfgPath))
	}
	if err := checkNoSymlinkPath(cfgPath, false); err != nil {
		return err
	}

	args := []string{"run", "-test", "-c", cfgPath}
	if coreType == CoreTypeSingbox {
		args = []string{"check", "-c", cfgPath}
	}
	out, err = runBoundedCommand(ctx, ci.execTimeout, candidateBin, args...)
	if err != nil {
		if msg := SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("candidate %s config check failed: %s", coreType, msg)
		}
		return fmt.Errorf("candidate %s config check failed: %w", coreType, err)
	}
	return nil
}

type swapSnapshot struct {
	xrayDir         string
	destBin         string
	prevTarget      string
	sameVersion     bool
	reinstallBackup string
}

func (ci *CoreInstaller) swapAndRestart(ctx context.Context, isSingbox bool, candidateBin, version string, reinstall bool) (bool, error) {
	coreType := CoreTypeXray
	if isSingbox {
		coreType = CoreTypeSingbox
	}
	var rolledBack bool
	execSwap := func(sctx CoreSwapContext) error {
		snap, err := ci.commitBinarySwap(isSingbox, candidateBin, version, reinstall)
		if err != nil {
			return err
		}
		defer snap.cleanupBackup()

		if !isCoreActiveForSwap(ctx, sctx, coreType) {
			return nil
		}

		ci.updateJobState(proto.CoreInstallStateRestarting, 90)
		if err := restartAndVerifyForSwap(ctx, sctx, coreType); err != nil {
			rbErr := ci.rollbackBinarySwap(ctx, coreType, snap, sctx)
			rolledBack = rbErr == nil
			if rbErr != nil {
				return fmt.Errorf("post-swap restart failed: %s; rollback failed: %s", SanitizeError(err), SanitizeError(rbErr))
			}
			return fmt.Errorf("post-swap restart failed (rolled back): %s", SanitizeError(err))
		}
		return nil
	}

	if ci.swapHooks != nil {
		err := ci.swapHooks.ExecuteUnderLock(ctx, execSwap)
		return rolledBack, err
	}
	err := execSwap(nil)
	return rolledBack, err
}

func isCoreActiveForSwap(ctx context.Context, sctx CoreSwapContext, coreType string) bool {
	if sctx == nil {
		return false
	}
	if mc, ok := sctx.(multiCoreSwapContext); ok {
		return mc.IsCoreActiveAndRunning(ctx, coreType)
	}
	return coreType == CoreTypeXray && sctx.IsXrayActiveAndRunning(ctx)
}

func restartAndVerifyForSwap(ctx context.Context, sctx CoreSwapContext, coreType string) error {
	if mc, ok := sctx.(multiCoreSwapContext); ok {
		return mc.RestartAndVerifyCore(ctx, coreType)
	}
	return sctx.RestartAndVerifyXray(ctx)
}

func restartOnlyForSwap(ctx context.Context, sctx CoreSwapContext, coreType string) error {
	if mc, ok := sctx.(multiCoreSwapContext); ok {
		return mc.RestartCoreOnly(ctx, coreType)
	}
	return sctx.RestartXrayOnly(ctx)
}

func (ci *CoreInstaller) commitBinarySwap(isSingbox bool, candidateBin, version string, reinstall bool) (*swapSnapshot, error) {
	safeVersion := filepath.Base(version)
	if safeVersion != version || safeVersion == "." || safeVersion == ".." {
		return nil, fmt.Errorf("%w: invalid version segment", ErrInvalidInstallRequest)
	}
	coreDir := ci.resolveCoreDir(isSingbox)
	versionDir := filepath.Join(coreDir, "versions", safeVersion)
	if err := ci.ensureManagedDirs(versionDir); err != nil {
		return nil, err
	}
	prevTarget, prevVer, hasPrev, err := inspectPrevManagedSymlink(isSingbox, coreDir)
	if err != nil {
		return nil, err
	}
	if hasPrev && prevVer == version && !reinstall {
		return nil, fmt.Errorf("%w: version %s is already active", ErrVersionAlreadyInstalled, version)
	}

	binName := managedBinaryLeafName(isSingbox)
	targetRel := path.Join("versions", safeVersion, binName)
	destBin := filepath.Join(versionDir, binName)

	snap := &swapSnapshot{
		xrayDir:     coreDir,
		destBin:     destBin,
		prevTarget:  prevTarget,
		sameVersion: hasPrev && prevTarget == targetRel,
	}
	if snap.sameVersion {
		backupPath, berr := backupExistingBinaryForRollback(versionDir, destBin)
		if berr != nil {
			return nil, berr
		}
		snap.reinstallBackup = backupPath
	}

	if err := installCandidateBinary(candidateBin, destBin); err != nil {
		snap.cleanupBackup()
		return nil, err
	}

	if !snap.sameVersion {
		if err := updateManagedSymlinks(coreDir, prevTarget, targetRel, hasPrev); err != nil {
			return nil, err
		}
	}
	return snap, nil
}

func managedBinaryLeafName(isSingbox bool) string {
	if isSingbox {
		return "sing-box"
	}
	return CoreTypeXray
}

func inspectPrevManagedSymlink(isSingbox bool, coreDir string) (string, string, bool, error) {
	if isSingbox {
		return inspectManagedSingboxSymlink(coreDir, "current")
	}
	return inspectManagedXraySymlink(coreDir, "current")
}

func installCandidateBinary(candidateBin, destBin string) error {
	if err := atomicSwapFile(candidateBin, destBin); err != nil {
		return err
	}
	return chmodRegularFileNoFollow(destBin, managedCoreBinMode)
}

func updateManagedSymlinks(xrayDir, prevTarget, targetRel string, hasPrev bool) error {
	if hasPrev {
		if err := atomicSwapSymlink(xrayDir, "previous", prevTarget); err != nil {
			return err
		}
	}
	return atomicSwapSymlink(xrayDir, "current", targetRel)
}

func (ci *CoreInstaller) rollbackBinarySwap(ctx context.Context, coreType string, snap *swapSnapshot, sctx CoreSwapContext) error {
	var restoreErr error
	switch {
	case snap.sameVersion && snap.reinstallBackup != "":
		restoreErr = atomicSwapFile(snap.reinstallBackup, snap.destBin)
		if restoreErr == nil {
			snap.reinstallBackup = ""
			restoreErr = chmodRegularFileNoFollow(snap.destBin, managedCoreBinMode)
		}
	case snap.prevTarget != "":
		restoreErr = atomicSwapSymlink(snap.xrayDir, "current", snap.prevTarget)
	default:
		// Fresh managed install: remove current symlink so fallback system binary is restored.
		if err := os.Remove(filepath.Join(snap.xrayDir, "current")); err != nil && !errors.Is(err, os.ErrNotExist) {
			restoreErr = err
		}
		syncDirBestEffort(snap.xrayDir)
	}
	if restoreErr != nil {
		return restoreErr
	}

	if sctx == nil {
		return nil
	}
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRollbackTimeout)
	defer cancel()
	return restartOnlyForSwap(rbCtx, sctx, coreType)
}

func (s *swapSnapshot) cleanupBackup() {
	if s != nil && s.reinstallBackup != "" {
		_ = os.Remove(s.reinstallBackup)
		s.reinstallBackup = ""
	}
}

func (ci *CoreInstaller) createStagingDir(isSingbox bool) (string, error) {
	coreDir := ci.resolveCoreDir(isSingbox)
	if err := ci.ensureManagedDirs(coreDir); err != nil {
		return "", err
	}
	return mkdirTemp0700(coreDir, ".staging-")
}

func (ci *CoreInstaller) ensureManagedDirs(targetDir string) error {
	if err := ensureDirNoSymlinkWithMaxPerm(targetDir, managedCoreDirMode); err != nil {
		return err
	}
	// Verify every managed directory from targetDir up to coresDir has no world bits
	// and explicitly carry 0750 even under UMask=0077 so xray.service (Group=xray)
	// can traverse to current -> versions/<ver>/xray.
	for cur := targetDir; ; cur = filepath.Dir(cur) {
		if err := verifyPrivateLeafDir(cur, managedCoreDirMode); err != nil {
			return err
		}
		chmodDirNoFollow(cur, managedCoreDirMode)
		if cur == ci.coresDir || cur == filepath.Dir(cur) {
			break
		}
	}
	return nil
}

func (ci *CoreInstaller) downloadArtifact(ctx context.Context, targetURL, dstPath string) (string, error) {
	dlCtx, cancel := context.WithTimeout(ctx, ci.downloadTimeout)
	defer cancel()

	client := ci.newDownloadHTTPClient()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("build download request: %w", err)
	}
	req.Header.Set("User-Agent", "waygate-agent")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("https download: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxCoreArtifactBytes {
		return "", ErrArtifactTooLarge
	}

	onProgress := func(written int64) {
		pct := 25
		if resp.ContentLength > 0 {
			pct = 10 + int((written*35)/resp.ContentLength)
			if pct > 45 {
				pct = 45
			}
		}
		ci.updateJobState(proto.CoreInstallStateDownloading, pct)
	}

	actualSHA, written, err := writeStreamToFile0600(dstPath, resp.Body, maxCoreArtifactBytes, onProgress)
	if err != nil {
		return "", err
	}
	if written == 0 {
		return "", errors.New("downloaded artifact is empty")
	}
	return actualSHA, nil
}

func (ci *CoreInstaller) newDownloadHTTPClient() *http.Client {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if ci.downloadTLSConfig != nil {
		tlsCfg = ci.downloadTLSConfig.Clone()
		if tlsCfg.MinVersion < tls.VersionTLS12 {
			tlsCfg.MinVersion = tls.VersionTLS12
		}
	}

	transport := &http.Transport{
		Proxy:                 nil, // Never bypass SSRF dialer via environment proxy.
		DialContext:           ci.safeDialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   defaultInstallDialTimeout,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   ci.downloadTimeout,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			return validateDownloadRedirect(next.URL, via, ci.allowPrivateDownload, ci.downloadURLValidator != nil)
		},
	}
}

func (ci *CoreInstaller) safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid dial address: %w", err)
	}
	if _, err := parseStrictPort(portStr); err != nil {
		return nil, err
	}

	ips, err := ci.resolveAndValidateDialIPs(ctx, host)
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{Timeout: defaultInstallDialTimeout}
	var lastErr error
	for _, ip := range ips {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("no valid IP addresses resolved for download host")
}

func (ci *CoreInstaller) resolveAndValidateDialIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		if literal.Zone() != "" {
			return nil, errors.New("zoned IP addresses are forbidden")
		}
		unmapped := literal.Unmap()
		if !ci.allowPrivateDownload && !isAllowedPublicProbeIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: disallowed download IP %s", unmapped)
		}
		return []netip.Addr{unmapped}, nil
	}

	if !ci.allowPrivateDownload {
		if err := validatePublicProbeHost(host); err != nil {
			return nil, fmt.Errorf("ssrf blocked: %w", err)
		}
	}

	resolved, err := ci.lookupIP(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve download host: %w", err)
	}
	if len(resolved) == 0 {
		return nil, errors.New("download host resolved to no IP addresses")
	}

	out := make([]netip.Addr, 0, len(resolved))
	for _, ip := range resolved {
		unmapped := ip.Unmap()
		if !ci.allowPrivateDownload && !isAllowedPublicProbeIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: download host resolved to private or reserved IP %s", unmapped)
		}
		out = append(out, unmapped)
	}
	return out, nil
}

func validateDownloadRedirect(next *url.URL, via []*http.Request, allowPrivate, hasCustomValidator bool) error {
	if len(via) > maxDownloadRedirects {
		return fmt.Errorf("too many redirects (max %d)", maxDownloadRedirects)
	}
	if next == nil || !strings.EqualFold(next.Scheme, "https") {
		return errors.New("redirect target must use https")
	}
	if next.User != nil {
		return errors.New("credentials in redirect URL are forbidden")
	}
	host := strings.ToLower(next.Hostname())
	if host == "" {
		return errors.New("redirect target host is empty")
	}
	if !allowPrivate {
		if err := validatePublicProbeHost(host); err != nil {
			return fmt.Errorf("ssrf redirect blocked: %w", err)
		}
	}
	if !hasCustomValidator {
		if !isAllowedGitHubAssetHost(host) {
			return fmt.Errorf("redirect host %q is outside GitHub release asset allowlist", host)
		}
		if port := next.Port(); port != "" && port != "443" {
			return fmt.Errorf("redirect port %q is forbidden", port)
		}
	}
	return nil
}

func isAllowedGitHubAssetHost(lowerHost string) bool {
	return lowerHost == "github.com" || strings.HasSuffix(lowerHost, ".githubusercontent.com")
}

func validateInstallCoreType(raw string) (string, error) {
	ct := strings.ToLower(strings.TrimSpace(raw))
	switch ct {
	case CoreTypeXray:
		return CoreTypeXray, nil
	case CoreTypeSingbox:
		return CoreTypeSingbox, nil
	case CoreTypeHAProxy, CoreTypeNone:
		return "", fmt.Errorf("%w: %s is not installable via agent binary installer", ErrUnsupportedCoreInstall, ct)
	default:
		return "", fmt.Errorf("%w: core_type must be xray or singbox", ErrInvalidInstallRequest)
	}
}

func sanitizeInstallSHA256(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if len(h) != 64 {
		return "", errors.New("sha256 must be a 64-character hex digest")
	}
	decoded, err := hex.DecodeString(h)
	if err != nil {
		return "", errors.New("sha256 must be valid hex")
	}
	return hex.EncodeToString(decoded), nil
}

func validateInstallVersion(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || len(raw) > 64 {
		return "", fmt.Errorf("%w: version must be 1..64 non-whitespace characters", ErrInvalidInstallRequest)
	}
	if containsControl(raw) || strings.ContainsAny(raw, `/\`) || strings.Contains(raw, "..") {
		return "", fmt.Errorf("%w: version contains forbidden path characters", ErrInvalidInstallRequest)
	}
	if !coreVersionPattern.MatchString(raw) {
		return "", fmt.Errorf("%w: version must match semver format (e.g. v25.4.0)", ErrInvalidInstallRequest)
	}
	base := filepath.Base(raw)
	if base != raw || base == "." || base == ".." {
		return "", fmt.Errorf("%w: version must be a single path segment", ErrInvalidInstallRequest)
	}
	return base, nil
}

func validateInstallFormat(coreType, raw, urlPath string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(raw))
	lowerPath := strings.ToLower(urlPath)
	if f == "" {
		if coreType == CoreTypeSingbox && (strings.HasSuffix(lowerPath, ".tar.gz") || strings.HasSuffix(lowerPath, ".tgz")) {
			return proto.CoreInstallFormatTarGz, nil
		}
		if coreType == CoreTypeXray && strings.HasSuffix(lowerPath, ".zip") {
			return proto.CoreInstallFormatZip, nil
		}
		return proto.CoreInstallFormatBinary, nil
	}
	switch coreType {
	case CoreTypeSingbox:
		if f != proto.CoreInstallFormatBinary && f != proto.CoreInstallFormatTarGz {
			return "", fmt.Errorf("%w: format must be binary or tar.gz for singbox", ErrInvalidInstallRequest)
		}
	default:
		if f != proto.CoreInstallFormatBinary && f != proto.CoreInstallFormatZip {
			return "", fmt.Errorf("%w: format must be binary or zip for xray", ErrInvalidInstallRequest)
		}
	}
	return f, nil
}

func validateInstallSourceURL(raw string, customValidator func(*url.URL) error) (*url.URL, error) {
	return validateInstallSourceURLForCore(CoreTypeXray, raw, customValidator)
}

func validateInstallSourceURLForCore(coreType, raw string, customValidator func(*url.URL) error) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || len(trimmed) > 2048 || containsControl(trimmed) || strings.ContainsRune(trimmed, '\\') {
		return nil, fmt.Errorf("%w: invalid source_url", ErrInvalidInstallRequest)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed source_url", ErrInvalidInstallRequest)
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("%w: source_url must be https with host and no credentials", ErrInvalidInstallRequest)
	}
	if customValidator != nil {
		if err := customValidator(u); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
		}
		return u, nil
	}
	if err := validateGitHubCoreReleaseURL(coreType, u); err != nil {
		return nil, err
	}
	return u, nil
}

func validateGitHubCoreReleaseURL(coreType string, u *url.URL) error {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if host != "github.com" || (port != "" && port != "443") {
		return fmt.Errorf("%w: source_url host must be github.com", ErrInvalidInstallRequest)
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2e") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return fmt.Errorf("%w: encoded path traversal in source_url is forbidden", ErrInvalidInstallRequest)
	}
	prefix := githubXrayReleasesPrefix
	if coreType == CoreTypeSingbox {
		prefix = githubSingboxReleasesPrefix
	}
	if !strings.HasPrefix(u.Path, prefix) || len(u.Path) <= len(prefix) {
		return fmt.Errorf("%w: source_url must point to https://github.com%s", ErrInvalidInstallRequest, prefix)
	}
	if path.Clean(u.Path) != u.Path || strings.Contains(u.Path, "..") {
		return fmt.Errorf("%w: path traversal in source_url is forbidden", ErrInvalidInstallRequest)
	}
	return nil
}

func writeStreamToFile0600(
	dstPath string,
	r io.Reader,
	maxBytes int64,
	onProgress func(written int64),
) (string, int64, error) {
	//nolint:gosec // G304: dstPath is inside a freshly created 0700 staging directory opened with O_EXCL|O_NOFOLLOW
	f, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, fileMode)
	if err != nil {
		return "", 0, err
	}
	if err := f.Chmod(fileMode); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, err
	}

	hasher := sha256.New()
	written, copyErr := copyBoundedWithProgress(f, hasher, r, maxBytes, onProgress)
	if copyErr != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, copyErr
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), written, nil
}

func copyBoundedWithProgress(
	dst io.Writer,
	hasher io.Writer,
	src io.Reader,
	maxBytes int64,
	onProgress func(written int64),
) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	var lastReported int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxBytes {
				return 0, ErrArtifactTooLarge
			}
			chunk := buf[:n]
			if _, werr := dst.Write(chunk); werr != nil {
				return 0, werr
			}
			_, _ = hasher.Write(chunk)
			if onProgress != nil && total-lastReported >= 256*1024 {
				lastReported = total
				onProgress(total)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, nil
			}
			var maxBytesErr *http.MaxBytesError
			if errors.As(rerr, &maxBytesErr) {
				return 0, ErrArtifactTooLarge
			}
			return 0, rerr
		}
	}
}

func extractXrayFromZip(zipPath, dstPath string) error {
	//nolint:gosec // G304: zipPath is a validated staging artifact opened with O_NOFOLLOW
	f, err := os.OpenFile(zipPath, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxCoreArtifactBytes {
		return fmt.Errorf("%w: invalid zip artifact size or type", ErrInvalidInstallRequest)
	}

	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return fmt.Errorf("%w: invalid zip archive", ErrInvalidInstallRequest)
	}

	targetEntry, err := findSafeZipXrayEntry(zr.File)
	if err != nil {
		return err
	}
	return copyZipEntryToFile0600(targetEntry, dstPath)
}

func findSafeZipXrayEntry(files []*zip.File) (*zip.File, error) {
	var matched *zip.File
	for _, zf := range files {
		if err := validateZipEntryName(zf.Name); err != nil {
			return nil, err
		}
		if path.Clean(zf.Name) != CoreTypeXray {
			continue
		}
		if matched != nil {
			return nil, fmt.Errorf("%w: duplicate xray entry in zip archive", ErrInvalidInstallRequest)
		}
		mode := zf.Mode()
		if mode&os.ModeSymlink != 0 || zf.FileInfo().IsDir() || !mode.IsRegular() {
			return nil, fmt.Errorf("%w: zip xray entry must be a regular file", ErrInvalidInstallRequest)
		}
		if zf.UncompressedSize64 > uint64(maxCoreBinaryUncompressedBytes) {
			return nil, ErrArtifactTooLarge
		}
		matched = zf
	}
	if matched == nil {
		return nil, fmt.Errorf("%w: zip archive does not contain an xray binary entry", ErrInvalidInstallRequest)
	}
	return matched, nil
}

func validateZipEntryName(name string) error {
	if name == "" || strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') {
		return fmt.Errorf("%w: zip entry contains forbidden characters", ErrInvalidInstallRequest)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("%w: zip entry uses absolute path", ErrInvalidInstallRequest)
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: zip archive contains path traversal", ErrInvalidInstallRequest)
		}
	}
	return nil
}

func copyZipEntryToFile0600(zf *zip.File, dstPath string) error {
	rc, err := zf.Open()
	if err != nil {
		return fmt.Errorf("open zip xray entry: %w", err)
	}
	defer func() { _ = rc.Close() }()

	_, written, err := writeStreamToFile0600(dstPath, rc, maxCoreBinaryUncompressedBytes, nil)
	if err != nil {
		return err
	}
	if written == 0 {
		_ = os.Remove(dstPath)
		return fmt.Errorf("%w: extracted xray binary is empty", ErrInvalidInstallRequest)
	}
	return nil
}

func extractSingboxFromTarGz(tarGzPath, dstPath string) error {
	//nolint:gosec // G304: tarGzPath is a validated staging artifact opened with O_NOFOLLOW
	f, err := os.OpenFile(tarGzPath, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxCoreArtifactBytes {
		return fmt.Errorf("%w: invalid tar.gz artifact size or type", ErrInvalidInstallRequest)
	}

	gzr, err := gzip.NewReader(io.LimitReader(f, maxCoreArtifactBytes))
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive", ErrInvalidInstallRequest)
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(io.LimitReader(gzr, maxCoreBinaryUncompressedBytes))
	found := false
	for {
		hdr, herr := tr.Next()
		if errors.Is(herr, io.EOF) {
			break
		}
		if herr != nil {
			return fmt.Errorf("%w: invalid tar archive", ErrInvalidInstallRequest)
		}
		if err := extractSingboxTarEntry(hdr, tr, dstPath, &found); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("%w: tar.gz archive does not contain a sing-box binary entry", ErrInvalidInstallRequest)
	}
	return nil
}

func extractSingboxTarEntry(hdr *tar.Header, tr io.Reader, dstPath string, found *bool) error {
	if err := validateZipEntryName(hdr.Name); err != nil {
		return err
	}
	clean := path.Clean(hdr.Name)
	if path.Base(clean) != "sing-box" || hdr.Typeflag == tar.TypeDir {
		return nil
	}
	if hdr.Typeflag != tar.TypeReg {
		return fmt.Errorf("%w: tar sing-box entry must be a regular file", ErrInvalidInstallRequest)
	}
	if hdr.Size < 0 || hdr.Size > maxCoreBinaryUncompressedBytes {
		return ErrArtifactTooLarge
	}
	if *found {
		return fmt.Errorf("%w: duplicate sing-box entry in tar.gz archive", ErrInvalidInstallRequest)
	}
	*found = true
	_, written, werr := writeStreamToFile0600(dstPath, io.LimitReader(tr, maxCoreBinaryUncompressedBytes), maxCoreBinaryUncompressedBytes, nil)
	if werr != nil {
		return werr
	}
	if written == 0 {
		_ = os.Remove(dstPath)
		return fmt.Errorf("%w: extracted sing-box binary is empty", ErrInvalidInstallRequest)
	}
	return nil
}

func inspectManagedXraySymlink(xrayDir, linkName string) (string, string, bool, error) {
	return inspectManagedCoreSymlink(xrayDir, CoreTypeXray, linkName)
}

func inspectManagedSingboxSymlink(sbDir, linkName string) (string, string, bool, error) {
	return inspectManagedCoreSymlink(sbDir, "sing-box", linkName)
}

// inspectManagedCoreSymlink validates that `<coreDir>/<linkName>` (if present) is a symlink
// strictly targeting `versions/<valid-version>/<binName>` where the target is a regular executable
// file with no intermediate symlinks.
func inspectManagedCoreSymlink(coreDir, binName, linkName string) (string, string, bool, error) {
	linkPath := filepath.Join(coreDir, linkName)
	info, err := os.Lstat(linkPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", "", false, fmt.Errorf("%w: managed %s path is not a symlink", ErrInvalidPath, linkName)
	}

	target, err := os.Readlink(linkPath)
	if err != nil {
		return "", "", false, err
	}
	ver, err := parseManagedCoreSymlinkTarget(target, binName)
	if err != nil {
		return "", "", false, err
	}
	safeVer := filepath.Base(ver)

	var (
		canonicalTarget string
		targetAbs       string
	)
	switch binName {
	case CoreTypeXray:
		canonicalTarget = path.Join("versions", safeVer, CoreTypeXray)
		targetAbs = filepath.Join(coreDir, "versions", safeVer, CoreTypeXray)
	case "sing-box":
		canonicalTarget = path.Join("versions", safeVer, "sing-box")
		targetAbs = filepath.Join(coreDir, "versions", safeVer, "sing-box")
	default:
		return "", "", false, fmt.Errorf("%w: unsupported binary %q", ErrInvalidInstallRequest, binName)
	}
	if err := checkNoSymlinkPath(targetAbs, false); err != nil {
		return "", "", false, err
	}
	tInfo, err := os.Lstat(targetAbs)
	if err != nil {
		return "", "", false, err
	}
	if !tInfo.Mode().IsRegular() || tInfo.Mode().Perm()&0o111 == 0 || tInfo.Mode().Perm()&0o002 != 0 {
		return "", "", false, fmt.Errorf("%w: managed %s binary has invalid type or permissions", ErrInsecurePermissions, binName)
	}
	return canonicalTarget, ver, true, nil
}

func parseManagedCoreSymlinkTarget(target, binName string) (string, error) {
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsRune(target, '\\') || strings.Contains(target, "..") {
		return "", fmt.Errorf("%w: managed symlink target escapes versions directory", ErrSymlink)
	}
	if path.Clean(target) != target {
		return "", fmt.Errorf("%w: non-canonical managed symlink target", ErrSymlink)
	}
	parts := strings.Split(target, "/")
	if len(parts) != 3 || parts[0] != "versions" || parts[2] != binName {
		return "", fmt.Errorf("%w: managed symlink target must match versions/<version>/%s", ErrSymlink, binName)
	}
	ver, err := validateInstallVersion(parts[1])
	if err != nil {
		return "", fmt.Errorf("%w: invalid version in managed symlink target", ErrSymlink)
	}
	return ver, nil
}

func atomicSwapSymlink(dir, linkName, targetRel string) error {
	if err := checkNoSymlinkPath(dir, false); err != nil {
		return err
	}
	linkPath := filepath.Join(dir, linkName)
	if info, err := os.Lstat(linkPath); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%w: refusing to replace non-symlink %s", ErrInvalidPath, linkName)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tmpLink, err := buildRandomTempPath(dir, linkName)
	if err != nil {
		return err
	}
	if err := os.Symlink(targetRel, tmpLink); err != nil {
		return fmt.Errorf("create temp symlink: %w", err)
	}
	if err := os.Rename(tmpLink, linkPath); err != nil {
		_ = os.Remove(tmpLink)
		return fmt.Errorf("atomic swap symlink %s: %w", linkName, err)
	}
	syncDirBestEffort(dir)
	return nil
}

func backupExistingBinaryForRollback(versionDir, destBin string) (string, error) {
	backupPath, err := buildRandomTempPath(versionDir, "xray-rollback")
	if err != nil {
		return "", err
	}
	if err := os.Link(destBin, backupPath); err == nil {
		return backupPath, nil
	}
	// Fallback if hardlink is unsupported on the filesystem: copy into 0600 temp file.
	//nolint:gosec // G304: destBin is a validated managed binary opened with O_NOFOLLOW
	src, err := os.OpenFile(destBin, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }()
	if _, _, err := writeStreamToFile0600(backupPath, src, maxCoreBinaryUncompressedBytes, nil); err != nil {
		return "", err
	}
	return backupPath, nil
}

func chmodRegularFileNoFollow(filePath string, perm os.FileMode) error {
	//nolint:gosec // G304: validated managed binary opened with O_NOFOLLOW before fchmod
	f, err := os.OpenFile(filePath, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(filePath))
		}
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: target is not a regular file", ErrInvalidPath)
	}
	return f.Chmod(perm)
}

func generateInstallJobID() (string, error) {
	var raw [8]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err != nil {
		return "", fmt.Errorf("agent: generate install job id: %w", err)
	}
	return "inst-" + hex.EncodeToString(raw[:]), nil
}
