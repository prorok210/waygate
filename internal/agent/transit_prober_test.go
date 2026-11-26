package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

func startTestTLSServer(t *testing.T, minVer, maxVer uint16) (string, *atomic.Value) {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	leaf, err := pki.IssueNodeCert(
		ca,
		"transit-exit",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"transit.example.com"},
	)
	require.NoError(t, err)
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)

	var seenSNI atomic.Value
	cfg := &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   minVer,
		MaxVersion:   maxVer,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			seenSNI.Store(hello.ServerName)
			return nil, nil
		},
	}

	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				if tc, ok := c.(*tls.Conn); ok {
					_ = tc.Handshake()
				}
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return ln.Addr().String(), &seenSNI
}

func TestActiveTransitProberSuccessFailureAndValidation(t *testing.T) {
	tls13Addr, seenSNI := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)
	tls12OnlyAddr, _ := startTestTLSServer(t, tls.VersionTLS12, tls.VersionTLS12)

	// Injectable DialContext routing RFC 5737 test-net targets to local test TLS listeners.
	prober := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 2 * time.Second,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			switch addr {
			case "198.51.100.20:443":
				return (&net.Dialer{}).DialContext(ctx, "tcp", tls13Addr)
			case "198.51.100.21:443":
				return (&net.Dialer{}).DialContext(ctx, "tcp", tls12OnlyAddr)
			case "[2001:db8::20]:8443":
				return (&net.Dialer{}).DialContext(ctx, "tcp", tls13Addr)
			default:
				return nil, errors.New("simulated connection refused")
			}
		},
	})

	ctx := context.Background()

	// 1. Successful IPv4 RFC 5737 TLS 1.3 handshake probe.
	resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "Transit.Example.COM",
		TimeoutSec: 3,
	})
	require.NoError(t, err)
	assert.True(t, resp.OK)
	assert.Empty(t, resp.Error)
	assert.GreaterOrEqual(t, resp.RTTMs, int64(0))
	gotSNI, _ := seenSNI.Load().(string)
	assert.Equal(t, "transit.example.com", gotSNI)

	// 2. Successful IPv6 RFC 3849 TLS 1.3 handshake probe with TimeoutSec clamped (> 10 -> 10).
	respV6, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:   "2001:db8::20",
		Port:       8443,
		SNI:        "transit.example.com",
		TimeoutSec: 99,
	})
	require.NoError(t, err)
	assert.True(t, respV6.OK)

	// 3. TLS 1.2-only server fails TLS 1.3 handshake -> OK=false with nil Go error.
	respTLS12, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "198.51.100.21",
		Port:     443,
		SNI:      "transit.example.com",
	})
	require.NoError(t, err)
	assert.False(t, respTLS12.OK)
	assert.NotEmpty(t, respTLS12.Error)

	// 4. TCP dial error -> OK=false with nil Go error.
	respDialFail, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "203.0.113.99",
		Port:     443,
		SNI:      "transit.example.com",
	})
	require.NoError(t, err)
	assert.False(t, respDialFail.OK)
	assert.Contains(t, respDialFail.Error, "connection refused")

	// 5. SSRF and invalid input rejection (fail-closed with ErrInvalidTransitProbeRequest).
	blockedIPs := []string{
		"",
		"example.com",
		"127.0.0.1",
		"::1",
		"::ffff:127.0.0.1",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"0.1.2.3",
		"192.0.0.1",
		"224.0.0.1",
		"240.0.0.1",
		"255.255.255.255",
		"::",
		"::192.0.2.1",
		"fc00::1",
		"fd00:db8::1",
		"fe80::1",
		"fe80::1%eth0",
		"ff02::1",
	}
	for _, badIP := range blockedIPs {
		_, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: badIP,
			Port:     443,
			SNI:      "transit.example.com",
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest, "TargetIP %q", badIP)
	}

	// Invalid ports.
	for _, badPort := range []int{-1, 0, 65536} {
		_, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: "198.51.100.20",
			Port:     badPort,
			SNI:      "transit.example.com",
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest, "Port %d", badPort)
	}

	// Invalid SNIs.
	for _, badSNI := range []string{
		"",
		"   ",
		"bad host.example.com",
		"bad\r\n.example.com",
		"198.51.100.20",
		".example.com",
		"example.com.",
		"-bad.example.com",
		"bad-.example.com",
		strings.Repeat("a", 254),
	} {
		_, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: "198.51.100.20",
			Port:     443,
			SNI:      badSNI,
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest, "SNI %q", badSNI)
	}

	// 6. AllowPrivateForTest permits loopback dialing for local integration tests.
	host, portStr, err := net.SplitHostPort(tls13Addr)
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	privProber := NewTransitProber(TransitProberConfig{AllowPrivateForTest: true})
	privResp, err := privProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: host,
		Port:     port,
		SNI:      "transit.example.com",
	})
	require.NoError(t, err)
	assert.True(t, privResp.OK)
}

func TestServerProbeTransitAndHealthCertExpiry(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	// 1. Server with TransitProber == nil returns HTTP 503 on POST /agent/v1/probe/transit.
	srvNoTransit, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "relay",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	require.NoError(t, err)
	reqBody := `{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com"}`
	rec503 := httptest.NewRecorder()
	srvNoTransit.Handler().ServeHTTP(rec503, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(reqBody)))
	assert.Equal(t, http.StatusServiceUnavailable, rec503.Code)

	// 2. Server with TransitProber + CertExpiryFn returns 200 on valid probe, 400 on SSRF/bad JSON, 405 on GET,
	//    and includes cert_expiry_days on GET /agent/v1/health.
	tls13Addr, _ := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)
	transitProber := NewTransitProber(TransitProberConfig{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			if addr == "198.51.100.20:443" {
				return (&net.Dialer{}).DialContext(ctx, "tcp", tls13Addr)
			}
			return nil, errors.New("connection refused")
		},
	})
	expiryDays := 42.25
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "relay",
		TLSConfig:     bundle.serverTLS,
		XrayManager:   xrayMgr,
		TransitProber: transitProber,
		CertExpiryFn: func() *float64 {
			v := expiryDays
			return &v
		},
	})
	require.NoError(t, err)

	// GET /agent/v1/health includes cert_expiry_days.
	recHealth := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, proto.PathHealth, nil))
	require.Equal(t, http.StatusOK, recHealth.Code)
	var healthResp proto.HealthResponse
	require.NoError(t, proto.DecodeStrict(recHealth.Body, &healthResp, 4096))
	require.NotNil(t, healthResp.CertExpiryDays)
	assert.InDelta(t, 42.25, *healthResp.CertExpiryDays, 1e-9)

	// POST /agent/v1/probe/transit succeeds with 200.
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(reqBody)))
	require.Equal(t, http.StatusOK, recOK.Code, "body=%s", recOK.Body.String())
	var probeResp proto.ProbeTransitResponse
	require.NoError(t, proto.DecodeStrict(recOK.Body, &probeResp, 4096))
	assert.True(t, probeResp.OK)

	// SSRF target returns HTTP 400.
	ssrfBody, err := json.Marshal(proto.ProbeTransitRequest{TargetIP: "127.0.0.1", Port: 443, SNI: "transit.example.com"})
	require.NoError(t, err)
	recSSRF := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSSRF, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(ssrfBody)))
	assert.Equal(t, http.StatusBadRequest, recSSRF.Code)

	// Unknown JSON field returns HTTP 400.
	recUnknown := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUnknown, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","evil":true}`)))
	assert.Equal(t, http.StatusBadRequest, recUnknown.Code)

	// GET returns HTTP 405.
	rec405 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec405, httptest.NewRequest(http.MethodGet, proto.PathProbeTransit, nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec405.Code)
}

func TestActiveTransitProber_TimeoutSecNotTruncatedByDefaultDialer(t *testing.T) {
	// 1. Default dialer must leave Timeout at 0 so probeCtx governs the entire dial+TLS timeout (up to 10s).
	d := defaultTransitDialer()
	require.NotNil(t, d)
	assert.Zero(t, d.Timeout)

	// 2. Request with TimeoutSec > 5 must propagate the full requested deadline (not capped at 5s),
	//    and values > 10 are clamped to 10s.
	var observedRem time.Duration
	prober := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 5 * time.Second,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Error("expected probeCtx to carry a deadline")
			} else {
				observedRem = time.Until(deadline)
			}
			return nil, errors.New("stop after recording deadline")
		},
	})

	resp8, err := prober.ProbeTransit(context.Background(), proto.ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 8,
	})
	require.NoError(t, err)
	assert.False(t, resp8.OK)
	assert.Greater(t, observedRem, 6*time.Second)
	assert.LessOrEqual(t, observedRem, 8*time.Second+100*time.Millisecond)

	resp99, err := prober.ProbeTransit(context.Background(), proto.ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 99,
	})
	require.NoError(t, err)
	assert.False(t, resp99.OK)
	assert.Greater(t, observedRem, 8*time.Second)
	assert.LessOrEqual(t, observedRem, 10*time.Second+100*time.Millisecond)

	// 3. With DialContext == nil and a short DefaultTimeout (100ms), a probe requesting
	//    TimeoutSec=2 against a local TLS 1.3 listener delaying handshake by 250ms must succeed.
	ca, err := pki.InitCA()
	require.NoError(t, err)
	leaf, err := pki.IssueNodeCert(ca, "slow-exit", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"transit.example.com"})
	require.NoError(t, err)
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			rawConn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				time.Sleep(250 * time.Millisecond)
				tc := tls.Server(c, &tls.Config{
					Certificates: []tls.Certificate{tlsCert},
					MinVersion:   tls.VersionTLS13,
				})
				_ = tc.SetDeadline(time.Now().Add(2 * time.Second))
				_ = tc.Handshake()
			}(rawConn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	defaultDialProber := NewTransitProber(TransitProberConfig{
		AllowPrivateForTest: true,
		DefaultTimeout:      100 * time.Millisecond,
	})
	slowResp, err := defaultDialProber.ProbeTransit(context.Background(), proto.ProbeTransitRequest{
		TargetIP:   host,
		Port:       port,
		SNI:        "transit.example.com",
		TimeoutSec: 2,
	})
	require.NoError(t, err)
	assert.True(t, slowResp.OK)
}
