package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
)

func TestSingboxAnyTLSTransitDescriptorsGraphAndRender(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	priv, pub, sid := kp.PrivateKey, kp.PublicKey, "0123456789abcdef"
	sbRelay := xray.NodeConfig{
		ID:                1,
		Name:              "sb-relay",
		CoreType:          core.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.11",
		RealityMode:       xray.RealityModeSelfSteal,
		RealitySNI:        "relay.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    sid,
		Enabled:           true,
	}
	xrRelay := sbRelay
	xrRelay.ID = 3
	xrRelay.Name = "xr-relay"
	xrRelay.CoreType = core.CoreTypeXray
	xrRelay.ClientTransport = xray.ClientTransportVision
	xrRelay.TransitTransport = xray.TransitTransportVision

	sbExit := xray.NodeConfig{
		ID:       2,
		Name:     "sb-exit",
		CoreType: core.CoreTypeSingbox,
		CoreConfigJSON: `{
			"transit_inbounds": [
				{
					"tag": "anytls-8445",
					"protocol": "anytls",
					"port": 8445,
					"tls_cert_file": "/etc/sing-box/cert.pem",
					"tls_key_file": "/etc/sing-box/key.pem",
					"tls_sni": "exit.example.com",
					"tls_alpn": ["h2"],
					"padding_scheme": ["stop=8", "0=30-30"],
					"idle_session_check_interval": "15s",
					"idle_session_timeout": "45s",
					"min_idle_session": 2
				},
				{
					"tag": "grpc-8446",
					"port": 8446,
					"transport": "grpc",
					"security_mode": "reality"
				}
			]
		}`,
		PublicIPv4:        "198.51.100.12",
		PublicDomain:      "exit.example.com",
		RealityMode:       xray.RealityModeSelfSteal,
		RealitySNI:        "exit.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    sid,
		Enabled:           true,
	}

	drv := driversingbox.NewSingboxDriver()
	descs, err := drv.TransitInbounds(core.NodeContextFromNode(sbExit))
	require.NoError(t, err)
	require.Len(t, descs, 3)
	assert.Equal(t, xray.ClientProtocolVLESS, descs[0].Protocol)
	assert.Equal(t, xray.ClientProtocolAnyTLS, descs[1].Protocol)
	assert.Equal(t, xray.ClientProtocolAnyTLS, descs[1].Transport)
	assert.Equal(t, xray.SecurityModeTLS, descs[1].SecurityMode)
	assert.Equal(t, []string{"h2"}, descs[1].ALPN)

	// Auto selection never picks anytls on xray -> singbox or singbox -> xray.
	autoXR, found := core.ResolveEffectiveTransitInbound(descs, core.CoreTypeXray, core.CoreTypeSingbox, xray.TransitFamilyIPv4, "")
	require.True(t, found)
	assert.Equal(t, xray.ClientProtocolVLESS, autoXR.Protocol)

	onlyAnyTLS := []core.TransitInboundDescriptor{descs[1]}
	_, ok := xray.CompatibleSingboxToXrayTransitInboundPriority(descs[1].Protocol, descs[1].Transport)
	assert.False(t, ok)
	picked, found := core.ResolveEffectiveTransitInbound(onlyAnyTLS, core.CoreTypeSingbox, core.CoreTypeXray, xray.TransitFamilyIPv4, "")
	assert.False(t, found)
	assert.Empty(t, picked.Tag)

	hopUUID := "22222222-3333-4444-5555-666666666666"
	state := xray.ClusterState{
		Nodes: []xray.NodeConfig{sbRelay, sbExit},
		Chains: []xray.ChainConfig{{
			ID:         11,
			Name:       "sb-sb-anytls",
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []xray.ChainHopConfig{
				{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: sbRelay.ID, TransitFamily: xray.TransitFamilyIPv4},
				{
					HopOrder:          1,
					Kind:              xray.ChainHopKindNode,
					NodeID:            sbExit.ID,
					TransitFamily:     xray.TransitFamilyIPv4,
					TransitInboundTag: "anytls-8445",
					TransitUUID:       hopUUID,
				},
			},
		}},
		Bindings: []xray.SubscriptionBinding{{
			XrayEmail:  "alice@example.com",
			SubToken:   "tok-11",
			ChainID:    11,
			ClientUUID: "bbbbbbbb-cccc-dddd-eeee-ffffffffffff",
			Status:     xray.UserStatusActive,
			Enabled:    true,
		}},
	}

	graph, err := core.ResolveChainGraph(core.DefaultRegistry(), state)
	require.NoError(t, err)
	require.Len(t, graph.Chains, 1)

	// Render relay outbound and verify anytls fields + redaction.
	relayRes, err := drv.Render(core.RenderContext{State: state, NodeName: sbRelay.Name, Graph: graph})
	require.NoError(t, err)
	var relayDoc map[string]any
	require.NoError(t, json.Unmarshal(relayRes.WireConfig, &relayDoc))
	relayObs := sliceOfMaps(relayDoc["outbounds"])
	var anytlsOut map[string]any
	for _, ob := range relayObs {
		if strVal(ob["type"]) == xray.ClientProtocolAnyTLS {
			anytlsOut = ob
		}
	}
	require.NotNil(t, anytlsOut)
	assert.Equal(t, hopUUID, anytlsOut["password"])
	assert.Equal(t, "15s", anytlsOut["idle_session_check_interval"])
	assert.Equal(t, "45s", anytlsOut["idle_session_timeout"])
	assert.EqualValues(t, 2, anytlsOut["min_idle_session"])
	assert.NotContains(t, anytlsOut, "uuid")
	assert.NotContains(t, anytlsOut, "flow")
	assert.NotContains(t, anytlsOut, "packet_encoding")
	assert.NotContains(t, anytlsOut, "transport")
	assert.NotContains(t, anytlsOut, "padding_scheme")
	tlsOut := mapVal(anytlsOut["tls"])
	assert.Equal(t, true, tlsOut["enabled"])
	assert.Equal(t, "exit.example.com", tlsOut["server_name"])
	assert.NotContains(t, string(relayRes.RedactedWireConfig), hopUUID)

	// Render exit inbound and verify anytls fields + auth_user routing + redaction.
	exitRes, err := drv.Render(core.RenderContext{State: state, NodeName: sbExit.Name, Graph: graph})
	require.NoError(t, err)
	var exitDoc map[string]any
	require.NoError(t, json.Unmarshal(exitRes.WireConfig, &exitDoc))
	exitInbs := sliceOfMaps(exitDoc["inbounds"])
	require.Len(t, exitInbs, 1)
	assert.Equal(t, xray.ClientProtocolAnyTLS, exitInbs[0]["type"])
	assert.Equal(t, []any{"stop=8", "0=30-30"}, exitInbs[0]["padding_scheme"])
	assert.NotContains(t, exitInbs[0], "transport")
	assert.NotContains(t, exitInbs[0], "fallback")
	assert.NotContains(t, exitInbs[0], "idle_session_timeout")
	users := sliceOfMaps(exitInbs[0]["users"])
	require.Len(t, users, 1)
	assert.Equal(t, "transit-c11-h1", users[0]["name"])
	assert.Equal(t, hopUUID, users[0]["password"])
	assert.NotContains(t, users[0], "uuid")
	assert.NotContains(t, users[0], "flow")
	assert.NotContains(t, string(exitRes.RedactedWireConfig), hopUUID)

	rules := sliceOfMaps(mapVal(exitDoc["route"])["rules"])
	foundRoute := false
	for _, r := range rules {
		if strVal(r["outbound"]) == "direct" {
			assert.Equal(t, []any{"transit-c11-h1"}, r["auth_user"])
			foundRoute = true
		}
	}
	assert.True(t, foundRoute)

	// Graph rejects xray -> singbox for both primary and fallback anytls transit inbound.
	badState := state
	badState.Nodes = []xray.NodeConfig{xrRelay, sbExit}
	badState.Chains = []xray.ChainConfig{{
		ID:         12,
		Name:       "xr-sb-anytls",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []xray.ChainHopConfig{
			{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: xrRelay.ID, TransitFamily: xray.TransitFamilyIPv4},
			{
				HopOrder:          1,
				Kind:              xray.ChainHopKindNode,
				NodeID:            sbExit.ID,
				TransitFamily:     xray.TransitFamilyIPv4,
				TransitInboundTag: "anytls-8445",
				TransitUUID:       hopUUID,
			},
		},
	}}
	_, err = core.ResolveChainGraph(core.DefaultRegistry(), badState)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	badState.Chains[0].Hops[1].TransitInboundTag = "grpc-8446"
	badState.Chains[0].Hops[1].FallbackTransitInboundTag = "anytls-8445"
	_, err = core.ResolveChainGraph(core.DefaultRegistry(), badState)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	// ValidateWireConfig rejects plaintext anytls inbound fail-closed.
	err = drv.ValidateWireConfig([]byte(`{"inbounds":[{"type":"anytls","tag":"at-in","listen":"::","listen_port":8445}]}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tls.enabled=true")
}
