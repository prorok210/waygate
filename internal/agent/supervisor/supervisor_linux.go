//go:build linux

package supervisor

import "strings"

const supportsStartTicks = true

type procInspection struct {
	alive      bool
	startTicks uint64
	pgid       int
	uid        int
}

func inspectProcess(pid int, procRoot string) procInspection {
	if pid <= 1 {
		return procInspection{}
	}
	if strings.TrimSpace(procRoot) == "" {
		procRoot = "/proc"
	}
	return inspectLinuxProc(pid, procRoot)
}
