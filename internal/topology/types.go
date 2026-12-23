package topology

import "github.com/prorok210/waygate/internal/upstream"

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

	FormatJSON    = "json"
	FormatHAProxy = "haproxy"

	InboundNetworkTCP  = "tcp"
	InboundNetworkUDP  = "udp"
	InboundNetworkBoth = "both"

	ListenScopePublic   = "public"
	ListenScopeLoopback = "loopback"

	// SNIRoutingAuto enables SNI inspection only when >1 chain shares (node, port).
	SNIRoutingAuto = "auto"
	// SNIRoutingAlways always emits SNI inspection even for a single chain on a port.
	SNIRoutingAlways = "always"
	// SNIRoutingOff disables SNI routing (fails closed if multiple chains share a port).
	SNIRoutingOff = "off"

	// MaxTemplateBytes caps template payloads at 1 MiB.
	MaxTemplateBytes = 1 << 20
	// MaxRawConfigBytes caps raw wire config payloads at 1 MiB.
	MaxRawConfigBytes = 1 << 20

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
	DefaultCongestionControl           = "bbr"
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

// NodeConfig holds the core-agnostic domain configuration of a cluster node
// required to compile multi-hop chains, render core wire configs, and build subscriptions.
// RealityPrivateKey is expected to be decrypted in memory by the caller and is never logged.
type NodeConfig struct {
	ID           int64
	Name         string
	PublicIPv4   string
	PublicIPv6   string
	PublicDomain string
	PublishIPv6  bool
	WGIP         string
	RealityMode  string
	RealitySNI   string
	RealityDest  string
	CoverTLSPort int
	// ExitSNIMux places the primary client listener on DirectPort instead of port 443
	// so it can run behind an external SNI multiplexer.
	ExitSNIMux                  bool
	DirectPort                  int
	TransitPort                 int
	RealityPrivateKey           string
	RealityPublicKey            string
	RealityShortID              string
	HostLabelBase               string
	ClientTransport             string
	TransitTransport            string
	Fingerprint                 string
	SpiderX                     string
	DomainStrategy              string
	SniffingMode                string
	SniffingDestOverride        []string
	SniffingRouteOnly           bool
	BlockPrivateIPs             string
	TransitXHTTPXMux            *XHTTPXMuxSettings
	TransitTCPKeepAliveInterval *int
	CoreType                    string
	CoreConfigJSON              string
	ConfigMode                  string
	ConfigTemplate              string
	TLSCertsDir                 string
	Enabled                     bool
}

// ChainHopConfig describes a single hop in a multi-hop chain (hop_order 0..15).
type ChainHopConfig struct {
	HopOrder                  int
	Kind                      string
	NodeID                    int64
	GatewayID                 int64
	GatewayConfig             *upstream.NormalizedConfig
	TransitFamily             string
	TransitInboundTag         string
	FallbackTransitInboundTag string
	TransitUUID               string
	PoolGroup                 string
	PoolStrategy              string
	TransitProtocol           string
}

// ChainConfig describes an ordered 1..16-hop proxy chain and its egress mode.
type ChainConfig struct {
	ID               int64
	Name             string
	Label            string
	EntryPort        int
	ClientInboundTag string
	EgressMode       string
	GatewayID        int64
	GatewayConfig    *upstream.NormalizedConfig
	Enabled          bool
	Hops             []ChainHopConfig
}

// SubscriptionBinding binds a subscription to a chain with a per-chain client UUID.
type SubscriptionBinding struct {
	XrayEmail  string
	SubToken   string
	ChainID    int64
	ClientUUID string
	Status     string
	Enabled    bool
}

// ClusterState aggregates all cluster inputs needed to deterministically compile
// topology IR and render any node's core configuration.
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
	RoutingProfiles             []RoutingProfileConfig
	NodeRoutingProfiles         map[int64][]NodeRoutingProfileBinding
	RoutingGatewayConfigs       map[int64]*upstream.NormalizedConfig
}

// XHTTPXMuxSettings configures XHTTP connection/stream multiplexing and keepalive.
type XHTTPXMuxSettings struct {
	MaxConcurrency   string `json:"maxConcurrency,omitempty"`
	MaxConnections   string `json:"maxConnections,omitempty"`
	CMaxReuseTimes   string `json:"cMaxReuseTimes,omitempty"`
	HMaxRequestTimes string `json:"hMaxRequestTimes,omitempty"`
	HMaxReusableSecs string `json:"hMaxReusableSecs,omitempty"`
	HKeepAlivePeriod int64  `json:"hKeepAlivePeriod,omitempty"`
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
	Family                   string                  `json:"family"`
	ClientUUID               string                  `json:"client_uuid,omitempty"`
	ChainID                  int64                   `json:"chain_id,omitempty"`
	ChainLabel               string                  `json:"chain_label,omitempty"`
	SourceCoreType           string                  `json:"source_core_type,omitempty"`
	EntryCoreType            string                  `json:"entry_core_type,omitempty"`
}

// InboundUser describes a single VLESS client entry for live user sync.
type InboundUser struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
	Flow  string `json:"flow,omitempty"`
}

// InboundUserList maps a client inbound tag to its expected live users.
type InboundUserList struct {
	Tag   string        `json:"tag"`
	Users []InboundUser `json:"users"`
}

// VLESSClient represents a single client user credential in compiled chain IR.
type VLESSClient struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Level int    `json:"level"`
	Flow  string `json:"flow,omitempty"`
}

// SockoptSettings configures low-level socket flags such as v6only, PROXY protocol,
// dialerProxy, keepalive, fast open, and domainStrategy.
type SockoptSettings struct {
	V6Only               bool   `json:"v6only,omitempty"`
	AcceptProxyProtocol  bool   `json:"acceptProxyProtocol,omitempty"`
	DialerProxy          string `json:"dialerProxy,omitempty"`
	DomainStrategy       string `json:"domainStrategy,omitempty"`
	TCPKeepAliveInterval int    `json:"tcpKeepAliveInterval,omitempty"`
	TCPKeepAliveIdle     int    `json:"tcpKeepAliveIdle,omitempty"`
	TCPFastOpen          *bool  `json:"tcpFastOpen,omitempty"`
}

// TransportDefaults holds resolved cluster-level transport and API defaults.
type TransportDefaults struct {
	APIPort          int
	XHTTPPath        string
	XHTTPMode        string
	XPadding         string
	FP               string
	SpiderX          string
	TransitXMux      *XHTTPXMuxSettings
	TransitKeepAlive *int
}

// MasqueradeCloneable allows core-specific masquerade payloads to be carried opaquely
// in core-agnostic topology IR while preserving safe deep-cloning.
type MasqueradeCloneable interface {
	CloneAny() any
}

// CloneMasquerade deep-clones a masquerade payload if it implements MasqueradeCloneable.
func CloneMasquerade(m any) any {
	if m == nil {
		return nil
	}
	if cloner, ok := m.(MasqueradeCloneable); ok {
		return cloner.CloneAny()
	}
	return m
}
