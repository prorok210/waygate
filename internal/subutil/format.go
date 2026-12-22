// Package subutil provides stdlib-only subscription request helpers shared
// between the control plane (internal/sub) and the node agent (internal/agent)
// without pulling HTML templating or external parsing dependencies into the agent.
package subutil

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Format identifies a supported subscription output format.
type Format string

const (
	FormatVLESS   Format = "vless"
	FormatSingBox Format = "singbox"
	FormatClash   Format = "clash"
	FormatHTML    Format = "html"
	FormatJSON    Format = "json"
	FormatXray    Format = "xray"

	// HeaderTokenInactive is an internal control-plane -> mirror response header
	// emitted on inactive 200 OK (html/json) subscription responses so MirrorServer
	// immediately evicts cached snapshots for the token and strips the header before
	// replying to external clients.
	HeaderTokenInactive = "X-Waygate-Token-Inactive" //nolint:gosec // G101: HTTP header name, not a credential
)

// ErrInvalidFormat indicates an unsupported, malformed, or repeated ?format= query value.
var ErrInvalidFormat = errors.New("invalid subscription format")

// ParseFormat strictly validates an explicit format query value.
func ParseFormat(raw string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(FormatVLESS):
		return FormatVLESS, nil
	case string(FormatSingBox):
		return FormatSingBox, nil
	case string(FormatClash):
		return FormatClash, nil
	case string(FormatHTML):
		return FormatHTML, nil
	case string(FormatJSON):
		return FormatJSON, nil
	case string(FormatXray), "xray-json":
		return FormatXray, nil
	default:
		return "", ErrInvalidFormat
	}
}

// ResolveFormatWithExplicit resolves the subscription format for an HTTP request
// and reports whether it came from an explicit ?format=... query parameter.
func ResolveFormatWithExplicit(r *http.Request) (Format, bool, error) {
	if r != nil && r.URL != nil && r.URL.RawQuery != "" {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return "", false, ErrInvalidFormat
		}
		if vals, ok := q["format"]; ok {
			if len(vals) != 1 {
				return "", false, ErrInvalidFormat
			}
			f, err := ParseFormat(vals[0])
			if err != nil {
				return "", false, err
			}
			return f, true, nil
		}
	}
	var ua, accept string
	if r != nil {
		ua = r.Header.Get("User-Agent")
		accept = r.Header.Get("Accept")
	}
	return DetectFormat(ua, accept), false, nil
}

// DetectFormat auto-detects the subscription format from User-Agent and Accept headers.
func DetectFormat(userAgent, accept string) Format {
	uaLower := strings.ToLower(userAgent)

	if isSingBoxUA(uaLower) {
		return FormatSingBox
	}
	if isClashUA(uaLower) {
		return FormatClash
	}
	if acceptContainsHTML(accept) && !isVPNClientUA(uaLower) {
		return FormatHTML
	}
	if acceptContainsMedia(accept, "application/json") && !isVPNClientUA(uaLower) {
		return FormatJSON
	}
	return FormatVLESS
}

func isSingBoxUA(uaLower string) bool {
	if strings.Contains(uaLower, "sing-box") {
		return true
	}
	return containsToken(uaLower, "sfa") || containsToken(uaLower, "sfi")
}

func isClashUA(uaLower string) bool {
	for _, marker := range []string{"clash", "mihomo", "stash", "flclash"} {
		if strings.Contains(uaLower, marker) {
			return true
		}
	}
	return containsToken(uaLower, "meta")
}

func isVPNClientUA(uaLower string) bool {
	if isSingBoxUA(uaLower) || isClashUA(uaLower) {
		return true
	}
	vpnMarkers := []string{
		"happ",
		"v2rayng",
		"v2rayn",
		"v2raytun",
		"v2ray",
		"hiddify",
		"streisand",
		"shadowrocket",
		"v2box",
		"foxray",
		"karing",
		"nekobox",
		"nekoray",
		"xray",
		"surge",
		"quantumult",
		"loon",
		"passwall",
		"matsuri",
		"exclave",
	}
	for _, m := range vpnMarkers {
		if strings.Contains(uaLower, m) {
			return true
		}
	}
	return false
}

// containsToken reports whether needle appears in s bounded by non-alphanumeric
// characters (or string start/end), avoiding false positives inside longer words.
func containsToken(s, needle string) bool {
	if needle == "" || len(s) < len(needle) {
		return false
	}
	start := 0
	for {
		idx := strings.Index(s[start:], needle)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(needle)
		leftOK := pos == 0 || !isASCIILetterOrDigit(s[pos-1])
		rightOK := end == len(s) || !isASCIILetterOrDigit(s[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

func isASCIILetterOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func acceptContainsHTML(accept string) bool {
	return acceptContainsMedia(accept, "text/html")
}

func acceptContainsMedia(accept, targetMedia string) bool {
	for _, part := range strings.Split(accept, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		media := part
		params := ""
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			media = strings.TrimSpace(part[:semi])
			params = part[semi+1:]
		}
		if !strings.EqualFold(media, targetMedia) {
			continue
		}
		if !hasZeroQuality(params) {
			return true
		}
	}
	return false
}

func hasZeroQuality(params string) bool {
	for _, p := range strings.Split(params, ";") {
		p = strings.TrimSpace(p)
		if len(p) < 2 || (p[0] != 'q' && p[0] != 'Q') {
			continue
		}
		rest := strings.TrimSpace(p[1:])
		if !strings.HasPrefix(rest, "=") {
			continue
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(rest[1:]), 64)
		if err == nil && val <= 0 {
			return true
		}
	}
	return false
}
