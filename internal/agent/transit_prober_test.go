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

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

func startTestTLSServer(t *testing.T, minVer, maxVer uint16) (string, *atomic.Value) {
	t.Helper()
	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	leaf, err := pki.IssueNodeCert(
		ca,
		"transit-exit",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"transit.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}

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
	if err != nil {
		t.Fatalf("tls.Listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				_ = c.(*tls.Conn).Handshake()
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
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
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
	if err != nil {
		t.Fatalf("ProbeTransit valid IPv4: %v", err)
	}
	if !resp.OK || resp.Error != "" || resp.RTTMs < 0 {
		t.Fatalf("unexpected success response: %+v", resp)
	}
	if gotSNI, _ := seenSNI.Load().(string); gotSNI != "transit.example.com" {
		t.Fatalf("server observed SNI %q, want transit.example.com", gotSNI)
	}

	// 2. Successful IPv6 RFC 3849 TLS 1.3 handshake probe with TimeoutSec clamped (> 10 -> 10).
	respV6, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:   "2001:db8::20",
		Port:       8443,
		SNI:        "transit.example.com",
		TimeoutSec: 99,
	})
	if err != nil {
		t.Fatalf("ProbeTransit valid IPv6: %v", err)
	}
	if !respV6.OK {
		t.Fatalf("expected IPv6 probe OK, got %+v", respV6)
	}

	// 3. TLS 1.2-only server fails TLS 1.3 handshake -> OK=false with nil Go error.
	respTLS12, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "198.51.100.21",
		Port:     443,
		SNI:      "transit.example.com",
	})
	if err != nil {
		t.Fatalf("expected nil Go error on TLS handshake failure, got %v", err)
	}
	if respTLS12.OK || respTLS12.Error == "" {
		t.Fatalf("expected OK=false with error for TLS 1.2 server, got %+v", respTLS12)
	}

	// 4. TCP dial error -> OK=false with nil Go error.
	respDialFail, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "203.0.113.99",
		Port:     443,
		SNI:      "transit.example.com",
	})
	if err != nil {
		t.Fatalf("expected nil Go error on dial failure, got %v", err)
	}
	if respDialFail.OK || !strings.Contains(respDialFail.Error, "connection refused") {
		t.Fatalf("unexpected dial failure response: %+v", respDialFail)
	}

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
		if _, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: badIP,
			Port:     443,
			SNI:      "transit.example.com",
		}); !errors.Is(err, ErrInvalidTransitProbeRequest) {
			t.Fatalf("TargetIP %q expected ErrInvalidTransitProbeRequest, got %v", badIP, err)
		}
	}

	// Invalid ports.
	for _, badPort := range []int{-1, 0, 65536} {
		if _, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: "198.51.100.20",
			Port:     badPort,
			SNI:      "transit.example.com",
		}); !errors.Is(err, ErrInvalidTransitProbeRequest) {
			t.Fatalf("Port %d expected ErrInvalidTransitProbeRequest, got %v", badPort, err)
		}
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
		if _, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: "198.51.100.20",
			Port:     443,
			SNI:      badSNI,
		}); !errors.Is(err, ErrInvalidTransitProbeRequest) {
			t.Fatalf("SNI %q expected ErrInvalidTransitProbeRequest, got %v", badSNI, err)
		}
	}

	// 6. AllowPrivateForTest permits loopback dialing for local integration tests.
	host, portStr, err := net.SplitHostPort(tls13Addr)
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}
	port, _ := strconv.Atoi(portStr)
	privProber := NewTransitProber(TransitProberConfig{AllowPrivateForTest: true})
	privResp, err := privProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: host,
		Port:     port,
		SNI:      "transit.example.com",
	})
	if err != nil || !privResp.OK {
		t.Fatalf("AllowPrivateForTest loopback probe failed: (%+v, %v)", privResp, err)
	}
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
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}

	// 1. Server with TransitProber == nil returns HTTP 503 on POST /agent/v1/probe/transit.
	srvNoTransit, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "relay",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	if err != nil {
		t.Fatalf("NewServer(nil transit): %v", err)
	}
	reqBody := `{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com"}`
	rec503 := httptest.NewRecorder()
	srvNoTransit.Handler().ServeHTTP(rec503, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(reqBody)))
	if rec503.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil TransitProber status = %d, want 503", rec503.Code)
	}

	// 2. Server with TransitProber + CertExpiryFn returns 200 on valid probe, 400 on SSRF/bad JSON, 405 on GET,
	//    and includes cert_expiry_days on GET /agent/v1/health.
	tls13Addr, _ := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)
	transitProber := NewTransitProber(TransitProberConfig{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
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
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// GET /agent/v1/health includes cert_expiry_days.
	recHealth := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, proto.PathHealth, nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", recHealth.Code)
	}
	var healthResp proto.HealthResponse
	if err := proto.DecodeStrict(recHealth.Body, &healthResp, 4096); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if healthResp.CertExpiryDays == nil || *healthResp.CertExpiryDays != 42.25 {
		t.Fatalf("CertExpiryDays = %v, want 42.25", healthResp.CertExpiryDays)
	}

	// POST /agent/v1/probe/transit succeeds with 200.
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(reqBody)))
	if recOK.Code != http.StatusOK {
		t.Fatalf("probe transit status = %d, want 200 (body=%s)", recOK.Code, recOK.Body.String())
	}
	var probeResp proto.ProbeTransitResponse
	if err := proto.DecodeStrict(recOK.Body, &probeResp, 4096); err != nil {
		t.Fatalf("decode probe transit: %v", err)
	}
	if !probeResp.OK {
		t.Fatalf("expected OK=true, got %+v", probeResp)
	}

	// SSRF target returns HTTP 400.
	ssrfBody, _ := json.Marshal(proto.ProbeTransitRequest{TargetIP: "127.0.0.1", Port: 443, SNI: "transit.example.com"})
	recSSRF := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSSRF, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(ssrfBody)))
	if recSSRF.Code != http.StatusBadRequest {
		t.Fatalf("SSRF target status = %d, want 400", recSSRF.Code)
	}

	// Unknown JSON field returns HTTP 400.
	recUnknown := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUnknown, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","evil":true}`)))
	if recUnknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", recUnknown.Code)
	}

	// GET returns HTTP 405.
	rec405 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec405, httptest.NewRequest(http.MethodGet, proto.PathProbeTransit, nil))
	if rec405.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET probe transit status = %d, want 405", rec405.Code)
	}
}

func TestActiveTransitProber_TimeoutSecNotTruncatedByDefaultDialer(t *testing.T) {
	// 1. Default dialer must leave Timeout at 0 so probeCtx governs the entire dial+TLS timeout (up to 10s).
	if d := defaultTransitDialer(); d == nil || d.Timeout != 0 {
		t.Fatalf("defaultTransitDialer().Timeout = %v, want 0", d.Timeout)
	}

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
	if err != nil || resp8.OK {
		t.Fatalf("unexpected probe(8s) result: (%+v, %v)", resp8, err)
	}
	if observedRem <= 6*time.Second || observedRem > 8*time.Second+100*time.Millisecond {
		t.Fatalf("TimeoutSec=8 remaining deadline = %v, want in (6s, 8s]", observedRem)
	}

	resp99, err := prober.ProbeTransit(context.Background(), proto.ProbeTransitRequest{
		TargetIP:   "198.51.100.20",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 99,
	})
	if err != nil || resp99.OK {
		t.Fatalf("unexpected probe(99s) result: (%+v, %v)", resp99, err)
	}
	if observedRem <= 8*time.Second || observedRem > 10*time.Second+100*time.Millisecond {
		t.Fatalf("TimeoutSec=99 clamped remaining deadline = %v, want in (8s, 10s]", observedRem)
	}

	// 3. With DialContext == nil and a short DefaultTimeout (100ms), a probe requesting
	//    TimeoutSec=2 against a local TLS 1.3 listener delaying handshake by 250ms must succeed.
	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	leaf, err := pki.IssueNodeCert(ca, "slow-exit", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"transit.example.com"})
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			rawConn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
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
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}
	port, _ := strconv.Atoi(portStr)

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
	if err != nil || !slowResp.OK {
		t.Fatalf("expected TimeoutSec=2 probe to outlive 100ms DefaultTimeout, got (%+v, %v)", slowResp, err)
	}
}
