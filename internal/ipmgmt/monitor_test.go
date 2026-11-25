package ipmgmt

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// startEphemeralTLSServer spins up a local TLS listener with a runtime-generated
// ECDSA P-256 certificate valid for dnsNames (zero hardcoded PEMs).
func startEphemeralTLSServer(t *testing.T, dnsNames []string) (addr string, roots *x509.CertPool, receivedSNI func() []string, cleanup func()) {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ECDSA key: %v", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		t.Fatalf("generate serial: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: dnsNames[0]},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              dnsNames,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(cert)

	tlsCert := tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}

	var (
		mu   sync.Mutex
		snis []string
	)
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			snis = append(snis, hello.ServerName)
			mu.Unlock()
			return &tls.Config{
				MinVersion:   tls.VersionTLS12,
				Certificates: []tls.Certificate{tlsCert},
			}, nil
		},
	}

	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	if err != nil {
		t.Fatalf("tls.Listen: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				if tc, ok := c.(*tls.Conn); ok {
					_ = tc.Handshake()
				}
			}(conn)
		}
	}()

	getSNIs := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := make([]string, len(snis))
		copy(out, snis)
		return out
	}
	stop := func() {
		_ = ln.Close()
		wg.Wait()
	}
	return ln.Addr().String(), pool, getSNIs, stop
}

func TestNetProber_TCPAndTLSHandshakeIPv4AndIPv6(t *testing.T) {
	t.Parallel()

	tlsAddr, roots, getSNIs, stop := startEphemeralTLSServer(t, []string{"relay.example.com"})
	defer stop()

	var (
		mu    sync.Mutex
		dials []string
	)
	fixedNow := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	prober, err := NewNetProber(NetProberConfig{
		Timeout: 2 * time.Second,
		RootCAs: roots,
		Now:     func() time.Time { return fixedNow },
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			mu.Lock()
			dials = append(dials, network+"|"+address)
			mu.Unlock()
			var d net.Dialer
			return d.DialContext(ctx, "tcp", tlsAddr)
		},
	})
	if err != nil {
		t.Fatalf("NewNetProber: %v", err)
	}

	// IPv4 TLS/REALITY ClientHello probe.
	resV4 := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "198.51.100.10",
		Family: FamilyIPv4,
		Port:   443,
		SNI:    "relay.example.com",
	})
	if !resV4.OK {
		t.Fatalf("IPv4 TLS probe failed: %+v", resV4)
	}
	if resV4.Family != FamilyIPv4 || resV4.IP != "198.51.100.10" || resV4.Port != 443 {
		t.Errorf("unexpected IPv4 CheckResult metadata: %+v", resV4)
	}
	if !strings.Contains(resV4.Detail, "sni=relay.example.com") {
		t.Errorf("expected SNI in detail, got %q", resV4.Detail)
	}
	if !resV4.CheckedAt.Equal(fixedNow) {
		t.Errorf("CheckedAt = %v, want %v", resV4.CheckedAt, fixedNow)
	}

	// IPv6 TLS/REALITY ClientHello probe.
	resV6 := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "2001:db8::10",
		Family: FamilyIPv6,
		Port:   443,
		SNI:    "relay.example.com",
	})
	if !resV6.OK {
		t.Fatalf("IPv6 TLS probe failed: %+v", resV6)
	}
	if resV6.Family != FamilyIPv6 || resV6.IP != "2001:db8::10" {
		t.Errorf("unexpected IPv6 CheckResult metadata: %+v", resV6)
	}

	// Wrong SNI fails TLS certificate verification fail-closed.
	resWrongSNI := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "198.51.100.10",
		Port:   443,
		SNI:    "wrong.example.com",
	})
	if resWrongSNI.OK {
		t.Fatalf("expected wrong SNI probe to fail, got %+v", resWrongSNI)
	}
	if !strings.Contains(resWrongSNI.Detail, "tls handshake failed") {
		t.Errorf("unexpected wrong-SNI detail: %q", resWrongSNI.Detail)
	}

	// TCP-only probe (no SNI).
	resTCP := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "192.0.2.5",
		Port:   443,
	})
	if !resTCP.OK || resTCP.Detail != "tcp ok" {
		t.Fatalf("expected TCP-only probe ok, got %+v", resTCP)
	}

	// Verify real SNIs observed on the TLS server.
	snis := getSNIs()
	if len(snis) < 3 {
		t.Fatalf("expected >= 3 TLS ClientHello SNIs recorded, got %v", snis)
	}
	if snis[0] != "relay.example.com" || snis[1] != "relay.example.com" || snis[2] != "wrong.example.com" {
		t.Errorf("unexpected SNI sequence: %v", snis)
	}

	// Verify tcp4 and tcp6 dial routing.
	mu.Lock()
	gotDials := append([]string(nil), dials...)
	mu.Unlock()
	if gotDials[0] != "tcp4|198.51.100.10:443" || gotDials[1] != "tcp6|[2001:db8::10]:443" {
		t.Errorf("unexpected dial targets: %v", gotDials)
	}
}

func TestNetProber_FailuresTimeoutAndForbiddenIP(t *testing.T) {
	t.Parallel()

	// 1. Forbidden private IP rejected before dialing.
	dialCalled := false
	prober, err := NewNetProber(NetProberConfig{
		Timeout: 200 * time.Millisecond,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			dialCalled = true
			return nil, errors.New("should not dial forbidden IP")
		},
	})
	if err != nil {
		t.Fatalf("NewNetProber: %v", err)
	}
	resPriv := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "10.250.0.1",
		Port:   443,
		SNI:    "relay.example.com",
	})
	if resPriv.OK || dialCalled {
		t.Fatalf("forbidden IP must fail before dialing; res=%+v dialCalled=%v", resPriv, dialCalled)
	}

	// 2. Dial error reported cleanly.
	failProber, err := NewNetProber(NetProberConfig{
		Timeout: 200 * time.Millisecond,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
	})
	if err != nil {
		t.Fatalf("NewNetProber: %v", err)
	}
	resErr := failProber.Probe(context.Background(), ProbeTarget{
		NodeID: 2,
		IP:     "203.0.113.10",
		Port:   443,
		SNI:    "exit.example.com",
	})
	if resErr.OK || !strings.Contains(resErr.Detail, "tcp connect failed") {
		t.Fatalf("expected tcp connect failure, got %+v", resErr)
	}

	// 3. Stalled TCP server causes TLS handshake timeout cleanly.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		// Hold open without responding until client times out and closes.
		buf := make([]byte, 16)
		_, _ = conn.Read(buf)
		<-time.After(300 * time.Millisecond)
	}()
	defer func() {
		_ = ln.Close()
		<-done
	}()

	timeoutProber, err := NewNetProber(NetProberConfig{
		Timeout: 80 * time.Millisecond,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", ln.Addr().String())
		},
	})
	if err != nil {
		t.Fatalf("NewNetProber: %v", err)
	}
	resTimeout := timeoutProber.Probe(context.Background(), ProbeTarget{
		NodeID: 3,
		IP:     "198.51.100.33",
		Port:   443,
		SNI:    "relay.example.com",
	})
	if resTimeout.OK || !strings.Contains(resTimeout.Detail, "tls handshake failed") {
		t.Fatalf("expected TLS handshake timeout failure, got %+v", resTimeout)
	}
}

type fakeProber struct {
	mu      sync.Mutex
	results map[string]CheckResult
}

func (f *fakeProber) set(ip string, ok bool, detail string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.results == nil {
		f.results = make(map[string]CheckResult)
	}
	f.results[ip] = CheckResult{OK: ok, Detail: detail, RTTMs: 12}
}

func (f *fakeProber) Probe(_ context.Context, target ProbeTarget) CheckResult {
	f.mu.Lock()
	r, exists := f.results[target.IP]
	f.mu.Unlock()
	if !exists {
		r = CheckResult{OK: false, Detail: "no stub configured"}
	}
	r.NodeID = target.NodeID
	r.IP = target.IP
	r.Family = target.Family
	r.Port = target.Port
	r.CheckedAt = time.Now().UTC()
	return r
}

type memoryCheckStore struct {
	mu      sync.Mutex
	records []CheckResult
}

func (s *memoryCheckStore) RecordIPCheck(_ context.Context, result CheckResult) error {
	s.mu.Lock()
	s.records = append(s.records, result)
	s.mu.Unlock()
	return nil
}

func (s *memoryCheckStore) all() []CheckResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CheckResult, len(s.records))
	copy(out, s.records)
	return out
}

func TestMonitor_ConsecutiveFailuresDegradationAndRecovery(t *testing.T) {
	t.Parallel()

	fp := &fakeProber{}
	fp.set("198.51.100.10", false, "tcp timeout")
	fp.set("2001:db8::10", true, "tls 1.3 ok")

	store := &memoryCheckStore{}
	var (
		evMu   sync.Mutex
		events []DegradationEvent
	)

	mon, err := NewMonitor(MonitorConfig{
		Prober:           fp,
		Store:            store,
		FailureThreshold: 3,
		Concurrency:      4,
		OnDegradation: func(_ context.Context, ev DegradationEvent) {
			evMu.Lock()
			events = append(events, ev)
			evMu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("NewMonitor: %v", err)
	}

	nodes := []MonitoredNode{
		{
			ID:         10,
			Name:       "relay-1",
			PublicIPv4: "198.51.100.10",
			PublicIPv6: "2001:db8::10",
			Port:       443,
			SNI:        "relay.example.com",
			Enabled:    true,
		},
		{
			ID:         11,
			Name:       "disabled-node",
			PublicIPv4: "203.0.113.99",
			Enabled:    false,
		},
	}

	// Cycles 1 & 2: below threshold (3), no degradation event yet.
	for i := 1; i <= 2; i++ {
		res, err := mon.RunOnce(context.Background(), nodes)
		if err != nil {
			t.Fatalf("RunOnce #%d error: %v", i, err)
		}
		if len(res) != 2 {
			t.Fatalf("expected 2 results (disabled node skipped), got %d", len(res))
		}
		if got := mon.ConsecutiveFailures(10, "198.51.100.10"); got != i {
			t.Fatalf("cycle %d: consecutive failures = %d, want %d", i, got, i)
		}
		if got := mon.ConsecutiveFailures(10, "2001:db8::10"); got != 0 {
			t.Fatalf("cycle %d: healthy IPv6 failures = %d, want 0", i, got)
		}
		if mon.IsDegraded(10, "198.51.100.10") {
			t.Fatalf("cycle %d: should not be degraded before threshold", i)
		}
	}

	evMu.Lock()
	if len(events) != 0 {
		t.Fatalf("expected 0 events before threshold, got %+v", events)
	}
	evMu.Unlock()

	// Cycle 3: crosses threshold -> fires degradation event once.
	if _, err := mon.RunOnce(context.Background(), nodes); err != nil {
		t.Fatalf("RunOnce #3: %v", err)
	}
	if !mon.IsDegraded(10, "198.51.100.10") {
		t.Fatal("expected IPv4 to be degraded after 3 failures")
	}

	// Cycle 4: still failing -> counter increments to 4, no duplicate degradation alert.
	if _, err := mon.RunOnce(context.Background(), nodes); err != nil {
		t.Fatalf("RunOnce #4: %v", err)
	}
	if got := mon.ConsecutiveFailures(10, "198.51.100.10"); got != 4 {
		t.Fatalf("expected 4 consecutive failures, got %d", got)
	}

	evMu.Lock()
	if len(events) != 1 || !events[0].Degraded || events[0].ConsecutiveFailures != 3 || events[0].IP != "198.51.100.10" {
		t.Fatalf("unexpected degradation events after 4 failures: %+v", events)
	}
	evMu.Unlock()

	// Cycle 5: IPv4 recovers -> resets counter and emits recovery event.
	fp.set("198.51.100.10", true, "tls 1.3 ok")
	if _, err := mon.RunOnce(context.Background(), nodes); err != nil {
		t.Fatalf("RunOnce #5: %v", err)
	}
	if mon.IsDegraded(10, "198.51.100.10") || mon.ConsecutiveFailures(10, "198.51.100.10") != 0 {
		t.Fatal("expected degraded state and failure count cleared after recovery")
	}

	evMu.Lock()
	if len(events) != 2 || events[1].Degraded || events[1].ConsecutiveFailures != 0 {
		t.Fatalf("expected recovery event as second event, got %+v", events)
	}
	evMu.Unlock()

	if total := len(store.all()); total != 10 {
		t.Errorf("expected 10 persisted CheckResults (5 cycles * 2 IPs), got %d", total)
	}
}

func TestMonitor_RunPeriodicAndGracefulStop(t *testing.T) {
	t.Parallel()

	fp := &fakeProber{}
	fp.set("192.0.2.10", true, "tls 1.3 ok")
	store := &memoryCheckStore{}

	mon, err := NewMonitor(MonitorConfig{
		Prober:   fp,
		Store:    store,
		Interval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewMonitor: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Millisecond)
	defer cancel()

	err = mon.Run(ctx, func(_ context.Context) ([]MonitoredNode, error) {
		return []MonitoredNode{{
			ID:         1,
			Name:       "exit-1",
			PublicIPv4: "192.0.2.10",
			Enabled:    true,
		}}, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Monitor.Run returned %v, want context.DeadlineExceeded", err)
	}
	if got := len(store.all()); got < 2 {
		t.Fatalf("expected at least 2 periodic check records, got %d", got)
	}
}

func TestMonitor_CancelledContextDoesNotTriggerFalseDegradation(t *testing.T) {
	t.Parallel()

	fp := &fakeProber{}
	fp.set("192.0.2.10", false, "cancelled")
	store := &memoryCheckStore{}
	degradedCalled := false

	mon, err := NewMonitor(MonitorConfig{
		Prober:           fp,
		Store:            store,
		FailureThreshold: 1,
		OnDegradation: func(_ context.Context, _ DegradationEvent) {
			degradedCalled = true
		},
	})
	if err != nil {
		t.Fatalf("NewMonitor: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = mon.RunOnce(ctx, []MonitoredNode{{
		ID:         1,
		Name:       "relay-1",
		PublicIPv4: "192.0.2.10",
		Enabled:    true,
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if degradedCalled || mon.IsDegraded(1, "192.0.2.10") || len(store.all()) != 0 {
		t.Fatalf("cancelled context must not record bogus failures or degradation alerts")
	}
}
