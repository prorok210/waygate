package sync

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type inspectableSingboxRunner struct {
	mu         sync.Mutex
	running    bool
	instanceID string
	instErr    error
	version    string
	buildTags  agent.SingboxBuildTags
	reloads    int
	restarts   int
	testErrFn  func(raw []byte) error
}

func (r *inspectableSingboxRunner) TestConfig(_ context.Context, path string) error {
	if r.testErrFn == nil {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return r.testErrFn(raw)
}

func (r *inspectableSingboxRunner) Reload(_ context.Context) error {
	r.mu.Lock()
	r.reloads++
	r.mu.Unlock()
	return nil
}

func (r *inspectableSingboxRunner) Restart(_ context.Context) error {
	r.mu.Lock()
	r.restarts++
	r.running = true
	r.mu.Unlock()
	return nil
}

func (r *inspectableSingboxRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *inspectableSingboxRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.version == "" {
		return "1.11.4", nil
	}
	return r.version, nil
}

func (r *inspectableSingboxRunner) InstanceID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.instanceID, r.instErr
}

func (r *inspectableSingboxRunner) BuildTags(_ context.Context) (agent.SingboxBuildTags, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buildTags, nil
}

func (r *inspectableSingboxRunner) setInstance(id string) {
	r.mu.Lock()
	r.instanceID = id
	r.mu.Unlock()
}

func (r *inspectableSingboxRunner) reloadCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reloads
}

func (r *inspectableSingboxRunner) restartCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restarts
}

type fakeSingboxStatsClient struct {
	mu        sync.Mutex
	totals    []proto.UserTrafficDelta
	onlineIPs []proto.UserOnlineIP
	lastV2Ray string
	lastClash string
}

func (f *fakeSingboxStatsClient) QueryUserTraffic(_ context.Context, v2rayAddr string) ([]proto.UserTrafficDelta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastV2Ray = v2rayAddr
	return append([]proto.UserTrafficDelta(nil), f.totals...), nil
}

func (f *fakeSingboxStatsClient) QueryUserOnlineIPs(_ context.Context, clashAddr, _ string) ([]proto.UserOnlineIP, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastClash = clashAddr
	return append([]proto.UserOnlineIP(nil), f.onlineIPs...), nil
}

func (f *fakeSingboxStatsClient) setTelemetry(totals []proto.UserTrafficDelta, onlineIPs []proto.UserOnlineIP) {
	f.mu.Lock()
	f.totals = append([]proto.UserTrafficDelta(nil), totals...)
	f.onlineIPs = append([]proto.UserOnlineIP(nil), onlineIPs...)
	f.mu.Unlock()
}

type fakeSingboxClashStatsClient struct {
	mu    sync.Mutex
	conns []agent.ClashConnectionSample
}

func (f *fakeSingboxClashStatsClient) QueryUserTraffic(_ context.Context, _ string) ([]proto.UserTrafficDelta, error) {
	return nil, errors.New("unexpected v2ray_api QueryUserTraffic call")
}

func (f *fakeSingboxClashStatsClient) QueryUserOnlineIPs(_ context.Context, _, _ string) ([]proto.UserOnlineIP, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]proto.UserOnlineIP, 0, len(f.conns))
	for _, c := range f.conns {
		if c.SourceIP != "" {
			out = append(out, proto.UserOnlineIP{Email: c.Email, IP: c.SourceIP, LastSeen: c.LastSeen})
		}
	}
	return out, nil
}

func (f *fakeSingboxClashStatsClient) QueryClashConnections(_ context.Context, _, _ string) ([]agent.ClashConnectionSample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]agent.ClashConnectionSample(nil), f.conns...), nil
}

func (f *fakeSingboxClashStatsClient) setConnections(conns []agent.ClashConnectionSample) {
	f.mu.Lock()
	f.conns = append([]agent.ClashConnectionSample(nil), conns...)
	f.mu.Unlock()
}

func startSingboxAgentOnTLS(
	t *testing.T,
	ca *pki.CA,
	cn string,
	runner *inspectableSingboxRunner,
	statsClient agent.SingboxStatsClient,
	clock func() time.Time,
) (string, *agent.SingboxManager) {
	t.Helper()

	srvCert, err := pki.IssueNodeCert(ca, cn, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, srvCert.CertPEM, srvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	dir := filepath.Join(t.TempDir(), "singbox")
	mgr, err := agent.NewSingboxManager(agent.SingboxManagerConfig{
		ConfigPath:   filepath.Join(dir, "config.json"),
		LastGoodPath: filepath.Join(dir, "last-good.json"),
		TempBaseDir:  dir,
		Runner:       runner,
		StatsClient:  statsClient,
	})
	require.NoError(t, err)

	procDir := t.TempDir()
	writeProcFixtures(t, procDir)
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    clock,
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 12 << 30, 60 << 30, nil
		},
	})
	ctrl, err := agent.NewCoreController(agent.CoreControllerConfig{
		InitialCoreType: agent.CoreTypeSingbox,
		SingboxRunner:   runner,
		SingboxManager:  mgr,
	})
	require.NoError(t, err)
	srv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:  true,
		Role:        "node",
		CoreManager: ctrl,
		SysMetrics:  sysMetrics,
		Clock:       clock,
	})
	require.NoError(t, err)

	ts := httptest.NewUnstartedServer(srv.Handler())
	ts.TLS = srvTLS.Clone()
	ts.TLS.MinVersion = tls.VersionTLS13
	ts.StartTLS()
	t.Cleanup(func() {
		ts.Close()
		_ = ctrl.Close()
	})
	return ts.Listener.Addr().String(), mgr
}

func assertSingboxExperimentalStatsUsers(t *testing.T, rawCfg string) []string {
	t.Helper()
	var parsed struct {
		Experimental struct {
			V2RayAPI struct {
				Listen string `json:"listen"`
				Stats  struct {
					Enabled bool     `json:"enabled"`
					Users   []string `json:"users"`
				} `json:"stats"`
			} `json:"v2ray_api"`
			ClashAPI struct {
				ExternalController string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	require.NoError(t, json.Unmarshal([]byte(rawCfg), &parsed))
	assert.Equal(t, "127.0.0.1:10085", parsed.Experimental.V2RayAPI.Listen)
	assert.True(t, parsed.Experimental.V2RayAPI.Stats.Enabled)
	assert.Equal(t, "127.0.0.1:9090", parsed.Experimental.ClashAPI.ExternalController)
	return parsed.Experimental.V2RayAPI.Stats.Users
}

func TestSingboxCumulativeTrafficQuotasAndOnlineIPs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	tags := agent.SingboxBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: true}
	entryRunner := &inspectableSingboxRunner{running: true, instanceID: "sb-entry-1:101:1", buildTags: tags}
	exitRunner := &inspectableSingboxRunner{running: true, instanceID: "sb-exit-1:201:1", buildTags: tags}
	entryStats := &fakeSingboxStatsClient{}
	exitStats := &fakeSingboxStatsClient{}

	entryAddr, entryMgr := startSingboxAgentOnTLS(t, ca, "sb-entry", entryRunner, entryStats, clock)
	exitAddr, exitMgr := startSingboxAgentOnTLS(t, ca, "sb-exit", exitRunner, exitStats, clock)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	entryNode := &store.Node{
		Name:                 "sb-entry",
		AgentAddr:            entryAddr,
		CoreType:             core.CoreTypeSingbox,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"vless-main","protocol":"vless","port":443,"transport":"vision","security_mode":"reality"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.10",
		WGIP:                 "10.250.0.10",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "entry.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          18443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	exitNode := &store.Node{
		Name:                 "sb-exit",
		AgentAddr:            exitAddr,
		CoreType:             core.CoreTypeSingbox,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"vless-exit","protocol":"vless","port":443,"transport":"vision","security_mode":"reality"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.11",
		WGIP:                 "10.250.0.11",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          18443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, entryNode))
	require.NoError(t, st.CreateNode(ctx, exitNode))

	chain := &store.Chain{
		Name:       "sb-2hop",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(entryNode.ID), TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: int64Ptr(exitNode.ID), TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chain))

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice/main",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               topology.UserStatusActive,
		TrafficLimitBytes:    5000,
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []store.SubscriptionChain{
		{SubscriptionID: sub.ID, ChainID: chain.ID, ClientUUID: sub.VLESSUUID},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. ReconcileCluster renders loopback v2ray_api/clash_api; ONLY entry hop (hop_order=0) tracks user stats (zero double-counting).
	require.NoError(t, syncer.ReconcileCluster(ctx))
	entryCfg, err := entryMgr.GetConfig(ctx)
	require.NoError(t, err)
	exitCfg, err := exitMgr.GetConfig(ctx)
	require.NoError(t, err)

	entryStatsUsers := assertSingboxExperimentalStatsUsers(t, entryCfg.Config)
	exitStatsUsers := assertSingboxExperimentalStatsUsers(t, exitCfg.Config)
	assert.Equal(t, []string{"alice/main#c1"}, entryStatsUsers)
	assert.Empty(t, exitStatsUsers)

	sampleAdapter := &storeSampleAdapter{st: st}
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: clock},
		syncer,
		sampleAdapter,
		syncer,
		nil,
	)
	require.NoError(t, err)

	// 2. Cumulative poll from entry singbox records 3000 bytes + active user + online IP.
	entryStats.setTelemetry(
		[]proto.UserTrafficDelta{
			{Email: "alice/main#c1", UplinkBytes: 1000, DownlinkBytes: 2000},
			{Email: "transit-hop1@internal", UplinkBytes: 99999, DownlinkBytes: 99999},
		},
		[]proto.UserOnlineIP{
			{Email: "alice/main#c1", IP: "203.0.113.44", LastSeen: now.Unix()},
		},
	)
	snaps, err := collector.CollectOnce(ctx)
	require.NoError(t, err)
	require.Len(t, snaps, 2)

	var entrySnap metrics.NodeSnapshot
	for _, sn := range snaps {
		if sn.NodeID == entryNode.ID {
			entrySnap = sn
		}
	}
	assert.Equal(t, 1, entrySnap.ActiveUsers)
	require.Len(t, entrySnap.UserOnlineIPs, 1)
	assert.Equal(t, "203.0.113.44", entrySnap.UserOnlineIPs[0].IP)

	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), gotSub.TrafficUsedBytes)
	assert.Equal(t, topology.UserStatusActive, gotSub.Status)

	persistedEntry, err := st.GetNodeByID(ctx, entryNode.ID)
	require.NoError(t, err)
	assert.Equal(t, proto.TrafficStatsModeV2RayAPI, persistedEntry.TrafficStatsMode)

	// 3. Process restart (new InstanceID) + counter reset to 2500 -> accumulates +2500 (total 5500 > 5000 limit),
	// flips subscription status to limited, and marks node pending without silently restarting sing-box.
	restartsBefore := entryRunner.restartCount()
	now = now.Add(30 * time.Second)
	entryRunner.setInstance("sb-entry-2:102:2")
	entryStats.setTelemetry(
		[]proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 500, DownlinkBytes: 2000}},
		nil,
	)

	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(5500), gotSub.TrafficUsedBytes)
	assert.Equal(t, topology.UserStatusLimited, gotSub.Status)
	assert.Equal(t, restartsBefore, entryRunner.restartCount(), "quota transition must not silently restart singbox")
	assert.Equal(t, 0, entryRunner.reloadCount(), "singbox must not use SIGHUP reload")

	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pending.HasPending)
	require.Len(t, pending.Nodes, 1)
	assert.Equal(t, entryNode.ID, pending.Nodes[0].NodeID)
	assert.Equal(t, RestartModeReloadDisruptive, pending.Nodes[0].RestartMode)

	applyRes, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, applyRes.AppliedCount)
	assert.Greater(t, entryRunner.restartCount(), restartsBefore, "explicit ApplyPendingChanges must restart singbox and disable limited user")
	assert.Equal(t, 0, entryRunner.reloadCount(), "singbox must not use SIGHUP reload")

	entryCfgAfterQuota, err := entryMgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Empty(t, assertSingboxExperimentalStatsUsers(t, entryCfgAfterQuota.Config))
}

func TestSingboxOfficialBuildWithoutV2RayAPI(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	rejectDisallowedAPIs := func(tags agent.SingboxBuildTags) func([]byte) error {
		return func(raw []byte) error {
			var parsed struct {
				Experimental map[string]any `json:"experimental"`
			}
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return err
			}
			if !tags.HasV2RayAPI && parsed.Experimental["v2ray_api"] != nil {
				return errors.New("FATAL[0000] create v2ray-server: v2ray api is not included in this build, rebuild with -tags with_v2ray_api")
			}
			if !tags.HasClashAPI && parsed.Experimental["clash_api"] != nil {
				return errors.New("FATAL[0000] clash api is not included in this build, rebuild with -tags with_clash_api")
			}
			return nil
		}
	}

	officialTags := agent.SingboxBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}
	minimalTags := agent.SingboxBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: false}

	offRunner := &inspectableSingboxRunner{
		running:   true,
		buildTags: officialTags,
		testErrFn: rejectDisallowedAPIs(officialTags),
	}
	minRunner := &inspectableSingboxRunner{
		running:   true,
		buildTags: minimalTags,
		testErrFn: rejectDisallowedAPIs(minimalTags),
	}
	offStats := &fakeSingboxClashStatsClient{}
	minStats := &fakeSingboxStatsClient{}

	offAddr, offMgr := startSingboxAgentOnTLS(t, ca, "sb-official", offRunner, offStats, clock)
	minAddr, minMgr := startSingboxAgentOnTLS(t, ca, "sb-minimal", minRunner, minStats, clock)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	offNode := &store.Node{
		Name:                 "sb-official",
		AgentAddr:            offAddr,
		CoreType:             core.CoreTypeSingbox,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"vless-main","protocol":"vless","port":443,"transport":"vision","security_mode":"reality"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.20",
		WGIP:                 "10.250.0.20",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "official.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          18443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	minNode := &store.Node{
		Name:                 "sb-minimal",
		AgentAddr:            minAddr,
		CoreType:             core.CoreTypeSingbox,
		CoreConfigJSON:       `{"client_inbounds":[{"tag":"vless-min","protocol":"vless","port":443,"transport":"vision","security_mode":"reality"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.21",
		WGIP:                 "10.250.0.21",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "minimal.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          18443,
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, offNode))
	require.NoError(t, st.CreateNode(ctx, minNode))

	chainOff := &store.Chain{
		Name: "sb-official-direct", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(offNode.ID), TransitFamily: topology.TransitFamilyIPv4}},
	}
	chainMin := &store.Chain{
		Name: "sb-minimal-direct", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(minNode.ID), TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, chainOff))
	require.NoError(t, st.CreateChain(ctx, chainMin))

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob/main", VLESSUUID: testUUID(t), SubToken: testSubToken(t),
		Status: topology.UserStatusActive, CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []store.SubscriptionChain{
		{SubscriptionID: sub.ID, ChainID: chainOff.ID, ClientUUID: sub.VLESSUUID},
		{SubscriptionID: sub.ID, ChainID: chainMin.ID, ClientUUID: sub.VLESSUUID},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory, Clock: clock})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// ReconcileCluster primes build tags via Health, persists them, omits v2ray_api on official build,
	// and omits experimental entirely on minimal build.
	require.NoError(t, syncer.ReconcileCluster(ctx))

	offCfg, err := offMgr.GetConfig(ctx)
	require.NoError(t, err)
	var offDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(offCfg.Config), &offDoc))
	offExp, _ := offDoc["experimental"].(map[string]any)
	require.NotNil(t, offExp)
	assert.Nil(t, offExp["v2ray_api"])
	clashMap, _ := offExp["clash_api"].(map[string]any)
	assert.Equal(t, "127.0.0.1:9090", clashMap["external_controller"])

	minCfg, err := minMgr.GetConfig(ctx)
	require.NoError(t, err)
	var minDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(minCfg.Config), &minDoc))
	_, hasMinExp := minDoc["experimental"]
	assert.False(t, hasMinExp)

	persistedOff, err := st.GetNodeByID(ctx, offNode.ID)
	require.NoError(t, err)
	persistedTags := singboxBuildTagsFromNode(*persistedOff)
	require.NotNil(t, persistedTags)
	assert.Equal(t, proto.CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}, *persistedTags)

	// Structural sig is invariant between unknown (nil) and official tags, but changes when v2ray_api appears.
	unknownOff := *persistedOff
	unknownOff.InstalledCoresJSON = "[]"
	customOff := *persistedOff
	customOff.InstalledCoresJSON = `[{"type":"singbox","available":true,"version":"1.11.4","build_tags":{"known":true,"has_v2ray_api":true,"has_clash_api":true}}]`
	assert.Equal(t,
		computeNodeStructuralSigWithMirrorsAndRegistry(nil, unknownOff, topology.ClusterState{}, "", core.HAProxyMirrorConfig{}),
		computeNodeStructuralSigWithMirrorsAndRegistry(nil, *persistedOff, topology.ClusterState{}, "", core.HAProxyMirrorConfig{}),
	)
	assert.NotEqual(t,
		computeNodeStructuralSigWithMirrorsAndRegistry(nil, *persistedOff, topology.ClusterState{}, "", core.HAProxyMirrorConfig{}),
		computeNodeStructuralSigWithMirrorsAndRegistry(nil, customOff, topology.ClusterState{}, "", core.HAProxyMirrorConfig{}),
	)

	// CollectOnce uses clash_api /connections on official build (v2ray_api disabled) for both per-user
	// traffic deltas and online IPs, while minimal build without either API reports unavailable.
	offStats.setConnections([]agent.ClashConnectionSample{
		{ID: "conn-1", Email: "bob/main#c1", SourceIP: "203.0.113.70", LastSeen: now.Unix(), Upload: 300, Download: 700},
		{ID: "conn-transit", Email: "transit-c1-h1", SourceIP: "198.51.100.99", LastSeen: now.Unix(), Upload: 9999, Download: 9999},
	})
	sampleAdapter := &storeSampleAdapter{st: st}
	collector, err := metrics.NewCollector(metrics.CollectorConfig{Clock: clock}, syncer, sampleAdapter, syncer, nil)
	require.NoError(t, err)

	snaps, err := collector.CollectOnce(ctx)
	require.NoError(t, err)
	var offSnap, minSnap metrics.NodeSnapshot
	for _, sn := range snaps {
		if sn.NodeID == offNode.ID {
			offSnap = sn
		}
		if sn.NodeID == minNode.ID {
			minSnap = sn
		}
	}
	assert.Equal(t, 1, offSnap.ActiveUsers)
	require.Len(t, offSnap.UserOnlineIPs, 1)
	assert.Equal(t, "203.0.113.70", offSnap.UserOnlineIPs[0].IP)
	require.NotNil(t, offSnap.TrafficSnapshot)
	assert.Equal(t, metrics.TrafficAccountingModeCumulative, offSnap.TrafficSnapshot.Mode)
	persistedOffAfterPoll, err := st.GetNodeByID(ctx, offNode.ID)
	require.NoError(t, err)
	assert.Equal(t, proto.TrafficStatsModeClashAPI, persistedOffAfterPoll.TrafficStatsMode)
	persistedMinAfterPoll, err := st.GetNodeByID(ctx, minNode.ID)
	require.NoError(t, err)
	assert.Equal(t, proto.TrafficStatsModeUnavailable, persistedMinAfterPoll.TrafficStatsMode)
	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), gotSub.TrafficUsedBytes)

	// Second poll advances the same connection monotonically (+500 bytes, not +1500).
	now = now.Add(15 * time.Second)
	offStats.setConnections([]agent.ClashConnectionSample{
		{ID: "conn-1", Email: "bob/main#c1", SourceIP: "203.0.113.70", LastSeen: now.Unix(), Upload: 500, Download: 1000},
	})
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1500), gotSub.TrafficUsedBytes)

	// Minimal build without either API tag has no traffic snapshot or user traffic.
	assert.Empty(t, minSnap.UserTraffic)
	assert.Nil(t, minSnap.TrafficSnapshot)

	// ValidateNodeConfig warns cleanly when operator explicitly adds v2ray_api in template mode on official build.
	tplMode := core.ConfigModeTemplate
	tplText := `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:10085","stats":{"enabled":true}}}}`
	valRes, err := syncer.ValidateNodeConfig(ctx, offNode.ID, NodeConfigCandidate{
		ConfigMode:     &tplMode,
		ConfigTemplate: &tplText,
		DryRunAgent:    true,
	})
	require.NoError(t, err)
	assert.False(t, valRes.Valid)
	require.NotEmpty(t, valRes.Warnings)
	assert.Contains(t, valRes.Warnings[0], "with_v2ray_api")
	assert.Contains(t, valRes.AgentError, "with_v2ray_api")
}
