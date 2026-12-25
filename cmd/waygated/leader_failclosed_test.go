package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func TestNewAppFailsClosedWhenLeaderElectorInitFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dsn := storetest.NewSchemaDSN(t)
	st, err := store.Open(ctx, store.OpenOptions{
		DSN:         dsn,
		MaxConns:    1,
		MinConns:    0,
		AutoMigrate: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	app := &App{store: st}
	err = app.initLeaderElector()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "leader elector")
	assert.Nil(t, app.leaderElector)

	// Config validation also rejects MaxConns=1 fail-closed on NewApp startup.
	rootDir := filepath.Join(t.TempDir(), "wgdata")
	pkiDir := filepath.Join(rootDir, "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))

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
	cfg.Database.SetURL(dsn)
	cfg.Database.MaxConns = 1
	cfg.Database.MinConns = 0
	cfg.MasterKeyPath = filepath.Join(rootDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.SecureCookies = "never"

	newApp, err := NewApp(&cfg, WithListeners(adminLn, subLn))
	require.Error(t, err)
	assert.Nil(t, newApp)
}

func TestTelegramPollingGatedByLeadershipAndRestartsAcrossFlaps(t *testing.T) {
	t.Parallel()
	var pollCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		pollCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
	}))
	t.Cleanup(srv.Close)

	tgMgr := newReloadableTelegramManager(nil, time.Second, nil)
	require.NoError(t, tgMgr.Reload(context.Background(), server.TelegramRuntimeConfig{
		Enabled:           true,
		BotToken:          "123456:ABCDEF-test-token",
		AllowedChatIDs:    []int64{1001},
		APIBaseURL:        srv.URL,
		AllowLoopbackHTTP: true,
	}))

	// Standby before Start: zero getUpdates polling calls.
	time.Sleep(80 * time.Millisecond)
	assert.Zero(t, pollCount.Load())

	app := &App{
		telegramMgr:             tgMgr,
		disableMetricsCollector: true,
		sessionCleanupInterval:  time.Hour,
		driftReconcileInterval:  time.Hour,
		clock:                   func() time.Time { return time.Now().UTC() },
	}
	assert.True(t, app.shouldRunLeaderGatedLoops())

	// First leadership term starts polling and stops cleanly on context cancel.
	ctx1, cancel1 := context.WithCancel(context.Background())
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		tgMgr.Start(ctx1)
		<-ctx1.Done()
		tgMgr.Stop()
	}()
	require.Eventually(t, func() bool { return pollCount.Load() >= 1 }, 2*time.Second, 15*time.Millisecond)
	cancel1()
	<-done1

	// Allow any HTTP request already in flight before cancellation to finish before snapshotting.
	time.Sleep(150 * time.Millisecond)
	afterStop := pollCount.Load()
	time.Sleep(150 * time.Millisecond)
	assert.Equal(t, afterStop, pollCount.Load(), "polling must remain stopped after leadership loss")

	// Second leadership term restarts polling cleanly (verifies m.botStop was cleared on Stop).
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		tgMgr.Start(ctx2)
		<-ctx2.Done()
		tgMgr.Stop()
	}()
	require.Eventually(t, func() bool { return pollCount.Load() > afterStop }, 2*time.Second, 15*time.Millisecond)
	cancel2()
	<-done2
}
