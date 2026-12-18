package xray

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	DefaultWSPath          = "/ws"
	DefaultGRPCServiceName = "grpc"
	DefaultHTTPUpgradePath = "/httpupgrade"
)

type rawXrayCoreHints struct {
	ClientTransport     string                  `json:"client_transport"`
	TransitTransport    string                  `json:"transit_transport"`
	SecurityMode        string                  `json:"security_mode"`
	TLSCertSource       string                  `json:"tls_cert_source"`
	TLSACMEChallenge    string                  `json:"tls_acme_challenge"`
	TLSCertFile         string                  `json:"tls_cert_file"`
	TLSKeyFile          string                  `json:"tls_key_file"`
	TLSSNI              string                  `json:"tls_sni"`
	TLSALPN             []string                `json:"tls_alpn"`
	TLSRejectUnknownSNI *bool                   `json:"tls_reject_unknown_sni"`
	NoneListenAddr      string                  `json:"none_listen_addr"`
	CDNHost             string                  `json:"cdn_host"`
	CDNPort             int                     `json:"cdn_port"`
	RealityMode         string                  `json:"reality_mode"`
	RealitySNI          string                  `json:"reality_sni"`
	RealityDest         string                  `json:"reality_dest"`
	CoverTLSPort        int                     `json:"cover_tls_port"`
	ExitSNIMux          *bool                   `json:"exit_sni_mux"`
	DirectPort          int                     `json:"direct_port"`
	TransitPort         int                     `json:"transit_port"`
	ShortIDs            []string                `json:"short_ids"`
	ClientFingerprint   string                  `json:"client_fingerprint"`
	SpiderX             string                  `json:"spider_x"`
	XHTTPPath           string                  `json:"xhttp_path"`
	XHTTPMode           string                  `json:"xhttp_mode"`
	XHTTPHost           string                  `json:"xhttp_host"`
	XPaddingBytes       string                  `json:"x_padding_bytes"`
	XHTTPDownload       *rawXHTTPDownloadHints  `json:"xhttp_download"`
	XMux                *rawXMuxHints           `json:"xmux"`
	TransitXMux         *rawXMuxHints           `json:"transit_xmux"`
	Sockopt             *rawSockoptHints        `json:"sockopt"`
	DomainStrategy      string                  `json:"domain_strategy"`
	BlockPrivateIPs     string                  `json:"block_private_ips"`
	WSPath              string                  `json:"ws_path"`
	WSHost              string                  `json:"ws_host"`
	GRPCServiceName     string                  `json:"grpc_service_name"`
	HTTPUpgradePath     string                  `json:"httpupgrade_path"`
	HTTPUpgradeHost     string                  `json:"httpupgrade_host"`
	ClientInbounds      []rawClientInboundHints `json:"client_inbounds"`
}

type rawXHTTPDownloadHints struct {
	Enabled          bool     `json:"enabled"`
	TargetMode       string   `json:"target_mode"`
	NodeID           int64    `json:"node_id"`
	Address          string   `json:"address"`
	Port             int      `json:"port"`
	Security         string   `json:"security"`
	SNI              string   `json:"sni"`
	ALPN             []string `json:"alpn"`
	Fingerprint      string   `json:"fingerprint"`
	RealityPublicKey string   `json:"reality_public_key"`
	RealityShortID   string   `json:"reality_short_id"`
	RealitySpiderX   string   `json:"reality_spider_x"`
	XHTTPHost        string   `json:"xhttp_host"`
	XHTTPPath        string   `json:"xhttp_path"`
	XHTTPMode        string   `json:"xhttp_mode"`
}

type rawXMuxHints struct {
	MaxConcurrency   string `json:"max_concurrency"`
	MaxConnections   string `json:"max_connections"`
	CMaxReuseTimes   string `json:"c_max_reuse_times"`
	HMaxRequestTimes string `json:"h_max_request_times"`
	HMaxReusableSecs string `json:"h_max_reusable_secs"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period"`
}

func (h *rawXMuxHints) toSettings() *XHTTPXMuxSettings {
	if h == nil {
		return nil
	}
	return &XHTTPXMuxSettings{
		MaxConcurrency:   h.MaxConcurrency,
		MaxConnections:   h.MaxConnections,
		CMaxReuseTimes:   h.CMaxReuseTimes,
		HMaxRequestTimes: h.HMaxRequestTimes,
		HMaxReusableSecs: h.HMaxReusableSecs,
		HKeepAlivePeriod: h.HKeepAlivePeriod,
	}
}

type rawSockoptHints struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle"`
	TCPFastOpen          *bool `json:"tcp_fast_open"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol"`
}

type rawHAProxyHints struct {
	DefaultListenPort int   `json:"default_listen_port"`
	SendProxyV2       *bool `json:"send_proxy_v2"`
}

type parsedXHTTPDownload struct {
	enabled          bool
	targetMode       string
	nodeID           int64
	address          string
	addressIsIP      bool
	port             int
	security         string
	sni              string
	alpn             []string
	fingerprint      string
	realityPublicKey string
	realityShortID   string
	realitySpiderX   string
	xhttpHost        string
	xhttpPath        string
	xhttpMode        string
}

type parsedNodeHints struct {
	coreType               string
	clientTransport        string
	securityMode           string
	tlsCertSource          string
	tlsACMEChallenge       string
	tlsCertFile            string
	tlsKeyFile             string
	tlsSNI                 string
	tlsALPN                []string
	tlsRejectUnknownSNI    bool
	noneListenAddr         string
	cdnHost                string
	cdnHostIsIP            bool
	cdnPort                int
	shortIDs               []string
	fingerprint            string
	spiderX                string
	xhttpPath              string
	xhttpMode              string
	xhttpHost              string
	xPaddingBytes          string
	xhttpDownload          *parsedXHTTPDownload
	clientXMux             *XHTTPXMuxSettings
	transitXMux            *XHTTPXMuxSettings
	tcpKeepAlive           *int
	tcpKeepAliveIdle       *int
	tcpFastOpen            *bool
	acceptProxyProtocol    *bool
	wsPath                 string
	wsHost                 string
	grpcServiceName        string
	httpUpgradePath        string
	httpUpgradeHost        string
	clientInbounds         []parsedClientInbound
	haDefaultPort          int
	haSendProxyV2          bool
	transitPort            int
	transitTransport       string
	transitWSPath          string
	transitGRPCServiceName string
	domainStrategy         string
	blockPrivateIPs        string
	sniff                  *bool
	singboxExplicitInb     bool
}

func parseNodeCoreHints(n NodeConfig) (parsedNodeHints, error) {
	ct, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	hints := parsedNodeHints{
		coreType:      ct,
		securityMode:  SecurityModeReality,
		haDefaultPort: DefaultPublicPort,
	}
	if ct == CoreTypeNone {
		return hints, nil
	}
	raw := strings.TrimSpace(n.CoreConfigJSON)
	if ct == CoreTypeHAProxy {
		return parseHAProxyCoreHints(raw, n.Name, hints)
	}
	if ct == CoreTypeSingbox {
		return parseSingboxCoreHints(n)
	}
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var xh rawXrayCoreHints
	if err := json.Unmarshal([]byte(raw), &xh); err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q invalid xray core_config_json: %w", n.Name, err)
	}
	if err := applyXrayCoreHints(&hints, xh, n.Name); err != nil {
		return parsedNodeHints{}, err
	}
	if err := applyNodeManagedTLSHints(n, &hints); err != nil {
		return parsedNodeHints{}, err
	}
	return hints, nil
}

func parseHAProxyCoreHints(raw, nodeName string, hints parsedNodeHints) (parsedNodeHints, error) {
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var ha rawHAProxyHints
	if err := json.Unmarshal([]byte(raw), &ha); err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q invalid haproxy core_config_json: %w", nodeName, err)
	}
	if ha.DefaultListenPort < 0 || ha.DefaultListenPort > 65535 {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q invalid default_listen_port %d", nodeName, ha.DefaultListenPort)
	}
	if ha.DefaultListenPort > 0 {
		hints.haDefaultPort = ha.DefaultListenPort
	}
	if ha.SendProxyV2 != nil {
		hints.haSendProxyV2 = *ha.SendProxyV2
	}
	return hints, nil
}

func applyXrayCoreHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.ClientTransport != "" {
		ct, err := NormalizeCoreClientTransport(xh.ClientTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.clientTransport = ct
	}
	for _, sid := range xh.ShortIDs {
		if err := validateShortID(sid); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	if len(xh.ShortIDs) > 0 {
		hints.shortIDs = append([]string(nil), xh.ShortIDs...)
	}
	if err := applyXrayCoreSecurityHints(hints, xh, nodeName); err != nil {
		return err
	}
	if err := applyXrayCoreStringHints(hints, xh, nodeName); err != nil {
		return err
	}
	inbounds, err := parseRawClientInbounds(xh.ClientInbounds, nodeName)
	if err != nil {
		return err
	}
	hints.clientInbounds = inbounds
	if err := applyXrayCoreDownloadHints(hints, xh.XHTTPDownload, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTuningHints(hints, xh, nodeName)
}

func applyXrayCoreSecurityHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := NormalizeSecurityMode(xh.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.securityMode = secMode

	if xh.TLSSNI != "" {
		if err := ValidateTLSSNI(xh.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.tlsSNI = strings.ToLower(xh.TLSSNI)
	}
	alpn, err := NormalizeTLSALPN(xh.TLSALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.tlsALPN = alpn
	if xh.TLSRejectUnknownSNI != nil {
		hints.tlsRejectUnknownSNI = *xh.TLSRejectUnknownSNI
	}
	if err := applyXrayCoreTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreNoneAndCDNHints(hints, xh, nodeName)
}

func applyXrayCoreTLSSourceAndPaths(hints *parsedNodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := NormalizeTLSCertSource(xh.TLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.tlsCertSource = certSource
	acmeChallenge, err := NormalizeTLSACMEChallenge(xh.TLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.tlsACMEChallenge = acmeChallenge

	if xh.TLSCertFile != "" {
		if err := ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.tlsCertFile = xh.TLSCertFile
	}
	if xh.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.tlsKeyFile = xh.TLSKeyFile
	}
	if secMode == SecurityModeTLS && certSource == TLSCertSourceCustom {
		if err := ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if err := ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	return nil
}

func applyNodeManagedTLSHints(n NodeConfig, hints *parsedNodeHints) error {
	if hints.securityMode == SecurityModeTLS && hints.tlsCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.tlsSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", n.Name, err)
		}
		hints.tlsCertFile = certPath
		hints.tlsKeyFile = keyPath
		hints.tlsSNI = domain
	}
	for i := range hints.clientInbounds {
		inb := &hints.clientInbounds[i]
		if inb.securityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(inb.tlsCertSource, inb.tlsCertFile, inb.tlsKeyFile, hints.tlsCertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, inb.tlsSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", n.Name, inb.tag, err)
		}
		inb.tlsCertSource = TLSCertSourceManagedACME
		inb.tlsCertFile = certPath
		inb.tlsKeyFile = keyPath
		inb.tlsSNI = domain
	}
	return nil
}

func applyXrayCoreNoneAndCDNHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.NoneListenAddr != "" || hints.securityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(xh.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.noneListenAddr = listen
	}
	if xh.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(xh.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.cdnHost = addr
		hints.cdnHostIsIP = isIP
	}
	if err := ValidateExplicitPort(xh.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.cdnPort = xh.CDNPort
	return nil
}

func applyXrayCoreDownloadHints(hints *parsedNodeHints, raw *rawXHTTPDownloadHints, nodeName string) error {
	if raw == nil || !raw.Enabled {
		return nil
	}
	parsed, err := parseXHTTPDownloadHints(raw)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.xhttpDownload = parsed
	return nil
}

func parseXHTTPDownloadHints(raw *rawXHTTPDownloadHints) (*parsedXHTTPDownload, error) {
	targetMode, err := NormalizeXHTTPDownloadTargetMode(raw.TargetMode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateExplicitPort(raw.Port, "xhttp_download.port"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	alpn, err := NormalizeTLSALPN(raw.ALPN)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	fp, err := NormalizeFingerprint(raw.Fingerprint)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateTLSSNI(raw.SNI, "xhttp_download.sni"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateHTTPHostHeader(raw.XHTTPHost, "xhttp_download.xhttp_host"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateXHTTPPath(raw.XHTTPPath, "xhttp_download.xhttp_path"); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	xmode, err := NormalizeXHTTPMode(raw.XHTTPMode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out := &parsedXHTTPDownload{
		enabled:     true,
		targetMode:  targetMode,
		nodeID:      raw.NodeID,
		port:        raw.Port,
		sni:         strings.ToLower(raw.SNI),
		alpn:        alpn,
		fingerprint: fp,
		xhttpHost:   strings.ToLower(raw.XHTTPHost),
		xhttpPath:   raw.XHTTPPath,
		xhttpMode:   xmode,
	}
	if err := validateXHTTPDownloadTargetAndSecurity(out, raw); err != nil {
		return nil, err
	}
	return out, nil
}

func validateXHTTPDownloadTargetAndSecurity(out *parsedXHTTPDownload, raw *rawXHTTPDownloadHints) error {
	if err := validateXHTTPDownloadSecurityParams(out, raw); err != nil {
		return err
	}
	if out.targetMode == XHTTPDownloadTargetNode {
		if out.nodeID <= 0 {
			return fmt.Errorf("%w: node_id must be positive when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		if strings.TrimSpace(raw.Address) != "" {
			return fmt.Errorf("%w: address must be empty when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		return nil
	}
	if out.nodeID != 0 {
		return fmt.Errorf("%w: node_id must be omitted when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetExplicit)
	}
	addr, isIP, err := ValidatePublicEndpointAddress(raw.Address, "xhttp_download.address")
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out.address = addr
	out.addressIsIP = isIP
	if out.security == SecurityModeTLS && isIP && out.sni == "" && out.xhttpHost == "" {
		return fmt.Errorf("%w: tls downloadSettings with an IP address requires explicit sni or xhttp_host", errInvalidXHTTPDownload)
	}
	return nil
}

func validateXHTTPDownloadSecurityParams(out *parsedXHTTPDownload, raw *rawXHTTPDownloadHints) error {
	if raw.Security != "" || out.targetMode == XHTTPDownloadTargetExplicit {
		sec, err := NormalizeXHTTPDownloadSecurity(raw.Security)
		if err != nil {
			return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
		}
		out.security = sec
	}
	if err := ValidateRealityPublicKey(raw.RealityPublicKey, "xhttp_download.reality_public_key"); err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	if err := ValidateShortID(raw.RealityShortID); err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	spx, err := NormalizeSpiderX(raw.RealitySpiderX)
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out.realityPublicKey = raw.RealityPublicKey
	out.realityShortID = raw.RealityShortID
	out.realitySpiderX = spx
	return nil
}

func applyXrayCoreStringHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(xh.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.fingerprint = fp
	}
	if xh.SpiderX != "" {
		spx, err := NormalizeSpiderX(xh.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.spiderX = spx
	}
	hints.xhttpPath = xh.XHTTPPath
	hints.xhttpMode = xh.XHTTPMode
	if xh.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(xh.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.xhttpHost = strings.ToLower(xh.XHTTPHost)
	}
	hints.xPaddingBytes = xh.XPaddingBytes
	hints.wsPath = xh.WSPath
	hints.wsHost = xh.WSHost
	hints.grpcServiceName = xh.GRPCServiceName
	hints.httpUpgradePath = xh.HTTPUpgradePath
	hints.httpUpgradeHost = xh.HTTPUpgradeHost
	return nil
}

func applyXrayCoreTuningHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.XMux != nil {
		xm, err := NormalizeXHTTPXMux(xh.XMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.clientXMux = xm
	}
	if xh.TransitXMux != nil {
		xm, err := NormalizeXHTTPXMux(xh.TransitXMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitXMux = xm
	}
	if xh.Sockopt != nil {
		if err := ValidateTransitTCPKeepAliveInterval(xh.Sockopt.TCPKeepAliveInterval); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if xh.Sockopt.TCPKeepAliveIdle != nil && (*xh.Sockopt.TCPKeepAliveIdle < 0 || *xh.Sockopt.TCPKeepAliveIdle > maxTransitTCPKeepAliveSec) {
			return fmt.Errorf("xray: node %q invalid tcp_keep_alive_idle %d", nodeName, *xh.Sockopt.TCPKeepAliveIdle)
		}
		hints.tcpKeepAlive = xh.Sockopt.TCPKeepAliveInterval
		hints.tcpKeepAliveIdle = xh.Sockopt.TCPKeepAliveIdle
		hints.tcpFastOpen = xh.Sockopt.TCPFastOpen
		hints.acceptProxyProtocol = xh.Sockopt.AcceptProxyProtocol
	}
	return nil
}
