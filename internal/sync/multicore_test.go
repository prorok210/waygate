package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
)

type fakeCoreAgentClient struct {
	mu sync.Mutex

	coreType        string
	coreVersion     string
	running         bool
	config          string
	configHash      string
	activeInbounds  []string
	userTraffic     []proto.UserTrafficDelta
	userOnlineIPs   []proto.UserOnlineIP
	applyCoreCalls  []proto.ApplyCoreConfigRequest
	applyXrayCalls  []proto.ApplyConfigRequest
	restartCoreReqs []proto.RestartCoreRequest
	restartXrayCnt  int
	syncUsersCalls  int
	validateCalls   []proto.ValidateCoreConfigRequest
	probeTransitReq []proto.ProbeTransitRequest

	return404OnCoreConfig  bool
	return404OnCoreRestart bool
	return404OnCoreGet     bool
	validateValid          bool
	validateErrMsg         string
}

var (
	_ AgentClient        = (*fakeCoreAgentClient)(nil)
	_ CoreAgentClient    = (*fakeCoreAgentClient)(nil)
	_ TransitProbeClient = (*fakeCoreAgentClient)(nil)
)

func (f *fakeCoreAgentClient) Health(_ context.Context) (*proto.HealthResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	xrayRunning := f.running && f.coreType == core.CoreTypeXray
	xrayVer := ""
	if f.coreType == core.CoreTypeXray {
		xrayVer = f.coreVersion
	}
	return &proto.HealthResponse{
		CoreType:       f.coreType,
		CoreVersion:    f.coreVersion,
		CoreRunning:    f.running,
		XrayRunning:    xrayRunning,
		XrayVersion:    xrayVer,
		ConfigHash:     f.configHash,
		ActiveInbounds: append([]string(nil), f.activeInbounds...),
	}, nil
}

func (f *fakeCoreAgentClient) Metrics(_ context.Context) (*proto.MetricsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &proto.MetricsResponse{
		Timestamp: time.Now().UTC().Unix(),
		System: proto.SystemMetrics{
			CPUPct:        12.5,
			MemUsedBytes:  512 << 20,
			MemTotalBytes: 2048 << 20,
			NetRxBps:      1024,
			NetTxBps:      2048,
			DiskUsedPct:   25.0,
			Load1:         0.25,
		},
		UserTraffic:   append([]proto.UserTrafficDelta(nil), f.userTraffic...),
		UserOnlineIPs: append([]proto.UserOnlineIP(nil), f.userOnlineIPs...),
	}, nil
}

func (f *fakeCoreAgentClient) GetHostInfo(_ context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{Hostname: "host.example.com"}, nil
}

func (f *fakeCoreAgentClient) ApplyConfig(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applyXrayCalls = append(f.applyXrayCalls, *req)
	sum := sha256.Sum256(req.ConfigJSON)
	h := hex.EncodeToString(sum[:])
	f.config = string(req.ConfigJSON)
	f.configHash = h
	f.running = true
	return &proto.ApplyConfigResponse{
		Applied:     true,
		ConfigHash:  h,
		XrayVersion: f.coreVersion,
	}, nil
}

func (f *fakeCoreAgentClient) SyncUsers(_ context.Context, _ *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncUsersCalls++
	return &proto.SyncUsersResponse{}, nil
}

func (f *fakeCoreAgentClient) ProbeUpstream(_ context.Context, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 10}, nil
}

func (f *fakeCoreAgentClient) RestartXray(_ context.Context) (*proto.RestartResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restartXrayCnt++
	f.running = true
	return &proto.RestartResponse{Restarted: true, XrayVersion: f.coreVersion}, nil
}

func (f *fakeCoreAgentClient) CloseIdleConnections() {}

func (f *fakeCoreAgentClient) ProbeTransit(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probeTransitReq = append(f.probeTransitReq, req)
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 4}, nil
}

func (f *fakeCoreAgentClient) GetCoreConfig(_ context.Context) (*proto.GetCoreConfigResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.return404OnCoreGet {
		return nil, &proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "not found"}
	}
	return &proto.GetCoreConfigResponse{
		CoreType:       f.coreType,
		CoreVersion:    f.coreVersion,
		CoreRunning:    f.running,
		Config:         f.config,
		ConfigHash:     f.configHash,
		ActiveInbounds: append([]string(nil), f.activeInbounds...),
	}, nil
}

func (f *fakeCoreAgentClient) ApplyCoreConfig(_ context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.return404OnCoreConfig {
		return nil, &proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "not found"}
	}
	f.applyCoreCalls = append(f.applyCoreCalls, *req)
	sum := sha256.Sum256([]byte(req.Config))
	h := hex.EncodeToString(sum[:])
	f.config = req.Config
	f.configHash = h
	f.running = true
	if f.coreType == core.CoreTypeHAProxy {
		f.activeInbounds = []string{"ft_port_443"}
	} else {
		var parsed struct {
			Inbounds []struct {
				Tag string `json:"tag"`
			} `json:"inbounds"`
		}
		tags := make([]string, 0)
		if err := json.Unmarshal([]byte(req.Config), &parsed); err == nil {
			for _, in := range parsed.Inbounds {
				if in.Tag != "" {
					tags = append(tags, in.Tag)
				}
			}
		}
		f.activeInbounds = tags
	}
	return &proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    f.coreType,
		CoreVersion: f.coreVersion,
		ConfigHash:  h,
	}, nil
}

func (f *fakeCoreAgentClient) ValidateCoreConfig(_ context.Context, req *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.validateCalls = append(f.validateCalls, *req)
	return &proto.ValidateCoreConfigResponse{
		Valid:       f.validateValid,
		CoreType:    req.CoreType,
		CoreVersion: f.coreVersion,
		Error:       f.validateErrMsg,
	}, nil
}

func (f *fakeCoreAgentClient) RestartCore(_ context.Context, req *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.return404OnCoreRestart {
		return nil, &proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "not found"}
	}
	f.restartCoreReqs = append(f.restartCoreReqs, *req)
	f.running = true
	return &proto.RestartCoreResponse{
		Restarted:   true,
		CoreType:    f.coreType,
		CoreVersion: f.coreVersion,
		Reloaded:    req.GracefulReload,
	}, nil
}

type mapAgentFactory struct {
	mu      sync.Mutex
	clients map[int64]AgentClient
}

func (m *mapAgentFactory) ClientForNode(node store.Node) (AgentClient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.clients[node.ID]
	if !ok {
		return nil, ErrNoEnabledNode
	}
	return c, nil
}

func TestMultiCoreHAProxyToXrayLifecycleAndMetrics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	haNode := &store.Node{
		Name:           "ha-entry",
		AgentAddr:      "10.250.0.10:9223",
		CoreType:       core.CoreTypeHAProxy,
		CoreConfigJSON: `{"send_proxy_v2":true,"default_listen_port":443,"sni_routing_mode":"auto"}`,
		ConfigMode:     core.ConfigModeManaged,
		PublicIPv4:     "198.51.100.10",
		RealityMode:    topology.RealityModeSelfSteal,
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))

	exitNode := &store.Node{
		Name:                 "xray-exit",
		AgentAddr:            "10.250.0.11:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_transport":"ws","ws_path":"/ws-edge","ws_host":"cdn.example.com","exit_sni_mux":true,"direct_port":8443,"sockopt":{"accept_proxy_protocol":true,"tcp_keep_alive_interval":30},"client_fingerprint":"chrome","spider_x":"/custom"}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.11",
		WGIP:                 "10.250.0.11",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          18443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, exitNode))

	ch := &store.Chain{
		Name:       "ha-to-xray",
		Label:      "Edge -> Exit",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(haNode.ID), TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: int64Ptr(exitNode.ID), TransitFamily: topology.TransitFamilyWG0, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	subRec := createTestUserSub(t, st, &store.Subscription{
		Name:      "default",
		SubToken:  testSubToken(t),
		VLESSUUID: testUUID(t),
		XrayEmail: "alice/default",
		Status:    topology.UserStatusActive,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{SubscriptionID: subRec.ID, ChainID: ch.ID, ClientUUID: subRec.VLESSUUID},
	}))

	haAgent := &fakeCoreAgentClient{
		coreType:    core.CoreTypeHAProxy,
		coreVersion: "2.9.9",
	}
	xrayAgent := &fakeCoreAgentClient{
		coreType:      core.CoreTypeXray,
		coreVersion:   "25.2.1",
		validateValid: true,
		userTraffic: []proto.UserTrafficDelta{
			{Email: "alice/default#c1", UplinkBytes: 1000, DownlinkBytes: 2000},
		},
		userOnlineIPs: []proto.UserOnlineIP{
			{Email: "alice/default#c1", IP: "203.0.113.50", LastSeen: 1700000000},
		},
	}
	factory := &mapAgentFactory{clients: map[int64]AgentClient{
		haNode.ID:   haAgent,
		exitNode.ID: xrayAgent,
	}}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	// 1. ReconcileCluster pushes exit first, then haproxy via /agent/v1/core/config with core capabilities.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	require.Len(t, haAgent.applyCoreCalls, 1)
	assert.Equal(t, core.CoreTypeHAProxy, haAgent.applyCoreCalls[0].CoreType)
	assert.True(t, haAgent.applyCoreCalls[0].GracefulReload)
	assert.Contains(t, haAgent.applyCoreCalls[0].Config, "frontend ft_port_443")
	assert.Contains(t, haAgent.applyCoreCalls[0].Config, "send-proxy-v2")
	assert.Contains(t, haAgent.applyCoreCalls[0].Config, "10.250.0.11:443")

	require.Len(t, xrayAgent.applyCoreCalls, 1)
	assert.Equal(t, core.CoreTypeXray, xrayAgent.applyCoreCalls[0].CoreType)
	assert.False(t, xrayAgent.applyCoreCalls[0].GracefulReload)
	assert.Contains(t, xrayAgent.applyCoreCalls[0].Config, `"acceptProxyProtocol":true`)

	// 2. SyncUsersLive skips haproxy cleanly and syncs terminating xray node only.
	require.NoError(t, syncer.SyncUsersLive(ctx))
	assert.Equal(t, 0, haAgent.syncUsersCalls)
	assert.Equal(t, 1, xrayAgent.syncUsersCalls)

	// 3. RestartNode sends GracefulReload=true to haproxy and false to xray.
	verHA, err := syncer.RestartNode(ctx, haNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "2.9.9", verHA)
	require.Len(t, haAgent.restartCoreReqs, 1)
	assert.True(t, haAgent.restartCoreReqs[0].GracefulReload)
	assert.Equal(t, 0, haAgent.syncUsersCalls)

	verX, err := syncer.RestartNode(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.2.1", verX)
	require.Len(t, xrayAgent.restartCoreReqs, 1)
	assert.False(t, xrayAgent.restartCoreReqs[0].GracefulReload)
	assert.Equal(t, 2, xrayAgent.syncUsersCalls)

	// 4. FetchNodeSnapshot collects host metrics + TransitOK from haproxy (using L4 TCP mode!)
	// without emitting user traffic or online IPs (no double counting), and collects traffic from xray.
	haSnap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: haNode.ID, Name: haNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, haSnap.Reachable)
	assert.True(t, haSnap.XrayUp)
	assert.True(t, haSnap.TransitOK)
	assert.Empty(t, haSnap.UserTraffic)
	assert.Empty(t, haSnap.UserOnlineIPs)
	assert.Equal(t, 0, haSnap.ActiveUsers)
	require.NotEmpty(t, haAgent.probeTransitReq)
	assert.Equal(t, proto.TransitProbeModeTCP, haAgent.probeTransitReq[0].Mode)
	assert.Equal(t, "10.250.0.11", haAgent.probeTransitReq[0].TargetIP)
	assert.Equal(t, 443, haAgent.probeTransitReq[0].Port)

	xraySnap, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: exitNode.ID, Name: exitNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, xraySnap.XrayUp)
	assert.True(t, xraySnap.TransitOK)
	assert.Contains(t, xrayAgent.activeInbounds, "client-l4-wg")
	assert.Len(t, xraySnap.UserTraffic, 1)
	assert.Len(t, xraySnap.UserOnlineIPs, 1)
	assert.Equal(t, 1, xraySnap.ActiveUsers)

	// 5. SubProvider propagates SourceCoreType, EntryCoreType, SpiderX, WS HTTPHost/Path, Sockopt, and RenderOptions.
	sp, err := NewSubProvider(SubProviderConfig{
		Store:      st,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "sub",
		RenderOptionsFunc: func() *sub.RenderOptions {
			return &sub.RenderOptions{
				ClashTemplate: "mixed-port: 7890\n",
			}
		},
	})
	require.NoError(t, err)
	profile, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.NotNil(t, profile.RenderOptions)
	assert.Equal(t, "mixed-port: 7890\n", profile.RenderOptions.ClashTemplate)
	require.Len(t, profile.Endpoints, 1)
	ep := profile.Endpoints[0]
	assert.Equal(t, sub.ProtocolVLESS, ep.Protocol)
	assert.Equal(t, "none", ep.Encryption)
	assert.Equal(t, sub.SecurityReality, ep.Security)
	assert.Equal(t, core.CoreTypeXray, ep.SourceCoreType)
	assert.Equal(t, core.CoreTypeHAProxy, ep.EntryCoreType)
	assert.Equal(t, "198.51.100.10", ep.Host)
	assert.Equal(t, 443, ep.Port)
	assert.Equal(t, "/custom", ep.SpiderX)
	assert.Equal(t, "/ws-edge", ep.XHTTPPath)
	assert.Equal(t, "cdn.example.com", ep.HTTPHost)
	require.NotNil(t, ep.Sockopt)
	assert.Equal(t, 30, ep.Sockopt.TCPKeepAliveInterval)
}

func TestClusterSyncerLegacyFallbackAndNodeConfigLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	xrayNode := &store.Node{
		Name:                 "legacy-xray",
		AgentAddr:            "10.250.0.20:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       "{}",
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.20",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "legacy.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "legacy-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: int64Ptr(xrayNode.ID), TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	legacyAgent := &fakeCoreAgentClient{
		coreType:               core.CoreTypeXray,
		coreVersion:            "25.1.1",
		return404OnCoreConfig:  true,
		return404OnCoreRestart: true,
		return404OnCoreGet:     true,
		validateValid:          true,
	}
	factory := &mapAgentFactory{clients: map[int64]AgentClient{xrayNode.ID: legacyAgent}}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	// 1. SyncNode and RestartNode cleanly fall back to /agent/v1/xray/* on 404 for xray nodes.
	hash, err := syncer.SyncNode(ctx, xrayNode.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.Len(t, legacyAgent.applyXrayCalls, 1)

	ver, err := syncer.RestartNode(ctx, xrayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "25.1.1", ver)
	assert.Equal(t, 1, legacyAgent.restartXrayCnt)

	// 2. GetNodeConfig masks secrets when revealSecrets=false and unmasks when true.
	snapMasked, err := syncer.GetNodeConfig(ctx, xrayNode.ID, false)
	require.NoError(t, err)
	assert.True(t, snapMasked.SecretsMasked)
	assert.True(t, snapMasked.InSync)
	assert.NotContains(t, snapMasked.RenderedConfig, priv)
	assert.Contains(t, snapMasked.RenderedConfig, "[REDACTED]")
	assert.Contains(t, snapMasked.DeployedFetchError, "/agent/v1/core/config")

	snapRevealed, err := syncer.GetNodeConfig(ctx, xrayNode.ID, true)
	require.NoError(t, err)
	assert.False(t, snapRevealed.SecretsMasked)
	assert.Contains(t, snapRevealed.RenderedConfig, priv)

	// 3. PreviewNodeConfig + ValidateNodeConfig dryRunAgent.
	tmplMode := core.ConfigModeTemplate
	tmplPayload := `{"log":{"loglevel":"info"}}`
	preview, err := syncer.PreviewNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{
		ConfigMode:     &tmplMode,
		ConfigTemplate: &tmplPayload,
	})
	require.NoError(t, err)
	assert.Contains(t, preview.RenderedConfig, `"loglevel":"info"`)

	valOK, err := syncer.ValidateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{
		DryRunAgent: true,
	})
	require.NoError(t, err)
	assert.True(t, valOK.Valid)
	assert.True(t, valOK.AgentChecked)
	require.NotNil(t, valOK.AgentValid)
	assert.True(t, *valOK.AgentValid)

	legacyAgent.validateValid = false
	legacyAgent.validateErrMsg = "invalid outbound syntax"
	valFail, err := syncer.ValidateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{
		DryRunAgent: true,
	})
	require.NoError(t, err)
	assert.False(t, valFail.Valid)
	assert.Equal(t, "invalid outbound syntax", valFail.AgentError)

	// 4. UpdateNodeConfig encrypts ConfigTemplateEnc, and applies on detached ctx when Apply=true.
	legacyAgent.return404OnCoreConfig = false
	legacyAgent.return404OnCoreGet = false
	canceledCtx, cancel := context.WithCancel(ctx)
	resUpdate, err := syncer.UpdateNodeConfig(canceledCtx, xrayNode.ID, NodeConfigCandidate{
		ConfigMode:     &tmplMode,
		ConfigTemplate: &tmplPayload,
		Apply:          true,
	})
	cancel()
	require.NoError(t, err)
	assert.Equal(t, core.ConfigModeTemplate, resUpdate.ConfigMode)
	assert.True(t, resUpdate.Applied)

	snapAfter, err := syncer.GetNodeConfig(ctx, xrayNode.ID, false)
	require.NoError(t, err)
	assert.Equal(t, core.ConfigModeTemplate, snapAfter.ConfigMode)
	assert.True(t, snapAfter.InSync)
	assert.NotEmpty(t, snapAfter.ConfigTemplate)

	// 5. ResetNodeConfig resets back to managed and clears template override.
	resReset, err := syncer.ResetNodeConfig(ctx, xrayNode.ID, true)
	require.NoError(t, err)
	assert.Equal(t, core.ConfigModeManaged, resReset.ConfigMode)
	assert.True(t, resReset.Applied)
	storedAfterReset, err := st.GetNodeByID(ctx, xrayNode.ID)
	require.NoError(t, err)
	assert.Empty(t, storedAfterReset.ConfigTemplateEnc)
}
