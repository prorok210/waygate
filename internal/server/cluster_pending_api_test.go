package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestClusterPendingAndApplyEndpoints(t *testing.T) {
	t.Parallel()
	t.Run("unauthenticated and nil NodeController handling", func(t *testing.T) {
		env := newTestEnv(t) // s.nodes == nil
		sess := env.fastLogin(t)

		unauthPending := env.doReq(http.MethodGet, "/api/v1/cluster/pending", nil, nil)
		require.Equal(t, http.StatusUnauthorized, unauthPending.Code)

		unauthApply := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, nil)
		require.Equal(t, http.StatusUnauthorized, unauthApply.Code)

		// Wrong methods -> 405
		wrongMethodPending := env.doReq(http.MethodPost, "/api/v1/cluster/pending", nil, sess)
		require.Equal(t, http.StatusMethodNotAllowed, wrongMethodPending.Code)
		wrongMethodApply := env.doReq(http.MethodGet, "/api/v1/cluster/apply", nil, sess)
		require.Equal(t, http.StatusMethodNotAllowed, wrongMethodApply.Code)

		// GET /api/v1/cluster/pending degrades to empty pending state when s.nodes == nil.
		okPending := env.doReq(http.MethodGet, "/api/v1/cluster/pending", nil, sess)
		require.Equal(t, http.StatusOK, okPending.Code, okPending.Body.String())
		var pendingResp clustersync.ClusterPendingChanges
		require.NoError(t, json.Unmarshal(okPending.Body.Bytes(), &pendingResp))
		assert.False(t, pendingResp.HasPending)
		assert.Equal(t, 0, pendingResp.PendingCount)
		assert.NotNil(t, pendingResp.Nodes)

		// POST /api/v1/cluster/apply fails closed with 503 when s.nodes == nil.
		apply503 := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, sess)
		require.Equal(t, http.StatusServiceUnavailable, apply503.Code)
	})

	t.Run("GET pending, CSRF on apply, 200 apply with audit + SSE, and 502 diagnostics", func(t *testing.T) {
		nc := NewMockNodeController(t)
		env := newTestEnv(t, func(cfg *Config) {
			cfg.Nodes = nc
		})
		sess := env.fastLogin(t)

		// Subscribe to SSE stream to observe cluster_pending notifications.
		ts := httptest.NewServer(env.srv)
		t.Cleanup(ts.Close)
		sseReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
		require.NoError(t, err)
		for _, c := range sess.cookies {
			sseReq.AddCookie(c)
		}
		sseResp, err := ts.Client().Do(sseReq)
		require.NoError(t, err)
		t.Cleanup(func() { _ = sseResp.Body.Close() })
		require.Equal(t, http.StatusOK, sseResp.StatusCode)

		eventCh := make(chan string, 16)
		go func() {
			sc := bufio.NewScanner(sseResp.Body)
			for sc.Scan() {
				line := sc.Text()
				if ev, ok := strings.CutPrefix(line, "event:"); ok {
					eventCh <- strings.TrimSpace(ev)
				}
			}
		}()

		// CSRF missing on POST /api/v1/cluster/apply -> 403
		noCSRFCookie := &clientSession{cookies: sess.cookies, csrf: ""}
		csrfRec := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, noCSRFCookie)
		require.Equal(t, http.StatusForbidden, csrfRec.Code)

		// Invalid non-empty JSON body -> 400
		badBody := env.doReq(http.MethodPost, "/api/v1/cluster/apply", map[string]any{"unexpected": true}, sess)
		require.Equal(t, http.StatusBadRequest, badBody.Code)

		// Structural node PATCH does NOT call SyncNode/ReconcileCluster and emits cluster_pending SSE.
		kp, err := xray.GenerateRealityKeypair()
		require.NoError(t, err)
		createdRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "pending-node",
			"agent_addr":          "10.250.0.88:9223",
			"public_ipv4":         "198.51.100.88",
			"reality_sni":         "pending.example.com",
			"reality_private_key": kp.PrivateKey,
			"reality_public_key":  kp.PublicKey,
			"reality_short_id":    kp.ShortID,
		}, sess)
		require.Equal(t, http.StatusCreated, createdRec.Code)
		var createdNode NodeDTO
		require.NoError(t, json.Unmarshal(createdRec.Body.Bytes(), &createdNode))

		patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(createdNode.ID, 10), map[string]any{
			"cover_tls_port": 9448,
		}, sess)
		require.Equal(t, http.StatusOK, patchRec.Code)

		// Verify GET /api/v1/cluster/pending returns the mock payload.
		expectedPending := &clustersync.ClusterPendingChanges{
			HasPending:      true,
			PendingCount:    1,
			DisruptiveCount: 1,
			Nodes: []clustersync.PendingNodeChange{
				{
					NodeID:      createdNode.ID,
					NodeName:    "pending-node",
					CoreType:    core.CoreTypeXray,
					RestartMode: clustersync.RestartModeRestart,
					Disruptive:  true,
					Reason:      clustersync.PendingReasonNotApplied,
				},
			},
		}
		nc.EXPECT().GetClusterPendingChanges(mock.Anything).Return(expectedPending, nil).Once()
		getRec := env.doReq(http.MethodGet, "/api/v1/cluster/pending", nil, sess)
		require.Equal(t, http.StatusOK, getRec.Code, getRec.Body.String())
		var gotPending clustersync.ClusterPendingChanges
		require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &gotPending))
		assert.True(t, gotPending.HasPending)
		assert.Equal(t, 1, gotPending.PendingCount)
		require.Len(t, gotPending.Nodes, 1)
		assert.Equal(t, "pending-node", gotPending.Nodes[0].NodeName)

		// 502 structured error diagnostics when ApplyClusterChanges fails (secrets scrubbed).
		nc.EXPECT().ApplyClusterChanges(mock.Anything).Return(nil, &clustersync.ReconcileError{
			NodeID:   createdNode.ID,
			NodeName: "pending-node",
			Stage:    clustersync.ReconcileStageApply,
			Reason:   "dial tcp timeout",
			Err:      errors.New("Authorization: Bearer super-secret-apply-token"),
		}).Once()
		failApply := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, sess)
		require.Equal(t, http.StatusBadGateway, failApply.Code, failApply.Body.String())
		assert.Contains(t, failApply.Body.String(), `"code":"reconcile_failed"`)
		assert.Contains(t, failApply.Body.String(), `"node_name":"pending-node"`)
		assert.Contains(t, failApply.Body.String(), `"reason":"dial tcp timeout"`)
		assert.NotContains(t, failApply.Body.String(), "super-secret-apply-token")

		// 200 success on ApplyClusterChanges records cluster.apply audit and broadcasts cluster_pending.
		nc.EXPECT().ApplyClusterChanges(mock.Anything).Return(&clustersync.ClusterApplyResult{
			AppliedNodes: []int64{createdNode.ID},
			AppliedCount: 1,
			Pending: &clustersync.ClusterPendingChanges{
				HasPending: false,
				Nodes:      []clustersync.PendingNodeChange{},
			},
		}, nil).Once()
		okApply := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, sess)
		require.Equal(t, http.StatusOK, okApply.Code, okApply.Body.String())
		var applyResp clustersync.ClusterApplyResult
		require.NoError(t, json.Unmarshal(okApply.Body.Bytes(), &applyResp))
		assert.Equal(t, 1, applyResp.AppliedCount)
		assert.Equal(t, []int64{createdNode.ID}, applyResp.AppliedNodes)
		assert.False(t, applyResp.Pending.HasPending)

		audits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "cluster.apply"})
		require.NoError(t, err)
		require.Len(t, audits, 1)

		// Expect at least one cluster_pending SSE event delivered.
		seenClusterPending := false
		deadline := time.After(2 * time.Second)
		for !seenClusterPending {
			select {
			case ev := <-eventCh:
				if ev == SSEEventClusterPending {
					seenClusterPending = true
				}
			case <-deadline:
				t.Fatal("timed out waiting for cluster_pending SSE event")
			}
		}
	})

	t.Run("partial apply 502 includes per-node report and writes partial cluster.apply audit", func(t *testing.T) {
		nc := NewMockNodeController(t)
		env := newTestEnv(t, func(cfg *Config) {
			cfg.Nodes = nc
		})
		sess := env.fastLogin(t)

		partialRes := &clustersync.ClusterApplyResult{
			AppliedNodes:        []int64{10},
			AppliedCount:        1,
			FailedNodes:         []int64{20},
			SkippedNodes:        []int64{30},
			RolledBackNodes:     []int64{5},
			RollbackFailedNodes: []int64{7},
		}
		nc.EXPECT().ApplyClusterChanges(mock.Anything).Return(partialRes, &clustersync.ReconcileError{
			NodeID:   20,
			NodeName: "exit-20",
			Stage:    clustersync.ReconcileStageApply,
			Reason:   "agent timeout",
			Err:      errors.New("dial tcp 10.250.0.20:9223: i/o timeout"),
		}).Once()

		rec := env.doReq(http.MethodPost, "/api/v1/cluster/apply", nil, sess)
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())

		var errEnv ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errEnv))
		assert.Equal(t, "reconcile_failed", errEnv.Code)
		assert.Equal(t, int64(20), errEnv.NodeID)
		assert.Equal(t, "exit-20", errEnv.NodeName)
		require.NotNil(t, errEnv.AppliedCount)
		assert.Equal(t, 1, *errEnv.AppliedCount)
		assert.Equal(t, []int64{10}, errEnv.AppliedNodes)
		assert.Equal(t, []int64{20}, errEnv.FailedNodes)
		assert.Equal(t, []int64{30}, errEnv.SkippedNodes)
		assert.Equal(t, []int64{5}, errEnv.RolledBackNodes)
		assert.Equal(t, []int64{7}, errEnv.RollbackFailedNodes)
		assert.Contains(t, rec.Body.String(), `"rolled_back_nodes":[5]`)
		assert.Contains(t, rec.Body.String(), `"rollback_failed_nodes":[7]`)

		audits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "cluster.apply"})
		require.NoError(t, err)
		require.Len(t, audits, 1, "partial apply with AppliedCount > 0 must record cluster.apply audit")
		assert.Contains(t, audits[0].MetaJSON, `"partial":true`)
		assert.Contains(t, audits[0].MetaJSON, `"applied_count":1`)
		assert.Contains(t, audits[0].MetaJSON, `"applied_nodes":"[10]"`)
		assert.Contains(t, audits[0].MetaJSON, `"failed_nodes":"[20]"`)
		assert.Contains(t, audits[0].MetaJSON, `"skipped_nodes":"[30]"`)
		assert.Contains(t, audits[0].MetaJSON, `"rolled_back_nodes":"[5]"`)
		assert.Contains(t, audits[0].MetaJSON, `"rollback_failed_nodes":"[7]"`)
	})
}

func TestTopologyChangedCallbackOnNonStructuralNodePatchAndGatewayFallback(t *testing.T) {
	t.Parallel()
	var topoInvalidations atomic.Int32
	env := newTestEnv(t, func(cfg *Config) {
		cfg.OnTopologyChanged = func() {
			topoInvalidations.Add(1)
		}
	})
	sess := env.fastLogin(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "topo-inv-node",
		"agent_addr":          "127.0.0.1:19801",
		"public_ipv4":         "198.51.100.181",
		"public_ipv6":         "2001:db8::181",
		"reality_sni":         "topo-inv.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"host_label_base":     "eu-1",
		"publish_ipv6":        false,
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var node NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &node))

	// Subscribe to SSE stream to verify non-structural edits do NOT emit spurious cluster_pending events.
	ts := httptest.NewServer(env.srv)
	t.Cleanup(ts.Close)
	sseReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	for _, c := range sess.cookies {
		sseReq.AddCookie(c)
	}
	sseResp, err := ts.Client().Do(sseReq)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sseResp.Body.Close() })
	require.Equal(t, http.StatusOK, sseResp.StatusCode)

	eventCh := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			if ev, ok := strings.CutPrefix(sc.Text(), "event:"); ok {
				eventCh <- strings.TrimSpace(ev)
			}
		}
	}()

	// 1. Non-structural PATCH updating publish_ipv6 -> MUST invoke OnTopologyChanged without cluster_pending SSE.
	topoInvalidations.Store(0)
	recV6 := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"publish_ipv6": true,
	}, sess)
	require.Equal(t, http.StatusOK, recV6.Code, recV6.Body.String())
	assert.Equal(t, int32(1), topoInvalidations.Load(), "publish_ipv6 edit must invalidate topology cache")

	// 2. Non-structural PATCH updating host_label_base -> MUST invoke OnTopologyChanged without cluster_pending SSE.
	recLabel := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"host_label_base": "eu-west",
	}, sess)
	require.Equal(t, http.StatusOK, recLabel.Code, recLabel.Body.String())
	assert.Equal(t, int32(2), topoInvalidations.Load(), "host_label_base edit must invalidate topology cache")

	// Drain any events briefly and assert no cluster_pending SSE event was emitted by non-structural node patches.
	deadline := time.After(80 * time.Millisecond)
drainLoop:
	for {
		select {
		case ev := <-eventCh:
			assert.NotEqual(t, SSEEventClusterPending, ev, "non-structural node patch must not emit spurious cluster_pending SSE")
		case <-deadline:
			break drainLoop
		}
	}

	// 3. POST /api/v1/gateways fallback path (s.gateways == nil) -> MUST invoke OnTopologyChanged.
	recGW := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "fallback-gw",
		"raw_config": "socks5://u:p@203.0.113.181:1080",
	}, sess)
	require.Equal(t, http.StatusCreated, recGW.Code, recGW.Body.String())
	assert.Equal(t, int32(3), topoInvalidations.Load(), "gateway fallback create must invalidate topology cache")
}

func TestPatchNodeFallbackGraphAllowsRawModeHAProxyPeerWithCustomL4Rules(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t) // s.nodes == nil -> exercises Server.validateCandidateClusterGraph
	sess := env.fastLogin(t)
	ctx := context.Background()

	seedExit := func(name, agentAddr, ipv4, wgIP string) *store.Node {
		kp, err := xray.GenerateRealityKeypair()
		require.NoError(t, err)
		n := &store.Node{
			Name:             name,
			AgentAddr:        agentAddr,
			PublicIPv4:       ipv4,
			WGIP:             wgIP,
			CoreType:         core.CoreTypeXray,
			RealitySNI:       "srv-raw-dup.example.com",
			RealityPublicKey: kp.PublicKey,
			RealityShortID:   kp.ShortID,
			Enabled:          true,
		}
		require.NoError(t, env.st.CreateNode(ctx, n))
		return n
	}

	exit1 := seedExit("srv-raw-exit-1", "127.0.0.1:19811", "198.51.100.191", "10.250.0.191")
	exit2 := seedExit("srv-raw-exit-2", "127.0.0.1:19812", "198.51.100.192", "10.250.0.192")

	haNode := &store.Node{
		Name:       "srv-raw-ha",
		AgentAddr:  "127.0.0.1:19810",
		PublicIPv4: "198.51.100.190",
		WGIP:       "10.250.0.190",
		CoreType:   core.CoreTypeHAProxy,
		ConfigMode: core.ConfigModeRaw,
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, haNode))

	require.NoError(t, env.st.CreateChain(ctx, &store.Chain{
		Name: "srv-raw-c1", EntryPort: 443, EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit1.ID, TransitFamily: "ipv4", TransitUUID: "11111111-1111-4111-8111-111111111111"},
		},
	}))
	require.NoError(t, env.st.CreateChain(ctx, &store.Chain{
		Name: "srv-raw-c2", EntryPort: 443, EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit2.ID, TransitFamily: "ipv4", TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}))

	// Patching exit1 triggers Server.validateCandidateClusterGraph; it must preserve raw-mode HAProxy
	// ConfigMode honestly instead of rejecting duplicate SNI on :443.
	rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(exit1.ID, 10), map[string]any{
		"cover_tls_port": 9446,
	}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}
