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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

func TestClusterPendingAndApplyEndpoints(t *testing.T) {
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
}
