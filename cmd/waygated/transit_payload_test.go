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

func TestProbeChainWithOptionsDetectsPayloadStallAndFailover(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	n1 := seedTestAdapterNode(t, st, box, "pl-entry", "127.0.0.1:19601", "192.0.2.61", "10.250.6.1")
	n2 := seedTestAdapterNode(t, st, box, "pl-exit", "127.0.0.1:19602", "198.51.100.62", "10.250.6.2")
	n2.PublicIPv6 = "2001:db8::62"
	n1.PublicIPv6 = "2001:db8::61"
	require.NoError(t, st.UpdateNode(ctx, n1))
	require.NoError(t, st.UpdateNode(ctx, n2))

	var recorded []proto.ProbeTransitRequest
	factory := &scriptedAgentFactory{
		probeTransitFn: func(_ context.Context, _ store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			recorded = append(recorded, req)
			if req.PayloadBytes > 0 && req.TargetIP == n2.PublicIPv6 {
				return &proto.ProbeTransitResponse{
					OK:           false,
					RTTMs:        1005,
					FailureStage: proto.TransitProbeStagePayload,
					BytesRead:    16384,
					PayloadStall: true,
					Error:        "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
				}, nil
			}
			return &proto.ProbeTransitResponse{
				OK:        true,
				RTTMs:     15,
				BytesRead: int64(req.PayloadBytes),
			}, nil
		},
	}

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	svc := &chains.Service{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		DefaultProbeURL: "http://198.51.100.99/ip",
		ProbeTimeout:    5 * time.Second,
		Now:             func() time.Time { return time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC) },
	}

	chV6, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "pl-v6-only",
		Label:      "Payload V6 Only",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: "77777777-7777-4777-8777-777777777777"},
		},
	})
	require.NoError(t, err)

	// 1. Handshake-only probe reports OK.
	hsRes, err := svc.ProbeChain(ctx, "admin", chV6.ID, "")
	require.NoError(t, err)
	assert.True(t, hsRes.OK)
	assert.False(t, hsRes.PayloadProbe)

	// 2. Payload probe detects 16 KiB stall distinctly at payload stage.
	plRes, err := svc.ProbeChainWithOptions(ctx, "admin", chV6.ID, server.ChainProbeOptions{
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL:   "https://198.51.100.99/payload",
	})
	require.NoError(t, err)
	assert.False(t, plRes.OK)
	assert.Equal(t, "failed", plRes.Status)
	assert.True(t, plRes.PayloadProbe)
	assert.Equal(t, proto.DefaultTransitPayloadBytes, plRes.PayloadBytes)
	require.Len(t, plRes.Hops, 1)
	assert.Equal(t, proto.TransitProbeStagePayload, plRes.Hops[0].FailureStage)
	assert.True(t, plRes.Hops[0].PayloadStall)
	assert.Equal(t, int64(16384), plRes.Hops[0].BytesRead)

	// 3. Prefer hop fails over to IPv4 and records primary payload stall diagnostics.
	chPref, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "pl-v6-prefer",
		Label:      "Payload V6 Prefer",
		EntryPort:  8443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "88888888-8888-4888-8888-888888888888"},
		},
	})
	require.NoError(t, err)
	prefRes, err := svc.ProbeChainWithOptions(ctx, "admin", chPref.ID, server.ChainProbeOptions{
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
	})
	require.NoError(t, err)
	assert.True(t, prefRes.OK)
	assert.True(t, prefRes.Degraded)
	assert.Equal(t, "degraded", prefRes.Status)
	require.Len(t, prefRes.Hops, 1)
	assert.Equal(t, proto.TransitProbeStagePayload, prefRes.Hops[0].PrimaryFailureStage)
	assert.True(t, prefRes.Hops[0].PrimaryPayloadStall)
	assert.Equal(t, int64(16384), prefRes.Hops[0].PrimaryBytesRead)
	assert.Equal(t, "ipv4", prefRes.Hops[0].ActiveFamily)

	// 4. wg0 TCP-only hop does not attach payload_bytes or payload_url.
	chWG, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "pl-wg0",
		Label:      "Payload WG0",
		EntryPort:  10443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "99999999-9999-4999-8999-999999999999"},
		},
	})
	require.NoError(t, err)
	recorded = nil
	wgRes, err := svc.ProbeChainWithOptions(ctx, "admin", chWG.ID, server.ChainProbeOptions{
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL:   "https://198.51.100.99/payload",
	})
	require.NoError(t, err)
	assert.True(t, wgRes.OK)
	require.Len(t, recorded, 1)
	assert.Equal(t, proto.TransitProbeModeTCP, recorded[0].Mode)
	assert.Zero(t, recorded[0].PayloadBytes)
	assert.Empty(t, recorded[0].PayloadURL)

	// 5. Reject http:// payload_url with ErrInvalidInput while accepting relative /path.
	_, err = svc.ProbeChainWithOptions(ctx, "admin", chV6.ID, server.ChainProbeOptions{
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL:   "http://198.51.100.99/payload",
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	recorded = nil
	relRes, err := svc.ProbeChainWithOptions(ctx, "admin", chV6.ID, server.ChainProbeOptions{
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL:   "/assets/probe.bin?v=1",
	})
	require.NoError(t, err)
	assert.False(t, relRes.OK)
	require.NotEmpty(t, recorded)
	assert.Equal(t, "/assets/probe.bin?v=1", recorded[0].PayloadURL)
}
