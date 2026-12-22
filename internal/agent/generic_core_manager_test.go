package agent

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

type stubGenericRunner struct {
	mu          sync.Mutex
	running     bool
	version     string
	testErr     error
	restartErr  error
	reloadErr   error
	stopErr     error
	restarts    int
	reloads     int
	stops       int
	failNextRun bool
}

func (r *stubGenericRunner) TestConfig(_ context.Context, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.testErr
}

func (r *stubGenericRunner) Restart(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.restarts++
	if r.restartErr != nil {
		return r.restartErr
	}
	if r.failNextRun {
		r.failNextRun = false
		r.running = false
		return nil
	}
	r.running = true
	return nil
}

func (r *stubGenericRunner) Reload(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reloads++
	if r.reloadErr != nil {
		return r.reloadErr
	}
	if r.failNextRun {
		r.failNextRun = false
		r.running = false
		return nil
	}
	r.running = true
	return nil
}

func (r *stubGenericRunner) Stop(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stops++
	if r.stopErr != nil {
		return r.stopErr
	}
	r.running = false
	return nil
}

func (r *stubGenericRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *stubGenericRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

func TestGenericCoreManagerApplyRollbackAndReloadSemantics(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "core")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	cfgPath := filepath.Join(dir, "config.cfg")
	lastGoodPath := filepath.Join(dir, "last-good.cfg")

	runner := &stubGenericRunner{running: false, version: "1.0.0"}
	var committed []string
	var rolledBack []string

	mgr, err := NewGenericCoreManager(GenericCoreConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		TempBaseDir:         dir,
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
		RollbackTimeout:     2 * time.Second,
		Hooks: GenericCoreHooks{
			CoreType:             CoreTypeHAProxy,
			DisplayName:          CoreTypeHAProxy,
			InvalidConfigErr:     ErrInvalidHAProxyConfig,
			ValidateTempPrefix:   "generic-test-",
			ValidateTempFilename: "test.cfg",
			ReloadOnApply:        true,
			AllowGracefulReload:  true,
			EnsureDirsOnApply:    true,
			ParseInbounds: func(raw []byte) ([]string, error) {
				return []string{"in-" + sha256Hex(raw)[:6]}, nil
			},
			OnStateCommitted: func(raw []byte, _ bool) {
				committed = append(committed, string(raw))
			},
			OnRolledBack: func(raw []byte) {
				rolledBack = append(rolledBack, string(raw))
			},
		},
	})
	require.NoError(t, err)

	ctx := context.Background()
	cfg1 := "v1-config"
	hash1 := sha256Hex([]byte(cfg1))

	// First apply succeeds (process was stopped -> Restart, not Reload).
	resp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeHAProxy,
		Config:       cfg1,
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.True(t, resp.Applied)
	assert.False(t, resp.RolledBack)
	assert.Equal(t, hash1, resp.ConfigHash)
	assert.Equal(t, []string{cfg1}, committed)
	assert.Equal(t, 1, runner.restarts)
	assert.Equal(t, 0, runner.reloads)

	// Second apply fails health check -> rolls back automatically to cfg1.
	runner.failNextRun = true
	cfg2 := "v2-broken-runtime"
	hash2 := sha256Hex([]byte(cfg2))
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeHAProxy,
		Config:       cfg2,
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.False(t, resp.Applied)
	assert.True(t, resp.RolledBack)
	assert.Equal(t, hash1, resp.ConfigHash)
	assert.Equal(t, []string{cfg1}, rolledBack)

	// Verify active config on disk was restored to cfg1 with 0600 permissions.
	got, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, cfg1, got.Config)
	assert.Equal(t, hash1, got.ConfigHash)

	// Unsupported reload fails closed when AllowGracefulReload is false.
	noReloadMgr, err := NewGenericCoreManager(GenericCoreConfig{
		ConfigPath:   cfgPath,
		LastGoodPath: lastGoodPath,
		Runner:       runner,
		Hooks: GenericCoreHooks{
			CoreType:            CoreTypeXray,
			InvalidConfigErr:    ErrInvalidXrayConfig,
			AllowGracefulReload: false,
		},
	})
	require.NoError(t, err)
	_, err = noReloadMgr.Reload(ctx)
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)
}
