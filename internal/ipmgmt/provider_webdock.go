package ipmgmt

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultWebdockBaseURL is the official Webdock REST API v1 base URL.
	DefaultWebdockBaseURL = "https://api.webdock.io/v1"

	defaultWebdockPollInterval  = 2 * time.Second
	defaultWebdockActionTimeout = 2 * time.Minute
	maxWebdockDiscoveryServers  = 200
	maxWebdockCallbackIDLen     = 256
	webdockEventsPerPage        = 50
	maxWebdockEventPages        = 5
	maxWebdockErrorMessageRunes = 256
)

var webdockAllowedKeys = map[string]struct{}{
	"api_token": {},
	"base_url":  {},
	"server_id": {},
}

// WebdockProvider implements Provider, ConnectionTester, ServerDiscoverer,
// and ServerRebooter for the official Webdock REST API v1 (https://api.webdock.io/v1).
type WebdockProvider struct {
	client        *apiClient
	apiToken      string
	baseURL       string
	serverID      string
	pollInterval  time.Duration
	actionTimeout time.Duration
}

var (
	_ Provider         = (*WebdockProvider)(nil)
	_ ConnectionTester = (*WebdockProvider)(nil)
	_ ServerDiscoverer = (*WebdockProvider)(nil)
	_ ServerRebooter   = (*WebdockProvider)(nil)
)

func newWebdockProvider(cfg map[string]string, opts providerOptions) (*WebdockProvider, error) {
	p := &WebdockProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	token, err := validateAPIToken(cfg["api_token"])
	if err != nil {
		return nil, err
	}

	var serverID string
	if rawSrv := strings.TrimSpace(cfg["server_id"]); rawSrv != "" {
		serverID, err = validateWebdockSlug(rawSrv)
		if err != nil {
			return nil, err
		}
	}

	baseURL := DefaultWebdockBaseURL
	if cfgURL := strings.TrimSpace(cfg["base_url"]); cfgURL != "" {
		baseURL, err = ValidateBaseURL(cfgURL, false)
		if err != nil {
			return nil, err
		}
	}
	if opts.baseURL != "" {
		baseURL, err = ValidateBaseURL(opts.baseURL, true)
		if err != nil {
			return nil, err
		}
	}

	pollInterval := opts.pollInterval
	if pollInterval <= 0 {
		pollInterval = defaultWebdockPollInterval
	}
	actionTimeout := opts.actionTimeout
	if actionTimeout <= 0 {
		actionTimeout = defaultWebdockActionTimeout
	}

	p.client = newAPIClient(baseURL, "Bearer "+token, []string{token}, opts)
	p.apiToken = token
	p.baseURL = baseURL
	p.serverID = serverID
	p.pollInterval = pollInterval
	p.actionTimeout = actionTimeout
	return p, nil
}

// Kind returns "webdock".
func (p *WebdockProvider) Kind() string {
	return ProviderKindWebdock
}

// Capabilities advertises VM discovery and reboot with manual IP updates.
func (p *WebdockProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:      false,
		CanManageDNS:       false,
		RequiresManualIP:   true,
		CanRotateIP:        false,
		CanRebootServer:    true,
		CanDiscoverServers: true,
		RotationFlow:       nil,
	}
}

// ValidateConfig validates Webdock provider configuration fail-closed.
func (p *WebdockProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, webdockAllowedKeys); err != nil {
		return err
	}
	if _, err := validateAPIToken(cfg["api_token"]); err != nil {
		return err
	}
	if rawSrv := strings.TrimSpace(cfg["server_id"]); rawSrv != "" {
		if _, err := validateWebdockSlug(rawSrv); err != nil {
			return err
		}
	}
	if rawURL := strings.TrimSpace(cfg["base_url"]); rawURL != "" {
		if _, err := ValidateBaseURL(rawURL, false); err != nil {
			return err
		}
	}
	return nil
}

// String returns a redacted representation without credentials.
func (p *WebdockProvider) String() string {
	return fmt.Sprintf("webdockProvider{baseURL=%q, serverID=%q}", p.baseURL, p.serverID)
}

// CloseIdleConnections releases any idle HTTP connections held by this provider.
func (p *WebdockProvider) CloseIdleConnections() {
	if p != nil && p.client != nil {
		p.client.CloseIdleConnections()
	}
}

func (p *WebdockProvider) resolveServerID(override string) (string, error) {
	trimmed := strings.TrimSpace(override)
	if trimmed == "" {
		if p.serverID == "" {
			return "", fmt.Errorf("%w: webdock requires server_id (server slug)", ErrInvalidConfig)
		}
		return p.serverID, nil
	}
	return validateWebdockSlug(trimmed)
}

func isWebdockSlugChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '-' || c == '_' || c == '.' || c == ':'
}

// validateWebdockSlug validates a Webdock server slug placed in a URL path segment.
// It permits [A-Za-z0-9._:-] up to 128 bytes while rejecting traversal (".."),
// leading/trailing dots, slashes, query/fragment delimiters, whitespace, and control chars.
func validateWebdockSlug(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 {
		return "", fmt.Errorf("%w: invalid server_id", ErrInvalidConfig)
	}
	if strings.HasPrefix(trimmed, ".") || strings.HasSuffix(trimmed, ".") || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("%w: server_id contains disallowed path segment", ErrInvalidConfig)
	}
	for i := 0; i < len(trimmed); i++ {
		if !isWebdockSlugChar(trimmed[i]) {
			return "", fmt.Errorf("%w: server_id contains disallowed character", ErrInvalidConfig)
		}
	}
	return trimmed, nil
}

type webdockAPIError struct {
	Message string `json:"message"`
	Error   string `json:"error"`
}

type webdockProfileData struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type webdockServer struct {
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Location    string          `json:"location"`
	Profile     string          `json:"profile"`
	IPv4        string          `json:"ipv4"`
	IPv6        string          `json:"ipv6"`
	Status      string          `json:"status"`
	ProfileData json.RawMessage `json:"profileData"`
}

type webdockEvent struct {
	ID         json.RawMessage `json:"id"`
	CallbackID json.RawMessage `json:"callbackId"`
	Status     string          `json:"status"`
	Message    string          `json:"message"`
}

func (p *WebdockProvider) parseAPIError(status int, body []byte) error {
	var apiErr webdockAPIError
	if len(body) > 0 && decodeExternalJSON(body, &apiErr) == nil {
		rawMsg := strings.TrimSpace(apiErr.Message)
		if rawMsg == "" {
			rawMsg = strings.TrimSpace(apiErr.Error)
		}
		msg := sanitizeTestMessage(rawMsg, maxWebdockErrorMessageRunes, p.apiToken)
		if status == http.StatusNotFound {
			if msg != "" {
				return fmt.Errorf("%w: webdock HTTP %d: %s", ErrNotFound, status, msg)
			}
			return fmt.Errorf("%w: webdock HTTP %d", ErrNotFound, status)
		}
		if msg != "" {
			return fmt.Errorf("webdock API error HTTP %d: %s", status, msg)
		}
	}
	if status == http.StatusNotFound {
		return fmt.Errorf("%w: webdock HTTP %d", ErrNotFound, status)
	}
	return fmt.Errorf("webdock API error HTTP %d", status)
}

func decodeWebdockList[T any](body []byte, resource, secret string) ([]T, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []T{}, nil
	}
	var list []T
	if err := decodeExternalJSON(trimmed, &list); err != nil {
		return nil, fmt.Errorf("webdock decode %s response: %w", resource, sanitizeError(err, secret))
	}
	if list == nil {
		return []T{}, nil
	}
	return list, nil
}

func decodeWebdockServersList(body []byte, secret string) ([]webdockServer, error) {
	return decodeWebdockList[webdockServer](body, "servers", secret)
}

func decodeWebdockEventsList(body []byte, secret string) ([]webdockEvent, error) {
	return decodeWebdockList[webdockEvent](body, "events", secret)
}

func normalizeWebdockOptionalIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "", "none", "n/a", "-", "null":
		return ""
	default:
		return trimmed
	}
}

func toWebdockCloudServer(srv *webdockServer) CloudServer {
	if srv == nil {
		return CloudServer{}
	}
	id := strings.TrimSpace(srv.Slug)
	name := strings.TrimSpace(srv.Name)
	if name == "" {
		name = id
	}
	return CloudServer{
		ID:         id,
		Name:       name,
		Status:     strings.ToLower(strings.TrimSpace(srv.Status)),
		Location:   strings.TrimSpace(srv.Location),
		ServerType: formatWebdockServerType(srv),
		PublicIPv4: normalizeWebdockOptionalIP(srv.IPv4),
		PublicIPv6: normalizeWebdockOptionalIP(srv.IPv6),
	}
}

func formatWebdockServerType(srv *webdockServer) string {
	if srv == nil {
		return ""
	}
	if profile := strings.TrimSpace(srv.Profile); profile != "" {
		return profile
	}
	rawProfileData := bytes.TrimSpace(srv.ProfileData)
	if len(rawProfileData) == 0 || !bytes.HasPrefix(rawProfileData, []byte("{")) {
		return ""
	}
	var profileData webdockProfileData
	if err := json.Unmarshal(rawProfileData, &profileData); err != nil {
		return ""
	}
	if name := strings.TrimSpace(profileData.Name); name != "" {
		return name
	}
	return strings.TrimSpace(profileData.Slug)
}

// TestConnection verifies Webdock API reachability and Bearer token permissions via GET /servers?status=all.
func (p *WebdockProvider) TestConnection(ctx context.Context) (ConnectionTestResult, error) {
	start := time.Now()
	status, body, err := p.client.doJSON(ctx, http.MethodGet, "/servers?status=all", nil)
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		return failedConnectionResult(latencyMs, p.parseAPIError(status, body), p.apiToken)
	}

	servers, err := decodeWebdockServersList(body, p.apiToken)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}

	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Webdock API reachable",
		AccountHint: sanitizeTestMessage(formatServerCountHint(len(servers)), 128, p.apiToken),
	}, nil
}

// ListServers lists all servers in the Webdock account via GET /servers?status=all (deterministically sorted, capped at 200).
func (p *WebdockProvider) ListServers(ctx context.Context) ([]CloudServer, error) {
	status, body, err := p.client.doJSON(ctx, http.MethodGet, "/servers?status=all", nil)
	if err != nil {
		return nil, sanitizeErrorPreservingSentinels(err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		return nil, p.parseAPIError(status, body)
	}

	rawServers, err := decodeWebdockServersList(body, p.apiToken)
	if err != nil {
		return nil, err
	}

	slices.SortFunc(rawServers, func(a, b webdockServer) int {
		return cmp.Compare(strings.TrimSpace(a.Slug), strings.TrimSpace(b.Slug))
	})

	limit := min(len(rawServers), maxWebdockDiscoveryServers)
	servers := make([]CloudServer, 0, limit)
	for i := range rawServers[:limit] {
		srv := toWebdockCloudServer(&rawServers[i])
		if _, err := validateWebdockSlug(srv.ID); err != nil {
			return nil, fmt.Errorf("webdock invalid server in list: %w", err)
		}
		if err := validateCloudServer(&srv, p.apiToken); err != nil {
			return nil, fmt.Errorf("webdock invalid server in list: %w", sanitizeErrorPreservingSentinels(err, p.apiToken))
		}
		servers = append(servers, srv)
	}
	return servers, nil
}

// GetServer fetches live status and public network metadata for a single Webdock server via GET /servers/{slug}.
func (p *WebdockProvider) GetServer(ctx context.Context, serverID string) (*CloudServer, error) {
	slug, err := validateWebdockSlug(serverID)
	if err != nil {
		return nil, err
	}

	path := "/servers/" + url.PathEscape(slug)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, sanitizeErrorPreservingSentinels(err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		return nil, p.parseAPIError(status, body)
	}

	var raw webdockServer
	if err := decodeExternalJSON(body, &raw); err != nil {
		return nil, fmt.Errorf("webdock decode server response: %w", sanitizeError(err, p.apiToken))
	}

	srv := toWebdockCloudServer(&raw)
	if _, err := validateWebdockSlug(srv.ID); err != nil {
		return nil, fmt.Errorf("webdock invalid server %q response: %w", slug, err)
	}
	if err := validateCloudServer(&srv, p.apiToken); err != nil {
		return nil, fmt.Errorf("webdock invalid server %q response: %w", slug, sanitizeErrorPreservingSentinels(err, p.apiToken))
	}
	return &srv, nil
}

// RebootServer triggers a Webdock server reboot via POST /servers/{slug}/actions/reboot
// and polls GET /events?callbackId=... until all callback events finish.
func (p *WebdockProvider) RebootServer(ctx context.Context, req RebootServerRequest) (RebootServerResult, error) {
	slug, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return RebootServerResult{}, err
	}

	path := "/servers/" + url.PathEscape(slug) + "/actions/reboot"
	status, headers, body, err := p.client.doJSONWithHeaders(ctx, http.MethodPost, path, nil)
	if err != nil {
		return RebootServerResult{ServerID: slug}, sanitizeErrorPreservingSentinels(err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		return RebootServerResult{ServerID: slug}, p.parseAPIError(status, body)
	}

	callbackID := strings.TrimSpace(headers.Get("X-Callback-ID"))
	if callbackID == "" {
		return RebootServerResult{ServerID: slug}, fmt.Errorf("webdock reboot %q: missing X-Callback-ID header in response", slug)
	}
	if hasControlChars(callbackID) || len(callbackID) > maxWebdockCallbackIDLen {
		return RebootServerResult{ServerID: slug}, fmt.Errorf("webdock reboot %q: invalid X-Callback-ID header in response", slug)
	}
	safeCallbackID := sanitizeString(callbackID, p.apiToken)

	if err := p.waitEvent(ctx, callbackID, "reboot"); err != nil {
		return RebootServerResult{
			ServerID: slug,
			ActionID: safeCallbackID,
		}, err
	}

	return RebootServerResult{
		ServerID: slug,
		ActionID: safeCallbackID,
		Status:   "finished",
		Rebooted: true,
	}, nil
}

func (p *WebdockProvider) actionWaitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := p.actionTimeout
	if timeout <= 0 {
		timeout = defaultWebdockActionTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

func (p *WebdockProvider) waitEvent(ctx context.Context, callbackID, actionName string) error {
	actionCtx, cancel := p.actionWaitContext(ctx)
	defer cancel()

	safeID := sanitizeString(callbackID, p.apiToken)
	for {
		timer := time.NewTimer(p.pollInterval)
		select {
		case <-actionCtx.Done():
			timer.Stop()
			return fmt.Errorf("webdock %s callback %s: %w", actionName, safeID, actionCtx.Err())
		case <-timer.C:
		}
		done, err := p.pollEventOnce(actionCtx, callbackID, actionName)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

func parseWebdockTotalCount(headers http.Header) (int, bool) {
	if headers == nil {
		return 0, false
	}
	raw := strings.TrimSpace(headers.Get("X-Total-Count"))
	if raw == "" {
		return 0, false
	}
	total, err := strconv.Atoi(raw)
	if err != nil || total < 0 {
		return 0, false
	}
	return total, true
}

func (p *WebdockProvider) pollEventOnce(ctx context.Context, callbackID, actionName string) (bool, error) {
	allEvents := make([]webdockEvent, 0, webdockEventsPerPage)
	var incompleteErr error
	safeID := sanitizeString(callbackID, p.apiToken)
	for page := 1; page <= maxWebdockEventPages; page++ {
		events, totalCount, hasTotal, err := p.fetchEventsPage(ctx, callbackID, page)
		if err != nil {
			return false, err
		}
		allEvents = append(allEvents, events...)
		if hasTotal {
			if len(allEvents) >= totalCount {
				break
			}
			if len(events) == 0 {
				incompleteErr = fmt.Errorf("webdock %s callback %s incomplete event stream (%d of %d)", actionName, safeID, len(allEvents), totalCount)
				break
			}
			if page == maxWebdockEventPages {
				incompleteErr = fmt.Errorf("webdock %s callback %s exceeded %d event pages (%d of %d)", actionName, safeID, maxWebdockEventPages, len(allEvents), totalCount)
			}
			continue
		}
		if len(events) < webdockEventsPerPage {
			break
		}
		if page == maxWebdockEventPages {
			incompleteErr = fmt.Errorf("webdock %s callback %s exceeded %d event pages", actionName, safeID, maxWebdockEventPages)
		}
	}
	done, err := evaluateWebdockEvents(callbackID, allEvents, actionName, p.apiToken)
	if err != nil {
		return false, err
	}
	if incompleteErr != nil {
		return false, incompleteErr
	}
	return done, nil
}

func (p *WebdockProvider) fetchEventsPage(ctx context.Context, callbackID string, page int) ([]webdockEvent, int, bool, error) {
	q := url.Values{}
	q.Set("callbackId", callbackID)
	q.Set("page", strconv.Itoa(page))
	q.Set("per_page", strconv.Itoa(webdockEventsPerPage))

	status, headers, body, err := p.client.doJSONWithHeaders(ctx, http.MethodGet, "/events?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, false, sanitizeErrorPreservingSentinels(err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		return nil, 0, false, p.parseAPIError(status, body)
	}
	events, err := decodeWebdockEventsList(body, p.apiToken)
	if err != nil {
		return nil, 0, false, err
	}
	totalCount, hasTotal := parseWebdockTotalCount(headers)
	return events, totalCount, hasTotal, nil
}

func evaluateWebdockEvents(callbackID string, events []webdockEvent, actionName string, secrets ...string) (bool, error) {
	safeID := sanitizeString(callbackID, secrets...)
	matched := 0
	allFinished := true
	for _, ev := range events {
		if evCB := decodeFlexibleID(ev.CallbackID); evCB != "" && evCB != callbackID {
			continue
		}
		matched++
		norm := strings.ToLower(strings.TrimSpace(ev.Status))
		switch norm {
		case "finished":
		case "error", "failed":
			msg := sanitizeTestMessage(ev.Message, maxWebdockErrorMessageRunes, secrets...)
			if msg != "" {
				return false, fmt.Errorf("webdock %s callback %s failed: %s", actionName, safeID, msg)
			}
			return false, fmt.Errorf("webdock %s callback %s failed", actionName, safeID)
		case "", "waiting", "working", "pending", "running":
			allFinished = false
		default:
			return false, fmt.Errorf("webdock %s callback %s unexpected status %q", actionName, safeID, sanitizeString(ev.Status, secrets...))
		}
	}
	if matched == 0 {
		return false, nil
	}
	return allFinished, nil
}
