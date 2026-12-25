package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

func TestSingboxManagedACMETLSFullCycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	prov := &store.Provider{Name: "cf-singbox", Kind: "cloudflare", Category: "dns", ConfigEnc: "v1:e30="}
	require.NoError(t, s.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:           "sb-acme-sync",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.40:9223",
		PublicIPv4:     "192.0.2.40",
		PublicDomain:   "sb.example.com",
		CoreType:       "singbox",
		CoreConfigJSON: `{}`,
		DNSProviderID:  &prov.ID,
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	// Create a chain referencing hy2-main and anytls-edge so rendered config includes both TLS inbounds.
	node.CoreConfigJSON = `{"client_inbounds":[{"tag":"hy2-main","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/sing-box/c.pem","tls_key_file":"/etc/sing-box/k.pem"},{"tag":"anytls-edge","protocol":"anytls","port":9443,"tls_cert_file":"/etc/sing-box/c.pem","tls_key_file":"/etc/sing-box/k.pem"}]}`
	require.NoError(t, s.UpdateNode(ctx, node))
	hyChain := &store.Chain{
		Name:             "sb-hy2-chain",
		ClientInboundTag: "hy2-main",
		Enabled:          true,
		EgressMode:       "direct",
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: "node", NodeID: &node.ID}},
	}
	require.NoError(t, s.CreateChain(ctx, hyChain))
	anyChain := &store.Chain{
		Name:             "sb-anytls-chain",
		ClientInboundTag: "anytls-edge",
		Enabled:          true,
		EgressMode:       "direct",
		Hops:             []store.ChainHop{{HopOrder: 0, Kind: "node", NodeID: &node.ID}},
	}
	require.NoError(t, s.CreateChain(ctx, anyChain))

	customDir := "/var/lib/sb-agent/tls-certs"
	fakeAgent := &tlsSyncFakeAgent{tlsCertsDir: customDir}
	acmeIssuer := &tlsCertTestACMEIssuer{}
	zoneProv := &fakeZoneListerDNSProvider{
		zones: []ipmgmt.DNSZone{
			{ID: "zone-root", Name: "example.com", Status: "active"},
		},
	}

	certMgr, err := NewNodeTLSCertManager(NodeTLSCertManagerConfig{
		Store:     s,
		Box:       box,
		Clients:   singleFakeFactory{agent: fakeAgent},
		Providers: &fakeMirrorProviderResolver{byID: map[int64]ipmgmt.DNSProvider{prov.ID: zoneProv}},
		ACME:      acmeIssuer,
	})
	require.NoError(t, err)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)
	syncer.SetTLSCertManager(certMgr)

	// 1. Unowned DNS zone fails closed on ValidateNodeConfig and UpdateNodeConfig.
	outsideRaw := json.RawMessage(`{"client_inbounds":[{"tag":"hy2-main","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"outside.invalid.example"},{"tag":"anytls-edge","protocol":"anytls","port":9443,"tls_cert_file":"/etc/sing-box/c.pem","tls_key_file":"/etc/sing-box/k.pem"}]}`)
	valRes, err := syncer.ValidateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &outsideRaw})
	require.NoError(t, err)
	assert.False(t, valRes.Valid)
	require.NotEmpty(t, valRes.Errors)
	assert.Contains(t, valRes.Errors[0], `does not belong to any DNS zone managed by provider "cf-singbox"`)

	_, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &outsideRaw})
	require.ErrorIs(t, err, ErrConfigValidation)

	// 2. Non-443 cdn_port with tls_alpn01 fails closed.
	badALPNRaw := json.RawMessage(`{"client_inbounds":[{"tag":"hy2-main","protocol":"hysteria2","port":443,"tls_cert_source":"managed_acme","tls_acme_challenge":"tls_alpn01","tls_sni":"sb.example.com","cdn_port":8443},{"tag":"anytls-edge","protocol":"anytls","port":9443,"tls_cert_file":"/etc/sing-box/c.pem","tls_key_file":"/etc/sing-box/k.pem"}]}`)
	_, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &badALPNRaw})
	require.ErrorIs(t, err, ErrConfigValidation)
	assert.Contains(t, err.Error(), "requires external port 443")

	// 3. Valid managed ACME config (hy2 dns01 + anytls tls_alpn01) primes TLSCertsDir, issues certs, syncs before ApplyCoreConfig, and uses GracefulReload.
	validRaw := json.RawMessage(`{
		"client_inbounds": [
			{
				"tag": "hy2-main",
				"protocol": "hysteria2",
				"port": 443,
				"tls_cert_source": "managed_acme",
				"tls_acme_challenge": "dns01",
				"tls_sni": "hy2.example.com"
			},
			{
				"tag": "anytls-edge",
				"protocol": "anytls",
				"port": 9443,
				"tls_cert_source": "managed_acme",
				"tls_acme_challenge": "tls_alpn01",
				"tls_sni": "any.example.com"
			}
		]
	}`)
	applyRes, err := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{
		CoreConfig: &validRaw,
		Apply:      true,
	})
	require.NoError(t, err)
	assert.True(t, applyRes.Applied)

	fakeAgent.mu.Lock()
	require.Equal(t, []string{"sync_tls_certs", "apply_core"}, fakeAgent.order)
	require.Len(t, fakeAgent.tlsSyncs, 1)
	assert.True(t, fakeAgent.tlsSyncs[0].SkipCoreReload)
	assert.Len(t, fakeAgent.tlsSyncs[0].Certs, 2)
	require.Len(t, fakeAgent.alpnCalls, 2)
	assert.Equal(t, proto.ACMEChallengeActionSet, fakeAgent.alpnCalls[0].Action)
	assert.Equal(t, proto.ACMEChallengeActionClear, fakeAgent.alpnCalls[1].Action)
	require.Len(t, fakeAgent.coreApplies, 1)
	assert.False(t, fakeAgent.coreApplies[0].GracefulReload)
	appliedJSON := fakeAgent.coreApplies[0].Config
	fakeAgent.mu.Unlock()

	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(appliedJSON), &doc))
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
	assert.Equal(t, customDir+"/hy2.example.com.crt", tlsByTag["client-in-hy2-main"]["certificate_path"])
	assert.Equal(t, customDir+"/hy2.example.com.key", tlsByTag["client-in-hy2-main"]["key_path"])
	assert.Equal(t, "hy2.example.com", tlsByTag["client-in-hy2-main"]["server_name"])
	assert.Equal(t, customDir+"/any.example.com.crt", tlsByTag["client-in-anytls-edge"]["certificate_path"])
	assert.Equal(t, customDir+"/any.example.com.key", tlsByTag["client-in-anytls-edge"]["key_path"])
	assert.Equal(t, "any.example.com", tlsByTag["client-in-anytls-edge"]["server_name"])

	// 4. Manual RenewNodeCert pushes SkipCoreReload=false so the agent reloads sing-box gracefully.
	certs, err := certMgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, certs, 2)
	_, err = certMgr.RenewNodeCert(ctx, node.ID, certs[0].ID)
	require.NoError(t, err)

	fakeAgent.mu.Lock()
	require.Len(t, fakeAgent.tlsSyncs, 2)
	assert.False(t, fakeAgent.tlsSyncs[1].SkipCoreReload)
	fakeAgent.mu.Unlock()
}
