package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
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
)

func TestCertExpiryAndInspect(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	ca, err := InitCA(
		WithClock(func() time.Time { return baseTime }),
		WithValidity(365*24*time.Hour),
	)
	require.NoError(t, err, "InitCA")
	node, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("198.51.100.10"), netip.MustParseAddr("fd00:db8::10")},
		[]string{"exit-1.example.com"},
		WithClock(func() time.Time { return baseTime }),
		WithValidity(90*24*time.Hour),
	)
	require.NoError(t, err, "IssueNodeCert")

	// Valid certificate: 90 days remaining at issuance, 45 days remaining halfway through.
	days, err := CertExpiryDays(node.CertPEM, baseTime)
	require.NoError(t, err, "CertExpiryDays valid")
	assert.InDelta(t, 90.0, days, 1e-6)

	halfway := baseTime.Add(45 * 24 * time.Hour)
	info, err := InspectCertPEM(node.CertPEM, halfway)
	require.NoError(t, err, "InspectCertPEM")
	assert.Equal(t, "exit-1", info.SubjectCN)
	wantSerial := fmt.Sprintf("%x", node.Cert.SerialNumber)
	assert.Equal(t, wantSerial, info.SerialHex)
	assert.False(t, info.IsCA, "node cert IsCA")
	assert.True(t, info.NotBefore.Equal(node.Cert.NotBefore.UTC()))
	assert.True(t, info.NotAfter.Equal(node.Cert.NotAfter.UTC()))
	assert.InDelta(t, 45.0, info.DaysRemaining, 1e-6)
	assert.Equal(t, []string{"exit-1.example.com"}, info.DNSNames)
	assert.Contains(t, info.IPAddresses, "198.51.100.10")
	assert.Contains(t, info.IPAddresses, "fd00:db8::10")

	// Expired certificate yields negative remaining days.
	expiredAt := baseTime.Add(100 * 24 * time.Hour)
	expiredDays, err := CertExpiryDays(node.CertPEM, expiredAt)
	require.NoError(t, err, "CertExpiryDays expired")
	assert.InDelta(t, -10.0, expiredDays, 1e-6)

	// Zero time falls back to time.Now().UTC().
	freshCA, err := InitCA(WithValidity(30 * 24 * time.Hour))
	require.NoError(t, err, "InitCA fresh")
	liveDays, err := CertExpiryDays(freshCA.CertPEM, time.Time{})
	require.NoError(t, err, "CertExpiryDays live")
	assert.Greater(t, liveDays, 29.0)
	assert.LessOrEqual(t, liveDays, 30.1)

	// InspectCertFile on disk (normal file + symlink rejection).
	pkiDir := filepath.Join(t.TempDir(), "pki")
	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	require.NoError(t, SaveCA(caCertPath, caKeyPath, ca), "SaveCA")
	caInfo, err := InspectCertFile(caCertPath, baseTime)
	require.NoError(t, err, "InspectCertFile")
	assert.True(t, caInfo.IsCA)
	assert.Equal(t, DefaultCACommonName, caInfo.SubjectCN)
	assert.InDelta(t, 365.0, caInfo.DaysRemaining, 1e-6)

	symPath := filepath.Join(t.TempDir(), "ca-link.crt")
	require.NoError(t, os.Symlink(caCertPath, symPath), "symlink")
	_, err = InspectCertFile(symPath, baseTime)
	require.ErrorIs(t, err, ErrSymlink, "InspectCertFile symlink")

	// Malformed PEM fails closed.
	_, err = CertExpiryDays([]byte("not-a-cert"), baseTime)
	require.ErrorIs(t, err, ErrInvalidPEM, "CertExpiryDays malformed")
	_, err = InspectCertPEM([]byte("not-a-cert"), baseTime)
	require.ErrorIs(t, err, ErrInvalidPEM, "InspectCertPEM malformed")
}

func TestServerTLSReloaderLiveHotReloadAndRollbackSafety(t *testing.T) {
	pkiDir := filepath.Join(t.TempDir(), "pki")
	now := time.Now().UTC()

	ca1, err := InitCA(
		WithCommonName("waygate-ca-1"),
		WithClock(func() time.Time { return now }),
		WithValidity(365*24*time.Hour),
	)
	require.NoError(t, err, "InitCA ca1")
	node1, err := IssueNodeCert(
		ca1,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(60*24*time.Hour),
	)
	require.NoError(t, err, "IssueNodeCert node1")
	client1, err := IssueClientCert(ca1)
	require.NoError(t, err, "IssueClientCert client1")

	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "server.crt")
	keyPath := filepath.Join(pkiDir, "server.key")
	require.NoError(t, WriteSecretFile(caPath, ca1.CertPEM), "write ca1")
	require.NoError(t, SaveCertKey(certPath, keyPath, node1), "save node1")

	reloader, err := NewServerTLSReloader(caPath, certPath, keyPath, DefaultClientCN)
	require.NoError(t, err, "NewServerTLSReloader")

	// MinExpiryDays returns minimum across leaf (60d) and CA (365d).
	assert.InDelta(t, 60.0, reloader.MinExpiryDays(now), 1e-4)

	addr, stop := startMTLSServer(t, reloader.TLSConfig())
	defer stop()

	cliCfg1, err := ClientTLSConfig(ca1.CertPEM, client1.CertPEM, client1.KeyPEM, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig 1")

	// Initial handshake presents node1 cert.
	st1, err := dialMTLS(addr, cliCfg1)
	require.NoError(t, err, "dial initial")
	require.NotEmpty(t, st1.PeerCertificates)
	assert.Zero(t, st1.PeerCertificates[0].SerialNumber.Cmp(node1.Cert.SerialNumber), "initial peer cert serial mismatch")

	// Rotate server leaf cert on disk (longer validity: 180d) and hot-reload without restarting listener.
	node2, err := IssueNodeCert(
		ca1,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(180*24*time.Hour),
	)
	require.NoError(t, err, "IssueNodeCert node2")
	require.NoError(t, SaveCertKey(certPath, keyPath, node2), "save node2")
	require.NoError(t, reloader.Reload(), "Reload node2")
	assert.InDelta(t, 180.0, reloader.MinExpiryDays(now), 1e-4)

	st2, err := dialMTLS(addr, cliCfg1)
	require.NoError(t, err, "dial after node2 reload")
	require.NotEmpty(t, st2.PeerCertificates)
	assert.Zero(t, st2.PeerCertificates[0].SerialNumber.Cmp(node2.Cert.SerialNumber), "expected rotated node2 cert serial")

	// Invalid reload (corrupt cert, insecure permissions, non-P256 key) must fail AND preserve active node2 cert.
	require.NoError(t, WriteSecretFile(certPath, []byte("corrupt-pem")), "write corrupt cert")
	require.Error(t, reloader.Reload(), "expected Reload with corrupt cert to fail")
	stAfterBadCert, err := dialMTLS(addr, cliCfg1)
	require.NoError(t, err, "listener broken after failed corrupt-cert reload")
	require.NotEmpty(t, stAfterBadCert.PeerCertificates)
	assert.Zero(t, stAfterBadCert.PeerCertificates[0].SerialNumber.Cmp(node2.Cert.SerialNumber), "active cert changed despite failed reload")

	// Restore valid cert but loosen key permissions > 0600 -> must fail and preserve active snapshot.
	require.NoError(t, SaveCertKey(certPath, keyPath, node2), "restore node2")
	require.NoError(t, os.Chmod(keyPath, 0o644), "chmod 0644")
	require.ErrorIs(t, reloader.Reload(), ErrInsecurePermissions, "reload with insecure key mode")
	_, err = dialMTLS(addr, cliCfg1)
	require.NoError(t, err, "listener broken after insecure-perm reload failure")
	_ = os.Chmod(keyPath, 0o600)

	// Non-P256 ECDSA key (P-384) must be rejected on reload and preserve active snapshot.
	p384Cert, p384Key := generateP384LeafCert(t, ca1)
	require.NoError(t, WriteSecretFile(certPath, p384Cert), "write p384 cert")
	require.NoError(t, WriteSecretFile(keyPath, p384Key), "write p384 key")
	require.ErrorIs(t, reloader.Reload(), ErrInvalidPEM, "P-384 key reload")
	_, err = dialMTLS(addr, cliCfg1)
	require.NoError(t, err, "listener broken after P-384 reload failure")

	// Full CA + server cert rotation on the SAME live listener: CA2 expires in 45d (shorter than leaf 30d vs 45d).
	ca2, err := InitCA(
		WithCommonName("waygate-ca-2"),
		WithClock(func() time.Time { return now }),
		WithValidity(45*24*time.Hour),
	)
	require.NoError(t, err, "InitCA ca2")
	node3, err := IssueNodeCert(
		ca2,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		WithClock(func() time.Time { return now }),
		WithValidity(90*24*time.Hour), // capped to CA2's 45d
	)
	require.NoError(t, err, "IssueNodeCert node3")
	client2, err := IssueClientCert(ca2)
	require.NoError(t, err, "IssueClientCert client2")
	require.NoError(t, WriteSecretFile(caPath, ca2.CertPEM), "write ca2")
	require.NoError(t, SaveCertKey(certPath, keyPath, node3), "save node3")
	require.NoError(t, reloader.Reload(), "Reload ca2+node3")
	assert.InDelta(t, 45.0, reloader.MinExpiryDays(now), 1e-4)

	// Old CA1 client must now be rejected; new CA2 client succeeds!
	_, err = dialMTLS(addr, cliCfg1)
	require.Error(t, err, "expected old CA1 client to be rejected after CA hot-reload")
	cliCfg2, err := ClientTLSConfig(ca2.CertPEM, client2.CertPEM, client2.KeyPEM, "127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig 2")
	st3, err := dialMTLS(addr, cliCfg2)
	require.NoError(t, err, "dial with new CA2 client failed")
	require.NotEmpty(t, st3.PeerCertificates)
	assert.Zero(t, st3.PeerCertificates[0].SerialNumber.Cmp(node3.Cert.SerialNumber), "peer cert serial mismatch after CA2 hot-reload")

	// Concurrent handshakes and reloads must be race-free.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				_, derr := dialMTLS(addr, cliCfg2)
				if !assert.NoError(t, derr, "concurrent dial during reload") {
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 5 {
			if !assert.NoError(t, reloader.Reload(), "concurrent reload") {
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
	require.NoError(t, err, "InitCA")
	nodeCert, err := IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	require.NoError(t, err, "IssueNodeCert")
	client1, err := IssueClientCert(
		ca,
		WithClock(func() time.Time { return now }),
		WithValidity(30*24*time.Hour),
	)
	require.NoError(t, err, "IssueClientCert 1")
	client2, err := IssueClientCert(
		ca,
		WithClock(func() time.Time { return now }),
		WithValidity(120*24*time.Hour),
	)
	require.NoError(t, err, "IssueClientCert 2")

	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "client.crt")
	keyPath := filepath.Join(pkiDir, "client.key")
	require.NoError(t, WriteSecretFile(caPath, ca.CertPEM), "write ca")
	require.NoError(t, SaveCertKey(certPath, keyPath, client1), "save client1")

	reloader, err := NewClientTLSReloader(caPath, certPath, keyPath)
	require.NoError(t, err, "NewClientTLSReloader")
	assert.Equal(t, uint64(1), reloader.Generation())
	assert.InDelta(t, 30.0, reloader.MinExpiryDays(now), 1e-4)

	// Start a server that echoes the authenticated client's serial hex back over TLS.
	srvCfg, err := ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, DefaultClientCN)
	require.NoError(t, err, "ServerTLSConfig")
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
				tc, ok := c.(*tls.Conn)
				if !ok {
					return
				}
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
		require.NoError(t, err, "tls.Dial")
		defer func() { _ = conn.Close() }()
		b, err := io.ReadAll(conn)
		require.NoError(t, err, "read serial")
		return string(b)
	}

	tlsCfg1, gen1, err := reloader.ClientTLSConfig("127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig 1")
	assert.Equal(t, uint64(1), gen1)
	assert.Equal(t, fmt.Sprintf("%x", client1.Cert.SerialNumber), readClientSerial(tlsCfg1))

	// Swap client cert on disk and reload -> generation advances to 2 and new cert is presented.
	require.NoError(t, SaveCertKey(certPath, keyPath, client2), "save client2")
	require.NoError(t, reloader.Reload(), "Reload client2")
	assert.Equal(t, uint64(2), reloader.Generation())
	assert.InDelta(t, 120.0, reloader.MinExpiryDays(now), 1e-4)

	tlsCfg2, gen2, err := reloader.ClientTLSConfig("127.0.0.1")
	require.NoError(t, err, "ClientTLSConfig 2")
	assert.Equal(t, uint64(2), gen2)
	assert.Equal(t, fmt.Sprintf("%x", client2.Cert.SerialNumber), readClientSerial(tlsCfg2))

	// Failed reload preserves generation 2 and working client2 credentials.
	require.NoError(t, WriteSecretFile(keyPath, []byte("not-a-key")), "write bad key")
	require.Error(t, reloader.Reload(), "expected invalid client key reload to fail")
	assert.Equal(t, uint64(2), reloader.Generation())
	tlsCfgStill2, genStill2, err := reloader.ClientTLSConfig("127.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, uint64(2), genStill2)
	assert.Equal(t, fmt.Sprintf("%x", client2.Cert.SerialNumber), readClientSerial(tlsCfgStill2))

	// Invalid serverName fails closed.
	_, _, err = reloader.ClientTLSConfig("bad host\n")
	require.ErrorIs(t, err, ErrInvalidConfig, "bad serverName")
}

func generateP384LeafCert(t *testing.T, ca *CA) ([]byte, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err, "generate P-384 key")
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
	require.NoError(t, err, "create P-384 cert")
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	require.NoError(t, err, "marshal P-384 key")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func TestInspectNodeCertFileAndClassifyCertInfo(t *testing.T) {
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	ca, err := InitCA(
		WithClock(func() time.Time { return baseTime }),
		WithValidity(365*24*time.Hour),
	)
	require.NoError(t, err)

	nodeCert, err := IssueNodeCert(
		ca,
		"edge-node-1",
		[]netip.Addr{netip.MustParseAddr("198.51.100.10")},
		[]string{"edge1.example.com"},
		WithClock(func() time.Time { return baseTime }),
		WithValidity(60*24*time.Hour),
	)
	require.NoError(t, err)

	pkiDir := filepath.Join(t.TempDir(), "pki")
	certPath := filepath.Join(pkiDir, "nodes", "edge-node-1.crt")
	keyPath := filepath.Join(pkiDir, "nodes", "edge-node-1.key")
	require.NoError(t, SaveCertKey(certPath, keyPath, nodeCert))

	// Valid (> 30 days remaining).
	validStatus := InspectNodeCertFile(pkiDir, "edge-node-1", baseTime.Add(10*24*time.Hour))
	assert.Equal(t, CertStatusValid, validStatus.Status)
	assert.Equal(t, "edge-node-1", validStatus.SubjectCN)
	assert.Equal(t, fmt.Sprintf("%x", nodeCert.Cert.SerialNumber), validStatus.Serial)
	require.NotNil(t, validStatus.NotBefore)
	require.NotNil(t, validStatus.NotAfter)
	require.NotNil(t, validStatus.DaysLeft)
	assert.InDelta(t, 50.0, *validStatus.DaysLeft, 1e-6)

	// Expiring soon (<= 30 days remaining, including exact 30.0d boundary).
	boundaryStatus := InspectNodeCertFile(pkiDir, "edge-node-1", baseTime.Add(30*24*time.Hour))
	assert.Equal(t, CertStatusExpiringSoon, boundaryStatus.Status)
	require.NotNil(t, boundaryStatus.DaysLeft)
	assert.InDelta(t, 30.0, *boundaryStatus.DaysLeft, 1e-6)

	soonStatus := InspectNodeCertFile(pkiDir, "edge-node-1", baseTime.Add(45*24*time.Hour))
	assert.Equal(t, CertStatusExpiringSoon, soonStatus.Status)
	require.NotNil(t, soonStatus.DaysLeft)
	assert.InDelta(t, 15.0, *soonStatus.DaysLeft, 1e-6)

	// Expired (<= 0 days remaining).
	exactExpired := InspectNodeCertFile(pkiDir, "edge-node-1", baseTime.Add(60*24*time.Hour))
	assert.Equal(t, CertStatusExpired, exactExpired.Status)
	pastExpired := InspectNodeCertFile(pkiDir, "edge-node-1", baseTime.Add(70*24*time.Hour))
	assert.Equal(t, CertStatusExpired, pastExpired.Status)
	require.NotNil(t, pastExpired.DaysLeft)
	assert.InDelta(t, -10.0, *pastExpired.DaysLeft, 1e-6)

	// Unavailable: nil CertInfo, empty pkiDir, missing file, unsafe names / traversal, malformed PEM, symlink.
	assert.Equal(t, CertStatusUnavailable, ClassifyCertInfo(nil, baseTime, DefaultCertExpiringSoonDays).Status)
	assert.Equal(t, CertStatusUnavailable, InspectNodeCertFile("", "edge-node-1", baseTime).Status)
	assert.Equal(t, CertStatusUnavailable, InspectNodeCertFile(pkiDir, "missing-node", baseTime).Status)
	for _, badName := range []string{"", ".", "..", "../evil", "a/b", `a\b`, "bad\x00name", "bad\nname"} {
		assert.Equal(t, CertStatusUnavailable, InspectNodeCertFile(pkiDir, badName, baseTime).Status, "badName=%q", badName)
	}

	malformedPath := filepath.Join(pkiDir, "nodes", "broken-node.crt")
	require.NoError(t, os.WriteFile(malformedPath, []byte("not-a-pem"), 0o600))
	assert.Equal(t, CertStatusUnavailable, InspectNodeCertFile(pkiDir, "broken-node", baseTime).Status)

	symPath := filepath.Join(pkiDir, "nodes", "symlink-node.crt")
	require.NoError(t, os.Symlink(certPath, symPath))
	assert.Equal(t, CertStatusUnavailable, InspectNodeCertFile(pkiDir, "symlink-node", baseTime).Status)
}
