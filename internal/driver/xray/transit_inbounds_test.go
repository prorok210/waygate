package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestValidateTransitInboundTag(t *testing.T) {
	t.Parallel()

	valid := []string{"a", "sb-vision-8445", "grpc_tls_1", "edge2exit"}
	for _, tag := range valid {
		got, err := topology.ValidateTransitInboundTag(tag)
		require.NoError(t, err, "tag=%q", tag)
		assert.Equal(t, tag, got)
	}

	invalid := []string{
		"",
		"default",
		"primary",
		"api",
		"client",
		"transit",
		"direct",
		"block",
		"blackhole",
		"v4",
		"v6",
		"wg",
		"wg-tcp",
		"client-a",
		"transit-a",
		"transit2",
		"api-1",
		"egress-1",
		"chain-1",
		"edge-v4",
		"edge-v6",
		"edge-wg",
		"edge-wg-tcp",
		"a--b",
		"edge-",
		"-edge",
		"UPPER",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	for _, tag := range invalid {
		_, err := topology.ValidateTransitInboundTag(tag)
		assert.Error(t, err, "expected tag %q to be rejected", tag)
	}
}

func TestMultiTransitInboundsCoexistenceAndIsolation(t *testing.T) {
	t.Parallel()

	kp1, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kp2, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kp3, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	xrayEntry := topology.NodeConfig{
		ID:                1,
		Name:              "xray-entry",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.1",
		PublicIPv6:        "2001:db8::1",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "entry.example.com",
		CoverTLSPort:      9443,
		TransitPort:       8444,
		ClientTransport:   topology.ClientTransportXHTTP,
		TransitTransport:  topology.TransitTransportXHTTP,
		RealityPrivateKey: kp1.PrivateKey,
		RealityPublicKey:  kp1.PublicKey,
		RealityShortID:    kp1.ShortID,
		Enabled:           true,
	}

	sbEntry := topology.NodeConfig{
		ID:                2,
		Name:              "sb-entry",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.2",
		PublicIPv6:        "2001:db8::2",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "sb.example.com",
		CoverTLSPort:      9443,
		TransitPort:       8444,
		RealityPrivateKey: kp2.PrivateKey,
		RealityPublicKey:  kp2.PublicKey,
		RealityShortID:    kp2.ShortID,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "vision",
			"client_inbounds": [{"tag":"hy2-8443","protocol":"hysteria2","port":8443,"security_mode":"tls","tls_cert_file":"/etc/ssl/hy2.crt","tls_key_file":"/etc/ssl/hy2.key"}]
		}`,
		Enabled: true,
	}

	exitNode := topology.NodeConfig{
		ID:                3,
		Name:              "xray-exit",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.3",
		PublicIPv6:        "2001:db8::3",
		PublicDomain:      "exit.example.com",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "exit.example.com",
		CoverTLSPort:      9443,
		TransitPort:       8444,
		ClientTransport:   topology.ClientTransportXHTTP,
		TransitTransport:  topology.TransitTransportXHTTP,
		RealityPrivateKey: kp3.PrivateKey,
		RealityPublicKey:  kp3.PublicKey,
		RealityShortID:    kp3.ShortID,
		TLSCertsDir:       "/var/lib/waygate/tls",
		CoreConfigJSON: `{
			"transit_transport": "xhttp",
			"transit_port": 8444,
			"transit_inbounds": [
				{
					"tag": "sb-vision",
					"label": "Singbox Vision",
					"port": 8445,
					"transport": "vision",
					"security_mode": "reality",
					"reality_mode": "external",
					"reality_sni": "vision.example.com",
					"reality_dest": "vision.example.com:443",
					"client_fingerprint": "chrome"
				},
				{
					"tag": "sb-grpc",
					"label": "Singbox gRPC TLS",
					"port": 8446,
					"transport": "grpc",
					"security_mode": "tls",
					"tls_cert_source": "managed_acme",
					"tls_acme_challenge": "dns01",
					"tls_sni": "grpc-tr.example.com",
					"tls_alpn": ["h2"]
				}
			]
		}`,
		Enabled: true,
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayEntry, sbEntry, exitNode},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "xray-to-exit-xhttp",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrayEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
			{
				ID:         2,
				Name:       "sb-to-exit-vision",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "sb-vision", TransitUUID: "22222222-2222-4222-8222-222222222222"},
				},
			},
			{
				ID:         3,
				Name:       "sb-to-exit-grpc",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv6, TransitInboundTag: "sb-grpc", TransitUUID: "33333333-3333-4333-8333-333333333333"},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice@example.com", SubToken: "tok1", ChainID: 1, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "alice@example.com", SubToken: "tok1", ChainID: 2, ClientUUID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	// Managed ACME TLS specs include named transit inbound.
	specs, err := extractNodeManagedTLSSpecs(exitNode)
	require.NoError(t, err)
	require.Len(t, specs, 1)
	assert.Equal(t, "grpc-tr.example.com", specs[0].Domain)
	assert.Equal(t, topology.TLSACMEChallengeDNS01, specs[0].ChallengeType)

	// External REALITY dests include named transit inbound.
	assert.Contains(t, collectNodeExternalRealityDests(exitNode), "vision.example.com:443")

	// Exit node renders 3 distinct transit listeners with isolated routing rules.
	exitCfg, err := BuildNodeConfig(state, exitNode.Name)
	require.NoError(t, err)
	inbByTag := make(map[string]xray.InboundConfig, len(exitCfg.Inbounds))
	for _, inb := range exitCfg.Inbounds {
		inbByTag[inb.Tag] = inb
		assert.NotEqual(t, "alice@example.com", inb.Tag)
	}
	require.Contains(t, inbByTag, "transit-v4")
	require.Contains(t, inbByTag, "transit-sb-vision-v4")
	require.Contains(t, inbByTag, "transit-sb-grpc-v6")
	assert.Equal(t, 8444, inbByTag["transit-v4"].Port)
	assert.Equal(t, "xhttp", inbByTag["transit-v4"].StreamSettings.Network)
	assert.Equal(t, 8445, inbByTag["transit-sb-vision-v4"].Port)
	assert.Equal(t, "tcp", inbByTag["transit-sb-vision-v4"].StreamSettings.Network)
	assert.Equal(t, "reality", inbByTag["transit-sb-vision-v4"].StreamSettings.Security)
	assert.Equal(t, 8446, inbByTag["transit-sb-grpc-v6"].Port)
	assert.Equal(t, "grpc", inbByTag["transit-sb-grpc-v6"].StreamSettings.Network)
	assert.Equal(t, "tls", inbByTag["transit-sb-grpc-v6"].StreamSettings.Security)
	require.NotNil(t, inbByTag["transit-sb-grpc-v6"].StreamSettings.TLSSettings)
	assert.Contains(t, inbByTag["transit-sb-grpc-v6"].StreamSettings.TLSSettings.Certificates[0].CertificateFile, "grpc-tr.example.com")

	// Verify routing rules isolate each transit inbound group.
	foundPrimaryRule, foundVisionRule, foundGRPCRule := false, false, false
	for _, r := range exitCfg.Routing.Rules {
		if len(r.User) == 1 && r.User[0] == "transit-c1-h1" {
			assert.Equal(t, []string{"transit-v4"}, r.InboundTag)
			foundPrimaryRule = true
		}
		if len(r.User) == 1 && r.User[0] == "transit-c2-h1" {
			assert.Equal(t, []string{"transit-sb-vision-v4"}, r.InboundTag)
			foundVisionRule = true
		}
		if len(r.User) == 1 && r.User[0] == "transit-c3-h1" {
			assert.Equal(t, []string{"transit-sb-grpc-v6"}, r.InboundTag)
			foundGRPCRule = true
		}
	}
	assert.True(t, foundPrimaryRule)
	assert.True(t, foundVisionRule)
	assert.True(t, foundGRPCRule)

	// Verify sing-box entry node plans dial ports 8445 (vision, chrome fp) and 8446 (grpc, tls).
	sbPlan, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbEntry.Name, testCompileOpts(true))
	require.NoError(t, err)
	outByTag := make(map[string]driversingbox.NextHopOutboundPlan, len(sbPlan.NextHopOutbounds))
	for _, ob := range sbPlan.NextHopOutbounds {
		outByTag[ob.Tag] = ob
	}
	require.Contains(t, outByTag, "hop-c2-h1")
	assert.Equal(t, 8445, outByTag["hop-c2-h1"].Port)
	assert.Equal(t, topology.TransitTransportVision, outByTag["hop-c2-h1"].Transport)
	assert.Equal(t, topology.SecurityModeReality, outByTag["hop-c2-h1"].SecurityMode)
	assert.Equal(t, "chrome", outByTag["hop-c2-h1"].Fingerprint)
	assert.Equal(t, "vision.example.com", outByTag["hop-c2-h1"].RealitySNI)

	require.Contains(t, outByTag, "hop-c3-h1")
	assert.Equal(t, 8446, outByTag["hop-c3-h1"].Port)
	assert.Equal(t, topology.TransitTransportGRPC, outByTag["hop-c3-h1"].Transport)
	assert.Equal(t, topology.SecurityModeTLS, outByTag["hop-c3-h1"].SecurityMode)
	assert.Equal(t, "grpc-tr.example.com", outByTag["hop-c3-h1"].TLSSNI)
	assert.Equal(t, "2001:db8::3", outByTag["hop-c3-h1"].Address)

	// Subscriptions strictly exclude transit inbounds (only entry node endpoints are published).
	eps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
	for _, ep := range eps {
		assert.NotEqual(t, exitNode.Name, ep.NodeName, "exit transit node must never leak into subscriptions")
		assert.NotEqual(t, 8445, ep.Port)
		assert.NotEqual(t, 8446, ep.Port)
	}

	// Verify Xray exit node has zero client users on transit inbounds.
	for _, inb := range exitCfg.Inbounds {
		if inb.Tag == "api" {
			continue
		}
		rawSettings, _ := json.Marshal(inb.Settings)
		assert.NotContains(t, string(rawSettings), "alice@example.com")
	}
}

func TestMultiTransitInboundsFailClosedValidation(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbNode := topology.NodeConfig{
		ID:                1,
		Name:              "sb-entry",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.1",
		RealitySNI:        "sb.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}
	xrayExit := topology.NodeConfig{
		ID:                2,
		Name:              "xray-exit",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.2",
		WGIP:              "10.250.0.2",
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		TransitTransport:  topology.TransitTransportXHTTP,
		CoreConfigJSON: `{
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"alt-xhttp","port":8445,"transport":"xhttp","security_mode":"reality"},
				{"tag":"off-vision","port":8446,"transport":"vision","security_mode":"reality","enabled":false}
			]
		}`,
		Enabled: true,
	}

	cases := []struct {
		name string
		hop1 topology.ChainHopConfig
		want string
	}{
		{
			name: "singbox to primary xhttp rejected",
			hop1: topology.ChainHopConfig{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			want: "requires transit_transport vision, ws, or grpc",
		},
		{
			name: "singbox to named xhttp rejected",
			hop1: topology.ChainHopConfig{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "alt-xhttp", TransitUUID: "11111111-1111-4111-8111-111111111111"},
			want: "alt-xhttp",
		},
		{
			name: "disabled named transit inbound rejected",
			hop1: topology.ChainHopConfig{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "off-vision", TransitUUID: "11111111-1111-4111-8111-111111111111"},
			want: "disabled",
		},
		{
			name: "unknown named transit inbound rejected",
			hop1: topology.ChainHopConfig{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "missing", TransitUUID: "11111111-1111-4111-8111-111111111111"},
			want: "has no transit_inbound",
		},
		{
			name: "wg0 with non-empty transit inbound tag rejected",
			hop1: topology.ChainHopConfig{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyWG0, TransitInboundTag: "alt-xhttp", TransitUUID: "11111111-1111-4111-8111-111111111111"},
			want: "transit_inbound_tag",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{sbNode, xrayExit},
				Chains: []topology.ChainConfig{{
					ID:         1,
					Name:       "c1",
					EgressMode: topology.ChainModeDirect,
					Enabled:    true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbNode.ID},
						tc.hop1,
					},
				}},
			}
			_, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbNode.Name, testCompileOpts(true))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestSingboxToXrayAutoSelectsCompatibleTransitInbound(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbNode := topology.NodeConfig{
		ID:                1,
		Name:              "sb-entry",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.1",
		RealityMode:       topology.RealityModeSelfSteal,
		CoverTLSPort:      9443,
		RealitySNI:        "sb.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}
	xrayExit := topology.NodeConfig{
		ID:                2,
		Name:              "xray-exit",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.2",
		RealityMode:       topology.RealityModeSelfSteal,
		CoverTLSPort:      9443,
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		TransitPort:       8444,
		TransitTransport:  topology.TransitTransportXHTTP,
		CoreConfigJSON: `{
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality"},
				{"tag":"sb-ws","port":8446,"transport":"ws","security_mode":"reality"},
				{"tag":"sb-grpc","port":8447,"transport":"grpc","security_mode":"reality"}
			]
		}`,
		Enabled: true,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbNode, xrayExit},
		Chains: []topology.ChainConfig{{
			ID:         1,
			Name:       "auto-sb-xray",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbNode.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			},
		}},
	}

	plan, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbNode.Name, testCompileOpts(true))
	require.NoError(t, err)
	require.Len(t, plan.NextHopOutbounds, 1)
	assert.Equal(t, topology.TransitTransportGRPC, plan.NextHopOutbounds[0].Transport)
	assert.Equal(t, 8447, plan.NextHopOutbounds[0].Port)

	xrayCfg, err := BuildNodeConfigWithOptions(state, xrayExit.Name, testCompileOpts(true))
	require.NoError(t, err)
	var found bool
	for _, inb := range xrayCfg.Inbounds {
		if inb.Tag == "transit-sb-grpc-v4" && inb.Port == 8447 {
			found = true
			break
		}
	}
	assert.True(t, found, "expected xray config to render transit-sb-grpc-v4 on port 8447")
	// Original caller input slice must remain unmutated.
	assert.Empty(t, state.Chains[0].Hops[1].TransitInboundTag)
}

func TestSingboxTransitInboundsConfigValidation(t *testing.T) {
	t.Parallel()

	_, err := driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"api-collision","port":10085,"transport":"vision"}]}`)
	require.Error(t, err)

	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"clash-col","port":9090,"transport":"vision"}]}`)
	require.Error(t, err)

	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_port":8444,"transit_inbounds":[{"tag":"primary-col","port":8444,"transport":"vision"}]}`)
	require.Error(t, err)

	_, err = driversingbox.ParseSingboxCoreConfig(`{
		"client_inbounds":[{"tag":"vless-in","protocol":"vless","port":8445}],
		"transit_inbounds":[{"tag":"tr-col","port":8445,"transport":"vision"}]
	}`)
	require.Error(t, err)

	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"xhttp-bad","port":8445,"transport":"xhttp"}]}`)
	require.Error(t, err)

	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"bad-v4","port":8445,"transport":"vision"}]}`)
	require.Error(t, err)

	cfg, err := driversingbox.ParseSingboxCoreConfig(`{
		"transit_port": 8444,
		"transit_inbounds": [
			{"tag":"sb-grpc","port":8445,"transport":"grpc","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"sb-tr.example.com"}
		]
	}`)
	require.NoError(t, err)
	require.Len(t, cfg.TransitInbounds, 1)
	assert.Equal(t, "sb-grpc", cfg.TransitInbounds[0].Tag)

	// Implicit :443 client inbound collision when client_inbounds is omitted.
	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"hit-443","port":443,"transport":"vision"}]}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "443")

	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"cover-443","port":8445,"transport":"vision","cover_tls_port":443}]}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Explicit enabled REALITY client_inbound cover_tls_port collision.
	_, err = driversingbox.ParseSingboxCoreConfig(`{
		"client_inbounds":[{"tag":"c-real","protocol":"vless","port":2443,"security_mode":"reality","cover_tls_port":9447}],
		"transit_inbounds":[{"tag":"hit-cover","port":9447,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ws.example.com"}]
	}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Error labels refer to transit_inbound rather than client_inbound.
	_, err = driversingbox.ParseSingboxCoreConfig(`{"transit_inbounds":[{"tag":"bad-tls-sni","port":8445,"transport":"ws","security_mode":"tls","tls_sni":"bad host!"}]}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_inbound")
	assert.NotContains(t, err.Error(), "client_inbound")
}

func TestSingboxNamedTransitWSAndGRPCDefaultPathsMatchDialers(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	xrayEntry := topology.NodeConfig{
		ID:                1,
		Name:              "xray-entry-sb-dial",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.81",
		RealitySNI:        "entry.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoverTLSPort:      9443,
		Enabled:           true,
	}
	sbEntry := topology.NodeConfig{
		ID:                2,
		Name:              "sb-entry-sb-dial",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.82",
		RealitySNI:        "sb-entry.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoverTLSPort:      9443,
		Enabled:           true,
	}
	sbExit := topology.NodeConfig{
		ID:                3,
		Name:              "sb-exit-named-ws-grpc",
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.83",
		RealitySNI:        "sb-exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoverTLSPort:      9443,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "vision",
			"transit_inbounds": [
				{"tag":"sb-ws","port":8445,"transport":"ws","security_mode":"reality"},
				{"tag":"sb-grpc","port":8446,"transport":"grpc","security_mode":"reality"}
			]
		}`,
		Enabled: true,
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayEntry, sbEntry, sbExit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "xray-to-sb-ws", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrayEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: sbExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "sb-ws", TransitUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},
				},
			},
			{
				ID: 2, Name: "sb-to-sb-grpc", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: sbExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "sb-grpc", TransitUUID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"},
				},
			},
		},
	}

	exitPlan, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbExit.Name, testCompileOpts(true))
	require.NoError(t, err)
	inbByTag := map[string]driversingbox.TransitInboundPlan{}
	for _, tin := range exitPlan.TransitInbounds {
		inbByTag[tin.Tag] = tin
	}
	require.Contains(t, inbByTag, "transit-sb-ws-v4")
	require.Contains(t, inbByTag, "transit-sb-grpc-v4")
	assert.Equal(t, driversingbox.SingboxDefaultTransitWSPath, inbByTag["transit-sb-ws-v4"].WSPath)
	assert.Equal(t, driversingbox.SingboxDefaultTransitGRPC, inbByTag["transit-sb-grpc-v4"].GRPCServiceName)

	xrayCfg, err := BuildNodeConfigWithOptions(state, xrayEntry.Name, testCompileOpts(true))
	require.NoError(t, err)
	var hopWSPath string
	for _, raw := range xrayCfg.Outbounds {
		var ob struct {
			Tag            string `json:"tag"`
			StreamSettings *struct {
				WSSettings *struct {
					Path string `json:"path"`
				} `json:"wsSettings"`
			} `json:"streamSettings"`
		}
		require.NoError(t, json.Unmarshal(raw, &ob))
		if ob.Tag == "hop-c1-h1" && ob.StreamSettings != nil && ob.StreamSettings.WSSettings != nil {
			hopWSPath = ob.StreamSettings.WSSettings.Path
			break
		}
	}
	assert.Equal(t, driversingbox.SingboxDefaultTransitWSPath, hopWSPath)

	sbEntryPlan, err := driversingbox.BuildSingboxNodePlanWithOptions(state, sbEntry.Name, testCompileOpts(true))
	require.NoError(t, err)
	require.Len(t, sbEntryPlan.NextHopOutbounds, 1)
	assert.Equal(t, driversingbox.SingboxDefaultTransitGRPC, sbEntryPlan.NextHopOutbounds[0].GRPCServiceName)

	// Direct chain entry_port colliding with a configured enabled named transit_inbound fails closed.
	xrayWithNamedTransit := xrayEntry
	xrayWithNamedTransit.CoreConfigJSON = `{"transit_port":8444,"transit_inbounds":[{"tag":"sb-vis","port":8445,"transport":"vision","security_mode":"reality"}]}`
	_, err = BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayWithNamedTransit},
		Chains: []topology.ChainConfig{{
			ID: 9, Name: "c-port-hit", EntryPort: 8445, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrayWithNamedTransit.ID}},
		}},
	}, xrayWithNamedTransit.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_inbound")
}
