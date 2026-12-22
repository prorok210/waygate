package ipmgmt

import (
	"context"
	"slices"
	"strings"
	"sync"
)

// ProviderCategory identifies the category of a provider ("dns").
type ProviderCategory string

const (
	// CategoryDNS represents DNS record management providers.
	CategoryDNS ProviderCategory = "dns"
)

// ProviderSource identifies the origin of a provider descriptor.
type ProviderSource string

const (
	// SourceBuiltin identifies built-in providers compiled into waygated.
	SourceBuiltin ProviderSource = "builtin"
)

// FieldType defines the UI input type for a provider configuration field.
type FieldType string

const (
	// FieldTypeText renders a standard single-line text input.
	FieldTypeText FieldType = "text"
	// FieldTypePassword renders a masked password input for secrets.
	FieldTypePassword FieldType = "password"
	// FieldTypeSelect renders an enumerated dropdown selector.
	FieldTypeSelect FieldType = "select"
)

// FieldDescriptor describes one configurable field in a provider schema.
type FieldDescriptor struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Secret      bool      `json:"secret"`
	Required    bool      `json:"required"`
	Advanced    bool      `json:"advanced,omitempty"`
	Placeholder string    `json:"placeholder,omitempty"`
	Options     []string  `json:"options,omitempty"`
}

// ProviderDescriptor advertises metadata, capabilities, and configuration fields
// for a built-in DNS provider.
type ProviderDescriptor struct {
	Kind         string            `json:"kind"`
	Category     ProviderCategory  `json:"category"`
	DisplayName  string            `json:"display_name"`
	Description  string            `json:"description"`
	Source       ProviderSource    `json:"source"`
	Capabilities Capabilities      `json:"capabilities"`
	Fields       []FieldDescriptor `json:"fields"`
	NodeFields   []FieldDescriptor `json:"node_fields,omitempty"`
}

// Registry holds built-in DNS provider descriptors.
type Registry struct {
	mu       sync.RWMutex
	builtins map[string]ProviderDescriptor
	order    []string
}

// NewRegistry returns a Registry pre-populated with all built-in DNS providers.
func NewRegistry() *Registry {
	descriptors := builtinDescriptors()
	builtins := make(map[string]ProviderDescriptor, len(descriptors))
	order := make([]string, 0, len(descriptors))
	for _, d := range descriptors {
		builtins[d.Kind] = cloneDescriptor(d)
		order = append(order, d.Kind)
	}
	return &Registry{
		builtins: builtins,
		order:    order,
	}
}

// DefaultCatalog returns a Registry containing all built-in DNS providers.
func DefaultCatalog() *Registry {
	return NewRegistry()
}

// ListDescriptors returns all built-in descriptors in deterministic order.
func (r *Registry) ListDescriptors() []ProviderDescriptor {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ProviderDescriptor, 0, len(r.order))
	for _, kind := range r.order {
		if d, ok := r.builtins[kind]; ok {
			out = append(out, cloneDescriptor(d))
		}
	}
	return out
}

// GetDescriptor looks up a provider descriptor by kind.
func (r *Registry) GetDescriptor(kind string) (ProviderDescriptor, bool) {
	if r == nil {
		return ProviderDescriptor{}, false
	}
	norm := strings.ToLower(strings.TrimSpace(kind))
	r.mu.RLock()
	defer r.mu.RUnlock()

	if d, ok := r.builtins[norm]; ok {
		return cloneDescriptor(d), true
	}
	return ProviderDescriptor{}, false
}

// NewProvider instantiates and validates a built-in DNS provider by kind.
func (r *Registry) NewProvider(kind string, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	return r.NewProviderContext(context.Background(), kind, cfg, opts...)
}

// NewProviderContext instantiates and validates a built-in DNS provider by kind.
func (r *Registry) NewProviderContext(_ context.Context, kind string, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	return NewProvider(strings.ToLower(strings.TrimSpace(kind)), cfg, opts...)
}

func cloneFields(fields []FieldDescriptor) []FieldDescriptor {
	if fields == nil {
		return nil
	}
	out := make([]FieldDescriptor, len(fields))
	for i, f := range fields {
		out[i] = f
		if f.Options != nil {
			out[i].Options = slices.Clone(f.Options)
		}
	}
	return out
}

func cloneDescriptor(d ProviderDescriptor) ProviderDescriptor {
	out := d
	out.Fields = cloneFields(d.Fields)
	out.NodeFields = cloneFields(d.NodeFields)
	return out
}

func builtinDescriptors() []ProviderDescriptor {
	return []ProviderDescriptor{
		cloudflareDescriptor(),
	}
}

func cloudflareDescriptor() ProviderDescriptor {
	return ProviderDescriptor{
		Kind:        ProviderKindCloudflare,
		Category:    CategoryDNS,
		DisplayName: "Cloudflare DNS",
		Description: "Cloudflare API v4 A/AAAA and ACME DNS-01 TXT record management.",
		Source:      SourceBuiltin,
		Capabilities: Capabilities{
			CanManageDNS: true,
			CanManageTXT: true,
		},
		Fields: []FieldDescriptor{
			{Key: "api_token", Label: "API Token", Type: FieldTypePassword, Secret: true, Required: true},
			{Key: "zone_id", Label: "Default Zone ID", Type: FieldTypeText, Required: false, Placeholder: "zone-example-001"},
			{Key: "base_url", Label: "API Base URL", Type: FieldTypeText, Advanced: true, Placeholder: DefaultCloudflareBaseURL},
		},
		NodeFields: []FieldDescriptor{
			{Key: "record_name", Label: "Record Name", Type: FieldTypeText, Placeholder: "edge-1.example.com"},
			{Key: "zone_id", Label: "Zone ID", Type: FieldTypeText, Placeholder: "zone-example-001"},
			{Key: "proxied", Label: "Proxied", Type: FieldTypeSelect, Advanced: true, Placeholder: "false", Options: []string{"false", "true"}},
			{Key: "ttl", Label: "TTL (seconds)", Type: FieldTypeText, Advanced: true, Placeholder: "120"},
		},
	}
}
