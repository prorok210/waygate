package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"

	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/topology"
)

func TestProbeChainFallbackTransitInboundDegradedAndPayloadStall(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 7)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	n1 := seedTestAdapterNode(t, st, box, "fb-adp-entry", "127.0.0.1:19701", "192.0.2.71", "10.250.7.1")
	n2 := seedTestAdapterNode(t, st, box, "fb-adp-exit", "127.0.0.1:19702", "198.51.100.72", "10.250.7.2")
	n2.PublicDomain = "exit-fb.example.com"
	n2.CoreConfigJSON = `{
		"transit_port": 8444,
		"transit_transport": "xhttp",
		"transit_inbounds": [
			{"tag":"ws-cdn","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443}
		]
	}`
	require.NoError(t, st.UpdateNode(ctx, n2))

	var primaryFailHandshake, primaryStallPayload, backupFail bool
	factory := &scriptedAgentFactory{
		probeTransitFn: func(_ context.Context, _ store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.Port == 8444 {
				if primaryFailHandshake {
					return &proto.ProbeTransitResponse{OK: false, FailureStage: proto.TransitProbeStageHandshake, Error: "connect refused"}, nil
				}
				if primaryStallPayload && req.PayloadBytes > 0 {
					return &proto.ProbeTransitResponse{
						OK: false, RTTMs: 1005, FailureStage: proto.TransitProbeStagePayload,
						BytesRead: 16384, PayloadStall: true, Error: "payload stalled",
					}, nil
				}
			}
			if req.Port == 443 && backupFail {
				return &proto.ProbeTransitResponse{OK: false, FailureStage: proto.TransitProbeStageHandshake, Error: "cdn timeout"}, nil
			}
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 19, BytesRead: int64(req.PayloadBytes)}, nil
		},
	}

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)
	svc := &chains.Service{
		Store: st, Cipher: box, Syncer: syncer,
		DefaultProbeURL: "http://198.51.100.99/ip",
		ProbeTimeout:    5 * time.Second,
		Now:             func() time.Time { return time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC) },
	}

	ch, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "fb-adp-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{
				HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID,
				TransitFamily: topology.TransitFamilyIPv4, FallbackTransitInboundTag: "ws-cdn",
				TransitUUID: "99999999-9999-4999-8999-999999999999",
			},
		},
	})
	require.NoError(t, err)

	// 1. Primary healthy -> ok, active_transit_inbound_tag = "primary".
	okRes, err := svc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.True(t, okRes.OK)
	assert.Equal(t, "ok", okRes.Status)
	assert.False(t, okRes.Degraded)
	assert.Equal(t, "primary", okRes.Hops[0].ActiveTransitInboundTag)
	assert.Equal(t, "ws-cdn", okRes.Hops[0].FallbackTransitInboundTag)

	// 2. Primary handshake fails, backup healthy -> DEGRADED.
	primaryFailHandshake = true
	degRes, err := svc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.True(t, degRes.OK)
	assert.True(t, degRes.Degraded)
	assert.Equal(t, "degraded", degRes.Status)
	assert.Equal(t, "ws-cdn", degRes.Hops[0].ActiveTransitInboundTag)
	assert.Equal(t, "cdn.example.com:443", degRes.Hops[0].Target)

	// 3. Primary payload stall (#304), backup healthy -> DEGRADED with payload diagnostics.
	primaryFailHandshake = false
	primaryStallPayload = true
	plDeg, err := svc.ProbeChainWithOptions(ctx, "admin", ch.ID, server.ChainProbeOptions{
		PayloadProbe: true, PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL: "https://198.51.100.99/payload",
	})
	require.NoError(t, err)
	assert.True(t, plDeg.OK)
	assert.True(t, plDeg.Degraded)
	assert.Equal(t, "degraded", plDeg.Status)
	assert.Equal(t, proto.TransitProbeStagePayload, plDeg.Hops[0].PrimaryFailureStage)
	assert.True(t, plDeg.Hops[0].PrimaryPayloadStall)
	assert.Equal(t, "ws-cdn", plDeg.Hops[0].ActiveTransitInboundTag)

	// 4. Both fail -> failed.
	backupFail = true
	failRes, err := svc.ProbeChainWithOptions(ctx, "admin", ch.ID, server.ChainProbeOptions{
		PayloadProbe: true, PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL: "https://198.51.100.99/payload",
	})
	require.NoError(t, err)
	assert.False(t, failRes.OK)
	assert.Equal(t, "failed", failRes.Status)
	assert.Equal(t, proto.TransitProbeStagePayload, failRes.Hops[0].FailureStage)
	assert.True(t, failRes.Hops[0].PayloadStall)
}
