package sync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/store"
)

const mirrorFailureHysteresis = 3

var (
	// ErrMirrorInvalid indicates invalid mirror input parameters or TLS certificate mismatch.
	ErrMirrorInvalid = errors.New("sync: invalid mirror configuration")
	// ErrMirrorConflict indicates a duplicate mirror (domain, listen_port) or conflicting config.
	ErrMirrorConflict = errors.New("sync: mirror already exists for this domain and port")
	// ErrMirrorLimitReached is returned when adding another mirror would exceed MaxSubscriptionMirrors.
	ErrMirrorLimitReached = store.ErrMirrorLimitReached
	// ErrMirrorNodeNotReverse indicates the target node uses direct mode instead of reverse tunnel.
	ErrMirrorNodeNotReverse = errors.New("sync: managed mirrors are supported only on reverse-tunnel nodes")
	// ErrMirrorNotFound indicates the requested mirror ID does not exist.
	ErrMirrorNotFound = store.ErrNotFound
)

type parsedMirrorCert struct {
	CertPEM     string
	NotAfter    time.Time
	Issuer      string
	Fingerprint string
	Leaf        *x509.Certificate
}

// MirrorOriginURL returns the canonical HTTPS origin for a dedicated-port mirror.
func MirrorOriginURL(domain string, listenPort int) string {
	d := normalizeMirrorDomainInput(domain)
	if listenPort == 443 || listenPort <= 0 {
		return "https://" + d
	}
	return fmt.Sprintf("https://%s:%d", d, listenPort)
}

func normalizeMirrorDomainInput(raw string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
}

func validateMirrorDomain(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "/*: \t\r\n?#\\") || strings.Contains(trimmed, "://") {
		return "", fmt.Errorf("%w: invalid domain", ErrMirrorInvalid)
	}
	if net.ParseIP(trimmed) != nil {
		return "", fmt.Errorf("%w: domain must be a DNS hostname, not an IP address", ErrMirrorInvalid)
	}
	if !strings.Contains(trimmed, ".") {
		return "", fmt.Errorf("%w: domain must be a fully-qualified hostname", ErrMirrorInvalid)
	}
	canon, err := validateAgentDNSName(strings.TrimSuffix(trimmed, "."))
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrMirrorInvalid, err.Error())
	}
	return canon, nil
}

func validateMirrorZoneBinding(domain, rawZoneID, rawZoneName string) (string, string, error) {
	zoneID := strings.TrimSpace(rawZoneID)
	if zoneID != "" {
		if len(zoneID) > 128 || strings.ContainsAny(zoneID, "/?#\\ \t\r\n") {
			return "", "", fmt.Errorf("%w: invalid dns_zone_id", ErrMirrorInvalid)
		}
		for _, r := range zoneID {
			if r < 0x20 || r == 0x7f {
				return "", "", fmt.Errorf("%w: invalid dns_zone_id", ErrMirrorInvalid)
			}
		}
	}

	zoneName := strings.Trim(strings.ToLower(strings.TrimSpace(rawZoneName)), ".")
	if zoneName != "" {
		canonZone, err := validateMirrorDomain(zoneName)
		if err != nil {
			return "", "", fmt.Errorf("%w: invalid dns_zone_name", ErrMirrorInvalid)
		}
		zoneName = canonZone
		if domain != "" && domain != zoneName && !strings.HasSuffix(domain, "."+zoneName) {
			return "", "", fmt.Errorf("%w: domain %s does not belong to dns_zone_name %s", ErrMirrorInvalid, domain, zoneName)
		}
	}
	return zoneID, zoneName, nil
}

func validateMirrorListenAndTLSMode(listenMode, tlsMode string, listenPort int) (string, string, int, error) {
	lm := strings.TrimSpace(listenMode)
	if lm == "" {
		lm = store.MirrorListenModeDedicatedPort
	}
	switch lm {
	case store.MirrorListenModeDedicatedPort, store.MirrorListenModeAgentSNIMux, store.MirrorListenModeHAProxySNI:
	default:
		return "", "", 0, fmt.Errorf("%w: listen_mode %q is not supported", ErrMirrorInvalid, sanitizeSyncText(lm))
	}

	tm := strings.TrimSpace(tlsMode)
	if tm == "" {
		tm = store.MirrorTLSModeCustomPEM
	}
	switch tm {
	case store.MirrorTLSModeCustomPEM, store.MirrorTLSModeACMEDNS01, store.MirrorTLSModeACMEALPN01:
	default:
		return "", "", 0, fmt.Errorf("%w: tls_mode %q is not supported", ErrMirrorInvalid, sanitizeSyncText(tm))
	}

	if listenPort == 0 {
		listenPort = 443
	}
	if listenPort < 1 || listenPort > 65535 {
		return "", "", 0, fmt.Errorf("%w: listen_port must be in 1..65535", ErrMirrorInvalid)
	}
	if (lm == store.MirrorListenModeAgentSNIMux || lm == store.MirrorListenModeHAProxySNI) && listenPort != 443 {
		return "", "", 0, fmt.Errorf("%w: listen_mode %q requires listen_port 443", ErrMirrorInvalid, lm)
	}
	if tm == store.MirrorTLSModeACMEALPN01 && listenPort != 443 {
		return "", "", 0, fmt.Errorf("%w: tls_mode %q requires listen_port 443", ErrMirrorInvalid, tm)
	}
	return lm, tm, listenPort, nil
}

// IsACMETLSMode reports whether tlsMode uses centralized automated ACME certificates.
func IsACMETLSMode(tlsMode string) bool {
	return tlsMode == store.MirrorTLSModeACMEDNS01 || tlsMode == store.MirrorTLSModeACMEALPN01
}

func validateMirrorCertAndKey(domain, certPEM, keyPEM string, now time.Time) (*parsedMirrorCert, error) {
	certClean := strings.TrimSpace(certPEM)
	keyClean := strings.TrimSpace(keyPEM)
	if certClean == "" || keyClean == "" {
		return nil, fmt.Errorf("%w: cert_pem and key_pem are required", ErrMirrorInvalid)
	}
	pair, err := tls.X509KeyPair([]byte(certClean), []byte(keyClean))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid certificate/key pair: %s", ErrMirrorInvalid, sanitizeSyncText(err.Error()))
	}
	if len(pair.Certificate) == 0 {
		return nil, fmt.Errorf("%w: certificate PEM contains no X.509 certificate", ErrMirrorInvalid)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("%w: parse leaf certificate: %s", ErrMirrorInvalid, sanitizeSyncText(err.Error()))
	}
	if now.Before(leaf.NotBefore) {
		return nil, fmt.Errorf("%w: certificate is not valid yet", ErrMirrorInvalid)
	}
	if now.After(leaf.NotAfter) {
		return nil, fmt.Errorf("%w: certificate has already expired", ErrMirrorInvalid)
	}
	if err := leaf.VerifyHostname(domain); err != nil {
		return nil, fmt.Errorf("%w: certificate SAN does not match domain %q", ErrMirrorInvalid, domain)
	}

	issuer := strings.TrimSpace(leaf.Issuer.CommonName)
	if issuer == "" {
		issuer = strings.TrimSpace(leaf.Issuer.String())
	}
	fp := sha256.Sum256(leaf.Raw)
	return &parsedMirrorCert{
		CertPEM:     certClean + "\n",
		NotAfter:    leaf.NotAfter.UTC(),
		Issuer:      sanitizeSyncText(issuer),
		Fingerprint: hex.EncodeToString(fp[:]),
		Leaf:        leaf,
	}, nil
}

func parseCertificatesPEM(certPEM string) []*x509.Certificate {
	var certs []*x509.Certificate
	rest := []byte(certPEM)
	for len(rest) > 0 {
		var blk *pem.Block
		blk, rest = pem.Decode(rest)
		if blk == nil {
			break
		}
		if blk.Type != "CERTIFICATE" {
			continue
		}
		if c, err := x509.ParseCertificate(blk.Bytes); err == nil {
			certs = append(certs, c)
		}
	}
	return certs
}

func verifyMirrorTLSConnection(
	cs tls.ConnectionState,
	domain string,
	pinnedCertPEM string,
	systemRoots *x509.CertPool,
	now time.Time,
) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("server presented no TLS certificate")
	}
	leaf := cs.PeerCertificates[0]
	interms := x509.NewCertPool()
	for _, cert := range cs.PeerCertificates[1:] {
		interms.AddCert(cert)
	}

	if systemRoots != nil {
		if _, err := leaf.Verify(x509.VerifyOptions{
			DNSName:       domain,
			Roots:         systemRoots,
			Intermediates: interms,
			CurrentTime:   now,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}); err == nil {
			return nil
		}
	}

	pinnedCerts := parseCertificatesPEM(pinnedCertPEM)
	if len(pinnedCerts) == 0 {
		return errors.New("TLS certificate verification failed against system roots and no pinned certificate is available")
	}
	if err := leaf.VerifyHostname(domain); err != nil {
		return fmt.Errorf("certificate domain mismatch: %w", err)
	}
	if now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return errors.New("server certificate is outside validity period")
	}
	if bytes.Equal(leaf.Raw, pinnedCerts[0].Raw) {
		return nil
	}
	pinnedRoots := x509.NewCertPool()
	for _, c := range pinnedCerts {
		pinnedRoots.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		DNSName:       domain,
		Roots:         pinnedRoots,
		Intermediates: interms,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err == nil {
		return nil
	}
	return errors.New("server TLS certificate matches neither system CAs nor pinned mirror certificate")
}

func resolveMirrorHostIPs(
	ctx context.Context,
	domain string,
	resolveFn func(context.Context, string) ([]netip.Addr, error),
	allowPrivate bool,
) ([]netip.Addr, error) {
	if !allowPrivate {
		if isForbiddenLocalCPHost(domain) {
			return nil, fmt.Errorf("ssrf blocked: local/reserved domain %q", domain)
		}
	}
	if resolveFn == nil {
		resolveFn = defaultLookupNetIPs
	}
	ips, err := resolveFn(ctx, domain)
	if err != nil {
		return nil, err
	}
	var allowed []netip.Addr
	for _, ip := range ips {
		unmapped := ip.Unmap()
		if !unmapped.IsValid() || unmapped.Zone() != "" {
			continue
		}
		if !allowPrivate && !isAllowedPublicCPDownloadIP(unmapped) {
			continue
		}
		allowed = append(allowed, unmapped)
	}
	if len(allowed) == 0 {
		return nil, errors.New("ssrf blocked or no valid IP resolved for mirror domain")
	}
	return allowed, nil
}

func defaultLookupNetIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	return ips, nil
}
