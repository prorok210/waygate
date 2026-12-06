package ipmgmt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DefaultSprintboxBaseURL is the default REST API base URL for cp.sprintbox.ru.
const DefaultSprintboxBaseURL = "https://cp.sprintbox.ru/api/v1"

// SprintboxEndpoints defines the REST path templates used by SprintboxProvider.
//
// Because cp.sprintbox.ru exposes account-specific API paths that may evolve
// across API revisions, every endpoint path can be overridden either via
// WithSprintboxEndpoints or via encrypted provider config keys:
//   - endpoint_list_ips     (default: "/vds/{server_id}/ips")
//   - endpoint_allocate_ip  (default: "/vds/{server_id}/ips")
//   - endpoint_attach_ip    (default: "/vds/{server_id}/ips/{ip_id}/attach")
//   - endpoint_detach_ip    (default: "/vds/{server_id}/ips/{ip_id}/detach")
//   - endpoint_release_ip   (default: "/vds/{server_id}/ips/{ip_id}")
//
// Supported placeholders are "{server_id}" and "{ip_id}". All custom templates
// are validated fail-closed (must start with "/", must not contain "..",
// schemes, queries, or control characters).
type SprintboxEndpoints struct {
	ListIPs    string
	AllocateIP string
	AttachIP   string
	DetachIP   string
	ReleaseIP  string
}

// DefaultSprintboxEndpoints returns the default cp.sprintbox.ru endpoint path templates.
func DefaultSprintboxEndpoints() SprintboxEndpoints {
	return SprintboxEndpoints{
		ListIPs:    "/vds/{server_id}/ips",
		AllocateIP: "/vds/{server_id}/ips",
		AttachIP:   "/vds/{server_id}/ips/{ip_id}/attach",
		DetachIP:   "/vds/{server_id}/ips/{ip_id}/detach",
		ReleaseIP:  "/vds/{server_id}/ips/{ip_id}",
	}
}

// SprintboxIP represents a public IP resource managed on a Sprintbox VDS.
type SprintboxIP struct {
	ID       string `json:"id"`
	IP       string `json:"ip"`
	Family   string `json:"family"`
	Attached bool   `json:"attached"`
	Primary  bool   `json:"primary"`
	ServerID string `json:"server_id,omitempty"`
}

var sprintboxAllowedKeys = map[string]struct{}{
	"api_token":            {},
	"server_id":            {},
	"vds_id":               {},
	"auth_scheme":          {},
	"base_url":             {},
	"endpoint_list_ips":    {},
	"endpoint_allocate_ip": {},
	"endpoint_attach_ip":   {},
	"endpoint_detach_ip":   {},
	"endpoint_release_ip":  {},
}

// SprintboxProvider implements IPProvider, ConnectionTester, and typed VDS IP management methods
// for the cp.sprintbox.ru REST API.
type SprintboxProvider struct {
	client     *apiClient
	apiToken   string
	baseURL    string
	serverID   string
	authScheme string
	endpoints  SprintboxEndpoints
}

var (
	_ IPProvider       = (*SprintboxProvider)(nil)
	_ ConnectionTester = (*SprintboxProvider)(nil)
)

func newSprintboxProvider(cfg map[string]string, opts providerOptions) (*SprintboxProvider, error) {
	p := &SprintboxProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	token, err := validateAPIToken(cfg["api_token"])
	if err != nil {
		return nil, err
	}
	serverID, err := resolveSprintboxServerConfig(cfg)
	if err != nil {
		return nil, err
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

	authScheme := strings.TrimSpace(cfg["auth_scheme"])
	if authScheme == "" {
		authScheme = "Bearer"
	}

	endpoints, err := resolveSprintboxEndpoints(cfg, opts.sprintboxEndpoints)
	if err != nil {
		return nil, err
	}

	p.client = newAPIClient(baseURL, authScheme+" "+token, []string{token}, opts)
	p.apiToken = token
	p.baseURL = baseURL
	p.serverID = serverID
	p.authScheme = authScheme
	p.endpoints = endpoints
	return p, nil
}

// Kind returns "sprintbox".
func (p *SprintboxProvider) Kind() string {
	return ProviderKindSprintbox
}

// Capabilities advertises automated IP allocation without DNS management.
func (p *SprintboxProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:    true,
		CanManageDNS:     false,
		RequiresManualIP: false,
		CanRotateIP:      false,
		CanRebootServer:  false,
		RotationFlow:     nil,
	}
}

// ValidateConfig validates Sprintbox provider configuration fail-closed.
func (p *SprintboxProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, sprintboxAllowedKeys); err != nil {
		return err
	}
	if _, err := validateAPIToken(cfg["api_token"]); err != nil {
		return err
	}
	if _, err := resolveSprintboxServerConfig(cfg); err != nil {
		return err
	}
	if scheme := strings.TrimSpace(cfg["auth_scheme"]); scheme != "" && scheme != "Bearer" && scheme != "Token" {
		return fmt.Errorf("%w: sprintbox auth_scheme must be Bearer or Token", ErrInvalidConfig)
	}
	if rawURL := strings.TrimSpace(cfg["base_url"]); rawURL != "" {
		if _, err := ValidateBaseURL(rawURL, false); err != nil {
			return err
		}
	}
	if _, err := resolveSprintboxEndpoints(cfg, nil); err != nil {
		return err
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

func resolveSprintboxServerConfig(cfg map[string]string) (string, error) {
	srv := strings.TrimSpace(cfg["server_id"])
	vds := strings.TrimSpace(cfg["vds_id"])
	if srv != "" && vds != "" && srv != vds {
		return "", fmt.Errorf("%w: conflicting server_id and vds_id values", ErrInvalidConfig)
	}
	chosen := srv
	if chosen == "" {
		chosen = vds
	}
	if chosen == "" {
		return "", nil
	}
	return validateSafePathID(chosen, "server_id")
}

func resolveSprintboxEndpoints(cfg map[string]string, opt *SprintboxEndpoints) (SprintboxEndpoints, error) {
	ep := DefaultSprintboxEndpoints()
	applyIfNonEmpty := func(dst *string, val string) {
		if t := strings.TrimSpace(val); t != "" {
			*dst = t
		}
	}
	if cfg != nil {
		applyIfNonEmpty(&ep.ListIPs, cfg["endpoint_list_ips"])
		applyIfNonEmpty(&ep.AllocateIP, cfg["endpoint_allocate_ip"])
		applyIfNonEmpty(&ep.AttachIP, cfg["endpoint_attach_ip"])
		applyIfNonEmpty(&ep.DetachIP, cfg["endpoint_detach_ip"])
		applyIfNonEmpty(&ep.ReleaseIP, cfg["endpoint_release_ip"])
	}
	if opt != nil {
		applyIfNonEmpty(&ep.ListIPs, opt.ListIPs)
		applyIfNonEmpty(&ep.AllocateIP, opt.AllocateIP)
		applyIfNonEmpty(&ep.AttachIP, opt.AttachIP)
		applyIfNonEmpty(&ep.DetachIP, opt.DetachIP)
		applyIfNonEmpty(&ep.ReleaseIP, opt.ReleaseIP)
	}

	checks := []struct {
		name string
		path string
	}{
		{"endpoint_list_ips", ep.ListIPs},
		{"endpoint_allocate_ip", ep.AllocateIP},
		{"endpoint_attach_ip", ep.AttachIP},
		{"endpoint_detach_ip", ep.DetachIP},
		{"endpoint_release_ip", ep.ReleaseIP},
	}
	for _, c := range checks {
		if err := validateEndpointTemplate(c.path, c.name); err != nil {
			return SprintboxEndpoints{}, err
		}
	}
	return ep, nil
}

func validateEndpointTemplate(tmpl, field string) error {
	if !strings.HasPrefix(tmpl, "/") {
		return fmt.Errorf("%w: %s must start with '/'", ErrInvalidConfig, field)
	}
	if hasDisallowedEndpointSequence(tmpl) {
		return fmt.Errorf("%w: %s contains disallowed path sequence", ErrInvalidConfig, field)
	}
	if err := validateEndpointTemplateChars(tmpl, field); err != nil {
		return err
	}
	if hasDotPathSegment(tmpl) {
		return fmt.Errorf("%w: %s contains dot path segment", ErrInvalidConfig, field)
	}
	return nil
}

func hasDisallowedEndpointSequence(tmpl string) bool {
	return strings.Contains(tmpl, "..") ||
		strings.Contains(tmpl, "//") ||
		strings.Contains(tmpl, "%") ||
		strings.Contains(tmpl, "\\")
}

func validateEndpointTemplateChars(tmpl, field string) error {
	for i := 0; i < len(tmpl); {
		switch tmpl[i] {
		case '{':
			step, ok := matchEndpointPlaceholder(tmpl[i:])
			if !ok {
				return fmt.Errorf("%w: %s contains unsupported placeholder", ErrInvalidConfig, field)
			}
			i += step
		case '}':
			return fmt.Errorf("%w: %s contains unmatched '}'", ErrInvalidConfig, field)
		default:
			if !isAllowedEndpointTemplateChar(tmpl[i]) {
				return fmt.Errorf("%w: %s contains disallowed character %q", ErrInvalidConfig, field, tmpl[i])
			}
			i++
		}
	}
	return nil
}

func matchEndpointPlaceholder(rest string) (int, bool) {
	const (
		phServerID = "{server_id}"
		phIPID     = "{ip_id}"
	)
	if strings.HasPrefix(rest, phServerID) {
		return len(phServerID), true
	}
	if strings.HasPrefix(rest, phIPID) {
		return len(phIPID), true
	}
	return 0, false
}

func isAllowedEndpointTemplateChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '/' || c == '.' || c == '_' || c == '-'
}

func hasDotPathSegment(tmpl string) bool {
	for _, seg := range strings.Split(tmpl[1:], "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

func (p *SprintboxProvider) expandPath(tmpl, serverID, ipID string) (string, error) {
	path := tmpl
	if strings.Contains(path, "{server_id}") {
		sid, err := p.resolveServerID(serverID)
		if err != nil {
			return "", err
		}
		path = strings.ReplaceAll(path, "{server_id}", sid)
	}
	if strings.Contains(path, "{ip_id}") {
		iid, err := validateSafePathID(ipID, "ip_id")
		if err != nil {
			return "", err
		}
		path = strings.ReplaceAll(path, "{ip_id}", iid)
	}
	return path, nil
}

func (p *SprintboxProvider) resolveServerID(override string) (string, error) {
	trimmed := strings.TrimSpace(override)
	if trimmed == "" {
		if p.serverID == "" {
			return "", fmt.Errorf("%w: sprintbox requires server_id", ErrInvalidConfig)
		}
		return p.serverID, nil
	}
	return validateSafePathID(trimmed, "server_id")
}

type sprintboxErrorEnvelope struct {
	Code    string `json:"code"`
	Error   any    `json:"error"`
	Message string `json:"message"`
}

func (p *SprintboxProvider) parseAPIError(status int, body []byte) (string, error) {
	var env sprintboxErrorEnvelope
	if len(body) > 0 && decodeExternalJSON(body, &env) == nil {
		code := sanitizeString(env.Code, p.apiToken)
		msg := sanitizeString(env.Message, p.apiToken)
		switch e := env.Error.(type) {
		case string:
			if msg == "" {
				msg = sanitizeString(e, p.apiToken)
			}
		case map[string]any:
			if c, ok := e["code"].(string); ok && code == "" {
				code = sanitizeString(c, p.apiToken)
			}
			if m, ok := e["message"].(string); ok && msg == "" {
				msg = sanitizeString(m, p.apiToken)
			}
		}
		if status == http.StatusNotFound || code == "not_found" {
			return code, fmt.Errorf("%w: sprintbox HTTP %d (%s): %s", ErrNotFound, status, code, msg)
		}
		if msg != "" || code != "" {
			return code, fmt.Errorf("sprintbox API error HTTP %d (%s): %s", status, code, msg)
		}
	}
	if status == http.StatusNotFound {
		return "not_found", fmt.Errorf("%w: sprintbox HTTP %d", ErrNotFound, status)
	}
	return "", fmt.Errorf("sprintbox API error HTTP %d", status)
}

type sprintboxIPWire struct {
	ID       json.RawMessage `json:"id"`
	IP       string          `json:"ip"`
	Address  string          `json:"address"`
	Family   string          `json:"family"`
	Type     string          `json:"type"`
	Attached bool            `json:"attached"`
	Assigned bool            `json:"assigned"`
	Primary  bool            `json:"primary"`
	ServerID json.RawMessage `json:"server_id"`
	VDSID    json.RawMessage `json:"vds_id"`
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

func (w sprintboxIPWire) toSprintboxIP(expectedFamily string) (SprintboxIP, error) {
	id, err := validateSafePathID(decodeFlexibleID(w.ID), "ip_id")
	if err != nil {
		return SprintboxIP{}, err
	}
	rawIP := strings.TrimSpace(w.IP)
	if rawIP == "" {
		rawIP = strings.TrimSpace(w.Address)
	}
	fam := strings.ToLower(strings.TrimSpace(w.Family))
	if fam == "" {
		fam = strings.ToLower(strings.TrimSpace(w.Type))
	}
	if expectedFamily != "" {
		fam = expectedFamily
	}

	var normIP string
	if fam != "" {
		normIP, err = normalizeProviderIP(rawIP, fam)
		if err != nil {
			return SprintboxIP{}, err
		}
	} else {
		addr, detectedFam, err := ValidatePublicIP(rawIP)
		if err != nil {
			return SprintboxIP{}, err
		}
		normIP = addr.String()
		fam = detectedFam
	}

	srvID := decodeFlexibleID(w.ServerID)
	if srvID == "" {
		srvID = decodeFlexibleID(w.VDSID)
	}
	return SprintboxIP{
		ID:       id,
		IP:       normIP,
		Family:   fam,
		Attached: w.Attached || w.Assigned,
		Primary:  w.Primary,
		ServerID: srvID,
	}, nil
}

// ListIPs returns all public IPv4/IPv6 addresses associated with the Sprintbox VDS.
func (p *SprintboxProvider) ListIPs(ctx context.Context, serverID string) ([]SprintboxIP, error) {
	sid, err := p.resolveServerID(serverID)
	if err != nil {
		return nil, err
	}
	path, err := p.expandPath(p.endpoints.ListIPs, sid, "")
	if err != nil {
		return nil, err
	}
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return nil, apiErr
	}

	var env struct {
		IPs  []sprintboxIPWire `json:"ips"`
		Data []sprintboxIPWire `json:"data"`
	}
	var rawList []sprintboxIPWire
	if err := decodeExternalJSON(body, &env); err == nil && (env.IPs != nil || env.Data != nil) {
		if env.IPs != nil {
			rawList = env.IPs
		} else {
			rawList = env.Data
		}
	} else {
		if err := decodeExternalJSON(body, &rawList); err != nil {
			return nil, fmt.Errorf("sprintbox decode list_ips response: %w", sanitizeError(err, p.apiToken))
		}
	}

	out := make([]SprintboxIP, 0, len(rawList))
	for _, w := range rawList {
		item, err := w.toSprintboxIP("")
		if err != nil {
			return nil, fmt.Errorf("sprintbox list_ips: %w", err)
		}
		out = append(out, item)
	}
	return out, nil
}

// AllocateIP requests a new public IPv4 or IPv6 address from cp.sprintbox.ru.
func (p *SprintboxProvider) AllocateIP(ctx context.Context, req AllocateRequest) (*AllocatedIP, error) {
	if err := ValidateFamily(req.Family); err != nil {
		return nil, err
	}
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return nil, err
	}
	path, err := p.expandPath(p.endpoints.AllocateIP, serverID, "")
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"family":    req.Family,
		"server_id": serverID,
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		payload["label"] = name
	}

	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return nil, apiErr
	}

	wire, err := p.decodeSprintboxIPWire(body)
	if err != nil {
		return nil, err
	}

	item, err := wire.toSprintboxIP(req.Family)
	if err != nil {
		return nil, fmt.Errorf("sprintbox allocate_ip: %w", err)
	}
	srv := item.ServerID
	if srv == "" && item.Attached {
		srv = serverID
	}
	return &AllocatedIP{
		ID:       item.ID,
		IP:       item.IP,
		Family:   item.Family,
		Assigned: item.Attached,
		ServerID: srv,
	}, nil
}

func (p *SprintboxProvider) decodeSprintboxIPWire(body []byte) (sprintboxIPWire, error) {
	var env struct {
		IP   *sprintboxIPWire `json:"ip"`
		Data *sprintboxIPWire `json:"data"`
	}
	if err := decodeExternalJSON(body, &env); err == nil && (env.IP != nil || env.Data != nil) {
		if env.IP != nil {
			return *env.IP, nil
		}
		return *env.Data, nil
	}
	var wire sprintboxIPWire
	if err := decodeExternalJSON(body, &wire); err != nil {
		return sprintboxIPWire{}, fmt.Errorf("sprintbox decode allocate_ip response: %w", sanitizeError(err, p.apiToken))
	}
	return wire, nil
}

// AssignIP attaches an allocated Sprintbox IP to the target VDS/server.
func (p *SprintboxProvider) AssignIP(ctx context.Context, req AssignRequest) error {
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return err
	}
	ipID, err := validateSafePathID(req.IPID, "ip_id")
	if err != nil {
		return err
	}
	path, err := p.expandPath(p.endpoints.AttachIP, serverID, ipID)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"server_id": serverID,
		"ip_id":     ipID,
	}
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	return nil
}

// DetachIP detaches an IP address from a Sprintbox VDS without deleting it.
func (p *SprintboxProvider) DetachIP(ctx context.Context, serverID, ipID string) error {
	sid, err := p.resolveServerID(serverID)
	if err != nil {
		return err
	}
	iid, err := validateSafePathID(ipID, "ip_id")
	if err != nil {
		return err
	}
	path, err := p.expandPath(p.endpoints.DetachIP, sid, iid)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"server_id": sid,
		"ip_id":     iid,
	}
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	return nil
}

// ReleaseIP detaches (if attached) and deletes an allocated IP from Sprintbox.
func (p *SprintboxProvider) ReleaseIP(ctx context.Context, ipID string) error {
	sid, err := p.resolveServerID("")
	if err != nil {
		return err
	}
	iid, err := validateSafePathID(ipID, "ip_id")
	if err != nil {
		return err
	}
	detachPath, err := p.expandPath(p.endpoints.DetachIP, sid, iid)
	if err != nil {
		return err
	}
	status, body, err := p.client.doJSON(ctx, http.MethodPost, detachPath, map[string]any{
		"server_id": sid,
		"ip_id":     iid,
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		code, apiErr := p.parseAPIError(status, body)
		if code != "not_attached" && code != "already_detached" {
			return apiErr
		}
	}

	releasePath, err := p.expandPath(p.endpoints.ReleaseIP, sid, iid)
	if err != nil {
		return err
	}
	status, body, err = p.client.doJSON(ctx, http.MethodDelete, releasePath, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	return nil
}

// TestConnection verifies Sprintbox API reachability and credentials.
// When server_id is configured, it queries the configured ListIPs endpoint;
// otherwise it queries GET /vds at the account level.
func (p *SprintboxProvider) TestConnection(ctx context.Context) (ConnectionTestResult, error) {
	path := "/vds"
	if p.serverID != "" {
		var err error
		path, err = p.expandPath(p.endpoints.ListIPs, p.serverID, "")
		if err != nil {
			return failedConnectionResult(0, err, p.apiToken)
		}
	}

	start := time.Now()
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return failedConnectionResult(latencyMs, apiErr, p.apiToken)
	}

	hint, err := p.parseSprintboxTestHint(body)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}
	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Sprintbox API reachable",
		AccountHint: sanitizeTestMessage(hint, 128, p.apiToken),
	}, nil
}

func (p *SprintboxProvider) parseSprintboxTestHint(body []byte) (string, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		if p.serverID != "" {
			return "server " + p.serverID, nil
		}
		return "", nil
	}
	if p.serverID != "" {
		return p.parseSprintboxServerIPHint(trimmed)
	}
	return p.parseSprintboxVDSListHint(trimmed)
}

func (p *SprintboxProvider) parseSprintboxServerIPHint(trimmed []byte) (string, error) {
	var env struct {
		IPs  []json.RawMessage `json:"ips"`
		Data []json.RawMessage `json:"data"`
	}
	if err := decodeExternalJSON(trimmed, &env); err == nil {
		switch {
		case env.IPs != nil:
			return fmt.Sprintf("server %s (%d IPs)", p.serverID, len(env.IPs)), nil
		case env.Data != nil:
			return fmt.Sprintf("server %s (%d IPs)", p.serverID, len(env.Data)), nil
		default:
			return "server " + p.serverID, nil
		}
	}
	var list []json.RawMessage
	if err := decodeExternalJSON(trimmed, &list); err != nil {
		return "", fmt.Errorf("sprintbox decode test response: %w", sanitizeError(err, p.apiToken))
	}
	return fmt.Sprintf("server %s (%d IPs)", p.serverID, len(list)), nil
}

func (p *SprintboxProvider) parseSprintboxVDSListHint(trimmed []byte) (string, error) {
	var env struct {
		VDS     []json.RawMessage `json:"vds"`
		Servers []json.RawMessage `json:"servers"`
		Data    []json.RawMessage `json:"data"`
	}
	if err := decodeExternalJSON(trimmed, &env); err == nil {
		switch {
		case env.VDS != nil:
			return formatServerCountHint(len(env.VDS)), nil
		case env.Servers != nil:
			return formatServerCountHint(len(env.Servers)), nil
		case env.Data != nil:
			return formatServerCountHint(len(env.Data)), nil
		default:
			return "", nil
		}
	}
	var list []json.RawMessage
	if err := decodeExternalJSON(trimmed, &list); err != nil {
		return "", fmt.Errorf("sprintbox decode vds response: %w", sanitizeError(err, p.apiToken))
	}
	return formatServerCountHint(len(list)), nil
}
