package core

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	// CoreTypeNone identifies an agent-first node with no active proxy/relay core configured.
	CoreTypeNone = topology.CoreTypeNone
	// CoreTypeXray identifies the Xray-core VLESS/REALITY driver.
	CoreTypeXray = topology.CoreTypeXray
	// CoreTypeHAProxy identifies the HAProxy L4 TCP passthrough/SNI router driver.
	CoreTypeHAProxy = topology.CoreTypeHAProxy
	// CoreTypeSingbox identifies the sing-box multiprotocol driver.
	CoreTypeSingbox = topology.CoreTypeSingbox

	// ConfigModeManaged renders config deterministically from structured core config and cluster graph.
	ConfigModeManaged = topology.ConfigModeManaged
	// ConfigModeTemplate merges managed sections into an operator-supplied template.
	ConfigModeTemplate = topology.ConfigModeTemplate
	// ConfigModeRaw validates and outputs an operator-supplied raw configuration.
	ConfigModeRaw = topology.ConfigModeRaw

	// FormatJSON identifies JSON wire/template formats.
	FormatJSON = topology.FormatJSON
	// FormatHAProxy identifies HAProxy configuration syntax.
	FormatHAProxy = topology.FormatHAProxy

	InboundNetworkTCP  = topology.InboundNetworkTCP
	InboundNetworkUDP  = topology.InboundNetworkUDP
	InboundNetworkBoth = topology.InboundNetworkBoth

	ListenScopePublic   = topology.ListenScopePublic
	ListenScopeLoopback = topology.ListenScopeLoopback

	// MaxTemplateBytes caps template payloads at 1 MiB.
	MaxTemplateBytes = topology.MaxTemplateBytes
	// MaxRawConfigBytes caps raw wire config payloads at 1 MiB.
	MaxRawConfigBytes = topology.MaxRawConfigBytes

	// RedactedSecretValue is the sentinel string substituted for redacted private credentials.
	RedactedSecretValue = "[REDACTED]"
)

var (
	// ErrUnknownCoreType is returned when resolving an unregistered core_type.
	ErrUnknownCoreType = errors.New("core: unknown core type")
	// ErrDuplicateCoreType is returned when registering a duplicate driver type.
	ErrDuplicateCoreType = errors.New("core: duplicate core driver type")
	// ErrInvalidCoreDriver is returned when registering an invalid driver definition.
	ErrInvalidCoreDriver = errors.New("core: invalid core driver")
	// ErrInvalidConfigMode is returned when config_mode is unsupported.
	ErrInvalidConfigMode = errors.New("core: invalid config mode")
	// ErrInvalidTemplate is returned when a template payload fails fail-closed validation.
	ErrInvalidTemplate = errors.New("core: invalid config template")
	// ErrInvalidRawConfig is returned when a raw config payload fails fail-closed validation.
	ErrInvalidRawConfig = errors.New("core: invalid raw config")
	// ErrConfigTooLarge is returned when a template or raw config exceeds size limits.
	ErrConfigTooLarge = errors.New("core: config payload exceeds maximum allowed size")
)

// CoreCapabilities declares the runtime and graph capabilities of a core driver.
//
//nolint:revive // CoreCapabilities is the explicit exported API type specified by Issue #145.
type CoreCapabilities struct {
	SupportsClientTermination bool `json:"supports_client_termination"`
	SupportsL4Passthrough     bool `json:"supports_l4_passthrough"`
	SupportsLiveUserSync      bool `json:"supports_live_user_sync"`
	SupportsTrafficStats      bool `json:"supports_traffic_stats"`
	SupportsGracefulReload    bool `json:"supports_graceful_reload"`
	SupportsRawTemplate       bool `json:"supports_raw_template"`
}

// CoreSpec describes static metadata and capabilities of a registered core driver.
//
//nolint:revive // CoreSpec is the explicit exported API type specified by Issue #145.
type CoreSpec struct {
	Type           string           `json:"type"`
	DisplayName    string           `json:"display_name"`
	ConfigFormat   string           `json:"config_format"`
	TemplateFormat string           `json:"template_format"`
	Capabilities   CoreCapabilities `json:"capabilities"`
}

// NodeContext carries a node's legacy and multi-core configuration into drivers and graph synthesis.
type NodeContext struct {
	Node           topology.NodeConfig  `json:"node"`
	CoreType       string               `json:"core_type,omitempty"`
	CoreConfigJSON string               `json:"core_config_json,omitempty"`
	ConfigMode     string               `json:"config_mode,omitempty"`
	ConfigTemplate string               `json:"config_template,omitempty"`
	BuildTags      *proto.CoreBuildTags `json:"build_tags,omitempty"`
}

// NodeContextFromNode constructs a NodeContext from a topology.NodeConfig.
func NodeContextFromNode(n topology.NodeConfig) NodeContext {
	return NodeContext{
		Node:           n,
		CoreType:       n.CoreType,
		CoreConfigJSON: n.CoreConfigJSON,
		ConfigMode:     n.ConfigMode,
		ConfigTemplate: n.ConfigTemplate,
	}
}

// EffectiveCoreType returns the normalized core type (defaulting empty to "xray").
func (nc NodeContext) EffectiveCoreType() string {
	ct := strings.TrimSpace(nc.CoreType)
	if ct == "" {
		ct = strings.TrimSpace(nc.Node.CoreType)
	}
	if ct == "" {
		return CoreTypeXray
	}
	return strings.ToLower(ct)
}

// EffectiveConfigMode returns the normalized config mode (defaulting empty to "managed").
func (nc NodeContext) EffectiveConfigMode() string {
	cm := strings.TrimSpace(nc.ConfigMode)
	if cm == "" {
		cm = strings.TrimSpace(nc.Node.ConfigMode)
	}
	if cm == "" {
		return ConfigModeManaged
	}
	return strings.ToLower(cm)
}

// EffectiveCoreConfigJSON returns the effective core_config_json string.
func (nc NodeContext) EffectiveCoreConfigJSON() string {
	if strings.TrimSpace(nc.CoreConfigJSON) != "" {
		return nc.CoreConfigJSON
	}
	return nc.Node.CoreConfigJSON
}

// EffectiveConfigTemplate returns the effective template/raw config string.
func (nc NodeContext) EffectiveConfigTemplate() string {
	if nc.ConfigTemplate != "" {
		return nc.ConfigTemplate
	}
	return nc.Node.ConfigTemplate
}

// NormalizedNode returns a copy of nc.Node with NodeContext overrides synchronized.
func (nc NodeContext) NormalizedNode() topology.NodeConfig {
	n := nc.Node
	n.CoreType = nc.EffectiveCoreType()
	n.ConfigMode = nc.EffectiveConfigMode()
	if raw := nc.EffectiveCoreConfigJSON(); raw != "" {
		n.CoreConfigJSON = raw
	}
	if tmpl := nc.EffectiveConfigTemplate(); tmpl != "" {
		n.ConfigTemplate = tmpl
	}
	return n
}

// HAProxyMirrorConfig describes managed subscription mirror domains routed on port 443
// via HAProxy SNI ACLs to the agent's local loopback MirrorServer with PROXY protocol v2.
type HAProxyMirrorConfig struct {
	Domains     []string `json:"domains,omitempty"`
	BackendAddr string   `json:"backend_addr,omitempty"`
	BackendPort int      `json:"backend_port,omitempty"`
}

// RenderContext provides cluster state, pre-compiled cluster IR, and target node name to CoreDriver.Render.
type RenderContext struct {
	State                  topology.ClusterState         `json:"state"`
	NodeName               string                        `json:"node_name"`
	Nodes                  map[int64]NodeContext         `json:"nodes,omitempty"`
	Compiled               *topology.CompiledCluster     `json:"-"`
	HAProxyMirrorsByNodeID map[int64]HAProxyMirrorConfig `json:"haproxy_mirrors_by_node_id,omitempty"`
	Registry               *Registry                     `json:"-"`
}

// RenderedConfig holds the rendered wire configuration, redacted view, hashes, and format.
type RenderedConfig struct {
	WireConfig         []byte `json:"wire_config"`
	RedactedWireConfig []byte `json:"redacted_wire_config"`
	FullHash           string `json:"full_hash"`
	StructuralHash     string `json:"structural_hash"`
	Format             string `json:"format"`
}

// ClientInboundDescriptor is a core-agnostic projection of a client-facing listener
// declared on a terminating node (primary default or additional named inbound).
type ClientInboundDescriptor struct {
	Tag                   string   `json:"tag"`
	Label                 string   `json:"label,omitempty"`
	IsDefault             bool     `json:"is_default"`
	Enabled               bool     `json:"enabled"`
	Protocol              string   `json:"protocol"`
	Network               string   `json:"network"`
	Transport             string   `json:"transport"`
	SecurityMode          string   `json:"security_mode"`
	ListenPort            int      `json:"listen_port"`
	ListenScope           string   `json:"listen_scope"`
	PublishedPort         int      `json:"published_port"`
	SNI                   string   `json:"sni,omitempty"`
	ALPN                  []string `json:"alpn,omitempty"`
	TLSCertSource         string   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge      string   `json:"tls_acme_challenge,omitempty"`
	CDNHost               string   `json:"cdn_host,omitempty"`
	CDNPort               int      `json:"cdn_port,omitempty"`
	BehindSNIMux          bool     `json:"behind_sni_mux"`
	AcceptProxyProtocol   *bool    `json:"accept_proxy_protocol,omitempty"`
	SupportsL4Passthrough bool     `json:"supports_l4_passthrough"`
	SNIRoutable           bool     `json:"sni_routable"`
	WireTagPrefix         string   `json:"wire_tag_prefix"`
}

// ClientInboundProvider is an optional interface implemented by CoreDriver implementations
// whose nodes terminate client proxy sessions (Xray, sing-box).
type ClientInboundProvider interface {
	ClientInbounds(nc NodeContext) ([]ClientInboundDescriptor, error)
}

// ResolveNodeClientInbounds projects all client inbounds for nc using reg (returning an
// empty slice for cores that do not terminate client traffic such as haproxy or none).
func ResolveNodeClientInbounds(reg *Registry, nc NodeContext) ([]ClientInboundDescriptor, error) {
	ct := nc.EffectiveCoreType()
	if ct == CoreTypeNone {
		return []ClientInboundDescriptor{}, nil
	}
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil, err
	}
	provider, ok := drv.(ClientInboundProvider)
	if !ok {
		return []ClientInboundDescriptor{}, nil
	}
	return provider.ClientInbounds(nc)
}

// ManagedTLSCertSpec describes a node-scoped managed ACME TLS certificate requirement.
type ManagedTLSCertSpec struct {
	Domain        string `json:"domain"`
	ChallengeType string `json:"challenge_type"`
	CDNPort       int    `json:"cdn_port,omitempty"`
}

// ManagedTLSProvider is an optional interface implemented by CoreDriver implementations
// that support control-plane-managed ACME TLS certificates.
type ManagedTLSProvider interface {
	ManagedTLSSpecs(nc NodeContext) ([]ManagedTLSCertSpec, error)
}

// ResolveNodeManagedTLSSpecs extracts unique managed ACME TLS domain specs from nc using reg
// in a core-agnostic manner.
func ResolveNodeManagedTLSSpecs(reg *Registry, nc NodeContext) ([]ManagedTLSCertSpec, error) {
	ct := nc.EffectiveCoreType()
	if ct == CoreTypeNone {
		return []ManagedTLSCertSpec{}, nil
	}
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil, err
	}
	if provider, ok := drv.(ManagedTLSProvider); ok {
		return provider.ManagedTLSSpecs(nc)
	}
	return []ManagedTLSCertSpec{}, nil
}

// FindClientInbound returns the descriptor matching tag ("" matches the primary/default inbound).
func FindClientInbound(inbounds []ClientInboundDescriptor, tag string) (ClientInboundDescriptor, bool) {
	trimmed := strings.TrimSpace(tag)
	for _, inb := range inbounds {
		if trimmed == "" && inb.IsDefault {
			return inb, true
		}
		if trimmed != "" && inb.Tag == trimmed {
			return inb, true
		}
	}
	return ClientInboundDescriptor{}, false
}

// TransitInboundDescriptor is a core-agnostic projection of a node's transit listener
// (primary default tag="" or additional named transit inbound).
type TransitInboundDescriptor struct {
	Tag              string   `json:"tag"`
	Label            string   `json:"label,omitempty"`
	IsDefault        bool     `json:"is_default"`
	Enabled          bool     `json:"enabled"`
	Protocol         string   `json:"protocol"`
	Network          string   `json:"network"`
	Transport        string   `json:"transport"`
	SecurityMode     string   `json:"security_mode"`
	ListenPort       int      `json:"listen_port"`
	ListenScope      string   `json:"listen_scope"`
	PublishedPort    int      `json:"published_port"`
	SNI              string   `json:"sni,omitempty"`
	ALPN             []string `json:"alpn,omitempty"`
	TLSCertSource    string   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge string   `json:"tls_acme_challenge,omitempty"`
	CDNHost          string   `json:"cdn_host,omitempty"`
	CDNPort          int      `json:"cdn_port,omitempty"`
	WireTagPrefix    string   `json:"wire_tag_prefix"`
}

// TransitInboundProvider is an optional interface implemented by CoreDriver implementations
// whose nodes terminate multi-hop transit sessions (Xray, sing-box).
type TransitInboundProvider interface {
	TransitInbounds(nc NodeContext) ([]TransitInboundDescriptor, error)
}

// ResolveNodeTransitInbounds projects all transit inbounds for nc using reg (returning an
// empty slice for cores that do not terminate transit traffic such as haproxy or none).
func ResolveNodeTransitInbounds(reg *Registry, nc NodeContext) ([]TransitInboundDescriptor, error) {
	ct := nc.EffectiveCoreType()
	if ct == CoreTypeNone {
		return []TransitInboundDescriptor{}, nil
	}
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil, err
	}
	provider, ok := drv.(TransitInboundProvider)
	if !ok {
		return []TransitInboundDescriptor{}, nil
	}
	return provider.TransitInbounds(nc)
}

// FindTransitInbound returns the descriptor matching tag ("" matches the primary/default transit inbound).
func FindTransitInbound(inbounds []TransitInboundDescriptor, tag string) (TransitInboundDescriptor, bool) {
	trimmed := strings.TrimSpace(tag)
	for _, tin := range inbounds {
		if trimmed == "" && tin.IsDefault {
			return tin, true
		}
		if trimmed != "" && tin.Tag == trimmed {
			return tin, true
		}
	}
	return TransitInboundDescriptor{}, false
}

// ResolveEffectiveTransitInbound resolves an explicit transit inbound tag or, in auto mode (tag=""),
// checks primary compatibility with prevCoreType and deterministically falls back to the best enabled
// compatible transit inbound for sing-box -> Xray non-wg0 edges (priority: grpc -> ws -> vision, then tag ASC).
func ResolveEffectiveTransitInbound(
	inbounds []TransitInboundDescriptor,
	prevCoreType, curCoreType, transitFamily, tag string,
) (TransitInboundDescriptor, bool) {
	trimmed := strings.TrimSpace(tag)
	if trimmed != "" {
		return FindTransitInbound(inbounds, trimmed)
	}
	defDesc, defFound := FindTransitInbound(inbounds, "")
	if prevCoreType != CoreTypeSingbox || curCoreType != CoreTypeXray || transitFamily == topology.TransitFamilyWG0 {
		return defDesc, defFound
	}
	if defFound && defDesc.Enabled {
		if _, ok := topology.CompatibleSingboxToXrayTransitInboundPriority(defDesc.Protocol, defDesc.Transport); ok {
			return defDesc, true
		}
	}
	if bestIdx := pickBestCompatibleTransitInbound(inbounds); bestIdx >= 0 {
		return inbounds[bestIdx], true
	}
	return defDesc, defFound
}

func pickBestCompatibleTransitInbound(inbounds []TransitInboundDescriptor) int {
	bestIdx := -1
	bestPrio := 0
	for i, tin := range inbounds {
		if !tin.Enabled {
			continue
		}
		prio, ok := topology.CompatibleSingboxToXrayTransitInboundPriority(tin.Protocol, tin.Transport)
		if !ok {
			continue
		}
		if bestIdx == -1 || prio < bestPrio || (prio == bestPrio && tin.Tag < inbounds[bestIdx].Tag) {
			bestIdx = i
			bestPrio = prio
		}
	}
	return bestIdx
}

// ConfigRedactor is an optional interface implemented by CoreDriver implementations that redact
// secret values (private keys, UUIDs, passwords, secrets) from raw wire configs and templates.
type ConfigRedactor interface {
	RedactConfig(raw []byte) ([]byte, error)
}

// RedactCoreConfig redacts secrets in raw using the driver registered for coreType, returning
// raw unchanged when the driver does not implement ConfigRedactor or coreType is "none".
func RedactCoreConfig(reg *Registry, coreType string, raw []byte) ([]byte, error) {
	ct := strings.ToLower(strings.TrimSpace(coreType))
	if ct == CoreTypeNone {
		return raw, nil
	}
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil, err
	}
	if redactor, ok := drv.(ConfigRedactor); ok {
		return redactor.RedactConfig(raw)
	}
	return raw, nil
}

// ExpectedInboundTagsProvider is an optional interface implemented by CoreDriver implementations
// that expose runtime inbound tags (for live user sync verification).
type ExpectedInboundTagsProvider interface {
	ExpectedInboundTags(rawWireConfig []byte) ([]string, error)
}

// ExpectedInboundTags extracts expected runtime client inbound tags from a rendered wire config
// using the driver registered for coreType.
func ExpectedInboundTags(reg *Registry, coreType string, rawWireConfig []byte) ([]string, error) {
	ct := strings.ToLower(strings.TrimSpace(coreType))
	if ct == CoreTypeNone {
		return nil, nil
	}
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil, err
	}
	if provider, ok := drv.(ExpectedInboundTagsProvider); ok {
		return provider.ExpectedInboundTags(rawWireConfig)
	}
	return nil, nil
}

// L4EdgeValidator is an optional interface implemented by L4 passthrough drivers (e.g. HAProxy)
// to validate port/SNI routing invariants on resolved L4 edges during graph resolution.
type L4EdgeValidator interface {
	ValidateL4Edges(nc NodeContext, edges []HAProxyEdge) error
}

// NodeConfigSynchronizer is an optional interface implemented by CoreDriver implementations
// that synchronize structured core_config_json fields onto legacy NodeConfig fields prior to rendering.
type NodeConfigSynchronizer interface {
	SyncNodeConfig(n *topology.NodeConfig) error
}

// SyncNodeConfig synchronizes n via the driver registered for n.CoreType when it implements
// NodeConfigSynchronizer (no-op for cores such as haproxy or none).
func SyncNodeConfig(reg *Registry, n *topology.NodeConfig) error {
	if n == nil {
		return nil
	}
	ct := strings.ToLower(strings.TrimSpace(n.CoreType))
	if ct == CoreTypeNone {
		return nil
	}
	if reg == nil {
		return fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return err
	}
	if syncer, ok := drv.(NodeConfigSynchronizer); ok {
		return syncer.SyncNodeConfig(n)
	}
	return nil
}

// SubmittedNodeConfigSynchronizer is an optional interface implemented by CoreDriver
// implementations whose node config sync needs to honor explicitly submitted JSON keys
// (e.g. clearing optional REALITY fields during partial PATCH updates).
type SubmittedNodeConfigSynchronizer interface {
	SyncNodeConfigWithSubmitted(n *topology.NodeConfig, rawSubmittedJSON string) error
}

// SyncNodeConfigWithSubmitted synchronizes n with an optional rawSubmittedJSON override via
// the driver registered for n.CoreType, falling back to SyncNodeConfig when not implemented.
func SyncNodeConfigWithSubmitted(reg *Registry, n *topology.NodeConfig, rawSubmittedJSON string) error {
	if n == nil {
		return nil
	}
	ct := strings.ToLower(strings.TrimSpace(n.CoreType))
	if ct == CoreTypeNone {
		return nil
	}
	if reg == nil {
		return fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return err
	}
	if syncer, ok := drv.(SubmittedNodeConfigSynchronizer); ok {
		return syncer.SyncNodeConfigWithSubmitted(n, rawSubmittedJSON)
	}
	if syncer, ok := drv.(NodeConfigSynchronizer); ok {
		return syncer.SyncNodeConfig(n)
	}
	return nil
}

// LegacyNodeFieldMask tracks which legacy node fields were explicitly supplied on create/patch.
type LegacyNodeFieldMask struct {
	ClientTransport  bool
	TransitTransport bool
	RealityMode      bool
	RealitySNI       bool
	RealityDest      bool
	CoverTLSPort     bool
	ExitSNIMux       bool
	DirectPort       bool
	TransitPort      bool
	RealityShortID   bool
}

// LegacyNodeSynchronizer is an optional interface implemented by CoreDriver implementations
// that synchronize structured core_config_json with legacy NodeConfig fields while respecting
// explicit create/patch field masks.
type LegacyNodeSynchronizer interface {
	SyncNodeWithLegacyMask(n *topology.NodeConfig, rawSubmittedJSON string, coreConfigExplicit bool, mask LegacyNodeFieldMask) error
}

// StructuralSigField represents an additional deterministic key/value pair contributed by a
// CoreDriver to a node's structural restart-detection signature.
type StructuralSigField struct {
	Key   string
	Value string
}

// StructuralSigExtrasProvider is an optional interface implemented by CoreDriver implementations
// that contribute driver-specific metadata (e.g. sing-box build tags) to a node's structural signature.
type StructuralSigExtrasProvider interface {
	StructuralSigExtras(nc NodeContext) []StructuralSigField
}

// ResolveStructuralSigExtras returns additional structural signature fields from the driver
// registered for nc.EffectiveCoreType(), or nil when unsupported.
func ResolveStructuralSigExtras(reg *Registry, nc NodeContext) []StructuralSigField {
	ct := nc.EffectiveCoreType()
	if ct == CoreTypeNone || reg == nil {
		return nil
	}
	drv, err := reg.Resolve(ct)
	if err != nil {
		return nil
	}
	if provider, ok := drv.(StructuralSigExtrasProvider); ok {
		return provider.StructuralSigExtras(nc)
	}
	return nil
}

// TopologyNodeParserProvider is an optional interface implemented by CoreDriver implementations
// that supply core-specific JSON hint parsing and node validation for topology compilation.
type TopologyNodeParserProvider interface {
	TopologyNodeParser() topology.CoreNodeParser
}

// CoreDriver defines the extensible interface implemented by each proxy/relay core.
//
//nolint:revive // CoreDriver is the explicit exported API interface specified by Issue #145.
type CoreDriver interface {
	Spec() CoreSpec
	NormalizeCoreConfig(rawJSON string) (string, error)
	ValidateNode(node NodeContext) error
	Render(ctx RenderContext) (RenderedConfig, error)
	ValidateWireConfig(raw []byte) error
}

// Registry stores registered CoreDriver implementations safely for concurrent use.
type Registry struct {
	mu      sync.RWMutex
	drivers map[string]CoreDriver
}

// NewRegistry creates an empty thread-safe CoreDriver registry.
func NewRegistry() *Registry {
	return &Registry{
		drivers: make(map[string]CoreDriver),
	}
}

// NodeParserResolver returns a topology.CoreNodeParserResolver backed by drivers registered in r.
func (r *Registry) NodeParserResolver() topology.CoreNodeParserResolver {
	if r == nil {
		return nil
	}
	return func(coreType string) (topology.CoreNodeParser, bool) {
		drv, ok := r.Get(coreType)
		if !ok {
			return nil, false
		}
		provider, ok := drv.(TopologyNodeParserProvider)
		if !ok {
			return nil, false
		}
		parser := provider.TopologyNodeParser()
		return parser, parser != nil
	}
}

// Register registers a CoreDriver under its Spec().Type identifier, rejecting invalid or duplicate types.
func (r *Registry) Register(driver CoreDriver) error {
	if r == nil || driver == nil {
		return fmt.Errorf("%w: driver is nil", ErrInvalidCoreDriver)
	}
	spec := driver.Spec()
	typ, err := normalizeDriverType(spec.Type)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidCoreDriver, err)
	}
	if typ == CoreTypeNone {
		return fmt.Errorf("%w: %q is reserved for unconfigured nodes", ErrInvalidCoreDriver, CoreTypeNone)
	}
	if strings.TrimSpace(spec.DisplayName) == "" {
		return fmt.Errorf("%w: display_name is required for %q", ErrInvalidCoreDriver, typ)
	}
	if strings.TrimSpace(spec.ConfigFormat) == "" {
		return fmt.Errorf("%w: config_format is required for %q", ErrInvalidCoreDriver, typ)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.drivers[typ]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateCoreType, typ)
	}
	r.drivers[typ] = driver
	return nil
}

// Get returns the CoreDriver registered for coreType.
func (r *Registry) Get(coreType string) (CoreDriver, bool) {
	if r == nil {
		return nil, false
	}
	typ := strings.ToLower(strings.TrimSpace(coreType))
	if typ == "" {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.drivers[typ]
	return d, ok
}

// Resolve looks up coreType (defaulting empty string to "xray"), returning ErrUnknownCoreType if missing.
func (r *Registry) Resolve(coreType string) (CoreDriver, error) {
	if r == nil {
		return nil, ErrUnknownCoreType
	}
	typ := strings.ToLower(strings.TrimSpace(coreType))
	if typ == "" {
		typ = CoreTypeXray
	}
	d, ok := r.Get(typ)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownCoreType, typ)
	}
	return d, nil
}

// List returns metadata for all registered drivers sorted deterministically by Type ASC.
func (r *Registry) List() []CoreSpec {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	specs := make([]CoreSpec, 0, len(r.drivers))
	for _, d := range r.drivers {
		specs = append(specs, d.Spec())
	}
	r.mu.RUnlock()
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].Type < specs[j].Type
	})
	return specs
}

func normalizeDriverType(raw string) (string, error) {
	typ := strings.ToLower(strings.TrimSpace(raw))
	if typ == "" || len(typ) > 32 {
		return "", errors.New("driver type must be 1..32 characters")
	}
	for i := 0; i < len(typ); i++ {
		c := typ[i]
		valid := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !valid || (i == 0 && (c == '-' || c == '_')) {
			return "", fmt.Errorf("invalid driver type %q", raw)
		}
	}
	return typ, nil
}
