package proto

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/redact"
)

const (
	// DefaultClientTimeout is used when NewAgentClient receives a non-positive timeout.
	DefaultClientTimeout = 15 * time.Second

	// DefaultTransferTimeout bounds large binary upload RPCs (e.g. PathCoreInstallUpload)
	// without relaxing standard control-plane RPC timeouts.
	DefaultTransferTimeout = 5 * time.Minute

	// MaxProbeTimeoutSec caps on-demand upstream probe timeouts per docs/ARCHITECTURE.md.
	MaxProbeTimeoutSec = 10
)

var (
	// ErrInvalidClientConfig indicates invalid baseURL or insecure TLS configuration.
	ErrInvalidClientConfig = errors.New("proto: invalid agent client configuration")

	// ErrInvalidRequest indicates a malformed or incomplete request payload.
	ErrInvalidRequest = errors.New("proto: invalid request")
)

// APIError represents a sanitized non-2xx response returned by waygate-agent.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e == nil {
		return "proto: agent API error"
	}
	if e.Code != "" && e.Message != "" {
		return fmt.Sprintf("proto: agent returned HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
	}
	if e.Message != "" {
		return fmt.Sprintf("proto: agent returned HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("proto: agent returned HTTP %d", e.StatusCode)
}

// AgentClient communicates with a waygate-agent instance strictly over mTLS HTTPS.
type AgentClient struct {
	baseURL                string
	httpClient             *http.Client
	transport              *http.Transport
	transferClient         *http.Client
	transferTransport      *http.Transport
	maxResponseBytes       int64
	maxConfigResponseBytes int64
	gzipReqDisabled        atomic.Bool
}

// NewAgentClient constructs a fail-closed mTLS client for a single waygate-agent.
// It requires an https:// baseURL and a non-nil tls.Config with TLS 1.3 and
// certificate verification enabled.
func NewAgentClient(baseURL string, tlsCfg *tls.Config, timeout time.Duration) (*AgentClient, error) {
	if tlsCfg == nil {
		return nil, fmt.Errorf("%w: TLS configuration is required", ErrInvalidClientConfig)
	}
	if tlsCfg.InsecureSkipVerify {
		return nil, fmt.Errorf("%w: InsecureSkipVerify is forbidden", ErrInvalidClientConfig)
	}
	clonedTLS := tlsCfg.Clone()
	if clonedTLS.MinVersion == 0 {
		clonedTLS.MinVersion = tls.VersionTLS13
	} else if clonedTLS.MinVersion < tls.VersionTLS13 {
		return nil, fmt.Errorf("%w: TLS MinVersion must be at least TLS 1.3", ErrInvalidClientConfig)
	}

	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base URL", ErrInvalidClientConfig)
	}
	if parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: base URL scheme must be https", ErrInvalidClientConfig)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("%w: base URL host is required", ErrInvalidClientConfig)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: credentials in base URL are forbidden", ErrInvalidClientConfig)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: query or fragment in base URL is forbidden", ErrInvalidClientConfig)
	}

	if timeout <= 0 {
		timeout = DefaultClientTimeout
	}
	dialTimeout := min(timeout, 5*time.Second)

	transport := newAgentTransport(clonedTLS, dialTimeout, timeout)
	httpClient := newAgentHTTPClient(transport, timeout)

	transferTimeout := max(DefaultTransferTimeout, timeout)
	transferTransport := newAgentTransport(clonedTLS.Clone(), dialTimeout, transferTimeout)
	transferClient := newAgentHTTPClient(transferTransport, transferTimeout)

	normalizedBase := strings.TrimRight(parsed.String(), "/")
	return &AgentClient{
		baseURL:                normalizedBase,
		httpClient:             httpClient,
		transport:              transport,
		transferClient:         transferClient,
		transferTransport:      transferTransport,
		maxResponseBytes:       DefaultMaxBodyBytes,
		maxConfigResponseBytes: MaxCoreConfigBodyBytes,
	}, nil
}

// NewTunnelAgentClient constructs an AgentClient that sends standard /agent/v1/*
// HTTP/JSON requests over an already-authenticated mTLS 1.3 reverse-tunnel dialer
// (e.g. yamux session DialContext). No direct TCP dial to agent_addr is performed.
func NewTunnelAgentClient(
	dialContext func(ctx context.Context, network, addr string) (net.Conn, error),
	timeout time.Duration,
) (*AgentClient, error) {
	if dialContext == nil {
		return nil, fmt.Errorf("%w: tunnel DialContext is required", ErrInvalidClientConfig)
	}
	if timeout <= 0 {
		timeout = DefaultClientTimeout
	}

	transport := newTunnelAgentTransport(dialContext, timeout)
	httpClient := newAgentHTTPClient(transport, timeout)

	transferTimeout := max(DefaultTransferTimeout, timeout)
	transferTransport := newTunnelAgentTransport(dialContext, transferTimeout)
	transferClient := newAgentHTTPClient(transferTransport, transferTimeout)

	return &AgentClient{
		baseURL:                "http://waygate-tunnel.internal",
		httpClient:             httpClient,
		transport:              transport,
		transferClient:         transferClient,
		transferTransport:      transferTransport,
		maxResponseBytes:       DefaultMaxBodyBytes,
		maxConfigResponseBytes: MaxCoreConfigBodyBytes,
	}, nil
}

func newTunnelAgentTransport(
	dialContext func(ctx context.Context, network, addr string) (net.Conn, error),
	responseHeaderTimeout time.Duration,
) *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           dialContext,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		ForceAttemptHTTP2:     false,
		DisableCompression:    true,
	}
}

func newAgentTransport(tlsCfg *tls.Config, dialTimeout, responseHeaderTimeout time.Duration) *http.Transport {
	return &http.Transport{
		Proxy: nil, // Never route wg0/loopback mTLS agent RPC through environment proxies.
		DialContext: (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   dialTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
	}
}

func newAgentHTTPClient(transport *http.Transport, timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not allowed for agent API")
		},
	}
}

// CloseIdleConnections closes any idle keep-alive connections held by the client transports.
func (c *AgentClient) CloseIdleConnections() {
	if c == nil {
		return
	}
	if c.transport != nil {
		c.transport.CloseIdleConnections()
	}
	if c.transferTransport != nil {
		c.transferTransport.CloseIdleConnections()
	}
}

// Health calls GET /agent/v1/health with opt-in capability headers so compatible
// agents include optional build_tags and detected host IPs while legacy agents ignore them.
func (c *AgentClient) Health(ctx context.Context) (*HealthResponse, error) {
	var resp HealthResponse
	headers := map[string]string{
		HeaderIncludeBuildTags: "1",
		HeaderIncludeHostIPs:   "1",
		HeaderIncludeUsersHash: "1",
	}
	if err := c.doJSONWithHeaders(ctx, http.MethodGet, PathHealth, nil, headers, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Metrics calls GET /agent/v1/metrics with X-Waygate-Traffic-Mode: cumulative and
// X-Waygate-Include-Build-Tags: 1 so compatible agents return stateless raw cumulative
// counters and traffic_stats_mode while legacy agents ignore the headers.
func (c *AgentClient) Metrics(ctx context.Context) (*MetricsResponse, error) {
	var resp MetricsResponse
	headers := map[string]string{
		HeaderTrafficMode:      TrafficAccountingModeCumulative,
		HeaderIncludeBuildTags: "1",
	}
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodGet, PathMetrics, nil, headers, c.coreMaxResponseBytes(), false, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetHostInfo calls GET /agent/v1/hostinfo.
func (c *AgentClient) GetHostInfo(ctx context.Context) (*HostInfoResponse, error) {
	var resp HostInfoResponse
	headers := map[string]string{
		HeaderIncludeHostIPs: "1",
	}
	if err := c.doJSONWithHeaders(ctx, http.MethodGet, PathHostInfo, nil, headers, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ApplyConfig calls PUT /agent/v1/xray/config.
func (c *AgentClient) ApplyConfig(ctx context.Context, req *ApplyConfigRequest) (*ApplyConfigResponse, error) {
	if req == nil || len(bytes.TrimSpace(req.ConfigJSON)) == 0 || !json.Valid(req.ConfigJSON) {
		return nil, fmt.Errorf("%w: valid config_json is required", ErrInvalidRequest)
	}
	var resp ApplyConfigResponse
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodPut, PathXrayConfig, req, nil, c.coreMaxResponseBytes(), true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SyncUsers calls POST /agent/v1/xray/users/sync.
func (c *AgentClient) SyncUsers(ctx context.Context, req *SyncUsersRequest) (*SyncUsersResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: sync users request is required", ErrInvalidRequest)
	}
	var resp SyncUsersResponse
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodPost, PathXrayUsersSync, req, nil, c.coreMaxResponseBytes(), true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// CloseConnections calls POST /agent/v1/core/connections/close.
func (c *AgentClient) CloseConnections(ctx context.Context, req *CloseConnectionsRequest) (*CloseConnectionsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: close connections request is required", ErrInvalidRequest)
	}
	var resp CloseConnectionsResponse
	if err := c.doJSON(ctx, http.MethodPost, PathCoreConnectionsClose, req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ProbeUpstream calls POST /agent/v1/probe/upstream.
func (c *AgentClient) ProbeUpstream(ctx context.Context, req *ProbeUpstreamRequest) (*ProbeUpstreamResponse, error) {
	if req == nil || len(bytes.TrimSpace(req.OutboundJSON)) == 0 || !json.Valid(req.OutboundJSON) {
		return nil, fmt.Errorf("%w: valid outbound_json is required", ErrInvalidRequest)
	}
	if err := validateJSONChainField("dialer_chain_json", req.DialerChainJSON); err != nil {
		return nil, err
	}
	if req.TimeoutSec < 0 || req.TimeoutSec > MaxProbeTimeoutSec {
		return nil, fmt.Errorf("%w: timeout_sec must be between 0 and %d", ErrInvalidRequest, MaxProbeTimeoutSec)
	}
	var resp ProbeUpstreamResponse
	if err := c.doJSON(ctx, http.MethodPost, PathProbeUpstream, req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ProbeTransit calls POST /agent/v1/probe/transit.
func (c *AgentClient) ProbeTransit(ctx context.Context, req ProbeTransitRequest) (*ProbeTransitResponse, error) {
	if err := validateProbeTransitRequest(req); err != nil {
		return nil, err
	}
	var resp ProbeTransitResponse
	if err := c.doJSON(ctx, http.MethodPost, PathProbeTransit, &req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func validateProbeTransitRequest(req ProbeTransitRequest) error {
	if err := validateProbeTransitTarget(req); err != nil {
		return err
	}
	if req.Port < 1 || req.Port > 65535 {
		return fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidRequest)
	}
	if err := validateProbeTransitMode(req); err != nil {
		return err
	}
	if req.TimeoutSec < 0 || req.TimeoutSec > MaxProbeTimeoutSec {
		return fmt.Errorf("%w: timeout_sec must be between 0 and %d", ErrInvalidRequest, MaxProbeTimeoutSec)
	}
	if len(bytes.TrimSpace(req.DialerOutboundJSON)) > 0 && len(req.DialerChainJSON) > 0 {
		return fmt.Errorf("%w: dialer_outbound_json and dialer_chain_json cannot both be set", ErrInvalidRequest)
	}
	if err := validateOptionalJSONField("dialer_outbound_json", req.DialerOutboundJSON); err != nil {
		return err
	}
	return validateJSONChainField("dialer_chain_json", req.DialerChainJSON)
}

func validateProbeTransitTarget(req ProbeTransitRequest) error {
	hasIP := strings.TrimSpace(req.TargetIP) != ""
	hasHost := strings.TrimSpace(req.TargetHost) != ""
	if !hasIP && !hasHost {
		return fmt.Errorf("%w: target_ip or target_host is required", ErrInvalidRequest)
	}
	if hasIP && hasHost {
		return fmt.Errorf("%w: target_ip and target_host cannot both be set", ErrInvalidRequest)
	}
	if req.TargetFamily != "" && req.TargetFamily != "ipv4" && req.TargetFamily != "ipv6" {
		return fmt.Errorf("%w: unsupported target_family", ErrInvalidRequest)
	}
	return nil
}

func validateProbeTransitMode(req ProbeTransitRequest) error {
	switch req.Mode {
	case "", TransitProbeModeTLS:
		if strings.TrimSpace(req.SNI) == "" {
			return fmt.Errorf("%w: sni is required", ErrInvalidRequest)
		}
		return validateProbeTransitPayload(req)
	case TransitProbeModeTCP:
		if strings.TrimSpace(req.TargetHost) != "" {
			return fmt.Errorf("%w: target_host is not supported in tcp transit probe mode", ErrInvalidRequest)
		}
		if len(req.DialerOutboundJSON) > 0 || len(req.DialerChainJSON) > 0 {
			return fmt.Errorf("%w: dialers are not supported in tcp transit probe mode", ErrInvalidRequest)
		}
		if req.PayloadBytes != 0 || strings.TrimSpace(req.PayloadURL) != "" {
			return fmt.Errorf("%w: payload probing is not supported in tcp transit probe mode", ErrInvalidRequest)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported transit probe mode", ErrInvalidRequest)
	}
}

func validateProbeTransitPayload(req ProbeTransitRequest) error {
	if req.PayloadBytes != 0 && (req.PayloadBytes < MinTransitPayloadBytes || req.PayloadBytes > MaxTransitPayloadBytes) {
		return fmt.Errorf("%w: payload_bytes must be 0 or between %d and %d", ErrInvalidRequest, MinTransitPayloadBytes, MaxTransitPayloadBytes)
	}
	trimmedURL := strings.TrimSpace(req.PayloadURL)
	if trimmedURL != "" {
		if trimmedURL != req.PayloadURL || len(trimmedURL) > 2048 {
			return fmt.Errorf("%w: payload_url must be a trimmed URL up to 2048 characters", ErrInvalidRequest)
		}
	}
	return nil
}

func validateOptionalJSONField(field string, raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	if len(bytes.TrimSpace(raw)) == 0 || !json.Valid(raw) {
		return fmt.Errorf("%w: %s must be valid JSON", ErrInvalidRequest, field)
	}
	return nil
}

func validateJSONChainField(field string, chain []json.RawMessage) error {
	for i, item := range chain {
		if len(bytes.TrimSpace(item)) == 0 || !json.Valid(item) {
			return fmt.Errorf("%w: %s[%d] must be valid non-empty JSON", ErrInvalidRequest, field, i)
		}
	}
	return nil
}

// RestartXray calls POST /agent/v1/xray/restart.
func (c *AgentClient) RestartXray(ctx context.Context) (*RestartResponse, error) {
	var resp RestartResponse
	if err := c.doJSON(ctx, http.MethodPost, PathXrayRestart, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetCoreConfig calls GET /agent/v1/core/config.
func (c *AgentClient) GetCoreConfig(ctx context.Context) (*GetCoreConfigResponse, error) {
	var resp GetCoreConfigResponse
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodGet, PathCoreConfig, nil, nil, c.coreMaxResponseBytes(), false, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ApplyCoreConfig calls PUT /agent/v1/core/config.
func (c *AgentClient) ApplyCoreConfig(ctx context.Context, req *ApplyCoreConfigRequest) (*ApplyCoreConfigResponse, error) {
	if req == nil || strings.TrimSpace(req.Config) == "" {
		return nil, fmt.Errorf("%w: non-empty config is required", ErrInvalidRequest)
	}
	if strings.TrimSpace(req.ExpectedHash) == "" {
		return nil, fmt.Errorf("%w: expected_hash is required", ErrInvalidRequest)
	}
	var resp ApplyCoreConfigResponse
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodPut, PathCoreConfig, req, nil, c.coreMaxResponseBytes(), true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ValidateCoreConfig calls POST /agent/v1/core/validate.
func (c *AgentClient) ValidateCoreConfig(ctx context.Context, req *ValidateCoreConfigRequest) (*ValidateCoreConfigResponse, error) {
	if req == nil || strings.TrimSpace(req.Config) == "" {
		return nil, fmt.Errorf("%w: non-empty config is required", ErrInvalidRequest)
	}
	var resp ValidateCoreConfigResponse
	if err := c.doJSONWithHeadersAndOptions(ctx, http.MethodPost, PathCoreValidate, req, nil, c.coreMaxResponseBytes(), true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// RestartCore calls POST /agent/v1/core/restart.
func (c *AgentClient) RestartCore(ctx context.Context, req *RestartCoreRequest) (*RestartCoreResponse, error) {
	payload := req
	if payload == nil {
		payload = &RestartCoreRequest{}
	}
	var resp RestartCoreResponse
	if err := c.doJSON(ctx, http.MethodPost, PathCoreRestart, payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ActivateCore calls POST /agent/v1/core/activate.
func (c *AgentClient) ActivateCore(ctx context.Context, req *ActivateCoreRequest) (*ActivateCoreResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: activate core request is required", ErrInvalidRequest)
	}
	coreType := strings.ToLower(strings.TrimSpace(req.CoreType))
	if coreType != CoreTypeNone && coreType != CoreTypeXray && coreType != CoreTypeHAProxy && coreType != CoreTypeSingbox {
		return nil, fmt.Errorf("%w: core_type must be none, xray, haproxy, or singbox", ErrInvalidRequest)
	}
	payload := &ActivateCoreRequest{CoreType: coreType}
	var resp ActivateCoreResponse
	headers := map[string]string{
		HeaderIncludeBuildTags: "1",
	}
	if err := c.doJSONWithHeaders(ctx, http.MethodPost, PathCoreActivate, payload, headers, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// StopCore calls POST /agent/v1/core/stop.
func (c *AgentClient) StopCore(ctx context.Context) (*StopCoreResponse, error) {
	var resp StopCoreResponse
	if err := c.doJSON(ctx, http.MethodPost, PathCoreStop, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SyncMirrors calls PUT /agent/v1/mirrors/sync to reconcile subscription mirror listeners.
func (c *AgentClient) SyncMirrors(ctx context.Context, req *SyncMirrorsRequest) (*SyncMirrorsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: sync mirrors request is required", ErrInvalidRequest)
	}
	if req.HAProxyMirrorPort < 0 || req.HAProxyMirrorPort > 65535 {
		return nil, fmt.Errorf("%w: haproxy_mirror_port must be in 0..65535", ErrInvalidRequest)
	}
	payload := SyncMirrorsRequest{
		Mirrors:           make([]MirrorSyncItem, len(req.Mirrors)),
		HAProxyMirrorPort: req.HAProxyMirrorPort,
	}
	for i, item := range req.Mirrors {
		norm, err := validateMirrorSyncItem(item)
		if err != nil {
			return nil, err
		}
		payload.Mirrors[i] = norm
	}
	var headers map[string]string
	if req.CacheEpoch > 0 || req.FlushCache {
		headers = make(map[string]string, 2)
		if req.CacheEpoch > 0 {
			headers[HeaderMirrorCacheEpoch] = strconv.FormatUint(req.CacheEpoch, 10)
		}
		if req.FlushCache {
			headers[HeaderMirrorCacheFlush] = "1"
		}
	}
	var resp SyncMirrorsResponse
	if err := c.doJSONWithHeaders(ctx, http.MethodPut, PathMirrorsSync, &payload, headers, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SetMirrorACMEChallenge calls POST /agent/v1/mirrors/acme-challenge to install or clear
// an ephemeral in-memory RFC 8737 TLS-ALPN-01 challenge certificate.
func (c *AgentClient) SetMirrorACMEChallenge(
	ctx context.Context,
	req *MirrorACMEChallengeRequest,
) (*MirrorACMEChallengeResponse, error) {
	payload, err := validateMirrorACMEChallengeRequest(req)
	if err != nil {
		return nil, err
	}
	var resp MirrorACMEChallengeResponse
	if err := c.doJSON(ctx, http.MethodPost, PathMirrorsACMEChallenge, payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// InvalidateMirrorCache calls POST /agent/v1/mirrors/cache/invalidate to evict cached
// stale mirror responses for a single subscription token SHA-256 hex digest.
func (c *AgentClient) InvalidateMirrorCache(
	ctx context.Context,
	req *InvalidateMirrorCacheRequest,
) (*InvalidateMirrorCacheResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: invalidate mirror cache request is required", ErrInvalidRequest)
	}
	tokenHash := strings.ToLower(strings.TrimSpace(req.TokenHash))
	if !isHexSHA256(tokenHash) {
		return nil, fmt.Errorf("%w: token_hash must be a 64-character hex sha256 digest", ErrInvalidRequest)
	}
	payload := InvalidateMirrorCacheRequest{TokenHash: tokenHash}
	var resp InvalidateMirrorCacheResponse
	if err := c.doJSON(ctx, http.MethodPost, PathMirrorsCacheInvalidate, &payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func isHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// SyncTLSCerts calls POST /agent/v1/tls-certs/sync to persist managed node TLS certificates.
func (c *AgentClient) SyncTLSCerts(ctx context.Context, req *SyncTLSCertsRequest) (*SyncTLSCertsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: sync tls certs request is required", ErrInvalidRequest)
	}
	payload := SyncTLSCertsRequest{
		Certs:          make([]TLSCertSyncItem, len(req.Certs)),
		SkipCoreReload: req.SkipCoreReload,
	}
	for i, item := range req.Certs {
		domain, err := ValidateManagedTLSDomain(strings.ToLower(strings.TrimSpace(item.Domain)))
		if err != nil {
			return nil, fmt.Errorf("%w: certs[%d]: %w", ErrInvalidRequest, i, err)
		}
		if strings.TrimSpace(item.CertPEM) == "" || strings.TrimSpace(item.KeyPEM) == "" {
			return nil, fmt.Errorf("%w: certs[%d] cert_pem and key_pem are required", ErrInvalidRequest, i)
		}
		payload.Certs[i] = TLSCertSyncItem{
			Domain:  domain,
			CertPEM: item.CertPEM,
			KeyPEM:  item.KeyPEM,
		}
	}
	var resp SyncTLSCertsResponse
	if err := c.doJSON(ctx, http.MethodPost, PathTLSCertsSync, &payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func normalizeACMEChallengeListenMode(raw string) (string, error) {
	listenMode := strings.TrimSpace(raw)
	switch listenMode {
	case "", MirrorListenModeDedicatedPort, MirrorListenModeHAProxySNI:
		return listenMode, nil
	default:
		return "", fmt.Errorf("%w: unsupported mirror listen_mode", ErrInvalidRequest)
	}
}

func normalizeACMEChallengeTTL(raw int) (int, error) {
	if raw == 0 {
		return MaxACMEChallengeTTLSec, nil
	}
	if raw < 1 || raw > MaxACMEChallengeTTLSec {
		return 0, fmt.Errorf("%w: ttl_sec must be in 1..%d", ErrInvalidRequest, MaxACMEChallengeTTLSec)
	}
	return raw, nil
}

func populateACMEChallengeSetAction(req, out *MirrorACMEChallengeRequest) (*MirrorACMEChallengeRequest, error) {
	if strings.TrimSpace(req.CertPEM) == "" || strings.TrimSpace(req.KeyPEM) == "" {
		return nil, fmt.Errorf("%w: cert_pem and key_pem are required for action=set", ErrInvalidRequest)
	}
	ttl, terr := normalizeACMEChallengeTTL(req.TTLSec)
	if terr != nil {
		return nil, terr
	}
	if out.ListenPort == 0 {
		out.ListenPort = 443
	}
	out.CertPEM = req.CertPEM
	out.KeyPEM = req.KeyPEM
	out.TTLSec = ttl
	return out, nil
}

func validateMirrorACMEChallengeRequest(req *MirrorACMEChallengeRequest) (*MirrorACMEChallengeRequest, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: acme challenge request is required", ErrInvalidRequest)
	}
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	if domain == "" {
		return nil, fmt.Errorf("%w: domain is required", ErrInvalidRequest)
	}
	listenMode, err := normalizeACMEChallengeListenMode(req.ListenMode)
	if err != nil {
		return nil, err
	}
	if req.HAProxyMirrorPort < 0 || req.HAProxyMirrorPort > 65535 {
		return nil, fmt.Errorf("%w: haproxy_mirror_port must be in 0..65535", ErrInvalidRequest)
	}
	if req.ListenPort < 0 || req.ListenPort > 65535 {
		return nil, fmt.Errorf("%w: listen_port must be in 1..65535", ErrInvalidRequest)
	}
	out := &MirrorACMEChallengeRequest{
		Domain:            domain,
		Action:            strings.ToLower(strings.TrimSpace(req.Action)),
		ListenMode:        listenMode,
		ListenPort:        req.ListenPort,
		HAProxyMirrorPort: req.HAProxyMirrorPort,
	}
	switch out.Action {
	case ACMEChallengeActionSet:
		return populateACMEChallengeSetAction(req, out)
	case ACMEChallengeActionClear:
		return out, nil
	default:
		return nil, fmt.Errorf("%w: action must be set or clear", ErrInvalidRequest)
	}
}

func validateMirrorSyncItem(item MirrorSyncItem) (MirrorSyncItem, error) {
	item.Domain = strings.TrimSpace(item.Domain)
	item.ListenMode = strings.TrimSpace(item.ListenMode)
	if item.ID <= 0 || item.Domain == "" {
		return MirrorSyncItem{}, fmt.Errorf("%w: mirror id and domain are required", ErrInvalidRequest)
	}
	if item.ListenMode == "" {
		item.ListenMode = MirrorListenModeDedicatedPort
	}
	switch item.ListenMode {
	case MirrorListenModeDedicatedPort, MirrorListenModeHAProxySNI:
	default:
		return MirrorSyncItem{}, fmt.Errorf("%w: unsupported mirror listen_mode", ErrInvalidRequest)
	}
	if item.ListenPort < 1 || item.ListenPort > 65535 {
		return MirrorSyncItem{}, fmt.Errorf("%w: listen_port must be in 1..65535", ErrInvalidRequest)
	}
	if item.ListenMode == MirrorListenModeHAProxySNI && item.ListenPort != 443 {
		return MirrorSyncItem{}, fmt.Errorf("%w: listen_port must be 443 for %s", ErrInvalidRequest, item.ListenMode)
	}
	if strings.TrimSpace(item.CertPEM) == "" || strings.TrimSpace(item.KeyPEM) == "" {
		return MirrorSyncItem{}, fmt.Errorf("%w: cert_pem and key_pem are required", ErrInvalidRequest)
	}
	if strings.TrimSpace(item.SubPrefix) == "" {
		return MirrorSyncItem{}, fmt.Errorf("%w: sub_prefix is required", ErrInvalidRequest)
	}
	return item, nil
}

// InstallCore calls POST /agent/v1/core/install to start an asynchronous
// allowlisted HTTPS binary/zip installation on the node agent.
func (c *AgentClient) InstallCore(ctx context.Context, req *InstallCoreRequest) (*InstallCoreResponse, error) {
	payload, err := validateInstallCoreRequest(req)
	if err != nil {
		return nil, err
	}
	var resp InstallCoreResponse
	if err := c.doJSON(ctx, http.MethodPost, PathCoreInstall, payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// InstallCoreUpload calls POST /agent/v1/core/install/upload, streaming an
// application/octet-stream binary or zip artifact over mTLS with a dedicated
// transfer timeout.
func (c *AgentClient) InstallCoreUpload(
	ctx context.Context,
	params InstallCoreUploadParams,
	body io.Reader,
) (*InstallCoreResponse, error) {
	if c == nil || c.transferClient == nil {
		return nil, ErrInvalidClientConfig
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}
	norm, err := validateInstallCoreUploadParams(params, body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+PathCoreInstallUpload, body)
	if err != nil {
		return nil, fmt.Errorf("proto: build request POST %s failed", PathCoreInstallUpload)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/octet-stream")
	httpReq.Header.Set(HeaderCoreType, norm.CoreType)
	httpReq.Header.Set(HeaderCoreVersion, norm.Version)
	httpReq.Header.Set(HeaderCoreSHA256, norm.SHA256)
	httpReq.Header.Set(HeaderCoreFormat, norm.Format)
	httpReq.Header.Set(HeaderCoreReinstall, strconv.FormatBool(norm.Reinstall))

	var resp InstallCoreResponse
	if err := c.executeRequest(c.transferClient, httpReq, PathCoreInstallUpload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ParseInstallCoreUploadHeaders parses the X-Waygate-Core-* metadata headers sent
// with POST /agent/v1/core/install/upload into InstallCoreUploadParams.
func ParseInstallCoreUploadHeaders(h http.Header) (InstallCoreUploadParams, error) {
	var reinstall bool
	if raw := strings.TrimSpace(h.Get(HeaderCoreReinstall)); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return InstallCoreUploadParams{}, fmt.Errorf("%w: %s must be true or false", ErrInvalidRequest, HeaderCoreReinstall)
		}
		reinstall = parsed
	}
	return InstallCoreUploadParams{
		CoreType:  h.Get(HeaderCoreType),
		Version:   h.Get(HeaderCoreVersion),
		SHA256:    h.Get(HeaderCoreSHA256),
		Format:    h.Get(HeaderCoreFormat),
		Reinstall: reinstall,
	}, nil
}

// GetCoreInstallStatus calls GET /agent/v1/core/install/status.
func (c *AgentClient) GetCoreInstallStatus(ctx context.Context) (*InstallCoreStatusResponse, error) {
	var resp InstallCoreStatusResponse
	if err := c.doJSON(ctx, http.MethodGet, PathCoreInstallStatus, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SelfUpdate calls POST /agent/v1/self-update using the transfer client timeout
// so the agent can download, verify, smoke-check, and atomically swap its binary.
func (c *AgentClient) SelfUpdate(ctx context.Context, req *SelfUpdateRequest) (*SelfUpdateResponse, error) {
	if c == nil || c.transferClient == nil {
		return nil, ErrInvalidClientConfig
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}
	if req == nil {
		return nil, fmt.Errorf("%w: self-update request is required", ErrInvalidRequest)
	}
	ver := strings.TrimSpace(req.Version)
	if ver != req.Version {
		return nil, fmt.Errorf("%w: version must not contain surrounding whitespace", ErrInvalidRequest)
	}
	if strings.ContainsAny(ver, `/\`) || strings.Contains(ver, "..") {
		return nil, fmt.Errorf("%w: version contains forbidden path characters", ErrInvalidRequest)
	}
	payload := &SelfUpdateRequest{
		Version: ver,
		Restart: req.Restart,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to encode request", ErrInvalidRequest)
	}
	httpReq, err := c.buildAgentJSONRequest(ctx, http.MethodPost, PathSelfUpdate, encoded, true, false, nil)
	if err != nil {
		return nil, err
	}
	var resp SelfUpdateResponse
	if _, err := c.executeRequestWithLimit(c.transferClient, httpReq, PathSelfUpdate, c.maxResponseBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func validateInstallCoreRequest(req *InstallCoreRequest) (*InstallCoreRequest, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: install core request is required", ErrInvalidRequest)
	}
	coreType := strings.ToLower(strings.TrimSpace(req.CoreType))
	if coreType != CoreTypeXray && coreType != CoreTypeSingbox {
		return nil, fmt.Errorf("%w: core_type must be xray or singbox", ErrInvalidRequest)
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		return nil, fmt.Errorf("%w: version is required", ErrInvalidRequest)
	}
	sha := strings.ToLower(strings.TrimSpace(req.SHA256))
	if len(sha) != 64 {
		return nil, fmt.Errorf("%w: sha256 must be a 64-character hex digest", ErrInvalidRequest)
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return nil, fmt.Errorf("%w: sha256 must be valid hex", ErrInvalidRequest)
	}
	sourceURL := strings.TrimSpace(req.SourceURL)
	if sourceURL == "" {
		return nil, fmt.Errorf("%w: source_url is required", ErrInvalidRequest)
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if err := validateInstallCoreFormat(coreType, format, true); err != nil {
		return nil, err
	}
	return &InstallCoreRequest{
		CoreType:  coreType,
		Version:   version,
		SHA256:    sha,
		SourceURL: sourceURL,
		Format:    format,
		Reinstall: req.Reinstall,
	}, nil
}

func validateInstallCoreUploadParams(params InstallCoreUploadParams, body io.Reader) (InstallCoreUploadParams, error) {
	if body == nil {
		return InstallCoreUploadParams{}, fmt.Errorf("%w: artifact body is required", ErrInvalidRequest)
	}
	coreType := strings.ToLower(strings.TrimSpace(params.CoreType))
	if coreType != CoreTypeXray && coreType != CoreTypeSingbox {
		return InstallCoreUploadParams{}, fmt.Errorf("%w: core_type must be xray or singbox", ErrInvalidRequest)
	}
	version := strings.TrimSpace(params.Version)
	if version == "" {
		return InstallCoreUploadParams{}, fmt.Errorf("%w: version is required", ErrInvalidRequest)
	}
	sha := strings.ToLower(strings.TrimSpace(params.SHA256))
	if len(sha) != 64 {
		return InstallCoreUploadParams{}, fmt.Errorf("%w: sha256 must be a 64-character hex digest", ErrInvalidRequest)
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return InstallCoreUploadParams{}, fmt.Errorf("%w: sha256 must be valid hex", ErrInvalidRequest)
	}
	format := strings.ToLower(strings.TrimSpace(params.Format))
	if format == "" {
		format = CoreInstallFormatBinary
	}
	if err := validateInstallCoreFormat(coreType, format, false); err != nil {
		return InstallCoreUploadParams{}, err
	}
	return InstallCoreUploadParams{
		CoreType:  coreType,
		Version:   version,
		SHA256:    sha,
		Format:    format,
		Reinstall: params.Reinstall,
	}, nil
}

func validateInstallCoreFormat(coreType, format string, allowEmpty bool) error {
	if allowEmpty && format == "" {
		return nil
	}
	switch coreType {
	case CoreTypeXray:
		if format != CoreInstallFormatBinary && format != CoreInstallFormatZip {
			return fmt.Errorf("%w: format must be binary or zip for xray", ErrInvalidRequest)
		}
	case CoreTypeSingbox:
		if format != CoreInstallFormatBinary && format != CoreInstallFormatTarGz {
			return fmt.Errorf("%w: format must be binary or tar.gz for singbox", ErrInvalidRequest)
		}
	default:
		return fmt.Errorf("%w: core_type must be xray or singbox", ErrInvalidRequest)
	}
	return nil
}

func (c *AgentClient) coreMaxResponseBytes() int64 {
	if c == nil {
		return MaxCoreConfigBodyBytes
	}
	// Preserve explicit custom caps set directly by callers/tests while lifting the default 4 MiB ceiling.
	if c.maxResponseBytes > 0 && c.maxResponseBytes != DefaultMaxBodyBytes {
		return c.maxResponseBytes
	}
	if c.maxConfigResponseBytes > 0 {
		return c.maxConfigResponseBytes
	}
	return MaxCoreConfigBodyBytes
}

func (c *AgentClient) doJSON(ctx context.Context, method, path string, reqBody, dst any) error {
	return c.doJSONWithHeaders(ctx, method, path, reqBody, nil, dst)
}

func (c *AgentClient) doJSONWithHeaders(
	ctx context.Context,
	method, path string,
	reqBody any,
	headers map[string]string,
	dst any,
) error {
	maxResp := DefaultMaxBodyBytes
	if c != nil && c.maxResponseBytes > 0 {
		maxResp = c.maxResponseBytes
	}
	return c.doJSONWithHeadersAndOptions(ctx, method, path, reqBody, headers, maxResp, false, dst)
}

func (c *AgentClient) doJSONWithHeadersAndOptions(
	ctx context.Context,
	method, path string,
	reqBody any,
	headers map[string]string,
	maxRespBytes int64,
	allowGzipReq bool,
	dst any,
) error {
	if c == nil || c.httpClient == nil {
		return ErrInvalidClientConfig
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}

	encoded, payload, gzippedReq, err := c.prepareJSONPayload(reqBody, allowGzipReq)
	if err != nil {
		return err
	}
	hasBody := reqBody != nil

	httpReq, err := c.buildAgentJSONRequest(ctx, method, path, payload, hasBody, gzippedReq, headers)
	if err != nil {
		return err
	}
	statusCode, err := c.executeRequestWithLimit(c.httpClient, httpReq, path, maxRespBytes, dst)
	if !shouldRetryUncompressed(err, gzippedReq, statusCode) {
		return err
	}
	if ctx.Err() != nil {
		return sanitizeTransportError(method, path, ctx.Err())
	}
	return c.retryUncompressedJSON(ctx, method, path, encoded, hasBody, headers, maxRespBytes, dst)
}

func (c *AgentClient) prepareJSONPayload(reqBody any, allowGzipReq bool) (encoded, payload []byte, gzipped bool, err error) {
	if reqBody == nil {
		return nil, nil, false, nil
	}
	encoded, err = json.Marshal(reqBody)
	if err != nil {
		return nil, nil, false, fmt.Errorf("%w: failed to encode request", ErrInvalidRequest)
	}
	if allowGzipReq && len(encoded) >= DefaultGzipThresholdBytes && !c.gzipReqDisabled.Load() {
		if compressed, cerr := EncodeGzip(encoded); cerr == nil && len(compressed) < len(encoded) {
			return encoded, compressed, true, nil
		}
	}
	return encoded, encoded, false, nil
}

func shouldRetryUncompressed(err error, gzippedReq bool, statusCode int) bool {
	if err == nil || !gzippedReq || (statusCode != http.StatusBadRequest && statusCode != http.StatusUnsupportedMediaType) {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.Code == "bad_request" || apiErr.Code == "unsupported_encoding"
}

func (c *AgentClient) retryUncompressedJSON(
	ctx context.Context,
	method, path string,
	encoded []byte,
	hasBody bool,
	headers map[string]string,
	maxRespBytes int64,
	dst any,
) error {
	// Retry once uncompressed for older pre-gzip agents returning 400 bad_request / 415 unsupported_encoding.
	retryReq, err := c.buildAgentJSONRequest(ctx, method, path, encoded, hasBody, false, headers)
	if err != nil {
		return err
	}
	retryStatus, retryErr := c.executeRequestWithLimit(c.httpClient, retryReq, path, maxRespBytes, dst)
	if retryErr == nil || (retryStatus != 0 && retryStatus != http.StatusBadRequest && retryStatus != http.StatusUnsupportedMediaType) {
		c.gzipReqDisabled.Store(true)
	}
	return retryErr
}

func (c *AgentClient) buildAgentJSONRequest(
	ctx context.Context,
	method, path string,
	payload []byte,
	hasBody, gzipped bool,
	headers map[string]string,
) (*http.Request, error) {
	var bodyReader io.Reader
	if hasBody {
		bodyReader = bytes.NewReader(payload)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("proto: build request %s %s failed", method, path)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Accept-Encoding", "gzip")
	if hasBody {
		httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
		if gzipped {
			httpReq.Header.Set("Content-Encoding", "gzip")
		}
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	return httpReq, nil
}

func (c *AgentClient) executeRequest(client *http.Client, httpReq *http.Request, path string, dst any) error {
	_, err := c.executeRequestWithLimit(client, httpReq, path, c.maxResponseBytes, dst)
	return err
}

func (c *AgentClient) executeRequestWithLimit(client *http.Client, httpReq *http.Request, path string, maxRespBytes int64, dst any) (int, error) {
	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, sanitizeTransportError(httpReq.Method, path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyBytes))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, parseSanitizedAPIError(resp)
	}

	if err := DecodeStrictResponse(resp, dst, maxRespBytes); err != nil {
		return resp.StatusCode, fmt.Errorf("proto: decode %s %s response: %w", httpReq.Method, path, err)
	}
	return resp.StatusCode, nil
}

func parseSanitizedAPIError(resp *http.Response) error {
	var env ErrorResponse
	if err := DecodeStrictResponse(resp, &env, maxErrorBodyBytes); err == nil && (env.Code != "" || env.Error != "") {
		return &APIError{
			StatusCode: resp.StatusCode,
			Code:       sanitizeText(env.Code, 64),
			Message:    sanitizeText(env.Error, 256),
		}
	}
	// Never echo raw non-JSON or unrecognized response bodies into errors.
	return &APIError{
		StatusCode: resp.StatusCode,
		Code:       "http_error",
		Message:    http.StatusText(resp.StatusCode),
	}
}

func sanitizeTransportError(method, path string, err error) error {
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("proto: agent request %s %s: %w", method, path, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("proto: agent request %s %s: %w", method, path, context.DeadlineExceeded)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		if urlErr.Timeout() {
			return fmt.Errorf("proto: agent request %s %s timed out", method, path)
		}
		return fmt.Errorf("proto: agent request %s %s failed: %s", method, path, sanitizeText(urlErr.Err.Error(), 180))
	}
	return fmt.Errorf("proto: agent request %s %s failed: %s", method, path, sanitizeText(err.Error(), 180))
}

// sanitizeText removes control characters, collapses whitespace, truncates long
// strings, and surgically masks embedded secrets via internal/redact.
func sanitizeText(s string, maxLen int) string {
	if s == "" || maxLen <= 0 {
		return ""
	}
	return redact.MaskDiagnostic(s, maxLen)
}
