package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

type diagAgentClient struct {
	node      store.Node
	applyResp func(node store.Node, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error)
}

func (c *diagAgentClient) Health(context.Context) (*proto.HealthResponse, error) {
	return &proto.HealthResponse{XrayRunning: true}, nil
}

func (c *diagAgentClient) Metrics(context.Context) (*proto.MetricsResponse, error) {
	return &proto.MetricsResponse{}, nil
}

func (c *diagAgentClient) GetHostInfo(context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{}, nil
}

func (c *diagAgentClient) ApplyConfig(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	return c.applyResp(c.node, req)
}

func (c *diagAgentClient) SyncUsers(context.Context, *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}

func (c *diagAgentClient) ProbeUpstream(context.Context, *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true}, nil
}

func (c *diagAgentClient) RestartXray(context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true}, nil
}

func (c *diagAgentClient) CloseIdleConnections() {}

type diagAgentFactory struct {
	applyResp func(node store.Node, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error)
}

func (f *diagAgentFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	return &diagAgentClient{node: node, applyResp: f.applyResp}, nil
}

func TestAppEndToEnd_ChainReconcileFailureLogsAndReturnsDiagnostics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	var failCalls atomic.Int32
	factory := &diagAgentFactory{
		applyResp: func(_ store.Node, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			if failCalls.Add(1) == 1 {
				return &proto.ApplyConfigResponse{
					Applied:     false,
					RolledBack:  true,
					XrayVersion: "25.3.6",
					Error:       "apply failed: xray service restart failed: bind: address already in use",
				}, nil
			}
			// Rollback reconcile succeeds.
			return &proto.ApplyConfigResponse{
				Applied:     true,
				ConfigHash:  req.ExpectedHash,
				XrayVersion: "25.3.6",
			}, nil
		},
	}

	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfg := config.Default()
	cfg.DataDir = dataDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
	cfg.PKIDir = filepath.Join(dataDir, "pki")

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	app, err := NewApp(&cfg, WithListeners(adminLn, subLn), WithLogger(logger), WithAgentClientFactory(factory))
	require.NoError(t, err)
	t.Cleanup(func() { _ = app.Close(context.Background()) })
	require.NoError(t, app.Start(context.Background()))

	seedCachedTestAdmin(t, app.store, time.Now().UTC())
	pwd, _ := getCachedTestAdminCreds(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "exit-eu",
		AgentAddr:            "10.250.0.10:9223",
		PublicIPv4:           "198.51.100.10",
		PublicDomain:         "exit-eu.example.com",
		WGIP:                 "10.250.0.10",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealitySNI:           "exit-eu.example.com",
		RealityPrivateKeyEnc: "pending",
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       kp.ShortID,
		Enabled:              true,
	}
	require.NoError(t, app.store.CreateNode(ctx, node))
	encPriv, err := app.box.EncryptStringV2(kp.PrivateKey, store.AADNodeRealityPrivateKey(node.ID))
	require.NoError(t, err)
	node.RealityPrivateKeyEnc = encPriv
	require.NoError(t, app.store.UpdateNode(ctx, node))

	loginBody, err := json.Marshal(map[string]string{"username": "admin", "password": pwd})
	require.NoError(t, err)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	app.adminServer.Handler.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code, loginRec.Body.String())

	cookies := loginRec.Result().Cookies()
	var csrfTok string
	for _, ck := range cookies {
		if ck.Name == auth.CSRFCookieName {
			csrfTok = ck.Value
		}
	}
	require.NotEmpty(t, csrfTok)

	doAdminPOST := func(path string, payload any) *httptest.ResponseRecorder {
		raw, mErr := json.Marshal(payload)
		require.NoError(t, mErr)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Waygate-CSRF", csrfTok)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		app.adminServer.Handler.ServeHTTP(rec, req)
		return rec
	}

	// Case 1: Creating a chain succeeds synchronously in DB & validation, deferring agent apply to /api/v1/cluster/apply.
	logBuf.Reset()
	rec := doAdminPOST("/api/v1/chains", map[string]any{
		"name":        "failing-chain",
		"entry_port":  443,
		"egress_mode": topology.ChainModeDirect,
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": node.ID},
		},
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	// Applying pending changes hits the simulated restart failure and returns structured diagnostics.
	applyRec := doAdminPOST("/api/v1/cluster/apply", map[string]any{})
	require.Equal(t, http.StatusBadGateway, applyRec.Code, applyRec.Body.String())

	var errEnv server.ErrorEnvelope
	require.NoError(t, json.Unmarshal(applyRec.Body.Bytes(), &errEnv))
	assert.Equal(t, "reconcile_failed", errEnv.Code)
	assert.Equal(t, node.ID, errEnv.NodeID)
	assert.Equal(t, "exit-eu", errEnv.NodeName)
	assert.Equal(t, "restart", errEnv.Stage)
	assert.Equal(t, "xray service restart failed: bind: address already in use", errEnv.Reason)
	assert.Contains(t, errEnv.Error, "exit-eu")
	assert.Contains(t, errEnv.Error, "address already in use")
	assert.NotContains(t, strings.ToLower(errEnv.Error), "rollback failed")

	// Under explicit apply, the chain remains in DB and pending for retry after failure.
	chains, err := app.store.ListChains(ctx)
	require.NoError(t, err)
	require.Len(t, chains, 1)

	// Verify exactly one structured level=ERROR line was emitted to waygated's logger.
	logged := logBuf.String()
	assert.Equal(t, 1, strings.Count(logged, "level=ERROR"), "expected exactly one ERROR log line, got:\n%s", logged)
	assert.Contains(t, logged, "node_name=exit-eu")
	assert.Contains(t, logged, "stage=restart")
	assert.Contains(t, logged, "address already in use")

	// Case 2: Transport failure on /api/v1/cluster/apply returns stage=apply diagnostics and preserves pending retry state.
	logBuf.Reset()
	factory.applyResp = func(_ store.Node, _ *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return nil, errors.New("dial tcp 10.250.0.10:9223: connect: connection refused")
	}

	applyRec2 := doAdminPOST("/api/v1/cluster/apply", map[string]any{})
	require.Equal(t, http.StatusBadGateway, applyRec2.Code, applyRec2.Body.String())

	var errEnv2 server.ErrorEnvelope
	require.NoError(t, json.Unmarshal(applyRec2.Body.Bytes(), &errEnv2))
	assert.Equal(t, "reconcile_failed", errEnv2.Code)
	assert.Equal(t, node.ID, errEnv2.NodeID)
	assert.Equal(t, "exit-eu", errEnv2.NodeName)
	assert.Equal(t, "apply", errEnv2.Stage)
	assert.Contains(t, errEnv2.Reason, "connection refused")
	assert.Contains(t, errEnv2.Error, "exit-eu")

	logged2 := logBuf.String()
	assert.Contains(t, logged2, "level=ERROR")
	assert.Contains(t, logged2, "stage=apply")
	assert.Contains(t, logged2, "node_name=exit-eu")
}

func TestWrapChainRevertError_StaticDBReasonAndIndependentNodeFallback(t *testing.T) {
	t.Parallel()
	t.Run("db rollback failure uses static reason without leaking raw sqlite detail", func(t *testing.T) {
		initErr := &clustersync.ReconcileError{
			NodeID:   2,
			NodeName: "exit-eu",
			Stage:    clustersync.ReconcileStageRestart,
			Reason:   "xray service restart failed: bind: address already in use",
			Err:      errors.New("xray service restart failed: bind: address already in use"),
		}
		rbErr := errors.New("rollback db: SQLITE_BUSY: database is locked")

		wrapped := chains.WrapChainRevertError(initErr, rbErr)
		require.ErrorIs(t, wrapped, server.ErrChainRevertFailed)

		var recErr *clustersync.ReconcileError
		require.ErrorAs(t, wrapped, &recErr)
		assert.Equal(t, int64(2), recErr.NodeID)
		assert.Equal(t, "exit-eu", recErr.NodeName)
		assert.Equal(t, clustersync.ReconcileStageRollback, recErr.Stage)
		assert.Equal(t, "database rollback failed", recErr.Reason)
		assert.NotContains(t, recErr.Reason, "SQLITE_BUSY")
		assert.NotContains(t, recErr.Reason, "database is locked")
		assert.Contains(t, recErr.LogError(), "SQLITE_BUSY")
	})

	t.Run("preserves non-empty rollback node_name when falling back to initial node_id", func(t *testing.T) {
		initErr := &clustersync.ReconcileError{
			NodeID:   2,
			NodeName: "init-node",
			Stage:    clustersync.ReconcileStageRestart,
			Reason:   "restart failed",
		}
		rbErr := &clustersync.ReconcileError{
			NodeID:   0,
			NodeName: "rollback-node",
			Stage:    clustersync.ReconcileStageApply,
			Reason:   "connection refused",
		}

		wrapped := chains.WrapChainRevertError(initErr, rbErr)
		var recErr *clustersync.ReconcileError
		require.ErrorAs(t, wrapped, &recErr)
		assert.Equal(t, int64(2), recErr.NodeID)
		assert.Equal(t, "rollback-node", recErr.NodeName)
		assert.Equal(t, clustersync.ReconcileStageRollback, recErr.Stage)
		assert.Equal(t, "connection refused", recErr.Reason)
	})
}
