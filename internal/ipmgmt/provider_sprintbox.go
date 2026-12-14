package ipmgmt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	// DefaultSprintboxBaseURL is the official Sprintbox API base URL.
	DefaultSprintboxBaseURL = "https://api.from.sh/sprintbox"

	defaultSprintboxPollInterval  = 2 * time.Second
	defaultSprintboxActionTimeout = 2 * time.Minute
	maxSprintboxDiscoveryServers  = 200

	sprintboxErrBoxNotFound  = "41006"
	sprintboxErrDoesNotExist = "35003"
)

var sprintboxAllowedKeys = map[string]struct{}{
	"auth_login": {},
	"auth_key":   {},
	"base_url":   {},
	"server_id":  {},
}

var sprintboxLegacyKeys = []string{
	"api_token",
	"vds_id",
	"auth_scheme",
	"endpoint_list_ips",
	"endpoint_allocate_ip",
	"endpoint_attach_ip",
	"endpoint_detach_ip",
	"endpoint_release_ip",
}

// SprintboxLegacyConfigKeys returns deprecated config keys from the legacy
// cp.sprintbox.ru adapter so callers can clean them up when migrating stored configs.
func SprintboxLegacyConfigKeys() []string {
	return slices.Clone(sprintboxLegacyKeys)
}

// SprintboxProvider implements Provider, ConnectionTester, ServerDiscoverer,
// and ServerRebooter for the official Sprintbox API (https://api.from.sh/sprintbox).
type SprintboxProvider struct {
	client        *apiClient
	authLogin     string
	authKey       string
	baseURL       string
	serverID      string
	pollInterval  time.Duration
	actionTimeout time.Duration
}

var (
	_ Provider         = (*SprintboxProvider)(nil)
	_ ConnectionTester = (*SprintboxProvider)(nil)
	_ ServerDiscoverer = (*SprintboxProvider)(nil)
	_ ServerRebooter   = (*SprintboxProvider)(nil)
)

func newSprintboxProvider(cfg map[string]string, opts providerOptions) (*SprintboxProvider, error) {
	p := &SprintboxProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	authLogin, err := validateSprintboxCredential(cfg["auth_login"], "auth_login")
	if err != nil {
		return nil, err
	}
	authKey, err := validateSprintboxCredential(cfg["auth_key"], "auth_key")
	if err != nil {
		return nil, err
	}

	var serverID string
	if rawSrv := strings.TrimSpace(cfg["server_id"]); rawSrv != "" {
		serverID, err = validateSafePathID(rawSrv, "server_id")
		if err != nil {
			return nil, err
		}
	}

	baseURL := DefaultSprintboxBaseURL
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
		pollInterval = defaultSprintboxPollInterval
	}
	actionTimeout := opts.actionTimeout
	if actionTimeout <= 0 {
		actionTimeout = defaultSprintboxActionTimeout
	}

	p.client = newAPIClient(baseURL, "", []string{authKey}, opts)
	p.authLogin = authLogin
	p.authKey = authKey
	p.baseURL = baseURL
	p.serverID = serverID
	p.pollInterval = pollInterval
	p.actionTimeout = actionTimeout
	return p, nil
}

// Kind returns "sprintbox".
func (p *SprintboxProvider) Kind() string {
	return ProviderKindSprintbox
}

// Capabilities advertises VM discovery and reboot with manual IP updates.
func (p *SprintboxProvider) Capabilities() Capabilities {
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

// ValidateConfig validates Sprintbox provider configuration fail-closed.
func (p *SprintboxProvider) ValidateConfig(cfg map[string]string) error {
	hasLogin := strings.TrimSpace(cfg["auth_login"]) != ""
	hasKey := strings.TrimSpace(cfg["auth_key"]) != ""
	if (!hasLogin || !hasKey) && hasSprintboxLegacyKeys(cfg) {
		return fmt.Errorf(
			"%w: sprintbox now uses the official API and requires auth_login and auth_key; update credentials in provider settings",
			ErrInvalidConfig,
		)
	}
	if err := validateAllowedConfigKeys(cfg, sprintboxAllowedKeys); err != nil {
		return err
	}
	if _, err := validateSprintboxCredential(cfg["auth_login"], "auth_login"); err != nil {
		return err
	}
	if _, err := validateSprintboxCredential(cfg["auth_key"], "auth_key"); err != nil {
		return err
	}
	if rawSrv := strings.TrimSpace(cfg["server_id"]); rawSrv != "" {
		if _, err := validateSafePathID(rawSrv, "server_id"); err != nil {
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
func (p *SprintboxProvider) String() string {
	return fmt.Sprintf("sprintboxProvider{baseURL=%q, serverID=%q}", p.baseURL, p.serverID)
}

// CloseIdleConnections releases any idle HTTP connections held by this provider.
func (p *SprintboxProvider) CloseIdleConnections() {
	if p != nil && p.client != nil {
		p.client.CloseIdleConnections()
	}
}

func hasSprintboxLegacyKeys(cfg map[string]string) bool {
	for _, key := range sprintboxLegacyKeys {
		if strings.TrimSpace(cfg[key]) != "" {
			return true
		}
	}
	return false
}

func validateSprintboxCredential(raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidConfig, field)
	}
	if len(trimmed) > 512 {
		return "", fmt.Errorf("%w: %s exceeds maximum length", ErrInvalidConfig, field)
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c <= 0x20 || c == 0x7f {
			return "", fmt.Errorf("%w: %s contains forbidden whitespace or control characters", ErrInvalidConfig, field)
		}
	}
	return trimmed, nil
}

func (p *SprintboxProvider) authHeaders() map[string]string {
	return map[string]string{
		"AUTH-LOGIN": p.authLogin,
		"AUTH-KEY":   p.authKey,
	}
}

func (p *SprintboxProvider) resolveServerID(override string) (string, error) {
	trimmed := strings.TrimSpace(override)
	if trimmed == "" {
		if p.serverID == "" {
			return "", fmt.Errorf("%w: sprintbox requires server_id (box_name)", ErrInvalidConfig)
		}
		return p.serverID, nil
	}
	return validateSafePathID(trimmed, "server_id")
}

type sprintboxAPIError struct {
	Code        json.RawMessage `json:"code"`
	Description string          `json:"description"`
	Message     string          `json:"message"`
}

type sprintboxEnvelope struct {
	Data  json.RawMessage    `json:"data"`
	Error *sprintboxAPIError `json:"error"`
}

type sprintboxService struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type sprintboxBox struct {
	Name             string             `json:"name"`
	Description      string             `json:"description"`
	Distributive     string             `json:"distributive"`
	Arch             string             `json:"arch"`
	CPUCount         int                `json:"cpu_count"`
	Memory           int                `json:"memory"`
	HDDQuota         int                `json:"hdd_quota"`
	HDDUsed          int                `json:"hdd_used"`
	StateID          int                `json:"state_id"`
	StateDescription string             `json:"state_description"`
	IPv4             []string           `json:"ipv4"`
	IPv6             []string           `json:"ipv6"`
	VNCPassword      string             `json:"vnc_password"` // decoded strictly to scrub from any errors; never stored or returned
	Services         []sprintboxService `json:"services"`
}

type sprintboxTaskData struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func decodeFlexibleID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return fmt.Sprintf("%d", n)
	}
	return ""
}

func (p *SprintboxProvider) responseSecrets(body []byte, extra ...string) []string {
	secrets := make([]string, 0, 2+len(extra))
	if p.authKey != "" {
		secrets = append(secrets, p.authKey)
	}
	secrets = append(secrets, extractSprintboxVNCPasswords(body)...)
	for _, s := range extra {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			secrets = append(secrets, trimmed)
		}
	}
	return secrets
}

func extractSprintboxVNCPasswords(body []byte) []string {
	if !bytes.Contains(body, []byte("vnc_password")) {
		return nil
	}
	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	var found []string
	collectJSONKeyStrings(parsed, "vnc_password", &found)
	return found
}

func collectJSONKeyStrings(node any, key string, out *[]string) {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			if k == key {
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					*out = append(*out, s)
				}
				continue
			}
			collectJSONKeyStrings(val, key, out)
		}
	case []any:
		for _, elem := range v {
			collectJSONKeyStrings(elem, key, out)
		}
	}
}

func (p *SprintboxProvider) parseAPIError(status int, apiErr *sprintboxAPIError, secrets []string) error {
	if apiErr != nil {
		code := sanitizeString(decodeFlexibleID(apiErr.Code), secrets...)
		msg := strings.TrimSpace(apiErr.Description)
		if msg == "" {
			msg = strings.TrimSpace(apiErr.Message)
		}
		msg = sanitizeString(msg, secrets...)
		if isSprintboxNotFound(status, code, msg) {
			return fmt.Errorf("%w: sprintbox API error HTTP %d (%s): %s", ErrNotFound, status, code, msg)
		}
		if code != "" || msg != "" {
			return fmt.Errorf("sprintbox API error HTTP %d (%s): %s", status, code, msg)
		}
	}
	if status == http.StatusNotFound {
		return fmt.Errorf("%w: sprintbox HTTP %d", ErrNotFound, status)
	}
	return fmt.Errorf("sprintbox API error HTTP %d", status)
}

func isSprintboxNotFound(status int, code, msg string) bool {
	if status == http.StatusNotFound || code == sprintboxErrBoxNotFound || code == sprintboxErrDoesNotExist {
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "box not found") || strings.Contains(lower, "does not exist")
}

func (p *SprintboxProvider) parseEnvelope(status int, body []byte, secrets []string) (json.RawMessage, error) {
	var env sprintboxEnvelope
	decErr := decodeExternalJSON(body, &env)
	if decErr == nil && env.Error != nil {
		return nil, p.parseAPIError(status, env.Error, secrets)
	}
	if status < 200 || status >= 300 {
		return nil, p.parseAPIError(status, nil, secrets)
	}
	if decErr != nil {
		return nil, fmt.Errorf("sprintbox decode response: %w", sanitizeError(decErr, secrets...))
	}
	return env.Data, nil
}

func decodeSprintboxBoxesMap(data json.RawMessage, secrets []string) (map[string]sprintboxBox, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("[]")) {
		return map[string]sprintboxBox{}, nil
	}
	var boxes map[string]sprintboxBox
	if err := decodeExternalJSON(trimmed, &boxes); err != nil {
		return nil, fmt.Errorf("sprintbox decode boxes/list response: %w", sanitizeError(err, secrets...))
	}
	if boxes == nil {
		return map[string]sprintboxBox{}, nil
	}
	return boxes, nil
}

func decodeSprintboxSingleBox(data json.RawMessage, requestedID string) (*sprintboxBox, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("[]")) || bytes.Equal(trimmed, []byte("{}")) {
		return nil, fmt.Errorf("%w: sprintbox box %q not found", ErrNotFound, requestedID)
	}
	var box sprintboxBox
	if err := decodeExternalJSON(trimmed, &box); err == nil && hasSprintboxBoxData(&box) {
		return &box, nil
	}
	var byName map[string]sprintboxBox
	if err := decodeExternalJSON(trimmed, &byName); err == nil {
		if matched, ok := byName[requestedID]; ok && hasSprintboxBoxData(&matched) {
			return &matched, nil
		}
		if len(byName) == 1 {
			for _, candidate := range byName {
				if hasSprintboxBoxData(&candidate) {
					cp := candidate
					return &cp, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("sprintbox decode box/show response: invalid box payload")
}

func hasSprintboxBoxData(box *sprintboxBox) bool {
	if box == nil {
		return false
	}
	return strings.TrimSpace(box.Name) != "" ||
		strings.TrimSpace(box.Description) != "" ||
		strings.TrimSpace(box.StateDescription) != "" ||
		len(box.IPv4) > 0 ||
		len(box.IPv6) > 0
}

func toSprintboxCloudServer(fallbackID string, box *sprintboxBox) CloudServer {
	if box == nil {
		return CloudServer{}
	}
	id := strings.TrimSpace(box.Name)
	if id == "" {
		id = strings.TrimSpace(fallbackID)
	}
	name := strings.TrimSpace(box.Description)
	if name == "" {
		name = id
	}
	return CloudServer{
		ID:         id,
		Name:       name,
		Status:     strings.ToLower(strings.TrimSpace(box.StateDescription)),
		ServerType: formatSprintboxServerType(box),
		PublicIPv4: firstPublicSprintboxIP(box.IPv4, FamilyIPv4),
		PublicIPv6: firstPublicSprintboxIP(box.IPv6, FamilyIPv6),
	}
}

func firstPublicSprintboxIP(addrs []string, family string) string {
	for _, raw := range addrs {
		// Sprintbox assigns prefix::/128 directly to the VM interface, so keep the
		// returned IPv6 host address verbatim instead of rewriting :: to ::1.
		norm, err := normalizeProviderIPPreserveAddr(raw, family)
		if err == nil && norm != "" {
			return norm
		}
	}
	return ""
}

func formatSprintboxServerType(box *sprintboxBox) string {
	if box == nil {
		return ""
	}
	for _, svc := range box.Services {
		if name := strings.TrimSpace(svc.Name); name != "" {
			return name
		}
	}
	switch {
	case box.CPUCount > 0 && box.Memory > 0:
		return fmt.Sprintf("%d vCPU / %d MB", box.CPUCount, box.Memory)
	case box.CPUCount > 0:
		return fmt.Sprintf("%d vCPU", box.CPUCount)
	case box.Memory > 0:
		return fmt.Sprintf("%d MB", box.Memory)
	default:
		return ""
	}
}

// TestConnection verifies official Sprintbox API reachability and AUTH-LOGIN/AUTH-KEY credentials via POST /boxes/list.
func (p *SprintboxProvider) TestConnection(ctx context.Context) (ConnectionTestResult, error) {
	start := time.Now()
	status, body, err := p.client.doForm(ctx, "/boxes/list", nil, p.authHeaders())
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	secrets := p.responseSecrets(body)
	if err != nil {
		return failedConnectionResult(latencyMs, err, secrets...)
	}

	data, err := p.parseEnvelope(status, body, secrets)
	if err != nil {
		return failedConnectionResult(latencyMs, err, secrets...)
	}

	boxes, err := decodeSprintboxBoxesMap(data, secrets)
	if err != nil {
		return failedConnectionResult(latencyMs, err, secrets...)
	}

	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Sprintbox API reachable",
		AccountHint: sanitizeTestMessage(formatServerCountHint(len(boxes)), 128, secrets...),
	}, nil
}

// ListServers lists all boxes in the Sprintbox account via POST /boxes/list (deterministically sorted, capped at 200).
func (p *SprintboxProvider) ListServers(ctx context.Context) ([]CloudServer, error) {
	status, body, err := p.client.doForm(ctx, "/boxes/list", nil, p.authHeaders())
	secrets := p.responseSecrets(body)
	if err != nil {
		return nil, sanitizeErrorPreservingSentinels(err, secrets...)
	}

	data, err := p.parseEnvelope(status, body, secrets)
	if err != nil {
		return nil, err
	}

	boxes, err := decodeSprintboxBoxesMap(data, secrets)
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(boxes))
	for k := range boxes {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	limit := min(len(keys), maxSprintboxDiscoveryServers)
	servers := make([]CloudServer, 0, limit)
	for _, k := range keys[:limit] {
		box := boxes[k]
		srv := toSprintboxCloudServer(k, &box)
		boxSecrets := p.responseSecrets(nil, box.VNCPassword)
		if err := validateCloudServer(&srv, boxSecrets...); err != nil {
			return nil, fmt.Errorf("sprintbox invalid server in list: %w", sanitizeErrorPreservingSentinels(err, secrets...))
		}
		servers = append(servers, srv)
	}
	return servers, nil
}

// GetServer fetches live status and public network metadata for a single Sprintbox box via POST /box/show.
func (p *SprintboxProvider) GetServer(ctx context.Context, serverID string) (*CloudServer, error) {
	boxName, err := validateSafePathID(serverID, "server_id")
	if err != nil {
		return nil, err
	}
	form := url.Values{"box_name": {boxName}}
	status, body, err := p.client.doForm(ctx, "/box/show", form, p.authHeaders())
	secrets := p.responseSecrets(body)
	if err != nil {
		return nil, sanitizeErrorPreservingSentinels(err, secrets...)
	}

	data, err := p.parseEnvelope(status, body, secrets)
	if err != nil {
		return nil, err
	}

	box, err := decodeSprintboxSingleBox(data, boxName)
	if err != nil {
		return nil, err
	}

	srv := toSprintboxCloudServer(boxName, box)
	boxSecrets := p.responseSecrets(nil, box.VNCPassword)
	if err := validateCloudServer(&srv, boxSecrets...); err != nil {
		return nil, fmt.Errorf("sprintbox invalid server %q response: %w", boxName, sanitizeErrorPreservingSentinels(err, secrets...))
	}
	return &srv, nil
}

// RebootServer restarts a Sprintbox box via POST /box/restart and polls POST /status/show until completion.
func (p *SprintboxProvider) RebootServer(ctx context.Context, req RebootServerRequest) (RebootServerResult, error) {
	boxName, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return RebootServerResult{}, err
	}

	form := url.Values{"box_name": {boxName}}
	status, body, err := p.client.doForm(ctx, "/box/restart", form, p.authHeaders())
	secrets := p.responseSecrets(body)
	if err != nil {
		return RebootServerResult{ServerID: boxName}, sanitizeErrorPreservingSentinels(err, secrets...)
	}

	data, err := p.parseEnvelope(status, body, secrets)
	if err != nil {
		return RebootServerResult{ServerID: boxName}, err
	}

	var task sprintboxTaskData
	if err := decodeExternalJSON(data, &task); err != nil {
		return RebootServerResult{ServerID: boxName}, fmt.Errorf("sprintbox decode box/restart response: %w", sanitizeError(err, secrets...))
	}
	taskID := strings.TrimSpace(task.ID)
	if taskID == "" {
		return RebootServerResult{ServerID: boxName}, fmt.Errorf("sprintbox restart %q: missing async task id in response", boxName)
	}

	if err := p.waitTask(ctx, taskID, strings.TrimSpace(task.Status), "restart"); err != nil {
		return RebootServerResult{
			ServerID: boxName,
			ActionID: taskID,
		}, err
	}

	return RebootServerResult{
		ServerID: boxName,
		ActionID: taskID,
		Status:   "finished",
		Rebooted: true,
	}, nil
}

func (p *SprintboxProvider) actionWaitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := p.actionTimeout
	if timeout <= 0 {
		timeout = defaultSprintboxActionTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

func (p *SprintboxProvider) waitTask(ctx context.Context, taskID, initialStatus, actionName string) error {
	done, err := evaluateSprintboxTaskStatus(taskID, initialStatus, actionName, p.authKey)
	if err != nil || done {
		return err
	}

	actionCtx, cancel := p.actionWaitContext(ctx)
	defer cancel()

	for {
		timer := time.NewTimer(p.pollInterval)
		select {
		case <-actionCtx.Done():
			timer.Stop()
			return fmt.Errorf("sprintbox %s task %s: %w", actionName, sanitizeString(taskID, p.authKey), actionCtx.Err())
		case <-timer.C:
		}
		done, err := p.pollTaskOnce(actionCtx, taskID, actionName)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

func (p *SprintboxProvider) pollTaskOnce(ctx context.Context, taskID, actionName string) (bool, error) {
	form := url.Values{"id": {taskID}}
	status, body, err := p.client.doForm(ctx, "/status/show", form, p.authHeaders())
	secrets := p.responseSecrets(body)
	if err != nil {
		return false, sanitizeErrorPreservingSentinels(err, secrets...)
	}

	data, err := p.parseEnvelope(status, body, secrets)
	if err != nil {
		return false, err
	}

	var task sprintboxTaskData
	if err := decodeExternalJSON(data, &task); err != nil {
		return false, fmt.Errorf("sprintbox decode status/show response: %w", sanitizeError(err, secrets...))
	}
	return evaluateSprintboxTaskStatus(taskID, task.Status, actionName, secrets...)
}

func evaluateSprintboxTaskStatus(taskID, rawStatus, actionName string, secrets ...string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(rawStatus))
	safeID := sanitizeString(taskID, secrets...)
	switch norm {
	case "finished":
		return true, nil
	case "error":
		return false, fmt.Errorf("sprintbox %s task %s failed", actionName, safeID)
	case "", "started":
		return false, nil
	default:
		return false, fmt.Errorf("sprintbox %s task %s unexpected status %q", actionName, safeID, sanitizeString(rawStatus, secrets...))
	}
}
