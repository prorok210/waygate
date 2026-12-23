package selfupdate

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"debug/elf"
	"debug/macho"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/version"
)

const (
	githubWaygateHost           = "github.com"
	githubWaygateReleasesPath   = "/prorok210/waygate/releases"
	githubWaygateDownloadPrefix = "/prorok210/waygate/releases/download/"
	githubWaygateTagPrefix      = "/prorok210/waygate/releases/tag/"
	githubWaygateLatestURL      = "https://github.com/prorok210/waygate/releases/latest"

	maxSelfUpdateSumsBytes              int64 = 1 << 20   // 1 MiB SHA256SUMS cap
	maxSelfUpdateArchiveBytes           int64 = 64 << 20  // 64 MiB release archive / raw binary cap
	maxSelfUpdateBinaryBytes            int64 = 128 << 20 // 128 MiB extracted binary cap
	maxSelfUpdateTotalUncompressedBytes int64 = 192 << 20 // 192 MiB total tar stream cap
	maxSelfUpdateTarEntries                   = 256
	defaultSelfUpdateDownloadTimeout          = 4 * time.Minute
	defaultSelfUpdateExecTimeout              = 15 * time.Second
	DefaultTimeout                            = 5 * time.Minute
	DefaultRestartDelay                       = 250 * time.Millisecond
)

var (
	// ErrSelfUpdateInvalidRequest indicates malformed version tag, target path, archive, or metadata.
	ErrSelfUpdateInvalidRequest = errors.New("agent: invalid self-update request")

	// ErrSelfUpdateInProgress indicates another self-update is already running.
	ErrSelfUpdateInProgress = errors.New("agent: self-update already in progress")

	// ErrSelfUpdateSHA256Mismatch indicates downloaded artifact failed constant-time SHA-256 verification.
	ErrSelfUpdateSHA256Mismatch = errors.New("agent: self-update SHA-256 mismatch")

	// ErrSelfUpdateTooLarge indicates SHA256SUMS, archive, or extracted binary exceeded size limits.
	ErrSelfUpdateTooLarge = errors.New("agent: self-update artifact exceeds size limit")

	// ErrSelfUpdateNotWritable indicates the target binary directory is not writable.
	ErrSelfUpdateNotWritable = errors.New("agent: target binary directory is not writable")

	// ErrSelfUpdatePlatformMismatch indicates the candidate binary does not match current OS/arch.
	ErrSelfUpdatePlatformMismatch = errors.New("agent: self-update binary platform mismatch")

	// ErrSelfUpdateSmokeFailed indicates pre-swap or post-swap `<binary> version` verification failed.
	ErrSelfUpdateSmokeFailed = errors.New("agent: self-update smoke check failed")

	selfUpdateTagPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z]+)*$`)
	sha256HexPattern     = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// SelfUpdaterConfig configures SelfUpdater.
type SelfUpdaterConfig struct {
	CurrentVersion  string
	BinaryPath      string
	DownloadTimeout time.Duration
	ExecTimeout     time.Duration

	// Test-only hooks (never configurable via HTTP API, config file, env, or CLI).
	AllowPrivateDownload bool
	DownloadTLSConfig    *tls.Config
	DownloadURLValidator func(*url.URL) error
	ReleaseBaseURL       string
	LookupIP             func(ctx context.Context, host string) ([]netip.Addr, error)
	GOOS                 string
	GOARCH               string
	PostSwapSmokeHook    func(ctx context.Context, binaryPath, targetTag string) error
}

// SelfUpdater downloads, SHA-256 verifies, extracts, smoke-checks, and atomically swaps
// the waygate-agent executable while maintaining a rollback backup at `<binary>.prev`.
type SelfUpdater struct {
	currentVersion       string
	defaultBinaryPath    string
	downloadTimeout      time.Duration
	execTimeout          time.Duration
	allowPrivateDownload bool
	downloadTLSConfig    *tls.Config
	downloadURLValidator func(*url.URL) error
	releaseBaseURL       string
	lookupIP             func(ctx context.Context, host string) ([]netip.Addr, error)
	goos                 string
	goarch               string
	postSwapSmokeHook    func(ctx context.Context, binaryPath, targetTag string) error

	mu       sync.Mutex
	updating bool
}

// NewSelfUpdater validates cfg and initializes a SelfUpdater.
// It does not touch the target binary directory until Update is invoked so agents
// running under read-only binary paths (e.g. ProtectSystem=strict) still start cleanly.
func NewSelfUpdater(cfg SelfUpdaterConfig) (*SelfUpdater, error) {
	curVer := strings.TrimSpace(cfg.CurrentVersion)
	if curVer == "" {
		curVer = version.Version
	}
	dlTimeout := cfg.DownloadTimeout
	if dlTimeout <= 0 {
		dlTimeout = defaultSelfUpdateDownloadTimeout
	}
	execTimeout := cfg.ExecTimeout
	if execTimeout <= 0 {
		execTimeout = defaultSelfUpdateExecTimeout
	}
	lookupIP := cfg.LookupIP
	if lookupIP == nil {
		lookupIP = safeio.DefaultProbeLookupIP
	}
	goos := strings.TrimSpace(cfg.GOOS)
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := strings.TrimSpace(cfg.GOARCH)
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	var dlTLS *tls.Config
	if cfg.DownloadTLSConfig != nil {
		dlTLS = cfg.DownloadTLSConfig.Clone()
	}
	releaseBase := "https://" + githubWaygateHost + githubWaygateReleasesPath
	if cfg.DownloadURLValidator != nil && strings.TrimSpace(cfg.ReleaseBaseURL) != "" {
		releaseBase = strings.TrimRight(strings.TrimSpace(cfg.ReleaseBaseURL), "/")
	}
	return &SelfUpdater{
		currentVersion:       curVer,
		defaultBinaryPath:    strings.TrimSpace(cfg.BinaryPath),
		downloadTimeout:      dlTimeout,
		execTimeout:          execTimeout,
		allowPrivateDownload: cfg.AllowPrivateDownload,
		downloadTLSConfig:    dlTLS,
		downloadURLValidator: cfg.DownloadURLValidator,
		releaseBaseURL:       releaseBase,
		lookupIP:             lookupIP,
		goos:                 goos,
		goarch:               goarch,
		postSwapSmokeHook:    cfg.PostSwapSmokeHook,
	}, nil
}

// Options configures a single self-update invocation.
type Options struct {
	Version    string
	BinaryPath string
}

// Update executes a serialized, checksum-verified, atomic self-update for the
// target binary path (defaulting to os.Executable()).
func (u *SelfUpdater) Update(ctx context.Context, req proto.SelfUpdateRequest) (proto.SelfUpdateResponse, error) {
	return u.UpdateWithOptions(ctx, Options{Version: req.Version})
}

// UpdateWithOptions executes a serialized self-update with an optional target binary path override.
func (u *SelfUpdater) UpdateWithOptions(ctx context.Context, opts Options) (proto.SelfUpdateResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !u.tryStart() {
		return proto.SelfUpdateResponse{}, ErrSelfUpdateInProgress
	}
	defer u.finish()

	rawVer := strings.TrimSpace(opts.Version)
	if rawVer != opts.Version {
		return proto.SelfUpdateResponse{}, fmt.Errorf("%w: version must not contain surrounding whitespace", ErrSelfUpdateInvalidRequest)
	}

	targetPath, existingPerm, err := u.resolveAndValidateTarget(opts.BinaryPath)
	if err != nil {
		return proto.SelfUpdateResponse{}, err
	}
	// Short-circuit pinned no-op updates before touching targetDir so read-only
	// deployments (e.g. ProtectSystem=strict) report AlreadyCurrent cleanly.
	if rawVer != "" && rawVer != "latest" {
		tag, terr := validateSelfUpdateTag(rawVer)
		if terr != nil {
			return proto.SelfUpdateResponse{}, terr
		}
		if versionsEqual(u.currentVersion, tag) {
			return proto.SelfUpdateResponse{
				Updated:         false,
				AlreadyCurrent:  true,
				PreviousVersion: u.currentVersion,
				Version:         tag,
				BinaryPath:      targetPath,
			}, nil
		}
	}

	backupPath := targetPath + ".prev"
	if err := checkBackupPathSafe(backupPath); err != nil {
		return proto.SelfUpdateResponse{}, err
	}

	targetDir := filepath.Dir(targetPath)
	stagingDir, err := createSelfUpdateStagingDir(targetDir)
	if err != nil {
		return proto.SelfUpdateResponse{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	// Share a single deadline across latest lookup, SHA256SUMS, archive download,
	// and smoke checks so total runtime stays within the HTTP transfer/write timeout.
	opCtx, cancel := context.WithTimeout(ctx, u.downloadTimeout)
	defer cancel()

	return u.performUpdate(opCtx, rawVer, targetPath, backupPath, existingPerm, stagingDir)
}

func (u *SelfUpdater) tryStart() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.updating {
		return false
	}
	u.updating = true
	return true
}

func (u *SelfUpdater) finish() {
	u.mu.Lock()
	u.updating = false
	u.mu.Unlock()
}

func (u *SelfUpdater) performUpdate(
	ctx context.Context,
	rawVer, targetPath, backupPath string,
	existingPerm os.FileMode,
	stagingDir string,
) (proto.SelfUpdateResponse, error) {
	targetTag, err := u.resolveTargetTag(ctx, rawVer)
	if err != nil {
		return proto.SelfUpdateResponse{}, err
	}
	if versionsEqual(u.currentVersion, targetTag) {
		return proto.SelfUpdateResponse{
			Updated:         false,
			AlreadyCurrent:  true,
			PreviousVersion: u.currentVersion,
			Version:         targetTag,
			BinaryPath:      targetPath,
		}, nil
	}

	candidateBin, err := u.downloadAndPrepareCandidate(ctx, targetTag, existingPerm, stagingDir)
	if err != nil {
		return proto.SelfUpdateResponse{}, err
	}

	if err := u.verifyCandidateSmoke(ctx, candidateBin, targetTag); err != nil {
		return proto.SelfUpdateResponse{}, err
	}

	if err := u.swapWithBackupAndVerify(ctx, candidateBin, targetPath, backupPath, targetTag, existingPerm); err != nil {
		return proto.SelfUpdateResponse{}, err
	}

	return proto.SelfUpdateResponse{
		Updated:         true,
		PreviousVersion: u.currentVersion,
		Version:         targetTag,
		BinaryPath:      targetPath,
		BackupPath:      backupPath,
	}, nil
}

func (u *SelfUpdater) resolveAndValidateTarget(override string) (string, os.FileMode, error) {
	raw := strings.TrimSpace(override)
	if raw == "" {
		raw = u.defaultBinaryPath
	}
	if raw == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", 0, fmt.Errorf("agent: resolve executable path: %w", err)
		}
		raw = exe
	}
	clean, err := safeio.ValidateFilePath(raw)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrSelfUpdateInvalidRequest, err)
	}
	if !filepath.IsAbs(clean) {
		abs, aerr := filepath.Abs(clean)
		if aerr != nil {
			return "", 0, fmt.Errorf("%w: resolve binary path: %w", ErrSelfUpdateInvalidRequest, aerr)
		}
		clean = abs
	}
	if err := safeio.CheckNoSymlinkPath(clean, false); err != nil {
		return "", 0, err
	}
	fi, err := os.Lstat(clean)
	if err != nil {
		return "", 0, fmt.Errorf("agent: stat target binary: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "", 0, fmt.Errorf("%w: %s", safeio.ErrSymlink, filepath.Base(clean))
	}
	if !fi.Mode().IsRegular() {
		return "", 0, fmt.Errorf("%w: target binary is not a regular file", ErrSelfUpdateInvalidRequest)
	}
	perm := safeExecutableMode(fi.Mode().Perm())
	return clean, perm, nil
}

func safeExecutableMode(existing os.FileMode) os.FileMode {
	return (existing & 0o755) | 0o700
}

func checkBackupPathSafe(backupPath string) error {
	if err := safeio.CheckNoSymlinkPath(backupPath, true); err != nil {
		return err
	}
	return safeio.CheckTargetRegularOrMissing(backupPath)
}

func createSelfUpdateStagingDir(targetDir string) (string, error) {
	stagingDir, err := safeio.MkdirTemp0700(targetDir, ".waygate-agent-update-")
	if err != nil {
		if isNotWritableErr(err) {
			return "", fmt.Errorf("%w: %w", ErrSelfUpdateNotWritable, err)
		}
		return "", err
	}
	return stagingDir, nil
}

func isNotWritableErr(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.EROFS)
}

func (u *SelfUpdater) resolveTargetTag(ctx context.Context, raw string) (string, error) {
	if raw == "" || raw == "latest" {
		return u.fetchLatestReleaseTag(ctx)
	}
	return validateSelfUpdateTag(raw)
}

func validateSelfUpdateTag(raw string) (string, error) {
	if raw == "" || len(raw) > 64 || safeio.ContainsControl(raw) || strings.ContainsAny(raw, `/\`) || strings.Contains(raw, "..") {
		return "", fmt.Errorf("%w: invalid release version tag", ErrSelfUpdateInvalidRequest)
	}
	if !selfUpdateTagPattern.MatchString(raw) {
		return "", fmt.Errorf("%w: version tag must match vX.Y.Z format", ErrSelfUpdateInvalidRequest)
	}
	return raw, nil
}

func versionsEqual(current, target string) bool {
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	t := strings.TrimPrefix(strings.TrimSpace(target), "v")
	return c != "" && c == t
}

func (u *SelfUpdater) validateReleaseURL(rawURL, requiredPrefix string) (*url.URL, error) {
	parsed, err := parseHTTPSReleaseURL(rawURL)
	if err != nil {
		return nil, err
	}
	if u.downloadURLValidator != nil {
		if err := u.downloadURLValidator(parsed); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSelfUpdateInvalidRequest, err)
		}
		return parsed, nil
	}
	if err := validateOfficialGitHubReleaseURL(parsed, requiredPrefix); err != nil {
		return nil, err
	}
	return parsed, nil
}

func parseHTTPSReleaseURL(rawURL string) (*url.URL, error) {
	if rawURL == "" || len(rawURL) > 2048 || safeio.ContainsControl(rawURL) || strings.ContainsRune(rawURL, '\\') {
		return nil, fmt.Errorf("%w: invalid release URL", ErrSelfUpdateInvalidRequest)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed release URL", ErrSelfUpdateInvalidRequest)
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%w: release URL must use https without credentials", ErrSelfUpdateInvalidRequest)
	}
	return parsed, nil
}

func validateOfficialGitHubReleaseURL(parsed *url.URL, requiredPrefix string) error {
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if host != githubWaygateHost || (port != "" && port != "443") {
		return fmt.Errorf("%w: release URL host must be %s", ErrSelfUpdateInvalidRequest, githubWaygateHost)
	}
	escaped := strings.ToLower(parsed.EscapedPath())
	if strings.Contains(escaped, "%2e") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return fmt.Errorf("%w: encoded traversal in release URL is forbidden", ErrSelfUpdateInvalidRequest)
	}
	if !strings.HasPrefix(parsed.Path, requiredPrefix) || path.Clean(parsed.Path) != parsed.Path || strings.Contains(parsed.Path, "..") {
		return fmt.Errorf("%w: release URL outside official waygate releases path", ErrSelfUpdateInvalidRequest)
	}
	return nil
}

func (u *SelfUpdater) fetchLatestReleaseTag(ctx context.Context) (string, error) {
	latestRaw := githubWaygateLatestURL
	if u.downloadURLValidator != nil {
		latestRaw = u.releaseBaseURL + "/latest"
	}
	latestURL, err := u.validateReleaseURL(latestRaw, githubWaygateReleasesPath+"/latest")
	if err != nil {
		return "", err
	}

	dlCtx, cancel := context.WithTimeout(ctx, u.downloadTimeout)
	defer cancel()

	client := u.newHTTPClient(true)
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, latestURL.String(), nil)
	if err != nil {
		return "", fmt.Errorf("agent: build latest release request: %w", err)
	}
	req.Header.Set("User-Agent", "waygate-agent")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("agent: fetch latest release: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently &&
		resp.StatusCode != http.StatusTemporaryRedirect && resp.StatusCode != http.StatusPermanentRedirect {
		return "", fmt.Errorf("agent: expected redirect from latest release, got HTTP %d", resp.StatusCode)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", errors.New("agent: latest release redirect missing Location header")
	}
	targetURL, err := latestURL.Parse(loc)
	if err != nil {
		return "", fmt.Errorf("%w: malformed latest redirect location", ErrSelfUpdateInvalidRequest)
	}
	validated, err := u.validateReleaseURL(targetURL.String(), githubWaygateTagPrefix)
	if err != nil {
		return "", err
	}
	idx := strings.Index(validated.Path, "/releases/tag/")
	if idx < 0 {
		return "", fmt.Errorf("%w: latest redirect did not target a release tag", ErrSelfUpdateInvalidRequest)
	}
	tag := strings.TrimPrefix(validated.Path[idx:], "/releases/tag/")
	return validateSelfUpdateTag(tag)
}

func (u *SelfUpdater) downloadAndPrepareCandidate(
	ctx context.Context,
	tag string,
	targetPerm os.FileMode,
	stagingDir string,
) (string, error) {
	sumsURL, err := u.validateReleaseURL(
		u.releaseBaseURL+"/download/"+tag+"/SHA256SUMS",
		githubWaygateDownloadPrefix,
	)
	if err != nil {
		return "", err
	}
	sumsData, err := u.fetchBoundedBytes(ctx, sumsURL.String(), maxSelfUpdateSumsBytes)
	if err != nil {
		return "", fmt.Errorf("agent: download SHA256SUMS: %w", err)
	}

	assetName, expectedSHA, isTarGz, err := selectSelfUpdateAsset(sumsData, tag, u.goos, u.goarch)
	if err != nil {
		return "", err
	}
	assetURL, err := u.validateReleaseURL(
		u.releaseBaseURL+"/download/"+tag+"/"+assetName,
		githubWaygateDownloadPrefix,
	)
	if err != nil {
		return "", err
	}

	artifactPath := filepath.Join(stagingDir, "artifact.tmp")
	actualSHA, err := u.downloadToFile0600(ctx, assetURL.String(), artifactPath, maxSelfUpdateArchiveBytes)
	if err != nil {
		return "", fmt.Errorf("agent: download %s: %w", assetName, err)
	}
	if subtle.ConstantTimeCompare([]byte(expectedSHA), []byte(actualSHA)) != 1 {
		return "", ErrSelfUpdateSHA256Mismatch
	}

	candidateBin := artifactPath
	if isTarGz {
		extracted := filepath.Join(stagingDir, "waygate-agent")
		if err := extractAgentFromTarGz(artifactPath, extracted); err != nil {
			return "", err
		}
		candidateBin = extracted
	}

	if err := verifyBinaryPlatform(candidateBin, u.goos, u.goarch); err != nil {
		return "", err
	}
	if err := safeio.ChmodRegularFileNoFollow(candidateBin, targetPerm); err != nil {
		return "", err
	}
	return candidateBin, nil
}

type sumAssetEntry struct {
	name string
	sha  string
}

func selectSelfUpdateAsset(sums []byte, tag, goos, goarch string) (name, sha string, isTarGz bool, err error) {
	if goos == "" || goarch == "" {
		return "", "", false, fmt.Errorf("%w: target OS and arch are required", ErrSelfUpdateInvalidRequest)
	}
	entries, err := parseSHA256SumsEntries(sums)
	if err != nil {
		return "", "", false, err
	}
	return pickSelfUpdateAsset(entries, tag, goos, goarch)
}

func parseSHA256SumsEntries(sums []byte) ([]sumAssetEntry, error) {
	seenNames := make(map[string]struct{})
	var entries []sumAssetEntry
	scanner := bufio.NewScanner(strings.NewReader(string(sums)))
	scanner.Buffer(make([]byte, 0, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		entryName, entrySHA, ok := parseSHA256SumsLine(line)
		if !ok {
			continue
		}
		if err := validateAssetFilename(entryName); err != nil {
			return nil, err
		}
		if _, dup := seenNames[entryName]; dup {
			return nil, fmt.Errorf("%w: duplicate entry %q in SHA256SUMS", ErrSelfUpdateInvalidRequest, entryName)
		}
		seenNames[entryName] = struct{}{}
		entries = append(entries, sumAssetEntry{name: entryName, sha: entrySHA})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%w: parse SHA256SUMS: %w", ErrSelfUpdateInvalidRequest, err)
	}
	return entries, nil
}

func pickSelfUpdateAsset(entries []sumAssetEntry, tag, goos, goarch string) (name, sha string, isTarGz bool, err error) {
	exactTar := fmt.Sprintf("waygate-agent_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), goos, goarch)
	tarSuffix := fmt.Sprintf("_%s_%s.tar.gz", goos, goarch)
	rawName := fmt.Sprintf("waygate-agent-%s-%s", goos, goarch)

	var (
		exactMatch *sumAssetEntry
		tarMatches []sumAssetEntry
		rawMatches []sumAssetEntry
	)
	for i := range entries {
		entry := entries[i]
		switch {
		case entry.name == exactTar:
			e := entry
			exactMatch = &e
		case strings.HasPrefix(entry.name, "waygate-agent_") && strings.HasSuffix(entry.name, tarSuffix):
			tarMatches = append(tarMatches, entry)
		case entry.name == rawName:
			rawMatches = append(rawMatches, entry)
		}
	}
	if exactMatch != nil {
		return exactMatch.name, exactMatch.sha, true, nil
	}
	if len(tarMatches) == 1 {
		return tarMatches[0].name, tarMatches[0].sha, true, nil
	}
	if len(tarMatches) > 1 {
		return "", "", false, fmt.Errorf("%w: multiple tarball entries for %s/%s in SHA256SUMS", ErrSelfUpdateInvalidRequest, goos, goarch)
	}
	if len(rawMatches) == 1 {
		return rawMatches[0].name, rawMatches[0].sha, false, nil
	}
	return "", "", false, fmt.Errorf("%w: no matching waygate-agent artifact for %s/%s in SHA256SUMS", ErrSelfUpdateInvalidRequest, goos, goarch)
}

func parseSHA256SumsLine(line string) (name, sha string, ok bool) {
	hashPart, rest, found := strings.Cut(line, "  ")
	if !found || !sha256HexPattern.MatchString(hashPart) || rest == "" {
		return "", "", false
	}
	return rest, strings.ToLower(hashPart), true
}

func validateAssetFilename(name string) error {
	if name == "" || safeio.ContainsControl(name) || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.ContainsAny(name, " \t") {
		return fmt.Errorf("%w: unsafe artifact filename in SHA256SUMS", ErrSelfUpdateInvalidRequest)
	}
	if path.Base(name) != name || name == "." {
		return fmt.Errorf("%w: artifact filename must be a single path segment", ErrSelfUpdateInvalidRequest)
	}
	return nil
}

func (u *SelfUpdater) fetchBoundedBytes(ctx context.Context, targetURL string, maxBytes int64) ([]byte, error) {
	dlCtx, cancel := context.WithTimeout(ctx, u.downloadTimeout)
	defer cancel()

	resp, err := u.doDownloadGET(dlCtx, targetURL)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.ContentLength > maxBytes {
		return nil, ErrSelfUpdateTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrSelfUpdateTooLarge
	}
	if len(data) == 0 {
		return nil, errors.New("downloaded response is empty")
	}
	return data, nil
}

func (u *SelfUpdater) downloadToFile0600(ctx context.Context, targetURL, dstPath string, maxBytes int64) (string, error) {
	dlCtx, cancel := context.WithTimeout(ctx, u.downloadTimeout)
	defer cancel()

	resp, err := u.doDownloadGET(dlCtx, targetURL)
	if err != nil {
		return "", err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.ContentLength > maxBytes {
		return "", ErrSelfUpdateTooLarge
	}
	actualSHA, written, err := safeio.WriteStreamToFile0600(dstPath, resp.Body, maxBytes, nil)
	if err != nil {
		if errors.Is(err, safeio.ErrArtifactTooLarge) {
			return "", ErrSelfUpdateTooLarge
		}
		return "", err
	}
	if written == 0 {
		return "", errors.New("downloaded artifact is empty")
	}
	return actualSHA, nil
}

func (u *SelfUpdater) doDownloadGET(ctx context.Context, targetURL string) (*http.Response, error) {
	client := u.newHTTPClient(false)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build download request: %w", err)
	}
	req.Header.Set("User-Agent", "waygate-agent")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("https download: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	return resp, nil
}

func (u *SelfUpdater) newHTTPClient(noRedirect bool) *http.Client {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if u.downloadTLSConfig != nil {
		tlsCfg = u.downloadTLSConfig.Clone()
		if tlsCfg.MinVersion < tls.VersionTLS12 {
			tlsCfg.MinVersion = tls.VersionTLS12
		}
	}
	transport := &http.Transport{
		Proxy:                 nil, // Never bypass SSRF dialer via environment proxy.
		DialContext:           u.safeDialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   safeio.DefaultDownloadDialTimeout,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}
	checkRedirect := func(next *http.Request, via []*http.Request) error {
		return safeio.ValidateDownloadRedirect(next.URL, via, u.allowPrivateDownload, u.downloadURLValidator != nil)
	}
	if noRedirect {
		checkRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return &http.Client{
		Transport:     transport,
		Timeout:       u.downloadTimeout,
		CheckRedirect: checkRedirect,
	}
}

func (u *SelfUpdater) safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid dial address: %w", err)
	}
	if _, err := safeio.ParseStrictPort(portStr); err != nil {
		return nil, err
	}
	ips, err := u.resolveAndValidateDialIPs(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: safeio.DefaultDownloadDialTimeout}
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

func (u *SelfUpdater) resolveAndValidateDialIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		if literal.Zone() != "" {
			return nil, errors.New("zoned IP addresses are forbidden")
		}
		unmapped := literal.Unmap()
		if !u.allowPrivateDownload && !safeio.IsAllowedPublicProbeIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: disallowed download IP %s", unmapped)
		}
		return []netip.Addr{unmapped}, nil
	}
	if !u.allowPrivateDownload {
		if err := safeio.ValidatePublicProbeHost(host); err != nil {
			return nil, fmt.Errorf("ssrf blocked: %w", err)
		}
	}
	resolved, err := u.lookupIP(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve download host: %w", err)
	}
	if len(resolved) == 0 {
		return nil, errors.New("download host resolved to no IP addresses")
	}
	out := make([]netip.Addr, 0, len(resolved))
	for _, ip := range resolved {
		unmapped := ip.Unmap()
		if !u.allowPrivateDownload && !safeio.IsAllowedPublicProbeIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: download host resolved to private or reserved IP %s", unmapped)
		}
		out = append(out, unmapped)
	}
	return out, nil
}

func extractAgentFromTarGz(tarGzPath, dstPath string) error {
	//nolint:gosec // G304: tarGzPath is inside a freshly created 0700 staging dir opened with O_NOFOLLOW
	f, err := os.OpenFile(tarGzPath, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxSelfUpdateArchiveBytes {
		return fmt.Errorf("%w: invalid tar.gz artifact size or type", ErrSelfUpdateInvalidRequest)
	}
	gzr, err := gzip.NewReader(io.LimitReader(f, maxSelfUpdateArchiveBytes))
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive", ErrSelfUpdateInvalidRequest)
	}
	defer func() { _ = gzr.Close() }()

	return scanAndExtractAgentTar(tar.NewReader(io.LimitReader(gzr, maxSelfUpdateTotalUncompressedBytes)), dstPath)
}

func scanAndExtractAgentTar(tr *tar.Reader, dstPath string) error {
	var (
		found   bool
		entries int
	)
	for {
		hdr, herr := tr.Next()
		if errors.Is(herr, io.EOF) {
			break
		}
		if herr != nil {
			return fmt.Errorf("%w: invalid tar archive", ErrSelfUpdateInvalidRequest)
		}
		entries++
		if entries > maxSelfUpdateTarEntries {
			return fmt.Errorf("%w: tar archive exceeds entry limit", ErrSelfUpdateTooLarge)
		}
		if err := handleAgentTarEntry(hdr, tr, dstPath, &found); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("%w: tar.gz archive does not contain a waygate-agent binary", ErrSelfUpdateInvalidRequest)
	}
	return nil
}

func handleAgentTarEntry(hdr *tar.Header, tr io.Reader, dstPath string, found *bool) error {
	if err := validateTarEntryName(hdr.Name); err != nil {
		return err
	}
	if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
		return fmt.Errorf("%w: symlinks and hardlinks are forbidden in release archive", ErrSelfUpdateInvalidRequest)
	}
	if path.Clean(hdr.Name) != "waygate-agent" || hdr.Typeflag == tar.TypeDir {
		return nil
	}
	if hdr.Typeflag != tar.TypeReg {
		return fmt.Errorf("%w: tar waygate-agent entry must be a regular file", ErrSelfUpdateInvalidRequest)
	}
	if hdr.Size <= 0 {
		return fmt.Errorf("%w: tar waygate-agent entry must be non-empty", ErrSelfUpdateInvalidRequest)
	}
	if hdr.Size > maxSelfUpdateBinaryBytes {
		return ErrSelfUpdateTooLarge
	}
	if *found {
		return fmt.Errorf("%w: duplicate waygate-agent entry in tar.gz archive", ErrSelfUpdateInvalidRequest)
	}
	*found = true
	_, written, err := safeio.WriteStreamToFile0600(dstPath, io.LimitReader(tr, maxSelfUpdateBinaryBytes+1), maxSelfUpdateBinaryBytes, nil)
	if err != nil {
		if errors.Is(err, safeio.ErrArtifactTooLarge) {
			return ErrSelfUpdateTooLarge
		}
		return err
	}
	if written != hdr.Size {
		_ = os.Remove(dstPath)
		return fmt.Errorf("%w: extracted waygate-agent size mismatch", ErrSelfUpdateInvalidRequest)
	}
	return nil
}

func validateTarEntryName(name string) error {
	if name == "" || strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') {
		return fmt.Errorf("%w: tar entry contains forbidden characters", ErrSelfUpdateInvalidRequest)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("%w: tar entry uses absolute path", ErrSelfUpdateInvalidRequest)
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: tar archive contains path traversal", ErrSelfUpdateInvalidRequest)
		}
	}
	return nil
}

func verifyBinaryPlatform(binPath, expectedOS, expectedArch string) error {
	//nolint:gosec // G304: candidate binary is inside validated 0700 staging dir opened with O_NOFOLLOW
	f, err := os.OpenFile(binPath, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 {
		return fmt.Errorf("%w: candidate binary must be a non-empty regular file", ErrSelfUpdateInvalidRequest)
	}

	switch expectedOS {
	case "linux":
		return verifyELFPlatform(f, expectedArch)
	case "darwin":
		return verifyMachOPlatform(f, expectedArch)
	default:
		return fmt.Errorf("%w: unsupported OS %q", ErrSelfUpdatePlatformMismatch, expectedOS)
	}
}

func verifyELFPlatform(f *os.File, expectedArch string) error {
	ef, err := elf.NewFile(f)
	if err != nil {
		return fmt.Errorf("%w: candidate is not a valid ELF executable", ErrSelfUpdatePlatformMismatch)
	}
	defer func() { _ = ef.Close() }()

	if ef.Type != elf.ET_EXEC && ef.Type != elf.ET_DYN {
		return fmt.Errorf("%w: ELF binary is not executable", ErrSelfUpdatePlatformMismatch)
	}
	if ef.OSABI != elf.ELFOSABI_NONE && ef.OSABI != elf.ELFOSABI_LINUX {
		return fmt.Errorf("%w: unexpected ELF OSABI %s", ErrSelfUpdatePlatformMismatch, ef.OSABI)
	}
	wantMachine, wantClass, err := expectedELFArch(expectedArch)
	if err != nil {
		return err
	}
	if ef.Machine != wantMachine || ef.Class != wantClass {
		return fmt.Errorf("%w: expected linux/%s ELF, got %s/%s", ErrSelfUpdatePlatformMismatch, expectedArch, ef.Machine, ef.Class)
	}
	return nil
}

func expectedELFArch(goarch string) (elf.Machine, elf.Class, error) {
	switch goarch {
	case "amd64":
		return elf.EM_X86_64, elf.ELFCLASS64, nil
	case "arm64":
		return elf.EM_AARCH64, elf.ELFCLASS64, nil
	case "386":
		return elf.EM_386, elf.ELFCLASS32, nil
	case "arm":
		return elf.EM_ARM, elf.ELFCLASS32, nil
	default:
		return elf.EM_NONE, elf.ELFCLASSNONE, fmt.Errorf("%w: unsupported linux arch %q", ErrSelfUpdatePlatformMismatch, goarch)
	}
}

func verifyMachOPlatform(f *os.File, expectedArch string) error {
	mf, err := macho.NewFile(f)
	if err != nil {
		return fmt.Errorf("%w: candidate is not a valid Mach-O executable", ErrSelfUpdatePlatformMismatch)
	}
	defer func() { _ = mf.Close() }()

	if mf.Type != macho.TypeExec {
		return fmt.Errorf("%w: Mach-O binary is not executable", ErrSelfUpdatePlatformMismatch)
	}
	var wantCPU macho.Cpu
	switch expectedArch {
	case "amd64":
		wantCPU = macho.CpuAmd64
	case "arm64":
		wantCPU = macho.CpuArm64
	default:
		return fmt.Errorf("%w: unsupported darwin arch %q", ErrSelfUpdatePlatformMismatch, expectedArch)
	}
	if mf.Cpu != wantCPU {
		return fmt.Errorf("%w: expected darwin/%s Mach-O, got %s", ErrSelfUpdatePlatformMismatch, expectedArch, mf.Cpu)
	}
	return nil
}

func (u *SelfUpdater) verifyCandidateSmoke(ctx context.Context, binaryPath, targetTag string) error {
	out, err := safeio.RunBoundedCommand(ctx, u.execTimeout, binaryPath, "version")
	if err != nil {
		if msg := safeio.SanitizeText(out, 160); msg != "" {
			return fmt.Errorf("%w: %s: %w", ErrSelfUpdateSmokeFailed, msg, err)
		}
		return fmt.Errorf("%w: %w", ErrSelfUpdateSmokeFailed, err)
	}
	trimmed := strings.TrimSpace(out)
	if !strings.HasPrefix(trimmed, "waygate-agent ") {
		return fmt.Errorf("%w: unexpected version output prefix", ErrSelfUpdateSmokeFailed)
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 2 || !versionsEqual(fields[1], targetTag) {
		return fmt.Errorf("%w: candidate reported unexpected version", ErrSelfUpdateSmokeFailed)
	}
	return nil
}

func (u *SelfUpdater) swapWithBackupAndVerify(
	ctx context.Context,
	candidateBin, targetPath, backupPath, targetTag string,
	targetPerm os.FileMode,
) error {
	if err := backupTargetBinary(targetPath, backupPath, targetPerm); err != nil {
		if isNotWritableErr(err) {
			return fmt.Errorf("%w: %w", ErrSelfUpdateNotWritable, err)
		}
		return fmt.Errorf("agent: backup existing binary: %w", err)
	}
	if err := safeio.AtomicSwapFile(candidateBin, targetPath); err != nil {
		if isNotWritableErr(err) {
			return fmt.Errorf("%w: %w", ErrSelfUpdateNotWritable, err)
		}
		return err
	}

	var postErr error
	if u.postSwapSmokeHook != nil {
		postErr = u.postSwapSmokeHook(ctx, targetPath, targetTag)
	} else {
		postErr = u.verifyCandidateSmoke(ctx, targetPath, targetTag)
	}
	if postErr != nil {
		if rbErr := safeio.AtomicSwapFile(backupPath, targetPath); rbErr != nil {
			return fmt.Errorf("%w: post-swap check failed (%w); rollback failed (%w)", ErrSelfUpdateSmokeFailed, postErr, rbErr)
		}
		return fmt.Errorf("%w: post-swap check failed (rolled back): %w", ErrSelfUpdateSmokeFailed, postErr)
	}
	return nil
}

func backupTargetBinary(targetPath, backupPath string, perm os.FileMode) error {
	if err := checkBackupPathSafe(backupPath); err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	tmpBackup, err := safeio.BuildRandomTempPath(dir, filepath.Base(backupPath))
	if err != nil {
		return err
	}
	if err := os.Link(targetPath, tmpBackup); err != nil {
		if cerr := copyFileNoFollowWithMode(targetPath, tmpBackup, perm); cerr != nil {
			_ = os.Remove(tmpBackup)
			return cerr
		}
	}
	if err := safeio.AtomicSwapFile(tmpBackup, backupPath); err != nil {
		_ = os.Remove(tmpBackup)
		return err
	}
	return nil
}

func copyFileNoFollowWithMode(srcPath, dstPath string, perm os.FileMode) error {
	//nolint:gosec // G304: validated regular binary opened with O_NOFOLLOW
	src, err := os.OpenFile(srcPath, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	fi, err := src.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: source binary is not a regular file", ErrSelfUpdateInvalidRequest)
	}
	//nolint:gosec // G304: random temp path in target directory opened with O_EXCL|O_NOFOLLOW
	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|safeio.OpenNoFollow, perm)
	if err != nil {
		return err
	}
	if err := dst.Chmod(perm); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return err
	}
	written, err := io.Copy(dst, io.LimitReader(src, maxSelfUpdateBinaryBytes+1))
	if err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return err
	}
	if written > maxSelfUpdateBinaryBytes {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return ErrSelfUpdateTooLarge
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return err
	}
	return dst.Close()
}
