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

	// Safe template with policy tuning keeps managed stats flags enabled.
	policyTmpl := `{
		"policy": {"levels": {"0": {"handshake": 4}}},
		"dns": {"servers": ["9.9.9.9", "https://dns.example.com/dns-query", {"address": "1.1.1.1"}]}
	}`
	policyNode := node
	policyNode.ConfigTemplate = policyTmpl
	require.NoError(t, drv.ValidateNode(core.NodeContextFromNode(policyNode)))
	policyState := baseState
	policyState.Nodes = []topology.NodeConfig{policyNode}
	policyRendered, err := drv.Render(core.RenderContext{State: policyState, NodeName: policyNode.Name})
	require.NoError(t, err)
	var policyDoc map[string]any
	require.NoError(t, json.Unmarshal(policyRendered.WireConfig, &policyDoc))
	sysPolicy := mustMap(t, mustMap(t, policyDoc["policy"])["system"])
	assert.Equal(t, true, sysPolicy["statsInboundUplink"])
	assert.Equal(t, true, sysPolicy["statsOutboundUplink"])
	lvl0Policy := mustMap(t, mustMap(t, mustMap(t, policyDoc["policy"])["levels"])["0"])
	assert.Equal(t, true, lvl0Policy["statsUserUplink"])
	assert.InDelta(t, float64(4), lvl0Policy["handshake"], 1e-9)

	blocked := []struct {
		name string
		tmpl string
	}{
		{"top-level reverse", `{"reverse":{"bridges":[{"tag":"b","domain":"example.com"}]}}`},
		{"top-level fakedns", `{"fakedns":{"ipPool":"198.18.0.0/15"}}`},
		{"top-level browserForwarder", `{"browserForwarder":{"listenAddr":"127.0.0.1"}}`},
		{"top-level unknown key", `{"evilKey":true}`},
		{"freedom redirect loopback", `{"outbounds":[{"tag":"ssrf","protocol":"freedom","settings":{"redirect":"127.0.0.1:8080"}}]}`},
		{"freedom redirect case bypass", `{"outbounds":[{"Tag":"ssrf","Protocol":"freedom","Settings":{"Redirect":"127.0.0.1:8080"}}]}`},
		{"freedom redirect duplicate collision", `{"outbounds":[{"tag":"ssrf","protocol":"freedom","settings":{"redirect":"","Redirect":"127.0.0.1:8080"}}]}`},
		{"freedom redirect metadata", `{"outbounds":[{"tag":"ssrf","protocol":"freedom","settings":{"redirect":"169.254.169.254:80"}}]}`},
		{"outbound vless bypass", `{"outbounds":[{"tag":"ext","protocol":"vless","settings":{}}]}`},
		{"outbound shadowsocks bypass", `{"outbounds":[{"tag":"ext","protocol":"shadowsocks","settings":{}}]}`},
		{"outbound socks bypass", `{"outbounds":[{"tag":"ext","protocol":"socks","settings":{}}]}`},
		{"outbound loopback bypass", `{"outbounds":[{"tag":"lp","protocol":"loopback","settings":{}}]}`},
		{"outbound tls cert file", `{"outbounds":[{"tag":"f","protocol":"freedom","streamSettings":{"tlsSettings":{"certificates":[{"certificateFile":"/etc/ssl/c.pem","keyFile":"/etc/ssl/k.key"}]}}}]}`},
		{"outbound tls cert file case bypass", `{"outbounds":[{"tag":"f","protocol":"freedom","StreamSettings":{"TlsSettings":{"Certificates":[{"CertificateFile":"/etc/ssl/c.pem"}]}}}]}`},
		{"outbound tls cert file duplicate collision", `{"outbounds":[{"tag":"f","protocol":"freedom","streamSettings":{"tlsSettings":{"certificates":[{"certificateFile":"","CertificateFile":"/etc/ssl/c.pem"}]}}}]}`},
		{"dns outbound private address", `{"outbounds":[{"tag":"d","protocol":"dns","settings":{"address":"127.0.0.1"}}]}`},
		{"dns outbound private case bypass", `{"outbounds":[{"tag":"d","protocol":"dns","SETTINGS":{"ADDRESS":"127.0.0.1"}}]}`},
		{"dns hosts loopback", `{"dns":{"hosts":{"example.com":"127.0.0.1"}}}`},
		{"dns hosts case bypass", `{"dns":{"HOSTS":{"example.com":"127.0.0.1"}}}`},
		{"dns hosts duplicate collision", `{"dns":{"hosts":{"a.example.com":"1.1.1.1"},"Hosts":{"b.example.com":"127.0.0.1"}}}`},
		{"dns hosts metadata", `{"dns":{"hosts":{"example.com":"169.254.169.254"}}}`},
		{"dns servers localhost", `{"dns":{"servers":["localhost"]}}`},
		{"dns servers fakedns", `{"dns":{"servers":["fakedns"]}}`},
		{"dns servers loopback ip", `{"dns":{"servers":["127.0.0.1"]}}`},
		{"dns servers metadata doh", `{"dns":{"servers":["https://169.254.169.254/dns-query"]}}`},
		{"dns servers private doh local", `{"dns":{"servers":["https+local://10.0.0.1/dns-query"]}}`},
		{"dns servers private tcp", `{"dns":{"servers":["tcp://192.168.1.1:53"]}}`},
		{"dns servers object private", `{"dns":{"servers":[{"ADDRESS":"127.0.0.1"}]}}`},
		{"dns servers case bypass", `{"dns":{"SERVERS":["127.0.0.1"]}}`},
		{"inbound tls cert path case bypass", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vl","protocol":"vless","listen":"0.0.0.0","port":443,"StreamSettings":{"security":"tls","TlsSettings":{"Certificates":[{"KeyFile":"/etc/shadow"}]}}}]}`},
		{"inbound tls cert path duplicate collision", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vl","protocol":"vless","listen":"0.0.0.0","port":443,"streamSettings":{"security":"tls","tlsSettings":{"certificates":[{"keyFile":"/etc/ssl/k.key","KeyFile":"/etc/shadow"}]}}}]}`},
		{"inbound shadowsocks", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"ss","protocol":"shadowsocks","listen":"0.0.0.0","port":8388}]}`},
		{"inbound trojan", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"tr","protocol":"trojan","listen":"0.0.0.0","port":443}]}`},
		{"inbound vmess", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vm","protocol":"vmess","listen":"0.0.0.0","port":8443}]}`},
		{"inbound wireguard", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"wg","protocol":"wireguard","listen":"0.0.0.0","port":51820}]}`},
		{"inbound vless missing security on wildcard", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"tag":"vl","protocol":"vless","listen":"0.0.0.0","port":8080}]}`},
		{"routing domainStrategy AsIs with freedom outbound", `{"outbounds":[{"tag":"free","protocol":"freedom"}],"routing":{"domainStrategy":"AsIs"}}`},
		{"routing domainStrategy case bypass with freedom outbound", `{"outbounds":[{"tag":"free","protocol":"freedom"}],"routing":{"domainstrategy":"AsIs"}}`},
		{"routing domainStrategy duplicate collision", `{"routing":{"domainStrategy":"IPOnDemand","DomainStrategy":"AsIs"}}`},
		{"routing rule non-object", `{"routing":{"rules":["not-an-object"]}}`},
		{"policy disable statsInboundUplink", `{"policy":{"system":{"statsInboundUplink":false}}}`},
		{"policy disable statsUserUplink case bypass", `{"policy":{"Levels":{"0":{"STATSUSERUPLINK":false}}}}`},
		{"policy disable statsOutboundUplink", `{"policy":{"system":{"statsOutboundUplink":false}}}`},
		{"policy stats duplicate collision", `{"policy":{"system":{"statsInboundUplink":true,"StatsInboundUplink":false}}}`},
		{"stats null", `{"stats":null}`},
		{"stats uppercase null", `{"STATS":null}`},
		{"log access case bypass", `{"log":{"ACCESS":"/etc/waygate-agent/pki/node.key"}}`},
		{"log error case bypass", `{"log":{"ERROR":"/etc/shadow"}}`},
		{"burstObservatory pingConfig destination case bypass", `{"burstObservatory":{"PINGCONFIG":{"DESTINATION":"http://127.0.0.1:8080/health"}}}`},
		{"burstObservatory pingConfig connectivity case bypass", `{"burstObservatory":{"pingConfig":{"CONNECTIVITY":"http://169.254.169.254/"}}}`},
		{"observatory probeURL case bypass", `{"observatory":{"PROBEURL":"http://127.0.0.1:8080/health"}}`},
		{"inbound reserved tag case bypass", `{"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1"},{"TAG":"client-in-1","protocol":"vless","listen":"0.0.0.0","port":443,"streamSettings":{"security":"tls"}}]}`},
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

	// In auto mode with no freedom outbound, ValidateNode allows saving Waygate's own rendered AsIs config
	// (e.g. a node without freedom egress), while Render still rejects AsIs once private-CIDR blocking applies.
	asIsNode := node
	asIsNode.ConfigTemplate = `{"routing":{"domainStrategy":"AsIs"}}`
	require.NoError(t, drv.ValidateNode(core.NodeContextFromNode(asIsNode)))
	asIsState := baseState
	asIsState.Nodes = []topology.NodeConfig{asIsNode}
	_, asIsRenderErr := drv.Render(core.RenderContext{State: asIsState, NodeName: asIsNode.Name})
	require.ErrorIs(t, asIsRenderErr, core.ErrInvalidTemplate)

	// Explicitly enabled block_private_ips rejects AsIs even without a template freedom outbound.
	enforcedNode := asIsNode
	enforcedNode.BlockPrivateIPs = topology.BlockPrivateIPsOn
	require.ErrorIs(t, drv.ValidateNode(core.NodeContextFromNode(enforcedNode)), core.ErrInvalidTemplate)

	// Explicitly allowed IP-resolving domainStrategy succeeds when private-CIDR blocking is enabled.
	for _, allowedDS := range []string{topology.DomainStrategyIPOnDemand, topology.DomainStrategyIPIfNonMatch} {
		n := node
		n.ConfigTemplate = `{"routing":{"domainStrategy":"` + allowedDS + `"}}`
		require.NoError(t, drv.ValidateNode(core.NodeContextFromNode(n)))
		s := baseState
		s.Nodes = []topology.NodeConfig{n}
		_, rerr := drv.Render(core.RenderContext{State: s, NodeName: n.Name})
		require.NoError(t, rerr)
	}

	// When block_private_ips is explicitly disabled, AsIs is permitted in both ValidateNode and Render.
	noBlockNode := node
	noBlockNode.BlockPrivateIPs = topology.BlockPrivateIPsOff
	noBlockNode.ConfigTemplate = `{"routing":{"domainStrategy":"AsIs"}}`
	require.NoError(t, drv.ValidateNode(core.NodeContextFromNode(noBlockNode)))
	noBlockState := baseState
	noBlockState.Nodes = []topology.NodeConfig{noBlockNode}
	_, rerr := drv.Render(core.RenderContext{State: noBlockState, NodeName: noBlockNode.Name})
	require.NoError(t, rerr)
}

func TestXrayRawModeCaseInsensitiveValidationP0(t *testing.T) {
	t.Parallel()
	drv := driverxray.NewXrayDriver()
	badRaw := []struct {
		name string
		raw  string
	}{
		{"log access uppercase bypass", `{"LOG":{"ACCESS":"/etc/waygate-agent/pki/node.key"},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
		{"log error uppercase bypass", `{"log":{"ERROR":"/etc/shadow"},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
		{"log duplicate collision", `{"log":{"access":"none"},"LOG":{"access":"/etc/shadow"},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
		{"observatory probeURL uppercase bypass", `{"OBSERVATORY":{"PROBEURL":"http://127.0.0.1:8080/ping"},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
		{"burstObservatory pingConfig destination uppercase bypass", `{"BURSTOBSERVATORY":{"PINGCONFIG":{"DESTINATION":"http://127.0.0.1:8080/ping"}},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
		{"burstObservatory pingConfig connectivity uppercase bypass", `{"burstObservatory":{"pingConfig":{"CONNECTIVITY":"http://169.254.169.254/"}},"inbounds":[{"tag":"api","protocol":"dokodemo-door","listen":"127.0.0.1","port":10085}]}`},
	}
	for _, tc := range badRaw {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.raw)), core.ErrInvalidRawConfig)
		})
	}
}
