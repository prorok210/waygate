package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

func TestNodeTransitInboundsDTOAndChainHopTransitInboundAPI(t *testing.T) {
	nc := NewMockNodeController(t)
	cs := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
		cfg.Chains = cs
	})
	sess := env.fastLogin(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	createXray := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "xray-multi-tr-api",
		"agent_addr":          "10.250.0.71:9223",
		"core_type":           "xray",
		"public_ipv4":         "198.51.100.71",
		"reality_sni":         "exit.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"core_config": map[string]any{
			"transit_transport": "xhttp",
			"transit_port":      8444,
			"transit_inbounds": []map[string]any{
				{
					"tag":       "sb-vision",
					"label":     "Singbox Vision",
					"port":      8445,
					"transport": "vision",
				},
			},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, createXray.Code, createXray.Body.String())
	var exitNode NodeDTO
	require.NoError(t, json.Unmarshal(createXray.Body.Bytes(), &exitNode))
	require.Len(t, exitNode.TransitInbounds, 2)
	assert.True(t, exitNode.TransitInbounds[0].IsDefault)
	assert.Equal(t, 8444, exitNode.TransitInbounds[0].ListenPort)
	assert.Equal(t, "sb-vision", exitNode.TransitInbounds[1].Tag)
	assert.Equal(t, 8445, exitNode.TransitInbounds[1].ListenPort)

	createSB := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "sb-entry-tr-api",
		"agent_addr":          "10.250.0.72:9223",
		"core_type":           "singbox",
		"public_ipv4":         "198.51.100.72",
		"reality_sni":         "sb.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, createSB.Code, createSB.Body.String())
	var entryNode NodeDTO
	require.NoError(t, json.Unmarshal(createSB.Body.Bytes(), &entryNode))

	// Invalid tags on hop 0, wg0, or reserved suffixes fail with 400.
	badHop0 := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-hop0",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entryNode.ID, "transit_inbound_tag": "sb-vision"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badHop0.Code)

	badWG0 := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-wg0",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entryNode.ID},
			{"hop_order": 1, "kind": "node", "node_id": exitNode.ID, "transit_family": "wg0", "transit_inbound_tag": "sb-vision"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badWG0.Code)

	badSuffix := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "bad-suffix",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entryNode.ID},
			{"hop_order": 1, "kind": "node", "node_id": exitNode.ID, "transit_family": "ipv4", "transit_inbound_tag": "alt-v4"},
		},
	}, sess)
	assert.Equal(t, http.StatusBadRequest, badSuffix.Code)

	cs.EXPECT().CreateChain(mock.Anything, mock.Anything, mock.MatchedBy(func(c *store.Chain) bool {
		return c != nil && len(c.Hops) == 2 && c.Hops[1].TransitInboundTag == "sb-vision"
	})).RunAndReturn(func(_ context.Context, _ string, c *store.Chain) (*store.Chain, error) {
		out := *c
		out.ID = 77
		out.Hops = append([]store.ChainHop(nil), c.Hops...)
		out.Hops[0].ID = 100
		out.Hops[1].ID = 101
		return &out, nil
	})
	okRec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name": "sb-to-exit-vision",
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": entryNode.ID},
			{"hop_order": 1, "kind": "node", "node_id": exitNode.ID, "transit_family": "ipv4", "transit_inbound_tag": "sb-vision"},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, okRec.Code, okRec.Body.String())
	var chDTO ChainDTO
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &chDTO))
	require.Len(t, chDTO.Hops, 2)
	assert.Equal(t, "sb-vision", chDTO.Hops[1].TransitInboundTag)
}
