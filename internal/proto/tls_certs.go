package proto

import (
	"errors"
	"fmt"
	"net/netip"
	"path"
	"strings"
)

const maxTLSCertSlugLen = 200

// ValidateManagedTLSDomain validates and normalizes a domain hostname used for managed ACME TLS.
// It rejects empty values, IP literals, wildcards, ports, schemes, control characters, and whitespace.
func ValidateManagedTLSDomain(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw {
		return "", errors.New("tls domain must be non-empty without surrounding whitespace")
	}
	if strings.ContainsAny(trimmed, " \t\r\n/\\@?#*:") || strings.Contains(trimmed, "://") {
		return "", errors.New("tls domain must be a single DNS hostname without scheme, port, path, or wildcard")
	}
	trimmed = strings.TrimSuffix(trimmed, ".")
	if _, err := netip.ParseAddr(trimmed); err == nil {
		return "", errors.New("tls domain must be a DNS hostname, not an IP address")
	}
	if len(trimmed) == 0 || len(trimmed) > maxTLSCertSlugLen || !strings.Contains(trimmed, ".") {
		return "", errors.New("tls domain must be a valid fully-qualified hostname")
	}
	norm := strings.ToLower(trimmed)
	for _, label := range strings.Split(norm, ".") {
		if !isValidDNSLabel(label) {
			return "", fmt.Errorf("tls domain contains invalid DNS label %q", label)
		}
	}
	return norm, nil
}

func isValidDNSLabel(label string) bool {
	if len(label) == 0 || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return false
	}
	return true
}

// TLSCertDomainSlug maps a validated domain into a safe single path component (without '/' or '..').
func TLSCertDomainSlug(domain string) (string, error) {
	norm, err := ValidateManagedTLSDomain(domain)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(len(norm))
	for i := 0; i < len(norm); i++ {
		c := norm[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	slug := strings.Trim(b.String(), "._")
	if slug == "" || slug == "." || slug == ".." || strings.Contains(slug, "..") {
		return "", fmt.Errorf("unsafe tls cert domain slug for %q", domain)
	}
	return slug, nil
}

// ValidateTLSCertsDir validates an absolute, normalized directory path for managed agent TLS certs.
func ValidateTLSCertsDir(raw string) (string, error) {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		return DefaultTLSCertsDir, nil
	}
	for i := 0; i < len(dir); i++ {
		if dir[i] < 0x20 || dir[i] == 0x7f {
			return "", errors.New("tls_certs_dir must not contain control characters")
		}
	}
	if !strings.HasPrefix(dir, "/") {
		return "", errors.New("tls_certs_dir must be an absolute path")
	}
	for _, seg := range strings.Split(dir, "/") {
		if seg == ".." {
			return "", errors.New("tls_certs_dir must not contain '..'")
		}
	}
	clean := path.Clean(dir)
	if clean == "/" || clean == "." {
		return "", errors.New("tls_certs_dir must not be root directory")
	}
	return clean, nil
}

// TLSCertPathsForDomain deterministically resolves the agent local .crt and .key paths for domain.
func TLSCertPathsForDomain(certsDir, domain string) (certPath, keyPath string, err error) {
	cleanDir, err := ValidateTLSCertsDir(certsDir)
	if err != nil {
		return "", "", err
	}
	slug, err := TLSCertDomainSlug(domain)
	if err != nil {
		return "", "", err
	}
	return path.Join(cleanDir, slug+".crt"), path.Join(cleanDir, slug+".key"), nil
}
