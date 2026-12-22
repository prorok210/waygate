package tunnel_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/tunnel"
)

func TestReverseTunnelBidirectionalSubProxyMTLSAndWSS(t *testing.T) {
	for _, scheme := range []string{"tls", "wss"} {
		t.Run(scheme, func(t *testing.T) {
			runBidirectionalSubProxyCase(t, scheme)
		})
	}
}

func runBidirectionalSubProxyCase(t *testing.T, scheme string) {
	t.Helper()

	ca, srvCK, agentCK := setupTunnelPKI(t)
	caPool := x509.NewCertPool()
	require.True(t, caPool.AppendCertsFromPEM(ca.CertPEM))

	reg := tunnel.NewRegistry(nil, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()

	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCK.CertPEM,
		ServerKeyPEM:  srvCK.KeyPEM,
		Registry:      reg,
		ResolveNode: func(_ context.Context, agentID string) (int64, error) {
			if agentID == "agent-node-1" {
				return 42, nil
			}
			return 0, errors.New("unknown node")
		},
		SubProxyHandler: func(nodeID int64) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, "node=%d path=%s host=%s", nodeID, r.URL.Path, r.Host)
			})
		},
	})
	require.NoError(t, err)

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

	agentSrv := newTestTunnelAgentServer(t)
	cliConnected := make(chan string, 2)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr:   scheme + "://" + addr,
		OuterRootCAs: caPool,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		InitialBackoff: 50 * time.Millisecond,
		OnConnected: func(tr string) {
			select {
			case cliConnected <- tr:
			default:
			}
		},
	})
	require.NoError(t, err)

	// Offline DialSubProxy must fail deterministically before connecting.
	_, offErr := cli.DialSubProxy(context.Background())
	require.ErrorIs(t, offErr, tunnel.ErrNodeTunnelOffline)

	cliCtx, stopCli := context.WithCancel(context.Background())
	cliDone := make(chan struct{})
	go func() {
		defer close(cliDone)
		_ = cli.Run(cliCtx, agentSrv.ServeTunnel)
	}()

	select {
	case <-cliConnected:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for client-side reverse tunnel session activation")
	}

	require.Eventually(t, func() bool {
		info, ok := reg.GetSessionInfo(42)
		if !ok {
			return false
		}
		if scheme == "wss" {
			return info.Transport == tunnel.TransportWSS
		}
		return info.Transport == tunnel.TransportMTLS
	}, 5*time.Second, 20*time.Millisecond)

	// Bidirectional test: run CP->Agent RPC and Agent->CP sub proxy requests concurrently.
	httpClient := newSubProxyHTTPClient(cli)
	defer httpClient.CloseIdleConnections()

	cpAgentClient := newCPAgentClient(t, reg, 42)
	defer cpAgentClient.CloseIdleConnections()

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			req, rerr := http.NewRequestWithContext(
				context.Background(),
				http.MethodGet,
				fmt.Sprintf("http://mirror.example.com/sub/user-%d", idx),
				nil,
			)
			if !assert.NoError(t, rerr) {
				return
			}
			resp, derr := httpClient.Do(req)
			if !assert.NoError(t, derr) {
				return
			}
			defer func() { _ = resp.Body.Close() }()
			body, rberr := io.ReadAll(resp.Body)
			if assert.NoError(t, rberr) {
				assert.Equal(t, http.StatusOK, resp.StatusCode)
				assert.Equal(t, fmt.Sprintf("node=42 path=/sub/user-%d host=mirror.example.com", idx), string(body))
			}
		}(i)

		go func() {
			defer wg.Done()
			health, herr := cpAgentClient.Health(context.Background())
			if assert.NoError(t, herr) {
				assert.Equal(t, "0.9.9-test", health.AgentVersion)
			}
		}()
	}
	wg.Wait()

	// Closing client transitions back to offline and rejects DialSubProxy.
	stopCli()
	<-cliDone
	_, afterErr := cli.DialSubProxy(context.Background())
	require.ErrorIs(t, afterErr, tunnel.ErrNodeTunnelOffline)
}

func TestReverseTunnelSubProxyStreamLimitIsolation(t *testing.T) {
	ca, srvCK, agentCK := setupTunnelPKI(t)
	reg := tunnel.NewRegistry(nil, nil)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:                 ca.CertPEM,
		ServerCertPEM:             srvCK.CertPEM,
		ServerKeyPEM:              srvCK.KeyPEM,
		Registry:                  reg,
		MaxSubProxyStreamsPerNode: 2,
		ResolveNode: func(_ context.Context, _ string) (int64, error) {
			return 7, nil
		},
		SubProxyHandler: func(nodeID int64) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/hold" {
					started <- struct{}{}
					<-release
				}
				_, _ = fmt.Fprintf(w, "ok-%d-%s", nodeID, r.URL.Path)
			})
		},
	})
	require.NoError(t, err)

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

	agentSrv := newTestTunnelAgentServer(t)
	cliConnected := make(chan string, 2)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr:        "tls://" + addr,
		MaxReverseStreams: 10,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		InitialBackoff: 50 * time.Millisecond,
		OnConnected: func(tr string) {
			select {
			case cliConnected <- tr:
			default:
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

	select {
	case <-cliConnected:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for client-side reverse tunnel session activation")
	}

	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(7)
		return ok
	}, 5*time.Second, 20*time.Millisecond)

	httpClient := newSubProxyHTTPClient(cli)
	defer httpClient.CloseIdleConnections()

	// Saturate MaxSubProxyStreamsPerNode (2) with concurrent /hold requests.
	heldDone := make(chan error, 2)
	for range 2 {
		go func() {
			req, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://mirror.example.com/hold", nil)
			if rerr != nil {
				heldDone <- rerr
				return
			}
			resp, derr := httpClient.Do(req)
			if derr != nil {
				heldDone <- derr
				return
			}
			_ = resp.Body.Close()
			heldDone <- nil
		}()
	}
	<-started
	<-started

	// 3rd reverse stream is rejected by BoundedListener without breaking the session.
	extraClient := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return cli.DialSubProxy(ctx)
			},
		},
	}
	extraReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://mirror.example.com/fast", nil)
	require.NoError(t, err)
	extraResp, extraErr := extraClient.Do(extraReq)
	if extraResp != nil {
		_ = extraResp.Body.Close()
	}
	require.Error(t, extraErr, "over-limit reverse stream must be rejected")

	// Control-plane -> Agent RPC must still work over the same yamux session.
	cpAgentClient := newCPAgentClient(t, reg, 7)
	defer cpAgentClient.CloseIdleConnections()
	health, herr := cpAgentClient.Health(context.Background())
	require.NoError(t, herr)
	assert.Equal(t, "0.9.9-test", health.AgentVersion)

	// Releasing held streams allows subsequent reverse requests to succeed once the
	// server-side BoundedListener finishes closing the drained yamux streams.
	close(release)
	require.NoError(t, <-heldDone)
	require.NoError(t, <-heldDone)

	var okBody string
	require.Eventually(t, func() bool {
		okReq, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://mirror.example.com/healthz", nil)
		if rerr != nil {
			return false
		}
		okResp, derr := extraClient.Do(okReq)
		if derr != nil {
			return false
		}
		defer func() { _ = okResp.Body.Close() }()
		if okResp.StatusCode != http.StatusOK {
			return false
		}
		b, rberr := io.ReadAll(okResp.Body)
		if rberr != nil {
			return false
		}
		okBody = string(b)
		return true
	}, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, "ok-7-/healthz", okBody)
}

func newSubProxyHTTPClient(cli *tunnel.Client) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return cli.DialSubProxy(ctx)
			},
		},
	}
}

func newCPAgentClient(t *testing.T, reg *tunnel.Registry, nodeID int64) *proto.AgentClient {
	t.Helper()
	client, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, nodeID)
	}, 5*time.Second)
	require.NoError(t, err)
	return client
}

func startConnectedTunnelClient(
	t *testing.T,
	ca *pki.CA,
	agentCK *pki.CertKey,
	addr string,
	reg *tunnel.Registry,
	nodeID int64,
	maxReverseStreams int,
) *tunnel.Client {
	t.Helper()
	agentSrv := newTestTunnelAgentServer(t)
	connected := make(chan string, 2)
	cli, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr:        "tls://" + addr,
		MaxReverseStreams: maxReverseStreams,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, serverName)
		},
		InitialBackoff: 50 * time.Millisecond,
		OnConnected: func(tr string) {
			select {
			case connected <- tr:
			default:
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
	t.Cleanup(func() {
		stopCli()
		<-cliDone
	})

	select {
	case <-connected:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for tunnel client node %d", nodeID)
	}
	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(nodeID)
		return ok
	}, 5*time.Second, 20*time.Millisecond)
	return cli
}

func TestReverseTunnelSubProxyFloodIsolatesControlPlaneAndGlobalBudget(t *testing.T) {
	ca, srvCK, agent1CK := setupTunnelPKI(t)
	agent2CK, err := pki.IssueNodeClientCert(ca, "agent-node-2")
	require.NoError(t, err)

	reg := tunnel.NewRegistry(nil, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	started := make(chan struct{}, 8)
	release := make(chan struct{})
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:                 ca.CertPEM,
		ServerCertPEM:             srvCK.CertPEM,
		ServerKeyPEM:              srvCK.KeyPEM,
		Registry:                  reg,
		MaxStreamsPerNode:         16,
		MaxSubProxyStreamsPerNode: 4,
		MaxGlobalSubProxyStreams:  4,
		ResolveNode: func(_ context.Context, agentID string) (int64, error) {
			switch agentID {
			case "agent-node-1":
				return 101, nil
			case "agent-node-2":
				return 102, nil
			default:
				return 0, errors.New("unknown agent")
			}
		},
		SubProxyHandler: func(nodeID int64) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/hold" {
					started <- struct{}{}
					<-release
				}
				_, _ = fmt.Fprintf(w, "ok-%d", nodeID)
			})
		},
	})
	require.NoError(t, err)

	srvCtx, stopSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		stopSrv()
		<-srvDone
	})

	// Node 101 caps local SubProxy streams at 3 (fail-fast ErrStreamLimitReached);
	// Node 102 allows 6 locally so combined Node 101 + Node 102 saturate server global budget (4).
	cli1 := startConnectedTunnelClient(t, ca, agent1CK, ln.Addr().String(), reg, 101, 3)
	cli2 := startConnectedTunnelClient(t, ca, agent2CK, ln.Addr().String(), reg, 102, 6)

	http1 := newSubProxyHTTPClient(cli1)
	defer http1.CloseIdleConnections()
	http2 := newSubProxyHTTPClient(cli2)
	defer http2.CloseIdleConnections()

	heldDone := make(chan error, 4)
	launchHold := func(c *http.Client) {
		go func() {
			req, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://mirror.example.com/hold", nil)
			if rerr != nil {
				heldDone <- rerr
				return
			}
			resp, derr := c.Do(req)
			if derr != nil {
				heldDone <- derr
				return
			}
			_ = resp.Body.Close()
			heldDone <- nil
		}()
	}

	for range 3 {
		launchHold(http1)
	}
	for range 3 {
		<-started
	}

	// 1. Node 101's 4th DialSubProxy must fail FAST with ErrStreamLimitReached without blocking 5s.
	fastStart := time.Now()
	_, limitErr := cli1.DialSubProxy(context.Background())
	require.ErrorIs(t, limitErr, tunnel.ErrStreamLimitReached)
	assert.Less(t, time.Since(fastStart), 500*time.Millisecond)
	assert.GreaterOrEqual(t, cli1.SubProxyBudgetStats().Rejected, uint64(1))

	// 2. Hold 1 stream from Node 102 -> server global SubProxy budget (4/4) is now completely saturated.
	launchHold(http2)
	<-started
	assert.Equal(t, int64(4), srv.SubProxyBudgetStats().Active)

	// 3. Flood Node 102 with 6 excess SubProxy streams while concurrently hammering control-plane Health RPCs on BOTH nodes.
	var floodWG sync.WaitGroup
	floodErrs := make(chan error, 6)
	for range 6 {
		floodWG.Add(1)
		go func() {
			defer floodWG.Done()
			req, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://mirror.example.com/flood", nil)
			if rerr != nil {
				floodErrs <- rerr
				return
			}
			resp, derr := http2.Do(req)
			if resp != nil {
				_ = resp.Body.Close()
			}
			floodErrs <- derr
		}()
	}

	cp1 := newCPAgentClient(t, reg, 101)
	defer cp1.CloseIdleConnections()
	cp2 := newCPAgentClient(t, reg, 102)
	defer cp2.CloseIdleConnections()

	var rpcWG sync.WaitGroup
	for range 5 {
		for _, cp := range []*proto.AgentClient{cp1, cp2} {
			rpcWG.Add(1)
			go func(client *proto.AgentClient) {
				defer rpcWG.Done()
				rpcCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				health, herr := client.Health(rpcCtx)
				if assert.NoError(t, herr, "control-plane RPC must never be starved by SubProxy flood") {
					assert.Equal(t, "0.9.9-test", health.AgentVersion)
				}
			}(cp)
		}
	}
	rpcWG.Wait()
	floodWG.Wait()
	close(floodErrs)
	for ferr := range floodErrs {
		require.Error(t, ferr, "excess SubProxy stream beyond global budget must be rejected")
	}
	assert.GreaterOrEqual(t, srv.SubProxyBudgetStats().Rejected, uint64(1))

	// 4. Releasing held streams drains all budgets back to 0 active cleanly.
	close(release)
	for range 4 {
		require.NoError(t, <-heldDone)
	}
	require.Eventually(t, func() bool {
		return cli1.SubProxyBudgetStats().Active == 0 &&
			cli2.SubProxyBudgetStats().Active == 0 &&
			srv.SubProxyBudgetStats().Active == 0
	}, 5*time.Second, 20*time.Millisecond)
}
