package sub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandler_RateLimitInvalidOptionsFailClosed(t *testing.T) {
	t.Parallel()
	prov := &stubProvider{}
	for _, tc := range []struct {
		maxPerMin int
		burst     int
	}{
		{0, 10},
		{-1, 10},
		{60, 0},
		{60, -5},
	} {
		_, err := NewHandler("/s", prov, WithRateLimit(tc.maxPerMin, tc.burst))
		require.Errorf(t, err, "WithRateLimit(%d, %d)", tc.maxPerMin, tc.burst)
	}
}

func TestHandler_RateLimitEnforcedWithoutHittingProviderAndHealthzExempt(t *testing.T) {
	t.Parallel()
	cur := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return cur
	}
	advance := func(d time.Duration) {
		mu.Lock()
		cur = cur.Add(d)
		mu.Unlock()
	}

	p := sampleActiveProfile(cur)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov,
		WithClock(clock),
		WithRateLimit(60, 3),
	)
	require.NoError(t, err, "NewHandler")

	makeReq := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "198.51.100.42:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// First 3 requests consume burst and hit provider.
	for i := 0; i < 3; i++ {
		rec := makeReq("/s/" + p.SubToken + "?format=vless")
		require.Equalf(t, http.StatusOK, rec.Code, "request %d", i+1)
	}
	require.Equal(t, int64(3), prov.calls.Load())

	// 4th and 5th requests must be rejected with 429 + Retry-After WITHOUT calling Provider.
	for i := 0; i < 2; i++ {
		rec := makeReq("/s/" + p.SubToken + "?format=vless")
		require.Equalf(t, http.StatusTooManyRequests, rec.Code, "throttled request %d", i+1)
		ra, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		require.NoError(t, err, "Retry-After header")
		assert.GreaterOrEqual(t, ra, 1)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.NotContains(t, rec.Body.String(), p.SubToken, "429 response leaked token")
		assert.NotContains(t, rec.Body.String(), p.VLESSUUID, "429 response leaked UUID")
	}
	require.Equal(t, int64(3), prov.calls.Load(), "provider calls increased during rate limiting")

	// /healthz remains exempt from rate limiting for the same throttled IP.
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "/healthz", nil)
		req.RemoteAddr = "198.51.100.42:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equalf(t, http.StatusOK, rec.Code, "%s /healthz from throttled IP", method)
	}

	// Advance 1s at 60 req/min (1 token/sec): exactly 1 request succeeds, next is 429.
	advance(time.Second)
	require.Equal(t, http.StatusOK, makeReq("/s/"+p.SubToken+"?format=vless").Code)
	require.Equal(t, int64(4), prov.calls.Load())
	require.Equal(t, http.StatusTooManyRequests, makeReq("/s/"+p.SubToken+"?format=vless").Code)
}

func TestHandler_RateLimitIPv6Prefix64Bucketing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithRateLimit(60, 2),
	)
	require.NoError(t, err, "NewHandler")

	sendFrom := func(remoteAddr string) int {
		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// Distinct host addresses in the SAME /64 share one bucket.
	require.Equal(t, http.StatusOK, sendFrom("[2001:db8:abcd:1234::1]:1111"))
	require.Equal(t, http.StatusOK, sendFrom("[2001:db8:abcd:1234:dead:beef:cafe:1]:2222"))
	require.Equal(t, http.StatusTooManyRequests, sendFrom("[2001:db8:abcd:1234:ffff::99]:3333"))

	// A different /64 prefix gets an independent bucket.
	require.Equal(t, http.StatusOK, sendFrom("[2001:db8:abcd:5678::1]:4444"))

	// IPv4-mapped IPv6 addresses unmap to individual IPv4 buckets (not ::/64).
	require.Equal(t, http.StatusOK, sendFrom("[::ffff:203.0.113.10]:1111"))
	require.Equal(t, http.StatusOK, sendFrom("203.0.113.10:2222"))
	require.Equal(t, http.StatusTooManyRequests, sendFrom("[::ffff:203.0.113.10]:3333"))
	require.Equal(t, http.StatusOK, sendFrom("[::ffff:203.0.113.11]:4444"))
}

func TestHandler_RateLimitTrustProxyLoopbackOnly(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	// 1. Default trustProxy=false ignores X-Real-IP / X-Forwarded-For even from loopback.
	t.Run("default_ignores_proxy_headers", func(t *testing.T) {
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
		)
		require.NoError(t, err, "NewHandler")
		for i, spoof := range []string{"198.51.100.1", "198.51.100.2"} {
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("X-Real-IP", spoof)
			req.Header.Set("X-Forwarded-For", spoof)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			want := http.StatusOK
			if i == 1 {
				want = http.StatusTooManyRequests
			}
			require.Equalf(t, want, rec.Code, "req %d", i+1)
		}
	})

	// 2. trustProxy=true ignores headers when RemoteAddr is non-loopback.
	t.Run("non_loopback_ignores_proxy_headers", func(t *testing.T) {
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
			WithTrustProxy(true),
		)
		require.NoError(t, err, "NewHandler")
		for i, spoof := range []string{"203.0.113.1", "203.0.113.2"} {
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			req.RemoteAddr = "198.51.100.99:40000"
			req.Header.Set("X-Real-IP", spoof)
			req.Header.Set("X-Forwarded-For", spoof)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			want := http.StatusOK
			if i == 1 {
				want = http.StatusTooManyRequests
			}
			require.Equalf(t, want, rec.Code, "non-loopback req %d", i+1)
		}
	})

	// 3. trustProxy=true from loopback (127.0.0.1 & ::1): X-Real-IP preferred over XFF,
	// rightmost XFF fallback, and IPv6 /64 bucketing applied to proxy headers.
	t.Run("loopback_prefers_xrealip_then_rightmost_xff_with_ipv6_bucketing", func(t *testing.T) {
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
			WithTrustProxy(true),
		)
		require.NoError(t, err, "NewHandler")

		// X-Real-IP wins over spoofed X-Forwarded-For.
		req1 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req1.RemoteAddr = "127.0.0.1:40001"
		req1.Header.Set("X-Real-IP", "198.51.100.50")
		req1.Header.Set("X-Forwarded-For", "203.0.113.1")
		rec1 := httptest.NewRecorder()
		h.ServeHTTP(rec1, req1)
		require.Equal(t, http.StatusOK, rec1.Code)

		// Same X-Real-IP with different spoofed XFF must hit the same bucket -> 429.
		req2 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req2.RemoteAddr = "[::1]:40002"
		req2.Header.Set("X-Real-IP", "198.51.100.50")
		req2.Header.Set("X-Forwarded-For", "203.0.113.99")
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		require.Equal(t, http.StatusTooManyRequests, rec2.Code)

		// Fallback to rightmost valid IP across multiple X-Forwarded-For header lines.
		req3 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req3.RemoteAddr = "127.0.0.1:40003"
		req3.Header.Add("X-Forwarded-For", "192.0.2.1")
		req3.Header.Add("X-Forwarded-For", "192.0.2.2, 2001:db8:cafe:1::10")
		rec3 := httptest.NewRecorder()
		h.ServeHTTP(rec3, req3)
		require.Equal(t, http.StatusOK, rec3.Code)

		// Another address in same /64 via X-Real-IP shares bucket -> 429.
		req4 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req4.RemoteAddr = "127.0.0.1:40004"
		req4.Header.Set("X-Real-IP", "2001:db8:cafe:1:abcd::99")
		rec4 := httptest.NewRecorder()
		h.ServeHTTP(rec4, req4)
		require.Equal(t, http.StatusTooManyRequests, rec4.Code)
	})

	// 4. Custom trusted_proxies CIDRs allow external reverse-proxy peers (e.g. wg0/Docker),
	// reject peers outside the CIDR, and reject invalid CIDR options fail-closed.
	t.Run("custom_trusted_proxies_cidr", func(t *testing.T) {
		_, err := NewHandler("/s", prov,
			WithTrustProxy(true),
			WithTrustedProxies([]netip.Prefix{netip.MustParsePrefix("::ffff:127.0.0.1/128")}),
		)
		require.Error(t, err, "expected IPv4-mapped IPv6 CIDR rejected")

		_, err = NewHandler("/s", prov,
			WithTrustProxy(true),
			WithTrustedProxies([]netip.Prefix{netip.MustParsePrefix("10.250.0.5/24")}),
		)
		require.Error(t, err, "expected non-canonical unmasked CIDR rejected")

		for _, catchAll := range []netip.Prefix{
			netip.MustParsePrefix("0.0.0.0/0"),
			netip.MustParsePrefix("::/0"),
		} {
			_, err = NewHandler("/s", prov,
				WithTrustProxy(true),
				WithTrustedProxies([]netip.Prefix{catchAll}),
			)
			require.Errorf(t, err, "expected /0 catch-all CIDR %s rejected", catchAll)

			reqCatchAll := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			reqCatchAll.RemoteAddr = "198.51.100.9:41000"
			reqCatchAll.Header.Set("X-Real-IP", "203.0.113.55")
			require.Equal(t, "198.51.100.9", clientRateKey(reqCatchAll, true, catchAll), "catch-all CIDR %s must fail closed", catchAll)
		}

		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
			WithTrustProxy(true),
			WithTrustedProxies([]netip.Prefix{
				netip.MustParsePrefix("10.250.0.0/24"),
				netip.MustParsePrefix("fd00:db8::/48"),
			}),
		)
		require.NoError(t, err)

		// Trusted wg0 proxy forwards distinct client IPs -> separate buckets.
		req1 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req1.RemoteAddr = "10.250.0.2:41001"
		req1.Header.Set("X-Real-IP", "198.51.100.10")
		rec1 := httptest.NewRecorder()
		h.ServeHTTP(rec1, req1)
		require.Equal(t, http.StatusOK, rec1.Code)

		req2 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req2.RemoteAddr = "10.250.0.2:41002"
		req2.Header.Set("X-Real-IP", "198.51.100.11")
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		require.Equal(t, http.StatusOK, rec2.Code)

		// Multi-hop X-Forwarded-For peels intermediate trusted proxy (10.250.0.2)
		// so distinct real clients behind a 2-hop chain get separate buckets, while
		// repeat requests for the same client hit 429 regardless of spoofed left IP.
		reqHop1 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqHop1.RemoteAddr = "10.250.0.3:41006"
		reqHop1.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.70, 10.250.0.2")
		recHop1 := httptest.NewRecorder()
		h.ServeHTTP(recHop1, reqHop1)
		require.Equal(t, http.StatusOK, recHop1.Code)

		reqHop2 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqHop2.RemoteAddr = "10.250.0.3:41007"
		reqHop2.Header.Set("X-Forwarded-For", "203.0.113.2, 198.51.100.71, 10.250.0.2")
		recHop2 := httptest.NewRecorder()
		h.ServeHTTP(recHop2, reqHop2)
		require.Equal(t, http.StatusOK, recHop2.Code)

		reqHop1Repeat := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqHop1Repeat.RemoteAddr = "10.250.0.3:41008"
		reqHop1Repeat.Header.Set("X-Forwarded-For", "203.0.113.99, 198.51.100.70, 10.250.0.2")
		recHop1Repeat := httptest.NewRecorder()
		h.ServeHTTP(recHop1Repeat, reqHop1Repeat)
		require.Equal(t, http.StatusTooManyRequests, recHop1Repeat.Code)

		// Same client IP through trusted ULA proxy hits the same bucket -> 429.
		req3 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req3.RemoteAddr = "[fd00:db8::2]:41003"
		req3.Header.Set("X-Real-IP", "198.51.100.10")
		rec3 := httptest.NewRecorder()
		h.ServeHTTP(rec3, req3)
		require.Equal(t, http.StatusTooManyRequests, rec3.Code)

		// Untrusted peer (not in custom CIDR, even 127.0.0.1) cannot spoof X-Real-IP.
		req4 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req4.RemoteAddr = "127.0.0.1:41004"
		req4.Header.Set("X-Real-IP", "203.0.113.1")
		rec4 := httptest.NewRecorder()
		h.ServeHTTP(rec4, req4)
		require.Equal(t, http.StatusOK, rec4.Code)

		req5 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req5.RemoteAddr = "127.0.0.1:41005"
		req5.Header.Set("X-Real-IP", "203.0.113.2")
		rec5 := httptest.NewRecorder()
		h.ServeHTTP(rec5, req5)
		require.Equal(t, http.StatusTooManyRequests, rec5.Code)
	})

	// 5. Multi-hop X-Real-IP pointing to a trusted proxy evaluates X-Forwarded-For first,
	// and malformed/zoned XFF tokens stop fail-closed at the trust boundary.
	t.Run("multihop_xrealip_and_fail_closed_xff", func(t *testing.T) {
		multiProxies := []netip.Prefix{
			netip.MustParsePrefix("127.0.0.0/8"),
			netip.MustParsePrefix("10.250.0.0/24"),
		}
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
			WithTrustProxy(true),
			WithTrustedProxies(multiProxies),
		)
		require.NoError(t, err)

		// 2-hop chain: edge 10.250.0.2 -> local nginx 127.0.0.1 -> waygated.
		// nginx sets X-Real-IP: 10.250.0.2 and X-Forwarded-For: <client>, 10.250.0.2.
		reqA := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqA.RemoteAddr = "127.0.0.1:42001"
		reqA.Header.Set("X-Real-IP", "10.250.0.2")
		reqA.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.70, 10.250.0.2")
		recA := httptest.NewRecorder()
		h.ServeHTTP(recA, reqA)
		require.Equal(t, http.StatusOK, recA.Code)

		// Distinct real client through the same 2-hop chain gets its own bucket (not collapsed into 10.250.0.2).
		reqB := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqB.RemoteAddr = "127.0.0.1:42002"
		reqB.Header.Set("X-Real-IP", "10.250.0.2")
		reqB.Header.Set("X-Forwarded-For", "203.0.113.2, 198.51.100.71, 10.250.0.2")
		recB := httptest.NewRecorder()
		h.ServeHTTP(recB, reqB)
		require.Equal(t, http.StatusOK, recB.Code)

		// Repeat request for client A hits 429 even if leftmost spoofed XFF changes.
		reqARepeat := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqARepeat.RemoteAddr = "127.0.0.1:42003"
		reqARepeat.Header.Set("X-Real-IP", "::ffff:10.250.0.2")
		reqARepeat.Header.Set("X-Forwarded-For", "203.0.113.99, 198.51.100.70, 10.250.0.2")
		recARepeat := httptest.NewRecorder()
		h.ServeHTTP(recARepeat, reqARepeat)
		require.Equal(t, http.StatusTooManyRequests, recARepeat.Code)

		// Fallback to X-Real-IP when XFF is absent.
		reqNoXFF := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqNoXFF.RemoteAddr = "127.0.0.1:42004"
		reqNoXFF.Header.Set("X-Real-IP", "10.250.0.2")
		require.Equal(t, "10.250.0.2", clientRateKey(reqNoXFF, true, multiProxies...))

		// Empty/malformed/host:port/zoned XFF tokens stop fail-closed without walking into attacker-supplied left tokens.
		for _, badXFF := range []string{
			"203.0.113.1, unknown, 10.250.0.2",
			"203.0.113.1, 198.51.100.77:54321, 10.250.0.2",
			"203.0.113.1, fe80::1%eth0, 10.250.0.2",
			"203.0.113.1, , 10.250.0.2",
		} {
			reqBadHop := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			reqBadHop.RemoteAddr = "127.0.0.1:42005"
			reqBadHop.Header.Set("X-Forwarded-For", badXFF)
			require.Equal(t, "10.250.0.2", clientRateKey(reqBadHop, true, multiProxies...), "XFF=%q", badXFF)
		}

		for _, badSingleHop := range []string{
			"203.0.113.1, unknown",
			"203.0.113.1, fe80::1%eth0",
			"203.0.113.1, ",
		} {
			reqBadSingle := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			reqBadSingle.RemoteAddr = "127.0.0.1:42006"
			reqBadSingle.Header.Set("X-Forwarded-For", badSingleHop)
			require.Equal(t, "127.0.0.1", clientRateKey(reqBadSingle, true, multiProxies...), "XFF=%q", badSingleHop)
		}

		// Trailing empty XFF header line stops fail-closed without falling back to an earlier spoofed header line.
		reqTrailingEmptyLine := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqTrailingEmptyLine.RemoteAddr = "127.0.0.1:42007"
		reqTrailingEmptyLine.Header.Add("X-Forwarded-For", "203.0.113.1")
		reqTrailingEmptyLine.Header.Add("X-Forwarded-For", "")
		require.Equal(t, "127.0.0.1", clientRateKey(reqTrailingEmptyLine, true, multiProxies...))

		// Invalid or empty rightmost X-Real-IP does not fall back to an earlier spoofed X-Real-IP header line.
		for _, badLastXRI := range []string{"invalid", "fe80::1%eth0", ""} {
			reqBadXRI := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
			reqBadXRI.RemoteAddr = "127.0.0.1:42008"
			reqBadXRI.Header.Add("X-Real-IP", "203.0.113.1")
			reqBadXRI.Header.Add("X-Real-IP", badLastXRI)
			require.Equal(t, "127.0.0.1", clientRateKey(reqBadXRI, true, multiProxies...), "lastXRI=%q", badLastXRI)
		}

		// Legitimate client trailing comma before proxy-appended client and intermediate hop still resolves client IP.
		reqClientComma := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		reqClientComma.RemoteAddr = "127.0.0.1:42009"
		reqClientComma.Header.Set("X-Forwarded-For", "203.0.113.1, , 198.51.100.70, 10.250.0.2")
		require.Equal(t, "198.51.100.70", clientRateKey(reqClientComma, true, multiProxies...))
	})
}

func TestSubRateLimiter_BoundedEvictionProtectsThrottledBuckets(t *testing.T) {
	t.Parallel()
	cur := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return cur }

	const maxEntries = 4
	rl := newSubRateLimiter(60, 2, maxEntries, clock)

	// Exhaust abuser IP so it becomes actively throttled.
	abuser := "198.51.100.1"
	ok, _ := rl.Allow(abuser)
	require.True(t, ok, "abuser req 1")
	ok, _ = rl.Allow(abuser)
	require.True(t, ok, "abuser req 2")
	ok, retryAfter := rl.Allow(abuser)
	require.False(t, ok, "abuser req 3 should be denied")
	require.GreaterOrEqual(t, retryAfter, time.Second)

	// Flood with 20 distinct one-shot IPs (non-throttled) to attempt eviction attack.
	for i := 1; i <= 20; i++ {
		cur = cur.Add(10 * time.Millisecond) // total +200ms < 1s refill so abuser remains throttled
		key := fmt.Sprintf("203.0.113.%d", i)
		ok, _ = rl.Allow(key)
		require.Truef(t, ok, "fresh key %s unexpectedly denied", key)
		require.LessOrEqual(t, rl.Len(), maxEntries, "bucket count exceeded maxEntries")
	}

	// Abuser must STILL be tracked and denied (non-throttled entries evicted first).
	ok, _ = rl.Allow(abuser)
	require.False(t, ok, "actively throttled abuser bucket was evicted by non-throttled flood")

	// Advance past full burst refill window: Pass 1 cleans up all fully-refilled buckets.
	cur = cur.Add(5 * time.Second)
	ok, _ = rl.Allow("192.0.2.200")
	require.True(t, ok, "fresh key after refill window denied")
	assert.Equal(t, 1, rl.Len(), "expected Pass 1 to drop all fully-refilled buckets leaving 1 entry")
}

func TestSubRateLimiter_ConcurrentRaceFree(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	const maxEntries = 16
	rl := newSubRateLimiter(60, 5, maxEntries, func() time.Time { return now })

	var wg sync.WaitGroup
	var allowedHot atomic.Int64

	// 32 goroutines hammering a single key concurrently (exactly 5 must pass).
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := rl.Allow("198.51.100.7"); ok {
				allowedHot.Add(1)
			}
		}()
	}

	// 32 goroutines triggering concurrent evictions across many keys.
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("2001:db8:%x::/64", id)
			rl.Allow(key)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int64(5), allowedHot.Load(), "hot key allowed count should match exact burst 5")
	assert.LessOrEqual(t, rl.Len(), maxEntries, "concurrent bucket count exceeded maxEntries")
}

func TestHandler_DefaultRateLimitActiveOutOfTheBox(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err, "NewHandler")

	for i := 0; i < DefaultRateLimitBurst; i++ {
		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.RemoteAddr = "198.51.100.77:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equalf(t, http.StatusOK, rec.Code, "default burst req %d", i+1)
	}

	reqOver := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
	reqOver.RemoteAddr = "198.51.100.77:12345"
	recOver := httptest.NewRecorder()
	h.ServeHTTP(recOver, reqOver)
	require.Equal(t, http.StatusTooManyRequests, recOver.Code)
	assert.Equal(t, int64(DefaultRateLimitBurst), prov.calls.Load())
}

func TestHandler_RateLimitTrustedProxiesMirrorCIDR(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.250.0.0/24"),
	}

	h, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithRateLimit(60, 1),
		WithTrustProxy(true),
		WithTrustedProxies(trusted),
	)
	require.NoError(t, err)

	// Client A via RU-relay overlay proxy (10.250.0.2) uses X-Real-IP bucket.
	reqA1 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqA1.RemoteAddr = "10.250.0.2:41001"
	reqA1.Header.Set("X-Real-IP", "198.51.100.10")
	recA1 := httptest.NewRecorder()
	h.ServeHTTP(recA1, reqA1)
	require.Equal(t, http.StatusOK, recA1.Code)

	// Same client A via multi-hop X-Forwarded-For (skipping trusted 10.250.0.2 hop) hits the same bucket -> 429.
	reqA2 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqA2.RemoteAddr = "127.0.0.1:41002"
	reqA2.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.10, 10.250.0.2")
	recA2 := httptest.NewRecorder()
	h.ServeHTTP(recA2, reqA2)
	require.Equal(t, http.StatusTooManyRequests, recA2.Code)

	// Client B via the same RU-relay proxy (10.250.0.2) gets an independent bucket -> 200.
	reqB := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqB.RemoteAddr = "10.250.0.2:41003"
	reqB.Header.Set("X-Real-IP", "198.51.100.20")
	recB := httptest.NewRecorder()
	h.ServeHTTP(recB, reqB)
	require.Equal(t, http.StatusOK, recB.Code)

	// Multi-hop (RU-relay 10.250.0.2 -> local Nginx 127.0.0.1 setting X-Real-IP: 10.250.0.2):
	// skips trusted proxy IP in X-Real-IP and falls through to rightmost untrusted X-Forwarded-For,
	// so distinct clients behind the relay get independent buckets instead of colliding on 10.250.0.2.
	reqC := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqC.RemoteAddr = "127.0.0.1:41010"
	reqC.Header.Set("X-Real-IP", "10.250.0.2")
	reqC.Header.Set("X-Forwarded-For", "198.51.100.21, 10.250.0.2")
	recC := httptest.NewRecorder()
	h.ServeHTTP(recC, reqC)
	require.Equal(t, http.StatusOK, recC.Code)

	reqD := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqD.RemoteAddr = "127.0.0.1:41011"
	reqD.Header.Set("X-Real-IP", "10.250.0.2")
	reqD.Header.Set("X-Forwarded-For", "198.51.100.22, 10.250.0.2")
	recD := httptest.NewRecorder()
	h.ServeHTTP(recD, reqD)
	require.Equal(t, http.StatusOK, recD.Code)

	// Client C second request hits client C's bucket -> 429.
	reqC2 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqC2.RemoteAddr = "127.0.0.1:41012"
	reqC2.Header.Set("X-Real-IP", "10.250.0.2")
	reqC2.Header.Set("X-Forwarded-For", "198.51.100.21, 10.250.0.2")
	recC2 := httptest.NewRecorder()
	h.ServeHTTP(recC2, reqC2)
	require.Equal(t, http.StatusTooManyRequests, recC2.Code)

	// Untrusted proxy outside 10.250.0.0/24 cannot spoof X-Real-IP to bypass rate limit.
	reqUntrusted1 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqUntrusted1.RemoteAddr = "10.250.1.2:41004"
	reqUntrusted1.Header.Set("X-Real-IP", "198.51.100.30")
	recUntrusted1 := httptest.NewRecorder()
	h.ServeHTTP(recUntrusted1, reqUntrusted1)
	require.Equal(t, http.StatusOK, recUntrusted1.Code)

	reqUntrusted2 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
	reqUntrusted2.RemoteAddr = "10.250.1.2:41005"
	reqUntrusted2.Header.Set("X-Real-IP", "198.51.100.31")
	recUntrusted2 := httptest.NewRecorder()
	h.ServeHTTP(recUntrusted2, reqUntrusted2)
	require.Equal(t, http.StatusTooManyRequests, recUntrusted2.Code)

	// Explicit empty non-nil trustedProxies trusts no peer even on loopback.
	hNone, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithRateLimit(60, 1),
		WithTrustProxy(true),
		WithTrustedProxies([]netip.Prefix{}),
	)
	require.NoError(t, err)
	for i, spoof := range []string{"198.51.100.40", "198.51.100.41"} {
		req := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=vless", nil)
		req.RemoteAddr = "127.0.0.1:42000"
		req.Header.Set("X-Real-IP", spoof)
		rec := httptest.NewRecorder()
		hNone.ServeHTTP(rec, req)
		if i == 0 {
			require.Equal(t, http.StatusOK, rec.Code)
		} else {
			require.Equal(t, http.StatusTooManyRequests, rec.Code)
		}
	}
}
