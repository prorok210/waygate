package upstream

import (
	"errors"
	"net/netip"
	"time"
)

// Supported normalized upstream protocols matching docs/ARCHITECTURE.md.
const (
	ProtocolVLESS       = "vless"
	ProtocolVMess       = "vmess"
	ProtocolTrojan      = "trojan"
	ProtocolShadowsocks = "shadowsocks"
	ProtocolSOCKS       = "socks"
	ProtocolHTTP        = "http"
	ProtocolWireGuard   = "wireguard"
)

// Operational limits.
const (
	MaxInputBytes        = 64 * 1024
	MaxVMessPayloadBytes = 32 * 1024
	MaxXHTTPExtraBytes   = 4 * 1024
	MaxNameRunes         = 128
	MaxTagLen            = 64
	MaxProbeTimeout      = 10 * time.Second
	DefaultProbeTimeout  = 10 * time.Second
	DefaultRevertTimeout = 15 * time.Second
	DefaultWireGuardMTU  = 1420
	MinWireGuardMTU      = 1280
	MaxWireGuardMTU      = 9000
)

// Sentinel errors returned by parser, validator, and outbound builder.
// All error strings produced in this package are strictly sanitized and never
// echo credentials, keys, UUIDs, or raw upstream URIs.
var (
	ErrInvalidConfig       = errors.New("upstream: invalid config")
	ErrUnsupportedProtocol = errors.New("upstream: unsupported protocol")
	ErrForbiddenAddress    = errors.New("upstream: forbidden target address")
	ErrClusterIPForbidden  = errors.New("upstream: target matches cluster node IP")
	ErrNestedProxyChain    = errors.New("upstream: nested proxy chain is forbidden")
	ErrInsecureTLS         = errors.New("upstream: insecure TLS bypass is forbidden")
	ErrInvalidCredentials  = errors.New("upstream: invalid credentials")
	ErrInvalidPort         = errors.New("upstream: invalid port")
	ErrInvalidTag          = errors.New("upstream: invalid outbound tag")
	ErrNotFound            = errors.New("upstream: not found")
	ErrProbeFailed         = errors.New("upstream: exit probe failed")
)

// ValidateOptions configures fail-closed target validation.
type ValidateOptions struct {
	// ClusterIPs lists IP addresses belonging to nodes of this cluster.
	// Any upstream targeting a cluster IP is rejected to prevent routing loops.
	ClusterIPs []netip.Addr

	// ResolveIPs is an optional DNS resolver hook. When non-nil, hostname targets
	// are resolved and every returned IP is validated against forbidden ranges
	// and ClusterIPs (failing closed on resolution error or empty results).
	// Left nil by default so static parsing never performs network I/O.
	ResolveIPs func(host string) ([]netip.Addr, error)
}

// Summary holds strictly non-sensitive metadata safe for database storage,
// API responses, UI display, and audit logs.
// It MUST NEVER contain passwords, private keys, preshared keys, UUIDs, or tokens.
type Summary struct {
	Protocol  string `json:"protocol"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Transport string `json:"transport"`
	Security  string `json:"security"`
	SNI       string `json:"sni,omitempty"`
}

// ParsedUpstream is the validated result of ParseAndValidate.
type ParsedUpstream struct {
	Protocol         string
	Name             string
	NormalizedConfig string
	Summary          Summary

	spec *normalizedSpec
}

// normalizedSpec is the canonical internal representation serialized into
// NormalizedConfig (for encrypted storage in external_gateways.config_enc).
type normalizedSpec struct {
	Version   int            `json:"v"`
	Protocol  string         `json:"protocol"`
	Host      string         `json:"host"`
	Port      int            `json:"port"`
	VLESS     *vlessSpec     `json:"vless,omitempty"`
	VMess     *vmessSpec     `json:"vmess,omitempty"`
	Trojan    *trojanSpec    `json:"trojan,omitempty"`
	SS        *ssSpec        `json:"shadowsocks,omitempty"`
	SOCKS     *socksSpec     `json:"socks,omitempty"`
	HTTP      *httpSpec      `json:"http,omitempty"`
	WireGuard *wireGuardSpec `json:"wireguard,omitempty"`
}

type streamSpec struct {
	Network     string          `json:"network"`
	Security    string          `json:"security"`
	SNI         string          `json:"sni,omitempty"`
	Fingerprint string          `json:"fp,omitempty"`
	ALPN        []string        `json:"alpn,omitempty"`
	PublicKey   string          `json:"pbk,omitempty"`
	ShortID     string          `json:"sid,omitempty"`
	SpiderX     string          `json:"spx,omitempty"`
	Path        string          `json:"path,omitempty"`
	Host        string          `json:"host,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	ServiceName string          `json:"service_name,omitempty"`
	Authority   string          `json:"authority,omitempty"`
	XHTTPExtra  *xhttpExtraSpec `json:"xhttp_extra,omitempty"`
}

type xhttpExtraSpec struct {
	XPaddingBytes        string         `json:"x_padding_bytes,omitempty"`
	ScMaxEachPostBytes   string         `json:"sc_max_each_post_bytes,omitempty"`
	ScMinPostsIntervalMs string         `json:"sc_min_posts_interval_ms,omitempty"`
	ScMaxBufferedPosts   int64          `json:"sc_max_buffered_posts,omitempty"`
	NoGRPCHeader         bool           `json:"no_grpc_header,omitempty"`
	NoSSEHeader          bool           `json:"no_sse_header,omitempty"`
	XMux                 *xhttpXMuxSpec `json:"xmux,omitempty"`
}

type xhttpXMuxSpec struct {
	MaxConcurrency   string `json:"max_concurrency,omitempty"`
	MaxConnections   string `json:"max_connections,omitempty"`
	CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`
	HMaxRequestTimes string `json:"h_max_request_times,omitempty"`
	HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`
	HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`
}

type vlessSpec struct {
	UUID   string     `json:"uuid"`
	Flow   string     `json:"flow,omitempty"`
	Stream streamSpec `json:"stream"`
}

type vmessSpec struct {
	UUID     string     `json:"uuid"`
	AlterID  int        `json:"alter_id"`
	Security string     `json:"security"`
	Stream   streamSpec `json:"stream"`
}

type trojanSpec struct {
	Password string     `json:"password"`
	Stream   streamSpec `json:"stream"`
}

type ssSpec struct {
	Method   string `json:"method"`
	Password string `json:"password"`
}

type socksSpec struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type httpSpec struct {
	Username string      `json:"username,omitempty"`
	Password string      `json:"password,omitempty"`
	TLS      bool        `json:"tls,omitempty"`
	Stream   *streamSpec `json:"stream,omitempty"`
}

type wireGuardSpec struct {
	PrivateKey   string   `json:"private_key"`
	PublicKey    string   `json:"public_key"`
	PresharedKey string   `json:"preshared_key,omitempty"`
	Addresses    []string `json:"addresses"`
	AllowedIPs   []string `json:"allowed_ips"`
	MTU          int      `json:"mtu"`
	Reserved     []int    `json:"reserved,omitempty"`
	KeepAlive    int      `json:"keep_alive,omitempty"`
}

// ProbeResult captures the outcome of an isolated gateway probe.
type ProbeResult struct {
	OK       bool      `json:"ok"`
	RTTMs    int64     `json:"rtt_ms"`
	EgressIP string    `json:"egress_ip,omitempty"`
	Error    string    `json:"error,omitempty"`
	ProbedAt time.Time `json:"probed_at,omitempty"`
}
