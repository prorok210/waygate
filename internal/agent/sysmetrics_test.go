package agent

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func writeProcFixtures(t *testing.T, root, stat, meminfo, netdev, loadavg, uptime string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "net"), 0o700); err != nil {
		t.Fatalf("mkdir proc/net: %v", err)
	}
	files := map[string]string{
		"stat":    stat,
		"meminfo": meminfo,
		"net/dev": netdev,
		"loadavg": loadavg,
		"uptime":  uptime,
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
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
	if err != nil {
		t.Fatalf("Collect #1: %v", err)
	}
	if m1.CPUPct != 0 {
		t.Fatalf("first CPUPct = %v, want 0", m1.CPUPct)
	}
	if m1.MemTotalBytes != 4194304*1024 || m1.MemAvailBytes != 3145728*1024 || m1.MemUsedBytes != 1048576*1024 {
		t.Fatalf("unexpected memory metrics: total=%d avail=%d used=%d", m1.MemTotalBytes, m1.MemAvailBytes, m1.MemUsedBytes)
	}
	// Non-loopback sum: eth0 + wg0 (lo excluded).
	if m1.NetRxBytes != 1200000 || m1.NetTxBytes != 600000 {
		t.Fatalf("unexpected net counters: rx=%d tx=%d", m1.NetRxBytes, m1.NetTxBytes)
	}
	if m1.NetRxBps != 0 || m1.NetTxBps != 0 {
		t.Fatalf("first net rates should be 0, got rx=%d tx=%d", m1.NetRxBps, m1.NetTxBps)
	}
	if m1.DiskUsedBytes != 25<<30 || m1.DiskTotalBytes != 100<<30 || math.Abs(m1.DiskUsedPct-25.0) > 1e-6 {
		t.Fatalf("unexpected disk metrics: %+v", m1)
	}
	if m1.Load1 != 0.42 || m1.Load5 != 0.35 || m1.Load15 != 0.28 || m1.UptimeSec != 86400 {
		t.Fatalf("unexpected load/uptime: %+v", m1)
	}

	// Second snapshot 10 seconds later:
	// CPU delta: total += (200+0+100+600+100) = 1000, idle += (600+100) = 700 -> busy = 300/1000 = 30.0%.
	// Net delta: rx += 50000 -> 5000 Bps; tx += 25000 -> 2500 Bps.
	now = now.Add(10 * time.Second)
	stat2 := "cpu  1200 100 500 8600 600 0 0 0 90 10\n"
	net2 := "Inter-|   Receive                                                |  Transmit\n" +
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n" +
		"    lo: 19999999  2000    0    0    0     0          0         0 19999999   2000    0    0    0     0       0          0\n" +
		"  eth0: 1040000    520    0    0    0     0          0         0   520000    420    0    0    0     0       0          0\n" +
		"   wg0: 210000     110    0    0    0     0          0         0   105000     85    0    0    0     0       0          0\n"
	writeProcFixtures(t, procDir, stat2, mem1, net2, load1, uptime1)

	m2, err := collector.Collect()
	if err != nil {
		t.Fatalf("Collect #2: %v", err)
	}
	if math.Abs(m2.CPUPct-30.0) > 1e-6 {
		t.Fatalf("second CPUPct = %v, want 30.0", m2.CPUPct)
	}
	if m2.NetRxBps != 5000 || m2.NetTxBps != 2500 {
		t.Fatalf("second net rates = rx:%d tx:%d, want rx:5000 tx:2500", m2.NetRxBps, m2.NetTxBps)
	}

	// Third snapshot simulates counter reset (lower values) — must not underflow!
	now = now.Add(5 * time.Second)
	writeProcFixtures(t, procDir, stat1, mem1, net1, load1, uptime1)
	m3, err := collector.Collect()
	if err != nil {
		t.Fatalf("Collect #3: %v", err)
	}
	if m3.CPUPct != 0 || m3.NetRxBps != 0 || m3.NetTxBps != 0 {
		t.Fatalf("expected 0 on counter wrap/reset, got cpu=%v rx=%d tx=%d", m3.CPUPct, m3.NetRxBps, m3.NetTxBps)
	}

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
	if err != nil {
		t.Fatalf("Collect fallback: %v", err)
	}
	if m.MemAvailBytes != 600*1024 || m.MemUsedBytes != 400*1024 {
		t.Fatalf("unexpected fallback mem: avail=%d used=%d", m.MemAvailBytes, m.MemUsedBytes)
	}

	// Malformed loadavg fails closed.
	if err := os.WriteFile(filepath.Join(procDir, "loadavg"), []byte("bad"), 0o600); err != nil {
		t.Fatalf("write bad loadavg: %v", err)
	}
	if _, err := collector.Collect(); err == nil {
		t.Fatalf("expected error on malformed loadavg")
	}
}
