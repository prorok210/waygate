package ipmgmt

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// DefaultCloudflareBaseURL is the official Cloudflare API v4 base URL.
const DefaultCloudflareBaseURL = "https://api.cloudflare.com/client/v4"

var cloudflareAllowedKeys = map[string]struct{}{
	"api_token": {},
	"zone_id":   {},
	"base_url":  {},
}

// CloudflareProvider implements DNSProvider for Cloudflare API v4.
// It looks up existing A/AAAA records by FQDN, updates or creates them, and
// returns previous IP/TTL/proxied metadata for exact fail-closed rollback.
type CloudflareProvider struct {
	client   *apiClient
	apiToken string
	zoneID   string
	baseURL  string
}

func newCloudflareProvider(cfg map[string]string, opts providerOptions) (*CloudflareProvider, error) {
	p := &CloudflareProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}

	token, err := validateToken(cfg["api_token"], "api_token")
	if err != nil {
		return nil, err
	}
	zoneID, err := validateSafePathID(cfg["zone_id"], "zone_id")
	if err != nil {
		return nil, err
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

	client, err := newAPIClient(baseURL, "Authorization", "Bearer "+token, []string{token}, opts)
	if err != nil {
		return nil, err
	}

	p.client = client
	p.apiToken = token
	p.zoneID = zoneID
	p.baseURL = baseURL
	return p, nil
}

// Kind returns "cloudflare".
func (p *CloudflareProvider) Kind() string {
	return ProviderKindCloudflare
}

// Capabilities advertises DNS management without cloud IP allocation.
func (p *CloudflareProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:    false,
		CanManageDNS:     true,
		RequiresManualIP: false,
	}
}

// ValidateConfig validates Cloudflare provider configuration fail-closed.
func (p *CloudflareProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, cloudflareAllowedKeys); err != nil {
		return err
	}
	if _, err := validateToken(cfg["api_token"], "api_token"); err != nil {
		return err
	}
	if _, err := validateSafePathID(cfg["zone_id"], "zone_id"); err != nil {
		return err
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
	listPath := fmt.Sprintf(
		"/zones/%s/dns_records?type=%s&name=%s",
		zoneID,
		url.QueryEscape(vr.recType),
		url.QueryEscape(vr.name),
	)
	status, body, err := p.client.doJSON(ctx, http.MethodGet, listPath, nil)
	if err != nil {
		return DNSRecordChange{}, false, err
	}

	var listResp cfListResponse
	if err := decodeExternalJSON(body, &listResp); err != nil {
		if status < 200 || status >= 300 {
			return DNSRecordChange{}, false, p.formatErrors(status, nil)
		}
		return DNSRecordChange{}, false, fmt.Errorf("cloudflare decode list response: %w", sanitizeError(err, p.apiToken))
	}
	if status < 200 || status >= 300 || !listResp.Success {
		return DNSRecordChange{}, false, p.formatErrors(status, listResp.Errors)
	}
	if len(listResp.Result) > 1 {
		return DNSRecordChange{}, false, fmt.Errorf("cloudflare lookup %s %s returned %d records; refusing ambiguous mutation", vr.recType, vr.name, len(listResp.Result))
	}

	if vr.del {
		if len(listResp.Result) == 0 {
			return DNSRecordChange{}, false, nil
		}
		existing := listResp.Result[0]
		recID, err := validateSafePathID(existing.ID, "record_id")
		if err != nil {
			return DNSRecordChange{}, false, err
		}
		delPath := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, recID)
		delStatus, delBody, err := p.client.doJSON(ctx, http.MethodDelete, delPath, nil)
		if err != nil {
			return DNSRecordChange{}, false, err
		}
		var delResp cfDeleteResponse
		if len(delBody) > 0 {
			if decErr := decodeExternalJSON(delBody, &delResp); decErr != nil {
				if delStatus < 200 || delStatus >= 300 {
					return DNSRecordChange{}, false, p.formatErrors(delStatus, nil)
				}
				return DNSRecordChange{}, false, fmt.Errorf("cloudflare decode delete response: %w", sanitizeError(decErr, p.apiToken))
			}
		} else if delStatus >= 200 && delStatus < 300 {
			delResp.Success = true
		}
		if delStatus < 200 || delStatus >= 300 || !delResp.Success {
			return DNSRecordChange{}, false, p.formatErrors(delStatus, delResp.Errors)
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
		}, true, nil
	}

	if len(listResp.Result) == 1 {
		existing := listResp.Result[0]
		recID, err := validateSafePathID(existing.ID, "record_id")
		if err != nil {
			return DNSRecordChange{}, false, err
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
			return DNSRecordChange{}, false, err
		}
		var putResp cfSingleResponse
		if err := decodeExternalJSON(putBody, &putResp); err != nil {
			if putStatus < 200 || putStatus >= 300 {
				return DNSRecordChange{}, false, p.formatErrors(putStatus, nil)
			}
			return DNSRecordChange{}, false, fmt.Errorf("cloudflare decode update response: %w", sanitizeError(err, p.apiToken))
		}
		if putStatus < 200 || putStatus >= 300 || !putResp.Success || putResp.Result == nil || strings.TrimSpace(putResp.Result.ID) == "" || strings.TrimSpace(putResp.Result.Content) == "" {
			return DNSRecordChange{}, false, p.formatErrors(putStatus, putResp.Errors)
		}
		return DNSRecordChange{
			ZoneID:          zoneID,
			RecordID:        putResp.Result.ID,
			Type:            vr.recType,
			Name:            vr.name,
			Created:         false,
			PreviousContent: existing.Content,
			PreviousTTL:     existing.TTL,
			PreviousProxied: existing.Proxied,
			NewContent:      putResp.Result.Content,
			NewTTL:          putResp.Result.TTL,
			NewProxied:      putResp.Result.Proxied,
		}, true, nil
	}

	// Create new record when none exists.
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
	postPath := fmt.Sprintf("/zones/%s/dns_records", zoneID)
	postStatus, postBody, err := p.client.doJSON(ctx, http.MethodPost, postPath, payload)
	if err != nil {
		return DNSRecordChange{}, false, err
	}
	var postResp cfSingleResponse
	if err := decodeExternalJSON(postBody, &postResp); err != nil {
		if postStatus < 200 || postStatus >= 300 {
			return DNSRecordChange{}, false, p.formatErrors(postStatus, nil)
		}
		return DNSRecordChange{}, false, fmt.Errorf("cloudflare decode create response: %w", sanitizeError(err, p.apiToken))
	}
	if postStatus < 200 || postStatus >= 300 || !postResp.Success || postResp.Result == nil || strings.TrimSpace(postResp.Result.ID) == "" || strings.TrimSpace(postResp.Result.Content) == "" {
		return DNSRecordChange{}, false, p.formatErrors(postStatus, postResp.Errors)
	}
	return DNSRecordChange{
		ZoneID:     zoneID,
		RecordID:   postResp.Result.ID,
		Type:       vr.recType,
		Name:       vr.name,
		Created:    true,
		NewContent: postResp.Result.Content,
		NewTTL:     postResp.Result.TTL,
		NewProxied: postResp.Result.Proxied,
	}, true, nil
}
