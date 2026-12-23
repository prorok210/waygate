package singbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/topology"
)

const (
	SingboxDefaultLogLevel         = "warn"
	SingboxDefaultTransitWSPath    = "/transit-ws"
	SingboxDefaultTransitGRPC      = "transit-grpc"
	SingboxDefaultCongestionCtrl   = "bbr"
	SingboxDomainStrategyAuto      = "auto"
	SingboxDomainStrategyPreferV4  = "prefer_ipv4"
	SingboxDomainStrategyPreferV6  = "prefer_ipv6"
	SingboxDomainStrategyIPv4Only  = "ipv4_only"
	SingboxDomainStrategyIPv6Only  = "ipv6_only"
	SingboxDefaultURLTestInterval  = "60s"
	SingboxDefaultURLTestTolerance = 100
	minSingboxURLTestInterval      = 10 * time.Second
	maxSingboxURLTestInterval      = 24 * time.Hour
	maxSingboxURLTestToleranceMS   = 65535
	maxSingboxBandwidthMbps        = 100000
	maxSingboxPaddingSchemeEntries = 64
)

// CoreConfig represents the structured JSON configuration schema for sing-box nodes.
type CoreConfig struct {
	LogLevel               string                 `json:"log_level,omitempty"`
	TransitPort            int                    `json:"transit_port,omitempty"`
	TransitTransport       string                 `json:"transit_transport,omitempty"`
	TransitWSPath          string                 `json:"transit_ws_path,omitempty"`
	TransitGRPCServiceName string                 `json:"transit_grpc_service_name,omitempty"`
	RealityMode            string                 `json:"reality_mode,omitempty"`
	RealitySNI             string                 `json:"reality_sni,omitempty"`
	RealityDest            string                 `json:"reality_dest,omitempty"`
	CoverTLSPort           int                    `json:"cover_tls_port,omitempty"`
	DomainStrategy         string                 `json:"domain_strategy,omitempty"`
	BlockPrivateIPs        string                 `json:"block_private_ips,omitempty"`
	Sniff                  *bool                  `json:"sniff,omitempty"`
	URLTestInterval        string                 `json:"urltest_interval,omitempty"`
	URLTestTolerance       int                    `json:"urltest_tolerance,omitempty"`
	ClientInbounds         []InboundConfig        `json:"client_inbounds,omitempty"`
	TransitInbounds        []TransitInboundConfig `json:"transit_inbounds,omitempty"`
}

// AnyTLSFallbackConfig configures an optional loopback-only plain-HTTP cover-site
// fallback target for AnyTLS inbounds.
// Note: Official SagerNet/sing-box v1.14.10 (SagerNet/sing-box#4652) rejects unknown
// "fallback" fields during sing-box check; leaving this nil keeps generated configs
// strictly compatible with unmodified upstream binaries.
type AnyTLSFallbackConfig struct {
	Server     string `json:"server"`
	ServerPort int    `json:"server_port"`
}

// TransitInboundConfig configures an additional named sing-box transit listener.
type TransitInboundConfig struct {
	Tag                      string                `json:"tag"`
	Label                    string                `json:"label,omitempty"`
	Enabled                  *bool                 `json:"enabled,omitempty"`
	Protocol                 string                `json:"protocol,omitempty"`
	Port                     int                   `json:"port"`
	Transport                string                `json:"transport,omitempty"`
	SecurityMode             string                `json:"security_mode,omitempty"`
	TLSCertSource            string                `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge         string                `json:"tls_acme_challenge,omitempty"`
	TLSCertFile              string                `json:"tls_cert_file,omitempty"`
	TLSKeyFile               string                `json:"tls_key_file,omitempty"`
	TLSSNI                   string                `json:"tls_sni,omitempty"`
	TLSALPN                  []string              `json:"tls_alpn,omitempty"`
	RealityMode              string                `json:"reality_mode,omitempty"`
	RealitySNI               string                `json:"reality_sni,omitempty"`
	RealityDest              string                `json:"reality_dest,omitempty"`
	CoverTLSPort             int                   `json:"cover_tls_port,omitempty"`
	ShortIDs                 []string              `json:"short_ids,omitempty"`
	ClientFingerprint        string                `json:"client_fingerprint,omitempty"`
	NoneListenAddr           string                `json:"none_listen_addr,omitempty"`
	CDNHost                  string                `json:"cdn_host,omitempty"`
	CDNPort                  int                   `json:"cdn_port,omitempty"`
	WSPath                   string                `json:"ws_path,omitempty"`
	WSHost                   string                `json:"ws_host,omitempty"`
	GRPCServiceName          string                `json:"grpc_service_name,omitempty"`
	PaddingScheme            []string              `json:"padding_scheme,omitempty"`
	IdleSessionCheckInterval string                `json:"idle_session_check_interval,omitempty"`
	IdleSessionTimeout       string                `json:"idle_session_timeout,omitempty"`
	MinIdleSession           int                   `json:"min_idle_session,omitempty"`
	Fallback                 *AnyTLSFallbackConfig `json:"fallback,omitempty"`
	Obfs                     string                `json:"obfs,omitempty"`
	ObfsPassword             string                `json:"obfs_password,omitempty"`
	UpMbps                   int                   `json:"up_mbps,omitempty"`
	DownMbps                 int                   `json:"down_mbps,omitempty"`
}

// EffectiveEnabled reports whether the transit inbound is enabled (nil defaults to true).
func (c TransitInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// EffectiveProtocol returns the normalized transit protocol ("vless" default).
func (c TransitInboundConfig) EffectiveProtocol() string {
	switch strings.ToLower(strings.TrimSpace(c.Protocol)) {
	case topology.ClientProtocolAnyTLS:
		return topology.ClientProtocolAnyTLS
	case topology.ClientProtocolHysteria2:
		return topology.ClientProtocolHysteria2
	default:
		return topology.ClientProtocolVLESS
	}
}

// EffectiveSecurityMode returns the normalized transit security mode
// ("tls" for anytls and hysteria2, "reality" default for vless).
func (c TransitInboundConfig) EffectiveSecurityMode() string {
	if c.SecurityMode != "" {
		return c.SecurityMode
	}
	switch c.EffectiveProtocol() {
	case topology.ClientProtocolAnyTLS, topology.ClientProtocolHysteria2:
		return topology.SecurityModeTLS
	default:
		return topology.SecurityModeReality
	}
}

// EffectiveTransport returns the normalized transit transport
// (empty for anytls and hysteria2, "vision" default for vless).
func (c TransitInboundConfig) EffectiveTransport() string {
	switch c.EffectiveProtocol() {
	case topology.ClientProtocolAnyTLS, topology.ClientProtocolHysteria2:
		return ""
	}
	if c.Transport != "" {
		return c.Transport
	}
	return topology.TransitTransportVision
}

// InboundConfig configures a single client-facing sing-box inbound listener.
type InboundConfig struct {
	Tag                      string                `json:"tag"`
	Label                    string                `json:"label,omitempty"`
	Enabled                  *bool                 `json:"enabled,omitempty"`
	Protocol                 string                `json:"protocol"`
	Port                     int                   `json:"port"`
	Listen                   string                `json:"listen,omitempty"`
	SecurityMode             string                `json:"security_mode,omitempty"`
	TLSCertSource            string                `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge         string                `json:"tls_acme_challenge,omitempty"`
	TLSCertFile              string                `json:"tls_cert_file,omitempty"`
	TLSKeyFile               string                `json:"tls_key_file,omitempty"`
	TLSSNI                   string                `json:"tls_sni,omitempty"`
	TLSALPN                  []string              `json:"tls_alpn,omitempty"`
	TLSInsecure              bool                  `json:"tls_insecure,omitempty"`
	RealityMode              string                `json:"reality_mode,omitempty"`
	RealitySNI               string                `json:"reality_sni,omitempty"`
	RealityDest              string                `json:"reality_dest,omitempty"`
	CoverTLSPort             int                   `json:"cover_tls_port,omitempty"`
	ShortIDs                 []string              `json:"short_ids,omitempty"`
	ClientFingerprint        string                `json:"client_fingerprint,omitempty"`
	Transport                string                `json:"transport,omitempty"`
	WSPath                   string                `json:"ws_path,omitempty"`
	WSHost                   string                `json:"ws_host,omitempty"`
	GRPCServiceName          string                `json:"grpc_service_name,omitempty"`
	AcceptProxyProtocol      *bool                 `json:"accept_proxy_protocol,omitempty"`
	CDNHost                  string                `json:"cdn_host,omitempty"`
	CDNPort                  int                   `json:"cdn_port,omitempty"`
	Masquerade               *Masquerade           `json:"masquerade,omitempty"`
	Obfs                     string                `json:"obfs,omitempty"`
	ObfsPassword             string                `json:"obfs_password,omitempty"`
	PortHopping              string                `json:"port_hopping,omitempty"`
	UpMbps                   int                   `json:"up_mbps,omitempty"`
	DownMbps                 int                   `json:"down_mbps,omitempty"`
	IgnoreClientBandwidth    bool                  `json:"ignore_client_bandwidth,omitempty"`
	CongestionControl        string                `json:"congestion_control,omitempty"`
	AuthTimeout              string                `json:"auth_timeout,omitempty"`
	ZeroRTTHandshake         bool                  `json:"zero_rtt_handshake,omitempty"`
	Heartbeat                string                `json:"heartbeat,omitempty"`
	PaddingScheme            []string              `json:"padding_scheme,omitempty"`
	IdleSessionCheckInterval string                `json:"idle_session_check_interval,omitempty"`
	IdleSessionTimeout       string                `json:"idle_session_timeout,omitempty"`
	MinIdleSession           int                   `json:"min_idle_session,omitempty"`
	Fallback                 *AnyTLSFallbackConfig `json:"fallback,omitempty"`
}

// EffectiveEnabled reports whether the inbound is enabled (nil defaults to true).
func (c InboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// EffectiveSniff reports whether route-level protocol sniffing is enabled (nil defaults to true).
func (c CoreConfig) EffectiveSniff() bool {
	return c.Sniff == nil || *c.Sniff
}

// EffectiveLogLevel returns the normalized sing-box log level.
func (c CoreConfig) EffectiveLogLevel() string {
	if c.LogLevel != "" {
		return c.LogLevel
	}
	return SingboxDefaultLogLevel
}

// EffectiveTransitPort returns the configured transit port or DefaultTransitPort.
func (c CoreConfig) EffectiveTransitPort() int {
	if c.TransitPort > 0 {
		return c.TransitPort
	}
	return topology.DefaultTransitPort
}

// EffectiveTransitTransport returns the normalized sing-box transit transport ("vision" default).
func (c CoreConfig) EffectiveTransitTransport() string {
	if c.TransitTransport != "" {
		return c.TransitTransport
	}
	return topology.TransitTransportVision
}

// EffectiveURLTestInterval returns the configured sing-box urltest probe interval
// or SingboxDefaultURLTestInterval ("60s").
func (c CoreConfig) EffectiveURLTestInterval() string {
	if c.URLTestInterval != "" {
		return c.URLTestInterval
	}
	return SingboxDefaultURLTestInterval
}

// EffectiveURLTestTolerance returns the configured sing-box urltest latency hysteresis
// threshold in milliseconds or SingboxDefaultURLTestTolerance (100).
func (c CoreConfig) EffectiveURLTestTolerance() int {
	if c.URLTestTolerance > 0 {
		return c.URLTestTolerance
	}
	return SingboxDefaultURLTestTolerance
}

// InboundNetwork returns "udp" for QUIC protocols (hysteria2, tuic) and "tcp" otherwise.
func InboundNetwork(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case topology.ClientProtocolHysteria2, topology.ClientProtocolTUIC:
		return "udp"
	default:
		return "tcp"
	}
}

// ParseSingboxCoreConfig strictly decodes, normalizes, and validates CoreConfig JSON.
func ParseSingboxCoreConfig(rawJSON string) (CoreConfig, error) {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" || trimmed == "{}" {
		return CoreConfig{}, nil
	}
	var cfg CoreConfig
	if err := decodeStrictSingboxJSON(trimmed, &cfg); err != nil {
		return CoreConfig{}, err
	}
	if err := normalizeAndValidateSingboxConfig(&cfg); err != nil {
		return CoreConfig{}, err
	}
	return cfg, nil
}

func decodeStrictSingboxJSON(raw string, dst any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("xray: invalid singbox core_config_json: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("xray: singbox core_config_json must contain a single JSON object")
	}
	return nil
}

func normalizeAndValidateSingboxConfig(cfg *CoreConfig) error {
	if err := normalizeSingboxNodeSettings(cfg); err != nil {
		return err
	}
	if err := validateSingboxClientInbounds(cfg); err != nil {
		return err
	}
	if err := validateSingboxTransitInbounds(cfg); err != nil {
		return err
	}
	return validateSingboxNodeCoverPortCollisions(cfg)
}

func normalizeSingboxNodeSettings(cfg *CoreConfig) error {
	if cfg.LogLevel != "" {
		lvl, err := normalizeSingboxLogLevel(cfg.LogLevel)
		if err != nil {
			return err
		}
		cfg.LogLevel = lvl
	}
	if err := normalizeSingboxTransitSettings(cfg); err != nil {
		return err
	}
	if err := normalizeSingboxRealitySettings(cfg); err != nil {
		return err
	}
	if cfg.DomainStrategy != "" {
		ds, err := normalizeSingboxDomainStrategy(cfg.DomainStrategy)
		if err != nil {
			return err
		}
		cfg.DomainStrategy = ds
	}
	if cfg.BlockPrivateIPs != "" {
		bpi, err := topology.NormalizeBlockPrivateIPs(cfg.BlockPrivateIPs)
		if err != nil {
			return err
		}
		cfg.BlockPrivateIPs = bpi
	}
	return normalizeSingboxURLTestSettings(cfg)
}

func normalizeSingboxRealitySettings(cfg *CoreConfig) error {
	mode := strings.ToLower(strings.TrimSpace(cfg.RealityMode))
	switch mode {
	case "", topology.RealityModeSelfSteal, topology.RealityModeExternal:
		cfg.RealityMode = mode
	default:
		return fmt.Errorf("xray: invalid singbox reality_mode %q (allowed: %s, %s)", cfg.RealityMode, topology.RealityModeSelfSteal, topology.RealityModeExternal)
	}
	sni := strings.TrimSpace(cfg.RealitySNI)
	if sni != "" {
		if err := topology.ValidateSNI(sni); err != nil {
			return err
		}
	}
	cfg.RealitySNI = sni
	dest := strings.TrimSpace(cfg.RealityDest)
	if dest != "" {
		if err := topology.ValidateExternalDest(dest, nil); err != nil {
			return err
		}
	}
	cfg.RealityDest = dest
	if err := topology.ValidateExplicitPort(cfg.CoverTLSPort, "cover_tls_port"); err != nil {
		return err
	}
	if cfg.CoverTLSPort > 0 && (cfg.RealityMode == "" || cfg.RealityMode == topology.RealityModeSelfSteal) {
		if cfg.CoverTLSPort == topology.DefaultAPIPort {
			return fmt.Errorf("xray: singbox cover_tls_port %d collides with v2ray_api port (%d)", cfg.CoverTLSPort, topology.DefaultAPIPort)
		}
		if cfg.CoverTLSPort == topology.DefaultSingboxClashAPIPort {
			return fmt.Errorf("xray: singbox cover_tls_port %d collides with clash_api port (%d)", cfg.CoverTLSPort, topology.DefaultSingboxClashAPIPort)
		}
		if cfg.CoverTLSPort == cfg.EffectiveTransitPort() {
			return fmt.Errorf("xray: singbox cover_tls_port %d collides with transit_port (%d)", cfg.CoverTLSPort, cfg.EffectiveTransitPort())
		}
	}
	return nil
}

func validateSingboxNodeCoverPortCollisions(cfg *CoreConfig) error {
	if cfg.CoverTLSPort <= 0 || (cfg.RealityMode != "" && cfg.RealityMode != topology.RealityModeSelfSteal) {
		return nil
	}
	if len(cfg.ClientInbounds) == 0 {
		if cfg.CoverTLSPort == topology.DefaultPublicPort {
			return fmt.Errorf("xray: singbox cover_tls_port %d collides with default client inbound (%d)", cfg.CoverTLSPort, topology.DefaultPublicPort)
		}
	} else {
		for _, inb := range cfg.ClientInbounds {
			if inb.EffectiveEnabled() && InboundNetwork(inb.Protocol) == "tcp" && inb.Port == cfg.CoverTLSPort {
				return fmt.Errorf("xray: singbox cover_tls_port %d collides with client_inbound %q", cfg.CoverTLSPort, inb.Tag)
			}
		}
	}
	for _, tin := range cfg.TransitInbounds {
		if tin.EffectiveEnabled() && tin.Port == cfg.CoverTLSPort {
			return fmt.Errorf("xray: singbox cover_tls_port %d collides with transit_inbound %q", cfg.CoverTLSPort, tin.Tag)
		}
	}
	return nil
}

func normalizeSingboxURLTestSettings(cfg *CoreConfig) error {
	trimmed := strings.TrimSpace(cfg.URLTestInterval)
	if trimmed == "" {
		cfg.URLTestInterval = ""
	} else {
		d, err := time.ParseDuration(trimmed)
		if err != nil || d < minSingboxURLTestInterval || d > maxSingboxURLTestInterval {
			return fmt.Errorf(
				"xray: invalid singbox urltest_interval %q (expected duration between %s and %s)",
				cfg.URLTestInterval,
				minSingboxURLTestInterval,
				maxSingboxURLTestInterval,
			)
		}
		cfg.URLTestInterval = trimmed
	}
	if cfg.URLTestTolerance < 0 || cfg.URLTestTolerance > maxSingboxURLTestToleranceMS {
		return fmt.Errorf(
			"xray: invalid singbox urltest_tolerance %d (expected 0..%d ms)",
			cfg.URLTestTolerance,
			maxSingboxURLTestToleranceMS,
		)
	}
	return nil
}

func normalizeSingboxTransitSettings(cfg *CoreConfig) error {
	if err := topology.ValidateExplicitPort(cfg.TransitPort, "transit_port"); err != nil {
		return err
	}
	if cfg.TransitPort == topology.DefaultAPIPort {
		return fmt.Errorf("xray: singbox transit_port %d collides with v2ray_api port (%d)", cfg.TransitPort, topology.DefaultAPIPort)
	}
	if cfg.TransitPort == topology.DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox transit_port %d collides with clash_api port (%d)", cfg.TransitPort, topology.DefaultSingboxClashAPIPort)
	}
	if cfg.TransitTransport != "" {
		tt, err := topology.NormalizeSingboxTransitTransport(cfg.TransitTransport)
		if err != nil {
			return err
		}
		cfg.TransitTransport = tt
	}
	if cfg.TransitWSPath != "" {
		if err := topology.ValidateXHTTPPath(cfg.TransitWSPath, "transit_ws_path"); err != nil {
			return err
		}
	}
	if cfg.TransitGRPCServiceName != "" {
		name := strings.TrimSpace(cfg.TransitGRPCServiceName)
		if name == "" || topology.ContainsAnyControl(name) || strings.ContainsAny(name, " \t") {
			return errors.New("xray: invalid singbox transit_grpc_service_name")
		}
		cfg.TransitGRPCServiceName = name
	}
	return nil
}

func normalizeSingboxLogLevel(lvl string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(lvl)) {
	case "trace", "debug", "info", "warn", "error", "fatal", "panic":
		return strings.ToLower(strings.TrimSpace(lvl)), nil
	default:
		return "", fmt.Errorf("xray: unsupported singbox log_level %q", lvl)
	}
}

func normalizeSingboxDomainStrategy(ds string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(ds)) {
	case SingboxDomainStrategyAuto, SingboxDomainStrategyPreferV4, SingboxDomainStrategyPreferV6, SingboxDomainStrategyIPv4Only, SingboxDomainStrategyIPv6Only:
		return strings.ToLower(strings.TrimSpace(ds)), nil
	default:
		return "", fmt.Errorf("xray: unsupported singbox domain_strategy %q", ds)
	}
}

type portRange struct {
	start int
	end   int
	tag   string
}

func validateSingboxClientInbounds(cfg *CoreConfig) error {
	if len(cfg.ClientInbounds) == 0 {
		cfg.ClientInbounds = nil
		return nil
	}
	if len(cfg.ClientInbounds) > topology.MaxClientInboundsPerNode {
		return fmt.Errorf("xray: singbox client_inbounds may define at most %d entries (got %d)", topology.MaxClientInboundsPerNode, len(cfg.ClientInbounds))
	}
	seenTags := make(map[string]struct{}, len(cfg.ClientInbounds))
	seenPorts := make(map[string]string, len(cfg.ClientInbounds))
	var udpHopRanges []portRange
	transitPort := cfg.EffectiveTransitPort()

	for i := range cfg.ClientInbounds {
		inb := &cfg.ClientInbounds[i]
		if err := normalizeAndValidateSingboxInbound(inb, i); err != nil {
			return err
		}
		if _, dup := seenTags[inb.Tag]; dup {
			return fmt.Errorf("xray: duplicate singbox client_inbounds tag %q", inb.Tag)
		}
		seenTags[inb.Tag] = struct{}{}

		netName := InboundNetwork(inb.Protocol)
		key := fmt.Sprintf("%s:%d", netName, inb.Port)
		if prev, dup := seenPorts[key]; dup {
			return fmt.Errorf("xray: singbox client_inbounds %q and %q share %s port %d", prev, inb.Tag, netName, inb.Port)
		}
		seenPorts[key] = inb.Tag

		if inb.EffectiveEnabled() && netName == "tcp" && inb.Port == transitPort {
			return fmt.Errorf("xray: singbox client_inbound %q tcp port %d collides with transit_port (%d)", inb.Tag, inb.Port, transitPort)
		}
		if netName == "udp" {
			for _, prev := range udpHopRanges {
				if inb.Port >= prev.start && inb.Port <= prev.end {
					return fmt.Errorf("xray: singbox client_inbound %q udp port %d overlaps port_hopping of %q (%d-%d)", inb.Tag, inb.Port, prev.tag, prev.start, prev.end)
				}
			}
		}
		if err := checkSingboxPortHoppingRange(inb, seenPorts, &udpHopRanges); err != nil {
			return err
		}
	}
	return nil
}

func checkSingboxPortHoppingRange(inb *InboundConfig, seenPorts map[string]string, ranges *[]portRange) error {
	if inb.PortHopping == "" {
		return nil
	}
	start, end, err := parsePortRange(inb.PortHopping)
	if err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
	}
	if inb.Port >= start && inb.Port <= end {
		return fmt.Errorf("xray: singbox client_inbound %q listen port %d overlaps port_hopping range %s", inb.Tag, inb.Port, inb.PortHopping)
	}
	for k, tag := range seenPorts {
		if !strings.HasPrefix(k, "udp:") {
			continue
		}
		p, _ := strconv.Atoi(strings.TrimPrefix(k, "udp:"))
		if p >= start && p <= end && tag != inb.Tag {
			return fmt.Errorf("xray: singbox client_inbound %q port_hopping range %s overlaps udp port %d of %q", inb.Tag, inb.PortHopping, p, tag)
		}
	}
	for _, prev := range *ranges {
		if start <= prev.end && prev.start <= end {
			return fmt.Errorf("xray: singbox client_inbound %q port_hopping %s overlaps %q (%d-%d)", inb.Tag, inb.PortHopping, prev.tag, prev.start, prev.end)
		}
	}
	*ranges = append(*ranges, portRange{start: start, end: end, tag: inb.Tag})
	return nil
}

func normalizeAndValidateSingboxInbound(inb *InboundConfig, idx int) error {
	tag, err := topology.ValidateClientInboundTag(inb.Tag)
	if err != nil {
		return fmt.Errorf("xray: singbox client_inbounds[%d]: %w", idx, err)
	}
	inb.Tag = tag
	inb.Label = strings.TrimSpace(inb.Label)
	if len(inb.Label) > 64 || topology.ContainsAnyControl(inb.Label) {
		return fmt.Errorf("xray: singbox client_inbound %q has invalid label", inb.Tag)
	}
	if inb.Port < 1 || inb.Port > 65535 {
		return fmt.Errorf("xray: singbox client_inbound %q has invalid port %d", inb.Tag, inb.Port)
	}
	if inb.Port == topology.DefaultAPIPort {
		return fmt.Errorf("xray: singbox client_inbound %q port %d collides with v2ray_api port (%d)", inb.Tag, inb.Port, topology.DefaultAPIPort)
	}
	if inb.Port == topology.DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox client_inbound %q port %d collides with clash_api port (%d)", inb.Tag, inb.Port, topology.DefaultSingboxClashAPIPort)
	}
	proto, err := normalizeSingboxInboundProtocol(inb.Protocol)
	if err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
	}
	inb.Protocol = proto
	if err := validateSingboxInboundListen(inb); err != nil {
		return err
	}
	if err := validateSingboxInboundSecurity(inb); err != nil {
		return err
	}
	return validateSingboxInboundProtocolFields(inb)
}

func normalizeSingboxInboundProtocol(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case topology.ClientProtocolHysteria2:
		return topology.ClientProtocolHysteria2, nil
	case topology.ClientProtocolTUIC:
		return topology.ClientProtocolTUIC, nil
	case topology.ClientProtocolAnyTLS:
		return topology.ClientProtocolAnyTLS, nil
	case topology.ClientProtocolVLESS:
		return topology.ClientProtocolVLESS, nil
	default:
		return "", fmt.Errorf("unsupported singbox protocol %q (allowed: hysteria2, tuic, anytls, vless)", raw)
	}
}

func validateSingboxInboundListen(inb *InboundConfig) error {
	if inb.Listen == "" {
		return nil
	}
	listen := strings.TrimSpace(inb.Listen)
	addr, err := netip.ParseAddr(listen)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return fmt.Errorf("xray: singbox client_inbound %q invalid listen address %q", inb.Tag, inb.Listen)
	}
	inb.Listen = addr.Unmap().String()
	return nil
}

func validateSingboxInboundSecurity(inb *InboundConfig) error {
	sec, err := normalizeSingboxInboundSecurityMode(inb.Protocol, inb.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
	}
	inb.SecurityMode = sec

	if err := validateSingboxInboundTLSSettings(inb, sec, "client_inbound"); err != nil {
		return err
	}
	if err := validateSingboxInboundRealitySettings(inb, sec, "client_inbound"); err != nil {
		return err
	}
	if sec == topology.SecurityModeNone {
		listen := strings.TrimSpace(inb.Listen)
		if listen == "" {
			inb.Listen = topology.DefaultNoneListenAddr
		} else if listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("xray: singbox client_inbound %q with security_mode %q requires loopback listen (127.0.0.1 or ::1)", inb.Tag, topology.SecurityModeNone)
		}
	}
	return validateSingboxInboundCDN(inb, "client_inbound")
}

func normalizeSingboxInboundSecurityMode(proto, rawSec string) (string, error) {
	sec := strings.ToLower(strings.TrimSpace(rawSec))
	if proto != topology.ClientProtocolVLESS {
		if sec != "" && sec != topology.SecurityModeTLS {
			return "", fmt.Errorf("protocol %q requires security_mode %q (got %q)", proto, topology.SecurityModeTLS, rawSec)
		}
		return topology.SecurityModeTLS, nil
	}
	switch sec {
	case "", topology.SecurityModeReality:
		return topology.SecurityModeReality, nil
	case topology.SecurityModeTLS:
		return topology.SecurityModeTLS, nil
	case topology.SecurityModeNone:
		return topology.SecurityModeNone, nil
	default:
		return "", fmt.Errorf("unsupported security_mode %q for singbox vless", rawSec)
	}
}

func validateSingboxInboundTLSSettings(inb *InboundConfig, sec, kind string) error {
	if inb.TLSSNI != "" {
		if err := topology.ValidateTLSSNI(inb.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSSNI = strings.ToLower(strings.TrimSpace(inb.TLSSNI))
	}
	if len(inb.TLSALPN) > 0 {
		alpn, err := topology.NormalizeTLSALPN(inb.TLSALPN)
		if err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSALPN = alpn
	}
	if sec == topology.SecurityModeTLS {
		return validateSingboxInboundTLSCertConfig(inb, kind)
	}
	if inb.TLSCertSource != "" || inb.TLSACMEChallenge != "" || inb.TLSCertFile != "" || inb.TLSKeyFile != "" {
		return fmt.Errorf("xray: singbox %s %q tls certificate fields require security_mode %q", kind, inb.Tag, topology.SecurityModeTLS)
	}
	return nil
}

func validateSingboxInboundTLSCertConfig(inb *InboundConfig, kind string) error {
	if inb.TLSCertSource != "" {
		src, err := topology.NormalizeTLSCertSource(inb.TLSCertSource)
		if err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSCertSource = src
	}
	if inb.TLSACMEChallenge != "" {
		ch, err := topology.NormalizeTLSACMEChallenge(inb.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSACMEChallenge = ch
	}
	effSrc := topology.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, "")
	if effSrc == topology.TLSCertSourceManagedACME {
		if strings.TrimSpace(inb.TLSCertFile) != "" || strings.TrimSpace(inb.TLSKeyFile) != "" {
			return fmt.Errorf("xray: singbox %s %q tls_cert_file/tls_key_file must be empty when tls_cert_source is %q", kind, inb.Tag, topology.TLSCertSourceManagedACME)
		}
		return nil
	}
	if inb.TLSACMEChallenge != "" {
		return fmt.Errorf("xray: singbox %s %q tls_acme_challenge requires tls_cert_source %q", kind, inb.Tag, topology.TLSCertSourceManagedACME)
	}
	if err := topology.ValidateLocalFilePath(inb.TLSCertFile, "tls_cert_file"); err != nil {
		return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
	}
	if err := topology.ValidateLocalFilePath(inb.TLSKeyFile, "tls_key_file"); err != nil {
		return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
	}
	return nil
}

func validateSingboxInboundRealitySettings(inb *InboundConfig, sec, kind string) error {
	if sec != topology.SecurityModeReality {
		if hasRealityFields(inb) {
			return fmt.Errorf("xray: singbox %s %q reality fields are only allowed with vless security_mode %q", kind, inb.Tag, topology.SecurityModeReality)
		}
	}
	if inb.RealityMode != "" && inb.RealityMode != topology.RealityModeSelfSteal && inb.RealityMode != topology.RealityModeExternal {
		return fmt.Errorf("xray: singbox %s %q invalid reality_mode %q", kind, inb.Tag, inb.RealityMode)
	}
	if inb.RealitySNI != "" {
		if err := topology.ValidateSNI(inb.RealitySNI); err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.RealitySNI = strings.TrimSpace(inb.RealitySNI)
	}
	inb.RealityDest = strings.TrimSpace(inb.RealityDest)
	return validateSingboxRealityPeerSettings(inb, kind)
}

func hasRealityFields(inb *InboundConfig) bool {
	return inb.RealityMode != "" || inb.RealitySNI != "" || inb.RealityDest != "" ||
		inb.CoverTLSPort != 0 || len(inb.ShortIDs) > 0
}

func validateSingboxRealityPeerSettings(inb *InboundConfig, kind string) error {
	if err := topology.ValidateExplicitPort(inb.CoverTLSPort, "cover_tls_port"); err != nil {
		return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
	}
	if inb.CoverTLSPort == topology.DefaultAPIPort {
		return fmt.Errorf("xray: singbox %s %q cover_tls_port %d collides with v2ray_api port (%d)", kind, inb.Tag, inb.CoverTLSPort, topology.DefaultAPIPort)
	}
	if inb.CoverTLSPort == topology.DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox %s %q cover_tls_port %d collides with clash_api port (%d)", kind, inb.Tag, inb.CoverTLSPort, topology.DefaultSingboxClashAPIPort)
	}
	for _, sid := range inb.ShortIDs {
		if err := topology.ValidateShortID(sid); err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.ClientFingerprint != "" {
		fp, err := topology.NormalizeFingerprint(inb.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.ClientFingerprint = fp
	}
	return nil
}

func validateSingboxInboundCDN(inb *InboundConfig, kind string) error {
	if inb.CDNHost != "" {
		addr, _, err := topology.ValidatePublicEndpointAddress(inb.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
		}
		inb.CDNHost = addr
	}
	if err := topology.ValidateExplicitPort(inb.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: singbox %s %q: %w", kind, inb.Tag, err)
	}
	return nil
}

func validateSingboxInboundProtocolFields(inb *InboundConfig) error {
	if inb.Protocol != topology.ClientProtocolHysteria2 && hasHysteria2Fields(inb) {
		return fmt.Errorf("xray: singbox client_inbound %q hysteria2 fields are only valid for protocol hysteria2", inb.Tag)
	}
	if inb.Protocol != topology.ClientProtocolTUIC && hasTUICFields(inb) {
		return fmt.Errorf("xray: singbox client_inbound %q tuic fields are only valid for protocol tuic", inb.Tag)
	}
	if inb.Protocol != topology.ClientProtocolAnyTLS && hasAnyTLSFields(inb) {
		return fmt.Errorf("xray: singbox client_inbound %q anytls fields are only valid for protocol anytls", inb.Tag)
	}
	switch inb.Protocol {
	case topology.ClientProtocolVLESS:
		return validateSingboxVLESSFields(inb)
	case topology.ClientProtocolHysteria2:
		return validateSingboxHysteria2Fields(inb)
	case topology.ClientProtocolTUIC:
		return validateSingboxTUICFields(inb)
	case topology.ClientProtocolAnyTLS:
		return validateSingboxAnyTLSFields(inb)
	}
	return nil
}

func hasHysteria2Fields(inb *InboundConfig) bool {
	return !inb.Masquerade.IsEmptyString() || inb.Obfs != "" || inb.ObfsPassword != "" ||
		inb.PortHopping != "" || inb.UpMbps != 0 || inb.DownMbps != 0 || inb.IgnoreClientBandwidth
}

func hasTUICFields(inb *InboundConfig) bool {
	return inb.CongestionControl != "" || inb.AuthTimeout != "" || inb.ZeroRTTHandshake || inb.Heartbeat != ""
}

func hasAnyTLSFields(inb *InboundConfig) bool {
	return hasSingboxAnyTLSParams(inb.PaddingScheme, inb.IdleSessionCheckInterval, inb.IdleSessionTimeout, inb.MinIdleSession) || inb.Fallback != nil
}

func hasSingboxAnyTLSParams(paddingScheme []string, idleCheck, idleTimeout string, minIdle int) bool {
	return len(paddingScheme) > 0 || idleCheck != "" || idleTimeout != "" || minIdle != 0
}

func validateSingboxVLESSFields(inb *InboundConfig) error {
	tr := strings.ToLower(strings.TrimSpace(inb.Transport))
	switch tr {
	case "", topology.ClientTransportVision:
		inb.Transport = topology.ClientTransportVision
	case topology.ClientTransportWS, topology.ClientTransportGRPC:
		inb.Transport = tr
	default:
		return fmt.Errorf("xray: singbox client_inbound %q unsupported vless transport %q (allowed: vision, ws, grpc)", inb.Tag, inb.Transport)
	}
	if inb.SecurityMode == topology.SecurityModeNone && inb.Transport == topology.ClientTransportVision {
		return fmt.Errorf("xray: singbox client_inbound %q transport %q is incompatible with security_mode %q", inb.Tag, topology.ClientTransportVision, topology.SecurityModeNone)
	}
	if inb.WSPath != "" {
		if err := topology.ValidateXHTTPPath(inb.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
		}
	}
	if inb.WSHost != "" {
		if err := topology.ValidateHTTPHostHeader(inb.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
		}
		inb.WSHost = strings.ToLower(strings.TrimSpace(inb.WSHost))
	}
	if inb.GRPCServiceName != "" {
		svc := strings.TrimSpace(inb.GRPCServiceName)
		if topology.ContainsAnyControl(svc) || strings.ContainsAny(svc, " \t") {
			return fmt.Errorf("xray: singbox client_inbound %q invalid grpc_service_name", inb.Tag)
		}
		inb.GRPCServiceName = svc
	}
	return nil
}

func validateSingboxHysteria2Fields(inb *InboundConfig) error {
	if inb.Transport != "" {
		return fmt.Errorf("xray: singbox client_inbound %q transport must be empty for protocol hysteria2", inb.Tag)
	}
	if err := validateSingboxMasquerade(inb); err != nil {
		return err
	}
	if err := validateSingboxHysteria2Obfs(inb); err != nil {
		return err
	}
	if inb.PortHopping != "" {
		start, end, err := parsePortRange(inb.PortHopping)
		if err != nil {
			return fmt.Errorf("xray: singbox client_inbound %q: %w", inb.Tag, err)
		}
		inb.PortHopping = fmt.Sprintf("%d-%d", start, end)
	}
	if inb.UpMbps < 0 || inb.UpMbps > maxSingboxBandwidthMbps {
		return fmt.Errorf("xray: singbox client_inbound %q invalid up_mbps %d", inb.Tag, inb.UpMbps)
	}
	if inb.DownMbps < 0 || inb.DownMbps > maxSingboxBandwidthMbps {
		return fmt.Errorf("xray: singbox client_inbound %q invalid down_mbps %d", inb.Tag, inb.DownMbps)
	}
	return nil
}

func validateSingboxHysteria2Obfs(inb *InboundConfig) error {
	inb.Obfs = strings.ToLower(strings.TrimSpace(inb.Obfs))
	switch inb.Obfs {
	case "":
		if inb.ObfsPassword != "" {
			return fmt.Errorf("xray: singbox client_inbound %q obfs_password requires obfs=\"salamander\"", inb.Tag)
		}
	case "salamander":
		if strings.TrimSpace(inb.ObfsPassword) == "" || topology.ContainsAnyControl(inb.ObfsPassword) {
			return fmt.Errorf("xray: singbox client_inbound %q obfs=\"salamander\" requires non-empty obfs_password without control characters", inb.Tag)
		}
	default:
		return fmt.Errorf("xray: singbox client_inbound %q unsupported obfs %q (allowed: salamander)", inb.Tag, inb.Obfs)
	}
	return nil
}

func parsePortRange(raw string) (int, int, error) {
	s := strings.TrimSpace(raw)
	sep := "-"
	if strings.Contains(s, ":") && !strings.Contains(s, "-") {
		sep = ":"
	}
	parts := strings.Split(s, sep)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid port_hopping %q (expected start-end)", raw)
	}
	start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || start < 1 || end > 65535 || start >= end {
		return 0, 0, fmt.Errorf("invalid port_hopping %q (expected 1 <= start < end <= 65535)", raw)
	}
	return start, end, nil
}

func validateSingboxTUICFields(inb *InboundConfig) error {
	if inb.Transport != "" {
		return fmt.Errorf("xray: singbox client_inbound %q transport must be empty for protocol tuic", inb.Tag)
	}
	cc := strings.ToLower(strings.TrimSpace(inb.CongestionControl))
	switch cc {
	case "", "bbr", "cubic", "new_reno":
		inb.CongestionControl = cc
	default:
		return fmt.Errorf("xray: singbox client_inbound %q unsupported congestion_control %q (allowed: bbr, cubic, new_reno)", inb.Tag, inb.CongestionControl)
	}
	if err := validatePositiveDuration("auth_timeout", &inb.AuthTimeout, inb.Tag); err != nil {
		return err
	}
	return validatePositiveDuration("heartbeat", &inb.Heartbeat, inb.Tag)
}

func validateSingboxAnyTLSFields(inb *InboundConfig) error {
	if inb.Transport != "" {
		return fmt.Errorf("xray: singbox client_inbound %q transport must be empty for protocol anytls", inb.Tag)
	}
	if err := validateSingboxAnyTLSFallback("client_inbound", inb.Tag, inb.Port, inb.Fallback); err != nil {
		return err
	}
	return validateSingboxAnyTLSParams(
		"client_inbound",
		inb.Tag,
		&inb.PaddingScheme,
		&inb.IdleSessionCheckInterval,
		&inb.IdleSessionTimeout,
		inb.MinIdleSession,
	)
}

func validateSingboxAnyTLSFallback(kind, tag string, listenPort int, fb *AnyTLSFallbackConfig) error {
	if fb == nil {
		return nil
	}
	server := strings.TrimSpace(fb.Server)
	addr, err := netip.ParseAddr(server)
	if err != nil || !addr.IsValid() || addr.Zone() != "" || !addr.IsLoopback() {
		return fmt.Errorf("xray: singbox %s %q fallback.server %q must be a loopback IP literal (127.0.0.1 or ::1)", kind, tag, fb.Server)
	}
	if fb.ServerPort < 1 || fb.ServerPort > 65535 {
		return fmt.Errorf("xray: singbox %s %q fallback.server_port %d must be between 1 and 65535", kind, tag, fb.ServerPort)
	}
	if fb.ServerPort == topology.DefaultAPIPort {
		return fmt.Errorf("xray: singbox %s %q fallback.server_port collides with v2ray_api port (%d)", kind, tag, topology.DefaultAPIPort)
	}
	if fb.ServerPort == topology.DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox %s %q fallback.server_port collides with clash_api port (%d)", kind, tag, topology.DefaultSingboxClashAPIPort)
	}
	for _, reserved := range []struct {
		port int
		name string
	}{
		{8090, "waygated admin"},
		{8091, "waygated subscription"},
		{9223, "waygate-agent"},
	} {
		if fb.ServerPort == reserved.port {
			return fmt.Errorf("xray: singbox %s %q fallback.server_port collides with %s default port (%d)", kind, tag, reserved.name, reserved.port)
		}
	}
	if listenPort > 0 && fb.ServerPort == listenPort {
		return fmt.Errorf("xray: singbox %s %q fallback.server_port must differ from inbound listen port %d", kind, tag, listenPort)
	}
	fb.Server = addr.Unmap().String()
	return nil
}

func validateSingboxAnyTLSParams(
	kind, tag string,
	paddingScheme *[]string,
	idleCheck, idleTimeout *string,
	minIdle int,
) error {
	if len(*paddingScheme) > maxSingboxPaddingSchemeEntries {
		return fmt.Errorf("xray: singbox %s %q padding_scheme exceeds %d entries", kind, tag, maxSingboxPaddingSchemeEntries)
	}
	for i := range *paddingScheme {
		line := strings.TrimSpace((*paddingScheme)[i])
		if line == "" || topology.ContainsAnyControl(line) {
			return fmt.Errorf("xray: singbox %s %q padding_scheme[%d] must be non-empty without control characters", kind, tag, i)
		}
		(*paddingScheme)[i] = line
	}
	if err := validatePositiveDurationForKind(kind, "idle_session_check_interval", idleCheck, tag); err != nil {
		return err
	}
	if err := validatePositiveDurationForKind(kind, "idle_session_timeout", idleTimeout, tag); err != nil {
		return err
	}
	if minIdle < 0 || minIdle > 1024 {
		return fmt.Errorf("xray: singbox %s %q invalid min_idle_session %d", kind, tag, minIdle)
	}
	return nil
}

func validatePositiveDuration(field string, val *string, tag string) error {
	return validatePositiveDurationForKind("client_inbound", field, val, tag)
}

func validatePositiveDurationForKind(kind, field string, val *string, tag string) error {
	trimmed := strings.TrimSpace(*val)
	if trimmed == "" {
		*val = ""
		return nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d <= 0 {
		return fmt.Errorf("xray: singbox %s %q invalid %s %q", kind, tag, field, *val)
	}
	*val = trimmed
	return nil
}
