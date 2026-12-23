package supervisor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func inspectLinuxProc(pid int, procRoot string) procInspection {
	statPath := filepath.Join(procRoot, strconv.Itoa(pid), "stat")
	//nolint:gosec // G304: procRoot is validated config path and pid is positive integer
	statBytes, err := os.ReadFile(statPath)
	if err != nil {
		return procInspection{}
	}
	state, pgrp, startTicks, ok := parseLinuxProcStat(string(statBytes))
	if !ok {
		return procInspection{}
	}
	if state == 'Z' || state == 'X' || state == 'x' {
		return procInspection{}
	}
	statusPath := filepath.Join(procRoot, strconv.Itoa(pid), "status")
	//nolint:gosec // G304: procRoot is validated config path and pid is positive integer
	statusBytes, err := os.ReadFile(statusPath)
	if err != nil {
		return procInspection{}
	}
	uid, ok := parseLinuxProcUID(string(statusBytes))
	if !ok {
		return procInspection{}
	}
	return procInspection{
		alive:      true,
		startTicks: startTicks,
		pgid:       pgrp,
		uid:        uid,
	}
}

// parseLinuxProcStat extracts state, process group ID, and start time (clock ticks)
// from a Linux /proc/<pid>/stat line, handling spaces and ')' inside comm.
func parseLinuxProcStat(raw string) (state byte, pgrp int, startTicks uint64, ok bool) {
	rparen := strings.LastIndexByte(raw, ')')
	if rparen < 0 || rparen+2 >= len(raw) {
		return 0, 0, 0, false
	}
	fields := strings.Fields(raw[rparen+2:])
	// After ") ", field indices are shifted by -2 relative to proc(5):
	// fields[0]=state (field 3), fields[2]=pgrp (field 5), fields[19]=starttime (field 22).
	if len(fields) < 20 || len(fields[0]) == 0 {
		return 0, 0, 0, false
	}
	pg, err := strconv.Atoi(fields[2])
	if err != nil {
		return 0, 0, 0, false
	}
	st, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, 0, 0, false
	}
	return fields[0][0], pg, st, true
}

func parseLinuxProcUID(raw string) (int, bool) {
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "Uid:") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "Uid:"))
		if len(fields) == 0 {
			return 0, false
		}
		uid, err := strconv.Atoi(fields[0])
		if err != nil {
			return 0, false
		}
		return uid, true
	}
	return 0, false
}
