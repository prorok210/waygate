package ipmgmt

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// ProviderCategory identifies whether a provider manages VM IPs or DNS records.
type ProviderCategory string

const (
	// CategoryVM represents cloud VM / manual IP providers.
	CategoryVM ProviderCategory = "vm"
	// CategoryDNS represents DNS record management providers.
	CategoryDNS ProviderCategory = "dns"
)

// ProviderSource distinguishes compiled-in providers from external plugins.
type ProviderSource string

const (
	// SourceBuiltin identifies built-in providers compiled into waygated.
	SourceBuiltin ProviderSource = "builtin"
	// SourcePlugin identifies external executable plugins loaded from providers_dir.
	SourcePlugin ProviderSource = "plugin"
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
	Placeholder string    `json:"placeholder,omitempty"`
	Options     []string  `json:"options,omitempty"`
}

// ProviderDescriptor advertises metadata, capabilities, and configuration fields
// for a built-in or plugin provider.
type ProviderDescriptor struct {
	Kind         string            `json:"kind"`
	Category     ProviderCategory  `json:"category"`
	DisplayName  string            `json:"display_name"`
	Description  string            `json:"description"`
	Source       ProviderSource    `json:"source"`
	Capabilities Capabilities      `json:"capabilities"`
	Fields       []FieldDescriptor `json:"fields"`
}

type registeredPlugin struct {
	descriptor ProviderDescriptor
	execPath   string
	secretKeys map[string]bool
}

// Registry holds built-in provider descriptors and discovered external plugins.
type Registry struct {
	mu       sync.RWMutex
	builtins map[string]ProviderDescriptor
	order    []string
	plugins  map[string]registeredPlugin
}

// NewRegistry returns a Registry pre-populated with all built-in providers.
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
		plugins:  make(map[string]registeredPlugin),
	}
}

// DefaultCatalog returns a Registry containing only the built-in providers.
func DefaultCatalog() *Registry {
	return NewRegistry()
}

// ListDescriptors returns all built-in and plugin descriptors in deterministic order.
func (r *Registry) ListDescriptors() []ProviderDescriptor {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ProviderDescriptor, 0, len(r.order)+len(r.plugins))
	for _, kind := range r.order {
		if d, ok := r.builtins[kind]; ok {
			out = append(out, cloneDescriptor(d))
		}
	}
	pluginKinds := make([]string, 0, len(r.plugins))
	for kind := range r.plugins {
		pluginKinds = append(pluginKinds, kind)
	}
	slices.Sort(pluginKinds)
	for _, kind := range pluginKinds {
		out = append(out, cloneDescriptor(r.plugins[kind].descriptor))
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
	if p, ok := r.plugins[norm]; ok {
		return cloneDescriptor(p.descriptor), true
	}
	return ProviderDescriptor{}, false
}

// NewProvider instantiates and validates a built-in or plugin provider by kind.
func (r *Registry) NewProvider(kind string, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	return r.NewProviderContext(context.Background(), kind, cfg, opts...)
}

// NewProviderContext instantiates and validates a built-in or plugin provider by kind,
// propagating ctx cancellation/deadlines to plugin validation calls.
func (r *Registry) NewProviderContext(ctx context.Context, kind string, cfg map[string]string, opts ...ProviderOption) (Provider, error) {
	norm := strings.ToLower(strings.TrimSpace(kind))
	if r != nil {
		r.mu.RLock()
		plugin, isPlugin := r.plugins[norm]
		_, isBuiltin := r.builtins[norm]
		r.mu.RUnlock()

		if isPlugin {
			return newPluginProvider(ctx, plugin, cfg, opts...)
		}
		if isBuiltin {
			return NewProvider(norm, cfg, opts...)
		}
	}
	return NewProvider(norm, cfg, opts...)
}

func (r *Registry) registerPluginEntry(entry registeredPlugin) error {
	kind := entry.descriptor.Kind
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.builtins[kind]; exists {
		return fmt.Errorf("%w: plugin kind %q collides with built-in provider", ErrInvalidConfig, kind)
	}
	if _, exists := r.plugins[kind]; exists {
		return fmt.Errorf("%w: duplicate plugin kind %q", ErrInvalidConfig, kind)
	}
	r.plugins[kind] = entry
	return nil
}

func cloneDescriptor(d ProviderDescriptor) ProviderDescriptor {
	out := d
	out.Capabilities = cloneCapabilities(d.Capabilities)
	if d.Fields != nil {
		out.Fields = make([]FieldDescriptor, len(d.Fields))
		for i, f := range d.Fields {
			out.Fields[i] = f
			if f.Options != nil {
				out.Fields[i].Options = slices.Clone(f.Options)
			}
		}
	}
	return out
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return map[string]string{}
	}
	return maps.Clone(m)
}

func builtinDescriptors() []ProviderDescriptor {
	return []ProviderDescriptor{
		manualDescriptor(),
		hetznerDescriptor(),
		sprintboxDescriptor(),
		cloudflareDescriptor(),
	}
}

func manualDescriptor() ProviderDescriptor {
	return ProviderDescriptor{
		Kind:        ProviderKindManual,
		Category:    CategoryVM,
		DisplayName: "Manual IP",
		Description: "Operator-supplied public IPv4/IPv6 addresses with no cloud API automation.",
		Source:      SourceBuiltin,
		Capabilities: Capabilities{
			CanAllocateIP:    false,
			CanManageDNS:     false,
			RequiresManualIP: true,
			CanRotateIP:      false,
			CanRebootServer:  false,
			RotationFlow:     nil,
		},
		Fields: []FieldDescriptor{
			{Key: "label", Label: "Label", Type: FieldTypeText, Placeholder: "hetzner-manual"},
			{Key: "notes", Label: "Notes", Type: FieldTypeText, Placeholder: "Optional operator notes"},
			{Key: "ipv4", Label: "Default IPv4", Type: FieldTypeText, Placeholder: "203.0.113.10"},
			{Key: "ipv6", Label: "Default IPv6", Type: FieldTypeText, Placeholder: "2001:db8::10"},
		},
	}
}

func hetznerDescriptor() ProviderDescriptor {
	return ProviderDescriptor{
		Kind:        ProviderKindHetzner,
		Category:    CategoryVM,
		DisplayName: "Hetzner Cloud",
		Description: "Hetzner Cloud REST API v1 Primary and Floating IP allocation.",
		Source:      SourceBuiltin,
		Capabilities: Capabilities{
			CanAllocateIP:    true,
			CanManageDNS:     false,
			RequiresManualIP: false,
			CanRotateIP:      true,
			CanRebootServer:  true,
			RotationFlow:     HetznerPrimaryRotationFlow(),
		},
		Fields: []FieldDescriptor{
			{Key: "api_token", Label: "API Token", Type: FieldTypePassword, Secret: true, Required: true},
			{Key: "ip_type", Label: "IP Type", Type: FieldTypeSelect, Options: []string{HetznerIPTypePrimary, HetznerIPTypeFloating}},
			{Key: "server_id", Label: "Server ID", Type: FieldTypeText, Placeholder: "123456"},
			{Key: "datacenter", Label: "Datacenter", Type: FieldTypeText, Placeholder: "fsn1-dc14"},
			{Key: "home_location", Label: "Home Location", Type: FieldTypeText, Placeholder: "fsn1"},
			{Key: "base_url", Label: "API Base URL", Type: FieldTypeText, Placeholder: DefaultHetznerBaseURL},
		},
	}
}

func sprintboxDescriptor() ProviderDescriptor {
	return ProviderDescriptor{
		Kind:        ProviderKindSprintbox,
		Category:    CategoryVM,
		DisplayName: "Sprintbox",
		Description: "Sprintbox VDS REST API IP allocation and assignment.",
		Source:      SourceBuiltin,
		Capabilities: Capabilities{
			CanAllocateIP:    true,
			CanManageDNS:     false,
			RequiresManualIP: false,
			CanRotateIP:      false,
			CanRebootServer:  false,
			RotationFlow:     nil,
		},
		Fields: []FieldDescriptor{
			{Key: "api_token", Label: "API Token", Type: FieldTypePassword, Secret: true, Required: true},
			{Key: "server_id", Label: "Server ID", Type: FieldTypeText, Required: true, Placeholder: "vds-12345"},
			{Key: "vds_id", Label: "VDS ID", Type: FieldTypeText},
			{Key: "auth_scheme", Label: "Auth Scheme", Type: FieldTypeSelect, Options: []string{"Bearer", "Token"}},
			{Key: "base_url", Label: "API Base URL", Type: FieldTypeText, Placeholder: DefaultSprintboxBaseURL},
			{Key: "endpoint_list_ips", Label: "List IPs Path", Type: FieldTypeText},
			{Key: "endpoint_allocate_ip", Label: "Allocate IP Path", Type: FieldTypeText},
			{Key: "endpoint_attach_ip", Label: "Attach IP Path", Type: FieldTypeText},
			{Key: "endpoint_detach_ip", Label: "Detach IP Path", Type: FieldTypeText},
			{Key: "endpoint_release_ip", Label: "Release IP Path", Type: FieldTypeText},
		},
	}
}

func cloudflareDescriptor() ProviderDescriptor {
	return ProviderDescriptor{
		Kind:        ProviderKindCloudflare,
		Category:    CategoryDNS,
		DisplayName: "Cloudflare DNS",
		Description: "Cloudflare API v4 A/AAAA record updates with rollback snapshots.",
		Source:      SourceBuiltin,
		Capabilities: Capabilities{
			CanAllocateIP:    false,
			CanManageDNS:     true,
			CanManageTXT:     true,
			RequiresManualIP: false,
			CanRotateIP:      false,
			CanRebootServer:  false,
			RotationFlow:     nil,
		},
		Fields: []FieldDescriptor{
			{Key: "api_token", Label: "API Token", Type: FieldTypePassword, Secret: true, Required: true},
			{Key: "zone_id", Label: "Zone ID", Type: FieldTypeText, Required: true, Placeholder: "zone-example-001"},
			{Key: "base_url", Label: "API Base URL", Type: FieldTypeText, Placeholder: DefaultCloudflareBaseURL},
		},
	}
}
