package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultGRPCTimeout = 5 * time.Second
	userStatsPattern   = "user>>>"
)

var (
	// ErrInvalidSyncRequest indicates malformed or forbidden live user sync input.
	ErrInvalidSyncRequest = errors.New("agent: invalid user sync request")

	// ErrProtectedInbound indicates an attempt to mutate a protected transit or API inbound.
	ErrProtectedInbound = errors.New("agent: cannot mutate protected inbound via live user sync")
)

// GRPCClient abstracts live Xray HandlerService and StatsService gRPC calls.
type GRPCClient interface {
	AddUser(ctx context.Context, tag string, user proto.XrayUser) error
	RemoveUser(ctx context.Context, tag, email string) error
	QueryUserTraffic(ctx context.Context, reset bool) ([]proto.UserTrafficDelta, error)
}

// XrayGRPCClient talks directly to a local loopback Xray gRPC API endpoint (default 127.0.0.1:10085).
type XrayGRPCClient struct {
	target  string
	timeout time.Duration
	conn    *grpc.ClientConn
}

// GRPCClientOption customizes XrayGRPCClient construction.
type GRPCClientOption func(*XrayGRPCClient)

// WithGRPCTimeout overrides the default per-RPC timeout when ctx has no deadline.
func WithGRPCTimeout(d time.Duration) GRPCClientOption {
	return func(c *XrayGRPCClient) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// NewXrayGRPCClient creates a loopback-only pure-Go gRPC client for Xray's HandlerService
// and StatsService. Plaintext non-loopback targets are strictly rejected fail-closed.
func NewXrayGRPCClient(target string, opts ...GRPCClientOption) (*XrayGRPCClient, error) {
	if strings.TrimSpace(target) == "" {
		target = DefaultXrayGRPCAddr
	}
	if err := ValidateLoopbackAddr(target); err != nil {
		return nil, err
	}

	c := &XrayGRPCClient{
		target:  target,
		timeout: defaultGRPCTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}

	conn, err := grpc.NewClient(
		"passthrough:///"+target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.ForceCodecV2(rawProtoCodec{}),
			grpc.MaxCallRecvMsgSize(int(proto.DefaultMaxBodyBytes)),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("agent: init xray gRPC client: %w", err)
	}
	c.conn = conn
	return c, nil
}

// Close closes the underlying gRPC client connection.
func (c *XrayGRPCClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// AddUser dynamically adds a VLESS user to the target Xray inbound via HandlerService/AlterInbound.
func (c *XrayGRPCClient) AddUser(ctx context.Context, tag string, user proto.XrayUser) error {
	if c == nil || c.conn == nil {
		return errors.New("agent: gRPC client is not initialized")
	}
	if err := validateInboundTag(tag); err != nil {
		return err
	}
	if err := validateXrayUser(user); err != nil {
		return err
	}
	rpcCtx, cancel := c.withDefaultTimeout(ctx)
	defer cancel()

	req := &rawMessage{data: encodeAlterInboundAddUser(tag, user)}
	resp := &rawMessage{}
	if err := c.conn.Invoke(rpcCtx, grpcMethodAlterInbound, req, resp); err != nil {
		return fmt.Errorf("agent: xray AddUser(%s): %w", SanitizeText(tag, 64), err)
	}
	return nil
}

// RemoveUser dynamically removes a user by email from the target Xray inbound via HandlerService/AlterInbound.
func (c *XrayGRPCClient) RemoveUser(ctx context.Context, tag, email string) error {
	if c == nil || c.conn == nil {
		return errors.New("agent: gRPC client is not initialized")
	}
	if err := validateInboundTag(tag); err != nil {
		return err
	}
	if err := validateEmail(email); err != nil {
		return err
	}
	rpcCtx, cancel := c.withDefaultTimeout(ctx)
	defer cancel()

	req := &rawMessage{data: encodeAlterInboundRemoveUser(tag, email)}
	resp := &rawMessage{}
	if err := c.conn.Invoke(rpcCtx, grpcMethodAlterInbound, req, resp); err != nil {
		return fmt.Errorf("agent: xray RemoveUser(%s): %w", SanitizeText(tag, 64), err)
	}
	return nil
}

// QueryUserTraffic queries Xray StatsService/QueryStats with pattern "user>>>" and optional counter reset,
// parsing "user>>><email>>>>traffic>>>uplink|downlink" into sorted UserTrafficDelta slices.
func (c *XrayGRPCClient) QueryUserTraffic(ctx context.Context, reset bool) ([]proto.UserTrafficDelta, error) {
	if c == nil || c.conn == nil {
		return nil, errors.New("agent: gRPC client is not initialized")
	}
	rpcCtx, cancel := c.withDefaultTimeout(ctx)
	defer cancel()

	req := &rawMessage{data: encodeQueryStatsRequest(xrayQueryStatsRequest{
		Pattern: userStatsPattern,
		Reset:   reset,
	})}
	resp := &rawMessage{}
	if err := c.conn.Invoke(rpcCtx, grpcMethodQueryStats, req, resp); err != nil {
		return nil, fmt.Errorf("agent: xray QueryStats: %w", err)
	}
	stats, err := decodeQueryStatsResponse(resp.data)
	if err != nil {
		return nil, fmt.Errorf("agent: decode QueryStats response: %w", err)
	}
	return parseUserTrafficStats(stats), nil
}

func (c *XrayGRPCClient) withDefaultTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

func parseUserTrafficStats(stats []xrayStat) []proto.UserTrafficDelta {
	if len(stats) == 0 {
		return []proto.UserTrafficDelta{}
	}
	byEmail := make(map[string]*proto.UserTrafficDelta)
	for _, st := range stats {
		if st.Value < 0 {
			continue
		}
		parts := strings.Split(st.Name, ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[1] == "" || parts[2] != "traffic" {
			continue
		}
		email := parts[1]
		direction := parts[3]
		if direction != "uplink" && direction != "downlink" {
			continue
		}
		delta, ok := byEmail[email]
		if !ok {
			delta = &proto.UserTrafficDelta{Email: email}
			byEmail[email] = delta
		}
		if direction == "uplink" {
			delta.UplinkBytes += st.Value
		} else {
			delta.DownlinkBytes += st.Value
		}
	}
	if len(byEmail) == 0 {
		return []proto.UserTrafficDelta{}
	}
	emails := make([]string, 0, len(byEmail))
	for email := range byEmail {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	out := make([]proto.UserTrafficDelta, 0, len(emails))
	for _, email := range emails {
		out = append(out, *byEmail[email])
	}
	return out
}

// UserSyncer tracks live Xray users per inbound tag and performs incremental AddUser/RemoveUser
// reconciliation without restarting Xray or touching protected transit inbounds.
type UserSyncer struct {
	client GRPCClient

	mu    sync.Mutex
	state map[string]map[string]proto.XrayUser
}

// NewUserSyncer constructs a UserSyncer backed by client.
func NewUserSyncer(client GRPCClient) (*UserSyncer, error) {
	if client == nil {
		return nil, errors.New("agent: gRPC client is required for UserSyncer")
	}
	return &UserSyncer{
		client: client,
		state:  make(map[string]map[string]proto.XrayUser),
	}, nil
}

// ResetFromConfig replaces the tracked per-inbound user baseline after a full Xray config apply or load.
func (s *UserSyncer) ResetFromConfig(inbounds map[string][]proto.XrayUser) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := make(map[string]map[string]proto.XrayUser, len(inbounds))
	for tag, users := range inbounds {
		if isProtectedInboundTag(tag) {
			continue
		}
		m := make(map[string]proto.XrayUser, len(users))
		for _, u := range users {
			if u.Email == "" || isProtectedUserEmail(u.Email) {
				continue
			}
			m[u.Email] = u
		}
		next[tag] = m
	}
	s.state = next
}

// Snapshot returns a deep copy of the currently tracked live users per inbound tag.
func (s *UserSyncer) Snapshot() map[string]map[string]proto.XrayUser {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make(map[string]map[string]proto.XrayUser, len(s.state))
	for tag, users := range s.state {
		out[tag] = maps.Clone(users)
	}
	return out
}

// Sync reconciles desired users per inbound tag against tracked state via gRPC AddUser/RemoveUser.
// Validation fails closed before any gRPC call is made. Protected transit inbounds (transit-v4,
// transit-v6, transit-*, api) and static egress-* transit users are strictly rejected.
func (s *UserSyncer) Sync(ctx context.Context, req proto.SyncUsersRequest) (proto.SyncUsersResponse, error) {
	if err := validateSyncRequest(req); err != nil {
		return proto.SyncUsersResponse{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var resp proto.SyncUsersResponse

	for _, inb := range req.Inbounds {
		cur, ok := s.state[inb.Tag]
		if !ok {
			cur = make(map[string]proto.XrayUser)
			s.state[inb.Tag] = cur
		}

		desired := make(map[string]proto.XrayUser, len(inb.Users))
		for _, u := range inb.Users {
			desired[u.Email] = u
		}

		// 1. Remove users no longer in desired set (sorted for deterministic behavior).
		toRemove := make([]string, 0)
		for email := range cur {
			if _, keep := desired[email]; !keep {
				toRemove = append(toRemove, email)
			}
		}
		sort.Strings(toRemove)
		for _, email := range toRemove {
			if err := s.client.RemoveUser(ctx, inb.Tag, email); err != nil {
				resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("remove %s from %s: %v", email, inb.Tag, err), 160))
				continue
			}
			delete(cur, email)
			resp.Removed++
		}

		// 2. Add new users or rotate changed users (UUID/Flow changed -> Remove + Add).
		desiredEmails := make([]string, 0, len(desired))
		for email := range desired {
			desiredEmails = append(desiredEmails, email)
		}
		sort.Strings(desiredEmails)

		for _, email := range desiredEmails {
			want := desired[email]
			if existing, exists := cur[email]; exists {
				if existing.UUID == want.UUID && existing.Flow == want.Flow {
					resp.Unchanged++
					continue
				}
				if err := s.client.RemoveUser(ctx, inb.Tag, email); err != nil {
					resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("rotate-remove %s on %s: %v", email, inb.Tag, err), 160))
					continue
				}
				delete(cur, email)
				resp.Removed++
				if err := s.client.AddUser(ctx, inb.Tag, want); err != nil {
					resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("rotate-add %s on %s: %v", email, inb.Tag, err), 160))
					continue
				}
				cur[email] = want
				resp.Added++
				continue
			}

			if err := s.client.AddUser(ctx, inb.Tag, want); err != nil {
				resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("add %s to %s: %v", email, inb.Tag, err), 160))
				continue
			}
			cur[email] = want
			resp.Added++
		}
	}

	return resp, nil
}

func isProtectedInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	return lower == "transit" ||
		lower == "transit-v4" ||
		lower == "transit-v6" ||
		strings.HasPrefix(lower, "transit-") ||
		lower == "api"
}

func isProtectedUserEmail(email string) bool {
	lower := strings.ToLower(strings.TrimSpace(email))
	return strings.HasPrefix(lower, "egress-")
}

func validateSyncRequest(req proto.SyncUsersRequest) error {
	seenTags := make(map[string]struct{}, len(req.Inbounds))
	for _, inb := range req.Inbounds {
		if err := validateInboundTag(inb.Tag); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidSyncRequest, err)
		}
		if isProtectedInboundTag(inb.Tag) {
			return fmt.Errorf("%w: inbound %q is protected", ErrProtectedInbound, SanitizeText(inb.Tag, 64))
		}
		if _, dup := seenTags[inb.Tag]; dup {
			return fmt.Errorf("%w: duplicate inbound tag %q", ErrInvalidSyncRequest, SanitizeText(inb.Tag, 64))
		}
		seenTags[inb.Tag] = struct{}{}

		seenEmails := make(map[string]struct{}, len(inb.Users))
		for _, u := range inb.Users {
			if err := validateXrayUser(u); err != nil {
				return fmt.Errorf("%w: inbound %q: %v", ErrInvalidSyncRequest, SanitizeText(inb.Tag, 64), err)
			}
			if isProtectedUserEmail(u.Email) {
				return fmt.Errorf("%w: static transit user %q cannot be modified via live sync", ErrProtectedInbound, SanitizeText(u.Email, 64))
			}
			if _, dup := seenEmails[u.Email]; dup {
				return fmt.Errorf("%w: duplicate user email %q in inbound %q", ErrInvalidSyncRequest, SanitizeText(u.Email, 64), SanitizeText(inb.Tag, 64))
			}
			seenEmails[u.Email] = struct{}{}
		}
	}
	return nil
}

func validateInboundTag(tag string) error {
	if tag == "" || strings.TrimSpace(tag) != tag || len(tag) > 128 || containsControl(tag) {
		return errors.New("invalid inbound tag")
	}
	return nil
}

func validateEmail(email string) error {
	if email == "" || strings.TrimSpace(email) != email || len(email) > 256 || containsControl(email) || strings.Contains(email, ">>>") {
		return errors.New("invalid user email")
	}
	return nil
}

func validateXrayUser(u proto.XrayUser) error {
	if err := validateEmail(u.Email); err != nil {
		return err
	}
	if !isValidUUID(u.UUID) {
		return errors.New("invalid user UUID")
	}
	if len(u.Flow) > 64 || containsControl(u.Flow) || strings.TrimSpace(u.Flow) != u.Flow {
		return errors.New("invalid user flow")
	}
	return nil
}

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
	}
	return true
}
