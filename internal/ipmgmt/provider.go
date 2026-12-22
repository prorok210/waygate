package ipmgmt

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	// ProviderKindCloudflare is the Cloudflare API v4 DNS provider.
	ProviderKindCloudflare = "cloudflare"

	// DefaultHTTPTimeout bounds external provider API requests.
	DefaultHTTPTimeout = 15 * time.Second
	// MaxAPIResponseBytes bounds HTTP response bodies read from provider APIs (1 MiB).
	MaxAPIResponseBytes int64 = 1 << 20
)

// Capabilities advertises which automated DNS operations a Provider supports.
type Capabilities struct {
	CanManageDNS bool `json:"can_manage_dns"`
	CanManageTXT bool `json:"can_manage_txt,omitempty"`
}

// Provider is the unified interface implemented by all DNS providers.
type Provider interface {
	Kind() string
	ValidateConfig(cfg map[string]string) error
	Capabilities() Capabilities
}

// ConnectionTestResult captures the outcome of a live provider API connectivity check.
type ConnectionTestResult struct {
	OK          bool   `json:"ok"`
	LatencyMs   int64  `json:"latency_ms"`
	Detail      string `json:"detail"`
	AccountHint string `json:"account_hint,omitempty"`
}

// ConnectionTester is implemented by providers capable of verifying live API
// reachability and credentials without mutating external DNS resources.
type ConnectionTester interface {
	Provider
	TestConnection(ctx context.Context) (ConnectionTestResult, error)
}

// DNSZone describes a DNS zone accessible via a DNSProvider (e.g., Cloudflare).
type DNSZone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
}

// ZoneLister is implemented by DNS providers capable of enumerating zones
// managed by the configured API credentials.
type ZoneLister interface {
	Provider
	ListZones(ctx context.Context) ([]DNSZone, error)
}

// DNSRecord represents a single A or AAAA DNS record mutation.
type DNSRecord struct {
	Type    string `json:"type"`              // "A" | "AAAA"
	Name    string `json:"name"`              // FQDN
	Content string `json:"content,omitempty"` // IP address; omitted when Delete is true
	TTL     int    `json:"ttl,omitempty"`     // 1 = auto in Cloudflare
	Proxied *bool  `json:"proxied,omitempty"`
	Delete  bool   `json:"delete,omitempty"` // removes the record (used to roll back created records)
}

// DNSUpdateRequest updates or creates DNS A/AAAA records in a zone.
type DNSUpdateRequest struct {
	ZoneID  string      `json:"zone_id,omitempty"` // overrides provider default zone_id when non-empty
	Records []DNSRecord `json:"records"`
}

// DNSRecordChange captures both the previous and new DNS record state so
// rollback can restore the exact prior DNS configuration.
type DNSRecordChange struct {
	DNSProviderID   *int64 `json:"dns_provider_id,omitempty"`
	ZoneID          string `json:"zone_id"`
	RecordID        string `json:"record_id"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Created         bool   `json:"created"`
	Deleted         bool   `json:"deleted,omitempty"`
	Unchanged       bool   `json:"unchanged,omitempty"`
	PreviousContent string `json:"previous_content"`
	PreviousTTL     int    `json:"previous_ttl"`
	PreviousProxied bool   `json:"previous_proxied"`
	NewContent      string `json:"new_content"`
	NewTTL          int    `json:"new_ttl"`
	NewProxied      bool   `json:"new_proxied"`
}

// DNSProvider is implemented by DNS providers capable of updating A/AAAA records
// while returning exact prior values for fail-closed rollback.
type DNSProvider interface {
	Provider
	// UpdateRecords applies all requested DNS mutations. On partial failure,
	// implementations return the slice of already-applied changes alongside the
	// error so callers can persist rollback state before aborting.
	UpdateRecords(ctx context.Context, req DNSUpdateRequest) ([]DNSRecordChange, error)
}

// TXTUpsertRequest creates or updates a DNS TXT record (such as an ACME DNS-01 token).
type TXTUpsertRequest struct {
	ZoneID  string `json:"zone_id,omitempty"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl,omitempty"`
}

// TXTDeleteRequest deletes matching DNS TXT record(s).
// When Content is empty, all TXT records matching Name are removed.
type TXTDeleteRequest struct {
	ZoneID  string `json:"zone_id,omitempty"`
	Name    string `json:"name"`
	Content string `json:"content,omitempty"`
}

// TXTRecordChange describes a created or updated TXT record returned by a provider.
type TXTRecordChange struct {
	ZoneID   string `json:"zone_id"`
	RecordID string `json:"record_id"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	TTL      int    `json:"ttl"`
	Created  bool   `json:"created"`
}

// TXTRecordProvider is an optional interface implemented by DNS providers
// that support automated TXT record lifecycle management (used by ACME DNS-01).
type TXTRecordProvider interface {
	UpsertTXTRecord(ctx context.Context, req TXTUpsertRequest) (TXTRecordChange, error)
	DeleteTXTRecord(ctx context.Context, req TXTDeleteRequest) error
}

type lookupNetIPFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

// providerOptions collects functional options passed to NewProvider.
type providerOptions struct {
	baseURL          string
	httpClient       *http.Client
	timeout          time.Duration
	maxResponseBytes int64
	lookupNetIP      lookupNetIPFunc
}

// ProviderOption customizes provider construction (e.g. BaseURL/HTTP client for tests).
type ProviderOption func(*providerOptions)

// WithBaseURL overrides the provider's default API base URL.
// Plain http:// is accepted strictly for loopback hosts (e.g. httptest.Server).
func WithBaseURL(baseURL string) ProviderOption {
	return func(o *providerOptions) {
		o.baseURL = baseURL
	}
}

// WithHTTPClient supplies a custom http.Client (e.g. shared hardened client from
// NewHTTPClient or httptest.NewTLSServer). Redirects are still disabled on the
// cloned client so Authorization headers are never forwarded across hosts.
func WithHTTPClient(client *http.Client) ProviderOption {
	return func(o *providerOptions) {
		o.httpClient = client
	}
}

// WithTimeout sets the per-request HTTP timeout for external provider calls.
func WithTimeout(timeout time.Duration) ProviderOption {
	return func(o *providerOptions) {
		o.timeout = timeout
	}
}

// WithMaxResponseBytes caps the maximum HTTP response body size read from a provider.
func WithMaxResponseBytes(limit int64) ProviderOption {
	return func(o *providerOptions) {
		o.maxResponseBytes = limit
	}
}

// NewHTTPClient returns a reusable hardened *http.Client suitable for sharing
// across multiple providers via WithHTTPClient. It disables environment proxies
// (Proxy: nil), enforces TLS >= 1.2, refuses redirects, and performs dial-time
// DNS resolution verifying every resolved IP passes ValidatePublicIP before
// dialing the validated IP directly (preserving TLS ServerName).
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     newHardenedTransport(false, nil),
		CheckRedirect: refuseRedirect,
	}
}

// NewProvider instantiates and validates a DNS provider by kind ("cloudflare").
func NewProvider(kind string, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	var o providerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case ProviderKindCloudflare:
		return newCloudflareProvider(cfg, o)
	default:
		return nil, fmt.Errorf("%w: unsupported provider kind %q", ErrInvalidConfig, kind)
	}
}

// apiClient wraps net/http with strict timeouts, TLS >= 1.2, disabled redirects,
// disabled environment proxy, dial-time public IP validation, bounded response
// reads, and guaranteed secret scrubbing in errors.
type apiClient struct {
	baseURL    string
	httpClient *http.Client
	maxBytes   int64
	authValue  string
	secrets    []string
}

func newAPIClient(baseURL, authValue string, secrets []string, opts providerOptions) *apiClient {
	timeout := opts.timeout
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	maxBytes := opts.maxResponseBytes
	if maxBytes <= 0 {
		maxBytes = MaxAPIResponseBytes
	}

	var client *http.Client
	if opts.httpClient != nil {
		// Clone caller's client so we never mutate shared state and always block redirects.
		cloned := *opts.httpClient
		if opts.timeout > 0 {
			cloned.Timeout = opts.timeout
		} else if cloned.Timeout <= 0 {
			cloned.Timeout = timeout
		}
		cloned.CheckRedirect = refuseRedirect
		client = &cloned
	} else {
		allowLoopback := opts.baseURL != "" && isLoopbackURL(baseURL)
		client = &http.Client{
			Timeout:       timeout,
			Transport:     newHardenedTransport(allowLoopback, opts.lookupNetIP),
			CheckRedirect: refuseRedirect,
		}
	}

	return &apiClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
		maxBytes:   maxBytes,
		authValue:  authValue,
		secrets:    secrets,
	}
}

// CloseIdleConnections releases any idle keep-alive connections held by the underlying HTTP transport.
func (c *apiClient) CloseIdleConnections() {
	if c == nil || c.httpClient == nil {
		return
	}
	c.httpClient.CloseIdleConnections()
}

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

func newHardenedTransport(allowLoopback bool, lookup lookupNetIPFunc) *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           newSafeDialContext(allowLoopback, lookup),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
}

func newSafeDialContext(allowLoopback bool, lookup lookupNetIPFunc) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("%w: malformed dial target", ErrInvalidConfig)
		}
		if err := validateStrictPort(portStr); err != nil {
			return nil, fmt.Errorf("%w: invalid dial port", ErrInvalidConfig)
		}
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			return dialLiteralIP(ctx, dialer, network, portStr, ip, allowLoopback)
		}
		ipNet := dialIPNetwork(network)
		if allowLoopback && strings.EqualFold(host, "localhost") {
			return dialLoopbackHost(ctx, dialer, lookup, network, ipNet, host, portStr)
		}
		return dialPublicFQDN(ctx, dialer, lookup, network, ipNet, host, portStr)
	}
}

func dialIPNetwork(network string) string {
	switch network {
	case "tcp4", "udp4", "ip4":
		return "ip4"
	case "tcp6", "udp6", "ip6":
		return "ip6"
	default:
		return "ip"
	}
}

func dialLiteralIP(ctx context.Context, dialer *net.Dialer, network, portStr string, ip netip.Addr, allowLoopback bool) (net.Conn, error) {
	if ip.Zone() != "" {
		return nil, fmt.Errorf("%w: zoned dial IP rejected", ErrInvalidIP)
	}
	if allowLoopback && ip.IsLoopback() {
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
	}
	if _, _, err := ValidatePublicIP(ip.String()); err != nil {
		return nil, err
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
}

func dialLoopbackHost(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: loopback DNS resolution failed", ErrInvalidIP)
	}
	for _, ip := range ips {
		if !ip.IsValid() || ip.Zone() != "" || !ip.IsLoopback() {
			return nil, fmt.Errorf("%w: localhost resolved to non-loopback address", ErrInvalidIP)
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialPublicFQDN(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	if _, err := ValidateFQDN(host); err != nil {
		return nil, err
	}
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: DNS resolution failed", ErrInvalidIP)
	}
	// Verify EVERY resolved IP passes ValidatePublicIP BEFORE dialing any IP (anti-DNS-rebinding).
	for _, ip := range ips {
		if !ip.IsValid() || ip.Zone() != "" {
			return nil, fmt.Errorf("%w: invalid resolved IP", ErrInvalidIP)
		}
		if _, _, err := ValidatePublicIP(ip.String()); err != nil {
			return nil, fmt.Errorf("resolved host IP rejected: %w", err)
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialValidatedIPs(ctx context.Context, dialer *net.Dialer, network, portStr string, ips []netip.Addr) (net.Conn, error) {
	var lastErr error
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		return nil, fmt.Errorf("%w: no reachable validated IP", ErrInvalidIP)
	}
	return nil, lastErr
}

func refuseRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

func (c *apiClient) doJSON(ctx context.Context, method, path string, reqBody any) (int, []byte, error) {
	status, _, raw, err := c.doJSONWithHeaders(ctx, method, path, reqBody)
	return status, raw, err
}

func (c *apiClient) doJSONWithHeaders(ctx context.Context, method, path string, reqBody any) (int, http.Header, []byte, error) {
	var bodyReader io.Reader
	var contentType string
	if reqBody != nil {
		payload, err := json.Marshal(reqBody)
		if err != nil {
			return 0, nil, nil, fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(payload)
		contentType = "application/json"
	}
	return c.doRequestWithHeaders(ctx, method, path, contentType, bodyReader, nil)
}

func (c *apiClient) doRequestWithHeaders(
	ctx context.Context,
	method, path, contentType string,
	bodyReader io.Reader,
	extraHeaders map[string]string,
) (int, http.Header, []byte, error) {
	fullURL := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("build request: %w", sanitizeErrorPreservingSentinels(err, c.secrets...))
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.authValue != "" {
		req.Header.Set("Authorization", c.authValue)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("provider HTTP request failed: %w", sanitizeErrorPreservingSentinels(err, c.secrets...))
	}
	defer func() { _ = resp.Body.Close() }()

	headers := resp.Header.Clone()
	limited := io.LimitReader(resp.Body, c.maxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return resp.StatusCode, headers, nil, fmt.Errorf("read provider response: %w", sanitizeErrorPreservingSentinels(err, c.secrets...))
	}
	if int64(len(raw)) > c.maxBytes {
		return resp.StatusCode, headers, nil, fmt.Errorf("provider response exceeds %d byte limit", c.maxBytes)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return resp.StatusCode, headers, nil, fmt.Errorf("provider returned unexpected redirect HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, headers, raw, nil
}

func sanitizeTestMessage(raw string, maxRunes int, secrets ...string) string {
	clean := sanitizeString(raw, secrets...)
	if clean == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(clean))
	for _, r := range clean {
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if maxRunes > 0 {
		runes := []rune(out)
		if len(runes) > maxRunes {
			out = string(runes[:maxRunes]) + "..."
		}
	}
	return out
}

func failedConnectionResult(latencyMs int64, err error, secrets ...string) (ConnectionTestResult, error) {
	if latencyMs < 0 {
		latencyMs = 0
	}
	cleanErr := sanitizeErrorPreservingSentinels(err, secrets...)
	detail := sanitizeTestMessage(cleanErr.Error(), 256, secrets...)
	if detail == "" {
		detail = "connection test failed"
	}
	return ConnectionTestResult{
		OK:        false,
		LatencyMs: latencyMs,
		Detail:    detail,
	}, cleanErr
}
