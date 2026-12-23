package xray

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

var (
	// blockedPrivateDomains blocks loopback, mDNS, and internal hostnames before
	// IP resolution or any inboundTag forwarding rules.
	blockedPrivateDomains = []string{
		"localhost",
		"domain:localhost",
		"domain:local",
		"domain:internal",
		"domain:localdomain",
		"domain:arpa",
		"domain:home.arpa",
		"ip6-localhost",
		"ip6-loopback",
	}

	// blockedPrivateCIDRs is an explicit, geoip.dat-independent list of private,
	// loopback, link-local/IMDS, CGNAT, NAT64, IPv4-translated (SIIT), ULA,
	// multicast, and reserved IPv4/IPv6 ranges.
	// Note: ::ffff:0:0/96 (IPv4-mapped IPv6) is intentionally omitted because
	// Xray-core unmaps IPv4-mapped addresses to IPv4 before CIDR matching and
	// rejects IPv4-mapped CIDRs with prefix length > 32.
	blockedPrivateCIDRs = []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.88.99.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/96",
		"::ffff:0:0:0/96",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2002::/16",
		"fc00::/7",
		"fe80::/10",
		"fec0::/10",
		"ff00::/8",
	}
	defaultSniffingDestOverride = []string{"http", "tls", "quic"}
)

// baseRoutingRules returns the mandatory prefix of fail-closed routing rules shared
// by cluster nodes: API loopback rule, local-domain block rule, optional private/reserved
// CIDR block rule (omitted on pure relay/transit nodes in auto-mode), and BitTorrent block rule.
func baseRoutingRules(blockPrivateIPs bool) []RoutingRule {
	rules := []RoutingRule{
		{Type: "field", InboundTag: []string{"api"}, OutboundTag: "api"},
		{Type: "field", Domain: append([]string(nil), blockedPrivateDomains...), OutboundTag: "block"},
	}
	if blockPrivateIPs {
		rules = append(rules, RoutingRule{Type: "field", IP: append([]string(nil), blockedPrivateCIDRs...), OutboundTag: "block"})
	}
	rules = append(rules, RoutingRule{Type: "field", Protocol: []string{"bittorrent"}, OutboundTag: "block"})
	return rules
}

// ConfigHash returns the lowercase hex SHA-256 digest of a rendered Xray JSON configuration.
func ConfigHash(cfgJSON []byte) string {
	sum := sha256.Sum256(cfgJSON)
	return hex.EncodeToString(sum[:])
}

// MarshalDeterministic serializes an Xray Config into canonical, deterministically ordered JSON.
func MarshalDeterministic(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("xray: config is nil")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("xray: marshal config: %w", err)
	}
	return append(data, '\n'), nil
}

// GenerateNodeConfig builds, validates, and deterministically serializes the Xray JSON
// configuration for the named node, returning the JSON bytes and its SHA-256 ConfigHash.
func GenerateNodeConfig(state topology.ClusterState, nodeName string) ([]byte, string, error) {
	return GenerateNodeConfigWithOptions(state, nodeName, topology.CompileOptions{RequireGatewayConfig: true})
}

// GenerateNodeConfigWithOptions is like GenerateNodeConfig using explicit topology.CompileOptions.
func GenerateNodeConfigWithOptions(state topology.ClusterState, nodeName string, opts topology.CompileOptions) ([]byte, string, error) {
	cfg, err := BuildNodeConfigWithOptions(state, nodeName, opts)
	if err != nil {
		return nil, "", err
	}
	raw, err := MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", err
	}
	return raw, ConfigHash(raw), nil
}

// BuildNodeConfig builds the Xray Config for nodeName using the universal node & chain compiler.
func BuildNodeConfig(state topology.ClusterState, nodeName string) (*Config, error) {
	return buildGraphNodeConfig(state, nodeName)
}

func BuildInboundUsers(state topology.ClusterState, nodeName string) ([]topology.InboundUserList, error) {
	return topology.BuildGraphInboundUsers(state, nodeName)
}

func BuildInboundUsersWithOptions(state topology.ClusterState, nodeName string, opts topology.CompileOptions) ([]topology.InboundUserList, error) {
	return topology.BuildGraphInboundUsersWithOptions(state, nodeName, opts)
}

func assembleConfig(inbounds []InboundConfig, outbounds []json.RawMessage, rules []RoutingRule, domainStrategy string) *Config {
	if domainStrategy == "" {
		domainStrategy = topology.DomainStrategyIPOnDemand
	}
	return &Config{
		Log: LogConfig{LogLevel: "warning"},
		API: APIConfig{
			Tag:      "api",
			Services: []string{"HandlerService", "StatsService", "LoggerService"},
		},
		Stats: struct{}{},
		Policy: PolicyConfig{
			Levels: map[string]LevelPolicy{
				"0": {
					StatsUserUplink:   true,
					StatsUserDownlink: true,
					StatsUserOnline:   true,
				},
			},
			System: SystemPolicy{
				StatsInboundUplink:    true,
				StatsInboundDownlink:  true,
				StatsOutboundUplink:   true,
				StatsOutboundDownlink: true,
			},
		},
		Inbounds:  inbounds,
		Outbounds: outbounds,
		Routing: RoutingConfig{
			DomainStrategy: domainStrategy,
			Rules:          rules,
		},
	}
}

func buildAPIInbound(apiPort int) InboundConfig {
	return InboundConfig{
		Tag:      "api",
		Listen:   "127.0.0.1",
		Port:     apiPort,
		Protocol: "dokodemo-door",
		Settings: DokodemoSettings{Address: "127.0.0.1"},
	}
}

type vlessInboundOptions struct {
	tag                 string
	listen              string
	port                int
	clients             []topology.VLESSClient
	transport           string
	securityMode        string
	dest                string
	sni                 string
	privateKey          string
	shortIDs            []string
	tlsCertFile         string
	tlsKeyFile          string
	tlsSNI              string
	tlsALPN             []string
	tlsRejectUnknownSNI bool
	xhttpMode           string
	xhttpPath           string
	xhttpHost           string
	xPadding            string
	xmux                *topology.XHTTPXMuxSettings
	wsPath              string
	wsHost              string
	grpcServiceName     string
	httpUpgradePath     string
	httpUpgradeHost     string
	sockopt             *topology.SockoptSettings
	sniffing            *SniffingConfig
}

func buildVLESSInboundWithOptions(opts vlessInboundOptions) InboundConfig {
	clients := opts.clients
	if clients == nil {
		clients = []topology.VLESSClient{}
	}
	stream := buildVLESSInboundStreamSettings(opts)
	return InboundConfig{
		Tag:      opts.tag,
		Listen:   opts.listen,
		Port:     opts.port,
		Protocol: "vless",
		Settings: VLESSInboundSettings{
			Clients:    clients,
			Decryption: "none",
		},
		StreamSettings: stream,
		Sniffing:       cloneSniffingConfig(opts.sniffing),
	}
}

func buildVLESSInboundStreamSettings(opts vlessInboundOptions) *StreamSettings {
	secMode := opts.securityMode
	if secMode == "" {
		secMode = topology.SecurityModeReality
	}
	stream := &StreamSettings{
		Network:  "xhttp",
		Security: secMode,
		Sockopt:  opts.sockopt,
	}
	switch secMode {
	case topology.SecurityModeTLS:
		tlsCfg := &TLSServerSettings{
			ServerName:       opts.tlsSNI,
			MinVersion:       "1.3",
			RejectUnknownSNI: opts.tlsRejectUnknownSNI,
			Certificates: []TLSCertificate{
				{
					CertificateFile: opts.tlsCertFile,
					KeyFile:         opts.tlsKeyFile,
				},
			},
		}
		if len(opts.tlsALPN) > 0 {
			tlsCfg.ALPN = append([]string(nil), opts.tlsALPN...)
		}
		stream.TLSSettings = tlsCfg
	case topology.SecurityModeNone:
		// Plaintext loopback inbound behind external reverse proxy / CDN TLS terminator.
	default:
		shortIDs := opts.shortIDs
		if len(shortIDs) == 0 {
			shortIDs = []string{""}
		} else {
			shortIDs = append([]string(nil), shortIDs...)
		}
		stream.Security = topology.SecurityModeReality
		stream.RealitySettings = &RealityServerSettings{
			Show:        false,
			Dest:        opts.dest,
			Xver:        0,
			ServerNames: []string{opts.sni},
			PrivateKey:  opts.privateKey,
			ShortIDs:    shortIDs,
		}
	}
	applyVLESSInboundTransport(stream, opts)
	return stream
}

func applyVLESSInboundTransport(stream *StreamSettings, opts vlessInboundOptions) {
	switch opts.transport {
	case topology.ClientTransportVision:
		stream.Network = "tcp"
	case topology.ClientTransportWS:
		stream.Network = "ws"
		wsPath := opts.wsPath
		if wsPath == "" {
			wsPath = topology.DefaultWSPath
		}
		stream.WSSettings = &WSSettings{Path: wsPath, Host: opts.wsHost}
	case topology.ClientTransportGRPC:
		stream.Network = "grpc"
		svc := opts.grpcServiceName
		if svc == "" {
			svc = topology.DefaultGRPCServiceName
		}
		stream.GRPCSettings = &GRPCSettings{ServiceName: svc}
	case topology.ClientTransportHTTPUpgrade:
		stream.Network = "httpupgrade"
		hp := opts.httpUpgradePath
		if hp == "" {
			hp = topology.DefaultHTTPUpgradePath
		}
		stream.HTTPUpgradeSettings = &HTTPUpgradeSettings{Path: hp, Host: opts.httpUpgradeHost}
	default:
		stream.XHTTPSettings = &XHTTPSettings{
			Host:          opts.xhttpHost,
			Mode:          opts.xhttpMode,
			Path:          opts.xhttpPath,
			XPaddingBytes: opts.xPadding,
			XMux:          topology.CloneXHTTPXMux(opts.xmux),
		}
	}
}

func cloneSniffingConfig(s *SniffingConfig) *SniffingConfig {
	if s == nil {
		return &SniffingConfig{
			Enabled:      true,
			DestOverride: append([]string(nil), defaultSniffingDestOverride...),
		}
	}
	dest := append([]string(nil), s.DestOverride...)
	if len(dest) == 0 {
		dest = append([]string(nil), defaultSniffingDestOverride...)
	}
	return &SniffingConfig{
		Enabled:      s.Enabled,
		DestOverride: dest,
		RouteOnly:    s.RouteOnly,
	}
}

func mergeSockoptKeepAlive(base *topology.SockoptSettings, dialerTag string, keepAlive int) *topology.SockoptSettings {
	if base == nil && dialerTag == "" && keepAlive <= 0 {
		return nil
	}
	var cp topology.SockoptSettings
	if base != nil {
		cp = *base
	}
	if dialerTag != "" {
		cp.DialerProxy = dialerTag
	}
	if keepAlive > 0 {
		cp.TCPKeepAliveInterval = keepAlive
	}
	return &cp
}

func marshalFreedomOutbound(tag string) (json.RawMessage, error) {
	type freedomStreamSettings struct {
		Sockopt topology.SockoptSettings `json:"sockopt"`
	}
	obj := struct {
		Tag            string                `json:"tag"`
		Protocol       string                `json:"protocol"`
		Settings       struct{}              `json:"settings"`
		StreamSettings freedomStreamSettings `json:"streamSettings"`
	}{
		Tag:      tag,
		Protocol: "freedom",
		StreamSettings: freedomStreamSettings{
			Sockopt: topology.SockoptSettings{
				DomainStrategy: "UseIP",
			},
		},
	}
	return json.Marshal(obj)
}

func marshalBlackholeOutbound(tag string) (json.RawMessage, error) {
	obj := struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
		Settings struct {
			Response struct {
				Type string `json:"type"`
			} `json:"response"`
		} `json:"settings"`
	}{
		Tag:      tag,
		Protocol: "blackhole",
	}
	obj.Settings.Response.Type = "none"
	return json.Marshal(obj)
}

type transitOutboundOptions struct {
	tag              string
	address          string
	port             int
	transitUUID      string
	transitTransport string
	securityMode     string
	fp               string
	spx              string
	realitySNI       string
	realityPublicKey string
	realityShortID   string
	tlsSNI           string
	tlsALPN          []string
	xhttpMode        string
	xhttpPath        string
	xhttpHost        string
	xPadding         string
	xmux             *topology.XHTTPXMuxSettings
	dialerTag        string
	domainStrategy   string
	tcpKeepAlive     int
	wsPath           string
	wsHost           string
	grpcServiceName  string
	httpUpgradePath  string
	httpUpgradeHost  string
}

func marshalTransitOutbound(opts transitOutboundOptions) (json.RawMessage, error) {
	type vnextUser struct {
		ID         string `json:"id"`
		Encryption string `json:"encryption"`
		Flow       string `json:"flow,omitempty"`
	}
	type vnextEntry struct {
		Address string      `json:"address"`
		Port    int         `json:"port"`
		Users   []vnextUser `json:"users"`
	}
	type vlessOutboundSettings struct {
		Vnext []vnextEntry `json:"vnext"`
	}
	stream, flow := buildTransitOutboundStream(opts)
	obj := struct {
		Tag            string                  `json:"tag"`
		Protocol       string                  `json:"protocol"`
		Settings       vlessOutboundSettings   `json:"settings"`
		StreamSettings *OutboundStreamSettings `json:"streamSettings"`
	}{
		Tag:      opts.tag,
		Protocol: "vless",
		Settings: vlessOutboundSettings{
			Vnext: []vnextEntry{
				{
					Address: opts.address,
					Port:    opts.port,
					Users: []vnextUser{
						{
							ID:         opts.transitUUID,
							Encryption: "none",
							Flow:       flow,
						},
					},
				},
			},
		},
		StreamSettings: stream,
	}
	return json.Marshal(obj)
}

func buildTransitOutboundStream(opts transitOutboundOptions) (*OutboundStreamSettings, string) {
	stream := &OutboundStreamSettings{
		Network: "xhttp",
	}
	applyTransitOutboundSecurity(stream, opts)
	flow := applyTransitOutboundTransport(stream, opts)
	return stream, flow
}

func applyTransitOutboundSecurity(stream *OutboundStreamSettings, opts transitOutboundOptions) {
	if opts.securityMode == topology.SecurityModeTLS || opts.securityMode == topology.SecurityModeNone {
		stream.Security = topology.SecurityModeTLS
		tlsCfg := &TLSClientSettings{
			ServerName:  opts.tlsSNI,
			Fingerprint: opts.fp,
		}
		if len(opts.tlsALPN) > 0 {
			tlsCfg.ALPN = append([]string(nil), opts.tlsALPN...)
		}
		stream.TLSSettings = tlsCfg
		return
	}
	spx := opts.spx
	if spx == "" {
		spx = topology.DefaultSpiderX
	}
	stream.Security = topology.SecurityModeReality
	stream.RealitySettings = &RealityClientSettings{
		Show:        false,
		Fingerprint: opts.fp,
		ServerName:  opts.realitySNI,
		PublicKey:   opts.realityPublicKey,
		ShortID:     opts.realityShortID,
		SpiderX:     spx,
	}
}

func applyTransitOutboundTransport(stream *OutboundStreamSettings, opts transitOutboundOptions) string {
	var baseSockopt *topology.SockoptSettings
	if opts.domainStrategy != "" {
		baseSockopt = &topology.SockoptSettings{DomainStrategy: opts.domainStrategy}
	}
	switch opts.transitTransport {
	case topology.TransitTransportVision:
		stream.Network = "tcp"
		stream.Sockopt = mergeSockoptKeepAlive(baseSockopt, opts.dialerTag, 0)
		return topology.VLESSFlowVision
	case topology.TransitTransportWS:
		stream.Network = "ws"
		stream.WSSettings = &WSSettings{
			Path: topology.FirstNonEmpty(opts.wsPath, topology.DefaultWSPath),
			Host: opts.wsHost,
		}
		stream.Sockopt = mergeSockoptKeepAlive(baseSockopt, opts.dialerTag, opts.tcpKeepAlive)
		return ""
	case topology.TransitTransportGRPC:
		stream.Network = "grpc"
		stream.GRPCSettings = &GRPCSettings{
			ServiceName: topology.FirstNonEmpty(opts.grpcServiceName, topology.DefaultGRPCServiceName),
		}
		stream.Sockopt = mergeSockoptKeepAlive(baseSockopt, opts.dialerTag, opts.tcpKeepAlive)
		return ""
	case topology.TransitTransportHTTPUpgrade:
		stream.Network = "httpupgrade"
		stream.HTTPUpgradeSettings = &HTTPUpgradeSettings{
			Path: topology.FirstNonEmpty(opts.httpUpgradePath, topology.DefaultHTTPUpgradePath),
			Host: opts.httpUpgradeHost,
		}
		stream.Sockopt = mergeSockoptKeepAlive(baseSockopt, opts.dialerTag, opts.tcpKeepAlive)
		return ""
	default:
		stream.XHTTPSettings = &XHTTPSettings{
			Host:          opts.xhttpHost,
			Mode:          opts.xhttpMode,
			Path:          opts.xhttpPath,
			XPaddingBytes: opts.xPadding,
			XMux:          topology.CloneXHTTPXMux(opts.xmux),
		}
		stream.Sockopt = mergeSockoptKeepAlive(baseSockopt, opts.dialerTag, opts.tcpKeepAlive)
		return ""
	}
}

func InjectOutboundDialerProxy(raw json.RawMessage, dialerTag string) (json.RawMessage, error) {
	if strings.TrimSpace(dialerTag) == "" || strings.TrimSpace(dialerTag) != dialerTag || topology.ContainsAnyControl(dialerTag) {
		return nil, errors.New("xray: invalid dialerProxy tag")
	}
	obj, err := topology.ParseCanonicalOutboundMap(raw)
	if err != nil {
		return nil, err
	}
	if tag, ok := obj["tag"].(string); ok && tag == dialerTag {
		return nil, fmt.Errorf("xray: outbound %q dialerProxy cannot reference itself", tag)
	}
	streamMap, err := ensureJSONObjectField(obj, "streamSettings", "xray: outbound streamSettings")
	if err != nil {
		return nil, err
	}
	sockoptMap, err := ensureJSONObjectField(streamMap, "sockopt", "xray: outbound streamSettings.sockopt")
	if err != nil {
		return nil, err
	}
	sockoptMap["dialerProxy"] = dialerTag
	streamMap["sockopt"] = sockoptMap
	obj["streamSettings"] = streamMap

	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("xray: inject dialerProxy: %w", err)
	}
	return out, nil
}

func ensureJSONObjectField(parent map[string]any, key, fieldDesc string) (map[string]any, error) {
	for existingKey := range parent {
		if strings.EqualFold(existingKey, key) && existingKey != key {
			return nil, fmt.Errorf("%s has non-canonical key %q", fieldDesc, existingKey)
		}
	}
	val, exists := parent[key]
	if !exists || val == nil {
		return map[string]any{}, nil
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a JSON object", fieldDesc)
	}
	return m, nil
}
