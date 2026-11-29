package sub

import (
	"encoding/json"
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
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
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

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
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
			outbounds = append(outbounds, buildSingBoxVLESSOutbound(tags[i], uuid, ep))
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

func buildSingBoxVLESSOutbound(tag, vlessUUID string, ep normalizedEndpoint) singBoxMap {
	ob := singBoxMap{
		"type":            "vless",
		"tag":             tag,
		"server":          ep.host,
		"server_port":     ep.port,
		"uuid":            vlessUUID,
		"packet_encoding": "xudp",
		"tls": singBoxMap{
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
		},
	}
	applySingBoxTransport(ob, ep)
	return ob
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
		ob["flow"] = ep.flow

	case TransportWS:
		transport := singBoxMap{
			"type": "ws",
			"path": ep.xhttpPath,
		}
		if ep.sni != "" {
			transport["headers"] = singBoxMap{
				"Host": ep.sni,
			}
		}
		ob["transport"] = transport

	case TransportGRPC:
		serviceName := strings.TrimPrefix(ep.xhttpPath, "/")
		if serviceName == "" {
			serviceName = "grpc"
		}
		ob["transport"] = singBoxMap{
			"type":         "grpc",
			"service_name": serviceName,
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
		if ep.sni != "" {
			transport["host"] = []string{ep.sni}
		}
		ob["transport"] = transport
	}
}
