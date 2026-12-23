package metrics

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeProcFixtures(t *testing.T, root, stat, meminfo, netdev, loadavg, uptime string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "net"), 0o700))
	files := map[string]string{
		"stat":    stat,
		"meminfo": meminfo,
		"net/dev": netdev,
		"loadavg": loadavg,
		"uptime":  uptime,
	}
	for rel, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600))
	}
}

func TestSysMetricsCollectorFixturesAndRates(t *testing.T) {
	procDir := t.TempDir()
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	stat1 := "cpu  1000 100 400 8000 500 0 0 0 50 10\ncpu0 500 50 200 4000 250 0 0 0 25 5\n"
	mem1 := "MemTotal:       4194304 kB\nMemFree:        1048576 kB\nMemAvailable:   3145728 kB\n"
	net1 := "Inter-|   Receive                                                |  Transmit\n" +
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n" +
		"    lo: 9999999   1000    0    0    0     0          0         0  9999999   1000    0    0    0     0       0          0\n" +
		"  eth0: 1000000    500    0    0    0     0          0         0   500000    400    0    0    0     0       0          0\n" +
		"   wg0:200000      100    0    0    0     0          0         0   100000     80    0    0    0     0       0          0\n"
	load1 := "0.42 0.35 0.28 1/120 555\n"
	uptime1 := "86400.75 170000.00\n"

	writeProcFixtures(t, procDir, stat1, mem1, net1, load1, uptime1)

	collector := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		DiskPath: "/",
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 25 << 30, 100 << 30, nil
		},
	})

	// First snapshot establishes baseline: CPU% and Net Bps rates are 0.
	m1, err := collector.Collect()
	require.NoError(t, err)
	assert.Zero(t, m1.CPUPct)
	assert.Equal(t, uint64(4194304*1024), m1.MemTotalBytes)
	assert.Equal(t, uint64(3145728*1024), m1.MemAvailBytes)
	assert.Equal(t, uint64(1048576*1024), m1.MemUsedBytes)
	// Only physical interface eth0 is summed; lo and wg0 are excluded.
	assert.Equal(t, uint64(1000000), m1.NetRxBytes)
	assert.Equal(t, uint64(500000), m1.NetTxBytes)
	assert.Zero(t, m1.NetRxBps)
	assert.Zero(t, m1.NetTxBps)
	assert.Equal(t, uint64(25<<30), m1.DiskUsedBytes)
	assert.Equal(t, uint64(100<<30), m1.DiskTotalBytes)
	assert.InDelta(t, 25.0, m1.DiskUsedPct, 1e-6)
	assert.InDelta(t, 0.42, m1.Load1, 1e-9)
	assert.InDelta(t, 0.35, m1.Load5, 1e-9)
	assert.InDelta(t, 0.28, m1.Load15, 1e-9)
	assert.Equal(t, uint64(86400), m1.UptimeSec)

	// Second snapshot 10 seconds later:
	// CPU delta: total += (200+0+100+600+100) = 1000, idle += (600+100) = 700 -> busy = 300/1000 = 30.0%.
	// Net delta (eth0 only, wg0 excluded): rx += 40000 -> 4000 Bps; tx += 20000 -> 2000 Bps.
	now = now.Add(10 * time.Second)
	stat2 := "cpu  1200 100 500 8600 600 0 0 0 90 10\n"
	net2 := "Inter-|   Receive                                                |  Transmit\n" +
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n" +
		"    lo: 19999999  2000    0    0    0     0          0         0 19999999   2000    0    0    0     0       0          0\n" +
		"  eth0: 1040000    520    0    0    0     0          0         0   520000    420    0    0    0     0       0          0\n" +
		"   wg0: 210000     110    0    0    0     0          0         0   105000     85    0    0    0     0       0          0\n"
	writeProcFixtures(t, procDir, stat2, mem1, net2, load1, uptime1)

	m2, err := collector.Collect()
	require.NoError(t, err)
	assert.InDelta(t, 30.0, m2.CPUPct, 1e-6)
	assert.Equal(t, uint64(4000), m2.NetRxBps)
	assert.Equal(t, uint64(2000), m2.NetTxBps)

	// Third snapshot simulates counter reset (lower values) — must not underflow!
	now = now.Add(5 * time.Second)
	writeProcFixtures(t, procDir, stat1, mem1, net1, load1, uptime1)
	m3, err := collector.Collect()
	require.NoError(t, err)
	assert.Zero(t, m3.CPUPct)
	assert.Zero(t, m3.NetRxBps)
	assert.Zero(t, m3.NetTxBps)

	// Concurrent Collect calls must be race-free.
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, cerr := collector.Collect(); cerr != nil {
				t.Errorf("concurrent Collect: %v", cerr)
			}
		}()
	}
	wg.Wait()
}

func TestSysMetricsMemFallbackAndErrors(t *testing.T) {
	procDir := t.TempDir()
	// No MemAvailable line -> fallback to MemFree + Buffers + Cached.
	writeProcFixtures(
		t,
		procDir,
		"cpu  10 0 5 85 0 0 0 0\n",
		"MemTotal: 1000 kB\nMemFree: 200 kB\nBuffers: 100 kB\nCached: 300 kB\n",
		"h1\nh2\neth0: 10 0 0 0 0 0 0 0 20 0 0 0 0 0 0 0\n",
		"0.10 0.20 0.30 1/50 10\n",
		"123.4 200.0\n",
	)
	collector := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 0, 0, nil
		},
	})
	m, err := collector.Collect()
	require.NoError(t, err)
	assert.Equal(t, uint64(600*1024), m.MemAvailBytes)
	assert.Equal(t, uint64(400*1024), m.MemUsedBytes)

	// Malformed loadavg fails closed.
	require.NoError(t, os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("bad"), 0o600))
	_, err = collector.Collect()
	require.Error(t, err)
}

func TestSysMetricsExcludesVirtualAndTunnelInterfaces(t *testing.T) {
	procDir := t.TempDir()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	netHeader := "Inter-|   Receive                                                |  Transmit\n" +
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n"
	stat := "cpu  1000 0 200 8800 0 0 0 0\n"
	mem := "MemTotal: 4194304 kB\nMemAvailable: 3145728 kB\n"
	load := "0.10 0.10 0.10 1/50 10\n"
	uptime := "1000.0 2000.0\n"

	virtualIfaces := []string{
		"lo", "wg0", "wg1", "tun0", "tap0", "veth1a2b", "docker0",
		"br-deadbeef", "virbr0", "cni0", "flannel.1", "tailscale0",
		"sit0", "gre0", "ip6tnl0", "ip6gre0", "vxlan0", "ifb0", "dummy0",
	}

	buildNetDev := func(ethRx, ethTx, ensRx, ensTx, virtOffset uint64) string {
		b := netHeader
		b += "  eth0: " + formatNetDevLine(ethRx, ethTx)
		b += "  ens5: " + formatNetDevLine(ensRx, ensTx)
		for i, name := range virtualIfaces {
			vRx := uint64(500000+i*1000) + virtOffset
			vTx := uint64(300000+i*1000) + virtOffset
			b += "  " + name + ": " + formatNetDevLine(vRx, vTx)
		}
		return b
	}

	writeProcFixtures(t, procDir, stat, mem, buildNetDev(1000, 2000, 3000, 4000, 0), load, uptime)
	collector := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 10 << 30, 50 << 30, nil
		},
	})

	m1, err := collector.Collect()
	require.NoError(t, err)
	assert.Equal(t, uint64(4000), m1.NetRxBytes, "only eth0 + ens5 rx must be counted")
	assert.Equal(t, uint64(6000), m1.NetTxBytes, "only eth0 + ens5 tx must be counted")

	now = now.Add(5 * time.Second)
	writeProcFixtures(t, procDir, stat, mem, buildNetDev(11000, 7000, 8000, 9000, 999999), load, uptime)

	m2, err := collector.Collect()
	require.NoError(t, err)
	// Delta: eth0 (+10000 rx, +5000 tx) + ens5 (+5000 rx, +5000 tx) = +15000 rx, +10000 tx over 5s.
	assert.Equal(t, uint64(19000), m2.NetRxBytes)
	assert.Equal(t, uint64(16000), m2.NetTxBytes)
	assert.Equal(t, uint64(3000), m2.NetRxBps)
	assert.Equal(t, uint64(2000), m2.NetTxBps)
}

func formatNetDevLine(rxBytes, txBytes uint64) string {
	return strconv.FormatUint(rxBytes, 10) + " 100 0 0 0 0 0 0 " + strconv.FormatUint(txBytes, 10) + " 100 0 0 0 0 0 0\n"
}
