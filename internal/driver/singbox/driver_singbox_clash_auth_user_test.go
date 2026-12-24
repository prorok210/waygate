package singbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

func requireRuleMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "expected rule map, got %T", v)
	return m
}

func requireRouteRules(t *testing.T, doc map[string]any) []any {
	t.Helper()
	route, ok := doc["route"].(map[string]any)
	require.True(t, ok, "expected route map")
	rules, ok := route["rules"].([]any)
	require.True(t, ok, "expected route.rules slice")
	return rules
}

func TestRenderSingboxClientRulesPerUserAuthUserAttribution(t *testing.T) {
	t.Parallel()

	grp := ClientGroupPlan{
		WireTag:            "client-in-anytls-443",
		PrimaryOutboundTag: "bal-n7-v6p-abc",
		Users: []topology.VLESSClient{
			{ID: "u1", Email: "alice/phone#c1"},
			{ID: "u2", Email: "bob/laptop#c1"},
			{ID: "u3", Email: "carol/tablet#c2"},
			{ID: "u4", Email: "dave/desktop#c2"},
		},
		SecondaryChainUserRoutes: []UserRoutePlan{
			{
				Emails:      []string{"carol/tablet#c2", "dave/desktop#c2"},
				OutboundTag: "out-secondary-c2",
			},
		},
	}

	t.Run("emits single-user auth_user rules when clash_api is enabled", func(t *testing.T) {
		rules := renderSingboxClientRules(grp, true)
		require.Len(t, rules, 5) // 2 split secondary + 2 primary per-user + 1 primary catch-all

		r0 := requireRuleMap(t, rules[0])
		assert.Equal(t, []string{"carol/tablet#c2"}, r0["auth_user"])
		assert.Equal(t, "out-secondary-c2", r0["outbound"])

		r1 := requireRuleMap(t, rules[1])
		assert.Equal(t, []string{"dave/desktop#c2"}, r1["auth_user"])
		assert.Equal(t, "out-secondary-c2", r1["outbound"])

		r2 := requireRuleMap(t, rules[2])
		assert.Equal(t, []string{"alice/phone#c1"}, r2["auth_user"])
		assert.Equal(t, "bal-n7-v6p-abc", r2["outbound"])

		r3 := requireRuleMap(t, rules[3])
		assert.Equal(t, []string{"bob/laptop#c1"}, r3["auth_user"])
		assert.Equal(t, "bal-n7-v6p-abc", r3["outbound"])

		r4 := requireRuleMap(t, rules[4])
		assert.NotContains(t, r4, "auth_user")
		assert.Equal(t, "bal-n7-v6p-abc", r4["outbound"])
	})

	t.Run("keeps grouped rules when clash_api is disabled", func(t *testing.T) {
		rules := renderSingboxClientRules(grp, false)
		require.Len(t, rules, 2) // 1 grouped secondary + 1 primary catch-all

		r0 := requireRuleMap(t, rules[0])
		assert.Equal(t, []string{"carol/tablet#c2", "dave/desktop#c2"}, r0["auth_user"])
		r1 := requireRuleMap(t, rules[1])
		assert.NotContains(t, r1, "auth_user")
	})

	t.Run("buildSingboxWireConfig honors clash_api build tag", func(t *testing.T) {
		plan := &CompiledNodePlan{
			Node: topology.NodeConfig{
				ID:           1,
				Name:         "sb-entry",
				PublicDomain: "entry.example.com",
			},
			ClientGroups: []ClientGroupPlan{
				{
					WireTag:            "client-in-anytls-443",
					Listen:             "::",
					Port:               443,
					PrimaryOutboundTag: "direct",
					Inbound: InboundConfig{
						Tag:         "anytls-in",
						Protocol:    topology.ClientProtocolAnyTLS,
						Port:        443,
						TLSCertFile: "/etc/ssl/c.pem",
						TLSKeyFile:  "/etc/ssl/k.key",
						TLSSNI:      "entry.example.com",
					},
					Users: []topology.VLESSClient{
						{ID: "11111111-1111-4111-8111-111111111111", Email: "alice/phone#c1"},
					},
				},
			},
			RequiresDirectOut: true,
		}

		docWithClash, err := buildSingboxWireConfig(plan, &proto.CoreBuildTags{
			Known:       true,
			HasV2RayAPI: false,
			HasClashAPI: true,
		})
		require.NoError(t, err)
		foundAuth := false
		for _, raw := range requireRouteRules(t, docWithClash) {
			r := requireRuleMap(t, raw)
			if au, ok := r["auth_user"]; ok {
				assert.Equal(t, []string{"alice/phone#c1"}, au)
				foundAuth = true
			}
		}
		assert.True(t, foundAuth)

		docNoClash, err := buildSingboxWireConfig(plan, &proto.CoreBuildTags{
			Known:       true,
			HasV2RayAPI: true,
			HasClashAPI: false,
		})
		require.NoError(t, err)
		for _, raw := range requireRouteRules(t, docNoClash) {
			r := requireRuleMap(t, raw)
			assert.NotContains(t, r, "auth_user")
		}
	})
}
