package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}

	// Verify state directory was created with mode 0700.
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("dir mode = %04o, want 0700", perm)
	}

	ctx := context.Background()
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)

	// 1. Successful initial apply.
	resp, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
	})
	if err != nil {
		t.Fatalf("ApplyConfig v1: %v", err)
	}
	if !resp.Applied || resp.RolledBack || resp.ConfigHash != hash1 || resp.XrayVersion != "25.1.1" {
		t.Fatalf("unexpected apply v1 resp: %+v", resp)
	}

	// Verify 0600 permissions on config.json and last-good.json.
	for _, p := range []string{cfgPath, lastGoodPath} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %04o, want 0600", p, fi.Mode().Perm())
		}
	}

	// Verify OnConfigApplied captured non-transit users only.
	if len(appliedUsers["direct-v4"]) != 1 || appliedUsers["direct-v4"][0].Email != "alice@example.com" {
		t.Fatalf("unexpected appliedUsers: %+v", appliedUsers)
	}
	if _, hasTransit := appliedUsers["transit-v4"]; hasTransit {
		t.Fatalf("transit-v4 should not be tracked for live sync")
	}

	st := mgr.Status(ctx)
	if st.ConfigHash != hash1 || !st.XrayRunning || len(st.ActiveInbounds) != 2 {
		t.Fatalf("unexpected status after v1: %+v", st)
	}

	// 2. Hash mismatch & invalid JSON fail closed before running xray -test.
	cfg2 := sampleConfigV2()
	hash2 := sha256Hex(cfg2)
	prevTestCalls := runner.testCalls

	if _, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: strings.Repeat("0", 64),
	}); !errors.Is(err, ErrInvalidXrayConfig) {
		t.Fatalf("expected ErrInvalidXrayConfig on hash mismatch, got %v", err)
	}
	if _, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(`["not-an-object"]`),
		ExpectedHash: sha256Hex([]byte(`["not-an-object"]`)),
	}); !errors.Is(err, ErrInvalidXrayConfig) {
		t.Fatalf("expected ErrInvalidXrayConfig on JSON array, got %v", err)
	}
	if runner.testCalls != prevTestCalls {
		t.Fatalf("TestConfig must not run on invalid input")
	}

	// 3. xray -test failure must leave active config untouched and clean temp file.
	runner.testErr = errors.New("bad outbound syntax")
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: hash2,
	})
	if err != nil {
		t.Fatalf("ApplyConfig test-fail unexpected err: %v", err)
	}
	if resp.Applied || resp.RolledBack || resp.ConfigHash != hash1 {
		t.Fatalf("unexpected resp on test failure: %+v", resp)
	}
	if _, statErr := os.Stat(runner.lastTestPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("temp config file was not cleaned up: %s", runner.lastTestPath)
	}
	onDisk, err := os.ReadFile(cfgPath)
	if err != nil || string(onDisk) != string(cfg1) {
		t.Fatalf("active config changed despite TestConfig failure")
	}
	runner.testErr = nil

	// 4. Post-swap Restart failure must auto-rollback to last-good.json and restart cleanly.
	runner.restartErrs = []error{errors.New("systemd unit failed"), nil}
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: hash2,
	})
	if err != nil {
		t.Fatalf("ApplyConfig restart-fail unexpected err: %v", err)
	}
	if resp.Applied || !resp.RolledBack || resp.ConfigHash != hash1 {
		t.Fatalf("expected RolledBack=true with hash1, got %+v", resp)
	}
	onDisk, err = os.ReadFile(cfgPath)
	if err != nil || string(onDisk) != string(cfg1) {
		t.Fatalf("active config was not restored to last-good.json after restart failure")
	}
	if len(appliedUsers["direct-v4"]) != 1 || appliedUsers["direct-v4"][0].Email != "alice@example.com" {
		t.Fatalf("OnConfigApplied did not restore v1 users on rollback: %+v", appliedUsers)
	}

	// 5. Post-swap IsRunning failure must auto-rollback to last-good.json.
	// HealthCheckAttempts=2: first 2 checks return false (apply fails), 3rd returns true (rollback healthy).
	runner.runningSeq = []bool{false, false, true}
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: hash2,
	})
	if err != nil {
		t.Fatalf("ApplyConfig health-fail unexpected err: %v", err)
	}
	if resp.Applied || !resp.RolledBack || resp.ConfigHash != hash1 {
		t.Fatalf("expected RolledBack=true after health failure, got %+v", resp)
	}
	onDisk, err = os.ReadFile(cfgPath)
	if err != nil || string(onDisk) != string(cfg1) {
		t.Fatalf("active config was not restored after health failure")
	}

	// 6. Successful v2 apply updates both config.json and last-good.json.
	runner.runningSeq = nil
	runner.running = true
	resp, err = mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: hash2,
	})
	if err != nil {
		t.Fatalf("ApplyConfig v2: %v", err)
	}
	if !resp.Applied || resp.RolledBack || resp.ConfigHash != hash2 {
		t.Fatalf("unexpected v2 apply resp: %+v", resp)
	}
	lastGoodOnDisk, err := os.ReadFile(lastGoodPath)
	if err != nil || string(lastGoodOnDisk) != string(cfg2) {
		t.Fatalf("last-good.json was not updated on successful apply")
	}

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
	if err != nil {
		t.Fatalf("NewXrayManager fresh: %v", err)
	}
	noRbResp, err := freshMgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
	})
	if err != nil {
		t.Fatalf("ApplyConfig fresh unexpected err: %v", err)
	}
	if noRbResp.Applied || noRbResp.RolledBack || !strings.Contains(noRbResp.Error, "rollback failed") {
		t.Fatalf("expected Applied=false RolledBack=false on missing last-good, got %+v", noRbResp)
	}
}

func TestXrayManagerSymlinkRejection(t *testing.T) {
	base := t.TempDir()
	realTarget := filepath.Join(base, "real.json")
	if err := os.WriteFile(realTarget, sampleConfigV1(), 0o600); err != nil {
		t.Fatalf("write real target: %v", err)
	}

	runner := &mockXrayRunner{running: true, version: "25.1.1"}

	// Symlink at configPath rejected at init.
	symConfig := filepath.Join(base, "config-link.json")
	if err := os.Symlink(realTarget, symConfig); err != nil {
		t.Fatalf("symlink config: %v", err)
	}
	if _, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: symConfig,
		Runner:     runner,
	}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink for symlink configPath, got %v", err)
	}

	// Symlink in parent dir rejected.
	realDir := filepath.Join(base, "real-dir")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	symDir := filepath.Join(base, "sym-dir")
	if err := os.Symlink(realDir, symDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if _, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: filepath.Join(symDir, "config.json"),
		Runner:     runner,
	}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink for symlink parent dir, got %v", err)
	}

	// Symlink planted after init before ApplyConfig is rejected.
	safeDir := filepath.Join(base, "safe-dir")
	cfgPath := filepath.Join(safeDir, "config.json")
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: cfgPath,
		Runner:     runner,
	})
	if err != nil {
		t.Fatalf("NewXrayManager safe: %v", err)
	}
	if err := os.Symlink(realTarget, cfgPath); err != nil {
		t.Fatalf("plant symlink: %v", err)
	}
	cfg1 := sampleConfigV1()
	if _, err := mgr.ApplyConfig(context.Background(), proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink on planted symlink, got %v", err)
	}
}

func TestXrayManagerRestartAndExecRunnerValidation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}

	okResp := mgr.Restart(context.Background())
	if !okResp.Restarted || okResp.XrayVersion != "25.2.0" || okResp.Error != "" {
		t.Fatalf("unexpected restart ok resp: %+v", okResp)
	}

	runner.restartErrs = []error{errors.New("restart failure")}
	failResp := mgr.Restart(context.Background())
	if failResp.Restarted || failResp.Error == "" {
		t.Fatalf("expected restart failure response, got %+v", failResp)
	}

	// ExecXrayRunner config validation rejects injection-like service names.
	if _, err := NewExecXrayRunner(ExecXrayRunnerConfig{ServiceName: "-bad"}); !errors.Is(err, ErrInvalidRunnerConfig) {
		t.Fatalf("expected ErrInvalidRunnerConfig for dash-prefixed service, got %v", err)
	}
	if _, err := NewExecXrayRunner(ExecXrayRunnerConfig{ServiceName: "xray;id"}); !errors.Is(err, ErrInvalidRunnerConfig) {
		t.Fatalf("expected ErrInvalidRunnerConfig for shell metachar service, got %v", err)
	}
	if got := parseXrayVersionOutput("Xray 25.1.1 (Xray, Penetrates Everything.)\nsecond line"); got != "25.1.1" {
		t.Fatalf("parseXrayVersionOutput = %q, want 25.1.1", got)
	}
}

func TestXrayManagerRestartResyncsUserSyncer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	cfgPath := filepath.Join(dir, "config.json")
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	mockGRPC := &mockGRPCClient{}
	syncer, err := NewUserSyncer(mockGRPC)
	if err != nil {
		t.Fatalf("NewUserSyncer: %v", err)
	}

	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
		OnConfigApplied:     syncer.ResetFromConfig,
	})
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}

	ctx := context.Background()
	cfg1 := sampleConfigV1() // contains alice@example.com only in direct-v4
	applyResp, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	if err != nil || !applyResp.Applied {
		t.Fatalf("ApplyConfig v1 failed: resp=%+v err=%v", applyResp, err)
	}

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
	if err != nil || syncResp1.Added != 1 || syncResp1.Unchanged != 1 || syncResp1.Removed != 0 {
		t.Fatalf("initial Sync = (%+v, %v), want Added=1 Unchanged=1", syncResp1, err)
	}
	// Repeat sync before restart reports both unchanged.
	syncResp2, err := syncer.Sync(ctx, desired)
	if err != nil || syncResp2.Added != 0 || syncResp2.Unchanged != 2 || syncResp2.Removed != 0 {
		t.Fatalf("pre-restart Sync = (%+v, %v), want Added=0 Unchanged=2", syncResp2, err)
	}

	// Restart reloads config.json from disk (only alice), so UserSyncer cache must reset to disk state.
	restartResp := mgr.Restart(ctx)
	if !restartResp.Restarted || restartResp.Error != "" {
		t.Fatalf("Restart failed: %+v", restartResp)
	}
	snap := syncer.Snapshot()
	if len(snap["direct-v4"]) != 1 {
		t.Fatalf("UserSyncer snapshot after Restart = %+v, want only alice from disk config", snap)
	}
	if _, hasBob := snap["direct-v4"]["bob@example.com"]; hasBob {
		t.Fatalf("stale live user bob remained in UserSyncer after Restart")
	}

	// Subsequent Sync MUST re-add bob via gRPC instead of reporting Unchanged.
	beforeAdds := len(mockGRPC.added)
	syncResp3, err := syncer.Sync(ctx, desired)
	if err != nil || syncResp3.Added != 1 || syncResp3.Unchanged != 1 || syncResp3.Removed != 0 {
		t.Fatalf("post-restart Sync = (%+v, %v), want Added=1 Unchanged=1", syncResp3, err)
	}
	if len(mockGRPC.added) != beforeAdds+1 {
		t.Fatalf("expected AddUser RPC for bob after Restart, added=%v", mockGRPC.added)
	}

	// Restart fails closed if config.json permissions were broadened past 0600.
	if err := os.Chmod(cfgPath, 0o644); err != nil {
		t.Fatalf("chmod 0644: %v", err)
	}
	badRestart := mgr.Restart(ctx)
	if badRestart.Restarted || badRestart.Error == "" {
		t.Fatalf("expected Restart to fail closed on 0644 config.json, got %+v", badRestart)
	}
	_ = os.Chmod(cfgPath, 0o600)
}

func TestXrayManagerRejectsInsecureDirAndConfigPermissions(t *testing.T) {
	base := t.TempDir()
	runner := &mockXrayRunner{running: true, version: "25.2.0"}

	// 1. Pre-existing 0755 leaf secret directory rejected by NewXrayManager and writeFileAtomic0600.
	looseDir := filepath.Join(base, "loose-xray")
	if err := os.Mkdir(looseDir, 0o755); err != nil {
		t.Fatalf("mkdir loose: %v", err)
	}
	if err := os.Chmod(looseDir, 0o755); err != nil {
		t.Fatalf("chmod loose: %v", err)
	}
	if _, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: filepath.Join(looseDir, "config.json"),
		Runner:     runner,
	}); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("NewXrayManager(0755 dir) err = %v, want ErrInsecurePermissions", err)
	}
	if err := writeFileAtomic0600(filepath.Join(looseDir, "config.json"), sampleConfigV1()); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("writeFileAtomic0600(0755 dir) err = %v, want ErrInsecurePermissions", err)
	}

	// 2. Pre-existing config.json with permissions looser than 0600 rejected by NewXrayManager.
	strictDir := filepath.Join(base, "strict-xray")
	if err := os.Mkdir(strictDir, 0o700); err != nil {
		t.Fatalf("mkdir strict: %v", err)
	}
	cfgPath := filepath.Join(strictDir, "config.json")
	if err := os.WriteFile(cfgPath, sampleConfigV1(), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		if err := os.Chmod(cfgPath, badMode); err != nil {
			t.Fatalf("chmod %04o: %v", badMode, err)
		}
		if _, err := NewXrayManager(XrayManagerConfig{
			ConfigPath: cfgPath,
			Runner:     runner,
		}); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("NewXrayManager(config mode %04o) err = %v, want ErrInsecurePermissions", badMode, err)
		}
	}

	// 0400 and 0600 config.json inside 0700 dir are accepted.
	for _, goodMode := range []os.FileMode{0o400, 0o600} {
		if err := os.Chmod(cfgPath, goodMode); err != nil {
			t.Fatalf("chmod %04o: %v", goodMode, err)
		}
		if _, err := NewXrayManager(XrayManagerConfig{
			ConfigPath: cfgPath,
			Runner:     runner,
		}); err != nil {
			t.Fatalf("NewXrayManager(config mode %04o) unexpected err: %v", goodMode, err)
		}
	}
}

func TestXrayManagerAllowGroupReadPermissionsAndSecurity(t *testing.T) {
	base := t.TempDir()
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	ctx := context.Background()

	// 1. Default strict mode (AllowGroupRead=false) rejects 0750 dir and 0640 file.
	groupDir := filepath.Join(base, "group-dir")
	if err := os.Mkdir(groupDir, 0o750); err != nil {
		t.Fatalf("mkdir group-dir: %v", err)
	}
	if err := os.Chmod(groupDir, 0o750); err != nil {
		t.Fatalf("chmod 0750: %v", err)
	}
	if _, err := NewXrayManager(XrayManagerConfig{
		ConfigPath: filepath.Join(groupDir, "config.json"),
		Runner:     runner,
	}); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("default strict mode should reject 0750 dir, got %v", err)
	}

	// 2. AllowGroupRead=true creates missing dir with 0750 and writes config.json & last-good.json as 0640.
	newGroupDir := filepath.Join(base, "new-group-xray")
	cfgPath := filepath.Join(newGroupDir, "config.json")
	lastGoodPath := filepath.Join(newGroupDir, "last-good.json")
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		AllowGroupRead:      true,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewXrayManager(AllowGroupRead=true): %v", err)
	}
	if fi, err := os.Stat(newGroupDir); err != nil || fi.Mode().Perm() != 0o750 {
		t.Fatalf("new group dir mode = %04o (err=%v), want 0750", fi.Mode().Perm(), err)
	}

	cfg1 := sampleConfigV1()
	resp, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	if err != nil || !resp.Applied {
		t.Fatalf("ApplyConfig(AllowGroupRead=true) = (%+v, %v)", resp, err)
	}
	for _, p := range []string{cfgPath, lastGoodPath} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if fi.Mode().Perm() != 0o640 {
			t.Fatalf("%s mode = %04o, want 0640", p, fi.Mode().Perm())
		}
	}

	// Reload and Restart succeed on 0750 dir / 0640 file.
	reloaded, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          cfgPath,
		LastGoodPath:        lastGoodPath,
		AllowGroupRead:      true,
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("reload AllowGroupRead manager: %v", err)
	}
	if users := reloaded.InitialUsers(); len(users["direct-v4"]) != 1 {
		t.Fatalf("InitialUsers(0640) = %+v, want alice", users)
	}
	if rb := reloaded.Restart(ctx); !rb.Restarted {
		t.Fatalf("Restart(0640) failed: %+v", rb)
	}

	// Rollback preserves 0640 permissions on config.json.
	runner.restartErrs = []error{errors.New("boom"), nil}
	cfg2 := sampleConfigV2()
	rbResp, err := reloaded.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: sha256Hex(cfg2),
	})
	if err != nil || !rbResp.RolledBack {
		t.Fatalf("expected rollback under AllowGroupRead, got (%+v, %v)", rbResp, err)
	}
	if fi, err := os.Stat(cfgPath); err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("rolled-back config.json mode = %04o (err=%v), want 0640", fi.Mode().Perm(), err)
	}

	// 3. Even with AllowGroupRead=true, world bits (0o007) and group-write/exec are ALWAYS rejected.
	for _, badFileMode := range []os.FileMode{0o644, 0o641, 0o660, 0o650, 0o740, 0o750} {
		if err := os.Chmod(cfgPath, badFileMode); err != nil {
			t.Fatalf("chmod file %04o: %v", badFileMode, err)
		}
		if _, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:     cfgPath,
			LastGoodPath:   lastGoodPath,
			AllowGroupRead: true,
			Runner:         runner,
		}); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("AllowGroupRead should reject file mode %04o, got %v", badFileMode, err)
		}
	}
	_ = os.Chmod(cfgPath, 0o640)

	for _, badDirMode := range []os.FileMode{0o755, 0o751, 0o770, 0o775} {
		badDir := filepath.Join(base, "bad-dir-"+badDirMode.String())
		if err := os.Mkdir(badDir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Chmod(badDir, badDirMode); err != nil {
			t.Fatalf("chmod dir %04o: %v", badDirMode, err)
		}
		if _, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:     filepath.Join(badDir, "config.json"),
			AllowGroupRead: true,
			Runner:         runner,
		}); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("AllowGroupRead should reject dir mode %04o, got %v", badDirMode, err)
		}
	}

	// 4. Symlinks are ALWAYS rejected even when AllowGroupRead=true.
	symCfg := filepath.Join(newGroupDir, "sym-config.json")
	if err := os.Symlink(cfgPath, symCfg); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:     symCfg,
		AllowGroupRead: true,
		Runner:         runner,
	}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("AllowGroupRead must still reject symlink config, got %v", err)
	}
}

func TestParseSystemdInstanceIDAndExecRunnerInstanceID(t *testing.T) {
	active := "InvocationID=abcd1234\nMainPID=4242\nExecMainStartTimestampMonotonic=987654321\n"
	if got := parseSystemdInstanceID(active); got != "abcd1234:4242:987654321" {
		t.Fatalf("parseSystemdInstanceID(active) = %q, want abcd1234:4242:987654321", got)
	}
	stopped := "InvocationID=abcd1234\nMainPID=0\nExecMainStartTimestampMonotonic=987654321\n"
	if got := parseSystemdInstanceID(stopped); got != "" {
		t.Fatalf("parseSystemdInstanceID(stopped) = %q, want empty", got)
	}

	// Exercise ExecXrayRunner.InstanceID against a tiny local mock script.
	scriptPath := filepath.Join(t.TempDir(), "fake-systemctl.sh")
	script := "#!/bin/sh\necho 'InvocationID=inv-42'\necho 'MainPID=1337'\necho 'ExecMainStartTimestampMonotonic=777'\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake systemctl: %v", err)
	}
	runner, err := NewExecXrayRunner(ExecXrayRunnerConfig{
		XrayBin:      "true",
		SystemctlBin: scriptPath,
		ServiceName:  "xray",
	})
	if err != nil {
		t.Fatalf("NewExecXrayRunner: %v", err)
	}
	id, err := runner.InstanceID(context.Background())
	if err != nil {
		t.Fatalf("InstanceID: %v", err)
	}
	if id != "inv-42:1337:777" {
		t.Fatalf("InstanceID = %q, want inv-42:1337:777", id)
	}
}

func TestXrayManagerApplyConfigNoRestart(t *testing.T) {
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
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}

	ctx := context.Background()
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)

	// 1. Initial full apply restarts once and fires OnConfigApplied.
	resp1, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
	})
	if err != nil || !resp1.Applied {
		t.Fatalf("initial ApplyConfig = (%+v, %v)", resp1, err)
	}
	if runner.restartCalls != 1 || callbackCount != 1 {
		t.Fatalf("initial apply restarts=%d callbacks=%d, want 1/1", runner.restartCalls, callbackCount)
	}

	// 2. NoRestart apply validates via TestConfig, swaps config.json & last-good.json,
	// updates Status(), does NOT restart Xray, and does NOT invoke OnConfigApplied.
	cfg2 := sampleConfigV2()
	hash2 := sha256Hex(cfg2)
	prevTests := runner.testCalls
	resp2, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: hash2,
		NoRestart:    true,
	})
	if err != nil || !resp2.Applied || resp2.RolledBack || resp2.ConfigHash != hash2 {
		t.Fatalf("ApplyConfig(NoRestart) = (%+v, %v)", resp2, err)
	}
	if runner.testCalls != prevTests+1 {
		t.Fatalf("NoRestart apply must run TestConfig, calls=%d want %d", runner.testCalls, prevTests+1)
	}
	if runner.restartCalls != 1 {
		t.Fatalf("NoRestart apply must NOT call Restart, got %d", runner.restartCalls)
	}
	if callbackCount != 1 {
		t.Fatalf("NoRestart apply must NOT fire OnConfigApplied listeners, got %d", callbackCount)
	}
	for _, p := range []string{cfgPath, lastGoodPath} {
		data, rerr := os.ReadFile(p)
		if rerr != nil || string(data) != string(cfg2) {
			t.Fatalf("%s not updated by NoRestart apply (err=%v)", p, rerr)
		}
		fi, serr := os.Stat(p)
		if serr != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %04o (err=%v), want 0600", p, fi.Mode().Perm(), serr)
		}
	}
	st := mgr.Status(ctx)
	if st.ConfigHash != hash2 || len(st.ActiveInbounds) != 2 || st.ActiveInbounds[0] != "direct-v4" || st.ActiveInbounds[1] != "direct-v6" {
		t.Fatalf("unexpected Status after NoRestart apply: %+v", st)
	}

	// 3. TestConfig rejection on NoRestart leaves config.json, last-good.json, and hash untouched.
	runner.testErr = errors.New("bad syntax")
	respBadTest, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
		NoRestart:    true,
	})
	if err != nil || respBadTest.Applied || respBadTest.ConfigHash != hash2 {
		t.Fatalf("NoRestart TestConfig failure = (%+v, %v)", respBadTest, err)
	}
	if onDisk, _ := os.ReadFile(cfgPath); string(onDisk) != string(cfg2) {
		t.Fatalf("config.json changed despite TestConfig failure")
	}
	runner.testErr = nil

	// 4. When Xray is NOT running, NoRestart fails closed without touching disk or running TestConfig.
	runner.running = false
	prevTests = runner.testCalls
	respStopped, err := mgr.ApplyConfig(ctx, proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
		NoRestart:    true,
	})
	if err != nil || respStopped.Applied || respStopped.RolledBack || respStopped.ConfigHash != hash2 || respStopped.Error == "" {
		t.Fatalf("NoRestart while stopped = (%+v, %v), want Applied=false with prev hash", respStopped, err)
	}
	if runner.testCalls != prevTests || runner.restartCalls != 1 {
		t.Fatalf("NoRestart while stopped should fail fast before TestConfig/Restart: tests=%d/%d restarts=%d",
			runner.testCalls, prevTests, runner.restartCalls)
	}
	if onDisk, _ := os.ReadFile(cfgPath); string(onDisk) != string(cfg2) {
		t.Fatalf("config.json changed despite stopped-Xray NoRestart refusal")
	}
}
