package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

func TestNodeClientInboundsDTOAndChainInboundTagAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	cs := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
		cfg.Chains = cs
	})
	sess := env.fastLogin(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	// 1. Create Xray node with named client_inbounds -> NodeDTO.client_inbounds projects primary + named.
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "xray-multi-api",
		"agent_addr":          "10.250.0.61:9223",
		"core_type":           "xray",
		"public_ipv4":         "198.51.100.61",
		"reality_sni":         "primary.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"core_config": map[string]any{
			"client_transport": "xhttp",
			"client_inbounds": []map[string]any{
				{
					"tag":          "vision-2443",
					"label":        "Vision",
					"port":         2443,
					"transport":    "vision",
					"reality_mode": "external",
					"reality_sni":  "vision.example.com",
					"reality_dest": "vision.example.com:443",
				},
			},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var node1 NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &node1))
	require.Len(t, node1.ClientInbounds, 2)
	assert.True(t, node1.ClientInbounds[0].IsDefault)
	assert.Equal(t, 443, node1.ClientInbounds[0].ListenPort)
	assert.Equal(t, "vision-2443", node1.ClientInbounds[1].Tag)
	assert.Equal(t, 2443, node1.ClientInbounds[1].ListenPort)

	// Second Xray node for testing terminating-node change fail-closed on PATCH.
	createRec2 := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "xray-other-api",
		"agent_addr":          "10.250.0.62:9223",
		"core_type":           "xray",
		"public_ipv4":         "198.51.100.62",
		"reality_sni":         "other.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, createRec2.Code, createRec2.Body.String())
	var node2 NodeDTO
	require.NoError(t, json.Unmarshal(createRec2.Body.Bytes(), &node2))

	// 2. POST /api/v1/chains validates client_inbound_tag syntactically and forwards it to ChainService.
	badTagRec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":               "bad-tag",
		"client_inbound_tag": "a--b",
		"hops":               []map[string]any{{"hop_order": 0, "kind": "node", "node_id": node1.ID}},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badTagRec.Code)

	cs.EXPECT().CreateChain(mock.Anything, mock.Anything, mock.MatchedBy(func(c *store.Chain) bool {
		return c != nil && c.ClientInboundTag == "vision-2443"
	})).Return(&store.Chain{
		ID:               77,
		Name:             "direct-vision",
		ClientInboundTag: "vision-2443",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node1.ID}},
	}, nil).Once()

	okChainRec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":               "direct-vision",
		"client_inbound_tag": "vision-2443",
		"hops":               []map[string]any{{"hop_order": 0, "kind": "node", "node_id": node1.ID}},
	}, sess)
	require.Equal(t, http.StatusCreated, okChainRec.Code, okChainRec.Body.String())
	var createdChain ChainDTO
	require.NoError(t, json.Unmarshal(okChainRec.Body.Bytes(), &createdChain))
	assert.Equal(t, "vision-2443", createdChain.ClientInboundTag)

	// 3. PATCH /api/v1/chains/{id} changing terminating node WITHOUT passing client_inbound_tag fails 400!
	cs.EXPECT().GetChain(mock.Anything, int64(77)).Return(&store.Chain{
		ID:               77,
		Name:             "direct-vision",
		ClientInboundTag: "vision-2443",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node1.ID}},
	}, nil).Times(2)

	patchFailRec := env.doReq(http.MethodPatch, "/api/v1/chains/77", map[string]any{
		"hops": []map[string]any{{"hop_order": 0, "kind": "node", "node_id": node2.ID}},
	}, sess)
	require.Equal(t, http.StatusBadRequest, patchFailRec.Code)
	assert.Contains(t, patchFailRec.Body.String(), "client_inbound_tag")

	// Explicitly clearing client_inbound_tag to "" when switching terminating node succeeds.
	cs.EXPECT().UpdateChain(mock.Anything, mock.Anything, mock.MatchedBy(func(c *store.Chain) bool {
		return c != nil && c.ID == 77 && c.ClientInboundTag == ""
	})).Return(&store.Chain{
		ID:               77,
		Name:             "direct-vision",
		ClientInboundTag: "",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node2.ID}},
	}, nil).Once()

	patchClearRec := env.doReq(http.MethodPatch, "/api/v1/chains/77", map[string]any{
		"client_inbound_tag": "",
		"hops":               []map[string]any{{"hop_order": 0, "kind": "node", "node_id": node2.ID}},
	}, sess)
	require.Equal(t, http.StatusOK, patchClearRec.Code, patchClearRec.Body.String())

	// 4. PUT /api/v1/nodes/{id}/config maps ErrConfigConflict to HTTP 409.
	nc.EXPECT().UpdateNodeConfig(mock.Anything, node1.ID, mock.Anything).Return(nil, clustersync.ErrConfigConflict).Once()
	putConflict := env.doReq(http.MethodPut, "/api/v1/nodes/"+strconv.FormatInt(node1.ID, 10)+"/config", map[string]any{
		"core_config": map[string]any{"client_inbounds": []any{}},
	}, sess)
	require.Equal(t, http.StatusConflict, putConflict.Code)
}

func TestAllocateSubscriptionBindingsBucketsByTerminatingInbound(t *testing.T) {
	t.Parallel()
	haID := int64(1)
	xrID := int64(2)
	nodeByID := map[int64]store.Node{
		haID: {ID: haID, Name: "ha", CoreType: core.CoreTypeHAProxy},
		xrID: {ID: xrID, Name: "xr", CoreType: core.CoreTypeXray},
	}
	sub := &store.Subscription{ID: 10, VLESSUUID: "11111111-1111-4111-8111-111111111111"}

	chainByID := map[int64]store.Chain{
		1: {ID: 1, Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrID}}},
		2: {ID: 2, ClientInboundTag: "vision-2443", Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrID}}},
		3: {ID: 3, ClientInboundTag: "vision-2443", Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrID},
		}},
	}

	bindings, err := allocateSubscriptionChainBindingsWithNodes(sub, []int64{1, 2, 3}, chainByID, nodeByID, nil)
	require.NoError(t, err)
	require.Len(t, bindings, 3)

	// Chains 1 (primary) and 2 (vision-2443) target DIFFERENT inbounds on xrID -> can both reuse default UUID.
	assert.Equal(t, sub.VLESSUUID, bindings[0].ClientUUID)
	assert.Equal(t, sub.VLESSUUID, bindings[1].ClientUUID)
	// Chain 3 (HAProxy -> xrID vision-2443) shares (xrID, tag:vision-2443) with Chain 2 -> gets distinct UUID!
	assert.NotEqual(t, bindings[1].ClientUUID, bindings[2].ClientUUID)

	_ = context.Background()
}

func TestPatchNodeBlocksCoreSwitchOnDisabledMultiHopNamedInboundAndMirrorPortCollision(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	createNode := func(name, addr, ip, sni string, coreCfg map[string]any) NodeDTO {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                name,
			"agent_addr":          addr,
			"core_type":           "xray",
			"public_ipv4":         ip,
			"reality_sni":         sni,
			"reality_private_key": kp.PrivateKey,
			"reality_public_key":  kp.PublicKey,
			"reality_short_id":    kp.ShortID,
			"core_config":         coreCfg,
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var dto NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		return dto
	}

	n1 := createNode("xr-entry-409", "10.250.0.71:9223", "198.51.100.71", "entry.example.com", map[string]any{
		"client_transport": "xhttp",
		"client_inbounds": []map[string]any{
			{"tag": "vision-2443", "port": 2443, "transport": "vision", "reality_sni": "v.example.com"},
		},
	})
	n2 := createNode("xr-exit-409", "10.250.0.72:9223", "198.51.100.72", "exit.example.com", map[string]any{
		"client_transport": "xhttp",
	})

	// Disabled multi-hop chain Xray1 -> Xray2 referencing vision-2443 on Xray1.
	ch := &store.Chain{
		Name:             "disabled-multihop",
		ClientInboundTag: "vision-2443",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	require.NoError(t, env.st.CreateChain(ctx, ch))

	// Switching Xray1 to haproxy via PATCH must fail closed with 409 (dangling client_inbound_tag).
	switchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(n1.ID, 10), map[string]any{
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusConflict, switchRec.Code, switchRec.Body.String())
	assert.Contains(t, switchRec.Body.String(), "vision-2443")

	// Dedicated-port mirror on n2 port 2053 blocks adding a client_inbound on port 2053 via PATCH.
	_, err = env.st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID:     n2.ID,
		Domain:     "sub.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 2053,
		Enabled:    true,
	})
	require.NoError(t, err)
	mirrorColRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(n2.ID, 10), map[string]any{
		"core_config": map[string]any{
			"client_transport": "xhttp",
			"client_inbounds": []map[string]any{
				{"tag": "ws-2053", "port": 2053, "transport": "ws", "security_mode": "none"},
			},
		},
	}, sess)
	require.Equal(t, http.StatusConflict, mirrorColRec.Code, mirrorColRec.Body.String())
	assert.Contains(t, mirrorColRec.Body.String(), "2053")
}

func TestDisableXrayPrimaryInboundGuardsAndDTO(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "xr-opt-primary",
		"agent_addr":          "10.250.0.79:9223",
		"core_type":           "xray",
		"public_ipv4":         "198.51.100.79",
		"wg_ip":               "10.250.0.79",
		"reality_sni":         "primary.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"core_config":         map[string]any{"client_transport": "xhttp"},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var node NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &node))
	require.Len(t, node.ClientInbounds, 1)

	ch := &store.Chain{
		Name:       "primary-bound",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}
	require.NoError(t, env.st.CreateChain(ctx, ch))

	// Disabling primary inbound while a chain targets "" must fail closed with 409 conflict.
	conflictRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"core_config": map[string]any{
			"client_transport":        "xhttp",
			"primary_inbound_enabled": false,
		},
	}, sess)
	require.Equal(t, http.StatusConflict, conflictRec.Code, conflictRec.Body.String())
	assert.Contains(t, conflictRec.Body.String(), "primary client inbound")

	require.NoError(t, env.st.DeleteChain(ctx, ch.ID))

	// Once unbound, disabling primary inbound succeeds and NodeDTO.client_inbounds omits primary.
	okRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10), map[string]any{
		"core_config": map[string]any{
			"client_transport":        "xhttp",
			"primary_inbound_enabled": false,
		},
	}, sess)
	require.Equal(t, http.StatusOK, okRec.Code, okRec.Body.String())
	var updated NodeDTO
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &updated))
	assert.Empty(t, updated.ClientInbounds)
}
