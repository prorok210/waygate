package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

type fakeSingboxRunner struct {
	version         string
	running         bool
	testErr         error
	reloadErr       error
	restartErr      error
	stopErr         error
	instanceID      string
	testedConfigs   []string
	reloads         int
	restarts        int
	stops           int
	failNthVerify   int
	verifyChecks    int
	failNextRestart bool
}

func (f *fakeSingboxRunner) TestConfig(_ context.Context, path string) error {
	f.testedConfigs = append(f.testedConfigs, path)
	return f.testErr
}

func (f *fakeSingboxRunner) Reload(_ context.Context) error {
	f.reloads++
	return f.reloadErr
}

func (f *fakeSingboxRunner) Restart(_ context.Context) error {
	f.restarts++
	if f.failNextRestart {
		f.failNextRestart = false
		return errors.New("restart failed")
	}
	return f.restartErr
}

func (f *fakeSingboxRunner) Stop(_ context.Context) error {
	f.stops++
	f.running = false
	return f.stopErr
}

func (f *fakeSingboxRunner) IsRunning(_ context.Context) (bool, error) {
	f.verifyChecks++
	if f.failNthVerify > 0 && f.verifyChecks <= f.failNthVerify {
		return false, nil
	}
	return f.running, nil
}

func (f *fakeSingboxRunner) Version(_ context.Context) (string, error) {
	return f.version, nil
}

func (f *fakeSingboxRunner) InstanceID(_ context.Context) (string, error) {
	return f.instanceID, nil
}

func shaHexString(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func TestSingboxManagerValidateApplyRollbackAndPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	cfgDir := filepath.Join(dir, "runtime-singbox")
	cfgPath := filepath.Join(cfgDir, "config.json")
	lastGoodPath := filepath.Join(dir, "last-good.json")

	runner := &fakeSingboxRunner{
		version:    "1.11.4",
		running:    true,
		instanceID: "sb-inv-1",
	}

	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		TempBaseDir:         dir,
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
		RollbackTimeout:     time.Second,
	})
	require.NoError(t, err)

	caps := mgr.Capabilities()
	assert.True(t, caps.SupportsClientTermination)
	assert.False(t, caps.SupportsL4Passthrough)
	assert.False(t, caps.SupportsLiveUserSync)
	assert.True(t, caps.SupportsTrafficStats)
	assert.False(t, caps.SupportsGracefulReload)
	assert.True(t, caps.SupportsRawConfig)
	assert.True(t, caps.SupportsTemplateMode)

	ctx := context.Background()
	cfg1 := `{"inbounds":[{"type":"hysteria2","tag":"hy2-in","listen":"::","listen_port":443}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	valResp, err := mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{
		CoreType: CoreTypeSingbox,
		Config:   cfg1,
	})
	require.NoError(t, err)
	assert.True(t, valResp.Valid)
	assert.Equal(t, "1.11.4", valResp.CoreVersion)
	require.Len(t, runner.testedConfigs, 1)

	// Apply valid config -> atomic 0600 write and graceful reload.
	applyResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg1,
		ExpectedHash: shaHexString(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)
	assert.Equal(t, 1, runner.reloads)
	fi, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	getResp, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, cfg1, getResp.Config)
	assert.Equal(t, []string{"hy2-in"}, getResp.ActiveInbounds)

	// Reload failure triggers automatic rollback to last-good.json.
	cfg2 := `{"inbounds":[{"type":"tuic","tag":"tuic-in","listen":"::","listen_port":8443}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	runner.reloadErr = errors.New("reload boom")
	rbResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg2,
		ExpectedHash: shaHexString(cfg2),
	})
	require.NoError(t, err)
	assert.False(t, rbResp.Applied)
	assert.False(t, rbResp.RolledBack) // runner.reloadErr failed both reload & rollback reload; let's verify rollback succeeds when reload recovers!

	runner.reloadErr = nil
	runner.failNthVerify = 3
	runner.verifyChecks = 0
	rbResp2, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg2,
		ExpectedHash: shaHexString(cfg2),
	})
	require.NoError(t, err)
	assert.False(t, rbResp2.Applied)
	assert.True(t, rbResp2.RolledBack)
	assert.Equal(t, shaHexString(cfg1), rbResp2.ConfigHash)

	restored, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, cfg1, string(restored))

	// Symlink at config path is refused fail-closed.
	require.NoError(t, os.Remove(cfgPath))
	require.NoError(t, os.Symlink("/etc/passwd", cfgPath))
	_, err = mgr.GetConfig(ctx)
	require.ErrorIs(t, err, ErrSymlink)
}

func TestSingboxVersionParser(t *testing.T) {
	assert.Equal(t, "1.11.4", parseSingboxVersionOutput("sing-box version 1.11.4\n\nEnvironment: go1.24\n"))
}

func TestSingboxManagerMasqueradeRecheckOnLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	cfgDir := filepath.Join(dir, "runtime-singbox")
	require.NoError(t, os.MkdirAll(cfgDir, 0o700))
	cfgPath := filepath.Join(cfgDir, "config.json")
	lastGoodPath := filepath.Join(dir, "last-good.json")

	badMasqCfg := `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"masquerade":{"type":"file","directory":"/etc"}}],"outbounds":[{"type":"direct","tag":"direct"}]}`

	// 1. loadPreexistingConfig refuses pre-existing config with disallowed masquerade dir.
	require.NoError(t, os.WriteFile(cfgPath, []byte(badMasqCfg), 0o600))
	_, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:   cfgPath,
		LastGoodPath: lastGoodPath,
		TempBaseDir:  dir,
		Runner:       &fakeSingboxRunner{version: "1.11.4", running: true},
	})
	require.ErrorIs(t, err, ErrInvalidSingboxConfig)
	require.NoError(t, os.Remove(cfgPath))

	// 2. Restart and Reload refuse tampered active config before invoking runner.
	runner := &fakeSingboxRunner{version: "1.11.4", running: true}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		TempBaseDir:         dir,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
		RollbackTimeout:     time.Second,
	})
	require.NoError(t, err)
	ctx := context.Background()

	require.NoError(t, os.WriteFile(cfgPath, []byte(badMasqCfg), 0o600))
	restartResp, err := mgr.Restart(ctx, proto.RestartCoreRequest{})
	require.NoError(t, err)
	assert.False(t, restartResp.Restarted)
	assert.Contains(t, restartResp.Error, "masquerade")
	assert.Equal(t, 0, runner.restarts)

	reloadResp, err := mgr.Reload(ctx)
	require.NoError(t, err)
	assert.False(t, reloadResp.Restarted)
	assert.Contains(t, reloadResp.Error, "masquerade")
	assert.Equal(t, 0, runner.reloads)

	// 3. rollback refuses tampered last-good config before restoring or restarting.
	require.NoError(t, os.WriteFile(lastGoodPath, []byte(badMasqCfg), 0o600))
	rolledBack, _, rbErr := mgr.engine.rollback(ctx, "prev-hash", nil)
	assert.False(t, rolledBack)
	require.Error(t, rbErr)
	assert.Contains(t, rbErr.Error(), "verify last-good config")
	assert.Equal(t, 0, runner.reloads)
	assert.Equal(t, 0, runner.restarts)
}
