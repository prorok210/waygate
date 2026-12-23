package haproxy_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	"github.com/prorok210/waygate/internal/topology"
)

func TestHAProxyDriverPureL4AndAutoSNIRouting(t *testing.T) {
	drv := driverhaproxy.New()
	ha := testHAProxyNode("ha-ru", "2001:db8::10", "10.250.0.1", "")
	xr1 := testXrayNode(t, 2, "xr-nl-1", "198.51.100.20", "2001:db8::20", "10.250.0.2")
	xr2 := testXrayNode(t, 3, "xr-de-2", "203.0.113.30", "2001:db8::30", "10.250.0.3")

	// 1. Single chain + default "auto" -> pure L4 without tcp-request inspect-delay.
	singleState := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr1},
		Chains: []topology.ChainConfig{{
			ID: 10, Name: "ru-nl", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha.ID},
				{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyWG0},
			},
		}},
	}
	resSingle, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(), State: singleState, NodeName: ha.Name})
	require.NoError(t, err)
	assert.Equal(t, core.FormatHAProxy, resSingle.Format)
	assert.Equal(t, resSingle.FullHash, resSingle.StructuralHash)
	cfgSingle := string(resSingle.WireConfig)
	assert.Contains(t, cfgSingle, "maxconn 4096")
	assert.Contains(t, cfgSingle, "bind 0.0.0.0:443")
	assert.Contains(t, cfgSingle, "bind :::443 v6only")
	assert.Contains(t, cfgSingle, "default_backend bk_chain_10")
	assert.NotContains(t, cfgSingle, "tcp-request inspect-delay")
	assert.Contains(t, cfgSingle, "server srv_xr-nl-1_c10 10.250.0.2:443")

	// 2. Single chain + sni_routing_mode="always" -> emits SNI inspection.
	haAlways := ha
	haAlways.CoreConfigJSON = `{"sni_routing_mode":"always"}`
	resAlways, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{haAlways, xr1}, Chains: singleState.Chains},
		NodeName: haAlways.Name,
	})
	require.NoError(t, err)
	cfgAlways := string(resAlways.WireConfig)
	assert.Contains(t, cfgAlways, "tcp-request inspect-delay 5s")
	assert.Contains(t, cfgAlways, "tcp-request content accept if { req_ssl_hello_type 1 }")
	assert.Contains(t, cfgAlways, "use_backend bk_chain_10 if { req.ssl_sni -i xr-nl-1.example.com }")

	// 3. Multiple chains sharing (ha, port 443) + IPv6/IPv4/wg0 backends + separate port 8443.
	multiState := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr1, xr2},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "c-v4", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
			{
				ID: 2, Name: "c-v6", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xr2.ID, TransitFamily: topology.TransitFamilyIPv6},
				},
			},
			{
				ID: 3, Name: "c-8443", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyWG0},
				},
			},
		},
	}
	resMulti, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(), State: multiState, NodeName: ha.Name})
	require.NoError(t, err)
	cfgMulti := string(resMulti.WireConfig)
	assert.Contains(t, cfgMulti, "frontend ft_port_443")
	assert.Contains(t, cfgMulti, "frontend ft_port_8443")
	assert.Contains(t, cfgMulti, "use_backend bk_chain_1 if { req.ssl_sni -i xr-nl-1.example.com }")
	assert.Contains(t, cfgMulti, "use_backend bk_chain_2 if { req.ssl_sni -i xr-de-2.example.com }")
	assert.Contains(t, cfgMulti, "server srv_xr-nl-1_c1 198.51.100.20:443")
	assert.Contains(t, cfgMulti, "server srv_xr-de-2_c2 [2001:db8::30]:443")
	assert.Contains(t, cfgMulti, "server srv_xr-nl-1_c3 10.250.0.2:8443")

	// Determinism check.
	resMulti2, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(), State: multiState, NodeName: ha.Name})
	require.NoError(t, err)
	assert.Equal(t, resMulti.FullHash, resMulti2.FullHash)

	// Unused HAProxy emits global + defaults only.
	resUnused, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{ha}},
		NodeName: ha.Name,
	})
	require.NoError(t, err)
	assert.NotContains(t, string(resUnused.WireConfig), "frontend ")
}

func TestHAProxyDriverFailClosedConflictsAndInjection(t *testing.T) {
	drv := driverhaproxy.New()
	ha := testHAProxyNode("ha-1", "2001:db8::10", "10.250.0.1", "")
	xr1 := testXrayNode(t, 2, "xr-1", "198.51.100.20", "2001:db8::20", "10.250.0.2")
	xr2 := testXrayNode(t, 3, "xr-2", "203.0.113.30", "2001:db8::30", "10.250.0.3")
	// Duplicate SNI across xr1 and xr2 (case-insensitive).
	xr2.RealitySNI = "XR-1.EXAMPLE.COM"

	_, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{ha, xr1, xr2},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "c1", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: xr1.ID}},
				},
				{
					ID: 2, Name: "c2", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: xr2.ID}},
				},
			},
		},
		NodeName: ha.Name,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate SNI")

	// send_proxy_v2=true with downstream accept_proxy_protocol=false fails closed.
	haProxyV2 := testHAProxyNode("ha-pv2", "", "", `{"send_proxy_v2":true}`)
	xrNoProxy := testXrayNode(t, 2, "xr-no-pp", "198.51.100.20", "", "")
	xrNoProxy.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":false}}`
	_, err = drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{haProxyV2, xrNoProxy},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "pv2-mismatch", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: haProxyV2.ID}, {HopOrder: 1, NodeID: xrNoProxy.ID}},
			}},
		},
		NodeName: haProxyV2.Name,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "send_proxy_v2")

	// send_proxy_v2=true with compatible downstream emits send-proxy-v2.
	xrCompat := testXrayNode(t, 2, "xr-ok-pp", "198.51.100.20", "", "")
	xrCompat.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":true}}`
	resPV2, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{haProxyV2, xrCompat},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "pv2-ok", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: haProxyV2.ID}, {HopOrder: 1, NodeID: xrCompat.ID}},
			}},
		},
		NodeName: haProxyV2.Name,
	})
	require.NoError(t, err)
	assert.Contains(t, string(resPV2.WireConfig), "send-proxy-v2")

	// Injection sanitization in host/SNI/identifiers.
	for _, badToken := range []string{"bad\nname", "bad\rname", "bad;name", "bad#name", "bad name", "bad\tname", "bad\x00name"} {
		require.Error(t, driverhaproxy.ValidateToken("ident", badToken))
	}
}

func TestHAProxyDriverTemplateAndRawModes(t *testing.T) {
	drv := driverhaproxy.New()
	ha := testHAProxyNode("ha-tmpl", "2001:db8::10", "10.250.0.1", `{"bind_ipv4":true,"bind_ipv6":true}`)
	xr := testXrayNode(t, 2, "xr-1", "198.51.100.20", "", "10.250.0.2")

	// Template mode allowlisted overrides.
	ha.ConfigMode = core.ConfigModeTemplate
	ha.ConfigTemplate = `{"maxconn":8192,"nbthread":4,"retries":3,"balance":"leastconn","option_redispatch":true,"tcplog":true}`
	resTmpl, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{ha, xr},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: xr.ID}},
			}},
		},
		NodeName: ha.Name,
	})
	require.NoError(t, err)
	cfgTmpl := string(resTmpl.WireConfig)
	assert.Contains(t, cfgTmpl, "maxconn 8192")
	assert.Contains(t, cfgTmpl, "nbthread 4")
	assert.Contains(t, cfgTmpl, "option tcplog")
	assert.Contains(t, cfgTmpl, "option redispatch")
	assert.Contains(t, cfgTmpl, "retries 3")
	assert.Contains(t, cfgTmpl, "balance leastconn")

	// Reject unknown fields in template JSON.
	badTmpl := ha
	badTmpl.ConfigTemplate = `{"lua_load":"/tmp/evil.lua"}`
	require.ErrorIs(t, drv.ValidateNode(core.NodeContextFromNode(badTmpl)), core.ErrInvalidTemplate)

	// Raw mode valid and invalid checks.
	rawNode := ha
	rawNode.ConfigMode = core.ConfigModeRaw
	rawNode.ConfigTemplate = "global\n    maxconn 2048\ndefaults\n    mode tcp\nfrontend ft_443\n    bind 0.0.0.0:443\n    default_backend bk_1\nbackend bk_1\n    server s1 198.51.100.20:443\n"
	rawRes, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{rawNode}},
		NodeName: rawNode.Name,
	})
	require.NoError(t, err)
	assert.Contains(t, string(rawRes.WireConfig), "frontend ft_443")

	for _, badRaw := range []string{
		"",
		"global\n    maxconn 100\n",
		"frontend ft\r\n    bind 0.0.0.0:443\n",
		"global\n    lua-load /tmp/pwn.lua\nfrontend ft\n    bind 0.0.0.0:443\n",
		"frontend ft\n    stats socket /run/haproxy.sock\n",
		"frontend ft\n    bind 0.0.0.0:443 # $(id)\n",
		strings.Repeat("a", core.MaxRawConfigBytes+1),
	} {
		require.Errorf(t, drv.ValidateWireConfig([]byte(badRaw)), "expected error for raw config %q", badRaw)
	}
}

func TestHAProxyDriverRenderMirrorsSNIRouting(t *testing.T) {
	t.Parallel()
	drv := driverhaproxy.New()

	ha := testHAProxyNode("ha-edge", "", "10.250.0.1", `{"sni_routing_mode":"auto","bind_ipv4":true,"bind_ipv6":false}`)
	xr := testXrayNode(t, 2, "xr-exit", "198.51.100.20", "", "10.250.0.2")

	// 1. Single chain + haproxy_sni mirrors forces SNI inspection on :443 and emits waygate_sub_mirror.
	singleChainState := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: xr.ID}},
		}},
	}
	resWithChain, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    singleChainState,
		NodeName: ha.Name,
		HAProxyMirrorsByNodeID: map[int64]core.HAProxyMirrorConfig{
			ha.ID: {
				Domains:     []string{"b.example.com", "a.example.com", "a.example.com"},
				BackendPort: 19443,
			},
		},
	})
	require.NoError(t, err)
	cfgText := string(resWithChain.WireConfig)
	assert.Contains(t, cfgText, "tcp-request content accept if { req_ssl_hello_type 1 }")
	assert.Contains(t, cfgText, "acl waygate_sub_mirror_sni req.ssl_sni -i a.example.com")
	assert.Contains(t, cfgText, "acl waygate_sub_mirror_sni req.ssl_sni -i b.example.com")
	assert.Contains(t, cfgText, "use_backend waygate_sub_mirror if waygate_sub_mirror_sni")
	assert.Contains(t, cfgText, "use_backend bk_chain_1 if { req.ssl_sni -i xr-exit.example.com }")
	assert.Contains(t, cfgText, "default_backend bk_chain_1")
	assert.Contains(t, cfgText, "backend waygate_sub_mirror\n    mode tcp\n    server srv_waygate_sub_mirror 127.0.0.1:19443 send-proxy-v2")

	// 2. Zero chains + haproxy_sni mirrors renders ft_port_443 + waygate_sub_mirror without default_backend.
	resNoChain, err := drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{ha}},
		NodeName: ha.Name,
		HAProxyMirrorsByNodeID: map[int64]core.HAProxyMirrorConfig{
			ha.ID: {Domains: []string{"sub-only.example.com"}},
		},
	})
	require.NoError(t, err)
	noChainText := string(resNoChain.WireConfig)
	assert.Contains(t, noChainText, "frontend ft_port_443")
	assert.Contains(t, noChainText, "acl waygate_sub_mirror_sni req.ssl_sni -i sub-only.example.com")
	assert.Contains(t, noChainText, "use_backend waygate_sub_mirror if waygate_sub_mirror_sni")
	assert.NotContains(t, noChainText, "default_backend")

	// 3. Duplicate SNI against downstream chain SNI is rejected fail-closed.
	_, err = drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    singleChainState,
		NodeName: ha.Name,
		HAProxyMirrorsByNodeID: map[int64]core.HAProxyMirrorConfig{
			ha.ID: {Domains: []string{"xr-exit.example.com"}},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "conflicts with chain 1 SNI")

	// 4. sni_routing_mode=off rejects haproxy_sni mirrors fail-closed.
	haOff := testHAProxyNode("ha-off", "", "10.250.0.1", `{"sni_routing_mode":"off"}`)
	_, err = drv.Render(core.RenderContext{Registry: driver.DefaultRegistry(),
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{haOff}},
		NodeName: haOff.Name,
		HAProxyMirrorsByNodeID: map[int64]core.HAProxyMirrorConfig{
			haOff.ID: {Domains: []string{"sub.example.com"}},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sni_routing_mode=off")
}
