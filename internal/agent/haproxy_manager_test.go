package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

type mockHAProxyRunner struct {
	mu           sync.Mutex
	testErr      error
	reloadErrs   []error
	restartErrs  []error
	runningSeq   []bool
	running      bool
	version      string
	instanceID   string
	testCalls    int
	reloadCalls  int
	restartCalls int
	lastTestPath string
	lastTestMode os.FileMode
}

func (m *mockHAProxyRunner) TestConfig(_ context.Context, configPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.testCalls++
	m.lastTestPath = configPath
	if fi, err := os.Stat(configPath); err == nil {
		m.lastTestMode = fi.Mode().Perm()
	}
	return m.testErr
}

func (m *mockHAProxyRunner) Reload(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reloadCalls++
	if len(m.reloadErrs) > 0 {
		err := m.reloadErrs[0]
		m.reloadErrs = m.reloadErrs[1:]
		return err
	}
	return nil
}

func (m *mockHAProxyRunner) Restart(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.restartCalls++
	if len(m.restartErrs) > 0 {
		err := m.restartErrs[0]
		m.restartErrs = m.restartErrs[1:]
		return err
	}
	return nil
}

func (m *mockHAProxyRunner) IsRunning(_ context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.runningSeq) > 0 {
		v := m.runningSeq[0]
		m.runningSeq = m.runningSeq[1:]
		return v, nil
	}
	return m.running, nil
}

func (m *mockHAProxyRunner) Version(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.version, nil
}

func (m *mockHAProxyRunner) InstanceID(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.instanceID, nil
}

func sampleHAProxyConfigV1() []byte {
	return []byte(`global
  log stdout format raw local0
defaults
  mode tcp
  timeout connect 5s
  timeout client 60s
  timeout server 60s
frontend sni_443
  bind 192.0.2.10:443
  tcp-request inspect-delay 5s
  use_backend relay_node_1 if { req.ssl_sni -i node1.example.com }
backend relay_node_1
  server hop1 198.51.100.20:443
`)
}

func sampleHAProxyConfigV2() []byte {
	return []byte(`global
  log stdout format raw local0
defaults
  mode tcp
frontend sni_443
  bind 192.0.2.10:443
listen transit_8443
  bind 10.250.0.2:8443
  server hop2 10.250.0.3:8443
`)
}

func TestHAProxyManagerValidateApplyReloadAndRollback(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "haproxy")
	cfgPath := filepath.Join(dir, "haproxy.cfg")
	lastGoodPath := filepath.Join(dir, "last-good.cfg")

	runner := &mockHAProxyRunner{
		running:    false,
		version:    "2.8.10",
		instanceID: "inv-hp-1:4242:100",
	}

	mgr, err := NewHAProxyManager(HAProxyManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		TempBaseDir:         base,
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeHAProxy, mgr.CoreType())
	caps := mgr.Capabilities()
	assert.False(t, caps.SupportsClientTermination)
	assert.True(t, caps.SupportsL4Passthrough)
	assert.False(t, caps.SupportsLiveUserSync)
	assert.False(t, caps.SupportsTrafficStats)
	assert.True(t, caps.SupportsGracefulReload)

	// Leaf dir created with strict 0700 perm.
	dirInfo, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

	ctx := context.Background()
	cfg1 := sampleHAProxyConfigV1()
	hash1 := sha256Hex(cfg1)

	// 1. ValidateConfig writes candidate to 0600 temp file, runs TestConfig, and always deletes temp file.
	valResp, err := mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{
		CoreType: CoreTypeHAProxy,
		Config:   string(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, valResp.Valid)
	assert.Equal(t, CoreTypeHAProxy, valResp.CoreType)
	assert.Equal(t, "2.8.10", valResp.CoreVersion)
	assert.Equal(t, hash1, valResp.ConfigHash)
	assert.Equal(t, os.FileMode(0o600), runner.lastTestMode)
	_, statErr := os.Stat(runner.lastTestPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// ValidateConfig failure returns Valid=false and deletes temp file.
	runner.testErr = errors.New("parsing error at line 5")
	valBad, err := mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{Config: string(cfg1)})
	require.NoError(t, err)
	assert.False(t, valBad.Valid)
	assert.Contains(t, valBad.Error, "parsing error")
	_, statErr = os.Stat(runner.lastTestPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	runner.testErr = nil

	// 2. Initial ApplyConfig when inactive uses Restart (not Reload) and writes 0600 haproxy.cfg.
	runner.runningSeq = []bool{false, true}
	applyResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)
	assert.False(t, applyResp.RolledBack)
	assert.Equal(t, CoreTypeHAProxy, applyResp.CoreType)
	assert.Equal(t, hash1, applyResp.ConfigHash)
	assert.Equal(t, 1, runner.restartCalls)
	assert.Equal(t, 0, runner.reloadCalls)

	fiCfg, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fiCfg.Mode().Perm())
	fiLG, err := os.Stat(lastGoodPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fiLG.Mode().Perm())

	// 3. Status & GetConfig report version, active state, InstanceID, SHA-256, and frontend/listen metadata.
	runner.running = true
	runner.runningSeq = nil
	st := mgr.Status(ctx)
	assert.Equal(t, CoreTypeHAProxy, st.CoreType)
	assert.Equal(t, "2.8.10", st.CoreVersion)
	assert.True(t, st.CoreRunning)
	assert.Equal(t, hash1, st.ConfigHash)
	assert.Equal(t, []string{"sni_443"}, st.ActiveInbounds)
	assert.Equal(t, "inv-hp-1:4242:100", st.InstanceID)

	gotCfg, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeHAProxy, gotCfg.CoreType)
	assert.Equal(t, string(cfg1), gotCfg.Config)
	assert.Equal(t, hash1, gotCfg.ConfigHash)
	assert.Equal(t, hash1, gotCfg.LastGoodHash)
	assert.Equal(t, []string{"sni_443"}, gotCfg.ActiveInbounds)

	// 4. Subsequent ApplyConfig when active runs graceful reload (not restart).
	cfg2 := sampleHAProxyConfigV2()
	hash2 := sha256Hex(cfg2)
	prevRestarts := runner.restartCalls
	applyResp2, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.True(t, applyResp2.Applied)
	assert.Equal(t, 1, runner.reloadCalls)
	assert.Equal(t, prevRestarts, runner.restartCalls)
	assert.Equal(t, []string{"sni_443", "transit_8443"}, mgr.Status(ctx).ActiveInbounds)

	// 5. Validation failure or hash mismatch or core_type mismatch leaves active config untouched.
	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: strings.Repeat("0", 64),
	})
	require.ErrorIs(t, err, ErrInvalidHAProxyConfig)
	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeXray,
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.ErrorIs(t, err, ErrCoreTypeMismatch)

	runner.testErr = errors.New("syntax error")
	badValApply, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.False(t, badValApply.Applied)
	assert.False(t, badValApply.RolledBack)
	assert.Equal(t, hash2, badValApply.ConfigHash)
	onDisk, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg2), string(onDisk))
	runner.testErr = nil

	// 6. Reload failure on ApplyConfig immediately rolls back to last-good.cfg (cfg2) and reloads cleanly.
	runner.reloadErrs = []error{errors.New("reload failed"), nil}
	rbResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.False(t, rbResp.Applied)
	assert.True(t, rbResp.RolledBack)
	assert.Equal(t, hash2, rbResp.ConfigHash)
	onDisk, err = os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg2), string(onDisk))
	fiCfg, err = os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fiCfg.Mode().Perm())

	// 7. External restart detection via InstanceID change.
	runner.mu.Lock()
	runner.instanceID = "inv-hp-2:5151:200"
	runner.mu.Unlock()
	assert.Equal(t, "inv-hp-2:5151:200", mgr.Status(ctx).InstanceID)

	// 8. Restart and Reload methods.
	rResp, err := mgr.Reload(ctx)
	require.NoError(t, err)
	assert.True(t, rResp.Restarted)
	assert.True(t, rResp.Reloaded)

	rFull, err := mgr.Restart(ctx, proto.RestartCoreRequest{GracefulReload: false})
	require.NoError(t, err)
	assert.True(t, rFull.Restarted)
	assert.False(t, rFull.Reloaded)
}

func TestHAProxyManagerSymlinksPermissionsAndExecRunner(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realCfg := filepath.Join(base, "real.cfg")
	require.NoError(t, os.WriteFile(realCfg, sampleHAProxyConfigV1(), 0o600))
	runner := &mockHAProxyRunner{running: true, version: "2.8.10"}

	// Symlink config path rejected.
	symCfg := filepath.Join(base, "haproxy-sym.cfg")
	require.NoError(t, os.Symlink(realCfg, symCfg))
	_, err := NewHAProxyManager(HAProxyManagerConfig{ConfigPath: symCfg, Runner: runner})
	require.ErrorIs(t, err, ErrSymlink)

	// World-writable or world-readable dir/file rejected.
	looseDir := filepath.Join(base, "loose-haproxy")
	require.NoError(t, os.Mkdir(looseDir, 0o755))
	require.NoError(t, os.Chmod(looseDir, 0o755))
	_, err = NewHAProxyManager(HAProxyManagerConfig{
		ConfigPath: filepath.Join(looseDir, "haproxy.cfg"),
		Runner:     runner,
	})
	require.ErrorIs(t, err, ErrInsecurePermissions)

	safeDir := filepath.Join(base, "safe-haproxy")
	require.NoError(t, os.Mkdir(safeDir, 0o700))
	require.NoError(t, os.Chmod(safeDir, 0o700))
	cfgPath := filepath.Join(safeDir, "haproxy.cfg")
	require.NoError(t, os.WriteFile(cfgPath, sampleHAProxyConfigV1(), 0o644))
	_, err = NewHAProxyManager(HAProxyManagerConfig{ConfigPath: cfgPath, Runner: runner})
	require.ErrorIs(t, err, ErrInsecurePermissions)

	// Symlink planted after init rejected on GetConfig and ApplyConfig.
	require.NoError(t, os.Remove(cfgPath))
	mgr, err := NewHAProxyManager(HAProxyManagerConfig{ConfigPath: cfgPath, TempBaseDir: base, Runner: runner})
	require.NoError(t, err)
	require.NoError(t, os.Symlink(realCfg, cfgPath))
	_, err = mgr.GetConfig(context.Background())
	require.ErrorIs(t, err, ErrSymlink)
	_, err = mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
		Config:       string(sampleHAProxyConfigV1()),
		ExpectedHash: sha256Hex(sampleHAProxyConfigV1()),
	})
	require.ErrorIs(t, err, ErrSymlink)

	// Version parsing & ExecHAProxyRunner validation.
	assert.Equal(t, "2.8.10-1~bpo12+1", parseHAProxyVersionOutput("HAProxy version 2.8.10-1~bpo12+1 2024/06/14 - https://haproxy.org/\nStatus: LTS"))
	assert.Equal(t, "2.4.22", parseHAProxyVersionOutput("HA-Proxy version 2.4.22 2023/02/14 - https://haproxy.org/"))

	_, err = NewExecHAProxyRunner(ExecHAProxyRunnerConfig{HAProxyBin: "haproxy\n--bad"})
	require.ErrorIs(t, err, ErrInvalidRunnerConfig)

	scriptDir := t.TempDir()
	fakeHaproxy := filepath.Join(scriptDir, "fake-haproxy.sh")
	require.NoError(t, os.WriteFile(fakeHaproxy, []byte("#!/bin/sh\nif [ \"$1\" = \"-v\" ]; then echo 'HAProxy version 2.8.10 2024/06/14'; exit 0; fi\nexit 0\n"), 0o700))

	execRunner, err := NewExecHAProxyRunner(ExecHAProxyRunnerConfig{
		HAProxyBin: fakeHaproxy,
	})
	require.NoError(t, err)
	ver, err := execRunner.Version(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "2.8.10", ver)
	active, err := execRunner.IsRunning(context.Background())
	require.NoError(t, err)
	assert.False(t, active)
	id, err := execRunner.InstanceID(context.Background())
	require.NoError(t, err)
	assert.Empty(t, id)
}

func TestHAProxyManagerLoadsConfigOver4MiB(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "haproxy-large")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	cfgPath := filepath.Join(dir, "haproxy.cfg")
	largeCfg := string(sampleHAProxyConfigV1()) + "# " + strings.Repeat("p", (5<<20)+128) + "\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(largeCfg), 0o600))

	mgr, err := NewHAProxyManager(HAProxyManagerConfig{
		ConfigPath: cfgPath,
		Runner:     &mockHAProxyRunner{running: true, version: "2.8.10"},
	})
	require.NoError(t, err)

	st := mgr.Status(context.Background())
	assert.Equal(t, sha256Hex([]byte(largeCfg)), st.ConfigHash)
	assert.Contains(t, st.ActiveInbounds, "sni_443")
}
