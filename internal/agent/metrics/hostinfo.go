package metrics

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultSysRoot  = "/sys"
	maxCPUInfoBytes = 2 << 20 // 2 MiB bounded read for /proc/cpuinfo
	maxSysFileBytes = 64 << 10
)

var defaultOSReleasePaths = []string{
	"/etc/os-release",
	"/usr/lib/os-release",
}

var pseudoFilesystems = map[string]struct{}{
	"autofs":      {},
	"binfmt_misc": {},
	"bpf":         {},
	"cgroup":      {},
	"cgroup2":     {},
	"configfs":    {},
	"debugfs":     {},
	"devfs":       {},
	"devpts":      {},
	"devtmpfs":    {},
	"efivarfs":    {},
	"fuse.lxcfs":  {},
	"fusectl":     {},
	"hugetlbfs":   {},
	"mqueue":      {},
	"nfsd":        {},
	"nsfs":        {},
	"overlay":     {},
	"proc":        {},
	"pstore":      {},
	"ramfs":       {},
	"rootfs":      {},
	"rpc_pipefs":  {},
	"securityfs":  {},
	"selinuxfs":   {},
	"squashfs":    {},
	"sysfs":       {},
	"tmpfs":       {},
	"tracefs":     {},
}

// HostPublicIPs holds public IPv4/IPv6 addresses detected directly from host network interfaces.
type HostPublicIPs struct {
	IPv4 string
	IPv6 string
}

type PublicIPDetector interface {
	DetectPublicIPs() HostPublicIPs
}

// DetectHostPublicIPs inspects the local host's UP, non-virtual network interfaces
// and returns the primary detected public IPv4 and IPv6 addresses (empty string when absent).
// Loopback, RFC 1918, ULA, CGNAT, link-local, multicast, unspecified, zoned, and
// IPv4-mapped IPv6 addresses are strictly excluded.
func DetectHostPublicIPs() HostPublicIPs {
	return detectPublicIPsFromInterfaces(defaultNetInterfaces)
}

func (c *procHostInfoCollector) DetectPublicIPs() HostPublicIPs {
	if c == nil {
		return HostPublicIPs{}
	}
	return detectPublicIPsFromInterfaces(c.interfacesFn)
}

// HostInfoCollector collects static and semi-static host telemetry for GET /agent/v1/hostinfo.
type HostInfoCollector interface {
	Collect(ctx context.Context) (proto.HostInfoResponse, error)
}

// NetInterfaceRaw holds raw network interface metadata for HostInfo collection.
type NetInterfaceRaw struct {
	Name       string
	MTU        int
	Flags      net.Flags
	HardwareID string
	Addrs      []net.Addr
}

// HostInfoConfig configures hostinfo collection paths and injectable dependencies.
type HostInfoConfig struct {
	ProcRoot       string
	SysRoot        string
	OSReleasePaths []string
	Clock          func() time.Time
	HostnameFn     func() (string, error)
	InterfacesFn   func() ([]NetInterfaceRaw, error)
	DiskStatFunc   DiskStatFunc
	Arch           string
	OS             string
}

type procHostInfoCollector struct {
	procRoot       string
	sysRoot        string
	osReleasePaths []string
	clock          func() time.Time
	hostnameFn     func() (string, error)
	interfacesFn   func() ([]NetInterfaceRaw, error)
	diskStat       DiskStatFunc
	arch           string
	osName         string
}

type procMountEntry struct {
	device     string
	mountpoint string
	fsType     string
}

func newProcHostInfoCollector(cfg HostInfoConfig, applyLinuxDefaults bool) *procHostInfoCollector {
	procRoot := strings.TrimSpace(cfg.ProcRoot)
	sysRoot := strings.TrimSpace(cfg.SysRoot)
	osReleasePaths := append([]string(nil), cfg.OSReleasePaths...)

	if applyLinuxDefaults {
		if procRoot == "" {
			procRoot = defaultProcRoot
		}
		if sysRoot == "" {
			sysRoot = defaultSysRoot
		}
		if len(osReleasePaths) == 0 {
			osReleasePaths = append([]string(nil), defaultOSReleasePaths...)
		}
	}

	if procRoot != "" {
		procRoot = filepath.Clean(procRoot)
	}
	if sysRoot != "" {
		sysRoot = filepath.Clean(sysRoot)
	}

	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	hostnameFn := cfg.HostnameFn
	if hostnameFn == nil {
		hostnameFn = os.Hostname
	}
	interfacesFn := cfg.InterfacesFn
	if interfacesFn == nil {
		interfacesFn = defaultNetInterfaces
	}
	diskStat := cfg.DiskStatFunc
	if diskStat == nil {
		diskStat = statDiskDefault
	}
	arch := strings.TrimSpace(cfg.Arch)
	if arch == "" {
		arch = runtime.GOARCH
	}
	osName := strings.TrimSpace(cfg.OS)
	if osName == "" {
		osName = runtime.GOOS
	}

	return &procHostInfoCollector{
		procRoot:       procRoot,
		sysRoot:        sysRoot,
		osReleasePaths: osReleasePaths,
		clock:          clock,
		hostnameFn:     hostnameFn,
		interfacesFn:   interfacesFn,
		diskStat:       diskStat,
		arch:           arch,
		osName:         osName,
	}
}

func (c *procHostInfoCollector) collectFromRoots(ctx context.Context) (proto.HostInfoResponse, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return proto.HostInfoResponse{}, err
		}
	}

	hostname, err := c.readHostname()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	distro, distroID, err := c.readOSRelease()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	kernel, err := c.readKernelRelease()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	uptimeSec, err := c.readHostUptime()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	cpuInfo, err := c.readCPUInfo()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	memInfo, err := c.readMemoryInfo()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	disks, err := c.readMountedDisks()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	ifaces, err := c.readNetInterfaces()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	tcpCC, err := c.readTCPCongestion()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	conns, err := c.readSocketCounts()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}
	detectedIPs := c.DetectPublicIPs()

	return proto.HostInfoResponse{
		Timestamp:     c.clock().UTC().Unix(),
		Hostname:      hostname,
		OS:            c.osName,
		Distro:        distro,
		DistroID:      distroID,
		Kernel:        kernel,
		Arch:          c.arch,
		UptimeSec:     uptimeSec,
		CPU:           cpuInfo,
		Memory:        memInfo,
		Disks:         disks,
		Interfaces:    ifaces,
		TCPCongestion: tcpCC,
		Connections:   conns,
		DetectedIPv4:  detectedIPs.IPv4,
		DetectedIPv6:  detectedIPs.IPv6,
	}, nil
}

func (c *procHostInfoCollector) readHostname() (string, error) {
	raw, err := c.hostnameFn()
	if err != nil {
		return "", fmt.Errorf("agent: hostname: %w", err)
	}
	cleaned := safeio.SanitizeText(strings.TrimSpace(raw), 253)
	if cleaned == "" {
		cleaned = "localhost"
	}
	return cleaned, nil
}

func (c *procHostInfoCollector) readOSRelease() (string, string, error) {
	if len(c.osReleasePaths) == 0 {
		return c.osName, "", nil
	}
	var symlinkErr error
	for i, path := range c.osReleasePaths {
		data, err := readBoundedNoFollow(path, maxSysFileBytes)
		if err == nil {
			distro, distroID := parseOSRelease(data)
			if distro == "" {
				distro = c.osName
			}
			return distro, distroID, nil
		}
		isLast := i == len(c.osReleasePaths)-1
		if errors.Is(err, safeio.ErrSymlink) {
			symlinkErr = err
			if !isLast {
				continue
			}
			return "", "", err
		}
		if errors.Is(err, os.ErrNotExist) {
			if !isLast {
				continue
			}
			if symlinkErr != nil {
				return "", "", symlinkErr
			}
			return c.osName, "", nil
		}
		return "", "", err
	}
	return c.osName, "", nil
}

func (c *procHostInfoCollector) readKernelRelease() (string, error) {
	if c.procRoot == "" {
		return c.osName, nil
	}
	path := filepath.Join(c.procRoot, "sys", "kernel", "osrelease")
	data, err := readBoundedNoFollow(path, maxSysFileBytes)
	if err != nil {
		return "", err
	}
	return safeio.SanitizeText(strings.TrimSpace(string(data)), 128), nil
}

func (c *procHostInfoCollector) readHostUptime() (uint64, error) {
	if c.procRoot == "" {
		return 0, nil
	}
	data, err := readBoundedNoFollow(filepath.Join(c.procRoot, "uptime"), maxProcFileBytes)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 1 {
		return 0, errors.New("agent: malformed /proc/uptime")
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v >= float64(math.MaxUint64) {
		return 0, errors.New("agent: invalid /proc/uptime value")
	}
	return uint64(v), nil
}

func (c *procHostInfoCollector) readCPUInfo() (proto.HostCPUInfo, error) {
	if c.procRoot == "" {
		return proto.HostCPUInfo{Model: c.arch, Cores: max(1, runtime.NumCPU())}, nil
	}
	data, err := readBoundedNoFollow(filepath.Join(c.procRoot, "cpuinfo"), maxCPUInfoBytes)
	if err != nil {
		return proto.HostCPUInfo{}, err
	}
	return parseCPUInfo(data, c.arch)
}

func parseCPUInfo(data []byte, arch string) (proto.HostCPUInfo, error) {
	var modelName, model, hardware, cpuModel string
	cores := 0

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "processor":
			cores++
		case "model name":
			if modelName == "" {
				modelName = val
			}
		case "Model":
			if model == "" {
				model = val
			}
		case "Hardware":
			if hardware == "" {
				hardware = val
			}
		case "cpu model":
			if cpuModel == "" {
				cpuModel = val
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return proto.HostCPUInfo{}, err
	}

	resolved := firstNonEmpty(modelName, model, hardware, cpuModel, arch)
	if cores <= 0 {
		cores = max(1, runtime.NumCPU())
	}
	return proto.HostCPUInfo{
		Model: safeio.SanitizeText(resolved, 160),
		Cores: cores,
	}, nil
}

func (c *procHostInfoCollector) readMemoryInfo() (proto.HostMemoryInfo, error) {
	if c.procRoot == "" {
		return proto.HostMemoryInfo{}, nil
	}
	data, err := readBoundedNoFollow(filepath.Join(c.procRoot, "meminfo"), maxProcFileBytes)
	if err != nil {
		return proto.HostMemoryInfo{}, err
	}
	return parseHostMemInfo(data)
}

type memInfoCounters struct {
	memTotal  uint64
	memAvail  uint64
	memFree   uint64
	buffers   uint64
	cached    uint64
	swapTotal uint64
	swapFree  uint64
	hasTotal  bool
	hasAvail  bool
}

func (m *memInfoCounters) apply(key string, bytesVal uint64) {
	switch key {
	case "MemTotal":
		m.memTotal = bytesVal
		m.hasTotal = true
	case "MemAvailable":
		m.memAvail = bytesVal
		m.hasAvail = true
	case "MemFree":
		m.memFree = bytesVal
	case "Buffers":
		m.buffers = bytesVal
	case "Cached":
		m.cached = bytesVal
	case "SwapTotal":
		m.swapTotal = bytesVal
	case "SwapFree":
		m.swapFree = bytesVal
	}
}

func parseHostMemInfo(data []byte) (proto.HostMemoryInfo, error) {
	var c memInfoCounters
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, bytesVal, ok, err := parseMemInfoLine(scanner.Text())
		if err != nil {
			return proto.HostMemoryInfo{}, err
		}
		if ok {
			c.apply(key, bytesVal)
		}
	}
	if err := scanner.Err(); err != nil {
		return proto.HostMemoryInfo{}, err
	}
	if !c.hasTotal {
		return proto.HostMemoryInfo{}, errors.New("agent: missing MemTotal in /proc/meminfo")
	}
	if !c.hasAvail {
		c.memAvail = saturatingAddUint64(saturatingAddUint64(c.memFree, c.buffers), c.cached)
	}
	if c.memAvail > c.memTotal {
		c.memAvail = c.memTotal
	}
	if c.swapFree > c.swapTotal {
		c.swapFree = c.swapTotal
	}
	return proto.HostMemoryInfo{
		RAMTotalBytes:  c.memTotal,
		RAMUsedBytes:   c.memTotal - c.memAvail,
		RAMAvailBytes:  c.memAvail,
		SwapTotalBytes: c.swapTotal,
		SwapAvailBytes: c.swapFree,
		SwapUsedBytes:  c.swapTotal - c.swapFree,
	}, nil
}

func saturatingAddUint64(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

func (c *procHostInfoCollector) readMountedDisks() ([]proto.HostDiskInfo, error) {
	if c.procRoot == "" {
		return []proto.HostDiskInfo{}, nil
	}
	data, err := readProcMountsData(c.procRoot)
	if err != nil {
		return nil, err
	}
	entries, err := parseProcMounts(data)
	if err != nil {
		return nil, err
	}
	disks := make([]proto.HostDiskInfo, 0, len(entries))
	for _, entry := range entries {
		used, total, serr := c.diskStat(entry.mountpoint)
		if serr != nil || total == 0 {
			continue
		}
		if used > total {
			used = total
		}
		avail := total - used
		usedPct := clampPct((float64(used) * 100.0) / float64(total))
		disks = append(disks, proto.HostDiskInfo{
			Mountpoint: safeio.SanitizeText(entry.mountpoint, 256),
			Device:     safeio.SanitizeText(entry.device, 256),
			FSType:     safeio.SanitizeText(entry.fsType, 64),
			TotalBytes: total,
			UsedBytes:  used,
			AvailBytes: avail,
			UsedPct:    usedPct,
		})
	}
	sort.Slice(disks, func(i, j int) bool {
		return disks[i].Mountpoint < disks[j].Mountpoint
	})
	return disks, nil
}

func readProcMountsData(procRoot string) ([]byte, error) {
	mountsPath := filepath.Join(procRoot, "mounts")
	data, err := readBoundedNoFollow(mountsPath, maxProcFileBytes)
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, safeio.ErrSymlink) {
		return nil, err
	}
	pidMountsPath := filepath.Join(procRoot, strconv.Itoa(os.Getpid()), "mounts")
	pidData, pidErr := readBoundedNoFollow(pidMountsPath, maxProcFileBytes)
	if pidErr == nil {
		return pidData, nil
	}
	if errors.Is(pidErr, os.ErrNotExist) {
		return nil, err
	}
	return nil, pidErr
}

func parseProcMounts(data []byte) ([]procMountEntry, error) {
	seen := make(map[string]struct{})
	entries := make([]procMountEntry, 0)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(strings.TrimSpace(scanner.Text()))
		if len(fields) < 3 {
			continue
		}
		device := unescapeProcMountField(fields[0])
		mountpoint := unescapeProcMountField(fields[1])
		fsType := strings.TrimSpace(fields[2])
		if _, skip := pseudoFilesystems[fsType]; skip || isVirtualMountpoint(mountpoint) {
			continue
		}
		if _, dup := seen[mountpoint]; dup {
			continue
		}
		seen[mountpoint] = struct{}{}
		entries = append(entries, procMountEntry{
			device:     device,
			mountpoint: mountpoint,
			fsType:     fsType,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func (c *procHostInfoCollector) readNetInterfaces() ([]proto.HostInterfaceInfo, error) {
	rawIfaces, err := c.interfacesFn()
	if err != nil {
		return nil, fmt.Errorf("agent: interfaces: %w", err)
	}
	out := make([]proto.HostInterfaceInfo, 0, len(rawIfaces))
	for _, raw := range rawIfaces {
		if !isValidIfaceName(raw.Name) {
			return nil, fmt.Errorf("agent: invalid interface name %q", safeio.SanitizeText(raw.Name, 32))
		}
		if raw.Name == "lo" || raw.Flags&net.FlagLoopback != 0 {
			continue
		}
		info, err := c.buildInterfaceInfo(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (c *procHostInfoCollector) buildInterfaceInfo(raw NetInterfaceRaw) (proto.HostInterfaceInfo, error) {
	ipv4, ipv6 := splitInterfaceAddrs(raw.Addrs)
	state, err := c.readIfaceOperstate(raw.Name, raw.Flags)
	if err != nil {
		return proto.HostInterfaceInfo{}, err
	}
	mtu, err := c.readIfaceMTU(raw.Name, raw.MTU)
	if err != nil {
		return proto.HostInterfaceInfo{}, err
	}
	return proto.HostInterfaceInfo{
		Name:  safeio.SanitizeText(raw.Name, 64),
		IPv4:  ipv4,
		IPv6:  ipv6,
		MTU:   mtu,
		State: state,
		MAC:   safeio.SanitizeText(raw.HardwareID, 32),
	}, nil
}

func (c *procHostInfoCollector) readIfaceOperstate(name string, flags net.Flags) (string, error) {
	fallback := "down"
	if flags&net.FlagUp != 0 {
		fallback = "up"
	}
	if c.sysRoot == "" {
		return fallback, nil
	}
	path := filepath.Join(c.sysRoot, "class", "net", name, "operstate")
	data, err := readBoundedNoFollow(path, maxSysFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fallback, nil
		}
		return "", err
	}
	state := safeio.SanitizeText(strings.ToLower(strings.TrimSpace(string(data))), 32)
	if state == "" {
		return fallback, nil
	}
	return state, nil
}

func (c *procHostInfoCollector) readIfaceMTU(name string, fallback int) (int, error) {
	if c.sysRoot == "" {
		return fallback, nil
	}
	path := filepath.Join(c.sysRoot, "class", "net", name, "mtu")
	data, err := readBoundedNoFollow(path, maxSysFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fallback, nil
		}
		return 0, err
	}
	mtu, perr := strconv.Atoi(strings.TrimSpace(string(data)))
	if perr == nil && mtu > 0 {
		return mtu, nil
	}
	return fallback, nil
}

func (c *procHostInfoCollector) readTCPCongestion() (string, error) {
	if c.procRoot == "" {
		return "", nil
	}
	path := filepath.Join(c.procRoot, "sys", "net", "ipv4", "tcp_congestion_control")
	data, err := readBoundedNoFollow(path, maxSysFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return safeio.SanitizeText(strings.TrimSpace(string(data)), 64), nil
}

func (c *procHostInfoCollector) readSocketCounts() (proto.HostConnectionsInfo, error) {
	if c.procRoot == "" {
		return proto.HostConnectionsInfo{}, nil
	}
	v4Data, err := readBoundedNoFollow(filepath.Join(c.procRoot, "net", "sockstat"), maxProcFileBytes)
	if err != nil {
		return proto.HostConnectionsInfo{}, err
	}
	var v6Data []byte
	v6Path := filepath.Join(c.procRoot, "net", "sockstat6")
	v6Raw, v6Err := readBoundedNoFollow(v6Path, maxProcFileBytes)
	if v6Err != nil && !errors.Is(v6Err, os.ErrNotExist) {
		return proto.HostConnectionsInfo{}, v6Err
	}
	if v6Err == nil {
		v6Data = v6Raw
	}
	return parseSockstat(v4Data, v6Data), nil
}

func parseSockstat(v4Data, v6Data []byte) proto.HostConnectionsInfo {
	var conn proto.HostConnectionsInfo
	for _, chunk := range [][]byte{v4Data, v6Data} {
		if len(chunk) == 0 {
			continue
		}
		scanner := bufio.NewScanner(bytes.NewReader(chunk))
		for scanner.Scan() {
			parseSockstatLine(scanner.Text(), &conn)
		}
	}
	conn.Total = conn.TCP + conn.UDP
	return conn
}

func parseSockstatLine(line string, conn *proto.HostConnectionsInfo) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return
	}
	protoName := fields[0]
	for i := 1; i+1 < len(fields); i += 2 {
		val, err := strconv.Atoi(fields[i+1])
		if err != nil || val < 0 {
			continue
		}
		switch protoName {
		case "TCP:":
			switch fields[i] {
			case "inuse":
				conn.TCP += val
			case "tw":
				conn.TCPTimeWait += val
			}
		case "TCP6:":
			if fields[i] == "inuse" {
				conn.TCP += val
			}
		case "UDP:", "UDP6:":
			if fields[i] == "inuse" {
				conn.UDP += val
			}
		}
	}
}

func readBoundedNoFollow(path string, maxBytes int64) ([]byte, error) {
	clean := filepath.Clean(path)
	//nolint:gosec // G304: caller supplies bounded proc/sys/os-release path and opens with O_NOFOLLOW
	f, err := os.OpenFile(clean, os.O_RDONLY|safeio.OpenNoFollow, 0)
	if err != nil {
		if safeio.IsSymlinkOpenErr(err) {
			return nil, fmt.Errorf("%w: %s", safeio.ErrSymlink, filepath.Base(clean))
		}
		return nil, fmt.Errorf("agent: open %s: %w", filepath.Base(clean), err)
	}
	defer func() { _ = f.Close() }()

	lr := &io.LimitedReader{R: f, N: maxBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("agent: read %s: %w", filepath.Base(clean), err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("agent: %s exceeds %d bytes", filepath.Base(clean), maxBytes)
	}
	return data, nil
}

func parseOSRelease(data []byte) (string, string) {
	var prettyName, name, version, versionID, id string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = unquoteOSReleaseValue(strings.TrimSpace(v))
		switch k {
		case "PRETTY_NAME":
			prettyName = v
		case "NAME":
			name = v
		case "VERSION":
			version = v
		case "VERSION_ID":
			versionID = v
		case "ID":
			id = v
		}
	}
	distro := prettyName
	if strings.TrimSpace(distro) == "" {
		distro = strings.TrimSpace(name + " " + firstNonEmpty(version, versionID))
	}
	return safeio.SanitizeText(distro, 128), safeio.SanitizeText(id, 64)
}

func unquoteOSReleaseValue(v string) string {
	if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		quote := v[0]
		v = v[1 : len(v)-1]
		if quote == '"' {
			v = strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`").Replace(v)
		}
	}
	return v
}

func unescapeProcMountField(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	return strings.NewReplacer(
		`\040`, " ",
		`\011`, "\t",
		`\012`, "\n",
		`\134`, `\`,
	).Replace(s)
}

func isVirtualMountpoint(mp string) bool {
	if mp == "/" {
		return false
	}
	for _, prefix := range []string{"/proc", "/sys", "/dev", "/run"} {
		if mp == prefix || strings.HasPrefix(mp, prefix+"/") {
			return true
		}
	}
	return false
}

func isValidIfaceName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, "/\\\x00")
}

func splitInterfaceAddrs(addrs []net.Addr) ([]string, []string) {
	ipv4 := make([]string, 0)
	ipv6 := make([]string, 0)
	for _, addr := range addrs {
		if addr == nil {
			continue
		}
		cidr, isV4 := formatNetAddr(addr)
		if cidr == "" {
			continue
		}
		if isV4 {
			ipv4 = append(ipv4, cidr)
		} else {
			ipv6 = append(ipv6, cidr)
		}
	}
	return ipv4, ipv6
}

func formatNetAddr(addr net.Addr) (string, bool) {
	switch v := addr.(type) {
	case *net.IPNet:
		if v == nil || v.IP == nil {
			return "", false
		}
		if ip4 := v.IP.To4(); ip4 != nil {
			ones, bits := v.Mask.Size()
			if bits == 32 {
				return fmt.Sprintf("%s/%d", ip4.String(), ones), true
			}
			return ip4.String(), true
		}
		if ip6 := v.IP.To16(); ip6 != nil {
			ones, bits := v.Mask.Size()
			if bits == 128 {
				return fmt.Sprintf("%s/%d", ip6.String(), ones), false
			}
			return ip6.String(), false
		}
	case *net.IPAddr:
		if v == nil || v.IP == nil {
			return "", false
		}
		if ip4 := v.IP.To4(); ip4 != nil {
			return ip4.String(), true
		}
		if ip6 := v.IP.To16(); ip6 != nil {
			return ip6.String(), false
		}
	}
	return "", false
}

func defaultNetInterfaces() ([]NetInterfaceRaw, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]NetInterfaceRaw, 0, len(ifaces))
	for _, iface := range ifaces {
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			addrs = nil
		}
		out = append(out, NetInterfaceRaw{
			Name:       iface.Name,
			MTU:        iface.MTU,
			Flags:      iface.Flags,
			HardwareID: iface.HardwareAddr.String(),
			Addrs:      addrs,
		})
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type rankedHostIface struct {
	rank  int
	name  string
	addrs []net.Addr
}

func rankPublicInterfaces(rawIfaces []NetInterfaceRaw) []rankedHostIface {
	candidates := make([]rankedHostIface, 0, len(rawIfaces))
	for _, raw := range rawIfaces {
		name := strings.TrimSpace(raw.Name)
		if !isValidIfaceName(name) || raw.Flags&net.FlagLoopback != 0 || raw.Flags&net.FlagUp == 0 || isVirtualOrTunnelInterface(name) {
			continue
		}
		candidates = append(candidates, rankedHostIface{
			rank:  hostInterfacePriority(name),
			name:  name,
			addrs: raw.Addrs,
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rank != candidates[j].rank {
			return candidates[i].rank < candidates[j].rank
		}
		return candidates[i].name < candidates[j].name
	})
	return candidates
}

func detectPublicIPsFromInterfaces(fn func() ([]NetInterfaceRaw, error)) HostPublicIPs {
	if fn == nil {
		return HostPublicIPs{}
	}
	rawIfaces, err := fn()
	if err != nil || len(rawIfaces) == 0 {
		return HostPublicIPs{}
	}

	var res HostPublicIPs
	for _, cand := range rankPublicInterfaces(rawIfaces) {
		collectPublicIPsFromAddrs(cand.addrs, &res)
		if res.IPv4 != "" && res.IPv6 != "" {
			return res
		}
	}
	return res
}

func collectPublicIPsFromAddrs(addrs []net.Addr, res *HostPublicIPs) {
	for _, addr := range addrs {
		ip, ok := extractPublicHostIP(addr)
		if !ok {
			continue
		}
		if ip.Is4() && res.IPv4 == "" {
			res.IPv4 = ip.String()
		} else if ip.Is6() && res.IPv6 == "" {
			res.IPv6 = ip.String()
		}
		if res.IPv4 != "" && res.IPv6 != "" {
			return
		}
	}
}

func isVirtualOrTunnelInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" || lower == "lo" {
		return true
	}
	for _, prefix := range []string{
		"lo", "docker", "br-", "veth", "virbr", "cni", "flannel", "cali",
		"kube", "podman", "wg", "awg", "tailscale", "utun", "tun", "tap",
		"dummy", "sit", "gre", "ip6tnl", "lxcbr", "lxdbr", "incusbr",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func hostInterfacePriority(name string) int {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"eth", "ens", "enp", "eno", "enx", "em", "bond", "venet", "en"} {
		if strings.HasPrefix(lower, prefix) {
			return 0
		}
	}
	return 1
}

func netIPToAddr(raw net.IP) (netip.Addr, bool) {
	if ip4 := raw.To4(); ip4 != nil {
		return netip.AddrFrom4([4]byte(ip4)), true
	}
	if len(raw) == net.IPv6len {
		return netip.AddrFrom16([16]byte(raw)), true
	}
	return netip.Addr{}, false
}

func extractPublicHostIP(addr net.Addr) (netip.Addr, bool) {
	var rawIP net.IP
	switch v := addr.(type) {
	case *net.IPNet:
		if v == nil || len(v.IP) == 0 || (len(v.Mask) == net.IPv6len && v.IP.To4() != nil) {
			return netip.Addr{}, false
		}
		rawIP = v.IP
	case *net.IPAddr:
		if v == nil || len(v.IP) == 0 || v.Zone != "" {
			return netip.Addr{}, false
		}
		rawIP = v.IP
	default:
		return netip.Addr{}, false
	}
	ip, ok := netIPToAddr(rawIP)
	if !ok || !isPublicHostIP(ip) {
		return netip.Addr{}, false
	}
	return ip, true
}

var ipv4MappedPrefix = netip.MustParsePrefix("::ffff:0:0/96")

func isPublicHostIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" || ip.Is4In6() {
		return false
	}
	if ipv4MappedPrefix.Contains(ip) {
		return false
	}
	if safeio.IsSpecialNonPublicIP(ip) || safeio.IsBlockedProbeIP(ip) {
		return false
	}
	return true
}
