package sync

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/certs"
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

// MirrorOriginURL returns the canonical HTTPS origin for a dedicated-port mirror.
func MirrorOriginURL(domain string, listenPort int) string {
	d := normalizeMirrorDomainInput(domain)
	if listenPort == 443 || listenPort <= 0 {
		return "https://" + d
	}
	return fmt.Sprintf("https://%s:%d", d, listenPort)
}

func normalizeMirrorDomainInput(raw string) string {
	return certs.NormalizeDomain(raw)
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
	zoneID, zoneName, err := certs.ValidateZoneBinding(domain, rawZoneID, rawZoneName)
	if err != nil {
		return "", "", fmt.Errorf("%w: %s", ErrMirrorInvalid, sanitizeSyncText(strings.TrimPrefix(err.Error(), certs.ErrInvalidConfig.Error()+": ")))
	}
	return zoneID, zoneName, nil
}

func validateMirrorListenAndTLSMode(listenMode, tlsMode string, listenPort int) (string, string, int, error) {
	lm := strings.TrimSpace(listenMode)
	if lm == "" {
		lm = store.MirrorListenModeDedicatedPort
	}
	switch lm {
	case store.MirrorListenModeDedicatedPort, store.MirrorListenModeHAProxySNI:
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
	if lm == store.MirrorListenModeHAProxySNI && listenPort != 443 {
		return "", "", 0, fmt.Errorf("%w: listen_mode %q requires listen_port 443", ErrMirrorInvalid, lm)
	}
	if tm == store.MirrorTLSModeACMEALPN01 && listenPort != 443 {
		return "", "", 0, fmt.Errorf("%w: tls_mode %q requires listen_port 443", ErrMirrorInvalid, tm)
	}
	return lm, tm, listenPort, nil
}

// IsACMETLSMode reports whether tlsMode uses centralized automated ACME certificates.
func IsACMETLSMode(tlsMode string) bool {
	return certs.IsMirrorACMETLSMode(tlsMode)
}

func validateMirrorCertAndKey(domain, certPEM, keyPEM string, now time.Time) (*certs.ParsedCert, error) {
	parsed, err := certs.ParseAndValidateKeyPair(domain, certPEM, keyPEM, now)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrMirrorInvalid, sanitizeSyncText(strings.TrimPrefix(err.Error(), certs.ErrInvalidCert.Error()+": ")))
	}
	return parsed, nil
}

func verifyMirrorTLSConnection(
	cs tls.ConnectionState,
	domain string,
	pinnedCertPEM string,
	systemRoots *x509.CertPool,
	now time.Time,
) error {
	return certs.VerifyTLSConnection(cs, domain, pinnedCertPEM, systemRoots, now)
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
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}
