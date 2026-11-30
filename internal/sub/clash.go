package sub

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return "", err
	}

	reserved := map[string]struct{}{
		clashSelectorName: {},
		clashURLTestName:  {},
		clashDirectName:   {},
		clashRejectName:   {},
	}
	names := deduplicateTags(eps, reserved)

	var y yamlBuilder
	writeClashBaseConfig(&y)
	writeClashProxies(&y, p.VLESSUUID, eps, names)
	writeClashProxyGroups(&y, names)
	writeClashRules(&y)

	return y.String(), nil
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
	y.kvStr(2, "type", "vless")
	y.kvStr(2, "server", ep.host)
	y.kvInt(2, "port", ep.port)
	y.kvStr(2, "uuid", vlessUUID)
	writeClashNetworkHeader(y, ep)
	y.kvBool(2, "tls", true)
	y.kvBool(2, "udp", true)
	y.kvStr(2, "servername", ep.sni)
	y.kvStr(2, "client-fingerprint", ep.fingerprint)
	y.section(2, "reality-opts")
	y.kvStr(3, "public-key", ep.publicKey)
	y.kvStr(3, "short-id", ep.shortID)
	y.kvBool(3, "support-x25519mlkem768", true)
	writeClashTransportOpts(y, ep)
}

func writeClashNetworkHeader(y *yamlBuilder, ep normalizedEndpoint) {
	switch ep.transport {
	case TransportTCP:
		y.kvStr(2, "network", "tcp")
		if ep.flow != "" {
			y.kvStr(2, "flow", ep.flow)
		}
	case TransportWS:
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
		y.section(2, "ws-opts")
		y.kvStr(3, "path", ep.xhttpPath)
		if ep.sni != "" {
			y.section(3, "headers")
			y.kvStr(4, "Host", ep.sni)
		}
	case TransportGRPC:
		serviceName := strings.TrimPrefix(ep.xhttpPath, "/")
		if serviceName == "" {
			serviceName = "grpc"
		}
		y.section(2, "grpc-opts")
		y.kvStr(3, "grpc-service-name", serviceName)
	case TransportHTTP:
		y.section(2, "h2-opts")
		y.kvStr(3, "path", ep.xhttpPath)
		if ep.sni != "" {
			y.section(3, "host")
			y.seqStr(4, ep.sni)
		}
	default:
		y.section(2, "xhttp-opts")
		y.kvStr(3, "path", ep.xhttpPath)
		y.kvStr(3, "mode", ep.xhttpMode)
		if ep.sni != "" {
			y.kvStr(3, "host", ep.sni)
		}
		if ep.xPaddingBytes != "" {
			y.kvStr(3, "x-padding-bytes", ep.xPaddingBytes)
		}
		writeClashXHTTPReuseSettings(y, ep.xmux)
	}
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
	if xmux.MaxConcurrency == "" &&
		xmux.MaxConnections == "" &&
		xmux.CMaxReuseTimes == "" &&
		xmux.HMaxRequestTimes == "" &&
		xmux.HMaxReusableSecs == "" &&
		xmux.HKeepAlivePeriod == 0 {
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
