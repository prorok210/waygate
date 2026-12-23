package sync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

// CoreInstaller orchestrates core binary installation, verification, proxy_via_cp streaming, and install status polling.
//
// Lock invariant: releases.mu and jobs.mu are leaf locks guarding only in-memory maps.
type CoreInstaller struct {
	syncer   *ClusterSyncer
	releases coreReleaseCache
	jobs     installJobTracker
	download coreDownloadHooks // test-only hooks for proxy_via_cp download tests
}

type coreReleaseCache struct {
	mu      sync.Mutex
	entries map[string]cachedCoreReleases
}

func (c *coreReleaseCache) get(coreType string, now time.Time) ([]githubRelease, time.Time, bool) {
	c.mu.Lock()
	cached, ok := c.entries[coreType]
	c.mu.Unlock()
	if !ok || now.Sub(cached.fetchedAt) >= defaultCoreReleasesCacheTTL {
		return nil, time.Time{}, false
	}
	return cached.releases, cached.fetchedAt, true
}

func (c *coreReleaseCache) set(coreType string, fetchedAt time.Time, releases []githubRelease) {
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]cachedCoreReleases)
	}
	c.entries[coreType] = cachedCoreReleases{
		fetchedAt: fetchedAt,
		releases:  releases,
	}
	c.mu.Unlock()
}

type installJobTracker struct {
	mu        sync.Mutex
	completed map[int64]string
}

func (t *installJobTracker) markCompleted(nodeID int64, jobID string) bool {
	if nodeID <= 0 || jobID == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.completed == nil {
		t.completed = make(map[int64]string)
	}
	if t.completed[nodeID] == jobID {
		return false
	}
	t.completed[nodeID] = jobID
	return true
}

func newCoreInstaller(syncer *ClusterSyncer) *CoreInstaller {
	return &CoreInstaller{
		syncer: syncer,
	}
}

const (
	// CoreInstallDeliveryDirect instructs the node agent to download the allowlisted
	// release artifact directly over HTTPS.
	CoreInstallDeliveryDirect = "direct"

	// CoreInstallDeliveryProxyViaCP downloads and SHA-256-verifies the allowlisted
	// release artifact on waygated before streaming it to the agent over mTLS.
	CoreInstallDeliveryProxyViaCP = "proxy_via_cp"

	maxCPCoreArtifactBytes         int64 = 64 << 20 // 64 MiB hard cap
	maxCPDownloadRedirects               = 5
	defaultCPDownloadTimeout             = 5 * time.Minute
	defaultCPDownloadDialTimeout         = 10 * time.Second
	defaultCPDownloadHeaderTimeout       = 30 * time.Second
	defaultCPUploadTimeout               = 5 * time.Minute

	githubXrayReleasesPrefix    = "/XTLS/Xray-core/releases/download/"
	githubSingboxReleasesPrefix = "/SagerNet/sing-box/releases/download/"

	cpStagingDirMode  os.FileMode = 0o700
	cpStagingFileMode os.FileMode = 0o600
)

var (
	// ErrCoreInstallInvalid indicates invalid core installation input parameters or disallowed URL.
	ErrCoreInstallInvalid = errors.New("sync: invalid core install request")

	// ErrCoreInstallUnsupported indicates installation was requested for an unsupported core_type.
	ErrCoreInstallUnsupported = errors.New("sync: core binary installation is only supported for xray and singbox")

	// ErrCoreInstallInProgress indicates the node agent already has an active installation job.
	ErrCoreInstallInProgress = errors.New("sync: core installation already in progress")

	// ErrCoreVersionAlreadyInstalled indicates the requested version is already active and reinstall is false.
	ErrCoreVersionAlreadyInstalled = errors.New("sync: requested core version is already installed")

	// ErrCoreInstallSHA256Mismatch indicates the downloaded/uploaded artifact failed SHA-256 verification.
	ErrCoreInstallSHA256Mismatch = errors.New("sync: artifact SHA-256 mismatch")

	// ErrCoreInstallArtifactTooLarge indicates the downloaded/uploaded artifact exceeded the 64 MiB limit.
	ErrCoreInstallArtifactTooLarge = errors.New("sync: artifact exceeds 64 MiB size limit")

	coreInstallVersionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z]+)*$`)

	blockedCPDownloadPrefixes = []netip.Prefix{
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("::/96"),
		netip.MustParsePrefix("::ffff:0:0:0/96"),
		netip.MustParsePrefix("2002::/16"),
		netip.MustParsePrefix("2001::/32"),
		netip.MustParsePrefix("fec0::/10"),
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("64:ff9b:1::/48"),
		netip.MustParsePrefix("100::/64"),
	}
)

// coreDownloadHooks holds unexported test-only overrides for proxy_via_cp artifact downloads.
// None of these fields are ever configurable via HTTP API, config files, env vars, or CLI flags.
type coreDownloadHooks struct {
	allowPrivate       bool
	tlsConfig          *tls.Config
	urlValidator       func(*url.URL) error
	lookupIP           func(ctx context.Context, host string) ([]netip.Addr, error)
	httpClient         *http.Client
	tempDir            string
	timeout            time.Duration
	releasesAPIBaseURL string
}

// CoreInstallRequest carries control-plane parameters for installing, upgrading,
// or reinstalling a managed core binary ("xray" or "singbox") on a node.
type CoreInstallRequest struct {
	CoreType  string `json:"core_type"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256,omitempty"`
	Delivery  string `json:"delivery,omitempty"`
	SourceURL string `json:"source_url,omitempty"`
	Reinstall bool   `json:"reinstall,omitempty"`
}

// CoreInstallResult describes an accepted asynchronous core binary installation job.
type CoreInstallResult struct {
	JobID    string `json:"job_id"`
	CoreType string `json:"core_type"`
	Version  string `json:"version"`
	State    string `json:"state"`
	Delivery string `json:"delivery"`
}

// ValidateCoreInstallRequest validates all control-plane core installation request fields
// fail-closed, including strict GitHub Xray-core release allowlist checks when source_url is set.
func ValidateCoreInstallRequest(req CoreInstallRequest) (CoreInstallRequest, error) {
	return validateCoreInstallRequestWithValidator(req, nil)
}

func validateCoreInstallRequestWithValidator(
	req CoreInstallRequest,
	customURLValidator func(*url.URL) error,
) (CoreInstallRequest, error) {
	coreType, err := validateCPInstallCoreType(req.CoreType)
	if err != nil {
		return CoreInstallRequest{}, err
	}
	ver, err := validateCPInstallVersion(req.Version)
	if err != nil {
		return CoreInstallRequest{}, err
	}
	var sha string
	if strings.TrimSpace(req.SHA256) != "" {
		sha, err = validateCPInstallSHA256(req.SHA256)
		if err != nil {
			return CoreInstallRequest{}, err
		}
	} else if strings.TrimSpace(req.SourceURL) != "" {
		return CoreInstallRequest{}, fmt.Errorf("%w: sha256 is required when source_url is specified", ErrCoreInstallInvalid)
	}
	delivery, err := validateCPInstallDelivery(req.Delivery)
	if err != nil {
		return CoreInstallRequest{}, err
	}

	var normalizedURL string
	if req.SourceURL != "" {
		parsed, uerr := validateCPInstallSourceURLForCore(coreType, req.SourceURL, customURLValidator)
		if uerr != nil {
			return CoreInstallRequest{}, uerr
		}
		normalizedURL = parsed.String()
	}

	return CoreInstallRequest{
		CoreType:  coreType,
		Version:   ver,
		SHA256:    sha,
		Delivery:  delivery,
		SourceURL: normalizedURL,
		Reinstall: req.Reinstall,
	}, nil
}

// InstallNodeCore validates req fail-closed, resolves the canonical GitHub release URL
// from the node's architecture when source_url is omitted, and starts an asynchronous
// Xray binary installation either directly on the agent ("direct") or by downloading,
// verifying SHA-256, and streaming the artifact from waygated over mTLS ("proxy_via_cp").
func (ci *CoreInstaller) InstallNodeCore(ctx context.Context, nodeID int64, req CoreInstallRequest) (*CoreInstallResult, error) {
	s := ci.syncer
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ErrCoreInstallInvalid)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	norm, err := validateCoreInstallRequestWithValidator(req, ci.download.urlValidator)
	if err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}

	client, installerClient, err := ci.coreInstallerClientForNode(*node)
	if err != nil {
		return nil, err
	}

	sourceURL, urlPath, arch, err := ci.resolveCoreInstallSourceURL(ctx, *node, client, norm)
	if err != nil {
		return nil, err
	}
	if norm.SHA256 == "" {
		resolvedSHA, rerr := s.resolveOfficialCoreSHA256(ctx, norm.CoreType, norm.Version, arch)
		if rerr != nil {
			return nil, rerr
		}
		norm.SHA256 = resolvedSHA
	}

	agentResp, err := ci.dispatchCoreInstall(ctx, *node, installerClient, norm, sourceURL, urlPath)
	if err != nil {
		return nil, err
	}

	s.emitNodeStatusFromModel(ctx, *node, node.CoreRunning, node.LastSeenAt, firstNonEmpty(node.LastCoreVersion, node.LastXrayVersion), node.LastError)

	return &CoreInstallResult{
		JobID:    agentResp.JobID,
		CoreType: agentResp.CoreType,
		Version:  agentResp.Version,
		State:    agentResp.State,
		Delivery: norm.Delivery,
	}, nil
}

func (ci *CoreInstaller) dispatchCoreInstall(
	ctx context.Context,
	node store.Node,
	installerClient CoreInstallerAgentClient,
	norm CoreInstallRequest,
	sourceURL string,
	urlPath string,
) (*proto.InstallCoreResponse, error) {
	switch norm.Delivery {
	case CoreInstallDeliveryDirect:
		return ci.startDirectCoreInstall(ctx, node, installerClient, norm, sourceURL, urlPath)
	case CoreInstallDeliveryProxyViaCP:
		return ci.startProxiedCoreInstall(ctx, node, installerClient, norm, sourceURL, urlPath)
	default:
		return nil, fmt.Errorf("%w: delivery must be 'direct' or 'proxy_via_cp'", ErrCoreInstallInvalid)
	}
}

// GetNodeCoreInstallStatus queries GET /agent/v1/core/install/status on the node's mTLS agent.
// When a terminal "succeeded" state is observed, it performs a best-effort refresh of persisted
// node runtime metadata (installed_cores, last_core_version, core_running) and emits an SSE
// node status update once per completed job.
func (ci *CoreInstaller) GetNodeCoreInstallStatus(ctx context.Context, nodeID int64) (*proto.InstallCoreStatusResponse, error) {
	s := ci.syncer
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ErrCoreInstallInvalid)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}

	client, installerClient, err := ci.coreInstallerClientForNode(*node)
	if err != nil {
		return nil, err
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	status, err := installerClient.GetCoreInstallStatus(rpcCtx)
	cancel()
	if err != nil {
		return nil, mapCoreInstallAgentError(node.Name, err)
	}
	if status == nil {
		return &proto.InstallCoreStatusResponse{State: proto.CoreInstallStateIdle}, nil
	}

	switch status.State {
	case proto.CoreInstallStateSucceeded:
		ci.refreshNodeRuntimeAfterCoreInstall(ctx, *node, client, status)
	case proto.CoreInstallStateFailed, proto.CoreInstallStateRolledBack:
		if status.JobID != "" && ci.markInstallJobCompleted(node.ID, status.JobID) {
			s.emitNodeStatusFromModel(ctx, *node, node.CoreRunning, node.LastSeenAt, firstNonEmpty(node.LastCoreVersion, node.LastXrayVersion), node.LastError)
		}
	}

	return status, nil
}

func (ci *CoreInstaller) coreInstallerClientForNode(node store.Node) (AgentClient, CoreInstallerAgentClient, error) {
	s := ci.syncer
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		return nil, nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
	}
	if client == nil {
		return nil, nil, fmt.Errorf("sync: client factory returned nil client for node %q", node.Name)
	}
	installerClient, ok := client.(CoreInstallerAgentClient)
	if !ok {
		return nil, nil, fmt.Errorf("%w: agent client for node %q does not support core binary installation", ErrCoreUnavailable, node.Name)
	}
	return client, installerClient, nil
}

func (ci *CoreInstaller) resolveCoreInstallSourceURL(
	ctx context.Context,
	node store.Node,
	client AgentClient,
	req CoreInstallRequest,
) (string, string, string, error) {
	s := ci.syncer
	if req.SourceURL != "" {
		parsed, err := url.Parse(req.SourceURL)
		if err != nil {
			return "", "", "", fmt.Errorf("%w: malformed source_url", ErrCoreInstallInvalid)
		}
		return req.SourceURL, parsed.Path, "", nil
	}

	arch, err := s.detectNodeCoreInstallArch(ctx, node, client)
	if err != nil {
		return "", "", "", err
	}

	var (
		derived string
		derr    error
	)
	if req.CoreType == proto.CoreTypeSingbox {
		derived, derr = deriveCanonicalSingboxReleaseURL(req.Version, arch)
	} else {
		derived, derr = deriveCanonicalXrayReleaseURL(req.Version, arch)
	}
	if derr != nil {
		return "", "", "", derr
	}
	parsed, err := validateCPInstallSourceURLForCore(req.CoreType, derived, nil)
	if err != nil {
		return "", "", "", err
	}
	return parsed.String(), parsed.Path, arch, nil
}

func (ci *CoreInstaller) startDirectCoreInstall(
	ctx context.Context,
	node store.Node,
	installerClient CoreInstallerAgentClient,
	req CoreInstallRequest,
	sourceURL string,
	urlPath string,
) (*proto.InstallCoreResponse, error) {
	s := ci.syncer
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := installerClient.InstallCore(rpcCtx, &proto.InstallCoreRequest{
		CoreType:  req.CoreType,
		Version:   req.Version,
		SHA256:    req.SHA256,
		SourceURL: sourceURL,
		Format:    inferCoreArtifactFormat(urlPath, nil),
		Reinstall: req.Reinstall,
	})
	cancel()
	if err != nil {
		return nil, mapCoreInstallAgentError(node.Name, err)
	}
	if resp == nil {
		return nil, fmt.Errorf("sync: install core on node %q: empty response", node.Name)
	}
	return resp, nil
}

func (ci *CoreInstaller) startProxiedCoreInstall(
	ctx context.Context,
	node store.Node,
	installerClient CoreInstallerAgentClient,
	req CoreInstallRequest,
	sourceURL string,
	urlPath string,
) (*proto.InstallCoreResponse, error) {
	stagingDir, artifactPath, magicHead, err := ci.downloadAndVerifyCoreArtifact(ctx, sourceURL, req.SHA256)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = os.RemoveAll(stagingDir)
	}()

	//nolint:gosec // G304: artifactPath is inside a freshly created 0700 staging directory opened with O_NOFOLLOW
	f, err := os.OpenFile(artifactPath, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		return nil, fmt.Errorf("sync: open staged artifact for upload: %w", err)
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("sync: stat staged artifact for upload: %w", err)
	}
	if !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > maxCPCoreArtifactBytes {
		return nil, fmt.Errorf("%w: invalid staged artifact", ErrCoreInstallInvalid)
	}

	uploadTimeout := defaultCPUploadTimeout
	if ci.download.timeout > 0 {
		uploadTimeout = ci.download.timeout
	}
	uploadCtx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()

	format := inferCoreArtifactFormat(urlPath, magicHead)
	resp, err := installerClient.InstallCoreUpload(uploadCtx, proto.InstallCoreUploadParams{
		CoreType:  req.CoreType,
		Version:   req.Version,
		SHA256:    req.SHA256,
		Format:    format,
		Reinstall: req.Reinstall,
	}, f)
	if err != nil {
		return nil, mapCoreInstallAgentError(node.Name, err)
	}
	if resp == nil {
		return nil, fmt.Errorf("sync: upload core artifact to node %q: empty response", node.Name)
	}
	return resp, nil
}

func (ci *CoreInstaller) downloadAndVerifyCoreArtifact(
	ctx context.Context,
	sourceURL string,
	expectedSHA string,
) (stagingDir, artifactPath string, magicHead []byte, err error) {
	dlTimeout := ci.download.timeout
	if dlTimeout <= 0 {
		dlTimeout = defaultCPDownloadTimeout
	}
	dlCtx, cancel := context.WithTimeout(ctx, dlTimeout)
	defer cancel()

	client := ci.newCPDownloadHTTPClient(dlTimeout)
	httpReq, err := http.NewRequestWithContext(dlCtx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return "", "", nil, fmt.Errorf("%w: build download request failed", ErrCoreInstallInvalid)
	}
	httpReq.Header.Set("User-Agent", "waygated")

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", "", nil, fmt.Errorf("sync: download core artifact failed: %s", sanitizeSyncError(err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", "", nil, fmt.Errorf("sync: download core artifact returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxCPCoreArtifactBytes {
		return "", "", nil, ErrCoreInstallArtifactTooLarge
	}

	stagingDir, err = createCPStagingDir0700(ci.download.tempDir)
	if err != nil {
		return "", "", nil, fmt.Errorf("sync: create staging dir: %w", err)
	}

	artifactPath = filepath.Join(stagingDir, "artifact.tmp")
	actualSHA, written, head, werr := writeVerifiedStreamToFile0600(artifactPath, resp.Body, maxCPCoreArtifactBytes)
	if werr != nil {
		_ = os.RemoveAll(stagingDir)
		return "", "", nil, werr
	}
	if written == 0 {
		_ = os.RemoveAll(stagingDir)
		return "", "", nil, fmt.Errorf("%w: downloaded artifact is empty", ErrCoreInstallInvalid)
	}
	if subtle.ConstantTimeCompare([]byte(expectedSHA), []byte(actualSHA)) != 1 {
		_ = os.RemoveAll(stagingDir)
		return "", "", nil, ErrCoreInstallSHA256Mismatch
	}
	return stagingDir, artifactPath, head, nil
}

func (ci *CoreInstaller) newCPDownloadHTTPClient(timeout time.Duration) *http.Client {
	if ci.download.httpClient != nil {
		return ci.download.httpClient
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if ci.download.tlsConfig != nil {
		tlsCfg = ci.download.tlsConfig.Clone()
		if tlsCfg.MinVersion < tls.VersionTLS12 {
			tlsCfg.MinVersion = tls.VersionTLS12
		}
	}

	transport := &http.Transport{
		Proxy:                 nil, // Never bypass SSRF dialer via environment proxy.
		DialContext:           ci.safeCPDownloadDialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   defaultCPDownloadDialTimeout,
		ResponseHeaderTimeout: defaultCPDownloadHeaderTimeout,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			return validateCPDownloadRedirect(next.URL, via, ci.download.allowPrivate, ci.download.urlValidator != nil)
		},
	}
}

func (ci *CoreInstaller) safeCPDownloadDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid dial address: %w", err)
	}
	if _, err := parseStrictPort(portStr); err != nil {
		return nil, err
	}
	if !ci.download.allowPrivate && ci.download.urlValidator == nil && portStr != "443" {
		return nil, fmt.Errorf("ssrf blocked: download port %q is forbidden", portStr)
	}

	ips, err := ci.resolveAndValidateCPDownloadIPs(ctx, host)
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{Timeout: defaultCPDownloadDialTimeout}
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

func (ci *CoreInstaller) resolveAndValidateCPDownloadIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		if literal.Zone() != "" {
			return nil, errors.New("zoned IP addresses are forbidden")
		}
		unmapped := literal.Unmap()
		if !ci.download.allowPrivate && !isAllowedPublicCPDownloadIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: disallowed download IP %s", unmapped)
		}
		return []netip.Addr{unmapped}, nil
	}

	if !ci.download.allowPrivate {
		if err := validatePublicCPDownloadHost(host); err != nil {
			return nil, fmt.Errorf("ssrf blocked: %w", err)
		}
	}

	resolved, err := ci.lookupCPDownloadIPs(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve download host: %w", err)
	}
	if len(resolved) == 0 {
		return nil, errors.New("download host resolved to no IP addresses")
	}

	out := make([]netip.Addr, 0, len(resolved))
	for _, ip := range resolved {
		unmapped := ip.Unmap()
		if !ci.download.allowPrivate && !isAllowedPublicCPDownloadIP(unmapped) {
			return nil, fmt.Errorf("ssrf blocked: download host resolved to private or reserved IP %s", unmapped)
		}
		out = append(out, unmapped)
	}
	return out, nil
}

func (ci *CoreInstaller) lookupCPDownloadIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	s := ci.syncer
	if ci.download.lookupIP != nil {
		return ci.download.lookupIP(ctx, host)
	}
	if s.resolveIPs != nil {
		return s.resolveIPs(ctx, host)
	}
	lookupCtx, cancel := context.WithTimeout(ctx, defaultCPDownloadDialTimeout)
	defer cancel()
	return net.DefaultResolver.LookupNetIP(lookupCtx, "ip", host)
}

func (ci *CoreInstaller) refreshNodeRuntimeAfterCoreInstall(
	ctx context.Context,
	node store.Node,
	client AgentClient,
	status *proto.InstallCoreStatusResponse,
) {
	s := ci.syncer
	healthCtx, cancel := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancel()
	if err != nil || health == nil {
		return
	}

	now := s.now().UTC()
	coreType := normalizeNodeCoreType(node.CoreType)
	var (
		coreRunning  bool
		ver          string
		observedHash string
	)
	if coreType != core.CoreTypeNone {
		coreRunning = healthCoreRunning(health, coreType)
		ver = firstNonEmpty(healthCoreVersion(health), status.Version, node.LastCoreVersion, node.LastXrayVersion)
		observedHash = firstNonEmpty(health.ConfigHash, node.ObservedConfigHash)
	}

	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         now,
		AgentVersion:       strings.TrimSpace(health.AgentVersion),
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		ObservedConfigHash: observedHash,
		InstalledCoresJSON: installedJSON,
		HasInstalledCores:  hasInstalled,
		CoreRunning:        coreRunning,
	})

	shouldEmit := true
	if status.JobID != "" {
		shouldEmit = ci.markInstallJobCompleted(node.ID, status.JobID)
	}
	if shouldEmit {
		s.emitNodeStatusFromModel(ctx, node, coreRunning, &now, ver, node.LastError)
	}
}

func (ci *CoreInstaller) markInstallJobCompleted(nodeID int64, jobID string) bool {
	if ci == nil {
		return false
	}
	return ci.jobs.markCompleted(nodeID, jobID)
}

func mapCoreInstallAgentError(nodeName string, err error) error {
	var apiErr *proto.APIError
	if !errors.As(err, &apiErr) {
		return fmt.Errorf("sync: core install on node %q: %w", nodeName, err)
	}
	msg := sanitizeSyncText(apiErr.Message)
	code := strings.ToLower(strings.TrimSpace(apiErr.Code))

	switch apiErr.StatusCode {
	case http.StatusConflict:
		return mapCoreInstallConflictError(nodeName, code, msg)
	case http.StatusBadRequest:
		return mapCoreInstallBadRequestError(nodeName, code, msg)
	case http.StatusRequestEntityTooLarge:
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallArtifactTooLarge, nodeName, msg)
	case http.StatusNotFound:
		return fmt.Errorf("%w: agent on node %q does not support core binary installation", ErrCoreUnavailable, nodeName)
	default:
		return fmt.Errorf("sync: core install on node %q: %w", nodeName, err)
	}
}

func mapCoreInstallConflictError(nodeName, code, msg string) error {
	switch code {
	case "install_in_progress":
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallInProgress, nodeName, msg)
	case "version_already_installed":
		return fmt.Errorf("%w: node %q: %s", ErrCoreVersionAlreadyInstalled, nodeName, msg)
	case "unsupported_core", "unsupported_core_type":
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallUnsupported, nodeName, msg)
	default:
		return fmt.Errorf("%w: node %q: %s", ErrCoreUnavailable, nodeName, msg)
	}
}

func mapCoreInstallBadRequestError(nodeName, code, msg string) error {
	switch code {
	case "sha256_mismatch":
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallSHA256Mismatch, nodeName, msg)
	case "unsupported_core", "unsupported_core_type":
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallUnsupported, nodeName, msg)
	default:
		return fmt.Errorf("%w: node %q: %s", ErrCoreInstallInvalid, nodeName, msg)
	}
}

func validateCPInstallCoreType(raw string) (string, error) {
	ct := strings.ToLower(strings.TrimSpace(raw))
	switch ct {
	case proto.CoreTypeXray, proto.CoreTypeSingbox:
		return ct, nil
	case "":
		return "", fmt.Errorf("%w: core_type is required and must be 'xray' or 'singbox'", ErrCoreInstallUnsupported)
	default:
		return "", fmt.Errorf("%w: core_type %q is not installable (only 'xray' and 'singbox' are supported)", ErrCoreInstallUnsupported, sanitizeSyncText(ct))
	}
}

func validateCPInstallVersion(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || len(raw) > 64 {
		return "", fmt.Errorf("%w: version must be 1..64 non-whitespace characters", ErrCoreInstallInvalid)
	}
	if hasCPControlChars(raw) || strings.ContainsAny(raw, `/\`) || strings.Contains(raw, "..") {
		return "", fmt.Errorf("%w: version contains forbidden path characters", ErrCoreInstallInvalid)
	}
	if !coreInstallVersionPattern.MatchString(raw) {
		return "", fmt.Errorf("%w: version must match semver format (e.g. v25.5.1)", ErrCoreInstallInvalid)
	}
	return raw, nil
}

func validateCPInstallSHA256(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if len(h) != 64 {
		return "", fmt.Errorf("%w: sha256 must be a 64-character hex digest", ErrCoreInstallInvalid)
	}
	decoded, err := hex.DecodeString(h)
	if err != nil {
		return "", fmt.Errorf("%w: sha256 must be valid hex", ErrCoreInstallInvalid)
	}
	return hex.EncodeToString(decoded), nil
}

func validateCPInstallDelivery(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if d == "" {
		return CoreInstallDeliveryDirect, nil
	}
	if d != CoreInstallDeliveryDirect && d != CoreInstallDeliveryProxyViaCP {
		return "", fmt.Errorf("%w: delivery must be 'direct' or 'proxy_via_cp'", ErrCoreInstallInvalid)
	}
	return d, nil
}

// ValidateCoreInstallSourceURL validates an explicit Xray release source_url against
// the strict GitHub XTLS/Xray-core releases allowlist.
func ValidateCoreInstallSourceURL(raw string) (*url.URL, error) {
	return validateCPInstallSourceURL(raw, nil)
}

func validateCPInstallSourceURL(raw string, customValidator func(*url.URL) error) (*url.URL, error) {
	return validateCPInstallSourceURLForCore(proto.CoreTypeXray, raw, customValidator)
}

func validateCPInstallSourceURLForCore(coreType, raw string, customValidator func(*url.URL) error) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || len(trimmed) > 2048 || hasCPControlChars(trimmed) || strings.ContainsRune(trimmed, '\\') {
		return nil, fmt.Errorf("%w: invalid source_url", ErrCoreInstallInvalid)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed source_url", ErrCoreInstallInvalid)
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("%w: source_url must be https with host and no credentials", ErrCoreInstallInvalid)
	}
	if u.Fragment != "" {
		return nil, fmt.Errorf("%w: fragment in source_url is forbidden", ErrCoreInstallInvalid)
	}
	if customValidator != nil {
		if err := customValidator(u); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrCoreInstallInvalid, err)
		}
		return u, nil
	}
	if err := validateCPGitHubCoreReleaseURL(coreType, u); err != nil {
		return nil, err
	}
	return u, nil
}

func validateCPGitHubCoreReleaseURL(coreType string, u *url.URL) error {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if host != "github.com" || (port != "" && port != "443") {
		return fmt.Errorf("%w: source_url host must be github.com on port 443", ErrCoreInstallInvalid)
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2e") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return fmt.Errorf("%w: encoded path traversal in source_url is forbidden", ErrCoreInstallInvalid)
	}
	prefix := githubXrayReleasesPrefix
	if coreType == proto.CoreTypeSingbox {
		prefix = githubSingboxReleasesPrefix
	}
	if !strings.HasPrefix(u.Path, prefix) || len(u.Path) <= len(prefix) {
		return fmt.Errorf("%w: source_url must point to https://github.com%s", ErrCoreInstallInvalid, prefix)
	}
	if path.Clean(u.Path) != u.Path || strings.Contains(u.Path, "..") {
		return fmt.Errorf("%w: path traversal in source_url is forbidden", ErrCoreInstallInvalid)
	}
	return nil
}

func deriveCanonicalSingboxReleaseURL(version, arch string) (string, error) {
	var archToken string
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x86_64":
		archToken = "amd64"
	case "arm64", "aarch64":
		archToken = "arm64"
	default:
		return "", fmt.Errorf("%w: unsupported node architecture %q (expected amd64 or arm64)", ErrCoreInstallInvalid, sanitizeSyncText(arch))
	}
	tag := version
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	verNoV := strings.TrimPrefix(tag, "v")
	asset := fmt.Sprintf("sing-box-%s-linux-%s.tar.gz", verNoV, archToken)
	return fmt.Sprintf("https://github.com%s%s/%s", githubSingboxReleasesPrefix, tag, asset), nil
}

func deriveCanonicalXrayReleaseURL(version, arch string) (string, error) {
	var asset string
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x86_64":
		asset = "Xray-linux-64.zip"
	case "arm64", "aarch64":
		asset = "Xray-linux-arm64-v8a.zip"
	default:
		return "", fmt.Errorf("%w: unsupported node architecture %q (expected amd64 or arm64)", ErrCoreInstallInvalid, sanitizeSyncText(arch))
	}

	tag := version
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	return fmt.Sprintf("https://github.com%s%s/%s", githubXrayReleasesPrefix, tag, asset), nil
}

func inferCoreArtifactFormat(urlPath string, magicHead []byte) string {
	if len(magicHead) >= 2 && magicHead[0] == 0x1f && magicHead[1] == 0x8b {
		return proto.CoreInstallFormatTarGz
	}
	if len(magicHead) >= 4 {
		if bytes.Equal(magicHead[:4], []byte{'P', 'K', 0x03, 0x04}) ||
			bytes.Equal(magicHead[:4], []byte{'P', 'K', 0x05, 0x06}) ||
			bytes.Equal(magicHead[:4], []byte{'P', 'K', 0x07, 0x08}) {
			return proto.CoreInstallFormatZip
		}
		if bytes.Equal(magicHead[:4], []byte{0x7f, 'E', 'L', 'F'}) {
			return proto.CoreInstallFormatBinary
		}
	}
	lowerPath := strings.ToLower(urlPath)
	if strings.HasSuffix(lowerPath, ".tar.gz") || strings.HasSuffix(lowerPath, ".tgz") {
		return proto.CoreInstallFormatTarGz
	}
	if strings.HasSuffix(lowerPath, ".zip") {
		return proto.CoreInstallFormatZip
	}
	return proto.CoreInstallFormatBinary
}

func validateCPDownloadRedirect(next *url.URL, via []*http.Request, allowPrivate, hasCustomValidator bool) error {
	if len(via) > maxCPDownloadRedirects {
		return fmt.Errorf("too many redirects (max %d)", maxCPDownloadRedirects)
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
		if err := validatePublicCPDownloadHost(host); err != nil {
			return fmt.Errorf("ssrf redirect blocked: %w", err)
		}
	}
	if !hasCustomValidator {
		if !isAllowedCPGitHubAssetHost(host) {
			return fmt.Errorf("redirect host %q is outside GitHub release asset allowlist", host)
		}
		if port := next.Port(); port != "" && port != "443" {
			return fmt.Errorf("redirect port %q is forbidden", port)
		}
	}
	return nil
}

func isAllowedCPGitHubAssetHost(lowerHost string) bool {
	if lowerHost == "github.com" {
		return true
	}
	const suffix = ".githubusercontent.com"
	return strings.HasSuffix(lowerHost, suffix) && len(lowerHost) > len(suffix)
}

func validatePublicCPDownloadHost(host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return errors.New("zoned IP targets are forbidden")
		}
		if !isAllowedPublicCPDownloadIP(ip.Unmap()) {
			return errors.New("private, loopback, or reserved IP targets are forbidden")
		}
		return nil
	}
	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if lowerHost == "" || len(lowerHost) > 253 {
		return errors.New("invalid hostname length")
	}
	if isForbiddenLocalCPHost(lowerHost) {
		return errors.New("local or reserved hostnames are forbidden")
	}
	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return errors.New("single-label hostnames are forbidden")
	}
	for _, lbl := range labels {
		if err := validateCPHostLabel(lbl); err != nil {
			return err
		}
	}
	tld := labels[len(labels)-1]
	if _, err := strconv.ParseUint(tld, 0, 64); err == nil {
		return errors.New("numeric TLD labels are forbidden")
	}
	return nil
}

func isForbiddenLocalCPHost(lowerHost string) bool {
	if lowerHost == "localhost" || lowerHost == "ip6-localhost" || lowerHost == "ip6-loopback" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".localdomain", ".internal", ".arpa"} {
		if strings.HasSuffix(lowerHost, suffix) {
			return true
		}
	}
	return false
}

func validateCPHostLabel(lbl string) error {
	if len(lbl) == 0 || len(lbl) > 63 || lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return errors.New("invalid RFC 1123 hostname label")
	}
	for i := 0; i < len(lbl); i++ {
		c := lbl[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return errors.New("hostname label contains invalid characters")
		}
	}
	return nil
}

func isAllowedPublicCPDownloadIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsInterfaceLocalMulticast() {
		return false
	}
	for _, prefix := range blockedCPDownloadPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return ip.IsGlobalUnicast()
}

func createCPStagingDir0700(baseDir string) (string, error) {
	dir, err := os.MkdirTemp(baseDir, "waygate-cp-core-*")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, cpStagingDirMode); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		_ = os.RemoveAll(dir)
		if err != nil {
			return "", err
		}
		return "", errors.New("staging directory has invalid type or permissions")
	}
	return dir, nil
}

func writeVerifiedStreamToFile0600(
	dstPath string,
	r io.Reader,
	maxBytes int64,
) (shaHex string, written int64, magicHead []byte, err error) {
	//nolint:gosec // G304: dstPath is inside a freshly created 0700 staging directory opened with O_EXCL|O_NOFOLLOW
	f, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|openNoFollow, cpStagingFileMode)
	if err != nil {
		return "", 0, nil, err
	}
	if err := f.Chmod(cpStagingFileMode); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, nil, err
	}

	hasher := sha256.New()
	written, head, copyErr := copyBoundedWithHead(f, hasher, r, maxBytes)
	if copyErr != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, nil, copyErr
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", 0, nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", 0, nil, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), written, head, nil
}

func copyBoundedWithHead(
	dst io.Writer,
	hasher io.Writer,
	src io.Reader,
	maxBytes int64,
) (int64, []byte, error) {
	buf := make([]byte, 32*1024)
	head := make([]byte, 0, 4)
	var total int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxBytes {
				return 0, nil, ErrCoreInstallArtifactTooLarge
			}
			chunk := buf[:n]
			if len(head) < 4 {
				need := min(4-len(head), len(chunk))
				head = append(head, chunk[:need]...)
			}
			if _, werr := dst.Write(chunk); werr != nil {
				return 0, nil, werr
			}
			_, _ = hasher.Write(chunk)
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, head, nil
			}
			return 0, nil, rerr
		}
	}
}

func hasCPControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
