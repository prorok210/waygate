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
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestCertExpiryAndInspect(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	ca, err := InitCA(
		WithClock(func() time.Time { return baseTime }),
		WithValidity(365*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	node, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("198.51.100.10"), netip.MustParseAddr("fd00:db8::10")},
		[]string{"exit-1.example.com"},
		WithClock(func() time.Time { return baseTime }),
		WithValidity(90*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}

	// Valid certificate: 90 days remaining at issuance, 45 days remaining halfway through.
	days, err := CertExpiryDays(node.CertPEM, baseTime)
	if err != nil {
		t.Fatalf("CertExpiryDays valid: %v", err)
	}
	if math.Abs(days-90.0) > 1e-6 {
		t.Fatalf("CertExpiryDays at baseTime = %f, want 90.0", days)
	}

	halfway := baseTime.Add(45 * 24 * time.Hour)
	info, err := InspectCertPEM(node.CertPEM, halfway)
	if err != nil {
		t.Fatalf("InspectCertPEM: %v", err)
	}
	if info.SubjectCN != "exit-1" {
		t.Fatalf("SubjectCN = %q, want exit-1", info.SubjectCN)
	}
	wantSerial := fmt.Sprintf("%x", node.Cert.SerialNumber)
	if info.SerialHex != wantSerial {
		t.Fatalf("SerialHex = %q, want %q", info.SerialHex, wantSerial)
	}
	if info.IsCA {
		t.Fatalf("node cert IsCA = true, want false")
	}
	if !info.NotBefore.Equal(node.Cert.NotBefore.UTC()) || !info.NotAfter.Equal(node.Cert.NotAfter.UTC()) {
		t.Fatalf("validity timestamps mismatch: got [%v, %v]", info.NotBefore, info.NotAfter)
	}
	if math.Abs(info.DaysRemaining-45.0) > 1e-6 {
		t.Fatalf("DaysRemaining = %f, want 45.0", info.DaysRemaining)
	}
	if !slices.Equal(info.DNSNames, []string{"exit-1.example.com"}) {
		t.Fatalf("DNSNames = %v, want [exit-1.example.com]", info.DNSNames)
	}
	if !slices.Contains(info.IPAddresses, "198.51.100.10") || !slices.Contains(info.IPAddresses, "fd00:db8::10") {
		t.Fatalf("IPAddresses = %v, missing expected SANs", info.IPAddresses)
	}

	// Expired certificate yields negative remaining days.
	expiredAt := baseTime.Add(100 * 24 * time.Hour)
	expiredDays, err := CertExpiryDays(node.CertPEM, expiredAt)
	if err != nil {
		t.Fatalf("CertExpiryDays expired: %v", err)
	}
	if math.Abs(expiredDays-(-10.0)) > 1e-6 {
		t.Fatalf("CertExpiryDays expired = %f, want -10.0", expiredDays)
	}

	// Zero time falls back to time.Now().UTC().
	freshCA, err := InitCA(WithValidity(30 * 24 * time.Hour))
	if err != nil {
		t.Fatalf("InitCA fresh: %v", err)
	}
	liveDays, err := CertExpiryDays(freshCA.CertPEM, time.Time{})
	if err != nil {
		t.Fatalf("CertExpiryDays live: %v", err)
	}
	if liveDays <= 29.0 || liveDays > 30.1 {
		t.Fatalf("CertExpiryDays live = %f, want ~30", liveDays)
	}

	// InspectCertFile on disk (normal file + symlink rejection).
	pkiDir := filepath.Join(t.TempDir(), "pki")
	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	if err := SaveCA(caCertPath, caKeyPath, ca); err != nil {
		t.Fatalf("SaveCA: %v", err)
	}
	caInfo, err := InspectCertFile(caCertPath, baseTime)
	if err != nil {
		t.Fatalf("InspectCertFile: %v", err)
	}
	if !caInfo.IsCA || caInfo.SubjectCN != DefaultCACommonName || math.Abs(caInfo.DaysRemaining-365.0) > 1e-6 {
		t.Fatalf("unexpected CA CertInfo: %+v", caInfo)
	}

	symPath := filepath.Join(t.TempDir(), "ca-link.crt")
	if err := os.Symlink(caCertPath, symPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := InspectCertFile(symPath, baseTime); !errors.Is(err, ErrSymlink) {
		t.Fatalf("InspectCertFile symlink err = %v, want ErrSymlink", err)
	}

	// Malformed PEM fails closed.
	if _, err := CertExpiryDays([]byte("not-a-cert"), baseTime); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("CertExpiryDays malformed err = %v, want ErrInvalidPEM", err)
	}
	if _, err := InspectCertPEM([]byte("not-a-cert"), baseTime); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("InspectCertPEM malformed err = %v, want ErrInvalidPEM", err)
	}
}

func TestServerTLSReloaderLiveHotReloadAndRollbackSafety(t *testing.T) {
	pkiDir := filepath.Join(t.TempDir(), "pki")
	now := time.Now().UTC()

	ca1, err := InitCA(
		WithCommonName("waygate-ca-1"),
		WithClock(func() time.Time { return now }),
		WithValidity(365*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("InitCA ca1: %v", err)
	}
	node1, err := IssueNodeCert(
		ca1,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(60*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("IssueNodeCert node1: %v", err)
	}
	client1, err := IssueClientCert(ca1)
	if err != nil {
		t.Fatalf("IssueClientCert client1: %v", err)
	}

	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "server.crt")
	keyPath := filepath.Join(pkiDir, "server.key")
	if err := WriteSecretFile(caPath, ca1.CertPEM); err != nil {
		t.Fatalf("write ca1: %v", err)
	}
	if err := SaveCertKey(certPath, keyPath, node1); err != nil {
		t.Fatalf("save node1: %v", err)
	}

	reloader, err := NewServerTLSReloader(caPath, certPath, keyPath, DefaultClientCN)
	if err != nil {
		t.Fatalf("NewServerTLSReloader: %v", err)
	}

	// MinExpiryDays returns minimum across leaf (60d) and CA (365d).
	if got := reloader.MinExpiryDays(now); math.Abs(got-60.0) > 1e-4 {
		t.Fatalf("MinExpiryDays initial = %f, want 60.0", got)
	}

	addr, stop := startMTLSServer(t, reloader.TLSConfig())
	defer stop()

	cliCfg1, err := ClientTLSConfig(ca1.CertPEM, client1.CertPEM, client1.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig 1: %v", err)
	}

	// Initial handshake presents node1 cert.
	st1, err := dialMTLS(addr, cliCfg1)
	if err != nil {
		t.Fatalf("dial initial: %v", err)
	}
	if len(st1.PeerCertificates) == 0 || st1.PeerCertificates[0].SerialNumber.Cmp(node1.Cert.SerialNumber) != 0 {
		t.Fatalf("initial peer cert serial mismatch")
	}

	// Rotate server leaf cert on disk (longer validity: 180d) and hot-reload without restarting listener.
	node2, err := IssueNodeCert(
		ca1,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(180*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("IssueNodeCert node2: %v", err)
	}
	if err := SaveCertKey(certPath, keyPath, node2); err != nil {
		t.Fatalf("save node2: %v", err)
	}
	if err := reloader.Reload(); err != nil {
		t.Fatalf("Reload node2: %v", err)
	}
	if got := reloader.MinExpiryDays(now); math.Abs(got-180.0) > 1e-4 {
		t.Fatalf("MinExpiryDays after reload = %f, want 180.0", got)
	}

	st2, err := dialMTLS(addr, cliCfg1)
	if err != nil {
		t.Fatalf("dial after node2 reload: %v", err)
	}
	if len(st2.PeerCertificates) == 0 || st2.PeerCertificates[0].SerialNumber.Cmp(node2.Cert.SerialNumber) != 0 {
		t.Fatalf("expected rotated node2 cert serial %x, got %x", node2.Cert.SerialNumber, st2.PeerCertificates[0].SerialNumber)
	}

	// Invalid reload (corrupt cert, insecure permissions, non-P256 key) must fail AND preserve active node2 cert.
	if err := WriteSecretFile(certPath, []byte("corrupt-pem")); err != nil {
		t.Fatalf("write corrupt cert: %v", err)
	}
	if err := reloader.Reload(); err == nil {
		t.Fatal("expected Reload with corrupt cert to fail")
	}
	stAfterBadCert, err := dialMTLS(addr, cliCfg1)
	if err != nil {
		t.Fatalf("listener broken after failed corrupt-cert reload: %v", err)
	}
	if stAfterBadCert.PeerCertificates[0].SerialNumber.Cmp(node2.Cert.SerialNumber) != 0 {
		t.Fatal("active cert changed despite failed reload")
	}

	// Restore valid cert but loosen key permissions > 0600 -> must fail and preserve active snapshot.
	if err := SaveCertKey(certPath, keyPath, node2); err != nil {
		t.Fatalf("restore node2: %v", err)
	}
	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatalf("chmod 0644: %v", err)
	}
	if err := reloader.Reload(); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("expected ErrInsecurePermissions on reload, got %v", err)
	}
	if _, err := dialMTLS(addr, cliCfg1); err != nil {
		t.Fatalf("listener broken after insecure-perm reload failure: %v", err)
	}
	_ = os.Chmod(keyPath, 0o600)

	// Non-P256 ECDSA key (P-384) must be rejected on reload and preserve active snapshot.
	p384Cert, p384Key := generateP384LeafCert(t, ca1)
	if err := WriteSecretFile(certPath, p384Cert); err != nil {
		t.Fatalf("write p384 cert: %v", err)
	}
	if err := WriteSecretFile(keyPath, p384Key); err != nil {
		t.Fatalf("write p384 key: %v", err)
	}
	if err := reloader.Reload(); !errors.Is(err, ErrInvalidPEM) {
		t.Fatalf("expected ErrInvalidPEM for P-384 key, got %v", err)
	}
	if _, err := dialMTLS(addr, cliCfg1); err != nil {
		t.Fatalf("listener broken after P-384 reload failure: %v", err)
	}

	// Full CA + server cert rotation on the SAME live listener: CA2 expires in 45d (shorter than leaf 30d vs 45d).
	ca2, err := InitCA(
		WithCommonName("waygate-ca-2"),
		WithClock(func() time.Time { return now }),
		WithValidity(45*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("InitCA ca2: %v", err)
	}
	node3, err := IssueNodeCert(
		ca2,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(90*24*time.Hour), // capped to CA2's 45d
	)
	if err != nil {
		t.Fatalf("IssueNodeCert node3: %v", err)
	}
	client2, err := IssueClientCert(ca2)
	if err != nil {
		t.Fatalf("IssueClientCert client2: %v", err)
	}
	if err := WriteSecretFile(caPath, ca2.CertPEM); err != nil {
		t.Fatalf("write ca2: %v", err)
	}
	if err := SaveCertKey(certPath, keyPath, node3); err != nil {
		t.Fatalf("save node3: %v", err)
	}
	if err := reloader.Reload(); err != nil {
		t.Fatalf("Reload ca2+node3: %v", err)
	}
	if got := reloader.MinExpiryDays(now); math.Abs(got-45.0) > 1e-4 {
		t.Fatalf("MinExpiryDays ca2 = %f, want 45.0", got)
	}

	// Old CA1 client must now be rejected; new CA2 client succeeds!
	if _, err := dialMTLS(addr, cliCfg1); err == nil {
		t.Fatal("expected old CA1 client to be rejected after CA hot-reload")
	}
	cliCfg2, err := ClientTLSConfig(ca2.CertPEM, client2.CertPEM, client2.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig 2: %v", err)
	}
	st3, err := dialMTLS(addr, cliCfg2)
	if err != nil {
		t.Fatalf("dial with new CA2 client failed: %v", err)
	}
	if st3.PeerCertificates[0].SerialNumber.Cmp(node3.Cert.SerialNumber) != 0 {
		t.Fatal("peer cert serial mismatch after CA2 hot-reload")
	}

	// Concurrent handshakes and reloads must be race-free.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				if _, derr := dialMTLS(addr, cliCfg2); derr != nil {
					t.Errorf("concurrent dial during reload: %v", derr)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 5 {
			if rerr := reloader.Reload(); rerr != nil {
				t.Errorf("concurrent reload: %v", rerr)
				return
			}
		}
	}()
	wg.Wait()
}

func TestClientTLSReloaderGenerationAndCertSwap(t *testing.T) {
	pkiDir := filepath.Join(t.TempDir(), "pki")
	now := time.Now().UTC()

	ca, err := InitCA(
		WithClock(func() time.Time { return now }),
		WithValidity(365*24*time.Hour),
	)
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
	client1, err := IssueClientCert(
		ca,
		WithClock(func() time.Time { return now }),
		WithValidity(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("IssueClientCert 1: %v", err)
	}
	client2, err := IssueClientCert(
		ca,
		WithClock(func() time.Time { return now }),
		WithValidity(120*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("IssueClientCert 2: %v", err)
	}

	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "client.crt")
	keyPath := filepath.Join(pkiDir, "client.key")
	if err := WriteSecretFile(caPath, ca.CertPEM); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	if err := SaveCertKey(certPath, keyPath, client1); err != nil {
		t.Fatalf("save client1: %v", err)
	}

	reloader, err := NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		t.Fatalf("NewClientTLSReloader: %v", err)
	}
	if got := reloader.Generation(); got != 1 {
		t.Fatalf("initial Generation() = %d, want 1", got)
	}
	if got := reloader.MinExpiryDays(now); math.Abs(got-30.0) > 1e-4 {
		t.Fatalf("initial MinExpiryDays = %f, want 30.0", got)
	}

	// Start a server that echoes the authenticated client's serial hex back over TLS.
	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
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
				tc := c.(*tls.Conn)
				if err := tc.Handshake(); err != nil {
					return
				}
				cs := tc.ConnectionState()
				if len(cs.PeerCertificates) > 0 {
					_, _ = fmt.Fprintf(tc, "%x", cs.PeerCertificates[0].SerialNumber)
				}
			}(conn)
		}
	}()
	defer func() {
		_ = ln.Close()
		<-done
	}()

	readClientSerial := func(cfg *tls.Config) string {
		t.Helper()
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", ln.Addr().String(), cfg)
		if err != nil {
			t.Fatalf("tls.Dial: %v", err)
		}
		defer conn.Close()
		b, err := io.ReadAll(conn)
		if err != nil {
			t.Fatalf("read serial: %v", err)
		}
		return string(b)
	}

	tlsCfg1, gen1, err := reloader.ClientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig 1: %v", err)
	}
	if gen1 != 1 {
		t.Fatalf("gen1 = %d, want 1", gen1)
	}
	if got := readClientSerial(tlsCfg1); got != fmt.Sprintf("%x", client1.Cert.SerialNumber) {
		t.Fatalf("server saw client serial %q, want %x", got, client1.Cert.SerialNumber)
	}

	// Swap client cert on disk and reload -> generation advances to 2 and new cert is presented.
	if err := SaveCertKey(certPath, keyPath, client2); err != nil {
		t.Fatalf("save client2: %v", err)
	}
	if err := reloader.Reload(); err != nil {
		t.Fatalf("Reload client2: %v", err)
	}
	if got := reloader.Generation(); got != 2 {
		t.Fatalf("Generation after reload = %d, want 2", got)
	}
	if got := reloader.MinExpiryDays(now); math.Abs(got-120.0) > 1e-4 {
		t.Fatalf("MinExpiryDays after reload = %f, want 120.0", got)
	}

	tlsCfg2, gen2, err := reloader.ClientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig 2: %v", err)
	}
	if gen2 != 2 {
		t.Fatalf("gen2 = %d, want 2", gen2)
	}
	if got := readClientSerial(tlsCfg2); got != fmt.Sprintf("%x", client2.Cert.SerialNumber) {
		t.Fatalf("server saw client serial %q after reload, want %x", got, client2.Cert.SerialNumber)
	}

	// Failed reload preserves generation 2 and working client2 credentials.
	if err := WriteSecretFile(keyPath, []byte("not-a-key")); err != nil {
		t.Fatalf("write bad key: %v", err)
	}
	if err := reloader.Reload(); err == nil {
		t.Fatal("expected invalid client key reload to fail")
	}
	if got := reloader.Generation(); got != 2 {
		t.Fatalf("Generation changed after failed reload: got %d, want 2", got)
	}
	tlsCfgStill2, genStill2, err := reloader.ClientTLSConfig("127.0.0.1")
	if err != nil || genStill2 != 2 {
		t.Fatalf("ClientTLSConfig after failed reload = (%v, %d, %v)", tlsCfgStill2, genStill2, err)
	}
	if got := readClientSerial(tlsCfgStill2); got != fmt.Sprintf("%x", client2.Cert.SerialNumber) {
		t.Fatalf("client cert lost after failed reload: got %q", got)
	}

	// Invalid serverName fails closed.
	if _, _, err := reloader.ClientTLSConfig("bad host\n"); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for bad serverName, got %v", err)
	}
}

func generateP384LeafCert(t *testing.T, ca *CA) ([]byte, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-384 key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(999),
		Subject:               pkix.Name{CommonName: "p384-node"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, &priv.PublicKey, ca.Key)
	if err != nil {
		t.Fatalf("create P-384 cert: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal P-384 key: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}
