package sub

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestRenderClash_ValidStructureAndIPv6Quoting(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err, "RenderClashAt")

	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "generated Clash YAML failed strict parse:\n%s", yamlOut)

	assert.Equal(t, "true", parsed.root["ipv6"], "expected top-level ipv6: true in Clash YAML")
	assert.Equal(t, "true", parsed.dns["enable"], "expected dns.enable: true in Clash YAML")
	assert.Equal(t, "true", parsed.dns["ipv6"], "expected dns.ipv6: true in Clash YAML")
	assert.Equal(t, "fake-ip", parsed.dns["enhanced-mode"], "expected dns.enhanced-mode: fake-ip")
	assert.NotEmpty(t, parsed.dnsLists["default-nameserver"], "expected dns.default-nameserver")
	assert.NotEmpty(t, parsed.dnsLists["proxy-server-nameserver"], "expected dns.proxy-server-nameserver")
	assert.NotEmpty(t, parsed.dnsLists["nameserver"], "expected dns.nameserver")

	require.Len(t, parsed.proxies, 2)
	assert.Equal(t, "Relay 1", parsed.proxies[0]["name"])
	assert.Equal(t, "198.51.100.10", parsed.proxies[0]["server"])
	assert.Equal(t, "chrome", parsed.proxies[0]["client-fingerprint"])
	assert.Equal(t, "true", parsed.proxies[0]["reality-opts.support-x25519mlkem768"])
	assert.Equal(t, "2001:db8::10", parsed.proxies[1]["server"])
	assert.Equal(t, "firefox", parsed.proxies[1]["client-fingerprint"])
	assert.Equal(t, "true", parsed.proxies[1]["reality-opts.support-x25519mlkem768"])
	assert.Contains(t, yamlOut, `server: "2001:db8::10"`, "expected IPv6 server to be double-quoted in YAML")

	require.Len(t, parsed.groups, 2)
	assert.Equal(t, "Waygate", parsed.groups[0].name)
	assert.Equal(t, "select", parsed.groups[0].kind)
	assert.Equal(t, "Auto", parsed.groups[1].name)
	assert.Equal(t, "url-test", parsed.groups[1].kind)
	assert.GreaterOrEqual(t, len(parsed.rules), 2)
}

func TestRenderClash_ZeroYAMLInjectionViaLabelsAndSNIs(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	maliciousLabels := []string{
		"Relay\n  - name: \"pwned\"\n    type: socks5\n    server: \"203.0.113.99\"",
		"Relay\r\n  - name: pwned",
		`Relay" : true # injected`,
		`Relay' &anchor *alias [a, b] {k: v}`,
		"true",
		"null",
		"~",
		"12345",
		"Relay\u2028  - name: ls_inject\u2029  - name: ps_inject\u0085  - name: nel_inject",
		"Relay\u2026ellipsis\u2028ls\u2029ps",
		"Relay\x00\x07\x1b\\backslash",
	}

	for i, lbl := range maliciousLabels {
		t.Run(fmt.Sprintf("label_%d", i), func(t *testing.T) {
			p := sampleActiveProfile(now)
			p.Endpoints = p.Endpoints[:1]
			p.Endpoints[0].Label = lbl

			yamlOut, err := RenderClashAt(p, now)
			require.NoError(t, err, "RenderClashAt")

			parsed, err := parseStrictClashYAML(yamlOut)
			require.NoErrorf(t, err, "strict YAML parse failed for label %q:\n%s", lbl, yamlOut)

			// Exactly 1 proxy must exist — injection must never spawn another entry.
			require.Lenf(t, parsed.proxies, 1, "YAML injection for label %q:\n%s", lbl, yamlOut)
			// Round-tripped decoded scalar must equal exact original label.
			assert.Equal(t, lbl, parsed.proxies[0]["name"])
			assert.NotContains(t, parsed.proxies[0], "pwned", "unexpected injected key in proxy map")
		})
	}

	// Printable YAML-special SNIs must be safely quoted; newline/control SNIs must fail closed.
	t.Run("sni_printable_special_quoted", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.Endpoints = p.Endpoints[:1]
		p.Endpoints[0].SNI = `evil.example.com":true#comment`

		yamlOut, err := RenderClashAt(p, now)
		require.NoError(t, err, "RenderClashAt")
		parsed, err := parseStrictClashYAML(yamlOut)
		require.NoErrorf(t, err, "strict YAML parse failed:\n%s", yamlOut)
		require.Len(t, parsed.proxies, 1)
		assert.Equal(t, p.Endpoints[0].SNI, parsed.proxies[0]["servername"])
	})

	t.Run("sni_newline_rejected_fail_closed", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.Endpoints = p.Endpoints[:1]
		p.Endpoints[0].SNI = "relay.example.com\n  - name: pwned"

		_, err := RenderClashAt(p, now)
		require.ErrorIs(t, err, ErrInvalidProfile, "newline in SNI")
	})
}

func TestRenderClash_InactiveAndEmpty(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	pEmpty := sampleActiveProfile(now)
	pEmpty.Endpoints = nil
	out, err := RenderClashAt(pEmpty, now)
	require.NoError(t, err, "empty active profile")
	assert.Contains(t, out, "proxies: []\n")

	pExpired := sampleActiveProfile(now)
	pExpired.Status = StatusExpired
	out, err = RenderClashAt(pExpired, now)
	require.ErrorIs(t, err, ErrProfileInactive)
	assert.Empty(t, out)
}

func TestRenderClash_VisionAndTCPTransport(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints[0].Transport = TransportVision
	p.Endpoints[1].Transport = TransportTCP

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err, "RenderClashAt(vision)")

	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)
	require.Len(t, parsed.proxies, 2)
	assert.NotContains(t, yamlOut, "xhttp-opts:", "vision/tcp Clash YAML must omit xhttp-opts")
	for i, px := range parsed.proxies {
		assert.Equalf(t, "tcp", px["network"], "proxy[%d].network", i)
		assert.Equalf(t, "xtls-rprx-vision", px["flow"], "proxy[%d].flow", i)
		assert.NotContainsf(t, px, "xhttp-opts.path", "proxy[%d] unexpectedly emitted xhttp-opts.path", i)
		assert.NotContainsf(t, px, "ws-opts.path", "proxy[%d] unexpectedly emitted ws-opts.path", i)
		assert.NotContainsf(t, px, "grpc-opts.grpc-service-name", "proxy[%d] unexpectedly emitted grpc-opts", i)
		assert.NotEmptyf(t, px["reality-opts.public-key"], "proxy[%d] missing reality-opts.public-key", i)
		assert.Equalf(t, "true", px["reality-opts.support-x25519mlkem768"], "proxy[%d] missing reality-opts.support-x25519mlkem768", i)
	}

	// Flow with YAML injection characters (newline) must fail closed.
	pBad := sampleActiveProfile(now)
	pBad.Endpoints = pBad.Endpoints[:1]
	pBad.Endpoints[0].Transport = TransportVision
	pBad.Endpoints[0].Flow = "xtls-rprx-vision\n  - name: pwned"
	_, err = RenderClashAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile, "newline in flow")
}

func TestRenderClash_DefaultAndExplicitFingerprint(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "Default XHTTP",
			Host:      "198.51.100.10",
			SNI:       "default.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			ShortID:   "01020304",
		},
		{
			Label:       "Explicit Chrome",
			Host:        "198.51.100.11",
			SNI:         "chrome.example.com",
			PublicKey:   "test-reality-pubkey-example-0002",
			ShortID:     "05060708",
			Fingerprint: "chrome",
			Transport:   TransportVision,
		},
		{
			Label:       "Explicit Safari",
			Host:        "198.51.100.12",
			SNI:         "safari.example.com",
			PublicKey:   "test-reality-pubkey-example-0003",
			ShortID:     "090a0b0c",
			Fingerprint: "safari",
			Transport:   TransportWS,
		},
	}

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)
	require.Len(t, parsed.proxies, 3)

	assert.Equal(t, "firefox", parsed.proxies[0]["client-fingerprint"])
	assert.Equal(t, "chrome", parsed.proxies[1]["client-fingerprint"])
	assert.Equal(t, "safari", parsed.proxies[2]["client-fingerprint"])
	for i, px := range parsed.proxies {
		assert.Equalf(t, "true", px["reality-opts.support-x25519mlkem768"], "proxy[%d] support-x25519mlkem768", i)
	}
}

func TestRenderClash_DNSResilienceAndFakeIP(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)

	assert.Equal(t, "true", parsed.dns["enable"])
	assert.Equal(t, "true", parsed.dns["ipv6"])
	assert.Equal(t, "fake-ip", parsed.dns["enhanced-mode"])
	assert.Equal(t, "198.18.0.1/16", parsed.dns["fake-ip-range"])
	assert.Contains(t, parsed.dnsLists["fake-ip-filter"], "*.lan")
	assert.Contains(t, parsed.dnsLists["fake-ip-filter"], "*.local")

	defaultNS := parsed.dnsLists["default-nameserver"]
	require.NotEmpty(t, defaultNS)
	assert.Contains(t, defaultNS, "9.9.9.9")

	proxyNS := parsed.dnsLists["proxy-server-nameserver"]
	require.NotEmpty(t, proxyNS)
	assert.Contains(t, proxyNS, "system")
	assert.Contains(t, proxyNS, "9.9.9.9")

	nameservers := parsed.dnsLists["nameserver"]
	assert.Contains(t, nameservers, "https://1.1.1.1/dns-query")
	assert.Contains(t, nameservers, "https://8.8.8.8/dns-query")
	// Must include non-1.1.1.1/8.8.8.8 fallback resolvers so fake-ip still works when direct DoH is blocked.
	var hasNonBlockedFallback bool
	for _, ns := range nameservers {
		if ns != "https://1.1.1.1/dns-query" && ns != "https://8.8.8.8/dns-query" {
			hasNonBlockedFallback = true
			break
		}
	}
	assert.True(t, hasNonBlockedFallback, "dns.nameserver must include resilient fallback alongside 1.1.1.1/8.8.8.8 DoH")
	assert.Contains(t, nameservers, "system")
}

func TestRenderClash_XHTTPOptsAndXMux(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "XHTTP Defaults",
			Host:      "198.51.100.10",
			SNI:       "xhttp.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			ShortID:   "01020304",
		},
		{
			Label:         "XHTTP Custom XMux",
			Host:          "198.51.100.11",
			PublicKey:     "test-reality-pubkey-example-0002",
			ShortID:       "05060708",
			XHTTPPath:     "/api/v2/stream",
			XHTTPMode:     "packet-up",
			XPaddingBytes: "200-600",
			XMux: &XHTTPXMux{
				MaxConnections:   "1-8",
				CMaxReuseTimes:   "64-128",
				HMaxRequestTimes: "600-900",
				HMaxReusableSecs: "1800-3000",
				HKeepAlivePeriod: 30,
			},
		},
		{
			Label:     "XHTTP Disabled XMux",
			Host:      "198.51.100.12",
			SNI:       "nomux.example.com",
			PublicKey: "test-reality-pubkey-example-0003",
			ShortID:   "090a0b0c",
			XMux:      &XHTTPXMux{},
		},
	}

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)
	require.Len(t, parsed.proxies, 3)

	px0 := parsed.proxies[0]
	assert.Equal(t, "xhttp", px0["network"])
	assert.Equal(t, "firefox", px0["client-fingerprint"])
	assert.Equal(t, "true", px0["reality-opts.support-x25519mlkem768"])
	assert.Equal(t, "/xhttp", px0["xhttp-opts.path"])
	assert.Equal(t, "stream-one", px0["xhttp-opts.mode"])
	assert.Equal(t, "xhttp.example.com", px0["xhttp-opts.host"])
	assert.Equal(t, "100-1000", px0["xhttp-opts.x-padding-bytes"])
	assert.Equal(t, "16-32", px0["xhttp-opts.reuse-settings.max-concurrency"])
	assert.Equal(t, "0", px0["xhttp-opts.reuse-settings.c-max-reuse-times"])
	assert.Equal(t, "1800-3000", px0["xhttp-opts.reuse-settings.h-max-reusable-secs"])
	assert.Equal(t, "0", px0["xhttp-opts.reuse-settings.h-keep-alive-period"])

	px1 := parsed.proxies[1]
	assert.Equal(t, "/api/v2/stream", px1["xhttp-opts.path"])
	assert.Equal(t, "packet-up", px1["xhttp-opts.mode"])
	assert.NotContains(t, px1, "xhttp-opts.host")
	assert.Equal(t, "200-600", px1["xhttp-opts.x-padding-bytes"])
	assert.Equal(t, "1-8", px1["xhttp-opts.reuse-settings.max-connections"])
	assert.NotContains(t, px1, "xhttp-opts.reuse-settings.max-concurrency")
	assert.Equal(t, "64-128", px1["xhttp-opts.reuse-settings.c-max-reuse-times"])
	assert.Equal(t, "600-900", px1["xhttp-opts.reuse-settings.h-max-request-times"])
	assert.Equal(t, "1800-3000", px1["xhttp-opts.reuse-settings.h-max-reusable-secs"])
	assert.Equal(t, "30", px1["xhttp-opts.reuse-settings.h-keep-alive-period"])

	px2 := parsed.proxies[2]
	assert.NotContains(t, px2, "xhttp-opts.reuse-settings.max-concurrency")
	assert.NotContains(t, px2, "xhttp-opts.reuse-settings.h-keep-alive-period")

	// Invalid XMux parameters fail closed.
	invalidXMuxCases := []struct {
		name string
		xmux XHTTPXMux
	}{
		{"newline_in_max_concurrency", XHTTPXMux{MaxConcurrency: "16-32\npwned: true"}},
		{"space_in_max_connections", XHTTPXMux{MaxConnections: "1 8"}},
		{"keepalive_below_minus_one", XHTTPXMux{HKeepAlivePeriod: -2}},
		{"mutually_exclusive_concurrency_and_connections", XHTTPXMux{MaxConcurrency: "16-32", MaxConnections: "1-8"}},
	}
	for _, tc := range invalidXMuxCases {
		t.Run(tc.name, func(t *testing.T) {
			pBad := sampleActiveProfile(now)
			pBad.Endpoints = pBad.Endpoints[:1]
			pBad.Endpoints[0].XMux = &tc.xmux
			_, err := RenderClashAt(pBad, now)
			require.ErrorIs(t, err, ErrInvalidProfile)
		})
	}
}

func TestRenderClash_WSGRPCAndHTTPTransports(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "WS Edge",
			Host:      "198.51.100.12",
			Port:      443,
			SNI:       "ws.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			ShortID:   "01020304",
			Transport: TransportWS,
			XHTTPPath: "/ws-tunnel",
		},
		{
			Label:     "gRPC Edge",
			Host:      "198.51.100.13",
			Port:      443,
			SNI:       "grpc.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
			ShortID:   "05060708",
			Transport: TransportGRPC,
			XHTTPPath: "/waygate-grpc",
		},
		{
			Label:     "gRPC Root Path Fallback",
			Host:      "198.51.100.14",
			Port:      443,
			SNI:       "grpc2.example.com",
			PublicKey: "test-reality-pubkey-example-0003",
			ShortID:   "090a0b0c",
			Transport: TransportGRPC,
			XHTTPPath: "/",
		},
		{
			Label:     "HTTP Edge",
			Host:      "198.51.100.15",
			Port:      443,
			SNI:       "h2.example.com",
			PublicKey: "test-reality-pubkey-example-0004",
			ShortID:   "0d0e0f10",
			Transport: TransportHTTP,
			XHTTPPath: "/h2-path",
		},
	}

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)
	require.Len(t, parsed.proxies, 4)

	assert.NotContains(t, yamlOut, "xhttp-opts:", "non-xhttp Clash YAML must omit xhttp-opts")
	for i, px := range parsed.proxies {
		assert.Equalf(t, "firefox", px["client-fingerprint"], "proxy[%d] default fingerprint", i)
		assert.Equalf(t, "true", px["reality-opts.support-x25519mlkem768"], "proxy[%d] support-x25519mlkem768", i)
		assert.NotContainsf(t, px, "flow", "proxy[%d] non-tcp must omit flow", i)
	}

	ws := parsed.proxies[0]
	assert.Equal(t, "ws", ws["network"])
	assert.Equal(t, "/ws-tunnel", ws["ws-opts.path"])
	assert.Equal(t, "ws.example.com", ws["ws-opts.headers.Host"])

	grpc1 := parsed.proxies[1]
	assert.Equal(t, "grpc", grpc1["network"])
	assert.Equal(t, "waygate-grpc", grpc1["grpc-opts.grpc-service-name"])

	grpc2 := parsed.proxies[2]
	assert.Equal(t, "grpc", grpc2["network"])
	assert.Equal(t, "grpc", grpc2["grpc-opts.grpc-service-name"])

	h2 := parsed.proxies[3]
	assert.Equal(t, "h2", h2["network"])
	assert.Equal(t, "/h2-path", h2["h2-opts.path"])
	assert.Equal(t, []string{"h2.example.com"}, parsed.proxyLists[3]["h2-opts.host"])
}

// Minimal strict YAML parser for the emitted Clash document structure.
// It validates indentation, rejects unescaped control characters/multiline splits,
// and decodes YAML 1.2 double-quoted scalars back to exact Go strings.
type parsedClashDoc struct {
	root       map[string]string
	dns        map[string]string
	dnsLists   map[string][]string
	proxies    []map[string]string
	proxyLists []map[string][]string
	groups     []parsedClashGroup
	rules      []string
}

type parsedClashGroup struct {
	name    string
	kind    string
	proxies []string
}

func parseStrictClashYAML(src string) (*parsedClashDoc, error) {
	doc := &parsedClashDoc{
		root:     make(map[string]string),
		dns:      make(map[string]string),
		dnsLists: make(map[string][]string),
	}
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")

	section := ""
	subSection := ""
	subSubSection := ""
	var curProxy map[string]string
	var curProxyLists map[string][]string
	var curGroup *parsedClashGroup

	for lineNo, line := range lines {
		if line == "" {
			return nil, fmt.Errorf("line %d: unexpected blank line", lineNo+1)
		}
		if strings.ContainsAny(line, "\r\x00\u2028\u2029\u0085") {
			return nil, fmt.Errorf("line %d: raw forbidden control/line-separator char", lineNo+1)
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent%2 != 0 {
			return nil, fmt.Errorf("line %d: odd indentation %d", lineNo+1, indent)
		}
		trimmed := line[indent:]

		if indent == 0 {
			curProxy = nil
			curProxyLists = nil
			curGroup = nil
			subSection = ""
			subSubSection = ""
			key, val, ok := strings.Cut(trimmed, ":")
			if !ok {
				return nil, fmt.Errorf("line %d: missing colon at root", lineNo+1)
			}
			section = key
			val = strings.TrimSpace(val)
			if val != "" && val != "[]" {
				decoded, err := parseYAMLScalar(val)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				doc.root[key] = decoded
			}
			continue
		}

		switch section {
		case "dns":
			switch {
			case indent == 2 && strings.HasSuffix(trimmed, ":"):
				subSection = strings.TrimSuffix(trimmed, ":")
			case indent == 2:
				subSection = ""
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				doc.dns[k] = v
			case indent == 4 && subSection != "" && strings.HasPrefix(trimmed, "- "):
				v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				doc.dnsLists[subSection] = append(doc.dnsLists[subSection], v)
			default:
				return nil, fmt.Errorf("line %d: unexpected line in dns: %q", lineNo+1, line)
			}

		case "proxies":
			switch {
			case indent == 2 && strings.HasPrefix(trimmed, "- "):
				subSection = ""
				subSubSection = ""
				curProxy = make(map[string]string)
				curProxyLists = make(map[string][]string)
				doc.proxies = append(doc.proxies, curProxy)
				doc.proxyLists = append(doc.proxyLists, curProxyLists)
				rest := strings.TrimPrefix(trimmed, "- ")
				k, v, err := parseYAMLKV(rest)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[k] = v
			case indent == 4 && curProxy != nil:
				subSubSection = ""
				if strings.HasSuffix(trimmed, ":") {
					subSection = strings.TrimSuffix(trimmed, ":")
					continue
				}
				subSection = ""
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[k] = v
			case indent == 6 && curProxy != nil && subSection != "":
				if strings.HasPrefix(trimmed, "- ") {
					v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
					if err != nil {
						return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
					}
					curProxyLists[subSection] = append(curProxyLists[subSection], v)
					continue
				}
				if strings.HasSuffix(trimmed, ":") {
					subSubSection = strings.TrimSuffix(trimmed, ":")
					continue
				}
				subSubSection = ""
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[subSection+"."+k] = v
			case indent == 8 && curProxy != nil && subSection != "" && subSubSection != "":
				prefix := subSection + "." + subSubSection
				if strings.HasPrefix(trimmed, "- ") {
					v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
					if err != nil {
						return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
					}
					curProxyLists[prefix] = append(curProxyLists[prefix], v)
					continue
				}
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[prefix+"."+k] = v
			default:
				return nil, fmt.Errorf("line %d: unexpected line in proxies: %q", lineNo+1, line)
			}

		case "proxy-groups":
			switch {
			case indent == 2 && strings.HasPrefix(trimmed, "- "):
				subSection = ""
				doc.groups = append(doc.groups, parsedClashGroup{})
				curGroup = &doc.groups[len(doc.groups)-1]
				k, v, err := parseYAMLKV(strings.TrimPrefix(trimmed, "- "))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				if k == "name" {
					curGroup.name = v
				}
			case indent == 4 && curGroup != nil:
				if trimmed == "proxies:" {
					subSection = "proxies"
					continue
				}
				subSection = ""
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				if k == "type" {
					curGroup.kind = v
				}
			case indent == 6 && curGroup != nil && subSection == "proxies" && strings.HasPrefix(trimmed, "- "):
				v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curGroup.proxies = append(curGroup.proxies, v)
			default:
				return nil, fmt.Errorf("line %d: unexpected line in proxy-groups: %q", lineNo+1, line)
			}

		case "rules":
			if indent == 2 && strings.HasPrefix(trimmed, "- ") {
				v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				doc.rules = append(doc.rules, v)
			} else {
				return nil, fmt.Errorf("line %d: unexpected line in rules: %q", lineNo+1, line)
			}
		}
	}

	return doc, nil
}

func parseYAMLKV(s string) (string, string, error) {
	k, v, ok := strings.Cut(s, ":")
	if !ok {
		return "", "", fmt.Errorf("missing ':' in %q", s)
	}
	val, err := parseYAMLScalar(strings.TrimSpace(v))
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(k), val, nil
}

func parseYAMLScalar(raw string) (string, error) {
	if raw == "true" || raw == "false" {
		return raw, nil
	}
	if _, err := strconv.Atoi(raw); err == nil {
		return raw, nil
	}
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("expected double-quoted YAML scalar, got %q", raw)
	}
	inner := raw[1 : len(raw)-1]
	var out strings.Builder
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if c == '"' {
			return "", fmt.Errorf("unescaped quote inside double-quoted scalar %q", raw)
		}
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		if i+1 >= len(inner) {
			return "", fmt.Errorf("dangling backslash in %q", raw)
		}
		i++
		switch inner[i] {
		case '\\':
			out.WriteByte('\\')
		case '"':
			out.WriteByte('"')
		case '0':
			out.WriteByte(0)
		case 'a':
			out.WriteByte('\a')
		case 'b':
			out.WriteByte('\b')
		case 't':
			out.WriteByte('\t')
		case 'n':
			out.WriteByte('\n')
		case 'v':
			out.WriteByte('\v')
		case 'f':
			out.WriteByte('\f')
		case 'r':
			out.WriteByte('\r')
		case 'e':
			out.WriteByte(0x1b)
		case 'N':
			out.WriteRune(0x85)
		case 'L':
			out.WriteRune(0x2028)
		case 'P':
			out.WriteRune(0x2029)
		case 'x':
			if i+2 >= len(inner) {
				return "", fmt.Errorf("truncated \\x escape in %q", raw)
			}
			v, err := strconv.ParseUint(inner[i+1:i+3], 16, 8)
			if err != nil {
				return "", err
			}
			out.WriteRune(rune(v))
			i += 2
		default:
			return "", fmt.Errorf("unknown escape \\%c in %q", inner[i], raw)
		}
	}
	return out.String(), nil
}

func TestRenderClash_FullClientExtraHTTPUpgradeSecurityAndTemplates(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	noGRPC := true
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:          "HAProxy L4 XHTTP",
			Host:           "203.0.113.10",
			Port:           8443,
			Security:       SecurityReality,
			SNI:            "l4.example.com",
			HTTPHost:       "cdn.example.com",
			PublicKey:      "test-reality-pubkey-example-0001",
			ShortID:        "01020304",
			ALPN:           []string{"h2"},
			Transport:      TransportXHTTP,
			XHTTPPath:      "/l4-xhttp",
			XHTTPMode:      "packet-up",
			SourceCoreType: "xray",
			EntryCoreType:  "haproxy",
			XHTTPExtra: &XHTTPExtra{
				XPaddingBytes:        "200-500",
				NoGRPCHeader:         &noGRPC,
				SCMaxEachPostBytes:   1000000,
				SCMinPostsIntervalMs: "15-30",
				XMux: &XHTTPXMux{
					MaxConnections:   "2-6",
					HKeepAlivePeriod: 30,
				},
			},
		},
		{
			Label:       "HTTPUpgrade TLS",
			Host:        "198.51.100.25",
			Port:        443,
			Security:    SecurityTLS,
			SNI:         "hu.example.com",
			HTTPHost:    "hu-host.example.com",
			Fingerprint: "safari",
			ALPN:        []string{"http/1.1"},
			Transport:   TransportHTTPUpgrade,
			XHTTPPath:   "/hu-path",
		},
		{
			Label:     "Plain TCP",
			Host:      "10.250.0.15",
			Port:      8080,
			Security:  SecurityNone,
			Transport: TransportTCP,
		},
	}

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "strict Clash YAML parse failed:\n%s", yamlOut)
	require.Len(t, parsed.proxies, 3)

	px0 := parsed.proxies[0]
	assert.Equal(t, "xhttp", px0["network"])
	assert.Equal(t, "true", px0["reality-opts.support-x25519mlkem768"])
	assert.Equal(t, "cdn.example.com", px0["xhttp-opts.host"])
	assert.Equal(t, "200-500", px0["xhttp-opts.x-padding-bytes"])
	assert.Equal(t, "true", px0["xhttp-opts.no-grpc-header"])
	assert.Equal(t, "1000000", px0["xhttp-opts.sc-max-each-post-bytes"])
	assert.Equal(t, "15-30", px0["xhttp-opts.sc-min-posts-interval-ms"])
	assert.Equal(t, "2-6", px0["xhttp-opts.reuse-settings.max-connections"])
	assert.Equal(t, "30", px0["xhttp-opts.reuse-settings.h-keep-alive-period"])
	assert.Equal(t, []string{"h2"}, parsed.proxyLists[0]["alpn"])

	px1 := parsed.proxies[1]
	assert.Equal(t, "ws", px1["network"])
	assert.Equal(t, "true", px1["tls"])
	assert.Equal(t, "safari", px1["client-fingerprint"])
	assert.NotContains(t, px1, "reality-opts.public-key")
	assert.Equal(t, "/hu-path", px1["ws-opts.path"])
	assert.Equal(t, "hu-host.example.com", px1["ws-opts.headers.Host"])
	assert.Equal(t, "true", px1["ws-opts.v2ray-http-upgrade"])

	px2 := parsed.proxies[2]
	assert.Equal(t, "false", px2["tls"])
	assert.NotContains(t, px2, "flow")
	assert.NotContains(t, px2, "reality-opts.public-key")

	// ClashTemplate YAML override merges safely and expands __WAYGATE_PROXIES__.
	tplYAML := `
mixed-port: 9890
log-level: "info"
dns:
  ipv6: false
proxy-groups:
  - name: "CustomSelect"
    type: "select"
    proxies:
      - "__WAYGATE_PROXIES__"
      - "DIRECT"
rules:
  - "MATCH,CustomSelect"
`
	customOut, err := RenderClashWithOptions(p, now, RenderOptions{ClashTemplate: tplYAML})
	require.NoError(t, err)
	assert.Contains(t, customOut, "mixed-port: 9890")
	assert.Contains(t, customOut, `log-level: "info"`)
	assert.Contains(t, customOut, `name: "CustomSelect"`)
	assert.Contains(t, customOut, `- "HAProxy L4 XHTTP"`)
	assert.Contains(t, customOut, `- "MATCH,CustomSelect"`)

	// Invalid ClashTemplate fails closed.
	badClashTemplates := []string{
		"unknown-top-key: true",
		"proxies:\n  - name: evil\n    type: socks5",
		"dns: &anchor\n  enable: true",
		"dns: &a\n  enable: true\nntp: *a",
		"dns:\n  <<: {enable: true}",
		"mode: !custom rule",
		"mode: !!binary aGVsbG8=",
		"mode: !!timestamp 2026-05-01T00:00:00Z",
		"port: 9223372036854775808",
		"mode: rule\n---\nmode: global",
		"true: 1",
		"port: .nan",
		"port: .inf",
		"\tbad-indent: true",
		"mode: \"rule\"\nmode: \"global\"",
		"log-level: \"info\x00\"",
		strings.Repeat("dns:\n  ", 35) + "enable: true",
		func() string {
			var b strings.Builder
			b.WriteString("rules:\n")
			for i := 0; i < maxTemplateYAMLNodes+10; i++ {
				b.WriteString("  - \"DIRECT\"\n")
			}
			return b.String()
		}(),
	}
	for _, bad := range badClashTemplates {
		_, err := RenderClashWithOptions(p, now, RenderOptions{ClashTemplate: bad})
		require.ErrorIsf(t, err, ErrInvalidProfile, "template=%q", bad[:min(len(bad), 60)])
		require.ErrorIsf(t, err, ErrInvalidClientTemplate, "template=%q", bad[:min(len(bad), 60)])
	}

	// Verify real YAML round-trip of flow mappings, escaped single quotes, and long multiline label.
	richTpl := `
dns: {enable: true, ipv6: false}
proxy-groups:
  - name: 'It''s Custom'
    type: select
    proxies:
      - "__WAYGATE_PROXIES__"
      - "DIRECT"
`
	pLong := sampleActiveProfile(now)
	pLong.Endpoints = pLong.Endpoints[:1]
	pLong.Endpoints[0].Label = "Long edge label with spaces " + strings.Repeat("segment ", 14) + "\n  - name: \"pwned\""
	richOut, err := RenderClashWithOptions(pLong, now, RenderOptions{ClashTemplate: richTpl})
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(richOut), &decoded))
	proxies := requireSubSlice(t, decoded["proxies"])
	require.Len(t, proxies, 1)
	assert.Equal(t, pLong.Endpoints[0].Label, requireSubMap(t, proxies[0])["name"])
	groups := requireSubSlice(t, decoded["proxy-groups"])
	require.Len(t, groups, 1)
	assert.Equal(t, "It's Custom", requireSubMap(t, groups[0])["name"])
	assert.Equal(t, false, requireSubMap(t, decoded["dns"])["ipv6"])

	// Quoted literal "<<" key must be accepted as a plain string key rather than a merge key.
	quotedMergeTpl := "dns:\n  \"<<\": \"literal-value\"\n"
	quotedOut, err := RenderClashWithOptions(pLong, now, RenderOptions{ClashTemplate: quotedMergeTpl})
	require.NoError(t, err)
	var quotedDoc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(quotedOut), &quotedDoc))
	assert.Equal(t, "literal-value", requireSubMap(t, quotedDoc["dns"])["<<"])

	// go.yaml.in/yaml/v3 resolves non-specific "!" tag on plain scalar safely as !!str.
	nonSpecOut, err := RenderClashWithOptions(pLong, now, RenderOptions{ClashTemplate: "mode: ! rule\n"})
	require.NoError(t, err)
	var nonSpecDoc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(nonSpecOut), &nonSpecDoc))
	assert.Equal(t, "rule", nonSpecDoc["mode"])
}
