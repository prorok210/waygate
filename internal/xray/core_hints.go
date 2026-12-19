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
	ClientTransport         string                   `json:"client_transport"`
	TransitTransport        string                   `json:"transit_transport"`
	TransitSecurityMode     string                   `json:"transit_security_mode"`
	TransitTLSCertSource    string                   `json:"transit_tls_cert_source"`
	TransitTLSACMEChallenge string                   `json:"transit_tls_acme_challenge"`
	TransitTLSCertFile      string                   `json:"transit_tls_cert_file"`
	TransitTLSKeyFile       string                   `json:"transit_tls_key_file"`
	TransitSNI              string                   `json:"transit_sni"`
	TransitALPN             []string                 `json:"transit_alpn"`
	TransitNoneListenAddr   string                   `json:"transit_none_listen_addr"`
	TransitCDNHost          string                   `json:"transit_cdn_host"`
	TransitCDNPort          int                      `json:"transit_cdn_port"`
	TransitXHTTPPath        string                   `json:"transit_xhttp_path"`
	TransitXHTTPMode        string                   `json:"transit_xhttp_mode"`
	TransitXHTTPHost        string                   `json:"transit_xhttp_host"`
	TransitWSPath           string                   `json:"transit_ws_path"`
	TransitWSHost           string                   `json:"transit_ws_host"`
	TransitGRPCServiceName  string                   `json:"transit_grpc_service_name"`
	TransitHTTPUpgradePath  string                   `json:"transit_httpupgrade_path"`
	TransitHTTPUpgradeHost  string                   `json:"transit_httpupgrade_host"`
	SecurityMode            string                   `json:"security_mode"`
	TLSCertSource           string                   `json:"tls_cert_source"`
	TLSACMEChallenge        string                   `json:"tls_acme_challenge"`
	TLSCertFile             string                   `json:"tls_cert_file"`
	TLSKeyFile              string                   `json:"tls_key_file"`
	TLSSNI                  string                   `json:"tls_sni"`
	TLSALPN                 []string                 `json:"tls_alpn"`
	TLSRejectUnknownSNI     *bool                    `json:"tls_reject_unknown_sni"`
	NoneListenAddr          string                   `json:"none_listen_addr"`
	CDNHost                 string                   `json:"cdn_host"`
	CDNPort                 int                      `json:"cdn_port"`
	RealityMode             string                   `json:"reality_mode"`
	RealitySNI              string                   `json:"reality_sni"`
	RealityDest             string                   `json:"reality_dest"`
	CoverTLSPort            int                      `json:"cover_tls_port"`
	ExitSNIMux              *bool                    `json:"exit_sni_mux"`
	DirectPort              int                      `json:"direct_port"`
	TransitPort             int                      `json:"transit_port"`
	ShortIDs                []string                 `json:"short_ids"`
	ClientFingerprint       string                   `json:"client_fingerprint"`
	SpiderX                 string                   `json:"spider_x"`
	XHTTPPath               string                   `json:"xhttp_path"`
	XHTTPMode               string                   `json:"xhttp_mode"`
	XHTTPHost               string                   `json:"xhttp_host"`
	XPaddingBytes           string                   `json:"x_padding_bytes"`
	XHTTPDownload           *rawXHTTPDownloadHints   `json:"xhttp_download"`
	XMux                    *rawXMuxHints            `json:"xmux"`
	TransitXMux             *rawXMuxHints            `json:"transit_xmux"`
	Sockopt                 *rawSockoptHints         `json:"sockopt"`
	DomainStrategy          string                   `json:"domain_strategy"`
	BlockPrivateIPs         string                   `json:"block_private_ips"`
	WSPath                  string                   `json:"ws_path"`
	WSHost                  string                   `json:"ws_host"`
	GRPCServiceName         string                   `json:"grpc_service_name"`
	HTTPUpgradePath         string                   `json:"httpupgrade_path"`
	HTTPUpgradeHost         string                   `json:"httpupgrade_host"`
	PrimaryInboundEnabled   *bool                    `json:"primary_inbound_enabled"`
	ClientInbounds          []rawClientInboundHints  `json:"client_inbounds"`
	TransitInbounds         []rawTransitInboundHints `json:"transit_inbounds"`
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
	coreType                string
	clientTransport         string
	securityMode            string
	tlsCertSource           string
	tlsACMEChallenge        string
	tlsCertFile             string
	tlsKeyFile              string
	tlsSNI                  string
	tlsALPN                 []string
	tlsRejectUnknownSNI     bool
	noneListenAddr          string
	cdnHost                 string
	cdnHostIsIP             bool
	cdnPort                 int
	shortIDs                []string
	fingerprint             string
	spiderX                 string
	xhttpPath               string
	xhttpMode               string
	xhttpHost               string
	xPaddingBytes           string
	xhttpDownload           *parsedXHTTPDownload
	clientXMux              *XHTTPXMuxSettings
	transitXMux             *XHTTPXMuxSettings
	tcpKeepAlive            *int
	tcpKeepAliveIdle        *int
	tcpFastOpen             *bool
	acceptProxyProtocol     *bool
	wsPath                  string
	wsHost                  string
	grpcServiceName         string
	httpUpgradePath         string
	httpUpgradeHost         string
	clientInbounds          []parsedClientInbound
	transitInbounds         []parsedTransitInbound
	haDefaultPort           int
	haSendProxyV2           bool
	transitPort             int
	transitTransport        string
	transitSecurityMode     string
	transitTLSCertSource    string
	transitTLSACMEChallenge string
	transitTLSCertFile      string
	transitTLSKeyFile       string
	transitSNI              string
	transitALPN             []string
	transitNoneListenAddr   string
	transitCDNHost          string
	transitCDNHostIsIP      bool
	transitCDNPort          int
	transitXHTTPPath        string
	transitXHTTPMode        string
	transitXHTTPHost        string
	transitWSPath           string
	transitWSHost           string
	transitGRPCServiceName  string
	transitHTTPUpgradePath  string
	transitHTTPUpgradeHost  string
	domainStrategy          string
	blockPrivateIPs         string
	sniff                   *bool
	primaryInboundEnabled   bool
	singboxExplicitInb      bool
}

func parseNodeCoreHints(n NodeConfig) (parsedNodeHints, error) {
	ct, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	hints := parsedNodeHints{
		coreType:              ct,
		securityMode:          SecurityModeReality,
		transitSecurityMode:   SecurityModeReality,
		haDefaultPort:         DefaultPublicPort,
		primaryInboundEnabled: true,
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
	if xh.PrimaryInboundEnabled != nil {
		hints.primaryInboundEnabled = *xh.PrimaryInboundEnabled
	}
	if xh.ClientTransport != "" {
		ct, err := NormalizeCoreClientTransport(xh.ClientTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.clientTransport = ct
	}
	if err := applyXrayCoreTransitHints(hints, xh, nodeName); err != nil {
		return err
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
	transitInbounds, err := parseRawTransitInbounds(xh.TransitInbounds, nodeName)
	if err != nil {
		return err
	}
	hints.transitInbounds = transitInbounds
	if err := applyXrayCoreDownloadHints(hints, xh.XHTTPDownload, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTuningHints(hints, xh, nodeName)
}

func applyXrayCoreTransitHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitPort != 0 {
		if err := ValidateExplicitPort(xh.TransitPort, "transit_port"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitPort = xh.TransitPort
	}
	if xh.TransitTransport != "" {
		tt, err := NormalizeCoreTransitTransport(xh.TransitTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitTransport = tt
	}
	if err := applyXrayCoreTransitSecurityHints(hints, xh, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitTransportParams(hints, xh, nodeName)
}

func applyXrayCoreTransitSecurityHints(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := NormalizeSecurityMode(xh.TransitSecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_security_mode: %w", nodeName, err)
	}
	hints.transitSecurityMode = secMode

	if xh.TransitSNI != "" {
		if err := ValidateTLSSNI(xh.TransitSNI, "transit_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitSNI = strings.ToLower(xh.TransitSNI)
	}
	alpn, err := NormalizeTLSALPN(xh.TransitALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_alpn: %w", nodeName, err)
	}
	hints.transitALPN = alpn

	if err := applyXrayCoreTransitTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitNoneAndCDN(hints, xh, secMode, nodeName)
}

func applyXrayCoreTransitTLSSourceAndPaths(hints *parsedNodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := NormalizeTLSCertSource(xh.TransitTLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_cert_source: %w", nodeName, err)
	}
	hints.transitTLSCertSource = certSource

	acmeChallenge, err := NormalizeTLSACMEChallenge(xh.TransitTLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_acme_challenge: %w", nodeName, err)
	}
	hints.transitTLSACMEChallenge = acmeChallenge

	if xh.TransitTLSCertFile != "" {
		if err := ValidateLocalFilePath(xh.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitTLSCertFile = xh.TransitTLSCertFile
	}
	if xh.TransitTLSKeyFile != "" {
		if err := ValidateLocalFilePath(xh.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitTLSKeyFile = xh.TransitTLSKeyFile
	}
	if secMode == SecurityModeTLS && certSource == TLSCertSourceCustom {
		if err := ValidateLocalFilePath(xh.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if err := ValidateLocalFilePath(xh.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	return nil
}

func applyXrayCoreTransitNoneAndCDN(hints *parsedNodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	if xh.TransitNoneListenAddr != "" && secMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q: transit_none_listen_addr is only allowed with transit_security_mode %q", nodeName, SecurityModeNone)
	}
	if xh.TransitNoneListenAddr != "" || secMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(xh.TransitNoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_none_listen_addr: %w", nodeName, err)
		}
		hints.transitNoneListenAddr = listen
	}
	if xh.TransitCDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(xh.TransitCDNHost, "transit_cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitCDNHost = addr
		hints.transitCDNHostIsIP = isIP
	}
	if err := ValidateExplicitPort(xh.TransitCDNPort, "transit_cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.transitCDNPort = xh.TransitCDNPort
	return nil
}

func applyXrayCoreTransitTransportParams(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if err := applyXrayCoreTransitXHTTPAndWS(hints, xh, nodeName); err != nil {
		return err
	}
	if xh.TransitGRPCServiceName != "" {
		svc := strings.TrimSpace(xh.TransitGRPCServiceName)
		if svc == "" || containsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: node %q: invalid transit_grpc_service_name %q", nodeName, xh.TransitGRPCServiceName)
		}
		hints.transitGRPCServiceName = svc
	}
	if xh.TransitHTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(xh.TransitHTTPUpgradePath, "transit_httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitHTTPUpgradePath = xh.TransitHTTPUpgradePath
	}
	if xh.TransitHTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitHTTPUpgradeHost, "transit_httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitHTTPUpgradeHost = strings.ToLower(xh.TransitHTTPUpgradeHost)
	}
	return nil
}

func applyXrayCoreTransitXHTTPAndWS(hints *parsedNodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitXHTTPPath != "" {
		if err := ValidateXHTTPPath(xh.TransitXHTTPPath, "transit_xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitXHTTPPath = xh.TransitXHTTPPath
	}
	if xh.TransitXHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(xh.TransitXHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitXHTTPMode = mode
	}
	if xh.TransitXHTTPHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitXHTTPHost, "transit_xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitXHTTPHost = strings.ToLower(xh.TransitXHTTPHost)
	}
	if xh.TransitWSPath != "" {
		if err := ValidateXHTTPPath(xh.TransitWSPath, "transit_ws_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitWSPath = xh.TransitWSPath
	}
	if xh.TransitWSHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitWSHost, "transit_ws_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.transitWSHost = strings.ToLower(xh.TransitWSHost)
	}
	return nil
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
	if hints.primaryInboundEnabled && secMode == SecurityModeTLS && certSource == TLSCertSourceCustom {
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
	if hints.primaryInboundEnabled && hints.securityMode == SecurityModeTLS && hints.tlsCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.tlsSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", n.Name, err)
		}
		hints.tlsCertFile = certPath
		hints.tlsKeyFile = keyPath
		hints.tlsSNI = domain
	}
	if hints.transitSecurityMode == SecurityModeTLS && hints.transitTLSCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.transitSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q transit: %w", n.Name, err)
		}
		hints.transitTLSCertFile = certPath
		hints.transitTLSKeyFile = keyPath
		hints.transitSNI = domain
	}
	if err := applyClientInboundsManagedTLSHints(n, hints); err != nil {
		return err
	}
	return applyTransitInboundsManagedTLSHints(n, hints)
}

func applyClientInboundsManagedTLSHints(n NodeConfig, hints *parsedNodeHints) error {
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

func applyTransitInboundsManagedTLSHints(n NodeConfig, hints *parsedNodeHints) error {
	for i := range hints.transitInbounds {
		tin := &hints.transitInbounds[i]
		if tin.securityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(tin.tlsCertSource, tin.tlsCertFile, tin.tlsKeyFile, hints.transitTLSCertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, tin.tlsSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", n.Name, tin.tag, err)
		}
		tin.tlsCertSource = TLSCertSourceManagedACME
		tin.tlsCertFile = certPath
		tin.tlsKeyFile = keyPath
		tin.tlsSNI = domain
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
