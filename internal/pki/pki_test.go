package pki

import (
	"bytes"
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
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
)

func TestInitCAAndIssueCerts(t *testing.T) {
	ca, err := InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	if !ca.Cert.IsCA || !ca.Cert.BasicConstraintsValid || !ca.Cert.MaxPathLenZero || ca.Cert.MaxPathLen != 0 {
		t.Fatalf("unexpected CA basic constraints: IsCA=%v MaxPathLen=%d MaxPathLenZero=%v",
			ca.Cert.IsCA, ca.Cert.MaxPathLen, ca.Cert.MaxPathLenZero)
	}
	if ca.Key.Curve != elliptic.P256() {
		t.Fatalf("CA key curve = %v, want P-256", ca.Key.Curve)
	}

	client, err := IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	if client.Cert.Subject.CommonName != DefaultClientCN {
		t.Fatalf("client CN = %q, want %q", client.Cert.Subject.CommonName, DefaultClientCN)
	}
	if !slices.Contains(client.Cert.DNSNames, DefaultClientCN) {
		t.Fatalf("client DNSNames = %v, expected %q", client.Cert.DNSNames, DefaultClientCN)
	}
	if client.Cert.IsCA {
		t.Fatalf("client cert must not be a CA")
	}
	if !slices.Contains(client.Cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth) {
		t.Fatalf("client cert missing ClientAuth EKU")
	}

	wgIP := netip.MustParseAddr("10.250.0.1")
	ulaIP := netip.MustParseAddr("fd00:db8::1")
	loopbackIP := netip.MustParseAddr("127.0.0.1")
	node, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{wgIP, ulaIP, loopbackIP, loopbackIP},
		[]string{"exit-1.example.com", "EXIT-1.EXAMPLE.COM"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	if node.Cert.Subject.CommonName != "exit-1" {
		t.Fatalf("node CN = %q, want exit-1", node.Cert.Subject.CommonName)
	}
	if node.Cert.IsCA {
		t.Fatalf("node cert must not be a CA")
	}
	if !slices.Contains(node.Cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
		t.Fatalf("node cert missing ServerAuth EKU")
	}
	if len(node.Cert.IPAddresses) != 3 {
		t.Fatalf("expected 3 deduplicated IP SANs, got %d (%v)", len(node.Cert.IPAddresses), node.Cert.IPAddresses)
	}
	if len(node.Cert.DNSNames) != 1 || node.Cert.DNSNames[0] != "exit-1.example.com" {
		t.Fatalf("unexpected DNS SANs: %v", node.Cert.DNSNames)
	}

	// Verify node cert against CA for both IP and DNS SANs.
	roots := x509.NewCertPool()
	roots.AddCert(ca.Cert)
	for _, host := range []string{"10.250.0.1", "fd00:db8::1", "127.0.0.1", "exit-1.example.com"} {
		if _, err := node.Cert.Verify(x509.VerifyOptions{
			Roots:     roots,
			DNSName:   host,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}); err != nil {
			t.Fatalf("node cert failed verify for %q: %v", host, err)
		}
	}

	// Missing SANs must fail closed.
	if _, err := IssueNodeCert(ca, "exit-1", nil, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig when no SANs provided, got %v", err)
	}
	if _, err := IssueNodeCert(ca, "", []netip.Addr{loopbackIP}, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for empty node name, got %v", err)
	}
	if _, err := IssueNodeCert(ca, "exit-1", []netip.Addr{{}}, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for invalid netip.Addr, got %v", err)
	}
}

func startMTLSServer(t *testing.T, srvCfg *tls.Config) (string, func()) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", srvCfg)
	if err != nil {
		t.Fatalf("tls.Listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				tlsConn := c.(*tls.Conn)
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
	defer conn.Close()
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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	otherCA, err := InitCA(WithCommonName("untrusted-ca"))
	if err != nil {
		t.Fatalf("InitCA other: %v", err)
	}

	nodeCert, err := IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	validClient, err := IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert valid: %v", err)
	}
	wrongCNClient, err := IssueClientCert(ca, WithCommonName("not-waygated"))
	if err != nil {
		t.Fatalf("IssueClientCert wrong CN: %v", err)
	}
	untrustedClient, err := IssueClientCert(otherCA)
	if err != nil {
		t.Fatalf("IssueClientCert untrusted: %v", err)
	}

	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, "")
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
	addr, stop := startMTLSServer(t, srvCfg)
	defer stop()

	// 1. Valid client accepted over IP SAN & TLS 1.3.
	t.Run("valid_client_ip_san", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		state, err := dialMTLS(addr, cliCfg)
		if err != nil {
			t.Fatalf("valid mTLS handshake failed: %v", err)
		}
		if state.Version != tls.VersionTLS13 {
			t.Fatalf("negotiated TLS version 0x%04x, want TLS 1.3", state.Version)
		}
	})

	// 2. Valid client accepted over DNS SAN.
	t.Run("valid_client_dns_san", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "relay-1.example.com")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		if _, err := dialMTLS(addr, cliCfg); err != nil {
			t.Fatalf("valid mTLS DNS SAN handshake failed: %v", err)
		}
	})

	// 3. Valid CA-signed client with wrong CN rejected.
	t.Run("wrong_cn_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, wrongCNClient.CertPEM, wrongCNClient.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected handshake with wrong client CN to fail")
		}
	})

	// 4. Client signed by untrusted CA (even with CN=waygated) rejected.
	t.Run("untrusted_ca_client_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, untrustedClient.CertPEM, untrustedClient.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected handshake with untrusted client CA to fail")
		}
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
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected handshake without client cert to fail")
		}
	})

	// 6. Client attempting TLS 1.2 (below TLS 1.3) rejected.
	t.Run("tls12_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(ca.CertPEM, validClient.CertPEM, validClient.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		cliCfg.MinVersion = tls.VersionTLS12
		cliCfg.MaxVersion = tls.VersionTLS12
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected TLS 1.2 handshake to be rejected")
		}
	})

	// 7. Spoofed mismatched CN vs DNS SAN rejected.
	t.Run("mismatched_cn_san_rejected", func(t *testing.T) {
		spoofed := issueCustomClientCert(t, ca, "waygated", []string{"attacker.example.com"})
		cliCfg, err := ClientTLSConfig(ca.CertPEM, spoofed.CertPEM, spoofed.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected mismatched CN/SAN cert to be rejected")
		}
	})

	// 8. Client rejects server signed by wrong CA.
	t.Run("untrusted_server_rejected", func(t *testing.T) {
		cliCfg, err := ClientTLSConfig(otherCA.CertPEM, untrustedClient.CertPEM, untrustedClient.KeyPEM, "127.0.0.1")
		if err != nil {
			t.Fatalf("ClientTLSConfig: %v", err)
		}
		if _, err := dialMTLS(addr, cliCfg); err == nil {
			t.Fatalf("expected client to reject server signed by untrusted CA")
		}
	})
}

func issueCustomClientCert(t *testing.T, ca *CA, cn string, dnsSANs []string) *CertKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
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
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	keyPEM, err := marshalECDSAPrivateKeyPEM(priv)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	return &CertKey{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  keyPEM,
	}
}

func TestPersistencePermissionsAndSymlinkRejection(t *testing.T) {
	base := t.TempDir()
	pkiDir := filepath.Join(base, "pki")

	ca, err := InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	client, err := IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	node, err := IssueNodeCert(ca, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"exit-1.example.com"})
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	clientCertPath := filepath.Join(pkiDir, "waygated.crt")
	clientKeyPath := filepath.Join(pkiDir, "waygated.key")
	nodeCertPath := filepath.Join(pkiDir, "exit-1.crt")
	nodeKeyPath := filepath.Join(pkiDir, "exit-1.key")

	if err := SaveCA(caCertPath, caKeyPath, ca); err != nil {
		t.Fatalf("SaveCA: %v", err)
	}
	if err := SaveCertKey(clientCertPath, clientKeyPath, client); err != nil {
		t.Fatalf("SaveCertKey client: %v", err)
	}
	if err := SaveCertKey(nodeCertPath, nodeKeyPath, node); err != nil {
		t.Fatalf("SaveCertKey node: %v", err)
	}

	// Verify 0700 directory and 0600 files.
	dirInfo, err := os.Stat(pkiDir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("pki dir mode = %04o, want 0700", dirInfo.Mode().Perm())
	}
	for _, p := range []string{caCertPath, caKeyPath, clientCertPath, clientKeyPath, nodeCertPath, nodeKeyPath} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("file %s mode = %04o, want 0600", filepath.Base(p), fi.Mode().Perm())
		}
	}

	// Round-trip reload from disk and build TLS configs from files.
	reloadedCA, err := LoadCA(caCertPath, caKeyPath)
	if err != nil {
		t.Fatalf("LoadCA: %v", err)
	}
	if reloadedCA.Cert.SerialNumber.Cmp(ca.Cert.SerialNumber) != 0 {
		t.Fatalf("reloaded CA serial mismatch")
	}
	reloadedClient, err := LoadCertKey(clientCertPath, clientKeyPath)
	if err != nil {
		t.Fatalf("LoadCertKey: %v", err)
	}
	if reloadedClient.Cert.SerialNumber.Cmp(client.Cert.SerialNumber) != 0 {
		t.Fatalf("reloaded client serial mismatch")
	}

	srvCfg, err := ServerTLSConfigFromFiles(caCertPath, nodeCertPath, nodeKeyPath, DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfigFromFiles: %v", err)
	}
	cliCfg, err := ClientTLSConfigFromFiles(caCertPath, clientCertPath, clientKeyPath, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfigFromFiles: %v", err)
	}
	addr, stop := startMTLSServer(t, srvCfg)
	defer stop()
	if _, err := dialMTLS(addr, cliCfg); err != nil {
		t.Fatalf("mTLS from disk files failed: %v", err)
	}

	// Overly permissive private key modes (> 0600) must be rejected.
	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		if err := os.Chmod(nodeKeyPath, badMode); err != nil {
			t.Fatalf("chmod %04o: %v", badMode, err)
		}
		if _, err := LoadKeyPEM(nodeKeyPath); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("LoadKeyPEM mode %04o: expected ErrInsecurePermissions, got %v", badMode, err)
		}
		if _, err := ServerTLSConfigFromFiles(caCertPath, nodeCertPath, nodeKeyPath, DefaultClientCN); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("ServerTLSConfigFromFiles mode %04o: expected ErrInsecurePermissions, got %v", badMode, err)
		}
	}
	_ = os.Chmod(nodeKeyPath, 0o600)

	// Symlink target rejected on load and write.
	linkKey := filepath.Join(base, "link.key")
	if err := os.Symlink(nodeKeyPath, linkKey); err != nil {
		t.Fatalf("symlink key: %v", err)
	}
	if _, err := LoadKeyPEM(linkKey); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadKeyPEM symlink: expected ErrSymlink, got %v", err)
	}
	if err := WriteSecretFile(linkKey, []byte("test")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("WriteSecretFile symlink: expected ErrSymlink, got %v", err)
	}

	// Dangling symlink rejected on write.
	dangling := filepath.Join(base, "dangling.key")
	if err := os.Symlink(filepath.Join(base, "nowhere.key"), dangling); err != nil {
		t.Fatalf("symlink dangling: %v", err)
	}
	if err := WriteSecretFile(dangling, []byte("test")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("WriteSecretFile dangling symlink: expected ErrSymlink, got %v", err)
	}

	// Symlink parent directory rejected on load and write.
	linkDir := filepath.Join(base, "linkdir")
	if err := os.Symlink(pkiDir, linkDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if _, err := LoadCertPEM(filepath.Join(linkDir, "ca.crt")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadCertPEM symlink parent: expected ErrSymlink, got %v", err)
	}
	if err := WriteSecretFile(filepath.Join(linkDir, "new.key"), []byte("test")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("WriteSecretFile symlink parent: expected ErrSymlink, got %v", err)
	}

	// Pre-existing leaf secret directories looser than 0700 must be rejected.
	for _, badDirMode := range []os.FileMode{0o750, 0o755} {
		looseDir := filepath.Join(base, "loose-pki-"+badDirMode.String())
		if err := os.Mkdir(looseDir, 0o700); err != nil {
			t.Fatalf("mkdir loose pki: %v", err)
		}
		if err := os.Chmod(looseDir, badDirMode); err != nil {
			t.Fatalf("chmod loose pki %04o: %v", badDirMode, err)
		}
		if err := EnsureDir(looseDir); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("EnsureDir(%04o) err = %v, want ErrInsecurePermissions", badDirMode, err)
		}
		if err := WriteSecretFile(filepath.Join(looseDir, "secret.pem"), []byte("x")); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("WriteSecretFile(%04o dir) err = %v, want ErrInsecurePermissions", badDirMode, err)
		}
		if err := SaveCA(filepath.Join(looseDir, "ca.crt"), filepath.Join(looseDir, "ca.key"), ca); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("SaveCA(%04o dir) err = %v, want ErrInsecurePermissions", badDirMode, err)
		}
		if err := SaveCertKey(filepath.Join(looseDir, "node.crt"), filepath.Join(looseDir, "node.key"), node); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("SaveCertKey(%04o dir) err = %v, want ErrInsecurePermissions", badDirMode, err)
		}
	}
}

func TestNegativeCAAndTLSConfigInputs(t *testing.T) {
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	expiredCA, err := InitCA(WithClock(func() time.Time { return past }), WithValidity(time.Hour))
	if err != nil {
		t.Fatalf("InitCA expired: %v", err)
	}
	if _, err := IssueClientCert(expiredCA); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expired CA IssueClientCert: expected ErrInvalidConfig, got %v", err)
	}
	if _, err := IssueNodeCert(expiredCA, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expired CA IssueNodeCert: expected ErrInvalidConfig, got %v", err)
	}

	ca, err := InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	client, err := IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	node, err := IssueNodeCert(ca, "exit-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}

	// Non-CA certificate passed as CA bundle must fail closed.
	if _, err := ServerTLSConfig(client.CertPEM, node.CertPEM, node.KeyPEM, DefaultClientCN); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("non-CA in ServerTLSConfig: expected ErrInvalidConfig, got %v", err)
	}
	if _, err := ClientTLSConfig(node.CertPEM, client.CertPEM, client.KeyPEM, "127.0.0.1"); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("non-CA in ClientTLSConfig: expected ErrInvalidConfig, got %v", err)
	}
	// Mismatched cert and key must fail.
	if _, err := ServerTLSConfig(ca.CertPEM, node.CertPEM, client.KeyPEM, DefaultClientCN); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("mismatched key pair: expected ErrInvalidPEM, got %v", err)
	}
	// Malformed PEM must fail.
	if _, err := ClientTLSConfig([]byte("not-a-pem"), client.CertPEM, client.KeyPEM, "127.0.0.1"); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("malformed CA PEM: expected ErrInvalidPEM, got %v", err)
	}
}

func TestParseClientCertificateAndClientTLSConfigFromParsed(t *testing.T) {
	ca, err := InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	nodeCert, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	clientCert, err := IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	// Keep a local copy of key PEM to verify ParseClientCertificate does not mutate
	// caller memory and that cached parsed creds work even after caller zeroes raw PEM.
	origKey := append([]byte(nil), clientCert.KeyPEM...)
	keyBuf := append([]byte(nil), clientCert.KeyPEM...)

	caPool, parsedCert, err := ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, keyBuf)
	if err != nil {
		t.Fatalf("ParseClientCertificate: %v", err)
	}
	if !bytes.Equal(keyBuf, origKey) {
		t.Fatal("ParseClientCertificate mutated caller keyPEM slice")
	}
	if parsedCert.Leaf == nil || parsedCert.Leaf.Subject.CommonName != DefaultClientCN {
		t.Fatalf("parsed leaf CN = %v, want %q", parsedCert.Leaf, DefaultClientCN)
	}

	// Caller can now immediately wipe raw private key PEM bytes from heap.
	crypto.SecureZero(keyBuf)
	for i, b := range keyBuf {
		if b != 0 {
			t.Fatalf("keyBuf byte %d not zeroed", i)
		}
	}

	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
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
			if cfg.MinVersion != tls.VersionTLS13 || cfg.InsecureSkipVerify || cfg.ServerName != sni {
				t.Errorf("unexpected TLS config for %s: min=0x%04x skip=%v sni=%q", sni, cfg.MinVersion, cfg.InsecureSkipVerify, cfg.ServerName)
				return
			}
			state, err := dialMTLS(addr, cfg)
			if err != nil {
				t.Errorf("dialMTLS(%s): %v", sni, err)
				return
			}
			if state.Version != tls.VersionTLS13 {
				t.Errorf("negotiated TLS version 0x%04x, want TLS 1.3", state.Version)
			}
		}(i)
	}
	wg.Wait()

	// Negative validation on ParseClientCertificate.
	if _, _, err := ParseClientCertificate(nodeCert.CertPEM, clientCert.CertPEM, clientCert.KeyPEM); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("non-CA bundle: expected ErrInvalidConfig, got %v", err)
	}
	if _, _, err := ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, nodeCert.KeyPEM); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("mismatched key pair: expected ErrInvalidPEM, got %v", err)
	}
	if _, _, err := ParseClientCertificate(ca.CertPEM, clientCert.CertPEM, nil); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("empty key PEM: expected ErrInvalidPEM, got %v", err)
	}
}
