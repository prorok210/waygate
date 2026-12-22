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

	defaultHAProxyListenPort       = 443
	defaultHAProxyMaxConn          = 4096
	defaultHAProxyTimeoutConnectMS = 5000
	defaultHAProxyTimeoutClientSec = 300
	defaultHAProxyTimeoutServerSec = 300
	defaultHAProxyTimeoutTunnelSec = 3600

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
	ID                          int64
	Name                        string
	PublicIPv4                  string
	PublicIPv6                  string
	PublicDomain                string
	PublishIPv6                 bool
	WGIP                        string
	RealityMode                 string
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

// XrayXMuxConfig configures XHTTP stream/connection multiplexing in XrayCoreConfig.
type XrayXMuxConfig struct {
	MaxConcurrency   string `json:"max_concurrency,omitempty"`
	MaxConnections   string `json:"max_connections,omitempty"`
	CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`
	HMaxRequestTimes string `json:"h_max_request_times,omitempty"`
	HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`
}

// XraySockoptConfig configures low-level socket options in XrayCoreConfig.
type XraySockoptConfig struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval,omitempty"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle,omitempty"`
	TCPFastOpen          *bool `json:"tcp_fast_open,omitempty"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol,omitempty"`
}

// XraySniffingConfig configures inbound sniffing in XrayCoreConfig.
type XraySniffingConfig struct {
	Enabled      string   `json:"enabled,omitempty"`
	DestOverride []string `json:"dest_override,omitempty"`
	RouteOnly    *bool    `json:"route_only,omitempty"`
}

// XrayXHTTPDownloadConfig configures structured XHTTP Split (downloadSettings) parameters.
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

// XrayClientInboundConfig defines an additional named client listener on an Xray node.
type XrayClientInboundConfig struct {
	Tag                 string                   `json:"tag"`
	Label               string                   `json:"label,omitempty"`
	Enabled             *bool                    `json:"enabled,omitempty"`
	Port                int                      `json:"port"`
	Transport           string                   `json:"transport"`
	SecurityMode        string                   `json:"security_mode,omitempty"`
	BehindSNIMux        *bool                    `json:"behind_sni_mux,omitempty"`
	RealityMode         string                   `json:"reality_mode,omitempty"`
	RealitySNI          string                   `json:"reality_sni,omitempty"`
	RealityDest         string                   `json:"reality_dest,omitempty"`
	CoverTLSPort        int                      `json:"cover_tls_port,omitempty"`
	ShortIDs            []string                 `json:"short_ids,omitempty"`
	ClientFingerprint   string                   `json:"client_fingerprint,omitempty"`
	SpiderX             string                   `json:"spider_x,omitempty"`
	TLSCertSource       string                   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge    string                   `json:"tls_acme_challenge,omitempty"`
	TLSCertFile         string                   `json:"tls_cert_file,omitempty"`
	TLSKeyFile          string                   `json:"tls_key_file,omitempty"`
	TLSSNI              string                   `json:"tls_sni,omitempty"`
	TLSALPN             []string                 `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI *bool                    `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr      string                   `json:"none_listen_addr,omitempty"`
	CDNHost             string                   `json:"cdn_host,omitempty"`
	CDNPort             int                      `json:"cdn_port,omitempty"`
	XHTTPPath           string                   `json:"xhttp_path,omitempty"`
	XHTTPMode           string                   `json:"xhttp_mode,omitempty"`
	XHTTPHost           string                   `json:"xhttp_host,omitempty"`
	XPaddingBytes       string                   `json:"x_padding_bytes,omitempty"`
	XMux                *XrayXMuxConfig          `json:"xmux,omitempty"`
	XHTTPDownload       *XrayXHTTPDownloadConfig `json:"xhttp_download,omitempty"`
	WSPath              string                   `json:"ws_path,omitempty"`
	WSHost              string                   `json:"ws_host,omitempty"`
	GRPCServiceName     string                   `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath     string                   `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost     string                   `json:"httpupgrade_host,omitempty"`
	AcceptProxyProtocol *bool                    `json:"accept_proxy_protocol,omitempty"`
}

// EffectiveEnabled reports whether the inbound is enabled (nil defaults to true).
func (c XrayClientInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// EffectiveBehindSNIMux reports whether behind_sni_mux is enabled (nil defaults to false).
func (c XrayClientInboundConfig) EffectiveBehindSNIMux() bool {
	return c.BehindSNIMux != nil && *c.BehindSNIMux
}

// XrayTransitInboundConfig defines an additional named transit listener on an Xray node.
type XrayTransitInboundConfig struct {
	Tag               string          `json:"tag"`
	Label             string          `json:"label,omitempty"`
	Enabled           *bool           `json:"enabled,omitempty"`
	Port              int             `json:"port"`
	Transport         string          `json:"transport"`
	SecurityMode      string          `json:"security_mode,omitempty"`
	RealityMode       string          `json:"reality_mode,omitempty"`
	RealitySNI        string          `json:"reality_sni,omitempty"`
	RealityDest       string          `json:"reality_dest,omitempty"`
	CoverTLSPort      int             `json:"cover_tls_port,omitempty"`
	ShortIDs          []string        `json:"short_ids,omitempty"`
	ClientFingerprint string          `json:"client_fingerprint,omitempty"`
	SpiderX           string          `json:"spider_x,omitempty"`
	TLSCertSource     string          `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge  string          `json:"tls_acme_challenge,omitempty"`
	TLSCertFile       string          `json:"tls_cert_file,omitempty"`
	TLSKeyFile        string          `json:"tls_key_file,omitempty"`
	TLSSNI            string          `json:"tls_sni,omitempty"`
	TLSALPN           []string        `json:"tls_alpn,omitempty"`
	NoneListenAddr    string          `json:"none_listen_addr,omitempty"`
	CDNHost           string          `json:"cdn_host,omitempty"`
	CDNPort           int             `json:"cdn_port,omitempty"`
	XHTTPPath         string          `json:"xhttp_path,omitempty"`
	XHTTPMode         string          `json:"xhttp_mode,omitempty"`
	XHTTPHost         string          `json:"xhttp_host,omitempty"`
	XMux              *XrayXMuxConfig `json:"xmux,omitempty"`
	WSPath            string          `json:"ws_path,omitempty"`
	WSHost            string          `json:"ws_host,omitempty"`
	GRPCServiceName   string          `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath   string          `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost   string          `json:"httpupgrade_host,omitempty"`
}

// EffectiveEnabled reports whether the transit inbound is enabled (nil defaults to true).
func (c XrayTransitInboundConfig) EffectiveEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// XrayCoreConfig represents the structured JSON configuration schema for Xray nodes.
type XrayCoreConfig struct {
	ClientTransport         string                     `json:"client_transport,omitempty"`
	TransitTransport        string                     `json:"transit_transport,omitempty"`
	TransitSecurityMode     string                     `json:"transit_security_mode,omitempty"`
	TransitTLSCertSource    string                     `json:"transit_tls_cert_source,omitempty"`
	TransitTLSACMEChallenge string                     `json:"transit_tls_acme_challenge,omitempty"`
	TransitTLSCertFile      string                     `json:"transit_tls_cert_file,omitempty"`
	TransitTLSKeyFile       string                     `json:"transit_tls_key_file,omitempty"`
	TransitSNI              string                     `json:"transit_sni,omitempty"`
	TransitALPN             []string                   `json:"transit_alpn,omitempty"`
	TransitNoneListenAddr   string                     `json:"transit_none_listen_addr,omitempty"`
	TransitCDNHost          string                     `json:"transit_cdn_host,omitempty"`
	TransitCDNPort          int                        `json:"transit_cdn_port,omitempty"`
	TransitXHTTPPath        string                     `json:"transit_xhttp_path,omitempty"`
	TransitXHTTPMode        string                     `json:"transit_xhttp_mode,omitempty"`
	TransitXHTTPHost        string                     `json:"transit_xhttp_host,omitempty"`
	TransitWSPath           string                     `json:"transit_ws_path,omitempty"`
	TransitWSHost           string                     `json:"transit_ws_host,omitempty"`
	TransitGRPCServiceName  string                     `json:"transit_grpc_service_name,omitempty"`
	TransitHTTPUpgradePath  string                     `json:"transit_httpupgrade_path,omitempty"`
	TransitHTTPUpgradeHost  string                     `json:"transit_httpupgrade_host,omitempty"`
	SecurityMode            string                     `json:"security_mode,omitempty"`
	TLSCertSource           string                     `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge        string                     `json:"tls_acme_challenge,omitempty"`
	TLSCertFile             string                     `json:"tls_cert_file,omitempty"`
	TLSKeyFile              string                     `json:"tls_key_file,omitempty"`
	TLSSNI                  string                     `json:"tls_sni,omitempty"`
	TLSALPN                 []string                   `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI     *bool                      `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr          string                     `json:"none_listen_addr,omitempty"`
	CDNHost                 string                     `json:"cdn_host,omitempty"`
	CDNPort                 int                        `json:"cdn_port,omitempty"`
	RealityMode             string                     `json:"reality_mode,omitempty"`
	RealitySNI              string                     `json:"reality_sni,omitempty"`
	RealityDest             string                     `json:"reality_dest,omitempty"`
	CoverTLSPort            int                        `json:"cover_tls_port,omitempty"`
	ExitSNIMux              *bool                      `json:"exit_sni_mux,omitempty"`
	DirectPort              int                        `json:"direct_port,omitempty"`
	TransitPort             int                        `json:"transit_port,omitempty"`
	ShortIDs                []string                   `json:"short_ids,omitempty"`
	ClientFingerprint       string                     `json:"client_fingerprint,omitempty"`
	SpiderX                 string                     `json:"spider_x,omitempty"`
	XHTTPPath               string                     `json:"xhttp_path,omitempty"`
	XHTTPMode               string                     `json:"xhttp_mode,omitempty"`
	XHTTPHost               string                     `json:"xhttp_host,omitempty"`
	XPaddingBytes           string                     `json:"x_padding_bytes,omitempty"`
	XHTTPDownload           *XrayXHTTPDownloadConfig   `json:"xhttp_download,omitempty"`
	XMux                    *XrayXMuxConfig            `json:"xmux,omitempty"`
	TransitXMux             *XrayXMuxConfig            `json:"transit_xmux,omitempty"`
	Sockopt                 *XraySockoptConfig         `json:"sockopt,omitempty"`
	DomainStrategy          string                     `json:"domain_strategy,omitempty"`
	Sniffing                *XraySniffingConfig        `json:"sniffing,omitempty"`
	BlockPrivateIPs         string                     `json:"block_private_ips,omitempty"`
	WSPath                  string                     `json:"ws_path,omitempty"`
	WSHost                  string                     `json:"ws_host,omitempty"`
	GRPCServiceName         string                     `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath         string                     `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost         string                     `json:"httpupgrade_host,omitempty"`
	PrimaryInboundEnabled   *bool                      `json:"primary_inbound_enabled,omitempty"`
	ClientInbounds          []XrayClientInboundConfig  `json:"client_inbounds,omitempty"`
	TransitInbounds         []XrayTransitInboundConfig `json:"transit_inbounds,omitempty"`
}

// EffectivePrimaryInboundEnabled reports whether the node's primary client inbound is enabled (nil defaults to true).
func (c XrayCoreConfig) EffectivePrimaryInboundEnabled() bool {
	return c.PrimaryInboundEnabled == nil || *c.PrimaryInboundEnabled
}

// HAProxyCoreConfig represents the structured JSON configuration for HAProxy L4 nodes.
type HAProxyCoreConfig struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
}

// HAProxyTemplateOverrides defines the allowlisted JSON template overrides supported in template mode.
type HAProxyTemplateOverrides struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
	NbThread          int    `json:"nbthread,omitempty"`
	Retries           *int   `json:"retries,omitempty"`
	Balance           string `json:"balance,omitempty"`
	OptionRedispatch  *bool  `json:"option_redispatch,omitempty"`
}

// EffectiveBindIPv4 returns whether IPv4 frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv4() bool { return boolPtrOrDefault(c.BindIPv4, true) }

// EffectiveBindIPv6 returns whether IPv6 v6only frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv6() bool { return boolPtrOrDefault(c.BindIPv6, true) }

// EffectiveDefaultListenPort returns the default frontend listen port (default 443).
func (c HAProxyCoreConfig) EffectiveDefaultListenPort() int {
	return intValOrDefault(c.DefaultListenPort, defaultHAProxyListenPort)
}

// EffectiveSNIRoutingMode returns the normalized SNI routing mode (default "auto").
func (c HAProxyCoreConfig) EffectiveSNIRoutingMode() string {
	if c.SNIRoutingMode == "" {
		return SNIRoutingAuto
	}
	return c.SNIRoutingMode
}

// EffectiveSendProxyV2 returns whether backend server lines emit send-proxy-v2 (default false).
func (c HAProxyCoreConfig) EffectiveSendProxyV2() bool { return boolPtrOrDefault(c.SendProxyV2, false) }

// EffectiveTCPKA returns whether option tcpka is emitted (default true).
func (c HAProxyCoreConfig) EffectiveTCPKA() bool { return boolPtrOrDefault(c.TCPKA, true) }

// EffectiveSpliceAuto returns whether option splice-auto is emitted (default true).
func (c HAProxyCoreConfig) EffectiveSpliceAuto() bool { return boolPtrOrDefault(c.SpliceAuto, true) }

// EffectiveDontLogNull returns whether option dontlognull is emitted (default true).
func (c HAProxyCoreConfig) EffectiveDontLogNull() bool { return boolPtrOrDefault(c.DontLogNull, true) }

// EffectiveTCPLog returns whether option tcplog is emitted (default false).
func (c HAProxyCoreConfig) EffectiveTCPLog() bool { return boolPtrOrDefault(c.TCPLog, false) }

// EffectiveMaxConn returns global maxconn (default 4096).
func (c HAProxyCoreConfig) EffectiveMaxConn() int {
	return intValOrDefault(c.MaxConn, defaultHAProxyMaxConn)
}

// EffectiveTimeoutConnectMS returns timeout connect in ms (default 5000).
func (c HAProxyCoreConfig) EffectiveTimeoutConnectMS() int {
	return intValOrDefault(c.TimeoutConnectMS, defaultHAProxyTimeoutConnectMS)
}

// EffectiveTimeoutClientSec returns timeout client in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutClientSec() int {
	return intValOrDefault(c.TimeoutClientSec, defaultHAProxyTimeoutClientSec)
}

// EffectiveTimeoutServerSec returns timeout server in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutServerSec() int {
	return intValOrDefault(c.TimeoutServerSec, defaultHAProxyTimeoutServerSec)
}

// EffectiveTimeoutTunnelSec returns timeout tunnel in seconds (default 3600).
func (c HAProxyCoreConfig) EffectiveTimeoutTunnelSec() int {
	return intValOrDefault(c.TimeoutTunnelSec, defaultHAProxyTimeoutTunnelSec)
}

func boolPtrOrDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func intValOrDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}
