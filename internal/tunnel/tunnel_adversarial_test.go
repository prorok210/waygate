package tunnel_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/tunnel"
)

func TestWSSAndEnrollBehindTLSTerminatingL7ReverseProxy(t *testing.T) {
	// Internal Waygate CA and tunnel server cert.
	internalCA, internalSrvCK, _ := setupTunnelPKI(t)
	internalCAFP := pki.CertFingerprintSHA256(internalCA.Cert)

	// Separate outer L7 proxy CA (simulating Let's Encrypt / nginx in front of waygated).
	outerCA, err := pki.InitCA(pki.WithCommonName("external-l7-ca"))
	require.NoError(t, err)
	outerSrvCK, err := pki.IssueNodeCert(outerCA, "127.0.0.1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	outerRoots := x509.NewCertPool()
	outerRoots.AddCert(outerCA.Cert)

	var enrolledAgentID atomic.Value
	connectedCh := make(chan tunnel.SessionInfo, 4)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		}
	})

	backendAddr, stopSrv, srvDone := startTunnelServer(t, internalCA, internalSrvCK, reg,
		func(_ context.Context, agentID string) (int64, error) {
			if v, ok := enrolledAgentID.Load().(string); ok && v == agentID {
				return 91, nil
			}
			return 0, errors.New("unknown agent")
		},
		func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != "l7-join-token" {
				return nil, http.StatusUnauthorized, "invalid_token", errors.New("invalid token")
			}
			const id = "agent-l7-01"
			certPEM, _, serr := pki.SignNodeClientCSR(internalCA, []byte(req.CSRPEM), id)
			if serr != nil {
				return nil, http.StatusBadRequest, "invalid_csr", serr
			}
			enrolledAgentID.Store(id)
			return &tunnel.EnrollResponse{
				NodeID:      91,
				NodeName:    "edge-behind-nginx",
				AgentID:     id,
				CACertPEM:   string(internalCA.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	// Stand up a real TLS-terminating L7 HTTPS/WSS reverse proxy forwarding to backendAddr.
	backendURL, err := url.Parse("https://" + backendAddr)
	require.NoError(t, err)
	internalRoots := x509.NewCertPool()
	internalRoots.AddCert(internalCA.Cert)
	rp := httputil.NewSingleHostReverseProxy(backendURL)
	rp.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    internalRoots,
			ServerName: "127.0.0.1",
		},
	}

	proxySrv := httptest.NewUnstartedServer(rp)
	outerCert, err := tls.X509KeyPair(outerSrvCK.CertPEM, outerSrvCK.KeyPEM)
	require.NoError(t, err)
	proxySrv.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{outerCert},
	}
	proxySrv.StartTLS()
	defer proxySrv.Close()

	proxyAddr := proxySrv.Listener.Addr().String()

	// 1. Enroll through the L7 proxy using wss:// URL + internal CA SHA-256 pin + outer WebPKI roots.
	enrolled, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "wss://" + proxyAddr + "/agent/tunnel",
		Token:        "l7-join-token",
		CASHA256:     internalCAFP,
		NodeName:     "Alice’s MacBook Pro", // Non-ASCII + spaces must NOT break local CSR generation.
		OuterRootCAs: outerRoots,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(91), enrolled.NodeID)
	assert.Equal(t, "agent-l7-01", enrolled.AgentID)

	// 2. Establish wss:// reverse tunnel through the L7 proxy with end-to-end inner mTLS 1.3.
	agentSrv := newTestTunnelAgentServer(t)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr:   "wss://" + proxyAddr + "/agent/tunnel",
		OuterRootCAs: outerRoots,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(enrolled.CACertPEM, enrolled.NodeCertPEM, enrolled.NodeKeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
	}()
	defer func() {
		stopCli()
		<-cliDone
	}()

	select {
	case info := <-connectedCh:
		assert.Equal(t, int64(91), info.NodeID)
		assert.Equal(t, tunnel.TransportWSS, info.Transport)
		assert.True(t, info.Connected)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for WSS tunnel behind L7 proxy")
	}

	agentClient, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, 91)
	}, 5*time.Second)
	require.NoError(t, err)
	defer agentClient.CloseIdleConnections()

	health, err := agentClient.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "0.9.9-test", health.AgentVersion)

	// 3. A rogue L7 proxy returning a forged internal CA cert on /agent/enroll MUST be rejected
	// by pinned CA verification BEFORE any POST /agent/enroll or join token is ever sent.
	rogueCA, err := pki.InitCA(pki.WithCommonName("rogue-internal-ca"))
	require.NoError(t, err)
	rogueTunnelCert, err := pki.IssueTunnelServerCert(rogueCA, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	var roguePostCount atomic.Int32
	rogueSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(tunnel.EnrollInfoResponse{
				CACertPEM:     string(rogueCA.CertPEM),
				EnrollCertPEM: string(rogueTunnelCert.CertPEM),
			})
			return
		}
		roguePostCount.Add(1)
		var req tunnel.EnrollRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		forgedCert, _, _ := pki.SignNodeClientCSR(rogueCA, []byte(req.CSRPEM), "agent-forged")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(tunnel.EnrollResponse{
			NodeID:      99,
			NodeName:    "forged",
			AgentID:     "agent-forged",
			CACertPEM:   string(rogueCA.CertPEM),
			NodeCertPEM: string(forgedCert),
		})
	}))
	rogueSrv.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{outerCert},
	}
	rogueSrv.StartTLS()
	defer rogueSrv.Close()

	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr:   "wss://" + rogueSrv.Listener.Addr().String() + "/agent/tunnel",
		Token:        "l7-join-token",
		CASHA256:     internalCAFP,
		OuterRootCAs: outerRoots,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fingerprint mismatch")
	assert.Zero(t, roguePostCount.Load(), "rogue proxy must never receive POST /agent/enroll or join token")
}

func TestBoundedListenerRejectsExcessStreamsWithoutKillingTunnel(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	connectedCh := make(chan tunnel.SessionInfo, 4)
	disconnectedCh := make(chan struct{}, 4)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		} else {
			select {
			case disconnectedCh <- struct{}{}:
			default:
			}
		}
	})

	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, _ string) (int64, error) {
		return 55, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	holdCh := make(chan struct{})
	var closeHold sync.Once
	releaseHold := func() { closeHold.Do(func() { close(holdCh) }) }
	inHandler := make(chan struct{}, 4)
	closedConns := make(chan struct{}, 8)
	customSrv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		ConnState: func(_ net.Conn, st http.ConnState) {
			if st == http.StateClosed {
				select {
				case closedConns <- struct{}{}:
				default:
				}
			}
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/hold" {
				inHandler <- struct{}{}
				<-holdCh
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}),
	}

	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		MaxStreams:        2,
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, func(ctx context.Context, ln net.Listener) error {
			errCh := make(chan error, 1)
			go func() { errCh <- customSrv.Serve(ln) }()
			select {
			case serr := <-errCh:
				return serr
			case <-ctx.Done():
				_ = customSrv.Close()
				return <-errCh
			}
		})
	}()
	defer func() {
		releaseHold()
		stopCli()
		<-cliDone
	}()

	select {
	case <-connectedCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for tunnel connection")
	}

	hc := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return reg.DialContext(ctx, 55)
			},
		},
	}

	// Occupy both allowed streams concurrently.
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://tunnel.internal/hold", nil)
			resp, rerr := hc.Do(req)
			if resp != nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
			assert.NoError(t, rerr)
		}()
	}
	for range 2 {
		select {
		case <-inHandler:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for held handlers")
		}
	}

	// A 3rd concurrent stream exceeds MaxStreams=2 and MUST fail cleanly WITHOUT disconnecting the tunnel.
	req3, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://tunnel.internal/fast", nil)
	resp3, err3 := hc.Do(req3)
	if resp3 != nil {
		_ = resp3.Body.Close()
	}
	require.Error(t, err3, "3rd concurrent stream should be rejected when MaxStreams=2 is full")

	// Tunnel session must still be alive (no disconnect triggered!).
	select {
	case <-disconnectedCh:
		t.Fatal("hitting MaxStreams must NOT tear down the reverse tunnel session")
	case <-time.After(100 * time.Millisecond):
	}
	info, ok := reg.GetSessionInfo(55)
	require.True(t, ok && info.Connected)

	// Release held streams and wait for both server-side boundedConn streams to close
	// (releasing BoundedListener's semaphore) before verifying subsequent requests succeed.
	releaseHold()
	wg.Wait()
	for range 2 {
		select {
		case <-closedConns:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for held server connections to close")
		}
	}

	req4, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://tunnel.internal/fast", nil)
	resp4, err4 := hc.Do(req4)
	require.NoError(t, err4)
	defer func() { _ = resp4.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp4.StatusCode)
}

func TestDirectMTLSAllowsDefaultTunnelServerCNAndRejectsLegacyNodeCert(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err)
	agentCK, err := pki.IssueNodeClientCert(ca, "agent-san-test")
	require.NoError(t, err)

	// 1. Server cert issued WITHOUT 127.0.0.1 IP SAN (e.g. 0.0.0.0 listen without public URL),
	//    only having DefaultTunnelServerCN ("waygated-tunnel"). Direct mTLS MUST succeed.
	tunnelOnlyCK, err := pki.IssueTunnelServerCert(ca, nil, nil)
	require.NoError(t, err)

	connectedCh := make(chan tunnel.SessionInfo, 2)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		}
	})
	addr, stopSrv, srvDone := startTunnelServer(t, ca, tunnelOnlyCK, reg, func(_ context.Context, _ string) (int64, error) {
		return 61, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	agentSrv := newTestTunnelAgentServer(t)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
	}()
	defer func() {
		stopCli()
		<-cliDone
	}()

	select {
	case info := <-connectedCh:
		assert.Equal(t, int64(61), info.NodeID)
	case <-time.After(5 * time.Second):
		t.Fatal("expected direct mTLS to accept internal-CA waygated-tunnel cert even without endpoint IP SAN")
	}

	// 2. A compromised legacy node cert (CN="other-node", NO 127.0.0.1 SAN and NO waygated-tunnel SAN)
	//    MUST be rejected even though it is signed by the same internal CA!
	rogueNodeCK, err := pki.IssueNodeCert(ca, "other-node", []netip.Addr{netip.MustParseAddr("198.51.100.99")}, nil)
	require.NoError(t, err)

	reg2 := tunnel.NewRegistry(nil, nil)
	addr2, stopSrv2, srvDone2 := startTunnelServer(t, ca, rogueNodeCK, reg2, func(_ context.Context, _ string) (int64, error) {
		return 62, nil
	}, nil)
	defer func() {
		stopSrv2()
		<-srvDone2
	}()

	var failCount atomic.Int32
	cli2, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr2,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
		OnDisconnected: func(derr error) {
			if derr != nil {
				failCount.Add(1)
			}
		},
	})
	require.NoError(t, err)

	cli2Ctx, stopCli2 := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer stopCli2()
	_ = cli2.Run(cli2Ctx, agentSrv.ServeTunnel)
	assert.Positive(t, failCount.Load(), "client must reject internal-CA cert lacking endpoint SAN and waygated-tunnel SAN")
	_, ok := reg2.GetSessionInfo(62)
	assert.False(t, ok)
}

func TestTriggerReconnectRecyclesImmediatelyWithoutWaitingBackoff(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	var connects atomic.Int32
	connectedCh := make(chan int32, 4)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, _ tunnel.SessionInfo) {
		if connected {
			connectedCh <- connects.Add(1)
		}
	})

	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, _ string) (int64, error) {
		return 88, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	agentSrv := newTestTunnelAgentServer(t)
	// Deliberately huge InitialBackoff (10s) to prove TriggerReconnect bypasses error backoff.
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    10 * time.Second,
		MaxBackoff:        30 * time.Second,
	})
	require.NoError(t, err)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
	}()
	defer func() {
		stopCli()
		<-cliDone
	}()

	select {
	case <-connectedCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for initial connection")
	}

	start := time.Now()
	cli.TriggerReconnect()
	select {
	case n := <-connectedCh:
		assert.Equal(t, int32(2), n)
		assert.Less(t, time.Since(start), 2*time.Second, "TriggerReconnect must reconnect immediately without waiting 10s backoff")
	case <-time.After(3 * time.Second):
		t.Fatal("TriggerReconnect did not reconnect immediately")
	}
}

func TestEnrollHostileInputsRejected(t *testing.T) {
	ca, srvCK, _ := setupTunnelPKI(t)
	reg := tunnel.NewRegistry(nil, nil)
	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg,
		func(_ context.Context, _ string) (int64, error) { return 1, nil },
		func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if err := pki.ValidateECDSACSR([]byte(req.CSRPEM)); err != nil {
				return nil, http.StatusBadRequest, "invalid_csr", errors.New("invalid CSR")
			}
			return nil, http.StatusUnauthorized, "invalid_token", errors.New("invalid token")
		},
	)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	roots := x509.NewCertPool()
	roots.AddCert(ca.Cert)
	hc := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS13,
				RootCAs:    roots,
				ServerName: "127.0.0.1",
			},
		},
	}

	// 1. Oversized request body (>64 KiB) rejected with 400.
	bigBody := bytes.Repeat([]byte("A"), 70<<10)
	req1, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+addr+tunnel.PathEnroll, bytes.NewReader(bigBody))
	resp1, err := hc.Do(req1)
	require.NoError(t, err)
	_ = resp1.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp1.StatusCode)

	// 2. RSA CSR rejected with 400.
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	rsaDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "waygated"},
		DNSNames: []string{"waygated", "evil.example.com"},
	}, rsaKey)
	require.NoError(t, err)
	rsaPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: rsaDER})
	body2, _ := json.Marshal(tunnel.EnrollRequest{Token: "tok", CSRPEM: string(rsaPEM)})
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+addr+tunnel.PathEnroll, bytes.NewReader(body2))
	resp2, err := hc.Do(req2)
	require.NoError(t, err)
	_ = resp2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp2.StatusCode)

	// 3. Trailing JSON rejected with 400.
	req3, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+addr+tunnel.PathEnroll, bytes.NewBufferString(`{"token":"a","csr_pem":"b"}{"extra":1}`))
	resp3, err := hc.Do(req3)
	require.NoError(t, err)
	_ = resp3.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp3.StatusCode)
}

func TestDirectWSSAllowsDefaultTunnelServerCNAndRejectsOuterAndLegacyCerts(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err)
	agentCK, err := pki.IssueNodeClientCert(ca, "agent-wss-san")
	require.NoError(t, err)
	agentSrv := newTestTunnelAgentServer(t)

	// 1. Direct wss://<ip>:port against internal-CA server cert with ONLY DefaultTunnelServerCN
	//    (no 127.0.0.1 IP SAN, matching agent_tunnel_public_url unset) MUST succeed identically to tls://.
	tunnelOnlyCK, err := pki.IssueTunnelServerCert(ca, nil, nil)
	require.NoError(t, err)

	connectedCh := make(chan tunnel.SessionInfo, 2)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		}
	})
	addr, stopSrv, srvDone := startTunnelServer(t, ca, tunnelOnlyCK, reg, func(_ context.Context, _ string) (int64, error) {
		return 71, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "wss://" + addr + "/agent/tunnel",
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
	})
	require.NoError(t, err)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
	}()
	defer func() {
		stopCli()
		<-cliDone
	}()

	select {
	case info := <-connectedCh:
		assert.Equal(t, int64(71), info.NodeID)
		assert.Equal(t, tunnel.TransportWSS, info.Transport)
		assert.True(t, info.Connected)
	case <-time.After(5 * time.Second):
		t.Fatal("expected direct wss:// to accept internal-CA waygated-tunnel cert without endpoint IP SAN")
	}

	// 2. Internal-CA legacy node cert (neither 127.0.0.1 SAN nor DefaultTunnelServerCN) MUST be rejected on direct wss://.
	rogueInternalCK, err := pki.IssueNodeCert(ca, "other-node", []netip.Addr{netip.MustParseAddr("198.51.100.88")}, nil)
	require.NoError(t, err)
	assertDirectWSSRejected(t, ca, rogueInternalCK, agentCK, agentSrv, nil, 72)

	// 3. External/outer CA cert with DNSName == DefaultTunnelServerCN (but NOT 127.0.0.1) MUST be rejected:
	//    DefaultTunnelServerCN fallback is strictly limited to internalRoots, never outerRoots/system roots.
	outerCA, err := pki.InitCA(pki.WithCommonName("external-outer-ca"))
	require.NoError(t, err)
	outerTunnelCN, err := pki.IssueTunnelServerCert(outerCA, nil, nil)
	require.NoError(t, err)
	outerRoots := x509.NewCertPool()
	outerRoots.AddCert(outerCA.Cert)
	assertDirectWSSRejected(t, ca, outerTunnelCN, agentCK, agentSrv, outerRoots, 73)
}

func assertDirectWSSRejected(
	t *testing.T,
	ca *pki.CA,
	srvCK, agentCK *pki.CertKey,
	agentSrv interface {
		ServeTunnel(context.Context, net.Listener) error
	},
	outerRoots *x509.CertPool,
	nodeID int64,
) {
	t.Helper()
	reg := tunnel.NewRegistry(nil, nil)
	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, _ string) (int64, error) {
		return nodeID, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	var failCount atomic.Int32
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr:   "wss://" + addr + "/agent/tunnel",
		OuterRootCAs: outerRoots,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    50 * time.Millisecond,
		OnDisconnected: func(derr error) {
			if derr != nil {
				failCount.Add(1)
			}
		},
	})
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	_ = cli.Run(ctx, agentSrv.ServeTunnel)
	assert.Positive(t, failCount.Load(), "expected direct wss:// handshake to be rejected")
	_, ok := reg.GetSessionInfo(nodeID)
	assert.False(t, ok)
}

func TestExtractVerifiedAgentIdentityRejectsReservedControlPlaneCNs(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	// Direct unit checks on ExtractVerifiedAgentIdentity for reserved CNs.
	for _, reservedCN := range []string{pki.DefaultClientCN, pki.DefaultTunnelServerCN} {
		t.Run("rejects_"+reservedCN, func(t *testing.T) {
			leaf := &x509.Certificate{
				Subject:     pkix.Name{CommonName: reservedCN},
				DNSNames:    []string{reservedCN},
				ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
			}
			_, err := tunnel.ExtractVerifiedAgentIdentity(tls.ConnectionState{
				Version:        tls.VersionTLS13,
				VerifiedChains: [][]*x509.Certificate{{leaf}},
			})
			require.Error(t, err)
			assert.ErrorIs(t, err, pki.ErrUnauthorizedPeer)
		})
	}

	// Sanity check: normal agent cert succeeds.
	id, err := tunnel.ExtractVerifiedAgentIdentity(tls.ConnectionState{
		Version:        tls.VersionTLS13,
		VerifiedChains: [][]*x509.Certificate{{agentCK.Cert}},
	})
	require.NoError(t, err)
	assert.Equal(t, "agent-node-1", id)

	// Live mTLS handshake check: even a CA-signed cert with CN=DefaultTunnelServerCN + ClientAuth EKU
	// MUST be rejected by the tunnel server and never registered.
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(9001),
		Subject:      pkix.Name{CommonName: pki.DefaultTunnelServerCN},
		DNSNames:     []string{pki.DefaultTunnelServerCN},
		NotBefore:    now.Add(-time.Minute),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, &priv.PublicKey, ca.Key)
	require.NoError(t, err)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	reg := tunnel.NewRegistry(nil, nil)
	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, _ string) (int64, error) {
		return 99, nil
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	spoofTLS, err := pki.ClientTLSConfig(ca.CertPEM, certPEM, keyPEM, "127.0.0.1")
	require.NoError(t, err)
	spoofTLS.NextProtos = []string{tunnel.ALPNTunnel}
	conn, dialErr := tls.Dial("tcp", addr, spoofTLS)
	if dialErr == nil {
		buf := make([]byte, 1)
		_, readErr := conn.Read(buf)
		_ = conn.Close()
		require.Error(t, readErr)
	}
	assert.Empty(t, reg.ListSessions(), "reserved DefaultTunnelServerCN cert must never register a tunnel session")
}

func TestServerShutdownRaceWithConcurrentWSSUpgrades(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)
	agentSrv := newTestTunnelAgentServer(t)

	for iter := range 10 {
		reg := tunnel.NewRegistry(nil, nil)
		addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, _ string) (int64, error) {
			return int64(200 + iter), nil
		}, nil)

		cliCtx, stopCli := context.WithCancel(context.Background())
		var cliWG sync.WaitGroup
		for range 4 {
			cli, err := tunnel.NewClient(tunnel.ClientConfig{
				ServerAddr: "wss://" + addr + "/agent/tunnel",
				TLSProvider: func(serverName string) (*tls.Config, error) {
					return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
				},
				KeepAliveInterval: 5 * time.Second,
				InitialBackoff:    5 * time.Millisecond,
			})
			require.NoError(t, err)
			cliWG.Add(1)
			go func() {
				defer cliWG.Done()
				_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
			}()
		}

		// Cancel server right in the middle of concurrent WSS upgrade storms.
		time.Sleep(time.Duration(5+iter*3) * time.Millisecond)
		stopSrv()
		select {
		case <-srvDone:
		case <-time.After(5 * time.Second):
			stopCli()
			t.Fatalf("iteration %d: tunnel server did not shut down cleanly", iter)
		}
		stopCli()
		cliWG.Wait()
		assert.Empty(t, reg.ListSessions())
	}
}

func TestTunnelPerIPHandshakeLimitSeparatePoolsAndWSReadLimit(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	// 1. Configure tiny handshake pools (maxPending=4, maxPerIP=2) to verify:
	//    - A single IP cannot hold more than MaxPendingPerIP pending handshakes.
	//    - Filling direct mTLS pending handshakes does NOT starve WSS handshakes (separate pools).
	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:            ca.CertPEM,
		ServerCertPEM:        srvCK.CertPEM,
		ServerKeyPEM:         srvCK.KeyPEM,
		Registry:             reg,
		ResolveNode:          func(_ context.Context, _ string) (int64, error) { return 301, nil },
		HandshakeTimeout:     3 * time.Second,
		MaxPendingHandshakes: 4,
		MaxPendingPerIP:      2,
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	srvCtx, stopSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	defer func() {
		stopSrv()
		<-srvDone
	}()

	// Hold 2 raw TCP connections open without sending TLS ClientHello (saturates MaxPendingPerIP=2 for 127.0.0.1).
	stalled := make([]net.Conn, 2)
	for i := range stalled {
		c, derr := net.DialTimeout("tcp", addr, 2*time.Second)
		require.NoError(t, derr)
		stalled[i] = c
	}
	defer func() {
		for _, c := range stalled {
			if c != nil {
				_ = c.Close()
			}
		}
	}()
	// Give the accept loop a moment to park both stalled handshakes.
	time.Sleep(50 * time.Millisecond)

	// A 3rd raw connection from the same IP (127.0.0.1) MUST be closed immediately (per-IP cap enforced BEFORE global pool).
	third, err := net.DialTimeout("tcp", addr, 2*time.Second)
	require.NoError(t, err)
	_ = third.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	var b [1]byte
	_, readErr := third.Read(b[:])
	_ = third.Close()
	require.Error(t, readErr, "3rd pending handshake from same IP must be rejected immediately")

	// Release stalled connections and verify oversized (>64 KiB) pre-auth WebSocket frame is rejected BEFORE inner mTLS succeeds.
	for i, c := range stalled {
		_ = c.Close()
		stalled[i] = nil
	}
	time.Sleep(50 * time.Millisecond)

	outerTLS, err := pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	httpClient := &http.Client{
		Transport: &http.Transport{TLSClientConfig: outerTLS},
	}
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	wsConn, resp, err := websocket.Dial(dialCtx, "wss://"+addr+tunnel.PathTunnelWS, &websocket.DialOptions{
		HTTPClient: httpClient,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	require.NoError(t, err)
	defer func() { _ = wsConn.CloseNow() }()

	// Write a 96 KiB binary frame (> 64 KiB wsHandshakeReadLimit) before inner TLS handshake completes.
	oversized := bytes.Repeat([]byte{0x42}, 96<<10)
	_ = wsConn.Write(dialCtx, websocket.MessageBinary, oversized)
	_, _, wsReadErr := wsConn.Read(dialCtx)
	require.Error(t, wsReadErr, "oversized (>64 KiB) pre-auth WS frame must terminate connection")
	assert.Empty(t, reg.ListSessions())
}
