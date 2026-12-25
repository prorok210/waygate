package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
)

func TestNodeConfigPreviewSubscriptionPreviewsAndLiveSubTLSCDNSplit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	// Target node for managed XHTTP Split reference.
	dlNode := &store.Node{
		Name:                 "dl-node",
		AgentAddr:            "10.250.0.31:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       "{}",
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "203.0.113.31",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "dl.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, dlNode))

	// Primary node without any chains yet -> synthetic subscription preview.
	tlsNode := &store.Node{
		Name:             "cdn-edge",
		AgentAddr:        "10.250.0.32:9223",
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeManaged,
		PublicIPv4:       "198.51.100.32",
		PublicDomain:     "origin.example.com",
		ClientTransport:  topology.ClientTransportXHTTP,
		TransitTransport: topology.TransitTransportXHTTP,
		Enabled:          true,
	}
	require.NoError(t, st.CreateNode(ctx, tlsNode))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &mapAgentFactory{clients: map[int64]AgentClient{}},
	})
	require.NoError(t, err)

	// 1. Preview unsaved TLS + CDN + XHTTP Split (managed node_id) on node with zero chains -> synthetic preview.
	candJSON := json.RawMessage(`{
		"security_mode": "tls",
		"tls_cert_file": "/etc/ssl/origin.crt",
		"tls_key_file": "/etc/ssl/origin.key",
		"tls_sni": "origin.example.com",
		"tls_alpn": ["h2", "http/1.1"],
		"cdn_host": "203.0.113.88",
		"cdn_port": 443,
		"xhttp_host": "origin.example.com",
		"xhttp_mode": "packet-up",
		"xhttp_download": {
			"enabled": true,
			"target_mode": "node",
			"node_id": ` + jsonNumber(dlNode.ID) + `
		}
	}`)
	preview, err := syncer.PreviewNodeConfig(ctx, tlsNode.ID, NodeConfigCandidate{
		CoreConfig: &candJSON,
	})
	require.NoError(t, err)
	require.NotNil(t, preview.SubscriptionPreviews)
	assert.True(t, preview.SubscriptionPreviews.Synthetic)
	assert.Equal(t, 1, preview.SubscriptionPreviews.EndpointsCount)
	assert.Contains(t, preview.SubscriptionPreviews.VLESS, "vless://00000000-0000-4000-8000-000000000001@203.0.113.88:443")
	assert.Contains(t, preview.SubscriptionPreviews.VLESS, "security=tls")
	assert.Contains(t, preview.SubscriptionPreviews.VLESS, "downloadSettings")
	assert.Contains(t, preview.SubscriptionPreviews.Clash, "203.0.113.88")
	assert.Contains(t, preview.SubscriptionPreviews.Clash, "download-settings:")
	assert.Contains(t, preview.SubscriptionPreviews.Clash, "203.0.113.31")
	var sbDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(preview.SubscriptionPreviews.SingBox), &sbDoc))
	sbOutbounds, ok := sbDoc["outbounds"].([]any)
	require.True(t, ok, "sing-box outbounds must be an array")
	require.NotEmpty(t, sbOutbounds, "sing-box outbounds must include fallback groups/direct")
	for _, rawOB := range sbOutbounds {
		ob, ok := rawOB.(map[string]any)
		require.True(t, ok, "sing-box outbound must be an object")
		assert.NotEqual(t, "vless", ob["type"], "XHTTP endpoint must not be emitted in sing-box JSON")
	}
	assert.NotContains(t, preview.SubscriptionPreviews.SingBox, "203.0.113.88")
	assert.Contains(t, preview.SubscriptionPreviews.Xray, `"address": "203.0.113.88"`)
	assert.Contains(t, preview.SubscriptionPreviews.Xray, `"downloadSettings"`)

	// 2. Preview security_mode "none" with no cdn_host and no public_domain returns 0 preview endpoints fail-closed.
	noDomainNode := &store.Node{
		Name:            "none-bare",
		AgentAddr:       "10.250.0.33:9223",
		CoreType:        core.CoreTypeXray,
		CoreConfigJSON:  "{}",
		ConfigMode:      core.ConfigModeManaged,
		PublicIPv4:      "198.51.100.33",
		ClientTransport: topology.ClientTransportXHTTP,
		Enabled:         true,
	}
	require.NoError(t, st.CreateNode(ctx, noDomainNode))
	noneBareJSON := json.RawMessage(`{"security_mode":"none"}`)
	noneBarePrev, err := syncer.PreviewNodeConfig(ctx, noDomainNode.ID, NodeConfigCandidate{
		CoreConfig: &noneBareJSON,
	})
	require.NoError(t, err)
	require.NotNil(t, noneBarePrev.SubscriptionPreviews)
	assert.Equal(t, 0, noneBarePrev.SubscriptionPreviews.EndpointsCount)
	assert.Empty(t, noneBarePrev.SubscriptionPreviews.VLESS)

	// 3. ValidateNodeConfig rejects nonexistent xhttp_download.node_id fail-closed.
	badSplitJSON := json.RawMessage(`{"security_mode":"none","cdn_host":"edge.example.com","xhttp_download":{"enabled":true,"target_mode":"node","node_id":99999}}`)
	valRes, err := syncer.ValidateNodeConfig(ctx, tlsNode.ID, NodeConfigCandidate{
		CoreConfig: &badSplitJSON,
	})
	require.NoError(t, err)
	assert.False(t, valRes.Valid)
	require.NotEmpty(t, valRes.Errors)

	// 4. Persist candidate config, attach active chain & subscription -> non-synthetic preview + live SubProvider parity.
	_, err = syncer.UpdateNodeConfig(ctx, tlsNode.ID, NodeConfigCandidate{
		CoreConfig: &candJSON,
		Apply:      false,
	})
	require.NoError(t, err)

	chain := &store.Chain{
		Name:       "cdn-chain",
		Label:      "CDN Edge",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(tlsNode.ID), TransitFamily: topology.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chain))

	livePrev, err := syncer.PreviewNodeConfig(ctx, tlsNode.ID, NodeConfigCandidate{})
	require.NoError(t, err)
	require.NotNil(t, livePrev.SubscriptionPreviews)
	assert.False(t, livePrev.SubscriptionPreviews.Synthetic)
	assert.Equal(t, 1, livePrev.SubscriptionPreviews.EndpointsCount)
	assert.Contains(t, livePrev.SubscriptionPreviews.VLESS, "#CDN%20Edge")

	subRec := createTestUserSub(t, st, &store.Subscription{
		Name:      "main",
		XrayEmail: "cdn-alice/main",
		SubToken:  testSubToken(t),
		VLESSUUID: testUUID(t),
		Status:    topology.UserStatusActive,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{SubscriptionID: subRec.ID, ChainID: chain.ID, ClientUUID: subRec.VLESSUUID},
	}))

	provider, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "sub",
	})
	require.NoError(t, err)
	profile, err := provider.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.Len(t, profile.Endpoints, 1)
	ep := profile.Endpoints[0]
	assert.Equal(t, sub.SecurityTLS, ep.Security)
	assert.Equal(t, "203.0.113.88", ep.Host)
	assert.Equal(t, "origin.example.com", ep.SNI)
	assert.Equal(t, "origin.example.com", ep.HTTPHost)
	assert.Equal(t, []string{"h2", "http/1.1"}, ep.ALPN)
	require.NotNil(t, ep.XHTTPExtra)
	assert.Equal(t, "203.0.113.31", ep.XHTTPExtra.DownloadSettings["address"])

	// 5. Raw mode omits SubscriptionPreviews.
	rawMode := core.ConfigModeRaw
	rawCfg := `{"inbounds":[{"tag":"api","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door"}]}`
	rawPrev, err := syncer.PreviewNodeConfig(ctx, tlsNode.ID, NodeConfigCandidate{
		ConfigMode:     &rawMode,
		ConfigTemplate: &rawCfg,
	})
	require.NoError(t, err)
	assert.Nil(t, rawPrev.SubscriptionPreviews)
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
