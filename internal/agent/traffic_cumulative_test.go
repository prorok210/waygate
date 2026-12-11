package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

type bracketTestRunner struct {
	mu           sync.Mutex
	running      bool
	instanceIDs  []string
	instanceErrs []error
	instanceCall int
}

func (r *bracketTestRunner) TestConfig(_ context.Context, _ string) error { return nil }
func (r *bracketTestRunner) Restart(_ context.Context) error              { return nil }
func (r *bracketTestRunner) Version(_ context.Context) (string, error)    { return "25.5.1", nil }

func (r *bracketTestRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *bracketTestRunner) InstanceID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.instanceCall
	r.instanceCall++
	var id string
	if idx < len(r.instanceIDs) {
		id = r.instanceIDs[idx]
	} else if len(r.instanceIDs) > 0 {
		id = r.instanceIDs[len(r.instanceIDs)-1]
	}
	var err error
	if idx < len(r.instanceErrs) {
		err = r.instanceErrs[idx]
	}
	return id, err
}

type cumulativeMockGRPC struct {
	mu         sync.Mutex
	totals     []proto.UserTrafficDelta
	queryErr   error
	onlineIPs  []proto.UserOnlineIP
	onQuery    func()
	resetCalls int
}

func (g *cumulativeMockGRPC) AddUser(_ context.Context, _ string, _ proto.XrayUser) error {
	return nil
}

func (g *cumulativeMockGRPC) RemoveUser(_ context.Context, _, _ string) error {
	return nil
}

func (g *cumulativeMockGRPC) QueryUserTraffic(_ context.Context, reset bool) ([]proto.UserTrafficDelta, error) {
	g.mu.Lock()
	if reset {
		g.resetCalls++
	}
	fn := g.onQuery
	totals := append([]proto.UserTrafficDelta(nil), g.totals...)
	err := g.queryErr
	g.mu.Unlock()
	if fn != nil {
		fn()
	}
	if err != nil {
		return nil, err
	}
	return totals, nil
}

func (g *cumulativeMockGRPC) QueryUserOnlineIPs(_ context.Context, _ []string) ([]proto.UserOnlineIP, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]proto.UserOnlineIP(nil), g.onlineIPs...), nil
}

func newTestCumulativeXrayManager(
	t *testing.T,
	runner XrayRunner,
	grpcClient GRPCClient,
) *XrayManager {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "xray")
	mgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:   filepath.Join(dir, "config.json"),
		LastGoodPath: filepath.Join(dir, "last-good.json"),
		TempBaseDir:  dir,
		Runner:       runner,
		GRPCClient:   grpcClient,
	})
	require.NoError(t, err)
	return mgr
}

func newTestCumulativeSysMetrics(t *testing.T, clock func() time.Time) *SysMetricsCollector {
	t.Helper()
	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  100 0 50 850 0 0 0 0\n",
		"MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n",
		"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
		"0.25 0.15 0.10 1/80 123\n",
		"3600.0 7000.0\n",
	)
	return NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    clock,
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 10 << 30, 50 << 30, nil
		},
	})
}

func TestServerMetricsCumulativeAndLegacyBidirectionalCompatibility(t *testing.T) {
	runner := &bracketTestRunner{
		running:     true,
		instanceIDs: []string{"inv-1:1001:555"},
	}
	grpcClient := &cumulativeMockGRPC{
		totals: []proto.UserTrafficDelta{
			{Email: "alice/main#c1", UplinkBytes: 1200, DownlinkBytes: 3400},
		},
		onlineIPs: []proto.UserOnlineIP{
			{Email: "alice/main#c1", IP: "198.51.100.77", LastSeen: 1732500000},
		},
	}
	mgr := newTestCumulativeXrayManager(t, runner, grpcClient)

	clock := func() time.Time { return time.Unix(1732500000, 0).UTC() }
	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		Role:        "exit",
		CoreManager: mgr,
		SysMetrics:  newTestCumulativeSysMetrics(t, clock),
		Clock:       clock,
	})
	require.NoError(t, err)

	// 1. Cumulative polls are stateless: repeated calls return identical full totals,
	//    preserve UserOnlineIPs, and do NOT mutate TrafficDeltaTracker.
	for i := range 3 {
		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		req.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, "cumulative poll %d", i)

		var resp proto.MetricsResponse
		require.NoError(t, proto.DecodeStrict(rec.Body, &resp, proto.DefaultMaxBodyBytes))
		assert.Equal(t, proto.TrafficAccountingModeCumulative, resp.TrafficAccountingMode)
		assert.Equal(t, "inv-1:1001:555", resp.CoreInstanceID)
		assert.Empty(t, resp.UserTraffic)
		require.Len(t, resp.UserTrafficTotals, 1)
		assert.Equal(t, int64(1200), resp.UserTrafficTotals[0].UplinkBytes)
		assert.Equal(t, int64(3400), resp.UserTrafficTotals[0].DownlinkBytes)
		require.Len(t, resp.UserOnlineIPs, 1)
		assert.Equal(t, "198.51.100.77", resp.UserOnlineIPs[0].IP)
	}
	assert.Zero(t, grpcClient.resetCalls, "cumulative mode must always query Xray with reset=false")

	// 2. Old waygated (no X-Waygate-Traffic-Mode header) receives strictly legacy JSON
	//    with ZERO new fields so DecodeStrict(DisallowUnknownFields) never fails,
	//    and still sees untouched TrafficDeltaTracker baseline on its first poll.
	type legacyMetricsResponse struct {
		Timestamp     int64                    `json:"timestamp"`
		System        proto.SystemMetrics      `json:"system"`
		UserTraffic   []proto.UserTrafficDelta `json:"user_traffic"`
		UserOnlineIPs []proto.UserOnlineIP     `json:"user_online_ips,omitempty"`
		TrafficError  string                   `json:"traffic_error,omitempty"`
	}

	legacyReq1 := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
	legacyRec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(legacyRec1, legacyReq1)
	require.Equal(t, http.StatusOK, legacyRec1.Code)

	var legacy1 legacyMetricsResponse
	require.NoError(t, proto.DecodeStrict(bytes.NewReader(legacyRec1.Body.Bytes()), &legacy1, proto.DefaultMaxBodyBytes))
	require.Len(t, legacy1.UserTraffic, 1, "cumulative polls must not have committed legacy TrafficDeltaTracker")
	assert.Equal(t, int64(1200), legacy1.UserTraffic[0].UplinkBytes)

	// Confirm raw JSON has none of the new cumulative keys.
	var rawMap map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(legacyRec1.Body.Bytes(), &rawMap))
	assert.NotContains(t, rawMap, "traffic_accounting_mode")
	assert.NotContains(t, rawMap, "core_instance_id")
	assert.NotContains(t, rawMap, "user_traffic_totals")

	// Second legacy poll with unchanged totals returns empty deltas.
	legacyReq2 := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
	legacyRec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(legacyRec2, legacyReq2)
	require.Equal(t, http.StatusOK, legacyRec2.Code)
	var legacy2 legacyMetricsResponse
	require.NoError(t, proto.DecodeStrict(legacyRec2.Body, &legacy2, proto.DefaultMaxBodyBytes))
	assert.Empty(t, legacy2.UserTraffic)
}

func TestXrayManagerCollectCumulativeTrafficEdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("mid-query external xray restart is rejected to prevent double billing", func(t *testing.T) {
		runner := &bracketTestRunner{
			running:     true,
			instanceIDs: []string{"inv-old:100:1", "inv-new:200:2"},
		}
		grpcClient := &cumulativeMockGRPC{
			totals: []proto.UserTrafficDelta{{Email: "alice/main#c1", DownlinkBytes: 50000}},
		}
		mgr := newTestCumulativeXrayManager(t, runner, grpcClient)

		srv, err := NewServer(ServerConfig{
			TunnelOnly:  true,
			CoreManager: mgr,
			SysMetrics:  newTestCumulativeSysMetrics(t, time.Now),
		})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		req.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp proto.MetricsResponse
		require.NoError(t, proto.DecodeStrict(rec.Body, &resp, proto.DefaultMaxBodyBytes))
		assert.Empty(t, resp.TrafficAccountingMode, "inconsistent mid-restart read must omit cumulative mode")
		assert.NotEmpty(t, resp.TrafficError)
		assert.Empty(t, resp.UserTrafficTotals)
	})

	t.Run("ambiguous empty-to-nonempty instance_id mid-query is rejected", func(t *testing.T) {
		runner := &bracketTestRunner{
			running:     true,
			instanceIDs: []string{"", "inv-new:200:2"},
		}
		grpcClient := &cumulativeMockGRPC{
			totals: []proto.UserTrafficDelta{{Email: "alice/main#c1", DownlinkBytes: 50000}},
		}
		mgr := newTestCumulativeXrayManager(t, runner, grpcClient)

		_, err := mgr.CollectCumulativeTraffic(ctx)
		require.ErrorIs(t, err, ErrTrafficInstanceChanged)
	})

	t.Run("post-query instance inspect error rejects unverified bracket", func(t *testing.T) {
		runner := &bracketTestRunner{
			running:      true,
			instanceIDs:  []string{"inv-1:100:1", ""},
			instanceErrs: []error{nil, errors.New("systemctl timeout")},
		}
		grpcClient := &cumulativeMockGRPC{
			totals: []proto.UserTrafficDelta{{Email: "alice/main#c1", DownlinkBytes: 50000}},
		}
		mgr := newTestCumulativeXrayManager(t, runner, grpcClient)

		_, err := mgr.CollectCumulativeTraffic(ctx)
		require.ErrorIs(t, err, ErrTrafficInstanceChanged)
	})

	t.Run("pre-query inspect error followed by stopped MainPID=0 omits cumulative mode", func(t *testing.T) {
		runner := &bracketTestRunner{
			running:      true,
			instanceIDs:  []string{"", ""},
			instanceErrs: []error{errors.New("systemctl transient"), nil},
		}
		grpcClient := &cumulativeMockGRPC{
			totals: []proto.UserTrafficDelta{{Email: "alice/main#c1", DownlinkBytes: 50000}},
		}
		mgr := newTestCumulativeXrayManager(t, runner, grpcClient)

		cm, err := mgr.CollectCumulativeTraffic(ctx)
		require.NoError(t, err)
		assert.False(t, cm.Supported)
	})

	t.Run("stopped xray or grpc error omits cumulative mode", func(t *testing.T) {
		runner := &bracketTestRunner{
			running:     false,
			instanceIDs: []string{"inv-1:100:1"},
		}
		grpcClient := &cumulativeMockGRPC{
			totals: []proto.UserTrafficDelta{{Email: "alice/main#c1", DownlinkBytes: 100}},
		}
		mgr := newTestCumulativeXrayManager(t, runner, grpcClient)
		srv, err := NewServer(ServerConfig{
			TunnelOnly:  true,
			CoreManager: mgr,
			SysMetrics:  newTestCumulativeSysMetrics(t, time.Now),
		})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		req.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var stoppedResp proto.MetricsResponse
		require.NoError(t, proto.DecodeStrict(rec.Body, &stoppedResp, proto.DefaultMaxBodyBytes))
		assert.Empty(t, stoppedResp.TrafficAccountingMode)
		assert.Empty(t, stoppedResp.TrafficError)
		assert.Empty(t, stoppedResp.UserTrafficTotals)

		// Running Xray + gRPC failure -> sets TrafficError and omits TrafficAccountingMode.
		runner.mu.Lock()
		runner.running = true
		runner.mu.Unlock()
		grpcClient.mu.Lock()
		grpcClient.queryErr = errors.New("grpc unavailable")
		grpcClient.mu.Unlock()

		req2 := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		req2.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
		rec2 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec2, req2)
		require.Equal(t, http.StatusOK, rec2.Code)

		var errResp proto.MetricsResponse
		require.NoError(t, proto.DecodeStrict(rec2.Body, &errResp, proto.DefaultMaxBodyBytes))
		assert.Empty(t, errResp.TrafficAccountingMode)
		assert.Contains(t, errResp.TrafficError, "grpc unavailable")
	})

	t.Run("core controller in none mode omits cumulative mode", func(t *testing.T) {
		ctrl, err := NewCoreController(CoreControllerConfig{
			InitialCoreType: CoreTypeNone,
		})
		require.NoError(t, err)
		defer func() { _ = ctrl.Close() }()

		srv, err := NewServer(ServerConfig{
			TunnelOnly:  true,
			CoreManager: ctrl,
			SysMetrics:  newTestCumulativeSysMetrics(t, time.Now),
		})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		req.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp proto.MetricsResponse
		require.NoError(t, proto.DecodeStrict(rec.Body, &resp, proto.DefaultMaxBodyBytes))
		assert.Empty(t, resp.TrafficAccountingMode)
		assert.Empty(t, resp.UserTrafficTotals)
	})
}
