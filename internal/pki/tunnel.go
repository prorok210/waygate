package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultTunnelServerCN is the default Common Name and DNS SAN for the waygated
	// reverse-tunnel listener certificate.
	DefaultTunnelServerCN = "waygated-tunnel"
)

// CertFingerprintSHA256 returns the lowercase 64-character hex SHA-256 digest of cert.Raw.
func CertFingerprintSHA256(cert *x509.Certificate) string {
	if cert == nil || len(cert.Raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// CAFingerprintSHA256FromPEM parses caCertPEM and returns the SHA-256 hex fingerprint
// of the first CA certificate in the bundle.
func CAFingerprintSHA256FromPEM(caCertPEM []byte) (string, error) {
	_, certs, err := parseCAPoolWithCerts(caCertPEM)
	if err != nil {
		return "", err
	}
	return CertFingerprintSHA256(certs[0]), nil
}

// NormalizeSHA256Fingerprint validates and normalizes a SHA-256 certificate fingerprint
// (accepting optional "sha256:" prefix, uppercase hex, or ":" separators) into canonical
// 64-character lowercase hex.
func NormalizeSHA256Fingerprint(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: CA SHA-256 fingerprint is required", ErrInvalidConfig)
	}
	lower := strings.ToLower(s)
	lower = strings.TrimPrefix(lower, "sha256:")
	lower = strings.ReplaceAll(lower, ":", "")
	if len(lower) != 64 {
		return "", fmt.Errorf("%w: CA SHA-256 fingerprint must be 64 hex characters", ErrInvalidConfig)
	}
	if _, err := hex.DecodeString(lower); err != nil {
		return "", fmt.Errorf("%w: CA SHA-256 fingerprint must be valid hex", ErrInvalidConfig)
	}
	return lower, nil
}

// GenerateCSR generates an ECDSA P-256 private key and matching PKCS#10 CSR locally.
// The private key never leaves the caller; only csrPEM is transmitted during enrollment.
func GenerateCSR(commonName string) (csrPEM, keyPEM []byte, err error) {
	if err := validateName(commonName); err != nil {
		return nil, nil, fmt.Errorf("%w: invalid CSR common name: %w", ErrInvalidConfig, err)
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("pki: generate CSR private key: %w", err)
	}
	tmpl := &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"waygate"},
		},
		SignatureAlgorithm: x509.ECDSAWithSHA256,
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, tmpl, priv)
	if err != nil {
		return nil, nil, fmt.Errorf("pki: create CSR: %w", err)
	}
	keyPEM, err = marshalECDSAPrivateKeyPEM(priv)
	if err != nil {
		return nil, nil, err
	}
	csrPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})
	return csrPEM, keyPEM, nil
}

// SignNodeClientCSR validates csrPEM (signature + ECDSA P-256 public key) and issues
// an mTLS client certificate signed by ca with authoritative identity nodeIdentity.
// Any Subject or SAN values requested inside the CSR are strictly ignored.
func SignNodeClientCSR(ca *CA, csrPEM []byte, nodeIdentity string, opts ...Option) ([]byte, *x509.Certificate, error) {
	if err := validateCA(ca); err != nil {
		return nil, nil, err
	}
	if err := validateNodeClientIdentity(nodeIdentity); err != nil {
		return nil, nil, err
	}
	cfg, err := resolveIssueConfig(nodeIdentity, DefaultLeafValidity, opts)
	if err != nil {
		return nil, nil, err
	}

	pub, err := parseAndVerifyECDSACSR(csrPEM)
	if err != nil {
		return nil, nil, err
	}
	now := cfg.now().UTC()
	notAfter, err := computeLeafNotAfter(ca.Cert, now, cfg.validity)
	if err != nil {
		return nil, nil, err
	}
	serial, err := randomSerialNumber()
	if err != nil {
		return nil, nil, err
	}
	ski, err := subjectKeyID(pub)
	if err != nil {
		return nil, nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   nodeIdentity,
			Organization: []string{"waygate"},
		},
		DNSNames:              []string{nodeIdentity},
		NotBefore:             now.Add(-clockSkewBackdate),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		SubjectKeyId:          ski,
		AuthorityKeyId:        ca.Cert.SubjectKeyId,
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, pub, ca.Key)
	if err != nil {
		return nil, nil, fmt.Errorf("pki: sign node CSR: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, fmt.Errorf("pki: parse signed node certificate: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return certPEM, cert, nil
}

// IssueNodeClientCert generates an ECDSA P-256 keypair and issues a client certificate
// for a reverse-tunnel agent with authoritative identity nodeIdentity.
func IssueNodeClientCert(ca *CA, nodeIdentity string, opts ...Option) (*CertKey, error) {
	if err := validateNodeClientIdentity(nodeIdentity); err != nil {
		return nil, err
	}
	csrPEM, keyPEM, err := GenerateCSR(nodeIdentity)
	if err != nil {
		return nil, err
	}
	certPEM, cert, err := SignNodeClientCSR(ca, csrPEM, nodeIdentity, opts...)
	if err != nil {
		return nil, err
	}
	key, err := parseECDSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	return &CertKey{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Cert:    cert,
		Key:     key,
	}, nil
}

// IssueTunnelServerCert issues an ECDSA P-256 server certificate for waygated's
// reverse-tunnel listener. DefaultTunnelServerCN is always included in DNS SANs.
func IssueTunnelServerCert(ca *CA, ipSANs []netip.Addr, dnsSANs []string, opts ...Option) (*CertKey, error) {
	allDNS := make([]string, 0, len(dnsSANs)+1)
	allDNS = append(allDNS, DefaultTunnelServerCN)
	allDNS = append(allDNS, dnsSANs...)
	return IssueNodeCert(ca, DefaultTunnelServerCN, ipSANs, allDNS, opts...)
}

// ValidateECDSACSR validates that csrPEM contains a single well-formed PKCS#10 CSR
// with a valid self-signature and an ECDSA P-256 public key without touching CA private keys.
func ValidateECDSACSR(csrPEM []byte) error {
	_, err := parseAndVerifyECDSACSR(csrPEM)
	return err
}

// EnsureTunnelServerCert loads <pkiDir>/tunnel.crt and <pkiDir>/tunnel.key if both exist
// and cover the requested ipSANs and dnsSANs (and chain to <pkiDir>/ca.crt). Otherwise it
// issues and saves them using <pkiDir>/ca.crt and <pkiDir>/ca.key.
func EnsureTunnelServerCert(pkiDir string, ipSANs []netip.Addr, dnsSANs []string) (certPath, keyPath string, err error) {
	cleanDir := filepath.Clean(pkiDir)
	certPath = filepath.Join(cleanDir, "tunnel.crt")
	keyPath = filepath.Join(cleanDir, "tunnel.key")

	_, certErr := os.Lstat(certPath)
	_, keyErr := os.Lstat(keyPath)
	if certErr != nil && !errors.Is(certErr, os.ErrNotExist) {
		return "", "", fmt.Errorf("pki: stat tunnel cert: %w", certErr)
	}
	if keyErr != nil && !errors.Is(keyErr, os.ErrNotExist) {
		return "", "", fmt.Errorf("pki: stat tunnel key: %w", keyErr)
	}

	if certErr == nil && keyErr == nil {
		keep, checkErr := existingTunnelCertValid(cleanDir, certPath, ipSANs, dnsSANs)
		if checkErr != nil {
			return "", "", checkErr
		}
		if keep {
			return certPath, keyPath, nil
		}
	}

	ca, err := LoadCA(filepath.Join(cleanDir, "ca.crt"), filepath.Join(cleanDir, "ca.key"))
	if err != nil {
		return "", "", fmt.Errorf("pki: load CA for tunnel cert: %w", err)
	}
	defer func() {
		for i := range ca.KeyPEM {
			ca.KeyPEM[i] = 0
		}
	}()
	ck, err := IssueTunnelServerCert(ca, ipSANs, dnsSANs)
	if err != nil {
		return "", "", err
	}
	if err := SaveCertKey(certPath, keyPath, ck); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}

func existingTunnelCertValid(pkiDir, certPath string, ipSANs []netip.Addr, dnsSANs []string) (bool, error) {
	certPEM, err := LoadCertPEM(certPath)
	if err != nil {
		return false, fmt.Errorf("pki: load existing tunnel cert: %w", err)
	}
	caPEM, err := LoadCertPEM(filepath.Join(pkiDir, "ca.crt"))
	if err != nil {
		return false, fmt.Errorf("pki: load CA cert: %w", err)
	}
	caPool, _, err := parseCAPoolWithCerts(caPEM)
	if err != nil {
		return false, err
	}
	if existingCertMatchesCAAndSANs(certPEM, caPool, ipSANs, dnsSANs) {
		return true, nil
	}
	// If ca.key is absent (CA-keyless host) and existing cert still chains to ca.crt, keep it.
	if existingCertChainsToCA(certPEM, caPool) {
		if _, keyErr := os.Lstat(filepath.Join(pkiDir, "ca.key")); errors.Is(keyErr, os.ErrNotExist) {
			return true, nil
		}
	}
	return false, nil
}

func existingCertChainsToCA(certPEM []byte, caPool *x509.CertPool) bool {
	leaf, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return false
	}
	_, verifyErr := leaf.Verify(x509.VerifyOptions{
		Roots:     caPool,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return verifyErr == nil
}

func existingCertMatchesCAAndSANs(certPEM []byte, caPool *x509.CertPool, ipSANs []netip.Addr, dnsSANs []string) bool {
	leaf, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return false
	}
	if _, verifyErr := leaf.Verify(x509.VerifyOptions{
		Roots:     caPool,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); verifyErr != nil {
		return false
	}
	return tunnelCertCoversSANs(leaf, ipSANs, dnsSANs)
}

func tunnelCertCoversSANs(cert *x509.Certificate, ipSANs []netip.Addr, dnsSANs []string) bool {
	if cert == nil {
		return false
	}
	haveDNS := make(map[string]struct{}, len(cert.DNSNames))
	for _, d := range cert.DNSNames {
		haveDNS[strings.ToLower(strings.TrimSpace(d))] = struct{}{}
	}
	if _, ok := haveDNS[DefaultTunnelServerCN]; !ok {
		return false
	}
	for _, d := range dnsSANs {
		norm := strings.ToLower(strings.TrimSpace(d))
		if norm == "" {
			continue
		}
		if _, ok := haveDNS[norm]; !ok {
			return false
		}
	}
	haveIP := make(map[netip.Addr]struct{}, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		if addr, ok := netip.AddrFromSlice(ip); ok {
			haveIP[addr.Unmap()] = struct{}{}
		}
	}
	for _, want := range ipSANs {
		if !want.IsValid() || want.IsUnspecified() {
			continue
		}
		if _, ok := haveIP[want.Unmap()]; !ok {
			return false
		}
	}
	return true
}

// VerifyStrictPinnedEnrollmentChain strictly verifies that a server certificate chain
// presented during direct tls:// enrollment chains to a CA matching expectedCASHA256.
// It NEVER falls back to SystemCertPool so a compromised public CA or rogue WebPKI
// server cannot intercept direct enrollment join tokens.
func VerifyStrictPinnedEnrollmentChain(rawCerts [][]byte, serverName, expectedCASHA256 string, now time.Time) error {
	normFP, err := NormalizeSHA256Fingerprint(expectedCASHA256)
	if err != nil {
		return err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	certs, err := parseRawCertChain(rawCerts)
	if err != nil {
		return err
	}
	leaf := certs[0]
	pinnedCA, intermediates := splitPinnedCAAndIntermediates(certs, normFP)
	if pinnedCA == nil {
		return fmt.Errorf("%w: server certificate does not match pinned --ca-sha256 fingerprint (for TLS-terminating reverse proxies, use a wss:// endpoint)", ErrUnauthorizedPeer)
	}
	if err := verifyPinnedTunnelServerLeaf(leaf, pinnedCA, intermediates, serverName, now); err != nil {
		return fmt.Errorf("%w: server certificate failed pinned CA verification", ErrUnauthorizedPeer)
	}
	return nil
}

// VerifyEnrollmentCertBundle verifies that caCertPEM matches expectedCASHA256 and that
// enrollCertPEM is an active ECDSA P-256 server certificate issued by caCertPEM.
// Used by wss:// enrollment clients behind an L7 TLS proxy to authenticate the control
// plane and obtain its encryption public key BEFORE sending any join token.
func VerifyEnrollmentCertBundle(caCertPEM, enrollCertPEM []byte, expectedCASHA256 string, now time.Time) (*x509.Certificate, *ecdsa.PublicKey, error) {
	normFP, err := NormalizeSHA256Fingerprint(expectedCASHA256)
	if err != nil {
		return nil, nil, err
	}
	caPool, caCerts, err := parseCAPoolWithCerts(caCertPEM)
	if err != nil {
		return nil, nil, err
	}
	if CertFingerprintSHA256(caCerts[0]) != normFP {
		return nil, nil, fmt.Errorf("%w: server enrollment CA certificate fingerprint mismatch", ErrUnauthorizedPeer)
	}
	leaf, err := parseSingleCertificatePEM(enrollCertPEM)
	if err != nil {
		return nil, nil, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:       caPool,
		DNSName:     DefaultTunnelServerCN,
		CurrentTime: now,
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		return nil, nil, fmt.Errorf("%w: server enrollment certificate failed pinned CA verification", ErrUnauthorizedPeer)
	}
	pub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, nil, fmt.Errorf("%w: server enrollment certificate must carry an ECDSA P-256 public key", ErrUnauthorizedPeer)
	}
	return leaf, pub, nil
}

// VerifyPinnedEnrollmentChain verifies a server certificate chain presented during
// initial one-command enrollment. It succeeds if either:
//  1. A presented CA certificate matches expectedCASHA256 and cryptographically verifies
//     the server leaf certificate (direct TLS connection to waygated), OR
//  2. The server leaf certificate verifies against the system root CA pool for serverName
//     (enrollment proxied through a public TLS L7 reverse proxy like nginx/CDN; the caller
//     must still verify the returned CA certificate PEM against expectedCASHA256).
func VerifyPinnedEnrollmentChain(rawCerts [][]byte, serverName, expectedCASHA256 string, now time.Time) (pinnedDirect bool, err error) {
	return VerifyPinnedEnrollmentChainWithRoots(rawCerts, serverName, expectedCASHA256, nil, now)
}

// VerifyPinnedEnrollmentChainWithRoots behaves like VerifyPinnedEnrollmentChain, using
// fallbackRoots (or x509.SystemCertPool when nil) for verifying outer TLS certificates
// presented by an L7 reverse proxy in front of waygated.
func VerifyPinnedEnrollmentChainWithRoots(
	rawCerts [][]byte,
	serverName, expectedCASHA256 string,
	fallbackRoots *x509.CertPool,
	now time.Time,
) (pinnedDirect bool, err error) {
	normFP, err := NormalizeSHA256Fingerprint(expectedCASHA256)
	if err != nil {
		return false, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	certs, err := parseRawCertChain(rawCerts)
	if err != nil {
		return false, err
	}

	leaf := certs[0]
	pinnedCA, intermediates := splitPinnedCAAndIntermediates(certs, normFP)
	if pinnedCA != nil {
		if err := verifyPinnedTunnelServerLeaf(leaf, pinnedCA, intermediates, serverName, now); err != nil {
			return false, fmt.Errorf("%w: server certificate failed pinned CA verification", ErrUnauthorizedPeer)
		}
		return true, nil
	}

	// Fallback: verify against system (or configured) root CAs for L7 reverse proxy (e.g. nginx with Let's Encrypt).
	if err := verifyLeafAgainstFallbackRoots(leaf, intermediates, fallbackRoots, serverName, now); err != nil {
		return false, err
	}
	return false, nil
}

func parseRawCertChain(rawCerts [][]byte) ([]*x509.Certificate, error) {
	if len(rawCerts) == 0 {
		return nil, fmt.Errorf("%w: server presented no certificates", ErrUnauthorizedPeer)
	}
	certs := make([]*x509.Certificate, 0, len(rawCerts))
	for _, raw := range rawCerts {
		c, err := x509.ParseCertificate(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: malformed server certificate", ErrUnauthorizedPeer)
		}
		certs = append(certs, c)
	}
	return certs, nil
}

func splitPinnedCAAndIntermediates(certs []*x509.Certificate, normFP string) (*x509.Certificate, *x509.CertPool) {
	intermediates := x509.NewCertPool()
	var pinnedCA *x509.Certificate
	for _, c := range certs[1:] {
		if c.IsCA && CertFingerprintSHA256(c) == normFP {
			pinnedCA = c
		} else {
			intermediates.AddCert(c)
		}
	}
	if pinnedCA == nil && certs[0].IsCA && CertFingerprintSHA256(certs[0]) == normFP {
		pinnedCA = certs[0]
	}
	return pinnedCA, intermediates
}

func verifyPinnedTunnelServerLeaf(leaf, root *x509.Certificate, intermediates *x509.CertPool, serverName string, now time.Time) error {
	if serverName != "" {
		if err := verifyLeafAgainstRoot(leaf, root, intermediates, serverName, now); err == nil {
			return nil
		}
	}
	return verifyLeafAgainstRoot(leaf, root, intermediates, DefaultTunnelServerCN, now)
}

func verifyLeafAgainstRoot(leaf, root *x509.Certificate, intermediates *x509.CertPool, serverName string, now time.Time) error {
	roots := x509.NewCertPool()
	roots.AddCert(root)
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		DNSName:       serverName,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err
}

func verifyLeafAgainstFallbackRoots(
	leaf *x509.Certificate,
	intermediates, fallbackRoots *x509.CertPool,
	serverName string,
	now time.Time,
) error {
	if serverName == "" {
		return fmt.Errorf("%w: server certificate does not match pinned CA fingerprint", ErrUnauthorizedPeer)
	}
	roots := fallbackRoots
	if roots == nil {
		var err error
		roots, err = x509.SystemCertPool()
		if err != nil || roots == nil {
			return fmt.Errorf("%w: server certificate does not match pinned CA fingerprint", ErrUnauthorizedPeer)
		}
	}
	if _, verr := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		DNSName:       serverName,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); verr != nil {
		return fmt.Errorf("%w: server certificate failed both pinned CA and system CA verification", ErrUnauthorizedPeer)
	}
	return nil
}

// VerifyEnrolledBundle checks that caCertPEM matches expectedCASHA256, nodeCertPEM chains
// to caCertPEM with ClientAuth EKU, and nodeCertPEM matches keyPEM.
func VerifyEnrolledBundle(caCertPEM, nodeCertPEM, keyPEM []byte, expectedCASHA256 string, now time.Time) (*x509.Certificate, error) {
	normFP, err := NormalizeSHA256Fingerprint(expectedCASHA256)
	if err != nil {
		return nil, err
	}
	caPool, caCerts, err := parseCAPoolWithCerts(caCertPEM)
	if err != nil {
		return nil, err
	}
	if CertFingerprintSHA256(caCerts[0]) != normFP {
		return nil, fmt.Errorf("%w: enrolled CA certificate fingerprint mismatch", ErrUnauthorizedPeer)
	}
	leaf, err := parseSingleCertificatePEM(nodeCertPEM)
	if err != nil {
		return nil, err
	}
	priv, err := parseECDSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	pub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&priv.PublicKey) {
		return nil, fmt.Errorf("%w: enrolled certificate does not match local private key", ErrUnauthorizedPeer)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:       caPool,
		CurrentTime: now,
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return nil, fmt.Errorf("%w: enrolled node certificate failed CA verification", ErrUnauthorizedPeer)
	}
	return leaf, nil
}

func validateNodeClientIdentity(identity string) error {
	if err := validateName(identity); err != nil {
		return fmt.Errorf("%w: invalid node identity: %w", ErrInvalidConfig, err)
	}
	if identity == DefaultClientCN || identity == DefaultTunnelServerCN {
		return fmt.Errorf("%w: node identity %q is reserved for control plane", ErrInvalidConfig, identity)
	}
	return nil
}

func parseAndVerifyECDSACSR(csrPEM []byte) (*ecdsa.PublicKey, error) {
	block, rest := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return nil, fmt.Errorf("%w: expected CERTIFICATE REQUEST block", ErrInvalidPEM)
	}
	if len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("%w: unexpected trailing data after CSR block", ErrInvalidPEM)
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: parse CSR failed", ErrInvalidPEM)
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("%w: CSR signature verification failed", ErrInvalidPEM)
	}
	pub, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: CSR public key must be ECDSA P-256", ErrInvalidConfig)
	}
	return pub, nil
}
