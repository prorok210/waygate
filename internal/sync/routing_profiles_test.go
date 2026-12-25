package sync

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestResolveRoutingProfileGatewaysSkipsUnboundProfiles(t *testing.T) {
	t.Parallel()
	syncer := &ClusterSyncer{}

	// Unbound enabled Xray profile referencing a nonexistent gateway must NOT fail cluster sync.
	state := topology.ClusterState{
		RoutingProfiles: []topology.RoutingProfileConfig{
			{
				ID: 1, Name: "unbound-broken", CoreType: topology.RoutingCoreTypeXray, Enabled: true,
				Rules: []topology.RoutingRuleConfig{
					{Action: topology.RoutingActionGateway, GatewayID: 999, Domains: []string{"app.example.com"}},
				},
			},
			{
				ID: 2, Name: "bound-block-only", CoreType: topology.RoutingCoreTypeXray, Enabled: true,
				Rules: []topology.RoutingRuleConfig{
					{Action: topology.RoutingActionBlock, Domains: []string{"ads.example.com"}},
				},
			},
		},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			10: {{NodeID: 10, ProfileID: 2, Priority: 1}},
		},
	}

	got, err := syncer.resolveRoutingProfileGateways(context.Background(), state, []store.ExternalGateway{}, nil, true, dnsValidationBlocking)
	require.NoError(t, err)
	assert.Empty(t, got)

	// Once the broken profile IS bound to a node, resolving MUST fail closed.
	state.NodeRoutingProfiles[10] = append(state.NodeRoutingProfiles[10], topology.NodeRoutingProfileBinding{
		NodeID: 10, ProfileID: 1, Priority: 2,
	})
	_, err = syncer.resolveRoutingProfileGateways(context.Background(), state, []store.ExternalGateway{}, nil, true, dnsValidationBlocking)
	require.Error(t, err)

	// Bound sing-box profile referencing a missing gateway must also fail closed.
	sbState := topology.ClusterState{
		RoutingProfiles: []topology.RoutingProfileConfig{
			{
				ID: 3, Name: "sb-gw", CoreType: topology.RoutingCoreTypeSingbox, Enabled: true,
				Rules: []topology.RoutingRuleConfig{
					{Action: topology.RoutingActionGateway, GatewayID: 888, Domains: []string{"sb.example.com"}},
				},
			},
		},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			20: {{NodeID: 20, ProfileID: 3, Priority: 1}},
		},
	}
	_, err = syncer.resolveRoutingProfileGateways(context.Background(), sbState, []store.ExternalGateway{}, nil, true, dnsValidationBlocking)
	require.Error(t, err)
}
