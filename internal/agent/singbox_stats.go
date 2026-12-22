package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	grpcMethodV2RayQueryStats             = "/v2ray.core.app.stats.command.StatsService/QueryStats"
	grpcMethodExperimentalV2RayQueryStats = "/experimental.v2rayapi.StatsService/QueryStats"

	defaultSingboxClashAPITimeout = 3 * time.Second
	maxClashTrackedConns          = 16384
	maxClashTrackedUsers          = 4096
)

// ClashConnectionSample describes one active client connection reported by clash_api /connections.
type ClashConnectionSample struct {
	ID       string
	Email    string
	SourceIP string
	LastSeen int64
	Upload   int64
	Download int64
}

// SingboxClashConnectionsClient is an optional SingboxStatsClient interface returning
// parsed active connections for both online IP tracking and per-user traffic accounting.
type SingboxClashConnectionsClient interface {
	QueryClashConnections(ctx context.Context, clashAddr, clashSecret string) ([]ClashConnectionSample, error)
}

// SingboxBuildTags describes compile-time API tags inspected from `sing-box version`.
type SingboxBuildTags struct {
	Known       bool
	HasV2RayAPI bool
	HasClashAPI bool
}

// SingboxBuildTagInspector is an optional SingboxRunner interface exposing compile-time build tags.
type SingboxBuildTagInspector interface {
	BuildTags(ctx context.Context) (SingboxBuildTags, error)
}

// SingboxVersionTagsInspector is an optional SingboxRunner interface returning both
// version and compile-time build tags from a single `sing-box version` inspection.
type SingboxVersionTagsInspector interface {
	VersionAndBuildTags(ctx context.Context) (string, SingboxBuildTags, error)
}

// SingboxStatsClient queries sing-box local loopback v2ray_api and clash_api endpoints.
type SingboxStatsClient interface {
	QueryUserTraffic(ctx context.Context, v2rayAddr string) ([]proto.UserTrafficDelta, error)
	QueryUserOnlineIPs(ctx context.Context, clashAddr, clashSecret string) ([]proto.UserOnlineIP, error)
}

type singboxAPIConfig struct {
	v2rayListen     string
	v2rayStatsOn    bool
	clashController string
	clashSecret     string
}

const (
	singboxTagV2RayAPI = "with_v2ray_api"
	singboxTagClashAPI = "with_clash_api"
)

func parseSingboxBuildTagsOutput(out string) SingboxBuildTags {
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		if len(line) < 5 || !strings.EqualFold(line[:5], "tags:") {
			continue
		}
		tags := SingboxBuildTags{Known: true}
		parts := strings.Split(strings.TrimSpace(line[5:]), ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		tags.HasV2RayAPI = slices.Contains(parts, singboxTagV2RayAPI)
		tags.HasClashAPI = slices.Contains(parts, singboxTagClashAPI)
		return tags
	}
	return SingboxBuildTags{}
}

func parseSingboxConfigMetadataAndAPIs(raw []byte) ([]string, singboxAPIConfig, error) {
	var parsed struct {
		Inbounds []struct {
			Tag string `json:"tag"`
		} `json:"inbounds"`
		Experimental *struct {
			V2RayAPI *struct {
				Listen string `json:"listen"`
				Stats  *struct {
					Enabled bool `json:"enabled"`
				} `json:"stats"`
			} `json:"v2ray_api"`
			ClashAPI *struct {
				ExternalController string `json:"external_controller"`
				Secret             string `json:"secret"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, singboxAPIConfig{}, fmt.Errorf("%w: %w", ErrInvalidSingboxConfig, err)
	}
	seen := make(map[string]struct{}, len(parsed.Inbounds))
	inbounds := make([]string, 0, len(parsed.Inbounds))
	for _, inb := range parsed.Inbounds {
		tag := strings.TrimSpace(inb.Tag)
		if tag == "" {
			continue
		}
		if _, dup := seen[tag]; !dup {
			seen[tag] = struct{}{}
			inbounds = append(inbounds, tag)
		}
	}

	var apiCfg singboxAPIConfig
	if exp := parsed.Experimental; exp != nil {
		if exp.V2RayAPI != nil {
			apiCfg.v2rayListen = strings.TrimSpace(exp.V2RayAPI.Listen)
			apiCfg.v2rayStatsOn = exp.V2RayAPI.Stats != nil && exp.V2RayAPI.Stats.Enabled
		}
		if exp.ClashAPI != nil {
			apiCfg.clashController = strings.TrimSpace(exp.ClashAPI.ExternalController)
			apiCfg.clashSecret = exp.ClashAPI.Secret
		}
	}
	return inbounds, apiCfg, nil
}

type defaultSingboxStatsClient struct {
	mu         sync.Mutex
	grpcAddr   string
	grpcConn   *grpc.ClientConn
	httpClient *http.Client
	clock      func() time.Time
}

func newDefaultSingboxStatsClient() *defaultSingboxStatsClient {
	return &defaultSingboxStatsClient{
		httpClient: &http.Client{
			Timeout: defaultSingboxClashAPITimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		clock: time.Now,
	}
}

func (c *defaultSingboxStatsClient) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	conn := c.grpcConn
	c.grpcConn = nil
	c.grpcAddr = ""
	c.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

func (c *defaultSingboxStatsClient) ensureGRPCConn(addr string) (*grpc.ClientConn, error) {
	if err := ValidateLoopbackAddr(addr); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.grpcConn != nil && c.grpcAddr == addr {
		return c.grpcConn, nil
	}
	if c.grpcConn != nil {
		_ = c.grpcConn.Close()
		c.grpcConn = nil
		c.grpcAddr = ""
	}
	conn, err := grpc.NewClient(
		"passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.ForceCodecV2(rawProtoCodec{}),
			grpc.MaxCallRecvMsgSize(int(proto.DefaultMaxBodyBytes)),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("agent: init singbox v2ray_api gRPC client: %w", err)
	}
	c.grpcConn = conn
	c.grpcAddr = addr
	return conn, nil
}

func (c *defaultSingboxStatsClient) QueryUserTraffic(ctx context.Context, v2rayAddr string) ([]proto.UserTrafficDelta, error) {
	conn, err := c.ensureGRPCConn(v2rayAddr)
	if err != nil {
		return nil, err
	}
	rpcCtx, cancel := withBoundedTimeout(ctx, defaultGRPCTimeout)
	defer cancel()

	req := &rawMessage{data: encodeQueryStatsRequest(xrayQueryStatsRequest{
		Pattern: userStatsPattern,
		Reset:   false,
	})}
	resp := &rawMessage{}
	if err := invokeGRPCWithRetry(rpcCtx, conn, grpcMethodV2RayQueryStats, req, resp); err != nil {
		if code, ok := grpcStatusCode(err); ok && code == codes.Unimplemented {
			resp.data = nil
			err = invokeGRPCWithRetry(rpcCtx, conn, grpcMethodExperimentalV2RayQueryStats, req, resp)
		}
		if err != nil {
			return nil, fmt.Errorf("agent: singbox QueryStats: %w", err)
		}
	}
	stats, err := decodeQueryStatsResponse(resp.data)
	if err != nil {
		return nil, fmt.Errorf("agent: decode singbox QueryStats response: %w", err)
	}
	return filterAllowedSingboxTrafficStats(parseUserTrafficStats(stats)), nil
}

func filterAllowedSingboxTrafficStats(items []proto.UserTrafficDelta) []proto.UserTrafficDelta {
	if len(items) == 0 {
		return []proto.UserTrafficDelta{}
	}
	out := make([]proto.UserTrafficDelta, 0, len(items))
	for _, item := range items {
		email := strings.TrimSpace(item.Email)
		if email == "" || isProtectedUserEmail(email) || validateEmail(email) != nil {
			continue
		}
		item.Email = email
		out = append(out, item)
	}
	return out
}

func invokeGRPCWithRetry(ctx context.Context, conn *grpc.ClientConn, method string, req, resp *rawMessage) error {
	var lastErr error
	for attempt := 0; attempt < defaultGRPCRetryAttempts; attempt++ {
		resp.data = nil
		err := conn.Invoke(ctx, method, req, resp)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isGRPCUnavailableErr(err) || attempt+1 >= defaultGRPCRetryAttempts {
			return err
		}
		timer := time.NewTimer(defaultGRPCRetryBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return lastErr
		case <-timer.C:
		}
	}
	return lastErr
}

type clashConnectionsPayload struct {
	Connections []clashConnectionItem `json:"connections"`
}

type clashConnectionItem struct {
	ID       string `json:"id"`
	Start    string `json:"start"`
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
	Metadata struct {
		SourceIP string `json:"sourceIP"`
		AuthUser string `json:"authUser"`
		User     string `json:"user"`
	} `json:"metadata"`
}

func (c *defaultSingboxStatsClient) QueryUserOnlineIPs(ctx context.Context, clashAddr, clashSecret string) ([]proto.UserOnlineIP, error) {
	samples, err := c.QueryClashConnections(ctx, clashAddr, clashSecret)
	if err != nil {
		return nil, err
	}
	return aggregateClashOnlineIPsFromSamples(samples), nil
}

func (c *defaultSingboxStatsClient) QueryClashConnections(ctx context.Context, clashAddr, clashSecret string) ([]ClashConnectionSample, error) {
	if err := ValidateLoopbackAddr(clashAddr); err != nil {
		return nil, err
	}
	reqCtx, cancel := withBoundedTimeout(ctx, defaultSingboxClashAPITimeout)
	defer cancel()

	endpoint := fmt.Sprintf("http://%s/connections", clashAddr)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("agent: build clash_api request: %w", err)
	}
	if clashSecret != "" {
		req.Header.Set("Authorization", "Bearer "+clashSecret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("agent: query clash_api /connections: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("agent: clash_api /connections returned status %d", resp.StatusCode)
	}

	lr := &io.LimitedReader{R: resp.Body, N: proto.DefaultMaxBodyBytes + 1}
	body, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("agent: read clash_api /connections body: %w", err)
	}
	if int64(len(body)) > proto.DefaultMaxBodyBytes {
		return nil, errors.New("agent: clash_api /connections response exceeds size limit")
	}

	var payload clashConnectionsPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("agent: decode clash_api /connections response: %w", err)
	}
	return parseClashConnectionSamples(payload.Connections, c.clock().UTC().Unix()), nil
}

func parseClashConnectionSamples(conns []clashConnectionItem, fallbackTS int64) []ClashConnectionSample {
	if len(conns) == 0 {
		return nil
	}
	out := make([]ClashConnectionSample, 0, len(conns))
	for _, conn := range conns {
		email := strings.TrimSpace(conn.Metadata.AuthUser)
		if email == "" {
			email = strings.TrimSpace(conn.Metadata.User)
		}
		if email == "" || isProtectedUserEmail(email) || validateEmail(email) != nil {
			continue
		}
		lastSeen := parseClashConnectionLastSeen(conn.Start, fallbackTS)
		up := max(conn.Upload, 0)
		down := max(conn.Download, 0)
		var sourceIP string
		if addr, err := netip.ParseAddr(strings.TrimSpace(conn.Metadata.SourceIP)); err == nil {
			addr = addr.Unmap()
			if addr.IsValid() && !addr.IsLoopback() && !addr.IsUnspecified() {
				sourceIP = addr.String()
			}
		}
		out = append(out, ClashConnectionSample{
			ID:       strings.TrimSpace(conn.ID),
			Email:    email,
			SourceIP: sourceIP,
			LastSeen: lastSeen,
			Upload:   up,
			Download: down,
		})
	}
	return out
}

func parseClashConnectionLastSeen(rawStart string, fallbackTS int64) int64 {
	lastSeen := fallbackTS
	if start := strings.TrimSpace(rawStart); start != "" {
		if parsed, perr := time.Parse(time.RFC3339Nano, start); perr == nil {
			lastSeen = parsed.UTC().Unix()
		}
	}
	if lastSeen < 0 {
		return 0
	}
	return lastSeen
}

func aggregateClashOnlineIPsFromSamples(samples []ClashConnectionSample) []proto.UserOnlineIP {
	if len(samples) == 0 {
		return nil
	}
	byEmail := make(map[string]proto.UserOnlineIP)
	for _, s := range samples {
		if s.SourceIP == "" {
			continue
		}
		prev, exists := byEmail[s.Email]
		if !exists || s.LastSeen > prev.LastSeen || (s.LastSeen == prev.LastSeen && s.SourceIP < prev.IP) {
			byEmail[s.Email] = proto.UserOnlineIP{
				Email:    s.Email,
				IP:       s.SourceIP,
				LastSeen: s.LastSeen,
			}
		}
	}
	if len(byEmail) == 0 {
		return nil
	}
	emails := make([]string, 0, len(byEmail))
	for email := range byEmail {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	if len(emails) > maxOnlineIPQueryUsers {
		emails = emails[:maxOnlineIPQueryUsers]
	}
	out := make([]proto.UserOnlineIP, 0, len(emails))
	for _, email := range emails {
		out = append(out, byEmail[email])
	}
	return out
}

type clashConnBaseline struct {
	email    string
	upload   int64
	download int64
	lastSeen int64
}

type clashUserEpochTotal struct {
	uplink          int64
	downlink        int64
	lastSeen        int64
	lastObservedSeq uint64
}

type clashTrafficDeltaSnapshot struct {
	deltas    []proto.UserTrafficDelta
	nextConns map[string]clashConnBaseline
	epoch     uint64
}

// clashConnectionTrafficTracker tracks monotonic per-connection upload/download counters
// from clash_api /connections with bounded state, deterministic eviction, and restart handling.
type clashConnectionTrafficTracker struct {
	mu           sync.Mutex
	conns        map[string]clashConnBaseline
	userTotals   map[string]clashUserEpochTotal
	lastInstance string
	epoch        uint64
	observeSeq   uint64
	maxConns     int
	maxUsers     int
}

func newClashConnectionTrafficTracker() *clashConnectionTrafficTracker {
	return &clashConnectionTrafficTracker{
		conns:      make(map[string]clashConnBaseline),
		userTotals: make(map[string]clashUserEpochTotal),
		maxConns:   maxClashTrackedConns,
		maxUsers:   maxClashTrackedUsers,
	}
}

func (t *clashConnectionTrafficTracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.epoch++
	t.observeSeq = 0
	t.conns = make(map[string]clashConnBaseline)
	t.userTotals = make(map[string]clashUserEpochTotal)
	t.lastInstance = ""
}

func (t *clashConnectionTrafficTracker) SyncInstance(instanceID string) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastInstance != "" && id != t.lastInstance {
		t.epoch++
		t.observeSeq = 0
		t.conns = make(map[string]clashConnBaseline)
		t.userTotals = make(map[string]clashUserEpochTotal)
	}
	t.lastInstance = id
}

func (t *clashConnectionTrafficTracker) computeStep(samples []ClashConnectionSample) (map[string]clashConnBaseline, map[string]clashUserEpochTotal) {
	currentConns := make(map[string]clashConnBaseline, len(samples))
	for _, s := range samples {
		if s.ID == "" || s.Email == "" || isProtectedUserEmail(s.Email) || validateEmail(s.Email) != nil {
			continue
		}
		curUp := max(s.Upload, 0)
		curDown := max(s.Download, 0)
		curLastSeen := s.LastSeen
		if existing, dup := currentConns[s.ID]; dup {
			curUp = max(curUp, existing.upload)
			curDown = max(curDown, existing.download)
			curLastSeen = max(curLastSeen, existing.lastSeen)
		}
		currentConns[s.ID] = clashConnBaseline{
			email:    s.Email,
			upload:   curUp,
			download: curDown,
			lastSeen: curLastSeen,
		}
	}

	nextConns := capTrackedClashConns(currentConns, t.conns, t.maxConns)
	deltas := make(map[string]clashUserEpochTotal)
	for id, cur := range nextConns {
		dUp, dDown := clashConnDelta(t.conns[id], cur)
		if dUp > 0 || dDown > 0 {
			entry := deltas[cur.email]
			entry.uplink = saturatingAddInt64(entry.uplink, dUp)
			entry.downlink = saturatingAddInt64(entry.downlink, dDown)
			entry.lastSeen = max(entry.lastSeen, cur.lastSeen)
			deltas[cur.email] = entry
		}
	}
	return nextConns, deltas
}

func clashConnDelta(prev, cur clashConnBaseline) (int64, int64) {
	if prev.email == "" || prev.email != cur.email {
		return cur.upload, cur.download
	}
	dUp := cur.upload
	if cur.upload >= prev.upload {
		dUp = cur.upload - prev.upload
	}
	dDown := cur.download
	if cur.download >= prev.download {
		dDown = cur.download - prev.download
	}
	return dUp, dDown
}

func (t *clashConnectionTrafficTracker) ObserveCumulative(instanceID string, samples []ClashConnectionSample) []proto.UserTrafficDelta {
	id := strings.TrimSpace(instanceID)
	t.mu.Lock()
	defer t.mu.Unlock()
	if id != "" {
		if t.lastInstance != "" && id != t.lastInstance {
			t.epoch++
			t.observeSeq = 0
			t.conns = make(map[string]clashConnBaseline)
			t.userTotals = make(map[string]clashUserEpochTotal)
		}
		t.lastInstance = id
	}
	nextConns, deltas := t.computeStep(samples)
	t.conns = nextConns
	t.observeSeq++
	for _, cur := range nextConns {
		if tot, exists := t.userTotals[cur.email]; exists {
			tot.lastObservedSeq = t.observeSeq
			t.userTotals[cur.email] = tot
		}
	}
	for email, d := range deltas {
		tot := t.userTotals[email]
		tot.uplink = saturatingAddInt64(tot.uplink, d.uplink)
		tot.downlink = saturatingAddInt64(tot.downlink, d.downlink)
		tot.lastSeen = max(tot.lastSeen, d.lastSeen)
		tot.lastObservedSeq = t.observeSeq
		t.userTotals[email] = tot
	}
	evictOldestClashUsers(t.userTotals, t.maxUsers)
	return sortedClashUserTotals(t.userTotals)
}

func (t *clashConnectionTrafficTracker) PrepareDeltas(samples []ClashConnectionSample) clashTrafficDeltaSnapshot {
	t.mu.Lock()
	epoch := t.epoch
	nextConns, deltas := t.computeStep(samples)
	t.mu.Unlock()
	return clashTrafficDeltaSnapshot{
		deltas:    sortedClashUserTotals(deltas),
		nextConns: nextConns,
		epoch:     epoch,
	}
}

func (t *clashConnectionTrafficTracker) Commit(snap clashTrafficDeltaSnapshot) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.epoch != snap.epoch {
		return
	}
	t.conns = snap.nextConns
}

func sortedClashUserTotals(m map[string]clashUserEpochTotal) []proto.UserTrafficDelta {
	if len(m) == 0 {
		return []proto.UserTrafficDelta{}
	}
	emails := make([]string, 0, len(m))
	for email := range m {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	out := make([]proto.UserTrafficDelta, 0, len(emails))
	for _, email := range emails {
		tot := m[email]
		if tot.uplink > 0 || tot.downlink > 0 {
			out = append(out, proto.UserTrafficDelta{
				Email:         email,
				UplinkBytes:   tot.uplink,
				DownlinkBytes: tot.downlink,
			})
		}
	}
	return out
}

func capTrackedClashConns(currentConns, prevConns map[string]clashConnBaseline, limit int) map[string]clashConnBaseline {
	if limit <= 0 || len(currentConns) <= limit {
		return currentConns
	}
	type connEntry struct {
		id       string
		lastSeen int64
	}
	sortNewestFirst := func(entries []connEntry) {
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].lastSeen != entries[j].lastSeen {
				return entries[i].lastSeen > entries[j].lastSeen
			}
			return entries[i].id < entries[j].id
		})
	}

	keptEntries := make([]connEntry, 0, min(len(currentConns), len(prevConns)))
	newEntries := make([]connEntry, 0, len(currentConns))
	for id, cur := range currentConns {
		entry := connEntry{id: id, lastSeen: cur.lastSeen}
		if _, existed := prevConns[id]; existed {
			keptEntries = append(keptEntries, entry)
		} else {
			newEntries = append(newEntries, entry)
		}
	}

	capped := make(map[string]clashConnBaseline, limit)
	if len(keptEntries) > limit {
		sortNewestFirst(keptEntries)
		keptEntries = keptEntries[:limit]
	}
	for _, entry := range keptEntries {
		capped[entry.id] = currentConns[entry.id]
	}

	remaining := limit - len(capped)
	if remaining > 0 && len(newEntries) > 0 {
		sortNewestFirst(newEntries)
		if remaining > len(newEntries) {
			remaining = len(newEntries)
		}
		for _, entry := range newEntries[:remaining] {
			capped[entry.id] = currentConns[entry.id]
		}
	}
	return capped
}

func evictOldestClashUsers(users map[string]clashUserEpochTotal, limit int) {
	if limit <= 0 || len(users) <= limit {
		return
	}
	type userEntry struct {
		email           string
		lastObservedSeq uint64
		lastSeen        int64
	}
	entries := make([]userEntry, 0, len(users))
	for email, v := range users {
		entries = append(entries, userEntry{
			email:           email,
			lastObservedSeq: v.lastObservedSeq,
			lastSeen:        v.lastSeen,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].lastObservedSeq != entries[j].lastObservedSeq {
			return entries[i].lastObservedSeq < entries[j].lastObservedSeq
		}
		if entries[i].lastSeen != entries[j].lastSeen {
			return entries[i].lastSeen < entries[j].lastSeen
		}
		return entries[i].email < entries[j].email
	})
	drop := len(users) - limit
	for i := range drop {
		delete(users, entries[i].email)
	}
}

func withBoundedTimeout(ctx context.Context, maxTimeout time.Duration) (context.Context, context.CancelFunc) {
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		if time.Until(deadline) <= maxTimeout {
			return ctx, func() {}
		}
	}
	return context.WithTimeout(ctx, maxTimeout)
}
