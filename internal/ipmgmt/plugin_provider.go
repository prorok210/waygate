package ipmgmt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxPluginConfigValueLen = 4096
	maxPluginErrorSnippet   = 512
)

var errOutputLimitExceeded = errors.New("plugin output exceeds size limit")

type pluginRequest struct {
	ProtocolVersion int               `json:"protocol_version"`
	Action          string            `json:"action"`
	Config          map[string]string `json:"config,omitempty"`
	Payload         any               `json:"payload,omitempty"`
}

type pluginResponse struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int64
	overflow bool
}

func newLimitedBuffer(limit int64) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.overflow = true
		return 0, errOutputLimitExceeded
	}
	remaining := b.limit - int64(b.buf.Len())
	if int64(len(p)) > remaining {
		if remaining > 0 {
			_, _ = b.buf.Write(p[:remaining])
		}
		b.overflow = true
		return 0, errOutputLimitExceeded
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) Bytes() []byte {
	return b.buf.Bytes()
}

type pluginRunner struct {
	execPath  string
	timeout   time.Duration
	maxStdout int64
	maxStderr int64
}

func (r *pluginRunner) runAction(
	ctx context.Context,
	action string,
	cfg map[string]string,
	payload any,
	outResult any,
	secrets []string,
) error {
	if err := verifyExecutableNoSymlink(r.execPath); err != nil {
		return sanitizeError(err, secrets...)
	}

	reqBody, err := json.Marshal(pluginRequest{
		ProtocolVersion: PluginProtocolVersion,
		Action:          action,
		Config:          cfg,
		Payload:         payload,
	})
	if err != nil {
		return sanitizeError(fmt.Errorf("marshal plugin request: %w", err), secrets...)
	}
	defer clear(reqBody)

	opCtx, cancel := ensureBoundedContext(ctx, r.timeout)
	defer cancel()

	stdoutBuf, stderrBuf, runErr := r.execPlugin(opCtx, reqBody)
	if stdoutBuf.overflow {
		return fmt.Errorf("plugin %s stdout exceeds %d byte limit", action, r.maxStdout)
	}
	if stderrBuf.overflow {
		return fmt.Errorf("plugin %s stderr exceeds %d byte limit", action, r.maxStderr)
	}
	return decodePluginResult(action, stdoutBuf.Bytes(), stderrBuf.Bytes(), runErr, outResult, secrets)
}

func (r *pluginRunner) execPlugin(ctx context.Context, reqBody []byte) (*limitedBuffer, *limitedBuffer, error) {
	//nolint:gosec // G204: execPath is validated by checkNoSymlinkAncestors + Lstat (regular non-symlink non-world-writable executable) immediately before exec.
	cmd := exec.CommandContext(ctx, r.execPath)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	cmd.Dir = filepath.Dir(r.execPath)
	configurePluginProc(cmd)
	cmd.Stdin = bytes.NewReader(reqBody)

	stdoutBuf := newLimitedBuffer(r.maxStdout)
	stderrBuf := newLimitedBuffer(r.maxStderr)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	return stdoutBuf, stderrBuf, cmd.Run()
}

func ensureBoundedContext(ctx context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if fallback <= 0 {
		fallback = DefaultPluginOpTimeout
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, fallback)
}

func decodePluginResult(
	action string,
	stdoutRaw []byte,
	stderrRaw []byte,
	runErr error,
	outResult any,
	secrets []string,
) error {
	if len(bytes.TrimSpace(stdoutRaw)) == 0 {
		if runErr != nil {
			return formatPluginExecError(action, runErr, stderrRaw, secrets)
		}
		return fmt.Errorf("plugin %s returned empty output", action)
	}

	var resp pluginResponse
	if err := decodeExternalJSON(stdoutRaw, &resp); err != nil {
		if runErr != nil {
			return formatPluginExecError(action, runErr, stderrRaw, secrets)
		}
		return sanitizeError(fmt.Errorf("plugin %s invalid JSON response: %w", action, err), secrets...)
	}

	// Best-effort decode partial result on failure (e.g., partial DNS changes for rollback).
	if outResult != nil && len(bytes.TrimSpace(resp.Result)) > 0 {
		if decErr := decodeExternalJSON(resp.Result, outResult); decErr != nil && resp.OK && runErr == nil {
			return sanitizeError(fmt.Errorf("plugin %s invalid result payload: %w", action, decErr), secrets...)
		}
	}

	if !resp.OK {
		msg := boundSnippet(sanitizeString(resp.Error, secrets...))
		if msg == "" {
			msg = "plugin returned ok=false"
		}
		return fmt.Errorf("plugin %s failed: %s", action, msg)
	}
	if runErr != nil {
		return formatPluginExecError(action, runErr, stderrRaw, secrets)
	}
	return nil
}

func formatPluginExecError(action string, runErr error, stderrRaw []byte, secrets []string) error {
	stderrMsg := boundSnippet(sanitizeString(string(stderrRaw), secrets...))
	errMsg := sanitizeString(runErr.Error(), secrets...)
	if stderrMsg != "" {
		return fmt.Errorf("plugin %s failed: %s (%s)", action, errMsg, stderrMsg)
	}
	return fmt.Errorf("plugin %s failed: %s", action, errMsg)
}

func boundSnippet(s string) string {
	if len(s) <= maxPluginErrorSnippet {
		return s
	}
	return s[:maxPluginErrorSnippet] + "..."
}

type pluginProviderBase struct {
	entry  registeredPlugin
	runner *pluginRunner
	config map[string]string
}

// PluginVMProvider wraps an external "vm" plugin executable and implements IPProvider.
type PluginVMProvider struct {
	pluginProviderBase
}

// PluginDNSProvider wraps an external "dns" plugin executable and implements DNSProvider.
type PluginDNSProvider struct {
	pluginProviderBase
}

func newPluginProvider(ctx context.Context, entry registeredPlugin, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	var o providerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	timeout := o.timeout
	if timeout <= 0 {
		timeout = DefaultPluginOpTimeout
	}

	base := pluginProviderBase{
		entry: entry,
		runner: &pluginRunner{
			execPath:  entry.execPath,
			timeout:   timeout,
			maxStdout: MaxPluginStdoutBytes,
			maxStderr: MaxPluginStderrBytes,
		},
		config: cloneStringMap(cfg),
	}
	if err := base.ValidateConfigContext(ctx, base.config); err != nil {
		return nil, err
	}

	if entry.descriptor.Category == CategoryDNS {
		return &PluginDNSProvider{pluginProviderBase: base}, nil
	}
	return &PluginVMProvider{pluginProviderBase: base}, nil
}

// Kind returns the plugin's declared kind identifier.
func (p *pluginProviderBase) Kind() string {
	return p.entry.descriptor.Kind
}

// Capabilities returns the plugin's declared capabilities.
func (p *pluginProviderBase) Capabilities() Capabilities {
	return p.entry.descriptor.Capabilities
}

// ValidateConfig validates cfg against the plugin's field descriptors and executes
// the plugin's "validate" action.
func (p *pluginProviderBase) ValidateConfig(cfg map[string]string) error {
	return p.ValidateConfigContext(context.Background(), cfg)
}

// ValidateConfigContext validates cfg against the plugin's field descriptors and
// executes the plugin's "validate" action using ctx.
func (p *pluginProviderBase) ValidateConfigContext(ctx context.Context, cfg map[string]string) error {
	if err := validatePluginConfigAgainstDescriptor(p.entry.descriptor, cfg); err != nil {
		return err
	}
	secrets := p.collectSecrets(cfg)
	if err := p.runner.runAction(ctx, "validate", cfg, nil, nil, secrets); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return nil
}

func (p *pluginProviderBase) collectSecrets(cfg map[string]string) []string {
	var secrets []string
	for k := range p.entry.secretKeys {
		if v := p.config[k]; v != "" {
			secrets = append(secrets, v)
		}
		if v := cfg[k]; v != "" {
			secrets = append(secrets, v)
		}
	}
	return secrets
}

func validatePluginConfigAgainstDescriptor(desc ProviderDescriptor, cfg map[string]string) error {
	fieldsByKey := make(map[string]FieldDescriptor, len(desc.Fields))
	for _, f := range desc.Fields {
		fieldsByKey[f.Key] = f
	}
	for k, v := range cfg {
		if _, ok := fieldsByKey[k]; !ok {
			return fmt.Errorf("%w: unknown config key %q", ErrInvalidConfig, k)
		}
		if len(v) > maxPluginConfigValueLen || strings.ContainsRune(v, '\x00') {
			return fmt.Errorf("%w: invalid value for key %q", ErrInvalidConfig, k)
		}
	}
	for _, f := range desc.Fields {
		val := cfg[f.Key]
		if f.Required && strings.TrimSpace(val) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidConfig, f.Key)
		}
		if f.Type == FieldTypeSelect && strings.TrimSpace(val) != "" && !slices.Contains(f.Options, val) {
			return fmt.Errorf("%w: %s must be one of %v", ErrInvalidConfig, f.Key, f.Options)
		}
	}
	return nil
}

// AllocateIP allocates a public IPv4 or IPv6 address via the external VM plugin.
func (p *PluginVMProvider) AllocateIP(ctx context.Context, req AllocateRequest) (*AllocatedIP, error) {
	if !p.Capabilities().CanAllocateIP {
		return nil, fmt.Errorf("%w: plugin %q does not support IP allocation", ErrInvalidConfig, p.Kind())
	}
	if err := ValidateFamily(req.Family); err != nil {
		return nil, err
	}
	if hasControlChars(req.ServerID) || hasControlChars(req.Name) || hasControlChars(req.Datacenter) || hasControlChars(req.IPType) {
		return nil, fmt.Errorf("%w: allocate request contains control characters", ErrInvalidConfig)
	}

	var res AllocatedIP
	if err := p.runner.runAction(ctx, "allocate_ip", p.config, req, &res, p.collectSecrets(nil)); err != nil {
		return nil, err
	}
	res.ID = strings.TrimSpace(res.ID)
	if res.ID == "" || len(res.ID) > 128 || hasControlChars(res.ID) {
		return nil, fmt.Errorf("%w: plugin returned invalid allocated IP id", ErrInvalidConfig)
	}
	normIP, err := normalizeProviderIP(res.IP, req.Family)
	if err != nil {
		return nil, fmt.Errorf("plugin returned invalid %s address: %w", req.Family, err)
	}
	res.IP = normIP
	res.Family = req.Family
	return &res, nil
}

// AssignIP attaches an allocated IP to a server via the external VM plugin.
func (p *PluginVMProvider) AssignIP(ctx context.Context, req AssignRequest) error {
	if !p.Capabilities().CanAllocateIP {
		return fmt.Errorf("%w: plugin %q does not support IP assignment", ErrInvalidConfig, p.Kind())
	}
	if strings.TrimSpace(req.IPID) == "" || strings.TrimSpace(req.ServerID) == "" {
		return fmt.Errorf("%w: ip_id and server_id are required", ErrInvalidConfig)
	}
	if hasControlChars(req.IPID) || hasControlChars(req.ServerID) || hasControlChars(req.IPType) {
		return fmt.Errorf("%w: assign request contains control characters", ErrInvalidConfig)
	}
	if req.IP != "" {
		if _, _, err := ValidatePublicIP(req.IP); err != nil {
			return err
		}
	}
	return p.runner.runAction(ctx, "assign_ip", p.config, req, nil, p.collectSecrets(nil))
}

// ReleaseIP releases an allocated IP resource via the external VM plugin.
func (p *PluginVMProvider) ReleaseIP(ctx context.Context, ipID string) error {
	if !p.Capabilities().CanAllocateIP {
		return fmt.Errorf("%w: plugin %q does not support IP release", ErrInvalidConfig, p.Kind())
	}
	trimmed := strings.TrimSpace(ipID)
	if trimmed == "" || len(trimmed) > 128 || hasControlChars(trimmed) {
		return fmt.Errorf("%w: invalid ip_id", ErrInvalidConfig)
	}
	payload := map[string]string{"ip_id": trimmed}
	return p.runner.runAction(ctx, "release_ip", p.config, payload, nil, p.collectSecrets(nil))
}

type pluginDNSUpdateResult struct {
	Changes []DNSRecordChange `json:"changes"`
}

// UpdateRecords applies DNS A/AAAA record updates via the external DNS plugin,
// returning prior record state for fail-closed rollback (including partial changes on error).
func (p *PluginDNSProvider) UpdateRecords(ctx context.Context, req DNSUpdateRequest) ([]DNSRecordChange, error) {
	if !p.Capabilities().CanManageDNS {
		return nil, fmt.Errorf("%w: plugin %q does not support DNS updates", ErrInvalidConfig, p.Kind())
	}
	normReq, err := validatePluginDNSRequest(req)
	if err != nil {
		return nil, err
	}

	var res pluginDNSUpdateResult
	runErr := p.runner.runAction(ctx, "update_records", p.config, normReq, &res, p.collectSecrets(nil))
	if err := validatePluginDNSChanges(res.Changes); err != nil {
		if runErr != nil {
			return nil, runErr
		}
		return nil, err
	}
	if runErr != nil {
		return res.Changes, runErr
	}
	if len(res.Changes) == 0 {
		return nil, fmt.Errorf("%w: dns plugin returned zero record changes", ErrInvalidConfig)
	}
	return res.Changes, nil
}

func validatePluginDNSRequest(req DNSUpdateRequest) (DNSUpdateRequest, error) {
	if len(req.Records) == 0 {
		return DNSUpdateRequest{}, fmt.Errorf("%w: at least one DNS record is required", ErrInvalidConfig)
	}
	out := DNSUpdateRequest{
		ZoneID:  strings.TrimSpace(req.ZoneID),
		Records: make([]DNSRecord, len(req.Records)),
	}
	if hasControlChars(out.ZoneID) {
		return DNSUpdateRequest{}, fmt.Errorf("%w: zone_id contains control characters", ErrInvalidConfig)
	}
	for i, rec := range req.Records {
		normRec, err := validateSingleDNSRecord(rec)
		if err != nil {
			return DNSUpdateRequest{}, err
		}
		out.Records[i] = normRec
	}
	return out, nil
}

func validateSingleDNSRecord(rec DNSRecord) (DNSRecord, error) {
	recType := strings.ToUpper(strings.TrimSpace(rec.Type))
	var family string
	switch recType {
	case "A":
		family = FamilyIPv4
	case "AAAA":
		family = FamilyIPv6
	default:
		return DNSRecord{}, fmt.Errorf("%w: unsupported DNS record type %q", ErrInvalidConfig, rec.Type)
	}
	fqdn, err := ValidateFQDN(rec.Name)
	if err != nil {
		return DNSRecord{}, err
	}
	content := strings.TrimSpace(rec.Content)
	if !rec.Delete {
		addr, err := ValidatePublicIPFamily(content, family)
		if err != nil {
			return DNSRecord{}, err
		}
		content = addr.String()
	}
	return DNSRecord{
		Type:    recType,
		Name:    fqdn,
		Content: content,
		TTL:     rec.TTL,
		Proxied: rec.Proxied,
		Delete:  rec.Delete,
	}, nil
}

func validatePluginDNSChanges(changes []DNSRecordChange) error {
	for _, ch := range changes {
		if strings.TrimSpace(ch.RecordID) == "" || hasControlChars(ch.RecordID) {
			return fmt.Errorf("%w: dns plugin returned invalid record_id", ErrInvalidConfig)
		}
		if _, err := ValidateFQDN(ch.Name); err != nil {
			return fmt.Errorf("dns plugin returned invalid record name: %w", err)
		}
		var family string
		switch strings.ToUpper(strings.TrimSpace(ch.Type)) {
		case "A":
			family = FamilyIPv4
		case "AAAA":
			family = FamilyIPv6
		default:
			return fmt.Errorf("%w: dns plugin returned invalid record type %q", ErrInvalidConfig, ch.Type)
		}
		if !ch.Deleted {
			if _, err := ValidatePublicIPFamily(ch.NewContent, family); err != nil {
				return fmt.Errorf("dns plugin returned invalid new_content: %w", err)
			}
		}
	}
	return nil
}
