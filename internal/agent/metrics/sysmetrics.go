package metrics

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultProcRoot   = "/proc"
	defaultDiskPath   = "/"
	maxProcFileBytes  = 1 << 20 // 1 MiB bounded read for /proc pseudo-files
	kibibyteToBytes   = uint64(1024)
	maxKiBNoOverflow  = math.MaxUint64 / kibibyteToBytes
	maxProcCPUColumns = 8 // user, nice, system, idle, iowait, irq, softirq, steal
)

// DiskStatFunc reports disk used and total bytes for the given filesystem path.
type DiskStatFunc func(path string) (usedBytes, totalBytes uint64, err error)

// SysMetricsConfig configures host telemetry collection from /proc and disk statfs.
type SysMetricsConfig struct {
	ProcRoot     string
	DiskPath     string
	Clock        func() time.Time
	DiskStatFunc DiskStatFunc
}

type cpuSnapshot struct {
	total uint64
	idle  uint64
}

type netSnapshot struct {
	rxBytes uint64
	txBytes uint64
}

// SysMetricsCollector collects host CPU, memory, network counters/rates, loadavg,
// uptime, and disk metrics from /proc and statfs. Safe for concurrent use.
type SysMetricsCollector struct {
	procRoot string
	diskPath string
	clock    func() time.Time
	diskStat DiskStatFunc

	mu          sync.Mutex
	hasPrevCPU  bool
	prevCPU     cpuSnapshot
	hasPrevNet  bool
	prevNet     netSnapshot
	prevNetTime time.Time
}

// NewSysMetricsCollector creates a new SysMetricsCollector with sensible defaults.
func NewSysMetricsCollector(cfg SysMetricsConfig) *SysMetricsCollector {
	procRoot := strings.TrimSpace(cfg.ProcRoot)
	if procRoot == "" {
		procRoot = defaultProcRoot
	}
	diskPath := strings.TrimSpace(cfg.DiskPath)
	if diskPath == "" {
		diskPath = defaultDiskPath
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	diskStat := cfg.DiskStatFunc
	if diskStat == nil {
		diskStat = statDiskDefault
	}
	return &SysMetricsCollector{
		procRoot: filepath.Clean(procRoot),
		diskPath: filepath.Clean(diskPath),
		clock:    clock,
		diskStat: diskStat,
	}
}

// Collect reads a complete host metrics snapshot and computes CPU % and network Bps
// rates relative to the previous snapshot.
func (c *SysMetricsCollector) Collect() (proto.SystemMetrics, error) {
	now := c.clock()

	cpuCur, err := c.readCPU()
	if err != nil {
		return proto.SystemMetrics{}, err
	}
	memTotal, memAvail, memUsed, err := c.readMemInfo()
	if err != nil {
		return proto.SystemMetrics{}, err
	}
	netCur, err := c.readNetDev()
	if err != nil {
		return proto.SystemMetrics{}, err
	}
	load1, load5, load15, err := c.readLoadAvg()
	if err != nil {
		return proto.SystemMetrics{}, err
	}
	uptimeSec, err := c.readUptime()
	if err != nil {
		return proto.SystemMetrics{}, err
	}
	diskUsed, diskTotal, err := c.diskStat(c.diskPath)
	if err != nil {
		return proto.SystemMetrics{}, fmt.Errorf("agent: disk stats: %w", err)
	}
	if diskUsed > diskTotal {
		diskUsed = diskTotal
	}
	var diskUsedPct float64
	if diskTotal > 0 {
		diskUsedPct = (float64(diskUsed) * 100.0) / float64(diskTotal)
	}

	cpuPct, netRxBps, netTxBps := c.updateRates(now, cpuCur, netCur)

	return proto.SystemMetrics{
		CPUPct:         clampPct(cpuPct),
		MemUsedBytes:   memUsed,
		MemTotalBytes:  memTotal,
		MemAvailBytes:  memAvail,
		NetRxBytes:     netCur.rxBytes,
		NetTxBytes:     netCur.txBytes,
		NetRxBps:       netRxBps,
		NetTxBps:       netTxBps,
		DiskUsedBytes:  diskUsed,
		DiskTotalBytes: diskTotal,
		DiskUsedPct:    clampPct(diskUsedPct),
		Load1:          load1,
		Load5:          load5,
		Load15:         load15,
		UptimeSec:      uptimeSec,
	}, nil
}

func (c *SysMetricsCollector) updateRates(now time.Time, cpuCur cpuSnapshot, netCur netSnapshot) (float64, uint64, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var cpuPct float64
	if c.hasPrevCPU && cpuCur.total > c.prevCPU.total && cpuCur.idle >= c.prevCPU.idle {
		deltaTotal := cpuCur.total - c.prevCPU.total
		deltaIdle := cpuCur.idle - c.prevCPU.idle
		if deltaIdle <= deltaTotal {
			cpuPct = (float64(deltaTotal-deltaIdle) * 100.0) / float64(deltaTotal)
		}
	}
	c.prevCPU = cpuCur
	c.hasPrevCPU = true

	var netRxBps, netTxBps uint64
	if c.hasPrevNet {
		elapsed := now.Sub(c.prevNetTime).Seconds()
		if elapsed > 0 {
			if netCur.rxBytes >= c.prevNet.rxBytes {
				netRxBps = uint64(float64(netCur.rxBytes-c.prevNet.rxBytes) / elapsed)
			}
			if netCur.txBytes >= c.prevNet.txBytes {
				netTxBps = uint64(float64(netCur.txBytes-c.prevNet.txBytes) / elapsed)
			}
		}
	}
	c.prevNet = netCur
	c.prevNetTime = now
	c.hasPrevNet = true
	return cpuPct, netRxBps, netTxBps
}

func (c *SysMetricsCollector) readProcFile(name string) ([]byte, error) {
	path := filepath.Join(c.procRoot, name)
	//nolint:gosec // G304: hardcoded /proc pseudo-file name joined with configured procRoot and opened with O_NOFOLLOW
	f, err := os.OpenFile(path, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		if safeio.IsSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", safeio.ErrSymlink, name)
		}
		return nil, fmt.Errorf("agent: open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()

	lr := &io.LimitedReader{R: f, N: maxProcFileBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("agent: read %s: %w", name, err)
	}
	if int64(len(data)) > maxProcFileBytes {
		return nil, fmt.Errorf("agent: %s exceeds %d bytes", name, maxProcFileBytes)
	}
	return data, nil
}

func (c *SysMetricsCollector) readCPU() (cpuSnapshot, error) {
	data, err := c.readProcFile("stat")
	if err != nil {
		return cpuSnapshot{}, err
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return cpuSnapshot{}, errors.New("agent: malformed /proc/stat cpu line")
		}
		cols := fields[1:]
		if len(cols) > maxProcCPUColumns {
			cols = cols[:maxProcCPUColumns]
		}
		var total, idle uint64
		for i, raw := range cols {
			v, perr := strconv.ParseUint(raw, 10, 64)
			if perr != nil {
				return cpuSnapshot{}, fmt.Errorf("agent: parse /proc/stat field %d: %w", i, perr)
			}
			total += v
			if i == 3 || i == 4 { // idle + iowait
				idle += v
			}
		}
		return cpuSnapshot{total: total, idle: idle}, nil
	}
	if err := scanner.Err(); err != nil {
		return cpuSnapshot{}, err
	}
	return cpuSnapshot{}, errors.New("agent: missing aggregate cpu line in /proc/stat")
}

func (c *SysMetricsCollector) readMemInfo() (total, avail, used uint64, err error) {
	data, err := c.readProcFile("meminfo")
	if err != nil {
		return 0, 0, 0, err
	}
	var memTotal, memAvail, memFree, buffers, cached uint64
	var hasTotal, hasAvail bool

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, bytesVal, ok, perr := parseMemInfoLine(scanner.Text())
		if perr != nil {
			return 0, 0, 0, perr
		}
		if !ok {
			continue
		}
		switch key {
		case "MemTotal":
			memTotal = bytesVal
			hasTotal = true
		case "MemAvailable":
			memAvail = bytesVal
			hasAvail = true
		case "MemFree":
			memFree = bytesVal
		case "Buffers":
			buffers = bytesVal
		case "Cached":
			cached = bytesVal
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, 0, err
	}
	if !hasTotal {
		return 0, 0, 0, errors.New("agent: missing MemTotal in /proc/meminfo")
	}
	if !hasAvail {
		memAvail = memFree + buffers + cached
	}
	if memAvail > memTotal {
		memAvail = memTotal
	}
	return memTotal, memAvail, memTotal - memAvail, nil
}

func parseMemInfoLine(rawLine string) (string, uint64, bool, error) {
	line := strings.TrimSpace(rawLine)
	if line == "" {
		return "", 0, false, nil
	}
	key, rest, ok := strings.Cut(line, ":")
	if !ok {
		return "", 0, false, nil
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", 0, false, nil
	}
	kib, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return "", 0, false, fmt.Errorf("agent: parse /proc/meminfo %s: %w", key, err)
	}
	if kib > maxKiBNoOverflow {
		return "", 0, false, fmt.Errorf("agent: /proc/meminfo %s overflow", key)
	}
	return key, kib * kibibyteToBytes, true, nil
}

var virtualOrTunnelIfacePrefixes = []string{
	"wg",
	"tun",
	"tap",
	"veth",
	"docker",
	"br-",
	"virbr",
	"cni",
	"flannel",
	"tailscale",
	"sit",
	"gre",
	"ip6tnl",
	"ip6gre",
	"vxlan",
	"ifb",
	"dummy",
}

func isVirtualOrTunnelIface(iface string) bool {
	lower := strings.ToLower(strings.TrimSpace(iface))
	if lower == "" || lower == "lo" {
		return true
	}
	for _, prefix := range virtualOrTunnelIfacePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func (c *SysMetricsCollector) readNetDev() (netSnapshot, error) {
	data, err := c.readProcFile(filepath.Join("net", "dev"))
	if err != nil {
		return netSnapshot{}, err
	}
	var snap netSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		if lineNum <= 2 {
			continue // skip 2-line /proc/net/dev header
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		iface, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		iface = strings.TrimSpace(iface)
		if isVirtualOrTunnelIface(iface) {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			return netSnapshot{}, fmt.Errorf("agent: malformed /proc/net/dev line for %s", safeio.SanitizeText(iface, 32))
		}
		rx, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return netSnapshot{}, fmt.Errorf("agent: parse rx bytes for %s: %w", safeio.SanitizeText(iface, 32), err)
		}
		tx, err := strconv.ParseUint(fields[8], 10, 64)
		if err != nil {
			return netSnapshot{}, fmt.Errorf("agent: parse tx bytes for %s: %w", safeio.SanitizeText(iface, 32), err)
		}
		snap.rxBytes += rx
		snap.txBytes += tx
	}
	if err := scanner.Err(); err != nil {
		return netSnapshot{}, err
	}
	return snap, nil
}

func (c *SysMetricsCollector) readLoadAvg() (float64, float64, float64, error) {
	data, err := c.readProcFile("loadavg")
	if err != nil {
		return 0, 0, 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return 0, 0, 0, errors.New("agent: malformed /proc/loadavg")
	}
	vals := make([]float64, 3)
	for i := range 3 {
		v, perr := strconv.ParseFloat(fields[i], 64)
		if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return 0, 0, 0, fmt.Errorf("agent: invalid /proc/loadavg value at index %d", i)
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], nil
}

func (c *SysMetricsCollector) readUptime() (uint64, error) {
	data, err := c.readProcFile("uptime")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 1 {
		return 0, errors.New("agent: malformed /proc/uptime")
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, errors.New("agent: invalid /proc/uptime value")
	}
	return uint64(v), nil
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
