package xray

import (
	"fmt"
	"strings"
)

func validateSingboxTransitInbounds(cfg *SingboxCoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		cfg.TransitInbounds = nil
		return nil
	}
	if len(cfg.TransitInbounds) > MaxTransitInboundsPerNode {
		return fmt.Errorf("xray: singbox transit_inbounds may define at most %d entries (got %d)", MaxTransitInboundsPerNode, len(cfg.TransitInbounds))
	}
	seenTags := make(map[string]struct{}, len(cfg.TransitInbounds))
	seenPorts := make(map[int]string, len(cfg.TransitInbounds))
	transitPort := cfg.EffectiveTransitPort()

	for i := range cfg.TransitInbounds {
		tin := &cfg.TransitInbounds[i]
		if err := normalizeAndValidateSingboxTransitInbound(tin, i, transitPort); err != nil {
			return err
		}
		if _, dup := seenTags[tin.Tag]; dup {
			return fmt.Errorf("xray: duplicate singbox transit_inbounds tag %q", tin.Tag)
		}
		seenTags[tin.Tag] = struct{}{}
		if prev, dup := seenPorts[tin.Port]; dup {
			return fmt.Errorf("xray: singbox transit_inbounds %q and %q share port %d", prev, tin.Tag, tin.Port)
		}
		seenPorts[tin.Port] = tin.Tag
	}
	return validateSingboxTransitInboundCrossCollisions(cfg, transitPort, seenPorts)
}

func normalizeSingboxTransitProtocol(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ClientProtocolVLESS:
		return ClientProtocolVLESS, nil
	case ClientProtocolAnyTLS:
		return ClientProtocolAnyTLS, nil
	default:
		return "", fmt.Errorf("unsupported transit protocol %q (allowed: vless, anytls)", raw)
	}
}

func normalizeAndValidateSingboxTransitInbound(tin *SingboxTransitInboundConfig, idx, primaryTransitPort int) error {
	tag, err := ValidateTransitInboundTag(tin.Tag)
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbounds[%d]: %w", idx, err)
	}
	tin.Tag = tag
	tin.Label = strings.TrimSpace(tin.Label)
	if len(tin.Label) > 64 || containsAnyControl(tin.Label) {
		return fmt.Errorf("xray: singbox transit_inbound %q has invalid label", tin.Tag)
	}
	if err := validateSingboxTransitPort(tin.Tag, tin.Port, primaryTransitPort); err != nil {
		return err
	}
	proto, err := normalizeSingboxTransitProtocol(tin.Protocol)
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
	}
	tin.Protocol = proto
	if err := normalizeAndValidateSingboxTransitMode(tin, proto); err != nil {
		return err
	}
	if err := validateSingboxTransitInboundSecurity(tin, tin.SecurityMode); err != nil {
		return err
	}
	return validateSingboxTransitInboundProtocolFields(tin)
}

func normalizeAndValidateSingboxTransitMode(tin *SingboxTransitInboundConfig, proto string) error {
	if proto == ClientProtocolAnyTLS {
		if strings.TrimSpace(tin.Transport) != "" {
			return fmt.Errorf("xray: singbox transit_inbound %q transport must be empty for protocol %q", tin.Tag, ClientProtocolAnyTLS)
		}
		sec, err := normalizeSingboxInboundSecurityMode(proto, tin.SecurityMode)
		if err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.SecurityMode = sec
		tin.Transport = ""
		return nil
	}
	tr, err := NormalizeSingboxTransitTransport(tin.EffectiveTransport())
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
	}
	tin.Transport = tr
	sec, err := NormalizeSecurityMode(tin.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
	}
	tin.SecurityMode = sec
	if sec == SecurityModeNone && tr == TransitTransportVision {
		return fmt.Errorf("xray: singbox transit_inbound %q transport %q is incompatible with security_mode %q", tin.Tag, TransitTransportVision, SecurityModeNone)
	}
	return nil
}

func validateSingboxTransitPort(tag string, port, primaryTransitPort int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("xray: singbox transit_inbound %q has invalid port %d", tag, port)
	}
	if port == DefaultAPIPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with v2ray_api port (%d)", tag, port, DefaultAPIPort)
	}
	if port == DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with clash_api port (%d)", tag, port, DefaultSingboxClashAPIPort)
	}
	if port == primaryTransitPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with primary transit_port (%d)", tag, port, primaryTransitPort)
	}
	return nil
}

func validateSingboxTransitInboundSecurity(tin *SingboxTransitInboundConfig, sec string) error {
	tmp := &SingboxInboundConfig{
		Tag:               tin.Tag,
		Protocol:          tin.EffectiveProtocol(),
		SecurityMode:      sec,
		TLSCertSource:     tin.TLSCertSource,
		TLSACMEChallenge:  tin.TLSACMEChallenge,
		TLSCertFile:       tin.TLSCertFile,
		TLSKeyFile:        tin.TLSKeyFile,
		TLSSNI:            tin.TLSSNI,
		TLSALPN:           tin.TLSALPN,
		RealityMode:       tin.RealityMode,
		RealitySNI:        tin.RealitySNI,
		RealityDest:       tin.RealityDest,
		CoverTLSPort:      tin.CoverTLSPort,
		ShortIDs:          tin.ShortIDs,
		ClientFingerprint: tin.ClientFingerprint,
		CDNHost:           tin.CDNHost,
		CDNPort:           tin.CDNPort,
	}
	if err := validateSingboxInboundTLSSettings(tmp, sec, "transit_inbound"); err != nil {
		return err
	}
	if err := validateSingboxInboundRealitySettings(tmp, sec, "transit_inbound"); err != nil {
		return err
	}
	if err := validateSingboxInboundCDN(tmp, "transit_inbound"); err != nil {
		return err
	}
	tin.TLSCertSource = tmp.TLSCertSource
	tin.TLSACMEChallenge = tmp.TLSACMEChallenge
	tin.TLSSNI = tmp.TLSSNI
	tin.TLSALPN = tmp.TLSALPN
	tin.RealitySNI = tmp.RealitySNI
	tin.RealityDest = tmp.RealityDest
	tin.ClientFingerprint = tmp.ClientFingerprint
	tin.CDNHost = tmp.CDNHost

	if tin.NoneListenAddr != "" && sec != SecurityModeNone {
		return fmt.Errorf("xray: singbox transit_inbound %q none_listen_addr is only allowed with security_mode %q", tin.Tag, SecurityModeNone)
	}
	if tin.NoneListenAddr != "" || sec == SecurityModeNone {
		listen, err := NormalizeNoneListenAddr(tin.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.NoneListenAddr = listen
	}
	return nil
}

func validateSingboxTransitInboundProtocolFields(tin *SingboxTransitInboundConfig) error {
	if tin.EffectiveProtocol() == ClientProtocolAnyTLS {
		if tin.WSPath != "" || tin.WSHost != "" || tin.GRPCServiceName != "" {
			return fmt.Errorf("xray: singbox transit_inbound %q vless transport fields (ws_path, ws_host, grpc_service_name) are not valid for protocol %q", tin.Tag, ClientProtocolAnyTLS)
		}
		return validateSingboxAnyTLSParams(
			"transit_inbound",
			tin.Tag,
			&tin.PaddingScheme,
			&tin.IdleSessionCheckInterval,
			&tin.IdleSessionTimeout,
			tin.MinIdleSession,
		)
	}
	if hasSingboxAnyTLSParams(tin.PaddingScheme, tin.IdleSessionCheckInterval, tin.IdleSessionTimeout, tin.MinIdleSession) {
		return fmt.Errorf("xray: singbox transit_inbound %q anytls fields are only valid for protocol %q", tin.Tag, ClientProtocolAnyTLS)
	}
	return validateSingboxTransitInboundTransportFields(tin)
}

func validateSingboxTransitInboundTransportFields(tin *SingboxTransitInboundConfig) error {
	if tin.WSPath != "" {
		if err := ValidateXHTTPPath(tin.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
	}
	if tin.WSHost != "" {
		if err := ValidateHTTPHostHeader(tin.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.WSHost = strings.ToLower(strings.TrimSpace(tin.WSHost))
	}
	if tin.GRPCServiceName != "" {
		svc := strings.TrimSpace(tin.GRPCServiceName)
		if containsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: singbox transit_inbound %q invalid grpc_service_name", tin.Tag)
		}
		tin.GRPCServiceName = svc
	}
	return nil
}

func validateSingboxTransitInboundCrossCollisions(cfg *SingboxCoreConfig, transitPort int, transitPorts map[int]string) error {
	enabledTCPClientPorts, activeClientCoverPorts := collectSingboxClientCollisionPorts(cfg)
	for _, tin := range cfg.TransitInbounds {
		if tin.EffectiveEnabled() {
			if ciTag, hit := enabledTCPClientPorts[tin.Port]; hit {
				return fmt.Errorf("xray: singbox transit_inbound %q tcp port %d collides with client_inbound %q", tin.Tag, tin.Port, ciTag)
			}
			if ciTag, hit := activeClientCoverPorts[tin.Port]; hit {
				return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with client_inbound %q cover_tls_port", tin.Tag, tin.Port, ciTag)
			}
		}
		if err := validateSingboxTransitCoverPort(tin, transitPort, transitPorts, enabledTCPClientPorts); err != nil {
			return err
		}
	}
	return nil
}

func collectSingboxClientCollisionPorts(cfg *SingboxCoreConfig) (map[int]string, map[int]string) {
	enabledTCPClientPorts := make(map[int]string, max(1, len(cfg.ClientInbounds)))
	activeClientCoverPorts := make(map[int]string)
	if len(cfg.ClientInbounds) == 0 {
		enabledTCPClientPorts[DefaultPublicPort] = "default"
		return enabledTCPClientPorts, activeClientCoverPorts
	}
	for _, ci := range cfg.ClientInbounds {
		if !ci.EffectiveEnabled() {
			continue
		}
		if SingboxInboundNetwork(ci.Protocol) == "tcp" {
			enabledTCPClientPorts[ci.Port] = ci.Tag
		}
		if ci.SecurityMode == SecurityModeReality && ci.CoverTLSPort > 0 && (ci.RealityMode == "" || ci.RealityMode == RealityModeSelfSteal) {
			activeClientCoverPorts[ci.CoverTLSPort] = ci.Tag
		}
	}
	return enabledTCPClientPorts, activeClientCoverPorts
}

func validateSingboxTransitCoverPort(
	tin SingboxTransitInboundConfig,
	transitPort int,
	transitPorts, enabledTCPClientPorts map[int]string,
) error {
	if tin.SecurityMode != SecurityModeReality || tin.CoverTLSPort == 0 {
		return nil
	}
	if tin.RealityMode != "" && tin.RealityMode != RealityModeSelfSteal {
		return nil
	}
	cPort := tin.CoverTLSPort
	if cPort == transitPort {
		return fmt.Errorf("xray: singbox transit_inbound %q cover_tls_port %d collides with transit_port (%d)", tin.Tag, cPort, transitPort)
	}
	if owner, hit := transitPorts[cPort]; hit {
		return fmt.Errorf("xray: singbox transit_inbound %q cover_tls_port %d collides with transit_inbound %q", tin.Tag, cPort, owner)
	}
	if owner, hit := enabledTCPClientPorts[cPort]; hit {
		return fmt.Errorf("xray: singbox transit_inbound %q cover_tls_port %d collides with client_inbound %q", tin.Tag, cPort, owner)
	}
	return nil
}
