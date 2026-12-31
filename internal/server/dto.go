package server

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// HealthResponse is returned by GET /api/v1/health.
type HealthResponse struct {
	Status          string `json:"status"`
	Version         string `json:"version"`
	Commit          string `json:"commit"`
	WebEmbedded     bool   `json:"web_embedded"`
	PasskeysEnabled bool   `json:"passkeys_enabled"`
}

// ReadyResponse is returned by GET /api/v1/ready.
type ReadyResponse struct {
	Status string `json:"status"`
}

// SystemDatabasePoolDTO reports live PostgreSQL pool statistics.
type SystemDatabasePoolDTO struct {
	AcquiredConns int32 `json:"acquired_conns"`
	IdleConns     int32 `json:"idle_conns"`
	TotalConns    int32 `json:"total_conns"`
	MaxConns      int32 `json:"max_conns"`
}

// SystemDatabaseResponse is returned by GET /api/v1/system/database.
type SystemDatabaseResponse struct {
	Engine        string                `json:"engine"`
	Status        string                `json:"status"`
	ServerVersion string                `json:"server_version"`
	SchemaVersion int                   `json:"schema_version"`
	Pool          SystemDatabasePoolDTO `json:"pool"`
}

// LoginResponse is returned by POST /api/v1/auth/login and POST /api/v1/auth/totp.
type LoginResponse struct {
	Authenticated  bool                `json:"authenticated"`
	TOTPRequired   bool                `json:"totp_required"`
	ChallengeToken string              `json:"challenge_token,omitempty"`
	Admin          *auth.AdminIdentity `json:"admin,omitempty"`
	CSRFToken      string              `json:"csrf_token,omitempty"`
}

// MeResponse is returned by GET /api/v1/auth/me.
type MeResponse struct {
	Admin                    auth.AdminIdentity `json:"admin"`
	CSRFToken                string             `json:"csrf_token"`
	StepUpExpiresAt          *time.Time         `json:"step_up_expires_at,omitempty"`
	ElevatedUntil            *time.Time         `json:"elevated_until,omitempty"`
	ElevatedSecondsRemaining int                `json:"elevated_seconds_remaining"`
	RecoveryCodesRemaining   int                `json:"recovery_codes_remaining"`
	PasskeysEnabled          bool               `json:"passkeys_enabled"`
	PasskeysCount            int                `json:"passkeys_count"`
}

// PasskeyDTO is the secret-free representation of a registered WebAuthn passkey.
type PasskeyDTO = auth.PasskeyInfo

// PasskeyBeginResponse carries the single-use ceremony token and WebAuthn options payload.
type PasskeyBeginResponse struct {
	ChallengeToken string `json:"challenge_token"`
	Options        any    `json:"options"`
}

// StepUpResponse is returned by POST /api/v1/auth/step-up.
type StepUpResponse struct {
	OK                       bool      `json:"ok"`
	StepUpExpiresAt          time.Time `json:"step_up_expires_at"`
	ElevatedUntil            time.Time `json:"elevated_until"`
	ElevatedSecondsRemaining int       `json:"elevated_seconds_remaining"`
}

// StepUpLockResponse is returned by POST /api/v1/auth/step-up/lock.
type StepUpLockResponse struct {
	OK                       bool `json:"ok"`
	ElevatedSecondsRemaining int  `json:"elevated_seconds_remaining"`
}

// TOTPRecoveryCodesResponse is returned by POST /api/v1/auth/totp/recovery-codes/regenerate.
type TOTPRecoveryCodesResponse struct {
	RecoveryCodes          []string `json:"recovery_codes"`
	RecoveryCodesRemaining int      `json:"recovery_codes_remaining"`
}

// APITokenDTO is the secret-free representation of a scoped API token.
type APITokenDTO = auth.APITokenInfo

// CreateAPITokenResponse is returned (201 Created) once when creating a scoped API token.
type CreateAPITokenResponse struct {
	Token    string      `json:"token"`
	APIToken APITokenDTO `json:"api_token"`
}

// ProxyTLSSelfCheckResponse reports proxy trust and TLS header diagnostics for the current request.
type ProxyTLSSelfCheckResponse struct {
	Status               string   `json:"status"`
	DetectedClientIP     string   `json:"detected_client_ip"`
	RemoteAddr           string   `json:"remote_addr"`
	TrustProxyClient     bool     `json:"trust_proxy_client"`
	ViaTrustedProxy      bool     `json:"via_trusted_proxy"`
	TrustedProxiesCount  int      `json:"trusted_proxies_count"`
	DirectTLS            bool     `json:"direct_tls"`
	ForwardedProto       string   `json:"forwarded_proto"`
	ForwardedForPresent  bool     `json:"forwarded_for_present"`
	EffectiveHTTPS       bool     `json:"effective_https"`
	SecureCookiesPolicy  string   `json:"secure_cookies_policy"`
	SecureCookieResolved bool     `json:"secure_cookie_resolved"`
	Warnings             []string `json:"warnings"`
}

// EncryptionHealthResponse reports database envelope encryption posture without exposing key material.
type EncryptionHealthResponse struct {
	Status           string         `json:"status"`
	Configured       bool           `json:"configured"`
	ActiveKeyID      string         `json:"active_key_id"`
	StrictV2         bool           `json:"strict_v2"`
	KeyringKeyCount  int            `json:"keyring_key_count"`
	LegacyV1Rows     int            `json:"legacy_v1_rows"`
	LegacyV1ByColumn map[string]int `json:"legacy_v1_by_column"`
	Warnings         []string       `json:"warnings"`
}

// TOTPSetupResponse is returned by POST /api/v1/auth/totp/setup.
type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
	QRSVG      string `json:"qr_svg,omitempty"`
}

// TOTPEnableResponse is returned by POST /api/v1/auth/totp/enable.
type TOTPEnableResponse struct {
	TOTPEnabled   bool     `json:"totp_enabled"`
	RecoveryCodes []string `json:"recovery_codes"`
	CSRFToken     string   `json:"csrf_token,omitempty"`
}

// TOTPDisableResponse is returned by POST /api/v1/auth/totp/disable.
type TOTPDisableResponse struct {
	TOTPEnabled bool   `json:"totp_enabled"`
	CSRFToken   string `json:"csrf_token,omitempty"`
}

// RevokeOtherSessionsResponse is returned by POST /api/v1/auth/sessions/revoke-others.
type RevokeOtherSessionsResponse struct {
	Revoked int64 `json:"revoked"`
}

// ChangePasswordResponse is returned by POST /api/v1/auth/change-password.
type ChangePasswordResponse struct {
	OK        bool   `json:"ok"`
	CSRFToken string `json:"csrf_token,omitempty"`
}

// NotifyTestResponse is returned by POST /api/v1/notify/test.
type NotifyTestResponse struct {
	OK     bool `json:"ok"`
	SentTo int  `json:"sent_to"`
}

// RealityKeypairDTO is returned by POST /api/v1/nodes/reality-keygen.
type RealityKeypairDTO = driverxray.RealityKeypair

// NodeTunnelStatusDTO summarizes the live reverse-tunnel connection state for a reverse-mode node.
type NodeTunnelStatusDTO struct {
	Connected   bool       `json:"connected"`
	Transport   string     `json:"transport,omitempty"`
	RemoteAddr  string     `json:"remote_addr,omitempty"`
	ConnectedAt *time.Time `json:"connected_at,omitempty"`
	UptimeSec   int64      `json:"uptime_sec"`
}

// NodeJoinTokenDTO describes a persisted one-time enrollment token without exposing the secret.
type NodeJoinTokenDTO struct {
	ID            int64      `json:"id"`
	NodeName      string     `json:"node_name"`
	HostLabelBase string     `json:"host_label_base,omitempty"`
	PublicDomain  string     `json:"public_domain,omitempty"`
	PublicIPv4    string     `json:"public_ipv4,omitempty"`
	PublicIPv6    string     `json:"public_ipv6,omitempty"`
	Enabled       bool       `json:"enabled"`
	DNSProviderID *int64     `json:"dns_provider_id,omitempty"`
	CreatedBy     string     `json:"created_by"`
	Status        string     `json:"status"`
	ExpiresAt     time.Time  `json:"expires_at"`
	UsedAt        *time.Time `json:"used_at"`
	UsedNodeID    *int64     `json:"used_node_id"`
	RevokedAt     *time.Time `json:"revoked_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// CreateNodeJoinTokenResponse is returned (201 Created) by POST /api/v1/node-join-tokens.
// Token, JoinCommand, and ManualJoinCommand are returned once on creation and never retrievable afterwards.
type CreateNodeJoinTokenResponse struct {
	ID                int64     `json:"id"`
	Token             string    `json:"token"`
	NodeName          string    `json:"node_name"`
	ServerURL         string    `json:"server_url"`
	CASHA256          string    `json:"ca_sha256"`
	JoinCommand       string    `json:"join_command"`
	ManualJoinCommand string    `json:"manual_join_command,omitempty"`
	TunnelEnabled     bool      `json:"tunnel_enabled"`
	ExpiresAt         time.Time `json:"expires_at"`
	CreatedAt         time.Time `json:"created_at"`
}

// ListNodeJoinTokensResponse is returned by GET /api/v1/node-join-tokens.
type ListNodeJoinTokensResponse struct {
	Items         []NodeJoinTokenDTO `json:"items"`
	Total         int                `json:"total"`
	TunnelEnabled bool               `json:"tunnel_enabled"`
	ServerURL     string             `json:"server_url"`
	CASHA256      string             `json:"ca_sha256"`
}

// NodeDTO represents a cluster node without any encrypted private keys.
type NodeDTO struct {
	ID                 int64                           `json:"id"`
	Name               string                          `json:"name"`
	ConnectionMode     string                          `json:"connection_mode"`
	AgentID            string                          `json:"agent_id,omitempty"`
	Tunnel             *NodeTunnelStatusDTO            `json:"tunnel,omitempty"`
	AgentAddr          string                          `json:"agent_addr"`
	CoreType           string                          `json:"core_type"`
	CoreConfigured     bool                            `json:"core_configured"`
	CoreRunning        bool                            `json:"core_running"`
	TrafficStatsMode   string                          `json:"traffic_stats_mode,omitempty"`
	AgentVersion       string                          `json:"agent_version"`
	InstalledCores     []proto.InstalledCoreInfo       `json:"installed_cores"`
	CoreConfig         json.RawMessage                 `json:"core_config"`
	ClientInbounds     []core.ClientInboundDescriptor  `json:"client_inbounds"`
	TransitInbounds    []core.TransitInboundDescriptor `json:"transit_inbounds"`
	ConfigMode         string                          `json:"config_mode"`
	PublicIPv4         string                          `json:"public_ipv4"`
	PublicIPv6         string                          `json:"public_ipv6"`
	DetectedIPv4       string                          `json:"detected_ipv4,omitempty"`
	DetectedIPv6       string                          `json:"detected_ipv6,omitempty"`
	DetectedIPSource   string                          `json:"detected_ip_source,omitempty"`
	DetectedIPAt       *time.Time                      `json:"detected_ip_at,omitempty"`
	IPv4Drift          bool                            `json:"ipv4_drift"`
	IPv6Drift          bool                            `json:"ipv6_drift"`
	PublicDomain       string                          `json:"public_domain"`
	PublishIPv6        bool                            `json:"publish_ipv6"`
	WGIP               string                          `json:"wg_ip"`
	RealityMode        string                          `json:"reality_mode"`
	RealitySNI         string                          `json:"reality_sni"`
	RealityDest        string                          `json:"reality_dest"`
	CoverTLSPort       int                             `json:"cover_tls_port"`
	ExitSNIMux         bool                            `json:"exit_sni_mux"`
	BehindSNIMux       bool                            `json:"behind_sni_mux"`
	DirectPort         int                             `json:"direct_port"`
	TransitPort        int                             `json:"transit_port"`
	RealityPublicKey   string                          `json:"reality_public_key"`
	RealityShortID     string                          `json:"reality_short_id"`
	HostLabelBase      string                          `json:"host_label_base"`
	ClientTransport    string                          `json:"client_transport"`
	TransitTransport   string                          `json:"transit_transport"`
	DNSProviderID      *int64                          `json:"dns_provider_id"`
	DNSProviderMeta    map[string]string               `json:"dns_provider_meta"`
	Enabled            bool                            `json:"enabled"`
	LastSeenAt         *time.Time                      `json:"last_seen_at"`
	LastXrayVersion    string                          `json:"last_xray_version"`
	LastCoreVersion    string                          `json:"last_core_version"`
	LastConfigHash     string                          `json:"last_config_hash"`
	ObservedConfigHash string                          `json:"observed_config_hash"`
	LastCertSerialHex  string                          `json:"last_cert_serial_hex,omitempty"`
	LastCertExpiresAt  *time.Time                      `json:"last_cert_expires_at,omitempty"`
	LastError          string                          `json:"last_error"`
	CreatedAt          time.Time                       `json:"created_at"`
	UpdatedAt          time.Time                       `json:"updated_at"`
}

// CoreFieldOptionDTO describes an allowed enum option for a core config field.
type CoreFieldOptionDTO struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// CoreFieldMetadataDTO describes schema/UI metadata for a single field in core_config.
type CoreFieldMetadataDTO struct {
	Name        string               `json:"name"`
	Label       string               `json:"label"`
	Type        string               `json:"type"`
	Default     any                  `json:"default,omitempty"`
	Description string               `json:"description,omitempty"`
	Options     []CoreFieldOptionDTO `json:"options,omitempty"`
}

// CoreSpecDTO describes one registered proxy/relay core driver returned by GET /api/v1/cores.
type CoreSpecDTO struct {
	Type           string                 `json:"type"`
	DisplayName    string                 `json:"display_name"`
	ConfigFormat   string                 `json:"config_format"`
	TemplateFormat string                 `json:"template_format"`
	Capabilities   core.CoreCapabilities  `json:"capabilities"`
	DefaultConfig  map[string]any         `json:"default_config"`
	Fields         []CoreFieldMetadataDTO `json:"fields"`
}

// CoreSettingsDTO represents global core defaults and client subscription templates.
type CoreSettingsDTO struct {
	DefaultFingerprint string `json:"default_fingerprint"`
	XHTTPPath          string `json:"xhttp_path"`
	XHTTPMode          string `json:"xhttp_mode"`
	XPaddingBytes      string `json:"x_padding_bytes"`
	ClashTemplate      string `json:"clash_template"`
	SingboxTemplate    string `json:"singbox_template"`
	XrayJSONTemplate   string `json:"xray_json_template"`
}

// NodeHostInfoDTO is returned by GET /api/v1/nodes/{id}/hostinfo.
type NodeHostInfoDTO struct {
	NodeID        int64                     `json:"node_id"`
	Timestamp     int64                     `json:"timestamp"`
	Hostname      string                    `json:"hostname"`
	OS            string                    `json:"os"`
	Distro        string                    `json:"distro"`
	DistroID      string                    `json:"distro_id,omitempty"`
	Kernel        string                    `json:"kernel"`
	Arch          string                    `json:"arch"`
	UptimeSec     uint64                    `json:"uptime_sec"`
	CPU           proto.HostCPUInfo         `json:"cpu"`
	Memory        proto.HostMemoryInfo      `json:"memory"`
	Disks         []proto.HostDiskInfo      `json:"disks"`
	Interfaces    []proto.HostInterfaceInfo `json:"interfaces"`
	TCPCongestion string                    `json:"tcp_congestion"`
	Connections   proto.HostConnectionsInfo `json:"connections"`
	DetectedIPv4  string                    `json:"detected_ipv4,omitempty"`
	DetectedIPv6  string                    `json:"detected_ipv6,omitempty"`
}

// NodeBoundProviderDTO represents a provider bound to a node with live capabilities and per-node metadata.
type NodeBoundProviderDTO struct {
	ID             int64                   `json:"id"`
	Name           string                  `json:"name"`
	Kind           string                  `json:"kind"`
	Category       string                  `json:"category"`
	ConfiguredKeys []string                `json:"configured_keys"`
	Capabilities   ProviderCapabilitiesDTO `json:"capabilities"`
	Meta           map[string]string       `json:"meta"`
}

// NodeXrayStatusDTO summarizes a node's Xray runtime state for the node detail view.
type NodeXrayStatusDTO struct {
	XrayUp             bool       `json:"xray_up"`
	LastSeenAt         *time.Time `json:"last_seen_at"`
	LastXrayVersion    string     `json:"last_xray_version"`
	LastConfigHash     string     `json:"last_config_hash"`
	ObservedConfigHash string     `json:"observed_config_hash"`
	LastError          string     `json:"last_error"`
	ActiveUsers        int        `json:"active_users"`
}

// NodeMTLSCertDTO summarizes the node's mTLS certificate expiry and status.
type NodeMTLSCertDTO struct {
	Status    string     `json:"status"`
	SubjectCN string     `json:"subject_cn,omitempty"`
	Serial    string     `json:"serial,omitempty"`
	NotBefore *time.Time `json:"not_before,omitempty"`
	NotAfter  *time.Time `json:"not_after,omitempty"`
	DaysLeft  *float64   `json:"days_left,omitempty"`
}

// NodeLatestMetricsDTO captures the latest persisted telemetry snapshot for a node.
type NodeLatestMetricsDTO struct {
	TS            int64   `json:"ts"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  int64   `json:"mem_used_bytes"`
	MemTotalBytes int64   `json:"mem_total_bytes"`
	NetRxBps      int64   `json:"net_rx_bps"`
	NetTxBps      int64   `json:"net_tx_bps"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Load1         float64 `json:"load1"`
	XrayUp        bool    `json:"xray_up"`
	ActiveUsers   int     `json:"active_users"`
}

// NodeDetailDTO is returned by GET /api/v1/nodes/{id}/detail.
type NodeDetailDTO struct {
	Node           NodeDTO               `json:"node"`
	DNSProvider    *NodeBoundProviderDTO `json:"dns_provider"`
	XrayStatus     NodeXrayStatusDTO     `json:"xray_status"`
	MTLSCert       NodeMTLSCertDTO       `json:"mtls_cert"`
	Chains         []ChainDTO            `json:"chains"`
	LatestMetrics  *NodeLatestMetricsDTO `json:"latest_metrics"`
	LatestIPChecks []IPCheckDTO          `json:"latest_ip_checks"`
}

// NodeDNSRecordChangeDTO describes one DNS record outcome from POST /api/v1/nodes/{id}/dns/sync.
type NodeDNSRecordChangeDTO = cluster.NodeDNSRecordChangeDTO

// NodeDNSSyncResponse is returned by POST /api/v1/nodes/{id}/dns/sync.
type NodeDNSSyncResponse = cluster.NodeDNSSyncResponse

// NodeSyncResponse is returned by POST /api/v1/nodes/{id}/sync.
type NodeSyncResponse struct {
	OK         bool   `json:"ok"`
	NodeID     int64  `json:"node_id"`
	ConfigHash string `json:"config_hash"`
}

// NodeRestartResponse is returned by POST /api/v1/nodes/{id}/restart.
type NodeRestartResponse struct {
	OK          bool   `json:"ok"`
	NodeID      int64  `json:"node_id"`
	XrayVersion string `json:"xray_version"`
}

// NodeCoreSwitchResponse is returned by POST /api/v1/nodes/{id}/core/switch.
type NodeCoreSwitchResponse struct {
	OK               bool                      `json:"ok"`
	NodeID           int64                     `json:"node_id"`
	PreviousCoreType string                    `json:"previous_core_type"`
	CoreType         string                    `json:"core_type"`
	StoppedPrevious  bool                      `json:"stopped_previous"`
	Active           bool                      `json:"active"`
	CoreVersion      string                    `json:"core_version,omitempty"`
	InstalledCores   []proto.InstalledCoreInfo `json:"installed_cores"`
	Node             NodeDTO                   `json:"node"`
}

// InstallNodeCoreResponseDTO is returned (202 Accepted) by POST /api/v1/nodes/{id}/core/install.
type InstallNodeCoreResponseDTO struct {
	JobID    string `json:"job_id"`
	CoreType string `json:"core_type"`
	Version  string `json:"version"`
	State    string `json:"state"`
	Delivery string `json:"delivery"`
}

// CoreInstallStatusDTO is returned by GET /api/v1/nodes/{id}/core/install/status.
type CoreInstallStatusDTO struct {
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

// CoreReleaseItemDTO describes a single verified release asset returned by GET /api/v1/nodes/{id}/core/releases.
type CoreReleaseItemDTO struct {
	Version     string `json:"version"`
	Tag         string `json:"tag"`
	PublishedAt string `json:"published_at"`
	Latest      bool   `json:"latest"`
	Prerelease  bool   `json:"prerelease"`
	AssetName   string `json:"asset_name"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
}

// CoreReleaseCatalogDTO is returned by GET /api/v1/nodes/{id}/core/releases.
type CoreReleaseCatalogDTO struct {
	CoreType  string               `json:"core_type"`
	Arch      string               `json:"arch"`
	Repo      string               `json:"repo"`
	FetchedAt string               `json:"fetched_at"`
	Items     []CoreReleaseItemDTO `json:"items"`
}

// UserDTO represents a VPN owner account with aggregated subscription counts and traffic.
type UserDTO struct {
	ID                       int64     `json:"id"`
	Username                 string    `json:"username"`
	DisplayName              string    `json:"display_name"`
	TelegramID               string    `json:"telegram_id"`
	Status                   string    `json:"status"`
	Note                     string    `json:"note"`
	SubscriptionsCount       int       `json:"subscriptions_count"`
	ActiveSubscriptionsCount int       `json:"active_subscriptions_count"`
	TotalTrafficUsedBytes    int64     `json:"total_traffic_used_bytes"`
	TotalTrafficLimitBytes   int64     `json:"total_traffic_limit_bytes"`
	ConnectedIP              string    `json:"connected_ip,omitempty"`
	OnlineIPs                []string  `json:"online_ips,omitempty"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// UserDetailDTO represents a VPN owner account together with its owned subscriptions.
type UserDetailDTO struct {
	UserDTO
	Subscriptions []SubscriptionDTO `json:"subscriptions"`
}

// SubscriptionChainDTO describes one chain binding attached to a SubscriptionDTO.
type SubscriptionChainDTO struct {
	ChainID    int64  `json:"chain_id"`
	ChainName  string `json:"chain_name"`
	ChainLabel string `json:"chain_label"`
	ClientUUID string `json:"client_uuid"`
}

// SubscriptionDTO represents a single VPN device subscription profile.
type SubscriptionDTO struct {
	ID                   int64                  `json:"id"`
	UserID               int64                  `json:"user_id"`
	Username             string                 `json:"username"`
	UserDisplayName      string                 `json:"user_display_name"`
	UserStatus           string                 `json:"user_status"`
	AccessGroupID        *int64                 `json:"access_group_id"`
	AccessGroupName      string                 `json:"access_group_name"`
	Name                 string                 `json:"name"`
	XrayEmail            string                 `json:"xray_email"`
	VLESSUUID            string                 `json:"vless_uuid"`
	SubToken             string                 `json:"sub_token"`
	SubURL               string                 `json:"sub_url"`
	MirrorURLs           []string               `json:"mirror_urls,omitempty"`
	Status               string                 `json:"status"`
	TrafficLimitBytes    int64                  `json:"traffic_limit_bytes"`
	TrafficUsedBytes     int64                  `json:"traffic_used_bytes"`
	TrafficResetStrategy string                 `json:"traffic_reset_strategy"`
	MaxDevices           int                    `json:"max_devices"`
	HWIDMode             string                 `json:"hwid_mode"`
	DeviceCount          int                    `json:"device_count"`
	LastResetAt          *time.Time             `json:"last_reset_at"`
	ExpireAt             *time.Time             `json:"expire_at"`
	ChainIDs             []int64                `json:"chain_ids"`
	EffectiveChainIDs    []int64                `json:"effective_chain_ids"`
	Chains               []SubscriptionChainDTO `json:"chains"`
	ConnectedIP          string                 `json:"connected_ip,omitempty"`
	OnlineIPs            []string               `json:"online_ips,omitempty"`
	Note                 string                 `json:"note"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

// SubscriptionFormatsDTO lists direct format-specific subscription links.
type SubscriptionFormatsDTO struct {
	VLESS   string `json:"vless"`
	SingBox string `json:"singbox"`
	Clash   string `json:"clash"`
	HTML    string `json:"html"`
	JSON    string `json:"json"`
}

// SubscriptionMirrorPreviewDTO lists a single mirror subscription URL, its format links, and its QR code.
type SubscriptionMirrorPreviewDTO struct {
	BaseURL string                 `json:"base_url"`
	SubURL  string                 `json:"sub_url"`
	Formats SubscriptionFormatsDTO `json:"formats"`
	QRSVG   string                 `json:"qr_svg"`
}

// SubscriptionPreviewDTO is returned by GET /api/v1/subscriptions/{id}/subscription.
type SubscriptionPreviewDTO struct {
	SubURL  string                         `json:"sub_url"`
	Formats SubscriptionFormatsDTO         `json:"formats"`
	QRSVG   string                         `json:"qr_svg"`
	Mirrors []SubscriptionMirrorPreviewDTO `json:"mirrors"`
}

// AdminDTO represents an admin operator account without secrets or password hashes.
type AdminDTO struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	Role        string    `json:"role"`
	TOTPEnabled bool      `json:"totp_enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GeneralSettingsDTO represents effective runtime general/profile/subscription settings.
type GeneralSettingsDTO struct {
	ProfileTitle          string   `json:"profile_title"`
	ProfileUpdateHours    int      `json:"profile_update_hours"`
	SubBaseURL            string   `json:"sub_base_url"`
	SubBaseURLPlaceholder bool     `json:"sub_base_url_placeholder"`
	SubMirrorURLs         []string `json:"sub_mirror_urls"`
	SubPrefix             string   `json:"sub_prefix"`
}

// TelegramSettingsDTO represents Telegram runtime settings without exposing bot tokens.
type TelegramSettingsDTO struct {
	Enabled                 bool     `json:"enabled"`
	BotTokenConfigured      bool     `json:"bot_token_configured"`
	AllowedChatIDs          []int64  `json:"allowed_chat_ids"`
	AllowedUserIDs          []int64  `json:"allowed_user_ids"`
	APIBaseURL              string   `json:"api_base_url"`
	AllowedCustomAPIOrigins []string `json:"allowed_custom_api_origins,omitempty"`
}

// SubscriptionPageSettingsDTO represents effective subscription landing page settings.
type SubscriptionPageSettingsDTO struct {
	Title                 string   `json:"title"`
	Subtitle              string   `json:"subtitle"`
	SupportURL            string   `json:"support_url"`
	Announcement          string   `json:"announcement"`
	AnnounceURL           string   `json:"announce_url,omitempty"`
	DefaultLang           string   `json:"default_lang"`
	DefaultTheme          string   `json:"default_theme"`
	EnabledApps           []string `json:"enabled_apps"`
	CustomTemplateEnabled bool     `json:"custom_template_enabled"`
	CustomTemplateHTML    string   `json:"custom_template_html"`
	UsingTemplateFile     bool     `json:"using_template_file"`
}

// SubscriptionPagePreviewResponse is returned by POST /api/v1/settings/subscription-page/preview.
type SubscriptionPagePreviewResponse struct {
	HTML string `json:"html"`
	CSP  string `json:"csp"`
}

// NodeMetricSummaryDTO summarizes current health and metrics for a single node.
type NodeMetricSummaryDTO struct {
	NodeID          int64      `json:"node_id"`
	Name            string     `json:"name"`
	Enabled         bool       `json:"enabled"`
	XrayUp          bool       `json:"xray_up"`
	ActiveUsers     int        `json:"active_users"`
	CPUPct          float64    `json:"cpu_pct"`
	MemUsedBytes    int64      `json:"mem_used_bytes"`
	MemTotalBytes   int64      `json:"mem_total_bytes"`
	NetRxBps        int64      `json:"net_rx_bps"`
	NetTxBps        int64      `json:"net_tx_bps"`
	DiskUsedPct     float64    `json:"disk_used_pct"`
	Load1           float64    `json:"load1"`
	LastSeenAt      *time.Time `json:"last_seen_at"`
	LastXrayVersion string     `json:"last_xray_version"`
	LastError       string     `json:"last_error"`
	TransitDegraded bool       `json:"transit_degraded,omitempty"`
	TransitDetail   string     `json:"transit_detail,omitempty"`
}

// MetricsSummaryResponse is returned by GET /api/v1/metrics/summary.
type MetricsSummaryResponse struct {
	Nodes               []NodeMetricSummaryDTO `json:"nodes"`
	ActiveAlertsCount   int                    `json:"active_alerts_count"`
	TotalUsers          int                    `json:"total_users"`
	ActiveUsers         int                    `json:"active_users"`
	TotalSubscriptions  int                    `json:"total_subscriptions"`
	ActiveSubscriptions int                    `json:"active_subscriptions"`
}

// MetricPointDTO is one bucketed point returned by GET /api/v1/metrics/timeseries.
type MetricPointDTO struct {
	TS            int64   `json:"ts"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  int64   `json:"mem_used_bytes"`
	MemTotalBytes int64   `json:"mem_total_bytes"`
	NetRxBps      int64   `json:"net_rx_bps"`
	NetTxBps      int64   `json:"net_tx_bps"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Load1         float64 `json:"load1"`
	XrayUpRatio   float64 `json:"xray_up_ratio"`
	ActiveUsers   int     `json:"active_users"`
}

// MetricsTimeseriesResponse is returned by GET /api/v1/metrics/timeseries.
type MetricsTimeseriesResponse struct {
	NodeID int64            `json:"node_id"`
	Range  string           `json:"range"`
	Points []MetricPointDTO `json:"points"`
}

// AlertRuleDTO represents an alert rule.
type AlertRuleDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Metric      string     `json:"metric"`
	Operator    string     `json:"operator"`
	Threshold   float64    `json:"threshold"`
	DurationSec int        `json:"duration_sec"`
	Severity    string     `json:"severity"`
	Enabled     bool       `json:"enabled"`
	IsBuiltin   bool       `json:"is_builtin"`
	BuiltinKey  *string    `json:"builtin_key"`
	MutedUntil  *time.Time `json:"muted_until"`
}

// AlertEventDTO represents a firing or resolved alert event enriched with rule/node metadata.
type AlertEventDTO struct {
	ID         int64             `json:"id"`
	RuleID     *int64            `json:"rule_id"`
	RuleName   string            `json:"rule_name"`
	NodeID     *int64            `json:"node_id"`
	NodeName   string            `json:"node_name"`
	Source     string            `json:"source"`
	State      string            `json:"state"`
	Severity   string            `json:"severity"`
	Value      float64           `json:"value"`
	Message    string            `json:"message"`
	Meta       map[string]string `json:"meta"`
	FiredAt    time.Time         `json:"fired_at"`
	ResolvedAt *time.Time        `json:"resolved_at"`
}

// AlertMuteDTO represents an active flexible alert mute for a rule, a node, or both.
type AlertMuteDTO struct {
	ID         int64      `json:"id"`
	RuleID     *int64     `json:"rule_id"`
	RuleName   string     `json:"rule_name"`
	NodeID     *int64     `json:"node_id"`
	NodeName   string     `json:"node_name"`
	Mode       string     `json:"mode"`
	MutedUntil *time.Time `json:"muted_until"`
	Reason     string     `json:"reason"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

// SecurityWebhookEventResponse is returned by POST /api/v1/alerts/webhook/security.
type SecurityWebhookEventResponse struct {
	OK      bool  `json:"ok"`
	EventID int64 `json:"event_id"`
	Muted   bool  `json:"muted"`
}

// SecurityWebhookStatusDTO is returned by GET /api/v1/alerts/webhook/security/status.
type SecurityWebhookStatusDTO struct {
	Enabled         bool   `json:"enabled"`
	EndpointPath    string `json:"endpoint_path"`
	AuthHeader      string `json:"auth_header"`
	RateLimitPerMin int    `json:"rate_limit_per_min"`
	MaxBodyBytes    int    `json:"max_body_bytes"`
}

// SSEMetricTickEvent is emitted on SSE event "metric_tick".
type SSEMetricTickEvent struct {
	TS                int64                  `json:"ts"`
	ActiveAlertsCount int                    `json:"active_alerts_count"`
	Nodes             []NodeMetricSummaryDTO `json:"nodes"`
}

// SSENodeStatusEvent is emitted on SSE event "node_status".
type SSENodeStatusEvent struct {
	TS              int64      `json:"ts"`
	Action          string     `json:"action"`
	NodeID          int64      `json:"node_id"`
	Name            string     `json:"name"`
	Enabled         bool       `json:"enabled"`
	XrayUp          bool       `json:"xray_up"`
	LastSeenAt      *time.Time `json:"last_seen_at"`
	LastXrayVersion string     `json:"last_xray_version"`
	LastError       string     `json:"last_error"`
}

// SSEAlertTransitionEvent is emitted on SSE event "alert_transition".
type SSEAlertTransitionEvent struct {
	TS                int64         `json:"ts"`
	ActiveAlertsCount int           `json:"active_alerts_count"`
	Event             AlertEventDTO `json:"event"`
}

// GatewayDTO represents an external gateway without encrypted config or credentials.
type GatewayDTO struct {
	ID                int64           `json:"id"`
	Name              string          `json:"name"`
	Protocol          string          `json:"protocol"`
	Summary           json.RawMessage `json:"summary"`
	LastProbeOK       *bool           `json:"last_probe_ok"`
	LastProbeRTTMs    int64           `json:"last_probe_rtt_ms"`
	LastProbeEgressIP string          `json:"last_probe_egress_ip"`
	LastProbeAt       *time.Time      `json:"last_probe_at"`
	LastProbeError    string          `json:"last_probe_error"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// ChainHopDTO represents one ordered hop within a ChainDTO.
type ChainHopDTO struct {
	ID                        int64  `json:"id"`
	HopOrder                  int    `json:"hop_order"`
	Kind                      string `json:"kind"`
	NodeID                    *int64 `json:"node_id"`
	NodeName                  string `json:"node_name"`
	GatewayID                 *int64 `json:"gateway_id"`
	GatewayName               string `json:"gateway_name"`
	TransitFamily             string `json:"transit_family"`
	TransitInboundTag         string `json:"transit_inbound_tag"`
	FallbackTransitInboundTag string `json:"fallback_transit_inbound_tag"`
	TransitUUID               string `json:"transit_uuid"`
	PoolGroup                 string `json:"pool_group,omitempty"`
	PoolStrategy              string `json:"pool_strategy,omitempty"`
	TransitProtocol           string `json:"transit_protocol,omitempty"`
}

// ChainDTO represents a multi-hop proxy chain and its ordered hops.
type ChainDTO struct {
	ID               int64         `json:"id"`
	Name             string        `json:"name"`
	Label            string        `json:"label"`
	EntryPort        int           `json:"entry_port"`
	ClientInboundTag string        `json:"client_inbound_tag"`
	EgressMode       string        `json:"egress_mode"`
	GatewayID        *int64        `json:"gateway_id"`
	Enabled          bool          `json:"enabled"`
	LastProbeOK      *bool         `json:"last_probe_ok"`
	LastProbeStatus  string        `json:"last_probe_status"`
	LastProbeRTTMs   int64         `json:"last_probe_rtt_ms"`
	LastProbeError   string        `json:"last_probe_error"`
	LastProbeAt      *time.Time    `json:"last_probe_at"`
	Hops             []ChainHopDTO `json:"hops"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// IPCheckDTO represents one IPv4/IPv6 health probe record enriched with node name.
type IPCheckDTO struct {
	ID        int64     `json:"id"`
	NodeID    int64     `json:"node_id"`
	NodeName  string    `json:"node_name"`
	IP        string    `json:"ip"`
	Family    string    `json:"family"`
	Port      int       `json:"port"`
	OK        bool      `json:"ok"`
	RTTMs     int64     `json:"rtt_ms"`
	Detail    string    `json:"detail"`
	CheckedAt time.Time `json:"checked_at"`
}

// ProviderDTO represents a DNS provider exposing configured_keys and non-secret public_config.
type ProviderDTO struct {
	ID             int64             `json:"id"`
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Category       string            `json:"category"`
	ConfiguredKeys []string          `json:"configured_keys"`
	PublicConfig   map[string]string `json:"public_config"`
	LastTestOK     *bool             `json:"last_test_ok"`
	LastTestAt     *time.Time        `json:"last_test_at"`
	LastTestDetail string            `json:"last_test_detail"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// ProviderTestResponse represents the outcome of a live provider API connectivity test.
type ProviderTestResponse struct {
	OK          bool   `json:"ok"`
	LatencyMs   int64  `json:"latency_ms"`
	Detail      string `json:"detail"`
	AccountHint string `json:"account_hint,omitempty"`
}

// ProviderFieldDTO describes a single configurable field in a provider schema.
type ProviderFieldDTO struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Secret      bool     `json:"secret"`
	Required    bool     `json:"required"`
	Advanced    bool     `json:"advanced,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// ProviderCapabilitiesDTO describes automated DNS capabilities advertised by a provider.
type ProviderCapabilitiesDTO struct {
	CanManageDNS bool `json:"can_manage_dns"`
	CanManageTXT bool `json:"can_manage_txt,omitempty"`
}

// ProviderZoneDTO represents a DNS zone accessible to a DNS provider account.
type ProviderZoneDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
}

// ProviderZonesResponse wraps DNS zones accessible to a DNS provider credential set.
type ProviderZonesResponse struct {
	Items []ProviderZoneDTO `json:"items"`
}

// ProviderDescriptorDTO describes a built-in DNS provider from the catalog.
type ProviderDescriptorDTO struct {
	Kind         string                  `json:"kind"`
	Category     string                  `json:"category"`
	DisplayName  string                  `json:"display_name"`
	Description  string                  `json:"description"`
	Source       string                  `json:"source"`
	Capabilities ProviderCapabilitiesDTO `json:"capabilities"`
	Fields       []ProviderFieldDTO      `json:"fields"`
	NodeFields   []ProviderFieldDTO      `json:"node_fields,omitempty"`
}

// AuditDTO represents an immutable sanitized audit log entry.
type AuditDTO struct {
	ID         int64           `json:"id"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	TargetKind string          `json:"target_kind"`
	TargetID   string          `json:"target_id"`
	Meta       json.RawMessage `json:"meta"`
	CreatedAt  time.Time       `json:"created_at"`
}

// RevokeNodePKIResponse is returned by POST /api/v1/nodes/{id}/pki/revoke.
type RevokeNodePKIResponse struct {
	OK             bool      `json:"ok"`
	NodeID         int64     `json:"node_id"`
	SerialHex      string    `json:"serial_hex"`
	RevokedAt      time.Time `json:"revoked_at"`
	SessionsClosed int       `json:"sessions_closed"`
}

func parseProviderMetaOrEmpty(raw string) map[string]string {
	m, err := ipmgmt.ParseProviderMetaJSON(raw)
	if err != nil || m == nil {
		return map[string]string{}
	}
	return m
}

func nodeToDTO(reg *core.Registry, n store.Node) NodeDTO {
	return NodeToDTOWithRegistry(reg, n)
}

// NodeToDTO maps a store.Node into its public API NodeDTO representation.
func NodeToDTO(n store.Node) NodeDTO {
	return NodeToDTOWithRegistry(resolveCoreRegistry(nil), n)
}

// NodeToDTOWithRegistry maps a store.Node into its public API NodeDTO representation using reg.
func NodeToDTOWithRegistry(reg *core.Registry, n store.Node) NodeDTO {
	reg = resolveCoreRegistry(reg)
	coreType, configMode, clientTransport, transitTransport, connMode := normalizeNodeDTODefaults(n)
	lastCoreVersion, lastXrayVersion := resolveNodeDTOVersions(n, coreType)
	coreConfigured := coreType != core.CoreTypeNone
	detV4 := strings.TrimSpace(n.DetectedIPv4)
	detV6 := strings.TrimSpace(n.DetectedIPv6)
	ipv4Drift := detV4 != "" && !canonicalIPsEqual(n.PublicIPv4, detV4)
	ipv6Drift := detV6 != "" && !canonicalIPsEqual(n.PublicIPv6, detV6)

	dto := NodeDTO{
		ID:                 n.ID,
		Name:               n.Name,
		ConnectionMode:     connMode,
		AgentID:            strings.TrimSpace(n.AgentID),
		AgentAddr:          n.AgentAddr,
		CoreType:           coreType,
		CoreConfigured:     coreConfigured,
		CoreRunning:        coreConfigured && n.CoreRunning,
		TrafficStatsMode:   resolveNodeTrafficStatsModeDTO(n, coreType),
		AgentVersion:       strings.TrimSpace(n.AgentVersion),
		InstalledCores:     parseInstalledCoresOrEmpty(n.InstalledCoresJSON),
		CoreConfig:         normalizeNodeCoreConfigDTO(n, coreType, clientTransport, transitTransport),
		ClientInbounds:     resolveNodeClientInboundsDTO(reg, n, coreType),
		TransitInbounds:    resolveNodeTransitInboundsDTO(reg, n, coreType),
		ConfigMode:         configMode,
		PublicIPv4:         n.PublicIPv4,
		PublicIPv6:         n.PublicIPv6,
		DetectedIPv4:       detV4,
		DetectedIPv6:       detV6,
		DetectedIPSource:   strings.TrimSpace(n.DetectedIPSource),
		DetectedIPAt:       n.DetectedIPAt,
		IPv4Drift:          ipv4Drift,
		IPv6Drift:          ipv6Drift,
		PublicDomain:       n.PublicDomain,
		PublishIPv6:        n.PublishIPv6,
		WGIP:               n.WGIP,
		RealityMode:        n.RealityMode,
		RealitySNI:         n.RealitySNI,
		RealityDest:        n.RealityDest,
		CoverTLSPort:       n.CoverTLSPort,
		ExitSNIMux:         n.ExitSNIMux,
		BehindSNIMux:       n.ExitSNIMux,
		DirectPort:         n.DirectPort,
		TransitPort:        n.TransitPort,
		RealityPublicKey:   n.RealityPublicKey,
		RealityShortID:     n.RealityShortID,
		HostLabelBase:      n.HostLabelBase,
		ClientTransport:    clientTransport,
		TransitTransport:   transitTransport,
		DNSProviderID:      cloneInt64Ptr(n.DNSProviderID),
		DNSProviderMeta:    parseProviderMetaOrEmpty(n.DNSProviderMetaJSON),
		Enabled:            n.Enabled,
		LastSeenAt:         n.LastSeenAt,
		LastXrayVersion:    lastXrayVersion,
		LastCoreVersion:    lastCoreVersion,
		LastConfigHash:     n.LastConfigHash,
		ObservedConfigHash: n.ObservedConfigHash,
		LastCertSerialHex:  strings.TrimSpace(n.LastCertSerialHex),
		LastCertExpiresAt:  n.LastCertExpiresAt,
		LastError:          n.LastError,
		CreatedAt:          n.CreatedAt,
		UpdatedAt:          n.UpdatedAt,
	}
	if connMode == store.NodeConnectionModeReverse {
		dto.Tunnel = &NodeTunnelStatusDTO{Connected: false}
	}
	return dto
}

func resolveNodeTrafficStatsModeDTO(n store.Node, coreType string) string {
	if coreType == core.CoreTypeNone {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(n.TrafficStatsMode)) {
	case proto.TrafficStatsModeV2RayAPI, proto.TrafficStatsModeClashAPI, proto.TrafficStatsModeUnavailable:
		return strings.ToLower(strings.TrimSpace(n.TrafficStatsMode))
	}
	switch coreType {
	case core.CoreTypeXray:
		return proto.TrafficStatsModeV2RayAPI
	case core.CoreTypeHAProxy:
		return proto.TrafficStatsModeUnavailable
	case core.CoreTypeSingbox:
		for _, info := range parseInstalledCoresOrEmpty(n.InstalledCoresJSON) {
			if !strings.EqualFold(strings.TrimSpace(info.Type), proto.CoreTypeSingbox) || info.BuildTags == nil || !info.BuildTags.Known {
				continue
			}
			if info.BuildTags.HasV2RayAPI {
				return proto.TrafficStatsModeV2RayAPI
			}
			if info.BuildTags.HasClashAPI {
				return proto.TrafficStatsModeClashAPI
			}
			return proto.TrafficStatsModeUnavailable
		}
		return proto.TrafficStatsModeClashAPI
	default:
		return ""
	}
}

func resolveNodeClientInboundsDTO(reg *core.Registry, n store.Node, coreType string) []core.ClientInboundDescriptor {
	if coreType == core.CoreTypeNone || coreType == core.CoreTypeHAProxy {
		return []core.ClientInboundDescriptor{}
	}
	nc := storeNodeToGraphConfig(n)
	nc.CoreType = coreType
	descs, err := core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(nc))
	if err != nil || len(descs) == 0 {
		return []core.ClientInboundDescriptor{}
	}
	return descs
}

func resolveNodeTransitInboundsDTO(reg *core.Registry, n store.Node, coreType string) []core.TransitInboundDescriptor {
	if coreType == core.CoreTypeNone || coreType == core.CoreTypeHAProxy {
		return []core.TransitInboundDescriptor{}
	}
	nc := storeNodeToGraphConfig(n)
	nc.CoreType = coreType
	descs, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(nc))
	if err != nil || len(descs) == 0 {
		return []core.TransitInboundDescriptor{}
	}
	return descs
}

func normalizeNodeDTODefaults(n store.Node) (coreType, configMode, clientTransport, transitTransport, connMode string) {
	coreType = strings.ToLower(strings.TrimSpace(n.CoreType))
	if coreType == "" {
		coreType = core.CoreTypeXray
	}
	configMode = strings.ToLower(strings.TrimSpace(n.ConfigMode))
	if configMode == "" {
		configMode = core.ConfigModeManaged
	}
	clientTransport = n.ClientTransport
	if clientTransport == "" {
		clientTransport = topology.ClientTransportXHTTP
	}
	transitTransport = n.TransitTransport
	if transitTransport == "" {
		transitTransport = topology.TransitTransportXHTTP
	}
	connMode = strings.ToLower(strings.TrimSpace(n.ConnectionMode))
	if connMode == "" {
		connMode = store.NodeConnectionModeDirect
	}
	return coreType, configMode, clientTransport, transitTransport, connMode
}

func resolveNodeDTOVersions(n store.Node, coreType string) (lastCoreVersion, lastXrayVersion string) {
	if coreType == core.CoreTypeNone {
		return "", ""
	}
	lastCoreVersion = strings.TrimSpace(n.LastCoreVersion)
	if lastCoreVersion == "" {
		lastCoreVersion = strings.TrimSpace(n.LastXrayVersion)
	}
	lastXrayVersion = strings.TrimSpace(n.LastXrayVersion)
	if lastXrayVersion == "" && coreType == core.CoreTypeXray {
		lastXrayVersion = lastCoreVersion
	}
	return lastCoreVersion, lastXrayVersion
}

func (s *Server) enrichNodeDTO(n store.Node) NodeDTO {
	dto := nodeToDTO(s.effectiveCoreRegistry(), n)
	if dto.ConnectionMode != store.NodeConnectionModeReverse {
		return dto
	}
	if s != nil && s.tunnelStatus != nil {
		if snap, ok := s.tunnelStatus.GetTunnelSession(n.ID); ok && snap.Connected {
			connectedAt := snap.ConnectedAt.UTC()
			dto.Tunnel = &NodeTunnelStatusDTO{
				Connected:   true,
				Transport:   snap.Transport,
				RemoteAddr:  snap.RemoteAddr,
				ConnectedAt: &connectedAt,
				UptimeSec:   snap.UptimeSec,
			}
			if norm := pki.NormalizeCertSerialHex(snap.PeerCertSerial); norm != "" {
				dto.LastCertSerialHex = norm
			}
			if !snap.PeerCertExpiresAt.IsZero() {
				exp := snap.PeerCertExpiresAt.UTC()
				dto.LastCertExpiresAt = &exp
			}
		}
	}
	return dto
}

func normalizeNodeCoreConfigDTO(n store.Node, coreType, clientTransport, transitTransport string) json.RawMessage {
	if coreType == core.CoreTypeNone {
		return json.RawMessage("{}")
	}
	if coreType == core.CoreTypeXray {
		xNode := topology.NodeConfig{
			ID:               n.ID,
			Name:             n.Name,
			CoreType:         coreType,
			CoreConfigJSON:   n.CoreConfigJSON,
			ConfigMode:       n.ConfigMode,
			PublicIPv4:       n.PublicIPv4,
			PublicIPv6:       n.PublicIPv6,
			PublicDomain:     n.PublicDomain,
			PublishIPv6:      n.PublishIPv6,
			WGIP:             n.WGIP,
			RealityMode:      n.RealityMode,
			RealitySNI:       n.RealitySNI,
			RealityDest:      n.RealityDest,
			CoverTLSPort:     n.CoverTLSPort,
			ExitSNIMux:       n.ExitSNIMux,
			DirectPort:       n.DirectPort,
			TransitPort:      n.TransitPort,
			ClientTransport:  clientTransport,
			TransitTransport: transitTransport,
			RealityPublicKey: n.RealityPublicKey,
			RealityShortID:   n.RealityShortID,
			HostLabelBase:    n.HostLabelBase,
			Enabled:          n.Enabled,
		}
		if cfg, err := driverxray.CoreConfigFromNode(xNode); err == nil {
			if b, merr := json.Marshal(cfg); merr == nil {
				return json.RawMessage(b)
			}
		}
	}
	trimmed := strings.TrimSpace(n.CoreConfigJSON)
	if trimmed != "" && json.Valid([]byte(trimmed)) {
		return json.RawMessage(trimmed)
	}
	return json.RawMessage("{}")
}

func parseInstalledCoresOrEmpty(raw string) []proto.InstalledCoreInfo {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return []proto.InstalledCoreInfo{}
	}
	var out []proto.InstalledCoreInfo
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil || out == nil {
		return []proto.InstalledCoreInfo{}
	}
	return out
}

func hostInfoToDTO(nodeID int64, resp *proto.HostInfoResponse) NodeHostInfoDTO {
	if resp == nil {
		return NodeHostInfoDTO{
			NodeID:     nodeID,
			Disks:      []proto.HostDiskInfo{},
			Interfaces: []proto.HostInterfaceInfo{},
		}
	}
	disks := make([]proto.HostDiskInfo, len(resp.Disks))
	copy(disks, resp.Disks)

	ifaces := make([]proto.HostInterfaceInfo, len(resp.Interfaces))
	for i, iface := range resp.Interfaces {
		ipv4 := []string{}
		if len(iface.IPv4) > 0 {
			ipv4 = slices.Clone(iface.IPv4)
		}
		ipv6 := []string{}
		if len(iface.IPv6) > 0 {
			ipv6 = slices.Clone(iface.IPv6)
		}
		iface.IPv4 = ipv4
		iface.IPv6 = ipv6
		ifaces[i] = iface
	}

	return NodeHostInfoDTO{
		NodeID:        nodeID,
		Timestamp:     resp.Timestamp,
		Hostname:      resp.Hostname,
		OS:            resp.OS,
		Distro:        resp.Distro,
		DistroID:      resp.DistroID,
		Kernel:        resp.Kernel,
		Arch:          resp.Arch,
		UptimeSec:     resp.UptimeSec,
		CPU:           resp.CPU,
		Memory:        resp.Memory,
		Disks:         disks,
		Interfaces:    ifaces,
		TCPCongestion: resp.TCPCongestion,
		Connections:   resp.Connections,
		DetectedIPv4:  strings.TrimSpace(resp.DetectedIPv4),
		DetectedIPv6:  strings.TrimSpace(resp.DetectedIPv6),
	}
}

func certStatusToDTO(st pki.CertStatus) NodeMTLSCertDTO {
	status := st.Status
	if status == "" {
		status = pki.CertStatusUnavailable
	}
	return NodeMTLSCertDTO{
		Status:    status,
		SubjectCN: st.SubjectCN,
		Serial:    st.Serial,
		NotBefore: st.NotBefore,
		NotAfter:  st.NotAfter,
		DaysLeft:  st.DaysLeft,
	}
}

func userSummaryToDTO(u store.UserSummary) UserDTO {
	return UserDTO{
		ID:                       u.ID,
		Username:                 u.Username,
		DisplayName:              u.DisplayName,
		TelegramID:               u.TelegramID,
		Status:                   u.Status,
		Note:                     u.Note,
		SubscriptionsCount:       u.SubscriptionsCount,
		ActiveSubscriptionsCount: u.ActiveSubscriptionsCount,
		TotalTrafficUsedBytes:    u.TotalTrafficUsedBytes,
		TotalTrafficLimitBytes:   u.TotalTrafficLimitBytes,
		CreatedAt:                u.CreatedAt,
		UpdatedAt:                u.UpdatedAt,
	}
}

func subscriptionToDTO(s store.Subscription, subPreviewer SubPreviewer) SubscriptionDTO {
	subURL := ""
	var mirrorURLs []string
	if subPreviewer != nil && s.SubToken != "" {
		subURL = subPreviewer.BuildSubURL(s.SubToken)
		if mp, ok := subPreviewer.(SubMirrorPreviewer); ok {
			mirrors := mp.BuildSubMirrors(s.SubToken)
			if len(mirrors) > 0 {
				mirrorURLs = make([]string, len(mirrors))
				for i, m := range mirrors {
					mirrorURLs[i] = m.SubURL
				}
			}
		}
	}
	hwidMode := s.HWIDMode
	if hwidMode == "" {
		hwidMode = store.HWIDModeOff
	}
	return SubscriptionDTO{
		ID:                   s.ID,
		UserID:               s.UserID,
		Username:             s.Username,
		UserDisplayName:      s.UserDisplayName,
		UserStatus:           s.UserStatus,
		AccessGroupID:        s.AccessGroupID,
		AccessGroupName:      s.AccessGroupName,
		Name:                 s.Name,
		XrayEmail:            s.XrayEmail,
		VLESSUUID:            s.VLESSUUID,
		SubToken:             s.SubToken,
		SubURL:               subURL,
		MirrorURLs:           mirrorURLs,
		Status:               s.Status,
		TrafficLimitBytes:    s.TrafficLimitBytes,
		TrafficUsedBytes:     s.TrafficUsedBytes,
		TrafficResetStrategy: s.TrafficResetStrategy,
		MaxDevices:           s.MaxDevices,
		HWIDMode:             hwidMode,
		LastResetAt:          s.LastResetAt,
		ExpireAt:             s.ExpireAt,
		ChainIDs:             []int64{},
		EffectiveChainIDs:    []int64{},
		Chains:               []SubscriptionChainDTO{},
		Note:                 s.Note,
		CreatedAt:            s.CreatedAt,
		UpdatedAt:            s.UpdatedAt,
	}
}

func gatewayToDTO(gw store.ExternalGateway) GatewayDTO {
	return GatewayDTO{
		ID:                gw.ID,
		Name:              gw.Name,
		Protocol:          gw.Protocol,
		Summary:           rawJSONObjectOrEmpty(gw.SummaryJSON),
		LastProbeOK:       gw.LastProbeOK,
		LastProbeRTTMs:    gw.LastProbeRTTMs,
		LastProbeEgressIP: gw.LastProbeEgressIP,
		LastProbeAt:       gw.LastProbeAt,
		LastProbeError:    gw.LastProbeError,
		CreatedAt:         gw.CreatedAt,
		UpdatedAt:         gw.UpdatedAt,
	}
}

func chainToDTO(c store.Chain, nodeNames, gatewayNames map[int64]string) ChainDTO {
	hops := make([]ChainHopDTO, 0, len(c.Hops))
	for _, h := range c.Hops {
		kind := store.ChainHopKindNode
		var nodeIDPtr, gwIDPtr *int64
		var nodeName, gwName string
		tf := h.TransitFamily
		if h.IsGateway() {
			kind = store.ChainHopKindGateway
			gwIDPtr = cloneInt64Ptr(h.GatewayID)
			if h.GatewayID != nil {
				gwName = gatewayNames[*h.GatewayID]
			}
			if tf == "" {
				tf = topology.TransitFamilyAuto
			}
		} else {
			nodeIDPtr = cloneInt64Ptr(h.NodeID)
			if h.NodeID != nil {
				nodeName = nodeNames[*h.NodeID]
			}
			if tf == "" {
				tf = topology.TransitFamilyIPv4
			}
		}
		hops = append(hops, ChainHopDTO{
			ID:                        h.ID,
			HopOrder:                  h.HopOrder,
			Kind:                      kind,
			NodeID:                    nodeIDPtr,
			NodeName:                  nodeName,
			GatewayID:                 gwIDPtr,
			GatewayName:               gwName,
			TransitFamily:             tf,
			TransitInboundTag:         h.TransitInboundTag,
			FallbackTransitInboundTag: h.FallbackTransitInboundTag,
			TransitUUID:               h.TransitUUID,
			PoolGroup:                 h.PoolGroup,
			PoolStrategy:              h.PoolStrategy,
			TransitProtocol:           h.TransitProtocol,
		})
	}
	var gwID *int64
	if c.GatewayID != nil {
		v := *c.GatewayID
		gwID = &v
	}
	return ChainDTO{
		ID:               c.ID,
		Name:             c.Name,
		Label:            c.Label,
		EntryPort:        c.EntryPort,
		ClientInboundTag: c.ClientInboundTag,
		EgressMode:       c.EgressMode,
		GatewayID:        gwID,
		Enabled:          c.Enabled,
		LastProbeOK:      c.LastProbeOK,
		LastProbeStatus:  c.LastProbeStatus,
		LastProbeRTTMs:   c.LastProbeRTTMs,
		LastProbeError:   c.LastProbeError,
		LastProbeAt:      c.LastProbeAt,
		Hops:             hops,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
}

func adminToDTO(a store.Admin) AdminDTO {
	return AdminDTO{
		ID:          a.ID,
		Username:    a.Username,
		Role:        a.Role,
		TOTPEnabled: a.TOTPEnabled,
		CreatedAt:   a.CreatedAt,
		UpdatedAt:   a.UpdatedAt,
	}
}

func alertRuleToDTO(r store.AlertRule) AlertRuleDTO {
	var builtinKey *string
	if r.BuiltinKey != "" {
		k := r.BuiltinKey
		builtinKey = &k
	}
	return AlertRuleDTO{
		ID:          r.ID,
		Name:        r.Name,
		Metric:      r.Metric,
		Operator:    r.Operator,
		Threshold:   r.Threshold,
		DurationSec: r.DurationSec,
		Severity:    r.Severity,
		Enabled:     r.Enabled,
		IsBuiltin:   r.IsBuiltin,
		BuiltinKey:  builtinKey,
		MutedUntil:  r.MutedUntil,
	}
}

func ipCheckToDTO(c store.IPCheck, nodeNames map[int64]string) IPCheckDTO {
	return IPCheckDTO{
		ID:        c.ID,
		NodeID:    c.NodeID,
		NodeName:  nodeNames[c.NodeID],
		IP:        c.IP,
		Family:    c.Family,
		Port:      c.Port,
		OK:        c.OK,
		RTTMs:     c.RTTMs,
		Detail:    c.Detail,
		CheckedAt: c.CheckedAt,
	}
}

func auditToDTO(a store.AuditLog) AuditDTO {
	return AuditDTO{
		ID:         a.ID,
		Actor:      a.Actor,
		Action:     a.Action,
		TargetKind: a.TargetKind,
		TargetID:   a.TargetID,
		Meta:       rawJSONObjectOrEmpty(a.MetaJSON),
		CreatedAt:  a.CreatedAt,
	}
}

func providerCategory(_ string) string {
	return string(ipmgmt.CategoryDNS)
}

func capabilitiesToDTO(c ipmgmt.Capabilities) ProviderCapabilitiesDTO {
	return ProviderCapabilitiesDTO{
		CanManageDNS: c.CanManageDNS,
		CanManageTXT: c.CanManageTXT,
	}
}

func dnsZonesToDTO(in []ipmgmt.DNSZone) []ProviderZoneDTO {
	out := make([]ProviderZoneDTO, len(in))
	for i, z := range in {
		out[i] = ProviderZoneDTO{
			ID:     z.ID,
			Name:   z.Name,
			Status: z.Status,
		}
	}
	return out
}

func fieldDescriptorsToDTO(in []ipmgmt.FieldDescriptor) []ProviderFieldDTO {
	out := make([]ProviderFieldDTO, 0, len(in))
	for _, f := range in {
		var opts []string
		if len(f.Options) > 0 {
			opts = append([]string(nil), f.Options...)
		}
		out = append(out, ProviderFieldDTO{
			Key:         f.Key,
			Label:       f.Label,
			Type:        string(f.Type),
			Secret:      f.Secret,
			Required:    f.Required,
			Advanced:    f.Advanced,
			Placeholder: f.Placeholder,
			Options:     opts,
		})
	}
	return out
}

func providerDescriptorToDTO(d ipmgmt.ProviderDescriptor) ProviderDescriptorDTO {
	var nodeFields []ProviderFieldDTO
	if len(d.NodeFields) > 0 {
		nodeFields = fieldDescriptorsToDTO(d.NodeFields)
	}
	return ProviderDescriptorDTO{
		Kind:         d.Kind,
		Category:     string(d.Category),
		DisplayName:  d.DisplayName,
		Description:  d.Description,
		Source:       string(d.Source),
		Capabilities: capabilitiesToDTO(d.Capabilities),
		Fields:       fieldDescriptorsToDTO(d.Fields),
		NodeFields:   nodeFields,
	}
}

func extractProviderPublicConfig(cfg map[string]string, catalog ProviderCatalog, kind string) map[string]string {
	publicCfg := map[string]string{}
	if len(cfg) == 0 {
		return publicCfg
	}
	var allowedPublic map[string]bool
	hasDesc := false
	if catalog != nil {
		if desc, ok := catalog.GetDescriptor(kind); ok {
			hasDesc = true
			allowedPublic = make(map[string]bool, len(desc.Fields))
			for _, f := range desc.Fields {
				if !f.Secret && f.Type != ipmgmt.FieldTypePassword {
					allowedPublic[f.Key] = true
				}
			}
		}
	}
	for k, v := range cfg {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if hasDesc {
			if !allowedPublic[k] {
				continue
			}
		} else if isForbiddenMetaKey(k) {
			continue
		}
		if isForbiddenMetaValue(v) {
			continue
		}
		publicCfg[k] = v
	}
	return publicCfg
}

// providerToDTO extracts sorted key names and non-secret public_config from encrypted
// provider configuration without ever exposing secret values.
func providerToDTO(p store.Provider, cipher auth.Cipher, catalog ProviderCatalog) ProviderDTO {
	keys := []string{}
	publicCfg := map[string]string{}
	if p.ConfigEnc != "" && cipher != nil {
		if plain, err := crypto.DecryptField(cipher, p.ConfigEnc, store.AADProviderConfig(p.ID)); err == nil {
			buf := []byte(plain)
			var cfg map[string]string
			if uErr := json.Unmarshal(buf, &cfg); uErr == nil && len(cfg) > 0 {
				keys = make([]string, 0, len(cfg))
				for k := range cfg {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				publicCfg = extractProviderPublicConfig(cfg, catalog, p.Kind)
			}
			crypto.SecureZero(buf)
		}
	}
	category := p.Category
	if category == "" {
		category = providerCategory(p.Kind)
	}
	return ProviderDTO{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		Category:       category,
		ConfiguredKeys: keys,
		PublicConfig:   publicCfg,
		LastTestOK:     p.LastTestOK,
		LastTestAt:     p.LastTestAt,
		LastTestDetail: p.LastTestDetail,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
	}
}
