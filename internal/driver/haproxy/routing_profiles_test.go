package haproxy_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestHAProxyRoutingProfilesRenderAndRejectInjection(t *testing.T) {
	reg := core.NewRegistry()
	require.NoError(t, reg.Register(driverxray.NewXrayDriver()))
	require.NoError(t, reg.Register(driverhaproxy.New()))

	haNode := testHAProxyNode("edge-ha", "", "", `{"sni_routing_mode":"auto"}`)
	exitNode := testXrayNode(t, 2, "exit-xray", "198.51.100.20", "", "")

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, exitNode},
		Chains: []topology.ChainConfig{{
			ID: 5, Name: "c-ha", EntryPort: 443, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4},
			},
		}},
		RoutingProfiles: []topology.RoutingProfileConfig{{
			ID: 1, Name: "l4-guard", CoreType: topology.RoutingCoreTypeHAProxy, Enabled: true,
			Rules: []topology.RoutingRuleConfig{
				{Action: topology.HAProxyActionRateLimit, MaxConn: 50, RateLimitPerSec: 10, RateLimitWindowS: 20},
				{Action: topology.HAProxyActionRateLimit, SourceCIDRs: []string{"2001:db8::/32"}, RateLimitPerSec: 5, RateLimitWindowS: 20},
				{Action: topology.HAProxyActionReject, SourceCIDRs: []string{"203.0.113.0/24"}},
				{Action: topology.HAProxyActionReject, SourceCIDRs: []string{"192.0.2.0/24"}, SNI: []string{"combo.example.com"}},
				{Action: topology.HAProxyActionReject, SNI: []string{"scanner.example.com"}},
				{Action: topology.HAProxyActionBackend, SNI: []string{"alias.example.com"}, BackendNodeID: 2},
			},
		}},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			1: {{NodeID: 1, ProfileID: 1, Priority: 1}},
		},
	}

	res, err := driverhaproxy.New().Render(core.RenderContext{
		Registry: reg,
		State:    state,
		NodeName: "edge-ha",
	})
	require.NoError(t, err)
	cfg := string(res.WireConfig)
	assert.Equal(t, 1, strings.Count(cfg, "stick-table"), "HAProxy permits only one stick-table per frontend")
	assert.Contains(t, cfg, "stick-table type ipv6 size 100k expire 120s store conn_cur,conn_rate(20s)")
	assert.Contains(t, cfg, "tcp-request connection reject if { sc_conn_cur(0) gt 50 }")
	assert.Contains(t, cfg, "tcp-request connection reject if { sc_conn_rate(0) gt 200 }")
	assert.Contains(t, cfg, "acl rp_rl_src_1 src 2001:db8::/32")
	assert.Contains(t, cfg, "tcp-request connection reject if rp_rl_src_1 { sc_conn_rate(0) gt 100 }")
	assert.Contains(t, cfg, "tcp-request connection reject if { src 203.0.113.0/24 }")
	assert.NotContains(t, cfg, "tcp-request connection reject if { src 192.0.2.0/24 }")
	assert.Contains(t, cfg, "acl rp_rej_src_0 src 192.0.2.0/24")
	assert.Contains(t, cfg, "tcp-request content reject if rp_rej_src_0 { req.ssl_sni -i combo.example.com }")
	assert.Contains(t, cfg, "tcp-request content reject if { req.ssl_sni -i scanner.example.com }")
	rejIdx := strings.Index(cfg, "tcp-request content reject if { req.ssl_sni -i scanner.example.com }")
	accIdx := strings.Index(cfg, "tcp-request content accept if { req_ssl_hello_type 1 }")
	require.Positive(t, rejIdx)
	require.Greater(t, accIdx, rejIdx, "SNI reject rules must precede tcp-request content accept")
	assert.Contains(t, cfg, "use_backend bk_chain_5 if { req.ssl_sni -i alias.example.com }")

	// Reject L7 fields on HAProxy profile.
	state.RoutingProfiles[0].Rules = []topology.RoutingRuleConfig{
		{Action: topology.HAProxyActionReject, Domains: []string{"geosite:category-ru"}},
	}
	_, err = driverhaproxy.New().Render(core.RenderContext{
		Registry: reg,
		State:    state,
		NodeName: "edge-ha",
	})
	require.Error(t, err)

	// Reject conflicting rate_limit_window_sec values sharing the same frontend.
	state.RoutingProfiles[0].Rules = []topology.RoutingRuleConfig{
		{Action: topology.HAProxyActionRateLimit, RateLimitPerSec: 10, RateLimitWindowS: 10},
		{Action: topology.HAProxyActionRateLimit, SourceCIDRs: []string{"2001:db8::/32"}, RateLimitPerSec: 5, RateLimitWindowS: 20},
	}
	_, err = driverhaproxy.New().Render(core.RenderContext{
		Registry: reg,
		State:    state,
		NodeName: "edge-ha",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rate_limit_window_sec")

	// Reject ambiguous backend_node_id when multiple chains on the same port target the same next-hop node.
	haNode.CoreConfigJSON = `{"sni_routing_mode":"always"}`
	state.Nodes[0] = haNode
	state.Nodes[1].RealitySNI = "a.example.com"
	state.Nodes[1].CoreConfigJSON = `{"client_inbounds":[{"tag":"alt","port":8450,"security_mode":"reality","reality_sni":"b.example.com","reality_dest":"www.example.com:443"}]}`
	state.Chains = []topology.ChainConfig{
		{
			ID: 5, Name: "c-ha-1", EntryPort: 443, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
		{
			ID: 6, Name: "c-ha-2", EntryPort: 443, ClientInboundTag: "alt", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
	}
	state.RoutingProfiles[0].Rules = []topology.RoutingRuleConfig{
		{Action: topology.HAProxyActionBackend, SNI: []string{"alias.example.com"}, BackendNodeID: 2},
	}
	_, err = driverhaproxy.New().Render(core.RenderContext{
		Registry: reg,
		State:    state,
		NodeName: "edge-ha",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ambiguous")
}
