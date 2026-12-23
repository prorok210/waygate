package tunnel

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func TestAutomaticMTLSCSRRenewalOverReverseTunnelAndRollback(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "pki")
	now := time.Now().UTC()

	ca, err := pki.InitCA(pki.WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	caPath := filepath.Join(dir, "ca.crt")
	require.NoError(t, pki.WriteSecretFile(caPath, ca.CertPEM))

	// Issue a server cert for the reverse-tunnel listener.
	srvCK, err := pki.IssueTunnelServerCert(
		ca,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"localhost"},
		pki.WithClock(func() time.Time { return now }),
	)
	require.NoError(t, err)

	// Issue an agent client cert expiring in 15 days (< 30d threshold).
	agentID := "agent-renew-test-01"
	oldCK, err := pki.IssueNodeClientCert(
		ca,
		agentID,
		pki.WithValidity(15*24*time.Hour),
		pki.WithClock(func() time.Time { return now }),
	)
	require.NoError(t, err)
	certPath := filepath.Join(dir, "node.crt")
	keyPath := filepath.Join(dir, "node.key")
	require.NoError(t, pki.WriteSecretFile(certPath, oldCK.CertPEM))
	require.NoError(t, pki.WriteSecretFile(keyPath, oldCK.KeyPEM))

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	require.NoError(t, err)

	var seenCSRCount atomic.Int32
	reg := NewRegistry(func() time.Time { return now }, nil)
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:0",
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCK.CertPEM,
		ServerKeyPEM:  srvCK.KeyPEM,
		Registry:      reg,
		ResolveNode: func(_ context.Context, identity string) (int64, error) {
			if identity == agentID {
				return 42, nil
			}
			return 0, errors.New("unknown")
		},
		CertRenewHandler: func(_ context.Context, nodeID int64, identity, peerSerial string, req CertRenewRequest) (*CertRenewResponse, int, string, error) {
			seenCSRCount.Add(1)
			assert.Equal(t, int64(42), nodeID)
			assert.Equal(t, agentID, identity)
			assert.NotEmpty(t, peerSerial)
			assert.NotContains(t, req.CSRPEM, "PRIVATE KEY")
			csrCN, perr := ParseAndVerifyCSRSubject([]byte(req.CSRPEM))
			if perr != nil {
				return nil, http.StatusBadRequest, "invalid_csr", perr
			}
			if csrCN != identity {
				return nil, http.StatusForbidden, "cn_mismatch", errors.New("CN mismatch")
			}
			certPEM, signed, serr := pki.SignNodeClientCSR(
				ca,
				[]byte(req.CSRPEM),
				identity,
				pki.WithValidity(DefaultRenewedCertValidity),
				pki.WithClock(func() time.Time { return now }),
			)
			if serr != nil {
				return nil, http.StatusInternalServerError, "sign_failed", serr
			}
			return &CertRenewResponse{
				NodeCertPEM: string(certPEM),
				SerialHex:   signed.SerialNumber.Text(16),
				NotAfter:    signed.NotAfter.UTC(),
			}, http.StatusOK, "", nil
		},
		Clock: func() time.Time { return now },
	})
	require.NoError(t, err)

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go func() { _ = srv.Serve(ctx2, ln2) }()

	ready := make(chan struct{}, 1)
	cli2, err := NewClient(ClientConfig{
		ServerAddr: "tls://" + ln2.Addr().String(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			cfg, _, cerr := reloader.ClientTLSConfig(serverName)
			return cfg, cerr
		},
		OnConnected: func(_ string) {
			select {
			case ready <- struct{}{}:
			default:
			}
		},
	})
	require.NoError(t, err)
	go func() {
		_ = cli2.Run(ctx2, func(sctx context.Context, _ net.Listener) error {
			<-sctx.Done()
			return nil
		})
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("reverse tunnel did not connect in time")
	}

	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(42)
		return ok
	}, 5*time.Second, 20*time.Millisecond)

	// 1. Verify failure rolls back atomically to the exact previous cert and key.
	_, err = MaybeRenewAgentCert(ctx2, AgentCertRenewConfig{
		CertPath:  certPath,
		KeyPath:   keyPath,
		Reloader:  reloader,
		Renew:     cli2.RenewClientCert,
		Verify:    func(context.Context) error { return errors.New("verify boom") },
		Threshold: DefaultCertRenewThreshold,
		Now:       func() time.Time { return now },
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "verify boom")
	gotCertAfterRollback, err := os.ReadFile(certPath)
	require.NoError(t, err)
	gotKeyAfterRollback, err := os.ReadFile(keyPath)
	require.NoError(t, err)
	assert.Equal(t, oldCK.CertPEM, gotCertAfterRollback)
	assert.Equal(t, oldCK.KeyPEM, gotKeyAfterRollback)

	// 2. CN mismatch CSR is rejected cleanly over the reverse tunnel.
	badCSR, _, err := pki.GenerateCSR("agent-spoofed")
	require.NoError(t, err)
	_, err = cli2.RenewClientCert(ctx2, badCSR)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 403")

	// 3. Normal renewal succeeds with real live mTLS VerifyCredentials check (without displacing active session).
	renewed, err := MaybeRenewAgentCert(ctx2, AgentCertRenewConfig{
		CertPath:  certPath,
		KeyPath:   keyPath,
		Reloader:  reloader,
		Renew:     cli2.RenewClientCert,
		Verify:    cli2.VerifyCredentials,
		Threshold: DefaultCertRenewThreshold,
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	assert.True(t, renewed)
	activeInfo, stillConnected := reg.GetSessionInfo(42)
	assert.True(t, stillConnected, "VerifyCredentials probe must not disconnect the active reverse tunnel")
	assert.Equal(t, normalizePeerCertSerial(activeInfo.PeerCertSerial), activeInfo.PeerCertSerial)

	_, daysLeft, ok := reloader.LeafCertInfo(now)
	require.True(t, ok)
	assert.Greater(t, daysLeft, 89.0)

	certInfo, err := os.Stat(certPath)
	require.NoError(t, err)
	keyInfo, err := os.Stat(keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), certInfo.Mode().Perm())
	assert.Equal(t, os.FileMode(0o600), keyInfo.Mode().Perm())

	// 4. Subsequent check sees >= 30d left and skips renewal without sending another CSR.
	beforeCount := seenCSRCount.Load()
	renewedAgain, err := MaybeRenewAgentCert(ctx2, AgentCertRenewConfig{
		CertPath:  certPath,
		KeyPath:   keyPath,
		Reloader:  reloader,
		Renew:     cli2.RenewClientCert,
		Threshold: DefaultCertRenewThreshold,
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	assert.False(t, renewedAgain)
	assert.Equal(t, beforeCount, seenCSRCount.Load())
}

func TestCertRenewLogsRollbackErrorsAndVerifiesOverWSS(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "pki")
	now := time.Now().UTC()

	ca, err := pki.InitCA(pki.WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	caPath := filepath.Join(dir, "ca.crt")
	require.NoError(t, pki.WriteSecretFile(caPath, ca.CertPEM))

	srvCK, err := pki.IssueTunnelServerCert(
		ca,
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"localhost"},
		pki.WithClock(func() time.Time { return now }),
	)
	require.NoError(t, err)

	agentID := "agent-renew-wss-01"
	oldCK, err := pki.IssueNodeClientCert(
		ca,
		agentID,
		pki.WithValidity(15*24*time.Hour),
		pki.WithClock(func() time.Time { return now }),
	)
	require.NoError(t, err)
	certPath := filepath.Join(dir, "node.crt")
	keyPath := filepath.Join(dir, "node.key")
	require.NoError(t, pki.WriteSecretFile(certPath, oldCK.CertPEM))
	require.NoError(t, pki.WriteSecretFile(keyPath, oldCK.KeyPEM))

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	require.NoError(t, err)

	reg := NewRegistry(func() time.Time { return now }, nil)
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:0",
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCK.CertPEM,
		ServerKeyPEM:  srvCK.KeyPEM,
		Registry:      reg,
		ResolveNode: func(_ context.Context, identity string) (int64, error) {
			if identity == agentID {
				return 99, nil
			}
			return 0, errors.New("unknown")
		},
		CertRenewHandler: func(_ context.Context, _ int64, identity, _ string, req CertRenewRequest) (*CertRenewResponse, int, string, error) {
			certPEM, signed, serr := pki.SignNodeClientCSR(
				ca,
				[]byte(req.CSRPEM),
				identity,
				pki.WithValidity(DefaultRenewedCertValidity),
				pki.WithClock(func() time.Time { return now }),
			)
			if serr != nil {
				return nil, http.StatusInternalServerError, "sign_failed", serr
			}
			return &CertRenewResponse{
				NodeCertPEM: string(certPEM),
				SerialHex:   signed.SerialNumber.Text(16),
				NotAfter:    signed.NotAfter.UTC(),
			}, http.StatusOK, "", nil
		},
		Clock: func() time.Time { return now },
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx, ln) }()

	// WSS VerifyCredentials succeeds without touching the session registry.
	wssCli, err := NewClient(ClientConfig{
		ServerAddr: "wss://" + ln.Addr().String() + PathTunnelWS,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			cfg, _, cerr := reloader.ClientTLSConfig(serverName)
			return cfg, cerr
		},
	})
	require.NoError(t, err)
	require.NoError(t, wssCli.VerifyCredentials(ctx))
	_, ok := reg.GetSessionInfo(99)
	assert.False(t, ok, "WSS probe must not register a tunnel session")

	// Rollback write error is explicitly logged (replacing keyPath with a symlink makes WriteSecretFile fail even as root).
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	_, err = MaybeRenewAgentCert(ctx, AgentCertRenewConfig{
		CertPath: certPath,
		KeyPath:  keyPath,
		Reloader: reloader,
		Renew: func(_ context.Context, csrPEM []byte) (*CertRenewResponse, error) {
			certPEM, signed, serr := pki.SignNodeClientCSR(ca, csrPEM, agentID, pki.WithValidity(DefaultRenewedCertValidity), pki.WithClock(func() time.Time { return now }))
			if serr != nil {
				return nil, serr
			}
			return &CertRenewResponse{NodeCertPEM: string(certPEM), SerialHex: signed.SerialNumber.Text(16), NotAfter: signed.NotAfter.UTC()}, nil
		},
		Verify: func(context.Context) error {
			_ = os.Remove(keyPath)
			_ = os.Symlink(filepath.Join(dir, "nonexistent"), keyPath)
			return errors.New("handshake rejected")
		},
		Threshold: DefaultCertRenewThreshold,
		Now:       func() time.Time { return now },
		Logger:    logger,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "handshake rejected")
	assert.Contains(t, logBuf.String(), "failed to roll back client key")
}
