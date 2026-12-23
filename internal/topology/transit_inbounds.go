package topology

import (
	"fmt"
	"net/netip"
	"strings"
)

// NamedTransitInboundWireTagPrefix returns the collision-free wire inbound tag prefix
// for a named transit inbound slug.
func NamedTransitInboundWireTagPrefix(tag string) string {
	return "transit-" + tag
}

// ValidateTransitInboundTag strictly validates a named transit inbound tag slug.
// Empty string is rejected here; callers handling optional hop tags check empty separately.
func ValidateTransitInboundTag(raw string) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" {
		return "", fmt.Errorf("xray: transit inbound tag is required")
	}
	if len(tag) > 32 {
		return "", fmt.Errorf("xray: transit inbound tag %q must be at most 32 characters", tag)
	}
	if err := validateTransitInboundTagCharset(tag); err != nil {
		return "", err
	}
	if isReservedTransitInboundTag(tag) {
		return "", fmt.Errorf("xray: transit inbound tag %q is reserved", tag)
	}
	return tag, nil
}

func validateTransitInboundTagCharset(tag string) error {
	for i := 0; i < len(tag); i++ {
		ch := tag[i]
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if !isLower && !isDigit && ch != '_' && ch != '-' {
			return fmt.Errorf("xray: transit inbound tag %q must contain only lowercase letters, digits, '-' or '_'", tag)
		}
		if i == 0 && !isLower && !isDigit {
			return fmt.Errorf("xray: transit inbound tag %q must start with a lowercase letter or digit", tag)
		}
		if ch == '-' && (i == len(tag)-1 || tag[i+1] == '-') {
			return fmt.Errorf("xray: transit inbound tag %q must not end with '-' or contain '--'", tag)
		}
	}
	return nil
}

func isReservedTransitInboundTag(tag string) bool {
	if isReservedClientInboundTag(tag) {
		return true
	}
	switch tag {
	case "v4", "v6", "wg", "wg-tcp":
		return true
	}
	for _, sfx := range []string{"-v4", "-v6", "-wg", "-wg-tcp"} {
		if strings.HasSuffix(tag, sfx) {
			return true
		}
	}
	return false
}

type RawTransitInboundHints struct {
	Tag               string        `json:"tag"`
	Label             string        `json:"label"`
	Enabled           *bool         `json:"enabled"`
	Port              int           `json:"port"`
	Transport         string        `json:"transport"`
	SecurityMode      string        `json:"security_mode"`
	RealityMode       string        `json:"reality_mode"`
	RealitySNI        string        `json:"reality_sni"`
	RealityDest       string        `json:"reality_dest"`
	CoverTLSPort      int           `json:"cover_tls_port"`
	ShortIDs          []string      `json:"short_ids"`
	ClientFingerprint string        `json:"client_fingerprint"`
	SpiderX           string        `json:"spider_x"`
	TLSCertSource     string        `json:"tls_cert_source"`
	TLSACMEChallenge  string        `json:"tls_acme_challenge"`
	TLSCertFile       string        `json:"tls_cert_file"`
	TLSKeyFile        string        `json:"tls_key_file"`
	TLSSNI            string        `json:"tls_sni"`
	TLSALPN           []string      `json:"tls_alpn"`
	NoneListenAddr    string        `json:"none_listen_addr"`
	CDNHost           string        `json:"cdn_host"`
	CDNPort           int           `json:"cdn_port"`
	XHTTPPath         string        `json:"xhttp_path"`
	XHTTPMode         string        `json:"xhttp_mode"`
	XHTTPHost         string        `json:"xhttp_host"`
	XMux              *RawXMuxHints `json:"xmux"`
	WSPath            string        `json:"ws_path"`
	WSHost            string        `json:"ws_host"`
	GRPCServiceName   string        `json:"grpc_service_name"`
	HTTPUpgradePath   string        `json:"httpupgrade_path"`
	HTTPUpgradeHost   string        `json:"httpupgrade_host"`
}

type ParsedTransitInbound struct {
	Tag                      string
	Label                    string
	Enabled                  bool
	Protocol                 string
	Port                     int
	Transport                string
	SecurityMode             string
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
	NoneListenAddr           string
	CDNHost                  string
	CDNHostIsIP              bool
	CDNPort                  int
	XHTTPPath                string
	XHTTPMode                string
	XHTTPHost                string
	TransitXMux              *XHTTPXMuxSettings
	WSPath                   string
	WSHost                   string
	GRPCServiceName          string
	HTTPUpgradePath          string
	HTTPUpgradeHost          string
	PaddingScheme            []string
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	FallbackServer           string
	FallbackServerPort       int
	Obfs                     string
	ObfsPassword             string
	UpMbps                   int
	DownMbps                 int
}

type ResolvedTransitInbound struct {
	Tag                      string
	Label                    string
	IsDefault                bool
	Enabled                  bool
	Protocol                 string
	Port                     int
	Transport                string
	SecurityMode             string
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
	NoneListenAddr           string
	CDNHost                  string
	CDNHostIsIP              bool
	CDNPort                  int
	XHTTPPath                string
	XHTTPMode                string
	XHTTPHost                string
	TransitXMux              *XHTTPXMuxSettings
	WSPath                   string
	WSHost                   string
	GRPCServiceName          string
	HTTPUpgradePath          string
	HTTPUpgradeHost          string
	PaddingScheme            []string
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	FallbackServer           string
	FallbackServerPort       int
	Obfs                     string
	ObfsPassword             string
	UpMbps                   int
	DownMbps                 int
}

// ParseRawTransitInbounds parses and validates raw transit inbound hint objects for nodeName.
func ParseRawTransitInbounds(raw []RawTransitInboundHints, nodeName string) ([]ParsedTransitInbound, error) {
	return parseRawTransitInbounds(raw, nodeName)
}

func parseRawTransitInbounds(raw []RawTransitInboundHints, nodeName string) ([]ParsedTransitInbound, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > MaxTransitInboundsPerNode {
		return nil, fmt.Errorf("xray: node %q defines %d transit_inbounds (max %d)", nodeName, len(raw), MaxTransitInboundsPerNode)
	}
	seenTags := make(map[string]struct{}, len(raw))
	seenPorts := make(map[int]string, len(raw))
	out := make([]ParsedTransitInbound, 0, len(raw))
	for i, item := range raw {
		parsed, err := parseSingleTransitInbound(item, nodeName, i)
		if err != nil {
			return nil, err
		}
		if _, dup := seenTags[parsed.Tag]; dup {
			return nil, fmt.Errorf("xray: node %q has duplicate transit_inbound tag %q", nodeName, parsed.Tag)
		}
		seenTags[parsed.Tag] = struct{}{}
		if prevTag, dupPort := seenPorts[parsed.Port]; dupPort {
			return nil, fmt.Errorf("xray: node %q transit_inbounds %q and %q share port %d", nodeName, prevTag, parsed.Tag, parsed.Port)
		}
		seenPorts[parsed.Port] = parsed.Tag
		out = append(out, parsed)
	}
	return out, nil
}

func parseSingleTransitInbound(raw RawTransitInboundHints, nodeName string, idx int) (ParsedTransitInbound, error) {
	tag, err := ValidateTransitInboundTag(raw.Tag)
	if err != nil {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbounds[%d]: %w", nodeName, idx, err)
	}
	if raw.Port < 1 || raw.Port > 65535 {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q has invalid port %d", nodeName, tag, raw.Port)
	}
	if raw.Port == DefaultAPIPort {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q port %d collides with api_port (%d)", nodeName, tag, raw.Port, DefaultAPIPort)
	}
	transport, err := NormalizeCoreTransitTransport(raw.Transport)
	if err != nil {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, tag, err)
	}
	secMode, err := NormalizeSecurityMode(raw.SecurityMode)
	if err != nil {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, tag, err)
	}
	if secMode == SecurityModeNone && transport == TransitTransportVision {
		return ParsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: transport %q is incompatible with security_mode %q", nodeName, tag, TransitTransportVision, SecurityModeNone)
	}

	p := ParsedTransitInbound{
		Tag:          tag,
		Label:        strings.TrimSpace(raw.Label),
		Enabled:      raw.Enabled == nil || *raw.Enabled,
		Port:         raw.Port,
		Transport:    transport,
		SecurityMode: secMode,
	}
	if err := applyParsedTransitSecurity(&p, raw, nodeName); err != nil {
		return ParsedTransitInbound{}, err
	}
	if err := applyParsedTransitTransport(&p, raw, nodeName); err != nil {
		return ParsedTransitInbound{}, err
	}
	return p, nil
}

func applyParsedTransitSecurity(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitReality(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedTransitTLSAndNone(p, raw, nodeName); err != nil {
		return err
	}
	if raw.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(raw.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.CDNHost = addr
		p.CDNHostIsIP = isIP
	}
	if err := ValidateExplicitPort(raw.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
	}
	p.CDNPort = raw.CDNPort
	return nil
}

func applyParsedTransitReality(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if raw.RealityMode != "" && raw.RealityMode != RealityModeSelfSteal && raw.RealityMode != RealityModeExternal {
		return fmt.Errorf("xray: node %q transit_inbound %q: invalid reality_mode %q", nodeName, p.Tag, raw.RealityMode)
	}
	p.RealityMode = raw.RealityMode
	if raw.RealitySNI != "" {
		if err := ValidateSNI(raw.RealitySNI); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.RealitySNI = strings.TrimSpace(raw.RealitySNI)
	}
	p.RealityDest = strings.TrimSpace(raw.RealityDest)
	if raw.CoverTLSPort < 0 || raw.CoverTLSPort > 65535 {
		return fmt.Errorf("xray: node %q transit_inbound %q: invalid cover_tls_port %d", nodeName, p.Tag, raw.CoverTLSPort)
	}
	p.CoverTLSPort = raw.CoverTLSPort
	return applyParsedTransitRealityClientOpts(p, raw, nodeName)
}

func applyParsedTransitRealityClientOpts(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if raw.ShortIDs != nil {
		if len(raw.ShortIDs) == 0 {
			return fmt.Errorf("xray: node %q transit_inbound %q: short_ids must not be empty when specified", nodeName, p.Tag)
		}
		for _, sid := range raw.ShortIDs {
			if err := ValidateShortID(sid); err != nil {
				return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
			}
		}
		p.ShortIDs = append([]string(nil), raw.ShortIDs...)
	}
	if raw.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(raw.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.Fingerprint = fp
	}
	if raw.SpiderX != "" {
		spx, err := NormalizeSpiderX(raw.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.SpiderX = spx
	}
	return nil
}

func applyParsedTransitTLSAndNone(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitTLSSource(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedTransitTLSCertPaths(p, raw, nodeName); err != nil {
		return err
	}
	if raw.NoneListenAddr != "" && p.SecurityMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q transit_inbound %q: none_listen_addr is only allowed with security_mode %q", nodeName, p.Tag, SecurityModeNone)
	}
	if raw.NoneListenAddr != "" || p.SecurityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(raw.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.NoneListenAddr = listen
	}
	return nil
}

func applyParsedTransitTLSSource(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if raw.TLSSNI != "" {
		if err := ValidateTLSSNI(raw.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSSNI = strings.ToLower(strings.TrimSpace(raw.TLSSNI))
	}
	if raw.TLSCertSource != "" {
		certSrc, err := NormalizeTLSCertSource(raw.TLSCertSource)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSCertSource = certSrc
	}
	if raw.TLSACMEChallenge != "" {
		ch, err := NormalizeTLSACMEChallenge(raw.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSACMEChallenge = ch
	}
	return nil
}

func applyParsedTransitTLSCertPaths(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if raw.TLSCertFile != "" {
		if err := ValidateLocalFilePath(raw.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSCertFile = strings.TrimSpace(raw.TLSCertFile)
	}
	if raw.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(raw.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSKeyFile = strings.TrimSpace(raw.TLSKeyFile)
	}
	if len(raw.TLSALPN) > 0 {
		alpn, err := NormalizeTLSALPN(raw.TLSALPN)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TLSALPN = alpn
	}
	return nil
}

func applyParsedTransitTransport(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitXHTTP(p, raw, nodeName); err != nil {
		return err
	}
	if raw.WSPath != "" {
		if err := ValidateXHTTPPath(raw.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.WSPath = raw.WSPath
	}
	if raw.WSHost != "" {
		if err := ValidateHTTPHostHeader(raw.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.WSHost = strings.ToLower(raw.WSHost)
	}
	if raw.GRPCServiceName != "" {
		svc := strings.TrimSpace(raw.GRPCServiceName)
		if ContainsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: node %q transit_inbound %q: invalid grpc_service_name %q", nodeName, p.Tag, raw.GRPCServiceName)
		}
		p.GRPCServiceName = svc
	}
	if raw.HTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(raw.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.HTTPUpgradePath = raw.HTTPUpgradePath
	}
	if raw.HTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(raw.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.HTTPUpgradeHost = strings.ToLower(raw.HTTPUpgradeHost)
	}
	return nil
}

func applyParsedTransitXHTTP(p *ParsedTransitInbound, raw RawTransitInboundHints, nodeName string) error {
	if raw.XHTTPPath != "" {
		if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPPath = raw.XHTTPPath
	}
	if raw.XHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(raw.XHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPMode = mode
	}
	if raw.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.XHTTPHost = strings.ToLower(raw.XHTTPHost)
	}
	if raw.XMux != nil {
		xmux, err := NormalizeXHTTPXMux(raw.XMux.ToSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.Tag, err)
		}
		p.TransitXMux = xmux
	}
	return nil
}

// CompatibleSingboxToXrayTransitPriority returns the deterministic auto-selection
// priority for a sing-box -> Xray transit transport (grpc -> ws -> vision).
func CompatibleSingboxToXrayTransitPriority(transport string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case TransitTransportGRPC:
		return 0, true
	case TransitTransportWS:
		return 1, true
	case TransitTransportVision:
		return 2, true
	default:
		return 0, false
	}
}

// CompatibleSingboxToXrayTransitInboundPriority checks both protocol and transport
// compatibility for sing-box -> Xray transit edges (rejecting non-VLESS protocols such as anytls).
func CompatibleSingboxToXrayTransitInboundPriority(protocol, transport string) (int, bool) {
	p := strings.ToLower(strings.TrimSpace(protocol))
	if p != "" && p != ClientProtocolVLESS {
		return 0, false
	}
	return CompatibleSingboxToXrayTransitPriority(transport)
}

func ResolveNodeTransitInbound(vn CompiledNode, tag string, td TransportDefaults) (ResolvedTransitInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ResolvePrimaryTransitInbound(vn, td)
	}
	for _, item := range vn.Hints.TransitInbounds {
		if item.Tag == trimmed {
			return resolveNamedTransitInbound(vn, item, td)
		}
	}
	return ResolvedTransitInbound{}, fmt.Errorf("xray: node %q has no transit_inbound with tag %q", vn.Cfg.Name, trimmed)
}

func resolveEffectiveNodeTransitInbound(
	prevCoreType string,
	vn CompiledNode,
	transitFamily, tag string,
	td TransportDefaults,
) (ResolvedTransitInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed != "" {
		return ResolveNodeTransitInbound(vn, trimmed, td)
	}
	primary, err := ResolvePrimaryTransitInbound(vn, td)
	if err != nil {
		return ResolvedTransitInbound{}, err
	}
	if prevCoreType != CoreTypeSingbox || vn.CoreType != CoreTypeXray || transitFamily == TransitFamilyWG0 {
		return primary, nil
	}
	if _, ok := CompatibleSingboxToXrayTransitInboundPriority(primary.Protocol, primary.Transport); ok && primary.Enabled {
		return primary, nil
	}
	if bestIdx := pickBestCompatibleParsedTransitInbound(vn.Hints.TransitInbounds); bestIdx >= 0 {
		return resolveNamedTransitInbound(vn, vn.Hints.TransitInbounds[bestIdx], td)
	}
	return primary, nil
}

func pickBestCompatibleParsedTransitInbound(items []ParsedTransitInbound) int {
	bestIdx := -1
	bestPrio := 0
	for i, item := range items {
		if !item.Enabled {
			continue
		}
		prio, ok := CompatibleSingboxToXrayTransitInboundPriority(item.Protocol, item.Transport)
		if !ok {
			continue
		}
		if bestIdx == -1 || prio < bestPrio || (prio == bestPrio && item.Tag < items[bestIdx].Tag) {
			bestIdx = i
			bestPrio = prio
		}
	}
	return bestIdx
}

func ResolvePrimaryTransitInbound(vn CompiledNode, td TransportDefaults) (ResolvedTransitInbound, error) {
	port, err := EffectiveNodeTransitPort(vn)
	if err != nil {
		return ResolvedTransitInbound{}, err
	}
	var shortIDs []string
	if vn.Cfg.RealityShortID != "" {
		shortIDs = []string{vn.Cfg.RealityShortID}
	}
	return ResolvedTransitInbound{
		Tag:              "",
		IsDefault:        true,
		Enabled:          true,
		Protocol:         ClientProtocolVLESS,
		Port:             port,
		Transport:        vn.TransitTransport,
		SecurityMode:     FirstNonEmpty(vn.TransitSecurityMode, SecurityModeReality),
		RealityMode:      vn.Cfg.RealityMode,
		RealitySNI:       vn.Cfg.RealitySNI,
		RealityDest:      vn.Cfg.RealityDest,
		CoverTLSPort:     vn.Cfg.CoverTLSPort,
		ShortIDs:         shortIDs,
		Fingerprint:      vn.Fingerprint,
		SpiderX:          vn.SpiderX,
		TLSCertSource:    vn.Hints.Transit.TLS.CertSource,
		TLSACMEChallenge: vn.Hints.Transit.TLS.ACMEChallenge,
		TLSCertFile:      vn.Hints.Transit.TLS.CertFile,
		TLSKeyFile:       vn.Hints.Transit.TLS.KeyFile,
		TLSSNI:           FirstNonEmpty(vn.Hints.Transit.TLS.SNI, strings.ToLower(strings.TrimSpace(vn.Cfg.PublicDomain))),
		TLSALPN:          append([]string(nil), vn.Hints.Transit.TLS.ALPN...),
		NoneListenAddr:   FirstNonEmpty(vn.Hints.Transit.TLS.NoneListenAddr, DefaultNoneListenAddr),
		CDNHost:          vn.Hints.Transit.TLS.CDNHost,
		CDNHostIsIP:      vn.Hints.Transit.TLS.CDNHostIsIP,
		CDNPort:          vn.Hints.Transit.TLS.CDNPort,
		XHTTPPath:        FirstNonEmpty(vn.Hints.Transit.XHTTPPath, td.XHTTPPath),
		XHTTPMode:        FirstNonEmpty(vn.Hints.Transit.XHTTPMode, td.XHTTPMode),
		XHTTPHost:        vn.Hints.Transit.XHTTPHost,
		TransitXMux:      CloneXHTTPXMux(vn.TransitXMux),
		WSPath:           vn.Hints.Transit.WSPath,
		WSHost:           vn.Hints.Transit.WSHost,
		GRPCServiceName:  vn.Hints.Transit.GRPCServiceName,
		HTTPUpgradePath:  vn.Hints.Transit.HTTPUpgradePath,
		HTTPUpgradeHost:  vn.Hints.Transit.HTTPUpgradeHost,
	}, nil
}

func resolveNamedTransitInbound(vn CompiledNode, item ParsedTransitInbound, td TransportDefaults) (ResolvedTransitInbound, error) {
	shortIDs := resolveTransitInboundShortIDs(vn, item)
	tlsCert, tlsKey, effSNI, err := resolveNamedTransitInboundTLS(vn, item)
	if err != nil {
		return ResolvedTransitInbound{}, err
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
	return ResolvedTransitInbound{
		Tag:                      item.Tag,
		Label:                    item.Label,
		IsDefault:                false,
		Enabled:                  item.Enabled,
		Protocol:                 FirstNonEmpty(item.Protocol, ClientProtocolVLESS),
		Port:                     item.Port,
		Transport:                item.Transport,
		SecurityMode:             item.SecurityMode,
		RealityMode:              realityMode,
		RealitySNI:               FirstNonEmpty(item.RealitySNI, vn.Cfg.RealitySNI),
		RealityDest:              realityDest,
		CoverTLSPort:             coverPort,
		ShortIDs:                 shortIDs,
		Fingerprint:              item.Fingerprint,
		SpiderX:                  item.SpiderX,
		TLSCertSource:            item.TLSCertSource,
		TLSACMEChallenge:         item.TLSACMEChallenge,
		TLSCertFile:              tlsCert,
		TLSKeyFile:               tlsKey,
		TLSSNI:                   effSNI,
		TLSALPN:                  append([]string(nil), item.TLSALPN...),
		NoneListenAddr:           FirstNonEmpty(item.NoneListenAddr, DefaultNoneListenAddr),
		CDNHost:                  item.CDNHost,
		CDNHostIsIP:              item.CDNHostIsIP,
		CDNPort:                  item.CDNPort,
		XHTTPPath:                FirstNonEmpty(item.XHTTPPath, td.XHTTPPath),
		XHTTPMode:                FirstNonEmpty(item.XHTTPMode, td.XHTTPMode),
		XHTTPHost:                item.XHTTPHost,
		TransitXMux:              CloneXHTTPXMux(item.TransitXMux),
		WSPath:                   item.WSPath,
		WSHost:                   item.WSHost,
		GRPCServiceName:          item.GRPCServiceName,
		HTTPUpgradePath:          item.HTTPUpgradePath,
		HTTPUpgradeHost:          item.HTTPUpgradeHost,
		PaddingScheme:            append([]string(nil), item.PaddingScheme...),
		IdleSessionCheckInterval: item.IdleSessionCheckInterval,
		IdleSessionTimeout:       item.IdleSessionTimeout,
		MinIdleSession:           item.MinIdleSession,
		FallbackServer:           item.FallbackServer,
		FallbackServerPort:       item.FallbackServerPort,
		Obfs:                     item.Obfs,
		ObfsPassword:             item.ObfsPassword,
		UpMbps:                   item.UpMbps,
		DownMbps:                 item.DownMbps,
	}, nil
}

func resolveTransitInboundShortIDs(vn CompiledNode, item ParsedTransitInbound) []string {
	if len(item.ShortIDs) > 0 {
		return append([]string(nil), item.ShortIDs...)
	}
	if len(vn.Hints.ShortIDs) > 0 {
		return append([]string(nil), vn.Hints.ShortIDs...)
	}
	if vn.Cfg.RealityShortID != "" {
		return []string{vn.Cfg.RealityShortID}
	}
	return nil
}

func resolveNamedTransitInboundTLS(vn CompiledNode, item ParsedTransitInbound) (tlsCert, tlsKey, effSNI string, err error) {
	effCertSrc := EffectiveInboundTLSCertSource(item.TLSCertSource, item.TLSCertFile, item.TLSKeyFile, vn.Hints.Transit.TLS.CertSource)
	effSNI = FirstNonEmpty(item.TLSSNI, strings.ToLower(strings.TrimSpace(vn.Cfg.PublicDomain)))
	if item.SecurityMode != SecurityModeTLS {
		return FirstNonEmpty(item.TLSCertFile, vn.Hints.Transit.TLS.CertFile), FirstNonEmpty(item.TLSKeyFile, vn.Hints.Transit.TLS.KeyFile), effSNI, nil
	}
	if effCertSrc == TLSCertSourceManagedACME {
		tlsCert, tlsKey, effSNI, err = ResolveManagedTLSCertPaths(vn.Cfg.TLSCertsDir, item.TLSSNI, vn.Cfg.PublicDomain)
		if err != nil {
			return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
		}
		return tlsCert, tlsKey, effSNI, nil
	}
	tlsCert = item.TLSCertFile
	tlsKey = item.TLSKeyFile
	if vn.Hints.Transit.TLS.CertSource != TLSCertSourceManagedACME {
		tlsCert = FirstNonEmpty(tlsCert, vn.Hints.Transit.TLS.CertFile)
		tlsKey = FirstNonEmpty(tlsKey, vn.Hints.Transit.TLS.KeyFile)
	}
	if err := ValidateLocalFilePath(tlsCert, "tls_cert_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
	}
	if err := ValidateLocalFilePath(tlsKey, "tls_key_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.Cfg.Name, item.Tag, err)
	}
	return tlsCert, tlsKey, effSNI, nil
}

func ResolveTransitInboundRealityDest(vn CompiledNode, tin ResolvedTransitInbound, clusterIPs []netip.Addr) (string, error) {
	pseudo := vn.Cfg
	pseudo.RealityMode = tin.RealityMode
	pseudo.RealitySNI = tin.RealitySNI
	pseudo.RealityDest = tin.RealityDest
	pseudo.CoverTLSPort = tin.CoverTLSPort
	dest, err := ResolveRealityDest(pseudo, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := ValidateServerRealityParams(pseudo); err != nil {
		return "", err
	}
	return dest, nil
}

func CheckTransitInboundCoverPortConflict(nodeName string, tin ResolvedTransitInbound, port int, label string) error {
	if tin.SecurityMode != SecurityModeReality {
		return nil
	}
	if tin.RealityMode != "" && tin.RealityMode != RealityModeSelfSteal {
		return nil
	}
	if tin.CoverTLSPort == port {
		scope := "primary transit"
		if tin.Tag != "" {
			scope = fmt.Sprintf("transit_inbound %q", tin.Tag)
		}
		return fmt.Errorf("xray: node %q %s cover_tls_port (%d) must not equal %s (%d)", nodeName, scope, tin.CoverTLSPort, label, port)
	}
	return nil
}

func FirstTransitShortID(shortIDs []string, fallback string) string {
	if len(shortIDs) > 0 && shortIDs[0] != "" {
		return shortIDs[0]
	}
	return fallback
}
