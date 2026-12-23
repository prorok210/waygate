package xray

// XrayXMuxConfig configures XHTTP stream/connection multiplexing in XrayCoreConfig.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type XrayXMuxConfig struct {
	MaxConcurrency   string `json:"max_concurrency,omitempty"`
	MaxConnections   string `json:"max_connections,omitempty"`
	CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`
	HMaxRequestTimes string `json:"h_max_request_times,omitempty"`
	HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`
}

// XraySockoptConfig configures low-level socket options in XrayCoreConfig.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type XraySockoptConfig struct {
	TCPKeepAliveInterval *int  `json:"tcp_keep_alive_interval,omitempty"`
	TCPKeepAliveIdle     *int  `json:"tcp_keep_alive_idle,omitempty"`
	TCPFastOpen          *bool `json:"tcp_fast_open,omitempty"`
	AcceptProxyProtocol  *bool `json:"accept_proxy_protocol,omitempty"`
}

// XraySniffingConfig configures inbound sniffing in XrayCoreConfig.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type XraySniffingConfig struct {
	Enabled      string   `json:"enabled,omitempty"` // "auto" | "true" | "false"
	DestOverride []string `json:"dest_override,omitempty"`
	RouteOnly    *bool    `json:"route_only,omitempty"`
}

// XrayXHTTPDownloadConfig configures structured XHTTP Split (downloadSettings) parameters
// in XrayCoreConfig.
//
//nolint:revive // exported name preserved from internal/core schema extraction.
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
//
//nolint:revive // exported name preserved from internal/core schema extraction.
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
//
//nolint:revive // exported name preserved from internal/core schema extraction.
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
//
//nolint:revive // exported name preserved from internal/core schema extraction.
type XrayCoreConfig struct {
	ClientTransport         string   `json:"client_transport,omitempty"`
	TransitTransport        string   `json:"transit_transport,omitempty"`
	TransitSecurityMode     string   `json:"transit_security_mode,omitempty"`
	TransitTLSCertSource    string   `json:"transit_tls_cert_source,omitempty"`
	TransitTLSACMEChallenge string   `json:"transit_tls_acme_challenge,omitempty"`
	TransitTLSCertFile      string   `json:"transit_tls_cert_file,omitempty"`
	TransitTLSKeyFile       string   `json:"transit_tls_key_file,omitempty"`
	TransitSNI              string   `json:"transit_sni,omitempty"`
	TransitALPN             []string `json:"transit_alpn,omitempty"`
	TransitNoneListenAddr   string   `json:"transit_none_listen_addr,omitempty"`
	TransitCDNHost          string   `json:"transit_cdn_host,omitempty"`
	TransitCDNPort          int      `json:"transit_cdn_port,omitempty"`
	TransitXHTTPPath        string   `json:"transit_xhttp_path,omitempty"`
	TransitXHTTPMode        string   `json:"transit_xhttp_mode,omitempty"`
	TransitXHTTPHost        string   `json:"transit_xhttp_host,omitempty"`
	TransitWSPath           string   `json:"transit_ws_path,omitempty"`
	TransitWSHost           string   `json:"transit_ws_host,omitempty"`
	TransitGRPCServiceName  string   `json:"transit_grpc_service_name,omitempty"`
	TransitHTTPUpgradePath  string   `json:"transit_httpupgrade_path,omitempty"`
	TransitHTTPUpgradeHost  string   `json:"transit_httpupgrade_host,omitempty"`
	SecurityMode            string   `json:"security_mode,omitempty"`
	TLSCertSource           string   `json:"tls_cert_source,omitempty"`
	TLSACMEChallenge        string   `json:"tls_acme_challenge,omitempty"`
	TLSCertFile             string   `json:"tls_cert_file,omitempty"`
	TLSKeyFile              string   `json:"tls_key_file,omitempty"`
	TLSSNI                  string   `json:"tls_sni,omitempty"`
	TLSALPN                 []string `json:"tls_alpn,omitempty"`
	TLSRejectUnknownSNI     *bool    `json:"tls_reject_unknown_sni,omitempty"`
	NoneListenAddr          string   `json:"none_listen_addr,omitempty"`
	CDNHost                 string   `json:"cdn_host,omitempty"`
	CDNPort                 int      `json:"cdn_port,omitempty"`
	RealityMode             string   `json:"reality_mode,omitempty"`
	RealitySNI              string   `json:"reality_sni,omitempty"`
	RealityDest             string   `json:"reality_dest,omitempty"`
	CoverTLSPort            int      `json:"cover_tls_port,omitempty"`
	// ExitSNIMux places the primary client listener on DirectPort instead of port 443
	// so it can run behind an external SNI multiplexer.
	ExitSNIMux            *bool                      `json:"exit_sni_mux,omitempty"`
	DirectPort            int                        `json:"direct_port,omitempty"`
	TransitPort           int                        `json:"transit_port,omitempty"`
	ShortIDs              []string                   `json:"short_ids,omitempty"`
	ClientFingerprint     string                     `json:"client_fingerprint,omitempty"`
	SpiderX               string                     `json:"spider_x,omitempty"`
	XHTTPPath             string                     `json:"xhttp_path,omitempty"`
	XHTTPMode             string                     `json:"xhttp_mode,omitempty"`
	XHTTPHost             string                     `json:"xhttp_host,omitempty"`
	XPaddingBytes         string                     `json:"x_padding_bytes,omitempty"`
	XHTTPDownload         *XrayXHTTPDownloadConfig   `json:"xhttp_download,omitempty"`
	XMux                  *XrayXMuxConfig            `json:"xmux,omitempty"`
	TransitXMux           *XrayXMuxConfig            `json:"transit_xmux,omitempty"`
	Sockopt               *XraySockoptConfig         `json:"sockopt,omitempty"`
	DomainStrategy        string                     `json:"domain_strategy,omitempty"`
	Sniffing              *XraySniffingConfig        `json:"sniffing,omitempty"`
	BlockPrivateIPs       string                     `json:"block_private_ips,omitempty"`
	WSPath                string                     `json:"ws_path,omitempty"`
	WSHost                string                     `json:"ws_host,omitempty"`
	GRPCServiceName       string                     `json:"grpc_service_name,omitempty"`
	HTTPUpgradePath       string                     `json:"httpupgrade_path,omitempty"`
	HTTPUpgradeHost       string                     `json:"httpupgrade_host,omitempty"`
	PrimaryInboundEnabled *bool                      `json:"primary_inbound_enabled,omitempty"`
	ClientInbounds        []XrayClientInboundConfig  `json:"client_inbounds,omitempty"`
	TransitInbounds       []XrayTransitInboundConfig `json:"transit_inbounds,omitempty"`
}

// EffectivePrimaryInboundEnabled reports whether the node's primary client inbound is enabled (nil defaults to true).
func (c XrayCoreConfig) EffectivePrimaryInboundEnabled() bool {
	return c.PrimaryInboundEnabled == nil || *c.PrimaryInboundEnabled
}
