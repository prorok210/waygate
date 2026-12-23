package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server/gen"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestPR11_AccessGroupsBulkDevicesSearchAndChainValidate(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t)
	st := env.st
	_, ownerSess := createAdminSessionWithRole(t, env, "pr11-owner", "OwnerStrongPass!123", auth.RoleOwner)
	_, viewerSess := createAdminSessionWithRole(t, env, "pr11-viewer", "ViewerStrongPass!123", auth.RoleViewer)

	// Seed node, disabled node, chains, and user.
	node := &store.Node{
		Name:             "eu-edge-1",
		AgentAddr:        "198.51.100.11:9223",
		PublicIPv4:       "198.51.100.11",
		PublicDomain:     "eu-edge-1.example.com",
		CoreType:         "xray",
		RealitySNI:       "cdn.example.com",
		RealityPublicKey: "test-pub-key-1",
		RealityShortID:   "01020304",
		Enabled:          true,
	}
	require.NoError(t, st.CreateNode(ctx, node))
	disabledNode := &store.Node{
		Name:             "eu-disabled",
		AgentAddr:        "198.51.100.12:9223",
		PublicIPv4:       "198.51.100.12",
		CoreType:         "xray",
		RealitySNI:       "cdn2.example.com",
		RealityPublicKey: "test-pub-key-2",
		RealityShortID:   "01020305",
		Enabled:          false,
	}
	require.NoError(t, st.CreateNode(ctx, disabledNode))

	chain1 := &store.Chain{
		Name:       "eu-direct",
		Label:      "EU Direct",
		EntryPort:  443,
		EgressMode: "direct",
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}
	require.NoError(t, st.CreateChain(ctx, chain1))
	chain2 := &store.Chain{
		Name:       "eu-alt",
		Label:      "EU Alt",
		EntryPort:  8443,
		EgressMode: "direct",
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}
	require.NoError(t, st.CreateChain(ctx, chain2))

	user := &store.User{Username: "squad_user", DisplayName: "Squad Member", Status: "active"}
	require.NoError(t, st.CreateUser(ctx, user))

	// 1. Access Groups CRUD + RBAC + 409 delete protection.
	viewerCreate := env.doReq(http.MethodPost, "/api/v1/access-groups", map[string]any{
		"name": "blocked-viewer",
	}, viewerSess)
	assert.Equal(t, http.StatusForbidden, viewerCreate.Code)

	createGRec := env.doReq(http.MethodPost, "/api/v1/access-groups", map[string]any{
		"name":                        "gold-squad",
		"description":                 "Primary routing squad",
		"default_traffic_limit_bytes": int64(25 << 30),
		"default_reset_strategy":      "month",
		"chain_ids":                   []int64{chain1.ID},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, createGRec.Code, createGRec.Body.String())
	var ag gen.AccessGroupDTO
	require.NoError(t, json.Unmarshal(createGRec.Body.Bytes(), &ag))
	assert.Equal(t, "gold-squad", ag.Name)
	assert.Equal(t, []int64{chain1.ID}, ag.ChainIds)

	listGRec := env.doReq(http.MethodGet, "/api/v1/access-groups", nil, viewerSess)
	require.Equal(t, http.StatusOK, listGRec.Code)

	// Create two subscriptions; sub1 attaches to gold-squad and inherits defaults + chain1.
	sub1Rec := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id":         user.ID,
		"name":            "phone",
		"access_group_id": ag.Id,
		"max_devices":     2,
		"hwid_mode":       "enforce",
	}, ownerSess)
	require.Equal(t, http.StatusCreated, sub1Rec.Code, sub1Rec.Body.String())
	var sub1 SubscriptionDTO
	require.NoError(t, json.Unmarshal(sub1Rec.Body.Bytes(), &sub1))
	require.NotNil(t, sub1.AccessGroupID)
	assert.Equal(t, ag.Id, *sub1.AccessGroupID)
	assert.Equal(t, "gold-squad", sub1.AccessGroupName)
	assert.Equal(t, int64(25<<30), sub1.TrafficLimitBytes)
	assert.Equal(t, "month", sub1.TrafficResetStrategy)
	assert.Equal(t, []int64{chain1.ID}, sub1.EffectiveChainIDs)
	assert.Empty(t, sub1.ChainIDs)

	sub2Rec := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": user.ID,
		"name":    "laptop",
	}, ownerSess)
	require.Equal(t, http.StatusCreated, sub2Rec.Code, sub2Rec.Body.String())
	var sub2 SubscriptionDTO
	require.NoError(t, json.Unmarshal(sub2Rec.Body.Bytes(), &sub2))

	// Deleting assigned group returns 409 Conflict.
	delConflict := env.doReq(http.MethodDelete, "/api/v1/access-groups/"+strconv.FormatInt(ag.Id, 10), nil, ownerSess)
	assert.Equal(t, http.StatusConflict, delConflict.Code)

	// Updating group's chains propagates to effective_chain_ids and SubProvider.
	patchGRec := env.doReq(http.MethodPatch, "/api/v1/access-groups/"+strconv.FormatInt(ag.Id, 10), map[string]any{
		"chain_ids": []int64{chain1.ID, chain2.ID},
	}, ownerSess)
	require.Equal(t, http.StatusOK, patchGRec.Code, patchGRec.Body.String())

	getSub1 := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10), nil, ownerSess)
	require.Equal(t, http.StatusOK, getSub1.Code)
	require.NoError(t, json.Unmarshal(getSub1.Body.Bytes(), &sub1))
	assert.Equal(t, []int64{chain1.ID, chain2.ID}, sub1.EffectiveChainIDs)

	subProv, err := clustersync.NewSubProvider(clustersync.SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "s",
	})
	require.NoError(t, err)
	prof, err := subProv.GetProfileByToken(ctx, sub1.SubToken)
	require.NoError(t, err)
	require.Len(t, prof.Endpoints, 2)

	// Verify cluster snapshot reflects updated access group chains immediately for pending/sync compilation.
	snap, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, snap.AccessGroupChains)
	foundGroupChain := false
	for _, link := range snap.AccessGroupChains {
		if link.GroupID == ag.Id && link.ChainID == chain2.ID {
			foundGroupChain = true
		}
	}
	assert.True(t, foundGroupChain, "updated access group chain must appear in cluster snapshot")

	// 2. Bounded Bulk Operations (>200 -> 400, plus all 5 actions).
	tooMany := make([]int64, 201)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	tooManyRec := env.doReq(http.MethodPost, "/api/v1/subscriptions/bulk", map[string]any{
		"subscription_ids": tooMany,
		"action":           "reset_traffic",
	}, ownerSess)
	assert.Equal(t, http.StatusBadRequest, tooManyRec.Code)

	require.NoError(t, st.AddSubscriptionTraffic(ctx, sub1.ID, 5000))
	for _, payload := range []map[string]any{
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "assign_access_group", "access_group_id": ag.Id},
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "set_chains", "chain_ids": []int64{chain2.ID}},
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "extend_expiry_days", "extend_days": 30},
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "reset_traffic"},
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "set_status", "status": "disabled"},
		{"subscription_ids": []int64{sub1.ID, sub2.ID}, "action": "set_status", "status": "active"},
	} {
		rec := env.doReq(http.MethodPost, "/api/v1/subscriptions/bulk", payload, ownerSess)
		require.Equal(t, http.StatusOK, rec.Code, "payload=%v body=%s", payload, rec.Body.String())
	}

	missingRec := env.doReq(http.MethodPost, "/api/v1/subscriptions/bulk", map[string]any{
		"subscription_ids": []int64{sub1.ID, 999999},
		"action":           "set_status",
		"status":           "disabled",
	}, ownerSess)
	assert.Equal(t, http.StatusNotFound, missingRec.Code)

	// 3. HWID Device listing & deletion (never leaks raw HWID).
	rawHWID := "raw-device-secret-token-xyz"
	sum := sha256.Sum256([]byte(rawHWID))
	hashHex := hex.EncodeToString(sum[:])
	_, err = st.CheckAndRecordSubscriptionDevice(ctx, sub1.SubToken, hashHex, hashHex[:8], "iPhone", "Happ/1.0", time.Now().UTC())
	require.NoError(t, err)
	// Simulate lowering max_devices after two devices are bound: repeat fetch stays allowed but still flags Exceeded.
	sum2 := sha256.Sum256([]byte("second-device-secret"))
	hashHex2 := hex.EncodeToString(sum2[:])
	_, err = st.CheckAndRecordSubscriptionDevice(ctx, sub1.SubToken, hashHex2, hashHex2[:8], "iPad", "Happ/1.0", time.Now().UTC())
	require.NoError(t, err)
	maxOne := 1
	patchMaxRec := env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10), map[string]any{
		"max_devices": maxOne,
		"hwid_mode":   "warn",
	}, ownerSess)
	require.Equal(t, http.StatusOK, patchMaxRec.Code, patchMaxRec.Body.String())
	repeatRes, err := st.CheckAndRecordSubscriptionDevice(ctx, sub1.SubToken, hashHex, hashHex[:8], "iPhone", "Happ/1.0", time.Now().UTC())
	require.NoError(t, err)
	assert.True(t, repeatRes.Allowed)
	assert.True(t, repeatRes.Exceeded, "already-bound device must still emit exceeded signal when total > max_devices")
	require.NoError(t, st.DeleteSubscriptionDevice(ctx, sub1.ID, repeatRes.Device.ID))
	devsAfter, err := st.ListSubscriptionDevices(ctx, sub1.ID)
	require.NoError(t, err)
	for _, d := range devsAfter {
		require.NoError(t, st.DeleteSubscriptionDevice(ctx, sub1.ID, d.ID))
	}
	_, err = st.CheckAndRecordSubscriptionDevice(ctx, sub1.SubToken, hashHex, hashHex[:8], "iPhone", "Happ/1.0", time.Now().UTC())
	require.NoError(t, err)

	devListRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10)+"/devices", nil, viewerSess)
	require.Equal(t, http.StatusOK, devListRec.Code, devListRec.Body.String())
	assert.NotContains(t, devListRec.Body.String(), rawHWID)
	assert.NotContains(t, devListRec.Body.String(), hashHex)
	var devResp gen.SubscriptionDevicesResponse
	require.NoError(t, json.Unmarshal(devListRec.Body.Bytes(), &devResp))
	require.Len(t, devResp.Items, 1)
	assert.Equal(t, hashHex[:8], devResp.Items[0].HwidPrefix)

	delDevRec := env.doReq(http.MethodDelete, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10)+"/devices/"+strconv.FormatInt(devResp.Items[0].Id, 10), nil, ownerSess)
	require.Equal(t, http.StatusOK, delDevRec.Code)

	// 4. Server-side search with PAT scope isolation.
	stepUpRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerStrongPass!123"}, ownerSess)
	require.Equal(t, http.StatusOK, stepUpRec.Code, stepUpRec.Body.String())
	patNodesRec := env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":   "nodes-only-pat",
		"scopes": []string{auth.ScopeReadNodes},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, patNodesRec.Code, patNodesRec.Body.String())
	var patNodes struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(patNodesRec.Body.Bytes(), &patNodes))

	searchPAT := env.doBearer(http.MethodGet, "/api/v1/search?q=eu&limit=5", patNodes.Token, nil)
	require.Equal(t, http.StatusOK, searchPAT.Code, searchPAT.Body.String())
	var sr gen.SearchResponse
	require.NoError(t, json.Unmarshal(searchPAT.Body.Bytes(), &sr))
	assert.NotEmpty(t, sr.Nodes)
	assert.Empty(t, sr.Chains, "nodes-only PAT must not receive chains")
	assert.Empty(t, sr.Users, "nodes-only PAT must not receive users")

	searchViewer := env.doReq(http.MethodGet, "/api/v1/search?q=eu&limit=5", nil, viewerSess)
	require.Equal(t, http.StatusOK, searchViewer.Code)
	require.NoError(t, json.Unmarshal(searchViewer.Body.Bytes(), &sr))
	assert.NotEmpty(t, sr.Nodes)
	assert.NotEmpty(t, sr.Chains)

	// 5. Chain validate dry-run.
	valBad := env.doReq(http.MethodPost, "/api/v1/chains/validate", map[string]any{
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": disabledNode.ID},
		},
	}, viewerSess)
	require.Equal(t, http.StatusOK, valBad.Code, valBad.Body.String())
	var badResp gen.ValidateChainResponse
	require.NoError(t, json.Unmarshal(valBad.Body.Bytes(), &badResp))
	assert.False(t, badResp.Valid)
	require.NotEmpty(t, badResp.Issues)
	require.NotNil(t, badResp.Issues[0].HopIndex)
	assert.Equal(t, 0, *badResp.Issues[0].HopIndex)

	valGood := env.doReq(http.MethodPost, "/api/v1/chains/validate", map[string]any{
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": node.ID},
		},
	}, viewerSess)
	require.Equal(t, http.StatusOK, valGood.Code, valGood.Body.String())
	var goodResp gen.ValidateChainResponse
	require.NoError(t, json.Unmarshal(valGood.Body.Bytes(), &goodResp))
	assert.True(t, goodResp.Valid)
	assert.NotEmpty(t, goodResp.Issues, "expected single-hop direct warning")
	assert.Equal(t, gen.Warning, goodResp.Issues[0].Severity)
}
