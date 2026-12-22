package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
)

// ErrNotifyDisabled indicates Telegram test delivery was invoked while notifications are disabled.
var ErrNotifyDisabled = errors.New("server: notifications are disabled")

// ErrChainReconcileFailed indicates cluster reconciliation failed after a chain mutation (and DB state was rolled back).
var ErrChainReconcileFailed = errors.New("server: chain reconcile failed")

// ErrChainRevertFailed indicates both cluster reconciliation and automatic DB rollback failed.
var ErrChainRevertFailed = errors.New("server: chain reconcile and rollback failed")

// NodeController abstracts runtime agent sync, restart, hostinfo inspection, and cluster
// reconciliation wired in Layer 2 (waygated). When nil, agent-dependent node actions fail closed with 503.
type NodeController interface {
	SyncNode(ctx context.Context, nodeID int64) (configHash string, err error)
	RestartNode(ctx context.Context, nodeID int64) (xrayVersion string, err error)
	ReconcileCluster(ctx context.Context) error
	GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error)
	GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*clustersync.NodeConfigSnapshot, error)
	PreviewNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigPreview, error)
	ValidateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigValidation, error)
	UpdateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigApplyResult, error)
	ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*clustersync.NodeConfigApplyResult, error)
	ProbeAgent(ctx context.Context, agentAddr string) (*clustersync.AgentProbeResult, error)
	SwitchNodeCore(ctx context.Context, nodeID int64, targetCoreType string) (*clustersync.CoreSwitchResult, error)
	InstallNodeCore(ctx context.Context, nodeID int64, req clustersync.CoreInstallRequest) (*clustersync.CoreInstallResult, error)
	GetNodeCoreInstallStatus(ctx context.Context, nodeID int64) (*proto.InstallCoreStatusResponse, error)
	ListNodeCoreReleases(ctx context.Context, nodeID int64, coreType string, includePrerelease, forceRefresh bool) (*clustersync.CoreReleaseCatalog, error)
	GetClusterPendingChanges(ctx context.Context) (*clustersync.ClusterPendingChanges, error)
	ApplyClusterChanges(ctx context.Context) (*clustersync.ClusterApplyResult, error)
}

// UpdateGatewayRequest carries optional mutable fields for GatewayService.UpdateGateway.
type UpdateGatewayRequest struct {
	Name      *string
	RawConfig *string
}

// GatewayService abstracts external gateway lifecycle operations (CRUD + probe).
type GatewayService interface {
	CreateGateway(ctx context.Context, actor string, name, rawConfig string) (*store.ExternalGateway, error)
	GetGateway(ctx context.Context, id int64) (*store.ExternalGateway, error)
	ListGateways(ctx context.Context) ([]store.ExternalGateway, error)
	UpdateGateway(ctx context.Context, actor string, id int64, req UpdateGatewayRequest) (*store.ExternalGateway, error)
	DeleteGateway(ctx context.Context, actor string, id int64) error
	ProbeGateway(ctx context.Context, actor string, id int64, nodeID int64, probeURL string) (upstream.ProbeResult, error)
	ProbeRawGateway(ctx context.Context, actor string, rawConfig string, nodeID int64, probeURL string) (upstream.ProbeResult, error)
}

// ChainHopProbeResult captures the probe outcome for a single inter-hop transit edge.
type ChainHopProbeResult struct {
	HopOrder                  int     `json:"hop_order"`
	FromKind                  string  `json:"from_kind"`
	ToKind                    string  `json:"to_kind"`
	FromNodeID                *int64  `json:"from_node_id"`
	FromGatewayID             *int64  `json:"from_gateway_id"`
	FromNodeName              *string `json:"from_node_name"`
	FromGatewayName           *string `json:"from_gateway_name"`
	ToNodeID                  *int64  `json:"to_node_id"`
	ToGatewayID               *int64  `json:"to_gateway_id"`
	ToNodeName                *string `json:"to_node_name"`
	ToGatewayName             *string `json:"to_gateway_name"`
	ViaGatewayID              *int64  `json:"via_gateway_id,omitempty"`
	ViaGatewayName            string  `json:"via_gateway_name,omitempty"`
	TransitFamily             string  `json:"transit_family"`
	ActiveFamily              string  `json:"active_family,omitempty"`
	TransitInboundTag         string  `json:"transit_inbound_tag,omitempty"`
	FallbackTransitInboundTag string  `json:"fallback_transit_inbound_tag,omitempty"`
	ActiveTransitInboundTag   string  `json:"active_transit_inbound_tag,omitempty"`
	Target                    string  `json:"target"`
	OK                        bool    `json:"ok"`
	Status                    string  `json:"status,omitempty"`
	Degraded                  bool    `json:"degraded,omitempty"`
	RTTMs                     int64   `json:"rtt_ms"`
	Skipped                   bool    `json:"skipped,omitempty"`
	Error                     string  `json:"error,omitempty"`
	FailureStage              string  `json:"failure_stage,omitempty"`
	BytesRead                 int64   `json:"bytes_read,omitempty"`
	PayloadStall              bool    `json:"payload_stall,omitempty"`
	PrimaryTarget             string  `json:"primary_target,omitempty"`
	PrimaryOK                 *bool   `json:"primary_ok,omitempty"`
	PrimaryRTTMs              int64   `json:"primary_rtt_ms,omitempty"`
	PrimaryError              string  `json:"primary_error,omitempty"`
	PrimaryFailureStage       string  `json:"primary_failure_stage,omitempty"`
	PrimaryBytesRead          int64   `json:"primary_bytes_read,omitempty"`
	PrimaryPayloadStall       bool    `json:"primary_payload_stall,omitempty"`
	FallbackTarget            string  `json:"fallback_target,omitempty"`
	FallbackOK                *bool   `json:"fallback_ok,omitempty"`
	FallbackRTTMs             int64   `json:"fallback_rtt_ms,omitempty"`
	FallbackError             string  `json:"fallback_error,omitempty"`
	FallbackFailureStage      string  `json:"fallback_failure_stage,omitempty"`
	FallbackBytesRead         int64   `json:"fallback_bytes_read,omitempty"`
	FallbackPayloadStall      bool    `json:"fallback_payload_stall,omitempty"`
}

// ChainProbeResult captures the full probe result across chain hops and optional final gateway.
type ChainProbeResult struct {
	ChainID      int64                 `json:"chain_id"`
	OK           bool                  `json:"ok"`
	Status       string                `json:"status,omitempty"`
	Degraded     bool                  `json:"degraded,omitempty"`
	PayloadProbe bool                  `json:"payload_probe,omitempty"`
	PayloadBytes int                   `json:"payload_bytes,omitempty"`
	Hops         []ChainHopProbeResult `json:"hops"`
	GatewayProbe *upstream.ProbeResult `json:"gateway_probe,omitempty"`
	Error        string                `json:"error,omitempty"`
}

// ChainProbeOptions configures an on-demand chain probe request.
type ChainProbeOptions struct {
	ProbeURL     string
	PayloadProbe bool
	PayloadBytes int
	PayloadURL   string
}

// ChainPayloadProber is an optional ChainService extension supporting bounded
// payload-transfer probes to detect mid-stream connection stalls.
type ChainPayloadProber interface {
	ProbeChainWithOptions(ctx context.Context, actor string, id int64, opts ChainProbeOptions) (*ChainProbeResult, error)
}

// ChainService abstracts multi-hop proxy chain lifecycle operations with fail-closed cluster reconciliation.
type ChainService interface {
	CreateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error)
	GetChain(ctx context.Context, id int64) (*store.Chain, error)
	ListChains(ctx context.Context) ([]store.Chain, error)
	UpdateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error)
	DeleteChain(ctx context.Context, actor string, id int64) error
	ProbeChain(ctx context.Context, actor string, id int64, probeURL string) (*ChainProbeResult, error)
}

// PlanRotationRequest carries parameters for POST /api/v1/ip/rotations/plan.
type PlanRotationRequest struct {
	NodeID        int64  `json:"node_id"`
	ProviderID    *int64 `json:"provider_id,omitempty"`
	DNSProviderID *int64 `json:"dns_provider_id,omitempty"`
	NewIPv4       string `json:"new_ipv4,omitempty"`
	NewIPv6       string `json:"new_ipv6,omitempty"`
	AllocateIPv4  bool   `json:"allocate_ipv4,omitempty"`
	AllocateIPv6  bool   `json:"allocate_ipv6,omitempty"`
	Domain        string `json:"domain,omitempty"`
}

// IPService abstracts on-demand IP health probes, resumable IP rotation state transitions,
// and node-bound provider operations (IP rotation & VPS reboot).
// When nil, read/provider endpoints work out of the box while live probe/rotation mutations fail closed with 503.
type IPService interface {
	RunChecks(ctx context.Context, nodeID int64) ([]store.IPCheck, error)
	PlanRotation(ctx context.Context, actor string, req PlanRotationRequest) (*store.IPRotation, error)
	GateRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error)
	CutoverRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error)
	VerifyRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error)
	RollbackRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error)
	RotateNodeIP(ctx context.Context, actor string, nodeID int64, family string) (*NodeRotateIPResponse, error)
	RebootNode(ctx context.Context, actor string, nodeID int64) (*NodeRebootResponse, error)
	SyncNodeDNS(ctx context.Context, actor string, nodeID int64) (*NodeDNSSyncResponse, error)
}

// NotifyTester abstracts sending an on-demand test notification through configured
// alert channels (e.g. Telegram). When nil, POST /api/v1/notify/test fails closed with 503.
type NotifyTester interface {
	SendTestNotification(ctx context.Context) (sent int, err error)
}

// AlertNotifier abstracts best-effort delivery of alert events (such as inbound
// security webhook events) to configured notification channels.
type AlertNotifier interface {
	SendAlert(ctx context.Context, event metrics.AlertEvent) error
}

// SubMirrorLink pairs a configured mirror origin with its canonical subscription link.
type SubMirrorLink struct {
	BaseURL string
	SubURL  string
}

// SubPreviewer builds canonical subscription URLs and SVG QR codes for user previews.
type SubPreviewer interface {
	BuildSubURL(subToken string) string
	RenderQRSVG(subURL string) (string, error)
}

// SubMirrorPreviewer optionally builds mirror subscription links alongside the primary URL.
type SubMirrorPreviewer interface {
	BuildSubMirrors(subToken string) []SubMirrorLink
}

// DefaultSubPreviewer builds subscription URLs from baseURL/prefix and renders
// ISO/IEC 18004 QR SVGs via internal/sub.RenderQRSVG.
type DefaultSubPreviewer struct {
	BaseURL    string
	MirrorURLs []string
	Prefix     string
}

// BuildSubURL constructs the canonical subscription link for subToken.
func (p DefaultSubPreviewer) BuildSubURL(subToken string) string {
	prefix := strings.Trim(strings.TrimSpace(p.Prefix), "/")
	if prefix == "" {
		prefix = "sub"
	}
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		return "/" + prefix + "/" + subToken
	}
	return base + "/" + prefix + "/" + subToken
}

// BuildSubMirrors constructs canonical mirror subscription links for subToken.
func (p DefaultSubPreviewer) BuildSubMirrors(subToken string) []SubMirrorLink {
	if len(p.MirrorURLs) == 0 {
		return nil
	}
	prefix := strings.Trim(strings.TrimSpace(p.Prefix), "/")
	if prefix == "" {
		prefix = "sub"
	}
	primaryBase := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	out := make([]SubMirrorLink, 0, len(p.MirrorURLs))
	for _, rawBase := range p.MirrorURLs {
		base := strings.TrimRight(strings.TrimSpace(rawBase), "/")
		if base == "" || strings.EqualFold(base, primaryBase) {
			continue
		}
		out = append(out, SubMirrorLink{
			BaseURL: base,
			SubURL:  base + "/" + prefix + "/" + subToken,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RenderQRSVG renders an inline SVG QR code for subURL.
func (p DefaultSubPreviewer) RenderQRSVG(subURL string) (string, error) {
	return sub.RenderQRSVG(subURL)
}

// SettingsService abstracts live runtime general, Telegram, core/client-template, and
// subscription-page settings.
type SettingsService interface {
	GetGeneralSettings(ctx context.Context) (GeneralSettingsDTO, error)
	UpdateGeneralSettings(ctx context.Context, req UpdateGeneralSettingsRequest) (GeneralSettingsDTO, error)
	GetTelegramSettings(ctx context.Context) (TelegramSettingsDTO, error)
	UpdateTelegramSettings(ctx context.Context, req UpdateTelegramSettingsRequest) (TelegramSettingsDTO, error)
	GetSubscriptionPageSettings(ctx context.Context) (SubscriptionPageSettingsDTO, error)
	UpdateSubscriptionPageSettings(ctx context.Context, req sub.PageConfig) (SubscriptionPageSettingsDTO, error)
	PreviewSubscriptionPage(ctx context.Context, override *sub.PageConfig) (SubscriptionPagePreviewResponse, error)
	ResetSubscriptionPageSettings(ctx context.Context) (SubscriptionPageSettingsDTO, error)
	GetCoreSettings(ctx context.Context) (CoreSettingsDTO, error)
	UpdateCoreSettings(ctx context.Context, req UpdateCoreSettingsRequest) (CoreSettingsDTO, error)
	GetMirrorSettings(ctx context.Context) (MirrorSettingsDTO, error)
	UpdateMirrorSettings(ctx context.Context, req UpdateMirrorSettingsRequest) (MirrorSettingsDTO, error)
}

// ProviderCatalog exposes built-in and plugin provider descriptors and validates/constructs
// provider instances by kind.
type ProviderCatalog interface {
	ListDescriptors() []ipmgmt.ProviderDescriptor
	GetDescriptor(kind string) (ipmgmt.ProviderDescriptor, bool)
	NewProvider(kind string, cfg map[string]string, opts ...ipmgmt.ProviderOption) (ipmgmt.Provider, error)
}

// ProviderResolver decrypts and instantiates configured providers from persisted store records
// or candidate configurations while reusing the server's hardened HTTP client.
type ProviderResolver interface {
	ResolveProvider(ctx context.Context, p store.Provider) (ipmgmt.Provider, error)
	ResolveProviderConfig(ctx context.Context, kind string, cfg map[string]string) (ipmgmt.Provider, error)
}

// ConnectedIPProvider supplies the latest active client IP observed per subscription xray_email.
type ConnectedIPProvider interface {
	ConnectedIPByEmail(xrayEmail string) string
	SnapshotConnectedIPs() map[string]string
}

// TunnelSessionSnapshot describes an active reverse-tunnel session for a node.
type TunnelSessionSnapshot struct {
	Connected   bool
	Transport   string
	RemoteAddr  string
	ConnectedAt time.Time
	UptimeSec   int64
}

// TunnelStatusProvider supplies live reverse-tunnel status and forced disconnect hooks.
type TunnelStatusProvider interface {
	GetTunnelSession(nodeID int64) (TunnelSessionSnapshot, bool)
	CloseNodeTunnel(nodeID int64)
}

// Config configures the Admin/UI HTTP Server.
type Config struct {
	Store            *store.Store
	Auth             *auth.Manager
	Cipher           auth.Cipher
	RateLimiter      *auth.RateLimiter
	TrustProxyClient bool
	// TrustedProxies restricts which peer CIDRs are trusted when TrustProxyClient is true.
	// Nil defaults to loopback (127.0.0.0/8, ::1/128); an explicit non-nil empty slice trusts no peer.
	TrustedProxies []netip.Prefix
	// SecureCookies controls cookie Secure flag policy: "auto" (default), "always", or "never".
	SecureCookies string
	// AllowUnsafeRawConfig opts in to raw proxy core config editing (disabled by default).
	AllowUnsafeRawConfig bool

	Nodes            NodeController
	Gateways         GatewayService
	Chains           ChainService
	Mirrors          MirrorService
	TLSCerts         NodeTLSCertService
	IP               IPService
	Notify           NotifyTester
	AlertNotifier    AlertNotifier
	SecurityWebhook  config.SecurityWebhookConfig
	SubPreviewer     SubPreviewer
	Settings         SettingsService
	ProviderCatalog  ProviderCatalog
	ProviderResolver ProviderResolver
	CoreRegistry     *core.Registry

	// PKIDir is the root directory containing node mTLS certificates (<pki_dir>/nodes/<name>.crt).
	PKIDir string

	// TunnelStatus supplies live reverse-tunnel session info and disconnect hooks.
	TunnelStatus TunnelStatusProvider
	// AgentTunnelEnabled reports whether waygated's reverse-tunnel listener is active.
	AgentTunnelEnabled bool
	// AgentTunnelListen is the configured tunnel listener bind address (fallback for server_url).
	AgentTunnelListen string
	// AgentTunnelPublicURL is the configured public tls:// or wss:// URL advertised in join commands.
	AgentTunnelPublicURL string

	SubBaseURL          string
	SubMirrorURLs       []string
	SubPrefix           string
	ProfileTitle        string
	ProfileUpdateHours  int
	SubPageTemplateHTML string

	// WebFS overrides web.DistFS() (primarily for tests or custom asset wiring).
	WebFS       fs.FS
	WebEmbedded *bool

	// ResolveIPs is an optional DNS resolver hook for SSRF/loop validation of
	// upstream hostnames and external REALITY destinations. When nil (default),
	// validation stays syntactic with zero network I/O.
	ResolveIPs func(ctx context.Context, host string) ([]netip.Addr, error)

	// ResetMonitorTarget is an optional hook (wired to ipmgmt.Monitor.ResetTarget)
	// invoked when a node's public IPv4/IPv6 changes, or when a node is disabled or deleted,
	// so retired (node_id, ip) failure counters are cleared immediately.
	ResetMonitorTarget func(nodeID int64, ip string)

	// SSEHub is an optional Server-Sent Events hub used by GET /api/v1/events/stream.
	// When nil, a default SSEHub is constructed automatically.
	SSEHub *SSEHub

	// ConnectedIPs is an optional live online-IP lookup provider populated by metrics polling.
	// When nil, connected_ip is cleanly omitted on UserDTO and SubscriptionDTO responses.
	ConnectedIPs ConnectedIPProvider

	// LatestNodeSnapshot is an optional live snapshot lookup (wired to metrics.Collector.LatestSnapshot)
	// used by GET /api/v1/metrics/summary to include transit_degraded and transit_detail.
	LatestNodeSnapshot func(nodeID int64) (metrics.NodeSnapshot, bool)

	// ReconcileMu optionally serializes cluster-mutating HTTP handlers (such as PATCH /nodes/{id}
	// and subscription chain UUID allocation) against ChainService/GatewayService/NodeController
	// reconciles using the shared lock order: reconcileMu -> syncMu -> nodeStateMu.
	ReconcileMu *sync.Mutex

	// Logger optionally receives structured server error/warning logs; defaults to slog.Default().
	Logger *slog.Logger

	Now func() time.Time
}

// MirrorService manages reverse-node subscription mirrors, preflight readiness checks,
// healthcheck failover, and synchronization with node agents.
type MirrorService interface {
	ListMirrors(ctx context.Context, filter store.MirrorFilter) ([]store.SubscriptionMirror, error)
	GetMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error)
	PreflightMirror(ctx context.Context, in clustersync.MirrorPreflightInput) (*clustersync.MirrorPreflightResult, error)
	CreateMirror(ctx context.Context, in clustersync.CreateMirrorInput) (*store.SubscriptionMirror, error)
	UpdateMirror(ctx context.Context, id int64, in clustersync.UpdateMirrorInput) (*store.SubscriptionMirror, error)
	DeleteMirror(ctx context.Context, id int64, cleanupDNS bool) error
	CheckMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error)
	RenewMirror(ctx context.Context, id int64) (*store.SubscriptionMirror, error)
	ReconcileNode(ctx context.Context, nodeID int64) error
	OnNodeChanged(ctx context.Context, nodeID int64)
}

// NodeTLSCertService manages node-scoped ACME TLS certificate inspection, validation,
// desire reconciliation, and manual renewal.
type NodeTLSCertService interface {
	ListNodeCerts(ctx context.Context, nodeID int64) ([]store.NodeTLSCert, error)
	RenewNodeCert(ctx context.Context, nodeID, certID int64) (*store.NodeTLSCert, error)
	ValidateNodeManagedTLSCerts(ctx context.Context, node store.Node) error
	ReconcileNodeDesiredCerts(ctx context.Context, node store.Node) ([]store.NodeTLSCert, int64, error)
}
