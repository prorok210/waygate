package xray

import (
	"fmt"
	"net/netip"
	"strings"
)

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

type rawClientInboundHints struct {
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
	XMux                *rawXMuxHints          `json:"xmux"`
	XHTTPDownload       *rawXHTTPDownloadHints `json:"xhttp_download"`
	WSPath              string                 `json:"ws_path"`
	WSHost              string                 `json:"ws_host"`
	GRPCServiceName     string                 `json:"grpc_service_name"`
	HTTPUpgradePath     string                 `json:"httpupgrade_path"`
	HTTPUpgradeHost     string                 `json:"httpupgrade_host"`
	AcceptProxyProtocol *bool                  `json:"accept_proxy_protocol"`
}

type parsedClientInbound struct {
	tag                      string
	label                    string
	enabled                  bool
	port                     int
	transport                string
	securityMode             string
	behindSNIMux             bool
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
	tlsRejectUnknownSNI      bool
	noneListenAddr           string
	cdnHost                  string
	cdnHostIsIP              bool
	cdnPort                  int
	xhttpPath                string
	xhttpMode                string
	xhttpHost                string
	xPaddingBytes            string
	clientXMux               *XHTTPXMuxSettings
	xhttpDownload            *parsedXHTTPDownload
	wsPath                   string
	wsHost                   string
	grpcServiceName          string
	httpUpgradePath          string
	httpUpgradeHost          string
	acceptProxyProtocol      *bool
	protocol                 string
	listen                   string
	tlsInsecure              bool
	masquerade               *SingboxMasquerade
	obfs                     string
	obfsPassword             string
	portHopping              string
	upMbps                   int
	downMbps                 int
	ignoreClientBandwidth    bool
	congestionControl        string
	authTimeout              string
	zeroRTTHandshake         bool
	heartbeat                string
	paddingScheme            []string
	idleSessionCheckInterval string
	idleSessionTimeout       string
	minIdleSession           int
}

type resolvedClientInbound struct {
	tag                      string
	label                    string
	isDefault                bool
	enabled                  bool
	port                     int // explicit listen port for named inbound (0 for primary)
	transport                string
	securityMode             string
	behindSNIMux             bool
	acceptProxyProtocol      *bool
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
	tlsRejectUnknownSNI      bool
	noneListenAddr           string
	cdnHost                  string
	cdnHostIsIP              bool
	cdnPort                  int
	xhttpPath                string
	xhttpMode                string
	xhttpHost                string
	xPaddingBytes            string
	clientXMux               *XHTTPXMuxSettings
	xhttpDownload            *parsedXHTTPDownload
	wsPath                   string
	wsHost                   string
	grpcServiceName          string
	httpUpgradePath          string
	httpUpgradeHost          string
	protocol                 string
	listen                   string
	tlsInsecure              bool
	masquerade               *SingboxMasquerade
	obfs                     string
	obfsPassword             string
	portHopping              string
	upMbps                   int
	downMbps                 int
	ignoreClientBandwidth    bool
	congestionControl        string
	authTimeout              string
	zeroRTTHandshake         bool
	heartbeat                string
	paddingScheme            []string
	idleSessionCheckInterval string
	idleSessionTimeout       string
	minIdleSession           int
}

func parseRawClientInbounds(raw []rawClientInboundHints, nodeName string) ([]parsedClientInbound, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > MaxClientInboundsPerNode {
		return nil, fmt.Errorf("xray: node %q defines %d client_inbounds (max %d)", nodeName, len(raw), MaxClientInboundsPerNode)
	}
	seenTags := make(map[string]struct{}, len(raw))
	seenPorts := make(map[int]string, len(raw))
	out := make([]parsedClientInbound, 0, len(raw))
	for i, item := range raw {
		parsed, err := parseSingleClientInbound(item, nodeName, i)
		if err != nil {
			return nil, err
		}
		if _, dup := seenTags[parsed.tag]; dup {
			return nil, fmt.Errorf("xray: node %q has duplicate client_inbound tag %q", nodeName, parsed.tag)
		}
		seenTags[parsed.tag] = struct{}{}
		if prevTag, dupPort := seenPorts[parsed.port]; dupPort {
			return nil, fmt.Errorf("xray: node %q client_inbounds %q and %q share port %d", nodeName, prevTag, parsed.tag, parsed.port)
		}
		seenPorts[parsed.port] = parsed.tag
		out = append(out, parsed)
	}
	return out, nil
}

func parseSingleClientInbound(raw rawClientInboundHints, nodeName string, idx int) (parsedClientInbound, error) {
	tag, err := ValidateClientInboundTag(raw.Tag)
	if err != nil {
		return parsedClientInbound{}, fmt.Errorf("xray: node %q client_inbounds[%d]: %w", nodeName, idx, err)
	}
	if raw.Port < 1 || raw.Port > 65535 {
		return parsedClientInbound{}, fmt.Errorf("xray: node %q client_inbound %q has invalid port %d", nodeName, tag, raw.Port)
	}
	transport, secMode, behindSNIMux, err := validateParsedInboundProfile(raw, nodeName, tag)
	if err != nil {
		return parsedClientInbound{}, err
	}
	enabled := raw.Enabled == nil || *raw.Enabled

	p := parsedClientInbound{
		tag:          tag,
		label:        strings.TrimSpace(raw.Label),
		enabled:      enabled,
		port:         raw.Port,
		transport:    transport,
		securityMode: secMode,
		behindSNIMux: behindSNIMux,
	}
	if raw.AcceptProxyProtocol != nil {
		v := *raw.AcceptProxyProtocol
		p.acceptProxyProtocol = &v
	}
	if err := applyParsedInboundSecurity(&p, raw, nodeName); err != nil {
		return parsedClientInbound{}, err
	}
	if err := applyParsedInboundTransport(&p, raw, nodeName); err != nil {
		return parsedClientInbound{}, err
	}
	return p, nil
}

func validateParsedInboundProfile(raw rawClientInboundHints, nodeName, tag string) (transport, secMode string, behindSNIMux bool, err error) {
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

func applyParsedInboundSecurity(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundReality(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedInboundTLSAndNone(p, raw, nodeName); err != nil {
		return err
	}
	if raw.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(raw.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.cdnHost = addr
		p.cdnHostIsIP = isIP
	}
	if err := ValidateExplicitPort(raw.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
	}
	p.cdnPort = raw.CDNPort
	return nil
}

func applyParsedInboundReality(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if raw.RealityMode != "" && raw.RealityMode != RealityModeSelfSteal && raw.RealityMode != RealityModeExternal {
		return fmt.Errorf("xray: node %q client_inbound %q: invalid reality_mode %q", nodeName, p.tag, raw.RealityMode)
	}
	p.realityMode = raw.RealityMode
	if raw.RealitySNI != "" {
		if err := ValidateSNI(raw.RealitySNI); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.realitySNI = strings.TrimSpace(raw.RealitySNI)
	}
	p.realityDest = strings.TrimSpace(raw.RealityDest)
	if raw.CoverTLSPort < 0 || raw.CoverTLSPort > 65535 {
		return fmt.Errorf("xray: node %q client_inbound %q: invalid cover_tls_port %d", nodeName, p.tag, raw.CoverTLSPort)
	}
	p.coverTLSPort = raw.CoverTLSPort
	return applyParsedInboundRealityClientOpts(p, raw, nodeName)
}

func applyParsedInboundRealityClientOpts(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if raw.ShortIDs != nil {
		if len(raw.ShortIDs) == 0 {
			return fmt.Errorf("xray: node %q client_inbound %q: short_ids must not be empty when specified", nodeName, p.tag)
		}
		for _, sid := range raw.ShortIDs {
			if err := validateShortID(sid); err != nil {
				return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
			}
		}
		p.shortIDs = append([]string(nil), raw.ShortIDs...)
	}
	if raw.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(raw.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.fingerprint = fp
	}
	if raw.SpiderX != "" {
		spx, err := NormalizeSpiderX(raw.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.spiderX = spx
	}
	return nil
}

func applyParsedInboundTLSAndNone(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundTLSSource(p, raw, nodeName); err != nil {
		return err
	}
	if err := applyParsedInboundTLSCertPaths(p, raw, nodeName); err != nil {
		return err
	}
	if raw.NoneListenAddr != "" && p.securityMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q client_inbound %q: none_listen_addr is only allowed with security_mode %q", nodeName, p.tag, SecurityModeNone)
	}
	if raw.NoneListenAddr != "" || p.securityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(raw.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.noneListenAddr = listen
	}
	return nil
}

func applyParsedInboundTLSSource(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if raw.TLSSNI != "" {
		if err := ValidateTLSSNI(raw.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsSNI = strings.ToLower(strings.TrimSpace(raw.TLSSNI))
	}
	if raw.TLSCertSource != "" {
		certSrc, err := NormalizeTLSCertSource(raw.TLSCertSource)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsCertSource = certSrc
	}
	if raw.TLSACMEChallenge != "" {
		ch, err := NormalizeTLSACMEChallenge(raw.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsACMEChallenge = ch
	}
	return nil
}

func applyParsedInboundTLSCertPaths(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if raw.TLSCertFile != "" {
		if err := ValidateLocalFilePath(raw.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsCertFile = strings.TrimSpace(raw.TLSCertFile)
	}
	if raw.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(raw.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsKeyFile = strings.TrimSpace(raw.TLSKeyFile)
	}
	if len(raw.TLSALPN) > 0 {
		alpn, err := NormalizeTLSALPN(raw.TLSALPN)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.tlsALPN = alpn
	}
	if raw.TLSRejectUnknownSNI != nil {
		p.tlsRejectUnknownSNI = *raw.TLSRejectUnknownSNI
	}
	return nil
}

func applyParsedInboundTransport(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if err := applyParsedInboundXHTTP(p, raw, nodeName); err != nil {
		return err
	}
	if raw.WSPath != "" {
		if err := ValidateXHTTPPath(raw.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.wsPath = raw.WSPath
	}
	if raw.WSHost != "" {
		if err := ValidateHTTPHostHeader(raw.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.wsHost = strings.ToLower(raw.WSHost)
	}
	p.grpcServiceName = strings.TrimSpace(raw.GRPCServiceName)
	if raw.HTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(raw.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.httpUpgradePath = raw.HTTPUpgradePath
	}
	if raw.HTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(raw.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.httpUpgradeHost = strings.ToLower(raw.HTTPUpgradeHost)
	}
	return nil
}

func applyParsedInboundXHTTP(p *parsedClientInbound, raw rawClientInboundHints, nodeName string) error {
	if raw.XHTTPPath != "" {
		if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpPath = raw.XHTTPPath
	}
	if raw.XHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(raw.XHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpMode = mode
	}
	if raw.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpHost = strings.ToLower(raw.XHTTPHost)
	}
	if raw.XPaddingBytes != "" {
		if err := validateXMuxRangeValue("x_padding_bytes", raw.XPaddingBytes); err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xPaddingBytes = raw.XPaddingBytes
	}
	if raw.XMux != nil {
		xmux, err := NormalizeXHTTPXMux(raw.XMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.clientXMux = xmux
	}
	if raw.XHTTPDownload != nil && raw.XHTTPDownload.Enabled {
		if p.transport != ClientTransportXHTTP {
			return fmt.Errorf("xray: node %q client_inbound %q: xhttp_download requires transport %q", nodeName, p.tag, ClientTransportXHTTP)
		}
		dl, err := parseXHTTPDownloadHints(raw.XHTTPDownload)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", nodeName, p.tag, err)
		}
		p.xhttpDownload = dl
	}
	return nil
}

func resolveNodeClientInbound(vn validatedNode, tag string, td transportDefaults) (resolvedClientInbound, error) {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return resolvePrimaryClientInbound(vn, td)
	}
	for _, item := range vn.hints.clientInbounds {
		if item.tag == trimmed {
			return resolveNamedClientInbound(vn, item, td)
		}
	}
	return resolvedClientInbound{}, fmt.Errorf("xray: node %q has no client_inbound with tag %q", vn.cfg.Name, trimmed)
}

func resolvePrimaryClientInbound(vn validatedNode, td transportDefaults) (resolvedClientInbound, error) {
	if vn.coreType == CoreTypeXray && !vn.hints.primaryInboundEnabled {
		return resolvedClientInbound{}, fmt.Errorf("node %q primary client inbound is disabled", vn.cfg.Name)
	}
	if vn.coreType == CoreTypeSingbox && vn.hints.singboxExplicitInb {
		for _, item := range vn.hints.clientInbounds {
			if item.enabled {
				res, err := resolveNamedClientInbound(vn, item, td)
				if err != nil {
					return resolvedClientInbound{}, err
				}
				res.isDefault = true
				return res, nil
			}
		}
		if len(vn.hints.clientInbounds) > 0 {
			res, err := resolveNamedClientInbound(vn, vn.hints.clientInbounds[0], td)
			if err != nil {
				return resolvedClientInbound{}, err
			}
			res.isDefault = true
			return res, nil
		}
	}
	shortIDs := []string{vn.cfg.RealityShortID}
	if len(vn.hints.shortIDs) > 0 {
		shortIDs = append([]string(nil), vn.hints.shortIDs...)
	}
	proto := ""
	port := 0
	if vn.coreType == CoreTypeSingbox {
		proto = ClientProtocolVLESS
		port = DefaultPublicPort
	}
	return resolvedClientInbound{
		tag:                 "",
		isDefault:           true,
		enabled:             true,
		port:                port,
		protocol:            proto,
		transport:           vn.clientTransport,
		securityMode:        vn.securityMode,
		behindSNIMux:        vn.cfg.ExitSNIMux,
		acceptProxyProtocol: vn.hints.acceptProxyProtocol,
		realityMode:         vn.cfg.RealityMode,
		realitySNI:          vn.cfg.RealitySNI,
		realityDest:         vn.cfg.RealityDest,
		coverTLSPort:        vn.cfg.CoverTLSPort,
		shortIDs:            shortIDs,
		fingerprint:         firstSubNonEmpty(vn.fingerprint, td.fp, DefaultFingerprint),
		spiderX:             firstSubNonEmpty(vn.spiderX, td.spiderX, DefaultSpiderX),
		tlsCertFile:         vn.hints.tlsCertFile,
		tlsKeyFile:          vn.hints.tlsKeyFile,
		tlsSNI:              firstSubNonEmpty(vn.hints.tlsSNI, strings.ToLower(strings.TrimSpace(vn.cfg.PublicDomain))),
		tlsALPN:             append([]string(nil), vn.hints.tlsALPN...),
		tlsRejectUnknownSNI: vn.hints.tlsRejectUnknownSNI,
		noneListenAddr:      firstSubNonEmpty(vn.hints.noneListenAddr, DefaultNoneListenAddr),
		cdnHost:             vn.hints.cdnHost,
		cdnHostIsIP:         vn.hints.cdnHostIsIP,
		cdnPort:             vn.hints.cdnPort,
		xhttpPath:           firstSubNonEmpty(vn.hints.xhttpPath, td.xhttpPath, DefaultXHTTPPath),
		xhttpMode:           firstSubNonEmpty(vn.hints.xhttpMode, td.xhttpMode, DefaultXHTTPMode),
		xhttpHost:           vn.hints.xhttpHost,
		xPaddingBytes:       firstSubNonEmpty(vn.hints.xPaddingBytes, td.xPadding, DefaultXPaddingBytes),
		clientXMux:          cloneXHTTPXMux(vn.hints.clientXMux),
		xhttpDownload:       vn.hints.xhttpDownload,
		wsPath:              firstSubNonEmpty(vn.hints.wsPath, DefaultWSPath),
		wsHost:              vn.hints.wsHost,
		grpcServiceName:     firstSubNonEmpty(vn.hints.grpcServiceName, DefaultGRPCServiceName),
		httpUpgradePath:     firstSubNonEmpty(vn.hints.httpUpgradePath, DefaultHTTPUpgradePath),
		httpUpgradeHost:     vn.hints.httpUpgradeHost,
	}, nil
}

func resolveClientInboundShortIDs(vn validatedNode, item parsedClientInbound) []string {
	if len(item.shortIDs) > 0 {
		return item.shortIDs
	}
	if len(vn.hints.shortIDs) > 0 {
		return append([]string(nil), vn.hints.shortIDs...)
	}
	if vn.cfg.RealityShortID != "" {
		return []string{vn.cfg.RealityShortID}
	}
	return nil
}

func resolveNamedClientInbound(vn validatedNode, item parsedClientInbound, td transportDefaults) (resolvedClientInbound, error) {
	shortIDs := resolveClientInboundShortIDs(vn, item)
	tlsCert, tlsKey, effSNI, err := resolveNamedInboundTLS(vn, item)
	if err != nil {
		return resolvedClientInbound{}, err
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

	return resolvedClientInbound{
		tag:                      item.tag,
		label:                    item.label,
		isDefault:                false,
		enabled:                  item.enabled,
		port:                     item.port,
		protocol:                 item.protocol,
		listen:                   item.listen,
		transport:                item.transport,
		securityMode:             item.securityMode,
		behindSNIMux:             item.behindSNIMux,
		acceptProxyProtocol:      item.acceptProxyProtocol,
		realityMode:              realityMode,
		realitySNI:               firstSubNonEmpty(item.realitySNI, vn.cfg.RealitySNI),
		realityDest:              realityDest,
		coverTLSPort:             coverPort,
		shortIDs:                 shortIDs,
		fingerprint:              firstSubNonEmpty(item.fingerprint, vn.fingerprint, td.fp, DefaultFingerprint),
		spiderX:                  firstSubNonEmpty(item.spiderX, vn.spiderX, td.spiderX, DefaultSpiderX),
		tlsCertSource:            item.tlsCertSource,
		tlsACMEChallenge:         item.tlsACMEChallenge,
		tlsCertFile:              tlsCert,
		tlsKeyFile:               tlsKey,
		tlsSNI:                   effSNI,
		tlsALPN:                  append([]string(nil), item.tlsALPN...),
		tlsRejectUnknownSNI:      item.tlsRejectUnknownSNI,
		tlsInsecure:              item.tlsInsecure,
		noneListenAddr:           firstSubNonEmpty(item.noneListenAddr, DefaultNoneListenAddr),
		cdnHost:                  item.cdnHost,
		cdnHostIsIP:              item.cdnHostIsIP,
		cdnPort:                  item.cdnPort,
		xhttpPath:                firstSubNonEmpty(item.xhttpPath, td.xhttpPath, DefaultXHTTPPath),
		xhttpMode:                firstSubNonEmpty(item.xhttpMode, td.xhttpMode, DefaultXHTTPMode),
		xhttpHost:                item.xhttpHost,
		xPaddingBytes:            firstSubNonEmpty(item.xPaddingBytes, td.xPadding, DefaultXPaddingBytes),
		clientXMux:               cloneXHTTPXMux(item.clientXMux),
		xhttpDownload:            item.xhttpDownload,
		wsPath:                   firstSubNonEmpty(item.wsPath, DefaultWSPath),
		wsHost:                   item.wsHost,
		grpcServiceName:          firstSubNonEmpty(item.grpcServiceName, DefaultGRPCServiceName),
		httpUpgradePath:          firstSubNonEmpty(item.httpUpgradePath, DefaultHTTPUpgradePath),
		httpUpgradeHost:          item.httpUpgradeHost,
		masquerade:               item.masquerade.Clone(),
		obfs:                     item.obfs,
		obfsPassword:             item.obfsPassword,
		portHopping:              item.portHopping,
		upMbps:                   item.upMbps,
		downMbps:                 item.downMbps,
		ignoreClientBandwidth:    item.ignoreClientBandwidth,
		congestionControl:        item.congestionControl,
		authTimeout:              item.authTimeout,
		zeroRTTHandshake:         item.zeroRTTHandshake,
		heartbeat:                item.heartbeat,
		paddingScheme:            append([]string(nil), item.paddingScheme...),
		idleSessionCheckInterval: item.idleSessionCheckInterval,
		idleSessionTimeout:       item.idleSessionTimeout,
		minIdleSession:           item.minIdleSession,
	}, nil
}

func resolveInboundRealityDest(vn validatedNode, inb resolvedClientInbound, clusterIPs []netip.Addr) (string, error) {
	pseudo := vn.cfg
	pseudo.RealityMode = inb.realityMode
	pseudo.RealitySNI = inb.realitySNI
	pseudo.RealityDest = inb.realityDest
	pseudo.CoverTLSPort = inb.coverTLSPort
	dest, err := resolveRealityDest(pseudo, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := validateServerRealityParams(pseudo); err != nil {
		return "", err
	}
	return dest, nil
}

func checkInboundCoverPortConflict(nodeName string, inb resolvedClientInbound, port int, label string) error {
	if inb.securityMode != SecurityModeReality {
		return nil
	}
	if inb.realityMode != "" && inb.realityMode != RealityModeSelfSteal {
		return nil
	}
	if inb.coverTLSPort == port {
		scope := "primary"
		if inb.tag != "" {
			scope = fmt.Sprintf("client_inbound %q", inb.tag)
		}
		return fmt.Errorf("xray: node %q %s cover_tls_port (%d) must not equal %s (%d)", nodeName, scope, inb.coverTLSPort, label, port)
	}
	return nil
}

// NodeHasEnabledRealityInbound reports whether n's primary profile, any enabled named client inbound,
// or any enabled named transit inbound uses REALITY.
func NodeHasEnabledRealityInbound(n NodeConfig) bool {
	hints, err := parseNodeCoreHints(n)
	if err != nil {
		return true
	}
	if hasEnabledRealityTransitInbound(hints.transitInbounds) {
		return true
	}
	if hints.coreType == CoreTypeSingbox && hints.singboxExplicitInb {
		return hasEnabledRealityInboundList(hints.clientInbounds, true)
	}
	if hints.primaryInboundEnabled && (hints.securityMode == "" || hints.securityMode == SecurityModeReality) {
		return true
	}
	return hasEnabledRealityInboundList(hints.clientInbounds, false)
}

func hasEnabledRealityTransitInbound(inbounds []parsedTransitInbound) bool {
	for _, tin := range inbounds {
		if tin.enabled && (tin.securityMode == "" || tin.securityMode == SecurityModeReality) {
			return true
		}
	}
	return false
}

func hasEnabledRealityInboundList(inbounds []parsedClientInbound, strict bool) bool {
	for _, inb := range inbounds {
		if !inb.enabled {
			continue
		}
		if inb.securityMode == SecurityModeReality || (!strict && inb.securityMode == "") {
			return true
		}
	}
	return false
}

// CollectNodeExternalRealityDests returns all non-empty external reality_dest values across primary, client_inbounds, and transit_inbounds.
func CollectNodeExternalRealityDests(n NodeConfig) []string {
	var out []string
	if strings.TrimSpace(n.RealityMode) == RealityModeExternal && strings.TrimSpace(n.RealityDest) != "" {
		out = append(out, strings.TrimSpace(n.RealityDest))
	}
	hints, err := parseNodeCoreHints(n)
	if err != nil {
		return out
	}
	for _, inb := range hints.clientInbounds {
		mode := strings.TrimSpace(inb.realityMode)
		if mode == "" {
			mode = strings.TrimSpace(n.RealityMode)
		}
		dest := strings.TrimSpace(inb.realityDest)
		if mode == RealityModeExternal && dest != "" {
			out = append(out, dest)
		}
	}
	for _, tin := range hints.transitInbounds {
		mode := strings.TrimSpace(tin.realityMode)
		if mode == "" {
			mode = strings.TrimSpace(n.RealityMode)
		}
		dest := strings.TrimSpace(tin.realityDest)
		if mode == RealityModeExternal && dest != "" {
			out = append(out, dest)
		}
	}
	return out
}

// EffectiveChainL4TargetPort returns the terminating node listen port for an L4 (HAProxy -> terminating core) chain edge.
func EffectiveChainL4TargetPort(termNode NodeConfig, chain ChainConfig) (int, error) {
	tag := strings.TrimSpace(chain.ClientInboundTag)
	hints, err := parseNodeCoreHints(termNode)
	if err != nil {
		return 0, err
	}
	if tag == "" {
		if hints.coreType == CoreTypeSingbox && hints.singboxExplicitInb {
			for _, inb := range hints.clientInbounds {
				if inb.enabled {
					return inb.port, nil
				}
			}
			if len(hints.clientInbounds) > 0 {
				return hints.clientInbounds[0].port, nil
			}
		}
		return resolveXrayTargetPort(termNode, chain.EntryPort), nil
	}
	for _, inb := range hints.clientInbounds {
		if inb.tag == tag {
			return inb.port, nil
		}
	}
	return 0, fmt.Errorf("xray: node %q has no client_inbound with tag %q", termNode.Name, tag)
}

func resolveNamedInboundTLS(vn validatedNode, item parsedClientInbound) (tlsCert, tlsKey, effSNI string, err error) {
	effCertSrc := EffectiveInboundTLSCertSource(item.tlsCertSource, item.tlsCertFile, item.tlsKeyFile, vn.hints.tlsCertSource)
	effSNI = firstSubNonEmpty(item.tlsSNI, strings.ToLower(strings.TrimSpace(vn.cfg.PublicDomain)))
	if item.securityMode != SecurityModeTLS {
		return firstSubNonEmpty(item.tlsCertFile, vn.hints.tlsCertFile), firstSubNonEmpty(item.tlsKeyFile, vn.hints.tlsKeyFile), effSNI, nil
	}
	if effCertSrc == TLSCertSourceManagedACME {
		tlsCert, tlsKey, effSNI, err = ResolveManagedTLSCertPaths(vn.cfg.TLSCertsDir, item.tlsSNI, vn.cfg.PublicDomain)
		if err != nil {
			return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
		}
		return tlsCert, tlsKey, effSNI, nil
	}
	tlsCert = item.tlsCertFile
	tlsKey = item.tlsKeyFile
	if vn.hints.tlsCertSource != TLSCertSourceManagedACME {
		tlsCert = firstSubNonEmpty(tlsCert, vn.hints.tlsCertFile)
		tlsKey = firstSubNonEmpty(tlsKey, vn.hints.tlsKeyFile)
	}
	if err := ValidateLocalFilePath(tlsCert, "tls_cert_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
	}
	if err := ValidateLocalFilePath(tlsKey, "tls_key_file"); err != nil {
		return "", "", "", fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls): %w", vn.cfg.Name, item.tag, err)
	}
	return tlsCert, tlsKey, effSNI, nil
}
