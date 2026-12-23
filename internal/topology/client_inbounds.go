package topology

import (
	"fmt"
	"net/netip"
	"strings"
)

// ClientInboundNetwork returns the L4 transport network ("tcp" or "udp") for a client inbound protocol.
func ClientInboundNetwork(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case ClientProtocolHysteria2, ClientProtocolTUIC:
		return InboundNetworkUDP
	default:
		return InboundNetworkTCP
	}
}

// NamedInboundWireTagPrefix returns the collision-free Xray inbound tag prefix for a named inbound slug.
func NamedInboundWireTagPrefix(tag string) string {
	return "client-in-" + tag
}

// ValidateClientInboundTag strictly validates a named client inbound tag slug.
// Empty string is rejected here (callers handling optional chain tags check empty separately).
func ValidateClientInboundTag(raw string) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" {
		return "", fmt.Errorf("xray: client inbound tag is required")
	}
	if len(tag) > 32 {
		return "", fmt.Errorf("xray: client inbound tag %q must be at most 32 characters", tag)
	}
	if err := validateInboundTagCharset(tag); err != nil {
		return "", err
	}
	if isReservedClientInboundTag(tag) {
		return "", fmt.Errorf("xray: client inbound tag %q is reserved", tag)
	}
	return tag, nil
}

func validateInboundTagCharset(tag string) error {
	for i := 0; i < len(tag); i++ {
		ch := tag[i]
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if !isLower && !isDigit && ch != '_' && ch != '-' {
			return fmt.Errorf("xray: client inbound tag %q must contain only lowercase letters, digits, '-' or '_'", tag)
		}
		if i == 0 && !isLower && !isDigit {
			return fmt.Errorf("xray: client inbound tag %q must start with a lowercase letter or digit", tag)
		}
		if ch == '-' && (i == len(tag)-1 || tag[i+1] == '-') {
			return fmt.Errorf("xray: client inbound tag %q must not end with '-' or contain '--'", tag)
		}
	}
	return nil
}

func isReservedClientInboundTag(tag string) bool {
	switch tag {
	case "default", "primary", "api", "client", "transit", "direct", "block", "blackhole":
		return true
	}
	return strings.HasPrefix(tag, "client-") ||
		strings.HasPrefix(tag, "transit") ||
		strings.HasPrefix(tag, "api-") ||
		strings.HasPrefix(tag, "egress-") ||
		strings.HasPrefix(tag, "chain-")
}

type RawClientInboundHints struct {
	Tag                 string                 `json:"tag"`
	Label               string                 `json:"label"`
	Enabled             *bool                  `json:"enabled"`
	Port                int                    `json:"port"`
	Transport           string                 `json:"transport"`
	SecurityMode        string                 `json:"security_mode"`
	BehindSNIMux        *bool                  `json:"behind_sni_mux"`
	RealityMode         string                 `json:"reality_mode"`
	RealitySNI          string                 `json:"reality_sni"`
	RealityDest         string                 `json:"reality_dest"`
	CoverTLSPort        int                    `json:"cover_tls_port"`
	ShortIDs            []string               `json:"short_ids"`
	ClientFingerprint   string                 `json:"client_fingerprint"`
	SpiderX             string                 `json:"spider_x"`
	TLSCertSource       string                 `json:"tls_cert_source"`
	TLSACMEChallenge    string                 `json:"tls_acme_challenge"`
	TLSCertFile         string                 `json:"tls_cert_file"`
	TLSKeyFile          string                 `json:"tls_key_file"`
	TLSSNI              string                 `json:"tls_sni"`
	TLSALPN             []string               `json:"tls_alpn"`
	TLSRejectUnknownSNI *bool                  `json:"tls_reject_unknown_sni"`
	NoneListenAddr      string                 `json:"none_listen_addr"`
	CDNHost             string                 `json:"cdn_host"`
	CDNPort             int                    `json:"cdn_port"`
	XHTTPPath           string                 `json:"xhttp_path"`
	XHTTPMode           string                 `json:"xhttp_mode"`
	XHTTPHost           string                 `json:"xhttp_host"`
	XPaddingBytes       string                 `json:"x_padding_bytes"`
	XMux                *RawXMuxHints          `json:"xmux"`
	XHTTPDownload       *RawXHTTPDownloadHints `json:"xhttp_download"`
	WSPath              string                 `json:"ws_path"`
	WSHost              string                 `json:"ws_host"`
	GRPCServiceName     string                 `json:"grpc_service_name"`
	HTTPUpgradePath     string                 `json:"httpupgrade_path"`
	HTTPUpgradeHost     string                 `json:"httpupgrade_host"`
	AcceptProxyProtocol *bool                  `json:"accept_proxy_protocol"`
}

type ParsedClientInbound struct {
	Tag                      string
	Label                    string
	Enabled                  bool
	Port                     int
	Transport                string
	SecurityMode             string
	BehindSNIMux             bool
	RealityMode              string
	RealitySNI               string
	RealityDest              string
	CoverTLSPort             int
	ShortIDs                 []string
	Fingerprint              string
	SpiderX                  string
	TLSCertSource            string
	TLSACMEChallenge         string
	TLSCertFile              string
	TLSKeyFile               string
	TLSSNI                   string
	TLSALPN                  []string
	TLSRejectUnknownSNI      bool
	NoneListenAddr           string
	CDNHost                  string
	CDNHostIsIP              bool
	CDNPort                  int
	XHTTPPath                string
	XHTTPMode                string
	XHTTPHost                string
	XPaddingBytes            string
	ClientXMux               *XHTTPXMuxSettings
	XHTTPDownload            *ParsedXHTTPDownload
	WSPath                   string
	WSHost                   string
	GRPCServiceName          string
	HTTPUpgradePath          string
	HTTPUpgradeHost          string
	AcceptProxyProtocol      *bool
	Protocol                 string
	Listen                   string
	TLSInsecure              bool
	Masquerade               any
	Obfs                     string
	ObfsPassword             string
	PortHopping              string
	UpMbps                   int
	DownMbps                 int
	IgnoreClientBandwidth    bool
	CongestionControl        string
	AuthTimeout              string
	ZeroRTTHandshake         bool
	Heartbeat                string
	PaddingScheme            []string
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	FallbackServer           string
	FallbackServerPort       int
}

type ResolvedClientInbound struct {
	Tag                      string
	Label                    string
	IsDefault                bool
	Enabled                  bool
	Port                     int // explicit listen port for named inbound (0 for primary)
	Transport                string
	SecurityMode             string
	BehindSNIMux             bool
	AcceptProxyProtocol      *bool
	RealityMode              string
	RealitySNI               string
	RealityDest              string
	CoverTLSPort             int
	ShortIDs                 []string
	Fingerprint              string
	SpiderX                  string
	TLSCertSource            string
	TLSACMEChallenge         string
	TLSCertFile              string
	TLSKeyFile               string
	TLSSNI                   string
	TLSALPN                  []string
	TLSRejectUnknownSNI      bool
	NoneListenAddr           string
	CDNHost                  string
	CDNHostIsIP              bool
	CDNPort                  int
	XHTTPPath                string
	XHTTPMode                string
	XHTTPHost                string
	XPaddingBytes            string
	ClientXMux               *XHTTPXMuxSettings
	XHTTPDownload            *ParsedXHTTPDownload
	WSPath                   string
	WSHost                   string
	GRPCServiceName          string
	HTTPUpgradePath          string
	HTTPUpgradeHost          string
	Protocol                 string
	Listen                   string
	TLSInsecure              bool
	Masquerade               any
	Obfs                     string
	ObfsPassword             string
	PortHopping              string
	UpMbps                   int
	DownMbps                 int
	IgnoreClientBandwidth    bool
	CongestionControl        string
	AuthTimeout              string
	ZeroRTTHandshake         bool
	Heartbeat                string
	PaddingScheme            []string
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	FallbackServer           string
	FallbackServerPort       int
}

// ParseRawClientInbounds parses and validates raw client inbound hint objects for nodeName.
func ParseRawClientInbounds(raw []RawClientInboundHints, nodeName string) ([]ParsedClientInbound, error) {
	return parseRawClientInbounds(raw, nodeName)
}

func parseRawClientInbounds(raw []RawClientInboundHints, nodeName string) ([]ParsedClientInbound, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > MaxClientInboundsPerNode {
		return nil, fmt.Errorf("xray: node %q defines %d client_inbounds (max %d)", nodeName, len(raw), MaxClientInboundsPerNode)
	}
	seenTags := make(map[string]struct{}, len(raw))
	seenPorts := make(map[int]string, len(raw))
	out := make([]ParsedClientInbound, 0, len(raw))
	for i, item := range raw {
		parsed, err := parseSingleClientInbound(item, nodeName, i)
		if err != nil {
			return nil, err
		}
		if _, dup := seenTags[parsed.Tag]; dup {
			return nil, fmt.Errorf("xray: node %q has duplicate client_inbound tag %q", nodeName, parsed.Tag)
		}
		seenTags[parsed.Tag] = struct{}{}
		if prevTag, dupPort := seenPorts[parsed.Port]; dupPort {
			return nil, fmt.Errorf("xray: node %q client_inbounds %q and %q share port %d", nodeName, prevTag, parsed.Tag, parsed.Port)
		}
		seenPorts[parsed.Port] = parsed.Tag
		out = append(out, parsed)
	}
	return out, nil
}

func parseSingleClientInbound(raw RawClientInboundHints, nodeName string, idx int) (ParsedClientInbound, error) {
	tag, err := ValidateClientInboundTag(raw.Tag)
	if err != nil {
		return ParsedClientInbound{}, fmt.Errorf("xray: node %q client_inbounds[%d]: %w", nodeName, idx, err)
	}
	if raw.Port < 1 || raw.Port > 65535 {
		return ParsedClientInbound{}, fmt.Errorf("xray: node %q client_inbound %q has invalid port %d", nodeName, tag, raw.Port)
	}
	transport, secMode, behindSNIMux, err := validateParsedInboundProfile(raw, nodeName, tag)
	if err != nil {
		return ParsedClientInbound{}, err
	}
	enabled := raw.Enabled == nil || *raw.Enabled

	p := ParsedClientInbound{
		Tag:          tag,
		Label:        strings.TrimSpace(raw.Label),
		Enabled:      enabled,
		Port:         raw.Port,
		Transport:    transport,
		SecurityMode: secMode,
		BehindSNIMux: behindSNIMux,
	}
	if raw.AcceptProxyProtocol != nil {
		v := *raw.AcceptProxyProtocol
		p.AcceptProxyProtocol = &v
	}
	if err := applyParsedInboundSecurity(&p, raw, nodeName); err != nil {
		return ParsedClientInbound{}, err
	}
	if err := applyParsedInboundTransport(&p, raw, nodeName); err != nil {
		return ParsedClientInbound{}, err
	}
	return p, nil
}

func validateParsedInboundProfile(raw RawClientInboundHints, nodeName, tag string) (transport, secMode string, behindSNIMux bool, err error) {
	transport, err = NormalizeCoreClientTransport(raw.Transport)
	if err != nil {
		return "", "", false, fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, tag, err)
	}
	secMode, err = NormalizeSecurityMode(raw.SecurityMode)
	if err != nil {
		return "", "", false, fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, tag, err)
	}
	behindSNIMux = raw.BehindSNIMux != nil && *raw.BehindSNIMux
	if secMode == SecurityModeNone && transport == ClientTransportVision {
		return "", "", false, fmt.Errorf("xray: node %q client_inbound %q: transport %q is incompatible with security_mode %q", nodeName, tag, ClientTransportVision, SecurityModeNone)
	}
	if secMode == SecurityModeNone && behindSNIMux {
		return "", "", false, fmt.Errorf("xray: node %q client_inbound %q: behind_sni_mux is incompatible with security_mode %q", nodeName, tag, SecurityModeNone)
	}
	if behindSNIMux && raw.Port == DefaultPublicPort {
		return "", "", false, fmt.Errorf("xray: node %q client_inbound %q: behind_sni_mux inbound cannot use port %d", nodeName, tag, DefaultPublicPort)
	}
	return transport, secMode, behindSNIMux, nil
}

func applyParsedInboundSecurity(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundReality(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedInboundTLSAndNone(p, raw, nodeName); err != nil {
		return err
	}
	if raw.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(raw.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.CDNHost = addr
		p.CDNHostIsIP = isIP
	}
	if err := ValidateExplicitPort(raw.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
	}
	p.CDNPort = raw.CDNPort
	return nil
}

func applyParsedInboundReality(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if raw.RealityMode != "" && raw.RealityMode != RealityModeSelfSteal && raw.RealityMode != RealityModeExternal {
		return fmt.Errorf("xray: node %q client_inbound %q: invalid reality_mode %q", nodeName, p.Tag, raw.RealityMode)
	}
	p.RealityMode = raw.RealityMode
	if raw.RealitySNI != "" {
		if err := ValidateSNI(raw.RealitySNI); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.RealitySNI = strings.TrimSpace(raw.RealitySNI)
	}
	p.RealityDest = strings.TrimSpace(raw.RealityDest)
	if raw.CoverTLSPort < 0 || raw.CoverTLSPort > 65535 {
		return fmt.Errorf("xray: node %q client_inbound %q: invalid cover_tls_port %d", nodeName, p.Tag, raw.CoverTLSPort)
	}
	p.CoverTLSPort = raw.CoverTLSPort
	return applyParsedInboundRealityClientOpts(p, raw, nodeName)
}

func applyParsedInboundRealityClientOpts(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if raw.ShortIDs != nil {
		if len(raw.ShortIDs) == 0 {
			return fmt.Errorf("xray: node %q client_inbound %q: short_ids must not be empty when specified", nodeName, p.Tag)
		}
		for _, sid := range raw.ShortIDs {
			if err := ValidateShortID(sid); err != nil {
				return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
			}
		}
		p.ShortIDs = append([]string(nil), raw.ShortIDs...)
	}
	if raw.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(raw.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.Fingerprint = fp
	}
	if raw.SpiderX != "" {
		spx, err := NormalizeSpiderX(raw.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.SpiderX = spx
	}
	return nil
}

func applyParsedInboundTLSAndNone(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundTLSSource(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedInboundTLSCertPaths(p, raw, nodeName); err != nil {
		return err
	}
	if raw.NoneListenAddr != "" && p.SecurityMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q client_inbound %q: none_listen_addr is only allowed with security_mode %q", nodeName, p.Tag, SecurityModeNone)
	}
	if raw.NoneListenAddr != "" || p.SecurityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(raw.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.NoneListenAddr = listen
	}
	return nil
}

func applyParsedInboundTLSSource(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if raw.TLSSNI != "" {
		if err := ValidateTLSSNI(raw.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSSNI = strings.ToLower(strings.TrimSpace(raw.TLSSNI))
	}
	if raw.TLSCertSource != "" {
		certSrc, err := NormalizeTLSCertSource(raw.TLSCertSource)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSCertSource = certSrc
	}
	if raw.TLSACMEChallenge != "" {
		ch, err := NormalizeTLSACMEChallenge(raw.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSACMEChallenge = ch
	}
	return nil
}

func applyParsedInboundTLSCertPaths(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if raw.TLSCertFile != "" {
		if err := ValidateLocalFilePath(raw.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSCertFile = strings.TrimSpace(raw.TLSCertFile)
	}
	if raw.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(raw.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSKeyFile = strings.TrimSpace(raw.TLSKeyFile)
	}
	if len(raw.TLSALPN) > 0 {
		alpn, err := NormalizeTLSALPN(raw.TLSALPN)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSALPN = alpn
	}
	if raw.TLSRejectUnknownSNI != nil {
		p.TLSRejectUnknownSNI = *raw.TLSRejectUnknownSNI
	}
	return nil
}

func applyParsedInboundTransport(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundXHTTP(p, raw, nodeName); err != nil {
		return err
	}
	if raw.WSPath != "" {
		if err := ValidateXHTTPPath(raw.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.WSPath = raw.WSPath
	}
	if raw.WSHost != "" {
		if err := ValidateHTTPHostHeader(raw.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.WSHost = strings.ToLower(raw.WSHost)
	}
	p.GRPCServiceName = strings.TrimSpace(raw.GRPCServiceName)
	if raw.HTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(raw.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.HTTPUpgradePath = raw.HTTPUpgradePath
	}
	if raw.HTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(raw.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.HTTPUpgradeHost = strings.ToLower(raw.HTTPUpgradeHost)
	}
	return nil
}

func applyParsedInboundXHTTP(p *ParsedClientInbound, raw RawClientInboundHints, nodeName string) error {
	if raw.XHTTPPath != "" {
		if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPPath = raw.XHTTPPath
	}
	if raw.XHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(raw.XHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPMode = mode
	}
	if raw.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPHost = strings.ToLower(raw.XHTTPHost)
	}
	if raw.XPaddingBytes != "" {
		if err := validateXMuxRangeValue("x_padding_bytes", raw.XPaddingBytes); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XPaddingBytes = raw.XPaddingBytes
	}
	if raw.XMux != nil {
		xmux, err := NormalizeXHTTPXMux(raw.XMux.ToSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.ClientXMux = xmux
	}
	if raw.XHTTPDownload != nil && raw.XHTTPDownload.Enabled {
		if p.Transport != ClientTransportXHTTP {
			return fmt.Errorf("xray: node %q client_inbound %q: xhttp_download requires transport %q", nodeName, p.Tag, ClientTransportXHTTP)
		}
		dl, err := parseXHTTPDownloadHints(raw.XHTTPDownload)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPDownload = dl
	}
	return nil
}

func ResolveNodeClientInbound(vn CompiledNode, tag string, td TransportDefaults) (ResolvedClientInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ResolvePrimaryClientInbound(vn, td)
	}
	for _, item := range vn.Hints.ClientInbounds {
		if item.Tag == trimmed {
			return resolveNamedClientInbound(vn, item, td)
		}
	}
	return ResolvedClientInbound{}, fmt.Errorf("xray: node %q has no client_inbound with tag %q", vn.Cfg.Name, trimmed)
}

func ResolvePrimaryClientInbound(vn CompiledNode, td TransportDefaults) (ResolvedClientInbound, error) {
	if vn.CoreType == CoreTypeXray && !vn.Hints.PrimaryInboundEnabled {
		return ResolvedClientInbound{}, fmt.Errorf("node %q primary client inbound is disabled (explicit client_inbound_tag required)", vn.Cfg.Name)
	}
	if vn.CoreType == CoreTypeSingbox && vn.Hints.SingboxExplicitInb {
		for _, item := range vn.Hints.ClientInbounds {
			if item.Enabled {
				res, err := resolveNamedClientInbound(vn, item, td)
				if err != nil {
					return ResolvedClientInbound{}, err
				}
				res.IsDefault = true
				return res, nil
			}
		}
		if len(vn.Hints.ClientInbounds) > 0 {
			res, err := resolveNamedClientInbound(vn, vn.Hints.ClientInbounds[0], td)
			if err != nil {
				return ResolvedClientInbound{}, err
			}
			res.IsDefault = true
			return res, nil
		}
	}
	shortIDs := []string{vn.Cfg.RealityShortID}
	if len(vn.Hints.ShortIDs) > 0 {
		shortIDs = append([]string(nil), vn.Hints.ShortIDs...)
	}
	proto := ""
	port := 0
	if vn.CoreType == CoreTypeSingbox {
		proto = ClientProtocolVLESS
		port = DefaultPublicPort
	}
	return ResolvedClientInbound{
		Tag:                 "",
		IsDefault:           true,
		Enabled:             true,
		Port:                port,
		Protocol:            proto,
		Transport:           vn.ClientTransport,
		SecurityMode:        vn.SecurityMode,
		BehindSNIMux:        EffectiveNodeSNIMux(vn),
		AcceptProxyProtocol: vn.Hints.Sockopt.AcceptProxyProtocol,
		RealityMode:         vn.Cfg.RealityMode,
		RealitySNI:          FirstNonEmpty(vn.Hints.RealitySNI, vn.Cfg.RealitySNI),
		RealityDest:         vn.Cfg.RealityDest,
		CoverTLSPort:        vn.Cfg.CoverTLSPort,
		ShortIDs:            shortIDs,
		Fingerprint:         FirstNonEmpty(vn.Fingerprint, td.FP, DefaultFingerprint),
		SpiderX:             FirstNonEmpty(vn.SpiderX, td.SpiderX, DefaultSpiderX),
		TLSCertFile:         vn.Hints.TLS.CertFile,
		TLSKeyFile:          vn.Hints.TLS.KeyFile,
		TLSSNI:              FirstNonEmpty(vn.Hints.TLS.SNI, strings.ToLower(strings.TrimSpace(vn.Cfg.PublicDomain))),
		TLSALPN:             append([]string(nil), vn.Hints.TLS.ALPN...),
		TLSRejectUnknownSNI: vn.Hints.TLS.RejectUnknownSNI,
		NoneListenAddr:      FirstNonEmpty(vn.Hints.TLS.NoneListenAddr, DefaultNoneListenAddr),
		CDNHost:             vn.Hints.TLS.CDNHost,
		CDNHostIsIP:         vn.Hints.TLS.CDNHostIsIP,
		CDNPort:             vn.Hints.TLS.CDNPort,
		XHTTPPath:           FirstNonEmpty(vn.Hints.Transport.XHTTPPath, td.XHTTPPath, DefaultXHTTPPath),
		XHTTPMode:           FirstNonEmpty(vn.Hints.Transport.XHTTPMode, td.XHTTPMode, DefaultXHTTPMode),
		XHTTPHost:           vn.Hints.Transport.XHTTPHost,
		XPaddingBytes:       FirstNonEmpty(vn.Hints.Transport.XPaddingBytes, td.XPadding, DefaultXPaddingBytes),
		ClientXMux:          CloneXHTTPXMux(vn.Hints.Transport.ClientXMux),
		XHTTPDownload:       vn.Hints.Transport.XHTTPDownload,
		WSPath:              FirstNonEmpty(vn.Hints.Transport.WSPath, DefaultWSPath),
		WSHost:              vn.Hints.Transport.WSHost,
		GRPCServiceName:     FirstNonEmpty(vn.Hints.Transport.GRPCServiceName, DefaultGRPCServiceName),
		HTTPUpgradePath:     FirstNonEmpty(vn.Hints.Transport.HTTPUpgradePath, DefaultHTTPUpgradePath),
		HTTPUpgradeHost:     vn.Hints.Transport.HTTPUpgradeHost,
	}, nil
}

func resolveClientInboundShortIDs(vn CompiledNode, item ParsedClientInbound) []string {
	if len(item.ShortIDs) > 0 {
		return item.ShortIDs
	}
	if len(vn.Hints.ShortIDs) > 0 {
		return append([]string(nil), vn.Hints.ShortIDs...)
	}
	if vn.Cfg.RealityShortID != "" {
		return []string{vn.Cfg.RealityShortID}
	}
	return nil
}

func resolveNamedClientInbound(vn CompiledNode, item ParsedClientInbound, td TransportDefaults) (ResolvedClientInbound, error) {
	shortIDs := resolveClientInboundShortIDs(vn, item)
	tlsCert, tlsKey, effSNI, err := resolveNamedInboundTLS(vn, item)
	if err != nil {
		return ResolvedClientInbound{}, err
	}
	realityMode := FirstNonEmpty(item.RealityMode, vn.Cfg.RealityMode, RealityModeSelfSteal)
	coverPort := item.CoverTLSPort
	if coverPort == 0 {
		coverPort = vn.Cfg.CoverTLSPort
	}
	realityDest := item.RealityDest
	if realityDest == "" && realityMode == RealityModeExternal {
		realityDest = vn.Cfg.RealityDest
	}

	return ResolvedClientInbound{
		Tag:                      item.Tag,
		Label:                    item.Label,
		IsDefault:                false,
		Enabled:                  item.Enabled,
		Port:                     item.Port,
		Protocol:                 item.Protocol,
		Listen:                   item.Listen,
		Transport:                item.Transport,
		SecurityMode:             item.SecurityMode,
		BehindSNIMux:             item.BehindSNIMux,
		AcceptProxyProtocol:      item.AcceptProxyProtocol,
		RealityMode:              realityMode,
		RealitySNI:               FirstNonEmpty(item.RealitySNI, vn.Hints.RealitySNI, vn.Cfg.RealitySNI),
		RealityDest:              realityDest,
		CoverTLSPort:             coverPort,
		ShortIDs:                 shortIDs,
		Fingerprint:              FirstNonEmpty(item.Fingerprint, vn.Fingerprint, td.FP, DefaultFingerprint),
		SpiderX:                  FirstNonEmpty(item.SpiderX, vn.SpiderX, td.SpiderX, DefaultSpiderX),
		TLSCertSource:            item.TLSCertSource,
		TLSACMEChallenge:         item.TLSACMEChallenge,
		TLSCertFile:              tlsCert,
		TLSKeyFile:               tlsKey,
		TLSSNI:                   effSNI,
		TLSALPN:                  append([]string(nil), item.TLSALPN...),
		TLSRejectUnknownSNI:      item.TLSRejectUnknownSNI,
		TLSInsecure:              item.TLSInsecure,
		NoneListenAddr:           FirstNonEmpty(item.NoneListenAddr, DefaultNoneListenAddr),
		CDNHost:                  item.CDNHost,
		CDNHostIsIP:              item.CDNHostIsIP,
		CDNPort:                  item.CDNPort,
		XHTTPPath:                FirstNonEmpty(item.XHTTPPath, td.XHTTPPath, DefaultXHTTPPath),
		XHTTPMode:                FirstNonEmpty(item.XHTTPMode, td.XHTTPMode, DefaultXHTTPMode),
		XHTTPHost:                item.XHTTPHost,
		XPaddingBytes:            FirstNonEmpty(item.XPaddingBytes, td.XPadding, DefaultXPaddingBytes),
		ClientXMux:               CloneXHTTPXMux(item.ClientXMux),
		XHTTPDownload:            item.XHTTPDownload,
		WSPath:                   FirstNonEmpty(item.WSPath, DefaultWSPath),
		WSHost:                   item.WSHost,
		GRPCServiceName:          FirstNonEmpty(item.GRPCServiceName, DefaultGRPCServiceName),
		HTTPUpgradePath:          FirstNonEmpty(item.HTTPUpgradePath, DefaultHTTPUpgradePath),
		HTTPUpgradeHost:          item.HTTPUpgradeHost,
		Masquerade:               CloneMasquerade(item.Masquerade),
		Obfs:                     item.Obfs,
		ObfsPassword:             item.ObfsPassword,
		PortHopping:              item.PortHopping,
		UpMbps:                   item.UpMbps,
		DownMbps:                 item.DownMbps,
		IgnoreClientBandwidth:    item.IgnoreClientBandwidth,
		CongestionControl:        item.CongestionControl,
		AuthTimeout:              item.AuthTimeout,
		ZeroRTTHandshake:         item.ZeroRTTHandshake,
		Heartbeat:                item.Heartbeat,
		PaddingScheme:            append([]string(nil), item.PaddingScheme...),
		IdleSessionCheckInterval: item.IdleSessionCheckInterval,
		IdleSessionTimeout:       item.IdleSessionTimeout,
		MinIdleSession:           item.MinIdleSession,
		FallbackServer:           item.FallbackServer,
		FallbackServerPort:       item.FallbackServerPort,
	}, nil
}

func ResolveInboundRealityDest(vn CompiledNode, inb ResolvedClientInbound, clusterIPs []netip.Addr) (string, error) {
	pseudo := vn.Cfg
	pseudo.RealityMode = inb.RealityMode
	pseudo.RealitySNI = inb.RealitySNI
	pseudo.RealityDest = inb.RealityDest
	pseudo.CoverTLSPort = inb.CoverTLSPort
	dest, err := ResolveRealityDest(pseudo, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := ValidateServerRealityParams(pseudo); err != nil {
		return "", err
	}
	return dest, nil
}

func CheckInboundCoverPortConflict(nodeName string, inb ResolvedClientInbound, port int, label string) error {
	if inb.SecurityMode != SecurityModeReality {
		return nil
	}
	if inb.RealityMode != "" && inb.RealityMode != RealityModeSelfSteal {
		return nil
	}
	if inb.CoverTLSPort == port {
		scope := "primary"
		if inb.Tag != "" {
			scope = fmt.Sprintf("client_inbound %q", inb.Tag)
		}
		return fmt.Errorf("xray: node %q %s cover_tls_port (%d) must not equal %s (%d)", nodeName, scope, inb.CoverTLSPort, label, port)
	}
	return nil
}

// NodeHasEnabledRealityInbound reports whether n's primary profile, any enabled named client inbound,
// or any enabled named transit inbound uses REALITY.
func NodeHasEnabledRealityInbound(n NodeConfig) bool {
	return NodeHasEnabledRealityInboundWithResolver(n, nil)
}

// NodeHasEnabledRealityInboundWithResolver is like NodeHasEnabledRealityInbound using an explicit CoreNodeParserResolver.
func NodeHasEnabledRealityInboundWithResolver(n NodeConfig, resolve CoreNodeParserResolver) bool {
	hints, err := ParseNodeCoreHintsWithResolver(n, resolve)
	if err != nil {
		return true
	}
	if hasEnabledRealityTransitInbound(hints.TransitInbounds) {
		return true
	}
	if hints.CoreType == CoreTypeSingbox && hints.SingboxExplicitInb {
		return hasEnabledRealityInboundList(hints.ClientInbounds, true)
	}
	if hints.PrimaryInboundEnabled && (hints.SecurityMode == "" || hints.SecurityMode == SecurityModeReality) {
		return true
	}
	return hasEnabledRealityInboundList(hints.ClientInbounds, false)
}

func hasEnabledRealityTransitInbound(inbounds []ParsedTransitInbound) bool {
	for _, tin := range inbounds {
		if tin.Enabled && (tin.SecurityMode == "" || tin.SecurityMode == SecurityModeReality) {
			return true
		}
	}
	return false
}

func hasEnabledRealityInboundList(inbounds []ParsedClientInbound, strict bool) bool {
	for _, inb := range inbounds {
		if !inb.Enabled {
			continue
		}
		if inb.SecurityMode == SecurityModeReality || (!strict && inb.SecurityMode == "") {
			return true
		}
	}
	return false
}

// CollectNodeExternalRealityDests returns all non-empty external reality_dest values across primary, client_inbounds, and transit_inbounds.
func CollectNodeExternalRealityDests(n NodeConfig) []string {
	return CollectNodeExternalRealityDestsWithResolver(n, nil)
}

// CollectNodeExternalRealityDestsWithResolver is like CollectNodeExternalRealityDests using an explicit CoreNodeParserResolver.
func CollectNodeExternalRealityDestsWithResolver(n NodeConfig, resolve CoreNodeParserResolver) []string {
	var out []string
	if strings.TrimSpace(n.RealityMode) == RealityModeExternal && strings.TrimSpace(n.RealityDest) != "" {
		out = append(out, strings.TrimSpace(n.RealityDest))
	}
	hints, err := ParseNodeCoreHintsWithResolver(n, resolve)
	if err != nil {
		return out
	}
	for _, inb := range hints.ClientInbounds {
		mode := strings.TrimSpace(inb.RealityMode)
		if mode == "" {
			mode = strings.TrimSpace(n.RealityMode)
		}
		dest := strings.TrimSpace(inb.RealityDest)
		if mode == RealityModeExternal && dest != "" {
			out = append(out, dest)
		}
	}
	for _, tin := range hints.TransitInbounds {
		mode := strings.TrimSpace(tin.RealityMode)
		if mode == "" {
			mode = strings.TrimSpace(n.RealityMode)
		}
		dest := strings.TrimSpace(tin.RealityDest)
		if mode == RealityModeExternal && dest != "" {
			out = append(out, dest)
		}
	}
	return out
}

// EffectiveChainL4TargetPort returns the terminating node listen port for an L4 (HAProxy -> terminating core) chain edge.
func EffectiveChainL4TargetPort(termNode NodeConfig, chain ChainConfig) (int, error) {
	return EffectiveChainL4TargetPortWithResolver(termNode, chain, nil)
}

// EffectiveChainL4TargetPortWithResolver is like EffectiveChainL4TargetPort using an explicit CoreNodeParserResolver.
func EffectiveChainL4TargetPortWithResolver(termNode NodeConfig, chain ChainConfig, resolve CoreNodeParserResolver) (int, error) {
	tag := strings.TrimSpace(chain.ClientInboundTag)
	hints, err := ParseNodeCoreHintsWithResolver(termNode, resolve)
	if err != nil {
		return 0, err
	}
	if tag == "" {
		if hints.CoreType == CoreTypeSingbox && hints.SingboxExplicitInb {
			for _, inb := range hints.ClientInbounds {
				if inb.Enabled {
					return inb.Port, nil
				}
			}
			if len(hints.ClientInbounds) > 0 {
				return hints.ClientInbounds[0].Port, nil
			}
		}
		return ResolveXrayTargetPort(termNode, chain.EntryPort), nil
	}
	for _, inb := range hints.ClientInbounds {
		if inb.Tag == tag {
			return inb.Port, nil
		}
	}
	return 0, fmt.Errorf("xray: node %q has no client_inbound with tag %q", termNode.Name, tag)
}

func resolveNamedInboundTLS(vn CompiledNode, item ParsedClientInbound) (tlsCert, tlsKey, effSNI string, err error) {
	effCertSrc := EffectiveInboundTLSCertSource(item.TLSCertSource, item.TLSCertFile, item.TLSKeyFile, vn.Hints.TLS.CertSource)
	effSNI = FirstNonEmpty(item.TLSSNI, strings.ToLower(strings.TrimSpace(vn.Cfg.PublicDomain)))
	if item.SecurityMode != SecurityModeTLS {
		return FirstNonEmpty(item.TLSCertFile, vn.Hints.TLS.CertFile), FirstNonEmpty(item.TLSKeyFile, vn.Hints.TLS.KeyFile), effSNI, nil
	}
	if effCertSrc == TLSCertSourceManagedACME {
		tlsCert, tlsKey, effSNI, err = ResolveManagedTLSCertPaths(vn.Cfg.TLSCertsDir, item.TLSSNI, vn.Cfg.PublicDomain)
		if err != nil {
			return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
		}
		return tlsCert, tlsKey, effSNI, nil
	}
	tlsCert = item.TLSCertFile
	tlsKey = item.TLSKeyFile
	if vn.Hints.TLS.CertSource != TLSCertSourceManagedACME {
		tlsCert = FirstNonEmpty(tlsCert, vn.Hints.TLS.CertFile)
		tlsKey = FirstNonEmpty(tlsKey, vn.Hints.TLS.KeyFile)
	}
	if err := ValidateLocalFilePath(tlsCert, "tls_cert_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
	}
	if err := ValidateLocalFilePath(tlsKey, "tls_key_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
	}
	return tlsCert, tlsKey, effSNI, nil
}
