//go:build darwin

package supervisor

import (
	"golang.org/x/sys/unix"
)

const supportsStartTicks = true

type procInspection struct {
	alive      bool
	startTicks uint64
	pgid       int
	uid        int
}

const darwinProcStateZombie = 5 // SZOMB from <sys/proc.h>

func inspectProcess(pid int, _ string) procInspection {
	if pid <= 1 {
		return procInspection{}
	}
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp == nil {
		return procInspection{}
	}
	if kp.Proc.P_stat == darwinProcStateZombie {
		return procInspection{}
	}
	start := kp.Proc.P_starttime
	var ticks uint64
	if start.Sec >= 0 && start.Usec >= 0 {
		//nolint:gosec // G115: non-negative tv_sec/tv_usec validated above
		ticks = uint64(start.Sec)*1_000_000_000 + uint64(start.Usec)*1_000
	}
	return procInspection{
		alive:      true,
		startTicks: ticks,
		pgid:       int(kp.Eproc.Pgid),
		uid:        int(kp.Eproc.Ucred.Uid),
	}
}
