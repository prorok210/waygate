package sub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/subutil"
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

// DynamicHandlerConfig provides runtime-updatable settings for the subscription
// HTTP handler without restarting the listener.
type DynamicHandlerConfig struct {
	BaseURL    string
	MirrorURLs []string
	Prefix     string
	PageConfig *PageConfig
}

// Option configures the isolated subscription HTTP handler.
type Option func(*handlerConfig) error

type handlerConfig struct {
	clock                  func() time.Time
	baseURL                string
	mirrorURLs             []string
	logger                 *slog.Logger
	rateLimitPerMin        int
	rateLimitBurst         int
	rateLimitMaxEntries    int
	trustProxy             bool
	trustedProxies         []netip.Prefix
	strictSingBoxTransport bool
	dynamicConfig          func() DynamicHandlerConfig
	deviceTracker          DeviceTracker
}

// WithDeviceTracker configures an explicit HWID device tracker. When unset, NewHandler
// automatically uses provider if it implements DeviceTracker.
func WithDeviceTracker(dt DeviceTracker) Option {
	return func(cfg *handlerConfig) error {
		cfg.deviceTracker = dt
		return nil
	}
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
		normalized, err := validateBaseURL(baseURL)
		if err != nil {
			return err
		}
		cfg.baseURL = normalized
		return nil
	}
}

// WithMirrorURLs sets optional mirror base URLs (e.g. ["https://sub-ru.example.com"])
// used to derive Profile.MirrorURLs when a Provider leaves them empty.
func WithMirrorURLs(mirrorURLs []string) Option {
	return func(cfg *handlerConfig) error {
		normalized, err := validateMirrorBaseURLs(mirrorURLs)
		if err != nil {
			return err
		}
		cfg.mirrorURLs = normalized
		return nil
	}
}

func validateMirrorBaseURLs(mirrorURLs []string) ([]string, error) {
	if len(mirrorURLs) > MaxMirrorURLs {
		return nil, fmt.Errorf("mirror_urls must not exceed %d entries", MaxMirrorURLs)
	}
	if len(mirrorURLs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(mirrorURLs))
	out := make([]string, 0, len(mirrorURLs))
	for _, raw := range mirrorURLs {
		norm, err := validateBaseURL(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid mirror url: %w", err)
		}
		key := strings.ToLower(norm)
		if _, dup := seen[key]; dup {
			return nil, errors.New("duplicate mirror url")
		}
		seen[key] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

// ValidateBaseURL validates and normalizes an external http(s)://host[:port] origin
// fail-closed, rejecting control characters, whitespace, credentials, queries,
// fragments, non-root paths, trailing empty ports, and invalid hostnames.
func ValidateBaseURL(baseURL string) (string, error) {
	return validateBaseURL(baseURL)
}

func validateBaseURL(baseURL string) (string, error) {
	if err := validateNoControl(baseURL, "base_url"); err != nil {
		return "", err
	}
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return "", errors.New("base url must not be empty")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("invalid base url")
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return "", errors.New("base url must have http/https scheme and host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("base url must contain only scheme and host")
	}
	cleanHost, err := parseCleanOriginHostPort(u.Host, scheme)
	if err != nil {
		return "", errors.New("invalid base url host")
	}
	return scheme + "://" + cleanHost, nil
}

func parseCleanOriginHostPort(rawHost, scheme string) (string, error) {
	if rawHost == "" {
		return "", errors.New("empty origin host")
	}
	for i := 0; i < len(rawHost); i++ {
		if rawHost[i] <= 0x20 || rawHost[i] >= 0x7f {
			return "", errors.New("origin host contains non-ascii or control character")
		}
	}
	if strings.ContainsAny(rawHost, "/\\?#@%'\"<>`&;$") {
		return "", errors.New("origin host contains forbidden character")
	}
	hostPart, portPart, err := splitOriginHostPort(rawHost)
	if err != nil {
		return "", err
	}
	if portPart != "" {
		if err := validateOriginPort(portPart); err != nil {
			return "", err
		}
		if isDefaultSchemePort(scheme, portPart) {
			portPart = ""
		}
	}
	cleanHost, isIPv6, err := parseCleanHost(hostPart)
	if err != nil {
		return "", err
	}
	cleanHost = strings.ToLower(cleanHost)
	if portPart != "" {
		return net.JoinHostPort(cleanHost, portPart), nil
	}
	if isIPv6 {
		return "[" + cleanHost + "]", nil
	}
	return cleanHost, nil
}

func splitOriginHostPort(rawHost string) (string, string, error) {
	if strings.HasPrefix(rawHost, "[") {
		if strings.HasSuffix(rawHost, "]") {
			return rawHost, "", nil
		}
		host, port, err := net.SplitHostPort(rawHost)
		if err != nil || port == "" {
			return "", "", errors.New("invalid bracketed host:port")
		}
		return "[" + host + "]", port, nil
	}
	if strings.ContainsRune(rawHost, ':') {
		if strings.Count(rawHost, ":") > 1 {
			return "", "", errors.New("ipv6 host must be bracketed")
		}
		host, port, err := net.SplitHostPort(rawHost)
		if err != nil || port == "" {
			return "", "", errors.New("invalid host:port")
		}
		return host, port, nil
	}
	return rawHost, "", nil
}

func validateOriginPort(port string) error {
	if len(port) == 0 || len(port) > 5 || port[0] == '0' {
		return errors.New("invalid origin port")
	}
	for i := 0; i < len(port); i++ {
		if port[i] < '0' || port[i] > '9' {
			return errors.New("origin port must be numeric")
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("origin port out of range")
	}
	return nil
}

func isDefaultSchemePort(scheme, port string) bool {
	return (scheme == "https" && port == "443") || (scheme == "http" && port == "80")
}

// deriveRequestBaseURL infers a validated http(s)://host[:port] origin from the
// incoming subscription request's Host header when no explicit SubBaseURL is configured
// (or to match an incoming request against configured mirror origins).
// The scheme honors rightmost X-Forwarded-Proto strictly when trustProxy is enabled
// and the immediate peer RemoteAddr matches trustedProxies (defaulting to loopback
// 127.0.0.0/8 and ::1/128 when nil); X-Forwarded-Host is intentionally ignored to
// avoid client origin-spoofing behind standard proxies that only set Host.
func deriveRequestBaseURL(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) string {
	if r == nil {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)

	remoteIP := parseRemoteIP(r.RemoteAddr)
	if trustProxy && isTrustedProxyIP(remoteIP, trustedProxies) {
		if proto := lastCSVToken(r.Header.Values("X-Forwarded-Proto")); proto != "" {
			lowerProto := strings.ToLower(proto)
			if lowerProto == "https" || lowerProto == "http" {
				scheme = lowerProto
			}
		}
	}

	cleanHost, err := parseCleanOriginHostPort(host, scheme)
	if err != nil {
		return ""
	}
	return scheme + "://" + cleanHost
}

// deriveTrustedForwardedOrigin resolves an origin from rightmost X-Forwarded-Host
// and X-Forwarded-Proto ONLY when trustProxy is enabled and r.RemoteAddr matches
// trustedProxies. Used exclusively for allowlist matching against configured
// mirror origins when the upstream proxy rewrites Host to an internal address.
func deriveTrustedForwardedOrigin(r *http.Request, trustProxy bool, trustedProxies []netip.Prefix) string {
	if r == nil || !trustProxy {
		return ""
	}
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if !isTrustedProxyIP(remoteIP, trustedProxies) {
		return ""
	}
	xfh := lastCSVToken(r.Header.Values("X-Forwarded-Host"))
	if xfh == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := lastCSVToken(r.Header.Values("X-Forwarded-Proto")); proto != "" {
		lowerProto := strings.ToLower(proto)
		if lowerProto == "https" || lowerProto == "http" {
			scheme = lowerProto
		}
	}
	cleanHost, err := parseCleanOriginHostPort(xfh, scheme)
	if err != nil {
		return ""
	}
	return scheme + "://" + cleanHost
}

func lastCSVToken(values []string) string {
	for i := len(values) - 1; i >= 0; i-- {
		parts := strings.Split(values[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if tok := strings.TrimSpace(parts[j]); tok != "" {
				return tok
			}
		}
	}
	return ""
}

// WithDynamicConfig attaches a callback evaluated on each subscription request to
// supply live-updated BaseURL, Prefix, and PageConfig without restarting the listener.
func WithDynamicConfig(fn func() DynamicHandlerConfig) Option {
	return func(cfg *handlerConfig) error {
		if fn == nil {
			return errors.New("dynamic config function must not be nil")
		}
		cfg.dynamicConfig = fn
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

// WithTrustProxy enables trusting rightmost proxy headers ONLY when the immediate
// peer RemoteAddr matches the configured trustedProxies CIDRs (defaulting to
// loopback 127.0.0.0/8 and ::1/128): X-Real-IP (preferred) or rightmost untrusted
// X-Forwarded-For for rate-limiting, and rightmost X-Forwarded-Proto for request
// scheme detection when SubBaseURL is unset (the host is taken from the HTTP Host
// header; X-Forwarded-Host is only used for allowlisted mirror matching). Defaults
// to false so untrusted callers cannot spoof client IPs or schemes.
func WithTrustProxy(trust bool) Option {
	return func(cfg *handlerConfig) error {
		cfg.trustProxy = trust
		return nil
	}
}

// WithTrustedProxies restricts which immediate peer IPs are trusted when
// WithTrustProxy(true) is enabled. A nil slice defaults to loopback
// (127.0.0.0/8, ::1/128); an explicit non-nil empty slice trusts no proxy peer.
func WithTrustedProxies(prefixes []netip.Prefix) Option {
	return func(cfg *handlerConfig) error {
		if prefixes == nil {
			cfg.trustedProxies = nil
			return nil
		}
		cp := make([]netip.Prefix, 0, len(prefixes))
		for _, pfx := range prefixes {
			if !pfx.IsValid() || pfx.Bits() == 0 || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() || pfx != pfx.Masked() {
				return errors.New("trusted proxy prefix must be a valid canonical non-/0 IPv4 or IPv6 CIDR")
			}
			cp = append(cp, pfx)
		}
		cfg.trustedProxies = cp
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
		return "", fmt.Errorf("%w: %w", ErrInvalidPrefix, err)
	}
	if strings.HasSuffix(prefix, "/") {
		return "", fmt.Errorf("%w: trailing slash not allowed", ErrInvalidPrefix)
	}

	normalized := strings.TrimPrefix(prefix, "/")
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
	mirrorURLs             []string
	logger                 *slog.Logger
	limiter                *subRateLimiter
	trustProxy             bool
	trustedProxies         []netip.Prefix
	strictSingBoxTransport bool
	dynamicConfig          func() DynamicHandlerConfig
	deviceTracker          DeviceTracker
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

	dt := cfg.deviceTracker
	if dt == nil {
		if impl, ok := provider.(DeviceTracker); ok {
			dt = impl
		}
	}

	return &subHandler{
		prefix:                 normPrefix,
		routePrefix:            "/" + normPrefix + "/",
		provider:               provider,
		clock:                  cfg.clock,
		baseURL:                cfg.baseURL,
		mirrorURLs:             append([]string(nil), cfg.mirrorURLs...),
		logger:                 cfg.logger,
		limiter:                newSubRateLimiter(cfg.rateLimitPerMin, cfg.rateLimitBurst, cfg.rateLimitMaxEntries, cfg.clock),
		trustProxy:             cfg.trustProxy,
		trustedProxies:         cfg.trustedProxies,
		strictSingBoxTransport: cfg.strictSingBoxTransport,
		dynamicConfig:          cfg.dynamicConfig,
		deviceTracker:          dt,
	}, nil
}

type resolvedRuntimeConfig struct {
	routePrefix string
	baseURL     string
	mirrorURLs  []string
	pageConfig  *PageConfig
}

func (h *subHandler) resolveRuntimeConfig(w http.ResponseWriter, r *http.Request) (resolvedRuntimeConfig, bool) {
	resolved := resolvedRuntimeConfig{
		routePrefix: h.routePrefix,
		baseURL:     h.baseURL,
		mirrorURLs:  append([]string(nil), h.mirrorURLs...),
	}
	if h.dynamicConfig == nil {
		return resolved, true
	}

	dyn := h.dynamicConfig()
	if dyn.Prefix != "" {
		normPrefix, err := ValidatePrefix(dyn.Prefix)
		if err != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_dynamic_prefix_invalid")
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return resolvedRuntimeConfig{}, false
		}
		resolved.routePrefix = "/" + normPrefix + "/"
	}
	if strings.TrimSpace(dyn.BaseURL) != "" {
		normBase, err := validateBaseURL(dyn.BaseURL)
		if err != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_dynamic_base_url_invalid")
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return resolvedRuntimeConfig{}, false
		}
		resolved.baseURL = normBase
	} else {
		// Dynamic config is authoritative: clearing BaseURL at runtime disables any
		// static startup WithBaseURL so prepareProfileCopy derives from the request.
		resolved.baseURL = ""
	}
	if len(dyn.MirrorURLs) > 0 {
		normMirrors, err := validateMirrorBaseURLs(dyn.MirrorURLs)
		if err != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_dynamic_mirror_urls_invalid")
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return resolvedRuntimeConfig{}, false
		}
		resolved.mirrorURLs = normMirrors
	} else {
		resolved.mirrorURLs = nil
	}
	if dyn.PageConfig != nil {
		cp := *dyn.PageConfig
		if len(dyn.PageConfig.EnabledApps) > 0 {
			cp.EnabledApps = append([]string(nil), dyn.PageConfig.EnabledApps...)
		}
		resolved.pageConfig = &cp
	}
	return resolved, true
}

func (h *subHandler) prepareProfileCopy(
	r *http.Request,
	profile *Profile,
	runtimeCfg resolvedRuntimeConfig,
	token string,
) Profile {
	// Copy the Profile struct and slices by value to avoid mutating provider-owned memory.
	profileCopy := *profile
	if len(profile.MirrorURLs) > 0 {
		profileCopy.MirrorURLs = append([]string(nil), profile.MirrorURLs...)
	}
	reqBase := deriveRequestBaseURL(r, h.trustProxy, h.trustedProxies...)
	if profileCopy.SubscriptionURL == "" {
		if effectiveBase := h.resolveEffectiveSubscriptionBase(r, reqBase, runtimeCfg); effectiveBase != "" {
			profileCopy.SubscriptionURL = effectiveBase + runtimeCfg.routePrefix + token
		}
	}
	if len(profileCopy.MirrorURLs) == 0 && len(runtimeCfg.mirrorURLs) > 0 {
		profileCopy.MirrorURLs = buildRuntimeMirrorURLs(runtimeCfg.mirrorURLs, runtimeCfg.routePrefix, token, profileCopy.SubscriptionURL)
	}
	if profileCopy.ActiveSubscriptionURL == "" {
		profileCopy.ActiveSubscriptionURL = h.resolveActiveMirrorURL(r, reqBase, profileCopy.SubscriptionURL, profileCopy.MirrorURLs)
	}
	if profileCopy.PageConfig == nil && runtimeCfg.pageConfig != nil {
		profileCopy.PageConfig = runtimeCfg.pageConfig
	}
	return profileCopy
}

func (h *subHandler) resolveEffectiveSubscriptionBase(r *http.Request, reqBase string, runtimeCfg resolvedRuntimeConfig) string {
	if runtimeCfg.baseURL != "" {
		return runtimeCfg.baseURL
	}
	if len(runtimeCfg.mirrorURLs) == 0 {
		return ""
	}
	// Refuse untrusted r.Host when sub_base_url is unconfigured (SEC-08):
	// only adopt an incoming origin when it matches an explicitly configured mirror.
	if matched := matchConfiguredMirrorOrigin(reqBase, runtimeCfg.mirrorURLs); matched != "" {
		return matched
	}
	if fwdOrigin := deriveTrustedForwardedOrigin(r, h.trustProxy, h.trustedProxies); fwdOrigin != "" {
		return matchConfiguredMirrorOrigin(fwdOrigin, runtimeCfg.mirrorURLs)
	}
	return ""
}

func (h *subHandler) resolveActiveMirrorURL(r *http.Request, reqBase, primarySubURL string, mirrorURLs []string) string {
	if active := matchActiveMirrorURL(reqBase, mirrorURLs); active != "" {
		return active
	}
	primaryOrigin := extractOrigin(primarySubURL)
	if primaryOrigin != "" && strings.EqualFold(reqBase, primaryOrigin) {
		return ""
	}
	if fwdOrigin := deriveTrustedForwardedOrigin(r, h.trustProxy, h.trustedProxies); fwdOrigin != "" {
		return matchActiveMirrorURL(fwdOrigin, mirrorURLs)
	}
	return ""
}

func matchConfiguredMirrorOrigin(candidateOrigin string, mirrorBases []string) string {
	if candidateOrigin == "" || len(mirrorBases) == 0 {
		return ""
	}
	for _, mBase := range mirrorBases {
		if strings.EqualFold(extractOrigin(mBase), candidateOrigin) {
			return mBase
		}
	}
	return ""
}

func buildRuntimeMirrorURLs(mirrorBases []string, routePrefix, token, primarySubURL string) []string {
	mirrors := make([]string, 0, len(mirrorBases))
	for _, mBase := range mirrorBases {
		mURL := mBase + routePrefix + token
		if strings.EqualFold(mURL, primarySubURL) {
			continue
		}
		mirrors = append(mirrors, mURL)
	}
	return mirrors
}

func matchActiveMirrorURL(reqBase string, mirrorURLs []string) string {
	if reqBase == "" || len(mirrorURLs) == 0 {
		return ""
	}
	for _, mURL := range mirrorURLs {
		if strings.EqualFold(extractOrigin(mURL), reqBase) {
			return mURL
		}
	}
	return ""
}

func extractOrigin(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	cleanHost, err := parseCleanOriginHostPort(u.Host, scheme)
	if err != nil {
		return ""
	}
	return scheme + "://" + cleanHost
}

func (h *subHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r != nil && ratelimit.IsSecureRequest(r, h.trustProxy, h.trustedProxies...) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	if r == nil || r.URL == nil || subutil.HasUnsafePath(r.URL) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return
	}

	if r.URL.Path == "/healthz" {
		serveHealthz(w, r)
		return
	}
	if !h.allowRequest(w, r) {
		return
	}

	runtimeCfg, ok := h.resolveRuntimeConfig(w, r)
	if !ok {
		return
	}

	token, format, compat, ok := h.validateSubscriptionRequest(w, r, runtimeCfg.routePrefix)
	if !ok {
		return
	}

	profile, ok := h.lookupProfile(w, r, token, format)
	if !ok {
		return
	}

	now := h.clock()
	profileCopy := h.prepareProfileCopy(r, profile, runtimeCfg, token)

	format, err := ResolveFormatForProfile(r, &profileCopy)
	if err != nil {
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return
	}

	if EffectiveStatus(&profileCopy, now) != StatusActive {
		h.serveInactiveProfile(w, r, &profileCopy, format, now)
		return
	}

	h.serveActiveProfile(w, r, token, &profileCopy, format, compat, now)
}

func serveHealthz(w http.ResponseWriter, r *http.Request) {
	if !isReadMethod(r.Method) {
		writeMethodNotAllowed(w, r)
		return
	}
	writeBytesResponse(w, r, http.StatusOK, "application/json; charset=utf-8", []byte("{\"status\":\"ok\"}\n"))
}

func (h *subHandler) allowRequest(w http.ResponseWriter, r *http.Request) bool {
	if h.limiter == nil {
		return true
	}
	key := clientRateKey(r, h.trustProxy, h.trustedProxies...)
	allowed, retryAfter := h.limiter.Allow(key)
	if allowed {
		return true
	}
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	h.logEvent(r.Context(), slog.LevelWarn, "subscription_rate_limited", "client_ip", key)
	writePlainError(w, r, http.StatusTooManyRequests, "rate limit exceeded\n")
	return false
}

func (h *subHandler) validateSubscriptionRequest(w http.ResponseWriter, r *http.Request, routePrefix string) (string, Format, string, bool) {
	path := r.URL.Path
	if !strings.HasPrefix(path, routePrefix) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return "", "", "", false
	}

	token := path[len(routePrefix):]
	if token == "" || strings.Contains(token, "/") {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return "", "", "", false
	}
	if !isReadMethod(r.Method) {
		writeMethodNotAllowed(w, r)
		return "", "", "", false
	}
	if !ValidateSubToken(token) {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return "", "", "", false
	}

	format, err := ResolveFormat(r)
	if err != nil {
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return "", "", "", false
	}
	compat, err := subutil.ResolveSingBoxCompat(r)
	if err != nil {
		writePlainError(w, r, http.StatusBadRequest, "invalid singbox_compat\n")
		return "", "", "", false
	}
	return token, format, compat, true
}

func (h *subHandler) lookupProfile(w http.ResponseWriter, r *http.Request, token string, format Format) (*Profile, bool) {
	profile, err := h.provider.GetProfileByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writePlainError(w, r, http.StatusNotFound, "not found\n")
			return nil, false
		}
		h.logEvent(r.Context(), slog.LevelError, "subscription_lookup_failed", "format", string(format))
		writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
		return nil, false
	}
	if profile == nil {
		writePlainError(w, r, http.StatusNotFound, "not found\n")
		return nil, false
	}
	return profile, true
}

func resolveHTMLRequestLang(r *http.Request) string {
	if r != nil {
		if q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang"))); q == LangEN || q == LangRU {
			return q
		}
		return r.Header.Get("Accept-Language")
	}
	return ""
}

func (h *subHandler) serveInactiveProfile(w http.ResponseWriter, r *http.Request, profile *Profile, format Format, now time.Time) {
	if format == FormatHTML {
		htmlBody, csp, renderErr := RenderHTMLWithCSP(profile, now, resolveHTMLRequestLang(r))
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		setSubscriptionHeaders(w.Header(), profile)
		setHTMLSecurityHeaders(w.Header(), csp)
		w.Header().Set(HeaderTokenInactive, "1")
		writeBytesResponse(w, r, http.StatusOK, "text/html; charset=utf-8", []byte(htmlBody))
		return
	}
	if format == FormatJSON {
		jsonBody, renderErr := RenderJSONAt(profile, now)
		if renderErr != nil {
			h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
			writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
			return
		}
		setSubscriptionHeaders(w.Header(), profile)
		w.Header().Set(HeaderTokenInactive, "1")
		writeBytesResponse(w, r, http.StatusOK, "application/json; charset=utf-8", jsonBody)
		return
	}

	setSubscriptionHeaders(w.Header(), profile)
	writeBytesResponse(w, r, http.StatusForbidden, "text/plain; charset=utf-8", []byte("subscription unavailable\n"))
}

func sanitizeHWIDHeader(raw string) (hash, prefix string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 256 {
		return "", "", false
	}
	if err := validateNoControl(trimmed, "x-hwid"); err != nil {
		return "", "", false
	}
	sum := sha256.Sum256([]byte(trimmed))
	hash = hex.EncodeToString(sum[:])
	return hash, hash[:8], true
}

func sanitizeClientUserAgent(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
		if b.Len() >= 256 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	for len(out) > 256 {
		_, size := utf8.DecodeLastRuneInString(out)
		out = out[:len(out)-size]
	}
	return out
}

// HWIDModeProvider optionally reports a subscription's configured hwid_mode
// ("off", "warn", or "enforce") so checkDeviceAccess can reject missing X-HWID
// headers on non-HTML proxy config formats when hwid_mode is "enforce".
type HWIDModeProvider interface {
	GetHWIDMode(ctx context.Context, subToken string) (string, error)
}

func (h *subHandler) hwidModeProvider() HWIDModeProvider {
	if mp, ok := h.deviceTracker.(HWIDModeProvider); ok {
		return mp
	}
	if mp, ok := h.provider.(HWIDModeProvider); ok {
		return mp
	}
	return nil
}

func addVaryHeader(h http.Header, token string) {
	for _, raw := range h.Values("Vary") {
		for _, existing := range strings.Split(raw, ",") {
			if strings.EqualFold(strings.TrimSpace(existing), token) {
				return
			}
		}
	}
	h.Add("Vary", token)
}

func (h *subHandler) checkMissingHWIDAccess(w http.ResponseWriter, r *http.Request, token string, format Format) bool {
	if format == FormatHTML {
		return true
	}
	mp := h.hwidModeProvider()
	if mp == nil {
		return true
	}
	mode, err := mp.GetHWIDMode(r.Context(), token)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writePlainError(w, r, http.StatusNotFound, "not found\n")
			return false
		}
		h.logEvent(r.Context(), slog.LevelError, "subscription_device_check_failed")
		writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
		return false
	}
	if strings.EqualFold(strings.TrimSpace(mode), "enforce") {
		setBaseSecurityHeaders(w.Header())
		addVaryHeader(w.Header(), HeaderHWID)
		writeBytesResponse(w, r, http.StatusForbidden, "text/plain; charset=utf-8", []byte("X-HWID header required\n"))
		return false
	}
	return true
}

func (h *subHandler) checkDeviceAccess(w http.ResponseWriter, r *http.Request, token string, format Format, now time.Time) (string, bool) {
	if r == nil {
		return "", true
	}
	rawValues := r.Header.Values(HeaderHWID)
	// Duplicate X-HWID headers are ambiguous and rejected fail-closed regardless of deviceTracker wiring.
	if len(rawValues) > 1 {
		writePlainError(w, r, http.StatusBadRequest, "duplicate X-HWID header\n")
		return "", false
	}
	// When hwid_mode is "enforce", missing X-HWID is rejected on non-HTML proxy config
	// formats while browser HTML portal views remain accessible.
	if len(rawValues) == 0 || strings.TrimSpace(rawValues[0]) == "" {
		return "", h.checkMissingHWIDAccess(w, r, token, format)
	}
	if h.deviceTracker == nil {
		return "", true
	}
	rawHWID := strings.TrimSpace(rawValues[0])
	hwidHash, hwidPrefix, ok := sanitizeHWIDHeader(rawHWID)
	if !ok {
		writePlainError(w, r, http.StatusBadRequest, "invalid X-HWID header\n")
		return "", false
	}
	addVaryHeader(w.Header(), HeaderHWID)
	// HEAD requests must remain side-effect free and must not bind slots or bump last_seen_at.
	if r.Method == http.MethodHead {
		return "", true
	}
	ua := sanitizeClientUserAgent(r.Header.Get("User-Agent"))
	res, err := h.deviceTracker.CheckAndRecordDevice(r.Context(), token, hwidHash, hwidPrefix, ua, now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writePlainError(w, r, http.StatusNotFound, "not found\n")
			return "", false
		}
		h.logEvent(r.Context(), slog.LevelError, "subscription_device_check_failed")
		writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
		return "", false
	}
	if !res.Allowed {
		setBaseSecurityHeaders(w.Header())
		w.Header().Set(HeaderDeviceWarning, WarningDeviceLimitExceeded)
		writeBytesResponse(w, r, http.StatusForbidden, "text/plain; charset=utf-8", []byte("device limit exceeded\n"))
		return "", false
	}
	return res.Warning, true
}

func (h *subHandler) serveActiveProfile(w http.ResponseWriter, r *http.Request, token string, profile *Profile, format Format, compat string, now time.Time) {
	deviceWarning, allowed := h.checkDeviceAccess(w, r, token, format, now)
	if !allowed {
		return
	}
	body, contentType, formatWarning, csp, ok := h.renderActiveFormat(w, r, profile, format, compat, now)
	if !ok {
		return
	}
	setSubscriptionHeaders(w.Header(), profile)
	setContentDisposition(w.Header(), profile, format)
	if deviceWarning != "" {
		w.Header().Set(HeaderDeviceWarning, deviceWarning)
	}
	if formatWarning != "" {
		w.Header().Set(HeaderFormatWarning, formatWarning)
	}
	if csp != "" {
		setHTMLSecurityHeaders(w.Header(), csp)
	}
	writeBytesResponse(w, r, http.StatusOK, contentType, body)
}

func (h *subHandler) renderActiveFormat(
	w http.ResponseWriter,
	r *http.Request,
	profile *Profile,
	format Format,
	compat string,
	now time.Time,
) (body []byte, contentType, formatWarning, csp string, ok bool) {
	switch format {
	case FormatVLESS:
		out, err := RenderVLESSAt(profile, now)
		if err != nil {
			h.writeRenderError(w, r, format)
			return nil, "", "", "", false
		}
		return []byte(out), "text/plain; charset=utf-8", "", "", true

	case FormatSingBox:
		return h.renderActiveSingBox(w, r, profile, compat, now)

	case FormatClash:
		out, err := RenderClashAt(profile, now)
		if err != nil {
			h.writeRenderError(w, r, format)
			return nil, "", "", "", false
		}
		return []byte(out), "application/yaml; charset=utf-8", "", "", true

	case FormatHTML:
		out, htmlCSP, err := RenderHTMLWithCSP(profile, now, resolveHTMLRequestLang(r))
		if err != nil {
			h.writeRenderError(w, r, format)
			return nil, "", "", "", false
		}
		return []byte(out), "text/html; charset=utf-8", "", htmlCSP, true

	case FormatJSON:
		out, err := RenderJSONAt(profile, now)
		if err != nil {
			h.writeRenderError(w, r, format)
			return nil, "", "", "", false
		}
		return out, "application/json; charset=utf-8", "", "", true

	case FormatXray:
		out, err := RenderXrayJSONAt(profile, now)
		if err != nil {
			h.writeRenderError(w, r, format)
			return nil, "", "", "", false
		}
		var warn string
		if HasNonXrayEndpoints(profile) {
			warn = WarningXrayUnsupportedProtocols
		}
		return out, "application/json; charset=utf-8", warn, "", true

	default:
		writePlainError(w, r, http.StatusBadRequest, "invalid format\n")
		return nil, "", "", "", false
	}
}

func (h *subHandler) renderActiveSingBox(
	w http.ResponseWriter,
	r *http.Request,
	profile *Profile,
	compat string,
	now time.Time,
) (body []byte, contentType, formatWarning, csp string, ok bool) {
	hasXHTTP := HasXHTTPEndpoints(profile)
	renderTarget := profile
	if hasXHTTP {
		filtered, hasCompat := FilterSingBoxCompatibleProfile(profile)
		if !hasCompat && h.strictSingBoxTransport {
			w.Header().Set(HeaderFormatWarning, WarningSingBoxXHTTPUnsupported)
			h.logEvent(r.Context(), slog.LevelWarn, "subscription_singbox_xhttp_rejected")
			writePlainError(w, r, http.StatusUnprocessableEntity, "sing-box format does not support Xray XHTTP transport; use format=vless or format=clash\n")
			return nil, "", "", "", false
		}
		if hasCompat {
			renderTarget = filtered
		}
	}
	out, err := RenderSingBoxWithOptions(renderTarget, now, RenderOptions{SingboxCompat: compat})
	if err != nil {
		h.writeRenderError(w, r, FormatSingBox)
		return nil, "", "", "", false
	}
	if hasXHTTP {
		formatWarning = WarningSingBoxXHTTPUnsupported
	}
	return out, "application/json; charset=utf-8", formatWarning, "", true
}

func (h *subHandler) writeRenderError(w http.ResponseWriter, r *http.Request, format Format) {
	h.logEvent(r.Context(), slog.LevelError, "subscription_render_failed", "format", string(format))
	writePlainError(w, r, http.StatusInternalServerError, "internal server error\n")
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

func setBaseSecurityHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
}

func setHTMLSecurityHeaders(h http.Header, csp string) {
	if csp == "" {
		csp = HTMLContentSecurityPolicy()
	}
	h.Set("Content-Security-Policy", csp)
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
	//nolint:gosec // G705: body is produced by strict encoders (html/template, JSON, YAML, base64 VLESS) with explicit Content-Type, nosniff, and strict CSP headers.
	_, _ = w.Write(body)
}
