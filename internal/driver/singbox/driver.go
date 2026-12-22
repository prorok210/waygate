package singbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

// Driver implements CoreDriver, ClientInboundProvider, TransitInboundProvider, and ManagedTLSProvider for sing-box multiprotocol nodes.
type Driver struct{}

var (
	_ core.ClientInboundProvider  = (*Driver)(nil)
	_ core.TransitInboundProvider = (*Driver)(nil)
	_ core.ManagedTLSProvider     = (*Driver)(nil)
)

// NewSingboxDriver constructs a Driver.
func NewSingboxDriver() *Driver {
	return &Driver{}
}

// Spec returns the static CoreSpec for Driver.
//
// Contract notes:
//   - SupportsTrafficStats is true via strictly loopback-only experimental.v2ray_api
//     (StatsService) and experimental.clash_api (active client connections).
//   - SupportsLiveUserSync remains false because upstream sing-box does not expose a
//     stable incremental user add/remove gRPC API without restarting/reloading; user
//     updates propagate via atomic config swap and service restart (SupportsGracefulReload is false, matching pending.go).
func (d *Driver) Spec() core.CoreSpec {
	return core.CoreSpec{
		Type:           core.CoreTypeSingbox,
		DisplayName:    "sing-box (Hysteria2 / TUIC / AnyTLS / VLESS)",
		ConfigFormat:   core.FormatJSON,
		TemplateFormat: core.FormatJSON,
		Capabilities: core.CoreCapabilities{
			SupportsClientTermination: true,
			SupportsL4Passthrough:     false,
			SupportsLiveUserSync:      false,
			SupportsTrafficStats:      true,
			SupportsGracefulReload:    false,
			SupportsRawTemplate:       true,
		},
	}
}

// ClientInbounds enumerates the effective client-facing inbounds for a sing-box node.
func (d *Driver) ClientInbounds(nc core.NodeContext) ([]core.ClientInboundDescriptor, error) {
	if nc.EffectiveCoreType() != core.CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect client inbounds for core_type %q", nc.EffectiveCoreType())
	}
	inbs, err := ResolveSingboxClientInbounds(nc.NormalizedNode())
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
	out := make([]core.ClientInboundDescriptor, len(inbs))
	for i, inb := range inbs {
		netName := core.InboundNetworkTCP
		if InboundNetwork(inb.Protocol) == "udp" {
			netName = core.InboundNetworkUDP
		}
		secMode := inb.SecurityMode
		sni := inb.RealitySNI
		if secMode != topology.SecurityModeReality {
			sni = core.FirstNonEmpty(inb.TLSSNI, strings.ToLower(strings.TrimSpace(nc.Node.PublicDomain)))
		} else if sni == "" {
			sni = nc.Node.RealitySNI
		}
		var certSource, acmeChallenge string
		if secMode == topology.SecurityModeTLS {
			certSource = topology.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, "")
			if certSource == topology.TLSCertSourceManagedACME {
				acmeChallenge = core.FirstNonEmpty(inb.TLSACMEChallenge, topology.TLSACMEChallengeDNS01)
			}
		}
		out[i] = core.ClientInboundDescriptor{
			Tag:                   inb.Tag,
			Label:                 inb.Label,
			IsDefault:             i == firstEnabledIdx || (firstEnabledIdx == -1 && i == 0),
			Enabled:               inb.EffectiveEnabled(),
			Protocol:              inb.Protocol,
			ListenPort:            inb.Port,
			ListenScope:           singboxInboundListenScope(inb, secMode),
			PublishedPort:         singboxInboundPublishedPort(inb),
			Network:               netName,
			Transport:             core.FirstNonEmpty(inb.Transport, inb.Protocol),
			SecurityMode:          secMode,
			SNI:                   sni,
			ALPN:                  append([]string(nil), inb.TLSALPN...),
			TLSCertSource:         certSource,
			TLSACMEChallenge:      acmeChallenge,
			SupportsL4Passthrough: netName == core.InboundNetworkTCP && secMode != topology.SecurityModeNone,
			SNIRoutable:           netName == core.InboundNetworkTCP && secMode != topology.SecurityModeNone,
			AcceptProxyProtocol:   inb.AcceptProxyProtocol,
			CDNHost:               inb.CDNHost,
			CDNPort:               inb.CDNPort,
			WireTagPrefix:         topology.NamedInboundWireTagPrefix(inb.Tag),
		}
	}
	return out, nil
}

// TransitInbounds enumerates the primary and named transit inbounds for a sing-box node.
func (d *Driver) TransitInbounds(nc core.NodeContext) ([]core.TransitInboundDescriptor, error) {
	if nc.EffectiveCoreType() != core.CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect transit inbounds for core_type %q", nc.EffectiveCoreType())
	}
	cfg, err := ParseSingboxCoreConfig(nc.EffectiveCoreConfigJSON())
	if err != nil {
		return nil, err
	}
	primaryPort := cfg.EffectiveTransitPort()
	out := make([]core.TransitInboundDescriptor, 0, 1+len(cfg.TransitInbounds))
	out = append(out, core.TransitInboundDescriptor{
		Tag:           "",
		IsDefault:     true,
		Enabled:       true,
		Protocol:      topology.ClientProtocolVLESS,
		Network:       core.InboundNetworkTCP,
		Transport:     cfg.EffectiveTransitTransport(),
		SecurityMode:  topology.SecurityModeReality,
		ListenPort:    primaryPort,
		ListenScope:   core.ListenScopePublic,
		PublishedPort: primaryPort,
		SNI:           strings.TrimSpace(nc.Node.RealitySNI),
		WireTagPrefix: "transit",
	})
	for _, tin := range cfg.TransitInbounds {
		sec := tin.EffectiveSecurityMode()
		sni := core.FirstNonEmpty(tin.RealitySNI, nc.Node.RealitySNI)
		var certSrc, challenge string
		if sec != topology.SecurityModeReality {
			cdnDomain := ""
			if tin.CDNHost != "" && !topology.IsPublicEndpointIP(tin.CDNHost) {
				cdnDomain = strings.ToLower(tin.CDNHost)
			}
			sni = core.FirstNonEmpty(tin.TLSSNI, strings.ToLower(strings.TrimSpace(nc.Node.PublicDomain)), cdnDomain)
			if sec == topology.SecurityModeTLS {
				certSrc = topology.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, "")
				if certSrc == topology.TLSCertSourceManagedACME {
					challenge = core.FirstNonEmpty(tin.TLSACMEChallenge, topology.TLSACMEChallengeDNS01)
				}
			}
		}
		pubPort := tin.Port
		if tin.CDNPort > 0 {
			pubPort = tin.CDNPort
		} else if sec == topology.SecurityModeNone {
			pubPort = topology.DefaultPublicPort
		}
		scope := core.ListenScopePublic
		if sec == topology.SecurityModeNone {
			scope = core.ListenScopeLoopback
		}
		proto := tin.EffectiveProtocol()
		out = append(out, core.TransitInboundDescriptor{
			Tag:              tin.Tag,
			Label:            tin.Label,
			IsDefault:        false,
			Enabled:          tin.EffectiveEnabled(),
			Protocol:         proto,
			Network:          core.InboundNetworkTCP,
			Transport:        core.FirstNonEmpty(tin.EffectiveTransport(), proto),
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
			WireTagPrefix:    topology.NamedTransitInboundWireTagPrefix(tin.Tag),
		})
	}
	return out, nil
}

func singboxInboundListenScope(inb InboundConfig, secMode string) string {
	if secMode == topology.SecurityModeNone || inb.Listen == "127.0.0.1" || inb.Listen == "::1" {
		return core.ListenScopeLoopback
	}
	return core.ListenScopePublic
}

func singboxInboundPublishedPort(inb InboundConfig) int {
	if inb.CDNPort > 0 {
		return inb.CDNPort
	}
	return inb.Port
}

// NormalizeCoreConfig parses, validates, and canonically serializes CoreConfig JSON.
func (d *Driver) NormalizeCoreConfig(rawJSON string) (string, error) {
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
func (d *Driver) ValidateNode(nc core.NodeContext) error {
	if nc.EffectiveCoreType() != core.CoreTypeSingbox {
		return fmt.Errorf("core: singbox driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	cfg, err := CoreConfigFromNode(nc.NormalizedNode())
	if err != nil {
		return err
	}
	if _, err := topology.ExtractNodeManagedTLSSpecs(nc.NormalizedNode()); err != nil {
		return err
	}
	if mode == core.ConfigModeTemplate {
		tmplObj, err := core.ParseJSONObjectStrict(nc.EffectiveConfigTemplate(), core.MaxTemplateBytes, core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		if err := validateSingboxTemplateExperimental(tmplObj, &cfg, nc.BuildTags); err != nil {
			return err
		}
	}
	if mode == core.ConfigModeRaw {
		return d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate()))
	}
	return nil
}

// CoreConfigFromNode builds a normalized CoreConfig by merging node-level
// REALITY fields from xray.NodeConfig with any explicit settings in n.CoreConfigJSON.
func CoreConfigFromNode(n topology.NodeConfig) (CoreConfig, error) {
	return MergeSingboxCoreConfigFromNode(n, "")
}

// MergeSingboxCoreConfigFromNode builds a normalized CoreConfig from n, honoring
// intentional clearing when rawSubmittedJSON explicitly contains reality_mode, reality_sni,
// reality_dest, or cover_tls_port (even as empty string or zero). When rawSubmittedJSON is
// empty (snapshot / read paths), unset fields populate from n.
func MergeSingboxCoreConfigFromNode(n topology.NodeConfig, rawSubmittedJSON string) (CoreConfig, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return CoreConfig{}, err
	}
	rawKeys := extractJSONObjectKeys(rawSubmittedJSON)
	hasKey := func(k string) bool {
		_, ok := rawKeys[k]
		return ok
	}

	if !hasKey("reality_mode") || cfg.RealityMode == "" {
		cfg.RealityMode = core.FirstNonEmpty(cfg.RealityMode, n.RealityMode, topology.RealityModeSelfSteal)
	}
	if !hasKey("reality_sni") {
		cfg.RealitySNI = core.FirstNonEmpty(cfg.RealitySNI, n.RealitySNI)
	}
	if !hasKey("reality_dest") {
		if hasKey("reality_mode") && cfg.RealityMode == topology.RealityModeSelfSteal {
			cfg.RealityDest = ""
		} else {
			cfg.RealityDest = core.FirstNonEmpty(cfg.RealityDest, n.RealityDest)
		}
	}
	if !hasKey("cover_tls_port") {
		if cfg.RealityMode == topology.RealityModeExternal {
			cfg.CoverTLSPort = 0
		} else if cfg.CoverTLSPort == 0 {
			cfg.CoverTLSPort = n.CoverTLSPort
		}
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return CoreConfig{}, fmt.Errorf("core: marshal merged singbox core config: %w", err)
	}
	return ParseSingboxCoreConfig(string(raw))
}

// ApplySingboxCoreConfigToNode writes CoreConfig node-level REALITY fields back onto
// xray.NodeConfig and updates n.CoreConfigJSON canonically. Unlike Xray's legacy merge,
// empty reality_sni / reality_dest and zero cover_tls_port are applied explicitly so callers
// can clear fields or switch modes cleanly.
func ApplySingboxCoreConfigToNode(cfg CoreConfig, n *topology.NodeConfig) error {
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
	n.CoreType = core.CoreTypeSingbox
	n.RealityMode = core.FirstNonEmpty(normCfg.RealityMode, topology.RealityModeSelfSteal)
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
func (d *Driver) ManagedTLSSpecs(nc core.NodeContext) ([]core.ManagedTLSCertSpec, error) {
	if nc.EffectiveCoreType() != core.CoreTypeSingbox {
		return nil, fmt.Errorf("core: singbox driver cannot inspect core_type %q", nc.EffectiveCoreType())
	}
	specs, err := topology.ExtractNodeManagedTLSSpecs(nc.NormalizedNode())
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

// ValidateWireConfig validates raw sing-box JSON bytes fail-closed.
func (d *Driver) ValidateWireConfig(raw []byte) error {
	obj, err := core.ParseJSONObjectStrict(string(raw), core.MaxRawConfigBytes, core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	inbVal, hasInb := obj["inbounds"]
	if !hasInb {
		return fmt.Errorf("%w: missing inbounds array", core.ErrInvalidRawConfig)
	}
	inbList, ok := inbVal.([]any)
	if !ok || len(inbList) == 0 {
		return fmt.Errorf("%w: inbounds must be a non-empty array", core.ErrInvalidRawConfig)
	}
	for _, item := range inbList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: inbound must be a JSON object", core.ErrInvalidRawConfig)
		}
		typ := strings.ToLower(strings.TrimSpace(strVal(m["type"])))
		if typ == "" {
			return fmt.Errorf("%w: inbound missing type", core.ErrInvalidRawConfig)
		}
		if err := validateRawSingboxInboundSecurity(m, typ); err != nil {
			return err
		}
	}
	if err := validateSingboxLogSection(obj, core.ErrInvalidRawConfig); err != nil {
		return err
	}
	if err := validateRawSingboxOutbounds(obj); err != nil {
		return err
	}
	if err := validateRawSingboxEndpoints(obj); err != nil {
		return err
	}
	if err := validateRawSingboxRoute(obj); err != nil {
		return err
	}
	return validateRawSingboxExperimental(obj, inbList)
}

func validateRawSingboxInboundSecurity(m map[string]any, typ string) error {
	if err := validateRawSingboxInboundPrecheck(m, typ); err != nil {
		return err
	}
	switch typ {
	case "socks", "http", "mixed", "direct":
		listen := strings.TrimSpace(strVal(m["listen"]))
		if listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("%w: %s inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", core.ErrInvalidRawConfig, typ, strVal(m["tag"]))
		}
		return nil
	case topology.ClientProtocolAnyTLS:
		tlsMap := core.MapVal(m["tls"])
		tlsEnabled, _ := tlsMap["enabled"].(bool)
		if !tlsEnabled {
			return fmt.Errorf("%w: anytls inbound %q requires tls.enabled=true", core.ErrInvalidRawConfig, strVal(m["tag"]))
		}
		return nil
	case topology.ClientProtocolVLESS:
		tlsMap := core.MapVal(m["tls"])
		tlsEnabled, _ := tlsMap["enabled"].(bool)
		if tlsEnabled {
			return nil
		}
		listen := strings.TrimSpace(strVal(m["listen"]))
		if listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("%w: plaintext VLESS inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", core.ErrInvalidRawConfig, strVal(m["tag"]))
		}
		return nil
	default:
		return nil
	}
}

func validateRawSingboxInboundPrecheck(m map[string]any, typ string) error {
	if tr := core.MapVal(m["transport"]); tr != nil {
		if strings.EqualFold(strings.TrimSpace(strVal(tr["type"])), topology.ClientTransportXHTTP) {
			return fmt.Errorf("%w: singbox inbound %q cannot use xhttp transport", core.ErrInvalidRawConfig, strVal(m["tag"]))
		}
	}
	if err := validateRawSingboxTLSPaths(m["tls"], "tls"); err != nil {
		return err
	}
	if typ == topology.ClientProtocolHysteria2 {
		return validateRawSingboxMasquerade(m)
	}
	return nil
}

func validateRawSingboxMasquerade(m map[string]any) error {
	rawMasq, exists := m["masquerade"]
	if !exists || rawMasq == nil {
		return nil
	}
	encoded, err := json.Marshal(rawMasq)
	if err != nil {
		return fmt.Errorf("%w: invalid masquerade: %w", core.ErrInvalidRawConfig, err)
	}
	var masq Masquerade
	if err := json.Unmarshal(encoded, &masq); err != nil {
		return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	inb := InboundConfig{
		Tag:        strVal(m["tag"]),
		Protocol:   topology.ClientProtocolHysteria2,
		Masquerade: &masq,
	}
	if err := validateSingboxMasquerade(&inb); err != nil {
		return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	return nil
}

func validateRawSingboxTLSPaths(rawTLS any, prefix string) error {
	tlsMap := core.MapVal(rawTLS)
	if tlsMap == nil {
		return nil
	}
	if certPath := strVal(tlsMap["certificate_path"]); certPath != "" {
		if err := topology.ValidateLocalFilePath(certPath, prefix+".certificate_path"); err != nil {
			return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
		}
	}
	if keyPath := strVal(tlsMap["key_path"]); keyPath != "" {
		if err := topology.ValidateLocalFilePath(keyPath, prefix+".key_path"); err != nil {
			return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
		}
	}
	return validateRawSingboxTLSACME(tlsMap["acme"], prefix+".acme")
}

func validateRawSingboxTLSACME(rawACME any, prefix string) error {
	if rawACME == nil {
		return nil
	}
	acmeMap, ok := rawACME.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %s must be a JSON object", core.ErrInvalidRawConfig, prefix)
	}
	if dataDirVal, exists := acmeMap["data_directory"]; exists && dataDirVal != nil {
		dataDir, ok := dataDirVal.(string)
		if !ok {
			return fmt.Errorf("%w: %s.data_directory must be a string", core.ErrInvalidRawConfig, prefix)
		}
		if strings.TrimSpace(dataDir) != "" {
			if err := core.ValidateCoreLogFilePath(dataDir, prefix+".data_directory", core.ErrInvalidRawConfig); err != nil {
				return err
			}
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
		return fmt.Errorf("%w: outbounds must be an array", core.ErrInvalidRawConfig)
	}
	for _, item := range obsList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: outbound must be a JSON object", core.ErrInvalidRawConfig)
		}
		if tr := core.MapVal(m["transport"]); tr != nil {
			if strings.EqualFold(strings.TrimSpace(strVal(tr["type"])), topology.ClientTransportXHTTP) {
				return fmt.Errorf("%w: singbox outbound %q cannot use xhttp transport", core.ErrInvalidRawConfig, strVal(m["tag"]))
			}
		}
		if err := validateRawSingboxTLSPaths(m["tls"], "outbound.tls"); err != nil {
			return err
		}
	}
	return nil
}

func validateRawSingboxEndpoints(obj map[string]any) error {
	epVal, hasEP := obj["endpoints"]
	if !hasEP || epVal == nil {
		return nil
	}
	epList, ok := epVal.([]any)
	if !ok {
		return fmt.Errorf("%w: endpoints must be an array", core.ErrInvalidRawConfig)
	}
	for _, item := range epList {
		if err := validateRawSingboxEndpoint(item); err != nil {
			return err
		}
	}
	return nil
}

func validateRawSingboxEndpoint(item any) error {
	m, ok := item.(map[string]any)
	if !ok || m == nil {
		return fmt.Errorf("%w: endpoint must be a JSON object", core.ErrInvalidRawConfig)
	}
	if typ := strings.ToLower(strings.TrimSpace(strVal(m["type"]))); typ == "" {
		return fmt.Errorf("%w: endpoint missing type", core.ErrInvalidRawConfig)
	}
	if tr := core.MapVal(m["transport"]); tr != nil {
		if strings.EqualFold(strings.TrimSpace(strVal(tr["type"])), topology.ClientTransportXHTTP) {
			return fmt.Errorf("%w: singbox endpoint %q cannot use xhttp transport", core.ErrInvalidRawConfig, strVal(m["tag"]))
		}
	}
	if err := validateRawSingboxTLSPaths(m["tls"], "endpoint.tls"); err != nil {
		return err
	}
	return validateRawSingboxEndpointStateDir(m)
}

func validateRawSingboxEndpointStateDir(m map[string]any) error {
	stateDirVal, exists := m["state_directory"]
	if !exists || stateDirVal == nil {
		return nil
	}
	stateDir, ok := stateDirVal.(string)
	if !ok {
		return fmt.Errorf("%w: endpoint.state_directory must be a string", core.ErrInvalidRawConfig)
	}
	if strings.TrimSpace(stateDir) == "" {
		return nil
	}
	return core.ValidateCoreLogFilePath(stateDir, "endpoint.state_directory", core.ErrInvalidRawConfig)
}

func validateRawSingboxRoute(obj map[string]any) error {
	routeVal, hasRoute := obj["route"]
	if !hasRoute || routeVal == nil {
		return nil
	}
	routeMap, ok := routeVal.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: route must be a JSON object", core.ErrInvalidRawConfig)
	}
	rsVal, hasRS := routeMap["rule_set"]
	if !hasRS || rsVal == nil {
		return nil
	}
	rsList, ok := rsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: route.rule_set must be an array", core.ErrInvalidRawConfig)
	}
	for _, item := range rsList {
		if err := validateRawSingboxRuleSet(item); err != nil {
			return err
		}
	}
	return nil
}

func validateRawSingboxRuleSet(item any) error {
	m, ok := item.(map[string]any)
	if !ok || m == nil {
		return fmt.Errorf("%w: route.rule_set entries must be JSON objects", core.ErrInvalidRawConfig)
	}
	typ := strings.ToLower(strings.TrimSpace(strVal(m["type"])))
	switch typ {
	case "local":
		rawPath, ok := m["path"].(string)
		if !ok || strings.TrimSpace(rawPath) == "" {
			return fmt.Errorf("%w: local route.rule_set requires a non-empty path", core.ErrInvalidRawConfig)
		}
		return core.ValidateCoreLogFilePath(rawPath, "route.rule_set.path", core.ErrInvalidRawConfig)
	case "remote":
		rawURL, ok := m["url"].(string)
		if !ok || strings.TrimSpace(rawURL) == "" {
			return fmt.Errorf("%w: remote route.rule_set requires a non-empty url", core.ErrInvalidRawConfig)
		}
		if _, err := upstream.ValidateProbeURL(rawURL, upstream.ValidateOptions{}); err != nil {
			return fmt.Errorf("%w: invalid route.rule_set.url: %w", core.ErrInvalidRawConfig, err)
		}
		return nil
	case "inline":
		return nil
	default:
		return fmt.Errorf("%w: unsupported route.rule_set type %q", core.ErrInvalidRawConfig, typ)
	}
}

// Render builds sing-box wire configuration in managed, template, or raw mode with redaction and hashes.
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
		if nc.EffectiveCoreType() != core.CoreTypeSingbox {
			return core.RenderedConfig{}, fmt.Errorf("core: singbox driver cannot render core_type %q", nc.EffectiveCoreType())
		}
		return d.renderResolved(ctx.State, ctx.Compiled, nc)
	}
	state, nc, err := prepareSingboxRenderState(ctx)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	return d.renderResolved(state, nil, nc)
}

func (d *Driver) renderResolved(state topology.ClusterState, compiled *topology.CompiledCluster, nc core.NodeContext) (core.RenderedConfig, error) {
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return core.RenderedConfig{}, err
	}
	if mode == core.ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	var plan *CompiledNodePlan
	if compiled != nil {
		plan, err = BuildSingboxNodePlanFromCompiled(state, compiled, nc.Node.Name)
	} else {
		plan, err = BuildSingboxNodePlan(state, nc.Node.Name)
	}
	if err != nil {
		return core.RenderedConfig{}, err
	}
	doc, err := buildSingboxWireConfig(plan, nc.BuildTags)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	if mode == core.ConfigModeTemplate {
		doc, err = mergeSingboxTemplateDoc(doc, nc.EffectiveConfigTemplate(), nc.BuildTags)
		if err != nil {
			return core.RenderedConfig{}, err
		}
	}

	wire, err := core.MarshalJSONDeterministic(doc)
	if err != nil {
		return core.RenderedConfig{}, fmt.Errorf("core: marshal singbox config: %w", err)
	}
	redacted, err := RedactSingboxConfig(wire)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	hash := core.SHA256Hex(wire)
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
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
	wire, err := core.MarshalJSONDeterministic(canonical)
	if err != nil {
		return core.RenderedConfig{}, fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	redacted, err := RedactSingboxConfig(wire)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	hash := core.SHA256Hex(wire)
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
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

func prepareSingboxRenderState(ctx core.RenderContext) (topology.ClusterState, core.NodeContext, error) {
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
		if n.CoreType == core.CoreTypeSingbox {
			cfg, err := CoreConfigFromNode(n)
			if err != nil {
				return topology.ClusterState{}, core.NodeContext{}, err
			}
			if err := ApplySingboxCoreConfigToNode(cfg, &n); err != nil {
				return topology.ClusterState{}, core.NodeContext{}, err
			}
		} else if err := core.SyncNodeConfig(ctx.Registry, &n); err != nil {
			return topology.ClusterState{}, core.NodeContext{}, err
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
	if targetNC.EffectiveCoreType() != core.CoreTypeSingbox {
		return topology.ClusterState{}, core.NodeContext{}, fmt.Errorf("core: singbox driver cannot render core_type %q", targetNC.EffectiveCoreType())
	}
	state.Nodes = nodes
	return state, targetNC, nil
}

func mergeSingboxTemplateDoc(managed map[string]any, rawTemplate string, buildTags *proto.CoreBuildTags) (map[string]any, error) {
	tmplObj, err := core.ParseJSONObjectStrict(rawTemplate, core.MaxTemplateBytes, core.ErrInvalidTemplate)
	if err != nil {
		return nil, err
	}
	if err := validateSingboxLogSection(tmplObj, core.ErrInvalidTemplate); err != nil {
		return nil, err
	}
	if err := validateSingboxTemplateDocExperimental(tmplObj, core.SliceOfMaps(managed["inbounds"]), buildTags); err != nil {
		return nil, err
	}
	merged := core.CloneJSONMap(tmplObj)
	for _, key := range []string{"log", "dns", "endpoints", "inbounds", "outbounds", "route"} {
		val, ok := managed[key]
		if ok {
			merged[key] = val
		} else {
			delete(merged, key)
		}
	}
	if tmplLog := core.MapVal(tmplObj["log"]); tmplLog != nil && core.MapVal(managed["log"]) != nil {
		mergedLog := core.CloneJSONMap(tmplLog)
		for k, v := range core.MapVal(managed["log"]) {
			mergedLog[k] = v
		}
		merged["log"] = mergedLog
	}
	if mergedExp := mergeSingboxExperimental(core.MapVal(tmplObj["experimental"]), core.MapVal(managed["experimental"])); len(mergedExp) > 0 {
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
	return core.MarshalJSONDeterministic(doc)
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
				cur[k] = core.RedactedSecretValue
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

// New constructs a Driver (short alias for driver packages).
func New() *Driver { return NewSingboxDriver() }

var (
	_ core.CoreDriver                      = (*Driver)(nil)
	_ core.ConfigRedactor                  = (*Driver)(nil)
	_ core.ExpectedInboundTagsProvider     = (*Driver)(nil)
	_ core.NodeConfigSynchronizer          = (*Driver)(nil)
	_ core.SubmittedNodeConfigSynchronizer = (*Driver)(nil)
	_ core.StructuralSigExtrasProvider     = (*Driver)(nil)
)

// SyncNodeConfig synchronizes structured sing-box core_config_json fields onto legacy NodeConfig fields.
func (d *Driver) SyncNodeConfig(n *topology.NodeConfig) error {
	return d.SyncNodeConfigWithSubmitted(n, "")
}

// SyncNodeConfigWithSubmitted synchronizes structured sing-box core_config_json fields onto legacy
// NodeConfig fields while honoring intentional field clearing from rawSubmittedJSON.
func (d *Driver) SyncNodeConfigWithSubmitted(n *topology.NodeConfig, rawSubmittedJSON string) error {
	if n == nil {
		return nil
	}
	cfg, err := MergeSingboxCoreConfigFromNode(*n, rawSubmittedJSON)
	if err != nil {
		return err
	}
	return ApplySingboxCoreConfigToNode(cfg, n)
}

// StructuralSigExtras returns sing-box build-tag API feature flags for structural restart detection.
func (d *Driver) StructuralSigExtras(nc core.NodeContext) []core.StructuralSigField {
	includeV2Ray, includeClash := ResolveSingboxAPIFeatures(nc.BuildTags)
	return []core.StructuralSigField{
		{Key: "singbox_v2ray_api", Value: strconv.FormatBool(includeV2Ray)},
		{Key: "singbox_clash_api", Value: strconv.FormatBool(includeClash)},
	}
}

// RedactConfig redacts secret fields in sing-box wire/template JSON.
func (d *Driver) RedactConfig(raw []byte) ([]byte, error) {
	return RedactSingboxConfig(raw)
}

// ExpectedInboundTags returns nil because sing-box does not support incremental live user sync.
func (d *Driver) ExpectedInboundTags([]byte) ([]string, error) {
	return nil, nil
}

// MergeSingboxTemplateDoc merges a managed sing-box document with an operator template.
func MergeSingboxTemplateDoc(managed map[string]any, rawTemplate string, buildTags *proto.CoreBuildTags) (map[string]any, error) {
	return mergeSingboxTemplateDoc(managed, rawTemplate, buildTags)
}
