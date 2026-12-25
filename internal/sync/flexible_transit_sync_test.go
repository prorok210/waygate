package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestBuildHopProbeTargetRespectsFlexibleTransitAndCDN(t *testing.T) {
	t.Parallel()

	tlsNode := store.Node{
		Name:         "tls-exit",
		CoreType:     core.CoreTypeXray,
		PublicIPv4:   "198.51.100.40",
		PublicDomain: "tls-exit.example.com",
		TransitPort:  8444,
		CoreConfigJSON: `{
			"transit_transport":"grpc",
			"transit_port":8455,
			"transit_security_mode":"tls",
			"transit_tls_cert_source":"managed_acme",
			"transit_sni":"tr.tls-exit.example.com",
			"transit_alpn":["h2"]
		}`,
	}
	targetTLS, needProbe, ok := buildHopProbeTarget(tlsNode, topology.TransitFamilyIPv4)
	require.True(t, ok)
	require.True(t, needProbe)
	assert.Equal(t, "198.51.100.40", targetTLS.IP)
	assert.Empty(t, targetTLS.Host)
	assert.Equal(t, 8455, targetTLS.Port)
	assert.Equal(t, "tr.tls-exit.example.com", targetTLS.SNI)
	assert.Equal(t, []string{"h2"}, targetTLS.ALPN)

	noneCDNNode := store.Node{
		Name:         "cdn-exit",
		CoreType:     core.CoreTypeXray,
		PublicDomain: "origin.example.com",
		WGIP:         "10.250.0.41",
		CoreConfigJSON: `{
			"transit_transport":"ws",
			"transit_security_mode":"none",
			"transit_none_listen_addr":"127.0.0.1",
			"transit_cdn_host":"cdn.example.com",
			"transit_cdn_port":443,
			"transit_alpn":["http/1.1"]
		}`,
	}
	targetCDN, needProbe, ok := buildHopProbeTarget(noneCDNNode, topology.TransitFamilyIPv6)
	require.True(t, ok)
	require.True(t, needProbe)
	assert.Empty(t, targetCDN.IP)
	assert.Equal(t, "cdn.example.com", targetCDN.Host)
	assert.Equal(t, topology.TransitFamilyIPv6, targetCDN.TargetFamily)
	assert.Equal(t, 443, targetCDN.Port)
	assert.Equal(t, "origin.example.com", targetCDN.SNI)

	req := buildTransitProbeRequest(targetCDN, 3)
	assert.Equal(t, "cdn.example.com", req.TargetHost)
	assert.Equal(t, "ipv6", req.TargetFamily)
	assert.Equal(t, []string{"http/1.1"}, req.ALPN)

	wgTarget, needProbe, ok := buildHopProbeTarget(noneCDNNode, topology.TransitFamilyWG0)
	require.True(t, ok)
	require.True(t, needProbe)
	assert.Equal(t, "10.250.0.41", wgTarget.IP)
	assert.Equal(t, proto.TransitProbeModeTCP, wgTarget.Mode)
}

func TestUpdateNodeConfigPropagatesFlexibleTransitToUpstreamPeers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	sbEntry := &store.Node{
		Name:                 "sb-entry",
		AgentAddr:            "10.250.0.10:9223",
		CoreType:             core.CoreTypeSingbox,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"vl-in","protocol":"vless","port":443,"transport":"vision","security_mode":"reality","reality_sni":"sni.example.com","reality_dest":"cover.example.com:443"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.10",
		PublicDomain:         "sb.example.com",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "sni.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportVision,
		TransitTransport:     topology.TransitTransportVision,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, sbEntry))

	xrayEntry := &store.Node{
		Name:                 "xray-entry",
		AgentAddr:            "10.250.0.11:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.11",
		PublicDomain:         "xentry.example.com",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "sni.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayEntry))

	exitNode := &store.Node{
		Name:                 "xray-exit",
		AgentAddr:            "10.250.0.12:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"transit_transport":"vision"}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.12",
		PublicDomain:         "exit.example.com",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "sni.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportVision,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	chainSB := &store.Chain{
		Name:             "sb-to-exit",
		Enabled:          true,
		EgressMode:       topology.ChainModeDirect,
		ClientInboundTag: "vl-in",
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &sbEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainSB))

	chainXray := &store.Chain{
		Name:       "xray-to-exit",
		Enabled:    true,
		EgressMode: topology.ChainModeDirect,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &xrayEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainXray))

	sbAgent := &fakeCoreAgentClient{coreType: core.CoreTypeSingbox, running: true, validateValid: true}
	xrayAgent := &fakeCoreAgentClient{coreType: core.CoreTypeXray, running: true, validateValid: true}
	exitAgent := &fakeCoreAgentClient{coreType: core.CoreTypeXray, running: true, validateValid: true}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: &mapAgentFactory{clients: map[int64]AgentClient{
			sbEntry.ID:   sbAgent,
			xrayEntry.ID: xrayAgent,
			exitNode.ID:  exitAgent,
		}},
	})
	require.NoError(t, err)

	// Switch exitNode transit to gRPC + TLS via UpdateNodeConfig(apply=true).
	updatedCore := json.RawMessage(`{
		"transit_transport":"grpc",
		"transit_grpc_service_name":"FlexSvc",
		"transit_security_mode":"tls",
		"transit_sni":"tr.exit.example.com",
		"transit_alpn":["h2"],
		"transit_tls_cert_file":"/etc/ssl/tr.pem",
		"transit_tls_key_file":"/etc/ssl/tr.key"
	}`)
	applyRes, err := syncer.UpdateNodeConfig(ctx, exitNode.ID, NodeConfigCandidate{
		CoreConfig: &updatedCore,
		Apply:      true,
	})
	require.NoError(t, err)
	assert.True(t, applyRes.Applied)
	assert.Empty(t, applyRes.ApplyError)

	// Both upstream peers (sing-box and xray) must have been pushed updated outbounds.
	assert.NotEmpty(t, sbAgent.applyCoreCalls)
	assert.Contains(t, sbAgent.config, `"service_name": "FlexSvc"`)
	assert.Contains(t, sbAgent.config, `"server_name": "tr.exit.example.com"`)

	assert.NotEmpty(t, xrayAgent.applyCoreCalls)
	assert.Contains(t, xrayAgent.config, `"serviceName":"FlexSvc"`)
	assert.Contains(t, xrayAgent.config, `"serverName":"tr.exit.example.com"`)
}
