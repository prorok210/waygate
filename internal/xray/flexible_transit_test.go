package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func flexibleTransitTestClusterNodes() (entry, mid, exit topology.NodeConfig) {
	entry = topology.NodeConfig{
		ID: 1, Name: "entry", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "198.51.100.1", PublicIPv6: "2001:db8::1", PublicDomain: "entry.example.com",
		RealitySNI: "sni.example.com", RealityDest: "cover.example.com:443",
		RealityPrivateKey: "entry-priv-key", RealityPublicKey: "entry-pub-key", RealityShortID: "01ab",
		DirectPort: 8443, TransitPort: 8444, CoverTLSPort: 9443,
	}
	mid = topology.NodeConfig{
		ID: 2, Name: "mid", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "198.51.100.2", PublicIPv6: "2001:db8::2", PublicDomain: "mid.example.com",
		WGIP:       "10.250.0.2",
		RealitySNI: "sni.example.com", RealityDest: "cover.example.com:443",
		RealityPrivateKey: "mid-priv-key", RealityPublicKey: "mid-pub-key", RealityShortID: "02cd",
		DirectPort: 8443, TransitPort: 8444, CoverTLSPort: 9443,
	}
	exit = topology.NodeConfig{
		ID: 3, Name: "exit", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "198.51.100.3", PublicIPv6: "2001:db8::3", PublicDomain: "exit.example.com",
		WGIP:       "10.250.0.3",
		RealitySNI: "sni.example.com", RealityDest: "cover.example.com:443",
		RealityPrivateKey: "exit-priv-key", RealityPublicKey: "exit-pub-key", RealityShortID: "03ef",
		DirectPort: 8443, TransitPort: 8444, CoverTLSPort: 9443,
	}
	return entry, mid, exit
}

func TestFlexibleTransitTransportsAndSecurityModes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		coreConfigJSON  string
		wantNetwork     string
		wantSecurity    string
		wantOutboundSec string
		wantAddr        string
		wantPort        int
		wantFlow        string
		wantListen      string
	}{
		{
			name: "ws_tls_custom",
			coreConfigJSON: `{
				"transit_transport":"ws",
				"transit_ws_path":"/tr-ws",
				"transit_ws_host":"ws-tr.example.com",
				"transit_security_mode":"tls",
				"transit_sni":"tr-tls.example.com",
				"transit_alpn":["http/1.1"],
				"transit_tls_cert_source":"custom",
				"transit_tls_cert_file":"/etc/ssl/tr.pem",
				"transit_tls_key_file":"/etc/ssl/tr.key"
			}`,
			wantNetwork:     "ws",
			wantSecurity:    topology.SecurityModeTLS,
			wantOutboundSec: topology.SecurityModeTLS,
			wantAddr:        "198.51.100.3",
			wantPort:        8444,
			wantListen:      "0.0.0.0",
		},
		{
			name: "grpc_tls_custom",
			coreConfigJSON: `{
				"transit_transport":"grpc",
				"transit_grpc_service_name":"TransitSvc",
				"transit_security_mode":"tls",
				"transit_sni":"grpc-tr.example.com",
				"transit_alpn":["h2"],
				"transit_tls_cert_file":"/etc/ssl/tr.pem",
				"transit_tls_key_file":"/etc/ssl/tr.key"
			}`,
			wantNetwork:     "grpc",
			wantSecurity:    topology.SecurityModeTLS,
			wantOutboundSec: topology.SecurityModeTLS,
			wantAddr:        "198.51.100.3",
			wantPort:        8444,
			wantListen:      "0.0.0.0",
		},
		{
			name: "httpupgrade_none_cdn",
			coreConfigJSON: `{
				"transit_transport":"httpupgrade",
				"transit_httpupgrade_path":"/hu-tr",
				"transit_httpupgrade_host":"hu.example.com",
				"transit_security_mode":"none",
				"transit_none_listen_addr":"::1",
				"transit_cdn_host":"cdn-tr.example.com",
				"transit_cdn_port":2053,
				"transit_sni":"cdn-tr.example.com",
				"transit_port":8450
			}`,
			wantNetwork:     "httpupgrade",
			wantSecurity:    topology.SecurityModeNone,
			wantOutboundSec: topology.SecurityModeTLS,
			wantAddr:        "cdn-tr.example.com",
			wantPort:        2053,
			wantListen:      "::1",
		},
		{
			name: "xhttp_reality_custom_paths",
			coreConfigJSON: `{
				"transit_transport":"xhttp",
				"transit_xhttp_path":"/xhttp-tr",
				"transit_xhttp_host":"xh.example.com",
				"transit_xhttp_mode":"packet-up",
				"transit_security_mode":"reality"
			}`,
			wantNetwork:     "xhttp",
			wantSecurity:    topology.SecurityModeReality,
			wantOutboundSec: topology.SecurityModeReality,
			wantAddr:        "198.51.100.3",
			wantPort:        8444,
			wantListen:      "0.0.0.0",
		},
		{
			name: "vision_tls",
			coreConfigJSON: `{
				"transit_transport":"vision",
				"transit_security_mode":"tls",
				"transit_sni":"vis-tr.example.com",
				"transit_tls_cert_file":"/etc/ssl/tr.pem",
				"transit_tls_key_file":"/etc/ssl/tr.key"
			}`,
			wantNetwork:     "tcp",
			wantSecurity:    topology.SecurityModeTLS,
			wantOutboundSec: topology.SecurityModeTLS,
			wantAddr:        "198.51.100.3",
			wantPort:        8444,
			wantFlow:        topology.VLESSFlowVision,
			wantListen:      "0.0.0.0",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			entry, _, exit := flexibleTransitTestClusterNodes()
			exit.CoreConfigJSON = tc.coreConfigJSON
			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{entry, exit},
				Chains: []topology.ChainConfig{
					{
						ID: 12, Name: "flex-chain", Enabled: true, EgressMode: topology.ChainModeDirect,
						Hops: []topology.ChainHopConfig{
							{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
							{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
						},
					},
				},
				Bindings: []topology.SubscriptionBinding{
					{ChainID: 12, ClientUUID: "22222222-2222-4222-8222-222222222222", XrayEmail: "u1-c12@example.com", Status: topology.UserStatusActive, Enabled: true},
				},
			}

			entryCfg, err := BuildNodeConfig(state, entry.Name)
			require.NoError(t, err)
			exitCfg, err := BuildNodeConfig(state, exit.Name)
			require.NoError(t, err)

			// Verify entry outbound matches exit transit configuration.
			var hopOut map[string]any
			for _, raw := range entryCfg.Outbounds {
				var ob map[string]any
				require.NoError(t, json.Unmarshal(raw, &ob))
				if ob["tag"] == "hop-c12-h1" {
					hopOut = ob
					break
				}
			}
			require.NotNil(t, hopOut, "hop-c12-h1 outbound must exist on entry")
			ss := requireMap(t, hopOut["streamSettings"])
			assert.Equal(t, tc.wantNetwork, ss["network"])
			assert.Equal(t, tc.wantOutboundSec, ss["security"])
			settings := requireMap(t, hopOut["settings"])
			vnextSlice := requireSlice(t, settings["vnext"])
			vnext := requireMap(t, vnextSlice[0])
			assert.Equal(t, tc.wantAddr, vnext["address"])
			assert.EqualValues(t, tc.wantPort, vnext["port"])
			usr := requireMap(t, requireSlice(t, vnext["users"])[0])
			if tc.wantFlow == "" {
				assert.Empty(t, usr["flow"])
			} else {
				assert.Equal(t, tc.wantFlow, usr["flow"])
			}

			// Verify exit transit inbound mirrors transport/security/listen.
			exitInbs := inboundMap(exitCfg)
			inbKey := "transit-v4"
			if tc.wantSecurity == topology.SecurityModeNone {
				inbKey = "transit"
			}
			trInb, ok := exitInbs[inbKey]
			require.True(t, ok, "transit inbound %q must exist", inbKey)
			assert.Equal(t, tc.wantListen, trInb.Listen)
			assert.Equal(t, tc.wantNetwork, trInb.StreamSettings.Network)
			assert.Equal(t, tc.wantSecurity, trInb.StreamSettings.Security)
			trClients := requireVLESSClients(t, trInb)
			assert.Equal(t, tc.wantFlow, trClients[0].Flow)

			// Verify client inbound & subscriptions remain completely decoupled from transit settings.
			subEps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
			require.NotEmpty(t, subEps)
			assert.Equal(t, topology.ClientTransportXHTTP, subEps[0].Transport)
			assert.Equal(t, topology.SecurityModeReality, subEps[0].Security)
			assert.Equal(t, "u1-c12@example.com#c12", requireVLESSClients(t, inboundMap(entryCfg)["client"])[0].Email)
		})
	}
}

func TestFlexibleTransitNoneCoexistsWithWG0AndPreferCDN(t *testing.T) {
	t.Parallel()

	entry, mid, exit := flexibleTransitTestClusterNodes()
	exit.PublicIPv4 = ""
	exit.PublicIPv6 = ""
	exit.RealityPrivateKey = ""
	exit.RealityPublicKey = ""
	exit.RealitySNI = ""
	exit.CoreConfigJSON = `{
		"transit_transport":"ws",
		"transit_ws_path":"/edge-ws",
		"transit_ws_host":"edge.example.com",
		"transit_security_mode":"none",
		"transit_none_listen_addr":"127.0.0.1",
		"transit_cdn_host":"cdn.example.com",
		"transit_cdn_port":443
	}`

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, mid, exit},
		Chains: []topology.ChainConfig{
			{
				ID: 21, Name: "prefer-cdn", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "aaaaaaaa-1111-4111-8111-111111111111"},
				},
			},
			{
				ID: 22, Name: "wg0-alongside-none", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: mid.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "bbbbbbbb-2222-4222-8222-222222222222"},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 21, ClientUUID: "33333333-3333-4333-8333-333333333333", XrayEmail: "u1@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 22, ClientUUID: "44444444-4444-4444-8444-444444444444", XrayEmail: "u2@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	exitCfg, err := BuildNodeConfig(state, exit.Name)
	require.NoError(t, err)
	inbs := inboundMap(exitCfg)
	require.Contains(t, inbs, "transit")
	require.Contains(t, inbs, "transit-wg")
	assert.Equal(t, "127.0.0.1", inbs["transit"].Listen)
	assert.Equal(t, topology.SecurityModeNone, inbs["transit"].StreamSettings.Security)
	assert.Equal(t, "ws", inbs["transit"].StreamSettings.Network)
	assert.Equal(t, "10.250.0.3", inbs["transit-wg"].Listen)
	assert.Equal(t, topology.SecurityModeNone, inbs["transit-wg"].StreamSettings.Security)

	entryCfg, err := BuildNodeConfig(state, entry.Name)
	require.NoError(t, err)
	var v6Out, v4Out map[string]any
	for _, raw := range entryCfg.Outbounds {
		var ob map[string]any
		require.NoError(t, json.Unmarshal(raw, &ob))
		switch ob["tag"] {
		case "hop-c21-h1-v6":
			v6Out = ob
		case "hop-c21-h1-v4":
			v4Out = ob
		}
	}
	require.NotNil(t, v6Out)
	require.NotNil(t, v4Out)
	v6Sockopt := requireMap(t, requireMap(t, v6Out["streamSettings"])["sockopt"])
	v4Sockopt := requireMap(t, requireMap(t, v4Out["streamSettings"])["sockopt"])
	assert.Equal(t, "UseIPv6", v6Sockopt["domainStrategy"])
	assert.Equal(t, "UseIPv4", v4Sockopt["domainStrategy"])
}

func TestFlexibleTransitManagedACMESpecs(t *testing.T) {
	t.Parallel()

	n := topology.NodeConfig{
		ID: 1, Name: "acme-tr", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "198.51.100.10", PublicDomain: "node.example.com",
		TLSCertsDir: "/var/lib/waygate/certs",
		CoreConfigJSON: `{
			"transit_transport":"grpc",
			"transit_security_mode":"tls",
			"transit_tls_cert_source":"managed_acme",
			"transit_tls_acme_challenge":"dns01",
			"transit_sni":"tr-acme.example.com",
			"transit_cdn_port":8443
		}`,
	}
	specs, err := extractNodeManagedTLSSpecs(n)
	require.NoError(t, err)
	require.Len(t, specs, 1)
	assert.Equal(t, "tr-acme.example.com", specs[0].Domain)
	assert.Equal(t, topology.TLSACMEChallengeDNS01, specs[0].ChallengeType)
	assert.Equal(t, 8443, specs[0].CDNPort)

	hints, err := parseNodeCoreHints(n)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate/certs/tr-acme.example.com.crt", hints.TransitTLSCertFile)
	assert.Equal(t, "/var/lib/waygate/certs/tr-acme.example.com.key", hints.TransitTLSKeyFile)
}

func TestFlexibleTransitFailClosedValidation(t *testing.T) {
	t.Parallel()

	badCases := []struct {
		name string
		json string
	}{
		{"vision_with_none", `{"transit_transport":"vision","transit_security_mode":"none"}`},
		{"none_listen_with_reality", `{"transit_security_mode":"reality","transit_none_listen_addr":"127.0.0.1"}`},
		{"non_loopback_none_listen", `{"transit_security_mode":"none","transit_none_listen_addr":"0.0.0.0"}`},
		{"tls_custom_missing_certs", `{"transit_transport":"ws","transit_security_mode":"tls","transit_sni":"tr.example.com"}`},
		{"cdn_host_private_ip_ssrf", `{"transit_transport":"ws","transit_cdn_host":"127.0.0.1"}`},
		{"unsupported_transit_transport", `{"transit_transport":"hysteria2"}`},
	}

	for _, tc := range badCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			entry, _, exit := flexibleTransitTestClusterNodes()
			exit.CoreConfigJSON = tc.json
			_, _, err := GenerateNodeConfig(topology.ClusterState{
				Nodes: []topology.NodeConfig{entry, exit},
				Chains: []topology.ChainConfig{{
					ID: 1, Name: "bad", Enabled: true, EgressMode: topology.ChainModeDirect,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
						{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
					},
				}},
			}, exit.Name)
			require.Error(t, err)
		})
	}
}

func TestSingboxToXrayWSAndGRPCTransitInterop(t *testing.T) {
	t.Parallel()

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", Enabled: true, CoreType: topology.CoreTypeSingbox,
		PublicIPv4: "198.51.100.1", PublicDomain: "sb.example.com",
		RealitySNI: "sni.example.com", RealityDest: "cover.example.com:443",
		RealityPrivateKey: "sb-priv", RealityPublicKey: "sb-pub", RealityShortID: "01ab",
		CoverTLSPort:   9443,
		CoreConfigJSON: `{"client_inbounds":[{"tag":"vl-in","protocol":"vless","port":443,"transport":"vision","security_mode":"reality","reality_sni":"sni.example.com","reality_dest":"cover.example.com:443"}]}`,
	}

	for _, tc := range []struct {
		name     string
		exitJSON string
		wantErr  bool
	}{
		{
			name: "ws_tls_cdn",
			exitJSON: `{
				"transit_transport":"ws",
				"transit_ws_path":"/sb-ws",
				"transit_ws_host":"ws-edge.example.com",
				"transit_security_mode":"none",
				"transit_cdn_host":"cdn.example.com",
				"transit_cdn_port":443,
				"transit_sni":"cdn.example.com"
			}`,
		},
		{
			name: "grpc_tls",
			exitJSON: `{
				"transit_transport":"grpc",
				"transit_grpc_service_name":"sbSvc",
				"transit_security_mode":"tls",
				"transit_sni":"grpc.example.com",
				"transit_alpn":["h2"],
				"transit_tls_cert_file":"/etc/ssl/c.pem",
				"transit_tls_key_file":"/etc/ssl/k.key"
			}`,
		},
		{
			name:     "httpupgrade_rejected_on_singbox",
			exitJSON: `{"transit_transport":"httpupgrade"}`,
			wantErr:  true,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, exit := flexibleTransitTestClusterNodes()
			exit.ID = 2
			exit.CoreConfigJSON = tc.exitJSON
			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{sbEntry, exit},
				Chains: []topology.ChainConfig{{
					ID: 55, Name: "sb-xray-flex", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "vl-in",
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
						{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "55555555-5555-4555-8555-555555555555"},
					},
				}},
			}
			plan, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbEntry.Name, testCompileOpts(true))
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "vision")
				return
			}
			require.NoError(t, err)
			require.Len(t, plan.NextHopOutbounds, 1)
		})
	}
}
