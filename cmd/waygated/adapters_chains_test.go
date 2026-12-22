package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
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
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	clustersync "github.com/prorok210/waygate/internal/sync"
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

func (c *scriptedAgentClient) GetHostInfo(context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{}, nil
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

func (c *scriptedAgentClient) ProbeUpstream(ctx context.Context, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	if c.ctrl != nil && c.ctrl.probeUpstreamFn != nil {
		return c.ctrl.probeUpstreamFn(ctx, c.node, req)
	}
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 10, EgressIP: "198.51.100.99"}, nil
}

func (c *scriptedAgentClient) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	if c.ctrl != nil && c.ctrl.probeTransitFn != nil {
		return c.ctrl.probeTransitFn(ctx, c.node, req)
	}
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 5}, nil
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
	probeUpstreamFn    func(ctx context.Context, node store.Node, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error)
	probeTransitFn     func(ctx context.Context, node store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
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

func seedTestAdapterNode(t *testing.T, st *store.Store, box *crypto.Box, name, addr, ipv4, wgIP string) *store.Node {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	enc, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	n := &store.Node{
		Name:                 name,
		AgentAddr:            addr,
		PublicIPv4:           ipv4,
		WGIP:                 wgIP,
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           name + ".example.com",
		CoverTLSPort:         9443,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: enc,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       kp.ShortID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(context.Background(), n))
	return n
}

func newTestSyncerAndAdapters(t *testing.T, factory clustersync.AgentClientFactory, mu *sync.Mutex) (*store.Store, *crypto.Box, *chains.GatewayService, *chains.Service) {
	t.Helper()
	st := storetest.Open(t)

	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
	require.NoError(t, err)

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
	})
	require.NoError(t, err)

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
	return st, box, gwSvc, chSvc
}

func TestAppWiringSharesSingleReconcileMu(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfg := config.Default()
	cfg.DataDir = dataDir
	setTestDatabase(t, &cfg)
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

	n1 := seedTestAdapterNode(t, app.store, app.box, "app-node-1", "127.0.0.1:19191", "198.51.100.1", "10.250.0.1")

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

	// Verify holding app.reconcileMu blocks HTTP-wired gateway and chain adapters.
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
				{"hop_order": 0, "node_id": n1.ID},
			},
		})
		if rec.Code != http.StatusCreated {
			return fmt.Errorf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return nil
	})
	_ = ctx
}

func TestTelegramBuildChainDetailPolymorphicHops(t *testing.T) {
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, _ := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	n1 := seedTestAdapterNode(t, st, box, "edge-tg", "127.0.0.1:19331", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "exit-tg", "127.0.0.1:19332", "198.51.100.2", "10.250.0.2")
	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-tg", "socks5://u:p@203.0.113.51:1080#GWTG")
	require.NoError(t, err)

	ch := &store.Chain{
		Name:       "tg-poly",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: xray.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: xray.TransitFamilyIPv6, TransitUUID: "11111111-2222-4333-8444-555555555555"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	provider := &telegramControlProvider{store: st}
	detail, err := provider.buildChainDetail(ctx, ch)
	require.NoError(t, err)
	require.Len(t, detail.Hops, 3)

	assert.Equal(t, notify.ChainHopDetail{
		HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, NodeName: "edge-tg", TransitFamily: xray.TransitFamilyIPv4,
	}, detail.Hops[0])
	assert.Equal(t, notify.ChainHopDetail{
		HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, GatewayName: "gw-tg", TransitFamily: xray.TransitFamilyAuto,
	}, detail.Hops[1])
	assert.Equal(t, notify.ChainHopDetail{
		HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &n2.ID, NodeName: "exit-tg", TransitFamily: xray.TransitFamilyIPv6,
	}, detail.Hops[2])
}
