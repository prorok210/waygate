package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func int64Ptr(v int64) *int64 {
	return &v
}

func seedChainNode(t *testing.T, st *store.Store, box interface {
	EncryptString(string) (string, error)
}, name, addr, ipv4, ipv6, wgIP string, publishIPv6 bool) *store.Node {
	t.Helper()
	priv, pub, sid := testRealityKeyPair(t)
	enc, err := box.EncryptString(priv)
	require.NoError(t, err)

	n := &store.Node{
		Name:                 name,
		AgentAddr:            addr,
		PublicIPv4:           ipv4,
		PublicIPv6:           ipv6,
		PublishIPv6:          publishIPv6,
		WGIP:                 wgIP,
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           name + ".example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: enc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		HostLabelBase:        strings.ToUpper(name),
		ClientTransport:      topology.ClientTransportXHTTP,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(context.Background(), n))
	return n
}

func newTestPKIFactory(t *testing.T) (*pki.CA, *MTLSClientFactory) {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	dir := t.TempDir() + "/pki"
	require.NoError(t, pki.SaveCA(dir+"/ca.crt", dir+"/ca.key", ca))
	require.NoError(t, pki.SaveCertKey(dir+"/waygated.crt", dir+"/waygated.key", cliCert))

	factory, err := NewMTLSClientFactoryFromFiles(dir+"/ca.crt", dir+"/waygated.crt", dir+"/waygated.key", 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(factory.Close)
	return ca, factory
}

func TestTopologicalReconcileOrderThreeHopChain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	var orderMu sync.Mutex
	var applyOrder []string
	// Names intentionally sort entry < mid < exit so alphabetical vs reverse topo order is unmistakable.
	a1 := startRealMTLSAgent(t, ca, "entry-1", &orderMu, &applyOrder, "", clock)
	a2 := startRealMTLSAgent(t, ca, "mid-1", &orderMu, &applyOrder, "", clock)
	a3 := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)

	n1 := seedChainNode(t, st, box, "entry-1", a1.addr, "198.51.100.1", "", "10.250.0.1", false)
	n2 := seedChainNode(t, st, box, "mid-1", a2.addr, "198.51.100.2", "", "10.250.0.2", false)
	n3 := seedChainNode(t, st, box, "exit-1", a3.addr, "198.51.100.3", "", "10.250.0.3", false)

	ch := &store.Chain{
		Name:       "three-hop",
		Label:      "Three Hop",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, NodeID: &n3.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	require.NoError(t, syncer.ReconcileCluster(ctx))
	// Reverse topological order: downstream exit-1 -> mid-1 -> upstream entry-1.
	assert.Equal(t, []string{"exit-1", "mid-1", "entry-1"}, applyOrder)
}

func TestChainRoutingSigLiveSyncVsFullRestart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	aEntry := startRealMTLSAgent(t, ca, "edge-1", nil, nil, "", clock)
	aExit := startRealMTLSAgent(t, ca, "core-1", nil, nil, "", clock)

	nEntry := seedChainNode(t, st, box, "edge-1", aEntry.addr, "198.51.100.10", "", "", false)
	nExit := seedChainNode(t, st, box, "core-1", aExit.addr, "198.51.100.20", "", "", false)

	// Two chains sharing entry node + port 443 -> cPrimary (lower ID) is default on inbound, cSecondary adds routing rules!
	cPrimary := &store.Chain{
		Name:       "primary-route",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nEntry.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	cSecondary := &store.Chain{
		Name:       "secondary-route",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &nEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &nExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, cPrimary))
	require.NoError(t, st.CreateChain(ctx, cSecondary))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	require.NoError(t, syncer.ReconcileCluster(ctx))
	restartsAfterInit := aEntry.runner.restartCount()

	// Create user bound only to cPrimary -> SyncUsersLive uses zero-restart AddUser (no Xray restart!).
	u1 := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u1))
	s1 := &store.Subscription{
		UserID:    u1.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, s1))
	require.NoError(t, st.SetSubscriptionChains(ctx, s1.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: s1.VLESSUUID},
	}))

	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsAfterInit, aEntry.runner.restartCount(), "primary chain user bind must stay zero-restart")
	assert.NotEmpty(t, aEntry.grpc.snapshotCalls())

	// Bind user to cSecondary (same (edge-1, 443)) -> changes ComputeNodeChainRoutingSig -> queued in PendingChanges (no silent restart!).
	require.NoError(t, st.SetSubscriptionChains(ctx, s1.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: s1.VLESSUUID},
		{ChainID: cSecondary.ID, ClientUUID: testUUID(t)},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsAfterInit, aEntry.runner.restartCount(), "secondary chain binding must not silently restart")
	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pending.HasPending)
	require.Len(t, pending.Nodes, 1)
	assert.Equal(t, nEntry.ID, pending.Nodes[0].NodeID)

	applyRes, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, applyRes.AppliedCount)
	assert.Equal(t, restartsAfterInit+1, aEntry.runner.restartCount(), "explicit ApplyPendingChanges triggers safe restart for updated routing rules")
}

func TestProbeUpstreamOnNodeAndDynamicSnapshotWG0(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	// Real TLS 1.3 listener for IPv4 hop probe target.
	tlsAddr := startLocalTLS13Listener(t, ca, "hop2.example.com")
	_, tlsPortStr, err := parseHostPortForTest(tlsAddr)
	require.NoError(t, err)
	var tlsPort int
	_, err = fmt.Sscanf(tlsPortStr, "%d", &tlsPort)
	require.NoError(t, err)

	// Real plain TCP listener for wg0 hop probe target (10.250.0.3:8444).
	wgLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	wgDone := make(chan struct{})
	go func() {
		defer close(wgDone)
		for {
			c, aerr := wgLn.Accept()
			if aerr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	t.Cleanup(func() {
		_ = wgLn.Close()
		<-wgDone
	})
	var wgReachable atomic.Bool
	wgReachable.Store(true)

	transitProber := agent.NewTransitProber(agent.TransitProberConfig{
		AllowPrivateForTest: true,
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if addr == "10.250.0.3:8444" {
				if !wgReachable.Load() {
					return nil, errors.New("connection refused")
				}
				return (&net.Dialer{}).DialContext(dctx, "tcp", wgLn.Addr().String())
			}
			return (&net.Dialer{}).DialContext(dctx, network, addr)
		},
	})

	a1 := startRealMTLSAgentWithOptions(t, ca, "n1", clock, realMTLSAgentOptions{transitProber: transitProber})
	a2 := startRealMTLSAgentWithOptions(t, ca, "n2", clock, realMTLSAgentOptions{transitProber: transitProber})
	a3 := startRealMTLSAgentWithOptions(t, ca, "n3", clock, realMTLSAgentOptions{transitProber: transitProber})

	n1 := seedChainNode(t, st, box, "n1", a1.addr, "127.0.0.1", "", "10.250.0.1", false)
	n2 := seedChainNode(t, st, box, "n2", a2.addr, "127.0.0.1", "", "10.250.0.2", false)
	n2.TransitPort = tlsPort
	require.NoError(t, st.UpdateNode(ctx, n2))
	n3 := seedChainNode(t, st, box, "n3", a3.addr, "198.51.100.3", "", "10.250.0.3", false)
	n3.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, n3))

	// Chain with ipv4 hop n1->n2 (TLS listener up) + wg0 hop n2->n3 (re-enable n3 so snapshot probes n2->n3 wg0 cleanly).
	n3.Enabled = true
	n3.WGIP = "10.250.0.3"
	require.NoError(t, st.UpdateNode(ctx, n3))

	ch := &store.Chain{
		Name:       "mixed-transit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, NodeID: &n3.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	// Reconcile first so each node agent has valid Xray config, then inspect FetchNodeSnapshot!
	require.NoError(t, syncer.ReconcileCluster(ctx))

	// n1 probes n2 over ipv4 (TLS 1.3 listener at 127.0.0.1:tlsPort succeeds).
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Enabled: n1.Enabled})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK, "ipv4 edge to reachable TLS listener must succeed: %s", snap1.Error)

	// n2 has outgoing wg0 edge to n3 (10.250.0.3:8444) -> real TCP probe succeeds when reachable and fails closed when down.
	snap2, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: n2.Enabled})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK, "wg0 edge to reachable plain TCP listener must stay TransitOK: %s", snap2.Error)

	wgReachable.Store(false)
	snap2Down, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: n2.Enabled})
	require.NoError(t, err)
	assert.False(t, snap2Down.TransitOK, "wg0 edge to unreachable TCP listener must report TransitOK=false")

	// ProbeUpstreamOnNode fails closed when target node is disabled.
	n3.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, n3))
	_, err = syncer.ProbeUpstreamOnNode(ctx, n3.ID, json.RawMessage(`{"tag":"t","protocol":"freedom"}`), "", 2*time.Second)
	require.ErrorIs(t, err, ErrNodeDisabled)
}

func TestTrafficAggregationMultiHopChainsNoDoubleCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	a1 := startRealMTLSAgent(t, ca, "n1", nil, nil, "", clock)
	a2 := startRealMTLSAgent(t, ca, "n2", nil, nil, "", clock)
	n1 := seedChainNode(t, st, box, "n1", a1.addr, "198.51.100.1", "", "", false)
	n2 := seedChainNode(t, st, box, "n2", a2.addr, "198.51.100.2", "", "", false)

	u := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:            u.ID,
		Name:              "mac",
		XrayEmail:         "alice/mac",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            topology.UserStatusActive,
		TrafficLimitBytes: 10000,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))

	// Entry node emits #c1 and #c2 per-chain deltas; hop-1 node emits transit-c2/egress-c2 which must be ignored!
	a1.grpc.setTraffic([]proto.UserTrafficDelta{
		{Email: "alice/mac#c1", UplinkBytes: 100, DownlinkBytes: 400},
		{Email: "alice/mac#c2", UplinkBytes: 200, DownlinkBytes: 300},
		{Email: "chain-1-hop1", UplinkBytes: 9999, DownlinkBytes: 9999},
	})
	a2.grpc.setTraffic([]proto.UserTrafficDelta{
		{Email: "transit-c2", UplinkBytes: 500, DownlinkBytes: 500},
		{Email: "egress-c2", UplinkBytes: 500, DownlinkBytes: 500},
	})

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)

	require.NoError(t, syncer.ApplyNodeTraffic(ctx, clock().Unix(), []metrics.NodeTrafficSnapshot{
		{
			NodeID: n1.ID,
			Mode:   metrics.TrafficAccountingModeLegacy,
			Counters: []metrics.TrafficDelta{
				{Username: "alice/mac#c1", UploadBytes: 100, DownloadBytes: 400},
				{Username: "alice/mac#c2", UploadBytes: 200, DownloadBytes: 300},
				{Username: "chain-1-hop1", UploadBytes: 9999, DownloadBytes: 9999},
			},
		},
		{
			NodeID: n2.ID,
			Mode:   metrics.TrafficAccountingModeLegacy,
			Counters: []metrics.TrafficDelta{
				{Username: "transit-c2", UploadBytes: 500, DownloadBytes: 500},
				{Username: "egress-c2", UploadBytes: 500, DownloadBytes: 500},
			},
		},
	}))

	updated, err := st.GetSubscriptionByID(ctx, subRec.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), updated.TrafficUsedBytes, "must sum #c1 (500) + #c2 (500) without counting transit-*/egress-*/chain-*")
	_ = n1
	_ = n2
}

func TestSubProviderBuildsChainEndpointsWithClientUUIDAndIPv6(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	n1 := seedChainNode(t, st, box, "eu-edge", "10.250.0.1:9223", "198.51.100.1", "2001:db8::1", "", true)
	ch := &store.Chain{
		Name:       "eu-direct",
		Label:      "EU Direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	u := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	chainClientUUID := testUUID(t)
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: chainClientUUID},
	}))

	provider, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "sub",
	})
	require.NoError(t, err)

	got, err := provider.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	assert.Equal(t, sub.StatusActive, got.Status)
	// PublishIPv6=true emits both IPv4 and IPv6 endpoints carrying chainClientUUID!
	require.Len(t, got.Endpoints, 2)
	for _, ep := range got.Endpoints {
		assert.Equal(t, chainClientUUID, ep.ClientUUID)
	}
	assert.Equal(t, "198.51.100.1", got.Endpoints[0].Host)
	assert.Equal(t, "2001:db8::1", got.Endpoints[1].Host)
}

func parseHostPortForTest(addr string) (string, string, error) {
	u, err := url.Parse("https://" + addr)
	if err != nil {
		return "", "", err
	}
	return u.Hostname(), u.Port(), nil
}

func TestZeroChainUniversalNodeReconcileSyncDriftAndSnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC) }

	aNode1 := startRealMTLSAgent(t, ca, "node-dual", nil, nil, "", clock)
	aNode2 := startRealMTLSAgent(t, ca, "node-wg0", nil, nil, "", clock)

	n1 := seedChainNode(t, st, box, "node-dual", aNode1.addr, "198.51.100.1", "2001:db8::1", "10.250.0.1", true)
	n2 := seedChainNode(t, st, box, "node-wg0", aNode2.addr, "", "", "10.250.0.2", false)

	// Disabled node with 0 chains must be ignored cleanly.
	nDisabled := seedChainNode(t, st, box, "node-disabled", "127.0.0.1:19999", "203.0.113.99", "", "", false)
	nDisabled.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, nDisabled))

	u := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "laptop",
		XrayEmail: "alice/laptop",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	// ReconcileCluster, SyncNode, SyncUsersLive, RestartNode, ReconcileDrift must all succeed with 0 chains.
	require.NoError(t, syncer.ReconcileCluster(ctx))

	gotN1, err := st.GetNodeByID(ctx, n1.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, gotN1.LastConfigHash)
	assert.Empty(t, gotN1.LastError)

	gotN2, err := st.GetNodeByID(ctx, n2.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, gotN2.LastConfigHash)
	assert.Empty(t, gotN2.LastError)

	// Verify 0-chain config hash matches 1-disabled-chain config hash byte-for-byte.
	loaded, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	disabledChainState := loaded.state
	disabledChainState.Chains = []topology.ChainConfig{
		{
			ID:         99,
			Name:       "disabled",
			EgressMode: topology.ChainModeDirect,
			Enabled:    false,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: n1.ID}},
		},
	}
	_, expectedHashN1, _, err := renderNodeConfig(disabledChainState, n1.Name)
	require.NoError(t, err)
	_, expectedHashN2, _, err := renderNodeConfig(disabledChainState, n2.Name)
	require.NoError(t, err)
	assert.Equal(t, expectedHashN1, gotN1.LastConfigHash)
	assert.Equal(t, expectedHashN2, gotN2.LastConfigHash)

	syncedHash, err := syncer.SyncNode(ctx, n2.ID)
	require.NoError(t, err)
	assert.Equal(t, expectedHashN2, syncedHash)

	require.NoError(t, syncer.SyncUsersLive(ctx))
	_, err = syncer.RestartNode(ctx, n2.ID)
	require.NoError(t, err)
	require.NoError(t, syncer.ReconcileDrift(ctx))

	// Snapshot reports TransitOK=true while Xray is running, TransitOK=false when stopped.
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap1.XrayUp)
	assert.True(t, snap1.TransitOK)

	aNode2.runner.setRunning(false)
	snap2Down, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: true})
	require.NoError(t, err)
	assert.False(t, snap2Down.XrayUp)
	assert.False(t, snap2Down.TransitOK)

	// Drift recovers stopped Xray cleanly.
	aNode2.runner.recoverOnRestart = true
	require.NoError(t, syncer.ReconcileDrift(ctx))
	snap2Recovered, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap2Recovered.XrayUp)
	assert.True(t, snap2Recovered.TransitOK)

	// SubProvider emits 0 endpoints at 0 chains.
	provider, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "sub",
	})
	require.NoError(t, err)
	profile, err := provider.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	assert.Empty(t, profile.Endpoints)
}

func TestZeroChainDeterministicOrderingAndDriftIsolation(t *testing.T) {
	t.Parallel()
	t.Run("collectEnabledTopoNodes deterministic ordering without chains", func(t *testing.T) {
		storeNodes := []store.Node{
			{ID: 10, Name: "u-b", Enabled: true},
			{ID: 14, Name: "disabled", Enabled: false},
			{ID: 15, Name: "u-a", Enabled: true},
			{ID: 18, Name: "u-a", Enabled: true},
		}
		stateNodes := []topology.NodeConfig{
			{ID: 10, Name: "u-b", Enabled: true},
			{ID: 14, Name: "disabled", Enabled: false},
			{ID: 15, Name: "u-a", Enabled: true},
			{ID: 18, Name: "u-a", Enabled: true},
		}
		ordered := collectEnabledTopoNodes(storeNodes, stateNodes, nil)
		var gotNames []string
		for _, n := range ordered {
			gotNames = append(gotNames, fmt.Sprintf("%s:%d", n.Name, n.ID))
		}
		assert.Equal(t, []string{
			"u-a:15",
			"u-a:18",
			"u-b:10",
		}, gotNames)
	})

	t.Run("ReconcileCluster pushes deterministically and aborts cleanly on failure", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		n1 := seedChainNode(t, st, box, "a-node", "127.0.0.1:19223", "198.51.100.1", "", "10.250.0.7", false)
		n2 := seedChainNode(t, st, box, "b-node", "127.0.0.1:19224", "198.51.100.2", "", "10.250.0.8", false)
		n3 := seedChainNode(t, st, box, "c-node", "127.0.0.1:19225", "198.51.100.3", "", "10.250.0.9", false)
		// Chain c-node -> b-node -> a-node creates strict DAG waves: [a-node] -> [b-node] -> [c-node].
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "c-b-a-order",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: &n3.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
				{HopOrder: 2, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))

		factory := NewMockAgentClientFactory(t)
		c1 := NewMockAgentClient(t)
		c2 := NewMockAgentClient(t)
		c3 := NewMockAgentClient(t)

		var orderMu sync.Mutex
		var order []string
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n1.ID })).Return(c1, nil).Twice()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n2.ID })).Return(c2, nil).Twice()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n3.ID })).Return(c3, nil).Once()

		// First run: all 3 succeed in DAG wave order a-node -> b-node -> c-node.
		c1.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			orderMu.Lock()
			order = append(order, "a-node")
			orderMu.Unlock()
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Twice()
		c2.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			orderMu.Lock()
			order = append(order, "b-node")
			callCount := len(order)
			orderMu.Unlock()
			if callCount > 3 {
				return &proto.ApplyConfigResponse{Applied: false, Error: "b-node failed"}, nil
			}
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Twice()
		c3.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			orderMu.Lock()
			order = append(order, "c-node")
			orderMu.Unlock()
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		require.NoError(t, syncer.ReconcileCluster(ctx))
		assert.Equal(t, []string{"a-node", "b-node", "c-node"}, order)

		// Second run: simulate stopped Xray cores so ReconcileCluster pushes again;
		// b-node fails in Wave 1 -> Wave 2 must skip upstream c-node cleanly!
		c1.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: false}, nil).Once()
		c2.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: false}, nil).Once()
		err = syncer.ReconcileCluster(ctx)
		require.ErrorIs(t, err, ErrConfigApplyFailed)
		assert.Equal(t, []string{"a-node", "b-node", "c-node", "a-node", "b-node"}, order)
	})

	t.Run("ReconcileDrift isolates one node failure from another node recovery", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		n1 := seedChainNode(t, st, box, "node-a", "127.0.0.1:19226", "198.51.100.10", "", "10.250.0.10", false)
		n2 := seedChainNode(t, st, box, "node-b", "127.0.0.1:19227", "198.51.100.11", "", "10.250.0.11", false)
		n3 := seedChainNode(t, st, box, "node-c", "127.0.0.1:19228", "198.51.100.12", "", "10.250.0.12", false)

		factory := NewMockAgentClientFactory(t)
		c1 := NewMockAgentClient(t)
		c2 := NewMockAgentClient(t)
		c3 := NewMockAgentClient(t)

		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n1.ID })).Return(c1, nil).Once()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n2.ID })).Return(c2, nil).Once()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n3.ID })).Return(c3, nil).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		loaded, err := syncer.loadClusterState(ctx, true, 0)
		require.NoError(t, err)
		_, n1Hash, _, err := renderNodeConfig(loaded.state, n1.Name)
		require.NoError(t, err)
		_, n3Hash, _, err := renderNodeConfig(loaded.state, n3.Name)
		require.NoError(t, err)

		c1.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, ConfigHash: n1Hash}, nil).Once()

		bErr := errors.New("node-b agent unreachable")
		c2.EXPECT().Health(mock.Anything).Return(nil, bErr).Once()

		c3.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: false, ConfigHash: n3Hash}, nil).Once()
		c3.EXPECT().RestartXray(mock.Anything).Return(&proto.RestartResponse{Restarted: true, XrayVersion: "25.5.1"}, nil).Once()

		err = syncer.ReconcileDrift(ctx)
		require.Error(t, err)
		require.ErrorIs(t, err, bErr)

		gotNode, err := st.GetNodeByID(ctx, n3.ID)
		require.NoError(t, err)
		assert.Equal(t, n3Hash, gotNode.LastConfigHash, "independent node must still recover even if another node fails drift")
	})
}

func seedTestGateway(t *testing.T, st *store.Store, box interface {
	EncryptString(string) (string, error)
}, name, rawURI string) *store.ExternalGateway {
	t.Helper()
	parsed, err := upstream.ParseAndValidate(rawURI, upstream.ValidateOptions{})
	require.NoError(t, err)
	enc, err := box.EncryptString(parsed.NormalizedConfig)
	require.NoError(t, err)
	gw := &store.ExternalGateway{
		Name:      name,
		Protocol:  parsed.Protocol,
		ConfigEnc: enc,
	}
	require.NoError(t, st.CreateExternalGateway(context.Background(), gw))
	return gw
}

type recordingTransitMockAgent struct {
	*MockAgentClient
	mu       sync.Mutex
	requests []proto.ProbeTransitRequest
}

func (r *recordingTransitMockAgent) ProbeTransit(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	r.mu.Lock()
	r.requests = append(r.requests, req)
	r.mu.Unlock()
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 7}, nil
}

func (r *recordingTransitMockAgent) snapshotRequests() []proto.ProbeTransitRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]proto.ProbeTransitRequest, len(r.requests))
	copy(out, r.requests)
	return out
}

func TestPolymorphicGatewayChainReconcileAndRoutingSigParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 3, 12, 0, 0, 0, time.UTC) }

	var orderMu sync.Mutex
	var applyOrder []string
	// Names intentionally sort entry-1 < exit-1 so reverse topological order across Gw1 is unmistakable.
	aEntry := startRealMTLSAgent(t, ca, "entry-1", &orderMu, &applyOrder, "", clock)
	aExit := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)

	nEntry := seedChainNode(t, st, box, "entry-1", aEntry.addr, "198.51.100.10", "", "10.250.0.10", false)
	nExit := seedChainNode(t, st, box, "exit-1", aExit.addr, "198.51.100.20", "", "10.250.0.20", false)

	gw1 := seedTestGateway(t, st, box, "gw-1", "socks5://u1:p1@203.0.113.55:1080#GW1")
	gw2 := seedTestGateway(t, st, box, "gw-2", "vless://11111111-2222-4333-8444-555555555555@203.0.113.56:443?type=tcp&security=tls&sni=gw2.example.com#GW2")

	cPrimary := &store.Chain{
		Name:       "node-gw-node",
		Label:      "Node Gw Node",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	cSecondary := &store.Chain{
		Name:       "node-gw1-gw2",
		Label:      "Node Gw1 Gw2",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindGateway, GatewayID: &gw2.ID, TransitFamily: topology.TransitFamilyAuto},
		},
	}
	require.NoError(t, st.CreateChain(ctx, cPrimary))
	require.NoError(t, st.CreateChain(ctx, cSecondary))

	uSec := &store.User{Username: "bob", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, uSec))
	sSec := &store.Subscription{
		UserID:    uSec.ID,
		Name:      "laptop",
		XrayEmail: "bob/laptop",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, sSec))
	require.NoError(t, st.SetSubscriptionChains(ctx, sSec.ID, []store.SubscriptionChain{
		{ChainID: cSecondary.ID, ClientUUID: testUUID(t)},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		Clock:           clock,
	})
	require.NoError(t, err)

	require.NoError(t, syncer.ReconcileCluster(ctx))
	// TopologicalNodeOrder skips gw-1 and orders exit-1 before entry-1.
	assert.Equal(t, []string{"exit-1", "entry-1"}, applyOrder)

	// Verify entry-1 Xray config contains gw-c<id>-h* and dialerProxy links.
	var entryCfg xray.Config
	require.NoError(t, json.Unmarshal(aEntry.runner.lastConfig(), &entryCfg))
	dialerByTag := map[string]string{}
	for _, rawOut := range entryCfg.Outbounds {
		var ob struct {
			Tag            string `json:"tag"`
			StreamSettings *struct {
				Sockopt *struct {
					DialerProxy string `json:"dialerProxy"`
				} `json:"sockopt"`
			} `json:"streamSettings"`
		}
		require.NoError(t, json.Unmarshal(rawOut, &ob))
		var dp string
		if ob.StreamSettings != nil && ob.StreamSettings.Sockopt != nil {
			dp = ob.StreamSettings.Sockopt.DialerProxy
		}
		dialerByTag[ob.Tag] = dp
	}
	gwPrimaryTag := fmt.Sprintf("gw-c%d-h1", cPrimary.ID)
	hopPrimaryTag := fmt.Sprintf("hop-c%d-h2", cPrimary.ID)
	gwSecTag1 := fmt.Sprintf("gw-c%d-h1", cSecondary.ID)
	gwSecTag2 := fmt.Sprintf("gw-c%d-h2", cSecondary.ID)
	assert.Contains(t, dialerByTag, gwPrimaryTag)
	assert.Equal(t, gwPrimaryTag, dialerByTag[hopPrimaryTag])
	assert.Contains(t, dialerByTag, gwSecTag1)
	assert.Equal(t, gwSecTag1, dialerByTag[gwSecTag2])

	// Verify ComputeNodeChainRoutingSig parity between decryptSecrets=true and decryptSecrets=false.
	loadedTrue, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	loadedFalse, err := syncer.loadClusterState(ctx, false, 0)
	require.NoError(t, err)
	sigOpts := topology.CompileOptions{ResolveNodeParser: driver.DefaultRegistry().NodeParserResolver()}
	sigTrue := topology.ComputeNodeChainRoutingSigWithOptions(loadedTrue.state, nEntry.Name, sigOpts)
	sigFalse := topology.ComputeNodeChainRoutingSigWithOptions(loadedFalse.state, nEntry.Name, sigOpts)
	assert.NotEmpty(t, sigTrue)
	assert.Equal(t, sigTrue, sigFalse)

	// Adding a user bound only to cPrimary keeps secondary routing sig identical -> zero Xray restarts.
	restartsBefore := aEntry.runner.restartCount()
	uPri := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, uPri))
	sPri := &store.Subscription{
		UserID:    uPri.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, sPri))
	require.NoError(t, st.SetSubscriptionChains(ctx, sPri.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: sPri.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsBefore, aEntry.runner.restartCount())
}

func TestDriftReconcileSkipsUpstreamAcrossGatewayHop(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	nA := seedChainNode(t, st, box, "node-a", "127.0.0.1:19401", "198.51.100.1", "", "10.250.0.1", false)
	nB := seedChainNode(t, st, box, "node-b", "127.0.0.1:19402", "198.51.100.2", "", "10.250.0.2", false)
	gw := seedTestGateway(t, st, box, "gw-mid", "socks5://u1:p1@203.0.113.55:1080#MidGW")

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "a-gw-b",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	factory := NewMockAgentClientFactory(t)
	cB := NewMockAgentClient(t)
	// node-b runs first in reverse topo order and fails; node-a must be skipped without calling ClientForNode!
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == nB.ID })).Return(cB, nil).Once()
	bErr := errors.New("node-b health unreachable")
	cB.EXPECT().Health(mock.Anything).Return(nil, bErr).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)

	err = syncer.ReconcileDrift(ctx)
	require.Error(t, err)
	require.ErrorIs(t, err, bErr)
	assert.Contains(t, err.Error(), "skipping drift reconcile for node \"node-a\"")
}

func TestGraphTransitOKWithGatewayHops(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	newBaseNodesAndGateways := func(t *testing.T) (*store.Store, *crypto.Box, *store.Node, *store.Node, *store.ExternalGateway, *store.ExternalGateway) {
		t.Helper()
		st := openTestStore(t)
		box := testCryptoBox(t)
		nA := seedChainNode(t, st, box, "node-a", "127.0.0.1:19501", "198.51.100.1", "", "10.250.0.1", false)
		nB := seedChainNode(t, st, box, "node-b", "127.0.0.1:19502", "198.51.100.2", "", "10.250.0.2", false)
		gw1 := seedTestGateway(t, st, box, "gw-1", "socks5://u1:p1@203.0.113.55:1080#GW1")
		gw2 := seedTestGateway(t, st, box, "gw-2", "vless://11111111-2222-4333-8444-555555555555@203.0.113.56:443?type=tcp&security=tls&sni=gw2.example.com#GW2")
		return st, box, nA, nB, gw1, gw2
	}

	makeAgent := func(t *testing.T, nA *store.Node) (*MockAgentClientFactory, *recordingTransitMockAgent) {
		t.Helper()
		factory := NewMockAgentClientFactory(t)
		base := NewMockAgentClient(t)
		rec := &recordingTransitMockAgent{MockAgentClient: base}
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == nA.ID })).Return(rec, nil).Once()
		base.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
			XrayRunning:    true,
			ActiveInbounds: []string{"client-v4", "client-p8445-v4"},
		}, nil).Once()
		base.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{Timestamp: 1700000000}, nil).Once()
		return factory, rec
	}

	t.Run("single gateway Node A -> Gw1 -> Node B uses DialerOutboundJSON", func(t *testing.T) {
		st, box, nA, nB, gw1, _ := newBaseNodesAndGateways(t)
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "single-gw",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))
		factory, rec := makeAgent(t, nA)
		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: nA.ID, Name: nA.Name, Enabled: true})
		require.NoError(t, err)
		assert.True(t, snap.TransitOK)
		reqs := rec.snapshotRequests()
		require.Len(t, reqs, 1)
		assert.NotEmpty(t, reqs[0].DialerOutboundJSON)
		assert.Empty(t, reqs[0].DialerChainJSON)
		assert.Contains(t, string(reqs[0].DialerOutboundJSON), "203.0.113.55")
	})

	t.Run("multi-gateway Node A -> Gw1 -> Gw2 -> Node B preserves hop order in DialerChainJSON", func(t *testing.T) {
		st, box, nA, nB, gw1, gw2 := newBaseNodesAndGateways(t)
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "multi-gw",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindGateway, GatewayID: &gw2.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 3, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))
		factory, rec := makeAgent(t, nA)
		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: nA.ID, Name: nA.Name, Enabled: true})
		require.NoError(t, err)
		assert.True(t, snap.TransitOK)
		reqs := rec.snapshotRequests()
		require.Len(t, reqs, 1)
		assert.Empty(t, reqs[0].DialerOutboundJSON)
		require.Len(t, reqs[0].DialerChainJSON, 2)
		assert.Contains(t, string(reqs[0].DialerChainJSON[0]), "203.0.113.55")
		assert.Contains(t, string(reqs[0].DialerChainJSON[1]), "203.0.113.56")
	})

	t.Run("trailing gateway Node A -> Gw1 does not false-fail TransitOK", func(t *testing.T) {
		st, box, nA, _, gw1, _ := newBaseNodesAndGateways(t)
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "trailing-gw",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
			},
		}))
		factory, rec := makeAgent(t, nA)
		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: nA.ID, Name: nA.Name, Enabled: true})
		require.NoError(t, err)
		assert.True(t, snap.TransitOK)
		assert.Empty(t, rec.snapshotRequests())
	})

	t.Run("direct Node A -> Node B and gateway-assisted Node A -> Gw1 -> Node B are not deduplicated", func(t *testing.T) {
		st, box, nA, nB, gw1, _ := newBaseNodesAndGateways(t)
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "direct-ab",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "gw-ab",
			EntryPort:  8445,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))
		factory, rec := makeAgent(t, nA)
		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: nA.ID, Name: nA.Name, Enabled: true})
		require.NoError(t, err)
		assert.True(t, snap.TransitOK)
		reqs := rec.snapshotRequests()
		require.Len(t, reqs, 2)
		hasDirect := false
		hasDialer := false
		for _, r := range reqs {
			if len(r.DialerOutboundJSON) == 0 && len(r.DialerChainJSON) == 0 {
				hasDirect = true
			}
			if len(r.DialerOutboundJSON) > 0 {
				hasDialer = true
			}
		}
		assert.True(t, hasDirect)
		assert.True(t, hasDialer)
	})

	t.Run("corrupt gateway fails closed with TransitOK=false", func(t *testing.T) {
		st, box, nA, nB, gw1, _ := newBaseNodesAndGateways(t)
		gw1.ConfigEnc = "not-valid-ciphertext"
		require.NoError(t, st.UpdateExternalGateway(ctx, gw1))
		require.NoError(t, st.CreateChain(ctx, &store.Chain{
			Name:       "corrupt-gw",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			},
		}))
		factory, rec := makeAgent(t, nA)
		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		snap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: nA.ID, Name: nA.Name, Enabled: true})
		require.NoError(t, err)
		assert.False(t, snap.TransitOK)
		assert.Empty(t, rec.snapshotRequests())
	})

	t.Run("wg0 immediately after gateway fails closed with TransitOK=false", func(t *testing.T) {
		st, box, nA, nB, gw1, _ := newBaseNodesAndGateways(t)
		tgts, ok := collectGraphOutgoingProbeTargets(nA.ID, []store.Chain{
			{
				ID:         99,
				Enabled:    true,
				EgressMode: topology.ChainModeDirect,
				Hops: []store.ChainHop{
					{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
					{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: testUUID(t)},
				},
			},
		}, []store.Node{*nA, *nB})
		assert.False(t, ok)
		assert.Empty(t, tgts)
		_ = st
		_ = box
	})
}

func TestHasEntryAndTransitInboundHelpers(t *testing.T) {
	t.Parallel()
	// Entry port 0 accepts unified "client" as well as legacy "client-v4"/"client-v6".
	assert.True(t, hasEntryInboundForPort([]string{"api", "client"}, 0))
	assert.True(t, hasEntryInboundForPort([]string{"client-v4"}, 0))
	assert.True(t, hasEntryInboundForPort([]string{"client-v6"}, 0))
	assert.False(t, hasEntryInboundForPort([]string{"client-p4443", "transit"}, 0))

	// Custom entry port accepts unified "client-p<port>" as well as legacy "-v4"/"-v6".
	assert.True(t, hasEntryInboundForPort([]string{"client-p4443"}, 4443))
	assert.True(t, hasEntryInboundForPort([]string{"client-p4443-v4"}, 4443))
	assert.True(t, hasEntryInboundForPort([]string{"client-p4443-v6"}, 4443))
	assert.False(t, hasEntryInboundForPort([]string{"client", "client-p8445"}, 4443))

	// Explicit entry_port 443 maps to client/client-v4/client-v6 (same as entry_port 0) on both sni_mux and regular nodes.
	assert.True(t, hasEntryInboundForPort([]string{"client"}, 443))
	assert.True(t, hasEntryInboundForPort([]string{"client-v4", "client-v6"}, 443))
	assert.True(t, hasEntryInboundForPort([]string{"client-v4"}, 443))
	assert.True(t, hasEntryInboundForPort([]string{"client-v6"}, 443))
	assert.False(t, hasEntryInboundForPort([]string{"client-p443"}, 443))
	assert.False(t, hasEntryInboundForPort([]string{"client-p443-v4"}, 443))
	assert.True(t, hasEntryInboundForPort([]string{"client-p4443"}, 4443))

	// Transit family matching accepts unified "transit" for ipv4/""/ipv6, and preserves transit-v4/v6/wg.
	assert.True(t, hasTransitInboundForFamily([]string{"transit"}, ""))
	assert.True(t, hasTransitInboundForFamily([]string{"transit"}, topology.TransitFamilyIPv4))
	assert.True(t, hasTransitInboundForFamily([]string{"transit"}, topology.TransitFamilyIPv6))
	assert.False(t, hasTransitInboundForFamily([]string{"transit"}, topology.TransitFamilyWG0))

	assert.True(t, hasTransitInboundForFamily([]string{"transit-v4"}, ""))
	assert.True(t, hasTransitInboundForFamily([]string{"transit-v4"}, topology.TransitFamilyIPv4))
	assert.False(t, hasTransitInboundForFamily([]string{"transit-v4"}, topology.TransitFamilyIPv6))

	assert.True(t, hasTransitInboundForFamily([]string{"transit-v6"}, topology.TransitFamilyIPv6))
	assert.False(t, hasTransitInboundForFamily([]string{"transit-v6"}, topology.TransitFamilyIPv4))

	assert.True(t, hasTransitInboundForFamily([]string{"transit-wg"}, topology.TransitFamilyWG0))
	assert.False(t, hasTransitInboundForFamily([]string{"transit-wg"}, topology.TransitFamilyIPv4))
	assert.False(t, hasTransitInboundForFamily([]string{"transit", "transit-wg"}, "unknown"))
}

func TestReconcileClusterSkipsUnchangedAndUserOnlyDrift(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, factory := newTestPKIFactory(t)
	var orderMu sync.Mutex
	var applyOrder []string
	resetApplyOrder := func() {
		orderMu.Lock()
		applyOrder = nil
		orderMu.Unlock()
	}
	snapshotApplyOrder := func() []string {
		orderMu.Lock()
		defer orderMu.Unlock()
		return append([]string(nil), applyOrder...)
	}

	exitAgent := startRealMTLSAgent(t, ca, "exit-e1", &orderMu, &applyOrder, "", clock)
	relayAAgent := startRealMTLSAgent(t, ca, "relay-a", &orderMu, &applyOrder, "", clock)
	relayBAgent := startRealMTLSAgent(t, ca, "relay-b", &orderMu, &applyOrder, "", clock)

	exitNode := seedChainNode(t, st, box, "exit-e1", exitAgent.addr, "198.51.100.51", "", "10.250.0.51", false)
	relayA := seedChainNode(t, st, box, "relay-a", relayAAgent.addr, "192.0.2.51", "", "10.250.0.52", false)
	relayB := seedChainNode(t, st, box, "relay-b", relayBAgent.addr, "203.0.113.51", "", "10.250.0.53", false)

	chainA := &store.Chain{
		Name:       "chain-relay-a",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayA.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	chainB := &store.Chain{
		Name:       "chain-relay-b",
		EntryPort:  8445,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayB.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chainA))
	require.NoError(t, st.CreateChain(ctx, chainB))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice/default",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: chainA.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: chainB.ID, ClientUUID: alice.VLESSUUID},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Initial ReconcileCluster pushes all 3 nodes once.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.ElementsMatch(t, []string{"exit-e1", "relay-a", "relay-b"}, snapshotApplyOrder())
	exitRestarts := exitAgent.runner.restartCount()
	relayARestarts := relayAAgent.runner.restartCount()
	relayBRestarts := relayBAgent.runner.restartCount()
	assert.Equal(t, 1, exitRestarts)
	assert.Equal(t, 1, relayARestarts)
	assert.Equal(t, 1, relayBRestarts)

	// 2. Editing chain-relay-b on relay-b MUST restart ONLY relay-b; relay-a and exit-e1 stay untouched!
	resetApplyOrder()
	chainB.EntryPort = 8446
	require.NoError(t, st.UpdateChain(ctx, chainB))

	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.Equal(t, []string{"relay-b"}, snapshotApplyOrder(), "only relay-b should receive ApplyConfig when chain on relay-b changes")
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount(), "exit-e1 must not restart")
	assert.Equal(t, relayARestarts, relayAAgent.runner.restartCount(), "relay-a must not restart when relay-b chain changes")
	assert.Equal(t, relayBRestarts+1, relayBAgent.runner.restartCount(), "relay-b must restart after entry_port edit")
	relayBRestarts = relayBAgent.runner.restartCount()

	// 3. User-only drift on relay-a (same structuralHash, different fullHash):
	// ReconcileCluster must sync users live + push NoRestart=true with 0 Xray restarts.
	resetApplyOrder()
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob/default",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: chainA.ID, ClientUUID: bob.VLESSUUID},
	}))

	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.Equal(t, []string{"relay-a"}, snapshotApplyOrder())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayARestarts, relayAAgent.runner.restartCount(), "user-only drift must use NoRestart=true and cause 0 restarts on relay-a")
	assert.Equal(t, relayBRestarts, relayBAgent.runner.restartCount())
	assert.Contains(t, string(relayAAgent.runner.lastConfig()), topology.FormatChainUserEmail("bob/default", chainA.ID))
	assert.Contains(t, relayAAgent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("bob/default", chainA.ID))

	// 4. Cold-boot syncer (empty in-memory appliedNodes, persisted LastConfigHash in PostgreSQL)
	// must skip all config pushes and restarts when all running cores match LastConfigHash.
	resetApplyOrder()
	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(coldSyncer.Close)

	require.NoError(t, coldSyncer.ReconcileCluster(ctx))
	assert.Empty(t, snapshotApplyOrder(), "cold-boot ReconcileCluster must not push to already-converged running nodes")
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayARestarts, relayAAgent.runner.restartCount())
	assert.Equal(t, relayBRestarts, relayBAgent.runner.restartCount())

	// 5. Stopped core on relay-a must trigger restart ONLY on relay-a even when wireHash matches.
	resetApplyOrder()
	relayAAgent.runner.setRunning(false)
	relayAAgent.runner.recoverOnRestart = true

	require.NoError(t, coldSyncer.ReconcileCluster(ctx))
	assert.Equal(t, []string{"relay-a"}, snapshotApplyOrder())
	assert.Equal(t, exitRestarts, exitAgent.runner.restartCount())
	assert.Equal(t, relayARestarts+1, relayAAgent.runner.restartCount(), "stopped core on relay-a must be restarted")
	assert.Equal(t, relayBRestarts, relayBAgent.runner.restartCount())
}

func TestReconcileAndLiveSyncMixedEntryPort0And443NonMux(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	ca, factory := newTestPKIFactory(t)
	var orderMu sync.Mutex
	var applyOrder []string

	exitAgent := startRealMTLSAgent(t, ca, "exit-1", &orderMu, &applyOrder, "", clock)
	relayDualAgent := startRealMTLSAgent(t, ca, "relay-dual", &orderMu, &applyOrder, "", clock)
	relayV4Agent := startRealMTLSAgent(t, ca, "relay-v4", &orderMu, &applyOrder, "", clock)
	relayV6Agent := startRealMTLSAgent(t, ca, "relay-v6", &orderMu, &applyOrder, "", clock)

	exitNode := seedChainNode(t, st, box, "exit-1", exitAgent.addr, "198.51.100.60", "2001:db8::60", "10.250.0.60", false)
	relayDual := seedChainNode(t, st, box, "relay-dual", relayDualAgent.addr, "192.0.2.61", "2001:db8::61", "10.250.0.61", false)
	relayV4 := seedChainNode(t, st, box, "relay-v4", relayV4Agent.addr, "192.0.2.62", "", "10.250.0.62", false)
	relayV6 := seedChainNode(t, st, box, "relay-v6", relayV6Agent.addr, "", "2001:db8::63", "10.250.0.63", false)

	// Dual-stack non-sni_mux node with entry_port 0 (primary) and entry_port 443 (secondary).
	cDual0 := &store.Chain{
		Name:       "dual-port-0",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayDual.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	cDual443 := &store.Chain{
		Name:       "dual-port-443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayDual.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	// IPv4-only non-sni_mux node with entry_port 0 and entry_port 443.
	cV40 := &store.Chain{
		Name:       "v4-port-0",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayV4.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}
	cV4443 := &store.Chain{
		Name:       "v4-port-443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayV4.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	// IPv6-only non-sni_mux node with entry_port 0 and entry_port 443.
	cV60 := &store.Chain{
		Name:       "v6-port-0",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &relayV6.ID, TransitFamily: topology.TransitFamilyIPv6}},
	}
	cV6443 := &store.Chain{
		Name:       "v6-port-443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &relayV6.ID, TransitFamily: topology.TransitFamilyIPv6},
			{HopOrder: 1, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: testUUID(t)},
		},
	}
	for _, ch := range []*store.Chain{cDual0, cDual443, cV40, cV4443, cV60, cV6443} {
		require.NoError(t, st.CreateChain(ctx, ch))
	}

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: cDual0.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: cV40.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: cV60.ID, ClientUUID: alice.VLESSUUID},
	}))
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: cDual443.ID, ClientUUID: bob.VLESSUUID},
		{ChainID: cV4443.ID, ClientUUID: bob.VLESSUUID},
		{ChainID: cV6443.ID, ClientUUID: bob.VLESSUUID},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. ReconcileCluster converges all nodes with zero port 443 collisions.
	require.NoError(t, syncer.ReconcileCluster(ctx))

	dualRaw := string(relayDualAgent.runner.lastConfig())
	assert.Contains(t, dualRaw, `"tag":"client"`)
	assert.NotContains(t, dualRaw, `"client-p443`)
	assert.Contains(t, relayDualAgent.syncer.Snapshot()["client"], topology.FormatChainUserEmail("alice", cDual0.ID))
	assert.Contains(t, relayDualAgent.syncer.Snapshot()["client"], topology.FormatChainUserEmail("bob", cDual443.ID))

	v4Raw := string(relayV4Agent.runner.lastConfig())
	assert.Contains(t, v4Raw, `"tag":"client-v4"`)
	assert.NotContains(t, v4Raw, `"client-p443`)
	assert.Contains(t, relayV4Agent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("alice", cV40.ID))
	assert.Contains(t, relayV4Agent.syncer.Snapshot()["client-v4"], topology.FormatChainUserEmail("bob", cV4443.ID))

	v6Raw := string(relayV6Agent.runner.lastConfig())
	assert.Contains(t, v6Raw, `"tag":"client-v6"`)
	assert.NotContains(t, v6Raw, `"client-p443`)
	assert.Contains(t, relayV6Agent.syncer.Snapshot()["client-v6"], topology.FormatChainUserEmail("alice", cV60.ID))
	assert.Contains(t, relayV6Agent.syncer.Snapshot()["client-v6"], topology.FormatChainUserEmail("bob", cV6443.ID))

	// 2. Active inbound checks accept client / client-v4 / client-v6 for both entry_port 0 and 443.
	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	allNodes, err := st.ListNodes(ctx, store.NodeFilter{})
	require.NoError(t, err)
	assert.True(t, checkGraphNodeInboundsForCore(relayDual, chains, allNodes, []string{"api", "client"}))
	assert.False(t, checkGraphNodeInboundsForCore(relayDual, chains, allNodes, []string{"api", "client-p443"}))
	assert.True(t, checkGraphNodeInboundsForCore(relayV4, chains, allNodes, []string{"api", "client-v4"}))
	assert.True(t, checkGraphNodeInboundsForCore(relayV6, chains, allNodes, []string{"api", "client-v6"}))

	// 3. Live user sync on primary chain (entry_port 0) stays restart-free on shared "client" inbound.
	dualRestarts := relayDualAgent.runner.restartCount()
	carol := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "carol",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, carol.ID, []store.SubscriptionChain{
		{ChainID: cDual0.ID, ClientUUID: carol.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, dualRestarts, relayDualAgent.runner.restartCount(), "primary chain user add must stay restart-free")
	assert.Contains(t, relayDualAgent.syncer.Snapshot()["client"], topology.FormatChainUserEmail("carol", cDual0.ID))

	// 4. Adding a user on secondary chain (entry_port 443) surfaces in PendingChanges without silent restart,
	//    and explicit ApplyPendingChanges updates per-user routing rules on "client".
	dave := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "dave",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, dave.ID, []store.SubscriptionChain{
		{ChainID: cDual443.ID, ClientUUID: dave.VLESSUUID},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, dualRestarts, relayDualAgent.runner.restartCount(), "SyncUsersLive must not silently restart on secondary chain routing change")
	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pending.HasPending)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, dualRestarts+1, relayDualAgent.runner.restartCount(), "explicit ApplyPendingChanges refreshes routing rules")
	assert.Contains(t, string(relayDualAgent.runner.lastConfig()), topology.FormatChainUserEmail("dave", cDual443.ID))
	assert.Contains(t, relayDualAgent.syncer.Snapshot()["client"], topology.FormatChainUserEmail("dave", cDual443.ID))
}
