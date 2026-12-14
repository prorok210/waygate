package xray

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

const maxLocalFilePathLen = 512

// NormalizeSecurityMode validates and normalizes client inbound security_mode.
// Empty defaults to SecurityModeReality ("reality").
func NormalizeSecurityMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", SecurityModeReality:
		return SecurityModeReality, nil
	case SecurityModeTLS:
		return SecurityModeTLS, nil
	case SecurityModeNone:
		return SecurityModeNone, nil
	default:
		return "", fmt.Errorf("xray: unsupported security_mode %q (allowed: %q, %q, %q)", raw, SecurityModeReality, SecurityModeTLS, SecurityModeNone)
	}
}

// NormalizeNoneListenAddr validates and normalizes the loopback-only listen address for security_mode "none".
// Empty defaults to DefaultNoneListenAddr ("127.0.0.1"). Any non-loopback address is rejected fail-closed.
func NormalizeNoneListenAddr(raw string) (string, error) {
	addr := strings.TrimSpace(raw)
	switch addr {
	case "", "127.0.0.1":
		return DefaultNoneListenAddr, nil
	case "::1":
		return "::1", nil
	default:
		return "", fmt.Errorf("xray: none_listen_addr %q must be loopback (127.0.0.1 or ::1)", raw)
	}
}

// NormalizeTLSALPN validates and deduplicates optional TLS ALPN protocol tokens.
func NormalizeTLSALPN(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		val := strings.ToLower(strings.TrimSpace(item))
		switch val {
		case "h2", "http/1.1", "h3":
		default:
			return nil, fmt.Errorf("xray: unsupported tls_alpn %q (allowed: h2, http/1.1, h3)", item)
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		out = append(out, val)
	}
	return out, nil
}

// ValidateLocalFilePath validates an absolute local filesystem path for TLS certificate/key files.
func ValidateLocalFilePath(raw, fieldName string) error {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return fmt.Errorf("xray: %s must be a non-empty path without surrounding whitespace", fieldName)
	}
	if len(raw) > maxLocalFilePathLen {
		return fmt.Errorf("xray: %s exceeds maximum length %d", fieldName, maxLocalFilePathLen)
	}
	if containsAnyControl(raw) || strings.ContainsAny(raw, "\"'`\\;") {
		return fmt.Errorf("xray: %s contains forbidden characters", fieldName)
	}
	if !strings.HasPrefix(raw, "/") {
		return fmt.Errorf("xray: %s must be an absolute path starting with '/'", fieldName)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return fmt.Errorf("xray: %s must not contain '..' path traversal segments", fieldName)
		}
	}
	return nil
}

// ValidatePublicEndpointAddress strictly validates a public hostname or public unicast IP literal
// suitable for CDN edge publication or XHTTP Split downloadSettings.
// Rejects loopback, RFC 1918, ULA, CGNAT, link-local, multicast, unspecified, and internal domains.
func ValidatePublicEndpointAddress(raw, fieldName string) (normalized string, isIP bool, err error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return "", false, fmt.Errorf("xray: %s must be non-empty without surrounding whitespace", fieldName)
	}
	if containsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\@?#") || strings.Contains(raw, "://") {
		return "", false, fmt.Errorf("xray: %s must be a public hostname or IP literal without scheme, port, or path", fieldName)
	}
	if strings.ContainsRune(raw, '%') {
		return "", false, fmt.Errorf("xray: %s must not contain scoped IP zones", fieldName)
	}
	if addr, parseErr := netip.ParseAddr(raw); parseErr == nil {
		if err := validateExternalIP(addr, nil); err != nil {
			return "", false, fmt.Errorf("xray: %s: %w", fieldName, err)
		}
		return addr.Unmap().String(), true, nil
	}
	if err := validateExternalHostname(raw); err != nil {
		return "", false, fmt.Errorf("xray: %s: %w", fieldName, err)
	}
	return strings.ToLower(raw), false, nil
}

// ValidateHTTPHostHeader validates an optional HTTP Host header hostname for XHTTP/WS/HTTPUpgrade.
func ValidateHTTPHostHeader(raw, fieldName string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw || containsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\@?#:[]") {
		return fmt.Errorf("xray: %s must be a clean hostname without scheme, port, or whitespace", fieldName)
	}
	if _, err := netip.ParseAddr(raw); err == nil {
		return fmt.Errorf("xray: %s must be a domain name, not an IP literal", fieldName)
	}
	if err := validateExternalHostname(raw); err != nil {
		return fmt.Errorf("xray: %s: %w", fieldName, err)
	}
	return nil
}

// ValidateXHTTPPath validates an optional XHTTP URL path (empty or starting with '/').
func ValidateXHTTPPath(raw, fieldName string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw || containsAnyControl(raw) || strings.ContainsAny(raw, " \t?#\\") {
		return fmt.Errorf("xray: %s contains forbidden characters", fieldName)
	}
	if !strings.HasPrefix(raw, "/") || len(raw) > 256 {
		return fmt.Errorf("xray: %s must start with '/' and be at most 256 characters", fieldName)
	}
	return nil
}

// NormalizeXHTTPMode validates and normalizes an optional XHTTP mode.
func NormalizeXHTTPMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "":
		return "", nil
	case "auto", "packet-up", "stream-up", "stream-one":
		return mode, nil
	default:
		return "", fmt.Errorf("xray: unsupported xhttp mode %q (allowed: auto, packet-up, stream-up, stream-one)", raw)
	}
}

// NormalizeXHTTPDownloadTargetMode validates and normalizes xhttp_download.target_mode.
func NormalizeXHTTPDownloadTargetMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", XHTTPDownloadTargetExplicit:
		return XHTTPDownloadTargetExplicit, nil
	case XHTTPDownloadTargetNode:
		return XHTTPDownloadTargetNode, nil
	default:
		return "", fmt.Errorf("xray: unsupported xhttp_download.target_mode %q (allowed: %q, %q)", raw, XHTTPDownloadTargetExplicit, XHTTPDownloadTargetNode)
	}
}

// NormalizeXHTTPDownloadSecurity validates and normalizes xhttp_download.security.
// Plaintext "none" is intentionally disallowed for public downloadSettings endpoints.
func NormalizeXHTTPDownloadSecurity(raw string) (string, error) {
	sec := strings.ToLower(strings.TrimSpace(raw))
	switch sec {
	case "", SecurityModeTLS:
		return SecurityModeTLS, nil
	case SecurityModeReality:
		return SecurityModeReality, nil
	default:
		return "", fmt.Errorf("xray: unsupported xhttp_download.security %q (allowed: %q, %q)", raw, SecurityModeTLS, SecurityModeReality)
	}
}

// ValidateRealityPublicKey checks that an explicit REALITY public key has safe syntax.
func ValidateRealityPublicKey(raw, fieldName string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw || containsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\?#") {
		return fmt.Errorf("xray: %s contains forbidden characters", fieldName)
	}
	if len(raw) < 16 || len(raw) > 128 {
		return fmt.Errorf("xray: %s length must be 16..128 characters", fieldName)
	}
	return nil
}

// ValidateTLSSNI checks that an optional TLS SNI value is a clean DNS hostname.
func ValidateTLSSNI(raw, fieldName string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw {
		return fmt.Errorf("xray: %s must not have surrounding whitespace", fieldName)
	}
	if _, err := netip.ParseAddr(raw); err == nil {
		return fmt.Errorf("xray: %s must be a domain name, not an IP literal", fieldName)
	}
	if err := validateExternalHostname(raw); err != nil {
		return fmt.Errorf("xray: invalid %s: %w", fieldName, err)
	}
	return nil
}

// IsPublicEndpointIP reports whether addr is a valid public unicast IP (not private/loopback/CGNAT/ULA/etc.).
func IsPublicEndpointIP(raw string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return validateExternalIP(addr, nil) == nil
}

// ValidateExplicitPort checks an optional port override (0 allowed for default, or 1..65535).
func ValidateExplicitPort(port int, fieldName string) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("xray: invalid %s %d (must be 0..65535)", fieldName, port)
	}
	return nil
}

var errInvalidXHTTPDownload = errors.New("xray: invalid xhttp_download configuration")
