package topology_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestBuildSubscriptionEndpointsSingboxQUICOmitsFingerprint(t *testing.T) {
	node := topology.NodeConfig{
		ID:           1,
		Name:         "sb-sub-01",
		PublicIPv4:   "192.0.2.10",
		PublicDomain: "edge.example.com",
		CoreType:     topology.CoreTypeSingbox,
		Fingerprint:  "edge",
		CoreConfigJSON: `{
			"client_inbounds": [
				{
					"tag": "hy2-main",
					"protocol": "hysteria2",
					"port": 443,
					"tls_cert_file": "/etc/sing-box/edge.crt",
					"tls_key_file": "/etc/sing-box/edge.key",
					"tls_sni": "hy2.example.com",
					"client_fingerprint": "chrome"
				},
				{
					"tag": "tuic-main",
					"protocol": "tuic",
					"port": 8443,
					"tls_cert_file": "/etc/sing-box/edge.crt",
					"tls_key_file": "/etc/sing-box/edge.key",
					"tls_sni": "tuic.example.com"
				},
				{
					"tag": "anytls-main",
					"protocol": "anytls",
					"port": 443,
					"tls_cert_file": "/etc/sing-box/edge.crt",
					"tls_key_file": "/etc/sing-box/edge.key",
					"tls_sni": "any.example.com",
					"client_fingerprint": "safari"
				},
				{
					"tag": "vless-tls",
					"protocol": "vless",
					"port": 9443,
					"security_mode": "tls",
					"transport": "ws",
					"tls_cert_file": "/etc/sing-box/edge.crt",
					"tls_key_file": "/etc/sing-box/edge.key",
					"tls_sni": "ws.example.com"
				}
			]
		}`,
		Enabled: true,
	}

	chains := []topology.ChainConfig{
		{ID: 1, Name: "c-hy2", ClientInboundTag: "hy2-main", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		{ID: 2, Name: "c-tuic", ClientInboundTag: "tuic-main", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		{ID: 3, Name: "c-anytls", ClientInboundTag: "anytls-main", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		{ID: 4, Name: "c-vless", ClientInboundTag: "vless-tls", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
	}
	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 2, ClientUUID: "22222222-2222-4222-8222-222222222222", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 3, ClientUUID: "33333333-3333-4333-8333-333333333333", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 4, ClientUUID: "44444444-4444-4444-8444-444444444444", Status: topology.UserStatusActive, Enabled: true},
	}

	eps := topology.BuildSubscriptionEndpointsFromChainsWithResolver([]topology.NodeConfig{node}, chains, bindings, topology.SubscriptionOptions{
		Fingerprint: "chrome",
	}, driversingbox.NewParserResolver())
	require.Len(t, eps, 4)

	byProto := make(map[string]topology.SubscriptionEndpoint, len(eps))
	for _, ep := range eps {
		byProto[ep.Protocol] = ep
	}
	require.Contains(t, byProto, topology.ClientProtocolHysteria2)
	require.Contains(t, byProto, topology.ClientProtocolTUIC)
	require.Contains(t, byProto, topology.ClientProtocolAnyTLS)
	require.Contains(t, byProto, topology.ClientProtocolVLESS)
	assert.Empty(t, byProto[topology.ClientProtocolHysteria2].Fingerprint)
	assert.Empty(t, byProto[topology.ClientProtocolTUIC].Fingerprint)
	assert.Equal(t, "safari", byProto[topology.ClientProtocolAnyTLS].Fingerprint)
	assert.Equal(t, "edge", byProto[topology.ClientProtocolVLESS].Fingerprint)
}
