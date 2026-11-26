package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

// Telegram client defaults and safety limits.
const (
	DefaultBaseURL      = "https://api.telegram.org"
	DefaultHTTPTimeout  = 10 * time.Second
	DefaultPollTimeout  = 25 * time.Second
	DefaultErrorBackoff = 2 * time.Second
	MaxPollTimeout      = 60 * time.Second

	maxSendResponseBytes = 1 << 20 // 1 MiB
	maxPollResponseBytes = 4 << 20 // 4 MiB
)

// ErrNoAllowedChats is returned fail-closed when SendAlert is invoked with an empty allowlist.
var ErrNoAllowedChats = errors.New("telegram: no allowed chat IDs configured")

var _ metrics.Notifier = (*TelegramBot)(nil)

// TelegramBot is a pure-Go Telegram Bot API alert notifier and read-only command handler.
type TelegramBot struct {
	token           string
	baseURL         string
	botUsername     string
	allowedChats    map[int64]struct{}
	allowedChatList []int64
	status          StatusProvider
	pollTimeoutSec  int
	errorBackoff    time.Duration
	onError         func(error)

	apiClient  *http.Client
	pollClient *http.Client
}

// NewTelegramBot validates cfg and builds a hardened TelegramBot instance.
// status is optional if the bot is used strictly for outbound SendAlert calls.
func NewTelegramBot(cfg TelegramConfig, status StatusProvider) (*TelegramBot, error) {
	if err := validateBotToken(cfg.Token); err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	baseURL, isLoopbackBase, err := validateBaseURL(cfg.BaseURL, cfg.AllowLoopbackHTTP)
	if err != nil {
		return nil, err
	}

	if cfg.HTTPTimeout == 0 {
		cfg.HTTPTimeout = DefaultHTTPTimeout
	}
	if cfg.HTTPTimeout < 0 {
		return nil, errors.New("telegram HTTP timeout must be positive")
	}

	if cfg.PollTimeout == 0 {
		cfg.PollTimeout = DefaultPollTimeout
	}
	if cfg.PollTimeout < time.Second || cfg.PollTimeout > MaxPollTimeout {
		return nil, fmt.Errorf("telegram poll timeout %s must be between 1s and %s", cfg.PollTimeout, MaxPollTimeout)
	}
	pollSec := int(cfg.PollTimeout / time.Second)

	if cfg.ErrorBackoff == 0 {
		cfg.ErrorBackoff = DefaultErrorBackoff
	}
	if cfg.ErrorBackoff < 0 {
		return nil, errors.New("telegram error backoff must be positive")
	}

	allowedSet := make(map[int64]struct{}, len(cfg.AllowedChatIDs))
	allowedList := make([]int64, 0, len(cfg.AllowedChatIDs))
	for _, id := range cfg.AllowedChatIDs {
		if _, exists := allowedSet[id]; !exists {
			allowedSet[id] = struct{}{}
			allowedList = append(allowedList, id)
		}
	}
	sort.Slice(allowedList, func(i, j int) bool { return allowedList[i] < allowedList[j] })

	apiTransport := newHardenedTransport(cfg.HTTPTimeout, isLoopbackBase, cfg.lookupNetIP)
	pollHTTPTimeout := time.Duration(pollSec)*time.Second + cfg.HTTPTimeout
	pollTransport := newHardenedTransport(pollHTTPTimeout, isLoopbackBase, cfg.lookupNetIP)

	rejectRedirects := func(_ *http.Request, _ []*http.Request) error {
		return errors.New("redirects are disabled for telegram API requests")
	}

	return &TelegramBot{
		token:           cfg.Token,
		baseURL:         baseURL,
		botUsername:     strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cfg.BotUsername), "@")),
		allowedChats:    allowedSet,
		allowedChatList: allowedList,
		status:          status,
		pollTimeoutSec:  pollSec,
		errorBackoff:    cfg.ErrorBackoff,
		onError:         cfg.OnError,
		apiClient: &http.Client{
			Transport:     apiTransport,
			Timeout:       cfg.HTTPTimeout,
			CheckRedirect: rejectRedirects,
		},
		pollClient: &http.Client{
			Transport:     pollTransport,
			Timeout:       pollHTTPTimeout,
			CheckRedirect: rejectRedirects,
		},
	}, nil
}

// String redacts the bot token so formatting TelegramBot never leaks secrets.
func (b *TelegramBot) String() string {
	if b == nil {
		return "TelegramBot<nil>"
	}
	return fmt.Sprintf("TelegramBot{BaseURL:%q, BotUsername:%q, AllowedChatCount:%d, Token:%s}",
		b.baseURL, b.botUsername, len(b.allowedChatList), redactedToken)
}

// GoString redacts the bot token for %#v formatting.
func (b *TelegramBot) GoString() string {
	return b.String()
}

// LogValue redacts the bot token when logged with log/slog.
func (b *TelegramBot) LogValue() slog.Value {
	if b == nil {
		return slog.StringValue("TelegramBot<nil>")
	}
	return slog.GroupValue(
		slog.String("base_url", b.baseURL),
		slog.String("bot_username", b.botUsername),
		slog.Int("allowed_chats", len(b.allowedChatList)),
		slog.String("token", redactedToken),
	)
}

// IsAllowedChat reports whether chatID is present in the fail-closed allowlist.
func (b *TelegramBot) IsAllowedChat(chatID int64) bool {
	_, ok := b.allowedChats[chatID]
	return ok
}

const testNotificationHTML = "<b>Waygate</b>\nTest notification: Telegram alerts are configured and reachable."

// SendAlert formats event as escaped HTML and delivers it to every allowed chat.
func (b *TelegramBot) SendAlert(ctx context.Context, event metrics.AlertEvent) error {
	if len(b.allowedChatList) == 0 {
		return ErrNoAllowedChats
	}
	text := FormatAlert(event)
	var errs []error
	for _, chatID := range b.allowedChatList {
		if err := ctx.Err(); err != nil {
			errs = append(errs, sanitizeError("sendMessage", err, b.token))
			break
		}
		if err := b.SendMessage(ctx, chatID, text); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SendTestNotification delivers a sanitized HTML test notification to every allowed chat
// and returns the count of successful deliveries along with any joined errors.
func (b *TelegramBot) SendTestNotification(ctx context.Context) (int, error) {
	if b == nil || len(b.allowedChatList) == 0 {
		return 0, ErrNoAllowedChats
	}
	if ctx == nil {
		return 0, errors.New("telegram sendMessage: context is required")
	}
	var (
		sent int
		errs []error
	)
	for _, chatID := range b.allowedChatList {
		if err := ctx.Err(); err != nil {
			errs = append(errs, sanitizeError("sendMessage", err, b.token))
			break
		}
		if err := b.SendMessage(ctx, chatID, testNotificationHTML); err != nil {
			errs = append(errs, err)
			continue
		}
		sent++
	}
	return sent, errors.Join(errs...)
}

// SendMessage sends an HTML-formatted message to chatID if and only if chatID is allowed.
func (b *TelegramBot) SendMessage(ctx context.Context, chatID int64, htmlText string) error {
	if !b.IsAllowedChat(chatID) {
		return fmt.Errorf("telegram sendMessage: chat %d is not in allowed chat list", chatID)
	}
	payload := sendMessageRequest{
		ChatID:                chatID,
		Text:                  htmlText,
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
	}
	var resp apiResponse[Message]
	if err := b.callJSON(ctx, b.apiClient, "sendMessage", payload, maxSendResponseBytes, &resp); err != nil {
		return err
	}
	if !resp.OK {
		desc := sanitizeString(resp.Description, b.token)
		if desc == "" {
			desc = "api returned ok=false"
		}
		return fmt.Errorf("telegram sendMessage: status %d: %s", resp.ErrorCode, desc)
	}
	return nil
}

// GetUpdates performs a single getUpdates long-poll request with the given update offset.
func (b *TelegramBot) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	payload := getUpdatesRequest{
		Offset:         offset,
		Timeout:        b.pollTimeoutSec,
		AllowedUpdates: []string{"message"},
	}
	var resp apiResponse[[]Update]
	if err := b.callJSON(ctx, b.pollClient, "getUpdates", payload, maxPollResponseBytes, &resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		desc := sanitizeString(resp.Description, b.token)
		if desc == "" {
			desc = "api returned ok=false"
		}
		return nil, fmt.Errorf("telegram getUpdates: status %d: %s", resp.ErrorCode, desc)
	}
	return resp.Result, nil
}

// HandleUpdate processes a single incoming Telegram update using fail-closed authorization
// and read-only command handling. Unauthorized chats are silently ignored.
func (b *TelegramBot) HandleUpdate(ctx context.Context, update Update) error {
	if update.Message == nil {
		return nil
	}
	msg := update.Message
	// Fail-closed authorization: silently ignore any chat not explicitly allowlisted.
	if !b.IsAllowedChat(msg.Chat.ID) {
		return nil
	}
	// Ignore messages sent by bots to prevent reply loops.
	if msg.From != nil && msg.From.IsBot {
		return nil
	}

	cmd, targeted, isCmd := parseCommand(msg.Text, b.botUsername)
	if !isCmd || !targeted {
		return nil
	}

	reply, loadErr := b.dispatchCommand(ctx, cmd)
	sendErr := b.SendMessage(ctx, msg.Chat.ID, reply)
	return errors.Join(loadErr, sendErr)
}

func (b *TelegramBot) dispatchCommand(ctx context.Context, cmd string) (string, error) {
	switch cmd {
	case "/start":
		return formatStart(), nil
	case "/help":
		return formatHelp(), nil
	case "/status":
		return b.handleStatusCommand(ctx)
	case "/nodes":
		return b.handleNodesCommand(ctx)
	case "/alerts":
		return b.handleAlertsCommand(ctx)
	default:
		// Zero mutating commands: reject unknown commands with read-only guidance.
		return formatUnknownCommand(), nil
	}
}

func (b *TelegramBot) handleStatusCommand(ctx context.Context) (string, error) {
	if b.status == nil {
		return "Cluster status is currently unavailable.", nil
	}
	st, err := b.status.ClusterStatus(ctx)
	if err != nil {
		return "Failed to load cluster status.", sanitizeError("status", err, b.token)
	}
	return formatStatus(st), nil
}

func (b *TelegramBot) handleNodesCommand(ctx context.Context) (string, error) {
	if b.status == nil {
		return "Node status is currently unavailable.", nil
	}
	nodes, err := b.status.NodesSummary(ctx)
	if err != nil {
		return "Failed to load nodes summary.", sanitizeError("nodes", err, b.token)
	}
	return formatNodes(nodes), nil
}

func (b *TelegramBot) handleAlertsCommand(ctx context.Context) (string, error) {
	if b.status == nil {
		return "Alerts status is currently unavailable.", nil
	}
	alerts, err := b.status.ActiveAlerts(ctx)
	if err != nil {
		return "Failed to load active alerts.", sanitizeError("alerts", err, b.token)
	}
	return formatAlerts(alerts), nil
}

// CloseIdleConnections releases idle HTTP connections held by internal transports.
func (b *TelegramBot) CloseIdleConnections() {
	if b == nil {
		return
	}
	if b.apiClient != nil {
		b.apiClient.CloseIdleConnections()
	}
	if b.pollClient != nil {
		b.pollClient.CloseIdleConnections()
	}
}

// Run starts the long-polling loop until ctx is canceled, returning nil on clean shutdown.
func (b *TelegramBot) Run(ctx context.Context) error {
	defer b.CloseIdleConnections()
	var offset int64
	for {
		if ctx.Err() != nil {
			return nil
		}

		updates, err := b.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			b.reportError(err)
			if !sleepContext(ctx, b.errorBackoff) {
				return nil
			}
			continue
		}

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			if ctx.Err() != nil {
				return nil
			}
			if err := b.HandleUpdate(ctx, upd); err != nil && ctx.Err() == nil {
				b.reportError(err)
			}
		}
	}
}

func (b *TelegramBot) callJSON(
	ctx context.Context,
	client *http.Client,
	method string,
	payload any,
	maxRespBytes int64,
	out any,
) error {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return sanitizeError(method, err, b.token)
	}

	endpoint := b.baseURL + "/bot" + b.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return sanitizeError(method, err, b.token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return sanitizeError(method, err, b.token)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	limited := io.LimitReader(resp.Body, maxRespBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return sanitizeError(method, err, b.token)
	}
	if int64(len(raw)) > maxRespBytes {
		return fmt.Errorf("telegram %s: response exceeded %d bytes", method, maxRespBytes)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var errResp apiErrorResponse
		if json.Unmarshal(raw, &errResp) == nil && errResp.Description != "" {
			if desc := sanitizeString(errResp.Description, b.token); desc != "" {
				return fmt.Errorf("telegram %s: http %d: %s", method, resp.StatusCode, desc)
			}
		}
		return fmt.Errorf("telegram %s: unexpected http status %d", method, resp.StatusCode)
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return sanitizeError(method, err, b.token)
	}
	return nil
}

func (b *TelegramBot) reportError(err error) {
	if b.onError != nil && err != nil {
		b.onError(err)
	}
}

func parseCommand(text, botUsername string) (cmd string, targeted bool, isCmd bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return "", false, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", false, false
	}
	token := fields[0]
	if idx := strings.IndexByte(token, '@'); idx >= 0 {
		cmdPart := strings.ToLower(token[:idx])
		targetBot := strings.ToLower(token[idx+1:])
		if cmdPart == "/" || targetBot == "" {
			return "", false, false
		}
		if botUsername != "" && targetBot != botUsername {
			return cmdPart, false, true
		}
		return cmdPart, true, true
	}
	if token == "/" {
		return "", false, false
	}
	return strings.ToLower(token), true, true
}

type lookupNetIPFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

func newHardenedTransport(respHeaderTimeout time.Duration, allowLoopback bool, lookup lookupNetIPFunc) *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           newSafeDialContext(allowLoopback, lookup),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: respHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
}

func newSafeDialContext(allowLoopback bool, lookup lookupNetIPFunc) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errors.New("malformed dial target")
		}
		if err := validateStrictPort(portStr); err != nil {
			return nil, errors.New("invalid dial port")
		}
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			return dialLiteralIP(ctx, dialer, network, portStr, ip, allowLoopback)
		}
		ipNet := ipNetworkForDial(network)
		if allowLoopback && strings.EqualFold(host, "localhost") {
			return dialLoopbackHost(ctx, dialer, lookup, network, ipNet, host, portStr)
		}
		return dialPublicFQDN(ctx, dialer, lookup, network, ipNet, host, portStr)
	}
}

func ipNetworkForDial(network string) string {
	switch network {
	case "tcp4", "udp4", "ip4":
		return "ip4"
	case "tcp6", "udp6", "ip6":
		return "ip6"
	default:
		return "ip"
	}
}

func dialLiteralIP(ctx context.Context, dialer *net.Dialer, network, portStr string, ip netip.Addr, allowLoopback bool) (net.Conn, error) {
	if ip.Zone() != "" {
		return nil, errors.New("zoned dial IP is forbidden")
	}
	if !allowLoopback || !ip.IsLoopback() {
		if !isAllowedPublicIP(ip) {
			return nil, errors.New("dial target IP is private, loopback, or reserved")
		}
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
}

func dialLoopbackHost(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("loopback DNS resolution failed")
	}
	for _, ip := range ips {
		if !ip.IsValid() || ip.Zone() != "" || !ip.IsLoopback() {
			return nil, errors.New("localhost resolved to non-loopback address")
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialPublicFQDN(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return nil, fmt.Errorf("dial target host rejected: %w", err)
	}
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("DNS resolution failed")
	}
	// Verify EVERY resolved IP passes public-IP validation BEFORE dialing any IP.
	for _, ip := range ips {
		if !isAllowedPublicIP(ip) {
			return nil, errors.New("resolved IP is private, loopback, or reserved")
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialValidatedIPs(ctx context.Context, dialer *net.Dialer, network, portStr string, ips []netip.Addr) (net.Conn, error) {
	var lastErr error
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		return nil, errors.New("no reachable validated IP")
	}
	return nil, lastErr
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type sendMessageRequest struct {
	ChatID                int64  `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

type getUpdatesRequest struct {
	Offset         int64    `json:"offset"`
	Timeout        int      `json:"timeout"`
	AllowedUpdates []string `json:"allowed_updates,omitempty"`
}

type apiResponse[T any] struct {
	OK          bool   `json:"ok"`
	Result      T      `json:"result"`
	ErrorCode   int    `json:"error_code,omitempty"`
	Description string `json:"description,omitempty"`
}

type apiErrorResponse struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code,omitempty"`
	Description string `json:"description,omitempty"`
}
