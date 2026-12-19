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

	// Disabling referenced transit inbound fails fail-closed with ErrConfigConflict.
	candDisabled := *exitNode
	candDisabled.CoreConfigJSON = `{"transit_transport":"xhttp","transit_port":8444,"transit_inbounds":[{"tag":"sb-vision","port":8445,"transport":"vision","security_mode":"reality","enabled":false}]}`
	err = validateCandidateTransitInboundRefs(core.DefaultRegistry(), candDisabled, core.NodeContextFromNode(storeNodeToXrayNodeConfig(candDisabled)), []store.Chain{*ch})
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

	assert.True(t, checkNodeInboundsForSingleChain(&exitNode, core.CoreTypeXray, namedChain, nodeByID, []string{"transit-sb-vision-v4"}))
	assert.False(t, checkNodeInboundsForSingleChain(&exitNode, core.CoreTypeXray, namedChain, nodeByID, []string{"transit-v4"}))
	assert.False(t, checkNodeInboundsForSingleChain(&exitNode, core.CoreTypeXray, primaryChain, nodeByID, []string{"transit-sb-vision-v4"}))
	assert.True(t, checkNodeInboundsForSingleChain(&exitNode, core.CoreTypeXray, primaryChain, nodeByID, []string{"transit-v4"}))
}
