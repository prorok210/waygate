package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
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
	"github.com/prorok210/waygate/internal/xray"
)

func generateE2EMirrorCert(t *testing.T, dnsName string) (string, string, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})),
		pool
}

func reserveE2EPort(t *testing.T) int {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	port := addr.Port
	require.NoError(t, ln.Close())
	return port
}

func TestManagedMirrorsEndToEndSubscriptionDeliveryFailoverAndIsolation(t *testing.T) {
	rootDir := filepath.Join(t.TempDir(), "wgdata")
	pkiDir := filepath.Join(rootDir, "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))

	ca, err := pki.InitCA()
	require.NoError(t, err)
	clientCK, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))
	require.NoError(t, pki.SaveCertKey(filepath.Join(pkiDir, "waygated.crt"), filepath.Join(pkiDir, "waygated.key"), clientCK))

	var lc net.ListenConfig
	adminLn, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	tunnelLn, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	var blockHealthProbe atomic.Bool
	probeDialFn := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if blockHealthProbe.Load() {
			return nil, errors.New("simulated public probe failure")
		}
		_, port, serr := net.SplitHostPort(addr)
		if serr != nil {
			port = "443"
		}
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
	}

	cfg := config.Default()
	cfg.DataDir = rootDir
	cfg.DBPath = filepath.Join(rootDir, "waygate.db")
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = tunnelLn.Addr().String()
	cfg.SubBaseURL = "https://primary.example.com"
	cfg.SubMirrorURLs = []string{"https://manual-cdn.example.com"}

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		WithTunnelListener(tunnelLn),
		WithMirrorHealthTestOptions(true, 120*time.Millisecond, probeDialFn),
	)
	require.NoError(t, err)
	_, err = app.authMgr.CreateAdmin(context.Background(), "admin", "SuperSecret123!")
	require.NoError(t, err)
	require.NoError(t, app.Start(context.Background()))
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	hc := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	baseURL := "http://" + app.AdminAddr()

	loginResp := doAdminJSON(t, hc, "", http.MethodPost, baseURL+"/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "SuperSecret123!",
	})
	defer func() { _ = loginResp.Body.Close() }()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)
	var loginPayload server.LoginResponse
	require.NoError(t, json.NewDecoder(loginResp.Body).Decode(&loginPayload))
	csrf := loginPayload.CSRFToken

	// Create join token and enroll reverse-mode node.
	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "mirror-edge-1",
		"ttl_minutes": 15,
	})
	defer func() { _ = tokResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, tokResp.StatusCode)
	var createdTok server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tokResp.Body).Decode(&createdTok))

	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "tls://" + app.TunnelAddr(),
		Token:        createdTok.Token,
		CASHA256:     createdTok.CASHA256,
		AgentVersion: "1.0.0-mirror-e2e",
	})
	require.NoError(t, err)

	// Start reverse agent with real MirrorServer connected via tunnelClient.DialSubProxy.
	bridge := &agentMirrorDialBridge{}
	mirrorStateDir := filepath.Join(t.TempDir(), "mirrors")
	agentMirrorSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir:     mirrorStateDir,
		ListenHost:   "127.0.0.1",
		DialSubProxy: bridge.dial,
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		agentMirrorSrv.Close(ctx)
	})

	procDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "stat"), []byte("cpu  10 0 10 80 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "meminfo"), []byte("MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("0.10 0.10 0.10 1/50 10\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "uptime"), []byte("100.00 200.00\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(procDir, "net"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "net", "dev"), []byte("Inter-| Receive\n face |bytes packets\n  eth0: 1 1\n"), 0o600))

	revAgentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "1.0.0-mirror-e2e",
		CoreManager:  agent.NewNoneCoreManager(),
		SysMetrics:   agent.NewSysMetricsCollector(agent.SysMetricsConfig{ProcRoot: procDir, DiskPath: procDir}),
		MirrorServer: agentMirrorSrv,
	})
	require.NoError(t, err)

	tunnelCli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
		OnConnected:       func(string) { agentMirrorSrv.CloseUpstreamIdleConnections() },
		OnDisconnected:    func(error) { agentMirrorSrv.CloseUpstreamIdleConnections() },
	})
	require.NoError(t, err)
	bridge.set(tunnelCli)

	revCtx, cancelRev := context.WithCancel(context.Background())
	revDone := make(chan struct{})
	go func() {
		defer close(revDone)
		_ = tunnelCli.Run(revCtx, revAgentSrv.ServeTunnel)
	}()
	t.Cleanup(func() {
		cancelRev()
		<-revDone
	})

	require.Eventually(t, func() bool {
		info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
		return ok && info.Connected
	}, 5*time.Second, 20*time.Millisecond)

	// Seed an active chain/entry node & subscription so rendered sub formats contain concrete config payloads.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entryNode := &store.Node{
		Name: "entry-xray", AgentAddr: "10.250.0.99:9223", PublicIPv4: "198.51.100.99",
		CoreType: "xray", ConfigMode: "managed", CoreConfigJSON: "{}", Enabled: true,
		RealityMode: "self_steal", RealitySNI: "www.example.com", RealityDest: "www.example.com:443",
		CoverTLSPort: 443, DirectPort: 8443, TransitPort: 9443, ClientTransport: "vision", TransitTransport: "vision",
		RealityPrivateKeyEnc: "enc", RealityPublicKey: kp.PublicKey, RealityShortID: "01234567", HostLabelBase: "entry1",
	}
	require.NoError(t, app.store.CreateNode(context.Background(), entryNode))
	chain := &store.Chain{
		Name: "c-e2e", Label: "E2E", EntryPort: 8443, EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: "ipv4"}},
	}
	require.NoError(t, app.store.CreateChain(context.Background(), chain))
	usr := &store.User{Username: "mirroruser", Status: "active"}
	require.NoError(t, app.store.CreateUser(context.Background(), usr))
	subRec := &store.Subscription{
		UserID: usr.ID, Name: "default", XrayEmail: "mirroruser@default.waygate.local",
		VLESSUUID: "22222222-2222-4222-8222-222222222222", SubToken: "aaaabbbbccccddddaaaabbbbccccdddd",
		Status: "active", TrafficResetStrategy: "none",
	}
	require.NoError(t, app.store.CreateSubscription(context.Background(), subRec))
	require.NoError(t, app.store.SetSubscriptionChains(context.Background(), subRec.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: subRec.VLESSUUID},
	}))

	// 1. Preflight check verifies node online + mirror_supported + domain/cert.
	mirrorPort := reserveE2EPort(t)
	certPEM, keyPEM, mirrorCertPool := generateE2EMirrorCert(t, "m1.example.com")

	preResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors/preflight", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "m1.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": mirrorPort,
		"tls_mode":    "custom_pem",
		"cert_pem":    certPEM,
		"key_pem":     keyPEM,
	})
	defer func() { _ = preResp.Body.Close() }()
	require.Equal(t, http.StatusOK, preResp.StatusCode)
	var preResult struct {
		OK              bool `json:"ok"`
		NodeOnline      bool `json:"node_online"`
		MirrorSupported bool `json:"mirror_supported"`
	}
	require.NoError(t, json.NewDecoder(preResp.Body).Decode(&preResult))
	assert.True(t, preResult.OK)
	assert.True(t, preResult.NodeOnline)
	assert.True(t, preResult.MirrorSupported)

	// 2. Create mirror -> agent binds port, CP probes /healthz -> status becomes active.
	createResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "m1.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": mirrorPort,
		"tls_mode":    "custom_pem",
		"cert_pem":    certPEM,
		"key_pem":     keyPEM,
	})
	defer func() { _ = createResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var mirrorDTO server.MirrorDTO
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&mirrorDTO))
	assert.Equal(t, store.MirrorStatusActive, mirrorDTO.Status)
	expectedOrigin := "https://m1.example.com:" + strconv.Itoa(mirrorPort)
	assert.Equal(t, expectedOrigin, mirrorDTO.URL)

	// 3. Deliver all subscription formats directly through agent's HTTPS SNI listener + reverse yamux!
	mirrorClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				ServerName: "m1.example.com",
				RootCAs:    mirrorCertPool,
			},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", strconv.Itoa(mirrorPort)))
			},
		},
	}

	// VLESS format.
	vlessResp, err := mirrorClient.Get(expectedOrigin + "/sub/" + subRec.SubToken + "?format=vless")
	require.NoError(t, err)
	vlessRaw, err := io.ReadAll(vlessResp.Body)
	_ = vlessResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, vlessResp.StatusCode)
	decodedVLESS, decErr := base64.StdEncoding.DecodeString(string(vlessRaw))
	require.NoError(t, decErr)
	assert.Contains(t, string(decodedVLESS), "vless://")

	// Sing-box, Clash, HTML, JSON formats.
	for _, tc := range []struct {
		format string
		substr string
	}{
		{"singbox", `"outbounds"`},
		{"clash", "proxies:"},
		{"html", "<!DOCTYPE html>"},
		{"json", expectedOrigin},
	} {
		fResp, ferr := mirrorClient.Get(expectedOrigin + "/sub/" + subRec.SubToken + "?format=" + tc.format)
		require.NoError(t, ferr)
		fBody, rerr := io.ReadAll(fResp.Body)
		_ = fResp.Body.Close()
		require.NoError(t, rerr)
		assert.Equal(t, http.StatusOK, fResp.StatusCode)
		assert.Contains(t, string(fBody), tc.substr)
	}

	// Admin API path is isolated (404) on the mirror listener.
	adminLeakResp, err := mirrorClient.Get(expectedOrigin + "/api/v1/nodes")
	require.NoError(t, err)
	_ = adminLeakResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, adminLeakResp.StatusCode)

	// Subscription DTO shows active managed mirror + manual mirror URL merged.
	subGet := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/subscriptions/"+strconv.FormatInt(subRec.ID, 10), nil)
	defer func() { _ = subGet.Body.Close() }()
	require.Equal(t, http.StatusOK, subGet.StatusCode)
	var subDTO server.SubscriptionDTO
	require.NoError(t, json.NewDecoder(subGet.Body).Decode(&subDTO))
	assert.Equal(t, []string{expectedOrigin + "/sub/" + subRec.SubToken, "https://manual-cdn.example.com/sub/" + subRec.SubToken}, subDTO.MirrorURLs)

	// 4. Failover: 3 consecutive health failures degrade mirror and hide it from subscription delivery; recovery restores it!
	blockHealthProbe.Store(true)
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.Status == store.MirrorStatusDegraded && cur.ConsecutiveFailures >= 3
	}, 5*time.Second, 50*time.Millisecond)

	subDegraded := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/subscriptions/"+strconv.FormatInt(subRec.ID, 10), nil)
	defer func() { _ = subDegraded.Body.Close() }()
	var subDTODeg server.SubscriptionDTO
	require.NoError(t, json.NewDecoder(subDegraded.Body).Decode(&subDTODeg))
	assert.Equal(t, []string{"https://manual-cdn.example.com/sub/" + subRec.SubToken}, subDTODeg.MirrorURLs)

	// Restore probe -> automatic recovery back to active & re-added to subscription mirror_urls.
	blockHealthProbe.Store(false)
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.Status == store.MirrorStatusActive
	}, 5*time.Second, 50*time.Millisecond)

	// 5. Delete mirror -> tears down agent HTTPS listener cleanly.
	delResp := doAdminJSON(t, hc, csrf, http.MethodDelete, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
	defer func() { _ = delResp.Body.Close() }()
	require.Equal(t, http.StatusOK, delResp.StatusCode)
	assert.Empty(t, agentMirrorSrv.Statuses())
}

type agentMirrorDialBridge struct {
	cli atomic.Pointer[tunnel.Client]
}

func (b *agentMirrorDialBridge) set(cli *tunnel.Client) {
	b.cli.Store(cli)
}

func (b *agentMirrorDialBridge) dial(ctx context.Context) (net.Conn, error) {
	c := b.cli.Load()
	if c == nil {
		return nil, tunnel.ErrNodeTunnelOffline
	}
	return c.DialSubProxy(ctx)
}
