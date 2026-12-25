package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/cookiejar"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

type sseTestAgentClient struct {
	mu          sync.Mutex
	healthErr   error
	xrayRunning bool
	applyErr    error
	metricsResp *proto.MetricsResponse
}

func (c *sseTestAgentClient) Health(context.Context) (*proto.HealthResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.healthErr != nil {
		return nil, c.healthErr
	}
	return &proto.HealthResponse{
		AgentVersion: "1.0.0",
		XrayRunning:  c.xrayRunning,
		XrayVersion:  "25.3.6",
		ConfigHash:   "hash-1",
	}, nil
}

func (c *sseTestAgentClient) ApplyConfig(context.Context, *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.applyErr != nil {
		return nil, c.applyErr
	}
	return &proto.ApplyConfigResponse{Applied: true, ConfigHash: "hash-1", XrayVersion: "25.3.6"}, nil
}

func (c *sseTestAgentClient) SyncUsers(context.Context, *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}

func (c *sseTestAgentClient) RestartXray(context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true, XrayVersion: "25.3.6"}, nil
}

func (c *sseTestAgentClient) CloseIdleConnections() {}

func (c *sseTestAgentClient) Metrics(context.Context) (*proto.MetricsResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.metricsResp != nil {
		cp := *c.metricsResp
		return &cp, nil
	}
	return &proto.MetricsResponse{
		Timestamp: time.Now().UTC().Unix(),
		System: proto.SystemMetrics{
			CPUPct:        18.5,
			MemUsedBytes:  512 << 20,
			MemTotalBytes: 2048 << 20,
			NetRxBps:      1024,
			NetTxBps:      2048,
			DiskUsedPct:   25.0,
			Load1:         0.2,
		},
	}, nil
}

func (c *sseTestAgentClient) ProbeUpstream(context.Context, *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true}, nil
}

func (c *sseTestAgentClient) GetHostInfo(context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{}, nil
}

type sseTestAgentFactory struct {
	client *sseTestAgentClient
}

func (f *sseTestAgentFactory) ClientForNode(store.Node) (clustersync.AgentClient, error) {
	return f.client, nil
}

type appSSEFrame struct {
	Event string
	Data  string
}

func readAppSSEFrame(t *testing.T, reader *bufio.Reader) appSSEFrame {
	t.Helper()
	const timeout = 3 * time.Second
	type result struct {
		frame appSSEFrame
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		var eventName string
		var dataLines []string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				ch <- result{err: err}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if eventName != "" || len(dataLines) > 0 {
					ch <- result{frame: appSSEFrame{Event: eventName, Data: strings.Join(dataLines, "\n")}}
					return
				}
				continue
			}
			if strings.HasPrefix(line, ":") || strings.HasPrefix(line, "retry:") {
				continue
			}
			if v, ok := strings.CutPrefix(line, "event:"); ok {
				eventName = strings.TrimSpace(v)
				continue
			}
			if v, ok := strings.CutPrefix(line, "data:"); ok {
				dataLines = append(dataLines, strings.TrimSpace(v))
			}
		}
	}()
	select {
	case res := <-ch:
		require.NoError(t, res.err, "read app SSE frame")
		return res.frame
	case <-time.After(timeout):
		require.FailNow(t, "timed out waiting for app SSE frame")
		return appSSEFrame{}
	}
}

func TestAppSSEEndToEndAndFastShutdown(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":             dataDir,
		"sub_base_url":         "https://sub.example.com",
		"sub_prefix":           "sub-sse",
		"probe_url":            "http://198.51.100.99/ip",
		"metrics_interval_sec": 300,
	})

	pwd := randomTestPassword(t)
	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(pwd+"\n"), &out, &errBuf, noEnv), errBuf.String())

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	agentClient := &sseTestAgentClient{xrayRunning: true}
	var clockMu sync.Mutex
	curTime := time.Date(2026, 11, 28, 22, 10, 0, 0, time.UTC)
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	app, err := NewApp(cfg,
		WithListeners(adminLn, subLn),
		WithClock(clockFn),
		WithAgentClientFactory(&sseTestAgentFactory{client: agentClient}),
		WithIPProber(failingStubProber{}),
		WithResolveIPs(offlineTestResolver),
		WithDriftReconcileInterval(time.Hour),
		WithSessionCleanupInterval(time.Hour),
	)
	require.NoError(t, err)

	ctx := context.Background()
	priv, pub, sid := generateTestRealityKeyPair(t)
	node := &store.Node{
		Name:                 "eu-sse-1",
		AgentAddr:            "10.250.0.41:9223",
		PublicIPv4:           "198.51.100.41",
		RealitySNI:           "www.example.com",
		RealityDest:          "www.example.com:443",
		RealityPrivateKeyEnc: "pending",
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		ClientTransport:      "xhttp",
		Enabled:              true,
	}
	require.NoError(t, app.Store().CreateNode(ctx, node))
	encPriv, err := app.box.EncryptStringV2(priv, store.AADNodeRealityPrivateKey(node.ID))
	require.NoError(t, err)
	node.RealityPrivateKeyEnc = encPriv
	require.NoError(t, app.Store().UpdateNode(ctx, node))

	// Ensure a node_down alert rule exists (duration 0 so transition fires immediately).
	require.NoError(t, app.Store().CreateAlertRule(ctx, &store.AlertRule{
		Name:      "SSE Node Down",
		Metric:    metrics.MetricNodeDown,
		Operator:  metrics.OpGTE,
		Threshold: 1,
		Severity:  metrics.SeverityCritical,
		Enabled:   true,
	}))

	baselineGoroutines := runtime.NumGoroutine()
	require.NoError(t, app.Start(ctx))
	closedByTest := false
	t.Cleanup(func() {
		if !closedByTest {
			_ = app.Close(context.Background())
		}
	})

	// Wait for Collector.Run's immediate startup cycle to finish seeding nodeStatusState.
	require.Eventually(t, func() bool {
		sample, sErr := app.Store().GetLatestMetricSample(ctx, node.ID)
		return sErr == nil && sample != nil
	}, 3*time.Second, 15*time.Millisecond)

	// 1. Subscription listener strictly rejects /api/v1/events/stream with 404.
	subTransport := &http.Transport{DisableKeepAlives: true}
	defer subTransport.CloseIdleConnections()
	subResp, err := (&http.Client{Timeout: 2 * time.Second, Transport: subTransport}).Get("http://" + app.SubAddr() + "/api/v1/events/stream")
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, subResp.Body)
	_ = subResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, subResp.StatusCode)

	// 2. Authenticate to Admin listener and connect SSE stream.
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	adminTransport := &http.Transport{}
	defer adminTransport.CloseIdleConnections()
	client := &http.Client{Jar: jar, Transport: adminTransport}
	loginBody, err := json.Marshal(map[string]string{"username": "admin", "password": pwd})
	require.NoError(t, err)
	loginResp, err := client.Post("http://"+app.AdminAddr()+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, loginResp.Body)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+app.AdminAddr()+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	sseResp, err := client.Do(sseReq)
	require.NoError(t, err)
	defer func() { _ = sseResp.Body.Close() }()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)

	reader := bufio.NewReader(sseResp.Body)
	for {
		line, rErr := reader.ReadString('\n')
		require.NoError(t, rErr)
		if strings.Contains(line, ": connected") {
			break
		}
	}

	// 3. Cycle 1 (healthy): produces metric_tick.
	clockMu.Lock()
	curTime = curTime.Add(15 * time.Second)
	clockMu.Unlock()
	_, err = app.Collector().CollectOnce(ctx)
	require.NoError(t, err)

	tick1 := readAppSSEFrame(t, reader)
	assert.Equal(t, server.SSEEventMetricTick, tick1.Event)
	var tickPayload server.SSEMetricTickEvent
	require.NoError(t, json.Unmarshal([]byte(tick1.Data), &tickPayload))
	require.Len(t, tickPayload.Nodes, 1)
	assert.Equal(t, "eu-sse-1", tickPayload.Nodes[0].Name)
	assert.True(t, tickPayload.Nodes[0].XrayUp)

	// 4. Cycle 2 (node down): produces node_status + metric_tick + alert_transition.
	agentClient.mu.Lock()
	agentClient.healthErr = errors.New("dial tcp 10.250.0.41:9223: connection refused")
	agentClient.mu.Unlock()
	clockMu.Lock()
	curTime = curTime.Add(15 * time.Second)
	clockMu.Unlock()
	_, _ = app.Collector().CollectOnce(ctx)

	seenEvents := make(map[string]appSSEFrame)
	for len(seenEvents) < 3 {
		fr := readAppSSEFrame(t, reader)
		seenEvents[fr.Event] = fr
	}
	assert.Contains(t, seenEvents, server.SSEEventNodeStatus)
	assert.Contains(t, seenEvents, server.SSEEventMetricTick)
	assert.Contains(t, seenEvents, server.SSEEventAlertTransition)

	var alertPayload server.SSEAlertTransitionEvent
	require.NoError(t, json.Unmarshal([]byte(seenEvents[server.SSEEventAlertTransition].Data), &alertPayload))
	assert.Equal(t, metrics.AlertStateFiring, alertPayload.Event.State)
	assert.Equal(t, store.AlertSourceRule, alertPayload.Event.Source)
	assert.GreaterOrEqual(t, alertPayload.ActiveAlertsCount, 1)

	// 5. SyncNode transport error with secret -> sanitized node_status event.
	agentClient.mu.Lock()
	agentClient.healthErr = nil
	agentClient.applyErr = errors.New("Bearer secret-sync-token-leak")
	agentClient.mu.Unlock()
	_, syncErr := app.Syncer().SyncNode(ctx, node.ID)
	require.Error(t, syncErr)
	syncFrame := readAppSSEFrame(t, reader)
	assert.Equal(t, server.SSEEventNodeStatus, syncFrame.Event)
	assert.NotContains(t, syncFrame.Data, "secret-sync-token-leak")
	var syncStatus server.SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(syncFrame.Data), &syncStatus))
	assert.Equal(t, "[redacted]", syncStatus.LastError)

	// 6. App.Close while SSE client is connected must complete fast (< 3s, no 10s stall) and leak 0 goroutines.
	startClose := time.Now()
	require.NoError(t, app.Close(context.Background()))
	closedByTest = true
	assert.Less(t, time.Since(startClose), 3*time.Second, "App.Close stalled on open SSE client")
	_ = sseResp.Body.Close()
	adminTransport.CloseIdleConnections()

	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+3
	}, 2*time.Second, 20*time.Millisecond, "App.Close leaked goroutines")
}

func TestAppSSECollectorNaNInfAndGRPCSecretSanitization(t *testing.T) {
	t.Parallel()
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":             dataDir,
		"sub_base_url":         "https://sub.example.com",
		"sub_prefix":           "sub-sse-san",
		"probe_url":            "http://198.51.100.99/ip",
		"metrics_interval_sec": 300,
	})

	pwd := randomTestPassword(t)
	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(pwd+"\n"), &out, &errBuf, noEnv), errBuf.String())

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	agentClient := &sseTestAgentClient{xrayRunning: true}
	var clockMu sync.Mutex
	curTime := time.Date(2026, 11, 28, 22, 40, 0, 0, time.UTC)
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	app, err := NewApp(cfg,
		WithListeners(adminLn, subLn),
		WithClock(clockFn),
		WithAgentClientFactory(&sseTestAgentFactory{client: agentClient}),
		WithIPProber(failingStubProber{}),
		WithResolveIPs(offlineTestResolver),
		WithDriftReconcileInterval(time.Hour),
		WithSessionCleanupInterval(time.Hour),
	)
	require.NoError(t, err)

	ctx := context.Background()
	priv, pub, sid := generateTestRealityKeyPair(t)
	node := &store.Node{
		Name:                 "eu-sse-san",
		AgentAddr:            "10.250.0.42:9223",
		PublicIPv4:           "198.51.100.42",
		RealitySNI:           "www.example.com",
		RealityDest:          "www.example.com:443",
		RealityPrivateKeyEnc: "pending",
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		ClientTransport:      "xhttp",
		Enabled:              true,
	}
	require.NoError(t, app.Store().CreateNode(ctx, node))
	encPriv, err := app.box.EncryptStringV2(priv, store.AADNodeRealityPrivateKey(node.ID))
	require.NoError(t, err)
	node.RealityPrivateKeyEnc = encPriv
	require.NoError(t, app.Store().UpdateNode(ctx, node))
	require.NoError(t, app.Store().CreateAlertRule(ctx, &store.AlertRule{
		Name:      "SSE CPU > 50%",
		Metric:    metrics.MetricCPUPct,
		Operator:  metrics.OpGT,
		Threshold: 50,
		Severity:  metrics.SeverityWarning,
		Enabled:   true,
	}))

	require.NoError(t, app.Start(ctx))
	t.Cleanup(func() {
		_ = app.Close(context.Background())
	})

	require.Eventually(t, func() bool {
		sample, sErr := app.Store().GetLatestMetricSample(ctx, node.ID)
		return sErr == nil && sample != nil
	}, 3*time.Second, 15*time.Millisecond)

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar}
	loginBody, err := json.Marshal(map[string]string{"username": "admin", "password": pwd})
	require.NoError(t, err)
	loginResp, err := client.Post("http://"+app.AdminAddr()+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	require.NoError(t, err)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+app.AdminAddr()+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	sseResp, err := client.Do(sseReq)
	require.NoError(t, err)
	defer func() { _ = sseResp.Body.Close() }()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)

	reader := bufio.NewReader(sseResp.Body)
	for {
		line, rErr := reader.ReadString('\n')
		require.NoError(t, rErr)
		if strings.Contains(line, ": connected") {
			break
		}
	}

	// Case A: NaN / Inf metrics must sanitize to 0 in metric_tick and never fire cpu_pct > 50 alert.
	agentClient.mu.Lock()
	agentClient.metricsResp = &proto.MetricsResponse{
		Timestamp: curTime.Unix(),
		System: proto.SystemMetrics{
			CPUPct:        math.NaN(),
			MemUsedBytes:  256 << 20,
			MemTotalBytes: 1024 << 20,
			DiskUsedPct:   math.Inf(1),
			Load1:         math.Inf(-1),
		},
	}
	agentClient.mu.Unlock()
	clockMu.Lock()
	curTime = curTime.Add(15 * time.Second)
	clockMu.Unlock()
	_, err = app.Collector().CollectOnce(ctx)
	require.NoError(t, err)

	tickNaN := readAppSSEFrame(t, reader)
	assert.Equal(t, server.SSEEventMetricTick, tickNaN.Event)
	var tickNaNPayload server.SSEMetricTickEvent
	require.NoError(t, json.Unmarshal([]byte(tickNaN.Data), &tickNaNPayload))
	require.Len(t, tickNaNPayload.Nodes, 1)
	assert.Zero(t, tickNaNPayload.Nodes[0].CPUPct)
	assert.Zero(t, tickNaNPayload.Nodes[0].DiskUsedPct)
	assert.Zero(t, tickNaNPayload.Nodes[0].Load1)
	assert.Equal(t, 0, tickNaNPayload.ActiveAlertsCount)

	// Case B: gRPC-style secret errors in Health() must be redacted in both node_status and metric_tick.
	for _, secretErr := range []struct {
		errText string
		leak    string
		wantCtx string
	}{
		{errText: "rpc error: code = Unavailable desc = Bearer grpc-secret-token-999", leak: "grpc-secret-token-999", wantCtx: "rpc error: code = Unavailable"},
		{errText: "rpc error: -----BEGIN PRIVATE KEY-----\npem-body-secret", leak: "pem-body-secret", wantCtx: "rpc error:"},
	} {
		agentClient.mu.Lock()
		agentClient.healthErr = errors.New(secretErr.errText)
		agentClient.mu.Unlock()
		clockMu.Lock()
		curTime = curTime.Add(15 * time.Second)
		clockMu.Unlock()
		_, _ = app.Collector().CollectOnce(ctx)

		// First error triggers node_status transition + metric_tick; second error keeps node unreachable so emits metric_tick.
		var sawTick bool
		for !sawTick {
			fr := readAppSSEFrame(t, reader)
			assert.NotContains(t, fr.Data, secretErr.leak)
			switch fr.Event {
			case server.SSEEventNodeStatus:
				var ns server.SSENodeStatusEvent
				require.NoError(t, json.Unmarshal([]byte(fr.Data), &ns))
				assert.Contains(t, ns.LastError, "[redacted]")
				assert.Contains(t, ns.LastError, secretErr.wantCtx)
				assert.NotContains(t, ns.LastError, secretErr.leak)
			case server.SSEEventMetricTick:
				var mt server.SSEMetricTickEvent
				require.NoError(t, json.Unmarshal([]byte(fr.Data), &mt))
				require.Len(t, mt.Nodes, 1)
				assert.Contains(t, mt.Nodes[0].LastError, "[redacted]")
				assert.Contains(t, mt.Nodes[0].LastError, secretErr.wantCtx)
				assert.NotContains(t, mt.Nodes[0].LastError, secretErr.leak)
				sawTick = true
			}
		}
		// Reset back to healthy between sub-cases so node_status transitions again on the second error.
		agentClient.mu.Lock()
		agentClient.healthErr = nil
		agentClient.metricsResp = nil
		agentClient.mu.Unlock()
		clockMu.Lock()
		curTime = curTime.Add(15 * time.Second)
		clockMu.Unlock()
		_, err = app.Collector().CollectOnce(ctx)
		require.NoError(t, err)
		// Drain the recovery node_status + metric_tick frames.
		for seen := 0; seen < 2; seen++ {
			_ = readAppSSEFrame(t, reader)
		}
	}
}
