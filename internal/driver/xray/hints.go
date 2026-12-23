package xray

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

type rawXrayCoreHints struct {
	ClientTransport         string                            `json:"client_transport"`
	TransitTransport        string                            `json:"transit_transport"`
	TransitSecurityMode     string                            `json:"transit_security_mode"`
	TransitTLSCertSource    string                            `json:"transit_tls_cert_source"`
	TransitTLSACMEChallenge string                            `json:"transit_tls_acme_challenge"`
	TransitTLSCertFile      string                            `json:"transit_tls_cert_file"`
	TransitTLSKeyFile       string                            `json:"transit_tls_key_file"`
	TransitSNI              string                            `json:"transit_sni"`
	TransitALPN             []string                          `json:"transit_alpn"`
	TransitNoneListenAddr   string                            `json:"transit_none_listen_addr"`
	TransitCDNHost          string                            `json:"transit_cdn_host"`
	TransitCDNPort          int                               `json:"transit_cdn_port"`
	TransitXHTTPPath        string                            `json:"transit_xhttp_path"`
	TransitXHTTPMode        string                            `json:"transit_xhttp_mode"`
	TransitXHTTPHost        string                            `json:"transit_xhttp_host"`
	TransitWSPath           string                            `json:"transit_ws_path"`
	TransitWSHost           string                            `json:"transit_ws_host"`
	TransitGRPCServiceName  string                            `json:"transit_grpc_service_name"`
	TransitHTTPUpgradePath  string                            `json:"transit_httpupgrade_path"`
	TransitHTTPUpgradeHost  string                            `json:"transit_httpupgrade_host"`
	SecurityMode            string                            `json:"security_mode"`
	TLSCertSource           string                            `json:"tls_cert_source"`
	TLSACMEChallenge        string                            `json:"tls_acme_challenge"`
	TLSCertFile             string                            `json:"tls_cert_file"`
	TLSKeyFile              string                            `json:"tls_key_file"`
	TLSSNI                  string                            `json:"tls_sni"`
	TLSALPN                 []string                          `json:"tls_alpn"`
	TLSRejectUnknownSNI     *bool                             `json:"tls_reject_unknown_sni"`
	NoneListenAddr          string                            `json:"none_listen_addr"`
	CDNHost                 string                            `json:"cdn_host"`
	CDNPort                 int                               `json:"cdn_port"`
	RealityMode             string                            `json:"reality_mode"`
	RealitySNI              string                            `json:"reality_sni"`
	RealityDest             string                            `json:"reality_dest"`
	CoverTLSPort            int                               `json:"cover_tls_port"`
	ExitSNIMux              *bool                             `json:"exit_sni_mux"`
	DirectPort              int                               `json:"direct_port"`
	TransitPort             int                               `json:"transit_port"`
	ShortIDs                []string                          `json:"short_ids"`
	ClientFingerprint       string                            `json:"client_fingerprint"`
	SpiderX                 string                            `json:"spider_x"`
	XHTTPPath               string                            `json:"xhttp_path"`
	XHTTPMode               string                            `json:"xhttp_mode"`
	XHTTPHost               string                            `json:"xhttp_host"`
	XPaddingBytes           string                            `json:"x_padding_bytes"`
	XHTTPDownload           *topology.RawXHTTPDownloadHints   `json:"xhttp_download"`
	XMux                    *topology.RawXMuxHints            `json:"xmux"`
	TransitXMux             *topology.RawXMuxHints            `json:"transit_xmux"`
	Sockopt                 *rawSockoptHints                  `json:"sockopt"`
	DomainStrategy          string                            `json:"domain_strategy"`
	BlockPrivateIPs         string                            `json:"block_private_ips"`
	WSPath                  string                            `json:"ws_path"`
	WSHost                  string                            `json:"ws_host"`
	GRPCServiceName         string                            `json:"grpc_service_name"`
	HTTPUpgradePath         string                            `json:"httpupgrade_path"`
	HTTPUpgradeHost         string                            `json:"httpupgrade_host"`
	PrimaryInboundEnabled   *bool                             `json:"primary_inbound_enabled"`
	ClientInbounds          []topology.RawClientInboundHints  `json:"client_inbounds"`
	TransitInbounds         []topology.RawTransitInboundHints `json:"transit_inbounds"`
}

type rawSockoptHints struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle"`
	TCPFastOpen          *bool `json:"tcp_fast_open"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol"`
}

func parseXrayCoreHints(n topology.NodeConfig) (topology.NodeHints, error) {
	hints := topology.NodeHints{
		CoreType:              topology.CoreTypeXray,
		SecurityMode:          topology.SecurityModeReality,
		PrimaryInboundEnabled: true,
		Transit: topology.NodeTransitHints{
			SecurityMode: topology.SecurityModeReality,
		},
		HAProxy: topology.HAProxyNodeHints{
			DefaultPort:    topology.DefaultPublicPort,
			SNIRoutingMode: topology.SNIRoutingAuto,
		},
	}
	raw := strings.TrimSpace(n.CoreConfigJSON)
	if raw == "" || raw == "{}" {
		return hints, nil
	}
	var xh rawXrayCoreHints
	if err := json.Unmarshal([]byte(raw), &xh); err != nil {
		return topology.NodeHints{}, fmt.Errorf("xray: node %q invalid xray core_config_json: %w", n.Name, err)
	}
	if err := applyXrayCoreHints(&hints, xh, n.Name); err != nil {
		return topology.NodeHints{}, err
	}
	if err := topology.ApplyNodeManagedTLSHints(n, &hints); err != nil {
		return topology.NodeHints{}, err
	}
	return hints, nil
}

func applyXrayCoreEntryAndShortIDHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.PrimaryInboundEnabled != nil {
		hints.PrimaryInboundEnabled = *xh.PrimaryInboundEnabled
	}
	if xh.ExitSNIMux != nil {
		v := *xh.ExitSNIMux
		hints.ExitSNIMux = &v
	}
	if xh.DirectPort != 0 {
		if err := topology.ValidateExplicitPort(xh.DirectPort, "direct_port"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.DirectPort = xh.DirectPort
	}
	if sni := strings.TrimSpace(xh.RealitySNI); sni != "" {
		hints.RealitySNI = sni
	}
	for _, sid := range xh.ShortIDs {
		if err := topology.ValidateShortID(sid); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	if len(xh.ShortIDs) > 0 {
		hints.ShortIDs = append([]string(nil), xh.ShortIDs...)
	}
	return nil
}

func applyXrayCoreHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if err := applyXrayCoreEntryAndShortIDHints(hints, xh, nodeName); err != nil {
		return err
	}
	if xh.ClientTransport != "" {
		ct, err := topology.NormalizeCoreClientTransport(xh.ClientTransport)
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
	inbounds, err := topology.ParseRawClientInbounds(xh.ClientInbounds, nodeName)
	if err != nil {
		return err
	}
	hints.ClientInbounds = inbounds
	transitInbounds, err := topology.ParseRawTransitInbounds(xh.TransitInbounds, nodeName)
	if err != nil {
		return err
	}
	hints.TransitInbounds = transitInbounds
	if err := applyXrayCoreDownloadHints(hints, xh.XHTTPDownload, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTuningHints(hints, xh, nodeName)
}

func applyXrayCoreTransitHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitPort != 0 {
		if err := topology.ValidateExplicitPort(xh.TransitPort, "transit_port"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.Port = xh.TransitPort
	}
	if xh.TransitTransport != "" {
		tt, err := topology.NormalizeCoreTransitTransport(xh.TransitTransport)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.Transport = tt
	}
	if err := applyXrayCoreTransitSecurityHints(hints, xh, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitTransportParams(hints, xh, nodeName)
}

func applyXrayCoreTransitSecurityHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := topology.NormalizeSecurityMode(xh.TransitSecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_security_mode: %w", nodeName, err)
	}
	hints.Transit.SecurityMode = secMode

	if xh.TransitSNI != "" {
		if err := topology.ValidateTLSSNI(xh.TransitSNI, "transit_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.TLS.SNI = strings.ToLower(xh.TransitSNI)
	}
	alpn, err := topology.NormalizeTLSALPN(xh.TransitALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_alpn: %w", nodeName, err)
	}
	hints.Transit.TLS.ALPN = alpn

	if err := applyXrayCoreTransitTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTransitNoneAndCDN(hints, xh, secMode, nodeName)
}

func applyXrayCoreTransitTLSSourceAndPaths(hints *topology.NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := topology.NormalizeTLSCertSource(xh.TransitTLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_cert_source: %w", nodeName, err)
	}
	hints.Transit.TLS.CertSource = certSource

	acmeChallenge, err := topology.NormalizeTLSACMEChallenge(xh.TransitTLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q transit_tls_acme_challenge: %w", nodeName, err)
	}
	hints.Transit.TLS.ACMEChallenge = acmeChallenge

	if xh.TransitTLSCertFile != "" {
		if err := topology.ValidateLocalFilePath(xh.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.TLS.CertFile = xh.TransitTLSCertFile
	}
	if xh.TransitTLSKeyFile != "" {
		if err := topology.ValidateLocalFilePath(xh.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.TLS.KeyFile = xh.TransitTLSKeyFile
	}
	if secMode == topology.SecurityModeTLS && certSource == topology.TLSCertSourceCustom {
		if err := topology.ValidateLocalFilePath(xh.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if err := topology.ValidateLocalFilePath(xh.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	return nil
}

func applyXrayCoreTransitNoneAndCDN(hints *topology.NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	if xh.TransitNoneListenAddr != "" && secMode != topology.SecurityModeNone {
		return fmt.Errorf("xray: node %q: transit_none_listen_addr is only allowed with transit_security_mode %q", nodeName, topology.SecurityModeNone)
	}
	if xh.TransitNoneListenAddr != "" || secMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(xh.TransitNoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q transit_none_listen_addr: %w", nodeName, err)
		}
		hints.Transit.TLS.NoneListenAddr = listen
	}
	if xh.TransitCDNHost != "" {
		addr, isIP, err := topology.ValidatePublicEndpointAddress(xh.TransitCDNHost, "transit_cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.TLS.CDNHost = addr
		hints.Transit.TLS.CDNHostIsIP = isIP
	}
	if err := topology.ValidateExplicitPort(xh.TransitCDNPort, "transit_cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.Transit.TLS.CDNPort = xh.TransitCDNPort
	return nil
}

func applyXrayCoreTransitTransportParams(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if err := applyXrayCoreTransitXHTTPAndWS(hints, xh, nodeName); err != nil {
		return err
	}
	if xh.TransitGRPCServiceName != "" {
		svc := strings.TrimSpace(xh.TransitGRPCServiceName)
		if svc == "" || topology.ContainsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: node %q: invalid transit_grpc_service_name %q", nodeName, xh.TransitGRPCServiceName)
		}
		hints.Transit.GRPCServiceName = svc
	}
	if xh.TransitHTTPUpgradePath != "" {
		if err := topology.ValidateXHTTPPath(xh.TransitHTTPUpgradePath, "transit_httpupgrade_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.HTTPUpgradePath = xh.TransitHTTPUpgradePath
	}
	if xh.TransitHTTPUpgradeHost != "" {
		if err := topology.ValidateHTTPHostHeader(xh.TransitHTTPUpgradeHost, "transit_httpupgrade_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.HTTPUpgradeHost = strings.ToLower(xh.TransitHTTPUpgradeHost)
	}
	return nil
}

func applyXrayCoreTransitXHTTPAndWS(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.TransitXHTTPPath != "" {
		if err := topology.ValidateXHTTPPath(xh.TransitXHTTPPath, "transit_xhttp_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.XHTTPPath = xh.TransitXHTTPPath
	}
	if xh.TransitXHTTPMode != "" {
		mode, err := topology.NormalizeXHTTPMode(xh.TransitXHTTPMode)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.XHTTPMode = mode
	}
	if xh.TransitXHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(xh.TransitXHTTPHost, "transit_xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.XHTTPHost = strings.ToLower(xh.TransitXHTTPHost)
	}
	if xh.TransitWSPath != "" {
		if err := topology.ValidateXHTTPPath(xh.TransitWSPath, "transit_ws_path"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.WSPath = xh.TransitWSPath
	}
	if xh.TransitWSHost != "" {
		if err := topology.ValidateHTTPHostHeader(xh.TransitWSHost, "transit_ws_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transit.WSHost = strings.ToLower(xh.TransitWSHost)
	}
	return nil
}

func applyXrayCoreSecurityHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	secMode, err := topology.NormalizeSecurityMode(xh.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.SecurityMode = secMode

	if xh.TLSSNI != "" {
		if err := topology.ValidateTLSSNI(xh.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLS.SNI = strings.ToLower(xh.TLSSNI)
	}
	alpn, err := topology.NormalizeTLSALPN(xh.TLSALPN)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLS.ALPN = alpn
	if xh.TLSRejectUnknownSNI != nil {
		hints.TLS.RejectUnknownSNI = *xh.TLSRejectUnknownSNI
	}
	if err := applyXrayCoreTLSSourceAndPaths(hints, xh, secMode, nodeName); err != nil {
		return err
	}
	return applyXrayCoreNoneAndCDNHints(hints, xh, nodeName)
}

func applyXrayCoreTLSSourceAndPaths(hints *topology.NodeHints, xh rawXrayCoreHints, secMode, nodeName string) error {
	certSource, err := topology.NormalizeTLSCertSource(xh.TLSCertSource)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLS.CertSource = certSource
	acmeChallenge, err := topology.NormalizeTLSACMEChallenge(xh.TLSACMEChallenge)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLS.ACMEChallenge = acmeChallenge

	if xh.TLSCertFile != "" {
		if err := topology.ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLS.CertFile = xh.TLSCertFile
	}
	if xh.TLSKeyFile != "" {
		if err := topology.ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLS.KeyFile = xh.TLSKeyFile
	}
	if hints.PrimaryInboundEnabled && secMode == topology.SecurityModeTLS && certSource == topology.TLSCertSourceCustom {
		if err := topology.ValidateLocalFilePath(xh.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if err := topology.ValidateLocalFilePath(xh.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
	}
	return nil
}

func applyXrayCoreNoneAndCDNHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.NoneListenAddr != "" || hints.SecurityMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(xh.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLS.NoneListenAddr = listen
	}
	if xh.CDNHost != "" {
		addr, isIP, err := topology.ValidatePublicEndpointAddress(xh.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.TLS.CDNHost = addr
		hints.TLS.CDNHostIsIP = isIP
	}
	if err := topology.ValidateExplicitPort(xh.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.TLS.CDNPort = xh.CDNPort
	return nil
}

func applyXrayCoreDownloadHints(hints *topology.NodeHints, raw *topology.RawXHTTPDownloadHints, nodeName string) error {
	if raw == nil || !raw.Enabled {
		return nil
	}
	parsed, err := topology.ParseXHTTPDownloadHints(raw)
	if err != nil {
		return fmt.Errorf("xray: node %q: %w", nodeName, err)
	}
	hints.Transport.XHTTPDownload = parsed
	return nil
}

func applyXrayCoreStringHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.ClientFingerprint != "" {
		fp, err := topology.NormalizeFingerprint(xh.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Fingerprint = fp
	}
	if xh.SpiderX != "" {
		spx, err := topology.NormalizeSpiderX(xh.SpiderX)
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.SpiderX = spx
	}
	hints.Transport.XHTTPPath = xh.XHTTPPath
	hints.Transport.XHTTPMode = xh.XHTTPMode
	if xh.XHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(xh.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transport.XHTTPHost = strings.ToLower(xh.XHTTPHost)
	}
	hints.Transport.XPaddingBytes = xh.XPaddingBytes
	hints.Transport.WSPath = xh.WSPath
	hints.Transport.WSHost = xh.WSHost
	hints.Transport.GRPCServiceName = xh.GRPCServiceName
	hints.Transport.HTTPUpgradePath = xh.HTTPUpgradePath
	hints.Transport.HTTPUpgradeHost = xh.HTTPUpgradeHost
	return nil
}

func applyXrayCoreTuningHints(hints *topology.NodeHints, xh rawXrayCoreHints, nodeName string) error {
	if xh.XMux != nil {
		xm, err := topology.NormalizeXHTTPXMux(xh.XMux.ToSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transport.ClientXMux = xm
	}
	if xh.TransitXMux != nil {
		xm, err := topology.NormalizeXHTTPXMux(xh.TransitXMux.ToSettings())
		if err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		hints.Transport.TransitXMux = xm
	}
	if xh.Sockopt != nil {
		if err := topology.ValidateTransitTCPKeepAliveInterval(xh.Sockopt.TCPKeepAliveInterval); err != nil {
			return fmt.Errorf("xray: node %q: %w", nodeName, err)
		}
		if xh.Sockopt.TCPKeepAliveIdle != nil && (*xh.Sockopt.TCPKeepAliveIdle < 0 || *xh.Sockopt.TCPKeepAliveIdle > topology.MaxTransitTCPKeepAliveSec) {
			return fmt.Errorf("xray: node %q invalid tcp_keep_alive_idle %d", nodeName, *xh.Sockopt.TCPKeepAliveIdle)
		}
		hints.Sockopt.TCPKeepAlive = xh.Sockopt.TCPKeepAliveInterval
		hints.Sockopt.TCPKeepAliveIdle = xh.Sockopt.TCPKeepAliveIdle
		hints.Sockopt.TCPFastOpen = xh.Sockopt.TCPFastOpen
		hints.Sockopt.AcceptProxyProtocol = xh.Sockopt.AcceptProxyProtocol
	}
	return nil
}

func validateXrayNodeFields(vn topology.CompiledNode) (topology.CompiledNode, error) {
	n := vn.Cfg
	hints := vn.Hints
	ct, tt, err := resolveValidatedXrayTransports(n, hints)
	if err != nil {
		return topology.CompiledNode{}, err
	}
	fp, spx, err := resolveValidatedXrayClientParams(n, hints)
	if err != nil {
		return topology.CompiledNode{}, err
	}
	secMode := topology.FirstNonEmpty(hints.SecurityMode, topology.SecurityModeReality)
	tSecMode := topology.FirstNonEmpty(hints.Transit.SecurityMode, topology.SecurityModeReality)
	if err := validateXrayNodeSecurityCombos(n.Name, ct, tt, secMode, tSecMode, hints.Transport.XHTTPDownload, hints.PrimaryInboundEnabled); err != nil {
		return topology.CompiledNode{}, err
	}
	vn.SecurityMode = secMode
	vn.ClientTransport = ct
	vn.TransitTransport = tt
	vn.TransitSecurityMode = tSecMode
	vn.Fingerprint = fp
	vn.SpiderX = spx
	return validateXrayNodePolicyFields(vn)
}

func resolveValidatedXrayTransports(n topology.NodeConfig, hints topology.NodeHints) (ct, tt string, err error) {
	ct, err = topology.NormalizeClientTransport(n.ClientTransport)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.ClientTransport != "" {
		ct = hints.ClientTransport
	}
	tt, err = topology.NormalizeTransitTransport(n.TransitTransport)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.Transit.Transport != "" {
		tt = hints.Transit.Transport
	}
	return ct, tt, nil
}

func resolveValidatedXrayClientParams(n topology.NodeConfig, hints topology.NodeHints) (fp, spx string, err error) {
	fp, err = topology.NormalizeFingerprint(n.Fingerprint)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.Fingerprint != "" {
		fp = hints.Fingerprint
	}
	spx, err = topology.NormalizeSpiderX(n.SpiderX)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.SpiderX != "" {
		spx = hints.SpiderX
	}
	return fp, spx, nil
}

func validateXrayNodeSecurityCombos(
	nodeName, ct, tt, secMode, tSecMode string,
	dl *topology.ParsedXHTTPDownload,
	primaryEnabled bool,
) error {
	if primaryEnabled && secMode == topology.SecurityModeNone && ct == topology.ClientTransportVision {
		return fmt.Errorf("xray: node %q cannot use client_transport %q with security_mode %q", nodeName, ct, secMode)
	}
	if tSecMode == topology.SecurityModeNone && tt == topology.TransitTransportVision {
		return fmt.Errorf("xray: node %q cannot use transit_transport %q with transit_security_mode %q", nodeName, tt, tSecMode)
	}
	if primaryEnabled && dl != nil && dl.Enabled && ct != topology.ClientTransportXHTTP {
		return fmt.Errorf("xray: node %q xhttp_download requires client_transport %q (got %q)", nodeName, topology.ClientTransportXHTTP, ct)
	}
	return nil
}

func validateXrayNodePolicyFields(vn topology.CompiledNode) (topology.CompiledNode, error) {
	n := vn.Cfg
	hints := vn.Hints
	ds, err := topology.NormalizeDomainStrategy(n.DomainStrategy)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	sm, err := topology.NormalizeSniffingMode(n.SniffingMode)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	sdo, err := topology.NormalizeSniffingDestOverride(n.SniffingDestOverride)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	bpi, err := topology.NormalizeBlockPrivateIPs(n.BlockPrivateIPs)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	xmux, err := topology.NormalizeXHTTPXMux(n.TransitXHTTPXMux)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.Transport.TransitXMux != nil {
		xmux = hints.Transport.TransitXMux
	}
	if err := topology.ValidateTransitTCPKeepAliveInterval(n.TransitTCPKeepAliveInterval); err != nil {
		return topology.CompiledNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	var kaPtr *int
	if n.TransitTCPKeepAliveInterval != nil {
		v := *n.TransitTCPKeepAliveInterval
		kaPtr = &v
	} else if hints.Sockopt.TCPKeepAlive != nil {
		v := *hints.Sockopt.TCPKeepAlive
		kaPtr = &v
	}
	vn.DomainStrategy = ds
	vn.SniffingMode = sm
	vn.SniffingDestOverride = sdo
	vn.BlockPrivateIPs = bpi
	vn.TransitXMux = xmux
	vn.TransitKeepAlive = kaPtr
	return vn, nil
}

type topologyNodeParser struct{}

func (topologyNodeParser) ParseHints(n topology.NodeConfig) (topology.NodeHints, error) {
	return parseXrayCoreHints(n)
}

func (topologyNodeParser) ValidateNode(vn topology.CompiledNode) (topology.CompiledNode, error) {
	return validateXrayNodeFields(vn)
}

// NewTopologyNodeParser returns the Xray CoreNodeParser for explicit injection
// into topology compilation without package init() registration.
func NewTopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}

// NewParserResolver returns a topology.CoreNodeParserResolver resolving only CoreTypeXray.
func NewParserResolver() topology.CoreNodeParserResolver {
	return func(coreType string) (topology.CoreNodeParser, bool) {
		ct := strings.ToLower(strings.TrimSpace(coreType))
		if ct == "" || ct == topology.CoreTypeXray {
			return topologyNodeParser{}, true
		}
		return nil, false
	}
}

// TopologyNodeParser supplies the Xray CoreNodeParser via core.TopologyNodeParserProvider.
func (d *Driver) TopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}
