package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

type l4TestAgentClient struct {
	mu           sync.Mutex
	coreType     string
	hash         string
	appliedCores []proto.ApplyCoreConfigRequest
	probeReqs    []proto.ProbeTransitRequest
}

var (
	_ clustersync.AgentClient        = (*l4TestAgentClient)(nil)
	_ clustersync.CoreAgentClient    = (*l4TestAgentClient)(nil)
	_ clustersync.TransitProbeClient = (*l4TestAgentClient)(nil)
)

func (c *l4TestAgentClient) Health(context.Context) (*proto.HealthResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &proto.HealthResponse{
		CoreType:    c.coreType,
		CoreVersion: "2.9.9",
		CoreRunning: true,
		XrayRunning: c.coreType == core.CoreTypeXray,
		ConfigHash:  c.hash,
	}, nil
}

func (c *l4TestAgentClient) Metrics(context.Context) (*proto.MetricsResponse, error) {
	return &proto.MetricsResponse{Timestamp: time.Now().UTC().Unix()}, nil
}

func (c *l4TestAgentClient) GetHostInfo(context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{Hostname: "l4.example.com"}, nil
}

func (c *l4TestAgentClient) ApplyConfig(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	sum := sha256.Sum256(req.ConfigJSON)
	return &proto.ApplyConfigResponse{Applied: true, ConfigHash: hex.EncodeToString(sum[:])}, nil
}

func (c *l4TestAgentClient) SyncUsers(context.Context, *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}

func (c *l4TestAgentClient) ProbeUpstream(context.Context, *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 5}, nil
}

func (c *l4TestAgentClient) RestartXray(context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true}, nil
}

func (c *l4TestAgentClient) CloseIdleConnections() {}

func (c *l4TestAgentClient) GetCoreConfig(context.Context) (*proto.GetCoreConfigResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &proto.GetCoreConfigResponse{CoreType: c.coreType, CoreRunning: true, ConfigHash: c.hash}, nil
}

func (c *l4TestAgentClient) ApplyCoreConfig(_ context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.appliedCores = append(c.appliedCores, *req)
	sum := sha256.Sum256([]byte(req.Config))
	h := hex.EncodeToString(sum[:])
	c.hash = h
	return &proto.ApplyCoreConfigResponse{Applied: true, CoreType: c.coreType, CoreVersion: "2.9.9", ConfigHash: h}, nil
}

func (c *l4TestAgentClient) ValidateCoreConfig(_ context.Context, req *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	return &proto.ValidateCoreConfigResponse{Valid: true, CoreType: req.CoreType}, nil
}

func (c *l4TestAgentClient) RestartCore(_ context.Context, req *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	return &proto.RestartCoreResponse{Restarted: true, CoreType: c.coreType, Reloaded: req.GracefulReload}, nil
}

func (c *l4TestAgentClient) ProbeTransit(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.probeReqs = append(c.probeReqs, req)
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 3}, nil
}

type l4TestAgentFactory struct {
	clients map[int64]clustersync.AgentClient
}

func (f *l4TestAgentFactory) ClientForNode(n store.Node) (clustersync.AgentClient, error) {
	c, ok := f.clients[n.ID]
	if !ok {
		return nil, clustersync.ErrNoEnabledNode
	}
	return c, nil
}

func int64PtrVal(v int64) *int64 { return &v }

func TestChainAdapterL4MultiCoreValidationAndProbing(t *testing.T) {
	ctx := context.Background()
	haClient := &l4TestAgentClient{coreType: core.CoreTypeHAProxy}
	xrayClient := &l4TestAgentClient{coreType: core.CoreTypeXray}

	// Wire with two-node factory populated once IDs are known.
	clients := make(map[int64]clustersync.AgentClient)
	factory := &l4TestAgentFactory{clients: clients}
	var mu sync.Mutex
	st, box, _, chSvc := newTestSyncerAndAdapters(t, factory, &mu)

	haNode := &store.Node{
		Name:           "ha-edge",
		AgentAddr:      "10.250.0.50:9223",
		CoreType:       core.CoreTypeHAProxy,
		CoreConfigJSON: `{"send_proxy_v2":true,"default_listen_port":443}`,
		ConfigMode:     core.ConfigModeManaged,
		PublicIPv4:     "198.51.100.50",
		RealityMode:    xray.RealityModeSelfSteal,
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))

	exitNode := seedTestAdapterNode(t, st, box, "xray-term", "10.250.0.51:9223", "198.51.100.51", "10.250.0.51")
	exitNode.ExitSNIMux = true
	exitNode.DirectPort = 8443
	exitNode.CoreConfigJSON = `{"exit_sni_mux":true,"direct_port":8443,"sockopt":{"accept_proxy_protocol":true}}`
	require.NoError(t, st.UpdateNode(ctx, exitNode))

	clients[haNode.ID] = haClient
	clients[exitNode.ID] = xrayClient

	// 1. Valid HAProxy -> Xray L4 chain succeeds and probes target via TCP on port 443.
	created, err := chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "l4-chain",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(haNode.ID), TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(exitNode.ID), TransitFamily: xray.TransitFamilyWG0},
		},
	})
	require.NoError(t, err)
	require.Len(t, haClient.appliedCores, 1)

	probeRes, err := chSvc.ProbeChain(ctx, "admin", created.ID, "")
	require.NoError(t, err)
	assert.True(t, probeRes.OK)
	require.Len(t, haClient.probeReqs, 1)
	assert.Equal(t, proto.TransitProbeModeTCP, haClient.probeReqs[0].Mode)
	assert.Equal(t, 443, haClient.probeReqs[0].Port)

	// 2. Invalid [haproxy] standalone chain without terminating hop fails closed.
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "ha-only-bad",
		EntryPort:  8443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(haNode.ID), TransitFamily: xray.TransitFamilyIPv4},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// 3. Invalid [xray, haproxy] (haproxy after terminating hop) fails closed.
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "xray-then-ha-bad",
		EntryPort:  8444,
		EgressMode: xray.ChainModeDirect,
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(exitNode.ID), TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(haNode.ID), TransitFamily: xray.TransitFamilyIPv4},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)

	// 4. Mismatched send_proxy_v2=true vs explicit accept_proxy_protocol=false fails closed.
	mismatchExit := seedTestAdapterNode(t, st, box, "xray-no-proxy", "10.250.0.52:9223", "198.51.100.52", "10.250.0.52")
	mismatchExit.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":false}}`
	require.NoError(t, st.UpdateNode(ctx, mismatchExit))
	_, err = chSvc.CreateChain(ctx, "admin", &store.Chain{
		Name:       "proxy-mismatch-bad",
		EntryPort:  9443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(haNode.ID), TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(mismatchExit.ID), TransitFamily: xray.TransitFamilyIPv4},
		},
	})
	require.ErrorIs(t, err, store.ErrInvalidInput)
}

func TestSettingsWiringToSubProviderAndClusterSyncer(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "state")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	st, err := store.Open(filepath.Join(dbDir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	boxKey := make([]byte, 32)
	for i := range boxKey {
		boxKey[i] = byte(i + 1)
	}
	box, err := crypto.NewBox(boxKey)
	require.NoError(t, err)

	mgr, err := server.NewRuntimeSettingsManager(server.RuntimeSettingsConfig{
		Store:  st,
		Cipher: box,
	})
	require.NoError(t, err)

	sp, err := clustersync.NewSubProvider(clustersync.SubProviderConfig{
		Store:               st,
		SubBaseURL:          "https://sub.example.com",
		SubPrefix:           "sub",
		GeneralSettingsFunc: mgr.CurrentGeneralSettings,
		PageConfigFunc:      mgr.CurrentPageConfig,
		XrayOptionsFunc:     mgr.CurrentXraySubscriptionOptions,
		RenderOptionsFunc:   mgr.CurrentRenderOptions,
	})
	require.NoError(t, err)

	fp := "chrome"
	xPath := "/custom-edge"
	clashTmpl := "mixed-port: 7890\n"
	_, err = mgr.UpdateCoreSettings(ctx, server.UpdateCoreSettingsRequest{
		DefaultFingerprint: &fp,
		XHTTPPath:          &xPath,
		ClashTemplate:      &clashTmpl,
	})
	require.NoError(t, err)

	priv, pub, sid, kErr := func() (string, string, string, error) {
		kp, gErr := xray.GenerateRealityKeypair()
		if gErr != nil {
			return "", "", "", gErr
		}
		return kp.PrivateKey, kp.PublicKey, kp.ShortID, nil
	}()
	require.NoError(t, kErr)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	n := &store.Node{
		Name:                 "n-sub",
		AgentAddr:            "10.250.0.60:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       "{}",
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.60",
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "subnode.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      xray.ClientTransportXHTTP,
		TransitTransport:     xray.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, n))
	ch := &store.Chain{
		Name:       "sub-direct",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64PtrVal(n.ID), TransitFamily: xray.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	subRec := &store.Subscription{
		Name:      "default",
		SubToken:  "11111111-1111-4111-8111-111111111111",
		VLESSUUID: "22222222-2222-4222-8222-222222222222",
		XrayEmail: "bob/default",
		Status:    xray.UserStatusActive,
	}
	require.NoError(t, st.CreateUserWithSubscription(ctx, &store.User{
		Username: "bob",
		Status:   xray.UserStatusActive,
	}, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{SubscriptionID: subRec.ID, ChainID: ch.ID, ClientUUID: subRec.VLESSUUID},
	}))

	profile, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.NotNil(t, profile.RenderOptions)
	assert.Equal(t, clashTmpl, profile.RenderOptions.ClashTemplate)
	require.Len(t, profile.Endpoints, 1)
	assert.Equal(t, "chrome", profile.Endpoints[0].Fingerprint)
	assert.Equal(t, "/custom-edge", profile.Endpoints[0].XHTTPPath)

	// Verify rendered Clash YAML applies the dynamic ClashTemplate from app_settings.
	outClash, err := sub.RenderClashWithOptions(profile, time.Now().UTC(), *profile.RenderOptions)
	require.NoError(t, err)
	assert.Contains(t, outClash, "mixed-port: 7890")
}
