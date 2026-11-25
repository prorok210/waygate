package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"time"
)

const (
	// DefaultCACommonName is the default Common Name for the internal waygate CA.
	DefaultCACommonName = "waygate-internal-ca"

	// DefaultClientCN is the expected client identity for waygated mTLS connections.
	DefaultClientCN = "waygated"

	// DefaultCAValidity is the default lifetime for newly generated internal CAs.
	DefaultCAValidity = 10 * 365 * 24 * time.Hour

	// DefaultLeafValidity is the default lifetime for newly issued client and node certs.
	DefaultLeafValidity = 3 * 365 * 24 * time.Hour

	clockSkewBackdate = 5 * time.Minute
)

var (
	// ErrInvalidConfig indicates invalid certificate, key, or TLS configuration input.
	ErrInvalidConfig = errors.New("pki: invalid configuration")

	// ErrInvalidPEM indicates missing, malformed, or unsupported PEM material.
	ErrInvalidPEM = errors.New("pki: invalid PEM material")

	// ErrSymlink indicates that a symlink was encountered on a PKI path or parent directory.
	ErrSymlink = errors.New("pki: refusing to follow symlink")

	// ErrInsecurePermissions indicates file permissions looser than 0600 on private key material.
	ErrInsecurePermissions = errors.New("pki: insecure private key permissions")

	// ErrUnauthorizedPeer indicates a peer certificate failed identity verification.
	ErrUnauthorizedPeer = errors.New("pki: unauthorized peer certificate")
)

// CA represents an internal ECDSA P-256 certificate authority.
type CA struct {
	CertPEM []byte
	KeyPEM  []byte
	Cert    *x509.Certificate
	Key     *ecdsa.PrivateKey
}

// CertKey represents a PEM-encoded X.509 certificate and matching ECDSA P-256 private key.
type CertKey struct {
	CertPEM []byte
	KeyPEM  []byte
	Cert    *x509.Certificate
	Key     *ecdsa.PrivateKey
}

type issueConfig struct {
	commonName string
	validity   time.Duration
	now        func() time.Time
}

// Option customizes certificate generation parameters.
type Option func(*issueConfig)

// WithCommonName overrides the default Common Name for CA or client certificate issuance.
func WithCommonName(cn string) Option {
	return func(c *issueConfig) {
		c.commonName = cn
	}
}

// WithValidity overrides the default certificate validity period.
func WithValidity(d time.Duration) Option {
	return func(c *issueConfig) {
		c.validity = d
	}
}

// WithClock overrides the clock used for certificate validity timestamps (primarily for testing).
func WithClock(now func() time.Time) Option {
	return func(c *issueConfig) {
		if now != nil {
			c.now = now
		}
	}
}

func resolveIssueConfig(defaultCN string, defaultValidity time.Duration, opts []Option) (issueConfig, error) {
	cfg := issueConfig{
		commonName: defaultCN,
		validity:   defaultValidity,
		now:        func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if err := validateName(cfg.commonName); err != nil {
		return issueConfig{}, fmt.Errorf("%w: invalid common name: %v", ErrInvalidConfig, err)
	}
	if cfg.validity <= 0 {
		return issueConfig{}, fmt.Errorf("%w: validity must be positive", ErrInvalidConfig)
	}
	return cfg, nil
}

// InitCA generates a new internal ECDSA P-256 self-signed Certificate Authority.
func InitCA(opts ...Option) (*CA, error) {
	cfg, err := resolveIssueConfig(DefaultCACommonName, DefaultCAValidity, opts)
	if err != nil {
		return nil, err
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("pki: generate CA key: %w", err)
	}
	serial, err := randomSerialNumber()
	if err != nil {
		return nil, err
	}
	ski, err := subjectKeyID(&priv.PublicKey)
	if err != nil {
		return nil, err
	}

	now := cfg.now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   cfg.commonName,
			Organization: []string{"waygate"},
		},
		NotBefore:             now.Add(-clockSkewBackdate),
		NotAfter:              now.Add(cfg.validity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		SubjectKeyId:          ski,
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("pki: create CA certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("pki: parse CA certificate: %w", err)
	}
	keyPEM, err := marshalECDSAPrivateKeyPEM(priv)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	return &CA{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Cert:    cert,
		Key:     priv,
	}, nil
}

// IssueClientCert issues an ECDSA P-256 mTLS client certificate signed by ca.
// By default the certificate has CN "waygated" and DNS SAN "waygated".
func IssueClientCert(ca *CA, opts ...Option) (*CertKey, error) {
	if err := validateCA(ca); err != nil {
		return nil, err
	}
	cfg, err := resolveIssueConfig(DefaultClientCN, DefaultLeafValidity, opts)
	if err != nil {
		return nil, err
	}

	now := cfg.now().UTC()
	notAfter, err := computeLeafNotAfter(ca.Cert, now, cfg.validity)
	if err != nil {
		return nil, err
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("pki: generate client key: %w", err)
	}
	serial, err := randomSerialNumber()
	if err != nil {
		return nil, err
	}
	ski, err := subjectKeyID(&priv.PublicKey)
	if err != nil {
		return nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   cfg.commonName,
			Organization: []string{"waygate"},
		},
		DNSNames:              []string{cfg.commonName},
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

	return signLeaf(ca, tmpl, priv)
}

// IssueNodeCert issues an ECDSA P-256 mTLS server certificate for a waygate-agent node
// with the supplied IP SANs (e.g. wg0/loopback addresses) and DNS SANs.
func IssueNodeCert(ca *CA, nodeName string, ipSANs []netip.Addr, dnsSANs []string, opts ...Option) (*CertKey, error) {
	if err := validateCA(ca); err != nil {
		return nil, err
	}
	if err := validateName(nodeName); err != nil {
		return nil, fmt.Errorf("%w: invalid node name: %v", ErrInvalidConfig, err)
	}
	cfg, err := resolveIssueConfig(nodeName, DefaultLeafValidity, opts)
	if err != nil {
		return nil, err
	}

	ips, err := normalizeIPSANs(ipSANs)
	if err != nil {
		return nil, err
	}
	dnsNames, err := normalizeDNSSANs(dnsSANs)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 && len(dnsNames) == 0 {
		return nil, fmt.Errorf("%w: at least one IP or DNS SAN is required for node certificate", ErrInvalidConfig)
	}

	now := cfg.now().UTC()
	notAfter, err := computeLeafNotAfter(ca.Cert, now, cfg.validity)
	if err != nil {
		return nil, err
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("pki: generate node key: %w", err)
	}
	serial, err := randomSerialNumber()
	if err != nil {
		return nil, err
	}
	ski, err := subjectKeyID(&priv.PublicKey)
	if err != nil {
		return nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   nodeName,
			Organization: []string{"waygate"},
		},
		IPAddresses:           ips,
		DNSNames:              dnsNames,
		NotBefore:             now.Add(-clockSkewBackdate),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		SubjectKeyId:          ski,
		AuthorityKeyId:        ca.Cert.SubjectKeyId,
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
	}

	return signLeaf(ca, tmpl, priv)
}

func signLeaf(ca *CA, tmpl *x509.Certificate, priv *ecdsa.PrivateKey) (*CertKey, error) {
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, &priv.PublicKey, ca.Key)
	if err != nil {
		return nil, fmt.Errorf("pki: sign certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("pki: parse signed certificate: %w", err)
	}
	keyPEM, err := marshalECDSAPrivateKeyPEM(priv)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	return &CertKey{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Cert:    cert,
		Key:     priv,
	}, nil
}

func validateCA(ca *CA) error {
	if ca == nil || ca.Cert == nil || ca.Key == nil {
		return fmt.Errorf("%w: CA certificate and key are required", ErrInvalidConfig)
	}
	if !ca.Cert.IsCA {
		return fmt.Errorf("%w: certificate is not a CA", ErrInvalidConfig)
	}
	if ca.Key.Curve != elliptic.P256() {
		return fmt.Errorf("%w: CA key must use ECDSA P-256", ErrInvalidConfig)
	}
	pub, ok := ca.Cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&ca.Key.PublicKey) {
		return fmt.Errorf("%w: CA certificate and private key do not match", ErrInvalidConfig)
	}
	return nil
}

func computeLeafNotAfter(caCert *x509.Certificate, now time.Time, validity time.Duration) (time.Time, error) {
	if now.After(caCert.NotAfter) {
		return time.Time{}, fmt.Errorf("%w: CA certificate is expired", ErrInvalidConfig)
	}
	if now.Before(caCert.NotBefore) {
		return time.Time{}, fmt.Errorf("%w: CA certificate is not yet valid", ErrInvalidConfig)
	}
	notAfter := now.Add(validity)
	if notAfter.After(caCert.NotAfter) {
		notAfter = caCert.NotAfter
	}
	return notAfter, nil
}

func normalizeIPSANs(addrs []netip.Addr) ([]net.IP, error) {
	if len(addrs) == 0 {
		return nil, nil
	}
	seen := make(map[netip.Addr]struct{}, len(addrs))
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if !a.IsValid() {
			return nil, fmt.Errorf("%w: invalid IP SAN", ErrInvalidConfig)
		}
		if a.Zone() != "" {
			return nil, fmt.Errorf("%w: zoned IP SAN is not supported", ErrInvalidConfig)
		}
		unmapped := a.Unmap()
		if _, exists := seen[unmapped]; exists {
			continue
		}
		seen[unmapped] = struct{}{}
		out = append(out, net.IP(unmapped.AsSlice()))
	}
	return out, nil
}

func normalizeDNSSANs(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, raw := range names {
		if err := validateName(raw); err != nil {
			return nil, fmt.Errorf("%w: invalid DNS SAN: %v", ErrInvalidConfig, err)
		}
		lower := strings.ToLower(raw)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, lower)
	}
	return out, nil
}

func validateName(s string) error {
	if s == "" || strings.TrimSpace(s) != s {
		return errors.New("must be non-empty without surrounding whitespace")
	}
	if len(s) > 253 {
		return errors.New("exceeds 253 characters")
	}
	for _, r := range s {
		if r <= 0x20 || r >= 0x7f || r == '/' || r == '\\' {
			return errors.New("contains forbidden character")
		}
	}
	return nil
}

func randomSerialNumber() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	for range 8 {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return nil, fmt.Errorf("pki: generate serial number: %w", err)
		}
		if n.Sign() > 0 {
			return n, nil
		}
	}
	return nil, errors.New("pki: failed to generate positive serial number")
}

func subjectKeyID(pub *ecdsa.PublicKey) ([]byte, error) {
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, fmt.Errorf("pki: marshal public key: %w", err)
	}
	sum := sha256.Sum256(spki)
	return sum[:20], nil
}

func marshalECDSAPrivateKeyPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("pki: marshal private key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func parseSingleCertificatePEM(certPEM []byte) (*x509.Certificate, error) {
	block, rest := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%w: expected CERTIFICATE block", ErrInvalidPEM)
	}
	if len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("%w: unexpected trailing data after CERTIFICATE block", ErrInvalidPEM)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: parse certificate failed", ErrInvalidPEM)
	}
	return cert, nil
}

func parseECDSAPrivateKeyPEM(keyPEM []byte) (*ecdsa.PrivateKey, error) {
	block, rest := pem.Decode(keyPEM)
	if block == nil {
		return nil, fmt.Errorf("%w: missing private key PEM block", ErrInvalidPEM)
	}
	if len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("%w: unexpected trailing data after private key block", ErrInvalidPEM)
	}
	switch block.Type {
	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%w: parse PKCS8 private key failed", ErrInvalidPEM)
		}
		ecKey, ok := parsed.(*ecdsa.PrivateKey)
		if !ok || ecKey.Curve != elliptic.P256() {
			return nil, fmt.Errorf("%w: private key must be ECDSA P-256", ErrInvalidPEM)
		}
		return ecKey, nil
	case "EC PRIVATE KEY":
		ecKey, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil || ecKey.Curve != elliptic.P256() {
			return nil, fmt.Errorf("%w: private key must be ECDSA P-256", ErrInvalidPEM)
		}
		return ecKey, nil
	default:
		return nil, fmt.Errorf("%w: unsupported key PEM type %q", ErrInvalidPEM, block.Type)
	}
}
