package singbox

import (
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

func parseSingboxCoreHints(n topology.NodeConfig) (topology.NodeHints, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return topology.NodeHints{}, fmt.Errorf("singbox: node %q: %w", n.Name, err)
	}
	hints := topology.NodeHints{
		CoreType:               topology.CoreTypeSingbox,
		TransitPort:            cfg.TransitPort,
		TransitTransport:       cfg.EffectiveTransitTransport(),
		TransitWSPath:          topology.FirstNonEmpty(cfg.TransitWSPath, SingboxDefaultTransitWSPath),
		TransitGRPCServiceName: topology.FirstNonEmpty(cfg.TransitGRPCServiceName, SingboxDefaultTransitGRPC),
		DomainStrategy:         cfg.DomainStrategy,
		BlockPrivateIPs:        cfg.BlockPrivateIPs,
		Sniff:                  cfg.Sniff,
		SingboxExplicitInb:     len(cfg.ClientInbounds) > 0,
	}

	if len(cfg.TransitInbounds) > 0 {
		tParsed := make([]topology.ParsedTransitInbound, len(cfg.TransitInbounds))
		for i, tin := range cfg.TransitInbounds {
			tParsed[i] = singboxTransitInboundToParsed(tin)
		}
		hints.TransitInbounds = tParsed
	}
	if len(cfg.ClientInbounds) == 0 {
		hints.SecurityMode = topology.SecurityModeReality
		hints.ClientTransport = topology.ClientTransportVision
		if len(hints.TransitInbounds) > 0 {
			if err := topology.ApplyNodeManagedTLSHints(n, &hints); err != nil {
				return topology.NodeHints{}, err
			}
		}
		return hints, nil
	}

	parsed := make([]topology.ParsedClientInbound, len(cfg.ClientInbounds))
	firstEnabledSet := false
	for i, inb := range cfg.ClientInbounds {
		p := singboxInboundToParsed(inb)
		parsed[i] = p
		if p.Enabled && !firstEnabledSet {
			hints.SecurityMode = p.SecurityMode
			hints.ClientTransport = p.Transport
			firstEnabledSet = true
		}
	}
	hints.ClientInbounds = parsed
	if err := topology.ApplyNodeManagedTLSHints(n, &hints); err != nil {
		return topology.NodeHints{}, err
	}
	return hints, nil
}

func singboxTransitInboundToParsed(tin TransitInboundConfig) topology.ParsedTransitInbound {
	proto := tin.EffectiveProtocol()
	wsPath := ""
	grpcSvc := ""
	if proto == topology.ClientProtocolVLESS {
		wsPath = topology.FirstNonEmpty(tin.WSPath, SingboxDefaultTransitWSPath)
		grpcSvc = topology.FirstNonEmpty(tin.GRPCServiceName, SingboxDefaultTransitGRPC)
	}
	var fbServer string
	var fbPort int
	if tin.Fallback != nil {
		fbServer = tin.Fallback.Server
		fbPort = tin.Fallback.ServerPort
	}
	return topology.ParsedTransitInbound{
		Tag:                      tin.Tag,
		Label:                    tin.Label,
		Enabled:                  tin.EffectiveEnabled(),
		Protocol:                 proto,
		Port:                     tin.Port,
		Transport:                tin.EffectiveTransport(),
		SecurityMode:             tin.EffectiveSecurityMode(),
		RealityMode:              tin.RealityMode,
		RealitySNI:               tin.RealitySNI,
		RealityDest:              tin.RealityDest,
		CoverTLSPort:             tin.CoverTLSPort,
		ShortIDs:                 append([]string(nil), tin.ShortIDs...),
		Fingerprint:              tin.ClientFingerprint,
		TLSCertSource:            tin.TLSCertSource,
		TLSACMEChallenge:         tin.TLSACMEChallenge,
		TLSCertFile:              tin.TLSCertFile,
		TLSKeyFile:               tin.TLSKeyFile,
		TLSSNI:                   tin.TLSSNI,
		TLSALPN:                  append([]string(nil), tin.TLSALPN...),
		NoneListenAddr:           tin.NoneListenAddr,
		CDNHost:                  tin.CDNHost,
		CDNHostIsIP:              tin.CDNHost != "" && topology.IsPublicEndpointIP(tin.CDNHost),
		CDNPort:                  tin.CDNPort,
		WSPath:                   wsPath,
		WSHost:                   tin.WSHost,
		GRPCServiceName:          grpcSvc,
		PaddingScheme:            append([]string(nil), tin.PaddingScheme...),
		IdleSessionCheckInterval: tin.IdleSessionCheckInterval,
		IdleSessionTimeout:       tin.IdleSessionTimeout,
		MinIdleSession:           tin.MinIdleSession,
		FallbackServer:           fbServer,
		FallbackServerPort:       fbPort,
		Obfs:                     tin.Obfs,
		ObfsPassword:             tin.ObfsPassword,
		UpMbps:                   tin.UpMbps,
		DownMbps:                 tin.DownMbps,
	}
}

func singboxInboundToParsed(inb InboundConfig) topology.ParsedClientInbound {
	var fbServer string
	var fbPort int
	if inb.Fallback != nil {
		fbServer = inb.Fallback.Server
		fbPort = inb.Fallback.ServerPort
	}
	return topology.ParsedClientInbound{
		Tag:                      inb.Tag,
		Label:                    inb.Label,
		Enabled:                  inb.EffectiveEnabled(),
		Port:                     inb.Port,
		Protocol:                 inb.Protocol,
		Listen:                   inb.Listen,
		Transport:                inb.Transport,
		SecurityMode:             inb.SecurityMode,
		AcceptProxyProtocol:      inb.AcceptProxyProtocol,
		RealityMode:              inb.RealityMode,
		RealitySNI:               inb.RealitySNI,
		RealityDest:              inb.RealityDest,
		CoverTLSPort:             inb.CoverTLSPort,
		ShortIDs:                 append([]string(nil), inb.ShortIDs...),
		Fingerprint:              inb.ClientFingerprint,
		TLSCertSource:            inb.TLSCertSource,
		TLSACMEChallenge:         inb.TLSACMEChallenge,
		TLSCertFile:              inb.TLSCertFile,
		TLSKeyFile:               inb.TLSKeyFile,
		TLSSNI:                   inb.TLSSNI,
		TLSALPN:                  append([]string(nil), inb.TLSALPN...),
		TLSInsecure:              inb.TLSInsecure,
		CDNHost:                  inb.CDNHost,
		CDNHostIsIP:              inb.CDNHost != "" && topology.IsPublicEndpointIP(inb.CDNHost),
		CDNPort:                  inb.CDNPort,
		WSPath:                   inb.WSPath,
		WSHost:                   inb.WSHost,
		GRPCServiceName:          inb.GRPCServiceName,
		Masquerade:               inb.Masquerade.Clone(),
		Obfs:                     inb.Obfs,
		ObfsPassword:             inb.ObfsPassword,
		PortHopping:              inb.PortHopping,
		UpMbps:                   inb.UpMbps,
		DownMbps:                 inb.DownMbps,
		IgnoreClientBandwidth:    inb.IgnoreClientBandwidth,
		CongestionControl:        inb.CongestionControl,
		AuthTimeout:              inb.AuthTimeout,
		ZeroRTTHandshake:         inb.ZeroRTTHandshake,
		Heartbeat:                inb.Heartbeat,
		PaddingScheme:            append([]string(nil), inb.PaddingScheme...),
		IdleSessionCheckInterval: inb.IdleSessionCheckInterval,
		IdleSessionTimeout:       inb.IdleSessionTimeout,
		MinIdleSession:           inb.MinIdleSession,
		FallbackServer:           fbServer,
		FallbackServerPort:       fbPort,
	}
}

func validateSingboxNodeFields(vn topology.CompiledNode) (topology.CompiledNode, error) {
	n := vn.Cfg
	hints := vn.Hints

	if err := validateSingboxNodeLegacyPorts(n); err != nil {
		return topology.CompiledNode{}, err
	}
	if n.RealityShortID != "" {
		if err := topology.ValidateShortID(n.RealityShortID); err != nil {
			return topology.CompiledNode{}, fmt.Errorf("singbox: node %q: %w", n.Name, err)
		}
	}
	if n.RealitySNI != "" {
		if err := topology.ValidateSNI(n.RealitySNI); err != nil {
			return topology.CompiledNode{}, fmt.Errorf("singbox: node %q: %w", n.Name, err)
		}
	}
	if err := validateSingboxNodeInboundsTLS(n, hints); err != nil {
		return topology.CompiledNode{}, err
	}

	fp, err := topology.NormalizeFingerprint(n.Fingerprint)
	if err != nil {
		return topology.CompiledNode{}, fmt.Errorf("singbox: node %q: %w", n.Name, err)
	}
	vn.Fingerprint = topology.FirstNonEmpty(fp, topology.DefaultFingerprint)
	vn.SpiderX = topology.DefaultSpiderX
	vn.TransitTransport = topology.FirstNonEmpty(hints.TransitTransport, topology.TransitTransportVision)
	vn.TransitSecurityMode = topology.SecurityModeReality
	vn.ClientTransport = topology.FirstNonEmpty(hints.ClientTransport, topology.ClientTransportVision)
	vn.SecurityMode = topology.FirstNonEmpty(hints.SecurityMode, topology.SecurityModeReality)
	return vn, nil
}

func validateSingboxNodeLegacyPorts(n topology.NodeConfig) error {
	for _, pair := range []struct {
		name string
		val  int
	}{
		{"cover_tls_port", n.CoverTLSPort},
		{"direct_port", n.DirectPort},
		{"transit_port", n.TransitPort},
	} {
		if pair.val < 0 || pair.val > 65535 {
			return fmt.Errorf("singbox: node %q invalid %s %d", n.Name, pair.name, pair.val)
		}
	}
	return nil
}

func validateSingboxNodeInboundsTLS(n topology.NodeConfig, hints topology.NodeHints) error {
	for _, inb := range hints.ClientInbounds {
		if !inb.Enabled || inb.SecurityMode != topology.SecurityModeTLS {
			continue
		}
		if strings.TrimSpace(inb.TLSCertFile) == "" {
			return fmt.Errorf("singbox: node %q client_inbound %q (security_mode=tls) requires tls_cert_file", n.Name, inb.Tag)
		}
		if strings.TrimSpace(inb.TLSKeyFile) == "" {
			return fmt.Errorf("singbox: node %q client_inbound %q (security_mode=tls) requires tls_key_file", n.Name, inb.Tag)
		}
	}
	for _, tin := range hints.TransitInbounds {
		if !tin.Enabled || tin.SecurityMode != topology.SecurityModeTLS {
			continue
		}
		if strings.TrimSpace(tin.TLSCertFile) == "" {
			return fmt.Errorf("singbox: node %q transit_inbound %q (security_mode=tls) requires tls_cert_file", n.Name, tin.Tag)
		}
		if strings.TrimSpace(tin.TLSKeyFile) == "" {
			return fmt.Errorf("singbox: node %q transit_inbound %q (security_mode=tls) requires tls_key_file", n.Name, tin.Tag)
		}
	}
	return nil
}

type topologyNodeParser struct{}

func (topologyNodeParser) ParseHints(n topology.NodeConfig) (topology.NodeHints, error) {
	return parseSingboxCoreHints(n)
}

func (topologyNodeParser) ValidateNode(vn topology.CompiledNode) (topology.CompiledNode, error) {
	return validateSingboxNodeFields(vn)
}

// NewTopologyNodeParser returns the sing-box CoreNodeParser for explicit injection
// into topology compilation without package init() registration.
func NewTopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}

// NewParserResolver returns a topology.CoreNodeParserResolver resolving only CoreTypeSingbox.
func NewParserResolver() topology.CoreNodeParserResolver {
	return func(coreType string) (topology.CoreNodeParser, bool) {
		if strings.EqualFold(strings.TrimSpace(coreType), topology.CoreTypeSingbox) {
			return topologyNodeParser{}, true
		}
		return nil, false
	}
}

// TopologyNodeParser supplies the sing-box CoreNodeParser via core.TopologyNodeParserProvider.
func (d *Driver) TopologyNodeParser() topology.CoreNodeParser {
	return topologyNodeParser{}
}
