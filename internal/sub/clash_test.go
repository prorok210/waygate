package sub

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRenderClash_ValidStructureAndIPv6Quoting(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	yamlOut, err := RenderClashAt(p, now)
	if err != nil {
		t.Fatalf("RenderClashAt failed: %v", err)
	}

	parsed, err := parseStrictClashYAML(yamlOut)
	if err != nil {
		t.Fatalf("generated Clash YAML failed strict parse: %v\n%s", err, yamlOut)
	}

	if len(parsed.proxies) != 2 {
		t.Fatalf("expected 2 proxies, got %d", len(parsed.proxies))
	}
	if parsed.proxies[0]["name"] != "Relay 1" {
		t.Errorf("proxy[0].name = %q, want Relay 1", parsed.proxies[0]["name"])
	}
	if parsed.proxies[0]["server"] != "198.51.100.10" {
		t.Errorf("proxy[0].server = %q, want 198.51.100.10", parsed.proxies[0]["server"])
	}
	if parsed.proxies[1]["server"] != "2001:db8::10" {
		t.Errorf("proxy[1].server = %q, want unbracketed 2001:db8::10", parsed.proxies[1]["server"])
	}
	if !strings.Contains(yamlOut, `server: "2001:db8::10"`) {
		t.Errorf("expected IPv6 server to be double-quoted in YAML")
	}

	if len(parsed.groups) != 2 {
		t.Fatalf("expected 2 proxy-groups (Waygate, Auto), got %d", len(parsed.groups))
	}
	if parsed.groups[0].name != "Waygate" || parsed.groups[0].kind != "select" {
		t.Errorf("group[0] = %+v, want Waygate/select", parsed.groups[0])
	}
	if parsed.groups[1].name != "Auto" || parsed.groups[1].kind != "url-test" {
		t.Errorf("group[1] = %+v, want Auto/url-test", parsed.groups[1])
	}
	if len(parsed.rules) < 2 {
		t.Errorf("expected at least 2 rules, got %v", parsed.rules)
	}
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
			if err != nil {
				t.Fatalf("RenderClashAt failed: %v", err)
			}

			parsed, err := parseStrictClashYAML(yamlOut)
			if err != nil {
				t.Fatalf("strict YAML parse failed for label %q: %v\n%s", lbl, err, yamlOut)
			}

			// Exactly 1 proxy must exist — injection must never spawn another entry.
			if len(parsed.proxies) != 1 {
				t.Fatalf("YAML injection created %d proxies (want 1) for label %q:\n%s", len(parsed.proxies), lbl, yamlOut)
			}
			// Round-tripped decoded scalar must equal exact original label.
			if parsed.proxies[0]["name"] != lbl {
				t.Errorf("decoded label mismatch:\ngot:  %q\nwant: %q", parsed.proxies[0]["name"], lbl)
			}
			if _, hasInjected := parsed.proxies[0]["pwned"]; hasInjected {
				t.Fatalf("unexpected injected key in proxy map")
			}
		})
	}

	// Printable YAML-special SNIs must be safely quoted; newline/control SNIs must fail closed.
	t.Run("sni_printable_special_quoted", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.Endpoints = p.Endpoints[:1]
		p.Endpoints[0].SNI = `evil.example.com":true#comment`

		yamlOut, err := RenderClashAt(p, now)
		if err != nil {
			t.Fatalf("RenderClashAt failed: %v", err)
		}
		parsed, err := parseStrictClashYAML(yamlOut)
		if err != nil {
			t.Fatalf("strict YAML parse failed: %v\n%s", err, yamlOut)
		}
		if len(parsed.proxies) != 1 {
			t.Fatalf("expected 1 proxy, got %d", len(parsed.proxies))
		}
		if parsed.proxies[0]["servername"] != p.Endpoints[0].SNI {
			t.Errorf("servername = %q, want %q", parsed.proxies[0]["servername"], p.Endpoints[0].SNI)
		}
	})

	t.Run("sni_newline_rejected_fail_closed", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.Endpoints = p.Endpoints[:1]
		p.Endpoints[0].SNI = "relay.example.com\n  - name: pwned"

		if _, err := RenderClashAt(p, now); !errors.Is(err, ErrInvalidProfile) {
			t.Fatalf("expected ErrInvalidProfile for newline in SNI, got %v", err)
		}
	})
}

func TestRenderClash_InactiveAndEmpty(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	pEmpty := sampleActiveProfile(now)
	pEmpty.Endpoints = nil
	out, err := RenderClashAt(pEmpty, now)
	if err != nil {
		t.Fatalf("empty active profile failed: %v", err)
	}
	if !strings.Contains(out, "proxies: []\n") {
		t.Errorf("expected proxies: [] for empty endpoints, got:\n%s", out)
	}

	pExpired := sampleActiveProfile(now)
	pExpired.Status = StatusExpired
	if out, err := RenderClashAt(pExpired, now); !errors.Is(err, ErrProfileInactive) || out != "" {
		t.Fatalf("expected ErrProfileInactive, got err=%v out=%q", err, out)
	}
}

func TestRenderClash_VisionAndTCPTransport(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints[0].Transport = TransportVision
	p.Endpoints[1].Transport = TransportTCP

	yamlOut, err := RenderClashAt(p, now)
	if err != nil {
		t.Fatalf("RenderClashAt(vision) failed: %v", err)
	}

	parsed, err := parseStrictClashYAML(yamlOut)
	if err != nil {
		t.Fatalf("strict Clash YAML parse failed: %v\n%s", err, yamlOut)
	}
	if len(parsed.proxies) != 2 {
		t.Fatalf("expected 2 proxies, got %d", len(parsed.proxies))
	}
	if strings.Contains(yamlOut, "xhttp-opts:") {
		t.Errorf("vision/tcp Clash YAML must omit xhttp-opts:\n%s", yamlOut)
	}
	for i, px := range parsed.proxies {
		if px["network"] != "tcp" {
			t.Errorf("proxy[%d].network = %q, want tcp", i, px["network"])
		}
		if px["flow"] != "xtls-rprx-vision" {
			t.Errorf("proxy[%d].flow = %q, want xtls-rprx-vision", i, px["flow"])
		}
		if _, hasPath := px["xhttp-opts.path"]; hasPath {
			t.Errorf("proxy[%d] unexpectedly emitted xhttp-opts.path", i)
		}
		if px["reality-opts.public-key"] == "" {
			t.Errorf("proxy[%d] missing reality-opts.public-key", i)
		}
	}

	// Flow with YAML injection characters (newline) must fail closed.
	pBad := sampleActiveProfile(now)
	pBad.Endpoints = pBad.Endpoints[:1]
	pBad.Endpoints[0].Transport = TransportVision
	pBad.Endpoints[0].Flow = "xtls-rprx-vision\n  - name: pwned"
	if _, err := RenderClashAt(pBad, now); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for newline in flow, got %v", err)
	}
}

// Minimal strict YAML parser for the emitted Clash document structure.
// It validates indentation, rejects unescaped control characters/multiline splits,
// and decodes YAML 1.2 double-quoted scalars back to exact Go strings.
type parsedClashDoc struct {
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
	doc := &parsedClashDoc{}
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
				if _, err := parseYAMLScalar(val); err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
			}
			continue
		}

		switch section {
		case "proxies":
			if indent == 2 && strings.HasPrefix(trimmed, "- ") {
				subSection = ""
				curProxy = make(map[string]string)
				doc.proxies = append(doc.proxies, curProxy)
				rest := strings.TrimPrefix(trimmed, "- ")
				k, v, err := parseYAMLKV(rest)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[k] = v
			} else if indent == 4 && curProxy != nil {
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
			} else if indent == 6 && curProxy != nil && subSection != "" {
				k, v, err := parseYAMLKV(trimmed)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curProxy[subSection+"."+k] = v
			} else {
				return nil, fmt.Errorf("line %d: unexpected line in proxies: %q", lineNo+1, line)
			}

		case "proxy-groups":
			if indent == 2 && strings.HasPrefix(trimmed, "- ") {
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
			} else if indent == 4 && curGroup != nil {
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
			} else if indent == 6 && curGroup != nil && subSection == "proxies" && strings.HasPrefix(trimmed, "- ") {
				v, err := parseYAMLScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
				}
				curGroup.proxies = append(curGroup.proxies, v)
			} else {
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
