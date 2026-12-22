package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func TestStrictDirectTLSPinningRejectsWebPKICertWithoutSendingToken(t *testing.T) {
	t.Parallel()

	realCA, err := pki.InitCA()
	require.NoError(t, err)
	realCAFP := pki.CertFingerprintSHA256(realCA.Cert)

	// Rogue server presents a certificate signed by a separate "public WebPKI" CA
	// that the client trusts via OuterRootCAs. Direct tls:// MUST reject it strictly
	// without ever sending the HTTP POST or join token.
	publicCA, err := pki.InitCA()
	require.NoError(t, err)
	rogueLeaf, err := pki.IssueNodeCert(publicCA, "rogue.example.com", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)

	rogueTLSCert, err := tls.X509KeyPair(rogueLeaf.CertPEM, rogueLeaf.KeyPEM)
	require.NoError(t, err)
	var receivedRequests atomic.Int32

	rogueSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		receivedRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	rogueSrv.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{rogueTLSCert},
	}
	rogueSrv.StartTLS()
	defer rogueSrv.Close()

	outerRoots := x509.NewCertPool()
	outerRoots.AddCert(publicCA.Cert)

	_, err = Enroll(context.Background(), EnrollClientConfig{
		ServerAddr:   "tls://" + rogueSrv.Listener.Addr().String(),
		Token:        "wgj_secret_must_never_be_sent_to_rogue",
		CASHA256:     realCAFP,
		OuterRootCAs: outerRoots,
		Timeout:      5 * time.Second,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "wss://")
	assert.Zero(t, receivedRequests.Load(), "direct tls:// enrollment must fail during TLS handshake before sending join token")
}

func TestWSSEnrollmentEncryptsTokenEndToEndThroughL7ProxyAndBlocksRogueProxy(t *testing.T) {
	t.Parallel()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)
	tunnelCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)

	const secretToken = "wgj_e2e_encrypted_wss_join_token_12345"
	reg := NewRegistry(nil, nil)
	srv, err := NewServer(ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: tunnelCert.CertPEM,
		ServerKeyPEM:  tunnelCert.KeyPEM,
		Registry:      reg,
		ResolveNode:   func(context.Context, string) (int64, error) { return 42, nil },
		EnrollHandler: func(_ context.Context, req EnrollRequest, _ string) (*EnrollResponse, int, string, error) {
			if req.Token != secretToken {
				return nil, http.StatusUnauthorized, "unauthorized", http.ErrNoCookie
			}
			certPEM, _, signErr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), "agent-wss-e2e")
			if signErr != nil {
				return nil, http.StatusBadRequest, "bad_request", signErr
			}
			return &EnrollResponse{
				NodeID:      42,
				NodeName:    "wss-node",
				AgentID:     "agent-wss-e2e",
				CACertPEM:   string(ca.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	defer cancelSrv()
	go func() { _ = srv.Serve(srvCtx, ln) }()
	defer func() { _ = ln.Close() }()

	// Stand up a public-CA L7 TLS proxy forwarding /agent/enroll to waygated,
	// inspecting every byte of every POST request body to verify the join token is encrypted.
	publicCA, err := pki.InitCA()
	require.NoError(t, err)
	proxyLeaf, err := pki.IssueNodeCert(publicCA, "proxy.example.com", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	proxyTLSCert, err := tls.X509KeyPair(proxyLeaf.CertPEM, proxyLeaf.KeyPEM)
	require.NoError(t, err)

	backendURL, err := url.Parse("https://" + ln.Addr().String())
	require.NoError(t, err)
	rp := httputil.NewSingleHostReverseProxy(backendURL)
	backendCAPool := x509.NewCertPool()
	backendCAPool.AddCert(ca.Cert)
	rp.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    backendCAPool,
			ServerName: pki.DefaultTunnelServerCN,
		},
	}

	var observedPostBodies [][]byte
	proxySrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			observedPostBodies = append(observedPostBodies, append([]byte(nil), raw...))
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		rp.ServeHTTP(w, r)
	}))
	proxySrv.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{proxyTLSCert},
	}
	proxySrv.StartTLS()
	defer proxySrv.Close()

	outerRoots := x509.NewCertPool()
	outerRoots.AddCert(publicCA.Cert)

	// 1. Honest L7 proxy succeeds and NEVER observes the plaintext join token.
	res, err := Enroll(context.Background(), EnrollClientConfig{
		ServerAddr:   "wss://" + proxySrv.Listener.Addr().String() + "/agent/tunnel",
		Token:        secretToken,
		CASHA256:     caFP,
		NodeName:     "wss-node",
		OuterRootCAs: outerRoots,
		Timeout:      5 * time.Second,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(42), res.NodeID)
	assert.Equal(t, "agent-wss-e2e", res.AgentID)
	require.Len(t, observedPostBodies, 1)
	assert.Contains(t, string(observedPostBodies[0]), `"encrypted_envelope"`)
	assert.NotContains(t, string(observedPostBodies[0]), secretToken, "L7 TLS proxy must NEVER observe plaintext WAYGATE_JOIN_TOKEN")

	// 2. Rogue L7 proxy with valid outer TLS cert serving a forged CA fails closed
	// during GET /agent/enroll before POST /agent/enroll is ever sent.
	var roguePosts atomic.Int32
	rogueCA, err := pki.InitCA()
	require.NoError(t, err)
	rogueServerCert, err := pki.IssueTunnelServerCert(rogueCA, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	rogueProxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			roguePosts.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ca_cert_pem":` + marshalJSONString(string(rogueCA.CertPEM)) + `,"enroll_cert_pem":` + marshalJSONString(string(rogueServerCert.CertPEM)) + `}`))
	}))
	rogueProxy.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{proxyTLSCert},
	}
	rogueProxy.StartTLS()
	defer rogueProxy.Close()

	_, err = Enroll(context.Background(), EnrollClientConfig{
		ServerAddr:   "wss://" + rogueProxy.Listener.Addr().String() + "/agent/tunnel",
		Token:        secretToken,
		CASHA256:     caFP,
		OuterRootCAs: outerRoots,
		Timeout:      5 * time.Second,
	})
	require.Error(t, err)
	assert.Zero(t, roguePosts.Load(), "rogue wss:// proxy must NEVER receive POST /agent/enroll or join token")
}

func TestTunnelRejectsRevokedClientCertificateSerialAndRespectsTrustedProxiesOnEnroll(t *testing.T) {
	t.Parallel()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	tunnelCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	clientCK, err := pki.IssueNodeClientCert(ca, "agent-revoked-1")
	require.NoError(t, err)
	revokedSerial := strings.ToLower(clientCK.Cert.SerialNumber.Text(16))

	reg := NewRegistry(nil, nil)
	var enrollIPs []string
	srv, err := NewServer(ServerConfig{
		CACertPEM:          ca.CertPEM,
		ServerCertPEM:      tunnelCert.CertPEM,
		ServerKeyPEM:       tunnelCert.KeyPEM,
		Registry:           reg,
		ResolveNode:        func(context.Context, string) (int64, error) { return 7, nil },
		EnrollRateLimitMin: 1,
		TrustProxyClient:   true,
		TrustedProxies:     []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
		IsCertRevoked: func(_ context.Context, serialHex string) (bool, error) {
			return serialHex == revokedSerial, nil
		},
		EnrollHandler: func(_ context.Context, _ EnrollRequest, remoteIP string) (*EnrollResponse, int, string, error) {
			enrollIPs = append(enrollIPs, remoteIP)
			return nil, http.StatusUnauthorized, "invalid_token", http.ErrNoCookie
		},
	})
	require.NoError(t, err)

	// 1. Revoked client certificate serial is rejected fail-closed on direct mTLS tunnel.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx, ln) }()
	defer func() { _ = ln.Close() }()

	caPool := x509.NewCertPool()
	caPool.AddCert(ca.Cert)
	cliPair, err := tls.X509KeyPair(clientCK.CertPEM, clientCK.KeyPEM)
	require.NoError(t, err)
	conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      caPool,
		ServerName:   pki.DefaultTunnelServerCN,
		Certificates: []tls.Certificate{cliPair},
		NextProtos:   []string{ALPNTunnel},
	})
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	// Server must close the connection immediately without registering node 7.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 16)
	_, readErr := conn.Read(buf)
	require.Error(t, readErr, "revoked client cert connection must be closed by server")
	_, connected := reg.GetSessionInfo(7)
	assert.False(t, connected, "revoked client cert must not register in tunnel registry")

	// 2. /agent/enroll honors trusted_proxies and IPv6 /64 bucketing (no "enroll:" prefix bug).
	req1 := httptest.NewRequest(http.MethodPost, "https://tunnel.example.com/agent/enroll", strings.NewReader(`{"token":"t","csr_pem":"x"}`))
	req1.RemoteAddr = "127.0.0.1:40001"
	req1.Header.Set("X-Real-IP", "2001:db8:abcd:1234::1")
	rec1 := httptest.NewRecorder()
	srv.handleEnrollHTTP(rec1, req1)
	assert.Equal(t, http.StatusUnauthorized, rec1.Code)
	require.Equal(t, []string{"2001:db8:abcd:1234::/64"}, enrollIPs)

	// Different host in same IPv6 /64 hits the 1/min rate limit!
	req2 := httptest.NewRequest(http.MethodPost, "https://tunnel.example.com/agent/enroll", strings.NewReader(`{"token":"t","csr_pem":"x"}`))
	req2.RemoteAddr = "127.0.0.1:40002"
	req2.Header.Set("X-Real-IP", "2001:db8:abcd:1234::9999")
	rec2 := httptest.NewRecorder()
	srv.handleEnrollHTTP(rec2, req2)
	assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
}

func marshalJSONString(s string) string {
	b, _ := io.ReadAll(strings.NewReader(s))
	repl := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)
	return `"` + repl.Replace(string(b)) + `"`
}
