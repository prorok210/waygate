package store

import "time"

const (
	// AdminRoleOwner grants full administrative privileges including admin CRUD, global settings, and raw configs.
	AdminRoleOwner = "owner"
	// AdminRoleOperator grants day-to-day operational control (nodes, chains, gateways, users, mirrors, DNS, alerts).
	AdminRoleOperator = "operator"
	// AdminRoleViewer grants read-only access without secret reveals or mutations.
	AdminRoleViewer = "viewer"
)

// ValidAdminRole reports whether role is one of the supported RBAC roles.
func ValidAdminRole(role string) bool {
	switch role {
	case AdminRoleOwner, AdminRoleOperator, AdminRoleViewer:
		return true
	default:
		return false
	}
}

// Admin represents a row in the admins table.
// TOTPSecretEnc and RecoveryHashesJSON are stored as opaque encrypted strings ("v2:<kid>:<base64>" or legacy "v1:<base64>").
type Admin struct {
	ID                 int64
	Username           string
	Role               string
	PasswordHash       string
	TOTPSecretEnc      string
	TOTPEnabled        bool
	TOTPLastStep       int64
	RecoveryHashesJSON string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// RevokedCertSerial represents an explicitly revoked mTLS client certificate serial number.
type RevokedCertSerial struct {
	SerialHex string
	SubjectCN string
	Reason    string
	RevokedBy string
	RevokedAt time.Time
	ExpiresAt *time.Time
}

// Session represents a row in the sessions table.
type Session struct {
	ID              int64
	AdminID         int64
	TokenHash       string
	CSRFToken       string
	UserAgent       string
	ExpiresAt       time.Time
	StepUpExpiresAt *time.Time
	LastSeenAt      time.Time
	CreatedAt       time.Time
}

// APIToken represents a scoped personal access token in the api_tokens table.
// Only the SHA-256 token_hash and a short non-secret token_prefix are stored.
type APIToken struct {
	ID           int64
	AdminID      int64
	Name         string
	TokenPrefix  string
	TokenHash    string
	Role         string
	Scopes       []string
	AllowedCIDRs []string
	ExpiresAt    *time.Time
	LastUsedAt   *time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
}

const (
	// WebAuthnPurposeRegister identifies a passkey registration ceremony challenge.
	WebAuthnPurposeRegister = "register"
	// WebAuthnPurposeLogin identifies a passwordless passkey login ceremony challenge.
	WebAuthnPurposeLogin = "login"
	// WebAuthnPurposeStepUp identifies a session step-up verification ceremony challenge.
	WebAuthnPurposeStepUp = "step_up"
)

// WebAuthnCredential represents a registered FIDO2/WebAuthn passkey row in admin_webauthn_credentials.
type WebAuthnCredential struct {
	ID              int64
	AdminID         int64
	CredentialID    []byte
	PublicKey       []byte
	SignCount       uint32
	Transports      []string
	BackupEligible  bool
	BackupState     bool
	AAGUID          string
	Label           string
	AttestationType string
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

// WebAuthnChallenge represents a single-use, TTL-bounded WebAuthn ceremony record in webauthn_challenges.
type WebAuthnChallenge struct {
	ID              int64
	ChallengeHash   string
	Purpose         string
	AdminID         *int64
	SessionID       *int64
	SessionDataJSON string
	ExpiresAt       time.Time
	CreatedAt       time.Time
}

const (
	// NodeConnectionModeDirect identifies legacy inbound CP -> agent mTLS nodes.
	NodeConnectionModeDirect = "direct"
	// NodeConnectionModeReverse identifies outbound agent -> CP reverse-tunnel nodes.
	NodeConnectionModeReverse = "reverse"

	// NodeDetectedIPSourceHostInterface identifies public IPs detected from host network interfaces.
	NodeDetectedIPSourceHostInterface = "host_interface"
	// NodeDetectedIPSourceTunnelPeer identifies a public IP observed from the agent's reverse-tunnel TCP peer.
	NodeDetectedIPSourceTunnelPeer = "tunnel_peer"
)

// Node represents a row in the nodes table.
// RealityPrivateKeyEnc and ConfigTemplateEnc are stored as opaque encrypted strings ("v2:<kid>:<base64>" or legacy "v1:<base64>").
type Node struct {
	ID                   int64
	Name                 string
	ConnectionMode       string // "direct" | "reverse" (default "direct")
	AgentID              string // immutable client certificate identity for reverse-tunnel nodes
	AgentAddr            string
	PublicIPv4           string
	PublicIPv6           string
	DetectedIPv4         string
	DetectedIPv6         string
	DetectedIPSource     string // "" | "host_interface" | "tunnel_peer"
	DetectedIPAt         *time.Time
	PublicDomain         string
	PublishIPv6          bool
	WGIP                 string
	CoreType             string // e.g. "none", "xray", "haproxy" (default "xray")
	CoreConfigJSON       string // core-specific JSON object (default "{}")
	ConfigMode           string // "managed" | "template" | "raw" (default "managed")
	ConfigTemplateEnc    string // opaque encrypted template/raw payload ("v2:<kid>:<base64>" or legacy "v1:<base64>")
	AgentVersion         string // latest reported waygate-agent version
	InstalledCoresJSON   string // JSON array of proto.InstalledCoreInfo (default "[]")
	CoreRunning          bool   // latest reported active core running state
	TrafficStatsMode     string // latest reported traffic stats mode ("", "v2ray_api", "clash_api", "unavailable")
	RealityMode          string // "self_steal" | "external"
	RealitySNI           string
	RealityDest          string
	CoverTLSPort         int
	ExitSNIMux           bool
	DirectPort           int
	TransitPort          int
	ClientTransport      string // "xhttp" | "vision"
	TransitTransport     string // "xhttp" | "vision"
	RealityPrivateKeyEnc string
	RealityPublicKey     string
	RealityShortID       string
	HostLabelBase        string
	DNSProviderID        *int64
	DNSProviderMetaJSON  string
	Enabled              bool
	LastSeenAt           *time.Time
	LastXrayVersion      string
	LastCoreVersion      string
	LastConfigHash       string
	ObservedConfigHash   string
	LastStructuralHash   string
	LastError            string
	LastCertSerialHex    string
	LastCertExpiresAt    *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// NodeFilter restricts ListNodes results.
type NodeFilter struct {
	EnabledOnly bool
}

// NodeRuntimeStatus captures runtime telemetry fields reported by waygate-agent
// without mutating administrative node configuration, last_config_hash, or last_error.
type NodeRuntimeStatus struct {
	LastSeenAt          time.Time
	AgentVersion        string
	LastXrayVersion     string
	LastCoreVersion     string
	ObservedConfigHash  string
	InstalledCoresJSON  string
	HasInstalledCores   bool
	CoreRunning         bool
	TrafficStatsMode    string
	HasTrafficStatsMode bool
	DetectedIPv4        string
	DetectedIPv6        string
	DetectedIPSource    string // "" | "host_interface" | "tunnel_peer"
	HasDetectedIPs      bool
}

// User represents a row in the users table (person/account).
type User struct {
	ID          int64
	Username    string
	DisplayName string
	TelegramID  string
	Status      string // "active" | "disabled"
	Note        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// UserSummary represents a User row enriched with aggregated subscription statistics.
type UserSummary struct {
	User
	SubscriptionsCount       int
	ActiveSubscriptionsCount int
	TotalTrafficUsedBytes    int64
	TotalTrafficLimitBytes   int64
}

// UserFilter restricts ListUsers and ListUsersPage results.
type UserFilter struct {
	Status string // optional: "active" | "disabled"
	Query  string // optional: case-insensitive substring match (username, display_name, telegram_id)
	Limit  int    // optional: > 0 limits returned rows
	Offset int    // optional: >= 0 skips leading rows
}

// AccessGroup represents a reusable group of chains and default quota settings.
type AccessGroup struct {
	ID                       int64
	Name                     string
	Description              string
	DefaultTrafficLimitBytes int64
	DefaultResetStrategy     string // "none" | "day" | "week" | "month"
	ChainIDs                 []int64
	SubscriptionCount        int
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// AccessGroupChain binds an AccessGroup to a Chain.
type AccessGroupChain struct {
	GroupID int64
	ChainID int64
}

const (
	// HWIDModeOff disables HWID limit enforcement (still records devices if X-HWID is provided).
	HWIDModeOff = "off"
	// HWIDModeWarn allows access above max_devices while emitting X-Waygate-Device-Warning.
	HWIDModeWarn = "warn"
	// HWIDModeEnforce rejects new unbound devices sending X-HWID with HTTP 403 once unique devices reach max_devices.
	// Requests that omit X-HWID (such as browser portal HTML views or clients without HWID support) are allowed.
	HWIDModeEnforce = "enforce"
)

// ValidHWIDMode reports whether mode is one of off, warn, or enforce.
func ValidHWIDMode(mode string) bool {
	switch mode {
	case HWIDModeOff, HWIDModeWarn, HWIDModeEnforce:
		return true
	default:
		return false
	}
}

// SubscriptionDevice represents a hashed HWID binding observed for a subscription.
// Raw HWIDs are never persisted or logged.
type SubscriptionDevice struct {
	ID             int64
	SubscriptionID int64
	HWIDHash       string
	HWIDPrefix     string
	DeviceLabel    string
	UserAgent      string
	FirstSeenAt    time.Time
	LastSeenAt     time.Time
}

// SubscriptionDeviceResult reports the outcome of recording a device HWID hash.
type SubscriptionDeviceResult struct {
	Allowed      bool
	Created      bool
	Exceeded     bool
	TotalDevices int
	MaxDevices   int
	HWIDMode     string
	Device       *SubscriptionDevice
}

// SearchNodeItem holds a minimal search projection for a node.
type SearchNodeItem struct {
	ID         int64
	Name       string
	PublicIPv4 string
	PublicHost string
	AgentAddr  string
	CoreType   string
	Enabled    bool
}

// SearchChainItem holds a minimal search projection for a chain.
type SearchChainItem struct {
	ID        int64
	Name      string
	Label     string
	EntryPort int
	HopCount  int
	Enabled   bool
}

// SearchGatewayItem holds a minimal search projection for an external gateway.
type SearchGatewayItem struct {
	ID              int64
	Name            string
	Protocol        string
	LastProbeEgress string
}

// SearchUserItem holds a minimal search projection for a user account.
type SearchUserItem struct {
	ID          int64
	Username    string
	DisplayName string
	Status      string
}

// SearchSubscriptionItem holds a secret-free search projection for a subscription.
type SearchSubscriptionItem struct {
	ID       int64
	UserID   int64
	Username string
	Name     string
	Status   string
}

// SearchResults groups bounded server-side search results across entity types.
type SearchResults struct {
	Nodes         []SearchNodeItem
	Chains        []SearchChainItem
	Gateways      []SearchGatewayItem
	Users         []SearchUserItem
	Subscriptions []SearchSubscriptionItem
}

// Subscription represents a row in the subscriptions table joined with its parent User
// and optional AccessGroup.
type Subscription struct {
	ID                   int64
	UserID               int64
	Username             string
	UserDisplayName      string
	UserStatus           string // "active" | "disabled"
	AccessGroupID        *int64
	AccessGroupName      string
	Name                 string
	XrayEmail            string
	VLESSUUID            string
	SubToken             string
	Status               string // "active" | "disabled" | "expired" | "limited"
	TrafficLimitBytes    int64
	TrafficUsedBytes     int64
	TrafficResetStrategy string // "none" | "day" | "week" | "month"
	MaxDevices           int
	HWIDMode             string // "off" | "warn" | "enforce"
	LastResetAt          *time.Time
	ExpireAt             *time.Time
	Note                 string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// SubscriptionFilter restricts ListSubscriptions and ListSubscriptionsPage results.
type SubscriptionFilter struct {
	UserID *int64
	Status string // optional: "active" | "disabled" | "expired" | "limited"
	Query  string // optional: case-insensitive substring match (name, username, display_name, xray_email)
	Limit  int    // optional: > 0 limits returned rows
	Offset int    // optional: >= 0 skips leading rows
}

// AppSetting represents a row in the app_settings table.
type AppSetting struct {
	Key       string
	ValueJSON string
	SecretEnc string
	UpdatedAt time.Time
}

// MetricSample represents a row in the metric_samples table.
type MetricSample struct {
	ID            int64
	NodeID        int64
	TS            int64
	CPUPct        float64
	MemUsedBytes  int64
	MemTotalBytes int64
	NetRxBps      int64
	NetTxBps      int64
	DiskUsedPct   float64
	Load1         float64
	XrayUp        bool
	ActiveUsers   int
}

// AggregatedMetricBucket holds downsampled metrics for a time bucket.
type AggregatedMetricBucket struct {
	NodeID           int64
	BucketTS         int64
	SampleCount      int
	AvgCPUPct        float64
	MaxCPUPct        float64
	AvgMemUsedBytes  int64
	MaxMemTotalBytes int64
	AvgNetRxBps      int64
	AvgNetTxBps      int64
	AvgDiskUsedPct   float64
	AvgLoad1         float64
	XrayUpRatio      float64
	MaxActiveUsers   int
}

const (
	// AlertSourceRule identifies alert events generated by an alert rule.
	AlertSourceRule = "rule"
	// AlertSourceWebhook identifies point-in-time alert events received via security webhook.
	AlertSourceWebhook = "webhook"

	// AlertMuteModeDuration identifies time-bounded alert mutes.
	AlertMuteModeDuration = "duration"
	// AlertMuteModeUntilResolved identifies alert mutes cleared automatically upon recovery.
	AlertMuteModeUntilResolved = "until_resolved"
)

// AlertRule represents a row in the alert_rules table.
type AlertRule struct {
	ID          int64
	Name        string
	Metric      string
	Operator    string // ">" | ">=" | "<" | "<=" | "=="
	Threshold   float64
	DurationSec int
	Severity    string // "info" | "warning" | "critical"
	Enabled     bool
	IsBuiltin   bool
	BuiltinKey  string
	MutedUntil  *time.Time
}

// AlertEvent represents a row in the alert_events table.
type AlertEvent struct {
	ID         int64
	RuleID     int64 // 0 maps to SQL NULL when Source == AlertSourceWebhook
	NodeID     *int64
	Source     string // "rule" | "webhook"
	RuleName   string
	Severity   string // "" | "info" | "warning" | "critical"
	State      string // "firing" | "resolved"
	Value      float64
	Message    string
	MetaJSON   string
	FiredAt    time.Time
	ResolvedAt *time.Time
}

// AlertMute represents a row in the alert_mutes table.
type AlertMute struct {
	ID         int64
	RuleID     *int64
	NodeID     *int64
	Mode       string // "duration" | "until_resolved"
	MutedUntil *time.Time
	Reason     string
	CreatedBy  string
	CreatedAt  time.Time
}

// IsActive reports whether the mute is active at now.
func (m AlertMute) IsActive(now time.Time) bool {
	if m.Mode == AlertMuteModeUntilResolved {
		return true
	}
	if m.Mode == AlertMuteModeDuration && m.MutedUntil != nil {
		return now.Before(*m.MutedUntil)
	}
	return false
}

// IPCheck represents a row in the ip_checks table.
type IPCheck struct {
	ID        int64
	NodeID    int64
	IP        string
	Family    string // "ipv4" | "ipv6"
	Port      int
	OK        bool
	RTTMs     int64
	Detail    string
	CheckedAt time.Time
}

// Provider represents a row in the providers table.
// ConfigEnc is stored as an opaque encrypted string ("v2:<kid>:<base64>" or legacy "v1:<base64>").
type Provider struct {
	ID             int64
	Name           string
	Kind           string // built-in DNS provider kind (e.g. "cloudflare")
	Category       string // "dns"
	ConfigEnc      string
	LastTestOK     *bool
	LastTestAt     *time.Time
	LastTestDetail string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AuditLog represents a row in the audit_log table.
type AuditLog struct {
	ID         int64
	Actor      string
	Action     string
	TargetKind string
	TargetID   string
	MetaJSON   string
	CreatedAt  time.Time
}

// AuditLogFilter restricts ListAuditLogs results.
type AuditLogFilter struct {
	Actor      string
	Action     string
	TargetKind string
	TargetID   string
	Limit      int
	Offset     int
}

// ExternalGateway represents a row in the external_gateways table.
// ConfigEnc is stored as an opaque encrypted string ("v2:<kid>:<base64>" or legacy "v1:<base64>").
type ExternalGateway struct {
	ID                int64
	Name              string
	Protocol          string // "vless" | "vmess" | "trojan" | "shadowsocks" | "socks" | "http" | "wireguard"
	ConfigEnc         string
	SummaryJSON       string
	LastProbeOK       *bool
	LastProbeRTTMs    int64
	LastProbeEgressIP string
	LastProbeAt       *time.Time
	LastProbeError    string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// Chain represents a row in the chains table with its ordered hops.
type Chain struct {
	ID               int64
	Name             string
	Label            string
	EntryPort        int
	ClientInboundTag string // "" = terminating node primary/default inbound; else named inbound tag
	EgressMode       string // "direct" | "gateway" | "blackhole"
	GatewayID        *int64
	Enabled          bool
	LastProbeOK      *bool
	LastProbeStatus  string // "" | "ok" | "degraded" | "failed"
	LastProbeRTTMs   int64
	LastProbeError   string
	LastProbeAt      *time.Time
	Hops             []ChainHop
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

const (
	// ChainHopKindNode identifies a managed cluster node hop.
	ChainHopKindNode = "node"
	// ChainHopKindGateway identifies an external gateway hop.
	ChainHopKindGateway = "gateway"
	// MaxChainHops is the maximum number of ordered hops allowed in a chain (hop_order 0..15).
	MaxChainHops = 16
)

// ChainHop represents a single polymorphic hop in a Chain (hop_order 0..15).
type ChainHop struct {
	ID                        int64
	ChainID                   int64
	HopOrder                  int
	Kind                      string // "node" | "gateway"
	NodeID                    *int64
	GatewayID                 *int64
	TransitFamily             string // "ipv4" | "ipv6" | "wg0" | "auto"
	TransitInboundTag         string // "" = target node primary/default transit inbound; else named transit inbound tag
	FallbackTransitInboundTag string // optional backup named transit inbound tag on the same target node
	TransitUUID               string
	PoolGroup                 string // optional contiguous hop pool identifier
	PoolStrategy              string // "" | "failover" | "urltest"
	TransitProtocol           string // "" | "vless" | "anytls" | "hysteria2"
}

// RoutingProfile represents a row in the routing_profiles table.
type RoutingProfile struct {
	ID          int64
	Name        string
	CoreType    string // "xray" | "haproxy" | "singbox"
	Description string
	RulesJSON   string
	Enabled     bool
	BoundNodes  int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NodeRoutingProfile represents a row in the node_routing_profiles table.
type NodeRoutingProfile struct {
	NodeID    int64
	ProfileID int64
	Priority  int
}

// IsNode reports whether the hop targets a managed node.
func (h ChainHop) IsNode() bool {
	return h.Kind == ChainHopKindNode || (h.Kind == "" && h.NodeID != nil && h.GatewayID == nil)
}

// IsGateway reports whether the hop targets an external gateway.
func (h ChainHop) IsGateway() bool {
	return h.Kind == ChainHopKindGateway
}

// NodeIDValue returns the dereferenced NodeID or 0 if nil.
func (h ChainHop) NodeIDValue() int64 {
	if h.NodeID == nil {
		return 0
	}
	return *h.NodeID
}

// GatewayIDValue returns the dereferenced GatewayID or 0 if nil.
func (h ChainHop) GatewayIDValue() int64 {
	if h.GatewayID == nil {
		return 0
	}
	return *h.GatewayID
}

// SubscriptionChain binds a Subscription to a Chain with a per-chain client UUID.
type SubscriptionChain struct {
	SubscriptionID int64
	ChainID        int64
	ClientUUID     string
	CreatedAt      time.Time
}

// NodeJoinToken represents a row in the node_join_tokens table.
// Only the SHA-256 hex digest of the join token is persisted.
type NodeJoinToken struct {
	ID                  int64
	TokenHash           string
	NodeName            string
	HostLabelBase       string
	PublicDomain        string
	PublicIPv4          string
	PublicIPv6          string
	Enabled             *bool // nil defaults to true on create
	DNSProviderID       *int64
	DNSProviderMetaJSON string
	CreatedBy           string
	ExpiresAt           time.Time
	UsedAt              *time.Time
	UsedNodeID          *int64
	RevokedAt           *time.Time
	CreatedAt           time.Time
}

// EffectiveEnabled returns the initial enabled state for the enrolled node (default true).
func (t NodeJoinToken) EffectiveEnabled() bool {
	if t.Enabled == nil {
		return true
	}
	return *t.Enabled
}

// Status derives the lifecycle state ("active", "used", "revoked", or "expired") at now.
func (t NodeJoinToken) Status(now time.Time) string {
	if t.UsedAt != nil {
		return "used"
	}
	if t.RevokedAt != nil {
		return "revoked"
	}
	if !now.Before(t.ExpiresAt) {
		return "expired"
	}
	return "active"
}
