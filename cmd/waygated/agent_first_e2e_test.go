package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

type e2eMultiCoreXrayRunner struct {
	mu      sync.Mutex
	running bool
	version string
	stopErr error
}

func (r *e2eMultiCoreXrayRunner) TestConfig(context.Context, string) error { return nil }
func (r *e2eMultiCoreXrayRunner) Restart(context.Context) error {
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	return nil
}
func (r *e2eMultiCoreXrayRunner) Stop(context.Context) error {
	r.mu.Lock()
	r.running = false
	err := r.stopErr
	r.mu.Unlock()
	return err
}
func (r *e2eMultiCoreXrayRunner) IsRunning(context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}
func (r *e2eMultiCoreXrayRunner) Version(context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

type e2eMultiCoreHAProxyRunner struct {
	mu      sync.Mutex
	running bool
	version string
	stopErr error
}

func (r *e2eMultiCoreHAProxyRunner) TestConfig(context.Context, string) error { return nil }
func (r *e2eMultiCoreHAProxyRunner) Reload(context.Context) error {
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	return nil
}
func (r *e2eMultiCoreHAProxyRunner) Restart(context.Context) error {
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	return nil
}
func (r *e2eMultiCoreHAProxyRunner) Stop(context.Context) error {
	r.mu.Lock()
	r.running = false
	err := r.stopErr
	r.mu.Unlock()
	return err
}
func (r *e2eMultiCoreHAProxyRunner) IsRunning(context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}
func (r *e2eMultiCoreHAProxyRunner) Version(context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

type stubAgentHostInfo struct {
	resp proto.HostInfoResponse
}

func (s stubAgentHostInfo) Collect(context.Context) (proto.HostInfoResponse, error) {
	return s.resp, nil
}

type recordingIPProber struct {
	mu      sync.Mutex
	targets []ipmgmt.ProbeTarget
}

func (p *recordingIPProber) Probe(_ context.Context, target ipmgmt.ProbeTarget) ipmgmt.CheckResult {
	p.mu.Lock()
	p.targets = append(p.targets, target)
	p.mu.Unlock()
	return ipmgmt.CheckResult{
		NodeID: target.NodeID,
		IP:     target.IP,
		Family: target.Family,
		Port:   target.Port,
		OK:     true,
		Detail: "ok",
	}
}

type liveAgentFirstHarness struct {
	st         *store.Store
	srv        *server.Server
	syncer     *clustersync.ClusterSyncer
	collector  *metrics.Collector
	alertEng   *metrics.AlertEngine
	ctrl       *agent.CoreController
	agentAddr  string
	cookie     *http.Cookie
	csrfToken  string
	xrayRunner *e2eMultiCoreXrayRunner
	haRunner   *e2eMultiCoreHAProxyRunner
}

func setupLiveAgentFirstHarness(t *testing.T) *liveAgentFirstHarness {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	// 1. Initialize real mTLS PKI (CA + waygated client + node server cert for 127.0.0.1).
	pkiDir := filepath.Join(tmp, "pki")
	require.NoError(t, os.MkdirAll(pkiDir, 0o700))
	caBundle, err := pki.InitCA(pki.WithCommonName("waygate-agent-first-e2e-ca"))
	require.NoError(t, err)
	caPath := filepath.Join(pkiDir, "ca.crt")
	require.NoError(t, os.WriteFile(caPath, caBundle.CertPEM, 0o600))

	clientBundle, err := pki.IssueClientCert(caBundle, pki.WithCommonName("waygated-control-plane"))
	require.NoError(t, err)
	nodeBundle, err := pki.IssueNodeCert(caBundle, "node-agent-first", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)

	// 2. Start real agent.Server with CoreController in core_type="none" mode.
	agentDir := filepath.Join(tmp, "agent")
	require.NoError(t, os.MkdirAll(agentDir, 0o700))
	xrayRunner := &e2eMultiCoreXrayRunner{version: "25.5.1"}
	haRunner := &e2eMultiCoreHAProxyRunner{version: "3.0.9"}

	ctrl, err := agent.NewCoreController(agent.CoreControllerConfig{
		InitialCoreType:            proto.CoreTypeNone,
		StatePath:                  filepath.Join(agentDir, "core-state.json"),
		XrayRunner:                 xrayRunner,
		XrayConfigPath:             filepath.Join(agentDir, "xray.json"),
		XrayLastGoodPath:           filepath.Join(agentDir, "xray.lastgood.json"),
		XrayTempBaseDir:            agentDir,
		XrayReadinessCheck:         func(context.Context) error { return nil },
		XrayHealthCheckAttempts:    1,
		XrayHealthCheckInterval:    time.Millisecond,
		HAProxyRunner:              haRunner,
		HAProxyConfigPath:          filepath.Join(agentDir, "haproxy.cfg"),
		HAProxyLastGoodPath:        filepath.Join(agentDir, "haproxy.lastgood.cfg"),
		HAProxyTempBaseDir:         agentDir,
		HAProxyHealthCheckAttempts: 1,
		HAProxyHealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	serverTLS, err := pki.ServerTLSConfig(caBundle.CertPEM, nodeBundle.CertPEM, nodeBundle.KeyPEM, "waygated-control-plane")
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	procRoot := filepath.Join(tmp, "proc")
	require.NoError(t, os.MkdirAll(filepath.Join(procRoot, "net"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "stat"), []byte("cpu  100 0 50 850 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte("MemTotal:        4194304 kB\nMemFree:         2097152 kB\nMemAvailable:    3145728 kB\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "net", "dev"), []byte("Inter-|   Receive                                                |  Transmit\n face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n  eth0: 1048576 1000 0 0 0 0 0 0 524288 800 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "loadavg"), []byte("0.15 0.10 0.05 1/120 42\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "uptime"), []byte("86400.00 172000.00\n"), 0o600))

	agentSrv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:   ln.Addr().String(),
		Role:         "node",
		AgentVersion: "0.9.9-e2e",
		TLSConfig:    serverTLS,
		CoreManager:  ctrl,
		SysMetrics: agent.NewSysMetricsCollector(agent.SysMetricsConfig{
			ProcRoot: procRoot,
			DiskStatFunc: func(string) (uint64, uint64, error) {
				return 10 * 1024 * 1024 * 1024, 50 * 1024 * 1024 * 1024, nil
			},
		}),
		HostInfo: stubAgentHostInfo{
			resp: proto.HostInfoResponse{
				Timestamp: time.Now().UTC().Unix(),
				Hostname:  "af-node.example.com",
				OS:        "linux",
				Distro:    "Ubuntu 24.04",
				Arch:      "amd64",
				Interfaces: []proto.HostInterfaceInfo{
					{Name: "eth0", State: "up", IPv4: []string{"198.51.100.70/24"}, IPv6: []string{"2001:db8::70/64"}},
					{Name: "wg0", State: "up", IPv4: []string{"10.250.0.70/24"}},
				},
			},
		},
	})
	require.NoError(t, err)

	agentCtx, cancelAgent := context.WithCancel(context.Background())
	agentDone := make(chan struct{})
	var serveErr error
	go func() {
		defer close(agentDone)
		serveErr = agentSrv.Serve(agentCtx, ln)
	}()
	t.Cleanup(func() {
		cancelAgent()
		<-agentDone
		assert.NoError(t, serveErr)
	})

	// 3. Wire SQLite store, crypto.Box, real mTLS ClusterSyncer, Metrics Collector + AlertEngine, and Admin Server.
	dbDir := filepath.Join(tmp, "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	st, err := store.Open(filepath.Join(dbDir, "waygate.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 11)
	}
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	mtlsFactory, err := clustersync.NewMTLSClientFactory(caBundle.CertPEM, clientBundle.CertPEM, clientBundle.KeyPEM, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(mtlsFactory.Close)

	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: mtlsFactory,
		AgentTimeout:  5 * time.Second,
	})
	require.NoError(t, err)

	metricsAdapter := &metricsStoreAdapter{store: st}
	alertEng, err := metrics.NewAlertEngine(metricsAdapter, nil)
	require.NoError(t, err)
	collector, err := metrics.NewCollector(metrics.CollectorConfig{
		PollInterval: 10 * time.Second,
		NodeTimeout:  5 * time.Second,
	}, syncer, metricsAdapter, syncer, alertEng)
	require.NoError(t, err)

	authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
	require.NoError(t, err)
	passHash, err := auth.HashPassword("StrongE2EPass!123")
	require.NoError(t, err)
	require.NoError(t, st.CreateAdmin(ctx, &store.Admin{Username: "admin", PasswordHash: passHash}))

	srv, err := server.New(server.Config{
		Store:         st,
		Auth:          authMgr,
		Cipher:        box,
		SecureCookies: auth.SecureCookiesNever,
		Nodes:         &nodeControllerAdapter{syncer: syncer},
	})
	require.NoError(t, err)
	t.Cleanup(srv.Close)

	h := &liveAgentFirstHarness{
		st:         st,
		srv:        srv,
		syncer:     syncer,
		collector:  collector,
		alertEng:   alertEng,
		ctrl:       ctrl,
		agentAddr:  ln.Addr().String(),
		xrayRunner: xrayRunner,
		haRunner:   haRunner,
	}
	h.login(t)
	return h
}

func (h *liveAgentFirstHarness) login(t *testing.T) {
	t.Helper()
	rec := h.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": "StrongE2EPass!123",
	}, false)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			h.cookie = c
			break
		}
	}
	require.NotNil(t, h.cookie)
	var loginResp server.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &loginResp))
	require.NotEmpty(t, loginResp.CSRFToken)
	h.csrfToken = loginResp.CSRFToken
}

func (h *liveAgentFirstHarness) doJSON(t *testing.T, method, path string, body any, authenticated bool) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, &buf)
	req.Host = "127.0.0.1:8080"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authenticated {
		req.AddCookie(h.cookie)
		if auth.IsUnsafeMethod(method) {
			req.Header.Set("Origin", "http://127.0.0.1:8080")
			req.Header.Set(auth.CSRFHeaderName, h.csrfToken)
		}
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	return rec
}

func TestAgentFirstLiveMTLSE2EProbeMetricsAndCoreSwitchCycle(t *testing.T) {
	ctx := context.Background()
	h := setupLiveAgentFirstHarness(t)

	// 1. Pre-add ProbeAgent over live TLS 1.3 mTLS without creating any DB rows.
	probeRec := h.doJSON(t, http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{
		"agent_addr": h.agentAddr,
	}, true)
	require.Equal(t, http.StatusOK, probeRec.Code, probeRec.Body.String())
	var probeResp clustersync.AgentProbeResult
	require.NoError(t, json.Unmarshal(probeRec.Body.Bytes(), &probeResp))
	assert.True(t, probeResp.Reachable)
	assert.Equal(t, "0.9.9-e2e", probeResp.AgentVersion)
	assert.Equal(t, core.CoreTypeNone, probeResp.CoreType)
	assert.False(t, probeResp.CoreConfigured)
	assert.False(t, probeResp.CoreRunning)
	assert.Equal(t, "af-node.example.com", probeResp.Hostname)
	assert.Equal(t, "198.51.100.70", probeResp.DetectedIPv4)
	assert.Equal(t, "2001:db8::70", probeResp.DetectedIPv6)
	assert.Equal(t, "10.250.0.70", probeResp.DetectedWGIP)

	nodesBefore, err := h.st.ListNodes(ctx, store.NodeFilter{})
	require.NoError(t, err)
	assert.Empty(t, nodesBefore)

	// 2. Register node with core_type="none" (agent-first, no REALITY keys).
	createRec := h.doJSON(t, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "af-live-1",
		"agent_addr":  h.agentAddr,
		"core_type":   "none",
		"public_ipv4": probeResp.DetectedIPv4,
		"public_ipv6": probeResp.DetectedIPv6,
		"wg_ip":       probeResp.DetectedWGIP,
	}, true)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created server.NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.Equal(t, core.CoreTypeNone, created.CoreType)
	assert.False(t, created.CoreConfigured)
	nodePath := "/api/v1/nodes/" + strconv.FormatInt(created.ID, 10)

	// 3. Collect metrics & evaluate built-in alerts (including xray_down): node online, ZERO xray_down alerts!
	snapshots, err := h.collector.CollectOnce(ctx)
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.True(t, snapshots[0].Reachable)
	assert.True(t, snapshots[0].CoreUnconfigured)
	assert.False(t, snapshots[0].CoreRunning)
	assert.Equal(t, "0.9.9-e2e", snapshots[0].AgentVersion)

	firing, err := h.st.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 100)
	require.NoError(t, err)
	for _, ev := range firing {
		assert.NotContains(t, ev.RuleName, "Xray", "xray_down must not fire on core_type=none node")
	}

	// 4. IP monitor skips public :443 probes for core_type="none" nodes.
	ipProber := &recordingIPProber{}
	ipMon, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{Prober: ipProber})
	require.NoError(t, err)
	storedNode, err := h.st.GetNodeByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "0.9.9-e2e", storedNode.AgentVersion)
	_, err = ipMon.CheckNode(ctx, toMonitoredNodeWithChains(*storedNode, nil, true))
	require.NoError(t, err)
	assert.Empty(t, ipProber.targets)

	// 5. GET /config returns 200 in_sync:true; /sync and /restart return 409 core_not_configured.
	cfgRec := h.doJSON(t, http.MethodGet, nodePath+"/config", nil, true)
	require.Equal(t, http.StatusOK, cfgRec.Code)
	assert.Contains(t, cfgRec.Body.String(), `"in_sync":true`)

	syncRec := h.doJSON(t, http.MethodPost, nodePath+"/sync", nil, true)
	require.Equal(t, http.StatusConflict, syncRec.Code)
	assert.Contains(t, syncRec.Body.String(), "core_not_configured")

	restartRec := h.doJSON(t, http.MethodPost, nodePath+"/restart", nil, true)
	require.Equal(t, http.StatusConflict, restartRec.Code)
	assert.Contains(t, restartRec.Body.String(), "core_not_configured")

	// 6. Live mTLS core switch cycle: none -> xray -> haproxy -> none!
	swXray := h.doJSON(t, http.MethodPost, nodePath+"/core/switch", map[string]any{"core_type": "xray"}, true)
	require.Equal(t, http.StatusOK, swXray.Code, swXray.Body.String())
	var swXrayResp server.NodeCoreSwitchResponse
	require.NoError(t, json.Unmarshal(swXray.Body.Bytes(), &swXrayResp))
	assert.Equal(t, core.CoreTypeNone, swXrayResp.PreviousCoreType)
	assert.Equal(t, core.CoreTypeXray, swXrayResp.CoreType)
	assert.True(t, swXrayResp.Active)
	assert.Equal(t, proto.CoreTypeXray, h.ctrl.CoreType())
	assert.True(t, swXrayResp.Node.CoreConfigured)
	assert.False(t, swXrayResp.Node.CoreRunning, "stopped xray service must not be persisted as core_running=true")

	// 7. Chain conflict blocks xray -> none and xray -> haproxy fail-closed BEFORE contacting agent!
	chain := &store.Chain{
		Name:       "live-direct",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &created.ID, TransitFamily: xray.TransitFamilyIPv4},
		},
	}
	require.NoError(t, h.st.CreateChain(ctx, chain))
	conflictNone := h.doJSON(t, http.MethodPost, nodePath+"/core/switch", map[string]any{"core_type": "none"}, true)
	require.Equal(t, http.StatusConflict, conflictNone.Code)
	assert.Equal(t, proto.CoreTypeXray, h.ctrl.CoreType(), "agent core must remain xray on conflict")
	require.NoError(t, h.st.DeleteChain(ctx, chain.ID))

	// 8. Switch xray -> haproxy -> none over live mTLS.
	swHA := h.doJSON(t, http.MethodPost, nodePath+"/core/switch", map[string]any{"core_type": "haproxy"}, true)
	require.Equal(t, http.StatusOK, swHA.Code, swHA.Body.String())
	assert.Equal(t, proto.CoreTypeHAProxy, h.ctrl.CoreType())

	swNone := h.doJSON(t, http.MethodPost, nodePath+"/core/switch", map[string]any{"core_type": "none"}, true)
	require.Equal(t, http.StatusOK, swNone.Code, swNone.Body.String())
	var swNoneResp server.NodeCoreSwitchResponse
	require.NoError(t, json.Unmarshal(swNone.Body.Bytes(), &swNoneResp))
	assert.Equal(t, core.CoreTypeHAProxy, swNoneResp.PreviousCoreType)
	assert.Equal(t, core.CoreTypeNone, swNoneResp.CoreType)
	assert.True(t, swNoneResp.Active)
	assert.False(t, swNoneResp.Node.CoreConfigured)
	assert.False(t, swNoneResp.Node.CoreRunning)
	assert.Equal(t, proto.CoreTypeNone, h.ctrl.CoreType())
}
