package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"slices"
	"strings"

	"github.com/prorok210/waygate/internal/crypto"
)

// ServerTLSConfig builds a strict TLS 1.3 mTLS server configuration requiring
// client certificates signed by caCertPEM whose identity (CN/SAN) matches
// allowedClientCN (defaulting to "waygated" when empty).
func ServerTLSConfig(caCertPEM, serverCertPEM, serverKeyPEM []byte, allowedClientCN string) (*tls.Config, error) {
	keyCopy := append([]byte(nil), serverKeyPEM...)
	defer crypto.SecureZero(keyCopy)

	if allowedClientCN == "" {
		allowedClientCN = DefaultClientCN
	} else if err := validateName(allowedClientCN); err != nil {
		return nil, fmt.Errorf("%w: invalid allowedClientCN: %w", ErrInvalidConfig, err)
	}

	caPool, err := parseCAPool(caCertPEM)
	if err != nil {
		return nil, err
	}
	serverCert, err := parseTLSKeyPair(serverCertPEM, keyCopy)
	if err != nil {
		return nil, err
	}

	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{serverCert},
		ClientCAs:              caPool,
		ClientAuth:             tls.RequireAndVerifyClientCert,
		SessionTicketsDisabled: true,
		VerifyConnection:       makeServerVerifyConnection(allowedClientCN),
	}, nil
}

func makeServerVerifyConnection(expectedCN string) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if cs.Version < tls.VersionTLS13 {
			return fmt.Errorf("%w: TLS version 0x%04x below TLS 1.3", ErrUnauthorizedPeer, cs.Version)
		}
		if len(cs.VerifiedChains) == 0 || len(cs.VerifiedChains[0]) == 0 {
			return fmt.Errorf("%w: missing verified client certificate chain", ErrUnauthorizedPeer)
		}
		leaf := cs.VerifiedChains[0][0]
		if !verifyClientIdentity(leaf, expectedCN) {
			return fmt.Errorf("%w: client identity does not match allowed CN", ErrUnauthorizedPeer)
		}
		return nil
	}
}

// ParseClientCertificate validates and parses a CA bundle and client cert/key PEM pair
// so callers can cache parsed TLS credentials and zero raw private key PEM slices immediately.
func ParseClientCertificate(caCertPEM, clientCertPEM, clientKeyPEM []byte) (*x509.CertPool, tls.Certificate, error) {
	keyCopy := append([]byte(nil), clientKeyPEM...)
	defer crypto.SecureZero(keyCopy)

	caPool, err := parseCAPool(caCertPEM)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	clientCert, err := parseTLSKeyPair(clientCertPEM, keyCopy)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	return caPool, clientCert, nil
}

// ClientTLSConfigFromParsed builds a strict TLS 1.3 mTLS client configuration from a
// pre-parsed CA pool and client certificate without retaining raw private key PEM bytes.
func ClientTLSConfigFromParsed(caPool *x509.CertPool, cert tls.Certificate, serverName string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS13,
		RootCAs:            caPool,
		Certificates:       []tls.Certificate{cert},
		ServerName:         serverName,
		InsecureSkipVerify: false,
	}
}

// ClientTLSConfig builds a strict TLS 1.3 mTLS client configuration that verifies
// the remote agent server certificate against caCertPEM and presents the client cert.
func ClientTLSConfig(caCertPEM, clientCertPEM, clientKeyPEM []byte, serverName string) (*tls.Config, error) {
	keyCopy := append([]byte(nil), clientKeyPEM...)
	defer crypto.SecureZero(keyCopy)

	if serverName != "" {
		if err := validateName(serverName); err != nil {
			return nil, fmt.Errorf("%w: invalid serverName: %w", ErrInvalidConfig, err)
		}
	}

	caPool, clientCert, err := ParseClientCertificate(caCertPEM, clientCertPEM, keyCopy)
	if err != nil {
		return nil, err
	}

	return ClientTLSConfigFromParsed(caPool, clientCert, serverName), nil
}

// ServerTLSConfigFromFiles loads CA and server cert/key PEM files safely from disk
// (refusing symlinks and private key permissions > 0600) and builds a ServerTLSConfig.
func ServerTLSConfigFromFiles(caCertPath, serverCertPath, serverKeyPath, allowedClientCN string) (*tls.Config, error) {
	caPEM, err := LoadCertPEM(caCertPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA cert: %w", err)
	}
	certPEM, err := LoadCertPEM(serverCertPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load server cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(serverKeyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load server key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)
	return ServerTLSConfig(caPEM, certPEM, keyPEM, allowedClientCN)
}

// ClientTLSConfigFromFiles loads CA and client cert/key PEM files safely from disk
// (refusing symlinks and private key permissions > 0600) and builds a ClientTLSConfig.
func ClientTLSConfigFromFiles(caCertPath, clientCertPath, clientKeyPath, serverName string) (*tls.Config, error) {
	caPEM, err := LoadCertPEM(caCertPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load CA cert: %w", err)
	}
	certPEM, err := LoadCertPEM(clientCertPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load client cert: %w", err)
	}
	keyPEM, err := LoadKeyPEM(clientKeyPath)
	if err != nil {
		return nil, fmt.Errorf("pki: load client key: %w", err)
	}
	defer crypto.SecureZero(keyPEM)
	return ClientTLSConfig(caPEM, certPEM, keyPEM, serverName)
}

func parseCAPool(caCertPEM []byte) (*x509.CertPool, error) {
	pool, _, err := parseCAPoolWithCerts(caCertPEM)
	return pool, err
}

func parseCAPoolWithCerts(caCertPEM []byte) (*x509.CertPool, []*x509.Certificate, error) {
	pool := x509.NewCertPool()
	var certs []*x509.Certificate
	rest := caCertPEM
	for len(strings.TrimSpace(string(rest))) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil, nil, fmt.Errorf("%w: invalid CA PEM block", ErrInvalidPEM)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: invalid CA certificate", ErrInvalidPEM)
		}
		if !cert.IsCA {
			return nil, nil, fmt.Errorf("%w: certificate in CA bundle is not a CA", ErrInvalidConfig)
		}
		pool.AddCert(cert)
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return nil, nil, fmt.Errorf("%w: empty CA bundle", ErrInvalidPEM)
	}
	return pool, certs, nil
}

func parseTLSKeyPair(certPEM, keyPEM []byte) (tls.Certificate, error) {
	if len(certPEM) == 0 || len(keyPEM) == 0 {
		return tls.Certificate{}, fmt.Errorf("%w: empty certificate or key PEM", ErrInvalidPEM)
	}
	keyCopy := append([]byte(nil), keyPEM...)
	defer crypto.SecureZero(keyCopy)

	cert, err := tls.X509KeyPair(certPEM, keyCopy)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("%w: invalid certificate/key pair", ErrInvalidPEM)
	}
	if len(cert.Certificate) == 0 {
		return tls.Certificate{}, fmt.Errorf("%w: empty certificate chain", ErrInvalidPEM)
	}
	if cert.Leaf == nil {
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("%w: failed to parse leaf certificate", ErrInvalidPEM)
		}
		cert.Leaf = leaf
	}
	ecKey, ok := cert.PrivateKey.(*ecdsa.PrivateKey)
	if !ok || ecKey.Curve != elliptic.P256() {
		return tls.Certificate{}, fmt.Errorf("%w: private key must be ECDSA P-256", ErrInvalidPEM)
	}
	return cert, nil
}

func verifyClientIdentity(leaf *x509.Certificate, allowedCN string) bool {
	if leaf == nil || allowedCN == "" {
		return false
	}
	if !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth) {
		return false
	}
	// If DNS SANs are present, allowedCN must be listed and any non-empty CN must agree
	// (preventing mixed CN/SAN spoofing). If no DNS SANs are present, CN must match exactly.
	if len(leaf.DNSNames) > 0 {
		if !slices.Contains(leaf.DNSNames, allowedCN) {
			return false
		}
		if leaf.Subject.CommonName != "" && leaf.Subject.CommonName != allowedCN {
			return false
		}
		return true
	}
	return leaf.Subject.CommonName == allowedCN
}
