package topology

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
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
	DefaultListenPort int    `json:"default_listen_port"`
	SendProxyV2       *bool  `json:"send_proxy_v2"`
	SNIRoutingMode    string `json:"sni_routing_mode"`
}

type ParsedXHTTPDownload struct {
	Enabled          bool
	TargetMode       string
	NodeID           int64
	Address          string
	AddressIsIP      bool
	Port             int
	Security         string
	SNI              string
	ALPN             []string
	Fingerprint      string
	RealityPublicKey string
	RealityShortID   string
	RealitySpiderX   string
	XHTTPHost        string
	XHTTPPath        string
	XHTTPMode        string
}

type NodeHints struct {
	CoreType                string
	ClientTransport         string
	SecurityMode            string
	TLSCertSource           string
	TLSACMEChallenge        string
	TLSCertFile             string
	TLSKeyFile              string
	TLSSNI                  string
	TLSALPN                 []string
	TLSRejectUnknownSNI     bool
	NoneListenAddr          string
	CDNHost                 string
	CDNHostIsIP             bool
	CDNPort                 int
	ShortIDs                []string
	Fingerprint             string
	SpiderX                 string
	XHTTPPath               string
	XHTTPMode               string
	XHTTPHost               string
	XPaddingBytes           string
	XHTTPDownload           *ParsedXHTTPDownload
	ClientXMux              *XHTTPXMuxSettings
	TransitXMux             *XHTTPXMuxSettings
	TCPKeepAlive            *int
	TCPKeepAliveIdle        *int
	TCPFastOpen             *bool
	AcceptProxyProtocol     *bool
	WSPath                  string
	WSHost                  string
	GRPCServiceName         string
	HTTPUpgradePath         string
	HTTPUpgradeHost         string
	ClientInbounds          []ParsedClientInbound
	TransitInbounds         []ParsedTransitInbound
	HADefaultPort           int
	HASendProxyV2           bool
	HASNIRoutingMode        string
	ExitSNIMux              *bool
	DirectPort              int
	RealitySNI              string
	TransitPort             int
	TransitTransport        string
	TransitSecurityMode     string
	TransitTLSCertSource    string
	TransitTLSACMEChallenge string
	TransitTLSCertFile      string
	TransitTLSKeyFile       string
	TransitSNI              string
	TransitALPN             []string
	TransitNoneListenAddr   string
	TransitCDNHost          string
	TransitCDNHostIsIP      bool
	TransitCDNPort          int
	TransitXHTTPPath        string
	TransitXHTTPMode        string
	TransitXHTTPHost        string
	TransitWSPath           string
	TransitWSHost           string
	TransitGRPCServiceName  string
	TransitHTTPUpgradePath  string
	TransitHTTPUpgradeHost  string
	DomainStrategy          string
	BlockPrivateIPs         string
	Sniff                   *bool
	PrimaryInboundEnabled   bool
	SingboxExplicitInb      bool
}

func ParseNodeCoreHints(n NodeConfig) (NodeHints, error) {
	ct, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return NodeHints{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	hints := NodeHints{
		CoreType:              ct,
		SecurityMode:          SecurityModeReality,
		TransitSecurityMode:   SecurityModeReality,
		HADefaultPort:         DefaultPublicPort,
		HASNIRoutingMode:      SNIRoutingAuto,
		PrimaryInboundEnabled: true,
	}
	if ct == CoreTypeNone {
		return hints, nil
	}
	raw := strings.TrimSpace(n.CoreConfigJSON)
	if ct == CoreTypeHAProxy {
		return parseHAProxyCoreHints(raw, n.Name, hints)
	}
	if parser, ok := getCoreNodeParser(ct); ok {
		return parser.ParseHints(n)
	}
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var xh rawXrayCoreHints
	if err := json.Unmarshal([]byte(raw), &xh); err != nil {
		return NodeHints{}, fmt.Errorf("xray: node %q invalid xray core_config_json: %w", n.Name, err)
	}
	if err := applyXrayCoreHints(&hints, xh, n.Name); err != nil {
		return NodeHints{}, err
	}
	if err := ApplyNodeManagedTLSHints(n, &hints); err != nil {
		return NodeHints{}, err
	}
	return hints, nil
}

func parseHAProxyCoreHints(raw, nodeName string, hints NodeHints) (NodeHints, error) {
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var ha rawHAProxyHints
	if err := json.Unmarshal([]byte(raw), &ha); err != nil {
		return NodeHints{}, fmt.Errorf("xray: node %q invalid haproxy core_config_json: %w", nodeName, err)
	}
	if ha.DefaultListenPort < 0 || ha.DefaultListenPort > 65535 {
		return NodeHints{}, fmt.Errorf("xray: node %q invalid default_listen_port %d", nodeName, ha.DefaultListenPort)
	}
	if ha.DefaultListenPort > 0 {
		hints.HADefaultPort = ha.DefaultListenPort
	}
	if ha.SendProxyV2 != nil {
		hints.HASendProxyV2 = *ha.SendProxyV2
	}
	switch strings.ToLower(strings.TrimSpace(ha.SNIRoutingMode)) {
	case "", SNIRoutingAuto:
		hints.HASNIRoutingMode = SNIRoutingAuto
	case SNIRoutingAlways:
		hints.HASNIRoutingMode = SNIRoutingAlways
	case SNIRoutingOff:
		hints.HASNIRoutingMode = SNIRoutingOff
	default:
		return NodeHints{}, fmt.Errorf("xray: node %q unsupported sni_routing_mode %q", nodeName, ha.SNIRoutingMode)
	}
	return hints, nil
}

func applyXrayCoreEntryAndShortIDHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.PrimaryInboundEnabled != nil {
		hints.PrimaryInboundEnabled = *xh.PrimaryInboundEnabled
	}
	if xh.ExitSNIMux != nil {
		v := *xh.ExitSNIMux
		hints.ExitSNIMux = &v
	}
	if xh.DirectPort != 0 {
		if err := ValidateExplicitPort(xh.DirectPort, "direct_port"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.DirectPort = xh.DirectPort
	}
	if sni := strings.TrimSpace(xh.RealitySNI); sni != "" {
		hints.RealitySNI = sni
	}
	for _, sid := range xh.ShortIDs {
		if err := ValidateShortID(sid); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	if len(xh.ShortIDs) > 0 {
		hints.ShortIDs = append([]string(nil), xh.ShortIDs...)
	}
	return nil
}

func applyXrayCoreHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if err := applyXrayCoreEntryAndShortIDHints(hints, xh, nodeName); err != nil {
		return err
	}
	if xh.ClientTransport != "" {
		ct, err := NormalizeCoreClientTransport(xh.ClientTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.ClientTransport = ct
	}
	if err := applyXrayCoreTransitHints(hints, xh, nodeName); err != nil {
		return err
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
	hints.ClientInbounds = inbounds
	transitInbounds, err := parseRawTransitInbounds(xh.TransitInbounds, nodeName)
	if err != nil {
		return err
	}
	hints.TransitInbounds = transitInbounds
	if err := applyXrayCoreDownloadHints(hints, xh.XHTTPDownload, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTuningHints(hints, xh, nodeName)
}

func applyXrayCoreTransitHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitPort != 0 {
		if err := ValidateExplicitPort(xh.TransitPort, "transit_port"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitPort = xh.TransitPort
	}
	if xh.TransitTransport != "" {
		tt, err := NormalizeCoreTransitTransport(xh.TransitTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitTransport = tt
	}
	if err := applyXrayCoreTransitSecurityHints(hints, xh, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitTransportParams(hints, xh, nodeName)
}

func applyXrayCoreTransitSecurityHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := NormalizeSecurityMode(xh.TransitSecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_security_mode: %w", nodeName, err)
	}
	hints.TransitSecurityMode = secMode

	if xh.TransitSNI != "" {
		if err := ValidateTLSSNI(xh.TransitSNI, "transit_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitSNI = strings.ToLower(xh.TransitSNI)
	}
	alpn, err := NormalizeTLSALPN(xh.TransitALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_alpn: %w", nodeName, err)
	}
	hints.TransitALPN = alpn

	if err := applyXrayCoreTransitTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitNoneAndCDN(hints, xh, secMode, nodeName)
}

func applyXrayCoreTransitTLSSourceAndPaths(hints *NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := NormalizeTLSCertSource(xh.TransitTLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_cert_source: %w", nodeName, err)
	}
	hints.TransitTLSCertSource = certSource

	acmeChallenge, err := NormalizeTLSACMEChallenge(xh.TransitTLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_acme_challenge: %w", nodeName, err)
	}
	hints.TransitTLSACMEChallenge = acmeChallenge

	if xh.TransitTLSCertFile != "" {
		if err := ValidateLocalFilePath(xh.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitTLSCertFile = xh.TransitTLSCertFile
	}
	if xh.TransitTLSKeyFile != "" {
		if err := ValidateLocalFilePath(xh.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitTLSKeyFile = xh.TransitTLSKeyFile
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

func applyXrayCoreTransitNoneAndCDN(hints *NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	if xh.TransitNoneListenAddr != "" && secMode != SecurityModeNone {
		return fmt.Errorf("xray: node %q: transit_none_listen_addr is only allowed with transit_security_mode %q", nodeName, SecurityModeNone)
	}
	if xh.TransitNoneListenAddr != "" || secMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(xh.TransitNoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_none_listen_addr: %w", nodeName, err)
		}
		hints.TransitNoneListenAddr = listen
	}
	if xh.TransitCDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(xh.TransitCDNHost, "transit_cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitCDNHost = addr
		hints.TransitCDNHostIsIP = isIP
	}
	if err := ValidateExplicitPort(xh.TransitCDNPort, "transit_cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TransitCDNPort = xh.TransitCDNPort
	return nil
}

func applyXrayCoreTransitTransportParams(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if err := applyXrayCoreTransitXHTTPAndWS(hints, xh, nodeName); err != nil {
		return err
	}
	if xh.TransitGRPCServiceName != "" {
		svc := strings.TrimSpace(xh.TransitGRPCServiceName)
		if svc == "" || ContainsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: node %q: invalid transit_grpc_service_name %q", nodeName, xh.TransitGRPCServiceName)
		}
		hints.TransitGRPCServiceName = svc
	}
	if xh.TransitHTTPUpgradePath != "" {
		if err := ValidateXHTTPPath(xh.TransitHTTPUpgradePath, "transit_httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitHTTPUpgradePath = xh.TransitHTTPUpgradePath
	}
	if xh.TransitHTTPUpgradeHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitHTTPUpgradeHost, "transit_httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitHTTPUpgradeHost = strings.ToLower(xh.TransitHTTPUpgradeHost)
	}
	return nil
}

func applyXrayCoreTransitXHTTPAndWS(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitXHTTPPath != "" {
		if err := ValidateXHTTPPath(xh.TransitXHTTPPath, "transit_xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitXHTTPPath = xh.TransitXHTTPPath
	}
	if xh.TransitXHTTPMode != "" {
		mode, err := NormalizeXHTTPMode(xh.TransitXHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitXHTTPMode = mode
	}
	if xh.TransitXHTTPHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitXHTTPHost, "transit_xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitXHTTPHost = strings.ToLower(xh.TransitXHTTPHost)
	}
	if xh.TransitWSPath != "" {
		if err := ValidateXHTTPPath(xh.TransitWSPath, "transit_ws_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitWSPath = xh.TransitWSPath
	}
	if xh.TransitWSHost != "" {
		if err := ValidateHTTPHostHeader(xh.TransitWSHost, "transit_ws_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitWSHost = strings.ToLower(xh.TransitWSHost)
	}
	return nil
}

func applyXrayCoreSecurityHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := NormalizeSecurityMode(xh.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.SecurityMode = secMode

	if xh.TLSSNI != "" {
		if err := ValidateTLSSNI(xh.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLSSNI = strings.ToLower(xh.TLSSNI)
	}
	alpn, err := NormalizeTLSALPN(xh.TLSALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLSALPN = alpn
	if xh.TLSRejectUnknownSNI != nil {
		hints.TLSRejectUnknownSNI = *xh.TLSRejectUnknownSNI
	}
	if err := applyXrayCoreTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreNoneAndCDNHints(hints, xh, nodeName)
}

func applyXrayCoreTLSSourceAndPaths(hints *NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := NormalizeTLSCertSource(xh.TLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLSCertSource = certSource
	acmeChallenge, err := NormalizeTLSACMEChallenge(xh.TLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLSACMEChallenge = acmeChallenge

	if xh.TLSCertFile != "" {
		if err := ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLSCertFile = xh.TLSCertFile
	}
	if xh.TLSKeyFile != "" {
		if err := ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLSKeyFile = xh.TLSKeyFile
	}
	if hints.PrimaryInboundEnabled && secMode == SecurityModeTLS && certSource == TLSCertSourceCustom {
		if err := ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if err := ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	return nil
}

func ApplyNodeManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	if hints.PrimaryInboundEnabled && hints.SecurityMode == SecurityModeTLS && hints.TLSCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", n.Name, err)
		}
		hints.TLSCertFile = certPath
		hints.TLSKeyFile = keyPath
		hints.TLSSNI = domain
	}
	if hints.TransitSecurityMode == SecurityModeTLS && hints.TransitTLSCertSource == TLSCertSourceManagedACME {
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, hints.TransitSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q transit: %w", n.Name, err)
		}
		hints.TransitTLSCertFile = certPath
		hints.TransitTLSKeyFile = keyPath
		hints.TransitSNI = domain
	}
	if err := applyClientInboundsManagedTLSHints(n, hints); err != nil {
		return err
	}
	return applyTransitInboundsManagedTLSHints(n, hints)
}

func applyClientInboundsManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	for i := range hints.ClientInbounds {
		inb := &hints.ClientInbounds[i]
		if inb.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, hints.TLSCertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, inb.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q client_inbound %q: %w", n.Name, inb.Tag, err)
		}
		inb.TLSCertSource = TLSCertSourceManagedACME
		inb.TLSCertFile = certPath
		inb.TLSKeyFile = keyPath
		inb.TLSSNI = domain
	}
	return nil
}

func applyTransitInboundsManagedTLSHints(n NodeConfig, hints *NodeHints) error {
	for i := range hints.TransitInbounds {
		tin := &hints.TransitInbounds[i]
		if tin.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, hints.TransitTLSCertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		certPath, keyPath, domain, err := ResolveManagedTLSCertPaths(n.TLSCertsDir, tin.TLSSNI, n.PublicDomain)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_inbound %q: %w", n.Name, tin.Tag, err)
		}
		tin.TLSCertSource = TLSCertSourceManagedACME
		tin.TLSCertFile = certPath
		tin.TLSKeyFile = keyPath
		tin.TLSSNI = domain
	}
	return nil
}

func applyXrayCoreNoneAndCDNHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.NoneListenAddr != "" || hints.SecurityMode == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(xh.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.NoneListenAddr = listen
	}
	if xh.CDNHost != "" {
		addr, isIP, err := ValidatePublicEndpointAddress(xh.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.CDNHost = addr
		hints.CDNHostIsIP = isIP
	}
	if err := ValidateExplicitPort(xh.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.CDNPort = xh.CDNPort
	return nil
}

func applyXrayCoreDownloadHints(hints *NodeHints, raw *rawXHTTPDownloadHints, nodeName string) error {
	if raw == nil || !raw.Enabled {
		return nil
	}
	parsed, err := parseXHTTPDownloadHints(raw)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.XHTTPDownload = parsed
	return nil
}

func parseXHTTPDownloadHints(raw *rawXHTTPDownloadHints) (*ParsedXHTTPDownload, error) {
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
	out := &ParsedXHTTPDownload{
		Enabled:     true,
		TargetMode:  targetMode,
		NodeID:      raw.NodeID,
		Port:        raw.Port,
		SNI:         strings.ToLower(raw.SNI),
		ALPN:        alpn,
		Fingerprint: fp,
		XHTTPHost:   strings.ToLower(raw.XHTTPHost),
		XHTTPPath:   raw.XHTTPPath,
		XHTTPMode:   xmode,
	}
	if err := validateXHTTPDownloadTargetAndSecurity(out, raw); err != nil {
		return nil, err
	}
	return out, nil
}

func validateXHTTPDownloadTargetAndSecurity(out *ParsedXHTTPDownload, raw *rawXHTTPDownloadHints) error {
	if err := validateXHTTPDownloadSecurityParams(out, raw); err != nil {
		return err
	}
	if out.TargetMode == XHTTPDownloadTargetNode {
		if out.NodeID <= 0 {
			return fmt.Errorf("%w: node_id must be positive when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		if strings.TrimSpace(raw.Address) != "" {
			return fmt.Errorf("%w: address must be empty when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetNode)
		}
		return nil
	}
	if out.NodeID != 0 {
		return fmt.Errorf("%w: node_id must be omitted when target_mode is %q", errInvalidXHTTPDownload, XHTTPDownloadTargetExplicit)
	}
	addr, isIP, err := ValidatePublicEndpointAddress(raw.Address, "xhttp_download.address")
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
	}
	out.Address = addr
	out.AddressIsIP = isIP
	if out.Security == SecurityModeTLS && isIP && out.SNI == "" && out.XHTTPHost == "" {
		return fmt.Errorf("%w: tls downloadSettings with an IP address requires explicit sni or xhttp_host", errInvalidXHTTPDownload)
	}
	return nil
}

func validateXHTTPDownloadSecurityParams(out *ParsedXHTTPDownload, raw *rawXHTTPDownloadHints) error {
	if raw.Security != "" || out.TargetMode == XHTTPDownloadTargetExplicit {
		sec, err := NormalizeXHTTPDownloadSecurity(raw.Security)
		if err != nil {
			return fmt.Errorf("%w: %w", errInvalidXHTTPDownload, err)
		}
		out.Security = sec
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
	out.RealityPublicKey = raw.RealityPublicKey
	out.RealityShortID = raw.RealityShortID
	out.RealitySpiderX = spx
	return nil
}

func applyXrayCoreStringHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.ClientFingerprint != "" {
		fp, err := NormalizeFingerprint(xh.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Fingerprint = fp
	}
	if xh.SpiderX != "" {
		spx, err := NormalizeSpiderX(xh.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.SpiderX = spx
	}
	hints.XHTTPPath = xh.XHTTPPath
	hints.XHTTPMode = xh.XHTTPMode
	if xh.XHTTPHost != "" {
		if err := ValidateHTTPHostHeader(xh.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.XHTTPHost = strings.ToLower(xh.XHTTPHost)
	}
	hints.XPaddingBytes = xh.XPaddingBytes
	hints.WSPath = xh.WSPath
	hints.WSHost = xh.WSHost
	hints.GRPCServiceName = xh.GRPCServiceName
	hints.HTTPUpgradePath = xh.HTTPUpgradePath
	hints.HTTPUpgradeHost = xh.HTTPUpgradeHost
	return nil
}

func applyXrayCoreTuningHints(hints *NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.XMux != nil {
		xm, err := NormalizeXHTTPXMux(xh.XMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.ClientXMux = xm
	}
	if xh.TransitXMux != nil {
		xm, err := NormalizeXHTTPXMux(xh.TransitXMux.toSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TransitXMux = xm
	}
	if xh.Sockopt != nil {
		if err := ValidateTransitTCPKeepAliveInterval(xh.Sockopt.TCPKeepAliveInterval); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if xh.Sockopt.TCPKeepAliveIdle != nil && (*xh.Sockopt.TCPKeepAliveIdle < 0 || *xh.Sockopt.TCPKeepAliveIdle > maxTransitTCPKeepAliveSec) {
			return fmt.Errorf("xray: node %q invalid tcp_keep_alive_idle %d", nodeName, *xh.Sockopt.TCPKeepAliveIdle)
		}
		hints.TCPKeepAlive = xh.Sockopt.TCPKeepAliveInterval
		hints.TCPKeepAliveIdle = xh.Sockopt.TCPKeepAliveIdle
		hints.TCPFastOpen = xh.Sockopt.TCPFastOpen
		hints.AcceptProxyProtocol = xh.Sockopt.AcceptProxyProtocol
	}
	return nil
}

// CoreNodeParser parses core-specific JSON hints and validates core-specific node fields
// during single-pass cluster topology compilation. Core drivers register their parser so
// internal/topology remains completely decoupled from driver packages.
type CoreNodeParser interface {
	ParseHints(n NodeConfig) (NodeHints, error)
	ValidateNode(vn CompiledNode) (CompiledNode, error)
}

var (
	coreNodeParsersMu sync.RWMutex
	coreNodeParsers   = map[string]CoreNodeParser{}
)

// RegisterCoreNodeParser registers a core-specific topology node parser (e.g. "singbox").
func RegisterCoreNodeParser(coreType string, parser CoreNodeParser) {
	if parser == nil {
		return
	}
	ct := strings.ToLower(strings.TrimSpace(coreType))
	if ct == "" {
		return
	}
	coreNodeParsersMu.Lock()
	coreNodeParsers[ct] = parser
	coreNodeParsersMu.Unlock()
}

func getCoreNodeParser(coreType string) (CoreNodeParser, bool) {
	coreNodeParsersMu.RLock()
	p, ok := coreNodeParsers[strings.ToLower(strings.TrimSpace(coreType))]
	coreNodeParsersMu.RUnlock()
	return p, ok
}
