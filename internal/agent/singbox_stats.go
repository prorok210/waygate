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
)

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
	Start    string `json:"start"`
	Metadata struct {
		SourceIP string `json:"sourceIP"`
		AuthUser string `json:"authUser"`
		User     string `json:"user"`
	} `json:"metadata"`
}

func (c *defaultSingboxStatsClient) QueryUserOnlineIPs(ctx context.Context, clashAddr, clashSecret string) ([]proto.UserOnlineIP, error) {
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
	return aggregateClashOnlineIPs(payload.Connections, c.clock().UTC().Unix()), nil
}

func aggregateClashOnlineIPs(conns []clashConnectionItem, fallbackTS int64) []proto.UserOnlineIP {
	if len(conns) == 0 {
		return nil
	}
	byEmail := make(map[string]proto.UserOnlineIP)
	for _, conn := range conns {
		entry, ok := parseClashConnectionOnlineIP(conn, fallbackTS)
		if !ok {
			continue
		}
		prev, exists := byEmail[entry.Email]
		if !exists || entry.LastSeen > prev.LastSeen || (entry.LastSeen == prev.LastSeen && entry.IP < prev.IP) {
			byEmail[entry.Email] = entry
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

func parseClashConnectionOnlineIP(conn clashConnectionItem, fallbackTS int64) (proto.UserOnlineIP, bool) {
	email := strings.TrimSpace(conn.Metadata.AuthUser)
	if email == "" {
		email = strings.TrimSpace(conn.Metadata.User)
	}
	if email == "" || isProtectedUserEmail(email) || validateEmail(email) != nil {
		return proto.UserOnlineIP{}, false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(conn.Metadata.SourceIP))
	if err != nil {
		return proto.UserOnlineIP{}, false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsUnspecified() {
		return proto.UserOnlineIP{}, false
	}
	lastSeen := fallbackTS
	if start := strings.TrimSpace(conn.Start); start != "" {
		if parsed, perr := time.Parse(time.RFC3339Nano, start); perr == nil {
			lastSeen = parsed.UTC().Unix()
		}
	}
	if lastSeen < 0 {
		lastSeen = 0
	}
	return proto.UserOnlineIP{
		Email:    email,
		IP:       addr.String(),
		LastSeen: lastSeen,
	}, true
}

func withBoundedTimeout(ctx context.Context, maxTimeout time.Duration) (context.Context, context.CancelFunc) {
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		if time.Until(deadline) <= maxTimeout {
			return ctx, func() {}
		}
	}
	return context.WithTimeout(ctx, maxTimeout)
}
