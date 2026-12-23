package agent

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	mirrorStateFileName    = "mirrors.json"
	headerHWID             = "X-HWID"
	maxMirrorHWIDHeaderLen = 256
)

const (
	defaultFixtureNetDev = "h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n"
	defaultFixtureUptime = "3600.0 7000.0\n"
)

func writeProcFixtures(t *testing.T, root, stat, meminfo, loadavg string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "net"), 0o700))
	files := map[string]string{
		"stat":    stat,
		"meminfo": meminfo,
		"net/dev": defaultFixtureNetDev,
		"loadavg": loadavg,
		"uptime":  defaultFixtureUptime,
	}
	for rel, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600))
	}
}

func mustTestCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	ip, ipNet, err := net.ParseCIDR(cidr)
	require.NoError(t, err)
	return &net.IPNet{IP: ip, Mask: ipNet.Mask}
}

func helperSpec(t *testing.T, rtDir, coreType, mode string, reloadSig syscall.Signal) CoreProcessSpec {
	t.Helper()
	coreDir := filepath.Join(rtDir, coreType)
	require.NoError(t, os.MkdirAll(coreDir, 0o700))
	cfgPath := filepath.Join(coreDir, "config.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{}`), 0o600))
	return CoreProcessSpec{
		CoreType:     coreType,
		BinaryPath:   os.Args[0],
		Args:         []string{"-test.run=TestSupervisorHelperProcess", "--", "--helper-mode=" + mode},
		ConfigPath:   cfgPath,
		WorkDir:      coreDir,
		ReloadSignal: reloadSig,
	}
}

func extractIPPort(addr net.Addr) (netip.Addr, uint16, bool) {
	tcpAddr, ok := addr.(*net.TCPAddr)
	if !ok || tcpAddr == nil || tcpAddr.IP == nil {
		return netip.Addr{}, 0, false
	}
	ip, ok := netip.AddrFromSlice(tcpAddr.IP)
	if !ok {
		return netip.Addr{}, 0, false
	}
	return ip.Unmap(), uint16(tcpAddr.Port), true
}
