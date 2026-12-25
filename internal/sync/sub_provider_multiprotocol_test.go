package sync

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
)

func TestBuildSubEndpointsFromXray_SingboxMultiprotocol(t *testing.T) {
	t.Parallel()
	nodeConfigs := []topology.NodeConfig{
		{
			ID:         10,
			Name:       "sb-edge",
			CoreType:   core.CoreTypeSingbox,
			ConfigMode: core.ConfigModeManaged,
			PublicIPv4: "198.51.100.42",
			Enabled:    true,
			CoreConfigJSON: `{
				"transit_port": 8444,
				"client_inbounds": [
					{
						"tag": "hy2-main",
						"protocol": "hysteria2",
						"port": 8443,
						"security_mode": "tls",
						"tls_cert_file": "/etc/sing-box/cert.pem",
						"tls_key_file": "/etc/sing-box/key.pem",
						"tls_sni": "hy2.example.com",
						"tls_insecure": true,
						"port_hopping": "20000-20020",
						"obfs": "salamander",
						"obfs_password": "obfs-secret-token",
						"up_mbps": 150,
						"down_mbps": 300
					},
					{
						"tag": "tuic-main",
						"protocol": "tuic",
						"port": 9443,
						"security_mode": "tls",
						"tls_cert_file": "/etc/sing-box/cert.pem",
						"tls_key_file": "/etc/sing-box/key.pem",
						"tls_sni": "tuic.example.com",
						"congestion_control": "bbr",
						"zero_rtt_handshake": true
					}
				]
			}`,
		},
	}
	chainConfigs := []topology.ChainConfig{
		{
			ID:               1,
			Name:             "Hy2 Chain",
			Enabled:          true,
			EgressMode:       "direct",
			ClientInboundTag: "hy2-main",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: 10},
			},
		},
		{
			ID:               2,
			Name:             "TUIC Chain",
			Enabled:          true,
			EgressMode:       "direct",
			ClientInboundTag: "tuic-main",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: 10},
			},
		},
	}
	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "u1@waygate.local", SubToken: "tok1", ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u1@waygate.local", SubToken: "tok1", ChainID: 2, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
	}

	compiled, ok := topology.CompileSubscriptionTopologyWithResolver(nodeConfigs, chainConfigs, topology.SubscriptionOptions{}, driver.DefaultRegistry().NodeParserResolver())
	require.True(t, ok)
	xrayEps := compiled.BuildEndpoints(bindings)
	subEps := buildSubEndpointsFromCompiled(xrayEps, compiled, topology.SubscriptionOptions{})
	require.Len(t, subEps, 2)

	assert.Equal(t, sub.ProtocolHysteria2, subEps[0].Protocol)
	assert.Equal(t, 8443, subEps[0].Port)
	assert.Equal(t, "hy2.example.com", subEps[0].SNI)
	assert.True(t, subEps[0].TLSInsecure)
	assert.Equal(t, "20000-20020", subEps[0].PortHopping)
	assert.Equal(t, "salamander", subEps[0].Obfs)
	assert.Equal(t, "obfs-secret-token", subEps[0].ObfsPassword)
	assert.Equal(t, 150, subEps[0].UpMbps)
	assert.Equal(t, 300, subEps[0].DownMbps)

	assert.Equal(t, sub.ProtocolTUIC, subEps[1].Protocol)
	assert.Equal(t, 9443, subEps[1].Port)
	assert.Equal(t, "bbr", subEps[1].CongestionControl)
	assert.True(t, subEps[1].ZeroRTTHandshake)
}
