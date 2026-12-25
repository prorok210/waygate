package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

type mappedSOCKSProcess struct {
	ln     net.Listener
	done   chan struct{}
	killed atomic.Bool
	once   sync.Once
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
}

func (p *mappedSOCKSProcess) Kill() error {
	p.killed.Store(true)
	p.once.Do(func() {
		_ = p.ln.Close()
		p.mu.Lock()
		for c := range p.conns {
			_ = c.Close()
		}
		p.mu.Unlock()
	})
	return nil
}

func (p *mappedSOCKSProcess) Wait() error {
	<-p.done
	return nil
}

type mappedSOCKSLauncher struct {
	targetMap    map[string]string
	delayConnect time.Duration
	mu           sync.Mutex
	calls        int
	lastCfgDir   string
	lastCfgBytes []byte
	lastDirMode  os.FileMode
	lastFileMode os.FileMode
	lastProc     *mappedSOCKSProcess
}

func (l *mappedSOCKSLauncher) Start(_ context.Context, configPath string, socksAddr string) (ProbeProcess, error) {
	dir := filepath.Dir(configPath)
	dirInfo, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	fileInfo, err := os.Stat(configPath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", socksAddr)
	if err != nil {
		return nil, err
	}
	proc := &mappedSOCKSProcess{
		ln:    ln,
		done:  make(chan struct{}),
		conns: make(map[net.Conn]struct{}),
	}
	go func() {
		defer close(proc.done)
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			proc.mu.Lock()
			proc.conns[c] = struct{}{}
			proc.mu.Unlock()
			go func(conn net.Conn) {
				defer func() {
					proc.mu.Lock()
					delete(proc.conns, conn)
					proc.mu.Unlock()
				}()
				l.handleConn(conn)
			}(c)
		}
	}()

	l.mu.Lock()
	l.calls++
	l.lastCfgDir = dir
	l.lastCfgBytes = raw
	l.lastDirMode = dirInfo.Mode().Perm()
	l.lastFileMode = fileInfo.Mode().Perm()
	l.lastProc = proc
	l.mu.Unlock()
	return proc, nil
}

func (l *mappedSOCKSLauncher) handleConn(c net.Conn) {
	defer func() { _ = c.Close() }()
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if _, err := c.Write([]byte{0x05, 0x00}); err != nil {
		return
	}
	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		return
	}
	var host string
	switch req[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(portBuf[:]))))
	if mapped, ok := l.targetMap[target]; ok {
		target = mapped
	}
	if l.delayConnect > 0 {
		time.Sleep(l.delayConnect)
	}
	up, err := net.DialTimeout("tcp", target, 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer func() { _ = up.Close() }()
	if _, err := c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0}); err != nil {
		return
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(up, c)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(c, up)
	}()
	wg.Wait()
}

type failingLauncher struct {
	calls atomic.Int32
	err   error
}

func (l *failingLauncher) Start(_ context.Context, _ string, _ string) (ProbeProcess, error) {
	l.calls.Add(1)
	return nil, l.err
}

type prematureExitProcess struct{}

func (p *prematureExitProcess) Kill() error { return nil }
func (p *prematureExitProcess) Wait() error { return errors.New("exited immediately") }

type prematureExitLauncher struct{}

func (l *prematureExitLauncher) Start(_ context.Context, _ string, _ string) (ProbeProcess, error) {
	return &prematureExitProcess{}, nil
}

func TestActiveTransitProberDialerAssistedAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tls13Addr, seenSNI := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)
	tls12OnlyAddr, _ := startTestTLSServer(t, tls.VersionTLS12, tls.VersionTLS12)

	t.Run("direct_fast_path_never_invokes_launcher", func(t *testing.T) {
		launcher := &failingLauncher{err: errors.New("launcher must not be called")}
		prober := NewTransitProber(TransitProberConfig{
			Launcher: launcher,
			DialContext: func(dctx context.Context, _, addr string) (net.Conn, error) {
				if addr == "198.51.100.20:443" {
					return (&net.Dialer{}).DialContext(dctx, "tcp", tls13Addr)
				}
				return nil, errors.New("refused")
			},
		})
		for _, chain := range [][]json.RawMessage{nil, {}} {
			resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
				TargetIP:        "198.51.100.20",
				Port:            443,
				SNI:             "transit.example.com",
				DialerChainJSON: chain,
			})
			require.NoError(t, err)
			assert.True(t, resp.OK)
		}
		assert.Zero(t, launcher.calls.Load())
	})

	t.Run("single_dialer_outbound_json_and_dns_pinning", func(t *testing.T) {
		baseTemp := t.TempDir()
		launcher := &mappedSOCKSLauncher{
			targetMap: map[string]string{
				"198.51.100.20:443": tls13Addr,
				"198.51.100.21:443": tls12OnlyAddr,
			},
		}
		prober := NewTransitProber(TransitProberConfig{
			Launcher:    launcher,
			TempBaseDir: baseTemp,
			LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
				if host == "gw.example.com" {
					return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
				}
				return nil, errors.New("unexpected host: " + host)
			},
		})

		resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "Transit.Example.COM",
			TimeoutSec:         5,
			DialerOutboundJSON: json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"gw.example.com","port":443}]},"streamSettings":{"network":"ws","security":"tls"}}`),
		})
		require.NoError(t, err)
		assert.True(t, resp.OK)
		assert.Empty(t, resp.Error)
		assert.GreaterOrEqual(t, resp.RTTMs, int64(0))
		gotSNI, _ := seenSNI.Load().(string)
		assert.Equal(t, "transit.example.com", gotSNI)

		launcher.mu.Lock()
		dirMode := launcher.lastDirMode
		fileMode := launcher.lastFileMode
		cfgDir := launcher.lastCfgDir
		rawCfg := append([]byte(nil), launcher.lastCfgBytes...)
		proc := launcher.lastProc
		launcher.mu.Unlock()

		assert.Equal(t, os.FileMode(0o700), dirMode)
		assert.Equal(t, os.FileMode(0o600), fileMode)
		assert.True(t, proc.killed.Load())
		_, statErr := os.Stat(cfgDir)
		require.ErrorIs(t, statErr, os.ErrNotExist)

		var cfg map[string]any
		require.NoError(t, json.Unmarshal(rawCfg, &cfg))
		outs := requireSlice(t, cfg["outbounds"])
		require.Len(t, outs, 2)
		d0 := requireMap(t, outs[0])
		assert.Equal(t, "probe-dialer-0", d0["tag"])
		assert.Equal(t, "203.0.113.10", requireMap(t, requireSlice(t, requireMap(t, d0["settings"])["vnext"])[0])["address"])
		assert.Equal(t, "gw.example.com", requireMap(t, requireMap(t, d0["streamSettings"])["tlsSettings"])["serverName"])
		assert.Equal(t, "block", requireMap(t, outs[1])["tag"])

		routing := requireMap(t, cfg["routing"])
		assert.Equal(t, "IPOnDemand", routing["domainStrategy"])
		rules := requireSlice(t, routing["rules"])
		require.Len(t, rules, 2)
		assert.Equal(t, "block", requireMap(t, rules[0])["outboundTag"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, rules[1])["outboundTag"])

		// TLS 1.2-only target fails TLS 1.3 handshake cleanly with OK=false and nil Go error.
		resp12, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.21",
			Port:               443,
			SNI:                "transit.example.com",
			TimeoutSec:         5,
			DialerOutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`),
		})
		require.NoError(t, err)
		assert.False(t, resp12.OK)
		assert.NotEmpty(t, resp12.Error)
	})

	t.Run("multi_dialer_chain_json_config_chaining_and_cleanup", func(t *testing.T) {
		launcher := &mappedSOCKSLauncher{
			targetMap: map[string]string{
				"198.51.100.20:443": tls13Addr,
			},
		}
		prober := NewTransitProber(TransitProberConfig{
			Launcher:    launcher,
			TempBaseDir: t.TempDir(),
			LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
				switch host {
				case "gw1.example.com":
					return []netip.Addr{netip.MustParseAddr("192.0.2.10")}, nil
				case "gw2.example.com":
					return []netip.Addr{netip.MustParseAddr("198.51.100.30")}, nil
				case "gw3.example.com":
					return []netip.Addr{netip.MustParseAddr("203.0.113.40")}, nil
				default:
					return nil, errors.New("unexpected host: " + host)
				}
			},
		})

		resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:   "198.51.100.20",
			Port:       443,
			SNI:        "transit.example.com",
			TimeoutSec: 5,
			DialerChainJSON: []json.RawMessage{
				json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"gw1.example.com","port":1080}]}}`),
				json.RawMessage(`{"protocol":"wireguard","settings":{"NoKernelTun":false,"peers":[{"endpoint":"gw2.example.com:51820"}]}}`),
				json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"gw3.example.com","port":443}]},"streamSettings":{"network":"tcp","sockopt":{"mark":99}}}`),
			},
		})
		require.NoError(t, err)
		assert.True(t, resp.OK)

		launcher.mu.Lock()
		cfgDir := launcher.lastCfgDir
		rawCfg := append([]byte(nil), launcher.lastCfgBytes...)
		proc := launcher.lastProc
		launcher.mu.Unlock()

		assert.True(t, proc.killed.Load())
		_, statErr := os.Stat(cfgDir)
		require.ErrorIs(t, statErr, os.ErrNotExist)

		var cfg map[string]any
		require.NoError(t, json.Unmarshal(rawCfg, &cfg))
		outs := requireSlice(t, cfg["outbounds"])
		require.Len(t, outs, 4)

		d0 := requireMap(t, outs[0])
		d1 := requireMap(t, outs[1])
		d2 := requireMap(t, outs[2])
		assert.Equal(t, "probe-dialer-0", d0["tag"])
		_, hasD0Stream := d0["streamSettings"]
		assert.False(t, hasD0Stream)

		assert.Equal(t, "probe-dialer-1", d1["tag"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, requireMap(t, d1["streamSettings"])["sockopt"])["dialerProxy"])
		assert.Equal(t, true, requireMap(t, d1["settings"])["noKernelTun"])

		assert.Equal(t, "probe-dialer-2", d2["tag"])
		d2Sockopt := requireMap(t, requireMap(t, d2["streamSettings"])["sockopt"])
		assert.Equal(t, "probe-dialer-1", d2Sockopt["dialerProxy"])
		assert.InDelta(t, 99, d2Sockopt["mark"], 1e-9)

		rules := requireSlice(t, requireMap(t, cfg["routing"])["rules"])
		require.Len(t, rules, 2)
		assert.Equal(t, "probe-dialer-2", requireMap(t, rules[1])["outboundTag"])
	})

	t.Run("rejects_mutual_exclusion_ssrf_forbidden_keys_and_bad_dns_before_launch", func(t *testing.T) {
		launcher := &failingLauncher{err: errors.New("launcher must not run")}
		prober := NewTransitProber(TransitProberConfig{
			Launcher:    launcher,
			TempBaseDir: t.TempDir(),
			LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
				if host == "priv.example.com" {
					return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
				}
				return nil, errors.New("nxdomain")
			},
		})

		validDialer := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)

		// Both fields set -> ErrInvalidTransitProbeRequest.
		_, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: validDialer,
			DialerChainJSON:    []json.RawMessage{validDialer},
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)

		// Overlength chain (> 16).
		overChain := make([]json.RawMessage, maxDialerChainLen+1)
		for i := range overChain {
			overChain[i] = validDialer
		}
		_, err = prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:        "198.51.100.20",
			Port:            443,
			SNI:             "transit.example.com",
			DialerChainJSON: overChain,
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)

		// Private TargetIP on dialer-assisted probe.
		_, err = prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "127.0.0.1",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: validDialer,
		})
		require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)

		// Bad dialer JSON, forbidden keys, disallowed protocol/network, private IPs, private/failing DNS.
		badDialers := []json.RawMessage{
			json.RawMessage(`null`),
			json.RawMessage(`{}`),
			json.RawMessage(`{invalid`),
			json.RawMessage(`{"protocol":"freedom","settings":{}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"network":"domainsocket"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"chain"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","proxySettings":{"tag":"chain"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"tlsSettings":{"certificateFile":"/etc/agent.crt"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"10.250.0.1","port":1080}]}}`),
			json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"priv.example.com","port":1080}]}}`),
			json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"nxdomain.example.com","port":1080}]}}`),
		}
		for _, bad := range badDialers {
			_, err = prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
				TargetIP:           "198.51.100.20",
				Port:               443,
				SNI:                "transit.example.com",
				DialerOutboundJSON: bad,
			})
			require.ErrorIsf(t, err, ErrInvalidTransitProbeRequest, "dialer=%q", string(bad))
		}
		assert.Zero(t, launcher.calls.Load())
	})

	t.Run("launcher_error_premature_exit_and_timeout_cleanup", func(t *testing.T) {
		validDialer := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)

		base1 := t.TempDir()
		pStartFail := NewTransitProber(TransitProberConfig{
			Launcher:    &failingLauncher{err: errors.New("exec failed")},
			TempBaseDir: base1,
		})
		resp1, err := pStartFail.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: validDialer,
		})
		require.NoError(t, err)
		assert.False(t, resp1.OK)
		assert.Contains(t, resp1.Error, "failed to start isolated probe process")
		entries1, err := os.ReadDir(base1)
		require.NoError(t, err)
		assert.Empty(t, entries1)

		base2 := t.TempDir()
		pExit := NewTransitProber(TransitProberConfig{
			Launcher:    &prematureExitLauncher{},
			TempBaseDir: base2,
		})
		resp2, err := pExit.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: validDialer,
		})
		require.NoError(t, err)
		assert.False(t, resp2.OK)
		assert.Contains(t, resp2.Error, "probe proxy failed to become ready")
		entries2, err := os.ReadDir(base2)
		require.NoError(t, err)
		assert.Empty(t, entries2)

		base3 := t.TempDir()
		slowLauncher := &mappedSOCKSLauncher{
			targetMap:    map[string]string{"198.51.100.20:443": tls13Addr},
			delayConnect: 1500 * time.Millisecond,
		}
		pTimeout := NewTransitProber(TransitProberConfig{
			Launcher:    slowLauncher,
			TempBaseDir: base3,
		})
		resp3, err := pTimeout.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			TimeoutSec:         1,
			DialerOutboundJSON: validDialer,
		})
		require.NoError(t, err)
		assert.False(t, resp3.OK)
		assert.NotEmpty(t, resp3.Error)
		slowLauncher.mu.Lock()
		proc3 := slowLauncher.lastProc
		slowLauncher.mu.Unlock()
		assert.True(t, proc3.killed.Load())
		entries3, err := os.ReadDir(base3)
		require.NoError(t, err)
		assert.Empty(t, entries3)
	})
}

func TestServerProbeTransitDialerHTTPMapping(t *testing.T) {
	t.Parallel()
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	tls13Addr, _ := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)
	launcher := &mappedSOCKSLauncher{
		targetMap: map[string]string{"198.51.100.20:443": tls13Addr},
	}
	transitProber := NewTransitProber(TransitProberConfig{
		Launcher:    launcher,
		TempBaseDir: t.TempDir(),
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host == "priv.example.com" {
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
		},
	})
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		TLSConfig:     bundle.serverTLS,
		XrayManager:   xrayMgr,
		TransitProber: transitProber,
	})
	require.NoError(t, err)

	validDialer := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)

	// 1. Valid dialer_chain_json returns HTTP 200 ok:true.
	okBody, err := json.Marshal(proto.ProbeTransitRequest{
		TargetIP:        "198.51.100.20",
		Port:            443,
		SNI:             "transit.example.com",
		DialerChainJSON: []json.RawMessage{validDialer},
	})
	require.NoError(t, err)
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(okBody)))
	require.Equal(t, http.StatusOK, recOK.Code, "body=%s", recOK.Body.String())
	var okResp proto.ProbeTransitResponse
	require.NoError(t, proto.DecodeStrict(recOK.Body, &okResp, 4096))
	assert.True(t, okResp.OK)

	// 2. Both dialer_outbound_json and dialer_chain_json set returns HTTP 400 invalid_request.
	bothBody, err := json.Marshal(proto.ProbeTransitRequest{
		TargetIP:           "198.51.100.20",
		Port:               443,
		SNI:                "transit.example.com",
		DialerOutboundJSON: validDialer,
		DialerChainJSON:    []json.RawMessage{validDialer},
	})
	require.NoError(t, err)
	recBoth := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBoth, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(bothBody)))
	require.Equal(t, http.StatusBadRequest, recBoth.Code)
	var errEnv proto.ErrorResponse
	require.NoError(t, proto.DecodeStrict(recBoth.Body, &errEnv, 4096))
	assert.Equal(t, "invalid_request", errEnv.Code)

	// 3. SSRF / forbidden key / private DNS inside dialer returns HTTP 400 invalid_request (never 500).
	for _, badDialer := range []json.RawMessage{
		json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"127.0.0.1","port":1080}]}}`),
		json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"priv.example.com","port":1080}]}}`),
		json.RawMessage(`{"protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"x"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
	} {
		badBody, merr := json.Marshal(proto.ProbeTransitRequest{
			TargetIP:           "198.51.100.20",
			Port:               443,
			SNI:                "transit.example.com",
			DialerOutboundJSON: badDialer,
		})
		require.NoError(t, merr)
		recBad := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recBad, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(badBody)))
		require.Equal(t, http.StatusBadRequest, recBad.Code, "dialer=%s body=%s", string(badDialer), recBad.Body.String())
		var env proto.ErrorResponse
		require.NoError(t, proto.DecodeStrict(recBad.Body, &env, 4096))
		assert.Equal(t, "invalid_request", env.Code)
	}
}

func TestActiveTransitProberTCPModeAndSSRF(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Start a plain TCP listener (accepts connection, never sends TLS).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	tcpHost, tcpPortStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	tcpPort, err := strconv.Atoi(tcpPortStr)
	require.NoError(t, err)

	// Closed port listener (listen then immediately close).
	closedLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	_, closedPortStr, err := net.SplitHostPort(closedLn.Addr().String())
	require.NoError(t, err)
	closedPort, err := strconv.Atoi(closedPortStr)
	require.NoError(t, err)
	require.NoError(t, closedLn.Close())

	// 1. Local TCP listener with AllowPrivateForTest=true succeeds without SNI or TLS handshake.
	privProber := NewTransitProber(TransitProberConfig{
		AllowPrivateForTest: true,
		DefaultTimeout:      2 * time.Second,
	})
	respOK, err := privProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: tcpHost,
		Port:     tcpPort,
		Mode:     proto.TransitProbeModeTCP,
	})
	require.NoError(t, err)
	assert.True(t, respOK.OK)
	assert.Empty(t, respOK.Error)
	assert.GreaterOrEqual(t, respOK.RTTMs, int64(0))

	// 2. Closed port returns OK=false with sanitized error and nil Go error.
	respClosed, err := privProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: tcpHost,
		Port:     closedPort,
		Mode:     proto.TransitProbeModeTCP,
	})
	require.NoError(t, err)
	assert.False(t, respClosed.OK)
	assert.NotEmpty(t, respClosed.Error)

	// 3. Even with AllowPrivateForTest=true, unspecified, link-local, multicast, broadcast, zoned, and 4-in-6 are forbidden.
	for _, alwaysBadIP := range []string{
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.1",
		"169.254.169.254",
		"fe80::1",
		"fe80::1%eth0",
		"fd00::1%wg0",
		"0.0.0.0",
		"::",
		"224.0.0.1",
		"ff02::1",
		"255.255.255.255",
	} {
		_, err = privProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: alwaysBadIP,
			Port:     8444,
			Mode:     proto.TransitProbeModeTCP,
		})
		require.ErrorIsf(t, err, ErrInvalidTransitProbeRequest, "AllowPrivateForTest alwaysBadIP=%q", alwaysBadIP)
	}

	// 4. Production mode (AllowPrivateForTest=false): allow ONLY RFC 1918, CGNAT, and IPv6 ULA.
	var dialCalled atomic.Int32
	launcher := &failingLauncher{err: errors.New("launcher must never be called in tcp mode")}
	prodProber := NewTransitProber(TransitProberConfig{
		AllowPrivateForTest: false,
		DefaultTimeout:      2 * time.Second,
		Launcher:            launcher,
		DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
			dialCalled.Add(1)
			return (&net.Dialer{}).DialContext(dctx, "tcp", ln.Addr().String())
		},
	})

	allowedOverlayIPs := []string{
		"10.250.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.1",
		"100.64.0.1",
		"100.127.255.254",
		"fc00::1",
		"fd00:db8::1",
	}
	for _, overlayIP := range allowedOverlayIPs {
		resp, perr := prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: overlayIP,
			Port:     8444,
			Mode:     proto.TransitProbeModeTCP,
		})
		require.NoError(t, perr, "allowed overlay IP %q", overlayIP)
		assert.True(t, resp.OK, "allowed overlay IP %q should succeed", overlayIP)
	}
	assert.Equal(t, int32(len(allowedOverlayIPs)), dialCalled.Load())

	// 5. Production SSRF negative cases: DialContext MUST NOT be called.
	dialCalled.Store(0)
	ssrfBlockedTCP := []string{
		"",
		" 10.250.0.1",
		"10.250.0.1 ",
		"wg.example.com",
		"127.0.0.1",
		"127.0.1.1",
		"::1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.1",
		"169.254.169.254",
		"169.254.0.1",
		"fe80::1",
		"fe80::1%eth0",
		"fd00::1%wg0",
		"0.0.0.0",
		"::",
		"224.0.0.1",
		"ff02::1",
		"255.255.255.255",
		"198.51.100.20",
		"203.0.113.10",
		"192.0.2.10",
		"2001:db8::1",
		"100.63.255.254",
		"100.128.0.1",
		"172.15.255.254",
		"172.32.0.1",
	}
	for _, badIP := range ssrfBlockedTCP {
		_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: badIP,
			Port:     8444,
			Mode:     proto.TransitProbeModeTCP,
		})
		require.ErrorIsf(t, err, ErrInvalidTransitProbeRequest, "ssrfBlockedTCP=%q", badIP)
	}
	assert.Zero(t, dialCalled.Load(), "blocked IPs must fail before dialing")

	// 6. Unknown/non-canonical modes and dialers in tcp mode fail closed.
	for _, badMode := range []string{"TCP", " tls", "tcp ", "http", "udp"} {
		_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP: "10.250.0.1",
			Port:     8444,
			SNI:      "transit.example.com",
			Mode:     badMode,
		})
		require.ErrorIsf(t, err, ErrInvalidTransitProbeRequest, "badMode=%q", badMode)
	}

	_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:           "10.250.0.1",
		Port:               8444,
		Mode:               proto.TransitProbeModeTCP,
		DialerOutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`),
	})
	require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)

	_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:        "10.250.0.1",
		Port:            8444,
		Mode:            proto.TransitProbeModeTCP,
		DialerChainJSON: []json.RawMessage{json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)},
	})
	require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)
	assert.Zero(t, launcher.calls.Load())

	// 7. Explicit Mode=="tls" still requires SNI and public IP.
	_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "10.250.0.1",
		Port:     8444,
		SNI:      "transit.example.com",
		Mode:     proto.TransitProbeModeTLS,
	})
	require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)
	_, err = prodProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "198.51.100.20",
		Port:     443,
		Mode:     proto.TransitProbeModeTLS,
	})
	require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)

	// 8. Timeout / slow dial returns OK=false with sanitized error and nil Go error.
	slowProber := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 1 * time.Second,
		DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
			<-dctx.Done()
			return nil, dctx.Err()
		},
	})
	timeoutResp, err := slowProber.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:   "10.250.0.1",
		Port:       8444,
		Mode:       proto.TransitProbeModeTCP,
		TimeoutSec: 1,
	})
	require.NoError(t, err)
	assert.False(t, timeoutResp.OK)
	assert.Contains(t, timeoutResp.Error, "context deadline exceeded")

	// 9. Concurrency semaphore saturation respects context cancellation.
	semProber := NewTransitProber(TransitProberConfig{DefaultTimeout: time.Second})
	for range maxConcurrentTransitProbes {
		semProber.sem <- struct{}{}
	}
	cancelCtx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	semResp, err := semProber.ProbeTransit(cancelCtx, proto.ProbeTransitRequest{
		TargetIP: "10.250.0.1",
		Port:     8444,
		Mode:     proto.TransitProbeModeTCP,
	})
	for range maxConcurrentTransitProbes {
		<-semProber.sem
	}
	require.NoError(t, err)
	assert.False(t, semResp.OK)
	assert.Contains(t, semResp.Error, "context deadline exceeded")

	// 10. HTTP server mapping for tcp mode: 200 on allowed overlay IP, 400 on SSRF/unknown mode/dialers.
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		TLSConfig:     bundle.serverTLS,
		XrayManager:   xrayMgr,
		TransitProber: prodProber,
	})
	require.NoError(t, err)

	okBody, err := json.Marshal(proto.ProbeTransitRequest{
		TargetIP: "10.250.0.2",
		Port:     8444,
		Mode:     proto.TransitProbeModeTCP,
	})
	require.NoError(t, err)
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(okBody)))
	require.Equal(t, http.StatusOK, recOK.Code)
	var srvResp proto.ProbeTransitResponse
	require.NoError(t, proto.DecodeStrict(recOK.Body, &srvResp, 4096))
	assert.True(t, srvResp.OK)

	for _, badBody := range []string{
		`{"target_ip":"127.0.0.1","port":8444,"sni":"","mode":"tcp"}`,
		`{"target_ip":"169.254.169.254","port":80,"sni":"","mode":"tcp"}`,
		`{"target_ip":"198.51.100.20","port":443,"sni":"","mode":"tcp"}`,
		`{"target_ip":"10.250.0.2","port":8444,"sni":"","mode":"bogus"}`,
		`{"target_ip":"10.250.0.2","port":8444,"sni":"","mode":"tcp","dialer_outbound_json":{"protocol":"socks"}}`,
		`{"target_host":"cdn.example.com","port":8444,"sni":"","mode":"tcp"}`,
		`{"target_ip":"198.51.100.20","target_host":"cdn.example.com","port":443,"sni":"cdn.example.com"}`,
	} {
		recBad := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recBad, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, strings.NewReader(badBody)))
		assert.Equal(t, http.StatusBadRequest, recBad.Code, "body=%s", badBody)
	}
}

func TestActiveTransitProberTargetHostSSRFAndALPN(t *testing.T) {
	t.Parallel()
	tls13Addr, seenSNI := startTestTLSServer(t, tls.VersionTLS13, tls.VersionTLS13)

	var dialedAddr string
	prober := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 2 * time.Second,
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			switch host {
			case "cdn.example.com":
				return []netip.Addr{
					netip.MustParseAddr("198.51.100.55"),
					netip.MustParseAddr("2001:db8::55"),
				}, nil
			case "ssrf.example.com":
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			default:
				return nil, errors.New("no such host")
			}
		},
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			dialedAddr = addr
			return (&net.Dialer{}).DialContext(ctx, "tcp", tls13Addr)
		},
	})

	ctx := context.Background()

	// TargetHost + TargetFamily ipv6 resolves and picks the IPv6 address + passes SNI & ALPN.
	resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetHost:   "cdn.example.com",
		TargetFamily: "ipv6",
		Port:         443,
		SNI:          "cdn.example.com",
		ALPN:         []string{"h2"},
	})
	require.NoError(t, err)
	assert.True(t, resp.OK)
	assert.Equal(t, "[2001:db8::55]:443", dialedAddr)
	gotSNI, _ := seenSNI.Load().(string)
	assert.Equal(t, "cdn.example.com", gotSNI)

	// SSRF fail-closed: TargetHost resolving to loopback/private IP returns ErrInvalidTransitProbeRequest.
	_, err = prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetHost: "ssrf.example.com",
		Port:       443,
		SNI:        "ssrf.example.com",
	})
	require.ErrorIs(t, err, ErrInvalidTransitProbeRequest)
}
