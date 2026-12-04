package auth

import (
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

var (
	// ErrCrossSiteRequest indicates an unsafe request failed Origin / Sec-Fetch-Site validation.
	ErrCrossSiteRequest = errors.New("auth: cross-site request blocked")
	// ErrInvalidCSRFToken indicates a missing or mismatched X-Waygate-CSRF token.
	ErrInvalidCSRFToken = errors.New("auth: invalid CSRF token")
)

// IsUnsafeMethod reports whether an HTTP method is state-changing and requires CSRF protection.
func IsUnsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// ValidateSameOrigin enforces fail-closed Origin, Sec-Fetch-Site, and Referer checks
// for unsafe HTTP methods. X-Forwarded-Proto is only trusted when trustProxy is true
// and the request originated from a peer matching trustedProxies (defaulting to
// loopback 127.0.0.0/8 and ::1/128 when omitted/nil).
func ValidateSameOrigin(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) error {
	if r == nil {
		return ErrCrossSiteRequest
	}
	if !IsUnsafeMethod(r.Method) {
		return nil
	}
	if err := validateSecFetchSite(r); err != nil {
		return err
	}

	expectedScheme := "http"
	if IsSecureRequest(r, trustProxy, trustedProxies...) {
		expectedScheme = "https"
	}
	expectedHost := normalizeHostPort(r.Host, expectedScheme)
	if expectedHost == "" {
		return ErrCrossSiteRequest
	}

	checkedOrigin, err := validateOriginHeader(r, expectedScheme, expectedHost)
	if err != nil || checkedOrigin {
		return err
	}
	return validateRefererHeader(r, expectedScheme, expectedHost)
}

func validateSecFetchSite(r *http.Request) error {
	// Sec-Fetch-Site: when supplied by a browser, strictly allow only a single "same-origin" value.
	sfsVals := r.Header.Values("Sec-Fetch-Site")
	if len(sfsVals) == 0 {
		return nil
	}
	if len(sfsVals) != 1 || !strings.EqualFold(strings.TrimSpace(sfsVals[0]), "same-origin") {
		return ErrCrossSiteRequest
	}
	return nil
}

func validateOriginHeader(r *http.Request, expectedScheme, expectedHost string) (bool, error) {
	// Origin: when present, must be a single non-empty non-null origin matching scheme + host[:port].
	originVals := r.Header.Values("Origin")
	if len(originVals) == 0 {
		return false, nil
	}
	if len(originVals) != 1 {
		return true, ErrCrossSiteRequest
	}
	origin := strings.TrimSpace(originVals[0])
	if origin == "" || strings.EqualFold(origin, "null") || !originMatches(origin, expectedScheme, expectedHost) {
		return true, ErrCrossSiteRequest
	}
	return true, nil
}

func validateRefererHeader(r *http.Request, expectedScheme, expectedHost string) error {
	// Referer fallback: if Origin is absent but Referer is present, require a single same-origin Referer.
	refVals := r.Header.Values("Referer")
	if len(refVals) == 0 {
		return nil
	}
	if len(refVals) != 1 {
		return ErrCrossSiteRequest
	}
	referer := strings.TrimSpace(refVals[0])
	if referer == "" || !refererMatches(referer, expectedScheme, expectedHost) {
		return ErrCrossSiteRequest
	}
	return nil
}

// VerifyCSRFToken verifies that the X-Waygate-CSRF header matches expectedToken in constant time.
func VerifyCSRFToken(r *http.Request, expectedToken string) error {
	if r == nil || expectedToken == "" {
		return ErrInvalidCSRFToken
	}
	got := strings.TrimSpace(r.Header.Get(CSRFHeaderName))
	if got == "" {
		return ErrInvalidCSRFToken
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(expectedToken)) != 1 {
		return ErrInvalidCSRFToken
	}
	return nil
}

// ValidateCSRF performs full fail-closed CSRF verification for authenticated unsafe requests:
// both Origin/Sec-Fetch-Site validation and constant-time X-Waygate-CSRF token matching.
func ValidateCSRF(r *http.Request, sessionCSRFToken string, trustProxy bool, trustedProxies ...netip.Prefix) error {
	if !IsUnsafeMethod(r.Method) {
		return nil
	}
	if err := ValidateSameOrigin(r, trustProxy, trustedProxies...); err != nil {
		return err
	}
	return VerifyCSRFToken(r, sessionCSRFToken)
}

func originMatches(rawOrigin, expectedScheme, expectedHost string) bool {
	u, err := url.Parse(rawOrigin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != expectedScheme {
		return false
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	return normalizeHostPort(u.Host, scheme) == expectedHost
}

func refererMatches(rawReferer, expectedScheme, expectedHost string) bool {
	u, err := url.Parse(rawReferer)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != expectedScheme || u.User != nil {
		return false
	}
	return normalizeHostPort(u.Host, scheme) == expectedHost
}

func normalizeHostPort(hostport, scheme string) string {
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		// No explicit port (or bracketed IPv6 literal without port).
		host = strings.TrimPrefix(strings.TrimSuffix(hostport, "]"), "[")
		port = defaultPortForScheme(scheme)
	}
	if host == "" || port == "" {
		return ""
	}
	return net.JoinHostPort(strings.ToLower(host), port)
}

func defaultPortForScheme(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}
