package sub

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// JSONDeepLink describes a client deep-link entry in JSON subscription metadata.
type JSONDeepLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// JSONMirrorEntry describes a single mirror subscription URL and its client deep links.
type JSONMirrorEntry struct {
	URL       string         `json:"url"`
	DeepLinks []JSONDeepLink `json:"deep_links,omitempty"`
}

// JSONPayload represents the sanitized read-only ?format=json metadata response.
type JSONPayload struct {
	Title             string            `json:"title"`
	Subtitle          string            `json:"subtitle"`
	SupportURL        string            `json:"support_url"`
	Announcement      string            `json:"announcement"`
	Username          string            `json:"username"`
	OwnerDisplayName  string            `json:"owner_display_name"`
	SubscriptionName  string            `json:"subscription_name"`
	Status            string            `json:"status"`
	IsActive          bool              `json:"is_active"`
	TrafficUsedBytes  int64             `json:"traffic_used_bytes"`
	TrafficLimitBytes int64             `json:"traffic_limit_bytes"`
	ExpireAt          *time.Time        `json:"expire_at"`
	SubscriptionURL   string            `json:"subscription_url,omitempty"`
	MirrorURLs        []string          `json:"mirror_urls,omitempty"`
	Mirrors           []JSONMirrorEntry `json:"mirrors,omitempty"`
	Formats           *HTMLFormatLinks  `json:"formats,omitempty"`
	DeepLinks         []JSONDeepLink    `json:"deep_links,omitempty"`
	Endpoints         []string          `json:"endpoints,omitempty"`
	DefaultLang       string            `json:"default_lang"`
	DefaultTheme      string            `json:"default_theme"`
	EnabledApps       []string          `json:"enabled_apps"`
}

// RenderJSON renders sanitized read-only subscription metadata as JSON at time.Now().
func RenderJSON(p *Profile) ([]byte, error) {
	return RenderJSONAt(p, time.Now())
}

// RenderJSONAt renders sanitized read-only subscription metadata as JSON at time now.
// When the profile is inactive, subscription_url, formats, deep_links, and endpoints are omitted.
func RenderJSONAt(p *Profile, now time.Time) ([]byte, error) {
	if p == nil {
		return nil, ErrInvalidProfile
	}
	pageCfg, err := effectivePageConfig(p)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}

	status := EffectiveStatus(p, now)
	isActive := status == StatusActive
	title := effectivePageTitle(p, pageCfg)

	var expireAt *time.Time
	if p.ExpireAt != nil && !p.ExpireAt.IsZero() {
		utc := p.ExpireAt.UTC()
		expireAt = &utc
	}

	used := nonNegativeInt64(p.TrafficUsedBytes)
	limit := nonNegativeInt64(p.TrafficLimitBytes)

	payload := JSONPayload{
		Title:             title,
		Subtitle:          pageCfg.Subtitle,
		SupportURL:        pageCfg.SupportURL,
		Announcement:      pageCfg.Announcement,
		Username:          p.Username,
		OwnerDisplayName:  p.OwnerDisplayName,
		SubscriptionName:  p.SubscriptionName,
		Status:            string(status),
		IsActive:          isActive,
		TrafficUsedBytes:  used,
		TrafficLimitBytes: limit,
		ExpireAt:          expireAt,
		DefaultLang:       pageCfg.DefaultLang,
		DefaultTheme:      pageCfg.DefaultTheme,
		EnabledApps:       append([]string(nil), pageCfg.EnabledApps...),
	}

	if isActive {
		if err := populateActiveJSONPayload(&payload, p, title, pageCfg.EnabledApps, now); err != nil {
			return nil, err
		}
	}

	out, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func populateActiveJSONPayload(payload *JSONPayload, p *Profile, title string, enabledApps []string, now time.Time) error {
	formats := defaultHTMLFormatLinks()
	payload.Formats = &formats

	if p.SubscriptionURL != "" {
		cleanURL, err := validateSubscriptionURL(p.SubscriptionURL)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
		payload.SubscriptionURL = cleanURL
		payload.DeepLinks = toJSONDeepLinks(buildClientDeepLinks(cleanURL, title, enabledApps))
	}

	if len(p.MirrorURLs) > 0 {
		seen := make(map[string]struct{}, len(p.MirrorURLs)+1)
		if payload.SubscriptionURL != "" {
			seen[strings.ToLower(payload.SubscriptionURL)] = struct{}{}
		}
		mirrorURLs := make([]string, 0, len(p.MirrorURLs))
		mirrors := make([]JSONMirrorEntry, 0, len(p.MirrorURLs))
		for _, raw := range p.MirrorURLs {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			cleanMirror, err := validateSubscriptionURL(raw)
			if err != nil {
				return fmt.Errorf("%w: mirror url: %w", ErrInvalidProfile, err)
			}
			key := strings.ToLower(cleanMirror)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			mirrorURLs = append(mirrorURLs, cleanMirror)
			mirrors = append(mirrors, JSONMirrorEntry{
				URL:       cleanMirror,
				DeepLinks: toJSONDeepLinks(buildClientDeepLinks(cleanMirror, title, enabledApps)),
			})
		}
		if len(mirrorURLs) > 0 {
			payload.MirrorURLs = mirrorURLs
			payload.Mirrors = mirrors
		}
	}

	if len(p.Endpoints) > 0 {
		eps, err := normalizeProfileEndpoints(p, now)
		if err != nil {
			return err
		}
		labels := make([]string, len(eps))
		for i, ep := range eps {
			labels[i] = ep.label
		}
		payload.Endpoints = labels
	}
	return nil
}

func toJSONDeepLinks(links []HTMLDeepLink) []JSONDeepLink {
	if len(links) == 0 {
		return nil
	}
	out := make([]JSONDeepLink, len(links))
	for i, l := range links {
		out[i] = JSONDeepLink{
			ID:   l.ID,
			Name: l.Name,
			URL:  string(l.URL),
		}
	}
	return out
}

const (
	xrayClientDirectTag = "direct"
	xrayClientBlockTag  = "block"
)

var xrayClientPrivateCIDRs = []string{
	"127.0.0.0/8",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
}

// RenderXrayJSON renders a complete, ready-to-import Xray-core client JSON
// configuration evaluated at time.Now().
func RenderXrayJSON(p *Profile) ([]byte, error) {
	return RenderXrayJSONAt(p, time.Now())
}

// RenderXrayJSONAt renders a complete, ready-to-import Xray-core client JSON
// configuration evaluated at time now.
func RenderXrayJSONAt(p *Profile, now time.Time) ([]byte, error) {
	return RenderXrayJSONWithOptions(p, now, RenderOptions{})
}

// RenderXrayJSONWithOptions renders a complete, ready-to-import Xray-core client JSON
// configuration with optional client template overrides evaluated at time now.
func RenderXrayJSONWithOptions(p *Profile, now time.Time, opts RenderOptions) ([]byte, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
	}

	effOpts := effectiveRenderOptions(p, opts)
	var tplMap map[string]any
	if effOpts.XrayJSONTemplate != "" {
		tplMap, err = parseAndValidateJSONTemplate(effOpts.XrayJSONTemplate, xrayJSONAllowedTopKeys, "outbounds")
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
	}

	filtered := filterXrayEndpoints(eps)
	reserved := map[string]struct{}{
		xrayClientDirectTag: {},
		xrayClientBlockTag:  {},
	}
	tags := deduplicateTags(filtered, reserved)
	outbounds := buildXrayClientOutbounds(p.VLESSUUID, filtered, tags)
	primaryTag := xrayClientDirectTag
	if len(tags) > 0 {
		primaryTag = tags[0]
	}
	cfg := buildXrayClientConfig(outbounds, primaryTag)

	if tplMap != nil {
		override := make(map[string]any, len(tplMap))
		for k, v := range tplMap {
			if k == "outbounds" {
				continue
			}
			override[k] = v
		}
		cfg = deepMergeMaps(cfg, override)
		cfg["outbounds"] = outbounds
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func buildXrayClientConfig(outbounds []map[string]any, primaryTag string) map[string]any {
	sniff := map[string]any{
		"enabled":      true,
		"destOverride": []string{"http", "tls", "quic"},
		"routeOnly":    true,
	}
	return map[string]any{
		"log": map[string]any{
			"loglevel": "warning",
		},
		"dns": map[string]any{
			"servers": []string{
				"https://1.1.1.1/dns-query",
				"https://8.8.8.8/dns-query",
				"9.9.9.9",
				"localhost",
			},
			"queryStrategy": "UseIP",
		},
		"inbounds": []map[string]any{
			{
				"tag":      "socks-in",
				"listen":   "127.0.0.1",
				"port":     10808,
				"protocol": "socks",
				"settings": map[string]any{
					"auth": "noauth",
					"udp":  true,
				},
				"sniffing": sniff,
			},
			{
				"tag":      "http-in",
				"listen":   "127.0.0.1",
				"port":     10809,
				"protocol": "http",
				"sniffing": sniff,
			},
		},
		"outbounds": outbounds,
		"routing": map[string]any{
			"domainStrategy": "IPIfNonMatch",
			"rules": []map[string]any{
				{
					"type":        "field",
					"protocol":    []string{"bittorrent"},
					"outboundTag": xrayClientBlockTag,
				},
				{
					"type":        "field",
					"ip":          xrayClientPrivateCIDRs,
					"outboundTag": xrayClientDirectTag,
				},
				{
					"type":        "field",
					"network":     "tcp,udp",
					"outboundTag": primaryTag,
				},
			},
		},
	}
}

func buildXrayClientOutbounds(vlessUUID string, eps []normalizedEndpoint, tags []string) []map[string]any {
	outbounds := make([]map[string]any, 0, len(eps)+2)
	for i, ep := range eps {
		uuid := ep.clientUUID
		if uuid == "" {
			uuid = vlessUUID
		}
		outbounds = append(outbounds, buildXrayClientVLESSOutbound(tags[i], uuid, ep))
	}
	outbounds = append(outbounds,
		map[string]any{
			"tag":      xrayClientDirectTag,
			"protocol": "freedom",
		},
		map[string]any{
			"tag":      xrayClientBlockTag,
			"protocol": "blackhole",
		},
	)
	return outbounds
}

func buildXrayClientVLESSOutbound(tag, vlessUUID string, ep normalizedEndpoint) map[string]any {
	user := map[string]any{
		"id":         vlessUUID,
		"encryption": ep.encryption,
	}
	if ep.flow != "" && (ep.transport == TransportTCP || ep.security != SecurityNone) {
		user["flow"] = ep.flow
	}

	return map[string]any{
		"tag":      tag,
		"protocol": ep.protocol,
		"settings": map[string]any{
			"vnext": []map[string]any{
				{
					"address": ep.host,
					"port":    ep.port,
					"users":   []map[string]any{user},
				},
			},
		},
		"streamSettings": buildXrayClientStreamSettings(ep),
	}
}

func buildXrayClientStreamSettings(ep normalizedEndpoint) map[string]any {
	stream := map[string]any{
		"network":  ep.transport,
		"security": ep.security,
	}
	switch ep.security {
	case SecurityReality:
		reality := map[string]any{
			"show":        false,
			"fingerprint": ep.fingerprint,
			"serverName":  ep.sni,
			"publicKey":   ep.publicKey,
			"shortId":     ep.shortID,
			"spiderX":     ep.effectiveSpiderX(),
		}
		stream["realitySettings"] = reality
	case SecurityTLS:
		tls := map[string]any{
			"fingerprint": ep.fingerprint,
		}
		if ep.sni != "" {
			tls["serverName"] = ep.sni
		}
		if len(ep.alpn) > 0 {
			tls["alpn"] = ep.alpn
		}
		stream["tlsSettings"] = tls
	}

	applyXrayClientTransportSettings(stream, ep)
	if ep.sockopt != nil {
		stream["sockopt"] = ep.sockopt
	}
	return stream
}

func applyXrayClientTransportSettings(stream map[string]any, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		// Plain TCP VLESS + Vision uses flow without extra transport block.
	case TransportWS:
		ws := map[string]any{
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			ws["host"] = host
			ws["headers"] = map[string]string{"Host": host}
		}
		stream["wsSettings"] = ws
	case TransportHTTPUpgrade:
		hu := map[string]any{
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			hu["host"] = host
		}
		stream["httpupgradeSettings"] = hu
	case TransportHTTP:
		hs := map[string]any{
			"path": ep.xhttpPath,
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			hs["host"] = []string{host}
		}
		stream["httpSettings"] = hs
	case TransportGRPC:
		gs := map[string]any{
			"serviceName": ep.effectiveGRPCServiceName(),
		}
		if ep.rawXHTTPMode == "multi" {
			gs["multiMode"] = true
		}
		if ep.httpHost != "" {
			gs["authority"] = ep.httpHost
		}
		stream["grpcSettings"] = gs
	default:
		xs := map[string]any{
			"path":  ep.xhttpPath,
			"mode":  ep.xhttpMode,
			"extra": buildXHTTPExtraMap(ep),
		}
		if host := ep.effectiveHTTPHost(); host != "" {
			xs["host"] = host
		}
		stream["xhttpSettings"] = xs
	}
}
