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

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

type fakeACMEForMirrorModes struct {
	t       *testing.T
	onIssue func(ctx context.Context, req certs.IssueRequest)
}

func (f *fakeACMEForMirrorModes) Issue(ctx context.Context, req certs.IssueRequest) (*certs.IssuedCert, error) {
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
	return &certs.IssuedCert{
		CertPEM:     certPEM,
		KeyPEM:      []byte(keyPEM),
		NotAfter:    time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second),
		Issuer:      "Test ACME",
		Fingerprint: "fp-" + req.Domain,
	}, nil
}

func TestPreflightAndValidationModeMatrixAndPortCollisions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	// 1. Xray node with exit_sni_mux=false.
	xrayNoMux := createMirrorTestNode(t, st, "xray-no-mux", store.NodeConnectionModeReverse)
	xrayNoMux.CoreType = core.CoreTypeXray
	xrayNoMux.ExitSNIMux = false
	xrayNoMux.DirectPort = 8443
	xrayNoMux.TransitPort = 8444
	xrayNoMux.CoverTLSPort = 9443
	xrayNoMux.RealitySNI = "www.example.com"
	require.NoError(t, st.UpdateNode(ctx, xrayNoMux))

	// Add an enabled chain with custom client entry_port=8446 on xrayNoMux.
	chainCustom := &store.Chain{
		Name:       "c-custom-entry",
		Label:      "Custom Entry",
		EntryPort:  8446,
		EgressMode: "direct",
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrayNoMux.ID, TransitFamily: "ipv4"}},
	}
	require.NoError(t, st.CreateChain(ctx, chainCustom))

	// 2. Xray node with exit_sni_mux=true (external SNI proxy like nginx on :443 -> Xray on direct_port=8443).
	xrayWithMux := createMirrorTestNode(t, st, "xray-with-mux", store.NodeConnectionModeReverse)
	xrayWithMux.CoreType = core.CoreTypeXray
	xrayWithMux.ExitSNIMux = true
	xrayWithMux.DirectPort = 8443
	xrayWithMux.TransitPort = 8444
	xrayWithMux.CoverTLSPort = 9443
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

	// Unprivileged agents on Xray and HAProxy nodes (no CAP_NET_BIND_SERVICE required).
	xrayClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeXray, Available: true}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	noneUnprivClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	nonePrivClient := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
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
			xrayNoMux.ID:   xrayClient,
			xrayWithMux.ID: xrayClient,
			noneNode.ID:    noneUnprivClient,
			haNode.ID:      haClient,
		},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:   st,
		Box:     box,
		Clients: factory,
		ACME:    &fakeACMEForMirrorModes{t: t},
		ResolveIPs: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("198.51.100.10")}, nil
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(t, "sub.example.com", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))

	// A. Removed agent_sni_mux mode is rejected fail-closed in both preflight and CreateMirror.
	pfMux, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "sub.example.com",
		ListenMode: "agent_sni_mux",
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.False(t, pfMux.OK)
	assert.NotEmpty(t, pfMux.Errors)

	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     noneNode.ID,
		Domain:     "sub.example.com",
		ListenMode: "agent_sni_mux",
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    certPEM,
		KeyPEM:     keyPEM,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)

	// B. Xray node (exit_sni_mux=false):
	//    - :443 forbidden (no CAP_NET_BIND_SERVICE snippet emitted for Xray)
	//    - :8443 allowed (direct_port not bound when exit_sni_mux=false)
	//    - :8444 (transit_port), :9443 (cover_tls_port), :8446 (chain entry_port) forbidden!
	pfXray443, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayNoMux.ID,
		Domain:     "sub.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.False(t, pfXray443.OK)
	assert.True(t, pfXray443.PortConflict)
	require.Len(t, pfXray443.Hints, 1)
	assert.Equal(t, "port_conflicts_xray_443", pfXray443.Hints[0].Code)

	pfXray8443OK, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayNoMux.ID,
		Domain:     "sub.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 8443,
	})
	require.NoError(t, err)
	assert.True(t, pfXray8443OK.OK)
	assert.False(t, pfXray8443OK.PortConflict)

	for _, tc := range []struct {
		name string
		port int
		code string
	}{
		{"transit_port", 8444, "port_conflicts_xray_transit_port"},
		{"cover_tls_port", 9443, "port_conflicts_xray_cover_tls_port"},
		{"chain_entry_port", 8446, "port_conflicts_chain_entry_port"},
	} {
		pf, perr := mgr.PreflightMirror(ctx, MirrorPreflightInput{
			NodeID:     xrayNoMux.ID,
			Domain:     "sub.example.com",
			ListenMode: store.MirrorListenModeDedicatedPort,
			ListenPort: tc.port,
		})
		require.NoError(t, perr, tc.name)
		assert.False(t, pf.OK, tc.name)
		assert.True(t, pf.PortConflict, tc.name)
		require.NotEmpty(t, pf.Hints, tc.name)
		assert.Equal(t, tc.code, pf.Hints[0].Code, tc.name)

		_, cerr := mgr.CreateMirror(ctx, CreateMirrorInput{
			NodeID:     xrayNoMux.ID,
			Domain:     "sub.example.com",
			ListenMode: store.MirrorListenModeDedicatedPort,
			ListenPort: tc.port,
			TLSMode:    store.MirrorTLSModeCustomPEM,
			CertPEM:    certPEM,
			KeyPEM:     keyPEM,
		})
		require.ErrorIs(t, cerr, ErrMirrorConflict, tc.name)
	}

	// C. Xray node (exit_sni_mux=true): BOTH :443 AND direct_port (:8443) are forbidden; :2096 succeeds.
	for _, tc := range []struct {
		port int
		code string
	}{
		{443, "port_conflicts_xray_443"},
		{8443, "port_conflicts_xray_direct_port"},
	} {
		pf, perr := mgr.PreflightMirror(ctx, MirrorPreflightInput{
			NodeID:     xrayWithMux.ID,
			Domain:     "sub.example.com",
			ListenMode: store.MirrorListenModeDedicatedPort,
			ListenPort: tc.port,
		})
		require.NoError(t, perr)
		assert.False(t, pf.OK)
		assert.True(t, pf.PortConflict)
		require.NotEmpty(t, pf.Hints)
		assert.Equal(t, tc.code, pf.Hints[0].Code)

		_, cerr := mgr.CreateMirror(ctx, CreateMirrorInput{
			NodeID:     xrayWithMux.ID,
			Domain:     "sub.example.com",
			ListenMode: store.MirrorListenModeDedicatedPort,
			ListenPort: tc.port,
			TLSMode:    store.MirrorTLSModeCustomPEM,
			CertPEM:    certPEM,
			KeyPEM:     keyPEM,
		})
		require.ErrorIs(t, cerr, ErrMirrorConflict)
	}

	pfXray2096, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     xrayWithMux.ID,
		Domain:     "sub.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 2096,
	})
	require.NoError(t, err)
	assert.True(t, pfXray2096.OK)

	// D. core_type=none node: dedicated_port:443 requires CAP_NET_BIND_SERVICE (shows drop-in snippet when missing),
	//    and succeeds once privileged bind is available (serving multiple domains on :443 via SNI).
	pfNoneUnpriv, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     noneNode.ID,
		Domain:     "none-1.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.NoError(t, err)
	assert.False(t, pfNoneUnpriv.OK)
	assert.False(t, pfNoneUnpriv.PortConflict)
	require.Len(t, pfNoneUnpriv.Hints, 1)
	assert.Equal(t, "missing_cap_net_bind_service", pfNoneUnpriv.Hints[0].Code)
	assert.Contains(t, pfNoneUnpriv.Hints[0].Snippet, "CAP_NET_BIND_SERVICE")

	factory.byNode[noneNode.ID] = nonePrivClient
	pfNonePriv, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     noneNode.ID,
		Domain:     "none-1.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.NoError(t, err)
	assert.True(t, pfNonePriv.OK)

	noneCert1, noneKey1, _, _ := generateSyncTestCertPEM(t, "none-1.example.com", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     noneNode.ID,
		Domain:     "none-1.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    noneCert1,
		KeyPEM:     noneKey1,
	})
	require.NoError(t, err)

	// Second distinct domain on same core_type=none node on :443 shares the listener via TLS SNI.
	pfNoneSecond, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     noneNode.ID,
		Domain:     "none-2.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.True(t, pfNoneSecond.OK)
	assert.False(t, pfNoneSecond.PortConflict)

	// E. haproxy_sni preflight fails on non-haproxy node and succeeds on haproxy node without CAP_NET_BIND_SERVICE;
	//    dedicated_port:443 on haproxy node is rejected because HAProxy owns :443.
	pfHABadNode, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     noneNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.False(t, pfHABadNode.OK)
	assert.Equal(t, "haproxy_required", pfHABadNode.Hints[0].Code)

	pfHADed443, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     haNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
	})
	require.NoError(t, err)
	assert.False(t, pfHADed443.OK)
	assert.True(t, pfHADed443.PortConflict)
	assert.Equal(t, "port_conflicts_haproxy_port", pfHADed443.Hints[0].Code)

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

	// F. Cannot bind haproxy_sni mirror on port != 443.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     haNode.ID,
		Domain:     "ha.example.com",
		ListenMode: store.MirrorListenModeHAProxySNI,
		ListenPort: 2096,
		TLSMode:    store.MirrorTLSModeACMEALPN01,
	})
	require.ErrorIs(t, err, ErrMirrorInvalid)
}

func TestHAProxySNICoordinatedSyncACMEAndCoreSwitchGuard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	haNode := createMirrorTestNode(t, st, "ha-relay", store.NodeConnectionModeReverse)
	haNode.CoreType = core.CoreTypeHAProxy
	haNode.CoreConfigJSON = `{"sni_routing_mode":"auto","bind_ipv4":true,"bind_ipv6":false}`
	require.NoError(t, st.UpdateNode(ctx, haNode))

	noneNode := createMirrorTestNode(t, st, "none-443", store.NodeConnectionModeReverse)
	noneNode.CoreType = core.CoreTypeNone
	noneNode.CoreConfigJSON = "{}"
	require.NoError(t, st.UpdateNode(ctx, noneNode))

	haAgent := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeHAProxy, Available: true, Version: "2.8.5"}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	noneAgent := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeNone},
			installedCores:      []proto.InstalledCoreInfo{{Type: core.CoreTypeXray, Available: true, Version: "25.3.0"}},
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}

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

	factory := &mirrorTestClientFactory{byNode: map[int64]AgentClient{haNode.ID: syncCli, noneNode.ID: noneAgent}}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:             st,
		Box:               box,
		ClientFactory:     factory,
		HAProxyMirrorPort: 19555,
	})
	require.NoError(t, err)

	var order []string
	acmeHook := &fakeACMEForMirrorModes{
		t: t,
		onIssue: func(_ context.Context, _ certs.IssueRequest) {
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

	haAgent.syncMu.Lock()
	require.NotEmpty(t, haAgent.challengeCalls)
	assert.Equal(t, store.MirrorListenModeHAProxySNI, haAgent.challengeCalls[0].ListenMode)
	assert.Equal(t, 19555, haAgent.challengeCalls[0].HAProxyMirrorPort)
	haAgent.syncMu.Unlock()

	// SwitchNodeCore away from haproxy fails closed while enabled haproxy_sni mirror exists.
	_, err = syncer.SwitchNodeCore(ctx, haNode.ID, core.CoreTypeXray)
	require.ErrorIs(t, err, ErrConfigConflict)

	// SwitchNodeCore from none -> xray fails closed while enabled dedicated_port:443 mirror exists.
	noneCert, noneKey, _, _ := generateSyncTestCertPEM(t, "none443.example.com", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     noneNode.ID,
		Domain:     "none443.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		CertPEM:    noneCert,
		KeyPEM:     noneKey,
	})
	require.NoError(t, err)
	_, err = syncer.SwitchNodeCore(ctx, noneNode.ID, core.CoreTypeXray)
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

func TestSingboxMirrorTCPPortCollisionAndUDPAllowance(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	// sing-box node with TCP VLESS on :8443 and UDP-only Hysteria2 on :443.
	sbNode := &store.Node{
		Name:           "rev-sb-ports",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-rev-sb-ports",
		PublicIPv4:     "192.0.2.91",
		CoreType:       core.CoreTypeSingbox,
		ConfigMode:     core.ConfigModeManaged,
		CoreConfigJSON: `{
			"client_inbounds": [
				{"tag":"hy2-udp","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/certs/node.pem","tls_key_file":"/etc/ssl/private/node.key"},
				{"tag":"vless-tcp","protocol":"vless","port":8443,"transport":"vision","security_mode":"reality","reality_sni":"cdn.example.com","reality_dest":"cdn.example.com:443"}
			]
		}`,
		Enabled: true,
	}
	require.NoError(t, st.CreateNode(ctx, sbNode))

	sbAgent := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeSingbox},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          &mirrorTestClientFactory{byNode: map[int64]AgentClient{sbNode.ID: sbAgent}},
		HasTunnelSession: func(int64) bool { return true },
		ResolveIPs: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("192.0.2.91")}, nil
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// 1. Dedicated mirror on TCP :8443 conflicts with sing-box TCP client inbound "vless-tcp".
	pfConflict, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     sbNode.ID,
		Domain:     "sb-conflict.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 8443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
	})
	require.NoError(t, err)
	assert.False(t, pfConflict.OK)
	assert.True(t, pfConflict.PortConflict)
	assert.NotEmpty(t, pfConflict.Hints)
	assert.Equal(t, "port_conflicts_singbox_client_inbound_port", pfConflict.Hints[0].Code)

	// 2. Dedicated mirror on TCP :443 does NOT collide with UDP-only Hysteria2 on :443.
	pfUDP443, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID:     sbNode.ID,
		Domain:     "sb-udp443.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
	})
	require.NoError(t, err)
	assert.True(t, pfUDP443.OK, "UDP-only Hysteria2 on :443 must not block TCP mirror on :443: %+v", pfUDP443.Errors)
	assert.False(t, pfUDP443.PortConflict)
}
