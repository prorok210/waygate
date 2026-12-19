package sub

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type singBoxConfig struct {
	Log       singBoxLog   `json:"log"`
	DNS       singBoxDNS   `json:"dns"`
	Inbounds  []singBoxMap `json:"inbounds"`
	Outbounds []singBoxMap `json:"outbounds"`
	Route     singBoxRoute `json:"route"`
}

type singBoxMap map[string]any

type singBoxLog struct {
	Level     string `json:"level"`
	Timestamp bool   `json:"timestamp"`
}

type singBoxDNS struct {
	Servers  []singBoxDNSServer `json:"servers"`
	Rules    []singBoxDNSRule   `json:"rules"`
	Final    string             `json:"final"`
	Strategy string             `json:"strategy"`
}

type singBoxDNSServer struct {
	Tag    string `json:"tag"`
	Type   string `json:"type"`
	Server string `json:"server,omitempty"`
	Detour string `json:"detour,omitempty"`
}

type singBoxDNSRule struct {
	Action string `json:"action,omitempty"`
	Server string `json:"server,omitempty"`
}

type singBoxRoute struct {
	Rules                 []singBoxRouteRule `json:"rules"`
	Final                 string             `json:"final"`
	AutoDetectInterface   bool               `json:"auto_detect_interface"`
	DefaultDomainResolver string             `json:"default_domain_resolver"`
}

type singBoxRouteRule struct {
	Protocol    string `json:"protocol,omitempty"`
	IPISPrivate bool   `json:"ip_is_private,omitempty"`
	Action      string `json:"action,omitempty"`
	Outbound    string `json:"outbound,omitempty"`
}

const (
	singBoxSelectorTag      = "Waygate"
	singBoxURLTestTag       = "Auto"
	singBoxDirectTag        = "direct"
	singBoxReservedBlockTag = "block"
	singBoxDNSRemoteTag     = "remote"
	singBoxDNSLocalTag      = "local"
	singBoxProbeURL         = "https://www.gstatic.com/generate_204"
)

// RenderSingBox renders a valid sing-box 1.12+ JSON configuration for an active profile.
func RenderSingBox(p *Profile) ([]byte, error) {
	return RenderSingBoxAt(p, time.Now())
}

// RenderSingBoxAt renders a valid sing-box 1.12+ JSON configuration evaluated at time now.
func RenderSingBoxAt(p *Profile, now time.Time) ([]byte, error) {
	return RenderSingBoxWithOptions(p, now, RenderOptions{})
}

// RenderSingBoxWithOptions renders a valid sing-box 1.12+ JSON configuration with
// optional client template overrides evaluated at time now.
func RenderSingBoxWithOptions(p *Profile, now time.Time, opts RenderOptions) ([]byte, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
	}

	effOpts := effectiveRenderOptions(p, opts)
	var tplMap map[string]any
	if effOpts.SingboxTemplate != "" {
		tplMap, err = parseAndValidateJSONTemplate(effOpts.SingboxTemplate, singboxAllowedTopKeys, "outbounds")
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
	}

	reserved := map[string]struct{}{
		singBoxSelectorTag:      {},
		singBoxURLTestTag:       {},
		singBoxDirectTag:        {},
		singBoxReservedBlockTag: {},
	}
	tags := deduplicateTags(eps, reserved)
	outbounds := buildSingBoxOutbounds(p.VLESSUUID, eps, tags)
	cfg := buildSingBoxConfig(outbounds)

	if tplMap == nil {
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(data, '\n'), nil
	}

	merged, err := mergeSingBoxTemplate(cfg, outbounds, tplMap)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func mergeSingBoxTemplate(cfg singBoxConfig, outbounds []singBoxMap, tplMap map[string]any) (map[string]any, error) {
	rawBase, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var baseMap map[string]any
	if err := json.Unmarshal(rawBase, &baseMap); err != nil {
		return nil, err
	}
	override := make(map[string]any, len(tplMap))
	for k, v := range tplMap {
		if k == "outbounds" {
			continue
		}
		override[k] = v
	}
	merged := deepMergeMaps(baseMap, override)
	merged["outbounds"] = outbounds
	return merged, nil
}

func buildSingBoxOutbounds(vlessUUID string, eps []normalizedEndpoint, tags []string) []singBoxMap {
	outbounds := make([]singBoxMap, 0, len(eps)+3)
	if len(eps) > 0 {
		selectorOutbounds := make([]string, 0, len(tags)+2)
		selectorOutbounds = append(selectorOutbounds, singBoxURLTestTag)
		selectorOutbounds = append(selectorOutbounds, tags...)
		selectorOutbounds = append(selectorOutbounds, singBoxDirectTag)

		outbounds = append(outbounds, singBoxMap{
			"type":      "selector",
			"tag":       singBoxSelectorTag,
			"outbounds": selectorOutbounds,
			"default":   singBoxURLTestTag,
		})

		urltestOutbounds := make([]string, len(tags))
		copy(urltestOutbounds, tags)
		outbounds = append(outbounds, singBoxMap{
			"type":      "urltest",
			"tag":       singBoxURLTestTag,
			"outbounds": urltestOutbounds,
			"url":       singBoxProbeURL,
			"interval":  "5m",
			"tolerance": 50,
		})

		for i, ep := range eps {
			uuid := ep.clientUUID
			if uuid == "" {
				uuid = vlessUUID
			}
			outbounds = append(outbounds, buildSingBoxEndpointOutbound(tags[i], uuid, ep))
		}
	} else {
		outbounds = append(outbounds, singBoxMap{
			"type":      "selector",
			"tag":       singBoxSelectorTag,
			"outbounds": []string{singBoxDirectTag},
			"default":   singBoxDirectTag,
		})
	}

	outbounds = append(outbounds, singBoxMap{
		"type": "direct",
		"tag":  singBoxDirectTag,
	})
	return outbounds
}

func buildSingBoxEndpointOutbound(tag, vlessUUID string, ep normalizedEndpoint) singBoxMap {
	switch ep.protocol {
	case ProtocolHysteria2:
		return buildSingBoxHysteria2Outbound(tag, vlessUUID, ep)
	case ProtocolTUIC:
		return buildSingBoxTUICOutbound(tag, vlessUUID, ep)
	case ProtocolAnyTLS:
		return buildSingBoxAnyTLSOutbound(tag, vlessUUID, ep)
	default:
		return buildSingBoxVLESSOutbound(tag, vlessUUID, ep)
	}
}

func buildSingBoxHysteria2Outbound(tag, fallbackSecret string, ep normalizedEndpoint) singBoxMap {
	secret := ep.password
	if secret == "" {
		secret = fallbackSecret
	}
	ob := singBoxMap{
		"type":     ProtocolHysteria2,
		"tag":      tag,
		"server":   ep.host,
		"password": secret,
	}
	if ep.portHopping != "" {
		ob["server_ports"] = []string{strings.ReplaceAll(ep.portHopping, "-", ":")}
	} else {
		ob["server_port"] = ep.port
	}
	if ep.upMbps > 0 {
		ob["up_mbps"] = ep.upMbps
	}
	if ep.downMbps > 0 {
		ob["down_mbps"] = ep.downMbps
	}
	if ep.obfs == "salamander" && ep.obfsPassword != "" {
		ob["obfs"] = singBoxMap{
			"type":     "salamander",
			"password": ep.obfsPassword,
		}
	}
	if tlsObj := buildSingBoxTLS(ep); tlsObj != nil {
		ob["tls"] = tlsObj
	}
	return ob
}

func buildSingBoxTUICOutbound(tag, vlessUUID string, ep normalizedEndpoint) singBoxMap {
	secret := ep.password
	if secret == "" {
		secret = vlessUUID
	}
	ob := singBoxMap{
		"type":        ProtocolTUIC,
		"tag":         tag,
		"server":      ep.host,
		"server_port": ep.port,
		"uuid":        vlessUUID,
		"password":    secret,
	}
	if ep.congestionControl != "" {
		ob["congestion_control"] = ep.congestionControl
	}
	if ep.udpRelayMode != "" {
		ob["udp_relay_mode"] = ep.udpRelayMode
	}
	if ep.zeroRTTHandshake {
		ob["zero_rtt_handshake"] = true
	}
	if tlsObj := buildSingBoxTLS(ep); tlsObj != nil {
		ob["tls"] = tlsObj
	}
	return ob
}

func buildSingBoxAnyTLSOutbound(tag, fallbackSecret string, ep normalizedEndpoint) singBoxMap {
	secret := ep.password
	if secret == "" {
		secret = fallbackSecret
	}
	ob := singBoxMap{
		"type":        ProtocolAnyTLS,
		"tag":         tag,
		"server":      ep.host,
		"server_port": ep.port,
		"password":    secret,
	}
	if ep.idleSessionCheckInterval != "" {
		ob["idle_session_check_interval"] = ep.idleSessionCheckInterval
	}
	if ep.idleSessionTimeout != "" {
		ob["idle_session_timeout"] = ep.idleSessionTimeout
	}
	if ep.minIdleSession > 0 {
		ob["min_idle_session"] = ep.minIdleSession
	}
	if tlsObj := buildSingBoxTLS(ep); tlsObj != nil {
		ob["tls"] = tlsObj
	}
	return ob
}

func buildSingBoxVLESSOutbound(tag, vlessUUID string, ep normalizedEndpoint) singBoxMap {
	ob := singBoxMap{
		"type":            ep.protocol,
		"tag":             tag,
		"server":          ep.host,
		"server_port":     ep.port,
		"uuid":            vlessUUID,
		"packet_encoding": "xudp",
	}
	if tlsObj := buildSingBoxTLS(ep); tlsObj != nil {
		ob["tls"] = tlsObj
	}
	if ep.sockopt != nil {
		if ep.sockopt.TCPFastOpen != nil {
			ob["tcp_fast_open"] = *ep.sockopt.TCPFastOpen
		}
		if ep.sockopt.TCPMptcp != nil {
			ob["tcp_multi_path"] = *ep.sockopt.TCPMptcp
		}
	}
	applySingBoxTransport(ob, ep)
	return ob
}

func buildSingBoxTLS(ep normalizedEndpoint) singBoxMap {
	switch ep.security {
	case SecurityNone:
		return nil
	case SecurityTLS:
		tls := singBoxMap{
			"enabled": true,
		}
		if ep.supportsUTLS() && ep.fingerprint != "" {
			tls["utls"] = singBoxMap{
				"enabled":     true,
				"fingerprint": ep.fingerprint,
			}
		}
		if ep.sni != "" {
			tls["server_name"] = ep.sni
		}
		if len(ep.alpn) > 0 {
			tls["alpn"] = ep.alpn
		}
		if ep.tlsInsecure {
			tls["insecure"] = true
		}
		return tls
	default:
		tls := singBoxMap{
			"enabled":     true,
			"server_name": ep.sni,
			"utls": singBoxMap{
				"enabled":     true,
				"fingerprint": ep.fingerprint,
			},
			"reality": singBoxMap{
				"enabled":    true,
				"public_key": ep.publicKey,
				"short_id":   ep.shortID,
			},
		}
		if len(ep.alpn) > 0 {
			tls["alpn"] = ep.alpn
		}
		return tls
	}
}

func buildSingBoxConfig(outbounds []singBoxMap) singBoxConfig {
	return singBoxConfig{
		Log: singBoxLog{
			Level:     "warn",
			Timestamp: true,
		},
		DNS: singBoxDNS{
			Servers: []singBoxDNSServer{
				{
					Tag:    singBoxDNSRemoteTag,
					Type:   "https",
					Server: "1.1.1.1",
					Detour: singBoxSelectorTag,
				},
				{
					Tag:  singBoxDNSLocalTag,
					Type: "local",
				},
			},
			Rules:    []singBoxDNSRule{},
			Final:    singBoxDNSRemoteTag,
			Strategy: "prefer_ipv4",
		},
		Inbounds: []singBoxMap{
			{
				"type":         "tun",
				"tag":          "tun-in",
				"address":      []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
				"auto_route":   true,
				"strict_route": true,
			},
			{
				"type":        "mixed",
				"tag":         "mixed-in",
				"listen":      "127.0.0.1",
				"listen_port": 2080,
			},
		},
		Outbounds: outbounds,
		Route: singBoxRoute{
			Rules: []singBoxRouteRule{
				{
					Action: "sniff",
				},
				{
					Protocol: "dns",
					Action:   "hijack-dns",
				},
				{
					Protocol: "bittorrent",
					Action:   "reject",
				},
				{
					IPISPrivate: true,
					Outbound:    singBoxDirectTag,
				},
			},
			Final:                 singBoxSelectorTag,
			AutoDetectInterface:   true,
			DefaultDomainResolver: singBoxDNSLocalTag,
		},
	}
}

func applySingBoxTransport(ob singBoxMap, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		// Plain TCP VLESS + REALITY uses XTLS Vision flow and omits transport.
		if ep.flow != "" {
			ob["flow"] = ep.flow
		}

	case TransportWS:
		transport := singBoxMap{
			"type": "ws",
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			transport["headers"] = singBoxMap{
				"Host": host,
			}
		}
		ob["transport"] = transport

	case TransportHTTPUpgrade:
		transport := singBoxMap{
			"type": "httpupgrade",
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			transport["host"] = host
		}
		ob["transport"] = transport

	case TransportGRPC:
		ob["transport"] = singBoxMap{
			"type":         "grpc",
			"service_name": ep.effectiveGRPCServiceName(),
		}

	case TransportHTTP, TransportXHTTP:
		// Upstream sing-box does not natively implement Xray's xhttp/splithttp wire
		// protocol. For "http" endpoints this emits the native HTTP transport; for
		// "xhttp" endpoints it preserves schema-valid output while the HTTP handler
		// emits X-Waygate-Format-Warning (or rejects with 422 in strict mode).
		transport := singBoxMap{
			"type": "http",
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			transport["host"] = []string{host}
		}
		ob["transport"] = transport
	}
}
