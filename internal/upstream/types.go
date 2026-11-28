package upstream

import (
	"context"
	"encoding/json"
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

// Supported egress slot modes matching docs/ARCHITECTURE.md.
const (
	SlotModeDirect    = "direct"
	SlotModeUpstream  = "upstream"
	SlotModeBlackhole = "blackhole"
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

// Sentinel errors returned by parser, validator, outbound builder, and manager.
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
	ErrReservedSlot        = errors.New("upstream: slot 0 is reserved for direct egress")
	ErrInvalidSlotMode     = errors.New("upstream: invalid slot mode")
	ErrSlotMismatch        = errors.New("upstream: upstream does not belong to slot")
	ErrProbeRequired       = errors.New("upstream: passing probe required before apply")
	ErrProbeFailed         = errors.New("upstream: exit probe failed")
	ErrProbeStale          = errors.New("upstream: last passing probe is stale")
	ErrNoRollbackTarget    = errors.New("upstream: no previous slot state to roll back to")
	ErrReconcileFailed     = errors.New("upstream: cluster reconcile failed")
	ErrRevertFailed        = errors.New("upstream: rollback after reconcile failure also failed")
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
// NormalizedConfig (for encrypted storage in upstreams.config_enc).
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

// Slot mirrors a row in egress_slots.
type Slot struct {
	Slot             int
	Mode             string
	ActiveUpstreamID *int64
	TransitUUID      string
	Label            string
	UpdatedAt        time.Time
}

// Upstream mirrors a row in upstreams.
type Upstream struct {
	ID                int64
	Slot              int
	Name              string
	Protocol          string
	ConfigEnc         string
	Summary           Summary
	SummaryJSON       string
	LastProbeOK       *bool
	LastProbeRTTMs    *int64
	LastProbeEgressIP string
	LastProbeAt       *time.Time
	LastProbeError    string
	CreatedAt         time.Time
}

// ProbeResult captures the outcome of an isolated exit probe.
type ProbeResult struct {
	OK       bool      `json:"ok"`
	RTTMs    int64     `json:"rtt_ms"`
	EgressIP string    `json:"egress_ip,omitempty"`
	Error    string    `json:"error,omitempty"`
	ProbedAt time.Time `json:"probed_at,omitempty"`
}

// HistoryEntry mirrors a row in upstream_history.
type HistoryEntry struct {
	ID         int64
	Slot       int
	UpstreamID *int64
	Mode       string
	AppliedBy  string
	AppliedAt  time.Time
}

// ApplyOptions controls pre-apply probing behavior and optional slot metadata
// updates for Manager.Apply.
// The zero value is fail-closed: it requires a prior passing probe on the upstream.
type ApplyOptions struct {
	// ProbeURL overrides ManagerConfig.DefaultProbeURL when RunProbe is true.
	ProbeURL string
	// ProbeTimeout overrides the probe timeout (clamped to <= MaxProbeTimeout).
	ProbeTimeout time.Duration
	// RunProbe executes a live probe immediately before applying and fails closed on failure.
	RunProbe bool
	// MaxProbeAge, if > 0 and RunProbe is false, rejects cached passing probes older than MaxProbeAge.
	MaxProbeAge time.Duration
	// SkipProbeCheck bypasses the probe gate ONLY when explicitly set to true (and RunProbe is false).
	SkipProbeCheck bool
	// Label, when non-nil, updates the slot's display label atomically with the transition.
	Label *string
}

// SetModeOptions controls optional slot metadata updates for Manager.SetSlotModeWithOptions.
type SetModeOptions struct {
	// Label, when non-nil, updates the slot's display label atomically with the mode transition.
	Label *string
}

// Repository abstracts persistence for egress slots, upstreams, and rollback history.
// Implementations are provided by internal/store; this package keeps zero dependency on it.
type Repository interface {
	GetSlot(ctx context.Context, slot int) (Slot, error)
	UpsertSlot(ctx context.Context, s Slot) error
	GetUpstream(ctx context.Context, id int64) (Upstream, error)
	CreateUpstream(ctx context.Context, u Upstream) (Upstream, error)
	UpdateUpstreamProbe(ctx context.Context, id int64, res ProbeResult) error
	AppendHistory(ctx context.Context, entry HistoryEntry) (HistoryEntry, error)
	// ListHistory returns history entries for slot ordered newest-first (most recently applied first).
	ListHistory(ctx context.Context, slot int, limit int) ([]HistoryEntry, error)
}

// Cipher abstracts authenticated encryption for stored upstream configs.
type Cipher interface {
	EncryptString(plaintext string) (string, error)
	DecryptString(ciphertext string) (string, error)
}

// ExitProber executes an isolated outbound probe on an exit node agent.
type ExitProber interface {
	ProbeOutbound(ctx context.Context, outboundJSON json.RawMessage, probeURL string, timeout time.Duration) (ProbeResult, error)
}

// ClusterReconciler rebuilds and pushes Xray configs across cluster nodes.
type ClusterReconciler interface {
	ReconcileCluster(ctx context.Context) error
}

// AuditRecorder records sanitized audit entries for mutating operations.
type AuditRecorder interface {
	RecordAudit(ctx context.Context, actor, action, targetKind, targetID string, meta map[string]any) error
}
