package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

// WebAuthnEnabled reports whether WebAuthn / Passkeys are configured.
func (c *Config) WebAuthnEnabled() bool {
	if c == nil {
		return false
	}
	return strings.TrimSpace(c.WebAuthnRPID) != "" && len(c.WebAuthnRPOrigins) > 0
}

func (c *Config) validateWebAuthn() error {
	if strings.TrimSpace(c.WebAuthnRPName) == "" {
		c.WebAuthnRPName = DefaultWebAuthnRPName
	}
	if err := validatePrintableText("webauthn_rp_name", c.WebAuthnRPName, MaxWebAuthnRPNameRunes); err != nil {
		return err
	}

	rawRPID := strings.TrimSpace(c.WebAuthnRPID)
	hasRPID := rawRPID != ""
	hasOrigins := len(c.WebAuthnRPOrigins) > 0
	if !hasRPID && !hasOrigins {
		c.WebAuthnRPID = ""
		return nil
	}
	if hasRPID != hasOrigins {
		return fmt.Errorf("%w: webauthn_rp_id and webauthn_rp_origins must both be configured together", ErrInvalidConfig)
	}

	rpID, err := validateWebAuthnRPID(c.WebAuthnRPID)
	if err != nil {
		return err
	}
	origins, err := validateWebAuthnRPOrigins(c.WebAuthnRPOrigins, rpID)
	if err != nil {
		return err
	}
	c.WebAuthnRPID = rpID
	c.WebAuthnRPOrigins = origins
	return nil
}

func validateWebAuthnRPID(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || containsControl(raw) {
		return "", fmt.Errorf("%w: webauthn_rp_id must be non-empty without whitespace or control characters", ErrInvalidConfig)
	}
	lower := strings.ToLower(raw)
	if strings.ContainsAny(lower, "*/:?#@\\") || strings.HasSuffix(lower, ".") {
		return "", fmt.Errorf("%w: webauthn_rp_id must be a bare domain name without scheme, port, path, wildcard, or trailing dot", ErrInvalidConfig)
	}
	if _, err := netip.ParseAddr(lower); err == nil {
		return "", fmt.Errorf("%w: webauthn_rp_id must be a domain name, not an IP address", ErrInvalidConfig)
	}
	if lower == "localhost" {
		return lower, nil
	}
	// webauthn_rp_id is a trusted admin-config value; multi-label public suffixes
	// (for example, "co.uk") are not rejected here and must not be configured.
	if err := validatePublicFQDN(lower); err != nil {
		return "", fmt.Errorf("%w: webauthn_rp_id: %w", ErrInvalidConfig, err)
	}
	return lower, nil
}

func validateWebAuthnRPOrigins(raw []string, rpID string) ([]string, error) {
	if len(raw) > MaxWebAuthnRPOrigins {
		return nil, fmt.Errorf("%w: webauthn_rp_origins must not exceed %d entries", ErrInvalidConfig, MaxWebAuthnRPOrigins)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for i, entry := range raw {
		norm, err := normalizeWebAuthnOrigin(entry, rpID)
		if err != nil {
			return nil, fmt.Errorf("webauthn_rp_origins[%d]: %w", i, err)
		}
		if _, dup := seen[norm]; dup {
			return nil, fmt.Errorf("%w: webauthn_rp_origins[%d] duplicates another origin", ErrInvalidConfig, i)
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

func normalizeWebAuthnOrigin(raw, rpID string) (string, error) {
	u, err := parseWebAuthnOriginURL(raw)
	if err != nil {
		return "", err
	}
	port := u.Port()
	if port != "" {
		if _, err := parseStrictPort(port); err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
	}
	lowerHost, err := validateWebAuthnOriginHost(u.Hostname())
	if err != nil {
		return "", err
	}
	isLocalhost := lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost")
	scheme := strings.ToLower(u.Scheme)
	if err := validateWebAuthnOriginSchemeAndRP(scheme, lowerHost, rpID, isLocalhost); err != nil {
		return "", err
	}
	return formatCanonicalOrigin(scheme, lowerHost, port), nil
}

func parseWebAuthnOriginURL(raw string) (*url.URL, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || containsControl(raw) {
		return nil, fmt.Errorf("%w: origin must be non-empty without whitespace or control characters", ErrInvalidConfig)
	}
	if strings.Contains(raw, "*") {
		return nil, fmt.Errorf("%w: wildcard origins are forbidden", ErrInvalidConfig)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed origin URL", ErrInvalidConfig)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("%w: origin must contain only scheme, host, and optional port", ErrInvalidConfig)
	}
	if strings.HasSuffix(u.Host, ":") {
		return nil, fmt.Errorf("%w: origin has empty port", ErrInvalidConfig)
	}
	return u, nil
}

func validateWebAuthnOriginHost(host string) (string, error) {
	if host == "" || strings.HasSuffix(host, ".") || strings.ContainsAny(host, "%[]") {
		return "", fmt.Errorf("%w: invalid origin host", ErrInvalidConfig)
	}
	lowerHost := strings.ToLower(host)
	if _, err := netip.ParseAddr(lowerHost); err == nil {
		return "", fmt.Errorf("%w: IP address origins are not permitted for WebAuthn", ErrInvalidConfig)
	}
	return lowerHost, nil
}

func validateWebAuthnOriginSchemeAndRP(scheme, lowerHost, rpID string, isLocalhost bool) error {
	switch scheme {
	case "https":
	case "http":
		if !isLocalhost {
			return fmt.Errorf("%w: http scheme is permitted only for localhost origins", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: origin scheme must be https (or http for localhost)", ErrInvalidConfig)
	}
	if !isLocalhost {
		if err := validatePublicFQDN(lowerHost); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
	}
	if lowerHost != rpID && !strings.HasSuffix(lowerHost, "."+rpID) {
		return fmt.Errorf("%w: origin host %q does not match webauthn_rp_id %q", ErrInvalidConfig, lowerHost, rpID)
	}
	return nil
}

func formatCanonicalOrigin(scheme, lowerHost, port string) string {
	defaultPort := "443"
	if scheme == "http" {
		defaultPort = "80"
	}
	if port != "" && port != defaultPort {
		return scheme + "://" + net.JoinHostPort(lowerHost, port)
	}
	return scheme + "://" + lowerHost
}
