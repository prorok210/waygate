package notify

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

const (
	maxCallbackDataBytes = 64
	menuPageSize         = 5
	maxMenuPage          = 10000
)

type callbackAction struct {
	scope     string
	action    string
	id        int64
	page      int
	chartKind string
	rng       metrics.TimeseriesRange
	muteDur   time.Duration
}

type menuResponse struct {
	text      string
	caption   string
	photoPNG  []byte
	filename  string
	markup    *InlineKeyboardMarkup
	toast     string
	showAlert bool
}

func (b *TelegramBot) dispatchCommandWithMarkup(ctx context.Context, cmd string) (string, *InlineKeyboardMarkup, error) {
	hasControl := b.getControlProvider() != nil
	switch cmd {
	case "/start":
		if hasControl {
			return formatStart(), mainMenuKeyboard(), nil
		}
		return formatStart(), nil, nil
	case "/help":
		if hasControl {
			return formatHelp(), mainMenuKeyboard(), nil
		}
		return formatHelp(), nil, nil
	case "/menu":
		return b.handleMenuCommand(ctx)
	case "/status":
		text, err := b.handleStatusCommand(ctx)
		if hasControl {
			return text, mainMenuKeyboard(), err
		}
		return text, nil, err
	case "/nodes":
		text, nodes, err := b.handleNodesCommand(ctx)
		if hasControl {
			return text, nodesShortcutKeyboard(nodes), err
		}
		return text, nil, err
	case "/alerts":
		text, alerts, err := b.handleAlertsCommand(ctx)
		if hasControl {
			return text, alertsShortcutKeyboard(alerts, b.allowMutations), err
		}
		return text, nil, err
	default:
		// Reject unknown commands with read-only guidance.
		return formatUnknownCommand(), nil, nil
	}
}

func (b *TelegramBot) handleMenuCommand(ctx context.Context) (string, *InlineKeyboardMarkup, error) {
	ctrl := b.getControlProvider()
	if ctrl == nil {
		text, err := b.handleStatusCommand(ctx)
		return text, nil, err
	}
	ov, err := ctrl.ClusterOverview(ctx)
	if err != nil {
		return "Failed to load cluster overview.", mainMenuKeyboard(), sanitizeError("menu", err, b.token)
	}
	return formatClusterOverview(ov), mainMenuKeyboard(), nil
}

func (b *TelegramBot) handleCallbackQuery(ctx context.Context, cb *CallbackQuery) error {
	// Fail-closed authorization BEFORE any answerCallbackQuery, store, or audit call.
	if cb == nil || cb.Message == nil || !b.IsAllowedChat(cb.Message.Chat.ID) || cb.From == nil || cb.From.IsBot || !b.IsAllowedUser(cb.From) {
		return nil
	}

	act, err := parseCallbackData(cb.Data)
	if err != nil {
		return b.AnswerCallbackQuery(ctx, cb.ID, "Invalid action", false)
	}
	if isMutatingCallback(act) && !b.allowMutations {
		return b.AnswerCallbackQuery(ctx, cb.ID, "Mutations are disabled in Telegram config", true)
	}

	ctrl := b.getControlProvider()
	if ctrl == nil {
		return b.AnswerCallbackQuery(ctx, cb.ID, "Control menu unavailable", false)
	}

	actor := TelegramActor{
		ChatID:   cb.Message.Chat.ID,
		UserID:   cb.From.ID,
		Username: cb.From.Username,
	}

	resp, routeErr := routeCallback(ctx, ctrl, b.getStatusProvider(), actor, act, b.allowMutations)
	if routeErr != nil {
		_ = b.AnswerCallbackQuery(ctx, cb.ID, "Action failed", true)
		return sanitizeError("callback", routeErr, b.token)
	}

	deliverErr := b.deliverMenuResponse(ctx, cb.Message, resp)
	ackErr := b.AnswerCallbackQuery(ctx, cb.ID, resp.toast, resp.showAlert)
	return errors.Join(deliverErr, ackErr)
}

func isMutatingCallback(act callbackAction) bool {
	switch act.scope {
	case "s":
		return act.action == "t" || act.action == "r" || act.action == "k"
	case "c":
		return act.action == "t"
	case "a":
		return act.action == "m" || act.action == "u"
	default:
		return false
	}
}

func (b *TelegramBot) deliverMenuResponse(ctx context.Context, msg *Message, resp menuResponse) error {
	chatID := msg.Chat.ID
	if len(resp.photoPNG) > 0 {
		return b.SendPhoto(ctx, chatID, resp.filename, resp.photoPNG, resp.caption, resp.markup)
	}
	if len(msg.Photo) > 0 {
		if len([]rune(resp.text)) <= maxTelegramCaptionRunes {
			return b.EditMessageCaption(ctx, chatID, msg.MessageID, resp.text, resp.markup)
		}
		return b.SendMessageWithKeyboard(ctx, chatID, resp.text, resp.markup)
	}
	return b.EditMessageText(ctx, chatID, msg.MessageID, resp.text, resp.markup)
}

func parseCallbackData(raw string) (callbackAction, error) {
	if len(raw) < 3 || len(raw) > maxCallbackDataBytes {
		return callbackAction{}, errors.New("callback data length out of bounds")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x21 || raw[i] > 0x7e {
			return callbackAction{}, errors.New("callback data contains non-printable or whitespace byte")
		}
	}
	parts := strings.Split(raw, ":")
	switch parts[0] {
	case "m":
		return parseMenuCallback(parts)
	case "n":
		return parseNodeCallback(parts)
	case "u":
		return parseUserCallback(parts)
	case "s":
		return parseSubscriptionCallback(parts)
	case "c":
		return parseChainCallback(parts)
	case "a":
		return parseAlertCallback(parts)
	default:
		return callbackAction{}, errors.New("unknown callback scope")
	}
}

func parseMenuCallback(parts []string) (callbackAction, error) {
	if len(parts) != 2 {
		return callbackAction{}, errors.New("invalid menu callback arity")
	}
	switch parts[1] {
	case "home", "tc":
		return callbackAction{scope: "m", action: parts[1]}, nil
	default:
		return callbackAction{}, errors.New("unknown menu callback action")
	}
}

func parseNodeCallback(parts []string) (callbackAction, error) {
	if len(parts) < 3 {
		return callbackAction{}, errors.New("invalid node callback arity")
	}
	switch parts[1] {
	case "l":
		if len(parts) != 3 {
			return callbackAction{}, errors.New("invalid node list callback")
		}
		page, err := parseNonNegPage(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "n", action: "l", page: page}, nil
	case "v":
		if len(parts) != 3 {
			return callbackAction{}, errors.New("invalid node view callback")
		}
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "n", action: "v", id: id}, nil
	case "c":
		return parseNodeChartCallback(parts)
	default:
		return callbackAction{}, errors.New("unknown node callback action")
	}
}

func parseNodeChartCallback(parts []string) (callbackAction, error) {
	if len(parts) != 5 {
		return callbackAction{}, errors.New("invalid node chart callback")
	}
	id, err := parsePositiveCallbackID(parts[2])
	if err != nil {
		return callbackAction{}, err
	}
	if parts[3] != "cpu" && parts[3] != "ram" && parts[3] != "net" {
		return callbackAction{}, errors.New("unsupported chart kind")
	}
	rng, err := metrics.ParseTimeseriesRange(parts[4])
	if err != nil {
		return callbackAction{}, err
	}
	return callbackAction{scope: "n", action: "c", id: id, chartKind: parts[3], rng: rng}, nil
}

func parseUserCallback(parts []string) (callbackAction, error) {
	if len(parts) != 3 {
		return callbackAction{}, errors.New("invalid user callback arity")
	}
	switch parts[1] {
	case "l":
		page, err := parseNonNegPage(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "u", action: "l", page: page}, nil
	case "v", "c":
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "u", action: parts[1], id: id}, nil
	default:
		return callbackAction{}, errors.New("unknown user callback action")
	}
}

func parseSubscriptionCallback(parts []string) (callbackAction, error) {
	if len(parts) != 3 {
		return callbackAction{}, errors.New("invalid subscription callback arity")
	}
	switch parts[1] {
	case "v", "q", "c", "t", "r", "k":
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "s", action: parts[1], id: id}, nil
	default:
		return callbackAction{}, errors.New("unknown subscription callback action")
	}
}

func parseChainCallback(parts []string) (callbackAction, error) {
	if len(parts) != 3 {
		return callbackAction{}, errors.New("invalid chain callback arity")
	}
	switch parts[1] {
	case "l":
		page, err := parseNonNegPage(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "c", action: "l", page: page}, nil
	case "v", "t":
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "c", action: parts[1], id: id}, nil
	default:
		return callbackAction{}, errors.New("unknown chain callback action")
	}
}

func parseAlertCallback(parts []string) (callbackAction, error) {
	if len(parts) < 3 {
		return callbackAction{}, errors.New("invalid alert callback arity")
	}
	switch parts[1] {
	case "l":
		if len(parts) != 3 {
			return callbackAction{}, errors.New("invalid alert list callback")
		}
		page, err := parseNonNegPage(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "a", action: "l", page: page}, nil
	case "m":
		if len(parts) != 4 {
			return callbackAction{}, errors.New("invalid alert mute callback")
		}
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		dur, err := parseMuteDuration(parts[3])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "a", action: "m", id: id, muteDur: dur}, nil
	case "u":
		if len(parts) != 3 {
			return callbackAction{}, errors.New("invalid alert unmute callback")
		}
		id, err := parsePositiveCallbackID(parts[2])
		if err != nil {
			return callbackAction{}, err
		}
		return callbackAction{scope: "a", action: "u", id: id}, nil
	default:
		return callbackAction{}, errors.New("unknown alert callback action")
	}
}

func parsePositiveCallbackID(raw string) (int64, error) {
	if raw == "" || raw[0] == '+' || raw[0] == '-' || raw[0] == '0' {
		return 0, errors.New("callback ID must be positive canonical integer")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("callback ID must be positive int64")
	}
	return id, nil
}

func parseNonNegPage(raw string) (int, error) {
	if raw == "" || raw[0] == '+' || raw[0] == '-' {
		return 0, errors.New("invalid page number")
	}
	if len(raw) > 1 && raw[0] == '0' {
		return 0, errors.New("leading zero page number")
	}
	page, err := strconv.Atoi(raw)
	if err != nil || page < 0 || page > maxMenuPage {
		return 0, errors.New("page out of bounds")
	}
	return page, nil
}

func parseMuteDuration(raw string) (time.Duration, error) {
	switch raw {
	case "1h":
		return time.Hour, nil
	case "24h":
		return 24 * time.Hour, nil
	default:
		return 0, errors.New("unsupported mute duration")
	}
}

func routeCallback(ctx context.Context, ctrl ControlProvider, status StatusProvider, actor TelegramActor, act callbackAction, allowMutations bool) (menuResponse, error) {
	switch act.scope {
	case "m":
		return routeMenuCallback(ctx, ctrl, act)
	case "n":
		return routeNodeCallback(ctx, ctrl, act)
	case "u":
		return routeUserCallback(ctx, ctrl, act)
	case "s":
		return routeSubscriptionCallback(ctx, ctrl, actor, act, allowMutations)
	case "c":
		return routeChainCallback(ctx, ctrl, actor, act, allowMutations)
	case "a":
		return routeAlertCallback(ctx, ctrl, status, actor, act, allowMutations)
	default:
		return menuResponse{}, errors.New("unknown callback scope")
	}
}

func routeMenuCallback(ctx context.Context, ctrl ControlProvider, act callbackAction) (menuResponse, error) {
	if act.action == "tc" {
		summary, err := ctrl.TrafficSummary(ctx)
		if err != nil {
			return menuResponse{}, err
		}
		pngBytes, err := RenderTrafficChartPNG(summary)
		if err != nil {
			return menuResponse{}, err
		}
		caption := fmt.Sprintf("<b>Cluster Traffic</b>\nTotal: <code>%s</code>",
			formatTrafficQuota(summary.TotalUsedBytes, summary.TotalLimitBytes))
		return menuResponse{
			photoPNG: pngBytes,
			filename: "cluster-traffic.png",
			caption:  caption,
			markup:   chartReplyKeyboard("m:home", "m:tc"),
		}, nil
	}
	ov, err := ctrl.ClusterOverview(ctx)
	if err != nil {
		return menuResponse{}, err
	}
	return menuResponse{
		text:   formatClusterOverview(ov),
		markup: mainMenuKeyboard(),
	}, nil
}

func routeNodeCallback(ctx context.Context, ctrl ControlProvider, act callbackAction) (menuResponse, error) {
	switch act.action {
	case "l":
		nodes, err := ctrl.ListNodes(ctx)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatNodesPage(nodes, act.page, menuPageSize),
			markup: nodesListKeyboard(nodes, act.page, menuPageSize),
		}, nil
	case "v":
		detail, err := ctrl.NodeDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatNodeDetail(detail),
			markup: nodeDetailKeyboard(act.id),
		}, nil
	case "c":
		detail, err := ctrl.NodeDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		pts, err := ctrl.NodeTimeseries(ctx, act.id, act.rng)
		if err != nil {
			return menuResponse{}, err
		}
		pngBytes, err := renderNodeMetricChart(detail.Summary.Name, act.chartKind, act.rng, pts)
		if err != nil {
			return menuResponse{}, err
		}
		caption := fmt.Sprintf("<b>%s</b> — %s (%s)",
			escapeField(detail.Summary.Name, 64), strings.ToUpper(act.chartKind), string(act.rng))
		refresh := fmt.Sprintf("n:c:%d:%s:%s", act.id, act.chartKind, string(act.rng))
		back := fmt.Sprintf("n:v:%d", act.id)
		return menuResponse{
			photoPNG: pngBytes,
			filename: fmt.Sprintf("node-%d-%s-%s.png", act.id, act.chartKind, string(act.rng)),
			caption:  caption,
			markup:   chartReplyKeyboard(back, refresh),
		}, nil
	default:
		return menuResponse{}, errors.New("unknown node action")
	}
}

func renderNodeMetricChart(nodeName, kind string, rng metrics.TimeseriesRange, pts []metrics.AggregatedPoint) ([]byte, error) {
	switch kind {
	case "cpu":
		return RenderCPUChartPNG(nodeName, rng, pts)
	case "ram":
		return RenderRAMChartPNG(nodeName, rng, pts)
	case "net":
		return RenderNetworkChartPNG(nodeName, rng, pts)
	default:
		return nil, errors.New("unsupported node chart kind")
	}
}

func routeUserCallback(ctx context.Context, ctrl ControlProvider, act callbackAction) (menuResponse, error) {
	switch act.action {
	case "l":
		page := act.page
		offset := page * menuPageSize
		users, total, err := ctrl.ListUsers(ctx, offset, menuPageSize)
		if err != nil {
			return menuResponse{}, err
		}
		if total > 0 && len(users) == 0 && page > 0 {
			page = (total - 1) / menuPageSize
			users, total, err = ctrl.ListUsers(ctx, page*menuPageSize, menuPageSize)
			if err != nil {
				return menuResponse{}, err
			}
		}
		return menuResponse{
			text:   formatUsersPage(users, total, page, menuPageSize),
			markup: usersListKeyboard(users, total, page, menuPageSize),
		}, nil
	case "v":
		detail, err := ctrl.UserDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatUserDetail(detail),
			markup: userDetailKeyboard(detail),
		}, nil
	case "c":
		detail, err := ctrl.UserDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		summary := buildUserTrafficSummary(detail)
		pngBytes, err := RenderTrafficChartPNG(summary)
		if err != nil {
			return menuResponse{}, err
		}
		caption := fmt.Sprintf("<b>User Traffic: %s</b>\nTotal: <code>%s</code>",
			escapeField(detail.User.Username, 48),
			formatTrafficQuota(summary.TotalUsedBytes, summary.TotalLimitBytes))
		return menuResponse{
			photoPNG: pngBytes,
			filename: fmt.Sprintf("user-%d-traffic.png", act.id),
			caption:  caption,
			markup:   chartReplyKeyboard(fmt.Sprintf("u:v:%d", act.id), fmt.Sprintf("u:c:%d", act.id)),
		}, nil
	default:
		return menuResponse{}, errors.New("unknown user action")
	}
}

func routeSubscriptionCallback(ctx context.Context, ctrl ControlProvider, actor TelegramActor, act callbackAction, allowMutations bool) (menuResponse, error) {
	switch act.action {
	case "v":
		d, err := ctrl.SubscriptionDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{text: formatSubscriptionDetail(d), markup: subscriptionDetailKeyboard(d, allowMutations)}, nil
	case "q":
		return routeSubQRCallback(ctx, ctrl, act.id)
	case "c":
		return routeSubChartCallback(ctx, ctrl, act.id)
	case "t":
		d, err := ctrl.ToggleSubscription(ctx, actor, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatSubscriptionDetail(d),
			markup: subscriptionDetailKeyboard(d, allowMutations),
			toast:  "Subscription status: " + d.Summary.Status,
		}, nil
	case "r":
		d, err := ctrl.ResetSubscriptionTraffic(ctx, actor, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatSubscriptionDetail(d),
			markup: subscriptionDetailKeyboard(d, allowMutations),
			toast:  "Traffic counter reset",
		}, nil
	case "k":
		d, err := ctrl.RotateSubscriptionToken(ctx, actor, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatSubscriptionDetail(d),
			markup: subscriptionDetailKeyboard(d, allowMutations),
			toast:  "Subscription token rotated",
		}, nil
	default:
		return menuResponse{}, errors.New("unknown subscription action")
	}
}

func routeSubQRCallback(ctx context.Context, ctrl ControlProvider, subID int64) (menuResponse, error) {
	d, err := ctrl.SubscriptionDetail(ctx, subID)
	if err != nil {
		return menuResponse{}, err
	}
	pngBytes, err := RenderSubscriptionQRPNG(d.SubURL)
	if err != nil {
		return menuResponse{}, err
	}
	caption := fmt.Sprintf("<b>Subscription QR: %s</b>\nUser: <b>%s</b>\nStatus: <code>%s</code>",
		escapeField(d.Summary.Name, 48), escapeField(d.Summary.Username, 48), escapeField(d.Summary.Status, 24))
	if !d.SubBaseURLConfigured {
		caption += "\n<i>sub_base_url is unset; QR encodes relative path.</i>"
	}
	return menuResponse{
		photoPNG: pngBytes,
		filename: fmt.Sprintf("sub-%d-qr.png", subID),
		caption:  caption,
		markup:   chartReplyKeyboard(fmt.Sprintf("s:v:%d", subID), fmt.Sprintf("s:q:%d", subID)),
	}, nil
}

func routeSubChartCallback(ctx context.Context, ctrl ControlProvider, subID int64) (menuResponse, error) {
	d, err := ctrl.SubscriptionDetail(ctx, subID)
	if err != nil {
		return menuResponse{}, err
	}
	summary := TrafficSummary{
		Title: "Subscription - " + d.Summary.Name,
		Items: []TrafficBarItem{{
			Label:      d.Summary.Name,
			UsedBytes:  d.Summary.TrafficUsedBytes,
			LimitBytes: d.Summary.TrafficLimitBytes,
		}},
		TotalUsedBytes:  d.Summary.TrafficUsedBytes,
		TotalLimitBytes: d.Summary.TrafficLimitBytes,
	}
	pngBytes, err := RenderTrafficChartPNG(summary)
	if err != nil {
		return menuResponse{}, err
	}
	caption := fmt.Sprintf("<b>Traffic: %s</b>\n<code>%s</code>",
		escapeField(d.Summary.Name, 48),
		formatTrafficQuota(d.Summary.TrafficUsedBytes, d.Summary.TrafficLimitBytes))
	return menuResponse{
		photoPNG: pngBytes,
		filename: fmt.Sprintf("sub-%d-traffic.png", subID),
		caption:  caption,
		markup:   chartReplyKeyboard(fmt.Sprintf("s:v:%d", subID), fmt.Sprintf("s:c:%d", subID)),
	}, nil
}

func routeChainCallback(ctx context.Context, ctrl ControlProvider, actor TelegramActor, act callbackAction, allowMutations bool) (menuResponse, error) {
	switch act.action {
	case "l":
		chains, err := ctrl.ListChains(ctx)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatChainsPage(chains, act.page, menuPageSize),
			markup: chainsListKeyboard(chains, act.page, menuPageSize),
		}, nil
	case "v":
		d, err := ctrl.ChainDetail(ctx, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		return menuResponse{
			text:   formatChainDetail(d),
			markup: chainDetailKeyboard(d, allowMutations),
		}, nil
	case "t":
		d, err := ctrl.ToggleChain(ctx, actor, act.id)
		if err != nil {
			return menuResponse{}, err
		}
		state := "disabled"
		if d.Summary.Enabled {
			state = "enabled"
		}
		return menuResponse{
			text:   formatChainDetail(d),
			markup: chainDetailKeyboard(d, allowMutations),
			toast:  "Chain " + state,
		}, nil
	default:
		return menuResponse{}, errors.New("unknown chain action")
	}
}

func routeAlertCallback(ctx context.Context, ctrl ControlProvider, status StatusProvider, actor TelegramActor, act callbackAction, allowMutations bool) (menuResponse, error) {
	var toast string
	switch act.action {
	case "m":
		if err := ctrl.MuteAlertRule(ctx, actor, act.id, act.muteDur); err != nil {
			return menuResponse{}, err
		}
		toast = fmt.Sprintf("Alert muted for %s", act.muteDur)
	case "u":
		if err := ctrl.MuteAlertRule(ctx, actor, act.id, 0); err != nil {
			return menuResponse{}, err
		}
		toast = "Alert unmuted"
	case "l":
	default:
		return menuResponse{}, errors.New("unknown alert action")
	}

	rules, err := ctrl.ListAlertRules(ctx)
	if err != nil {
		return menuResponse{}, err
	}
	ov, err := ctrl.ClusterOverview(ctx)
	if err != nil {
		return menuResponse{}, err
	}
	var (
		alerts          []metrics.AlertEvent
		alertsAvailable bool
	)
	if status != nil {
		if loadedAlerts, alertsErr := status.ActiveAlerts(ctx); alertsErr == nil {
			alerts = loadedAlerts
			alertsAvailable = true
		}
	}
	now := time.Now().UTC()
	if ov.CheckedAt > 0 {
		now = time.Unix(ov.CheckedAt, 0).UTC()
	}
	page := alertRulePage(rules, act)
	return menuResponse{
		text:   formatAlertsMenu(alerts, alertsAvailable, ov.ActiveAlerts, rules, now, page, menuPageSize),
		markup: alertsMenuKeyboard(rules, now, page, menuPageSize, allowMutations),
		toast:  toast,
	}, nil
}

func alertRulePage(rules []metrics.AlertRule, act callbackAction) int {
	if act.action != "m" && act.action != "u" {
		return act.page
	}
	for idx, r := range rules {
		if r.ID == act.id {
			return idx / menuPageSize
		}
	}
	return act.page
}

func buildUserTrafficSummary(d UserDetail) TrafficSummary {
	items := make([]TrafficBarItem, 0, len(d.Subscriptions))
	for _, s := range d.Subscriptions {
		items = append(items, TrafficBarItem{
			Label:      s.Name,
			UsedBytes:  s.TrafficUsedBytes,
			LimitBytes: s.TrafficLimitBytes,
		})
	}
	return TrafficSummary{
		Title:           "User Traffic - " + d.User.Username,
		Items:           items,
		TotalUsedBytes:  d.User.TotalTrafficUsedBytes,
		TotalLimitBytes: d.User.TotalTrafficLimitBytes,
	}
}

func alertFiringKeyboard(ruleID int64, allowMutations bool) *InlineKeyboardMarkup {
	var rows [][]InlineKeyboardButton
	if allowMutations {
		rows = append(rows, []InlineKeyboardButton{
			{Text: "Mute 1h", CallbackData: fmt.Sprintf("a:m:%d:1h", ruleID)},
			{Text: "Mute 24h", CallbackData: fmt.Sprintf("a:m:%d:24h", ruleID)},
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Alerts", CallbackData: "a:l:0"},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func mainMenuKeyboard() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Overview", CallbackData: "m:home"},
				{Text: "Nodes", CallbackData: "n:l:0"},
			},
			{
				{Text: "Users", CallbackData: "u:l:0"},
				{Text: "Chains", CallbackData: "c:l:0"},
			},
			{
				{Text: "Alerts", CallbackData: "a:l:0"},
				{Text: "Traffic Chart", CallbackData: "m:tc"},
			},
		},
	}
}

func nodesShortcutKeyboard(nodes []NodeSummary) *InlineKeyboardMarkup {
	return nodesListKeyboard(nodes, 0, menuPageSize)
}

func alertsShortcutKeyboard(alerts []metrics.AlertEvent, allowMutations bool) *InlineKeyboardMarkup {
	var rows [][]InlineKeyboardButton
	if allowMutations {
		seen := make(map[int64]struct{})
		for _, ev := range alerts {
			if ev.RuleID <= 0 {
				continue
			}
			if _, ok := seen[ev.RuleID]; ok {
				continue
			}
			seen[ev.RuleID] = struct{}{}
			rows = append(rows, []InlineKeyboardButton{
				{Text: fmt.Sprintf("Mute 1h (%s)", truncateRunes(ev.RuleName, 16)), CallbackData: fmt.Sprintf("a:m:%d:1h", ev.RuleID)},
				{Text: "Mute 24h", CallbackData: fmt.Sprintf("a:m:%d:24h", ev.RuleID)},
			})
			if len(rows) >= 4 {
				break
			}
		}
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Alerts Menu", CallbackData: "a:l:0"},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func nodesListKeyboard(nodes []NodeSummary, page, pageSize int) *InlineKeyboardMarkup {
	clampedPage, start, end, totalPages := clampPage(len(nodes), page, pageSize)
	var rows [][]InlineKeyboardButton
	for i := start; i < end; i += 2 {
		var row []InlineKeyboardButton
		for j := i; j < i+2 && j < end; j++ {
			label := truncateRunes(nodes[j].Name, 24)
			if label == "" {
				label = fmt.Sprintf("node-%d", nodes[j].NodeID)
			}
			row = append(row, InlineKeyboardButton{
				Text:         label,
				CallbackData: fmt.Sprintf("n:v:%d", nodes[j].NodeID),
			})
		}
		rows = append(rows, row)
	}
	if nav := paginationRow("n:l", clampedPage, totalPages); len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Refresh", CallbackData: fmt.Sprintf("n:l:%d", clampedPage)},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func nodeDetailKeyboard(nodeID int64) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "CPU 1h", CallbackData: fmt.Sprintf("n:c:%d:cpu:1h", nodeID)},
				{Text: "CPU 24h", CallbackData: fmt.Sprintf("n:c:%d:cpu:24h", nodeID)},
				{Text: "RAM 1h", CallbackData: fmt.Sprintf("n:c:%d:ram:1h", nodeID)},
			},
			{
				{Text: "RAM 24h", CallbackData: fmt.Sprintf("n:c:%d:ram:24h", nodeID)},
				{Text: "Net 1h", CallbackData: fmt.Sprintf("n:c:%d:net:1h", nodeID)},
				{Text: "Net 24h", CallbackData: fmt.Sprintf("n:c:%d:net:24h", nodeID)},
			},
			{
				{Text: "Net 7d", CallbackData: fmt.Sprintf("n:c:%d:net:7d", nodeID)},
				{Text: "Refresh", CallbackData: fmt.Sprintf("n:v:%d", nodeID)},
			},
			{
				{Text: "Nodes", CallbackData: "n:l:0"},
				{Text: "Overview", CallbackData: "m:home"},
			},
		},
	}
}

func usersListKeyboard(users []UserSummary, total, page, pageSize int) *InlineKeyboardMarkup {
	clampedPage, _, _, totalPages := clampPage(total, page, pageSize)
	var rows [][]InlineKeyboardButton
	for i := 0; i < len(users); i += 2 {
		var row []InlineKeyboardButton
		for j := i; j < i+2 && j < len(users); j++ {
			row = append(row, InlineKeyboardButton{
				Text:         truncateRunes(users[j].Username, 24),
				CallbackData: fmt.Sprintf("u:v:%d", users[j].ID),
			})
		}
		rows = append(rows, row)
	}
	if nav := paginationRow("u:l", clampedPage, totalPages); len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Traffic Chart", CallbackData: "m:tc"},
		{Text: "Refresh", CallbackData: fmt.Sprintf("u:l:%d", clampedPage)},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func userDetailKeyboard(d UserDetail) *InlineKeyboardMarkup {
	var rows [][]InlineKeyboardButton
	for _, s := range d.Subscriptions {
		rows = append(rows, []InlineKeyboardButton{
			{Text: fmt.Sprintf("%s [%s]", truncateRunes(s.Name, 20), s.Status), CallbackData: fmt.Sprintf("s:v:%d", s.ID)},
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Traffic Chart", CallbackData: fmt.Sprintf("u:c:%d", d.User.ID)},
		{Text: "Users", CallbackData: "u:l:0"},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func subscriptionDetailKeyboard(d SubscriptionDetail, allowMutations bool) *InlineKeyboardMarkup {
	subID := d.Summary.ID
	rows := [][]InlineKeyboardButton{
		{
			{Text: "QR Code", CallbackData: fmt.Sprintf("s:q:%d", subID)},
			{Text: "Traffic Chart", CallbackData: fmt.Sprintf("s:c:%d", subID)},
		},
	}
	if allowMutations {
		toggleLabel := "Disable"
		if d.Summary.Status == "disabled" {
			toggleLabel = "Enable"
		}
		rows = append(rows,
			[]InlineKeyboardButton{
				{Text: toggleLabel, CallbackData: fmt.Sprintf("s:t:%d", subID)},
				{Text: "Reset Traffic", CallbackData: fmt.Sprintf("s:r:%d", subID)},
			},
			[]InlineKeyboardButton{
				{Text: "Rotate Token", CallbackData: fmt.Sprintf("s:k:%d", subID)},
				{Text: "Refresh", CallbackData: fmt.Sprintf("s:v:%d", subID)},
			},
		)
	} else {
		rows = append(rows, []InlineKeyboardButton{
			{Text: "Refresh", CallbackData: fmt.Sprintf("s:v:%d", subID)},
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "User", CallbackData: fmt.Sprintf("u:v:%d", d.Summary.UserID)},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func chainsListKeyboard(chains []ChainSummary, page, pageSize int) *InlineKeyboardMarkup {
	clampedPage, start, end, totalPages := clampPage(len(chains), page, pageSize)
	var rows [][]InlineKeyboardButton
	for i := start; i < end; i++ {
		c := chains[i]
		state := "OFF"
		if c.Enabled {
			state = "ON"
		}
		rows = append(rows, []InlineKeyboardButton{
			{Text: fmt.Sprintf("[%s] %s", state, truncateRunes(c.Name, 24)), CallbackData: fmt.Sprintf("c:v:%d", c.ID)},
		})
	}
	if nav := paginationRow("c:l", clampedPage, totalPages); len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Refresh", CallbackData: fmt.Sprintf("c:l:%d", clampedPage)},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func chainDetailKeyboard(d ChainDetail, allowMutations bool) *InlineKeyboardMarkup {
	firstRow := []InlineKeyboardButton{}
	if allowMutations {
		toggleLabel := "Enable"
		if d.Summary.Enabled {
			toggleLabel = "Disable"
		}
		firstRow = append(firstRow, InlineKeyboardButton{
			Text:         toggleLabel,
			CallbackData: fmt.Sprintf("c:t:%d", d.Summary.ID),
		})
	}
	firstRow = append(firstRow, InlineKeyboardButton{
		Text:         "Refresh",
		CallbackData: fmt.Sprintf("c:v:%d", d.Summary.ID),
	})
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			firstRow,
			{
				{Text: "Chains", CallbackData: "c:l:0"},
				{Text: "Overview", CallbackData: "m:home"},
			},
		},
	}
}

func alertsMenuKeyboard(rules []metrics.AlertRule, now time.Time, page, pageSize int, allowMutations bool) *InlineKeyboardMarkup {
	clampedPage, start, end, totalPages := clampPage(len(rules), page, pageSize)
	var rows [][]InlineKeyboardButton
	if allowMutations {
		for i := start; i < end; i++ {
			r := rules[i]
			row := []InlineKeyboardButton{
				{Text: fmt.Sprintf("Mute 1h: %s", truncateRunes(r.Name, 14)), CallbackData: fmt.Sprintf("a:m:%d:1h", r.ID)},
				{Text: "24h", CallbackData: fmt.Sprintf("a:m:%d:24h", r.ID)},
			}
			if r.IsMuted(now) {
				row = append(row, InlineKeyboardButton{Text: "Unmute", CallbackData: fmt.Sprintf("a:u:%d", r.ID)})
			}
			rows = append(rows, row)
		}
	}
	if nav := paginationRow("a:l", clampedPage, totalPages); len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "Refresh", CallbackData: fmt.Sprintf("a:l:%d", clampedPage)},
		{Text: "Overview", CallbackData: "m:home"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func chartReplyKeyboard(backData, refreshData string) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Refresh", CallbackData: refreshData},
				{Text: "Back", CallbackData: backData},
				{Text: "Overview", CallbackData: "m:home"},
			},
		},
	}
}

func paginationRow(prefix string, page, totalPages int) []InlineKeyboardButton {
	if totalPages <= 1 {
		return nil
	}
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	var row []InlineKeyboardButton
	if page > 0 {
		row = append(row, InlineKeyboardButton{
			Text:         "Prev",
			CallbackData: fmt.Sprintf("%s:%d", prefix, page-1),
		})
	}
	if page+1 < totalPages {
		row = append(row, InlineKeyboardButton{
			Text:         "Next",
			CallbackData: fmt.Sprintf("%s:%d", prefix, page+1),
		})
	}
	return row
}
