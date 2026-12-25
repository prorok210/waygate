package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
)

func TestFallbackTransitInboundAPIRoundTripAndValidation(t *testing.T) {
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

	createXray := func(name, ip string, coreCfg map[string]any) NodeDTO {
		res := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name": name, "agent_addr": "10.250.3.1:9223", "core_type": "xray",
			"public_ipv4": ip, "reality_sni": "node.example.com",
			"reality_private_key": kp.PrivateKey, "reality_public_key": kp.PublicKey, "reality_short_id": kp.ShortID,
			"core_config": coreCfg,
		}, sess)
		require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
		var dto NodeDTO
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &dto))
		return dto
	}

	entry := createXray("fb-api-entry", "192.0.2.81", map[string]any{"transit_transport": "xhttp"})
	exit := createXray("fb-api-exit", "198.51.100.82", map[string]any{
		"transit_transport": "xhttp",
		"transit_port":      8444,
		"transit_inbounds": []map[string]any{
			{"tag": "ws-cdn", "port": 8445, "transport": "ws", "security_mode": "none", "cdn_host": "cdn.example.com", "cdn_port": 443},
		},
	})

	// Reject primary == fallback, hop 0, wg0.
	badSame := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-same-fb",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entry.ID},
			{"hop_order": 1, "kind": "node", "node_id": exit.ID, "transit_family": "ipv4", "transit_inbound_tag": "ws-cdn", "fallback_transit_inbound_tag": "ws-cdn"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badSame.Code)

	badHop0 := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-hop0-fb",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entry.ID, "fallback_transit_inbound_tag": "ws-cdn"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badHop0.Code)

	badWG0 := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-wg0-fb",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entry.ID},
			{"hop_order": 1, "kind": "node", "node_id": exit.ID, "transit_family": "wg0", "fallback_transit_inbound_tag": "ws-cdn"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badWG0.Code)

	cs.On("CreateChain", mock.Anything, mock.Anything, mock.MatchedBy(func(c *store.Chain) bool {
		return len(c.Hops) == 2 && c.Hops[1].TransitInboundTag == "" && c.Hops[1].FallbackTransitInboundTag == "ws-cdn"
	})).Return(&store.Chain{
		ID: 42, Name: "ok-fb", EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{
			{ID: 1, HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: "ipv4"},
			{ID: 2, HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: "ipv4", FallbackTransitInboundTag: "ws-cdn", TransitUUID: "44444444-4444-4444-8444-444444444444"},
		},
	}, nil).Once()

	okRes := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "ok-fb",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entry.ID},
			{"hop_order": 1, "kind": "node", "node_id": exit.ID, "transit_family": "ipv4", "fallback_transit_inbound_tag": "ws-cdn"},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, okRes.Code, okRes.Body.String())
	var created ChainDTO
	require.NoError(t, json.Unmarshal(okRes.Body.Bytes(), &created))
	assert.Equal(t, "ws-cdn", created.Hops[1].FallbackTransitInboundTag)

	// Guard removing a fallback_transit_inbound_tag referenced by a saved chain.
	exitStoreNode, err := env.st.GetNodeByID(context.Background(), exit.ID)
	require.NoError(t, err)
	msg, err := cluster.CheckNodeTransitInboundRefs(env.srv.effectiveCoreRegistry(), exitStoreNode, []store.Chain{{
		ID: 42, Name: "ok-fb", Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, FallbackTransitInboundTag: "ws-cdn"}},
	}})
	require.NoError(t, err)
	assert.Empty(t, msg)

	candidateWithoutFB := *exitStoreNode
	candidateWithoutFB.CoreConfigJSON = `{"transit_transport":"xhttp","transit_port":8444}`
	msg, err = cluster.CheckNodeTransitInboundRefs(env.srv.effectiveCoreRegistry(), &candidateWithoutFB, []store.Chain{{
		ID: 42, Name: "ok-fb", Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, FallbackTransitInboundTag: "ws-cdn"}},
	}})
	require.NoError(t, err)
	assert.Contains(t, msg, "ws-cdn")
}
