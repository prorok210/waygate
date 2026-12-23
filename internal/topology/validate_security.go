package topology

import (
	"errors"
	"fmt"
	"net/netip"
	"path"
	"strings"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	maxLocalFilePathLen = 512

	// MasqueradeRootDir is the sole allowlisted local directory root for Hysteria 2 static masquerade files.
	MasqueradeRootDir = "/var/lib/waygate-agent/masquerade"
	tlsCertsRootDir   = "/var/lib/waygate-agent/tls-certs"
)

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

// ValidateLocalFilePath validates an absolute local filesystem path for TLS certificate/key files,
// rejecting traversal, Waygate internal config/PKI/state paths, and sensitive host system locations.
func ValidateLocalFilePath(raw, fieldName string) error {
	clean, err := validateCleanAbsoluteLocalPath(raw, fieldName)
	if err != nil {
		return err
	}
	if isForbiddenLocalPath(clean) {
		return fmt.Errorf("xray: %s references a forbidden Waygate internal or sensitive system path", fieldName)
	}
	return nil
}

// ValidateMasqueradeDir validates an absolute local directory path for static Hysteria 2 masquerade
// serving. Only MasqueradeRootDir (/var/lib/waygate-agent/masquerade) itself and paths beneath it
// are allowed; tls-certs and all other host directories are rejected fail-closed.
func ValidateMasqueradeDir(raw, fieldName string) error {
	clean, err := validateCleanAbsoluteLocalPath(raw, fieldName)
	if err != nil {
		return err
	}
	lower := strings.ToLower(clean)
	if lower == tlsCertsRootDir || strings.HasPrefix(lower, tlsCertsRootDir+"/") {
		return fmt.Errorf("xray: %s must not reference %s", fieldName, tlsCertsRootDir)
	}
	if clean != MasqueradeRootDir && !strings.HasPrefix(clean, MasqueradeRootDir+"/") {
		return fmt.Errorf("xray: %s must be within %s/", fieldName, MasqueradeRootDir)
	}
	return nil
}

func validateCleanAbsoluteLocalPath(raw, fieldName string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return "", fmt.Errorf("xray: %s must be a non-empty path without surrounding whitespace", fieldName)
	}
	if len(raw) > maxLocalFilePathLen {
		return "", fmt.Errorf("xray: %s exceeds maximum length %d", fieldName, maxLocalFilePathLen)
	}
	if ContainsAnyControl(raw) || strings.ContainsAny(raw, "\"'`\\;") {
		return "", fmt.Errorf("xray: %s contains forbidden characters", fieldName)
	}
	if !strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("xray: %s must be an absolute path starting with '/'", fieldName)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", fmt.Errorf("xray: %s must not contain '..' path traversal segments", fieldName)
		}
	}
	return path.Clean(raw), nil
}

func isForbiddenLocalPath(clean string) bool {
	lower := strings.ToLower(clean)
	if lower == "/" || lower == "/etc" || lower == "/var/lib" {
		return true
	}
	// Allow managed ACME certificates under /var/lib/waygate-agent/tls-certs/<domain>/...
	if strings.HasPrefix(lower, "/var/lib/waygate-agent/tls-certs/") {
		return false
	}
	for _, blocked := range []string{
		"/etc/waygate-agent",
		"/etc/waygate",
		"/var/lib/waygate-agent",
		"/var/lib/waygate",
		"/proc",
		"/sys",
		"/dev",
		"/run",
		"/var/run",
		"/etc/shadow",
		"/etc/gshadow",
		"/etc/sudoers",
		"/etc/passwd",
		"/etc/ssh",
		"/root",
	} {
		if lower == blocked || strings.HasPrefix(lower, blocked+"/") {
			return true
		}
	}
	return false
}

// ValidatePublicEndpointAddress strictly validates a public hostname or public unicast IP literal
// suitable for CDN edge publication or XHTTP Split downloadSettings.
// Rejects loopback, RFC 1918, ULA, CGNAT, link-local, multicast, unspecified, and internal domains.
func ValidatePublicEndpointAddress(raw, fieldName string) (normalized string, isIP bool, err error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return "", false, fmt.Errorf("xray: %s must be non-empty without surrounding whitespace", fieldName)
	}
	if ContainsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\@?#") || strings.Contains(raw, "://") {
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
	if strings.TrimSpace(raw) != raw || ContainsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\@?#:[]") {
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
	if strings.TrimSpace(raw) != raw || ContainsAnyControl(raw) || strings.ContainsAny(raw, " \t?#\\") {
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
	if strings.TrimSpace(raw) != raw || ContainsAnyControl(raw) || strings.ContainsAny(raw, " \t/\\?#") {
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

// NormalizeTLSCertSource validates and normalizes tls_cert_source.
// Empty defaults to TLSCertSourceCustom ("custom") for full backward compatibility.
func NormalizeTLSCertSource(raw string) (string, error) {
	src := strings.ToLower(strings.TrimSpace(raw))
	switch src {
	case "", TLSCertSourceCustom:
		return TLSCertSourceCustom, nil
	case TLSCertSourceManagedACME:
		return TLSCertSourceManagedACME, nil
	default:
		return "", fmt.Errorf("xray: unsupported tls_cert_source %q (allowed: %q, %q)", raw, TLSCertSourceCustom, TLSCertSourceManagedACME)
	}
}

// NormalizeTLSACMEChallenge validates and normalizes optional tls_acme_challenge.
// Empty remains "" until resolved by ACME provisioning defaults.
func NormalizeTLSACMEChallenge(raw string) (string, error) {
	ch := strings.ToLower(strings.TrimSpace(raw))
	switch ch {
	case "":
		return "", nil
	case TLSACMEChallengeDNS01:
		return TLSACMEChallengeDNS01, nil
	case TLSACMEChallengeTLSALPN01:
		return TLSACMEChallengeTLSALPN01, nil
	default:
		return "", fmt.Errorf("xray: unsupported tls_acme_challenge %q (allowed: %q, %q)", raw, TLSACMEChallengeDNS01, TLSACMEChallengeTLSALPN01)
	}
}

// ResolveManagedTLSDomain selects tls_sni or node public_domain and enforces a non-IP DNS hostname.
func ResolveManagedTLSDomain(tlsSNI, publicDomain string) (string, error) {
	cand := FirstNonEmpty(strings.TrimSpace(tlsSNI), strings.TrimSpace(publicDomain))
	if cand == "" {
		return "", errors.New("xray: managed_acme TLS requires tls_sni or node public_domain")
	}
	norm, err := proto.ValidateManagedTLSDomain(strings.ToLower(cand))
	if err != nil {
		return "", fmt.Errorf("xray: managed_acme TLS domain %q: %w", cand, err)
	}
	return norm, nil
}

// ResolveManagedTLSCertPaths deterministically resolves the agent PEM paths and domain for managed_acme TLS.
func ResolveManagedTLSCertPaths(certsDir, tlsSNI, publicDomain string) (certPath, keyPath, domain string, err error) {
	domain, err = ResolveManagedTLSDomain(tlsSNI, publicDomain)
	if err != nil {
		return "", "", "", err
	}
	certPath, keyPath, err = proto.TLSCertPathsForDomain(certsDir, domain)
	if err != nil {
		return "", "", "", fmt.Errorf("xray: resolve managed TLS cert paths: %w", err)
	}
	return certPath, keyPath, domain, nil
}

// EffectiveInboundTLSCertSource determines the effective cert source for a named client inbound.
func EffectiveInboundTLSCertSource(inbSource, inbCertFile, inbKeyFile, parentSource string) string {
	if inbSource != "" {
		return inbSource
	}
	if strings.TrimSpace(inbCertFile) != "" || strings.TrimSpace(inbKeyFile) != "" {
		return TLSCertSourceCustom
	}
	if parentSource == TLSCertSourceManagedACME {
		return TLSCertSourceManagedACME
	}
	return TLSCertSourceCustom
}

// ManagedTLSSpec describes a managed ACME TLS certificate domain and challenge required by a node.
type ManagedTLSSpec struct {
	Domain        string
	ChallengeType string
	CDNPort       int
}

// ExtractNodeManagedTLSSpecs extracts unique normalized managed ACME TLS domains from an Xray NodeConfig.
func appendManagedTLSSpec(
	specs []ManagedTLSSpec,
	seen map[string]int,
	domain, challenge string,
	cdnPort int,
) []ManagedTLSSpec {
	ch := FirstNonEmpty(challenge, TLSACMEChallengeDNS01)
	if idx, exists := seen[domain]; exists {
		// Prefer explicit tls_alpn01/non-default override if first had no explicit challenge.
		if specs[idx].ChallengeType == TLSACMEChallengeDNS01 && challenge != "" {
			specs[idx].ChallengeType = ch
		}
		if specs[idx].CDNPort == 0 && cdnPort > 0 {
			specs[idx].CDNPort = cdnPort
		}
		return specs
	}
	seen[domain] = len(specs)
	return append(specs, ManagedTLSSpec{Domain: domain, ChallengeType: ch, CDNPort: cdnPort})
}

func ExtractNodeManagedTLSSpecs(n NodeConfig) ([]ManagedTLSSpec, error) {
	return ExtractNodeManagedTLSSpecsWithResolver(n, nil)
}

func ExtractNodeManagedTLSSpecsWithResolver(n NodeConfig, resolve CoreNodeParserResolver) ([]ManagedTLSSpec, error) {
	hints, err := ParseNodeCoreHintsWithResolver(n, resolve)
	if err != nil {
		return nil, err
	}
	specs := make([]ManagedTLSSpec, 0, 1+len(hints.ClientInbounds)+len(hints.TransitInbounds))
	seen := make(map[string]int)

	if hints.PrimaryInboundEnabled && hints.SecurityMode == SecurityModeTLS && hints.TLS.CertSource == TLSCertSourceManagedACME {
		specs = appendManagedTLSSpec(specs, seen, hints.TLS.SNI, hints.TLS.ACMEChallenge, hints.TLS.CDNPort)
	}
	if hints.Transit.SecurityMode == SecurityModeTLS && hints.Transit.TLS.CertSource == TLSCertSourceManagedACME {
		specs = appendManagedTLSSpec(specs, seen, hints.Transit.TLS.SNI, hints.Transit.TLS.ACMEChallenge, hints.Transit.TLS.CDNPort)
	}
	for _, inb := range hints.ClientInbounds {
		if !inb.Enabled || inb.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, hints.TLS.CertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		effChallenge := FirstNonEmpty(inb.TLSACMEChallenge, hints.TLS.ACMEChallenge)
		specs = appendManagedTLSSpec(specs, seen, inb.TLSSNI, effChallenge, inb.CDNPort)
	}
	for _, tin := range hints.TransitInbounds {
		if !tin.Enabled || tin.SecurityMode != SecurityModeTLS {
			continue
		}
		effSrc := EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, hints.Transit.TLS.CertSource)
		if effSrc != TLSCertSourceManagedACME {
			continue
		}
		effChallenge := FirstNonEmpty(tin.TLSACMEChallenge, hints.Transit.TLS.ACMEChallenge)
		specs = appendManagedTLSSpec(specs, seen, tin.TLSSNI, effChallenge, tin.CDNPort)
	}
	return specs, nil
}
