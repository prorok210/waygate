package xray

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
	xraywire "github.com/prorok210/waygate/internal/xray"
)

// Driver implements CoreDriver for Xray-core VLESS/REALITY nodes.
type Driver struct{}

// NewXrayDriver constructs an Driver.
func NewXrayDriver() *Driver {
	return &Driver{}
}

// Spec returns the static CoreSpec for Driver.
func (d *Driver) Spec() core.CoreSpec {
	return core.CoreSpec{
		Type:           core.CoreTypeXray,
		DisplayName:    "Xray (VLESS)",
		ConfigFormat:   core.FormatJSON,
		TemplateFormat: core.FormatJSON,
		Capabilities: core.CoreCapabilities{
			SupportsClientTermination: true,
			SupportsL4Passthrough:     false,
			SupportsLiveUserSync:      true,
			SupportsTrafficStats:      true,
			SupportsGracefulReload:    false,
			SupportsRawTemplate:       true,
		},
	}
}

// NormalizeCoreConfig parses, validates, and canonically serializes XrayCoreConfig JSON.
func (d *Driver) NormalizeCoreConfig(rawJSON string) (string, error) {
	cfg, err := parseAndValidateXrayCoreConfig(rawJSON)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("core: marshal xray core config: %w", err)
	}
	return string(b), nil
}

// ValidateNode validates a NodeContext configured with core_type "xray".
func (d *Driver) ValidateNode(nc core.NodeContext) error {
	if nc.EffectiveCoreType() != core.CoreTypeXray {
		return fmt.Errorf("core: xray driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	n := nc.NormalizedNode()
	nodeCfg, err := CoreConfigFromNode(n)
	if err != nil {
		return err
	}
	if _, err := topology.ExtractNodeManagedTLSSpecsWithResolver(n, NewParserResolver()); err != nil {
		return err
	}
	if mode == core.ConfigModeTemplate {
		tmplObj, err := core.ParseJSONObjectStrict(nc.EffectiveConfigTemplate(), core.MaxTemplateBytes, core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		enforcePrivateCIDR := isExplicitlyEnabledBlockPrivateIPs(nodeCfg.BlockPrivateIPs) ||
			(!isExplicitlyDisabledBlockPrivateIPs(nodeCfg.BlockPrivateIPs) && templateHasFreedomOutbound(tmplObj))
		if err := validateXrayTemplateSafety(tmplObj, nil, enforcePrivateCIDR); err != nil {
			return err
		}
	}
	if mode == core.ConfigModeRaw {
		if err := d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate())); err != nil {
			return err
		}
	}
	return nil
}

// ManagedTLSSpecs returns deduplicated managed ACME TLS certificate specs declared on an Xray node.
func (d *Driver) ManagedTLSSpecs(nc core.NodeContext) ([]core.ManagedTLSCertSpec, error) {
	if nc.EffectiveCoreType() != core.CoreTypeXray {
		return nil, fmt.Errorf("core: xray driver cannot inspect core_type %q", nc.EffectiveCoreType())
	}
	specs, err := topology.ExtractNodeManagedTLSSpecsWithResolver(nc.NormalizedNode(), NewParserResolver())
	if err != nil {
		return nil, err
	}
	out := make([]core.ManagedTLSCertSpec, 0, len(specs))
	for _, spec := range specs {
		out = append(out, core.ManagedTLSCertSpec{
			Domain:        spec.Domain,
			ChallengeType: spec.ChallengeType,
			CDNPort:       spec.CDNPort,
		})
	}
	return out, nil
}

// ValidateWireConfig validates raw Xray JSON bytes fail-closed (size, JSON syntax, api inbound, dialerProxy graph).
func (d *Driver) ValidateWireConfig(raw []byte) error {
	obj, err := core.ParseJSONObjectStrict(string(raw), core.MaxRawConfigBytes, core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	return validateRawXrayStructure(obj)
}

// Render builds Xray wire configuration in managed, template, or raw mode with redaction and hashes.
func (d *Driver) Render(ctx core.RenderContext) (core.RenderedConfig, error) {
	if ctx.Compiled != nil && !hasNonBuildTagOverrides(ctx) {
		vn, ok := ctx.Compiled.NodeByName(ctx.NodeName)
		if !ok {
			return core.RenderedConfig{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
		}
		nc := core.NodeContextFromNode(vn.Cfg)
		if override, has := ctx.Nodes[vn.Cfg.ID]; has {
			nc.BuildTags = override.BuildTags
		}
		if nc.EffectiveCoreType() != core.CoreTypeXray {
			return core.RenderedConfig{}, fmt.Errorf("core: xray driver cannot render core_type %q", nc.EffectiveCoreType())
		}
		return d.renderResolved(ctx.State, ctx.Compiled, nc)
	}
	state, nc, err := prepareXrayRenderState(ctx)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	var compiled *topology.CompiledCluster
	if ctx.Registry != nil {
		compiled, err = core.CompileCluster(ctx.Registry, state, true)
		if err != nil {
			return core.RenderedConfig{}, err
		}
	}
	return d.renderResolved(state, compiled, nc)
}

func (d *Driver) renderResolved(state topology.ClusterState, compiled *topology.CompiledCluster, nc core.NodeContext) (core.RenderedConfig, error) {
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return core.RenderedConfig{}, err
	}

	if mode == core.ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	var managedCfg *xraywire.Config
	if compiled != nil {
		managedCfg, err = xraywire.BuildNodeConfigFromCompiled(state, compiled, nc.Node.Name)
	} else {
		managedCfg, err = xraywire.BuildNodeConfigWithOptions(state, nc.Node.Name, topology.CompileOptions{
			RequireGatewayConfig: true,
			ResolveNodeParser:    NewParserResolver(),
		})
	}
	if err != nil {
		return core.RenderedConfig{}, err
	}

	var wire []byte
	var structHash string
	if mode == core.ConfigModeTemplate {
		wire, structHash, err = renderXrayTemplateMode(managedCfg, nc.EffectiveConfigTemplate())
	} else {
		wire, structHash, err = renderXrayManagedMode(managedCfg)
	}
	if err != nil {
		return core.RenderedConfig{}, err
	}

	redacted, err := RedactXrayConfig(wire)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           core.SHA256Hex(wire),
		StructuralHash:     structHash,
		Format:             core.FormatJSON,
	}, nil
}

func (d *Driver) renderRawMode(rawText string) (core.RenderedConfig, error) {
	if err := d.ValidateWireConfig([]byte(rawText)); err != nil {
		return core.RenderedConfig{}, err
	}
	var canonical any
	if err := json.Unmarshal([]byte(rawText), &canonical); err != nil {
		return core.RenderedConfig{}, fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	wire, err := json.MarshalIndent(canonical, "", "  ")
	if err != nil {
		return core.RenderedConfig{}, fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	wire = append(wire, '\n')
	redacted, err := RedactXrayConfig(wire)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	structHash := computeRawXrayStructuralHash(wire)
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           core.SHA256Hex(wire),
		StructuralHash:     structHash,
		Format:             core.FormatJSON,
	}, nil
}

func hasNonBuildTagOverrides(ctx core.RenderContext) bool {
	for id, override := range ctx.Nodes {
		vn, ok := ctx.Compiled.NodesByID[id]
		if !ok {
			return true
		}
		if override.EffectiveCoreType() != vn.CoreType ||
			override.EffectiveConfigMode() != core.NodeContextFromNode(vn.Cfg).EffectiveConfigMode() ||
			override.EffectiveCoreConfigJSON() != vn.Cfg.CoreConfigJSON ||
			override.EffectiveConfigTemplate() != vn.Cfg.ConfigTemplate {
			return true
		}
	}
	return false
}

func prepareXrayRenderState(ctx core.RenderContext) (topology.ClusterState, core.NodeContext, error) {
	state := ctx.State
	nodes := make([]topology.NodeConfig, len(state.Nodes))
	copy(nodes, state.Nodes)
	var targetNC core.NodeContext
	found := false

	for i := range nodes {
		nc := core.NodeContextFromNode(nodes[i])
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[nodes[i].ID]; ok {
				nc = override
			}
		}
		n := nc.NormalizedNode()
		if n.CoreType == core.CoreTypeXray {
			cfg, err := CoreConfigFromNode(n)
			if err != nil {
				return topology.ClusterState{}, core.NodeContext{}, err
			}
			if err := ApplyXrayCoreConfigToNode(cfg, &n); err != nil {
				return topology.ClusterState{}, core.NodeContext{}, err
			}
		}
		nodes[i] = n
		if n.Name == ctx.NodeName {
			targetNC = nc
			targetNC.Node = n
			found = true
		}
	}
	if !found {
		return topology.ClusterState{}, core.NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
	}
	if targetNC.EffectiveCoreType() != core.CoreTypeXray {
		return topology.ClusterState{}, core.NodeContext{}, fmt.Errorf("core: xray driver cannot render core_type %q", targetNC.EffectiveCoreType())
	}
	state.Nodes = nodes
	return state, targetNC, nil
}

// CoreConfigFromNode builds a normalized XrayCoreConfig by merging legacy xray.NodeConfig
// fields with any explicit settings in n.CoreConfigJSON.
func CoreConfigFromNode(n topology.NodeConfig) (core.XrayCoreConfig, error) {
	cfg, err := parseAndValidateXrayCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return core.XrayCoreConfig{}, err
	}
	if err := syncCoreTransportsAndReality(&cfg, n); err != nil {
		return core.XrayCoreConfig{}, err
	}
	if err := syncCorePolicyAndTuning(&cfg, n); err != nil {
		return core.XrayCoreConfig{}, err
	}
	if err := validateXrayInboundPortConflicts(&cfg); err != nil {
		return core.XrayCoreConfig{}, err
	}
	if err := validateXrayTransitInboundPortConflictsPostMerge(&cfg); err != nil {
		return core.XrayCoreConfig{}, err
	}
	return cfg, nil
}

func syncCoreTransportsAndReality(cfg *core.XrayCoreConfig, n topology.NodeConfig) error {
	if cfg.ClientTransport == "" {
		if n.ClientTransport != "" {
			ct, err := topology.NormalizeCoreClientTransport(n.ClientTransport)
			if err != nil {
				return err
			}
			cfg.ClientTransport = ct
		} else {
			cfg.ClientTransport = topology.ClientTransportXHTTP
		}
	}
	if cfg.TransitTransport == "" {
		if n.TransitTransport != "" {
			tt, err := topology.NormalizeCoreTransitTransport(n.TransitTransport)
			if err != nil {
				return err
			}
			cfg.TransitTransport = tt
		} else {
			cfg.TransitTransport = topology.TransitTransportXHTTP
		}
	}
	if err := syncCoreSecurityDefaults(cfg); err != nil {
		return err
	}
	cfg.RealityMode = core.FirstNonEmpty(cfg.RealityMode, n.RealityMode, topology.RealityModeSelfSteal)
	cfg.RealitySNI = core.FirstNonEmpty(cfg.RealitySNI, n.RealitySNI, "")
	cfg.RealityDest = core.FirstNonEmpty(cfg.RealityDest, n.RealityDest, "")
	if cfg.CoverTLSPort == 0 {
		cfg.CoverTLSPort = n.CoverTLSPort
	}
	if cfg.ExitSNIMux == nil {
		v := n.ExitSNIMux
		cfg.ExitSNIMux = &v
	}
	if cfg.DirectPort == 0 {
		cfg.DirectPort = n.DirectPort
	}
	if cfg.TransitPort == 0 {
		cfg.TransitPort = n.TransitPort
	}
	if len(cfg.ShortIDs) == 0 && n.RealityShortID != "" {
		cfg.ShortIDs = []string{n.RealityShortID}
	}
	cfg.ClientFingerprint = core.FirstNonEmpty(cfg.ClientFingerprint, strings.ToLower(n.Fingerprint), topology.DefaultFingerprint)
	cfg.SpiderX = core.FirstNonEmpty(cfg.SpiderX, n.SpiderX, topology.DefaultSpiderX)
	cfg.XHTTPPath = core.FirstNonEmpty(cfg.XHTTPPath, topology.DefaultXHTTPPath, "")
	cfg.XHTTPMode = core.FirstNonEmpty(cfg.XHTTPMode, topology.DefaultXHTTPMode, "")
	cfg.XPaddingBytes = core.FirstNonEmpty(cfg.XPaddingBytes, topology.DefaultXPaddingBytes, "")
	return nil
}

func syncCorePolicyAndTuning(cfg *core.XrayCoreConfig, n topology.NodeConfig) error {
	if cfg.DomainStrategy == "" {
		ds, err := topology.NormalizeDomainStrategy(n.DomainStrategy)
		if err != nil {
			return err
		}
		cfg.DomainStrategy = ds
	}
	syncSniffingFromLegacy(cfg, n)
	if cfg.BlockPrivateIPs == "" {
		bpi, err := normalizeCoreToggle(n.BlockPrivateIPs, "block_private_ips")
		if err != nil {
			return err
		}
		cfg.BlockPrivateIPs = bpi
	}
	if cfg.TransitXMux == nil && n.TransitXHTTPXMux != nil {
		cfg.TransitXMux = toCoreXMux(n.TransitXHTTPXMux)
	}
	if n.TransitTCPKeepAliveInterval != nil {
		if cfg.Sockopt == nil {
			cfg.Sockopt = &core.XraySockoptConfig{}
		}
		if cfg.Sockopt.TCPKeepAliveInterval == nil {
			v := *n.TransitTCPKeepAliveInterval
			cfg.Sockopt.TCPKeepAliveInterval = &v
		}
	}
	return nil
}

func syncSniffingFromLegacy(cfg *core.XrayCoreConfig, n topology.NodeConfig) {
	if cfg.Sniffing == nil {
		cfg.Sniffing = &core.XraySniffingConfig{}
	}
	if cfg.Sniffing.Enabled == "" {
		sm, err := normalizeCoreToggle(n.SniffingMode, "sniffing.enabled")
		if err == nil {
			cfg.Sniffing.Enabled = sm
		} else {
			cfg.Sniffing.Enabled = topology.SniffingModeAuto
		}
	}
	if len(cfg.Sniffing.DestOverride) == 0 && len(n.SniffingDestOverride) > 0 {
		cfg.Sniffing.DestOverride = append([]string(nil), n.SniffingDestOverride...)
	}
	if cfg.Sniffing.RouteOnly == nil && n.SniffingRouteOnly {
		v := true
		cfg.Sniffing.RouteOnly = &v
	}
}

// ApplyXrayCoreConfigToNode writes XrayCoreConfig values back onto legacy xray.NodeConfig
// fields and updates n.CoreConfigJSON canonically.
func ApplyXrayCoreConfigToNode(cfg core.XrayCoreConfig, n *topology.NodeConfig) error {
	if n == nil {
		return errors.New("core: target node is nil")
	}
	if err := validateXrayCoreConfig(&cfg); err != nil {
		return err
	}
	applyBasicXrayFields(cfg, n)
	applyAdvancedXrayFields(cfg, n)

	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("core: marshal xray core config: %w", err)
	}
	n.CoreConfigJSON = string(raw)
	return nil
}

func applyBasicXrayFields(cfg core.XrayCoreConfig, n *topology.NodeConfig) {
	n.CoreType = core.CoreTypeXray
	switch cfg.ClientTransport {
	case "", topology.ClientTransportXHTTP:
		n.ClientTransport = topology.ClientTransportXHTTP
	case topology.ClientTransportVision:
		n.ClientTransport = topology.ClientTransportVision
	default:
		n.ClientTransport = topology.ClientTransportXHTTP
	}
	switch cfg.TransitTransport {
	case "":
		if n.TransitTransport == "" {
			n.TransitTransport = topology.TransitTransportXHTTP
		}
	case topology.TransitTransportVision:
		n.TransitTransport = topology.TransitTransportVision
	default:
		n.TransitTransport = topology.TransitTransportXHTTP
	}
	n.RealityMode = core.FirstNonEmpty(cfg.RealityMode, n.RealityMode)
	n.RealitySNI = core.FirstNonEmpty(cfg.RealitySNI, n.RealitySNI)
	n.RealityDest = core.FirstNonEmpty(cfg.RealityDest, n.RealityDest)
	if cfg.CoverTLSPort > 0 {
		n.CoverTLSPort = cfg.CoverTLSPort
	}
	if cfg.ExitSNIMux != nil {
		n.ExitSNIMux = *cfg.ExitSNIMux
	}
	if cfg.DirectPort > 0 {
		n.DirectPort = cfg.DirectPort
	}
	if cfg.TransitPort > 0 {
		n.TransitPort = cfg.TransitPort
	}
	if len(cfg.ShortIDs) > 0 {
		n.RealityShortID = cfg.ShortIDs[0]
	}
}

func applyAdvancedXrayFields(cfg core.XrayCoreConfig, n *topology.NodeConfig) {
	n.Fingerprint = core.FirstNonEmpty(cfg.ClientFingerprint, n.Fingerprint)
	n.SpiderX = core.FirstNonEmpty(cfg.SpiderX, n.SpiderX)
	n.DomainStrategy = core.FirstNonEmpty(cfg.DomainStrategy, n.DomainStrategy)
	n.BlockPrivateIPs = core.FirstNonEmpty(cfg.BlockPrivateIPs, n.BlockPrivateIPs)
	if cfg.Sniffing != nil {
		n.SniffingMode = core.FirstNonEmpty(cfg.Sniffing.Enabled, n.SniffingMode)
		if len(cfg.Sniffing.DestOverride) > 0 {
			n.SniffingDestOverride = append([]string(nil), cfg.Sniffing.DestOverride...)
		}
		if cfg.Sniffing.RouteOnly != nil {
			n.SniffingRouteOnly = *cfg.Sniffing.RouteOnly
		}
	}
	if cfg.TransitXMux != nil {
		n.TransitXHTTPXMux = fromCoreXMux(cfg.TransitXMux)
	}
	if cfg.Sockopt != nil && cfg.Sockopt.TCPKeepAliveInterval != nil {
		v := *cfg.Sockopt.TCPKeepAliveInterval
		n.TransitTCPKeepAliveInterval = &v
	}
}

// SyncXrayNodeConfig performs a bidirectional sync between n's legacy fields and n.CoreConfigJSON.
func SyncXrayNodeConfig(n *topology.NodeConfig) (core.XrayCoreConfig, error) {
	if n == nil {
		return core.XrayCoreConfig{}, errors.New("core: target node is nil")
	}
	cfg, err := CoreConfigFromNode(*n)
	if err != nil {
		return core.XrayCoreConfig{}, err
	}
	if err := ApplyXrayCoreConfigToNode(cfg, n); err != nil {
		return core.XrayCoreConfig{}, err
	}
	return cfg, nil
}

func parseAndValidateXrayCoreConfig(rawJSON string) (core.XrayCoreConfig, error) {
	var cfg core.XrayCoreConfig
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed != "" && trimmed != "{}" {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return core.XrayCoreConfig{}, fmt.Errorf("core: invalid xray core_config_json: %w", err)
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return core.XrayCoreConfig{}, errors.New("core: xray core_config_json must be a single JSON object")
		}
	}
	if err := validateXrayCoreConfig(&cfg); err != nil {
		return core.XrayCoreConfig{}, err
	}
	return cfg, nil
}

func validateXrayCoreConfig(cfg *core.XrayCoreConfig) error {
	if err := validateXrayCoreTransportAndReality(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreSecurityAndDownload(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreClientInbounds(cfg); err != nil {
		return err
	}
	if err := validateXrayCoreTransitInbounds(cfg); err != nil {
		return err
	}
	return validateXrayCoreTuning(cfg)
}

func validateXrayCoreTransportAndReality(cfg *core.XrayCoreConfig) error {
	if cfg.ClientTransport != "" {
		ct, err := topology.NormalizeCoreClientTransport(cfg.ClientTransport)
		if err != nil {
			return err
		}
		cfg.ClientTransport = ct
	}
	if cfg.TransitTransport != "" {
		tt, err := topology.NormalizeCoreTransitTransport(cfg.TransitTransport)
		if err != nil {
			return err
		}
		cfg.TransitTransport = tt
	}
	if cfg.RealityMode != "" && cfg.RealityMode != topology.RealityModeSelfSteal && cfg.RealityMode != topology.RealityModeExternal {
		return fmt.Errorf("core: invalid reality_mode %q", cfg.RealityMode)
	}
	if cfg.RealitySNI != "" {
		if err := topology.ValidateSNI(cfg.RealitySNI); err != nil {
			return err
		}
	}
	if cfg.RealityDest != "" {
		if err := topology.ValidateExternalDest(cfg.RealityDest, nil); err != nil {
			return err
		}
	}
	return validateXrayCorePortsAndShortIDs(cfg)
}

func validateXrayCorePortsAndShortIDs(cfg *core.XrayCoreConfig) error {
	for _, port := range []struct {
		name string
		val  int
	}{
		{"cover_tls_port", cfg.CoverTLSPort},
		{"direct_port", cfg.DirectPort},
		{"transit_port", cfg.TransitPort},
	} {
		if port.val < 0 || port.val > 65535 {
			return fmt.Errorf("core: invalid %s %d", port.name, port.val)
		}
	}
	for _, sid := range cfg.ShortIDs {
		if err := topology.ValidateShortID(sid); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreTuning(cfg *core.XrayCoreConfig) error {
	if cfg.ClientFingerprint != "" {
		fp, err := topology.NormalizeFingerprint(cfg.ClientFingerprint)
		if err != nil {
			return err
		}
		cfg.ClientFingerprint = fp
	}
	if cfg.SpiderX != "" {
		spx, err := topology.NormalizeSpiderX(cfg.SpiderX)
		if err != nil {
			return err
		}
		cfg.SpiderX = spx
	}
	if cfg.XMux != nil {
		if _, err := topology.NormalizeXHTTPXMux(fromCoreXMux(cfg.XMux)); err != nil {
			return err
		}
	}
	if cfg.TransitXMux != nil {
		if _, err := topology.NormalizeXHTTPXMux(fromCoreXMux(cfg.TransitXMux)); err != nil {
			return err
		}
	}
	if cfg.Sockopt != nil {
		if err := topology.ValidateTransitTCPKeepAliveInterval(cfg.Sockopt.TCPKeepAliveInterval); err != nil {
			return err
		}
		if cfg.Sockopt.TCPKeepAliveIdle != nil && (*cfg.Sockopt.TCPKeepAliveIdle < 0 || *cfg.Sockopt.TCPKeepAliveIdle > 86_400) {
			return fmt.Errorf("core: invalid tcp_keep_alive_idle %d", *cfg.Sockopt.TCPKeepAliveIdle)
		}
	}
	return validateXrayCorePolicy(cfg)
}

func validateXrayCorePolicy(cfg *core.XrayCoreConfig) error {
	if cfg.DomainStrategy != "" {
		ds, err := topology.NormalizeDomainStrategy(cfg.DomainStrategy)
		if err != nil {
			return err
		}
		cfg.DomainStrategy = ds
	}
	if cfg.Sniffing != nil {
		if cfg.Sniffing.Enabled != "" {
			sm, err := normalizeCoreToggle(cfg.Sniffing.Enabled, "sniffing.enabled")
			if err != nil {
				return err
			}
			cfg.Sniffing.Enabled = sm
		}
		if len(cfg.Sniffing.DestOverride) > 0 {
			sdo, err := topology.NormalizeSniffingDestOverride(cfg.Sniffing.DestOverride)
			if err != nil {
				return err
			}
			cfg.Sniffing.DestOverride = sdo
		}
	}
	if cfg.BlockPrivateIPs != "" {
		bpi, err := normalizeCoreToggle(cfg.BlockPrivateIPs, "block_private_ips")
		if err != nil {
			return err
		}
		cfg.BlockPrivateIPs = bpi
	}
	return nil
}

func normalizeCoreToggle(val, fieldName string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", topology.SniffingModeAuto:
		return topology.SniffingModeAuto, nil
	case topology.SniffingModeTrue, topology.SniffingModeOn:
		return topology.SniffingModeTrue, nil
	case topology.SniffingModeFalse, topology.SniffingModeOff:
		return topology.SniffingModeFalse, nil
	default:
		return "", fmt.Errorf("core: unsupported %s %q (allowed: auto, true, false)", fieldName, val)
	}
}

func toCoreXMux(s *topology.XHTTPXMuxSettings) *core.XrayXMuxConfig {
	if s == nil {
		return nil
	}
	return &core.XrayXMuxConfig{
		MaxConcurrency:   s.MaxConcurrency,
		MaxConnections:   s.MaxConnections,
		CMaxReuseTimes:   s.CMaxReuseTimes,
		HMaxRequestTimes: s.HMaxRequestTimes,
		HMaxReusableSecs: s.HMaxReusableSecs,
		HKeepAlivePeriod: s.HKeepAlivePeriod,
	}
}

func fromCoreXMux(c *core.XrayXMuxConfig) *topology.XHTTPXMuxSettings {
	if c == nil {
		return nil
	}
	return &topology.XHTTPXMuxSettings{
		MaxConcurrency:   c.MaxConcurrency,
		MaxConnections:   c.MaxConnections,
		CMaxReuseTimes:   c.CMaxReuseTimes,
		HMaxRequestTimes: c.HMaxRequestTimes,
		HMaxReusableSecs: c.HMaxReusableSecs,
		HKeepAlivePeriod: c.HKeepAlivePeriod,
	}
}

func renderXrayManagedMode(cfg *xraywire.Config) ([]byte, string, error) {
	wire, err := xraywire.MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", err
	}
	structCfg := *cfg
	structCfg.Inbounds = stripLiveClientsFromInbounds(cfg.Inbounds)
	structRaw, err := xraywire.MarshalDeterministic(&structCfg)
	if err != nil {
		return nil, "", err
	}
	return wire, core.SHA256Hex(structRaw), nil
}

func stripLiveClientsFromInbounds(inbounds []xraywire.InboundConfig) []xraywire.InboundConfig {
	out := make([]xraywire.InboundConfig, len(inbounds))
	for i, inb := range inbounds {
		if isLiveClientInboundTag(inb.Tag) {
			switch st := inb.Settings.(type) {
			case xraywire.VLESSInboundSettings:
				st.Clients = []topology.VLESSClient{}
				inb.Settings = st
			case *xraywire.VLESSInboundSettings:
				if st != nil {
					copied := *st
					copied.Clients = []topology.VLESSClient{}
					inb.Settings = &copied
				}
			}
		}
		out[i] = inb
	}
	return out
}

func isLiveClientInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	if lower == "api" || lower == "transit" || strings.HasPrefix(lower, "transit-") {
		return false
	}
	return lower == "client" || strings.HasPrefix(lower, "client-")
}

func renderXrayTemplateMode(managed *xraywire.Config, templateText string) ([]byte, string, error) {
	tmplObj, err := core.ParseJSONObjectStrict(templateText, core.MaxTemplateBytes, core.ErrInvalidTemplate)
	if err != nil {
		return nil, "", err
	}
	managedBytes, err := xraywire.MarshalDeterministic(managed)
	if err != nil {
		return nil, "", err
	}
	var managedObj map[string]any
	if err := json.Unmarshal(managedBytes, &managedObj); err != nil {
		return nil, "", err
	}

	enforcePrivateCIDR := managedBlocksPrivateCIDRs(managed) &&
		(managedHasFreedomOutbound(managed) || templateHasFreedomOutbound(tmplObj))
	if err := validateXrayTemplateSafety(tmplObj, managed, enforcePrivateCIDR); err != nil {
		return nil, "", err
	}

	merged := mergeXrayTemplateObjects(tmplObj, managedObj, managed)
	allowedWGListen := collectManagedWGTransitListens(managed)
	for _, inb := range core.SliceOfMaps(merged["inbounds"]) {
		if err := validateNonLoopbackDangerousXrayInbound(inb, core.ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
		if err := validatePlaintextVLESSInboundLoopback(inb, true, allowedWGListen, core.ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
		if err := validateXrayInboundTLSCertPaths(inb, core.ErrInvalidTemplate); err != nil {
			return nil, "", err
		}
	}
	if err := validateMergedTemplateInboundBinds(merged); err != nil {
		return nil, "", err
	}
	if err := validateMergedOutboundsGraph(merged); err != nil {
		return nil, "", err
	}

	wire, err := core.MarshalJSONDeterministic(merged)
	if err != nil {
		return nil, "", err
	}

	structObj := core.CloneJSONMap(merged)
	stripLiveClientsInMap(structObj)
	structRaw, err := core.MarshalJSONDeterministic(structObj)
	if err != nil {
		return nil, "", err
	}
	return wire, core.SHA256Hex(structRaw), nil
}

var allowedXrayTemplateTopLevelKeys = map[string]struct{}{
	"log":              {},
	"api":              {},
	"stats":            {},
	"policy":           {},
	"dns":              {},
	"inbounds":         {},
	"outbounds":        {},
	"routing":          {},
	"observatory":      {},
	"burstObservatory": {},
}

func validateXrayTemplateSafety(tmplObj map[string]any, managed *xraywire.Config, enforcePrivateCIDRStrategy bool) error {
	if err := validateXrayTemplateTopLevelKeys(tmplObj); err != nil {
		return err
	}
	if err := validateXrayLogSection(tmplObj, core.ErrInvalidTemplate); err != nil {
		return err
	}
	if err := validateXrayTemplateObjectSections(tmplObj); err != nil {
		return err
	}
	if err := validateXrayTemplateDNSSection(tmplObj); err != nil {
		return err
	}
	if err := validateTemplateAPISection(tmplObj); err != nil {
		return err
	}
	if inbVal, hasInb := tmplObj["inbounds"]; hasInb {
		inbList, ok := inbVal.([]any)
		if !ok || len(inbList) == 0 {
			return fmt.Errorf("%w: template inbounds cannot be empty or remove api inbound", core.ErrInvalidTemplate)
		}
		if err := validateTemplateInbounds(inbList, managed); err != nil {
			return err
		}
	}
	if err := validateTemplateOutbounds(tmplObj); err != nil {
		return err
	}
	if err := validateTemplateObservatorySection(tmplObj, managed); err != nil {
		return err
	}
	return validateTemplateRoutingSection(tmplObj, enforcePrivateCIDRStrategy)
}

func validateTemplateObservatorySection(tmplObj map[string]any, managed *xraywire.Config) error {
	if burstVal, hasBurst := tmplObj["burstObservatory"]; hasBurst {
		burstMap, ok := burstVal.(map[string]any)
		if !ok || burstMap == nil {
			return fmt.Errorf("%w: burstObservatory must be a JSON object", core.ErrInvalidTemplate)
		}
		if managed != nil && managed.Observatory != nil {
			return fmt.Errorf("%w: template burstObservatory conflicts with managed observatory required by prefer transit", core.ErrInvalidTemplate)
		}
		if err := validateBurstObservatoryFields(burstMap, core.ErrInvalidTemplate); err != nil {
			return err
		}
	}
	obsVal, hasObs := tmplObj["observatory"]
	if !hasObs {
		return nil
	}
	obsMap, ok := obsVal.(map[string]any)
	if !ok || obsMap == nil {
		return fmt.Errorf("%w: observatory must be a JSON object", core.ErrInvalidTemplate)
	}
	return validateObservatoryFields(obsMap, core.ErrInvalidTemplate)
}

func validateObservatoryProbeURL(obsMap map[string]any, sentinel error) error {
	rawURLVal, exists, err := topology.LookupCaseInsensitiveField(obsMap, "probeURL")
	if err != nil {
		return fmt.Errorf("%w: observatory.probeURL: %w", sentinel, err)
	}
	if !exists {
		return nil
	}
	rawURL, ok := rawURLVal.(string)
	if !ok {
		return fmt.Errorf("%w: observatory.probeURL must be a string", sentinel)
	}
	if _, err := upstream.ValidateProbeURL(rawURL, upstream.ValidateOptions{}); err != nil {
		return fmt.Errorf("%w: invalid observatory.probeURL: %w", sentinel, err)
	}
	return nil
}

func validateObservatoryFields(obsMap map[string]any, sentinel error) error {
	if err := validateObservatoryProbeURL(obsMap, sentinel); err != nil {
		return err
	}
	if intervalVal, exists := obsMap["probeInterval"]; exists {
		interval, ok := intervalVal.(string)
		if !ok || strings.TrimSpace(interval) == "" || strings.ContainsAny(interval, "\r\n\t") {
			return fmt.Errorf("%w: observatory.probeInterval must be a non-empty string", sentinel)
		}
	}
	if concVal, exists := obsMap["enableConcurrency"]; exists {
		if _, ok := concVal.(bool); !ok {
			return fmt.Errorf("%w: observatory.enableConcurrency must be a boolean", sentinel)
		}
	}
	if selVal, exists := obsMap["subjectSelector"]; exists {
		selList, ok := selVal.([]any)
		if !ok {
			return fmt.Errorf("%w: observatory.subjectSelector must be an array", sentinel)
		}
		for _, item := range selList {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return fmt.Errorf("%w: observatory.subjectSelector entries must be non-empty strings", sentinel)
			}
		}
	}
	return nil
}

func validateTemplateAPISection(tmplObj map[string]any) error {
	apiVal, hasAPI := tmplObj["api"]
	if !hasAPI {
		return nil
	}
	apiMap, ok := apiVal.(map[string]any)
	if !ok || apiMap == nil {
		return fmt.Errorf("%w: api section must be a JSON object", core.ErrInvalidTemplate)
	}
	if tag, _ := apiMap["tag"].(string); tag != "api" {
		return fmt.Errorf("%w: api.tag must remain \"api\"", core.ErrInvalidTemplate)
	}
	return validateAPIServices(apiMap["services"], core.ErrInvalidTemplate)
}

func isExplicitlyDisabledBlockPrivateIPs(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case topology.BlockPrivateIPsOff, topology.BlockPrivateIPsFalse:
		return true
	default:
		return false
	}
}

func isExplicitlyEnabledBlockPrivateIPs(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case topology.BlockPrivateIPsOn, topology.BlockPrivateIPsTrue:
		return true
	default:
		return false
	}
}

func managedHasFreedomOutbound(managed *xraywire.Config) bool {
	if managed == nil {
		return false
	}
	for _, raw := range managed.Outbounds {
		var ob struct {
			Protocol string `json:"protocol"`
		}
		if json.Unmarshal(raw, &ob) == nil && strings.EqualFold(strings.TrimSpace(ob.Protocol), "freedom") {
			return true
		}
	}
	return false
}

func templateHasFreedomOutbound(tmplObj map[string]any) bool {
	rawOutbounds, exists, err := topology.LookupCaseInsensitiveField(tmplObj, "outbounds")
	if err != nil || !exists {
		return false
	}
	for _, ob := range core.SliceOfMaps(rawOutbounds) {
		proto, _, perr := lookupXrayString(ob, "protocol", "outbounds[].protocol", core.ErrInvalidTemplate)
		if perr == nil && strings.EqualFold(strings.TrimSpace(proto), "freedom") {
			return true
		}
	}
	return false
}

func managedBlocksPrivateCIDRs(managed *xraywire.Config) bool {
	if managed == nil {
		return false
	}
	for _, r := range managed.Routing.Rules {
		if r.OutboundTag == "block" && len(r.IP) > 0 {
			return true
		}
	}
	return false
}

func routingMapBlocksPrivateCIDRs(routing map[string]any) bool {
	for _, r := range core.SliceOfMaps(routing["rules"]) {
		ob, _ := r["outboundTag"].(string)
		if ob == "block" && len(anySlice(r["ip"])) > 0 {
			return true
		}
	}
	return false
}

func isIPResolvingDomainStrategy(ds string) bool {
	return ds == topology.DomainStrategyIPOnDemand || ds == topology.DomainStrategyIPIfNonMatch
}

func validateTemplateRoutingSection(tmplObj map[string]any, enforcePrivateCIDRStrategy bool) error {
	routingMap, err := lookupXrayMap(tmplObj, "routing", "routing", core.ErrInvalidTemplate)
	if err != nil || routingMap == nil {
		return err
	}
	ds, hasDS, err := lookupXrayString(routingMap, "domainStrategy", "routing.domainStrategy", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if hasDS && strings.TrimSpace(ds) != "" && enforcePrivateCIDRStrategy && !isIPResolvingDomainStrategy(strings.TrimSpace(ds)) {
		return fmt.Errorf("%w: routing.domainStrategy %q is not allowed when private-CIDR blocking is enabled (allowed: %q, %q)",
			core.ErrInvalidTemplate, ds, topology.DomainStrategyIPOnDemand, topology.DomainStrategyIPIfNonMatch)
	}
	if balancersVal, hasBalancers := routingMap["balancers"]; hasBalancers {
		if err := validateTemplateBalancers(balancersVal); err != nil {
			return err
		}
	}
	return validateTemplateRoutingRules(routingMap)
}

func validateTemplateRoutingRules(routingMap map[string]any) error {
	rulesVal, hasRules := routingMap["rules"]
	if !hasRules {
		return nil
	}
	rulesList, ok := rulesVal.([]any)
	if !ok {
		return fmt.Errorf("%w: routing.rules must be an array", core.ErrInvalidTemplate)
	}
	for _, item := range rulesList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: routing.rules entries must be JSON objects", core.ErrInvalidTemplate)
		}
	}
	if hasBrokenAPIRoutingRule(rulesList) {
		return fmt.Errorf("%w: template breaks required api routing rule", core.ErrInvalidTemplate)
	}
	return nil
}

func validateTemplateBalancers(val any) error {
	list, ok := val.([]any)
	if !ok {
		return fmt.Errorf("%w: routing.balancers must be an array", core.ErrInvalidTemplate)
	}
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: routing.balancers entries must be JSON objects", core.ErrInvalidTemplate)
		}
		tag, _ := m["tag"].(string)
		if strings.TrimSpace(tag) == "" {
			return fmt.Errorf("%w: routing.balancers entries must have a non-empty string tag", core.ErrInvalidTemplate)
		}
	}
	return nil
}

func validateTemplateInbounds(inbList []any, managed *xraywire.Config) error {
	var managedByTag map[string]xraywire.InboundConfig
	var allowedWGListen map[string]string
	if managed != nil {
		managedByTag = make(map[string]xraywire.InboundConfig, len(managed.Inbounds))
		for _, inb := range managed.Inbounds {
			managedByTag[inb.Tag] = inb
		}
		allowedWGListen = collectManagedWGTransitListens(managed)
	}

	foundAPI := false
	for _, raw := range inbList {
		isAPI, err := validateSingleTemplateInbound(raw, managedByTag, allowedWGListen)
		if err != nil {
			return err
		}
		if isAPI {
			foundAPI = true
		}
	}
	if !foundAPI {
		return fmt.Errorf("%w: template removes required \"api\" inbound", core.ErrInvalidTemplate)
	}
	return nil
}

func validateSingleTemplateInbound(raw any, managedByTag map[string]xraywire.InboundConfig, allowedWGListen map[string]string) (bool, error) {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return false, fmt.Errorf("%w: inbound entry must be a JSON object", core.ErrInvalidTemplate)
	}
	tag, _, err := lookupXrayString(m, "tag", "inbound.tag", core.ErrInvalidTemplate)
	if err != nil {
		return false, err
	}
	if tag == "api" {
		if err := validateAPIInboundMap(m, core.ErrInvalidTemplate); err != nil {
			return false, err
		}
		return true, nil
	}
	managedInb, isManaged := managedByTag[tag]
	if err := validateNonLoopbackDangerousXrayInbound(m, core.ErrInvalidTemplate); err != nil {
		return false, err
	}
	if err := validateTemplateInboundProtocol(m, managedInb, isManaged); err != nil {
		return false, err
	}
	if err := validatePlaintextVLESSInboundLoopback(m, true, allowedWGListen, core.ErrInvalidTemplate); err != nil {
		return false, err
	}
	if err := validateXrayInboundTLSCertPaths(m, core.ErrInvalidTemplate); err != nil {
		return false, err
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag)), "client-in-") {
		return false, fmt.Errorf("%w: template must not define reserved managed inbound tag %q", core.ErrInvalidTemplate, tag)
	}
	if isManaged {
		if err := validateManagedInboundAccountsPreserved(m, managedInb); err != nil {
			return false, err
		}
	}
	return false, nil
}

func validateManagedInboundAccountsPreserved(tmplInb map[string]any, managedInb xraywire.InboundConfig) error {
	vless, ok := managedInb.Settings.(xraywire.VLESSInboundSettings)
	if !ok {
		return nil
	}
	settingsVal, hasSettings := tmplInb["settings"]
	if !hasSettings {
		return nil
	}
	settingsMap, ok := settingsVal.(map[string]any)
	if !ok || settingsMap == nil {
		return fmt.Errorf("%w: managed inbound %q settings must be an object", core.ErrInvalidTemplate, managedInb.Tag)
	}
	clientsVal, hasClients := settingsMap["clients"]
	if !hasClients {
		return nil
	}
	clientList, ok := clientsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: managed inbound %q settings.clients must be an array", core.ErrInvalidTemplate, managedInb.Tag)
	}
	present := make(map[string]string, len(clientList))
	for _, c := range clientList {
		cm, ok := c.(map[string]any)
		if !ok || cm == nil {
			continue
		}
		email, _ := cm["email"].(string)
		id, _ := cm["id"].(string)
		if email != "" {
			present[email] = id
		}
	}
	for _, expected := range vless.Clients {
		gotID, exists := present[expected.Email]
		if !exists || gotID != expected.ID {
			return fmt.Errorf("%w: template removes or alters managed chain account %q on inbound %q", core.ErrInvalidTemplate, expected.Email, managedInb.Tag)
		}
	}
	return nil
}

func mergeXrayTemplateObjects(tmplObj, managedObj map[string]any, _ *xraywire.Config) map[string]any {
	out := make(map[string]any, len(allowedXrayTemplateTopLevelKeys))
	for key, val := range tmplObj {
		if _, allowed := allowedXrayTemplateTopLevelKeys[key]; allowed {
			out[key] = val
		}
	}
	out = core.CloneJSONMap(out)
	// Always ensure core telemetry/api/policy are present if omitted, and merge managed inbounds/outbounds/routing/observatory.
	for _, key := range []string{"log", "api", "stats"} {
		if v, exists := out[key]; !exists || v == nil {
			out[key] = managedObj[key]
		}
	}
	out["policy"] = mergePolicySection(core.MapVal(out["policy"]), core.MapVal(managedObj["policy"]))
	if managedObs := core.MapVal(managedObj["observatory"]); len(managedObs) > 0 {
		out["observatory"] = mergeObservatorySection(core.MapVal(out["observatory"]), managedObs)
	}
	out["inbounds"] = mergeByTag(core.SliceOfMaps(out["inbounds"]), core.SliceOfMaps(managedObj["inbounds"]))
	out["outbounds"] = mergeOutboundsPreserveBlockLast(core.SliceOfMaps(out["outbounds"]), core.SliceOfMaps(managedObj["outbounds"]))
	out["routing"] = mergeRoutingSection(core.MapVal(out["routing"]), core.MapVal(managedObj["routing"]))
	return out
}

func mergePolicySection(tmplPolicy, managedPolicy map[string]any) map[string]any {
	if len(tmplPolicy) == 0 {
		return core.CloneJSONMap(managedPolicy)
	}
	out := core.CloneJSONMap(tmplPolicy)
	sys := core.CloneJSONMap(core.MapVal(out["system"]))
	if sys == nil {
		sys = make(map[string]any, len(requiredPolicySystemStatsFlags))
	}
	for _, flag := range requiredPolicySystemStatsFlags {
		sys[flag] = true
	}
	out["system"] = sys

	levels := core.CloneJSONMap(core.MapVal(out["levels"]))
	if levels == nil {
		levels = make(map[string]any)
	}
	lvl0 := core.CloneJSONMap(core.MapVal(levels["0"]))
	if lvl0 == nil {
		lvl0 = make(map[string]any, len(requiredPolicyLevelStatsFlags))
	}
	for _, flag := range requiredPolicyLevelStatsFlags {
		lvl0[flag] = true
	}
	levels["0"] = lvl0
	out["levels"] = levels
	return out
}

func mergeObservatorySection(tmplObs, managedObs map[string]any) map[string]any {
	out := core.CloneJSONMap(managedObs)
	if len(tmplObs) == 0 {
		return out
	}
	for _, key := range []string{"probeURL", "probeInterval", "enableConcurrency"} {
		if v, exists := tmplObs[key]; exists {
			out[key] = v
		}
	}
	seen := make(map[string]struct{})
	var merged []any
	for _, raw := range anySlice(managedObs["subjectSelector"]) {
		if s, ok := raw.(string); ok && s != "" {
			if _, dup := seen[s]; !dup {
				seen[s] = struct{}{}
				merged = append(merged, s)
			}
		}
	}
	for _, raw := range anySlice(tmplObs["subjectSelector"]) {
		if s, ok := raw.(string); ok && s != "" {
			if _, dup := seen[s]; !dup {
				seen[s] = struct{}{}
				merged = append(merged, s)
			}
		}
	}
	if len(merged) > 0 {
		out["subjectSelector"] = merged
	}
	return out
}

func mergeByTag(tmplItems, managedItems []map[string]any) []any {
	managedMap := make(map[string]map[string]any, len(managedItems))
	managedOrder := make([]string, 0, len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		managedMap[tag] = m
		managedOrder = append(managedOrder, tag)
	}

	seen := make(map[string]struct{}, len(managedItems))
	out := make([]any, 0, len(tmplItems)+len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		seen[tag] = struct{}{}
		out = append(out, m)
	}
	for _, m := range tmplItems {
		tag, _ := m["tag"].(string)
		if _, isManaged := seen[tag]; isManaged {
			continue
		}
		if _, isManaged := managedMap[tag]; !isManaged {
			out = append(out, m)
		}
	}
	_ = managedOrder
	return out
}

func mergeOutboundsPreserveBlockLast(tmplItems, managedItems []map[string]any) []any {
	managedTags := make(map[string]struct{}, len(managedItems))
	var blockItem map[string]any
	nonBlockManaged := make([]any, 0, len(managedItems))
	for _, m := range managedItems {
		tag, _ := m["tag"].(string)
		managedTags[tag] = struct{}{}
		if tag == "block" {
			blockItem = m
			continue
		}
		nonBlockManaged = append(nonBlockManaged, m)
	}
	out := make([]any, 0, len(tmplItems)+len(managedItems))
	out = append(out, nonBlockManaged...)
	for _, m := range tmplItems {
		tag, _ := m["tag"].(string)
		if _, isManaged := managedTags[tag]; isManaged {
			continue
		}
		out = append(out, m)
	}
	if blockItem != nil {
		out = append(out, blockItem)
	}
	return out
}

func mergeRoutingSection(tmplRouting, managedRouting map[string]any) map[string]any {
	out := core.CloneJSONMap(managedRouting)
	if tmplRouting == nil {
		return out
	}
	applyTemplateDomainStrategy(out, tmplRouting, managedRouting)
	managedBalancers := core.SliceOfMaps(managedRouting["balancers"])
	tmplBalancers := core.SliceOfMaps(tmplRouting["balancers"])
	if len(managedBalancers) > 0 || len(tmplBalancers) > 0 {
		out["balancers"] = mergeByTag(tmplBalancers, managedBalancers)
	}
	tmplRules := core.SliceOfMaps(tmplRouting["rules"])
	if len(tmplRules) == 0 {
		return out
	}
	out["rules"] = mergeRoutingRules(tmplRules, core.SliceOfMaps(managedRouting["rules"]))
	return out
}

func applyTemplateDomainStrategy(out, tmplRouting, managedRouting map[string]any) {
	dsVal, hasDS, err := topology.LookupCaseInsensitiveField(tmplRouting, "domainStrategy")
	if err != nil || !hasDS {
		return
	}
	ds, ok := dsVal.(string)
	if !ok {
		return
	}
	trimmed := strings.TrimSpace(ds)
	if trimmed != "" && (!routingMapBlocksPrivateCIDRs(managedRouting) || isIPResolvingDomainStrategy(trimmed)) {
		out["domainStrategy"] = trimmed
	}
}

func mergeRoutingRules(tmplRules, managedRules []map[string]any) []any {
	var guardRules []any
	var otherManagedRules []any
	var catchAll any
	if len(managedRules) > 0 {
		last := managedRules[len(managedRules)-1]
		if isCatchAllBlockRule(last) {
			catchAll = last
			managedRules = managedRules[:len(managedRules)-1]
		}
	}
	for _, r := range managedRules {
		ob, _ := r["outboundTag"].(string)
		if ob == "api" || ob == "block" {
			guardRules = append(guardRules, r)
			continue
		}
		otherManagedRules = append(otherManagedRules, r)
	}
	prefix := make([]any, 0, len(managedRules)+len(tmplRules)+1)
	prefix = append(prefix, guardRules...)
	prefix = append(prefix, otherManagedRules...)
	for _, r := range tmplRules {
		if isManagedRuleDuplicate(r) {
			continue
		}
		prefix = append(prefix, r)
	}
	if catchAll != nil {
		prefix = append(prefix, catchAll)
	}
	return prefix
}

func isCatchAllBlockRule(r map[string]any) bool {
	ob, _ := r["outboundTag"].(string)
	if ob != "block" {
		return false
	}
	return len(anySlice(r["domain"])) == 0 && len(anySlice(r["ip"])) == 0 && len(anySlice(r["protocol"])) == 0
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func isManagedRuleDuplicate(r map[string]any) bool {
	ob, _ := r["outboundTag"].(string)
	if ob == "api" {
		return true
	}
	return isCatchAllBlockRule(r)
}

func validateMergedOutboundsGraph(merged map[string]any) error {
	obs := core.SliceOfMaps(merged["outbounds"])
	rawObs := make([]json.RawMessage, 0, len(obs))
	for _, m := range obs {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		rawObs = append(rawObs, b)
	}
	return topology.ValidateDialerProxyGraph(rawObs)
}

func validateRawXrayStructure(obj map[string]any) error {
	if err := validateXrayLogSection(obj, core.ErrInvalidRawConfig); err != nil {
		return err
	}
	if err := validateRawXrayInbounds(obj); err != nil {
		return err
	}
	if err := validateRawXrayObservatory(obj); err != nil {
		return err
	}
	return validateRawXrayOutbounds(obj)
}

func validateRawXrayObservatory(obj map[string]any) error {
	obsMap, err := lookupXrayMap(obj, "observatory", "observatory", core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	if obsMap != nil {
		if err := validateObservatoryFields(obsMap, core.ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	burstMap, err := lookupXrayMap(obj, "burstObservatory", "burstObservatory", core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	if burstMap != nil {
		if err := validateBurstObservatoryFields(burstMap, core.ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	return nil
}

func validateRawXrayInbounds(obj map[string]any) error {
	inbVal, hasInb := obj["inbounds"]
	if !hasInb {
		return fmt.Errorf("%w: missing inbounds array", core.ErrInvalidRawConfig)
	}
	inbList, ok := inbVal.([]any)
	if !ok || len(inbList) == 0 {
		return fmt.Errorf("%w: inbounds must be a non-empty array", core.ErrInvalidRawConfig)
	}
	foundAPI := false
	for _, item := range inbList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: inbound must be a JSON object", core.ErrInvalidRawConfig)
		}
		if tag, _ := m["tag"].(string); tag == "api" {
			if err := validateAPIInboundMap(m, core.ErrInvalidRawConfig); err != nil {
				return err
			}
			foundAPI = true
			continue
		}
		if err := validateNonLoopbackDangerousXrayInbound(m, core.ErrInvalidRawConfig); err != nil {
			return err
		}
		if err := validatePlaintextVLESSInboundLoopback(m, true, nil, core.ErrInvalidRawConfig); err != nil {
			return err
		}
		if err := validateXrayInboundTLSCertPaths(m, core.ErrInvalidRawConfig); err != nil {
			return err
		}
	}
	if !foundAPI {
		return fmt.Errorf("%w: missing required \"api\" inbound", core.ErrInvalidRawConfig)
	}
	return nil
}

func validateRawXrayOutbounds(obj map[string]any) error {
	obsVal, hasObs := obj["outbounds"]
	if !hasObs {
		return nil
	}
	obsList, ok := obsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: outbounds must be an array", core.ErrInvalidRawConfig)
	}
	rawObs := make([]json.RawMessage, 0, len(obsList))
	for _, item := range obsList {
		b, err := json.Marshal(item)
		if err != nil {
			return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
		}
		rawObs = append(rawObs, b)
	}
	if err := topology.ValidateDialerProxyGraph(rawObs); err != nil {
		return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	return nil
}

func validateAPIInboundMap(m map[string]any, sentinel error) error {
	proto, _ := m["protocol"].(string)
	if proto != "dokodemo-door" {
		return fmt.Errorf("%w: api inbound protocol must be \"dokodemo-door\"", sentinel)
	}
	listen, _ := m["listen"].(string)
	if listen != "127.0.0.1" && listen != "::1" {
		return fmt.Errorf("%w: api inbound listen must be loopback (127.0.0.1 or ::1)", sentinel)
	}
	return nil
}

func validateAPIServices(v any, sentinel error) error {
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: api.services must be an array", sentinel)
	}
	svcs := make([]string, 0, len(arr))
	for _, s := range arr {
		if str, ok := s.(string); ok {
			svcs = append(svcs, str)
		}
	}
	if !slices.Contains(svcs, "HandlerService") || !slices.Contains(svcs, "StatsService") {
		return fmt.Errorf("%w: api.services must include HandlerService and StatsService", sentinel)
	}
	return nil
}

func hasBrokenAPIRoutingRule(rules []any) bool {
	for _, item := range rules {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			continue
		}
		inTags, ok := m["inboundTag"].([]any)
		if !ok {
			continue
		}
		for _, t := range inTags {
			if ts, _ := t.(string); ts == "api" {
				ob, _ := m["outboundTag"].(string)
				if ob != "api" {
					return true
				}
			}
		}
	}
	return false
}

// RedactXrayConfig returns a JSON copy of raw with private keys, passwords, and user UUIDs masked.
func RedactXrayConfig(raw []byte) ([]byte, error) {
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("core: redact xray config: %w", err)
	}
	redactXrayValue(doc, "")
	return core.MarshalJSONDeterministic(doc)
}

func redactXrayValue(v any, parentKey string) {
	switch cur := v.(type) {
	case map[string]any:
		redactXrayMap(cur, parentKey)
	case []any:
		for _, elem := range cur {
			redactXrayValue(elem, parentKey)
		}
	}
}

func redactXrayMap(cur map[string]any, parentKey string) {
	for k, val := range cur {
		lower := strings.ToLower(k)
		if isSecretField(lower) || (k == "id" && (parentKey == "clients" || parentKey == "users")) {
			if s, ok := val.(string); ok && s != "" {
				cur[k] = core.RedactedSecretValue
				continue
			}
		}
		if parentKey == "certificates" && lower == "key" {
			switch kv := val.(type) {
			case string:
				if kv != "" {
					cur[k] = core.RedactedSecretValue
					continue
				}
			case []any:
				if len(kv) > 0 {
					cur[k] = []any{core.RedactedSecretValue}
					continue
				}
			}
		}
		redactXrayValue(val, lower)
	}
}

func isSecretField(lower string) bool {
	return lower == "privatekey" || lower == "private_key" || lower == "secretkey" || lower == "password"
}

func computeRawXrayStructuralHash(wire []byte) string {
	var obj map[string]any
	if err := json.Unmarshal(wire, &obj); err != nil || obj == nil {
		return core.SHA256Hex(wire)
	}
	stripLiveClientsInMap(obj)
	b, err := core.MarshalJSONDeterministic(obj)
	if err != nil {
		return core.SHA256Hex(wire)
	}
	return core.SHA256Hex(b)
}

func stripLiveClientsInMap(obj map[string]any) {
	for _, rawInb := range core.SliceOfMaps(obj["inbounds"]) {
		tag, _ := rawInb["tag"].(string)
		if !isLiveClientInboundTag(tag) {
			continue
		}
		settings, ok := rawInb["settings"].(map[string]any)
		if !ok || settings == nil {
			continue
		}
		settings["clients"] = []any{}
	}
}

// New constructs an Driver.
func New() *Driver { return NewXrayDriver() }

// CoreConfig aliases core.XrayCoreConfig.
type CoreConfig = core.XrayCoreConfig

var (
	_ core.CoreDriver                  = (*Driver)(nil)
	_ core.ClientInboundProvider       = (*Driver)(nil)
	_ core.TransitInboundProvider      = (*Driver)(nil)
	_ core.ManagedTLSProvider          = (*Driver)(nil)
	_ core.ConfigRedactor              = (*Driver)(nil)
	_ core.ExpectedInboundTagsProvider = (*Driver)(nil)
	_ core.NodeConfigSynchronizer      = (*Driver)(nil)
	_ core.TopologyNodeParserProvider  = (*Driver)(nil)
)

// SyncNodeConfig synchronizes structured Xray core_config_json fields onto legacy NodeConfig fields.
func (d *Driver) SyncNodeConfig(n *topology.NodeConfig) error {
	_, err := SyncXrayNodeConfig(n)
	return err
}

// RedactConfig redacts secret keys/UUIDs/passwords from Xray wire/template JSON.
func (d *Driver) RedactConfig(raw []byte) ([]byte, error) {
	return RedactXrayConfig(raw)
}

// ExpectedInboundTags extracts client-facing VLESS inbound tags from rendered Xray JSON,
// excluding loopback API and transit listeners.
func (d *Driver) ExpectedInboundTags(rawWireConfig []byte) ([]string, error) {
	var doc struct {
		Inbounds []struct {
			Tag      string `json:"tag"`
			Protocol string `json:"protocol"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(rawWireConfig, &doc); err != nil {
		return nil, fmt.Errorf("core: parse xray wire config for inbound tags: %w", err)
	}
	tags := make([]string, 0, len(doc.Inbounds))
	for _, inb := range doc.Inbounds {
		if inb.Tag == "" || inb.Tag == "api" || inb.Protocol == "dokodemo-door" {
			continue
		}
		if inb.Tag == "transit" || strings.HasPrefix(inb.Tag, "transit-") {
			continue
		}
		tags = append(tags, inb.Tag)
	}
	return tags, nil
}
