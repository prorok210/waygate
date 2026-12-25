package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

func TestReconcileFailedDiagnosticsAndLoggingAcrossEndpoints(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	mockGW := NewMockGatewayService(t)

	var logBuf bytes.Buffer
	testLogger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
		cfg.Gateways = mockGW
		cfg.Logger = testLogger
	})
	sess := env.fastLogin(t)

	entryNode := &store.Node{
		Name:         "relay-ru",
		AgentAddr:    "10.250.0.1:9223",
		PublicIPv4:   "198.51.100.1",
		PublicDomain: "relay.example.com",
		WGIP:         "10.250.0.1",
		Enabled:      true,
	}
	require.NoError(t, env.st.CreateNode(context.Background(), entryNode))

	t.Run("POST /api/v1/chains returns 502 diagnostics and logs ERROR", func(t *testing.T) {
		logBuf.Reset()
		mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).Return(nil, fmt.Errorf(
			"%w: %w",
			ErrChainReconcileFailed,
			&clustersync.ReconcileError{
				NodeID:     2,
				NodeName:   "exit-eu",
				Stage:      clustersync.ReconcileStageRestart,
				Reason:     "xray service restart failed: bind: address already in use",
				RolledBack: true,
				Err:        fmt.Errorf("%w: node \"exit-eu\" (rolled_back=true): apply failed: xray service restart failed: bind: address already in use", clustersync.ErrConfigApplyFailed),
			},
		)).Once()

		rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "broken-chain",
			"entry_port":  443,
			"egress_mode": topology.ChainModeDirect,
			"enabled":     true,
			"hops": []map[string]any{
				{"hop_order": 0, "kind": "node", "node_id": entryNode.ID},
			},
		}, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, int64(2), envResp.NodeID)
		assert.Equal(t, "exit-eu", envResp.NodeName)
		assert.Equal(t, "restart", envResp.Stage)
		assert.Equal(t, "xray service restart failed: bind: address already in use", envResp.Reason)
		assert.Contains(t, envResp.Error, "cluster reconcile failed")
		assert.Contains(t, envResp.Error, "exit-eu")
		assert.Contains(t, envResp.Error, "address already in use")
		assert.NotContains(t, strings.ToLower(envResp.Error), "rollback failed")

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "node_id=2")
		assert.Contains(t, logged, "node_name=exit-eu")
		assert.Contains(t, logged, "stage=restart")
		assert.Contains(t, logged, "address already in use")
	})

	t.Run("PATCH /api/v1/chains/{id} returns validate diagnostics and logs ERROR", func(t *testing.T) {
		logBuf.Reset()
		existing := &store.Chain{
			ID:         11,
			Name:       "patch-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID},
			},
		}
		mockChains.EXPECT().GetChain(mock.Anything, int64(11)).Return(existing, nil).Once()
		mockChains.EXPECT().UpdateChain(mock.Anything, "admin", mock.Anything).Return(nil, fmt.Errorf(
			"%w: %w",
			ErrChainReconcileFailed,
			&clustersync.ReconcileError{
				NodeID:   entryNode.ID,
				NodeName: entryNode.Name,
				Stage:    clustersync.ReconcileStageValidate,
				Reason:   "xray config test failed: invalid port",
				Err:      fmt.Errorf("%w: xray config test failed: invalid port", clustersync.ErrConfigApplyFailed),
			},
		)).Once()

		rec := env.doReq(http.MethodPatch, "/api/v1/chains/11", map[string]any{
			"label": "Updated",
		}, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, entryNode.ID, envResp.NodeID)
		assert.Equal(t, "relay-ru", envResp.NodeName)
		assert.Equal(t, "validate", envResp.Stage)
		assert.Equal(t, "xray config test failed: invalid port", envResp.Reason)

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, fmt.Sprintf("node_id=%d", entryNode.ID))
		assert.Contains(t, logged, "node_name=relay-ru")
		assert.Contains(t, logged, "stage=validate")
	})

	t.Run("DELETE /api/v1/chains/{id} returns rollback failed diagnostics on ErrChainRevertFailed", func(t *testing.T) {
		logBuf.Reset()
		mockChains.EXPECT().DeleteChain(mock.Anything, "admin", int64(12)).Return(fmt.Errorf(
			"%w: %w",
			ErrChainRevertFailed,
			&clustersync.ReconcileError{
				NodeID:   entryNode.ID,
				NodeName: entryNode.Name,
				Stage:    clustersync.ReconcileStageRollback,
				Reason:   "dial tcp 10.250.0.1:9223: connect: connection refused",
				Err:      errors.New("reconcile rollback: dial tcp 10.250.0.1:9223: connect: connection refused"),
			},
		)).Once()

		rec := env.doReq(http.MethodDelete, "/api/v1/chains/12", nil, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, entryNode.ID, envResp.NodeID)
		assert.Equal(t, "relay-ru", envResp.NodeName)
		assert.Equal(t, "rollback", envResp.Stage)
		assert.Equal(t, "dial tcp 10.250.0.1:9223: connect: connection refused", envResp.Reason)
		assert.Contains(t, strings.ToLower(envResp.Error), "rollback failed")

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "stage=rollback")
		assert.Contains(t, logged, "connection refused")
	})

	t.Run("PATCH /api/v1/gateways/{id} returns consistent 502 diagnostics and logs ERROR", func(t *testing.T) {
		logBuf.Reset()
		mockGW.EXPECT().UpdateGateway(mock.Anything, "admin", int64(5), mock.Anything).Return(nil, fmt.Errorf(
			"%w: %w",
			ErrChainReconcileFailed,
			&clustersync.ReconcileError{
				NodeID:   3,
				NodeName: "gw-exit",
				Stage:    clustersync.ReconcileStageApply,
				Reason:   "tls: bad certificate",
				Err:      errors.New("sync: push config to node \"gw-exit\": tls: bad certificate"),
			},
		)).Once()

		rec := env.doReq(http.MethodPatch, "/api/v1/gateways/5", map[string]any{
			"name": "updated-gw",
		}, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, int64(3), envResp.NodeID)
		assert.Equal(t, "gw-exit", envResp.NodeName)
		assert.Equal(t, "apply", envResp.Stage)
		assert.Equal(t, "tls: bad certificate", envResp.Reason)

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "node_id=3")
		assert.Contains(t, logged, "node_name=gw-exit")
		assert.Contains(t, logged, "stage=apply")
		assert.Contains(t, logged, "tls: bad certificate")
	})

	t.Run("redacts secrets from both 502 response and ERROR logs", func(t *testing.T) {
		logBuf.Reset()
		secretErr := "Bearer super-secret-admin-token-999"
		mockChains.EXPECT().DeleteChain(mock.Anything, "admin", int64(99)).Return(fmt.Errorf(
			"%w: %w",
			ErrChainReconcileFailed,
			&clustersync.ReconcileError{
				NodeID:   4,
				NodeName: "exit-sec",
				Stage:    clustersync.ReconcileStageApply,
				Reason:   secretErr,
				Err:      errors.New("transport failed: " + secretErr),
			},
		)).Once()

		rec := env.doReq(http.MethodDelete, "/api/v1/chains/99", nil, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		assert.NotContains(t, rec.Body.String(), "super-secret-admin-token-999")

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, int64(4), envResp.NodeID)
		assert.Equal(t, "exit-sec", envResp.NodeName)
		assert.Equal(t, "apply", envResp.Stage)
		assert.Equal(t, "[redacted]", envResp.Reason)

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.NotContains(t, logged, "super-secret-admin-token-999")
		assert.Contains(t, logged, "[redacted]")
	})

	t.Run("does not duplicate log when already logged to same logger", func(t *testing.T) {
		logBuf.Reset()
		recErr := &clustersync.ReconcileError{
			NodeID:   2,
			NodeName: "exit-eu",
			Stage:    clustersync.ReconcileStageRestart,
			Reason:   "xray service restart failed: bind: address already in use",
			Err:      errors.New("xray service restart failed: bind: address already in use"),
		}
		recErr.SetLoggedBy(testLogger)

		mockChains.EXPECT().DeleteChain(mock.Anything, "admin", int64(100)).Return(
			fmt.Errorf("%w: %w", ErrChainReconcileFailed, recErr),
		).Once()

		rec := env.doReq(http.MethodDelete, "/api/v1/chains/100", nil, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		assert.Empty(t, logBuf.String(), "writeReconcileError must not emit a duplicate log line when already logged to the same logger")
	})

	t.Run("does not leak raw sqlite details in 502 reason while logging server-side", func(t *testing.T) {
		logBuf.Reset()
		mockChains.EXPECT().DeleteChain(mock.Anything, "admin", int64(101)).Return(fmt.Errorf(
			"%w: %w",
			ErrChainReconcileFailed,
			&clustersync.ReconcileError{
				Stage:  clustersync.ReconcileStageValidate,
				Reason: "failed to load cluster state",
				Err:    errors.New("sync: list nodes: SQLITE_BUSY: database is locked"),
			},
		)).Once()

		rec := env.doReq(http.MethodDelete, "/api/v1/chains/101", nil, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		assert.NotContains(t, rec.Body.String(), "SQLITE_BUSY")
		assert.NotContains(t, rec.Body.String(), "database is locked")

		var envResp ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
		assert.Equal(t, "reconcile_failed", envResp.Code)
		assert.Equal(t, "validate", envResp.Stage)
		assert.Equal(t, "failed to load cluster state", envResp.Reason)

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "stage=validate")
		assert.Contains(t, logged, "SQLITE_BUSY")
	})

	t.Run("unauthenticated request never leaks diagnostics", func(t *testing.T) {
		rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
			"name": "unauth-chain",
		}, nil)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, "node_id")
		assert.NotContains(t, body, "node_name")
		assert.NotContains(t, body, "stage")
		assert.NotContains(t, body, "reason")
	})
}

func TestOpenAPIContract_ReconcileFailed502Diagnostics(t *testing.T) {
	t.Parallel()
	doc := loadAndValidateOpenAPISpec(t)
	h := newContractHarness(t, doc)

	mockChains := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
	})
	sess := env.fastLogin(t)

	node := &store.Node{
		Name:         "contract-exit",
		AgentAddr:    "10.250.0.55:9223",
		PublicIPv4:   "198.51.100.55",
		PublicDomain: "contract-exit.example.com",
		WGIP:         "10.250.0.55",
		Enabled:      true,
	}
	require.NoError(t, env.st.CreateNode(context.Background(), node))

	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).Return(nil, fmt.Errorf(
		"%w: %w",
		ErrChainReconcileFailed,
		&clustersync.ReconcileError{
			NodeID:   node.ID,
			NodeName: node.Name,
			Stage:    clustersync.ReconcileStageRestart,
			Reason:   "xray service restart failed: bind: address already in use",
			Err:      fmt.Errorf("%w: bind: address already in use", clustersync.ErrConfigApplyFailed),
		},
	)).Once()

	rec := h.do(env, http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "contract-reconcile-fail",
		"entry_port":  443,
		"egress_mode": topology.ChainModeDirect,
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": node.ID},
		},
	}, sess, http.StatusBadGateway)

	var envResp ErrorEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envResp))
	assert.Equal(t, "reconcile_failed", envResp.Code)
	assert.Equal(t, node.ID, envResp.NodeID)
	assert.Equal(t, node.Name, envResp.NodeName)
	assert.Equal(t, "restart", envResp.Stage)
	assert.Equal(t, "xray service restart failed: bind: address already in use", envResp.Reason)
}
