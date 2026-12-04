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
	ClientTransport   string           `json:"client_transport"`
	TransitTransport  string           `json:"transit_transport"`
	RealityMode       string           `json:"reality_mode"`
	RealitySNI        string           `json:"reality_sni"`
	RealityDest       string           `json:"reality_dest"`
	CoverTLSPort      int              `json:"cover_tls_port"`
	ExitSNIMux        *bool            `json:"exit_sni_mux"`
	DirectPort        int              `json:"direct_port"`
	TransitPort       int              `json:"transit_port"`
	ShortIDs          []string         `json:"short_ids"`
	ClientFingerprint string           `json:"client_fingerprint"`
	SpiderX           string           `json:"spider_x"`
	XHTTPPath         string           `json:"xhttp_path"`
	XHTTPMode         string           `json:"xhttp_mode"`
	XPaddingBytes     string           `json:"x_padding_bytes"`
	XMux              *rawXMuxHints    `json:"xmux"`
	TransitXMux       *rawXMuxHints    `json:"transit_xmux"`
	Sockopt           *rawSockoptHints `json:"sockopt"`
	DomainStrategy    string           `json:"domain_strategy"`
	BlockPrivateIPs   string           `json:"block_private_ips"`
	WSPath            string           `json:"ws_path"`
	WSHost            string           `json:"ws_host"`
	GRPCServiceName   string           `json:"grpc_service_name"`
	HTTPUpgradePath   string           `json:"httpupgrade_path"`
	HTTPUpgradeHost   string           `json:"httpupgrade_host"`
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

type parsedNodeHints struct {
	coreType            string
	clientTransport     string
	shortIDs            []string
	fingerprint         string
	spiderX             string
	xhttpPath           string
	xhttpMode           string
	xPaddingBytes       string
	clientXMux          *XHTTPXMuxSettings
	transitXMux         *XHTTPXMuxSettings
	tcpKeepAlive        *int
	tcpKeepAliveIdle    *int
	tcpFastOpen         *bool
	acceptProxyProtocol *bool
	wsPath              string
	wsHost              string
	grpcServiceName     string
	httpUpgradePath     string
	httpUpgradeHost     string
	haDefaultPort       int
	haSendProxyV2       bool
}

func parseNodeCoreHints(n NodeConfig) (parsedNodeHints, error) {
	ct, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	hints := parsedNodeHints{
		coreType:      ct,
		haDefaultPort: DefaultPublicPort,
	}
	if ct == CoreTypeNone {
		return hints, nil
	}
	raw := strings.TrimSpace(n.CoreConfigJSON)
	if ct == CoreTypeHAProxy {
		if raw == "" || raw == "{}" {
			return hints, nil
		}
		var ha rawHAProxyHints
		if err := json.Unmarshal([]byte(raw), &ha); err != nil {
			return parsedNodeHints{}, fmt.Errorf("xray: node %q invalid haproxy core_config_json: %w", n.Name, err)
		}
		if ha.DefaultListenPort < 0 || ha.DefaultListenPort > 65535 {
			return parsedNodeHints{}, fmt.Errorf("xray: node %q invalid default_listen_port %d", n.Name, ha.DefaultListenPort)
		}
		if ha.DefaultListenPort > 0 {
			hints.haDefaultPort = ha.DefaultListenPort
		}
		if ha.SendProxyV2 != nil {
			hints.haSendProxyV2 = *ha.SendProxyV2
		}
		return hints, nil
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
	if err := applyXrayCoreStringHints(hints, xh, nodeName); err != nil {
		return err
	}
	return applyXrayCoreTuningHints(hints, xh, nodeName)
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
