package core_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestHAProxyDriverPreferBackupFailoverRendering(t *testing.T) {
	drv := driverhaproxy.New()
	ha := testHAProxyNode(1, "ha-ru", "192.0.2.10", "2001:db8::10", "10.250.0.1", `{"send_proxy_v2":true}`)
	xr1 := testXrayNode(t, 2, "xr-nl", "198.51.100.20", "2001:db8::20", "10.250.0.2")
	xr1.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":true}}`
	xr2 := testXrayNode(t, 3, "xr-de", "203.0.113.30", "2001:db8::30", "10.250.0.3")
	xr2.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":true}}`

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr1, xr2},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "c-v6-pref", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyIPv6Prefer},
				},
			},
			{
				ID: 2, Name: "c-v4-pref", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xr2.ID, TransitFamily: topology.TransitFamilyIPv4Prefer},
				},
			},
		},
	}

	res, err := drv.Render(core.RenderContext{State: state, NodeName: ha.Name, Registry: driver.DefaultRegistry()})
	require.NoError(t, err)
	cfg := string(res.WireConfig)

	assert.Contains(t, cfg, "backend bk_chain_1\n    mode tcp\n    option redispatch\n    retries 2\n    server srv_xr-nl_c1_v6 [2001:db8::20]:443 check inter 5s fall 2 rise 2 send-proxy-v2\n    server srv_xr-nl_c1_v4 198.51.100.20:443 check inter 5s fall 2 rise 2 backup send-proxy-v2\n")
	assert.Contains(t, cfg, "backend bk_chain_2\n    mode tcp\n    option redispatch\n    retries 2\n    server srv_xr-de_c2_v4 203.0.113.30:8443 check inter 5s fall 2 rise 2 send-proxy-v2\n    server srv_xr-de_c2_v6 [2001:db8::30]:8443 check inter 5s fall 2 rise 2 backup send-proxy-v2\n")

	// Template overrides for retries & option_redispatch do not emit duplicate backend directives.
	haTmpl := ha
	haTmpl.ConfigMode = core.ConfigModeTemplate
	haTmpl.ConfigTemplate = `{"retries":4,"option_redispatch":true}`
	resTmpl, err := drv.Render(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{haTmpl, xr1}, Chains: state.Chains[:1]},
		NodeName: haTmpl.Name,
		Registry: driver.DefaultRegistry(),
	})
	require.NoError(t, err)
	cfgTmpl := string(resTmpl.WireConfig)
	assert.Contains(t, cfgTmpl, "    option redispatch\n    retries 4\n")
	assert.Contains(t, cfgTmpl, "backend bk_chain_1\n    mode tcp\n    server srv_xr-nl_c1_v6")
}

func TestXrayDriverTemplatePreservesPreferBalancersAndObservatory(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	entry := testXrayNode(t, 1, "xr-entry", "192.0.2.10", "2001:db8::10", "")
	entry.ConfigMode = core.ConfigModeTemplate
	entry.ConfigTemplate = `{"observatory":{"probeInterval":"20s","subjectSelector":["custom-out"]},"routing":{"balancers":[{"tag":"custom-bal","selector":["custom-out"]}]}}`
	exit := testXrayNode(t, 2, "xr-exit", "198.51.100.20", "2001:db8::20", "")

	res, err := drv.Render(core.RenderContext{
		State: topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{{
				ID: 7, Name: "pref-tmpl", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: entry.ID},
					{HopOrder: 1, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			}},
		},
		NodeName: entry.Name,
	})
	require.NoError(t, err)

	var parsed map[string]any
	require.NoError(t, json.Unmarshal(res.WireConfig, &parsed))

	obs, ok := parsed["observatory"].(map[string]any)
	require.True(t, ok, "observatory must be preserved in template mode")
	assert.Equal(t, "20s", obs["probeInterval"])
	assert.Equal(t, []any{"hop-c7-h1-v6", "custom-out"}, obs["subjectSelector"])

	routing, ok := parsed["routing"].(map[string]any)
	require.True(t, ok)
	balancers := sliceOfMaps(routing["balancers"])
	require.Len(t, balancers, 2)
	assert.Equal(t, "bal-c7-h1", balancers[0]["tag"])
	assert.Equal(t, "custom-bal", balancers[1]["tag"])

	// Fail-closed validation rejects malformed observatory, SSRF probeURL, burstObservatory conflicts, and malformed balancers.
	invalidTemplates := []struct {
		name string
		tmpl string
	}{
		{"observatory not object", `{"observatory":"bad"}`},
		{"observatory probeURL loopback", `{"observatory":{"probeURL":"http://127.0.0.1:10085/"}}`},
		{"observatory probeURL metadata", `{"observatory":{"probeURL":"http://169.254.169.254/latest/meta-data"}}`},
		{"observatory probeURL non-string", `{"observatory":{"probeURL":123}}`},
		{"observatory probeInterval empty", `{"observatory":{"probeInterval":"  "}}`},
		{"observatory enableConcurrency non-bool", `{"observatory":{"enableConcurrency":"yes"}}`},
		{"observatory subjectSelector invalid", `{"observatory":{"subjectSelector":[123]}}`},
		{"burstObservatory conflicts with managed observatory", `{"burstObservatory":{"subjectSelector":["custom"]}}`},
		{"routing balancers not array", `{"routing":{"balancers":"bad"}}`},
		{"routing balancer missing tag", `{"routing":{"balancers":[{"selector":["a"]}]}}`},
	}
	for _, tc := range invalidTemplates {
		t.Run(tc.name, func(t *testing.T) {
			badEntry := entry
			badEntry.ConfigTemplate = tc.tmpl
			_, renderErr := drv.Render(core.RenderContext{
				State: topology.ClusterState{
					Nodes: []topology.NodeConfig{badEntry, exit},
					Chains: []topology.ChainConfig{{
						ID: 7, Name: "pref-tmpl", EgressMode: topology.ChainModeDirect, Enabled: true,
						Hops: []topology.ChainHopConfig{
							{HopOrder: 0, NodeID: badEntry.ID},
							{HopOrder: 1, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "11111111-1111-4111-8111-111111111111"},
						},
					}},
				},
				NodeName: badEntry.Name,
			})
			require.ErrorIs(t, renderErr, core.ErrInvalidTemplate)
		})
	}
}

func TestCompileClusterRejectsPreferWithoutDualStack(t *testing.T) {
	ha := testHAProxyNode(1, "ha-ru", "192.0.2.10", "", "", "")
	xr := testXrayNode(t, 2, "xr-nl", "198.51.100.20", "2001:db8::20", "")

	_, err := core.CompileCluster(driver.DefaultRegistry(), topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "bad-pref", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha.ID},
				{HopOrder: 1, NodeID: xr.ID, TransitFamily: topology.TransitFamilyIPv6Prefer},
			},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "public_ipv6")
}
