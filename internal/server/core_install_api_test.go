package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestNodeCoreInstallAndStatusAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	// Create a node to target.
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":       "install-api-node",
		"agent_addr": "10.250.0.55:9223",
		"core_type":  "none",
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var nodeDTO NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &nodeDTO))
	nodeIDStr := strconv.FormatInt(nodeDTO.ID, 10)
	installPath := "/api/v1/nodes/" + nodeIDStr + "/core/install"
	statusPath := "/api/v1/nodes/" + nodeIDStr + "/core/install/status"
	validSHA := strings.Repeat("a", 64)

	// 1. Auth, CSRF, and method enforcement.
	unauthInstall := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type": "xray", "version": "v25.5.1", "sha256": validSHA,
	}, nil)
	require.Equal(t, http.StatusUnauthorized, unauthInstall.Code)

	unauthStatus := env.doReq(http.MethodGet, statusPath, nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauthStatus.Code)

	noCSRF := env.doReqWithHeaders(http.MethodPost, installPath, map[string]any{
		"core_type": "xray", "version": "v25.5.1", "sha256": validSHA,
	}, sess, map[string]string{"X-Waygate-CSRF": ""})
	require.Equal(t, http.StatusForbidden, noCSRF.Code)

	badMethodInstall := env.doReq(http.MethodGet, installPath, nil, sess)
	require.Equal(t, http.StatusMethodNotAllowed, badMethodInstall.Code)
	assert.Equal(t, http.MethodPost, badMethodInstall.Header().Get("Allow"))

	badMethodStatus := env.doReq(http.MethodPost, statusPath, map[string]any{}, sess)
	require.Equal(t, http.StatusMethodNotAllowed, badMethodStatus.Code)
	assert.Equal(t, http.MethodGet, badMethodStatus.Header().Get("Allow"))

	// Step-up required before installing cores.
	noStepUpRec := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type": "xray", "version": "v25.5.1", "sha256": validSHA,
	}, sess)
	require.Equal(t, http.StatusForbidden, noStepUpRec.Code)
	assert.Contains(t, noStepUpRec.Body.String(), "step_up_required")
	env.fastStepUp(t, sess)

	// 2. Fail-closed input validation (400 bad_request) without touching controller.
	badPayloads := []map[string]any{
		{"core_type": "haproxy", "version": "v25.5.1", "sha256": validSHA},
		{"core_type": "none", "version": "v25.5.1", "sha256": validSHA},
		{"core_type": "unknown", "version": "v25.5.1", "sha256": validSHA},
		{"core_type": "xray", "version": "../evil", "sha256": validSHA},
		{"core_type": "xray", "version": "v25.5.1", "sha256": "short"},
		{"core_type": "xray", "version": "v25.5.1", "sha256": validSHA, "delivery": "ftp"},
		{"core_type": "xray", "version": "v25.5.1", "sha256": validSHA, "source_url": "https://evil.example.com/xray.zip"},
		{"core_type": "xray", "version": "v25.5.1", "source_url": "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"},
		{"core_type": "xray", "version": "v25.5.1", "sha256": validSHA, "unknown_field": true},
	}
	for i, body := range badPayloads {
		rec := env.doReq(http.MethodPost, installPath, body, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "case %d body=%v resp=%s", i, body, rec.Body.String())
	}

	// Unknown node -> 404.
	notFoundRec := env.doReq(http.MethodPost, "/api/v1/nodes/999999/core/install", map[string]any{
		"core_type": "xray", "version": "v25.5.1", "sha256": validSHA,
	}, sess)
	require.Equal(t, http.StatusNotFound, notFoundRec.Code)

	// 3. Direct install -> 202 Accepted + node.core.install audit log.
	nc.EXPECT().InstallNodeCore(mock.Anything, nodeDTO.ID, clustersync.CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    validSHA,
		Delivery:  clustersync.CoreInstallDeliveryDirect,
		Reinstall: false,
	}).Return(&clustersync.CoreInstallResult{
		JobID:    "inst-api-01",
		CoreType: "xray",
		Version:  "v25.5.1",
		State:    proto.CoreInstallStateDownloading,
		Delivery: clustersync.CoreInstallDeliveryDirect,
	}, nil).Once()

	okRec := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type": "xray",
		"version":   "v25.5.1",
		"sha256":    strings.ToUpper(validSHA),
	}, sess)
	require.Equal(t, http.StatusAccepted, okRec.Code, okRec.Body.String())
	var installResp InstallNodeCoreResponseDTO
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &installResp))
	assert.Equal(t, "inst-api-01", installResp.JobID)
	assert.Equal(t, "xray", installResp.CoreType)
	assert.Equal(t, "v25.5.1", installResp.Version)
	assert.Equal(t, proto.CoreInstallStateDownloading, installResp.State)
	assert.Equal(t, clustersync.CoreInstallDeliveryDirect, installResp.Delivery)

	audits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.core.install"})
	require.NoError(t, err)
	require.Len(t, audits, 1)
	assert.Equal(t, nodeIDStr, audits[0].TargetID)
	assert.Contains(t, audits[0].MetaJSON, `"delivery":"direct"`)
	assert.Contains(t, audits[0].MetaJSON, `"reinstall":false`)
	assert.NotContains(t, audits[0].MetaJSON, validSHA)

	// 4. proxy_via_cp reinstall -> 202 Accepted + node.core.reinstall audit log.
	canonicalURL := "https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip"
	nc.EXPECT().InstallNodeCore(mock.Anything, nodeDTO.ID, clustersync.CoreInstallRequest{
		CoreType:  "xray",
		Version:   "v25.5.1",
		SHA256:    validSHA,
		Delivery:  clustersync.CoreInstallDeliveryProxyViaCP,
		SourceURL: canonicalURL,
		Reinstall: true,
	}).Return(&clustersync.CoreInstallResult{
		JobID:    "inst-api-02",
		CoreType: "xray",
		Version:  "v25.5.1",
		State:    proto.CoreInstallStateVerifying,
		Delivery: clustersync.CoreInstallDeliveryProxyViaCP,
	}, nil).Once()

	reinstallRec := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type":  "xray",
		"version":    "v25.5.1",
		"sha256":     validSHA,
		"delivery":   "proxy_via_cp",
		"source_url": canonicalURL,
		"reinstall":  true,
	}, sess)
	require.Equal(t, http.StatusAccepted, reinstallRec.Code, reinstallRec.Body.String())

	reinstallAudits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.core.reinstall"})
	require.NoError(t, err)
	require.Len(t, reinstallAudits, 1)
	assert.Contains(t, reinstallAudits[0].MetaJSON, `"delivery":"proxy_via_cp"`)
	assert.Contains(t, reinstallAudits[0].MetaJSON, `"reinstall":true`)

	// 5. Typed sentinel error mapping (409 / 400 / 413 / 502 without leaking transport errors).
	errCases := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{fmt.Errorf("%w: busy", clustersync.ErrCoreInstallInProgress), http.StatusConflict, "install_in_progress"},
		{fmt.Errorf("%w: already active", clustersync.ErrCoreVersionAlreadyInstalled), http.StatusConflict, "version_already_installed"},
		{fmt.Errorf("%w: no installer", clustersync.ErrCoreUnavailable), http.StatusConflict, "unsupported_operation"},
		{fmt.Errorf("%w: haproxy", clustersync.ErrCoreInstallUnsupported), http.StatusBadRequest, "bad_request"},
		{fmt.Errorf("%w: bad digest", clustersync.ErrCoreInstallSHA256Mismatch), http.StatusBadRequest, "sha256_mismatch"},
		{clustersync.ErrCoreInstallArtifactTooLarge, http.StatusRequestEntityTooLarge, "payload_too_large"},
		{fmt.Errorf("%w: github timeout", clustersync.ErrCoreReleasesUnavailable), http.StatusBadGateway, "core_releases_unavailable"},
		{errors.New("dial tcp 10.250.0.55:9223: secret-internal-detail"), http.StatusBadGateway, "node_core_install_failed"},
	}
	for _, tc := range errCases {
		nc.EXPECT().InstallNodeCore(mock.Anything, nodeDTO.ID, mock.AnythingOfType("sync.CoreInstallRequest")).Return(nil, tc.err).Once()
		rec := env.doReq(http.MethodPost, installPath, map[string]any{
			"core_type": "xray",
			"version":   "v25.5.1",
			"sha256":    validSHA,
		}, sess)
		assert.Equal(t, tc.wantStatus, rec.Code, "err=%v body=%s", tc.err, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"`+tc.wantCode+`"`)
		assert.NotContains(t, rec.Body.String(), "secret-internal-detail")
	}

	// 6. GET /api/v1/nodes/{id}/core/install/status -> 200 OK & error mapping.
	nc.EXPECT().GetNodeCoreInstallStatus(mock.Anything, nodeDTO.ID).Return(&proto.InstallCoreStatusResponse{
		JobID:           "inst-api-02",
		CoreType:        "xray",
		State:           proto.CoreInstallStateSucceeded,
		Version:         "v25.5.1",
		PreviousVersion: "v25.4.0",
		Reinstall:       true,
		ProgressPct:     100,
		StartedAt:       "2026-12-04T12:00:00Z",
		FinishedAt:      "2026-12-04T12:00:10Z",
	}, nil).Once()

	stRec := env.doReq(http.MethodGet, statusPath, nil, sess)
	require.Equal(t, http.StatusOK, stRec.Code, stRec.Body.String())
	var stDTO CoreInstallStatusDTO
	require.NoError(t, json.Unmarshal(stRec.Body.Bytes(), &stDTO))
	assert.Equal(t, "inst-api-02", stDTO.JobID)
	assert.Equal(t, proto.CoreInstallStateSucceeded, stDTO.State)
	assert.Equal(t, "v25.5.1", stDTO.Version)
	assert.Equal(t, "v25.4.0", stDTO.PreviousVersion)
	assert.True(t, stDTO.Reinstall)
	assert.Equal(t, 100, stDTO.ProgressPct)

	nc.EXPECT().GetNodeCoreInstallStatus(mock.Anything, nodeDTO.ID).Return(nil, errors.New("dial tcp 10.250.0.55:9223: hidden-err")).Once()
	stFail := env.doReq(http.MethodGet, statusPath, nil, sess)
	require.Equal(t, http.StatusBadGateway, stFail.Code)
	assert.NotContains(t, stFail.Body.String(), "hidden-err")

	// 7. Direct singbox install -> 202 Accepted.
	nc.EXPECT().InstallNodeCore(mock.Anything, nodeDTO.ID, clustersync.CoreInstallRequest{
		CoreType:  "singbox",
		Version:   "1.12.0",
		SHA256:    validSHA,
		Delivery:  clustersync.CoreInstallDeliveryDirect,
		Reinstall: false,
	}).Return(&clustersync.CoreInstallResult{
		JobID:    "inst-sb-01",
		CoreType: "singbox",
		Version:  "1.12.0",
		State:    proto.CoreInstallStateDownloading,
		Delivery: clustersync.CoreInstallDeliveryDirect,
	}, nil).Once()

	sbInstallRec := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type": "singbox",
		"version":   "1.12.0",
		"sha256":    validSHA,
	}, sess)
	require.Equal(t, http.StatusAccepted, sbInstallRec.Code, sbInstallRec.Body.String())
	var sbResp InstallNodeCoreResponseDTO
	require.NoError(t, json.Unmarshal(sbInstallRec.Body.Bytes(), &sbResp))
	assert.Equal(t, "singbox", sbResp.CoreType)
	assert.Equal(t, "1.12.0", sbResp.Version)

	// 8. Auto-resolved SHA-256 install (sha256 omitted without source_url) -> 202 Accepted.
	nc.EXPECT().InstallNodeCore(mock.Anything, nodeDTO.ID, clustersync.CoreInstallRequest{
		CoreType:  "singbox",
		Version:   "1.12.2",
		SHA256:    "",
		Delivery:  clustersync.CoreInstallDeliveryDirect,
		Reinstall: false,
	}).Return(&clustersync.CoreInstallResult{
		JobID:    "inst-sb-02",
		CoreType: "singbox",
		Version:  "1.12.2",
		State:    proto.CoreInstallStateDownloading,
		Delivery: clustersync.CoreInstallDeliveryDirect,
	}, nil).Once()

	autoSHARec := env.doReq(http.MethodPost, installPath, map[string]any{
		"core_type": "singbox",
		"version":   "1.12.2",
	}, sess)
	require.Equal(t, http.StatusAccepted, autoSHARec.Code, autoSHARec.Body.String())
}

func TestNodeCoreReleasesAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	var logBuf bytes.Buffer
	testLogger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
		cfg.Logger = testLogger
	})
	sess := env.fastLogin(t)

	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":       "releases-api-node",
		"agent_addr": "10.250.0.57:9223",
		"core_type":  "none",
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var nodeDTO NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &nodeDTO))
	basePath := "/api/v1/nodes/" + strconv.FormatInt(nodeDTO.ID, 10) + "/core/releases"

	// Auth and method checks.
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, basePath+"?core_type=singbox", nil, nil).Code)
	badMethod := env.doReq(http.MethodPost, basePath+"?core_type=singbox", map[string]any{}, sess)
	require.Equal(t, http.StatusMethodNotAllowed, badMethod.Code)
	assert.Equal(t, http.MethodGet, badMethod.Header().Get("Allow"))

	// Query parameter validation.
	for _, qs := range []string{"", "?core_type=haproxy", "?core_type=singbox&include_prerelease=maybe", "?core_type=xray&refresh=nope"} {
		rec := env.doReq(http.MethodGet, basePath+qs, nil, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "qs=%q body=%s", qs, rec.Body.String())
	}
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodGet, "/api/v1/nodes/999999/core/releases?core_type=xray", nil, sess).Code)

	// Happy path.
	wantSHA := strings.Repeat("b", 64)
	nc.EXPECT().ListNodeCoreReleases(mock.Anything, nodeDTO.ID, "singbox", true, true).Return(&clustersync.CoreReleaseCatalog{
		CoreType:  "singbox",
		Arch:      "amd64",
		Repo:      "SagerNet/sing-box",
		FetchedAt: "2026-12-18T12:00:00Z",
		Items: []clustersync.CoreReleaseItem{{
			Version:     "1.12.2",
			Tag:         "v1.12.2",
			PublishedAt: "2026-12-10T10:00:00Z",
			Latest:      true,
			AssetName:   "sing-box-1.12.2-linux-amd64.tar.gz",
			SHA256:      wantSHA,
			DownloadURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz",
			SizeBytes:   14_820_352,
		}},
	}, nil).Once()

	okRec := env.doReq(http.MethodGet, basePath+"?core_type=singbox&include_prerelease=true&refresh=true", nil, sess)
	require.Equal(t, http.StatusOK, okRec.Code, okRec.Body.String())
	var catalog CoreReleaseCatalogDTO
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &catalog))
	assert.Equal(t, "singbox", catalog.CoreType)
	assert.Equal(t, "amd64", catalog.Arch)
	require.Len(t, catalog.Items, 1)
	assert.Equal(t, wantSHA, catalog.Items[0].SHA256)

	// Upstream GitHub failure maps cleanly without leaking internal transport error, and logs sanitized WARN.
	logBuf.Reset()
	nc.EXPECT().ListNodeCoreReleases(mock.Anything, nodeDTO.ID, "xray", false, false).Return(nil, fmt.Errorf("%w: response exceeded 16777216-byte size limit\nforged-line", clustersync.ErrCoreReleasesUnavailable)).Once()
	failRec := env.doReq(http.MethodGet, basePath+"?core_type=xray", nil, sess)
	require.Equal(t, http.StatusBadGateway, failRec.Code)
	assert.Contains(t, failRec.Body.String(), `"core_releases_unavailable"`)
	assert.NotContains(t, failRec.Body.String(), "size limit")
	assert.NotContains(t, failRec.Body.String(), "forged-line")

	warnLog := logBuf.String()
	assert.Contains(t, warnLog, "level=WARN")
	assert.Contains(t, warnLog, "failed to load core releases from GitHub")
	assert.Contains(t, warnLog, "node_id="+strconv.FormatInt(nodeDTO.ID, 10))
	assert.Contains(t, warnLog, "core_type=xray")
	assert.Contains(t, warnLog, "response exceeded 16777216-byte size limit forged-line")
	assert.NotContains(t, warnLog, "\nforged-line")

	// Secret-bearing error is redacted in server WARN log as well.
	logBuf.Reset()
	nc.EXPECT().ListNodeCoreReleases(mock.Anything, nodeDTO.ID, "xray", false, true).Return(nil, fmt.Errorf("%w: Authorization: Bearer super-secret-token", clustersync.ErrCoreReleasesUnavailable)).Once()
	secretFailRec := env.doReq(http.MethodGet, basePath+"?core_type=xray&refresh=true", nil, sess)
	require.Equal(t, http.StatusBadGateway, secretFailRec.Code)
	assert.Contains(t, secretFailRec.Body.String(), `"core_releases_unavailable"`)
	assert.NotContains(t, secretFailRec.Body.String(), "super-secret-token")
	assert.Contains(t, logBuf.String(), "[redacted]")
	assert.NotContains(t, logBuf.String(), "super-secret-token")

	// Unexpected error maps to 502 node_core_releases_failed and logs sanitized WARN.
	logBuf.Reset()
	nc.EXPECT().ListNodeCoreReleases(mock.Anything, nodeDTO.ID, "singbox", false, false).Return(nil, errors.New("dial tcp 10.250.0.57:9223: hidden-detail")).Once()
	unexpectedRec := env.doReq(http.MethodGet, basePath+"?core_type=singbox", nil, sess)
	require.Equal(t, http.StatusBadGateway, unexpectedRec.Code)
	assert.Contains(t, unexpectedRec.Body.String(), `"node_core_releases_failed"`)
	assert.NotContains(t, unexpectedRec.Body.String(), "hidden-detail")
	unexpectedLog := logBuf.String()
	assert.Contains(t, unexpectedLog, "level=WARN")
	assert.Contains(t, unexpectedLog, "failed to load node core releases")
	assert.Contains(t, unexpectedLog, "node_id="+strconv.FormatInt(nodeDTO.ID, 10))
	assert.Contains(t, unexpectedLog, "core_type=singbox")
	assert.Contains(t, unexpectedLog, "hidden-detail")
}

func TestNodeCoreInstallReturns503WhenControllerUnwired(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":       "unwired-install-node",
		"agent_addr": "10.250.0.56:9223",
		"core_type":  "none",
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var nodeDTO NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &nodeDTO))
	idStr := strconv.FormatInt(nodeDTO.ID, 10)
	env.fastStepUp(t, sess)

	recInstall := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/core/install", map[string]any{
		"core_type": "xray",
		"version":   "v25.5.1",
		"sha256":    strings.Repeat("c", 64),
	}, sess)
	require.Equal(t, http.StatusServiceUnavailable, recInstall.Code)

	recStatus := env.doReq(http.MethodGet, "/api/v1/nodes/"+idStr+"/core/install/status", nil, sess)
	require.Equal(t, http.StatusServiceUnavailable, recStatus.Code)

	recReleases := env.doReq(http.MethodGet, "/api/v1/nodes/"+idStr+"/core/releases?core_type=xray", nil, sess)
	require.Equal(t, http.StatusServiceUnavailable, recReleases.Code)
}
