//go:build !linux && !darwin

package supervisor

import (
	"os"
	"syscall"
)

const supportsStartTicks = false

type procInspection struct {
	alive      bool
	startTicks uint64
	pgid       int
	uid        int
}

func inspectProcess(pid int, _ string) procInspection {
	if pid <= 1 {
		return procInspection{}
	}
	if err := syscall.Kill(pid, 0); err != nil {
		return procInspection{}
	}
	pgid, err := syscall.Getpgid(pid)
	if err != nil {
		pgid = 0
	}
	return procInspection{
		alive: true,
		pgid:  pgid,
		uid:   os.Getuid(),
	}
}
