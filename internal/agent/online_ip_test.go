package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/prorok210/waygate/internal/proto"
)

func TestOnlineIPWireCodecsRoundTrip(t *testing.T) {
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
	grpcSrv := grpc.NewServer(grpc.ForceServerCodecV2(rawProtoCodec{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "xray.app.stats.command.StatsService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "GetAllOnlineUsers",
				Handler: func(_ any, _ context.Context, _ func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					if allUsersFn == nil {
						return nil, status.Error(codes.Unimplemented, "unsupported")
					}
					users, err := allUsersFn()
					if err != nil {
						return nil, err
					}
					return &rawMessage{data: encodeGetAllOnlineUsersResponse(users)}, nil
				},
			},
			{
				MethodName: "GetStatsOnlineIpList",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					if ipListFn == nil {
						return nil, status.Error(codes.Unimplemented, "unsupported")
					}
					var req rawMessage
					if err := dec(&req); err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
					}
					parsed, err := decodeGetStatsRequest(req.data)
					if err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "wire: %v", err)
					}
					resp, err := ipListFn(parsed.Name)
					if err != nil {
						return nil, err
					}
					return &rawMessage{data: encodeGetStatsOnlineIPListResponse(resp)}, nil
				},
			},
		},
	}, new(struct{}))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() {
		_ = grpcSrv.Serve(ln)
	}()
	t.Cleanup(func() {
		grpcSrv.Stop()
		_ = ln.Close()
	})

	client, err := NewXrayGRPCClient(ln.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestQueryUserOnlineIPsViaGetAllOnlineUsers(t *testing.T) {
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
				return xrayOnlineIPListResponse{}, status.Error(codes.NotFound, "not found")
			}
		},
	)

	got, err := client.QueryUserOnlineIPs(context.Background(), []string{"fallback@example.com"})
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, proto.UserOnlineIP{
		Email:    "alice/phone#c10",
		IP:       "203.0.113.72",
		LastSeen: 1710000250,
	}, got[0])
	assert.Equal(t, proto.UserOnlineIP{
		Email:    "bob/laptop",
		IP:       "2001:db8::42",
		LastSeen: 1710000050,
	}, got[1])
}

func TestQueryUserOnlineIPsFallbackAndUnimplemented(t *testing.T) {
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
			return xrayOnlineIPListResponse{}, status.Error(codes.NotFound, "offline")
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
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  200 0 100 700 0 0 0 0\n",
		"MemTotal: 4096000 kB\nMemAvailable: 1024000 kB\n",
		"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
		"0.75 0.50 0.25 1/80 123\n",
		"3600.0 7000.0\n",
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

	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "node",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		GRPCClient:  mockGRPC,
		SysMetrics:  sysMetrics,
		Clock:       func() time.Time { return now },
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
}
