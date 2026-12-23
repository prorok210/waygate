package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDualProcessSupervisorLifecycleValidationAndRollback(t *testing.T) {
	root := t.TempDir()
	rtDir := filepath.Join(root, "run")
	logDir := filepath.Join(root, "logs")

	primary, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:   rtDir,
		LogsDir:      logDir,
		StartupGrace: 40 * time.Millisecond,
		StopTimeout:  2 * time.Second,
	})
	require.NoError(t, err)

	dual, err := NewDualProcessSupervisor(primary)
	require.NoError(t, err)
	defer func() { _ = dual.Close() }()

	// Launch a long-running dummy primary core and sidecar.
	sleepBin := "/bin/sleep"
	primaryCfgPath := filepath.Join(rtDir, "xray.json")
	require.NoError(t, os.WriteFile(primaryCfgPath, []byte(`{}`), 0o600))
	require.NoError(t, primary.Start(context.Background(), CoreProcessSpec{
		CoreType:   "xray",
		BinaryPath: sleepBin,
		Args:       []string{"30"},
		ConfigPath: primaryCfgPath,
	}))
	assert.True(t, primary.IsRunning("xray"))

	// Reject empty config and failed validation without touching primary.
	err = dual.ApplySidecar(context.Background(), SidecarConfig{BinaryPath: sleepBin, Args: []string{"30"}}, nil)
	require.Error(t, err)
	err = dual.ApplySidecar(context.Background(), SidecarConfig{
		BinaryPath: sleepBin,
		Args:       []string{"30"},
		ValidateFn: func(_ context.Context, _ string) error { return errors.New("syntax error") },
	}, []byte(`{"bad":true}`))
	require.Error(t, err)
	assert.False(t, dual.SidecarRunning())
	assert.True(t, primary.IsRunning("xray"))

	// Apply valid sidecar config -> starts sidecar with 0600 permissions.
	goodCfg := []byte(`{"listen":"127.0.0.1:9443"}`)
	require.NoError(t, dual.ApplySidecar(context.Background(), SidecarConfig{
		BinaryPath: sleepBin,
		Args:       []string{"30"},
		ValidateFn: func(_ context.Context, p string) error {
			b, rErr := os.ReadFile(p)
			require.NoError(t, rErr)
			assert.Equal(t, goodCfg, b)
			return nil
		},
	}, goodCfg))
	assert.True(t, dual.SidecarRunning())
	info, err := os.Stat(dual.sidecarCfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Failed sidecar restart rolls back config bytes and keeps previous sidecar alive.
	err = dual.ApplySidecar(context.Background(), SidecarConfig{
		BinaryPath: "/usr/bin/false",
	}, []byte(`{"listen":"127.0.0.1:9444"}`))
	require.Error(t, err)
	restored, err := os.ReadFile(dual.sidecarCfgPath)
	require.NoError(t, err)
	assert.Equal(t, goodCfg, restored)
	assert.True(t, dual.SidecarRunning())

	// StopSidecar stops only the sidecar.
	require.NoError(t, dual.StopSidecar(context.Background()))
	assert.False(t, dual.SidecarRunning())
	assert.True(t, primary.IsRunning("xray"))

	// Close stops both cleanly.
	require.NoError(t, dual.Close())
	assert.False(t, primary.IsRunning("xray"))
	assert.False(t, dual.SidecarRunning())
}

func TestDualProcessSupervisorArgsIsolationAndCustomConfigPathRollback(t *testing.T) {
	root := t.TempDir()
	rtDir := filepath.Join(root, "run")
	logDir := filepath.Join(root, "logs")
	customDir := filepath.Join(root, "custom-mux")
	customCfgPath := filepath.Join(customDir, "custom.json")

	primary, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:   rtDir,
		LogsDir:      logDir,
		StartupGrace: 40 * time.Millisecond,
		StopTimeout:  2 * time.Second,
	})
	require.NoError(t, err)
	dual, err := NewDualProcessSupervisor(primary)
	require.NoError(t, err)
	defer func() { _ = dual.Close() }()

	callerArgs := []string{"30"}
	goodCfg := []byte(`{"listen":"127.0.0.1:9455"}`)
	require.NoError(t, dual.ApplySidecar(context.Background(), SidecarConfig{
		BinaryPath: "/bin/sleep",
		Args:       callerArgs,
		ConfigPath: customCfgPath,
	}, goodCfg))

	// Mutating caller's Args slice must not affect stored sidecar config.
	callerArgs[0] = "999"
	assert.Equal(t, []string{"30"}, dual.sidecarCfg.Args)

	// Per-path last-good file is persisted alongside customCfgPath, not in default sni-mux subdir.
	customLastGood := filepath.Join(customDir, "custom.json.last-good")
	lgBytes, err := os.ReadFile(customLastGood)
	require.NoError(t, err)
	assert.Equal(t, goodCfg, lgBytes)
	_, err = os.Stat(dual.lastGoodPath)
	require.ErrorIs(t, err, os.ErrNotExist)

	// Failed apply on customCfgPath rolls back customCfgPath and keeps sidecar running with original args.
	err = dual.ApplySidecar(context.Background(), SidecarConfig{
		BinaryPath: "/usr/bin/false",
		ConfigPath: customCfgPath,
	}, []byte(`{"listen":"127.0.0.1:9456"}`))
	require.Error(t, err)
	restored, err := os.ReadFile(customCfgPath)
	require.NoError(t, err)
	assert.Equal(t, goodCfg, restored)
	assert.True(t, dual.SidecarRunning())
	assert.Equal(t, []string{"30"}, dual.sidecarCfg.Args)
}
