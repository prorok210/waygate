package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

// TestSupervisorHelperProcess acts as a cross-platform fake proxy core binary
// spawned by supervisor tests via os.Args[0].
func TestSupervisorHelperProcess(_ *testing.T) {
	mode := ""
	for _, arg := range os.Args {
		if val, ok := strings.CutPrefix(arg, "--helper-mode="); ok {
			mode = val
		}
	}
	if mode == "" {
		return
	}
	runHelperMode(mode)
	os.Exit(0)
}

func runHelperMode(mode string) {
	switch mode {
	case "crash-fast":
		fmt.Fprintln(os.Stderr, "new-run-boom")
		os.Exit(2)
	case "crash-after-start":
		triggerPath := ""
		for _, arg := range os.Args {
			if val, ok := strings.CutPrefix(arg, "--crash-trigger="); ok {
				triggerPath = val
			}
		}
		if triggerPath != "" {
			deadline := time.Now().Add(30 * time.Second)
			for time.Now().Before(deadline) {
				if _, err := os.Stat(triggerPath); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
		} else {
			time.Sleep(180 * time.Millisecond)
		}
		fmt.Fprintln(os.Stderr, "late-crash")
		os.Exit(3)
	case "crash-on-hup":
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGHUP)
		<-ch
		fmt.Fprintln(os.Stderr, "reload-kaboom")
		os.Exit(4)
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(30 * time.Second)
	case "log-spam":
		line := strings.Repeat("x", 1024) + "\n"
		for range 3 {
			_, _ = fmt.Fprint(os.Stdout, line)
		}
		time.Sleep(30 * time.Second)
	case "print-env":
		for _, kv := range os.Environ() {
			_, _ = fmt.Fprintln(os.Stdout, kv)
		}
		time.Sleep(30 * time.Second)
	default: // "stay"
		ch := make(chan os.Signal, 4)
		signal.Notify(ch, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR2)
		for sig := range ch {
			if sig == syscall.SIGTERM {
				return
			}
			_, _ = fmt.Fprintf(os.Stdout, "got-signal:%s\n", sig)
		}
	}
}

func newTestSupervisor(t *testing.T, opts ...func(*ProcessSupervisorConfig)) (*ProcessSupervisor, string, string) {
	t.Helper()
	base := t.TempDir()
	rtDir := filepath.Join(base, "runtime")
	logsDir := filepath.Join(base, "logs")
	cfg := ProcessSupervisorConfig{
		RuntimeDir:           rtDir,
		LogsDir:              logsDir,
		StopTimeout:          500 * time.Millisecond,
		StartupGrace:         120 * time.Millisecond,
		ReloadGrace:          150 * time.Millisecond,
		InitialBackoff:       120 * time.Millisecond,
		MaxBackoff:           500 * time.Millisecond,
		StableRunReset:       1 * time.Second,
		ExternalPollInterval: 50 * time.Millisecond,
		LogRotateInterval:    10 * time.Second,
		MaxLogBytes:          10 << 20,
	}
	for _, fn := range opts {
		fn(&cfg)
	}
	sup, err := NewProcessSupervisor(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sup.Close() })
	return sup, rtDir, logsDir
}

func helperSpec(t *testing.T, rtDir, coreType, mode string, reloadSig syscall.Signal) CoreProcessSpec {
	t.Helper()
	coreDir := filepath.Join(rtDir, coreType)
	require.NoError(t, os.MkdirAll(coreDir, 0o700))
	cfgPath := filepath.Join(coreDir, "config.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{}`), 0o600))
	return CoreProcessSpec{
		CoreType:     coreType,
		BinaryPath:   os.Args[0],
		Args:         []string{"-test.run=TestSupervisorHelperProcess", "--", "--helper-mode=" + mode},
		ConfigPath:   cfgPath,
		WorkDir:      coreDir,
		ReloadSignal: reloadSig,
	}
}

func TestSupervisorStartReloadStopAndScopedStatus(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, _ := newTestSupervisor(t)

	spec := helperSpec(t, rtDir, proto.CoreTypeSingbox, "stay", syscall.SIGHUP)
	require.NoError(t, sup.Start(ctx, spec))

	assert.True(t, sup.IsRunning(proto.CoreTypeSingbox))
	assert.False(t, sup.IsRunning(proto.CoreTypeXray))
	assert.False(t, sup.IsRunning(proto.CoreTypeHAProxy))

	id1 := sup.InstanceID(proto.CoreTypeSingbox)
	require.NotEmpty(t, id1)
	assert.Empty(t, sup.InstanceID(proto.CoreTypeXray))

	// Stopping a different coreType must be a no-op.
	require.NoError(t, sup.StopCore(ctx, proto.CoreTypeXray))
	assert.True(t, sup.IsRunning(proto.CoreTypeSingbox))

	// Graceful reload bumps reload_gen and InstanceID.
	require.NoError(t, sup.Reload(ctx, proto.CoreTypeSingbox))
	id2 := sup.InstanceID(proto.CoreTypeSingbox)
	require.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2)

	// Switching to another core stops the previous one cleanly.
	xraySpec := helperSpec(t, rtDir, proto.CoreTypeXray, "stay", 0)
	require.NoError(t, sup.Restart(ctx, xraySpec))
	assert.True(t, sup.IsRunning(proto.CoreTypeXray))
	assert.False(t, sup.IsRunning(proto.CoreTypeSingbox))

	// Xray does not support reload.
	err := sup.Reload(ctx, proto.CoreTypeXray)
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)

	require.NoError(t, sup.StopCore(ctx, proto.CoreTypeXray))
	assert.False(t, sup.IsRunning(proto.CoreTypeXray))
	_, statErr := os.Stat(filepath.Join(rtDir, procFileName))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestSupervisorFastStartupCrashLogOffsetAndNoBackoff(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, logsDir := newTestSupervisor(t)

	// Seed stale error log from a prior run.
	require.NoError(t, os.WriteFile(filepath.Join(logsDir, coreLogFileName), []byte("stale-old-error\n"), 0o600))

	spec := helperSpec(t, rtDir, proto.CoreTypeXray, "crash-fast", 0)
	err := sup.Start(ctx, spec)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new-run-boom")
	assert.NotContains(t, err.Error(), "stale-old-error")
	assert.False(t, sup.IsRunning(proto.CoreTypeXray))

	// Auto-restart must NOT have been armed after a failed startup grace check.
	time.Sleep(250 * time.Millisecond)
	assert.False(t, sup.IsRunning(proto.CoreTypeXray))
}

func TestSupervisorReloadCrashReportsLogTailAndClearsState(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, _ := newTestSupervisor(t)

	spec := helperSpec(t, rtDir, proto.CoreTypeSingbox, "crash-on-hup", syscall.SIGHUP)
	require.NoError(t, sup.Start(ctx, spec))
	assert.True(t, sup.IsRunning(proto.CoreTypeSingbox))

	err := sup.Reload(ctx, proto.CoreTypeSingbox)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reload-kaboom")
	assert.False(t, sup.IsRunning(proto.CoreTypeSingbox))
	_, statErr := os.Stat(filepath.Join(rtDir, procFileName))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestSupervisorForceKillWhenTermIgnored(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, _ := newTestSupervisor(t, func(c *ProcessSupervisorConfig) {
		c.StopTimeout = 150 * time.Millisecond
	})

	spec := helperSpec(t, rtDir, proto.CoreTypeHAProxy, "ignore-term", syscall.SIGUSR2)
	spec.StopMasterOnly = true
	require.NoError(t, sup.Start(ctx, spec))
	assert.True(t, sup.IsRunning(proto.CoreTypeHAProxy))

	start := time.Now()
	require.NoError(t, sup.StopCore(ctx, proto.CoreTypeHAProxy))
	assert.False(t, sup.IsRunning(proto.CoreTypeHAProxy))
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestSupervisorCrashBackoffAndCancelByStop(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, _ := newTestSupervisor(t, func(c *ProcessSupervisorConfig) {
		c.StartupGrace = 80 * time.Millisecond
		c.InitialBackoff = 250 * time.Millisecond
	})

	triggerPath := filepath.Join(rtDir, "crash.trigger")
	spec := helperSpec(t, rtDir, proto.CoreTypeXray, "crash-after-start", 0)
	spec.Args = append(spec.Args, "--crash-trigger="+triggerPath)
	require.NoError(t, sup.Start(ctx, spec))
	assert.True(t, sup.IsRunning(proto.CoreTypeXray))

	// Trigger the crash deterministically after verifying the core survived startup grace.
	require.NoError(t, os.WriteFile(triggerPath, []byte("crash"), 0o600))
	require.Eventually(t, func() bool {
		return !sup.IsRunning(proto.CoreTypeXray)
	}, 2*time.Second, 20*time.Millisecond)

	// Cancel backoff via StopCore before timer fires.
	require.NoError(t, sup.StopCore(ctx, proto.CoreTypeXray))
	time.Sleep(450 * time.Millisecond)
	assert.False(t, sup.IsRunning(proto.CoreTypeXray))
}

func TestSupervisorKeepCoreOnExitAndReattach(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup1, rtDir, logsDir := newTestSupervisor(t, func(c *ProcessSupervisorConfig) {
		c.KeepCoreOnExit = true
	})

	spec := helperSpec(t, rtDir, proto.CoreTypeXray, "stay", 0)
	require.NoError(t, sup1.Start(ctx, spec))
	id1 := sup1.InstanceID(proto.CoreTypeXray)
	require.NotEmpty(t, id1)

	// Close with KeepCoreOnExit must return quickly and leave process alive.
	closeStart := time.Now()
	require.NoError(t, sup1.Close())
	assert.Less(t, time.Since(closeStart), 2*time.Second)

	sup2, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:           rtDir,
		LogsDir:              logsDir,
		KeepCoreOnExit:       false,
		StopTimeout:          500 * time.Millisecond,
		ExternalPollInterval: 50 * time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = sup2.Close() }()

	reattached, err := sup2.Reattach(ctx, proto.CoreTypeXray, func(ct string) (CoreProcessSpec, bool) {
		return helperSpec(t, rtDir, ct, "stay", 0), true
	})
	require.NoError(t, err)
	assert.True(t, reattached)
	assert.True(t, sup2.IsRunning(proto.CoreTypeXray))
	assert.Equal(t, id1, sup2.InstanceID(proto.CoreTypeXray))

	require.NoError(t, sup2.StopCore(ctx, proto.CoreTypeXray))
	assert.False(t, sup2.IsRunning(proto.CoreTypeXray))
}

func TestSupervisorProcJSONValidationAgainstSelfKill(t *testing.T) {
	selfPID := os.Getpid()
	selfPGID := syscall.Getpgrp()
	cases := []struct {
		name string
		desc persistedCoreProcess
	}{
		{"bad version", persistedCoreProcess{Version: 2, CoreType: proto.CoreTypeXray, PID: 99999, PGID: 99999, StartTicks: 1}},
		{"none core", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeNone, PID: 99999, PGID: 99999, StartTicks: 1}},
		{"pid 1", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: 1, PGID: 1, StartTicks: 1}},
		{"self pid", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: selfPID, PGID: selfPID, StartTicks: 1}},
		{"pgid mismatch", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: 99999, PGID: 88888, StartTicks: 1}},
		{"self pgid", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: selfPGID, PGID: selfPGID, StartTicks: 1}},
		{"zero ticks", persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: 99999, PGID: 99999, StartTicks: 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Error(t, validatePersistedProcDesc(tc.desc))
		})
	}

	// Reattach ignores invalid proc.json and cleans it up.
	sup, rtDir, _ := newTestSupervisor(t)
	raw, err := json.Marshal(persistedCoreProcess{Version: 1, CoreType: proto.CoreTypeXray, PID: selfPID, PGID: selfPID, StartTicks: 1})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(rtDir, procFileName), raw, 0o600))

	ok, err := sup.Reattach(context.Background(), proto.CoreTypeXray, nil)
	require.NoError(t, err)
	assert.False(t, ok)
	_, statErr := os.Stat(filepath.Join(rtDir, procFileName))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestBuildCoreChildEnvStripsWaygateVars(t *testing.T) {
	parent := []string{
		"PATH=/usr/bin",
		"HOME=/var/lib/waygate-agent",
		"XRAY_LOCATION_ASSET=/usr/share/xray",
		"LC_ALL=C.UTF-8",
		"WAYGATE_JOIN_TOKEN=wgj_secret",
		"WAYGATE_AGENT_STATE_PATH=/tmp/s.json",
		"RANDOM_SECRET=do-not-leak",
	}
	env := BuildCoreChildEnv(parent)
	joined := strings.Join(env, "\n")
	assert.Contains(t, joined, "PATH=/usr/bin")
	assert.Contains(t, joined, "XRAY_LOCATION_ASSET=/usr/share/xray")
	assert.Contains(t, joined, "LC_ALL=C.UTF-8")
	assert.NotContains(t, joined, "WAYGATE_")
	assert.NotContains(t, joined, "RANDOM_SECRET")
}

func TestParseLinuxProcStatAndInspect(t *testing.T) {
	// Comm contains spaces and closing parens.
	statLine := "4242 (sing-box (core)) S 1 4242 4242 0 -1 4194304 100 0 0 0 1 2 0 0 20 0 5 0 987654 12345 678\n"
	state, pgrp, ticks, ok := parseLinuxProcStat(statLine)
	require.True(t, ok)
	assert.Equal(t, byte('S'), state)
	assert.Equal(t, 4242, pgrp)
	assert.Equal(t, uint64(987654), ticks)

	// Fake /proc tree test (runs on macOS too).
	procRoot := t.TempDir()
	pidDir := filepath.Join(procRoot, "4242")
	require.NoError(t, os.MkdirAll(pidDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "stat"), []byte(statLine), 0o600))
	status := "Name:\tsing-box\nUid:\t" + strconv.Itoa(os.Getuid()) + "\t0\t0\t0\n"
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "status"), []byte(status), 0o600))

	insp := inspectLinuxProc(4242, procRoot)
	assert.True(t, insp.alive)
	assert.Equal(t, 4242, insp.pgid)
	assert.Equal(t, uint64(987654), insp.startTicks)
	assert.Equal(t, os.Getuid(), insp.uid)

	// Zombie state must report dead.
	zombieLine := strings.Replace(statLine, ") S ", ") Z ", 1)
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "stat"), []byte(zombieLine), 0o600))
	assert.False(t, inspectLinuxProc(4242, procRoot).alive)
}

func TestSupervisorLogRotation(t *testing.T) {
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()
	sup, rtDir, logsDir := newTestSupervisor(t, func(c *ProcessSupervisorConfig) {
		c.MaxLogBytes = 1024
		c.LogRotateInterval = 100 * time.Millisecond
	})

	spec := helperSpec(t, rtDir, proto.CoreTypeXray, "log-spam", 0)
	require.NoError(t, sup.Start(ctx, spec))

	// Periodic copy-truncate should create core.log.1 and truncate core.log.
	logPath := filepath.Join(logsDir, coreLogFileName)
	backupPath := filepath.Join(logsDir, coreLogBackupFileName)
	require.Eventually(t, func() bool {
		bFi, bErr := os.Stat(backupPath)
		lFi, lErr := os.Stat(logPath)
		return bErr == nil && bFi.Size() >= 1024 && lErr == nil && lFi.Size() < 1024
	}, 2*time.Second, 30*time.Millisecond)

	// Stop the helper process and its 100ms periodic rotator before seeding core.log,
	// then verify rotation on Start renames existing large core.log to core.log.1.
	require.NoError(t, sup.Close())
	require.NoError(t, os.WriteFile(logPath, []byte(strings.Repeat("y", 2048)), 0o600))
	sup2, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:        rtDir,
		LogsDir:           logsDir,
		StopTimeout:       500 * time.Millisecond,
		StartupGrace:      120 * time.Millisecond,
		MaxLogBytes:       1024,
		LogRotateInterval: 10 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sup2.Close() })
	require.NoError(t, sup2.Start(ctx, helperSpec(t, rtDir, proto.CoreTypeXray, "stay", 0)))
	bData, err := os.ReadFile(backupPath)
	require.NoError(t, err)
	assert.Contains(t, string(bData), "yyy")
}
