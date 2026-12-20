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
	assert.Equal(t, []string{"hetzner", "sprintbox", "webdock", "cloudflare", "example-dns", "example-vm"}, []string{
		descs[0].Kind, descs[1].Kind, descs[2].Kind, descs[3].Kind, descs[4].Kind, descs[5].Kind,
	})

	vmDesc, ok := reg.GetDescriptor("example-vm")
	require.True(t, ok)
	assert.Equal(t, SourcePlugin, vmDesc.Source)
	assert.Equal(t, CategoryVM, vmDesc.Category)
	assert.True(t, vmDesc.Capabilities.CanAllocateIP)
	assert.True(t, vmDesc.Capabilities.CanRotateIP)
	assert.True(t, vmDesc.Capabilities.CanRebootServer)
	assert.True(t, vmDesc.Capabilities.CanDiscoverServers)
	assert.Equal(t, []string{"allocate_ip", "assign_ip", "release_ip"}, vmDesc.Capabilities.RotationFlow)
	require.Len(t, vmDesc.NodeFields, 5)
	assert.Equal(t, "server_id", vmDesc.NodeFields[0].Key)
	assert.Equal(t, []string{
		"server_id",
		"datacenter",
		"home_location",
		"primary_ip_id_ipv4",
		"primary_ip_id_ipv6",
	}, fieldKeys(vmDesc.NodeFields))

	dnsDesc, ok := reg.GetDescriptor("example-dns")
	require.True(t, ok)
	assert.Equal(t, SourcePlugin, dnsDesc.Source)
	assert.Equal(t, CategoryDNS, dnsDesc.Category)
	assert.True(t, dnsDesc.Capabilities.CanManageDNS)
	assert.False(t, dnsDesc.Capabilities.CanRotateIP)
	assert.False(t, dnsDesc.Capabilities.CanRebootServer)
	assert.False(t, dnsDesc.Capabilities.CanDiscoverServers)
	assert.Empty(t, dnsDesc.Capabilities.RotationFlow)
	require.Len(t, dnsDesc.NodeFields, 2)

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

	// Capabilities slice immutability and RebootServer / RotatePrimaryIP actions on example-vm.
	vmCaps := vmProvAny.Capabilities()
	vmCaps.RotationFlow[0] = "tampered"
	assert.Equal(t, []string{"allocate_ip", "assign_ip", "release_ip"}, vmProvAny.Capabilities().RotationFlow)

	rebooter, ok := vmProvAny.(ServerRebooter)
	require.True(t, ok)
	rbRes, err := rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-42"})
	require.NoError(t, err)
	assert.True(t, rbRes.Rebooted)
	assert.Equal(t, "srv-42", rbRes.ServerID)
	assert.Equal(t, "ex-reboot-1", rbRes.ActionID)

	rotator, ok := vmProvAny.(PrimaryIPRotator)
	require.True(t, ok)
	rotRes, err := rotator.RotatePrimaryIP(ctx, RotatePrimaryIPRequest{Family: FamilyIPv4, ServerID: "srv-42"})
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.200", rotRes.NewIP)
	assert.Equal(t, "198.51.100.10", rotRes.OldIP)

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
		1: {ID: 1, Name: "node-plugin", PublicIPv4: "198.51.100.10", RealitySNI: "edge.example.com", Enabled: true},
	}}
	reconciler := &mockReconciler{}
	prober := NewMockProber(t)
	prober.EXPECT().Probe(ctx, ProbeTarget{
		NodeID:   1,
		NodeName: "node-plugin",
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

	t.Run("rejects built-in kind collision, duplicate plugin kind, and secrets in node_fields", func(t *testing.T) {
		dirCollision := filepath.Join(t.TempDir(), "collision")
		require.NoError(t, os.MkdirAll(dirCollision, 0o750))
		script := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"hetzner","category":"vm","display_name":"Fake Hetzner","capabilities":{"can_allocate_ip":true},"fields":[]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirCollision, "fake-hetzner"), []byte(script), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirCollision), ErrInvalidConfig)

		dirWebdockCollision := filepath.Join(t.TempDir(), "collision-webdock")
		require.NoError(t, os.MkdirAll(dirWebdockCollision, 0o750))
		wdScript := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"webdock","category":"vm","display_name":"Fake Webdock","capabilities":{"can_allocate_ip":true},"fields":[]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirWebdockCollision, "fake-webdock"), []byte(wdScript), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirWebdockCollision), ErrInvalidConfig)

		dirSecretNode := filepath.Join(t.TempDir(), "secret-node-field")
		require.NoError(t, os.MkdirAll(dirSecretNode, 0o750))
		secretNodeScript := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"bad-node-secret","category":"vm","display_name":"Bad Node","capabilities":{"can_allocate_ip":true},"fields":[],"node_fields":[{"key":"node_secret","label":"Secret","type":"text","secret":true}]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirSecretNode, "bad-node-secret"), []byte(secretNodeScript), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirSecretNode), ErrInvalidConfig)

		dirPwdNode := filepath.Join(t.TempDir(), "pwd-node-field")
		require.NoError(t, os.MkdirAll(dirPwdNode, 0o750))
		pwdNodeScript := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"bad-node-pwd","category":"vm","display_name":"Bad Pwd","capabilities":{"can_allocate_ip":true},"fields":[],"node_fields":[{"key":"node_pwd","label":"Password","type":"password"}]}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirPwdNode, "bad-node-pwd"), []byte(pwdNodeScript), 0o750))
		require.ErrorIs(t, NewRegistry().LoadPluginsDir(ctx, dirPwdNode), ErrInvalidConfig)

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

func TestPluginV1CompatAndCapabilitiesValidation(t *testing.T) {
	ctx := context.Background()

	t.Run("v1 plugin omitting new capabilities defaults false and rejects reboot/rotate without exec", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plugins")
		require.NoError(t, os.MkdirAll(dir, 0o750))
		marker := filepath.Join(t.TempDir(), "should-not-exist")
		script := fmt.Sprintf(`#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"legacy-vm","category":"vm","display_name":"Legacy VM","capabilities":{"can_allocate_ip":true},"fields":[]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *)
    touch %q
    echo '{"ok":false,"error":"unexpected action"}'
    exit 1
    ;;
esac
`, marker)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "legacy-vm"), []byte(script), 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))
		provAny, err := reg.NewProvider("legacy-vm", nil)
		require.NoError(t, err)

		caps := provAny.Capabilities()
		assert.True(t, caps.CanAllocateIP)
		assert.False(t, caps.CanRotateIP)
		assert.False(t, caps.CanRebootServer)
		assert.Empty(t, caps.RotationFlow)

		rebooter, ok := provAny.(ServerRebooter)
		require.True(t, ok)
		_, err = rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-1"})
		require.ErrorIs(t, err, ErrUnsupported)
		require.ErrorIs(t, err, ErrInvalidConfig)

		rotator, ok := provAny.(PrimaryIPRotator)
		require.True(t, ok)
		_, err = rotator.RotatePrimaryIP(ctx, RotatePrimaryIPRequest{ServerID: "srv-1"})
		require.ErrorIs(t, err, ErrUnsupported)
		require.ErrorIs(t, err, ErrInvalidConfig)

		_, statErr := os.Stat(marker)
		assert.True(t, os.IsNotExist(statErr), "unsupported plugin actions must not spawn subprocess")
	})

	t.Run("rejects invalid dns capabilities and bad rotation_flow", func(t *testing.T) {
		badManifests := []string{
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-dns-rb","category":"dns","display_name":"Bad DNS","capabilities":{"can_manage_dns":true,"can_reboot_server":true},"fields":[]}}`,
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-dns-rot","category":"dns","display_name":"Bad DNS","capabilities":{"can_manage_dns":true,"can_rotate_ip":true},"fields":[]}}`,
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-dns-flow","category":"dns","display_name":"Bad DNS","capabilities":{"can_manage_dns":true,"rotation_flow":["step1"]},"fields":[]}}`,
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-vm-flow-nocap","category":"vm","display_name":"Bad VM","capabilities":{"can_allocate_ip":true,"rotation_flow":["step1"]},"fields":[]}}`,
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-vm-flow-empty","category":"vm","display_name":"Bad VM","capabilities":{"can_allocate_ip":true,"can_rotate_ip":true,"rotation_flow":["   "]},"fields":[]}}`,
			`{"ok":true,"result":{"protocol_version":1,"kind":"bad-vm-flow-ctrl","category":"vm","display_name":"Bad VM","capabilities":{"can_allocate_ip":true,"can_rotate_ip":true,"rotation_flow":["step\u0007"]},"fields":[]}}`,
		}
		for i, payload := range badManifests {
			dir := filepath.Join(t.TempDir(), "plugins")
			require.NoError(t, os.MkdirAll(dir, 0o750))
			script := "#!/bin/sh\necho '" + payload + "'\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("bad-%d", i)), []byte(script), 0o750))
			err := NewRegistry().LoadPluginsDir(ctx, dir)
			require.ErrorIs(t, err, ErrInvalidConfig, "manifest %d should be rejected", i)
		}
	})

	t.Run("reboot_server scrubs secrets, kills timed out pgid, and rotate_ip rejects private IP", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plugins")
		require.NoError(t, os.MkdirAll(dir, 0o750))
		pidFile := filepath.Join(t.TempDir(), "rb.pid")

		script := fmt.Sprintf(`#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"adv-vm","category":"vm","display_name":"Adv VM","capabilities":{"can_allocate_ip":true,"can_rotate_ip":true,"can_reboot_server":true,"rotation_flow":["step1"]},"fields":[{"key":"api_token","label":"Token","type":"password","secret":true,"required":true}]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"reboot_server"'*)
    if echo "$req" | grep -q 'srv-leak'; then
      echo 'stderr leak tok-rb-secret-123' >&2
      echo '{"ok":false,"error":"reboot error tok-rb-secret-123"}'
      exit 1
    fi
    sleep 30 &
    echo $! > %q
    wait
    ;;
  *'"action":"rotate_ip"'*)
    echo '{"ok":true,"result":{"old_ip_id":"ip-1","new_ip_id":"ip-2","new_ip":"10.250.0.5","family":"ipv4","server_id":"srv-1"}}'
    ;;
esac
`, pidFile)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "adv-vm"), []byte(script), 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))

		provAny, err := reg.NewProvider("adv-vm", map[string]string{"api_token": "tok-rb-secret-123"}, WithTimeout(250*time.Millisecond))
		require.NoError(t, err)

		rebooter, ok := provAny.(ServerRebooter)
		require.True(t, ok)

		// Secret scrubbed on reboot error.
		_, err = rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-leak"})
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "tok-rb-secret-123")
		assert.Contains(t, err.Error(), "[REDACTED]")

		// Timeout kills child pgid.
		rbCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		_, err = rebooter.RebootServer(rbCtx, RebootServerRequest{ServerID: "srv-slow"})
		require.Error(t, err)

		require.FileExists(t, pidFile)
		rawPID, readErr := os.ReadFile(pidFile)
		require.NoError(t, readErr)
		pid, parseErr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
		require.NoError(t, parseErr)
		assert.Eventually(t, func() bool {
			return syscall.Kill(pid, 0) != nil
		}, 2*time.Second, 25*time.Millisecond)

		// rotate_ip returning private IP rejected fail-closed.
		rotator, ok := provAny.(PrimaryIPRotator)
		require.True(t, ok)
		_, err = rotator.RotatePrimaryIP(ctx, RotatePrimaryIPRequest{Family: FamilyIPv4, ServerID: "srv-1"})
		require.ErrorIs(t, err, ErrInvalidIP)
	})

	t.Run("validatePluginRotateResult rejects control chars in old_ip and clears invalid old_ip, and RebootServer fails on error/failed status", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plugins")
		require.NoError(t, os.MkdirAll(dir, 0o750))

		script := `#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"edge-vm","category":"vm","display_name":"Edge VM","capabilities":{"can_allocate_ip":true,"can_rotate_ip":true,"can_reboot_server":true,"rotation_flow":["step1"]},"fields":[]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"reboot_server"'*)
    if echo "$req" | grep -q 'srv-status-error'; then
      echo '{"ok":true,"result":{"server_id":"srv-status-error","action_id":"act-1","status":"error","rebooted":false}}'
    elif echo "$req" | grep -q 'srv-status-failed'; then
      echo '{"ok":true,"result":{"server_id":"srv-status-failed","action_id":"act-2","status":"FAILED","rebooted":false}}'
    else
      echo '{"ok":true,"result":{"server_id":"srv-status-running","action_id":"act-3","status":"running","rebooted":false}}'
    fi
    ;;
  *'"action":"rotate_ip"'*)
    if echo "$req" | grep -q 'srv-old-ctrl'; then
      printf '{"ok":true,"result":{"old_ip_id":"ip-1","old_ip":"198.51.100.10\\nFAKE_AUDIT_LINE","new_ip_id":"ip-2","new_ip":"203.0.113.200","family":"ipv4","server_id":"srv-old-ctrl"}}\n'
    else
      echo '{"ok":true,"result":{"old_ip_id":"ip-1","old_ip":"10.250.0.5","new_ip_id":"ip-2","new_ip":"203.0.113.200","family":"ipv4","server_id":"srv-old-priv"}}'
    fi
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "edge-vm"), []byte(script), 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))
		provAny, err := reg.NewProvider("edge-vm", nil)
		require.NoError(t, err)

		rotator, ok := provAny.(PrimaryIPRotator)
		require.True(t, ok)

		// Control characters in old_ip must be rejected fail-closed.
		_, err = rotator.RotatePrimaryIP(ctx, RotatePrimaryIPRequest{Family: FamilyIPv4, ServerID: "srv-old-ctrl"})
		require.ErrorIs(t, err, ErrInvalidConfig)
		assert.Contains(t, err.Error(), "control characters")

		// Non-public / invalid old_ip without control chars must be cleared rather than leaked.
		resPrivOld, err := rotator.RotatePrimaryIP(ctx, RotatePrimaryIPRequest{Family: FamilyIPv4, ServerID: "srv-old-priv"})
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.200", resPrivOld.NewIP)
		assert.Empty(t, resPrivOld.OldIP)

		// RebootServer must fail closed on status="error" or "failed" when rebooted=false, even with action_id set.
		rebooter, ok := provAny.(ServerRebooter)
		require.True(t, ok)

		_, err = rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-status-error"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed with status")

		_, err = rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-status-failed"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed with status")

		// Non-error async status with action_id remains accepted.
		rbRunning, err := rebooter.RebootServer(ctx, RebootServerRequest{ServerID: "srv-status-running"})
		require.NoError(t, err)
		assert.Equal(t, "act-3", rbRunning.ActionID)
		assert.Equal(t, "running", rbRunning.Status)
		assert.False(t, rbRunning.Rebooted)
	})

	t.Run("dns plugin optional can_manage_txt works and legacy plugin rejects ErrUnsupported", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plugins")
		require.NoError(t, os.MkdirAll(dir, 0o750))

		scriptTXT := `#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"txt-dns","category":"dns","display_name":"TXT DNS","capabilities":{"can_manage_dns":true,"can_manage_txt":true},"fields":[{"key":"token","label":"Token","type":"password","secret":true,"required":true}]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"upsert_txt_record"'*)
    echo '{"ok":true,"result":{"zone_id":"z-1","record_id":"txt-1","name":"_acme-challenge.m.example.com","content":"val-1","ttl":120,"created":true}}'
    ;;
  *'"action":"delete_txt_record"'*)
    echo '{"ok":true,"result":{}}'
    ;;
esac
`
		scriptNoTXT := `#!/bin/sh
read -r req
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"legacy-dns","category":"dns","display_name":"Legacy DNS","capabilities":{"can_manage_dns":true},"fields":[]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "txt-dns"), []byte(scriptTXT), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "legacy-dns"), []byte(scriptNoTXT), 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))

		txtProvAny, err := reg.NewProvider("txt-dns", map[string]string{"token": "sec"})
		require.NoError(t, err)
		assert.True(t, txtProvAny.Capabilities().CanManageTXT)
		txtProv, ok := txtProvAny.(TXTRecordProvider)
		require.True(t, ok)
		ch, err := txtProv.UpsertTXTRecord(ctx, TXTUpsertRequest{
			Name:    "_acme-challenge.m.example.com",
			Content: "val-1",
		})
		require.NoError(t, err)
		assert.Equal(t, "txt-1", ch.RecordID)
		require.NoError(t, txtProv.DeleteTXTRecord(ctx, TXTDeleteRequest{
			Name: "_acme-challenge.m.example.com",
		}))

		legProvAny, err := reg.NewProvider("legacy-dns", nil)
		require.NoError(t, err)
		assert.False(t, legProvAny.Capabilities().CanManageTXT)
		legTXT, ok := legProvAny.(TXTRecordProvider)
		require.True(t, ok)
		_, err = legTXT.UpsertTXTRecord(ctx, TXTUpsertRequest{
			Name:    "_acme-challenge.m.example.com",
			Content: "val-1",
		})
		require.ErrorIs(t, err, ErrUnsupported)
		err = legTXT.DeleteTXTRecord(ctx, TXTDeleteRequest{
			Name: "_acme-challenge.m.example.com",
		})
		require.ErrorIs(t, err, ErrUnsupported)
	})
}

func TestPluginServerDiscoveryAndBackwardCompatibility(t *testing.T) {
	t.Parallel()

	t.Run("example-vm list_servers and get_server succeed", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		dir := t.TempDir()
		require.NoError(t, os.Chmod(dir, 0o750))
		vmBin := filepath.Join(dir, "example-vm")
		buildCmd := exec.Command("go", "build", "-o", vmBin, "../../cmd/waygate-provider-example")
		out, err := buildCmd.CombinedOutput()
		require.NoError(t, err, "build waygate-provider-example: %s", string(out))
		require.NoError(t, os.Chmod(vmBin, 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))
		prov, err := reg.NewProvider("example-vm", map[string]string{"api_token": "tok"})
		require.NoError(t, err)

		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		servers, err := disc.ListServers(ctx)
		require.NoError(t, err)
		require.Len(t, servers, 3)
		assert.Equal(t, "ex-srv-1", servers[0].ID)
		assert.Equal(t, "running", servers[0].Status)
		assert.Equal(t, "198.51.100.10", servers[0].PublicIPv4)
		assert.Equal(t, "2001:db8::10", servers[0].PublicIPv6)

		srv2, err := disc.GetServer(ctx, "ex-srv-2")
		require.NoError(t, err)
		assert.Equal(t, "off", srv2.Status)
		assert.Equal(t, "203.0.113.200", srv2.PublicIPv4)

		_, err = disc.GetServer(ctx, "ex-srv-missing")
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("legacy v1 plugin without can_discover_servers never spawns subprocess", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		dir := t.TempDir()
		require.NoError(t, os.Chmod(dir, 0o750))
		marker := filepath.Join(t.TempDir(), "invoked.txt")
		script := fmt.Sprintf(`#!/bin/sh
req=$(cat)
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"legacy-vm","category":"vm","display_name":"Legacy VM","capabilities":{"can_allocate_ip":true,"can_manage_dns":false,"requires_manual_ip":false}}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *)
    echo "$req" >> %q
    echo '{"ok":false,"error":"should not run"}'
    ;;
esac
`, marker)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "legacy-vm"), []byte(script), 0o750))

		reg := NewRegistry()
		require.NoError(t, reg.LoadPluginsDir(ctx, dir))
		desc, ok := reg.GetDescriptor("legacy-vm")
		require.True(t, ok)
		assert.False(t, desc.Capabilities.CanDiscoverServers)

		prov, err := reg.NewProvider("legacy-vm", nil)
		require.NoError(t, err)
		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		_, err = disc.ListServers(ctx)
		require.ErrorIs(t, err, ErrUnsupported)
		_, err = disc.GetServer(ctx, "srv-1")
		require.ErrorIs(t, err, ErrUnsupported)

		_, statErr := os.Stat(marker)
		assert.True(t, os.IsNotExist(statErr), "legacy plugin must never be spawned for server discovery")
	})

	t.Run("dns plugin advertising can_discover_servers fails closed and bad IPs/secrets are blocked", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		dirBadDNS := t.TempDir()
		require.NoError(t, os.Chmod(dirBadDNS, 0o750))
		badDNSScript := `#!/bin/sh
echo '{"ok":true,"result":{"protocol_version":1,"kind":"bad-dns","category":"dns","display_name":"Bad DNS","capabilities":{"can_manage_dns":true,"can_discover_servers":true}}}'
`
		require.NoError(t, os.WriteFile(filepath.Join(dirBadDNS, "bad-dns"), []byte(badDNSScript), 0o750))
		regDNS := NewRegistry()
		err := regDNS.LoadPluginsDir(ctx, dirBadDNS)
		require.ErrorIs(t, err, ErrInvalidConfig)

		dirVM := t.TempDir()
		require.NoError(t, os.Chmod(dirVM, 0o750))
		const secret = "plugin-disc-secret-xyz"
		vmScript := `#!/bin/sh
req=$(cat)
case "$req" in
  *'"action":"manifest"'*)
    echo '{"ok":true,"result":{"protocol_version":1,"kind":"edge-disc","category":"vm","display_name":"Edge Disc","capabilities":{"can_allocate_ip":true,"can_discover_servers":true},"fields":[{"key":"api_token","label":"Token","type":"password","secret":true}]}}'
    ;;
  *'"action":"validate"'*)
    echo '{"ok":true,"result":{"valid":true}}'
    ;;
  *'"action":"list_servers"'*)
    echo '{"ok":true,"result":{"servers":[{"id":"s1","name":"priv","status":"running","public_ipv4":"10.250.0.5"}]}}'
    ;;
  *'"action":"get_server"'*)
    echo '{"ok":false,"error":"backend failed with ` + secret + `"}'
    exit 1
    ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(dirVM, "edge-disc"), []byte(vmScript), 0o750))
		regVM := NewRegistry()
		require.NoError(t, regVM.LoadPluginsDir(ctx, dirVM))
		prov, err := regVM.NewProvider("edge-disc", map[string]string{"api_token": secret})
		require.NoError(t, err)
		disc, ok := prov.(ServerDiscoverer)
		require.True(t, ok)

		_, err = disc.ListServers(ctx)
		require.ErrorIs(t, err, ErrInvalidIP)

		_, err = disc.GetServer(ctx, "s1")
		require.Error(t, err)
		assert.NotContains(t, err.Error(), secret)
		assert.Contains(t, err.Error(), "[REDACTED]")
	})
}

func TestPluginTestConnectionAndLegacyFallback(t *testing.T) {
	ctx := context.Background()
	pluginDir := sharedExamplePluginsDir(t)

	reg := NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(ctx, pluginDir))

	// 1. Built-in example-vm & example-dns plugins implement ConnectionTester via action "test".
	vmProv, err := reg.NewProviderContext(ctx, "example-vm", map[string]string{
		"api_token": "tok-example-vm",
		"region":    "eu-central",
	})
	require.NoError(t, err)
	vmTester, ok := vmProv.(ConnectionTester)
	require.True(t, ok)
	vmRes, err := vmTester.TestConnection(ctx)
	require.NoError(t, err)
	assert.True(t, vmRes.OK)
	assert.Equal(t, "eu-central", vmRes.AccountHint)
	assert.Contains(t, vmRes.Detail, "Example VM")

	dnsProv, err := reg.NewProviderContext(ctx, "example-dns", map[string]string{
		"api_token": "tok-example-dns",
		"zone_id":   "zone-example-007",
	})
	require.NoError(t, err)
	dnsTester, ok := dnsProv.(ConnectionTester)
	require.True(t, ok)
	dnsRes, err := dnsTester.TestConnection(ctx)
	require.NoError(t, err)
	assert.True(t, dnsRes.OK)
	assert.Equal(t, "zone-example-007", dnsRes.AccountHint)

	// 2. Legacy plugin returning "unsupported action" falls back cleanly to "validate",
	// and a plugin returning secret-bearing errors during "test" scrubs secrets.
	legacyDir, err := os.MkdirTemp("", "waygate-legacy-test-plugin-*")
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(legacyDir) }()
	require.NoError(t, os.Chmod(legacyDir, 0o750))

	legacyScript := filepath.Join(legacyDir, "legacy-vm")
	require.NoError(t, os.WriteFile(legacyScript, []byte(`#!/bin/sh
req=$(cat)
if echo "$req" | grep -q '"action":"manifest"'; then
  echo '{"ok":true,"result":{"protocol_version":1,"kind":"legacy-vm","category":"vm","display_name":"Legacy VM","description":"No test action","capabilities":{"can_allocate_ip":true},"fields":[{"key":"api_token","label":"API Token","type":"password","secret":true,"required":true}]}}'
  exit 0
fi
if echo "$req" | grep -q '"action":"validate"'; then
  if echo "$req" | grep -q 'fail-validate'; then
    echo '{"ok":false,"error":"validate failed with secret fail-validate"}'
    exit 1
  fi
  echo '{"ok":true,"result":{"valid":true}}'
  exit 0
fi
echo '{"ok":false,"error":"unsupported action \"test\""}'
exit 1
`), 0o750))

	secretErrScript := filepath.Join(legacyDir, "err-vm")
	require.NoError(t, os.WriteFile(secretErrScript, []byte(`#!/bin/sh
req=$(cat)
if echo "$req" | grep -q '"action":"manifest"'; then
  echo '{"ok":true,"result":{"protocol_version":1,"kind":"err-vm","category":"vm","display_name":"Err VM","description":"Fails test","capabilities":{"can_allocate_ip":true},"fields":[{"key":"api_token","label":"API Token","type":"password","secret":true,"required":true}]}}'
  exit 0
fi
if echo "$req" | grep -q '"action":"validate"'; then
  echo '{"ok":true,"result":{"valid":true}}'
  exit 0
fi
echo '{"ok":false,"error":"upstream rejected token super-secret-plugin-tok"}'
exit 1
`), 0o750))

	legacyReg := NewRegistry()
	require.NoError(t, legacyReg.LoadPluginsDir(ctx, legacyDir))

	legacyProv, err := legacyReg.NewProviderContext(ctx, "legacy-vm", map[string]string{"api_token": "tok-legacy-ok"})
	require.NoError(t, err)
	legacyTester, ok := legacyProv.(ConnectionTester)
	require.True(t, ok)
	fallbackRes, err := legacyTester.TestConnection(ctx)
	require.NoError(t, err)
	assert.True(t, fallbackRes.OK)
	assert.Contains(t, fallbackRes.Detail, "validate")

	errProv, err := legacyReg.NewProviderContext(ctx, "err-vm", map[string]string{"api_token": "super-secret-plugin-tok"})
	require.NoError(t, err)
	errTester, ok := errProv.(ConnectionTester)
	require.True(t, ok)
	errRes, testErr := errTester.TestConnection(ctx)
	require.Error(t, testErr)
	assert.False(t, errRes.OK)
	assert.NotContains(t, testErr.Error(), "super-secret-plugin-tok")
	assert.NotContains(t, errRes.Detail, "super-secret-plugin-tok")
	assert.Contains(t, errRes.Detail, "[REDACTED]")
}
