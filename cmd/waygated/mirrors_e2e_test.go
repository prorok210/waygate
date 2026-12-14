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
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	xacme "golang.org/x/crypto/acme"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/ipmgmt"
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
	setTestDatabase(t, &cfg)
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

	// 2. Create mirror -> returns 201 immediately in provisioning; background job binds agent port, probes /healthz -> active.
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
	assert.Equal(t, store.MirrorStatusProvisioning, mirrorDTO.Status)
	expectedOrigin := "https://m1.example.com:" + strconv.Itoa(mirrorPort)
	assert.Equal(t, expectedOrigin, mirrorDTO.URL)

	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		if cur.Status != store.MirrorStatusActive {
			return false
		}
		mirrorDTO = cur
		return true
	}, 5*time.Second, 25*time.Millisecond)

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

	// 4. Failover: 3 consecutive health failures move mirror to error and hide it from subscription delivery; recovery restores it!
	blockHealthProbe.Store(true)
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.Status == store.MirrorStatusError && cur.ConsecutiveFailures >= 3
	}, 5*time.Second, 50*time.Millisecond)

	// Wait until both DB status transitions to error and Subscription effective mirror feed removes it.
	require.Eventually(t, func() bool {
		subDegraded := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/subscriptions/"+strconv.FormatInt(subRec.ID, 10), nil)
		defer func() { _ = subDegraded.Body.Close() }()
		if subDegraded.StatusCode != http.StatusOK {
			return false
		}
		var subDTODeg server.SubscriptionDTO
		if json.NewDecoder(subDegraded.Body).Decode(&subDTODeg) != nil {
			return false
		}
		return len(subDTODeg.MirrorURLs) == 1 && subDTODeg.MirrorURLs[0] == "https://manual-cdn.example.com/sub/"+subRec.SubToken
	}, 5*time.Second, 50*time.Millisecond)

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

func TestManagedMirrorsStage2ACMEAutoDNSIPRotationAndTelegram(t *testing.T) {
	// 1. Mock Cloudflare API tracking A and TXT records.
	type cfRec struct {
		ID      string `json:"id,omitempty"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Proxied bool   `json:"proxied"`
	}
	var cfMu sync.Mutex
	cfRecords := make(map[string]cfRec)
	var cfIDSeq atomic.Int64
	const zoneID = "zone-e2e-01"
	const cfToken = "e2e-cf-token"

	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+cfToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		cfMu.Lock()
		defer cfMu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			rt, rn := r.URL.Query().Get("type"), r.URL.Query().Get("name")
			var res []cfRec
			for _, rec := range cfRecords {
				if rec.Type == rt && rec.Name == rn {
					res = append(res, rec)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": res})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			body.ID = fmt.Sprintf("rec-%d", cfIDSeq.Add(1))
			cfRecords[body.ID] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			var body cfRec
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			body.ID = id
			cfRecords[id] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			delete(cfRecords, id)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": map[string]string{"id": id}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer cfSrv.Close()

	// 2. Mock ACME v2 CA validating _acme-challenge TXT record exists at Accept time.
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Waygate E2E Mock ACME CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	require.NoError(t, err)
	caCert, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)

	var acmeMu sync.Mutex
	var acmeDomain, acmeOrderSt, acmeAuthzSt, acmeCertPEM string
	var acmeNonce atomic.Int64
	var acmeSrv *httptest.Server
	writeACMEJSON := func(w http.ResponseWriter, code int, body any, hdrs ...string) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Replay-Nonce", fmt.Sprintf("n-%d", acmeNonce.Add(1)))
		for i := 0; i+1 < len(hdrs); i += 2 {
			w.Header().Set(hdrs[i], hdrs[i+1])
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
	acmeSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := acmeSrv.URL
		switch r.URL.Path {
		case "/directory":
			writeACMEJSON(w, http.StatusOK, map[string]any{
				"newNonce": base + "/new-nonce", "newAccount": base + "/new-account",
				"newOrder": base + "/new-order", "meta": map[string]any{"termsOfService": base + "/tos"},
			})
		case "/new-nonce":
			w.Header().Set("Replay-Nonce", fmt.Sprintf("n-%d", acmeNonce.Add(1)))
			w.WriteHeader(http.StatusNoContent)
		case "/new-account":
			writeACMEJSON(w, http.StatusCreated, map[string]any{"status": "valid", "orders": base + "/acct/1/orders"}, "Location", base+"/acct/1")
		case "/new-order":
			raw, _ := io.ReadAll(r.Body)
			var env struct{ Payload string }
			_ = json.Unmarshal(raw, &env)
			dec, _ := base64.RawURLEncoding.DecodeString(env.Payload)
			var req struct{ Identifiers []xacme.AuthzID }
			_ = json.Unmarshal(dec, &req)
			acmeMu.Lock()
			if len(req.Identifiers) > 0 {
				acmeDomain = req.Identifiers[0].Value
			}
			acmeOrderSt = xacme.StatusPending
			acmeAuthzSt = xacme.StatusPending
			acmeMu.Unlock()
			writeACMEJSON(w, http.StatusCreated, map[string]any{
				"status": xacme.StatusPending, "identifiers": req.Identifiers,
				"authorizations": []string{base + "/authz/1"}, "finalize": base + "/order/1/finalize",
			}, "Location", base+"/order/1")
		case "/authz/1":
			acmeMu.Lock()
			dom, st := acmeDomain, acmeAuthzSt
			acmeMu.Unlock()
			writeACMEJSON(w, http.StatusOK, map[string]any{
				"status": st, "identifier": map[string]any{"type": "dns", "value": dom},
				"challenges": []map[string]any{{"type": "dns-01", "url": base + "/chall/dns", "token": "e2e-dns-tok", "status": st}},
			})
		case "/chall/dns":
			acmeMu.Lock()
			dom := acmeDomain
			acmeMu.Unlock()
			cfMu.Lock()
			hasTXT := false
			for _, rec := range cfRecords {
				if rec.Type == "TXT" && rec.Name == "_acme-challenge."+dom && rec.Content != "" {
					hasTXT = true
					break
				}
			}
			cfMu.Unlock()
			if !hasTXT {
				writeACMEJSON(w, http.StatusForbidden, map[string]any{"status": 403, "detail": "missing TXT record"})
				return
			}
			acmeMu.Lock()
			acmeAuthzSt = xacme.StatusValid
			acmeOrderSt = xacme.StatusReady
			acmeMu.Unlock()
			writeACMEJSON(w, http.StatusOK, map[string]any{"type": "dns-01", "url": base + "/chall/dns", "token": "e2e-dns-tok", "status": xacme.StatusValid})
		case "/order/1":
			acmeMu.Lock()
			st, dom := acmeOrderSt, acmeDomain
			acmeMu.Unlock()
			p := map[string]any{"status": st, "identifiers": []map[string]any{{"type": "dns", "value": dom}}, "authorizations": []string{base + "/authz/1"}, "finalize": base + "/order/1/finalize"}
			if st == xacme.StatusValid {
				p["certificate"] = base + "/cert/1"
			}
			writeACMEJSON(w, http.StatusOK, p)
		case "/order/1/finalize":
			raw, _ := io.ReadAll(r.Body)
			var env struct{ Payload string }
			_ = json.Unmarshal(raw, &env)
			dec, _ := base64.RawURLEncoding.DecodeString(env.Payload)
			var body struct{ CSR string }
			_ = json.Unmarshal(dec, &body)
			csrDER, _ := base64.RawURLEncoding.DecodeString(body.CSR)
			csr, rerr := x509.ParseCertificateRequest(csrDER)
			if rerr != nil {
				http.Error(w, rerr.Error(), http.StatusBadRequest)
				return
			}
			leafTmpl := &x509.Certificate{
				SerialNumber: big.NewInt(50), Subject: csr.Subject, DNSNames: csr.DNSNames,
				NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(90 * 24 * time.Hour),
				KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			}
			leafDER, cerr := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, csr.PublicKey, caKey)
			if cerr != nil {
				http.Error(w, cerr.Error(), http.StatusInternalServerError)
				return
			}
			var pemB strings.Builder
			if perr := pem.Encode(&pemB, &pem.Block{Type: "CERTIFICATE", Bytes: leafDER}); perr != nil {
				http.Error(w, perr.Error(), http.StatusInternalServerError)
				return
			}
			if perr := pem.Encode(&pemB, &pem.Block{Type: "CERTIFICATE", Bytes: caCert.Raw}); perr != nil {
				http.Error(w, perr.Error(), http.StatusInternalServerError)
				return
			}
			acmeMu.Lock()
			acmeCertPEM = pemB.String()
			acmeOrderSt = xacme.StatusValid
			dom := acmeDomain
			acmeMu.Unlock()
			writeACMEJSON(w, http.StatusOK, map[string]any{
				"status": xacme.StatusValid, "identifiers": []map[string]any{{"type": "dns", "value": dom}},
				"authorizations": []string{base + "/authz/1"}, "finalize": base + "/order/1/finalize", "certificate": base + "/cert/1",
			})
		case "/cert/1":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			w.Header().Set("Replay-Nonce", fmt.Sprintf("n-%d", acmeNonce.Add(1)))
			w.WriteHeader(http.StatusOK)
			acmeMu.Lock()
			_, _ = io.WriteString(w, acmeCertPEM)
			acmeMu.Unlock()
		}
	}))
	defer acmeSrv.Close()

	// 3. Boot waygated with mock Cloudflare base URL and mock ACME server.
	rootDir := filepath.Join(t.TempDir(), "wg-p2")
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

	probeDialFn := func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, serr := net.SplitHostPort(addr)
		if serr != nil {
			port = "443"
		}
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
	}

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
		WithIPProber(&mirrorE2EPassingProber{}),
		WithProviderOptions(ipmgmt.WithBaseURL(cfSrv.URL), ipmgmt.WithHTTPClient(cfSrv.Client())),
		WithMirrorHealthTestOptions(true, 100*time.Millisecond, probeDialFn),
		WithMirrorACMETestOptions(acmeSrv.URL+"/directory", acmeSrv.Client(), time.Millisecond),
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
		"username": "admin", "password": "SuperSecret123!",
	})
	defer func() { _ = loginResp.Body.Close() }()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)
	var loginPayload server.LoginResponse
	require.NoError(t, json.NewDecoder(loginResp.Body).Decode(&loginPayload))
	csrf := loginPayload.CSRFToken

	// Create Cloudflare DNS provider.
	provResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/providers", map[string]any{
		"name": "cf-p2", "kind": "cloudflare",
		"config": map[string]string{"api_token": cfToken, "zone_id": zoneID},
	})
	defer func() { _ = provResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, provResp.StatusCode)
	var provDTO server.ProviderDTO
	require.NoError(t, json.NewDecoder(provResp.Body).Decode(&provDTO))

	// Enroll reverse node with PublicIPv4.
	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name": "edge-p2", "ttl_minutes": 15,
	})
	defer func() { _ = tokResp.Body.Close() }()
	var createdTok server.CreateNodeJoinTokenResponse
	require.NoError(t, json.NewDecoder(tokResp.Body).Decode(&createdTok))
	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(), Token: createdTok.Token, CASHA256: createdTok.CASHA256, AgentVersion: "1.0.0-p2",
	})
	require.NoError(t, err)

	nRec, err := app.store.GetNodeByID(context.Background(), enrolled.NodeID)
	require.NoError(t, err)
	nRec.PublicIPv4 = "192.0.2.50"
	require.NoError(t, app.store.UpdateNode(context.Background(), nRec))

	bridge := &agentMirrorDialBridge{}
	agentMirrorSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir: filepath.Join(t.TempDir(), "mirrors-p2"), ListenHost: "127.0.0.1", DialSubProxy: bridge.dial,
	})
	t.Cleanup(func() { agentMirrorSrv.Close(context.Background()) })
	revAgentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly: true, Role: "node", AgentVersion: "1.0.0-p2",
		CoreManager: agent.NewNoneCoreManager(), MirrorServer: agentMirrorSrv,
	})
	require.NoError(t, err)
	tunnelCli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + app.TunnelAddr(),
		TLSProvider: func(sn string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, sn)
		},
	})
	require.NoError(t, err)
	bridge.set(tunnelCli)
	revCtx, cancelRev := context.WithCancel(context.Background())
	revDone := make(chan struct{})
	go func() { defer close(revDone); _ = tunnelCli.Run(revCtx, revAgentSrv.ServeTunnel) }()
	t.Cleanup(func() { cancelRev(); <-revDone })
	require.Eventually(t, func() bool {
		info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
		return ok && info.Connected
	}, 5*time.Second, 20*time.Millisecond)

	// Subscribe to real HTTP SSE stream (/api/v1/events/stream) to verify mirrors.updated events fire
	// during creation (provisioning) and async completion (active).
	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	sseClient := &http.Client{Jar: jar}
	sseResp, err := sseClient.Do(sseReq)
	require.NoError(t, err)
	defer func() { _ = sseResp.Body.Close() }()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)
	var sseMirrorsEvents atomic.Int32
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		buf := make([]byte, 4096)
		var acc strings.Builder
		for {
			n, rerr := sseResp.Body.Read(buf)
			if n > 0 {
				acc.Write(buf[:n])
				for {
					s := acc.String()
					idx := strings.Index(s, "\n\n")
					if idx < 0 {
						break
					}
					frame := s[:idx]
					rest := s[idx+2:]
					acc.Reset()
					acc.WriteString(rest)
					if strings.Contains(frame, "event: mirrors.updated") {
						sseMirrorsEvents.Add(1)
					}
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cancelSSE()
		<-sseDone
	})

	// Create acme_dns01 + auto_dns mirror on non-443 port (returns 201 immediately in provisioning).
	port := reserveE2EPort(t)
	createStart := time.Now()
	cMirResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors", map[string]any{
		"node_id":         enrolled.NodeID,
		"domain":          "p2.example.com",
		"listen_port":     port,
		"tls_mode":        "acme_dns01",
		"acme_provider":   "letsencrypt",
		"acme_email":      "ops@example.com",
		"dns_provider_id": provDTO.ID,
		"auto_dns":        true,
		"dns_proxied":     true,
	})
	defer func() { _ = cMirResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, cMirResp.StatusCode)
	assert.Less(t, time.Since(createStart), 2*time.Second, "POST /api/v1/mirrors must return promptly without blocking on ACME/DNS")
	var mirDTO server.MirrorDTO
	require.NoError(t, json.NewDecoder(cMirResp.Body).Decode(&mirDTO))
	assert.Equal(t, store.MirrorStatusProvisioning, mirDTO.Status)
	assert.True(t, mirDTO.AutoDNS)
	assert.True(t, mirDTO.DNSProxied)
	assert.Equal(t, "cloudflare", mirDTO.ACMEDNSProvider)

	// Wait for async Auto-DNS + ACME DNS-01 + agent reconcile + health probe to complete.
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		if !cur.HasCert || cur.Status != store.MirrorStatusActive {
			return false
		}
		mirDTO = cur
		return true
	}, 10*time.Second, 25*time.Millisecond)
	assert.True(t, mirDTO.HasCert)
	assert.Empty(t, mirDTO.ACMELastError)

	require.Eventually(t, func() bool {
		return sseMirrorsEvents.Load() >= 2
	}, 3*time.Second, 25*time.Millisecond, "SSE stream must emit mirrors.updated on provisioning start and active transition")

	// Verify A record was created via auto_dns & TXT challenge record cleaned up.
	cfMu.Lock()
	var aRec *cfRec
	txtCount := 0
	for i := range cfRecords {
		r := cfRecords[i]
		if r.Type == "A" && r.Name == "p2.example.com" {
			cp := r
			aRec = &cp
		}
		if r.Type == "TXT" {
			txtCount++
		}
	}
	cfMu.Unlock()
	require.NotNil(t, aRec)
	assert.Equal(t, "192.0.2.50", aRec.Content)
	assert.True(t, aRec.Proxied)
	assert.Zero(t, txtCount)

	// Trigger POST /api/v1/mirrors/{id}/renew manually.
	renResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirDTO.ID, 10)+"/renew", nil)
	defer func() { _ = renResp.Body.Close() }()
	require.Equal(t, http.StatusOK, renResp.StatusCode)
	var renDTO server.MirrorDTO
	require.NoError(t, json.NewDecoder(renResp.Body).Decode(&renDTO))
	assert.True(t, renDTO.HasCert)
	assert.Empty(t, renDTO.ACMELastError)

	// IP Rotation plan -> gate -> cutover -> rollback must update and restore auto_dns mirror A record!
	planResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/ip/rotations/plan", map[string]any{
		"node_id":  enrolled.NodeID,
		"new_ipv4": "198.51.100.50",
	})
	defer func() { _ = planResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, planResp.StatusCode)
	var rotDTO server.IPRotationDTO
	require.NoError(t, json.NewDecoder(planResp.Body).Decode(&rotDTO))
	rotID := strconv.FormatInt(rotDTO.ID, 10)

	gResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/ip/rotations/"+rotID+"/gate", map[string]any{})
	defer func() { _ = gResp.Body.Close() }()
	require.Equal(t, http.StatusOK, gResp.StatusCode)
	cutResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/ip/rotations/"+rotID+"/cutover", map[string]any{})
	defer func() { _ = cutResp.Body.Close() }()
	require.Equal(t, http.StatusOK, cutResp.StatusCode)

	cfMu.Lock()
	for _, r := range cfRecords {
		if r.Type == "A" && r.Name == "p2.example.com" {
			assert.Equal(t, "198.51.100.50", r.Content)
		}
	}
	cfMu.Unlock()

	rbResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/ip/rotations/"+rotID+"/rollback", map[string]any{})
	defer func() { _ = rbResp.Body.Close() }()
	require.Equal(t, http.StatusOK, rbResp.StatusCode)

	cfMu.Lock()
	for _, r := range cfRecords {
		if r.Type == "A" && r.Name == "p2.example.com" {
			assert.Equal(t, "192.0.2.50", r.Content)
		}
	}
	cfMu.Unlock()

	// Telegram ClusterStatus reports mirror summary without leaking domain URLs.
	tgProv := &telegramStatusProvider{store: app.store, now: app.clock}
	tgStatus, err := tgProv.ClusterStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, tgStatus.TotalMirrors)

	// Delete mirror with ?cleanup_dns=true removes A record.
	delResp := doAdminJSON(t, hc, csrf, http.MethodDelete, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirDTO.ID, 10)+"?cleanup_dns=true", nil)
	defer func() { _ = delResp.Body.Close() }()
	require.Equal(t, http.StatusOK, delResp.StatusCode)

	cfMu.Lock()
	assert.Empty(t, cfRecords)
	cfMu.Unlock()
}

type mirrorE2EPassingProber struct{}

func (p *mirrorE2EPassingProber) Probe(_ context.Context, target ipmgmt.ProbeTarget) ipmgmt.CheckResult {
	return ipmgmt.CheckResult{
		NodeID: target.NodeID,
		IP:     target.IP,
		Family: target.Family,
		Port:   target.Port,
		OK:     true,
		Detail: "e2e probe ok",
	}
}

func TestManagedMirrorsDedicated443AndPortCollisionPreflightE2E(t *testing.T) {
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

	var muxExtAddr atomic.Value
	probeDialFn := func(ctx context.Context, network, _ string) (net.Conn, error) {
		target, _ := muxExtAddr.Load().(string)
		if target == "" {
			return nil, errors.New("mux listener not bound yet")
		}
		var d net.Dialer
		return d.DialContext(ctx, network, target)
	}

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = tunnelLn.Addr().String()
	cfg.SubBaseURL = "https://primary.example.com"

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		WithTunnelListener(tunnelLn),
		WithMirrorHealthTestOptions(true, 150*time.Millisecond, probeDialFn),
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

	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "mux-e2e-1",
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
		AgentVersion: "1.0.0-sni-mux-e2e",
	})
	require.NoError(t, err)

	// Bridge agent MirrorServer over tunnel with :443 overridden to ephemeral loopback for unprivileged E2E.
	bridge := &agentMirrorDialBridge{}
	agentMirrorSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir:     filepath.Join(t.TempDir(), "mirrors"),
		ListenHost:   "127.0.0.1",
		DialSubProxy: bridge.dial,
		ListenFn: func(lctx context.Context, network, address string) (net.Listener, error) {
			var llc net.ListenConfig
			ln, lerr := llc.Listen(lctx, network, "127.0.0.1:0")
			if lerr == nil && strings.HasSuffix(address, ":443") {
				muxExtAddr.Store(ln.Addr().String())
			}
			return ln, lerr
		},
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
		AgentVersion: "1.0.0-sni-mux-e2e",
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

	// Switch enrolled node to Xray with exit_sni_mux=false and verify preflight forbids :443.
	node, err := app.store.GetNodeByID(context.Background(), enrolled.NodeID)
	require.NoError(t, err)
	node.CoreType = "xray"
	node.RealitySNI = "www.example.com"
	node.DirectPort = 8443
	node.ExitSNIMux = false
	require.NoError(t, app.store.UpdateNode(context.Background(), node))

	pfResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors/preflight", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "sni-e2e.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": 443,
	})
	defer func() { _ = pfResp.Body.Close() }()
	require.Equal(t, http.StatusOK, pfResp.StatusCode)
	var pfDTO struct {
		OK           bool   `json:"ok"`
		NodeCoreType string `json:"node_core_type"`
		PortConflict bool   `json:"port_conflict"`
		Hints        []struct {
			Code string `json:"code"`
		} `json:"hints"`
	}
	require.NoError(t, json.NewDecoder(pfResp.Body).Decode(&pfDTO))
	assert.False(t, pfDTO.OK)
	assert.Equal(t, "xray", pfDTO.NodeCoreType)
	assert.True(t, pfDTO.PortConflict)
	require.NotEmpty(t, pfDTO.Hints)
	assert.Equal(t, "port_conflicts_xray_443", pfDTO.Hints[0].Code)

	// Switch node back to core_type=none and create dedicated_port mirror on :443.
	node.CoreType = "none"
	require.NoError(t, app.store.UpdateNode(context.Background(), node))

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entryNode := &store.Node{
		Name: "entry-xray-stage3", AgentAddr: "10.250.0.99:9223", PublicIPv4: "198.51.100.99",
		CoreType: "xray", ConfigMode: "managed", CoreConfigJSON: "{}", Enabled: true,
		RealityMode: "self_steal", RealitySNI: "www.example.com", RealityDest: "www.example.com:443",
		CoverTLSPort: 443, DirectPort: 8443, TransitPort: 9443, ClientTransport: "vision", TransitTransport: "vision",
		RealityPrivateKeyEnc: "enc", RealityPublicKey: kp.PublicKey, RealityShortID: "01234567", HostLabelBase: "entry1",
	}
	require.NoError(t, app.store.CreateNode(context.Background(), entryNode))
	chain := &store.Chain{
		Name: "c-e2e-stage3", Label: "E2E", EntryPort: 8443, EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: "ipv4"}},
	}
	require.NoError(t, app.store.CreateChain(context.Background(), chain))

	usr := &store.User{Username: "muxuser", Status: "active"}
	require.NoError(t, app.store.CreateUser(context.Background(), usr))
	subTok := "11112222333344445555666677778888"
	subRec := &store.Subscription{
		UserID:               usr.ID,
		Name:                 "default",
		XrayEmail:            "muxuser@default.waygate.local",
		VLESSUUID:            "33333333-3333-4333-8333-333333333333",
		SubToken:             subTok,
		Status:               "active",
		TrafficResetStrategy: "none",
	}
	require.NoError(t, app.store.CreateSubscription(context.Background(), subRec))
	require.NoError(t, app.store.SetSubscriptionChains(context.Background(), subRec.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: subRec.VLESSUUID},
	}))

	certPEM, keyPEM, certPool := generateE2EMirrorCert(t, "sni-e2e.example.com")
	createResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "sni-e2e.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": 443,
		"tls_mode":    "custom_pem",
		"cert_pem":    certPEM,
		"key_pem":     keyPEM,
	})
	defer func() { _ = createResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, createResp.StatusCode)

	var mirDTO server.MirrorDTO
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&mirDTO))
	assert.Equal(t, store.MirrorStatusProvisioning, mirDTO.Status)
	assert.Equal(t, "dedicated_port", mirDTO.ListenMode)
	assert.Equal(t, 443, mirDTO.ListenPort)
	assert.Equal(t, "https://sni-e2e.example.com", mirDTO.URL)

	// Wait for async agent reconciliation to bind the dedicated_port :443 listener and reach active status.
	var muxAddr string
	require.Eventually(t, func() bool {
		addr, _ := muxExtAddr.Load().(string)
		if addr == "" {
			return false
		}
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil || cur.Status != store.MirrorStatusActive {
			return false
		}
		muxAddr = addr
		return true
	}, 5*time.Second, 25*time.Millisecond)
	require.NotEmpty(t, muxAddr)
	subClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: certPool, ServerName: "sni-e2e.example.com", MinVersion: tls.VersionTLS12},
			DialContext: func(dctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(dctx, network, muxAddr)
			},
		},
	}
	subResp, err := subClient.Get("https://sni-e2e.example.com/sub/" + subTok)
	require.NoError(t, err)
	defer func() { _ = subResp.Body.Close() }()
	assert.Equal(t, http.StatusOK, subResp.StatusCode)
}

func TestSummarizeMirrorsStatus(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	soon := now.Add(5 * 24 * time.Hour)
	later := now.Add(60 * 24 * time.Hour)

	total, active, down, expiring := summarizeMirrorsStatus([]store.SubscriptionMirror{
		{Enabled: true, Status: store.MirrorStatusActive, CertNotAfter: &later},
		{Enabled: true, Status: store.MirrorStatusDegraded, CertNotAfter: &later},
		{Enabled: true, Status: store.MirrorStatusError, CertNotAfter: &soon},
		{Enabled: true, Status: store.MirrorStatusProvisioning, CertNotAfter: &later},
		{Enabled: false, Status: store.MirrorStatusError, CertNotAfter: &soon},
	}, now)

	assert.Equal(t, 4, total)
	assert.Equal(t, 1, active)
	assert.Equal(t, 1, down, "only error mirrors count as down; transient degraded mirrors do not")
	assert.Equal(t, 1, expiring)
}

func TestManagedMirrorsBindConflictPreservedAcrossHealthLoopE2E(t *testing.T) {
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

	// Occupy a real TCP port on 127.0.0.1 with an unrelated listener so agent MirrorServer fails bind.
	conflictLn, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	conflictAddr := conflictLn.Addr().String()
	_, portStr, err := net.SplitHostPort(conflictAddr)
	require.NoError(t, err)
	conflictPort, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	var conflictClosed atomic.Bool
	closeConflict := func() {
		if conflictClosed.CompareAndSwap(false, true) {
			_ = conflictLn.Close()
		}
	}
	t.Cleanup(closeConflict)

	var probeDialCalls atomic.Int32
	probeDialFn := func(ctx context.Context, network, addr string) (net.Conn, error) {
		probeDialCalls.Add(1)
		_, p, serr := net.SplitHostPort(addr)
		if serr != nil {
			p = "443"
		}
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", p))
	}

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = tunnelLn.Addr().String()
	cfg.SubBaseURL = "https://primary.example.com"

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		WithTunnelListener(tunnelLn),
		WithMirrorHealthTestOptions(true, 60*time.Millisecond, probeDialFn),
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

	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "mirror-conflict-e2e",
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
		AgentVersion: "1.0.0-mirror-conflict-e2e",
	})
	require.NoError(t, err)

	bridge := &agentMirrorDialBridge{}
	agentMirrorSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir:     filepath.Join(t.TempDir(), "mirrors"),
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
		AgentVersion: "1.0.0-mirror-conflict-e2e",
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

	certPEM, keyPEM, _ := generateE2EMirrorCert(t, "conflict-e2e.example.com")
	createResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "conflict-e2e.example.com",
		"listen_mode": "dedicated_port",
		"listen_port": conflictPort,
		"tls_mode":    "custom_pem",
		"cert_pem":    certPEM,
		"key_pem":     keyPEM,
	})
	defer func() { _ = createResp.Body.Close() }()
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var mirrorDTO server.MirrorDTO
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&mirrorDTO))
	assert.Equal(t, store.MirrorStatusProvisioning, mirrorDTO.Status)
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.Status == store.MirrorStatusError && strings.Contains(cur.LastError, "address already in use")
	}, 3*time.Second, 30*time.Millisecond)
	assert.Equal(t, int32(0), probeDialCalls.Load())

	// Wait through several RunHealthLoop ticks: mirror must stay error with bind failure intact and zero external probes.
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.ConsecutiveFailures >= 4
	}, 3*time.Second, 40*time.Millisecond)

	getResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
	defer func() { _ = getResp.Body.Close() }()
	require.Equal(t, http.StatusOK, getResp.StatusCode)
	var duringConflict server.MirrorDTO
	require.NoError(t, json.NewDecoder(getResp.Body).Decode(&duringConflict))
	assert.Equal(t, store.MirrorStatusError, duringConflict.Status)
	assert.Contains(t, duringConflict.LastError, "address already in use")
	assert.Equal(t, int32(0), probeDialCalls.Load(), "RunHealthLoop must not probe externally while bind fails")

	// Release conflicting listener -> RunHealthLoop automatically reconciles, probes, and recovers to active.
	closeConflict()
	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		if json.NewDecoder(gResp.Body).Decode(&cur) != nil {
			return false
		}
		return cur.Status == store.MirrorStatusActive && cur.ConsecutiveFailures == 0 && cur.LastError == ""
	}, 5*time.Second, 50*time.Millisecond)
	assert.Positive(t, probeDialCalls.Load())
}

func TestManagedMirrorsStaleCacheTunnelOutageRevocationAndLimitsE2E(t *testing.T) {
	rootDir := filepath.Join(t.TempDir(), "wg-stale-cache")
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

	probeDialFn := func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, serr := net.SplitHostPort(addr)
		if serr != nil {
			port = "443"
		}
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
	}

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = tunnelLn.Addr().String()
	cfg.SubBaseURL = "https://primary.example.com"

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		WithTunnelListener(tunnelLn),
		WithMirrorHealthTestOptions(true, 100*time.Millisecond, probeDialFn),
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

	tokResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/node-join-tokens", map[string]any{
		"node_name":   "mirror-cache-edge",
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
		AgentVersion: "1.0.0-mirror-cache-e2e",
	})
	require.NoError(t, err)

	var (
		clockMu sync.Mutex
		now     = time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	)
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	const cacheMaxBytes int64 = 16 << 10 // 16 KiB budget for E2E memory bound verification
	bridge := &agentMirrorDialBridge{}
	agentMirrorSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir:     filepath.Join(t.TempDir(), "mirrors-cache"),
		ListenHost:   "127.0.0.1",
		DialSubProxy: bridge.dial,
		Clock: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return now
		},
		StaleCache: &agent.MirrorStaleCacheConfig{
			Enabled:       true,
			StaleTTL:      time.Hour,
			MaxEntries:    3,
			MaxBytes:      cacheMaxBytes,
			MaxEntryBytes: 8 << 10,
		},
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		agentMirrorSrv.Close(ctx)
	})

	revAgentSrv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "1.0.0-mirror-cache-e2e",
		CoreManager:  agent.NewNoneCoreManager(),
		MirrorServer: agentMirrorSrv,
	})
	require.NoError(t, err)

	startReverseTunnel := func() func() {
		t.Helper()
		cli, cerr := tunnel.NewClient(tunnel.ClientConfig{
			ServerAddr: "tls://" + app.TunnelAddr(),
			TLSProvider: func(serverName string) (*tls.Config, error) {
				return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
			},
			KeepAliveInterval: 5 * time.Second,
			InitialBackoff:    50 * time.Millisecond,
			OnConnected:       func(string) { agentMirrorSrv.CloseUpstreamIdleConnections() },
			OnDisconnected:    func(error) { agentMirrorSrv.CloseUpstreamIdleConnections() },
		})
		require.NoError(t, cerr)
		bridge.set(cli)

		revCtx, cancelRev := context.WithCancel(context.Background())
		revDone := make(chan struct{})
		go func() {
			defer close(revDone)
			_ = cli.Run(revCtx, revAgentSrv.ServeTunnel)
		}()
		require.Eventually(t, func() bool {
			info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
			return ok && info.Connected
		}, 5*time.Second, 20*time.Millisecond)

		var once sync.Once
		return func() {
			once.Do(func() {
				cancelRev()
				<-revDone
				bridge.set(nil)
				agentMirrorSrv.CloseUpstreamIdleConnections()
				require.Eventually(t, func() bool {
					info, ok := app.TunnelRegistry().GetSessionInfo(enrolled.NodeID)
					return !ok || !info.Connected
				}, 5*time.Second, 20*time.Millisecond)
			})
		}
	}

	stopTunnel := startReverseTunnel()
	t.Cleanup(func() { stopTunnel() })

	// Seed active chain + two active subscriptions.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entryNode := &store.Node{
		Name: "entry-cache-e2e", AgentAddr: "10.250.0.101:9223", PublicIPv4: "198.51.100.101",
		CoreType: "xray", ConfigMode: "managed", CoreConfigJSON: "{}", Enabled: true,
		RealityMode: "self_steal", RealitySNI: "www.example.com", RealityDest: "www.example.com:443",
		CoverTLSPort: 443, DirectPort: 8443, TransitPort: 9443, ClientTransport: "vision", TransitTransport: "vision",
		RealityPrivateKeyEnc: "enc", RealityPublicKey: kp.PublicKey, RealityShortID: "01234567", HostLabelBase: "cache1",
	}
	require.NoError(t, app.store.CreateNode(context.Background(), entryNode))
	chain := &store.Chain{
		Name: "c-cache-e2e", Label: "CacheE2E", EntryPort: 8443, EgressMode: "direct", Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: "ipv4"}},
	}
	require.NoError(t, app.store.CreateChain(context.Background(), chain))
	usr := &store.User{Username: "cacheuser", Status: "active"}
	require.NoError(t, app.store.CreateUser(context.Background(), usr))

	sub1 := &store.Subscription{
		UserID: usr.ID, Name: "dev1", XrayEmail: "cacheuser@dev1.waygate.local",
		VLESSUUID: "33333333-3333-4333-8333-333333333331", SubToken: "cccc111122223333cccc111122223333",
		Status: "active", TrafficResetStrategy: "none",
	}
	require.NoError(t, app.store.CreateSubscription(context.Background(), sub1))
	require.NoError(t, app.store.SetSubscriptionChains(context.Background(), sub1.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: sub1.VLESSUUID},
	}))

	sub2 := &store.Subscription{
		UserID: usr.ID, Name: "dev2", XrayEmail: "cacheuser@dev2.waygate.local",
		VLESSUUID: "33333333-3333-4333-8333-333333333332", SubToken: "dddd111122223333dddd111122223333",
		Status: "active", TrafficResetStrategy: "none",
	}
	require.NoError(t, app.store.CreateSubscription(context.Background(), sub2))
	require.NoError(t, app.store.SetSubscriptionChains(context.Background(), sub2.ID, []store.SubscriptionChain{
		{ChainID: chain.ID, ClientUUID: sub2.VLESSUUID},
	}))

	// Provision and activate mirror on the enrolled node.
	mirrorPort := reserveE2EPort(t)
	certPEM, keyPEM, mirrorCertPool := generateE2EMirrorCert(t, "stale.example.com")
	createResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/mirrors", map[string]any{
		"node_id":     enrolled.NodeID,
		"domain":      "stale.example.com",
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
	expectedOrigin := "https://stale.example.com:" + strconv.Itoa(mirrorPort)

	require.Eventually(t, func() bool {
		gResp := doAdminJSON(t, hc, "", http.MethodGet, baseURL+"/api/v1/mirrors/"+strconv.FormatInt(mirrorDTO.ID, 10), nil)
		defer func() { _ = gResp.Body.Close() }()
		var cur server.MirrorDTO
		return json.NewDecoder(gResp.Body).Decode(&cur) == nil && cur.Status == store.MirrorStatusActive
	}, 5*time.Second, 25*time.Millisecond)

	mirrorClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				ServerName: "stale.example.com",
				RootCAs:    mirrorCertPool,
			},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", strconv.Itoa(mirrorPort)))
			},
		},
	}
	defer mirrorClient.CloseIdleConnections()

	fetch := func(rawURL, ua string) (int, string, string) {
		t.Helper()
		req, rerr := http.NewRequest(http.MethodGet, rawURL, nil)
		require.NoError(t, rerr)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		resp, derr := mirrorClient.Do(req)
		require.NoError(t, derr)
		body, berr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, berr)
		return resp.StatusCode, string(body), resp.Header.Get(agent.HeaderMirrorCache)
	}

	sub1VLESSURL := expectedOrigin + "/sub/" + sub1.SubToken + "?format=vless"
	sub1AutoURL := expectedOrigin + "/sub/" + sub1.SubToken
	sub2VLESSURL := expectedOrigin + "/sub/" + sub2.SubToken + "?format=vless"
	sub2JSONURL := expectedOrigin + "/sub/" + sub2.SubToken + "?format=json"

	// 1. Fresh responses over active reverse tunnel populate cache cleanly without STALE header.
	// Warm 4 distinct entries into MaxEntries=3 so sub2?format=json (oldest) is evicted by LRU.
	code, _, cacheHdr := fetch(sub2JSONURL, "curl/8.0")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, cacheHdr)

	code, liveVLESS, cacheHdr := fetch(sub1VLESSURL, "v2rayNG/1.8")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, cacheHdr)
	decodedVLESS, decErr := base64.StdEncoding.DecodeString(liveVLESS)
	require.NoError(t, decErr)
	assert.Contains(t, string(decodedVLESS), "vless://")

	code, liveClash, cacheHdr := fetch(sub1AutoURL, "ClashMeta/1.18")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, cacheHdr)
	assert.Contains(t, liveClash, "proxies:")

	code, liveSub2, cacheHdr := fetch(sub2VLESSURL, "Happ/2.0")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, cacheHdr)

	stats := agentMirrorSrv.CacheStats()
	assert.True(t, stats.Enabled)
	assert.Equal(t, 3, stats.Entries)
	assert.Positive(t, stats.Bytes)
	assert.LessOrEqual(t, stats.Bytes, cacheMaxBytes)

	// 2. Break reverse tunnel -> 3 MRU subscriptions return 200 STALE; evicted LRU entry & /healthz return 502.
	stopTunnel()

	code, staleVLESS, cacheHdr := fetch(sub1VLESSURL, "v2rayNG/1.8")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, liveVLESS, staleVLESS)
	assert.Equal(t, agent.MirrorCacheStatusStale, cacheHdr)

	code, staleClash, cacheHdr := fetch(sub1AutoURL, "ClashMeta/1.18")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, liveClash, staleClash)
	assert.Equal(t, agent.MirrorCacheStatusStale, cacheHdr)

	code, staleSub2, cacheHdr := fetch(sub2VLESSURL, "Happ/2.0")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, liveSub2, staleSub2)
	assert.Equal(t, agent.MirrorCacheStatusStale, cacheHdr)

	code, _, cacheHdr = fetch(sub2JSONURL, "curl/8.0")
	assert.Equal(t, http.StatusBadGateway, code, "LRU-evicted entry must not serve stale")
	assert.Empty(t, cacheHdr)

	code, _, cacheHdr = fetch(expectedOrigin+"/healthz", "waygate-probe")
	assert.Equal(t, http.StatusBadGateway, code)
	assert.Empty(t, cacheHdr)

	// 3. Stale TTL enforcement: valid at 59m, rejected with 502 at 1h.
	advanceClock(59 * time.Minute)
	code, _, cacheHdr = fetch(sub2VLESSURL, "Happ/2.0")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, agent.MirrorCacheStatusStale, cacheHdr)

	advanceClock(time.Minute)
	code, _, cacheHdr = fetch(sub2VLESSURL, "Happ/2.0")
	assert.Equal(t, http.StatusBadGateway, code)
	assert.Empty(t, cacheHdr)

	// 4. Reconnect reverse tunnel and re-warm sub1 (2 formats) + sub2 within cache bounds.
	stopTunnel2 := startReverseTunnel()
	t.Cleanup(func() { stopTunnel2() })

	code, _, cacheHdr = fetch(sub1VLESSURL, "v2rayNG/1.8")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, cacheHdr)
	code, _, _ = fetch(sub1AutoURL, "ClashMeta/1.18")
	require.Equal(t, http.StatusOK, code)
	code, _, _ = fetch(sub2VLESSURL, "Happ/2.0")
	require.Equal(t, http.StatusOK, code)

	stats = agentMirrorSrv.CacheStats()
	assert.Equal(t, 3, stats.Entries)
	assert.LessOrEqual(t, stats.Bytes, cacheMaxBytes)

	// 5. Revoke sub1 token via Admin API (404) & disable sub2 (403) -> immediate invalidation, never stale.
	rotResp := doAdminJSON(t, hc, csrf, http.MethodPost, baseURL+"/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10)+"/rotate-token", nil)
	defer func() { _ = rotResp.Body.Close() }()
	require.Equal(t, http.StatusOK, rotResp.StatusCode)

	code, _, cacheHdr = fetch(sub1VLESSURL, "v2rayNG/1.8")
	assert.Equal(t, http.StatusNotFound, code)
	assert.Empty(t, cacheHdr)

	disableResp := doAdminJSON(t, hc, csrf, http.MethodPatch, baseURL+"/api/v1/subscriptions/"+strconv.FormatInt(sub2.ID, 10), map[string]any{
		"status": "disabled",
	})
	defer func() { _ = disableResp.Body.Close() }()
	require.Equal(t, http.StatusOK, disableResp.StatusCode)

	code, _, cacheHdr = fetch(sub2VLESSURL, "Happ/2.0")
	assert.Equal(t, http.StatusForbidden, code)
	assert.Empty(t, cacheHdr)

	// Drop tunnel again: neither revoked sub1 (both vless and clash!) nor disabled sub2 may serve stale.
	stopTunnel2()
	for _, tc := range []struct {
		url string
		ua  string
	}{
		{sub1VLESSURL, "v2rayNG/1.8"},
		{sub1AutoURL, "ClashMeta/1.18"},
		{sub2VLESSURL, "Happ/2.0"},
	} {
		code, _, cacheHdr = fetch(tc.url, tc.ua)
		assert.Equal(t, http.StatusBadGateway, code, "revoked/disabled %s must not serve stale", tc.url)
		assert.Empty(t, cacheHdr)
	}
	assert.Equal(t, 0, agentMirrorSrv.CacheStats().Entries)
	assert.Equal(t, int64(0), agentMirrorSrv.CacheStats().Bytes)
}
