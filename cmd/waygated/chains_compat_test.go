package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

type failingReconcilerAgentFactory struct {
	inner         clustersync.AgentClientFactory
	failRemaining atomic.Int32
}

func (f *failingReconcilerAgentFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	if rem := f.failRemaining.Load(); rem > 0 {
		if f.failRemaining.CompareAndSwap(rem, rem-1) {
			return nil, context.DeadlineExceeded
		}
	}
	return f.inner.ClientForNode(node)
}

func TestGatewayAndChainAdaptersReconcileRollbackAndSlotCompat(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := store.Open(filepath.Join(tmpDir, "data", "waygate.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, crypto.KeySize)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
	require.NoError(t, err)

	// Minimal PKI + 2 mTLS e2e agents + probe HTTP server.
	pkiDir := filepath.Join(tmpDir, "pki")
	ca, err := pki.InitCA()
	require.NoError(t, err)
	caCert := filepath.Join(pkiDir, "ca.crt")
	caKey := filepath.Join(pkiDir, "ca.key")
	require.NoError(t, pki.SaveCA(caCert, caKey, ca))
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	cliCert := filepath.Join(pkiDir, "cli.crt")
	cliKey := filepath.Join(pkiDir, "cli.key")
	require.NoError(t, pki.SaveCertKey(cliCert, cliKey, cli))

	issueNode := func(name string) (string, string) {
		nc, iErr := pki.IssueNodeCert(ca, name, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{name + ".example.com"})
		require.NoError(t, iErr)
		cp := filepath.Join(pkiDir, name+".crt")
		kp := filepath.Join(pkiDir, name+".key")
		require.NoError(t, pki.SaveCertKey(cp, kp, nc))
		return cp, kp
	}
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("198.51.100.77\n"))
	}))
	t.Cleanup(probeSrv.Close)

	eCert, eKey := issueNode("exit-1")
	rCert, rKey := issueNode("relay-1")
	transitProber := agent.NewTransitProber(agent.TransitProberConfig{AllowPrivateForTest: true})
	exitAg := startE2EAgentWithOpts(t, xray.RoleExit, caCert, eCert, eKey, probeSrv.Listener.Addr().String(), "0.20", e2eAgentOptions{transitProber: transitProber})
	relayAg := startE2EAgentWithOpts(t, xray.RoleRelay, caCert, rCert, rKey, probeSrv.Listener.Addr().String(), "0.20", e2eAgentOptions{transitProber: transitProber})

	// Seed nodes + default slot 0 + slot 1 upstream.
	require.NoError(t, ensureDefaultEgressSlot(ctx, st, time.Now().UTC()))
	kpExit, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kpRelay, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encExit, err := box.EncryptString(kpExit.PrivateKey)
	require.NoError(t, err)
	encRelay, err := box.EncryptString(kpRelay.PrivateKey)
	require.NoError(t, err)

	nExit := &store.Node{
		Name:                 "exit-1",
		Role:                 xray.RoleExit,
		AgentAddr:            exitAg.addr,
		PublicIPv4:           "198.51.100.1",
		WGIP:                 "10.250.0.1",
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: encExit,
		RealityPublicKey:     kpExit.PublicKey,
		RealityShortID:       kpExit.ShortID,
		Enabled:              true,
	}
	nRelay := &store.Node{
		Name:                 "relay-1",
		Role:                 xray.RoleRelay,
		AgentAddr:            relayAg.addr,
		PublicIPv4:           "203.0.113.2",
		WGIP:                 "10.250.0.2",
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RelaySlotPortsJSON:   `{"1":8445}`,
		RealityPrivateKeyEnc: encRelay,
		RealityPublicKey:     kpRelay.PublicKey,
		RealityShortID:       kpRelay.ShortID,
		TargetExitNodeID:     nil,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, nExit))
	require.NoError(t, st.CreateNode(ctx, nRelay))

	mtlsFactory, err := clustersync.NewMTLSClientFactoryFromFiles(caCert, cliCert, cliKey, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(mtlsFactory.Close)

	toggleFactory := &failingReconcilerAgentFactory{inner: mtlsFactory}
	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   toggleFactory,
		DefaultProbeURL: "http://198.51.100.99/ip",
	})
	require.NoError(t, err)

	mu := &sync.Mutex{}
	upMgr, err := upstream.NewManager(upstream.ManagerConfig{
		Repo:            &upstreamRepoAdapter{store: st},
		Cipher:          box,
		Prober:          syncer,
		Reconciler:      syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     mu,
	})
	require.NoError(t, err)

	gwSvc := &gatewayServiceAdapter{
		store:           st,
		cipher:          box,
		syncer:          syncer,
		audit:           authMgr.Audit(),
		defaultProbeURL: "http://198.51.100.99/ip",
		reconcileMu:     mu,
	}
	chSvc := &chainServiceAdapter{
		store:           st,
		cipher:          box,
		syncer:          syncer,
		audit:           authMgr.Audit(),
		defaultProbeURL: "http://198.51.100.99/ip",
		reconcileMu:     mu,
	}

	// 1. Gateway CRUD + ProbeGateway (using probeSrv through e2e SOCKS5 launcher).
	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-main", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW")
	require.NoError(t, err)
	probeRes, err := gwSvc.ProbeGateway(ctx, "admin", gw.ID, nExit.ID, "http://198.51.100.99/ip")
	require.NoError(t, err)
	assert.True(t, probeRes.OK)

	// 2. Create 2-hop wg0 chain with legacy_slot=1 and bind a subscription.
	slot1 := 1
	createdChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "relay-slot1",
		Label:      "Slot 1",
		EntryPort:  8445,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		LegacySlot: &slot1,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: nRelay.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: nExit.ID, TransitFamily: xray.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, createdChain.Hops[1].TransitUUID, "hop > 0 transit_uuid must be auto-generated")

	// Also create a 1-hop exit chain for slot 0 compat shim verification.
	exitChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "exit-direct",
		Label:      "Exit Direct",
		EntryPort:  0,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: nExit.ID, TransitFamily: xray.TransitFamilyIPv4}},
	})
	require.NoError(t, err)

	// Bind subscription to createdChain so DeleteChain rollback preserves subscription_chains!
	u := &store.User{Username: "compat-user", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "dev",
		XrayEmail: "compat-user/dev",
		VLESSUUID: "22222222-3333-4444-8555-666666666666",
		SubToken:  "sub-compat-tok",
		Status:    xray.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: createdChain.ID, ClientUUID: subRec.VLESSUUID},
	}))

	// 3. ProbeChain succeeds on wg0 hop (skipped cleanly without false failure) + gateway mode.
	createdChain.EgressMode = xray.ChainModeGateway
	createdChain.GatewayID = &gw.ID
	createdChain, err = chSvc.UpdateChain(ctx, "admin", createdChain)
	require.NoError(t, err)

	chProbe, err := chSvc.ProbeChain(ctx, "admin", createdChain.ID, "http://198.51.100.99/ip")
	require.NoError(t, err)
	assert.True(t, chProbe.OK)
	require.Len(t, chProbe.Hops, 1)
	assert.True(t, chProbe.Hops[0].Skipped)
	assert.True(t, chProbe.Hops[0].OK)
	require.NotNil(t, chProbe.GatewayProbe)
	assert.True(t, chProbe.GatewayProbe.OK)

	// 4. Phase 1 Compat Shim: /api/v1/slots/1 apply + rollback keeps legacy_slot=1 chain synchronized!
	up1, err := upMgr.Create(ctx, "admin", 1, "slot1-up", "vless://33333333-4444-4555-8666-777777777777@203.0.113.56:443?type=tcp&security=tls&sni=up2.example.com#SlotUp")
	require.NoError(t, err)
	_, err = upMgr.Apply(ctx, "admin", 1, up1.ID, upstream.ApplyOptions{RunProbe: true, ProbeURL: "http://198.51.100.99/ip"})
	require.NoError(t, err)

	syncedChain, err := st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ChainModeGateway, syncedChain.EgressMode)
	require.NotNil(t, syncedChain.GatewayID)
	syncedGW, err := st.GetExternalGatewayByID(ctx, *syncedChain.GatewayID)
	require.NoError(t, err)
	assert.Equal(t, "slot-1-upstream-"+strconv.FormatInt(up1.ID, 10), syncedGW.Name)

	// SetSlotMode blackhole -> updates legacy_slot=1 chain to blackhole.
	_, err = upMgr.SetSlotMode(ctx, "admin", 1, xray.SlotModeBlackhole)
	require.NoError(t, err)
	syncedChain, err = st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ChainModeBlackhole, syncedChain.EgressMode)
	assert.Nil(t, syncedChain.GatewayID)

	// RollbackSlot restores previous gateway mode on legacy_slot=1 chain.
	_, err = upMgr.Rollback(ctx, "admin", 1)
	require.NoError(t, err)
	syncedChain, err = st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ChainModeGateway, syncedChain.EgressMode)
	require.NotNil(t, syncedChain.GatewayID)

	// Keep exitChain referenced so unused var is checked.
	assert.Equal(t, xray.ChainModeDirect, exitChain.EgressMode)

	// 5. Fail-closed reconcile failure rolls back Chain Update & Delete (preserving subscription_chains!).
	toggleFactory.failRemaining.Store(1)
	prevLabel := syncedChain.Label
	syncedChain.Label = "Should Roll Back"
	_, err = chSvc.UpdateChain(ctx, "admin", syncedChain)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	afterUpdateFail, err := st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, prevLabel, afterUpdateFail.Label)

	toggleFactory.failRemaining.Store(1)
	err = chSvc.DeleteChain(ctx, "admin", createdChain.ID)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	afterDeleteFail, err := st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, createdChain.ID, afterDeleteFail.ID)
	bindings, err := st.ListSubscriptionChains(ctx, subRec.ID)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, createdChain.ID, bindings[0].ChainID)

	_ = os.RemoveAll(tmpDir)
}

func TestDeleteLastChainOneToZeroRoleNode(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := store.Open(filepath.Join(tmpDir, "data", "waygate.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, crypto.KeySize)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
	require.NoError(t, err)

	pkiDir := filepath.Join(tmpDir, "pki")
	ca, err := pki.InitCA()
	require.NoError(t, err)
	caCert := filepath.Join(pkiDir, "ca.crt")
	caKey := filepath.Join(pkiDir, "ca.key")
	require.NoError(t, pki.SaveCA(caCert, caKey, ca))
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	cliCert := filepath.Join(pkiDir, "cli.crt")
	cliKey := filepath.Join(pkiDir, "cli.key")
	require.NoError(t, pki.SaveCertKey(cliCert, cliKey, cli))

	issueNode := func(name string) (string, string) {
		nc, iErr := pki.IssueNodeCert(ca, name, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{name + ".example.com"})
		require.NoError(t, iErr)
		cp := filepath.Join(pkiDir, name+".crt")
		kp := filepath.Join(pkiDir, name+".key")
		require.NoError(t, pki.SaveCertKey(cp, kp, nc))
		return cp, kp
	}
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("198.51.100.77\n"))
	}))
	t.Cleanup(probeSrv.Close)

	c1, k1 := issueNode("node-entry")
	c2, k2 := issueNode("node-wg0")
	ag1 := startE2EAgentWithOpts(t, xray.RoleNode, caCert, c1, k1, probeSrv.Listener.Addr().String(), "0.10", e2eAgentOptions{})
	ag2 := startE2EAgentWithOpts(t, xray.RoleNode, caCert, c2, k2, probeSrv.Listener.Addr().String(), "0.10", e2eAgentOptions{})

	kp1, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kp2, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	enc1, err := box.EncryptString(kp1.PrivateKey)
	require.NoError(t, err)
	enc2, err := box.EncryptString(kp2.PrivateKey)
	require.NoError(t, err)

	n1 := &store.Node{
		Name:                 "node-entry",
		Role:                 xray.RoleNode,
		AgentAddr:            ag1.addr,
		PublicIPv4:           "198.51.100.11",
		WGIP:                 "10.250.0.11",
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "node-entry.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: enc1,
		RealityPublicKey:     kp1.PublicKey,
		RealityShortID:       kp1.ShortID,
		Enabled:              true,
	}
	n2 := &store.Node{
		Name:                 "node-wg0",
		Role:                 xray.RoleNode,
		AgentAddr:            ag2.addr,
		WGIP:                 "10.250.0.12",
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "node-wg0.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: enc2,
		RealityPublicKey:     kp2.PublicKey,
		RealityShortID:       kp2.ShortID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, n1))
	require.NoError(t, st.CreateNode(ctx, n2))

	mtlsFactory, err := clustersync.NewMTLSClientFactoryFromFiles(caCert, cliCert, cliKey, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(mtlsFactory.Close)

	toggleFactory := &failingReconcilerAgentFactory{inner: mtlsFactory}
	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   toggleFactory,
		DefaultProbeURL: "http://198.51.100.99/ip",
	})
	require.NoError(t, err)

	chSvc := &chainServiceAdapter{
		store:           st,
		cipher:          box,
		syncer:          syncer,
		audit:           authMgr.Audit(),
		defaultProbeURL: "http://198.51.100.99/ip",
		reconcileMu:     &sync.Mutex{},
	}

	// 1. Create single chain (0 -> 1): entry node receives client-v4 inbound.
	ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "only-chain",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)

	u := &store.User{Username: "alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: "11111111-2222-4333-8444-555555555555",
		SubToken:  "sub-one-to-zero",
		Status:    xray.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: subRec.VLESSUUID},
	}))

	var cfgBefore xray.Config
	require.NoError(t, json.Unmarshal(ag1.runner.LastConfig(), &cfgBefore))
	require.Greater(t, len(cfgBefore.Inbounds), 1, "active chain must configure non-API inbounds on node-entry")

	// 2. Fail-closed 1 -> 0 rollback when RoleNode agent fails during DeleteChain.
	toggleFactory.failRemaining.Store(1)
	err = chSvc.DeleteChain(ctx, "admin", ch.ID)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	restored, err := st.GetChainByID(ctx, ch.ID)
	require.NoError(t, err)
	assert.Equal(t, ch.ID, restored.ID)
	restoredBindings, err := st.ListSubscriptionChains(ctx, subRec.ID)
	require.NoError(t, err)
	require.Len(t, restoredBindings, 1)
	assert.Equal(t, ch.ID, restoredBindings[0].ChainID)

	// 3. Delete last chain (1 -> 0) succeeds and pushes minimal fail-closed config to both RoleNode agents.
	require.NoError(t, chSvc.DeleteChain(ctx, "admin", ch.ID))

	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	assert.Empty(t, chains)

	var cfgAfter1, cfgAfter2 xray.Config
	require.NoError(t, json.Unmarshal(ag1.runner.LastConfig(), &cfgAfter1))
	require.NoError(t, json.Unmarshal(ag2.runner.LastConfig(), &cfgAfter2))
	require.Len(t, cfgAfter1.Inbounds, 1)
	assert.Equal(t, "api", cfgAfter1.Inbounds[0].Tag)
	require.Len(t, cfgAfter2.Inbounds, 1)
	assert.Equal(t, "api", cfgAfter2.Inbounds[0].Tag)

	rawDisabled1, _, err := xray.GenerateNodeConfig(xray.ClusterState{
		Nodes: []xray.NodeConfig{{ID: n1.ID, Name: n1.Name, Role: xray.RoleNode, PublicIPv4: n1.PublicIPv4, WGIP: n1.WGIP, Enabled: true}},
		Chains: []xray.ChainConfig{{
			ID: 1, Name: "disabled-ref", EgressMode: xray.ChainModeDirect, Enabled: false,
			Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: n1.ID}},
		}},
	}, n1.Name)
	require.NoError(t, err)
	wireDisabled1, err := json.Marshal(json.RawMessage(rawDisabled1))
	require.NoError(t, err)
	gotN1, err := st.GetNodeByID(ctx, n1.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ConfigHash(wireDisabled1), gotN1.LastConfigHash)

	require.NoError(t, syncer.SyncUsersLive(ctx))
	require.NoError(t, syncer.ReconcileDrift(ctx))
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Role: n1.Role, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK)
	snap2, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Role: n2.Role, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK)
}
