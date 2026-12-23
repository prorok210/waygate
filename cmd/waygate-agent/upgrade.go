package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/version"
)

const (
	// exitCodeSelfUpdateRestart matches EX_TEMPFAIL (75) so systemd units with
	// Restart=on-failure relaunch the newly swapped waygate-agent binary while
	// --keep-core-on-exit preserves active proxy core traffic.
	exitCodeSelfUpdateRestart = 75
)

var errSelfUpdateRestart = errors.New("self-update applied; exiting for restart")

func handleServeExit(err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, errSelfUpdateRestart) {
		_, _ = fmt.Fprintf(stderr, "waygate-agent: %s\n", err.Error())
		return exitCodeSelfUpdateRestart
	}
	_, _ = fmt.Fprintf(stderr, "waygate-agent: %s\n", agent.SanitizeError(err))
	return 1
}

func newServeRestartContext(ctx context.Context) (serveCtx context.Context, cancel context.CancelFunc, restartRequested *atomic.Bool, requestRestart func()) {
	serveCtx, cancel = context.WithCancel(ctx)
	flag := &atomic.Bool{}
	return serveCtx, cancel, flag, func() {
		flag.Store(true)
		cancel()
	}
}

func newAgentSelfUpdater() (*agent.SelfUpdater, error) {
	return agent.NewSelfUpdater(agent.SelfUpdaterConfig{
		CurrentVersion: version.Version,
	})
}

type upgradeFlags struct {
	version    string
	binaryPath string
	restart    bool
}

type upgradeDeps struct {
	newUpdater func(cfg agent.SelfUpdaterConfig) (*agent.SelfUpdater, error)
	restartFn  func(ctx context.Context) (bool, error)
}

func defaultUpgradeDeps() upgradeDeps {
	return upgradeDeps{
		newUpdater: agent.NewSelfUpdater,
		restartFn:  defaultSystemdTryRestart,
	}
}

func defaultSystemdTryRestart(ctx context.Context) (bool, error) {
	if runtime.GOOS != "linux" {
		return false, nil
	}
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("locate systemctl: %w", err)
	}
	runCmd := func(args ...string) ([]byte, error) {
		//nolint:gosec // G204: systemctl path resolved via LookPath with fixed constant arguments
		return exec.CommandContext(ctx, systemctl, args...).CombinedOutput()
	}
	return restartSystemdAgentSafely(runCmd)
}

func restartSystemdAgentSafely(runCmd func(args ...string) ([]byte, error)) (bool, error) {
	if _, err := runCmd("is-active", "--quiet", "waygate-agent"); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return false, nil
		}
		return false, fmt.Errorf("check waygate-agent systemd status: %w", err)
	}
	props, err := runCmd("show", "-p", "KillMode", "-p", "ExecStart", "waygate-agent")
	if err != nil {
		return false, fmt.Errorf("inspect waygate-agent systemd unit: %w", err)
	}
	if err := verifySystemdUnitSafeForRestart(string(props)); err != nil {
		return false, err
	}
	out, err := runCmd("try-restart", "waygate-agent")
	if err != nil {
		msg := agent.SanitizeText(string(out), 160)
		if msg != "" {
			return false, fmt.Errorf("systemctl try-restart waygate-agent failed: %s", msg)
		}
		return false, fmt.Errorf("systemctl try-restart waygate-agent failed: %w", err)
	}
	return true, nil
}

func verifySystemdUnitSafeForRestart(showOutput string) error {
	var (
		hasKillModeProcess bool
		hasKeepCoreOnExit  bool
	)
	for _, rawLine := range strings.Split(showOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "KillMode=process" {
			hasKillModeProcess = true
		}
		if strings.HasPrefix(line, "ExecStart=") && strings.Contains(line, "--keep-core-on-exit") {
			hasKeepCoreOnExit = true
		}
	}
	if !hasKillModeProcess || !hasKeepCoreOnExit {
		return errors.New("restart deferred: waygate-agent systemd unit must configure KillMode=process and --keep-core-on-exit")
	}
	return nil
}

func runUpgrade(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return runUpgradeWithDeps(ctx, args, defaultUpgradeDeps(), stdout, stderr)
}

func runUpgradeWithDeps(ctx context.Context, args []string, deps upgradeDeps, stdout, stderr io.Writer) error {
	uf, err := parseUpgradeFlags(args, stderr)
	if err != nil {
		return err
	}
	if deps.newUpdater == nil {
		deps.newUpdater = agent.NewSelfUpdater
	}
	updater, err := deps.newUpdater(agent.SelfUpdaterConfig{
		CurrentVersion: version.Version,
	})
	if err != nil {
		return err
	}

	res, err := updater.UpdateWithOptions(ctx, agent.SelfUpdateOptions{
		Version:    uf.version,
		BinaryPath: uf.binaryPath,
	})
	if err != nil {
		return err
	}
	if res.AlreadyCurrent {
		_, _ = fmt.Fprintf(stdout, "waygate-agent is already at %s (%s)\n", res.Version, res.BinaryPath)
		return nil
	}

	_, _ = fmt.Fprintf(stdout, "updated %s from %s to %s (backup: %s)\n",
		res.BinaryPath, res.PreviousVersion, res.Version, res.BackupPath)
	if !uf.restart || deps.restartFn == nil {
		return nil
	}
	restarted, err := deps.restartFn(ctx)
	if err != nil {
		return err
	}
	if restarted {
		_, _ = fmt.Fprintln(stdout, "restarted waygate-agent service")
	} else {
		_, _ = fmt.Fprintln(stdout, "restart skipped (systemctl unavailable or waygate-agent service inactive)")
	}
	return nil
}

func parseUpgradeFlags(args []string, stderr io.Writer) (upgradeFlags, error) {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var uf upgradeFlags
	fs.StringVar(&uf.version, "version", "", "Release tag to install (e.g. v1.2.3; defaults to latest)")
	fs.StringVar(&uf.binaryPath, "binary-path", "", "Path to waygate-agent executable (defaults to current executable)")
	fs.BoolVar(&uf.restart, "restart", true, "Restart waygate-agent via systemd after successful upgrade (pass --restart=false to skip)")

	if err := fs.Parse(args); err != nil {
		return upgradeFlags{}, err
	}
	if fs.NArg() > 0 {
		return upgradeFlags{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	uf.version = strings.TrimSpace(uf.version)
	uf.binaryPath = strings.TrimSpace(uf.binaryPath)
	return uf, nil
}
