package main

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/tunnel"
)

func setupCertRenewTestApp(t *testing.T, now time.Time) (*App, *pki.CA) {
	t.Helper()

	rootDir := filepath.Join(t.TempDir(), "wgdata")
	pkiDir := filepath.Join(rootDir, "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))

	ca, err := pki.InitCA(pki.WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	clientCK, err := pki.IssueClientCert(ca, pki.WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))
	require.NoError(t, pki.SaveCertKey(filepath.Join(pkiDir, "waygated.crt"), filepath.Join(pkiDir, "waygated.key"), clientCK))

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = adminLn.Close()
		_ = subLn.Close()
	})

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"

	app, err := NewApp(&cfg,
		WithClock(func() time.Time { return now }),
		WithListeners(adminLn, subLn),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = app.Close(context.Background())
	})
	return app, ca
}

func seedReverseNodeForRenew(t *testing.T, app *App, name, agentID, serialHex string, expiresAt time.Time) *store.Node {
	t.Helper()
	exp := expiresAt.UTC()
	node := &store.Node{
		Name:               name,
		ConnectionMode:     store.NodeConnectionModeReverse,
		AgentID:            agentID,
		CoreType:           core.CoreTypeNone,
		CoreConfigJSON:     "{}",
		ConfigMode:         core.ConfigModeManaged,
		InstalledCoresJSON: "[]",
		LastCertSerialHex:  serialHex,
		LastCertExpiresAt:  &exp,
		Enabled:            true,
	}
	require.NoError(t, app.store.CreateNode(context.Background(), node))
	return node
}

func TestHandleTunnelCertRenewHardening(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	app, _ := setupCertRenewTestApp(t, now)
	ctx := context.Background()

	// 1. Eligible (<30d remaining) renewal succeeds, updates DB metadata, and writes node.cert.renewed audit.
	nodeOK := seedReverseNodeForRenew(t, app, "renew-ok-01", "agent-renew-ok-01", "aa11bb22", now.Add(20*24*time.Hour))
	csrOK, keyOK, err := pki.GenerateCSR(nodeOK.AgentID)
	require.NoError(t, err)

	resp, status, errCode, err := app.handleTunnelCertRenew(ctx, nodeOK.ID, nodeOK.AgentID, "aa11bb22", tunnel.CertRenewRequest{
		CSRPEM: string(csrOK),
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Empty(t, errCode)
	require.NotNil(t, resp)
	_, err = tls.X509KeyPair([]byte(resp.NodeCertPEM), keyOK)
	require.NoError(t, err)
	assert.True(t, resp.NotAfter.After(now.Add(89*24*time.Hour)))

	updatedNode, err := app.store.GetNodeByID(ctx, nodeOK.ID)
	require.NoError(t, err)
	assert.Equal(t, resp.SerialHex, updatedNode.LastCertSerialHex)
	require.NotNil(t, updatedNode.LastCertExpiresAt)
	assert.True(t, updatedNode.LastCertExpiresAt.UTC().Equal(resp.NotAfter.UTC()))

	// 2. Revoked peer serial is rejected fail-closed with 403 cert_revoked.
	nodeRev := seedReverseNodeForRenew(t, app, "renew-rev-01", "agent-renew-rev-01", "deadbeef", now.Add(10*24*time.Hour))
	require.NoError(t, app.store.RevokeCertSerial(ctx, &store.RevokedCertSerial{
		SerialHex: "deadbeef",
		SubjectCN: nodeRev.AgentID,
		Reason:    "compromised",
		RevokedBy: "test",
		RevokedAt: now,
	}))
	csrRev, _, err := pki.GenerateCSR(nodeRev.AgentID)
	require.NoError(t, err)
	_, status, errCode, err = app.handleTunnelCertRenew(ctx, nodeRev.ID, nodeRev.AgentID, "deadbeef", tunnel.CertRenewRequest{
		CSRPEM: string(csrRev),
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "cert_revoked", errCode)

	// 3. Revocation lookup error (canceled context) fails closed with 403 revocation_check_failed.
	nodeErr := seedReverseNodeForRenew(t, app, "renew-err-01", "agent-renew-err-01", "cafe0102", now.Add(10*24*time.Hour))
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, status, errCode, err = app.handleTunnelCertRenew(canceledCtx, nodeErr.ID, nodeErr.AgentID, "cafe0102", tunnel.CertRenewRequest{
		CSRPEM: string(csrRev),
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "revocation_check_failed", errCode)

	// 4. Empty peer serial fails closed with 403.
	nodeEmpty := seedReverseNodeForRenew(t, app, "renew-empty-01", "agent-renew-empty-01", "f00dbabe", now.Add(10*24*time.Hour))
	_, status, errCode, err = app.handleTunnelCertRenew(ctx, nodeEmpty.ID, nodeEmpty.AgentID, "", tunnel.CertRenewRequest{
		CSRPEM: string(csrOK),
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "cert_revoked", errCode)

	// 5. Too-early renewal (>= 45d remaining) is rejected with 403 renew_too_early.
	nodeEarly := seedReverseNodeForRenew(t, app, "renew-early-01", "agent-renew-early-01", "11223344", now.Add(45*24*time.Hour))
	csrEarly, _, err := pki.GenerateCSR(nodeEarly.AgentID)
	require.NoError(t, err)
	_, status, errCode, err = app.handleTunnelCertRenew(ctx, nodeEarly.ID, nodeEarly.AgentID, "11223344", tunnel.CertRenewRequest{
		CSRPEM: string(csrEarly),
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "renew_too_early", errCode)

	// 6. Per-node rate limit rejects the 4th attempt within 1 hour with 429 rate_limited.
	nodeRL := seedReverseNodeForRenew(t, app, "renew-rl-01", "agent-renew-rl-01", "55667788", now.Add(60*24*time.Hour))
	csrRL, _, err := pki.GenerateCSR(nodeRL.AgentID)
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		_, status, errCode, err = app.handleTunnelCertRenew(ctx, nodeRL.ID, nodeRL.AgentID, "55667788", tunnel.CertRenewRequest{
			CSRPEM: string(csrRL),
		})
		require.Error(t, err)
		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "renew_too_early", errCode)
	}
	_, status, errCode, err = app.handleTunnelCertRenew(ctx, nodeRL.ID, nodeRL.AgentID, "55667788", tunnel.CertRenewRequest{
		CSRPEM: string(csrRL),
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, "rate_limited", errCode)

	// Verify audit trail contains node.cert.renewed and node.cert.renew.denied entries.
	logs, err := app.store.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	var renewedCount, deniedCount int
	for _, entry := range logs {
		switch entry.Action {
		case "node.cert.renewed":
			renewedCount++
		case "node.cert.renew.denied":
			deniedCount++
		}
	}
	assert.Equal(t, 1, renewedCount)
	assert.GreaterOrEqual(t, deniedCount, 5)
}
