package xray_test

import (
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

func TestManagedACMETLSPrimaryAndNamedInbounds(t *testing.T) {
	node := topology.NodeConfig{
		ID:                1,
		Name:              "edge-tls",
		PublicIPv4:        "192.0.2.10",
		PublicDomain:      "Edge.Example.COM",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "www.example.com",
		CoverTLSPort:      18443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "01234567",
		CoreType:          topology.CoreTypeXray,
		CoreConfigJSON: `{
			"security_mode": "tls",
			"tls_cert_source": "managed_acme",
			"tls_acme_challenge": "dns01",
			"client_inbounds": [
				{
					"tag": "cdn-alt",
					"port": 9443,
					"transport": "ws",
					"security_mode": "tls",
					"tls_sni": "ws.example.com",
					"tls_acme_challenge": "tls_alpn01"
				},
				{
					"tag": "custom-edge",
					"port": 9444,
					"transport": "xhttp",
					"security_mode": "tls",
					"tls_cert_source": "custom",
					"tls_cert_file": "/etc/ssl/custom.crt",
					"tls_key_file": "/etc/ssl/custom.key",
					"tls_sni": "custom.example.com"
				}
			]
		}`,
		Enabled: true,
	}

	specs, err := extractNodeManagedTLSSpecs(node)
	require.NoError(t, err)
	require.Len(t, specs, 2)
	assert.Equal(t, topology.ManagedTLSSpec{Domain: "edge.example.com", ChallengeType: topology.TLSACMEChallengeDNS01}, specs[0])
	assert.Equal(t, topology.ManagedTLSSpec{Domain: "ws.example.com", ChallengeType: topology.TLSACMEChallengeTLSALPN01}, specs[1])

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{
			{ID: 1, Name: "c1", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 2, Name: "c2", EntryPort: 0, ClientInboundTag: "cdn-alt", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 3, Name: "c3", EntryPort: 0, ClientInboundTag: "custom-edge", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 1, ClientUUID: "11111111-1111-1111-1111-111111111111", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 2, ClientUUID: "22222222-2222-2222-2222-222222222222", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 3, ClientUUID: "33333333-3333-3333-3333-333333333333", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	cfg, err := BuildNodeConfig(state, node.Name)
	require.NoError(t, err)

	byPort := make(map[int]xray.InboundConfig)
	for _, inb := range cfg.Inbounds {
		if inb.Protocol == "vless" {
			byPort[inb.Port] = inb
		}
	}
	require.Contains(t, byPort, 8443)
	require.Contains(t, byPort, 9443)
	require.Contains(t, byPort, 9444)

	primaryTLS := byPort[8443].StreamSettings.TLSSettings
	require.NotNil(t, primaryTLS)
	assert.Equal(t, "edge.example.com", primaryTLS.ServerName)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/edge.example.com.crt", primaryTLS.Certificates[0].CertificateFile)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/edge.example.com.key", primaryTLS.Certificates[0].KeyFile)

	wsTLS := byPort[9443].StreamSettings.TLSSettings
	require.NotNil(t, wsTLS)
	assert.Equal(t, "ws.example.com", wsTLS.ServerName)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/ws.example.com.crt", wsTLS.Certificates[0].CertificateFile)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/ws.example.com.key", wsTLS.Certificates[0].KeyFile)

	customTLS := byPort[9444].StreamSettings.TLSSettings
	require.NotNil(t, customTLS)
	assert.Equal(t, "/etc/ssl/custom.crt", customTLS.Certificates[0].CertificateFile)
	assert.Equal(t, "/etc/ssl/custom.key", customTLS.Certificates[0].KeyFile)

	// Custom TLSCertsDir override is respected deterministically.
	node.TLSCertsDir = "/var/lib/custom-agent/certs"
	state.Nodes[0] = node
	cfgCustomDir, err := BuildNodeConfig(state, node.Name)
	require.NoError(t, err)
	for _, inb := range cfgCustomDir.Inbounds {
		if inb.Port == 8443 {
			assert.Equal(t, "/var/lib/custom-agent/certs/edge.example.com.crt", inb.StreamSettings.TLSSettings.Certificates[0].CertificateFile)
			assert.Equal(t, "/var/lib/custom-agent/certs/edge.example.com.key", inb.StreamSettings.TLSSettings.Certificates[0].KeyFile)
		}
	}
}

func TestManagedACMETLSValidationFailures(t *testing.T) {
	base := topology.NodeConfig{
		ID:          1,
		Name:        "edge-bad",
		PublicIPv4:  "192.0.2.10",
		DirectPort:  8443,
		TransitPort: 8444,
		CoreType:    topology.CoreTypeXray,
		Enabled:     true,
	}

	// Missing both tls_sni and public_domain.
	n1 := base
	n1.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme"}`
	_, err := extractNodeManagedTLSSpecs(n1)
	require.Error(t, err)

	// IP literal in public_domain with empty tls_sni is rejected.
	n2 := base
	n2.PublicDomain = "192.0.2.10"
	n2.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme"}`
	_, err = extractNodeManagedTLSSpecs(n2)
	require.Error(t, err)

	// Invalid challenge type is rejected.
	n3 := base
	n3.PublicDomain = "edge.example.com"
	n3.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"http01"}`
	_, err = extractNodeManagedTLSSpecs(n3)
	require.Error(t, err)

	// Custom mode still enforces tls_cert_file and tls_key_file strictly.
	n4 := base
	n4.PublicDomain = "edge.example.com"
	n4.CoreConfigJSON = `{"security_mode":"tls"}`
	_, err = extractNodeManagedTLSSpecs(n4)
	require.Error(t, err)
}
