package xray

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

type rawTransitInboundHints struct {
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
	XMux              *rawXMuxHints `json:"xmux"`
	WSPath            string        `json:"ws_path"`
	WSHost            string        `json:"ws_host"`
	GRPCServiceName   string        `json:"grpc_service_name"`
	HTTPUpgradePath   string        `json:"httpupgrade_path"`
	HTTPUpgradeHost   string        `json:"httpupgrade_host"`
}

type parsedTransitInbound struct {
	tag                      string
	label                    string
	enabled                  bool
	protocol                 string
	port                     int
	transport                string
	securityMode             string
	realityMode              string
	realitySNI               string
	realityDest              string
	coverTLSPort             int
	shortIDs                 []string
	fingerprint              string
	spiderX                  string
	tlsCertSource            string
	tlsACMEChallenge         string
	tlsCertFile              string
	tlsKeyFile               string
	tlsSNI                   string
	tlsALPN                  []string
	noneListenAddr           string
	cdnHost                  string
	cdnHostIsIP              bool
	cdnPort                  int
	xhttpPath                string
	xhttpMode                string
	xhttpHost                string
	transitXMux              *XHTTPXMuxSettings
	wsPath                   string
	wsHost                   string
	grpcServiceName          string
	httpUpgradePath          string
	httpUpgradeHost          string
	paddingScheme            []string
	idleSessionCheckInterval string
	idleSessionTimeout       string
	minIdleSession           int
}

type resolvedTransitInbound struct {
	tag                      string
	label                    string
	isDefault                bool
	enabled                  bool
	protocol                 string
	port                     int
	transport                string
	securityMode             string
	realityMode              string
	realitySNI               string
	realityDest              string
	coverTLSPort             int
	shortIDs                 []string
	fingerprint              string
	spiderX                  string
	tlsCertSource            string
	tlsACMEChallenge         string
	tlsCertFile              string
	tlsKeyFile               string
	tlsSNI                   string
	tlsALPN                  []string
	noneListenAddr           string
	cdnHost                  string
	cdnHostIsIP              bool
	cdnPort                  int
	xhttpPath                string
	xhttpMode                string
	xhttpHost                string
	transitXMux              *XHTTPXMuxSettings
	wsPath                   string
	wsHost                   string
	grpcServiceName          string
	httpUpgradePath          string
	httpUpgradeHost          string
	paddingScheme            []string
	idleSessionCheckInterval string
	idleSessionTimeout       string
	minIdleSession           int
}

func parseRawTransitInbounds(raw []rawTransitInboundHints, nodeName string) ([]parsedTransitInbound, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > MaxTransitInboundsPerNode {
		return nil, fmt.Errorf("xray: node %q defines %d transit_inbounds (max %d)", nodeName, len(raw), MaxTransitInboundsPerNode)
	}
	seenTags := make(map[string]struct{}, len(raw))
	seenPorts := make(map[int]string, len(raw))
	out := make([]parsedTransitInbound, 0, len(raw))
	for i, item := range raw {
		parsed, err := parseSingleTransitInbound(item, nodeName, i)
		if err != nil {
			return nil, err
		}
		if _, dup := seenTags[parsed.tag]; dup {
			return nil, fmt.Errorf("xray: node %q has duplicate transit_inbound tag %q", nodeName, parsed.tag)
		}
		seenTags[parsed.tag] = struct{}{}
		if prevTag, dupPort := seenPorts[parsed.port]; dupPort {
			return nil, fmt.Errorf("xray: node %q transit_inbounds %q and %q share port %d", nodeName, prevTag, parsed.tag, parsed.port)
		}
		seenPorts[parsed.port] = parsed.tag
		out = append(out, parsed)
	}
	return out, nil
}

func parseSingleTransitInbound(raw rawTransitInboundHints, nodeName string, idx int) (parsedTransitInbound, error) {
	tag, err := ValidateTransitInboundTag(raw.Tag)
	if err != nil {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbounds[%d]: %w", nodeName, idx, err)
	}
	if raw.Port < 1 || raw.Port > 65535 {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q has invalid port %d", nodeName, tag, raw.Port)
	}
	if raw.Port == DefaultAPIPort {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q port %d collides with api_port (%d)", nodeName, tag, raw.Port, DefaultAPIPort)
	}
	transport, err := NormalizeCoreTransitTransport(raw.Transport)
	if err != nil {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, tag, err)
	}
	secMode, err := NormalizeSecurityMode(raw.SecurityMode)
	if err != nil {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, tag, err)
	}
	if secMode == SecurityModeNone && transport == TransitTransportVision {
		return parsedTransitInbound{}, fmt.Errorf("xray: node %q transit_inbound %q: transport %q is incompatible with security_mode %q", nodeName, tag, TransitTransportVision, SecurityModeNone)
	}

	p := parsedTransitInbound{
		tag:          tag,
		label:        strings.TrimSpace(raw.Label),
		enabled:      raw.Enabled == nil || *raw.Enabled,
		port:         raw.Port,
		transport:    transport,
		securityMode: secMode,
	}
	if err := applyParsedTransitSecurity(&p, raw, nodeName); err != nil {
		return parsedTransitInbound{}, err
	}
	if err := applyParsedTransitTransport(&p, raw, nodeName); err != nil {
		return parsedTransitInbound{}, err
	}
	return p, nil
}

func applyParsedTransitSecurity(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitReality(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedTransitTLSAndNone(p, raw, nodeName); err != nil {
		return err
	}
	if raw.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(raw.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.cdnHost = addr
		p.cdnHostIsIP = isIP
	}
	if err := ValidateExplicitPort(raw.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
	}
	p.cdnPort = raw.CDNPort
	return nil
}

func applyParsedTransitReality(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if raw.RealityMode != "" && raw.RealityMode != RealityModeSelfSteal && raw.RealityMode != RealityModeExternal {
		return fmt.Errorf("xray: node %q transit_inbound %q: invalid reality_mode %q", nodeName, p.tag, raw.RealityMode)
	}
	p.realityMode = raw.RealityMode
	if raw.RealitySNI != "" {
		if err := ValidateSNI(raw.RealitySNI); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.realitySNI = strings.TrimSpace(raw.RealitySNI)
	}
	p.realityDest = strings.TrimSpace(raw.RealityDest)
	if raw.CoverTLSPort < 0 || raw.CoverTLSPort > 65535 {
		return fmt.Errorf("xray: node %q transit_inbound %q: invalid cover_tls_port %d", nodeName, p.tag, raw.CoverTLSPort)
	}
	p.coverTLSPort = raw.CoverTLSPort
	return applyParsedTransitRealityClientOpts(p, raw, nodeName)
}

func applyParsedTransitRealityClientOpts(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if raw.ShortIDs != nil {
		if len(raw.ShortIDs) == 0 {
			return fmt.Errorf("xray: node %q transit_inbound %q: short_ids must not be empty when specified", nodeName, p.tag)
		}
		for _, sid := range raw.ShortIDs {
			if err := validateShortID(sid); err != nil {
				return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
			}
		}
		p.shortIDs = append([]string(nil), raw.ShortIDs...)
	}
	if raw.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(raw.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.fingerprint = fp
	}
	if raw.SpiderX != "" {
		spx, err := NormalizeSpiderX(raw.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.spiderX = spx
	}
	return nil
}

func applyParsedTransitTLSAndNone(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitTLSSource(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedTransitTLSCertPaths(p, raw, nodeName); err != nil {
		return err
	}
	if raw.NoneListenAddr != "" && p.securityMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q transit_inbound %q: none_listen_addr is only allowed with security_mode %q", nodeName, p.tag, SecurityModeNone)
	}
	if raw.NoneListenAddr != "" || p.securityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(raw.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.noneListenAddr = listen
	}
	return nil
}

func applyParsedTransitTLSSource(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if raw.TLSSNI != "" {
		if err := ValidateTLSSNI(raw.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsSNI = strings.ToLower(strings.TrimSpace(raw.TLSSNI))
	}
	if raw.TLSCertSource != "" {
		certSrc, err := NormalizeTLSCertSource(raw.TLSCertSource)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsCertSource = certSrc
	}
	if raw.TLSACMEChallenge != "" {
		ch, err := NormalizeTLSACMEChallenge(raw.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsACMEChallenge = ch
	}
	return nil
}

func applyParsedTransitTLSCertPaths(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if raw.TLSCertFile != "" {
		if err := ValidateLocalFilePath(raw.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsCertFile = strings.TrimSpace(raw.TLSCertFile)
	}
	if raw.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(raw.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsKeyFile = strings.TrimSpace(raw.TLSKeyFile)
	}
	if len(raw.TLSALPN) > 0 {
		alpn, err := NormalizeTLSALPN(raw.TLSALPN)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsALPN = alpn
	}
	return nil
}

func applyParsedTransitTransport(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if err := applyParsedTransitXHTTP(p, raw, nodeName); err != nil {
		return err
	}
	if raw.WSPath != "" {
		if err := ValidateXHTTPPath(raw.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.wsPath = raw.WSPath
	}
	if raw.WSHost != "" {
		if err := ValidateHTTPHostHeader(raw.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.wsHost = strings.ToLower(raw.WSHost)
	}
	if raw.GRPCServiceName != "" {
		svc := strings.TrimSpace(raw.GRPCServiceName)
		if containsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: node %q transit_inbound %q: invalid grpc_service_name %q", nodeName, p.tag, raw.GRPCServiceName)
		}
		p.grpcServiceName = svc
	}
	if raw.HTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(raw.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.httpUpgradePath = raw.HTTPUpgradePath
	}
	if raw.HTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(raw.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.httpUpgradeHost = strings.ToLower(raw.HTTPUpgradeHost)
	}
	return nil
}

func applyParsedTransitXHTTP(p *parsedTransitInbound, raw rawTransitInboundHints, nodeName string) error {
	if raw.XHTTPPath != "" {
		if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpPath = raw.XHTTPPath
	}
	if raw.XHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(raw.XHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpMode = mode
	}
	if raw.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpHost = strings.ToLower(raw.XHTTPHost)
	}
	if raw.XMux != nil {
		xmux, err := NormalizeXHTTPXMux(raw.XMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", nodeName, p.tag, err)
		}
		p.transitXMux = xmux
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

func resolveNodeTransitInbound(vn validatedNode, tag string, td transportDefaults) (resolvedTransitInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return resolvePrimaryTransitInbound(vn, td)
	}
	for _, item := range vn.hints.transitInbounds {
		if item.tag == trimmed {
			return resolveNamedTransitInbound(vn, item, td)
		}
	}
	return resolvedTransitInbound{}, fmt.Errorf("xray: node %q has no transit_inbound with tag %q", vn.cfg.Name, trimmed)
}

func resolveEffectiveNodeTransitInbound(
	prevCoreType string,
	vn validatedNode,
	transitFamily, tag string,
	td transportDefaults,
) (resolvedTransitInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed != "" {
		return resolveNodeTransitInbound(vn, trimmed, td)
	}
	primary, err := resolvePrimaryTransitInbound(vn, td)
	if err != nil {
		return resolvedTransitInbound{}, err
	}
	if prevCoreType != CoreTypeSingbox || vn.coreType != CoreTypeXray || transitFamily == TransitFamilyWG0 {
		return primary, nil
	}
	if _, ok := CompatibleSingboxToXrayTransitInboundPriority(primary.protocol, primary.transport); ok && primary.enabled {
		return primary, nil
	}
	if bestIdx := pickBestCompatibleParsedTransitInbound(vn.hints.transitInbounds); bestIdx >= 0 {
		return resolveNamedTransitInbound(vn, vn.hints.transitInbounds[bestIdx], td)
	}
	return primary, nil
}

func pickBestCompatibleParsedTransitInbound(items []parsedTransitInbound) int {
	bestIdx := -1
	bestPrio := 0
	for i, item := range items {
		if !item.enabled {
			continue
		}
		prio, ok := CompatibleSingboxToXrayTransitInboundPriority(item.protocol, item.transport)
		if !ok {
			continue
		}
		if bestIdx == -1 || prio < bestPrio || (prio == bestPrio && item.tag < items[bestIdx].tag) {
			bestIdx = i
			bestPrio = prio
		}
	}
	return bestIdx
}

func resolvePrimaryTransitInbound(vn validatedNode, td transportDefaults) (resolvedTransitInbound, error) {
	port, err := effectiveNodeTransitPort(vn)
	if err != nil {
		return resolvedTransitInbound{}, err
	}
	var shortIDs []string
	if vn.cfg.RealityShortID != "" {
		shortIDs = []string{vn.cfg.RealityShortID}
	}
	return resolvedTransitInbound{
		tag:              "",
		isDefault:        true,
		enabled:          true,
		protocol:         ClientProtocolVLESS,
		port:             port,
		transport:        vn.transitTransport,
		securityMode:     firstSubNonEmpty(vn.transitSecurityMode, SecurityModeReality),
		realityMode:      vn.cfg.RealityMode,
		realitySNI:       vn.cfg.RealitySNI,
		realityDest:      vn.cfg.RealityDest,
		coverTLSPort:     vn.cfg.CoverTLSPort,
		shortIDs:         shortIDs,
		fingerprint:      vn.fingerprint,
		spiderX:          vn.spiderX,
		tlsCertSource:    vn.hints.transitTLSCertSource,
		tlsACMEChallenge: vn.hints.transitTLSACMEChallenge,
		tlsCertFile:      vn.hints.transitTLSCertFile,
		tlsKeyFile:       vn.hints.transitTLSKeyFile,
		tlsSNI:           firstSubNonEmpty(vn.hints.transitSNI, strings.ToLower(strings.TrimSpace(vn.cfg.PublicDomain))),
		tlsALPN:          append([]string(nil), vn.hints.transitALPN...),
		noneListenAddr:   firstSubNonEmpty(vn.hints.transitNoneListenAddr, DefaultNoneListenAddr),
		cdnHost:          vn.hints.transitCDNHost,
		cdnHostIsIP:      vn.hints.transitCDNHostIsIP,
		cdnPort:          vn.hints.transitCDNPort,
		xhttpPath:        firstSubNonEmpty(vn.hints.transitXHTTPPath, td.xhttpPath),
		xhttpMode:        firstSubNonEmpty(vn.hints.transitXHTTPMode, td.xhttpMode),
		xhttpHost:        vn.hints.transitXHTTPHost,
		transitXMux:      cloneXHTTPXMux(vn.transitXMux),
		wsPath:           vn.hints.transitWSPath,
		wsHost:           vn.hints.transitWSHost,
		grpcServiceName:  vn.hints.transitGRPCServiceName,
		httpUpgradePath:  vn.hints.transitHTTPUpgradePath,
		httpUpgradeHost:  vn.hints.transitHTTPUpgradeHost,
	}, nil
}

func resolveNamedTransitInbound(vn validatedNode, item parsedTransitInbound, td transportDefaults) (resolvedTransitInbound, error) {
	shortIDs := resolveTransitInboundShortIDs(vn, item)
	tlsCert, tlsKey, effSNI, err := resolveNamedTransitInboundTLS(vn, item)
	if err != nil {
		return resolvedTransitInbound{}, err
	}
	realityMode := firstSubNonEmpty(item.realityMode, vn.cfg.RealityMode, RealityModeSelfSteal)
	coverPort := item.coverTLSPort
	if coverPort == 0 {
		coverPort = vn.cfg.CoverTLSPort
	}
	realityDest := item.realityDest
	if realityDest == "" && realityMode == RealityModeExternal {
		realityDest = vn.cfg.RealityDest
	}
	return resolvedTransitInbound{
		tag:                      item.tag,
		label:                    item.label,
		isDefault:                false,
		enabled:                  item.enabled,
		protocol:                 firstSubNonEmpty(item.protocol, ClientProtocolVLESS),
		port:                     item.port,
		transport:                item.transport,
		securityMode:             item.securityMode,
		realityMode:              realityMode,
		realitySNI:               firstSubNonEmpty(item.realitySNI, vn.cfg.RealitySNI),
		realityDest:              realityDest,
		coverTLSPort:             coverPort,
		shortIDs:                 shortIDs,
		fingerprint:              item.fingerprint,
		spiderX:                  item.spiderX,
		tlsCertSource:            item.tlsCertSource,
		tlsACMEChallenge:         item.tlsACMEChallenge,
		tlsCertFile:              tlsCert,
		tlsKeyFile:               tlsKey,
		tlsSNI:                   effSNI,
		tlsALPN:                  append([]string(nil), item.tlsALPN...),
		noneListenAddr:           firstSubNonEmpty(item.noneListenAddr, DefaultNoneListenAddr),
		cdnHost:                  item.cdnHost,
		cdnHostIsIP:              item.cdnHostIsIP,
		cdnPort:                  item.cdnPort,
		xhttpPath:                firstSubNonEmpty(item.xhttpPath, td.xhttpPath),
		xhttpMode:                firstSubNonEmpty(item.xhttpMode, td.xhttpMode),
		xhttpHost:                item.xhttpHost,
		transitXMux:              cloneXHTTPXMux(item.transitXMux),
		wsPath:                   item.wsPath,
		wsHost:                   item.wsHost,
		grpcServiceName:          item.grpcServiceName,
		httpUpgradePath:          item.httpUpgradePath,
		httpUpgradeHost:          item.httpUpgradeHost,
		paddingScheme:            append([]string(nil), item.paddingScheme...),
		idleSessionCheckInterval: item.idleSessionCheckInterval,
		idleSessionTimeout:       item.idleSessionTimeout,
		minIdleSession:           item.minIdleSession,
	}, nil
}

func resolveTransitInboundShortIDs(vn validatedNode, item parsedTransitInbound) []string {
	if len(item.shortIDs) > 0 {
		return append([]string(nil), item.shortIDs...)
	}
	if len(vn.hints.shortIDs) > 0 {
		return append([]string(nil), vn.hints.shortIDs...)
	}
	if vn.cfg.RealityShortID != "" {
		return []string{vn.cfg.RealityShortID}
	}
	return nil
}

func resolveNamedTransitInboundTLS(vn validatedNode, item parsedTransitInbound) (tlsCert, tlsKey, effSNI string, err error) {
	effCertSrc := EffectiveInboundTLSCertSource(item.tlsCertSource, item.tlsCertFile, item.tlsKeyFile, vn.hints.transitTLSCertSource)
	effSNI = firstSubNonEmpty(item.tlsSNI, strings.ToLower(strings.TrimSpace(vn.cfg.PublicDomain)))
	if item.securityMode != SecurityModeTLS {
		return firstSubNonEmpty(item.tlsCertFile, vn.hints.transitTLSCertFile), firstSubNonEmpty(item.tlsKeyFile, vn.hints.transitTLSKeyFile), effSNI, nil
	}
	if effCertSrc == TLSCertSourceManagedACME {
		tlsCert, tlsKey, effSNI, err = ResolveManagedTLSCertPaths(vn.cfg.TLSCertsDir, item.tlsSNI, vn.cfg.PublicDomain)
		if err != nil {
			return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
		}
		return tlsCert, tlsKey, effSNI, nil
	}
	tlsCert = item.tlsCertFile
	tlsKey = item.tlsKeyFile
	if vn.hints.transitTLSCertSource != TLSCertSourceManagedACME {
		tlsCert = firstSubNonEmpty(tlsCert, vn.hints.transitTLSCertFile)
		tlsKey = firstSubNonEmpty(tlsKey, vn.hints.transitTLSKeyFile)
	}
	if err := ValidateLocalFilePath(tlsCert, "tls_cert_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
	}
	if err := ValidateLocalFilePath(tlsKey, "tls_key_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
	}
	return tlsCert, tlsKey, effSNI, nil
}

func resolveTransitInboundRealityDest(vn validatedNode, tin resolvedTransitInbound, clusterIPs []netip.Addr) (string, error) {
	pseudo := vn.cfg
	pseudo.RealityMode = tin.realityMode
	pseudo.RealitySNI = tin.realitySNI
	pseudo.RealityDest = tin.realityDest
	pseudo.CoverTLSPort = tin.coverTLSPort
	dest, err := resolveRealityDest(pseudo, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := validateServerRealityParams(pseudo); err != nil {
		return "", err
	}
	return dest, nil
}

func checkTransitInboundCoverPortConflict(nodeName string, tin resolvedTransitInbound, port int, label string) error {
	if tin.securityMode != SecurityModeReality {
		return nil
	}
	if tin.realityMode != "" && tin.realityMode != RealityModeSelfSteal {
		return nil
	}
	if tin.coverTLSPort == port {
		scope := "primary transit"
		if tin.tag != "" {
			scope = fmt.Sprintf("transit_inbound %q", tin.tag)
		}
		return fmt.Errorf("xray: node %q %s cover_tls_port (%d) must not equal %s (%d)", nodeName, scope, tin.coverTLSPort, label, port)
	}
	return nil
}

func firstTransitShortID(shortIDs []string, fallback string) string {
	if len(shortIDs) > 0 && shortIDs[0] != "" {
		return shortIDs[0]
	}
	return fallback
}
