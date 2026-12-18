package core

import (
	"fmt"
	"strings"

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
	if cfg.SecurityMode == xray.SecurityModeNone && cfg.ClientTransport == xray.ClientTransportVision {
		return fmt.Errorf("core: client_transport %q is incompatible with security_mode %q", xray.ClientTransportVision, xray.SecurityModeNone)
	}
	if cfg.XHTTPDownload != nil && cfg.XHTTPDownload.Enabled && cfg.ClientTransport != xray.ClientTransportXHTTP {
		return fmt.Errorf("core: xhttp_download requires client_transport %q (got %q)", xray.ClientTransportXHTTP, cfg.ClientTransport)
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
	if secMode == xray.SecurityModeTLS && certSrc == xray.TLSCertSourceCustom {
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
	if secMode == xray.SecurityModeNone && cfg.ClientTransport == xray.ClientTransportVision {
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

func validateXrayCoreXHTTPDownload(cfg *XrayCoreConfig) error {
	dl := cfg.XHTTPDownload
	if dl == nil || !dl.Enabled {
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

func validatePlaintextVLESSInboundLoopback(inb map[string]any, requireExplicitSecurity bool, sentinel error) error {
	proto, _ := inb["protocol"].(string)
	if !strings.EqualFold(strings.TrimSpace(proto), "vless") {
		return nil
	}
	tag, _ := inb["tag"].(string)
	if strings.EqualFold(strings.TrimSpace(tag), "transit-wg") || strings.EqualFold(strings.TrimSpace(tag), "transit-wg-tcp") {
		return nil
	}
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
	if trimmedListen != "127.0.0.1" && trimmedListen != "::1" {
		return fmt.Errorf("%w: plaintext VLESS inbound %q (security: %q) must bind strictly to loopback (127.0.0.1 or ::1)", sentinel, tag, xray.SecurityModeNone)
	}
	return nil
}
