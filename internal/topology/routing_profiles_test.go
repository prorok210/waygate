package topology

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateRoutingProfileXrayAndHAProxyStrictSeparation(t *testing.T) {
	xp := RoutingProfileConfig{
		Name:        "ru-warp",
		CoreType:    RoutingCoreTypeXray,
		Description: "Send selected geosites to gateway",
		Enabled:     true,
		Rules: []RoutingRuleConfig{
			{
				Name:      "geosite-to-gw",
				Action:    RoutingActionGateway,
				GatewayID: 42,
				Domains:   []string{"geosite:category-ru", "domain:example.com", "full:api.example.com", "regexp:^sub\\.example\\.com$"},
				IPs:       []string{"geoip:ru", "198.51.100.0/24", "2001:db8::/32"},
				Ports:     "80,443,8000-8080",
				Protocols: []string{"http", "tls", "quic"},
				Network:   "tcp,udp",
			},
			{
				Name:      "block-ads",
				Action:    RoutingActionBlock,
				Domains:   []string{"geosite:category-ads"},
				Protocols: []string{"bittorrent"},
			},
		},
	}
	require.NoError(t, ValidateRoutingProfile(&xp))

	hp := RoutingProfileConfig{
		Name:     "edge-l4-guard",
		CoreType: RoutingCoreTypeHAProxy,
		Enabled:  true,
		Rules: []RoutingRuleConfig{
			{
				Name:             "rate-limit",
				Action:           HAProxyActionRateLimit,
				RateLimitPerSec:  20,
				RateLimitWindowS: 10,
				MaxConn:          100,
			},
			{
				Name:        "deny-scanners",
				Action:      HAProxyActionReject,
				SourceCIDRs: []string{"203.0.113.10/24"},
			},
			{
				Name:          "route-sni",
				Action:        HAProxyActionBackend,
				SNI:           []string{"App.Example.COM."},
				BackendNodeID: 7,
			},
		},
	}
	require.NoError(t, ValidateRoutingProfile(&hp))
	assert.Equal(t, []string{"203.0.113.0/24"}, hp.Rules[1].SourceCIDRs)
	assert.Equal(t, []string{"app.example.com"}, hp.Rules[2].SNI)

	// Reject cross-layer fields strictly.
	badXray := RoutingProfileConfig{
		Name:     "bad-xray",
		CoreType: RoutingCoreTypeXray,
		Rules:    []RoutingRuleConfig{{Action: RoutingActionBlock, SNI: []string{"a.example.com"}}},
	}
	require.Error(t, ValidateRoutingProfile(&badXray))

	badHA := RoutingProfileConfig{
		Name:     "bad-ha",
		CoreType: RoutingCoreTypeHAProxy,
		Rules:    []RoutingRuleConfig{{Action: HAProxyActionReject, Domains: []string{"geosite:category-ru"}}},
	}
	require.Error(t, ValidateRoutingProfile(&badHA))

	// Reject HAProxy config injection characters in SNI.
	injHA := RoutingProfileConfig{
		Name:     "inj-ha",
		CoreType: RoutingCoreTypeHAProxy,
		Rules:    []RoutingRuleConfig{{Action: HAProxyActionReject, SNI: []string{"a.example.com\n    http-request deny"}}},
	}
	require.Error(t, ValidateRoutingProfile(&injHA))

	// Reject missing gateway_id for xray gateway action and invalid direct gateway_id.
	badGW := RoutingProfileConfig{
		Name:     "missing-gw",
		CoreType: RoutingCoreTypeXray,
		Rules:    []RoutingRuleConfig{{Action: RoutingActionGateway, Domains: []string{"example.com"}}},
	}
	require.Error(t, ValidateRoutingProfile(&badGW))

	badDirect := RoutingProfileConfig{
		Name:     "bad-direct",
		CoreType: RoutingCoreTypeXray,
		Rules:    []RoutingRuleConfig{{Action: RoutingActionDirect, GatewayID: 1, Domains: []string{"example.com"}}},
	}
	require.Error(t, ValidateRoutingProfile(&badDirect))

	// Reject source_cidrs on HAProxy backend rules (fail-closed rather than silently dropping).
	badBackendCIDR := RoutingProfileConfig{
		Name:     "bad-backend-cidr",
		CoreType: RoutingCoreTypeHAProxy,
		Rules: []RoutingRuleConfig{{
			Action:        HAProxyActionBackend,
			SNI:           []string{"app.example.com"},
			SourceCIDRs:   []string{"203.0.113.0/24"},
			BackendNodeID: 7,
		}},
	}
	require.Error(t, ValidateRoutingProfile(&badBackendCIDR))

	// Valid sing-box 1.12+ L7 profile with domain/keyword/regexp/CIDR/geoip:private/rule_sets.
	sb := RoutingProfileConfig{
		Name:     "sb-split",
		CoreType: RoutingCoreTypeSingbox,
		Enabled:  true,
		Rules: []RoutingRuleConfig{
			{
				Name:      "gw-rs",
				Action:    RoutingActionGateway,
				GatewayID: 9,
				Domains:   []string{"full:api.example.com", "domain:example.com", "keyword:stream", "regexp:^edge-[0-9]+\\.example\\.com$"},
				IPs:       []string{"geoip:private", "198.51.100.1/24", "2001:db8::1/32"},
				RuleSets:  []string{"geosite-category-ru", "geosite-category-ru", "geoip-ru"},
				Ports:     "80,443,8000-8080",
				Protocols: []string{"http", "tls", "quic"},
				Network:   "tcp,udp",
			},
		},
	}
	require.NoError(t, ValidateRoutingProfile(&sb))
	assert.Equal(t, []string{"geosite-category-ru", "geoip-ru"}, sb.Rules[0].RuleSets)
	assert.Equal(t, []string{"geoip:private", "198.51.100.0/24", "2001:db8::/32"}, sb.Rules[0].IPs)

	// Reject rule_sets on Xray and HAProxy profiles.
	xrayWithRS := RoutingProfileConfig{
		Name: "xr-rs", CoreType: RoutingCoreTypeXray,
		Rules: []RoutingRuleConfig{{Action: RoutingActionBlock, RuleSets: []string{"custom-ads"}}},
	}
	require.Error(t, ValidateRoutingProfile(&xrayWithRS))
	haWithRS := RoutingProfileConfig{
		Name: "ha-rs", CoreType: RoutingCoreTypeHAProxy,
		Rules: []RoutingRuleConfig{{Action: HAProxyActionReject, RuleSets: []string{"custom-ads"}}},
	}
	require.Error(t, ValidateRoutingProfile(&haWithRS))

	// Reject legacy geosite:/geoip:, unsafe rule_set tags, HAProxy fields, and invalid actions on sing-box.
	for _, tc := range []struct {
		name string
		rule RoutingRuleConfig
	}{
		{"legacy geosite", RoutingRuleConfig{Action: RoutingActionBlock, Domains: []string{"geosite:category-ads"}}},
		{"legacy geoip", RoutingRuleConfig{Action: RoutingActionBlock, IPs: []string{"geoip:ru"}}},
		{"rule_set traversal", RoutingRuleConfig{Action: RoutingActionBlock, RuleSets: []string{"a..b"}}},
		{"rule_set slash", RoutingRuleConfig{Action: RoutingActionBlock, RuleSets: []string{"dir/ads"}}},
		{"rule_set colon", RoutingRuleConfig{Action: RoutingActionBlock, RuleSets: []string{"geosite:ads"}}},
		{"haproxy sni", RoutingRuleConfig{Action: RoutingActionBlock, SNI: []string{"bad.example.com"}}},
		{"invalid action proxy", RoutingRuleConfig{Action: "proxy", Domains: []string{"example.com"}}},
		{"empty matchers", RoutingRuleConfig{Action: RoutingActionBlock}},
	} {
		t.Run("reject_singbox_"+tc.name, func(t *testing.T) {
			p := RoutingProfileConfig{Name: "bad-sb", CoreType: RoutingCoreTypeSingbox, Rules: []RoutingRuleConfig{tc.rule}}
			require.Error(t, ValidateRoutingProfile(&p))
		})
	}
}

func TestValidateChainPoolsAndProtocolsFailClosed(t *testing.T) {
	nodes := map[int64]CompiledNode{
		1: {CoreType: CoreTypeXray, Cfg: NodeConfig{ID: 1, Name: "xray-entry"}},
		2: {CoreType: CoreTypeSingbox, Cfg: NodeConfig{ID: 2, Name: "sb-1"}},
		3: {CoreType: CoreTypeSingbox, Cfg: NodeConfig{ID: 3, Name: "sb-2"}},
		4: {CoreType: CoreTypeSingbox, Cfg: NodeConfig{ID: 4, Name: "sb-3"}},
		5: {CoreType: CoreTypeXray, Cfg: NodeConfig{ID: 5, Name: "xray-exit"}},
	}

	// Reject transit_protocol: anytls from Xray upstream node.
	err := validateChainPoolsAndProtocols(1, []ChainHopConfig{
		{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
		{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2, TransitProtocol: ClientProtocolAnyTLS},
	}, nodes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	// Reject transit_protocol: anytls targeting Xray node.
	err = validateChainPoolsAndProtocols(2, []ChainHopConfig{
		{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 2},
		{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 5, TransitProtocol: ClientProtocolAnyTLS},
	}, nodes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anytls")

	// Reject 3+ hop failover pool targeting an Xray upstream node at validation time.
	err = validateChainPoolsAndProtocols(3, []ChainHopConfig{
		{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
		{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2, PoolGroup: "eu", PoolStrategy: PoolStrategyFailover},
		{HopOrder: 2, Kind: ChainHopKindNode, NodeID: 3, PoolGroup: "eu", PoolStrategy: PoolStrategyFailover},
		{HopOrder: 3, Kind: ChainHopKindNode, NodeID: 4, PoolGroup: "eu", PoolStrategy: PoolStrategyFailover},
	}, nodes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failover")
}

func TestResolveNodeRoutingProfilesOrderingAndFiltering(t *testing.T) {
	state := ClusterState{
		RoutingProfiles: []RoutingProfileConfig{
			{ID: 1, Name: "p1", CoreType: RoutingCoreTypeXray, Enabled: true, Rules: []RoutingRuleConfig{{Action: RoutingActionBlock, Domains: []string{"example.com"}}}},
			{ID: 2, Name: "p2", CoreType: RoutingCoreTypeXray, Enabled: false, Rules: []RoutingRuleConfig{{Action: RoutingActionBlock, Domains: []string{"disabled.example.com"}}}},
			{ID: 3, Name: "p3", CoreType: RoutingCoreTypeHAProxy, Enabled: true, Rules: []RoutingRuleConfig{{Action: HAProxyActionReject, SNI: []string{"bad.example.com"}}}},
			{ID: 4, Name: "p4", CoreType: RoutingCoreTypeXray, Enabled: true, Rules: []RoutingRuleConfig{{Action: RoutingActionBlock, IPs: []string{"198.51.100.0/24"}}}},
		},
		NodeRoutingProfiles: map[int64][]NodeRoutingProfileBinding{
			10: {
				{NodeID: 10, ProfileID: 1, Priority: 20},
				{NodeID: 10, ProfileID: 4, Priority: 10},
				{NodeID: 10, ProfileID: 2, Priority: 1},
				{NodeID: 10, ProfileID: 3, Priority: 5},
			},
		},
	}
	got := ResolveNodeRoutingProfiles(state, 10, RoutingCoreTypeXray)
	require.Len(t, got, 2)
	assert.Equal(t, int64(4), got[0].ID)
	assert.Equal(t, int64(1), got[1].ID)
	assert.True(t, NodeHasDomainRoutingRules(state, 10))
}
