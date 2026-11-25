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
	mu           sync.Mutex
	added        []string
	removed      []string
	failAddEmail string
	traffic      []proto.UserTrafficDelta
	trafficErr   error
}

func (m *mockGRPCClient) AddUser(_ context.Context, tag string, user proto.XrayUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failAddEmail != "" && user.Email == m.failAddEmail {
		return errors.New("xray rejected add")
	}
	m.added = append(m.added, tag+":"+user.Email+":"+user.UUID)
	return nil
}

func (m *mockGRPCClient) RemoveUser(_ context.Context, tag, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.removed = append(m.removed, tag+":"+email)
	return nil
}

func (m *mockGRPCClient) QueryUserTraffic(_ context.Context, _ bool) ([]proto.UserTrafficDelta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.trafficErr != nil {
		return nil, m.trafficErr
	}
	return m.traffic, nil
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
