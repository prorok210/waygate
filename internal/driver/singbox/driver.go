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
		netName := core.InboundNetworkTCP
		if proto == topology.ClientProtocolHysteria2 {
			netName = core.InboundNetworkUDP
		}
		out = append(out, core.TransitInboundDescriptor{
			Tag:              tin.Tag,
			Label:            tin.Label,
			IsDefault:        false,
			Enabled:          tin.EffectiveEnabled(),
			Protocol:         proto,
			Network:          netName,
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
	if _, err := topology.ExtractNodeManagedTLSSpecsWithResolver(nc.NormalizedNode(), NewParserResolver()); err != nil {
		return err
	}
	if mode == core.ConfigModeTemplate {
		tmplObj, err := core.ParseJSONObjectStrict(nc.EffectiveConfigTemplate(), core.MaxTemplateBytes, core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		if err := validateSingboxRoute(tmplObj, core.ErrInvalidTemplate); err != nil {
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

// ValidateWireConfig validates raw sing-box JSON bytes fail-closed.
func (d *Driver) ValidateWireConfig(raw []byte) error {
	obj, err := core.ParseJSONObjectStrict(string(raw), core.MaxRawConfigBytes, core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	inbList, err := validateRawSingboxInbounds(obj)
	if err != nil {
		return err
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
	if err := validateSingboxRoute(obj, core.ErrInvalidRawConfig); err != nil {
		return err
	}
	return validateRawSingboxExperimental(obj, inbList)
}

func validateRawSingboxInbounds(obj map[string]any) ([]any, error) {
	inbList, hasInb, err := lookupRawSlice(obj, "inbounds", "inbounds", false)
	if err != nil {
		return nil, err
	}
	if !hasInb || len(inbList) == 0 {
		return nil, fmt.Errorf("%w: inbounds must be a non-empty array", core.ErrInvalidRawConfig)
	}
	for _, item := range inbList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return nil, fmt.Errorf("%w: inbound must be a JSON object", core.ErrInvalidRawConfig)
		}
		rawType, _, err := lookupRawString(m, "type", "inbound.type")
		if err != nil {
			return nil, err
		}
		typ := strings.ToLower(strings.TrimSpace(rawType))
		if typ == "" {
			return nil, fmt.Errorf("%w: inbound missing type", core.ErrInvalidRawConfig)
		}
		if err := validateRawSingboxInboundSecurity(m, typ); err != nil {
			return nil, err
		}
	}
	return inbList, nil
}

func lookupRawMap(m map[string]any, key, fieldDesc string) (map[string]any, error) {
	return lookupMapWithSentinel(m, key, fieldDesc, core.ErrInvalidRawConfig)
}

func lookupMapWithSentinel(m map[string]any, key, fieldDesc string, sentinel error) (map[string]any, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists || val == nil {
		return nil, nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be a JSON object", sentinel, fieldDesc)
	}
	return obj, nil
}

func lookupRawSlice(m map[string]any, key, fieldDesc string, allowNull bool) ([]any, bool, error) {
	return lookupSliceWithSentinel(m, key, fieldDesc, allowNull, core.ErrInvalidRawConfig)
}

func lookupSliceWithSentinel(m map[string]any, key, fieldDesc string, allowNull bool, sentinel error) ([]any, bool, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists {
		return nil, false, nil
	}
	if val == nil {
		if allowNull {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%w: %s must be an array", sentinel, fieldDesc)
	}
	list, ok := val.([]any)
	if !ok {
		return nil, false, fmt.Errorf("%w: %s must be an array", sentinel, fieldDesc)
	}
	return list, true, nil
}

func lookupRawString(m map[string]any, key, fieldDesc string) (string, bool, error) {
	return lookupStringWithSentinel(m, key, fieldDesc, core.ErrInvalidRawConfig)
}

func lookupStringWithSentinel(m map[string]any, key, fieldDesc string, sentinel error) (string, bool, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return "", false, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists || val == nil {
		return "", false, nil
	}
	s, ok := val.(string)
	if !ok {
		return "", false, fmt.Errorf("%w: %s must be a string", sentinel, fieldDesc)
	}
	return s, true, nil
}

func rawTLSEnabled(m map[string]any) (bool, error) {
	tlsMap, err := lookupRawMap(m, "tls", "inbound.tls")
	if err != nil || tlsMap == nil {
		return false, err
	}
	enabledVal, _, err := topology.LookupCaseInsensitiveField(tlsMap, "enabled")
	if err != nil {
		return false, fmt.Errorf("%w: inbound.tls: %w", core.ErrInvalidRawConfig, err)
	}
	enabled, _ := enabledVal.(bool)
	return enabled, nil
}

func requireRawLoopbackListen(m map[string]any, label, tag string) error {
	rawListen, _, err := lookupRawString(m, "listen", "inbound.listen")
	if err != nil {
		return err
	}
	listen := strings.TrimSpace(rawListen)
	if listen != "127.0.0.1" && listen != "::1" {
		return fmt.Errorf("%w: %s inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", core.ErrInvalidRawConfig, label, tag)
	}
	return nil
}

func validateRawSingboxInboundSecurity(m map[string]any, typ string) error {
	if err := validateRawSingboxInboundPrecheck(m, typ); err != nil {
		return err
	}
	tag, _, err := lookupRawString(m, "tag", "inbound.tag")
	if err != nil {
		return err
	}
	switch typ {
	case "socks", "http", "mixed", "direct":
		return requireRawLoopbackListen(m, typ, tag)
	case topology.ClientProtocolAnyTLS:
		tlsEnabled, err := rawTLSEnabled(m)
		if err != nil {
			return err
		}
		if !tlsEnabled {
			return fmt.Errorf("%w: anytls inbound %q requires tls.enabled=true", core.ErrInvalidRawConfig, tag)
		}
		return nil
	case topology.ClientProtocolVLESS:
		tlsEnabled, err := rawTLSEnabled(m)
		if err != nil {
			return err
		}
		if tlsEnabled {
			return nil
		}
		return requireRawLoopbackListen(m, "plaintext VLESS", tag)
	default:
		return nil
	}
}

func validateRawSingboxTransport(m map[string]any, kind, tag string) error {
	tr, err := lookupRawMap(m, "transport", kind+".transport")
	if err != nil || tr == nil {
		return err
	}
	rawType, _, err := lookupRawString(tr, "type", kind+".transport.type")
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(rawType), topology.ClientTransportXHTTP) {
		return fmt.Errorf("%w: singbox %s %q cannot use xhttp transport", core.ErrInvalidRawConfig, kind, tag)
	}
	return nil
}

func validateRawSingboxInboundPrecheck(m map[string]any, typ string) error {
	tag, _, err := lookupRawString(m, "tag", "inbound.tag")
	if err != nil {
		return err
	}
	if err := validateRawSingboxTransport(m, "inbound", tag); err != nil {
		return err
	}
	tlsVal, _, err := topology.LookupCaseInsensitiveField(m, "tls")
	if err != nil {
		return fmt.Errorf("%w: inbound.tls: %w", core.ErrInvalidRawConfig, err)
	}
	if err := validateRawSingboxTLSPaths(tlsVal, "tls"); err != nil {
		return err
	}
	if typ == topology.ClientProtocolHysteria2 {
		return validateRawSingboxMasquerade(m, tag)
	}
	return nil
}

var singboxMasqueradeObjectKeys = []string{
	"type", "directory", "url", "rewrite_host", "status_code", "headers", "content",
}

func validateRawSingboxMasquerade(m map[string]any, tag string) error {
	rawMasq, exists, err := topology.LookupCaseInsensitiveField(m, "masquerade")
	if err != nil {
		return fmt.Errorf("%w: inbound.masquerade: %w", core.ErrInvalidRawConfig, err)
	}
	if !exists || rawMasq == nil {
		return nil
	}
	if masqMap, ok := rawMasq.(map[string]any); ok {
		for _, key := range singboxMasqueradeObjectKeys {
			if _, _, dupErr := topology.LookupCaseInsensitiveField(masqMap, key); dupErr != nil {
				return fmt.Errorf("%w: inbound.masquerade: %w", core.ErrInvalidRawConfig, dupErr)
			}
		}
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
		Tag:        tag,
		Protocol:   topology.ClientProtocolHysteria2,
		Masquerade: &masq,
	}
	if err := validateSingboxMasquerade(&inb); err != nil {
		return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
	}
	return nil
}

func validateRawSingboxTLSPaths(rawTLS any, prefix string) error {
	if rawTLS == nil {
		return nil
	}
	tlsMap, ok := rawTLS.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %s must be a JSON object", core.ErrInvalidRawConfig, prefix)
	}
	for _, field := range []string{"certificate_path", "key_path", "client_certificate_path", "client_key_path"} {
		val, _, err := lookupRawString(tlsMap, field, prefix+"."+field)
		if err != nil {
			return err
		}
		if strings.TrimSpace(val) != "" {
			if err := topology.ValidateLocalFilePath(val, prefix+"."+field); err != nil {
				return fmt.Errorf("%w: %w", core.ErrInvalidRawConfig, err)
			}
		}
	}
	acmeVal, _, err := topology.LookupCaseInsensitiveField(tlsMap, "acme")
	if err != nil {
		return fmt.Errorf("%w: %s.acme: %w", core.ErrInvalidRawConfig, prefix, err)
	}
	return validateRawSingboxTLSACME(acmeVal, prefix+".acme")
}

func validateRawSingboxTLSACME(rawACME any, prefix string) error {
	if rawACME == nil {
		return nil
	}
	acmeMap, ok := rawACME.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %s must be a JSON object", core.ErrInvalidRawConfig, prefix)
	}
	dataDir, _, err := lookupRawString(acmeMap, "data_directory", prefix+".data_directory")
	if err != nil {
		return err
	}
	if strings.TrimSpace(dataDir) != "" {
		return core.ValidateCoreLogFilePath(dataDir, prefix+".data_directory", core.ErrInvalidRawConfig)
	}
	return nil
}

func validateRawSingboxOutbounds(obj map[string]any) error {
	obsList, hasObs, err := lookupRawSlice(obj, "outbounds", "outbounds", false)
	if err != nil || !hasObs {
		return err
	}
	for _, item := range obsList {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: outbound must be a JSON object", core.ErrInvalidRawConfig)
		}
		tag, _, err := lookupRawString(m, "tag", "outbound.tag")
		if err != nil {
			return err
		}
		if err := validateRawSingboxTransport(m, "outbound", tag); err != nil {
			return err
		}
		tlsVal, _, err := topology.LookupCaseInsensitiveField(m, "tls")
		if err != nil {
			return fmt.Errorf("%w: outbound.tls: %w", core.ErrInvalidRawConfig, err)
		}
		if err := validateRawSingboxTLSPaths(tlsVal, "outbound.tls"); err != nil {
			return err
		}
	}
	return nil
}

func validateRawSingboxEndpoints(obj map[string]any) error {
	epList, hasEP, err := lookupRawSlice(obj, "endpoints", "endpoints", true)
	if err != nil || !hasEP {
		return err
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
	rawType, _, err := lookupRawString(m, "type", "endpoint.type")
	if err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(rawType)) == "" {
		return fmt.Errorf("%w: endpoint missing type", core.ErrInvalidRawConfig)
	}
	tag, _, err := lookupRawString(m, "tag", "endpoint.tag")
	if err != nil {
		return err
	}
	if err := validateRawSingboxTransport(m, "endpoint", tag); err != nil {
		return err
	}
	tlsVal, _, err := topology.LookupCaseInsensitiveField(m, "tls")
	if err != nil {
		return fmt.Errorf("%w: endpoint.tls: %w", core.ErrInvalidRawConfig, err)
	}
	if err := validateRawSingboxTLSPaths(tlsVal, "endpoint.tls"); err != nil {
		return err
	}
	return validateRawSingboxEndpointStateDir(m)
}

func validateRawSingboxEndpointStateDir(m map[string]any) error {
	stateDir, _, err := lookupRawString(m, "state_directory", "endpoint.state_directory")
	if err != nil {
		return err
	}
	if strings.TrimSpace(stateDir) == "" {
		return nil
	}
	return core.ValidateCoreLogFilePath(stateDir, "endpoint.state_directory", core.ErrInvalidRawConfig)
}

func validateSingboxRoute(obj map[string]any, sentinel error) error {
	routeMap, err := lookupMapWithSentinel(obj, "route", "route", sentinel)
	if err != nil || routeMap == nil {
		return err
	}
	for _, legacyKey := range []string{"geoip", "geosite"} {
		if _, exists, dupErr := topology.LookupCaseInsensitiveField(routeMap, legacyKey); dupErr != nil {
			return fmt.Errorf("%w: route.%s: %w", sentinel, legacyKey, dupErr)
		} else if exists {
			return fmt.Errorf("%w: legacy route.%s is unsupported on sing-box 1.12+; use route.rule_set", sentinel, legacyKey)
		}
	}
	rsList, hasRS, err := lookupSliceWithSentinel(routeMap, "rule_set", "route.rule_set", true, sentinel)
	if err != nil || !hasRS {
		return err
	}
	for _, item := range rsList {
		if err := validateSingboxRuleSet(item, sentinel); err != nil {
			return err
		}
	}
	return nil
}

func validateSingboxRuleSet(item any, sentinel error) error {
	m, ok := item.(map[string]any)
	if !ok || m == nil {
		return fmt.Errorf("%w: route.rule_set entries must be JSON objects", sentinel)
	}
	rawType, _, err := lookupStringWithSentinel(m, "type", "route.rule_set.type", sentinel)
	if err != nil {
		return err
	}
	typ := strings.ToLower(strings.TrimSpace(rawType))
	switch typ {
	case "local":
		rawPath, exists, err := lookupStringWithSentinel(m, "path", "route.rule_set.path", sentinel)
		if err != nil {
			return err
		}
		if !exists || strings.TrimSpace(rawPath) == "" {
			return fmt.Errorf("%w: local route.rule_set requires a non-empty path", sentinel)
		}
		return core.ValidateCoreLogFilePath(rawPath, "route.rule_set.path", sentinel)
	case "remote":
		rawURL, exists, err := lookupStringWithSentinel(m, "url", "route.rule_set.url", sentinel)
		if err != nil {
			return err
		}
		if !exists || strings.TrimSpace(rawURL) == "" {
			return fmt.Errorf("%w: remote route.rule_set requires a non-empty url", sentinel)
		}
		// ResolveIPs is intentionally nil so static config validation stays offline-safe and
		// deterministic; runtime DNS rebinding remains a residual risk when sing-box fetches the URL.
		if _, err := upstream.ValidateProbeURL(rawURL, upstream.ValidateOptions{}); err != nil {
			return fmt.Errorf("%w: invalid route.rule_set.url: %w", sentinel, err)
		}
		return nil
	case "inline":
		return nil
	default:
		return fmt.Errorf("%w: unsupported route.rule_set type %q", sentinel, typ)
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
	if err := validateReferencedSingboxRuleSets(doc, plan.ReferencedRuleSets); err != nil {
		return core.RenderedConfig{}, err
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
	if err := validateSingboxRoute(tmplObj, core.ErrInvalidTemplate); err != nil {
		return nil, err
	}
	merged := core.CloneJSONMap(tmplObj)
	for _, key := range []string{"log", "dns", "endpoints", "inbounds", "outbounds", "route"} {
		deleteKeyCaseInsensitive(merged, key)
		if val, ok := managed[key]; ok {
			merged[key] = val
		}
	}
	if err := preserveSingboxTemplateRuleSets(tmplObj, merged); err != nil {
		return nil, err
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

func deleteKeyCaseInsensitive(m map[string]any, canonical string) {
	for existingKey := range m {
		if strings.EqualFold(existingKey, canonical) {
			delete(m, existingKey)
		}
	}
}

func preserveSingboxTemplateRuleSets(tmplObj, merged map[string]any) error {
	tmplRoute, err := lookupMapWithSentinel(tmplObj, "route", "route", core.ErrInvalidTemplate)
	if err != nil || tmplRoute == nil {
		return err
	}
	rsVal, hasRS, rsErr := topology.LookupCaseInsensitiveField(tmplRoute, "rule_set")
	if rsErr != nil {
		return fmt.Errorf("%w: route.rule_set: %w", core.ErrInvalidTemplate, rsErr)
	}
	if hasRS && rsVal != nil {
		if mergedRoute := core.MapVal(merged["route"]); mergedRoute != nil {
			mergedRoute["rule_set"] = rsVal
		}
	}
	return nil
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
	_ core.TopologyNodeParserProvider      = (*Driver)(nil)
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
