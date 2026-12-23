package cluster

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
)

func TestNodeCompatHelpersAndAddressConflicts(t *testing.T) {
	t.Parallel()

	n1 := store.Node{ID: 1, Name: "edge-1", PublicIPv4: "198.51.100.1", PublicIPv6: "2001:db8::1", WGIP: "10.250.0.1", Enabled: true}
	n2 := store.Node{ID: 2, Name: "edge-2", PublicIPv4: "198.51.100.2", Enabled: true}

	replaced := n1
	replaced.Name = "edge-1-new"
	n3 := store.Node{ID: 3, Name: "edge-3", Enabled: true}
	built := BuildCandidateGraphNodes([]store.Node{n1, n2}, replaced)
	require.Len(t, built, 2)
	assert.Equal(t, "edge-1-new", built[0].Name)
	appended := BuildCandidateGraphNodes([]store.Node{n1, n2}, n3)
	require.Len(t, appended, 3)

	id1 := int64(1)
	id2 := int64(2)
	chains := []store.Chain{
		{
			Name:    "c-v4",
			Enabled: true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id2},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id1, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
	}
	assert.Empty(t, CheckNodeEnabledChainAddressConflicts(&n1, chains))
	noV4 := n1
	noV4.PublicIPv4 = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noV4, chains), "public_ipv4")

	// Loopback-only hop 0 allowed for security_mode=none with cdn_host.
	loopEntry := store.Node{
		ID:             1,
		Name:           "cdn-entry",
		CoreType:       core.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"none","cdn_host":"cdn.example.com"}`,
	}
	entryChain := []store.Chain{{
		Name:    "c-cdn",
		Enabled: true,
		Hops:    []store.ChainHop{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id1}},
	}}
	assert.Empty(t, CheckNodeEnabledChainAddressConflicts(&loopEntry, entryChain))

	// Outgoing ipv6_prefer requires both IPv4 and IPv6.
	preferChain := []store.Chain{{
		Name:    "c-prefer",
		Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id1},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id2, TransitFamily: topology.TransitFamilyIPv6Prefer},
		},
	}}
	noV6 := n1
	noV6.PublicIPv6 = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noV6, preferChain), "public_ipv6")

	// wg0 conflict.
	wgChain := []store.Chain{{
		Name:    "c-wg",
		Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &id2},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &id1, TransitFamily: topology.TransitFamilyWG0},
		},
	}}
	noWG := n1
	noWG.WGIP = ""
	assert.Contains(t, CheckNodeEnabledChainAddressConflicts(&noWG, wgChain), "wg_ip")

	// Dedicated mirror port collisions.
	cand := &store.Node{TransitPort: 8444}
	mirrors := []store.SubscriptionMirror{
		{Domain: "m1.example.com", Enabled: true, ListenMode: store.MirrorListenModeDedicatedPort, ListenPort: 8444},
	}
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, nil), "transit_port")

	mirrors[0].ListenPort = 443
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, []core.ClientInboundDescriptor{{Tag: "", ListenPort: 443}}, nil), "primary")

	mirrors[0].ListenPort = 9444
	assert.Contains(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, []core.TransitInboundDescriptor{{Tag: "t-alt", ListenPort: 9444}}), "t-alt")

	mirrors[0].ListenPort = 10443
	assert.Empty(t, FindDedicatedMirrorPortCollision(cand, mirrors, nil, nil))
}

func TestNodeCompatStoreRefsAndGraphValidation(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	node := &store.Node{
		Name:                 "xr-refs",
		AgentAddr:            "198.51.100.10:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}],"transit_inbounds":[{"tag":"ti-alt","port":8446,"transport":"xhttp"}]}`,
		PublicIPv4:           "198.51.100.10",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "xr.example.com",
		RealityPrivateKeyEnc: "placeholder",
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01ab",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	entryNode := &store.Node{
		Name:                 "xr-entry",
		AgentAddr:            "198.51.100.9:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}]}`,
		PublicIPv4:           "198.51.100.9",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "xr-entry.example.com",
		RealityPrivateKeyEnc: "placeholder",
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       "01ab",
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, entryNode))

	transitUUID, err := GenerateUUIDv4()
	require.NoError(t, err)
	ch := &store.Chain{
		Name:             "chain-refs",
		EgressMode:       topology.ChainModeDirect,
		ClientInboundTag: "ci-alt",
		Enabled:          true,
		Hops: []store.ChainHop{
			{
				HopOrder: 0,
				Kind:     topology.ChainHopKindNode,
				NodeID:   &entryNode.ID,
			},
			{
				HopOrder:          1,
				Kind:              topology.ChainHopKindNode,
				NodeID:            &node.ID,
				TransitFamily:     topology.TransitFamilyIPv4,
				TransitInboundTag: "ti-alt",
				TransitUUID:       transitUUID,
			},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	missingTransit := *node
	missingTransit.CoreConfigJSON = `{"client_inbounds":[{"tag":"ci-alt","port":8445,"transport":"xhttp"}]}`
	reason, err := CheckNodeTransitInboundRefs(nil, &missingTransit, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Contains(t, reason, "ti-alt")

	missingClient := *entryNode
	missingClient.CoreConfigJSON = `{}`
	reason, err = CheckNodeClientInboundRefs(ctx, st, nil, &missingClient, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Contains(t, reason, "ci-alt")

	reason, err = CheckNodeClientInboundRefs(ctx, st, nil, entryNode, []store.Chain{*ch})
	require.NoError(t, err)
	assert.Empty(t, reason)

	// Routing profile binding blocks core_type switch.
	prof := &store.RoutingProfile{Name: "rp-1", CoreType: core.CoreTypeXray, RulesJSON: "[]", Enabled: true}
	require.NoError(t, st.CreateRoutingProfile(ctx, prof))
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, node.ID, []store.NodeRoutingProfile{{NodeID: node.ID, ProfileID: prof.ID, Priority: 1}}))
	reason, err = CheckNodeRoutingProfileCoreTypeConflict(ctx, st, core.CoreTypeXray, core.CoreTypeXray, node.ID)
	require.NoError(t, err)
	assert.Empty(t, reason)
	reason, err = CheckNodeRoutingProfileCoreTypeConflict(ctx, st, core.CoreTypeXray, core.CoreTypeSingbox, node.ID)
	require.NoError(t, err)
	assert.Contains(t, reason, "routing profile")

	// ValidateCandidateClusterGraph rejects breaking changes cleanly.
	require.NoError(t, ValidateCandidateClusterGraph(ctx, st, nil, node))
	broken := *node
	broken.PublicIPv4 = ""
	broken.PublicIPv6 = ""
	require.Error(t, ValidateCandidateClusterGraph(ctx, st, nil, &broken))
}
