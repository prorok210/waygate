package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func TestListNodeCoreReleasesFilteringArchAndCaching(t *testing.T) {
	t.Parallel()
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
	syncer.coreInstaller.download.allowPrivate = true
	tr, ok := ghSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreInstaller.download.tlsConfig = tr.TLSClientConfig.Clone()
	syncer.coreInstaller.download.releasesAPIBaseURL = ghSrv.URL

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
	t.Parallel()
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

	syncer.coreInstaller.download.allowPrivate = true
	tr, ok := ghSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreInstaller.download.tlsConfig = tr.TLSClientConfig.Clone()
	syncer.coreInstaller.download.releasesAPIBaseURL = ghSrv.URL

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
	t.Parallel()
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

func TestListNodeCoreReleasesAllowsLargeSingboxCatalog(t *testing.T) {
	t.Parallel()
	syncer, _, _, node := newTestCoreInstallerSyncer(t, nil)
	wantSHA := strings.Repeat("a", 64)
	var servedBytes atomic.Int64

	type realisticAsset struct {
		URL                string         `json:"url"`
		ID                 int64          `json:"id"`
		NodeID             string         `json:"node_id"`
		Name               string         `json:"name"`
		Label              string         `json:"label"`
		State              string         `json:"state"`
		ContentType        string         `json:"content_type"`
		Digest             string         `json:"digest"`
		DownloadCount      int64          `json:"download_count"`
		CreatedAt          string         `json:"created_at"`
		UpdatedAt          string         `json:"updated_at"`
		BrowserDownloadURL string         `json:"browser_download_url"`
		Size               int64          `json:"size"`
		Uploader           map[string]any `json:"uploader"`
	}
	type realisticRelease struct {
		TagName     string           `json:"tag_name"`
		Draft       bool             `json:"draft"`
		Prerelease  bool             `json:"prerelease"`
		PublishedAt string           `json:"published_at"`
		Body        string           `json:"body"`
		Assets      []realisticAsset `json:"assets"`
	}

	realisticUploader := map[string]any{
		"login":               "github-actions[bot]",
		"id":                  41898282,
		"node_id":             "MDM6Qm90NDE4OTgyODI=",
		"avatar_url":          "https://avatars.githubusercontent.com/in/15368?v=4",
		"gravatar_id":         "",
		"url":                 "https://api.github.com/users/github-actions%5Bbot%5D",
		"html_url":            "https://github.com/apps/github-actions",
		"followers_url":       "https://api.github.com/users/github-actions%5Bbot%5D/followers",
		"following_url":       "https://api.github.com/users/github-actions%5Bbot%5D/following{/other_user}",
		"gists_url":           "https://api.github.com/users/github-actions%5Bbot%5D/gists{/gist_id}",
		"starred_url":         "https://api.github.com/users/github-actions%5Bbot%5D/starred{/owner}{/repo}",
		"subscriptions_url":   "https://api.github.com/users/github-actions%5Bbot%5D/subscriptions",
		"organizations_url":   "https://api.github.com/users/github-actions%5Bbot%5D/orgs",
		"repos_url":           "https://api.github.com/users/github-actions%5Bbot%5D/repos",
		"events_url":          "https://api.github.com/users/github-actions%5Bbot%5D/events{/privacy}",
		"received_events_url": "https://api.github.com/users/github-actions%5Bbot%5D/received_events",
		"type":                "Bot",
		"user_view_type":      "public",
		"site_admin":          false,
	}

	payload := make([]realisticRelease, 0, maxCoreReleasesPerPage)
	for i := 0; i < maxCoreReleasesPerPage; i++ {
		ver := fmt.Sprintf("1.12.%d", maxCoreReleasesPerPage-i)
		tag := "v" + ver
		assets := make([]realisticAsset, 0, 168)
		assets = append(assets, realisticAsset{
			URL:                "https://api.github.com/repos/SagerNet/sing-box/releases/assets/1",
			ID:                 1,
			NodeID:             "RA_kwDOExampleAssetNodeID0001",
			Name:               fmt.Sprintf("sing-box-%s-linux-amd64.tar.gz", ver),
			Label:              "",
			State:              "uploaded",
			ContentType:        "application/gzip",
			Digest:             "sha256:" + wantSHA,
			DownloadCount:      12345,
			CreatedAt:          "2026-12-10T10:00:00Z",
			UpdatedAt:          "2026-12-10T10:01:00Z",
			BrowserDownloadURL: fmt.Sprintf("https://github.com/SagerNet/sing-box/releases/download/%s/sing-box-%s-linux-amd64.tar.gz", tag, ver),
			Size:               14_800_000,
			Uploader:           realisticUploader,
		})
		for j := 1; j < 168; j++ {
			name := fmt.Sprintf("sing-box-%s-platform-%03d.tar.gz", ver, j)
			assets = append(assets, realisticAsset{
				URL:                fmt.Sprintf("https://api.github.com/repos/SagerNet/sing-box/releases/assets/%d", j+1),
				ID:                 int64(j + 1),
				NodeID:             fmt.Sprintf("RA_kwDOExampleAssetNodeID%04d", j+1),
				Name:               name,
				Label:              "checksum-asset",
				State:              "uploaded",
				ContentType:        "application/octet-stream",
				Digest:             "sha256:" + strings.Repeat("b", 64),
				DownloadCount:      42,
				CreatedAt:          "2026-12-10T10:00:00Z",
				UpdatedAt:          "2026-12-10T10:01:00Z",
				BrowserDownloadURL: fmt.Sprintf("https://github.com/SagerNet/sing-box/releases/download/%s/%s", tag, name),
				Size:               12_000_000,
				Uploader:           realisticUploader,
			})
		}
		payload = append(payload, realisticRelease{
			TagName:     tag,
			PublishedAt: "2026-12-10T10:00:00Z",
			Body:        strings.Repeat("release notes entry; ", 120),
			Assets:      assets,
		})
	}
	encoded, err := json.Marshal(payload)
	require.NoError(t, err)
	require.Greater(t, int64(len(encoded)), int64(4<<20), "test fixture must exceed legacy 4 MiB limit")
	require.Less(t, int64(len(encoded)), int64(maxCoreReleasesBodyBytes))

	ghSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/SagerNet/sing-box/releases", r.URL.Path)
		assert.Equal(t, strconv.Itoa(maxCoreReleasesPerPage), r.URL.Query().Get("per_page"))
		w.Header().Set("Content-Type", "application/json")
		servedBytes.Store(int64(len(encoded)))
		_, _ = w.Write(encoded)
	}))
	defer ghSrv.Close()

	configureTestReleasesServer(t, syncer, ghSrv)

	cat, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeSingbox, false, false)
	require.NoError(t, err)
	assert.Greater(t, servedBytes.Load(), int64(4<<20))
	require.Len(t, cat.Items, maxCoreReleasesPerPage)
	assert.Equal(t, "1.12.25", cat.Items[0].Version)
	assert.True(t, cat.Items[0].Latest)
	assert.Equal(t, wantSHA, cat.Items[0].SHA256)
	assert.Equal(t, "sing-box-1.12.25-linux-amd64.tar.gz", cat.Items[0].AssetName)
}

func TestListNodeCoreReleasesRejectsOversizedResponse(t *testing.T) {
	t.Parallel()
	t.Run("content-length exceeds limit", func(t *testing.T) {
		syncer, _, _, node := newTestCoreInstallerSyncer(t, nil)
		ghSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", strconv.FormatInt(maxCoreReleasesBodyBytes+1, 10))
			w.WriteHeader(http.StatusOK)
		}))
		defer ghSrv.Close()

		configureTestReleasesServer(t, syncer, ghSrv)

		_, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeSingbox, false, true)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "size limit")
	})

	t.Run("chunked body exceeds limit", func(t *testing.T) {
		syncer, _, _, node := newTestCoreInstallerSyncer(t, nil)
		padChunk := bytes.Repeat([]byte(" "), 64<<10)
		ghSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			_, _ = w.Write([]byte("["))
			remaining := int64(maxCoreReleasesBodyBytes)
			for remaining > 0 {
				n := int64(len(padChunk))
				if n > remaining {
					n = remaining
				}
				if _, writeErr := w.Write(padChunk[:n]); writeErr != nil {
					return
				}
				remaining -= n
			}
			_, _ = w.Write([]byte("]"))
		}))
		defer ghSrv.Close()

		configureTestReleasesServer(t, syncer, ghSrv)

		_, err := syncer.ListNodeCoreReleases(context.Background(), node.ID, proto.CoreTypeXray, false, true)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "size limit")
	})
}

func TestReadCoreReleasesResponseBoundaries(t *testing.T) {
	t.Parallel()
	const limit int64 = 128

	t.Run("exact limit succeeds", func(t *testing.T) {
		payload := "[" + strings.Repeat(" ", int(limit)-2) + "]"
		require.Len(t, payload, int(limit))
		releases, err := readCoreReleasesResponse(strings.NewReader(payload), limit)
		require.NoError(t, err)
		assert.Empty(t, releases)
	})

	t.Run("one byte over limit inside array fails", func(t *testing.T) {
		payload := "[" + strings.Repeat(" ", int(limit)-1) + "]"
		_, err := readCoreReleasesResponse(strings.NewReader(payload), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "size limit")
	})

	t.Run("trailing whitespace over limit fails", func(t *testing.T) {
		payload := "[]" + strings.Repeat(" ", int(limit)-1)
		_, err := readCoreReleasesResponse(strings.NewReader(payload), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "size limit")
	})

	t.Run("trailing garbage over limit fails closed", func(t *testing.T) {
		payload := "[]" + strings.Repeat("x", int(limit)-1)
		_, err := readCoreReleasesResponse(strings.NewReader(payload), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "invalid json response")
	})

	t.Run("trailing json token fails", func(t *testing.T) {
		_, err := readCoreReleasesResponse(strings.NewReader("[] {}"), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "invalid json response")
	})

	t.Run("malformed json fails", func(t *testing.T) {
		_, err := readCoreReleasesResponse(strings.NewReader("[{"), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "invalid json response")
	})

	t.Run("empty body fails", func(t *testing.T) {
		_, err := readCoreReleasesResponse(strings.NewReader(""), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "invalid json response")
	})

	t.Run("reader error fails", func(t *testing.T) {
		_, err := readCoreReleasesResponse(iotest.ErrReader(errors.New("boom")), limit)
		require.ErrorIs(t, err, ErrCoreReleasesUnavailable)
		assert.Contains(t, err.Error(), "read response failed")
	})
}

func configureTestReleasesServer(t *testing.T, syncer *ClusterSyncer, ghSrv *httptest.Server) {
	t.Helper()
	syncer.coreInstaller.download.allowPrivate = true
	tr, ok := ghSrv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	syncer.coreInstaller.download.tlsConfig = tr.TLSClientConfig.Clone()
	syncer.coreInstaller.download.releasesAPIBaseURL = ghSrv.URL
}
