package pki

import (
	"crypto/x509"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultCertExpiringSoonDays is the threshold (inclusive) at which a valid
	// certificate is classified as expiring_soon.
	DefaultCertExpiringSoonDays = 30.0

	CertStatusValid        = "valid"
	CertStatusExpiringSoon = "expiring_soon"
	CertStatusExpired      = "expired"
	CertStatusUnavailable  = "unavailable"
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

// CertStatus summarizes a certificate's lifecycle state and metadata for API/status reporting.
type CertStatus struct {
	Status    string     `json:"status"`
	SubjectCN string     `json:"subject_cn,omitempty"`
	Serial    string     `json:"serial,omitempty"`
	NotBefore *time.Time `json:"not_before,omitempty"`
	NotAfter  *time.Time `json:"not_after,omitempty"`
	DaysLeft  *float64   `json:"days_left,omitempty"`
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

// ClassifyCertInfo converts a parsed CertInfo into a CertStatus using thresholdDays
// (defaulting to DefaultCertExpiringSoonDays when <= 0).
func ClassifyCertInfo(info *CertInfo, now time.Time, thresholdDays float64) CertStatus {
	if info == nil {
		return CertStatus{Status: CertStatusUnavailable}
	}
	if thresholdDays <= 0 {
		thresholdDays = DefaultCertExpiringSoonDays
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	daysLeft := info.DaysRemaining
	if !info.NotAfter.IsZero() {
		daysLeft = info.NotAfter.Sub(now).Hours() / 24.0
	}

	status := CertStatusValid
	switch {
	case daysLeft <= 0:
		status = CertStatusExpired
	case daysLeft <= thresholdDays:
		status = CertStatusExpiringSoon
	}

	notBefore := info.NotBefore.UTC()
	notAfter := info.NotAfter.UTC()
	return CertStatus{
		Status:    status,
		SubjectCN: info.SubjectCN,
		Serial:    info.SerialHex,
		NotBefore: &notBefore,
		NotAfter:  &notAfter,
		DaysLeft:  &daysLeft,
	}
}

// InspectNodeCertFile inspects <pkiDir>/nodes/<nodeName>.crt safely and degrades
// gracefully to Status="unavailable" when pkiDir is empty, nodeName is unsafe,
// or the certificate file is missing/unreadable/invalid.
func InspectNodeCertFile(pkiDir, nodeName string, now time.Time) CertStatus {
	cleanDir := strings.TrimSpace(pkiDir)
	if cleanDir == "" || !validateNodeCertName(nodeName) {
		return CertStatus{Status: CertStatusUnavailable}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	certPath := filepath.Join(filepath.Clean(cleanDir), "nodes", nodeName+".crt")
	info, err := InspectCertFile(certPath, now)
	if err != nil {
		return CertStatus{Status: CertStatusUnavailable}
	}
	return ClassifyCertInfo(info, now, DefaultCertExpiringSoonDays)
}

func validateNodeCertName(nodeName string) bool {
	if nodeName == "" || strings.TrimSpace(nodeName) != nodeName {
		return false
	}
	if nodeName == "." || nodeName == ".." || strings.Contains(nodeName, "..") {
		return false
	}
	if strings.ContainsAny(nodeName, `/\`) {
		return false
	}
	for _, r := range nodeName {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return filepath.Base(nodeName) == nodeName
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
