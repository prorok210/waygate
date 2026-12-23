package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxManagedACMETLSValidationAndSpecs(t *testing.T) {
	node := topology.NodeConfig{
		ID:           1,
		Name:         "sb-acme-01",
		PublicIPv4:   "192.0.2.10",
		PublicDomain: "Edge.Example.COM",
		CoreType:     topology.CoreTypeSingbox,
		CoreConfigJSON: `{
			"client_inbounds": [
				{
					"tag": "hy2-main",
					"protocol": "hysteria2",
					"port": 443,
					"tls_cert_source": "managed_acme",
					"tls_acme_challenge": "dns01"
				},
				{
					"tag": "tuic-alt",
					"protocol": "tuic",
					"port": 8443,
					"tls_cert_source": "managed_acme"
				},
				{
					"tag": "anytls-tcp",
					"protocol": "anytls",
					"port": 9443,
					"tls_cert_source": "managed_acme",
					"tls_acme_challenge": "tls_alpn01",
					"tls_sni": "Any.Example.COM"
				},
				{
					"tag": "vless-tls",
					"protocol": "vless",
					"port": 10443,
					"security_mode": "tls",
					"transport": "ws",
					"tls_cert_source": "managed_acme",
					"tls_acme_challenge": "dns01",
					"tls_sni": "ws.example.com"
				},
				{
					"tag": "custom-hy2",
					"protocol": "hysteria2",
					"port": 11443,
					"tls_cert_file": "/etc/sing-box/custom.crt",
					"tls_key_file": "/etc/sing-box/custom.key",
					"tls_sni": "custom.example.com"
				},
				{
					"tag": "disabled-hy2",
					"protocol": "hysteria2",
					"port": 12443,
					"enabled": false,
					"tls_cert_source": "managed_acme",
					"tls_sni": "disabled.example.com"
				}
			]
		}`,
		Enabled: true,
	}

	specs, err := topology.ExtractNodeManagedTLSSpecsWithResolver(node, driversingbox.NewParserResolver())
	require.NoError(t, err)
	require.Len(t, specs, 3)
	assert.Equal(t, topology.ManagedTLSSpec{Domain: "edge.example.com", ChallengeType: topology.TLSACMEChallengeDNS01}, specs[0])
	assert.Equal(t, topology.ManagedTLSSpec{Domain: "any.example.com", ChallengeType: topology.TLSACMEChallengeTLSALPN01}, specs[1])
	assert.Equal(t, topology.ManagedTLSSpec{Domain: "ws.example.com", ChallengeType: topology.TLSACMEChallengeDNS01}, specs[2])

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{
			{ID: 1, Name: "c1", ClientInboundTag: "hy2-main", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 2, Name: "c2", ClientInboundTag: "anytls-tcp", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 3, Name: "c3", ClientInboundTag: "vless-tls", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 4, Name: "c4", ClientInboundTag: "custom-hy2", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 1, ClientUUID: "11111111-1111-1111-1111-111111111111", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 2, ClientUUID: "22222222-2222-2222-2222-222222222222", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 3, ClientUUID: "33333333-3333-3333-3333-333333333333", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u1@example.com", SubToken: "tok1", ChainID: 4, ClientUUID: "44444444-4444-4444-4444-444444444444", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	plan, err := driversingbox.BuildSingboxNodePlan(state, node.Name)
	require.NoError(t, err)
	byTag := make(map[string]driversingbox.InboundConfig)
	for _, grp := range plan.ClientGroups {
		byTag[grp.Inbound.Tag] = grp.Inbound
	}
	assert.Equal(t, topology.TLSCertSourceManagedACME, byTag["hy2-main"].TLSCertSource)
	assert.Equal(t, topology.TLSACMEChallengeDNS01, byTag["hy2-main"].TLSACMEChallenge)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/edge.example.com.crt", byTag["hy2-main"].TLSCertFile)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/edge.example.com.key", byTag["hy2-main"].TLSKeyFile)
	assert.Equal(t, "edge.example.com", byTag["hy2-main"].TLSSNI)

	assert.Equal(t, proto.DefaultTLSCertsDir+"/any.example.com.crt", byTag["anytls-tcp"].TLSCertFile)
	assert.Equal(t, topology.TLSACMEChallengeTLSALPN01, byTag["anytls-tcp"].TLSACMEChallenge)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/ws.example.com.crt", byTag["vless-tls"].TLSCertFile)
	assert.Equal(t, "/etc/sing-box/custom.crt", byTag["custom-hy2"].TLSCertFile)
	assert.Empty(t, byTag["custom-hy2"].TLSCertSource)

	// Custom TLSCertsDir override is propagated deterministically.
	node.TLSCertsDir = "/var/lib/custom-agent/certs"
	state.Nodes[0] = node
	planCustom, err := driversingbox.BuildSingboxNodePlan(state, node.Name)
	require.NoError(t, err)
	for _, grp := range planCustom.ClientGroups {
		if grp.Inbound.Tag == "hy2-main" {
			assert.Equal(t, "/var/lib/custom-agent/certs/edge.example.com.crt", grp.Inbound.TLSCertFile)
			assert.Equal(t, "/var/lib/custom-agent/certs/edge.example.com.key", grp.Inbound.TLSKeyFile)
		}
	}
}

func TestSingboxManagedACMETLSFailClosedAndLegacyCompat(t *testing.T) {
	// Legacy config without tls_cert_source remains valid and unchanged.
	legacy, err := driversingbox.ParseSingboxCoreConfig(`{"client_inbounds":[{"tag":"hy2-old","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/sing-box/a.crt","tls_key_file":"/etc/sing-box/a.key"}]}`)
	require.NoError(t, err)
	require.Len(t, legacy.ClientInbounds, 1)
	assert.Empty(t, legacy.ClientInbounds[0].TLSCertSource)
	assert.Empty(t, legacy.ClientInbounds[0].TLSACMEChallenge)

	// Reject invalid combinations fail-closed.
	badConfigs := []struct {
		name string
		raw  string
	}{
		{"unsupported cert source", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"self_signed"}]}`},
		{"unsupported challenge", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme","tls_acme_challenge":"http01"}]}`},
		{"challenge with custom source", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"custom","tls_acme_challenge":"dns01","tls_cert_file":"/a.crt","tls_key_file":"/a.key"}]}`},
		{"challenge with implicit custom source", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_acme_challenge":"dns01","tls_cert_file":"/a.crt","tls_key_file":"/a.key"}]}`},
		{"managed_acme with custom cert path", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme","tls_cert_file":"/a.crt"}]}`},
		{"managed_acme with custom key path", `{"client_inbounds":[{"tag":"tuic","protocol":"tuic","port":8443,"tls_cert_source":"managed_acme","tls_key_file":"/a.key"}]}`},
		{"managed_acme on vless reality", `{"client_inbounds":[{"tag":"vless-r","protocol":"vless","port":443,"security_mode":"reality","tls_cert_source":"managed_acme"}]}`},
		{"managed_acme on vless none", `{"client_inbounds":[{"tag":"vless-n","protocol":"vless","port":8443,"security_mode":"none","transport":"ws","tls_cert_source":"managed_acme"}]}`},
		{"challenge on vless reality", `{"client_inbounds":[{"tag":"vless-r","protocol":"vless","port":443,"security_mode":"reality","tls_acme_challenge":"dns01"}]}`},
		{"custom missing paths", `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"custom"}]}`},
	}
	for _, tc := range badConfigs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := driversingbox.ParseSingboxCoreConfig(tc.raw)
			require.Error(t, err)
		})
	}

	// Missing both tls_sni and public_domain fails ExtractNodeManagedTLSSpecs.
	_, err = topology.ExtractNodeManagedTLSSpecsWithResolver(topology.NodeConfig{
		ID:             1,
		Name:           "sb-nodomain",
		CoreType:       topology.CoreTypeSingbox,
		CoreConfigJSON: `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme"}]}`,
		Enabled:        true,
	}, driversingbox.NewParserResolver())
	require.Error(t, err)

	// IP literal public_domain with empty tls_sni fails ExtractNodeManagedTLSSpecs.
	_, err = topology.ExtractNodeManagedTLSSpecsWithResolver(topology.NodeConfig{
		ID:             2,
		Name:           "sb-ipdomain",
		PublicDomain:   "192.0.2.10",
		CoreType:       topology.CoreTypeSingbox,
		CoreConfigJSON: `{"client_inbounds":[{"tag":"tuic","protocol":"tuic","port":8443,"tls_cert_source":"managed_acme"}]}`,
		Enabled:        true,
	}, driversingbox.NewParserResolver())
	require.Error(t, err)
}
