//go:build unix

package ipmgmt

import (
	"os/exec"
	"syscall"
	"time"
)

const pluginWaitDelay = 2 * time.Second

func configurePluginProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = pluginWaitDelay
}
