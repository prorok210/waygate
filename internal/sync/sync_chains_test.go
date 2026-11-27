package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
)

func seedChainNode(t *testing.T, st *store.Store, box interface {
	EncryptString(string) (string, error)
}, name, role, addr, ipv4, ipv6, wgIP string, publishIPv6 bool) *store.Node {
	t.Helper()
	priv, pub, sid := testRealityKeyPair(t)
	enc, err := box.EncryptString(priv)
	require.NoError(t, err)

	n := &store.Node{
		Name:                 name,
		Role:                 role,
		AgentAddr:            addr,
		PublicIPv4:           ipv4,
		PublicIPv6:           ipv6,
		PublishIPv6:          publishIPv6,
		WGIP:                 wgIP,
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           name + ".example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: enc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		HostLabelBase:        strings.ToUpper(name),
		ClientTransport:      xray.ClientTransportXHTTP,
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
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	var orderMu sync.Mutex
	var applyOrder []string
	// Names intentionally sort entry < mid < exit so alphabetical vs reverse topo order is unmistakable.
	a1 := startRealMTLSAgent(t, ca, "entry-1", xray.RoleNode, &orderMu, &applyOrder, "", clock)
	a2 := startRealMTLSAgent(t, ca, "mid-1", xray.RoleNode, &orderMu, &applyOrder, "", clock)
	a3 := startRealMTLSAgent(t, ca, "exit-1", xray.RoleNode, &orderMu, &applyOrder, "", clock)

	n1 := seedChainNode(t, st, box, "entry-1", xray.RoleNode, a1.addr, "198.51.100.1", "", "10.250.0.1", false)
	n2 := seedChainNode(t, st, box, "mid-1", xray.RoleNode, a2.addr, "198.51.100.2", "", "10.250.0.2", false)
	n3 := seedChainNode(t, st, box, "exit-1", xray.RoleNode, a3.addr, "198.51.100.3", "", "10.250.0.3", false)

	ch := &store.Chain{
		Name:       "three-hop",
		Label:      "Three Hop",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, NodeID: n3.ID, TransitFamily: xray.TransitFamilyWG0, TransitUUID: testUUID(t)},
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
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	aEntry := startRealMTLSAgent(t, ca, "edge-1", xray.RoleNode, nil, nil, "", clock)
	aExit := startRealMTLSAgent(t, ca, "core-1", xray.RoleNode, nil, nil, "", clock)

	nEntry := seedChainNode(t, st, box, "edge-1", xray.RoleNode, aEntry.addr, "198.51.100.10", "", "", false)
	nExit := seedChainNode(t, st, box, "core-1", xray.RoleNode, aExit.addr, "198.51.100.20", "", "", false)

	// Two chains sharing entry node + port 443 -> cPrimary (lower ID) is default on inbound, cSecondary adds routing rules!
	cPrimary := &store.Chain{
		Name:       "primary-route",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: nEntry.ID, TransitFamily: xray.TransitFamilyIPv4}},
	}
	cSecondary := &store.Chain{
		Name:       "secondary-route",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: nEntry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: nExit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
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
	u1 := &store.User{Username: "alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u1))
	s1 := &store.Subscription{
		UserID:    u1.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    xray.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, s1))
	require.NoError(t, st.SetSubscriptionChains(ctx, s1.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: s1.VLESSUUID},
	}))

	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsAfterInit, aEntry.runner.restartCount(), "primary chain user bind must stay zero-restart")
	assert.NotEmpty(t, aEntry.grpc.snapshotCalls())

	// Bind user to cSecondary (same (edge-1, 443)) -> changes ComputeNodeChainRoutingSig -> triggers full restart!
	require.NoError(t, st.SetSubscriptionChains(ctx, s1.ID, []store.SubscriptionChain{
		{ChainID: cPrimary.ID, ClientUUID: s1.VLESSUUID},
		{ChainID: cSecondary.ID, ClientUUID: testUUID(t)},
	}))
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, restartsAfterInit+1, aEntry.runner.restartCount(), "secondary chain binding alters routing rules and triggers safe restart")
}

func TestProbeUpstreamOnNodeAndDynamicSnapshotWG0(t *testing.T) {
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

	transitProber := agent.NewTransitProber(agent.TransitProberConfig{AllowPrivateForTest: true})

	a1 := startRealMTLSAgentWithOptions(t, ca, "n1", xray.RoleNode, clock, realMTLSAgentOptions{transitProber: transitProber})
	a2 := startRealMTLSAgentWithOptions(t, ca, "n2", xray.RoleExit, clock, realMTLSAgentOptions{transitProber: transitProber})
	a3 := startRealMTLSAgentWithOptions(t, ca, "n3", xray.RoleNode, clock, realMTLSAgentOptions{transitProber: transitProber})

	n1 := seedChainNode(t, st, box, "n1", xray.RoleNode, a1.addr, "127.0.0.1", "", "10.250.0.1", false)
	n2 := seedChainNode(t, st, box, "n2", xray.RoleExit, a2.addr, "127.0.0.1", "", "10.250.0.2", false)
	n2.TransitPort = tlsPort
	require.NoError(t, st.UpdateNode(ctx, n2))
	n3 := seedChainNode(t, st, box, "n3", xray.RoleNode, a3.addr, "198.51.100.3", "", "10.250.0.3", false)
	n3.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, n3))

	// Chain with ipv4 hop n1->n2 (TLS listener up) + wg0 hop n2->n3 (re-enable n3 so snapshot probes n2->n3 wg0 cleanly).
	n3.Enabled = true
	n3.WGIP = "10.250.0.3"
	require.NoError(t, st.UpdateNode(ctx, n3))

	ch := &store.Chain{
		Name:       "mixed-transit",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, NodeID: n3.ID, TransitFamily: xray.TransitFamilyWG0, TransitUUID: testUUID(t)},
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
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Role: n1.Role, Enabled: n1.Enabled})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK, "ipv4 edge to reachable TLS listener must succeed: %s", snap1.Error)

	// n2 has outgoing wg0 edge to n3 (no TLS listener needed for wg0) -> must NOT trigger false transit_down!
	snap2, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Role: n2.Role, Enabled: n2.Enabled})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK, "wg0 edge must skip TLS SNI probe and stay TransitOK: %s", snap2.Error)

	// ProbeUpstreamOnNode fails closed when target node is disabled.
	n3.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, n3))
	_, err = syncer.ProbeUpstreamOnNode(ctx, n3.ID, json.RawMessage(`{"tag":"t","protocol":"freedom"}`), "", 2*time.Second)
	require.ErrorIs(t, err, ErrNodeDisabled)
}

func TestTrafficAggregationMultiHopChainsNoDoubleCount(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	a1 := startRealMTLSAgent(t, ca, "n1", xray.RoleNode, nil, nil, "", clock)
	a2 := startRealMTLSAgent(t, ca, "n2", xray.RoleNode, nil, nil, "", clock)
	n1 := seedChainNode(t, st, box, "n1", xray.RoleNode, a1.addr, "198.51.100.1", "", "", false)
	n2 := seedChainNode(t, st, box, "n2", xray.RoleNode, a2.addr, "198.51.100.2", "", "", false)

	u := &store.User{Username: "alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:            u.ID,
		Name:              "mac",
		XrayEmail:         "alice/mac",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            xray.UserStatusActive,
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

	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, []metrics.TrafficDelta{
		{Username: "alice/mac#c1", UploadBytes: 100, DownloadBytes: 400},
		{Username: "alice/mac#c2", UploadBytes: 200, DownloadBytes: 300},
		{Username: "chain-1-hop1", UploadBytes: 9999, DownloadBytes: 9999},
	}, clock()))
	require.NoError(t, syncer.ApplyTrafficAndQuotas(ctx, []metrics.TrafficDelta{
		{Username: "transit-c2", UploadBytes: 500, DownloadBytes: 500},
		{Username: "egress-c2", UploadBytes: 500, DownloadBytes: 500},
	}, clock()))

	updated, err := st.GetSubscriptionByID(ctx, subRec.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), updated.TrafficUsedBytes, "must sum #c1 (500) + #c2 (500) without counting transit-*/egress-*/chain-*")
	_ = n1
	_ = n2
}

func TestSubProviderBuildsChainEndpointsWithClientUUIDAndIPv6(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	n1 := seedChainNode(t, st, box, "eu-edge", xray.RoleNode, "10.250.0.1:9223", "198.51.100.1", "2001:db8::1", "", true)
	ch := &store.Chain{
		Name:       "eu-direct",
		Label:      "EU Direct",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	u := &store.User{Username: "alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	chainClientUUID := testUUID(t)
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    xray.UserStatusActive,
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

func TestZeroChainRoleNodeReconcileSyncDriftAndSnapshot(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	ca, factory := newTestPKIFactory(t)
	clock := func() time.Time { return time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC) }

	aNode1 := startRealMTLSAgent(t, ca, "node-dual", xray.RoleNode, nil, nil, "", clock)
	aNode2 := startRealMTLSAgent(t, ca, "node-wg0", xray.RoleNode, nil, nil, "", clock)

	n1 := seedChainNode(t, st, box, "node-dual", xray.RoleNode, aNode1.addr, "198.51.100.1", "2001:db8::1", "10.250.0.1", true)
	n2 := seedChainNode(t, st, box, "node-wg0", xray.RoleNode, aNode2.addr, "", "", "10.250.0.2", false)

	// Disabled exit node with 0 chains must be ignored cleanly.
	nDisabled := seedChainNode(t, st, box, "exit-disabled", xray.RoleExit, "127.0.0.1:19999", "203.0.113.99", "", "", false)
	nDisabled.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, nDisabled))

	u := &store.User{Username: "alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "laptop",
		XrayEmail: "alice/laptop",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    xray.UserStatusActive,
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
	disabledChainState.Chains = []xray.ChainConfig{
		{
			ID:         99,
			Name:       "disabled",
			EgressMode: xray.ChainModeDirect,
			Enabled:    false,
			Hops:       []xray.ChainHopConfig{{HopOrder: 0, NodeID: n1.ID}},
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
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Role: n1.Role, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap1.XrayUp)
	assert.True(t, snap1.TransitOK)

	aNode2.runner.setRunning(false)
	snap2Down, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Role: n2.Role, Enabled: true})
	require.NoError(t, err)
	assert.False(t, snap2Down.XrayUp)
	assert.False(t, snap2Down.TransitOK)

	// Drift recovers stopped Xray cleanly.
	aNode2.runner.recoverOnRestart = true
	require.NoError(t, syncer.ReconcileDrift(ctx))
	snap2Recovered, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Role: n2.Role, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap2Recovered.XrayUp)
	assert.True(t, snap2Recovered.TransitOK)

	// SubProvider emits 0 endpoints at 0 chains with only RoleNode nodes.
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

func TestZeroChainMixedRolesDeterministicOrderingAndDriftIsolation(t *testing.T) {
	t.Run("collectSortedEnabledNodes strict weak ordering across 3 roles", func(t *testing.T) {
		nodes := []store.Node{
			{ID: 10, Name: "u-b", Role: xray.RoleNode, Enabled: true},
			{ID: 11, Name: "r-b", Role: xray.RoleRelay, Enabled: true},
			{ID: 12, Name: "u-empty", Role: "", Enabled: true},
			{ID: 13, Name: "e-b", Role: xray.RoleExit, Enabled: true},
			{ID: 14, Name: "disabled", Role: xray.RoleExit, Enabled: false},
			{ID: 15, Name: "u-a", Role: xray.RoleNode, Enabled: true},
			{ID: 16, Name: "r-a", Role: xray.RoleRelay, Enabled: true},
			{ID: 17, Name: "e-a", Role: xray.RoleExit, Enabled: true},
			{ID: 18, Name: "u-a", Role: xray.RoleNode, Enabled: true},
		}
		sorted := collectSortedEnabledNodes(nodes)
		var gotNames []string
		for _, n := range sorted {
			gotNames = append(gotNames, fmt.Sprintf("%s:%s:%d", n.Role, n.Name, n.ID))
		}
		assert.Equal(t, []string{
			"exit:e-a:17",
			"exit:e-b:13",
			"relay:r-a:16",
			"relay:r-b:11",
			"node:u-a:15",
			"node:u-a:18",
			"node:u-b:10",
			":u-empty:12",
		}, gotNames)
	})

	t.Run("ReconcileCluster pushes exit -> relay -> node and aborts cleanly on failure", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		exitNode, relayNode := seedMockClusterNodes(t, st, box)
		universalNode := seedChainNode(t, st, box, "node-mock", xray.RoleNode, "127.0.0.1:19225", "", "", "10.250.0.9", false)

		factory := NewMockAgentClientFactory(t)
		exitClient := NewMockAgentClient(t)
		relayClient := NewMockAgentClient(t)
		nodeClient := NewMockAgentClient(t)

		var order []string
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Twice()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Twice()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == universalNode.ID })).Return(nodeClient, nil).Once()

		// First run: all 3 succeed in order exit -> relay -> node.
		exitClient.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			order = append(order, "exit")
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Twice()
		relayClient.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			order = append(order, "relay")
			if len(order) > 3 {
				return &proto.ApplyConfigResponse{Applied: false, Error: "relay failed"}, nil
			}
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Twice()
		nodeClient.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			order = append(order, "node")
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Once()

		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		require.NoError(t, syncer.ReconcileCluster(ctx))
		assert.Equal(t, []string{"exit", "relay", "node"}, order)

		// Second run: relay fails -> must abort before pushing universalNode!
		err = syncer.ReconcileCluster(ctx)
		require.ErrorIs(t, err, ErrConfigApplyFailed)
		assert.Equal(t, []string{"exit", "relay", "node", "exit", "relay"}, order)
	})

	t.Run("ReconcileDrift isolates relay failure from universal node recovery", func(t *testing.T) {
		ctx := context.Background()
		st := openTestStore(t)
		box := testCryptoBox(t)
		exitNode, relayNode := seedMockClusterNodes(t, st, box)
		universalNode := seedChainNode(t, st, box, "node-drift", xray.RoleNode, "127.0.0.1:19226", "", "", "10.250.0.10", false)

		factory := NewMockAgentClientFactory(t)
		exitClient := NewMockAgentClient(t)
		relayClient := NewMockAgentClient(t)
		nodeClient := NewMockAgentClient(t)

		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Twice()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Once()
		factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == universalNode.ID })).Return(nodeClient, nil).Twice()

		syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
		require.NoError(t, err)

		loaded, err := syncer.loadClusterState(ctx, true, 0)
		require.NoError(t, err)
		_, exitHash, _, err := renderNodeConfig(loaded.state, exitNode.Name)
		require.NoError(t, err)
		_, nodeHash, _, err := renderNodeConfig(loaded.state, universalNode.Name)
		require.NoError(t, err)

		exitClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, ConfigHash: exitHash}, nil).Once()
		exitClient.EXPECT().SyncUsers(mock.Anything, mock.Anything).Return(&proto.SyncUsersResponse{}, nil).Once()

		relayErr := errors.New("relay agent unreachable")
		relayClient.EXPECT().Health(mock.Anything).Return(nil, relayErr).Once()

		nodeClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, ConfigHash: "stale-hash"}, nil).Once()
		nodeClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
			return req.ExpectedHash == nodeHash
		})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: nodeHash}, nil).Once()

		err = syncer.ReconcileDrift(ctx)
		require.Error(t, err)
		require.ErrorIs(t, err, relayErr)

		gotNode, err := st.GetNodeByID(ctx, universalNode.ID)
		require.NoError(t, err)
		assert.Equal(t, nodeHash, gotNode.LastConfigHash, "universal node must still recover even if relay drift fails")
	})
}
