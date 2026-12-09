package sync

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/acme"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

type fakeACMEForSNIMux struct {
	t       *testing.T
	onIssue func(ctx context.Context, req acme.IssueRequest)
}

func (f *fakeACMEForSNIMux) Issue(ctx context.Context, req acme.IssueRequest) (*acme.IssuedCert, error) {
	if f.onIssue != nil {
		f.onIssue(ctx, req)
	}
	if req.InstallALPNChallenge != nil {
		if err := req.InstallALPNChallenge(ctx, req.Domain, "ALPN-CERT", "ALPN-KEY", 60); err != nil {
			return nil, err
		}
		if req.ClearALPNChallenge != nil {
			_ = req.ClearALPNChallenge(ctx, req.Domain)
		}
	}
	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(f.t, req.Domain, time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour))
	return &acme.IssuedCert{
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		NotAfter:    time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second),
		Issuer:      "Test ACME",
		Fingerprint: "fp-" + req.Domain,
	}, nil
}

func TestPreflightAndValidationForAgentSNIMuxAndHAProxySNI(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	// 1. Xray node with exit_sni_mux=false.
	xrayNoMux := createMirrorTestNode(t, st, "xray-no-mux", store.NodeConnectionModeReverse)
	xrayNoMux.CoreType = core.CoreTypeXray
	xrayNoMux.ExitSNIMux = false
	xrayNoMux.DirectPort = 443
	xrayNoMux.RealitySNI = "www.example.com"
	require.NoError(t, st.UpdateNode(ctx, xrayNoMux))

	// 2. Xray node with exit_sni_mux=true.
	xrayWithMux := createMirrorTestNode(t, st, "xray-with-mux", store.NodeConnectionModeReverse)
	xrayWithMux.CoreType = core.CoreTypeXray
	xrayWithMux.ExitSNIMux = true
	xrayWithMux.DirectPort = 8443
	xrayWithMux.RealitySNI = "www.example.com"
	require.NoError(t, st.UpdateNode(ctx, xrayWithMux))

	// 3. CoreType=none reverse node.
	noneNode := createMirrorTestNode(t, st, "none-edge", store.NodeConnectionModeReverse)
	noneNode.CoreType = core.CoreTypeNone
	noneNode.CoreConfigJSON = "{}"
	require.NoError(t, st.UpdateNode(ctx, noneNode))

	// 4. CoreType=haproxy reverse node.
	haNode := createMirrorTestNode(t, st, "ha-edge", store.NodeConnectionModeReverse)
	haNode.CoreType = core.CoreTypeHAProxy
	haNode.CoreConfigJSON = `{"sni_routing_mode":"auto"}`
	require.NoError(t, st.UpdateNode(ctx, haNode))

	// Unprivileged CAP_NET_BIND_SERVICE=false on xrayNoMux, xrayWithMux initially.
	noCapClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeXray, Available: true}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	privXrayClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeXray, Available: true}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	noneClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	// HAProxy node agent intentionally reports CanBindPrivilegedPort=false because HAProxy owns :443.
	haClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeHAProxy, Available: true}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}

	factory := &mirrorTestClientFactory{
		byNode: map[int64]AgentClient{
			xrayNoMux.ID:   noCapClient,
			xrayWithMux.ID: noCapClient,
			noneNode.ID:    noneClient,
			haNode.ID:      haClient,
		},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:   st,
		Box:     box,
		Clients: factory,
		ACME:    &fakeACMEForSNIMux{t: t},
		ResolveIPs: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("198.51.100.10")}, nil
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// A. Preflight agent_sni_mux on xray-no-mux returns BOTH xray_exit_sni_mux_disabled AND missing_cap_net_bind_service + snippet.
	pfNoMux, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayNoMux.ID,
		Domain:     "sub.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.NoError(t, err)
	assert.False(t, pfNoMux.OK)
	assert.Equal(t, core.CoreTypeXray, pfNoMux.NodeCoreType)
	require.NotNil(t, pfNoMux.ExitSNIMux)
	assert.False(t, *pfNoMux.ExitSNIMux)
	require.Len(t, pfNoMux.Hints, 2)
	assert.Equal(t, "xray_exit_sni_mux_disabled", pfNoMux.Hints[0].Code)
	assert.Equal(t, "missing_cap_net_bind_service", pfNoMux.Hints[1].Code)
	assert.Contains(t, pfNoMux.Hints[1].Snippet, "CAP_NET_BIND_SERVICE")

	// B. Switch xrayWithMux client to CAP_NET_BIND_SERVICE=true -> OK, and rejects collision with reality_sni.
	factory.byNode[xrayWithMux.ID] = privXrayClient
	pfOK, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "sub-mux.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.NoError(t, err)
	assert.True(t, pfOK.OK)
	require.NotNil(t, pfOK.ExitSNIMux)
	assert.True(t, *pfOK.ExitSNIMux)

	pfCollision, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "www.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
	})
	require.NoError(t, err)
	assert.False(t, pfCollision.OK)
	assert.Equal(t, "domain_conflicts_reality_sni", pfCollision.Hints[0].Code)

	// C. CreateMirror with agent_sni_mux on xray-no-mux fails validation fail-closed.
	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(t, "sub-mux.example.com", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     xrayNoMux.ID,
		Domain:     "sub-mux.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    certPEM,
		KeyPEM:     keyPEM,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	// D. Two agent_sni_mux mirrors on xrayWithMux share :443 cleanly and pass SNIMux target to agent.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "sub-mux.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    certPEM,
		KeyPEM:     keyPEM,
	})
	require.NoError(t, err)

	pfSecondMux, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "sub-mux2.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.True(t, pfSecondMux.OK)
	assert.False(t, pfSecondMux.PortConflict)

	var lastXraySync proto.SyncMirrorsRequest
	require.Eventually(t, func() bool {
		req, ok := privXrayClient.lastSyncRequest()
		if !ok {
			return false
		}
		lastXraySync = req
		return true
	}, 3*time.Second, 15*time.Millisecond)
	require.NotNil(t, lastXraySync.SNIMux)
	assert.True(t, lastXraySync.SNIMux.Enabled)
	assert.Equal(t, "127.0.0.1:8443", lastXraySync.SNIMux.TargetAddr)
	assert.Equal(t, []string{"www.example.com"}, lastXraySync.SNIMux.ServerNames)

	// E. haproxy_sni preflight fails on non-haproxy node and succeeds on haproxy node even without CAP_NET_BIND_SERVICE.
	pfHABadNode, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     noneNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.False(t, pfHABadNode.OK)
	assert.Equal(t, "haproxy_required", pfHABadNode.Hints[0].Code)

	pfHAOK, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     haNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.NoError(t, err)
	assert.True(t, pfHAOK.OK)
	assert.False(t, pfHAOK.CanBindPrivilegedPort)

	// F. Cannot bind haproxy_sni mirror on dedicated port != 443.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     haNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 2096,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	// G. None node serves agent_sni_mux without SNIMux target.
	noneCert, noneKey, _, _ := generateSyncTestCertPEM(t, "none-mux.example.com", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     noneNode.ID,
		Domain:     "none-mux.example.com",
		ListenMode: store.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    noneCert,
		KeyPEM:     noneKey,
	})
	require.NoError(t, err)
	var lastNoneSync proto.SyncMirrorsRequest
	require.Eventually(t, func() bool {
		req, ok := noneClient.lastSyncRequest()
		if !ok {
			return false
		}
		lastNoneSync = req
		return true
	}, 3*time.Second, 15*time.Millisecond)
	assert.Nil(t, lastNoneSync.SNIMux)
}

func TestHAProxySNICoordinatedSyncACMEAndCoreSwitchGuard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	haNode := createMirrorTestNode(t, st, "ha-relay", store.NodeConnectionModeReverse)
	haNode.CoreType = core.CoreTypeHAProxy
	haNode.CoreConfigJSON = `{"sni_routing_mode":"auto","bind_ipv4":true,"bind_ipv6":false}`
	require.NoError(t, st.UpdateNode(ctx, haNode))

	haAgent := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeHAProxy, Available: true, Version: "2.8.5"}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	// Make ApplyCoreConfig echo the hash back so SyncNode succeeds deterministically.
	var (
		mu             sync.Mutex
		appliedConfigs []string
	)
	syncCli := &echoHashHAProxyAgentClient{
		fakeMirrorAgentClient: haAgent,
		onApplyConfig: func(req proto.ApplyCoreConfigRequest) {
			mu.Lock()
			appliedConfigs = append(appliedConfigs, req.Config)
			mu.Unlock()
		},
	}

	factory := &mirrorTestClientFactory{byNode: map[int64]AgentClient{haNode.ID: syncCli}}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:             st,
		Box:               box,
		ClientFactory:     factory,
		HAProxyMirrorPort: 19555,
	})
	require.NoError(t, err)

	var order []string
	acmeHook := &fakeACMEForSNIMux{
		t: t,
		onIssue: func(_ context.Context, _ acme.IssueRequest) {
			mu.Lock()
			order = append(order, "acme_issue_configs="+string(rune('0'+len(appliedConfigs))))
			mu.Unlock()
		},
	}
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:             st,
		Box:               box,
		Clients:           factory,
		ACME:              acmeHook,
		HAProxyMirrorPort: 19555,
		SyncNodeCore: func(callCtx context.Context, nodeID int64) error {
			_, serr := syncer.SyncNode(callCtx, nodeID)
			return serr
		},
		ProbeDialFn: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, context.Canceled
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:       haNode.ID,
		Domain:       "ha-sub.example.com",
		ListenMode:   store.MirrorListenModeHAProxySNI,
		ListenPort:   443,
		TLSMode:      store.MirrorTLSModeACMEALPN01,
		ACMEProvider: "letsencrypt",
		ACMEEmail:    "ops@example.com",
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	assert.Equal(t, "https://ha-sub.example.com", MirrorOriginURL(created.Domain, created.ListenPort))

	// HAProxy config MUST have been synced BEFORE ACME TLS-ALPN-01 issued, and must contain ACL + backend.
	require.Eventually(t, func() bool {
		haAgent.syncMu.Lock()
		nChall := len(haAgent.challengeCalls)
		haAgent.syncMu.Unlock()
		return nChall > 0 && !mgr.isProvisioningInFlight(created.ID)
	}, 3*time.Second, 15*time.Millisecond)

	mu.Lock()
	require.GreaterOrEqual(t, len(appliedConfigs), 1)
	assert.Equal(t, []string{"acme_issue_configs=1"}, order)
	cfgAfterCreate := appliedConfigs[len(appliedConfigs)-1]
	mu.Unlock()
	assert.Contains(t, cfgAfterCreate, "acl waygate_sub_mirror_sni req.ssl_sni -i ha-sub.example.com")
	assert.Contains(t, cfgAfterCreate, "use_backend waygate_sub_mirror if waygate_sub_mirror_sni")
	assert.Contains(t, cfgAfterCreate, "server srv_waygate_sub_mirror 127.0.0.1:19555 send-proxy-v2")

	// SetMirrorACMEChallenge must pass ListenMode=haproxy_sni & HAProxyMirrorPort=19555.
	haAgent.syncMu.Lock()
	require.NotEmpty(t, haAgent.challengeCalls)
	assert.Equal(t, store.MirrorListenModeHAProxySNI, haAgent.challengeCalls[0].ListenMode)
	assert.Equal(t, 19555, haAgent.challengeCalls[0].HAProxyMirrorPort)
	haAgent.syncMu.Unlock()

	// SwitchNodeCore away from haproxy must fail closed while enabled haproxy_sni mirror exists.
	_, err = syncer.SwitchNodeCore(ctx, haNode.ID, core.CoreTypeXray)
	require.ErrorIs(t, err, ErrConfigConflict)

	// DeleteMirror removes the ACL & backend from haproxy.cfg cleanly.
	require.NoError(t, mgr.DeleteMirror(ctx, created.ID, false))
	mu.Lock()
	cfgAfterDelete := appliedConfigs[len(appliedConfigs)-1]
	mu.Unlock()
	assert.NotContains(t, cfgAfterDelete, "waygate_sub_mirror")
}

type echoHashHAProxyAgentClient struct {
	*fakeMirrorAgentClient
	onApplyConfig func(req proto.ApplyCoreConfigRequest)
}

var _ CoreAgentClient = (*echoHashHAProxyAgentClient)(nil)

func (c *echoHashHAProxyAgentClient) ApplyCoreConfig(_ context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	if c.onApplyConfig != nil && req != nil {
		c.onApplyConfig(*req)
	}
	return &proto.ApplyCoreConfigResponse{
		Applied:     true,
		CoreType:    req.CoreType,
		CoreVersion: "2.8.5",
		ConfigHash:  req.ExpectedHash,
	}, nil
}
