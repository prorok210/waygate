package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"

	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/topology"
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

func TestGatewayAndChainAdaptersReconcileRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmpDir := t.TempDir()
	st := openTestStore(t)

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

	eCert, eKey := issueNode("node-2")
	rCert, rKey := issueNode("node-1")
	transitProber := agent.NewTransitProber(agent.TransitProberConfig{
		AllowPrivateForTest: true,
		DialContext: func(dctx context.Context, _, addr string) (net.Conn, error) {
			if addr == "10.250.0.1:8444" {
				return (&net.Dialer{}).DialContext(dctx, "tcp", wgLn.Addr().String())
			}
			return nil, errors.New("unexpected transit dial target: " + addr)
		},
	})
	node2Ag := startE2EAgentWithOpts(t, "node", caCert, eCert, eKey, probeSrv.Listener.Addr().String(), "0.20", e2eAgentOptions{transitProber: transitProber})
	node1Ag := startE2EAgentWithOpts(t, "node", caCert, rCert, rKey, probeSrv.Listener.Addr().String(), "0.20", e2eAgentOptions{transitProber: transitProber})

	// Seed universal nodes.
	kpExit, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kpRelay, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encExit, err := box.EncryptString(kpExit.PrivateKey)
	require.NoError(t, err)
	encRelay, err := box.EncryptString(kpRelay.PrivateKey)
	require.NoError(t, err)

	nExit := &store.Node{
		Name:                 "node-2",
		AgentAddr:            node2Ag.addr,
		PublicIPv4:           "198.51.100.1",
		WGIP:                 "10.250.0.1",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "node-2.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: encExit,
		RealityPublicKey:     kpExit.PublicKey,
		RealityShortID:       kpExit.ShortID,
		Enabled:              true,
	}
	nRelay := &store.Node{
		Name:                 "node-1",
		AgentAddr:            node1Ag.addr,
		PublicIPv4:           "203.0.113.2",
		WGIP:                 "10.250.0.2",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "node-1.example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: encRelay,
		RealityPublicKey:     kpRelay.PublicKey,
		RealityShortID:       kpRelay.ShortID,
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
	gwSvc := &chains.GatewayService{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     mu,
	}
	chSvc := &chains.Service{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     mu,
	}

	// 1. Gateway CRUD + ProbeGateway (using probeSrv through e2e SOCKS5 launcher).
	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-main", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW")
	require.NoError(t, err)
	probeRes, err := gwSvc.ProbeGateway(ctx, "admin", gw.ID, nExit.ID, "http://198.51.100.99/ip")
	require.NoError(t, err)
	assert.True(t, probeRes.OK)

	// 2. Create 2-hop wg0 chain and bind a subscription.
	createdChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "route-wg0",
		Label:      "WG0 Route",
		EntryPort:  8445,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &nRelay.ID},
			{HopOrder: 1, NodeID: &nExit.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, createdChain.Hops[1].TransitUUID, "hop > 0 transit_uuid must be auto-generated")

	// Also create a 1-hop direct chain.
	exitChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "node2-direct",
		Label:      "Node2 Direct",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nExit.ID}},
	})
	require.NoError(t, err)
	assert.Equal(t, topology.ChainModeDirect, exitChain.EgressMode)

	// Bind subscription to createdChain so DeleteChain rollback preserves subscription_chains!
	u := &store.User{Username: "compat-user", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "dev",
		XrayEmail: "compat-user/dev",
		VLESSUUID: "22222222-3333-4444-8555-666666666666",
		SubToken:  "sub-compat-tok",
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: createdChain.ID, ClientUUID: subRec.VLESSUUID},
	}))

	// 3. ProbeChain succeeds on wg0 hop via real TCP probe (not skipped) + gateway mode.
	createdChain.EgressMode = topology.ChainModeGateway
	createdChain.GatewayID = &gw.ID
	createdChain, err = chSvc.UpdateChain(ctx, "admin", createdChain)
	require.NoError(t, err)
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	chProbe, err := chSvc.ProbeChain(ctx, "admin", createdChain.ID, "http://198.51.100.99/ip")
	require.NoError(t, err)
	assert.True(t, chProbe.OK)
	require.Len(t, chProbe.Hops, 1)
	assert.False(t, chProbe.Hops[0].Skipped)
	assert.True(t, chProbe.Hops[0].OK)
	require.NotNil(t, chProbe.GatewayProbe)
	assert.True(t, chProbe.GatewayProbe.OK)

	// 4. Fail-closed validation rollback rolls back Chain Update & Delete (preserving subscription_chains!),
	// and failed ApplyPendingChanges keeps pending changes intact for retry.
	origRelayKey := nRelay.RealityPrivateKeyEnc
	nRelay.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
	require.NoError(t, st.UpdateNode(ctx, nRelay))

	prevLabel := createdChain.Label
	createdChain.Label = "Should Roll Back"
	_, err = chSvc.UpdateChain(ctx, "admin", createdChain)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	afterUpdateFail, err := st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, prevLabel, afterUpdateFail.Label)

	err = chSvc.DeleteChain(ctx, "admin", createdChain.ID)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	afterDeleteFail, err := st.GetChainByID(ctx, createdChain.ID)
	require.NoError(t, err)
	assert.Equal(t, createdChain.ID, afterDeleteFail.ID)
	bindings, err := st.ListSubscriptionChains(ctx, subRec.ID)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, createdChain.ID, bindings[0].ChainID)

	nRelay.RealityPrivateKeyEnc = origRelayKey
	require.NoError(t, st.UpdateNode(ctx, nRelay))

	// Deleting now succeeds cleanly in DB and marks nodes pending until explicit ApplyPendingChanges.
	require.NoError(t, chSvc.DeleteChain(ctx, "admin", createdChain.ID))
	toggleFactory.failRemaining.Store(1)
	_, err = syncer.ApplyPendingChanges(ctx)
	require.Error(t, err)
	pendingAfterFail, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, pendingAfterFail.HasPending)
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	_ = os.RemoveAll(tmpDir)
}

func TestDeleteLastChainOneToZeroUniversalNode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmpDir := t.TempDir()
	st := openTestStore(t)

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
	ag1 := startE2EAgentWithOpts(t, "node", caCert, c1, k1, probeSrv.Listener.Addr().String(), "0.10", e2eAgentOptions{})
	ag2 := startE2EAgentWithOpts(t, "node", caCert, c2, k2, probeSrv.Listener.Addr().String(), "0.10", e2eAgentOptions{})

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
		AgentAddr:            ag1.addr,
		PublicIPv4:           "198.51.100.11",
		WGIP:                 "10.250.0.11",
		RealityMode:          topology.RealityModeSelfSteal,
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
		AgentAddr:            ag2.addr,
		WGIP:                 "10.250.0.12",
		RealityMode:          topology.RealityModeSelfSteal,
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

	chSvc := &chains.Service{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     &sync.Mutex{},
	}

	// 1. Create single chain (0 -> 1): entry node receives client-v4 inbound.
	ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "only-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)

	u := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, u))
	subRec := &store.Subscription{
		UserID:    u.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: "11111111-2222-4333-8444-555555555555",
		SubToken:  "sub-one-to-zero",
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: subRec.VLESSUUID},
	}))
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	var cfgBefore xray.Config
	require.NoError(t, json.Unmarshal(ag1.runner.LastConfig(), &cfgBefore))
	require.Greater(t, len(cfgBefore.Inbounds), 1, "active chain must configure non-API inbounds on node-entry")

	// 2. Fail-closed validation rollback during DeleteChain preserves chain & subscription_chains.
	origN1Key := n1.RealityPrivateKeyEnc
	n1.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
	require.NoError(t, st.UpdateNode(ctx, n1))
	err = chSvc.DeleteChain(ctx, "admin", ch.ID)
	require.ErrorIs(t, err, server.ErrChainReconcileFailed)
	restored, err := st.GetChainByID(ctx, ch.ID)
	require.NoError(t, err)
	assert.Equal(t, ch.ID, restored.ID)
	restoredBindings, err := st.ListSubscriptionChains(ctx, subRec.ID)
	require.NoError(t, err)
	require.Len(t, restoredBindings, 1)
	assert.Equal(t, ch.ID, restoredBindings[0].ChainID)
	n1.RealityPrivateKeyEnc = origN1Key
	require.NoError(t, st.UpdateNode(ctx, n1))

	// 3. Delete last chain (1 -> 0) commits DB without premature restart; failed ApplyPendingChanges keeps retry state,
	// and subsequent ApplyPendingChanges pushes minimal fail-closed config to both RoleNode agents.
	require.NoError(t, chSvc.DeleteChain(ctx, "admin", ch.ID))

	toggleFactory.failRemaining.Store(1)
	_, err = syncer.ApplyPendingChanges(ctx)
	require.Error(t, err)
	pendingAfterFail, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, pendingAfterFail.HasPending)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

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

	rawDisabled1, _, err := xray.GenerateNodeConfigWithOptions(topology.ClusterState{
		Nodes: []topology.NodeConfig{{ID: n1.ID, Name: n1.Name, PublicIPv4: n1.PublicIPv4, WGIP: n1.WGIP, Enabled: true}},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "disabled-ref", EgressMode: topology.ChainModeDirect, Enabled: false,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: n1.ID}},
		}},
	}, n1.Name, topology.CompileOptions{
		RequireGatewayConfig: true,
		ResolveNodeParser:    driver.DefaultRegistry().NodeParserResolver(),
	})
	require.NoError(t, err)
	wireDisabled1, err := json.Marshal(json.RawMessage(rawDisabled1))
	require.NoError(t, err)
	gotN1, err := st.GetNodeByID(ctx, n1.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.ConfigHash(wireDisabled1), gotN1.LastConfigHash)

	require.NoError(t, syncer.SyncUsersLive(ctx))
	require.NoError(t, syncer.ReconcileDrift(ctx))
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK)
	snap2, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK)
}
