package ratelimit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestAccountBackoffExponentialCapResetAndEvictionProtection(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	b := NewAccountBackoff(AccountBackoffConfig{
		Threshold:  5,
		BaseDelay:  5 * time.Second,
		Multiplier: 3,
		MaxDelay:   5 * time.Minute,
		IdleReset:  15 * time.Minute,
		MaxEntries: 4,
		Now:        func() time.Time { return now },
	})

	// First 4 failures do not block.
	for i := 0; i < 4; i++ {
		allowed, wait := b.Check("Admin")
		if !allowed || wait != 0 {
			t.Fatalf("attempt %d: expected allowed, got allowed=%v wait=%v", i, allowed, wait)
		}
		if d := b.RecordFailure("admin"); d != 0 {
			t.Fatalf("attempt %d: expected zero delay, got %v", i, d)
		}
	}

	// 5th failure triggers 5s, 6th 15s, 7th 45s, 8th 135s, 9th capped at 5m.
	wantDelays := []time.Duration{
		5 * time.Second,
		15 * time.Second,
		45 * time.Second,
		135 * time.Second,
		5 * time.Minute,
		5 * time.Minute,
	}
	for i, want := range wantDelays {
		got := b.RecordFailure("ADMIN")
		if got != want {
			t.Fatalf("step %d: got delay %v, want %v", i, got, want)
		}
		allowed, wait := b.Check("admin")
		if allowed || wait != want {
			t.Fatalf("step %d: expected blocked for %v, got allowed=%v wait=%v", i, want, allowed, wait)
		}
		now = now.Add(want)
		allowed, _ = b.Check("admin")
		if !allowed {
			t.Fatalf("step %d: expected unblocked after %v", i, want)
		}
	}

	// Re-block admin and flood with distinct usernames to prove throttled entry is protected from eviction.
	b.RecordFailure("admin")
	for i := 0; i < 10; i++ {
		b.RecordFailure(fmt.Sprintf("spam-%d", i))
	}
	if b.Len() > 4 {
		t.Fatalf("expected bounded entries <= 4, got %d", b.Len())
	}
	if allowed, _ := b.Check("admin"); allowed {
		t.Fatal("actively backed-off account must not be evicted by random-username spray")
	}

	// Another user is unaffected by admin's backoff.
	if allowed, _ := b.Check("other-user"); !allowed {
		t.Fatal("distinct username must remain unaffected")
	}

	// Reset clears backoff immediately.
	b.Reset("admin")
	if allowed, _ := b.Check("admin"); !allowed {
		t.Fatal("Reset must clear backoff")
	}

	// IdleReset clears stale failures automatically.
	b.RecordFailure("idle-user")
	now = now.Add(16 * time.Minute)
	if allowed, _ := b.Check("idle-user"); !allowed {
		t.Fatal("expected idle-user allowed")
	}
	if b.Len() >= 4 {
		// idle-user was purged on Check.
		if _, exists := b.entries["idle-user"]; exists {
			t.Fatal("expected idle-user purged after idle reset")
		}
	}
}

func TestClientIPAndIsSecureRequest(t *testing.T) {
	t.Parallel()

	trusted := []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}

	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/", nil)
	req.RemoteAddr = "10.250.0.5:44321"
	req.Header.Set("X-Real-IP", "2001:db8:abcd:1234::99")
	req.Header.Set("X-Forwarded-Proto", "http, https")

	if got := ClientIP(req, false, trusted...); got != "10.250.0.5" {
		t.Fatalf("trustProxy=false: got %q, want 10.250.0.5", got)
	}
	if got := ClientIP(req, true, trusted...); got != "2001:db8:abcd:1234::/64" {
		t.Fatalf("trustProxy=true IPv6 /64: got %q, want 2001:db8:abcd:1234::/64", got)
	}
	if IsSecureRequest(req, false, trusted...) {
		t.Fatal("expected false when trustProxy=false")
	}
	if !IsSecureRequest(req, true, trusted...) {
		t.Fatal("expected true for trusted proxy with X-Forwarded-Proto: https")
	}
}
