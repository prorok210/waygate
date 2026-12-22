package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/tunnel"
)

func setupE2EAppWithTunnel(t *testing.T) (*App, *pki.CA, *http.Client, string) {
	t.Helper()

	rootDir := filepath.Join(t.TempDir(), "wgdata")
	pkiDir := filepath.Join(rootDir, "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))

	ca, err := pki.InitCA()
	require.NoError(t, err)
	clientCK, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))
	require.NoError(t, pki.SaveCertKey(filepath.Join(pkiDir, "waygated.crt"), filepath.Join(pkiDir, "waygated.key"), clientCK))

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	tunnelLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = tunnelLn.Addr().String()

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		WithTunnelListener(tunnelLn),
	)
	require.NoError(t, err)

	_, err = app.authMgr.CreateAdmin(context.Background(), "admin", "SuperSecret123!")
	require.NoError(t, err)
	require.NoError(t, app.Start(context.Background()))
	t.Cleanup(func() {
		_ = app.Close(context.Background())
	})

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	hc := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	// Authenticate admin session and extract CSRF token.
	loginBody := `{"username":"admin","password":"SuperSecret123!"}`
	resp, err := hc.Post("http://"+app.AdminAddr()+"/api/v1/auth/login", "application/json", bytes.NewBufferString(loginBody))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var loginResp server.LoginResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&loginResp))
	require.True(t, loginResp.Authenticated)
	require.NotEmpty(t, loginResp.CSRFToken)

	return app, ca, hc, loginResp.CSRFToken
}

func doAdminJSON(t *testing.T, hc *http.Client, csrf, method, url string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, &buf)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-Waygate-CSRF", csrf)
	}
	resp, err := hc.Do(req)
	require.NoError(t, err)
	return resp
}

func TestReverseTunnelEnrollmentMixedClusterAndRPCsE2E(t *testing.T) {
	app, ca, hc, csrf := setupE2EAppWithTunnel(t)
	baseURL := "http://" + app.AdminAddr()

	// 1. Create a one-time join token via Admin API.
	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "rev-edge-01",
		"ttl_minutes": 15,
	})
	defer func() { _ = tokResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, tokResp.StatusCode)

	var createdTok server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tokResp.Body).Decode(&createdTok))
	assert.True(t, createdTok.TunnelEnabled)
	assert.NotEmpty(t, createdTok.Token)
	assert.Len(t, createdTok.CASHA256, 64)
	assert.Contains(t, createdTok.JoinCommand, "install-agent.sh")
	assert.Contains(t, createdTok.JoinCommand, "WAYGATE_JOIN_TOKEN=")
	assert.Contains(t, createdTok.JoinCommand, createdTok.CASHA256)
	assert.NotContains(t, createdTok.JoinCommand, "--token")
	assert.Contains(t, createdTok.ManualJoinCommand, "waygate-agent join")
	assert.Contains(t, createdTok.ManualJoinCommand, "WAYGATE_JOIN_TOKEN=")
	assert.Contains(t, createdTok.ManualJoinCommand, createdTok.CASHA256)
	assert.NotContains(t, createdTok.ManualJoinCommand, "--token")

	// 2. Enroll via CA-SHA256-pinned TLS POST /agent/enroll (local keygen + CSR).
	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        createdTok.Token,
		CASHA256:     createdTok.CASHA256,
		NodeName:     "ignored-since-token-bound",
		AgentVersion: "1.0.0-e2e",
	})
	require.NoError(t, err)
	assert.Equal(t, "rev-edge-01", enrolled.NodeName)
	assert.Positive(t, enrolled.NodeID)
	assert.NotEmpty(t, enrolled.AgentID)

	// 3. Reusing the burned join token MUST fail closed with 401.
	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		Token:      createdTok.Token,
		CASHA256:   createdTok.CASHA256,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")

	// 4. Start a tunnel-only agent (0 open inbound ports) using the enrolled certificate.
	procDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "stat"), []byte("cpu  100 0 100 800 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "meminfo"), []byte("MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("0.10 0.10 0.10 1/50 10\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "uptime"), []byte("3600.00 7200.00\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(procDir, "net"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "net", "dev"), []byte("Inter-| Receive\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n  eth0: 100 1 0 0 0 0 0 0 200 2 0 0 0 0 0 0\n"), 0o600))

	revAgentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "1.0.0-e2e",
		CoreManager:  agent.NewNoneCoreManager(),
		SysMetrics:   agent.NewSysMetricsCollector(agent.SysMetricsConfig{ProcRoot: procDir, DiskPath: procDir}),
	})
	require.NoError(t, err)

	tunnelCli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	revCtx, cancelRev := context.WithCancel(context.Background())
	revDone := make(chan struct{})
	go func() {
		defer close(revDone)
		_ = tunnelCli.Run(revCtx, revAgentSrv.ServeTunnel)
	}()
	defer func() {
		cancelRev()
		<-revDone
	}()

	// Wait until TunnelRegistry reports the reverse node connected.
	require.Eventually(t, func() bool {
		info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
		return ok && info.Connected
	}, 5*time.Second, 25*time.Millisecond)

	// 5. Verify GET /api/v1/nodes/{id}/detail exposes reverse mode + connected tunnel.
	detailResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10)+"/detail", nil)
	defer func() { _ = detailResp.Body.Close() }()
	require.Equal(t, http.StatusOK, detailResp.StatusCode)

	var detail server.NodeDetailDTO
	require.NoError(t, json.NewDecoder(detailResp.Body).Decode(&detail))
	assert.Equal(t, store.NodeConnectionModeReverse, detail.Node.ConnectionMode)
	assert.Equal(t, "none", detail.Node.CoreType)
	require.NotNil(t, detail.Node.Tunnel)
	assert.True(t, detail.Node.Tunnel.Connected)
	assert.Equal(t, tunnel.TransportMTLS, detail.Node.Tunnel.Transport)

	// 6. Execute live RPC (/api/v1/nodes/{id}/hostinfo) over the reverse yamux tunnel.
	hiResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10)+"/hostinfo", nil)
	defer func() { _ = hiResp.Body.Close() }()
	require.Equal(t, http.StatusOK, hiResp.StatusCode)

	var hostInfo server.NodeHostInfoDTO
	require.NoError(t, json.NewDecoder(hiResp.Body).Decode(&hostInfo))
	assert.Equal(t, enrolled.NodeID, hostInfo.NodeID)
	assert.NotEmpty(t, hostInfo.OS)

	// 7. Mixed cluster: start a legacy direct-mode mTLS agent and confirm BOTH direct and reverse work side by side.
	directCK, err := pki.IssueNodeCert(ca, "direct-edge-01", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	directTLS, err := pki.ServerTLSConfig(ca.CertPEM, directCK.CertPEM, directCK.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	directLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	directAgentSrv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:   directLn.Addr().String(),
		Role:         "node",
		AgentVersion: "1.0.0-direct",
		TLSConfig:    directTLS,
		CoreManager:  agent.NewNoneCoreManager(),
		SysMetrics:   agent.NewSysMetricsCollector(agent.SysMetricsConfig{ProcRoot: procDir, DiskPath: procDir}),
	})
	require.NoError(t, err)
	directCtx, cancelDirect := context.WithCancel(context.Background())
	directDone := make(chan struct{})
	go func() {
		defer close(directDone)
		_ = directAgentSrv.Serve(directCtx, directLn)
	}()
	defer func() {
		cancelDirect()
		<-directDone
	}()

	createDirectResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/nodes", map[string]any{
		"name":       "direct-edge-01",
		"agent_addr": directLn.Addr().String(),
		"core_type":  "none",
	})
	defer func() { _ = createDirectResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, createDirectResp.StatusCode)
	var directNode server.NodeDTO
	require.NoError(t, json.NewDecoder(createDirectResp.Body).Decode(&directNode))
	assert.Equal(t, store.NodeConnectionModeDirect, directNode.ConnectionMode)

	hiDirectResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(directNode.ID, 10)+"/hostinfo", nil)
	defer func() { _ = hiDirectResp.Body.Close() }()
	require.Equal(t, http.StatusOK, hiDirectResp.StatusCode)

	// 8. Deleting the reverse node immediately disconnects its active tunnel.
	delResp := doAdminJSON(t, hc, csrf, http.MethodDelete, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10), nil)
	defer func() { _ = delResp.Body.Close() }()
	require.Equal(t, http.StatusOK, delResp.StatusCode)
	_, stillConnected := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
	assert.False(t, stillConnected, "deleting reverse node must immediately close its active tunnel")

	// 9. Revoking an unused join token prevents subsequent enrollment.
	tok2Resp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "rev-revoked",
		"ttl_minutes": 10,
	})
	defer func() { _ = tok2Resp.Body.Close() }()
	require.Equal(t, http.StatusCreated, tok2Resp.StatusCode)
	var tok2 server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tok2Resp.Body).Decode(&tok2))

	revokeResp := doAdminJSON(t, hc, csrf, http.MethodDelete, baseURL+"/api/v1/node-join-tokens/"+strconv.FormatInt(tok2.ID, 10), nil)
	defer func() { _ = revokeResp.Body.Close() }()
	require.Equal(t, http.StatusOK, revokeResp.StatusCode)

	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		Token:      tok2.Token,
		CASHA256:   tok2.CASHA256,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}

func TestReverseTunnelPatchModeTransitionReloadPKIAndEnrollConflict(t *testing.T) {
	app, ca, hc, csrf := setupE2EAppWithTunnel(t)
	baseURL := "http://" + app.AdminAddr()

	// 1. Create two join tokens with the SAME fixed node_name; first enroll succeeds,
	//    second enroll returns 409 conflict without burning the second token.
	tokA := createJoinTokenHelper(t, hc, csrf, baseURL, "dup-rev-node")
	tokB := createJoinTokenHelper(t, hc, csrf, baseURL, "dup-rev-node")

	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		Token:      tokA.Token,
		CASHA256:   tokA.CASHA256,
	})
	require.NoError(t, err)

	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		Token:      tokB.Token,
		CASHA256:   tokB.CASHA256,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "409")

	// Second token must still be active (not burned) so revoking it succeeds with 200.
	revokeB := doAdminJSON(t, hc, csrf, http.MethodDelete, baseURL+"/api/v1/node-join-tokens/"+strconv.FormatInt(tokB.ID, 10), nil)
	defer func() { _ = revokeB.Body.Close() }()
	require.Equal(t, http.StatusOK, revokeB.StatusCode)

	// 2. Connect the reverse agent over mTLS.
	revAgentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "1.0.0-patch",
		CoreManager:  agent.NewNoneCoreManager(),
	})
	require.NoError(t, err)
	tunnelCli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)
	revCtx, cancelRev := context.WithCancel(context.Background())
	revDone := make(chan struct{})
	go func() {
		defer close(revDone)
		_ = tunnelCli.Run(revCtx, revAgentSrv.ServeTunnel)
	}()
	defer func() {
		cancelRev()
		<-revDone
	}()

	require.Eventually(t, func() bool {
		info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
		return ok && info.Connected
	}, 5*time.Second, 25*time.Millisecond)

	// 3. Test waygated ReloadPKI rotates tunnel.crt/tunnel.key and fails closed on corrupt tunnel.crt.
	newTunnelCK, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	tunnelCertPath := filepath.Join(app.cfg.PKIDir, "tunnel.crt")
	tunnelKeyPath := filepath.Join(app.cfg.PKIDir, "tunnel.key")
	require.NoError(t, pki.SaveCertKey(tunnelCertPath, tunnelKeyPath, newTunnelCK))
	require.NoError(t, app.ReloadPKI())

	// Corrupt tunnel.crt -> ReloadPKI must fail closed while existing tunnel remains operational.
	origCertBytes, err := os.ReadFile(tunnelCertPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(tunnelCertPath, []byte("corrupt-pem"), 0o600))
	require.Error(t, app.ReloadPKI())
	require.NoError(t, os.WriteFile(tunnelCertPath, origCertBytes, 0o600))

	// 4. PATCH /api/v1/nodes/{id}: invalid connection_mode -> 400.
	badPatch := doAdminJSON(t, hc, csrf, http.MethodPatch, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10), map[string]any{
		"connection_mode": "bogus",
	})
	defer func() { _ = badPatch.Body.Close() }()
	assert.Equal(t, http.StatusBadRequest, badPatch.StatusCode)

	// 5. PATCH reverse -> direct requires valid agent_addr, persists mode, and immediately closes active tunnel.
	toDirect := doAdminJSON(t, hc, csrf, http.MethodPatch, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10), map[string]any{
		"connection_mode": "direct",
		"agent_addr":      "10.250.0.99:9223",
	})
	defer func() { _ = toDirect.Body.Close() }()
	require.Equal(t, http.StatusOK, toDirect.StatusCode)
	var patched server.NodeDTO
	require.NoError(t, json.NewDecoder(toDirect.Body).Decode(&patched))
	assert.Equal(t, store.NodeConnectionModeDirect, patched.ConnectionMode)
	assert.Equal(t, "10.250.0.99:9223", patched.AgentAddr)

	_, stillConnected := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
	assert.False(t, stillConnected, "switching reverse node to direct must immediately close active tunnel")

	// 6. Creating a direct node without agent_id and trying to PATCH it to reverse MUST fail with 400.
	directResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/nodes", map[string]any{
		"name":       "direct-no-agent-id",
		"agent_addr": "10.250.0.100:9223",
		"core_type":  "none",
	})
	defer func() { _ = directResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, directResp.StatusCode)
	var directNode server.NodeDTO
	require.NoError(t, json.NewDecoder(directResp.Body).Decode(&directNode))

	badSwitch := doAdminJSON(t, hc, csrf, http.MethodPatch, baseURL+"/api/v1/nodes/"+strconv.FormatInt(directNode.ID, 10), map[string]any{
		"connection_mode": "reverse",
	})
	defer func() { _ = badSwitch.Body.Close() }()
	assert.Equal(t, http.StatusBadRequest, badSwitch.StatusCode)

	// 7. Directly creating a reverse-mode node via POST /api/v1/nodes without enrollment MUST fail with 400.
	badCreateRev := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/nodes", map[string]any{
		"name":            "orphan-reverse-node",
		"connection_mode": "reverse",
		"core_type":       "none",
	})
	defer func() { _ = badCreateRev.Body.Close() }()
	assert.Equal(t, http.StatusBadRequest, badCreateRev.StatusCode)
}

func createJoinTokenHelper(t *testing.T, hc *http.Client, csrf, baseURL, nodeName string) server.CreateNodeJoinTokenResponse {
	t.Helper()
	resp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   nodeName,
		"ttl_minutes": 15,
	})
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var out server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func TestReverseTunnelEnrollmentAppliesPresetsAndHostIPDetectionE2E(t *testing.T) {
	app, _, hc, csrf := setupE2EAppWithTunnel(t)
	baseURL := "http://" + app.AdminAddr()

	stepUpResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/auth/step-up", map[string]string{
		"password": "SuperSecret123!",
	})
	defer func() { _ = stepUpResp.Body.Close() }()
	require.Equal(t, http.StatusOK, stepUpResp.StatusCode)

	// 1. Create Cloudflare DNS provider.
	dnsResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/providers", map[string]any{
		"name":   "e2e-cloudflare",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": "e2e-cf-placeholder-token", "zone_id": "zone-e2e-1"},
	})
	defer func() { _ = dnsResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, dnsResp.StatusCode)
	var dnsProv server.ProviderDTO
	require.NoError(t, json.NewDecoder(dnsResp.Body).Decode(&dnsProv))

	// 2. Join token WITH preset IPs + DNS binding: preserves preset IPs while surfacing detected-IP drift.
	presetPayload := map[string]any{
		"node_name":         "rev-preset-01",
		"ttl_minutes":       15,
		"host_label_base":   "Helsinki",
		"public_domain":     "hel1.example.com",
		"public_ipv4":       "198.51.100.77",
		"public_ipv6":       "2001:db8::77",
		"enabled":           false,
		"dns_provider_id":   dnsProv.ID,
		"dns_provider_meta": map[string]string{"zone_id": "zone-e2e-1", "record_name": "hel1.example.com", "proxied": "true"},
	}
	tok1Resp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", presetPayload)
	defer func() { _ = tok1Resp.Body.Close() }()
	require.Equal(t, http.StatusCreated, tok1Resp.StatusCode)
	var tok1 server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tok1Resp.Body).Decode(&tok1))

	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        tok1.Token,
		CASHA256:     tok1.CASHA256,
		AgentVersion: "1.2.0-e2e",
		DetectedIPv4: "203.0.113.77",
		DetectedIPv6: "2001:db8::77",
	})
	require.NoError(t, err)

	detailResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10)+"/detail", nil)
	defer func() { _ = detailResp.Body.Close() }()
	require.Equal(t, http.StatusOK, detailResp.StatusCode)
	var detail server.NodeDetailDTO
	require.NoError(t, json.NewDecoder(detailResp.Body).Decode(&detail))
	assert.Equal(t, "rev-preset-01", detail.Node.Name)
	assert.Equal(t, "Helsinki", detail.Node.HostLabelBase)
	assert.Equal(t, "hel1.example.com", detail.Node.PublicDomain)
	assert.Equal(t, "198.51.100.77", detail.Node.PublicIPv4)
	assert.Equal(t, "2001:db8::77", detail.Node.PublicIPv6)
	assert.Equal(t, "203.0.113.77", detail.Node.DetectedIPv4)
	assert.Equal(t, "2001:db8::77", detail.Node.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, detail.Node.DetectedIPSource)
	assert.NotNil(t, detail.Node.DetectedIPAt)
	assert.True(t, detail.Node.IPv4Drift)
	assert.False(t, detail.Node.IPv6Drift)
	assert.False(t, detail.Node.Enabled)
	require.NotNil(t, detail.Node.DNSProviderID)
	assert.Equal(t, dnsProv.ID, *detail.Node.DNSProviderID)
	assert.Equal(t, map[string]string{"zone_id": "zone-e2e-1", "record_name": "hel1.example.com", "proxied": "true"}, detail.Node.DNSProviderMeta)

	// 3. Join token WITHOUT preset IPs: auto-fills public_ipv4 & public_ipv6 from agent detected public IPs.
	tokAuto := createJoinTokenHelper(t, hc, csrf, baseURL, "rev-autofill-01")
	enrolledAuto, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        tokAuto.Token,
		CASHA256:     tokAuto.CASHA256,
		AgentVersion: "1.2.0-e2e",
		DetectedIPv4: "198.51.100.88",
		DetectedIPv6: "2001:db8::88",
	})
	require.NoError(t, err)

	autoDetailResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolledAuto.NodeID, 10)+"/detail", nil)
	defer func() { _ = autoDetailResp.Body.Close() }()
	require.Equal(t, http.StatusOK, autoDetailResp.StatusCode)
	var autoDetail server.NodeDetailDTO
	require.NoError(t, json.NewDecoder(autoDetailResp.Body).Decode(&autoDetail))
	assert.Equal(t, "198.51.100.88", autoDetail.Node.PublicIPv4)
	assert.Equal(t, "2001:db8::88", autoDetail.Node.PublicIPv6)
	assert.Equal(t, "198.51.100.88", autoDetail.Node.DetectedIPv4)
	assert.Equal(t, "2001:db8::88", autoDetail.Node.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, autoDetail.Node.DetectedIPSource)
	assert.False(t, autoDetail.Node.IPv4Drift)
	assert.False(t, autoDetail.Node.IPv6Drift)

	// 4. Private / ULA / loopback detected IPs (and loopback peer 127.0.0.1) are NEVER recorded as public.
	tokPriv := createJoinTokenHelper(t, hc, csrf, baseURL, "rev-private-01")
	enrolledPriv, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        tokPriv.Token,
		CASHA256:     tokPriv.CASHA256,
		DetectedIPv4: "10.0.0.15",
		DetectedIPv6: "fd00:db8::15",
	})
	require.NoError(t, err)

	privDetailResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolledPriv.NodeID, 10)+"/detail", nil)
	defer func() { _ = privDetailResp.Body.Close() }()
	require.Equal(t, http.StatusOK, privDetailResp.StatusCode)
	var privDetail server.NodeDetailDTO
	require.NoError(t, json.NewDecoder(privDetailResp.Body).Decode(&privDetail))
	assert.Empty(t, privDetail.Node.PublicIPv4)
	assert.Empty(t, privDetail.Node.PublicIPv6)
	assert.Empty(t, privDetail.Node.DetectedIPv4)
	assert.Empty(t, privDetail.Node.DetectedIPv6)
	assert.Empty(t, privDetail.Node.DetectedIPSource)
	assert.Nil(t, privDetail.Node.DetectedIPAt)
}

func TestReverseTunnelDisabledNodeRejectedAndAgentVersionValidated(t *testing.T) {
	app, _, hc, csrf := setupE2EAppWithTunnel(t)
	baseURL := "http://" + app.AdminAddr()

	// 1. Create a join token and verify malformed agent_version is rejected fail-closed (400).
	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "rev-disable-01",
		"ttl_minutes": 15,
	})
	defer func() { _ = tokResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, tokResp.StatusCode)
	var createdTok server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tokResp.Body).Decode(&createdTok))

	_, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        createdTok.Token,
		CASHA256:     createdTok.CASHA256,
		AgentVersion: "1.0.0\r\ninjected",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "400")

	// Valid enrollment succeeds with the still-unburned token.
	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        createdTok.Token,
		CASHA256:     createdTok.CASHA256,
		AgentVersion: "0.11.0-sec09",
	})
	require.NoError(t, err)

	// 2. Connect reverse tunnel for the enabled node.
	agentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "0.11.0-sec09",
		CoreManager:  agent.NewNoneCoreManager(),
	})
	require.NoError(t, err)

	tClient, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	clientCtx, clientCancel := context.WithCancel(context.Background())
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		_ = tClient.Run(clientCtx, agentSrv.ServeTunnel)
	}()
	t.Cleanup(func() {
		clientCancel()
		<-clientDone
	})

	isConnected := func() bool {
		info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
		return ok && info.Connected
	}

	require.Eventually(t, isConnected, 5*time.Second, 25*time.Millisecond, "reverse tunnel should connect while node is enabled")

	// 3. Disabling the node via PATCH /api/v1/nodes/{id} must immediately disconnect its tunnel
	// and prevent subsequent reconnects while disabled.
	patchResp := doAdminJSON(t, hc, csrf, http.MethodPatch, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10), map[string]any{
		"enabled": false,
	})
	defer func() { _ = patchResp.Body.Close() }()
	require.Equal(t, http.StatusOK, patchResp.StatusCode)

	require.Eventually(t, func() bool {
		return !isConnected()
	}, 5*time.Second, 25*time.Millisecond, "active reverse tunnel must disconnect when node is disabled")

	// Even after reconnect backoff attempts, disabled node must remain disconnected.
	time.Sleep(250 * time.Millisecond)
	assert.False(t, isConnected(), "disabled node must not be able to re-establish reverse tunnel")
}

func TestOnTunnelChangePreservesHostInterfaceDetectedIPs(t *testing.T) {
	app, _, _, _ := setupE2EAppWithTunnel(t)
	ctx := context.Background()

	node := &store.Node{
		Name:           "rev-host-ip-guard",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-host-ip-guard",
		CoreType:       "none",
		PublicIPv4:     "198.51.100.40",
		Enabled:        true,
	}
	require.NoError(t, app.store.CreateNode(ctx, node))

	detectedAt := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	require.NoError(t, app.store.RecordNodeDetectedIPs(
		ctx,
		node.ID,
		"198.51.100.40",
		"",
		store.NodeDetectedIPSourceHostInterface,
		detectedAt,
	))

	require.NotEmpty(t, app.subProviders)
	sp := app.subProviders[0]

	// Tunnel reconnect from a different public IPv4 peer must NOT overwrite host_interface IPv4 or source,
	// and must NOT spuriously invalidate the SubProvider topology cache.
	revBeforeIPv4 := sp.TopologyCacheRevision()
	app.handleTunnelSessionChange(node.ID, true, tunnel.SessionInfo{
		NodeID:     node.ID,
		Connected:  true,
		RemoteAddr: "203.0.113.99:54321",
	})

	got, err := app.store.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "198.51.100.40", got.DetectedIPv4)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	require.NotNil(t, got.DetectedIPAt)
	assert.True(t, got.DetectedIPAt.Equal(detectedAt))
	assert.Equal(t, revBeforeIPv4, sp.TopologyCacheRevision(), "non-auto-fill reconnect must not spuriously invalidate SubProvider cache")

	// Tunnel reconnect over IPv6 fills the empty detected_ipv6 + public_ipv6 while keeping host_interface source & IPv4,
	// AND invalidates the SubProvider topology cache so subscriptions pick up the new IPv6 immediately.
	revBeforeIPv6 := sp.TopologyCacheRevision()
	app.handleTunnelSessionChange(node.ID, true, tunnel.SessionInfo{
		NodeID:     node.ID,
		Connected:  true,
		RemoteAddr: "[2001:db8::99]:54321",
	})

	got, err = app.store.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "198.51.100.40", got.DetectedIPv4)
	assert.Equal(t, "2001:db8::99", got.DetectedIPv6)
	assert.Equal(t, "2001:db8::99", got.PublicIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	assert.Greater(t, sp.TopologyCacheRevision(), revBeforeIPv6, "tunnel-peer auto-IP fill must invalidate SubProvider cache")
}

func TestReverseTunnelOfflineNodePKIRevokeUsesPersistedSerialE2E(t *testing.T) {
	app, _, hc, csrf := setupE2EAppWithTunnel(t)
	baseURL := "http://" + app.AdminAddr()

	// Step-up is required for PKI revocation.
	stepUpResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/auth/step-up", map[string]string{
		"password": "SuperSecret123!",
	})
	defer func() { _ = stepUpResp.Body.Close() }()
	require.Equal(t, http.StatusOK, stepUpResp.StatusCode)

	// 1. Enroll a reverse node without connecting its reverse tunnel (simulates offline node).
	tok := createJoinTokenHelper(t, hc, csrf, baseURL, "rev-offline-revoke-01")
	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        tok.Token,
		CASHA256:     tok.CASHA256,
		AgentVersion: "1.2.0-e2e",
	})
	require.NoError(t, err)
	require.Positive(t, enrolled.NodeID)

	// 2. Detail API must surface the persisted certificate serial & expiry while offline.
	detailResp := doAdminJSON(t, hc, csrf, http.MethodGet, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10)+"/detail", nil)
	defer func() { _ = detailResp.Body.Close() }()
	require.Equal(t, http.StatusOK, detailResp.StatusCode)
	var detail server.NodeDetailDTO
	require.NoError(t, json.NewDecoder(detailResp.Body).Decode(&detail))
	require.NotEmpty(t, detail.Node.LastCertSerialHex)
	require.NotNil(t, detail.Node.LastCertExpiresAt)
	require.NotNil(t, detail.MTLSCert)
	assert.Equal(t, detail.Node.LastCertSerialHex, detail.MTLSCert.Serial)

	// 3. Revoke with empty body while reverse node is offline — must resolve persisted serial cleanly.
	revokeResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/nodes/"+strconv.FormatInt(enrolled.NodeID, 10)+"/pki/revoke", map[string]any{
		"reason": "compromised_offline_test",
	})
	defer func() { _ = revokeResp.Body.Close() }()
	require.Equal(t, http.StatusOK, revokeResp.StatusCode)
	var revoked server.RevokeNodePKIResponse
	require.NoError(t, json.NewDecoder(revokeResp.Body).Decode(&revoked))
	assert.Equal(t, detail.Node.LastCertSerialHex, revoked.SerialHex)
	assert.Equal(t, 0, revoked.SessionsClosed)

	// 4. Attempting to connect the reverse tunnel later with the revoked certificate must be rejected.
	agentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "1.2.0-e2e",
		CoreManager:  agent.NewNoneCoreManager(),
	})
	require.NoError(t, err)
	tClient, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	clientCtx, clientCancel := context.WithCancel(context.Background())
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		_ = tClient.Run(clientCtx, agentSrv.ServeTunnel)
	}()
	t.Cleanup(func() {
		clientCancel()
		<-clientDone
	})

	time.Sleep(300 * time.Millisecond)
	info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
	assert.False(t, ok && info.Connected, "revoked offline node cert must be rejected when attempting to connect later")
}
