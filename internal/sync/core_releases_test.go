package sync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func TestListNodeCoreReleasesFilteringArchAndCaching(t *testing.T) {
	syncer, _, fakeClient, node := newTestCoreInstallerSyncer(t, nil)

	xrayLatestSHA := strings.Repeat("a", 64)
	xrayOldSHA := strings.Repeat("b", 64)
	xrayPreSHA := strings.Repeat("c", 64)
	singboxAmd64SHA := strings.Repeat("d", 64)
	singboxArm64SHA := strings.Repeat("e", 64)

	var xrayCalls atomic.Int32
	var singboxCalls atomic.Int32

	ghSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
		assert.Equal(t, "waygated", r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/repos/XTLS/Xray-core/releases":
			xrayCalls.Add(1)
			_ = json.NewEncoder(w).Encode([]githubRelease{
				{
					TagName:     "v25.6.0-rc.1",
					Prerelease:  true,
					PublishedAt: "2026-12-17T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "sha256:" + xrayPreSHA,
						BrowserDownloadURL: "https://github.com/XTLS/Xray-core/releases/download/v25.6.0-rc.1/Xray-linux-64.zip",
						Size:               18_500_000,
					}},
				},
				{
					TagName:     "v25.5.2-draft",
					Draft:       true,
					PublishedAt: "2026-12-16T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "sha256:" + xrayLatestSHA,
						BrowserDownloadURL: "https://github.com/XTLS/Xray-core/releases/download/v25.5.2-draft/Xray-linux-64.zip",
					}},
				},
				{
					TagName:     "v25.5.1",
					PublishedAt: "2026-12-08T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "SHA256:" + strings.ToUpper(xrayLatestSHA),
						BrowserDownloadURL: "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip",
						Size:               18_400_000,
					}},
				},
				{
					// Missing digest -> skipped fail-closed.
					TagName:     "v25.4.9",
					PublishedAt: "2026-12-01T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "",
						BrowserDownloadURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.9/Xray-linux-64.zip",
					}},
				},
				{
					// Disallowed download URL -> skipped fail-closed.
					TagName:     "v25.4.8",
					PublishedAt: "2026-11-29T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "sha256:" + xrayOldSHA,
						BrowserDownloadURL: "https://evil.example.com/Xray-linux-64.zip",
					}},
				},
				{
					TagName:     "v25.4.0",
					PublishedAt: "2026-11-19T10:00:00Z",
					Assets: []githubReleaseAsset{{
						Name:               "Xray-linux-64.zip",
						Digest:             "sha256:" + xrayOldSHA,
						BrowserDownloadURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
						Size:               18_100_000,
					}},
				},
			})
		case "/repos/SagerNet/sing-box/releases":
			singboxCalls.Add(1)
			_ = json.NewEncoder(w).Encode([]githubRelease{
				{
					TagName:     "v1.12.2",
					PublishedAt: "2026-12-10T10:00:00Z",
					Assets: []githubReleaseAsset{
						{
							Name:               "sing-box-1.12.2-linux-amd64.tar.gz",
							Digest:             "sha256:" + singboxAmd64SHA,
							BrowserDownloadURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz",
							Size:               14_800_000,
						},
						{
							Name:               "sing-box-1.12.2-linux-arm64.tar.gz",
							Digest:             "sha256:" + singboxArm64SHA,
							BrowserDownloadURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-arm64.tar.gz",
							Size:               14_200_000,
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	syncer.now = func() time.Time { return now }
	syncer.coreDownload.allowPrivate = true
	tr, ok := ghSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreDownload.tlsConfig = tr.TLSClientConfig.Clone()
	syncer.coreDownload.releasesAPIBaseURL = ghSrv.URL

	// 1. Stable-only Xray catalog (amd64) filters drafts, prereleases, missing digests, and bad URLs.
	cat, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeXray, false, false)
	require.NoError(t, err)
	assert.Equal(t, proto.CoreTypeXray, cat.CoreType)
	assert.Equal(t, "amd64", cat.Arch)
	assert.Equal(t, "XTLS/Xray-core", cat.Repo)
	require.Len(t, cat.Items, 2)
	assert.Equal(t, "v25.5.1", cat.Items[0].Version)
	assert.True(t, cat.Items[0].Latest)
	assert.Equal(t, xrayLatestSHA, cat.Items[0].SHA256)
	assert.Equal(t, "v25.4.0", cat.Items[1].Version)
	assert.False(t, cat.Items[1].Latest)
	assert.Equal(t, int32(1), xrayCalls.Load())

	// 2. Including pre-releases reuses cached GitHub response (no extra API call).
	catPre, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeXray, true, false)
	require.NoError(t, err)
	require.Len(t, catPre.Items, 3)
	assert.Equal(t, "v25.6.0-rc.1", catPre.Items[0].Version)
	assert.True(t, catPre.Items[0].Prerelease)
	assert.False(t, catPre.Items[0].Latest)
	assert.True(t, catPre.Items[1].Latest)
	assert.Equal(t, int32(1), xrayCalls.Load())

	// 3. Force refresh bypasses cache.
	_, err = syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeXray, false, true)
	require.NoError(t, err)
	assert.Equal(t, int32(2), xrayCalls.Load())

	// 4. sing-box selects arch-specific tarball and strips leading v from display version.
	sbAmd64, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeSingbox, false, false)
	require.NoError(t, err)
	require.Len(t, sbAmd64.Items, 1)
	assert.Equal(t, "1.12.2", sbAmd64.Items[0].Version)
	assert.Equal(t, "v1.12.2", sbAmd64.Items[0].Tag)
	assert.Equal(t, "sing-box-1.12.2-linux-amd64.tar.gz", sbAmd64.Items[0].AssetName)
	assert.Equal(t, singboxAmd64SHA, sbAmd64.Items[0].SHA256)

	// Switch node arch to aarch64 -> reuses cached sing-box response and returns arm64 asset.
	fakeClient.mu.Lock()
	fakeClient.hostInfo.Arch = "aarch64"
	fakeClient.mu.Unlock()
	sbArm64, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeSingbox, false, false)
	require.NoError(t, err)
	assert.Equal(t, "arm64", sbArm64.Arch)
	require.Len(t, sbArm64.Items, 1)
	assert.Equal(t, "sing-box-1.12.2-linux-arm64.tar.gz", sbArm64.Items[0].AssetName)
	assert.Equal(t, singboxArm64SHA, sbArm64.Items[0].SHA256)
	assert.Equal(t, int32(1), singboxCalls.Load())

	// 5. Unsupported core type fails closed.
	_, err = syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeHAProxy, false, false)
	require.ErrorIs(t, err, ErrCoreInstallUnsupported)
}

func TestInstallNodeCoreAutoResolvesOfficialSHA256WhenOmitted(t *testing.T) {
	syncer, _, fakeClient, node := newTestCoreInstallerSyncer(t, nil)
	officialSHA := strings.Repeat("f", 64)

	ghSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/repos/SagerNet/sing-box/releases" {
			_ = json.NewEncoder(w).Encode([]githubRelease{{
				TagName:     "v1.12.2",
				PublishedAt: "2026-12-10T10:00:00Z",
				Assets: []githubReleaseAsset{{
					Name:               "sing-box-1.12.2-linux-amd64.tar.gz",
					Digest:             "sha256:" + officialSHA,
					BrowserDownloadURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz",
				}},
			}})
			return
		}
		http.Error(w, "upstream failure", http.StatusBadGateway)
	}))
	defer ghSrv.Close()

	syncer.coreDownload.allowPrivate = true
	tr, ok := ghSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreDownload.tlsConfig = tr.TLSClientConfig.Clone()
	syncer.coreDownload.releasesAPIBaseURL = ghSrv.URL

	// 1. Omitting SHA256 without source_url resolves official SHA256 from GitHub catalog and sends it to agent.
	res, err := syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType: proto.CoreTypeSingbox,
		Version:  "1.12.2",
	})
	require.NoError(t, err)
	assert.Equal(t, proto.CoreTypeSingbox, res.CoreType)
	require.Len(t, fakeClient.installCalls, 1)
	assert.Equal(t, officialSHA, fakeClient.installCalls[0].SHA256)
	assert.Equal(t, "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz", fakeClient.installCalls[0].SourceURL)

	// 2. Omitting SHA256 with an explicit source_url fails closed at request validation.
	_, err = ValidateCoreInstallRequest(CoreInstallRequest{
		CoreType:  proto.CoreTypeSingbox,
		Version:   "1.12.2",
		SourceURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz",
	})
	require.ErrorIs(t, err, ErrCoreInstallInvalid)

	// 3. Unknown version with omitted SHA256 fails closed with ErrCoreReleasesUnavailable.
	_, err = syncer.InstallNodeCore(context.Background(), node.ID, CoreInstallRequest{
		CoreType: proto.CoreTypeSingbox,
		Version:  "9.9.9",
	})
	require.ErrorIs(t, err, ErrCoreReleasesUnavailable)

	// 4. GitHub HTTP error fails closed with ErrCoreReleasesUnavailable.
	_, err = syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeXray, false, true)
	require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
}

func TestValidateCPReleasesRedirectAllowlist(t *testing.T) {
	mustURL := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		require.NoError(t, err)
		return u
	}

	require.NoError(t, validateCPReleasesRedirect(mustURL("https://api.github.com/repos/XTLS/Xray-core/releases"), nil, false, false))
	require.Error(t, validateCPReleasesRedirect(mustURL("http://api.github.com/repos/XTLS/Xray-core/releases"), nil, false, false))
	require.Error(t, validateCPReleasesRedirect(mustURL("https://evil.example.com/releases"), nil, false, false))
	require.Error(t, validateCPReleasesRedirect(mustURL("https://api.github.com:8443/releases"), nil, false, false))
	require.Error(t, validateCPReleasesRedirect(mustURL("https://127.0.0.1/releases"), nil, false, false))
}
