package auth

import (
	"net/http"
	"net/netip"

	"github.com/prorok210/waygate/internal/ratelimit"
)

const (
	DefaultRateLimitMax        = ratelimit.DefaultMax
	DefaultRateLimitWindow     = ratelimit.DefaultWindow
	DefaultRateLimitMaxEntries = ratelimit.DefaultMaxEntries
)

// RateLimiter is a bounded in-memory sliding-window rate limiter keyed by client IP.
type RateLimiter = ratelimit.Limiter

// RateLimiterConfig configures a RateLimiter.
type RateLimiterConfig = ratelimit.Config

// NewRateLimiter creates a bounded sliding-window RateLimiter with safe defaults.
func NewRateLimiter(cfg RateLimiterConfig) *RateLimiter {
	return ratelimit.New(cfg)
}

// AccountBackoff tracks per-username consecutive failures with bounded exponential backoff.
type AccountBackoff = ratelimit.AccountBackoff

// AccountBackoffConfig configures an AccountBackoff.
type AccountBackoffConfig = ratelimit.AccountBackoffConfig

// NewAccountBackoff constructs a bounded per-account exponential backoff tracker.
func NewAccountBackoff(cfg AccountBackoffConfig) *AccountBackoff {
	return ratelimit.NewAccountBackoff(cfg)
}

// DefaultTrustedProxyPrefixes returns a fresh copy of the default loopback CIDR
// prefixes trusted when trustProxy is true and no explicit trustedProxies are given.
func DefaultTrustedProxyPrefixes() []netip.Prefix {
	return ratelimit.DefaultTrustedProxyPrefixes()
}

// ClientIP extracts a normalized client IP key for rate limiting and audit logging.
func ClientIP(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) string {
	return ratelimit.ClientIP(r, trustProxy, trustedProxies...)
}
