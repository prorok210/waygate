package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultGRPCTimeout         = 5 * time.Second
	defaultGRPCRetryAttempts   = 3
	defaultGRPCRetryBackoff    = 150 * time.Millisecond
	userStatsPattern           = "user>>>"
	onlineIPQueryConcurrency   = 16
	defaultOnlineIPWaveBudget  = 250 * time.Millisecond
	maxOnlineIPQueryTotalLimit = 60 * time.Second
	maxOnlineIPsPerUser        = 16
)

// OnlineIPQuerier is an optional capability interface implemented by XrayGRPCClient
// to query active client IPs via Xray StatsService (GetAllOnlineUsers / GetStatsOnlineIpList).
type OnlineIPQuerier interface {
	QueryUserOnlineIPs(ctx context.Context, fallbackEmails []string) ([]proto.UserOnlineIP, error)
}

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

// XrayGRPCClient talks directly to a local loopback Xray gRPC API endpoint (default 127.0.0.1:10085)
// over Go stdlib cleartext HTTP/2 (h2c).
type XrayGRPCClient struct {
	target        string
	timeout       time.Duration
	retryAttempts int
	retryBackoff  time.Duration
	conn          *h2cgrpc.Client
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

// WithGRPCRetry overrides the bounded retry policy for transient codes.Unavailable errors.
func WithGRPCRetry(attempts int, backoff time.Duration) GRPCClientOption {
	return func(c *XrayGRPCClient) {
		if attempts > 0 {
			c.retryAttempts = attempts
		}
		if backoff > 0 {
			c.retryBackoff = backoff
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
		target:        target,
		timeout:       defaultGRPCTimeout,
		retryAttempts: defaultGRPCRetryAttempts,
		retryBackoff:  defaultGRPCRetryBackoff,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}

	conn, err := h2cgrpc.NewClient(target, proto.MaxCoreConfigBodyBytes)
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

	req := encodeAlterInboundAddUser(tag, user)
	if _, err := c.invokeWithRetry(rpcCtx, grpcMethodAlterInbound, req); err != nil {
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

	req := encodeAlterInboundRemoveUser(tag, email)
	if _, err := c.invokeWithRetry(rpcCtx, grpcMethodAlterInbound, req); err != nil {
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

	req := encodeQueryStatsRequest(xrayQueryStatsRequest{
		Pattern: userStatsPattern,
		Reset:   reset,
	})
	respData, err := c.invokeWithRetry(rpcCtx, grpcMethodQueryStats, req)
	if err != nil {
		return nil, fmt.Errorf("agent: xray QueryStats: %w", err)
	}
	stats, err := decodeQueryStatsResponse(respData)
	if err != nil {
		return nil, fmt.Errorf("agent: decode QueryStats response: %w", err)
	}
	return parseUserTrafficStats(stats), nil
}

// QueryUserOnlineIPs queries Xray StatsService for currently connected client IPs per user email.
// It tries GetAllOnlineUsers first for minimal RPC fan-out and falls back to fallbackEmails on
// older Xray-core versions without GetAllOnlineUsers. Unsupported/not-found responses degrade cleanly.
func (c *XrayGRPCClient) QueryUserOnlineIPs(ctx context.Context, fallbackEmails []string) ([]proto.UserOnlineIP, error) {
	if c == nil || c.conn == nil {
		return nil, errors.New("agent: gRPC client is not initialized")
	}
	listCtx, cancelList := c.withDefaultTimeout(ctx)
	emails, ok, listErr := c.queryOnlineUserEmails(listCtx)
	cancelList()
	if !ok {
		emails = normalizeCandidateEmails(fallbackEmails)
		if len(emails) == 0 {
			return nil, listErr
		}
	}
	if len(emails) == 0 {
		return nil, nil
	}

	batchCtx, cancelBatch := c.withOnlineIPBatchTimeout(ctx, len(emails))
	defer cancelBatch()

	queryCtx, cancelQueries := context.WithCancel(batchCtx)
	defer cancelQueries()

	results := make([]onlineIPQueryResult, len(emails))
	var (
		unimplemented atomic.Bool
		wg            sync.WaitGroup
	)
	sem := make(chan struct{}, min(len(emails), onlineIPQueryConcurrency))
queryLoop:
	for i, email := range emails {
		select {
		case sem <- struct{}{}:
		case <-queryCtx.Done():
			break queryLoop
		}
		wg.Add(1)
		go func(idx int, targetEmail string) {
			defer wg.Done()
			defer func() { <-sem }()
			if queryCtx.Err() != nil {
				return
			}
			entries, supported, err := c.queryOneUserOnlineIPs(queryCtx, targetEmail)
			if !supported {
				unimplemented.Store(true)
				cancelQueries()
				return
			}
			results[idx] = onlineIPQueryResult{entries: entries, err: err}
		}(i, email)
	}
	wg.Wait()
	if unimplemented.Load() {
		return nil, nil
	}
	return collectOnlineIPQueryResults(results, batchCtx.Err())
}

type onlineIPQueryResult struct {
	entries []proto.UserOnlineIP
	err     error
}

func collectOnlineIPQueryResults(results []onlineIPQueryResult, batchErr error) ([]proto.UserOnlineIP, error) {
	out := make([]proto.UserOnlineIP, 0, len(results))
	var firstErr error
	for _, r := range results {
		if len(r.entries) > 0 {
			out = append(out, r.entries...)
		}
		if firstErr == nil && r.err != nil {
			firstErr = r.err
		}
	}
	if firstErr == nil {
		firstErr = batchErr
	}
	return out, firstErr
}

func (c *XrayGRPCClient) queryOnlineUserEmails(ctx context.Context) ([]string, bool, error) {
	respData, err := c.conn.Invoke(ctx, grpcMethodGetAllOnlineUsers, nil)
	if err != nil {
		if code, ok := grpcStatusCode(err); ok && code == h2cgrpc.CodeUnimplemented {
			return nil, false, nil
		}
		return nil, false, err
	}
	rawUsers, err := decodeGetAllOnlineUsersResponse(respData)
	if err != nil {
		return nil, false, err
	}
	parsed := make([]string, 0, len(rawUsers))
	for _, raw := range rawUsers {
		if email := parseOnlineUserStatEmail(raw); email != "" {
			parsed = append(parsed, email)
		}
	}
	return normalizeCandidateEmails(parsed), true, nil
}

func (c *XrayGRPCClient) queryOneUserOnlineIPs(ctx context.Context, email string) ([]proto.UserOnlineIP, bool, error) {
	callCtx, cancel := withBoundedTimeout(ctx, c.timeout)
	defer cancel()
	req := encodeGetStatsRequest(xrayGetStatsRequest{
		Name:  "user>>>" + email + ">>>online",
		Reset: false,
	})
	respData, err := c.conn.Invoke(callCtx, grpcMethodGetStatsOnlineIPList, req)
	if err != nil {
		if code, ok := grpcStatusCode(err); ok {
			if code == h2cgrpc.CodeUnimplemented {
				return nil, false, nil
			}
			if code == h2cgrpc.CodeNotFound {
				return nil, true, nil
			}
		}
		return nil, true, err
	}
	decoded, err := decodeGetStatsOnlineIPListResponse(respData)
	if err != nil {
		return nil, true, err
	}
	if len(decoded.IPs) == 0 {
		return nil, true, nil
	}
	return collectValidOnlineIPs(email, decoded.IPs, maxOnlineIPsPerUser), true, nil
}

func parseOnlineUserStatEmail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, ">>>")
	if len(parts) == 3 && parts[0] == "user" && parts[2] == "online" {
		return strings.TrimSpace(parts[1])
	}
	if strings.Contains(trimmed, ">>>") {
		return ""
	}
	return trimmed
}

func normalizeCandidateEmails(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, candidate := range raw {
		email := strings.TrimSpace(candidate)
		if email == "" || isProtectedUserEmail(email) || validateEmail(email) != nil {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	sort.Strings(out)
	return out
}

func sortAndBoundOnlineIPs(entries []proto.UserOnlineIP, limit int) []proto.UserOnlineIP {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].LastSeen != entries[j].LastSeen {
			return entries[i].LastSeen > entries[j].LastSeen
		}
		return entries[i].IP < entries[j].IP
	})
	if limit > 0 && len(entries) > limit {
		return entries[:limit]
	}
	return entries
}

func collectValidOnlineIPs(email string, ips map[string]int64, limit int) []proto.UserOnlineIP {
	if len(ips) == 0 {
		return nil
	}
	byIP := make(map[string]int64, len(ips))
	for rawIP, ts := range ips {
		addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if addr.IsLoopback() || addr.IsUnspecified() {
			continue
		}
		canon := addr.String()
		if ts < 0 {
			ts = 0
		}
		if prev, exists := byIP[canon]; !exists || ts > prev {
			byIP[canon] = ts
		}
	}
	if len(byIP) == 0 {
		return nil
	}
	out := make([]proto.UserOnlineIP, 0, len(byIP))
	for ip, ts := range byIP {
		out = append(out, proto.UserOnlineIP{
			Email:    email,
			IP:       ip,
			LastSeen: ts,
		})
	}
	return sortAndBoundOnlineIPs(out, limit)
}

func (c *XrayGRPCClient) invokeWithRetry(ctx context.Context, method string, req []byte) ([]byte, error) {
	attempts := c.retryAttempts
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		respData, err := c.conn.Invoke(ctx, method, req)
		if err == nil {
			return respData, nil
		}
		lastErr = err
		if !isGRPCUnavailableErr(err) || attempt+1 >= attempts {
			return nil, err
		}
		timer := time.NewTimer(c.retryBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, lastErr
		case <-timer.C:
		}
	}
	return nil, lastErr
}

func isGRPCUnavailableErr(err error) bool {
	code, ok := grpcStatusCode(err)
	return ok && code == h2cgrpc.CodeUnavailable
}

func (c *XrayGRPCClient) withDefaultTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

func (c *XrayGRPCClient) withOnlineIPBatchTimeout(ctx context.Context, count int) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	waves := max((count+onlineIPQueryConcurrency-1)/onlineIPQueryConcurrency, 1)
	budget := min(max(c.timeout, time.Duration(waves)*defaultOnlineIPWaveBudget), maxOnlineIPQueryTotalLimit)
	return context.WithTimeout(ctx, budget)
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

type trafficCounter struct {
	uplink   int64
	downlink int64
}

// TrafficDeltaSnapshot carries incremental deltas computed from a cumulative
// QueryStats(reset=false) read together with the baseline to commit once delivered.
type TrafficDeltaSnapshot struct {
	Deltas   []proto.UserTrafficDelta
	nextPrev map[string]trafficCounter
	epoch    uint64
}

// TrafficDeltaTracker tracks monotonic cumulative per-email traffic counters from
// non-destructive Xray QueryStats(reset=false) queries. Counter decreases (for
// example after an Xray restart) are treated as a new counter epoch (delta = cur),
// and baselines only advance when Commit is called after successful delivery.
type TrafficDeltaTracker struct {
	mu    sync.Mutex
	prev  map[string]trafficCounter
	epoch uint64
}

// NewTrafficDeltaTracker constructs a TrafficDeltaTracker with an empty baseline.
func NewTrafficDeltaTracker() *TrafficDeltaTracker {
	return &TrafficDeltaTracker{
		prev: make(map[string]trafficCounter),
	}
}

// Reset clears stored counter baselines and advances the tracker epoch so any
// in-flight pre-restart snapshot cannot clobber post-restart baselines.
func (t *TrafficDeltaTracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.epoch++
	t.prev = make(map[string]trafficCounter)
}

// Prepare computes sorted incremental per-email deltas from cumulative totals
// without mutating stored baselines. Call Commit after delivery succeeds.
func (t *TrafficDeltaTracker) Prepare(totals []proto.UserTrafficDelta) TrafficDeltaSnapshot {
	curByEmail := make(map[string]trafficCounter, len(totals))
	for _, item := range totals {
		if item.Email == "" {
			continue
		}
		up := item.UplinkBytes
		if up < 0 {
			up = 0
		}
		down := item.DownlinkBytes
		if down < 0 {
			down = 0
		}
		cur := curByEmail[item.Email]
		cur.uplink = saturatingAddInt64(cur.uplink, up)
		cur.downlink = saturatingAddInt64(cur.downlink, down)
		curByEmail[item.Email] = cur
	}

	emails := make([]string, 0, len(curByEmail))
	for email := range curByEmail {
		emails = append(emails, email)
	}
	sort.Strings(emails)

	t.mu.Lock()
	epoch := t.epoch
	deltas := make([]proto.UserTrafficDelta, 0, len(emails))
	for _, email := range emails {
		cur := curByEmail[email]
		prev := t.prev[email]

		var dUp, dDown int64
		if cur.uplink >= prev.uplink {
			dUp = cur.uplink - prev.uplink
		} else {
			dUp = cur.uplink
		}
		if cur.downlink >= prev.downlink {
			dDown = cur.downlink - prev.downlink
		} else {
			dDown = cur.downlink
		}
		if dUp > 0 || dDown > 0 {
			deltas = append(deltas, proto.UserTrafficDelta{
				Email:         email,
				UplinkBytes:   dUp,
				DownlinkBytes: dDown,
			})
		}
	}
	t.mu.Unlock()

	return TrafficDeltaSnapshot{
		Deltas:   deltas,
		nextPrev: curByEmail,
		epoch:    epoch,
	}
}

// Commit advances stored baselines to snap's totals if no Reset occurred since Prepare.
func (t *TrafficDeltaTracker) Commit(snap TrafficDeltaSnapshot) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.epoch != snap.epoch {
		return
	}
	if snap.nextPrev == nil {
		t.prev = make(map[string]trafficCounter)
		return
	}
	t.prev = maps.Clone(snap.nextPrev)
}

func saturatingAddInt64(a, b int64) int64 {
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// UserSyncerOption configures optional UserSyncer behaviors.
type UserSyncerOption func(*UserSyncer)

// WithInstanceInspector wires an XrayInstanceInspector and optional disk-config
// user loader so UserSyncer detects external Xray restarts/crashes and resets
// its cached live-user state before computing diffs.
func WithInstanceInspector(inspector XrayInstanceInspector, reloadUsers func() map[string][]proto.XrayUser) UserSyncerOption {
	return func(s *UserSyncer) {
		s.inspector = inspector
		s.reloadUsers = reloadUsers
	}
}

// UserSyncer tracks live Xray users per inbound tag and performs incremental AddUser/RemoveUser
// reconciliation without restarting Xray or touching protected transit inbounds.
type UserSyncer struct {
	client GRPCClient

	mu             sync.Mutex
	inspector      XrayInstanceInspector
	reloadUsers    func() map[string][]proto.XrayUser
	lastInstanceID string
	hasBaseline    bool
	state          map[string]map[string]proto.XrayUser
}

// NewUserSyncer constructs a UserSyncer backed by client.
func NewUserSyncer(client GRPCClient, opts ...UserSyncerOption) (*UserSyncer, error) {
	if client == nil {
		return nil, errors.New("agent: gRPC client is required for UserSyncer")
	}
	s := &UserSyncer{
		client: client,
		state:  make(map[string]map[string]proto.XrayUser),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

// SetInstanceInspector registers an XrayInstanceInspector and disk-config user
// reloader if none is currently configured.
func (s *UserSyncer) SetInstanceInspector(inspector XrayInstanceInspector, reloadUsers func() map[string][]proto.XrayUser) {
	if inspector == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inspector == nil {
		s.inspector = inspector
		s.reloadUsers = reloadUsers
	}
}

// ResetFromConfig replaces the tracked per-inbound user baseline after a full Xray config apply or load.
func (s *UserSyncer) ResetFromConfig(inbounds map[string][]proto.XrayUser) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setStateLocked(inbounds)
	s.hasBaseline = true
	s.lastInstanceID = ""
}

// Invalidate clears the cached live-user baseline and instance epoch so the next
// Sync forces reconciliation against Xray.
func (s *UserSyncer) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = make(map[string]map[string]proto.XrayUser)
	s.hasBaseline = false
	s.lastInstanceID = ""
}

// UsersHash returns the canonical SHA-256 hex digest of the tracked active user set,
// or an empty string when no converged baseline is currently known.
func (s *UserSyncer) UsersHash(ctx context.Context) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconcileInstanceLocked(ctx)
	if !s.hasBaseline {
		return ""
	}
	inbounds := make([]proto.InboundUsers, 0, len(s.state))
	for tag, users := range s.state {
		if len(users) == 0 {
			continue
		}
		list := make([]proto.XrayUser, 0, len(users))
		for _, u := range users {
			list = append(list, u)
		}
		inbounds = append(inbounds, proto.InboundUsers{Tag: tag, Users: list})
	}
	return proto.ComputeUsersHash(inbounds)
}

func (s *UserSyncer) setStateLocked(inbounds map[string][]proto.XrayUser) {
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

func (s *UserSyncer) reconcileInstanceLocked(ctx context.Context) {
	if s.inspector == nil {
		return
	}
	curID, err := s.inspector.InstanceID(ctx)
	if err != nil || curID == "" {
		return
	}
	if s.lastInstanceID == "" {
		s.lastInstanceID = curID
		return
	}
	if curID != s.lastInstanceID {
		if s.reloadUsers != nil {
			s.setStateLocked(s.reloadUsers())
			s.hasBaseline = true
		} else {
			s.state = make(map[string]map[string]proto.XrayUser)
			s.hasBaseline = false
		}
		s.lastInstanceID = curID
	}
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
// Validation fails closed before any gRPC call is made. Protected transit inbounds (transit*, api)
// and static egress-*/transit-*/chain-* transit users are strictly rejected.
// Idempotent Xray responses ("already exists" on AddUser, user "not found" on RemoveUser)
// are treated as converged rather than hard errors.
func (s *UserSyncer) Sync(ctx context.Context, req proto.SyncUsersRequest) (proto.SyncUsersResponse, error) {
	if err := validateSyncRequest(req); err != nil {
		return proto.SyncUsersResponse{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.reconcileInstanceLocked(ctx)

	var resp proto.SyncUsersResponse
	for _, inb := range req.Inbounds {
		s.syncInboundLocked(ctx, inb, &resp)
	}
	if len(resp.Errors) == 0 {
		s.hasBaseline = true
	}
	return resp, nil
}

func (s *UserSyncer) syncInboundLocked(ctx context.Context, inb proto.InboundUsers, resp *proto.SyncUsersResponse) {
	cur, ok := s.state[inb.Tag]
	if !ok {
		cur = make(map[string]proto.XrayUser)
		s.state[inb.Tag] = cur
	}

	desired := make(map[string]proto.XrayUser, len(inb.Users))
	for _, u := range inb.Users {
		desired[u.Email] = u
	}

	s.removeStaleUsersLocked(ctx, inb.Tag, cur, desired, resp)
	s.reconcileDesiredUsersLocked(ctx, inb.Tag, cur, desired, resp)
}

func (s *UserSyncer) removeStaleUsersLocked(ctx context.Context, tag string, cur, desired map[string]proto.XrayUser, resp *proto.SyncUsersResponse) {
	toRemove := make([]string, 0)
	for email := range cur {
		if _, keep := desired[email]; !keep {
			toRemove = append(toRemove, email)
		}
	}
	sort.Strings(toRemove)

	for _, email := range toRemove {
		if err := s.client.RemoveUser(ctx, tag, email); err != nil {
			if isUserNotFoundErr(err) {
				delete(cur, email)
				continue
			}
			resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("remove %s from %s: %v", email, tag, err), 160))
			continue
		}
		delete(cur, email)
		resp.Removed++
	}
}

func (s *UserSyncer) reconcileDesiredUsersLocked(ctx context.Context, tag string, cur, desired map[string]proto.XrayUser, resp *proto.SyncUsersResponse) {
	desiredEmails := make([]string, 0, len(desired))
	for email := range desired {
		desiredEmails = append(desiredEmails, email)
	}
	sort.Strings(desiredEmails)

	for _, email := range desiredEmails {
		want := desired[email]
		if existing, exists := cur[email]; exists {
			s.reconcileExistingUserLocked(ctx, tag, email, existing, want, cur, resp)
			continue
		}
		s.addMissingUserLocked(ctx, tag, email, want, cur, resp)
	}
}

func (s *UserSyncer) reconcileExistingUserLocked(
	ctx context.Context,
	tag, email string,
	existing, want proto.XrayUser,
	cur map[string]proto.XrayUser,
	resp *proto.SyncUsersResponse,
) {
	if existing.UUID == want.UUID && existing.Flow == want.Flow {
		resp.Unchanged++
		return
	}
	rmErr := s.client.RemoveUser(ctx, tag, email)
	if rmErr != nil && !isUserNotFoundErr(rmErr) {
		resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("rotate-remove %s on %s: %v", email, tag, rmErr), 160))
		return
	}
	delete(cur, email)
	if rmErr == nil {
		resp.Removed++
	}
	if addErr := s.client.AddUser(ctx, tag, want); addErr != nil {
		resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("rotate-add %s on %s: %v", email, tag, addErr), 160))
		return
	}
	cur[email] = want
	resp.Added++
}

func (s *UserSyncer) addMissingUserLocked(
	ctx context.Context,
	tag, email string,
	want proto.XrayUser,
	cur map[string]proto.XrayUser,
	resp *proto.SyncUsersResponse,
) {
	err := s.client.AddUser(ctx, tag, want)
	if err == nil {
		cur[email] = want
		resp.Added++
		return
	}
	if !isUserAlreadyExistsErr(err) {
		resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("add %s to %s: %v", email, tag, err), 160))
		return
	}
	// Xray keys users by email alone; an untracked existing user may hold a
	// stale/revoked UUID or Flow. Remove and re-add to guarantee exact convergence.
	rmErr := s.client.RemoveUser(ctx, tag, email)
	if rmErr != nil && !isUserNotFoundErr(rmErr) {
		resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("reconcile-remove %s on %s: %v", email, tag, rmErr), 160))
		return
	}
	if retryErr := s.client.AddUser(ctx, tag, want); retryErr != nil {
		resp.Errors = append(resp.Errors, SanitizeText(fmt.Sprintf("reconcile-add %s on %s: %v", email, tag, retryErr), 160))
		return
	}
	cur[email] = want
	if rmErr == nil {
		resp.Removed++
	}
	resp.Added++
}

func grpcStatusCode(err error) (h2cgrpc.Code, bool) {
	return h2cgrpc.StatusCode(err)
}

func isUserAlreadyExistsErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "handler") && strings.Contains(msg, "already exists") {
		return false
	}
	if code, ok := grpcStatusCode(err); ok && code == h2cgrpc.CodeAlreadyExists {
		return true
	}
	return strings.Contains(msg, "already exists")
}

func isUserNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "handler not found") || strings.Contains(msg, "inbound not found") {
		return false
	}
	if code, ok := grpcStatusCode(err); ok && code == h2cgrpc.CodeNotFound {
		return true
	}
	return strings.Contains(msg, "not found")
}

func isProtectedInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	return strings.HasPrefix(lower, "transit") || lower == "api"
}

func isProtectedUserEmail(email string) bool {
	lower := strings.ToLower(strings.TrimSpace(email))
	return strings.HasPrefix(lower, "egress-") ||
		strings.HasPrefix(lower, "transit-") ||
		strings.HasPrefix(lower, "chain-")
}

func validateSyncRequest(req proto.SyncUsersRequest) error {
	seenTags := make(map[string]struct{}, len(req.Inbounds))
	for _, inb := range req.Inbounds {
		if err := validateInboundTag(inb.Tag); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidSyncRequest, err)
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
				return fmt.Errorf("%w: inbound %q: %w", ErrInvalidSyncRequest, SanitizeText(inb.Tag, 64), err)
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

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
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
			if !isHexDigit(c) {
				return false
			}
		}
	}
	return true
}
