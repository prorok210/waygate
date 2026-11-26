package sub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	minSubTokenLen = 16
	maxSubTokenLen = 128
	maxPrefixLen   = 128
	maxSegmentLen  = 64
)

var reservedPrefixSegments = map[string]struct{}{
	"api":     {},
	"admin":   {},
	"agent":   {},
	"auth":    {},
	"login":   {},
	"logout":  {},
	"healthz": {},
	"metrics": {},
	"debug":   {},
	"static":  {},
	"assets":  {},
}

// Option configures the isolated subscription HTTP handler.
type Option func(*handlerConfig) error

type handlerConfig struct {
	clock                  func() time.Time
	baseURL                string
	logger                 *slog.Logger
	rateLimitPerMin        int
	rateLimitBurst         int
	rateLimitMaxEntries    int
	trustProxy             bool
	strictSingBoxTransport bool
}

// WithClock overrides the clock used for expiry checks (defaults to time.Now).
func WithClock(fn func() time.Time) Option {
	return func(cfg *handlerConfig) error {
		if fn == nil {
			return errors.New("clock function must not be nil")
		}
		cfg.clock = fn
		return nil
	}
}

// WithBaseURL sets the canonical external base URL (e.g. "https://sub.example.com")
// used to derive Profile.SubscriptionURL when a Provider leaves it empty.
func WithBaseURL(baseURL string) Option {
	return func(cfg *handlerConfig) error {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed == "" {
			return errors.New("base url must not be empty")
		}
		if err := validateNoControl(trimmed, "base_url"); err != nil {
			return err
		}
		u, err := url.Parse(trimmed)
		if err != nil {
			return errors.New("invalid base url")
		}
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" {
			return errors.New("base url must have http/https scheme and host")
		}
		if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return errors.New("base url must contain only scheme and host")
		}
		cfg.baseURL = scheme + "://" + u.Host
		return nil
	}
}

// WithLogger attaches a structured logger for safe, non-secret operational events.
// Logged fields never include subscription tokens or raw internal error messages.
func WithLogger(logger *slog.Logger) Option {
	return func(cfg *handlerConfig) error {
		cfg.logger = logger
		return nil
	}
}

// WithRateLimit configures the built-in bounded per-IP subscription rate limiter.
// Both maxPerMin and burst must be positive integers.
func WithRateLimit(maxPerMin, burst int) Option {
	return func(cfg *handlerConfig) error {
		if maxPerMin <= 0 || burst <= 0 {
			return errors.New("rate limit maxPerMin and burst must be positive")
		}
		cfg.rateLimitPerMin = maxPerMin
		cfg.rateLimitBurst = burst
		return nil
	}
}

// WithTrustProxy enables trusting X-Real-IP (preferred) or rightmost X-Forwarded-For
// headers for rate-limiting ONLY when the immediate peer RemoteAddr is loopback.
// Defaults to false so untrusted callers cannot spoof client IPs.
func WithTrustProxy(trust bool) Option {
	return func(cfg *handlerConfig) error {
		cfg.trustProxy = trust
		return nil
	}
}

// WithStrictSingBoxTransport fails closed with 422 Unprocessable Entity when
// format=singbox is served for a profile containing Xray XHTTP endpoints, which
// upstream sing-box does not natively support on the wire.
func WithStrictSingBoxTransport(strict bool) Option {
	return func(cfg *handlerConfig) error {
		cfg.strictSingBoxTransport = strict
		return nil
	}
}

// ValidatePrefix validates and normalizes the subscription URL prefix fail-closed.
// It accepts one or more URL-safe segments ([A-Za-z0-9_-]{1,64}), optionally with a
// single leading slash, and rejects empty values, trailing slashes, traversal segments,
// and reserved/admin root paths.
func ValidatePrefix(prefix string) (string, error) {
	if prefix == "" {
		return "", fmt.Errorf("%w: empty prefix", ErrInvalidPrefix)
	}
	if err := validateNoControl(prefix, "prefix"); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidPrefix, err)
	}
	if strings.HasSuffix(prefix, "/") {
		return "", fmt.Errorf("%w: trailing slash not allowed", ErrInvalidPrefix)
	}

	normalized := prefix
	if strings.HasPrefix(normalized, "/") {
		normalized = normalized[1:]
	}
	if normalized == "" || len(normalized) > maxPrefixLen {
		return "", fmt.Errorf("%w: invalid length", ErrInvalidPrefix)
	}

	segments := strings.Split(normalized, "/")
	for i, seg := range segments {
		if len(seg) == 0 || len(seg) > maxSegmentLen {
			return "", fmt.Errorf("%w: invalid segment", ErrInvalidPrefix)
		}
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: dot segment not allowed", ErrInvalidPrefix)
		}
		if !isSafeTokenChars(seg) {
			return "", fmt.Errorf("%w: invalid segment characters", ErrInvalidPrefix)
		}
		if i == 0 {
			if _, blocked := reservedPrefixSegments[strings.ToLower(seg)]; blocked {
				return "", fmt.Errorf("%w: reserved root segment", ErrInvalidPrefix)
			}
		}
	}
	return normalized, nil
}

// ValidateSubToken validates that token matches [A-Za-z0-9_-]{16,128}.
func ValidateSubToken(token string) bool {
	if len(token) < minSubTokenLen || len(token) > maxSubTokenLen {
		return false
	}
	return isSafeTokenChars(token)
}

func isSafeTokenChars(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

type subHandler struct {
	prefix                 string
	routePrefix            string
	provider               Provider
	clock                  func() time.Time
	baseURL                string
	logger                 *slog.Logger
	limiter                *subRateLimiter
	trustProxy             bool
	strictSingBoxTransport bool
}

// NewHandler creates a strictly isolated read-only HTTP handler serving ONLY
// GET/HEAD /<prefix>/<sub_token> and GET/HEAD /healthz.
func NewHandler(prefix string, provider Provider, opts ...Option) (http.Handler, error) {
	if provider == nil {
		return nil, errors.New("subscription provider must not be nil")
	}
	normPrefix, err := ValidatePrefix(prefix)
	if err != nil {
		return nil, err
	}

	cfg := handlerConfig{
		clock:               time.Now,
		rateLimitPerMin:     DefaultRateLimitPerMin,
		rateLimitBurst:      DefaultRateLimitBurst,
		rateLimitMaxEntries: DefaultRateLimitMaxEntries,
	}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	return &subHandler{
		prefix:                 normPrefix,
		routePrefix:            "/" + normPrefix + "/",
		provider:               provider,
		clock:                  cfg.clock,
		baseURL:                cfg.baseURL,
		logger:                 cfg.logger,
		limiter:                newSubRateLimiter(cfg.rateLimitPerMin, cfg.rateLimitBurst, cfg.rateLimitMaxEntries, cfg.clock),
		trustProxy:             cfg.trustProxy,
		strictSingBoxTransport: cfg.strictSingBoxTransport,
	}, nil
}

func (h *subHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r == nil || r.URL == nil || hasUnsafePath(r.URL) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	path := r.URL.Path

	if path == "/healthz" {
		if !isReadMethod(r.Method) {
			writeMethodNotAllowed(w, r)
			return
		}
		writeBytesResponse(w, r, http.StatusOK, "application/json; charset=utf-8", []byte("{\"status\":\"ok\"}\n"))
		return
	}

	if h.limiter != nil {
		key := clientRateKey(r, h.trustProxy)
		if allowed, retryAfter := h.limiter.Allow(key); !allowed {
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			h.logEvent(r.Context(), slog.LevelWarn, "subscription_rate_limited")
			writePlainError(w, r, http.StatusTooManyRequests, "rate limit exceeded\n")
			return
		}
	}

	if !strings.HasPrefix(path, h.routePrefix) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	token := path[len(h.routePrefix):]
	if token == "" || strings.Contains(token, "/") {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	if !isReadMethod(r.Method) {
		writeMethodNotAllowed(w, r)
		return
	}

	if !ValidateSubToken(token) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	format, err := ResolveFormat(r)
	if err != nil {
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return
	}

	profile, err := h.provider.GetProfileByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writePlainError(w, r, http.StatusNotFound, "not found\n")
			return
		}
		h.logEvent(r.Context(), slog.LevelError, "subscription_lookup_failed", "format", string(format))
		writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
		return
	}
	if profile == nil {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	now := h.clock()
	// Copy the Profile struct by value to avoid mutating provider-owned memory.
	profileCopy := *profile
	if profileCopy.SubscriptionURL == "" && h.baseURL != "" {
		profileCopy.SubscriptionURL = h.baseURL + h.routePrefix + token
	}

	format, err = ResolveFormatForProfile(r, &profileCopy)
	if err != nil {
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return
	}

	status := EffectiveStatus(&profileCopy, now)
	if status != StatusActive {
		if format == FormatHTML {
			htmlBody, renderErr := RenderHTMLAt(&profileCopy, now)
			if renderErr != nil {
				h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
				writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
				return
			}
			setSubscriptionHeaders(w.Header(), &profileCopy)
			setHTMLSecurityHeaders(w.Header())
			writeBytesResponse(w, r, http.StatusOK, "text/html; charset=utf-8", []byte(htmlBody))
			return
		}

		setSubscriptionHeaders(w.Header(), &profileCopy)
		writeBytesResponse(w, r, http.StatusForbidden, "text/plain; charset=utf-8", []byte("subscription unavailable\n"))
		return
	}

	var (
		body          []byte
		contentType   string
		isHTML        bool
		formatWarning string
	)

	switch format {
	case FormatVLESS:
		out, renderErr := RenderVLESSAt(&profileCopy, now)
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		body = []byte(out)
		contentType = "text/plain; charset=utf-8"

	case FormatSingBox:
		hasXHTTP := HasXHTTPEndpoints(&profileCopy)
		if hasXHTTP && h.strictSingBoxTransport {
			w.Header().Set(HeaderFormatWarning, WarningSingBoxXHTTPUnsupported)
			h.logEvent(r.Context(), slog.LevelWarn, "subscription_singbox_xhttp_rejected")
			writePlainError(w, r, http.StatusUnprocessableEntity, "sing-box format does not support Xray XHTTP transport; use format=vless or format=clash\n")
			return
		}
		out, renderErr := RenderSingBoxAt(&profileCopy, now)
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		if hasXHTTP {
			formatWarning = WarningSingBoxXHTTPUnsupported
		}
		body = out
		contentType = "application/json; charset=utf-8"

	case FormatClash:
		out, renderErr := RenderClashAt(&profileCopy, now)
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		body = []byte(out)
		contentType = "application/yaml; charset=utf-8"

	case FormatHTML:
		out, renderErr := RenderHTMLAt(&profileCopy, now)
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		body = []byte(out)
		contentType = "text/html; charset=utf-8"
		isHTML = true

	default:
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return
	}

	setSubscriptionHeaders(w.Header(), &profileCopy)
	if formatWarning != "" {
		w.Header().Set(HeaderFormatWarning, formatWarning)
	}
	if isHTML {
		setHTMLSecurityHeaders(w.Header())
	}
	writeBytesResponse(w, r, http.StatusOK, contentType, body)
}

func (h *subHandler) logEvent(ctx context.Context, level slog.Level, msg string, args ...any) {
	if h.logger == nil {
		return
	}
	h.logger.Log(ctx, level, msg, args...)
}

func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func hasUnsafePath(u *url.URL) bool {
	p := u.Path
	if p == "" || !strings.HasPrefix(p, "/") {
		return true
	}
	if strings.Contains(p, "..") || strings.Contains(p, "//") || strings.ContainsAny(p, "\\\x00") {
		return true
	}
	if raw := u.RawPath; raw != "" {
		rawLower := strings.ToLower(raw)
		if strings.Contains(rawLower, "..") ||
			strings.Contains(rawLower, "//") ||
			strings.Contains(rawLower, "%2f") ||
			strings.Contains(rawLower, "%5c") ||
			strings.Contains(rawLower, "%2e") ||
			strings.Contains(rawLower, "%00") {
			return true
		}
	}
	return false
}

func setBaseSecurityHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}

func setHTMLSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", HTMLContentSecurityPolicy())
	h.Set("X-Frame-Options", "DENY")
}

func writeMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "GET, HEAD")
	writePlainError(w, r, http.StatusMethodNotAllowed, "method not allowed\n")
}

func writePlainError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	setBaseSecurityHeaders(w.Header())
	writeBytesResponse(w, r, status, "text/plain; charset=utf-8", []byte(msg))
}

func writeBytesResponse(w http.ResponseWriter, r *http.Request, status int, contentType string, body []byte) {
	if w.Header().Get("Cache-Control") == "" {
		setBaseSecurityHeaders(w.Header())
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r != nil && r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}
