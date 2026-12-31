package chains

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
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

func (f *scriptedAgentFactory) snapshotCalls() []recordedApplyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedApplyCall, len(f.calls))
	copy(out, f.calls)
	return out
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
		RealityMode:          topology.RealityModeSelfSteal,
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

func newTestSyncerAndAdapters(t *testing.T, factory clustersync.AgentClientFactory, mu *sync.Mutex) (*store.Store, *crypto.Box, *GatewayService, *Service) {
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

	gwSvc := &GatewayService{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     mu,
	}
	chSvc := &Service{
		Store:           st,
		Cipher:          box,
		Syncer:          syncer,
		Audit:           authMgr.Audit(),
		DefaultProbeURL: "http://198.51.100.99/ip",
		ReconcileMu:     mu,
	}
	return st, box, gwSvc, chSvc
}

func TestCreateChainMultiHopRollbackReconcilesEarlierHops(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("explicit ApplyPendingChanges pushes reverse topo and keeps failed hop pending for retry", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		// Creating a chain validates fail-closed and commits DB with zero agent calls.
		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "two-hop",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: &n1.ID},
				{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.NoError(t, err)
		assert.Empty(t, factory.snapshotCalls(), "CreateChain must not restart/push to agents implicitly")

		// Reverse topo order pushes node-2 (succeeds), then node-1 (fails).
		var failNode1 atomic.Bool
		failNode1.Store(true)
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			if node.Name == "node-1" && failNode1.CompareAndSwap(true, false) {
				return errors.New("node-1 apply failed")
			}
			return nil
		}

		_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
		require.Error(t, err)

		pending, err := chSvc.Syncer.PendingChanges(ctx)
		require.NoError(t, err)
		require.True(t, pending.HasPending)
		require.Len(t, pending.Nodes, 1)
		assert.Equal(t, "node-1", pending.Nodes[0].NodeName)
		assert.Contains(t, pending.Nodes[0].LastError, "node-1 apply failed")

		calls := factory.snapshotCalls()
		require.Len(t, calls, 2)
		assert.Equal(t, "node-2", calls[0].nodeName)
		assert.Equal(t, "node-1", calls[1].nodeName)

		// Retrying ApplyPendingChanges pushes only remaining pending node-1 and clears pending state.
		res, err := chSvc.Syncer.ApplyPendingChanges(ctx)
		require.NoError(t, err)
		assert.Equal(t, []int64{n1.ID}, res.AppliedNodes)
		assert.False(t, res.Pending.HasPending)
	})

	t.Run("ValidateCluster failure rolls back DB with zero agent calls", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")
		n1.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
		require.NoError(t, st.UpdateNode(ctx, n1))

		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "bad-validate",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: &n1.ID},
				{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.ErrorIs(t, err, ErrChainReconcileFailed)
		require.NotErrorIs(t, err, ErrChainRevertFailed)

		chains, err := st.ListChains(ctx)
		require.NoError(t, err)
		assert.Empty(t, chains)
		assert.Empty(t, factory.snapshotCalls())
	})

	t.Run("ApplyPendingChanges failure preserves existing node-1 hash while converging node-2", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		// Seed and apply baseline chain c1 on node-1 only.
		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "base-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n1.ID}},
		})
		require.NoError(t, err)
		_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
		require.NoError(t, err)

		baseN1, err := st.GetNodeByID(ctx, n1.ID)
		require.NoError(t, err)
		baselineN1Hash := baseN1.LastConfigHash

		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "second-chain",
			EntryPort:  8443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: &n1.ID},
				{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.NoError(t, err)

		baseCalls := len(factory.snapshotCalls())
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, callNum int) error {
			if callNum >= baseCalls+2 && node.Name == "node-1" {
				return errors.New("node-1 apply failed on c2")
			}
			return nil
		}

		_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
		require.Error(t, err)

		gotN1, err := st.GetNodeByID(ctx, n1.ID)
		require.NoError(t, err)
		assert.Equal(t, baselineN1Hash, gotN1.LastConfigHash, "failed node-1 apply must preserve baseline hash")

		pending, err := chSvc.Syncer.PendingChanges(ctx)
		require.NoError(t, err)
		require.True(t, pending.HasPending)
		require.Len(t, pending.Nodes, 1)
		assert.Equal(t, "node-1", pending.Nodes[0].NodeName)
	})

	t.Run("ApplyPendingChanges stops cleanly on canceled caller context", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19101", "198.51.100.1", "10.250.0.1")
		n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19102", "198.51.100.2", "10.250.0.2")

		_, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "cancel-safe",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, NodeID: &n1.ID},
				{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.NoError(t, err)

		reqCtx, cancel := context.WithCancel(ctx)
		factory.applyFn = func(_ context.Context, node store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			if node.Name == "node-1" {
				cancel()
				return context.Canceled
			}
			return nil
		}

		_, err = chSvc.Syncer.ApplyPendingChanges(reqCtx)
		require.Error(t, err)

		pending, err := chSvc.Syncer.PendingChanges(ctx)
		require.NoError(t, err)
		require.True(t, pending.HasPending)
		require.Len(t, pending.Nodes, 1)
		assert.Equal(t, "node-1", pending.Nodes[0].NodeName)
	})
}

func TestConcurrentReconcilesSerializedAcrossAdapters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{
		applyFn: func(_ context.Context, _ store.Node, _ *proto.ApplyConfigRequest, _ int) error {
			time.Sleep(3 * time.Millisecond)
			return nil
		},
	}
	sharedMu := &sync.Mutex{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

	nExit := seedTestAdapterNode(t, st, box, "exit-1", "127.0.0.1:19111", "198.51.100.1", "10.250.0.1")
	nRelay := seedTestAdapterNode(t, st, box, "relay-1", "127.0.0.1:19112", "203.0.113.2", "10.250.0.2")

	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-race", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#GW")
	require.NoError(t, err)

	ch1, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "route-race-1",
		EntryPort:  8445,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &nRelay.ID},
			{HopOrder: 1, NodeID: &nExit.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)

	nodeCtrl := cluster.NewNodeController(chSvc.Syncer, sharedMu)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for step := 0; step < 3; step++ {
				switch idx {
				case 0, 1:
					lbl := fmt.Sprintf("lbl-%d-%d", idx, step)
					cur, gErr := st.GetChainByID(ctx, ch1.ID)
					if gErr == nil {
						cur.Label = lbl
						_, _ = chSvc.UpdateChain(ctx, "admin", cur)
					}
				case 2, 3:
					rawCfg := fmt.Sprintf("vless://11111111-2222-4333-8444-555555555555@203.0.113.%d:443?type=tcp&security=tls&sni=up.example.com#GW", 60+idx*10+step)
					_, _ = gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{RawConfig: &rawCfg})
				default:
					_, _ = nodeCtrl.ApplyClusterChanges(ctx)
				}
			}
		}(i)
	}
	wg.Wait()
	_, err = nodeCtrl.ApplyClusterChanges(ctx)
	require.NoError(t, err)

	assert.Equal(t, int32(1), factory.maxConcurrentApply.Load(), "shared reconcileMu must strictly serialize all ApplyClusterChanges waves")
}

func TestUpdateGatewayAndChainPreLockTOCTOU(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("UpdateGateway reads prev after lock on reconcile failure", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19121", "198.51.100.1", "10.250.0.1")
		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-initial", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "gw-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeGateway,
			GatewayID:  &gw.ID,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n1.ID}},
		})
		require.NoError(t, err)

		enteredResolve := make(chan struct{})
		releaseResolve := make(chan struct{})
		var resolveOnce sync.Once
		gwSvc.ResolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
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
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{RawConfig: &newCfg})
			errCh <- uErr
		}()

		<-enteredResolve

		// Hold reconcileMu, commit a concurrent gateway update and break node validation key while UpdateGateway is in pre-lock DNS work.
		sharedMu.Lock()
		close(releaseResolve)
		n1Cur, err := st.GetNodeByID(ctx, n1.ID)
		require.NoError(t, err)
		n1Cur.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
		require.NoError(t, st.UpdateNode(ctx, n1Cur))

		concurrentRec, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		concurrentRec.Name = "gw-concurrent-winner"
		parsedConcurrent, err := parseAndValidateGateway(ctx, st, nil, "vless://22222222-3333-4444-8555-666666666666@203.0.113.66:443?type=tcp&security=tls&sni=win.example.com#Win")
		require.NoError(t, err)
		concurrentEnc, concurrentSummary, err := encryptAndSummarizeGateway(box, gw.ID, parsedConcurrent)
		require.NoError(t, err)
		concurrentRec.ConfigEnc = concurrentEnc
		concurrentRec.SummaryJSON = concurrentSummary
		require.NoError(t, st.UpdateExternalGateway(ctx, concurrentRec))
		// Wait briefly so UpdateGateway is guaranteed to be blocked at lockReconcile() before we release.
		time.Sleep(25 * time.Millisecond)
		sharedMu.Unlock()

		uErr := <-errCh
		require.ErrorIs(t, uErr, ErrChainReconcileFailed)

		// Rollback MUST restore the post-lock concurrent state, NOT pre-lock gw-initial!
		after, err := st.GetExternalGatewayByID(ctx, gw.ID)
		require.NoError(t, err)
		assert.Equal(t, "gw-concurrent-winner", after.Name)
		assert.Equal(t, concurrentEnc, after.ConfigEnc)
	})

	t.Run("UpdateGateway name-only preserves concurrent ConfigEnc update", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, gwSvc, _ := newTestSyncerAndAdapters(t, factory, sharedMu)

		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-orig", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		sharedMu.Lock()
		newName := "gw-renamed"
		done := make(chan error, 1)
		go func() {
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{Name: &newName})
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

	t.Run("UpdateGateway observes 0->1 enabled chain transition for pending apply under lock", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19131", "198.51.100.1", "10.250.0.1")
		gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-transition", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=init.example.com#Init")
		require.NoError(t, err)

		enteredResolve := make(chan struct{})
		releaseResolve := make(chan struct{})
		var resolveOnce sync.Once
		gwSvc.ResolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
			resolveOnce.Do(func() {
				close(enteredResolve)
				<-releaseResolve
			})
			return []netip.Addr{netip.MustParseAddr("203.0.113.77")}, nil
		}

		newCfg := "vless://33333333-4444-4555-8666-777777777777@public-up.example.com:443?type=tcp&security=tls&sni=public-up.example.com#Trans"
		errCh := make(chan error, 1)
		go func() {
			_, uErr := gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{RawConfig: &newCfg})
			errCh <- uErr
		}()

		<-enteredResolve
		// While UpdateGateway is resolving DNS outside lock, CreateChain enables a chain referencing gw and marks n1 applied.
		_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "late-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeGateway,
			GatewayID:  &gw.ID,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n1.ID}},
		})
		require.NoError(t, err)
		_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
		require.NoError(t, err)
		pendingBefore, err := chSvc.Syncer.PendingChanges(ctx)
		require.NoError(t, err)
		require.False(t, pendingBefore.HasPending)
		close(releaseResolve)

		require.NoError(t, <-errCh)
		pendingAfter, err := chSvc.Syncer.PendingChanges(ctx)
		require.NoError(t, err)
		assert.True(t, pendingAfter.HasPending, "UpdateGateway must observe 0->1 enabled chain under lock and trigger pending validation/state")
	})

	t.Run("UpdateChain guards nil and reads prev after lock on validation failure", func(t *testing.T) {
		factory := &scriptedAgentFactory{}
		sharedMu := &sync.Mutex{}
		st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, sharedMu)

		_, err := chSvc.UpdateChain(ctx, "admin", nil)
		require.ErrorIs(t, err, store.ErrInvalidInput)

		n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19141", "198.51.100.1", "10.250.0.1")
		ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "chain-toctou",
			Label:      "Initial Label",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &n1.ID}},
		})
		require.NoError(t, err)

		sharedMu.Lock()
		staleCopy := *ch
		staleCopy.Hops = append([]store.ChainHop(nil), ch.Hops...)
		staleCopy.Label = "Should Rollback"
		staleCopy.EntryPort = 8445

		errCh := make(chan error, 1)
		go func() {
			_, uErr := chSvc.UpdateChain(ctx, "admin", &staleCopy)
			errCh <- uErr
		}()
		time.Sleep(25 * time.Millisecond)

		n1Cur, err := st.GetNodeByID(ctx, n1.ID)
		require.NoError(t, err)
		n1Cur.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
		require.NoError(t, st.UpdateNode(ctx, n1Cur))

		concurrentChain, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		concurrentChain.Label = "Concurrent Winner Label"
		require.NoError(t, st.UpdateChain(ctx, concurrentChain))
		sharedMu.Unlock()

		uErr := <-errCh
		require.ErrorIs(t, uErr, ErrChainReconcileFailed)

		after, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		assert.Equal(t, "Concurrent Winner Label", after.Label, "rollback must restore post-lock chain state, not pre-lock stale snapshot")
	})
}

func TestUpdateGatewayReconcilesAndRollsBackChainHops(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19201", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19202", "198.51.100.2", "10.250.0.2")

	gw, err := gwSvc.CreateGateway(ctx, "admin", "mid-gw", "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=mid1.example.com#MidGW")
	require.NoError(t, err)
	origEnc := gw.ConfigEnc

	// Chain uses gw ONLY in chain_hops (egress_mode is direct, chains.gateway_id is nil).
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "hop-gw-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)

	_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	callsBefore := len(factory.snapshotCalls())
	updatedCfg := "vless://11111111-2222-4333-8444-555555555555@203.0.113.56:443?type=tcp&security=tls&sni=mid2.example.com#MidGW2"
	gwUpdated, err := gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{RawConfig: &updatedCfg})
	require.NoError(t, err)
	assert.NotEqual(t, origEnc, gwUpdated.ConfigEnc)
	assert.Len(t, factory.snapshotCalls(), callsBefore, "UpdateGateway must defer agent apply to explicit ApplyPendingChanges")

	_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	callsAfter := factory.snapshotCalls()
	require.Greater(t, len(callsAfter), callsBefore, "ApplyPendingChanges must reconcile chains referencing gateway via chain_hops")
	assert.Contains(t, string(callsAfter[len(callsAfter)-1].cfgJSON), "203.0.113.56")

	// Next update fails during ValidateCluster -> must roll back DB cleanly to 203.0.113.56!
	origN2Key := n2.RealityPrivateKeyEnc
	n2.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
	require.NoError(t, st.UpdateNode(ctx, n2))
	badUpdateCfg := "vless://11111111-2222-4333-8444-555555555555@203.0.113.57:443?type=tcp&security=tls&sni=mid3.example.com#MidGW3"
	_, err = gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{RawConfig: &badUpdateCfg})
	require.ErrorIs(t, err, ErrChainReconcileFailed)
	n2.RealityPrivateKeyEnc = origN2Key
	require.NoError(t, st.UpdateNode(ctx, n2))

	gotGW, err := st.GetExternalGatewayByID(ctx, gw.ID)
	require.NoError(t, err)
	assert.Equal(t, gwUpdated.ConfigEnc, gotGW.ConfigEnc)
	lastCalls := factory.snapshotCalls()
	assert.Contains(t, string(lastCalls[len(lastCalls)-1].cfgJSON), "203.0.113.56")
}

func TestPrepareAndValidateChainPolymorphicAndImmutability(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	n1 := seedTestAdapterNode(t, st, box, "n1", "127.0.0.1:19211", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "n2", "127.0.0.1:19212", "198.51.100.2", "10.250.0.2")

	gws := make([]*store.ExternalGateway, 15)
	for i := range gws {
		gw, err := gwSvc.CreateGateway(ctx, "admin", fmt.Sprintf("gw-%02d", i+1), fmt.Sprintf("socks5://u:p@203.0.113.%d:1080#GW%d", 10+i, i+1))
		require.NoError(t, err)
		gws[i] = gw
	}

	// 16 hops accepted (node + 14 gateways + node).
	hops16 := make([]store.ChainHop, 0, store.MaxChainHops)
	hops16 = append(hops16, store.ChainHop{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID})
	for i := 0; i < 14; i++ {
		hops16 = append(hops16, store.ChainHop{HopOrder: i + 1, Kind: store.ChainHopKindGateway, GatewayID: &gws[i].ID, TransitFamily: topology.TransitFamilyAuto})
	}
	hops16 = append(hops16, store.ChainHop{HopOrder: 15, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4})
	ch16 := &store.Chain{Name: "len-16", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: hops16}
	require.NoError(t, chSvc.prepareAndValidateChain(ctx, ch16))
	assert.NotEmpty(t, ch16.Hops[15].TransitUUID)

	// 17 hops rejected.
	hops17 := append(append([]store.ChainHop(nil), hops16...), store.ChainHop{
		HopOrder: 16, Kind: store.ChainHopKindGateway, GatewayID: &gws[14].ID, TransitFamily: topology.TransitFamilyAuto,
	})
	err := chSvc.prepareAndValidateChain(ctx, &store.Chain{Name: "len-17", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: hops17})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// Gateway at hop 0 rejected.
	err = chSvc.prepareAndValidateChain(ctx, &store.Chain{
		Name: "gw-hop0", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindGateway, GatewayID: &gws[0].ID}},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// wg0 immediately after gateway rejected AND caller's chain.Hops is NOT mutated on validation failure.
	badChain := &store.Chain{
		Name:       "wg0-after-gw",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "", TransitUUID: "keep-unchanged"},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gws[0].ID, TransitFamily: ""},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	}
	err = chSvc.prepareAndValidateChain(ctx, badChain)
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Empty(t, badChain.Hops[0].TransitFamily, "failed prepareAndValidateChain must not mutate caller Hops[0].TransitFamily")
	assert.Equal(t, "keep-unchanged", badChain.Hops[0].TransitUUID, "failed prepareAndValidateChain must not mutate caller Hops[0].TransitUUID")
	assert.Empty(t, badChain.Hops[1].TransitFamily, "failed prepareAndValidateChain must not mutate caller Hops[1].TransitFamily")

	// Duplicate gateway_id against chains.gateway_id rejected.
	err = chSvc.prepareAndValidateChain(ctx, &store.Chain{
		Name:       "dup-gw-egress",
		EntryPort:  443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gws[0].ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gws[0].ID, TransitFamily: topology.TransitFamilyAuto},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)
}

func TestProbeChainStepwisePolymorphicAndFailureIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("Node -> Gw1 -> Gw2 -> Node B -> egress Gw3", func(t *testing.T) {
		var mu sync.Mutex
		var upstreamCalls []struct {
			node string
			req  *proto.ProbeUpstreamRequest
		}
		var transitCalls []struct {
			node string
			req  proto.ProbeTransitRequest
		}
		factory := &scriptedAgentFactory{
			probeUpstreamFn: func(_ context.Context, node store.Node, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
				mu.Lock()
				upstreamCalls = append(upstreamCalls, struct {
					node string
					req  *proto.ProbeUpstreamRequest
				}{node: node.Name, req: req})
				mu.Unlock()
				return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 12, EgressIP: "198.51.100.99"}, nil
			},
			probeTransitFn: func(_ context.Context, node store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
				mu.Lock()
				transitCalls = append(transitCalls, struct {
					node string
					req  proto.ProbeTransitRequest
				}{node: node.Name, req: req})
				mu.Unlock()
				return &proto.ProbeTransitResponse{OK: true, RTTMs: 8}, nil
			},
		}
		st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		nA := seedTestAdapterNode(t, st, box, "node-a", "127.0.0.1:19301", "198.51.100.1", "10.250.0.1")
		nB := seedTestAdapterNode(t, st, box, "node-b", "127.0.0.1:19302", "198.51.100.2", "10.250.0.2")
		gw1, err := gwSvc.CreateGateway(ctx, "admin", "gw-1", "socks5://u:p@203.0.113.51:1080#GW1")
		require.NoError(t, err)
		gw2, err := gwSvc.CreateGateway(ctx, "admin", "gw-2", "socks5://u:p@203.0.113.52:1080#GW2")
		require.NoError(t, err)
		gw3, err := gwSvc.CreateGateway(ctx, "admin", "gw-3", "socks5://u:p@203.0.113.53:1080#GW3")
		require.NoError(t, err)

		ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "stepwise-full",
			EntryPort:  443,
			EgressMode: topology.ChainModeGateway,
			GatewayID:  &gw3.ID,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindGateway, GatewayID: &gw2.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 3, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.NoError(t, err)

		res, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "http://198.51.100.99/ip")
		require.NoError(t, err)
		assert.True(t, res.OK)
		require.Len(t, res.Hops, 3)

		// Hop 0->1: Node A -> Gw1
		assert.Equal(t, "node", res.Hops[0].FromKind)
		assert.Equal(t, "gateway", res.Hops[0].ToKind)
		assert.Equal(t, &nA.ID, res.Hops[0].FromNodeID)
		assert.Equal(t, &gw1.ID, res.Hops[0].ToGatewayID)
		assert.Nil(t, res.Hops[0].ViaGatewayID)
		assert.Equal(t, "203.0.113.51:1080", res.Hops[0].Target)
		assert.True(t, res.Hops[0].OK)

		// Hop 1->2: Gw1 -> Gw2
		assert.Equal(t, "gateway", res.Hops[1].FromKind)
		assert.Equal(t, "gateway", res.Hops[1].ToKind)
		assert.Equal(t, &gw1.ID, res.Hops[1].FromGatewayID)
		assert.Equal(t, &gw2.ID, res.Hops[1].ToGatewayID)
		assert.Equal(t, &gw1.ID, res.Hops[1].ViaGatewayID)
		assert.Equal(t, "gw-1", res.Hops[1].ViaGatewayName)
		assert.Equal(t, "203.0.113.52:1080", res.Hops[1].Target)
		assert.True(t, res.Hops[1].OK)

		// Hop 2->3: Gw2 -> Node B
		assert.Equal(t, "gateway", res.Hops[2].FromKind)
		assert.Equal(t, "node", res.Hops[2].ToKind)
		assert.Equal(t, &gw2.ID, res.Hops[2].FromGatewayID)
		assert.Equal(t, &nB.ID, res.Hops[2].ToNodeID)
		assert.Equal(t, &gw2.ID, res.Hops[2].ViaGatewayID)
		assert.Equal(t, "gw-2", res.Hops[2].ViaGatewayName)
		assert.Equal(t, "198.51.100.2:8444", res.Hops[2].Target)
		assert.True(t, res.Hops[2].OK)

		require.NotNil(t, res.GatewayProbe)
		assert.True(t, res.GatewayProbe.OK)

		// Verify exact agent payloads:
		require.Len(t, upstreamCalls, 3)
		// 1) Node A -> Gw1 (no dialers)
		assert.Equal(t, "node-a", upstreamCalls[0].node)
		assert.Empty(t, upstreamCalls[0].req.DialerChainJSON)
		// 2) Gw1 -> Gw2 (dialer [Gw1])
		assert.Equal(t, "node-a", upstreamCalls[1].node)
		require.Len(t, upstreamCalls[1].req.DialerChainJSON, 1)
		assert.Contains(t, string(upstreamCalls[1].req.DialerChainJSON[0]), "203.0.113.51")
		// 3) Node B -> egress Gw3 (no dialers; anchor reset to node-b)
		assert.Equal(t, "node-b", upstreamCalls[2].node)
		assert.Empty(t, upstreamCalls[2].req.DialerChainJSON)

		require.Len(t, transitCalls, 1)
		assert.Equal(t, "node-a", transitCalls[0].node)
		assert.Empty(t, transitCalls[0].req.DialerOutboundJSON)
		require.Len(t, transitCalls[0].req.DialerChainJSON, 2)
		assert.Contains(t, string(transitCalls[0].req.DialerChainJSON[0]), "203.0.113.51")
		assert.Contains(t, string(transitCalls[0].req.DialerChainJSON[1]), "203.0.113.52")
	})

	t.Run("gateway failure skips dependent links while probing subsequent Node segment independently", func(t *testing.T) {
		var transitNodes []string
		factory := &scriptedAgentFactory{
			probeUpstreamFn: func(_ context.Context, _ store.Node, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
				return &proto.ProbeUpstreamResponse{OK: false, Error: "gw1 timeout"}, nil
			},
			probeTransitFn: func(_ context.Context, node store.Node, _ proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
				transitNodes = append(transitNodes, node.Name)
				return &proto.ProbeTransitResponse{OK: true, RTTMs: 6}, nil
			},
		}
		st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		nA := seedTestAdapterNode(t, st, box, "node-a", "127.0.0.1:19311", "198.51.100.1", "10.250.0.1")
		nB := seedTestAdapterNode(t, st, box, "node-b", "127.0.0.1:19312", "198.51.100.2", "10.250.0.2")
		nC := seedTestAdapterNode(t, st, box, "node-c", "127.0.0.1:19313", "198.51.100.3", "10.250.0.3")
		gw1, err := gwSvc.CreateGateway(ctx, "admin", "gw-1", "socks5://u:p@203.0.113.51:1080#GW1")
		require.NoError(t, err)
		gw2, err := gwSvc.CreateGateway(ctx, "admin", "gw-2", "socks5://u:p@203.0.113.52:1080#GW2")
		require.NoError(t, err)

		ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "isolation-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, Kind: store.ChainHopKindGateway, GatewayID: &gw2.ID, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 3, Kind: store.ChainHopKindNode, NodeID: &nB.ID, TransitFamily: topology.TransitFamilyIPv4},
				{HopOrder: 4, Kind: store.ChainHopKindNode, NodeID: &nC.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		})
		require.NoError(t, err)

		res, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "http://198.51.100.99/ip")
		require.NoError(t, err)
		assert.False(t, res.OK)
		require.Len(t, res.Hops, 4)

		assert.False(t, res.Hops[0].OK)
		assert.False(t, res.Hops[0].Skipped)
		assert.Equal(t, "gw1 timeout", res.Hops[0].Error)

		assert.False(t, res.Hops[1].OK)
		assert.True(t, res.Hops[1].Skipped)
		assert.Equal(t, "skipped: previous gateway hop failed", res.Hops[1].Error)

		assert.False(t, res.Hops[2].OK)
		assert.True(t, res.Hops[2].Skipped)
		assert.Equal(t, "skipped: previous gateway hop failed", res.Hops[2].Error)

		assert.True(t, res.Hops[3].OK, "Node B -> Node C must still probe independently")
		assert.False(t, res.Hops[3].Skipped)
		assert.Equal(t, []string{"node-b"}, transitNodes)
	})

	t.Run("trailing gateway hop before chains.gateway_id passes dialer chain and skips on failure", func(t *testing.T) {
		var failGW1 atomic.Bool
		var failGW2 atomic.Bool
		var calls []*proto.ProbeUpstreamRequest
		factory := &scriptedAgentFactory{
			probeUpstreamFn: func(_ context.Context, _ store.Node, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
				calls = append(calls, req)
				if failGW1.Load() {
					return &proto.ProbeUpstreamResponse{OK: false, Error: "gw1 down"}, nil
				}
				if failGW2.Load() && len(req.DialerChainJSON) > 0 {
					return &proto.ProbeUpstreamResponse{OK: false, Error: "gw2 egress timeout"}, nil
				}
				return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 9, EgressIP: "198.51.100.99"}, nil
			},
		}
		st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

		nA := seedTestAdapterNode(t, st, box, "node-a", "127.0.0.1:19321", "198.51.100.1", "10.250.0.1")
		gw1, err := gwSvc.CreateGateway(ctx, "admin", "gw-1", "socks5://u:p@203.0.113.51:1080#GW1")
		require.NoError(t, err)
		gw2, err := gwSvc.CreateGateway(ctx, "admin", "gw-2", "socks5://u:p@203.0.113.52:1080#GW2")
		require.NoError(t, err)

		ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
			Name:       "trailing-gw-egress",
			EntryPort:  443,
			EgressMode: topology.ChainModeGateway,
			GatewayID:  &gw2.ID,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nA.ID},
				{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw1.ID, TransitFamily: topology.TransitFamilyAuto},
			},
		})
		require.NoError(t, err)

		resOK, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "http://198.51.100.99/ip")
		require.NoError(t, err)
		assert.True(t, resOK.OK)
		assert.NotNil(t, resOK.ProbedAt)
		require.Len(t, calls, 2)
		assert.Empty(t, calls[0].DialerChainJSON)
		require.Len(t, calls[1].DialerChainJSON, 1)
		assert.Contains(t, string(calls[1].DialerChainJSON[0]), "203.0.113.51")

		// Verify healthy probe summary was persisted to the chain row.
		storedOK, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		require.NotNil(t, storedOK.LastProbeOK)
		assert.True(t, *storedOK.LastProbeOK)
		assert.Equal(t, "ok", storedOK.LastProbeStatus)
		assert.Equal(t, int64(9), storedOK.LastProbeRTTMs)
		assert.Empty(t, storedOK.LastProbeError)
		assert.NotNil(t, storedOK.LastProbeAt)

		// Now fail Gw1 -> trailing egress Gw2 must be skipped without RPC.
		calls = nil
		failGW1.Store(true)
		resFail, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "http://198.51.100.99/ip")
		require.NoError(t, err)
		assert.False(t, resFail.OK)
		assert.NotNil(t, resFail.ProbedAt)
		require.Len(t, calls, 1, "trailing egress gateway must not invoke agent RPC when preceding gateway hop failed")
		require.NotNil(t, resFail.GatewayProbe)
		assert.False(t, resFail.GatewayProbe.OK)
		assert.Equal(t, "skipped: previous gateway hop failed", resFail.GatewayProbe.Error)

		// Verify failed probe summary overwrote the persisted chain row.
		storedFail, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		require.NotNil(t, storedFail.LastProbeOK)
		assert.False(t, *storedFail.LastProbeOK)
		assert.Equal(t, "failed", storedFail.LastProbeStatus)
		assert.Equal(t, int64(0), storedFail.LastProbeRTTMs)
		assert.Contains(t, storedFail.LastProbeError, "gw1 down")
		assert.NotNil(t, storedFail.LastProbeAt)

		// Partial multi-hop failure (hop 1 succeeds with 9 ms, egress gw2 fails):
		// persisted last_probe_rtt_ms must still be 0, never partial hop latency.
		calls = nil
		failGW1.Store(false)
		failGW2.Store(true)
		resPartialFail, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "http://198.51.100.99/ip")
		require.NoError(t, err)
		assert.False(t, resPartialFail.OK)
		require.Len(t, calls, 2)
		storedPartialFail, err := st.GetChainByID(ctx, ch.ID)
		require.NoError(t, err)
		require.NotNil(t, storedPartialFail.LastProbeOK)
		assert.False(t, *storedPartialFail.LastProbeOK)
		assert.Equal(t, "failed", storedPartialFail.LastProbeStatus)
		assert.Equal(t, int64(0), storedPartialFail.LastProbeRTTMs)
		assert.Contains(t, storedPartialFail.LastProbeError, "gw2 egress timeout")
	})
}

func TestProbeChainWG0TCPModeAndCompatibility(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var (
		mu          sync.Mutex
		transitReqs []proto.ProbeTransitRequest
		probeMode   = "ok"
	)
	factory := &scriptedAgentFactory{
		probeTransitFn: func(_ context.Context, _ store.Node, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			mu.Lock()
			transitReqs = append(transitReqs, req)
			mode := probeMode
			mu.Unlock()
			switch mode {
			case "closed":
				return &proto.ProbeTransitResponse{OK: false, RTTMs: 2, Error: "dial tcp 10.250.0.2:8444: connection refused"}, nil
			case "old_agent_400":
				return nil, &proto.APIError{StatusCode: http.StatusBadRequest, Code: "invalid_json", Message: "proto: invalid JSON payload"}
			case "nil_resp":
				return nil, nil
			default:
				return &proto.ProbeTransitResponse{OK: true, RTTMs: 9}, nil
			}
		},
	}

	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})
	n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19401", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19402", "198.51.100.2", "10.250.0.2")

	ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "wg0-tcp-probe",
		EntryPort:  8445,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)

	// 1. Reachable wg0 transit probes with Mode="tcp", empty SNI, Skipped=false.
	resOK, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.True(t, resOK.OK)
	require.Len(t, resOK.Hops, 1)
	assert.True(t, resOK.Hops[0].OK)
	assert.False(t, resOK.Hops[0].Skipped)
	assert.Equal(t, int64(9), resOK.Hops[0].RTTMs)
	assert.Equal(t, "10.250.0.2:8444", resOK.Hops[0].Target)

	mu.Lock()
	require.Len(t, transitReqs, 1)
	assert.Equal(t, proto.TransitProbeModeTCP, transitReqs[0].Mode)
	assert.Equal(t, "10.250.0.2", transitReqs[0].TargetIP)
	assert.Equal(t, 8444, transitReqs[0].Port)
	assert.Empty(t, transitReqs[0].SNI)
	mu.Unlock()

	// 2. Closed port / refused returns OK=false, Skipped=false with sanitized error.
	mu.Lock()
	probeMode = "closed"
	mu.Unlock()
	resClosed, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.False(t, resClosed.OK)
	require.Len(t, resClosed.Hops, 1)
	assert.False(t, resClosed.Hops[0].OK)
	assert.False(t, resClosed.Hops[0].Skipped)
	assert.Contains(t, resClosed.Hops[0].Error, "connection refused")

	// 3. Old-agent HTTP 400 error returns OK=false, Skipped=false with sanitized error and no panic.
	mu.Lock()
	probeMode = "old_agent_400"
	mu.Unlock()
	resOldAgent, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.False(t, resOldAgent.OK)
	require.Len(t, resOldAgent.Hops, 1)
	assert.False(t, resOldAgent.Hops[0].OK)
	assert.False(t, resOldAgent.Hops[0].Skipped)
	assert.Contains(t, resOldAgent.Hops[0].Error, "HTTP 400")

	// 4. Nil response with nil error guards against nil pointer dereference.
	mu.Lock()
	probeMode = "nil_resp"
	mu.Unlock()
	resNil, err := chSvc.ProbeChain(ctx, "admin", ch.ID, "")
	require.NoError(t, err)
	assert.False(t, resNil.OK)
	require.Len(t, resNil.Hops, 1)
	assert.False(t, resNil.Hops[0].OK)
	assert.False(t, resNil.Hops[0].Skipped)
	assert.Equal(t, "probe returned empty response", resNil.Hops[0].Error)

	// 5. Missing wg_ip fails closed without calling agent RPC.
	nNoWG := seedTestAdapterNode(t, st, box, "node-no-wg", "127.0.0.1:19403", "198.51.100.3", "")
	chNoWG, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "wg0-missing-ip",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &nNoWG.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)
	mu.Lock()
	reqsBefore := len(transitReqs)
	mu.Unlock()
	resMissing, err := chSvc.ProbeChain(ctx, "admin", chNoWG.ID, "")
	require.NoError(t, err)
	assert.False(t, resMissing.OK)
	require.Len(t, resMissing.Hops, 1)
	assert.False(t, resMissing.Hops[0].OK)
	assert.False(t, resMissing.Hops[0].Skipped)
	assert.Contains(t, resMissing.Hops[0].Error, "has no wg_ip")
	mu.Lock()
	assert.Len(t, transitReqs, reqsBefore)
	mu.Unlock()
}

func TestIPv6TransitSenderValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	relayV4Only := seedTestAdapterNode(t, st, box, "relay-v4", "127.0.0.1:19501", "198.51.100.1", "10.250.0.1")
	relayDual := seedTestAdapterNode(t, st, box, "relay-dual", "127.0.0.1:19502", "198.51.100.2", "10.250.0.2")
	relayDual.PublicIPv6 = "2001:db8::1"
	require.NoError(t, st.UpdateNode(ctx, relayDual))

	exitDual := seedTestAdapterNode(t, st, box, "exit-dual", "127.0.0.1:19503", "198.51.100.3", "10.250.0.3")
	exitDual.PublicIPv6 = "2001:db8::2"
	require.NoError(t, st.UpdateNode(ctx, exitDual))

	exitV4Only := seedTestAdapterNode(t, st, box, "exit-v4", "127.0.0.1:19504", "198.51.100.4", "10.250.0.4")

	gw, err := gwSvc.CreateGateway(ctx, "admin", "gw-v6-bridge", "socks5://u:p@203.0.113.55:1080#GWV6")
	require.NoError(t, err)

	// 1. Enabled ipv6 hop from IPv4-only managed node fails closed naming the sender node.
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "bad-sender-v6",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relayV4Only.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitDual.ID, TransitFamily: topology.TransitFamilyIPv6},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "relay-v4")
	assert.Contains(t, err.Error(), "public_ipv6")

	// 2. Enabled ipv6 hop to IPv4-only target node fails closed naming the target node.
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "bad-target-v6",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relayDual.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitV4Only.ID, TransitFamily: topology.TransitFamilyIPv6},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "exit-v4")
	assert.Contains(t, err.Error(), "public_ipv6")

	// 3. Enabled ipv6 hop between dual-stack nodes succeeds and reconciles cleanly.
	chOK, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "dual-v6-chain",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relayDual.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitDual.ID, TransitFamily: topology.TransitFamilyIPv6},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, topology.TransitFamilyIPv6, chOK.Hops[1].TransitFamily)

	// 4. Preceding external gateway does NOT require public_ipv6 on entry node.
	chViaGW, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "v4-gw-v6-chain",
		EntryPort:  4443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relayV4Only.ID},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: topology.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exitDual.ID, TransitFamily: topology.TransitFamilyIPv6},
		},
	})
	require.NoError(t, err)
	assert.Len(t, chViaGW.Hops, 3)

	// 5. Disabled draft chain with missing sender IPv6 can be saved, but enabling it via UpdateChain fails closed.
	draft, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "draft-v6",
		EntryPort:  4444,
		EgressMode: topology.ChainModeDirect,
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relayV4Only.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitDual.ID, TransitFamily: topology.TransitFamilyIPv6},
		},
	})
	require.NoError(t, err)
	draft.Enabled = true
	_, err = chSvc.UpdateChain(ctx, "admin", draft)
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "relay-v4")
}

func TestUpdateChainReallocatesCollidingClientUUIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19601", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19602", "198.51.100.2", "10.250.0.2")

	ch1, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "chain-1",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID}},
	})
	require.NoError(t, err)

	ch2, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "chain-2",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n2.ID}},
	})
	require.NoError(t, err)

	ch3, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "chain-3",
		EntryPort:  4443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID}},
	})
	require.NoError(t, err)

	// Seed two active users/subscriptions bound to ch1, ch2, and ch3 with their shared default VLESS UUID
	// (valid initially because ch1 is n1:443, ch2 is n2:443, and ch3 is n1:4443).
	aliceUUID := "11111111-1111-4111-8111-111111111111"
	bobUUID := "22222222-2222-4222-8222-222222222222"

	uAlice := &store.User{Username: "alice", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, uAlice))
	subAlice := &store.Subscription{
		UserID:    uAlice.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: aliceUUID,
		SubToken:  "alice_collide_tok_01",
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subAlice))
	require.NoError(t, st.SetSubscriptionChains(ctx, subAlice.ID, []store.SubscriptionChain{
		{ChainID: ch1.ID, ClientUUID: aliceUUID},
		{ChainID: ch2.ID, ClientUUID: aliceUUID},
		{ChainID: ch3.ID, ClientUUID: aliceUUID},
	}))

	uBob := &store.User{Username: "bob", Status: topology.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, uBob))
	subBob := &store.Subscription{
		UserID:    uBob.ID,
		Name:      "laptop",
		XrayEmail: "bob/laptop",
		VLESSUUID: bobUUID,
		SubToken:  "bob_collide_tok_0001",
		Status:    topology.UserStatusActive,
	}
	require.NoError(t, st.CreateSubscription(ctx, subBob))
	require.NoError(t, st.SetSubscriptionChains(ctx, subBob.ID, []store.SubscriptionChain{
		{ChainID: ch1.ID, ClientUUID: bobUUID},
		{ChainID: ch2.ID, ClientUUID: bobUUID},
	}))

	// Converge chain-2 onto (node-1, 443) -> UpdateChain must reallocate colliding client_uuids
	// on chain-2 before ReconcileCluster so Xray config generation succeeds without duplicate client_uuid!
	ch2.Hops = []store.ChainHop{
		{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
	}
	_, err = chSvc.UpdateChain(ctx, "admin", ch2)
	require.NoError(t, err)
	_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	aliceBindings, err := st.ListSubscriptionChains(ctx, subAlice.ID)
	require.NoError(t, err)
	aliceByChain := make(map[int64]string, len(aliceBindings))
	for _, b := range aliceBindings {
		aliceByChain[b.ChainID] = b.ClientUUID
	}
	assert.Equal(t, aliceUUID, aliceByChain[ch1.ID], "existing chain-1 client_uuid must remain untouched")
	assert.NotEqual(t, aliceUUID, aliceByChain[ch2.ID], "converging chain-2 must receive a fresh client_uuid")
	assert.NotEmpty(t, aliceByChain[ch2.ID])
	assert.Equal(t, aliceUUID, aliceByChain[ch3.ID], "unrelated custom-port chain-3 client_uuid must remain untouched")

	bobBindings, err := st.ListSubscriptionChains(ctx, subBob.ID)
	require.NoError(t, err)
	bobByChain := make(map[int64]string, len(bobBindings))
	for _, b := range bobBindings {
		bobByChain[b.ChainID] = b.ClientUUID
	}
	assert.Equal(t, bobUUID, bobByChain[ch1.ID])
	assert.NotEqual(t, bobUUID, bobByChain[ch2.ID])
	assert.NotEqual(t, aliceByChain[ch2.ID], bobByChain[ch2.ID])

	// Verify latest Xray config pushed to node-1 contains all 4 distinct UUIDs on port 443.
	calls := factory.snapshotCalls()
	var lastN1Cfg []byte
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].nodeName == "node-1" {
			lastN1Cfg = calls[i].cfgJSON
			break
		}
	}
	require.NotEmpty(t, lastN1Cfg)
	for _, wantUUID := range []string{aliceUUID, aliceByChain[ch2.ID], bobUUID, bobByChain[ch2.ID]} {
		assert.Contains(t, string(lastN1Cfg), wantUUID)
	}

	// Rollback atomicity: if ValidateCluster fails after reallocating chain-3's colliding client_uuid,
	// both chain-3 AND alice's subscription_chains binding must revert cleanly to pre-update state.
	origN1Key := n1.RealityPrivateKeyEnc
	n1.RealityPrivateKeyEnc = "corrupt-key-to-fail-validation"
	require.NoError(t, st.UpdateNode(ctx, n1))
	ch3.EntryPort = 0
	_, err = chSvc.UpdateChain(ctx, "admin", ch3)
	require.ErrorIs(t, err, ErrChainReconcileFailed)
	require.NotErrorIs(t, err, ErrChainRevertFailed)
	n1.RealityPrivateKeyEnc = origN1Key
	require.NoError(t, st.UpdateNode(ctx, n1))

	revertedCh3, err := st.GetChainByID(ctx, ch3.ID)
	require.NoError(t, err)
	assert.Equal(t, 4443, revertedCh3.EntryPort)

	aliceAfterRollback, err := st.ListSubscriptionChains(ctx, subAlice.ID)
	require.NoError(t, err)
	for _, b := range aliceAfterRollback {
		if b.ChainID == ch3.ID {
			assert.Equal(t, aliceUUID, b.ClientUUID, "rollback must restore pre-update client_uuid")
		}
	}
}

func TestChainAdapterDetachedSyncAndAuditOnCanceledCallerContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	n1 := seedTestAdapterNode(t, st, box, "node-1", "127.0.0.1:19301", "198.51.100.1", "10.250.0.1")
	n2 := seedTestAdapterNode(t, st, box, "node-2", "127.0.0.1:19302", "198.51.100.2", "10.250.0.2")

	var activeCancel context.CancelFunc
	factory.applyFn = func(applyCtx context.Context, _ store.Node, _ *proto.ApplyConfigRequest, _ int) error {
		if activeCancel != nil {
			activeCancel()
		}
		require.NoError(t, applyCtx.Err(), "ReconcileCluster must run on detached non-canceled context")
		_, hasDeadline := applyCtx.Deadline()
		require.True(t, hasDeadline, "detached sync context must have bounded timeout")
		return nil
	}

	// 1. CreateChain: request context canceled mid-reconcile still completes reconcile + audit (no spurious rollback).
	createCtx, cancelCreate := context.WithCancel(ctx)
	activeCancel = cancelCreate
	created, err := chSvc.CreateChain(createCtx, "admin", &store.Chain{
		Name:       "detached-create",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &n1.ID},
			{HopOrder: 1, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	gotCreated, err := st.GetChainByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "detached-create", gotCreated.Name)

	createAudit, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "chain.create", Limit: 10})
	require.NoError(t, err)
	require.Len(t, createAudit, 1)
	assert.Contains(t, createAudit[0].MetaJSON, "detached-create")

	// 2. UpdateChain: request context canceled mid-reconcile still completes reconcile + audit.
	updateCtx, cancelUpdate := context.WithCancel(ctx)
	activeCancel = cancelUpdate
	gotCreated.EntryPort = 8445
	updated, err := chSvc.UpdateChain(updateCtx, "admin", gotCreated)
	require.NoError(t, err)
	assert.Equal(t, 8445, updated.EntryPort)

	updateAudit, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "chain.update", Limit: 10})
	require.NoError(t, err)
	require.Len(t, updateAudit, 1)
	assert.Contains(t, updateAudit[0].MetaJSON, `"entry_port":8445`)

	// 3. DeleteChain: request context canceled mid-reconcile still completes reconcile + audit.
	deleteCtx, cancelDelete := context.WithCancel(ctx)
	activeCancel = cancelDelete
	require.NoError(t, chSvc.DeleteChain(deleteCtx, "admin", created.ID))

	_, err = st.GetChainByID(ctx, created.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	deleteAudit, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "chain.delete", Limit: 10})
	require.NoError(t, err)
	require.Len(t, deleteAudit, 1)
	assert.Contains(t, deleteAudit[0].MetaJSON, "detached-create")
}

func TestChainServiceAdapterBehindSNIMuxEntryPortValidationAndReconcile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	nMux := seedTestAdapterNode(t, st, box, "mux-node", "127.0.0.1:19401", "198.51.100.41", "10.250.0.41")
	nMux.ExitSNIMux = true
	nMux.DirectPort = 8443
	require.NoError(t, st.UpdateNode(ctx, nMux))

	var lastApplied string
	factory.applyFn = func(_ context.Context, _ store.Node, req *proto.ApplyConfigRequest, _ int) error {
		lastApplied = string(req.ConfigJSON)
		return nil
	}

	// 1. entry_port: 443 on behind_sni_mux=true node succeeds and routes to 127.0.0.1:8443 with acceptProxyProtocol: true.
	c443, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "mux-443",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nMux.ID}},
	})
	require.NoError(t, err)
	require.NotNil(t, c443)
	_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Contains(t, lastApplied, `"tag":"client-v4"`)
	assert.Contains(t, lastApplied, `"listen":"127.0.0.1"`)
	assert.Contains(t, lastApplied, `"port":8443`)
	assert.Contains(t, lastApplied, `"acceptProxyProtocol":true`)
	assert.NotContains(t, lastApplied, `"client-p443"`)

	// 2. Adding a second chain with entry_port: 0 on the same behind_sni_mux=true node shares the single listener group.
	c0, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "mux-0",
		EntryPort:  0,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nMux.ID}},
	})
	require.NoError(t, err)
	require.NotNil(t, c0)
	_, err = chSvc.Syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(lastApplied, `"tag":"client-v4"`), "entry_port 0 and 443 must deduplicate into one listener")

	// 3. Creating a chain with entry_port == direct_port (8443) fails closed with ErrInvalidInput BEFORE persistence/reconcile.
	callsBefore := len(factory.snapshotCalls())
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "mux-collide-8443",
		EntryPort:  8443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &nMux.ID}},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "collides with direct_port (8443)")
	assert.Len(t, factory.snapshotCalls(), callsBefore, "invalid entry_port must fail before reconcile")

	// 4. Updating an existing chain to entry_port == direct_port (8443) also fails closed with ErrInvalidInput.
	c443.EntryPort = 8443
	_, err = chSvc.UpdateChain(ctx, "admin", c443)
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Contains(t, err.Error(), "collides with direct_port (8443)")
	assert.Len(t, factory.snapshotCalls(), callsBefore)
}

func TestGatewayServiceAdapterProbeRawGatewayDryRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, _ := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	nXray := seedTestAdapterNode(t, st, box, "probe-xray", "127.0.0.1:19501", "198.51.100.51", "10.250.0.51")

	nDisabled := seedTestAdapterNode(t, st, box, "probe-disabled", "127.0.0.1:19502", "198.51.100.52", "10.250.0.52")
	nDisabled.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, nDisabled))

	nNone := seedTestAdapterNode(t, st, box, "probe-none", "127.0.0.1:19503", "198.51.100.53", "10.250.0.53")
	nNone.CoreType = "none"
	require.NoError(t, st.UpdateNode(ctx, nNone))

	secretUUID := "11111111-2222-4333-8444-555555555599"
	rawVLESS := "vless://" + secretUUID + "@203.0.113.88:443?type=tcp&security=tls&sni=up.example.com#dryrun-gw"

	var lastOutbound string
	factory.probeUpstreamFn = func(_ context.Context, _ store.Node, req *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
		lastOutbound = string(req.OutboundJSON)
		return &proto.ProbeUpstreamResponse{
			OK:       true,
			RTTMs:    37,
			EgressIP: "203.0.113.88",
		}, nil
	}

	// 1. Successful dry-run probe returns RTT + EgressIP without creating any DB row.
	res, err := gwSvc.ProbeRawGateway(ctx, "admin", rawVLESS, nXray.ID, "http://198.51.100.99/ip")
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, int64(37), res.RTTMs)
	assert.Equal(t, "203.0.113.88", res.EgressIP)
	assert.Contains(t, lastOutbound, `"tag":"egress-gw-preview"`)
	assert.Contains(t, lastOutbound, `"address":"203.0.113.88"`)

	gws, err := st.ListExternalGateways(ctx)
	require.NoError(t, err)
	assert.Empty(t, gws, "dry-run probe must not persist any external gateway")

	audits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "gateway.probe_raw", Limit: 10})
	require.NoError(t, err)
	require.Len(t, audits, 1)
	assert.NotContains(t, audits[0].MetaJSON, secretUUID)
	assert.Contains(t, audits[0].MetaJSON, `"protocol":"vless"`)

	// 2. Failed upstream probe (ok:false) returns ProbeResult with sanitized error and no DB write.
	factory.probeUpstreamFn = func(_ context.Context, _ store.Node, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
		return &proto.ProbeUpstreamResponse{
			OK:    false,
			RTTMs: 1200,
			Error: "tls handshake timeout\nline2",
		}, nil
	}
	failRes, err := gwSvc.ProbeRawGateway(ctx, "admin", rawVLESS, 0, "")
	require.NoError(t, err)
	assert.False(t, failRes.OK)
	assert.Equal(t, int64(1200), failRes.RTTMs)
	assert.Equal(t, "tls handshake timeout line2", failRes.Error)

	// 3. Fail-closed validation checks: loopback, cluster IP, insecure TLS, forbidden probe URL, disabled node, none core.
	_, err = gwSvc.ProbeRawGateway(ctx, "admin", "socks5://127.0.0.1:1080", nXray.ID, "")
	require.ErrorIs(t, err, upstream.ErrForbiddenAddress)

	_, err = gwSvc.ProbeRawGateway(ctx, "admin", "socks5://198.51.100.51:1080", nXray.ID, "")
	require.ErrorIs(t, err, upstream.ErrClusterIPForbidden)

	_, err = gwSvc.ProbeRawGateway(ctx, "admin", "vless://"+secretUUID+"@203.0.113.88:443?security=tls&allowInsecure=1", nXray.ID, "")
	require.ErrorIs(t, err, upstream.ErrInsecureTLS)

	_, err = gwSvc.ProbeRawGateway(ctx, "admin", rawVLESS, nXray.ID, "http://127.0.0.1/ip")
	require.ErrorIs(t, err, upstream.ErrForbiddenAddress)

	_, err = gwSvc.ProbeRawGateway(ctx, "admin", rawVLESS, nDisabled.ID, "")
	require.ErrorIs(t, err, clustersync.ErrNodeDisabled)

	_, err = gwSvc.ProbeRawGateway(ctx, "admin", rawVLESS, nNone.ID, "")
	require.ErrorIs(t, err, clustersync.ErrCoreNotConfigured)
}

func TestResolveTransitProbeTargetDomainCDNAndALPN(t *testing.T) {
	t.Parallel()

	anchor := store.Node{ID: 1, Name: "sb-entry", CoreType: "singbox"}
	exitNode := store.Node{
		ID:           2,
		Name:         "xray-exit",
		CoreType:     "xray",
		PublicIPv4:   "198.51.100.20",
		PublicIPv6:   "2001:db8::20",
		PublicDomain: "exit.example.com",
		RealitySNI:   "exit.example.com",
		TransitPort:  8444,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"cdn-dom","port":8445,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"cdn-tr.example.com","tls_alpn":["h2","http/1.1"],"cdn_host":"edge-cdn.example.com","cdn_port":443},
				{"tag":"cdn-ip","port":8446,"transport":"ws","security_mode":"tls","tls_cert_source":"managed_acme","tls_sni":"ip-tr.example.com","cdn_host":"203.0.113.44","cdn_port":8446},
				{"tag":"sb-vis","port":8447,"transport":"vision","security_mode":"reality","reality_sni":"vis.example.com"}
			]
		}`,
		Enabled: true,
	}

	// Domain cdn_host populates TargetHost + TargetFamily + ALPN with empty TargetIP.
	reqDom, addrDom, errMsg := resolveTransitProbeTargetWithRegistry(nil, 0, "", anchor, resolvedProbeHop{
		hop:  store.ChainHop{HopOrder: 1, Kind: store.ChainHopKindNode, TransitInboundTag: "cdn-dom"},
		node: exitNode,
	}, "cdn-dom", topology.TransitFamilyIPv6, nil)
	require.Empty(t, errMsg)
	assert.Equal(t, "edge-cdn.example.com:443", addrDom)
	assert.Empty(t, reqDom.TargetIP)
	assert.Equal(t, "edge-cdn.example.com", reqDom.TargetHost)
	assert.Equal(t, topology.TransitFamilyIPv6, reqDom.TargetFamily)
	assert.Equal(t, 443, reqDom.Port)
	assert.Equal(t, "cdn-tr.example.com", reqDom.SNI)
	assert.Equal(t, []string{"h2", "http/1.1"}, reqDom.ALPN)

	// IP literal cdn_host populates TargetIP with empty TargetHost.
	reqIP, addrIP, errMsg := resolveTransitProbeTargetWithRegistry(nil, 0, "", anchor, resolvedProbeHop{
		hop:  store.ChainHop{HopOrder: 1, Kind: store.ChainHopKindNode, TransitInboundTag: "cdn-ip"},
		node: exitNode,
	}, "cdn-ip", topology.TransitFamilyIPv4, nil)
	require.Empty(t, errMsg)
	assert.Equal(t, "203.0.113.44:8446", addrIP)
	assert.Equal(t, "203.0.113.44", reqIP.TargetIP)
	assert.Empty(t, reqIP.TargetHost)
	assert.Empty(t, reqIP.TargetFamily)

	// Direct IP named REALITY inbound uses node IP + named port + named SNI.
	reqVis, addrVis, errMsg := resolveTransitProbeTargetWithRegistry(nil, 0, "", anchor, resolvedProbeHop{
		hop:  store.ChainHop{HopOrder: 1, Kind: store.ChainHopKindNode, TransitInboundTag: "sb-vis"},
		node: exitNode,
	}, "sb-vis", topology.TransitFamilyIPv4, nil)
	require.Empty(t, errMsg)
	assert.Equal(t, "198.51.100.20:8447", addrVis)
	assert.Equal(t, "198.51.100.20", reqVis.TargetIP)
	assert.Empty(t, reqVis.TargetHost)
	assert.Equal(t, "vis.example.com", reqVis.SNI)
}

func TestResolveTransitProbeTargetAnyTLSSingbox(t *testing.T) {
	t.Parallel()

	anchor := store.Node{ID: 1, Name: "sb-relay", CoreType: core.CoreTypeSingbox}
	exitNode := &store.Node{
		ID:           2,
		Name:         "sb-exit",
		CoreType:     core.CoreTypeSingbox,
		PublicIPv4:   "198.51.100.30",
		PublicDomain: "exit.example.com",
		TransitPort:  8444,
		CoreConfigJSON: `{
			"transit_inbounds": [{
				"tag": "anytls-8445",
				"protocol": "anytls",
				"port": 8445,
				"security_mode": "tls",
				"tls_cert_file": "/etc/sing-box/cert.pem",
				"tls_key_file": "/etc/sing-box/key.pem",
				"tls_sni": "anytls.example.com",
				"tls_alpn": ["h2"]
			}]
		}`,
		Enabled: true,
	}

	req, addr, errMsg := resolveTransitProbeTargetWithRegistry(nil, 0, "", anchor, resolvedProbeHop{
		hop:  store.ChainHop{HopOrder: 1, Kind: store.ChainHopKindNode, TransitInboundTag: "anytls-8445"},
		node: *exitNode,
	}, "anytls-8445", topology.TransitFamilyIPv4, nil)
	require.Empty(t, errMsg)
	assert.Equal(t, "198.51.100.30:8445", addr)
	assert.Equal(t, "198.51.100.30", req.TargetIP)
	assert.Equal(t, 8445, req.Port)
	assert.Equal(t, "anytls.example.com", req.SNI)
	assert.Equal(t, []string{"h2"}, req.ALPN)
	assert.Empty(t, req.Mode)
}

func TestChainAndGatewayValidateBeforeCommitNeverPersistsInvalidState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	var failValidationDNS atomic.Bool
	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		ResolveIPs: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host == "gw-vbc.example.com" && failValidationDNS.Load() {
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	gwSvc.Syncer = syncer
	chSvc.Syncer = syncer
	gwSvc.ResolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
	}

	n1 := seedTestAdapterNode(t, st, box, "vbc-node-1", "127.0.0.1:19201", "198.51.100.11", "10.250.0.11")
	n2 := seedTestAdapterNode(t, st, box, "vbc-node-2", "127.0.0.1:19202", "198.51.100.12", "10.250.0.12")

	// Seed a valid external gateway + chain + subscription binding.
	gw, err := gwSvc.CreateGateway(ctx, "admin", "vbc-gw", "socks5://user1:pass1@gw-vbc.example.com:1080")
	require.NoError(t, err)

	baseChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "vbc-base",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		},
	})
	require.NoError(t, err)

	user := &store.User{Username: "vbc-user", Status: "active"}
	require.NoError(t, st.CreateUser(ctx, user))
	sub := &store.Subscription{
		UserID:    user.ID,
		Name:      "main",
		XrayEmail: "vbc-user/main",
		VLESSUUID: "11111111-1111-4111-8111-111111111111",
		SubToken:  "vbc-sub-token-01",
		Status:    "active",
	}
	require.NoError(t, st.CreateSubscription(ctx, sub))
	require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []store.SubscriptionChain{
		{ChainID: baseChain.ID, ClientUUID: sub.VLESSUUID},
	}))

	// 1. Trigger ValidateClusterSnapshot failure (gateway hostname resolves to loopback during cluster dry-run):
	//    CreateChain must fail BEFORE inserting any chain row into PostgreSQL.
	failValidationDNS.Store(true)
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "vbc-should-not-commit",
		EntryPort:  8445,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		},
	})
	require.ErrorIs(t, err, ErrChainReconcileFailed)
	chainsAfterBadCreate, err := st.ListChains(ctx)
	require.NoError(t, err)
	require.Len(t, chainsAfterBadCreate, 1)
	assert.Equal(t, baseChain.ID, chainsAfterBadCreate[0].ID)

	// 2. UpdateChain failing ValidateClusterSnapshot must leave chains, hops, and subscription_chains untouched.
	_, err = chSvc.UpdateChain(ctx, "admin", &store.Chain{
		ID:         baseChain.ID,
		Name:       "vbc-base-bad-update",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.ErrorIs(t, err, ErrChainReconcileFailed)

	unchangedChain, err := st.GetChainByID(ctx, baseChain.ID)
	require.NoError(t, err)
	assert.Equal(t, "vbc-base", unchangedChain.Name)
	require.Len(t, unchangedChain.Hops, 1)

	unchangedBindings, err := st.ListSubscriptionChains(ctx, sub.ID)
	require.NoError(t, err)
	require.Len(t, unchangedBindings, 1)
	assert.Equal(t, sub.VLESSUUID, unchangedBindings[0].ClientUUID)

	// 3. UpdateGateway failing ValidateClusterSnapshot must fail before writing to DB, leaving gateway untouched.
	badName := "vbc-gw-bad"
	newRaw := "socks5://user2:pass2@gw-vbc.example.com:1080"
	_, err = gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{
		Name:      &badName,
		RawConfig: &newRaw,
	})
	require.ErrorIs(t, err, ErrChainReconcileFailed)

	unchangedGW, err := st.GetExternalGatewayByID(ctx, gw.ID)
	require.NoError(t, err)
	assert.Equal(t, "vbc-gw", unchangedGW.Name)

	// 4. Restore valid DNS and verify UpdateChain commits chain + hops + bindings atomically,
	//    and DeleteChain validates candidate snapshot before committing deletion.
	failValidationDNS.Store(false)
	secondChain, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "vbc-second",
		EntryPort:  8445,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		},
	})
	require.NoError(t, err)

	updated, err := chSvc.UpdateChain(ctx, "admin", &store.Chain{
		ID:         baseChain.ID,
		Name:       "vbc-base-twohop",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "vbc-base-twohop", updated.Name)
	require.Len(t, updated.Hops, 2)

	require.NoError(t, chSvc.DeleteChain(ctx, "admin", secondChain.ID))
	_, err = st.GetChainByID(ctx, secondChain.ID)
	require.ErrorIs(t, err, store.ErrNotFound)
	assert.Empty(t, factory.snapshotCalls(), "validate-before-commit DB mutations must not trigger implicit agent applies")
}

type applyChangesTestDNSProvider struct {
	zones []ipmgmt.DNSZone
}

var (
	_ ipmgmt.DNSProvider       = (*applyChangesTestDNSProvider)(nil)
	_ ipmgmt.TXTRecordProvider = (*applyChangesTestDNSProvider)(nil)
	_ ipmgmt.ZoneLister        = (*applyChangesTestDNSProvider)(nil)
)

func (p *applyChangesTestDNSProvider) Kind() string                             { return ipmgmt.ProviderKindCloudflare }
func (p *applyChangesTestDNSProvider) ValidateConfig(_ map[string]string) error { return nil }
func (p *applyChangesTestDNSProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{CanManageDNS: true, CanManageTXT: true}
}
func (p *applyChangesTestDNSProvider) ListZones(_ context.Context) ([]ipmgmt.DNSZone, error) {
	return p.zones, nil
}
func (p *applyChangesTestDNSProvider) UpdateRecords(_ context.Context, _ ipmgmt.DNSUpdateRequest) ([]ipmgmt.DNSRecordChange, error) {
	return nil, nil
}
func (p *applyChangesTestDNSProvider) UpsertTXTRecord(_ context.Context, _ ipmgmt.TXTUpsertRequest) (ipmgmt.TXTRecordChange, error) {
	return ipmgmt.TXTRecordChange{}, nil
}
func (p *applyChangesTestDNSProvider) DeleteTXTRecord(_ context.Context, _ ipmgmt.TXTDeleteRequest) error {
	return nil
}

type applyChangesTestProviderResolver struct {
	prov ipmgmt.DNSProvider
}

func (r *applyChangesTestProviderResolver) ResolveDNSProvider(_ context.Context, _ int64) (ipmgmt.DNSProvider, error) {
	return r.prov, nil
}

type applyChangesTestACMEIssuer struct {
	entered   chan struct{}
	release   chan struct{}
	once      sync.Once
	calls     atomic.Int32
	onIssueFn func(callNum int32)
}

func (a *applyChangesTestACMEIssuer) Issue(ctx context.Context, req certs.IssueRequest) (*certs.IssuedCert, error) {
	n := a.calls.Add(1)
	if a.onIssueFn != nil {
		a.onIssueFn(n)
	}
	a.once.Do(func() { close(a.entered) })
	select {
	case <-a.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ca, err := pki.InitCA()
	if err != nil {
		return nil, err
	}
	leaf, err := pki.IssueNodeCert(ca, req.Domain, []netip.Addr{netip.MustParseAddr("198.51.100.41")}, []string{req.Domain})
	if err != nil {
		return nil, err
	}
	return &certs.IssuedCert{
		CertPEM:     string(leaf.CertPEM),
		KeyPEM:      append([]byte(nil), leaf.KeyPEM...),
		NotAfter:    time.Now().UTC().Add(90 * 24 * time.Hour),
		Issuer:      "Test ACME",
		Fingerprint: strings.Repeat("c", 64),
	}, nil
}

type applyChangesTLSCapableClient struct {
	*scriptedAgentClient
}

var (
	_ clustersync.CoreAgentClient    = (*applyChangesTLSCapableClient)(nil)
	_ clustersync.TLSCertAgentClient = (*applyChangesTLSCapableClient)(nil)
)

func (c *applyChangesTLSCapableClient) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	if err := c.ctrl.onApply(ctx, c.node, &proto.ApplyConfigRequest{
		ConfigJSON:   []byte(req.Config),
		ExpectedHash: req.ExpectedHash,
	}); err != nil {
		return nil, err
	}
	return &proto.ApplyCoreConfigResponse{
		CoreType:    core.CoreTypeXray,
		Applied:     true,
		ConfigHash:  req.ExpectedHash,
		CoreVersion: "25.5.0",
	}, nil
}

func (c *applyChangesTLSCapableClient) ValidateCoreConfig(context.Context, *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	return &proto.ValidateCoreConfigResponse{Valid: true}, nil
}

func (c *applyChangesTLSCapableClient) Health(context.Context) (*proto.HealthResponse, error) {
	return &proto.HealthResponse{
		CoreType:    core.CoreTypeXray,
		CoreRunning: true,
		XrayRunning: true,
		TLSCertsDir: "/var/lib/waygate-agent/tls-certs",
	}, nil
}

func (c *applyChangesTLSCapableClient) GetCoreConfig(context.Context) (*proto.GetCoreConfigResponse, error) {
	return &proto.GetCoreConfigResponse{CoreType: core.CoreTypeXray}, nil
}

func (c *applyChangesTLSCapableClient) RestartCore(context.Context, *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	return &proto.RestartCoreResponse{Restarted: true}, nil
}

func (c *applyChangesTLSCapableClient) SyncTLSCerts(_ context.Context, req *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error) {
	synced := make([]proto.SyncedTLSCertInfo, 0, len(req.Certs))
	for _, item := range req.Certs {
		synced = append(synced, proto.SyncedTLSCertInfo{Domain: item.Domain})
	}
	return &proto.SyncTLSCertsResponse{
		Synced:  synced,
		Changed: true,
	}, nil
}

type applyChangesTLSCapableFactory struct {
	*scriptedAgentFactory
}

func (f *applyChangesTLSCapableFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	return &applyChangesTLSCapableClient{
		scriptedAgentClient: &scriptedAgentClient{node: node, ctrl: f.scriptedAgentFactory},
	}, nil
}

func TestApplyClusterChangesPreIssuesTLSOnceOutsideReconcileMu(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := storetest.Open(t)

	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	prov := &store.Provider{Name: "cf-apply-once", Kind: ipmgmt.ProviderKindCloudflare, Category: "dns", ConfigEnc: "v1:dummy"}
	require.NoError(t, st.CreateProvider(ctx, prov))

	n1 := seedTestAdapterNode(t, st, box, "tls-apply-1", "127.0.0.1:19311", "198.51.100.41", "10.250.0.41")
	n1.CoreType = core.CoreTypeXray
	n1.ConfigMode = core.ConfigModeManaged
	n1.PublicDomain = "apply1.example.com"
	n1.DNSProviderID = &prov.ID
	n1.DNSProviderMetaJSON = `{"zone_id":"z1","zone_name":"example.com"}`
	n1.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"apply1.example.com"}`
	require.NoError(t, st.UpdateNode(ctx, n1))

	factory := &applyChangesTLSCapableFactory{scriptedAgentFactory: &scriptedAgentFactory{}}
	reconcileMu := &sync.Mutex{}
	var heldDuringIssue atomic.Bool

	issuer := &applyChangesTestACMEIssuer{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		onIssueFn: func(_ int32) {
			if reconcileMu.TryLock() {
				reconcileMu.Unlock()
			} else {
				heldDuringIssue.Store(true)
			}
		},
	}

	certMgr, err := clustersync.NewNodeTLSCertManager(clustersync.NodeTLSCertManagerConfig{
		Store:     st,
		Box:       box,
		Clients:   factory,
		Providers: &applyChangesTestProviderResolver{prov: &applyChangesTestDNSProvider{zones: []ipmgmt.DNSZone{{ID: "z1", Name: "example.com"}}}},
		ACME:      issuer,
	})
	require.NoError(t, err)

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)
	syncer.SetTLSCertManager(certMgr)

	adapter := cluster.NewNodeController(syncer, reconcileMu)

	type applyOut struct {
		res *clustersync.ClusterApplyResult
		err error
	}
	done := make(chan applyOut, 1)
	go func() {
		res, aerr := adapter.ApplyClusterChanges(ctx)
		done <- applyOut{res: res, err: aerr}
	}()

	select {
	case <-issuer.entered:
	case out := <-done:
		require.FailNowf(t, "ApplyClusterChanges returned before ACME issuance", "err=%v", out.err)
	case <-time.After(3 * time.Second):
		require.FailNow(t, "timed out waiting for ACME issuance")
	}

	// While ACME issuance runs for n1, reconcileMu must NOT be held.
	require.True(t, reconcileMu.TryLock(), "reconcileMu must not be held during ApplyClusterChanges ACME pre-issuance")
	reconcileMu.Unlock()

	// Seed a second enabled managed_acme node BEFORE releasing n1's ACME call.
	// If ApplyClusterChanges mistakenly called EnsureClusterTLSCerts a second time inside reconcileMu,
	// issuer.Issue would run a second time for n2 while reconcileMu is held!
	n2 := seedTestAdapterNode(t, st, box, "tls-apply-2", "127.0.0.1:19312", "198.51.100.42", "10.250.0.42")
	n2.CoreType = core.CoreTypeXray
	n2.ConfigMode = core.ConfigModeManaged
	n2.PublicDomain = "apply2.example.com"
	n2.DNSProviderID = &prov.ID
	n2.DNSProviderMetaJSON = `{"zone_id":"z1","zone_name":"example.com"}`
	n2.CoreConfigJSON = `{"security_mode":"tls","tls_cert_source":"managed_acme","tls_acme_challenge":"dns01","tls_sni":"apply2.example.com"}`
	require.NoError(t, st.UpdateNode(ctx, n2))

	close(issuer.release)

	out := <-done
	// Even if n2 fails apply because its cert wasn't pre-issued yet, ACME Issue MUST have run only once
	// and NEVER while holding reconcileMu.
	_ = out
	assert.Equal(t, int32(1), issuer.calls.Load(), "EnsureClusterTLSCerts must run once outside reconcileMu, never a second time inside ApplyPendingChanges")
	assert.False(t, heldDuringIssue.Load(), "reconcileMu must never be held during ACME issuance")
}

func TestChainAndGatewayMutationsResolveDNSOutsideWithTopologyTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	reconcileMu := &sync.Mutex{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, reconcileMu)

	var (
		resolveCalls      atomic.Int32
		topologyLockHeld  atomic.Bool
		reconcileLockHeld atomic.Bool
	)
	checkLocksFree := func(rctx context.Context, _ string) ([]netip.Addr, error) {
		resolveCalls.Add(1)
		if reconcileMu.TryLock() {
			reconcileMu.Unlock()
		} else {
			reconcileLockHeld.Store(true)
		}
		probeCtx, cancel := context.WithTimeout(rctx, time.Second)
		defer cancel()
		if err := st.WithTopologyTx(probeCtx, func(context.Context, *store.TopologyTx) error { return nil }); err != nil {
			topologyLockHeld.Store(true)
		}
		return []netip.Addr{netip.MustParseAddr("203.0.113.55")}, nil
	}

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		ResolveIPs:      checkLocksFree,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	gwSvc.Syncer = syncer
	chSvc.Syncer = syncer
	gwSvc.ResolveIPs = checkLocksFree

	n1 := seedTestAdapterNode(t, st, box, "dns-lock-node-1", "127.0.0.1:19401", "198.51.100.61", "10.250.0.61")
	n1.RealityMode = topology.RealityModeExternal
	n1.RealitySNI = "ext-dest.example.com"
	n1.RealityDest = "ext-dest.example.com:443"
	require.NoError(t, st.UpdateNode(ctx, n1))

	n2 := seedTestAdapterNode(t, st, box, "dns-lock-node-2", "127.0.0.1:19402", "198.51.100.62", "10.250.0.62")

	gw, err := gwSvc.CreateGateway(ctx, "admin", "dns-lock-gw", "socks5://u1:p1@gw-lockfree.example.com:1080")
	require.NoError(t, err)

	// 1. CreateChain must resolve external REALITY dest & gateway DNS outside WithTopologyTx.
	resolveCalls.Store(0)
	ch, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "dns-lock-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
		},
	})
	require.NoError(t, err)
	assert.Positive(t, resolveCalls.Load(), "CreateChain must invoke DNS/SSRF resolution")
	assert.False(t, topologyLockHeld.Load(), "CreateChain must not hold WithTopologyTx advisory lock during DNS resolution")
	assert.False(t, reconcileLockHeld.Load(), "CreateChain must not hold reconcileMu during DNS resolution")

	// 2. UpdateChain must resolve DNS outside WithTopologyTx.
	resolveCalls.Store(0)
	_, err = chSvc.UpdateChain(ctx, "admin", &store.Chain{
		ID:         ch.ID,
		Name:       "dns-lock-chain-v2",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)
	assert.Positive(t, resolveCalls.Load(), "UpdateChain must invoke DNS/SSRF resolution")
	assert.False(t, topologyLockHeld.Load(), "UpdateChain must not hold WithTopologyTx advisory lock during DNS resolution")
	assert.False(t, reconcileLockHeld.Load(), "UpdateChain must not hold reconcileMu during DNS resolution")

	// 3. UpdateGateway must resolve DNS outside WithTopologyTx.
	resolveCalls.Store(0)
	updatedRaw := "socks5://u2:p2@gw-lockfree-v2.example.com:1080"
	_, err = gwSvc.UpdateGateway(ctx, "admin", gw.ID, UpdateGatewayRequest{
		RawConfig: &updatedRaw,
	})
	require.NoError(t, err)
	assert.Positive(t, resolveCalls.Load(), "UpdateGateway must invoke DNS/SSRF resolution")
	assert.False(t, topologyLockHeld.Load(), "UpdateGateway must not hold WithTopologyTx advisory lock during DNS resolution")
	assert.False(t, reconcileLockHeld.Load(), "UpdateGateway must not hold reconcileMu during DNS resolution")

	// 4. DeleteChain must resolve DNS outside WithTopologyTx.
	resolveCalls.Store(0)
	require.NoError(t, chSvc.DeleteChain(ctx, "admin", ch.ID))
	assert.Positive(t, resolveCalls.Load(), "DeleteChain must invoke DNS/SSRF resolution")
	assert.False(t, topologyLockHeld.Load(), "DeleteChain must not hold WithTopologyTx advisory lock during DNS resolution")
	assert.False(t, reconcileLockHeld.Load(), "DeleteChain must not hold reconcileMu during DNS resolution")
}

func TestChainMutationRetriesOnceOnDNSCacheMissAndFailsClosedOnSSRF(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	reconcileMu := &sync.Mutex{}
	st, box, gwSvc, chSvc := newTestSyncerAndAdapters(t, factory, reconcileMu)

	n1 := seedTestAdapterNode(t, st, box, "retry-node-1", "127.0.0.1:19411", "198.51.100.71", "10.250.0.71")
	n2 := seedTestAdapterNode(t, st, box, "retry-node-2", "127.0.0.1:19412", "198.51.100.72", "10.250.0.72")

	var (
		resolveCalls         atomic.Int32
		failSSRFHost         atomic.Bool
		injectConcurrentNode atomic.Bool
		injectedHostMu       sync.Mutex
		injectedHost         = "late-arriving-ssrf.example.com"
	)
	injectConcurrentNode.Store(true)

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:           st,
		Box:             box,
		ClientFactory:   factory,
		DefaultProbeURL: "http://198.51.100.99/ip",
		ResolveIPs: func(rctx context.Context, host string) ([]netip.Addr, error) {
			resolveCalls.Add(1)
			if host == "gw-retry.example.com" && injectConcurrentNode.CompareAndSwap(true, false) {
				injectedHostMu.Lock()
				lateHost := injectedHost
				injectedHostMu.Unlock()
				// Concurrently mutate n2 to reference a brand-new external REALITY dest that was
				// NOT in attempt 0's prevalidation snapshot -> WithTopologyTx MUST hit ErrDNSCacheMiss!
				n2.RealityMode = topology.RealityModeExternal
				n2.RealitySNI = lateHost
				n2.RealityDest = lateHost + ":443"
				if uerr := st.UpdateNode(rctx, n2); uerr != nil {
					return nil, uerr
				}
			}
			if host == "late-arriving-ssrf.example.com" && failSSRFHost.Load() {
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("203.0.113.71")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	gwSvc.Syncer = syncer
	chSvc.Syncer = syncer
	gwSvc.ResolveIPs = func(_ context.Context, _ string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("203.0.113.71")}, nil
	}

	gw, err := gwSvc.CreateGateway(ctx, "admin", "retry-gw", "socks5://u:p@gw-retry.example.com:1080")
	require.NoError(t, err)

	// 1. Fail-closed TOCTOU test: concurrent node introduces late-arriving-ssrf.example.com -> 127.0.0.1.
	// Attempt 0 hits ErrDNSCacheMiss in tx; retry prevalidates fresh snapshot, detects SSRF, and refuses commit.
	failSSRFHost.Store(true)
	resolveCalls.Store(0)
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "retry-fail-closed-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID}},
	})
	require.ErrorIs(t, err, ErrChainReconcileFailed)
	chainsAfterSSRF, err := st.ListChains(ctx)
	require.NoError(t, err)
	assert.Empty(t, chainsAfterSSRF, "unvalidated or SSRF-failing concurrent host must never commit")
	assert.GreaterOrEqual(t, resolveCalls.Load(), int32(2), "retry must refresh DNS on the late-arriving host")

	// 2. Safe retry test: introduce a fresh uncached public hostname between prevalidate and tx ->
	// attempt 0 hits ErrDNSCacheMiss in tx, retry prevalidates outside locks, and attempt 1 commits cleanly.
	failSSRFHost.Store(false)
	n2.RealityMode = topology.RealityModeSelfSteal
	n2.RealitySNI = ""
	n2.RealityDest = ""
	require.NoError(t, st.UpdateNode(ctx, n2))
	injectedHostMu.Lock()
	injectedHost = "late-arriving-ok.example.com"
	injectedHostMu.Unlock()
	injectConcurrentNode.Store(true)
	resolveCalls.Store(0)

	created, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "retry-safe-commit-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID}},
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.GreaterOrEqual(t, resolveCalls.Load(), int32(2), "CreateChain must retry once after ErrDNSCacheMiss and commit")
}

func TestValidateCandidateChainGraphAllowsRawModeHAProxyPeerWithCustomL4Rules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := &scriptedAgentFactory{}
	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &sync.Mutex{})

	exit1 := seedTestAdapterNode(t, st, box, "svc-raw-ha-exit-1", "127.0.0.1:19421", "198.51.100.131", "10.250.0.131")
	exit1.RealitySNI = "shared-raw-sni.example.com"
	require.NoError(t, st.UpdateNode(ctx, exit1))

	exit2 := seedTestAdapterNode(t, st, box, "svc-raw-ha-exit-2", "127.0.0.1:19422", "198.51.100.132", "10.250.0.132")
	exit2.RealitySNI = "shared-raw-sni.example.com"
	require.NoError(t, st.UpdateNode(ctx, exit2))

	haNode := &store.Node{
		Name:       "svc-raw-ha-front",
		AgentAddr:  "127.0.0.1:19420",
		PublicIPv4: "198.51.100.130",
		WGIP:       "10.250.0.130",
		CoreType:   core.CoreTypeHAProxy,
		ConfigMode: core.ConfigModeRaw,
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))
	rawHAProxyCfg := "global\n  maxconn 2048\ndefaults\n  mode tcp\nfrontend ft_custom\n  bind *:443\n  default_backend bk_custom\nbackend bk_custom\n  server s1 198.51.100.131:443\n"
	encTmpl, err := box.EncryptStringV2(rawHAProxyCfg, store.AADNodeConfigTemplate(haNode.ID))
	require.NoError(t, err)
	haNode.ConfigTemplateEnc = encTmpl
	require.NoError(t, st.UpdateNode(ctx, haNode))

	// First chain through raw-mode HAProxy on :443.
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name: "svc-raw-ha-c1", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit1.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)

	// Second chain sharing :443 and identical terminating SNI on the SAME raw-mode HAProxy node:
	// validateCandidateChainGraphInSnapshot must pass ConfigMode="raw" honestly so raw-mode HAProxy
	// is not falsely validated as managed HAProxy.
	c2, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name: "svc-raw-ha-c2", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, c2)
}
