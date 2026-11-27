package ipmgmt

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	examplePluginOnce sync.Once
	examplePluginDir  string
	examplePluginErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if examplePluginDir != "" {
		_ = os.RemoveAll(examplePluginDir)
	}
	os.Exit(code)
}

func sharedExamplePluginsDir(t *testing.T) string {
	t.Helper()
	examplePluginOnce.Do(func() {
		dir, err := os.MkdirTemp("", "waygate-ipmgmt-plugins-*")
		if err != nil {
			examplePluginErr = err
			return
		}
		if err := os.Chmod(dir, 0o750); err != nil {
			examplePluginErr = err
			return
		}
		for _, name := range []string{"example-vm", "example-dns"} {
			binPath := filepath.Join(dir, name)
			cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/waygate-provider-example")
			if out, bErr := cmd.CombinedOutput(); bErr != nil {
				examplePluginErr = fmt.Errorf("build %s: %w: %s", name, bErr, string(out))
				return
			}
			if err := os.Chmod(binPath, 0o750); err != nil {
				examplePluginErr = err
				return
			}
			warm := exec.Command(binPath)
			warm.Stdin = strings.NewReader(`{"protocol_version":1,"action":"manifest"}`)
			if out, wErr := warm.CombinedOutput(); wErr != nil {
				examplePluginErr = fmt.Errorf("warm %s: %w: %s", name, wErr, string(out))
				return
			}
		}
		examplePluginDir = dir
	})
	require.NoError(t, examplePluginErr)
	return examplePluginDir
}

func TestRegistryBuiltinsAndPluginLifecycle(t *testing.T) {
	ctx := context.Background()
	pluginDir := sharedExamplePluginsDir(t)

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	descs := reg.ListDescriptors()
	require.Len(t, descs, 6)
	assert.Equal(t, []string{"manual", "hetzner", "sprintbox", "cloudflare", "example-dns", "example-vm"}, []string{
		descs[0].Kind, descs[1].Kind, descs[2].Kind, descs[3].Kind, descs[4].Kind, descs[5].Kind,
	})

	vmDesc, ok := reg.GetDescriptor("example-vm")
	require.True(t, ok)
	assert.Equal(t, SourcePlugin, vmDesc.Source)
	assert.Equal(t, CategoryVM, vmDesc.Category)
	assert.True(t, vmDesc.Capabilities.CanAllocateIP)

	dnsDesc, ok := reg.GetDescriptor("example-dns")
	require.True(t, ok)
	assert.Equal(t, SourcePlugin, dnsDesc.Source)
	assert.Equal(t, CategoryDNS, dnsDesc.Category)
	assert.True(t, dnsDesc.Capabilities.CanManageDNS)

	// Built-in NewProvider remains backwards compatible.
	builtinMan, err := NewProvider(ProviderKindManual, nil)
	require.NoError(t, err)
	assert.Equal(t, ProviderKindManual, builtinMan.Kind())

	// Validation negative cases before & during subprocess validate.
	_, err = reg.NewProvider("example-vm", map[string]string{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = reg.NewProvider("example-vm", map[string]string{"api_token": "ok", "unknown": "x"})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = reg.NewProvider("example-vm", map[string]string{"api_token": "ok", "region": "ap-south"})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = reg.NewProvider("example-vm", map[string]string{"api_token": "invalid-token"})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Real VM plugin subprocess lifecycle: allocate_ip -> assign_ip -> release_ip.
	vmProvAny, err := reg.NewProvider("example-vm", map[string]string{
		"api_token": "example-vm-secret-tok",
		"region":    "eu-central",
	})
	require.NoError(t, err)
	vmProv, ok := vmProvAny.(IPProvider)
	require.True(t, ok)
	_, isDNS := vmProvAny.(DNSProvider)
	assert.False(t, isDNS)

	alloc, err := vmProv.AllocateIP(ctx, AllocateRequest{Family: FamilyIPv4, ServerID: "srv-42", IPType: "primary"})
	require.NoError(t, err)
	assert.Equal(t, "ex-ipv4-200", alloc.ID)
	assert.Equal(t, "203.0.113.200", alloc.IP)
	assert.Equal(t, FamilyIPv4, alloc.Family)

	require.NoError(t, vmProv.AssignIP(ctx, AssignRequest{IPID: alloc.ID, IP: alloc.IP, ServerID: "srv-42"}))
	require.NoError(t, vmProv.ReleaseIP(ctx, alloc.ID))

	// Real DNS plugin subprocess lifecycle: update_records.
	dnsProvAny, err := reg.NewProvider("example-dns", map[string]string{
		"api_token": "example-dns-secret-tok",
		"zone_id":   "zone-example-001",
	})
	require.NoError(t, err)
	dnsProv, ok := dnsProvAny.(DNSProvider)
	require.True(t, ok)
	_, isVM := dnsProvAny.(IPProvider)
	assert.False(t, isVM)

	changes, err := dnsProv.UpdateRecords(ctx, DNSUpdateRequest{
		Records: []DNSRecord{{Type: "A", Name: "edge.example.com", Content: "203.0.113.200", TTL: 120}},
	})
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.Equal(t, "198.51.100.10", changes[0].PreviousContent)
	assert.Equal(t, "203.0.113.200", changes[0].NewContent)
}

func TestRotationManagerWithVMAndDNSPluginsEndToEnd(t *testing.T) {
	ctx := context.Background()
	pluginDir := sharedExamplePluginsDir(t)

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	vmProv, err := reg.NewProvider("example-vm", map[string]string{"api_token": "vm-tok"})
	require.NoError(t, err)
	dnsProv, err := reg.NewProvider("example-dns", map[string]string{"api_token": "dns-tok", "zone_id": "zone-1"})
	require.NoError(t, err)

	st := newMemRotationStore()
	nodes := &memNodeUpdater{nodes: map[int64]*NodeRecord{
		1: {ID: 1, Name: "exit-plugin", Role: "exit", PublicIPv4: "198.51.100.10", RealitySNI: "edge.example.com", Enabled: true},
	}}
	reconciler := &mockReconciler{}
	prober := NewMockProber(t)
	prober.EXPECT().Probe(ctx, ProbeTarget{
		NodeID:   1,
		NodeName: "exit-plugin",
		IP:       "203.0.113.200",
		Family:   FamilyIPv4,
		Port:     443,
		SNI:      "edge.example.com",
	}).Return(CheckResult{NodeID: 1, IP: "203.0.113.200", Family: FamilyIPv4, Port: 443, OK: true, RTTMs: 12, Detail: "ok"}).Once()

	resolver := &mapProviderResolver{providers: map[int64]Provider{
		10: vmProv,
		20: dnsProv,
	}}
	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      st,
		Nodes:      nodes,
		Reconciler: reconciler,
		Prober:     prober,
		Providers:  resolver,
	})
	require.NoError(t, err)

	vmID := int64(10)
	dnsID := int64(20)
	rot, err := mgr.Plan(ctx, "admin", PlanRequest{
		NodeID:        1,
		ProviderID:    &vmID,
		DNSProviderID: &dnsID,
		AllocateIPv4:  true,
		ServerID:      "srv-1",
		SkipGateProbe: true,
		DNSRecords:    []DNSPlanRecord{{Name: "edge.example.com", Family: FamilyIPv4}},
	})
	require.NoError(t, err)
	assert.Equal(t, StatePlanned, rot.State)
	assert.Contains(t, rot.PlanJSON, `"example-vm"`)

	gateRes, err := mgr.Gate(ctx, "admin", rot.ID)
	require.NoError(t, err)
	assert.True(t, gateRes.Passed)

	cutRot, err := mgr.Cutover(ctx, "admin", rot.ID)
	require.NoError(t, err)
	assert.Equal(t, StateVerifying, cutRot.State)
	assert.Equal(t, "203.0.113.200", cutRot.NewIPv4)
	assert.Equal(t, "203.0.113.200", nodes.nodes[1].PublicIPv4)

	verRes, err := mgr.Verify(ctx, "admin", rot.ID)
	require.NoError(t, err)
	assert.True(t, verRes.OK)
	assert.Equal(t, StateCompleted, verRes.Rotation.State)

	// Also verify rollback on a second rotation restores old IP and DNS and releases allocated IP!
	nodes.nodes[1].PublicIPv4 = "198.51.100.55"
	rot2, err := mgr.Plan(ctx, "admin", PlanRequest{
		NodeID:        1,
		ProviderID:    &vmID,
		DNSProviderID: &dnsID,
		AllocateIPv4:  true,
		ServerID:      "srv-1",
		SkipGateProbe: true,
		DNSRecords:    []DNSPlanRecord{{Name: "edge.example.com", Family: FamilyIPv4}},
	})
	require.NoError(t, err)
	_, err = mgr.Gate(ctx, "admin", rot2.ID)
	require.NoError(t, err)
	_, err = mgr.Cutover(ctx, "admin", rot2.ID)
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.200", nodes.nodes[1].PublicIPv4)

	rbRot, err := mgr.Rollback(ctx, "admin", rot2.ID)
	require.NoError(t, err)
	assert.Equal(t, StateRolledBack, rbRot.State)
	assert.Equal(t, "198.51.100.55", nodes.nodes[1].PublicIPv4)
}

func TestPluginLoaderSecurityAndCollisions(t *testing.T) {
	ctx := context.Background()

	// Empty or missing providers_dir loads 0 plugins without error.
	regEmpty := NewRegistry()
	require.NoError(t, regEmpty.LoadPluginsDir(ctx, ""))
	require.NoError(t, regEmpty.LoadPluginsDir(ctx, filepath.Join(t.TempDir(), "does-not-exist")))
	assert.Len(t, regEmpty.ListDescriptors(), 4)

	t.Run("rejects symlink providers_dir and symlink entries", func(t *testing.T) {
		base := t.TempDir()
		realDir := filepath.Join(base, "real")
		require.NoError(t, os.MkdirAll(realDir, 0o750))
		symDir := filepath.Join(base, "sym-providers")
		require.NoError(t, os.Symlink(realDir, symDir))

		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, symDir), ErrInvalidConfig)
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, filepath.Join(symDir, "nested")), ErrInvalidConfig)

		target := filepath.Join(base, "target-bin")
		require.NoError(t, os.WriteFile(target, []byte("#!/bin/sh\n"), 0o750))
		require.NoError(t, os.Symlink(target, filepath.Join(realDir, "sym-plugin")))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, realDir), ErrInvalidConfig)
	})

	t.Run("rejects world-writable directory and executable", func(t *testing.T) {
		base := t.TempDir()
		wwDir := filepath.Join(base, "ww-dir")
		require.NoError(t, os.MkdirAll(wwDir, 0o755))
		require.NoError(t, os.Chmod(wwDir, 0o777))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, wwDir), ErrInvalidConfig)

		dir := filepath.Join(base, "safe-dir")
		require.NoError(t, os.MkdirAll(dir, 0o750))
		wwBin := filepath.Join(dir, "ww-plugin")
		require.NoError(t, os.WriteFile(wwBin, []byte("#!/bin/sh\n"), 0o755))
		require.NoError(t, os.Chmod(wwBin, 0o757))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dir), ErrInvalidConfig)
	})

	t.Run("ignores non-executable files and subdirectories", func(t *testing.T) {
		dirIgnore := filepath.Join(t.TempDir(), "ignore")
		require.NoError(t, os.MkdirAll(dirIgnore, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dirIgnore, "README.md"), []byte("# docs"), 0o640))
		require.NoError(t, os.MkdirAll(filepath.Join(dirIgnore, "nested-dir"), 0o750))
		script := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"custom-vm","category":"vm","display_name":"Custom VM","capabilities":{"can_allocate_ip":true},"fields":[]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirIgnore, "custom-vm"), []byte(script), 0o750))
		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dirIgnore))
		assert.Len(t, reg.ListDescriptors(), 5)
	})

	t.Run("rejects built-in kind collision and duplicate plugin kind", func(t *testing.T) {
		dirCollision := filepath.Join(t.TempDir(), "collision")
		require.NoError(t, os.MkdirAll(dirCollision, 0o750))
		script := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"hetzner","category":"vm","display_name":"Fake Hetzner","capabilities":{"can_allocate_ip":true},"fields":[]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirCollision, "fake-hetzner"), []byte(script), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirCollision), ErrInvalidConfig)

		dirDup := filepath.Join(t.TempDir(), "dup")
		require.NoError(t, os.MkdirAll(dirDup, 0o750))
		dupScript := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"dup-plugin","category":"vm","display_name":"Dup","capabilities":{"can_allocate_ip":true},"fields":[]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirDup, "dup-a"), []byte(dupScript), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dirDup, "dup-b"), []byte(dupScript), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirDup), ErrInvalidConfig)
	})
}

func TestPluginTimeoutKillsProcessGroupAndScrubsSecrets(t *testing.T) {
	ctx := context.Background()
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	require.NoError(t, os.MkdirAll(pluginDir, 0o750))
	pidFile := filepath.Join(t.TempDir(), "child.pid")

	// Script supports manifest, validate (echoing secret on error), and allocate_ip (spawns orphan sleep child).
	secretPlugin := filepath.Join(pluginDir, "slow-secret")
	script := fmt.Sprintf(`#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"slow-secret","category":"vm","display_name":"Slow Secret","capabilities":{"can_allocate_ip":true},"fields":[{"key":"api_token","label":"Token","type":"password","secret":true,"required":true}]}}'
    ;;
  *'"action":"validate"'*)
    if echo "$req" | grep -q 'bad-secret-value-xyz'; then
      echo 'leaked stderr bad-secret-value-xyz' >&2
      echo '{"ok":false,"error":"rejected bad-secret-value-xyz"}'
      exit 1
    fi
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"allocate_ip"'*)
    sleep 30 &
    echo $! > %q
    wait
    ;;
esac
`, pidFile)
	require.NoError(t, os.WriteFile(secretPlugin, []byte(script), 0o750))

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	// Secret must be scrubbed from both plugin error and stderr!
	secretVal := "bad-secret-value-xyz"
	_, err := reg.NewProvider("slow-secret", map[string]string{"api_token": secretVal})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), secretVal)
	assert.Contains(t, err.Error(), "[REDACTED]")

	// Timeout must kill the entire process group including the spawned sleep child!
	provAny, err := reg.NewProvider("slow-secret", map[string]string{"api_token": "good-secret"}, WithTimeout(300*time.Millisecond))
	require.NoError(t, err)
	vmProv, ok := provAny.(IPProvider)
	require.True(t, ok)

	allocCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	_, err = vmProv.AllocateIP(allocCtx, AllocateRequest{Family: FamilyIPv4})
	require.Error(t, err)

	require.FileExists(t, pidFile)
	rawPID, readErr := os.ReadFile(pidFile)
	require.NoError(t, readErr)
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	require.NoError(t, parseErr)
	// Poll briefly for OS process table cleanup after SIGKILL to -pgid.
	assert.Eventually(t, func() bool {
		return syscall.Kill(pid, 0) != nil
	}, 2*time.Second, 25*time.Millisecond, "orphan child pid %d should be killed with process group", pid)
}

func TestPluginOutputValidationAndSizeLimits(t *testing.T) {
	ctx := context.Background()
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	require.NoError(t, os.MkdirAll(pluginDir, 0o750))

	badPlugin := filepath.Join(pluginDir, "bad-output")
	script := `#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"bad-output","category":"vm","display_name":"Bad Output","capabilities":{"can_allocate_ip":true},"fields":[]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"allocate_ip"'*)
    if echo "$req" | grep -q '"ipv6"'; then
      # Flood stdout > 1 MiB
      dd if=/dev/zero bs=4096 count=300 2>/dev/null | tr '\0' 'a'
    else
      # Return RFC 1918 private IP (must be rejected fail-closed)
      echo '{"ok":true,"result":{"id":"bad-1","ip":"10.0.0.5","family":"ipv4"}}'
    fi
    ;;
esac
`
	require.NoError(t, os.WriteFile(badPlugin, []byte(script), 0o750))

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	provAny, err := reg.NewProvider("bad-output", nil)
	require.NoError(t, err)
	vmProv, ok := provAny.(IPProvider)
	require.True(t, ok)

	_, err = vmProv.AllocateIP(ctx, AllocateRequest{Family: FamilyIPv4})
	require.ErrorIs(t, err, ErrInvalidIP)

	_, err = vmProv.AllocateIP(ctx, AllocateRequest{Family: FamilyIPv6})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds")
}
