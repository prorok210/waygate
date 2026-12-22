package sync

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

func TestBuildHopProbeTargetForNamedTransitInbound(t *testing.T) {
	t.Parallel()

	node := store.Node{
		ID:           7,
		Name:         "xray-multi-tr",
		CoreType:     core.CoreTypeXray,
		PublicIPv4:   "198.51.100.70",
		PublicIPv6:   "2001:db8::70",
		PublicDomain: "exit.example.com",
		RealitySNI:   "exit.example.com",
		TransitPort:  8444,
		Enabled:      true,
		CoreConfigJSON: `{
			"transit_transport":"xhttp",
			"transit_port":8444,
			"transit_inbounds":[
				{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality","reality_sni":"vision.example.com"},
				{"tag":"sb-grpc","port":8446,"transport":"grpc","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"grpc-tr.example.com","tls_alpn":["h2"]}
			]
		}`,
	}

	targetVision, needProbe, ok := buildHopProbeTargetForInbound(node, "sb-vision", xray.TransitFamilyIPv4)
	require.True(t, ok)
	require.True(t, needProbe)
	assert.Equal(t, 8445, targetVision.Port)
	assert.Equal(t, "198.51.100.70", targetVision.IP)
	assert.Equal(t, "vision.example.com", targetVision.SNI)

	targetGRPC, needProbe, ok := buildHopProbeTargetForInbound(node, "sb-grpc", xray.TransitFamilyIPv6)
	require.True(t, ok)
	require.True(t, needProbe)
	assert.Equal(t, 8446, targetGRPC.Port)
	assert.Equal(t, "2001:db8::70", targetGRPC.IP)
	assert.Equal(t, "grpc-tr.example.com", targetGRPC.SNI)
	assert.Equal(t, []string{"h2"}, targetGRPC.ALPN)

	// Distinct ports yield distinct seenEdges keys for the same target node.
	p1 := resolveHopProbePortForKey(node, "", xray.TransitFamilyIPv4)
	p2 := resolveHopProbePortForKey(node, "sb-vision", xray.TransitFamilyIPv4)
	assert.Equal(t, 8444, p1)
	assert.Equal(t, 8445, p2)
}

func TestValidateCandidateTransitInboundRefsAndMirrorCollision(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	sbNode := &store.Node{
		Name:                 "sb-in-ref",
		AgentAddr:            "10.250.0.51:9223",
		CoreType:             core.CoreTypeSingbox,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.51",
		RealitySNI:           "sb.example.com",
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, sbNode))

	exitNode := &store.Node{
		Name:                 "xray-exit-ref",
		AgentAddr:            "10.250.0.52:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"transit_transport":"xhttp","transit_port":8444,"transit_inbounds":[{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.52",
		RealitySNI:           "exit.example.com",
		TransitPort:          8444,
		TransitTransport:     xray.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	ch := &store.Chain{
		Name:       "sb-to-exit",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &sbNode.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "sb-vision", TransitUUID: "44444444-4444-4444-8444-444444444444"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	// Removing referenced transit inbound fails fail-closed with ErrConfigConflict.
	candRemoved := *exitNode
	candRemoved.CoreConfigJSON = `{"transit_transport":"xhttp","transit_port":8444}`
	err = validateCandidateTransitInboundRefs(core.DefaultRegistry(), candRemoved, core.NodeContextFromNode(storeNodeToXrayNodeConfig(candRemoved)), []store.Chain{*ch})
	require.ErrorIs(t, err, ErrConfigConflict)

	// Disabling referenced transit inbound fails fail-closed with ErrConfigConflict (even for disabled/blackhole chains).
	candDisabled := *exitNode
	candDisabled.CoreConfigJSON = `{"transit_transport":"xhttp","transit_port":8444,"transit_inbounds":[{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality","enabled":false}]}`
	err = validateCandidateTransitInboundRefs(core.DefaultRegistry(), candDisabled, core.NodeContextFromNode(storeNodeToXrayNodeConfig(candDisabled)), []store.Chain{*ch})
	require.ErrorIs(t, err, ErrConfigConflict)

	disabledCh := *ch
	disabledCh.Enabled = false
	disabledCh.EgressMode = xray.ChainModeBlackhole
	err = validateCandidateTransitInboundRefs(core.DefaultRegistry(), candDisabled, core.NodeContextFromNode(storeNodeToXrayNodeConfig(candDisabled)), []store.Chain{disabledCh})
	require.ErrorIs(t, err, ErrConfigConflict)

	// Mirror static collision check detects named transit inbound port.
	portCfg := effectiveNodeMirrorPorts(*exitNode)
	col := checkStaticNodePortCollision(*exitNode, portCfg, 8445)
	require.NotNil(t, col)
	assert.Equal(t, "port_conflicts_xray_transit_inbound_port", col.code)
}

func TestCheckNodeInboundsForSingleChainNamedTransit(t *testing.T) {
	t.Parallel()

	entryID := int64(10)
	exitID := int64(11)
	entryNode := store.Node{ID: entryID, Name: "sb-entry", CoreType: core.CoreTypeSingbox, Enabled: true}
	exitNode := store.Node{ID: exitID, Name: "xray-exit", CoreType: core.CoreTypeXray, Enabled: true}
	nodeByID := map[int64]store.Node{entryID: entryNode, exitID: exitNode}

	namedChain := store.Chain{
		ID:         1,
		Name:       "sb-to-xray-named",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "sb-vision"},
		},
	}
	primaryChain := store.Chain{
		ID:         2,
		Name:       "xray-to-xray-primary",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitID, TransitFamily: xray.TransitFamilyIPv4},
		},
	}

	assert.True(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &exitNode, core.CoreTypeXray, namedChain, nodeByID, []string{"transit-sb-vision-v4"}))
	assert.False(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &exitNode, core.CoreTypeXray, namedChain, nodeByID, []string{"transit-v4"}))
	assert.False(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &exitNode, core.CoreTypeXray, primaryChain, nodeByID, []string{"transit-sb-vision-v4"}))
	assert.True(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &exitNode, core.CoreTypeXray, primaryChain, nodeByID, []string{"transit-v4"}))
}

func TestCoreSwitchBlockedByTransitInboundRefAndProbeDedupKeepsDistinctTags(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	entryNode := &store.Node{
		Name:                 "sb-switch-entry",
		AgentAddr:            "10.250.0.61:9223",
		CoreType:             core.CoreTypeSingbox,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.61",
		RealitySNI:           "sb.example.com",
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, entryNode))

	exitNode := &store.Node{
		Name:       "xray-switch-exit",
		AgentAddr:  "10.250.0.62:9223",
		CoreType:   core.CoreTypeXray,
		ConfigMode: core.ConfigModeManaged,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"cdn-a","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn-a.example.com","cdn_port":443,"tls_sni":"cdn-a.example.com"},
				{"tag":"cdn-b","port":8446,"transport":"ws","security_mode":"none","cdn_host":"cdn-b.example.com","cdn_port":443,"tls_sni":"cdn-b.example.com"}
			]
		}`,
		PublicIPv4:           "198.51.100.62",
		RealitySNI:           "exit.example.com",
		TransitPort:          8444,
		TransitTransport:     xray.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	// Disabled chain referencing named transit_inbound_tag must still block SwitchNodeCore.
	disabledChain := &store.Chain{
		Name:       "disabled-cdn-a",
		EgressMode: xray.ChainModeBlackhole,
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "cdn-a", TransitUUID: "55555555-5555-4555-8555-555555555555"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, disabledChain))

	syncer := &ClusterSyncer{store: st}
	_, err = syncer.checkCoreSwitchNamedInboundRefs(ctx, *exitNode, core.CoreTypeSingbox, []store.Node{*entryNode, *exitNode})
	require.ErrorIs(t, err, ErrConfigConflict)
	assert.Contains(t, err.Error(), "cdn-a")

	// Two chains sharing published port :443 on distinct named transit inbounds must produce two distinct probe targets.
	chainB := store.Chain{
		ID:         2,
		Name:       "active-cdn-b",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: xray.TransitFamilyIPv4, TransitInboundTag: "cdn-b", TransitUUID: "66666666-6666-4666-8666-666666666666"},
		},
	}
	nodeByID := map[int64]store.Node{entryNode.ID: *entryNode, exitNode.ID: *exitNode}
	seenEdges := make(map[transitEdgeKey]struct{})
	var targets []transitProbeTarget
	require.True(t, collectChainOutgoingProbeTargets(entryNode.ID, *disabledChain, nodeByID, seenEdges, &targets, nil))
	require.True(t, collectChainOutgoingProbeTargets(entryNode.ID, chainB, nodeByID, seenEdges, &targets, nil))
	require.Len(t, targets, 2)
	assert.Equal(t, "cdn-a.example.com", targets[0].Host)
	assert.Equal(t, "cdn-b.example.com", targets[1].Host)
}

func TestAutoTransitInboundResolutionInSync(t *testing.T) {
	t.Parallel()

	sbNode := store.Node{ID: 1, Name: "sb-entry", CoreType: core.CoreTypeSingbox, PublicIPv4: "198.51.100.1", Enabled: true}
	xrayExit := store.Node{
		ID:               2,
		Name:             "xray-exit",
		CoreType:         core.CoreTypeXray,
		PublicIPv4:       "198.51.100.2",
		TransitPort:      8444,
		TransitTransport: xray.TransitTransportXHTTP,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality"},
				{"tag":"sb-grpc","port":8447,"transport":"grpc","security_mode":"reality"}
			]
		}`,
		Enabled: true,
	}

	assert.Equal(t, "sb-grpc", resolveEffectiveTransitTagForSync(core.CoreTypeSingbox, xrayExit, xray.TransitFamilyIPv4, ""))
	assert.Equal(t, "sb-vision", resolveEffectiveTransitTagForSync(core.CoreTypeSingbox, xrayExit, xray.TransitFamilyIPv4, "sb-vision"))
	assert.Empty(t, resolveEffectiveTransitTagForSync(core.CoreTypeXray, xrayExit, xray.TransitFamilyIPv4, ""))
	assert.Empty(t, resolveEffectiveTransitTagForSync(core.CoreTypeSingbox, xrayExit, xray.TransitFamilyWG0, ""))

	chain := store.Chain{
		ID:         1,
		Name:       "auto-sb-xray",
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &sbNode.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrayExit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "77777777-7777-4777-8777-777777777777"},
		},
	}
	nodeByID := map[int64]store.Node{sbNode.ID: sbNode, xrayExit.ID: xrayExit}
	assert.True(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &xrayExit, core.CoreTypeXray, chain, nodeByID, []string{"transit-sb-grpc-v4"}))
	assert.False(t, checkNodeInboundsForSingleChain(core.DefaultRegistry(), &xrayExit, core.CoreTypeXray, chain, nodeByID, []string{"transit-v4"}))
}
