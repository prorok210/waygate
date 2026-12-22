package sub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	clashSelectorName = "Waygate"
	clashURLTestName  = "Auto"
	clashDirectName   = "DIRECT"
	clashRejectName   = "REJECT"
	clashProbeURL     = "https://www.gstatic.com/generate_204"
)

// RenderClash renders a valid, deterministically encoded Clash / Mihomo YAML
// configuration for an active profile.
func RenderClash(p *Profile) (string, error) {
	return RenderClashAt(p, time.Now())
}

// RenderClashAt renders a Clash / Mihomo YAML configuration evaluated at time now.
func RenderClashAt(p *Profile, now time.Time) (string, error) {
	return RenderClashWithOptions(p, now, RenderOptions{})
}

// RenderClashWithOptions renders a Clash / Mihomo YAML configuration with optional
// client template overrides evaluated at time now.
func RenderClashWithOptions(p *Profile, now time.Time, opts RenderOptions) (string, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return "", err
	}

	effOpts := effectiveRenderOptions(p, opts)
	var tplMap map[string]any
	if effOpts.ClashTemplate != "" {
		tplMap, err = parseAndValidateYAMLTemplate(effOpts.ClashTemplate, clashAllowedTopKeys, "proxies")
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
	}

	reserved := map[string]struct{}{
		clashSelectorName: {},
		clashURLTestName:  {},
		clashDirectName:   {},
		clashRejectName:   {},
	}
	names := deduplicateTags(eps, reserved)

	var root *yaml.Node
	if tplMap == nil {
		root, err = buildClashBaseDocument(p.VLESSUUID, eps, names)
	} else {
		root, err = buildClashTemplateDocument(tplMap, p.VLESSUUID, eps, names)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	return encodeYAMLDocument(root)
}

func defaultClashBaseMap() map[string]any {
	return map[string]any{
		"mixed-port": 7890,
		"allow-lan":  false,
		"ipv6":       true,
		"mode":       "rule",
		"log-level":  "warning",
		"dns": map[string]any{
			"enable":        true,
			"ipv6":          true,
			"enhanced-mode": "fake-ip",
			"fake-ip-range": "198.18.0.1/16",
			"fake-ip-filter": []any{
				"*.lan",
				"*.local",
				"+.local",
				"time.*.com",
				"ntp.*.com",
				"+.stun.*.*",
				"+.stun.*.*.*",
			},
			"default-nameserver": []any{
				"9.9.9.9",
				"1.1.1.1",
				"8.8.8.8",
			},
			"proxy-server-nameserver": []any{
				"system",
				"https://dns.quad9.net/dns-query",
				"9.9.9.9",
				"https://1.1.1.1/dns-query",
				"https://8.8.8.8/dns-query",
			},
			"nameserver": []any{
				"https://1.1.1.1/dns-query",
				"https://8.8.8.8/dns-query",
				"https://dns.quad9.net/dns-query",
				"tls://9.9.9.9",
				"9.9.9.9",
				"system",
			},
		},
	}
}

func buildClashBaseDocument(vlessUUID string, eps []normalizedEndpoint, names []string) (*yaml.Node, error) {
	root := yamlMapNode()
	appendYAMLKV(root, "mixed-port", yamlIntNode(7890))
	appendYAMLKV(root, "allow-lan", yamlBoolNode(false))
	appendYAMLKV(root, "ipv6", yamlBoolNode(true))
	appendYAMLKV(root, "mode", yamlStrNode("rule"))
	appendYAMLKV(root, "log-level", yamlStrNode("warning"))
	appendYAMLKV(root, "dns", buildClashDefaultDNSNode())

	proxiesNode, err := buildClashProxiesNode(vlessUUID, eps, names)
	if err != nil {
		return nil, err
	}
	appendYAMLKV(root, "proxies", proxiesNode)
	appendYAMLKV(root, "proxy-groups", buildClashProxyGroupsNode(names))
	appendYAMLKV(root, "rules", buildClashRulesNode())
	return root, nil
}

func buildClashDefaultDNSNode() *yaml.Node {
	dns := yamlMapNode()
	appendYAMLKV(dns, "enable", yamlBoolNode(true))
	appendYAMLKV(dns, "ipv6", yamlBoolNode(true))
	appendYAMLKV(dns, "enhanced-mode", yamlStrNode("fake-ip"))
	appendYAMLKV(dns, "fake-ip-range", yamlStrNode("198.18.0.1/16"))
	appendYAMLKV(dns, "fake-ip-filter", yamlStrSeqNode(
		"*.lan",
		"*.local",
		"+.local",
		"time.*.com",
		"ntp.*.com",
		"+.stun.*.*",
		"+.stun.*.*.*",
	))
	appendYAMLKV(dns, "default-nameserver", yamlStrSeqNode(
		"9.9.9.9",
		"1.1.1.1",
		"8.8.8.8",
	))
	appendYAMLKV(dns, "proxy-server-nameserver", yamlStrSeqNode(
		"system",
		"https://dns.quad9.net/dns-query",
		"9.9.9.9",
		"https://1.1.1.1/dns-query",
		"https://8.8.8.8/dns-query",
	))
	appendYAMLKV(dns, "nameserver", yamlStrSeqNode(
		"https://1.1.1.1/dns-query",
		"https://8.8.8.8/dns-query",
		"https://dns.quad9.net/dns-query",
		"tls://9.9.9.9",
		"9.9.9.9",
		"system",
	))
	return dns
}

func buildClashTemplateDocument(tplMap map[string]any, vlessUUID string, eps []normalizedEndpoint, names []string) (*yaml.Node, error) {
	override := make(map[string]any, len(tplMap))
	for k, v := range tplMap {
		if k == "proxies" || k == "proxy-groups" || k == "rules" {
			continue
		}
		override[k] = v
	}
	merged := deepMergeMaps(defaultClashBaseMap(), override)
	root := yamlMapNode()
	for _, k := range sortedMapKeys(merged) {
		valNode, err := anyToYAMLNode(merged[k], false)
		if err != nil {
			return nil, err
		}
		if err := appendYAMLKeyNode(root, k, valNode); err != nil {
			return nil, err
		}
	}

	proxiesNode, err := buildClashProxiesNode(vlessUUID, eps, names)
	if err != nil {
		return nil, err
	}
	appendYAMLKV(root, "proxies", proxiesNode)

	if customGroups, ok := tplMap["proxy-groups"]; ok {
		expanded := expandClashGroupPlaceholders(customGroups, names)
		groupsNode, err := anyToYAMLNode(expanded, true)
		if err != nil {
			return nil, err
		}
		appendYAMLKV(root, "proxy-groups", groupsNode)
	} else {
		appendYAMLKV(root, "proxy-groups", buildClashProxyGroupsNode(names))
	}

	if customRules, ok := tplMap["rules"]; ok {
		rulesNode, err := anyToYAMLNode(customRules, false)
		if err != nil {
			return nil, err
		}
		appendYAMLKV(root, "rules", rulesNode)
	} else {
		appendYAMLKV(root, "rules", buildClashRulesNode())
	}
	return root, nil
}

func expandClashGroupPlaceholders(raw any, names []string) any {
	groups, ok := raw.([]any)
	if !ok {
		return raw
	}
	out := make([]any, len(groups))
	for i, g := range groups {
		gm, isMap := g.(map[string]any)
		if !isMap {
			out[i] = g
			continue
		}
		cp := make(map[string]any, len(gm))
		for k, v := range gm {
			if k == "proxies" {
				cp[k] = expandProxyListPlaceholder(v, names)
			} else {
				cp[k] = v
			}
		}
		out[i] = cp
	}
	return out
}

func expandProxyListPlaceholder(raw any, names []string) any {
	list, ok := raw.([]any)
	if !ok {
		return raw
	}
	out := make([]any, 0, len(list)+len(names))
	for _, item := range list {
		if s, isStr := item.(string); isStr && s == proxyListSentinel {
			for _, name := range names {
				out = append(out, name)
			}
			continue
		}
		out = append(out, item)
	}
	return out
}

func buildClashProxiesNode(vlessUUID string, eps []normalizedEndpoint, names []string) (*yaml.Node, error) {
	if len(eps) == 0 {
		return &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}, nil
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for i, ep := range eps {
		uuid := ep.clientUUID
		if uuid == "" {
			uuid = vlessUUID
		}
		item, err := buildClashProxyNode(names[i], uuid, ep)
		if err != nil {
			return nil, err
		}
		seq.Content = append(seq.Content, item)
	}
	return seq, nil
}

func buildClashProxyNode(name, vlessUUID string, ep normalizedEndpoint) (*yaml.Node, error) {
	m := yamlMapNode()
	appendYAMLKV(m, "name", yamlStrNode(name))
	appendYAMLKV(m, "type", yamlStrNode(ep.protocol))
	appendYAMLKV(m, "server", yamlStrNode(ep.host))
	appendYAMLKV(m, "port", yamlIntNode(ep.port))
	switch ep.protocol {
	case ProtocolHysteria2:
		appendClashHysteria2Opts(m, vlessUUID, ep)
	case ProtocolTUIC:
		appendClashTUICOpts(m, vlessUUID, ep)
	case ProtocolAnyTLS:
		appendClashAnyTLSOpts(m, vlessUUID, ep)
	default:
		appendYAMLKV(m, "uuid", yamlStrNode(vlessUUID))
		appendClashNetworkHeader(m, ep)
		appendClashSecurityOpts(m, ep)
		if err := appendClashTransportOpts(m, ep); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func appendClashHysteria2Opts(m *yaml.Node, vlessUUID string, ep normalizedEndpoint) {
	appendYAMLKV(m, "password", yamlStrNode(ep.effectivePassword(vlessUUID)))
	if ep.portHopping != "" {
		appendYAMLKV(m, "ports", yamlStrNode(ep.portHopping))
	}
	if ep.upMbps > 0 {
		appendYAMLKV(m, "up", yamlStrNode(strconv.Itoa(ep.upMbps)+" Mbps"))
	}
	if ep.downMbps > 0 {
		appendYAMLKV(m, "down", yamlStrNode(strconv.Itoa(ep.downMbps)+" Mbps"))
	}
	if ep.obfs != "" && ep.obfsPassword != "" {
		appendYAMLKV(m, "obfs", yamlStrNode(ep.obfs))
		appendYAMLKV(m, "obfs-password", yamlStrNode(ep.obfsPassword))
	}
	appendClashCommonTLSFields(m, ep)
}

func appendClashTUICOpts(m *yaml.Node, vlessUUID string, ep normalizedEndpoint) {
	appendYAMLKV(m, "uuid", yamlStrNode(vlessUUID))
	appendYAMLKV(m, "password", yamlStrNode(ep.effectivePassword(vlessUUID)))
	if ep.congestionControl != "" {
		appendYAMLKV(m, "congestion-controller", yamlStrNode(ep.congestionControl))
	}
	if ep.udpRelayMode != "" {
		appendYAMLKV(m, "udp-relay-mode", yamlStrNode(ep.udpRelayMode))
	}
	if ep.zeroRTTHandshake {
		appendYAMLKV(m, "reduce-rtt", yamlBoolNode(true))
	}
	appendClashCommonTLSFields(m, ep)
	appendYAMLKV(m, "udp", yamlBoolNode(true))
}

func appendClashAnyTLSOpts(m *yaml.Node, vlessUUID string, ep normalizedEndpoint) {
	appendYAMLKV(m, "password", yamlStrNode(ep.effectivePassword(vlessUUID)))
	if sec, ok := parseDurationSeconds(ep.idleSessionCheckInterval); ok {
		appendYAMLKV(m, "idle-session-check-interval", yamlIntNode(sec))
	}
	if sec, ok := parseDurationSeconds(ep.idleSessionTimeout); ok {
		appendYAMLKV(m, "idle-session-timeout", yamlIntNode(sec))
	}
	if ep.minIdleSession > 0 {
		appendYAMLKV(m, "min-idle-session", yamlIntNode(ep.minIdleSession))
	}
	appendClashCommonTLSFields(m, ep)
	if ep.fingerprint != "" {
		appendYAMLKV(m, "client-fingerprint", yamlStrNode(ep.fingerprint))
	}
	appendYAMLKV(m, "udp", yamlBoolNode(true))
}

func appendClashCommonTLSFields(m *yaml.Node, ep normalizedEndpoint) {
	if ep.sni != "" {
		appendYAMLKV(m, "sni", yamlStrNode(ep.sni))
	}
	if ep.tlsInsecure {
		appendYAMLKV(m, "skip-cert-verify", yamlBoolNode(true))
	}
	if len(ep.alpn) > 0 {
		appendYAMLKV(m, "alpn", yamlStrSeqNode(ep.alpn...))
	}
}

func parseDurationSeconds(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if d, err := time.ParseDuration(raw); err == nil {
		sec := int(d.Seconds())
		return sec, sec > 0
	}
	if sec, err := strconv.Atoi(raw); err == nil && sec > 0 {
		return sec, true
	}
	return 0, false
}

func appendClashSecurityOpts(m *yaml.Node, ep normalizedEndpoint) {
	if ep.security == SecurityNone {
		appendYAMLKV(m, "tls", yamlBoolNode(false))
		appendYAMLKV(m, "udp", yamlBoolNode(true))
		return
	}
	appendYAMLKV(m, "tls", yamlBoolNode(true))
	appendYAMLKV(m, "udp", yamlBoolNode(true))
	if ep.sni != "" || ep.security == SecurityReality {
		appendYAMLKV(m, "servername", yamlStrNode(ep.sni))
	}
	if ep.tlsInsecure {
		appendYAMLKV(m, "skip-cert-verify", yamlBoolNode(true))
	}
	appendYAMLKV(m, "client-fingerprint", yamlStrNode(ep.fingerprint))
	if len(ep.alpn) > 0 {
		appendYAMLKV(m, "alpn", yamlStrSeqNode(ep.alpn...))
	}
	if ep.security == SecurityReality {
		reality := yamlMapNode()
		appendYAMLKV(reality, "public-key", yamlStrNode(ep.publicKey))
		appendYAMLKV(reality, "short-id", yamlStrNode(ep.shortID))
		appendYAMLKV(reality, "support-x25519mlkem768", yamlBoolNode(true))
		appendYAMLKV(m, "reality-opts", reality)
	}
}

func appendClashNetworkHeader(m *yaml.Node, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		appendYAMLKV(m, "network", yamlStrNode("tcp"))
		if ep.flow != "" {
			appendYAMLKV(m, "flow", yamlStrNode(ep.flow))
		}
	case TransportWS, TransportHTTPUpgrade:
		appendYAMLKV(m, "network", yamlStrNode("ws"))
	case TransportGRPC:
		appendYAMLKV(m, "network", yamlStrNode("grpc"))
	case TransportHTTP:
		appendYAMLKV(m, "network", yamlStrNode("h2"))
	default:
		appendYAMLKV(m, "network", yamlStrNode("xhttp"))
	}
}

func appendClashTransportOpts(m *yaml.Node, ep normalizedEndpoint) error {
	switch ep.transport {
	case TransportTCP:
		// Vision/TCP uses flow and omits transport-specific *-opts blocks.
	case TransportWS:
		appendYAMLKV(m, "ws-opts", buildClashWSOptsNode(ep, false))
	case TransportHTTPUpgrade:
		appendYAMLKV(m, "ws-opts", buildClashWSOptsNode(ep, true))
	case TransportGRPC:
		grpcOpts := yamlMapNode()
		appendYAMLKV(grpcOpts, "grpc-service-name", yamlStrNode(ep.effectiveGRPCServiceName()))
		appendYAMLKV(m, "grpc-opts", grpcOpts)
	case TransportHTTP:
		h2Opts := yamlMapNode()
		appendYAMLKV(h2Opts, "path", yamlStrNode(ep.xhttpPath))
		if host := ep.effectiveHTTPHost(); host != "" {
			appendYAMLKV(h2Opts, "host", yamlStrSeqNode(host))
		}
		appendYAMLKV(m, "h2-opts", h2Opts)
	default:
		xhttpOpts, err := buildClashXHTTPOptsNode(ep)
		if err != nil {
			return err
		}
		appendYAMLKV(m, "xhttp-opts", xhttpOpts)
	}
	return nil
}

func buildClashWSOptsNode(ep normalizedEndpoint, httpUpgrade bool) *yaml.Node {
	wsOpts := yamlMapNode()
	appendYAMLKV(wsOpts, "path", yamlStrNode(ep.xhttpPath))
	if host := ep.effectiveHTTPHost(); host != "" {
		hdrs := yamlMapNode()
		appendYAMLKV(hdrs, "Host", yamlStrNode(host))
		appendYAMLKV(wsOpts, "headers", hdrs)
	}
	if httpUpgrade {
		appendYAMLKV(wsOpts, "v2ray-http-upgrade", yamlBoolNode(true))
	}
	return wsOpts
}

func buildClashXHTTPOptsNode(ep normalizedEndpoint) (*yaml.Node, error) {
	opts := yamlMapNode()
	appendYAMLKV(opts, "path", yamlStrNode(ep.xhttpPath))
	appendYAMLKV(opts, "mode", yamlStrNode(ep.xhttpMode))
	if host := ep.effectiveHTTPHost(); host != "" {
		appendYAMLKV(opts, "host", yamlStrNode(host))
	}
	if padding := ep.effectiveXPaddingBytes(); padding != "" {
		appendYAMLKV(opts, "x-padding-bytes", yamlStrNode(padding))
	}
	if err := appendClashXHTTPExtraNodes(opts, ep.xhttpExtra); err != nil {
		return nil, err
	}
	if reuse := buildClashXHTTPReuseNode(ep.effectiveXMux()); reuse != nil {
		appendYAMLKV(opts, "reuse-settings", reuse)
	}
	return opts, nil
}

func appendClashXHTTPExtraNodes(opts *yaml.Node, extra *XHTTPExtra) error {
	if extra == nil {
		return nil
	}
	if extra.NoGRPCHeader != nil {
		appendYAMLKV(opts, "no-grpc-header", yamlBoolNode(*extra.NoGRPCHeader))
	}
	if extra.SCMaxEachPostBytes != nil {
		node, err := anyToYAMLNode(extra.SCMaxEachPostBytes, false)
		if err != nil {
			return err
		}
		appendYAMLKV(opts, "sc-max-each-post-bytes", node)
	}
	if extra.SCMinPostsIntervalMs != nil {
		node, err := anyToYAMLNode(extra.SCMinPostsIntervalMs, false)
		if err != nil {
			return err
		}
		appendYAMLKV(opts, "sc-min-posts-interval-ms", node)
	}
	if len(extra.DownloadSettings) > 0 {
		node, err := anyToYAMLNode(extra.DownloadSettings, false)
		if err != nil {
			return err
		}
		appendYAMLKV(opts, "download-settings", node)
	}
	return nil
}

func buildClashXHTTPReuseNode(xmux *XHTTPXMux) *yaml.Node {
	if xmux == nil {
		reuse := yamlMapNode()
		appendYAMLKV(reuse, "max-concurrency", yamlStrNode("16-32"))
		appendYAMLKV(reuse, "c-max-reuse-times", yamlStrNode("0"))
		appendYAMLKV(reuse, "h-max-reusable-secs", yamlStrNode("1800-3000"))
		appendYAMLKV(reuse, "h-keep-alive-period", yamlIntNode(0))
		return reuse
	}
	if isXMuxAllEmpty(xmux) {
		return nil
	}
	reuse := yamlMapNode()
	for _, kv := range []struct {
		key string
		val string
	}{
		{"max-concurrency", xmux.MaxConcurrency},
		{"max-connections", xmux.MaxConnections},
		{"c-max-reuse-times", xmux.CMaxReuseTimes},
		{"h-max-request-times", xmux.HMaxRequestTimes},
		{"h-max-reusable-secs", xmux.HMaxReusableSecs},
	} {
		if kv.val != "" {
			appendYAMLKV(reuse, kv.key, yamlStrNode(kv.val))
		}
	}
	appendYAMLKV(reuse, "h-keep-alive-period", yamlIntNode(xmux.HKeepAlivePeriod))
	return reuse
}

func buildClashProxyGroupsNode(names []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}

	selectProxies := make([]string, 0, len(names)+2)
	if len(names) > 0 {
		selectProxies = append(selectProxies, clashURLTestName)
		selectProxies = append(selectProxies, names...)
	}
	selectProxies = append(selectProxies, clashDirectName)

	sel := yamlMapNode()
	appendYAMLKV(sel, "name", yamlStrNode(clashSelectorName))
	appendYAMLKV(sel, "type", yamlStrNode("select"))
	appendYAMLKV(sel, "proxies", yamlStrSeqNode(selectProxies...))
	seq.Content = append(seq.Content, sel)

	if len(names) > 0 {
		auto := yamlMapNode()
		appendYAMLKV(auto, "name", yamlStrNode(clashURLTestName))
		appendYAMLKV(auto, "type", yamlStrNode("url-test"))
		appendYAMLKV(auto, "url", yamlStrNode(clashProbeURL))
		appendYAMLKV(auto, "interval", yamlIntNode(300))
		appendYAMLKV(auto, "tolerance", yamlIntNode(50))
		appendYAMLKV(auto, "proxies", yamlStrSeqNode(names...))
		seq.Content = append(seq.Content, auto)
	}
	return seq
}

func buildClashRulesNode() *yaml.Node {
	return yamlStrSeqNode(
		"GEOIP,PRIVATE,DIRECT,no-resolve",
		"MATCH,"+clashSelectorName,
	)
}

func encodeYAMLDocument(root *yaml.Node) (string, error) {
	if err := validateYAMLNodeStrings(root); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	enc.DefaultSeqIndent()
	if err := enc.Encode(&yaml.Node{
		Kind:    yaml.DocumentNode,
		Content: []*yaml.Node{root},
	}); err != nil {
		_ = enc.Close()
		return "", fmt.Errorf("encode clash yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("close clash yaml encoder: %w", err)
	}
	return buf.String(), nil
}

func validateYAMLNodeStrings(n *yaml.Node) error {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode && (n.ShortTag() == "!!str" || n.Tag == "") {
		if !utf8.ValidString(n.Value) {
			return fmt.Errorf("YAML string contains invalid UTF-8")
		}
	}
	for _, child := range n.Content {
		if err := validateYAMLNodeStrings(child); err != nil {
			return err
		}
	}
	return nil
}

func yamlMapNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

func yamlStrNode(val string) *yaml.Node {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Style: yaml.DoubleQuotedStyle,
		Value: val,
	}
}

func yamlIntNode(val int) *yaml.Node {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!int",
		Value: strconv.Itoa(val),
	}
}

func yamlBoolNode(val bool) *yaml.Node {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!bool",
		Value: strconv.FormatBool(val),
	}
}

func yamlStrSeqNode(items ...string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if len(items) == 0 {
		seq.Style = yaml.FlowStyle
		return seq
	}
	seq.Content = make([]*yaml.Node, 0, len(items))
	for _, s := range items {
		seq.Content = append(seq.Content, yamlStrNode(s))
	}
	return seq
}

func appendYAMLKV(m *yaml.Node, key string, val *yaml.Node) {
	m.Content = append(m.Content, yamlKeyNode(key), val)
}

func appendYAMLKeyNode(m *yaml.Node, key string, val *yaml.Node) error {
	if key == "" {
		return fmt.Errorf("empty YAML map key")
	}
	if err := validateNoControl(key, "yaml.key"); err != nil {
		return err
	}
	m.Content = append(m.Content, yamlKeyNode(key), val)
	return nil
}

func yamlKeyNode(key string) *yaml.Node {
	n := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: key,
	}
	if keyNeedsYAMLQuotes(key) {
		n.Style = yaml.DoubleQuotedStyle
	}
	return n
}

func keyNeedsYAMLQuotes(key string) bool {
	switch key {
	case "", "true", "True", "TRUE", "false", "False", "FALSE", "null", "Null", "NULL", "~":
		return true
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.'
		if !ok {
			return true
		}
	}
	return false
}

func anyToYAMLNode(val any, nameFirst bool) (*yaml.Node, error) {
	switch v := val.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	case bool:
		return yamlBoolNode(v), nil
	case int:
		return yamlIntNode(v), nil
	case int64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(v, 10)}, nil
	case uint64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(v, 10)}, nil
	case float64:
		return yamlFloatNode(v)
	case json.Number:
		return yamlJSONNumberNode(v)
	case string:
		return yamlStrNode(v), nil
	case []string:
		return yamlStrSeqNode(v...), nil
	case []any:
		return sliceAnyToYAMLNode(v, nameFirst)
	case map[string]any:
		return mapAnyToYAMLNode(v, nameFirst)
	default:
		return nil, fmt.Errorf("unsupported YAML value type %T", val)
	}
}

func yamlFloatNode(v float64) (*yaml.Node, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("non-finite float in YAML output")
	}
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

func yamlJSONNumberNode(v json.Number) (*yaml.Node, error) {
	if i, err := v.Int64(); err == nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(i, 10)}, nil
	}
	f, err := v.Float64()
	if err != nil {
		return nil, fmt.Errorf("invalid number %q: %w", v.String(), err)
	}
	return yamlFloatNode(f)
}

func sliceAnyToYAMLNode(items []any, nameFirst bool) (*yaml.Node, error) {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if len(items) == 0 {
		seq.Style = yaml.FlowStyle
		return seq, nil
	}
	seq.Content = make([]*yaml.Node, 0, len(items))
	for _, item := range items {
		child, err := anyToYAMLNode(item, nameFirst)
		if err != nil {
			return nil, err
		}
		seq.Content = append(seq.Content, child)
	}
	return seq, nil
}

func mapAnyToYAMLNode(m map[string]any, nameFirst bool) (*yaml.Node, error) {
	node := yamlMapNode()
	if len(m) == 0 {
		node.Style = yaml.FlowStyle
		return node, nil
	}
	keys := sortedMapKeys(m)
	if nameFirst {
		for i, k := range keys {
			if k == "name" && i > 0 {
				copy(keys[1:i+1], keys[:i])
				keys[0] = "name"
				break
			}
		}
	}
	for _, k := range keys {
		child, err := anyToYAMLNode(m[k], false)
		if err != nil {
			return nil, err
		}
		if err := appendYAMLKeyNode(node, k, child); err != nil {
			return nil, err
		}
	}
	return node, nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
