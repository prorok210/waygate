package store

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func formatInt64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func TestRoutingProfilesCRUDNodeBindingAndDeleteConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	xrayNode := &Node{
		Name: "rp-xray-1", AgentAddr: "192.0.2.10:9223", PublicIPv4: "192.0.2.10",
		CoreType: "xray", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))
	haNode := &Node{
		Name: "rp-ha-1", AgentAddr: "198.51.100.10:9223", PublicIPv4: "198.51.100.10",
		CoreType: "haproxy", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))
	sbNode := &Node{
		Name: "rp-sb-1", AgentAddr: "203.0.113.10:9223", PublicIPv4: "203.0.113.10",
		CoreType: "singbox", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, st.CreateNode(ctx, sbNode))

	xp := &RoutingProfile{
		Name:        "block-ads",
		CoreType:    "xray",
		Description: "Block advertising domains",
		RulesJSON:   `[{"action":"block","domains":["geosite:category-ads"]}]`,
		Enabled:     true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, xp))
	require.Positive(t, xp.ID)

	hp := &RoutingProfile{
		Name:      "edge-deny",
		CoreType:  "haproxy",
		RulesJSON: `[{"action":"reject","source_cidrs":["203.0.113.0/24"]}]`,
		Enabled:   true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, hp))

	sp := &RoutingProfile{
		Name:      "sb-block",
		CoreType:  "singbox",
		RulesJSON: `[{"action":"block","rule_sets":["custom-ads"]}]`,
		Enabled:   true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, sp))

	// Cross-core binding fails closed.
	err := st.ReplaceNodeRoutingProfiles(ctx, xrayNode.ID, []NodeRoutingProfile{{ProfileID: hp.ID, Priority: 10}})
	require.ErrorIs(t, err, ErrInvalidInput)
	err = st.ReplaceNodeRoutingProfiles(ctx, xrayNode.ID, []NodeRoutingProfile{{ProfileID: sp.ID, Priority: 10}})
	require.ErrorIs(t, err, ErrInvalidInput)
	err = st.ReplaceNodeRoutingProfiles(ctx, haNode.ID, []NodeRoutingProfile{{ProfileID: xp.ID, Priority: 10}})
	require.ErrorIs(t, err, ErrInvalidInput)
	err = st.ReplaceNodeRoutingProfiles(ctx, sbNode.ID, []NodeRoutingProfile{{ProfileID: xp.ID, Priority: 10}})
	require.ErrorIs(t, err, ErrInvalidInput)

	// Valid sing-box binding succeeds and protects delete.
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, sbNode.ID, []NodeRoutingProfile{{ProfileID: sp.ID, Priority: 5}}))
	require.ErrorIs(t, st.DeleteRoutingProfile(ctx, sp.ID), ErrConflict)
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, sbNode.ID, nil))
	require.NoError(t, st.DeleteRoutingProfile(ctx, sp.ID))

	// Valid binding succeeds and blocks deletion with ErrConflict.
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, xrayNode.ID, []NodeRoutingProfile{{ProfileID: xp.ID, Priority: 5}}))
	gotProfile, err := st.GetRoutingProfileByID(ctx, xp.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, gotProfile.BoundNodes)

	err = st.DeleteRoutingProfile(ctx, xp.ID)
	require.ErrorIs(t, err, ErrConflict)

	// Cannot change core_type while bound.
	xp.CoreType = "haproxy"
	err = st.UpdateRoutingProfile(ctx, xp)
	require.ErrorIs(t, err, ErrConflict)
	xp.CoreType = "xray"

	// Cannot change node core_type via UpdateNode or PersistNodeCoreSwitch while routing profiles are bound.
	xrayNode.CoreType = "haproxy"
	err = st.UpdateNode(ctx, xrayNode)
	require.ErrorIs(t, err, ErrConflict)
	require.ErrorIs(t, err, ErrRoutingProfileCoreTypeConflict)
	_, err = st.PersistNodeCoreSwitch(ctx, xrayNode, NodeRuntimeStatus{LastSeenAt: xrayNode.UpdatedAt})
	require.ErrorIs(t, err, ErrConflict)
	require.ErrorIs(t, err, ErrRoutingProfileCoreTypeConflict)
	xrayNode.CoreType = "xray"

	// Snapshot includes routing profiles and bindings.
	snap, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)
	require.Len(t, snap.RoutingProfiles, 2)
	require.Len(t, snap.NodeRoutingProfiles, 1)

	// External gateway referenced by a routing profile cannot be deleted (ErrConflict).
	gw := &ExternalGateway{
		Name: "rp-gw-guard", Protocol: "vless", ConfigEnc: "v1:placeholder",
		SummaryJSON: `{"host":"203.0.113.50","port":443}`,
	}
	require.NoError(t, st.CreateExternalGateway(ctx, gw))
	gwProfile := &RoutingProfile{
		Name:      "route-to-gw",
		CoreType:  "xray",
		RulesJSON: `[{"action":"gateway","domains":["app.example.com"],"gateway_id":` + formatInt64(gw.ID) + `}]`,
		Enabled:   true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, gwProfile))
	err = st.DeleteExternalGateway(ctx, gw.ID)
	require.ErrorIs(t, err, ErrConflict)
	require.NoError(t, st.DeleteRoutingProfile(ctx, gwProfile.ID))
	require.NoError(t, st.DeleteExternalGateway(ctx, gw.ID))

	// Unbind and delete cleanly.
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, xrayNode.ID, nil))
	require.NoError(t, st.DeleteRoutingProfile(ctx, xp.ID))
	require.NoError(t, st.DeleteRoutingProfile(ctx, hp.ID))
}
