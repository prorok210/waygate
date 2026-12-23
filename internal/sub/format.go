package sub

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/subutil"
)

// Format identifies a supported subscription output format.
type Format = subutil.Format

const (
	FormatVLESS   = subutil.FormatVLESS
	FormatSingBox = subutil.FormatSingBox
	FormatClash   = subutil.FormatClash
	FormatHTML    = subutil.FormatHTML
	FormatJSON    = subutil.FormatJSON
	FormatXray    = subutil.FormatXray

	// HeaderFormatWarning communicates non-fatal format compatibility warnings
	// (such as serving sing-box JSON for Xray XHTTP endpoints).
	HeaderFormatWarning = "X-Waygate-Format-Warning"

	// HeaderDeviceWarning communicates non-fatal HWID device-limit warnings
	// when hwid_mode is "warn" (or rejection reason in "enforce" mode).
	HeaderDeviceWarning = "X-Waygate-Device-Warning"

	// HeaderTokenInactive marks inactive 200 OK (html/json) subscription responses
	// so reverse-tunnel mirrors immediately invalidate cached snapshots and strip it.
	HeaderTokenInactive = subutil.HeaderTokenInactive

	// WarningSingBoxXHTTPUnsupported is emitted in HeaderFormatWarning when a
	// sing-box response is requested for a profile containing Xray XHTTP endpoints.
	WarningSingBoxXHTTPUnsupported = "xhttp-transport-unsupported-by-upstream-sing-box"

	// WarningXrayUnsupportedProtocols is emitted in HeaderFormatWarning when an
	// Xray JSON response skips non-Xray protocols (such as Hysteria2, TUIC, or AnyTLS).
	WarningXrayUnsupportedProtocols = "non-xray-protocols-skipped"

	// WarningDeviceLimitExceeded is emitted in HeaderDeviceWarning when unique bound
	// devices reach or exceed max_devices.
	WarningDeviceLimitExceeded = "device-limit-exceeded"

	// HeaderHWID carries the optional client-supplied hardware identifier header.
	// Only its SHA-256 hash and short hash prefix are persisted; raw values are never stored or logged.
	HeaderHWID = "X-HWID"
)

// ResolveFormat determines the subscription format for an HTTP request.
// Explicit ?format=... takes priority; an invalid or repeated ?format parameter
// fails closed with ErrInvalidFormat.
func ResolveFormat(r *http.Request) (Format, error) {
	format, _, err := subutil.ResolveFormatWithExplicit(r)
	return format, err
}

// ResolveFormatForProfile determines the subscription format for an HTTP request
// taking the target profile's transports into account. Explicit ?format=... always
// takes priority; when no ?format= is specified and User-Agent auto-detects sing-box,
// it falls back to FormatVLESS only when ALL endpoints in the profile are XHTTP
// (incompatible with upstream sing-box). Mixed profiles keep FormatSingBox so the
// renderer filters out incompatible XHTTP endpoints and emits HeaderFormatWarning.
func ResolveFormatForProfile(r *http.Request, p *Profile) (Format, error) {
	format, explicit, err := subutil.ResolveFormatWithExplicit(r)
	if err != nil {
		return "", err
	}
	if !explicit && format == FormatSingBox && HasXHTTPEndpoints(p) {
		if _, hasCompat := FilterSingBoxCompatibleProfile(p); !hasCompat {
			return FormatVLESS, nil
		}
	}
	return format, nil
}

// SubscriptionUserinfo formats the Subscription-Userinfo header value.
func SubscriptionUserinfo(p *Profile) string {
	var used, total, expire int64
	if p != nil {
		if p.TrafficUsedBytes > 0 {
			used = p.TrafficUsedBytes
		}
		if p.TrafficLimitBytes > 0 {
			total = p.TrafficLimitBytes
		}
		if p.ExpireAt != nil && !p.ExpireAt.IsZero() && p.ExpireAt.Unix() > 0 {
			expire = p.ExpireAt.Unix()
		}
	}
	return fmt.Sprintf("upload=0; download=%d; total=%d; expire=%d", used, total, expire)
}

// ProfileTitleHeader formats the base64-encoded Profile-Title header value.
func ProfileTitleHeader(p *Profile) string {
	title := stripControlChars(effectiveProfileTitle(p))
	if title == "" {
		title = defaultProfileTitle
	}
	return "base64:" + base64.StdEncoding.EncodeToString([]byte(title))
}

func stripControlChars(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func sanitizeHeaderHTTPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm, err := validateStrictHTTPURL(trimmed, "header_url")
	if err != nil {
		return ""
	}
	return norm
}

func sanitizeHeaderSupportURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm, err := validateSupportURL(trimmed)
	if err != nil {
		return ""
	}
	return norm
}

func subscriptionFileExt(format Format) string {
	switch format {
	case FormatVLESS:
		return "txt"
	case FormatSingBox, FormatXray, FormatJSON:
		return "json"
	case FormatClash:
		return "yaml"
	default:
		return ""
	}
}

func sanitizeASCIIFilename(title string) string {
	var ascii strings.Builder
	var lastByte byte
	for i := 0; i < len(title); i++ {
		c := title[i]
		isWord := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if isWord {
			ascii.WriteByte(c)
			lastByte = c
		} else if c == ' ' && ascii.Len() > 0 && lastByte != '-' {
			ascii.WriteByte('-')
			lastByte = '-'
		}
	}
	fallback := strings.Trim(ascii.String(), "-_")
	if fallback == "" {
		return "waygate"
	}
	if len(fallback) > 48 {
		return fallback[:48]
	}
	return fallback
}

func formatContentDisposition(p *Profile, format Format) string {
	ext := subscriptionFileExt(format)
	if ext == "" {
		return ""
	}
	title := stripControlChars(effectiveProfileTitle(p))
	if title == "" {
		title = defaultProfileTitle
	}
	fallback := sanitizeASCIIFilename(title)
	utf8Name := title + "." + ext
	return fmt.Sprintf(`attachment; filename="%s.%s"; filename*=UTF-8''%s`, fallback, ext, url.PathEscape(utf8Name))
}

func setContentDisposition(h http.Header, p *Profile, format Format) {
	if val := formatContentDisposition(p, format); val != "" {
		h.Set("Content-Disposition", val)
	}
}

func setSubscriptionHeaders(h http.Header, p *Profile) {
	h.Set("Subscription-Userinfo", SubscriptionUserinfo(p))
	h.Set("Profile-Title", ProfileTitleHeader(p))
	h.Set("Profile-Update-Interval", strconv.Itoa(effectiveUpdateIntervalHours(p)))
	if p != nil {
		webPageRaw := p.ActiveSubscriptionURL
		if webPageRaw == "" {
			webPageRaw = p.SubscriptionURL
		}
		if webPageURL := sanitizeHeaderHTTPURL(webPageRaw); webPageURL != "" {
			h.Set("Profile-Web-Page-Url", webPageURL)
		}
		if p.PageConfig != nil {
			if supportURL := sanitizeHeaderSupportURL(p.PageConfig.SupportURL); supportURL != "" {
				h.Set("Support-Url", supportURL)
			}
			if ann := stripControlChars(p.PageConfig.Announcement); ann != "" {
				h.Set("Announce", "base64:"+base64.StdEncoding.EncodeToString([]byte(ann)))
			}
			if annURL := sanitizeHeaderHTTPURL(p.PageConfig.AnnounceURL); annURL != "" {
				h.Set("Announce-Url", annURL)
			}
		}
	}
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
}
