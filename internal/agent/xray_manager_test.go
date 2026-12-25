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

type mockXrayRunner struct {
	mu           sync.Mutex
	testErr      error
	restartErrs  []error
	runningSeq   []bool
	running      bool
	version      string
	testCalls    int
	restartCalls int
	lastTestPath string
}

func (m *mockXrayRunner) TestConfig(_ context.Context, configPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.testCalls++
	m.lastTestPath = configPath
	return m.testErr
}

func (m *mockXrayRunner) Restart(_ context.Context) error {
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

func (m *mockXrayRunner) IsRunning(_ context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.runningSeq) > 0 {
		v := m.runningSeq[0]
		m.runningSeq = m.runningSeq[1:]
		return v, nil
	}
	return m.running, nil
}

func (m *mockXrayRunner) Version(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.version, nil
}

func sampleConfigV1() []byte {
	return []byte(`{"inbounds":[{"tag":"direct-v4","protocol":"vless","settings":{"clients":[{"id":"00000000-0000-4000-8000-000000000001","email":"alice@example.com"}]}},{"tag":"transit-v4","protocol":"vless","settings":{"clients":[{"id":"00000000-0000-4000-8000-000000000099","email":"egress-0"}]}}],"outbounds":[{"tag":"egress-0","protocol":"freedom"}]}`)
}

func sampleConfigV2() []byte {
	return []byte(`{"inbounds":[{"tag":"direct-v4","protocol":"vless","settings":{"clients":[{"id":"00000000-0000-4000-8000-000000000002","email":"bob@example.com"}]}},{"tag":"direct-v6","protocol":"vless","settings":{"clients":[]}}],"outbounds":[{"tag":"egress-0","protocol":"freedom"}]}`)
}

func TestXrayManagerApplyValidateAndRollback(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "xray-state")
	cfgPath := filepath.Join(dir, "config.json")
	lastGoodPath := filepath.Join(dir, "last-good.json")

	runner := &mockXrayRunner{
		running: true,
		version: "25.1.1",
	}

	var appliedUsers map[string][]proto.XrayUser
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
		OnConfigApplied: func(inbounds map[string][]proto.XrayUser) {
			appliedUsers = inbounds
		},
	})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, mgr.CoreType())
	caps := mgr.Capabilities()
	assert.True(t, caps.SupportsClientTermination)
	assert.True(t, caps.SupportsLiveUserSync)
	assert.True(t, caps.SupportsTrafficStats)
	assert.False(t, caps.SupportsGracefulReload)

	// Verify state directory was created with mode 0700.
	dirInfo, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

	ctx := context.Background()
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)

	// 1. Successful initial apply.
	resp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.True(t, resp.Applied)
	assert.False(t, resp.RolledBack)
	assert.Equal(t, CoreTypeXray, resp.CoreType)
	assert.Equal(t, hash1, resp.ConfigHash)
	assert.Equal(t, "25.1.1", resp.CoreVersion)
	assert.Equal(t, ".json", filepath.Ext(runner.lastTestPath))
	assert.True(t, strings.HasPrefix(filepath.Base(runner.lastTestPath), ".config.tmp-"))

	// Verify 0600 permissions on config.json and last-good.json.
	for _, p := range []string{cfgPath, lastGoodPath} {
		fi, statErr := os.Stat(p)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}

	// Verify OnConfigApplied captured non-transit users only.
	require.Len(t, appliedUsers["direct-v4"], 1)
	assert.Equal(t, "alice@example.com", appliedUsers["direct-v4"][0].Email)
	_, hasTransit := appliedUsers["transit-v4"]
	assert.False(t, hasTransit, "transit-v4 should not be tracked for live sync")

	st := mgr.Status(ctx)
	assert.Equal(t, CoreTypeXray, st.CoreType)
	assert.Equal(t, "25.1.1", st.CoreVersion)
	assert.Equal(t, hash1, st.ConfigHash)
	assert.True(t, st.CoreRunning)
	assert.Len(t, st.ActiveInbounds, 2)

	// GetConfig reads config + hash + metadata safely.
	gotCfg, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, string(cfg1), gotCfg.Config)
	assert.Equal(t, hash1, gotCfg.ConfigHash)
	assert.Equal(t, hash1, gotCfg.LastGoodHash)
	assert.Equal(t, []string{"direct-v4", "transit-v4"}, gotCfg.ActiveInbounds)

	// 2. Hash mismatch & invalid JSON fail closed before running xray -test.
	cfg2 := sampleConfigV2()
	hash2 := sha256Hex(cfg2)
	prevTestCalls := runner.testCalls

	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: strings.Repeat("0", 64),
	})
	require.ErrorIs(t, err, ErrInvalidXrayConfig)

	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       `["not-an-object"]`,
		ExpectedHash: sha256Hex([]byte(`["not-an-object"]`)),
	})
	require.ErrorIs(t, err, ErrInvalidXrayConfig)
	assert.Equal(t, prevTestCalls, runner.testCalls, "TestConfig must not run on invalid input")

	// CoreType mismatch fails closed before running xray -test.
	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeHAProxy,
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.ErrorIs(t, err, ErrCoreTypeMismatch)

	// 3. xray -test failure must leave active config untouched and clean temp file.
	runner.testErr = errors.New("bad outbound syntax")
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.False(t, resp.Applied)
	assert.False(t, resp.RolledBack)
	assert.Equal(t, hash1, resp.ConfigHash)
	_, statErr := os.Stat(runner.lastTestPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	onDisk, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg1), string(onDisk))
	runner.testErr = nil

	// 4. Post-swap Restart failure must auto-rollback to last-good.json and restart cleanly.
	runner.restartErrs = []error{errors.New("systemd unit failed"), nil}
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.False(t, resp.Applied)
	assert.True(t, resp.RolledBack)
	assert.Equal(t, hash1, resp.ConfigHash)
	onDisk, err = os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg1), string(onDisk))
	require.Len(t, appliedUsers["direct-v4"], 1)
	assert.Equal(t, "alice@example.com", appliedUsers["direct-v4"][0].Email)

	// 5. Post-swap IsRunning failure must auto-rollback to last-good.json.
	// HealthCheckAttempts=2: first 2 checks return false (apply fails), 3rd returns true (rollback healthy).
	runner.runningSeq = []bool{false, false, true}
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.False(t, resp.Applied)
	assert.True(t, resp.RolledBack)
	assert.Equal(t, hash1, resp.ConfigHash)
	onDisk, err = os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg1), string(onDisk))

	// 6. Successful v2 apply updates both config.json and last-good.json.
	runner.runningSeq = nil
	runner.running = true
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
	})
	require.NoError(t, err)
	assert.True(t, resp.Applied)
	assert.False(t, resp.RolledBack)
	assert.Equal(t, hash2, resp.ConfigHash)
	lastGoodOnDisk, err := os.ReadFile(lastGoodPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg2), string(lastGoodOnDisk))

	// 7. Rollback failure when last-good.json is missing returns Applied=false, RolledBack=false.
	freshDir := filepath.Join(t.TempDir(), "fresh-state")
	freshRunner := &mockXrayRunner{
		running:     false,
		restartErrs: []error{errors.New("initial start failed")},
		version:     "25.1.1",
	}
	freshMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(freshDir, "config.json"),
		Runner:              freshRunner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	noRbResp, err := freshMgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.False(t, noRbResp.Applied)
	assert.False(t, noRbResp.RolledBack)
	assert.Contains(t, noRbResp.Error, "rollback failed")
}

func TestXrayManagerValidateConfigAndReloadAndLiveInterfaces(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	runner := &mockXrayRunner{running: true, version: "25.4.0"}
	mockGRPC := &mockGRPCClient{
		traffic: []proto.UserTrafficDelta{
			{Email: "alice@example.com", UplinkBytes: 512, DownlinkBytes: 1024},
		},
	}

	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		Runner:              runner,
		GRPCClient:          mockGRPC,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	ctx := context.Background()
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)

	// ValidateConfig writes candidate to 0600 temp file, runs TestConfig, and always deletes temp file.
	valResp, err := mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{
		CoreType: CoreTypeXray,
		Config:   string(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, valResp.Valid)
	assert.Equal(t, CoreTypeXray, valResp.CoreType)
	assert.Equal(t, "25.4.0", valResp.CoreVersion)
	assert.Equal(t, hash1, valResp.ConfigHash)
	_, statErr := os.Stat(runner.lastTestPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Invalid TestConfig returns Valid=false and cleans temp file.
	runner.testErr = errors.New("invalid xray outbound")
	valBad, err := mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{Config: string(cfg1)})
	require.NoError(t, err)
	assert.False(t, valBad.Valid)
	assert.Contains(t, valBad.Error, "invalid xray outbound")
	_, statErr = os.Stat(runner.lastTestPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	runner.testErr = nil

	// Reload returns ErrUnsupportedCoreOperation.
	reloadResp, err := mgr.Reload(ctx)
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)
	assert.False(t, reloadResp.Restarted)
	assert.False(t, reloadResp.Reloaded)

	// LiveUserSyncer & TrafficCollector interface methods work directly on XrayManager.
	var liveSyncer LiveUserSyncer = mgr
	syncResp, err := liveSyncer.SyncUsers(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag:   "direct-v4",
			Users: []proto.XrayUser{{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com"}},
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, syncResp.Added)

	var collector TrafficCollector = mgr
	tm, err := collector.CollectTraffic(ctx)
	require.NoError(t, err)
	require.Len(t, tm.UserTraffic, 1)
	assert.Equal(t, int64(512), tm.UserTraffic[0].UplinkBytes)
	tm.Commit()

	tm2, err := collector.CollectTraffic(ctx)
	require.NoError(t, err)
	assert.Empty(t, tm2.UserTraffic)
}

func TestXrayManagerSymlinkRejection(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realTarget := filepath.Join(base, "real.json")
	require.NoError(t, os.WriteFile(realTarget, sampleConfigV1(), 0o600))

	runner := &mockXrayRunner{running: true, version: "25.1.1"}

	// Symlink at configPath rejected at init.
	symConfig := filepath.Join(base, "config-link.json")
	require.NoError(t, os.Symlink(realTarget, symConfig))
	_, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: symConfig,
		Runner:     runner,
	})
	require.ErrorIs(t, err, ErrSymlink)

	// Symlink in parent dir rejected.
	realDir := filepath.Join(base, "real-dir")
	require.NoError(t, os.Mkdir(realDir, 0o700))
	symDir := filepath.Join(base, "sym-dir")
	require.NoError(t, os.Symlink(realDir, symDir))
	_, err = NewXrayManager(XrayManagerConfig{
		ConfigPath: filepath.Join(symDir, "config.json"),
		Runner:     runner,
	})
	require.ErrorIs(t, err, ErrSymlink)

	// Symlink planted after init before ApplyConfig is rejected.
	safeDir := filepath.Join(base, "safe-dir")
	cfgPath := filepath.Join(safeDir, "config.json")
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: cfgPath,
		Runner:     runner,
	})
	require.NoError(t, err)
	require.NoError(t, os.Symlink(realTarget, cfgPath))
	cfg1 := sampleConfigV1()
	_, err = mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	require.ErrorIs(t, err, ErrSymlink)
}

func TestXrayManagerRestartAndExecRunnerValidation(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	okResp, err := mgr.Restart(context.Background(), proto.RestartCoreRequest{})
	require.NoError(t, err)
	assert.True(t, okResp.Restarted)
	assert.Equal(t, "25.2.0", okResp.CoreVersion)
	assert.Empty(t, okResp.Error)

	runner.restartErrs = []error{errors.New("restart failure")}
	failResp, err := mgr.Restart(context.Background(), proto.RestartCoreRequest{})
	require.NoError(t, err)
	assert.False(t, failResp.Restarted)
	assert.NotEmpty(t, failResp.Error)

	// ExecXrayRunner config validation rejects invalid binary tokens and parses version output.
	_, err = NewExecXrayRunner(ExecXrayRunnerConfig{XrayBin: "xray\n--bad"})
	require.ErrorIs(t, err, ErrInvalidRunnerConfig)
	assert.Equal(t, "25.1.1", parseXrayVersionOutput("Xray 25.1.1 (Xray, Penetrates Everything.)\nsecond line"))
}

func TestXrayManagerRestartResyncsUserSyncer(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	cfgPath := filepath.Join(dir, "config.json")
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	mockGRPC := &mockGRPCClient{}
	syncer, err := NewUserSyncer(mockGRPC)
	require.NoError(t, err)

	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
		OnConfigApplied:     syncer.ResetFromConfig,
	})
	require.NoError(t, err)

	ctx := context.Background()
	cfg1 := sampleConfigV1() // contains alice@example.com only in direct-v4
	applyResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)

	alice := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com"}
	bob := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"}
	desired := proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag:   "direct-v4",
			Users: []proto.XrayUser{alice, bob},
		}},
	}

	// Live sync adds bob on top of disk config (alice is unchanged).
	syncResp1, err := syncer.Sync(ctx, desired)
	require.NoError(t, err)
	assert.Equal(t, 1, syncResp1.Added)
	assert.Equal(t, 1, syncResp1.Unchanged)
	assert.Equal(t, 0, syncResp1.Removed)

	// Repeat sync before restart reports both unchanged.
	syncResp2, err := syncer.Sync(ctx, desired)
	require.NoError(t, err)
	assert.Equal(t, 0, syncResp2.Added)
	assert.Equal(t, 2, syncResp2.Unchanged)
	assert.Equal(t, 0, syncResp2.Removed)

	// Restart reloads config.json from disk (only alice), so UserSyncer cache must reset to disk state.
	restartResp, err := mgr.Restart(ctx, proto.RestartCoreRequest{})
	require.NoError(t, err)
	assert.True(t, restartResp.Restarted)
	assert.Empty(t, restartResp.Error)

	snap := syncer.Snapshot()
	assert.Len(t, snap["direct-v4"], 1)
	_, hasBob := snap["direct-v4"]["bob@example.com"]
	assert.False(t, hasBob, "stale live user bob remained in UserSyncer after Restart")

	// Subsequent Sync MUST re-add bob via gRPC instead of reporting Unchanged.
	beforeAdds := len(mockGRPC.added)
	syncResp3, err := syncer.Sync(ctx, desired)
	require.NoError(t, err)
	assert.Equal(t, 1, syncResp3.Added)
	assert.Equal(t, 1, syncResp3.Unchanged)
	assert.Equal(t, 0, syncResp3.Removed)
	assert.Len(t, mockGRPC.added, beforeAdds+1)

	// Restart fails closed if config.json permissions were broadened past 0600.
	require.NoError(t, os.Chmod(cfgPath, 0o644))
	badRestart, err := mgr.Restart(ctx, proto.RestartCoreRequest{})
	require.NoError(t, err)
	assert.False(t, badRestart.Restarted)
	assert.NotEmpty(t, badRestart.Error)
	_ = os.Chmod(cfgPath, 0o600)
}

func TestXrayManagerRejectsInsecureDirAndConfigPermissions(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	runner := &mockXrayRunner{running: true, version: "25.2.0"}

	// 1. Pre-existing 0755 leaf secret directory rejected by NewXrayManager and writeFileAtomic0600.
	looseDir := filepath.Join(base, "loose-xray")
	require.NoError(t, os.Mkdir(looseDir, 0o755))
	require.NoError(t, os.Chmod(looseDir, 0o755))
	_, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: filepath.Join(looseDir, "config.json"),
		Runner:     runner,
	})
	require.ErrorIs(t, err, ErrInsecurePermissions)
	require.ErrorIs(t, writeFileAtomic0600(filepath.Join(looseDir, "config.json"), sampleConfigV1()), ErrInsecurePermissions)

	// 2. Pre-existing config.json with permissions looser than 0600 rejected by NewXrayManager.
	strictDir := filepath.Join(base, "strict-xray")
	require.NoError(t, os.Mkdir(strictDir, 0o700))
	cfgPath := filepath.Join(strictDir, "config.json")
	require.NoError(t, os.WriteFile(cfgPath, sampleConfigV1(), 0o600))

	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		require.NoError(t, os.Chmod(cfgPath, badMode))
		_, err := NewXrayManager(XrayManagerConfig{
			ConfigPath: cfgPath,
			Runner:     runner,
		})
		require.ErrorIs(t, err, ErrInsecurePermissions, "config mode %04o", badMode)
	}

	// 0400 and 0600 config.json inside 0700 dir are accepted.
	for _, goodMode := range []os.FileMode{0o400, 0o600} {
		require.NoError(t, os.Chmod(cfgPath, goodMode))
		_, err := NewXrayManager(XrayManagerConfig{
			ConfigPath: cfgPath,
			Runner:     runner,
		})
		require.NoError(t, err, "config mode %04o", goodMode)
	}
}

func TestXrayManagerStrictPermissionsAndSecurity(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	ctx := context.Background()

	// 1. Strict 0700 mode rejects 0750 dir and 0755 dir.
	for _, badDirMode := range []os.FileMode{0o750, 0o755, 0o751, 0o770, 0o775} {
		badDir := filepath.Join(base, "bad-dir-"+badDirMode.String())
		require.NoError(t, os.Mkdir(badDir, 0o700))
		require.NoError(t, os.Chmod(badDir, badDirMode))
		_, err := NewXrayManager(XrayManagerConfig{
			ConfigPath: filepath.Join(badDir, "config.json"),
			Runner:     runner,
		})
		require.ErrorIs(t, err, ErrInsecurePermissions, "dir mode %04o", badDirMode)
	}

	// 2. Creates missing dir with 0700 and writes config.json & last-good.json as 0600.
	newDir := filepath.Join(base, "new-xray")
	cfgPath := filepath.Join(newDir, "config.json")
	lastGoodPath := filepath.Join(newDir, "last-good.json")
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	fiDir, err := os.Stat(newDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), fiDir.Mode().Perm())

	cfg1 := sampleConfigV1()
	resp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	require.NoError(t, err)
	assert.True(t, resp.Applied)
	for _, p := range []string{cfgPath, lastGoodPath} {
		fi, statErr := os.Stat(p)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}

	// Rollback preserves 0600 permissions on config.json.
	runner.restartErrs = []error{errors.New("boom"), nil}
	cfg2 := sampleConfigV2()
	rbResp, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: sha256Hex(cfg2),
	})
	require.NoError(t, err)
	assert.True(t, rbResp.RolledBack)
	fiCfg, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fiCfg.Mode().Perm())

	// 3. Group/world readable or exec file modes are ALWAYS rejected.
	for _, badFileMode := range []os.FileMode{0o640, 0o644, 0o641, 0o660, 0o650, 0o740, 0o750} {
		require.NoError(t, os.Chmod(cfgPath, badFileMode))
		_, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:   cfgPath,
			LastGoodPath: lastGoodPath,
			Runner:       runner,
		})
		require.ErrorIs(t, err, ErrInsecurePermissions, "file mode %04o", badFileMode)
	}
	_ = os.Chmod(cfgPath, 0o600)

	// 4. Symlinks are ALWAYS rejected.
	symCfg := filepath.Join(newDir, "sym-config.json")
	require.NoError(t, os.Symlink(cfgPath, symCfg))
	_, err = NewXrayManager(XrayManagerConfig{
		ConfigPath: symCfg,
		Runner:     runner,
	})
	require.ErrorIs(t, err, ErrSymlink)
}

func TestXrayManagerApplyConfigNoRestart(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "xray-norestart")
	cfgPath := filepath.Join(dir, "config.json")
	lastGoodPath := filepath.Join(dir, "last-good.json")

	runner := &mockXrayRunner{running: true, version: "25.3.0"}
	callbackCount := 0
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
		OnConfigApplied: func(map[string][]proto.XrayUser) {
			callbackCount++
		},
	})
	require.NoError(t, err)

	ctx := context.Background()
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)

	// 1. Initial full apply restarts once and fires OnConfigApplied.
	resp1, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.True(t, resp1.Applied)
	assert.Equal(t, 1, runner.restartCalls)
	assert.Equal(t, 1, callbackCount)

	// 2. NoRestart apply validates via TestConfig, swaps config.json & last-good.json,
	// updates Status(), does NOT restart Xray, and does NOT invoke OnConfigApplied.
	cfg2 := sampleConfigV2()
	hash2 := sha256Hex(cfg2)
	prevTests := runner.testCalls
	resp2, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg2),
		ExpectedHash: hash2,
		NoRestart:    true,
	})
	require.NoError(t, err)
	assert.True(t, resp2.Applied)
	assert.False(t, resp2.RolledBack)
	assert.Equal(t, hash2, resp2.ConfigHash)
	assert.Equal(t, prevTests+1, runner.testCalls)
	assert.Equal(t, 1, runner.restartCalls)
	assert.Equal(t, 1, callbackCount)

	for _, p := range []string{cfgPath, lastGoodPath} {
		data, rerr := os.ReadFile(p)
		require.NoError(t, rerr)
		assert.Equal(t, string(cfg2), string(data))
		fi, serr := os.Stat(p)
		require.NoError(t, serr)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}
	st := mgr.Status(ctx)
	assert.Equal(t, hash2, st.ConfigHash)
	assert.Equal(t, []string{"direct-v4", "direct-v6"}, st.ActiveInbounds)

	// 3. TestConfig rejection on NoRestart leaves config.json, last-good.json, and hash untouched.
	runner.testErr = errors.New("bad syntax")
	respBadTest, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
		NoRestart:    true,
	})
	require.NoError(t, err)
	assert.False(t, respBadTest.Applied)
	assert.Equal(t, hash2, respBadTest.ConfigHash)
	onDisk, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg2), string(onDisk))
	runner.testErr = nil

	// 4. When Xray is NOT running, NoRestart fails closed without touching disk or running TestConfig.
	runner.running = false
	prevTests = runner.testCalls
	respStopped, err := mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{
		Config:       string(cfg1),
		ExpectedHash: hash1,
		NoRestart:    true,
	})
	require.NoError(t, err)
	assert.False(t, respStopped.Applied)
	assert.False(t, respStopped.RolledBack)
	assert.Equal(t, hash2, respStopped.ConfigHash)
	assert.NotEmpty(t, respStopped.Error)
	assert.Equal(t, prevTests, runner.testCalls)
	assert.Equal(t, 1, runner.restartCalls)
	onDisk, err = os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(cfg2), string(onDisk))
}

func TestBuildRandomTempPathPreservesExtension(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	pJSON, err := buildRandomTempPath(dir, "config.json")
	require.NoError(t, err)
	assert.Equal(t, ".json", filepath.Ext(pJSON))
	assert.True(t, strings.HasPrefix(filepath.Base(pJSON), ".config.tmp-"))

	pNoExt, err := buildRandomTempPath(dir, "config")
	require.NoError(t, err)
	assert.False(t, strings.HasSuffix(pNoExt, ".json"))
	assert.True(t, strings.HasPrefix(filepath.Base(pNoExt), ".config.tmp-"))
	assert.Len(t, strings.TrimPrefix(filepath.Base(pNoExt), ".config.tmp-"), 24)

	pEmpty, err := buildRandomTempPath(dir, ".")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(filepath.Base(pEmpty), ".file.tmp-"))
}

func TestXrayManagerReadinessGateAndRollbackOnGRPCFailure(t *testing.T) {
	t.Parallel()
	t.Run("ApplyConfig waits for ReadinessCheck before succeeding", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "state")
		cfgPath := filepath.Join(dir, "config.json")
		runner := &mockXrayRunner{running: true, version: "25.2.0"}

		var mu sync.Mutex
		readinessCalls := 0
		mgr, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:          cfgPath,
			Runner:              runner,
			HealthCheckInterval: time.Millisecond,
			ReadinessTimeout:    2 * time.Second,
			ReadinessCheck: func(_ context.Context) error {
				mu.Lock()
				defer mu.Unlock()
				readinessCalls++
				if readinessCalls < 3 {
					return errors.New("rpc error: code = Unavailable desc = connection refused")
				}
				return nil
			},
		})
		require.NoError(t, err)

		cfg1 := sampleConfigV1()
		hash1 := sha256Hex(cfg1)
		resp, err := mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
			Config:       string(cfg1),
			ExpectedHash: hash1,
		})
		require.NoError(t, err)
		assert.True(t, resp.Applied)
		assert.False(t, resp.RolledBack)
		assert.Equal(t, hash1, resp.ConfigHash)

		mu.Lock()
		gotCalls := readinessCalls
		mu.Unlock()
		assert.Equal(t, 3, gotCalls)
	})

	t.Run("ApplyConfig rolls back fail-closed when gRPC readiness never succeeds", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "state")
		cfgPath := filepath.Join(dir, "config.json")
		runner := &mockXrayRunner{running: true, version: "25.2.0"}

		var mu sync.Mutex
		failGRPCOnConfig := ""
		var appliedUsers []map[string][]proto.XrayUser

		mgr, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:          cfgPath,
			Runner:              runner,
			HealthCheckInterval: 5 * time.Millisecond,
			ReadinessTimeout:    40 * time.Millisecond,
			ReadinessCheck: func(_ context.Context) error {
				data, rerr := os.ReadFile(cfgPath)
				if rerr != nil {
					return rerr
				}
				mu.Lock()
				badHash := failGRPCOnConfig
				mu.Unlock()
				if badHash != "" && sha256Hex(data) == badHash {
					return errors.New("rpc error: code = Unavailable desc = transport error")
				}
				return nil
			},
			OnConfigApplied: func(inbounds map[string][]proto.XrayUser) {
				mu.Lock()
				appliedUsers = append(appliedUsers, inbounds)
				mu.Unlock()
			},
		})
		require.NoError(t, err)

		cfg1 := sampleConfigV1()
		hash1 := sha256Hex(cfg1)
		resp1, err := mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
			Config:       string(cfg1),
			ExpectedHash: hash1,
		})
		require.NoError(t, err)
		require.True(t, resp1.Applied)

		cfg2 := sampleConfigV2()
		hash2 := sha256Hex(cfg2)
		mu.Lock()
		failGRPCOnConfig = hash2
		mu.Unlock()

		resp2, err := mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
			Config:       string(cfg2),
			ExpectedHash: hash2,
		})
		require.NoError(t, err)
		assert.False(t, resp2.Applied)
		assert.True(t, resp2.RolledBack)
		assert.Equal(t, hash1, resp2.ConfigHash)
		assert.Contains(t, resp2.Error, "xray grpc api not ready")

		onDisk, err := os.ReadFile(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, string(cfg1), string(onDisk))

		mu.Lock()
		require.Len(t, appliedUsers, 2, "rollback must restore OnConfigApplied baseline")
		assert.Len(t, appliedUsers[1]["direct-v4"], 1)
		assert.Equal(t, "alice@example.com", appliedUsers[1]["direct-v4"][0].Email)
		mu.Unlock()
	})

	t.Run("Restart fails closed when gRPC readiness fails and succeeds once ready", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "state")
		cfgPath := filepath.Join(dir, "config.json")
		runner := &mockXrayRunner{running: true, version: "25.2.0"}

		var mu sync.Mutex
		failReadiness := true
		readinessCalls := 0
		mgr, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:          cfgPath,
			Runner:              runner,
			HealthCheckInterval: 5 * time.Millisecond,
			ReadinessTimeout:    35 * time.Millisecond,
			ReadinessCheck: func(_ context.Context) error {
				mu.Lock()
				defer mu.Unlock()
				readinessCalls++
				if failReadiness {
					return errors.New("rpc error: code = Unavailable desc = connection refused")
				}
				return nil
			},
		})
		require.NoError(t, err)

		failResp, err := mgr.Restart(context.Background(), proto.RestartCoreRequest{})
		require.NoError(t, err)
		assert.False(t, failResp.Restarted)
		assert.Contains(t, failResp.Error, "xray grpc api not ready")

		mu.Lock()
		failReadiness = false
		readinessCalls = 0
		mu.Unlock()

		okResp, err := mgr.Restart(context.Background(), proto.RestartCoreRequest{})
		require.NoError(t, err)
		assert.True(t, okResp.Restarted)
		assert.Empty(t, okResp.Error)

		mu.Lock()
		assert.Equal(t, 1, readinessCalls)
		mu.Unlock()
	})
}

func TestXrayManagerAndGRPCSupportPayloadsOver4MiB(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "xray-large")
	cfgPath := filepath.Join(dir, "config.json")
	runner := &mockXrayRunner{running: true, version: "25.4.0"}
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	// >4 MiB Xray config ApplyConfig + reload via NewXrayManager (loadPreexistingConfig & InitialUsers).
	largeCfg := `{"pad":"` + strings.Repeat("x", (5<<20)+64) + `","inbounds":[{"tag":"client","protocol":"vless","settings":{"clients":[{"id":"00000000-0000-4000-8000-000000000001","email":"alice@example.com"}]}}],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`
	hash := sha256Hex([]byte(largeCfg))
	resp, err := mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeXray,
		Config:       largeCfg,
		ExpectedHash: hash,
	})
	require.NoError(t, err)
	assert.True(t, resp.Applied)
	assert.Equal(t, hash, resp.ConfigHash)

	reloaded, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	assert.Equal(t, hash, reloaded.Status(context.Background()).ConfigHash)
	initUsers := reloaded.InitialUsers()
	require.Len(t, initUsers["client"], 1)
	assert.Equal(t, "alice@example.com", initUsers["client"][0].Email)

	// >4 MiB h2cgrpc response decoded via XrayGRPCClient.QueryUserTraffic.
	const statCount = 120000
	bigStats := make([]xrayStat, 0, statCount)
	pad := strings.Repeat("u", 40)
	for i := range statCount {
		bigStats = append(bigStats, xrayStat{
			Name:  "user>>>" + pad + "@example.com>>>traffic>>>uplink",
			Value: int64(i + 1),
		})
	}
	encodedStats := encodeQueryStatsResponse(bigStats)
	require.Greater(t, int64(len(encodedStats)), proto.DefaultMaxBodyBytes)
	addr := startFakeH2CGRPCServer(t, map[string]fakeGRPCUnaryFunc{
		grpcMethodQueryStats: func(_ context.Context, _ []byte) ([]byte, error) {
			return encodedStats, nil
		},
	})
	grpcClient, err := NewXrayGRPCClient(addr)
	require.NoError(t, err)
	defer func() { _ = grpcClient.Close() }()

	totals, err := grpcClient.QueryUserTraffic(context.Background(), false)
	require.NoError(t, err)
	require.Len(t, totals, 1)
	assert.Equal(t, pad+"@example.com", totals[0].Email)
	assert.Equal(t, int64(statCount*(statCount+1)/2), totals[0].UplinkBytes)
}
