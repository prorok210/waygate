package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
	"github.com/prorok210/waygate/internal/proto"
)

const (
	grpcMethodV2RayQueryStats             = "/v2ray.core.app.stats.command.StatsService/QueryStats"
	grpcMethodExperimentalV2RayQueryStats = "/experimental.v2rayapi.StatsService/QueryStats"

	defaultSingboxClashAPITimeout  = 3 * time.Second
	defaultClashCloseAllTimeout    = 10 * time.Second
	defaultClashWSInitialBackoff   = 250 * time.Millisecond
	defaultClashWSMaxBackoff       = 30 * time.Second
	defaultClashWSDialTimeout      = 3 * time.Second
	defaultClashWSStalenessTimeout = 10 * time.Second
	maxClashDeleteConcurrency      = 8
	maxClashTrackedConns           = 16384
	maxClashTrackedUsers           = 4096
)

// SingboxClashStreamClient is an optional SingboxStatsClient extension backed by a
// persistent clash_api WebSocket /connections consumer with HTTP snapshot fallback.
type SingboxClashStreamClient interface {
	EnsureClashStream(clashAddr, clashSecret, instanceID string)
	StopClashStream()
	ClashStreamSnapshot(instanceID string) (totals []proto.UserTrafficDelta, onlineIPs []proto.UserOnlineIP, epoch uint64, active bool)
	ObserveClashFallbackSamples(instanceID string, samples []ClashConnectionSample) (totals []proto.UserTrafficDelta, onlineIPs []proto.UserOnlineIP, epoch uint64)
	PrepareClashStreamDeltas(instanceID string, totals []proto.UserTrafficDelta, epoch uint64) clashStreamDeltaSnapshot
	CommitClashStreamDeltas(snap clashStreamDeltaSnapshot)
}

// SingboxClashConnectionCloser is an optional SingboxStatsClient extension that kicks
// active clash_api connections matching revoked subscription emails.
type SingboxClashConnectionCloser interface {
	CloseClashConnectionsByEmail(ctx context.Context, clashAddr, clashSecret string, emails []string) (int, error)
}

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
	mu          sync.Mutex
	grpcAddr    string
	grpcConn    *h2cgrpc.Client
	httpClient  *http.Client
	clock       func() time.Time
	clashStream *clashConnectionsStream
}

func newDefaultSingboxStatsClient() *defaultSingboxStatsClient {
	clock := time.Now
	return &defaultSingboxStatsClient{
		httpClient: &http.Client{
			Timeout: defaultSingboxClashAPITimeout,
			Transport: &http.Transport{
				Proxy: nil,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		clock:       clock,
		clashStream: newClashConnectionsStream(clock),
	}
}

func (c *defaultSingboxStatsClient) Close() error {
	if c == nil {
		return nil
	}
	c.StopClashStream()
	if c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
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

func (c *defaultSingboxStatsClient) EnsureClashStream(clashAddr, clashSecret, instanceID string) {
	if c == nil || c.clashStream == nil {
		return
	}
	c.clashStream.EnsureStarted(clashAddr, clashSecret, instanceID)
}

func (c *defaultSingboxStatsClient) StopClashStream() {
	if c == nil || c.clashStream == nil {
		return
	}
	c.clashStream.Stop()
}

func (c *defaultSingboxStatsClient) ClashStreamSnapshot(instanceID string) ([]proto.UserTrafficDelta, []proto.UserOnlineIP, uint64, bool) {
	if c == nil || c.clashStream == nil {
		return nil, nil, 0, false
	}
	return c.clashStream.Snapshot(instanceID)
}

func (c *defaultSingboxStatsClient) ObserveClashFallbackSamples(instanceID string, samples []ClashConnectionSample) ([]proto.UserTrafficDelta, []proto.UserOnlineIP, uint64) {
	if c == nil || c.clashStream == nil {
		return []proto.UserTrafficDelta{}, nil, 0
	}
	return c.clashStream.ObserveSamples(instanceID, samples)
}

func (c *defaultSingboxStatsClient) PrepareClashStreamDeltas(instanceID string, totals []proto.UserTrafficDelta, epoch uint64) clashStreamDeltaSnapshot {
	if c == nil || c.clashStream == nil {
		return clashStreamDeltaSnapshot{deltas: totals}
	}
	return c.clashStream.PrepareDeltas(instanceID, totals, epoch)
}

func (c *defaultSingboxStatsClient) CommitClashStreamDeltas(snap clashStreamDeltaSnapshot) {
	if c == nil || c.clashStream == nil {
		return
	}
	c.clashStream.CommitDeltas(snap)
}

func (c *defaultSingboxStatsClient) CloseClashConnectionsByEmail(ctx context.Context, clashAddr, clashSecret string, emails []string) (int, error) {
	if err := ValidateLoopbackAddr(clashAddr); err != nil {
		return 0, err
	}
	matchSet := buildRevokedEmailSet(emails)
	if len(matchSet) == 0 {
		return 0, nil
	}

	samples, ok := c.activeClashSamplesForClose(clashAddr, clashSecret)
	if !ok {
		var err error
		samples, err = c.QueryClashConnections(ctx, clashAddr, clashSecret)
		if err != nil {
			return 0, err
		}
	}
	return c.deleteMatchingClashConnections(ctx, clashAddr, clashSecret, samples, matchSet)
}

func (c *defaultSingboxStatsClient) activeClashSamplesForClose(clashAddr, clashSecret string) ([]ClashConnectionSample, bool) {
	if c.clashStream == nil {
		return nil, false
	}
	return c.clashStream.ActiveSamplesIfFresh(clashAddr, clashSecret)
}

func (c *defaultSingboxStatsClient) deleteMatchingClashConnections(
	ctx context.Context,
	clashAddr, clashSecret string,
	samples []ClashConnectionSample,
	matchSet map[string]struct{},
) (int, error) {
	seenIDs := make(map[string]struct{})
	var targetIDs []string
	for _, s := range samples {
		if !emailMatchesRevokedSet(s.Email, matchSet) {
			continue
		}
		if !isSafeClashConnectionID(s.ID) {
			continue
		}
		if _, dup := seenIDs[s.ID]; dup {
			continue
		}
		seenIDs[s.ID] = struct{}{}
		targetIDs = append(targetIDs, s.ID)
	}
	if len(targetIDs) == 0 {
		return 0, nil
	}

	closeCtx, cancel := withBoundedTimeout(ctx, defaultClashCloseAllTimeout)
	defer cancel()

	var (
		mu     sync.Mutex
		closed int
		errs   []error
		wg     sync.WaitGroup
		sem    = make(chan struct{}, min(len(targetIDs), maxClashDeleteConcurrency))
	)
deleteLoop:
	for _, id := range targetIDs {
		select {
		case sem <- struct{}{}:
		case <-closeCtx.Done():
			mu.Lock()
			errs = append(errs, closeCtx.Err())
			mu.Unlock()
			break deleteLoop
		}
		wg.Add(1)
		go func(connID string) {
			defer wg.Done()
			defer func() { <-sem }()
			deleted, err := c.deleteSingleClashConnection(closeCtx, clashAddr, clashSecret, connID)
			if err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
			if c.clashStream != nil {
				c.clashStream.RemoveActiveSample(connID)
			}
			if deleted {
				mu.Lock()
				closed++
				mu.Unlock()
			}
		}(id)
	}
	wg.Wait()
	return closed, errors.Join(errs...)
}

func (c *defaultSingboxStatsClient) deleteSingleClashConnection(ctx context.Context, clashAddr, clashSecret, connID string) (bool, error) {
	reqCtx, cancel := withBoundedTimeout(ctx, defaultSingboxClashAPITimeout)
	defer cancel()

	endpoint := fmt.Sprintf("http://%s/connections/%s", clashAddr, url.PathEscape(connID))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return false, fmt.Errorf("agent: build clash_api delete request: %w", err)
	}
	if clashSecret != "" {
		req.Header.Set("Authorization", "Bearer "+clashSecret)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("agent: delete clash_api connection: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("agent: clash_api DELETE /connections returned status %d", resp.StatusCode)
}

func buildRevokedEmailSet(emails []string) map[string]struct{} {
	out := make(map[string]struct{}, len(emails))
	for _, raw := range emails {
		email := strings.TrimSpace(raw)
		if email == "" || isProtectedUserEmail(email) {
			continue
		}
		out[email] = struct{}{}
	}
	return out
}

func emailMatchesRevokedSet(connEmail string, revoked map[string]struct{}) bool {
	if _, ok := revoked[connEmail]; ok {
		return true
	}
	if idx := strings.LastIndex(connEmail, "#c"); idx > 0 {
		_, ok := revoked[connEmail[:idx]]
		return ok
	}
	return false
}

func isSafeClashConnectionID(id string) bool {
	if id == "" || id == "." || id == ".." || len(id) > 128 || strings.Contains(id, "..") {
		return false
	}
	for i := range len(id) {
		if !isSafeClashConnectionIDByte(id[i]) {
			return false
		}
	}
	return true
}

func isSafeClashConnectionIDByte(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_' || c == '.' || c == ':' || c == '-'
}

func (c *defaultSingboxStatsClient) ensureGRPCConn(addr string) (*h2cgrpc.Client, error) {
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
	conn, err := h2cgrpc.NewClient(addr, proto.MaxCoreConfigBodyBytes)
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

	req := encodeQueryStatsRequest(xrayQueryStatsRequest{
		Pattern: userStatsPattern,
		Reset:   false,
	})
	respData, err := invokeGRPCWithRetry(rpcCtx, conn, grpcMethodV2RayQueryStats, req)
	if err != nil {
		if code, ok := grpcStatusCode(err); ok && code == h2cgrpc.CodeUnimplemented {
			respData, err = invokeGRPCWithRetry(rpcCtx, conn, grpcMethodExperimentalV2RayQueryStats, req)
		}
		if err != nil {
			return nil, fmt.Errorf("agent: singbox QueryStats: %w", err)
		}
	}
	stats, err := decodeQueryStatsResponse(respData)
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

func invokeGRPCWithRetry(ctx context.Context, conn *h2cgrpc.Client, method string, req []byte) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < defaultGRPCRetryAttempts; attempt++ {
		respData, err := conn.Invoke(ctx, method, req)
		if err == nil {
			return respData, nil
		}
		lastErr = err
		if !isGRPCUnavailableErr(err) || attempt+1 >= defaultGRPCRetryAttempts {
			return nil, err
		}
		timer := time.NewTimer(defaultGRPCRetryBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, lastErr
		case <-timer.C:
		}
	}
	return nil, lastErr
}

type clashConnectionsPayload struct {
	Connections []clashConnectionItem `json:"connections"`
}

type clashConnectionItem struct {
	ID       string `json:"id"`
	Start    string `json:"start"`
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
	Rule     string `json:"rule"`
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

	lr := &io.LimitedReader{R: resp.Body, N: proto.MaxCoreConfigBodyBytes + 1}
	body, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("agent: read clash_api /connections body: %w", err)
	}
	if int64(len(body)) > proto.MaxCoreConfigBodyBytes {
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
		if email == "" {
			email = parseClashRuleAuthUser(conn.Rule)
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

// parseClashRuleAuthUser extracts a single-user auth_user=<email> token from
// sing-box's clash_api /connections rule string (e.g.
// "inbound=client-in-anytls-443 auth_user=alice/main#c1 => route(bal-n7)").
// Upstream sing-box omits metadata.user/authUser from /connections JSON, so
// per-user auth_user routing rules carry user attribution in the matched rule.
func parseClashRuleAuthUser(rawRule string) string {
	rule := strings.TrimSpace(rawRule)
	if rule == "" {
		return ""
	}
	if left, _, ok := strings.Cut(rule, "=>"); ok {
		rule = left
	}
	for field := range strings.FieldsSeq(rule) {
		val, ok := strings.CutPrefix(field, "auth_user=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		// Multi-user lists render as "auth_user=[u1 u2]" and cannot attribute a single user.
		if val == "" || strings.HasPrefix(val, "[") {
			return ""
		}
		return val
	}
	return ""
}

func aggregateClashOnlineIPsFromSamples(samples []ClashConnectionSample) []proto.UserOnlineIP {
	if len(samples) == 0 {
		return nil
	}
	type emailIPKey struct {
		email string
		ip    string
	}
	byKey := make(map[emailIPKey]proto.UserOnlineIP, len(samples))
	for _, s := range samples {
		if s.Email == "" || s.SourceIP == "" {
			continue
		}
		key := emailIPKey{email: s.Email, ip: s.SourceIP}
		prev, exists := byKey[key]
		if !exists || s.LastSeen > prev.LastSeen {
			byKey[key] = proto.UserOnlineIP{
				Email:    s.Email,
				IP:       s.SourceIP,
				LastSeen: s.LastSeen,
			}
		}
	}
	if len(byKey) == 0 {
		return nil
	}
	grouped := make(map[string][]proto.UserOnlineIP)
	for _, entry := range byKey {
		grouped[entry.Email] = append(grouped[entry.Email], entry)
	}
	emails := make([]string, 0, len(grouped))
	for email := range grouped {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	out := make([]proto.UserOnlineIP, 0, len(byKey))
	for _, email := range emails {
		list := grouped[email]
		sort.Slice(list, func(i, j int) bool {
			if list[i].LastSeen != list[j].LastSeen {
				return list[i].LastSeen > list[j].LastSeen
			}
			return list[i].IP < list[j].IP
		})
		if len(list) > maxOnlineIPsPerUser {
			list = list[:maxOnlineIPsPerUser]
		}
		out = append(out, list...)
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
	overflowed   bool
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
	t.overflowed = false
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
		t.overflowed = false
		t.conns = make(map[string]clashConnBaseline)
		t.userTotals = make(map[string]clashUserEpochTotal)
	}
	t.lastInstance = id
}

func (t *clashConnectionTrafficTracker) computeStep(samples []ClashConnectionSample) (map[string]clashConnBaseline, map[string]clashUserEpochTotal, bool) {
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

	overflowed := t.maxConns > 0 && len(currentConns) > t.maxConns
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
	return nextConns, deltas, overflowed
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
			t.overflowed = false
			t.conns = make(map[string]clashConnBaseline)
			t.userTotals = make(map[string]clashUserEpochTotal)
		}
		t.lastInstance = id
	}
	nextConns, deltas, overflowed := t.computeStep(samples)
	t.overflowed = overflowed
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
	nextConns, deltas, _ := t.computeStep(samples)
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

type clashStreamDeltaSnapshot struct {
	deltas    []proto.UserTrafficDelta
	nextBase  map[string]trafficCounter
	epoch     uint64
	hasCommit bool
}

// clashConnectionsStream maintains a persistent WebSocket consumer against sing-box's
// loopback clash_api /connections endpoint so short-lived connections that appear and
// close between 15s control-plane polls are accurately accumulated.
type clashConnectionsStream struct {
	clock          func() time.Time
	initialBackoff time.Duration
	maxBackoff     time.Duration
	maxStale       time.Duration
	transport      *http.Transport
	httpClient     *http.Client

	lifecycleMu sync.Mutex
	activeAddr  string
	activeSec   string
	cancel      context.CancelFunc
	done        chan struct{}

	mu              sync.Mutex
	tracker         *clashConnectionTrafficTracker
	latestSamples   map[string]ClashConnectionSample
	lastDeltaCommit map[string]trafficCounter
	lastFrameAt     time.Time
	connected       bool
	lastErr         error
}

func newClashConnectionsStream(clock func() time.Time) *clashConnectionsStream {
	if clock == nil {
		clock = time.Now
	}
	tr := &http.Transport{Proxy: nil}
	return &clashConnectionsStream{
		clock:          clock,
		initialBackoff: defaultClashWSInitialBackoff,
		maxBackoff:     defaultClashWSMaxBackoff,
		maxStale:       defaultClashWSStalenessTimeout,
		transport:      tr,
		httpClient: &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		tracker:         newClashConnectionTrafficTracker(),
		latestSamples:   make(map[string]ClashConnectionSample),
		lastDeltaCommit: make(map[string]trafficCounter),
	}
}

func (s *clashConnectionsStream) EnsureStarted(clashAddr, clashSecret, instanceID string) {
	addr := strings.TrimSpace(clashAddr)
	if addr == "" || ValidateLoopbackAddr(addr) != nil {
		s.Stop()
		return
	}

	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if s.cancel != nil && s.activeAddr == addr && s.activeSec == clashSecret {
		s.syncInstance(instanceID)
		return
	}
	s.stopLocked()

	s.mu.Lock()
	s.connected = false
	s.lastFrameAt = time.Time{}
	s.latestSamples = make(map[string]ClashConnectionSample)
	s.syncInstanceLocked(instanceID)
	s.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.activeAddr = addr
	s.activeSec = clashSecret
	s.cancel = cancel
	s.done = done
	go func() {
		defer close(done)
		s.runLoop(ctx, addr, clashSecret)
	}()
}

func (s *clashConnectionsStream) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stopLocked()
}

func (s *clashConnectionsStream) Reset() {
	s.mu.Lock()
	s.tracker.Reset()
	s.latestSamples = make(map[string]ClashConnectionSample)
	s.lastDeltaCommit = make(map[string]trafficCounter)
	s.lastFrameAt = time.Time{}
	s.mu.Unlock()
}

func (s *clashConnectionsStream) stopLocked() {
	if s.cancel != nil {
		cancel := s.cancel
		done := s.done
		s.cancel = nil
		s.done = nil
		s.activeAddr = ""
		s.activeSec = ""
		cancel()
		<-done
	}
	if s.transport != nil {
		s.transport.CloseIdleConnections()
	}

	s.mu.Lock()
	s.connected = false
	s.lastFrameAt = time.Time{}
	s.mu.Unlock()
}

func (s *clashConnectionsStream) syncInstance(instanceID string) {
	s.mu.Lock()
	s.syncInstanceLocked(instanceID)
	s.mu.Unlock()
}

func (s *clashConnectionsStream) syncInstanceLocked(instanceID string) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return
	}
	prevEpoch := s.tracker.epoch
	s.tracker.SyncInstance(id)
	if s.tracker.epoch != prevEpoch {
		s.latestSamples = make(map[string]ClashConnectionSample)
		s.lastDeltaCommit = make(map[string]trafficCounter)
		s.lastFrameAt = time.Time{}
	}
}

func (s *clashConnectionsStream) ObserveSamples(instanceID string, samples []ClashConnectionSample) ([]proto.UserTrafficDelta, []proto.UserOnlineIP, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncInstanceLocked(instanceID)
	return s.applySamplesLocked(instanceID, samples)
}

func (s *clashConnectionsStream) applySamplesLocked(instanceID string, samples []ClashConnectionSample) ([]proto.UserTrafficDelta, []proto.UserOnlineIP, uint64) {
	totals := s.tracker.ObserveCumulative(instanceID, samples)
	nextLatest := make(map[string]ClashConnectionSample, min(len(samples), maxClashTrackedConns))
	for _, sample := range samples {
		if sample.ID == "" || sample.Email == "" {
			continue
		}
		if _, tracked := s.tracker.conns[sample.ID]; !tracked && len(s.tracker.conns) >= s.tracker.maxConns {
			continue
		}
		nextLatest[sample.ID] = sample
	}
	s.latestSamples = nextLatest
	return totals, s.onlineIPsLocked(), s.tracker.epoch
}

func (s *clashConnectionsStream) isFreshLocked() bool {
	if !s.connected || s.lastFrameAt.IsZero() || s.tracker.overflowed {
		return false
	}
	maxStale := s.maxStale
	if maxStale <= 0 {
		maxStale = defaultClashWSStalenessTimeout
	}
	return s.clock().UTC().Sub(s.lastFrameAt) <= maxStale
}

func (s *clashConnectionsStream) Snapshot(instanceID string) ([]proto.UserTrafficDelta, []proto.UserOnlineIP, uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncInstanceLocked(instanceID)
	if !s.isFreshLocked() {
		return nil, nil, s.tracker.epoch, false
	}
	return sortedClashUserTotals(s.tracker.userTotals), s.onlineIPsLocked(), s.tracker.epoch, true
}

func (s *clashConnectionsStream) ActiveSamplesIfFresh(clashAddr, clashSecret string) ([]ClashConnectionSample, bool) {
	s.lifecycleMu.Lock()
	matches := s.cancel != nil && s.activeAddr == strings.TrimSpace(clashAddr) && s.activeSec == clashSecret
	s.lifecycleMu.Unlock()
	if !matches {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isFreshLocked() {
		return nil, false
	}
	out := make([]ClashConnectionSample, 0, len(s.latestSamples))
	for _, sample := range s.latestSamples {
		out = append(out, sample)
	}
	return out, true
}

func (s *clashConnectionsStream) RemoveActiveSample(connID string) {
	s.mu.Lock()
	delete(s.latestSamples, connID)
	s.mu.Unlock()
}

func (s *clashConnectionsStream) onlineIPsLocked() []proto.UserOnlineIP {
	if len(s.latestSamples) == 0 {
		return nil
	}
	samples := make([]ClashConnectionSample, 0, len(s.latestSamples))
	for _, sample := range s.latestSamples {
		samples = append(samples, sample)
	}
	return aggregateClashOnlineIPsFromSamples(samples)
}

func (s *clashConnectionsStream) PrepareDeltas(instanceID string, totals []proto.UserTrafficDelta, epoch uint64) clashStreamDeltaSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncInstanceLocked(instanceID)
	if epoch != s.tracker.epoch {
		return clashStreamDeltaSnapshot{deltas: []proto.UserTrafficDelta{}}
	}
	nextBase := make(map[string]trafficCounter, len(totals))
	deltas := make([]proto.UserTrafficDelta, 0, len(totals))
	for _, item := range totals {
		if item.Email == "" {
			continue
		}
		cur := trafficCounter{uplink: max(item.UplinkBytes, 0), downlink: max(item.DownlinkBytes, 0)}
		nextBase[item.Email] = cur
		prev := s.lastDeltaCommit[item.Email]
		dUp := cur.uplink
		if cur.uplink >= prev.uplink {
			dUp = cur.uplink - prev.uplink
		}
		dDown := cur.downlink
		if cur.downlink >= prev.downlink {
			dDown = cur.downlink - prev.downlink
		}
		if dUp > 0 || dDown > 0 {
			deltas = append(deltas, proto.UserTrafficDelta{
				Email:         item.Email,
				UplinkBytes:   dUp,
				DownlinkBytes: dDown,
			})
		}
	}
	return clashStreamDeltaSnapshot{
		deltas:    deltas,
		nextBase:  nextBase,
		epoch:     epoch,
		hasCommit: true,
	}
}

func (s *clashConnectionsStream) CommitDeltas(snap clashStreamDeltaSnapshot) {
	if !snap.hasCommit {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tracker.epoch != snap.epoch {
		return
	}
	s.lastDeltaCommit = snap.nextBase
}

func (s *clashConnectionsStream) runLoop(ctx context.Context, clashAddr, clashSecret string) {
	backoff := s.initialBackoff
	if backoff <= 0 {
		backoff = defaultClashWSInitialBackoff
	}
	maxBackoff := s.maxBackoff
	if maxBackoff < backoff {
		maxBackoff = defaultClashWSMaxBackoff
	}
	for {
		if ctx.Err() != nil {
			return
		}
		gotFrame, err := s.consumeOnce(ctx, clashAddr, clashSecret)
		s.mu.Lock()
		s.connected = false
		s.lastErr = err
		s.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if gotFrame {
			backoff = s.initialBackoff
			if backoff <= 0 {
				backoff = defaultClashWSInitialBackoff
			}
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			backoff = min(backoff*2, maxBackoff)
		}
	}
}

func (s *clashConnectionsStream) consumeOnce(ctx context.Context, clashAddr, clashSecret string) (bool, error) {
	dialCtx, cancelDial := context.WithTimeout(ctx, defaultClashWSDialTimeout)
	defer cancelDial()

	s.mu.Lock()
	connEpoch := s.tracker.epoch
	s.mu.Unlock()

	opts := &websocket.DialOptions{
		HTTPClient:      s.httpClient,
		CompressionMode: websocket.CompressionDisabled,
	}
	if clashSecret != "" {
		opts.HTTPHeader = http.Header{"Authorization": []string{"Bearer " + clashSecret}}
	}

	wsURL := "ws://" + clashAddr + "/connections"
	//nolint:bodyclose // websocket.Dial closes the HTTP upgrade response body internally.
	conn, _, err := websocket.Dial(dialCtx, wsURL, opts)
	if err != nil {
		return false, err
	}
	epochChanged := false
	defer func() {
		if ctx.Err() != nil || epochChanged {
			_ = conn.CloseNow()
			return
		}
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}()
	conn.SetReadLimit(proto.MaxCoreConfigBodyBytes)

	s.mu.Lock()
	if s.tracker.epoch != connEpoch {
		s.mu.Unlock()
		epochChanged = true
		return false, errors.New("agent: clash_api tracker epoch changed during dial")
	}
	s.connected = true
	s.lastErr = nil
	s.mu.Unlock()

	gotFrame := false
	for {
		_, data, rerr := conn.Read(ctx)
		if rerr != nil {
			return gotFrame, rerr
		}
		var payload clashConnectionsPayload
		if err := json.Unmarshal(data, &payload); err != nil {
			continue
		}
		now := s.clock().UTC()
		samples := parseClashConnectionSamples(payload.Connections, now.Unix())
		s.mu.Lock()
		if s.tracker.epoch != connEpoch {
			s.mu.Unlock()
			epochChanged = true
			return gotFrame, errors.New("agent: clash_api tracker epoch changed during stream")
		}
		s.applySamplesLocked("", samples)
		s.lastFrameAt = now
		s.mu.Unlock()
		gotFrame = true
	}
}
