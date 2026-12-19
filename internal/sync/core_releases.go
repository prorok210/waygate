package sync

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

const (
	githubReleasesAPIBaseURL    = "https://api.github.com"
	githubXrayRepo              = "XTLS/Xray-core"
	githubSingboxRepo           = "SagerNet/sing-box"
	defaultCoreReleasesTimeout  = 15 * time.Second
	defaultCoreReleasesCacheTTL = 15 * time.Minute
	maxCoreReleasesBodyBytes    = 16 << 20 // 16 MiB JSON response cap
	maxCoreReleasesPerPage      = 25
	maxCoreReleasesRedirects    = 3
)

// ErrCoreReleasesUnavailable indicates GitHub release catalog retrieval failed or no official digest exists.
var ErrCoreReleasesUnavailable = errors.New("sync: failed to fetch core release catalog")

// CoreReleaseItem represents a single official release artifact matching the node's CPU architecture.
type CoreReleaseItem struct {
	Version     string `json:"version"`
	Tag         string `json:"tag"`
	PublishedAt string `json:"published_at"`
	Latest      bool   `json:"latest"`
	Prerelease  bool   `json:"prerelease"`
	AssetName   string `json:"asset_name"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
}

// CoreReleaseCatalog is returned by GET /api/v1/nodes/{id}/core/releases.
type CoreReleaseCatalog struct {
	CoreType  string            `json:"core_type"`
	Arch      string            `json:"arch"`
	Repo      string            `json:"repo"`
	FetchedAt string            `json:"fetched_at"`
	Items     []CoreReleaseItem `json:"items"`
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubRelease struct {
	TagName     string               `json:"tag_name"`
	Draft       bool                 `json:"draft"`
	Prerelease  bool                 `json:"prerelease"`
	PublishedAt string               `json:"published_at"`
	Assets      []githubReleaseAsset `json:"assets"`
}

type cachedCoreReleases struct {
	fetchedAt time.Time
	releases  []githubRelease
}

// ListNodeCoreReleases detects the node's CPU architecture via its mTLS agent and returns
// official GitHub releases (with SHA-256 digests) for the requested core_type ("xray" or "singbox").
func (s *ClusterSyncer) ListNodeCoreReleases(
	ctx context.Context,
	nodeID int64,
	coreType string,
	includePrerelease bool,
	forceRefresh bool,
) (*CoreReleaseCatalog, error) {
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ErrCoreInstallInvalid)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	normCore, err := validateCPInstallCoreType(coreType)
	if err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}

	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		return nil, fmt.Errorf("sync: create agent client for node %q: %w", node.Name, err)
	}
	if client == nil {
		return nil, fmt.Errorf("sync: client factory returned nil client for node %q", node.Name)
	}

	arch, err := s.detectNodeCoreInstallArch(ctx, *node, client)
	if err != nil {
		return nil, err
	}

	raw, fetchedAt, err := s.fetchOrCachedGitHubReleases(ctx, normCore, forceRefresh)
	if err != nil {
		return nil, err
	}

	items := s.buildCoreReleaseItems(normCore, arch, includePrerelease, raw)
	return &CoreReleaseCatalog{
		CoreType:  normCore,
		Arch:      arch,
		Repo:      githubRepoForCore(normCore),
		FetchedAt: fetchedAt.UTC().Format(time.RFC3339),
		Items:     items,
	}, nil
}

func (s *ClusterSyncer) detectNodeCoreInstallArch(
	ctx context.Context,
	node store.Node,
	client AgentClient,
) (string, error) {
	hostCtx, cancel := s.withAgentTimeout(ctx)
	hostInfo, err := client.GetHostInfo(hostCtx)
	cancel()
	if err != nil {
		return "", fmt.Errorf("sync: detect architecture for node %q via hostinfo: %w", node.Name, err)
	}
	if hostInfo == nil || strings.TrimSpace(hostInfo.Arch) == "" {
		return "", fmt.Errorf("%w: node %q reported empty architecture; specify source_url explicitly", ErrCoreInstallInvalid, node.Name)
	}
	return normalizeCoreInstallArch(hostInfo.Arch)
}

func (s *ClusterSyncer) resolveOfficialCoreSHA256(
	ctx context.Context,
	coreType string,
	version string,
	arch string,
) (string, error) {
	raw, _, err := s.fetchOrCachedGitHubReleases(ctx, coreType, false)
	if err != nil {
		return "", err
	}
	if sha, ok := s.findReleaseSHA256(coreType, arch, version, raw); ok {
		return sha, nil
	}

	// Cache miss for requested version — try one forced refresh before failing closed.
	raw, _, err = s.fetchOrCachedGitHubReleases(ctx, coreType, true)
	if err != nil {
		return "", err
	}
	if sha, ok := s.findReleaseSHA256(coreType, arch, version, raw); ok {
		return sha, nil
	}
	return "", fmt.Errorf(
		"%w: official SHA-256 digest for %s %s (%s) was not found in GitHub releases",
		ErrCoreReleasesUnavailable,
		coreType,
		version,
		arch,
	)
}

func (s *ClusterSyncer) findReleaseSHA256(
	coreType, arch, version string,
	raw []githubRelease,
) (string, bool) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(version), "v"))
	for _, item := range s.buildCoreReleaseItems(coreType, arch, true, raw) {
		got := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item.Version), "v"))
		if got == want && item.SHA256 != "" {
			return item.SHA256, true
		}
	}
	return "", false
}

func (s *ClusterSyncer) fetchOrCachedGitHubReleases(
	ctx context.Context,
	coreType string,
	forceRefresh bool,
) ([]githubRelease, time.Time, error) {
	now := s.now().UTC()
	if !forceRefresh {
		s.releaseCacheMu.Lock()
		cached, ok := s.releaseCache[coreType]
		s.releaseCacheMu.Unlock()
		if ok && now.Sub(cached.fetchedAt) < defaultCoreReleasesCacheTTL {
			return cached.releases, cached.fetchedAt, nil
		}
	}

	releases, err := s.fetchGitHubReleasesFromAPI(ctx, coreType)
	if err != nil {
		return nil, time.Time{}, err
	}

	fetchedAt := s.now().UTC()
	s.releaseCacheMu.Lock()
	if s.releaseCache == nil {
		s.releaseCache = make(map[string]cachedCoreReleases)
	}
	s.releaseCache[coreType] = cachedCoreReleases{
		fetchedAt: fetchedAt,
		releases:  releases,
	}
	s.releaseCacheMu.Unlock()

	return releases, fetchedAt, nil
}

func (s *ClusterSyncer) fetchGitHubReleasesFromAPI(ctx context.Context, coreType string) ([]githubRelease, error) {
	baseURL := githubReleasesAPIBaseURL
	if strings.TrimSpace(s.coreDownload.releasesAPIBaseURL) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(s.coreDownload.releasesAPIBaseURL), "/")
	}
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", baseURL, githubRepoForCore(coreType), maxCoreReleasesPerPage)

	timeout := defaultCoreReleasesTimeout
	if s.coreDownload.timeout > 0 && s.coreDownload.timeout < timeout {
		timeout = s.coreDownload.timeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request failed", ErrCoreReleasesUnavailable)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "waygated")

	resp, err := s.newCPReleasesHTTPClient(timeout).Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrCoreReleasesUnavailable, sanitizeSyncError(err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: github api returned HTTP %d", ErrCoreReleasesUnavailable, resp.StatusCode)
	}

	if resp.ContentLength > maxCoreReleasesBodyBytes {
		return nil, fmt.Errorf("%w: response exceeded %d-byte size limit", ErrCoreReleasesUnavailable, maxCoreReleasesBodyBytes)
	}

	return readCoreReleasesResponse(resp.Body, maxCoreReleasesBodyBytes)
}

func readCoreReleasesResponse(body io.Reader, limit int64) ([]githubRelease, error) {
	limited := &io.LimitedReader{R: body, N: limit + 1}
	dec := json.NewDecoder(limited)
	var releases []githubRelease
	if err := dec.Decode(&releases); err != nil {
		if limited.N == 0 {
			return nil, fmt.Errorf("%w: response exceeded %d-byte size limit", ErrCoreReleasesUnavailable, limit)
		}
		if isJSONDecodeError(err) {
			return nil, fmt.Errorf("%w: invalid json response", ErrCoreReleasesUnavailable)
		}
		return nil, fmt.Errorf("%w: read response failed", ErrCoreReleasesUnavailable)
	}
	if _, err := dec.Token(); err != io.EOF {
		if limited.N == 0 {
			return nil, fmt.Errorf("%w: response exceeded %d-byte size limit", ErrCoreReleasesUnavailable, limit)
		}
		if err == nil || isJSONDecodeError(err) {
			return nil, fmt.Errorf("%w: invalid json response", ErrCoreReleasesUnavailable)
		}
		return nil, fmt.Errorf("%w: read response failed", ErrCoreReleasesUnavailable)
	}
	if limited.N == 0 {
		return nil, fmt.Errorf("%w: response exceeded %d-byte size limit", ErrCoreReleasesUnavailable, limit)
	}
	return releases, nil
}

func isJSONDecodeError(err error) bool {
	var syntaxErr *json.SyntaxError
	var unmarshalTypeErr *json.UnmarshalTypeError
	return errors.As(err, &syntaxErr) || errors.As(err, &unmarshalTypeErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (s *ClusterSyncer) newCPReleasesHTTPClient(timeout time.Duration) *http.Client {
	if s.coreDownload.httpClient != nil {
		return s.coreDownload.httpClient
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if s.coreDownload.tlsConfig != nil {
		tlsCfg = s.coreDownload.tlsConfig.Clone()
		if tlsCfg.MinVersion < tls.VersionTLS12 {
			tlsCfg.MinVersion = tls.VersionTLS12
		}
	}

	transport := &http.Transport{
		Proxy:                 nil, // Never bypass SSRF dialer via environment proxy.
		DialContext:           s.safeCPDownloadDialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   defaultCPDownloadDialTimeout,
		ResponseHeaderTimeout: timeout,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}

	hasCustomBase := strings.TrimSpace(s.coreDownload.releasesAPIBaseURL) != ""
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			return validateCPReleasesRedirect(next.URL, via, s.coreDownload.allowPrivate, hasCustomBase)
		},
	}
}

func validateCPReleasesRedirect(next *url.URL, via []*http.Request, allowPrivate, hasCustomBase bool) error {
	if len(via) > maxCoreReleasesRedirects {
		return fmt.Errorf("too many redirects (max %d)", maxCoreReleasesRedirects)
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
	if !hasCustomBase {
		if host != "api.github.com" {
			return fmt.Errorf("redirect host %q is outside GitHub API allowlist", host)
		}
		if port := next.Port(); port != "" && port != "443" {
			return fmt.Errorf("redirect port %q is forbidden", port)
		}
	}
	return nil
}

func (s *ClusterSyncer) buildCoreReleaseItems(
	coreType string,
	arch string,
	includePrerelease bool,
	raw []githubRelease,
) []CoreReleaseItem {
	items := make([]CoreReleaseItem, 0, len(raw))
	seenLatestStable := false

	for _, rel := range raw {
		if rel.Draft {
			continue
		}
		if rel.Prerelease && !includePrerelease {
			continue
		}
		item, ok := s.convertGitHubReleaseItem(coreType, arch, rel)
		if !ok {
			continue
		}
		if !item.Prerelease && !seenLatestStable {
			item.Latest = true
			seenLatestStable = true
		}
		items = append(items, item)
	}
	return items
}

func (s *ClusterSyncer) convertGitHubReleaseItem(
	coreType string,
	arch string,
	rel githubRelease,
) (CoreReleaseItem, bool) {
	tag, err := validateCPInstallVersion(strings.TrimSpace(rel.TagName))
	if err != nil {
		return CoreReleaseItem{}, false
	}

	expectedAsset, err := canonicalCoreAssetName(coreType, tag, arch)
	if err != nil {
		return CoreReleaseItem{}, false
	}

	asset, found := findGitHubReleaseAsset(rel.Assets, expectedAsset)
	if !found {
		return CoreReleaseItem{}, false
	}

	sha, err := parseGitHubAssetSHA256(asset.Digest)
	if err != nil {
		return CoreReleaseItem{}, false
	}

	parsedURL, err := validateCPInstallSourceURLForCore(coreType, asset.BrowserDownloadURL, s.coreDownload.urlValidator)
	if err != nil {
		return CoreReleaseItem{}, false
	}

	displayVersion := tag
	if coreType == proto.CoreTypeSingbox {
		displayVersion = strings.TrimPrefix(tag, "v")
	} else if !strings.HasPrefix(displayVersion, "v") {
		displayVersion = "v" + displayVersion
	}

	return CoreReleaseItem{
		Version:     displayVersion,
		Tag:         tag,
		PublishedAt: strings.TrimSpace(rel.PublishedAt),
		Prerelease:  rel.Prerelease,
		AssetName:   asset.Name,
		SHA256:      sha,
		DownloadURL: parsedURL.String(),
		SizeBytes:   asset.Size,
	}, true
}

func findGitHubReleaseAsset(assets []githubReleaseAsset, wantName string) (githubReleaseAsset, bool) {
	for _, asset := range assets {
		if asset.Name == wantName {
			return asset, true
		}
	}
	return githubReleaseAsset{}, false
}

func parseGitHubAssetSHA256(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty digest")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "sha256:") {
		return "", errors.New("unsupported digest algorithm")
	}
	return validateCPInstallSHA256(strings.TrimPrefix(lower, "sha256:"))
}

func githubRepoForCore(coreType string) string {
	if coreType == proto.CoreTypeSingbox {
		return githubSingboxRepo
	}
	return githubXrayRepo
}

func normalizeCoreInstallArch(arch string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x86_64":
		return "amd64", nil
	case "arm64", "aarch64":
		return "arm64", nil
	default:
		return "", fmt.Errorf("%w: unsupported node architecture %q (expected amd64 or arm64)", ErrCoreInstallInvalid, sanitizeSyncText(arch))
	}
}

func canonicalCoreAssetName(coreType, version, arch string) (string, error) {
	normArch, err := normalizeCoreInstallArch(arch)
	if err != nil {
		return "", err
	}
	if coreType == proto.CoreTypeSingbox {
		verNoV := strings.TrimPrefix(strings.TrimSpace(version), "v")
		return fmt.Sprintf("sing-box-%s-linux-%s.tar.gz", verNoV, normArch), nil
	}
	if normArch == "arm64" {
		return "Xray-linux-arm64-v8a.zip", nil
	}
	return "Xray-linux-64.zip", nil
}
