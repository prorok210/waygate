package sync

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestPreferTransitHonestDegradedAndAlerts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	entry := seedChainNode(t, st, box, "entry-pref", "10.250.0.1:9223", "192.0.2.10", "2001:db8::10", "10.250.0.1", false)
	exit := seedChainNode(t, st, box, "exit-pref", "10.250.0.2:9223", "198.51.100.20", "2001:db8::20", "10.250.0.2", false)

	ch := &store.Chain{
		Name:       "pref-v6",
		Label:      "Prefer V6",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "11111111-1111-4111-8111-111111111111"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	var v6OK, v4OK bool
	mockAgent := NewMockAgentClient(t)
	mockAgent.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:    true,
		CoreRunning:    true,
		CoreType:       core.CoreTypeXray,
		ActiveInbounds: []string{"client"},
	}, nil).Maybe()
	mockAgent.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: time.Now().Unix(),
	}, nil).Maybe()

	stub := &transitStubAgent{
		MockAgentClient: mockAgent,
		probeFn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			switch req.TargetIP {
			case exit.PublicIPv6:
				if v6OK {
					return &proto.ProbeTransitResponse{OK: true, RTTMs: 14}, nil
				}
				return &proto.ProbeTransitResponse{OK: false, Error: "ipv6 unreachable"}, nil
			case exit.PublicIPv4:
				if v4OK {
					return &proto.ProbeTransitResponse{OK: true, RTTMs: 28}, nil
				}
				return &proto.ProbeTransitResponse{OK: false, Error: "ipv4 unreachable"}, nil
			default:
				return &proto.ProbeTransitResponse{OK: false, Error: "unexpected target"}, nil
			}
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &transitStubFactory{client: stub},
	})
	require.NoError(t, err)

	// 1. Primary (IPv6) healthy -> TransitOK=true, TransitDegraded=false.
	v6OK, v4OK = true, true
	snapOK, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapOK.TransitOK)
	assert.False(t, snapOK.TransitDegraded)
	assert.Empty(t, snapOK.TransitDetail)

	// 2. Primary (IPv6) down, Fallback (IPv4) healthy -> TransitOK=true AND honest TransitDegraded=true!
	v6OK, v4OK = false, true
	snapDeg, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapDeg.TransitOK)
	assert.True(t, snapDeg.TransitDegraded)
	assert.Contains(t, snapDeg.TransitDetail, "primary ipv6")
	assert.Contains(t, snapDeg.TransitDetail, "fallback ipv4")

	// 3. Both primary and fallback down -> TransitOK=false, TransitDegraded=false (full transit outage).
	v6OK, v4OK = false, false
	snapDown, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.False(t, snapDown.TransitOK)
	assert.False(t, snapDown.TransitDegraded)

	// 4. Dual-stack inbound checks for prefer transit and L4 prefer listeners.
	assert.True(t, hasTransitInboundForFamily([]string{"transit"}, topology.TransitFamilyIPv6Prefer))
	assert.True(t, hasTransitInboundForFamily([]string{"transit-v4", "transit-v6"}, topology.TransitFamilyIPv6Prefer))
	assert.False(t, hasTransitInboundForFamily([]string{"transit-v4"}, topology.TransitFamilyIPv6Prefer))
	assert.False(t, hasTransitInboundForFamily([]string{"transit-v6"}, topology.TransitFamilyIPv4Prefer))

	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4"}, *exit, 0, topology.TransitFamilyIPv6Prefer))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4-v4", "client-l4-v6"}, *exit, 0, topology.TransitFamilyIPv4Prefer))
	assert.False(t, hasL4ClientInboundForHop([]string{"client-l4-v4"}, *exit, 0, topology.TransitFamilyIPv6Prefer))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4-p8443"}, *exit, 8443, topology.TransitFamilyIPv6Prefer))
}

func TestPreferL4HAProxyProbeTargetBuildsFallback(t *testing.T) {
	t.Parallel()
	ha := store.Node{
		ID: 1, Name: "ha-1", CoreType: core.CoreTypeHAProxy,
		PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10", Enabled: true,
	}
	xr := store.Node{
		ID: 2, Name: "xr-1", CoreType: core.CoreTypeXray,
		PublicIPv4: "198.51.100.20", PublicIPv6: "2001:db8::20", RealitySNI: "xr.example.com", Enabled: true,
	}
	ch := store.Chain{
		ID: 1, Name: "ha-pref", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &ha.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xr.ID, TransitFamily: topology.TransitFamilyIPv4Prefer, TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}

	targets, ok := collectGraphOutgoingProbeTargets(ha.ID, []store.Chain{ch}, []store.Node{ha, xr})
	require.True(t, ok)
	require.Len(t, targets, 1)
	assert.Equal(t, "198.51.100.20", targets[0].IP)
	assert.Equal(t, 443, targets[0].Port)
	assert.Equal(t, proto.TransitProbeModeTCP, targets[0].Mode)
	assert.Equal(t, topology.TransitFamilyIPv4, targets[0].PrimaryFamily)
	assert.Equal(t, topology.TransitFamilyIPv6, targets[0].FallbackFamily)
	require.NotNil(t, targets[0].Fallback)
	assert.Equal(t, "2001:db8::20", targets[0].Fallback.IP)
	assert.Equal(t, 443, targets[0].Fallback.Port)
	assert.Equal(t, proto.TransitProbeModeTCP, targets[0].Fallback.Mode)

	// Verify gateway dialer chains propagate to both primary and fallback Xray probe targets.
	gwID := int64(5)
	chGW := store.Chain{
		ID: 2, Name: "xr-gw-pref", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xr.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gwID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &ha.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "33333333-3333-4333-8333-333333333333"},
		},
	}
	haAsXray := ha
	haAsXray.CoreType = core.CoreTypeXray
	haAsXray.RealitySNI = "ha.example.com"
	gwRaw := json.RawMessage(`{"tag":"gw-c2-h1","protocol":"socks"}`)
	gwTargets, ok := collectGraphOutgoingProbeTargetsWithDialers(
		xr.ID,
		[]store.Chain{chGW},
		[]store.Node{xr, haAsXray},
		func(_ int64, _ store.ChainHop) (json.RawMessage, error) { return gwRaw, nil },
	)
	require.True(t, ok)
	require.Len(t, gwTargets, 1)
	assert.Equal(t, []json.RawMessage{gwRaw}, gwTargets[0].DialerChain)
	require.NotNil(t, gwTargets[0].Fallback)
	assert.Equal(t, []json.RawMessage{gwRaw}, gwTargets[0].Fallback.DialerChain)

	// Dual-stack client-l4 listeners satisfy ipv4, ipv6, and prefer L4 hop checks.
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4"}, xr, 443, topology.TransitFamilyIPv4))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4"}, xr, 443, topology.TransitFamilyIPv6))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4"}, xr, 443, topology.TransitFamilyIPv6Prefer))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4-p8443"}, xr, 8443, topology.TransitFamilyIPv4))
	assert.True(t, hasL4ClientInboundForHop([]string{"client-l4-p8443"}, xr, 8443, topology.TransitFamilyIPv6))
	assert.False(t, hasL4ClientInboundForHop([]string{"client-l4"}, xr, 443, topology.TransitFamilyWG0))
}
