package tunnel

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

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

func TestTunnelWSAuthenticatedReadLimitBounded(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 4<<20, wsAuthenticatedReadLimit)
	assert.Greater(t, wsAuthenticatedReadLimit, wsHandshakeReadLimit)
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
