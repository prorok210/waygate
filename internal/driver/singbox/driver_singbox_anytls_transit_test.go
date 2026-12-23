package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxAnyTLSTransitDescriptorsGraphAndRender(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	priv, pub, sid := kp.PrivateKey, kp.PublicKey, "0123456789abcdef"
	sbRelay := topology.NodeConfig{
		ID:                1,
		Name:              "sb-relay",
		CoreType:          core.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.11",
		RealityMode:       topology.RealityModeSelfSteal,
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
	xrRelay.ClientTransport = topology.ClientTransportVision
	xrRelay.TransitTransport = topology.TransitTransportVision

	sbExit := topology.NodeConfig{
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
		RealityMode:       topology.RealityModeSelfSteal,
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
	assert.Equal(t, topology.ClientProtocolVLESS, descs[0].Protocol)
	assert.Equal(t, topology.ClientProtocolAnyTLS, descs[1].Protocol)
	assert.Equal(t, topology.ClientProtocolAnyTLS, descs[1].Transport)
	assert.Equal(t, topology.SecurityModeTLS, descs[1].SecurityMode)
	assert.Equal(t, []string{"h2"}, descs[1].ALPN)

	// Auto selection never picks anytls on xray -> singbox or singbox -> xray.
	autoXR, found := core.ResolveEffectiveTransitInbound(descs, core.CoreTypeXray, core.CoreTypeSingbox, topology.TransitFamilyIPv4, "")
	require.True(t, found)
	assert.Equal(t, topology.ClientProtocolVLESS, autoXR.Protocol)

	onlyAnyTLS := []core.TransitInboundDescriptor{descs[1]}
	_, ok := topology.CompatibleSingboxToXrayTransitInboundPriority(descs[1].Protocol, descs[1].Transport)
	assert.False(t, ok)
	picked, found := core.ResolveEffectiveTransitInbound(onlyAnyTLS, core.CoreTypeSingbox, core.CoreTypeXray, topology.TransitFamilyIPv4, "")
	assert.False(t, found)
	assert.Empty(t, picked.Tag)

	hopUUID := "22222222-3333-4444-5555-666666666666"
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbRelay, sbExit},
		Chains: []topology.ChainConfig{{
			ID:         11,
			Name:       "sb-sb-anytls",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbRelay.ID, TransitFamily: topology.TransitFamilyIPv4},
				{
					HopOrder:          1,
					Kind:              topology.ChainHopKindNode,
					NodeID:            sbExit.ID,
					TransitFamily:     topology.TransitFamilyIPv4,
					TransitInboundTag: "anytls-8445",
					TransitUUID:       hopUUID,
				},
			},
		}},
		Bindings: []topology.SubscriptionBinding{{
			XrayEmail:  "alice@example.com",
			SubToken:   "tok-11",
			ChainID:    11,
			ClientUUID: "bbbbbbbb-cccc-dddd-eeee-ffffffffffff",
			Status:     topology.UserStatusActive,
			Enabled:    true,
		}},
	}

	compiled, err := core.CompileCluster(driver.DefaultRegistry(), state, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 1)

	// Render relay outbound and verify anytls fields + redaction.
	relayRes, err := drv.Render(core.RenderContext{State: state, NodeName: sbRelay.Name, Compiled: compiled})
	require.NoError(t, err)
	var relayDoc map[string]any
	require.NoError(t, json.Unmarshal(relayRes.WireConfig, &relayDoc))
	relayObs := sliceOfMaps(relayDoc["outbounds"])
	var anytlsOut map[string]any
	for _, ob := range relayObs {
		if strVal(ob["type"]) == topology.ClientProtocolAnyTLS {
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
	exitRes, err := drv.Render(core.RenderContext{State: state, NodeName: sbExit.Name, Compiled: compiled})
	require.NoError(t, err)
	var exitDoc map[string]any
	require.NoError(t, json.Unmarshal(exitRes.WireConfig, &exitDoc))
	exitInbs := sliceOfMaps(exitDoc["inbounds"])
	require.Len(t, exitInbs, 1)
	assert.Equal(t, topology.ClientProtocolAnyTLS, exitInbs[0]["type"])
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
	badState.Nodes = []topology.NodeConfig{xrRelay, sbExit}
	badState.Chains = []topology.ChainConfig{{
		ID:         12,
		Name:       "xr-sb-anytls",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrRelay.ID, TransitFamily: topology.TransitFamilyIPv4},
			{
				HopOrder:          1,
				Kind:              topology.ChainHopKindNode,
				NodeID:            sbExit.ID,
				TransitFamily:     topology.TransitFamilyIPv4,
				TransitInboundTag: "anytls-8445",
				TransitUUID:       hopUUID,
			},
		},
	}}
	_, err = core.CompileCluster(driver.DefaultRegistry(), badState, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	badState.Chains[0].Hops[1].TransitInboundTag = "grpc-8446"
	badState.Chains[0].Hops[1].FallbackTransitInboundTag = "anytls-8445"
	_, err = core.CompileCluster(driver.DefaultRegistry(), badState, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	// ValidateWireConfig rejects plaintext anytls inbound fail-closed.
	err = drv.ValidateWireConfig([]byte(`{"inbounds":[{"type":"anytls","tag":"at-in","listen":"::","listen_port":8445}]}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tls.enabled=true")
}
