package core

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/xray"
)

// XrayTransitInboundConfig defines an additional named transit listener on an Xray node.
type XrayTransitInboundConfig struct {
	Tag               string          `json:"tag"`
	Label             string          `json:"label,omitempty"`
	Enabled           *bool           `json:"enabled,omitempty"`
	Port              int             `json:"port"`
	Transport         string          `json:"transport"`
	SecurityMode      string          `json:"security_mode,omitempty"`
	RealityMode       string          `json:"reality_mode,omitempty"`
	RealitySNI        string          `json:"reality_sni,omitempty"`
	RealityDest       string          `json:"reality_dest,omitempty"`
	CoverTLSPort      int             `json:"cover_tls_port,omitempty"`
	ShortIDs          []string        `json:"short_ids,omitempty"`
	ClientFingerprint string          `json:"client_fingerprint,omitempty"`
	SpiderX           string          `json:"spider_x,omitempty"`
	TLSCertSource     string          `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge  string          `json:"tls_acme_challenge,omitempty"`
	TLSCertFile       string          `json:"tls_cert_file,omitempty"`
	TLSKeyFile        string          `json:"tls_key_file,omitempty"`
	TLSSNI            string          `json:"tls_sni,omitempty"`
	TLSALPN           []string        `json:"tls_alpn,omitempty"`
	NoneListenAddr    string          `json:"none_listen_addr,omitempty"`
	CDNHost           string          `json:"cdn_host,omitempty"`
	CDNPort           int             `json:"cdn_port,omitempty"`
	XHTTPPath         string          `json:"xhttp_path,omitempty"`
	XHTTPMode         string          `json:"xhttp_mode,omitempty"`
	XHTTPHost         string          `json:"xhttp_host,omitempty"`
	XMux              *XrayXMuxConfig `json:"xmux,omitempty"`
	WSPath            string          `json:"ws_path,omitempty"`
	WSHost            string          `json:"ws_host,omitempty"`
	GRPCServiceName   string          `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath   string          `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost   string          `json:"httpupgrade_host,omitempty"`
}

// EffectiveEnabled reports whether the transit inbound is enabled (nil defaults to true).
func (c XrayTransitInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

var _ TransitInboundProvider = (*XrayDriver)(nil)

func validateXrayCoreTransitInbounds(cfg *XrayCoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		cfg.TransitInbounds = nil
		return nil
	}
	if len(cfg.TransitInbounds) > xray.MaxTransitInboundsPerNode {
		return fmt.Errorf("core: transit_inbounds may define at most %d entries (got %d)", xray.MaxTransitInboundsPerNode, len(cfg.TransitInbounds))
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

func normalizeAndValidateSingleXrayTransitInbound(parent *XrayCoreConfig, tin *XrayTransitInboundConfig, idx int) error {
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

func validateXrayTransitIdentityAndPort(tin *XrayTransitInboundConfig, idx int) error {
	tag, err := xray.ValidateTransitInboundTag(tin.Tag)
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
	if tin.Port == xray.DefaultAPIPort {
		return fmt.Errorf("core: transit_inbound %q port %d collides with api_port (%d)", tag, tin.Port, xray.DefaultAPIPort)
	}
	return nil
}

func normalizeXrayTransitModeAndCompat(tin *XrayTransitInboundConfig) (string, error) {
	tr, err := xray.NormalizeCoreTransitTransport(tin.Transport)
	if err != nil {
		return "", fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	tin.Transport = tr
	secMode, err := xray.NormalizeSecurityMode(tin.SecurityMode)
	if err != nil {
		return "", fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	if tin.SecurityMode != "" {
		tin.SecurityMode = secMode
	}
	if secMode == xray.SecurityModeNone && tr == xray.TransitTransportVision {
		return "", fmt.Errorf("core: transit_inbound %q: transport %q is incompatible with security_mode %q", tin.Tag, xray.TransitTransportVision, xray.SecurityModeNone)
	}
	return secMode, nil
}

func validateSingleXrayTransitSecurity(parent *XrayCoreConfig, tin *XrayTransitInboundConfig, secMode string) error {
	if err := validateSingleXrayTransitReality(parent, tin, secMode); err != nil {
		return err
	}
	if err := validateSingleXrayTransitTLS(parent, tin, secMode); err != nil {
		return err
	}
	if tin.NoneListenAddr != "" && secMode != xray.SecurityModeNone {
		return fmt.Errorf("core: transit_inbound %q: none_listen_addr is only allowed with security_mode %q", tin.Tag, xray.SecurityModeNone)
	}
	if tin.NoneListenAddr != "" || secMode == xray.SecurityModeNone {
		listen, err := xray.NormalizeNoneListenAddr(tin.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.NoneListenAddr = listen
	}
	if tin.CDNHost != "" {
		addr, _, err := xray.ValidatePublicEndpointAddress(tin.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.CDNHost = addr
	}
	if err := xray.ValidateExplicitPort(tin.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
	}
	return nil
}

func validateSingleXrayTransitReality(parent *XrayCoreConfig, tin *XrayTransitInboundConfig, secMode string) error {
	if tin.RealityMode != "" && tin.RealityMode != xray.RealityModeSelfSteal && tin.RealityMode != xray.RealityModeExternal {
		return fmt.Errorf("core: transit_inbound %q: invalid reality_mode %q", tin.Tag, tin.RealityMode)
	}
	if tin.RealitySNI != "" {
		if err := xray.ValidateSNI(tin.RealitySNI); err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.RealitySNI = strings.ToLower(strings.TrimSpace(tin.RealitySNI))
	}
	if tin.RealityDest != "" {
		if err := xray.ValidateExternalDest(tin.RealityDest, nil); err != nil {
			return fmt.Errorf("core: transit_inbound %q: %w", tin.Tag, err)
		}
		tin.RealityDest = strings.TrimSpace(tin.RealityDest)
	}
	if secMode == xray.SecurityModeReality {
		effMode := firstNonEmpty(tin.RealityMode, parent.RealityMode, xray.RealityModeSelfSteal)
		if effMode == xray.RealityModeExternal {
			effDest := firstNonEmpty(tin.RealityDest, parent.RealityDest)
			if err := xray.ValidateExternalDest(effDest, nil); err != nil {
				return fmt.Errorf("core: transit_inbound %q (reality_mode=external): %w", tin.Tag, err)
			}
		}
	}
	if tin.CoverTLSPort < 0 || tin.CoverTLSPort > 65535 {
		return fmt.Errorf("core: transit_inbound %q: invalid cover_tls_port %d", tin.Tag, tin.CoverTLSPort)
	}
	tmp := XrayClientInboundConfig{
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

func validateSingleXrayTransitTLS(parent *XrayCoreConfig, tin *XrayTransitInboundConfig, secMode string) error {
	tmp := XrayClientInboundConfig{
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
	if secMode != xray.SecurityModeTLS {
		return nil
	}
	effSrc := xray.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, parent.TransitTLSCertSource)
	if effSrc != xray.TLSCertSourceCustom {
		return nil
	}
	effCert := tin.TLSCertFile
	effKey := tin.TLSKeyFile
	if parent.TransitTLSCertSource != xray.TLSCertSourceManagedACME {
		effCert = firstNonEmpty(effCert, parent.TransitTLSCertFile)
		effKey = firstNonEmpty(effKey, parent.TransitTLSKeyFile)
	}
	if err := xray.ValidateLocalFilePath(effCert, "tls_cert_file"); err != nil {
		return fmt.Errorf("core: transit_inbound %q (security_mode=tls): %w", tin.Tag, err)
	}
	if err := xray.ValidateLocalFilePath(effKey, "tls_key_file"); err != nil {
		return fmt.Errorf("core: transit_inbound %q (security_mode=tls): %w", tin.Tag, err)
	}
	return nil
}

func validateSingleXrayTransitTransport(tin *XrayTransitInboundConfig) error {
	tmp := XrayClientInboundConfig{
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

func validateXrayTransitInboundPortConflictsPostMerge(cfg *XrayCoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		return nil
	}
	seenPorts := make(map[int]string, len(cfg.TransitInbounds))
	for _, tin := range cfg.TransitInbounds {
		seenPorts[tin.Port] = tin.Tag
	}
	return validateXrayTransitInboundPortConflicts(cfg, seenPorts)
}

func validateXrayTransitInboundPortConflicts(cfg *XrayCoreConfig, transitPorts map[int]string) error {
	primaryListenPort, transitPort, primaryCoverPort, _ := effectivePrimaryPorts(cfg)
	primaryEnabled := cfg.EffectivePrimaryInboundEnabled()
	allClientPorts := make(map[int]string, len(cfg.ClientInbounds)+1)
	if primaryEnabled {
		allClientPorts[primaryListenPort] = "primary client"
	}
	for _, ci := range cfg.ClientInbounds {
		allClientPorts[ci.Port] = fmt.Sprintf("client_inbound %q", ci.Tag)
	}
	primaryRealityMode := firstNonEmpty(cfg.RealityMode, xray.RealityModeSelfSteal)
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

func collectXrayActiveCoverPorts(cfg *XrayCoreConfig, primaryCoverPort int, primaryRealityMode string, primaryEnabled bool) map[int]string {
	out := make(map[int]string)
	primaryClientReality := primaryEnabled && firstNonEmpty(cfg.SecurityMode, xray.SecurityModeReality) == xray.SecurityModeReality
	primaryTransitReality := firstNonEmpty(cfg.TransitSecurityMode, xray.SecurityModeReality) == xray.SecurityModeReality
	if primaryCoverPort > 0 && primaryRealityMode == xray.RealityModeSelfSteal && (primaryClientReality || primaryTransitReality) {
		out[primaryCoverPort] = "cover_tls_port"
	}
	for _, ci := range cfg.ClientInbounds {
		if firstNonEmpty(ci.SecurityMode, xray.SecurityModeReality) != xray.SecurityModeReality {
			continue
		}
		if firstNonEmpty(ci.RealityMode, primaryRealityMode) != xray.RealityModeSelfSteal {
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
	tin XrayTransitInboundConfig,
	primaryCoverPort int,
	primaryRealityMode string,
	allClientPorts, allTransitPorts map[int]string,
) error {
	if firstNonEmpty(tin.SecurityMode, xray.SecurityModeReality) != xray.SecurityModeReality {
		return nil
	}
	if firstNonEmpty(tin.RealityMode, primaryRealityMode) != xray.RealityModeSelfSteal {
		return nil
	}
	cPort := tin.CoverTLSPort
	if cPort == 0 {
		cPort = primaryCoverPort
	}
	if cPort == 0 {
		return nil
	}
	if cPort == xray.DefaultAPIPort {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) must not equal api_port (%d)", tin.Tag, cPort, xray.DefaultAPIPort)
	}
	if owner, hit := allClientPorts[cPort]; hit {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) collides with %s (%d)", tin.Tag, cPort, owner, cPort)
	}
	if owner, hit := allTransitPorts[cPort]; hit {
		return fmt.Errorf("core: transit_inbound %q cover_tls_port (%d) collides with %s (%d)", tin.Tag, cPort, owner, cPort)
	}
	return nil
}

// TransitInbounds implements TransitInboundProvider for XrayDriver, returning the primary
// transit inbound (tag="") followed by every configured entry in core_config.transit_inbounds.
func (d *XrayDriver) TransitInbounds(nc NodeContext) ([]TransitInboundDescriptor, error) {
	n := nc.NormalizedNode()
	cfg, err := XrayCoreConfigFromNode(n)
	if err != nil {
		return nil, err
	}
	out := make([]TransitInboundDescriptor, 0, 1+len(cfg.TransitInbounds))
	out = append(out, buildPrimaryXrayTransitInboundDescriptor(&cfg, n))
	for _, tin := range cfg.TransitInbounds {
		out = append(out, buildNamedXrayTransitInboundDescriptor(&cfg, n, tin))
	}
	return out, nil
}

func buildPrimaryXrayTransitInboundDescriptor(cfg *XrayCoreConfig, n xray.NodeConfig) TransitInboundDescriptor {
	_, transitPort, _, _ := effectivePrimaryPorts(cfg)
	sec := firstNonEmpty(cfg.TransitSecurityMode, xray.SecurityModeReality)
	pubPort := transitPort
	if cfg.TransitCDNPort > 0 {
		pubPort = cfg.TransitCDNPort
	} else if sec == xray.SecurityModeNone {
		pubPort = xray.DefaultPublicPort
	}
	scope := ListenScopePublic
	if sec == xray.SecurityModeNone {
		scope = ListenScopeLoopback
	}
	return TransitInboundDescriptor{
		Tag:              "",
		IsDefault:        true,
		Enabled:          true,
		Protocol:         "vless",
		Network:          InboundNetworkTCP,
		Transport:        firstNonEmpty(cfg.TransitTransport, xray.TransitTransportXHTTP),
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

func buildNamedXrayTransitInboundDescriptor(cfg *XrayCoreConfig, n xray.NodeConfig, tin XrayTransitInboundConfig) TransitInboundDescriptor {
	sec := firstNonEmpty(tin.SecurityMode, xray.SecurityModeReality)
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
	effRealitySNI := firstNonEmpty(tin.RealitySNI, cfg.RealitySNI)
	var certSrc, challenge string
	if sec == xray.SecurityModeTLS {
		certSrc = xray.EffectiveInboundTLSCertSource(tin.TLSCertSource, tin.TLSCertFile, tin.TLSKeyFile, cfg.TransitTLSCertSource)
		if certSrc == xray.TLSCertSourceManagedACME {
			challenge = firstNonEmpty(tin.TLSACMEChallenge, cfg.TransitTLSACMEChallenge, xray.TLSACMEChallengeDNS01)
		}
	}
	return TransitInboundDescriptor{
		Tag:              tin.Tag,
		Label:            tin.Label,
		IsDefault:        false,
		Enabled:          tin.EffectiveEnabled(),
		Protocol:         "vless",
		Network:          InboundNetworkTCP,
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
		WireTagPrefix:    xray.NamedTransitInboundWireTagPrefix(tin.Tag),
	}
}
