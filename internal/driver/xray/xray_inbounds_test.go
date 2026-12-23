package xray_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayClientInboundsNormalizationAndValidation(t *testing.T) {
	drv := driverxray.NewXrayDriver()

	// Empty client_inbounds normalizes to nil (omitted for zero drift).
	normEmpty, err := drv.NormalizeCoreConfig(`{"client_inbounds":[]}`)
	require.NoError(t, err)
	assert.NotContains(t, normEmpty, "client_inbounds")

	// Valid multi-inbound config with TLS cert inheritance, REALITY, loopback none, and per-inbound xhttp_download.
	validRaw := `{
		"security_mode": "tls",
		"tls_cert_file": "/etc/ssl/certs/primary.pem",
		"tls_key_file": "/etc/ssl/private/primary.key",
		"tls_sni": "primary.example.com",
		"client_inbounds": [
			{
				"tag": "vision-2443",
				"label": "Vision REALITY",
				"port": 2443,
				"transport": "vision",
				"security_mode": "reality",
				"reality_mode": "external",
				"reality_sni": "Vision.Example.COM",
				"reality_dest": "Vision.Example.COM:443"
			},
			{
				"tag": "ws-inherit-tls",
				"port": 2053,
				"transport": "ws",
				"security_mode": "tls",
				"tls_sni": "WS.Example.COM",
				"cdn_host": "CDN.Example.COM",
				"cdn_port": 443,
				"ws_path": "/ws"
			},
			{
				"tag": "loop-plain",
				"port": 8080,
				"transport": "xhttp",
				"security_mode": "none",
				"xhttp_download": {
					"enabled": true,
					"target_mode": "explicit",
					"address": "dl.example.com",
					"port": 443,
					"security": "tls"
				}
			}
		]
	}`
	norm, err := drv.NormalizeCoreConfig(validRaw)
	require.NoError(t, err)
	var cfg core.XrayCoreConfig
	require.NoError(t, json.Unmarshal([]byte(norm), &cfg))
	require.Len(t, cfg.ClientInbounds, 3)
	assert.Equal(t, "vision.example.com", cfg.ClientInbounds[0].RealitySNI)
	assert.Equal(t, "ws.example.com", cfg.ClientInbounds[1].TLSSNI)
	assert.Equal(t, "cdn.example.com", cfg.ClientInbounds[1].CDNHost)
	assert.Equal(t, topology.DefaultNoneListenAddr, cfg.ClientInbounds[2].NoneListenAddr)

	// Invalid cases fail closed.
	invalidCases := []struct {
		name string
		raw  string
	}{
		{"reserved tag transit*", `{"client_inbounds":[{"tag":"transit1","port":2443,"transport":"vision"}]}`},
		{"double dash tag", `{"client_inbounds":[{"tag":"a--b","port":2443,"transport":"vision"}]}`},
		{"duplicate tags", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision"},{"tag":"v1","port":2444,"transport":"vision"}]}`},
		{"duplicate port even when disabled", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision"},{"tag":"v2","enabled":false,"port":2443,"transport":"xhttp"}]}`},
		{"api port 10085", `{"client_inbounds":[{"tag":"v1","port":10085,"transport":"vision"}]}`},
		{"transit port collision", `{"transit_port":8444,"client_inbounds":[{"tag":"v1","port":8444,"transport":"vision"}]}`},
		{"primary port collision", `{"client_inbounds":[{"tag":"v1","port":443,"transport":"vision"}]}`},
		{"primary cover_tls_port collision", `{"cover_tls_port":9443,"client_inbounds":[{"tag":"v1","port":9443,"transport":"vision"}]}`},
		{"named cover_tls_port == api_port", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision","cover_tls_port":10085}]}`},
		{"named cover_tls_port == other inbound port", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision","cover_tls_port":2444},{"tag":"v2","port":2444,"transport":"xhttp"}]}`},
		{"vision + none", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision","security_mode":"none"}]}`},
		{"behind_sni_mux + none", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"xhttp","security_mode":"none","behind_sni_mux":true}]}`},
		{"behind_sni_mux + port 443", `{"direct_port":8443,"exit_sni_mux":true,"client_inbounds":[{"tag":"v1","port":443,"transport":"xhttp","behind_sni_mux":true}]}`},
		{"xhttp_download on vision", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"vision","xhttp_download":{"enabled":true,"address":"dl.example.com","port":443,"security":"tls"}}]}`},
		{"tls missing certs without top-level certs", `{"client_inbounds":[{"tag":"v1","port":2443,"transport":"ws","security_mode":"tls"}]}`},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, normErr := drv.NormalizeCoreConfig(tc.raw)
			require.Error(t, normErr)
		})
	}

	// Exceeding MaxClientInboundsPerNode (16) fails closed.
	var items []string
	for i := 0; i < topology.MaxClientInboundsPerNode+1; i++ {
		items = append(items, fmt.Sprintf(`{"tag":"inb-%d","port":%d,"transport":"xhttp"}`, i, 3000+i))
	}
	_, err = drv.NormalizeCoreConfig(`{"client_inbounds":[` + strings.Join(items, ",") + `]}`)
	require.Error(t, err)
}

func TestXrayClientInboundDescriptorsAndGraphResolution(t *testing.T) {
	reg := driver.DefaultRegistry()
	ha1 := topology.NodeConfig{ID: 1, Name: "ha-1", CoreType: core.CoreTypeHAProxy, PublicIPv4: "198.51.100.1", WGIP: "10.250.0.1", Enabled: true}
	ha2 := topology.NodeConfig{ID: 2, Name: "ha-2", CoreType: core.CoreTypeHAProxy, PublicIPv4: "198.51.100.2", WGIP: "10.250.0.2", Enabled: true}
	xr := topology.NodeConfig{
		ID:         3,
		Name:       "xray-multi",
		CoreType:   core.CoreTypeXray,
		PublicIPv4: "198.51.100.3",
		WGIP:       "10.250.0.3",
		RealitySNI: "primary.example.com",
		CoreConfigJSON: `{
			"client_transport": "xhttp",
			"client_inbounds": [
				{"tag": "vision-2443", "label": "Vision", "port": 2443, "transport": "vision", "security_mode": "reality", "reality_mode": "external", "reality_sni": "vision.example.com", "reality_dest": "vision.example.com:443"},
				{"tag": "muxed-8445", "port": 8445, "transport": "xhttp", "security_mode": "reality", "behind_sni_mux": true, "reality_sni": "mux.example.com"},
				{"tag": "disabled-inb", "enabled": false, "port": 2445, "transport": "vision"}
			]
		}`,
		Enabled: true,
	}

	inbounds, err := core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(xr))
	require.NoError(t, err)
	require.Len(t, inbounds, 4)
	assert.True(t, inbounds[0].IsDefault)
	assert.Equal(t, 443, inbounds[0].ListenPort)
	assert.Equal(t, "vision-2443", inbounds[1].Tag)
	assert.Equal(t, 2443, inbounds[1].ListenPort)
	assert.True(t, inbounds[1].SupportsL4Passthrough)
	assert.Equal(t, "client-in-vision-2443", inbounds[1].WireTagPrefix)
	assert.False(t, inbounds[2].SupportsL4Passthrough)
	assert.Equal(t, core.ListenScopeLoopback, inbounds[2].ListenScope)
	assert.False(t, inbounds[3].Enabled)

	// HAProxy -> HAProxy -> Xray(vision-2443) sets ha1->ha2 TargetPort=8443 and ha2->xray TargetPort=2443.
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha1, ha2, xr},
		Chains: []topology.ChainConfig{
			{
				ID:               100,
				Name:             "double-ha-vision",
				EntryPort:        8443,
				ClientInboundTag: "vision-2443",
				EgressMode:       topology.ChainModeDirect,
				Enabled:          true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0},
				},
			},
		},
	}
	g, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)
	require.Len(t, g.HAProxyEdgesByNodeID[1], 1)
	assert.Equal(t, 8443, g.HAProxyEdgesByNodeID[1][0].TargetPort)
	assert.Equal(t, "vision.example.com", g.HAProxyEdgesByNodeID[1][0].DownstreamSNI)
	require.Len(t, g.HAProxyEdgesByNodeID[2], 1)
	assert.Equal(t, 2443, g.HAProxyEdgesByNodeID[2][0].TargetPort)
	assert.Equal(t, "vision.example.com", g.HAProxyEdgesByNodeID[2][0].DownstreamSNI)

	// HAProxy -> muxed named inbound rejected.
	stateBadMux := state
	stateBadMux.Chains = []topology.ChainConfig{
		{
			ID: 101, Name: "ha-mux", ClientInboundTag: "muxed-8445", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0},
			},
		},
	}
	_, err = core.CompileCluster(reg, stateBadMux, false)
	require.Error(t, err)

	// Disabled named inbound rejected.
	stateDisabled := state
	stateDisabled.Chains = []topology.ChainConfig{
		{
			ID: 102, Name: "disabled-target", ClientInboundTag: "disabled-inb", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3}},
		},
	}
	_, err = core.CompileCluster(reg, stateDisabled, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled client_inbound_tag")
}

func TestXrayTemplateMergeBlocksReservedTagAndPortCollision(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	baseNode := topology.NodeConfig{
		ID:                1,
		Name:              "tmpl-multi",
		PublicIPv4:        "198.51.100.55",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "tmpl.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreType:          core.CoreTypeXray,
		ConfigMode:        core.ConfigModeTemplate,
		CoreConfigJSON: `{
			"client_inbounds": [
				{"tag": "vision-2443", "port": 2443, "transport": "vision", "security_mode": "reality", "reality_mode": "external", "reality_sni": "v.example.com", "reality_dest": "v.example.com:443"}
			]
		}`,
		Enabled: true,
	}
	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "alice@example.com", ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
	}
	chains := []topology.ChainConfig{
		{ID: 1, Name: "c1", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}},
	}

	// 1. Reserved client-in-* tag in template fails closed.
	n1 := baseNode
	n1.ConfigTemplate = `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door", "settings": {"address": "127.0.0.1"}},
			{"tag": "client-in-hijack", "listen": "127.0.0.1", "port": 9999, "protocol": "vless", "settings": {"clients": [], "decryption": "none"}}
		]
	}`
	_, err = drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{n1}, Chains: chains, Bindings: bindings},
		NodeName: n1.Name,
	})
	require.ErrorIs(t, err, core.ErrInvalidTemplate)

	// 2. Wildcard template inbound colliding on port 2443 with managed named inbound fails closed.
	n2 := baseNode
	n2.ConfigTemplate = `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door", "settings": {"address": "127.0.0.1"}},
			{"tag": "custom-vless", "listen": "0.0.0.0", "port": 2443, "protocol": "vless", "settings": {"clients": [], "decryption": "none"}, "streamSettings": {"network": "tcp", "security": "tls"}}
		]
	}`
	_, err = drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{n2}, Chains: chains, Bindings: bindings},
		NodeName: n2.Name,
	})
	require.ErrorIs(t, err, core.ErrInvalidTemplate)
	assert.Contains(t, err.Error(), "collide on port 2443")

	// 3. Non-loopback socks/http/dokodemo-door template inbound fails closed even on unused port.
	n3 := baseNode
	n3.ConfigTemplate = `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door", "settings": {"address": "127.0.0.1"}},
			{"tag": "custom-socks", "listen": "0.0.0.0", "port": 1080, "protocol": "socks", "settings": {"udp": false}}
		]
	}`
	_, err = drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{n3}, Chains: chains, Bindings: bindings},
		NodeName: n3.Name,
	})
	require.ErrorIs(t, err, core.ErrInvalidTemplate)
	assert.Contains(t, err.Error(), "loopback")
}

func TestNormalizeCoreConfigRejectsInvalidXPaddingAndUnboundExternalReality(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	_, err := drv.NormalizeCoreConfig(`{
		"reality_mode": "self_steal",
		"cover_tls_port": 9443,
		"client_inbounds": [{
			"tag": "bad-pad",
			"port": 2443,
			"transport": "xhttp",
			"x_padding_bytes": "not-a-range"
		}]
	}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "x_padding_bytes")

	_, err = drv.NormalizeCoreConfig(`{
		"reality_mode": "self_steal",
		"cover_tls_port": 9443,
		"client_inbounds": [{
			"tag": "ext-no-dest",
			"port": 2443,
			"transport": "vision",
			"security_mode": "reality",
			"reality_mode": "external"
		}]
	}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reality_mode=external")
}

func TestCompileClusterRejectsHAProxyL4PrimaryPortCollisionWithNamedInbound(t *testing.T) {
	reg := driver.DefaultRegistry()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	haNode := topology.NodeConfig{
		ID:         1,
		Name:       "ha-edge",
		CoreType:   core.CoreTypeHAProxy,
		PublicIPv4: "198.51.100.1",
		WGIP:       "10.250.0.1",
		Enabled:    true,
	}
	xrNode := topology.NodeConfig{
		ID:                2,
		Name:              "xr-term",
		CoreType:          core.CoreTypeXray,
		PublicIPv4:        "198.51.100.2",
		WGIP:              "10.250.0.2",
		RealitySNI:        "primary.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
		CoreConfigJSON: `{
			"client_transport": "xhttp",
			"client_inbounds": [{
				"tag": "vision-2443",
				"port": 2443,
				"transport": "vision",
				"reality_sni": "vision.example.com"
			}]
		}`,
	}

	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, xrNode},
		Chains: []topology.ChainConfig{{
			ID:         10,
			Name:       "ha-to-xr-collision",
			EntryPort:  2443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "11111111-1111-4111-8111-111111111112"},
			},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with named client_inbound")
}

func TestXrayDriverOptionalPrimaryInbound(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	// 1. Transit/exit-only node with primary_inbound_enabled: false and 0 named inbounds.
	exitOnly := topology.NodeConfig{
		ID:                2,
		Name:              "xray-exit-only",
		CoreType:          core.CoreTypeXray,
		PublicIPv4:        "198.51.100.20",
		WGIP:              "10.250.0.20",
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
		CoreConfigJSON: `{
			"primary_inbound_enabled": false,
			"security_mode": "tls",
			"transit_transport": "ws"
		}`,
	}
	ncExit := core.NodeContextFromNode(exitOnly)
	require.NoError(t, drv.ValidateNode(ncExit))
	inbs, err := drv.ClientInbounds(ncExit)
	require.NoError(t, err)
	assert.Empty(t, inbs)

	specs, err := drv.ManagedTLSSpecs(ncExit)
	require.NoError(t, err)
	assert.Empty(t, specs)

	// 2. Named inbound on port 443 succeeds when primary is disabled, and chains targeting "" fail closed.
	named443 := exitOnly
	named443.CoreConfigJSON = `{
		"primary_inbound_enabled": false,
		"client_inbounds": [{
			"tag": "ws-443",
			"port": 443,
			"transport": "ws",
			"security_mode": "tls",
			"tls_cert_source": "managed_acme",
			"tls_sni": "ws.example.com"
		}]
	}`
	ncNamed := core.NodeContextFromNode(named443)
	require.NoError(t, drv.ValidateNode(ncNamed))
	inbsNamed, err := drv.ClientInbounds(ncNamed)
	require.NoError(t, err)
	require.Len(t, inbsNamed, 1)
	assert.Equal(t, "ws-443", inbsNamed[0].Tag)
	assert.Equal(t, 443, inbsNamed[0].ListenPort)

	reg := driver.DefaultRegistry()
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{named443},
		Chains: []topology.ChainConfig{{
			ID:         1,
			Name:       "missing-primary",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2}},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client_inbound_tag")

	// 3. Multi-hop chain using xray-exit-only as hop 1 succeeds cleanly with 0 client inbounds.
	entryNode := topology.NodeConfig{
		ID:                1,
		Name:              "xray-entry",
		CoreType:          core.CoreTypeXray,
		PublicIPv4:        "198.51.100.10",
		WGIP:              "10.250.0.10",
		RealitySNI:        "entry.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entryNode, exitOnly},
		Chains: []topology.ChainConfig{{
			ID:         2,
			Name:       "entry-to-exit-only",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "11111111-1111-4111-8111-111111111112"},
			},
		}},
	}
	compiled, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)
	rendered, err := drv.Render(core.RenderContext{State: state, NodeName: exitOnly.Name, Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	assert.Contains(t, string(rendered.WireConfig), "transit-wg")
	assert.NotContains(t, string(rendered.WireConfig), `"client-in"`)
}
