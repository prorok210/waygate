package xray

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
	xraywire "github.com/prorok210/waygate/internal/xray"
)

func syncCoreSecurityDefaults(cfg *core.XrayCoreConfig) error {
	cfg.SecurityMode = core.FirstNonEmpty(cfg.SecurityMode, topology.SecurityModeReality)
	if cfg.SecurityMode == topology.SecurityModeNone && cfg.NoneListenAddr == "" {
		cfg.NoneListenAddr = topology.DefaultNoneListenAddr
	}
	if cfg.EffectivePrimaryInboundEnabled() {
		if cfg.SecurityMode == topology.SecurityModeNone && cfg.ClientTransport == topology.ClientTransportVision {
			return fmt.Errorf("core: client_transport %q is incompatible with security_mode %q", topology.ClientTransportVision, topology.SecurityModeNone)
		}
		if cfg.XHTTPDownload != nil && cfg.XHTTPDownload.Enabled && cfg.ClientTransport != topology.ClientTransportXHTTP {
			return fmt.Errorf("core: xhttp_download requires client_transport %q (got %q)", topology.ClientTransportXHTTP, cfg.ClientTransport)
		}
	}
	cfg.TransitSecurityMode = core.FirstNonEmpty(cfg.TransitSecurityMode, topology.SecurityModeReality)
	if cfg.TransitSecurityMode == topology.SecurityModeNone && cfg.TransitNoneListenAddr == "" {
		cfg.TransitNoneListenAddr = topology.DefaultNoneListenAddr
	}
	if cfg.TransitSecurityMode == topology.SecurityModeNone && cfg.TransitTransport == topology.TransitTransportVision {
		return fmt.Errorf("core: transit_transport %q is incompatible with transit_security_mode %q", topology.TransitTransportVision, topology.SecurityModeNone)
	}
	return nil
}

func validateXrayCoreSecurityAndDownload(cfg *core.XrayCoreConfig) error {
	secMode, err := topology.NormalizeSecurityMode(cfg.SecurityMode)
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

func validateXrayCoreTLSFields(cfg *core.XrayCoreConfig, secMode string) error {
	certSrc, err := normalizeCoreTLSSourceAndChallenge(cfg)
	if err != nil {
		return err
	}
	if cfg.TLSSNI != "" {
		if err := topology.ValidateTLSSNI(cfg.TLSSNI, "tls_sni"); err != nil {
			return err
		}
		cfg.TLSSNI = strings.ToLower(cfg.TLSSNI)
	}
	if len(cfg.TLSALPN) > 0 {
		alpn, err := topology.NormalizeTLSALPN(cfg.TLSALPN)
		if err != nil {
			return err
		}
		cfg.TLSALPN = alpn
	}
	return validateCoreTLSFilePaths(cfg, secMode, certSrc)
}

func normalizeCoreTLSSourceAndChallenge(cfg *core.XrayCoreConfig) (string, error) {
	if cfg.TLSCertSource != "" {
		certSrc, err := topology.NormalizeTLSCertSource(cfg.TLSCertSource)
		if err != nil {
			return "", err
		}
		cfg.TLSCertSource = certSrc
	}
	if cfg.TLSACMEChallenge != "" {
		ch, err := topology.NormalizeTLSACMEChallenge(cfg.TLSACMEChallenge)
		if err != nil {
			return "", err
		}
		cfg.TLSACMEChallenge = ch
	}
	return topology.NormalizeTLSCertSource(cfg.TLSCertSource)
}

func validateCoreTLSFilePaths(cfg *core.XrayCoreConfig, secMode, certSrc string) error {
	if cfg.TLSCertFile != "" {
		if err := topology.ValidateLocalFilePath(cfg.TLSCertFile, "tls_cert_file"); err != nil {
			return err
		}
	}
	if cfg.TLSKeyFile != "" {
		if err := topology.ValidateLocalFilePath(cfg.TLSKeyFile, "tls_key_file"); err != nil {
			return err
		}
	}
	if cfg.EffectivePrimaryInboundEnabled() && secMode == topology.SecurityModeTLS && certSrc == topology.TLSCertSourceCustom {
		if err := topology.ValidateLocalFilePath(cfg.TLSCertFile, "tls_cert_file"); err != nil {
			return err
		}
		if err := topology.ValidateLocalFilePath(cfg.TLSKeyFile, "tls_key_file"); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreNoneAndCDN(cfg *core.XrayCoreConfig, secMode string) error {
	if cfg.NoneListenAddr != "" || secMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(cfg.NoneListenAddr)
		if err != nil {
			return err
		}
		if cfg.NoneListenAddr != "" || secMode == topology.SecurityModeNone {
			cfg.NoneListenAddr = listen
		}
	}
	if cfg.EffectivePrimaryInboundEnabled() && secMode == topology.SecurityModeNone && cfg.ClientTransport == topology.ClientTransportVision {
		return fmt.Errorf("core: client_transport %q is incompatible with security_mode %q", topology.ClientTransportVision, topology.SecurityModeNone)
	}
	if cfg.CDNHost != "" {
		addr, _, err := topology.ValidatePublicEndpointAddress(cfg.CDNHost, "cdn_host")
		if err != nil {
			return err
		}
		cfg.CDNHost = addr
	}
	if err := topology.ValidateExplicitPort(cfg.CDNPort, "cdn_port"); err != nil {
		return err
	}
	if cfg.XHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(cfg.XHTTPHost, "xhttp_host"); err != nil {
			return err
		}
		cfg.XHTTPHost = strings.ToLower(cfg.XHTTPHost)
	}
	return nil
}

func validateXrayCoreTransitSecurityAndTransport(cfg *core.XrayCoreConfig) error {
	tSecMode, err := topology.NormalizeSecurityMode(cfg.TransitSecurityMode)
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

func validateXrayCoreTransitTLSFields(cfg *core.XrayCoreConfig, tSecMode string) error {
	if cfg.TransitTLSCertSource != "" {
		certSrc, err := topology.NormalizeTLSCertSource(cfg.TransitTLSCertSource)
		if err != nil {
			return fmt.Errorf("core: transit_tls_cert_source: %w", err)
		}
		cfg.TransitTLSCertSource = certSrc
	}
	if cfg.TransitTLSACMEChallenge != "" {
		ch, err := topology.NormalizeTLSACMEChallenge(cfg.TransitTLSACMEChallenge)
		if err != nil {
			return fmt.Errorf("core: transit_tls_acme_challenge: %w", err)
		}
		cfg.TransitTLSACMEChallenge = ch
	}
	if cfg.TransitSNI != "" {
		if err := topology.ValidateTLSSNI(cfg.TransitSNI, "transit_sni"); err != nil {
			return err
		}
		cfg.TransitSNI = strings.ToLower(cfg.TransitSNI)
	}
	if len(cfg.TransitALPN) > 0 {
		alpn, err := topology.NormalizeTLSALPN(cfg.TransitALPN)
		if err != nil {
			return fmt.Errorf("core: transit_alpn: %w", err)
		}
		cfg.TransitALPN = alpn
	}
	return validateCoreTransitTLSFilePaths(cfg, tSecMode)
}

func validateCoreTransitTLSFilePaths(cfg *core.XrayCoreConfig, tSecMode string) error {
	certSrc, err := topology.NormalizeTLSCertSource(cfg.TransitTLSCertSource)
	if err != nil {
		return fmt.Errorf("core: transit_tls_cert_source: %w", err)
	}
	if cfg.TransitTLSCertFile != "" {
		if err := topology.ValidateLocalFilePath(cfg.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return err
		}
	}
	if cfg.TransitTLSKeyFile != "" {
		if err := topology.ValidateLocalFilePath(cfg.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return err
		}
	}
	if tSecMode == topology.SecurityModeTLS && certSrc == topology.TLSCertSourceCustom {
		if err := topology.ValidateLocalFilePath(cfg.TransitTLSCertFile, "transit_tls_cert_file"); err != nil {
			return err
		}
		if err := topology.ValidateLocalFilePath(cfg.TransitTLSKeyFile, "transit_tls_key_file"); err != nil {
			return err
		}
	}
	return nil
}

func validateXrayCoreTransitNoneAndCDN(cfg *core.XrayCoreConfig, tSecMode string) error {
	if cfg.TransitNoneListenAddr != "" && tSecMode != topology.SecurityModeNone {
		return fmt.Errorf("core: transit_none_listen_addr is only allowed with transit_security_mode %q", topology.SecurityModeNone)
	}
	if cfg.TransitNoneListenAddr != "" || tSecMode == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(cfg.TransitNoneListenAddr)
		if err != nil {
			return fmt.Errorf("core: transit_none_listen_addr: %w", err)
		}
		cfg.TransitNoneListenAddr = listen
	}
	effTransit := core.FirstNonEmpty(cfg.TransitTransport, topology.TransitTransportXHTTP)
	if tSecMode == topology.SecurityModeNone && effTransit == topology.TransitTransportVision {
		return fmt.Errorf("core: transit_transport %q is incompatible with transit_security_mode %q", topology.TransitTransportVision, topology.SecurityModeNone)
	}
	if cfg.TransitCDNHost != "" {
		addr, _, err := topology.ValidatePublicEndpointAddress(cfg.TransitCDNHost, "transit_cdn_host")
		if err != nil {
			return err
		}
		cfg.TransitCDNHost = addr
	}
	return topology.ValidateExplicitPort(cfg.TransitCDNPort, "transit_cdn_port")
}

func validateXrayCoreTransitTransportFields(cfg *core.XrayCoreConfig) error {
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
		if err := topology.ValidateXHTTPPath(cfg.TransitHTTPUpgradePath, "transit_httpupgrade_path"); err != nil {
			return err
		}
	}
	if cfg.TransitHTTPUpgradeHost != "" {
		if err := topology.ValidateHTTPHostHeader(cfg.TransitHTTPUpgradeHost, "transit_httpupgrade_host"); err != nil {
			return err
		}
		cfg.TransitHTTPUpgradeHost = strings.ToLower(cfg.TransitHTTPUpgradeHost)
	}
	return nil
}

func validateXrayCoreTransitXHTTPAndWS(cfg *core.XrayCoreConfig) error {
	if cfg.TransitXHTTPPath != "" {
		if err := topology.ValidateXHTTPPath(cfg.TransitXHTTPPath, "transit_xhttp_path"); err != nil {
			return err
		}
	}
	if cfg.TransitXHTTPMode != "" {
		mode, err := topology.NormalizeXHTTPMode(cfg.TransitXHTTPMode)
		if err != nil {
			return err
		}
		cfg.TransitXHTTPMode = mode
	}
	if cfg.TransitXHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(cfg.TransitXHTTPHost, "transit_xhttp_host"); err != nil {
			return err
		}
		cfg.TransitXHTTPHost = strings.ToLower(cfg.TransitXHTTPHost)
	}
	if cfg.TransitWSPath != "" {
		if err := topology.ValidateXHTTPPath(cfg.TransitWSPath, "transit_ws_path"); err != nil {
			return err
		}
	}
	if cfg.TransitWSHost != "" {
		if err := topology.ValidateHTTPHostHeader(cfg.TransitWSHost, "transit_ws_host"); err != nil {
			return err
		}
		cfg.TransitWSHost = strings.ToLower(cfg.TransitWSHost)
	}
	return nil
}

func validateXrayCoreTransitPortConflicts(cfg *core.XrayCoreConfig, tSecMode string) error {
	if !cfg.EffectivePrimaryInboundEnabled() {
		return nil
	}
	primaryListenPort, transitPort, primaryCoverPort, _ := effectivePrimaryPorts(cfg)
	if transitPort == primaryListenPort {
		return fmt.Errorf("core: transit_port (%d) collides with primary inbound listen port (%d)", transitPort, primaryListenPort)
	}
	if tSecMode == topology.SecurityModeReality &&
		core.FirstNonEmpty(cfg.RealityMode, topology.RealityModeSelfSteal) == topology.RealityModeSelfSteal &&
		cfg.CoverTLSPort > 0 && transitPort == primaryCoverPort {
		return fmt.Errorf("core: transit_port (%d) collides with cover_tls_port (%d)", transitPort, primaryCoverPort)
	}
	return nil
}

func validateXrayCoreXHTTPDownload(cfg *core.XrayCoreConfig) error {
	dl := cfg.XHTTPDownload
	if dl == nil || !dl.Enabled || !cfg.EffectivePrimaryInboundEnabled() {
		return nil
	}
	effTransport := cfg.ClientTransport
	if effTransport == "" {
		effTransport = topology.ClientTransportXHTTP
	}
	if effTransport != topology.ClientTransportXHTTP {
		return fmt.Errorf("core: xhttp_download requires client_transport %q (got %q)", topology.ClientTransportXHTTP, effTransport)
	}

	targetMode, err := topology.NormalizeXHTTPDownloadTargetMode(dl.TargetMode)
	if err != nil {
		return err
	}
	dl.TargetMode = targetMode

	if err := validateXHTTPDownloadCommonFields(dl); err != nil {
		return err
	}
	return validateXHTTPDownloadTargetFields(dl)
}

func validateXHTTPDownloadCommonFields(dl *core.XrayXHTTPDownloadConfig) error {
	if err := validateXHTTPDownloadTLSAndTransportFields(dl); err != nil {
		return err
	}
	return validateXHTTPDownloadRealityFields(dl)
}

func validateXHTTPDownloadTLSAndTransportFields(dl *core.XrayXHTTPDownloadConfig) error {
	if err := topology.ValidateExplicitPort(dl.Port, "xhttp_download.port"); err != nil {
		return err
	}
	if dl.SNI != "" {
		if err := topology.ValidateTLSSNI(dl.SNI, "xhttp_download.sni"); err != nil {
			return err
		}
		dl.SNI = strings.ToLower(dl.SNI)
	}
	if len(dl.ALPN) > 0 {
		alpn, err := topology.NormalizeTLSALPN(dl.ALPN)
		if err != nil {
			return err
		}
		dl.ALPN = alpn
	}
	if dl.Fingerprint != "" {
		fp, err := topology.NormalizeFingerprint(dl.Fingerprint)
		if err != nil {
			return err
		}
		dl.Fingerprint = fp
	}
	return validateXHTTPDownloadPathAndHost(dl)
}

func validateXHTTPDownloadPathAndHost(dl *core.XrayXHTTPDownloadConfig) error {
	if dl.XHTTPHost != "" {
		if err := topology.ValidateHTTPHostHeader(dl.XHTTPHost, "xhttp_download.xhttp_host"); err != nil {
			return err
		}
		dl.XHTTPHost = strings.ToLower(dl.XHTTPHost)
	}
	if err := topology.ValidateXHTTPPath(dl.XHTTPPath, "xhttp_download.xhttp_path"); err != nil {
		return err
	}
	if dl.XHTTPMode != "" {
		mode, err := topology.NormalizeXHTTPMode(dl.XHTTPMode)
		if err != nil {
			return err
		}
		dl.XHTTPMode = mode
	}
	return nil
}

func validateXHTTPDownloadRealityFields(dl *core.XrayXHTTPDownloadConfig) error {
	if err := topology.ValidateRealityPublicKey(dl.RealityPublicKey, "xhttp_download.reality_public_key"); err != nil {
		return err
	}
	if err := topology.ValidateShortID(dl.RealityShortID); err != nil {
		return err
	}
	if dl.RealitySpiderX != "" {
		spx, err := topology.NormalizeSpiderX(dl.RealitySpiderX)
		if err != nil {
			return err
		}
		dl.RealitySpiderX = spx
	}
	return nil
}

func validateXHTTPDownloadTargetFields(dl *core.XrayXHTTPDownloadConfig) error {
	if dl.Security != "" || dl.TargetMode == topology.XHTTPDownloadTargetExplicit {
		sec, err := topology.NormalizeXHTTPDownloadSecurity(dl.Security)
		if err != nil {
			return err
		}
		dl.Security = sec
	}
	if dl.TargetMode == topology.XHTTPDownloadTargetNode {
		if dl.NodeID <= 0 {
			return fmt.Errorf("core: xhttp_download.node_id must be positive when target_mode is %q", topology.XHTTPDownloadTargetNode)
		}
		if strings.TrimSpace(dl.Address) != "" {
			return fmt.Errorf("core: xhttp_download.address must be empty when target_mode is %q", topology.XHTTPDownloadTargetNode)
		}
		return nil
	}
	if dl.NodeID != 0 {
		return fmt.Errorf("core: xhttp_download.node_id must be omitted when target_mode is %q", topology.XHTTPDownloadTargetExplicit)
	}
	addr, isIP, err := topology.ValidatePublicEndpointAddress(dl.Address, "xhttp_download.address")
	if err != nil {
		return err
	}
	dl.Address = addr
	if dl.Security == topology.SecurityModeTLS && isIP && dl.SNI == "" && dl.XHTTPHost == "" {
		return fmt.Errorf("core: xhttp_download tls mode with IP address %q requires sni or xhttp_host", addr)
	}
	return nil
}

func collectManagedWGTransitListens(managed *xraywire.Config) map[string]string {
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
		if listen != "" && topology.ValidateWGIP(listen) == nil {
			allowed[tag] = listen
		}
	}
	return allowed
}

func validateXrayLogSection(obj map[string]any, sentinel error) error {
	logMap, err := lookupXrayMap(obj, "log", "log", sentinel)
	if err != nil || logMap == nil {
		return err
	}
	for _, field := range []string{"access", "error"} {
		s, exists, err := lookupXrayString(logMap, field, "log."+field, sentinel)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || strings.EqualFold(trimmed, "none") {
			continue
		}
		if err := core.ValidateCoreLogFilePath(s, "log."+field, sentinel); err != nil {
			return err
		}
	}
	return nil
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
	isPlaintext := sec == topology.SecurityModeNone || (requireExplicitSecurity && sec != topology.SecurityModeTLS && sec != topology.SecurityModeReality)
	if !isPlaintext {
		return nil
	}
	listen, _ := inb["listen"].(string)
	trimmedListen := strings.TrimSpace(listen)
	if trimmedListen == "127.0.0.1" || trimmedListen == "::1" {
		return nil
	}
	if allowedWGListen != nil {
		if expectedIP, ok := allowedWGListen[normTag]; ok && expectedIP != "" && trimmedListen == expectedIP && topology.ValidateWGIP(trimmedListen) == nil {
			return nil
		}
	}
	return fmt.Errorf("%w: plaintext VLESS inbound %q (security: %q) must bind strictly to loopback (127.0.0.1 or ::1)", sentinel, tag, topology.SecurityModeNone)
}

func validateNonLoopbackDangerousXrayInbound(inb map[string]any, sentinel error) error {
	proto := strings.ToLower(strings.TrimSpace(core.StrVal(inb["protocol"])))
	switch proto {
	case "dokodemo-door", "socks", "http":
	default:
		return nil
	}
	listen := strings.TrimSpace(core.StrVal(inb["listen"]))
	if listen != "127.0.0.1" && listen != "::1" {
		return fmt.Errorf("%w: %s inbound %q must bind strictly to loopback (127.0.0.1 or ::1)", sentinel, proto, core.StrVal(inb["tag"]))
	}
	return nil
}

func lookupXrayMap(m map[string]any, key, fieldDesc string, sentinel error) (map[string]any, error) {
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

func lookupXraySlice(m map[string]any, key, fieldDesc string, sentinel error) ([]any, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists || val == nil {
		return nil, nil
	}
	list, ok := val.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be an array", sentinel, fieldDesc)
	}
	return list, nil
}

func lookupXrayString(m map[string]any, key, fieldDesc string, sentinel error) (string, bool, error) {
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

func validateXrayInboundTLSCertPaths(inb map[string]any, sentinel error) error {
	ss, err := lookupXrayMap(inb, "streamSettings", "inbound.streamSettings", sentinel)
	if err != nil || ss == nil {
		return err
	}
	tlsSettings, err := lookupXrayMap(ss, "tlsSettings", "inbound.streamSettings.tlsSettings", sentinel)
	if err != nil || tlsSettings == nil {
		return err
	}
	certs, err := lookupXraySlice(tlsSettings, "certificates", "tlsSettings.certificates", sentinel)
	if err != nil {
		return err
	}
	for _, rawCert := range certs {
		cm, ok := rawCert.(map[string]any)
		if !ok || cm == nil {
			continue
		}
		certFile, _, err := lookupXrayString(cm, "certificateFile", "certificateFile", sentinel)
		if err != nil {
			return err
		}
		if certFile != "" {
			if err := topology.ValidateLocalFilePath(certFile, "certificateFile"); err != nil {
				return fmt.Errorf("%w: %w", sentinel, err)
			}
		}
		keyFile, _, err := lookupXrayString(cm, "keyFile", "keyFile", sentinel)
		if err != nil {
			return err
		}
		if keyFile != "" {
			if err := topology.ValidateLocalFilePath(keyFile, "keyFile"); err != nil {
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
	pingMap, err := lookupXrayMap(burstMap, "pingConfig", "burstObservatory.pingConfig", sentinel)
	if err != nil || pingMap == nil {
		return err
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
	val, exists, err := topology.LookupCaseInsensitiveField(pingMap, field)
	if err != nil {
		return fmt.Errorf("%w: burstObservatory.pingConfig.%s: %w", sentinel, field, err)
	}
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

func validateXrayTemplateTopLevelKeys(tmplObj map[string]any) error {
	for key := range tmplObj {
		if _, allowed := allowedXrayTemplateTopLevelKeys[key]; !allowed {
			return fmt.Errorf("%w: top-level key %q is not allowed in template mode", core.ErrInvalidTemplate, key)
		}
	}
	return nil
}

func validateXrayTemplateObjectSections(tmplObj map[string]any) error {
	statsVal, hasStats, err := topology.LookupCaseInsensitiveField(tmplObj, "stats")
	if err != nil {
		return fmt.Errorf("%w: stats: %w", core.ErrInvalidTemplate, err)
	}
	if hasStats {
		if _, ok := statsVal.(map[string]any); !ok {
			return fmt.Errorf("%w: stats must be a JSON object", core.ErrInvalidTemplate)
		}
	}
	policyMap, err := lookupXrayMap(tmplObj, "policy", "policy", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if policyMap != nil {
		return validateXrayTemplatePolicySection(policyMap)
	}
	return nil
}

var (
	requiredPolicySystemStatsFlags = []string{
		"statsInboundUplink",
		"statsInboundDownlink",
		"statsOutboundUplink",
		"statsOutboundDownlink",
	}
	requiredPolicyLevelStatsFlags = []string{
		"statsUserUplink",
		"statsUserDownlink",
		"statsUserOnline",
	}
)

func validateXrayTemplatePolicySection(policyMap map[string]any) error {
	sysMap, err := lookupXrayMap(policyMap, "system", "policy.system", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if sysMap != nil {
		if err := requireTruePolicyStatsFlags(sysMap, requiredPolicySystemStatsFlags, "policy.system"); err != nil {
			return err
		}
	}
	levelsMap, err := lookupXrayMap(policyMap, "levels", "policy.levels", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	for lvl, raw := range levelsMap {
		if raw == nil {
			continue
		}
		lvlMap, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: policy.levels[%q] must be a JSON object", core.ErrInvalidTemplate, lvl)
		}
		if err := requireTruePolicyStatsFlags(lvlMap, requiredPolicyLevelStatsFlags, "policy.levels["+lvl+"]"); err != nil {
			return err
		}
	}
	return nil
}

func requireTruePolicyStatsFlags(obj map[string]any, flags []string, prefix string) error {
	for _, flag := range flags {
		val, exists, err := topology.LookupCaseInsensitiveField(obj, flag)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", core.ErrInvalidTemplate, prefix, err)
		}
		if !exists {
			continue
		}
		b, ok := val.(bool)
		if !ok || !b {
			return fmt.Errorf("%w: %s.%s cannot be disabled in template mode", core.ErrInvalidTemplate, prefix, flag)
		}
	}
	return nil
}

func validateXrayTemplateDNSSection(tmplObj map[string]any) error {
	dnsMap, err := lookupXrayMap(tmplObj, "dns", "dns", core.ErrInvalidTemplate)
	if err != nil || dnsMap == nil {
		return err
	}
	hostsMap, err := lookupXrayMap(dnsMap, "hosts", "dns.hosts", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	for host, target := range hostsMap {
		if err := validateTemplateDNSHostTarget(host, target); err != nil {
			return err
		}
	}
	serversList, err := lookupXraySlice(dnsMap, "servers", "dns.servers", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	for _, item := range serversList {
		if err := validateTemplateDNSServerEntry(item); err != nil {
			return err
		}
	}
	return nil
}

func validateTemplateDNSServerEntry(item any) error {
	switch v := item.(type) {
	case string:
		return validateTemplateDNSServerAddress(v)
	case map[string]any:
		addr, exists, err := lookupXrayString(v, "address", "dns.servers.address", core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		if !exists || strings.TrimSpace(addr) == "" {
			return fmt.Errorf("%w: dns.servers object entries must specify a non-empty string address", core.ErrInvalidTemplate)
		}
		return validateTemplateDNSServerAddress(addr)
	default:
		return fmt.Errorf("%w: dns.servers entries must be strings or JSON objects", core.ErrInvalidTemplate)
	}
}

func validateTemplateDNSServerAddress(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || topology.ContainsAnyControl(trimmed) {
		return fmt.Errorf("%w: dns.servers entry must be a non-empty valid address", core.ErrInvalidTemplate)
	}
	lower := strings.ToLower(trimmed)
	if lower == "localhost" || lower == "fakedns" || lower == "fakedns+others" {
		return fmt.Errorf("%w: dns.servers entry %q is not allowed in template mode", core.ErrInvalidTemplate, raw)
	}
	host, err := extractDNSServerHost(trimmed, raw)
	if err != nil {
		return err
	}
	if _, _, err := topology.ValidatePublicEndpointAddress(host, "dns.servers"); err != nil {
		return fmt.Errorf("%w: %w", core.ErrInvalidTemplate, err)
	}
	return nil
}

func extractDNSServerHost(trimmed, raw string) (string, error) {
	if strings.Contains(trimmed, "://") {
		return validateDNSServerURL(trimmed, raw)
	}
	if _, err := netip.ParseAddr(trimmed); err == nil {
		return trimmed, nil
	}
	if h, portStr, splitErr := net.SplitHostPort(trimmed); splitErr == nil {
		if err := validateDNSServerPort(portStr, raw); err != nil {
			return "", err
		}
		return h, nil
	}
	return trimmed, nil
}

func validateDNSServerURL(trimmed, raw string) (string, error) {
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("%w: invalid dns.servers URL %q", core.ErrInvalidTemplate, raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "https+local", "tcp", "tcp+local", "quic", "quic+local", "tls", "udp":
	default:
		return "", fmt.Errorf("%w: unsupported dns.servers scheme %q", core.ErrInvalidTemplate, u.Scheme)
	}
	if portStr := u.Port(); portStr != "" {
		if err := validateDNSServerPort(portStr, raw); err != nil {
			return "", err
		}
	}
	return u.Hostname(), nil
}

func validateDNSServerPort(portStr, raw string) error {
	port, perr := strconv.Atoi(portStr)
	if perr != nil || port < 1 || port > 65535 {
		return fmt.Errorf("%w: invalid dns.servers port in %q", core.ErrInvalidTemplate, raw)
	}
	return nil
}

func validateTemplateDNSHostTarget(host string, target any) error {
	switch v := target.(type) {
	case string:
		if _, _, err := topology.ValidatePublicEndpointAddress(v, "dns.hosts["+host+"]"); err != nil {
			return fmt.Errorf("%w: %w", core.ErrInvalidTemplate, err)
		}
	case []any:
		for _, elem := range v {
			s, ok := elem.(string)
			if !ok {
				return fmt.Errorf("%w: dns.hosts[%q] entries must be strings", core.ErrInvalidTemplate, host)
			}
			if _, _, err := topology.ValidatePublicEndpointAddress(s, "dns.hosts["+host+"]"); err != nil {
				return fmt.Errorf("%w: %w", core.ErrInvalidTemplate, err)
			}
		}
	default:
		return fmt.Errorf("%w: dns.hosts[%q] must be a string or string array", core.ErrInvalidTemplate, host)
	}
	return nil
}

func validateTemplateInboundProtocol(m map[string]any, managedInb xraywire.InboundConfig, isManaged bool) error {
	proto := strings.ToLower(strings.TrimSpace(core.StrVal(m["protocol"])))
	if isManaged {
		expected := strings.ToLower(strings.TrimSpace(managedInb.Protocol))
		if proto != "" && expected != "" && proto != expected {
			return fmt.Errorf("%w: template cannot change protocol of managed inbound %q from %q to %q", core.ErrInvalidTemplate, managedInb.Tag, expected, proto)
		}
		return nil
	}
	if proto != topology.ClientProtocolVLESS {
		return fmt.Errorf("%w: template inbound %q protocol %q is not allowed (only %q permitted in template mode)", core.ErrInvalidTemplate, core.StrVal(m["tag"]), proto, topology.ClientProtocolVLESS)
	}
	return nil
}

func validateTemplateOutbounds(tmplObj map[string]any) error {
	obsVal, hasObs := tmplObj["outbounds"]
	if !hasObs || obsVal == nil {
		return nil
	}
	obsList, ok := obsVal.([]any)
	if !ok {
		return fmt.Errorf("%w: outbounds must be an array", core.ErrInvalidTemplate)
	}
	for _, raw := range obsList {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return fmt.Errorf("%w: outbounds entries must be JSON objects", core.ErrInvalidTemplate)
		}
		if err := validateSingleTemplateOutbound(m); err != nil {
			return err
		}
	}
	return nil
}

func validateSingleTemplateOutbound(m map[string]any) error {
	rawTag, _, err := lookupXrayString(m, "tag", "outbounds.tag", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	tag := strings.TrimSpace(rawTag)
	if tag == "" {
		return fmt.Errorf("%w: outbound entries must have a non-empty tag", core.ErrInvalidTemplate)
	}
	rawProto, _, err := lookupXrayString(m, "protocol", "outbounds.protocol", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	proto := strings.ToLower(strings.TrimSpace(rawProto))
	switch proto {
	case "freedom":
		if err := validateFreedomOutboundSettings(m, tag); err != nil {
			return err
		}
	case "blackhole":
	case "dns":
		if err := validateDNSOutboundSettings(m, tag); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: template outbound %q protocol %q is not allowed (allowed: freedom, blackhole, dns)", core.ErrInvalidTemplate, tag, proto)
	}
	return forbidTemplateOutboundTLSFiles(m, tag)
}

func validateFreedomOutboundSettings(m map[string]any, tag string) error {
	st, err := lookupXrayMap(m, "settings", "outbounds.settings", core.ErrInvalidTemplate)
	if err != nil || st == nil {
		return err
	}
	redir, _, err := lookupXrayString(st, "redirect", "outbounds.settings.redirect", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if strings.TrimSpace(redir) != "" {
		return fmt.Errorf("%w: template freedom outbound %q must not set settings.redirect", core.ErrInvalidTemplate, tag)
	}
	return nil
}

func validateDNSOutboundSettings(m map[string]any, tag string) error {
	st, err := lookupXrayMap(m, "settings", "outbounds.settings", core.ErrInvalidTemplate)
	if err != nil || st == nil {
		return err
	}
	addr, _, err := lookupXrayString(st, "address", "outbounds.settings.address", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if trimmed := strings.TrimSpace(addr); trimmed != "" {
		if _, _, err := topology.ValidatePublicEndpointAddress(trimmed, "outbounds.settings.address"); err != nil {
			return fmt.Errorf("%w: outbound %q: %w", core.ErrInvalidTemplate, tag, err)
		}
	}
	return nil
}

func forbidTemplateOutboundTLSFiles(ob map[string]any, tag string) error {
	ss, err := lookupXrayMap(ob, "streamSettings", "outbounds.streamSettings", core.ErrInvalidTemplate)
	if err != nil || ss == nil {
		return err
	}
	tlsSettings, err := lookupXrayMap(ss, "tlsSettings", "outbounds.streamSettings.tlsSettings", core.ErrInvalidTemplate)
	if err != nil || tlsSettings == nil {
		return err
	}
	certs, err := lookupXraySlice(tlsSettings, "certificates", "outbounds.streamSettings.tlsSettings.certificates", core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	for _, rawCert := range certs {
		cm, ok := rawCert.(map[string]any)
		if !ok || cm == nil {
			continue
		}
		certFile, _, err := lookupXrayString(cm, "certificateFile", "certificateFile", core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		keyFile, _, err := lookupXrayString(cm, "keyFile", "keyFile", core.ErrInvalidTemplate)
		if err != nil {
			return err
		}
		if certFile != "" || keyFile != "" {
			return fmt.Errorf("%w: template outbound %q must not specify TLS certificateFile or keyFile", core.ErrInvalidTemplate, tag)
		}
	}
	return nil
}
