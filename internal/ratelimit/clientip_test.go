package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIPPrefersRightmostUntrustedXFFOverXRealIP(t *testing.T) {
	t.Parallel()

	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.250.0.0/24"),
	}

	// XFF rightmost untrusted wins over X-Real-IP.
	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	req.RemoteAddr = "127.0.0.1:4444"
	req.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.77, 10.250.0.2")
	req.Header.Set("X-Real-IP", "198.51.100.11")
	if got := ClientIP(req, true, trusted...); got != "198.51.100.77" {
		t.Fatalf("expected XFF rightmost untrusted 198.51.100.77, got %q", got)
	}

	// Malformed XFF stops fail-closed instead of falling back to X-Real-IP.
	reqBadXFF := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	reqBadXFF.RemoteAddr = "127.0.0.1:4444"
	reqBadXFF.Header.Set("X-Forwarded-For", "203.0.113.1, bogus, 10.250.0.2")
	reqBadXFF.Header.Set("X-Real-IP", "198.51.100.99")
	if got := ClientIP(reqBadXFF, true, trusted...); got != "10.250.0.2" {
		t.Fatalf("expected fail-closed XFF stop 10.250.0.2, got %q", got)
	}

	// X-Real-IP is still used when X-Forwarded-For is absent.
	reqXRIOnly := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	reqXRIOnly.RemoteAddr = "127.0.0.1:4444"
	reqXRIOnly.Header.Set("X-Real-IP", "198.51.100.44")
	if got := ClientIP(reqXRIOnly, true, trusted...); got != "198.51.100.44" {
		t.Fatalf("expected X-Real-IP fallback 198.51.100.44, got %q", got)
	}
}
