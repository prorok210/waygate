package singbox

import (
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

func validateSingboxTransitInbounds(cfg *CoreConfig) error {
	if len(cfg.TransitInbounds) == 0 {
		cfg.TransitInbounds = nil
		return nil
	}
	if len(cfg.TransitInbounds) > topology.MaxTransitInboundsPerNode {
		return fmt.Errorf("xray: singbox transit_inbounds may define at most %d entries (got %d)", topology.MaxTransitInboundsPerNode, len(cfg.TransitInbounds))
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
	case "", topology.ClientProtocolVLESS:
		return topology.ClientProtocolVLESS, nil
	case topology.ClientProtocolAnyTLS:
		return topology.ClientProtocolAnyTLS, nil
	case topology.ClientProtocolHysteria2:
		return topology.ClientProtocolHysteria2, nil
	default:
		return "", fmt.Errorf("unsupported transit protocol %q (allowed: vless, anytls, hysteria2)", raw)
	}
}

func normalizeAndValidateSingboxTransitInbound(tin *TransitInboundConfig, idx, primaryTransitPort int) error {
	tag, err := topology.ValidateTransitInboundTag(tin.Tag)
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbounds[%d]: %w", idx, err)
	}
	tin.Tag = tag
	tin.Label = strings.TrimSpace(tin.Label)
	if len(tin.Label) > 64 || topology.ContainsAnyControl(tin.Label) {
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

func normalizeAndValidateSingboxTransitMode(tin *TransitInboundConfig, proto string) error {
	if proto == topology.ClientProtocolAnyTLS || proto == topology.ClientProtocolHysteria2 {
		if strings.TrimSpace(tin.Transport) != "" {
			return fmt.Errorf("xray: singbox transit_inbound %q transport must be empty for protocol %q", tin.Tag, proto)
		}
		sec, err := normalizeSingboxInboundSecurityMode(proto, tin.SecurityMode)
		if err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.SecurityMode = sec
		tin.Transport = ""
		return nil
	}
	tr, err := topology.NormalizeSingboxTransitTransport(tin.EffectiveTransport())
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
	}
	tin.Transport = tr
	sec, err := topology.NormalizeSecurityMode(tin.SecurityMode)
	if err != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
	}
	tin.SecurityMode = sec
	if sec == topology.SecurityModeNone && tr == topology.TransitTransportVision {
		return fmt.Errorf("xray: singbox transit_inbound %q transport %q is incompatible with security_mode %q", tin.Tag, topology.TransitTransportVision, topology.SecurityModeNone)
	}
	return nil
}

func validateSingboxTransitPort(tag string, port, primaryTransitPort int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("xray: singbox transit_inbound %q has invalid port %d", tag, port)
	}
	if port == topology.DefaultAPIPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with v2ray_api port (%d)", tag, port, topology.DefaultAPIPort)
	}
	if port == topology.DefaultSingboxClashAPIPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with clash_api port (%d)", tag, port, topology.DefaultSingboxClashAPIPort)
	}
	if port == primaryTransitPort {
		return fmt.Errorf("xray: singbox transit_inbound %q port %d collides with primary transit_port (%d)", tag, port, primaryTransitPort)
	}
	return nil
}

func validateSingboxTransitInboundSecurity(tin *TransitInboundConfig, sec string) error {
	tmp := &InboundConfig{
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

	if tin.NoneListenAddr != "" && sec != topology.SecurityModeNone {
		return fmt.Errorf("xray: singbox transit_inbound %q none_listen_addr is only allowed with security_mode %q", tin.Tag, topology.SecurityModeNone)
	}
	if tin.NoneListenAddr != "" || sec == topology.SecurityModeNone {
		listen, err := topology.NormalizeNoneListenAddr(tin.NoneListenAddr)
		if err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.NoneListenAddr = listen
	}
	return nil
}

func validateSingboxTransitInboundProtocolFields(tin *TransitInboundConfig) error {
	proto := tin.EffectiveProtocol()
	if proto != topology.ClientProtocolHysteria2 && hasSingboxTransitHysteria2Params(tin) {
		return fmt.Errorf("xray: singbox transit_inbound %q hysteria2 fields (obfs, obfs_password, up_mbps, down_mbps) are only valid for protocol %q", tin.Tag, topology.ClientProtocolHysteria2)
	}
	if proto == topology.ClientProtocolAnyTLS {
		if tin.WSPath != "" || tin.WSHost != "" || tin.GRPCServiceName != "" {
			return fmt.Errorf("xray: singbox transit_inbound %q vless transport fields (ws_path, ws_host, grpc_service_name) are not valid for protocol %q", tin.Tag, topology.ClientProtocolAnyTLS)
		}
		if err := validateSingboxAnyTLSFallback("transit_inbound", tin.Tag, tin.Port, tin.Fallback); err != nil {
			return err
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
	if hasSingboxAnyTLSParams(tin.PaddingScheme, tin.IdleSessionCheckInterval, tin.IdleSessionTimeout, tin.MinIdleSession) || tin.Fallback != nil {
		return fmt.Errorf("xray: singbox transit_inbound %q anytls fields are only valid for protocol %q", tin.Tag, topology.ClientProtocolAnyTLS)
	}
	if proto == topology.ClientProtocolHysteria2 {
		return validateSingboxTransitHysteria2Fields(tin)
	}
	return validateSingboxTransitInboundTransportFields(tin)
}

func hasSingboxTransitHysteria2Params(tin *TransitInboundConfig) bool {
	return strings.TrimSpace(tin.Obfs) != "" ||
		strings.TrimSpace(tin.ObfsPassword) != "" ||
		tin.UpMbps != 0 ||
		tin.DownMbps != 0
}

func validateSingboxTransitHysteria2Fields(tin *TransitInboundConfig) error {
	if tin.WSPath != "" || tin.WSHost != "" || tin.GRPCServiceName != "" {
		return fmt.Errorf("xray: singbox transit_inbound %q vless transport fields are not valid for protocol %q", tin.Tag, topology.ClientProtocolHysteria2)
	}
	tmp := &InboundConfig{
		Tag:          tin.Tag,
		Protocol:     topology.ClientProtocolHysteria2,
		Obfs:         tin.Obfs,
		ObfsPassword: tin.ObfsPassword,
		UpMbps:       tin.UpMbps,
		DownMbps:     tin.DownMbps,
	}
	if err := validateSingboxHysteria2Obfs(tmp); err != nil {
		return err
	}
	tin.Obfs = tmp.Obfs
	if tin.UpMbps < 0 || tin.UpMbps > maxSingboxBandwidthMbps {
		return fmt.Errorf("xray: singbox transit_inbound %q invalid up_mbps %d", tin.Tag, tin.UpMbps)
	}
	if tin.DownMbps < 0 || tin.DownMbps > maxSingboxBandwidthMbps {
		return fmt.Errorf("xray: singbox transit_inbound %q invalid down_mbps %d", tin.Tag, tin.DownMbps)
	}
	return nil
}

func validateSingboxTransitInboundTransportFields(tin *TransitInboundConfig) error {
	if tin.WSPath != "" {
		if err := topology.ValidateXHTTPPath(tin.WSPath, "ws_path"); err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
	}
	if tin.WSHost != "" {
		if err := topology.ValidateHTTPHostHeader(tin.WSHost, "ws_host"); err != nil {
			return fmt.Errorf("xray: singbox transit_inbound %q: %w", tin.Tag, err)
		}
		tin.WSHost = strings.ToLower(strings.TrimSpace(tin.WSHost))
	}
	if tin.GRPCServiceName != "" {
		svc := strings.TrimSpace(tin.GRPCServiceName)
		if topology.ContainsAnyControl(svc) || strings.ContainsAny(svc, " \t") || len(svc) > 256 {
			return fmt.Errorf("xray: singbox transit_inbound %q invalid grpc_service_name", tin.Tag)
		}
		tin.GRPCServiceName = svc
	}
	return nil
}

func validateSingboxTransitInboundCrossCollisions(cfg *CoreConfig, transitPort int, transitPorts map[int]string) error {
	enabledTCPClientPorts, enabledUDPClientPorts, activeClientCoverPorts := collectSingboxClientCollisionPorts(cfg)
	for _, tin := range cfg.TransitInbounds {
		if tin.EffectiveEnabled() {
			netProto := InboundNetwork(tin.EffectiveProtocol())
			clientPorts := enabledTCPClientPorts
			if netProto == "udp" {
				clientPorts = enabledUDPClientPorts
			}
			if ciTag, hit := clientPorts[tin.Port]; hit {
				return fmt.Errorf("singbox: transit_inbound %q %s port %d collides with client_inbound %q", tin.Tag, netProto, tin.Port, ciTag)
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

func collectSingboxClientCollisionPorts(cfg *CoreConfig) (map[int]string, map[int]string, map[int]string) {
	enabledTCPClientPorts := make(map[int]string, max(1, len(cfg.ClientInbounds)))
	enabledUDPClientPorts := make(map[int]string)
	activeClientCoverPorts := make(map[int]string)
	if len(cfg.ClientInbounds) == 0 {
		enabledTCPClientPorts[topology.DefaultPublicPort] = "default"
		return enabledTCPClientPorts, enabledUDPClientPorts, activeClientCoverPorts
	}
	for _, ci := range cfg.ClientInbounds {
		if !ci.EffectiveEnabled() {
			continue
		}
		if InboundNetwork(ci.Protocol) == "udp" {
			enabledUDPClientPorts[ci.Port] = ci.Tag
		} else {
			enabledTCPClientPorts[ci.Port] = ci.Tag
		}
		if ci.SecurityMode == topology.SecurityModeReality && ci.CoverTLSPort > 0 && (ci.RealityMode == "" || ci.RealityMode == topology.RealityModeSelfSteal) {
			activeClientCoverPorts[ci.CoverTLSPort] = ci.Tag
		}
	}
	return enabledTCPClientPorts, enabledUDPClientPorts, activeClientCoverPorts
}

func validateSingboxTransitCoverPort(
	tin TransitInboundConfig,
	transitPort int,
	transitPorts, enabledTCPClientPorts map[int]string,
) error {
	if tin.SecurityMode != topology.SecurityModeReality || tin.CoverTLSPort == 0 {
		return nil
	}
	if tin.RealityMode != "" && tin.RealityMode != topology.RealityModeSelfSteal {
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
