package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayTemplateModeSecurityHardeningH2(t *testing.T) {
	t.Parallel()
	drv := driverxray.NewXrayDriver()
	node := testXrayNode(t, 1, "xr-sec", "192.0.2.10", "", "")
	node.ConfigMode = core.ConfigModeTemplate
	clientUUID := "11111111-1111-4111-8111-111111111111"
	baseState := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: node.ID}},
		}},
		Bindings: []topology.SubscriptionBinding{{
			XrayEmail: "alice", ChainID: 1, ClientUUID: clientUUID, Status: topology.UserStatusActive,
		}},
	}

	// Safe template passes both ValidateNode and Render, keeping managed guard rules strictly ahead of template rules.
	safeTmpl := `{
		"log": {"loglevel": "warning"},
		"dns": {"servers": ["9.9.9.9"], "hosts": {"cdn.example.com": "198.51.100.5"}},
		"outbounds": [
			{"tag": "custom-direct", "protocol": "freedom"},
			{"tag": "custom-drop", "protocol": "blackhole"},
			{"tag": "custom-dns", "protocol": "dns", "settings": {"address": "9.9.9.9"}}
		],
		"routing": {
			"rules": [
				{"type": "field", "domain": ["example.com"], "outboundTag": "custom-direct"}
			]
		}
	}`
	safeNode := node
	safeNode.ConfigTemplate = safeTmpl
	require.NoError(t, drv.ValidateNode(core.NodeContextFromNode(safeNode)))
	safeState := baseState
	safeState.Nodes = []topology.NodeConfig{safeNode}
	rendered, err := drv.Render(core.RenderContext{State: safeState, NodeName: safeNode.Name})
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(rendered.WireConfig, &doc))
	rules := mustSlice(t, mustMap(t, doc["routing"])["rules"])
	tmplRuleIdx := -1
	lastGuardIdx := -1
	for i, item := range rules {
		r := mustMap(t, item)
		ob, _ := r["outboundTag"].(string)
		if ob == "custom-direct" {
			tmplRuleIdx = i
		}
		if i < len(rules)-1 && (ob == "api" || ob == "block") {
			lastGuardIdx = i
		}
	}
	require.NotEqual(t, -1, tmplRuleIdx, "expected template rule in merged routing.rules")
	assert.Greater(t, tmplRuleIdx, lastGuardIdx, "managed api/block rules must stay strictly ahead of template rules")
	assert.Equal(t, "block", mustMap(t, rules[len(rules)-1])["outboundTag"])

	blocked := []struct {
		name string
		tmpl string
	}{
		{"top-level reverse", `{"reverse":{"bridges":[{"tag":"b","domain":"example.com"}]}}`},
		{"top-level fakedns", `{"fakedns":{"ipPool":"198.18.0.0/15"}}`},
		{"top-level browserForwarder", `{"browserForwarder":{"listenAddr":"127.0.0.1"}}`},
		{"top-level unknown key", `{"evilKey":true}`},
		{"freedom redirect loopback", `{"outbounds":[{"tag":"ssrf","protocol":"freedom","settings":{"redirect":"127.0.0.1:8080"}}]}`},
		{"freedom redirect metadata", `{"outbounds":[{"tag":"ssrf","protocol":"freedom","settings":{"redirect":"169.254.169.254:80"}}]}`},
		{"outbound vless bypass", `{"outbounds":[{"tag":"ext","protocol":"vless","settings":{}}]}`},
		{"outbound shadowsocks bypass", `{"outbounds":[{"tag":"ext","protocol":"shadowsocks","settings":{}}]}`},
		{"outbound socks bypass", `{"outbounds":[{"tag":"ext","protocol":"socks","settings":{}}]}`},
		{"outbound loopback bypass", `{"outbounds":[{"tag":"lp","protocol":"loopback","settings":{}}]}`},
		{"outbound tls cert file", `{"outbounds":[{"tag":"f","protocol":"freedom","streamSettings":{"tlsSettings":{"certificates":[{"certificateFile":"/etc/ssl/c.pem","keyFile":"/etc/ssl/k.key"}]}}}]}`},
		{"dns outbound private address", `{"outbounds":[{"tag":"d","protocol":"dns","settings":{"address":"127.0.0.1"}}]}`},
		{"dns hosts loopback", `{"dns":{"hosts":{"example.com":"127.0.0.1"}}}`},
		{"dns hosts metadata", `{"dns":{"hosts":{"example.com":"169.254.169.254"}}}`},
		{"inbound shadowsocks", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"ss","protocol":"shadowsocks","listen":"0.0.0.0","port":8388}]}`},
		{"inbound trojan", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"tr","protocol":"trojan","listen":"0.0.0.0","port":443}]}`},
		{"inbound vmess", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vm","protocol":"vmess","listen":"0.0.0.0","port":8443}]}`},
		{"inbound wireguard", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"wg","protocol":"wireguard","listen":"0.0.0.0","port":51820}]}`},
		{"inbound vless missing security on wildcard", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vl","protocol":"vless","listen":"0.0.0.0","port":8080}]}`},
		{"routing rule non-object", `{"routing":{"rules":["not-an-object"]}}`},
	}

	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			n := node
			n.ConfigTemplate = tc.tmpl
			require.ErrorIs(t, drv.ValidateNode(core.NodeContextFromNode(n)), core.ErrInvalidTemplate)
			s := baseState
			s.Nodes = []topology.NodeConfig{n}
			_, rerr := drv.Render(core.RenderContext{State: s, NodeName: n.Name})
			require.ErrorIs(t, rerr, core.ErrInvalidTemplate)
		})
	}
}
