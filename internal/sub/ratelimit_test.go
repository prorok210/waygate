package sub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHandler_RateLimitInvalidOptionsFailClosed(t *testing.T) {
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
		if _, err := NewHandler("/s", prov, WithRateLimit(tc.maxPerMin, tc.burst)); err == nil {
			t.Errorf("WithRateLimit(%d, %d) expected error, got nil", tc.maxPerMin, tc.burst)
		}
	}
}

func TestHandler_RateLimitEnforcedWithoutHittingProviderAndHealthzExempt(t *testing.T) {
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
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}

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
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, rec.Code)
		}
	}
	if got := prov.calls.Load(); got != 3 {
		t.Fatalf("provider calls = %d, want 3", got)
	}

	// 4th and 5th requests must be rejected with 429 + Retry-After WITHOUT calling Provider.
	for i := 0; i < 2; i++ {
		rec := makeReq("/s/" + p.SubToken + "?format=vless")
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("throttled request %d status = %d, want 429", i+1, rec.Code)
		}
		ra, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		if err != nil || ra < 1 {
			t.Errorf("invalid Retry-After header %q (err=%v)", rec.Header().Get("Retry-After"), err)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("missing security headers on 429 response: %v", rec.Header())
		}
		if strings.Contains(rec.Body.String(), p.SubToken) || strings.Contains(rec.Body.String(), p.VLESSUUID) {
			t.Errorf("429 response leaked token or UUID: %q", rec.Body.String())
		}
	}
	if got := prov.calls.Load(); got != 3 {
		t.Fatalf("provider calls increased during rate limiting: got %d, want 3", got)
	}

	// /healthz remains exempt from rate limiting for the same throttled IP.
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "/healthz", nil)
		req.RemoteAddr = "198.51.100.42:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s /healthz from throttled IP status = %d, want 200", method, rec.Code)
		}
	}

	// Advance 1s at 60 req/min (1 token/sec): exactly 1 request succeeds, next is 429.
	advance(time.Second)
	if rec := makeReq("/s/" + p.SubToken + "?format=vless"); rec.Code != http.StatusOK {
		t.Fatalf("after 1s refill status = %d, want 200", rec.Code)
	}
	if got := prov.calls.Load(); got != 4 {
		t.Fatalf("provider calls after refill = %d, want 4", got)
	}
	if rec := makeReq("/s/" + p.SubToken + "?format=vless"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("immediate follow-up after 1s refill status = %d, want 429", rec.Code)
	}
}

func TestHandler_RateLimitIPv6Prefix64Bucketing(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithRateLimit(60, 2),
	)
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}

	sendFrom := func(remoteAddr string) int {
		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// Distinct host addresses in the SAME /64 share one bucket.
	if code := sendFrom("[2001:db8:abcd:1234::1]:1111"); code != http.StatusOK {
		t.Fatalf("ipv6 #1 status = %d, want 200", code)
	}
	if code := sendFrom("[2001:db8:abcd:1234:dead:beef:cafe:1]:2222"); code != http.StatusOK {
		t.Fatalf("ipv6 #2 status = %d, want 200", code)
	}
	if code := sendFrom("[2001:db8:abcd:1234:ffff::99]:3333"); code != http.StatusTooManyRequests {
		t.Fatalf("ipv6 #3 in same /64 status = %d, want 429", code)
	}

	// A different /64 prefix gets an independent bucket.
	if code := sendFrom("[2001:db8:abcd:5678::1]:4444"); code != http.StatusOK {
		t.Fatalf("ipv6 in different /64 status = %d, want 200", code)
	}

	// IPv4-mapped IPv6 addresses unmap to individual IPv4 buckets (not ::/64).
	if code := sendFrom("[::ffff:203.0.113.10]:1111"); code != http.StatusOK {
		t.Fatalf("v4-mapped #1 status = %d, want 200", code)
	}
	if code := sendFrom("203.0.113.10:2222"); code != http.StatusOK {
		t.Fatalf("v4 direct #2 status = %d, want 200", code)
	}
	if code := sendFrom("[::ffff:203.0.113.10]:3333"); code != http.StatusTooManyRequests {
		t.Fatalf("v4-mapped #3 same IPv4 status = %d, want 429", code)
	}
	if code := sendFrom("[::ffff:203.0.113.11]:4444"); code != http.StatusOK {
		t.Fatalf("v4-mapped different IPv4 status = %d, want 200", code)
	}
}

func TestHandler_RateLimitTrustProxyLoopbackOnly(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	// 1. Default trustProxy=false ignores X-Real-IP / X-Forwarded-For even from loopback.
	t.Run("default_ignores_proxy_headers", func(t *testing.T) {
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
		)
		if err != nil {
			t.Fatalf("NewHandler failed: %v", err)
		}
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
			if rec.Code != want {
				t.Fatalf("req %d status = %d, want %d", i+1, rec.Code, want)
			}
		}
	})

	// 2. trustProxy=true ignores headers when RemoteAddr is non-loopback.
	t.Run("non_loopback_ignores_proxy_headers", func(t *testing.T) {
		h, err := NewHandler("/s", prov,
			WithClock(func() time.Time { return now }),
			WithRateLimit(60, 1),
			WithTrustProxy(true),
		)
		if err != nil {
			t.Fatalf("NewHandler failed: %v", err)
		}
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
			if rec.Code != want {
				t.Fatalf("non-loopback req %d status = %d, want %d", i+1, rec.Code, want)
			}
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
		if err != nil {
			t.Fatalf("NewHandler failed: %v", err)
		}

		// X-Real-IP wins over spoofed X-Forwarded-For.
		req1 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req1.RemoteAddr = "127.0.0.1:40001"
		req1.Header.Set("X-Real-IP", "198.51.100.50")
		req1.Header.Set("X-Forwarded-For", "203.0.113.1")
		rec1 := httptest.NewRecorder()
		h.ServeHTTP(rec1, req1)
		if rec1.Code != http.StatusOK {
			t.Fatalf("req1 status = %d, want 200", rec1.Code)
		}

		// Same X-Real-IP with different spoofed XFF must hit the same bucket -> 429.
		req2 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req2.RemoteAddr = "[::1]:40002"
		req2.Header.Set("X-Real-IP", "198.51.100.50")
		req2.Header.Set("X-Forwarded-For", "203.0.113.99")
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusTooManyRequests {
			t.Fatalf("req2 same X-Real-IP status = %d, want 429", rec2.Code)
		}

		// Fallback to rightmost valid IP across multiple X-Forwarded-For header lines.
		req3 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req3.RemoteAddr = "127.0.0.1:40003"
		req3.Header.Add("X-Forwarded-For", "192.0.2.1")
		req3.Header.Add("X-Forwarded-For", "192.0.2.2, 2001:db8:cafe:1::10")
		rec3 := httptest.NewRecorder()
		h.ServeHTTP(rec3, req3)
		if rec3.Code != http.StatusOK {
			t.Fatalf("req3 XFF IPv6 status = %d, want 200", rec3.Code)
		}

		// Another address in same /64 via X-Real-IP shares bucket -> 429.
		req4 := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken, nil)
		req4.RemoteAddr = "127.0.0.1:40004"
		req4.Header.Set("X-Real-IP", "2001:db8:cafe:1:abcd::99")
		rec4 := httptest.NewRecorder()
		h.ServeHTTP(rec4, req4)
		if rec4.Code != http.StatusTooManyRequests {
			t.Fatalf("req4 same IPv6 /64 via X-Real-IP status = %d, want 429", rec4.Code)
		}
	})
}

func TestSubRateLimiter_BoundedEvictionProtectsThrottledBuckets(t *testing.T) {
	cur := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return cur }

	const maxEntries = 4
	rl := newSubRateLimiter(60, 2, maxEntries, clock)

	// Exhaust abuser IP so it becomes actively throttled.
	abuser := "198.51.100.1"
	if ok, _ := rl.Allow(abuser); !ok {
		t.Fatalf("abuser req 1 denied")
	}
	if ok, _ := rl.Allow(abuser); !ok {
		t.Fatalf("abuser req 2 denied")
	}
	if ok, retryAfter := rl.Allow(abuser); ok || retryAfter < time.Second {
		t.Fatalf("abuser req 3 got ok=%v retryAfter=%v, want denied", ok, retryAfter)
	}

	// Flood with 20 distinct one-shot IPs (non-throttled) to attempt eviction attack.
	for i := 1; i <= 20; i++ {
		cur = cur.Add(10 * time.Millisecond) // total +200ms < 1s refill so abuser remains throttled
		key := fmt.Sprintf("203.0.113.%d", i)
		if ok, _ := rl.Allow(key); !ok {
			t.Fatalf("fresh key %s unexpectedly denied", key)
		}
		if gotLen := rl.Len(); gotLen > maxEntries {
			t.Fatalf("bucket count %d exceeded maxEntries %d", gotLen, maxEntries)
		}
	}

	// Abuser must STILL be tracked and denied (non-throttled entries evicted first).
	if ok, _ := rl.Allow(abuser); ok {
		t.Fatalf("actively throttled abuser bucket was evicted by non-throttled flood")
	}

	// Advance past full burst refill window: Pass 1 cleans up all fully-refilled buckets.
	cur = cur.Add(5 * time.Second)
	if ok, _ := rl.Allow("192.0.2.200"); !ok {
		t.Fatalf("fresh key after refill window denied")
	}
	if gotLen := rl.Len(); gotLen != 1 {
		t.Fatalf("expected Pass 1 to drop all fully-refilled buckets leaving 1 entry, got %d", gotLen)
	}
}

func TestSubRateLimiter_ConcurrentRaceFree(t *testing.T) {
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

	if got := allowedHot.Load(); got != 5 {
		t.Errorf("hot key allowed count = %d, want exact burst 5", got)
	}
	if gotLen := rl.Len(); gotLen > maxEntries {
		t.Errorf("concurrent bucket count %d exceeded maxEntries %d", gotLen, maxEntries)
	}
}

func TestHandler_DefaultRateLimitActiveOutOfTheBox(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}

	for i := 0; i < DefaultRateLimitBurst; i++ {
		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.RemoteAddr = "198.51.100.77:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("default burst req %d status = %d, want 200", i+1, rec.Code)
		}
	}

	reqOver := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
	reqOver.RemoteAddr = "198.51.100.77:12345"
	recOver := httptest.NewRecorder()
	h.ServeHTTP(recOver, reqOver)
	if recOver.Code != http.StatusTooManyRequests {
		t.Fatalf("request %d exceeding default burst status = %d, want 429", DefaultRateLimitBurst+1, recOver.Code)
	}
	if prov.calls.Load() != int64(DefaultRateLimitBurst) {
		t.Fatalf("provider calls = %d, want %d", prov.calls.Load(), DefaultRateLimitBurst)
	}
}
