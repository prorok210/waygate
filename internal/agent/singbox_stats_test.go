package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
	"github.com/prorok210/waygate/internal/proto"
)

type singboxStatsTestRunner struct {
	mu           sync.Mutex
	version      string
	running      bool
	testErr      error
	buildTags    SingboxBuildTags
	buildTagsErr error
	instanceIDs  []string
	instanceErrs []error
	instanceCall int
}

func (r *singboxStatsTestRunner) TestConfig(_ context.Context, _ string) error { return r.testErr }
func (r *singboxStatsTestRunner) Reload(_ context.Context) error               { return nil }
func (r *singboxStatsTestRunner) Restart(_ context.Context) error              { return nil }
func (r *singboxStatsTestRunner) Version(_ context.Context) (string, error) {
	if r.version != "" {
		return r.version, nil
	}
	return "1.11.4", nil
}

func (r *singboxStatsTestRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *singboxStatsTestRunner) BuildTags(_ context.Context) (SingboxBuildTags, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buildTags, r.buildTagsErr
}

func (r *singboxStatsTestRunner) InstanceID(_ context.Context) (string, error) {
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

func startFakeSingboxV2RayServer(
	t *testing.T,
	serviceName string,
	statsFn func() ([]xrayStat, error),
	onQuery func(xrayQueryStatsRequest),
) string {
	t.Helper()
	fullMethod := "/" + serviceName + "/QueryStats"
	return startFakeH2CGRPCServer(t, map[string]fakeGRPCUnaryFunc{
		fullMethod: func(_ context.Context, payload []byte) ([]byte, error) {
			parsed, err := decodeQueryStatsRequest(payload)
			if err != nil {
				return nil, h2cgrpc.StatusErrorf(h2cgrpc.CodeInvalidArgument, "wire: %v", err)
			}
			if onQuery != nil {
				onQuery(parsed)
			}
			items, sErr := statsFn()
			if sErr != nil {
				return nil, sErr
			}
			return encodeQueryStatsResponse(items), nil
		},
	})
}

func buildSingboxStatsTestConfigJSON(v2rayAddr, clashAddr, clashSecret string) []byte {
	cfg := map[string]any{
		"inbounds": []map[string]any{
			{"type": "vless", "tag": "vless-in-1", "listen": "::", "listen_port": 443},
		},
		"outbounds": []map[string]any{
			{"type": "direct", "tag": "direct"},
		},
		"experimental": map[string]any{
			"v2ray_api": map[string]any{
				"listen": v2rayAddr,
				"stats": map[string]any{
					"enabled": true,
					"users":   []string{"alice@example.com#c1"},
				},
			},
			"clash_api": map[string]any{
				"external_controller": clashAddr,
				"secret":              clashSecret,
			},
		},
	}
	raw, _ := json.Marshal(cfg)
	return raw
}

func applySingboxStatsTestConfig(t *testing.T, mgr *SingboxManager, raw []byte) {
	t.Helper()
	sum := sha256.Sum256(raw)
	resp, err := mgr.ApplyConfig(context.Background(), proto.ApplyCoreConfigRequest{
		CoreType:       CoreTypeSingbox,
		Config:         string(raw),
		ExpectedHash:   hex.EncodeToString(sum[:]),
		GracefulReload: true,
	})
	require.NoError(t, err)
	require.True(t, resp.Applied, "unexpected apply error: %s", resp.Error)
}

func TestParseSingboxBuildTagsOutput(t *testing.T) {
	t.Parallel()

	both := parseSingboxBuildTagsOutput(`sing-box version 1.11.4

Environment: go1.24.1 linux/amd64
Tags: with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_v2ray_api
`)
	assert.Equal(t, SingboxBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: true}, both)

	clashOnly := parseSingboxBuildTagsOutput("sing-box version 1.11.4\nTags: with_gvisor, with_clash_api\n")
	assert.Equal(t, SingboxBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}, clashOnly)

	unknown := parseSingboxBuildTagsOutput("sing-box version 1.11.4\n")
	assert.Equal(t, SingboxBuildTags{}, unknown)
}

func TestSingboxStatsClientLoopbackAndQuery(t *testing.T) {
	t.Parallel()

	client := newDefaultSingboxStatsClient()
	client.clock = func() time.Time { return time.Unix(1700000500, 0).UTC() }
	defer func() { _ = client.Close() }()

	t.Run("rejects non-loopback endpoints fail-closed", func(t *testing.T) {
		_, err := client.QueryUserTraffic(context.Background(), "203.0.113.10:10085")
		require.Error(t, err)
		_, err = client.QueryUserOnlineIPs(context.Background(), "0.0.0.0:9090", "tok")
		require.Error(t, err)
	})

	t.Run("queries v2ray_api StatsService and filters protected users", func(t *testing.T) {
		var seenReq xrayQueryStatsRequest
		addr := startFakeSingboxV2RayServer(t, "v2ray.core.app.stats.command.StatsService", func() ([]xrayStat, error) {
			return []xrayStat{
				{Name: "user>>>alice@example.com#c1>>>traffic>>>uplink", Value: 1200},
				{Name: "user>>>alice@example.com#c1>>>traffic>>>downlink", Value: 4800},
				{Name: "user>>>transit-hop1@internal>>>traffic>>>uplink", Value: 9999},
				{Name: "user>>>egress-hop2@internal>>>traffic>>>downlink", Value: 8888},
				{Name: "inbound>>>vless-in-1>>>traffic>>>uplink", Value: 7777},
			}, nil
		}, func(req xrayQueryStatsRequest) {
			seenReq = req
		})

		totals, err := client.QueryUserTraffic(context.Background(), addr)
		require.NoError(t, err)
		assert.Equal(t, userStatsPattern, seenReq.Pattern)
		assert.False(t, seenReq.Reset)
		require.Len(t, totals, 1)
		assert.Equal(t, proto.UserTrafficDelta{
			Email:         "alice@example.com#c1",
			UplinkBytes:   1200,
			DownlinkBytes: 4800,
		}, totals[0])
	})

	t.Run("falls back to experimental.v2rayapi.StatsService when Unimplemented", func(t *testing.T) {
		addr := startFakeSingboxV2RayServer(t, "experimental.v2rayapi.StatsService", func() ([]xrayStat, error) {
			return []xrayStat{
				{Name: "user>>>bob@example.com#c2>>>traffic>>>downlink", Value: 6400},
			}, nil
		}, nil)

		totals, err := client.QueryUserTraffic(context.Background(), addr)
		require.NoError(t, err)
		require.Len(t, totals, 1)
		assert.Equal(t, "bob@example.com#c2", totals[0].Email)
		assert.Equal(t, int64(6400), totals[0].DownlinkBytes)
	})

	t.Run("queries clash_api /connections with bearer secret and normalizes IPs", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/connections" {
				http.NotFound(w, r)
				return
			}
			if r.Header.Get("Authorization") != "Bearer clash-secret-1" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{
				"connections": [
					{"start":"2026-01-01T00:00:10Z","metadata":{"sourceIP":"::ffff:203.0.113.20","authUser":"alice@example.com#c1"}},
					{"start":"2026-01-01T00:00:25Z","metadata":{"sourceIP":"198.51.100.7","authUser":"alice@example.com#c1"}},
					{"start":"2026-01-01T00:00:05Z","metadata":{"sourceIP":"2001:db8::42","user":"bob@example.com#c2"}},
					{"start":"2026-01-01T00:00:30Z","metadata":{"sourceIP":"127.0.0.1","authUser":"alice@example.com#c1"}},
					{"start":"2026-01-01T00:00:30Z","metadata":{"sourceIP":"203.0.113.99","authUser":"transit-edge@internal"}}
				]
			}`)
		}))
		defer srv.Close()

		clashAddr := srv.Listener.Addr().String()
		ips, err := client.QueryUserOnlineIPs(context.Background(), clashAddr, "clash-secret-1")
		require.NoError(t, err)
		require.Equal(t, []proto.UserOnlineIP{
			{
				Email:    "alice@example.com#c1",
				IP:       "198.51.100.7",
				LastSeen: time.Date(2026, 1, 1, 0, 0, 25, 0, time.UTC).Unix(),
			},
			{
				Email:    "alice@example.com#c1",
				IP:       "203.0.113.20",
				LastSeen: time.Date(2026, 1, 1, 0, 0, 10, 0, time.UTC).Unix(),
			},
			{
				Email:    "bob@example.com#c2",
				IP:       "2001:db8::42",
				LastSeen: time.Date(2026, 1, 1, 0, 0, 5, 0, time.UTC).Unix(),
			},
		}, ips)
	})

	t.Run("extracts user attribution from clash_api rule auth_user when metadata omits user fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/connections" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{
				"connections": [
					{
						"id": "conn-1",
						"start": "2026-01-01T00:00:20Z",
						"upload": 1200,
						"download": 4800,
						"rule": "inbound=client-in-anytls-443 auth_user=alice/phone#c1 => route(bal-n7-v6p)",
						"metadata": {"sourceIP": "198.51.100.14", "type": "anytls/client-in-anytls-443"}
					},
					{
						"id": "conn-2",
						"start": "2026-01-01T00:00:35Z",
						"upload": 300,
						"download": 900,
						"rule": "inbound=client-in-anytls-443 auth_user=alice/phone#c1 => route(bal-n7-v6p)",
						"metadata": {"sourceIP": "203.0.113.88", "type": "anytls/client-in-anytls-443"}
					},
					{
						"id": "conn-multi",
						"start": "2026-01-01T00:00:40Z",
						"upload": 500,
						"download": 500,
						"rule": "inbound=client-in-anytls-443 auth_user=[alice/phone#c1 bob/laptop#c1] => route(bal-n7-v6p)",
						"metadata": {"sourceIP": "192.0.2.55"}
					},
					{
						"id": "conn-transit",
						"start": "2026-01-01T00:00:45Z",
						"upload": 500,
						"download": 500,
						"rule": "inbound=transit-in auth_user=transit-c1-h1 => route(direct)",
						"metadata": {"sourceIP": "192.0.2.99"}
					},
					{
						"id": "conn-unattributed",
						"start": "2026-01-01T00:00:50Z",
						"upload": 100,
						"download": 200,
						"rule": "inbound=client-in-anytls-443 => route(bal-n7-v6p)",
						"metadata": {"sourceIP": "192.0.2.77"}
					}
				]
			}`)
		}))
		defer srv.Close()

		clashAddr := srv.Listener.Addr().String()
		samples, err := client.QueryClashConnections(context.Background(), clashAddr, "")
		require.NoError(t, err)
		require.Len(t, samples, 2)
		assert.Equal(t, "alice/phone#c1", samples[0].Email)
		assert.Equal(t, int64(1200), samples[0].Upload)
		assert.Equal(t, "198.51.100.14", samples[0].SourceIP)
		assert.Equal(t, "alice/phone#c1", samples[1].Email)
		assert.Equal(t, "203.0.113.88", samples[1].SourceIP)

		ips := aggregateClashOnlineIPsFromSamples(samples)
		require.Equal(t, []proto.UserOnlineIP{
			{
				Email:    "alice/phone#c1",
				IP:       "203.0.113.88",
				LastSeen: time.Date(2026, 1, 1, 0, 0, 35, 0, time.UTC).Unix(),
			},
			{
				Email:    "alice/phone#c1",
				IP:       "198.51.100.14",
				LastSeen: time.Date(2026, 1, 1, 0, 0, 20, 0, time.UTC).Unix(),
			},
		}, ips)
	})
}

func TestSingboxManagerCumulativeAndRestartBracketing(t *testing.T) {
	t.Parallel()

	var (
		mu         sync.Mutex
		counterVal int64 = 1000
		queryCalls int
	)
	v2rayAddr := startFakeSingboxV2RayServer(t, "v2ray.core.app.stats.command.StatsService", func() ([]xrayStat, error) {
		mu.Lock()
		defer mu.Unlock()
		queryCalls++
		return []xrayStat{
			{Name: "user>>>alice@example.com#c1>>>traffic>>>uplink", Value: counterVal},
			{Name: "user>>>alice@example.com#c1>>>traffic>>>downlink", Value: counterVal * 3},
		}, nil
	}, nil)

	clashSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"connections":[{"start":"2026-01-02T00:00:00Z","metadata":{"sourceIP":"203.0.113.55","authUser":"alice@example.com#c1"}}]}`)
	}))
	defer clashSrv.Close()

	dir := filepath.Join(t.TempDir(), "singbox")
	runner := &singboxStatsTestRunner{
		running:     true,
		buildTags:   SingboxBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: true},
		instanceIDs: []string{"sb-inv-1:101:1"},
	}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:   filepath.Join(dir, "config.json"),
		LastGoodPath: filepath.Join(dir, "last-good.json"),
		TempBaseDir:  dir,
		Runner:       runner,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	applySingboxStatsTestConfig(t, mgr, buildSingboxStatsTestConfigJSON(v2rayAddr, clashSrv.Listener.Addr().String(), ""))

	ctx := context.Background()

	// 1. Cumulative mode returns stateless counters + clash_api online IPs.
	cm, err := mgr.CollectCumulativeTraffic(ctx)
	require.NoError(t, err)
	assert.True(t, cm.Supported)
	assert.Equal(t, "sb-inv-1:101:1", cm.CoreInstanceID)
	require.Len(t, cm.UserTrafficTotals, 1)
	assert.Equal(t, int64(1000), cm.UserTrafficTotals[0].UplinkBytes)
	assert.Equal(t, int64(3000), cm.UserTrafficTotals[0].DownlinkBytes)
	require.Len(t, cm.UserOnlineIPs, 1)
	assert.Equal(t, "203.0.113.55", cm.UserOnlineIPs[0].IP)

	// 2. Legacy delta collector computes deltas across stateless reads.
	tm1, err := mgr.CollectTraffic(ctx)
	require.NoError(t, err)
	tm1.Commit()
	mu.Lock()
	counterVal = 1500
	mu.Unlock()
	tm2, err := mgr.CollectTraffic(ctx)
	require.NoError(t, err)
	tm2.Commit()
	require.Len(t, tm2.UserTraffic, 1)
	assert.Equal(t, int64(500), tm2.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(1500), tm2.UserTraffic[0].DownlinkBytes)

	// 3. HTTP /agent/v1/metrics honors X-Waygate-Traffic-Mode: cumulative.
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
	assert.Equal(t, proto.TrafficAccountingModeCumulative, resp.TrafficAccountingMode)
	assert.Equal(t, "sb-inv-1:101:1", resp.CoreInstanceID)
	require.Len(t, resp.UserTrafficTotals, 1)
	assert.Equal(t, int64(1500), resp.UserTrafficTotals[0].UplinkBytes)
	require.Len(t, resp.UserOnlineIPs, 1)
	assert.Equal(t, "203.0.113.55", resp.UserOnlineIPs[0].IP)

	// 4. Mid-query InstanceID change returns ErrTrafficInstanceChanged.
	runner.mu.Lock()
	runner.instanceIDs = []string{"sb-inv-1:101:1", "sb-inv-2:202:2"}
	runner.instanceCall = 0
	runner.mu.Unlock()

	_, err = mgr.CollectCumulativeTraffic(ctx)
	require.ErrorIs(t, err, ErrTrafficInstanceChanged)
}

func TestSingboxManagerBuildTagDiagnosticsAndFallback(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "singbox")
	runner := &singboxStatsTestRunner{
		running:   true,
		buildTags: SingboxBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: false},
	}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:   filepath.Join(dir, "config.json"),
		LastGoodPath: filepath.Join(dir, "last-good.json"),
		TempBaseDir:  dir,
		Runner:       runner,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	raw := buildSingboxStatsTestConfigJSON("127.0.0.1:10085", "127.0.0.1:9090", "")
	applySingboxStatsTestConfig(t, mgr, raw)

	status := mgr.Status(context.Background())
	require.NotNil(t, status.Capabilities)
	assert.False(t, status.Capabilities.SupportsTrafficStats)
	require.Len(t, status.Diagnostics, 2)
	assert.Contains(t, status.Diagnostics[0], "with_v2ray_api")
	assert.Contains(t, status.Diagnostics[1], "with_clash_api")

	// Graceful fallback: CollectCumulativeTraffic and CollectTraffic succeed empty instead of failing node sync.
	cm, err := mgr.CollectCumulativeTraffic(context.Background())
	require.NoError(t, err)
	assert.False(t, cm.Supported)
	assert.Empty(t, cm.UserTrafficTotals)

	tm, err := mgr.CollectTraffic(context.Background())
	require.NoError(t, err)
	assert.Empty(t, tm.UserTraffic)
	assert.Empty(t, tm.UserOnlineIPs)

	// ValidateConfig enriches sing-box check errors with missing build tag context.
	runner.testErr = errors.New("v2ray_api not enabled in build")
	valResp, err := mgr.ValidateConfig(context.Background(), proto.ValidateCoreConfigRequest{
		CoreType: CoreTypeSingbox,
		Config:   string(raw),
	})
	require.NoError(t, err)
	assert.False(t, valResp.Valid)
	assert.Contains(t, valResp.Error, "with_v2ray_api")
}

func TestSingboxOfficialBuildKeepsClashStatsAndGatesBuildTagsHeader(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		connJSON = `{"connections":[{"id":"c-1","upload":1200,"download":4800,"start":"2026-01-02T00:00:00Z","metadata":{"sourceIP":"198.51.100.88","authUser":"alice@example.com#c1"}}]}`
	)
	clashSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		payload := connJSON
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, payload)
	}))
	defer clashSrv.Close()

	dir := filepath.Join(t.TempDir(), "singbox")
	runner := &singboxStatsTestRunner{
		running:     true,
		buildTags:   SingboxBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true},
		instanceIDs: []string{"sb-clash-1:101:1"},
	}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:   filepath.Join(dir, "config.json"),
		LastGoodPath: filepath.Join(dir, "last-good.json"),
		TempBaseDir:  dir,
		Runner:       runner,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	clashOnlyCfg, _ := json.Marshal(map[string]any{
		"inbounds":  []map[string]any{{"type": "hysteria2", "tag": "hy2-in", "listen": "::", "listen_port": 8443}},
		"outbounds": []map[string]any{{"type": "direct", "tag": "direct"}},
		"experimental": map[string]any{
			"clash_api": map[string]any{"external_controller": clashSrv.Listener.Addr().String()},
		},
	})
	applySingboxStatsTestConfig(t, mgr, clashOnlyCfg)

	status := mgr.Status(context.Background())
	require.NotNil(t, status.Capabilities)
	assert.True(t, status.Capabilities.SupportsTrafficStats)
	assert.Equal(t, proto.TrafficStatsModeClashAPI, status.TrafficStatsMode)
	require.Len(t, status.Diagnostics, 1)
	assert.Contains(t, status.Diagnostics[0], "with_v2ray_api")
	assert.Contains(t, status.Diagnostics[0], "clash_api")

	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeSingbox,
		SingboxRunner:   runner,
		SingboxManager:  mgr,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl.Close() }()

	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		CoreManager: ctrl,
		SysMetrics:  newTestCumulativeSysMetrics(t, time.Now),
	})
	require.NoError(t, err)

	// Cumulative metrics use clash_api /connections with monotonic totals and online IPs.
	metricsReq := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
	metricsReq.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
	metricsReq.Header.Set(proto.HeaderIncludeBuildTags, "1")
	metricsRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(metricsRec, metricsReq)
	require.Equal(t, http.StatusOK, metricsRec.Code)

	var mresp proto.MetricsResponse
	require.NoError(t, proto.DecodeStrict(metricsRec.Body, &mresp, proto.DefaultMaxBodyBytes))
	assert.Equal(t, proto.TrafficAccountingModeCumulative, mresp.TrafficAccountingMode)
	assert.Equal(t, proto.TrafficStatsModeClashAPI, mresp.TrafficStatsMode)
	assert.Equal(t, "sb-clash-1:101:1", mresp.CoreInstanceID)
	require.Len(t, mresp.UserTrafficTotals, 1)
	assert.Equal(t, proto.UserTrafficDelta{
		Email:         "alice@example.com#c1",
		UplinkBytes:   1200,
		DownlinkBytes: 4800,
	}, mresp.UserTrafficTotals[0])
	require.Len(t, mresp.UserOnlineIPs, 1)
	assert.Equal(t, "198.51.100.88", mresp.UserOnlineIPs[0].IP)

	// Second poll after c-1 closes and c-2 opens preserves c-1 bytes and adds c-2.
	mu.Lock()
	connJSON = `{"connections":[{"id":"c-2","upload":300,"download":700,"start":"2026-01-02T00:01:00Z","metadata":{"sourceIP":"198.51.100.88","user":"alice@example.com#c1"}}]}`
	mu.Unlock()
	metricsReq2 := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
	metricsReq2.Header.Set(proto.HeaderTrafficMode, proto.TrafficAccountingModeCumulative)
	metricsRec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(metricsRec2, metricsReq2)
	require.Equal(t, http.StatusOK, metricsRec2.Code)
	assert.NotContains(t, metricsRec2.Body.String(), `"traffic_stats_mode"`)
	var mresp2 proto.MetricsResponse
	require.NoError(t, proto.DecodeStrict(metricsRec2.Body, &mresp2, proto.DefaultMaxBodyBytes))
	require.Len(t, mresp2.UserTrafficTotals, 1)
	assert.Equal(t, proto.UserTrafficDelta{
		Email:         "alice@example.com#c1",
		UplinkBytes:   1500,
		DownlinkBytes: 5500,
	}, mresp2.UserTrafficTotals[0])

	// Without X-Waygate-Include-Build-Tags, /agent/v1/health omits build_tags and traffic_stats_mode.
	oldHealthReq := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
	oldHealthRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(oldHealthRec, oldHealthReq)
	require.Equal(t, http.StatusOK, oldHealthRec.Code)
	assert.NotContains(t, oldHealthRec.Body.String(), `"build_tags"`)
	assert.NotContains(t, oldHealthRec.Body.String(), `"traffic_stats_mode"`)

	// With X-Waygate-Include-Build-Tags: 1, /agent/v1/health exposes singbox build_tags and traffic_stats_mode.
	newHealthReq := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
	newHealthReq.Header.Set(proto.HeaderIncludeBuildTags, "1")
	newHealthRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(newHealthRec, newHealthReq)
	require.Equal(t, http.StatusOK, newHealthRec.Code)

	var hresp proto.HealthResponse
	require.NoError(t, proto.DecodeStrict(newHealthRec.Body, &hresp, proto.DefaultMaxBodyBytes))
	require.NotNil(t, hresp.Capabilities)
	assert.True(t, hresp.Capabilities.SupportsTrafficStats)
	assert.Equal(t, proto.TrafficStatsModeClashAPI, hresp.TrafficStatsMode)
	var sbInfo *proto.InstalledCoreInfo
	for i := range hresp.InstalledCores {
		if hresp.InstalledCores[i].Type == CoreTypeSingbox {
			sbInfo = &hresp.InstalledCores[i]
		}
	}
	require.NotNil(t, sbInfo)
	require.NotNil(t, sbInfo.BuildTags)
	assert.Equal(t, proto.CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}, *sbInfo.BuildTags)

	// ActivateCore respects X-Waygate-Include-Build-Tags identically.
	actPayload, _ := json.Marshal(proto.ActivateCoreRequest{CoreType: CoreTypeSingbox})
	actOldReq := httptest.NewRequest(http.MethodPost, proto.PathCoreActivate, bytes.NewReader(actPayload))
	actOldRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(actOldRec, actOldReq)
	require.Equal(t, http.StatusOK, actOldRec.Code)
	assert.NotContains(t, actOldRec.Body.String(), `"build_tags"`)

	actNewReq := httptest.NewRequest(http.MethodPost, proto.PathCoreActivate, bytes.NewReader(actPayload))
	actNewReq.Header.Set(proto.HeaderIncludeBuildTags, "1")
	actNewRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(actNewRec, actNewReq)
	require.Equal(t, http.StatusOK, actNewRec.Code)
	var aresp proto.ActivateCoreResponse
	require.NoError(t, proto.DecodeStrict(actNewRec.Body, &aresp, proto.DefaultMaxBodyBytes))
	require.Len(t, aresp.InstalledCores, 3)
	require.NotNil(t, aresp.InstalledCores[2].BuildTags)
	assert.Equal(t, proto.CoreBuildTags{Known: true, HasV2RayAPI: false, HasClashAPI: true}, *aresp.InstalledCores[2].BuildTags)
}

func TestClashConnectionTrafficTrackerBoundsAndRestart(t *testing.T) {
	t.Parallel()

	tracker := newClashConnectionTrafficTracker()
	tracker.maxConns = 2
	tracker.maxUsers = 2

	// Initial sample skips missing ID and protected emails.
	totals := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "", Email: "alice@example.com#c1", Upload: 999, Download: 999, LastSeen: 10},
		{ID: "t-1", Email: "transit-c1-h1", Upload: 500, Download: 500, LastSeen: 10},
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 100, Download: 200, LastSeen: 10},
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 50, Download: 60, LastSeen: 20},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	// maxUsers=2 evicts oldest user (alice, lastSeen=10), keeping bob and carol.
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 50, DownlinkBytes: 60},
		{Email: "carol@example.com#c1", UplinkBytes: 70, DownlinkBytes: 80},
	}, totals)

	// Counter decrease on reused connection ID counts as delta = cur; bob remains monotonic.
	totals2 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 20, Download: 30, LastSeen: 40},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 100, Download: 130, LastSeen: 50},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 70, DownlinkBytes: 90},
		{Email: "carol@example.com#c1", UplinkBytes: 100, DownlinkBytes: 130},
	}, totals2)

	// InstanceID change starts a fresh epoch cleanly.
	totals3 := tracker.ObserveCumulative("inst-2", []ClashConnectionSample{
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 10, Download: 15, LastSeen: 60},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 10, DownlinkBytes: 15},
	}, totals3)

	// Legacy two-phase PrepareDeltas/Commit does not mutate until Commit, and Reset cancels stale commits.
	deltaTracker := newClashConnectionTrafficTracker()
	snap1 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "d-1", Email: "alice@example.com#c1", Upload: 100, Download: 250, LastSeen: 1},
	})
	assert.Len(t, snap1.deltas, 1)
	deltaTracker.Reset()
	deltaTracker.Commit(snap1)
	snap2 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "d-1", Email: "alice@example.com#c1", Upload: 100, Download: 250, LastSeen: 2},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 100, DownlinkBytes: 250},
	}, snap2.deltas)
	deltaTracker.Commit(snap2)
	snap3 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "d-1", Email: "alice@example.com#c1", Upload: 140, Download: 300, LastSeen: 3},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 40, DownlinkBytes: 50},
	}, snap3.deltas)
}

func TestClashConnectionTrafficTrackerOverflowDoesNotDoubleCount(t *testing.T) {
	t.Parallel()

	// 1. ObserveCumulative with maxConns=2 and 3 live open connections across 4 polls.
	tracker := newClashConnectionTrafficTracker()
	tracker.maxConns = 2
	tracker.maxUsers = 10

	poll1 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 100, Download: 200, LastSeen: 10},
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 50, Download: 60, LastSeen: 20},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 50, DownlinkBytes: 60},
		{Email: "carol@example.com#c1", UplinkBytes: 70, DownlinkBytes: 80},
	}, poll1)

	// Poll 2: all 3 stay open; tracked c-2 and c-3 are retained (no eviction, no double-count).
	poll2 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 80, Download: 90, LastSeen: 20},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 80, DownlinkBytes: 90},
		{Email: "carol@example.com#c1", UplinkBytes: 70, DownlinkBytes: 80},
	}, poll2)

	// Poll 3: c-2 closes, freeing a slot for c-1 which is admitted once cleanly.
	poll3 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 150, DownlinkBytes: 250},
		{Email: "bob@example.com#c1", UplinkBytes: 80, DownlinkBytes: 90},
		{Email: "carol@example.com#c1", UplinkBytes: 70, DownlinkBytes: 80},
	}, poll3)

	// Poll 4: unchanged counters produce zero extra bytes.
	poll4 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, poll3, poll4)

	// 2. PrepareDeltas + Commit with maxConns=2 and 3 live open connections.
	deltaTracker := newClashConnectionTrafficTracker()
	deltaTracker.maxConns = 2
	snap1 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 100, Download: 200, LastSeen: 10},
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 50, Download: 60, LastSeen: 20},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 50, DownlinkBytes: 60},
		{Email: "carol@example.com#c1", UplinkBytes: 70, DownlinkBytes: 80},
	}, snap1.deltas)
	deltaTracker.Commit(snap1)

	snap2 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-2", Email: "bob@example.com#c1", Upload: 80, Download: 90, LastSeen: 20},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "bob@example.com#c1", UplinkBytes: 30, DownlinkBytes: 30},
	}, snap2.deltas)
	deltaTracker.Commit(snap2)

	snap3 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 150, DownlinkBytes: 250},
	}, snap3.deltas)
	deltaTracker.Commit(snap3)

	snap4 := deltaTracker.PrepareDeltas([]ClashConnectionSample{
		{ID: "c-1", Email: "alice@example.com#c1", Upload: 150, Download: 250, LastSeen: 10},
		{ID: "c-3", Email: "carol@example.com#c1", Upload: 70, Download: 80, LastSeen: 30},
	})
	assert.Empty(t, snap4.deltas)
}

func TestClashConnectionTrafficTrackerEvictsInactiveUserBeforeLongLived(t *testing.T) {
	t.Parallel()

	tracker := newClashConnectionTrafficTracker()
	tracker.maxConns = 10
	tracker.maxUsers = 2

	// Poll 1: alice has an older connection, bob has a newer one.
	p1 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-a", Email: "alice@example.com#c1", Upload: 100, Download: 100, LastSeen: 10},
		{ID: "c-b", Email: "bob@example.com#c1", Upload: 200, Download: 200, LastSeen: 50},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 100, DownlinkBytes: 100},
		{Email: "bob@example.com#c1", UplinkBytes: 200, DownlinkBytes: 200},
	}, p1)

	// Poll 2: alice's long-lived idle connection stays open, bob's closes, carol connects.
	// Inactive bob must be evicted, keeping active alice and new carol.
	p2 := tracker.ObserveCumulative("inst-1", []ClashConnectionSample{
		{ID: "c-a", Email: "alice@example.com#c1", Upload: 100, Download: 100, LastSeen: 10},
		{ID: "c-c", Email: "carol@example.com#c1", Upload: 300, Download: 300, LastSeen: 60},
	})
	require.Equal(t, []proto.UserTrafficDelta{
		{Email: "alice@example.com#c1", UplinkBytes: 100, DownlinkBytes: 100},
		{Email: "carol@example.com#c1", UplinkBytes: 300, DownlinkBytes: 300},
	}, p2)
}

func TestSingboxClashWebSocketStreamShortLivedReconnectAndClose(t *testing.T) {
	var (
		connNum     atomic.Int32
		authHeaders sync.Mutex
		seenAuth    []string
		deletedIDs  []string
		delMu       sync.Mutex
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders.Lock()
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		authHeaders.Unlock()

		if r.Method == http.MethodDelete {
			delMu.Lock()
			deletedIDs = append(deletedIDs, r.URL.Path)
			delMu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if r.Header.Get("Upgrade") != "websocket" {
			// HTTP fallback returns empty list simulating short-lived connection already closed before poll.
			_ = json.NewEncoder(w).Encode(map[string]any{"connections": []any{}})
			return
		}

		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close(websocket.StatusNormalClosure, "") }()

		ctx := r.Context()
		attempt := connNum.Add(1)
		if attempt == 1 {
			// Frame 1: short-lived connection opens with 1024/4096 bytes.
			frame1 := `{"connections":[{"id":"short-1","start":"2026-12-20T10:00:00Z","upload":1024,"download":4096,"metadata":{"sourceIP":"198.51.100.20","authUser":"alice/main#c1"}}]}`
			_ = ws.Write(ctx, websocket.MessageText, []byte(frame1))
			time.Sleep(30 * time.Millisecond)
			// Frame 2: short-lived connection closes before 15s poll!
			frame2 := `{"connections":[]}`
			_ = ws.Write(ctx, websocket.MessageText, []byte(frame2))
			time.Sleep(30 * time.Millisecond)
			// Force drop to exercise exponential reconnect backoff.
			return
		}
		// Frame 3 after reconnect: new connection for alice + bob (bob will be kicked).
		frame3 := `{"connections":[
			{"id":"live-alice","start":"2026-12-20T10:00:05Z","upload":256,"download":512,"metadata":{"sourceIP":"198.51.100.21","authUser":"alice/main#c2"}},
			{"id":"live-bob","start":"2026-12-20T10:00:05Z","upload":100,"download":200,"metadata":{"sourceIP":"203.0.113.55","authUser":"bob/main#c1"}},
			{"id":"../evil","start":"2026-12-20T10:00:05Z","upload":10,"download":10,"metadata":{"sourceIP":"203.0.113.56","authUser":"bob/main"}}
		]}`
		_ = ws.Write(ctx, websocket.MessageText, []byte(frame3))
		<-ctx.Done()
	}))
	defer srv.Close()

	clashAddr := srv.Listener.Addr().String()
	client := newDefaultSingboxStatsClient()
	client.clashStream.initialBackoff = 20 * time.Millisecond
	client.clashStream.maxBackoff = 80 * time.Millisecond
	defer func() { _ = client.Close() }()

	dir := filepath.Join(t.TempDir(), "sb-ws")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	runner := &singboxStatsTestRunner{
		running:     true,
		buildTags:   SingboxBuildTags{Known: true, HasClashAPI: true},
		instanceIDs: []string{"sb-inst-1"},
	}
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		LastGoodPath:        filepath.Join(dir, "last-good.json"),
		TempBaseDir:         dir,
		Runner:              runner,
		StatsClient:         client,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	rawCfg := buildSingboxStatsTestConfigJSON("", clashAddr, "top-secret")
	applySingboxStatsTestConfig(t, mgr, rawCfg)

	// Wait until both the short-lived closed connection and post-reconnect connection are accumulated.
	require.Eventually(t, func() bool {
		cm, cerr := mgr.CollectCumulativeTraffic(context.Background())
		if cerr != nil || !cm.Supported {
			return false
		}
		var aliceUp, aliceDown int64
		for _, item := range cm.UserTrafficTotals {
			if item.Email == "alice/main#c1" || item.Email == "alice/main#c2" {
				aliceUp += item.UplinkBytes
				aliceDown += item.DownlinkBytes
			}
		}
		return connNum.Load() >= 2 && aliceUp == 1280 && aliceDown == 4608
	}, 3*time.Second, 20*time.Millisecond)

	// Verify CloseConnections kicks bob/main#c1 (matching base email bob/main) and rejects unsafe "../evil" ID.
	closeResp, err := mgr.CloseConnections(context.Background(), []string{"bob/main"})
	require.NoError(t, err)
	assert.Equal(t, 1, closeResp.Closed)
	assert.Empty(t, closeResp.Errors)
	delMu.Lock()
	assert.Equal(t, []string{"/connections/live-bob"}, deletedIDs)
	delMu.Unlock()

	authHeaders.Lock()
	require.NotEmpty(t, seenAuth)
	assert.Equal(t, "Bearer top-secret", seenAuth[0])
	authHeaders.Unlock()

	// Graceful stop exits goroutine cleanly.
	require.NoError(t, mgr.Close())
}

func TestSingboxClashHTTPFallbackWhenWSUnavailable(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "websocket" {
			http.Error(w, "ws disabled", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"connections": []map[string]any{
				{
					"id":       "http-1",
					"start":    "2026-12-20T10:00:00Z",
					"upload":   500,
					"download": 900,
					"metadata": map[string]any{"sourceIP": "198.51.100.30", "authUser": "carol/main"},
				},
			},
		})
	}))
	defer srv.Close()

	dir := filepath.Join(t.TempDir(), "sb-http")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	runner := &singboxStatsTestRunner{
		running:     true,
		buildTags:   SingboxBuildTags{Known: true, HasClashAPI: true},
		instanceIDs: []string{"sb-http-1"},
	}
	client := newDefaultSingboxStatsClient()
	client.clashStream.initialBackoff = 5 * time.Second
	mgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		LastGoodPath:        filepath.Join(dir, "last-good.json"),
		TempBaseDir:         dir,
		Runner:              runner,
		StatsClient:         client,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	applySingboxStatsTestConfig(t, mgr, buildSingboxStatsTestConfigJSON("", srv.Listener.Addr().String(), ""))

	cm, err := mgr.CollectCumulativeTraffic(context.Background())
	require.NoError(t, err)
	require.True(t, cm.Supported)
	assert.Equal(t, []proto.UserTrafficDelta{{Email: "carol/main", UplinkBytes: 500, DownlinkBytes: 900}}, cm.UserTrafficTotals)
}

func TestClashConnectionIDStalenessOverflowEpochAnd404(t *testing.T) {
	t.Parallel()
	// 1. Strict allowlist on clash connection IDs.
	for _, bad := range []string{"", ".", "..", "a..b", "../evil", "a/b", "a b", "a?b", "a#b", "héllo", strings.Repeat("a", 129)} {
		assert.False(t, isSafeClashConnectionID(bad), "expected unsafe id %q", bad)
	}
	for _, good := range []string{"live-bob", "01943a2e-1234-7000-8000-abcdef012345", "conn_1.2:3-4"} {
		assert.True(t, isSafeClashConnectionID(good), "expected safe id %q", good)
	}

	// 2. Staleness threshold and tracker overflow force HTTP fallback.
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	stream := newClashConnectionsStream(func() time.Time { return now })
	stream.maxStale = 5 * time.Second
	stream.tracker.maxConns = 2
	stream.activeAddr = "127.0.0.1:9090"
	stream.cancel = func() {}
	stream.connected = true
	stream.lastFrameAt = now
	stream.ObserveSamples("inst-1", []ClashConnectionSample{
		{ID: "c1", Email: "alice@example.com", Upload: 10, Download: 20},
	})
	_, _, _, ok := stream.Snapshot("inst-1")
	assert.True(t, ok)
	_, ok = stream.ActiveSamplesIfFresh("127.0.0.1:9090", "")
	assert.True(t, ok)

	// Stale frame (> maxStale) disables both Snapshot and ActiveSamplesIfFresh.
	now = now.Add(6 * time.Second)
	_, _, _, ok = stream.Snapshot("inst-1")
	assert.False(t, ok)
	_, ok = stream.ActiveSamplesIfFresh("127.0.0.1:9090", "")
	assert.False(t, ok)

	// Fresh frame that overflows maxConns also forces HTTP fallback.
	stream.lastFrameAt = now
	stream.ObserveSamples("inst-1", []ClashConnectionSample{
		{ID: "c1", Email: "alice@example.com", Upload: 10, Download: 20},
		{ID: "c2", Email: "bob@example.com", Upload: 10, Download: 20},
		{ID: "c3", Email: "carol@example.com", Upload: 10, Download: 20},
	})
	_, _, _, ok = stream.Snapshot("inst-1")
	assert.False(t, ok)
	_, ok = stream.ActiveSamplesIfFresh("127.0.0.1:9090", "")
	assert.False(t, ok)

	// 3. Pre-restart WS socket frame is dropped when tracker epoch advances.
	wsFrameSent := make(chan struct{})
	wsRelease := make(chan struct{})
	wsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			if r.URL.Path == "/connections/gone-404" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Header.Get("Upgrade") != "websocket" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"connections": []map[string]any{
					{"id": "live-204", "start": "2026-12-20T12:00:00Z", "upload": 1, "download": 1, "metadata": map[string]any{"authUser": "alice@example.com"}},
					{"id": "gone-404", "start": "2026-12-20T12:00:00Z", "upload": 1, "download": 1, "metadata": map[string]any{"authUser": "alice@example.com"}},
				},
			})
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.CloseNow() }()
		<-wsRelease
		_ = ws.Write(r.Context(), websocket.MessageText, []byte(`{"connections":[{"id":"old-1","upload":999,"download":999,"metadata":{"authUser":"stale@example.com"}}]}`))
		close(wsFrameSent)
		<-r.Context().Done()
	}))
	defer wsSrv.Close()

	client := newDefaultSingboxStatsClient()
	client.clashStream.initialBackoff = 500 * time.Millisecond
	defer func() { _ = client.Close() }()

	// Verify 404 is not counted as closed.
	closed, err := client.CloseClashConnectionsByEmail(context.Background(), wsSrv.Listener.Addr().String(), "", []string{"alice@example.com"})
	require.NoError(t, err)
	assert.Equal(t, 1, closed, "HTTP 404 must not be counted in closed count")

	client.EnsureClashStream(wsSrv.Listener.Addr().String(), "", "epoch-1")
	require.Eventually(t, func() bool {
		client.clashStream.mu.Lock()
		defer client.clashStream.mu.Unlock()
		return client.clashStream.connected
	}, 2*time.Second, 10*time.Millisecond)

	// Bump epoch as if sing-box restarted before buffered frame arrives.
	client.clashStream.syncInstance("epoch-2")
	close(wsRelease)
	<-wsFrameSent
	require.Eventually(t, func() bool {
		client.clashStream.mu.Lock()
		defer client.clashStream.mu.Unlock()
		return client.clashStream.lastErr != nil
	}, 2*time.Second, 10*time.Millisecond)
	client.clashStream.mu.Lock()
	_, hasStale := client.clashStream.tracker.userTotals["stale@example.com"]
	client.clashStream.mu.Unlock()
	assert.False(t, hasStale, "buffered frame from pre-restart socket must not pollute new epoch")
}
