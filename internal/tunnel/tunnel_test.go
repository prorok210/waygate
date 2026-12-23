package tunnel_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/tunnel"
)

func setupTunnelPKI(t *testing.T) (ca *pki.CA, srvCK *pki.CertKey, agentCK *pki.CertKey) {
	t.Helper()
	var err error
	ca, err = pki.InitCA()
	require.NoError(t, err)
	srvCK, err = pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	agentCK, err = pki.IssueNodeClientCert(ca, "agent-node-1")
	require.NoError(t, err)
	return ca, srvCK, agentCK
}

func newTestTunnelAgentServer(t *testing.T) *agent.Server {
	t.Helper()
	procDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "stat"), []byte("cpu  100 0 100 800 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "meminfo"), []byte("MemTotal:        1048576 kB\nMemAvailable:     524288 kB\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("0.25 0.20 0.15 1/100 123\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "uptime"), []byte("86400.75 170000.00\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(procDir, "net"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "net", "dev"), []byte("Inter-|   Receive\n face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n  eth0: 1000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0\n"), 0o600))

	noneMgr := agent.NewNoneCoreManager()
	srv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		AgentVersion: "0.9.9-test",
		CoreManager:  noneMgr,
		SysMetrics: agent.NewSysMetricsCollector(agent.SysMetricsConfig{
			ProcRoot: procDir,
			DiskPath: procDir,
		}),
	})
	require.NoError(t, err)
	return srv
}

func startTunnelServer(
	t *testing.T,
	ca *pki.CA,
	srvCK *pki.CertKey,
	reg *tunnel.Registry,
	resolve tunnel.NodeResolver,
	enroll tunnel.EnrollHandler,
) (addr string, cancel context.CancelFunc, done <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:          ca.CertPEM,
		ServerCertPEM:      srvCK.CertPEM,
		ServerKeyPEM:       srvCK.KeyPEM,
		Registry:           reg,
		ResolveNode:        resolve,
		EnrollHandler:      enroll,
		KeepAliveInterval:  5 * time.Second,
		EnrollRateLimitMin: 5,
	})
	require.NoError(t, err)

	ctx, cancelFn := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		_ = srv.Serve(ctx, ln)
	}()
	return ln.Addr().String(), cancelFn, doneCh
}

func TestReverseTunnelMTLSAndConcurrentRPCs(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	connectedCh := make(chan tunnel.SessionInfo, 4)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		}
	})

	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, agentID string) (int64, error) {
		if agentID == "agent-node-1" {
			return 42, nil
		}
		return 0, errors.New("unknown agent")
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
		assert.Equal(t, int64(42), info.NodeID)
		assert.Equal(t, "agent-node-1", info.AgentID)
		assert.Equal(t, tunnel.TransportMTLS, info.Transport)
		assert.True(t, info.Connected)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for reverse tunnel connection")
	}

	agentClient, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, 42)
	}, 5*time.Second)
	require.NoError(t, err)
	defer agentClient.CloseIdleConnections()

	// Concurrent requests over a single yamux reverse tunnel.
	const workers = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, herr := agentClient.Health(context.Background())
			if herr != nil {
				errs <- herr
				return
			}
			if h.AgentVersion != "0.9.9-test" || h.CoreType != "none" {
				errs <- errors.New("unexpected health payload")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}

	// HostInfo and Metrics also work seamlessly over the reverse tunnel.
	hostInfo, err := agentClient.GetHostInfo(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, hostInfo.OS)

	metricsResp, err := agentClient.Metrics(context.Background())
	require.NoError(t, err)
	assert.NotZero(t, metricsResp.Timestamp)
}

func TestReverseTunnelWSSWithEndToEndMTLS(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	connectedCh := make(chan tunnel.SessionInfo, 4)
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, info tunnel.SessionInfo) {
		if connected {
			select {
			case connectedCh <- info:
			default:
			}
		}
	})

	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, agentID string) (int64, error) {
		if agentID == "agent-node-1" {
			return 77, nil
		}
		return 0, errors.New("unknown agent")
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	agentSrv := newTestTunnelAgentServer(t)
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
		assert.Equal(t, int64(77), info.NodeID)
		assert.Equal(t, tunnel.TransportWSS, info.Transport)
		assert.True(t, info.Connected)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for WSS reverse tunnel connection")
	}

	agentClient, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, 77)
	}, 5*time.Second)
	require.NoError(t, err)
	defer agentClient.CloseIdleConnections()

	health, err := agentClient.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "0.9.9-test", health.AgentVersion)
}

func TestReverseTunnelRejectsImpersonationAndUntrustedCerts(t *testing.T) {
	ca, srvCK, _ := setupTunnelPKI(t)
	otherCA, err := pki.InitCA(pki.WithCommonName("attacker-ca"))
	require.NoError(t, err)

	attackerCK, err := pki.IssueNodeClientCert(otherCA, "agent-node-1")
	require.NoError(t, err)
	cpCK, err := pki.IssueClientCert(ca) // CN="waygated" must be rejected as an agent
	require.NoError(t, err)
	node2CK, err := pki.IssueNodeClientCert(ca, "agent-node-2")
	require.NoError(t, err)

	reg := tunnel.NewRegistry(nil, nil)
	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg, func(_ context.Context, agentID string) (int64, error) {
		switch agentID {
		case "agent-node-1":
			return 1, nil
		case "agent-node-2":
			return 2, nil
		default:
			return 0, errors.New("unknown")
		}
	}, nil)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	// 1. Untrusted CA cert fails TLS handshake.
	untrustedTLS, err := pki.ClientTLSConfig(ca.CertPEM, attackerCK.CertPEM, attackerCK.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	untrustedTLS.NextProtos = []string{tunnel.ALPNTunnel}
	conn, dialErr := tls.Dial("tcp", addr, untrustedTLS)
	if dialErr == nil {
		// TLS 1.3 sends alert post-handshake; reading must fail.
		buf := make([]byte, 1)
		_, readErr := conn.Read(buf)
		_ = conn.Close()
		require.Error(t, readErr)
	}
	_, ok := reg.GetSessionInfo(1)
	assert.False(t, ok, "untrusted cert must never register node 1")

	// 2. Control-plane "waygated" cert cannot impersonate an agent.
	cpTLS, err := pki.ClientTLSConfig(ca.CertPEM, cpCK.CertPEM, cpCK.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	cpTLS.NextProtos = []string{tunnel.ALPNTunnel}
	conn2, dialErr2 := tls.Dial("tcp", addr, cpTLS)
	if dialErr2 == nil {
		buf := make([]byte, 1)
		_, readErr := conn2.Read(buf)
		_ = conn2.Close()
		require.Error(t, readErr)
	}
	assert.Empty(t, reg.ListSessions())

	// 3. Node 2 cert can ONLY register node 2, never node 1.
	agentSrv := newTestTunnelAgentServer(t)
	cli2, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, node2CK.CertPEM, node2CK.KeyPEM, serverName)
		},
		InitialBackoff: 50 * time.Millisecond,
	})
	require.NoError(t, err)
	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli2.Run(cliCtx, agentSrv.ServeTunnel)
	}()
	defer func() {
		stopCli()
		<-cliDone
	}()

	require.Eventually(t, func() bool {
		_, connected := reg.GetSessionInfo(2)
		return connected
	}, 3*time.Second, 20*time.Millisecond)
	_, node1Connected := reg.GetSessionInfo(1)
	assert.False(t, node1Connected, "node 2 cert must never attach to node 1")
}

func TestReverseTunnelAutoReconnectAfterServerRestart(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)

	// Bind fixed port so we can restart the server on the same address.
	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln1.Addr().String()

	reg1 := tunnel.NewRegistry(nil, nil)
	srv1, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:         ca.CertPEM,
		ServerCertPEM:     srvCK.CertPEM,
		ServerKeyPEM:      srvCK.KeyPEM,
		Registry:          reg1,
		ResolveNode:       func(_ context.Context, _ string) (int64, error) { return 9, nil },
		KeepAliveInterval: 5 * time.Second,
	})
	require.NoError(t, err)

	ctx1, cancel1 := context.WithCancel(context.Background())
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		_ = srv1.Serve(ctx1, ln1)
	}()

	var connectCount atomic.Int32
	agentSrv := newTestTunnelAgentServer(t)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    40 * time.Millisecond,
		MaxBackoff:        100 * time.Millisecond,
		OnConnected: func(_ string) {
			connectCount.Add(1)
		},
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

	// Wait for first connection on both server registry and client callback.
	require.Eventually(t, func() bool {
		_, ok := reg1.GetSessionInfo(9)
		return ok && connectCount.Load() >= 1
	}, 3*time.Second, 20*time.Millisecond)

	// Simulate waygated restart: shut down srv1, then start srv2 on the same address.
	cancel1()
	<-done1

	ln2, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	reg2 := tunnel.NewRegistry(nil, nil)
	srv2, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:         ca.CertPEM,
		ServerCertPEM:     srvCK.CertPEM,
		ServerKeyPEM:      srvCK.KeyPEM,
		Registry:          reg2,
		ResolveNode:       func(_ context.Context, _ string) (int64, error) { return 9, nil },
		KeepAliveInterval: 5 * time.Second,
	})
	require.NoError(t, err)
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		_ = srv2.Serve(ctx2, ln2)
	}()
	defer func() {
		cancel2()
		<-done2
	}()

	require.Eventually(t, func() bool {
		_, ok := reg2.GetSessionInfo(9)
		return ok && connectCount.Load() >= 2
	}, 4*time.Second, 20*time.Millisecond)

	client2, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg2.DialContext(ctx, 9)
	}, 5*time.Second)
	require.NoError(t, err)
	defer client2.CloseIdleConnections()

	h, err := client2.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "0.9.9-test", h.AgentVersion)
}

func TestRegistryAtomicReplacementPreventsStaleUnregister(t *testing.T) {
	reg := tunnel.NewRegistry(nil, nil)

	s1 := &tunnel.Session{}
	s2 := &tunnel.Session{}
	tok1 := reg.Register(10, "agent-10", tunnel.TransportMTLS, "198.51.100.1", s1)
	tok2 := reg.Register(10, "agent-10", tunnel.TransportMTLS, "198.51.100.2", s2)
	assert.NotEqual(t, tok1, tok2)

	// Stale session cleanup must NOT remove replacement session.
	removed := reg.Unregister(10, tok1)
	assert.False(t, removed)

	// Closing by current token succeeds.
	removed2 := reg.Unregister(10, tok2)
	assert.True(t, removed2)
}

func TestEnrollmentPinnedTLSAndRateLimit(t *testing.T) {
	ca, srvCK, _ := setupTunnelPKI(t)
	otherCA, err := pki.InitCA()
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)

	var burned atomic.Bool
	reg := tunnel.NewRegistry(nil, nil)
	addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg,
		func(_ context.Context, _ string) (int64, error) { return 1, nil },
		func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != "good-token" || !burned.CompareAndSwap(false, true) {
				return nil, http.StatusUnauthorized, "invalid_token", errors.New("invalid or expired join token")
			}
			certPEM, _, serr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), "agent-enrolled-1")
			if serr != nil {
				return nil, http.StatusBadRequest, "invalid_csr", serr
			}
			return &tunnel.EnrollResponse{
				NodeID:      1,
				NodeName:    "edge-1",
				AgentID:     "agent-enrolled-1",
				CACertPEM:   string(ca.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	)
	defer func() {
		stopSrv()
		<-srvDone
	}()

	// 1. Wrong CA fingerprint must fail closed before burning the token.
	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + addr,
		Token:      "good-token",
		CASHA256:   pki.CertFingerprintSHA256(otherCA.Cert),
		NodeName:   "edge-1",
	})
	require.Error(t, err)
	assert.False(t, burned.Load(), "MITM/wrong fingerprint must fail before token is sent")

	// 2. Valid enrollment succeeds and returns verified bundle.
	res, err := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + addr,
		Token:      "good-token",
		CASHA256:   caFP,
		NodeName:   "edge-1",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), res.NodeID)
	assert.Equal(t, "agent-enrolled-1", res.AgentID)
	assert.NotEmpty(t, res.NodeKeyPEM)

	// 3. Reusing the burned token is rejected.
	_, err = tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
		ServerAddr: "tls://" + addr,
		Token:      "good-token",
		CASHA256:   caFP,
		NodeName:   "edge-1",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")

	// 4. Exceeding per-IP enrollment rate limit triggers HTTP 429.
	var gotRateLimited bool
	for range 10 {
		_, rerr := tunnel.Enroll(context.Background(), tunnel.EnrollClientConfig{
			ServerAddr: "tls://" + addr,
			Token:      "bad-token",
			CASHA256:   caFP,
		})
		if rerr != nil && assert.Contains(t, rerr.Error(), "HTTP") {
			if errors.Is(rerr, context.Canceled) {
				break
			}
			if len(rerr.Error()) > 0 && containsStr(rerr.Error(), "429") {
				gotRateLimited = true
				break
			}
		}
	}
	assert.True(t, gotRateLimited, "expected enrollment rate limit HTTP 429")
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexStr(s, sub) >= 0)
}

func indexStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestTunnelServerShutdownWaitGroupRace(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)
	clientTLS, err := pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, "localhost")
	require.NoError(t, err)

	// Repeatedly race concurrent incoming TLS/WSS dials against Serve() context cancellation
	// to verify s.closing prevents wg.Add concurrently with wg.Wait under -race.
	for range 8 {
		reg := tunnel.NewRegistry(nil, nil)
		addr, stopSrv, srvDone := startTunnelServer(t, ca, srvCK, reg,
			func(_ context.Context, _ string) (int64, error) { return 1, nil },
			nil,
		)

		var dialWG sync.WaitGroup
		startCh := make(chan struct{})
		for range 8 {
			dialWG.Add(1)
			go func() {
				defer dialWG.Done()
				<-startCh
				d := tls.Dialer{
					NetDialer: &net.Dialer{Timeout: 500 * time.Millisecond},
					Config:    clientTLS.Clone(),
				}
				conn, derr := d.DialContext(context.Background(), "tcp", addr)
				if derr != nil {
					return
				}
				_, _ = conn.Write([]byte("GET /ws/agent HTTP/1.1\r\nHost: localhost\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==\r\n\r\n"))
				time.Sleep(5 * time.Millisecond)
				_ = conn.Close()
			}()
		}

		close(startCh)
		time.Sleep(2 * time.Millisecond)
		stopSrv()

		select {
		case <-srvDone:
		case <-time.After(3 * time.Second):
			require.FailNow(t, "tunnel.Server.Serve hung during concurrent shutdown")
		}
		dialWG.Wait()
	}
}

func TestRandomStableReconnectJitterBounds(t *testing.T) {
	t.Parallel()

	ca, srvCK, agentCK := setupTunnelPKI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()

	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:         ca.CertPEM,
		ServerCertPEM:     srvCK.CertPEM,
		ServerKeyPEM:      srvCK.KeyPEM,
		Registry:          reg,
		ResolveNode:       func(_ context.Context, _ string) (int64, error) { return 42, nil },
		KeepAliveInterval: 5 * time.Second,
	})
	require.NoError(t, err)

	srvCtx, stopSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()

	var reconnectedAt atomic.Int64
	var connected atomic.Int32
	agentSrv := newTestTunnelAgentServer(t)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: "tls://" + addr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		KeepAliveInterval:        5 * time.Second,
		InitialBackoff:           2 * time.Second, // large initial backoff proves stable jitter overrides it
		MaxBackoff:               3 * time.Second,
		StableSession:            15 * time.Millisecond,
		StableReconnectMaxJitter: 120 * time.Millisecond,
		OnConnected: func(_ string) {
			if connected.Add(1) == 2 {
				reconnectedAt.Store(time.Now().UnixNano())
			}
		},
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

	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(42)
		return ok && connected.Load() >= 1
	}, 2*time.Second, 10*time.Millisecond)
	time.Sleep(30 * time.Millisecond) // exceed StableSession

	droppedAt := time.Now()
	stopSrv()
	<-srvDone

	ln2, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	reg2 := tunnel.NewRegistry(nil, nil)
	srv2, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:         ca.CertPEM,
		ServerCertPEM:     srvCK.CertPEM,
		ServerKeyPEM:      srvCK.KeyPEM,
		Registry:          reg2,
		ResolveNode:       func(_ context.Context, _ string) (int64, error) { return 42, nil },
		KeepAliveInterval: 5 * time.Second,
	})
	require.NoError(t, err)
	srvCtx2, stopSrv2 := context.WithCancel(context.Background())
	defer stopSrv2()
	go func() { _ = srv2.Serve(srvCtx2, ln2) }()

	require.Eventually(t, func() bool {
		return connected.Load() >= 2
	}, 1*time.Second, 10*time.Millisecond)
	elapsed := time.Unix(0, reconnectedAt.Load()).Sub(droppedAt)
	assert.Less(t, elapsed, 800*time.Millisecond, "stable reconnect must use 0..StableReconnectMaxJitter rather than full InitialBackoff")
}
