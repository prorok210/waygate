package core_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestTransitInboundsDescriptorsAndGraphValidation(t *testing.T) {
	t.Parallel()

	reg := driver.DefaultRegistry()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	xrayExit := topology.NodeConfig{
		ID:                2,
		Name:              "xray-exit",
		CoreType:          core.CoreTypeXray,
		PublicIPv4:        "198.51.100.20",
		PublicIPv6:        "2001:db8::20",
		PublicDomain:      "exit.example.com",
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		TransitPort:       8444,
		TransitTransport:  topology.TransitTransportXHTTP,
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

	descs, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(xrayExit))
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
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[2].TLSCertSource)

	// HAProxy and none return empty slices.
	haDescs, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(topology.NodeConfig{ID: 9, Name: "ha", CoreType: core.CoreTypeHAProxy}))
	require.NoError(t, err)
	assert.Empty(t, haDescs)

	sbEntry := topology.NodeConfig{
		ID:                1,
		Name:              "sb-entry",
		CoreType:          core.CoreTypeSingbox,
		PublicIPv4:        "198.51.100.10",
		RealitySNI:        "sb.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}

	// Primary xhttp with compatible enabled named inbounds auto-selects by priority grpc -> ws -> vision.
	autoCompiled, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "auto-sb-ws", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			},
		}},
	}, false)
	require.NoError(t, err)
	require.Len(t, autoCompiled.Chains, 1)
	autoResolved, ok := autoCompiled.Chains[0].ResolvedTransitInbound(1)
	require.True(t, ok)
	assert.Equal(t, "sb-ws", autoResolved.Tag)
	assert.Empty(t, autoCompiled.Chains[0].Cfg.Hops[1].TransitInboundTag)

	// Primary xhttp with no compatible enabled transit inbounds fails closed.
	xrayExitOnlyXhttp := xrayExit
	xrayExitOnlyXhttp.ID = 3
	xrayExitOnlyXhttp.Name = "xray-exit-xhttp-only"
	xrayExitOnlyXhttp.CoreConfigJSON = `{"transit_transport":"xhttp","transit_port":8444}`
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExitOnlyXhttp},
		Chains: []topology.ChainConfig{{
			ID: 3, Name: "bad-sb-xhttp", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExitOnlyXhttp.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "33333333-3333-4333-8333-333333333333"},
			},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "vision, ws, or grpc")

	// Named vision inbound explicitly selected is preserved without auto-override.
	compiled, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit},
		Chains: []topology.ChainConfig{{
			ID: 2, Name: "ok-sb-vision", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "sb-vision", TransitUUID: "22222222-2222-4222-8222-222222222222"},
			},
		}},
	}, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 1)
	explicitResolved, ok := compiled.Chains[0].ResolvedTransitInbound(1)
	require.True(t, ok)
	assert.Equal(t, "sb-vision", explicitResolved.Tag)
}

func TestCompileClusterAutoTransitInboundPriorityAndFailClosed(t *testing.T) {
	t.Parallel()

	reg := driver.DefaultRegistry()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry", CoreType: core.CoreTypeSingbox, PublicIPv4: "198.51.100.10", WGIP: "10.250.0.10",
		RealitySNI: "sb.example.com", RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID, Enabled: true,
	}
	xrayEntry := topology.NodeConfig{
		ID: 2, Name: "xray-entry", CoreType: core.CoreTypeXray, PublicIPv4: "198.51.100.11", WGIP: "10.250.0.11",
		RealitySNI: "xe.example.com", RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID, Enabled: true,
	}
	makeExit := func(id int64, name, coreJSON, primaryTr string) topology.NodeConfig {
		return topology.NodeConfig{
			ID: id, Name: name, CoreType: core.CoreTypeXray, PublicIPv4: "198.51.100.20", WGIP: "10.250.0.20",
			PublicDomain: "exit.example.com", RealitySNI: "exit.example.com",
			RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
			TransitPort: 8444, TransitTransport: primaryTr, CoreConfigJSON: coreJSON, Enabled: true,
		}
	}

	cases := []struct {
		name      string
		prevNode  topology.NodeConfig
		exitNode  topology.NodeConfig
		family    string
		explicit  string
		wantTag   string
		wantErr   string
		wantIsDef bool
	}{
		{
			name:     "prefers grpc over ws and vision with lexical tag tie-break",
			prevNode: sbEntry,
			exitNode: makeExit(10, "xr-prio", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"z-vision","port":8445,"transport":"vision","security_mode":"reality"},
					{"tag":"a-ws","port":8446,"transport":"ws","security_mode":"reality"},
					{"tag":"grpc-b","port":8447,"transport":"grpc","security_mode":"reality"},
					{"tag":"grpc-a","port":8448,"transport":"grpc","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:  topology.TransitFamilyIPv4,
			wantTag: "grpc-a",
		},
		{
			name:     "skips disabled grpc and selects enabled ws over vision",
			prevNode: sbEntry,
			exitNode: makeExit(11, "xr-skip-disabled", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"off-grpc","port":8445,"transport":"grpc","security_mode":"reality","enabled":false},
					{"tag":"on-vision","port":8446,"transport":"vision","security_mode":"reality"},
					{"tag":"on-ws","port":8447,"transport":"ws","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:  topology.TransitFamilyIPv4,
			wantTag: "on-ws",
		},
		{
			name:     "uses primary when default is already compatible even if grpc exists",
			prevNode: sbEntry,
			exitNode: makeExit(12, "xr-primary-ok", `{
				"transit_transport":"vision","transit_port":8444,
				"transit_inbounds":[
					{"tag":"sb-grpc","port":8445,"transport":"grpc","security_mode":"reality"}
				]
			}`, topology.TransitTransportVision),
			family:    topology.TransitFamilyIPv4,
			wantTag:   "",
			wantIsDef: true,
		},
		{
			name:     "xray to xray keeps primary xhttp in auto mode",
			prevNode: xrayEntry,
			exitNode: makeExit(13, "xr-same-core", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"sb-grpc","port":8445,"transport":"grpc","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:    topology.TransitFamilyIPv4,
			wantTag:   "",
			wantIsDef: true,
		},
		{
			name:     "wg0 keeps primary without falling back to named transit",
			prevNode: sbEntry,
			exitNode: makeExit(14, "xr-wg0", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"sb-grpc","port":8445,"transport":"grpc","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:    topology.TransitFamilyWG0,
			wantTag:   "",
			wantIsDef: true,
		},
		{
			name:     "fails closed when all compatible named inbounds are disabled",
			prevNode: sbEntry,
			exitNode: makeExit(15, "xr-all-disabled", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"off-grpc","port":8445,"transport":"grpc","security_mode":"reality","enabled":false},
					{"tag":"alt-xhttp","port":8446,"transport":"xhttp","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:  topology.TransitFamilyIPv4,
			wantErr: "vision, ws, or grpc",
		},
		{
			name:     "explicit incompatible named tag is not overridden by auto mode",
			prevNode: sbEntry,
			exitNode: makeExit(16, "xr-explicit-bad", `{
				"transit_transport":"xhttp","transit_port":8444,
				"transit_inbounds":[
					{"tag":"alt-xhttp","port":8445,"transport":"xhttp","security_mode":"reality"},
					{"tag":"sb-grpc","port":8446,"transport":"grpc","security_mode":"reality"}
				]
			}`, topology.TransitTransportXHTTP),
			family:   topology.TransitFamilyIPv4,
			explicit: "alt-xhttp",
			wantErr:  "alt-xhttp",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			compiled, err := core.CompileCluster(reg, topology.ClusterState{
				Nodes: []topology.NodeConfig{tc.prevNode, tc.exitNode},
				Chains: []topology.ChainConfig{{
					ID: 1, Name: "c-auto", EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: tc.prevNode.ID},
						{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: tc.exitNode.ID, TransitFamily: tc.family, TransitInboundTag: tc.explicit, TransitUUID: "44444444-4444-4444-8444-444444444444"},
					},
				}},
			}, false)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, compiled.Chains, 1)
			resolved, ok := compiled.Chains[0].ResolvedTransitInbound(1)
			require.True(t, ok)
			assert.Equal(t, tc.wantTag, resolved.Tag)
			assert.Equal(t, tc.wantIsDef, resolved.IsDefault)
		})
	}
}

func TestSingboxNamedTransitManagedACMERender(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbExit := topology.NodeConfig{
		ID:                2,
		Name:              "sb-exit",
		CoreType:          core.CoreTypeSingbox,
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
	xrayEntry := topology.NodeConfig{
		ID:                1,
		Name:              "xray-entry",
		CoreType:          core.CoreTypeXray,
		PublicIPv4:        "198.51.100.29",
		RealitySNI:        "x.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}

	drv := driversingbox.NewSingboxDriver()
	rendered, err := drv.Render(core.RenderContext{
		NodeName: sbExit.Name,
		Registry: driver.DefaultRegistry(),
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{xrayEntry, sbExit},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "x-to-sb-ws", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: xrayEntry.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: sbExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitInboundTag: "tls-ws", TransitUUID: "33333333-3333-4333-8333-333333333333"},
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

	drv := driverxray.NewXrayDriver()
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

	drv := driversingbox.NewSingboxDriver()
	node := topology.NodeConfig{
		ID:           51,
		Name:         "sb-cdn-sni",
		CoreType:     core.CoreTypeSingbox,
		PublicIPv4:   "198.51.100.51",
		RealityMode:  topology.RealityModeSelfSteal,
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

	descs, err := drv.TransitInbounds(core.NodeContextFromNode(node))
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
	err = drv.ValidateNode(core.NodeContextFromNode(badNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Template mode experimental API ports must not collide with named sing-box transit inbounds.
	tmplNode := node
	tmplNode.ConfigMode = core.ConfigModeTemplate
	tmplNode.CoreConfigJSON = `{
		"transit_port": 8444,
		"transit_inbounds": [
			{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality","cover_tls_port":9455}
		]
	}`
	tmplNode.ConfigTemplate = `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:8445","stats":{"enabled":true}}}}`
	err = drv.ValidateNode(core.NodeContextFromNode(tmplNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "8445")

	tmplNode.ConfigTemplate = `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:9455"}}}`
	err = drv.ValidateNode(core.NodeContextFromNode(tmplNode))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "9455")
}

func TestXrayCoreConfigFromNodePostMergeTransitPortConflicts(t *testing.T) {
	t.Parallel()

	// Legacy TransitPort on NodeConfig colliding with named transit_inbound when JSON omits transit_port.
	_, err := driverxray.CoreConfigFromNode(topology.NodeConfig{
		Name:           "legacy-tr-col",
		CoreType:       core.CoreTypeXray,
		TransitPort:    8445,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-vision","port":8445,"transport":"vision"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_port")

	// Legacy CoverTLSPort on NodeConfig colliding with named TLS transit_inbound when JSON omits cover_tls_port.
	_, err = driverxray.CoreConfigFromNode(topology.NodeConfig{
		Name:           "legacy-cover-col",
		CoreType:       core.CoreTypeXray,
		CoverTLSPort:   9448,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-ws","port":9448,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ws.example.com"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cover_tls_port")

	// Legacy ExitSNIMux + DirectPort colliding with named transit_inbound.
	_, err = driverxray.CoreConfigFromNode(topology.NodeConfig{
		Name:           "legacy-direct-col",
		CoreType:       core.CoreTypeXray,
		ExitSNIMux:     true,
		DirectPort:     8447,
		CoreConfigJSON: `{"transit_inbounds":[{"tag":"sb-grpc","port":8447,"transport":"grpc"}]}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "primary client")

	// Chain entry_port colliding with a configured enabled named transit_inbound fails graph validation.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entryNode := topology.NodeConfig{
		ID:                71,
		Name:              "xray-entry-port-col",
		CoreType:          core.CoreTypeXray,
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
	_, err = core.CompileCluster(driver.DefaultRegistry(), topology.ClusterState{
		Nodes: []topology.NodeConfig{entryNode},
		Chains: []topology.ChainConfig{{
			ID: 71, Name: "c-entry-col", EntryPort: 8445, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entryNode.ID}},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transit_inbound")
}
