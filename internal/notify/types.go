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

// TelegramActor identifies the authenticated Telegram chat and user triggering an alert mute.
type TelegramActor struct {
	ChatID   int64
	UserID   int64
	Username string
}

// AlertMuter handles audited alert-rule mute and unmute callbacks triggered from Telegram alerts.
type AlertMuter interface {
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
	// AllowedUserIDs restricts incoming commands and alert-mute callbacks to specific
	// Telegram sender user IDs (From.ID). In group chats (chat_id < 0), alert-mute
	// callbacks fail closed unless AllowedUserIDs explicitly authorizes the sender.
	AllowedUserIDs []int64
	// HTTPTimeout bounds standard Bot API requests such as sendMessage (default 10s).
	HTTPTimeout time.Duration
	// PollTimeout sets the Telegram long-polling server wait duration (default 25s).
	PollTimeout time.Duration
	// ErrorBackoff sets the delay before retrying getUpdates after an error (default 2s).
	ErrorBackoff time.Duration
	// OnError receives sanitized background errors during Run.
	OnError func(error)
	// AlertMuter optionally handles From.ID-verified alert mute/unmute inline callbacks.
	AlertMuter AlertMuter

	// lookupNetIP overrides DNS resolution in unit tests.
	lookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// String redacts Token so formatting TelegramConfig never leaks secrets.
func (c TelegramConfig) String() string {
	return fmt.Sprintf(
		"TelegramConfig{BaseURL:%q, BotUsername:%q, AllowedChatCount:%d, AllowedUserCount:%d, Token:[REDACTED]}",
		c.BaseURL, c.BotUsername, len(c.AllowedChatIDs), len(c.AllowedUserIDs),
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
		slog.String("token", "[REDACTED]"),
	)
}
