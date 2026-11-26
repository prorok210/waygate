package pki

import (
	"crypto/x509"
	"fmt"
	"time"
)

// CertInfo describes metadata and remaining validity of an inspected X.509 certificate.
type CertInfo struct {
	SubjectCN     string    `json:"subject_cn"`
	SerialHex     string    `json:"serial_hex"`
	IsCA          bool      `json:"is_ca"`
	NotBefore     time.Time `json:"not_before"`
	NotAfter      time.Time `json:"not_after"`
	DaysRemaining float64   `json:"days_remaining"`
	DNSNames      []string  `json:"dns_names,omitempty"`
	IPAddresses   []string  `json:"ip_addresses,omitempty"`
}

// CertExpiryDays returns the remaining validity in days for a single PEM-encoded
// X.509 certificate relative to now (defaulting to time.Now().UTC() if now is zero).
// Expired certificates yield negative values.
func CertExpiryDays(certPEM []byte, now time.Time) (float64, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cert, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return 0, err
	}
	return certExpiryDays(cert, now), nil
}

// InspectCertPEM parses a single PEM-encoded X.509 certificate and returns its
// metadata and remaining validity relative to now (defaulting to time.Now().UTC() if zero).
func InspectCertPEM(certPEM []byte, now time.Time) (*CertInfo, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cert, err := parseSingleCertificatePEM(certPEM)
	if err != nil {
		return nil, err
	}

	var serialHex string
	if cert.SerialNumber != nil {
		serialHex = fmt.Sprintf("%x", cert.SerialNumber)
	}

	var dnsNames []string
	if len(cert.DNSNames) > 0 {
		dnsNames = append([]string(nil), cert.DNSNames...)
	}

	var ipAddrs []string
	if len(cert.IPAddresses) > 0 {
		ipAddrs = make([]string, 0, len(cert.IPAddresses))
		for _, ip := range cert.IPAddresses {
			ipAddrs = append(ipAddrs, ip.String())
		}
	}

	return &CertInfo{
		SubjectCN:     cert.Subject.CommonName,
		SerialHex:     serialHex,
		IsCA:          cert.IsCA,
		NotBefore:     cert.NotBefore.UTC(),
		NotAfter:      cert.NotAfter.UTC(),
		DaysRemaining: certExpiryDays(cert, now),
		DNSNames:      dnsNames,
		IPAddresses:   ipAddrs,
	}, nil
}

// InspectCertFile safely reads a certificate PEM file from disk (refusing symlinks)
// and inspects its metadata and remaining validity relative to now.
func InspectCertFile(path string, now time.Time) (*CertInfo, error) {
	certPEM, err := LoadCertPEM(path)
	if err != nil {
		return nil, fmt.Errorf("pki: load cert: %w", err)
	}
	return InspectCertPEM(certPEM, now)
}

func certExpiryDays(cert *x509.Certificate, now time.Time) float64 {
	return cert.NotAfter.Sub(now).Hours() / 24.0
}

func minCertExpiryDays(leaf *x509.Certificate, caCerts []*x509.Certificate, now time.Time) float64 {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	found := false
	var minDays float64
	consider := func(c *x509.Certificate) {
		if c == nil {
			return
		}
		d := certExpiryDays(c, now)
		if !found || d < minDays {
			minDays = d
			found = true
		}
	}
	consider(leaf)
	for _, c := range caCerts {
		consider(c)
	}
	if !found {
		return 0
	}
	return minDays
}
