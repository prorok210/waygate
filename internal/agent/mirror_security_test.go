package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/subutil"
)

func TestMirrorServerSemaphoreSaturationReturns503WithoutStaleCache(t *testing.T) {
	t.Parallel()

	cert, key, pool := generateTestLeafCertPEM(t, "sat.example.com", time.Now().Add(24*time.Hour))
	port := reserveFreeTCPPort(t)

	blockStarted := make(chan struct{}, 1)
	releaseBlock := make(chan struct{})

	dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/s/token-blocker-123456" {
			select {
			case blockStarted <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
			case <-releaseBlock:
			}
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "blocker-done")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "cached-secret-vless-payload")
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:       "127.0.0.1",
		DialSubProxy:     dialFn,
		MaxUpstreamConns: 1,
		UpstreamSemWait:  60 * time.Millisecond,
		ProxyTimeout:     5 * time.Second,
	})
	defer ms.Close(context.Background())
	defer close(releaseBlock)

	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 101, Domain: "sat.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "sat.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()

	targetURL := "https://sat.example.com:" + strconv.Itoa(port) + "/s/token-cached-123456?format=vless"
	blockerURL := "https://sat.example.com:" + strconv.Itoa(port) + "/s/token-blocker-123456?format=vless"

	// 1. Prime the stale cache for target token.
	primeResp, err := cli.Get(targetURL)
	require.NoError(t, err)
	primeBody, err := io.ReadAll(primeResp.Body)
	_ = primeResp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, primeResp.StatusCode)
	require.Equal(t, "cached-secret-vless-payload", string(primeBody))
	require.Equal(t, 1, ms.CacheStats().Entries)

	// 2. Occupy the single upstream semaphore slot.
	blockerDone := make(chan struct{})
	go func() {
		defer close(blockerDone)
		r, rerr := cli.Get(blockerURL)
		if rerr == nil && r != nil {
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
		}
	}()
	select {
	case <-blockStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for blocker request to acquire upstream semaphore")
	}

	// 3. Saturated request MUST wait briefly and return 503 — NEVER serve stale cache!
	start := time.Now()
	satResp, err := cli.Get(targetURL)
	elapsed := time.Since(start)
	require.NoError(t, err)
	satBody, err := io.ReadAll(satResp.Body)
	_ = satResp.Body.Close()
	require.NoError(t, err)

	assert.GreaterOrEqual(t, elapsed, 45*time.Millisecond, "should wait up to upstreamSemWait before returning 503")
	assert.Equal(t, http.StatusServiceUnavailable, satResp.StatusCode)
	assert.Empty(t, satResp.Header.Get(HeaderMirrorCache))
	assert.NotContains(t, string(satBody), "cached-secret-vless-payload")
}

func TestMirrorServerTokenInactiveHeaderInvalidatesCacheAndStripsHeader(t *testing.T) {
	t.Parallel()

	cert, key, pool := generateTestLeafCertPEM(t, "inactive.example.com", time.Now().Add(24*time.Hour))
	port := reserveFreeTCPPort(t)

	var inactive atomic.Bool
	var dialFail atomic.Bool

	pipeDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inactive.Load() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set(subutil.HeaderTokenInactive, "1")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "<html>subscription disabled</html>")
			return
		}
		if r.URL.Query().Get("format") == "html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<html>active page</html>")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "vless-active-snapshot")
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost: "127.0.0.1",
		DialSubProxy: func(ctx context.Context) (net.Conn, error) {
			if dialFail.Load() {
				return nil, io.EOF
			}
			return pipeDial(ctx)
		},
	})
	defer ms.Close(context.Background())

	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 102, Domain: "inactive.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "inactive.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()

	base := "https://inactive.example.com:" + strconv.Itoa(port) + "/s/token-inactive-123456"

	// 1. Prime cache for both VLESS and HTML formats.
	for _, u := range []string{base + "?format=vless", base + "?format=html"} {
		resp, gerr := cli.Get(u)
		require.NoError(t, gerr)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	require.Equal(t, 2, ms.CacheStats().Entries)

	// 2. Upstream returns 200 OK HTML with X-Waygate-Token-Inactive: 1.
	inactive.Store(true)
	inactResp, err := cli.Get(base + "?format=html")
	require.NoError(t, err)
	inactBody, err := io.ReadAll(inactResp.Body)
	_ = inactResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, inactResp.StatusCode)
	assert.Equal(t, "<html>subscription disabled</html>", string(inactBody))
	assert.Empty(t, inactResp.Header.Get(subutil.HeaderTokenInactive), "internal inactive header must be stripped")
	assert.Equal(t, 0, ms.CacheStats().Entries, "all cached formats for token must be invalidated")

	// 3. Subsequent upstream failure must NOT serve stale VLESS or HTML snapshots.
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	for _, u := range []string{base + "?format=vless", base + "?format=html"} {
		resp, gerr := cli.Get(u)
		require.NoError(t, gerr)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
		assert.Empty(t, resp.Header.Get(HeaderMirrorCache))
	}
}

func TestAgentInvalidateMirrorCacheRPC(t *testing.T) {
	t.Parallel()

	cert, key, pool := generateTestLeafCertPEM(t, "rpcinv.example.com", time.Now().Add(24*time.Hour))
	port := reserveFreeTCPPort(t)

	var dialFail atomic.Bool
	pipeDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "payload:"+r.URL.Path+":"+r.URL.RawQuery)
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost: "127.0.0.1",
		DialSubProxy: func(ctx context.Context) (net.Conn, error) {
			if dialFail.Load() {
				return nil, io.EOF
			}
			return pipeDial(ctx)
		},
	})
	defer ms.Close(context.Background())

	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 103, Domain: "rpcinv.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "rpcinv.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()

	tokA := "token-rpc-evict-aaaa"
	tokB := "token-rpc-keep-bbbbb"
	base := "https://rpcinv.example.com:" + strconv.Itoa(port) + "/s/"

	for _, u := range []string{base + tokA + "?format=vless", base + tokA + "?format=clash", base + tokB + "?format=vless"} {
		resp, gerr := cli.Get(u)
		require.NoError(t, gerr)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	require.Equal(t, 3, ms.CacheStats().Entries)

	agentSrv, err := NewServer(ServerConfig{
		TunnelOnly:   true,
		CoreManager:  NewNoneCoreManager(),
		MirrorServer: ms,
	})
	require.NoError(t, err)

	// Invalid hash rejected with 400.
	badRec := httptest.NewRecorder()
	agentSrv.handler.ServeHTTP(badRec, httptest.NewRequest(http.MethodPost, proto.PathMirrorsCacheInvalidate, bytes.NewBufferString(`{"token_hash":"not-hex"}`)))
	assert.Equal(t, http.StatusBadRequest, badRec.Code)

	// Valid SHA-256 hex digest evicts only tokA across all formats while preserving tokB.
	sumA := sha256.Sum256([]byte(tokA))
	body, err := json.Marshal(proto.InvalidateMirrorCacheRequest{TokenHash: hex.EncodeToString(sumA[:])})
	require.NoError(t, err)
	okRec := httptest.NewRecorder()
	agentSrv.handler.ServeHTTP(okRec, httptest.NewRequest(http.MethodPost, proto.PathMirrorsCacheInvalidate, bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, okRec.Code)
	var rpcResp proto.InvalidateMirrorCacheResponse
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &rpcResp))
	assert.True(t, rpcResp.OK)
	assert.Equal(t, 1, ms.CacheStats().Entries)

	// On outage, tokA gets 502 while tokB still serves stale.
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()

	respA, err := cli.Get(base + tokA + "?format=vless")
	require.NoError(t, err)
	_ = respA.Body.Close()
	assert.Equal(t, http.StatusBadGateway, respA.StatusCode)

	respB, err := cli.Get(base + tokB + "?format=vless")
	require.NoError(t, err)
	_ = respB.Body.Close()
	assert.Equal(t, http.StatusOK, respB.StatusCode)
	assert.Equal(t, MirrorCacheStatusStale, respB.Header.Get(HeaderMirrorCache))
}

func TestMirrorServerReconnectFlushAndSyncEpochHeaders(t *testing.T) {
	t.Parallel()

	cert, key, pool := generateTestLeafCertPEM(t, "epoch.example.com", time.Now().Add(24*time.Hour))
	port := reserveFreeTCPPort(t)

	var dialFail atomic.Bool
	pipeDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "live:"+r.URL.Path)
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost: "127.0.0.1",
		DialSubProxy: func(ctx context.Context) (net.Conn, error) {
			if dialFail.Load() {
				return nil, io.EOF
			}
			return pipeDial(ctx)
		},
	})
	defer ms.Close(context.Background())

	agentSrv, err := NewServer(ServerConfig{
		TunnelOnly:   true,
		CoreManager:  NewNoneCoreManager(),
		MirrorServer: ms,
	})
	require.NoError(t, err)

	syncMirrors := func(epochHeader, flushHeader string) {
		t.Helper()
		payload, merr := json.Marshal(proto.SyncMirrorsRequest{
			Mirrors: []proto.MirrorSyncItem{
				{ID: 201, Domain: "epoch.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
			},
		})
		require.NoError(t, merr)
		req := httptest.NewRequest(http.MethodPut, proto.PathMirrorsSync, bytes.NewReader(payload))
		if epochHeader != "" {
			req.Header.Set(proto.HeaderMirrorCacheEpoch, epochHeader)
		}
		if flushHeader != "" {
			req.Header.Set(proto.HeaderMirrorCacheFlush, flushHeader)
		}
		rec := httptest.NewRecorder()
		agentSrv.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}

	// 1. Initial sync at epoch 100 and warm cache.
	syncMirrors("100", "")

	cli := newMirrorHTTPClient(t, pool, "epoch.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	subURL := "https://epoch.example.com:" + strconv.Itoa(port) + "/s/token-epoch-123456?format=vless"

	warm := func() {
		t.Helper()
		resp, gerr := cli.Get(subURL)
		require.NoError(t, gerr)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}

	warm()
	require.Equal(t, 1, ms.CacheStats().Entries)

	// 2. SyncMirrors with identical epoch and no flush header preserves freshly cached entry.
	syncMirrors("100", "")
	assert.Equal(t, 1, ms.CacheStats().Entries, "unchanged epoch without flush must preserve cached entry")

	// 3. SyncMirrors with bumped epoch (e.g. missed invalidation or CP restart) clears cache.
	syncMirrors("101", "")
	assert.Equal(t, 0, ms.CacheStats().Entries, "epoch change must clear stale mirror cache")

	// 4. Re-warm and send explicit FlushCache header on same epoch -> clears cache.
	warm()
	require.Equal(t, 1, ms.CacheStats().Entries)
	syncMirrors("101", "1")
	assert.Equal(t, 0, ms.CacheStats().Entries, "explicit flush header must clear mirror cache")

	// 5. Re-warm and invoke FlushCache() (tunnel OnConnected hook) -> evicts stale entries so subsequent outage returns 502.
	warm()
	require.Equal(t, 1, ms.CacheStats().Entries)
	ms.FlushCache()
	assert.Equal(t, 0, ms.CacheStats().Entries)

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	outageResp, err := cli.Get(subURL)
	require.NoError(t, err)
	_ = outageResp.Body.Close()
	assert.Equal(t, http.StatusBadGateway, outageResp.StatusCode)
}

func TestMirrorServerHWIDForwardingValidationAndCacheBypass(t *testing.T) {
	t.Parallel()

	// Direct unit check on copyMirrorRequestHeaders using validated HWID.
	dst := make(http.Header)
	src := make(http.Header)
	src.Set(headerHWID, "  device-unit-01  ")
	hwid, present, err := validateMirrorHWIDHeader(src)
	require.NoError(t, err)
	require.True(t, present)
	copyMirrorRequestHeaders(dst, src, hwid)
	assert.Equal(t, "device-unit-01", dst.Get(headerHWID))

	for _, badVals := range [][]string{
		{"dup-1", "dup-2"},
		{"bad\x00value"},
		{"bad\nvalue"},
		{strings.Repeat("x", maxMirrorHWIDHeaderLen+1)},
	} {
		bad := make(http.Header)
		for _, v := range badVals {
			bad.Add(headerHWID, v)
		}
		badHWID, _, badErr := validateMirrorHWIDHeader(bad)
		require.Error(t, badErr)
		assert.Empty(t, badHWID)
		cleanDst := make(http.Header)
		copyMirrorRequestHeaders(cleanDst, bad, badHWID)
		assert.Empty(t, cleanDst.Values(headerHWID))
	}

	cert, key, pool := generateTestLeafCertPEM(t, "hwid-mirror.example.com", time.Now().Add(24*time.Hour))
	port := reserveFreeTCPPort(t)

	var (
		upstreamCalls atomic.Int32
		lastHWID      atomic.Value
		emitVaryHWID  atomic.Bool
		dialFail      atomic.Bool
	)
	lastHWID.Store("")

	pipeDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		lastHWID.Store(r.Header.Get(headerHWID))
		if emitVaryHWID.Load() {
			w.Header().Add("Vary", headerHWID)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "payload:"+r.Header.Get(headerHWID))
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost: "127.0.0.1",
		DialSubProxy: func(ctx context.Context) (net.Conn, error) {
			if dialFail.Load() {
				return nil, io.EOF
			}
			return pipeDial(ctx)
		},
	})
	defer ms.Close(context.Background())

	_, err = ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 301, Domain: "hwid-mirror.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "hwid-mirror.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	subURL := "https://hwid-mirror.example.com:" + strconv.Itoa(port) + "/s/token-hwid-12345678?format=vless"

	// 1. Non-HWID request warms shared cache.
	r1, err := cli.Get(subURL)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, r1.Body)
	_ = r1.Body.Close()
	require.Equal(t, http.StatusOK, r1.StatusCode)
	assert.Equal(t, 1, ms.CacheStats().Entries)

	// 2. Valid X-HWID request is trimmed, forwarded upstream, and never stored as a separate entry.
	reqHWID, err := http.NewRequest(http.MethodGet, subURL, nil)
	require.NoError(t, err)
	reqHWID.Header.Set(headerHWID, "  phone-hwid-001  ")
	r2, err := cli.Do(reqHWID)
	require.NoError(t, err)
	b2, _ := io.ReadAll(r2.Body)
	_ = r2.Body.Close()
	require.Equal(t, http.StatusOK, r2.StatusCode)
	assert.Equal(t, "phone-hwid-001", lastHWID.Load())
	assert.Equal(t, "payload:phone-hwid-001", string(b2))

	// 3. Duplicate or invalid X-HWID is rejected with 400 before hitting upstream.
	beforeBad := upstreamCalls.Load()
	for _, tc := range []struct {
		name string
		vals []string
	}{
		{"duplicate", []string{"dev-a", "dev-b"}},
		{"oversized", []string{strings.Repeat("a", maxMirrorHWIDHeaderLen+1)}},
	} {
		badReq, rerr := http.NewRequest(http.MethodGet, subURL, nil)
		require.NoError(t, rerr)
		for _, v := range tc.vals {
			badReq.Header.Add(headerHWID, v)
		}
		badResp, derr := cli.Do(badReq)
		require.NoError(t, derr, tc.name)
		_ = badResp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, badResp.StatusCode, tc.name)
	}
	assert.Equal(t, beforeBad, upstreamCalls.Load())

	// 4. Response carrying Vary: X-HWID evicts prior cached non-HWID entry and is not cached.
	emitVaryHWID.Store(true)
	r3, err := cli.Get(subURL)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, r3.Body)
	_ = r3.Body.Close()
	require.Equal(t, http.StatusOK, r3.StatusCode)
	assert.Equal(t, 0, ms.CacheStats().Entries)

	// 5. Re-warm without Vary: X-HWID, then verify X-HWID request during outage gets 502 (never cached payload).
	emitVaryHWID.Store(false)
	r4, err := cli.Get(subURL)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, r4.Body)
	_ = r4.Body.Close()
	require.Equal(t, 1, ms.CacheStats().Entries)

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	outageHWIDReq, err := http.NewRequest(http.MethodGet, subURL, nil)
	require.NoError(t, err)
	outageHWIDReq.Header.Set(headerHWID, "unbound-device-999")
	r5, err := cli.Do(outageHWIDReq)
	require.NoError(t, err)
	_ = r5.Body.Close()
	assert.Equal(t, http.StatusBadGateway, r5.StatusCode)
	assert.Empty(t, r5.Header.Get(HeaderMirrorCache))
}
