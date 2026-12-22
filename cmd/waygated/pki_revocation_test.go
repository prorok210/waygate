package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
)

func startDirectTestAgent(t *testing.T, ca *pki.CA, procDir, nodeName string) (string, string) {
	t.Helper()

	nodeCK, err := pki.IssueNodeCert(ca, nodeName, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	serialHex := strings.TrimLeft(strings.ToLower(nodeCK.Cert.SerialNumber.Text(16)), "0")

	tlsCfg, err := pki.ServerTLSConfig(ca.CertPEM, nodeCK.CertPEM, nodeCK.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:   ln.Addr().String(),
		Role:         "node",
		AgentVersion: "1.0.0-direct-rev-test",
		TLSConfig:    tlsCfg,
		CoreManager:  agent.NewNoneCoreManager(),
		SysMetrics:   agent.NewSysMetricsCollector(agent.SysMetricsConfig{ProcRoot: procDir, DiskPath: procDir}),
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	return ln.Addr().String(), serialHex
}

func TestDirectModePKIRevocationEvictsCachedClientsWithoutTunnelServer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	rootDir := filepath.Join(t.TempDir(), "wgdata")
	pkiDir := filepath.Join(rootDir, "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))

	ca, err := pki.InitCA()
	require.NoError(t, err)
	clientCK, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))
	require.NoError(t, pki.SaveCertKey(filepath.Join(pkiDir, "waygated.crt"), filepath.Join(pkiDir, "waygated.key"), clientCK))

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	cfg := config.Default()
	cfg.DataDir = rootDir
	setTestDatabase(t, &cfg)
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"
	cfg.AgentTunnelListen = "" // explicitly disabled: direct-mode only, no tunnel server

	app, err := NewApp(&cfg,
		WithListeners(adminLn, subLn),
		withDisableMetricsCollector(),
		withRevocationSyncInterval(40*time.Millisecond),
	)
	require.NoError(t, err)
	require.Nil(t, app.tunnelServer, "tunnel server must be nil when agent_tunnel_listen is disabled")
	require.NotNil(t, app.pkiFactory)

	require.NoError(t, app.Start(ctx))
	t.Cleanup(func() {
		_ = app.Close(context.Background())
	})

	procDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "stat"), []byte("cpu  100 0 100 800 0 0 0 0 0 0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "meminfo"), []byte("MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("0.10 0.10 0.10 1/50 10\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "uptime"), []byte("3600.00 7200.00\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(procDir, "net"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "net", "dev"), []byte("Inter-| Receive\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n  eth0: 100 1 0 0 0 0 0 0 200 2 0 0 0 0 0 0\n"), 0o600))

	addr1, serial1 := startDirectTestAgent(t, ca, procDir, "direct-rev-notify")
	addr2, serial2 := startDirectTestAgent(t, ca, procDir, "direct-rev-periodic")
	node1 := store.Node{ID: 101, Name: "direct-rev-notify", AgentAddr: addr1, ConnectionMode: store.NodeConnectionModeDirect}
	node2 := store.Node{ID: 102, Name: "direct-rev-periodic", AgentAddr: addr2, ConnectionMode: store.NodeConnectionModeDirect}

	// Warm both direct-mode mTLS clients so keep-alive connections are cached in pkiFactory.
	c1, err := app.pkiFactory.ClientForNode(node1)
	require.NoError(t, err)
	_, err = c1.Health(ctx)
	require.NoError(t, err)

	c2, err := app.pkiFactory.ClientForNode(node2)
	require.NoError(t, err)
	_, err = c2.Health(ctx)
	require.NoError(t, err)
	assert.Empty(t, app.tunnelRegistry.ListSessions(), "zero reverse-tunnel sessions expected")

	// 1. Live PG LISTEN/NOTIFY path (same DB path as CLI `waygated pki revoke`) MUST evict pkiFactory
	// even with agent_tunnel_listen disabled (app.tunnelServer == nil).
	time.Sleep(100 * time.Millisecond) // allow LISTEN subscription to attach
	require.NoError(t, app.store.RevokeCertSerial(ctx, &store.RevokedCertSerial{
		SerialHex: serial1,
		SubjectCN: "direct-rev-notify",
		Reason:    "cli-revoke",
		RevokedBy: "cli",
	}))

	require.Eventually(t, func() bool {
		freshClient, fErr := app.pkiFactory.ClientForNode(node1)
		if fErr != nil || freshClient == c1 {
			return false
		}
		_, sErr := freshClient.Health(ctx)
		return sErr != nil && strings.Contains(strings.ToLower(sErr.Error()), "revoked")
	}, 3*time.Second, 25*time.Millisecond, "expected PG NOTIFY to reset pkiFactory and reject revoked direct agent")

	// 2. Missed NOTIFY / PG LISTEN reconnect-gap path: re-warm node2, then insert serial2 directly
	// into revoked_cert_serials WITHOUT pg_notify so ONLY periodic 40ms watermark sync detects it.
	c2Before, err := app.pkiFactory.ClientForNode(node2)
	require.NoError(t, err)
	_, err = c2Before.Health(ctx)
	require.NoError(t, err)

	rawConn, err := pgx.Connect(ctx, cfg.Database.URL())
	require.NoError(t, err)
	defer func() { _ = rawConn.Close(context.Background()) }()
	_, err = rawConn.Exec(ctx, `
		INSERT INTO revoked_cert_serials(serial_hex, subject_cn, reason, revoked_by, revoked_at)
		VALUES($1, $2, 'missed-notify', 'cli', NOW())`, serial2, "direct-rev-periodic")
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		freshClient, fErr := app.pkiFactory.ClientForNode(node2)
		if fErr != nil || freshClient == c2Before {
			return false
		}
		_, sErr := freshClient.Health(ctx)
		return sErr != nil && strings.Contains(strings.ToLower(sErr.Error()), "revoked")
	}, 3*time.Second, 25*time.Millisecond, "expected periodic revocation sync to reset pkiFactory with zero reverse-tunnel sessions")
}
