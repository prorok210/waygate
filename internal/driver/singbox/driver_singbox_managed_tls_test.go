package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxDriverManagedACMETLSDescriptorsSpecsAndRender(t *testing.T) {
	reg := core.DefaultRegistry()
	drv, err := reg.Resolve(core.CoreTypeSingbox)
	require.NoError(t, err)

	raw := `{
		"client_inbounds": [
			{
				"tag": "hy2-main",
				"protocol": "hysteria2",
				"port": 443,
				"tls_cert_source": "managed_acme",
				"tls_acme_challenge": "dns01",
				"tls_sni": "Hy2.Example.COM"
			},
			{
				"tag": "tuic-alt",
				"protocol": "tuic",
				"port": 8443,
				"tls_cert_source": "managed_acme"
			},
			{
				"tag": "anytls-edge",
				"protocol": "anytls",
				"port": 9443,
				"tls_cert_source": "managed_acme",
				"tls_acme_challenge": "tls_alpn01"
			},
			{
				"tag": "vless-ws",
				"protocol": "vless",
				"port": 10443,
				"security_mode": "tls",
				"transport": "ws",
				"tls_cert_source": "managed_acme",
				"tls_sni": "WS.Example.COM"
			},
			{
				"tag": "vless-reality",
				"protocol": "vless",
				"port": 443,
				"security_mode": "reality",
				"transport": "vision",
				"reality_sni": "www.example.com"
			}
		]
	}`
	norm, err := drv.NormalizeCoreConfig(raw)
	require.NoError(t, err)
	assert.Contains(t, norm, `"tls_cert_source":"managed_acme"`)
	assert.Contains(t, norm, `"tls_sni":"hy2.example.com"`)

	priv, pub := testSingboxKeys(t)
	node := topology.NodeConfig{
		ID:                1,
		Name:              "sb-acme-node",
		CoreType:          core.CoreTypeSingbox,
		CoreConfigJSON:    norm,
		TLSCertsDir:       "/var/lib/custom-agent/tls-certs",
		PublicIPv4:        "192.0.2.10",
		PublicDomain:      "edge.example.com",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "www.example.com",
		CoverTLSPort:      18443,
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    "01234567",
		Enabled:           true,
	}
	nc := core.NodeContextFromNode(node)
	require.NoError(t, drv.ValidateNode(nc))

	specs, err := core.ResolveNodeManagedTLSSpecs(reg, nc)
	require.NoError(t, err)
	require.Len(t, specs, 3)
	assert.Equal(t, core.ManagedTLSCertSpec{Domain: "hy2.example.com", ChallengeType: topology.TLSACMEChallengeDNS01}, specs[0])
	assert.Equal(t, core.ManagedTLSCertSpec{Domain: "edge.example.com", ChallengeType: topology.TLSACMEChallengeTLSALPN01}, specs[1])
	assert.Equal(t, core.ManagedTLSCertSpec{Domain: "ws.example.com", ChallengeType: topology.TLSACMEChallengeDNS01}, specs[2])

	descs, err := core.ResolveNodeClientInbounds(reg, nc)
	require.NoError(t, err)
	require.Len(t, descs, 5)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[0].TLSCertSource)
	assert.Equal(t, topology.TLSACMEChallengeDNS01, descs[0].TLSACMEChallenge)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[1].TLSCertSource)
	assert.Equal(t, topology.TLSACMEChallengeDNS01, descs[1].TLSACMEChallenge)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[2].TLSCertSource)
	assert.Equal(t, topology.TLSACMEChallengeTLSALPN01, descs[2].TLSACMEChallenge)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[3].TLSCertSource)
	assert.Empty(t, descs[4].TLSCertSource)
	assert.Empty(t, descs[4].TLSACMEChallenge)

	// Render verifies managed PEM paths and server_name across all TLS protocols.
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{
			{ID: 1, Name: "c-hy2", ClientInboundTag: "hy2-main", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 2, Name: "c-tuic", ClientInboundTag: "tuic-alt", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 3, Name: "c-any", ClientInboundTag: "anytls-edge", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 4, Name: "c-ws", ClientInboundTag: "vless-ws", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "u@example.com", SubToken: "tok", ChainID: 1, ClientUUID: "11111111-1111-1111-1111-111111111111", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u@example.com", SubToken: "tok", ChainID: 2, ClientUUID: "22222222-2222-2222-2222-222222222222", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u@example.com", SubToken: "tok", ChainID: 3, ClientUUID: "33333333-3333-3333-3333-333333333333", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "u@example.com", SubToken: "tok", ChainID: 4, ClientUUID: "44444444-4444-4444-4444-444444444444", Status: topology.UserStatusActive, Enabled: true},
		},
	}
	rendered, err := drv.Render(core.RenderContext{State: state, NodeName: node.Name})
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(rendered.WireConfig, &doc))
	tlsByTag := make(map[string]map[string]any)
	rawInbs, ok := doc["inbounds"].([]any)
	require.True(t, ok)
	for _, rawInb := range rawInbs {
		m, ok := rawInb.(map[string]any)
		require.True(t, ok)
		tag, ok := m["tag"].(string)
		require.True(t, ok)
		tlsMap, ok := m["tls"].(map[string]any)
		require.True(t, ok)
		tlsByTag[tag] = tlsMap
	}
	assert.Equal(t, "/var/lib/custom-agent/tls-certs/hy2.example.com.crt", tlsByTag["client-in-hy2-main"]["certificate_path"])
	assert.Equal(t, "/var/lib/custom-agent/tls-certs/hy2.example.com.key", tlsByTag["client-in-hy2-main"]["key_path"])
	assert.Equal(t, "hy2.example.com", tlsByTag["client-in-hy2-main"]["server_name"])
	assert.Equal(t, "/var/lib/custom-agent/tls-certs/edge.example.com.crt", tlsByTag["client-in-tuic-alt"]["certificate_path"])
	assert.Equal(t, "/var/lib/custom-agent/tls-certs/edge.example.com.crt", tlsByTag["client-in-anytls-edge"]["certificate_path"])
	assert.Equal(t, "/var/lib/custom-agent/tls-certs/ws.example.com.crt", tlsByTag["client-in-vless-ws"]["certificate_path"])

	// ValidateNode rejects managed_acme when both tls_sni and public_domain are missing.
	ncNoDomain := core.NodeContextFromNode(topology.NodeConfig{
		ID:             2,
		Name:           "sb-no-domain",
		CoreType:       core.CoreTypeSingbox,
		CoreConfigJSON: `{"client_inbounds":[{"tag":"hy2","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme"}]}`,
		Enabled:        true,
	})
	require.Error(t, drv.ValidateNode(ncNoDomain))

	// Direct buildSingboxServerTLS fallback resolves default TLSCertsDir and fails closed without domain.
	tlsCfg, err := driversingbox.BuildSingboxServerTLS(driversingbox.InboundConfig{
		Tag:           "hy2",
		TLSCertSource: topology.TLSCertSourceManagedACME,
		TLSSNI:        "direct.example.com",
	}, []string{"h3"}, "", "")
	require.NoError(t, err)
	assert.Equal(t, proto.DefaultTLSCertsDir+"/direct.example.com.crt", tlsCfg["certificate_path"])
	assert.Equal(t, proto.DefaultTLSCertsDir+"/direct.example.com.key", tlsCfg["key_path"])
	assert.Equal(t, "direct.example.com", tlsCfg["server_name"])

	_, err = driversingbox.BuildSingboxServerTLS(driversingbox.InboundConfig{
		Tag:           "hy2",
		TLSCertSource: topology.TLSCertSourceManagedACME,
	}, []string{"h3"}, "", "")
	require.Error(t, err)
}
