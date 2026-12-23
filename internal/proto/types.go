package proto

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
	"strings"
)

// Agent HTTP API v1 endpoint paths (served strictly over mTLS HTTPS).
const (
	PathHealth                 = "/agent/v1/health"
	PathMetrics                = "/agent/v1/metrics"
	PathHostInfo               = "/agent/v1/hostinfo"
	PathXrayConfig             = "/agent/v1/xray/config"
	PathXrayUsersSync          = "/agent/v1/xray/users/sync"
	PathProbeUpstream          = "/agent/v1/probe/upstream"
	PathProbeTransit           = "/agent/v1/probe/transit"
	PathXrayRestart            = "/agent/v1/xray/restart"
	PathCoreConfig             = "/agent/v1/core/config"
	PathCoreValidate           = "/agent/v1/core/validate"
	PathCoreRestart            = "/agent/v1/core/restart"
	PathCoreActivate           = "/agent/v1/core/activate"
	PathCoreStop               = "/agent/v1/core/stop"
	PathCoreConnectionsClose   = "/agent/v1/core/connections/close"
	PathCoreInstall            = "/agent/v1/core/install"
	PathCoreInstallUpload      = "/agent/v1/core/install/upload"
	PathCoreInstallStatus      = "/agent/v1/core/install/status"
	PathMirrorsSync            = "/agent/v1/mirrors/sync"
	PathMirrorsACMEChallenge   = "/agent/v1/mirrors/acme-challenge"
	PathMirrorsCacheInvalidate = "/agent/v1/mirrors/cache/invalidate"
	PathTLSCertsSync           = "/agent/v1/tls-certs/sync"
	PathSelfUpdate             = "/agent/v1/self-update"
)

// DefaultTLSCertsDir is the default non-symlink directory on waygate-agent where
// control-plane-managed ACME TLS certificates and private keys are persisted.
const DefaultTLSCertsDir = "/var/lib/waygate-agent/tls-certs"

// Mirror listen modes shared between control plane and agent.
const (
	MirrorListenModeDedicatedPort = "dedicated_port"
	MirrorListenModeHAProxySNI    = "haproxy_sni"

	// DefaultHAProxyMirrorLoopbackPort is the loopback port on which waygate-agent
	// serves subscription mirrors behind HAProxy (`send-proxy-v2`) in haproxy_sni mode.
	DefaultHAProxyMirrorLoopbackPort = 19443

	// ACMEALPNProto is the RFC 8737 ALPN protocol identifier used by TLS-ALPN-01.
	ACMEALPNProto = "acme-tls/1"
	// ACMEChallengeActionSet installs or replaces an in-memory TLS-ALPN-01 challenge cert.
	ACMEChallengeActionSet = "set"
	// ACMEChallengeActionClear removes an active in-memory TLS-ALPN-01 challenge cert.
	ACMEChallengeActionClear = "clear"
	// MaxACMEChallengeTTLSec caps ephemeral TLS-ALPN-01 challenge lifetime at 5 minutes.
	MaxACMEChallengeTTLSec = 300
)

// HTTP headers used for streaming binary/zip uploads to PathCoreInstallUpload.
const (
	HeaderCoreType      = "X-Waygate-Core-Type"
	HeaderCoreVersion   = "X-Waygate-Core-Version"
	HeaderCoreSHA256    = "X-Waygate-Core-SHA256"
	HeaderCoreFormat    = "X-Waygate-Core-Format"
	HeaderCoreReinstall = "X-Waygate-Core-Reinstall"
)

// HTTP headers and mode values for stateless cumulative traffic accounting on PathMetrics.
const (
	HeaderTrafficMode               = "X-Waygate-Traffic-Mode"
	TrafficAccountingModeCumulative = "cumulative"
)

// Active per-user traffic statistics modes reported by core managers and exposed in NodeDTO.
const (
	TrafficStatsModeV2RayAPI    = "v2ray_api"
	TrafficStatsModeClashAPI    = "clash_api"
	TrafficStatsModeUnavailable = "unavailable"
)

// HeaderIncludeBuildTags opts into optional build_tags metadata on InstalledCoreInfo
// returned by PathHealth and PathCoreActivate so older waygated instances enforcing
// DisallowUnknownFields never receive unexpected JSON fields during rolling upgrades.
const HeaderIncludeBuildTags = "X-Waygate-Include-Build-Tags"

// HeaderIncludeHostIPs opts into detected_ipv4 / detected_ipv6 fields on PathHealth
// and PathHostInfo so older waygated instances enforcing DisallowUnknownFields never
// receive unexpected JSON fields during rolling upgrades.
const HeaderIncludeHostIPs = "X-Waygate-Include-Host-IPs"

// HeaderIncludeUsersHash opts into users_hash on PathHealth so older waygated instances
// enforcing DisallowUnknownFields never receive unexpected JSON fields during rolling upgrades.
const HeaderIncludeUsersHash = "X-Waygate-Include-Users-Hash"

// Optional HTTP headers sent on PUT /agent/v1/mirrors/sync to coordinate monotonic
// mirror stale-cache epochs and reconnect flushes without breaking older agents
// enforcing DisallowUnknownFields on JSON request bodies.
const (
	HeaderMirrorCacheEpoch = "X-Waygate-Mirror-Cache-Epoch"
	HeaderMirrorCacheFlush = "X-Waygate-Mirror-Cache-Flush"
)

// Artifact format values accepted for core binary installation.
const (
	CoreInstallFormatBinary = "binary"
	CoreInstallFormatZip    = "zip"
	CoreInstallFormatTarGz  = "tar.gz"
)

// Asynchronous core installation job states.
const (
	CoreInstallStateIdle        = "idle"
	CoreInstallStateDownloading = "downloading"
	CoreInstallStateVerifying   = "verifying"
	CoreInstallStateTesting     = "testing"
	CoreInstallStateSwitching   = "switching"
	CoreInstallStateRestarting  = "restarting"
	CoreInstallStateSucceeded   = "succeeded"
	CoreInstallStateRolledBack  = "rolled_back"
	CoreInstallStateFailed      = "failed"
)

// Core type identifiers supported by the agent contract.
const (
	CoreTypeNone    = "none"
	CoreTypeXray    = "xray"
	CoreTypeHAProxy = "haproxy"
	CoreTypeSingbox = "singbox"
)

// CoreCapabilities describes the runtime features supported by a node's managed core.
type CoreCapabilities struct {
	SupportsClientTermination bool `json:"supports_client_termination"`
	SupportsL4Passthrough     bool `json:"supports_l4_passthrough"`
	SupportsLiveUserSync      bool `json:"supports_live_user_sync"`
	SupportsTrafficStats      bool `json:"supports_traffic_stats"`
	SupportsGracefulReload    bool `json:"supports_graceful_reload"`
	SupportsRawConfig         bool `json:"supports_raw_config"`
	SupportsTemplateMode      bool `json:"supports_template_mode"`
	SupportsUpstreamProbe     bool `json:"supports_upstream_probe"`
	SupportsTransitProbe      bool `json:"supports_transit_probe"`
	SupportsCoreSwitch        bool `json:"supports_core_switch"`
	SupportsCoreInstall       bool `json:"supports_core_install"`
}

// CoreBuildTags describes compile-time API build tags inspected from a core binary (e.g. sing-box).
type CoreBuildTags struct {
	Known       bool `json:"known"`
	HasV2RayAPI bool `json:"has_v2ray_api"`
	HasClashAPI bool `json:"has_clash_api"`
}

// InstalledCoreInfo describes a proxy/routing core detected on the node host.
type InstalledCoreInfo struct {
	Type          string         `json:"type"`
	Available     bool           `json:"available"`
	Version       string         `json:"version,omitempty"`
	ServiceActive bool           `json:"service_active"`
	BinaryPath    string         `json:"binary_path,omitempty"`
	Managed       bool           `json:"managed"`
	BuildTags     *CoreBuildTags `json:"build_tags,omitempty"`
}

// HealthResponse is returned by GET /agent/v1/health.
type HealthResponse struct {
	AgentVersion          string                `json:"agent_version"`
	XrayVersion           string                `json:"xray_version"`
	XrayRunning           bool                  `json:"xray_running"`
	CoreType              string                `json:"core_type,omitempty"`
	CoreVersion           string                `json:"core_version,omitempty"`
	CoreRunning           bool                  `json:"core_running"`
	CoreConfigured        bool                  `json:"core_configured"`
	Capabilities          *CoreCapabilities     `json:"capabilities,omitempty"`
	InstalledCores        []InstalledCoreInfo   `json:"installed_cores,omitempty"`
	ConfigHash            string                `json:"config_hash"`
	UptimeSec             int64                 `json:"uptime_sec"`
	ActiveInbounds        []string              `json:"active_inbounds"`
	Role                  string                `json:"role"`
	CertExpiryDays        *float64              `json:"cert_expiry_days,omitempty"`
	MirrorSupported       bool                  `json:"mirror_supported,omitempty"`
	CanBindPrivilegedPort bool                  `json:"can_bind_privileged_port,omitempty"`
	Mirrors               []MirrorRuntimeStatus `json:"mirrors,omitempty"`
	TLSCertsDir           string                `json:"tls_certs_dir,omitempty"`
	TrafficStatsMode      string                `json:"traffic_stats_mode,omitempty"`
	DetectedIPv4          string                `json:"detected_ipv4,omitempty"`
	DetectedIPv6          string                `json:"detected_ipv6,omitempty"`
	UsersHash             string                `json:"users_hash,omitempty"`
}

// TLSCertSyncItem delivers one node-scoped managed TLS certificate bundle to waygate-agent.
type TLSCertSyncItem struct {
	Domain  string `json:"domain"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

// SyncTLSCertsRequest is sent via POST /agent/v1/tls-certs/sync to persist and prune node TLS certs.
type SyncTLSCertsRequest struct {
	Certs          []TLSCertSyncItem `json:"certs"`
	SkipCoreReload bool              `json:"skip_core_reload,omitempty"`
}

// SyncedTLSCertInfo reports the deterministic agent filesystem paths and rotation status for a domain.
type SyncedTLSCertInfo struct {
	Domain            string `json:"domain"`
	CertPath          string `json:"cert_path"`
	KeyPath           string `json:"key_path"`
	FingerprintSHA256 string `json:"fingerprint_sha256,omitempty"`
	Changed           bool   `json:"changed"`
}

// SyncTLSCertsResponse is returned by POST /agent/v1/tls-certs/sync.
type SyncTLSCertsResponse struct {
	Synced          []SyncedTLSCertInfo `json:"synced"`
	Pruned          int                 `json:"pruned,omitempty"`
	Changed         bool                `json:"changed"`
	CoreReloaded    bool                `json:"core_reloaded,omitempty"`
	CoreReloadError string              `json:"core_reload_error,omitempty"`
}

// MirrorSyncItem describes one enabled subscription mirror synced to waygate-agent.
type MirrorSyncItem struct {
	ID         int64  `json:"id"`
	Domain     string `json:"domain"`
	ListenMode string `json:"listen_mode"`
	ListenPort int    `json:"listen_port"`
	CertPEM    string `json:"cert_pem"`
	KeyPEM     string `json:"key_pem"`
	SubPrefix  string `json:"sub_prefix"`
}

// SyncMirrorsRequest is sent via PUT /agent/v1/mirrors/sync to reconcile active mirrors on an agent.
type SyncMirrorsRequest struct {
	Mirrors           []MirrorSyncItem `json:"mirrors"`
	HAProxyMirrorPort int              `json:"haproxy_mirror_port,omitempty"`
	// CacheEpoch and FlushCache are transmitted via HeaderMirrorCacheEpoch and
	// HeaderMirrorCacheFlush rather than JSON fields for strict rolling-upgrade compatibility.
	CacheEpoch uint64 `json:"-"`
	FlushCache bool   `json:"-"`
}

// MirrorRuntimeStatus reports the runtime listener state of a single managed mirror on an agent.
type MirrorRuntimeStatus struct {
	ID           int64   `json:"id"`
	Domain       string  `json:"domain"`
	ListenMode   string  `json:"listen_mode,omitempty"`
	ListenPort   int     `json:"listen_port"`
	Running      bool    `json:"running"`
	CertNotAfter *string `json:"cert_not_after,omitempty"`
	LastError    string  `json:"last_error,omitempty"`
}

// SyncMirrorsResponse is returned by PUT /agent/v1/mirrors/sync.
type SyncMirrorsResponse struct {
	Mirrors []MirrorRuntimeStatus `json:"mirrors"`
}

// MirrorACMEChallengeRequest installs or clears an ephemeral in-memory TLS-ALPN-01 challenge certificate.
type MirrorACMEChallengeRequest struct {
	Domain            string `json:"domain"`
	Action            string `json:"action"` // "set" | "clear"
	ListenMode        string `json:"listen_mode,omitempty"`
	ListenPort        int    `json:"listen_port,omitempty"`
	CertPEM           string `json:"cert_pem,omitempty"`
	KeyPEM            string `json:"key_pem,omitempty"`
	TTLSec            int    `json:"ttl_sec,omitempty"`
	HAProxyMirrorPort int    `json:"haproxy_mirror_port,omitempty"`
}

// MirrorACMEChallengeResponse reports the resulting in-memory TLS-ALPN-01 challenge state.
type MirrorACMEChallengeResponse struct {
	Active    bool    `json:"active"`
	Domain    string  `json:"domain"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

// InvalidateMirrorCacheRequest evicts cached stale mirror responses for a subscription token SHA-256 hash.
type InvalidateMirrorCacheRequest struct {
	TokenHash string `json:"token_hash"`
}

// InvalidateMirrorCacheResponse confirms a mirror cache invalidation request succeeded.
type InvalidateMirrorCacheResponse struct {
	OK bool `json:"ok"`
}

// CoreStatus captures a point-in-time summary of the managed core state.
type CoreStatus struct {
	CoreType         string            `json:"core_type"`
	CoreVersion      string            `json:"core_version,omitempty"`
	CoreRunning      bool              `json:"core_running"`
	ConfigHash       string            `json:"config_hash,omitempty"`
	ActiveInbounds   []string          `json:"active_inbounds,omitempty"`
	Capabilities     *CoreCapabilities `json:"capabilities,omitempty"`
	InstanceID       string            `json:"instance_id,omitempty"`
	Diagnostics      []string          `json:"diagnostics,omitempty"`
	TrafficStatsMode string            `json:"traffic_stats_mode,omitempty"`
}

// ApplyCoreConfigRequest is sent to PUT /agent/v1/core/config.
type ApplyCoreConfigRequest struct {
	CoreType       string `json:"core_type,omitempty"`
	Config         string `json:"config"`
	ExpectedHash   string `json:"expected_hash"`
	NoRestart      bool   `json:"no_restart,omitempty"`
	GracefulReload bool   `json:"graceful_reload,omitempty"`
}

// ApplyCoreConfigResponse is returned by PUT /agent/v1/core/config.
type ApplyCoreConfigResponse struct {
	Applied     bool   `json:"applied"`
	CoreType    string `json:"core_type"`
	CoreVersion string `json:"core_version,omitempty"`
	ConfigHash  string `json:"config_hash"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ValidateCoreConfigRequest is sent to POST /agent/v1/core/validate.
type ValidateCoreConfigRequest struct {
	CoreType string `json:"core_type,omitempty"`
	Config   string `json:"config"`
}

// ValidateCoreConfigResponse is returned by POST /agent/v1/core/validate.
type ValidateCoreConfigResponse struct {
	Valid       bool   `json:"valid"`
	CoreType    string `json:"core_type"`
	CoreVersion string `json:"core_version,omitempty"`
	ConfigHash  string `json:"config_hash,omitempty"`
	Error       string `json:"error,omitempty"`
}

// GetCoreConfigResponse is returned by GET /agent/v1/core/config.
type GetCoreConfigResponse struct {
	CoreType       string   `json:"core_type"`
	CoreVersion    string   `json:"core_version,omitempty"`
	CoreRunning    bool     `json:"core_running"`
	Config         string   `json:"config"`
	ConfigHash     string   `json:"config_hash"`
	ActiveInbounds []string `json:"active_inbounds,omitempty"`
	LastGoodHash   string   `json:"last_good_hash,omitempty"`
}

// RestartCoreRequest is sent to POST /agent/v1/core/restart.
type RestartCoreRequest struct {
	GracefulReload bool `json:"graceful_reload,omitempty"`
}

// RestartCoreResponse is returned by POST /agent/v1/core/restart.
type RestartCoreResponse struct {
	Restarted   bool   `json:"restarted"`
	CoreType    string `json:"core_type"`
	CoreVersion string `json:"core_version,omitempty"`
	Reloaded    bool   `json:"reloaded,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ActivateCoreRequest is sent to POST /agent/v1/core/activate.
type ActivateCoreRequest struct {
	CoreType string `json:"core_type"`
}

// ActivateCoreResponse is returned by POST /agent/v1/core/activate.
type ActivateCoreResponse struct {
	CoreType         string              `json:"core_type"`
	PreviousCoreType string              `json:"previous_core_type"`
	StoppedPrevious  bool                `json:"stopped_previous"`
	Active           bool                `json:"active"`
	CoreVersion      string              `json:"core_version,omitempty"`
	Capabilities     *CoreCapabilities   `json:"capabilities,omitempty"`
	InstalledCores   []InstalledCoreInfo `json:"installed_cores,omitempty"`
}

// StopCoreResponse is returned by POST /agent/v1/core/stop.
type StopCoreResponse struct {
	Stopped  bool   `json:"stopped"`
	CoreType string `json:"core_type"`
	Error    string `json:"error,omitempty"`
}

// InstallCoreRequest is sent to POST /agent/v1/core/install for allowlisted HTTPS downloads.
type InstallCoreRequest struct {
	CoreType  string `json:"core_type"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	SourceURL string `json:"source_url"`
	Format    string `json:"format,omitempty"`
	Reinstall bool   `json:"reinstall,omitempty"`
}

// InstallCoreUploadParams carries metadata headers for POST /agent/v1/core/install/upload.
type InstallCoreUploadParams struct {
	CoreType  string
	Version   string
	SHA256    string
	Format    string
	Reinstall bool
}

// InstallCoreResponse is returned (202 Accepted) by POST /agent/v1/core/install
// and POST /agent/v1/core/install/upload when an installation job is accepted.
type InstallCoreResponse struct {
	JobID    string `json:"job_id"`
	CoreType string `json:"core_type"`
	Version  string `json:"version"`
	State    string `json:"state"`
}

// InstallCoreStatusResponse is returned by GET /agent/v1/core/install/status.
type InstallCoreStatusResponse struct {
	JobID           string `json:"job_id,omitempty"`
	CoreType        string `json:"core_type,omitempty"`
	State           string `json:"state"`
	Version         string `json:"version,omitempty"`
	PreviousVersion string `json:"previous_version,omitempty"`
	Reinstall       bool   `json:"reinstall,omitempty"`
	ProgressPct     int    `json:"progress_pct"`
	Error           string `json:"error,omitempty"`
	StartedAt       string `json:"started_at,omitempty"`
	FinishedAt      string `json:"finished_at,omitempty"`
}

// SelfUpdateRequest is sent to POST /agent/v1/self-update to trigger a
// checksum-verified atomic self-update of waygate-agent.
type SelfUpdateRequest struct {
	Version string `json:"version,omitempty"`
	Restart bool   `json:"restart,omitempty"`
}

// SelfUpdateResponse is returned by POST /agent/v1/self-update after verifying,
// swapping, and optionally scheduling a graceful exit/restart of waygate-agent.
type SelfUpdateResponse struct {
	Updated          bool   `json:"updated"`
	PreviousVersion  string `json:"previous_version"`
	Version          string `json:"version"`
	BinaryPath       string `json:"binary_path,omitempty"`
	BackupPath       string `json:"backup_path,omitempty"`
	RestartScheduled bool   `json:"restart_scheduled,omitempty"`
	AlreadyCurrent   bool   `json:"already_current,omitempty"`
	Error            string `json:"error,omitempty"`
}

// MetricsResponse is returned by GET /agent/v1/metrics.
type MetricsResponse struct {
	Timestamp             int64              `json:"timestamp"`
	System                SystemMetrics      `json:"system"`
	UserTraffic           []UserTrafficDelta `json:"user_traffic"`
	UserOnlineIPs         []UserOnlineIP     `json:"user_online_ips,omitempty"`
	TrafficError          string             `json:"traffic_error,omitempty"`
	TrafficAccountingMode string             `json:"traffic_accounting_mode,omitempty"`
	TrafficStatsMode      string             `json:"traffic_stats_mode,omitempty"`
	CoreInstanceID        string             `json:"core_instance_id,omitempty"`
	UserTrafficTotals     []UserTrafficDelta `json:"user_traffic_totals,omitempty"`
}

// UserOnlineIP holds the most recently observed active client IP for an Xray user email.
type UserOnlineIP struct {
	Email    string `json:"email"`
	IP       string `json:"ip"`
	LastSeen int64  `json:"last_seen,omitempty"`
}

// SystemMetrics captures host telemetry collected from /proc and /sys.
type SystemMetrics struct {
	CPUPct         float64 `json:"cpu_pct"`
	MemUsedBytes   uint64  `json:"mem_used_bytes"`
	MemTotalBytes  uint64  `json:"mem_total_bytes"`
	MemAvailBytes  uint64  `json:"mem_avail_bytes"`
	NetRxBytes     uint64  `json:"net_rx_bytes"`
	NetTxBytes     uint64  `json:"net_tx_bytes"`
	NetRxBps       uint64  `json:"net_rx_bps"`
	NetTxBps       uint64  `json:"net_tx_bps"`
	DiskUsedBytes  uint64  `json:"disk_used_bytes"`
	DiskTotalBytes uint64  `json:"disk_total_bytes"`
	DiskUsedPct    float64 `json:"disk_used_pct"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	UptimeSec      uint64  `json:"uptime_sec"`
}

// UserTrafficDelta holds per-user Xray traffic deltas collected since the previous poll.
type UserTrafficDelta struct {
	Email         string `json:"email"`
	UplinkBytes   int64  `json:"uplink_bytes"`
	DownlinkBytes int64  `json:"downlink_bytes"`
}

// ApplyConfigRequest is sent to PUT /agent/v1/xray/config.
type ApplyConfigRequest struct {
	ConfigJSON   json.RawMessage `json:"config_json"`
	ExpectedHash string          `json:"expected_hash"`
	NoRestart    bool            `json:"no_restart,omitempty"`
}

// ApplyConfigResponse is returned by PUT /agent/v1/xray/config.
type ApplyConfigResponse struct {
	Applied     bool   `json:"applied"`
	ConfigHash  string `json:"config_hash"`
	XrayVersion string `json:"xray_version,omitempty"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
	Error       string `json:"error,omitempty"`
}

// SyncUsersRequest is sent to POST /agent/v1/xray/users/sync.
type SyncUsersRequest struct {
	Inbounds []InboundUsers `json:"inbounds"`
}

// InboundUsers groups desired Xray users for a single inbound tag.
type InboundUsers struct {
	Tag   string     `json:"tag"`
	Users []XrayUser `json:"users"`
}

// XrayUser describes a single VLESS client account for live HandlerService sync.
type XrayUser struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
	Flow  string `json:"flow,omitempty"`
}

// SyncUsersResponse is returned by POST /agent/v1/xray/users/sync.
type SyncUsersResponse struct {
	Added     int      `json:"added"`
	Removed   int      `json:"removed"`
	Unchanged int      `json:"unchanged"`
	Errors    []string `json:"errors,omitempty"`
}

// CloseConnectionsRequest is sent to POST /agent/v1/core/connections/close to terminate
// active client sessions matching the given subscription emails (e.g. via sing-box clash_api).
type CloseConnectionsRequest struct {
	Emails []string `json:"emails"`
}

// CloseConnectionsResponse reports how many active client connections were terminated.
type CloseConnectionsResponse struct {
	Closed int      `json:"closed"`
	Errors []string `json:"errors,omitempty"`
}

// ComputeUsersHash returns a canonical SHA-256 hex digest of the sorted active user set
// grouped by non-empty inbound tag so waygated and waygate-agent can skip redundant live
// user sync RPCs when converged.
func ComputeUsersHash(inbounds []InboundUsers) string {
	byTag := make(map[string][]XrayUser, len(inbounds))
	for _, inb := range inbounds {
		tag := strings.TrimSpace(inb.Tag)
		if tag == "" || len(inb.Users) == 0 {
			continue
		}
		for _, u := range inb.Users {
			email := strings.TrimSpace(u.Email)
			if email == "" {
				continue
			}
			byTag[tag] = append(byTag[tag], XrayUser{
				UUID:  strings.TrimSpace(u.UUID),
				Email: email,
				Flow:  strings.TrimSpace(u.Flow),
			})
		}
	}

	tags := make([]string, 0, len(byTag))
	for tag, users := range byTag {
		if len(users) > 0 {
			tags = append(tags, tag)
		}
	}
	sort.Strings(tags)

	canonical := make([]InboundUsers, 0, len(tags))
	for _, tag := range tags {
		users := byTag[tag]
		sort.Slice(users, func(i, j int) bool {
			if users[i].Email != users[j].Email {
				return users[i].Email < users[j].Email
			}
			if users[i].UUID != users[j].UUID {
				return users[i].UUID < users[j].UUID
			}
			return users[i].Flow < users[j].Flow
		})
		users = slices.Compact(users)
		canonical = append(canonical, InboundUsers{Tag: tag, Users: users})
	}
	raw, _ := json.Marshal(canonical)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ProbeUpstreamRequest is sent to POST /agent/v1/probe/upstream.
type ProbeUpstreamRequest struct {
	OutboundJSON    json.RawMessage   `json:"outbound_json"`
	DialerChainJSON []json.RawMessage `json:"dialer_chain_json,omitempty"`
	ProbeURL        string            `json:"probe_url,omitempty"`
	TimeoutSec      int               `json:"timeout_sec,omitempty"`
}

// ProbeUpstreamResponse is returned by POST /agent/v1/probe/upstream.
type ProbeUpstreamResponse struct {
	OK         bool   `json:"ok"`
	RTTMs      int64  `json:"rtt_ms"`
	EgressIP   string `json:"egress_ip,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Transit probe mode values for ProbeTransitRequest.Mode.
const (
	TransitProbeModeTLS = "tls"
	TransitProbeModeTCP = "tcp"
)

// Transit probe payload transfer bounds shared between control plane and agent.
const (
	MinTransitPayloadBytes     = 32 << 10  // 32 KiB
	DefaultTransitPayloadBytes = 64 << 10  // 64 KiB
	MaxTransitPayloadBytes     = 256 << 10 // 256 KiB
)

// Transit probe failure stage values for ProbeTransitResponse.FailureStage.
const (
	TransitProbeStageHandshake = "handshake"
	TransitProbeStagePayload   = "payload"
)

// ProbeTransitRequest is sent to POST /agent/v1/probe/transit.
type ProbeTransitRequest struct {
	TargetIP           string            `json:"target_ip,omitempty"`
	TargetHost         string            `json:"target_host,omitempty"`
	TargetFamily       string            `json:"target_family,omitempty"`
	Port               int               `json:"port"`
	SNI                string            `json:"sni"`
	ALPN               []string          `json:"alpn,omitempty"`
	Mode               string            `json:"mode,omitempty"`
	TimeoutSec         int               `json:"timeout_sec,omitempty"`
	PayloadBytes       int               `json:"payload_bytes,omitempty"`
	PayloadURL         string            `json:"payload_url,omitempty"`
	DialerOutboundJSON json.RawMessage   `json:"dialer_outbound_json,omitempty"`
	DialerChainJSON    []json.RawMessage `json:"dialer_chain_json,omitempty"`
}

// ProbeTransitResponse is returned by POST /agent/v1/probe/transit.
type ProbeTransitResponse struct {
	OK           bool   `json:"ok"`
	RTTMs        int64  `json:"rtt_ms"`
	Error        string `json:"error,omitempty"`
	FailureStage string `json:"failure_stage,omitempty"`
	BytesRead    int64  `json:"bytes_read,omitempty"`
	PayloadStall bool   `json:"payload_stall,omitempty"`
}

// RestartResponse is returned by POST /agent/v1/xray/restart.
type RestartResponse struct {
	Restarted   bool   `json:"restarted"`
	XrayVersion string `json:"xray_version,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ErrorResponse is the standard sanitized error envelope returned by agent endpoints.
type ErrorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

// HostInfoResponse is returned by GET /agent/v1/hostinfo.
type HostInfoResponse struct {
	Timestamp     int64               `json:"timestamp"`
	Hostname      string              `json:"hostname"`
	OS            string              `json:"os"`
	Distro        string              `json:"distro"`
	DistroID      string              `json:"distro_id,omitempty"`
	Kernel        string              `json:"kernel"`
	Arch          string              `json:"arch"`
	UptimeSec     uint64              `json:"uptime_sec"`
	CPU           HostCPUInfo         `json:"cpu"`
	Memory        HostMemoryInfo      `json:"memory"`
	Disks         []HostDiskInfo      `json:"disks"`
	Interfaces    []HostInterfaceInfo `json:"interfaces"`
	TCPCongestion string              `json:"tcp_congestion"`
	Connections   HostConnectionsInfo `json:"connections"`
	DetectedIPv4  string              `json:"detected_ipv4,omitempty"`
	DetectedIPv6  string              `json:"detected_ipv6,omitempty"`
}

// HostCPUInfo describes the host processor model and logical core count.
type HostCPUInfo struct {
	Model string `json:"model"`
	Cores int    `json:"cores"`
}

// HostMemoryInfo captures host RAM and swap capacity and usage in bytes.
type HostMemoryInfo struct {
	RAMTotalBytes  uint64 `json:"ram_total_bytes"`
	RAMUsedBytes   uint64 `json:"ram_used_bytes"`
	RAMAvailBytes  uint64 `json:"ram_avail_bytes"`
	SwapTotalBytes uint64 `json:"swap_total_bytes"`
	SwapAvailBytes uint64 `json:"swap_avail_bytes"`
	SwapUsedBytes  uint64 `json:"swap_used_bytes"`
}

// HostDiskInfo describes a mounted filesystem's capacity and usage in bytes.
type HostDiskInfo struct {
	Mountpoint string  `json:"mountpoint"`
	Device     string  `json:"device"`
	FSType     string  `json:"fs_type"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	AvailBytes uint64  `json:"avail_bytes"`
	UsedPct    float64 `json:"used_pct"`
}

// HostInterfaceInfo describes a host network interface, its addresses, MTU, and link state.
type HostInterfaceInfo struct {
	Name  string   `json:"name"`
	IPv4  []string `json:"ipv4"`
	IPv6  []string `json:"ipv6"`
	MTU   int      `json:"mtu"`
	State string   `json:"state"`
	MAC   string   `json:"mac,omitempty"`
}

// HostConnectionsInfo reports active kernel TCP and UDP socket counts.
type HostConnectionsInfo struct {
	TCP         int `json:"tcp"`
	UDP         int `json:"udp"`
	TCPTimeWait int `json:"tcp_time_wait,omitempty"`
	Total       int `json:"total"`
}
