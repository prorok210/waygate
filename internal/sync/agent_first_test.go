package sync

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
)

type fakeLifecycleAgentClient struct {
	*fakeCoreAgentClient

	agentVersion   string
	installedCores []proto.InstalledCoreInfo
	capabilities   *proto.CoreCapabilities
	hostInfo       *proto.HostInfoResponse
	trafficError   string

	activateCalls []proto.ActivateCoreRequest
	activateErr   error
	onActivate    func(coreType string)
	stopCalls     int
	probeUpCalls  int
}

var _ CoreLifecycleClient = (*fakeLifecycleAgentClient)(nil)

func (f *fakeLifecycleAgentClient) Health(ctx context.Context) (*proto.HealthResponse, error) {
	resp, err := f.fakeCoreAgentClient.Health(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	resp.AgentVersion = f.agentVersion
	resp.CoreConfigured = f.coreType != core.CoreTypeNone
	resp.InstalledCores = append([]proto.InstalledCoreInfo(nil), f.installedCores...)
	if f.capabilities != nil {
		c := *f.capabilities
		resp.Capabilities = &c
	}
	return resp, nil
}

func (f *fakeLifecycleAgentClient) Metrics(ctx context.Context) (*proto.MetricsResponse, error) {
	resp, err := f.fakeCoreAgentClient.Metrics(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	resp.TrafficError = f.trafficError
	return resp, nil
}

func (f *fakeLifecycleAgentClient) GetHostInfo(_ context.Context) (*proto.HostInfoResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hostInfo != nil {
		cp := *f.hostInfo
		return &cp, nil
	}
	return &proto.HostInfoResponse{Hostname: "agent-host.example.com"}, nil
}

func (f *fakeLifecycleAgentClient) ProbeUpstream(_ context.Context, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probeUpCalls++
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 12, EgressIP: "198.51.100.99", StatusCode: 204}, nil
}

func (f *fakeLifecycleAgentClient) ActivateCore(_ context.Context, req *proto.ActivateCoreRequest) (*proto.ActivateCoreResponse, error) {
	f.mu.Lock()
	f.activateCalls = append(f.activateCalls, *req)
	hook := f.onActivate
	if f.activateErr != nil {
		err := f.activateErr
		f.mu.Unlock()
		return nil, err
	}
	prev := f.coreType
	stoppedPrev := prev != core.CoreTypeNone && prev != req.CoreType
	if stoppedPrev {
		for i := range f.installedCores {
			if f.installedCores[i].Type == prev {
				f.installedCores[i].ServiceActive = false
			}
		}
	}
	f.coreType = req.CoreType
	f.running = serviceActiveForCore(f.installedCores, req.CoreType)
	ver := ""
	switch req.CoreType {
	case core.CoreTypeXray:
		ver = "25.5.1"
	case core.CoreTypeHAProxy:
		ver = "3.0.9"
	}
	f.coreVersion = ver
	installedCopy := append([]proto.InstalledCoreInfo(nil), f.installedCores...)
	f.mu.Unlock()
	if hook != nil {
		hook(req.CoreType)
	}
	return &proto.ActivateCoreResponse{
		CoreType:         req.CoreType,
		PreviousCoreType: prev,
		StoppedPrevious:  stoppedPrev,
		Active:           true,
		CoreVersion:      ver,
		InstalledCores:   installedCopy,
	}, nil
}

func (f *fakeLifecycleAgentClient) StopCore(_ context.Context) (*proto.StopCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopCalls++
	f.running = false
	return &proto.StopCoreResponse{Stopped: true, CoreType: f.coreType}, nil
}

type addrAgentFactory struct {
	mu      sync.Mutex
	byAddr  map[string]AgentClient
	evicted []string
}

func (a *addrAgentFactory) ClientForNode(node store.Node) (AgentClient, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.byAddr[node.AgentAddr]
	if !ok {
		return nil, &proto.APIError{StatusCode: http.StatusBadGateway, Code: "unreachable", Message: "no mock client"}
	}
	return c, nil
}

func (a *addrAgentFactory) Evict(addr string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evicted = append(a.evicted, addr)
}

func openAgentFirstTestStoreAndBox(t *testing.T) (*store.Store, *crypto.Box) {
	t.Helper()
	st := storetest.Open(t)

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	return st, box
}

func TestAgentFirstReconcileSyncRestartAndNodeConfig(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encPriv, err := box.EncryptString(kp.PrivateKey)
	require.NoError(t, err)

	noneNode := &store.Node{
		Name:      "agent-none-1",
		AgentAddr: "10.250.0.10:9223",
		CoreType:  core.CoreTypeNone,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, noneNode))

	xrayNode := &store.Node{
		Name:                 "xray-1",
		AgentAddr:            "10.250.0.11:9223",
		CoreType:             core.CoreTypeXray,
		PublicIPv4:           "198.51.100.11",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     kp.PublicKey,
		RealityShortID:       kp.ShortID,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))

	noneClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		agentVersion:        "0.2.0",
	}
	xrayClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1"},
		agentVersion:        "0.2.0",
	}
	factory := &addrAgentFactory{
		byAddr: map[string]AgentClient{
			noneNode.AgentAddr: noneClient,
			xrayNode.AgentAddr: xrayClient,
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	// 1. ReconcileCluster skips core_type="none" node without error and syncs xray node.
	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.Empty(t, noneClient.applyCoreCalls)
	assert.Empty(t, noneClient.applyXrayCalls)
	assert.Len(t, xrayClient.applyCoreCalls, 1)

	// 2. SyncNode and RestartNode on core_type="none" return ErrCoreNotConfigured.
	_, err = syncer.SyncNode(ctx, noneNode.ID)
	require.ErrorIs(t, err, ErrCoreNotConfigured)
	_, err = syncer.RestartNode(ctx, noneNode.ID)
	require.ErrorIs(t, err, ErrCoreNotConfigured)

	// 3. GetNodeConfig on core_type="none" returns clean empty snapshot with InSync=true.
	snap, err := syncer.GetNodeConfig(ctx, noneNode.ID, false)
	require.NoError(t, err)
	assert.Equal(t, noneNode.ID, snap.NodeID)
	assert.Equal(t, core.CoreTypeNone, snap.CoreType)
	assert.Equal(t, core.ConfigModeManaged, snap.ConfigMode)
	assert.JSONEq(t, "{}", string(snap.CoreConfig))
	assert.Empty(t, snap.RenderedConfig)
	assert.Empty(t, snap.DeployedConfig)
	assert.True(t, snap.InSync)
}

func TestProbeAgentAndInterfaceIPDetection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	agentClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		agentVersion:        "0.3.1",
		capabilities:        &proto.CoreCapabilities{SupportsCoreSwitch: true, SupportsUpstreamProbe: true},
		installedCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"},
			{Type: proto.CoreTypeHAProxy, Available: false},
		},
		hostInfo: &proto.HostInfoResponse{
			Hostname: "vps-edge.example.com",
			OS:       "linux",
			Distro:   "Ubuntu 24.04",
			Arch:     "amd64",
			Interfaces: []proto.HostInterfaceInfo{
				{Name: "lo", State: "up", IPv4: []string{"127.0.0.1/8"}, IPv6: []string{"::1/128"}},
				{Name: "eth1", State: "down", IPv4: []string{"203.0.113.50/24"}, IPv6: []string{"2001:db8::50/64"}},
				{Name: "eth0", State: "up", IPv4: []string{"10.0.0.5/24", "169.254.1.2/16", "198.51.100.42/24"}, IPv6: []string{"fe80::1/64", "fd00:db8::9/64", "2001:db8::42/64"}},
				{Name: "wg1", State: "up", IPv4: []string{"10.250.1.9/24"}},
				{Name: "wg0", State: "up", IPv4: []string{"10.250.0.2/24"}},
			},
		},
	}
	factory := &addrAgentFactory{
		byAddr: map[string]AgentClient{
			"10.250.0.2:9223": agentClient,
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	// Rejects wildcard, link-local, control-char, and scheme-prefixed agent_addr fail-closed.
	_, err = syncer.ProbeAgent(ctx, "0.0.0.0:9223")
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = syncer.ProbeAgent(ctx, "169.254.1.2:9223")
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = syncer.ProbeAgent(ctx, "10.250.0.2:9223\n")
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = syncer.ProbeAgent(ctx, "https://10.250.0.2:9223")
	require.ErrorIs(t, err, ErrInvalidConfig)

	res, err := syncer.ProbeAgent(ctx, "10.250.0.2:9223")
	require.NoError(t, err)
	assert.True(t, res.Reachable)
	assert.Equal(t, "10.250.0.2:9223", res.AgentAddr)
	assert.Equal(t, "0.3.1", res.AgentVersion)
	assert.Equal(t, core.CoreTypeNone, res.CoreType)
	assert.False(t, res.CoreConfigured)
	assert.False(t, res.CoreRunning)
	require.Len(t, res.InstalledCores, 2)
	require.NotNil(t, res.Capabilities)
	assert.True(t, res.Capabilities.SupportsCoreSwitch)
	assert.Equal(t, "vps-edge.example.com", res.Hostname)
	assert.Equal(t, "linux", res.OS)
	assert.Equal(t, "Ubuntu 24.04", res.Distro)
	assert.Equal(t, "amd64", res.Arch)
	assert.Equal(t, "198.51.100.42", res.DetectedIPv4)
	assert.Equal(t, "2001:db8::42", res.DetectedIPv6)
	assert.Equal(t, "10.250.0.2", res.DetectedWGIP)

	// Must not create any DB rows, and must evict transient probe client.
	nodes, err := st.ListNodes(ctx, store.NodeFilter{})
	require.NoError(t, err)
	assert.Empty(t, nodes)
	assert.Contains(t, factory.evicted, "10.250.0.2:9223")
}

func TestDetectHostInterfacesIPsOverlay(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		ifaces   []proto.HostInterfaceInfo
		wantIPv4 string
		wantIPv6 string
		wantWGIP string
	}{
		{
			name: "prefers_amneziawg_when_no_wg",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "eth0", State: "up", IPv4: []string{"198.51.100.10/24"}},
				{Name: "awg0", State: "up", IPv4: []string{"10.250.2.5/24"}},
				{Name: "tailscale0", State: "up", IPv4: []string{"100.64.0.12/32"}},
			},
			wantIPv4: "198.51.100.10",
			wantWGIP: "10.250.2.5",
		},
		{
			name: "detects_tailscale_cgnat",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "eth0", State: "up", IPv4: []string{"203.0.113.15/24"}, IPv6: []string{"2001:db8::15/64"}},
				{Name: "tailscale0", State: "up", IPv4: []string{"100.64.10.20/32"}, IPv6: []string{"fd00:db8::20/128"}},
			},
			wantIPv4: "203.0.113.15",
			wantIPv6: "2001:db8::15",
			wantWGIP: "100.64.10.20",
		},
		{
			name: "detects_zerotier_ula_ipv6",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "ztabc123", State: "up", IPv6: []string{"fe80::1/64", "fd00:db8::77/64"}},
			},
			wantWGIP: "fd00:db8::77",
		},
		{
			name: "prefers_up_overlay_over_down_wg0",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "wg0", State: "down", IPv4: []string{"10.250.0.1/24"}},
				{Name: "tailscale0", State: "up", IPv4: []string{"100.64.0.99/32"}},
			},
			wantWGIP: "100.64.0.99",
		},
		{
			name: "prefers_wg0_when_multiple_overlay_interfaces_up",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "zt0", State: "up", IPv4: []string{"172.28.240.3/28"}},
				{Name: "awg0", State: "up", IPv4: []string{"10.250.3.3/24"}},
				{Name: "wg0", State: "up", IPv4: []string{"10.250.0.3/24"}},
			},
			wantWGIP: "10.250.0.3",
		},
		{
			name: "ignores_public_or_link_local_on_overlay_interface",
			ifaces: []proto.HostInterfaceInfo{
				{Name: "awg0", State: "up", IPv4: []string{"169.254.1.5/16", "198.51.100.99/24"}},
				{Name: "zt1", State: "up", IPv4: []string{"172.28.240.5/28"}},
			},
			wantWGIP: "172.28.240.5",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotV4, gotV6, gotWG := detectHostInterfacesIPs(tc.ifaces)
			assert.Equal(t, tc.wantIPv4, gotV4)
			assert.Equal(t, tc.wantIPv6, gotV6)
			assert.Equal(t, tc.wantWGIP, gotWG)
		})
	}
}

func TestSwitchNodeCoreFailClosedAndPersistence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	tmplEnc, err := box.EncryptString(`{"log":{"loglevel":"warning"}}`)
	require.NoError(t, err)
	node := &store.Node{
		Name:              "switch-1",
		AgentAddr:         "10.250.0.20:9223",
		PublicIPv4:        "198.51.100.20",
		CoreType:          core.CoreTypeNone,
		CoreConfigJSON:    "{}",
		ConfigMode:        core.ConfigModeManaged,
		ConfigTemplateEnc: tmplEnc,
		Enabled:           true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	client := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		agentVersion:        "0.3.1",
		installedCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"},
			{Type: proto.CoreTypeHAProxy, Available: true, Version: "3.0.9"},
		},
	}
	factory := &addrAgentFactory{byAddr: map[string]AgentClient{node.AgentAddr: client}}

	var statusUpdates []NodeStatusUpdate
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		OnNodeStatus: func(_ context.Context, u NodeStatusUpdate) {
			statusUpdates = append(statusUpdates, u)
		},
	})
	require.NoError(t, err)
	syncer.recordAppliedConfigWithChains(node.ID, node.AgentAddr, "old-hash", "old-struct", "", "")

	// 1. Unsupported core_type rejected before touching agent.
	_, err = syncer.SwitchNodeCore(ctx, node.ID, "caddy")
	require.ErrorIs(t, err, ErrConfigValidation)
	assert.Empty(t, client.activateCalls)

	// 2. Agent rejects ActivateCore with 409 core_unavailable -> DB MUST NOT mutate!
	client.activateErr = &proto.APIError{StatusCode: http.StatusConflict, Code: "core_unavailable", Message: "haproxy not installed"}
	_, err = syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeHAProxy)
	require.ErrorIs(t, err, ErrCoreUnavailable)
	reloaded, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, core.CoreTypeNone, reloaded.CoreType)
	assert.Equal(t, tmplEnc, reloaded.ConfigTemplateEnc)

	// 3. Switch none -> xray with stopped service (ServiceActive: false) succeeds:
	//    ActivateCoreResponse.Active is true, while persisted CoreRunning and SSE XrayUp remain false.
	client.activateErr = nil
	res, err := syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeXray)
	require.NoError(t, err)
	assert.Equal(t, core.CoreTypeNone, res.PreviousCoreType)
	assert.Equal(t, core.CoreTypeXray, res.CoreType)
	assert.True(t, res.Active)
	assert.Equal(t, "25.5.1", res.CoreVersion)

	reloaded, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, core.CoreTypeXray, reloaded.CoreType)
	assert.Equal(t, "{}", reloaded.CoreConfigJSON)
	assert.Equal(t, core.ConfigModeManaged, reloaded.ConfigMode)
	assert.Empty(t, reloaded.ConfigTemplateEnc)
	assert.False(t, reloaded.CoreRunning)
	assert.Equal(t, "25.5.1", reloaded.LastCoreVersion)
	var reloadedCores []proto.InstalledCoreInfo
	require.NoError(t, json.Unmarshal([]byte(reloaded.InstalledCoresJSON), &reloadedCores))
	require.NotEmpty(t, reloadedCores)
	assert.Equal(t, proto.CoreTypeXray, reloadedCores[0].Type)
	_, hasCached := syncer.getAppliedConfig(node.ID)
	assert.False(t, hasCached)
	require.Len(t, statusUpdates, 1)
	assert.False(t, statusUpdates[0].XrayUp)

	// 3b. Switch xray -> haproxy with ServiceActive: true persists CoreRunning=true and emits XrayUp=true.
	client.installedCores = []proto.InstalledCoreInfo{
		{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1", ServiceActive: false},
		{Type: proto.CoreTypeHAProxy, Available: true, Version: "3.0.9", ServiceActive: true},
	}
	resHA, err := syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeHAProxy)
	require.NoError(t, err)
	assert.True(t, resHA.Active)
	assert.True(t, resHA.Node.CoreRunning)
	require.Len(t, statusUpdates, 2)
	assert.True(t, statusUpdates[1].XrayUp)

	// 3c. Switch haproxy -> none keeps Active=true from agent while forcing CoreRunning=false.
	resNone, err := syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeNone)
	require.NoError(t, err)
	assert.True(t, resNone.Active)
	assert.False(t, resNone.Node.CoreRunning)
	require.Len(t, statusUpdates, 3)
	assert.False(t, statusUpdates[2].XrayUp)

	// Switch back to xray for chain-conflict check below.
	_, err = syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeXray)
	require.NoError(t, err)

	// 4. Create enabled chain on switch-1; switching xray -> none or xray -> haproxy MUST fail closed BEFORE calling agent!
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "direct-1",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))
	callsBefore := len(client.activateCalls)
	_, err = syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeNone)
	require.ErrorIs(t, err, ErrConfigConflict)
	assert.Len(t, client.activateCalls, callsBefore, "must not contact agent on chain conflict")

	_, err = syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeHAProxy)
	require.ErrorIs(t, err, ErrConfigConflict)
	assert.Len(t, client.activateCalls, callsBefore, "must not contact agent on chain conflict")
}

func TestFetchNodeSnapshotNoneAndTrafficErrorAndSelectProbeNode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	// Create 3 nodes where alphabetically: a-none (no xray), b-haproxy (no xray), c-xray (active xray).
	noneNode := &store.Node{
		Name:      "a-none",
		AgentAddr: "10.250.0.30:9223",
		CoreType:  core.CoreTypeNone,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, noneNode))

	haNode := &store.Node{
		Name:      "b-haproxy",
		AgentAddr: "10.250.0.31:9223",
		CoreType:  core.CoreTypeHAProxy,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))

	xrayNode := &store.Node{
		Name:      "c-xray",
		AgentAddr: "10.250.0.32:9223",
		CoreType:  core.CoreTypeXray,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))

	noneClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		agentVersion:        "0.4.0",
		installedCores:      []proto.InstalledCoreInfo{{Type: proto.CoreTypeXray, Available: false}},
	}
	haClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy, coreVersion: "3.0.9", running: true},
		agentVersion:        "0.4.0",
	}
	xrayClient := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true},
		agentVersion:        "0.4.0",
		trafficError:        "grpc temporarily unavailable",
		installedCores:      []proto.InstalledCoreInfo{{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"}},
	}

	factory := &addrAgentFactory{
		byAddr: map[string]AgentClient{
			noneNode.AgentAddr: noneClient,
			haNode.AgentAddr:   haClient,
			xrayNode.AgentAddr: xrayClient,
		},
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)

	// 1. FetchNodeSnapshot on core_type="none" succeeds without resolving driver, sets CoreUnconfigured=true, persists runtime fields.
	snapNone, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: noneNode.ID, Name: noneNode.Name, Enabled: true, CoreUnconfigured: true})
	require.NoError(t, err)
	assert.True(t, snapNone.Reachable)
	assert.True(t, snapNone.CoreUnconfigured)
	assert.False(t, snapNone.CoreRunning)
	assert.False(t, snapNone.XrayUp)
	assert.True(t, snapNone.TransitOK)
	assert.True(t, snapNone.IPHealthy)
	assert.Equal(t, "0.4.0", snapNone.AgentVersion)
	require.Len(t, snapNone.InstalledCores, 1)

	storedNone, err := st.GetNodeByID(ctx, noneNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "0.4.0", storedNone.AgentVersion)
	assert.False(t, storedNone.CoreRunning)
	var storedNoneCores []proto.InstalledCoreInfo
	require.NoError(t, json.Unmarshal([]byte(storedNone.InstalledCoresJSON), &storedNoneCores))
	require.Len(t, storedNoneCores, 1)
	assert.Equal(t, proto.CoreTypeXray, storedNoneCores[0].Type)

	// 2. FetchNodeSnapshot with TrafficError succeeds cleanly without failing snapshot.
	snapXray, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: xrayNode.ID, Name: xrayNode.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snapXray.Reachable)
	assert.True(t, snapXray.CoreRunning)
	assert.False(t, snapXray.CoreUnconfigured)
	assert.Empty(t, snapXray.UserTraffic)

	// 3. ProbeUpstreamOnNode(nodeID=0) skips a-none and b-haproxy and picks c-xray!
	outbound := json.RawMessage(`{"tag":"probe","protocol":"freedom"}`)
	probeResp, err := syncer.ProbeUpstreamOnNode(ctx, 0, outbound, "https://example.com", 3*time.Second)
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, 0, noneClient.probeUpCalls)
	assert.Equal(t, 0, haClient.probeUpCalls)
	assert.Equal(t, 1, xrayClient.probeUpCalls)

	// 4. Explicit nodeID targeting a-none (without installed xray) fails with ErrCoreNotConfigured.
	_, err = syncer.ProbeUpstreamOnNode(ctx, noneNode.ID, outbound, "https://example.com", 3*time.Second)
	require.ErrorIs(t, err, ErrCoreNotConfigured)

	// 5. Disable c-xray: no node can probe -> ErrNoEnabledNode.
	xrayNode.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, xrayNode))
	_, err = syncer.ProbeUpstreamOnNode(ctx, 0, outbound, "https://example.com", 3*time.Second)
	require.ErrorIs(t, err, ErrNoEnabledNode)

	// 6. Mark a-none as having installed xray available -> fallback selection picks a-none!
	require.NoError(t, st.UpdateNodeAgentRuntimeStatus(ctx, noneNode.ID, store.NodeRuntimeStatus{
		InstalledCoresJSON: `[{"type":"xray","available":true,"version":"25.5.1"}]`,
		HasInstalledCores:  true,
	}))
	probeResp2, err := syncer.ProbeUpstreamOnNode(ctx, 0, outbound, "https://example.com", 3*time.Second)
	require.NoError(t, err)
	assert.True(t, probeResp2.OK)
	assert.Equal(t, 1, noneClient.probeUpCalls)
}

func TestSwitchNodeCoreWithPatchPrechecksAndRollsBackAgentOnDBFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	other := &store.Node{
		Name:      "existing-peer",
		AgentAddr: "10.250.0.41:9223",
		CoreType:  core.CoreTypeNone,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, other))

	node := &store.Node{
		Name:      "atomic-switch-node",
		AgentAddr: "10.250.0.42:9223",
		CoreType:  core.CoreTypeXray,
		Enabled:   true,
	}
	require.NoError(t, st.CreateNode(ctx, node))
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, node.ID, time.Now().UTC(), "25.5.1", "prev-hash", "prev-struct", ""))

	client := &fakeLifecycleAgentClient{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true},
		agentVersion:        "0.5.0",
		installedCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1", ServiceActive: true},
			{Type: proto.CoreTypeHAProxy, Available: true, Version: "3.0.9", ServiceActive: true},
		},
	}
	factory := &addrAgentFactory{
		byAddr: map[string]AgentClient{node.AgentAddr: client},
	}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Pre-checks reject missing dns_provider_id and existing duplicate name BEFORE calling ActivateCore.
	badDNSID := int64(99999)
	patchedBadDNS := *node
	patchedBadDNS.CoreType = core.CoreTypeHAProxy
	patchedBadDNS.DNSProviderID = &badDNSID
	_, err = syncer.SwitchNodeCoreWithPatch(ctx, patchedBadDNS)
	require.ErrorIs(t, err, store.ErrInvalidInput)
	assert.Empty(t, client.activateCalls, "invalid dns_provider_id must fail before touching live agent")

	patchedExistingDup := *node
	patchedExistingDup.Name = other.Name
	patchedExistingDup.CoreType = core.CoreTypeHAProxy
	_, err = syncer.SwitchNodeCoreWithPatch(ctx, patchedExistingDup)
	require.ErrorIs(t, err, store.ErrConflict)
	assert.Empty(t, client.activateCalls, "known duplicate name must fail before touching live agent")

	rp := &store.RoutingProfile{
		Name:      "sync-rp-guard",
		CoreType:  core.CoreTypeXray,
		RulesJSON: `[{"action":"direct","domains":["example.com"]}]`,
		Enabled:   true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, rp))
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, node.ID, []store.NodeRoutingProfile{
		{ProfileID: rp.ID, Priority: 1},
	}))
	_, err = syncer.SwitchNodeCore(ctx, node.ID, core.CoreTypeHAProxy)
	require.ErrorIs(t, err, store.ErrConflict)
	require.ErrorIs(t, err, store.ErrRoutingProfileCoreTypeConflict)
	assert.Empty(t, client.activateCalls, "bound routing profile must fail before touching live agent")
	require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, node.ID, nil))

	// 2. If DB persistence fails AFTER ActivateCore(haproxy) succeeds (e.g. concurrent unique-name
	//    conflict inserted during the agent RPC), SwitchNodeCoreWithPatch MUST roll back the live
	//    agent to previous core (xray) and leave DB completely untouched.
	var raceInjected bool
	client.onActivate = func(coreType string) {
		if coreType == core.CoreTypeHAProxy && !raceInjected {
			raceInjected = true
			_ = st.CreateNode(ctx, &store.Node{
				Name:      "raced-target-name",
				AgentAddr: "10.250.0.49:9223",
				CoreType:  core.CoreTypeNone,
				Enabled:   true,
			})
		}
	}
	patchedRacedName := *node
	patchedRacedName.Name = "raced-target-name"
	patchedRacedName.CoreType = core.CoreTypeHAProxy
	_, err = syncer.SwitchNodeCoreWithPatch(ctx, patchedRacedName)
	require.ErrorIs(t, err, store.ErrConflict)

	require.Len(t, client.activateCalls, 2, "agent must receive forward activate(haproxy) followed by rollback activate(xray)")
	assert.Equal(t, core.CoreTypeHAProxy, client.activateCalls[0].CoreType)
	assert.Equal(t, core.CoreTypeXray, client.activateCalls[1].CoreType)
	assert.Equal(t, core.CoreTypeXray, client.coreType)
	assert.Equal(t, 1, len(client.restartCoreReqs)+client.restartXrayCnt, "rollback must restart previously running prevCore after re-activating it")
	assert.True(t, client.running, "previously running prevCore must be running again after rollback")

	reloaded, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "atomic-switch-node", reloaded.Name)
	assert.Equal(t, core.CoreTypeXray, reloaded.CoreType)
	assert.Equal(t, "prev-hash", reloaded.LastConfigHash, "rolled-back core switch must preserve previous applied hashes")
	assert.Equal(t, "prev-struct", reloaded.LastStructuralHash)
}
