package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
	"github.com/prorok210/waygate/internal/proto"
)

func TestOnlineIPWireCodecsRoundTrip(t *testing.T) {
	t.Parallel()
	reqBytes := encodeGetStatsRequest(xrayGetStatsRequest{
		Name:  "user>>>alice/main>>>online",
		Reset: false,
	})
	req, err := decodeGetStatsRequest(reqBytes)
	require.NoError(t, err)
	assert.Equal(t, "user>>>alice/main>>>online", req.Name)
	assert.False(t, req.Reset)

	allUsersBytes := encodeGetAllOnlineUsersResponse([]string{
		"user>>>alice/main>>>online",
		"bob/laptop",
	})
	users, err := decodeGetAllOnlineUsersResponse(allUsersBytes)
	require.NoError(t, err)
	assert.Equal(t, []string{"user>>>alice/main>>>online", "bob/laptop"}, users)

	ipRespBytes := encodeGetStatsOnlineIPListResponse(xrayOnlineIPListResponse{
		Name: "user>>>alice/main>>>online",
		IPs: map[string]int64{
			"198.51.100.72": 1710000100,
			"203.0.113.44":  1710000200,
		},
	})
	ipResp, err := decodeGetStatsOnlineIPListResponse(ipRespBytes)
	require.NoError(t, err)
	assert.Equal(t, "user>>>alice/main>>>online", ipResp.Name)
	assert.Equal(t, int64(1710000100), ipResp.IPs["198.51.100.72"])
	assert.Equal(t, int64(1710000200), ipResp.IPs["203.0.113.44"])
}

func startFakeStatsGRPCServer(
	t *testing.T,
	allUsersFn func() ([]string, error),
	ipListFn func(name string) (xrayOnlineIPListResponse, error),
) *XrayGRPCClient {
	t.Helper()
	addr := startFakeH2CGRPCServer(t, map[string]fakeGRPCUnaryFunc{
		grpcMethodGetAllOnlineUsers: func(_ context.Context, _ []byte) ([]byte, error) {
			if allUsersFn == nil {
				return nil, h2cgrpc.NewStatusError(h2cgrpc.CodeUnimplemented, "unsupported")
			}
			users, err := allUsersFn()
			if err != nil {
				return nil, err
			}
			return encodeGetAllOnlineUsersResponse(users), nil
		},
		grpcMethodGetStatsOnlineIPList: func(_ context.Context, payload []byte) ([]byte, error) {
			if ipListFn == nil {
				return nil, h2cgrpc.NewStatusError(h2cgrpc.CodeUnimplemented, "unsupported")
			}
			parsed, err := decodeGetStatsRequest(payload)
			if err != nil {
				return nil, h2cgrpc.StatusErrorf(h2cgrpc.CodeInvalidArgument, "wire: %v", err)
			}
			resp, err := ipListFn(parsed.Name)
			if err != nil {
				return nil, err
			}
			return encodeGetStatsOnlineIPListResponse(resp), nil
		},
	})

	client, err := NewXrayGRPCClient(addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestQueryUserOnlineIPsViaGetAllOnlineUsers(t *testing.T) {
	t.Parallel()
	client := startFakeStatsGRPCServer(
		t,
		func() ([]string, error) {
			return []string{
				"user>>>egress-hop1>>>online",
				"user>>>alice/phone#c10>>>online",
				"user>>>bob/laptop>>>online",
				"user>>>loopback-only>>>online",
			}, nil
		},
		func(name string) (xrayOnlineIPListResponse, error) {
			switch name {
			case "user>>>alice/phone#c10>>>online":
				return xrayOnlineIPListResponse{
					Name: name,
					IPs: map[string]int64{
						"198.51.100.12":       1710000100,
						"::ffff:203.0.113.72": 1710000250,
						"127.0.0.1":           1710000999, // loopback must be ignored
						"not-an-ip":           1710000999,
					},
				}, nil
			case "user>>>bob/laptop>>>online":
				return xrayOnlineIPListResponse{
					Name: name,
					IPs: map[string]int64{
						"2001:db8::42": 1710000050,
					},
				}, nil
			case "user>>>loopback-only>>>online":
				return xrayOnlineIPListResponse{
					Name: name,
					IPs: map[string]int64{
						"127.0.0.1": 1710000500,
						"::1":       1710000600,
					},
				}, nil
			default:
				return xrayOnlineIPListResponse{}, h2cgrpc.NewStatusError(h2cgrpc.CodeNotFound, "not found")
			}
		},
	)

	got, err := client.QueryUserOnlineIPs(context.Background(), []string{"fallback@example.com"})
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, proto.UserOnlineIP{
		Email:    "alice/phone#c10",
		IP:       "203.0.113.72",
		LastSeen: 1710000250,
	}, got[0])
	assert.Equal(t, proto.UserOnlineIP{
		Email:    "alice/phone#c10",
		IP:       "198.51.100.12",
		LastSeen: 1710000100,
	}, got[1])
	assert.Equal(t, proto.UserOnlineIP{
		Email:    "bob/laptop",
		IP:       "2001:db8::42",
		LastSeen: 1710000050,
	}, got[2])
}

func TestQueryUserOnlineIPsFallbackAndUnimplemented(t *testing.T) {
	t.Parallel()
	// 1. GetAllOnlineUsers returns Unimplemented -> falls back cleanly to fallbackEmails.
	fallbackClient := startFakeStatsGRPCServer(
		t,
		nil,
		func(name string) (xrayOnlineIPListResponse, error) {
			if name == "user>>>alice/main>>>online" {
				return xrayOnlineIPListResponse{
					Name: name,
					IPs: map[string]int64{
						"198.51.100.72": 1710000300,
					},
				}, nil
			}
			return xrayOnlineIPListResponse{}, h2cgrpc.NewStatusError(h2cgrpc.CodeNotFound, "offline")
		},
	)

	got, err := fallbackClient.QueryUserOnlineIPs(context.Background(), []string{
		"transit-v4",
		"alice/main",
		"offline/sub",
		"alice/main",
	})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "alice/main", got[0].Email)
	assert.Equal(t, "198.51.100.72", got[0].IP)

	// 2. GetStatsOnlineIpList itself returns Unimplemented -> fail-safe empty result with nil error.
	unsupportedClient := startFakeStatsGRPCServer(t, nil, nil)
	gotUnsupported, err := unsupportedClient.QueryUserOnlineIPs(context.Background(), []string{"alice/main"})
	require.NoError(t, err)
	assert.Empty(t, gotUnsupported)

	// 3. Non-Unimplemented error from GetAllOnlineUsers with no fallback emails must be surfaced.
	failingAllUsersClient := startFakeStatsGRPCServer(
		t,
		func() ([]string, error) {
			return nil, h2cgrpc.NewStatusError(h2cgrpc.CodeUnavailable, "xray stats unavailable")
		},
		nil,
	)
	_, err = failingAllUsersClient.QueryUserOnlineIPs(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "xray stats unavailable")
}

type onlineCapableMockGRPC struct {
	mu           sync.Mutex
	traffic      []proto.UserTrafficDelta
	onlineIPs    []proto.UserOnlineIP
	onlineErr    error
	lastFallback []string
}

func (m *onlineCapableMockGRPC) AddUser(context.Context, string, proto.XrayUser) error { return nil }
func (m *onlineCapableMockGRPC) RemoveUser(context.Context, string, string) error      { return nil }
func (m *onlineCapableMockGRPC) QueryUserTraffic(context.Context, bool) ([]proto.UserTrafficDelta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]proto.UserTrafficDelta(nil), m.traffic...), nil
}
func (m *onlineCapableMockGRPC) QueryUserOnlineIPs(_ context.Context, fallbackEmails []string) ([]proto.UserOnlineIP, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastFallback = append([]string(nil), fallbackEmails...)
	if m.onlineErr != nil {
		return nil, m.onlineErr
	}
	return append([]proto.UserOnlineIP(nil), m.onlineIPs...), nil
}

func TestServerMetricsIncludesOnlineIPsAndFailsSafe(t *testing.T) {
	t.Parallel()
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  200 0 100 700 0 0 0 0\n",
		"MemTotal: 4096000 kB\nMemAvailable: 1024000 kB\n",
		"0.75 0.50 0.25 1/80 123\n",
	)
	sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 20 << 30, 100 << 30, nil
		},
	})
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              &mockXrayRunner{running: true, version: "25.2.0"},
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &onlineCapableMockGRPC{
		traffic: []proto.UserTrafficDelta{
			{Email: "alice/main", UplinkBytes: 100, DownlinkBytes: 200},
		},
		onlineIPs: []proto.UserOnlineIP{
			{Email: "alice/main", IP: "198.51.100.72", LastSeen: 1710000111},
		},
	}

	var errBuf bytes.Buffer
	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "node",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		GRPCClient:  mockGRPC,
		SysMetrics:  sysMetrics,
		Clock:       func() time.Time { return now },
		ErrorLog:    log.New(&errBuf, "", 0),
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var resp proto.MetricsResponse
	require.NoError(t, proto.DecodeStrict(rec.Body, &resp, 64<<10))
	require.Len(t, resp.UserOnlineIPs, 1)
	assert.Equal(t, "alice/main", resp.UserOnlineIPs[0].Email)
	assert.Equal(t, "198.51.100.72", resp.UserOnlineIPs[0].IP)

	// Online IP error MUST NOT break /agent/v1/metrics (fail-safe degradation).
	mockGRPC.mu.Lock()
	mockGRPC.onlineErr = errors.New("stats online unavailable")
	mockGRPC.mu.Unlock()

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil))
	require.Equal(t, http.StatusOK, rec2.Code)

	var rawMap map[string]any
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &rawMap))
	_, hasOnlineField := rawMap["user_online_ips"]
	assert.False(t, hasOnlineField, "user_online_ips should be omitted when empty or unavailable")
	assert.Contains(t, errBuf.String(), "online IP collect failed")
	assert.Contains(t, errBuf.String(), "stats online unavailable")
}

func TestQueryUserOnlineIPsNo512CapAndParallel(t *testing.T) {
	t.Parallel()
	const totalUsers = 600
	var (
		inFlight atomic.Int32
		maxSeen  atomic.Int32
	)
	users := make([]string, totalUsers)
	for i := range totalUsers {
		users[i] = fmt.Sprintf("user-%04d/main", i)
	}
	client := startFakeStatsGRPCServer(
		t,
		func() ([]string, error) { return users, nil },
		func(name string) (xrayOnlineIPListResponse, error) {
			cur := inFlight.Add(1)
			for {
				prev := maxSeen.Load()
				if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			defer inFlight.Add(-1)
			return xrayOnlineIPListResponse{
				Name: name,
				IPs:  map[string]int64{"198.51.100.72": 1710000100},
			}, nil
		},
	)

	got, err := client.QueryUserOnlineIPs(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, got, totalUsers, "online IP query must not truncate at 512 users")
	assert.Equal(t, "user-0000/main", got[0].Email)
	assert.Equal(t, "user-0599/main", got[totalUsers-1].Email)
	assert.Greater(t, maxSeen.Load(), int32(1), "online IP queries should execute concurrently")
	assert.LessOrEqual(t, maxSeen.Load(), int32(onlineIPQueryConcurrency))
}
