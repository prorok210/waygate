package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxAnyTLSTransitInboundValidation(t *testing.T) {
	t.Parallel()

	t.Run("accepts valid anytls transit inbound with padding and session pool", func(t *testing.T) {
		raw := `{
			"transit_inbounds": [{
				"tag": "sb-anytls",
				"label": "AnyTLS Transit",
				"protocol": "anytls",
				"port": 8445,
				"security_mode": "tls",
				"tls_cert_file": "/etc/sing-box/cert.pem",
				"tls_key_file": "/etc/sing-box/key.pem",
				"tls_sni": "transit.example.com",
				"tls_alpn": ["h2", "http/1.1"],
				"padding_scheme": ["stop=8", "0=30-30", "1=100-400"],
				"idle_session_check_interval": "15s",
				"idle_session_timeout": "60s",
				"min_idle_session": 3
			}]
		}`
		cfg, err := driversingbox.ParseSingboxCoreConfig(raw)
		require.NoError(t, err)
		require.Len(t, cfg.TransitInbounds, 1)
		tin := cfg.TransitInbounds[0]
		assert.Equal(t, topology.ClientProtocolAnyTLS, tin.EffectiveProtocol())
		assert.Equal(t, topology.SecurityModeTLS, tin.EffectiveSecurityMode())
		assert.Empty(t, tin.EffectiveTransport())
		assert.Equal(t, []string{"stop=8", "0=30-30", "1=100-400"}, tin.PaddingScheme)
		assert.Equal(t, "15s", tin.IdleSessionCheckInterval)
		assert.Equal(t, "60s", tin.IdleSessionTimeout)
		assert.Equal(t, 3, tin.MinIdleSession)
	})

	t.Run("defaults protocol to vless and rejects anytls fields on vless", func(t *testing.T) {
		cfg, err := driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"vless-8445","port":8445}]}`)
		require.NoError(t, err)
		assert.Equal(t, topology.ClientProtocolVLESS, cfg.TransitInbounds[0].EffectiveProtocol())
		assert.Equal(t, topology.TransitTransportVision, cfg.TransitInbounds[0].EffectiveTransport())

		_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"vless-8445","port":8445,"padding_scheme":["stop=4"]}]}`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "anytls fields")

		_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"vless-8445","port":8445,"min_idle_session":2}]}`)
		require.Error(t, err)
	})

	t.Run("rejects incompatible security modes, transport fields, and fallback", func(t *testing.T) {
		cases := []struct {
			name string
			json string
		}{
			{"reality security", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"security_mode":"reality"}]}`},
			{"none security", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"security_mode":"none"}]}`},
			{"vless transport", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"transport":"vision"}]}`},
			{"ws_path", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"ws_path":"/ws"}]}`},
			{"ws_host", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"ws_host":"example.com"}]}`},
			{"grpc_service_name", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"grpc_service_name":"svc"}]}`},
			{"reality_sni", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"reality_sni":"cdn.example.com"}]}`},
			{"none_listen_addr", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"none_listen_addr":"127.0.0.1"}]}`},
			{"unsupported fallback", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"fallback":{"server":"127.0.0.1","server_port":8080}}]}`},
			{"unknown protocol", `{"transit_inbounds":[{"tag":"at1","protocol":"hysteria2","port":8445}]}`},
			{"invalid idle duration", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"idle_session_timeout":"0s"}]}`},
			{"negative min_idle_session", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"min_idle_session":-1}]}`},
			{"excessive min_idle_session", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"min_idle_session":2000}]}`},
			{"empty padding line", `{"transit_inbounds":[{"tag":"at1","protocol":"anytls","port":8445,"padding_scheme":[" "]}]}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := driversingbox.ParseSingboxCoreConfig(tc.json)
				require.Error(t, err)
			})
		}
	})

	t.Run("compatible priority rejects anytls even with transport string", func(t *testing.T) {
		_, ok := topology.CompatibleSingboxToXrayTransitInboundPriority(topology.ClientProtocolAnyTLS, topology.TransitTransportGRPC)
		assert.False(t, ok)
		prio, ok := topology.CompatibleSingboxToXrayTransitInboundPriority(topology.ClientProtocolVLESS, topology.TransitTransportGRPC)
		assert.True(t, ok)
		assert.Equal(t, 0, prio)
	})
}

func TestSingboxAnyTLSTransitCrossCoreAndPlan(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	priv, pub, sid := kp.PrivateKey, kp.PublicKey, "0123456789abcdef"
	sbRelay := topology.NodeConfig{
		ID:                1,
		Name:              "sb-relay",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.1",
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
	xrRelay.CoreType = topology.CoreTypeXray
	xrRelay.ClientTransport = topology.ClientTransportVision
	xrRelay.TransitTransport = topology.TransitTransportVision

	sbExit := topology.NodeConfig{
		ID:       2,
		Name:     "sb-exit",
		CoreType: topology.CoreTypeSingbox,
		CoreConfigJSON: `{
			"transit_inbounds": [
				{
					"tag": "anytls-8445",
					"protocol": "anytls",
					"port": 8445,
					"tls_cert_file": "/etc/sing-box/cert.pem",
					"tls_key_file": "/etc/sing-box/key.pem",
					"tls_sni": "exit.example.com",
					"padding_scheme": ["stop=6", "0=30-30"],
					"idle_session_check_interval": "20s",
					"idle_session_timeout": "90s",
					"min_idle_session": 4
				},
				{
					"tag": "vision-8446",
					"port": 8446,
					"transport": "vision",
					"security_mode": "reality"
				}
			]
		}`,
		PublicIPv4:        "198.51.100.2",
		PublicDomain:      "exit.example.com",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "exit.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    sid,
		Enabled:           true,
	}

	uuidHop := "11111111-2222-3333-4444-555555555555"
	uuidClient := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	t.Run("builds singbox -> singbox anytls plan with auth_user routing", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{sbRelay, sbExit},
			Chains: []topology.ChainConfig{{
				ID:         7,
				Name:       "sb-anytls-chain",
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
						TransitUUID:       uuidHop,
					},
				},
			}},
			Bindings: []topology.SubscriptionBinding{{
				XrayEmail:  "alice@example.com",
				SubToken:   "tok-1",
				ChainID:    7,
				ClientUUID: uuidClient,
				Status:     topology.UserStatusActive,
				Enabled:    true,
			}},
		}

		relayPlan, err := driversingbox.BuildSingboxNodePlan(state, sbRelay.Name)
		require.NoError(t, err)
		require.Len(t, relayPlan.NextHopOutbounds, 1)
		nh := relayPlan.NextHopOutbounds[0]
		assert.Equal(t, topology.ClientProtocolAnyTLS, nh.Protocol)
		assert.Equal(t, uuidHop, nh.UUID)
		assert.Equal(t, "20s", nh.IdleSessionCheckInterval)
		assert.Equal(t, "90s", nh.IdleSessionTimeout)
		assert.Equal(t, 4, nh.MinIdleSession)
		assert.Empty(t, nh.Transport)
		assert.Equal(t, "exit.example.com", nh.TLSSNI)

		exitPlan, err := driversingbox.BuildSingboxNodePlan(state, sbExit.Name)
		require.NoError(t, err)
		require.Len(t, exitPlan.TransitInbounds, 1)
		tin := exitPlan.TransitInbounds[0]
		assert.Equal(t, topology.ClientProtocolAnyTLS, tin.Protocol)
		assert.Equal(t, []string{"stop=6", "0=30-30"}, tin.PaddingScheme)
		assert.Empty(t, tin.Transport)
		require.Len(t, tin.Users, 1)
		assert.Equal(t, "transit-c7-h1", tin.Users[0].Email)
		assert.Empty(t, tin.Users[0].Flow)
		require.Len(t, exitPlan.TransitRoutes, 1)
		assert.Equal(t, "transit-c7-h1", exitPlan.TransitRoutes[0].UserEmail)
	})

	t.Run("rejects xray -> singbox with anytls primary or fallback", func(t *testing.T) {
		primaryState := topology.ClusterState{
			Nodes: []topology.NodeConfig{xrRelay, sbExit},
			Chains: []topology.ChainConfig{{
				ID:         8,
				Name:       "xr-to-sb-anytls",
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
						TransitUUID:       uuidHop,
					},
				},
			}},
		}
		_, err := driversingbox.BuildSingboxNodePlanWithOptions(primaryState, sbExit.Name, topology.CompileOptions{
			RequireGatewayConfig: true,
			ResolveNodeParser:    driver.DefaultRegistry().NodeParserResolver(),
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "anytls")

		fallbackState := primaryState
		fallbackState.Chains = []topology.ChainConfig{{
			ID:         9,
			Name:       "xr-to-sb-anytls-fb",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrRelay.ID, TransitFamily: topology.TransitFamilyIPv4},
				{
					HopOrder:                  1,
					Kind:                      topology.ChainHopKindNode,
					NodeID:                    sbExit.ID,
					TransitFamily:             topology.TransitFamilyIPv4,
					TransitInboundTag:         "vision-8446",
					FallbackTransitInboundTag: "anytls-8445",
					TransitUUID:               uuidHop,
				},
			},
		}}
		_, err = driversingbox.BuildSingboxNodePlanWithOptions(fallbackState, sbExit.Name, topology.CompileOptions{
			RequireGatewayConfig: true,
			ResolveNodeParser:    driver.DefaultRegistry().NodeParserResolver(),
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "anytls")
	})
}
