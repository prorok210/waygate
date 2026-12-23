package xray_test

import (
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
)

func TestBuildNodeConfigSecurityModeTLSStandaloneAndVision(t *testing.T) {
	// Standalone TLS node without REALITY keys or cover_tls_port.
	tlsNode := topology.NodeConfig{
		ID:             1,
		Name:           "tls-edge",
		PublicIPv4:     "198.51.100.10",
		PublicDomain:   "tls.example.com",
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"tls","tls_cert_file":"/etc/ssl/certs/waygate.pem","tls_key_file":"/etc/ssl/private/waygate.key","tls_sni":"tls.example.com","tls_alpn":["h2","http/1.1"],"tls_reject_unknown_sni":true,"xhttp_host":"cdn.example.com","xhttp_path":"/api-stream","xhttp_mode":"packet-up"}`,
		Enabled:        true,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{tlsNode},
		Chains: []topology.ChainConfig{
			{
				ID:         10,
				Name:       "tls-direct",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice@example.com", ChainID: 10, ClientUUID: "11111111-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	cfg, err := BuildNodeConfig(state, "tls-edge")
	require.NoError(t, err)

	clientInb := findInboundByTag(t, cfg.Inbounds, "client-v4")
	require.NotNil(t, clientInb.StreamSettings)
	assert.Equal(t, topology.SecurityModeTLS, clientInb.StreamSettings.Security)
	assert.Nil(t, clientInb.StreamSettings.RealitySettings)
	require.NotNil(t, clientInb.StreamSettings.TLSSettings)
	assert.Equal(t, "1.3", clientInb.StreamSettings.TLSSettings.MinVersion)
	assert.Equal(t, "tls.example.com", clientInb.StreamSettings.TLSSettings.ServerName)
	assert.Equal(t, []string{"h2", "http/1.1"}, clientInb.StreamSettings.TLSSettings.ALPN)
	assert.True(t, clientInb.StreamSettings.TLSSettings.RejectUnknownSNI)
	require.Len(t, clientInb.StreamSettings.TLSSettings.Certificates, 1)
	assert.Equal(t, "/etc/ssl/certs/waygate.pem", clientInb.StreamSettings.TLSSettings.Certificates[0].CertificateFile)
	assert.Equal(t, "/etc/ssl/private/waygate.key", clientInb.StreamSettings.TLSSettings.Certificates[0].KeyFile)
	require.NotNil(t, clientInb.StreamSettings.XHTTPSettings)
	assert.Equal(t, "cdn.example.com", clientInb.StreamSettings.XHTTPSettings.Host)
	assert.Equal(t, "/api-stream", clientInb.StreamSettings.XHTTPSettings.Path)
	assert.Equal(t, "packet-up", clientInb.StreamSettings.XHTTPSettings.Mode)

	liveUsers, err := BuildInboundUsers(state, "tls-edge")
	require.NoError(t, err)
	require.Len(t, liveUsers, 1)
	assert.Equal(t, "client-v4", liveUsers[0].Tag)
	require.Len(t, liveUsers[0].Users, 1)
	assert.Equal(t, "alice@example.com#c10", liveUsers[0].Users[0].Email)

	// VLESS Vision + TLS 1.3 is permitted and preserves xtls-rprx-vision flow.
	tlsNode.CoreConfigJSON = `{"security_mode":"tls","client_transport":"vision","tls_cert_file":"/etc/ssl/certs/waygate.pem","tls_key_file":"/etc/ssl/private/waygate.key","tls_sni":"tls.example.com"}`
	state.Nodes = []topology.NodeConfig{tlsNode}
	visionCfg, err := BuildNodeConfig(state, "tls-edge")
	require.NoError(t, err)
	visionInb := findInboundByTag(t, visionCfg.Inbounds, "client-v4")
	assert.Equal(t, "tcp", visionInb.StreamSettings.Network)
	assert.Equal(t, topology.SecurityModeTLS, visionInb.StreamSettings.Security)
	vlessSettings, ok := visionInb.Settings.(xray.VLESSInboundSettings)
	require.True(t, ok)
	require.Len(t, vlessSettings.Clients, 1)
	assert.Equal(t, topology.VLESSFlowVision, vlessSettings.Clients[0].Flow)
}

func TestBuildNodeConfigSecurityModeNoneLoopbackOnly(t *testing.T) {
	noneNode := topology.NodeConfig{
		ID:             1,
		Name:           "behind-nginx",
		PublicIPv4:     "198.51.100.11",
		PublicIPv6:     "2001:db8::11",
		PublicDomain:   "edge.example.com",
		WGIP:           "10.250.0.11",
		DirectPort:     8445,
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none","client_transport":"ws","ws_path":"/tunnel","ws_host":"edge.example.com","sockopt":{"accept_proxy_protocol":true}}`,
		Enabled:        true,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{noneNode},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "cdn-ws",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "bob@example.com", ChainID: 1, ClientUUID: "22222222-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	cfg, err := BuildNodeConfig(state, "behind-nginx")
	require.NoError(t, err)
	inb := findInboundByTag(t, cfg.Inbounds, "client")
	assert.Equal(t, "127.0.0.1", inb.Listen)
	assert.Equal(t, 8445, inb.Port)
	assert.Equal(t, topology.SecurityModeNone, inb.StreamSettings.Security)
	assert.Nil(t, inb.StreamSettings.TLSSettings)
	assert.Nil(t, inb.StreamSettings.RealitySettings)
	require.NotNil(t, inb.StreamSettings.Sockopt)
	assert.True(t, inb.StreamSettings.Sockopt.AcceptProxyProtocol)

	// IPv6 loopback "::1" with custom entry_port sets v6only.
	noneNode.CoreConfigJSON = `{"security_mode":"none","none_listen_addr":"::1","client_transport":"xhttp","xhttp_path":"/x"}`
	state.Nodes = []topology.NodeConfig{noneNode}
	state.Chains[0].EntryPort = 18443
	cfgV6, err := BuildNodeConfig(state, "behind-nginx")
	require.NoError(t, err)
	inbV6 := findInboundByTag(t, cfgV6.Inbounds, "client-p18443")
	assert.Equal(t, "::1", inbV6.Listen)
	assert.Equal(t, 18443, inbV6.Port)
	require.NotNil(t, inbV6.StreamSettings.Sockopt)
	assert.True(t, inbV6.StreamSettings.Sockopt.V6Only)
}

func TestSecurityModeHybridTLSClientWithRealityTransitAndHAProxy(t *testing.T) {
	kpRelay, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kpExit, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	haNode := topology.NodeConfig{
		ID:         1,
		Name:       "ha-entry",
		PublicIPv4: "198.51.100.1",
		CoreType:   topology.CoreTypeHAProxy,
		Enabled:    true,
	}
	relayNode := topology.NodeConfig{
		ID:                2,
		Name:              "relay-xray",
		PublicIPv4:        "198.51.100.2",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "relay.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kpRelay.PrivateKey,
		RealityPublicKey:  kpRelay.PublicKey,
		RealityShortID:    kpRelay.ShortID,
		CoreType:          topology.CoreTypeXray,
		Enabled:           true,
	}
	exitTLS := topology.NodeConfig{
		ID:                3,
		Name:              "exit-tls",
		PublicIPv4:        "198.51.100.3",
		PublicDomain:      "exit.example.com",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "transit.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kpExit.PrivateKey,
		RealityPublicKey:  kpExit.PublicKey,
		RealityShortID:    kpExit.ShortID,
		CoreType:          topology.CoreTypeXray,
		CoreConfigJSON:    `{"security_mode":"tls","tls_cert_file":"/etc/ssl/exit.crt","tls_key_file":"/etc/ssl/exit.key","tls_sni":"exit.example.com"}`,
		Enabled:           true,
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, relayNode, exitTLS},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "ha-to-tls",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
			{
				ID:         2,
				Name:       "relay-to-exit",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "33333333-2222-4333-8444-555555555555"},
				},
			},
		},
	}

	// HAProxy -> TLS client inbound AND relay -> exit REALITY transit coexist cleanly.
	cfg, err := BuildNodeConfig(state, "exit-tls")
	require.NoError(t, err)
	clientInb := findInboundByTag(t, cfg.Inbounds, "client-l4-v4")
	assert.Equal(t, topology.SecurityModeTLS, clientInb.StreamSettings.Security)
	transitInb := findInboundByTag(t, cfg.Inbounds, "transit-v4")
	assert.Equal(t, topology.SecurityModeReality, transitInb.StreamSettings.Security)

	// HAProxy -> security_mode: "none" is rejected fail-closed.
	exitNone := exitTLS
	exitNone.CoreConfigJSON = `{"security_mode":"none"}`
	state.Nodes[2] = exitNone
	_, err = BuildNodeConfig(state, "exit-tls")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `security_mode "none"`)
}

func TestSecurityAndXHTTPDownloadValidationFailures(t *testing.T) {
	baseNode := topology.NodeConfig{
		ID:         1,
		Name:       "node-1",
		PublicIPv4: "198.51.100.10",
		CoreType:   topology.CoreTypeXray,
		Enabled:    true,
	}

	cases := []struct {
		name string
		cfg  string
	}{
		{"invalid security_mode", `{"security_mode":"mtls"}`},
		{"tls missing cert_file", `{"security_mode":"tls","tls_key_file":"/etc/ssl/a.key"}`},
		{"tls relative cert path", `{"security_mode":"tls","tls_cert_file":"etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key"}`},
		{"tls traversal key path", `{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/../a.key"}`},
		{"tls bad alpn", `{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key","tls_alpn":["spdy"]}`},
		{"none public bind rejected", `{"security_mode":"none","none_listen_addr":"0.0.0.0"}`},
		{"none rfc1918 bind rejected", `{"security_mode":"none","none_listen_addr":"10.250.0.1"}`},
		{"none with vision rejected", `{"security_mode":"none","client_transport":"vision"}`},
		{"cdn_host loopback rejected", `{"cdn_host":"127.0.0.1"}`},
		{"cdn_host rfc1918 rejected", `{"cdn_host":"192.168.1.10"}`},
		{"cdn_host cgnat rejected", `{"cdn_host":"100.64.0.5"}`},
		{"cdn_host ula rejected", `{"cdn_host":"fd00:db8::1"}`},
		{"cdn_port out of range", `{"cdn_port":70000}`},
		{"xhttp_download on ws rejected", `{"client_transport":"ws","xhttp_download":{"enabled":true,"address":"dl.example.com","port":443,"security":"tls"}}`},
		{"xhttp_download loopback rejected", `{"xhttp_download":{"enabled":true,"address":"127.0.0.1","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download rfc1918 rejected", `{"xhttp_download":{"enabled":true,"address":"10.250.0.5","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download cgnat rejected", `{"xhttp_download":{"enabled":true,"address":"100.64.1.2","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download ula rejected", `{"xhttp_download":{"enabled":true,"address":"fd00:db8::9","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download link-local rejected", `{"xhttp_download":{"enabled":true,"address":"169.254.169.254","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download ipv4-mapped loopback", `{"xhttp_download":{"enabled":true,"address":"::ffff:127.0.0.1","port":443,"security":"tls","sni":"dl.example.com"}}`},
		{"xhttp_download localhost domain", `{"xhttp_download":{"enabled":true,"address":"localhost","port":443,"security":"tls"}}`},
		{"xhttp_download internal suffix", `{"xhttp_download":{"enabled":true,"address":"svc.internal","port":443,"security":"tls"}}`},
		{"xhttp_download security none rejected", `{"xhttp_download":{"enabled":true,"address":"dl.example.com","port":443,"security":"none"}}`},
		{"xhttp_download tls ip without sni", `{"xhttp_download":{"enabled":true,"address":"203.0.113.20","port":443,"security":"tls"}}`},
		{"xhttp_download node mode missing node_id", `{"xhttp_download":{"enabled":true,"target_mode":"node"}}`},
		{"xhttp_download node mode with address", `{"xhttp_download":{"enabled":true,"target_mode":"node","node_id":2,"address":"dl.example.com"}}`},
		{"xhttp_download explicit with node_id", `{"xhttp_download":{"enabled":true,"target_mode":"explicit","node_id":2,"address":"dl.example.com"}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := baseNode
			n.CoreConfigJSON = tc.cfg
			_, err := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{n}}, n.Name)
			require.Error(t, err)
		})
	}
}

func TestBuildSubscriptionEndpointsTLSNoneCDNAndXHTTPSplit(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	// 1. TLS + CDN + Explicit XHTTP Split downloadSettings.
	cdnNode := topology.NodeConfig{
		ID:             1,
		Name:           "cdn-node",
		PublicIPv4:     "198.51.100.10",
		PublicDomain:   "origin.example.com",
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key","tls_sni":"origin.example.com","tls_alpn":["h2","http/1.1"],"cdn_host":"203.0.113.50","cdn_port":8443,"xhttp_host":"origin.example.com","xhttp_path":"/up","xhttp_mode":"packet-up","xhttp_download":{"enabled":true,"target_mode":"explicit","address":"dl-cdn.example.com","port":443,"security":"tls","sni":"dl.example.com","alpn":["h2"],"xhttp_host":"dl.example.com","xhttp_path":"/dl","xhttp_mode":"auto"}}`,
		Enabled:        true,
	}
	// 2. security_mode: "none" behind CDN without public IPv4/IPv6 (publishes external TLS).
	noneCDNNode := topology.NodeConfig{
		ID:             2,
		Name:           "none-cdn",
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none","cdn_host":"edge.example.com","tls_sni":"app.example.com","tls_alpn":["h2"],"xhttp_path":"/x"}`,
		Enabled:        true,
	}
	// 3. security_mode: "none" WITHOUT cdn_host or public_domain -> fail-closed (not published).
	noneNoHost := topology.NodeConfig{
		ID:             3,
		Name:           "none-unpub",
		PublicIPv4:     "198.51.100.30",
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none"}`,
		Enabled:        true,
	}
	// 4. Managed node target for XHTTP Split ("node" mode) + IP rotation check.
	dlTarget := topology.NodeConfig{
		ID:                4,
		Name:              "dl-direct",
		PublicIPv4:        "203.0.113.40",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "dl-direct.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreType:          topology.CoreTypeXray,
		Enabled:           true,
	}
	splitToNode := topology.NodeConfig{
		ID:             5,
		Name:           "up-cdn-dl-node",
		PublicDomain:   "up.example.com",
		CoreType:       topology.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none","cdn_host":"up.example.com","tls_sni":"up.example.com","xhttp_mode":"packet-up","xhttp_download":{"enabled":true,"target_mode":"node","node_id":4,"xhttp_path":"/xhttp"}}`,
		Enabled:        true,
	}

	nodes := []topology.NodeConfig{cdnNode, noneCDNNode, noneNoHost, dlTarget, splitToNode}
	chains := []topology.ChainConfig{
		{ID: 1, Name: "c-cdn", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}},
		{ID: 2, Name: "c-none-cdn", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2}}},
		{ID: 3, Name: "c-none-unpub", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3}}},
		{ID: 5, Name: "c-split-node", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 5}}},
	}
	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "u@example.com", ChainID: 1, ClientUUID: "11111111-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u@example.com", ChainID: 2, ClientUUID: "22222222-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u@example.com", ChainID: 3, ClientUUID: "33333333-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "u@example.com", ChainID: 5, ClientUUID: "55555555-2222-4333-8444-555555555555", Status: topology.UserStatusActive, Enabled: true},
	}

	eps := buildSubscriptionEndpointsFromChains(nodes, chains, bindings, topology.SubscriptionOptions{})
	require.Len(t, eps, 3, "none-unpub must be skipped fail-closed")

	// Chain 1: TLS + CDN IP + explicit downloadSettings.
	ep1 := eps[0]
	assert.Equal(t, "203.0.113.50", ep1.Host)
	assert.Equal(t, "ipv4", ep1.Family)
	assert.Equal(t, 8443, ep1.Port)
	assert.Equal(t, topology.SecurityModeTLS, ep1.Security)
	assert.Equal(t, "origin.example.com", ep1.SNI)
	assert.Equal(t, "origin.example.com", ep1.HTTPHost)
	assert.Equal(t, []string{"h2", "http/1.1"}, ep1.ALPN)
	assert.Empty(t, ep1.PublicKey)
	require.NotNil(t, ep1.XHTTPExtra)
	ds1 := ep1.XHTTPExtra.DownloadSettings
	assert.Equal(t, "dl-cdn.example.com", ds1["address"])
	assert.Equal(t, 443, ds1["port"])
	assert.Equal(t, "tls", ds1["security"])
	tls1, ok := ds1["tlsSettings"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "dl.example.com", tls1["serverName"])
	assert.Equal(t, []string{"h2"}, tls1["alpn"])

	// Chain 2: security_mode "none" publishes external TLS on port 443 with CDN fallback Host.
	ep2 := eps[1]
	assert.Equal(t, "edge.example.com", ep2.Host)
	assert.Equal(t, 443, ep2.Port)
	assert.Equal(t, topology.SecurityModeTLS, ep2.Security)
	assert.Equal(t, "app.example.com", ep2.SNI)
	assert.Equal(t, "app.example.com", ep2.HTTPHost)
	assert.Equal(t, []string{"h2"}, ep2.ALPN)

	// Chain 5: managed node reference resolves target IP and REALITY parameters dynamically.
	ep5 := eps[2]
	require.NotNil(t, ep5.XHTTPExtra)
	ds5 := ep5.XHTTPExtra.DownloadSettings
	assert.Equal(t, "203.0.113.40", ds5["address"])
	assert.Equal(t, topology.SecurityModeReality, ds5["security"])
	real5, ok := ds5["realitySettings"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, kp.PublicKey, real5["publicKey"])
	assert.Equal(t, kp.ShortID, real5["shortId"])
	assert.Equal(t, "dl-direct.example.com", real5["serverName"])

	// Simulate IP rotation on target node 4 -> downloadSettings updates automatically.
	nodes[3].PublicIPv4 = "203.0.113.99"
	epsRotated := buildSubscriptionEndpointsFromChains(nodes, chains, bindings, topology.SubscriptionOptions{})
	require.Len(t, epsRotated, 3)
	assert.Equal(t, "203.0.113.99", epsRotated[2].XHTTPExtra.DownloadSettings["address"])

	// Non-REALITY terminating node with explicit reality xhttp_download must NOT inherit stale RealityPublicKey/SNI.
	tlsNodeWithStaleReality := topology.NodeConfig{
		ID:               10,
		Name:             "tls-stale-real",
		PublicIPv4:       "198.51.100.88",
		PublicDomain:     "tls-stale.example.com",
		RealitySNI:       "stale.example.com",
		RealityPublicKey: kp.PublicKey,
		RealityShortID:   kp.ShortID,
		CoreType:         topology.CoreTypeXray,
		CoreConfigJSON:   `{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key","xhttp_download":{"enabled":true,"target_mode":"explicit","address":"dl-real.example.com","port":443,"security":"reality"}}`,
		Enabled:          true,
	}
	_, staleErr := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{tlsNodeWithStaleReality}}, tlsNodeWithStaleReality.Name)
	require.Error(t, staleErr)

	// Managed Xray target node missing its own REALITY keys must NOT silently inherit terminating node's REALITY keys.
	targetNoKeys := topology.NodeConfig{
		ID:         11,
		Name:       "dl-xray-nokeys",
		PublicIPv4: "203.0.113.77",
		CoreType:   topology.CoreTypeXray,
		Enabled:    true,
	}
	termWithTarget := topology.NodeConfig{
		ID:                12,
		Name:              "term-real",
		PublicIPv4:        "198.51.100.77",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "term.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreType:          topology.CoreTypeXray,
		CoreConfigJSON:    `{"xhttp_download":{"enabled":true,"target_mode":"node","node_id":11,"security":"reality"}}`,
		Enabled:           true,
	}
	_, inheritErr := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{termWithTarget, targetNoKeys}}, termWithTarget.Name)
	require.Error(t, inheritErr)
}

func findInboundByTag(t *testing.T, inbounds []xray.InboundConfig, tag string) xray.InboundConfig {
	t.Helper()
	for _, inb := range inbounds {
		if inb.Tag == tag {
			return inb
		}
	}
	t.Fatalf("inbound tag %q not found", tag)
	return xray.InboundConfig{}
}
