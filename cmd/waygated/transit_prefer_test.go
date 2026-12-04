package main

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

func TestChainServicePreferTransitValidationAndHonestDegradedProbe(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "data", "prefer.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	haNode := seedTestAdapterNode(t, st, box, "ha-pref", "10.250.0.1:9223", "192.0.2.10", "10.250.0.1")
	haNode.CoreType = core.CoreTypeHAProxy
	haNode.CoreConfigJSON = `{"send_proxy_v2":false}`
	haNode.PublicIPv6 = "2001:db8::10"
	require.NoError(t, st.UpdateNode(ctx, haNode))

	xrMid := seedTestAdapterNode(t, st, box, "xr-mid", "10.250.0.2:9223", "198.51.100.20", "10.250.0.2")
	xrMid.PublicIPv6 = "2001:db8::20"
	require.NoError(t, st.UpdateNode(ctx, xrMid))

	xrExit := seedTestAdapterNode(t, st, box, "xr-exit", "10.250.0.3:9223", "203.0.113.30", "10.250.0.3")
	xrExit.PublicIPv6 = "2001:db8::30"
	require.NoError(t, st.UpdateNode(ctx, xrExit))

	v4Only := seedTestAdapterNode(t, st, box, "xr-v4only", "10.250.0.4:9223", "203.0.113.40", "10.250.0.4")

	probeMap := map[string]proto.ProbeTransitResponse{
		"2001:db8::20":  {OK: true, RTTMs: 12},
		"198.51.100.20": {OK: true, RTTMs: 22},
		"203.0.113.30":  {OK: true, RTTMs: 18},
		"2001:db8::30":  {OK: true, RTTMs: 31},
	}
	var recordedReqs []proto.ProbeTransitRequest
	baseFactory := &scriptedAgentFactory{
		probeTransitFn: func(_ context.Context, _ store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			recordedReqs = append(recordedReqs, req)
			resp := probeMap[req.TargetIP]
			return &resp, nil
		},
	}
	factory := &preferCoreAgentFactory{
		base:   baseFactory,
		pushed: map[string]string{},
	}

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
	})
	require.NoError(t, err)

	svc := &chainServiceAdapter{
		store:           st,
		cipher:          box,
		syncer:          syncer,
		defaultProbeURL: "http://198.51.100.99/ip",
	}

	// 1. Validation fails closed when target or source node lacks IPv6 for prefer modes.
	_, err = svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "bad-pref-target", EntryPort: 443, EgressMode: xray.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrMid.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &v4Only.ID, TransitFamily: xray.TransitFamilyIPv6Prefer},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	_, err = svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "bad-pref-source", EntryPort: 443, EgressMode: xray.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &v4Only.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrExit.ID, TransitFamily: xray.TransitFamilyIPv4Prefer},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// 2. Create valid 3-hop chain: HAProxy --(ipv6_prefer)--> Xray Mid --(ipv4_prefer)--> Xray Exit.
	created, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "ha-mid-exit-pref", EntryPort: 443, EgressMode: xray.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrMid.ID, TransitFamily: xray.TransitFamilyIPv6Prefer},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &xrExit.ID, TransitFamily: xray.TransitFamilyIPv4Prefer},
		},
	})
	require.NoError(t, err)
	require.Len(t, created.Hops, 3)
	assert.Contains(t, factory.pushedConfig("ha-pref"), "backup")
	assert.Contains(t, factory.pushedConfig("xr-mid"), "fallbackTag")
	assert.Contains(t, factory.pushedConfig("xr-mid"), "observatory")

	// 3. Probe all healthy -> status="ok", ok=true, degraded=false, active_family=primary.
	resOK, err := svc.ProbeChain(ctx, "admin", created.ID, "")
	require.NoError(t, err)
	assert.True(t, resOK.OK)
	assert.False(t, resOK.Degraded)
	assert.Equal(t, "ok", resOK.Status)
	require.Len(t, resOK.Hops, 2)
	assert.Equal(t, "ok", resOK.Hops[0].Status)
	assert.Equal(t, xray.TransitFamilyIPv6, resOK.Hops[0].ActiveFamily)
	assert.Equal(t, int64(12), resOK.Hops[0].RTTMs)
	require.NotNil(t, resOK.Hops[0].PrimaryOK)
	assert.True(t, *resOK.Hops[0].PrimaryOK)
	require.NotNil(t, resOK.Hops[0].FallbackOK)
	assert.True(t, *resOK.Hops[0].FallbackOK)
	assert.Equal(t, xray.TransitFamilyIPv4, resOK.Hops[1].ActiveFamily)
	assert.Equal(t, int64(18), resOK.Hops[1].RTTMs)
	require.GreaterOrEqual(t, len(recordedReqs), 2)
	assert.Equal(t, proto.TransitProbeModeTCP, recordedReqs[0].Mode)
	assert.Equal(t, 443, recordedReqs[0].Port)

	// 4. Primary IPv6 on HAProxy->Mid fails, Fallback IPv4 succeeds -> honest DEGRADED status!
	probeMap["2001:db8::20"] = proto.ProbeTransitResponse{OK: false, Error: "connect timeout"}
	resDeg, err := svc.ProbeChain(ctx, "admin", created.ID, "")
	require.NoError(t, err)
	assert.True(t, resDeg.OK)
	assert.True(t, resDeg.Degraded)
	assert.Equal(t, "degraded", resDeg.Status)
	assert.Contains(t, resDeg.Error, "primary ipv6 failed")
	assert.Contains(t, resDeg.Error, "using fallback ipv4")
	assert.True(t, resDeg.Hops[0].OK)
	assert.True(t, resDeg.Hops[0].Degraded)
	assert.Equal(t, "degraded", resDeg.Hops[0].Status)
	assert.Equal(t, xray.TransitFamilyIPv4, resDeg.Hops[0].ActiveFamily)
	assert.Equal(t, "198.51.100.20:443", resDeg.Hops[0].Target)
	assert.Equal(t, int64(22), resDeg.Hops[0].RTTMs)
	require.NotNil(t, resDeg.Hops[0].PrimaryOK)
	assert.False(t, *resDeg.Hops[0].PrimaryOK)
	require.NotNil(t, resDeg.Hops[0].FallbackOK)
	assert.True(t, *resDeg.Hops[0].FallbackOK)
	assert.Equal(t, "ok", resDeg.Hops[1].Status)
	assert.False(t, resDeg.Hops[1].Degraded)

	// 5. Hop 1 is DEGRADED (primary v6 fails, fallback v4 OK), Hop 2 FAILS hard (both v4 and v6 fail):
	// top-level status must be "failed" and Error must report Hop 2's fatal failure, not Hop 1's degraded notice.
	probeMap["203.0.113.30"] = proto.ProbeTransitResponse{OK: false, Error: "hop2 ipv4 refused"}
	probeMap["2001:db8::30"] = proto.ProbeTransitResponse{OK: false, Error: "hop2 ipv6 unreachable"}
	resLaterFail, err := svc.ProbeChain(ctx, "admin", created.ID, "")
	require.NoError(t, err)
	assert.False(t, resLaterFail.OK)
	assert.False(t, resLaterFail.Degraded)
	assert.Equal(t, "failed", resLaterFail.Status)
	assert.True(t, resLaterFail.Hops[0].Degraded)
	assert.False(t, resLaterFail.Hops[1].OK)
	assert.Contains(t, resLaterFail.Error, "hop2 ipv4 refused")
	assert.NotContains(t, resLaterFail.Error, "using fallback ipv4")

	// 6. Both primary AND fallback fail on HAProxy->Mid -> status="failed", ok=false, degraded=false!
	probeMap["198.51.100.20"] = proto.ProbeTransitResponse{OK: false, Error: "connection refused"}
	resFail, err := svc.ProbeChain(ctx, "admin", created.ID, "")
	require.NoError(t, err)
	assert.False(t, resFail.OK)
	assert.False(t, resFail.Degraded)
	assert.Equal(t, "failed", resFail.Status)
	assert.False(t, resFail.Hops[0].OK)
	assert.False(t, resFail.Hops[0].Degraded)
	assert.Equal(t, "failed", resFail.Hops[0].Status)
	assert.Contains(t, resFail.Hops[0].Error, "primary ipv6 failed")
	assert.Contains(t, resFail.Hops[0].Error, "fallback ipv4 failed")

	// 7. Prefer hop after gateway hop + degraded hop followed by failed egress gateway.
	gwSvc := &gatewayServiceAdapter{
		store:           st,
		cipher:          box,
		syncer:          syncer,
		defaultProbeURL: "http://198.51.100.99/ip",
	}
	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-transit", "socks5://203.0.113.88:1080")
	require.NoError(t, err)
	gwEgress, err := gwSvc.CreateGateway(ctx, "admin", "gw-egress", "socks5://203.0.113.89:1080")
	require.NoError(t, err)

	baseFactory.probeUpstreamFn = func(_ context.Context, _ store.Node, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
		return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 9, EgressIP: "203.0.113.88"}, nil
	}
	probeMap["2001:db8::30"] = proto.ProbeTransitResponse{OK: false, Error: "gw-to-exit v6 timeout"}
	probeMap["203.0.113.30"] = proto.ProbeTransitResponse{OK: true, RTTMs: 25}

	gwChain, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "mid-gw-exit-pref", EntryPort: 8443, EgressMode: xray.ChainModeGateway, GatewayID: &gwEgress.ID, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrMid.ID},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: xray.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &xrExit.ID, TransitFamily: xray.TransitFamilyIPv6Prefer},
		},
	})
	require.NoError(t, err)

	// Gateway egress fails after degraded gw->exit prefer hop -> fatal gateway error overrides degraded notice.
	upCalls := 0
	baseFactory.probeUpstreamFn = func(_ context.Context, _ store.Node, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
		upCalls++
		if upCalls == 1 {
			return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 9, EgressIP: "203.0.113.88"}, nil
		}
		return &proto.ProbeUpstreamResponse{OK: false, Error: "egress gateway timeout"}, nil
	}
	resGWFail, err := svc.ProbeChain(ctx, "admin", gwChain.ID, "")
	require.NoError(t, err)
	assert.False(t, resGWFail.OK)
	assert.False(t, resGWFail.Degraded)
	assert.Equal(t, "failed", resGWFail.Status)
	require.Len(t, resGWFail.Hops, 2)
	assert.True(t, resGWFail.Hops[1].Degraded)
	assert.Equal(t, xray.TransitFamilyIPv4, resGWFail.Hops[1].ActiveFamily)
	assert.Contains(t, resGWFail.Error, "egress gateway timeout")
	assert.NotContains(t, resGWFail.Error, "using fallback ipv4")
}

func TestLiveCollectorSnapshotSurfacesTransitDegradedInTelegramProviders(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "data", "tg-prefer.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 7)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	n := seedTestAdapterNode(t, st, box, "edge-tg", "10.250.0.10:9223", "192.0.2.10", "10.250.0.10")
	now := time.Unix(1770000000, 0).UTC()
	const detailMsg = "primary ipv6 transit failed to exit-nl; using fallback ipv4"

	fetcher := &staticSnapshotFetcher{
		targets: []metrics.NodeTarget{{ID: n.ID, Name: n.Name, Enabled: true}},
		snaps: map[int64]metrics.NodeSnapshot{
			n.ID: {
				NodeID:          n.ID,
				NodeName:        n.Name,
				Timestamp:       now.Unix(),
				Reachable:       true,
				XrayUp:          true,
				TransitOK:       true,
				TransitDegraded: true,
				TransitDetail:   detailMsg,
				IPHealthy:       true,
			},
		},
	}
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: func() time.Time { return now }},
		fetcher,
		&metricsStoreAdapter{store: st},
		nil,
		nil,
	)
	require.NoError(t, err)

	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	snap, ok := collector.LatestSnapshot(n.ID)
	require.True(t, ok)
	assert.True(t, snap.TransitOK)
	assert.True(t, snap.TransitDegraded)
	assert.Equal(t, detailMsg, snap.TransitDetail)

	statusProv := &telegramStatusProvider{
		store:          st,
		latestSnapshot: collector.LatestSnapshot,
		now:            func() time.Time { return now },
	}
	summaries, err := statusProv.NodesSummary(ctx)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	assert.True(t, summaries[0].TransitOK)
	assert.True(t, summaries[0].TransitDegraded)

	ctrlProv := &telegramControlProvider{
		store:          st,
		latestSnapshot: collector.LatestSnapshot,
		now:            func() time.Time { return now },
	}
	listed, err := ctrlProv.ListNodes(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.True(t, listed[0].TransitOK)
	assert.True(t, listed[0].TransitDegraded)

	detail, err := ctrlProv.NodeDetail(ctx, n.ID)
	require.NoError(t, err)
	assert.True(t, detail.Summary.TransitOK)
	assert.True(t, detail.Summary.TransitDegraded)
	assert.Equal(t, detailMsg, detail.TransitDetail)
}

type staticSnapshotFetcher struct {
	targets []metrics.NodeTarget
	snaps   map[int64]metrics.NodeSnapshot
}

func (f *staticSnapshotFetcher) ListNodes(ctx context.Context) ([]metrics.NodeTarget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.targets, nil
}

func (f *staticSnapshotFetcher) FetchSnapshot(ctx context.Context, node metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return metrics.NodeSnapshot{}, err
	}
	return f.snaps[node.ID], nil
}

type preferCoreAgentFactory struct {
	mu     sync.Mutex
	base   *scriptedAgentFactory
	pushed map[string]string
}

func (f *preferCoreAgentFactory) pushedConfig(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pushed[name]
}

func (f *preferCoreAgentFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	return &preferCoreAgentClient{
		scriptedAgentClient: &scriptedAgentClient{node: node, ctrl: f.base},
		parent:              f,
	}, nil
}

type preferCoreAgentClient struct {
	*scriptedAgentClient
	parent *preferCoreAgentFactory
}

var _ clustersync.CoreAgentClient = (*preferCoreAgentClient)(nil)

func (c *preferCoreAgentClient) GetCoreConfig(ctx context.Context) (*proto.GetCoreConfigResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &proto.GetCoreConfigResponse{CoreType: c.node.CoreType, Config: c.parent.pushedConfig(c.node.Name)}, nil
}

func (c *preferCoreAgentClient) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.parent.mu.Lock()
	c.parent.pushed[c.node.Name] = req.Config
	c.parent.mu.Unlock()
	return &proto.ApplyCoreConfigResponse{
		Applied:     true,
		ConfigHash:  req.ExpectedHash,
		CoreVersion: "test-1.0",
	}, nil
}

func (c *preferCoreAgentClient) ValidateCoreConfig(ctx context.Context, _ *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &proto.ValidateCoreConfigResponse{Valid: true}, nil
}

func (c *preferCoreAgentClient) RestartCore(ctx context.Context, _ *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &proto.RestartCoreResponse{Restarted: true}, nil
}

func TestChainServiceRejectsHop0TransitFamilyOnCreateAndUpdate(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "data", "hop0.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 11)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	n1 := seedTestAdapterNode(t, st, box, "hop0-svc-n1", "10.250.0.21:9223", "192.0.2.21", "10.250.0.21")
	n1.PublicIPv6 = "2001:db8::21"
	require.NoError(t, st.UpdateNode(ctx, n1))

	n2 := seedTestAdapterNode(t, st, box, "hop0-svc-n2", "10.250.0.22:9223", "198.51.100.22", "10.250.0.22")
	n2.PublicIPv6 = "2001:db8::22"
	require.NoError(t, st.UpdateNode(ctx, n2))

	svc := &chainServiceAdapter{
		store:  st,
		cipher: box,
	}

	// 1. CreateChain rejects non-empty transit_family on hop_order=0.
	for _, badFamily := range []string{xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4, xray.TransitFamilyWG0} {
		_, cErr := svc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "bad-svc-hop0-" + badFamily,
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: badFamily},
				{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID},
			},
		})
		require.ErrorIs(t, cErr, store.ErrInvalidInput)
		assert.Contains(t, cErr.Error(), "hop_order >= 1")
	}

	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	assert.Empty(t, chains)

	// 2. CreateChain succeeds with empty hop 0 transit_family and valid hop 1 transit_family.
	created, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "good-svc-hop0",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: xray.TransitFamilyIPv6Prefer},
		},
	})
	require.NoError(t, err)
	require.Len(t, created.Hops, 2)
	assert.Equal(t, xray.TransitFamilyIPv6Prefer, created.Hops[1].TransitFamily)

	// 3. Metadata-only UpdateChain on persisted chain succeeds even though DB stores 'ipv4' on hop 0.
	loaded, err := st.GetChainByID(ctx, created.ID)
	require.NoError(t, err)
	loaded.Label = "Updated Label"
	updated, err := svc.UpdateChain(ctx, "admin", loaded)
	require.NoError(t, err)
	assert.Equal(t, "Updated Label", updated.Label)

	// 4. UpdateChain rejects mutating hop 0 transit_family on a loaded chain.
	mutated, err := st.GetChainByID(ctx, created.ID)
	require.NoError(t, err)
	mutated.Hops[0].TransitFamily = xray.TransitFamilyIPv6Prefer
	_, err = svc.UpdateChain(ctx, "admin", mutated)
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "hop_order >= 1")

	// 5. UpdateChain rejects replacing hops with a non-empty transit_family on hop_order=0.
	for _, badFamily := range []string{xray.TransitFamilyIPv4, xray.TransitFamilyIPv6Prefer} {
		replaced, rErr := st.GetChainByID(ctx, created.ID)
		require.NoError(t, rErr)
		replaced.Hops = []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: badFamily},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: xray.TransitFamilyIPv4Prefer, TransitUUID: created.Hops[1].TransitUUID},
		}
		_, err = svc.UpdateChain(ctx, "admin", replaced)
		require.ErrorIs(t, err, store.ErrInvalidInput)
		assert.Contains(t, err.Error(), "hop_order >= 1")
	}

	// 6. UpdateChain accepts replacing hops when hop 0 transit_family is empty and hop 1 sets ipv4_prefer.
	validReplace, err := st.GetChainByID(ctx, created.ID)
	require.NoError(t, err)
	validReplace.Hops = []store.ChainHop{
		{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: xray.TransitFamilyIPv4Prefer, TransitUUID: created.Hops[1].TransitUUID},
	}
	finalChain, err := svc.UpdateChain(ctx, "admin", validReplace)
	require.NoError(t, err)
	assert.Equal(t, xray.TransitFamilyIPv4Prefer, finalChain.Hops[1].TransitFamily)
}
