package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

func TestUniversalNodesValidationAndChainConflicts(t *testing.T) {
	mockNC := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = mockNC
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Conflicting behind_sni_mux and exit_sni_mux -> 400 Bad Request.
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "bad-mux-node",
		"agent_addr":     "10.250.0.1:9223",
		"exit_sni_mux":   true,
		"behind_sni_mux": false,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Public IP rejected as wg_ip -> 400 Bad Request.
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "bad-wg-node",
		"agent_addr":  "10.250.0.1:9223",
		"public_ipv4": "198.51.100.1",
		"wg_ip":       "198.51.100.2",
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Omitted role defaults to "node"; behind_sni_mux syncs with exit_sni_mux.
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "u-entry",
		"agent_addr":     "10.250.0.1:9223",
		"public_ipv4":    "198.51.100.10",
		"public_ipv6":    "2001:db8::10",
		"publish_ipv6":   true,
		"wg_ip":          "10.250.0.1",
		"behind_sni_mux": true,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var entry NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &entry))
	assert.Equal(t, xray.RoleNode, entry.Role)
	assert.True(t, entry.PublishIPv6)
	assert.Equal(t, "10.250.0.1", entry.WGIP)
	assert.True(t, entry.ExitSNIMux)
	assert.True(t, entry.BehindSNIMux)

	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "u-exit",
		"role":        "node",
		"agent_addr":  "10.250.0.2:9223",
		"public_ipv4": "203.0.113.20",
		"public_ipv6": "2001:db8::20",
		"wg_ip":       "10.250.0.2",
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var exit NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exit))

	// Create an enabled 2-hop chain using wg0 transit -> both nodes need wg_ip and enabled=true.
	chain := &store.Chain{
		Name:       "wg-chain",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: entry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: exit.ID, TransitFamily: xray.TransitFamilyWG0, TransitUUID: "11111111-2222-4333-8444-555555555555"},
		},
	}
	require.NoError(t, env.st.CreateChain(ctx, chain))

	// Disabling node referenced by enabled chain -> 409 Conflict.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(exit.ID, 10), map[string]any{
		"enabled": false,
	}, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Clearing wg_ip required by wg0 transit edge on hop 1 -> 409 Conflict.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(exit.ID, 10), map[string]any{
		"wg_ip": "",
	}, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Clearing all public IPs from hop 0 entry node of enabled chain -> 409 Conflict.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(entry.ID, 10), map[string]any{
		"public_ipv4": "",
		"public_ipv6": "",
	}, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Deleting node referenced by chain -> 409 Conflict.
	rec = env.doReq(http.MethodDelete, "/api/v1/nodes/"+strconv.FormatInt(exit.ID, 10), nil, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestGatewaysCRUDConflictAndSecretRedaction(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Fallback CRUD works cleanly with SSRF protection and secret-free DTO/audit.
	rawBad := "vless://11111111-2222-4333-8444-555555555555@127.0.0.1:443?type=tcp"
	rec := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "loopback-gw",
		"raw_config": rawBad,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	const secretUUID = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	rawGood := "vless://" + secretUUID + "@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW1"
	rec = env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "gw-one",
		"raw_config": rawGood,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), secretUUID)

	var gw GatewayDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &gw))
	assert.Equal(t, "gw-one", gw.Name)
	assert.Equal(t, "vless", gw.Protocol)

	// Attach a node and a chain referencing the gateway -> delete returns 409 Conflict.
	node := &store.Node{Name: "gw-node", Role: xray.RoleNode, AgentAddr: "10.250.0.5:9223", PublicIPv4: "198.51.100.5", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))
	gwID := gw.ID
	ch := &store.Chain{
		Name:       "gw-chain",
		EgressMode: xray.ChainModeGateway,
		GatewayID:  &gwID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: node.ID, TransitFamily: xray.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, ch))

	rec = env.doReq(http.MethodDelete, "/api/v1/gateways/"+strconv.FormatInt(gw.ID, 10), nil, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Audit log must never contain the gateway secret UUID.
	audits, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 20})
	require.NoError(t, err)
	for _, a := range audits {
		assert.NotContains(t, a.MetaJSON, secretUUID)
	}

	require.NoError(t, env.st.DeleteChain(ctx, ch.ID))
	rec = env.doReq(http.MethodDelete, "/api/v1/gateways/"+strconv.FormatInt(gw.ID, 10), nil, sess)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestSubscriptionChainBindingUUIDAllocationAndLegacyCompat(t *testing.T) {
	liveSyncNC := &mockLiveSyncNodeController{MockNodeController: NewMockNodeController(t)}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = liveSyncNC
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{Name: "sub-n1", Role: xray.RoleRelay, AgentAddr: "10.250.0.10:9223", PublicIPv4: "198.51.100.10", Enabled: true}
	n2 := &store.Node{Name: "sub-n2", Role: xray.RoleExit, AgentAddr: "10.250.0.11:9223", PublicIPv4: "203.0.113.11", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	slot0 := 0
	slot1 := 1
	// Two chains sharing entry node n1 on effective port 443 (0 == 443).
	cSlot0 := &store.Chain{
		Name:       "c-slot0",
		Label:      "Slot 0 Route",
		EntryPort:  0,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		LegacySlot: &slot0,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555501"},
		},
	}
	cSlot1 := &store.Chain{
		Name:       "c-slot1",
		Label:      "Slot 1 Route",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		LegacySlot: &slot1,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555502"},
		},
	}
	cDirect := &store.Chain{
		Name:       "c-direct",
		Label:      "Direct Exit",
		EntryPort:  0,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, cSlot0))
	require.NoError(t, env.st.CreateChain(ctx, cSlot1))
	require.NoError(t, env.st.CreateChain(ctx, cDirect))

	// Unknown chain_ids fails closed with 400 and leaves DB clean.
	rec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "bad-chain-user",
		"initial_subscription": map[string]any{
			"chain_ids": []int64{99999},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Explicit chain_ids binding on colliding (entry_node=n1, port=443) chains allocates distinct client_uuids!
	syncCallsBefore := liveSyncNC.liveSyncCalls
	rec = env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "multi-chain-alice",
		"initial_subscription": map[string]any{
			"name":      "laptop",
			"chain_ids": []int64{cSlot0.ID, cSlot1.ID, cDirect.ID},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var alice UserDetailDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &alice))
	require.Len(t, alice.Subscriptions, 1)
	sub1 := alice.Subscriptions[0]
	assert.Equal(t, []int64{cSlot0.ID, cSlot1.ID, cDirect.ID}, sub1.ChainIDs)
	require.Len(t, sub1.Chains, 3)

	uuidByChain := make(map[int64]string, 3)
	for _, b := range sub1.Chains {
		uuidByChain[b.ChainID] = b.ClientUUID
	}
	assert.Equal(t, sub1.VLESSUUID, uuidByChain[cSlot0.ID], "first colliding chain reuses sub.VLESSUUID")
	assert.NotEqual(t, uuidByChain[cSlot0.ID], uuidByChain[cSlot1.ID], "second chain on same (node,port) gets fresh UUID")
	assert.Equal(t, sub1.VLESSUUID, uuidByChain[cDirect.ID], "distinct entry node reuses sub.VLESSUUID")

	// Legacy compat shim: creating subscription via assigned_slot + allow_direct auto-binds legacy_slot + 1-hop direct chains!
	rec = env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id":       alice.ID,
		"name":          "phone-legacy",
		"assigned_slot": 1,
		"allow_direct":  true,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var sub2 SubscriptionDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub2))
	assert.Equal(t, []int64{cSlot1.ID, cDirect.ID}, sub2.ChainIDs)

	// Patch allow_direct=false unbinds 1-hop direct chain while keeping legacy_slot=1 chain.
	rec = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(sub2.ID, 10), map[string]any{
		"allow_direct": false,
	}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub2))
	assert.Equal(t, []int64{cSlot1.ID}, sub2.ChainIDs)

	// Explicit chain_ids patching preserves unchanged chain client_uuid.
	rec = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10), map[string]any{
		"chain_ids": []int64{cSlot0.ID, cSlot1.ID},
	}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub1))
	require.Len(t, sub1.Chains, 2)
	assert.Equal(t, uuidByChain[cSlot1.ID], sub1.Chains[1].ClientUUID)
	assert.GreaterOrEqual(t, liveSyncNC.liveSyncCalls-syncCallsBefore, 3)
}
