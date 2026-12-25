package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

type payloadMockBehavior string

const (
	behaviorFull64K        payloadMockBehavior = "full_64k"
	behaviorFull200K       payloadMockBehavior = "full_200k"
	behaviorStallAt16K     payloadMockBehavior = "stall_16k"
	behaviorStallNoHeaders payloadMockBehavior = "stall_no_headers"
	behaviorCloseUnexp16K  payloadMockBehavior = "close_unexpected_16k"
	behaviorCloseClean16K  payloadMockBehavior = "close_clean_16k"
	behaviorHTTP404        payloadMockBehavior = "http_404"
	behaviorHTTP302        payloadMockBehavior = "http_302"
)

func startTestTLSPayloadServer(t *testing.T, behavior payloadMockBehavior, stallRelease <-chan struct{}) string {
	t.Helper()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	leaf, err := pki.IssueNodeCert(
		ca,
		"transit-payload-exit",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"transit.example.com"},
	)
	require.NoError(t, err)
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   tls.VersionTLS13,
	})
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
				handlePayloadMockConn(c, behavior, stallRelease)
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	return ln.Addr().String()
}

func handlePayloadMockConn(c net.Conn, behavior payloadMockBehavior, stallRelease <-chan struct{}) {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if tc, ok := c.(*tls.Conn); ok {
		if err := tc.Handshake(); err != nil {
			return
		}
	}
	reqBuf := make([]byte, 4096)
	if _, err := c.Read(reqBuf); err != nil {
		return
	}

	const chunk16K = 16 << 10
	switch behavior {
	case behaviorStallNoHeaders:
		waitForStallRelease(stallRelease)
	case behaviorStallAt16K:
		writeHTTPHeader(c, 200, 64<<10)
		_, _ = c.Write(bytes.Repeat([]byte("A"), chunk16K))
		waitForStallRelease(stallRelease)
	case behaviorCloseUnexp16K:
		writeHTTPHeader(c, 200, 64<<10)
		_, _ = c.Write(bytes.Repeat([]byte("B"), chunk16K))
	case behaviorCloseClean16K:
		writeHTTPHeader(c, 200, chunk16K)
		_, _ = c.Write(bytes.Repeat([]byte("C"), chunk16K))
	case behaviorFull64K:
		writeHTTPHeader(c, 200, 64<<10)
		_, _ = c.Write(bytes.Repeat([]byte("D"), 64<<10))
	case behaviorFull200K:
		writeHTTPHeader(c, 200, 200<<10)
		_, _ = c.Write(bytes.Repeat([]byte("E"), 200<<10))
	case behaviorHTTP404:
		writeHTTPHeader(c, 404, 16)
		_, _ = c.Write([]byte("payload missing\n"))
	case behaviorHTTP302:
		_, _ = c.Write([]byte("HTTP/1.1 302 Found\r\nLocation: https://127.0.0.1/secret\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
	}
}

func writeHTTPHeader(c net.Conn, status, contentLen int) {
	statusText := http.StatusText(status)
	hdr := fmt.Sprintf(
		"HTTP/1.1 %d %s\r\nContent-Type: application/octet-stream\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
		status, statusText, contentLen,
	)
	_, _ = c.Write([]byte(hdr))
}

func waitForStallRelease(ch <-chan struct{}) {
	if ch == nil {
		time.Sleep(3 * time.Second)
		return
	}
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
	}
}

func TestTransitPayloadProbeDetectsMidStreamStallAndEOF(t *testing.T) {
	t.Parallel()
	stallRelease := make(chan struct{})
	t.Cleanup(func() { close(stallRelease) })

	full64Addr := startTestTLSPayloadServer(t, behaviorFull64K, nil)
	full200Addr := startTestTLSPayloadServer(t, behaviorFull200K, nil)
	stall16Addr := startTestTLSPayloadServer(t, behaviorStallAt16K, stallRelease)
	stallHdrAddr := startTestTLSPayloadServer(t, behaviorStallNoHeaders, stallRelease)
	closeUnexpAddr := startTestTLSPayloadServer(t, behaviorCloseUnexp16K, nil)
	closeCleanAddr := startTestTLSPayloadServer(t, behaviorCloseClean16K, nil)
	notFoundAddr := startTestTLSPayloadServer(t, behaviorHTTP404, nil)
	redirectAddr := startTestTLSPayloadServer(t, behaviorHTTP302, nil)
	tls12Addr, _ := startTestTLSServer(t, tls.VersionTLS12, tls.VersionTLS12)

	routes := map[string]string{
		"198.51.100.10:443": full64Addr,
		"198.51.100.11:443": full200Addr,
		"198.51.100.12:443": stall16Addr,
		"198.51.100.13:443": stallHdrAddr,
		"198.51.100.14:443": closeUnexpAddr,
		"198.51.100.15:443": closeCleanAddr,
		"198.51.100.16:443": notFoundAddr,
		"198.51.100.17:443": redirectAddr,
		"198.51.100.18:443": tls12Addr,
	}

	prober := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			mapped, ok := routes[addr]
			if !ok {
				return nil, net.UnknownNetworkError("no route")
			}
			return (&net.Dialer{}).DialContext(ctx, "tcp", mapped)
		},
	})
	ctx := context.Background()

	// 1. Handshake-only probe reports OK even when stream stalls after 16 KiB.
	hsResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:   "198.51.100.12",
		Port:       443,
		SNI:        "transit.example.com",
		TimeoutSec: 1,
	})
	require.NoError(t, err)
	assert.True(t, hsResp.OK)
	assert.Empty(t, hsResp.FailureStage)
	assert.False(t, hsResp.PayloadStall)

	// 2. Payload probe succeeds on 64 KiB response and stops reading at minBytes on 200 KiB response.
	okResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.10",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		PayloadURL:   "https://transit.example.com/probe.bin?size=65536",
		TimeoutSec:   2,
	})
	require.NoError(t, err)
	assert.True(t, okResp.OK)
	assert.Equal(t, int64(proto.DefaultTransitPayloadBytes), okResp.BytesRead)
	assert.Empty(t, okResp.FailureStage)
	assert.False(t, okResp.PayloadStall)

	capResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.11",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		TimeoutSec:   2,
	})
	require.NoError(t, err)
	assert.True(t, capResp.OK)
	assert.Equal(t, int64(proto.MinTransitPayloadBytes), capResp.BytesRead)

	// 3. Mid-stream stall after 16 KiB is detected distinctly as payload stall (not handshake).
	stallResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.12",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		TimeoutSec:   1,
	})
	require.NoError(t, err)
	assert.False(t, stallResp.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, stallResp.FailureStage)
	assert.True(t, stallResp.PayloadStall)
	assert.Equal(t, int64(16<<10), stallResp.BytesRead)
	assert.Contains(t, stallResp.Error, "stalled after 16384/65536 bytes")

	// 4. Freeze right after TLS handshake (no HTTP headers) reports payload stall with 0 bytes.
	hdrStallResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.13",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		TimeoutSec:   1,
	})
	require.NoError(t, err)
	assert.False(t, hdrStallResp.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, hdrStallResp.FailureStage)
	assert.True(t, hdrStallResp.PayloadStall)
	assert.Zero(t, hdrStallResp.BytesRead)

	// 5. Abrupt EOF (truncated Content-Length) after 16 KiB reports payload stall,
	//    whereas a cleanly framed shorter 200 body reports PayloadStall=false.
	eofResp, eofErr := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.14",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		TimeoutSec:   2,
	})
	require.NoError(t, eofErr)
	assert.False(t, eofResp.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, eofResp.FailureStage)
	assert.True(t, eofResp.PayloadStall)
	assert.Equal(t, int64(16<<10), eofResp.BytesRead)
	assert.Contains(t, eofResp.Error, "interrupted after 16384/32768 bytes")

	shortResp, shortErr := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.15",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		TimeoutSec:   2,
	})
	require.NoError(t, shortErr)
	assert.False(t, shortResp.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, shortResp.FailureStage)
	assert.False(t, shortResp.PayloadStall)
	assert.Equal(t, int64(16<<10), shortResp.BytesRead)
	assert.Contains(t, shortResp.Error, "too short (16384/32768 bytes)")

	// 6. Non-2xx status and disabled redirect fail at payload stage with PayloadStall=false.
	for _, tc := range []struct {
		ip   string
		code string
	}{
		{"198.51.100.16", "HTTP 404"},
		{"198.51.100.17", "HTTP 302"},
	} {
		httpResp, herr := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
			TargetIP:     tc.ip,
			Port:         443,
			SNI:          "transit.example.com",
			PayloadBytes: proto.MinTransitPayloadBytes,
			TimeoutSec:   2,
		})
		require.NoError(t, herr)
		assert.False(t, httpResp.OK)
		assert.Equal(t, proto.TransitProbeStagePayload, httpResp.FailureStage)
		assert.False(t, httpResp.PayloadStall)
		assert.Contains(t, httpResp.Error, tc.code)
	}

	// 7. TLS 1.2-only server fails strictly at handshake stage (PayloadStall=false).
	hsFailResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.18",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		TimeoutSec:   2,
	})
	require.NoError(t, err)
	assert.False(t, hsFailResp.OK)
	assert.Equal(t, proto.TransitProbeStageHandshake, hsFailResp.FailureStage)
	assert.False(t, hsFailResp.PayloadStall)
	assert.Zero(t, hsFailResp.BytesRead)
}

func TestTransitPayloadProbeDialersLimitsAndHTTPValidation(t *testing.T) {
	t.Parallel()
	stallRelease := make(chan struct{})
	t.Cleanup(func() { close(stallRelease) })

	full64Addr := startTestTLSPayloadServer(t, behaviorFull64K, nil)
	stall16Addr := startTestTLSPayloadServer(t, behaviorStallAt16K, stallRelease)

	launcher := &mappedSOCKSLauncher{
		targetMap: map[string]string{
			"198.51.100.20:443": full64Addr,
			"198.51.100.21:443": stall16Addr,
		},
	}
	prober := NewTransitProber(TransitProberConfig{
		Launcher:       launcher,
		TempBaseDir:    t.TempDir(),
		DefaultTimeout: 1 * time.Second,
	})
	ctx := context.Background()

	dialer := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`)

	// Dialer-assisted payload probe passes 64 KiB and detects 16 KiB stall.
	okDialer, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:           "198.51.100.20",
		Port:               443,
		SNI:                "transit.example.com",
		PayloadBytes:       proto.DefaultTransitPayloadBytes,
		TimeoutSec:         2,
		DialerOutboundJSON: dialer,
	})
	require.NoError(t, err)
	assert.True(t, okDialer.OK)
	assert.Equal(t, int64(proto.DefaultTransitPayloadBytes), okDialer.BytesRead)

	stallDialer, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:           "198.51.100.21",
		Port:               443,
		SNI:                "transit.example.com",
		PayloadBytes:       proto.DefaultTransitPayloadBytes,
		TimeoutSec:         1,
		DialerOutboundJSON: dialer,
	})
	require.NoError(t, err)
	assert.False(t, stallDialer.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, stallDialer.FailureStage)
	assert.True(t, stallDialer.PayloadStall)
	assert.Equal(t, int64(16<<10), stallDialer.BytesRead)

	// Concurrency semaphore saturation bounds concurrent payload probes.
	for range maxConcurrentPayloadProbes {
		prober.payloadSem <- struct{}{}
	}
	waitCtx, cancel := context.WithTimeout(ctx, 25*time.Millisecond)
	defer cancel()
	satResp, err := prober.ProbeTransit(waitCtx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.20",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
	})
	for range maxConcurrentPayloadProbes {
		<-prober.payloadSem
	}
	require.NoError(t, err)
	assert.False(t, satResp.OK)
	assert.Empty(t, satResp.FailureStage)
	assert.Contains(t, satResp.Error, "concurrency limit reached")

	// Invalid payload specs fail closed with ErrInvalidTransitProbeRequest.
	for _, bad := range []proto.ProbeTransitRequest{
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: -10},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: 1024},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadBytes: proto.MaxTransitPayloadBytes + 1},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "http://example.com/probe"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "//example.com/probe"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "/bad path"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "https://127.0.0.1/probe"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "https://169.254.169.254/latest"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "ftp://example.com/file"},
		{TargetIP: "198.51.100.20", Port: 443, SNI: "transit.example.com", PayloadURL: "https://user:pass@example.com/p"},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: proto.TransitProbeModeTCP, PayloadBytes: proto.MinTransitPayloadBytes},
		{TargetIP: "10.250.0.2", Port: 8444, Mode: proto.TransitProbeModeTCP, PayloadURL: "https://example.com/probe"},
	} {
		_, err := prober.ProbeTransit(ctx, bad)
		require.ErrorIsf(t, err, ErrInvalidTransitProbeRequest, "req=%+v", bad)
	}

	// HTTP endpoint maps payload stall cleanly to 200 JSON and invalid payload requests to 400.
	bundle := makeTestPKIBundle(t)
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              &mockXrayRunner{running: true, version: "25.2.0"},
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	httpProber := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 1 * time.Second,
		DialContext: func(dctx context.Context, _, addr string) (net.Conn, error) {
			if addr == "198.51.100.21:443" {
				return (&net.Dialer{}).DialContext(dctx, "tcp", stall16Addr)
			}
			return nil, net.UnknownNetworkError("no route")
		},
	})
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "relay",
		TLSConfig:     bundle.serverTLS,
		XrayManager:   xrayMgr,
		TransitProber: httpProber,
	})
	require.NoError(t, err)

	body, err := json.Marshal(proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.21",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		TimeoutSec:   1,
	})
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, proto.PathProbeTransit, bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, rec.Code)
	var got proto.ProbeTransitResponse
	require.NoError(t, proto.DecodeStrict(rec.Body, &got, 4096))
	assert.False(t, got.OK)
	assert.Equal(t, proto.TransitProbeStagePayload, got.FailureStage)
	assert.True(t, got.PayloadStall)
	assert.Equal(t, int64(16<<10), got.BytesRead)

	recBad := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBad, httptest.NewRequest(
		http.MethodPost,
		proto.PathProbeTransit,
		strings.NewReader(`{"target_ip":"198.51.100.21","port":443,"sni":"transit.example.com","payload_bytes":1024}`),
	))
	assert.Equal(t, http.StatusBadRequest, recBad.Code)
}

func TestTransitPayloadProbeURLSNIAndRelativePath(t *testing.T) {
	t.Parallel()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	leaf, err := pki.IssueNodeCert(
		ca,
		"transit-sni-align",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"transit.example.com", "other.example.com"},
	)
	require.NoError(t, err)
	tlsCert, err := tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)

	var (
		mu       sync.Mutex
		gotSNI   string
		gotHost  string
		gotPath  string
		gotQuery string
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotHost = r.Host
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		if r.TLS != nil {
			gotSNI = r.TLS.ServerName
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("Z"), proto.MinTransitPayloadBytes))
	})
	ts := httptest.NewUnstartedServer(mux)
	ts.TLS = &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   tls.VersionTLS13,
	}
	ts.StartTLS()
	t.Cleanup(ts.Close)

	prober := NewTransitProber(TransitProberConfig{
		DefaultTimeout: 2 * time.Second,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", ts.Listener.Addr().String())
		},
	})
	ctx := context.Background()

	// 1. Full https:// URL on another hostname aligns TLS ServerName and HTTP Host.
	resp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.30",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		PayloadURL:   "https://other.example.com/assets/blob.bin?k=1",
		TimeoutSec:   2,
	})
	require.NoError(t, err)
	assert.True(t, resp.OK)
	mu.Lock()
	assert.Equal(t, "other.example.com", gotSNI)
	assert.Equal(t, "other.example.com", gotHost)
	assert.Equal(t, "/assets/blob.bin", gotPath)
	assert.Equal(t, "k=1", gotQuery)
	mu.Unlock()

	// 2. Relative /path keeps the node SNI for both TLS ServerName and HTTP Host.
	relResp, err := prober.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:     "198.51.100.30",
		Port:         443,
		SNI:          "transit.example.com",
		PayloadBytes: proto.MinTransitPayloadBytes,
		PayloadURL:   "/cover/file.bin?r=2",
		TimeoutSec:   2,
	})
	require.NoError(t, err)
	assert.True(t, relResp.OK)
	mu.Lock()
	assert.Equal(t, "transit.example.com", gotSNI)
	assert.Equal(t, "transit.example.com", gotHost)
	assert.Equal(t, "/cover/file.bin", gotPath)
	assert.Equal(t, "r=2", gotQuery)
	mu.Unlock()
}
