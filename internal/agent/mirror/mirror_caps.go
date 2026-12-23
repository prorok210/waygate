package mirror

import (
	"os"
	"strconv"
	"strings"
)

const capNetBindServiceBit = 10

// CanBindPrivilegedPort reports whether the current process can bind TCP ports below 1024
// (such as :443) without failing with EACCES.
func CanBindPrivilegedPort() bool {
	if os.Geteuid() == 0 {
		return true
	}
	return canBindPrivilegedPortFromProc(
		"/proc/sys/net/ipv4/ip_unprivileged_port_start",
		"/proc/self/status",
	)
}

func canBindPrivilegedPortFromProc(unprivPortPath, procStatusPath string) bool {
	if data, err := os.ReadFile(unprivPortPath); err == nil { // #nosec G304 -- constant /proc path
		if v, perr := strconv.Atoi(strings.TrimSpace(string(data))); perr == nil && v >= 0 && v <= 443 {
			return true
		}
	}
	if data, err := os.ReadFile(procStatusPath); err == nil { // #nosec G304 -- constant /proc path
		return parseProcStatusNetBindService(string(data))
	}
	return false
}

func parseProcStatusNetBindService(statusContent string) bool {
	for line := range strings.SplitSeq(statusContent, "\n") {
		if !strings.HasPrefix(line, "CapEff:") {
			continue
		}
		rawHex := strings.TrimSpace(strings.TrimPrefix(line, "CapEff:"))
		if rawHex == "" {
			return false
		}
		// Keep up to the lowest 64 bits (right-most 16 hex digits); CAP_NET_BIND_SERVICE is bit 10.
		if len(rawHex) > 16 {
			rawHex = rawHex[len(rawHex)-16:]
		}
		mask, err := strconv.ParseUint(rawHex, 16, 64)
		if err != nil {
			return false
		}
		return (mask & (uint64(1) << capNetBindServiceBit)) != 0
	}
	return false
}
