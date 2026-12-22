package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

// Update models an incoming Telegram Bot API update.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// PhotoSize models one size variant of a Telegram photo attachment.
type PhotoSize struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FileSize     int    `json:"file_size,omitempty"`
}

// InlineKeyboardButton models a single button inside an inline keyboard row.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

// InlineKeyboardMarkup models an inline keyboard attached to a Telegram message.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// CallbackQuery models an incoming callback_query from an inline keyboard button press.
type CallbackQuery struct {
	ID              string   `json:"id"`
	From            *User    `json:"from,omitempty"`
	Message         *Message `json:"message,omitempty"`
	InlineMessageID string   `json:"inline_message_id,omitempty"`
	ChatInstance    string   `json:"chat_instance,omitempty"`
	Data            string   `json:"data,omitempty"`
}

// Message models a Telegram message with full 64-bit IDs and Unix timestamps.
type Message struct {
	MessageID   int64                 `json:"message_id"`
	Date        int64                 `json:"date"`
	Chat        Chat                  `json:"chat"`
	From        *User                 `json:"from,omitempty"`
	Text        string                `json:"text,omitempty"`
	Caption     string                `json:"caption,omitempty"`
	Photo       []PhotoSize           `json:"photo,omitempty"`
	ReplyMarkup *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

// Chat models a Telegram chat with 64-bit chat ID (including negative supergroup IDs).
type Chat struct {
	ID       int64  `json:"id"`
	Type     string `json:"type,omitempty"`
	Username string `json:"username,omitempty"`
	Title    string `json:"title,omitempty"`
}

// User models a Telegram sender account.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	Username  string `json:"username,omitempty"`
}

// ClusterStatus summarizes cluster-wide health for the read-only /status command.
type ClusterStatus struct {
	TotalNodes      int   `json:"total_nodes"`
	OnlineNodes     int   `json:"online_nodes"`
	XrayUpNodes     int   `json:"xray_up_nodes"`
	ActiveUsers     int   `json:"active_users"`
	ActiveAlerts    int   `json:"active_alerts"`
	TotalMirrors    int   `json:"total_mirrors,omitempty"`
	ActiveMirrors   int   `json:"active_mirrors,omitempty"`
	DownMirrors     int   `json:"down_mirrors,omitempty"`
	ExpiringMirrors int   `json:"expiring_mirrors,omitempty"`
	CheckedAt       int64 `json:"checked_at"`
}

// NodeSummary summarizes a single node for the read-only /nodes command.
type NodeSummary struct {
	NodeID          int64   `json:"node_id"`
	Name            string  `json:"name"`
	Role            string  `json:"role"`
	Reachable       bool    `json:"reachable"`
	XrayUp          bool    `json:"xray_up"`
	TransitOK       bool    `json:"transit_ok"`
	TransitDegraded bool    `json:"transit_degraded,omitempty"`
	IPHealthy       bool    `json:"ip_healthy"`
	CPUPct          float64 `json:"cpu_pct"`
	MemUsedPct      float64 `json:"mem_used_pct"`
	DiskUsedPct     float64 `json:"disk_used_pct"`
	ActiveUsers     int     `json:"active_users"`
	LastSeenUnix    int64   `json:"last_seen_unix"`
}

// StatusProvider supplies read-only operational views to Telegram commands.
type StatusProvider interface {
	ClusterStatus(ctx context.Context) (ClusterStatus, error)
	NodesSummary(ctx context.Context) ([]NodeSummary, error)
	ActiveAlerts(ctx context.Context) ([]metrics.AlertEvent, error)
}

// TelegramActor identifies the authenticated Telegram chat and user triggering an action.
type TelegramActor struct {
	ChatID   int64
	UserID   int64
	Username string
}

// ClusterOverview summarizes cluster nodes, users, subscriptions, chains, and alerts.
type ClusterOverview struct {
	TotalNodes          int   `json:"total_nodes"`
	OnlineNodes         int   `json:"online_nodes"`
	XrayUpNodes         int   `json:"xray_up_nodes"`
	TotalUsers          int   `json:"total_users"`
	ActiveUsers         int   `json:"active_users"`
	TotalSubscriptions  int   `json:"total_subscriptions"`
	ActiveSubscriptions int   `json:"active_subscriptions"`
	TotalChains         int   `json:"total_chains"`
	EnabledChains       int   `json:"enabled_chains"`
	ActiveAlerts        int   `json:"active_alerts"`
	CheckedAt           int64 `json:"checked_at"`
}

// NodeIPCheck captures the latest probe status for a node IP address.
type NodeIPCheck struct {
	IP     string `json:"ip"`
	Family string `json:"family"`
	OK     bool   `json:"ok"`
	RTTMs  int64  `json:"rtt_ms"`
	Detail string `json:"detail,omitempty"`
}

// NodeDetail provides detailed telemetry and network status for a single node.
type NodeDetail struct {
	Summary         NodeSummary   `json:"summary"`
	Enabled         bool          `json:"enabled"`
	PublicIPv4      string        `json:"public_ipv4,omitempty"`
	PublicIPv6      string        `json:"public_ipv6,omitempty"`
	PublicDomain    string        `json:"public_domain,omitempty"`
	WGIP            string        `json:"wg_ip,omitempty"`
	LastXrayVersion string        `json:"last_xray_version,omitempty"`
	LastError       string        `json:"last_error,omitempty"`
	TransitDetail   string        `json:"transit_detail,omitempty"`
	NetRxBps        uint64        `json:"net_rx_bps"`
	NetTxBps        uint64        `json:"net_tx_bps"`
	Load1           float64       `json:"load1"`
	IPChecks        []NodeIPCheck `json:"ip_checks,omitempty"`
}

// UserSummary summarizes a user account and its aggregated subscription traffic.
type UserSummary struct {
	ID                       int64  `json:"id"`
	Username                 string `json:"username"`
	DisplayName              string `json:"display_name,omitempty"`
	Status                   string `json:"status"`
	SubscriptionsCount       int    `json:"subscriptions_count"`
	ActiveSubscriptionsCount int    `json:"active_subscriptions_count"`
	TotalTrafficUsedBytes    int64  `json:"total_traffic_used_bytes"`
	TotalTrafficLimitBytes   int64  `json:"total_traffic_limit_bytes"`
}

// SubscriptionSummary summarizes a subscription profile.
type SubscriptionSummary struct {
	ID                int64      `json:"id"`
	UserID            int64      `json:"user_id"`
	Username          string     `json:"username"`
	Name              string     `json:"name"`
	Status            string     `json:"status"`
	TrafficLimitBytes int64      `json:"traffic_limit_bytes"`
	TrafficUsedBytes  int64      `json:"traffic_used_bytes"`
	ExpireAt          *time.Time `json:"expire_at,omitempty"`
}

// UserDetail contains a user summary and its subscription profiles.
type UserDetail struct {
	User          UserSummary           `json:"user"`
	Subscriptions []SubscriptionSummary `json:"subscriptions"`
}

// SubscriptionDetail contains full subscription status, link, and bound chains.
type SubscriptionDetail struct {
	Summary              SubscriptionSummary `json:"summary"`
	SubURL               string              `json:"sub_url,omitempty"`
	SubBaseURLConfigured bool                `json:"sub_base_url_configured"`
	TrafficResetStrategy string              `json:"traffic_reset_strategy,omitempty"`
	LastResetAt          *time.Time          `json:"last_reset_at,omitempty"`
	Chains               []string            `json:"chains,omitempty"`
}

// ChainSummary summarizes a proxy chain configuration.
type ChainSummary struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Label      string `json:"label,omitempty"`
	EntryPort  int    `json:"entry_port"`
	EgressMode string `json:"egress_mode"`
	Enabled    bool   `json:"enabled"`
	HopCount   int    `json:"hop_count"`
}

// ChainHopDetail describes a single ordered hop inside a chain.
type ChainHopDetail struct {
	HopOrder      int    `json:"hop_order"`
	Kind          string `json:"kind"` // "node" | "gateway"
	NodeID        *int64 `json:"node_id,omitempty"`
	NodeName      string `json:"node_name,omitempty"`
	GatewayID     *int64 `json:"gateway_id,omitempty"`
	GatewayName   string `json:"gateway_name,omitempty"`
	TransitFamily string `json:"transit_family"`
}

// ChainDetail provides full chain topology and gateway probe state.
type ChainDetail struct {
	Summary         ChainSummary     `json:"summary"`
	GatewayName     string           `json:"gateway_name,omitempty"`
	GatewayProtocol string           `json:"gateway_protocol,omitempty"`
	GatewayProbeOK  *bool            `json:"gateway_probe_ok,omitempty"`
	Hops            []ChainHopDetail `json:"hops"`
}

// TrafficBarItem represents one labeled bar in a traffic quota/usage PNG chart.
type TrafficBarItem struct {
	Label      string `json:"label"`
	UsedBytes  int64  `json:"used_bytes"`
	LimitBytes int64  `json:"limit_bytes"`
}

// TrafficSummary aggregates traffic usage bars for PNG chart rendering.
type TrafficSummary struct {
	Title           string           `json:"title"`
	Items           []TrafficBarItem `json:"items"`
	TotalUsedBytes  int64            `json:"total_used_bytes"`
	TotalLimitBytes int64            `json:"total_limit_bytes"`
}

// ControlProvider supplies interactive read and audited control-plane mutations for Telegram callbacks.
type ControlProvider interface {
	ClusterOverview(ctx context.Context) (ClusterOverview, error)
	ListNodes(ctx context.Context) ([]NodeSummary, error)
	NodeDetail(ctx context.Context, nodeID int64) (NodeDetail, error)
	NodeTimeseries(ctx context.Context, nodeID int64, rng metrics.TimeseriesRange) ([]metrics.AggregatedPoint, error)
	ListUsers(ctx context.Context, offset, limit int) ([]UserSummary, int, error)
	UserDetail(ctx context.Context, userID int64) (UserDetail, error)
	SubscriptionDetail(ctx context.Context, subID int64) (SubscriptionDetail, error)
	ToggleSubscription(ctx context.Context, actor TelegramActor, subID int64) (SubscriptionDetail, error)
	ResetSubscriptionTraffic(ctx context.Context, actor TelegramActor, subID int64) (SubscriptionDetail, error)
	RotateSubscriptionToken(ctx context.Context, actor TelegramActor, subID int64) (SubscriptionDetail, error)
	TrafficSummary(ctx context.Context) (TrafficSummary, error)
	ListChains(ctx context.Context) ([]ChainSummary, error)
	ChainDetail(ctx context.Context, chainID int64) (ChainDetail, error)
	ToggleChain(ctx context.Context, actor TelegramActor, chainID int64) (ChainDetail, error)
	ListAlertRules(ctx context.Context) ([]metrics.AlertRule, error)
	MuteAlertRule(ctx context.Context, actor TelegramActor, ruleID int64, dur time.Duration) error
}

// TelegramConfig configures a TelegramBot client and long-polling handler.
type TelegramConfig struct {
	// Token is the Telegram Bot API secret token (never logged or included in errors).
	Token string
	// BaseURL overrides the Telegram Bot API endpoint (default https://api.telegram.org).
	// Unless AllowLoopbackHTTP is true for local tests, BaseURL must use https://
	// and target a public IP or public FQDN.
	BaseURL string
	// AllowLoopbackHTTP permits loopback http/https BaseURL endpoints strictly for
	// local tests (default false, fail-closed).
	AllowLoopbackHTTP bool
	// BotUsername optionally constrains @botname command matching in group chats.
	BotUsername string
	// AllowedChatIDs is the fail-closed allowlist of chat IDs permitted to receive alerts
	// and execute read-only commands.
	AllowedChatIDs []int64
	// AllowedUserIDs optionally restricts incoming commands and inline callbacks to specific
	// Telegram sender user IDs (From.ID). When non-empty, messages or callbacks from missing
	// or unlisted users are silently ignored even inside an allowed group chat.
	AllowedUserIDs []int64
	// AllowMutations enables state-changing inline callbacks (toggle subscription/chain,
	// reset traffic, rotate token, mute/unmute alerts). Defaults to false (read-only).
	AllowMutations bool
	// HTTPTimeout bounds standard Bot API requests such as sendMessage (default 10s).
	HTTPTimeout time.Duration
	// PollTimeout sets the Telegram long-polling server wait duration (default 25s).
	PollTimeout time.Duration
	// ErrorBackoff sets the delay before retrying getUpdates after an error (default 2s).
	ErrorBackoff time.Duration
	// OnError receives sanitized background errors during Run.
	OnError func(error)
	// Control optionally provides interactive inline-keyboard views and audited mutations.
	Control ControlProvider

	// lookupNetIP overrides DNS resolution in unit tests.
	lookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// String redacts Token so formatting TelegramConfig never leaks secrets.
func (c TelegramConfig) String() string {
	return fmt.Sprintf(
		"TelegramConfig{BaseURL:%q, BotUsername:%q, AllowedChatCount:%d, AllowedUserCount:%d, AllowMutations:%t, Token:[REDACTED]}",
		c.BaseURL, c.BotUsername, len(c.AllowedChatIDs), len(c.AllowedUserIDs), c.AllowMutations,
	)
}

// GoString redacts Token for %#v formatting.
func (c TelegramConfig) GoString() string {
	return c.String()
}

// LogValue redacts Token when logged via log/slog.
func (c TelegramConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("base_url", c.BaseURL),
		slog.String("bot_username", c.BotUsername),
		slog.Int("allowed_chats", len(c.AllowedChatIDs)),
		slog.Int("allowed_users", len(c.AllowedUserIDs)),
		slog.Bool("allow_mutations", c.AllowMutations),
		slog.String("token", "[REDACTED]"),
	)
}
