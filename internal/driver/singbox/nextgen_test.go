package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxAnyTLSFallbackValidationAndRender(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)

	// Valid loopback fallback renders cleanly in AnyTLS inbound JSON.
	cfgJSON := `{"client_inbounds":[{
		"tag":"anytls-443","protocol":"anytls","port":443,
		"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"edge.example.com",
		"fallback":{"server":"127.0.0.1","server_port":9480}
	}]}`
	_, err := drv.NormalizeCoreConfig(cfgJSON)
	require.NoError(t, err)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{{
			ID: 1, Name: "sb-1", Enabled: true, CoreType: core.CoreTypeSingbox,
			PublicIPv4: "192.0.2.10", RealityMode: topology.RealityModeExternal,
			RealitySNI: "edge.example.com", RealityDest: "edge.example.com:443",
			RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "1122aabb",
			CoreConfigJSON: cfgJSON,
		}},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "c-any", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-443",
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}
	res, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(res.WireConfig, &doc))
	inbs := sliceOfMaps(doc["inbounds"])
	require.Len(t, inbs, 1)
	assert.Equal(t, map[string]any{"server": "127.0.0.1", "server_port": float64(9480)}, inbs[0]["fallback"])

	// When fallback is omitted, rendered AnyTLS JSON must not contain "fallback".
	state.Nodes[0].CoreConfigJSON = `{"client_inbounds":[{
		"tag":"anytls-443","protocol":"anytls","port":443,
		"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"edge.example.com"
	}]}`
	resNoFB, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
	require.NoError(t, err)
	var docNoFB map[string]any
	require.NoError(t, json.Unmarshal(resNoFB.WireConfig, &docNoFB))
	_, hasFB := sliceOfMaps(docNoFB["inbounds"])[0]["fallback"]
	assert.False(t, hasFB)

	// Reject non-loopback, IMDS, invalid port, API port collision, and non-anytls usage.
	badConfigs := []string{
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"198.51.100.5","server_port":9480}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"169.254.169.254","server_port":80}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"example.com","server_port":9480}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":0}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":9090}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":8090}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":8091}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":9223}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"anytls","port":443,"tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":443}}]}`,
		`{"client_inbounds":[{"tag":"a","protocol":"vless","port":443,"security_mode":"tls","tls_cert_file":"/c","tls_key_file":"/k","fallback":{"server":"127.0.0.1","server_port":9480}}]}`,
	}
	for _, raw := range badConfigs {
		_, err := drv.NormalizeCoreConfig(raw)
		assert.Error(t, err, "expected rejection for %s", raw)
	}
}

func TestSingboxHysteria2TransitAndHopPoolRenderAndRejectUnsupported(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)
	priv3, pub3 := testSingboxKeys(t)

	mkSB := func(id int64, name, ip, priv, pub, coreJSON string) topology.NodeConfig {
		return topology.NodeConfig{
			ID: id, Name: name, Enabled: true, CoreType: core.CoreTypeSingbox,
			PublicIPv4: ip, RealityMode: topology.RealityModeExternal,
			RealitySNI: name + ".example.com", RealityDest: name + ".example.com:443",
			RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "1122aabb",
			CoreConfigJSON: coreJSON,
		}
	}
	hy2TransitJSON := `{"transit_inbounds":[{
		"tag":"hy2-t","protocol":"hysteria2","port":8448,"security_mode":"tls",
		"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"pool.example.com",
		"up_mbps":100,"down_mbps":200
	}]}`
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{
			mkSB(1, "sb-entry", "192.0.2.1", priv1, pub1, `{}`),
			mkSB(2, "sb-pool-a", "198.51.100.2", priv2, pub2, hy2TransitJSON),
			mkSB(3, "sb-pool-b", "203.0.113.3", priv3, pub3, hy2TransitJSON),
		},
		Chains: []topology.ChainConfig{{
			ID: 7, Name: "hy2-pool", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "hy2-t", TransitProtocol: topology.ClientProtocolHysteria2, TransitUUID: "11111111-1111-4111-8111-111111111111", PoolGroup: "eu", PoolStrategy: topology.PoolStrategyURLTest},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "hy2-t", TransitProtocol: topology.ClientProtocolHysteria2, TransitUUID: "22222222-2222-4222-8222-222222222222", PoolGroup: "eu", PoolStrategy: topology.PoolStrategyURLTest},
			},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 7, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	entryRes, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-entry"})
	require.NoError(t, err)
	var entryDoc map[string]any
	require.NoError(t, json.Unmarshal(entryRes.WireConfig, &entryDoc))
	var foundURLTest map[string]any
	var hy2Outs int
	for _, ob := range sliceOfMaps(entryDoc["outbounds"]) {
		if strVal(ob["type"]) == "urltest" {
			foundURLTest = ob
		}
		if strVal(ob["type"]) == "hysteria2" {
			hy2Outs++
		}
	}
	require.NotNil(t, foundURLTest)
	assert.Equal(t, []any{"hop-c7-h1", "hop-c7-h2"}, foundURLTest["outbounds"])
	assert.Equal(t, 2, hy2Outs)

	poolARes, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-pool-a"})
	require.NoError(t, err)
	var poolADoc map[string]any
	require.NoError(t, json.Unmarshal(poolARes.WireConfig, &poolADoc))
	var hasHy2In bool
	for _, inb := range sliceOfMaps(poolADoc["inbounds"]) {
		if strVal(inb["type"]) == "hysteria2" {
			hasHy2In = true
		}
	}
	assert.True(t, hasHy2In)

	// Unsupported Xray -> singbox Hysteria2 transit MUST fail closed.
	reg := core.NewRegistry()
	require.NoError(t, reg.Register(driverxray.NewXrayDriver()))
	require.NoError(t, reg.Register(drv))
	state.Nodes[0].CoreType = core.CoreTypeXray
	_, err = core.CompileCluster(reg, state, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "hysteria2")
}

func TestSingboxTransitInboundRejectsHysteria2FieldsOnOtherProtocols(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	badConfigs := []string{
		`{"transit_inbounds":[{"tag":"v-t","protocol":"vless","port":8448,"security_mode":"tls","tls_cert_file":"/c","tls_key_file":"/k","obfs":"salamander","obfs_password":"secret"}]}`,
		`{"transit_inbounds":[{"tag":"v-t","protocol":"vless","port":8448,"security_mode":"tls","tls_cert_file":"/c","tls_key_file":"/k","up_mbps":50}]}`,
		`{"transit_inbounds":[{"tag":"a-t","protocol":"anytls","port":8448,"tls_cert_file":"/c","tls_key_file":"/k","down_mbps":100}]}`,
		`{"transit_inbounds":[{"tag":"a-t","protocol":"anytls","port":8448,"tls_cert_file":"/c","tls_key_file":"/k","obfs":"salamander"}]}`,
	}
	for _, raw := range badConfigs {
		_, err := drv.NormalizeCoreConfig(raw)
		assert.Error(t, err, "expected rejection for %s", raw)
	}
}

func TestSingboxFallbackTransitInboundProtocolMismatchRejected(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)

	nextCoreJSON := `{"transit_inbounds":[
		{"tag":"pri-vless","protocol":"vless","port":8448,"security_mode":"tls","tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"pool.example.com"},
		{"tag":"fb-anytls","protocol":"anytls","port":8449,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"pool.example.com"}
	]}`
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{
			{
				ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
				PublicIPv4: "192.0.2.1", RealityMode: topology.RealityModeExternal,
				RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
				RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
				CoreConfigJSON: `{}`,
			},
			{
				ID: 2, Name: "sb-exit", Enabled: true, CoreType: core.CoreTypeSingbox,
				PublicIPv4: "198.51.100.2", RealityMode: topology.RealityModeExternal,
				RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
				RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "1122aabb",
				CoreConfigJSON: nextCoreJSON,
			},
		},
		Chains: []topology.ChainConfig{{
			ID: 9, Name: "fb-proto-mismatch", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{
					HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2,
					TransitFamily:             topology.TransitFamilyIPv4,
					TransitInboundTag:         "pri-vless",
					FallbackTransitInboundTag: "fb-anytls",
					TransitProtocol:           topology.ClientProtocolVLESS,
					TransitUUID:               "11111111-1111-4111-8111-111111111111",
				},
			},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 9, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	_, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-entry"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_protocol")
}
