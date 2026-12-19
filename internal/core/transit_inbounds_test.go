package core

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"
)

func TestTransitInboundsDescriptorsAndGraphValidation(t *testing.T) {
	t.Parallel()

	reg := DefaultRegistry()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	xrayExit := xray.NodeConfig{
		ID:                2,
		Name:              "xray-exit",
		CoreType:          CoreTypeXray,
		PublicIPv4:        "198.51.100.20",
		PublicIPv6:        "2001:db8::20",
		PublicDomain:      "exit.example.com",
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		TransitPort:       8444,
		TransitTransport:  xray.TransitTransportXHTTP,
		CoreConfigJSON: `{
			"transit_transport":"xhttp",
			"transit_port":8444,
			"transit_inbounds":[
				{"tag":"sb-vision","label":"Vision","port":8445,"transport":"vision","security_mode":"reality"},
				{"tag":"sb-ws","label":"WS TLS","port":8446,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ws-tr.example.com"}
			]
		}`,
		Enabled: true,
	}

	descs, err := ResolveNodeTransitInbounds(reg, NodeContextFromNode(xrayExit))
	require.NoError(t, err)
	require.Len(t, descs, 3)
	assert.True(t, descs[0].IsDefault)
	assert.Empty(t, descs[0].Tag)
	assert.Equal(t, 8444, descs[0].ListenPort)
	assert.Equal(t, "xhttp", descs[0].Transport)
	assert.Equal(t, "sb-vision", descs[1].Tag)
	assert.Equal(t, "transit-sb-vision", descs[1].WireTagPrefix)
	assert.Equal(t, 8445, descs[1].ListenPort)
	assert.Equal(t, "sb-ws", descs[2].Tag)
	assert.Equal(t, xray.TLSCertSourceManagedACME, descs[2].TLSCertSource)

	// HAProxy and none return empty slices.
	haDescs, err := ResolveNodeTransitInbounds(reg, NodeContextFromNode(xray.NodeConfig{ID: 9, Name: "ha", CoreType: CoreTypeHAProxy}))
	require.NoError(t, err)
	assert.Empty(t, haDescs)

	sbEntry := xray.NodeConfig{
		ID:                1,
		Name:              "sb-entry",
		CoreType:          CoreTypeSingbox,
		PublicIPv4:        "198.51.100.10",
		RealitySNI:        "sb.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}

	// Primary xhttp rejected from sing-box.
	_, err = ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{sbEntry, xrayExit},
		Chains: []xray.ChainConfig{{
			ID: 1, Name: "bad-sb-xhttp", EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{
				{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: sbEntry.ID},
				{HopOrder: 1, Kind: xray.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "vision, ws, or grpc")

	// Named vision inbound accepted from sing-box.
	graph, err := ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{sbEntry, xrayExit},
		Chains: []xray.ChainConfig{{
			ID: 2, Name: "ok-sb-vision", EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{
				{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: sbEntry.ID},
				{HopOrder: 1, Kind: xray.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "sb-vision", TransitUUID: "22222222-2222-4222-8222-222222222222"},
			},
		}},
	})
	require.NoError(t, err)
	require.Len(t, graph.Chains, 1)
	require.NotNil(t, graph.Chains[0].Hops[1].ResolvedTransitInbound)
	assert.Equal(t, "sb-vision", graph.Chains[0].Hops[1].ResolvedTransitInbound.Tag)
}

func TestSingboxNamedTransitManagedACMERender(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbExit := xray.NodeConfig{
		ID:                2,
		Name:              "sb-exit",
		CoreType:          CoreTypeSingbox,
		PublicIPv4:        "198.51.100.30",
		PublicDomain:      "sb-exit.example.com",
		RealitySNI:        "sb-exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		TLSCertsDir:       "/var/lib/waygate/tls",
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "vision",
			"transit_inbounds": [
				{"tag":"tls-ws","port":8445,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ws-sb.example.com","ws_path":"/t-ws","ws_host":"ws-sb.example.com"}
			]
		}`,
		Enabled: true,
	}
	xrayEntry := xray.NodeConfig{
		ID:                1,
		Name:              "xray-entry",
		CoreType:          CoreTypeXray,
		PublicIPv4:        "198.51.100.29",
		RealitySNI:        "x.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}

	drv := NewSingboxDriver()
	rendered, err := drv.Render(RenderContext{
		NodeName: sbExit.Name,
		State: xray.ClusterState{
			Nodes: []xray.NodeConfig{xrayEntry, sbExit},
			Chains: []xray.ChainConfig{{
				ID: 1, Name: "x-to-sb-ws", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: xrayEntry.ID},
					{HopOrder: 1, Kind: xray.ChainHopKindNode, NodeID: sbExit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "tls-ws", TransitUUID: "33333333-3333-4333-8333-333333333333"},
				},
			}},
		},
	})
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(rendered.WireConfig, &doc))
	inbs, ok := doc["inbounds"].([]any)
	require.True(t, ok)
	require.Len(t, inbs, 1)
	inb, ok := inbs[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "transit-tls-ws-v4", inb["tag"])
	portVal, ok := inb["listen_port"].(float64)
	require.True(t, ok)
	assert.InDelta(t, 8445, portVal, 0.001)
	tls, ok := inb["tls"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, tls["enabled"])
	assert.Contains(t, tls["certificate_path"], "ws-sb.example.com")
	tr, ok := inb["transport"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "ws", tr["type"])
	assert.Equal(t, "/t-ws", tr["path"])
}

func TestXrayTransitInboundsDriverPortConflicts(t *testing.T) {
	t.Parallel()

	drv := NewXrayDriver()
	_, err := drv.NormalizeCoreConfig(`{"transit_port":8444,"transit_inbounds":[{"tag":"dup","port":8444,"transport":"vision"}]}`)
	require.Error(t, err)

	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[{"tag":"c-in","port":8445,"transport":"vision"}],"transit_inbounds":[{"tag":"t-in","port":8445,"transport":"vision"}]}`)
	require.Error(t, err)

	_, err = drv.NormalizeCoreConfig(`{"transit_inbounds":[{"tag":"api-hit","port":10085,"transport":"vision"}]}`)
	require.Error(t, err)

	// Non-REALITY (TLS / none) transit inbound must still fail when colliding with primary or client cover_tls_port.
	_, err = drv.NormalizeCoreConfig(`{
		"cover_tls_port": 9443,
		"transit_inbounds": [{"tag":"tls-hit-cover","port":9443,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"tr.example.com"}]
	}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	_, err = drv.NormalizeCoreConfig(`{
		"client_inbounds": [{"tag":"c-real","port":2443,"transport":"vision","security_mode":"reality","cover_tls_port":9447}],
		"transit_inbounds": [{"tag":"none-hit-cover","port":9447,"transport":"ws","security_mode":"none"}]
	}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Underlying xray validation errors remain wrapped via %w.
	_, err = drv.NormalizeCoreConfig(`{"transit_inbounds":[{"tag":"bad-sni","port":8445,"transport":"ws","security_mode":"tls","tls_sni":"bad host!"}]}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_inbound")
	require.Error(t, errors.Unwrap(err))
}

func TestSingboxTransitInboundsCDNSNIFallbackAndNodeCoverPortCollision(t *testing.T) {
	t.Parallel()

	drv := NewSingboxDriver()
	node := xray.NodeConfig{
		ID:           51,
		Name:         "sb-cdn-sni",
		CoreType:     CoreTypeSingbox,
		PublicIPv4:   "198.51.100.51",
		RealityMode:  xray.RealityModeSelfSteal,
		RealitySNI:   "reality.example.com",
		CoverTLSPort: 9443,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_inbounds": [
				{"tag":"cdn-dom","port":8445,"transport":"ws","security_mode":"none","cdn_host":"edge-cdn.example.com","cdn_port":443},
				{"tag":"cdn-ip","port":8446,"transport":"ws","security_mode":"none","cdn_host":"203.0.113.55","cdn_port":443}
			]
		}`,
		Enabled: true,
	}

	descs, err := drv.TransitInbounds(NodeContextFromNode(node))
	require.NoError(t, err)
	require.Len(t, descs, 3)
	assert.Equal(t, "edge-cdn.example.com", descs[1].SNI)
	assert.Empty(t, descs[2].SNI)

	// Colliding with node cover_tls_port fails ValidateNode fail-closed.
	badNode := node
	badNode.CoreConfigJSON = `{
		"transit_port": 8444,
		"transit_inbounds": [
			{"tag":"hit-node-cover","port":9443,"transport":"ws","security_mode":"none"}
		]
	}`
	err = drv.ValidateNode(NodeContextFromNode(badNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Template mode experimental API ports must not collide with named sing-box transit inbounds.
	tmplNode := node
	tmplNode.ConfigMode = ConfigModeTemplate
	tmplNode.CoreConfigJSON = `{
		"transit_port": 8444,
		"transit_inbounds": [
			{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality","cover_tls_port":9455}
		]
	}`
	tmplNode.ConfigTemplate = `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:8445","stats":{"enabled":true}}}}`
	err = drv.ValidateNode(NodeContextFromNode(tmplNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "8445")

	tmplNode.ConfigTemplate = `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:9455"}}}`
	err = drv.ValidateNode(NodeContextFromNode(tmplNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "9455")
}

func TestXrayCoreConfigFromNodePostMergeTransitPortConflicts(t *testing.T) {
	t.Parallel()

	// Legacy TransitPort on NodeConfig colliding with named transit_inbound when JSON omits transit_port.
	_, err := XrayCoreConfigFromNode(xray.NodeConfig{
		Name:           "legacy-tr-col",
		CoreType:       CoreTypeXray,
		TransitPort:    8445,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-vision","port":8445,"transport":"vision"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_port")

	// Legacy CoverTLSPort on NodeConfig colliding with named TLS transit_inbound when JSON omits cover_tls_port.
	_, err = XrayCoreConfigFromNode(xray.NodeConfig{
		Name:           "legacy-cover-col",
		CoreType:       CoreTypeXray,
		CoverTLSPort:   9448,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-ws","port":9448,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ws.example.com"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Legacy ExitSNIMux + DirectPort colliding with named transit_inbound.
	_, err = XrayCoreConfigFromNode(xray.NodeConfig{
		Name:           "legacy-direct-col",
		CoreType:       CoreTypeXray,
		ExitSNIMux:     true,
		DirectPort:     8447,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-grpc","port":8447,"transport":"grpc"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "primary client")

	// Chain entry_port colliding with a configured enabled named transit_inbound fails graph validation.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entryNode := xray.NodeConfig{
		ID:                71,
		Name:              "xray-entry-port-col",
		CoreType:          CoreTypeXray,
		PublicIPv4:        "198.51.100.71",
		RealitySNI:        "entry.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_inbounds": [{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality"}]
		}`,
		Enabled: true,
	}
	_, err = ResolveChainGraph(DefaultRegistry(), xray.ClusterState{
		Nodes: []xray.NodeConfig{entryNode},
		Chains: []xray.ChainConfig{{
			ID: 71, Name: "c-entry-col", EntryPort: 8445, EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{{HopOrder: 0, Kind: xray.ChainHopKindNode, NodeID: entryNode.ID}},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_inbound")
}
