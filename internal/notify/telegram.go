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
	"mime/multipart"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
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

	maxSendResponseBytes   = 1 << 20  // 1 MiB
	maxPollResponseBytes   = 4 << 20  // 4 MiB
	maxTelegramPhotoBytes  = 10 << 20 // 10 MiB
	maxCallbackAnswerRunes = 200
)

// ErrNoAllowedChats is returned fail-closed when SendAlert is invoked with an empty allowlist.
var ErrNoAllowedChats = errors.New("telegram: no allowed chat IDs configured")

var _ metrics.Notifier = (*TelegramBot)(nil)

// TelegramBot is a pure-Go Telegram Bot API alert notifier and interactive control handler.
type TelegramBot struct {
	token           string
	baseURL         string
	botUsername     string
	allowedChats    map[int64]struct{}
	allowedChatList []int64
	allowedUsers    map[int64]struct{}
	allowMutations  bool
	status          StatusProvider
	controlMu       sync.RWMutex
	control         ControlProvider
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

	allowedUsers, err := buildAllowedUsersSet(cfg.AllowedUserIDs)
	if err != nil {
		return nil, err
	}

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
		allowedUsers:    allowedUsers,
		allowMutations:  cfg.AllowMutations,
		status:          status,
		control:         cfg.Control,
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

// SetControlProvider attaches or replaces the interactive control-plane provider thread-safely.
func (b *TelegramBot) SetControlProvider(p ControlProvider) {
	if b == nil {
		return
	}
	b.controlMu.Lock()
	b.control = p
	b.controlMu.Unlock()
}

func (b *TelegramBot) getControlProvider() ControlProvider {
	if b == nil {
		return nil
	}
	b.controlMu.RLock()
	defer b.controlMu.RUnlock()
	return b.control
}

func (b *TelegramBot) getStatusProvider() StatusProvider {
	if b == nil {
		return nil
	}
	return b.status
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

// IsAllowedUser reports whether sender is authorized when allowed_user_ids is configured.
// When no user allowlist is configured, all non-bot senders in an allowed chat are permitted.
func (b *TelegramBot) IsAllowedUser(from *User) bool {
	if len(b.allowedUsers) == 0 {
		return true
	}
	if from == nil || from.ID <= 0 {
		return false
	}
	_, ok := b.allowedUsers[from.ID]
	return ok
}

func buildAllowedUsersSet(ids []int64) (map[int64]struct{}, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	set := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram allowed_user_ids must contain positive user IDs")
		}
		set[id] = struct{}{}
	}
	return set, nil
}

const testNotificationHTML = "<b>Waygate</b>\nTest notification: Telegram alerts are configured and reachable."

// SendAlert formats event as escaped HTML and delivers it to every allowed chat.
// Firing alerts with a valid RuleID include inline Mute buttons only when AllowMutations is enabled.
func (b *TelegramBot) SendAlert(ctx context.Context, event metrics.AlertEvent) error {
	if len(b.allowedChatList) == 0 {
		return ErrNoAllowedChats
	}
	text := FormatAlert(event)
	var markup *InlineKeyboardMarkup
	if event.State == metrics.AlertStateFiring && event.RuleID > 0 {
		markup = alertFiringKeyboard(event.RuleID, b.allowMutations)
	}
	var errs []error
	for _, chatID := range b.allowedChatList {
		if err := ctx.Err(); err != nil {
			errs = append(errs, sanitizeError("sendMessage", err, b.token))
			break
		}
		if err := b.SendMessageWithKeyboard(ctx, chatID, text, markup); err != nil {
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
	return b.SendMessageWithKeyboard(ctx, chatID, htmlText, nil)
}

// SendMessageWithKeyboard sends an HTML-formatted message with an optional inline keyboard
// to chatID if and only if chatID is allowed.
func (b *TelegramBot) SendMessageWithKeyboard(ctx context.Context, chatID int64, htmlText string, markup *InlineKeyboardMarkup) error {
	if !b.IsAllowedChat(chatID) {
		return fmt.Errorf("telegram sendMessage: chat %d is not in allowed chat list", chatID)
	}
	payload := sendMessageRequest{
		ChatID:                chatID,
		Text:                  fitMessageHTML(htmlText, maxTelegramMessageRunes),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           markup,
	}
	return b.callJSONCheckOK(ctx, b.apiClient, "sendMessage", payload)
}

// EditMessageText updates an existing message's HTML text and inline keyboard if chatID is allowed.
// Telegram's benign "message is not modified" 400 response is treated as nil.
func (b *TelegramBot) EditMessageText(ctx context.Context, chatID, messageID int64, htmlText string, markup *InlineKeyboardMarkup) error {
	if !b.IsAllowedChat(chatID) {
		return fmt.Errorf("telegram editMessageText: chat %d is not in allowed chat list", chatID)
	}
	if messageID <= 0 {
		return errors.New("telegram editMessageText: message_id must be positive")
	}
	payload := editMessageTextRequest{
		ChatID:                chatID,
		MessageID:             messageID,
		Text:                  fitMessageHTML(htmlText, maxTelegramMessageRunes),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           markup,
	}
	err := b.callJSONCheckOK(ctx, b.apiClient, "editMessageText", payload)
	if isMessageNotModifiedError(err) {
		return nil
	}
	return err
}

// EditMessageCaption updates an existing photo message's HTML caption and inline keyboard if chatID is allowed.
// Telegram's benign "message is not modified" 400 response is treated as nil.
func (b *TelegramBot) EditMessageCaption(ctx context.Context, chatID, messageID int64, captionHTML string, markup *InlineKeyboardMarkup) error {
	if !b.IsAllowedChat(chatID) {
		return fmt.Errorf("telegram editMessageCaption: chat %d is not in allowed chat list", chatID)
	}
	if messageID <= 0 {
		return errors.New("telegram editMessageCaption: message_id must be positive")
	}
	payload := editMessageCaptionRequest{
		ChatID:      chatID,
		MessageID:   messageID,
		Caption:     fitCaptionHTML(captionHTML),
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	}
	err := b.callJSONCheckOK(ctx, b.apiClient, "editMessageCaption", payload)
	if isMessageNotModifiedError(err) {
		return nil
	}
	return err
}

// AnswerCallbackQuery acknowledges an incoming callback query with an optional toast or alert.
func (b *TelegramBot) AnswerCallbackQuery(ctx context.Context, callbackQueryID, text string, showAlert bool) error {
	if strings.TrimSpace(callbackQueryID) == "" {
		return errors.New("telegram answerCallbackQuery: callback_query_id is required")
	}
	payload := answerCallbackQueryRequest{
		CallbackQueryID: callbackQueryID,
		Text:            truncateRunes(text, maxCallbackAnswerRunes),
		ShowAlert:       showAlert,
	}
	return b.callJSONCheckOK(ctx, b.apiClient, "answerCallbackQuery", payload)
}

// SendPhoto uploads a PNG image via multipart/form-data to chatID if and only if chatID is allowed.
func (b *TelegramBot) SendPhoto(
	ctx context.Context,
	chatID int64,
	filename string,
	pngBytes []byte,
	captionHTML string,
	markup *InlineKeyboardMarkup,
) error {
	if !b.IsAllowedChat(chatID) {
		return fmt.Errorf("telegram sendPhoto: chat %d is not in allowed chat list", chatID)
	}
	if len(pngBytes) == 0 {
		return errors.New("telegram sendPhoto: image payload is empty")
	}
	if len(pngBytes) > maxTelegramPhotoBytes {
		return fmt.Errorf("telegram sendPhoto: image payload %d exceeds %d bytes", len(pngBytes), maxTelegramPhotoBytes)
	}
	contentType, body, err := buildPhotoMultipartBody(chatID, filename, pngBytes, captionHTML, markup)
	if err != nil {
		return sanitizeError("sendPhoto", err, b.token)
	}
	var resp apiResponse[Message]
	if err := b.doPost(ctx, b.apiClient, "sendPhoto", contentType, body, maxSendResponseBytes, &resp); err != nil {
		return err
	}
	if !resp.OK {
		return b.formatAPIFalseError("sendPhoto", resp.ErrorCode, resp.Description)
	}
	return nil
}

func buildPhotoMultipartBody(
	chatID int64,
	filename string,
	pngBytes []byte,
	captionHTML string,
	markup *InlineKeyboardMarkup,
) (string, []byte, error) {
	safeName := sanitizePhotoFilename(filename)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("chat_id", strconv.FormatInt(chatID, 10)); err != nil {
		return "", nil, err
	}
	if caption := strings.TrimSpace(fitCaptionHTML(captionHTML)); caption != "" {
		if err := mw.WriteField("caption", caption); err != nil {
			return "", nil, err
		}
		if err := mw.WriteField("parse_mode", "HTML"); err != nil {
			return "", nil, err
		}
	}
	if markup != nil {
		rawMarkup, err := json.Marshal(markup)
		if err != nil {
			return "", nil, err
		}
		if err := mw.WriteField("reply_markup", string(rawMarkup)); err != nil {
			return "", nil, err
		}
	}
	fw, err := mw.CreateFormFile("photo", safeName)
	if err != nil {
		return "", nil, err
	}
	if _, err := fw.Write(pngBytes); err != nil {
		return "", nil, err
	}
	if err := mw.Close(); err != nil {
		return "", nil, err
	}
	return mw.FormDataContentType(), buf.Bytes(), nil
}

func sanitizePhotoFilename(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.LastIndexAny(trimmed, "/\\"); idx >= 0 {
		trimmed = trimmed[idx+1:]
	}
	var b strings.Builder
	for i := 0; i < len(trimmed); i++ {
		if isSafeFilenameByte(trimmed[i]) {
			b.WriteByte(trimmed[i])
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		return "image.png"
	}
	if !strings.HasSuffix(strings.ToLower(out), ".png") {
		out += ".png"
	}
	return out
}

func isSafeFilenameByte(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') ||
		(ch >= 'A' && ch <= 'Z') ||
		(ch >= '0' && ch <= '9') ||
		ch == '.' || ch == '-' || ch == '_'
}

// GetUpdates performs a single getUpdates long-poll request with the given update offset.
func (b *TelegramBot) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	payload := getUpdatesRequest{
		Offset:         offset,
		Timeout:        b.pollTimeoutSec,
		AllowedUpdates: []string{"message", "callback_query"},
	}
	var resp apiResponse[[]Update]
	if err := b.callJSON(ctx, b.pollClient, "getUpdates", payload, maxPollResponseBytes, &resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		return nil, b.formatAPIFalseError("getUpdates", resp.ErrorCode, resp.Description)
	}
	return resp.Result, nil
}

// HandleUpdate processes a single incoming Telegram update using fail-closed authorization
// for both messages and inline callback queries. Unauthorized chats are silently ignored.
func (b *TelegramBot) HandleUpdate(ctx context.Context, update Update) error {
	if update.CallbackQuery != nil {
		return b.handleCallbackQuery(ctx, update.CallbackQuery)
	}
	if update.Message != nil {
		return b.handleMessage(ctx, update.Message)
	}
	return nil
}

func (b *TelegramBot) handleMessage(ctx context.Context, msg *Message) error {
	// Fail-closed authorization: silently ignore any chat not explicitly allowlisted.
	if !b.IsAllowedChat(msg.Chat.ID) {
		return nil
	}
	// Ignore messages sent by bots to prevent reply loops.
	if msg.From != nil && msg.From.IsBot {
		return nil
	}
	// Fail-closed sender allowlist when allowed_user_ids is configured.
	if !b.IsAllowedUser(msg.From) {
		return nil
	}

	cmd, targeted, isCmd := parseCommand(msg.Text, b.botUsername)
	if !isCmd || !targeted {
		return nil
	}

	reply, markup, loadErr := b.dispatchCommandWithMarkup(ctx, cmd)
	sendErr := b.SendMessageWithKeyboard(ctx, msg.Chat.ID, reply, markup)
	return errors.Join(loadErr, sendErr)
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

func (b *TelegramBot) handleNodesCommand(ctx context.Context) (string, []NodeSummary, error) {
	if b.status == nil {
		return "Node status is currently unavailable.", nil, nil
	}
	nodes, err := b.status.NodesSummary(ctx)
	if err != nil {
		return "Failed to load nodes summary.", nil, sanitizeError("nodes", err, b.token)
	}
	return formatNodes(nodes), nodes, nil
}

func (b *TelegramBot) handleAlertsCommand(ctx context.Context) (string, []metrics.AlertEvent, error) {
	if b.status == nil {
		return "Alerts status is currently unavailable.", nil, nil
	}
	alerts, err := b.status.ActiveAlerts(ctx)
	if err != nil {
		return "Failed to load active alerts.", nil, sanitizeError("alerts", err, b.token)
	}
	return formatAlerts(alerts), alerts, nil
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

func (b *TelegramBot) callJSONCheckOK(
	ctx context.Context,
	client *http.Client,
	method string,
	payload any,
) error {
	var resp apiResponse[json.RawMessage]
	if err := b.callJSON(ctx, client, method, payload, maxSendResponseBytes, &resp); err != nil {
		return err
	}
	if !resp.OK {
		return b.formatAPIFalseError(method, resp.ErrorCode, resp.Description)
	}
	return nil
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
	return b.doPost(ctx, client, method, "application/json", bodyBytes, maxRespBytes, out)
}

func (b *TelegramBot) doPost(
	ctx context.Context,
	client *http.Client,
	method string,
	contentType string,
	bodyBytes []byte,
	maxRespBytes int64,
	out any,
) error {
	endpoint := b.baseURL + "/bot" + b.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return sanitizeError(method, err, b.token)
	}
	req.Header.Set("Content-Type", contentType)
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

func (b *TelegramBot) formatAPIFalseError(method string, code int, description string) error {
	desc := sanitizeString(description, b.token)
	if desc == "" {
		desc = "api returned ok=false"
	}
	return fmt.Errorf("telegram %s: status %d: %s", method, code, desc)
}

func isMessageNotModifiedError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "message is not modified")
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
	ChatID                int64                 `json:"chat_id"`
	Text                  string                `json:"text"`
	ParseMode             string                `json:"parse_mode"`
	DisableWebPagePreview bool                  `json:"disable_web_page_preview"`
	ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

type editMessageTextRequest struct {
	ChatID                int64                 `json:"chat_id"`
	MessageID             int64                 `json:"message_id"`
	Text                  string                `json:"text"`
	ParseMode             string                `json:"parse_mode"`
	DisableWebPagePreview bool                  `json:"disable_web_page_preview"`
	ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

type editMessageCaptionRequest struct {
	ChatID      int64                 `json:"chat_id"`
	MessageID   int64                 `json:"message_id"`
	Caption     string                `json:"caption"`
	ParseMode   string                `json:"parse_mode"`
	ReplyMarkup *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

type answerCallbackQueryRequest struct {
	CallbackQueryID string `json:"callback_query_id"`
	Text            string `json:"text,omitempty"`
	ShowAlert       bool   `json:"show_alert,omitempty"`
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
