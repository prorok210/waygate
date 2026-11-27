package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

type scriptedAgentClient struct {
	node store.Node
	ctrl *scriptedAgentFactory
}

func (c *scriptedAgentClient) Health(context.Context) (*proto.HealthResponse, error) {
	return &proto.HealthResponse{XrayRunning: true}, nil
}

func (c *scriptedAgentClient) Metrics(context.Context) (*proto.MetricsResponse, error) {
	return &proto.MetricsResponse{}, nil
}

func (c *scriptedAgentClient) ApplyConfig(ctx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	if err := c.ctrl.onApply(ctx, c.node, req); err != nil {
		return nil, err
	}
	return &proto.ApplyConfigResponse{
		Applied:     true,
		ConfigHash:  req.ExpectedHash,
		XrayVersion: "25.3.6",
	}, nil
}

func (c *scriptedAgentClient) SyncUsers(context.Context, *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}

func (c *scriptedAgentClient) RestartXray(context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true, XrayVersion: "25.3.6"}, nil
}

func (c *scriptedAgentClient) ProbeUpstream(context.Context, *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 10, EgressIP: "198.51.100.99"}, nil
}

func (c *scriptedAgentClient) CloseIdleConnections() {}

type recordedApplyCall struct {
	nodeName string
	hash     string
	cfgJSON  []byte
	ctxErr   error
}

type scriptedAgentFactory struct {
	mu                 sync.Mutex
	calls              []recordedApplyCall
	applyFn            func(ctx context.Context, node store.Node, req *proto.ApplyConfigRequest, callNum int) error
	activeApplies      atomic.Int32
	maxConcurrentApply atomic.Int32
}

func (f *scriptedAgentFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	return &scriptedAgentClient{node: node, ctrl: f}, nil
}

func (f *scriptedAgentFactory) onApply(ctx context.Context, node store.Node, req *proto.ApplyConfigRequest) error {
	cur := f.activeApplies.Add(1)
	for {
		prev := f.maxConcurrentApply.Load()
		if cur <= prev || f.maxConcurrentApply.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer f.activeApplies.Add(-1)

	f.mu.Lock()
	f.calls = append(f.calls, recordedApplyCall{
		nodeName: node.Name,
		hash:     req.ExpectedHash,
		cfgJSON:  append([]byte(nil), req.ConfigJSON...),
		ctxErr:   ctx.Err(),
	})
	callNum := len(f.calls)
	fn := f.applyFn
	f.mu.Unlock()

	if fn != nil {
		return fn(ctx, node, req, callNum)
	}
	return nil
}

func (f *scriptedAgentFactory) snapshotCalls() []recordedApplyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedApplyCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func seedTestAdapterNode(t *testing.T, st *store.Store, box *crypto.Box, name, role, addr, ipv4, wgIP string) *store.Node {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	enc, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	n := &store.Node{
		Name:                 name,
		Role:                 role,
		AgentAddr:            addr,
		PublicIPv4:           ipv4,
		WGIP:                 wgIP,
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           name + ".example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RelaySlotPortsJSON:   `{"1":8445}`,
		RealityPrivateKeyEnc: enc,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       kp.ShortID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(context.Background(), n))
	return n
}

func newTestSyncerAndAdapters(t *testing.T, factory clustersync.AgentClientFactory, mu *sync.Mutex) (*store.Store, *crypto.Box, *upstream.Manager, *gatewayServiceAdapter, *chainServiceAdapter) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "data", "waygate.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, crypto.KeySize)
	_, err = rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
	require.NoError(t, err)

	require.NoError(t, ensureDefaultEgressSlot(context.Background(), st, time.Now().UTC()))

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
	})
	require.NoError(t, err)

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
	return st, box, upMgr, gwSvc, chSvc
}

func TestCreateChainMultiHopRollbackReconcilesEarlierHops(t *testing.T) {
	ctx := context.Background()

	t.Run("partial multi-hop failure on 0->1->0 RoleNode reverts earlier hop cleanly", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", xray.RoleNode, "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		// Compute expected 0-chain minimal wire hash for node-2 via 1 disabled chain reference.
		rawZero2, _, err := xray.GenerateNodeConfig(xray.ClusterState{
			Nodes: []xray.NodeConfig{
				{ID: n1.ID, Name: n1.Name, Role: xray.RoleNode, PublicIPv4: n1.PublicIPv4, WGIP: n1.WGIP, Enabled: true},
				{ID: n2.ID, Name: n2.Name, Role: xray.RoleNode, PublicIPv4: n2.PublicIPv4, WGIP: n2.WGIP, Enabled: true},
			},
			Chains: []xray.ChainConfig{{
				ID: 1, Name: "disabled-ref", EgressMode: xray.ChainModeDirect, Enabled: false,
				Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: n1.ID}},
			}},
		}, n2.Name)
		require.NoError(t, err)
		wireZero2, err := json.Marshal(json.RawMessage(rawZero2))
		require.NoError(t, err)
		expectedZeroHash2 := xray.ConfigHash(wireZero2)

		// Reverse topo order pushes node-2 (succeeds), then node-1 (fails), then rollback pushes 0-chain config to node-1 and node-2.
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, callNum int) error {
			if callNum == 2 && node.Name == "node-1" {
				return errors.New("node-1 apply failed")
			}
			return nil
		}

		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "two-hop",
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
				{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4},
			},
		})
		require.ErrorIs(t, err, server.ErrChainReconcileFailed)
		require.NotErrorIs(t, err, server.ErrChainRevertFailed)

		chains, err := st.ListChains(ctx)
		require.NoError(t, err)
		assert.Empty(t, chains)

		calls := factory.snapshotCalls()
		// Call 1: node-2 (chain transit config)
		// Call 2: node-1 (failed)
		// Call 3..4: rollback ReconcileCluster pushes 0-chain minimal config to node-1 and node-2
		require.Len(t, calls, 4)
		assert.Equal(t, "node-2", calls[0].nodeName)
		assert.NotEqual(t, expectedZeroHash2, calls[0].hash)
		assert.Equal(t, "node-1", calls[1].nodeName)

		var revertedNode2Hash string
		for _, c := range calls[2:] {
			if c.nodeName == "node-2" {
				revertedNode2Hash = c.hash
			}
		}
		assert.Equal(t, expectedZeroHash2, revertedNode2Hash, "earlier hop node-2 must be reverted to 0-chain config")

		gotN2, err := st.GetNodeByID(ctx, n2.ID)
		require.NoError(t, err)
		assert.Equal(t, expectedZeroHash2, gotN2.LastConfigHash)
	})

	t.Run("multi-hop partial failure with second chain still reverts earlier hop", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", xray.RoleNode, "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		// Seed baseline chain c1 on node-1 only.
		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "base-chain",
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4}},
		})
		require.NoError(t, err)
		baseN2, err := st.GetNodeByID(ctx, n2.ID)
		require.NoError(t, err)
		baselineN2Hash := baseN2.LastConfigHash

		baseCalls := len(factory.snapshotCalls())
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, callNum int) error {
			if callNum == baseCalls+2 && node.Name == "node-1" {
				return errors.New("node-1 apply failed on c2")
			}
			return nil
		}

		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "second-chain",
			EntryPort:  8443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
				{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4},
			},
		})
		require.ErrorIs(t, err, server.ErrChainReconcileFailed)
		require.NotErrorIs(t, err, server.ErrChainRevertFailed)

		gotN2, err := st.GetNodeByID(ctx, n2.ID)
		require.NoError(t, err)
		assert.Equal(t, baselineN2Hash, gotN2.LastConfigHash, "node-2 must revert to baseline hash")
	})

	t.Run("revert reconcile failure returns ErrChainRevertFailed", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", xray.RoleNode, "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		factory.applyFn = func(_ context.Context, _ store.Node, _ *proto.ApplyConfigRequest, callNum int) error {
			if callNum >= 2 {
				return errors.New("agent down during initial and revert reconcile")
			}
			return nil
		}

		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "fail-revert",
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
				{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4},
			},
		})
		require.ErrorIs(t, err, server.ErrChainRevertFailed)

		chains, err := st.ListChains(ctx)
		require.NoError(t, err)
		assert.Empty(t, chains)
	})

	t.Run("canceled caller context still completes DeleteChain and revert ReconcileCluster", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", xray.RoleNode, "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		reqCtx, cancel := context.WithCancel(ctx)
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, callNum int) error {
			if callNum == 2 && node.Name == "node-1" {
				cancel()
				return context.Canceled
			}
			return nil
		}

		_, err := chSvc.CreateChain(reqCtx, "admin", &store.Chain{
			Name:       "cancel-safe",
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: n1.ID, TransitFamily: xray.TransitFamilyIPv4},
				{HopOrder: 1, NodeID: n2.ID, TransitFamily: xray.TransitFamilyIPv4},
			},
		})
		require.ErrorIs(t, err, server.ErrChainReconcileFailed)
		require.NotErrorIs(t, err, server.ErrChainRevertFailed)

		chains, err := st.ListChains(ctx)
		require.NoError(t, err)
		assert.Empty(t, chains)

		calls := factory.snapshotCalls()
		require.Len(t, calls, 4)
		// Revert calls must run with non-canceled WithoutCancel context.
		assert.NoError(t, calls[2].ctxErr)
		assert.NoError(t, calls[3].ctxErr)
	})
}

func TestAppWiringSharesSingleReconcileMu(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.DBPath = filepath.Join(dataDir, "waygate.db")
	cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
	cfg.PKIDir = filepath.Join(dataDir, "pki")

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	factory := &scriptedAgentFactory{}
	app, err := NewApp(
		&cfg,
		WithListeners(adminLn, subLn),
		WithAgentClientFactory(factory),
		WithResolveIPs(func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("203.0.113.55")}, nil
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	require.NotNil(t, app.reconcileMu)
	ctx := context.Background()

	// Seed admin, node, and gateway, then login to obtain session + CSRF cookies for HTTP requests.
	seedCachedTestAdmin(t, app.store, time.Now().UTC())
	pwd, _ := getCachedTestAdminCreds(t)
	loginBody, err := json.Marshal(map[string]string{"username": "admin", "password": pwd})
	require.NoError(t, err)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	app.adminServer.Handler.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code, "login body=%s", loginRec.Body.String())

	cookies := loginRec.Result().Cookies()
	var csrfTok string
	for _, ck := range cookies {
		if ck.Name == auth.CSRFCookieName {
			csrfTok = ck.Value
		}
	}
	require.NotEmpty(t, csrfTok)

	n1 := seedTestAdapterNode(t, app.store, app.box, "app-node-1", xray.RoleNode, "127.0.0.1:19191", "198.51.100.1", "10.250.0.1")

	doAdminReq := func(method, path string, payload any) *httptest.ResponseRecorder {
		raw, mErr := json.Marshal(payload)
		require.NoError(t, mErr)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(auth.CSRFHeaderName, csrfTok)
		for _, ck := range cookies {
			req.AddCookie(ck)
		}
		rec := httptest.NewRecorder()
		app.adminServer.Handler.ServeHTTP(rec, req)
		return rec
	}

	gwResp := doAdminReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "gw-shared",
		"raw_config": "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW",
	})
	require.Equal(t, http.StatusCreated, gwResp.Code, "create gw body=%s", gwResp.Body.String())
	var gwCreated struct {
		ID int64 `json:"id"`
	}
	require.NoError(t, json.Unmarshal(gwResp.Body.Bytes(), &gwCreated))

	// Verify holding app.reconcileMu blocks upstreamMgr.SetSlotMode AND HTTP-wired gateway/chain adapters.
	assertBlockedByAppMu := func(name string, fn func() error) {
		t.Helper()
		app.reconcileMu.Lock()
		done := make(chan error, 1)
		go func() {
			done <- fn()
		}()
		select {
		case err := <-done:
			app.reconcileMu.Unlock()
			t.Fatalf("%s proceeded while app.reconcileMu was held (err=%v)", name, err)
		case <-time.After(35 * time.Millisecond):
		}
		app.reconcileMu.Unlock()
		require.NoError(t, <-done, "%s failed after releasing app.reconcileMu", name)
	}

	assertBlockedByAppMu("upstreamMgr.SetSlotMode", func() error {
		_, sErr := app.upstreamMgr.SetSlotMode(ctx, "admin", 1, xray.SlotModeDirect)
		return sErr
	})
	assertBlockedByAppMu("HTTP PATCH /api/v1/gateways/{id}", func() error {
		rec := doAdminReq(http.MethodPatch, fmt.Sprintf("/api/v1/gateways/%d", gwCreated.ID), map[string]any{
			"name": "gw-renamed",
		})
		if rec.Code != http.StatusOK {
			return fmt.Errorf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return nil
	})
	assertBlockedByAppMu("HTTP POST /api/v1/chains", func() error {
		rec := doAdminReq(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "chain-shared",
			"entry_port":  443,
			"egress_mode": xray.ChainModeDirect,
			"enabled":     true,
			"hops": []map[string]any{
				{"hop_order": 0, "node_id": n1.ID, "transit_family": xray.TransitFamilyIPv4},
			},
		})
		if rec.Code != http.StatusCreated {
			return fmt.Errorf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return nil
	})
}

func TestConcurrentReconcilesSerializedAcrossAdaptersAndUpstreamManager(t *testing.T) {
	ctx := context.Background()
	factory := &scriptedAgentFactory{
		applyFn: func(_ context.Context, _ store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			time.Sleep(3 * time.Millisecond)
			return nil
		},
	}
	sharedMu := &sync.Mutex{}
	st, box, upMgr, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

	nExit := seedTestAdapterNode(t, st, box, "exit-1", xray.RoleExit, "127.0.0.1:19111", "198.51.100.1", "10.250.0.1")
	nRelay := seedTestAdapterNode(t, st, box, "relay-1", xray.RoleRelay, "127.0.0.1:19112", "203.0.113.2", "10.250.0.2")

	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-race", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW")
	require.NoError(t, err)

	slot1 := 1
	ch1, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "legacy-slot-1",
		EntryPort:  8445,
		EgressMode: xray.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		LegacySlot: &slot1,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: nRelay.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: nExit.ID, TransitFamily: xray.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)

	up1, err := upMgr.Create(ctx, "admin", 1, "up-race", "vless://22222222-3333-4444-8555-666666666666@203.0.113.56:443?type=tcp&security=tls&sni=up2.example.com#U1")
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for step := 0; step < 3; step++ {
				switch idx {
				case 0:
					_, _ = upMgr.Apply(ctx, "admin", 1, up1.ID, upstream.ApplyOptions{SkipProbeCheck: true})
				case 1:
					_, _ = upMgr.SetSlotMode(ctx, "admin", 1, xray.SlotModeDirect)
				case 2:
					lbl := fmt.Sprintf("lbl-%d", step)
					cur, gErr := st.GetChainByID(ctx, ch1.ID)
					if gErr == nil {
						cur.Label = lbl
						_, _ = chSvc.UpdateChain(ctx, "admin", cur)
					}
				case 3:
					rawCfg := fmt.Sprintf("vless://11111111-2222-4333-8444-555555555555@203.0.113.%d:443?type=tcp&security=tls&sni=up.example.com#GW", 60+step)
					_, _ = gwSvc.UpdateGateway(ctx, "admin", gw.ID, server.UpdateGatewayRequest{RawConfig: &rawCfg})
				}
			}
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int32(1), factory.maxConcurrentApply.Load(), "shared reconcileMu must strictly serialize all ReconcileCluster waves")
}

func TestUpdateGatewayAndChainPreLockTOCTOU(t *testing.T) {
	ctx := context.Background()

	t.Run("UpdateGateway reads prev after lock on reconcile failure", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, _, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19121", "198.51.100.1", "10.250.0.1")
		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-initial", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "gw-chain",
			EntryPort:  443,
			EgressMode: xray.ChainModeGateway,
			GatewayID:  &gw.ID,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n1.ID}},
		})
		require.NoError(t, err)

		enteredResolve := make(chan struct{})
		releaseResolve := make(chan struct{})
		var resolveOnce sync.Once
		gwSvc.resolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
			resolveOnce.Do(func() {
				close(enteredResolve)
				<-releaseResolve
			})
			return []netip.Addr{netip.MustParseAddr("203.0.113.77")}, nil
		}

		// Fail the next ReconcileCluster (UpdateGateway's forward reconcile), then succeed on rollback.
		var failFirst atomic.Bool
		failFirst.Store(true)
		factory.applyFn = func(_ context.Context, _ store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			if failFirst.CompareAndSwap(true, false) {
				return errors.New("reconcile fail")
			}
			return nil
		}

		newCfg := "vless://33333333-4444-4555-8666-777777777777@public-up.example.com:443?type=tcp&security=tls&sni=public-up.example.com#FailUp"
		errCh := make(chan error, 1)
		go func() {
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, server.UpdateGatewayRequest{RawConfig: &newCfg})
			errCh <- uErr
		}()

		<-enteredResolve

		// Hold reconcileMu, commit a concurrent gateway update while UpdateGateway is in pre-lock DNS work.
		sharedMu.Lock()
		close(releaseResolve)
		concurrentRec, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		concurrentRec.Name = "gw-concurrent-winner"
		parsedConcurrent, err := parseAndValidateGateway(ctx, st, nil, "vless://22222222-3333-4444-8555-666666666666@203.0.113.66:443?type=tcp&security=tls&sni=win.example.com#Win")
		require.NoError(t, err)
		concurrentEnc, concurrentSummary, err := encryptAndSummarizeGateway(box, parsedConcurrent)
		require.NoError(t, err)
		concurrentRec.ConfigEnc = concurrentEnc
		concurrentRec.SummaryJSON = concurrentSummary
		require.NoError(t, st.UpdateExternalGateway(ctx, concurrentRec))
		// Wait briefly so UpdateGateway is guaranteed to be blocked at lockReconcile() before we release.
		time.Sleep(25 * time.Millisecond)
		sharedMu.Unlock()

		uErr := <-errCh
		require.ErrorIs(t, uErr, server.ErrChainReconcileFailed)

		// Rollback MUST restore the post-lock concurrent state, NOT pre-lock gw-initial!
		after, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		assert.Equal(t, "gw-concurrent-winner", after.Name)
		assert.Equal(t, concurrentEnc, after.ConfigEnc)
	})

	t.Run("UpdateGateway name-only preserves concurrent ConfigEnc update", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, _, gwSvc, _ := newTestSyncerAndAdapters(t, factory, sharedMu)

		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-orig", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		sharedMu.Lock()
		newName := "gw-renamed"
		done := make(chan error, 1)
		go func() {
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, server.UpdateGatewayRequest{Name: &newName})
			done <- uErr
		}()
		time.Sleep(25 * time.Millisecond)

		concurrentRec, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		newEnc, err := box.EncryptString("vless://44444444-5555-4666-8777-888888888888@203.0.113.88:443?security=tls&sni=new.example.com&type=tcp#New")
		require.NoError(t, err)
		concurrentRec.ConfigEnc = newEnc
		require.NoError(t, st.UpdateExternalGateway(ctx, concurrentRec))
		sharedMu.Unlock()

		require.NoError(t, <-done)
		after, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		assert.Equal(t, "gw-renamed", after.Name)
		assert.Equal(t, newEnc, after.ConfigEnc, "name-only UpdateGateway must NOT clobber concurrent ConfigEnc")
	})

	t.Run("UpdateGateway observes 0->1 enabled chain transition for needReconcile under lock", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, _, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19131", "198.51.100.1", "10.250.0.1")
		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-transition", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		enteredResolve := make(chan struct{})
		releaseResolve := make(chan struct{})
		var resolveOnce sync.Once
		gwSvc.resolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
			resolveOnce.Do(func() {
				close(enteredResolve)
				<-releaseResolve
			})
			return []netip.Addr{netip.MustParseAddr("203.0.113.77")}, nil
		}

		newCfg := "vless://33333333-4444-4555-8666-777777777777@public-up.example.com:443?type=tcp&security=tls&sni=public-up.example.com#Trans"
		errCh := make(chan error, 1)
		go func() {
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, server.UpdateGatewayRequest{RawConfig: &newCfg})
			errCh <- uErr
		}()

		<-enteredResolve
		// While UpdateGateway is resolving DNS outside lock, CreateChain enables a chain referencing gw!
		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "late-chain",
			EntryPort:  443,
			EgressMode: xray.ChainModeGateway,
			GatewayID:  &gw.ID,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n1.ID}},
		})
		require.NoError(t, err)
		callsAfterCreate := len(factory.snapshotCalls())
		close(releaseResolve)

		require.NoError(t, <-errCh)
		callsAfterUpdate := len(factory.snapshotCalls())
		assert.Greater(t, callsAfterUpdate, callsAfterCreate, "UpdateGateway must observe 0->1 enabled chain under lock and trigger ReconcileCluster")
	})

	t.Run("UpdateChain guards nil and reads prev after lock on reconcile failure", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, _, _, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		_, err := chSvc.UpdateChain(ctx, "admin", nil)
		require.ErrorIs(t, err, store.ErrInvalidInput)

		n1 := seedTestAdapterNode(t, st, box, "node-1", xray.RoleNode, "127.0.0.1:19141", "198.51.100.1", "10.250.0.1")
		ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "chain-toctou",
			Label:      "Initial Label",
			EntryPort:  443,
			EgressMode: xray.ChainModeDirect,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: n1.ID}},
		})
		require.NoError(t, err)

		var failFirst atomic.Bool
		failFirst.Store(true)
		factory.applyFn = func(_ context.Context, _ store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			if failFirst.CompareAndSwap(true, false) {
				return errors.New("chain update reconcile fail")
			}
			return nil
		}

		sharedMu.Lock()
		staleCopy := *ch
		staleCopy.Hops = append([]store.ChainHop(nil), ch.Hops...)
		staleCopy.Label = "Should Rollback"

		errCh := make(chan error, 1)
		go func() {
			_, uErr := chSvc.UpdateChain(ctx, "admin", &staleCopy)
			errCh <- uErr
		}()
		time.Sleep(25 * time.Millisecond)

		concurrentChain, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		concurrentChain.Label = "Concurrent Winner Label"
		require.NoError(t, st.UpdateChain(ctx, concurrentChain))
		sharedMu.Unlock()

		uErr := <-errCh
		require.ErrorIs(t, uErr, server.ErrChainReconcileFailed)

		after, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		assert.Equal(t, "Concurrent Winner Label", after.Label, "rollback must restore post-lock chain state, not pre-lock stale snapshot")
	})
}
