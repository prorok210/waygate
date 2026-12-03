package main

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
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
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrMid.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &v4Only.ID, TransitFamily: xray.TransitFamilyIPv6Prefer},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	_, err = svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "bad-pref-source", EntryPort: 443, EgressMode: xray.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &v4Only.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrExit.ID, TransitFamily: xray.TransitFamilyIPv4Prefer},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// 2. Create valid 3-hop chain: HAProxy --(ipv6_prefer)--> Xray Mid --(ipv4_prefer)--> Xray Exit.
	created, err := svc.CreateChain(ctx, "admin", &store.Chain{
		Name: "ha-mid-exit-pref", EntryPort: 443, EgressMode: xray.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID, TransitFamily: xray.TransitFamilyIPv4},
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

	// 5. Both primary AND fallback fail on HAProxy->Mid -> status="failed", ok=false, degraded=false!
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
