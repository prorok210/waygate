package ipmgmt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultHetznerBaseURL is the official Hetzner Cloud REST API v1 base URL.
	DefaultHetznerBaseURL = "https://api.hetzner.cloud/v1"

	// HetznerIPTypePrimary selects Hetzner Cloud Primary IPs (/primary_ips).
	HetznerIPTypePrimary = "primary"
	// HetznerIPTypeFloating selects Hetzner Cloud Floating IPs (/floating_ips).
	HetznerIPTypeFloating = "floating"

	defaultHetznerPollInterval  = 2 * time.Second
	defaultHetznerActionTimeout = 2 * time.Minute
	hetznerServersPerPage       = 50
	maxHetznerDiscoveryServers  = 200
)

// HetznerPrimaryRotationFlow returns the ordered human-readable steps executed
// by HetznerProvider.RotatePrimaryIP.
func HetznerPrimaryRotationFlow() []string {
	return []string{
		"Power off server",
		"Unassign old Primary IP",
		"Delete old Primary IP",
		"Create new Primary IP",
		"Assign new Primary IP",
		"Power on server",
	}
}

var hetznerAllowedKeys = map[string]struct{}{
	"api_token":     {},
	"ip_type":       {},
	"server_id":     {},
	"datacenter":    {},
	"home_location": {},
	"base_url":      {},
}

// HetznerProvider implements IPProvider, PrimaryIPRotator, ServerRebooter, and
// ServerDiscoverer for the Hetzner Cloud REST API v1 supporting both Primary IPs and Floating IPs.
type HetznerProvider struct {
	client        *apiClient
	apiToken      string
	baseURL       string
	ipType        string
	serverID      int64
	datacenter    string
	homeLocation  string
	pollInterval  time.Duration
	actionTimeout time.Duration
}

var (
	_ IPProvider       = (*HetznerProvider)(nil)
	_ PrimaryIPRotator = (*HetznerProvider)(nil)
	_ ServerRebooter   = (*HetznerProvider)(nil)
	_ ServerDiscoverer = (*HetznerProvider)(nil)
	_ ConnectionTester = (*HetznerProvider)(nil)
)

func newHetznerProvider(cfg map[string]string, opts providerOptions) (*HetznerProvider, error) {
	p := &HetznerProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	token, err := validateAPIToken(cfg["api_token"])
	if err != nil {
		return nil, err
	}

	baseURL := DefaultHetznerBaseURL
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

	ipType := strings.ToLower(strings.TrimSpace(cfg["ip_type"]))
	if ipType == "" {
		ipType = HetznerIPTypePrimary
	}

	var serverID int64
	if rawSrv := strings.TrimSpace(cfg["server_id"]); rawSrv != "" {
		serverID, err = validateNumericID(rawSrv, "server_id")
		if err != nil {
			return nil, err
		}
	}

	pollInterval := opts.pollInterval
	if pollInterval <= 0 {
		pollInterval = defaultHetznerPollInterval
	}
	actionTimeout := opts.actionTimeout
	if actionTimeout <= 0 {
		actionTimeout = defaultHetznerActionTimeout
	}

	p.client = newAPIClient(baseURL, "Bearer "+token, []string{token}, opts)
	p.apiToken = token
	p.baseURL = baseURL
	p.ipType = ipType
	p.serverID = serverID
	p.datacenter = strings.TrimSpace(cfg["datacenter"])
	p.homeLocation = strings.TrimSpace(cfg["home_location"])
	p.pollInterval = pollInterval
	p.actionTimeout = actionTimeout
	return p, nil
}

// Kind returns "hetzner".
func (p *HetznerProvider) Kind() string {
	return ProviderKindHetzner
}

// Capabilities advertises automated IP allocation, server reboot, and (in
// primary IP mode) server-bound primary IP rotation.
func (p *HetznerProvider) Capabilities() Capabilities {
	canRotate := p.ipType == HetznerIPTypePrimary
	var flow []string
	if canRotate {
		flow = HetznerPrimaryRotationFlow()
	}
	return Capabilities{
		CanAllocateIP:      true,
		CanManageDNS:       false,
		RequiresManualIP:   false,
		CanRotateIP:        canRotate,
		CanRebootServer:    true,
		CanDiscoverServers: true,
		RotationFlow:       flow,
	}
}

// ValidateConfig validates Hetzner Cloud provider configuration fail-closed.
func (p *HetznerProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, hetznerAllowedKeys); err != nil {
		return err
	}
	if _, err := validateAPIToken(cfg["api_token"]); err != nil {
		return err
	}
	if ipType := strings.ToLower(strings.TrimSpace(cfg["ip_type"])); ipType != "" &&
		ipType != HetznerIPTypePrimary && ipType != HetznerIPTypeFloating {
		return fmt.Errorf("%w: hetzner ip_type must be %q or %q", ErrInvalidConfig, HetznerIPTypePrimary, HetznerIPTypeFloating)
	}
	if srv := strings.TrimSpace(cfg["server_id"]); srv != "" {
		if _, err := validateNumericID(srv, "server_id"); err != nil {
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
func (p *HetznerProvider) String() string {
	return fmt.Sprintf("hetznerProvider{baseURL=%q, ipType=%q, serverID=%d}", p.baseURL, p.ipType, p.serverID)
}

// CloseIdleConnections releases any idle HTTP connections held by this provider.
func (p *HetznerProvider) CloseIdleConnections() {
	if p != nil && p.client != nil {
		p.client.CloseIdleConnections()
	}
}

type hetznerErrorEnvelope struct {
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (p *HetznerProvider) parseAPIError(status int, body []byte) (string, error) {
	var env hetznerErrorEnvelope
	if len(body) > 0 && decodeExternalJSON(body, &env) == nil && env.Error != nil {
		code := sanitizeString(env.Error.Code, p.apiToken)
		msg := sanitizeString(env.Error.Message, p.apiToken)
		if status == http.StatusNotFound || code == "not_found" {
			return code, fmt.Errorf("%w: hetzner HTTP %d (%s): %s", ErrNotFound, status, code, msg)
		}
		return code, fmt.Errorf("hetzner API error HTTP %d (%s): %s", status, code, msg)
	}
	if status == http.StatusNotFound {
		return "not_found", fmt.Errorf("%w: hetzner HTTP %d", ErrNotFound, status)
	}
	return "", fmt.Errorf("hetzner API error HTTP %d", status)
}

func (p *HetznerProvider) resolveIPType(reqType string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(reqType))
	if t == "" {
		t = p.ipType
	}
	if t == "" {
		t = HetznerIPTypePrimary
	}
	if t != HetznerIPTypePrimary && t != HetznerIPTypeFloating {
		return "", fmt.Errorf("%w: invalid hetzner ip_type %q", ErrInvalidConfig, t)
	}
	return t, nil
}

func (p *HetznerProvider) resolveServerID(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return p.serverID, nil
	}
	return validateNumericID(trimmed, "server_id")
}

// AllocateIP creates a new Hetzner Cloud Primary IP or Floating IP.
func (p *HetznerProvider) AllocateIP(ctx context.Context, req AllocateRequest) (*AllocatedIP, error) {
	if err := ValidateFamily(req.Family); err != nil {
		return nil, err
	}
	ipType, err := p.resolveIPType(req.IPType)
	if err != nil {
		return nil, err
	}
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "waygate-" + req.Family
	}

	if ipType == HetznerIPTypeFloating {
		return p.allocateFloatingIP(ctx, req, name, serverID)
	}
	return p.allocatePrimaryIP(ctx, req, name, serverID)
}

func (p *HetznerProvider) allocatePrimaryIP(ctx context.Context, req AllocateRequest, name string, serverID int64) (*AllocatedIP, error) {
	datacenter := strings.TrimSpace(req.Datacenter)
	if datacenter == "" {
		datacenter = p.datacenter
	}
	if serverID == 0 && datacenter == "" {
		return nil, fmt.Errorf("%w: hetzner primary IP requires server_id or datacenter", ErrInvalidConfig)
	}

	payload := map[string]any{
		"type":          req.Family,
		"name":          name,
		"assignee_type": "server",
		"auto_delete":   false,
	}
	if serverID > 0 {
		payload["assignee_id"] = serverID
	} else {
		payload["datacenter"] = datacenter
	}
	if len(req.Labels) > 0 {
		payload["labels"] = req.Labels
	}

	status, body, err := p.client.doJSON(ctx, http.MethodPost, "/primary_ips", payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return nil, apiErr
	}

	var resp struct {
		PrimaryIP *struct {
			ID         int64  `json:"id"`
			IP         string `json:"ip"`
			Type       string `json:"type"`
			AssigneeID *int64 `json:"assignee_id"`
		} `json:"primary_ip"`
	}
	if err := decodeExternalJSON(body, &resp); err != nil {
		return nil, fmt.Errorf("hetzner decode primary_ip response: %w", sanitizeError(err, p.apiToken))
	}
	if resp.PrimaryIP == nil || resp.PrimaryIP.ID <= 0 {
		return nil, fmt.Errorf("hetzner allocate primary_ip: missing primary_ip id in response")
	}
	normIP, err := normalizeProviderIP(resp.PrimaryIP.IP, req.Family)
	if err != nil {
		return nil, fmt.Errorf("hetzner allocate primary_ip: %w", err)
	}
	assigned := resp.PrimaryIP.AssigneeID != nil && *resp.PrimaryIP.AssigneeID > 0
	assignedSrv := ""
	if assigned {
		assignedSrv = strconv.FormatInt(*resp.PrimaryIP.AssigneeID, 10)
	}
	return &AllocatedIP{
		ID:       strconv.FormatInt(resp.PrimaryIP.ID, 10),
		IP:       normIP,
		Family:   req.Family,
		IPType:   HetznerIPTypePrimary,
		Assigned: assigned,
		ServerID: assignedSrv,
	}, nil
}

func (p *HetznerProvider) allocateFloatingIP(ctx context.Context, req AllocateRequest, name string, serverID int64) (*AllocatedIP, error) {
	homeLocation := strings.TrimSpace(req.Datacenter)
	if homeLocation == "" {
		homeLocation = p.homeLocation
	}
	if serverID == 0 && homeLocation == "" {
		return nil, fmt.Errorf("%w: hetzner floating IP requires server_id or home_location", ErrInvalidConfig)
	}

	payload := map[string]any{
		"type": req.Family,
		"name": name,
	}
	if serverID > 0 {
		payload["server"] = serverID
	}
	if homeLocation != "" {
		payload["home_location"] = homeLocation
	}
	if len(req.Labels) > 0 {
		payload["labels"] = req.Labels
	}

	status, body, err := p.client.doJSON(ctx, http.MethodPost, "/floating_ips", payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return nil, apiErr
	}
	return p.decodeAllocatedFloatingIP(body, req.Family)
}

func (p *HetznerProvider) decodeAllocatedFloatingIP(body []byte, family string) (*AllocatedIP, error) {
	var resp struct {
		FloatingIP *struct {
			ID     int64  `json:"id"`
			IP     string `json:"ip"`
			Type   string `json:"type"`
			Server *int64 `json:"server"`
		} `json:"floating_ip"`
	}
	if err := decodeExternalJSON(body, &resp); err != nil {
		return nil, fmt.Errorf("hetzner decode floating_ip response: %w", sanitizeError(err, p.apiToken))
	}
	if resp.FloatingIP == nil || resp.FloatingIP.ID <= 0 {
		return nil, fmt.Errorf("hetzner allocate floating_ip: missing floating_ip id in response")
	}
	normIP, err := normalizeProviderIP(resp.FloatingIP.IP, family)
	if err != nil {
		return nil, fmt.Errorf("hetzner allocate floating_ip: %w", err)
	}
	assigned := resp.FloatingIP.Server != nil && *resp.FloatingIP.Server > 0
	assignedSrv := ""
	if assigned {
		assignedSrv = strconv.FormatInt(*resp.FloatingIP.Server, 10)
	}
	return &AllocatedIP{
		ID:       strconv.FormatInt(resp.FloatingIP.ID, 10),
		IP:       normIP,
		Family:   family,
		IPType:   HetznerIPTypeFloating,
		Assigned: assigned,
		ServerID: assignedSrv,
	}, nil
}

// parseHetznerIPID extracts optional "primary:"/"floating:" prefix and validates the numeric ID.
func (p *HetznerProvider) parseHetznerIPID(rawID, explicitType string) (string, int64, error) {
	trimmed := strings.TrimSpace(rawID)
	ipType := explicitType
	if prefix, rest, ok := strings.Cut(trimmed, ":"); ok {
		if ipType == "" {
			ipType = prefix
		}
		trimmed = rest
	}
	resolvedType, err := p.resolveIPType(ipType)
	if err != nil {
		return "", 0, err
	}
	numID, err := validateNumericID(trimmed, "ip_id")
	if err != nil {
		return "", 0, err
	}
	return resolvedType, numID, nil
}

// AssignIP assigns a Hetzner Cloud Primary IP or Floating IP to a server.
func (p *HetznerProvider) AssignIP(ctx context.Context, req AssignRequest) error {
	ipType, numID, err := p.parseHetznerIPID(req.IPID, req.IPType)
	if err != nil {
		return err
	}
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return err
	}
	if serverID <= 0 {
		return fmt.Errorf("%w: server_id is required to assign IP", ErrInvalidConfig)
	}

	var path string
	var payload map[string]any
	if ipType == HetznerIPTypeFloating {
		path = fmt.Sprintf("/floating_ips/%d/actions/assign", numID)
		payload = map[string]any{"server": serverID}
	} else {
		path = fmt.Sprintf("/primary_ips/%d/actions/assign", numID)
		payload = map[string]any{"assignee_id": serverID, "assignee_type": "server"}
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

// ReleaseIP unassigns (if currently assigned) and deletes a Hetzner Cloud IP.
func (p *HetznerProvider) ReleaseIP(ctx context.Context, ipID string) error {
	ipType, numID, err := p.parseHetznerIPID(ipID, "")
	if err != nil {
		return err
	}

	resource := "primary_ips"
	if ipType == HetznerIPTypeFloating {
		resource = "floating_ips"
	}

	unassignPath := fmt.Sprintf("/%s/%d/actions/unassign", resource, numID)
	status, body, err := p.client.doJSON(ctx, http.MethodPost, unassignPath, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		code, apiErr := p.parseAPIError(status, body)
		// Proceed to DELETE only if the IP is already unassigned.
		if code != "already_unassigned" && code != "primary_ip_not_assigned" && code != "not_assigned" {
			return apiErr
		}
	}

	deletePath := fmt.Sprintf("/%s/%d", resource, numID)
	status, body, err = p.client.doJSON(ctx, http.MethodDelete, deletePath, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	return nil
}

type hetznerActionError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type hetznerAction struct {
	ID     int64               `json:"id"`
	Status string              `json:"status"`
	Error  *hetznerActionError `json:"error"`
}

type hetznerServerPublicIP struct {
	ID int64  `json:"id"`
	IP string `json:"ip"`
}

type hetznerServerInfo struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Datacenter *struct {
		Name     string `json:"name"`
		Location *struct {
			Name string `json:"name"`
		} `json:"location"`
	} `json:"datacenter"`
	ServerType *struct {
		Name string `json:"name"`
	} `json:"server_type"`
	PublicNet *struct {
		IPv4 *hetznerServerPublicIP `json:"ipv4"`
		IPv6 *hetznerServerPublicIP `json:"ipv6"`
	} `json:"public_net"`
}

func (p *HetznerProvider) formatActionError(actionName string, action *hetznerAction) error {
	var code, msg string
	if action != nil && action.Error != nil {
		code = sanitizeString(action.Error.Code, p.apiToken)
		msg = sanitizeString(action.Error.Message, p.apiToken)
	}
	if code != "" || msg != "" {
		return fmt.Errorf("hetzner %s action %d failed (%s): %s", actionName, action.ID, code, msg)
	}
	return fmt.Errorf("hetzner %s action %d failed", actionName, action.ID)
}

func (p *HetznerProvider) decodeActionEnvelope(body []byte, actionName string) (*hetznerAction, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	var env struct {
		Action *hetznerAction `json:"action"`
	}
	if err := decodeExternalJSON(body, &env); err != nil {
		return nil, fmt.Errorf("hetzner decode %s action response: %w", actionName, sanitizeError(err, p.apiToken))
	}
	return env.Action, nil
}

func (p *HetznerProvider) actionWaitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := p.actionTimeout
	if timeout <= 0 {
		timeout = defaultHetznerActionTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

func (p *HetznerProvider) waitAction(ctx context.Context, action *hetznerAction, actionName string) error {
	if action == nil || action.ID <= 0 {
		if action != nil && action.Status == "error" {
			return p.formatActionError(actionName, action)
		}
		return nil
	}
	switch action.Status {
	case "success":
		return nil
	case "error":
		return p.formatActionError(actionName, action)
	case "", "running":
	default:
		return fmt.Errorf("hetzner %s action %d unexpected status %q", actionName, action.ID, sanitizeString(action.Status, p.apiToken))
	}

	actionCtx, cancel := p.actionWaitContext(ctx)
	defer cancel()

	for {
		timer := time.NewTimer(p.pollInterval)
		select {
		case <-actionCtx.Done():
			timer.Stop()
			return fmt.Errorf("hetzner %s action %d: %w", actionName, action.ID, actionCtx.Err())
		case <-timer.C:
		}
		done, err := p.pollActionOnce(actionCtx, action.ID, actionName)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

func (p *HetznerProvider) pollActionOnce(ctx context.Context, actionID int64, actionName string) (bool, error) {
	path := fmt.Sprintf("/actions/%d", actionID)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return false, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return false, apiErr
	}
	polled, err := p.decodeActionEnvelope(body, actionName)
	if err != nil {
		return false, err
	}
	if polled == nil {
		return false, fmt.Errorf("hetzner %s action %d: missing action in response", actionName, actionID)
	}
	switch polled.Status {
	case "success":
		return true, nil
	case "error":
		return false, p.formatActionError(actionName, polled)
	case "running", "":
		return false, nil
	default:
		return false, fmt.Errorf("hetzner %s action %d unexpected status %q", actionName, actionID, sanitizeString(polled.Status, p.apiToken))
	}
}

func (p *HetznerProvider) getServer(ctx context.Context, serverID int64) (*hetznerServerInfo, error) {
	path := fmt.Sprintf("/servers/%d", serverID)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return nil, apiErr
	}
	var env struct {
		Server *hetznerServerInfo `json:"server"`
	}
	if err := decodeExternalJSON(body, &env); err != nil {
		return nil, fmt.Errorf("hetzner decode server response: %w", sanitizeError(err, p.apiToken))
	}
	if env.Server == nil || env.Server.ID <= 0 {
		return nil, fmt.Errorf("hetzner get server %d: missing server in response", serverID)
	}
	return env.Server, nil
}

// RotatePrimaryIP executes Hetzner Cloud's fail-closed primary IP replacement
// sequence for a server: poweroff -> unassign -> delete -> create -> assign -> poweron.
func (p *HetznerProvider) RotatePrimaryIP(ctx context.Context, req RotatePrimaryIPRequest) (RotatePrimaryIPResult, error) {
	ipType, err := p.resolveIPType(req.IPType)
	if err != nil {
		return RotatePrimaryIPResult{}, err
	}
	if ipType != HetznerIPTypePrimary {
		return RotatePrimaryIPResult{}, fmt.Errorf("%w: %w: hetzner RotatePrimaryIP requires ip_type=%s", ErrUnsupported, ErrInvalidConfig, HetznerIPTypePrimary)
	}
	family := strings.ToLower(strings.TrimSpace(req.Family))
	if family == "" {
		family = FamilyIPv4
	}
	if err := ValidateFamily(family); err != nil {
		return RotatePrimaryIPResult{}, err
	}
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return RotatePrimaryIPResult{}, err
	}
	if serverID <= 0 {
		return RotatePrimaryIPResult{}, fmt.Errorf("%w: server_id is required for primary IP rotation", ErrInvalidConfig)
	}

	result := RotatePrimaryIPResult{
		Family:   family,
		ServerID: strconv.FormatInt(serverID, 10),
	}
	oldIPID, oldIP, err := p.resolveRotationOldIPID(ctx, serverID, family, req.PrimaryIPID)
	if err != nil {
		return result, err
	}
	result.OldIPID = strconv.FormatInt(oldIPID, 10)
	result.OldIP = oldIP

	return p.executePrimaryIPRotationSteps(ctx, req, serverID, oldIPID, result)
}

func (p *HetznerProvider) resolveRotationOldIPID(ctx context.Context, serverID int64, family, explicitID string) (int64, string, error) {
	trimmed := strings.TrimSpace(explicitID)
	if trimmed != "" {
		if prefix, _, ok := strings.Cut(trimmed, ":"); ok {
			prefixNorm := strings.ToLower(strings.TrimSpace(prefix))
			if prefixNorm == HetznerIPTypeFloating {
				return 0, "", fmt.Errorf("%w: %w: RotatePrimaryIP does not accept floating IP IDs", ErrUnsupported, ErrInvalidConfig)
			}
			if prefixNorm != HetznerIPTypePrimary {
				return 0, "", fmt.Errorf("%w: invalid primary_ip_id prefix %q", ErrInvalidConfig, prefixNorm)
			}
		}
		_, numID, err := p.parseHetznerIPID(trimmed, HetznerIPTypePrimary)
		if err != nil {
			return 0, "", err
		}
		return numID, "", nil
	}

	srv, err := p.getServer(ctx, serverID)
	if err != nil {
		return 0, "", err
	}
	var pub *hetznerServerPublicIP
	if srv.PublicNet != nil {
		if family == FamilyIPv6 {
			pub = srv.PublicNet.IPv6
		} else {
			pub = srv.PublicNet.IPv4
		}
	}
	if pub == nil || pub.ID <= 0 {
		return 0, "", fmt.Errorf("%w: server %d has no primary %s IP assigned", ErrNotFound, serverID, family)
	}
	var oldIP string
	if strings.TrimSpace(pub.IP) != "" {
		if norm, normErr := normalizeProviderIP(pub.IP, family); normErr == nil {
			oldIP = norm
		}
	}
	return pub.ID, oldIP, nil
}

func (p *HetznerProvider) executePrimaryIPRotationSteps(
	ctx context.Context,
	req RotatePrimaryIPRequest,
	serverID, oldIPID int64,
	result RotatePrimaryIPResult,
) (RotatePrimaryIPResult, error) {
	if err := p.powerOffServer(ctx, serverID); err != nil {
		result.FailedStep = "poweroff"
		return result, err
	}
	result.StepsCompleted = append(result.StepsCompleted, "poweroff")

	if err := p.unassignPrimaryIP(ctx, oldIPID); err != nil {
		result.FailedStep = "unassign_primary_ip"
		return result, err
	}
	result.StepsCompleted = append(result.StepsCompleted, "unassign_primary_ip")

	if err := p.deletePrimaryIP(ctx, oldIPID); err != nil {
		result.FailedStep = "delete_primary_ip"
		return result, err
	}
	result.StepsCompleted = append(result.StepsCompleted, "delete_primary_ip")

	newIPID, newIP, assigneeID, createAction, err := p.createPrimaryIPForRotation(ctx, req, result.Family, serverID)
	if newIPID > 0 {
		result.NewIPID = strconv.FormatInt(newIPID, 10)
	}
	if newIP != "" {
		result.NewIP = newIP
	}
	if err != nil {
		result.FailedStep = "create_primary_ip"
		return result, err
	}
	if err := p.waitAction(ctx, createAction, "create_primary_ip"); err != nil {
		result.FailedStep = "create_primary_ip"
		return result, err
	}
	result.StepsCompleted = append(result.StepsCompleted, "create_primary_ip")

	if assigneeID == nil || *assigneeID != serverID {
		if err := p.assignPrimaryIP(ctx, newIPID, serverID); err != nil {
			result.FailedStep = "assign_primary_ip"
			return result, err
		}
	}
	result.StepsCompleted = append(result.StepsCompleted, "assign_primary_ip")

	if err := p.powerOnServer(ctx, serverID); err != nil {
		result.FailedStep = "poweron"
		return result, err
	}
	result.StepsCompleted = append(result.StepsCompleted, "poweron")
	return result, nil
}

func (p *HetznerProvider) powerOffServer(ctx context.Context, serverID int64) error {
	path := fmt.Sprintf("/servers/%d/actions/poweroff", serverID)
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		code, apiErr := p.parseAPIError(status, body)
		if code == "server_already_off" {
			return nil
		}
		return apiErr
	}
	action, err := p.decodeActionEnvelope(body, "poweroff")
	if err != nil {
		return err
	}
	return p.waitAction(ctx, action, "poweroff")
}

func (p *HetznerProvider) unassignPrimaryIP(ctx context.Context, ipID int64) error {
	path := fmt.Sprintf("/primary_ips/%d/actions/unassign", ipID)
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		code, apiErr := p.parseAPIError(status, body)
		if code == "already_unassigned" || code == "primary_ip_not_assigned" || code == "not_assigned" {
			return nil
		}
		return apiErr
	}
	action, err := p.decodeActionEnvelope(body, "unassign_primary_ip")
	if err != nil {
		return err
	}
	return p.waitAction(ctx, action, "unassign_primary_ip")
}

func (p *HetznerProvider) deletePrimaryIP(ctx context.Context, ipID int64) error {
	path := fmt.Sprintf("/primary_ips/%d", ipID)
	status, body, err := p.client.doJSON(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	return nil
}

func (p *HetznerProvider) createPrimaryIPForRotation(
	ctx context.Context,
	req RotatePrimaryIPRequest,
	family string,
	serverID int64,
) (int64, string, *int64, *hetznerAction, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "waygate-" + family
	}
	payload := map[string]any{
		"type":          family,
		"name":          name,
		"assignee_type": "server",
		"assignee_id":   serverID,
		"auto_delete":   false,
	}
	if len(req.Labels) > 0 {
		payload["labels"] = req.Labels
	}

	status, body, err := p.client.doJSON(ctx, http.MethodPost, "/primary_ips", payload)
	if err != nil {
		return 0, "", nil, nil, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return 0, "", nil, nil, apiErr
	}

	var resp struct {
		PrimaryIP *struct {
			ID         int64  `json:"id"`
			IP         string `json:"ip"`
			Type       string `json:"type"`
			AssigneeID *int64 `json:"assignee_id"`
		} `json:"primary_ip"`
		Action *hetznerAction `json:"action"`
	}
	if err := decodeExternalJSON(body, &resp); err != nil {
		return 0, "", nil, nil, fmt.Errorf("hetzner decode primary_ip response: %w", sanitizeError(err, p.apiToken))
	}
	if resp.PrimaryIP == nil || resp.PrimaryIP.ID <= 0 {
		return 0, "", nil, nil, fmt.Errorf("hetzner rotate primary_ip: missing primary_ip id in response")
	}
	normIP, err := normalizeProviderIP(resp.PrimaryIP.IP, family)
	if err != nil {
		return resp.PrimaryIP.ID, "", resp.PrimaryIP.AssigneeID, nil, fmt.Errorf("hetzner rotate primary_ip: %w", err)
	}
	return resp.PrimaryIP.ID, normIP, resp.PrimaryIP.AssigneeID, resp.Action, nil
}

func (p *HetznerProvider) assignPrimaryIP(ctx context.Context, ipID, serverID int64) error {
	path := fmt.Sprintf("/primary_ips/%d/actions/assign", ipID)
	payload := map[string]any{
		"assignee_id":   serverID,
		"assignee_type": "server",
	}
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	action, err := p.decodeActionEnvelope(body, "assign_primary_ip")
	if err != nil {
		return err
	}
	return p.waitAction(ctx, action, "assign_primary_ip")
}

func (p *HetznerProvider) powerOnServer(ctx context.Context, serverID int64) error {
	path := fmt.Sprintf("/servers/%d/actions/poweron", serverID)
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return apiErr
	}
	action, err := p.decodeActionEnvelope(body, "poweron")
	if err != nil {
		return err
	}
	return p.waitAction(ctx, action, "poweron")
}

// RebootServer triggers a Hetzner Cloud server reboot and waits for the action to finish.
func (p *HetznerProvider) RebootServer(ctx context.Context, req RebootServerRequest) (RebootServerResult, error) {
	serverID, err := p.resolveServerID(req.ServerID)
	if err != nil {
		return RebootServerResult{}, err
	}
	if serverID <= 0 {
		return RebootServerResult{}, fmt.Errorf("%w: server_id is required to reboot server", ErrInvalidConfig)
	}
	serverIDStr := strconv.FormatInt(serverID, 10)

	path := fmt.Sprintf("/servers/%d/actions/reboot", serverID)
	status, body, err := p.client.doJSON(ctx, http.MethodPost, path, nil)
	if err != nil {
		return RebootServerResult{ServerID: serverIDStr}, err
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return RebootServerResult{ServerID: serverIDStr}, apiErr
	}
	action, err := p.decodeActionEnvelope(body, "reboot")
	if err != nil {
		return RebootServerResult{ServerID: serverIDStr}, err
	}
	var actionIDStr string
	if action != nil && action.ID > 0 {
		actionIDStr = strconv.FormatInt(action.ID, 10)
	}
	if err := p.waitAction(ctx, action, "reboot"); err != nil {
		return RebootServerResult{
			ServerID: serverIDStr,
			ActionID: actionIDStr,
		}, err
	}
	return RebootServerResult{
		ServerID: serverIDStr,
		ActionID: actionIDStr,
		Status:   "success",
		Rebooted: true,
	}, nil
}

// ListServers lists cloud VMs from the Hetzner Cloud account (paginated, capped at 200 servers).
func (p *HetznerProvider) ListServers(ctx context.Context) ([]CloudServer, error) {
	servers := make([]CloudServer, 0)
	for page := 1; len(servers) < maxHetznerDiscoveryServers; page++ {
		path := fmt.Sprintf("/servers?per_page=%d&page=%d", hetznerServersPerPage, page)
		status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, sanitizeError(err, p.apiToken)
		}
		if status < 200 || status >= 300 {
			_, apiErr := p.parseAPIError(status, body)
			return nil, apiErr
		}
		batch, nextPage, err := p.decodeServerListPage(body)
		if err != nil {
			return nil, err
		}
		for i := range batch {
			if len(servers) >= maxHetznerDiscoveryServers {
				break
			}
			srv := p.toCloudServer(&batch[i])
			if err := validateCloudServer(&srv, p.apiToken); err != nil {
				return nil, fmt.Errorf("hetzner invalid server in list: %w", err)
			}
			servers = append(servers, srv)
		}
		if nextPage <= page {
			break
		}
		page = nextPage - 1
	}
	return servers, nil
}

// GetServer fetches live status and public network metadata for a single Hetzner Cloud server.
func (p *HetznerProvider) GetServer(ctx context.Context, serverID string) (*CloudServer, error) {
	id, err := validateNumericID(serverID, "server_id")
	if err != nil {
		return nil, err
	}
	info, err := p.getServer(ctx, id)
	if err != nil {
		return nil, err
	}
	out := p.toCloudServer(info)
	if err := validateCloudServer(&out, p.apiToken); err != nil {
		return nil, fmt.Errorf("hetzner invalid server %d response: %w", id, err)
	}
	return &out, nil
}

func (p *HetznerProvider) decodeServerListPage(body []byte) ([]hetznerServerInfo, int, error) {
	var env struct {
		Servers []hetznerServerInfo `json:"servers"`
		Meta    *struct {
			Pagination *struct {
				NextPage *int `json:"next_page"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := decodeExternalJSON(body, &env); err != nil {
		return nil, 0, fmt.Errorf("hetzner decode server list response: %w", sanitizeError(err, p.apiToken))
	}
	var nextPage int
	if env.Meta != nil && env.Meta.Pagination != nil && env.Meta.Pagination.NextPage != nil {
		nextPage = *env.Meta.Pagination.NextPage
	}
	return env.Servers, nextPage, nil
}

func (p *HetznerProvider) toCloudServer(info *hetznerServerInfo) CloudServer {
	var out CloudServer
	if info == nil {
		return out
	}
	if info.ID > 0 {
		out.ID = strconv.FormatInt(info.ID, 10)
	}
	out.Name = info.Name
	out.Status = info.Status
	if info.Datacenter != nil {
		out.Datacenter = info.Datacenter.Name
		if info.Datacenter.Location != nil {
			out.Location = info.Datacenter.Location.Name
		}
	}
	if info.ServerType != nil {
		out.ServerType = info.ServerType.Name
	}
	if info.PublicNet != nil {
		if info.PublicNet.IPv4 != nil {
			out.PublicIPv4 = info.PublicNet.IPv4.IP
			if info.PublicNet.IPv4.ID > 0 {
				out.PrimaryIPv4ID = strconv.FormatInt(info.PublicNet.IPv4.ID, 10)
			}
		}
		if info.PublicNet.IPv6 != nil {
			out.PublicIPv6 = info.PublicNet.IPv6.IP
			if info.PublicNet.IPv6.ID > 0 {
				out.PrimaryIPv6ID = strconv.FormatInt(info.PublicNet.IPv6.ID, 10)
			}
		}
	}
	return out
}

// TestConnection verifies Hetzner Cloud API reachability and token validity via GET /servers?per_page=1.
func (p *HetznerProvider) TestConnection(ctx context.Context) (ConnectionTestResult, error) {
	start := time.Now()
	status, body, err := p.client.doJSON(ctx, http.MethodGet, "/servers?per_page=1", nil)
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}
	if status < 200 || status >= 300 {
		_, apiErr := p.parseAPIError(status, body)
		return failedConnectionResult(latencyMs, apiErr, p.apiToken)
	}

	var resp struct {
		Servers []json.RawMessage `json:"servers"`
		Meta    *struct {
			Pagination *struct {
				TotalEntries *int `json:"total_entries"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := decodeExternalJSON(body, &resp); err != nil {
		decErr := fmt.Errorf("hetzner decode servers response: %w", sanitizeError(err, p.apiToken))
		return failedConnectionResult(latencyMs, decErr, p.apiToken)
	}

	accountHint := ""
	if resp.Meta != nil && resp.Meta.Pagination != nil && resp.Meta.Pagination.TotalEntries != nil {
		accountHint = formatServerCountHint(*resp.Meta.Pagination.TotalEntries)
	} else if resp.Servers != nil {
		accountHint = formatServerCountHint(len(resp.Servers))
	}

	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Hetzner Cloud API reachable",
		AccountHint: sanitizeTestMessage(accountHint, 128, p.apiToken),
	}, nil
}

func formatServerCountHint(count int) string {
	if count == 1 {
		return "1 server"
	}
	return fmt.Sprintf("%d servers", count)
}
