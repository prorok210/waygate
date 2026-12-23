package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func TestSingboxDriverConfigValidationAndNormalization(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()

	// Valid multi-protocol config: Hysteria2 UDP 443 + VLESS TCP 443 + TUIC 8443 + AnyTLS 9443.
	raw := `{
		"log_level": "INFO",
		"transit_port": 8444,
		"transit_transport": "ws",
		"domain_strategy": "prefer_ipv4",
		"client_inbounds": [
			{
				"tag": "hy2-main",
				"protocol": "hysteria2",
				"port": 443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"tls_sni": "hy2.example.com",
				"masquerade": "https://example.com",
				"obfs": "salamander",
				"obfs_password": "obfs-secret-value",
				"port_hopping": "20000:20099",
				"up_mbps": 100,
				"down_mbps": 200
			},
			{
				"tag": "vless-main",
				"protocol": "vless",
				"port": 443,
				"transport": "vision",
				"security_mode": "reality"
			},
			{
				"tag": "tuic-v5",
				"protocol": "tuic",
				"port": 8443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"congestion_control": "bbr",
				"zero_rtt_handshake": true
			},
			{
				"tag": "anytls-main",
				"protocol": "anytls",
				"port": 9443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"padding_scheme": ["stop=8", "0=30-30"]
			}
		]
	}`
	norm, err := drv.NormalizeCoreConfig(raw)
	require.NoError(t, err)
	assert.Contains(t, norm, `"port_hopping":"20000-20099"`)
	assert.Contains(t, norm, `"log_level":"info"`)

	// Fail-closed: xhttp rejected on inbound and transit_transport.
	_, err = drv.NormalizeCoreConfig(`{"transit_transport":"xhttp"}`)
	require.Error(t, err)
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"v1","protocol":"vless","port":443,"transport":"xhttp"}]}`)
	require.Error(t, err)

	// Fail-closed: PEM traversal / relative path rejected.
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_file":"../etc/cert.pem","tls_key_file":"/etc/ssl/k.key"}]}`)
	require.Error(t, err)

	// Fail-closed: two UDP inbounds sharing port 443 or overlapping port_hopping.
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_file":"/a.pem","tls_key_file":"/a.key"},{"tag":"tuic","protocol":"tuic","port":443,"tls_cert_file":"/a.pem","tls_key_file":"/a.key"}]}`)
	require.Error(t, err)
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_file":"/a.pem","tls_key_file":"/a.key","port_hopping":"8000-9000"},{"tag":"tuic","protocol":"tuic","port":8443,"tls_cert_file":"/a.pem","tls_key_file":"/a.key"}]}`)
	require.Error(t, err)
}

func TestSingboxDriverRenderAllProtocolsAndRedaction(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)

	cfgJSON := `{
		"client_inbounds": [
			{
				"tag": "hy2-main",
				"protocol": "hysteria2",
				"port": 443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"tls_sni": "hy2.example.com",
				"masquerade": "https://example.com",
				"obfs": "salamander",
				"obfs_password": "secret-obfs-password",
				"up_mbps": 50,
				"down_mbps": 100
			},
			{
				"tag": "tuic-main",
				"protocol": "tuic",
				"port": 8443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"tls_sni": "tuic.example.com",
				"congestion_control": "bbr",
				"zero_rtt_handshake": true
			},
			{
				"tag": "anytls-main",
				"protocol": "anytls",
				"port": 9443,
				"tls_cert_file": "/etc/ssl/certs/node.pem",
				"tls_key_file": "/etc/ssl/private/node.key",
				"tls_sni": "anytls.example.com",
				"padding_scheme": ["stop=8", "0=30-30"]
			},
			{
				"tag": "vless-ws",
				"protocol": "vless",
				"port": 2053,
				"transport": "ws",
				"ws_path": "/ws",
				"security_mode": "reality"
			}
		]
	}`

	sbNode := topology.NodeConfig{
		ID:                1,
		Name:              "sb-1",
		Enabled:           true,
		CoreType:          core.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.10",
		RealityMode:       topology.RealityModeExternal,
		RealitySNI:        "cdn.example.com",
		RealityDest:       "cdn.example.com:443",
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    "a1b2c3d4",
		CoreConfigJSON:    cfgJSON,
	}

	userUUID := "11111111-2222-4333-8444-555555555555"
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbNode},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "c-hy2", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-main",
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
			{
				ID: 2, Name: "c-tuic", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "tuic-main",
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
			{
				ID: 3, Name: "c-anytls", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-main",
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
			{
				ID: 4, Name: "c-vless", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "vless-ws",
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 2, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 3, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 4, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	rendered, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
	require.NoError(t, err)
	if rendered.Format != core.FormatJSON {
		t.Fatalf("expected format %q, got %q", core.FormatJSON, rendered.Format)
	}
	assert.NotEmpty(t, rendered.FullHash)

	var wireDoc map[string]any
	require.NoError(t, json.Unmarshal(rendered.WireConfig, &wireDoc))
	inbs := sliceOfMaps(wireDoc["inbounds"])
	require.Len(t, inbs, 4)

	assert.Contains(t, string(rendered.WireConfig), `"type": "hysteria2"`)
	assert.Contains(t, string(rendered.WireConfig), `"type": "tuic"`)
	assert.Contains(t, string(rendered.WireConfig), `"type": "anytls"`)
	assert.Contains(t, string(rendered.WireConfig), `"type": "vless"`)
	assert.Contains(t, string(rendered.WireConfig), "secret-obfs-password")
	assert.Contains(t, string(rendered.WireConfig), priv)

	// Redacted wire config must mask private_key, password, obfs_password, and user uuids.
	redactedStr := string(rendered.RedactedWireConfig)
	assert.NotContains(t, redactedStr, "secret-obfs-password")
	assert.NotContains(t, redactedStr, priv)
	assert.NotContains(t, redactedStr, userUUID)
	assert.Contains(t, redactedStr, core.RedactedSecretValue)

	// Verify ClientInbounds L4 passthrough flags.
	inbDescs, err := drv.ClientInbounds(core.NodeContextFromNode(sbNode))
	require.NoError(t, err)
	require.Len(t, inbDescs, 4)
	assert.False(t, inbDescs[0].SupportsL4Passthrough) // hysteria2 UDP
	assert.False(t, inbDescs[1].SupportsL4Passthrough) // tuic UDP
	assert.True(t, inbDescs[2].SupportsL4Passthrough)  // anytls TCP
	assert.True(t, inbDescs[3].SupportsL4Passthrough)  // vless TCP
}

func TestSingboxMultiHopCrossCoreChainsAndFailClosed(t *testing.T) {
	reg := driver.DefaultRegistry()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)
	priv3, pub3 := testSingboxKeys(t)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", WGIP: "10.250.0.1",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}]}`,
	}
	xrayExit := topology.NodeConfig{
		ID: 2, Name: "xray-exit", Enabled: true, CoreType: core.CoreTypeXray,
		PublicIPv4: "198.51.100.2", WGIP: "10.250.0.2",
		TransitTransport: topology.TransitTransportVision,
		RealityMode:      topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
	}
	xrayEntry := topology.NodeConfig{
		ID: 3, Name: "xray-entry", Enabled: true, CoreType: core.CoreTypeXray,
		PublicIPv4: "198.51.100.3", WGIP: "10.250.0.3",
		RealityMode: topology.RealityModeExternal, RealitySNI: "xentry.example.com", RealityDest: "xentry.example.com:443",
		RealityPrivateKey: priv3, RealityPublicKey: pub3, RealityShortID: "5566eeff",
	}

	userUUID := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	userUUID2 := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeef"
	transit1 := "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff"
	transit2 := "cccccccc-dddd-4eee-8fff-000000000000"
	transit3 := "dddddddd-eeee-4fff-8000-111111111111"

	// Chain 1: sb-entry -> xray-exit via vision
	// Chain 2: sb-entry -> xray-exit via wg0
	// Chain 3: xray-entry -> xray-exit via wg0 (mixed wg0 on xray-exit!)
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit, xrayEntry},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "sb-to-xray-vision", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transit1},
				},
			},
			{
				ID: 2, Name: "sb-to-xray-wg0", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: transit2},
				},
			},
			{
				ID: 3, Name: "xray-to-xray-wg0", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: transit3},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: userUUID, XrayEmail: "u1@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 2, ClientUUID: userUUID2, XrayEmail: "u2@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 3, ClientUUID: userUUID, XrayEmail: "u1@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	compiled, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 3)

	sbDrv := driversingbox.NewSingboxDriver()
	sbRendered, err := sbDrv.Render(core.RenderContext{State: state, NodeName: "sb-entry", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	// Because xray-exit also receives an xray->xray wg0 edge on 8444, sb-entry targets transit-wg-tcp on 8445!
	assert.Contains(t, string(sbRendered.WireConfig), `"server_port": 8445`)
	assert.Contains(t, string(sbRendered.WireConfig), `"flow": "xtls-rprx-vision"`)

	xrayDrv := driverxray.NewXrayDriver()
	xrayRendered, err := xrayDrv.Render(core.RenderContext{State: state, NodeName: "xray-exit", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	assert.Contains(t, string(xrayRendered.WireConfig), `"tag": "transit-wg"`)
	assert.Contains(t, string(xrayRendered.WireConfig), `"tag": "transit-wg-tcp"`)

	// Fail closed: singbox -> xray over public IP when xray transit_transport is xhttp.
	xrayXHTTP := xrayExit
	xrayXHTTP.TransitTransport = topology.TransitTransportXHTTP
	badState := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayXHTTP},
		Chains: []topology.ChainConfig{{
			ID: 10, Name: "bad-xhttp", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transit1},
			},
		}},
	}
	_, err = core.CompileCluster(reg, badState, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "vision")

	// Fail closed: HAProxy -> Singbox Hysteria2 UDP rejected, AnyTLS TCP allowed.
	haNode := topology.NodeConfig{ID: 4, Name: "ha-1", Enabled: true, CoreType: core.CoreTypeHAProxy, PublicIPv4: "198.51.100.4"}
	sbHybrid := sbEntry
	sbHybrid.CoreConfigJSON = `{"client_inbounds":[
		{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"hy2.example.com"},
		{"tag":"anytls-in","protocol":"anytls","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"any.example.com"}
	]}`
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, sbHybrid},
		Chains: []topology.ChainConfig{{
			ID: 20, Name: "ha-to-hy2", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 4},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 1, TransitFamily: topology.TransitFamilyIPv4},
			},
		}},
	}, false)
	require.Error(t, err)

	goodHA, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, sbHybrid},
		Chains: []topology.ChainConfig{{
			ID: 21, Name: "ha-to-anytls", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 4},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 1, TransitFamily: topology.TransitFamilyIPv4},
			},
		}},
	}, false)
	require.NoError(t, err)
	require.Len(t, goodHA.HAProxyEdgesByNodeID[4], 1)
	assert.Equal(t, 8443, goodHA.HAProxyEdgesByNodeID[4][0].TargetPort)
	assert.Equal(t, "any.example.com", goodHA.HAProxyEdgesByNodeID[4][0].DownstreamSNI)
}

func TestSingboxTemplateAndRawModes(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)
	sbNode := topology.NodeConfig{
		ID: 1, Name: "sb-tpl", Enabled: true, CoreType: core.CoreTypeSingbox,
		ConfigMode:     core.ConfigModeTemplate,
		ConfigTemplate: `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:9090"}}}`,
		PublicIPv4:     "198.51.100.1",
		RealityMode:    topology.RealityModeExternal, RealitySNI: "tpl.example.com", RealityDest: "tpl.example.com:443",
		RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "abcd1234",
	}
	res, err := drv.Render(core.RenderContext{
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{sbNode},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "c1", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			}},
		},
		NodeName: "sb-tpl",
	})
	require.NoError(t, err)
	assert.Contains(t, string(res.WireConfig), `"external_controller": "127.0.0.1:9090"`)

	// Raw mode accepts valid sing-box JSON and rejects xhttp or non-loopback plaintext VLESS.
	rawOK := `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	require.NoError(t, drv.ValidateWireConfig([]byte(rawOK)))

	rawBadXHTTP := `{"inbounds":[{"type":"vless","tag":"v1","listen":"::","listen_port":443,"tls":{"enabled":true},"transport":{"type":"xhttp"}}]}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(rawBadXHTTP)), core.ErrInvalidRawConfig)

	rawBadPlaintext := `{"inbounds":[{"type":"vless","tag":"v1","listen":"0.0.0.0","listen_port":443}]}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(rawBadPlaintext)), core.ErrInvalidRawConfig)
}

func TestSingboxToSingboxAndGatewayChains(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-1", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.11", WGIP: "10.250.0.11",
		RealityMode: topology.RealityModeExternal, RealitySNI: "n1.example.com", RealityDest: "n1.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "11223344",
	}
	sbExitWS := topology.NodeConfig{
		ID: 2, Name: "sb-2", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.12", WGIP: "10.250.0.12",
		RealityMode: topology.RealityModeExternal, RealitySNI: "n2.example.com", RealityDest: "n2.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "55667788",
		CoreConfigJSON: `{"transit_transport":"grpc","transit_grpc_service_name":"tr-grpc"}`,
	}

	userUUID := "11111111-1111-4111-8111-111111111111"
	userUUID2 := "22222222-2222-4222-8222-222222222222"
	transitUUID := "33333333-3333-4333-8333-333333333333"
	gwCfg := &upstream.NormalizedConfig{
		Version:  1,
		Protocol: upstream.ProtocolSOCKS,
		Host:     "203.0.113.50",
		Port:     1080,
		SOCKS:    &upstream.SOCKSSpec{},
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, sbExitWS},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "sb-to-sb-grpc", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transitUUID},
				},
			},
			{
				ID: 2, Name: "sb-to-gw", Enabled: true, EgressMode: topology.ChainModeGateway, GatewayID: 9, GatewayConfig: gwCfg,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: userUUID, XrayEmail: "u1@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 2, ClientUUID: userUUID2, XrayEmail: "u2@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	r1, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
	require.NoError(t, err)
	assert.Contains(t, string(r1.WireConfig), `"service_name": "tr-grpc"`)
	assert.Contains(t, string(r1.WireConfig), `"type": "socks"`)

	r2, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-2"})
	require.NoError(t, err)
	assert.Contains(t, string(r2.WireConfig), `"service_name": "tr-grpc"`)

	// Reject xhttp gateway attached to singbox.
	badGW := state
	badGW.Chains = append([]topology.ChainConfig(nil), state.Chains...)
	badGW.Chains[1].GatewayConfig = &upstream.NormalizedConfig{
		Version:  1,
		Protocol: upstream.ProtocolVLESS,
		Host:     "203.0.113.50",
		Port:     443,
		VLESS: &upstream.VLESSSpec{
			UUID: "33333333-3333-4333-8333-333333333333",
			Stream: upstream.StreamSpec{
				Network:  "xhttp",
				Security: "tls",
				SNI:      "gw.example.com",
				Path:     "/xhttp",
			},
		},
	}
	_, err = drv.Render(core.RenderContext{State: badGW, NodeName: "sb-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "xhttp")
}

func TestSingboxDriverRedactOutboundUUIDs(t *testing.T) {
	reg := driver.DefaultRegistry()
	drv, ok := reg.Get(core.CoreTypeSingbox)
	require.True(t, ok)

	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)
	const (
		userUUID    = "11111111-1111-4111-8111-111111111111"
		userUUID2   = "44444444-4444-4444-8444-444444444444"
		transitUUID = "22222222-2222-4222-8222-222222222222"
		gatewayUUID = "33333333-3333-4333-8333-333333333333"
	)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", WGIP: "10.250.0.1",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}]}`,
	}
	sbExit := topology.NodeConfig{
		ID: 2, Name: "sb-exit", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.2", WGIP: "10.250.0.2",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
		CoreConfigJSON: `{"transit_transport":"ws","client_inbounds":[{"tag":"hy2-in","protocol":"hysteria2","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key"}]}`,
	}
	vlessGW := &upstream.NormalizedConfig{
		Version:  1,
		Protocol: upstream.ProtocolVLESS,
		Host:     "203.0.113.50",
		Port:     443,
		VLESS: &upstream.VLESSSpec{
			UUID: gatewayUUID,
			Stream: upstream.StreamSpec{
				Network:  "ws",
				Security: "tls",
				SNI:      "gw.example.com",
				Path:     "/ws",
			},
		},
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, sbExit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "sb-transit", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transitUUID},
				},
			},
			{
				ID: 2, Name: "sb-vless-gw", Enabled: true, EgressMode: topology.ChainModeGateway, GatewayID: 9, GatewayConfig: vlessGW,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: userUUID, XrayEmail: "u1@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 2, ClientUUID: userUUID2, XrayEmail: "u2@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	rendered, renderErr := drv.Render(core.RenderContext{State: state, NodeName: "sb-entry"})
	require.NoError(t, renderErr)
	assert.Contains(t, string(rendered.WireConfig), transitUUID)
	assert.Contains(t, string(rendered.WireConfig), gatewayUUID)
	assert.NotContains(t, string(rendered.RedactedWireConfig), transitUUID)
	assert.NotContains(t, string(rendered.RedactedWireConfig), gatewayUUID)
	assert.Contains(t, string(rendered.RedactedWireConfig), core.RedactedSecretValue)
}

func TestSingboxDriverLoopbackAPIsMultiHopUsersAndFailClosed(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	assert.True(t, drv.Spec().Capabilities.SupportsTrafficStats)
	assert.False(t, drv.Spec().Capabilities.SupportsLiveUserSync)

	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", WGIP: "10.250.0.1",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}]}`,
	}
	sbExit := topology.NodeConfig{
		ID: 2, Name: "sb-exit", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.2", WGIP: "10.250.0.2",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, sbExit},
		Chains: []topology.ChainConfig{{
			ID: 7, Name: "sb-multihop", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "22222222-2222-4222-8222-222222222222"},
			},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 7, ClientUUID: "11111111-1111-4111-8111-111111111111", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	bothTags := &proto.CoreBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: true}
	entryCtx := core.NodeContextFromNode(sbEntry)
	entryCtx.BuildTags = bothTags
	exitCtx := core.NodeContextFromNode(sbExit)
	exitCtx.BuildTags = bothTags

	// Entry hop (hop_order=0) tracks alice@example.com#c7 in experimental.v2ray_api.stats.users + loopback APIs.
	entryRendered, err := drv.Render(core.RenderContext{
		State:    state,
		NodeName: "sb-entry",
		Nodes:    map[int64]core.NodeContext{sbEntry.ID: entryCtx, sbExit.ID: exitCtx},
	})
	require.NoError(t, err)
	var entryDoc map[string]any
	require.NoError(t, json.Unmarshal(entryRendered.WireConfig, &entryDoc))
	exp := mapVal(entryDoc["experimental"])
	require.NotNil(t, exp)
	v2 := mapVal(exp["v2ray_api"])
	require.NotNil(t, v2)
	assert.Equal(t, "127.0.0.1:10085", v2["listen"])
	stats := mapVal(v2["stats"])
	assert.Equal(t, true, stats["enabled"])
	assert.Equal(t, []any{"alice@example.com#c7"}, stats["users"])
	clash := mapVal(exp["clash_api"])
	require.NotNil(t, clash)
	assert.Equal(t, "127.0.0.1:9090", clash["external_controller"])

	// Transit exit hop (hop_order=1) must NOT add transit-c7-h1 to stats.users (zero double-counting).
	exitRendered, err := drv.Render(core.RenderContext{
		State:    state,
		NodeName: "sb-exit",
		Nodes:    map[int64]core.NodeContext{sbEntry.ID: entryCtx, sbExit.ID: exitCtx},
	})
	require.NoError(t, err)
	var exitDoc map[string]any
	require.NoError(t, json.Unmarshal(exitRendered.WireConfig, &exitDoc))
	exitV2 := mapVal(mapVal(exitDoc["experimental"])["v2ray_api"])
	exitUsers := mapVal(exitV2["stats"])["users"]
	assert.Empty(t, exitUsers)

	// Fail-closed: client_inbounds and transit_port cannot collide with 10085 or 9090.
	_, err = drv.NormalizeCoreConfig(`{"transit_port":10085}`)
	require.Error(t, err)
	_, err = drv.NormalizeCoreConfig(`{"transit_port":9090}`)
	require.Error(t, err)
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"v1","protocol":"vless","port":10085}]}`)
	require.Error(t, err)
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"v1","protocol":"vless","port":9090}]}`)
	require.Error(t, err)

	// Fail-closed: raw & template modes reject non-loopback v2ray_api / clash_api and redact clash_api.secret.
	for _, badRaw := range []string{
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"experimental":{"v2ray_api":{"listen":"0.0.0.0:10085"}}}`,
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"experimental":{"v2ray_api":{"listen":"198.51.100.5:10085"}}}`,
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"experimental":{"clash_api":{"external_controller":"0.0.0.0:9090"}}}`,
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"experimental":{"clash_api":{"external_controller":"localhost:9090"}}}`,
		`{"inbounds":[{"type":"vless","tag":"v1","listen":"::","listen_port":9091,"tls":{"enabled":true}}],"experimental":{"clash_api":{"external_controller":"127.0.0.1:9091"}}}`,
	} {
		require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRaw)), core.ErrInvalidRawConfig, badRaw)
	}

	// Template mode validates loopback and preserves clash_api.secret while redacting it in RedactedWireConfig.
	tplBad := sbEntry
	tplBad.ConfigMode = core.ConfigModeTemplate
	tplBad.ConfigTemplate = `{"experimental":{"clash_api":{"external_controller":"0.0.0.0:9090"}}}`
	require.ErrorIs(t, drv.ValidateNode(core.NodeContextFromNode(tplBad)), core.ErrInvalidTemplate)

	tplGood := sbEntry
	tplGood.ConfigMode = core.ConfigModeTemplate
	tplGood.ConfigTemplate = `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:9091","secret":"clash-secret-token"}}}`
	tplGoodCtx := core.NodeContextFromNode(tplGood)
	tplGoodCtx.BuildTags = bothTags
	require.NoError(t, drv.ValidateNode(tplGoodCtx))
	tplRes, err := drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{tplGood, sbExit}, Chains: state.Chains, Bindings: state.Bindings},
		NodeName: "sb-entry",
		Nodes:    map[int64]core.NodeContext{tplGood.ID: tplGoodCtx, sbExit.ID: exitCtx},
	})
	require.NoError(t, err)
	assert.Contains(t, string(tplRes.WireConfig), `"external_controller": "127.0.0.1:9091"`)
	assert.Contains(t, string(tplRes.WireConfig), `"listen": "127.0.0.1:10085"`)
	assert.Contains(t, string(tplRes.WireConfig), `"clash-secret-token"`)
	assert.NotContains(t, string(tplRes.RedactedWireConfig), `"clash-secret-token"`)
}

func TestSingboxDriverBuildTagsOptionalAPIs(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)
	sb := topology.NodeConfig{
		ID: 1, Name: "sb-1", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", WGIP: "10.250.0.1",
		RealityMode: topology.RealityModeExternal, RealitySNI: "sb.example.com", RealityDest: "sb.example.com:443",
		RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "1122aabb",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"sb.example.com"}]}`,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sb},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "direct", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	renderWithTags := func(node topology.NodeConfig, tags *proto.CoreBuildTags) map[string]any {
		t.Helper()
		nc := core.NodeContextFromNode(node)
		nc.BuildTags = tags
		res, err := drv.Render(core.RenderContext{
			State:    topology.ClusterState{Nodes: []topology.NodeConfig{node}, Chains: state.Chains, Bindings: state.Bindings},
			NodeName: node.Name,
			Nodes:    map[int64]core.NodeContext{node.ID: nc},
		})
		require.NoError(t, err)
		var doc map[string]any
		require.NoError(t, json.Unmarshal(res.WireConfig, &doc))
		return doc
	}

	// Unknown tags (nil and Known=false): omit v2ray_api, keep clash_api (matches official SagerNet binaries).
	for _, unknown := range []*proto.CoreBuildTags{nil, {Known: false}} {
		exp := mapVal(renderWithTags(sb, unknown)["experimental"])
		require.NotNil(t, exp)
		assert.Nil(t, exp["v2ray_api"])
		assert.Equal(t, "127.0.0.1:9090", mapVal(exp["clash_api"])["external_controller"])
	}

	// Official SagerNet tags: omit v2ray_api, keep clash_api.
	official := &proto.CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}
	offExp := mapVal(renderWithTags(sb, official)["experimental"])
	require.NotNil(t, offExp)
	assert.Nil(t, offExp["v2ray_api"])
	assert.Equal(t, "127.0.0.1:9090", mapVal(offExp["clash_api"])["external_controller"])

	// Minimal build without either API omits experimental completely.
	minimal := &proto.CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: false}
	minDoc := renderWithTags(sb, minimal)
	_, hasMinExp := minDoc["experimental"]
	assert.False(t, hasMinExp)

	// V2Ray-only build keeps v2ray_api and omits clash_api.
	v2Only := &proto.CoreBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: false}
	v2Exp := mapVal(renderWithTags(sb, v2Only)["experimental"])
	require.NotNil(t, v2Exp)
	assert.Equal(t, "127.0.0.1:10085", mapVal(v2Exp["v2ray_api"])["listen"])
	assert.Nil(t, v2Exp["clash_api"])

	// Template mode on official build omits v2ray_api, allows clash_api on 10085 without false collision,
	// and preserves cache_file on minimal build.
	tplOfficial := sb
	tplOfficial.ConfigMode = core.ConfigModeTemplate
	tplOfficial.ConfigTemplate = `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:10085"}}}`
	tplOffCtx := core.NodeContextFromNode(tplOfficial)
	tplOffCtx.BuildTags = official
	require.NoError(t, drv.ValidateNode(tplOffCtx))
	tplOffExp := mapVal(renderWithTags(tplOfficial, official)["experimental"])
	assert.Nil(t, tplOffExp["v2ray_api"])
	assert.Equal(t, "127.0.0.1:10085", mapVal(tplOffExp["clash_api"])["external_controller"])

	tplMinimal := sb
	tplMinimal.ConfigMode = core.ConfigModeTemplate
	tplMinimal.ConfigTemplate = `{"experimental":{"cache_file":{"enabled":true}}}`
	tplMinExp := mapVal(renderWithTags(tplMinimal, minimal)["experimental"])
	require.NotNil(t, tplMinExp)
	assert.Equal(t, true, mapVal(tplMinExp["cache_file"])["enabled"])
	assert.Nil(t, tplMinExp["v2ray_api"])
	assert.Nil(t, tplMinExp["clash_api"])

	tplMinimalEmpty := sb
	tplMinimalEmpty.ConfigMode = core.ConfigModeTemplate
	tplMinimalEmpty.ConfigTemplate = `{}`
	_, hasTplMinEmptyExp := renderWithTags(tplMinimalEmpty, minimal)["experimental"]
	assert.False(t, hasTplMinEmptyExp)

	// Explicit user-supplied v2ray_api in template on official build is preserved (never silently stripped)
	// and still validated for loopback / stats.enabled.
	tplExplicitV2 := sb
	tplExplicitV2.ConfigMode = core.ConfigModeTemplate
	tplExplicitV2.ConfigTemplate = `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:10085","stats":{"enabled":true}}}}`
	tplExplicitExp := mapVal(renderWithTags(tplExplicitV2, official)["experimental"])
	assert.Equal(t, "127.0.0.1:10085", mapVal(tplExplicitExp["v2ray_api"])["listen"])

	tplBadStats := sb
	tplBadStats.ConfigMode = core.ConfigModeTemplate
	tplBadStats.ConfigTemplate = `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:10085","stats":{"enabled":false}}}}`
	tplBadStatsCtx := core.NodeContextFromNode(tplBadStats)
	tplBadStatsCtx.BuildTags = official
	require.ErrorIs(t, drv.ValidateNode(tplBadStatsCtx), core.ErrInvalidTemplate)
}
