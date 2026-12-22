package xray

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

type netPortKey struct {
	network string
	port    int
}

func validateXrayCoreClientInbounds(cfg *core.XrayCoreConfig) error {
	if len(cfg.ClientInbounds) == 0 {
		cfg.ClientInbounds = nil
		return nil
	}
	if len(cfg.ClientInbounds) > topology.MaxClientInboundsPerNode {
		return fmt.Errorf("core: client_inbounds may define at most %d entries (got %d)", topology.MaxClientInboundsPerNode, len(cfg.ClientInbounds))
	}

	seenTags := make(map[string]struct{}, len(cfg.ClientInbounds))
	seenNetPorts := make(map[netPortKey]string, len(cfg.ClientInbounds))
	for i := range cfg.ClientInbounds {
		inb := &cfg.ClientInbounds[i]
		if err := normalizeAndValidateSingleXrayInbound(cfg, inb, i); err != nil {
			return err
		}
		if _, dup := seenTags[inb.Tag]; dup {
			return fmt.Errorf("core: duplicate client_inbounds tag %q", inb.Tag)
		}
		seenTags[inb.Tag] = struct{}{}

		pk := netPortKey{network: core.InboundNetworkTCP, port: inb.Port}
		if prevTag, dup := seenNetPorts[pk]; dup {
			return fmt.Errorf("core: client_inbounds %q and %q share %s port %d", prevTag, inb.Tag, pk.network, pk.port)
		}
		seenNetPorts[pk] = inb.Tag
	}
	return validateXrayInboundPortConflicts(cfg)
}

func normalizeAndValidateSingleXrayInbound(parent *core.XrayCoreConfig, inb *core.XrayClientInboundConfig, idx int) error {
	if err := validateXrayInboundIdentityAndPort(inb, idx); err != nil {
		return err
	}
	secMode, err := normalizeXrayInboundModeAndCompat(inb)
	if err != nil {
		return err
	}
	if err := validateSingleXrayInboundSecurity(parent, inb, secMode); err != nil {
		return err
	}
	return validateSingleXrayInboundTransport(inb, "client_inbound")
}

func validateXrayInboundIdentityAndPort(inb *core.XrayClientInboundConfig, idx int) error {
	tag, err := topology.ValidateClientInboundTag(inb.Tag)
	if err != nil {
		return fmt.Errorf("core: client_inbounds[%d]: %w", idx, err)
	}
	inb.Tag = tag
	inb.Label = strings.TrimSpace(inb.Label)
	if len([]rune(inb.Label)) > 64 {
		return fmt.Errorf("core: client_inbound %q label must be at most 64 characters", tag)
	}
	for _, r := range inb.Label {
		if !unicode.IsPrint(r) {
			return fmt.Errorf("core: client_inbound %q label contains non-printable characters", tag)
		}
	}
	if inb.Port < 1 || inb.Port > 65535 {
		return fmt.Errorf("core: client_inbound %q has invalid port %d", tag, inb.Port)
	}
	if inb.Port == topology.DefaultAPIPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with api_port (%d)", tag, inb.Port, topology.DefaultAPIPort)
	}
	return nil
}

func normalizeXrayInboundModeAndCompat(inb *core.XrayClientInboundConfig) (string, error) {
	tr, err := topology.NormalizeCoreClientTransport(inb.Transport)
	if err != nil {
		return "", fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	inb.Transport = tr
	secMode, err := topology.NormalizeSecurityMode(inb.SecurityMode)
	if err != nil {
		return "", fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	if inb.SecurityMode != "" {
		inb.SecurityMode = secMode
	}
	if secMode == topology.SecurityModeNone && tr == topology.ClientTransportVision {
		return "", fmt.Errorf("core: client_inbound %q: transport %q is incompatible with security_mode %q", inb.Tag, topology.ClientTransportVision, topology.SecurityModeNone)
	}
	if secMode == topology.SecurityModeNone && inb.EffectiveBehindSNIMux() {
		return "", fmt.Errorf("core: client_inbound %q: behind_sni_mux is incompatible with security_mode %q", inb.Tag, topology.SecurityModeNone)
	}
	if inb.EffectiveBehindSNIMux() && inb.Port == topology.DefaultPublicPort {
		return "", fmt.Errorf("core: client_inbound %q: behind_sni_mux inbound cannot listen on port %d", inb.Tag, topology.DefaultPublicPort)
	}
	return secMode, nil
}

func validateSingleXrayInboundSecurity(parent *core.XrayCoreConfig, inb *core.XrayClientInboundConfig, secMode string) error {
	if err := validateSingleXrayInboundReality(parent, inb, secMode); err != nil {
		return err
	}
	if err := validateSingleXrayInboundTLS(parent, inb, secMode); err != nil {
		return err
	}
	if inb.NoneListenAddr != "" && secMode != topology.SecurityModeNone {
		return fmt.Errorf("core: client_inbound %q: none_listen_addr is only allowed with security_mode %q", inb.Tag, topology.SecurityModeNone)
	}
	if inb.NoneListenAddr != "" || secMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(inb.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.NoneListenAddr = listen
	}
	if inb.CDNHost != "" {
		addr, _, err := topology.ValidatePublicEndpointAddress(inb.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.CDNHost = addr
	}
	if err := topology.ValidateExplicitPort(inb.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	return nil
}

func validateSingleXrayInboundReality(parent *core.XrayCoreConfig, inb *core.XrayClientInboundConfig, secMode string) error {
	if inb.RealityMode != "" && inb.RealityMode != topology.RealityModeSelfSteal && inb.RealityMode != topology.RealityModeExternal {
		return fmt.Errorf("core: client_inbound %q: invalid reality_mode %q", inb.Tag, inb.RealityMode)
	}
	if inb.RealitySNI != "" {
		if err := topology.ValidateSNI(inb.RealitySNI); err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.RealitySNI = strings.ToLower(strings.TrimSpace(inb.RealitySNI))
	}
	if inb.RealityDest != "" {
		if err := topology.ValidateExternalDest(inb.RealityDest, nil); err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.RealityDest = strings.TrimSpace(inb.RealityDest)
	}
	if secMode == topology.SecurityModeReality {
		effMode := core.FirstNonEmpty(inb.RealityMode, parent.RealityMode, topology.RealityModeSelfSteal)
		if effMode == topology.RealityModeExternal {
			effDest := core.FirstNonEmpty(inb.RealityDest, parent.RealityDest)
			if err := topology.ValidateExternalDest(effDest, nil); err != nil {
				return fmt.Errorf("core: client_inbound %q (reality_mode=external): %w", inb.Tag, err)
			}
		}
	}
	if inb.CoverTLSPort < 0 || inb.CoverTLSPort > 65535 {
		return fmt.Errorf("core: client_inbound %q: invalid cover_tls_port %d", inb.Tag, inb.CoverTLSPort)
	}
	return validateSingleXrayInboundRealityClientOpts(inb, "client_inbound")
}

func validateSingleXrayInboundRealityClientOpts(inb *core.XrayClientInboundConfig, kind string) error {
	if inb.ShortIDs != nil {
		if len(inb.ShortIDs) == 0 {
			return fmt.Errorf("core: %s %q: short_ids must not be empty when specified", kind, inb.Tag)
		}
		for _, sid := range inb.ShortIDs {
			if err := topology.ValidateShortID(sid); err != nil {
				return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
			}
		}
	}
	if inb.ClientFingerprint != "" {
		fp, err := topology.NormalizeFingerprint(inb.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.ClientFingerprint = fp
	}
	if inb.SpiderX != "" {
		spx, err := topology.NormalizeSpiderX(inb.SpiderX)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.SpiderX = spx
	}
	return nil
}

func validateSingleXrayInboundTLS(parent *core.XrayCoreConfig, inb *core.XrayClientInboundConfig, secMode string) error {
	if err := normalizeSingleXrayInboundTLSFields(inb, "client_inbound"); err != nil {
		return err
	}
	if secMode != topology.SecurityModeTLS {
		return nil
	}
	effSrc := topology.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, parent.TLSCertSource)
	if effSrc != topology.TLSCertSourceCustom {
		return nil
	}
	return validateSingleXrayInboundCustomPaths(parent, inb)
}

func normalizeSingleXrayInboundTLSFields(inb *core.XrayClientInboundConfig, kind string) error {
	if err := normalizeSingleXrayInboundTLSSource(inb, kind); err != nil {
		return err
	}
	if inb.TLSSNI != "" {
		if err := topology.ValidateTLSSNI(inb.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSSNI = strings.ToLower(strings.TrimSpace(inb.TLSSNI))
	}
	if len(inb.TLSALPN) > 0 {
		alpn, err := topology.NormalizeTLSALPN(inb.TLSALPN)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSALPN = alpn
	}
	return normalizeSingleXrayInboundCertPathSyntax(inb, kind)
}

func normalizeSingleXrayInboundTLSSource(inb *core.XrayClientInboundConfig, kind string) error {
	if inb.TLSCertSource != "" {
		certSrc, err := topology.NormalizeTLSCertSource(inb.TLSCertSource)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSCertSource = certSrc
	}
	if inb.TLSACMEChallenge != "" {
		ch, err := topology.NormalizeTLSACMEChallenge(inb.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSACMEChallenge = ch
	}
	return nil
}

func normalizeSingleXrayInboundCertPathSyntax(inb *core.XrayClientInboundConfig, kind string) error {
	if inb.TLSCertFile != "" {
		if err := topology.ValidateLocalFilePath(inb.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSCertFile = strings.TrimSpace(inb.TLSCertFile)
	}
	if inb.TLSKeyFile != "" {
		if err := topology.ValidateLocalFilePath(inb.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSKeyFile = strings.TrimSpace(inb.TLSKeyFile)
	}
	return nil
}

func validateSingleXrayInboundCustomPaths(parent *core.XrayCoreConfig, inb *core.XrayClientInboundConfig) error {
	effCert := inb.TLSCertFile
	effKey := inb.TLSKeyFile
	if parent.TLSCertSource != topology.TLSCertSourceManagedACME {
		effCert = core.FirstNonEmpty(effCert, parent.TLSCertFile)
		effKey = core.FirstNonEmpty(effKey, parent.TLSKeyFile)
	}
	if err := topology.ValidateLocalFilePath(effCert, "tls_cert_file"); err != nil {
		return fmt.Errorf("core: client_inbound %q (security_mode=tls): %w", inb.Tag, err)
	}
	if err := topology.ValidateLocalFilePath(effKey, "tls_key_file"); err != nil {
		return fmt.Errorf("core: client_inbound %q (security_mode=tls): %w", inb.Tag, err)
	}
	return nil
}

func validateSingleXrayInboundTransport(inb *core.XrayClientInboundConfig, kind string) error {
	if err := validateSingleXrayInboundXHTTP(inb, kind); err != nil {
		return err
	}
	if inb.WSPath != "" {
		if err := topology.ValidateXHTTPPath(inb.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.WSHost != "" {
		if err := topology.ValidateHTTPHostHeader(inb.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.WSHost = strings.ToLower(inb.WSHost)
	}
	inb.GRPCServiceName = strings.TrimSpace(inb.GRPCServiceName)
	if inb.HTTPUpgradePath != "" {
		if err := topology.ValidateXHTTPPath(inb.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.HTTPUpgradeHost != "" {
		if err := topology.ValidateHTTPHostHeader(inb.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.HTTPUpgradeHost = strings.ToLower(inb.HTTPUpgradeHost)
	}
	return nil
}

func validateSingleXrayInboundXHTTP(inb *core.XrayClientInboundConfig, kind string) error {
	if inb.XHTTPPath != "" {
		if err := topology.ValidateXHTTPPath(inb.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XHTTPMode != "" {
		mode, err := topology.NormalizeXHTTPMode(inb.XHTTPMode)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.XHTTPMode = mode
	}
	if inb.XHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(inb.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.XHTTPHost = strings.ToLower(inb.XHTTPHost)
	}
	if inb.XPaddingBytes != "" {
		if err := topology.ValidateXPaddingBytes(inb.XPaddingBytes); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XMux != nil {
		if _, err := topology.NormalizeXHTTPXMux(fromCoreXMux(inb.XMux)); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XHTTPDownload != nil && inb.XHTTPDownload.Enabled {
		if inb.Transport != topology.ClientTransportXHTTP {
			return fmt.Errorf("core: %s %q: xhttp_download requires transport %q", kind, inb.Tag, topology.ClientTransportXHTTP)
		}
		tmp := &core.XrayCoreConfig{ClientTransport: inb.Transport, XHTTPDownload: inb.XHTTPDownload}
		if err := validateXrayCoreXHTTPDownload(tmp); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	return nil
}

func effectivePrimaryPorts(cfg *core.XrayCoreConfig) (primaryListenPort, transitPort, coverPort int, primaryUsesMux bool) {
	transitPort = cfg.TransitPort
	if transitPort == 0 {
		transitPort = topology.DefaultTransitPort
	}
	coverPort = cfg.CoverTLSPort
	if coverPort == 0 {
		coverPort = 9443
	}
	directPort := cfg.DirectPort
	if directPort == 0 {
		directPort = topology.DefaultDirectPort
	}
	primaryUsesMux = cfg.ExitSNIMux != nil && *cfg.ExitSNIMux
	secMode := core.FirstNonEmpty(cfg.SecurityMode, topology.SecurityModeReality)
	if primaryUsesMux || secMode == topology.SecurityModeNone {
		primaryListenPort = directPort
	} else {
		primaryListenPort = topology.DefaultPublicPort
	}
	return primaryListenPort, transitPort, coverPort, primaryUsesMux
}

func validateXrayInboundPortConflicts(cfg *core.XrayCoreConfig) error {
	primaryListenPort, transitPort, primaryCoverPort, primaryUsesMux := effectivePrimaryPorts(cfg)
	primarySec := core.FirstNonEmpty(cfg.SecurityMode, topology.SecurityModeReality)
	primaryRealityMode := core.FirstNonEmpty(cfg.RealityMode, topology.RealityModeSelfSteal)

	allClientPorts, err := collectAndCheckClientInboundPorts(cfg, primaryListenPort, transitPort, primaryCoverPort, primaryUsesMux, primarySec, primaryRealityMode)
	if err != nil {
		return err
	}
	for _, inb := range cfg.ClientInbounds {
		if err := validateNamedInboundCoverPort(inb, cfg.CoverTLSPort, primaryRealityMode, transitPort, allClientPorts); err != nil {
			return err
		}
	}
	return nil
}

func collectAndCheckClientInboundPorts(
	cfg *core.XrayCoreConfig,
	primaryListenPort, transitPort, primaryCoverPort int,
	primaryUsesMux bool,
	primarySec, primaryRealityMode string,
) (map[int]string, error) {
	primaryEnabled := cfg.EffectivePrimaryInboundEnabled()
	allClientPorts := make(map[int]string, len(cfg.ClientInbounds)+1)
	if primaryEnabled {
		allClientPorts[primaryListenPort] = "primary"
	}
	checkPrimaryCover := primarySec == topology.SecurityModeReality && primaryRealityMode == topology.RealityModeSelfSteal && cfg.CoverTLSPort > 0
	for _, inb := range cfg.ClientInbounds {
		if inb.Port == transitPort {
			return nil, fmt.Errorf("core: client_inbound %q port %d collides with transit_port (%d)", inb.Tag, inb.Port, transitPort)
		}
		if primaryEnabled {
			if err := checkNamedInboundAgainstPrimary(inb, primaryListenPort, primaryCoverPort, primaryUsesMux, checkPrimaryCover); err != nil {
				return nil, err
			}
		}
		allClientPorts[inb.Port] = inb.Tag
	}
	return allClientPorts, nil
}

func checkNamedInboundAgainstPrimary(
	inb core.XrayClientInboundConfig,
	primaryListenPort, primaryCoverPort int,
	primaryUsesMux, checkPrimaryCover bool,
) error {
	if inb.Port == primaryListenPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with primary inbound listen port (%d)", inb.Tag, inb.Port, primaryListenPort)
	}
	if primaryUsesMux && inb.Port == topology.DefaultPublicPort && !inb.EffectiveBehindSNIMux() && core.FirstNonEmpty(inb.SecurityMode, topology.SecurityModeReality) != topology.SecurityModeNone {
		return fmt.Errorf("core: client_inbound %q cannot bind public port %d when node exit_sni_mux is enabled", inb.Tag, topology.DefaultPublicPort)
	}
	if checkPrimaryCover && inb.Port == primaryCoverPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with primary cover_tls_port (%d)", inb.Tag, inb.Port, primaryCoverPort)
	}
	return nil
}

func validateNamedInboundCoverPort(
	inb core.XrayClientInboundConfig,
	primaryCoverPort int,
	primaryRealityMode string,
	transitPort int,
	allClientPorts map[int]string,
) error {
	if core.FirstNonEmpty(inb.SecurityMode, topology.SecurityModeReality) != topology.SecurityModeReality {
		return nil
	}
	if core.FirstNonEmpty(inb.RealityMode, primaryRealityMode) != topology.RealityModeSelfSteal {
		return nil
	}
	cPort := inb.CoverTLSPort
	if cPort == 0 {
		cPort = primaryCoverPort
	}
	if cPort == 0 {
		return nil
	}
	if cPort == topology.DefaultAPIPort {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) must not equal api_port (%d)", inb.Tag, cPort, topology.DefaultAPIPort)
	}
	if cPort == transitPort {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) must not equal transit_port (%d)", inb.Tag, cPort, transitPort)
	}
	if owner, hit := allClientPorts[cPort]; hit {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) collides with %s inbound port (%d)", inb.Tag, cPort, owner, cPort)
	}
	return nil
}

// ClientInbounds implements ClientInboundProvider for Driver, returning the primary
// inbound (tag="") when enabled followed by every configured entry in core_config.client_inbounds.
func (d *Driver) ClientInbounds(nc core.NodeContext) ([]core.ClientInboundDescriptor, error) {
	n := nc.NormalizedNode()
	cfg, err := CoreConfigFromNode(n)
	if err != nil {
		return nil, err
	}
	out := make([]core.ClientInboundDescriptor, 0, 1+len(cfg.ClientInbounds))
	if cfg.EffectivePrimaryInboundEnabled() {
		out = append(out, buildPrimaryXrayInboundDescriptor(&cfg, n))
	}
	for _, inb := range cfg.ClientInbounds {
		out = append(out, buildNamedXrayInboundDescriptor(&cfg, n, inb))
	}
	return out, nil
}

func buildPrimaryXrayInboundDescriptor(cfg *core.XrayCoreConfig, n topology.NodeConfig) core.ClientInboundDescriptor {
	primaryListenPort, _, _, primaryMux := effectivePrimaryPorts(cfg)
	primarySec := core.FirstNonEmpty(cfg.SecurityMode, topology.SecurityModeReality)
	primaryPubPort := topology.DefaultPublicPort
	if cfg.CDNPort > 0 {
		primaryPubPort = cfg.CDNPort
	}
	primaryScope := core.ListenScopePublic
	if primaryMux || primarySec == topology.SecurityModeNone {
		primaryScope = core.ListenScopeLoopback
	}
	var primaryAcceptProxy *bool
	if cfg.Sockopt != nil && cfg.Sockopt.AcceptProxyProtocol != nil {
		v := *cfg.Sockopt.AcceptProxyProtocol
		primaryAcceptProxy = &v
	}
	return core.ClientInboundDescriptor{
		Tag:                   "",
		IsDefault:             true,
		Enabled:               true,
		Protocol:              "vless",
		Network:               core.InboundNetworkTCP,
		Transport:             core.FirstNonEmpty(cfg.ClientTransport, topology.ClientTransportXHTTP),
		SecurityMode:          primarySec,
		ListenPort:            primaryListenPort,
		ListenScope:           primaryScope,
		PublishedPort:         primaryPubPort,
		SNI:                   effectiveXrayInboundSNI(primarySec, cfg.RealitySNI, cfg.TLSSNI, n.PublicDomain, cfg.CDNHost),
		ALPN:                  append([]string(nil), cfg.TLSALPN...),
		TLSCertSource:         effectivePrimaryTLSCertSource(primarySec, cfg.TLSCertSource),
		TLSACMEChallenge:      effectivePrimaryTLSChallenge(primarySec, cfg.TLSCertSource, cfg.TLSACMEChallenge),
		CDNHost:               cfg.CDNHost,
		CDNPort:               cfg.CDNPort,
		BehindSNIMux:          primaryMux,
		AcceptProxyProtocol:   primaryAcceptProxy,
		SupportsL4Passthrough: primarySec != topology.SecurityModeNone,
		SNIRoutable:           primarySec != topology.SecurityModeNone,
		WireTagPrefix:         "client",
	}
}

func buildNamedXrayInboundDescriptor(cfg *core.XrayCoreConfig, n topology.NodeConfig, inb core.XrayClientInboundConfig) core.ClientInboundDescriptor {
	sec := core.FirstNonEmpty(inb.SecurityMode, topology.SecurityModeReality)
	behindMux := inb.EffectiveBehindSNIMux()
	scope := core.ListenScopePublic
	if behindMux || sec == topology.SecurityModeNone {
		scope = core.ListenScopeLoopback
	}
	pubPort := inb.Port
	if inb.CDNPort > 0 {
		pubPort = inb.CDNPort
	} else if sec == topology.SecurityModeNone || behindMux {
		pubPort = topology.DefaultPublicPort
	}
	effRealitySNI := core.FirstNonEmpty(inb.RealitySNI, cfg.RealitySNI)
	var acceptProxy *bool
	if inb.AcceptProxyProtocol != nil {
		v := *inb.AcceptProxyProtocol
		acceptProxy = &v
	}
	l4OK := sec != topology.SecurityModeNone && !behindMux
	return core.ClientInboundDescriptor{
		Tag:                   inb.Tag,
		Label:                 inb.Label,
		IsDefault:             false,
		Enabled:               inb.EffectiveEnabled(),
		Protocol:              "vless",
		Network:               core.InboundNetworkTCP,
		Transport:             inb.Transport,
		SecurityMode:          sec,
		ListenPort:            inb.Port,
		ListenScope:           scope,
		PublishedPort:         pubPort,
		SNI:                   effectiveXrayInboundSNI(sec, effRealitySNI, inb.TLSSNI, n.PublicDomain, inb.CDNHost),
		ALPN:                  append([]string(nil), inb.TLSALPN...),
		TLSCertSource:         effectiveNamedTLSCertSource(sec, cfg, inb),
		TLSACMEChallenge:      effectiveNamedTLSChallenge(sec, cfg, inb),
		CDNHost:               inb.CDNHost,
		CDNPort:               inb.CDNPort,
		BehindSNIMux:          behindMux,
		AcceptProxyProtocol:   acceptProxy,
		SupportsL4Passthrough: l4OK,
		SNIRoutable:           l4OK,
		WireTagPrefix:         topology.NamedInboundWireTagPrefix(inb.Tag),
	}
}

func effectivePrimaryTLSCertSource(secMode, certSource string) string {
	if secMode != topology.SecurityModeTLS {
		return ""
	}
	norm, err := topology.NormalizeTLSCertSource(certSource)
	if err != nil {
		return topology.TLSCertSourceCustom
	}
	return norm
}

func effectivePrimaryTLSChallenge(secMode, certSource, challenge string) string {
	if effectivePrimaryTLSCertSource(secMode, certSource) != topology.TLSCertSourceManagedACME {
		return ""
	}
	return core.FirstNonEmpty(challenge, topology.TLSACMEChallengeDNS01)
}

func effectiveNamedTLSCertSource(secMode string, parent *core.XrayCoreConfig, inb core.XrayClientInboundConfig) string {
	if secMode != topology.SecurityModeTLS {
		return ""
	}
	return topology.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, parent.TLSCertSource)
}

func effectiveNamedTLSChallenge(secMode string, parent *core.XrayCoreConfig, inb core.XrayClientInboundConfig) string {
	if effectiveNamedTLSCertSource(secMode, parent, inb) != topology.TLSCertSourceManagedACME {
		return ""
	}
	return core.FirstNonEmpty(inb.TLSACMEChallenge, parent.TLSACMEChallenge, topology.TLSACMEChallengeDNS01)
}

func effectiveXrayInboundSNI(secMode, realitySNI, tlsSNI, publicDomain, cdnHost string) string {
	if secMode == topology.SecurityModeTLS || secMode == topology.SecurityModeNone {
		cdnDomain := ""
		if cdnHost != "" && !topology.IsPublicEndpointIP(cdnHost) {
			cdnDomain = cdnHost
		}
		return core.FirstNonEmpty(strings.TrimSpace(tlsSNI), strings.ToLower(strings.TrimSpace(publicDomain)), cdnDomain)
	}
	return strings.TrimSpace(realitySNI)
}

// validateMergedTemplateInboundBinds rejects duplicate or overlapping (listen, port) binds
// after merging managed Xray inbounds with operator template inbounds.
func validateMergedTemplateInboundBinds(merged map[string]any) error {
	rawInbs, ok := merged["inbounds"].([]any)
	if !ok {
		return nil
	}
	type bindEntry struct {
		tag    string
		listen string
		addr   netip.Addr
		hasIP  bool
	}
	byPort := make(map[int][]bindEntry, len(rawInbs))
	for _, item := range rawInbs {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			continue
		}
		tag, _ := m["tag"].(string)
		port, ok := parseMergedInboundPort(m["port"])
		if !ok || port <= 0 {
			continue
		}
		normListen := strings.TrimSpace(stringVal(m["listen"]))
		if normListen == "" {
			normListen = "0.0.0.0"
		}
		var addr netip.Addr
		hasIP := false
		if parsed, err := netip.ParseAddr(normListen); err == nil {
			addr = parsed.Unmap()
			normListen = addr.String()
			hasIP = true
		}
		cur := bindEntry{tag: tag, listen: normListen, addr: addr, hasIP: hasIP}
		for _, prev := range byPort[port] {
			if mergedBindsOverlap(prev.listen, prev.addr, prev.hasIP, cur.listen, cur.addr, cur.hasIP) {
				return fmt.Errorf("%w: merged inbounds %q (%s) and %q (%s) collide on port %d", core.ErrInvalidTemplate, prev.tag, prev.listen, cur.tag, cur.listen, port)
			}
		}
		byPort[port] = append(byPort[port], cur)
	}
	return nil
}

func parseMergedInboundPort(v any) (int, bool) {
	switch p := v.(type) {
	case float64:
		return int(p), true
	case int:
		return p, true
	case json.Number:
		n, err := p.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

func stringVal(v any) string {
	s, _ := v.(string)
	return s
}

func mergedBindsOverlap(listenA string, addrA netip.Addr, hasA bool, listenB string, addrB netip.Addr, hasB bool) bool {
	if listenA == listenB {
		return true
	}
	if !hasA || !hasB {
		return false
	}
	// Wildcard 0.0.0.0 overlaps any IPv4 bind; :: overlaps any IPv6 (and dual-stack) bind.
	if addrA.Is4() && addrB.Is4() && (addrA.IsUnspecified() || addrB.IsUnspecified()) {
		return true
	}
	if addrA.Is6() && addrB.Is6() && (addrA.IsUnspecified() || addrB.IsUnspecified()) {
		return true
	}
	return false
}
