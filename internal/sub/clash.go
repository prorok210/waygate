package sub

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	clashSelectorName      = "Waygate"
	clashURLTestName       = "Auto"
	clashDirectName        = "DIRECT"
	clashRejectName        = "REJECT"
	clashProbeURL          = "https://www.gstatic.com/generate_204"
	clashProxyListSentinel = "__WAYGATE_PROXIES__"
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

	var y yamlBuilder
	if tplMap == nil {
		writeClashBaseConfig(&y)
		writeClashProxies(&y, p.VLESSUUID, eps, names)
		writeClashProxyGroups(&y, names)
		writeClashRules(&y)
		return y.String(), nil
	}

	if err := writeClashWithTemplate(&y, tplMap, p.VLESSUUID, eps, names); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	return y.String(), nil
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

func writeClashWithTemplate(y *yamlBuilder, tplMap map[string]any, vlessUUID string, eps []normalizedEndpoint, names []string) error {
	override := make(map[string]any, len(tplMap))
	for k, v := range tplMap {
		if k == "proxies" || k == "proxy-groups" || k == "rules" {
			continue
		}
		override[k] = v
	}
	merged := deepMergeMaps(defaultClashBaseMap(), override)
	keys := sortedMapKeys(merged)
	for _, k := range keys {
		if err := y.writeMapEntry(0, k, merged[k]); err != nil {
			return err
		}
	}

	writeClashProxies(y, vlessUUID, eps, names)

	if customGroups, ok := tplMap["proxy-groups"]; ok {
		expanded := expandClashGroupPlaceholders(customGroups, names)
		if err := y.writeMapEntry(0, "proxy-groups", expanded); err != nil {
			return err
		}
	} else {
		writeClashProxyGroups(y, names)
	}

	if customRules, ok := tplMap["rules"]; ok {
		if err := y.writeMapEntry(0, "rules", customRules); err != nil {
			return err
		}
	} else {
		writeClashRules(y)
	}
	return nil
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
		if s, isStr := item.(string); isStr && s == clashProxyListSentinel {
			for _, name := range names {
				out = append(out, name)
			}
			continue
		}
		out = append(out, item)
	}
	return out
}

func writeClashBaseConfig(y *yamlBuilder) {
	y.kvInt(0, "mixed-port", 7890)
	y.kvBool(0, "allow-lan", false)
	y.kvBool(0, "ipv6", true)
	y.kvStr(0, "mode", "rule")
	y.kvStr(0, "log-level", "warning")

	y.section(0, "dns")
	y.kvBool(1, "enable", true)
	y.kvBool(1, "ipv6", true)
	y.kvStr(1, "enhanced-mode", "fake-ip")
	y.kvStr(1, "fake-ip-range", "198.18.0.1/16")
	y.section(1, "fake-ip-filter")
	y.seqStr(2, "*.lan")
	y.seqStr(2, "*.local")
	y.seqStr(2, "+.local")
	y.seqStr(2, "time.*.com")
	y.seqStr(2, "ntp.*.com")
	y.seqStr(2, "+.stun.*.*")
	y.seqStr(2, "+.stun.*.*.*")
	y.section(1, "default-nameserver")
	y.seqStr(2, "9.9.9.9")
	y.seqStr(2, "1.1.1.1")
	y.seqStr(2, "8.8.8.8")
	y.section(1, "proxy-server-nameserver")
	y.seqStr(2, "system")
	y.seqStr(2, "https://dns.quad9.net/dns-query")
	y.seqStr(2, "9.9.9.9")
	y.seqStr(2, "https://1.1.1.1/dns-query")
	y.seqStr(2, "https://8.8.8.8/dns-query")
	y.section(1, "nameserver")
	y.seqStr(2, "https://1.1.1.1/dns-query")
	y.seqStr(2, "https://8.8.8.8/dns-query")
	y.seqStr(2, "https://dns.quad9.net/dns-query")
	y.seqStr(2, "tls://9.9.9.9")
	y.seqStr(2, "9.9.9.9")
	y.seqStr(2, "system")
}

func writeClashProxies(y *yamlBuilder, vlessUUID string, eps []normalizedEndpoint, names []string) {
	if len(eps) == 0 {
		y.kvEmptySeq(0, "proxies")
		return
	}
	y.section(0, "proxies")
	for i, ep := range eps {
		uuid := ep.clientUUID
		if uuid == "" {
			uuid = vlessUUID
		}
		writeClashProxy(y, names[i], uuid, ep)
	}
}

func writeClashProxy(y *yamlBuilder, name, vlessUUID string, ep normalizedEndpoint) {
	y.seqMapFirstStr(1, "name", name)
	y.kvStr(2, "type", ep.protocol)
	y.kvStr(2, "server", ep.host)
	y.kvInt(2, "port", ep.port)
	switch ep.protocol {
	case ProtocolHysteria2:
		writeClashHysteria2Opts(y, vlessUUID, ep)
	case ProtocolTUIC:
		writeClashTUICOpts(y, vlessUUID, ep)
	case ProtocolAnyTLS:
		writeClashAnyTLSOpts(y, vlessUUID, ep)
	default:
		y.kvStr(2, "uuid", vlessUUID)
		writeClashNetworkHeader(y, ep)
		writeClashSecurityOpts(y, ep)
		writeClashTransportOpts(y, ep)
	}
}

func writeClashHysteria2Opts(y *yamlBuilder, vlessUUID string, ep normalizedEndpoint) {
	y.kvStr(2, "password", ep.effectivePassword(vlessUUID))
	if ep.portHopping != "" {
		y.kvStr(2, "ports", ep.portHopping)
	}
	if ep.upMbps > 0 {
		y.kvStr(2, "up", strconv.Itoa(ep.upMbps)+" Mbps")
	}
	if ep.downMbps > 0 {
		y.kvStr(2, "down", strconv.Itoa(ep.downMbps)+" Mbps")
	}
	if ep.obfs != "" {
		y.kvStr(2, "obfs", ep.obfs)
		if ep.obfsPassword != "" {
			y.kvStr(2, "obfs-password", ep.obfsPassword)
		}
	}
	writeClashCommonTLSFields(y, ep, true)
}

func writeClashTUICOpts(y *yamlBuilder, vlessUUID string, ep normalizedEndpoint) {
	y.kvStr(2, "uuid", vlessUUID)
	y.kvStr(2, "password", ep.effectivePassword(vlessUUID))
	if ep.congestionControl != "" {
		y.kvStr(2, "congestion-controller", ep.congestionControl)
	}
	if ep.udpRelayMode != "" {
		y.kvStr(2, "udp-relay-mode", ep.udpRelayMode)
	}
	if ep.zeroRTTHandshake {
		y.kvBool(2, "reduce-rtt", true)
	}
	writeClashCommonTLSFields(y, ep, false)
	y.kvBool(2, "udp", true)
}

func writeClashAnyTLSOpts(y *yamlBuilder, vlessUUID string, ep normalizedEndpoint) {
	y.kvStr(2, "password", ep.effectivePassword(vlessUUID))
	if sec, ok := parseDurationSeconds(ep.idleSessionCheckInterval); ok {
		y.kvInt(2, "idle-session-check-interval", sec)
	}
	if sec, ok := parseDurationSeconds(ep.idleSessionTimeout); ok {
		y.kvInt(2, "idle-session-timeout", sec)
	}
	if ep.minIdleSession > 0 {
		y.kvInt(2, "min-idle-session", ep.minIdleSession)
	}
	writeClashCommonTLSFields(y, ep, false)
	if ep.fingerprint != "" {
		y.kvStr(2, "client-fingerprint", ep.fingerprint)
	}
	y.kvBool(2, "udp", true)
}

func writeClashCommonTLSFields(y *yamlBuilder, ep normalizedEndpoint, includeFingerprint bool) {
	if ep.sni != "" {
		y.kvStr(2, "sni", ep.sni)
	}
	if ep.tlsInsecure {
		y.kvBool(2, "skip-cert-verify", true)
	}
	if includeFingerprint && ep.fingerprint != "" {
		y.kvStr(2, "fingerprint", ep.fingerprint)
	}
	if len(ep.alpn) > 0 {
		y.section(2, "alpn")
		for _, a := range ep.alpn {
			y.seqStr(3, a)
		}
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

func writeClashSecurityOpts(y *yamlBuilder, ep normalizedEndpoint) {
	if ep.security == SecurityNone {
		y.kvBool(2, "tls", false)
		y.kvBool(2, "udp", true)
		return
	}
	y.kvBool(2, "tls", true)
	y.kvBool(2, "udp", true)
	if ep.sni != "" || ep.security == SecurityReality {
		y.kvStr(2, "servername", ep.sni)
	}
	if ep.tlsInsecure {
		y.kvBool(2, "skip-cert-verify", true)
	}
	y.kvStr(2, "client-fingerprint", ep.fingerprint)
	if len(ep.alpn) > 0 {
		y.section(2, "alpn")
		for _, a := range ep.alpn {
			y.seqStr(3, a)
		}
	}
	if ep.security == SecurityReality {
		y.section(2, "reality-opts")
		y.kvStr(3, "public-key", ep.publicKey)
		y.kvStr(3, "short-id", ep.shortID)
		y.kvBool(3, "support-x25519mlkem768", true)
	}
}

func writeClashNetworkHeader(y *yamlBuilder, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		y.kvStr(2, "network", "tcp")
		if ep.flow != "" {
			y.kvStr(2, "flow", ep.flow)
		}
	case TransportWS, TransportHTTPUpgrade:
		y.kvStr(2, "network", "ws")
	case TransportGRPC:
		y.kvStr(2, "network", "grpc")
	case TransportHTTP:
		y.kvStr(2, "network", "h2")
	default:
		y.kvStr(2, "network", "xhttp")
	}
}

func writeClashTransportOpts(y *yamlBuilder, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		// Vision/TCP uses flow and omits transport-specific *-opts blocks.
	case TransportWS:
		writeClashWSOpts(y, ep, false)
	case TransportHTTPUpgrade:
		writeClashWSOpts(y, ep, true)
	case TransportGRPC:
		y.section(2, "grpc-opts")
		y.kvStr(3, "grpc-service-name", ep.effectiveGRPCServiceName())
	case TransportHTTP:
		y.section(2, "h2-opts")
		y.kvStr(3, "path", ep.xhttpPath)
		if host := ep.effectiveHTTPHost(); host != "" {
			y.section(3, "host")
			y.seqStr(4, host)
		}
	default:
		writeClashXHTTPOpts(y, ep)
	}
}

func writeClashWSOpts(y *yamlBuilder, ep normalizedEndpoint, httpUpgrade bool) {
	y.section(2, "ws-opts")
	y.kvStr(3, "path", ep.xhttpPath)
	if host := ep.effectiveHTTPHost(); host != "" {
		y.section(3, "headers")
		y.kvStr(4, "Host", host)
	}
	if httpUpgrade {
		y.kvBool(3, "v2ray-http-upgrade", true)
	}
}

func writeClashXHTTPOpts(y *yamlBuilder, ep normalizedEndpoint) {
	y.section(2, "xhttp-opts")
	y.kvStr(3, "path", ep.xhttpPath)
	y.kvStr(3, "mode", ep.xhttpMode)
	if host := ep.effectiveHTTPHost(); host != "" {
		y.kvStr(3, "host", host)
	}
	if padding := ep.effectiveXPaddingBytes(); padding != "" {
		y.kvStr(3, "x-padding-bytes", padding)
	}
	if ep.xhttpExtra != nil {
		if ep.xhttpExtra.NoGRPCHeader != nil {
			y.kvBool(3, "no-grpc-header", *ep.xhttpExtra.NoGRPCHeader)
		}
		if ep.xhttpExtra.SCMaxEachPostBytes != nil {
			_ = y.writeMapEntry(3, "sc-max-each-post-bytes", ep.xhttpExtra.SCMaxEachPostBytes)
		}
		if ep.xhttpExtra.SCMinPostsIntervalMs != nil {
			_ = y.writeMapEntry(3, "sc-min-posts-interval-ms", ep.xhttpExtra.SCMinPostsIntervalMs)
		}
		if len(ep.xhttpExtra.DownloadSettings) > 0 {
			_ = y.writeMapEntry(3, "download-settings", ep.xhttpExtra.DownloadSettings)
		}
	}
	writeClashXHTTPReuseSettings(y, ep.effectiveXMux())
}

func writeClashXHTTPReuseSettings(y *yamlBuilder, xmux *XHTTPXMux) {
	if xmux == nil {
		y.section(3, "reuse-settings")
		y.kvStr(4, "max-concurrency", "16-32")
		y.kvStr(4, "c-max-reuse-times", "0")
		y.kvStr(4, "h-max-reusable-secs", "1800-3000")
		y.kvInt(4, "h-keep-alive-period", 0)
		return
	}
	if isXMuxAllEmpty(xmux) {
		return
	}
	y.section(3, "reuse-settings")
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
			y.kvStr(4, kv.key, kv.val)
		}
	}
	y.kvInt(4, "h-keep-alive-period", xmux.HKeepAlivePeriod)
}

func writeClashProxyGroups(y *yamlBuilder, names []string) {
	y.section(0, "proxy-groups")
	y.seqMapFirstStr(1, "name", clashSelectorName)
	y.kvStr(2, "type", "select")
	y.section(2, "proxies")
	if len(names) > 0 {
		y.seqStr(3, clashURLTestName)
		for _, name := range names {
			y.seqStr(3, name)
		}
	}
	y.seqStr(3, clashDirectName)

	if len(names) > 0 {
		y.seqMapFirstStr(1, "name", clashURLTestName)
		y.kvStr(2, "type", "url-test")
		y.kvStr(2, "url", clashProbeURL)
		y.kvInt(2, "interval", 300)
		y.kvInt(2, "tolerance", 50)
		y.section(2, "proxies")
		for _, name := range names {
			y.seqStr(3, name)
		}
	}
}

func writeClashRules(y *yamlBuilder) {
	y.section(0, "rules")
	y.seqStr(1, "GEOIP,PRIVATE,DIRECT,no-resolve")
	y.seqStr(1, "MATCH,"+clashSelectorName)
}

type yamlBuilder struct {
	b strings.Builder
}

func (y *yamlBuilder) indent(level int) {
	for i := 0; i < level; i++ {
		y.b.WriteString("  ")
	}
}

func (y *yamlBuilder) section(level int, key string) {
	y.indent(level)
	y.b.WriteString(key)
	y.b.WriteString(":\n")
}

func (y *yamlBuilder) kvStr(level int, key, val string) {
	y.indent(level)
	y.b.WriteString(key)
	y.b.WriteString(": ")
	y.b.WriteString(yamlQuote(val))
	y.b.WriteByte('\n')
}

func (y *yamlBuilder) kvInt(level int, key string, val int) {
	y.indent(level)
	y.b.WriteString(key)
	y.b.WriteString(": ")
	y.b.WriteString(strconv.Itoa(val))
	y.b.WriteByte('\n')
}

func (y *yamlBuilder) kvBool(level int, key string, val bool) {
	y.indent(level)
	y.b.WriteString(key)
	y.b.WriteString(": ")
	if val {
		y.b.WriteString("true\n")
	} else {
		y.b.WriteString("false\n")
	}
}

func (y *yamlBuilder) kvEmptySeq(level int, key string) {
	y.indent(level)
	y.b.WriteString(key)
	y.b.WriteString(": []\n")
}

func (y *yamlBuilder) seqStr(level int, val string) {
	y.indent(level)
	y.b.WriteString("- ")
	y.b.WriteString(yamlQuote(val))
	y.b.WriteByte('\n')
}

func (y *yamlBuilder) seqMapFirstStr(level int, key, val string) {
	y.indent(level)
	y.b.WriteString("- ")
	y.b.WriteString(key)
	y.b.WriteString(": ")
	y.b.WriteString(yamlQuote(val))
	y.b.WriteByte('\n')
}

func (y *yamlBuilder) writeMapEntry(level int, key string, val any) error {
	formattedKey, err := formatYAMLKey(key)
	if err != nil {
		return err
	}
	y.indent(level)
	return y.writeMapEntryNoIndent(level+1, formattedKey, val)
}

func (y *yamlBuilder) writeSeqItem(level int, item any) error {
	if y.writeSeqScalarItem(level, item) {
		return nil
	}
	switch v := item.(type) {
	case map[string]any:
		return y.writeSeqMapItem(level, v)
	case []any:
		y.indent(level)
		if len(v) == 0 {
			y.b.WriteString("- []\n")
			return nil
		}
		y.b.WriteString("-\n")
		for _, sub := range v {
			if err := y.writeSeqItem(level+1, sub); err != nil {
				return err
			}
		}
		return nil
	case []string:
		y.indent(level)
		if len(v) == 0 {
			y.b.WriteString("- []\n")
			return nil
		}
		y.b.WriteString("-\n")
		for _, s := range v {
			y.seqStr(level+1, s)
		}
		return nil
	default:
		return fmt.Errorf("unsupported YAML sequence item type %T", item)
	}
}

func (y *yamlBuilder) writeSeqScalarItem(level int, item any) bool {
	switch v := item.(type) {
	case nil:
		y.indent(level)
		y.b.WriteString("- null\n")
	case bool:
		y.indent(level)
		if v {
			y.b.WriteString("- true\n")
		} else {
			y.b.WriteString("- false\n")
		}
	case int:
		y.indent(level)
		y.b.WriteString("- ")
		y.b.WriteString(strconv.Itoa(v))
		y.b.WriteByte('\n')
	case int64:
		y.indent(level)
		y.b.WriteString("- ")
		y.b.WriteString(strconv.FormatInt(v, 10))
		y.b.WriteByte('\n')
	case float64:
		y.indent(level)
		y.b.WriteString("- ")
		y.b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
		y.b.WriteByte('\n')
	case string:
		y.seqStr(level, v)
	default:
		return false
	}
	return true
}

func (y *yamlBuilder) writeSeqMapItem(level int, m map[string]any) error {
	if len(m) == 0 {
		y.indent(level)
		y.b.WriteString("- {}\n")
		return nil
	}
	keys := sortedMapKeys(m)
	// Place "name" first when present for clean Clash readability.
	for i, k := range keys {
		if k == "name" && i > 0 {
			copy(keys[1:i+1], keys[:i])
			keys[0] = "name"
			break
		}
	}
	firstKey := keys[0]
	firstFormatted, err := formatYAMLKey(firstKey)
	if err != nil {
		return err
	}
	y.indent(level)
	y.b.WriteString("- ")
	if err := y.writeMapEntryNoIndent(level+1, firstFormatted, m[firstKey]); err != nil {
		return err
	}
	for _, k := range keys[1:] {
		if err := y.writeMapEntry(level+1, k, m[k]); err != nil {
			return err
		}
	}
	return nil
}

func (y *yamlBuilder) writeMapEntryNoIndent(childLevel int, formattedKey string, val any) error {
	if handled := y.writeMapScalarNoIndent(formattedKey, val); handled {
		return nil
	}
	switch v := val.(type) {
	case []any:
		if len(v) == 0 {
			y.b.WriteString(formattedKey)
			y.b.WriteString(": []\n")
			return nil
		}
		y.b.WriteString(formattedKey)
		y.b.WriteString(":\n")
		for _, item := range v {
			if err := y.writeSeqItem(childLevel, item); err != nil {
				return err
			}
		}
	case []string:
		if len(v) == 0 {
			y.b.WriteString(formattedKey)
			y.b.WriteString(": []\n")
			return nil
		}
		y.b.WriteString(formattedKey)
		y.b.WriteString(":\n")
		for _, s := range v {
			y.seqStr(childLevel, s)
		}
	case map[string]any:
		if len(v) == 0 {
			y.b.WriteString(formattedKey)
			y.b.WriteString(": {}\n")
			return nil
		}
		y.b.WriteString(formattedKey)
		y.b.WriteString(":\n")
		for _, ck := range sortedMapKeys(v) {
			if err := y.writeMapEntry(childLevel, ck, v[ck]); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported YAML value type %T", val)
	}
	return nil
}

func (y *yamlBuilder) writeMapScalarNoIndent(formattedKey string, val any) bool {
	y.b.WriteString(formattedKey)
	y.b.WriteString(": ")
	switch v := val.(type) {
	case nil:
		y.b.WriteString("null\n")
	case bool:
		if v {
			y.b.WriteString("true\n")
		} else {
			y.b.WriteString("false\n")
		}
	case int:
		y.b.WriteString(strconv.Itoa(v))
		y.b.WriteByte('\n')
	case int64:
		y.b.WriteString(strconv.FormatInt(v, 10))
		y.b.WriteByte('\n')
	case float64:
		y.b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
		y.b.WriteByte('\n')
	case string:
		y.b.WriteString(yamlQuote(v))
		y.b.WriteByte('\n')
	default:
		// Undo the ": " suffix if val is composite.
		s := y.b.String()
		y.b.Reset()
		y.b.WriteString(strings.TrimSuffix(s, formattedKey+": "))
		return false
	}
	return true
}

func formatYAMLKey(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("empty YAML map key")
	}
	if err := validateNoControl(key, "yaml.key"); err != nil {
		return "", err
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.'
		if !ok {
			return yamlQuote(key), nil
		}
	}
	return key, nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (y *yamlBuilder) String() string {
	return y.b.String()
}

var yamlRuneEscapes = map[rune]string{
	'\\':   `\\`,
	'"':    `\"`,
	'\x00': `\0`,
	'\a':   `\a`,
	'\b':   `\b`,
	'\t':   `\t`,
	'\n':   `\n`,
	'\v':   `\v`,
	'\f':   `\f`,
	'\r':   `\r`,
	0x1b:   `\e`,
	0x85:   `\N`,
	0x2028: `\L`,
	0x2029: `\P`,
}

// yamlQuote encodes s as a YAML 1.2 double-quoted scalar, escaping quotes,
// backslashes, control characters, and Unicode line separators so arbitrary
// strings can never inject YAML structure or change scalar types.
func yamlQuote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, s[i])
			i++
			continue
		}
		i += size
		if esc, ok := yamlRuneEscapes[r]; ok {
			b.WriteString(esc)
		} else if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			fmt.Fprintf(&b, `\x%02x`, r)
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
