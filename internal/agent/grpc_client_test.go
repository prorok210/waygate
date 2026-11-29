package agent

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/prorok210/waygate/internal/proto"
)

func TestGRPCWireCodecRoundTrip(t *testing.T) {
	// AddUser AlterInbound round-trip.
	user := proto.XrayUser{
		UUID:  "00000000-0000-4000-8000-000000000001",
		Email: "alice@example.com",
		Flow:  "xtls-rprx-vision",
	}
	addBytes := encodeAlterInboundAddUser("direct-v4", user)
	alterReq, err := decodeAlterInboundRequest(addBytes)
	require.NoError(t, err)
	assert.Equal(t, "direct-v4", alterReq.Tag)
	assert.Equal(t, typeNameAddUserOperation, alterReq.Operation.Type)

	protoUser, err := decodeAddUserOperation(alterReq.Operation.Value)
	require.NoError(t, err)
	assert.Equal(t, user.Email, protoUser.Email)
	assert.Equal(t, typeNameVLESSAccount, protoUser.Account.Type)

	acc, err := decodeVLESSAccount(protoUser.Account.Value)
	require.NoError(t, err)
	assert.Equal(t, user.UUID, acc.ID)
	assert.Equal(t, user.Flow, acc.Flow)

	// RemoveUser AlterInbound round-trip.
	rmBytes := encodeAlterInboundRemoveUser("direct-v4", "alice@example.com")
	rmAlter, err := decodeAlterInboundRequest(rmBytes)
	require.NoError(t, err)
	assert.Equal(t, "direct-v4", rmAlter.Tag)
	assert.Equal(t, typeNameRemoveUserOperation, rmAlter.Operation.Type)

	rmEmail, err := decodeRemoveUserOperation(rmAlter.Operation.Value)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", rmEmail)

	// QueryStats request + response round-trip + traffic parser.
	qsReqBytes := encodeQueryStatsRequest(xrayQueryStatsRequest{Pattern: userStatsPattern, Reset: true})
	qsReq, err := decodeQueryStatsRequest(qsReqBytes)
	require.NoError(t, err)
	assert.Equal(t, "user>>>", qsReq.Pattern)
	assert.True(t, qsReq.Reset)

	qsRespBytes := encodeQueryStatsResponse([]xrayStat{
		{Name: "user>>>bob@example.com>>>traffic>>>downlink", Value: 4096},
		{Name: "user>>>alice@example.com>>>traffic>>>uplink", Value: 1024},
		{Name: "user>>>alice@example.com>>>traffic>>>downlink", Value: 2048},
		{Name: "inbound>>>direct-v4>>>traffic>>>uplink", Value: 99999},
		{Name: "user>>>negative@example.com>>>traffic>>>uplink", Value: -5},
	})
	decodedStats, err := decodeQueryStatsResponse(qsRespBytes)
	require.NoError(t, err)
	deltas := parseUserTrafficStats(decodedStats)
	require.Len(t, deltas, 2)
	assert.Equal(t, "alice@example.com", deltas[0].Email)
	assert.Equal(t, int64(1024), deltas[0].UplinkBytes)
	assert.Equal(t, int64(2048), deltas[0].DownlinkBytes)
	assert.Equal(t, "bob@example.com", deltas[1].Email)
	assert.Equal(t, int64(0), deltas[1].UplinkBytes)
	assert.Equal(t, int64(4096), deltas[1].DownlinkBytes)
}

func TestXrayGRPCClientRealLocalServerRoundTrip(t *testing.T) {
	// Reject non-loopback targets fail-closed.
	for _, bad := range []string{"0.0.0.0:10085", "10.250.0.1:10085", "203.0.113.10:10085", "example.com:10085"} {
		_, err := NewXrayGRPCClient(bad)
		require.ErrorIs(t, err, ErrInvalidLoopbackAddr, "target %q", bad)
	}

	var (
		mu             sync.Mutex
		alterCalls     []xrayAlterInboundRequest
		lastQueryStats xrayQueryStatsRequest
	)

	grpcSrv := grpc.NewServer(grpc.ForceServerCodecV2(rawProtoCodec{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "xray.app.proxyman.command.HandlerService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "AlterInbound",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					var req rawMessage
					if err := dec(&req); err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
					}
					parsed, err := decodeAlterInboundRequest(req.data)
					if err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "wire: %v", err)
					}
					mu.Lock()
					alterCalls = append(alterCalls, parsed)
					mu.Unlock()
					return &rawMessage{}, nil
				},
			},
		},
	}, new(struct{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "xray.app.stats.command.StatsService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "QueryStats",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					var req rawMessage
					if err := dec(&req); err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
					}
					parsed, err := decodeQueryStatsRequest(req.data)
					if err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "wire: %v", err)
					}
					mu.Lock()
					lastQueryStats = parsed
					mu.Unlock()
					payload := encodeQueryStatsResponse([]xrayStat{
						{Name: "user>>>alice@example.com>>>traffic>>>uplink", Value: 5000},
						{Name: "user>>>alice@example.com>>>traffic>>>downlink", Value: 15000},
					})
					return &rawMessage{data: payload}, nil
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
	defer func() { _ = client.Close() }()

	ctx := context.Background()
	user := proto.XrayUser{
		UUID:  "00000000-0000-4000-8000-000000000010",
		Email: "alice@example.com",
		Flow:  "xtls-rprx-vision",
	}
	require.NoError(t, client.AddUser(ctx, "direct-v4", user))
	require.NoError(t, client.RemoveUser(ctx, "direct-v4", "alice@example.com"))
	deltas, err := client.QueryUserTraffic(ctx, true)
	require.NoError(t, err)
	require.Len(t, deltas, 1)
	assert.Equal(t, "alice@example.com", deltas[0].Email)
	assert.Equal(t, int64(5000), deltas[0].UplinkBytes)
	assert.Equal(t, int64(15000), deltas[0].DownlinkBytes)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, alterCalls, 2)
	assert.Equal(t, "direct-v4", alterCalls[0].Tag)
	assert.Equal(t, typeNameAddUserOperation, alterCalls[0].Operation.Type)
	assert.Equal(t, "direct-v4", alterCalls[1].Tag)
	assert.Equal(t, typeNameRemoveUserOperation, alterCalls[1].Operation.Type)
	assert.Equal(t, "user>>>", lastQueryStats.Pattern)
	assert.True(t, lastQueryStats.Reset)
}

type mockGRPCClient struct {
	mu             sync.Mutex
	added          []string
	removed        []string
	failAddEmail   string
	addErrByEmail  map[string]error
	rmErrByEmail   map[string]error
	traffic        []proto.UserTrafficDelta
	trafficErr     error
	lastQueryReset bool
	queryCalls     int
}

func (m *mockGRPCClient) AddUser(_ context.Context, tag string, user proto.XrayUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.addErrByEmail != nil {
		if err, ok := m.addErrByEmail[user.Email]; ok && err != nil {
			return err
		}
	}
	if m.failAddEmail != "" && user.Email == m.failAddEmail {
		return errors.New("xray rejected add")
	}
	m.added = append(m.added, tag+":"+user.Email+":"+user.UUID)
	return nil
}

func (m *mockGRPCClient) RemoveUser(_ context.Context, tag, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rmErrByEmail != nil {
		if err, ok := m.rmErrByEmail[email]; ok && err != nil {
			return err
		}
	}
	m.removed = append(m.removed, tag+":"+email)
	return nil
}

func (m *mockGRPCClient) QueryUserTraffic(_ context.Context, reset bool) ([]proto.UserTrafficDelta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastQueryReset = reset
	m.queryCalls++
	if m.trafficErr != nil {
		return nil, m.trafficErr
	}
	out := make([]proto.UserTrafficDelta, len(m.traffic))
	copy(out, m.traffic)
	return out, nil
}

func TestUserSyncerDiffAndTransitProtection(t *testing.T) {
	mock := &mockGRPCClient{}
	syncer, err := NewUserSyncer(mock)
	require.NoError(t, err)

	ctx := context.Background()
	u1 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com"}
	u2 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"}
	u2Rotated := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000009", Email: "bob@example.com"}

	// Protected transit*/api inbounds and egress-*/transit-*/chain-* users MUST be rejected fail-closed with 0 RPCs.
	for _, protectedTag := range []string{"transit", "transit0", "TRANSIT99", "transit-v4", "transit-v6", "transit-wg", "transit-extra", "api"} {
		_, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: protectedTag, Users: []proto.XrayUser{u1}}},
		})
		require.ErrorIs(t, err, ErrProtectedInbound, "tag %q", protectedTag)
	}
	for _, protectedEmail := range []string{"egress-0", "EGRESS-1", "transit-c1-h1", "TRANSIT-C2-H3", "chain-1-hop-1", "CHAIN-9"} {
		_, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{
				Tag: "client-v4",
				Users: []proto.XrayUser{{
					UUID:  "00000000-0000-4000-8000-000000000099",
					Email: protectedEmail,
				}},
			}},
		})
		require.ErrorIsf(t, err, ErrProtectedInbound, "protected email %q", protectedEmail)
	}
	assert.Empty(t, mock.added)
	assert.Empty(t, mock.removed)

	// ResetFromConfig / setStateLocked must also ignore transit* inbounds and egress-/transit-/chain- users.
	syncer.ResetFromConfig(map[string][]proto.XrayUser{
		"transit0":   {u1},
		"transit-wg": {u1},
		"api":        {u1},
		"client-v4": {
			u1,
			{UUID: "00000000-0000-4000-8000-000000000091", Email: "egress-0"},
			{UUID: "00000000-0000-4000-8000-000000000092", Email: "transit-c1-h1"},
			{UUID: "00000000-0000-4000-8000-000000000093", Email: "chain-1-hop-1"},
		},
	})
	snap := syncer.Snapshot()
	assert.NotContains(t, snap, "transit0")
	assert.NotContains(t, snap, "transit-wg")
	assert.NotContains(t, snap, "api")
	require.Len(t, snap["client-v4"], 1)
	assert.Contains(t, snap["client-v4"], u1.Email)
	syncer.Invalidate()

	// Universal node client inbound tags (client-v4, client-v6, client-p4443-v4) work cleanly.
	respClientTags, err := syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{
			{Tag: "client-v4", Users: []proto.XrayUser{u1}},
			{Tag: "client-p4443-v6", Users: []proto.XrayUser{u2}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, respClientTags.Added)
	mock.added = nil
	syncer.Invalidate()

	// Invalid UUID or duplicate tag fails closed.
	_, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag:   "direct-v4",
			Users: []proto.XrayUser{{UUID: "not-a-uuid", Email: "bad@example.com"}},
		}},
	})
	require.ErrorIs(t, err, ErrInvalidSyncRequest)

	// 1. Initial sync adds u1 and u2.
	resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u1, u2}}},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.Added)
	assert.Equal(t, 0, resp.Removed)
	assert.Equal(t, 0, resp.Unchanged)
	assert.Empty(t, resp.Errors)

	// 2. Identical sync leaves both unchanged.
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u1, u2}}},
	})
	require.NoError(t, err)
	assert.Equal(t, 0, resp.Added)
	assert.Equal(t, 0, resp.Removed)
	assert.Equal(t, 2, resp.Unchanged)

	// 3. Remove u1 and rotate u2 UUID -> 2 removals (u1 + old u2), 1 addition (new u2).
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated}}},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.Removed)
	assert.Equal(t, 1, resp.Added)
	assert.Equal(t, 0, resp.Unchanged)

	// 4. Partial error leaves failed user untracked so next sync retries.
	mock.failAddEmail = "charlie@example.com"
	u3 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000003", Email: "charlie@example.com"}
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated, u3}}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, resp.Unchanged)
	assert.Equal(t, 0, resp.Added)
	assert.Len(t, resp.Errors, 1)

	mock.failAddEmail = ""
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated, u3}}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, resp.Added)
	assert.Equal(t, 1, resp.Unchanged)
	assert.Empty(t, resp.Errors)
}

type mockInstanceInspector struct {
	mu  sync.Mutex
	id  string
	err error
}

func (m *mockInstanceInspector) InstanceID(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.id, m.err
}

func (m *mockInstanceInspector) Set(id string, err error) {
	m.mu.Lock()
	m.id = id
	m.err = err
	m.mu.Unlock()
}

type statefulMockGRPCClient struct {
	mu           sync.Mutex
	live         map[string]map[string]proto.XrayUser
	failRmEmail  string
	failAddAfter map[string]error
	addCalls     int
	rmCalls      int
}

func (m *statefulMockGRPCClient) AddUser(_ context.Context, tag string, user proto.XrayUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addCalls++
	if m.live == nil {
		m.live = make(map[string]map[string]proto.XrayUser)
	}
	if m.live[tag] == nil {
		m.live[tag] = make(map[string]proto.XrayUser)
	}
	if _, exists := m.live[tag][user.Email]; exists {
		return status.Errorf(codes.Unknown, "app/proxyman/inbound: User %s already exists.", user.Email)
	}
	if err := m.failAddAfter[user.Email]; err != nil {
		return err
	}
	m.live[tag][user.Email] = user
	return nil
}

func (m *statefulMockGRPCClient) RemoveUser(_ context.Context, tag, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rmCalls++
	if m.failRmEmail != "" && email == m.failRmEmail {
		return status.Error(codes.Unavailable, "xray unavailable during reconcile remove")
	}
	if m.live == nil || m.live[tag] == nil {
		return status.Errorf(codes.Unknown, "app/proxyman/inbound: User %s not found.", email)
	}
	if _, exists := m.live[tag][email]; !exists {
		return status.Errorf(codes.Unknown, "app/proxyman/inbound: User %s not found.", email)
	}
	delete(m.live[tag], email)
	return nil
}

func (m *statefulMockGRPCClient) QueryUserTraffic(_ context.Context, _ bool) ([]proto.UserTrafficDelta, error) {
	return nil, nil
}

func TestUserSyncerIdempotentResponsesAndExternalRestart(t *testing.T) {
	ctx := context.Background()
	alice := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com", Flow: "xtls-rprx-vision"}
	aliceRevoked := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000099", Email: "alice@example.com", Flow: ""}
	bob := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"}
	bobRotated := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000009", Email: "bob@example.com"}

	t.Run("untracked_already_exists_reconciles_stale_uuid_via_remove_and_readd", func(t *testing.T) {
		// Simulate Xray already holding alice with an old/revoked UUID while UserSyncer has no tracked state
		// (e.g. after Invalidate() or waygate-agent restart with live users still in Xray memory).
		stateful := &statefulMockGRPCClient{
			live: map[string]map[string]proto.XrayUser{
				"direct-v4": {
					alice.Email: aliceRevoked,
				},
			},
		}
		syncer, err := NewUserSyncer(stateful)
		require.NoError(t, err)

		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice, bob}}},
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Errors)
		assert.Equal(t, 1, resp.Removed)
		assert.Equal(t, 2, resp.Added)
		assert.Equal(t, 0, resp.Unchanged)

		// Xray live state MUST now hold alice's new UUID & Flow (old/revoked UUID replaced!).
		gotLive := stateful.live["direct-v4"][alice.Email]
		assert.Equal(t, alice.UUID, gotLive.UUID)
		assert.Equal(t, alice.Flow, gotLive.Flow)
		gotSnap := syncer.Snapshot()["direct-v4"][alice.Email]
		assert.Equal(t, alice.UUID, gotSnap.UUID)
		assert.Equal(t, alice.Flow, gotSnap.Flow)

		// Subsequent sync converges cleanly as Unchanged with 0 RPCs.
		beforeAdds, beforeRms := stateful.addCalls, stateful.rmCalls
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice, bob}}},
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Errors)
		assert.Equal(t, 2, resp.Unchanged)
		assert.Equal(t, 0, resp.Added)
		assert.Equal(t, 0, resp.Removed)
		assert.Equal(t, beforeAdds, stateful.addCalls)
		assert.Equal(t, beforeRms, stateful.rmCalls)

		// If reconcile RemoveUser fails, alice MUST NOT be marked converged in state.
		syncer.Invalidate()
		stateful.failRmEmail = alice.Email
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice}}},
		})
		require.NoError(t, err)
		assert.Len(t, resp.Errors, 1)
		_, tracked := syncer.Snapshot()["direct-v4"][alice.Email]
		assert.False(t, tracked, "alice must not be marked converged when reconcile-remove fails")

		// If reconcile retry AddUser fails, alice MUST NOT be marked converged in state.
		stateful.failRmEmail = ""
		stateful.failAddAfter = map[string]error{alice.Email: errors.New("retry add rejected")}
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice}}},
		})
		require.NoError(t, err)
		assert.Len(t, resp.Errors, 1)
		_, tracked = syncer.Snapshot()["direct-v4"][alice.Email]
		assert.False(t, tracked, "alice must not be marked converged when reconcile-add fails")
	})

	t.Run("idempotent_not_found_and_handler_not_found_fail_closed", func(t *testing.T) {
		mock := &mockGRPCClient{
			rmErrByEmail: map[string]error{
				alice.Email: status.Error(codes.Unknown, "app/proxyman/inbound: User alice@example.com not found."),
			},
		}
		syncer, err := NewUserSyncer(mock)
		require.NoError(t, err)
		syncer.ResetFromConfig(map[string][]proto.XrayUser{
			"direct-v4": {alice, bob},
		})

		// RemoveUser returning "user not found" converges cleanly with 0 errors and removes from state.
		// Rotate bob when RemoveUser returns "not found" still proceeds to AddUser cleanly.
		mock.rmErrByEmail[bob.Email] = status.Error(codes.NotFound, "user not found")
		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bobRotated}}},
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Errors)
		assert.Equal(t, 1, resp.Added)

		snap := syncer.Snapshot()["direct-v4"]
		_, hasAlice := snap[alice.Email]
		assert.False(t, hasAlice, "expected alice removed from state after not-found")
		assert.Equal(t, bobRotated.UUID, snap[bob.Email].UUID)

		// Handler/inbound not found MUST NOT be swallowed as converged!
		mock.rmErrByEmail[bob.Email] = status.Error(codes.NotFound, "handler not found: direct-v4")
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{}}},
		})
		require.NoError(t, err)
		assert.Len(t, resp.Errors, 1)
		_, stillTracked := syncer.Snapshot()["direct-v4"][bob.Email]
		assert.True(t, stillTracked, "bob should remain tracked when handler-not-found fails removal")
	})

	t.Run("external_xray_restart_reloads_disk_baseline_and_reconciles", func(t *testing.T) {
		mock := &mockGRPCClient{}
		inspector := &mockInstanceInspector{id: "inv-1:1001:100"}
		diskUsers := map[string][]proto.XrayUser{
			"direct-v4": {alice},
		}
		syncer, err := NewUserSyncer(mock, WithInstanceInspector(inspector, func() map[string][]proto.XrayUser {
			return diskUsers
		}))
		require.NoError(t, err)
		syncer.ResetFromConfig(diskUsers)

		// Sync #1: revoke alice, live-add bob (disk still only has alice!).
		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, resp.Removed)
		assert.Equal(t, 1, resp.Added)
		assert.Empty(t, resp.Errors)

		// Transient inspector error must NOT clear lastInstanceID or drop tracked state.
		inspector.Set("", errors.New("temporary systemd dbus timeout"))
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, resp.Unchanged)
		assert.Equal(t, 0, resp.Added)
		assert.Equal(t, 0, resp.Removed)

		// External crash/restart: systemd assigns new InvocationID/PID -> Xray reloaded disk config ([alice]).
		inspector.Set("inv-2:2002:555", nil)
		beforeAdd := len(mock.added)
		beforeRm := len(mock.removed)
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, resp.Removed)
		assert.Equal(t, 1, resp.Added)
		assert.Empty(t, resp.Errors)
		assert.Len(t, mock.removed, beforeRm+1)
		assert.Len(t, mock.added, beforeAdd+1)

		// Subsequent sync with same instance ID is a no-op (Unchanged=1).
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, resp.Unchanged)
		assert.Equal(t, 0, resp.Added)
		assert.Equal(t, 0, resp.Removed)
	})
}

func TestTrafficDeltaTrackerMonotonicRestartAndTwoPhaseCommit(t *testing.T) {
	tracker := NewTrafficDeltaTracker()

	// 1. Initial cumulative snapshot; before Commit, repeated Prepare must return identical deltas.
	snap1 := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
		{Email: "alice@example.com", UplinkBytes: 1000, DownlinkBytes: 2000},
	})
	require.Len(t, snap1.Deltas, 2)
	assert.Equal(t, "alice@example.com", snap1.Deltas[0].Email)
	assert.Equal(t, int64(1000), snap1.Deltas[0].UplinkBytes)
	assert.Equal(t, int64(400), snap1.Deltas[1].DownlinkBytes)

	// Simulate failed HTTP write: do NOT commit snap1; next read has +500 bytes for alice.
	snap1Retry := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1500, DownlinkBytes: 2000},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
	})
	require.Len(t, snap1Retry.Deltas, 2)
	assert.Equal(t, int64(1500), snap1Retry.Deltas[0].UplinkBytes)
	tracker.Commit(snap1Retry)

	// 2. Identical cumulative values emit zero deltas.
	snapSame := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1500, DownlinkBytes: 2000},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
	})
	assert.Empty(t, snapSame.Deltas)
	tracker.Commit(snapSame)

	// 3. Monotonic increment emits exact delta.
	snapInc := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1800, DownlinkBytes: 2500},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 900},
	})
	require.Len(t, snapInc.Deltas, 2)
	assert.Equal(t, int64(300), snapInc.Deltas[0].UplinkBytes)
	assert.Equal(t, int64(500), snapInc.Deltas[0].DownlinkBytes)
	assert.Equal(t, int64(0), snapInc.Deltas[1].UplinkBytes)
	assert.Equal(t, int64(500), snapInc.Deltas[1].DownlinkBytes)
	tracker.Commit(snapInc)

	// 4. Counter drop (cur < prev after Xray restart) treats cur as new epoch delta per direction.
	snapRestart := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 120, DownlinkBytes: 340},
		{Email: "bob@example.com", UplinkBytes: 50, DownlinkBytes: 950}, // up reset (<200), down grew (>900)
	})
	require.Len(t, snapRestart.Deltas, 2)
	assert.Equal(t, int64(120), snapRestart.Deltas[0].UplinkBytes)
	assert.Equal(t, int64(340), snapRestart.Deltas[0].DownlinkBytes)
	assert.Equal(t, int64(50), snapRestart.Deltas[1].UplinkBytes)
	assert.Equal(t, int64(50), snapRestart.Deltas[1].DownlinkBytes)
	tracker.Commit(snapRestart)

	// 5. Reset() advances epoch so an in-flight stale Commit cannot restore pre-restart baselines.
	staleSnap := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 9999, DownlinkBytes: 9999},
	})
	tracker.Reset()
	tracker.Commit(staleSnap) // MUST be ignored because epoch changed!
	afterReset := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 500, DownlinkBytes: 600},
	})
	require.Len(t, afterReset.Deltas, 1)
	assert.Equal(t, int64(500), afterReset.Deltas[0].UplinkBytes)
	assert.Equal(t, int64(600), afterReset.Deltas[0].DownlinkBytes)

	// 6. Concurrent access under -race.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			s := tracker.Prepare([]proto.UserTrafficDelta{
				{Email: "alice@example.com", UplinkBytes: int64(n * 100), DownlinkBytes: int64(n * 200)},
			})
			tracker.Commit(s)
			if n%3 == 0 {
				tracker.Reset()
			}
		}(i)
	}
	wg.Wait()
}

func TestXrayGRPCClientRetriesTransientUnavailable(t *testing.T) {
	var (
		alterCalls atomic.Int32
		queryCalls atomic.Int32
		mu         sync.Mutex
		alterErrs  []error
		queryErrs  []error
	)

	nextErr := func(queue *[]error) error {
		mu.Lock()
		defer mu.Unlock()
		if len(*queue) == 0 {
			return nil
		}
		err := (*queue)[0]
		*queue = (*queue)[1:]
		return err
	}

	grpcSrv := grpc.NewServer(grpc.ForceServerCodecV2(rawProtoCodec{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "xray.app.proxyman.command.HandlerService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "AlterInbound",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					var req rawMessage
					if err := dec(&req); err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
					}
					alterCalls.Add(1)
					if err := nextErr(&alterErrs); err != nil {
						return nil, err
					}
					return &rawMessage{}, nil
				},
			},
		},
	}, new(struct{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "xray.app.stats.command.StatsService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "QueryStats",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					var req rawMessage
					if err := dec(&req); err != nil {
						return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
					}
					queryCalls.Add(1)
					if err := nextErr(&queryErrs); err != nil {
						return nil, err
					}
					payload := encodeQueryStatsResponse([]xrayStat{
						{Name: "user>>>alice@example.com>>>traffic>>>uplink", Value: 42},
					})
					return &rawMessage{data: payload}, nil
				},
			},
		},
	}, new(struct{}))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = grpcSrv.Serve(ln) }()
	t.Cleanup(grpcSrv.Stop)

	client, err := NewXrayGRPCClient(ln.Addr().String(), WithGRPCRetry(3, time.Millisecond))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	unavail := status.Error(codes.Unavailable, "xray restarting")

	// 1. AddUser retries two transient Unavailable errors and succeeds on attempt 3.
	mu.Lock()
	alterErrs = []error{unavail, unavail}
	mu.Unlock()
	alterCalls.Store(0)
	require.NoError(t, client.AddUser(ctx, "client", proto.XrayUser{
		UUID:  "00000000-0000-4000-8000-000000000001",
		Email: "alice@example.com",
	}))
	assert.Equal(t, int32(3), alterCalls.Load())

	// 2. RemoveUser retries transient Unavailable and succeeds.
	mu.Lock()
	alterErrs = []error{unavail}
	mu.Unlock()
	alterCalls.Store(0)
	require.NoError(t, client.RemoveUser(ctx, "client", "alice@example.com"))
	assert.Equal(t, int32(2), alterCalls.Load())

	// 3. QueryUserTraffic retries transient Unavailable and returns parsed stats.
	mu.Lock()
	queryErrs = []error{unavail, unavail}
	mu.Unlock()
	queryCalls.Store(0)
	deltas, err := client.QueryUserTraffic(ctx, false)
	require.NoError(t, err)
	require.Len(t, deltas, 1)
	assert.Equal(t, int64(42), deltas[0].UplinkBytes)
	assert.Equal(t, int32(3), queryCalls.Load())

	// 4. Non-Unavailable errors MUST NOT be retried.
	mu.Lock()
	alterErrs = []error{status.Error(codes.NotFound, "user not found")}
	mu.Unlock()
	alterCalls.Store(0)
	err = client.RemoveUser(ctx, "client", "missing@example.com")
	require.Error(t, err)
	assert.Equal(t, int32(1), alterCalls.Load())

	// 5. Persistent Unavailable exhausts bounded retry budget (3 attempts) and returns Unavailable.
	mu.Lock()
	alterErrs = []error{unavail, unavail, unavail, unavail}
	mu.Unlock()
	alterCalls.Store(0)
	err = client.RemoveUser(ctx, "client", "alice@example.com")
	require.Error(t, err)
	code, ok := grpcStatusCode(err)
	assert.True(t, ok)
	assert.Equal(t, codes.Unavailable, code)
	assert.Equal(t, int32(3), alterCalls.Load())
}
