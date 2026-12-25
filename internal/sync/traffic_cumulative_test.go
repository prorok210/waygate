package sync

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type inspectableXrayRunner struct {
	mu         sync.Mutex
	running    bool
	instanceID string
	instErr    error
	version    string
}

func (r *inspectableXrayRunner) TestConfig(_ context.Context, _ string) error { return nil }
func (r *inspectableXrayRunner) Restart(_ context.Context) error              { return nil }

func (r *inspectableXrayRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *inspectableXrayRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.version == "" {
		return "25.5.1", nil
	}
	return r.version, nil
}

func (r *inspectableXrayRunner) InstanceID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.instanceID, r.instErr
}

func (r *inspectableXrayRunner) setInstance(id string, err error) {
	r.mu.Lock()
	r.instanceID = id
	r.instErr = err
	r.mu.Unlock()
}

type cumulativeSyncGRPC struct {
	mu        sync.Mutex
	totals    []proto.UserTrafficDelta
	onlineIPs []proto.UserOnlineIP
	removed   []string
}

func (g *cumulativeSyncGRPC) AddUser(_ context.Context, _ string, _ proto.XrayUser) error { return nil }

func (g *cumulativeSyncGRPC) RemoveUser(_ context.Context, _, email string) error {
	g.mu.Lock()
	g.removed = append(g.removed, email)
	g.mu.Unlock()
	return nil
}

func (g *cumulativeSyncGRPC) QueryUserTraffic(_ context.Context, _ bool) ([]proto.UserTrafficDelta, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]proto.UserTrafficDelta(nil), g.totals...), nil
}

func (g *cumulativeSyncGRPC) QueryUserOnlineIPs(_ context.Context, _ []string) ([]proto.UserOnlineIP, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]proto.UserOnlineIP(nil), g.onlineIPs...), nil
}

func (g *cumulativeSyncGRPC) setTotals(totals []proto.UserTrafficDelta) {
	g.mu.Lock()
	g.totals = append([]proto.UserTrafficDelta(nil), totals...)
	g.mu.Unlock()
}

type storeSampleAdapter struct {
	st *store.Store
}

func (a *storeSampleAdapter) InsertSample(ctx context.Context, s metrics.Sample) error {
	return a.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID:        s.NodeID,
		TS:            s.Timestamp,
		CPUPct:        s.CPUPct,
		MemUsedBytes:  int64(s.MemUsedBytes),
		MemTotalBytes: int64(s.MemTotalBytes),
		NetRxBps:      int64(s.NetRxBps),
		NetTxBps:      int64(s.NetTxBps),
		DiskUsedPct:   s.DiskUsedPct,
		Load1:         s.Load1,
		XrayUp:        s.XrayUp,
		ActiveUsers:   s.ActiveUsers,
	})
}

func (a *storeSampleAdapter) ListSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]metrics.Sample, error) {
	rows, err := a.st.ListMetricSamples(ctx, nodeID, fromTS, toTS)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.Sample, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.Sample{
			ID:          r.ID,
			NodeID:      r.NodeID,
			Timestamp:   r.TS,
			XrayUp:      r.XrayUp,
			ActiveUsers: r.ActiveUsers,
		})
	}
	return out, nil
}

func (a *storeSampleAdapter) DeleteSamplesBefore(_ context.Context, _ int64) (int64, error) {
	return 0, nil
}

func startRestartableAgentOnTLS(
	t *testing.T,
	ca *pki.CA,
	runner *inspectableXrayRunner,
	grpcClient *cumulativeSyncGRPC,
	clock func() time.Time,
) (addr string, restartAgent func()) {
	t.Helper()

	srvCert, err := pki.IssueNodeCert(ca, "exit-cumul", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, srvCert.CertPEM, srvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	var (
		handlerMu sync.RWMutex
		current   http.Handler
	)
	buildAgent := func() {
		dir := filepath.Join(t.TempDir(), "xray")
		mgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
			ConfigPath:   filepath.Join(dir, "config.json"),
			LastGoodPath: filepath.Join(dir, "last-good.json"),
			TempBaseDir:  dir,
			Runner:       runner,
			GRPCClient:   grpcClient,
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
		srv, err := agent.NewServer(agent.ServerConfig{
			TunnelOnly:  true,
			Role:        "exit",
			CoreManager: mgr,
			SysMetrics:  sysMetrics,
			Clock:       clock,
		})
		require.NoError(t, err)
		handlerMu.Lock()
		current = srv.Handler()
		handlerMu.Unlock()
	}
	buildAgent()

	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerMu.RLock()
		h := current
		handlerMu.RUnlock()
		h.ServeHTTP(w, r)
	}))
	ts.TLS = srvTLS.Clone()
	ts.TLS.MinVersion = tls.VersionTLS13
	ts.StartTLS()
	t.Cleanup(ts.Close)

	return ts.Listener.Addr().String(), buildAgent
}

func TestCumulativeTrafficZeroDowntimeAgentRestartsActiveUsersAndXrayEpochs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	runner := &inspectableXrayRunner{running: true, instanceID: "inv-epoch-1:1001:100"}
	grpcClient := &cumulativeSyncGRPC{
		totals: []proto.UserTrafficDelta{
			{Email: "alice/main#c1", UplinkBytes: 1000, DownlinkBytes: 2000},
			{Email: "alice/main#c2", UplinkBytes: 500, DownlinkBytes: 500},
			{Email: "egress-0", UplinkBytes: 999999, DownlinkBytes: 999999},
		},
		onlineIPs: []proto.UserOnlineIP{
			{Email: "alice/main#c1", IP: "198.51.100.42", LastSeen: now.Unix()},
		},
	}

	agentAddr, restartAgent := startRestartableAgentOnTLS(t, ca, runner, grpcClient, clock)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)
	node := &store.Node{
		Name:                 "exit-cumul",
		AgentAddr:            agentAddr,
		PublicIPv4:           "198.51.100.10",
		CoreType:             "xray",
		RealityMode:          "self_steal",
		RealitySNI:           "example.com",
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		DirectPort:           8443,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice/main",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               topology.UserStatusActive,
		TrafficLimitBytes:    10000,
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	})

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	sampleAdapter := &storeSampleAdapter{st: st}
	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: clock},
		syncer,
		sampleAdapter,
		syncer,
		nil,
	)
	require.NoError(t, err)

	// Cycle 1: initial poll records 4000 bytes (3000 on #c1 + 1000 on #c2), 1 deduplicated active user, online IP preserved.
	snaps, err := collector.CollectOnce(ctx)
	require.NoError(t, err)
	require.Len(t, snaps, 1)
	assert.Equal(t, 1, snaps[0].ActiveUsers, "two active chains for same subscription count as 1 active user")
	require.Len(t, snaps[0].UserOnlineIPs, 1)
	assert.Equal(t, "198.51.100.42", snaps[0].UserOnlineIPs[0].IP)

	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(4000), gotSub.TrafficUsedBytes)

	// Cycles 2 & 3: restart waygate-agent TWICE without restarting Xray (same instance_id, same Xray totals).
	// Traffic MUST remain 4000 (zero duplication) and active_users in metric_samples MUST drop to 0.
	for range 2 {
		restartAgent()
		now = now.Add(15 * time.Second)
		snaps, err = collector.CollectOnce(ctx)
		require.NoError(t, err)
		assert.Zero(t, snaps[0].ActiveUsers, "idle user after agent restart must not stick active_users")

		gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
		require.NoError(t, err)
		assert.Equal(t, int64(4000), gotSub.TrafficUsedBytes, "restarting waygate-agent must never re-bill Xray counters")
	}

	latestSample, err := st.GetLatestMetricSample(ctx, node.ID)
	require.NoError(t, err)
	assert.Zero(t, latestSample.ActiveUsers)

	// Cycle 4: remove chain #c1 while #c2 increases by +300 -> exact +300 (no false reset).
	now = now.Add(15 * time.Second)
	grpcClient.setTotals([]proto.UserTrafficDelta{
		{Email: "alice/main#c2", UplinkBytes: 600, DownlinkBytes: 700},
	})
	snaps, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, snaps[0].ActiveUsers)
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(4300), gotSub.TrafficUsedBytes)

	// Cycle 5: transiently empty instance_id must not clobber stored instance_id.
	now = now.Add(15 * time.Second)
	runner.setInstance("", nil)
	grpcClient.setTotals([]proto.UserTrafficDelta{
		{Email: "alice/main#c2", UplinkBytes: 650, DownlinkBytes: 750},
	})
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(4400), gotSub.TrafficUsedBytes)

	// Cycle 6: Xray restarts with new instance_id and EMPTY counters immediately after restart.
	now = now.Add(15 * time.Second)
	runner.setInstance("inv-epoch-2:2002:200", nil)
	grpcClient.setTotals(nil)
	snaps, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	assert.Zero(t, snaps[0].ActiveUsers)
	baselinesAfterRestart, err := st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, baselinesAfterRestart)

	// Cycle 7: Xray restarts AGAIN to epoch-3 with cur >= prev (already transferred 6000 bytes -> hits 10000 limit!).
	now = now.Add(15 * time.Second)
	runner.setInstance("inv-epoch-3:3003:300", nil)
	grpcClient.setTotals([]proto.UserTrafficDelta{
		{Email: "alice/main#c2", UplinkBytes: 2000, DownlinkBytes: 4000},
	})
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(10400), gotSub.TrafficUsedBytes)
	assert.Equal(t, topology.UserStatusLimited, gotSub.Status)
}

func TestRollingUpgradeLegacyToCumulativeAndMixedClusterWithShutdownFlush(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	// Node 1 starts as a legacy agent (ignores X-Waygate-Traffic-Mode), then upgrades in-place
	// to a new cumulative agent WITHOUT restarting Xray (which already has 50_000 bytes in memory).
	var (
		n1Mu       sync.Mutex
		n1Upgraded bool
		n1Totals   = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 20000, DownlinkBytes: 30000}}
		n1Legacy   = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 100, DownlinkBytes: 200}}
	)
	n1SrvCert, err := pki.IssueNodeCert(ca, "node-upgrade", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	n1TLS, err := pki.ServerTLSConfig(ca.CertPEM, n1SrvCert.CertPEM, n1SrvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	n1Mux := http.NewServeMux()
	n1Mux.HandleFunc(proto.PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		proto.WriteJSON(w, http.StatusOK, proto.HealthResponse{
			AgentVersion:   "0.3.2",
			CoreType:       "xray",
			CoreRunning:    true,
			XrayRunning:    true,
			CoreConfigured: true,
			ActiveInbounds: []string{"client-v4"},
		})
	})
	n1Mux.HandleFunc(proto.PathMetrics, func(w http.ResponseWriter, r *http.Request) {
		n1Mu.Lock()
		upgraded := n1Upgraded
		totals := append([]proto.UserTrafficDelta(nil), n1Totals...)
		leg := append([]proto.UserTrafficDelta(nil), n1Legacy...)
		n1Legacy = nil
		n1Mu.Unlock()

		if upgraded && r.Header.Get(proto.HeaderTrafficMode) == proto.TrafficAccountingModeCumulative {
			proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
				Timestamp:             clock().Unix(),
				UserTraffic:           []proto.UserTrafficDelta{},
				TrafficAccountingMode: proto.TrafficAccountingModeCumulative,
				CoreInstanceID:        "inv-live-xray:77:7",
				UserTrafficTotals:     totals,
			})
			return
		}
		proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
			Timestamp:   clock().Unix(),
			UserTraffic: leg,
		})
	})
	n1Server := httptest.NewUnstartedServer(n1Mux)
	n1Server.TLS = n1TLS.Clone()
	n1Server.TLS.MinVersion = tls.VersionTLS13
	n1Server.StartTLS()
	t.Cleanup(n1Server.Close)

	// Node 2 stays on an old legacy agent (mixed cluster).
	var (
		n2Mu     sync.Mutex
		n2Legacy = []proto.UserTrafficDelta{{Email: "alice/main#c2", UplinkBytes: 50, DownlinkBytes: 50}}
	)
	n2SrvCert, err := pki.IssueNodeCert(ca, "node-legacy", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	n2TLS, err := pki.ServerTLSConfig(ca.CertPEM, n2SrvCert.CertPEM, n2SrvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	n2Mux := http.NewServeMux()
	n2Mux.HandleFunc(proto.PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		proto.WriteJSON(w, http.StatusOK, proto.HealthResponse{
			AgentVersion:   "0.3.2",
			CoreType:       "xray",
			CoreRunning:    true,
			XrayRunning:    true,
			CoreConfigured: true,
			ActiveInbounds: []string{"client-v4"},
		})
	})
	n2Mux.HandleFunc(proto.PathMetrics, func(w http.ResponseWriter, _ *http.Request) {
		n2Mu.Lock()
		leg := append([]proto.UserTrafficDelta(nil), n2Legacy...)
		n2Legacy = nil
		n2Mu.Unlock()
		proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
			Timestamp:   clock().Unix(),
			UserTraffic: leg,
		})
	})
	n2Server := httptest.NewUnstartedServer(n2Mux)
	n2Server.TLS = n2TLS.Clone()
	n2Server.TLS.MinVersion = tls.VersionTLS13
	n2Server.StartTLS()
	t.Cleanup(n2Server.Close)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)
	for _, spec := range []struct {
		name string
		addr string
		ip   string
	}{
		{"node-upgrade", n1Server.Listener.Addr().String(), "198.51.100.21"},
		{"node-legacy", n2Server.Listener.Addr().String(), "198.51.100.22"},
	} {
		require.NoError(t, st.CreateNode(ctx, &store.Node{
			Name:                 spec.name,
			AgentAddr:            spec.addr,
			PublicIPv4:           spec.ip,
			CoreType:             "xray",
			RealityMode:          "self_steal",
			RealitySNI:           "example.com",
			RealityPrivateKeyEnc: privEnc,
			RealityPublicKey:     pub,
			RealityShortID:       sid,
			DirectPort:           8443,
			Enabled:              true,
		}))
	}

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice/main",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               topology.UserStatusActive,
		TrafficUsedBytes:     50000, // already billed historically
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	})

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: clock},
		syncer,
		&storeSampleAdapter{st: st},
		syncer,
		nil,
	)
	require.NoError(t, err)

	// Cycle 1: both nodes are on old legacy agents -> +300 (node1) + +100 (node2) = 50_400; both marked needs_baseline_seed = 1.
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(50400), gotSub.TrafficUsedBytes)

	// Upgrade node 1 to new cumulative agent WITHOUT restarting Xray (50_000 historical bytes still in Xray).
	n1Mu.Lock()
	n1Upgraded = true
	n1Mu.Unlock()
	n2Mu.Lock()
	n2Legacy = []proto.UserTrafficDelta{{Email: "alice/main#c2", UplinkBytes: 20, DownlinkBytes: 30}}
	n2Mu.Unlock()

	// Cycle 2 (mixed cluster: node1 cumulative seed + node2 legacy):
	// node1 seeds 50_000 with delta=0 and active_users=0; node2 bills +50 -> total 50_450!
	now = now.Add(15 * time.Second)
	snaps, err := collector.CollectOnce(ctx)
	require.NoError(t, err)
	for _, sn := range snaps {
		if sn.NodeName == "node-upgrade" {
			assert.Zero(t, sn.ActiveUsers, "upgrade seed tick must not report historical users as active")
		}
	}
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(50450), gotSub.TrafficUsedBytes, "rolling upgrade must NOT double-bill historical 50_000 bytes")

	// Cycle 3: node1 advances by +600 -> bills exact +600 (= 51_050).
	now = now.Add(15 * time.Second)
	n1Mu.Lock()
	n1Totals = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 20200, DownlinkBytes: 30400}}
	n1Mu.Unlock()
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(51050), gotSub.TrafficUsedBytes)

	// Cycle 4: simulate graceful waygated shutdown right after fetching snapshots (+400 on node1),
	// followed by a fresh Collector restart with unchanged Xray counters -> must flush once and NOT duplicate.
	now = now.Add(15 * time.Second)
	n1Mu.Lock()
	n1Totals = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 20400, DownlinkBytes: 30600}}
	n1Mu.Unlock()

	shutCtx, cancelShut := context.WithCancel(ctx)
	shutdownFetcher := &cancelAfterFetchWrapper{
		inner:  syncer,
		cancel: cancelShut,
	}
	shutCollector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: clock},
		shutdownFetcher,
		&storeSampleAdapter{st: st},
		syncer,
		nil,
	)
	require.NoError(t, err)
	_, err = shutCollector.CollectOnce(shutCtx)
	require.ErrorIs(t, err, context.Canceled)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(51450), gotSub.TrafficUsedBytes, "shutdown flush must atomically commit delta + baseline")

	// Fresh poll after waygated restart sees identical Xray totals -> delta = 0, no duplication!
	now = now.Add(15 * time.Second)
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(51450), gotSub.TrafficUsedBytes, "post-shutdown restart must not duplicate flushed traffic")
}

func TestCumulativeTrafficNetworkFailureRetryAndFreshNodeStopRace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 5*time.Second)
	require.NoError(t, err)

	var (
		mu             sync.Mutex
		failMetrics    bool
		stopBeforePoll bool
		totals         = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 1000, DownlinkBytes: 2000}}
	)

	srvCert, err := pki.IssueNodeCert(ca, "node-net-race", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, srvCert.CertPEM, srvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc(proto.PathHealth, func(w http.ResponseWriter, _ *http.Request) {
		proto.WriteJSON(w, http.StatusOK, proto.HealthResponse{
			AgentVersion:   "0.4.0",
			CoreType:       "xray",
			CoreRunning:    true,
			XrayRunning:    true,
			CoreConfigured: true,
			ActiveInbounds: []string{"client-v4"},
		})
	})
	mux.HandleFunc(proto.PathMetrics, func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		drop := failMetrics
		stopped := stopBeforePoll
		curTotals := append([]proto.UserTrafficDelta(nil), totals...)
		mu.Unlock()

		if drop {
			hj, ok := w.(http.Hijacker)
			if ok {
				if conn, _, herr := hj.Hijack(); herr == nil {
					_ = conn.Close()
					return
				}
			}
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if stopped {
			// Xray stopped between /health and /metrics on a fresh node: omits cumulative mode & error.
			proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
				Timestamp:   clock().Unix(),
				UserTraffic: []proto.UserTrafficDelta{},
			})
			return
		}
		proto.WriteJSON(w, http.StatusOK, proto.MetricsResponse{
			Timestamp:             clock().Unix(),
			UserTraffic:           []proto.UserTrafficDelta{},
			TrafficAccountingMode: proto.TrafficAccountingModeCumulative,
			CoreInstanceID:        "inv-net:55:1",
			UserTrafficTotals:     curTotals,
		})
	})

	ts := httptest.NewUnstartedServer(mux)
	ts.TLS = srvTLS.Clone()
	ts.TLS.MinVersion = tls.VersionTLS13
	ts.StartTLS()
	t.Cleanup(ts.Close)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)
	node := &store.Node{
		Name:                 "node-net-race",
		AgentAddr:            ts.Listener.Addr().String(),
		PublicIPv4:           "198.51.100.31",
		CoreType:             "xray",
		RealityMode:          "self_steal",
		RealitySNI:           "example.com",
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		DirectPort:           8443,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:            "alice/main",
		VLESSUUID:            testUUID(t),
		SubToken:             testSubToken(t),
		Status:               topology.UserStatusActive,
		TrafficResetStrategy: "none",
		CreatedAt:            now,
	})

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	collector, err := metrics.NewCollector(
		metrics.CollectorConfig{Clock: clock},
		syncer,
		&storeSampleAdapter{st: st},
		syncer,
		nil,
	)
	require.NoError(t, err)

	// 1. Fresh-node race: /health saw CoreRunning=true, then Xray stopped before /metrics.
	//    Must NOT mark needs_baseline_seed=1, so initial traffic on the next cycle is billed normally.
	mu.Lock()
	stopBeforePoll = true
	mu.Unlock()
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	_, hasState, err := st.GetNodeTrafficState(ctx, node.ID)
	require.NoError(t, err)
	assert.False(t, hasState, "empty stop-race poll on a fresh node must not set needs_baseline_seed")

	// 2. Xray comes up and sends 3000 bytes -> billed in full (not swallowed as seed).
	mu.Lock()
	stopBeforePoll = false
	mu.Unlock()
	now = now.Add(15 * time.Second)
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)
	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), gotSub.TrafficUsedBytes)

	// 3. Network drop mid-/agent/v1/metrics while traffic increases by +700 -> error returned, zero partial update.
	mu.Lock()
	failMetrics = true
	totals = []proto.UserTrafficDelta{{Email: "alice/main#c1", UplinkBytes: 1200, DownlinkBytes: 2500}}
	mu.Unlock()
	now = now.Add(15 * time.Second)
	_, err = collector.CollectOnce(ctx)
	require.Error(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), gotSub.TrafficUsedBytes)

	// 4. Network recovers -> next poll bills the exact missed +700 once (= 3700), with zero loss or duplication.
	mu.Lock()
	failMetrics = false
	mu.Unlock()
	now = now.Add(15 * time.Second)
	_, err = collector.CollectOnce(ctx)
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(3700), gotSub.TrafficUsedBytes)
}

type cancelAfterFetchWrapper struct {
	inner  metrics.SnapshotFetcher
	cancel context.CancelFunc
	once   sync.Once
}

func (w *cancelAfterFetchWrapper) ListNodes(ctx context.Context) ([]metrics.NodeTarget, error) {
	return w.inner.ListNodes(ctx)
}

func (w *cancelAfterFetchWrapper) FetchSnapshot(ctx context.Context, node metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	snap, err := w.inner.FetchSnapshot(ctx, node)
	if err == nil && node.Name == "node-upgrade" {
		w.once.Do(w.cancel)
	}
	return snap, err
}
