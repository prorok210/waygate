package main

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
)

func TestParseUpgradeFlags(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer

	uf, err := parseUpgradeFlags(nil, &stderr)
	require.NoError(t, err)
	assert.Empty(t, uf.version)
	assert.Empty(t, uf.binaryPath)
	assert.True(t, uf.restart)

	uf, err = parseUpgradeFlags([]string{
		"--version", "v1.5.0",
		"--binary-path", "/usr/local/bin/waygate-agent",
		"--restart=false",
	}, &stderr)
	require.NoError(t, err)
	assert.Equal(t, "v1.5.0", uf.version)
	assert.Equal(t, "/usr/local/bin/waygate-agent", uf.binaryPath)
	assert.False(t, uf.restart)

	_, err = parseUpgradeFlags([]string{"extra"}, &stderr)
	require.Error(t, err)
}

func TestRunUpgradeRestartBehaviorAndSymlinkRejection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binPath := filepath.Join(dir, "waygate-agent")
	require.NoError(t, os.WriteFile(binPath, []byte("placeholder"), 0o755))

	// Refuses symlink target cleanly via real updater.
	linkPath := filepath.Join(dir, "link-agent")
	require.NoError(t, os.Symlink(binPath, linkPath))
	var stdout, stderr bytes.Buffer
	err := runUpgradeWithDeps(context.Background(), []string{
		"--version", "v1.2.3",
		"--binary-path", linkPath,
		"--restart=false",
	}, upgradeDeps{
		newUpdater: func(cfg agent.SelfUpdaterConfig) (*agent.SelfUpdater, error) {
			cfg.DownloadURLValidator = func(*url.URL) error { return fmt.Errorf("unexpected network call") }
			return agent.NewSelfUpdater(cfg)
		},
	}, &stdout, &stderr)
	require.ErrorIs(t, err, agent.ErrSymlink)

	// When current version matches, prints message and exits without restart call.
	restarted := false
	stdout.Reset()
	err = runUpgradeWithDeps(context.Background(), []string{
		"--version", "v0.0.1",
		"--binary-path", binPath,
		"--restart=true",
	}, upgradeDeps{
		newUpdater: func(cfg agent.SelfUpdaterConfig) (*agent.SelfUpdater, error) {
			cfg.CurrentVersion = "0.0.1"
			return agent.NewSelfUpdater(cfg)
		},
		restartFn: func(context.Context) (bool, error) {
			restarted = true
			return true, nil
		},
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.False(t, restarted)
	assert.Contains(t, stdout.String(), "already at v0.0.1")

	// Usage string includes upgrade subcommand.
	stdout.Reset()
	stderr.Reset()
	code := run(nil, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "upgrade")
}

func TestRestartSystemdAgentSafely(t *testing.T) {
	t.Parallel()

	// Unsafe unit (missing --keep-core-on-exit) refuses restart.
	var calledRestart bool
	restarted, err := restartSystemdAgentSafely(func(args ...string) ([]byte, error) {
		switch args[0] {
		case "is-active":
			return nil, nil
		case "show":
			return []byte("KillMode=process\nExecStart=/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json\n"), nil
		case "try-restart":
			calledRestart = true
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected args: %v", args)
		}
	})
	require.Error(t, err)
	assert.False(t, restarted)
	assert.False(t, calledRestart)
	assert.Contains(t, err.Error(), "--keep-core-on-exit")

	// Safe unit executes try-restart.
	restarted, err = restartSystemdAgentSafely(func(args ...string) ([]byte, error) {
		switch args[0] {
		case "is-active":
			return nil, nil
		case "show":
			return []byte("KillMode=process\nExecStart=/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json --keep-core-on-exit\n"), nil
		case "try-restart":
			calledRestart = true
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected args: %v", args)
		}
	})
	require.NoError(t, err)
	assert.True(t, restarted)
	assert.True(t, calledRestart)

	// handleServeExit returns EX_TEMPFAIL (75) for errSelfUpdateRestart.
	var stderr bytes.Buffer
	assert.Equal(t, exitCodeSelfUpdateRestart, handleServeExit(errSelfUpdateRestart, &stderr))
}
