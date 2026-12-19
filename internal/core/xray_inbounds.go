package core

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/xray"
)

// XrayClientInboundConfig defines an additional named client listener on an Xray node.
type XrayClientInboundConfig struct {
	Tag                 string                   `json:"tag"`
	Label               string                   `json:"label,omitempty"`
	Enabled             *bool                    `json:"enabled,omitempty"`
	Port                int                      `json:"port"`
	Transport           string                   `json:"transport"`
	SecurityMode        string                   `json:"security_mode,omitempty"`
	BehindSNIMux        *bool                    `json:"behind_sni_mux,omitempty"`
	RealityMode         string                   `json:"reality_mode,omitempty"`
	RealitySNI          string                   `json:"reality_sni,omitempty"`
	RealityDest         string                   `json:"reality_dest,omitempty"`
	CoverTLSPort        int                      `json:"cover_tls_port,omitempty"`
	ShortIDs            []string                 `json:"short_ids,omitempty"`
	ClientFingerprint   string                   `json:"client_fingerprint,omitempty"`
	SpiderX             string                   `json:"spider_x,omitempty"`
	TLSCertSource       string                   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge    string                   `json:"tls_acme_challenge,omitempty"`
	TLSCertFile         string                   `json:"tls_cert_file,omitempty"`
	TLSKeyFile          string                   `json:"tls_key_file,omitempty"`
	TLSSNI              string                   `json:"tls_sni,omitempty"`
	TLSALPN             []string                 `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI *bool                    `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr      string                   `json:"none_listen_addr,omitempty"`
	CDNHost             string                   `json:"cdn_host,omitempty"`
	CDNPort             int                      `json:"cdn_port,omitempty"`
	XHTTPPath           string                   `json:"xhttp_path,omitempty"`
	XHTTPMode           string                   `json:"xhttp_mode,omitempty"`
	XHTTPHost           string                   `json:"xhttp_host,omitempty"`
	XPaddingBytes       string                   `json:"x_padding_bytes,omitempty"`
	XMux                *XrayXMuxConfig          `json:"xmux,omitempty"`
	XHTTPDownload       *XrayXHTTPDownloadConfig `json:"xhttp_download,omitempty"`
	WSPath              string                   `json:"ws_path,omitempty"`
	WSHost              string                   `json:"ws_host,omitempty"`
	GRPCServiceName     string                   `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath     string                   `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost     string                   `json:"httpupgrade_host,omitempty"`
	AcceptProxyProtocol *bool                    `json:"accept_proxy_protocol,omitempty"`
}

// EffectiveEnabled reports whether the inbound is enabled (nil defaults to true).
func (c XrayClientInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// EffectiveBehindSNIMux reports whether behind_sni_mux is enabled (nil defaults to false).
func (c XrayClientInboundConfig) EffectiveBehindSNIMux() bool {
	return c.BehindSNIMux != nil && *c.BehindSNIMux
}

type netPortKey struct {
	network string
	port    int
}

func validateXrayCoreClientInbounds(cfg *XrayCoreConfig) error {
	if len(cfg.ClientInbounds) == 0 {
		cfg.ClientInbounds = nil
		return nil
	}
	if len(cfg.ClientInbounds) > xray.MaxClientInboundsPerNode {
		return fmt.Errorf("core: client_inbounds may define at most %d entries (got %d)", xray.MaxClientInboundsPerNode, len(cfg.ClientInbounds))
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

		pk := netPortKey{network: InboundNetworkTCP, port: inb.Port}
		if prevTag, dup := seenNetPorts[pk]; dup {
			return fmt.Errorf("core: client_inbounds %q and %q share %s port %d", prevTag, inb.Tag, pk.network, pk.port)
		}
		seenNetPorts[pk] = inb.Tag
	}
	return validateXrayInboundPortConflicts(cfg)
}

func normalizeAndValidateSingleXrayInbound(parent *XrayCoreConfig, inb *XrayClientInboundConfig, idx int) error {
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

func validateXrayInboundIdentityAndPort(inb *XrayClientInboundConfig, idx int) error {
	tag, err := xray.ValidateClientInboundTag(inb.Tag)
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
	if inb.Port == xray.DefaultAPIPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with api_port (%d)", tag, inb.Port, xray.DefaultAPIPort)
	}
	return nil
}

func normalizeXrayInboundModeAndCompat(inb *XrayClientInboundConfig) (string, error) {
	tr, err := xray.NormalizeCoreClientTransport(inb.Transport)
	if err != nil {
		return "", fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	inb.Transport = tr
	secMode, err := xray.NormalizeSecurityMode(inb.SecurityMode)
	if err != nil {
		return "", fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	if inb.SecurityMode != "" {
		inb.SecurityMode = secMode
	}
	if secMode == xray.SecurityModeNone && tr == xray.ClientTransportVision {
		return "", fmt.Errorf("core: client_inbound %q: transport %q is incompatible with security_mode %q", inb.Tag, xray.ClientTransportVision, xray.SecurityModeNone)
	}
	if secMode == xray.SecurityModeNone && inb.EffectiveBehindSNIMux() {
		return "", fmt.Errorf("core: client_inbound %q: behind_sni_mux is incompatible with security_mode %q", inb.Tag, xray.SecurityModeNone)
	}
	if inb.EffectiveBehindSNIMux() && inb.Port == xray.DefaultPublicPort {
		return "", fmt.Errorf("core: client_inbound %q: behind_sni_mux inbound cannot listen on port %d", inb.Tag, xray.DefaultPublicPort)
	}
	return secMode, nil
}

func validateSingleXrayInboundSecurity(parent *XrayCoreConfig, inb *XrayClientInboundConfig, secMode string) error {
	if err := validateSingleXrayInboundReality(parent, inb, secMode); err != nil {
		return err
	}
	if err := validateSingleXrayInboundTLS(parent, inb, secMode); err != nil {
		return err
	}
	if inb.NoneListenAddr != "" && secMode != xray.SecurityModeNone {
		return fmt.Errorf("core: client_inbound %q: none_listen_addr is only allowed with security_mode %q", inb.Tag, xray.SecurityModeNone)
	}
	if inb.NoneListenAddr != "" || secMode == xray.SecurityModeNone {
		listen, err := xray.NormalizeNoneListenAddr(inb.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.NoneListenAddr = listen
	}
	if inb.CDNHost != "" {
		addr, _, err := xray.ValidatePublicEndpointAddress(inb.CDNHost, "cdn_host")
		if err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.CDNHost = addr
	}
	if err := xray.ValidateExplicitPort(inb.CDNPort, "cdn_port"); err != nil {
		return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
	}
	return nil
}

func validateSingleXrayInboundReality(parent *XrayCoreConfig, inb *XrayClientInboundConfig, secMode string) error {
	if inb.RealityMode != "" && inb.RealityMode != xray.RealityModeSelfSteal && inb.RealityMode != xray.RealityModeExternal {
		return fmt.Errorf("core: client_inbound %q: invalid reality_mode %q", inb.Tag, inb.RealityMode)
	}
	if inb.RealitySNI != "" {
		if err := xray.ValidateSNI(inb.RealitySNI); err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.RealitySNI = strings.ToLower(strings.TrimSpace(inb.RealitySNI))
	}
	if inb.RealityDest != "" {
		if err := xray.ValidateExternalDest(inb.RealityDest, nil); err != nil {
			return fmt.Errorf("core: client_inbound %q: %w", inb.Tag, err)
		}
		inb.RealityDest = strings.TrimSpace(inb.RealityDest)
	}
	if secMode == xray.SecurityModeReality {
		effMode := firstNonEmpty(inb.RealityMode, parent.RealityMode, xray.RealityModeSelfSteal)
		if effMode == xray.RealityModeExternal {
			effDest := firstNonEmpty(inb.RealityDest, parent.RealityDest)
			if err := xray.ValidateExternalDest(effDest, nil); err != nil {
				return fmt.Errorf("core: client_inbound %q (reality_mode=external): %w", inb.Tag, err)
			}
		}
	}
	if inb.CoverTLSPort < 0 || inb.CoverTLSPort > 65535 {
		return fmt.Errorf("core: client_inbound %q: invalid cover_tls_port %d", inb.Tag, inb.CoverTLSPort)
	}
	return validateSingleXrayInboundRealityClientOpts(inb, "client_inbound")
}

func validateSingleXrayInboundRealityClientOpts(inb *XrayClientInboundConfig, kind string) error {
	if inb.ShortIDs != nil {
		if len(inb.ShortIDs) == 0 {
			return fmt.Errorf("core: %s %q: short_ids must not be empty when specified", kind, inb.Tag)
		}
		for _, sid := range inb.ShortIDs {
			if err := xray.ValidateShortID(sid); err != nil {
				return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
			}
		}
	}
	if inb.ClientFingerprint != "" {
		fp, err := xray.NormalizeFingerprint(inb.ClientFingerprint)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.ClientFingerprint = fp
	}
	if inb.SpiderX != "" {
		spx, err := xray.NormalizeSpiderX(inb.SpiderX)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.SpiderX = spx
	}
	return nil
}

func validateSingleXrayInboundTLS(parent *XrayCoreConfig, inb *XrayClientInboundConfig, secMode string) error {
	if err := normalizeSingleXrayInboundTLSFields(inb, "client_inbound"); err != nil {
		return err
	}
	if secMode != xray.SecurityModeTLS {
		return nil
	}
	effSrc := xray.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, parent.TLSCertSource)
	if effSrc != xray.TLSCertSourceCustom {
		return nil
	}
	return validateSingleXrayInboundCustomPaths(parent, inb)
}

func normalizeSingleXrayInboundTLSFields(inb *XrayClientInboundConfig, kind string) error {
	if err := normalizeSingleXrayInboundTLSSource(inb, kind); err != nil {
		return err
	}
	if inb.TLSSNI != "" {
		if err := xray.ValidateTLSSNI(inb.TLSSNI, "tls_sni"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSSNI = strings.ToLower(strings.TrimSpace(inb.TLSSNI))
	}
	if len(inb.TLSALPN) > 0 {
		alpn, err := xray.NormalizeTLSALPN(inb.TLSALPN)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSALPN = alpn
	}
	return normalizeSingleXrayInboundCertPathSyntax(inb, kind)
}

func normalizeSingleXrayInboundTLSSource(inb *XrayClientInboundConfig, kind string) error {
	if inb.TLSCertSource != "" {
		certSrc, err := xray.NormalizeTLSCertSource(inb.TLSCertSource)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSCertSource = certSrc
	}
	if inb.TLSACMEChallenge != "" {
		ch, err := xray.NormalizeTLSACMEChallenge(inb.TLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSACMEChallenge = ch
	}
	return nil
}

func normalizeSingleXrayInboundCertPathSyntax(inb *XrayClientInboundConfig, kind string) error {
	if inb.TLSCertFile != "" {
		if err := xray.ValidateLocalFilePath(inb.TLSCertFile, "tls_cert_file"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSCertFile = strings.TrimSpace(inb.TLSCertFile)
	}
	if inb.TLSKeyFile != "" {
		if err := xray.ValidateLocalFilePath(inb.TLSKeyFile, "tls_key_file"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.TLSKeyFile = strings.TrimSpace(inb.TLSKeyFile)
	}
	return nil
}

func validateSingleXrayInboundCustomPaths(parent *XrayCoreConfig, inb *XrayClientInboundConfig) error {
	effCert := inb.TLSCertFile
	effKey := inb.TLSKeyFile
	if parent.TLSCertSource != xray.TLSCertSourceManagedACME {
		effCert = firstNonEmpty(effCert, parent.TLSCertFile)
		effKey = firstNonEmpty(effKey, parent.TLSKeyFile)
	}
	if err := xray.ValidateLocalFilePath(effCert, "tls_cert_file"); err != nil {
		return fmt.Errorf("core: client_inbound %q (security_mode=tls): %w", inb.Tag, err)
	}
	if err := xray.ValidateLocalFilePath(effKey, "tls_key_file"); err != nil {
		return fmt.Errorf("core: client_inbound %q (security_mode=tls): %w", inb.Tag, err)
	}
	return nil
}

func validateSingleXrayInboundTransport(inb *XrayClientInboundConfig, kind string) error {
	if err := validateSingleXrayInboundXHTTP(inb, kind); err != nil {
		return err
	}
	if inb.WSPath != "" {
		if err := xray.ValidateXHTTPPath(inb.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.WSHost != "" {
		if err := xray.ValidateHTTPHostHeader(inb.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.WSHost = strings.ToLower(inb.WSHost)
	}
	inb.GRPCServiceName = strings.TrimSpace(inb.GRPCServiceName)
	if inb.HTTPUpgradePath != "" {
		if err := xray.ValidateXHTTPPath(inb.HTTPUpgradePath, "httpupgrade_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.HTTPUpgradeHost != "" {
		if err := xray.ValidateHTTPHostHeader(inb.HTTPUpgradeHost, "httpupgrade_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.HTTPUpgradeHost = strings.ToLower(inb.HTTPUpgradeHost)
	}
	return nil
}

func validateSingleXrayInboundXHTTP(inb *XrayClientInboundConfig, kind string) error {
	if inb.XHTTPPath != "" {
		if err := xray.ValidateXHTTPPath(inb.XHTTPPath, "xhttp_path"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XHTTPMode != "" {
		mode, err := xray.NormalizeXHTTPMode(inb.XHTTPMode)
		if err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.XHTTPMode = mode
	}
	if inb.XHTTPHost != "" {
		if err := xray.ValidateHTTPHostHeader(inb.XHTTPHost, "xhttp_host"); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
		inb.XHTTPHost = strings.ToLower(inb.XHTTPHost)
	}
	if inb.XPaddingBytes != "" {
		if err := xray.ValidateXPaddingBytes(inb.XPaddingBytes); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XMux != nil {
		if _, err := xray.NormalizeXHTTPXMux(fromCoreXMux(inb.XMux)); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	if inb.XHTTPDownload != nil && inb.XHTTPDownload.Enabled {
		if inb.Transport != xray.ClientTransportXHTTP {
			return fmt.Errorf("core: %s %q: xhttp_download requires transport %q", kind, inb.Tag, xray.ClientTransportXHTTP)
		}
		tmp := &XrayCoreConfig{ClientTransport: inb.Transport, XHTTPDownload: inb.XHTTPDownload}
		if err := validateXrayCoreXHTTPDownload(tmp); err != nil {
			return fmt.Errorf("core: %s %q: %w", kind, inb.Tag, err)
		}
	}
	return nil
}

func effectivePrimaryPorts(cfg *XrayCoreConfig) (primaryListenPort, transitPort, coverPort int, primaryUsesMux bool) {
	transitPort = cfg.TransitPort
	if transitPort == 0 {
		transitPort = xray.DefaultTransitPort
	}
	coverPort = cfg.CoverTLSPort
	if coverPort == 0 {
		coverPort = 9443
	}
	directPort := cfg.DirectPort
	if directPort == 0 {
		directPort = xray.DefaultDirectPort
	}
	primaryUsesMux = cfg.ExitSNIMux != nil && *cfg.ExitSNIMux
	secMode := firstNonEmpty(cfg.SecurityMode, xray.SecurityModeReality)
	if primaryUsesMux || secMode == xray.SecurityModeNone {
		primaryListenPort = directPort
	} else {
		primaryListenPort = xray.DefaultPublicPort
	}
	return primaryListenPort, transitPort, coverPort, primaryUsesMux
}

func validateXrayInboundPortConflicts(cfg *XrayCoreConfig) error {
	primaryListenPort, transitPort, primaryCoverPort, primaryUsesMux := effectivePrimaryPorts(cfg)
	primarySec := firstNonEmpty(cfg.SecurityMode, xray.SecurityModeReality)
	primaryRealityMode := firstNonEmpty(cfg.RealityMode, xray.RealityModeSelfSteal)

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
	cfg *XrayCoreConfig,
	primaryListenPort, transitPort, primaryCoverPort int,
	primaryUsesMux bool,
	primarySec, primaryRealityMode string,
) (map[int]string, error) {
	primaryEnabled := cfg.EffectivePrimaryInboundEnabled()
	allClientPorts := make(map[int]string, len(cfg.ClientInbounds)+1)
	if primaryEnabled {
		allClientPorts[primaryListenPort] = "primary"
	}
	checkPrimaryCover := primarySec == xray.SecurityModeReality && primaryRealityMode == xray.RealityModeSelfSteal && cfg.CoverTLSPort > 0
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
	inb XrayClientInboundConfig,
	primaryListenPort, primaryCoverPort int,
	primaryUsesMux, checkPrimaryCover bool,
) error {
	if inb.Port == primaryListenPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with primary inbound listen port (%d)", inb.Tag, inb.Port, primaryListenPort)
	}
	if primaryUsesMux && inb.Port == xray.DefaultPublicPort && !inb.EffectiveBehindSNIMux() && firstNonEmpty(inb.SecurityMode, xray.SecurityModeReality) != xray.SecurityModeNone {
		return fmt.Errorf("core: client_inbound %q cannot bind public port %d when node exit_sni_mux is enabled", inb.Tag, xray.DefaultPublicPort)
	}
	if checkPrimaryCover && inb.Port == primaryCoverPort {
		return fmt.Errorf("core: client_inbound %q port %d collides with primary cover_tls_port (%d)", inb.Tag, inb.Port, primaryCoverPort)
	}
	return nil
}

func validateNamedInboundCoverPort(
	inb XrayClientInboundConfig,
	primaryCoverPort int,
	primaryRealityMode string,
	transitPort int,
	allClientPorts map[int]string,
) error {
	if firstNonEmpty(inb.SecurityMode, xray.SecurityModeReality) != xray.SecurityModeReality {
		return nil
	}
	if firstNonEmpty(inb.RealityMode, primaryRealityMode) != xray.RealityModeSelfSteal {
		return nil
	}
	cPort := inb.CoverTLSPort
	if cPort == 0 {
		cPort = primaryCoverPort
	}
	if cPort == 0 {
		return nil
	}
	if cPort == xray.DefaultAPIPort {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) must not equal api_port (%d)", inb.Tag, cPort, xray.DefaultAPIPort)
	}
	if cPort == transitPort {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) must not equal transit_port (%d)", inb.Tag, cPort, transitPort)
	}
	if owner, hit := allClientPorts[cPort]; hit {
		return fmt.Errorf("core: client_inbound %q cover_tls_port (%d) collides with %s inbound port (%d)", inb.Tag, cPort, owner, cPort)
	}
	return nil
}

// ClientInbounds implements ClientInboundProvider for XrayDriver, returning the primary
// inbound (tag="") when enabled followed by every configured entry in core_config.client_inbounds.
func (d *XrayDriver) ClientInbounds(nc NodeContext) ([]ClientInboundDescriptor, error) {
	n := nc.NormalizedNode()
	cfg, err := XrayCoreConfigFromNode(n)
	if err != nil {
		return nil, err
	}
	out := make([]ClientInboundDescriptor, 0, 1+len(cfg.ClientInbounds))
	if cfg.EffectivePrimaryInboundEnabled() {
		out = append(out, buildPrimaryXrayInboundDescriptor(&cfg, n))
	}
	for _, inb := range cfg.ClientInbounds {
		out = append(out, buildNamedXrayInboundDescriptor(&cfg, n, inb))
	}
	return out, nil
}

func buildPrimaryXrayInboundDescriptor(cfg *XrayCoreConfig, n xray.NodeConfig) ClientInboundDescriptor {
	primaryListenPort, _, _, primaryMux := effectivePrimaryPorts(cfg)
	primarySec := firstNonEmpty(cfg.SecurityMode, xray.SecurityModeReality)
	primaryPubPort := xray.DefaultPublicPort
	if cfg.CDNPort > 0 {
		primaryPubPort = cfg.CDNPort
	}
	primaryScope := ListenScopePublic
	if primaryMux || primarySec == xray.SecurityModeNone {
		primaryScope = ListenScopeLoopback
	}
	var primaryAcceptProxy *bool
	if cfg.Sockopt != nil && cfg.Sockopt.AcceptProxyProtocol != nil {
		v := *cfg.Sockopt.AcceptProxyProtocol
		primaryAcceptProxy = &v
	}
	return ClientInboundDescriptor{
		Tag:                   "",
		IsDefault:             true,
		Enabled:               true,
		Protocol:              "vless",
		Network:               InboundNetworkTCP,
		Transport:             firstNonEmpty(cfg.ClientTransport, xray.ClientTransportXHTTP),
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
		SupportsL4Passthrough: primarySec != xray.SecurityModeNone,
		SNIRoutable:           primarySec != xray.SecurityModeNone,
		WireTagPrefix:         "client",
	}
}

func buildNamedXrayInboundDescriptor(cfg *XrayCoreConfig, n xray.NodeConfig, inb XrayClientInboundConfig) ClientInboundDescriptor {
	sec := firstNonEmpty(inb.SecurityMode, xray.SecurityModeReality)
	behindMux := inb.EffectiveBehindSNIMux()
	scope := ListenScopePublic
	if behindMux || sec == xray.SecurityModeNone {
		scope = ListenScopeLoopback
	}
	pubPort := inb.Port
	if inb.CDNPort > 0 {
		pubPort = inb.CDNPort
	} else if sec == xray.SecurityModeNone || behindMux {
		pubPort = xray.DefaultPublicPort
	}
	effRealitySNI := firstNonEmpty(inb.RealitySNI, cfg.RealitySNI)
	var acceptProxy *bool
	if inb.AcceptProxyProtocol != nil {
		v := *inb.AcceptProxyProtocol
		acceptProxy = &v
	}
	l4OK := sec != xray.SecurityModeNone && !behindMux
	return ClientInboundDescriptor{
		Tag:                   inb.Tag,
		Label:                 inb.Label,
		IsDefault:             false,
		Enabled:               inb.EffectiveEnabled(),
		Protocol:              "vless",
		Network:               InboundNetworkTCP,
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
		WireTagPrefix:         xray.NamedInboundWireTagPrefix(inb.Tag),
	}
}

func effectivePrimaryTLSCertSource(secMode, certSource string) string {
	if secMode != xray.SecurityModeTLS {
		return ""
	}
	norm, err := xray.NormalizeTLSCertSource(certSource)
	if err != nil {
		return xray.TLSCertSourceCustom
	}
	return norm
}

func effectivePrimaryTLSChallenge(secMode, certSource, challenge string) string {
	if effectivePrimaryTLSCertSource(secMode, certSource) != xray.TLSCertSourceManagedACME {
		return ""
	}
	return firstNonEmpty(challenge, xray.TLSACMEChallengeDNS01)
}

func effectiveNamedTLSCertSource(secMode string, parent *XrayCoreConfig, inb XrayClientInboundConfig) string {
	if secMode != xray.SecurityModeTLS {
		return ""
	}
	return xray.EffectiveInboundTLSCertSource(inb.TLSCertSource, inb.TLSCertFile, inb.TLSKeyFile, parent.TLSCertSource)
}

func effectiveNamedTLSChallenge(secMode string, parent *XrayCoreConfig, inb XrayClientInboundConfig) string {
	if effectiveNamedTLSCertSource(secMode, parent, inb) != xray.TLSCertSourceManagedACME {
		return ""
	}
	return firstNonEmpty(inb.TLSACMEChallenge, parent.TLSACMEChallenge, xray.TLSACMEChallengeDNS01)
}

func effectiveXrayInboundSNI(secMode, realitySNI, tlsSNI, publicDomain, cdnHost string) string {
	if secMode == xray.SecurityModeTLS || secMode == xray.SecurityModeNone {
		cdnDomain := ""
		if cdnHost != "" && !xray.IsPublicEndpointIP(cdnHost) {
			cdnDomain = cdnHost
		}
		return firstNonEmpty(strings.TrimSpace(tlsSNI), strings.ToLower(strings.TrimSpace(publicDomain)), cdnDomain)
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
				return fmt.Errorf("%w: merged inbounds %q (%s) and %q (%s) collide on port %d", ErrInvalidTemplate, prev.tag, prev.listen, cur.tag, cur.listen, port)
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
