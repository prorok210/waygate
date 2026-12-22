package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

type spyMirrorCacheService struct {
	mu           sync.Mutex
	invalidated  []string
	onInvalidate func(token string)
}

func (m *spyMirrorCacheService) ListMirrors(context.Context, store.MirrorFilter) ([]store.SubscriptionMirror, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) GetMirror(context.Context, int64) (*store.SubscriptionMirror, error) {
	return nil, store.ErrNotFound
}
func (m *spyMirrorCacheService) PreflightMirror(context.Context, clustersync.MirrorPreflightInput) (*clustersync.MirrorPreflightResult, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) CreateMirror(context.Context, clustersync.CreateMirrorInput) (*store.SubscriptionMirror, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) UpdateMirror(context.Context, int64, clustersync.UpdateMirrorInput) (*store.SubscriptionMirror, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) DeleteMirror(context.Context, int64, bool) error { return nil }
func (m *spyMirrorCacheService) CheckMirror(context.Context, int64) (*store.SubscriptionMirror, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) RenewMirror(context.Context, int64) (*store.SubscriptionMirror, error) {
	return nil, nil
}
func (m *spyMirrorCacheService) ReconcileNode(context.Context, int64) error { return nil }
func (m *spyMirrorCacheService) OnNodeChanged(context.Context, int64)       {}

func (m *spyMirrorCacheService) InvalidateTokenCache(token string) {
	m.mu.Lock()
	m.invalidated = append(m.invalidated, token)
	cb := m.onInvalidate
	m.mu.Unlock()
	if cb != nil {
		cb(token)
	}
}

func (m *spyMirrorCacheService) snapshot() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.invalidated))
	copy(out, m.invalidated)
	return out
}

type spyLiveSyncNodes struct {
	NodeController
	mu        sync.Mutex
	syncCalls int
	onSync    func(ctx context.Context) error
}

func (n *spyLiveSyncNodes) SyncUsersLive(ctx context.Context) error {
	n.mu.Lock()
	n.syncCalls++
	cb := n.onSync
	n.mu.Unlock()
	if cb != nil {
		return cb(ctx)
	}
	return nil
}
func (n *spyLiveSyncNodes) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.syncCalls
}

func TestSubscriptionRotateTokenTwoModeAndMirrorInvalidation(t *testing.T) {
	t.Parallel()

	mirrorSpy := &spyMirrorCacheService{}
	nodesSpy := &spyLiveSyncNodes{}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mirrorSpy
		cfg.Nodes = nodesSpy
	})
	sess := env.fastLogin(t)

	// Create a user, a node, and two chains bound to one subscription.
	ctx := context.Background()
	nodeRec := &store.Node{
		Name:           "exit-rot-1",
		CoreType:       "xray",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-rot-1",
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(ctx, nodeRec))

	// Two colliding chains on the same (entry_node, entry_port=443) verify both shared VLESS UUID
	// reuse on chain 1 and distinct fresh client_uuid allocation on chain 2 across full rotation.
	c1 := &store.Chain{
		Name: "chain-rot-1", Enabled: true, EntryPort: 443,
		Hops: []store.ChainHop{{HopOrder: 0, NodeID: &nodeRec.ID}},
	}
	c2 := &store.Chain{
		Name: "chain-rot-2", Enabled: true, EntryPort: 443,
		Hops: []store.ChainHop{{HopOrder: 0, NodeID: &nodeRec.ID}},
	}
	require.NoError(t, env.st.CreateChain(ctx, c1))
	require.NoError(t, env.st.CreateChain(ctx, c2))

	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "alice_rot",
		"initial_subscription": map[string]any{
			"name":      "main",
			"chain_ids": []int64{c1.ID, c2.ID},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, uRec.Code, uRec.Body.String())
	var created struct {
		ID            int64             `json:"id"`
		Subscriptions []SubscriptionDTO `json:"subscriptions"`
	}
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &created))
	require.Len(t, created.Subscriptions, 1)
	sub0 := created.Subscriptions[0]
	require.Len(t, sub0.Chains, 2)
	sidStr := strconv.FormatInt(sub0.ID, 10)
	syncBefore := nodesSpy.count()

	// 1. Link-only rotation (rotate_credentials=false): rotates sub_token only, keeps VLESS UUID & chain client_uuids,
	// does NOT trigger live sync, DOES invalidate old token in mirror cache.
	recFalse := env.doReq(http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", map[string]any{
		"rotate_credentials": false,
	}, sess)
	require.Equal(t, http.StatusOK, recFalse.Code, recFalse.Body.String())
	var sub1 SubscriptionDTO
	require.NoError(t, json.Unmarshal(recFalse.Body.Bytes(), &sub1))
	assert.NotEqual(t, sub0.SubToken, sub1.SubToken)
	assert.Equal(t, sub0.VLESSUUID, sub1.VLESSUUID)
	assert.Equal(t, sub0.Chains[0].ClientUUID, sub1.Chains[0].ClientUUID)
	assert.Equal(t, sub0.Chains[1].ClientUUID, sub1.Chains[1].ClientUUID)
	assert.Equal(t, syncBefore, nodesSpy.count(), "link-only rotation must not trigger node live user sync")
	assert.Contains(t, mirrorSpy.snapshot(), sub0.SubToken)

	// 2. Default full rotation (omitted body -> rotate_credentials=true): rotates sub_token + vless_uuid + all chain client_uuids,
	// triggers live user sync, and invalidates old token in mirror cache.
	recDefault := env.doReq(http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", nil, sess)
	require.Equal(t, http.StatusOK, recDefault.Code, recDefault.Body.String())
	var sub2 SubscriptionDTO
	require.NoError(t, json.Unmarshal(recDefault.Body.Bytes(), &sub2))
	assert.NotEqual(t, sub1.SubToken, sub2.SubToken)
	assert.NotEqual(t, sub1.VLESSUUID, sub2.VLESSUUID)
	assert.NotEqual(t, sub1.Chains[0].ClientUUID, sub2.Chains[0].ClientUUID)
	assert.NotEqual(t, sub1.Chains[1].ClientUUID, sub2.Chains[1].ClientUUID)
	assert.Equal(t, sub2.VLESSUUID, sub2.Chains[0].ClientUUID, "first chain reuses rotated vless_uuid")
	assert.NotEqual(t, sub2.Chains[0].ClientUUID, sub2.Chains[1].ClientUUID, "colliding chain receives distinct rotated client_uuid")
	assert.NotEqual(t, sub2.VLESSUUID, sub2.Chains[1].ClientUUID)
	assert.Equal(t, syncBefore+1, nodesSpy.count(), "full credential rotation must trigger live user sync")
	assert.Contains(t, mirrorSpy.snapshot(), sub1.SubToken)

	// 3. Disabling, expiring, and deleting subscriptions invalidate mirror caches immediately.
	recDisable := env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"status": "disabled",
	}, sess)
	require.Equal(t, http.StatusOK, recDisable.Code)
	assert.Contains(t, mirrorSpy.snapshot(), sub2.SubToken)

	// Re-enable then expire via past expire_at.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"status": "active",
	}, sess).Code)
	past := env.now.UTC().Add(-time.Hour).Format(time.RFC3339)
	recExpire := env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"expire_at": past,
	}, sess)
	require.Equal(t, http.StatusOK, recExpire.Code)

	// Delete subscription -> invalidates mirror cache.
	recDel := env.doReq(http.MethodDelete, "/api/v1/subscriptions/"+sidStr, nil, sess)
	require.Equal(t, http.StatusOK, recDel.Code)

	// Verify mirror invalidations fired for sub2 on disable, expire, and delete (at least 3 times).
	countSub2 := 0
	for _, tok := range mirrorSpy.snapshot() {
		if tok == sub2.SubToken {
			countSub2++
		}
	}
	assert.GreaterOrEqual(t, countSub2, 3, "disable, expire, and delete must each trigger mirror cache invalidation")

	// Verify audit log never leaks rotated tokens or UUIDs.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=100", nil, sess)
	assertNoSecretLeak(t, "rotate-token audit", auditRec.Body.String(),
		sub0.SubToken, sub1.SubToken, sub2.SubToken,
		sub0.VLESSUUID, sub2.VLESSUUID,
		sub0.Chains[0].ClientUUID, sub2.Chains[0].ClientUUID,
	)
}

func TestMirrorInvalidationPrecedesLiveUserSyncAndTriggersOnBindingsChange(t *testing.T) {
	t.Parallel()

	var (
		eventsMu sync.Mutex
		events   []string
	)
	record := func(ev string) {
		eventsMu.Lock()
		events = append(events, ev)
		eventsMu.Unlock()
	}
	resetEvents := func() {
		eventsMu.Lock()
		events = nil
		eventsMu.Unlock()
	}
	snapshotEvents := func() []string {
		eventsMu.Lock()
		defer eventsMu.Unlock()
		return append([]string(nil), events...)
	}

	mirrorSpy := &spyMirrorCacheService{
		onInvalidate: func(token string) { record("invalidate:" + token) },
	}
	nodesSpy := &spyLiveSyncNodes{
		onSync: func(context.Context) error {
			record("sync_users_live")
			return nil
		},
	}

	env := newTestEnv(t, func(cfg *Config) {
		cfg.Mirrors = mirrorSpy
		cfg.Nodes = nodesSpy
	})
	sess := env.fastLogin(t)

	ctx := context.Background()
	nodeRec := &store.Node{
		Name:           "exit-order-1",
		CoreType:       "xray",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-order-1",
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(ctx, nodeRec))

	c1 := &store.Chain{
		Name: "chain-order-1", Enabled: true, EntryPort: 443,
		Hops: []store.ChainHop{{HopOrder: 0, NodeID: &nodeRec.ID}},
	}
	c2 := &store.Chain{
		Name: "chain-order-2", Enabled: true, EntryPort: 8443,
		Hops: []store.ChainHop{{HopOrder: 0, NodeID: &nodeRec.ID}},
	}
	require.NoError(t, env.st.CreateChain(ctx, c1))
	require.NoError(t, env.st.CreateChain(ctx, c2))

	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "order_user",
		"initial_subscription": map[string]any{
			"name":      "main",
			"chain_ids": []int64{c1.ID},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, uRec.Code, uRec.Body.String())
	var created struct {
		ID            int64             `json:"id"`
		Subscriptions []SubscriptionDTO `json:"subscriptions"`
	}
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &created))
	require.Len(t, created.Subscriptions, 1)
	sub0 := created.Subscriptions[0]
	sidStr := strconv.FormatInt(sub0.ID, 10)

	// 1. PATCH with chain_ids change (bindingsChanged=true) on active subscription MUST
	//    invalidate mirror token cache BEFORE synchronous SyncUsersLive!
	resetEvents()
	patchResp := env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"chain_ids": []int64{c1.ID, c2.ID},
	}, sess)
	require.Equal(t, http.StatusOK, patchResp.Code, patchResp.Body.String())
	assert.Equal(t, []string{"invalidate:" + sub0.SubToken, "sync_users_live"}, snapshotEvents())

	// 2. POST /rotate-token MUST invalidate old token BEFORE synchronous SyncUsersLive!
	resetEvents()
	rotResp := env.doReq(http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", nil, sess)
	require.Equal(t, http.StatusOK, rotResp.Code, rotResp.Body.String())
	var sub1 SubscriptionDTO
	require.NoError(t, json.Unmarshal(rotResp.Body.Bytes(), &sub1))
	assert.Equal(t, []string{"invalidate:" + sub0.SubToken, "sync_users_live"}, snapshotEvents())

	// 3. DELETE subscription MUST invalidate mirror token cache BEFORE synchronous SyncUsersLive!
	resetEvents()
	delResp := env.doReq(http.MethodDelete, "/api/v1/subscriptions/"+sidStr, nil, sess)
	require.Equal(t, http.StatusOK, delResp.Code, delResp.Body.String())
	assert.Equal(t, []string{"invalidate:" + sub1.SubToken, "sync_users_live"}, snapshotEvents())
}
