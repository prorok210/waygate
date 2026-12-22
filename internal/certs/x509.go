package certs

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
)

// ErrInvalidCert indicates malformed, expired, mismatched, or incomplete X.509 PEM material.
var ErrInvalidCert = errors.New("certs: invalid certificate or private key")

// ParsedCert contains validated X.509 leaf metadata extracted from a PEM certificate chain.
type ParsedCert struct {
	CertPEM     string
	NotBefore   time.Time
	NotAfter    time.Time
	Issuer      string
	Fingerprint string
	Leaf        *x509.Certificate
}

// ParseAndValidateKeyPair validates that certPEM and keyPEM form a matching X.509 keypair
// that is currently valid at now and matches domain via SAN/hostname verification.
func ParseAndValidateKeyPair(domain, certPEM, keyPEM string, now time.Time) (*ParsedCert, error) {
	certClean := strings.TrimSpace(certPEM)
	keyClean := strings.TrimSpace(keyPEM)
	if certClean == "" || keyClean == "" {
		return nil, fmt.Errorf("%w: cert_pem and key_pem are required", ErrInvalidCert)
	}
	pair, err := tls.X509KeyPair([]byte(certClean), []byte(keyClean))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid certificate/key pair: %s", ErrInvalidCert, SanitizeText(err.Error(), 300))
	}
	if len(pair.Certificate) == 0 {
		return nil, fmt.Errorf("%w: certificate PEM contains no X.509 certificate", ErrInvalidCert)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("%w: parse leaf certificate: %s", ErrInvalidCert, SanitizeText(err.Error(), 300))
	}
	if now.Before(leaf.NotBefore) {
		return nil, fmt.Errorf("%w: certificate is not valid yet", ErrInvalidCert)
	}
	if now.After(leaf.NotAfter) {
		return nil, fmt.Errorf("%w: certificate has already expired", ErrInvalidCert)
	}
	if err := leaf.VerifyHostname(domain); err != nil {
		return nil, fmt.Errorf("%w: certificate SAN does not match domain %q", ErrInvalidCert, domain)
	}

	issuer := strings.TrimSpace(leaf.Issuer.CommonName)
	if issuer == "" {
		issuer = strings.TrimSpace(leaf.Issuer.String())
	}
	fp := sha256.Sum256(leaf.Raw)
	return &ParsedCert{
		CertPEM:     certClean + "\n",
		NotBefore:   leaf.NotBefore.UTC(),
		NotAfter:    leaf.NotAfter.UTC(),
		Issuer:      SanitizeText(issuer, 300),
		Fingerprint: hex.EncodeToString(fp[:]),
		Leaf:        leaf,
	}, nil
}

// ExtractLeafNotBefore parses the first CERTIFICATE PEM block and returns its UTC NotBefore timestamp.
func ExtractLeafNotBefore(certPEM string) *time.Time {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || len(block.Bytes) == 0 {
		return nil
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	v := leaf.NotBefore.UTC().Truncate(time.Microsecond)
	return &v
}

// ParseCertificatesPEM parses all valid X.509 CERTIFICATE blocks from a PEM bundle.
func ParseCertificatesPEM(certPEM string) []*x509.Certificate {
	var parsed []*x509.Certificate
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
			parsed = append(parsed, c)
		}
	}
	return parsed
}

// VerifyTLSConnection validates a peer TLS certificate chain against systemRoots first,
// falling back to pinnedCertPEM (for self-signed/origin certs) while strictly verifying
// hostname, validity window, and ExtKeyUsageServerAuth.
func VerifyTLSConnection(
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

	pinnedCerts := ParseCertificatesPEM(pinnedCertPEM)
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

// SealPrivateKey encrypts plaintext keyPEM bytes with box and legacy AAD, then zeroes keyPEM in place.
func SealPrivateKey(box *crypto.Box, keyPEM []byte, aad string) ([]byte, error) {
	defer crypto.SecureZero(keyPEM)
	if box == nil {
		return nil, fmt.Errorf("%w: crypto box is required", ErrInvalidConfig)
	}
	trimmed := bytes.TrimSpace(keyPEM)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: empty private key PEM", ErrInvalidCert)
	}
	normalized := make([]byte, len(trimmed)+1)
	copy(normalized, trimmed)
	normalized[len(trimmed)] = '\n'
	defer crypto.SecureZero(normalized)
	return box.EncryptWithAAD(normalized, []byte(aad))
}

// SealPrivateKeyV2 encrypts plaintext keyPEM bytes into a WGV2:<kid> envelope with mandatory row-bound AAD,
// then zeroes keyPEM in place.
func SealPrivateKeyV2(box *crypto.Box, keyPEM []byte, aad string) ([]byte, error) {
	defer crypto.SecureZero(keyPEM)
	if box == nil {
		return nil, fmt.Errorf("%w: crypto box is required", ErrInvalidConfig)
	}
	trimmed := bytes.TrimSpace(keyPEM)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: empty private key PEM", ErrInvalidCert)
	}
	normalized := make([]byte, len(trimmed)+1)
	copy(normalized, trimmed)
	normalized[len(trimmed)] = '\n'
	defer crypto.SecureZero(normalized)
	return box.EncryptBytesV2(normalized, aad)
}

// SanitizeText strips control characters/newlines and caps length to maxRunes for safe logging/persistence.
func SanitizeText(raw string, maxRunes int) string {
	trimmed := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, raw)
	trimmed = strings.TrimSpace(trimmed)
	if maxRunes > 0 {
		runes := []rune(trimmed)
		if len(runes) > maxRunes {
			return string(runes[:maxRunes])
		}
	}
	return trimmed
}
