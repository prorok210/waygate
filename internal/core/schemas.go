package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

const (
	// SNIRoutingAuto enables SNI inspection only when >1 chain shares (node, port).
	SNIRoutingAuto = "auto"
	// SNIRoutingAlways always emits SNI inspection even for a single chain on a port.
	SNIRoutingAlways = "always"
	// SNIRoutingOff disables SNI routing (fails closed if multiple chains share a port).
	SNIRoutingOff = "off"

	defaultHAProxyListenPort       = 443
	defaultHAProxyMaxConn          = 4096
	defaultHAProxyTimeoutConnectMS = 5000
	defaultHAProxyTimeoutClientSec = 300
	defaultHAProxyTimeoutServerSec = 300
	defaultHAProxyTimeoutTunnelSec = 3600
)

// HAProxyCoreConfig represents the structured JSON configuration for HAProxy L4 nodes.
type HAProxyCoreConfig struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
}

// HAProxyTemplateOverrides defines the allowlisted JSON template overrides supported in template mode.
type HAProxyTemplateOverrides struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
	NbThread          int    `json:"nbthread,omitempty"`
	Retries           *int   `json:"retries,omitempty"`
	Balance           string `json:"balance,omitempty"`
	OptionRedispatch  *bool  `json:"option_redispatch,omitempty"`
}

// EffectiveBindIPv4 returns whether IPv4 frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv4() bool { return boolOrDefault(c.BindIPv4, true) }

// EffectiveBindIPv6 returns whether IPv6 v6only frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv6() bool { return boolOrDefault(c.BindIPv6, true) }

// EffectiveDefaultListenPort returns the default frontend listen port (default 443).
func (c HAProxyCoreConfig) EffectiveDefaultListenPort() int {
	return intOrDefault(c.DefaultListenPort, defaultHAProxyListenPort)
}

// EffectiveSNIRoutingMode returns the normalized SNI routing mode (default "auto").
func (c HAProxyCoreConfig) EffectiveSNIRoutingMode() string {
	if c.SNIRoutingMode == "" {
		return SNIRoutingAuto
	}
	return c.SNIRoutingMode
}

// EffectiveSendProxyV2 returns whether backend server lines emit send-proxy-v2 (default false).
func (c HAProxyCoreConfig) EffectiveSendProxyV2() bool { return boolOrDefault(c.SendProxyV2, false) }

// EffectiveTCPKA returns whether option tcpka is emitted (default true).
func (c HAProxyCoreConfig) EffectiveTCPKA() bool { return boolOrDefault(c.TCPKA, true) }

// EffectiveSpliceAuto returns whether option splice-auto is emitted (default true).
func (c HAProxyCoreConfig) EffectiveSpliceAuto() bool { return boolOrDefault(c.SpliceAuto, true) }

// EffectiveDontLogNull returns whether option dontlognull is emitted (default true).
func (c HAProxyCoreConfig) EffectiveDontLogNull() bool { return boolOrDefault(c.DontLogNull, true) }

// EffectiveTCPLog returns whether option tcplog is emitted (default false).
func (c HAProxyCoreConfig) EffectiveTCPLog() bool { return boolOrDefault(c.TCPLog, false) }

// EffectiveMaxConn returns global maxconn (default 4096).
func (c HAProxyCoreConfig) EffectiveMaxConn() int {
	return intOrDefault(c.MaxConn, defaultHAProxyMaxConn)
}

// EffectiveTimeoutConnectMS returns timeout connect in ms (default 5000).
func (c HAProxyCoreConfig) EffectiveTimeoutConnectMS() int {
	return intOrDefault(c.TimeoutConnectMS, defaultHAProxyTimeoutConnectMS)
}

// EffectiveTimeoutClientSec returns timeout client in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutClientSec() int {
	return intOrDefault(c.TimeoutClientSec, defaultHAProxyTimeoutClientSec)
}

// EffectiveTimeoutServerSec returns timeout server in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutServerSec() int {
	return intOrDefault(c.TimeoutServerSec, defaultHAProxyTimeoutServerSec)
}

// EffectiveTimeoutTunnelSec returns timeout tunnel in seconds (default 3600).
func (c HAProxyCoreConfig) EffectiveTimeoutTunnelSec() int {
	return intOrDefault(c.TimeoutTunnelSec, defaultHAProxyTimeoutTunnelSec)
}

// ParseHAProxyCoreConfig parses and validates HAProxyCoreConfig JSON.
func ParseHAProxyCoreConfig(rawJSON string) (HAProxyCoreConfig, error) {
	var cfg HAProxyCoreConfig
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed != "" && trimmed != "{}" {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return HAProxyCoreConfig{}, fmt.Errorf("core: invalid haproxy core_config_json: %w", err)
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return HAProxyCoreConfig{}, errors.New("core: haproxy core_config_json must be a single JSON object")
		}
	}
	if err := ValidateHAProxyCoreConfig(&cfg); err != nil {
		return HAProxyCoreConfig{}, err
	}
	return cfg, nil
}

// ValidateHAProxyCoreConfig validates and normalizes HAProxyCoreConfig bounds and modes.
func ValidateHAProxyCoreConfig(cfg *HAProxyCoreConfig) error {
	if !cfg.EffectiveBindIPv4() && !cfg.EffectiveBindIPv6() {
		return errors.New("core: haproxy must enable at least one of bind_ipv4 or bind_ipv6")
	}
	if cfg.DefaultListenPort < 0 || cfg.DefaultListenPort > 65535 {
		return fmt.Errorf("core: haproxy invalid default_listen_port %d", cfg.DefaultListenPort)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.SNIRoutingMode)) {
	case "", SNIRoutingAuto:
		cfg.SNIRoutingMode = SNIRoutingAuto
	case SNIRoutingAlways:
		cfg.SNIRoutingMode = SNIRoutingAlways
	case SNIRoutingOff:
		cfg.SNIRoutingMode = SNIRoutingOff
	default:
		return fmt.Errorf("core: haproxy unsupported sni_routing_mode %q", cfg.SNIRoutingMode)
	}
	return ValidateHAProxyLimitsAndTimeouts(cfg)
}

// ValidateHAProxyLimitsAndTimeouts checks numeric bounds on HAProxy connection and timeout fields.
func ValidateHAProxyLimitsAndTimeouts(cfg *HAProxyCoreConfig) error {
	bounds := []struct {
		name string
		val  int
		max  int
	}{
		{"maxconn", cfg.MaxConn, 1_000_000},
		{"timeout_connect_ms", cfg.TimeoutConnectMS, 600_000},
		{"timeout_client_sec", cfg.TimeoutClientSec, 86_400},
		{"timeout_server_sec", cfg.TimeoutServerSec, 86_400},
		{"timeout_tunnel_sec", cfg.TimeoutTunnelSec, 86_400},
	}
	for _, b := range bounds {
		if b.val < 0 || b.val > b.max {
			return fmt.Errorf("core: haproxy invalid %s %d", b.name, b.val)
		}
	}
	return nil
}

// XrayXMuxConfig configures XHTTP stream/connection multiplexing in XrayCoreConfig.
type XrayXMuxConfig struct {
	MaxConcurrency   string `json:"max_concurrency,omitempty"`
	MaxConnections   string `json:"max_connections,omitempty"`
	CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`
	HMaxRequestTimes string `json:"h_max_request_times,omitempty"`
	HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`
}

// XraySockoptConfig configures low-level socket options in XrayCoreConfig.
type XraySockoptConfig struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval,omitempty"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle,omitempty"`
	TCPFastOpen          *bool `json:"tcp_fast_open,omitempty"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol,omitempty"`
}

// XraySniffingConfig configures inbound sniffing in XrayCoreConfig.
type XraySniffingConfig struct {
	Enabled      string   `json:"enabled,omitempty"` // "auto" | "true" | "false"
	DestOverride []string `json:"dest_override,omitempty"`
	RouteOnly    *bool    `json:"route_only,omitempty"`
}

// XrayXHTTPDownloadConfig configures structured XHTTP Split (downloadSettings) parameters
// in XrayCoreConfig.
type XrayXHTTPDownloadConfig struct {
	Enabled          bool     `json:"enabled"`
	TargetMode       string   `json:"target_mode,omitempty"`
	NodeID           int64    `json:"node_id,omitempty"`
	Address          string   `json:"address,omitempty"`
	Port             int      `json:"port,omitempty"`
	Security         string   `json:"security,omitempty"`
	SNI              string   `json:"sni,omitempty"`
	ALPN             []string `json:"alpn,omitempty"`
	Fingerprint      string   `json:"fingerprint,omitempty"`
	RealityPublicKey string   `json:"reality_public_key,omitempty"`
	RealityShortID   string   `json:"reality_short_id,omitempty"`
	RealitySpiderX   string   `json:"reality_spider_x,omitempty"`
	XHTTPHost        string   `json:"xhttp_host,omitempty"`
	XHTTPPath        string   `json:"xhttp_path,omitempty"`
	XHTTPMode        string   `json:"xhttp_mode,omitempty"`
}

// XrayClientInboundConfig defines an additional named client listener on an Xray node.
type XrayClientInboundConfig struct {
	Tag                 string                   `json:"tag"`
	Label               string                   `json:"label,omitempty"`
	Enabled             *bool                    `json:"enabled,omitempty"`
	Port                int                      `json:"port"`
	Transport           string                   `json:"transport"`
	SecurityMode        string                   `json:"security_mode,omitempty"`
	BehindSNIMux        *bool                    `json:"behind_sni_mux,omitempty"`
	RealityMode         string                   `json:"reality_mode,omitempty"`
	RealitySNI          string                   `json:"reality_sni,omitempty"`
	RealityDest         string                   `json:"reality_dest,omitempty"`
	CoverTLSPort        int                      `json:"cover_tls_port,omitempty"`
	ShortIDs            []string                 `json:"short_ids,omitempty"`
	ClientFingerprint   string                   `json:"client_fingerprint,omitempty"`
	SpiderX             string                   `json:"spider_x,omitempty"`
	TLSCertSource       string                   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge    string                   `json:"tls_acme_challenge,omitempty"`
	TLSCertFile         string                   `json:"tls_cert_file,omitempty"`
	TLSKeyFile          string                   `json:"tls_key_file,omitempty"`
	TLSSNI              string                   `json:"tls_sni,omitempty"`
	TLSALPN             []string                 `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI *bool                    `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr      string                   `json:"none_listen_addr,omitempty"`
	CDNHost             string                   `json:"cdn_host,omitempty"`
	CDNPort             int                      `json:"cdn_port,omitempty"`
	XHTTPPath           string                   `json:"xhttp_path,omitempty"`
	XHTTPMode           string                   `json:"xhttp_mode,omitempty"`
	XHTTPHost           string                   `json:"xhttp_host,omitempty"`
	XPaddingBytes       string                   `json:"x_padding_bytes,omitempty"`
	XMux                *XrayXMuxConfig          `json:"xmux,omitempty"`
	XHTTPDownload       *XrayXHTTPDownloadConfig `json:"xhttp_download,omitempty"`
	WSPath              string                   `json:"ws_path,omitempty"`
	WSHost              string                   `json:"ws_host,omitempty"`
	GRPCServiceName     string                   `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath     string                   `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost     string                   `json:"httpupgrade_host,omitempty"`
	AcceptProxyProtocol *bool                    `json:"accept_proxy_protocol,omitempty"`
}

// EffectiveEnabled reports whether the inbound is enabled (nil defaults to true).
func (c XrayClientInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// EffectiveBehindSNIMux reports whether behind_sni_mux is enabled (nil defaults to false).
func (c XrayClientInboundConfig) EffectiveBehindSNIMux() bool {
	return c.BehindSNIMux != nil && *c.BehindSNIMux
}

// XrayTransitInboundConfig defines an additional named transit listener on an Xray node.
type XrayTransitInboundConfig struct {
	Tag               string          `json:"tag"`
	Label             string          `json:"label,omitempty"`
	Enabled           *bool           `json:"enabled,omitempty"`
	Port              int             `json:"port"`
	Transport         string          `json:"transport"`
	SecurityMode      string          `json:"security_mode,omitempty"`
	RealityMode       string          `json:"reality_mode,omitempty"`
	RealitySNI        string          `json:"reality_sni,omitempty"`
	RealityDest       string          `json:"reality_dest,omitempty"`
	CoverTLSPort      int             `json:"cover_tls_port,omitempty"`
	ShortIDs          []string        `json:"short_ids,omitempty"`
	ClientFingerprint string          `json:"client_fingerprint,omitempty"`
	SpiderX           string          `json:"spider_x,omitempty"`
	TLSCertSource     string          `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge  string          `json:"tls_acme_challenge,omitempty"`
	TLSCertFile       string          `json:"tls_cert_file,omitempty"`
	TLSKeyFile        string          `json:"tls_key_file,omitempty"`
	TLSSNI            string          `json:"tls_sni,omitempty"`
	TLSALPN           []string        `json:"tls_alpn,omitempty"`
	NoneListenAddr    string          `json:"none_listen_addr,omitempty"`
	CDNHost           string          `json:"cdn_host,omitempty"`
	CDNPort           int             `json:"cdn_port,omitempty"`
	XHTTPPath         string          `json:"xhttp_path,omitempty"`
	XHTTPMode         string          `json:"xhttp_mode,omitempty"`
	XHTTPHost         string          `json:"xhttp_host,omitempty"`
	XMux              *XrayXMuxConfig `json:"xmux,omitempty"`
	WSPath            string          `json:"ws_path,omitempty"`
	WSHost            string          `json:"ws_host,omitempty"`
	GRPCServiceName   string          `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath   string          `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost   string          `json:"httpupgrade_host,omitempty"`
}

// EffectiveEnabled reports whether the transit inbound is enabled (nil defaults to true).
func (c XrayTransitInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// XrayCoreConfig represents the structured JSON configuration schema for Xray nodes.
type XrayCoreConfig struct {
	ClientTransport         string                     `json:"client_transport,omitempty"`
	TransitTransport        string                     `json:"transit_transport,omitempty"`
	TransitSecurityMode     string                     `json:"transit_security_mode,omitempty"`
	TransitTLSCertSource    string                     `json:"transit_tls_cert_source,omitempty"`
	TransitTLSACMEChallenge string                     `json:"transit_tls_acme_challenge,omitempty"`
	TransitTLSCertFile      string                     `json:"transit_tls_cert_file,omitempty"`
	TransitTLSKeyFile       string                     `json:"transit_tls_key_file,omitempty"`
	TransitSNI              string                     `json:"transit_sni,omitempty"`
	TransitALPN             []string                   `json:"transit_alpn,omitempty"`
	TransitNoneListenAddr   string                     `json:"transit_none_listen_addr,omitempty"`
	TransitCDNHost          string                     `json:"transit_cdn_host,omitempty"`
	TransitCDNPort          int                        `json:"transit_cdn_port,omitempty"`
	TransitXHTTPPath        string                     `json:"transit_xhttp_path,omitempty"`
	TransitXHTTPMode        string                     `json:"transit_xhttp_mode,omitempty"`
	TransitXHTTPHost        string                     `json:"transit_xhttp_host,omitempty"`
	TransitWSPath           string                     `json:"transit_ws_path,omitempty"`
	TransitWSHost           string                     `json:"transit_ws_host,omitempty"`
	TransitGRPCServiceName  string                     `json:"transit_grpc_service_name,omitempty"`
	TransitHTTPUpgradePath  string                     `json:"transit_httpupgrade_path,omitempty"`
	TransitHTTPUpgradeHost  string                     `json:"transit_httpupgrade_host,omitempty"`
	SecurityMode            string                     `json:"security_mode,omitempty"`
	TLSCertSource           string                     `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge        string                     `json:"tls_acme_challenge,omitempty"`
	TLSCertFile             string                     `json:"tls_cert_file,omitempty"`
	TLSKeyFile              string                     `json:"tls_key_file,omitempty"`
	TLSSNI                  string                     `json:"tls_sni,omitempty"`
	TLSALPN                 []string                   `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI     *bool                      `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr          string                     `json:"none_listen_addr,omitempty"`
	CDNHost                 string                     `json:"cdn_host,omitempty"`
	CDNPort                 int                        `json:"cdn_port,omitempty"`
	RealityMode             string                     `json:"reality_mode,omitempty"`
	RealitySNI              string                     `json:"reality_sni,omitempty"`
	RealityDest             string                     `json:"reality_dest,omitempty"`
	CoverTLSPort            int                        `json:"cover_tls_port,omitempty"`
	ExitSNIMux              *bool                      `json:"exit_sni_mux,omitempty"`
	DirectPort              int                        `json:"direct_port,omitempty"`
	TransitPort             int                        `json:"transit_port,omitempty"`
	ShortIDs                []string                   `json:"short_ids,omitempty"`
	ClientFingerprint       string                     `json:"client_fingerprint,omitempty"`
	SpiderX                 string                     `json:"spider_x,omitempty"`
	XHTTPPath               string                     `json:"xhttp_path,omitempty"`
	XHTTPMode               string                     `json:"xhttp_mode,omitempty"`
	XHTTPHost               string                     `json:"xhttp_host,omitempty"`
	XPaddingBytes           string                     `json:"x_padding_bytes,omitempty"`
	XHTTPDownload           *XrayXHTTPDownloadConfig   `json:"xhttp_download,omitempty"`
	XMux                    *XrayXMuxConfig            `json:"xmux,omitempty"`
	TransitXMux             *XrayXMuxConfig            `json:"transit_xmux,omitempty"`
	Sockopt                 *XraySockoptConfig         `json:"sockopt,omitempty"`
	DomainStrategy          string                     `json:"domain_strategy,omitempty"`
	Sniffing                *XraySniffingConfig        `json:"sniffing,omitempty"`
	BlockPrivateIPs         string                     `json:"block_private_ips,omitempty"`
	WSPath                  string                     `json:"ws_path,omitempty"`
	WSHost                  string                     `json:"ws_host,omitempty"`
	GRPCServiceName         string                     `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath         string                     `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost         string                     `json:"httpupgrade_host,omitempty"`
	PrimaryInboundEnabled   *bool                      `json:"primary_inbound_enabled,omitempty"`
	ClientInbounds          []XrayClientInboundConfig  `json:"client_inbounds,omitempty"`
	TransitInbounds         []XrayTransitInboundConfig `json:"transit_inbounds,omitempty"`
}

// EffectivePrimaryInboundEnabled reports whether the node's primary client inbound is enabled (nil defaults to true).
func (c XrayCoreConfig) EffectivePrimaryInboundEnabled() bool {
	return c.PrimaryInboundEnabled == nil || *c.PrimaryInboundEnabled
}

// Shared helpers exported for driver implementations in internal/driver/*.

// SHA256Hex returns the lowercase hex SHA-256 digest of b.
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// NormalizeConfigMode validates and normalizes a node config_mode string.
func NormalizeConfigMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ConfigModeManaged:
		return ConfigModeManaged, nil
	case ConfigModeTemplate:
		return ConfigModeTemplate, nil
	case ConfigModeRaw:
		return ConfigModeRaw, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidConfigMode, mode)
	}
}

// ParseJSONObjectStrict parses a single JSON object strictly with size cap and trailing-token rejection.
func ParseJSONObjectStrict(raw string, maxBytes int, sentinel error) (map[string]any, error) {
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(raw), maxBytes)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: config payload is empty", sentinel)
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%w: must be a valid JSON object", sentinel)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: trailing tokens after JSON object", sentinel)
	}
	return obj, nil
}

// MarshalJSONDeterministic marshals v with stable two-space indentation and trailing newline.
func MarshalJSONDeterministic(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// CloneJSONMap performs a JSON round-trip deep copy of a string-keyed map.
func CloneJSONMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return map[string]any{}
	}
	var cp map[string]any
	if err := json.Unmarshal(b, &cp); err != nil || cp == nil {
		return map[string]any{}
	}
	return cp
}

// SliceOfMaps extracts map elements from a JSON-decoded slice value.
func SliceOfMaps(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok && m != nil {
			out = append(out, m)
		}
	}
	return out
}

// MapVal returns v as a map[string]any, or nil if it is not one.
func MapVal(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// FirstNonEmpty returns the first non-blank trimmed value from vals.
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func boolOrDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func intOrDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// FindTargetNodeContext locates ctx.NodeName in ctx.State.Nodes (applying ctx.Nodes overrides)
// and verifies it matches expectedCoreType.
func FindTargetNodeContext(ctx RenderContext, expectedCoreType string) (NodeContext, error) {
	for _, n := range ctx.State.Nodes {
		if n.Name != ctx.NodeName {
			continue
		}
		nc := NodeContextFromNode(n)
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[n.ID]; ok {
				nc = override
			}
		}
		if nc.EffectiveCoreType() != expectedCoreType {
			return NodeContext{}, fmt.Errorf("core: node %q uses core_type %q (expected %q)", n.Name, nc.EffectiveCoreType(), expectedCoreType)
		}
		return nc, nil
	}
	return NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
}

// StrVal returns v as a string if it is one, or "".
func StrVal(v any) string {
	s, _ := v.(string)
	return s
}

// ValidateCoreLogFilePath validates a core log file path and rejects paths under /var/lib/waygate-agent.
func ValidateCoreLogFilePath(raw, fieldName string, sentinel error) error {
	if err := topology.ValidateLocalFilePath(raw, fieldName); err != nil {
		return fmt.Errorf("%w: %w", sentinel, err)
	}
	clean := strings.ToLower(path.Clean(raw))
	if clean == "/var/lib/waygate-agent" || strings.HasPrefix(clean, "/var/lib/waygate-agent/") {
		return fmt.Errorf("%w: %s must not write under /var/lib/waygate-agent", sentinel, fieldName)
	}
	return nil
}
