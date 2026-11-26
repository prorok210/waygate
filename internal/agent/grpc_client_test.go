package agent

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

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
	if err != nil {
		t.Fatalf("decodeAlterInboundRequest(add): %v", err)
	}
	if alterReq.Tag != "direct-v4" || alterReq.Operation.Type != typeNameAddUserOperation {
		t.Fatalf("unexpected alterReq: %+v", alterReq)
	}
	protoUser, err := decodeAddUserOperation(alterReq.Operation.Value)
	if err != nil {
		t.Fatalf("decodeAddUserOperation: %v", err)
	}
	if protoUser.Email != user.Email || protoUser.Account.Type != typeNameVLESSAccount {
		t.Fatalf("unexpected protoUser: %+v", protoUser)
	}
	acc, err := decodeVLESSAccount(protoUser.Account.Value)
	if err != nil {
		t.Fatalf("decodeVLESSAccount: %v", err)
	}
	if acc.ID != user.UUID || acc.Flow != user.Flow {
		t.Fatalf("unexpected VLESS account: %+v", acc)
	}

	// RemoveUser AlterInbound round-trip.
	rmBytes := encodeAlterInboundRemoveUser("direct-v4", "alice@example.com")
	rmAlter, err := decodeAlterInboundRequest(rmBytes)
	if err != nil {
		t.Fatalf("decodeAlterInboundRequest(remove): %v", err)
	}
	if rmAlter.Tag != "direct-v4" || rmAlter.Operation.Type != typeNameRemoveUserOperation {
		t.Fatalf("unexpected rmAlter: %+v", rmAlter)
	}
	rmEmail, err := decodeRemoveUserOperation(rmAlter.Operation.Value)
	if err != nil || rmEmail != "alice@example.com" {
		t.Fatalf("decodeRemoveUserOperation = %q, err=%v", rmEmail, err)
	}

	// QueryStats request + response round-trip + traffic parser.
	qsReqBytes := encodeQueryStatsRequest(xrayQueryStatsRequest{Pattern: userStatsPattern, Reset: true})
	qsReq, err := decodeQueryStatsRequest(qsReqBytes)
	if err != nil || qsReq.Pattern != "user>>>" || !qsReq.Reset {
		t.Fatalf("decodeQueryStatsRequest = %+v, err=%v", qsReq, err)
	}

	qsRespBytes := encodeQueryStatsResponse([]xrayStat{
		{Name: "user>>>bob@example.com>>>traffic>>>downlink", Value: 4096},
		{Name: "user>>>alice@example.com>>>traffic>>>uplink", Value: 1024},
		{Name: "user>>>alice@example.com>>>traffic>>>downlink", Value: 2048},
		{Name: "inbound>>>direct-v4>>>traffic>>>uplink", Value: 99999},
		{Name: "user>>>negative@example.com>>>traffic>>>uplink", Value: -5},
	})
	decodedStats, err := decodeQueryStatsResponse(qsRespBytes)
	if err != nil {
		t.Fatalf("decodeQueryStatsResponse: %v", err)
	}
	deltas := parseUserTrafficStats(decodedStats)
	if len(deltas) != 2 {
		t.Fatalf("expected 2 parsed user deltas, got %+v", deltas)
	}
	if deltas[0].Email != "alice@example.com" || deltas[0].UplinkBytes != 1024 || deltas[0].DownlinkBytes != 2048 {
		t.Fatalf("unexpected alice delta: %+v", deltas[0])
	}
	if deltas[1].Email != "bob@example.com" || deltas[1].UplinkBytes != 0 || deltas[1].DownlinkBytes != 4096 {
		t.Fatalf("unexpected bob delta: %+v", deltas[1])
	}
}

func TestXrayGRPCClientRealLocalServerRoundTrip(t *testing.T) {
	// Reject non-loopback targets fail-closed.
	for _, bad := range []string{"0.0.0.0:10085", "10.250.0.1:10085", "203.0.113.10:10085", "example.com:10085"} {
		if _, err := NewXrayGRPCClient(bad); !errors.Is(err, ErrInvalidLoopbackAddr) {
			t.Fatalf("expected ErrInvalidLoopbackAddr for %q, got %v", bad, err)
		}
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
				Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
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
				Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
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
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		_ = grpcSrv.Serve(ln)
	}()
	t.Cleanup(func() {
		grpcSrv.Stop()
		_ = ln.Close()
	})

	client, err := NewXrayGRPCClient(ln.Addr().String())
	if err != nil {
		t.Fatalf("NewXrayGRPCClient: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	user := proto.XrayUser{
		UUID:  "00000000-0000-4000-8000-000000000010",
		Email: "alice@example.com",
		Flow:  "xtls-rprx-vision",
	}
	if err := client.AddUser(ctx, "direct-v4", user); err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	if err := client.RemoveUser(ctx, "direct-v4", "alice@example.com"); err != nil {
		t.Fatalf("RemoveUser: %v", err)
	}
	deltas, err := client.QueryUserTraffic(ctx, true)
	if err != nil {
		t.Fatalf("QueryUserTraffic: %v", err)
	}
	if len(deltas) != 1 || deltas[0].Email != "alice@example.com" || deltas[0].UplinkBytes != 5000 || deltas[0].DownlinkBytes != 15000 {
		t.Fatalf("unexpected traffic deltas: %+v", deltas)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(alterCalls) != 2 {
		t.Fatalf("expected 2 AlterInbound calls, got %d", len(alterCalls))
	}
	if alterCalls[0].Tag != "direct-v4" || alterCalls[0].Operation.Type != typeNameAddUserOperation {
		t.Fatalf("unexpected first AlterInbound call: %+v", alterCalls[0])
	}
	if alterCalls[1].Tag != "direct-v4" || alterCalls[1].Operation.Type != typeNameRemoveUserOperation {
		t.Fatalf("unexpected second AlterInbound call: %+v", alterCalls[1])
	}
	if lastQueryStats.Pattern != "user>>>" || !lastQueryStats.Reset {
		t.Fatalf("unexpected QueryStats request: %+v", lastQueryStats)
	}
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
	if err != nil {
		t.Fatalf("NewUserSyncer: %v", err)
	}

	ctx := context.Background()
	u1 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com"}
	u2 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"}
	u2Rotated := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000009", Email: "bob@example.com"}

	// Protected transit/api inbounds and egress-* users MUST be rejected fail-closed with 0 RPCs.
	for _, protectedTag := range []string{"transit-v4", "transit-v6", "transit-extra", "api"} {
		_, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: protectedTag, Users: []proto.XrayUser{u1}}},
		})
		if !errors.Is(err, ErrProtectedInbound) {
			t.Fatalf("expected ErrProtectedInbound for tag %q, got %v", protectedTag, err)
		}
	}
	_, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag: "direct-v4",
			Users: []proto.XrayUser{{
				UUID:  "00000000-0000-4000-8000-000000000099",
				Email: "egress-0",
			}},
		}},
	})
	if !errors.Is(err, ErrProtectedInbound) {
		t.Fatalf("expected ErrProtectedInbound for egress-0 user, got %v", err)
	}
	if len(mock.added) != 0 || len(mock.removed) != 0 {
		t.Fatalf("expected 0 RPC calls on rejected requests")
	}

	// Invalid UUID or duplicate tag fails closed.
	if _, err := syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag:   "direct-v4",
			Users: []proto.XrayUser{{UUID: "not-a-uuid", Email: "bad@example.com"}},
		}},
	}); !errors.Is(err, ErrInvalidSyncRequest) {
		t.Fatalf("expected ErrInvalidSyncRequest for bad UUID, got %v", err)
	}

	// 1. Initial sync adds u1 and u2.
	resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u1, u2}}},
	})
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	if resp.Added != 2 || resp.Removed != 0 || resp.Unchanged != 0 || len(resp.Errors) != 0 {
		t.Fatalf("unexpected initial sync resp: %+v", resp)
	}

	// 2. Identical sync leaves both unchanged.
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u1, u2}}},
	})
	if err != nil {
		t.Fatalf("repeat sync: %v", err)
	}
	if resp.Added != 0 || resp.Removed != 0 || resp.Unchanged != 2 {
		t.Fatalf("unexpected repeat sync resp: %+v", resp)
	}

	// 3. Remove u1 and rotate u2 UUID -> 2 removals (u1 + old u2), 1 addition (new u2).
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated}}},
	})
	if err != nil {
		t.Fatalf("diff sync: %v", err)
	}
	if resp.Removed != 2 || resp.Added != 1 || resp.Unchanged != 0 {
		t.Fatalf("unexpected diff sync resp: %+v", resp)
	}

	// 4. Partial error leaves failed user untracked so next sync retries.
	mock.failAddEmail = "charlie@example.com"
	u3 := proto.XrayUser{UUID: "00000000-0000-4000-8000-000000000003", Email: "charlie@example.com"}
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated, u3}}},
	})
	if err != nil {
		t.Fatalf("partial fail sync: %v", err)
	}
	if resp.Unchanged != 1 || resp.Added != 0 || len(resp.Errors) != 1 {
		t.Fatalf("unexpected partial fail resp: %+v", resp)
	}
	mock.failAddEmail = ""
	resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{u2Rotated, u3}}},
	})
	if err != nil || resp.Added != 1 || resp.Unchanged != 1 || len(resp.Errors) != 0 {
		t.Fatalf("retry sync failed: resp=%+v err=%v", resp, err)
	}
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
		if err != nil {
			t.Fatalf("NewUserSyncer: %v", err)
		}

		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice, bob}}},
		})
		if err != nil || len(resp.Errors) != 0 || resp.Removed != 1 || resp.Added != 2 || resp.Unchanged != 0 {
			t.Fatalf("stale already-exists reconcile resp = (%+v, %v), want Removed=1 Added=2 Unchanged=0 Errors=0", resp, err)
		}
		// Xray live state MUST now hold alice's new UUID & Flow (old/revoked UUID replaced!).
		gotLive := stateful.live["direct-v4"][alice.Email]
		if gotLive.UUID != alice.UUID || gotLive.Flow != alice.Flow {
			t.Fatalf("live Xray still holds stale/revoked user %+v, want %+v", gotLive, alice)
		}
		if gotSnap := syncer.Snapshot()["direct-v4"][alice.Email]; gotSnap.UUID != alice.UUID || gotSnap.Flow != alice.Flow {
			t.Fatalf("syncer snapshot = %+v, want %+v", gotSnap, alice)
		}

		// Subsequent sync converges cleanly as Unchanged with 0 RPCs.
		beforeAdds, beforeRms := stateful.addCalls, stateful.rmCalls
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice, bob}}},
		})
		if err != nil || len(resp.Errors) != 0 || resp.Unchanged != 2 || resp.Added != 0 || resp.Removed != 0 {
			t.Fatalf("post-reconcile sync resp = (%+v, %v), want Unchanged=2", resp, err)
		}
		if stateful.addCalls != beforeAdds || stateful.rmCalls != beforeRms {
			t.Fatalf("expected 0 RPCs on steady-state sync")
		}

		// If reconcile RemoveUser fails, alice MUST NOT be marked converged in state.
		syncer.Invalidate()
		stateful.failRmEmail = alice.Email
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice}}},
		})
		if err != nil || len(resp.Errors) != 1 {
			t.Fatalf("expected reconcile-remove error, got (%+v, %v)", resp, err)
		}
		if _, tracked := syncer.Snapshot()["direct-v4"][alice.Email]; tracked {
			t.Fatalf("alice must not be marked converged when reconcile-remove fails")
		}

		// If reconcile retry AddUser fails, alice MUST NOT be marked converged in state.
		stateful.failRmEmail = ""
		stateful.failAddAfter = map[string]error{alice.Email: errors.New("retry add rejected")}
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{alice}}},
		})
		if err != nil || len(resp.Errors) != 1 {
			t.Fatalf("expected reconcile-add error, got (%+v, %v)", resp, err)
		}
		if _, tracked := syncer.Snapshot()["direct-v4"][alice.Email]; tracked {
			t.Fatalf("alice must not be marked converged when reconcile-add fails")
		}
	})

	t.Run("idempotent_not_found_and_handler_not_found_fail_closed", func(t *testing.T) {
		mock := &mockGRPCClient{
			rmErrByEmail: map[string]error{
				alice.Email: status.Error(codes.Unknown, "app/proxyman/inbound: User alice@example.com not found."),
			},
		}
		syncer, err := NewUserSyncer(mock)
		if err != nil {
			t.Fatalf("NewUserSyncer: %v", err)
		}
		syncer.ResetFromConfig(map[string][]proto.XrayUser{
			"direct-v4": {alice, bob},
		})

		// RemoveUser returning "user not found" converges cleanly with 0 errors and removes from state.
		// Rotate bob when RemoveUser returns "not found" still proceeds to AddUser cleanly.
		mock.rmErrByEmail[bob.Email] = status.Error(codes.NotFound, "user not found")
		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bobRotated}}},
		})
		if err != nil || len(resp.Errors) != 0 || resp.Added != 1 {
			t.Fatalf("RemoveUser not-found / rotate resp = (%+v, %v), want Added=1 Errors=0", resp, err)
		}
		snap := syncer.Snapshot()["direct-v4"]
		if _, hasAlice := snap[alice.Email]; hasAlice {
			t.Fatalf("expected alice removed from state after not-found")
		}
		if snap[bob.Email].UUID != bobRotated.UUID {
			t.Fatalf("expected rotated bob tracked, got %+v", snap[bob.Email])
		}

		// Handler/inbound not found MUST NOT be swallowed as converged!
		mock.rmErrByEmail[bob.Email] = status.Error(codes.NotFound, "handler not found: direct-v4")
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{}}},
		})
		if err != nil || len(resp.Errors) != 1 {
			t.Fatalf("handler not found must surface error, got (%+v, %v)", resp, err)
		}
		if _, stillTracked := syncer.Snapshot()["direct-v4"][bob.Email]; !stillTracked {
			t.Fatalf("bob should remain tracked when handler-not-found fails removal")
		}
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
		if err != nil {
			t.Fatalf("NewUserSyncer: %v", err)
		}
		syncer.ResetFromConfig(diskUsers)

		// Sync #1: revoke alice, live-add bob (disk still only has alice!).
		resp, err := syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		if err != nil || resp.Removed != 1 || resp.Added != 1 || len(resp.Errors) != 0 {
			t.Fatalf("sync #1 = (%+v, %v), want Removed=1 Added=1", resp, err)
		}

		// Transient inspector error must NOT clear lastInstanceID or drop tracked state.
		inspector.Set("", errors.New("temporary systemd dbus timeout"))
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		if err != nil || resp.Unchanged != 1 || resp.Added != 0 || resp.Removed != 0 {
			t.Fatalf("transient inspect err sync = (%+v, %v), want Unchanged=1", resp, err)
		}

		// External crash/restart: systemd assigns new InvocationID/PID -> Xray reloaded disk config ([alice]).
		inspector.Set("inv-2:2002:555", nil)
		beforeAdd := len(mock.added)
		beforeRm := len(mock.removed)
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		if err != nil || resp.Removed != 1 || resp.Added != 1 || len(resp.Errors) != 0 {
			t.Fatalf("post-external-restart sync = (%+v, %v), want Removed=1 (resurrected alice) Added=1 (bob)", resp, err)
		}
		if len(mock.removed) != beforeRm+1 || len(mock.added) != beforeAdd+1 {
			t.Fatalf("expected RemoveUser(alice) and AddUser(bob) after external restart, removed=%v added=%v", mock.removed, mock.added)
		}

		// Subsequent sync with same instance ID is a no-op (Unchanged=1).
		resp, err = syncer.Sync(ctx, proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{bob}}},
		})
		if err != nil || resp.Unchanged != 1 || resp.Added != 0 || resp.Removed != 0 {
			t.Fatalf("steady-state sync = (%+v, %v), want Unchanged=1", resp, err)
		}
	})
}

func TestTrafficDeltaTrackerMonotonicRestartAndTwoPhaseCommit(t *testing.T) {
	tracker := NewTrafficDeltaTracker()

	// 1. Initial cumulative snapshot; before Commit, repeated Prepare must return identical deltas.
	snap1 := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
		{Email: "alice@example.com", UplinkBytes: 1000, DownlinkBytes: 2000},
	})
	if len(snap1.Deltas) != 2 || snap1.Deltas[0].Email != "alice@example.com" || snap1.Deltas[0].UplinkBytes != 1000 || snap1.Deltas[1].DownlinkBytes != 400 {
		t.Fatalf("unexpected initial snap1: %+v", snap1.Deltas)
	}
	// Simulate failed HTTP write: do NOT commit snap1; next read has +500 bytes for alice.
	snap1Retry := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1500, DownlinkBytes: 2000},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
	})
	if len(snap1Retry.Deltas) != 2 || snap1Retry.Deltas[0].UplinkBytes != 1500 {
		t.Fatalf("uncommitted retry lost bytes: %+v", snap1Retry.Deltas)
	}
	tracker.Commit(snap1Retry)

	// 2. Identical cumulative values emit zero deltas.
	snapSame := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1500, DownlinkBytes: 2000},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 400},
	})
	if len(snapSame.Deltas) != 0 {
		t.Fatalf("expected 0 deltas for unchanged counters, got %+v", snapSame.Deltas)
	}
	tracker.Commit(snapSame)

	// 3. Monotonic increment emits exact delta.
	snapInc := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1800, DownlinkBytes: 2500},
		{Email: "bob@example.com", UplinkBytes: 200, DownlinkBytes: 900},
	})
	if len(snapInc.Deltas) != 2 ||
		snapInc.Deltas[0].UplinkBytes != 300 || snapInc.Deltas[0].DownlinkBytes != 500 ||
		snapInc.Deltas[1].UplinkBytes != 0 || snapInc.Deltas[1].DownlinkBytes != 500 {
		t.Fatalf("unexpected incremental deltas: %+v", snapInc.Deltas)
	}
	tracker.Commit(snapInc)

	// 4. Counter drop (cur < prev after Xray restart) treats cur as new epoch delta per direction.
	snapRestart := tracker.Prepare([]proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 120, DownlinkBytes: 340},
		{Email: "bob@example.com", UplinkBytes: 50, DownlinkBytes: 950}, // up reset (<200), down grew (>900)
	})
	if len(snapRestart.Deltas) != 2 ||
		snapRestart.Deltas[0].UplinkBytes != 120 || snapRestart.Deltas[0].DownlinkBytes != 340 ||
		snapRestart.Deltas[1].UplinkBytes != 50 || snapRestart.Deltas[1].DownlinkBytes != 50 {
		t.Fatalf("unexpected post-restart deltas: %+v", snapRestart.Deltas)
	}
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
	if len(afterReset.Deltas) != 1 || afterReset.Deltas[0].UplinkBytes != 500 || afterReset.Deltas[0].DownlinkBytes != 600 {
		t.Fatalf("stale commit clobbered reset baseline: %+v", afterReset.Deltas)
	}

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
