package xray

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

func validateXrayCoreTransitInbounds(cfg *core.XrayCoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		cfg.TransitInbounds = nil
		return nil
	}
	if len(cfg.TransitInbounds) > topology.MaxTransitInboundsPerNode {
		return fmt.Errorf("core: transit_inbounds may define at most %d entries (got %d)", topology.MaxTransitInboundsPerNode, len(cfg.TransitInbounds))
	}

	seenTags := make(map[string]struct{}, len(cfg.TransitInbounds))
	seenPorts := make(map[int]string, len(cfg.TransitInbounds))
	for i := range cfg.TransitInbounds {
		tin := &cfg.TransitInbounds[i]
		if err := normalizeAndValidateSingleXrayTransitInbound(cfg, tin, i); err != nil {
			return err
		}
		if _, dup := seenTags[tin.Tag]; dup {
			return fmt.Errorf("core: duplicate transit_inbounds tag %q", tin.Tag)
		}
		seenTags[tin.Tag] = struct{}{}
		if prevTag, dup := seenPorts[tin.Port]; dup {
			return fmt.Errorf("core: transit_inbounds %q and %q share port %d", prevTag, tin.Tag, tin.Port)
		}
		seenPorts[tin.Port] = tin.Tag
	}
	return validateXrayTransitInboundPortConflicts(cfg, seenPorts)
}

func normalizeAndValidateSingleXrayTransitInbound(parent *core.XrayCoreConfig, tin *core.XrayTransitInboundConfig, idx int) error {
	if err := validateXrayTransitIdentityAndPort(tin, idx); err != nil {
		return err
	}
	secMode, err := normalizeXrayTransitModeAndCompat(tin)
	if err != nil {
		return err
	}
	if err := validateSingleXrayTransitSecurity(parent, tin, secMode); err != nil {
		return err
	}
	return validateSingleXrayTransitTransport(tin)
}

func validateXrayTransitIdentityAndPort(tin *core.XrayTransitInboundConfig, idx int) error {
	tag, err := topology.ValidateTransitInboundTag(tin.Tag)
	if err != nil {
		return fmt.Errorf("core: transit_inbounds[%d]: %w", idx, err)
	}
	tin.Tag = tag
	tin.Label = strings.TrimSpace(tin.Label)
	if len([]rune(tin.Label)) > 64 {
		return fmt.Errorf("core: transit_inbound %q label must be at most 64 characters", tag)
	}
	for _, r := range tin.Label {
		if !unicode.IsPrint(r) {
			return fmt.Errorf("core: transit_inbound %q label contains non-printable characters", tag)
		}
	}
	if tin.Port < 1 || tin.Port > 65535 {
		return fmt.Errorf("core: transit_inbound %q has invalid port %d", tag, tin.Port)
	}
	if tin.Port == topology.DefaultAPIPort {
		return fmt.Errorf("core: transit_inbound %q port %d collides with api_port (%d)", tag, tin.Port, topology.DefaultAPIPort)
	}
	return nil
}

func normalizeXrayTransitModeAndCompat(tin *core.XrayTransitInboundConfig) (string, error) {
	tr, err := topology.NormalizeCoreTransitTransport(tin.Transport)
	if err != nil {
		return "", fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	tin.Transport = tr
	secMode, err := topology.NormalizeSecurityMode(tin.SecurityMode)
	if err != nil {
		return "", fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	if tin.SecurityMode != "" {
		tin.SecurityMode = secMode
	}
	if secMode == topology.SecurityModeNone && tr == topology.TransitTransportVision {
		return "", fmt.Errorf("core: transit_inbound %q: transport %q is incompatible with security_mode %q", tin.Tag, topology.TransitTransportVision, topology.SecurityModeNone)
	}
	return secMode, nil
}

func validateSingleXrayTransitSecurity(parent *core.XrayCoreConfig, tin *core.XrayTransitInboundConfig, secMode string) error {
	if err := validateSingleXrayTransitReality(parent, tin, secMode); err != nil {
		return err
	}
	if err := validateSingleXrayTransitTLS(parent, tin, secMode); err != nil {
		return err
	}
	if tin.NoneListenAddr != "" && secMode != topology.SecurityModeNone {
		return fmt.Errorf("core: transit_inbound %q: none_listen_addr is only allowed with security_mode %q", tin.Tag, topology.SecurityModeNone)
	}
	if tin.NoneListenAddr != "" || secMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(tin.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.NoneListenAddr = listen
	}
	if tin.CDNHost != "" {
		addr, _, err := topology.ValidatePublicEndpointAddress(tin.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.CDNHost = addr
	}
	if err := topology.ValidateExplicitPort(tin.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	return nil
}

func validateSingleXrayTransitReality(parent *core.XrayCoreConfig, tin *core.XrayTransitInboundConfig, secMode string) error {
	if tin.RealityMode != "" && tin.RealityMode != topology.RealityModeSelfSteal && tin.RealityMode != topology.RealityModeExternal {
		return fmt.Errorf("core: transit_inbound %q: invalid reality_mode %q", tin.Tag, tin.RealityMode)
	}
	if tin.RealitySNI != "" {
		if err := topology.ValidateSNI(tin.RealitySNI); err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.RealitySNI = strings.ToLower(strings.TrimSpace(tin.RealitySNI))
	}
	if tin.RealityDest != "" {
		if err := topology.ValidateExternalDest(tin.RealityDest, nil); err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.RealityDest = strings.TrimSpace(tin.RealityDest)
	}
	if secMode == topology.SecurityModeReality {
		effMode := core.FirstNonEmpty(tin.RealityMode, parent.RealityMode, topology.RealityModeSelfSteal)
		if effMode == topology.RealityModeExternal {
			effDest := core.FirstNonEmpty(tin.RealityDest, parent.RealityDest)
			if err := topology.ValidateExternalDest(effDest, nil); err != nil {
				return fmt.Errorf("core: transit_inbound %q (reality_mode=external): %w", tin.Tag, err)
			}
		}
	}
	if tin.CoverTLSPort < 0 || tin.CoverTLSPort > 65535 {
		return fmt.Errorf("core: transit_inbound %q: invalid cover_tls_port %d", tin.Tag, tin.CoverTLSPort)
	}
	tmp := core.XrayClientInboundConfig{
		Tag:               tin.Tag,
		ShortIDs:          tin.ShortIDs,
		ClientFingerprint: tin.ClientFingerprint,
		SpiderX:           tin.SpiderX,
	}
	if err := validateSingleXrayInboundRealityClientOpts(&tmp, "transit_inbound"); err != nil {
		return err
	}
	tin.ClientFingerprint = tmp.ClientFingerprint
	tin.SpiderX = tmp.SpiderX
	return nil
}

func validateSingleXrayTransitTLS(parent *core.XrayCoreConfig, tin *core.XrayTransitInboundConfig, secMode string) error {
	tmp := core.XrayClientInboundConfig{
		Tag:              tin.Tag,
		TLSCertSource:    tin.TLSCertSource,
		TLSACMEChallenge: tin.TLSACMEChallenge,
		TLSCertFile:      tin.TLSCertFile,
		TLSKeyFile:       tin.TLSKeyFile,
		TLSSNI:           tin.TLSSNI,
		TLSALPN:          tin.TLSALPN,
	}
	if err := normalizeSingleXrayInboundTLSFields(&tmp, "transit_inbound"); err != nil {
		return err
	}
	tin.TLSCertSource = tmp.TLSCertSource
	tin.TLSACMEChallenge = tmp.TLSACMEChallenge
	tin.TLSCertFile = tmp.TLSCertFile
	tin.TLSKeyFile = tmp.TLSKeyFile
	tin.TLSSNI = tmp.TLSSNI
	tin.TLSALPN = tmp.TLSALPN
	if secMode != topology.SecurityModeTLS {
		return nil
	}
	effSrc := topology.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, parent.TransitTLSCertSource)
	if effSrc != topology.TLSCertSourceCustom {
		return nil
	}
	effCert := tin.TLSCertFile
	effKey := tin.TLSKeyFile
	if parent.TransitTLSCertSource != topology.TLSCertSourceManagedACME {
		effCert = core.FirstNonEmpty(effCert, parent.TransitTLSCertFile)
		effKey = core.FirstNonEmpty(effKey, parent.TransitTLSKeyFile)
	}
	if err := topology.ValidateLocalFilePath(effCert, "tls_cert_file"); err != nil {
		return fmt.Errorf("core: transit_inbound %q (security_mode=tls): %w", tin.Tag, err)
	}
	if err := topology.ValidateLocalFilePath(effKey, "tls_key_file"); err != nil {
		return fmt.Errorf("core: transit_inbound %q (security_mode=tls): %w", tin.Tag, err)
	}
	return nil
}

func validateSingleXrayTransitTransport(tin *core.XrayTransitInboundConfig) error {
	tmp := core.XrayClientInboundConfig{
		Tag:             tin.Tag,
		Transport:       tin.Transport,
		XHTTPPath:       tin.XHTTPPath,
		XHTTPMode:       tin.XHTTPMode,
		XHTTPHost:       tin.XHTTPHost,
		XMux:            tin.XMux,
		WSPath:          tin.WSPath,
		WSHost:          tin.WSHost,
		GRPCServiceName: tin.GRPCServiceName,
		HTTPUpgradePath: tin.HTTPUpgradePath,
		HTTPUpgradeHost: tin.HTTPUpgradeHost,
	}
	if err := validateSingleXrayInboundTransport(&tmp, "transit_inbound"); err != nil {
		return err
	}
	tin.XHTTPMode = tmp.XHTTPMode
	tin.XHTTPHost = tmp.XHTTPHost
	tin.WSHost = tmp.WSHost
	tin.GRPCServiceName = tmp.GRPCServiceName
	tin.HTTPUpgradeHost = tmp.HTTPUpgradeHost
	return nil
}

func validateXrayTransitInboundPortConflictsPostMerge(cfg *core.XrayCoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		return nil
	}
	seenPorts := make(map[int]string, len(cfg.TransitInbounds))
	for _, tin := range cfg.TransitInbounds {
		seenPorts[tin.Port] = tin.Tag
	}
	return validateXrayTransitInboundPortConflicts(cfg, seenPorts)
}

func validateXrayTransitInboundPortConflicts(cfg *core.XrayCoreConfig, transitPorts map[int]string) error {
	primaryListenPort, transitPort, primaryCoverPort, _ := effectivePrimaryPorts(cfg)
	primaryEnabled := cfg.EffectivePrimaryInboundEnabled()
	allClientPorts := make(map[int]string, len(cfg.ClientInbounds)+1)
	if primaryEnabled {
		allClientPorts[primaryListenPort] = "primary client"
	}
	for _, ci := range cfg.ClientInbounds {
		allClientPorts[ci.Port] = fmt.Sprintf("client_inbound %q", ci.Tag)
	}
	primaryRealityMode := core.FirstNonEmpty(cfg.RealityMode, topology.RealityModeSelfSteal)
	coverPorts := collectXrayActiveCoverPorts(cfg, primaryCoverPort, primaryRealityMode, primaryEnabled)
	allTransitPorts := make(map[int]string, len(transitPorts)+1)
	allTransitPorts[transitPort] = "primary transit"
	for port, tag := range transitPorts {
		if port == transitPort {
			return fmt.Errorf("core: transit_inbound %q port %d collides with primary transit_port (%d)", tag, port, transitPort)
		}
		if owner, hit := allClientPorts[port]; hit {
			return fmt.Errorf("core: transit_inbound %q port %d collides with %s (%d)", tag, port, owner, port)
		}
		if owner, hit := coverPorts[port]; hit {
			return fmt.Errorf("core: transit_inbound %q port %d collides with %s (%d)", tag, port, owner, port)
		}
		allTransitPorts[port] = fmt.Sprintf("transit_inbound %q", tag)
	}
	for _, tin := range cfg.TransitInbounds {
		if err := validateNamedTransitCoverPort(tin, primaryCoverPort, primaryRealityMode, allClientPorts, allTransitPorts); err != nil {
			return err
		}
	}
	return nil
}

func collectXrayActiveCoverPorts(cfg *core.XrayCoreConfig, primaryCoverPort int, primaryRealityMode string, primaryEnabled bool) map[int]string {
	out := make(map[int]string)
	primaryClientReality := primaryEnabled && core.FirstNonEmpty(cfg.SecurityMode, topology.SecurityModeReality) == topology.SecurityModeReality
	primaryTransitReality := core.FirstNonEmpty(cfg.TransitSecurityMode, topology.SecurityModeReality) == topology.SecurityModeReality
	if primaryCoverPort > 0 && primaryRealityMode == topology.RealityModeSelfSteal && (primaryClientReality || primaryTransitReality) {
		out[primaryCoverPort] = "cover_tls_port"
	}
	for _, ci := range cfg.ClientInbounds {
		if core.FirstNonEmpty(ci.SecurityMode, topology.SecurityModeReality) != topology.SecurityModeReality {
			continue
		}
		if core.FirstNonEmpty(ci.RealityMode, primaryRealityMode) != topology.RealityModeSelfSteal {
			continue
		}
		cPort := ci.CoverTLSPort
		if cPort == 0 {
			cPort = primaryCoverPort
		}
		if cPort > 0 {
			if _, exists := out[cPort]; !exists {
				out[cPort] = fmt.Sprintf("client_inbound %q cover_tls_port", ci.Tag)
			}
		}
	}
	return out
}

func validateNamedTransitCoverPort(
	tin core.XrayTransitInboundConfig,
	primaryCoverPort int,
	primaryRealityMode string,
	allClientPorts, allTransitPorts map[int]string,
) error {
	if core.FirstNonEmpty(tin.SecurityMode, topology.SecurityModeReality) != topology.SecurityModeReality {
		return nil
	}
	if core.FirstNonEmpty(tin.RealityMode, primaryRealityMode) != topology.RealityModeSelfSteal {
		return nil
	}
	cPort := tin.CoverTLSPort
	if cPort == 0 {
		cPort = primaryCoverPort
	}
	if cPort == 0 {
		return nil
	}
	if cPort == topology.DefaultAPIPort {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) must not equal api_port (%d)", tin.Tag, cPort, topology.DefaultAPIPort)
	}
	if owner, hit := allClientPorts[cPort]; hit {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) collides with %s (%d)", tin.Tag, cPort, owner, cPort)
	}
	if owner, hit := allTransitPorts[cPort]; hit {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) collides with %s (%d)", tin.Tag, cPort, owner, cPort)
	}
	return nil
}

// TransitInbounds implements TransitInboundProvider for Driver, returning the primary
// transit inbound (tag="") followed by every configured entry in core_config.transit_inbounds.
func (d *Driver) TransitInbounds(nc core.NodeContext) ([]core.TransitInboundDescriptor, error) {
	n := nc.NormalizedNode()
	cfg, err := CoreConfigFromNode(n)
	if err != nil {
		return nil, err
	}
	out := make([]core.TransitInboundDescriptor, 0, 1+len(cfg.TransitInbounds))
	out = append(out, buildPrimaryXrayTransitInboundDescriptor(&cfg, n))
	for _, tin := range cfg.TransitInbounds {
		out = append(out, buildNamedXrayTransitInboundDescriptor(&cfg, n, tin))
	}
	return out, nil
}

func buildPrimaryXrayTransitInboundDescriptor(cfg *core.XrayCoreConfig, n topology.NodeConfig) core.TransitInboundDescriptor {
	_, transitPort, _, _ := effectivePrimaryPorts(cfg)
	sec := core.FirstNonEmpty(cfg.TransitSecurityMode, topology.SecurityModeReality)
	pubPort := transitPort
	if cfg.TransitCDNPort > 0 {
		pubPort = cfg.TransitCDNPort
	} else if sec == topology.SecurityModeNone {
		pubPort = topology.DefaultPublicPort
	}
	scope := core.ListenScopePublic
	if sec == topology.SecurityModeNone {
		scope = core.ListenScopeLoopback
	}
	return core.TransitInboundDescriptor{
		Tag:              "",
		IsDefault:        true,
		Enabled:          true,
		Protocol:         "vless",
		Network:          core.InboundNetworkTCP,
		Transport:        core.FirstNonEmpty(cfg.TransitTransport, topology.TransitTransportXHTTP),
		SecurityMode:     sec,
		ListenPort:       transitPort,
		ListenScope:      scope,
		PublishedPort:    pubPort,
		SNI:              effectiveXrayInboundSNI(sec, cfg.RealitySNI, cfg.TransitSNI, n.PublicDomain, cfg.TransitCDNHost),
		ALPN:             append([]string(nil), cfg.TransitALPN...),
		TLSCertSource:    effectivePrimaryTLSCertSource(sec, cfg.TransitTLSCertSource),
		TLSACMEChallenge: effectivePrimaryTLSChallenge(sec, cfg.TransitTLSCertSource, cfg.TransitTLSACMEChallenge),
		CDNHost:          cfg.TransitCDNHost,
		CDNPort:          cfg.TransitCDNPort,
		WireTagPrefix:    "transit",
	}
}

func buildNamedXrayTransitInboundDescriptor(cfg *core.XrayCoreConfig, n topology.NodeConfig, tin core.XrayTransitInboundConfig) core.TransitInboundDescriptor {
	sec := core.FirstNonEmpty(tin.SecurityMode, topology.SecurityModeReality)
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
	effRealitySNI := core.FirstNonEmpty(tin.RealitySNI, cfg.RealitySNI)
	var certSrc, challenge string
	if sec == topology.SecurityModeTLS {
		certSrc = topology.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, cfg.TransitTLSCertSource)
		if certSrc == topology.TLSCertSourceManagedACME {
			challenge = core.FirstNonEmpty(tin.TLSACMEChallenge, cfg.TransitTLSACMEChallenge, topology.TLSACMEChallengeDNS01)
		}
	}
	return core.TransitInboundDescriptor{
		Tag:              tin.Tag,
		Label:            tin.Label,
		IsDefault:        false,
		Enabled:          tin.EffectiveEnabled(),
		Protocol:         "vless",
		Network:          core.InboundNetworkTCP,
		Transport:        tin.Transport,
		SecurityMode:     sec,
		ListenPort:       tin.Port,
		ListenScope:      scope,
		PublishedPort:    pubPort,
		SNI:              effectiveXrayInboundSNI(sec, effRealitySNI, tin.TLSSNI, n.PublicDomain, tin.CDNHost),
		ALPN:             append([]string(nil), tin.TLSALPN...),
		TLSCertSource:    certSrc,
		TLSACMEChallenge: challenge,
		CDNHost:          tin.CDNHost,
		CDNPort:          tin.CDNPort,
		WireTagPrefix:    topology.NamedTransitInboundWireTagPrefix(tin.Tag),
	}
}
