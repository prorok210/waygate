package singbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

const (
	// SingboxMasqueradeTypeFile serves static files from a local directory on unauthenticated HTTP/3 requests.
	SingboxMasqueradeTypeFile = "file"
	// SingboxMasqueradeTypeProxy reverse-proxies unauthenticated HTTP/3 requests to an upstream HTTP(S) URL.
	SingboxMasqueradeTypeProxy = "proxy"
	// SingboxMasqueradeTypeString responds to unauthenticated HTTP/3 requests with a fixed HTTP response.
	SingboxMasqueradeTypeString = "string"

	maxSingboxMasqueradeHeaders      = 32
	maxSingboxMasqueradeHeaderName   = 128
	maxSingboxMasqueradeHeaderValue  = 2048
	maxSingboxMasqueradeContentBytes = 65536
)

// Masquerade configures Hysteria 2 HTTP/3 masquerade responses for active-probing resilience.
// It accepts either a URL string ("http://...", "https://...", or "file:///...") or a structured
// sing-box masquerade object ("file", "proxy", or "string").
type Masquerade struct {
	Raw         string            `json:"-"`
	Type        string            `json:"type,omitempty"`
	Directory   string            `json:"directory,omitempty"`
	URL         string            `json:"url,omitempty"`
	RewriteHost bool              `json:"rewrite_host,omitempty"`
	StatusCode  int               `json:"status_code,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Content     string            `json:"content,omitempty"`
	isObject    bool
}

type singboxMasqueradeObject struct {
	Type        string            `json:"type,omitempty"`
	Directory   string            `json:"directory,omitempty"`
	URL         string            `json:"url,omitempty"`
	RewriteHost bool              `json:"rewrite_host,omitempty"`
	StatusCode  int               `json:"status_code,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Content     string            `json:"content,omitempty"`
}

func (m *Masquerade) isObjectForm() bool {
	if m == nil {
		return false
	}
	return m.isObject || m.Type != "" || m.Directory != "" || m.URL != "" ||
		m.RewriteHost || m.StatusCode != 0 || len(m.Headers) > 0 || m.Content != ""
}

// IsEmptyString reports whether m is nil or represents a blank string masquerade value.
func (m *Masquerade) IsEmptyString() bool {
	return m == nil || (!m.isObjectForm() && strings.TrimSpace(m.Raw) == "")
}

// Clone returns a deep copy of m, or nil if m is nil.
func (m *Masquerade) Clone() *Masquerade {
	if m == nil {
		return nil
	}
	cp := *m
	if m.Headers != nil {
		cp.Headers = maps.Clone(m.Headers)
	}
	return &cp
}

// UnmarshalJSON decodes either a JSON string URL or a strict sing-box masquerade object.
func (m *Masquerade) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*m = Masquerade{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid masquerade string: %w", err)
		}
		*m = Masquerade{Raw: s}
		return nil
	}
	if trimmed[0] != '{' {
		return errors.New("masquerade must be a URL string or a structured object")
	}

	var obj singboxMasqueradeObject
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return fmt.Errorf("invalid masquerade object: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("masquerade object must contain a single JSON object")
	}
	*m = Masquerade{
		Type:        obj.Type,
		Directory:   obj.Directory,
		URL:         obj.URL,
		RewriteHost: obj.RewriteHost,
		StatusCode:  obj.StatusCode,
		Headers:     obj.Headers,
		Content:     obj.Content,
		isObject:    true,
	}
	return nil
}

// MarshalJSON encodes string masquerades as JSON strings and structured masquerades as objects.
func (m Masquerade) MarshalJSON() ([]byte, error) {
	if !m.isObjectForm() {
		return json.Marshal(m.Raw)
	}
	return json.Marshal(singboxMasqueradeObject{
		Type:        m.Type,
		Directory:   m.Directory,
		URL:         m.URL,
		RewriteHost: m.RewriteHost,
		StatusCode:  m.StatusCode,
		Headers:     m.Headers,
		Content:     m.Content,
	})
}

// ToWireValue converts m into the JSON-serializable value emitted into sing-box Hysteria 2 inbounds.
func (m *Masquerade) ToWireValue() any {
	if m == nil {
		return nil
	}
	if !m.isObjectForm() {
		if m.Raw == "" {
			return nil
		}
		return m.Raw
	}
	switch m.Type {
	case SingboxMasqueradeTypeFile:
		return map[string]any{
			"type":      SingboxMasqueradeTypeFile,
			"directory": m.Directory,
		}
	case SingboxMasqueradeTypeProxy:
		out := map[string]any{
			"type": SingboxMasqueradeTypeProxy,
			"url":  m.URL,
		}
		if m.RewriteHost {
			out["rewrite_host"] = true
		}
		return out
	case SingboxMasqueradeTypeString:
		out := map[string]any{
			"type": SingboxMasqueradeTypeString,
		}
		if m.StatusCode != 0 {
			out["status_code"] = m.StatusCode
		}
		if len(m.Headers) > 0 {
			out["headers"] = maps.Clone(m.Headers)
		}
		if m.Content != "" {
			out["content"] = m.Content
		}
		return out
	default:
		return nil
	}
}

func validateSingboxMasquerade(inb *InboundConfig) error {
	m := inb.Masquerade
	if m == nil {
		return nil
	}
	if !m.isObjectForm() {
		return validateSingboxMasqueradeString(inb)
	}
	if m.Raw != "" {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade cannot mix string and object forms", inb.Tag)
	}
	return validateSingboxMasqueradeObject(m, inb.Tag)
}

func validateSingboxMasqueradeString(inb *InboundConfig) error {
	raw := strings.TrimSpace(inb.Masquerade.Raw)
	if raw == "" {
		inb.Masquerade = nil
		return nil
	}
	if topology.ContainsAnyControl(raw) {
		return fmt.Errorf("xray: singbox client_inbound %q invalid masquerade URL", inb.Tag)
	}
	if strings.HasPrefix(strings.ToLower(raw), "file:") {
		if err := validateSingboxMasqueradeFileURL(raw, inb.Tag); err != nil {
			return err
		}
		inb.Masquerade.Raw = raw
		return nil
	}
	if err := validateSingboxMasqueradeProxyURL(raw, "masquerade", inb.Tag); err != nil {
		return err
	}
	inb.Masquerade.Raw = raw
	return nil
}

func validateSingboxMasqueradeFileURL(raw, tag string) error {
	if !strings.HasPrefix(raw, "file:///") {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade file:// URL must use an absolute path starting with file:///", tag)
	}
	if strings.ContainsAny(raw, "?#") {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade file:// URL must not include host, userinfo, query, or fragment", tag)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Host != "" || u.Opaque != "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade file:// URL must not include host, userinfo, query, or fragment", tag)
	}
	rawPath := strings.TrimPrefix(raw, "file://")
	if err := topology.ValidateMasqueradeDir(rawPath, "masquerade"); err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", tag, err)
	}
	if err := topology.ValidateMasqueradeDir(u.Path, "masquerade"); err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", tag, err)
	}
	return nil
}

func validateSingboxMasqueradeProxyURL(raw, fieldName, tag string) error {
	if raw == "" || topology.ContainsAnyControl(raw) {
		return fmt.Errorf("xray: singbox client_inbound %q %s must be a valid http:// or https:// URL", tag, fieldName)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return fmt.Errorf("xray: singbox client_inbound %q %s must be a valid http:// or https:// URL", tag, fieldName)
	}
	if u.User != nil {
		return fmt.Errorf("xray: singbox client_inbound %q %s must not contain embedded userinfo", tag, fieldName)
	}
	if _, err := upstream.ValidateProbeURL(raw, upstream.ValidateOptions{}); err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q %s rejected: %w", tag, fieldName, err)
	}
	return nil
}

func validateSingboxMasqueradeObject(m *Masquerade, tag string) error {
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
	switch m.Type {
	case SingboxMasqueradeTypeFile:
		return validateSingboxMasqueradeFileObj(m, tag)
	case SingboxMasqueradeTypeProxy:
		return validateSingboxMasqueradeProxyObj(m, tag)
	case SingboxMasqueradeTypeString:
		return validateSingboxMasqueradeStringObj(m, tag)
	default:
		return fmt.Errorf("xray: singbox client_inbound %q masquerade.type must be one of file, proxy, string", tag)
	}
}

func validateSingboxMasqueradeFileObj(m *Masquerade, tag string) error {
	if m.URL != "" || m.RewriteHost || m.StatusCode != 0 || len(m.Headers) > 0 || m.Content != "" {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade type=file only allows directory", tag)
	}
	m.Directory = strings.TrimSpace(m.Directory)
	if err := topology.ValidateMasqueradeDir(m.Directory, "masquerade.directory"); err != nil {
		return fmt.Errorf("xray: singbox client_inbound %q: %w", tag, err)
	}
	return nil
}

func validateSingboxMasqueradeProxyObj(m *Masquerade, tag string) error {
	if m.Directory != "" || m.StatusCode != 0 || len(m.Headers) > 0 || m.Content != "" {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade type=proxy only allows url and rewrite_host", tag)
	}
	m.URL = strings.TrimSpace(m.URL)
	return validateSingboxMasqueradeProxyURL(m.URL, "masquerade.url", tag)
}

func validateSingboxMasqueradeStringObj(m *Masquerade, tag string) error {
	if m.Directory != "" || m.URL != "" || m.RewriteHost {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade type=string only allows status_code, headers, and content", tag)
	}
	if m.StatusCode != 0 && (m.StatusCode < 100 || m.StatusCode > 599) {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade.status_code must be between 100 and 599", tag)
	}
	if err := validateSingboxMasqueradeHeaders(m.Headers, tag); err != nil {
		return err
	}
	if len(m.Content) > maxSingboxMasqueradeContentBytes {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade.content exceeds %d bytes", tag, maxSingboxMasqueradeContentBytes)
	}
	if containsDisallowedContentControl(m.Content) {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade.content contains invalid control characters", tag)
	}
	return nil
}

func validateSingboxMasqueradeHeaders(headers map[string]string, tag string) error {
	if len(headers) > maxSingboxMasqueradeHeaders {
		return fmt.Errorf("xray: singbox client_inbound %q masquerade.headers exceeds %d entries", tag, maxSingboxMasqueradeHeaders)
	}
	for k, v := range headers {
		if !isValidHTTPHeaderToken(k) {
			return fmt.Errorf("xray: singbox client_inbound %q masquerade.headers has invalid header name %q", tag, k)
		}
		if len(v) > maxSingboxMasqueradeHeaderValue || topology.ContainsAnyControl(v) {
			return fmt.Errorf("xray: singbox client_inbound %q masquerade.headers[%q] has invalid value", tag, k)
		}
	}
	return nil
}

func isValidHTTPHeaderToken(name string) bool {
	if name == "" || len(name) > maxSingboxMasqueradeHeaderName {
		return false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b <= 0x20 || b >= 0x7f || b == ':' || strings.IndexByte(`()<>@,;\"/[]?={}`, b) >= 0 {
			return false
		}
	}
	return true
}

func containsDisallowedContentControl(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < 0x20 && b != '\n' && b != '\r' && b != '\t') || b == 0x7f {
			return true
		}
	}
	return false
}

// CloneAny implements topology.MasqueradeCloneable.
func (m *Masquerade) CloneAny() any {
	return m.Clone()
}
