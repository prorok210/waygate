//go:build !unix

package ipmgmt

import (
	"os/exec"
	"time"
)

const pluginWaitDelay = 2 * time.Second

func configurePluginProc(cmd *exec.Cmd) {
	cmd.WaitDelay = pluginWaitDelay
}
