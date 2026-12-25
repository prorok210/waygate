package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestUniversalNodesValidationAndChainConflicts(t *testing.T) {
	t.Parallel()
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

	// behind_sni_mux syncs with exit_sni_mux.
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
	assert.True(t, entry.PublishIPv6)
	assert.Equal(t, "10.250.0.1", entry.WGIP)
	assert.True(t, entry.ExitSNIMux)
	assert.True(t, entry.BehindSNIMux)

	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "u-exit",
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
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "11111111-2222-4333-8444-555555555555"},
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

	// Changing direct_port on a behind_sni_mux entry node to collide with an active chain's dedicated entry_port -> 409 Conflict.
	customPortChain := &store.Chain{
		Name:       "custom-port-chain",
		EntryPort:  4443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, customPortChain))
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(entry.ID, 10), map[string]any{
		"direct_port": 4443,
	}, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "direct_port (4443)")
}

func TestGatewaysCRUDConflictAndSecretRedaction(t *testing.T) {
	t.Parallel()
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
	node := &store.Node{Name: "gw-node", AgentAddr: "10.250.0.5:9223", PublicIPv4: "198.51.100.5", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))
	gwID := gw.ID
	ch := &store.Chain{
		Name:       "gw-chain",
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gwID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4}},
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

func TestSubscriptionChainBindingUUIDAllocation(t *testing.T) {
	t.Parallel()
	liveSyncNC := &mockLiveSyncNodeController{MockNodeController: NewMockNodeController(t)}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = liveSyncNC
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{Name: "sub-n1", AgentAddr: "10.250.0.10:9223", PublicIPv4: "198.51.100.10", Enabled: true}
	n2 := &store.Node{Name: "sub-n2", AgentAddr: "10.250.0.11:9223", PublicIPv4: "203.0.113.11", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	// Two chains sharing entry node n1 on effective port 443 (0 == 443).
	cRouteA := &store.Chain{
		Name:       "c-route-a",
		Label:      "Route A",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555501"},
		},
	}
	cRouteB := &store.Chain{
		Name:       "c-route-b",
		Label:      "Route B",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555502"},
		},
	}
	cDirect := &store.Chain{
		Name:       "c-direct",
		Label:      "Direct Node",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, cRouteA))
	require.NoError(t, env.st.CreateChain(ctx, cRouteB))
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
			"chain_ids": []int64{cRouteA.ID, cRouteB.ID, cDirect.ID},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var alice UserDetailDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &alice))
	require.Len(t, alice.Subscriptions, 1)
	sub1 := alice.Subscriptions[0]
	assert.Equal(t, []int64{cRouteA.ID, cRouteB.ID, cDirect.ID}, sub1.ChainIDs)
	require.Len(t, sub1.Chains, 3)

	uuidByChain := make(map[int64]string, 3)
	for _, b := range sub1.Chains {
		uuidByChain[b.ChainID] = b.ClientUUID
	}
	assert.Equal(t, sub1.VLESSUUID, uuidByChain[cRouteA.ID], "first colliding chain reuses sub.VLESSUUID")
	assert.NotEqual(t, uuidByChain[cRouteA.ID], uuidByChain[cRouteB.ID], "second chain on same (node,port) gets fresh UUID")
	assert.Equal(t, sub1.VLESSUUID, uuidByChain[cDirect.ID], "distinct entry node reuses sub.VLESSUUID")

	// Creating a second subscription via POST /api/v1/subscriptions with explicit chain_ids binds those chains.
	rec = env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id":   alice.ID,
		"name":      "phone-routes",
		"chain_ids": []int64{cRouteB.ID, cDirect.ID},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var sub2 SubscriptionDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub2))
	assert.Equal(t, []int64{cRouteB.ID, cDirect.ID}, sub2.ChainIDs)

	// Patching chain_ids unbinds removed chains while keeping retained ones.
	rec = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(sub2.ID, 10), map[string]any{
		"chain_ids": []int64{cRouteB.ID},
	}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub2))
	assert.Equal(t, []int64{cRouteB.ID}, sub2.ChainIDs)

	// Explicit chain_ids patching preserves unchanged chain client_uuid.
	rec = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10), map[string]any{
		"chain_ids": []int64{cRouteA.ID, cRouteB.ID},
	}, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub1))
	require.Len(t, sub1.Chains, 2)
	assert.Equal(t, uuidByChain[cRouteB.ID], sub1.Chains[1].ClientUUID)
	assert.GreaterOrEqual(t, liveSyncNC.liveSyncCalls-syncCallsBefore, 3)
}

func TestPolymorphicChainsAPIValidationAndGatewayConflict(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{Name: "poly-n1", AgentAddr: "10.250.0.21:9223", PublicIPv4: "198.51.100.21", Enabled: true}
	n2 := &store.Node{Name: "poly-n2", AgentAddr: "10.250.0.22:9223", PublicIPv4: "198.51.100.22", WGIP: "10.250.0.22", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	gws := make([]*store.ExternalGateway, 15)
	for i := range gws {
		gw := &store.ExternalGateway{
			Name:      fmt.Sprintf("poly-gw-%02d", i+1),
			Protocol:  "socks",
			ConfigEnc: "v1:stub",
		}
		require.NoError(t, env.st.CreateExternalGateway(ctx, gw))
		gws[i] = gw
	}

	// Wire CreateChain / GetChain / UpdateChain / DeleteChain to real PostgreSQL store (populating hop transit_uuid).
	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, c *store.Chain) (*store.Chain, error) {
			for i := range c.Hops {
				if i > 0 && c.Hops[i].IsNode() && c.Hops[i].TransitUUID == "" {
					c.Hops[i].TransitUUID = fmt.Sprintf("11111111-2222-4333-8444-%012d", i)
				}
			}
			if err := env.st.CreateChain(callCtx, c); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, c.ID)
		}).Maybe()
	mockChains.EXPECT().GetChain(mock.Anything, mock.Anything).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Maybe()
	mockChains.EXPECT().UpdateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, c *store.Chain) (*store.Chain, error) {
			if err := env.st.UpdateChain(callCtx, c); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, c.ID)
		}).Maybe()
	mockChains.EXPECT().DeleteChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, id int64) error {
			return env.st.DeleteChain(callCtx, id)
		}).Maybe()

	// 1. Valid Node -> Gw -> Node (explicit kind) succeeds and populates gateway_name + node_name.
	rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "poly-node-gw-node",
		"entry_port":  443,
		"egress_mode": "direct",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": n1.ID},
			{"hop_order": 1, "kind": "gateway", "gateway_id": gws[0].ID, "transit_family": "auto"},
			{"hop_order": 2, "kind": "node", "node_id": n2.ID, "transit_family": "ipv4"},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created ChainDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.Len(t, created.Hops, 3)
	assert.Equal(t, "node", created.Hops[0].Kind)
	assert.Equal(t, "poly-n1", created.Hops[0].NodeName)
	assert.Nil(t, created.Hops[0].GatewayID)
	assert.Equal(t, "gateway", created.Hops[1].Kind)
	assert.Nil(t, created.Hops[1].NodeID)
	assert.Equal(t, &gws[0].ID, created.Hops[1].GatewayID)
	assert.Equal(t, "poly-gw-01", created.Hops[1].GatewayName)
	assert.Equal(t, "auto", created.Hops[1].TransitFamily)
	assert.Equal(t, "node", created.Hops[2].Kind)
	assert.Equal(t, "poly-n2", created.Hops[2].NodeName)

	// 2. DELETE /api/v1/gateways/{id} returns 409 Conflict while referenced ONLY via chain_hops.gateway_id!
	rec = env.doReq(http.MethodDelete, "/api/v1/gateways/"+strconv.FormatInt(gws[0].ID, 10), nil, sess)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 3. PATCH with hops == nil that sets egress gateway_id == existing hop gateway_id -> 400 Bad Request.
	rec = env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"egress_mode": "gateway",
		"gateway_id":  gws[0].ID,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Delete chain -> gateway deletion now succeeds (200 OK).
	rec = env.doReq(http.MethodDelete, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10), nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = env.doReq(http.MethodDelete, "/api/v1/gateways/"+strconv.FormatInt(gws[0].ID, 10), nil, sess)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 4. Legacy & gateway kind inference (kind omitted).
	rec = env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "poly-inferred",
		"entry_port":  8445,
		"egress_mode": "direct",
		"hops": []map[string]any{
			{"node_id": n1.ID},
			{"gateway_id": gws[1].ID},
			{"gateway_id": gws[2].ID},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var inferred ChainDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &inferred))
	require.Len(t, inferred.Hops, 3)
	assert.Equal(t, "node", inferred.Hops[0].Kind)
	assert.Equal(t, "gateway", inferred.Hops[1].Kind)
	assert.Equal(t, "gateway", inferred.Hops[2].Kind)

	// 5. 16-hop chain accepted; 17-hop chain rejected (400).
	hops16 := make([]map[string]any, 0, store.MaxChainHops)
	hops16 = append(hops16, map[string]any{"kind": "node", "node_id": n1.ID})
	for i := 1; i <= 14; i++ {
		hops16 = append(hops16, map[string]any{"kind": "gateway", "gateway_id": gws[i].ID})
	}
	hops16 = append(hops16, map[string]any{"kind": "node", "node_id": n2.ID})
	rec = env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "poly-16-hops",
		"entry_port":  8446,
		"egress_mode": "direct",
		"hops":        hops16,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	hops17 := append(append([]map[string]any(nil), hops16...), map[string]any{"kind": "gateway", "gateway_id": gws[14].ID})
	rec = env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "poly-17-hops",
		"entry_port":  8447,
		"egress_mode": "direct",
		"hops":        hops17,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// 6. Invalid hop combinations -> all 400 Bad Request:
	badCases := []struct {
		name string
		body map[string]any
	}{
		{
			name: "hop 0 gateway explicit",
			body: map[string]any{
				"name": "bad-h0-gw",
				"hops": []map[string]any{{"kind": "gateway", "gateway_id": gws[1].ID}},
			},
		},
		{
			name: "hop 0 gateway inferred",
			body: map[string]any{
				"name": "bad-h0-inf",
				"hops": []map[string]any{{"gateway_id": gws[1].ID}},
			},
		},
		{
			name: "wg0 after gateway",
			body: map[string]any{
				"name": "bad-wg0-after-gw",
				"hops": []map[string]any{
					{"node_id": n1.ID},
					{"gateway_id": gws[1].ID},
					{"node_id": n2.ID, "transit_family": "wg0"},
				},
			},
		},
		{
			name: "duplicate gateway in hops",
			body: map[string]any{
				"name": "bad-dup-gw-hops",
				"hops": []map[string]any{
					{"node_id": n1.ID},
					{"gateway_id": gws[1].ID},
					{"gateway_id": gws[1].ID},
				},
			},
		},
		{
			name: "duplicate gateway against chains.gateway_id",
			body: map[string]any{
				"name":        "bad-dup-gw-egress",
				"egress_mode": "gateway",
				"gateway_id":  gws[1].ID,
				"hops": []map[string]any{
					{"node_id": n1.ID},
					{"gateway_id": gws[1].ID},
				},
			},
		},
		{
			name: "both node_id and gateway_id set",
			body: map[string]any{
				"name": "bad-both-ids",
				"hops": []map[string]any{
					{"node_id": n1.ID},
					{"kind": "gateway", "node_id": n2.ID, "gateway_id": gws[1].ID},
				},
			},
		},
		{
			name: "neither node_id nor gateway_id set",
			body: map[string]any{
				"name": "bad-neither-id",
				"hops": []map[string]any{
					{"node_id": n1.ID},
					{"kind": "gateway"},
				},
			},
		},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			badRec := env.doReq(http.MethodPost, "/api/v1/chains", tc.body, sess)
			assert.Equal(t, http.StatusBadRequest, badRec.Code, "body=%s", badRec.Body.String())
		})
	}
}

func TestChainWriteHandlersUseDetachedContextPostCommit(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
	})
	sess := env.fastLogin(t)

	n1 := &store.Node{Name: "chain-entry", AgentAddr: "10.250.0.81:9223", PublicIPv4: "192.0.2.81", Enabled: true}
	require.NoError(t, env.st.CreateNode(context.Background(), n1))

	createdChain := &store.Chain{
		ID:         42,
		Name:       "detached-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}

	reqCtx, cancelReq := context.WithCancel(context.Background())
	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.AnythingOfType("*store.Chain")).
		RunAndReturn(func(_ context.Context, _ string, _ *store.Chain) (*store.Chain, error) {
			// Simulate client tunnel closing before response DTO hydration.
			cancelReq()
			return createdChain, nil
		}).Once()

	rec := env.doReqWithContext(reqCtx, http.MethodPost, "/api/v1/chains", map[string]any{
		"name":       "detached-chain",
		"entry_port": 443,
		"hops":       []map[string]any{{"node_id": n1.ID}},
	}, sess, nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var dto ChainDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
	require.Len(t, dto.Hops, 1)
	assert.Equal(t, "chain-entry", dto.Hops[0].NodeName, "post-commit nodeNameMap must still hydrate DTO when request ctx canceled")
}

func TestPreferTransitFamilyAPIAndNodeIPRemovalConflict(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{
		Name:       "pref-entry",
		AgentAddr:  "10.250.0.91:9223",
		PublicIPv4: "192.0.2.91",
		PublicIPv6: "2001:db8::91",
		RealitySNI: "pref-entry.example.com",
		Enabled:    true,
	}
	n2 := &store.Node{
		Name:       "pref-exit",
		AgentAddr:  "10.250.0.92:9223",
		PublicIPv4: "198.51.100.92",
		PublicIPv6: "2001:db8::92",
		RealitySNI: "pref-exit.example.com",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.AnythingOfType("*store.Chain")).
		RunAndReturn(func(c context.Context, _ string, ch *store.Chain) (*store.Chain, error) {
			ch.Hops[1].TransitUUID = "11111111-1111-4111-8111-111111111111"
			require.NoError(t, env.st.CreateChain(c, ch))
			return ch, nil
		}).Once()

	rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":       "prefer-chain",
		"entry_port": 443,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": n1.ID},
			{"hop_order": 1, "node_id": n2.ID, "transit_family": "ipv6_prefer"},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var created ChainDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.Len(t, created.Hops, 2)
	assert.Equal(t, topology.TransitFamilyIPv6Prefer, created.Hops[1].TransitFamily)

	// Removing either public_ipv4 or public_ipv6 on source or target node fails closed with 409 Conflict.
	for _, tc := range []struct {
		name   string
		nodeID int64
		body   map[string]any
	}{
		{"target remove ipv6", n2.ID, map[string]any{"public_ipv6": ""}},
		{"target remove ipv4", n2.ID, map[string]any{"public_ipv4": ""}},
		{"source remove ipv6", n1.ID, map[string]any{"public_ipv6": ""}},
		{"source remove ipv4", n1.ID, map[string]any{"public_ipv4": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(tc.nodeID, 10), tc.body, sess)
			assert.Equal(t, http.StatusConflict, patchRec.Code, "body=%s", patchRec.Body.String())
		})
	}

	// POST /api/v1/chains/{id}/probe surfaces degraded status and primary/fallback diagnostic fields.
	primOK := false
	fbOK := true
	mockChains.EXPECT().ProbeChain(mock.Anything, "admin", created.ID, "").Return(&ChainProbeResult{
		ChainID:  created.ID,
		OK:       true,
		Degraded: true,
		Status:   "degraded",
		Error:    "primary ipv6 failed (connect timeout); using fallback ipv4",
		Hops: []ChainHopProbeResult{{
			HopOrder:       1,
			FromKind:       store.ChainHopKindNode,
			FromNodeID:     &n1.ID,
			FromNodeName:   &n1.Name,
			ToKind:         store.ChainHopKindNode,
			ToNodeID:       &n2.ID,
			ToNodeName:     &n2.Name,
			TransitFamily:  topology.TransitFamilyIPv6Prefer,
			ActiveFamily:   topology.TransitFamilyIPv4,
			Target:         "198.51.100.92:8444",
			OK:             true,
			Degraded:       true,
			Status:         "degraded",
			RTTMs:          24,
			Error:          "primary ipv6 failed (connect timeout); using fallback ipv4",
			PrimaryTarget:  "[2001:db8::92]:8444",
			PrimaryOK:      &primOK,
			PrimaryError:   "connect timeout",
			FallbackTarget: "198.51.100.92:8444",
			FallbackOK:     &fbOK,
			FallbackRTTMs:  24,
		}},
	}, nil).Once()

	probeRec := env.doReq(http.MethodPost, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10)+"/probe", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, probeRec.Code, probeRec.Body.String())
	var probeResp ChainProbeResult
	require.NoError(t, json.Unmarshal(probeRec.Body.Bytes(), &probeResp))
	assert.True(t, probeResp.OK)
	assert.True(t, probeResp.Degraded)
	assert.Equal(t, "degraded", probeResp.Status)
	require.Len(t, probeResp.Hops, 1)
	assert.Equal(t, topology.TransitFamilyIPv4, probeResp.Hops[0].ActiveFamily)
	require.NotNil(t, probeResp.Hops[0].PrimaryOK)
	assert.False(t, *probeResp.Hops[0].PrimaryOK)
	require.NotNil(t, probeResp.Hops[0].FallbackOK)
	assert.True(t, *probeResp.Hops[0].FallbackOK)

	// Disabling the referencing prefer chain allows clearing public_ipv6 on the node.
	chRec, err := env.st.GetChainByID(ctx, created.ID)
	require.NoError(t, err)
	chRec.Enabled = false
	require.NoError(t, env.st.UpdateChain(ctx, chRec))
	patchDisabled := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(n2.ID, 10), map[string]any{"public_ipv6": ""}, sess)
	assert.Equal(t, http.StatusOK, patchDisabled.Code, patchDisabled.Body.String())
}

func TestMetricsSummarySurfacesLiveTransitDegraded(t *testing.T) {
	t.Parallel()
	var targetNodeID int64
	env := newTestEnv(t, func(cfg *Config) {
		cfg.LatestNodeSnapshot = func(nodeID int64) (metrics.NodeSnapshot, bool) {
			if nodeID == targetNodeID {
				return metrics.NodeSnapshot{
					NodeID:          nodeID,
					Reachable:       true,
					XrayUp:          true,
					TransitOK:       true,
					TransitDegraded: true,
					TransitDetail:   "primary ipv6 transit failed to exit-nl; using fallback ipv4",
				}, true
			}
			return metrics.NodeSnapshot{}, false
		}
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n := &store.Node{
		Name:       "edge-degraded",
		AgentAddr:  "10.250.0.95:9223",
		PublicIPv4: "192.0.2.95",
		PublicIPv6: "2001:db8::95",
		RealitySNI: "edge-degraded.example.com",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, n))
	targetNodeID = n.ID

	rec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var summary MetricsSummaryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &summary))
	require.Len(t, summary.Nodes, 1)
	assert.True(t, summary.Nodes[0].TransitDegraded)
	assert.Equal(t, "primary ipv6 transit failed to exit-nl; using fallback ipv4", summary.Nodes[0].TransitDetail)
}

func TestChainHop0TransitFamilyValidation(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockChains
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{
		Name:       "hop0-entry",
		AgentAddr:  "10.250.0.101:9223",
		PublicIPv4: "192.0.2.101",
		PublicIPv6: "2001:db8::101",
		WGIP:       "10.250.0.101",
		Enabled:    true,
	}
	n2 := &store.Node{
		Name:       "hop0-exit",
		AgentAddr:  "10.250.0.102:9223",
		PublicIPv4: "198.51.100.102",
		PublicIPv6: "2001:db8::102",
		WGIP:       "10.250.0.102",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	// 1. POST /api/v1/chains rejects any non-empty transit_family on hop_order=0 with 400 bad_request.
	for _, badFamily := range []string{"ipv6_prefer", "ipv4_prefer", "ipv6", "ipv4", "wg0", "auto", "invalid", "  ipv6_prefer  "} {
		t.Run("post_rejects_"+badFamily, func(t *testing.T) {
			rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
				"name":       "bad-hop0-tf",
				"entry_port": 443,
				"hops": []map[string]any{
					{"hop_order": 0, "node_id": n1.ID, "transit_family": badFamily},
					{"hop_order": 1, "node_id": n2.ID},
				},
			}, sess)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			var errResp ErrorEnvelope
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errResp))
			assert.Equal(t, "bad_request", errResp.Code)
			assert.Contains(t, errResp.Error, "hop 0")
			assert.Contains(t, errResp.Error, "hop_order >= 1")
		})
	}

	// 2. POST /api/v1/chains accepts omitted/empty transit_family on hop_order=0 and valid transit_family on hop_order=1.
	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.AnythingOfType("*store.Chain")).
		RunAndReturn(func(callCtx context.Context, _ string, ch *store.Chain) (*store.Chain, error) {
			assert.Empty(t, ch.Hops[0].TransitFamily)
			assert.Equal(t, topology.TransitFamilyIPv6Prefer, ch.Hops[1].TransitFamily)
			ch.Hops[1].TransitUUID = "11111111-2222-4333-8444-555555555501"
			require.NoError(t, env.st.CreateChain(callCtx, ch))
			return env.st.GetChainByID(callCtx, ch.ID)
		}).Once()

	createRec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":       "valid-hop0-empty",
		"entry_port": 443,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": n1.ID, "transit_family": ""},
			{"hop_order": 1, "node_id": n2.ID, "transit_family": "ipv6_prefer"},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created ChainDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	require.Len(t, created.Hops, 2)
	assert.Equal(t, topology.TransitFamilyIPv6Prefer, created.Hops[1].TransitFamily)

	mockChains.EXPECT().GetChain(mock.Anything, created.ID).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Times(5)

	// 3. PATCH /api/v1/chains/{id} with hops rejects non-empty transit_family on hop_order=0.
	for _, badFamily := range []string{"ipv6_prefer", "ipv4", "wg0"} {
		t.Run("patch_rejects_"+badFamily, func(t *testing.T) {
			patchRec := env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10), map[string]any{
				"hops": []map[string]any{
					{"hop_order": 0, "node_id": n1.ID, "transit_family": badFamily},
					{"hop_order": 1, "node_id": n2.ID, "transit_family": "ipv6_prefer"},
				},
			}, sess)
			require.Equal(t, http.StatusBadRequest, patchRec.Code, patchRec.Body.String())
			var errResp ErrorEnvelope
			require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &errResp))
			assert.Equal(t, "bad_request", errResp.Code)
			assert.Contains(t, errResp.Error, "hop 0")
			assert.Contains(t, errResp.Error, "hop_order >= 1")
		})
	}

	// 4. PATCH /api/v1/chains/{id} without hops (metadata-only) succeeds despite persisted DB hop 0 value.
	mockChains.EXPECT().UpdateChain(mock.Anything, "admin", mock.AnythingOfType("*store.Chain")).
		RunAndReturn(func(callCtx context.Context, _ string, ch *store.Chain) (*store.Chain, error) {
			require.NoError(t, env.st.UpdateChain(callCtx, ch))
			return env.st.GetChainByID(callCtx, ch.ID)
		}).Times(2)

	metaPatchRec := env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"label": "Metadata Only",
	}, sess)
	require.Equal(t, http.StatusOK, metaPatchRec.Code, metaPatchRec.Body.String())

	// 5. PATCH /api/v1/chains/{id} with omitted hop 0 transit_family and updated hop 1 transit_family succeeds.
	hopsPatchRec := env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": n1.ID},
			{"hop_order": 1, "node_id": n2.ID, "transit_family": "ipv4_prefer"},
		},
	}, sess)
	require.Equal(t, http.StatusOK, hopsPatchRec.Code, hopsPatchRec.Body.String())
	var patched ChainDTO
	require.NoError(t, json.Unmarshal(hopsPatchRec.Body.Bytes(), &patched))
	require.Len(t, patched.Hops, 2)
	assert.Equal(t, topology.TransitFamilyIPv4Prefer, patched.Hops[1].TransitFamily)
}

func TestGatewaysSSRFAndUnsupportedSchemeValidation(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	cases := []struct {
		name string
		raw  string
	}{
		{name: "loopback", raw: "vless://11111111-2222-4333-8444-555555555555@127.0.0.1:443?type=tcp"},
		{name: "rfc1918", raw: "vless://11111111-2222-4333-8444-555555555555@10.250.0.10:443?type=tcp"},
		{name: "metadata", raw: "socks5://169.254.169.254:1080"},
		{name: "unsupported_scheme", raw: "ftp://203.0.113.55:21/path"},
		{name: "malformed_uri", raw: "not-a-valid-gateway-uri"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
				"name":       "bad-gw-" + tc.name,
				"raw_config": tc.raw,
			}, sess)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		})
	}
}

func TestSubscriptionAPIInputValidationAndNotFound(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{Name: "sub-val-n1", AgentAddr: "10.250.0.21:9223", PublicIPv4: "198.51.100.21", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))
	chain := &store.Chain{
		Name:       "sub-val-c1",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, chain))
	user := &store.User{Username: "sub-val-user", DisplayName: "Sub Val", Status: "active"}
	require.NoError(t, env.st.CreateUser(ctx, user))

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{name: "zero_user_id", body: map[string]any{"user_id": 0, "name": "s0", "chain_ids": []int64{chain.ID}}},
		{name: "negative_chain_id", body: map[string]any{"user_id": user.ID, "name": "s1", "chain_ids": []int64{-1}}},
		{name: "duplicate_chain_ids", body: map[string]any{"user_id": user.ID, "name": "s2", "chain_ids": []int64{chain.ID, chain.ID}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doReq(http.MethodPost, "/api/v1/subscriptions", tc.body, sess)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		})
	}

	notFoundRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/999999", nil, sess)
	require.Equal(t, http.StatusNotFound, notFoundRec.Code, notFoundRec.Body.String())
}
