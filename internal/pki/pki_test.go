package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
)

func TestInitCAAndIssueCerts(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err, "InitCA")
	assert.True(t, ca.Cert.IsCA)
	assert.True(t, ca.Cert.BasicConstraintsValid)
	assert.True(t, ca.Cert.MaxPathLenZero)
	assert.Equal(t, 0, ca.Cert.MaxPathLen)
	assert.Equal(t, elliptic.P256(), ca.Key.Curve)

	client, err := IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")
	assert.Equal(t, DefaultClientCN, client.Cert.Subject.CommonName)
	assert.Contains(t, client.Cert.DNSNames, DefaultClientCN)
	assert.False(t, client.Cert.IsCA, "client cert must not be a CA")
	assert.Contains(t, client.Cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth)

	wgIP := netip.MustParseAddr("10.250.0.1")
	ulaIP := netip.MustParseAddr("fd00:db8::1")
	loopbackIP := netip.MustParseAddr("127.0.0.1")
	node, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{wgIP, ulaIP, loopbackIP, loopbackIP},
		[]string{"exit-1.example.com", "EXIT-1.EXAMPLE.COM"},
	)
	require.NoError(t, err, "IssueNodeCert")
	assert.Equal(t, "exit-1", node.Cert.Subject.CommonName)
	assert.False(t, node.Cert.IsCA, "node cert must not be a CA")
	assert.Contains(t, node.Cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth)
	assert.Len(t, node.Cert.IPAddresses, 3)
	assert.Equal(t, []string{"exit-1.example.com"}, node.Cert.DNSNames)

	// Verify node cert against CA for both IP and DNS SANs.
	roots := x509.NewCertPool()
	roots.AddCert(ca.Cert)
	for _, host := range []string{"10.250.0.1", "fd00:db8::1", "127.0.0.1", "exit-1.example.com"} {
		_, err := node.Cert.Verify(x509.VerifyOptions{
			Roots:     roots,
			DNSName:   host,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		})
		require.NoErrorf(t, err, "node cert failed verify for %q", host)
	}

	// Missing SANs must fail closed.
	_, err = IssueNodeCert(ca, "exit-1", nil, nil)
	require.ErrorIs(t, err, ErrInvalidConfig, "no SANs provided")
	_, err = IssueNodeCert(ca, "", []netip.Addr{loopbackIP}, nil)
	require.ErrorIs(t, err, ErrInvalidConfig, "empty node name")
	_, err = IssueNodeCert(ca, "exit-1", []netip.Addr{{}}, nil)
	require.ErrorIs(t, err, ErrInvalidConfig, "invalid netip.Addr")
}

func startMTLSServer(t *testing.T, srvCfg *tls.Config) (string, func()) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", srvCfg)
	require.NoError(t, err, "tls.Listen")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				tlsConn, ok := c.(*tls.Conn)
				if !ok {
					return
				}
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				_, _ = io.WriteString(tlsConn, "ok")
			}(conn)
		}
	}()
	return ln.Addr().String(), func() {
		_ = ln.Close()
		<-done
	}
}

func dialMTLS(addr string, cfg *tls.Config) (tls.ConnectionState, error) {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, cfg)
	if err != nil {
		return tls.ConnectionState{}, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 8)
	n, err := conn.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return tls.ConnectionState{}, err
	}
	if string(buf[:n]) != "ok" {
		return tls.ConnectionState{}, errors.New("server closed connection without response")
	}
	return conn.ConnectionState(), nil
}

func TestMTLSHandshakePolicies(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err, "InitCA")
	otherCA, err := InitCA(WithCommonName("untrusted-ca"))
	require.NoError(t, err, "InitCA other")

	nodeCert, err := IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
	)
	require.NoError(t, err, "IssueNodeCert")
	validClient, err := IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert valid")
	wrongCNClient, err := IssueClientCert(ca, WithCommonName("not-waygated"))
	require.NoError(t, err, "IssueClientCert wrong CN")
	untrustedClient, err := IssueClientCert(otherCA)
	require.NoError(t, err, "IssueClientCert untrusted")

	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, "")
	require.NoError(t, err, "ServerTLSConfig")
	addr, stop := startMTLSServer(t, srvCfg)
	defer stop()

	// 1. Valid client accepted over IP SAN & TLS 1.3.
	t.Run("valid_client_ip_san", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		state, err := dialMTLS(addr, cliCfg)
		require.NoError(t, err, "valid mTLS handshake failed")
		assert.Equal(t, uint16(tls.VersionTLS13), state.Version)
	})

	// 2. Valid client accepted over DNS SAN.
	t.Run("valid_client_dns_san", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "relay-1.example.com")
		require.NoError(t, err, "ClientTLSConfig")
		_, err = dialMTLS(addr, cliCfg)
		require.NoError(t, err, "valid mTLS DNS SAN handshake failed")
	})

	// 3. Valid CA-signed client with wrong CN rejected.
	t.Run("wrong_cn_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, wrongCNClient.CertPEM, wrongCNClient.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		_, err = dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected handshake with wrong client CN to fail")
	})

	// 4. Client signed by untrusted CA (even with CN=waygated) rejected.
	t.Run("untrusted_ca_client_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, untrustedClient.CertPEM, untrustedClient.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		_, err = dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected handshake with untrusted client CA to fail")
	})

	// 5. Client without any client cert rejected.
	t.Run("missing_client_cert_rejected", func(t *testing.T) {
		caPool := x509.NewCertPool()
		caPool.AppendCertsFromPEM(ca.CertPEM)
		cliCfg := &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    caPool,
			ServerName: "127.0.0.1",
		}
		_, err := dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected handshake without client cert to fail")
	})

	// 6. Client attempting TLS 1.2 (below TLS 1.3) rejected.
	t.Run("tls12_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		cliCfg.MinVersion = tls.VersionTLS12
		cliCfg.MaxVersion = tls.VersionTLS12
		_, err = dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected TLS 1.2 handshake to be rejected")
	})

	// 7. Spoofed mismatched CN vs DNS SAN rejected.
	t.Run("mismatched_cn_san_rejected", func(t *testing.T) {
		spoofed := issueCustomClientCert(t, ca, "waygated", []string{"attacker.example.com"})
		cliCfg, err := ClientTLSConfig(ca.CertPEM, spoofed.CertPEM, spoofed.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		_, err = dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected mismatched CN/SAN cert to be rejected")
	})

	// 8. Client rejects server signed by wrong CA.
	t.Run("untrusted_server_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(otherCA.CertPEM, untrustedClient.CertPEM, untrustedClient.KeyPEM, "127.0.0.1")
		require.NoError(t, err, "ClientTLSConfig")
		_, err = dialMTLS(addr, cliCfg)
		require.Error(t, err, "expected client to reject server signed by untrusted CA")
	})
}

func issueCustomClientCert(t *testing.T, ca *CA, cn string, dnsSANs []string) *CertKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err, "generate key")
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: cn},
		DNSNames:              dnsSANs,
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, &priv.PublicKey, ca.Key)
	require.NoError(t, err, "create cert")
	keyPEM, err := marshalECDSAPrivateKeyPEM(priv)
	require.NoError(t, err, "marshal key")
	return &CertKey{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  keyPEM,
	}
}

func TestPersistencePermissionsAndSymlinkRejection(t *testing.T) {
	base := t.TempDir()
	pkiDir := filepath.Join(base, "pki")

	ca, err := InitCA()
	require.NoError(t, err, "InitCA")
	client, err := IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")
	node, err := IssueNodeCert(ca, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"exit-1.example.com"})
	require.NoError(t, err, "IssueNodeCert")

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	clientCertPath := filepath.Join(pkiDir, "waygated.crt")
	clientKeyPath := filepath.Join(pkiDir, "waygated.key")
	nodeCertPath := filepath.Join(pkiDir, "exit-1.crt")
	nodeKeyPath := filepath.Join(pkiDir, "exit-1.key")

	require.NoError(t, SaveCA(caCertPath, caKeyPath, ca), "SaveCA")
	require.NoError(t, SaveCertKey(clientCertPath, clientKeyPath, client), "SaveCertKey client")
	require.NoError(t, SaveCertKey(nodeCertPath, nodeKeyPath, node), "SaveCertKey node")

	// Verify 0700 directory and 0600 files.
	dirInfo, err := os.Stat(pkiDir)
	require.NoError(t, err, "stat dir")
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	for _, p := range []string{caCertPath, caKeyPath, clientCertPath, clientKeyPath, nodeCertPath, nodeKeyPath} {
		fi, err := os.Stat(p)
		require.NoErrorf(t, err, "stat %s", p)
		assert.Equalf(t, os.FileMode(0o600), fi.Mode().Perm(), "file %s", filepath.Base(p))
	}

	// Round-trip reload from disk and build TLS configs from files.
	reloadedCA, err := LoadCA(caCertPath, caKeyPath)
	require.NoError(t, err, "LoadCA")
	assert.Zero(t, reloadedCA.Cert.SerialNumber.Cmp(ca.Cert.SerialNumber), "reloaded CA serial mismatch")
	reloadedClient, err := LoadCertKey(clientCertPath, clientKeyPath)
	require.NoError(t, err, "LoadCertKey")
	assert.Zero(t, reloadedClient.Cert.SerialNumber.Cmp(client.Cert.SerialNumber), "reloaded client serial mismatch")

	srvCfg, err := ServerTLSConfigFromFiles(caCertPath, nodeCertPath, nodeKeyPath, DefaultClientCN)
	require.NoError(t, err, "ServerTLSConfigFromFiles")
	cliCfg, err := ClientTLSConfigFromFiles(caCertPath, clientCertPath, clientKeyPath, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfigFromFiles")
	addr, stop := startMTLSServer(t, srvCfg)
	defer stop()
	_, err = dialMTLS(addr, cliCfg)
	require.NoError(t, err, "mTLS from disk files failed")

	// Overly permissive private key modes (> 0600) must be rejected.
	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		require.NoErrorf(t, os.Chmod(nodeKeyPath, badMode), "chmod %04o", badMode)
		_, err = LoadKeyPEM(nodeKeyPath)
		require.ErrorIsf(t, err, ErrInsecurePermissions, "LoadKeyPEM mode %04o", badMode)
		_, err = ServerTLSConfigFromFiles(caCertPath, nodeCertPath, nodeKeyPath, DefaultClientCN)
		require.ErrorIsf(t, err, ErrInsecurePermissions, "ServerTLSConfigFromFiles mode %04o", badMode)
	}
	_ = os.Chmod(nodeKeyPath, 0o600)

	// Symlink target rejected on load and write.
	linkKey := filepath.Join(base, "link.key")
	require.NoError(t, os.Symlink(nodeKeyPath, linkKey), "symlink key")
	_, err = LoadKeyPEM(linkKey)
	require.ErrorIs(t, err, ErrSymlink, "LoadKeyPEM symlink")
	require.ErrorIs(t, WriteSecretFile(linkKey, []byte("test")), ErrSymlink, "WriteSecretFile symlink")

	// Dangling symlink rejected on write.
	dangling := filepath.Join(base, "dangling.key")
	require.NoError(t, os.Symlink(filepath.Join(base, "nowhere.key"), dangling), "symlink dangling")
	require.ErrorIs(t, WriteSecretFile(dangling, []byte("test")), ErrSymlink, "WriteSecretFile dangling symlink")

	// Symlink parent directory rejected on load and write.
	linkDir := filepath.Join(base, "linkdir")
	require.NoError(t, os.Symlink(pkiDir, linkDir), "symlink dir")
	_, err = LoadCertPEM(filepath.Join(linkDir, "ca.crt"))
	require.ErrorIs(t, err, ErrSymlink, "LoadCertPEM symlink parent")
	require.ErrorIs(t, WriteSecretFile(filepath.Join(linkDir, "new.key"), []byte("test")), ErrSymlink, "WriteSecretFile symlink parent")

	// Pre-existing leaf secret directories looser than 0700 must be rejected.
	for _, badDirMode := range []os.FileMode{0o750, 0o755} {
		looseDir := filepath.Join(base, "loose-pki-"+badDirMode.String())
		require.NoError(t, os.Mkdir(looseDir, 0o700), "mkdir loose pki")
		require.NoErrorf(t, os.Chmod(looseDir, badDirMode), "chmod loose pki %04o", badDirMode)
		require.ErrorIsf(t, EnsureDir(looseDir), ErrInsecurePermissions, "EnsureDir(%04o)", badDirMode)
		require.ErrorIsf(t, WriteSecretFile(filepath.Join(looseDir, "secret.pem"), []byte("x")), ErrInsecurePermissions, "WriteSecretFile(%04o dir)", badDirMode)
		require.ErrorIsf(t, SaveCA(filepath.Join(looseDir, "ca.crt"), filepath.Join(looseDir, "ca.key"), ca), ErrInsecurePermissions, "SaveCA(%04o dir)", badDirMode)
		require.ErrorIsf(t, SaveCertKey(filepath.Join(looseDir, "node.crt"), filepath.Join(looseDir, "node.key"), node), ErrInsecurePermissions, "SaveCertKey(%04o dir)", badDirMode)
	}
}

func TestNegativeCAAndTLSConfigInputs(t *testing.T) {
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	expiredCA, err := InitCA(WithClock(func() time.Time { return past }), WithValidity(time.Hour))
	require.NoError(t, err, "InitCA expired")
	_, err = IssueClientCert(expiredCA)
	require.ErrorIs(t, err, ErrInvalidConfig, "expired CA IssueClientCert")
	_, err = IssueNodeCert(expiredCA, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.ErrorIs(t, err, ErrInvalidConfig, "expired CA IssueNodeCert")

	ca, err := InitCA()
	require.NoError(t, err, "InitCA")
	client, err := IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")
	node, err := IssueNodeCert(ca, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err, "IssueNodeCert")

	// Non-CA certificate passed as CA bundle must fail closed.
	_, err = ServerTLSConfig(client.CertPEM, node.CertPEM, node.KeyPEM, DefaultClientCN)
	require.ErrorIs(t, err, ErrInvalidConfig, "non-CA in ServerTLSConfig")
	_, err = ClientTLSConfig(node.CertPEM, client.CertPEM, client.KeyPEM, "127.0.0.1")
	require.ErrorIs(t, err, ErrInvalidConfig, "non-CA in ClientTLSConfig")
	// Mismatched cert and key must fail.
	_, err = ServerTLSConfig(ca.CertPEM, node.CertPEM, client.KeyPEM, DefaultClientCN)
	require.ErrorIs(t, err, ErrInvalidPEM, "mismatched key pair")
	// Malformed PEM must fail.
	_, err = ClientTLSConfig([]byte("not-a-pem"), client.CertPEM, client.KeyPEM, "127.0.0.1")
	require.ErrorIs(t, err, ErrInvalidPEM, "malformed CA PEM")
}

func TestParseClientCertificateAndClientTLSConfigFromParsed(t *testing.T) {
	ca, err := InitCA()
	require.NoError(t, err, "InitCA")
	nodeCert, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	require.NoError(t, err, "IssueNodeCert")
	clientCert, err := IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")

	// Keep a local copy of key PEM to verify ParseClientCertificate does not mutate
	// caller memory and that cached parsed creds work even after caller zeroes raw PEM.
	origKey := append([]byte(nil), clientCert.KeyPEM...)
	keyBuf := append([]byte(nil), clientCert.KeyPEM...)

	caPool, parsedCert, err := ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, keyBuf)
	require.NoError(t, err, "ParseClientCertificate")
	assert.Equal(t, origKey, keyBuf, "ParseClientCertificate mutated caller keyPEM slice")
	require.NotNil(t, parsedCert.Leaf)
	assert.Equal(t, DefaultClientCN, parsedCert.Leaf.Subject.CommonName)

	// Caller can now immediately wipe raw private key PEM bytes from heap.
	crypto.SecureZero(keyBuf)
	for i, b := range keyBuf {
		assert.Zerof(t, b, "keyBuf byte %d not zeroed", i)
	}

	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, DefaultClientCN)
	require.NoError(t, err, "ServerTLSConfig")
	assert.True(t, srvCfg.SessionTicketsDisabled, "ServerTLSConfig must disable TLS session tickets")
	addr, stop := startMTLSServer(t, srvCfg)
	defer stop()

	// Concurrent TLS 1.3 mTLS handshakes reusing the single parsed CA pool + cert
	// across distinct server names after raw PEM wipe must be completely race-free.
	var wg sync.WaitGroup
	serverNames := []string{"127.0.0.1", "exit-1.example.com"}
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sni := serverNames[idx%len(serverNames)]
			cfg := ClientTLSConfigFromParsed(caPool, parsedCert, sni)
			if !assert.Equalf(t, uint16(tls.VersionTLS13), cfg.MinVersion, "MinVersion for %s", sni) ||
				!assert.Falsef(t, cfg.InsecureSkipVerify, "InsecureSkipVerify for %s", sni) ||
				!assert.Equalf(t, sni, cfg.ServerName, "ServerName for %s", sni) {
				return
			}
			state, err := dialMTLS(addr, cfg)
			if !assert.NoErrorf(t, err, "dialMTLS(%s)", sni) {
				return
			}
			assert.Equal(t, uint16(tls.VersionTLS13), state.Version)
		}(i)
	}
	wg.Wait()

	// Negative validation on ParseClientCertificate.
	_, _, err = ParseClientCertificate(nodeCert.CertPEM, clientCert.CertPEM, clientCert.KeyPEM)
	require.ErrorIs(t, err, ErrInvalidConfig, "non-CA bundle")
	_, _, err = ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, nodeCert.KeyPEM)
	require.ErrorIs(t, err, ErrInvalidPEM, "mismatched key pair")
	_, _, err = ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, nil)
	require.ErrorIs(t, err, ErrInvalidPEM, "empty key PEM")
}
