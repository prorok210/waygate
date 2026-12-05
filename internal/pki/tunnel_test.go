package pki

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAndSignNodeClientCSR(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err)

	// Client requests an untrusted CN ("waygated"); CP must ignore it and stamp authoritative identity.
	csrPEM, keyPEM, err := GenerateCSR("waygated")
	require.NoError(t, err)
	require.NotEmpty(t, csrPEM)
	require.NotEmpty(t, keyPEM)

	certPEM, cert, err := SignNodeClientCSR(ca, csrPEM, "agent-node-42")
	require.NoError(t, err)
	assert.Equal(t, "agent-node-42", cert.Subject.CommonName)
	assert.Equal(t, []string{"agent-node-42"}, cert.DNSNames)
	assert.Contains(t, cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
	assert.NotContains(t, cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth)
	assert.False(t, cert.IsCA)

	fp := CertFingerprintSHA256(ca.Cert)
	verified, err := VerifyEnrolledBundle(ca.CertPEM, certPEM, keyPEM, fp, time.Now().UTC())
	require.NoError(t, err)
	assert.Equal(t, "agent-node-42", verified.Subject.CommonName)

	// Reserved control-plane identity must be rejected.
	_, _, err = SignNodeClientCSR(ca, csrPEM, DefaultClientCN)
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Mismatched private key must fail bundle verification.
	_, otherKeyPEM, err := GenerateCSR("other")
	require.NoError(t, err)
	_, err = VerifyEnrolledBundle(ca.CertPEM, certPEM, otherKeyPEM, fp, time.Now().UTC())
	require.ErrorIs(t, err, ErrUnauthorizedPeer)

	// Wrong CA fingerprint must fail bundle verification.
	otherCA, err := InitCA()
	require.NoError(t, err)
	_, err = VerifyEnrolledBundle(ca.CertPEM, certPEM, keyPEM, CertFingerprintSHA256(otherCA.Cert), time.Now().UTC())
	require.ErrorIs(t, err, ErrUnauthorizedPeer)
}

func TestSignNodeClientCSRRejectsRSAKey(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err)

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "rsa-node"},
	}, rsaKey)
	require.NoError(t, err)
	csrPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})

	_, _, err = SignNodeClientCSR(ca, csrPEM, "agent-rsa")
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestCAFingerprintAndPinnedEnrollmentChain(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err)
	otherCA, err := InitCA()
	require.NoError(t, err)

	fp, err := CAFingerprintSHA256FromPEM(ca.CertPEM)
	require.NoError(t, err)
	assert.Len(t, fp, 64)

	// Normalization accepts uppercase, sha256: prefix, and colons.
	var colonParts []string
	for i := 0; i < len(fp); i += 2 {
		colonParts = append(colonParts, strings.ToUpper(fp[i:i+2]))
	}
	norm, err := NormalizeSHA256Fingerprint("SHA256:" + strings.Join(colonParts, ":"))
	require.NoError(t, err)
	assert.Equal(t, fp, norm)

	_, err = NormalizeSHA256Fingerprint("not-a-hash")
	require.ErrorIs(t, err, ErrInvalidConfig)

	srvCK, err := IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"tunnel.example.com"})
	require.NoError(t, err)
	assert.Contains(t, srvCK.Cert.DNSNames, DefaultTunnelServerCN)
	assert.Contains(t, srvCK.Cert.DNSNames, "tunnel.example.com")

	// Direct pinned verification succeeds when server presents [leaf, ca].
	pinned, err := VerifyPinnedEnrollmentChain([][]byte{srvCK.Cert.Raw, ca.Cert.Raw}, "tunnel.example.com", fp, time.Now().UTC())
	require.NoError(t, err)
	assert.True(t, pinned)

	// Direct pinned verification succeeds for tunnel-only CN cert even when dialing by IP without IP SAN.
	tunnelOnlyCK, err := IssueTunnelServerCert(ca, nil, nil)
	require.NoError(t, err)
	pinned, err = VerifyPinnedEnrollmentChain([][]byte{tunnelOnlyCK.Cert.Raw, ca.Cert.Raw}, "198.51.100.1", fp, time.Now().UTC())
	require.NoError(t, err)
	assert.True(t, pinned)

	// A compromised legacy node cert signed by the same internal CA (neither serverName nor DefaultTunnelServerCN)
	// MUST be rejected during pinned enrollment.
	legacyNodeCK, err := IssueNodeCert(ca, "legacy-node-1", []netip.Addr{netip.MustParseAddr("198.51.100.5")}, nil)
	require.NoError(t, err)
	_, err = VerifyPinnedEnrollmentChain([][]byte{legacyNodeCK.Cert.Raw, ca.Cert.Raw}, "198.51.100.1", fp, time.Now().UTC())
	require.ErrorIs(t, err, ErrUnauthorizedPeer)

	// Wrong CA fingerprint fails closed.
	_, err = VerifyPinnedEnrollmentChain([][]byte{srvCK.Cert.Raw, ca.Cert.Raw}, "tunnel.example.com", CertFingerprintSHA256(otherCA.Cert), time.Now().UTC())
	require.ErrorIs(t, err, ErrUnauthorizedPeer)

	// Server leaf signed by attacker CA even if attacker appends genuine CA fails closed.
	evilCK, err := IssueTunnelServerCert(otherCA, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"tunnel.example.com"})
	require.NoError(t, err)
	_, err = VerifyPinnedEnrollmentChain([][]byte{evilCK.Cert.Raw, ca.Cert.Raw}, "tunnel.example.com", fp, time.Now().UTC())
	require.ErrorIs(t, err, ErrUnauthorizedPeer)
}

func TestEnsureTunnelServerCert(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pki")
	require.NoError(t, EnsureDir(dir))
	ca, err := InitCA()
	require.NoError(t, err)
	require.NoError(t, SaveCA(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "ca.key"), ca))

	certPath, keyPath, err := EnsureTunnelServerCert(dir, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"tunnel.example.com"})
	require.NoError(t, err)

	ck1, err := LoadCertKey(certPath, keyPath)
	require.NoError(t, err)
	assert.Contains(t, ck1.Cert.DNSNames, DefaultTunnelServerCN)

	// Calling again is idempotent and does not regenerate.
	certPath2, keyPath2, err := EnsureTunnelServerCert(dir, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	assert.Equal(t, certPath, certPath2)
	assert.Equal(t, keyPath, keyPath2)
	ck2, err := LoadCertKey(certPath2, keyPath2)
	require.NoError(t, err)
	assert.Equal(t, ck1.Cert.SerialNumber, ck2.Cert.SerialNumber)

	// Key file permissions must be 0600.
	info, err := os.Stat(keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Adding a new DNS or IP SAN (e.g. operator sets agent_tunnel_public_url) refreshes the cert.
	certPath3, keyPath3, err := EnsureTunnelServerCert(
		dir,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("198.51.100.10")},
		[]string{"tunnel.example.com", "new-tunnel.example.com"},
	)
	require.NoError(t, err)
	ck3, err := LoadCertKey(certPath3, keyPath3)
	require.NoError(t, err)
	assert.NotEqual(t, ck1.Cert.SerialNumber, ck3.Cert.SerialNumber)
	assert.Contains(t, ck3.Cert.DNSNames, "new-tunnel.example.com")
	assert.Contains(t, ck3.Cert.DNSNames, DefaultTunnelServerCN)
}

func TestSignNodeClientCSRRejectsReservedTunnelCNAndVerifiesL7FallbackRoots(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err)
	csrPEM, _, err := GenerateCSR("any-cn")
	require.NoError(t, err)
	require.NoError(t, ValidateECDSACSR(csrPEM))

	_, _, err = SignNodeClientCSR(ca, csrPEM, DefaultTunnelServerCN)
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Distinct outer L7 proxy CA + leaf cert for proxy.example.com.
	outerCA, err := InitCA(WithCommonName("public-webpki-test-ca"))
	require.NoError(t, err)
	outerLeaf, err := IssueNodeCert(outerCA, "proxy.example.com", nil, []string{"proxy.example.com"})
	require.NoError(t, err)

	outerRoots := x509.NewCertPool()
	outerRoots.AddCert(outerCA.Cert)

	pinnedDirect, err := VerifyPinnedEnrollmentChainWithRoots(
		[][]byte{outerLeaf.Cert.Raw},
		"proxy.example.com",
		CertFingerprintSHA256(ca.Cert),
		outerRoots,
		time.Now().UTC(),
	)
	require.NoError(t, err)
	assert.False(t, pinnedDirect, "outer WebPKI chain must be distinguished from direct CA pin")

	// Wrong serverName against outer CA must fail closed.
	_, err = VerifyPinnedEnrollmentChainWithRoots(
		[][]byte{outerLeaf.Cert.Raw},
		"evil.example.com",
		CertFingerprintSHA256(ca.Cert),
		outerRoots,
		time.Now().UTC(),
	)
	require.ErrorIs(t, err, ErrUnauthorizedPeer)
}
