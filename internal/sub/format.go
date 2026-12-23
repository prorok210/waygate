package sub

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"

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

	// HeaderTokenInactive marks inactive 200 OK (html/json) subscription responses
	// so reverse-tunnel mirrors immediately invalidate cached snapshots and strip it.
	HeaderTokenInactive = subutil.HeaderTokenInactive

	// WarningSingBoxXHTTPUnsupported is emitted in HeaderFormatWarning when a
	// sing-box response is requested for a profile containing Xray XHTTP endpoints.
	WarningSingBoxXHTTPUnsupported = "xhttp-transport-unsupported-by-upstream-sing-box"

	// WarningXrayUnsupportedProtocols is emitted in HeaderFormatWarning when an
	// Xray JSON response skips non-Xray protocols (such as Hysteria2, TUIC, or AnyTLS).
	WarningXrayUnsupportedProtocols = "non-xray-protocols-skipped"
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
	title := effectiveProfileTitle(p)
	return "base64:" + base64.StdEncoding.EncodeToString([]byte(title))
}

func setSubscriptionHeaders(h http.Header, p *Profile) {
	h.Set("Subscription-Userinfo", SubscriptionUserinfo(p))
	h.Set("Profile-Title", ProfileTitleHeader(p))
	h.Set("Profile-Update-Interval", strconv.Itoa(effectiveUpdateIntervalHours(p)))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
}
