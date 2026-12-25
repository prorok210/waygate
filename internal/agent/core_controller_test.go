package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

type stoppableMockXrayRunner struct {
	mockXrayRunner
	versionErr error
	stopErr    error
	stopCalls  int
}

func (r *stoppableMockXrayRunner) Version(ctx context.Context) (string, error) {
	r.mu.Lock()
	verr := r.versionErr
	r.mu.Unlock()
	if verr != nil {
		return "", verr
	}
	return r.mockXrayRunner.Version(ctx)
}

func (r *stoppableMockXrayRunner) Stop(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopCalls++
	if r.stopErr != nil {
		return r.stopErr
	}
	r.running = false
	return nil
}

type stoppableMockHAProxyRunner struct {
	mockHAProxyRunner
	versionErr error
	stopErr    error
	stopCalls  int
}

func (r *stoppableMockHAProxyRunner) Version(ctx context.Context) (string, error) {
	r.mu.Lock()
	verr := r.versionErr
	r.mu.Unlock()
	if verr != nil {
		return "", verr
	}
	return r.mockHAProxyRunner.Version(ctx)
}

func (r *stoppableMockHAProxyRunner) Stop(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopCalls++
	if r.stopErr != nil {
		return r.stopErr
	}
	r.running = false
	return nil
}

func TestNoneCoreManagerOperationsFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr := NewNoneCoreManager()

	assert.Equal(t, CoreTypeNone, mgr.CoreType())
	caps := mgr.Capabilities()
	assert.False(t, caps.SupportsClientTermination)
	assert.False(t, caps.SupportsL4Passthrough)
	assert.False(t, caps.SupportsLiveUserSync)
	assert.False(t, caps.SupportsTrafficStats)
	assert.False(t, caps.SupportsGracefulReload)
	assert.False(t, caps.SupportsRawConfig)
	assert.False(t, caps.SupportsTemplateMode)
	assert.True(t, caps.SupportsTransitProbe)

	st := mgr.Status(ctx)
	assert.Equal(t, CoreTypeNone, st.CoreType)
	assert.False(t, st.CoreRunning)
	assert.Empty(t, st.CoreVersion)
	assert.Empty(t, st.ConfigHash)
	assert.Empty(t, st.ActiveInbounds)
	require.NotNil(t, st.Capabilities)

	got, err := mgr.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, got.CoreType)
	assert.False(t, got.CoreRunning)
	assert.Empty(t, got.Config)
	assert.Empty(t, got.ConfigHash)
	assert.Empty(t, got.ActiveInbounds)

	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{Config: "{}", ExpectedHash: strings.Repeat("a", 64)})
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)
	_, err = mgr.ApplyConfig(ctx, proto.ApplyCoreConfigRequest{CoreType: CoreTypeXray, Config: "{}", ExpectedHash: strings.Repeat("a", 64)})
	require.ErrorIs(t, err, ErrCoreTypeMismatch)

	_, err = mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{Config: "{}"})
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)
	_, err = mgr.ValidateConfig(ctx, proto.ValidateCoreConfigRequest{CoreType: CoreTypeHAProxy, Config: "global\n"})
	require.ErrorIs(t, err, ErrCoreTypeMismatch)

	_, err = mgr.Restart(ctx, proto.RestartCoreRequest{})
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)

	_, err = mgr.Reload(ctx)
	require.ErrorIs(t, err, ErrUnsupportedCoreOperation)
}

func TestExecRunnersSupervisorDelegation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	xRunner, err := NewExecXrayRunner(ExecXrayRunnerConfig{
		XrayBin: "/usr/local/bin/xray",
	})
	require.NoError(t, err)
	assert.Equal(t, "/usr/local/bin/xray", xRunner.BinaryPath())
	require.NoError(t, xRunner.Stop(ctx))
	running, err := xRunner.IsRunning(ctx)
	require.NoError(t, err)
	assert.False(t, running)
	id, err := xRunner.InstanceID(ctx)
	require.NoError(t, err)
	assert.Empty(t, id)
	require.ErrorIs(t, xRunner.Restart(ctx), ErrCoreUnavailable)

	hpRunner, err := NewExecHAProxyRunner(ExecHAProxyRunnerConfig{
		HAProxyBin: "/usr/sbin/haproxy",
	})
	require.NoError(t, err)
	assert.Equal(t, "/usr/sbin/haproxy", hpRunner.BinaryPath())
	require.NoError(t, hpRunner.Stop(ctx))
	require.ErrorIs(t, hpRunner.Restart(ctx), ErrCoreUnavailable)
	require.ErrorIs(t, hpRunner.Reload(ctx), ErrCoreUnavailable)

	sbRunner, err := NewExecSingboxRunner(ExecSingboxRunnerConfig{
		SingboxBin: "/usr/local/bin/sing-box",
	})
	require.NoError(t, err)
	assert.Equal(t, "/usr/local/bin/sing-box", sbRunner.BinaryPath())
	require.NoError(t, sbRunner.Stop(ctx))
	require.ErrorIs(t, sbRunner.Restart(ctx), ErrCoreUnavailable)
	require.ErrorIs(t, sbRunner.Reload(ctx), ErrCoreUnavailable)
}

func TestCoreControllerTransitionsPersistenceAndRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()
	statePath := filepath.Join(base, "state", "state.json")
	xrayCfgPath := filepath.Join(base, "xray", "config.json")
	hpCfgPath := filepath.Join(base, "haproxy", "haproxy.cfg")

	xRunner := &stoppableMockXrayRunner{
		mockXrayRunner: mockXrayRunner{running: false, version: "25.4.0"},
	}
	hpRunner := &stoppableMockHAProxyRunner{
		mockHAProxyRunner: mockHAProxyRunner{running: false, version: "2.8.10", instanceID: "hp-1:10:1"},
	}
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)

	// 1. Startup with default "none" succeeds even though xray/ and haproxy/ dirs do NOT exist!
	ctrl, err := NewCoreController(CoreControllerConfig{
		StatePath:                  statePath,
		Clock:                      func() time.Time { return now },
		XrayRunner:                 xRunner,
		XrayBin:                    "/usr/local/bin/xray",
		XrayConfigPath:             xrayCfgPath,
		XrayHealthCheckAttempts:    1,
		XrayHealthCheckInterval:    time.Millisecond,
		HAProxyRunner:              hpRunner,
		HAProxyBin:                 "/usr/sbin/haproxy",
		HAProxyConfigPath:          hpCfgPath,
		HAProxyHealthCheckAttempts: 1,
		HAProxyHealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, ctrl.Close()) }()

	assert.Equal(t, CoreTypeNone, ctrl.CoreType())
	_, statErr := os.Stat(filepath.Dir(xrayCfgPath))
	assert.True(t, os.IsNotExist(statErr), "xray dir must not be created while in none mode")
	_, statErr = os.Stat(filepath.Dir(hpCfgPath))
	assert.True(t, os.IsNotExist(statErr), "haproxy dir must not be created while in none mode")

	// InstalledCores detects installed binaries, neither managed yet.
	installed := ctrl.InstalledCores(ctx)
	require.Len(t, installed, 3)
	assert.Equal(t, CoreTypeXray, installed[0].Type)
	assert.True(t, installed[0].Available)
	assert.Equal(t, "25.4.0", installed[0].Version)
	assert.False(t, installed[0].Managed)
	assert.Equal(t, CoreTypeHAProxy, installed[1].Type)
	assert.True(t, installed[1].Available)
	assert.Equal(t, "2.8.10", installed[1].Version)
	assert.False(t, installed[1].Managed)
	assert.Equal(t, CoreTypeSingbox, installed[2].Type)
	assert.False(t, installed[2].Available)

	// 2. Activate none -> xray.
	actXray, err := ctrl.Activate(ctx, CoreTypeXray)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, actXray.CoreType)
	assert.Equal(t, CoreTypeNone, actXray.PreviousCoreType)
	assert.False(t, actXray.StoppedPrevious)
	assert.True(t, actXray.Active)
	assert.Equal(t, "25.4.0", actXray.CoreVersion)
	require.NotNil(t, actXray.Capabilities)
	assert.True(t, actXray.Capabilities.SupportsClientTermination)
	assert.True(t, actXray.Capabilities.SupportsCoreSwitch)
	assert.Equal(t, CoreTypeXray, ctrl.CoreType())

	// Verify state.json was persisted atomically with mode 0600 and parent dir 0700.
	dirInfo, err := os.Stat(filepath.Dir(statePath))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	stInfo, err := os.Stat(statePath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), stInfo.Mode().Perm())

	// Simulate Xray running now, then activate xray -> haproxy (must stop Xray!).
	xRunner.mu.Lock()
	xRunner.running = true
	xRunner.mu.Unlock()

	actHP, err := ctrl.Activate(ctx, CoreTypeHAProxy)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeHAProxy, actHP.CoreType)
	assert.Equal(t, CoreTypeXray, actHP.PreviousCoreType)
	assert.True(t, actHP.StoppedPrevious)
	assert.True(t, actHP.Active)
	assert.Equal(t, "2.8.10", actHP.CoreVersion)
	assert.Equal(t, CoreTypeHAProxy, ctrl.CoreType())
	assert.Equal(t, 1, xRunner.stopCalls)
	assert.False(t, xRunner.running)

	// 3. Startup precedence: persisted state.json ("haproxy") overrides explicit InitialCoreType ("xray")!
	ctrlReloaded, err := NewCoreController(CoreControllerConfig{
		InitialCoreType:   CoreTypeXray,
		StatePath:         statePath,
		XrayRunner:        xRunner,
		XrayConfigPath:    xrayCfgPath,
		HAProxyRunner:     hpRunner,
		HAProxyConfigPath: hpCfgPath,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, ctrlReloaded.Close()) }()
	assert.Equal(t, CoreTypeHAProxy, ctrlReloaded.CoreType())

	// 4. Simulate HAProxy running, then Stop() stops it without changing active core_type.
	hpRunner.mu.Lock()
	hpRunner.running = true
	hpRunner.mu.Unlock()
	stopResp, err := ctrl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopResp.Stopped)
	assert.Equal(t, CoreTypeHAProxy, stopResp.CoreType)
	assert.Empty(t, stopResp.Error)
	assert.Equal(t, 1, hpRunner.stopCalls)
	assert.Equal(t, CoreTypeHAProxy, ctrl.CoreType())

	// 5. Simulate HAProxy running again, then activate haproxy -> none (stops HAProxy and persists "none").
	hpRunner.mu.Lock()
	hpRunner.running = true
	hpRunner.mu.Unlock()
	actNone, err := ctrl.Activate(ctx, CoreTypeNone)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, actNone.CoreType)
	assert.Equal(t, CoreTypeHAProxy, actNone.PreviousCoreType)
	assert.True(t, actNone.StoppedPrevious)
	assert.True(t, actNone.Active)
	assert.Empty(t, actNone.CoreVersion)
	assert.Equal(t, 2, hpRunner.stopCalls)
	assert.Equal(t, CoreTypeNone, ctrl.CoreType())

	// Stop on none is idempotent.
	stopNone, err := ctrl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopNone.Stopped)
	assert.Equal(t, CoreTypeNone, stopNone.CoreType)
}

func TestCoreControllerFailureAndSymlinkRejection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()
	statePath := filepath.Join(base, "state", "state.json")

	// 1. Unavailable target binary fails closed WITHOUT stopping currently running core.
	xRunner := &stoppableMockXrayRunner{
		mockXrayRunner: mockXrayRunner{running: true, version: "25.4.0"},
	}
	hpRunner := &stoppableMockHAProxyRunner{
		mockHAProxyRunner: mockHAProxyRunner{running: false, version: ""},
		versionErr:        errors.New("exec: \"haproxy\": executable file not found"),
	}

	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType:   CoreTypeXray,
		StatePath:         statePath,
		XrayRunner:        xRunner,
		XrayConfigPath:    filepath.Join(base, "xray", "config.json"),
		HAProxyRunner:     hpRunner,
		HAProxyConfigPath: filepath.Join(base, "haproxy", "haproxy.cfg"),
		LookPathFn: func(file string) (string, error) {
			if strings.Contains(file, "xray") {
				return "/usr/local/bin/xray", nil
			}
			return "", errors.New("not found")
		},
		XrayBin:    "xray",
		HAProxyBin: "haproxy",
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, ctrl.Close()) }()

	_, err = ctrl.Activate(ctx, CoreTypeHAProxy)
	require.ErrorIs(t, err, ErrCoreUnavailable)
	assert.Equal(t, CoreTypeXray, ctrl.CoreType(), "active core must remain xray")
	assert.Equal(t, 0, xRunner.stopCalls, "previous running core must NOT be stopped when target is unavailable")
	assert.True(t, xRunner.running)

	// 2. Rollback if state.json is replaced by a symlink before Activate("none"):
	// Xray was stopped, state persist fails with ErrSymlink, rollback restarts Xray and keeps core_type == "xray"!
	require.NoError(t, os.MkdirAll(filepath.Dir(statePath), 0o700))
	decoy := filepath.Join(base, "decoy.json")
	require.NoError(t, os.WriteFile(decoy, []byte("{}"), 0o600))
	require.NoError(t, os.Symlink(decoy, statePath))

	_, err = ctrl.Activate(ctx, CoreTypeNone)
	require.ErrorIs(t, err, ErrSymlink)
	assert.Equal(t, CoreTypeXray, ctrl.CoreType(), "failed state persist must keep previous core_type")
	assert.Equal(t, 1, xRunner.stopCalls)
	assert.GreaterOrEqual(t, xRunner.restartCalls, 1, "rollback must attempt to restart previously stopped core")

	// 3. Startup fails closed on symlinked state.json.
	_, err = NewCoreController(CoreControllerConfig{
		StatePath: statePath,
	})
	require.ErrorIs(t, err, ErrSymlink)

	// 4. Startup fails closed on world-readable (0644) state.json.
	badPermPath := filepath.Join(base, "badperm", "state.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(badPermPath), 0o700))
	require.NoError(t, os.WriteFile(badPermPath, []byte(`{"version":1,"active_core_type":"none"}`), 0o644))
	_, err = NewCoreController(CoreControllerConfig{
		StatePath: badPermPath,
	})
	require.ErrorIs(t, err, ErrInsecurePermissions)

	// 5. Startup fails closed on unknown JSON field or invalid core_type in state.json.
	badJSONPath := filepath.Join(base, "badjson", "state.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(badJSONPath), 0o700))
	require.NoError(t, os.WriteFile(badJSONPath, []byte(`{"version":1,"active_core_type":"xray","evil":true}`), 0o600))
	_, err = NewCoreController(CoreControllerConfig{
		StatePath: badJSONPath,
	})
	require.Error(t, err)
}

func TestCoreControllerConcurrentRaceSafety(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()
	xRunner := &stoppableMockXrayRunner{mockXrayRunner: mockXrayRunner{running: true, version: "25.4.0"}}
	hpRunner := &stoppableMockHAProxyRunner{mockHAProxyRunner: mockHAProxyRunner{running: true, version: "2.8.10"}}

	ctrl, err := NewCoreController(CoreControllerConfig{
		StatePath:                  filepath.Join(base, "state", "state.json"),
		XrayRunner:                 xRunner,
		XrayConfigPath:             filepath.Join(base, "xray", "config.json"),
		XrayHealthCheckAttempts:    1,
		XrayHealthCheckInterval:    time.Millisecond,
		HAProxyRunner:              hpRunner,
		HAProxyConfigPath:          filepath.Join(base, "haproxy", "haproxy.cfg"),
		HAProxyHealthCheckAttempts: 1,
		HAProxyHealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, ctrl.Close()) }()

	var wg sync.WaitGroup
	for _, target := range []string{CoreTypeXray, CoreTypeHAProxy, CoreTypeNone, CoreTypeXray} {
		wg.Add(1)
		go func(ct string) {
			defer wg.Done()
			_, _ = ctrl.Activate(ctx, ct)
		}(target)
	}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = ctrl.Status(ctx)
			_ = ctrl.InstalledCores(ctx)
			_, _ = ctrl.CollectTraffic(ctx)
			_, _ = ctrl.GetConfig(ctx)
		}()
	}
	wg.Wait()
}

func TestServerAgentFirstNoneModeAndCoreSwitchOverMTLS(t *testing.T) {
	t.Parallel()
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 12, 4, 21, 0, 0, 0, time.UTC)

	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  100 0 50 850 0 0 0 0\n",
		"MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n",
		"0.40 0.25 0.15 1/80 123\n",
	)
	sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 10 << 30, 50 << 30, nil
		},
	})

	base := t.TempDir()
	xRunner := &stoppableMockXrayRunner{mockXrayRunner: mockXrayRunner{running: false, version: "25.4.0"}}
	hpRunner := &stoppableMockHAProxyRunner{mockHAProxyRunner: mockHAProxyRunner{running: false, version: "2.8.10"}}
	statePath := filepath.Join(base, "state", "state.json")

	ctrl, err := NewCoreController(CoreControllerConfig{
		StatePath:                  statePath,
		Clock:                      func() time.Time { return now },
		XrayRunner:                 xRunner,
		XrayBin:                    "/usr/local/bin/xray",
		XrayConfigPath:             filepath.Join(base, "xray", "config.json"),
		XrayHealthCheckAttempts:    1,
		XrayHealthCheckInterval:    time.Millisecond,
		HAProxyRunner:              hpRunner,
		HAProxyBin:                 "/usr/sbin/haproxy",
		HAProxyConfigPath:          filepath.Join(base, "haproxy", "haproxy.cfg"),
		HAProxyHealthCheckAttempts: 1,
		HAProxyHealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, ctrl.Close()) }()

	// Missing Xray binary on ExecProbeLauncher -> SupportsUpstreamProbe=false and 503 probe_unavailable.
	missingXrayLauncher := &ExecProbeLauncher{XrayBin: filepath.Join(base, "does-not-exist-xray")}
	prober, err := NewProber(ProberConfig{
		Launcher:        missingXrayLauncher,
		DefaultProbeURL: "https://example.com/ip",
	})
	require.NoError(t, err)

	// TransitProber works directly over TCP even when Xray is missing.
	tcpTarget, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = tcpTarget.Close() })
	go func() {
		for {
			c, aerr := tcpTarget.Accept()
			if aerr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	transitProber := NewTransitProber(TransitProberConfig{
		AllowPrivateForTest: true,
		Launcher:            missingXrayLauncher,
	})

	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		AgentVersion:  "0.4.0-test",
		TLSConfig:     bundle.serverTLS,
		CoreManager:   ctrl,
		SysMetrics:    sysMetrics,
		Prober:        prober,
		TransitProber: transitProber,
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	client, err := proto.NewAgentClient("https://"+ln.Addr().String(), bundle.clientTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// 1. Health in "none" mode reports core_configured=false, installed_cores, and accurate capabilities.
	health, err := client.Health(ctx)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, health.CoreType)
	assert.False(t, health.CoreConfigured)
	assert.False(t, health.CoreRunning)
	assert.False(t, health.XrayRunning)
	require.NotNil(t, health.Capabilities)
	assert.False(t, health.Capabilities.SupportsUpstreamProbe)
	assert.True(t, health.Capabilities.SupportsTransitProbe)
	assert.True(t, health.Capabilities.SupportsCoreSwitch)
	require.Len(t, health.InstalledCores, 3)

	// 2. Metrics in "none" mode return 200 OK with real host metrics and empty traffic.
	metrics, err := client.Metrics(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(4096), metrics.System.NetRxBytes)
	assert.InDelta(t, 0.40, metrics.System.Load1, 1e-9)
	assert.Empty(t, metrics.UserTraffic)
	assert.Empty(t, metrics.TrafficError)

	// 3. Direct TCP transit probe works in "none" mode without Xray.
	targetAddr, ok := tcpTarget.Addr().(*net.TCPAddr)
	require.True(t, ok)
	transitResp, err := client.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: targetAddr.IP.String(),
		Port:     targetAddr.Port,
		Mode:     proto.TransitProbeModeTCP,
	})
	require.NoError(t, err)
	assert.True(t, transitResp.OK)

	// 4. Upstream probe returns 503 probe_unavailable when xray binary is absent.
	_, err = client.ProbeUpstream(ctx, &proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
		TimeoutSec:   2,
	})
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.Equal(t, "probe_unavailable", apiErr.Code)

	// 5. Core config read is empty, mutating core ops return 409 unsupported_operation, legacy /xray/* returns 409 core_type_mismatch.
	getCfg, err := client.GetCoreConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, getCfg.CoreType)
	assert.Empty(t, getCfg.Config)

	_, err = client.ValidateCoreConfig(ctx, &proto.ValidateCoreConfigRequest{Config: "{}"})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "unsupported_operation", apiErr.Code)

	_, err = client.ApplyCoreConfig(ctx, &proto.ApplyCoreConfigRequest{Config: "{}", ExpectedHash: strings.Repeat("a", 64)})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "unsupported_operation", apiErr.Code)

	_, err = client.RestartCore(ctx, &proto.RestartCoreRequest{})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "unsupported_operation", apiErr.Code)

	_, err = client.RestartXray(ctx)
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "core_type_mismatch", apiErr.Code)

	// 6. Activate none -> xray -> haproxy -> none over mTLS.
	actX, err := client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: CoreTypeXray})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, actX.CoreType)
	assert.Equal(t, CoreTypeNone, actX.PreviousCoreType)
	assert.True(t, actX.Active)

	xRunner.mu.Lock()
	xRunner.running = true
	xRunner.mu.Unlock()

	actH, err := client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: CoreTypeHAProxy})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeHAProxy, actH.CoreType)
	assert.Equal(t, CoreTypeXray, actH.PreviousCoreType)
	assert.True(t, actH.StoppedPrevious)

	stopH, err := client.StopCore(ctx)
	require.NoError(t, err)
	assert.True(t, stopH.Stopped)
	assert.Equal(t, CoreTypeHAProxy, stopH.CoreType)

	actN, err := client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: CoreTypeNone})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeNone, actN.CoreType)
	assert.Equal(t, CoreTypeHAProxy, actN.PreviousCoreType)

	// 7. Wrong HTTP method on /core/activate and /core/stop returns 405 Method Not Allowed.
	rec405 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec405, httptest.NewRequest(http.MethodGet, proto.PathCoreActivate, nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec405.Code)
	assert.Equal(t, http.MethodPost, rec405.Header().Get("Allow"))

	recStop405 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recStop405, httptest.NewRequest(http.MethodGet, proto.PathCoreStop, nil))
	assert.Equal(t, http.StatusMethodNotAllowed, recStop405.Code)
	assert.Equal(t, http.MethodPost, recStop405.Header().Get("Allow"))
}

type blockingStopXrayRunner struct {
	stoppableMockXrayRunner
	stopEntered chan struct{}
	releaseStop chan struct{}
	enterOnce   sync.Once
}

func (r *blockingStopXrayRunner) Stop(ctx context.Context) error {
	r.enterOnce.Do(func() {
		close(r.stopEntered)
	})
	select {
	case <-r.releaseStop:
	case <-ctx.Done():
		return ctx.Err()
	}
	return r.stoppableMockXrayRunner.Stop(ctx)
}

func TestLegacyXrayEndpointsConcurrentCoreSwitchReturns409(t *testing.T) {
	t.Parallel()
	bundle := makeTestPKIBundle(t)

	cases := []struct {
		name       string
		targetCore string
	}{
		{name: "switch_xray_to_haproxy", targetCore: CoreTypeHAProxy},
		{name: "switch_xray_to_none", targetCore: CoreTypeNone},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			xRunner := &blockingStopXrayRunner{
				stoppableMockXrayRunner: stoppableMockXrayRunner{
					mockXrayRunner: mockXrayRunner{running: true, version: "25.4.0"},
				},
				stopEntered: make(chan struct{}),
				releaseStop: make(chan struct{}),
			}
			hpRunner := &stoppableMockHAProxyRunner{
				mockHAProxyRunner: mockHAProxyRunner{running: false, version: "2.8.10"},
			}

			ctrl, err := NewCoreController(CoreControllerConfig{
				InitialCoreType:            CoreTypeXray,
				StatePath:                  filepath.Join(base, "state", "state.json"),
				XrayRunner:                 xRunner,
				XrayConfigPath:             filepath.Join(base, "xray", "config.json"),
				XrayGRPCClient:             &mockGRPCClient{},
				XrayHealthCheckAttempts:    1,
				XrayHealthCheckInterval:    time.Millisecond,
				HAProxyRunner:              hpRunner,
				HAProxyConfigPath:          filepath.Join(base, "haproxy", "haproxy.cfg"),
				HAProxyHealthCheckAttempts: 1,
				HAProxyHealthCheckInterval: time.Millisecond,
			})
			require.NoError(t, err)
			defer func() { require.NoError(t, ctrl.Close()) }()

			srv, err := NewServer(ServerConfig{
				ListenAddr:  "127.0.0.1:9223",
				Role:        "node",
				TLSConfig:   bundle.serverTLS,
				CoreManager: ctrl,
			})
			require.NoError(t, err)

			// Start Activate(targetCore) in background; it holds ctrl.opMu.Lock() while blocked in Stop().
			actDone := make(chan error, 1)
			go func() {
				_, aerr := ctrl.Activate(context.Background(), tc.targetCore)
				actDone <- aerr
			}()

			select {
			case <-xRunner.stopEntered:
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for Activate to enter Stop")
			}

			// Fire both legacy /agent/v1/xray/users/sync and /agent/v1/xray/restart while Activate holds opMu.Lock().
			// Because opMu is held, both handlers wait until Activate completes the switch away from xray,
			// then MUST return 409 core_type_mismatch without restarting HAProxy or returning 500!
			syncBody := `{"inbounds":[{"tag":"direct-v4","users":[]}]}`
			syncRecCh := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, proto.PathXrayUsersSync, strings.NewReader(syncBody))
				srv.Handler().ServeHTTP(rec, req)
				syncRecCh <- rec
			}()

			restartRecCh := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, proto.PathXrayRestart, nil)
				srv.Handler().ServeHTTP(rec, req)
				restartRecCh <- rec
			}()

			// Give both handlers a moment to block on ctrl.opMu before releasing Activate.
			time.Sleep(30 * time.Millisecond)
			close(xRunner.releaseStop)

			require.NoError(t, <-actDone)
			assert.Equal(t, tc.targetCore, ctrl.CoreType())

			syncRec := <-syncRecCh
			assert.Equal(t, http.StatusConflict, syncRec.Code, "sync body=%s", syncRec.Body.String())
			var syncErr proto.ErrorResponse
			require.NoError(t, proto.DecodeStrict(syncRec.Body, &syncErr, 4096))
			assert.Equal(t, "core_type_mismatch", syncErr.Code)

			restartRec := <-restartRecCh
			assert.Equal(t, http.StatusConflict, restartRec.Code, "restart body=%s", restartRec.Body.String())
			var restartErr proto.ErrorResponse
			require.NoError(t, proto.DecodeStrict(restartRec.Body, &restartErr, 4096))
			assert.Equal(t, "core_type_mismatch", restartErr.Code)

			// HAProxy must NEVER be restarted by a legacy /agent/v1/xray/restart request.
			hpRunner.mu.Lock()
			hpRestarts := hpRunner.restartCalls
			hpReloads := hpRunner.reloadCalls
			hpRunner.mu.Unlock()
			assert.Equal(t, 0, hpRestarts, "HAProxy must not be restarted by /agent/v1/xray/restart")
			assert.Equal(t, 0, hpReloads, "HAProxy must not be reloaded by /agent/v1/xray/restart")
		})
	}

	t.Run("sync_users_toctou_err_core_type_mismatch_returns_409", func(t *testing.T) {
		mgr := &toctouSyncMismatchCore{NoneCoreManager: NewNoneCoreManager()}
		srv, err := NewServer(ServerConfig{
			ListenAddr:  "127.0.0.1:9223",
			Role:        "node",
			TLSConfig:   bundle.serverTLS,
			CoreManager: mgr,
		})
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, proto.PathXrayUsersSync, strings.NewReader(`{"inbounds":[]}`))
		srv.Handler().ServeHTTP(rec, req)
		assert.Equal(t, http.StatusConflict, rec.Code, "body=%s", rec.Body.String())
		var errEnv proto.ErrorResponse
		require.NoError(t, proto.DecodeStrict(rec.Body, &errEnv, 4096))
		assert.Equal(t, "core_type_mismatch", errEnv.Code)
	})
}

type toctouSyncMismatchCore struct {
	*NoneCoreManager
}

func (c *toctouSyncMismatchCore) CoreType() string {
	return CoreTypeXray
}

func (c *toctouSyncMismatchCore) SyncUsers(_ context.Context, _ proto.SyncUsersRequest) (proto.SyncUsersResponse, error) {
	return proto.SyncUsersResponse{}, ErrCoreTypeMismatch
}

func TestCoreControllerStartRuntimeReattachBootAndStoppedFlag(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()
	require.NoError(t, os.Chmod(base, 0o700))
	rtDir := filepath.Join(base, "runtime")
	logsDir := filepath.Join(base, "logs")
	statePath := filepath.Join(base, "state.json")
	cfgDir := filepath.Join(rtDir, CoreTypeXray)
	require.NoError(t, os.MkdirAll(cfgDir, 0o700))
	cfgPath := filepath.Join(cfgDir, "config.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{}`), 0o600))

	// 1. Intentional Stop() persists stopped=true; StartRuntime must NOT auto-start it.
	sup1, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:   rtDir,
		LogsDir:      logsDir,
		StopTimeout:  500 * time.Millisecond,
		StartupGrace: 100 * time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = sup1.Close() }()

	xRunner := &stoppableMockXrayRunner{
		mockXrayRunner: mockXrayRunner{running: false, version: "25.4.0"},
	}
	ctrl1, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeXray,
		StatePath:       statePath,
		Supervisor:      sup1,
		XrayRunner:      xRunner,
		XrayConfigPath:  cfgPath,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl1.Close() }()

	stopResp, err := ctrl1.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopResp.Stopped)

	ctrl2, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       statePath,
		Supervisor:      sup1,
		XrayRunner:      xRunner,
		XrayConfigPath:  cfgPath,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl2.Close() }()
	assert.Equal(t, CoreTypeXray, ctrl2.CoreType())
	ctrl2.StartRuntime(ctx)
	assert.Equal(t, 0, xRunner.restartCalls, "intentionally stopped core must not auto-start on boot")

	// 2. When stopped=false and config + binary exist, StartRuntime auto-starts the core.
	require.NoError(t, savePersistedCoreState(statePath, CoreTypeXray, false, time.Now()))
	ctrl3, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       statePath,
		Supervisor:      sup1,
		XrayRunner:      xRunner,
		XrayConfigPath:  cfgPath,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl3.Close() }()
	ctrl3.StartRuntime(ctx)
	assert.Equal(t, 1, xRunner.restartCalls, "active unstopped core should auto-start on boot")

	// 3. Reattach adopts a live process without calling Restart.
	supRe, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:     rtDir,
		LogsDir:        logsDir,
		KeepCoreOnExit: true,
		StopTimeout:    500 * time.Millisecond,
		StartupGrace:   100 * time.Millisecond,
	})
	require.NoError(t, err)
	spec := helperSpec(t, rtDir, CoreTypeXray, "stay", 0)
	require.NoError(t, supRe.Start(ctx, spec))
	id1 := supRe.InstanceID(CoreTypeXray)
	require.NoError(t, supRe.Close())

	supRe2, err := NewProcessSupervisor(ProcessSupervisorConfig{
		RuntimeDir:           rtDir,
		LogsDir:              logsDir,
		StopTimeout:          500 * time.Millisecond,
		ExternalPollInterval: 50 * time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = supRe2.Close() }()

	xRunner2 := &stoppableMockXrayRunner{mockXrayRunner: mockXrayRunner{version: "25.4.0"}}
	ctrl4, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       statePath,
		Supervisor:      supRe2,
		XrayRunner:      xRunner2,
		XrayConfigPath:  cfgPath,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl4.Close() }()
	ctrl4.StartRuntime(ctx)
	assert.True(t, supRe2.IsRunning(CoreTypeXray))
	assert.Equal(t, id1, supRe2.InstanceID(CoreTypeXray))
	assert.Equal(t, 0, xRunner2.restartCalls, "reattach must not restart surviving core")
}

func TestCoreControllerProbeCacheAndSingboxSingleExec(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	require.NoError(t, os.Chmod(tmp, 0o700))

	sbCountFile := filepath.Join(tmp, "sb.count")
	xrayCountFile := filepath.Join(tmp, "xray.count")
	sbScript := filepath.Join(tmp, "fake-sing-box")
	xrayScript := filepath.Join(tmp, "fake-xray")

	writeCountingScript := func(path, countFile, output string) {
		t.Helper()
		body := "#!/bin/sh\nprintf 'x\\n' >> '" + countFile + "'\nprintf '" + output + "'\n"
		require.NoError(t, os.WriteFile(path, []byte(body), 0o700))
	}
	readCount := func(countFile string) int {
		raw, err := os.ReadFile(countFile)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		require.NoError(t, err)
		return strings.Count(string(raw), "\n")
	}

	writeCountingScript(sbScript, sbCountFile, "sing-box version 1.11.4\\nTags: with_v2ray_api, with_clash_api\\n")
	writeCountingScript(xrayScript, xrayCountFile, "Xray 25.4.0 (Xray, Penetrates Everything.)\\n")

	sbRunner, err := NewExecSingboxRunner(ExecSingboxRunnerConfig{
		SingboxBin: sbScript,
		ConfigPath: filepath.Join(tmp, "singbox.json"),
		WorkDir:    tmp,
	})
	require.NoError(t, err)
	xRunner, err := NewExecXrayRunner(ExecXrayRunnerConfig{
		XrayBin:    xrayScript,
		ConfigPath: filepath.Join(tmp, "xray.json"),
		WorkDir:    tmp,
	})
	require.NoError(t, err)

	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType:     CoreTypeSingbox,
		StatePath:           filepath.Join(tmp, "state.json"),
		XrayRunner:          xRunner,
		XrayBin:             xrayScript,
		XrayConfigPath:      filepath.Join(tmp, "xray.json"),
		XrayLastGoodPath:    filepath.Join(tmp, "xray.lastgood.json"),
		XrayTempBaseDir:     tmp,
		SingboxRunner:       sbRunner,
		SingboxBin:          sbScript,
		SingboxConfigPath:   filepath.Join(tmp, "singbox.json"),
		SingboxLastGoodPath: filepath.Join(tmp, "singbox.lastgood.json"),
		SingboxTempBaseDir:  tmp,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl.Close() }()

	// Simulate 5 consecutive /agent/v1/health scrapes (Status + InstalledCores).
	for range 5 {
		status := ctrl.Status(ctx)
		assert.Equal(t, CoreTypeSingbox, status.CoreType)
		assert.Equal(t, "1.11.4", status.CoreVersion)

		installed := ctrl.InstalledCores(ctx)
		require.Len(t, installed, 3)
		assert.True(t, installed[0].Available)
		assert.Equal(t, "25.4.0", installed[0].Version)
		assert.True(t, installed[2].Available)
		assert.Equal(t, "1.11.4", installed[2].Version)
		require.NotNil(t, installed[2].BuildTags)
		assert.True(t, installed[2].BuildTags.Known)
		assert.True(t, installed[2].BuildTags.HasV2RayAPI)
		assert.True(t, installed[2].BuildTags.HasClashAPI)
	}

	assert.Equal(t, 1, readCount(sbCountFile), "sing-box version must execute once across Status + InstalledCores cycles")
	assert.Equal(t, 1, readCount(xrayCountFile), "xray version must execute once across InstalledCores cycles")

	// Updating the binary (changed content/size + mtime) must invalidate both runner & probe caches immediately.
	writeCountingScript(sbScript, sbCountFile, "sing-box version 1.12.9-updated\\nTags: with_clash_api\\n")
	future := time.Now().Add(2 * time.Second)
	require.NoError(t, os.Chtimes(sbScript, future, future))

	statusAfter := ctrl.Status(ctx)
	assert.Equal(t, "1.12.9-updated", statusAfter.CoreVersion)
	installedAfter := ctrl.InstalledCores(ctx)
	require.Len(t, installedAfter, 3)
	assert.Equal(t, "1.12.9-updated", installedAfter[2].Version)
	require.NotNil(t, installedAfter[2].BuildTags)
	assert.False(t, installedAfter[2].BuildTags.HasV2RayAPI)
	assert.True(t, installedAfter[2].BuildTags.HasClashAPI)
	assert.Equal(t, 2, readCount(sbCountFile), "updated binary should execute exactly once more across Status + InstalledCores")
}
