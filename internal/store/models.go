package store

import "time"

// Admin represents a row in the admins table.
// TOTPSecretEnc and RecoveryHashesJSON are stored as opaque encrypted strings ("v1:<base64>").
type Admin struct {
	ID                 int64
	Username           string
	PasswordHash       string
	TOTPSecretEnc      string
	TOTPEnabled        bool
	TOTPLastStep       int64
	RecoveryHashesJSON string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Session represents a row in the sessions table.
type Session struct {
	ID         int64
	AdminID    int64
	TokenHash  string
	CSRFToken  string
	UserAgent  string
	ExpiresAt  time.Time
	LastSeenAt time.Time
	CreatedAt  time.Time
}

// Node represents a row in the nodes table.
// RealityPrivateKeyEnc is stored as an opaque encrypted string ("v1:<base64>").
type Node struct {
	ID                   int64
	Name                 string
	Role                 string // "node" | "exit" | "relay"
	AgentAddr            string
	PublicIPv4           string
	PublicIPv6           string
	PublicDomain         string
	PublishIPv6          bool
	WGIP                 string
	RealityMode          string // "self_steal" | "external"
	RealitySNI           string
	RealityDest          string
	CoverTLSPort         int
	ExitSNIMux           bool
	DirectPort           int
	TransitPort          int
	RelaySlotPortsJSON   string
	ClientTransport      string // "xhttp" | "vision"
	TargetExitNodeID     *int64
	RealityPrivateKeyEnc string
	RealityPublicKey     string
	RealityShortID       string
	HostLabelBase        string
	Enabled              bool
	LastSeenAt           *time.Time
	LastXrayVersion      string
	LastConfigHash       string
	LastError            string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// NodeFilter restricts ListNodes results.
type NodeFilter struct {
	Role        string // optional: "node" | "exit" | "relay"
	EnabledOnly bool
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

// UserFilter restricts ListUsers results.
type UserFilter struct {
	Status string // optional: "active" | "disabled"
}

// Subscription represents a row in the subscriptions table joined with its parent User.
type Subscription struct {
	ID                   int64
	UserID               int64
	Username             string
	UserDisplayName      string
	UserStatus           string // "active" | "disabled"
	Name                 string
	XrayEmail            string
	VLESSUUID            string
	SubToken             string
	Status               string // "active" | "disabled" | "expired" | "limited"
	TrafficLimitBytes    int64
	TrafficUsedBytes     int64
	TrafficResetStrategy string // "none" | "day" | "week" | "month"
	LastResetAt          *time.Time
	ExpireAt             *time.Time
	AssignedSlot         int
	AllowDirect          bool
	Note                 string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// SubscriptionFilter restricts ListSubscriptions results.
type SubscriptionFilter struct {
	UserID       *int64
	Status       string // optional: "active" | "disabled" | "expired" | "limited"
	AssignedSlot *int   // optional
}

// AppSetting represents a row in the app_settings table.
type AppSetting struct {
	Key       string
	ValueJSON string
	SecretEnc string
	UpdatedAt time.Time
}

// EgressSlot represents a row in the egress_slots table.
type EgressSlot struct {
	Slot             int
	Mode             string // "direct" | "upstream" | "blackhole"
	ActiveUpstreamID *int64
	TransitUUID      string
	Label            string
	UpdatedAt        time.Time
}

// Upstream represents a row in the upstreams table.
// ConfigEnc is stored as an opaque encrypted string ("v1:<base64>").
type Upstream struct {
	ID                int64
	Slot              int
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
}

// UpstreamHistory represents a row in the upstream_history table.
type UpstreamHistory struct {
	ID         int64
	Slot       int
	UpstreamID *int64
	Mode       string // "direct" | "upstream" | "blackhole"
	AppliedBy  string
	AppliedAt  time.Time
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
	MutedUntil  *time.Time
}

// AlertEvent represents a row in the alert_events table.
type AlertEvent struct {
	ID         int64
	RuleID     int64
	NodeID     *int64
	State      string // "firing" | "resolved"
	Value      float64
	Message    string
	FiredAt    time.Time
	ResolvedAt *time.Time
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
// ConfigEnc is stored as an opaque encrypted string ("v1:<base64>").
type Provider struct {
	ID        int64
	Name      string
	Kind      string // built-in or external plugin kind
	Category  string // "vm" | "dns"
	ConfigEnc string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IPRotation represents a row in the ip_rotations table.
type IPRotation struct {
	ID           int64
	NodeID       int64
	ProviderID   *int64
	State        string // "planned" | "gated" | "cutting_over" | "verifying" | "completed" | "rolling_back" | "rolled_back" | "failed"
	OldIPv4      string
	NewIPv4      string
	OldIPv6      string
	NewIPv6      string
	PlanJSON     string
	RollbackJSON string
	Error        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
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
// ConfigEnc is stored as an opaque encrypted string ("v1:<base64>").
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
	ID         int64
	Name       string
	Label      string
	EntryPort  int
	EgressMode string // "direct" | "gateway" | "blackhole"
	GatewayID  *int64
	Enabled    bool
	LegacySlot *int
	Hops       []ChainHop
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ChainHop represents a single hop in a Chain (hop_order 0..3).
type ChainHop struct {
	ID            int64
	ChainID       int64
	HopOrder      int
	NodeID        int64
	TransitFamily string // "ipv4" | "ipv6" | "wg0"
	TransitUUID   string
}

// SubscriptionChain binds a Subscription to a Chain with a per-chain client UUID.
type SubscriptionChain struct {
	SubscriptionID int64
	ChainID        int64
	ClientUUID     string
	CreatedAt      time.Time
}
