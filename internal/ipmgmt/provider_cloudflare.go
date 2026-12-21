package ipmgmt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// DefaultCloudflareBaseURL is the official Cloudflare API v4 base URL.
const DefaultCloudflareBaseURL = "https://api.cloudflare.com/client/v4"

var cloudflareAllowedKeys = map[string]struct{}{
	"api_token": {},
	"zone_id":   {},
	"base_url":  {},
}

// CloudflareProvider implements DNSProvider and ConnectionTester for Cloudflare API v4.
// It looks up existing A/AAAA records by FQDN, updates or creates them, and
// returns previous IP/TTL/proxied metadata for exact fail-closed rollback.
type CloudflareProvider struct {
	client   *apiClient
	apiToken string
	zoneID   string
	baseURL  string
}

var (
	_ DNSProvider      = (*CloudflareProvider)(nil)
	_ ConnectionTester = (*CloudflareProvider)(nil)
	_ ZoneLister       = (*CloudflareProvider)(nil)
)

func newCloudflareProvider(cfg map[string]string, opts providerOptions) (*CloudflareProvider, error) {
	p := &CloudflareProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	token, err := validateAPIToken(cfg["api_token"])
	if err != nil {
		return nil, err
	}
	var zoneID string
	if rawZone := strings.TrimSpace(cfg["zone_id"]); rawZone != "" {
		zoneID, err = validateSafePathID(rawZone, "zone_id")
		if err != nil {
			return nil, err
		}
	}

	baseURL := DefaultCloudflareBaseURL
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

	p.client = newAPIClient(baseURL, "Bearer "+token, []string{token}, opts)
	p.apiToken = token
	p.zoneID = zoneID
	p.baseURL = baseURL
	return p, nil
}

// Kind returns "cloudflare".
func (p *CloudflareProvider) Kind() string {
	return ProviderKindCloudflare
}

// Capabilities advertises DNS A/AAAA and ACME TXT management without cloud IP allocation.
func (p *CloudflareProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:    false,
		CanManageDNS:     true,
		CanManageTXT:     true,
		RequiresManualIP: false,
		CanRotateIP:      false,
		CanRebootServer:  false,
		RotationFlow:     nil,
	}
}

// ValidateConfig validates Cloudflare provider configuration fail-closed.
func (p *CloudflareProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, cloudflareAllowedKeys); err != nil {
		return err
	}
	if _, err := validateAPIToken(cfg["api_token"]); err != nil {
		return err
	}
	if rawZone := strings.TrimSpace(cfg["zone_id"]); rawZone != "" {
		if _, err := validateSafePathID(rawZone, "zone_id"); err != nil {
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
func (p *CloudflareProvider) String() string {
	return fmt.Sprintf("cloudflareProvider{baseURL=%q, zoneID=%q}", p.baseURL, p.zoneID)
}

// CloseIdleConnections releases any idle HTTP connections held by this provider.
func (p *CloudflareProvider) CloseIdleConnections() {
	if p != nil && p.client != nil {
		p.client.CloseIdleConnections()
	}
}

type cfAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfDNSRecordPayload struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
	Proxied bool   `json:"proxied"`
}

type cfListResponse struct {
	Success bool                 `json:"success"`
	Errors  []cfAPIError         `json:"errors"`
	Result  []cfDNSRecordPayload `json:"result"`
}

type cfSingleResponse struct {
	Success bool                `json:"success"`
	Errors  []cfAPIError        `json:"errors"`
	Result  *cfDNSRecordPayload `json:"result"`
}

type cfDeleteResponse struct {
	Success bool         `json:"success"`
	Errors  []cfAPIError `json:"errors"`
}

func (p *CloudflareProvider) formatErrors(status int, errs []cfAPIError) error {
	if len(errs) == 0 {
		if status == http.StatusNotFound {
			return fmt.Errorf("%w: cloudflare HTTP %d", ErrNotFound, status)
		}
		return fmt.Errorf("cloudflare API error HTTP %d", status)
	}
	parts := make([]string, 0, len(errs))
	for _, e := range errs {
		parts = append(parts, fmt.Sprintf("[%d] %s", e.Code, sanitizeString(e.Message, p.apiToken)))
	}
	msg := strings.Join(parts, "; ")
	if status == http.StatusNotFound {
		return fmt.Errorf("%w: cloudflare HTTP %d: %s", ErrNotFound, status, msg)
	}
	return fmt.Errorf("cloudflare API error HTTP %d: %s", status, msg)
}

type validatedDNSRecord struct {
	recType string
	name    string
	content string
	ttl     int
	proxied *bool
	del     bool
}

func validateDNSRecord(rec DNSRecord) (validatedDNSRecord, error) {
	recType := strings.ToUpper(strings.TrimSpace(rec.Type))
	var expectedFamily string
	switch recType {
	case "A":
		expectedFamily = FamilyIPv4
	case "AAAA":
		expectedFamily = FamilyIPv6
	default:
		return validatedDNSRecord{}, fmt.Errorf("%w: unsupported DNS record type %q (must be A or AAAA)", ErrInvalidConfig, rec.Type)
	}

	fqdn, err := ValidateFQDN(rec.Name)
	if err != nil {
		return validatedDNSRecord{}, err
	}

	out := validatedDNSRecord{
		recType: recType,
		name:    fqdn,
		ttl:     rec.TTL,
		proxied: rec.Proxied,
		del:     rec.Delete,
	}
	if rec.Delete {
		return out, nil
	}

	addr, err := ValidatePublicIPFamily(rec.Content, expectedFamily)
	if err != nil {
		return validatedDNSRecord{}, fmt.Errorf("dns record %s %s: %w", recType, fqdn, err)
	}
	out.content = addr.String()

	if rec.TTL != 0 && rec.TTL != 1 && (rec.TTL < 60 || rec.TTL > 86400) {
		return validatedDNSRecord{}, fmt.Errorf("%w: invalid DNS TTL %d (must be 0, 1, or 60..86400)", ErrInvalidConfig, rec.TTL)
	}
	return out, nil
}

// UpdateRecords updates, creates, or deletes A/AAAA DNS records in Cloudflare
// and returns the prior values for each mutated record so rollback can restore
// exact previous DNS state.
func (p *CloudflareProvider) UpdateRecords(ctx context.Context, req DNSUpdateRequest) ([]DNSRecordChange, error) {
	if len(req.Records) == 0 {
		return nil, fmt.Errorf("%w: at least one DNS record is required", ErrInvalidConfig)
	}

	zoneID := p.zoneID
	if strings.TrimSpace(req.ZoneID) != "" {
		var err error
		zoneID, err = validateSafePathID(req.ZoneID, "zone_id")
		if err != nil {
			return nil, err
		}
	}
	if zoneID == "" {
		return nil, fmt.Errorf("%w: cloudflare zone_id is required", ErrInvalidConfig)
	}

	// Pre-validate every record fail-closed before issuing any API mutation.
	validated := make([]validatedDNSRecord, 0, len(req.Records))
	for _, r := range req.Records {
		vr, err := validateDNSRecord(r)
		if err != nil {
			return nil, err
		}
		validated = append(validated, vr)
	}

	changes := make([]DNSRecordChange, 0, len(validated))
	for _, vr := range validated {
		change, applied, err := p.applyOneRecord(ctx, zoneID, vr)
		if err != nil {
			// Return any changes already applied before the failure so callers can roll back.
			return changes, err
		}
		if applied {
			changes = append(changes, change)
		}
	}
	return changes, nil
}

func (p *CloudflareProvider) applyOneRecord(ctx context.Context, zoneID string, vr validatedDNSRecord) (DNSRecordChange, bool, error) {
	matches, err := p.lookupRecords(ctx, zoneID, vr)
	if err != nil {
		return DNSRecordChange{}, false, err
	}
	if vr.del {
		if len(matches) == 0 {
			return DNSRecordChange{}, false, nil
		}
		change, err := p.deleteRecord(ctx, zoneID, vr, matches[0])
		return change, err == nil, err
	}
	if len(matches) == 1 {
		change, err := p.updateRecord(ctx, zoneID, vr, matches[0])
		return change, err == nil, err
	}
	change, err := p.createRecord(ctx, zoneID, vr)
	return change, err == nil, err
}

func (p *CloudflareProvider) resolveZoneID(override string) (string, error) {
	if strings.TrimSpace(override) == "" {
		return p.zoneID, nil
	}
	return validateSafePathID(override, "zone_id")
}

func validateCloudflareTTL(ttl int) error {
	if ttl != 0 && ttl != 1 && (ttl < 60 || ttl > 86400) {
		return fmt.Errorf("%w: invalid DNS TTL %d (must be 0, 1, or 60..86400)", ErrInvalidConfig, ttl)
	}
	return nil
}

func normalizeTXTRecordContent(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 && strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

// UpsertTXTRecord creates (or reuses an identical) TXT record in Cloudflare for ACME DNS-01.
func (p *CloudflareProvider) UpsertTXTRecord(ctx context.Context, req TXTUpsertRequest) (TXTRecordChange, error) {
	zoneID, err := p.resolveZoneID(req.ZoneID)
	if err != nil {
		return TXTRecordChange{}, err
	}
	fqdn, err := ValidateTXTFQDN(req.Name)
	if err != nil {
		return TXTRecordChange{}, err
	}
	content := strings.TrimSpace(req.Content)
	if content == "" || len(content) > 2048 || hasControlChars(content) {
		return TXTRecordChange{}, fmt.Errorf("%w: TXT content must be non-empty without control characters", ErrInvalidConfig)
	}
	if err := validateCloudflareTTL(req.TTL); err != nil {
		return TXTRecordChange{}, err
	}
	ttl := req.TTL
	if ttl == 0 {
		ttl = 120
	}

	matches, err := p.lookupRecordsByType(ctx, zoneID, "TXT", fqdn)
	if err != nil {
		return TXTRecordChange{}, err
	}
	for _, existing := range matches {
		if normalizeTXTRecordContent(existing.Content) == content {
			return TXTRecordChange{
				ZoneID:   zoneID,
				RecordID: existing.ID,
				Name:     fqdn,
				Content:  content,
				TTL:      existing.TTL,
				Created:  false,
			}, nil
		}
	}

	res, err := p.createRawRecord(ctx, zoneID, cfDNSRecordPayload{
		Type:    "TXT",
		Name:    fqdn,
		Content: content,
		TTL:     ttl,
		Proxied: false,
	})
	if err != nil {
		return TXTRecordChange{}, err
	}
	return TXTRecordChange{
		ZoneID:   zoneID,
		RecordID: res.ID,
		Name:     fqdn,
		Content:  normalizeTXTRecordContent(res.Content),
		TTL:      res.TTL,
		Created:  true,
	}, nil
}

// DeleteTXTRecord deletes matching TXT records in Cloudflare (all matches when Content is empty).
func (p *CloudflareProvider) DeleteTXTRecord(ctx context.Context, req TXTDeleteRequest) error {
	zoneID, err := p.resolveZoneID(req.ZoneID)
	if err != nil {
		return err
	}
	fqdn, err := ValidateTXTFQDN(req.Name)
	if err != nil {
		return err
	}
	content := strings.TrimSpace(req.Content)
	if hasControlChars(content) {
		return fmt.Errorf("%w: TXT content contains control characters", ErrInvalidConfig)
	}

	matches, err := p.lookupRecordsByType(ctx, zoneID, "TXT", fqdn)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	for _, rec := range matches {
		if content != "" && normalizeTXTRecordContent(rec.Content) != content {
			continue
		}
		if err := p.deleteRecordByID(ctx, zoneID, rec.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

func (p *CloudflareProvider) lookupRecords(ctx context.Context, zoneID string, vr validatedDNSRecord) ([]cfDNSRecordPayload, error) {
	result, err := p.lookupRecordsByType(ctx, zoneID, vr.recType, vr.name)
	if err != nil {
		return nil, err
	}
	if len(result) > 1 {
		return nil, fmt.Errorf("cloudflare lookup %s %s returned %d records; refusing ambiguous mutation", vr.recType, vr.name, len(result))
	}
	return result, nil
}

func (p *CloudflareProvider) lookupRecordsByType(ctx context.Context, zoneID, recType, name string) ([]cfDNSRecordPayload, error) {
	listPath := fmt.Sprintf(
		"/zones/%s/dns_records?type=%s&name=%s",
		zoneID,
		url.QueryEscape(recType),
		url.QueryEscape(name),
	)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, listPath, nil)
	if err != nil {
		return nil, err
	}

	var listResp cfListResponse
	if err := decodeExternalJSON(body, &listResp); err != nil {
		if status < 200 || status >= 300 {
			return nil, p.formatErrors(status, nil)
		}
		return nil, fmt.Errorf("cloudflare decode list response: %w", sanitizeError(err, p.apiToken))
	}
	if status < 200 || status >= 300 || !listResp.Success {
		return nil, p.formatErrors(status, listResp.Errors)
	}
	return listResp.Result, nil
}

func (p *CloudflareProvider) deleteRecord(ctx context.Context, zoneID string, vr validatedDNSRecord, existing cfDNSRecordPayload) (DNSRecordChange, error) {
	recID, err := validateSafePathID(existing.ID, "record_id")
	if err != nil {
		return DNSRecordChange{}, err
	}
	if err := p.deleteRecordByID(ctx, zoneID, recID); err != nil {
		return DNSRecordChange{}, err
	}
	return DNSRecordChange{
		ZoneID:          zoneID,
		RecordID:        recID,
		Type:            vr.recType,
		Name:            vr.name,
		Deleted:         true,
		PreviousContent: existing.Content,
		PreviousTTL:     existing.TTL,
		PreviousProxied: existing.Proxied,
	}, nil
}

func (p *CloudflareProvider) deleteRecordByID(ctx context.Context, zoneID, rawRecordID string) error {
	recID, err := validateSafePathID(rawRecordID, "record_id")
	if err != nil {
		return err
	}
	delPath := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, recID)
	delStatus, delBody, err := p.client.doJSON(ctx, http.MethodDelete, delPath, nil)
	if err != nil {
		return err
	}
	var delResp cfDeleteResponse
	if len(delBody) > 0 {
		if decErr := decodeExternalJSON(delBody, &delResp); decErr != nil {
			if delStatus < 200 || delStatus >= 300 {
				return p.formatErrors(delStatus, nil)
			}
			return fmt.Errorf("cloudflare decode delete response: %w", sanitizeError(decErr, p.apiToken))
		}
	} else if delStatus >= 200 && delStatus < 300 {
		delResp.Success = true
	}
	if delStatus < 200 || delStatus >= 300 || !delResp.Success {
		return p.formatErrors(delStatus, delResp.Errors)
	}
	return nil
}

func (p *CloudflareProvider) updateRecord(ctx context.Context, zoneID string, vr validatedDNSRecord, existing cfDNSRecordPayload) (DNSRecordChange, error) {
	recID, err := validateSafePathID(existing.ID, "record_id")
	if err != nil {
		return DNSRecordChange{}, err
	}
	newTTL := vr.ttl
	if newTTL == 0 {
		newTTL = existing.TTL
		if newTTL == 0 {
			newTTL = 1
		}
	}
	newProxied := existing.Proxied
	if vr.proxied != nil {
		newProxied = *vr.proxied
	}

	// Cloudflare enforces ttl=1 (auto) for proxied records; avoid redundant PUTs when only TTL differs.
	ttlMatches := existing.TTL == newTTL || (newProxied && existing.Proxied && existing.TTL == 1)
	if canonicalIPMatch(existing.Content, vr.content) && ttlMatches && existing.Proxied == newProxied {
		return DNSRecordChange{
			ZoneID:          zoneID,
			RecordID:        recID,
			Type:            vr.recType,
			Name:            vr.name,
			Created:         false,
			Unchanged:       true,
			PreviousContent: existing.Content,
			PreviousTTL:     existing.TTL,
			PreviousProxied: existing.Proxied,
			NewContent:      existing.Content,
			NewTTL:          existing.TTL,
			NewProxied:      existing.Proxied,
		}, nil
	}

	payload := cfDNSRecordPayload{
		Type:    vr.recType,
		Name:    vr.name,
		Content: vr.content,
		TTL:     newTTL,
		Proxied: newProxied,
	}
	putPath := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, recID)
	putStatus, putBody, err := p.client.doJSON(ctx, http.MethodPut, putPath, payload)
	if err != nil {
		return DNSRecordChange{}, err
	}
	res, err := p.decodeSingleRecordResponse("update", putStatus, putBody)
	if err != nil {
		return DNSRecordChange{}, err
	}
	return DNSRecordChange{
		ZoneID:          zoneID,
		RecordID:        res.ID,
		Type:            vr.recType,
		Name:            vr.name,
		Created:         false,
		PreviousContent: existing.Content,
		PreviousTTL:     existing.TTL,
		PreviousProxied: existing.Proxied,
		NewContent:      res.Content,
		NewTTL:          res.TTL,
		NewProxied:      res.Proxied,
	}, nil
}

func (p *CloudflareProvider) createRecord(ctx context.Context, zoneID string, vr validatedDNSRecord) (DNSRecordChange, error) {
	newTTL := vr.ttl
	if newTTL == 0 {
		newTTL = 1
	}
	newProxied := false
	if vr.proxied != nil {
		newProxied = *vr.proxied
	}
	payload := cfDNSRecordPayload{
		Type:    vr.recType,
		Name:    vr.name,
		Content: vr.content,
		TTL:     newTTL,
		Proxied: newProxied,
	}
	res, err := p.createRawRecord(ctx, zoneID, payload)
	if err != nil {
		return DNSRecordChange{}, err
	}
	return DNSRecordChange{
		ZoneID:     zoneID,
		RecordID:   res.ID,
		Type:       vr.recType,
		Name:       vr.name,
		Created:    true,
		NewContent: res.Content,
		NewTTL:     res.TTL,
		NewProxied: res.Proxied,
	}, nil
}

func (p *CloudflareProvider) createRawRecord(ctx context.Context, zoneID string, payload cfDNSRecordPayload) (*cfDNSRecordPayload, error) {
	postPath := fmt.Sprintf("/zones/%s/dns_records", zoneID)
	postStatus, postBody, err := p.client.doJSON(ctx, http.MethodPost, postPath, payload)
	if err != nil {
		return nil, err
	}
	return p.decodeSingleRecordResponse("create", postStatus, postBody)
}

func (p *CloudflareProvider) decodeSingleRecordResponse(action string, status int, body []byte) (*cfDNSRecordPayload, error) {
	var resp cfSingleResponse
	if err := decodeExternalJSON(body, &resp); err != nil {
		if status < 200 || status >= 300 {
			return nil, p.formatErrors(status, nil)
		}
		return nil, fmt.Errorf("cloudflare decode %s response: %w", action, sanitizeError(err, p.apiToken))
	}
	if status < 200 || status >= 300 || !resp.Success || resp.Result == nil ||
		strings.TrimSpace(resp.Result.ID) == "" || strings.TrimSpace(resp.Result.Content) == "" {
		return nil, p.formatErrors(status, resp.Errors)
	}
	return resp.Result, nil
}

// TestConnection verifies Cloudflare API reachability and credentials.
// When a default zone_id is configured, it fetches GET /zones/{zone_id};
// otherwise it verifies the token via GET /user/tokens/verify (status == "active").
func (p *CloudflareProvider) TestConnection(ctx context.Context) (ConnectionTestResult, error) {
	if p.zoneID != "" {
		return p.testZoneConnection(ctx, p.zoneID)
	}
	return p.testTokenVerify(ctx)
}

func (p *CloudflareProvider) testZoneConnection(ctx context.Context, zoneID string) (ConnectionTestResult, error) {
	start := time.Now()
	status, body, err := p.client.doJSON(ctx, http.MethodGet, "/zones/"+zoneID, nil)
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}

	var resp struct {
		Success bool         `json:"success"`
		Errors  []cfAPIError `json:"errors"`
		Result  *struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"result"`
	}
	if decErr := decodeExternalJSON(body, &resp); decErr != nil {
		if status < 200 || status >= 300 {
			return failedConnectionResult(latencyMs, p.formatErrors(status, nil), p.apiToken)
		}
		errOut := fmt.Errorf("cloudflare decode zone response: %w", sanitizeError(decErr, p.apiToken))
		return failedConnectionResult(latencyMs, errOut, p.apiToken)
	}
	if status < 200 || status >= 300 || !resp.Success || resp.Result == nil {
		return failedConnectionResult(latencyMs, p.formatErrors(status, resp.Errors), p.apiToken)
	}

	hint := sanitizeTestMessage(resp.Result.Name, 128, p.apiToken)
	if hint == "" {
		hint = zoneID
	}
	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Cloudflare zone reachable",
		AccountHint: hint,
	}, nil
}

func (p *CloudflareProvider) testTokenVerify(ctx context.Context) (ConnectionTestResult, error) {
	start := time.Now()
	status, body, err := p.client.doJSON(ctx, http.MethodGet, "/user/tokens/verify", nil)
	latencyMs := max(time.Since(start).Milliseconds(), 0)
	if err != nil {
		return failedConnectionResult(latencyMs, err, p.apiToken)
	}

	var resp struct {
		Success bool         `json:"success"`
		Errors  []cfAPIError `json:"errors"`
		Result  *struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"result"`
	}
	if decErr := decodeExternalJSON(body, &resp); decErr != nil {
		if status < 200 || status >= 300 {
			return failedConnectionResult(latencyMs, p.formatErrors(status, nil), p.apiToken)
		}
		errOut := fmt.Errorf("cloudflare decode token verify response: %w", sanitizeError(decErr, p.apiToken))
		return failedConnectionResult(latencyMs, errOut, p.apiToken)
	}
	if status < 200 || status >= 300 || !resp.Success || resp.Result == nil {
		return failedConnectionResult(latencyMs, p.formatErrors(status, resp.Errors), p.apiToken)
	}
	if !strings.EqualFold(strings.TrimSpace(resp.Result.Status), "active") {
		tokenErr := fmt.Errorf("cloudflare API token status is %q (expected active)", sanitizeTestMessage(resp.Result.Status, 64, p.apiToken))
		return failedConnectionResult(latencyMs, tokenErr, p.apiToken)
	}

	return ConnectionTestResult{
		OK:          true,
		LatencyMs:   latencyMs,
		Detail:      "Cloudflare API token verified",
		AccountHint: "token active",
	}, nil
}

const (
	cfZonesPerPage = 50
	cfMaxZonePages = 10
)

type cfZoneItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type cfZonesListResponse struct {
	Success    bool         `json:"success"`
	Errors     []cfAPIError `json:"errors"`
	Result     []cfZoneItem `json:"result"`
	ResultInfo *struct {
		Page       int `json:"page"`
		PerPage    int `json:"per_page"`
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

// ListZones enumerates DNS zones accessible to the configured Cloudflare API token
// via GET /zones with bounded pagination.
func (p *CloudflareProvider) ListZones(ctx context.Context) ([]DNSZone, error) {
	seen := make(map[string]struct{})
	zones := make([]DNSZone, 0)

	for page := 1; page <= cfMaxZonePages; page++ {
		pageZones, hasMore, err := p.fetchZonesPage(ctx, page)
		if err != nil {
			return nil, err
		}
		for _, z := range pageZones {
			if _, dup := seen[z.ID]; dup {
				continue
			}
			seen[z.ID] = struct{}{}
			zones = append(zones, z)
		}
		if !hasMore {
			break
		}
	}

	sort.Slice(zones, func(i, j int) bool {
		ni := strings.ToLower(zones[i].Name)
		nj := strings.ToLower(zones[j].Name)
		if ni != nj {
			return ni < nj
		}
		return zones[i].ID < zones[j].ID
	})
	return zones, nil
}

func (p *CloudflareProvider) fetchZonesPage(ctx context.Context, page int) ([]DNSZone, bool, error) {
	path := fmt.Sprintf("/zones?per_page=%d&page=%d", cfZonesPerPage, page)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, false, sanitizeError(err, p.apiToken)
	}

	var resp cfZonesListResponse
	if decErr := decodeExternalJSON(body, &resp); decErr != nil {
		if status < 200 || status >= 300 {
			return nil, false, p.formatErrors(status, nil)
		}
		return nil, false, fmt.Errorf("cloudflare decode zones response: %w", sanitizeError(decErr, p.apiToken))
	}
	if status < 200 || status >= 300 || !resp.Success {
		return nil, false, p.formatErrors(status, resp.Errors)
	}

	out := make([]DNSZone, 0, len(resp.Result))
	for _, item := range resp.Result {
		id, idErr := validateSafePathID(strings.TrimSpace(item.ID), "zone_id")
		name := sanitizeTestMessage(item.Name, 253, p.apiToken)
		if idErr != nil || name == "" {
			continue
		}
		out = append(out, DNSZone{
			ID:     id,
			Name:   name,
			Status: sanitizeTestMessage(item.Status, 32, p.apiToken),
		})
	}
	hasMore := resp.ResultInfo != nil && resp.ResultInfo.TotalPages > page && len(resp.Result) >= cfZonesPerPage
	return out, hasMore, nil
}
