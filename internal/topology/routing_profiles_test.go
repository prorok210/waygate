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
