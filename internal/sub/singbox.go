package sub

import (
	"encoding/json"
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
	Tag     string `json:"tag"`
	Address string `json:"address"`
	Detour  string `json:"detour"`
}

type singBoxDNSRule struct {
	Outbound string `json:"outbound"`
	Server   string `json:"server"`
}

type singBoxRoute struct {
	Rules               []singBoxRouteRule `json:"rules"`
	Final               string             `json:"final"`
	AutoDetectInterface bool               `json:"auto_detect_interface"`
}

type singBoxRouteRule struct {
	IPISPrivate bool   `json:"ip_is_private,omitempty"`
	Outbound    string `json:"outbound"`
}

const (
	singBoxSelectorTag = "Waygate"
	singBoxURLTestTag  = "Auto"
	singBoxDirectTag   = "direct"
	singBoxBlockTag    = "block"
	singBoxProbeURL    = "https://www.gstatic.com/generate_204"
)

// RenderSingBox renders a valid sing-box JSON configuration for an active profile.
func RenderSingBox(p *Profile) ([]byte, error) {
	return RenderSingBoxAt(p, time.Now())
}

// RenderSingBoxAt renders a valid sing-box JSON configuration evaluated at time now.
func RenderSingBoxAt(p *Profile, now time.Time) ([]byte, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
	}

	reserved := map[string]struct{}{
		singBoxSelectorTag: {},
		singBoxURLTestTag:  {},
		singBoxDirectTag:   {},
		singBoxBlockTag:    {},
	}
	tags := deduplicateTags(eps, reserved)

	outbounds := make([]singBoxMap, 0, len(eps)+4)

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
			transport := singBoxMap{
				"type": "http",
				"path": ep.xhttpPath,
			}
			if ep.sni != "" {
				transport["host"] = []string{ep.sni}
			}

			outbounds = append(outbounds, singBoxMap{
				"type":            "vless",
				"tag":             tags[i],
				"server":          ep.host,
				"server_port":     ep.port,
				"uuid":            p.VLESSUUID,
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
				"transport": transport,
			})
		}
	} else {
		outbounds = append(outbounds, singBoxMap{
			"type":      "selector",
			"tag":       singBoxSelectorTag,
			"outbounds": []string{singBoxDirectTag},
			"default":   singBoxDirectTag,
		})
	}

	outbounds = append(outbounds,
		singBoxMap{
			"type": "direct",
			"tag":  singBoxDirectTag,
		},
		singBoxMap{
			"type": "block",
			"tag":  singBoxBlockTag,
		},
	)

	cfg := singBoxConfig{
		Log: singBoxLog{
			Level:     "warn",
			Timestamp: true,
		},
		DNS: singBoxDNS{
			Servers: []singBoxDNSServer{
				{
					Tag:     "remote",
					Address: "https://1.1.1.1/dns-query",
					Detour:  singBoxSelectorTag,
				},
				{
					Tag:     "local",
					Address: "local",
					Detour:  singBoxDirectTag,
				},
			},
			Rules: []singBoxDNSRule{
				{
					Outbound: "any",
					Server:   "local",
				},
			},
			Final:    "remote",
			Strategy: "prefer_ipv4",
		},
		Inbounds: []singBoxMap{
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
					IPISPrivate: true,
					Outbound:    singBoxDirectTag,
				},
			},
			Final:               singBoxSelectorTag,
			AutoDetectInterface: true,
		},
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
