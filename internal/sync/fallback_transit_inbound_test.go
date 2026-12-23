package sync

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestFallbackTransitInboundProbeDegradedAndRefsGuard(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	entry := &store.Node{
		Name: "fb-sync-entry", AgentAddr: "10.250.2.51:9223", CoreType: core.CoreTypeXray,
		ConfigMode: core.ConfigModeManaged, PublicIPv4: "192.0.2.51", RealitySNI: "entry.example.com",
		RealityPrivateKeyEnc: encPriv, RealityPublicKey: pub, RealityShortID: sid, Enabled: true,
	}
	exit := &store.Node{
		Name: "fb-sync-exit", AgentAddr: "10.250.2.52:9223", CoreType: core.CoreTypeXray,
		ConfigMode: core.ConfigModeManaged, PublicIPv4: "198.51.100.52", PublicDomain: "exit.example.com",
		RealitySNI: "exit.example.com", TransitPort: 8444, TransitTransport: topology.TransitTransportXHTTP,
		CoreConfigJSON:       `{"transit_transport":"xhttp","transit_port":8444,"transit_inbounds":[{"tag":"ws-cdn","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443}]}`,
		RealityPrivateKeyEnc: encPriv, RealityPublicKey: pub, RealityShortID: sid, Enabled: true,
	}
	require.NoError(t, st.CreateNode(ctx, entry))
	require.NoError(t, st.CreateNode(ctx, exit))

	ch := &store.Chain{
		Name: "fb-sync-chain", EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{
				HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID,
				TransitFamily: topology.TransitFamilyIPv4, FallbackTransitInboundTag: "ws-cdn",
				TransitUUID: "33333333-3333-4333-8333-333333333333",
			},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	// checkGraphNodeInboundsForCore requires BOTH primary and fallback transit inbounds on exit.
	assert.False(t, checkGraphNodeInboundsForCore(exit, []store.Chain{*ch}, []store.Node{*entry, *exit}, []string{"transit-v4"}))
	assert.True(t, checkGraphNodeInboundsForCore(exit, []store.Chain{*ch}, []store.Node{*entry, *exit}, []string{"transit-v4", "transit-ws-cdn"}))

	// Removing or disabling fallback inbound on exit is rejected.
	err = validateCandidateTransitInboundRefs(driver.DefaultRegistry(), *exit, core.NodeContext{
		Node:           storeNodeToXrayNodeConfig(*exit),
		CoreType:       core.CoreTypeXray,
		CoreConfigJSON: `{"transit_transport":"xhttp","transit_port":8444}`,
	}, []store.Chain{*ch})
	require.ErrorIs(t, err, ErrConfigConflict)

	targets, ok := collectGraphOutgoingProbeTargets(entry.ID, []store.Chain{*ch}, []store.Node{*entry, *exit})
	require.True(t, ok)
	require.Len(t, targets, 1)
	require.NotNil(t, targets[0].Fallback)
	assert.Equal(t, 8444, targets[0].Port)
	assert.Equal(t, 443, targets[0].Fallback.Port)
	assert.Equal(t, "cdn.example.com", targets[0].Fallback.Host)

	// Background probe reports DEGRADED when primary fails handshake and backup succeeds.
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st, Box: box, ClientFactory: &mapAgentFactory{},
		AgentTimeout: 4 * time.Second,
	})
	require.NoError(t, err)
	prober := &mockTransitProbeClient{
		fn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.Port == 8444 {
				return &proto.ProbeTransitResponse{OK: false, FailureStage: proto.TransitProbeStageHandshake, Error: "dial timeout"}, nil
			}
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 22}, nil
		},
	}
	res := syncer.runTransitTargetProbesDetailed(ctx, prober, targets)
	assert.True(t, res.ok)
	assert.True(t, res.degraded)
	assert.Contains(t, res.detail, "ws-cdn")

	// When both primary and backup fail, probe fails closed.
	bothFail := &mockTransitProbeClient{
		fn: func(_ context.Context, _ proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			return &proto.ProbeTransitResponse{OK: false, Error: "unreachable"}, nil
		},
	}
	resFail := syncer.runTransitTargetProbesDetailed(ctx, bothFail, targets)
	assert.False(t, resFail.ok)

	// When primary stalls payload transfer and backup succeeds, background probe reports DEGRADED.
	payloadSyncer, err := NewClusterSyncer(SyncerConfig{
		Store: st, Box: box, ClientFactory: &mapAgentFactory{},
		AgentTimeout:                4 * time.Second,
		TransitPayloadProbeInterval: 10 * time.Minute,
		TransitPayloadProbeBytes:    proto.DefaultTransitPayloadBytes,
	})
	require.NoError(t, err)
	stallProber := &mockTransitProbeClient{
		fn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.Port == 8444 && req.PayloadBytes > 0 {
				return &proto.ProbeTransitResponse{
					OK: false, FailureStage: proto.TransitProbeStagePayload,
					BytesRead: 16384, PayloadStall: true, Error: "stalled",
				}, nil
			}
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 18, BytesRead: int64(req.PayloadBytes)}, nil
		},
	}
	resPayload := payloadSyncer.runTransitTargetProbesDetailed(ctx, stallProber, targets)
	assert.True(t, resPayload.ok)
	assert.True(t, resPayload.degraded)
	assert.Contains(t, resPayload.detail, "payload degraded")
	assert.Contains(t, resPayload.detail, "ws-cdn")
}
