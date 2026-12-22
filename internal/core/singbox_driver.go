package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/xray"
)

// SingboxDriver implements CoreDriver, ClientInboundProvider, TransitInboundProvider, and ManagedTLSProvider for sing-box multiprotocol nodes.
type SingboxDriver struct{}

var (
	_ ClientInboundProvider  = (*SingboxDriver)(nil)
	_ TransitInboundProvider = (*SingboxDriver)(nil)
	_ ManagedTLSProvider     = (*SingboxDriver)(nil)
)

// NewSingboxDriver constructs a SingboxDriver.
func NewSingboxDriver() *SingboxDriver {
	return &SingboxDriver{}
}

// Spec returns the static CoreSpec for SingboxDriver.
//
// Contract notes:
//   - SupportsTrafficStats is true via strictly loopback-only experimental.v2ray_api
//     (StatsService) and experimental.clash_api (active client connections).
//   - SupportsLiveUserSync remains false because upstream sing-box does not expose a
//     stable incremental user add/remove gRPC API without restarting/reloading; user
//     updates propagate via atomic config swap and graceful reload (SupportsGracefulReload).
func (d *SingboxDriver) Spec() CoreSpec {
	return CoreSpec{
		Type:           CoreTypeSingbox,
		DisplayName:    "sing-box (Hysteria2 / TUIC / AnyTLS / VLESS)",
		ConfigFormat:   FormatJSON,
		TemplateFormat: FormatJSON,
		Capabilities: CoreCapabilities{
			SupportsClientTermination: true,
			SupportsL4Passthrough:     false,
			SupportsLiveUserSync:      false,
			SupportsTrafficStats:      true,
			SupportsGracefulReload:    true,
			SupportsRawTemplate:       true,
		},
	}
}

// ClientInbounds enumerates the effective client-facing inbounds for a sing-box node.
func (d *SingboxDriver) ClientInbounds(nc NodeContext) ([]ClientInboundDescriptor, error) {
	if nc.EffectiveCoreType() != CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect client inbounds for core_type %q", nc.EffectiveCoreType())
	}
	inbs, err := xray.ResolveSingboxClientInbounds(nc.NormalizedNode())
	if err != nil {
		return nil, err
	}
	firstEnabledIdx := -1
	for i, inb := range inbs {
		if inb.EffectiveEnabled() {
			firstEnabledIdx = i
			break
		}
	}
	out := make([]ClientInboundDescriptor, len(inbs))
	for i, inb := range inbs {
		netName := InboundNetworkTCP
		if xray.SingboxInboundNetwork(inb.Protocol) == "udp" {
			netName = InboundNetworkUDP
		}
		secMode := inb.SecurityMode
		sni := inb.RealitySNI
		if secMode != xray.SecurityModeReality {
			sni = firstNonEmpty(inb.TLSSNI, strings.ToLower(strings.TrimSpace(nc.Node.PublicDomain)))
		} else if sni == "" {
			sni = nc.Node.RealitySNI
		}
		var certSource, acmeChallenge string
		if secMode == xray.SecurityModeTLS {
			certSource = xray.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, "")
			if certSource == xray.TLSCertSourceManagedACME {
				acmeChallenge = firstNonEmpty(inb.TLSACMEChallenge, xray.TLSACMEChallengeDNS01)
			}
		}
		out[i] = ClientInboundDescriptor{
			Tag:                   inb.Tag,
			Label:                 inb.Label,
			IsDefault:             i == firstEnabledIdx || (firstEnabledIdx == -1 && i == 0),
			Enabled:               inb.EffectiveEnabled(),
			Protocol:              inb.Protocol,
			ListenPort:            inb.Port,
			ListenScope:           singboxInboundListenScope(inb, secMode),
			PublishedPort:         singboxInboundPublishedPort(inb),
			Network:               netName,
			Transport:             firstNonEmpty(inb.Transport, inb.Protocol),
			SecurityMode:          secMode,
			SNI:                   sni,
			ALPN:                  append([]string(nil), inb.TLSALPN...),
			TLSCertSource:         certSource,
			TLSACMEChallenge:      acmeChallenge,
			SupportsL4Passthrough: netName == InboundNetworkTCP && secMode != xray.SecurityModeNone,
			SNIRoutable:           netName == InboundNetworkTCP && secMode != xray.SecurityModeNone,
			AcceptProxyProtocol:   inb.AcceptProxyProtocol,
			CDNHost:               inb.CDNHost,
			CDNPort:               inb.CDNPort,
			WireTagPrefix:         xray.NamedInboundWireTagPrefix(inb.Tag),
		}
	}
	return out, nil
}

// TransitInbounds enumerates the primary and named transit inbounds for a sing-box node.
func (d *SingboxDriver) TransitInbounds(nc NodeContext) ([]TransitInboundDescriptor, error) {
	if nc.EffectiveCoreType() != CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect transit inbounds for core_type %q", nc.EffectiveCoreType())
	}
	cfg, err := ParseSingboxCoreConfig(nc.EffectiveCoreConfigJSON())
	if err != nil {
		return nil, err
	}
	primaryPort := cfg.EffectiveTransitPort()
	out := make([]TransitInboundDescriptor, 0, 1+len(cfg.TransitInbounds))
	out = append(out, TransitInboundDescriptor{
		Tag:           "",
		IsDefault:     true,
		Enabled:       true,
		Protocol:      xray.ClientProtocolVLESS,
		Network:       InboundNetworkTCP,
		Transport:     cfg.EffectiveTransitTransport(),
		SecurityMode:  xray.SecurityModeReality,
		ListenPort:    primaryPort,
		ListenScope:   ListenScopePublic,
		PublishedPort: primaryPort,
		SNI:           strings.TrimSpace(nc.Node.RealitySNI),
		WireTagPrefix: "transit",
	})
	for _, tin := range cfg.TransitInbounds {
		sec := tin.EffectiveSecurityMode()
		sni := firstNonEmpty(tin.RealitySNI, nc.Node.RealitySNI)
		var certSrc, challenge string
		if sec != xray.SecurityModeReality {
			cdnDomain := ""
			if tin.CDNHost != "" && !xray.IsPublicEndpointIP(tin.CDNHost) {
				cdnDomain = strings.ToLower(tin.CDNHost)
			}
			sni = firstNonEmpty(tin.TLSSNI, strings.ToLower(strings.TrimSpace(nc.Node.PublicDomain)), cdnDomain)
			if sec == xray.SecurityModeTLS {
				certSrc = xray.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, "")
				if certSrc == xray.TLSCertSourceManagedACME {
					challenge = firstNonEmpty(tin.TLSACMEChallenge, xray.TLSACMEChallengeDNS01)
				}
			}
		}
		pubPort := tin.Port
		if tin.CDNPort > 0 {
			pubPort = tin.CDNPort
		} else if sec == xray.SecurityModeNone {
			pubPort = xray.DefaultPublicPort
		}
		scope := ListenScopePublic
		if sec == xray.SecurityModeNone {
			scope = ListenScopeLoopback
		}
		proto := tin.EffectiveProtocol()
		out = append(out, TransitInboundDescriptor{
			Tag:              tin.Tag,
			Label:            tin.Label,
			IsDefault:        false,
			Enabled:          tin.EffectiveEnabled(),
			Protocol:         proto,
			Network:          InboundNetworkTCP,
			Transport:        firstNonEmpty(tin.EffectiveTransport(), proto),
			SecurityMode:     sec,
			ListenPort:       tin.Port,
			ListenScope:      scope,
			PublishedPort:    pubPort,
			SNI:              sni,
			ALPN:             append([]string(nil), tin.TLSALPN...),
			TLSCertSource:    certSrc,
			TLSACMEChallenge: challenge,
			CDNHost:          tin.CDNHost,
			CDNPort:          tin.CDNPort,
			WireTagPrefix:    xray.NamedTransitInboundWireTagPrefix(tin.Tag),
		})
	}
	return out, nil
}

func singboxInboundListenScope(inb SingboxInboundConfig, secMode string) string {
	if secMode == xray.SecurityModeNone || inb.Listen == "127.0.0.1" || inb.Listen == "::1" {
		return ListenScopeLoopback
	}
	return ListenScopePublic
}

func singboxInboundPublishedPort(inb SingboxInboundConfig) int {
	if inb.CDNPort > 0 {
		return inb.CDNPort
	}
	return inb.Port
}

// NormalizeCoreConfig parses, validates, and canonically serializes SingboxCoreConfig JSON.
func (d *SingboxDriver) NormalizeCoreConfig(rawJSON string) (string, error) {
	cfg, err := ParseSingboxCoreConfig(rawJSON)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("core: marshal singbox core config: %w", err)
	}
	return string(b), nil
}

// ValidateNode validates a NodeContext configured with core_type "singbox".
func (d *SingboxDriver) ValidateNode(nc NodeContext) error {
	if nc.EffectiveCoreType() != CoreTypeSingbox {
		return fmt.Errorf("core: singbox driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	cfg, err := SingboxCoreConfigFromNode(nc.NormalizedNode())
	if err != nil {
		return err
	}
	if _, err := xray.ExtractNodeManagedTLSSpecs(nc.NormalizedNode()); err != nil {
		return err
	}
	if mode == ConfigModeTemplate {
		tmplObj, err := parseJSONObjectStrict(nc.EffectiveConfigTemplate(), MaxTemplateBytes, ErrInvalidTemplate)
		if err != nil {
			return err
		}
		if err := validateSingboxTemplateExperimental(tmplObj, &cfg, nc.BuildTags); err != nil {
			return err
		}
	}
	if mode == ConfigModeRaw {
		return d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate()))
	}
	return nil
}

// SingboxCoreConfigFromNode builds a normalized SingboxCoreConfig by merging node-level
// REALITY fields from xray.NodeConfig with any explicit settings in n.CoreConfigJSON.
func SingboxCoreConfigFromNode(n xray.NodeConfig) (SingboxCoreConfig, error) {
	return MergeSingboxCoreConfigFromNode(n, "")
}

// MergeSingboxCoreConfigFromNode builds a normalized SingboxCoreConfig from n, honoring
// intentional clearing when rawSubmittedJSON explicitly contains reality_mode, reality_sni,
// reality_dest, or cover_tls_port (even as empty string or zero). When rawSubmittedJSON is
// empty (snapshot / read paths), unset fields populate from n.
func MergeSingboxCoreConfigFromNode(n xray.NodeConfig, rawSubmittedJSON string) (SingboxCoreConfig, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return SingboxCoreConfig{}, err
	}
	rawKeys := extractJSONObjectKeys(rawSubmittedJSON)
	hasKey := func(k string) bool {
		_, ok := rawKeys[k]
		return ok
	}

	if !hasKey("reality_mode") || cfg.RealityMode == "" {
		cfg.RealityMode = firstNonEmpty(cfg.RealityMode, n.RealityMode, xray.RealityModeSelfSteal)
	}
	if !hasKey("reality_sni") {
		cfg.RealitySNI = firstNonEmpty(cfg.RealitySNI, n.RealitySNI)
	}
	if !hasKey("reality_dest") {
		if hasKey("reality_mode") && cfg.RealityMode == xray.RealityModeSelfSteal {
			cfg.RealityDest = ""
		} else {
			cfg.RealityDest = firstNonEmpty(cfg.RealityDest, n.RealityDest)
		}
	}
	if !hasKey("cover_tls_port") {
		if cfg.RealityMode == xray.RealityModeExternal {
			cfg.CoverTLSPort = 0
		} else if cfg.CoverTLSPort == 0 {
			cfg.CoverTLSPort = n.CoverTLSPort
		}
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return SingboxCoreConfig{}, fmt.Errorf("core: marshal merged singbox core config: %w", err)
	}
	return ParseSingboxCoreConfig(string(raw))
}

// ApplySingboxCoreConfigToNode writes SingboxCoreConfig node-level REALITY fields back onto
// xray.NodeConfig and updates n.CoreConfigJSON canonically. Unlike Xray's legacy merge,
// empty reality_sni / reality_dest and zero cover_tls_port are applied explicitly so callers
// can clear fields or switch modes cleanly.
func ApplySingboxCoreConfigToNode(cfg SingboxCoreConfig, n *xray.NodeConfig) error {
	if n == nil {
		return errors.New("core: target node is nil")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("core: marshal singbox core config: %w", err)
	}
	normCfg, err := ParseSingboxCoreConfig(string(raw))
	if err != nil {
		return err
	}
	normRaw, err := json.Marshal(normCfg)
	if err != nil {
		return fmt.Errorf("core: marshal normalized singbox core config: %w", err)
	}
	n.CoreType = CoreTypeSingbox
	n.RealityMode = firstNonEmpty(normCfg.RealityMode, xray.RealityModeSelfSteal)
	n.RealitySNI = normCfg.RealitySNI
	n.RealityDest = normCfg.RealityDest
	n.CoverTLSPort = normCfg.CoverTLSPort
	n.CoreConfigJSON = string(normRaw)
	return nil
}

func extractJSONObjectKeys(raw string) map[string]struct{} {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || len(obj) == 0 {
		return nil
	}
	keys := make(map[string]struct{}, len(obj))
	for k := range obj {
		keys[k] = struct{}{}
	}
	return keys
}

// ManagedTLSSpecs returns deduplicated managed ACME TLS certificate specs declared on a sing-box node.
func (d *SingboxDriver) ManagedTLSSpecs(nc NodeContext) ([]ManagedTLSCertSpec, error) {
	if nc.EffectiveCoreType() != CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect core_type %q", nc.EffectiveCoreType())
	}
	specs, err := xray.ExtractNodeManagedTLSSpecs(nc.NormalizedNode())
	if err != nil {
		return nil, err
	}
	out := make([]ManagedTLSCertSpec, 0, len(specs))
	for _, spec := range specs {
		out = append(out, ManagedTLSCertSpec{
			Domain:        spec.Domain,
			ChallengeType: spec.ChallengeType,
			CDNPort:       spec.CDNPort,
		})
	}
	return out, nil
}

// ValidateWireConfig validates raw sing-box JSON bytes fail-closed.
func (d *SingboxDriver) ValidateWireConfig(raw []byte) error {
	obj, err := parseJSONObjectStrict(string(raw), MaxRawConfigBytes, ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	inbVal, hasInb := obj["inbounds"]
	if !hasInb {
		return fmt.Errorf("%w: missing inbounds array", ErrInvalidRawConfig)
	}
	inbList, ok := inbVal.([]any)
	if !ok || len(inbList) == 0 {
		return fmt.Errorf("%w: inbounds must be a non-empty array", ErrInvalidRawConfig)
	}
	for _, item := range inbList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: inbound must be a JSON object", ErrInvalidRawConfig)
		}
		typ := strings.ToLower(strings.TrimSpace(strVal(m["type"])))
		if typ == "" {
			return fmt.Errorf("%w: inbound missing type", ErrInvalidRawConfig)
		}
		if err := validateRawSingboxInboundSecurity(m, typ); err != nil {
			return err
		}
	}
	if err := validateSingboxLogSection(obj, ErrInvalidRawConfig); err != nil {
		return err
	}
	if err := validateRawSingboxOutbounds(obj); err != nil {
		return err
	}
	return validateRawSingboxExperimental(obj, inbList)
}

func validateRawSingboxInboundSecurity(m map[string]any, typ string) error {
	if tr := mapVal(m["transport"]); tr != nil {
		if strings.EqualFold(strings.TrimSpace(strVal(tr["type"])), xray.ClientTransportXHTTP) {
			return fmt.Errorf("%w: singbox inbound %q cannot use xhttp transport", ErrInvalidRawConfig, strVal(m["tag"]))
		}
	}
	if err := validateRawSingboxInboundTLSPaths(m); err != nil {
		return err
	}
	switch typ {
	case "socks", "http", "mixed", "direct":
		listen := strings.TrimSpace(strVal(m["listen"]))
		if listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("%w: %s inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", ErrInvalidRawConfig, typ, strVal(m["tag"]))
		}
		return nil
	case xray.ClientProtocolAnyTLS:
		tlsMap := mapVal(m["tls"])
		tlsEnabled, _ := tlsMap["enabled"].(bool)
		if !tlsEnabled {
			return fmt.Errorf("%w: anytls inbound %q requires tls.enabled=true", ErrInvalidRawConfig, strVal(m["tag"]))
		}
		return nil
	case xray.ClientProtocolVLESS:
		tlsMap := mapVal(m["tls"])
		tlsEnabled, _ := tlsMap["enabled"].(bool)
		if tlsEnabled {
			return nil
		}
		listen := strings.TrimSpace(strVal(m["listen"]))
		if listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("%w: plaintext VLESS inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", ErrInvalidRawConfig, strVal(m["tag"]))
		}
		return nil
	default:
		return nil
	}
}

func validateRawSingboxInboundTLSPaths(m map[string]any) error {
	tlsMap := mapVal(m["tls"])
	if tlsMap == nil {
		return nil
	}
	if certPath := strVal(tlsMap["certificate_path"]); certPath != "" {
		if err := xray.ValidateLocalFilePath(certPath, "tls.certificate_path"); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
		}
	}
	if keyPath := strVal(tlsMap["key_path"]); keyPath != "" {
		if err := xray.ValidateLocalFilePath(keyPath, "tls.key_path"); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
		}
	}
	return nil
}

func validateRawSingboxOutbounds(obj map[string]any) error {
	obsVal, hasObs := obj["outbounds"]
	if !hasObs {
		return nil
	}
	obsList, ok := obsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: outbounds must be an array", ErrInvalidRawConfig)
	}
	for _, item := range obsList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: outbound must be a JSON object", ErrInvalidRawConfig)
		}
		if tr := mapVal(m["transport"]); tr != nil {
			if strings.EqualFold(strings.TrimSpace(strVal(tr["type"])), xray.ClientTransportXHTTP) {
				return fmt.Errorf("%w: singbox outbound %q cannot use xhttp transport", ErrInvalidRawConfig, strVal(m["tag"]))
			}
		}
	}
	return nil
}

// Render builds sing-box wire configuration in managed, template, or raw mode with redaction and hashes.
func (d *SingboxDriver) Render(ctx RenderContext) (RenderedConfig, error) {
	state, nc, err := prepareSingboxRenderState(ctx)
	if err != nil {
		return RenderedConfig{}, err
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return RenderedConfig{}, err
	}
	if mode == ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	plan, err := xray.BuildSingboxNodePlan(state, nc.Node.Name)
	if err != nil {
		return RenderedConfig{}, err
	}
	doc, err := buildSingboxWireConfig(plan, nc.BuildTags)
	if err != nil {
		return RenderedConfig{}, err
	}
	if mode == ConfigModeTemplate {
		doc, err = mergeSingboxTemplateDoc(doc, nc.EffectiveConfigTemplate(), nc.BuildTags)
		if err != nil {
			return RenderedConfig{}, err
		}
	}

	wire, err := marshalJSONDeterministic(doc)
	if err != nil {
		return RenderedConfig{}, fmt.Errorf("core: marshal singbox config: %w", err)
	}
	redacted, err := RedactSingboxConfig(wire)
	if err != nil {
		return RenderedConfig{}, err
	}
	hash := sha256Hex(wire)
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             FormatJSON,
	}, nil
}

func (d *SingboxDriver) renderRawMode(rawText string) (RenderedConfig, error) {
	if err := d.ValidateWireConfig([]byte(rawText)); err != nil {
		return RenderedConfig{}, err
	}
	var canonical any
	if err := json.Unmarshal([]byte(rawText), &canonical); err != nil {
		return RenderedConfig{}, fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
	}
	wire, err := marshalJSONDeterministic(canonical)
	if err != nil {
		return RenderedConfig{}, fmt.Errorf("%w: %w", ErrInvalidRawConfig, err)
	}
	redacted, err := RedactSingboxConfig(wire)
	if err != nil {
		return RenderedConfig{}, err
	}
	hash := sha256Hex(wire)
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             FormatJSON,
	}, nil
}

func prepareSingboxRenderState(ctx RenderContext) (xray.ClusterState, NodeContext, error) {
	state := ctx.State
	nodes := make([]xray.NodeConfig, len(state.Nodes))
	copy(nodes, state.Nodes)
	var targetNC NodeContext
	found := false

	for i := range nodes {
		nc := NodeContextFromNode(nodes[i])
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[nodes[i].ID]; ok {
				nc = override
			}
		}
		n := nc.NormalizedNode()
		switch n.CoreType {
		case CoreTypeXray:
			cfg, err := XrayCoreConfigFromNode(n)
			if err != nil {
				return xray.ClusterState{}, NodeContext{}, err
			}
			if err := ApplyXrayCoreConfigToNode(cfg, &n); err != nil {
				return xray.ClusterState{}, NodeContext{}, err
			}
		case CoreTypeSingbox:
			cfg, err := SingboxCoreConfigFromNode(n)
			if err != nil {
				return xray.ClusterState{}, NodeContext{}, err
			}
			if err := ApplySingboxCoreConfigToNode(cfg, &n); err != nil {
				return xray.ClusterState{}, NodeContext{}, err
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
		return xray.ClusterState{}, NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
	}
	if targetNC.EffectiveCoreType() != CoreTypeSingbox {
		return xray.ClusterState{}, NodeContext{}, fmt.Errorf("core: singbox driver cannot render core_type %q", targetNC.EffectiveCoreType())
	}
	state.Nodes = nodes
	return state, targetNC, nil
}

func mergeSingboxTemplateDoc(managed map[string]any, rawTemplate string, buildTags *proto.CoreBuildTags) (map[string]any, error) {
	tmplObj, err := parseJSONObjectStrict(rawTemplate, MaxTemplateBytes, ErrInvalidTemplate)
	if err != nil {
		return nil, err
	}
	if err := validateSingboxLogSection(tmplObj, ErrInvalidTemplate); err != nil {
		return nil, err
	}
	if err := validateSingboxTemplateDocExperimental(tmplObj, sliceOfMaps(managed["inbounds"]), buildTags); err != nil {
		return nil, err
	}
	merged := cloneJSONMap(tmplObj)
	for _, key := range []string{"log", "dns", "endpoints", "inbounds", "outbounds", "route"} {
		val, ok := managed[key]
		if ok {
			merged[key] = val
		} else {
			delete(merged, key)
		}
	}
	if tmplLog := mapVal(tmplObj["log"]); tmplLog != nil && mapVal(managed["log"]) != nil {
		mergedLog := cloneJSONMap(tmplLog)
		for k, v := range mapVal(managed["log"]) {
			mergedLog[k] = v
		}
		merged["log"] = mergedLog
	}
	if mergedExp := mergeSingboxExperimental(mapVal(tmplObj["experimental"]), mapVal(managed["experimental"])); len(mergedExp) > 0 {
		merged["experimental"] = mergedExp
	} else {
		delete(merged, "experimental")
	}
	return merged, nil
}

// RedactSingboxConfig masks sensitive credential material in rendered sing-box JSON.
func RedactSingboxConfig(wire []byte) ([]byte, error) {
	var doc any
	if err := json.Unmarshal(wire, &doc); err != nil {
		return nil, fmt.Errorf("core: parse rendered singbox json for redaction: %w", err)
	}
	redactSingboxValue(doc, "")
	return marshalJSONDeterministic(doc)
}

func redactSingboxValue(v any, parentKey string) {
	switch cur := v.(type) {
	case map[string]any:
		redactSingboxMap(cur, parentKey)
	case []any:
		for _, elem := range cur {
			redactSingboxValue(elem, parentKey)
		}
	}
}

func redactSingboxMap(cur map[string]any, parentKey string) {
	for k, val := range cur {
		lower := strings.ToLower(k)
		if isSingboxSecretField(lower) || (lower == "uuid" && (parentKey == "users" || parentKey == "outbounds" || parentKey == "")) {
			if s, ok := val.(string); ok && s != "" {
				cur[k] = redactedSecretValue
				continue
			}
		}
		redactSingboxValue(val, lower)
	}
}

func isSingboxSecretField(lower string) bool {
	return lower == "private_key" || lower == "secret_key" || lower == "pre_shared_key" ||
		lower == "password" || lower == "obfs_password" || lower == "secret"
}
