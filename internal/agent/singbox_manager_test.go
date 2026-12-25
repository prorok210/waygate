package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	t.Parallel()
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

	// Apply valid config -> atomic 0600 write and full process restart (no SIGHUP reload).
	applyResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg1,
		ExpectedHash: shaHexString(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)
	assert.Equal(t, 1, runner.restarts)
	assert.Equal(t, 0, runner.reloads)
	fi, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	getResp, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, cfg1, getResp.Config)
	assert.Equal(t, []string{"hy2-in"}, getResp.ActiveInbounds)

	// Restart failure triggers automatic rollback to last-good.json.
	cfg2 := `{"inbounds":[{"type":"tuic","tag":"tuic-in","listen":"::","listen_port":8443}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	runner.restartErr = errors.New("restart boom")
	rbResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg2,
		ExpectedHash: shaHexString(cfg2),
	})
	require.NoError(t, err)
	assert.False(t, rbResp.Applied)
	assert.False(t, rbResp.RolledBack) // runner.restartErr failed both apply restart & rollback restart.
	assert.Equal(t, 0, runner.reloads)

	runner.restartErr = nil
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
	assert.Equal(t, 0, runner.reloads)

	restored, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, cfg1, string(restored))

	// Explicit Reload and Restart(GracefulReload: true) both perform full process restart (never runner.Reload).
	restartsBefore := runner.restarts
	reloadResp, err := mgr.Reload(ctx)
	require.NoError(t, err)
	assert.True(t, reloadResp.Restarted)
	assert.False(t, reloadResp.Reloaded)
	assert.Equal(t, restartsBefore+1, runner.restarts)
	assert.Equal(t, 0, runner.reloads)

	gracefulResp, err := mgr.Restart(ctx, proto.RestartCoreRequest{GracefulReload: true})
	require.NoError(t, err)
	assert.True(t, gracefulResp.Restarted)
	assert.False(t, gracefulResp.Reloaded)
	assert.Equal(t, restartsBefore+2, runner.restarts)
	assert.Equal(t, 0, runner.reloads)

	// Symlink at config path is refused fail-closed.
	require.NoError(t, os.Remove(cfgPath))
	require.NoError(t, os.Symlink("/etc/passwd", cfgPath))
	_, err = mgr.GetConfig(ctx)
	require.ErrorIs(t, err, ErrSymlink)
}

func TestSingboxVersionParser(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "1.11.4", parseSingboxVersionOutput("sing-box version 1.11.4\n\nEnvironment: go1.24\n"))
}

func TestSingboxManagerMasqueradeRecheckOnLifecycle(t *testing.T) {
	t.Parallel()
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
	assert.Equal(t, 0, runner.restarts)

	// 3. rollback refuses tampered last-good config before restoring or restarting.
	require.NoError(t, os.WriteFile(lastGoodPath, []byte(badMasqCfg), 0o600))
	rolledBack, _, rbErr := mgr.engine.rollback(ctx, "prev-hash", nil)
	assert.False(t, rolledBack)
	require.Error(t, rbErr)
	assert.Contains(t, rbErr.Error(), "verify last-good config")
	assert.Equal(t, 0, runner.reloads)
	assert.Equal(t, 0, runner.restarts)
}

func TestExecSingboxRunnerApplyAndReloadRestartWithNewPID(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	workDir := filepath.Join(base, "work")
	rtDir := filepath.Join(base, "runtime")
	cfgDir := filepath.Join(rtDir, "singbox")
	require.NoError(t, os.MkdirAll(workDir, 0o700))
	require.NoError(t, os.MkdirAll(cfgDir, 0o700))

	cfgPath := filepath.Join(cfgDir, "config.json")
	lastGoodPath := filepath.Join(workDir, "last-good.json")
	hupMarker := filepath.Join(workDir, "sighup-received")
	pidLog := filepath.Join(workDir, "pids.log")

	fakeBin := filepath.Join(workDir, "fake-sing-box")
	script := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"  version)\n" +
		"    echo 'sing-box version 1.14.10'\n" +
		"    exit 0\n" +
		"    ;;\n" +
		"  check)\n" +
		"    exit 0\n" +
		"    ;;\n" +
		"  run)\n" +
		"    trap 'echo hup > \"" + hupMarker + "\"' HUP\n" +
		"    trap 'exit 0' TERM INT\n" +
		"    echo $$ >> \"" + pidLog + "\"\n" +
		"    while true; do sleep 1; done\n" +
		"    ;;\n" +
		"  *)\n" +
		"    exit 1\n" +
		"    ;;\n" +
		"esac\n"
	require.NoError(t, os.WriteFile(fakeBin, []byte(script), 0o700))

	sup, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:   rtDir,
		LogsDir:      filepath.Join(base, "logs"),
		StartupGrace: 50 * time.Millisecond,
		ReloadGrace:  50 * time.Millisecond,
		StopTimeout:  2 * time.Second,
	})
	require.NoError(t, err)
	defer func() { _ = sup.Close() }()

	runner, err := NewExecSingboxRunner(ExecSingboxRunnerConfig{
		SingboxBin: fakeBin,
		ConfigPath: cfgPath,
		WorkDir:    cfgDir,
		Supervisor: sup,
	})
	require.NoError(t, err)

	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		TempBaseDir:         workDir,
		Runner:              runner,
		HealthCheckAttempts: 5,
		HealthCheckInterval: 20 * time.Millisecond,
		RollbackTimeout:     2 * time.Second,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	ctx := context.Background()
	cfg1 := `{"inbounds":[{"type":"anytls","tag":"anytls-in","listen":"::","listen_port":443}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	apply1, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg1,
		ExpectedHash: shaHexString(cfg1),
	})
	require.NoError(t, err)
	require.True(t, apply1.Applied, "apply1 error: %s", apply1.Error)

	id1, err := mgr.InstanceID(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, id1)

	// Direct supervisor.Reload must fail closed because ReloadSignal is 0 (never SIGHUP).
	require.ErrorIs(t, sup.Reload(ctx, CoreTypeSingbox), ErrUnsupportedCoreOperation)

	// Second ApplyConfig must stop old process and start a new process (new PID / InstanceID).
	cfg2 := `{"inbounds":[{"type":"anytls","tag":"anytls-in-2","listen":"::","listen_port":8443}],"outbounds":[{"type":"direct","tag":"direct"}]}`
	apply2, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       cfg2,
		ExpectedHash: shaHexString(cfg2),
	})
	require.NoError(t, err)
	require.True(t, apply2.Applied, "apply2 error: %s", apply2.Error)

	id2, err := mgr.InstanceID(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2, "ApplyConfig must restart sing-box with a new PID/InstanceID")

	// Manager Reload must also stop old process and start a new process (new PID / InstanceID).
	reloadResp, err := mgr.Reload(ctx)
	require.NoError(t, err)
	require.True(t, reloadResp.Restarted, "reload error: %s", reloadResp.Error)
	assert.False(t, reloadResp.Reloaded)

	id3, err := mgr.InstanceID(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, id3)
	assert.NotEqual(t, id2, id3, "Reload must restart sing-box with a new PID/InstanceID")

	// ExecSingboxRunner.Reload must also restart with a new PID.
	require.NoError(t, runner.Reload(ctx))
	id4, err := mgr.InstanceID(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, id4)
	assert.NotEqual(t, id3, id4, "ExecSingboxRunner.Reload must restart sing-box with a new PID/InstanceID")

	// SIGHUP must never have been delivered to any sing-box process.
	_, hupErr := os.Stat(hupMarker)
	require.ErrorIs(t, hupErr, os.ErrNotExist, "sing-box must never receive SIGHUP")

	rawPIDs, err := os.ReadFile(pidLog)
	require.NoError(t, err)
	pids := strings.Fields(string(rawPIDs))
	require.Len(t, pids, 4)
	uniquePIDs := make(map[string]struct{}, len(pids))
	for _, p := range pids {
		uniquePIDs[p] = struct{}{}
	}
	assert.Len(t, uniquePIDs, 4, "each apply/reload must spawn a distinct sing-box PID")
}
