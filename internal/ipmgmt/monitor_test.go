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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// startEphemeralTLSServer spins up a local TLS listener with a runtime-generated
// ECDSA P-256 certificate valid for dnsNames (zero hardcoded PEMs).
func startEphemeralTLSServer(t *testing.T, dnsNames []string) (addr string, roots *x509.CertPool, receivedSNI func() []string, cleanup func()) {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	require.NoError(t, err)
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
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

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
	require.NoError(t, err)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer func() { _ = c.Close() }()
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
	require.NoError(t, err)

	// IPv4 TLS/REALITY ClientHello probe.
	resV4 := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "198.51.100.10",
		Family: FamilyIPv4,
		Port:   443,
		SNI:    "relay.example.com",
	})
	require.True(t, resV4.OK, "IPv4 TLS probe failed: %+v", resV4)
	assert.Equal(t, FamilyIPv4, resV4.Family)
	assert.Equal(t, "198.51.100.10", resV4.IP)
	assert.Equal(t, 443, resV4.Port)
	assert.Contains(t, resV4.Detail, "sni=relay.example.com")
	assert.True(t, resV4.CheckedAt.Equal(fixedNow))

	// IPv6 TLS/REALITY ClientHello probe.
	resV6 := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "2001:db8::10",
		Family: FamilyIPv6,
		Port:   443,
		SNI:    "relay.example.com",
	})
	require.True(t, resV6.OK, "IPv6 TLS probe failed: %+v", resV6)
	assert.Equal(t, FamilyIPv6, resV6.Family)
	assert.Equal(t, "2001:db8::10", resV6.IP)

	// Wrong SNI fails TLS certificate verification fail-closed.
	resWrongSNI := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "198.51.100.10",
		Port:   443,
		SNI:    "wrong.example.com",
	})
	require.False(t, resWrongSNI.OK, "expected wrong SNI probe to fail")
	assert.Contains(t, resWrongSNI.Detail, "tls handshake failed")

	// TCP-only probe (no SNI).
	resTCP := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "192.0.2.5",
		Port:   443,
	})
	require.True(t, resTCP.OK)
	assert.Equal(t, "tcp ok", resTCP.Detail)

	// Verify real SNIs observed on the TLS server.
	snis := getSNIs()
	require.GreaterOrEqual(t, len(snis), 3)
	assert.Equal(t, []string{"relay.example.com", "relay.example.com", "wrong.example.com"}, snis[:3])

	// Verify tcp4 and tcp6 dial routing.
	mu.Lock()
	gotDials := append([]string(nil), dials...)
	mu.Unlock()
	require.GreaterOrEqual(t, len(gotDials), 2)
	assert.Equal(t, "tcp4|198.51.100.10:443", gotDials[0])
	assert.Equal(t, "tcp6|[2001:db8::10]:443", gotDials[1])
}

func TestNetProber_FailuresTimeoutAndForbiddenIP(t *testing.T) {
	t.Parallel()

	// 1. Forbidden private IP rejected before dialing.
	dialCalled := false
	prober, err := NewNetProber(NetProberConfig{
		Timeout: 200 * time.Millisecond,
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			dialCalled = true
			return nil, errors.New("should not dial forbidden IP")
		},
	})
	require.NoError(t, err)
	resPriv := prober.Probe(context.Background(), ProbeTarget{
		NodeID: 1,
		IP:     "10.250.0.1",
		Port:   443,
		SNI:    "relay.example.com",
	})
	assert.False(t, resPriv.OK)
	assert.False(t, dialCalled, "forbidden IP must fail before dialing")

	// 2. Dial error reported cleanly.
	failProber, err := NewNetProber(NetProberConfig{
		Timeout: 200 * time.Millisecond,
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
	})
	require.NoError(t, err)
	resErr := failProber.Probe(context.Background(), ProbeTarget{
		NodeID: 2,
		IP:     "203.0.113.10",
		Port:   443,
		SNI:    "exit.example.com",
	})
	assert.False(t, resErr.OK)
	assert.Contains(t, resErr.Detail, "tcp connect failed")

	// 3. Stalled TCP server causes TLS handshake timeout cleanly.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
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
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", ln.Addr().String())
		},
	})
	require.NoError(t, err)
	resTimeout := timeoutProber.Probe(context.Background(), ProbeTarget{
		NodeID: 3,
		IP:     "198.51.100.33",
		Port:   443,
		SNI:    "relay.example.com",
	})
	assert.False(t, resTimeout.OK)
	assert.Contains(t, resTimeout.Detail, "tls handshake failed")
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
	err     error
}

func (s *memoryCheckStore) RecordIPCheck(_ context.Context, result CheckResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.records = append(s.records, result)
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
	require.NoError(t, err)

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
		require.NoError(t, err)
		require.Len(t, res, 2, "disabled node must be skipped")
		assert.Equal(t, i, mon.ConsecutiveFailures(10, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(10, "2001:db8::10"))
		assert.False(t, mon.IsDegraded(10, "198.51.100.10"))
	}

	evMu.Lock()
	assert.Empty(t, events)
	evMu.Unlock()

	// Cycle 3: crosses threshold -> fires degradation event once.
	_, err = mon.RunOnce(context.Background(), nodes)
	require.NoError(t, err)
	assert.True(t, mon.IsDegraded(10, "198.51.100.10"))

	// Cycle 4: still failing -> counter increments to 4, no duplicate degradation alert.
	_, err = mon.RunOnce(context.Background(), nodes)
	require.NoError(t, err)
	assert.Equal(t, 4, mon.ConsecutiveFailures(10, "198.51.100.10"))

	evMu.Lock()
	require.Len(t, events, 1)
	assert.True(t, events[0].Degraded)
	assert.Equal(t, 3, events[0].ConsecutiveFailures)
	assert.Equal(t, "198.51.100.10", events[0].IP)
	evMu.Unlock()

	// Cycle 5: IPv4 recovers -> resets counter and emits recovery event.
	fp.set("198.51.100.10", true, "tls 1.3 ok")
	_, err = mon.RunOnce(context.Background(), nodes)
	require.NoError(t, err)
	assert.False(t, mon.IsDegraded(10, "198.51.100.10"))
	assert.Equal(t, 0, mon.ConsecutiveFailures(10, "198.51.100.10"))

	evMu.Lock()
	require.Len(t, events, 2)
	assert.False(t, events[1].Degraded)
	assert.Equal(t, 0, events[1].ConsecutiveFailures)
	evMu.Unlock()

	assert.Len(t, store.all(), 10)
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
	require.NoError(t, err)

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
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.GreaterOrEqual(t, len(store.all()), 2)
}

func TestMonitor_CancelledContextDoesNotTriggerFalseDegradation(t *testing.T) {
	t.Parallel()

	// MockProber with zero expectations verifies Probe is never called when ctx is already canceled.
	mockProber := NewMockProber(t)
	store := &memoryCheckStore{}
	degradedCalled := false

	mon, err := NewMonitor(MonitorConfig{
		Prober:           mockProber,
		Store:            store,
		FailureThreshold: 1,
		OnDegradation: func(_ context.Context, _ DegradationEvent) {
			degradedCalled = true
		},
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = mon.RunOnce(ctx, []MonitoredNode{{
		ID:         1,
		Name:       "relay-1",
		PublicIPv4: "192.0.2.10",
		Enabled:    true,
	}})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, degradedCalled, "canceled context must not fire degradation alerts")
	assert.False(t, mon.IsDegraded(1, "192.0.2.10"))
	assert.Empty(t, store.all(), "canceled context must not record bogus failures")
}

func TestMonitor_CheckNodeWithMockProberAndStoreError(t *testing.T) {
	t.Parallel()

	mockProber := NewMockProber(t)
	wantTarget := ProbeTarget{
		NodeID:   42,
		NodeName: "edge-42",
		IP:       "198.51.100.42",
		Family:   FamilyIPv4,
		Port:     DefaultProbePort,
		SNI:      "edge.example.com",
	}
	wantResult := CheckResult{
		NodeID: 42,
		IP:     "198.51.100.42",
		Family: FamilyIPv4,
		Port:   DefaultProbePort,
		OK:     true,
		RTTMs:  9,
		Detail: "tls 1.3 ok",
	}
	mockProber.EXPECT().Probe(mock.Anything, wantTarget).Return(wantResult).Once()

	storeErr := errors.New("sqlite write failed")
	store := &memoryCheckStore{err: storeErr}
	mon, err := NewMonitor(MonitorConfig{
		Prober: mockProber,
		Store:  store,
	})
	require.NoError(t, err)

	results, err := mon.CheckNode(context.Background(), MonitoredNode{
		ID:         42,
		Name:       "edge-42",
		PublicIPv4: "198.51.100.42",
		SNI:        "edge.example.com",
		Enabled:    true,
	})
	require.ErrorIs(t, err, storeErr)
	require.Len(t, results, 1)
	assert.Equal(t, wantResult, results[0])
}

type portAwareFakeProber struct {
	mu      sync.Mutex
	results map[ipFailureKey]CheckResult
	calls   []ProbeTarget
}

func (p *portAwareFakeProber) set(ip string, port int, ok bool, detail string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.results == nil {
		p.results = make(map[ipFailureKey]CheckResult)
	}
	p.results[ipFailureKey{ip: normalizeMonitorIP(ip), port: port}] = CheckResult{
		OK:     ok,
		Detail: detail,
		RTTMs:  5,
	}
}

func (p *portAwareFakeProber) Probe(_ context.Context, target ProbeTarget) CheckResult {
	p.mu.Lock()
	p.calls = append(p.calls, target)
	r, exists := p.results[ipFailureKey{ip: normalizeMonitorIP(target.IP), port: target.Port}]
	p.mu.Unlock()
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

func (p *portAwareFakeProber) probedTargets() []ProbeTarget {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]ProbeTarget, len(p.calls))
	copy(out, p.calls)
	return out
}

func TestMonitor_ChainAwareMultiPortIsolationAndDedup(t *testing.T) {
	t.Parallel()

	prober := &portAwareFakeProber{}
	prober.set("198.51.100.10", 443, true, "tls 1.3 ok")
	prober.set("198.51.100.10", 8445, false, "tcp timeout")
	prober.set("2001:db8::10", 443, true, "tls 1.3 ok")
	prober.set("2001:db8::10", 8445, true, "tls 1.3 ok")

	var (
		evMu   sync.Mutex
		events []DegradationEvent
	)
	store := &memoryCheckStore{}
	mon, err := NewMonitor(MonitorConfig{
		Prober:           prober,
		Store:            store,
		FailureThreshold: 3,
		Concurrency:      4,
		OnDegradation: func(_ context.Context, ev DegradationEvent) {
			evMu.Lock()
			events = append(events, ev)
			evMu.Unlock()
		},
	})
	require.NoError(t, err)

	node := MonitoredNode{
		ID:         10,
		Name:       "entry-multi",
		PublicIPv4: "198.51.100.10",
		PublicIPv6: "2001:0db8::10",
		Ports:      []int{8445, 443, 443, 0, -1, 70000},
		ChainAware: true,
		SNI:        "entry.example.com",
		Enabled:    true,
	}

	for cycle := 1; cycle <= 3; cycle++ {
		res, runErr := mon.RunOnce(context.Background(), []MonitoredNode{node})
		require.NoError(t, runErr)
		require.Len(t, res, 4, "expected deduplicated valid ports [443, 8445] across v4+v6")
		assert.Equal(t, cycle, mon.ConsecutiveFailures(10, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(10, "2001:db8::10"))
		assert.Equal(t, cycle == 3, mon.IsDegraded(10, "198.51.100.10"))
	}

	// Verify buildProbeTargets emits sorted deduplicated ports [443, 8445] only,
	// and concurrent probing hit each (ip, port) exactly once per cycle.
	targets := buildProbeTargets([]MonitoredNode{node})
	require.Len(t, targets, 4)
	assert.Equal(t, 443, targets[0].Port)
	assert.Equal(t, 443, targets[1].Port)
	assert.Equal(t, 8445, targets[2].Port)
	assert.Equal(t, 8445, targets[3].Port)

	calls := prober.probedTargets()
	require.Len(t, calls, 12)
	countsByPort := make(map[int]int)
	for _, c := range calls {
		countsByPort[c.Port]++
	}
	assert.Equal(t, map[int]int{443: 6, 8445: 6}, countsByPort)

	evMu.Lock()
	require.Len(t, events, 1)
	assert.True(t, events[0].Degraded)
	assert.Equal(t, 8445, events[0].Port)
	evMu.Unlock()

	// Recovery on 8445 emits recovery event and clears degradation.
	prober.set("198.51.100.10", 8445, true, "tls 1.3 ok")
	_, err = mon.RunOnce(context.Background(), []MonitoredNode{node})
	require.NoError(t, err)
	assert.False(t, mon.IsDegraded(10, "198.51.100.10"))
	assert.Equal(t, 0, mon.ConsecutiveFailures(10, "198.51.100.10"))

	evMu.Lock()
	require.Len(t, events, 2)
	assert.False(t, events[1].Degraded)
	assert.Equal(t, 8445, events[1].Port)
	evMu.Unlock()

	// Verify IPv6 canonicalization + ResetTarget clears all ports for (nodeID, ip).
	prober.set("2001:db8::10", 443, false, "timeout")
	prober.set("2001:db8::10", 8445, false, "timeout")
	for range 3 {
		_, err = mon.RunOnce(context.Background(), []MonitoredNode{node})
		require.NoError(t, err)
	}
	assert.True(t, mon.IsDegraded(10, "2001:db8::10"))
	assert.True(t, mon.IsDegraded(10, "2001:0db8::10"))
	mon.ResetTarget(10, "2001:db8::10")
	assert.False(t, mon.IsDegraded(10, "2001:0db8::10"))
	assert.Equal(t, 0, mon.ConsecutiveFailures(10, "2001:db8::10"))
}

func TestMonitor_ChainAwareZeroPortsTransitionsAndPruning(t *testing.T) {
	t.Parallel()

	prober := &portAwareFakeProber{}
	prober.set("198.51.100.10", 443, false, "closed")
	prober.set("198.51.100.10", 4443, false, "closed")
	prober.set("198.51.100.20", 443, false, "closed")

	mon, err := NewMonitor(MonitorConfig{
		Prober:           prober,
		FailureThreshold: 2,
	})
	require.NoError(t, err)

	// Idle/transit-only node with ChainAware=true and empty Ports emits 0 targets and 0 probes.
	idleNode1 := MonitoredNode{
		ID:         1,
		Name:       "transit-only",
		PublicIPv4: "198.51.100.10",
		Ports:      nil,
		ChainAware: true,
		Enabled:    true,
	}
	res, err := mon.RunOnce(context.Background(), []MonitoredNode{idleNode1})
	require.NoError(t, err)
	assert.Empty(t, res)
	assert.Empty(t, prober.probedTargets())
	assert.False(t, mon.IsDegraded(1, "198.51.100.10"))

	// Activate both node 1 (ports 443, 4443) and node 2 (port 443) and drive both to degraded.
	activeNode1 := MonitoredNode{
		ID:         1,
		Name:       "entry-1",
		PublicIPv4: "198.51.100.10",
		Ports:      []int{443, 4443},
		ChainAware: true,
		Enabled:    true,
	}
	activeNode2 := MonitoredNode{
		ID:         2,
		Name:       "entry-2",
		PublicIPv4: "198.51.100.20",
		Ports:      []int{443},
		ChainAware: true,
		Enabled:    true,
	}
	for range 2 {
		_, err = mon.RunOnce(context.Background(), []MonitoredNode{activeNode1, activeNode2})
		require.NoError(t, err)
	}
	require.True(t, mon.IsDegraded(1, "198.51.100.10"))
	require.Equal(t, 2, mon.ConsecutiveFailures(1, "198.51.100.10"))
	require.True(t, mon.IsDegraded(2, "198.51.100.20"))

	// Port change on node 1 (443 removed, 4443 kept) via ReconcileTargets:
	// 443 state is pruned, 4443 failure state stays intact, and node 2 is untouched.
	retargetedNode1 := activeNode1
	retargetedNode1.Ports = []int{4443}
	mon.ReconcileTargets([]MonitoredNode{retargetedNode1})
	assert.True(t, mon.IsDegraded(1, "198.51.100.10"))
	assert.Equal(t, 2, mon.ConsecutiveFailures(1, "198.51.100.10"))
	assert.True(t, mon.IsDegraded(2, "198.51.100.20"))

	// Transition active -> idle/transit-only via CheckNode: node 1 cleared synchronously, node 2 untouched.
	res, err = mon.CheckNode(context.Background(), idleNode1)
	require.NoError(t, err)
	assert.Empty(t, res)
	assert.False(t, mon.IsDegraded(1, "198.51.100.10"))
	assert.Equal(t, 0, mon.ConsecutiveFailures(1, "198.51.100.10"))
	assert.True(t, mon.IsDegraded(2, "198.51.100.20"), "CheckNode for node 1 must not touch node 2")

	// ResetNode clears node 2 completely.
	mon.ResetNode(2)
	assert.False(t, mon.IsDegraded(2, "198.51.100.20"))
	assert.Equal(t, 0, mon.ConsecutiveFailures(2, "198.51.100.20"))
}

func TestMonitor_CancelledContextDoesNotPruneState(t *testing.T) {
	t.Parallel()

	prober := &portAwareFakeProber{}
	prober.set("192.0.2.10", 443, false, "closed")
	mon, err := NewMonitor(MonitorConfig{
		Prober:           prober,
		FailureThreshold: 1,
	})
	require.NoError(t, err)

	_, err = mon.RunOnce(context.Background(), []MonitoredNode{{
		ID:         1,
		Name:       "relay-1",
		PublicIPv4: "192.0.2.10",
		Ports:      []int{443},
		ChainAware: true,
		Enabled:    true,
	}})
	require.NoError(t, err)
	require.True(t, mon.IsDegraded(1, "192.0.2.10"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = mon.RunOnce(ctx, []MonitoredNode{{
		ID:         1,
		Name:       "relay-1",
		PublicIPv4: "192.0.2.10",
		Ports:      nil,
		ChainAware: true,
		Enabled:    true,
	}})
	require.NoError(t, err)
	assert.True(t, mon.IsDegraded(1, "192.0.2.10"), "canceled context must not mutate failure state")
}

type blockingPortProber struct {
	mu      sync.Mutex
	results map[ipFailureKey]CheckResult
	omitRes bool
	started chan ProbeTarget
	release chan struct{}
}

func (p *blockingPortProber) Probe(_ context.Context, target ProbeTarget) CheckResult {
	if p.started != nil {
		p.started <- target
	}
	if p.release != nil {
		<-p.release
	}
	p.mu.Lock()
	r, exists := p.results[ipFailureKey{nodeID: target.NodeID, ip: normalizeMonitorIP(target.IP), port: target.Port}]
	omitPort := p.omitRes
	p.mu.Unlock()
	if !exists {
		r = CheckResult{OK: false, Detail: "no stub configured"}
	}
	r.NodeID = target.NodeID
	r.IP = target.IP
	r.Family = target.Family
	if !omitPort {
		r.Port = target.Port
	}
	r.CheckedAt = time.Now().UTC()
	return r
}

func TestMonitor_InFlightProbeFencedByReconcileAndReset(t *testing.T) {
	t.Parallel()

	t.Run("reconcile retires one port while keeping other port and node", func(t *testing.T) {
		t.Parallel()

		prober := &blockingPortProber{
			started: make(chan ProbeTarget, 4),
			release: make(chan struct{}),
			results: map[ipFailureKey]CheckResult{
				{nodeID: 1, ip: "198.51.100.10", port: 443}:  {OK: false, Detail: "443 failed"},
				{nodeID: 1, ip: "198.51.100.10", port: 4443}: {OK: true, Detail: "4443 ok"},
				{nodeID: 2, ip: "198.51.100.20", port: 443}:  {OK: false, Detail: "node2 failed"},
			},
		}
		store := &memoryCheckStore{}
		mon, err := NewMonitor(MonitorConfig{
			Prober:           prober,
			Store:            store,
			FailureThreshold: 1,
			Concurrency:      4,
		})
		require.NoError(t, err)

		node1 := MonitoredNode{
			ID: 1, Name: "entry-1", PublicIPv4: "198.51.100.10",
			Ports: []int{443, 4443}, ChainAware: true, Enabled: true,
		}
		node2 := MonitoredNode{
			ID: 2, Name: "entry-2", PublicIPv4: "198.51.100.20",
			Ports: []int{443}, ChainAware: true, Enabled: true,
		}

		type runResult struct {
			res []CheckResult
			err error
		}
		doneCh := make(chan runResult, 1)
		go func() {
			res, rErr := mon.RunOnce(context.Background(), []MonitoredNode{node1, node2})
			doneCh <- runResult{res: res, err: rErr}
		}()

		for range 3 {
			<-prober.started
		}

		// Retire :443 on node 1 while keeping :4443 on node 1 (and leaving node 2 untouched).
		node1Only4443 := node1
		node1Only4443.Ports = []int{4443}
		mon.ReconcileTargets([]MonitoredNode{node1Only4443})

		close(prober.release)
		got := <-doneCh
		require.NoError(t, got.err)

		assert.False(t, mon.IsDegraded(1, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(1, "198.51.100.10"))
		assert.True(t, mon.IsDegraded(2, "198.51.100.20"))
		assert.Equal(t, 1, mon.ConsecutiveFailures(2, "198.51.100.20"))

		persisted := store.all()
		require.Len(t, persisted, 2, "retired (node 1, :443) must not persist")
		require.Len(t, got.res, 2)
		for _, r := range persisted {
			assert.False(t, r.NodeID == 1 && r.Port == 443, "stale :443 check must not be persisted")
		}
	})

	t.Run("reconcile idle then re-add before probe finishes stays fenced", func(t *testing.T) {
		t.Parallel()

		prober := &blockingPortProber{
			started: make(chan ProbeTarget, 2),
			release: make(chan struct{}),
			results: map[ipFailureKey]CheckResult{
				{nodeID: 1, ip: "198.51.100.10", port: 443}: {OK: false, Detail: "closed"},
			},
		}
		store := &memoryCheckStore{}
		mon, err := NewMonitor(MonitorConfig{
			Prober:           prober,
			Store:            store,
			FailureThreshold: 1,
		})
		require.NoError(t, err)

		active := MonitoredNode{
			ID: 1, Name: "entry-1", PublicIPv4: "198.51.100.10",
			Ports: []int{443}, ChainAware: true, Enabled: true,
		}
		idle := active
		idle.Ports = nil

		doneCh := make(chan []CheckResult, 1)
		go func() {
			res, rErr := mon.CheckNode(context.Background(), active)
			assert.NoError(t, rErr)
			doneCh <- res
		}()

		<-prober.started
		mon.ReconcileTargets([]MonitoredNode{idle})
		mon.ReconcileTargets([]MonitoredNode{active})
		close(prober.release)

		res := <-doneCh
		assert.Empty(t, res)
		assert.Empty(t, store.all())
		assert.False(t, mon.IsDegraded(1, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(1, "198.51.100.10"))
	})

	t.Run("ResetTarget fences only reset IP while other IP records", func(t *testing.T) {
		t.Parallel()

		prober := &blockingPortProber{
			started: make(chan ProbeTarget, 4),
			release: make(chan struct{}),
			results: map[ipFailureKey]CheckResult{
				{nodeID: 1, ip: "198.51.100.10", port: 443}: {OK: false, Detail: "v4 fail"},
				{nodeID: 1, ip: "2001:db8::10", port: 443}:  {OK: false, Detail: "v6 fail"},
			},
		}
		store := &memoryCheckStore{}
		mon, err := NewMonitor(MonitorConfig{
			Prober:           prober,
			Store:            store,
			FailureThreshold: 1,
			Concurrency:      2,
		})
		require.NoError(t, err)

		node := MonitoredNode{
			ID: 1, Name: "dual-1", PublicIPv4: "198.51.100.10", PublicIPv6: "2001:0db8::10",
			Ports: []int{443}, ChainAware: true, Enabled: true,
		}

		doneCh := make(chan []CheckResult, 1)
		go func() {
			res, rErr := mon.RunOnce(context.Background(), []MonitoredNode{node})
			assert.NoError(t, rErr)
			doneCh <- res
		}()

		<-prober.started
		<-prober.started
		mon.ResetTarget(1, "198.51.100.10")
		close(prober.release)

		res := <-doneCh
		require.Len(t, res, 1)
		assert.Equal(t, "2001:0db8::10", res[0].IP)
		require.Len(t, store.all(), 1)
		assert.False(t, mon.IsDegraded(1, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(1, "198.51.100.10"))
		assert.True(t, mon.IsDegraded(1, "2001:db8::10"))
	})

	t.Run("ResetNode fences reset node while other node records", func(t *testing.T) {
		t.Parallel()

		prober := &blockingPortProber{
			started: make(chan ProbeTarget, 4),
			release: make(chan struct{}),
			results: map[ipFailureKey]CheckResult{
				{nodeID: 1, ip: "198.51.100.10", port: 443}: {OK: false, Detail: "n1 fail"},
				{nodeID: 2, ip: "198.51.100.20", port: 443}: {OK: false, Detail: "n2 fail"},
			},
		}
		store := &memoryCheckStore{}
		mon, err := NewMonitor(MonitorConfig{
			Prober:           prober,
			Store:            store,
			FailureThreshold: 1,
			Concurrency:      2,
		})
		require.NoError(t, err)

		n1 := MonitoredNode{
			ID: 1, Name: "n1", PublicIPv4: "198.51.100.10",
			Ports: []int{443}, ChainAware: true, Enabled: true,
		}
		n2 := MonitoredNode{
			ID: 2, Name: "n2", PublicIPv4: "198.51.100.20",
			Ports: []int{443}, ChainAware: true, Enabled: true,
		}

		doneCh := make(chan []CheckResult, 1)
		go func() {
			res, rErr := mon.RunOnce(context.Background(), []MonitoredNode{n1, n2})
			assert.NoError(t, rErr)
			doneCh <- res
		}()

		<-prober.started
		<-prober.started
		mon.ResetNode(1)
		close(prober.release)

		res := <-doneCh
		require.Len(t, res, 1)
		assert.Equal(t, int64(2), res[0].NodeID)
		require.Len(t, store.all(), 1)
		assert.False(t, mon.IsDegraded(1, "198.51.100.10"))
		assert.Equal(t, 0, mon.ConsecutiveFailures(1, "198.51.100.10"))
		assert.True(t, mon.IsDegraded(2, "198.51.100.20"))
	})
}

func TestMonitor_DegradationEventPortUsesResolvedPort(t *testing.T) {
	t.Parallel()

	prober := &blockingPortProber{
		omitRes: true,
		results: map[ipFailureKey]CheckResult{
			{nodeID: 7, ip: "198.51.100.77", port: 4443}: {OK: false, Detail: "closed"},
		},
	}
	var (
		evMu   sync.Mutex
		events []DegradationEvent
	)
	mon, err := NewMonitor(MonitorConfig{
		Prober:           prober,
		FailureThreshold: 1,
		OnDegradation: func(_ context.Context, ev DegradationEvent) {
			evMu.Lock()
			events = append(events, ev)
			evMu.Unlock()
		},
	})
	require.NoError(t, err)

	node := MonitoredNode{
		ID: 7, Name: "node-7", PublicIPv4: "198.51.100.77",
		Ports: []int{4443}, ChainAware: true, Enabled: true,
	}
	_, err = mon.RunOnce(context.Background(), []MonitoredNode{node})
	require.NoError(t, err)

	prober.mu.Lock()
	prober.results[ipFailureKey{nodeID: 7, ip: "198.51.100.77", port: 4443}] = CheckResult{OK: true, Detail: "ok"}
	prober.mu.Unlock()
	_, err = mon.RunOnce(context.Background(), []MonitoredNode{node})
	require.NoError(t, err)

	evMu.Lock()
	defer evMu.Unlock()
	require.Len(t, events, 2)
	assert.True(t, events[0].Degraded)
	assert.Equal(t, 4443, events[0].Port)
	assert.False(t, events[1].Degraded)
	assert.Equal(t, 4443, events[1].Port)
}

func TestMonitorSkipsCoreTypeNoneNodes(t *testing.T) {
	t.Parallel()

	prober := NewMockProber(t)
	prober.EXPECT().Probe(mock.Anything, mock.MatchedBy(func(tgt ProbeTarget) bool {
		return tgt.NodeID == 2 && tgt.IP == "198.51.100.20" && tgt.Port == 443
	})).Return(CheckResult{
		NodeID: 2, IP: "198.51.100.20", Family: FamilyIPv4, Port: 443, OK: true, Detail: "ok",
	}).Once()

	mon, err := NewMonitor(MonitorConfig{
		Prober:           prober,
		FailureThreshold: 1,
	})
	require.NoError(t, err)

	results, err := mon.RunOnce(context.Background(), []MonitoredNode{
		{ID: 1, Name: "unconfigured-1", CoreType: "none", PublicIPv4: "198.51.100.10", Port: 443, Enabled: true},
		{ID: 2, Name: "xray-1", CoreType: "xray", PublicIPv4: "198.51.100.20", Port: 443, Enabled: true},
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, int64(2), results[0].NodeID)
}
