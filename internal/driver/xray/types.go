package xray

import (
	"encoding/json"

	"github.com/prorok210/waygate/internal/topology"
)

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
	Clients    []topology.VLESSClient `json:"clients"`
	Decryption string                 `json:"decryption"`
}

// StreamSettings configures XHTTP/WS/gRPC/HTTPUpgrade + REALITY/TLS/none transport and socket options.
type StreamSettings struct {
	Network             string                    `json:"network"`
	Security            string                    `json:"security"`
	RealitySettings     *RealityServerSettings    `json:"realitySettings,omitempty"`
	TLSSettings         *TLSServerSettings        `json:"tlsSettings,omitempty"`
	XHTTPSettings       *XHTTPSettings            `json:"xhttpSettings,omitempty"`
	WSSettings          *WSSettings               `json:"wsSettings,omitempty"`
	GRPCSettings        *GRPCSettings             `json:"grpcSettings,omitempty"`
	HTTPUpgradeSettings *HTTPUpgradeSettings      `json:"httpupgradeSettings,omitempty"`
	Sockopt             *topology.SockoptSettings `json:"sockopt,omitempty"`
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
	Network             string                    `json:"network"`
	Security            string                    `json:"security"`
	RealitySettings     *RealityClientSettings    `json:"realitySettings,omitempty"`
	TLSSettings         *TLSClientSettings        `json:"tlsSettings,omitempty"`
	XHTTPSettings       *XHTTPSettings            `json:"xhttpSettings,omitempty"`
	WSSettings          *WSSettings               `json:"wsSettings,omitempty"`
	GRPCSettings        *GRPCSettings             `json:"grpcSettings,omitempty"`
	HTTPUpgradeSettings *HTTPUpgradeSettings      `json:"httpupgradeSettings,omitempty"`
	Sockopt             *topology.SockoptSettings `json:"sockopt,omitempty"`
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
	Host          string                      `json:"host,omitempty"`
	Mode          string                      `json:"mode"`
	Path          string                      `json:"path"`
	XPaddingBytes string                      `json:"xPaddingBytes"`
	XMux          *topology.XHTTPXMuxSettings `json:"xmux,omitempty"`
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
	Port        string   `json:"port,omitempty"`
	Protocol    []string `json:"protocol,omitempty"`
	Network     string   `json:"network,omitempty"`
	OutboundTag string   `json:"outboundTag,omitempty"`
	BalancerTag string   `json:"balancerTag,omitempty"`
}
