package ipmgmt

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const (
	// DefaultHetznerBaseURL is the official Hetzner Cloud REST API v1 base URL.
	DefaultHetznerBaseURL = "https://api.hetzner.cloud/v1"

	// HetznerIPTypePrimary selects Hetzner Cloud Primary IPs (/primary_ips).
	HetznerIPTypePrimary = "primary"
	// HetznerIPTypeFloating selects Hetzner Cloud Floating IPs (/floating_ips).
	HetznerIPTypeFloating = "floating"
)

var hetznerAllowedKeys = map[string]struct{}{
	"api_token":     {},
	"ip_type":       {},
	"server_id":     {},
	"datacenter":    {},
	"home_location": {},
	"base_url":      {},
}

// HetznerProvider implements IPProvider for the Hetzner Cloud REST API v1
// supporting both Primary IPs and Floating IPs.
type HetznerProvider struct {
	client       *apiClient
	apiToken     string
	baseURL      string
	ipType       string
	serverID     int64
	datacenter   string
	homeLocation string
}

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

	p.client = newAPIClient(baseURL, "Bearer "+token, []string{token}, opts)
	p.apiToken = token
	p.baseURL = baseURL
	p.ipType = ipType
	p.serverID = serverID
	p.datacenter = strings.TrimSpace(cfg["datacenter"])
	p.homeLocation = strings.TrimSpace(cfg["home_location"])
	return p, nil
}

// Kind returns "hetzner".
func (p *HetznerProvider) Kind() string {
	return ProviderKindHetzner
}

// Capabilities advertises automated IP allocation without DNS management.
func (p *HetznerProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:    true,
		CanManageDNS:     false,
		RequiresManualIP: false,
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
