package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
)

const (
	maxAlertMuteReasonRunes     = 256
	maxAlertMuteDuration        = 30 * 24 * time.Hour
	maxAlertMuteDurationSec     = int(maxAlertMuteDuration / time.Second)
	maxSecurityWebhookBodyBytes = 16 << 10 // 16 KiB
	maxSecurityEventTypeLen     = 64
	maxSecurityTargetRunes      = 128
	maxSecurityUsernameRunes    = 64
	maxSecurityMessageRunes     = 512
	maxSecurityMetaEntries      = 16
	maxSecurityMetaKeyLen       = 64
	maxSecurityMetaValueRunes   = 256
)

type createAlertMuteRequest struct {
	RuleID      *int64       `json:"rule_id"`
	NodeID      *int64       `json:"node_id"`
	Preset      string       `json:"preset"`
	DurationSec *int         `json:"duration_sec"`
	Until       OptionalTime `json:"until"`
	Reason      string       `json:"reason"`
}

type securityWebhookEventRequest struct {
	EventType string            `json:"event_type"`
	Host      string            `json:"host"`
	Node      string            `json:"node"`
	Username  string            `json:"username"`
	RemoteIP  string            `json:"remote_ip"`
	Severity  string            `json:"severity"`
	Message   string            `json:"message"`
	Meta      OptionalStringMap `json:"meta"`
}

func (s *Server) routeAlertMutes(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListAlertMutes(w, r)
	case http.MethodPost:
		s.handleCreateAlertMute(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListAlertMutes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mutes, err := s.store.ListAlertMutes(ctx, true, s.now().UTC())
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	rules, err := s.store.ListAlertRules(ctx, false)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	ruleNames := make(map[int64]string, len(rules))
	for _, rule := range rules {
		ruleNames[rule.ID] = rule.Name
	}
	nodeNames := s.nodeNameMap(ctx)

	items := make([]AlertMuteDTO, 0, len(mutes))
	for _, m := range mutes {
		ruleName := ""
		if m.RuleID != nil {
			ruleName = ruleNames[*m.RuleID]
		}
		nodeName := ""
		if m.NodeID != nil {
			nodeName = nodeNames[*m.NodeID]
		}
		items = append(items, alertMuteToDTO(m, ruleName, nodeName))
	}
	writeList(w, items)
}

func (s *Server) handleCreateAlertMute(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createAlertMuteRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	reason, err := validateCreateAlertMuteInput(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	now := s.now().UTC()
	mode, mutedUntil, err := resolveAlertMuteSchedule(req, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	ruleName, nodeName, ok := s.resolveAlertMuteTargetNames(ctx, w, req.RuleID, req.NodeID)
	if !ok {
		return
	}

	mute := &store.AlertMute{
		RuleID:     cloneInt64Ptr(req.RuleID),
		NodeID:     cloneInt64Ptr(req.NodeID),
		Mode:       mode,
		MutedUntil: mutedUntil,
		Reason:     reason,
		CreatedBy:  ac.Admin.Username,
		CreatedAt:  now,
	}
	if err := s.store.CreateAlertMute(ctx, mute); err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	s.auditCreateAlertMute(ctx, ac.Admin.Username, req.Preset, mute)
	writeJSON(w, http.StatusCreated, alertMuteToDTO(*mute, ruleName, nodeName))
}

func validateCreateAlertMuteInput(req createAlertMuteRequest) (string, error) {
	if req.RuleID == nil && req.NodeID == nil {
		return "", errors.New("at least one of rule_id or node_id is required")
	}
	if req.RuleID != nil && *req.RuleID <= 0 {
		return "", errors.New("rule_id must be a positive integer")
	}
	if req.NodeID != nil && *req.NodeID <= 0 {
		return "", errors.New("node_id must be a positive integer")
	}
	if hasAnyControlChar(req.Reason) {
		return "", errors.New("reason contains control characters")
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxAlertMuteReasonRunes {
		return "", errors.New("reason must not exceed 256 characters")
	}
	return reason, nil
}

func (s *Server) resolveAlertMuteTargetNames(ctx context.Context, w http.ResponseWriter, ruleID, nodeID *int64) (string, string, bool) {
	var ruleName string
	if ruleID != nil {
		rule, err := s.store.GetAlertRuleByID(ctx, *ruleID)
		if err != nil {
			writeStoreError(w, err, "alert rule not found", "")
			return "", "", false
		}
		ruleName = rule.Name
	}

	var nodeName string
	if nodeID != nil {
		node, err := s.store.GetNodeByID(ctx, *nodeID)
		if err != nil {
			writeStoreError(w, err, "node not found", "")
			return "", "", false
		}
		nodeName = node.Name
	}
	return ruleName, nodeName, true
}

func (s *Server) auditCreateAlertMute(ctx context.Context, actor, preset string, mute *store.AlertMute) {
	auditMeta := map[string]any{
		"mode":   mute.Mode,
		"preset": strings.TrimSpace(preset),
	}
	if mute.RuleID != nil {
		auditMeta["rule_id"] = *mute.RuleID
	}
	if mute.NodeID != nil {
		auditMeta["node_id"] = *mute.NodeID
	}
	if mute.MutedUntil != nil {
		auditMeta["muted_until"] = mute.MutedUntil.UTC().Format(time.RFC3339)
	}
	_ = s.auth.Audit().Record(ctx, actor, "alert_mute.create", "alert_mute", strconv.FormatInt(mute.ID, 10), auditMeta)
}

func (s *Server) routeAlertMuteByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid alert mute id")
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}

	ctx := r.Context()
	mute, err := s.store.GetAlertMuteByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "alert mute not found", "")
		return
	}
	if err := s.store.DeleteAlertMute(ctx, id); err != nil {
		writeStoreError(w, err, "alert mute not found", "")
		return
	}
	if err := s.clearLegacyRuleWideMuteIfUnused(ctx, mute); err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "alert_mute.delete", "alert_mute", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) clearLegacyRuleWideMuteIfUnused(ctx context.Context, deleted *store.AlertMute) error {
	if deleted.RuleID == nil || deleted.NodeID != nil {
		return nil
	}
	remaining, err := s.store.ListAlertMutes(ctx, true, s.now().UTC())
	if err != nil {
		return err
	}
	for _, other := range remaining {
		if other.RuleID != nil && *other.RuleID == *deleted.RuleID && other.NodeID == nil {
			return nil
		}
	}
	if err := s.store.SetAlertRuleMute(ctx, *deleted.RuleID, nil); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

func (s *Server) routeSecurityWebhookStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	rateLimit := s.securityWebhook.RateLimitPerMin
	if rateLimit <= 0 {
		rateLimit = config.DefaultSecurityWebhookRateLimitPerMin
	}
	enabled := s.securityWebhook.Enabled && s.securityWebhook.Secret() != ""

	writeJSON(w, http.StatusOK, SecurityWebhookStatusDTO{
		Enabled:         enabled,
		EndpointPath:    "/api/v1/alerts/webhook/security",
		AuthHeader:      "Authorization: Bearer <token> or X-Waygate-Webhook-Token",
		RateLimitPerMin: rateLimit,
		MaxBodyBytes:    maxSecurityWebhookBodyBytes,
	})
}

func (s *Server) routeSecurityWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.authorizeSecurityWebhookRequest(w, r) {
		return
	}
	if requireJSONContentType(w, r) {
		return
	}

	var req securityWebhookEventRequest
	if err := decodeStrictJSONWithLimit(w, r, &req, false, maxSecurityWebhookBodyBytes); err != nil {
		handleDecodeErrorWithLimitMsg(w, err, "request body exceeds 16 KiB limit")
		return
	}

	parsed, err := validateSecurityWebhookEvent(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	s.ingestValidatedSecurityWebhook(w, r, parsed)
}

func (s *Server) authorizeSecurityWebhookRequest(w http.ResponseWriter, r *http.Request) bool {
	expectedSecret := s.securityWebhook.Secret()
	if !s.securityWebhook.Enabled || expectedSecret == "" {
		writeServiceUnavailable(w, "security webhook is disabled")
		return false
	}

	if allowed, retryAfter := s.webhookLimiter.Allow(s.clientIP(r)); !allowed {
		secs := int(math.Ceil(retryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many webhook requests")
		return false
	}

	token, ok := extractSecurityWebhookToken(r)
	if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(expectedSecret)) != 1 {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or missing webhook token")
		return false
	}
	return true
}

func (s *Server) ingestValidatedSecurityWebhook(w http.ResponseWriter, r *http.Request, parsed validatedSecurityWebhookEvent) {
	ctx := r.Context()
	nodeID, resolvedNodeName, err := s.lookupWebhookNode(ctx, parsed.node, parsed.host)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	now := s.now().UTC()
	muted, err := s.store.IsAlertMuted(ctx, nil, nodeID, now)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	metaBytes, err := json.Marshal(parsed.meta)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encode event metadata")
		return
	}

	resolvedAt := now
	ev := &store.AlertEvent{
		RuleID:     0,
		NodeID:     nodeID,
		Source:     store.AlertSourceWebhook,
		RuleName:   "security:" + parsed.eventType,
		Severity:   parsed.severity,
		State:      metrics.AlertStateResolved,
		Value:      1,
		Message:    parsed.message,
		MetaJSON:   string(metaBytes),
		FiredAt:    now,
		ResolvedAt: &resolvedAt,
	}
	if err := s.store.CreateAlertEvent(ctx, ev); err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	s.auditSecurityWebhookEvent(ctx, ev.ID, nodeID, muted, parsed)
	s.publishWebhookAlertTransition(ctx, ev, nodeID, resolvedNodeName, now)
	if !muted {
		s.notifySecurityWebhookEvent(ctx, ev, nodeID, resolvedNodeName, parsed)
	}

	writeJSON(w, http.StatusAccepted, SecurityWebhookEventResponse{
		OK:      true,
		EventID: ev.ID,
		Muted:   muted,
	})
}

func (s *Server) publishWebhookAlertTransition(ctx context.Context, ev *store.AlertEvent, nodeID *int64, resolvedNodeName string, now time.Time) {
	if s.sseHub == nil || s.sseHub.ClientCount() == 0 || ev == nil {
		return
	}
	activeCount := 0
	if firing, err := s.store.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000); err == nil {
		activeCount = len(firing)
	}
	nodeNames := map[int64]string{}
	if nodeID != nil && resolvedNodeName != "" {
		nodeNames[*nodeID] = resolvedNodeName
	}
	dto := alertEventToDTO(*ev, nil, nodeNames)
	s.sseHub.PublishAlertTransition(SSEAlertTransitionEvent{
		TS:                now.UTC().Unix(),
		ActiveAlertsCount: activeCount,
		Event:             dto,
	})
}

func (s *Server) auditSecurityWebhookEvent(ctx context.Context, eventID int64, nodeID *int64, muted bool, parsed validatedSecurityWebhookEvent) {
	auditMeta := map[string]any{
		"event_type": parsed.eventType,
		"severity":   parsed.severity,
		"muted":      muted,
	}
	if parsed.host != "" {
		auditMeta["host"] = parsed.host
	}
	if parsed.node != "" {
		auditMeta["node"] = parsed.node
	}
	if parsed.username != "" {
		auditMeta["username"] = parsed.username
	}
	if parsed.remoteIP != "" {
		auditMeta["remote_ip"] = parsed.remoteIP
	}
	if nodeID != nil {
		auditMeta["node_id"] = *nodeID
	}
	_ = s.auth.Audit().Record(ctx, "webhook:security", "security.webhook.event", "alert_event", strconv.FormatInt(eventID, 10), auditMeta)
}

func (s *Server) notifySecurityWebhookEvent(ctx context.Context, ev *store.AlertEvent, nodeID *int64, resolvedNodeName string, parsed validatedSecurityWebhookEvent) {
	if s.alertNotifier == nil {
		return
	}
	notifyNodeName := resolvedNodeName
	if notifyNodeName == "" {
		notifyNodeName = parsed.targetLabel()
	}
	if err := s.alertNotifier.SendAlert(ctx, metrics.AlertEvent{
		ID:         ev.ID,
		RuleID:     0,
		RuleName:   ev.RuleName,
		NodeID:     nodeID,
		NodeName:   notifyNodeName,
		State:      ev.State,
		Severity:   ev.Severity,
		Value:      ev.Value,
		Message:    ev.Message,
		FiredAt:    ev.FiredAt,
		ResolvedAt: ev.ResolvedAt,
	}); err != nil {
		slog.Warn("security webhook notification failed", "event_id", ev.ID, "error", err)
	}
}

func (s *Server) lookupWebhookNode(ctx context.Context, nodeName, host string) (*int64, string, error) {
	candidates := make([]string, 0, 2)
	if nodeName != "" {
		candidates = append(candidates, nodeName)
	}
	if host != "" && host != nodeName {
		candidates = append(candidates, host)
	}
	for _, candidate := range candidates {
		node, err := s.store.GetNodeByName(ctx, candidate)
		if err == nil && node != nil {
			id := node.ID
			return &id, node.Name, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, "", err
		}
	}
	return nil, "", nil
}

func resolveAlertMuteSchedule(req createAlertMuteRequest, now time.Time) (string, *time.Time, error) {
	preset := strings.TrimSpace(req.Preset)
	if preset == "custom" {
		return resolveCustomAlertMuteSchedule(req, now)
	}

	if req.DurationSec != nil || (req.Until.Set && req.Until.Value != nil) {
		return "", nil, errors.New("duration_sec and until are only permitted when preset is 'custom'")
	}

	fixedDurations := map[string]time.Duration{
		"15m": 15 * time.Minute,
		"1h":  time.Hour,
		"8h":  8 * time.Hour,
		"24h": 24 * time.Hour,
	}
	if preset == "until_resolved" {
		return store.AlertMuteModeUntilResolved, nil, nil
	}
	dur, ok := fixedDurations[preset]
	if !ok {
		return "", nil, errors.New("preset must be one of 15m, 1h, 8h, 24h, until_resolved, custom")
	}
	until := now.Add(dur)
	return store.AlertMuteModeDuration, &until, nil
}

func resolveCustomAlertMuteSchedule(req createAlertMuteRequest, now time.Time) (string, *time.Time, error) {
	hasDuration := req.DurationSec != nil
	hasUntil := req.Until.Set && req.Until.Value != nil
	if hasDuration == hasUntil {
		return "", nil, errors.New("custom preset requires exactly one of duration_sec or until")
	}
	if hasDuration {
		d := *req.DurationSec
		if d < 1 || d > maxAlertMuteDurationSec {
			return "", nil, fmt.Errorf("duration_sec must be between 1 and %d", maxAlertMuteDurationSec)
		}
		until := now.Add(time.Duration(d) * time.Second)
		return store.AlertMuteModeDuration, &until, nil
	}
	until := req.Until.Value.UTC()
	if !until.After(now) {
		return "", nil, errors.New("until must be strictly in the future")
	}
	if until.Sub(now) > maxAlertMuteDuration {
		return "", nil, errors.New("until must be at most 30 days in the future")
	}
	return store.AlertMuteModeDuration, &until, nil
}

func alertMuteToDTO(m store.AlertMute, ruleName, nodeName string) AlertMuteDTO {
	return AlertMuteDTO{
		ID:         m.ID,
		RuleID:     cloneInt64Ptr(m.RuleID),
		RuleName:   ruleName,
		NodeID:     cloneInt64Ptr(m.NodeID),
		NodeName:   nodeName,
		Mode:       m.Mode,
		MutedUntil: m.MutedUntil,
		Reason:     m.Reason,
		CreatedBy:  m.CreatedBy,
		CreatedAt:  m.CreatedAt,
	}
}

func extractSecurityWebhookToken(r *http.Request) (string, bool) {
	authVals := r.Header.Values("Authorization")
	if len(authVals) > 1 {
		return "", false
	}
	var bearerToken string
	if len(authVals) == 1 {
		rawAuth := strings.TrimSpace(authVals[0])
		if len(rawAuth) < len("bearer ") || !strings.EqualFold(rawAuth[:len("bearer ")], "bearer ") {
			return "", false
		}
		bearerToken = strings.TrimSpace(rawAuth[len("bearer "):])
		if bearerToken == "" {
			return "", false
		}
	}

	headerVals := r.Header.Values("X-Waygate-Webhook-Token")
	if len(headerVals) > 1 {
		return "", false
	}
	var headerToken string
	if len(headerVals) == 1 {
		headerToken = strings.TrimSpace(headerVals[0])
		if headerToken == "" {
			return "", false
		}
	}

	switch {
	case bearerToken != "" && headerToken != "":
		if subtle.ConstantTimeCompare([]byte(bearerToken), []byte(headerToken)) != 1 {
			return "", false
		}
		return bearerToken, true
	case bearerToken != "":
		return bearerToken, true
	case headerToken != "":
		return headerToken, true
	default:
		return "", false
	}
}

type validatedSecurityWebhookEvent struct {
	eventType string
	host      string
	node      string
	username  string
	remoteIP  string
	severity  string
	message   string
	meta      map[string]string
}

func (e validatedSecurityWebhookEvent) targetLabel() string {
	if e.node != "" {
		return e.node
	}
	return e.host
}

func validateSecurityWebhookEvent(req securityWebhookEventRequest) (validatedSecurityWebhookEvent, error) {
	eventType, err := validateSecurityEventType(req.EventType)
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	host, node, err := validateSecurityWebhookTarget(req.Host, req.Node)
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	username, err := validateSecurityBoundedField(req.Username, maxSecurityUsernameRunes, "username")
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	if isForbiddenMetaValue(username) {
		return validatedSecurityWebhookEvent{}, errors.New("username looks like a credential")
	}
	remoteIP, err := validateSecurityWebhookRemoteIP(req.RemoteIP)
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	severity, err := validateSecurityWebhookSeverity(req.Severity)
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	message, err := validateSecurityBoundedField(req.Message, maxSecurityMessageRunes, "message")
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}

	metaMap, err := sanitizeSecurityWebhookMeta(req.Meta.Value)
	if err != nil {
		return validatedSecurityWebhookEvent{}, err
	}
	populateSecurityWebhookMeta(metaMap, eventType, host, node, username, remoteIP)

	if message == "" {
		target := node
		if target == "" {
			target = host
		}
		message = fmt.Sprintf("security event %s on %s", eventType, target)
	}

	return validatedSecurityWebhookEvent{
		eventType: eventType,
		host:      host,
		node:      node,
		username:  username,
		remoteIP:  remoteIP,
		severity:  severity,
		message:   message,
		meta:      metaMap,
	}, nil
}

func validateSecurityEventType(raw string) (string, error) {
	if hasAnyControlChar(raw) {
		return "", errors.New("event_type contains control characters")
	}
	eventType := strings.TrimSpace(raw)
	if !isValidSecurityEventType(eventType) {
		return "", errors.New("event_type must be 1..64 ASCII [A-Za-z0-9._:-] characters")
	}
	return eventType, nil
}

func validateSecurityWebhookTarget(rawHost, rawNode string) (string, string, error) {
	if hasAnyControlChar(rawHost) || hasAnyControlChar(rawNode) {
		return "", "", errors.New("host and node must not contain control characters")
	}
	host := strings.TrimSpace(rawHost)
	node := strings.TrimSpace(rawNode)
	if host == "" && node == "" {
		return "", "", errors.New("at least one of host or node is required")
	}
	if utf8.RuneCountInString(host) > maxSecurityTargetRunes || utf8.RuneCountInString(node) > maxSecurityTargetRunes {
		return "", "", errors.New("host and node must not exceed 128 characters")
	}
	if isForbiddenMetaValue(host) {
		return "", "", errors.New("host looks like a credential")
	}
	if isForbiddenMetaValue(node) {
		return "", "", errors.New("node looks like a credential")
	}
	return host, node, nil
}

func validateSecurityBoundedField(raw string, maxRunes int, field string) (string, error) {
	if hasAnyControlChar(raw) {
		return "", fmt.Errorf("%s contains control characters", field)
	}
	val := strings.TrimSpace(raw)
	if utf8.RuneCountInString(val) > maxRunes {
		return "", fmt.Errorf("%s must not exceed %d characters", field, maxRunes)
	}
	return val, nil
}

func validateSecurityWebhookRemoteIP(raw string) (string, error) {
	if hasAnyControlChar(raw) {
		return "", errors.New("remote_ip contains control characters")
	}
	rawIP := strings.TrimSpace(raw)
	if rawIP == "" {
		return "", nil
	}
	addr, err := netip.ParseAddr(rawIP)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return "", errors.New("remote_ip must be a valid IPv4 or IPv6 address")
	}
	return addr.Unmap().String(), nil
}

func validateSecurityWebhookSeverity(raw string) (string, error) {
	if hasAnyControlChar(raw) {
		return "", errors.New("severity contains control characters")
	}
	severity := strings.TrimSpace(raw)
	if severity == "" {
		severity = metrics.SeverityWarning
	}
	if !metrics.IsValidSeverity(severity) {
		return "", errors.New("severity must be info, warning, or critical")
	}
	return severity, nil
}

func populateSecurityWebhookMeta(metaMap map[string]string, eventType, host, node, username, remoteIP string) {
	metaMap["event_type"] = eventType
	if host != "" {
		metaMap["host"] = host
	}
	if node != "" {
		metaMap["node"] = node
	}
	if username != "" {
		metaMap["username"] = username
	}
	if remoteIP != "" {
		metaMap["remote_ip"] = remoteIP
	}
}

func sanitizeSecurityWebhookMeta(raw map[string]string) (map[string]string, error) {
	if len(raw) > maxSecurityMetaEntries {
		return nil, fmt.Errorf("meta must contain at most %d entries", maxSecurityMetaEntries)
	}
	out := make(map[string]string, len(raw)+5)
	for k, v := range raw {
		if k != strings.TrimSpace(k) || hasAnyControlChar(k) {
			return nil, errors.New("meta contains invalid key")
		}
		cleanKey, err := validateSafeName(k, maxSecurityMetaKeyLen, "meta key")
		if err != nil {
			return nil, err
		}
		if isForbiddenMetaKey(cleanKey) {
			return nil, fmt.Errorf("meta key %q is not allowed", cleanKey)
		}
		if hasAnyControlChar(v) {
			return nil, fmt.Errorf("meta value for %q contains control characters", cleanKey)
		}
		trimmedVal := strings.TrimSpace(v)
		if utf8.RuneCountInString(trimmedVal) > maxSecurityMetaValueRunes {
			return nil, fmt.Errorf("meta value for %q exceeds %d characters", cleanKey, maxSecurityMetaValueRunes)
		}
		if isForbiddenMetaValue(trimmedVal) {
			return nil, fmt.Errorf("meta value for %q looks like a credential", cleanKey)
		}
		out[cleanKey] = trimmedVal
	}
	return out, nil
}

func isValidSecurityEventType(s string) bool {
	if len(s) == 0 || len(s) > maxSecurityEventTypeLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		isAllowedPunct := c == '.' || c == '_' || c == ':' || c == '-'
		if !isAlphaNum && !isAllowedPunct {
			return false
		}
	}
	return true
}

func hasAnyControlChar(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
