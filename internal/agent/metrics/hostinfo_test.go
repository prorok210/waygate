package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent/safeio"
)

type hostInfoFixtureOpts struct {
	osRelease     string
	kernel        string
	uptime        string
	cpuinfo       string
	meminfo       string
	mounts        string
	tcpCC         string
	sockstat      string
	sockstat6     string
	omitTCPCC     bool
	omitSockstat6 bool
	eth0Operstate string
	eth0MTU       string
	wg0Operstate  string
	wg0MTU        string
	omitWG0Sysfs  bool
}

func buildHostInfoFixtureTree(t *testing.T, opts hostInfoFixtureOpts) (procRoot, sysRoot, osReleasePath string) {
	t.Helper()
	base := t.TempDir()
	procRoot = filepath.Join(base, "proc")
	sysRoot = filepath.Join(base, "sys")
	etcDir := filepath.Join(base, "etc")

	require.NoError(t, os.MkdirAll(filepath.Join(procRoot, "sys", "kernel"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(procRoot, "sys", "net", "ipv4"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(procRoot, "net"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(sysRoot, "class", "net", "eth0"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(sysRoot, "class", "net", "wg0"), 0o700))
	require.NoError(t, os.MkdirAll(etcDir, 0o700))

	osReleasePath = filepath.Join(etcDir, "os-release")
	require.NoError(t, os.WriteFile(osReleasePath, []byte(opts.osRelease), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "sys", "kernel", "osrelease"), []byte(opts.kernel), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "uptime"), []byte(opts.uptime), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "cpuinfo"), []byte(opts.cpuinfo), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte(opts.meminfo), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "mounts"), []byte(opts.mounts), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(procRoot, "net", "sockstat"), []byte(opts.sockstat), 0o600))
	if !opts.omitSockstat6 {
		require.NoError(t, os.WriteFile(filepath.Join(procRoot, "net", "sockstat6"), []byte(opts.sockstat6), 0o600))
	}
	if !opts.omitTCPCC {
		require.NoError(t, os.WriteFile(filepath.Join(procRoot, "sys", "net", "ipv4", "tcp_congestion_control"), []byte(opts.tcpCC), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(sysRoot, "class", "net", "eth0", "operstate"), []byte(opts.eth0Operstate), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(sysRoot, "class", "net", "eth0", "mtu"), []byte(opts.eth0MTU), 0o600))
	if !opts.omitWG0Sysfs {
		require.NoError(t, os.WriteFile(filepath.Join(sysRoot, "class", "net", "wg0", "operstate"), []byte(opts.wg0Operstate), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(sysRoot, "class", "net", "wg0", "mtu"), []byte(opts.wg0MTU), 0o600))
	}

	return procRoot, sysRoot, osReleasePath
}

func sampleRFCInterfaces() []NetInterfaceRaw {
	return []NetInterfaceRaw{
		{
			Name:  "lo",
			MTU:   65536,
			Flags: net.FlagUp | net.FlagLoopback,
			Addrs: []net.Addr{
				&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			},
		},
		{
			Name:       "wg0",
			MTU:        1420,
			Flags:      net.FlagUp | net.FlagPointToPoint,
			HardwareID: "",
			Addrs: []net.Addr{
				&net.IPNet{IP: net.ParseIP("10.250.0.2"), Mask: net.CIDRMask(24, 32)},
				&net.IPNet{IP: net.ParseIP("fd00:db8::2"), Mask: net.CIDRMask(64, 128)},
			},
		},
		{
			Name:       "eth0",
			MTU:        1500,
			Flags:      net.FlagUp | net.FlagBroadcast,
			HardwareID: "02:00:00:00:00:01",
			Addrs: []net.Addr{
				&net.IPNet{IP: net.ParseIP("198.51.100.10"), Mask: net.CIDRMask(24, 32)},
				&net.IPNet{IP: net.ParseIP("2001:db8::10"), Mask: net.CIDRMask(64, 128)},
			},
		},
	}
}

func TestHostInfoLinuxFixturesX86AndARM64(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	t.Run("x86_64_full_with_bbr_and_mount_filtering", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, hostInfoFixtureOpts{
			osRelease: "# comment\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nNAME=\"Debian GNU/Linux\"\nID=debian\n",
			kernel:    "6.1.0-28-amd64\n",
			uptime:    "90061.45 360000.00\n",
			cpuinfo: "processor\t: 0\nmodel name\t: Example Xeon Gold 6248\n\n" +
				"processor\t: 1\nmodel name\t: Example Xeon Gold 6248\n",
			meminfo: "MemTotal: 4194304 kB\nMemAvailable: 3145728 kB\nSwapTotal: 1048576 kB\nSwapFree: 786432 kB\n",
			mounts: "proc /proc proc rw,nosuid 0 0\n" +
				"sysfs /sys sysfs rw 0 0\n" +
				"tmpfs /run tmpfs rw 0 0\n" +
				"overlay /var/lib/overlay overlay rw 0 0\n" +
				"/dev/vda1 / ext4 rw,relatime 0 0\n" +
				"/dev/vda1 / ext4 rw,relatime 0 0\n" +
				"/dev/vdb1 /mnt/data\\040vol xfs rw,noatime 0 0\n" +
				"/dev/vdc1 /mnt/offline ext4 rw 0 0\n",
			tcpCC:         "bbr\n",
			sockstat:      "sockets: used 100\nTCP: inuse 18 orphan 0 tw 4 alloc 20 mem 2\nUDP: inuse 5 mem 1\n",
			sockstat6:     "TCP6: inuse 7\nUDP6: inuse 3\n",
			eth0Operstate: "up\n",
			eth0MTU:       "1500\n",
			wg0Operstate:  "unknown\n",
			wg0MTU:        "1420\n",
		})

		collector := NewHostInfoCollector(HostInfoConfig{
			ProcRoot:       procRoot,
			SysRoot:        sysRoot,
			OSReleasePaths: []string{osRel},
			Clock:          func() time.Time { return now },
			HostnameFn:     func() (string, error) { return "node-1.example.com", nil },
			InterfacesFn:   func() ([]NetInterfaceRaw, error) { return sampleRFCInterfaces(), nil },
			DiskStatFunc: func(path string) (uint64, uint64, error) {
				switch path {
				case "/":
					return 10 << 30, 40 << 30, nil
				case "/mnt/data vol":
					return 50 << 30, 100 << 30, nil
				default:
					return 0, 0, errors.New("unavailable")
				}
			},
			OS:   "linux",
			Arch: "amd64",
		})

		info, err := collector.Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, now.Unix(), info.Timestamp)
		assert.Equal(t, "node-1.example.com", info.Hostname)
		assert.Equal(t, "linux", info.OS)
		assert.Equal(t, "Debian GNU/Linux 12 (bookworm)", info.Distro)
		assert.Equal(t, "debian", info.DistroID)
		assert.Equal(t, "6.1.0-28-amd64", info.Kernel)
		assert.Equal(t, "amd64", info.Arch)
		assert.Equal(t, uint64(90061), info.UptimeSec)

		assert.Equal(t, "Example Xeon Gold 6248", info.CPU.Model)
		assert.Equal(t, 2, info.CPU.Cores)

		assert.Equal(t, uint64(4194304*1024), info.Memory.RAMTotalBytes)
		assert.Equal(t, uint64(3145728*1024), info.Memory.RAMAvailBytes)
		assert.Equal(t, uint64(1048576*1024), info.Memory.RAMUsedBytes)
		assert.Equal(t, uint64(1048576*1024), info.Memory.SwapTotalBytes)
		assert.Equal(t, uint64(786432*1024), info.Memory.SwapAvailBytes)
		assert.Equal(t, uint64(262144*1024), info.Memory.SwapUsedBytes)

		require.Len(t, info.Disks, 2)
		assert.Equal(t, "/", info.Disks[0].Mountpoint)
		assert.Equal(t, "/dev/vda1", info.Disks[0].Device)
		assert.Equal(t, "ext4", info.Disks[0].FSType)
		assert.InDelta(t, 25.0, info.Disks[0].UsedPct, 1e-6)
		assert.Equal(t, "/mnt/data vol", info.Disks[1].Mountpoint)
		assert.Equal(t, "xfs", info.Disks[1].FSType)
		assert.InDelta(t, 50.0, info.Disks[1].UsedPct, 1e-6)

		// Sorted by interface name, lo skipped.
		require.Len(t, info.Interfaces, 2)
		assert.Equal(t, "eth0", info.Interfaces[0].Name)
		assert.Equal(t, []string{"198.51.100.10/24"}, info.Interfaces[0].IPv4)
		assert.Equal(t, []string{"2001:db8::10/64"}, info.Interfaces[0].IPv6)
		assert.Equal(t, 1500, info.Interfaces[0].MTU)
		assert.Equal(t, "up", info.Interfaces[0].State)
		assert.Equal(t, "02:00:00:00:00:01", info.Interfaces[0].MAC)

		assert.Equal(t, "wg0", info.Interfaces[1].Name)
		assert.Equal(t, []string{"10.250.0.2/24"}, info.Interfaces[1].IPv4)
		assert.Equal(t, []string{"fd00:db8::2/64"}, info.Interfaces[1].IPv6)
		assert.Equal(t, 1420, info.Interfaces[1].MTU)
		assert.Equal(t, "unknown", info.Interfaces[1].State)
		assert.Empty(t, info.Interfaces[1].MAC)

		assert.Equal(t, "bbr", info.TCPCongestion)
		assert.Equal(t, 25, info.Connections.TCP)
		assert.Equal(t, 8, info.Connections.UDP)
		assert.Equal(t, 4, info.Connections.TCPTimeWait)
		assert.Equal(t, 33, info.Connections.Total)
	})

	t.Run("arm64_cpu_fallback_mem_fallback_and_optional_files_absent", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, hostInfoFixtureOpts{
			osRelease:     "NAME=\"Alpine Linux\"\nVERSION=\"3.20\"\nID=alpine\n",
			kernel:        "6.6.10-arm64\n",
			uptime:        "1200.0 2400.0\n",
			cpuinfo:       "processor\t: 0\nModel\t\t: Ampere Altra\n\nprocessor\t: 1\nprocessor\t: 2\nprocessor\t: 3\n",
			meminfo:       "MemTotal: 2000 kB\nMemFree: 500 kB\nBuffers: 200 kB\nCached: 300 kB\n",
			mounts:        "/dev/root / ext4 rw 0 0\n",
			sockstat:      "TCP: inuse 3\nUDP: inuse 1\n",
			omitTCPCC:     true,
			omitSockstat6: true,
			eth0Operstate: "up\n",
			eth0MTU:       "1500\n",
			omitWG0Sysfs:  true,
		})

		collector := NewHostInfoCollector(HostInfoConfig{
			ProcRoot:       procRoot,
			SysRoot:        sysRoot,
			OSReleasePaths: []string{osRel},
			Clock:          func() time.Time { return now },
			HostnameFn:     func() (string, error) { return "arm-node.example.com", nil },
			InterfacesFn:   func() ([]NetInterfaceRaw, error) { return sampleRFCInterfaces(), nil },
			DiskStatFunc: func(string) (uint64, uint64, error) {
				return 5 << 30, 20 << 30, nil
			},
			OS:   "linux",
			Arch: "arm64",
		})

		info, err := collector.Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Alpine Linux 3.20", info.Distro)
		assert.Equal(t, "alpine", info.DistroID)
		assert.Equal(t, "Ampere Altra", info.CPU.Model)
		assert.Equal(t, 4, info.CPU.Cores)
		assert.Equal(t, uint64(1000*1024), info.Memory.RAMAvailBytes)
		assert.Equal(t, uint64(1000*1024), info.Memory.RAMUsedBytes)
		assert.Zero(t, info.Memory.SwapTotalBytes)
		assert.Empty(t, info.TCPCongestion)
		assert.Equal(t, 3, info.Connections.TCP)
		assert.Equal(t, 1, info.Connections.UDP)
		assert.Equal(t, 4, info.Connections.Total)
		// wg0 sysfs absent -> falls back to FlagUp -> "up" and raw MTU.
		require.Len(t, info.Interfaces, 2)
		assert.Equal(t, "up", info.Interfaces[1].State)
		assert.Equal(t, 1420, info.Interfaces[1].MTU)
	})

	t.Run("os_release_symlink_falls_back_to_usr_lib_when_multi_candidate", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, hostInfoFixtureOpts{
			osRelease:     "PRETTY_NAME=\"Placeholder\"\n",
			kernel:        "6.1.0\n",
			uptime:        "10.0 10.0\n",
			cpuinfo:       "processor : 0\nHardware : ExampleARM\n",
			meminfo:       "MemTotal: 1000 kB\nMemAvailable: 500 kB\n",
			mounts:        "/dev/sda1 / ext4 rw 0 0\n",
			tcpCC:         "cubic\n",
			sockstat:      "TCP: inuse 1\nUDP: inuse 0\n",
			omitSockstat6: true,
			eth0Operstate: "up\n",
			eth0MTU:       "1500\n",
			omitWG0Sysfs:  true,
		})
		usrLibRel := filepath.Join(filepath.Dir(osRel), "usr-lib-os-release")
		require.NoError(t, os.WriteFile(usrLibRel, []byte("PRETTY_NAME=\"Ubuntu 24.04 LTS\"\nID=ubuntu\n"), 0o600))
		require.NoError(t, os.Remove(osRel))
		require.NoError(t, os.Symlink(usrLibRel, osRel))

		collector := NewHostInfoCollector(HostInfoConfig{
			ProcRoot:       procRoot,
			SysRoot:        sysRoot,
			OSReleasePaths: []string{osRel, usrLibRel},
			Clock:          func() time.Time { return now },
			HostnameFn:     func() (string, error) { return "node-2.example.com", nil },
			InterfacesFn:   func() ([]NetInterfaceRaw, error) { return nil, nil },
			DiskStatFunc:   func(string) (uint64, uint64, error) { return 1 << 30, 10 << 30, nil },
		})

		info, err := collector.Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Ubuntu 24.04 LTS", info.Distro)
		assert.Equal(t, "ubuntu", info.DistroID)
		assert.Equal(t, "cubic", info.TCPCongestion)
		assert.Equal(t, "ExampleARM", info.CPU.Model)
	})
}

func TestHostInfoSecurityRejections(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX O_NOFOLLOW symlink checks require unix")
	}

	baseOpts := hostInfoFixtureOpts{
		osRelease:     "PRETTY_NAME=\"Debian 12\"\nID=debian\n",
		kernel:        "6.1.0\n",
		uptime:        "100.0 100.0\n",
		cpuinfo:       "processor : 0\nmodel name : TestCPU\n",
		meminfo:       "MemTotal: 1024 kB\nMemAvailable: 512 kB\n",
		mounts:        "/dev/sda1 / ext4 rw 0 0\n",
		tcpCC:         "bbr\n",
		sockstat:      "TCP: inuse 1\nUDP: inuse 1\n",
		sockstat6:     "TCP6: inuse 0\nUDP6: inuse 0\n",
		eth0Operstate: "up\n",
		eth0MTU:       "1500\n",
		wg0Operstate:  "unknown\n",
		wg0MTU:        "1420\n",
	}

	newCollector := func(procRoot, sysRoot, osRel string, ifaces []NetInterfaceRaw) HostInfoCollector {
		return NewHostInfoCollector(HostInfoConfig{
			ProcRoot:       procRoot,
			SysRoot:        sysRoot,
			OSReleasePaths: []string{osRel},
			HostnameFn:     func() (string, error) { return "sec.example.com", nil },
			InterfacesFn:   func() ([]NetInterfaceRaw, error) { return ifaces, nil },
			DiskStatFunc:   func(string) (uint64, uint64, error) { return 1 << 30, 10 << 30, nil },
		})
	}

	t.Run("reject_symlink_os_release_single_override", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		target := filepath.Join(t.TempDir(), "secret")
		require.NoError(t, os.WriteFile(target, []byte("PRETTY_NAME=\"Evil\"\n"), 0o600))
		require.NoError(t, os.Remove(osRel))
		require.NoError(t, os.Symlink(target, osRel))

		_, err := newCollector(procRoot, sysRoot, osRel, nil).Collect(context.Background())
		require.ErrorIs(t, err, safeio.ErrSymlink)
	})

	t.Run("reject_symlink_proc_cpuinfo", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		cpuPath := filepath.Join(procRoot, "cpuinfo")
		target := filepath.Join(t.TempDir(), "target")
		require.NoError(t, os.WriteFile(target, []byte("processor : 0\n"), 0o600))
		require.NoError(t, os.Remove(cpuPath))
		require.NoError(t, os.Symlink(target, cpuPath))

		_, err := newCollector(procRoot, sysRoot, osRel, nil).Collect(context.Background())
		require.ErrorIs(t, err, safeio.ErrSymlink)
	})

	t.Run("reject_symlink_proc_mounts_without_pid_mounts", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		mountsPath := filepath.Join(procRoot, "mounts")
		target := filepath.Join(t.TempDir(), "target")
		require.NoError(t, os.WriteFile(target, []byte("/dev/sda1 / ext4 rw 0 0\n"), 0o600))
		require.NoError(t, os.Remove(mountsPath))
		require.NoError(t, os.Symlink(target, mountsPath))

		_, err := newCollector(procRoot, sysRoot, osRel, nil).Collect(context.Background())
		require.ErrorIs(t, err, safeio.ErrSymlink)
	})

	t.Run("reject_symlink_sys_net_operstate", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		opPath := filepath.Join(sysRoot, "class", "net", "eth0", "operstate")
		target := filepath.Join(t.TempDir(), "target")
		require.NoError(t, os.WriteFile(target, []byte("up\n"), 0o600))
		require.NoError(t, os.Remove(opPath))
		require.NoError(t, os.Symlink(target, opPath))

		_, err := newCollector(procRoot, sysRoot, osRel, sampleRFCInterfaces()).Collect(context.Background())
		require.ErrorIs(t, err, safeio.ErrSymlink)
	})

	t.Run("reject_path_traversal_interface_names", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		for _, badName := range []string{"", ".", "..", "../evil", "eth0/../../etc", "eth0\\bad", "eth0\x00"} {
			_, err := newCollector(procRoot, sysRoot, osRel, []NetInterfaceRaw{{Name: badName}}).Collect(context.Background())
			require.Error(t, err, "expected error for interface %q", badName)
		}
	})

	t.Run("reject_oversized_proc_meminfo", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		big := "MemTotal: 1024 kB\n#" + strings.Repeat("a", maxProcFileBytes+128) + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte(big), 0o600))

		_, err := newCollector(procRoot, sysRoot, osRel, nil).Collect(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exceeds")
	})

	t.Run("reject_canceled_context", func(t *testing.T) {
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, baseOpts)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := newCollector(procRoot, sysRoot, osRel, nil).Collect(ctx)
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestHostInfoNonLinuxFallbackDeterminism(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("non-linux fallback is only active on !linux platforms")
	}

	now := time.Date(2026, 11, 28, 12, 30, 0, 0, time.UTC)
	collector := NewHostInfoCollector(HostInfoConfig{
		Clock:      func() time.Time { return now },
		HostnameFn: func() (string, error) { return "mac-dev.example.com", nil },
	})

	first, err := collector.Collect(context.Background())
	require.NoError(t, err)
	second, err := collector.Collect(context.Background())
	require.NoError(t, err)

	assert.Equal(t, first, second)
	assert.Equal(t, now.Unix(), first.Timestamp)
	assert.Equal(t, "mac-dev.example.com", first.Hostname)
	assert.Equal(t, runtime.GOOS, first.OS)
	assert.Equal(t, runtime.GOARCH, first.Arch)
	assert.Positive(t, first.CPU.Cores)
	assert.NotNil(t, first.Disks)
	assert.NotNil(t, first.Interfaces)
	assert.Empty(t, first.Disks)
	assert.Empty(t, first.Interfaces)
}

func TestHostInfoParserEdgeCases(t *testing.T) {
	now := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)

	baseOpts := func() hostInfoFixtureOpts {
		return hostInfoFixtureOpts{
			osRelease:     "PRETTY_NAME=\"Debian 12\"\nID=debian\n",
			kernel:        "6.1.0\n",
			uptime:        "100.0 100.0\n",
			cpuinfo:       "processor : 0\nmodel name : TestCPU\n",
			meminfo:       "MemTotal: 1000000 kB\nMemAvailable: 500000 kB\n",
			mounts:        "/dev/sda1 / ext4 rw 0 0\n",
			tcpCC:         "bbr\n",
			sockstat:      "TCP: inuse 1\nUDP: inuse 1\n",
			sockstat6:     "TCP6: inuse 0\nUDP6: inuse 0\n",
			eth0Operstate: "up\n",
			eth0MTU:       "1500\n",
			omitWG0Sysfs:  true,
		}
	}

	newCollector := func(procRoot, sysRoot, osRel string) HostInfoCollector {
		return NewHostInfoCollector(HostInfoConfig{
			ProcRoot:       procRoot,
			SysRoot:        sysRoot,
			OSReleasePaths: []string{osRel},
			Clock:          func() time.Time { return now },
			HostnameFn:     func() (string, error) { return "edge.example.com", nil },
			InterfacesFn:   func() ([]NetInterfaceRaw, error) { return nil, nil },
			DiskStatFunc:   func(string) (uint64, uint64, error) { return 1 << 30, 10 << 30, nil },
			OS:             "linux",
			Arch:           "amd64",
		})
	}

	t.Run("os_release_alpine_version_id_fallback", func(t *testing.T) {
		opts := baseOpts()
		opts.osRelease = "NAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.20.3\n"
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, opts)

		info, err := newCollector(procRoot, sysRoot, osRel).Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Alpine Linux 3.20.3", info.Distro)
		assert.Equal(t, "alpine", info.DistroID)
	})

	t.Run("os_release_whitespace_pretty_name_falls_back_to_name_version_id", func(t *testing.T) {
		opts := baseOpts()
		opts.osRelease = "PRETTY_NAME=\"   \"\nNAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.20.3\n"
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, opts)

		info, err := newCollector(procRoot, sysRoot, osRel).Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Alpine Linux 3.20.3", info.Distro)
		assert.Equal(t, "alpine", info.DistroID)
	})

	t.Run("proc_uptime_rejects_nan_inf_and_uint64_overflow", func(t *testing.T) {
		for _, badUptime := range []string{
			"NaN 0.0\n",
			"Inf 0.0\n",
			"+Inf 0.0\n",
			"1e30 0.0\n",
			"18446744073709551616.0 0.0\n",
			"1e308 0.0\n",
		} {
			t.Run(strings.TrimSpace(badUptime), func(t *testing.T) {
				opts := baseOpts()
				opts.uptime = badUptime
				procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, opts)

				_, err := newCollector(procRoot, sysRoot, osRel).Collect(context.Background())
				require.Error(t, err)
				assert.Contains(t, err.Error(), "invalid /proc/uptime value")
			})
		}
	})

	t.Run("proc_meminfo_saturating_add_prevents_uint64_wraparound", func(t *testing.T) {
		maxKiB := math.MaxUint64 / 1024
		opts := baseOpts()
		opts.meminfo = fmt.Sprintf(
			"MemTotal: 1000000 kB\nMemFree: %d kB\nBuffers: 1 kB\nCached: 1 kB\n",
			maxKiB,
		)
		procRoot, sysRoot, osRel := buildHostInfoFixtureTree(t, opts)

		info, err := newCollector(procRoot, sysRoot, osRel).Collect(context.Background())
		require.NoError(t, err)
		assert.Equal(t, uint64(1000000*1024), info.Memory.RAMTotalBytes)
		assert.Equal(t, uint64(1000000*1024), info.Memory.RAMAvailBytes)
		assert.Zero(t, info.Memory.RAMUsedBytes)
	})
}

func mustTestCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	ip, ipNet, err := net.ParseCIDR(cidr)
	require.NoError(t, err)
	return &net.IPNet{IP: ip, Mask: ipNet.Mask}
}

func TestDetectPublicIPsFromInterfaces(t *testing.T) {
	t.Parallel()

	t.Run("prefers_physical_nic_and_filters_private_virtual_and_down", func(t *testing.T) {
		ifaces := []NetInterfaceRaw{
			{
				Name:  "lo",
				Flags: net.FlagUp | net.FlagLoopback,
				Addrs: []net.Addr{mustTestCIDR(t, "127.0.0.1/8"), mustTestCIDR(t, "::1/128")},
			},
			{
				Name:  "docker0",
				Flags: net.FlagUp,
				Addrs: []net.Addr{mustTestCIDR(t, "198.51.100.99/24")},
			},
			{
				Name:  "wg0",
				Flags: net.FlagUp,
				Addrs: []net.Addr{mustTestCIDR(t, "203.0.113.99/32"), mustTestCIDR(t, "fd00:db8::1/64")},
			},
			{
				Name:  "eth1",
				Flags: 0, // down
				Addrs: []net.Addr{mustTestCIDR(t, "192.0.2.88/24")},
			},
			{
				Name:  "custom0",
				Flags: net.FlagUp,
				Addrs: []net.Addr{mustTestCIDR(t, "192.0.2.50/24"), mustTestCIDR(t, "2001:db8::50/64")},
			},
			{
				Name:  "ens3",
				Flags: net.FlagUp,
				Addrs: []net.Addr{
					mustTestCIDR(t, "10.250.0.10/24"),
					mustTestCIDR(t, "100.64.0.10/10"),
					mustTestCIDR(t, "169.254.1.10/16"),
					mustTestCIDR(t, "192.168.1.10/24"),
					mustTestCIDR(t, "fe80::1/64"),
					mustTestCIDR(t, "fd00:db8::10/64"),
					mustTestCIDR(t, "::ffff:198.51.100.77/128"),
					mustTestCIDR(t, "198.51.100.10/24"),
					mustTestCIDR(t, "2001:db8::10/64"),
				},
			},
		}

		got := detectPublicIPsFromInterfaces(func() ([]NetInterfaceRaw, error) { return ifaces, nil })
		assert.Equal(t, "198.51.100.10", got.IPv4)
		assert.Equal(t, "2001:db8::10", got.IPv6)
	})

	t.Run("nat_host_with_only_private_ips_returns_empty", func(t *testing.T) {
		ifaces := []NetInterfaceRaw{
			{
				Name:  "eth0",
				Flags: net.FlagUp,
				Addrs: []net.Addr{
					mustTestCIDR(t, "10.250.0.5/24"),
					mustTestCIDR(t, "172.28.240.5/28"),
					mustTestCIDR(t, "100.64.1.2/10"),
					mustTestCIDR(t, "fd00:db8::5/64"),
					mustTestCIDR(t, "fe80::5/64"),
				},
			},
		}
		got := detectPublicIPsFromInterfaces(func() ([]NetInterfaceRaw, error) { return ifaces, nil })
		assert.Empty(t, got.IPv4)
		assert.Empty(t, got.IPv6)
	})

	t.Run("ipv4_mapped_and_zoned_addrs_rejected", func(t *testing.T) {
		ifaces := []NetInterfaceRaw{
			{
				Name:  "eth0",
				Flags: net.FlagUp,
				Addrs: []net.Addr{
					mustTestCIDR(t, "::ffff:203.0.113.5/128"),
					&net.IPAddr{IP: net.ParseIP("2001:db8::1"), Zone: "eth0"},
				},
			},
		}
		got := detectPublicIPsFromInterfaces(func() ([]NetInterfaceRaw, error) { return ifaces, nil })
		assert.Empty(t, got.IPv4)
		assert.Empty(t, got.IPv6)
	})
}
