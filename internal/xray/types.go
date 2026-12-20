package xray

import "encoding/json"

const (
	TransitFamilyIPv4       = "ipv4"
	TransitFamilyIPv6       = "ipv6"
	TransitFamilyIPv6Prefer = "ipv6_prefer"
	TransitFamilyIPv4Prefer = "ipv4_prefer"
	TransitFamilyWG0        = "wg0"
	TransitFamilyAuto       = "auto"

	ChainHopKindNode    = "node"
	ChainHopKindGateway = "gateway"

	MaxChainHops = 16

	MaxClientInboundsPerNode  = 16
	MaxTransitInboundsPerNode = 16

	ChainModeDirect    = "direct"
	ChainModeGateway   = "gateway"
	ChainModeBlackhole = "blackhole"

	CoreTypeNone    = "none"
	CoreTypeXray    = "xray"
	CoreTypeHAProxy = "haproxy"
	CoreTypeSingbox = "singbox"

	ClientProtocolVLESS     = "vless"
	ClientProtocolHysteria2 = "hysteria2"
	ClientProtocolTUIC      = "tuic"
	ClientProtocolAnyTLS    = "anytls"

	ConfigModeManaged  = "managed"
	ConfigModeTemplate = "template"
	ConfigModeRaw      = "raw"

	RealityModeSelfSteal = "self_steal"
	RealityModeExternal  = "external"

	SecurityModeReality = "reality"
	SecurityModeTLS     = "tls"
	SecurityModeNone    = "none"

	TLSCertSourceCustom      = "custom"
	TLSCertSourceManagedACME = "managed_acme"

	TLSACMEChallengeDNS01     = "dns01"
	TLSACMEChallengeTLSALPN01 = "tls_alpn01"

	DefaultNoneListenAddr = "127.0.0.1"

	XHTTPDownloadTargetExplicit = "explicit"
	XHTTPDownloadTargetNode     = "node"

	ClientTransportXHTTP        = "xhttp"
	ClientTransportVision       = "vision"
	ClientTransportWS           = "ws"
	ClientTransportGRPC         = "grpc"
	ClientTransportHTTPUpgrade  = "httpupgrade"
	TransitTransportXHTTP       = "xhttp"
	TransitTransportVision      = "vision"
	TransitTransportWS          = "ws"
	TransitTransportGRPC        = "grpc"
	TransitTransportHTTPUpgrade = "httpupgrade"
	VLESSFlowVision             = "xtls-rprx-vision"

	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
	UserStatusExpired  = "expired"
	UserStatusLimited  = "limited"

	DefaultPublicPort                  = 443
	DefaultDirectPort                  = 8443
	DefaultTransitPort                 = 8444
	DefaultAPIPort                     = 10085
	DefaultSingboxClashAPIPort         = 9090
	DefaultXHTTPPath                   = "/xhttp"
	DefaultXHTTPMode                   = "stream-one"
	DefaultXPaddingBytes               = "100-1000"
	DefaultFingerprint                 = "firefox"
	DefaultSpiderX                     = "/"
	DefaultTransitHKeepAlivePeriod     = int64(30)
	DefaultTransitTCPKeepAliveInterval = 30
	DefaultObservatoryProbeURL         = "https://www.gstatic.com/generate_204"
	DefaultObservatoryProbeInterval    = "15s"

	DomainStrategyAuto         = "auto"
	DomainStrategyAsIs         = "AsIs"
	DomainStrategyIPIfNonMatch = "IPIfNonMatch"
	DomainStrategyIPOnDemand   = "IPOnDemand"

	SniffingModeAuto  = "auto"
	SniffingModeOn    = "on"
	SniffingModeTrue  = "true"
	SniffingModeOff   = "off"
	SniffingModeFalse = "false"

	BlockPrivateIPsAuto  = "auto"
	BlockPrivateIPsOn    = "on"
	BlockPrivateIPsTrue  = "true"
	BlockPrivateIPsOff   = "off"
	BlockPrivateIPsFalse = "false"
)

// IsPreferTransitFamily reports whether family is a dual-stack preference mode with native fallback.
func IsPreferTransitFamily(family string) bool {
	return family == TransitFamilyIPv6Prefer || family == TransitFamilyIPv4Prefer
}

// PrimaryTransitFamily returns the primary concrete address family for family.
func PrimaryTransitFamily(family string) string {
	switch family {
	case TransitFamilyIPv6Prefer:
		return TransitFamilyIPv6
	case TransitFamilyIPv4Prefer:
		return TransitFamilyIPv4
	default:
		return family
	}
}

// FallbackTransitFamily returns the secondary fallback address family for prefer modes, or "".
func FallbackTransitFamily(family string) string {
	switch family {
	case TransitFamilyIPv6Prefer:
		return TransitFamilyIPv4
	case TransitFamilyIPv4Prefer:
		return TransitFamilyIPv6
	default:
		return ""
	}
}

// HopUsesBalancer reports whether a chain hop synthesizes a native balancer
// (either dual-stack prefer families or an explicit backup transit inbound).
func HopUsesBalancer(h ChainHopConfig) bool {
	return IsPreferTransitFamily(h.TransitFamily) || h.FallbackTransitInboundTag != ""
}

// NodeConfig holds the domain configuration of a universal cluster node
// required to build Xray configurations and subscription endpoints.
// RealityPrivateKey is expected to be decrypted in memory by the caller and is
// never included in error messages or logs.
type NodeConfig struct {
	ID                          int64
	Name                        string
	PublicIPv4                  string
	PublicIPv6                  string
	PublicDomain                string
	PublishIPv6                 bool
	WGIP                        string
	RealityMode                 string // "self_steal" (default) | "external"
	RealitySNI                  string
	RealityDest                 string
	CoverTLSPort                int
	ExitSNIMux                  bool
	DirectPort                  int
	TransitPort                 int
	RealityPrivateKey           string
	RealityPublicKey            string
	RealityShortID              string
	HostLabelBase               string
	ClientTransport             string             // "xhttp" (default) | "vision"
	TransitTransport            string             // "xhttp" (default) | "vision"
	Fingerprint                 string             // "" (cluster/DefaultFingerprint="firefox") | uTLS fingerprint
	SpiderX                     string             // "" (cluster/DefaultSpiderX="/") | REALITY spiderX path
	DomainStrategy              string             // "" | "auto" | "AsIs" | "IPIfNonMatch" | "IPOnDemand"
	SniffingMode                string             // "" | "auto" | "on" | "true" | "off" | "false"
	SniffingDestOverride        []string           // nil/empty defaults to ["http", "tls", "quic"]
	SniffingRouteOnly           bool               // sets sniffing.routeOnly when true
	BlockPrivateIPs             string             // "" | "auto" | "on" | "true" | "off" | "false"
	TransitXHTTPXMux            *XHTTPXMuxSettings // nil defaults to {HKeepAlivePeriod: 30} on XHTTP transit
	TransitTCPKeepAliveInterval *int               // nil defaults to 30 on XHTTP transit; 0 omits tcpKeepAliveInterval
	CoreType                    string             // "" or "xray" (default) | "haproxy"
	CoreConfigJSON              string             // optional structured core JSON config
	ConfigMode                  string             // "" or "managed" | "template" | "raw"
	ConfigTemplate              string             // optional template or raw config payload
	TLSCertsDir                 string             // optional agent directory for managed ACME TLS PEM files
	Enabled                     bool
}

// ChainHopConfig describes a single hop in a multi-hop chain (hop_order 0..15).
type ChainHopConfig struct {
	HopOrder                  int
	Kind                      string // "node" (default when empty) | "gateway"
	NodeID                    int64
	GatewayID                 int64
	GatewayOutbound           json.RawMessage
	TransitFamily             string // "ipv4" | "ipv6" | "ipv6_prefer" | "ipv4_prefer" | "wg0" | "auto" (gateway hops)
	TransitInboundTag         string // "" = target node primary/default transit inbound; else named transit inbound tag
	FallbackTransitInboundTag string // optional backup named transit inbound tag on the same target node
	TransitUUID               string
}

// ChainConfig describes an ordered 1..16-hop proxy chain and its egress mode.
type ChainConfig struct {
	ID               int64
	Name             string
	Label            string
	EntryPort        int
	ClientInboundTag string
	EgressMode       string // "direct" | "gateway" | "blackhole"
	GatewayID        int64
	GatewayOutbound  json.RawMessage
	Enabled          bool
	Hops             []ChainHopConfig
}

// SubscriptionBinding binds a subscription to a chain with a per-chain client UUID.
type SubscriptionBinding struct {
	XrayEmail  string
	SubToken   string
	ChainID    int64
	ClientUUID string
	Status     string // "active" | "disabled" | "expired" | "limited"
	Enabled    bool
}

// ClusterState aggregates all cluster inputs needed to deterministically render
// any node's Xray configuration.
type ClusterState struct {
	Nodes                       []NodeConfig
	Chains                      []ChainConfig
	Bindings                    []SubscriptionBinding
	APIPort                     int
	XHTTPPath                   string
	XHTTPMode                   string
	XPaddingBytes               string
	Fingerprint                 string
	SpiderX                     string
	TransitXHTTPXMux            *XHTTPXMuxSettings
	TransitTCPKeepAliveInterval *int
}

// SubscriptionXHTTPExtra carries structured XHTTP extra parameters for published subscriptions.
type SubscriptionXHTTPExtra struct {
	DownloadSettings map[string]any `json:"download_settings,omitempty"`
}

// SubscriptionEndpoint represents a single public proxy endpoint published in user subscriptions.
type SubscriptionEndpoint struct {
	Label                    string                  `json:"label"`
	NodeName                 string                  `json:"node_name"`
	Protocol                 string                  `json:"protocol,omitempty"`
	Host                     string                  `json:"host"`
	Port                     int                     `json:"port"`
	Security                 string                  `json:"security,omitempty"`
	SNI                      string                  `json:"sni"`
	ALPN                     []string                `json:"alpn,omitempty"`
	TLSInsecure              bool                    `json:"tls_insecure,omitempty"`
	PublicKey                string                  `json:"public_key"`
	ShortID                  string                  `json:"short_id"`
	Fingerprint              string                  `json:"fingerprint"`
	SpiderX                  string                  `json:"spider_x,omitempty"`
	Transport                string                  `json:"transport,omitempty"`
	HTTPHost                 string                  `json:"http_host,omitempty"`
	WSPath                   string                  `json:"ws_path,omitempty"`
	GRPCServiceName          string                  `json:"grpc_service_name,omitempty"`
	Flow                     string                  `json:"flow,omitempty"`
	XHTTPPath                string                  `json:"xhttp_path"`
	XHTTPMode                string                  `json:"xhttp_mode"`
	XPaddingBytes            string                  `json:"x_padding_bytes"`
	XMux                     *XHTTPXMuxSettings      `json:"xmux,omitempty"`
	XHTTPExtra               *SubscriptionXHTTPExtra `json:"xhttp_extra,omitempty"`
	Password                 string                  `json:"password,omitempty"`
	PortHopping              string                  `json:"port_hopping,omitempty"`
	Obfs                     string                  `json:"obfs,omitempty"`
	ObfsPassword             string                  `json:"obfs_password,omitempty"`
	UpMbps                   int                     `json:"up_mbps,omitempty"`
	DownMbps                 int                     `json:"down_mbps,omitempty"`
	CongestionControl        string                  `json:"congestion_control,omitempty"`
	UDPRelayMode             string                  `json:"udp_relay_mode,omitempty"`
	ZeroRTTHandshake         bool                    `json:"zero_rtt_handshake,omitempty"`
	IdleSessionCheckInterval string                  `json:"idle_session_check_interval,omitempty"`
	IdleSessionTimeout       string                  `json:"idle_session_timeout,omitempty"`
	MinIdleSession           int                     `json:"min_idle_session,omitempty"`
	Family                   string                  `json:"family"` // "ipv4" | "ipv6"
	ClientUUID               string                  `json:"client_uuid,omitempty"`
	ChainID                  int64                   `json:"chain_id,omitempty"`
	ChainLabel               string                  `json:"chain_label,omitempty"`
	SourceCoreType           string                  `json:"source_core_type,omitempty"`
	EntryCoreType            string                  `json:"entry_core_type,omitempty"`
}

// InboundUser describes a single VLESS client entry for live Xray gRPC HandlerService sync.
type InboundUser struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
	Flow  string `json:"flow,omitempty"`
}

// InboundUserList maps a client inbound tag to its expected live users.
// Transit inbounds (transit, transit-v4, transit-v6, transit-wg) are strictly excluded from user sync.
type InboundUserList struct {
	Tag   string        `json:"tag"`
	Users []InboundUser `json:"users"`
}

// Config is the top-level Xray JSON configuration structure.
type Config struct {
	Log         LogConfig          `json:"log"`
	API         APIConfig          `json:"api"`
	Stats       struct{}           `json:"stats"`
	Policy      PolicyConfig       `json:"policy"`
	Observatory *ObservatoryConfig `json:"observatory,omitempty"`
	Inbounds    []InboundConfig    `json:"inbounds"`
	Outbounds   []json.RawMessage  `json:"outbounds"`
	Routing     RoutingConfig      `json:"routing"`
}

// ObservatoryConfig configures Xray's built-in outbound health checks for balancer fallback.
type ObservatoryConfig struct {
	SubjectSelector   []string `json:"subjectSelector"`
	ProbeURL          string   `json:"probeURL,omitempty"`
	ProbeInterval     string   `json:"probeInterval,omitempty"`
	EnableConcurrency bool     `json:"enableConcurrency,omitempty"`
}

// LogConfig controls Xray logging verbosity.
type LogConfig struct {
	LogLevel string `json:"loglevel"`
}

// APIConfig configures Xray's built-in gRPC API services.
type APIConfig struct {
	Tag      string   `json:"tag"`
	Services []string `json:"services"`
}

// PolicyConfig configures per-user and system traffic accounting in Xray.
type PolicyConfig struct {
	Levels map[string]LevelPolicy `json:"levels"`
	System SystemPolicy           `json:"system"`
}

// LevelPolicy enables uplink/downlink and online-IP statistics per user level.
type LevelPolicy struct {
	StatsUserUplink   bool `json:"statsUserUplink"`
	StatsUserDownlink bool `json:"statsUserDownlink"`
	StatsUserOnline   bool `json:"statsUserOnline"`
}

// SystemPolicy enables inbound/outbound statistics in Xray.
type SystemPolicy struct {
	StatsInboundUplink    bool `json:"statsInboundUplink"`
	StatsInboundDownlink  bool `json:"statsInboundDownlink"`
	StatsOutboundUplink   bool `json:"statsOutboundUplink"`
	StatsOutboundDownlink bool `json:"statsOutboundDownlink"`
}

// InboundConfig represents a single Xray inbound listener.
type InboundConfig struct {
	Tag            string          `json:"tag"`
	Listen         string          `json:"listen"`
	Port           int             `json:"port"`
	Protocol       string          `json:"protocol"`
	Settings       any             `json:"settings"`
	StreamSettings *StreamSettings `json:"streamSettings,omitempty"`
	Sniffing       *SniffingConfig `json:"sniffing,omitempty"`
}

// DokodemoSettings configures the loopback gRPC API inbound.
type DokodemoSettings struct {
	Address string `json:"address"`
}

// VLESSInboundSettings configures a VLESS inbound listener.
type VLESSInboundSettings struct {
	Clients    []VLESSClient `json:"clients"`
	Decryption string        `json:"decryption"`
}

// VLESSClient represents a single VLESS user in an inbound.
type VLESSClient struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Level int    `json:"level"`
	Flow  string `json:"flow,omitempty"`
}

// StreamSettings configures XHTTP/WS/gRPC/HTTPUpgrade + REALITY/TLS/none transport and socket options.
type StreamSettings struct {
	Network             string                 `json:"network"`
	Security            string                 `json:"security"`
	RealitySettings     *RealityServerSettings `json:"realitySettings,omitempty"`
	TLSSettings         *TLSServerSettings     `json:"tlsSettings,omitempty"`
	XHTTPSettings       *XHTTPSettings         `json:"xhttpSettings,omitempty"`
	WSSettings          *WSSettings            `json:"wsSettings,omitempty"`
	GRPCSettings        *GRPCSettings          `json:"grpcSettings,omitempty"`
	HTTPUpgradeSettings *HTTPUpgradeSettings   `json:"httpupgradeSettings,omitempty"`
	Sockopt             *SockoptSettings       `json:"sockopt,omitempty"`
}

// TLSCertificate configures an Xray inbound TLS certificate/key file pair.
type TLSCertificate struct {
	CertificateFile string `json:"certificateFile"`
	KeyFile         string `json:"keyFile"`
}

// TLSServerSettings configures inbound TLS 1.3 parameters for Xray client listeners.
type TLSServerSettings struct {
	ServerName       string           `json:"serverName,omitempty"`
	MinVersion       string           `json:"minVersion,omitempty"`
	ALPN             []string         `json:"alpn,omitempty"`
	RejectUnknownSNI bool             `json:"rejectUnknownSni,omitempty"`
	Certificates     []TLSCertificate `json:"certificates"`
}

// WSSettings configures Xray WebSocket transport.
type WSSettings struct {
	Path string `json:"path,omitempty"`
	Host string `json:"host,omitempty"`
}

// GRPCSettings configures Xray gRPC transport.
type GRPCSettings struct {
	ServiceName string `json:"serviceName,omitempty"`
}

// HTTPUpgradeSettings configures Xray HTTPUpgrade transport.
type HTTPUpgradeSettings struct {
	Path string `json:"path,omitempty"`
	Host string `json:"host,omitempty"`
}

// OutboundStreamSettings configures client-side transport and socket options for transit hops.
type OutboundStreamSettings struct {
	Network             string                 `json:"network"`
	Security            string                 `json:"security"`
	RealitySettings     *RealityClientSettings `json:"realitySettings,omitempty"`
	TLSSettings         *TLSClientSettings     `json:"tlsSettings,omitempty"`
	XHTTPSettings       *XHTTPSettings         `json:"xhttpSettings,omitempty"`
	WSSettings          *WSSettings            `json:"wsSettings,omitempty"`
	GRPCSettings        *GRPCSettings          `json:"grpcSettings,omitempty"`
	HTTPUpgradeSettings *HTTPUpgradeSettings   `json:"httpupgradeSettings,omitempty"`
	Sockopt             *SockoptSettings       `json:"sockopt,omitempty"`
}

// TLSClientSettings configures outbound TLS parameters for transit hops.
type TLSClientSettings struct {
	ServerName  string   `json:"serverName,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	ALPN        []string `json:"alpn,omitempty"`
}

// RealityServerSettings configures inbound REALITY parameters.
type RealityServerSettings struct {
	Show        bool     `json:"show"`
	Dest        string   `json:"dest"`
	Xver        int      `json:"xver"`
	ServerNames []string `json:"serverNames"`
	PrivateKey  string   `json:"privateKey"`
	ShortIDs    []string `json:"shortIds"`
}

// RealityClientSettings configures outbound REALITY parameters for relay->exit transit.
type RealityClientSettings struct {
	Show        bool   `json:"show"`
	Fingerprint string `json:"fingerprint"`
	ServerName  string `json:"serverName"`
	PublicKey   string `json:"publicKey"`
	ShortID     string `json:"shortId"`
	SpiderX     string `json:"spiderX"`
}

// XHTTPSettings configures Xray's XHTTP transport options.
type XHTTPSettings struct {
	Host          string             `json:"host,omitempty"`
	Mode          string             `json:"mode"`
	Path          string             `json:"path"`
	XPaddingBytes string             `json:"xPaddingBytes"`
	XMux          *XHTTPXMuxSettings `json:"xmux,omitempty"`
}

// XHTTPXMuxSettings configures Xray XHTTP connection/stream multiplexing and keepalive.
type XHTTPXMuxSettings struct {
	MaxConcurrency   string `json:"maxConcurrency,omitempty"`
	MaxConnections   string `json:"maxConnections,omitempty"`
	CMaxReuseTimes   string `json:"cMaxReuseTimes,omitempty"`
	HMaxRequestTimes string `json:"hMaxRequestTimes,omitempty"`
	HMaxReusableSecs string `json:"hMaxReusableSecs,omitempty"`
	HKeepAlivePeriod int64  `json:"hKeepAlivePeriod,omitempty"`
}

// SockoptSettings configures low-level socket flags such as v6only, PROXY protocol, dialerProxy, keepalive, fast open, and domainStrategy.
type SockoptSettings struct {
	V6Only               bool   `json:"v6only,omitempty"`
	AcceptProxyProtocol  bool   `json:"acceptProxyProtocol,omitempty"`
	DialerProxy          string `json:"dialerProxy,omitempty"`
	DomainStrategy       string `json:"domainStrategy,omitempty"`
	TCPKeepAliveInterval int    `json:"tcpKeepAliveInterval,omitempty"`
	TCPKeepAliveIdle     int    `json:"tcpKeepAliveIdle,omitempty"`
	TCPFastOpen          *bool  `json:"tcpFastOpen,omitempty"`
}

// SniffingConfig enables protocol sniffing for BitTorrent/private-IP blocking.
type SniffingConfig struct {
	Enabled      bool     `json:"enabled"`
	DestOverride []string `json:"destOverride"`
	RouteOnly    bool     `json:"routeOnly,omitempty"`
}

// RoutingConfig defines Xray's fail-closed routing table.
type RoutingConfig struct {
	DomainStrategy string           `json:"domainStrategy"`
	Balancers      []BalancerConfig `json:"balancers,omitempty"`
	Rules          []RoutingRule    `json:"rules"`
}

// BalancerConfig defines a native Xray routing balancer with primary preference and fallbackTag.
type BalancerConfig struct {
	Tag         string                  `json:"tag"`
	Selector    []string                `json:"selector"`
	Strategy    *BalancerStrategyConfig `json:"strategy,omitempty"`
	FallbackTag string                  `json:"fallbackTag,omitempty"`
}

// BalancerStrategyConfig configures the outbound selection strategy of a BalancerConfig.
type BalancerStrategyConfig struct {
	Type string `json:"type"`
}

// RoutingRule represents one field rule in Xray routing.
type RoutingRule struct {
	Type        string   `json:"type"`
	InboundTag  []string `json:"inboundTag,omitempty"`
	User        []string `json:"user,omitempty"`
	Domain      []string `json:"domain,omitempty"`
	IP          []string `json:"ip,omitempty"`
	Protocol    []string `json:"protocol,omitempty"`
	Network     string   `json:"network,omitempty"`
	OutboundTag string   `json:"outboundTag,omitempty"`
	BalancerTag string   `json:"balancerTag,omitempty"`
}
