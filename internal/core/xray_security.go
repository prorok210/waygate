package core

import (
	"fmt"
	"path"
	"strings"

	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

// XrayXHTTPDownloadConfig configures structured XHTTP Split (downloadSettings) parameters
// in XrayCoreConfig.
type XrayXHTTPDownloadConfig struct {
	Enabled          bool     `json:"enabled"`
	TargetMode       string   `json:"target_mode,omitempty"`
	NodeID           int64    `json:"node_id,omitempty"`
	Address          string   `json:"address,omitempty"`
	Port             int      `json:"port,omitempty"`
	Security         string   `json:"security,omitempty"`
	SNI              string   `json:"sni,omitempty"`
	ALPN             []string `json:"alpn,omitempty"`
	Fingerprint      string   `json:"fingerprint,omitempty"`
	RealityPublicKey string   `json:"reality_public_key,omitempty"`
	RealityShortID   string   `json:"reality_short_id,omitempty"`
	RealitySpiderX   string   `json:"reality_spider_x,omitempty"`
	XHTTPHost        string   `json:"xhttp_host,omitempty"`
	XHTTPPath        string   `json:"xhttp_path,omitempty"`
	XHTTPMode        string   `json:"xhttp_mode,omitempty"`
}

func syncCoreSecurityDefaults(cfg *XrayCoreConfig) error {
	cfg.SecurityMode = firstNonEmpty(cfg.SecurityMode, xray.SecurityModeReality)
	if cfg.SecurityMode == xray.SecurityModeNone && cfg.NoneListenAddr == "" {
		cfg.NoneListenAddr = xray.DefaultNoneListenAddr
	}
	if cfg.EffectivePrimaryInboundEnabled() {
		if cfg.SecurityMode == xray.SecurityModeNone && cfg.ClientTransport == xray.ClientTransportVision {
			return fmt.Errorf("core: client_transport %q is incompatible with security_mode %q", xray.ClientTransportVision, xray.SecurityModeNone)
		}
		if cfg.XHTTPDownload != nil && cfg.XHTTPDownload.Enabled && cfg.ClientTransport != xray.ClientTransportXHTTP {
			return fmt.Errorf("core: xhttp_download requires client_transport %q (got %q)", xray.ClientTransportXHTTP, cfg.ClientTransport)
		}
	}
	cfg.TransitSecurityMode = firstNonEmpty(cfg.TransitSecurityMode, xray.SecurityModeReality)
	if cfg.TransitSecurityMode == xray.SecurityModeNone && cfg.TransitNoneListenAddr == "" {
		cfg.TransitNoneListenAddr = xray.DefaultNoneListenAddr
	}
	if cfg.TransitSecurityMode == xray.SecurityModeNone && cfg.TransitTransport == xray.TransitTransportVision {
		return fmt.Errorf("core: transit_transport %q is incompatible with transit_security_mode %q", xray.TransitTransportVision, xray.SecurityModeNone)
	}
	return nil
}

func validateXrayCoreSecurityAndDownload(cfg *XrayCoreConfig) error {
	secMode, err := xray.NormalizeSecurityMode(cfg.SecurityMode)
	if err != nil {
		return err
	}
	if cfg.SecurityMode != "" {
		cfg.SecurityMode = secMode
	}

	if err := validateXrayCoreTLSFields(cfg, secMode); err != nil {
		return err
	}
	if err := validateXrayCoreNoneAndCDN(cfg, secMode); err != nil {
		return err
	}
	if err := validateXrayCoreTransitSecurityAndTransport(cfg); err != nil {
		return err
	}
	return validateXrayCoreXHTTPDownload(cfg)
}

func validateXrayCoreTLSFields(cfg *XrayCoreConfig, secMode string) error {
	certSrc, err := normalizeCoreTLSSourceAndChallenge(cfg)
	if err != nil {
		return err
	}
	if cfg.TLSSNI != "" {
		if err := xray.ValidateTLSSNI(cfg.TLSSNI, "tls_sni"); err != nil {
			return err
		}
		cfg.TLSSNI = strings.ToLower(cfg.TLSSNI)
	}
	if len(cfg.TLSALPN) > 0 {
		alpn, err := xray.NormalizeTLSALPN(cfg.TLSALPN)
		if err != nil {
			return err
		}
		cfg.TLSALPN = alpn
	}
	return validateCoreTLSFilePaths(cfg, secMode, certSrc)
}

func normalizeCoreTLSSourceAndChallenge(cfg *XrayCoreConfig) (string, error) {
	if cfg.TLSCertSource != "" {
		certSrc, err := xray.NormalizeTLSCertSource(cfg.TLSCertSource)
		if err != nil {
			return "", err
		}
		cfg.TLSCertSource = certSrc
	}
	if cfg.TLSACMEChallenge != "" {
		ch, err := xray.NormalizeTLSACMEChallenge(cfg.TLSACMEChallenge)
		if err != nil {
			return "", err
		}
		cfg.TLSACMEChallenge = ch
	}
	return xray.NormalizeTLSCertSource(cfg.TLSCertSource)
}

func validateCoreTLSFilePaths(cfg *XrayCoreConfig, secMode, certSrc string) error {
	if cfg.TLSCertFile != "" {
		if err := xray.ValidateLocalFilePath(cfg.TLSCertFile, "tls_cert_file"); err != nil {
			return err
		}
	}
	if cfg.TLSKeyFile != "" {
		if err := xray.ValidateLocalFilePath(cfg.TLSKeyFile, "tls_key_file"); err != nil {
			return err
		}
	}
	if cfg.EffectivePrimaryInboundEnabled() && secMode == xray.SecurityModeTLS && certSrc == xray.TLSCertSourceCustom {
		if err := xray.ValidateLocalFilePath(cfg.TLSCertFile, "tls_cert_file"); err != nil {
			return err
		}
		if err := xray.ValidateLocalFilePath(cfg.TLSKeyFile, "tls_key_file"); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreNoneAndCDN(cfg *XrayCoreConfig, secMode string) error {
	if cfg.NoneListenAddr != "" || secMode == xray.SecurityModeNone {
		listen, err := xray.NormalizeNoneListenAddr(cfg.NoneListenAddr)
		if err != nil {
			return err
		}
		if cfg.NoneListenAddr != "" || secMode == xray.SecurityModeNone {
			cfg.NoneListenAddr = listen
		}
	}
	if cfg.EffectivePrimaryInboundEnabled() && secMode == xray.SecurityModeNone && cfg.ClientTransport == xray.ClientTransportVision {
		return fmt.Errorf("core: client_transport %q is incompatible with security_mode %q", xray.ClientTransportVision, xray.SecurityModeNone)
	}
	if cfg.CDNHost != "" {
		addr, _, err := xray.ValidatePublicEndpointAddress(cfg.CDNHost, "cdn_host")
		if err != nil {
			return err
		}
		cfg.CDNHost = addr
	}
	if err := xray.ValidateExplicitPort(cfg.CDNPort, "cdn_port"); err != nil {
		return err
	}
	if cfg.XHTTPHost != "" {
		if err := xray.ValidateHTTPHostHeader(cfg.XHTTPHost, "xhttp_host"); err != nil {
			return err
		}
		cfg.XHTTPHost = strings.ToLower(cfg.XHTTPHost)
	}
	return nil
}

func validateXrayCoreTransitSecurityAndTransport(cfg *XrayCoreConfig) error {
	tSecMode, err := xray.NormalizeSecurityMode(cfg.TransitSecurityMode)
	if err != nil {
		return fmt.Errorf("core: transit_security_mode: %w", err)
	}
	if cfg.TransitSecurityMode != "" {
		cfg.TransitSecurityMode = tSecMode
	}
	if err := validateXrayCoreTransitTLSFields(cfg, tSecMode); err != nil {
		return err
	}
	if err := validateXrayCoreTransitNoneAndCDN(cfg, tSecMode); err != nil {
		return err
	}
	if err := validateXrayCoreTransitTransportFields(cfg); err != nil {
		return err
	}
	return validateXrayCoreTransitPortConflicts(cfg, tSecMode)
}

func validateXrayCoreTransitTLSFields(cfg *XrayCoreConfig, tSecMode string) error {
	if cfg.TransitTLSCertSource != "" {
		certSrc, err := xray.NormalizeTLSCertSource(cfg.TransitTLSCertSource)
		if err != nil {
			return fmt.Errorf("core: transit_tls_cert_source: %w", err)
		}
		cfg.TransitTLSCertSource = certSrc
	}
	if cfg.TransitTLSACMEChallenge != "" {
		ch, err := xray.NormalizeTLSACMEChallenge(cfg.TransitTLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("core: transit_tls_acme_challenge: %w", err)
		}
		cfg.TransitTLSACMEChallenge = ch
	}
	if cfg.TransitSNI != "" {
		if err := xray.ValidateTLSSNI(cfg.TransitSNI, "transit_sni"); err != nil {
			return err
		}
		cfg.TransitSNI = strings.ToLower(cfg.TransitSNI)
	}
	if len(cfg.TransitALPN) > 0 {
		alpn, err := xray.NormalizeTLSALPN(cfg.TransitALPN)
		if err != nil {
			return fmt.Errorf("core: transit_alpn: %w", err)
		}
		cfg.TransitALPN = alpn
	}
	return validateCoreTransitTLSFilePaths(cfg, tSecMode)
}

func validateCoreTransitTLSFilePaths(cfg *XrayCoreConfig, tSecMode string) error {
	certSrc, err := xray.NormalizeTLSCertSource(cfg.TransitTLSCertSource)
	if err != nil {
		return fmt.Errorf("core: transit_tls_cert_source: %w", err)
	}
	if cfg.TransitTLSCertFile != "" {
		if err := xray.ValidateLocalFilePath(cfg.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return err
		}
	}
	if cfg.TransitTLSKeyFile != "" {
		if err := xray.ValidateLocalFilePath(cfg.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return err
		}
	}
	if tSecMode == xray.SecurityModeTLS && certSrc == xray.TLSCertSourceCustom {
		if err := xray.ValidateLocalFilePath(cfg.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return err
		}
		if err := xray.ValidateLocalFilePath(cfg.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreTransitNoneAndCDN(cfg *XrayCoreConfig, tSecMode string) error {
	if cfg.TransitNoneListenAddr != "" && tSecMode != xray.SecurityModeNone {
		return fmt.Errorf("core: transit_none_listen_addr is only allowed with transit_security_mode %q", xray.SecurityModeNone)
	}
	if cfg.TransitNoneListenAddr != "" || tSecMode == xray.SecurityModeNone {
		listen, err := xray.NormalizeNoneListenAddr(cfg.TransitNoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: transit_none_listen_addr: %w", err)
		}
		cfg.TransitNoneListenAddr = listen
	}
	effTransit := firstNonEmpty(cfg.TransitTransport, xray.TransitTransportXHTTP)
	if tSecMode == xray.SecurityModeNone && effTransit == xray.TransitTransportVision {
		return fmt.Errorf("core: transit_transport %q is incompatible with transit_security_mode %q", xray.TransitTransportVision, xray.SecurityModeNone)
	}
	if cfg.TransitCDNHost != "" {
		addr, _, err := xray.ValidatePublicEndpointAddress(cfg.TransitCDNHost, "transit_cdn_host")
		if err != nil {
			return err
		}
		cfg.TransitCDNHost = addr
	}
	return xray.ValidateExplicitPort(cfg.TransitCDNPort, "transit_cdn_port")
}

func validateXrayCoreTransitTransportFields(cfg *XrayCoreConfig) error {
	if err := validateXrayCoreTransitXHTTPAndWS(cfg); err != nil {
		return err
	}
	if cfg.TransitGRPCServiceName != "" {
		svc := strings.TrimSpace(cfg.TransitGRPCServiceName)
		if svc == "" || strings.ContainsAny(svc, " \t\r\n\x00") || len(svc) > 256 {
			return fmt.Errorf("core: invalid transit_grpc_service_name %q", cfg.TransitGRPCServiceName)
		}
		cfg.TransitGRPCServiceName = svc
	}
	if cfg.TransitHTTPUpgradePath != "" {
		if err := xray.ValidateXHTTPPath(cfg.TransitHTTPUpgradePath, "transit_httpupgrade_path"); err != nil {
			return err
		}
	}
	if cfg.TransitHTTPUpgradeHost != "" {
		if err := xray.ValidateHTTPHostHeader(cfg.TransitHTTPUpgradeHost, "transit_httpupgrade_host"); err != nil {
			return err
		}
		cfg.TransitHTTPUpgradeHost = strings.ToLower(cfg.TransitHTTPUpgradeHost)
	}
	return nil
}

func validateXrayCoreTransitXHTTPAndWS(cfg *XrayCoreConfig) error {
	if cfg.TransitXHTTPPath != "" {
		if err := xray.ValidateXHTTPPath(cfg.TransitXHTTPPath, "transit_xhttp_path"); err != nil {
			return err
		}
	}
	if cfg.TransitXHTTPMode != "" {
		mode, err := xray.NormalizeXHTTPMode(cfg.TransitXHTTPMode)
		if err != nil {
			return err
		}
		cfg.TransitXHTTPMode = mode
	}
	if cfg.TransitXHTTPHost != "" {
		if err := xray.ValidateHTTPHostHeader(cfg.TransitXHTTPHost, "transit_xhttp_host"); err != nil {
			return err
		}
		cfg.TransitXHTTPHost = strings.ToLower(cfg.TransitXHTTPHost)
	}
	if cfg.TransitWSPath != "" {
		if err := xray.ValidateXHTTPPath(cfg.TransitWSPath, "transit_ws_path"); err != nil {
			return err
		}
	}
	if cfg.TransitWSHost != "" {
		if err := xray.ValidateHTTPHostHeader(cfg.TransitWSHost, "transit_ws_host"); err != nil {
			return err
		}
		cfg.TransitWSHost = strings.ToLower(cfg.TransitWSHost)
	}
	return nil
}

func validateXrayCoreTransitPortConflicts(cfg *XrayCoreConfig, tSecMode string) error {
	if !cfg.EffectivePrimaryInboundEnabled() {
		return nil
	}
	primaryListenPort, transitPort, primaryCoverPort, _ := effectivePrimaryPorts(cfg)
	if transitPort == primaryListenPort {
		return fmt.Errorf("core: transit_port (%d) collides with primary inbound listen port (%d)", transitPort, primaryListenPort)
	}
	if tSecMode == xray.SecurityModeReality &&
		firstNonEmpty(cfg.RealityMode, xray.RealityModeSelfSteal) == xray.RealityModeSelfSteal &&
		cfg.CoverTLSPort > 0 && transitPort == primaryCoverPort {
		return fmt.Errorf("core: transit_port (%d) collides with cover_tls_port (%d)", transitPort, primaryCoverPort)
	}
	return nil
}

func validateXrayCoreXHTTPDownload(cfg *XrayCoreConfig) error {
	dl := cfg.XHTTPDownload
	if dl == nil || !dl.Enabled || !cfg.EffectivePrimaryInboundEnabled() {
		return nil
	}
	effTransport := cfg.ClientTransport
	if effTransport == "" {
		effTransport = xray.ClientTransportXHTTP
	}
	if effTransport != xray.ClientTransportXHTTP {
		return fmt.Errorf("core: xhttp_download requires client_transport %q (got %q)", xray.ClientTransportXHTTP, effTransport)
	}

	targetMode, err := xray.NormalizeXHTTPDownloadTargetMode(dl.TargetMode)
	if err != nil {
		return err
	}
	dl.TargetMode = targetMode

	if err := validateXHTTPDownloadCommonFields(dl); err != nil {
		return err
	}
	return validateXHTTPDownloadTargetFields(dl)
}

func validateXHTTPDownloadCommonFields(dl *XrayXHTTPDownloadConfig) error {
	if err := validateXHTTPDownloadTLSAndTransportFields(dl); err != nil {
		return err
	}
	return validateXHTTPDownloadRealityFields(dl)
}

func validateXHTTPDownloadTLSAndTransportFields(dl *XrayXHTTPDownloadConfig) error {
	if err := xray.ValidateExplicitPort(dl.Port, "xhttp_download.port"); err != nil {
		return err
	}
	if dl.SNI != "" {
		if err := xray.ValidateTLSSNI(dl.SNI, "xhttp_download.sni"); err != nil {
			return err
		}
		dl.SNI = strings.ToLower(dl.SNI)
	}
	if len(dl.ALPN) > 0 {
		alpn, err := xray.NormalizeTLSALPN(dl.ALPN)
		if err != nil {
			return err
		}
		dl.ALPN = alpn
	}
	if dl.Fingerprint != "" {
		fp, err := xray.NormalizeFingerprint(dl.Fingerprint)
		if err != nil {
			return err
		}
		dl.Fingerprint = fp
	}
	return validateXHTTPDownloadPathAndHost(dl)
}

func validateXHTTPDownloadPathAndHost(dl *XrayXHTTPDownloadConfig) error {
	if dl.XHTTPHost != "" {
		if err := xray.ValidateHTTPHostHeader(dl.XHTTPHost, "xhttp_download.xhttp_host"); err != nil {
			return err
		}
		dl.XHTTPHost = strings.ToLower(dl.XHTTPHost)
	}
	if err := xray.ValidateXHTTPPath(dl.XHTTPPath, "xhttp_download.xhttp_path"); err != nil {
		return err
	}
	if dl.XHTTPMode != "" {
		mode, err := xray.NormalizeXHTTPMode(dl.XHTTPMode)
		if err != nil {
			return err
		}
		dl.XHTTPMode = mode
	}
	return nil
}

func validateXHTTPDownloadRealityFields(dl *XrayXHTTPDownloadConfig) error {
	if err := xray.ValidateRealityPublicKey(dl.RealityPublicKey, "xhttp_download.reality_public_key"); err != nil {
		return err
	}
	if err := xray.ValidateShortID(dl.RealityShortID); err != nil {
		return err
	}
	if dl.RealitySpiderX != "" {
		spx, err := xray.NormalizeSpiderX(dl.RealitySpiderX)
		if err != nil {
			return err
		}
		dl.RealitySpiderX = spx
	}
	return nil
}

func validateXHTTPDownloadTargetFields(dl *XrayXHTTPDownloadConfig) error {
	if dl.Security != "" || dl.TargetMode == xray.XHTTPDownloadTargetExplicit {
		sec, err := xray.NormalizeXHTTPDownloadSecurity(dl.Security)
		if err != nil {
			return err
		}
		dl.Security = sec
	}
	if dl.TargetMode == xray.XHTTPDownloadTargetNode {
		if dl.NodeID <= 0 {
			return fmt.Errorf("core: xhttp_download.node_id must be positive when target_mode is %q", xray.XHTTPDownloadTargetNode)
		}
		if strings.TrimSpace(dl.Address) != "" {
			return fmt.Errorf("core: xhttp_download.address must be empty when target_mode is %q", xray.XHTTPDownloadTargetNode)
		}
		return nil
	}
	if dl.NodeID != 0 {
		return fmt.Errorf("core: xhttp_download.node_id must be omitted when target_mode is %q", xray.XHTTPDownloadTargetExplicit)
	}
	addr, isIP, err := xray.ValidatePublicEndpointAddress(dl.Address, "xhttp_download.address")
	if err != nil {
		return err
	}
	dl.Address = addr
	if dl.Security == xray.SecurityModeTLS && isIP && dl.SNI == "" && dl.XHTTPHost == "" {
		return fmt.Errorf("core: xhttp_download tls mode with IP address %q requires sni or xhttp_host", addr)
	}
	return nil
}

func collectManagedWGTransitListens(managed *xray.Config) map[string]string {
	if managed == nil {
		return nil
	}
	allowed := make(map[string]string)
	for _, inb := range managed.Inbounds {
		tag := strings.ToLower(strings.TrimSpace(inb.Tag))
		if tag != "transit-wg" && tag != "transit-wg-tcp" {
			continue
		}
		listen := strings.TrimSpace(inb.Listen)
		if listen != "" && xray.ValidateWGIP(listen) == nil {
			allowed[tag] = listen
		}
	}
	return allowed
}

func validateCoreLogFilePath(raw, fieldName string, sentinel error) error {
	if err := xray.ValidateLocalFilePath(raw, fieldName); err != nil {
		return fmt.Errorf("%w: %w", sentinel, err)
	}
	clean := strings.ToLower(path.Clean(raw))
	if clean == "/var/lib/waygate-agent" || strings.HasPrefix(clean, "/var/lib/waygate-agent/") {
		return fmt.Errorf("%w: %s must not write under /var/lib/waygate-agent", sentinel, fieldName)
	}
	return nil
}

func validateXrayLogSection(obj map[string]any, sentinel error) error {
	logVal, hasLog := obj["log"]
	if !hasLog || logVal == nil {
		return nil
	}
	logMap, ok := logVal.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: log must be a JSON object", sentinel)
	}
	for _, field := range []string{"access", "error"} {
		val, exists := logMap[field]
		if !exists || val == nil {
			continue
		}
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("%w: log.%s must be a string", sentinel, field)
		}
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || strings.EqualFold(trimmed, "none") {
			continue
		}
		if err := validateCoreLogFilePath(s, "log."+field, sentinel); err != nil {
			return err
		}
	}
	return nil
}

func validateSingboxLogSection(obj map[string]any, sentinel error) error {
	logVal, hasLog := obj["log"]
	if !hasLog || logVal == nil {
		return nil
	}
	logMap, ok := logVal.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: log must be a JSON object", sentinel)
	}
	val, exists := logMap["output"]
	if !exists || val == nil {
		return nil
	}
	s, ok := val.(string)
	if !ok {
		return fmt.Errorf("%w: log.output must be a string", sentinel)
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.EqualFold(trimmed, "stdout") || strings.EqualFold(trimmed, "stderr") {
		return nil
	}
	return validateCoreLogFilePath(s, "log.output", sentinel)
}

func validatePlaintextVLESSInboundLoopback(inb map[string]any, requireExplicitSecurity bool, allowedWGListen map[string]string, sentinel error) error {
	proto, _ := inb["protocol"].(string)
	if !strings.EqualFold(strings.TrimSpace(proto), "vless") {
		return nil
	}
	tag, _ := inb["tag"].(string)
	normTag := strings.ToLower(strings.TrimSpace(tag))
	ss, _ := inb["streamSettings"].(map[string]any)
	sec := ""
	if ss != nil {
		if rawSec, ok := ss["security"].(string); ok {
			sec = strings.ToLower(strings.TrimSpace(rawSec))
		}
	}
	isPlaintext := sec == xray.SecurityModeNone || (requireExplicitSecurity && sec != xray.SecurityModeTLS && sec != xray.SecurityModeReality)
	if !isPlaintext {
		return nil
	}
	listen, _ := inb["listen"].(string)
	trimmedListen := strings.TrimSpace(listen)
	if trimmedListen == "127.0.0.1" || trimmedListen == "::1" {
		return nil
	}
	if allowedWGListen != nil {
		if expectedIP, ok := allowedWGListen[normTag]; ok && expectedIP != "" && trimmedListen == expectedIP && xray.ValidateWGIP(trimmedListen) == nil {
			return nil
		}
	}
	return fmt.Errorf("%w: plaintext VLESS inbound %q (security: %q) must bind strictly to loopback (127.0.0.1 or ::1)", sentinel, tag, xray.SecurityModeNone)
}

func validateNonLoopbackDangerousXrayInbound(inb map[string]any, sentinel error) error {
	proto := strings.ToLower(strings.TrimSpace(strVal(inb["protocol"])))
	switch proto {
	case "dokodemo-door", "socks", "http":
	default:
		return nil
	}
	listen := strings.TrimSpace(strVal(inb["listen"]))
	if listen != "127.0.0.1" && listen != "::1" {
		return fmt.Errorf("%w: %s inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", sentinel, proto, strVal(inb["tag"]))
	}
	return nil
}

func validateXrayInboundTLSCertPaths(inb map[string]any, sentinel error) error {
	ss := mapVal(inb["streamSettings"])
	if ss == nil {
		return nil
	}
	tlsSettings := mapVal(ss["tlsSettings"])
	if tlsSettings == nil {
		return nil
	}
	certs, _ := tlsSettings["certificates"].([]any)
	for _, rawCert := range certs {
		cm, ok := rawCert.(map[string]any)
		if !ok || cm == nil {
			continue
		}
		if certFile := strVal(cm["certificateFile"]); certFile != "" {
			if err := xray.ValidateLocalFilePath(certFile, "certificateFile"); err != nil {
				return fmt.Errorf("%w: %w", sentinel, err)
			}
		}
		if keyFile := strVal(cm["keyFile"]); keyFile != "" {
			if err := xray.ValidateLocalFilePath(keyFile, "keyFile"); err != nil {
				return fmt.Errorf("%w: %w", sentinel, err)
			}
		}
	}
	return nil
}

func validateBurstObservatoryFields(burstMap map[string]any, sentinel error) error {
	if err := validateBurstSubjectSelector(burstMap, sentinel); err != nil {
		return err
	}
	pingVal, exists := burstMap["pingConfig"]
	if !exists || pingVal == nil {
		return nil
	}
	pingMap, ok := pingVal.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: burstObservatory.pingConfig must be a JSON object", sentinel)
	}
	return validateBurstPingConfig(pingMap, sentinel)
}

func validateBurstSubjectSelector(burstMap map[string]any, sentinel error) error {
	selVal, exists := burstMap["subjectSelector"]
	if !exists {
		return nil
	}
	selList, ok := selVal.([]any)
	if !ok {
		return fmt.Errorf("%w: burstObservatory.subjectSelector must be an array", sentinel)
	}
	for _, item := range selList {
		s, ok := item.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return fmt.Errorf("%w: burstObservatory.subjectSelector entries must be non-empty strings", sentinel)
		}
	}
	return nil
}

func validateBurstPingConfig(pingMap map[string]any, sentinel error) error {
	if err := validateBurstProbeURLField(pingMap, "destination", false, sentinel); err != nil {
		return err
	}
	if err := validateBurstProbeURLField(pingMap, "connectivity", true, sentinel); err != nil {
		return err
	}
	if intervalVal, hasInterval := pingMap["interval"]; hasInterval {
		interval, ok := intervalVal.(string)
		if !ok || strings.TrimSpace(interval) == "" || strings.ContainsAny(interval, "\r\n\t") {
			return fmt.Errorf("%w: burstObservatory.pingConfig.interval must be a non-empty string", sentinel)
		}
	}
	return nil
}

func validateBurstProbeURLField(pingMap map[string]any, field string, allowEmpty bool, sentinel error) error {
	val, exists := pingMap[field]
	if !exists {
		return nil
	}
	rawURL, ok := val.(string)
	if !ok {
		return fmt.Errorf("%w: burstObservatory.pingConfig.%s must be a string", sentinel, field)
	}
	if allowEmpty && strings.TrimSpace(rawURL) == "" {
		return nil
	}
	if _, err := upstream.ValidateProbeURL(rawURL, upstream.ValidateOptions{}); err != nil {
		return fmt.Errorf("%w: invalid burstObservatory.pingConfig.%s: %w", sentinel, field, err)
	}
	return nil
}
