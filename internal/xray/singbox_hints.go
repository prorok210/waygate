package xray

import (
	"fmt"
	"strings"
)

func parseSingboxCoreHints(n NodeConfig) (parsedNodeHints, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return parsedNodeHints{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	hints := parsedNodeHints{
		coreType:               CoreTypeSingbox,
		transitPort:            cfg.TransitPort,
		transitTransport:       cfg.EffectiveTransitTransport(),
		transitWSPath:          firstSubNonEmpty(cfg.TransitWSPath, SingboxDefaultTransitWSPath),
		transitGRPCServiceName: firstSubNonEmpty(cfg.TransitGRPCServiceName, SingboxDefaultTransitGRPC),
		domainStrategy:         cfg.DomainStrategy,
		blockPrivateIPs:        cfg.BlockPrivateIPs,
		sniff:                  cfg.Sniff,
		singboxExplicitInb:     len(cfg.ClientInbounds) > 0,
	}

	if len(cfg.TransitInbounds) > 0 {
		tParsed := make([]parsedTransitInbound, len(cfg.TransitInbounds))
		for i, tin := range cfg.TransitInbounds {
			tParsed[i] = singboxTransitInboundToParsed(tin)
		}
		hints.transitInbounds = tParsed
	}
	if len(cfg.ClientInbounds) == 0 {
		hints.securityMode = SecurityModeReality
		hints.clientTransport = ClientTransportVision
		if len(hints.transitInbounds) > 0 {
			if err := applyNodeManagedTLSHints(n, &hints); err != nil {
				return parsedNodeHints{}, err
			}
		}
		return hints, nil
	}

	parsed := make([]parsedClientInbound, len(cfg.ClientInbounds))
	firstEnabledSet := false
	for i, inb := range cfg.ClientInbounds {
		p := singboxInboundToParsed(inb)
		parsed[i] = p
		if p.enabled && !firstEnabledSet {
			hints.securityMode = p.securityMode
			hints.clientTransport = p.transport
			firstEnabledSet = true
		}
	}
	hints.clientInbounds = parsed
	if err := applyNodeManagedTLSHints(n, &hints); err != nil {
		return parsedNodeHints{}, err
	}
	return hints, nil
}

func singboxTransitInboundToParsed(tin SingboxTransitInboundConfig) parsedTransitInbound {
	proto := tin.EffectiveProtocol()
	wsPath := ""
	grpcSvc := ""
	if proto == ClientProtocolVLESS {
		wsPath = firstSubNonEmpty(tin.WSPath, SingboxDefaultTransitWSPath)
		grpcSvc = firstSubNonEmpty(tin.GRPCServiceName, SingboxDefaultTransitGRPC)
	}
	return parsedTransitInbound{
		tag:                      tin.Tag,
		label:                    tin.Label,
		enabled:                  tin.EffectiveEnabled(),
		protocol:                 proto,
		port:                     tin.Port,
		transport:                tin.EffectiveTransport(),
		securityMode:             tin.EffectiveSecurityMode(),
		realityMode:              tin.RealityMode,
		realitySNI:               tin.RealitySNI,
		realityDest:              tin.RealityDest,
		coverTLSPort:             tin.CoverTLSPort,
		shortIDs:                 append([]string(nil), tin.ShortIDs...),
		fingerprint:              tin.ClientFingerprint,
		tlsCertSource:            tin.TLSCertSource,
		tlsACMEChallenge:         tin.TLSACMEChallenge,
		tlsCertFile:              tin.TLSCertFile,
		tlsKeyFile:               tin.TLSKeyFile,
		tlsSNI:                   tin.TLSSNI,
		tlsALPN:                  append([]string(nil), tin.TLSALPN...),
		noneListenAddr:           tin.NoneListenAddr,
		cdnHost:                  tin.CDNHost,
		cdnHostIsIP:              tin.CDNHost != "" && IsPublicEndpointIP(tin.CDNHost),
		cdnPort:                  tin.CDNPort,
		wsPath:                   wsPath,
		wsHost:                   tin.WSHost,
		grpcServiceName:          grpcSvc,
		paddingScheme:            append([]string(nil), tin.PaddingScheme...),
		idleSessionCheckInterval: tin.IdleSessionCheckInterval,
		idleSessionTimeout:       tin.IdleSessionTimeout,
		minIdleSession:           tin.MinIdleSession,
	}
}

func singboxInboundToParsed(inb SingboxInboundConfig) parsedClientInbound {
	return parsedClientInbound{
		tag:                      inb.Tag,
		label:                    inb.Label,
		enabled:                  inb.EffectiveEnabled(),
		port:                     inb.Port,
		protocol:                 inb.Protocol,
		listen:                   inb.Listen,
		transport:                inb.Transport,
		securityMode:             inb.SecurityMode,
		acceptProxyProtocol:      inb.AcceptProxyProtocol,
		realityMode:              inb.RealityMode,
		realitySNI:               inb.RealitySNI,
		realityDest:              inb.RealityDest,
		coverTLSPort:             inb.CoverTLSPort,
		shortIDs:                 append([]string(nil), inb.ShortIDs...),
		fingerprint:              inb.ClientFingerprint,
		tlsCertSource:            inb.TLSCertSource,
		tlsACMEChallenge:         inb.TLSACMEChallenge,
		tlsCertFile:              inb.TLSCertFile,
		tlsKeyFile:               inb.TLSKeyFile,
		tlsSNI:                   inb.TLSSNI,
		tlsALPN:                  append([]string(nil), inb.TLSALPN...),
		tlsInsecure:              inb.TLSInsecure,
		cdnHost:                  inb.CDNHost,
		cdnHostIsIP:              inb.CDNHost != "" && IsPublicEndpointIP(inb.CDNHost),
		cdnPort:                  inb.CDNPort,
		wsPath:                   inb.WSPath,
		wsHost:                   inb.WSHost,
		grpcServiceName:          inb.GRPCServiceName,
		masquerade:               inb.Masquerade.Clone(),
		obfs:                     inb.Obfs,
		obfsPassword:             inb.ObfsPassword,
		portHopping:              inb.PortHopping,
		upMbps:                   inb.UpMbps,
		downMbps:                 inb.DownMbps,
		ignoreClientBandwidth:    inb.IgnoreClientBandwidth,
		congestionControl:        inb.CongestionControl,
		authTimeout:              inb.AuthTimeout,
		zeroRTTHandshake:         inb.ZeroRTTHandshake,
		heartbeat:                inb.Heartbeat,
		paddingScheme:            append([]string(nil), inb.PaddingScheme...),
		idleSessionCheckInterval: inb.IdleSessionCheckInterval,
		idleSessionTimeout:       inb.IdleSessionTimeout,
		minIdleSession:           inb.MinIdleSession,
	}
}

func validateSingboxNodeFields(vn validatedNode) (validatedNode, error) {
	n := vn.cfg
	hints := vn.hints

	if err := validateSingboxNodeLegacyPorts(n); err != nil {
		return validatedNode{}, err
	}
	if n.RealityShortID != "" {
		if err := validateShortID(n.RealityShortID); err != nil {
			return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
		}
	}
	if n.RealitySNI != "" {
		if err := ValidateSNI(n.RealitySNI); err != nil {
			return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
		}
	}
	if err := validateSingboxNodeInboundsTLS(n, hints); err != nil {
		return validatedNode{}, err
	}

	fp, err := NormalizeFingerprint(n.Fingerprint)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	vn.fingerprint = firstSubNonEmpty(fp, DefaultFingerprint)
	vn.spiderX = DefaultSpiderX
	vn.transitTransport = firstSubNonEmpty(hints.transitTransport, TransitTransportVision)
	vn.transitSecurityMode = SecurityModeReality
	vn.clientTransport = firstSubNonEmpty(hints.clientTransport, ClientTransportVision)
	vn.securityMode = firstSubNonEmpty(hints.securityMode, SecurityModeReality)
	return vn, nil
}

func validateSingboxNodeLegacyPorts(n NodeConfig) error {
	for _, pair := range []struct {
		name string
		val  int
	}{
		{"cover_tls_port", n.CoverTLSPort},
		{"direct_port", n.DirectPort},
		{"transit_port", n.TransitPort},
	} {
		if pair.val < 0 || pair.val > 65535 {
			return fmt.Errorf("xray: node %q invalid %s %d", n.Name, pair.name, pair.val)
		}
	}
	return nil
}

func validateSingboxNodeInboundsTLS(n NodeConfig, hints parsedNodeHints) error {
	for _, inb := range hints.clientInbounds {
		if !inb.enabled || inb.securityMode != SecurityModeTLS {
			continue
		}
		if strings.TrimSpace(inb.tlsCertFile) == "" {
			return fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls) requires tls_cert_file", n.Name, inb.tag)
		}
		if strings.TrimSpace(inb.tlsKeyFile) == "" {
			return fmt.Errorf("xray: node %q client_inbound %q (security_mode=tls) requires tls_key_file", n.Name, inb.tag)
		}
	}
	for _, tin := range hints.transitInbounds {
		if !tin.enabled || tin.securityMode != SecurityModeTLS {
			continue
		}
		if strings.TrimSpace(tin.tlsCertFile) == "" {
			return fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls) requires tls_cert_file", n.Name, tin.tag)
		}
		if strings.TrimSpace(tin.tlsKeyFile) == "" {
			return fmt.Errorf("xray: node %q transit_inbound %q (security_mode=tls) requires tls_key_file", n.Name, tin.tag)
		}
	}
	return nil
}
