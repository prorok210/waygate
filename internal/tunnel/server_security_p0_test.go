package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func newTestTunnelServerForSecurity(t *testing.T, enrollLimit int) *Server {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	srv, err := NewServer(ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		Registry:      NewRegistry(nil, nil),
		ResolveNode:   func(context.Context, string) (int64, error) { return 1, nil },
		EnrollHandler: func(context.Context, EnrollRequest, string) (*EnrollResponse, int, string, error) {
			return &EnrollResponse{}, http.StatusCreated, "", nil
		},
		EnrollRateLimitMin: enrollLimit,
		Clock:              func() time.Time { return time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	return srv
}

type frameBufferingConn struct {
	net.Conn
	mu     sync.Mutex
	buffer bool
	buf    bytes.Buffer
}

func (c *frameBufferingConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffer {
		return c.buf.Write(p)
	}
	return c.Conn.Write(p)
}

func (c *frameBufferingConn) setBuffering(enabled bool) {
	c.mu.Lock()
	c.buffer = enabled
	c.mu.Unlock()
}

func (c *frameBufferingConn) takeBuffered() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]byte(nil), c.buf.Bytes()...)
	c.buf.Reset()
	return out
}

func makeYamuxDiscardDataFrame(streamID, payloadLen uint32) []byte {
	frame := make([]byte, 12+payloadLen)
	// version=0, typeData=0, flags=0
	binary.BigEndian.PutUint32(frame[4:8], streamID)
	binary.BigEndian.PutUint32(frame[8:12], payloadLen)
	return frame
}

func TestTunnelWSAuthenticatedReadLimitEnforced(t *testing.T) {
	t.Parallel()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	agentCK, err := pki.IssueNodeClientCert(ca, "agent-ws-limit")
	require.NoError(t, err)

	reg := NewRegistry(nil, nil)
	srv, err := NewServer(ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		Registry:      reg,
		ResolveNode:   func(context.Context, string) (int64, error) { return 77, nil },
		Clock:         func() time.Time { return time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancelSrv()
		<-srvDone
	})

	dialAuthWS := func(t *testing.T) (*websocket.Conn, *frameBufferingConn, *tls.Conn, context.Context, context.CancelFunc) {
		t.Helper()
		outerTLS, tlsErr := pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, "127.0.0.1")
		require.NoError(t, tlsErr)
		httpClient := &http.Client{Transport: &http.Transport{TLSClientConfig: outerTLS}}
		dialCtx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
		wsConn, resp, dialErr := websocket.Dial(dialCtx, "wss://"+ln.Addr().String()+PathTunnelWS, &websocket.DialOptions{
			HTTPClient: httpClient,
		})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		require.NoError(t, dialErr)
		wsConn.SetReadLimit(wsAuthenticatedReadLimit)

		caPool := x509.NewCertPool()
		caPool.AddCert(ca.Cert)
		cliPair, pairErr := tls.X509KeyPair(agentCK.CertPEM, agentCK.KeyPEM)
		require.NoError(t, pairErr)
		bufConn := &frameBufferingConn{Conn: websocket.NetConn(dialCtx, wsConn, websocket.MessageBinary)}
		innerTLS := tls.Client(bufConn, &tls.Config{
			MinVersion:   tls.VersionTLS13,
			RootCAs:      caPool,
			ServerName:   pki.DefaultTunnelServerCN,
			Certificates: []tls.Certificate{cliPair},
		})
		require.NoError(t, innerTLS.HandshakeContext(dialCtx))
		require.Eventually(t, func() bool {
			return len(reg.ListSessions()) == 1
		}, 3*time.Second, 10*time.Millisecond)
		return wsConn, bufConn, innerTLS, dialCtx, dialCancel
	}

	// 1. After inner mTLS succeeds, a single 96 KiB WS frame (> 64 KiB handshake limit) is drained and the session stays alive.
	ws1, buf1, tls1, ctx1, cancel1 := dialAuthWS(t)
	defer cancel1()
	buf1.setBuffering(true)
	_, err = tls1.Write(makeYamuxDiscardDataFrame(99, 96<<10))
	require.NoError(t, err)
	singleFrame96K := buf1.takeBuffered()
	buf1.setBuffering(false)
	require.Greater(t, len(singleFrame96K), wsHandshakeReadLimit)
	require.NoError(t, ws1.Write(ctx1, websocket.MessageBinary, singleFrame96K))

	// Send a yamux ping (type=2, flags=flagSYN=1, opaque=42) and assert the pong proves the 96 KiB frame succeeded.
	pingFrame := [12]byte{0, 2, 0, 1, 0, 0, 0, 0, 0, 0, 0, 42}
	_, err = tls1.Write(pingFrame[:])
	require.NoError(t, err)
	var pong [12]byte
	require.NoError(t, tls1.SetReadDeadline(time.Now().Add(3*time.Second)))
	_, err = io.ReadFull(tls1, pong[:])
	require.NoError(t, err, "session must remain alive after a 96 KiB post-auth WS frame")
	assert.Equal(t, byte(2), pong[1])
	assert.Equal(t, uint32(42), binary.BigEndian.Uint32(pong[8:12]))
	assert.Len(t, reg.ListSessions(), 1)
	_ = ws1.CloseNow()
	require.Eventually(t, func() bool {
		return len(reg.ListSessions()) == 0
	}, 3*time.Second, 10*time.Millisecond)

	// 2. A single WS frame exceeding wsAuthenticatedReadLimit (4 MiB) MUST close with StatusMessageTooBig and drop the session.
	ws2, buf2, tls2, ctx2, cancel2 := dialAuthWS(t)
	defer cancel2()
	buf2.setBuffering(true)
	_, err = tls2.Write(makeYamuxDiscardDataFrame(99, wsAuthenticatedReadLimit))
	require.NoError(t, err)
	oversizedFrame := buf2.takeBuffered()
	buf2.setBuffering(false)
	require.Greater(t, len(oversizedFrame), wsAuthenticatedReadLimit)
	_ = ws2.Write(ctx2, websocket.MessageBinary, oversizedFrame)

	require.NoError(t, tls2.SetReadDeadline(time.Now().Add(3*time.Second)))
	var drain [64]byte
	var readErr error
	for readErr == nil {
		_, readErr = tls2.Read(drain[:])
	}
	require.Error(t, readErr)
	assert.Equal(t, websocket.StatusMessageTooBig, websocket.CloseStatus(readErr),
		"post-auth WS frame exceeding wsAuthenticatedReadLimit must close with StatusMessageTooBig")
	_ = ws2.CloseNow()
	require.Eventually(t, func() bool {
		return len(reg.ListSessions()) == 0
	}, 3*time.Second, 10*time.Millisecond)
}

func TestTunnelTrustedProxiesEmptySliceDisablesLoopbackTrust(t *testing.T) {
	t.Parallel()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)

	newSrv := func(trusted []netip.Prefix) *Server {
		srv, sErr := NewServer(ServerConfig{
			CACertPEM:        ca.CertPEM,
			ServerCertPEM:    srvCert.CertPEM,
			ServerKeyPEM:     srvCert.KeyPEM,
			Registry:         NewRegistry(nil, nil),
			ResolveNode:      func(context.Context, string) (int64, error) { return 1, nil },
			TrustProxyClient: true,
			TrustedProxies:   trusted,
		})
		require.NoError(t, sErr)
		return srv
	}

	req := httptest.NewRequest(http.MethodGet, "https://tunnel.example.com"+PathEnroll, nil)
	req.RemoteAddr = "127.0.0.1:4444"
	req.Header.Set("X-Forwarded-For", "198.51.100.99")

	// Explicit non-nil empty slice disables default loopback trust.
	disabledSrv := newSrv([]netip.Prefix{})
	assert.NotNil(t, disabledSrv.trustedProxies)
	assert.Empty(t, disabledSrv.trustedProxies)
	assert.Equal(t, "127.0.0.1", disabledSrv.clientIPFromRequest(req))

	disabledSrv.maxUnauthHTTPConns = 10
	disabledSrv.maxUnauthHTTPPerIP = 1
	c1 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1001}}
	c2 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1002}}
	disabledSrv.trackUnauthHTTPConn(c1, http.StateNew)
	disabledSrv.trackUnauthHTTPConn(c2, http.StateNew)
	assert.False(t, c1.closed)
	assert.True(t, c2.closed, "loopback must not be exempted when TrustedProxies is explicitly empty")

	// Nil slice preserves default loopback trust.
	defaultSrv := newSrv(nil)
	assert.Nil(t, defaultSrv.trustedProxies)
	assert.Equal(t, "198.51.100.99", defaultSrv.clientIPFromRequest(req))
}

func TestTunnelEnrollGetRateLimitAndConnectionClose(t *testing.T) {
	t.Parallel()
	srv := newTestTunnelServerForSecurity(t, 2)

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "https://tunnel.example.com"+PathEnroll, nil)
		req.RemoteAddr = "198.51.100.10:4444"
		rec := httptest.NewRecorder()
		srv.handleEnrollHTTP(rec, req)
		require.Equalf(t, http.StatusOK, rec.Code, "attempt %d", i+1)
		assert.Equal(t, "close", rec.Header().Get("Connection"))
	}

	reqLimited := httptest.NewRequest(http.MethodGet, "https://tunnel.example.com"+PathEnroll, nil)
	reqLimited.RemoteAddr = "198.51.100.10:4444"
	recLimited := httptest.NewRecorder()
	srv.handleEnrollHTTP(recLimited, reqLimited)
	assert.Equal(t, http.StatusTooManyRequests, recLimited.Code)
	assert.Equal(t, "close", recLimited.Header().Get("Connection"))
	assert.NotEmpty(t, recLimited.Header().Get("Retry-After"))

	// POST from a different IP still succeeds and sets Connection: close.
	reqPost := httptest.NewRequest(http.MethodPost, "https://tunnel.example.com"+PathEnroll, bytes.NewBufferString(`{}`))
	reqPost.RemoteAddr = "203.0.113.20:5555"
	recPost := httptest.NewRecorder()
	srv.handleEnrollHTTP(recPost, reqPost)
	assert.Equal(t, http.StatusCreated, recPost.Code)
	assert.Equal(t, "close", recPost.Header().Get("Connection"))
}

type stubAddrConn struct {
	net.Conn
	remote net.Addr
	closed bool
}

func (c *stubAddrConn) RemoteAddr() net.Addr { return c.remote }
func (c *stubAddrConn) Close() error {
	c.closed = true
	return nil
}

func TestTunnelUnauthHTTPConnCapAndHijackRelease(t *testing.T) {
	t.Parallel()
	srv := newTestTunnelServerForSecurity(t, 10)
	srv.maxUnauthHTTPConns = 2
	srv.maxUnauthHTTPPerIP = 2

	addr1 := &net.TCPAddr{IP: net.ParseIP("198.51.100.5"), Port: 10001}
	addr2 := &net.TCPAddr{IP: net.ParseIP("203.0.113.6"), Port: 10002}
	c1 := &stubAddrConn{remote: addr1}
	c2 := &stubAddrConn{remote: addr1}
	c3 := &stubAddrConn{remote: addr2}

	srv.trackUnauthHTTPConn(c1, http.StateNew)
	srv.trackUnauthHTTPConn(c2, http.StateNew)
	assert.False(t, c1.closed)
	assert.False(t, c2.closed)

	// 3rd concurrent unauthenticated connection exceeds global cap and is closed immediately.
	srv.trackUnauthHTTPConn(c3, http.StateNew)
	assert.True(t, c3.closed)

	// Hijacking c1 (authenticated WSS tunnel upgrade) releases its unauthenticated slot.
	srv.trackUnauthHTTPConn(c1, http.StateHijacked)
	c4 := &stubAddrConn{remote: addr2}
	srv.trackUnauthHTTPConn(c4, http.StateNew)
	assert.False(t, c4.closed)

	// Closing c2 releases its slot too.
	srv.trackUnauthHTTPConn(c2, http.StateClosed)
	srv.trackUnauthHTTPConn(c4, http.StateClosed)
	srv.unauthHTTPMu.Lock()
	assert.Empty(t, srv.unauthHTTPConns)
	assert.Empty(t, srv.unauthHTTPByIP)
	srv.unauthHTTPMu.Unlock()
}

func TestTunnelUnauthHTTPDistinctCapsAndTrustedProxyExemption(t *testing.T) {
	t.Parallel()
	srv := newTestTunnelServerForSecurity(t, 10)
	srv.maxUnauthHTTPConns = 3
	srv.maxUnauthHTTPPerIP = 1
	srv.trustProxyClient = true
	srv.trustedProxies = []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}

	// Untrusted IP hits per-IP cap (1) even while global slots (3) remain available.
	u1 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("198.51.100.5"), Port: 1001}}
	u2 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("198.51.100.5"), Port: 1002}}
	srv.trackUnauthHTTPConn(u1, http.StateNew)
	srv.trackUnauthHTTPConn(u2, http.StateNew)
	assert.False(t, u1.closed)
	assert.True(t, u2.closed, "untrusted IP must be capped at maxUnauthHTTPPerIP")

	// Trusted reverse proxy bypasses per-IP cap (1), filling remaining global slots up to 3.
	p1 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("10.250.0.2"), Port: 2001}}
	p2 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("10.250.0.2"), Port: 2002}}
	p3 := &stubAddrConn{remote: &net.TCPAddr{IP: net.ParseIP("10.250.0.2"), Port: 2003}}
	srv.trackUnauthHTTPConn(p1, http.StateNew)
	srv.trackUnauthHTTPConn(p2, http.StateNew)
	srv.trackUnauthHTTPConn(p3, http.StateNew)
	assert.False(t, p1.closed)
	assert.False(t, p2.closed)
	assert.True(t, p3.closed, "global cap must still bound total connections behind trusted proxy")

	srv.trackUnauthHTTPConn(u1, http.StateClosed)
	srv.trackUnauthHTTPConn(p1, http.StateClosed)
	srv.trackUnauthHTTPConn(p2, http.StateClosed)
	srv.unauthHTTPMu.Lock()
	assert.Empty(t, srv.unauthHTTPConns)
	assert.Empty(t, srv.unauthHTTPByIP)
	srv.unauthHTTPMu.Unlock()
}

func TestTunnelEnrollRealHTTPServerConnectionCloseAndLimit(t *testing.T) {
	t.Parallel()
	srv := newTestTunnelServerForSecurity(t, 1)
	hs := httptest.NewUnstartedServer(http.HandlerFunc(srv.handleEnrollHTTP))
	hs.Config.ConnState = srv.trackUnauthHTTPConn
	hs.Start()
	defer hs.Close()

	// Keep-alives enabled on client so resp.Close=true proves the server enforced Connection: close on the wire.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: false}}
	resp1, err := client.Get(hs.URL + PathEnroll)
	require.NoError(t, err)
	require.NoError(t, resp1.Body.Close())
	assert.Equal(t, http.StatusOK, resp1.StatusCode)
	assert.True(t, resp1.Close)

	resp2, err := client.Get(hs.URL + PathEnroll)
	require.NoError(t, err)
	require.NoError(t, resp2.Body.Close())
	assert.Equal(t, http.StatusTooManyRequests, resp2.StatusCode)
	assert.True(t, resp2.Close)
	assert.NotEmpty(t, resp2.Header.Get("Retry-After"))
}

func TestTunnelOuterTLSHandshakeTrustedProxyExemption(t *testing.T) {
	t.Parallel()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	agentCK, err := pki.IssueNodeClientCert(ca, "agent-proxy-hs")
	require.NoError(t, err)

	newServer := func(trustProxy bool, trusted []netip.Prefix, maxGlobal, maxPerIP int) (*Server, string, func()) {
		t.Helper()
		srv, sErr := NewServer(ServerConfig{
			CACertPEM:            ca.CertPEM,
			ServerCertPEM:        srvCert.CertPEM,
			ServerKeyPEM:         srvCert.KeyPEM,
			Registry:             NewRegistry(nil, nil),
			ResolveNode:          func(context.Context, string) (int64, error) { return 1, nil },
			TrustProxyClient:     trustProxy,
			TrustedProxies:       trusted,
			MaxPendingHandshakes: maxGlobal,
			MaxPendingPerIP:      maxPerIP,
			HandshakeTimeout:     3 * time.Second,
		})
		require.NoError(t, sErr)
		ln, lErr := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, lErr)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = srv.Serve(ctx, ln)
		}()
		return srv, ln.Addr().String(), func() {
			cancel()
			<-done
		}
	}

	// 1. Trusted proxy (127.0.0.1) bypasses maxPendingPerIP=4 while keeping global cap=8.
	srvTrusted, trustedAddr, stopTrusted := newServer(true, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, 8, 4)
	defer stopTrusted()

	// Pre-hold 6 concurrent slots via direct acquirePendingHandshake and verify the 7th & 8th succeed,
	// while the 9th hits the global cap (8).
	releases := make([]func(), 0, 8)
	for i := range 8 {
		rel, ok := srvTrusted.acquirePendingHandshake(srvTrusted.directHandshakeSem, "127.0.0.1", true)
		require.Truef(t, ok, "trusted proxy slot %d should succeed past per-IP cap 4", i+1)
		releases = append(releases, rel)
	}
	_, okOverGlobal := srvTrusted.acquirePendingHandshake(srvTrusted.directHandshakeSem, "127.0.0.1", true)
	assert.False(t, okOverGlobal, "global directHandshakeSem cap (8) must still apply to trusted proxies")
	for _, rel := range releases {
		rel()
	}

	// Also exercise real handleRawConn with 6 simultaneous stalled raw connections (proving no drop at 4)
	// followed by a 7th real mTLS probe handshake succeeding while the 6 are in flight.
	rawStalls := make([]net.Conn, 0, 6)
	for range 6 {
		c, derr := net.DialTimeout("tcp", trustedAddr, 2*time.Second)
		require.NoError(t, derr)
		rawStalls = append(rawStalls, c)
	}
	defer func() {
		for _, c := range rawStalls {
			_ = c.Close()
		}
	}()
	require.Eventually(t, func() bool {
		return len(srvTrusted.directHandshakeSem) == 6
	}, 2*time.Second, 10*time.Millisecond)

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, agentCK.CertPEM, agentCK.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	cliTLS.NextProtos = []string{ALPNTunnelProbe}
	probeConn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", trustedAddr, cliTLS)
	require.NoError(t, err, "7th handshake from trusted proxy must succeed while 6 handshakes are pending")
	var ack [1]byte
	require.NoError(t, probeConn.SetReadDeadline(time.Now().Add(2*time.Second)))
	_, err = io.ReadFull(probeConn, ack[:])
	require.NoError(t, err)
	assert.Equal(t, byte(1), ack[0])
	_ = probeConn.Close()

	// 2. Untrusted peer IP is still capped at maxPendingPerIP=4.
	srvUntrusted, untrustedAddr, stopUntrusted := newServer(true, []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}, 8, 4)
	defer stopUntrusted()

	untrustedStalls := make([]net.Conn, 0, 4)
	for range 4 {
		c, derr := net.DialTimeout("tcp", untrustedAddr, 2*time.Second)
		require.NoError(t, derr)
		untrustedStalls = append(untrustedStalls, c)
	}
	defer func() {
		for _, c := range untrustedStalls {
			_ = c.Close()
		}
	}()
	require.Eventually(t, func() bool {
		return len(srvUntrusted.directHandshakeSem) == 4
	}, 2*time.Second, 10*time.Millisecond)

	_, err = tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", untrustedAddr, cliTLS)
	require.Error(t, err, "5th concurrent handshake from untrusted peer must be rejected at maxPendingPerIP=4")
}
