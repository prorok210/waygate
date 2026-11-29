package sub

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderClash_ValidStructureAndIPv6Quoting(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	yamlOut, err := RenderClashAt(p, now)
	require.NoError(t, err, "RenderClashAt")

	parsed, err := parseStrictClashYAML(yamlOut)
	require.NoErrorf(t, err, "generated Clash YAML failed strict parse:\n%s", yamlOut)

	assert.Equal(t, "true", parsed.root["ipv6"], "expected top-level ipv6: true in Clash YAML")
	assert.Equal(t, "true", parsed.dns["enable"], "expected dns.enable: true in Clash YAML")
	assert.Equal(t, "true", parsed.dns["ipv6"], "expected dns.ipv6: true in Clash YAML")

	require.Len(t, parsed.proxies, 2)
	assert.Equal(t, "Relay 1", parsed.proxies[0]["name"])
	assert.Equal(t, "198.51.100.10", parsed.proxies[0]["server"])
	assert.Equal(t, "2001:db8::10", parsed.proxies[1]["server"])
	assert.Contains(t, yamlOut, `server: "2001:db8::10"`, "expected IPv6 server to be double-quoted in YAML")

	require.Len(t, parsed.groups, 2)
	assert.Equal(t, "Waygate", parsed.groups[0].name)
	assert.Equal(t, "select", parsed.groups[0].kind)
	assert.Equal(t, "Auto", parsed.groups[1].name)
	assert.Equal(t, "url-test", parsed.groups[1].kind)
	assert.GreaterOrEqual(t, len(parsed.rules), 2)
}

func TestRenderClash_ZeroYAMLInjectionViaLabelsAndSNIs(t *testing.T) {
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
		assert.NotEmptyf(t, px["reality-opts.public-key"], "proxy[%d] missing reality-opts.public-key", i)
	}

	// Flow with YAML injection characters (newline) must fail closed.
	pBad := sampleActiveProfile(now)
	pBad.Endpoints = pBad.Endpoints[:1]
	pBad.Endpoints[0].Transport = TransportVision
	pBad.Endpoints[0].Flow = "xtls-rprx-vision\n  - name: pwned"
	_, err = RenderClashAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile, "newline in flow")
}

// Minimal strict YAML parser for the emitted Clash document structure.
// It validates indentation, rejects unescaped control characters/multiline splits,
// and decodes YAML 1.2 double-quoted scalars back to exact Go strings.
type parsedClashDoc struct {
	root    map[string]string
	dns     map[string]string
	proxies []map[string]string
	groups  []parsedClashGroup
	rules   []string
}

type parsedClashGroup struct {
	name    string
	kind    string
	proxies []string
}

func parseStrictClashYAML(src string) (*parsedClashDoc, error) {
	doc := &parsedClashDoc{
		root: make(map[string]string),
		dns:  make(map[string]string),
	}
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")

	section := ""
	subSection := ""
	var curProxy map[string]string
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
			curGroup = nil
			subSection = ""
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
				if _, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))); err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
			default:
				return nil, fmt.Errorf("line %d: unexpected line in dns: %q", lineNo+1, line)
			}

		case "proxies":
			switch {
			case indent == 2 && strings.HasPrefix(trimmed, "- "):
				subSection = ""
				curProxy = make(map[string]string)
				doc.proxies = append(doc.proxies, curProxy)
				rest := strings.TrimPrefix(trimmed, "- ")
				k, v, err := parseYAMLKV(rest)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[k] = v
			case indent == 4 && curProxy != nil:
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
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[subSection+"."+k] = v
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
