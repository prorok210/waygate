package sub

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/subutil"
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
	Type    string `json:"type,omitempty"`
	Server  string `json:"server,omitempty"`
	Address string `json:"address,omitempty"`
	Detour  string `json:"detour,omitempty"`
}

type singBoxDNSRule struct {
	Action   string `json:"action,omitempty"`
	Outbound string `json:"outbound,omitempty"`
	Server   string `json:"server,omitempty"`
}

type singBoxRoute struct {
	Rules                 []singBoxRouteRule `json:"rules"`
	Final                 string             `json:"final"`
	AutoDetectInterface   bool               `json:"auto_detect_interface"`
	DefaultDomainResolver string             `json:"default_domain_resolver,omitempty"`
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
	singBoxDNSOutTag        = "dns-out"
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

// RenderSingBoxWithOptions renders a valid sing-box JSON configuration with
// optional client template overrides and schema compatibility version (1.11 or 1.12+)
// evaluated at time now. Xray XHTTP endpoints are excluded because upstream sing-box
// does not implement the XHTTP wire protocol.
func RenderSingBoxWithOptions(p *Profile, now time.Time, opts RenderOptions) ([]byte, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
	}

	effOpts := effectiveRenderOptions(p, opts)
	compat, err := resolveRenderSingBoxCompat(effOpts.SingboxCompat)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	legacy110 := compat == subutil.SingBoxCompatLegacy110
	legacy := compat == subutil.SingBoxCompatLegacy || legacy110

	var tplMap map[string]any
	if effOpts.SingboxTemplate != "" {
		tplMap, err = parseAndValidateJSONTemplate(effOpts.SingboxTemplate, singboxAllowedTopKeys, "")
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
		if err := validateSingBoxTemplateOutbounds(tplMap); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
	}

	compatEps := filterSingBoxEndpoints(eps, legacy)
	reserved := buildSingBoxReservedTags(tplMap)
	tags := deduplicateTags(compatEps, reserved)
	epOutbounds := buildSingBoxEndpointOutbounds(p.VLESSUUID, compatEps, tags, legacy110)
	outbounds := buildSingBoxOutbounds(epOutbounds, tags, legacy)
	cfg := buildSingBoxConfig(outbounds, legacy)

	if tplMap == nil {
		return marshalSingBoxJSON(cfg)
	}

	merged, err := mergeSingBoxTemplate(cfg, outbounds, epOutbounds, tags, legacy, tplMap)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	return marshalSingBoxJSON(merged)
}

func resolveRenderSingBoxCompat(raw string) (string, error) {
	compat, err := subutil.ParseSingBoxCompat(raw)
	if err != nil {
		return "", err
	}
	if compat == "" {
		return subutil.SingBoxCompatModern, nil
	}
	return compat, nil
}

func marshalSingBoxJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func buildSingBoxReservedTags(tplMap map[string]any) map[string]struct{} {
	reserved := map[string]struct{}{
		singBoxSelectorTag:      {},
		singBoxURLTestTag:       {},
		singBoxDirectTag:        {},
		singBoxReservedBlockTag: {},
		singBoxDNSOutTag:        {},
	}
	if tplMap == nil {
		return reserved
	}
	rawGroups, _ := tplMap["outbounds"].([]any)
	for _, item := range rawGroups {
		gm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if tag, ok := gm["tag"].(string); ok && tag != "" {
			reserved[tag] = struct{}{}
		}
	}
	return reserved
}

func mergeSingBoxTemplate(
	cfg singBoxConfig,
	defaultOutbounds []singBoxMap,
	epOutbounds []singBoxMap,
	tags []string,
	legacy bool,
	tplMap map[string]any,
) (map[string]any, error) {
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
	customRaw, _ := tplMap["outbounds"].([]any)
	if len(customRaw) == 0 {
		merged["outbounds"] = defaultOutbounds
		return merged, nil
	}
	merged["outbounds"] = mergeSingBoxTemplateOutbounds(merged, customRaw, epOutbounds, tags, legacy)
	return merged, nil
}

func mergeSingBoxTemplateOutbounds(
	merged map[string]any,
	customRaw []any,
	epOutbounds []singBoxMap,
	tags []string,
	legacy bool,
) []singBoxMap {
	customGroups := make([]singBoxMap, 0, len(customRaw))
	customTags := make(map[string]struct{}, len(customRaw))
	for _, item := range customRaw {
		gm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		expanded := expandSingBoxGroupOutbound(gm, tags)
		customGroups = append(customGroups, expanded)
		if tag, ok := expanded["tag"].(string); ok && tag != "" {
			customTags[tag] = struct{}{}
		}
	}

	referenced := collectReferencedOutboundTags(merged, customGroups)
	out := make([]singBoxMap, 0, len(customGroups)+len(epOutbounds)+4)
	out = append(out, customGroups...)

	_, hasCustomSelector := customTags[singBoxSelectorTag]
	_, hasCustomURLTest := customTags[singBoxURLTestTag]
	needDefaultSelector := !hasCustomSelector && hasTag(referenced, singBoxSelectorTag)
	if needDefaultSelector {
		out = append(out, buildDefaultSingBoxSelector(tags))
	}
	needDefaultURLTest := !hasCustomURLTest && ((needDefaultSelector && len(tags) > 0) || hasTag(referenced, singBoxURLTestTag))
	if needDefaultURLTest {
		urlTestTags := tags
		if len(urlTestTags) == 0 {
			urlTestTags = []string{singBoxDirectTag}
		}
		out = append(out, buildDefaultSingBoxURLTest(urlTestTags))
	}

	out = append(out, epOutbounds...)
	out = append(out, singBoxMap{"type": "direct", "tag": singBoxDirectTag})
	if legacy {
		out = append(out, singBoxMap{"type": "block", "tag": singBoxReservedBlockTag})
		out = append(out, singBoxMap{"type": "dns", "tag": singBoxDNSOutTag})
	}
	return out
}

func expandSingBoxGroupOutbound(gm map[string]any, tags []string) singBoxMap {
	cp := make(singBoxMap, len(gm))
	fellBackToDirect := false
	for k, v := range gm {
		if k == "outbounds" {
			expanded, fallback := expandSingBoxProxySentinel(v, tags)
			cp[k] = expanded
			fellBackToDirect = fallback
			continue
		}
		cp[k] = v
	}
	if fellBackToDirect && gm["type"] == "selector" {
		if def, ok := cp["default"].(string); ok && def != "" && def != singBoxDirectTag {
			cp["default"] = singBoxDirectTag
		}
	}
	return cp
}

func expandSingBoxProxySentinel(raw any, tags []string) (any, bool) {
	list, ok := raw.([]any)
	if !ok {
		return raw, false
	}
	out := make([]string, 0, len(list)+len(tags))
	for _, item := range list {
		s, isStr := item.(string)
		if !isStr {
			continue
		}
		if s == proxyListSentinel {
			out = append(out, tags...)
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return []string{singBoxDirectTag}, true
	}
	return out, false
}

func collectReferencedOutboundTags(merged map[string]any, customGroups []singBoxMap) map[string]struct{} {
	refs := make(map[string]struct{})
	collectRouteReferencedTags(refs, merged["route"])
	collectDNSReferencedTags(refs, merged["dns"])
	collectGroupReferencedTags(refs, customGroups)
	return refs
}

func collectRouteReferencedTags(refs map[string]struct{}, rawRoute any) {
	route, ok := rawRoute.(map[string]any)
	if !ok {
		return
	}
	addStringTag(refs, route["final"])
	if rules, ok := route["rules"].([]any); ok {
		for _, item := range rules {
			if rm, ok := item.(map[string]any); ok {
				addStringTag(refs, rm["outbound"])
			}
		}
	}
	if ruleSets, ok := route["rule_set"].([]any); ok {
		for _, item := range ruleSets {
			if rsm, ok := item.(map[string]any); ok {
				addStringTag(refs, rsm["download_detour"])
			}
		}
	}
}

func collectDNSReferencedTags(refs map[string]struct{}, rawDNS any) {
	dns, ok := rawDNS.(map[string]any)
	if !ok {
		return
	}
	if servers, ok := dns["servers"].([]any); ok {
		for _, item := range servers {
			if sm, ok := item.(map[string]any); ok {
				addStringTag(refs, sm["detour"])
			}
		}
	}
	if rules, ok := dns["rules"].([]any); ok {
		for _, item := range rules {
			if rm, ok := item.(map[string]any); ok {
				addStringOrSliceTags(refs, rm["outbound"])
			}
		}
	}
}

func addStringOrSliceTags(dst map[string]struct{}, v any) {
	if s, ok := v.(string); ok {
		if s != "" {
			dst[s] = struct{}{}
		}
		return
	}
	if list, ok := v.([]any); ok {
		for _, item := range list {
			addStringTag(dst, item)
		}
	}
}

func collectGroupReferencedTags(refs map[string]struct{}, customGroups []singBoxMap) {
	for _, gm := range customGroups {
		addStringTag(refs, gm["default"])
		list, ok := gm["outbounds"].([]string)
		if !ok {
			continue
		}
		for _, tag := range list {
			if tag != "" {
				refs[tag] = struct{}{}
			}
		}
	}
}

func addStringTag(dst map[string]struct{}, v any) {
	if s, ok := v.(string); ok && s != "" {
		dst[s] = struct{}{}
	}
}

func hasTag(set map[string]struct{}, tag string) bool {
	_, ok := set[tag]
	return ok
}

func buildSingBoxEndpointOutbounds(vlessUUID string, eps []normalizedEndpoint, tags []string, legacy110 bool) []singBoxMap {
	out := make([]singBoxMap, 0, len(eps))
	for i, ep := range eps {
		uuid := ep.clientUUID
		if uuid == "" {
			uuid = vlessUUID
		}
		out = append(out, buildSingBoxEndpointOutbound(tags[i], uuid, ep, legacy110))
	}
	return out
}

func buildDefaultSingBoxSelector(tags []string) singBoxMap {
	if len(tags) == 0 {
		return singBoxMap{
			"type":      "selector",
			"tag":       singBoxSelectorTag,
			"outbounds": []string{singBoxDirectTag},
			"default":   singBoxDirectTag,
		}
	}
	selectorOutbounds := make([]string, 0, len(tags)+2)
	selectorOutbounds = append(selectorOutbounds, singBoxURLTestTag)
	selectorOutbounds = append(selectorOutbounds, tags...)
	selectorOutbounds = append(selectorOutbounds, singBoxDirectTag)
	return singBoxMap{
		"type":      "selector",
		"tag":       singBoxSelectorTag,
		"outbounds": selectorOutbounds,
		"default":   singBoxURLTestTag,
	}
}

func buildDefaultSingBoxURLTest(tags []string) singBoxMap {
	urltestOutbounds := make([]string, len(tags))
	copy(urltestOutbounds, tags)
	return singBoxMap{
		"type":      "urltest",
		"tag":       singBoxURLTestTag,
		"outbounds": urltestOutbounds,
		"url":       singBoxProbeURL,
		"interval":  "5m",
		"tolerance": 50,
	}
}

func buildSingBoxOutbounds(epOutbounds []singBoxMap, tags []string, legacy bool) []singBoxMap {
	capHint := len(epOutbounds) + 3
	if legacy {
		capHint += 2
	}
	outbounds := make([]singBoxMap, 0, capHint)
	outbounds = append(outbounds, buildDefaultSingBoxSelector(tags))
	if len(tags) > 0 {
		outbounds = append(outbounds, buildDefaultSingBoxURLTest(tags))
		outbounds = append(outbounds, epOutbounds...)
	}
	outbounds = append(outbounds, singBoxMap{
		"type": "direct",
		"tag":  singBoxDirectTag,
	})
	if legacy {
		outbounds = append(outbounds, singBoxMap{
			"type": "block",
			"tag":  singBoxReservedBlockTag,
		})
		outbounds = append(outbounds, singBoxMap{
			"type": "dns",
			"tag":  singBoxDNSOutTag,
		})
	}
	return outbounds
}

func buildSingBoxEndpointOutbound(tag, vlessUUID string, ep normalizedEndpoint, legacy110 bool) singBoxMap {
	switch ep.protocol {
	case ProtocolHysteria2:
		return buildSingBoxHysteria2Outbound(tag, vlessUUID, ep, legacy110)
	case ProtocolTUIC:
		return buildSingBoxTUICOutbound(tag, vlessUUID, ep)
	case ProtocolAnyTLS:
		return buildSingBoxAnyTLSOutbound(tag, vlessUUID, ep)
	default:
		return buildSingBoxVLESSOutbound(tag, vlessUUID, ep)
	}
}

func buildSingBoxHysteria2Outbound(tag, fallbackSecret string, ep normalizedEndpoint, legacy110 bool) singBoxMap {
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
	if ep.portHopping != "" && !legacy110 {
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

func buildSingBoxConfig(outbounds []singBoxMap, legacy bool) singBoxConfig {
	dns := buildSingBoxDNS(legacy)
	route := buildSingBoxRoute(legacy)
	tunIn := singBoxMap{
		"type":         "tun",
		"tag":          "tun-in",
		"address":      []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
		"auto_route":   true,
		"strict_route": true,
	}
	mixedIn := singBoxMap{
		"type":        "mixed",
		"tag":         "mixed-in",
		"listen":      "127.0.0.1",
		"listen_port": 2080,
	}
	if legacy {
		tunIn["sniff"] = true
		mixedIn["sniff"] = true
	}
	return singBoxConfig{
		Log: singBoxLog{
			Level:     "warn",
			Timestamp: true,
		},
		DNS:       dns,
		Inbounds:  []singBoxMap{tunIn, mixedIn},
		Outbounds: outbounds,
		Route:     route,
	}
}

func buildSingBoxDNS(legacy bool) singBoxDNS {
	if legacy {
		return singBoxDNS{
			Servers: []singBoxDNSServer{
				{
					Tag:     singBoxDNSRemoteTag,
					Address: "https://1.1.1.1/dns-query",
					Detour:  singBoxSelectorTag,
				},
				{
					Tag:     singBoxDNSLocalTag,
					Address: "local",
					Detour:  singBoxDirectTag,
				},
			},
			Rules: []singBoxDNSRule{
				{
					Outbound: "any",
					Server:   singBoxDNSLocalTag,
				},
			},
			Final:    singBoxDNSRemoteTag,
			Strategy: "prefer_ipv4",
		}
	}
	return singBoxDNS{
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
	}
}

func buildSingBoxRoute(legacy bool) singBoxRoute {
	if legacy {
		return singBoxRoute{
			Rules: []singBoxRouteRule{
				{
					Protocol: "dns",
					Outbound: singBoxDNSOutTag,
				},
				{
					Protocol: "bittorrent",
					Outbound: singBoxReservedBlockTag,
				},
				{
					IPISPrivate: true,
					Outbound:    singBoxDirectTag,
				},
			},
			Final:               singBoxSelectorTag,
			AutoDetectInterface: true,
		}
	}
	return singBoxRoute{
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

	case TransportHTTP:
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
