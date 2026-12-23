package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
)

type createAlertRuleRequest struct {
	Name        string       `json:"name"`
	Metric      string       `json:"metric"`
	Operator    string       `json:"operator"`
	Threshold   float64      `json:"threshold"`
	DurationSec int          `json:"duration_sec"`
	Severity    string       `json:"severity"`
	Enabled     *bool        `json:"enabled"`
	MutedUntil  OptionalTime `json:"muted_until"`
}

type patchAlertRuleRequest struct {
	Name        *string      `json:"name"`
	Metric      *string      `json:"metric"`
	Operator    *string      `json:"operator"`
	Threshold   *float64     `json:"threshold"`
	DurationSec *int         `json:"duration_sec"`
	Severity    *string      `json:"severity"`
	Enabled     *bool        `json:"enabled"`
	MutedUntil  OptionalTime `json:"muted_until"`
}

type runIPChecksRequest struct {
	NodeID int64 `json:"node_id"`
}

type createProviderRequest struct {
	Name   string            `json:"name"`
	Kind   string            `json:"kind"`
	Config map[string]string `json:"config"`
}

type patchProviderRequest struct {
	Name   *string           `json:"name"`
	Config OptionalStringMap `json:"config"`
}

type testProviderRequest struct {
	Kind       string            `json:"kind"`
	Config     OptionalStringMap `json:"config"`
	ProviderID *int64            `json:"provider_id"`
}

const providerConnectionTestTimeout = 10 * time.Second

func (s *Server) routeMetricsSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	ctx := r.Context()
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	users, err := s.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	firing, err := s.store.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	activeUsers := 0
	for _, u := range users {
		if u.Status == "active" {
			activeUsers++
		}
	}
	activeSubs := 0
	for _, subRec := range subs {
		if subRec.UserStatus == "active" && subRec.Status == "active" {
			activeSubs++
		}
	}

	now := s.now()
	nodeSummaries := make([]NodeMetricSummaryDTO, 0, len(nodes))
	for _, n := range nodes {
		nodeSummaries = append(nodeSummaries, s.buildNodeMetricSummaryDTO(ctx, n, now))
	}

	writeJSON(w, http.StatusOK, MetricsSummaryResponse{
		Nodes:               nodeSummaries,
		ActiveAlertsCount:   len(firing),
		TotalUsers:          len(users),
		ActiveUsers:         activeUsers,
		TotalSubscriptions:  len(subs),
		ActiveSubscriptions: activeSubs,
	})
}

func (s *Server) buildNodeMetricSummaryDTO(ctx context.Context, n store.Node, now time.Time) NodeMetricSummaryDTO {
	dto := NodeMetricSummaryDTO{
		NodeID:          n.ID,
		Name:            n.Name,
		Enabled:         n.Enabled,
		LastSeenAt:      n.LastSeenAt,
		LastXrayVersion: n.LastXrayVersion,
		LastError:       n.LastError,
	}
	if latest, ok := s.latestMetricSample(ctx, n.ID, now); ok {
		dto.XrayUp = latest.XrayUp
		dto.ActiveUsers = latest.ActiveUsers
		dto.CPUPct = latest.CPUPct
		dto.MemUsedBytes = latest.MemUsedBytes
		dto.MemTotalBytes = latest.MemTotalBytes
		dto.NetRxBps = latest.NetRxBps
		dto.NetTxBps = latest.NetTxBps
		dto.DiskUsedPct = latest.DiskUsedPct
		dto.Load1 = latest.Load1
	}
	if s.latestNodeSnapshot != nil {
		if snap, ok := s.latestNodeSnapshot(n.ID); ok {
			dto.TransitDegraded = snap.TransitDegraded
			dto.TransitDetail = snap.TransitDetail
		}
	}
	return dto
}

type latestMetricSampleGetter interface {
	GetLatestMetricSample(ctx context.Context, nodeID int64) (*store.MetricSample, error)
}

type metricSampleLister interface {
	ListMetricSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]store.MetricSample, error)
}

func (s *Server) latestMetricSample(ctx context.Context, nodeID int64, now time.Time) (store.MetricSample, bool) {
	source := any(s.store)
	if s.latestMetricOverride != nil {
		source = s.latestMetricOverride
	}
	return fetchLatestMetricSample(ctx, source, nodeID, now)
}

func fetchLatestMetricSample(ctx context.Context, source any, nodeID int64, now time.Time) (store.MetricSample, bool) {
	if getter, ok := source.(latestMetricSampleGetter); ok {
		sample, err := getter.GetLatestMetricSample(ctx, nodeID)
		if err != nil || sample == nil {
			return store.MetricSample{}, false
		}
		return *sample, true
	}
	lister, ok := source.(metricSampleLister)
	if !ok {
		return store.MetricSample{}, false
	}
	toTS := now.Unix() + 60
	for _, lookback := range []time.Duration{time.Hour, 24 * time.Hour, 15 * 24 * time.Hour} {
		fromTS := now.Add(-lookback).Unix()
		if fromTS < 0 {
			fromTS = 0
		}
		samples, err := lister.ListMetricSamples(ctx, nodeID, fromTS, toTS)
		if err == nil && len(samples) > 0 {
			return samples[len(samples)-1], true
		}
	}
	return store.MetricSample{}, false
}

func (s *Server) routeMetricsTimeseries(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	nodeID, err := parsePositiveID(r.URL.Query().Get("node_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "node_id query parameter is required")
		return
	}
	if _, err := s.store.GetNodeByID(r.Context(), nodeID); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}

	rangeRaw := strings.TrimSpace(r.URL.Query().Get("range"))
	if rangeRaw == "" {
		rangeRaw = string(metrics.Range1h)
	}
	rng, err := metrics.ParseTimeseriesRange(rangeRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "range must be one of 1h, 6h, 24h, 7d")
		return
	}
	dur, _ := rng.Duration()
	bucketSec, _ := rng.BucketSeconds()

	now := s.now()
	toTS := now.Unix()
	fromTS := now.Add(-dur).Unix()
	if fromTS < 0 {
		fromTS = 0
	}

	buckets, err := s.store.QueryAggregatedMetrics(r.Context(), nodeID, fromTS, toTS, bucketSec)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	points := make([]MetricPointDTO, 0, len(buckets))
	for _, b := range buckets {
		points = append(points, MetricPointDTO{
			TS:            b.BucketTS,
			CPUPct:        b.AvgCPUPct,
			MemUsedBytes:  b.AvgMemUsedBytes,
			MemTotalBytes: b.MaxMemTotalBytes,
			NetRxBps:      b.AvgNetRxBps,
			NetTxBps:      b.AvgNetTxBps,
			DiskUsedPct:   b.AvgDiskUsedPct,
			Load1:         b.AvgLoad1,
			XrayUpRatio:   b.XrayUpRatio,
			ActiveUsers:   b.MaxActiveUsers,
		})
	}

	writeJSON(w, http.StatusOK, MetricsTimeseriesResponse{
		NodeID: nodeID,
		Range:  string(rng),
		Points: points,
	})
}

func activeRuleMutedUntil(mutedUntil *time.Time, now time.Time) *time.Time {
	if mutedUntil == nil || !now.Before(*mutedUntil) {
		return nil
	}
	ts := mutedUntil.UTC()
	return &ts
}

func (s *Server) routeAlertRules(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rules, err := s.store.ListAlertRules(r.Context(), false)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		now := s.now().UTC()
		items := make([]AlertRuleDTO, 0, len(rules))
		for _, rule := range rules {
			rule.MutedUntil = activeRuleMutedUntil(rule.MutedUntil, now)
			items = append(items, alertRuleToDTO(rule))
		}
		writeList(w, items)
	case http.MethodPost:
		s.handleCreateAlertRule(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleCreateAlertRule(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createAlertRuleRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	severity := strings.TrimSpace(req.Severity)
	if severity == "" {
		severity = metrics.SeverityWarning
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rule := &store.AlertRule{
		Name:        strings.TrimSpace(req.Name),
		Metric:      strings.TrimSpace(req.Metric),
		Operator:    strings.TrimSpace(req.Operator),
		Threshold:   req.Threshold,
		DurationSec: req.DurationSec,
		Severity:    severity,
		Enabled:     enabled,
		MutedUntil:  req.MutedUntil.Value,
	}
	if err := validateAlertRuleModel(rule); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	if err := s.store.CreateAlertRule(r.Context(), rule); err != nil {
		writeStoreError(w, err, "", "alert rule with this name already exists")
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.create", "alert_rule", strconv.FormatInt(rule.ID, 10), map[string]any{
		"name":     rule.Name,
		"metric":   rule.Metric,
		"severity": rule.Severity,
	})
	rule.MutedUntil = activeRuleMutedUntil(rule.MutedUntil, s.now().UTC())
	writeJSON(w, http.StatusCreated, alertRuleToDTO(*rule))
}

func (s *Server) routeAlertRuleByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid alert rule id")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handlePatchAlertRule(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteAlertRule(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handlePatchAlertRule(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchAlertRuleRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	rule, err := s.store.GetAlertRuleByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "alert rule not found", "")
		return
	}
	applyTrimmedString(&rule.Name, req.Name)
	applyTrimmedString(&rule.Metric, req.Metric)
	applyTrimmedString(&rule.Operator, req.Operator)
	applyTrimmedString(&rule.Severity, req.Severity)
	applyPtrValue(&rule.Threshold, req.Threshold)
	applyPtrValue(&rule.DurationSec, req.DurationSec)
	applyPtrValue(&rule.Enabled, req.Enabled)
	if req.MutedUntil.Set {
		rule.MutedUntil = req.MutedUntil.Value
	}
	if err := validateAlertRuleModel(rule); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateAlertRuleWithMute(r.Context(), rule, req.MutedUntil.Set, req.MutedUntil.Value); err != nil {
		writeStoreError(w, err, "alert rule not found", "alert rule with this name already exists")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.update", "alert_rule", strconv.FormatInt(rule.ID, 10), map[string]any{
		"name":    rule.Name,
		"enabled": rule.Enabled,
	})
	rule.MutedUntil = activeRuleMutedUntil(rule.MutedUntil, s.now().UTC())
	writeJSON(w, http.StatusOK, alertRuleToDTO(*rule))
}

func (s *Server) handleDeleteAlertRule(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	rule, err := s.store.GetAlertRuleByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "alert rule not found", "")
		return
	}
	if rule.IsBuiltin {
		writeError(w, http.StatusConflict, "conflict", "built-in alert rules cannot be deleted; disable them instead")
		return
	}
	if err := s.store.DeleteAlertRule(r.Context(), id); err != nil {
		writeStoreError(w, err, "alert rule not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.delete", "alert_rule", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeAlertEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if state != "" && state != metrics.AlertStateFiring && state != metrics.AlertStateResolved {
		writeError(w, http.StatusBadRequest, "bad_request", "state must be 'firing' or 'resolved'")
		return
	}
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	if source != "" && source != store.AlertSourceRule && source != store.AlertSourceWebhook {
		writeError(w, http.StatusBadRequest, "bad_request", "source must be 'rule' or 'webhook'")
		return
	}
	limit, err := parseClampedLimit(r.URL.Query().Get("limit"), 100, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	events, err := s.store.ListAlertEventsFiltered(ctx, state, source, limit)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	rules, _ := s.store.ListAlertRules(ctx, false)
	ruleByID := make(map[int64]store.AlertRule, len(rules))
	for _, rule := range rules {
		ruleByID[rule.ID] = rule
	}
	nodeNames := s.nodeNameMap(ctx)

	items := make([]AlertEventDTO, 0, len(events))
	for _, ev := range events {
		items = append(items, alertEventToDTO(ev, ruleByID, nodeNames))
	}
	writeList(w, items)
}

func alertEventToDTO(ev store.AlertEvent, ruleByID map[int64]store.AlertRule, nodeNames map[int64]string) AlertEventDTO {
	var ruleIDPtr *int64
	ruleName := ev.RuleName
	severity := ev.Severity
	if ev.RuleID > 0 {
		id := ev.RuleID
		ruleIDPtr = &id
		if rule, ok := ruleByID[ev.RuleID]; ok {
			if ruleName == "" {
				ruleName = rule.Name
			}
			if severity == "" {
				severity = rule.Severity
			}
		}
	}
	if severity == "" {
		severity = metrics.SeverityWarning
	}
	evSource := ev.Source
	if evSource == "" {
		evSource = store.AlertSourceRule
	}
	nodeName := ""
	if ev.NodeID != nil {
		nodeName = nodeNames[*ev.NodeID]
	}
	return AlertEventDTO{
		ID:         ev.ID,
		RuleID:     ruleIDPtr,
		RuleName:   ruleName,
		NodeID:     ev.NodeID,
		NodeName:   nodeName,
		Source:     evSource,
		State:      ev.State,
		Severity:   severity,
		Value:      ev.Value,
		Message:    ev.Message,
		Meta:       parseAlertMetaOrEmpty(ev.MetaJSON),
		FiredAt:    ev.FiredAt,
		ResolvedAt: ev.ResolvedAt,
	}
}

func parseAlertMetaOrEmpty(raw string) map[string]string {
	out := map[string]string{}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return out
	}
	var stringMap map[string]string
	if err := json.Unmarshal([]byte(trimmed), &stringMap); err == nil {
		if stringMap != nil {
			return stringMap
		}
		return out
	}
	var anyMap map[string]any
	if err := json.Unmarshal([]byte(trimmed), &anyMap); err != nil {
		return out
	}
	for k, v := range anyMap {
		if v == nil {
			continue
		}
		if str, ok := v.(string); ok {
			out[k] = str
		} else {
			out[k] = fmt.Sprint(v)
		}
	}
	return out
}

func (s *Server) routeIPChecks(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	limit, err := parseClampedLimit(r.URL.Query().Get("limit"), 100, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	nodeNames := s.nodeNameMap(ctx)

	var checks []store.IPCheck
	if rawNodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); rawNodeID != "" {
		nodeID, err := parsePositiveID(rawNodeID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid node_id")
			return
		}
		checks, err = s.store.ListIPChecks(ctx, nodeID, limit)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
	} else {
		checks, err = s.store.ListAllIPChecks(ctx, limit)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
	}

	items := make([]IPCheckDTO, 0, len(checks))
	for _, c := range checks {
		items = append(items, ipCheckToDTO(c, nodeNames))
	}
	writeList(w, items)
}

func (s *Server) routeIPChecksRun(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}

	var req runIPChecksRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if req.NodeID < 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "node_id must be >= 0")
		return
	}
	ctx := r.Context()
	if req.NodeID > 0 {
		if _, err := s.store.GetNodeByID(ctx, req.NodeID); err != nil {
			writeStoreError(w, err, "node not found", "")
			return
		}
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP monitoring service is not configured")
		return
	}

	results, err := s.ip.RunChecks(ctx, req.NodeID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ip_check_failed", "failed to run IP checks")
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "ip.checks.run", "ip_check", strconv.FormatInt(req.NodeID, 10), map[string]any{
		"count": len(results),
	})

	nodeNames := s.nodeNameMap(ctx)
	items := make([]IPCheckDTO, 0, len(results))
	for _, c := range results {
		items = append(items, ipCheckToDTO(c, nodeNames))
	}
	writeList(w, items)
}

func (s *Server) routeProvidersCatalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	if category != "" && category != "dns" {
		writeError(w, http.StatusBadRequest, "bad_request", "category must be 'dns'")
		return
	}
	descriptors := s.catalog.ListDescriptors()
	items := make([]ProviderDescriptorDTO, 0, len(descriptors))
	for _, d := range descriptors {
		if category != "" && string(d.Category) != category {
			continue
		}
		items = append(items, s.enrichProviderDescriptorDTO(d))
	}
	writeList(w, items)
}

func (s *Server) enrichProviderDescriptorDTO(d ipmgmt.ProviderDescriptor) ProviderDescriptorDTO {
	dto := providerDescriptorToDTO(d)
	if len(s.allowedCustomAPIOrigins) == 0 {
		return dto
	}
	for i := range dto.Fields {
		if dto.Fields[i].Key != "base_url" {
			continue
		}
		defaultURL := strings.TrimRight(strings.TrimSpace(dto.Fields[i].Placeholder), "/")
		pathSuffix := ""
		if defaultURL != "" {
			if u, err := url.Parse(defaultURL); err == nil {
				pathSuffix = strings.TrimRight(u.Path, "/")
			}
		}
		options := make([]string, 0, len(s.allowedCustomAPIOrigins)+1)
		seen := make(map[string]struct{}, len(s.allowedCustomAPIOrigins)+1)
		if defaultURL != "" {
			options = append(options, defaultURL)
			seen[strings.ToLower(defaultURL)] = struct{}{}
		}
		for _, origin := range s.allowedCustomAPIOrigins {
			opt := strings.TrimRight(origin, "/") + pathSuffix
			key := strings.ToLower(opt)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			options = append(options, opt)
		}
		dto.Fields[i].Type = string(ipmgmt.FieldTypeSelect)
		dto.Fields[i].Options = options
	}
	return dto
}

func (s *Server) validateProviderBaseURLAllowed(desc ipmgmt.ProviderDescriptor, existingBaseURL, nextBaseURL string) error {
	trimmedNext := strings.TrimSpace(nextBaseURL)
	if trimmedNext == "" {
		return nil
	}
	if _, err := ipmgmt.ValidateBaseURL(trimmedNext, false); err != nil {
		return errors.New(formatProviderConfigError(&desc, map[string]string{"base_url": trimmedNext}, err))
	}
	defURL := defaultProviderBaseURL(desc)
	if defURL != "" && canonicalComparableBaseURL(trimmedNext, defURL) == canonicalComparableBaseURL(defURL, defURL) {
		return nil
	}
	if strings.TrimSpace(existingBaseURL) != "" &&
		canonicalComparableBaseURL(trimmedNext, defURL) == canonicalComparableBaseURL(existingBaseURL, defURL) {
		return nil
	}
	origin, err := config.ExtractHTTPSOrigin(trimmedNext)
	if err != nil {
		return fmt.Errorf("invalid base_url: %w", err)
	}
	if defURL != "" {
		if defOrigin, defErr := config.ExtractHTTPSOrigin(defURL); defErr == nil && origin == defOrigin {
			return nil
		}
	}
	if _, allowed := s.allowedCustomAPIOriginSet[origin]; allowed {
		return nil
	}
	return errors.New("base_url origin is not in allowed_custom_api_origins")
}

func customProviderBaseURLForAudit(desc ipmgmt.ProviderDescriptor, cfg map[string]string) string {
	raw := strings.TrimSpace(cfg["base_url"])
	if raw == "" {
		return ""
	}
	defURL := defaultProviderBaseURL(desc)
	if defURL != "" && canonicalComparableBaseURL(raw, defURL) == canonicalComparableBaseURL(defURL, defURL) {
		return ""
	}
	return raw
}

func (s *Server) routeProviders(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
		if category != "" && category != "dns" {
			writeError(w, http.StatusBadRequest, "bad_request", "category must be 'dns'")
			return
		}
		providers, err := s.store.ListProviders(r.Context())
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		items := make([]ProviderDTO, 0, len(providers))
		for _, p := range providers {
			dto := providerToDTO(p, s.cipher, s.catalog)
			if category != "" && dto.Category != category {
				continue
			}
			items = append(items, dto)
		}
		writeList(w, items)
	case http.MethodPost:
		s.handleCreateProvider(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func cleanProviderConfigMap(raw map[string]string) (map[string]string, error) {
	if len(raw) > 32 {
		return nil, errors.New("too many provider config keys")
	}
	cleanCfg := make(map[string]string, len(raw))
	for k, v := range raw {
		ck, err := validateSafeName(k, 64, "config key")
		if err != nil {
			return nil, err
		}
		if _, dup := cleanCfg[ck]; dup {
			return nil, errors.New("duplicate provider config key")
		}
		if len(v) > 4096 || strings.ContainsRune(v, '\x00') {
			return nil, errors.New("invalid provider config value")
		}
		cleanCfg[ck] = v
	}
	return cleanCfg, nil
}

func sortedProviderConfigKeys(cfg map[string]string) []string {
	keys := make([]string, 0, len(cfg))
	for k := range cfg {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *Server) validateProviderInstance(ctx context.Context, desc *ipmgmt.ProviderDescriptor, kind string, cleanCfg map[string]string) error {
	var err error
	if s.providerResolver != nil {
		_, err = s.providerResolver.ResolveProviderConfig(ctx, kind, cleanCfg)
	} else {
		_, err = s.catalog.NewProvider(kind, cleanCfg)
	}
	if err != nil {
		return errors.New(formatProviderConfigError(desc, cleanCfg, err))
	}
	return nil
}

func formatProviderConfigError(desc *ipmgmt.ProviderDescriptor, cfg map[string]string, err error) string {
	if err == nil {
		return "invalid provider configuration"
	}
	secrets := collectProviderTestSecrets(desc, cfg)
	detail := sanitizeProviderTestText(err.Error(), 256, secrets...)
	detail = strings.TrimSpace(strings.TrimPrefix(detail, ipmgmt.ErrInvalidConfig.Error()+":"))
	if detail == "" || containsInternalPathFragment(detail) {
		return "invalid provider configuration"
	}
	if strings.HasPrefix(strings.ToLower(detail), "invalid provider configuration") {
		return detail
	}
	return "invalid provider configuration: " + detail
}

func containsInternalPathFragment(s string) bool {
	lower := strings.ToLower(s)
	for _, frag := range []string{"/etc/", "/var/", "/tmp/", "/usr/", "/home/", "/users/", "/private/", `c:\`} {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func (s *Server) validateAndCleanProviderConfig(ctx context.Context, desc ipmgmt.ProviderDescriptor, kind string, raw map[string]string) (map[string]string, []string, error) {
	cleaned, err := cleanProviderConfigMap(raw)
	if err != nil {
		return nil, nil, err
	}
	cleanCfg := normalizeNewProviderConfig(desc, cleaned)
	if err := s.validateProviderBaseURLAllowed(desc, "", cleanCfg["base_url"]); err != nil {
		return nil, nil, err
	}
	// Fail-closed validation of provider kind, keys, URLs, tokens, and IDs via catalog/resolver.
	if err := s.validateProviderInstance(ctx, &desc, kind, cleanCfg); err != nil {
		return nil, nil, err
	}
	return cleanCfg, sortedProviderConfigKeys(cleanCfg), nil
}

func providerSecretFieldKeys(desc ipmgmt.ProviderDescriptor) map[string]bool {
	secretKeys := make(map[string]bool)
	for _, f := range desc.Fields {
		if f.Secret || f.Type == ipmgmt.FieldTypePassword {
			secretKeys[f.Key] = true
		}
	}
	return secretKeys
}

func providerFieldKeySet(desc ipmgmt.ProviderDescriptor) map[string]bool {
	known := make(map[string]bool, len(desc.Fields))
	for _, f := range desc.Fields {
		known[f.Key] = true
	}
	return known
}

func normalizeNewProviderConfig(desc ipmgmt.ProviderDescriptor, cleaned map[string]string) map[string]string {
	knownFields := providerFieldKeySet(desc)
	out := make(map[string]string, len(cleaned))
	for k, v := range cleaned {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			if !knownFields[k] {
				out[k] = ""
			}
			continue
		}
		out[k] = trimmed
	}
	return out
}

func defaultProviderBaseURL(desc ipmgmt.ProviderDescriptor) string {
	for _, f := range desc.Fields {
		if f.Key == "base_url" {
			return strings.TrimSpace(f.Placeholder)
		}
	}
	return ""
}

func canonicalComparableBaseURL(raw, defaultURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		trimmed = strings.TrimRight(strings.TrimSpace(defaultURL), "/")
	}
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return trimmed
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func mergeProviderConfig(desc ipmgmt.ProviderDescriptor, existing, incoming map[string]string) (map[string]string, error) {
	secretKeys := providerSecretFieldKeys(desc)
	knownFields := providerFieldKeySet(desc)
	merged := make(map[string]string, len(existing)+len(incoming))
	for k, v := range existing {
		if strings.TrimSpace(v) != "" {
			merged[k] = v
		}
	}
	for k, v := range incoming {
		trimmed := strings.TrimSpace(v)
		if secretKeys[k] {
			if trimmed != "" {
				merged[k] = trimmed
			}
			continue
		}
		if trimmed == "" {
			if _, existed := existing[k]; existed || knownFields[k] {
				delete(merged, k)
			} else {
				merged[k] = ""
			}
			continue
		}
		merged[k] = trimmed
	}

	defBaseURL := defaultProviderBaseURL(desc)
	oldBaseURL := canonicalComparableBaseURL(existing["base_url"], defBaseURL)
	newBaseURL := canonicalComparableBaseURL(merged["base_url"], defBaseURL)
	if oldBaseURL != newBaseURL {
		for k := range secretKeys {
			if strings.TrimSpace(incoming[k]) == "" && (strings.TrimSpace(existing[k]) != "" || providerFieldIsRequired(desc, k)) {
				return nil, fmt.Errorf("changing base_url requires resupplying %s", k)
			}
		}
	}
	return merged, nil
}

func providerFieldIsRequired(desc ipmgmt.ProviderDescriptor, key string) bool {
	for _, f := range desc.Fields {
		if f.Key == key {
			return f.Required
		}
	}
	return false
}

func (s *Server) decryptStoredProviderConfig(w http.ResponseWriter, p store.Provider) (map[string]string, bool) {
	cfg := map[string]string{}
	if p.ConfigEnc == "" {
		return cfg, true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for provider credentials")
		return nil, false
	}
	plain, err := crypto.DecryptField(s.cipher, p.ConfigEnc, store.AADProviderConfig(p.ID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to decrypt provider config")
		return nil, false
	}
	buf := []byte(plain)
	uErr := json.Unmarshal(buf, &cfg)
	crypto.SecureZero(buf)
	if uErr != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to decode provider config")
		return nil, false
	}
	return cfg, true
}

func appendProviderSecretVariants(secrets []string, raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return secrets
	}
	secrets = append(secrets, raw)
	if trimmed != raw {
		secrets = append(secrets, trimmed)
	}
	return secrets
}

func collectProviderTestSecrets(desc *ipmgmt.ProviderDescriptor, cfg map[string]string) []string {
	var secretKeys map[string]bool
	var knownFields map[string]bool
	if desc != nil {
		secretKeys = providerSecretFieldKeys(*desc)
		knownFields = providerFieldKeySet(*desc)
	}
	secrets := make([]string, 0, len(cfg)*2)
	for k, v := range cfg {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if secretKeys != nil && secretKeys[k] {
			secrets = appendProviderSecretVariants(secrets, v)
			continue
		}
		if knownFields != nil && knownFields[k] {
			continue
		}
		if isSensitiveProviderKeyName(k) {
			secrets = appendProviderSecretVariants(secrets, v)
		}
	}
	return secrets
}

func isSensitiveProviderKeyName(key string) bool {
	lowerKey := strings.ToLower(key)
	if lowerKey == "auth_scheme" || lowerKey == "auth_login" {
		return false
	}
	for _, frag := range []string{"token", "secret", "password", "key", "auth"} {
		if strings.Contains(lowerKey, frag) {
			return true
		}
	}
	return false
}

func isTokenWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '-'
}

func redactShortSecretBounded(text, secret string) string {
	var b strings.Builder
	b.Grow(len(text))
	pos := 0
	for pos < len(text) {
		idx := strings.Index(text[pos:], secret)
		if idx < 0 {
			b.WriteString(text[pos:])
			break
		}
		matchStart := pos + idx
		matchEnd := matchStart + len(secret)
		leftOK := matchStart == 0 || !isTokenWordByte(text[matchStart-1])
		rightOK := matchEnd == len(text) || !isTokenWordByte(text[matchEnd])
		if leftOK && rightOK {
			b.WriteString(text[pos:matchStart])
			b.WriteString("[REDACTED]")
			pos = matchEnd
		} else {
			b.WriteString(text[pos : matchStart+1])
			pos = matchStart + 1
		}
	}
	return b.String()
}

func collectRedactionPatterns(secrets []string) []string {
	seen := make(map[string]struct{}, len(secrets)*2)
	patterns := make([]string, 0, len(secrets)*2)
	for _, sec := range secrets {
		if sec == "" {
			continue
		}
		if _, ok := seen[sec]; !ok {
			seen[sec] = struct{}{}
			patterns = append(patterns, sec)
		}
		if esc := url.QueryEscape(sec); esc != sec && esc != "" {
			if _, ok := seen[esc]; !ok {
				seen[esc] = struct{}{}
				patterns = append(patterns, esc)
			}
		}
	}
	sort.Slice(patterns, func(i, j int) bool {
		if len(patterns[i]) != len(patterns[j]) {
			return len(patterns[i]) > len(patterns[j])
		}
		return patterns[i] < patterns[j]
	})
	return patterns
}

func sanitizeProviderTestText(raw string, maxRunes int, secrets ...string) string {
	out := raw
	for _, sec := range collectRedactionPatterns(secrets) {
		if len(sec) < 4 {
			out = redactShortSecretBounded(out, sec)
			continue
		}
		out = strings.ReplaceAll(out, sec, "[REDACTED]")
	}
	var b strings.Builder
	b.Grow(len(out))
	for _, r := range out {
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	if maxRunes > 0 {
		runes := []rune(clean)
		if len(runes) > maxRunes {
			clean = string(runes[:maxRunes]) + "..."
		}
	}
	return clean
}

func executeProviderConnectionTest(ctx context.Context, prov ipmgmt.Provider, secrets []string) (ProviderTestResponse, bool) {
	tester, ok := prov.(ipmgmt.ConnectionTester)
	if !ok {
		return ProviderTestResponse{}, false
	}
	res, err := tester.TestConnection(ctx)
	detail := sanitizeProviderTestText(res.Detail, 256, secrets...)
	hint := sanitizeProviderTestText(res.AccountHint, 128, secrets...)
	okFlag := res.OK
	if err != nil {
		okFlag = false
		if detail == "" {
			detail = sanitizeProviderTestText(err.Error(), 256, secrets...)
		}
	}
	if !okFlag && containsInternalPathFragment(detail) {
		detail = ""
	}
	if detail == "" {
		if okFlag {
			detail = "connection test succeeded"
		} else {
			detail = "connection test failed"
		}
	}
	if !okFlag {
		hint = ""
	}
	return ProviderTestResponse{
		OK:          okFlag,
		LatencyMs:   max(res.LatencyMs, 0),
		Detail:      detail,
		AccountHint: hint,
	}, true
}

func (s *Server) encryptProviderConfigForRow(w http.ResponseWriter, providerID int64, cleanCfg map[string]string) (string, bool) {
	if len(cleanCfg) == 0 {
		return "", true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for provider credentials")
		return "", false
	}
	rawCfg, err := json.Marshal(cleanCfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encode provider config")
		return "", false
	}
	enc, err := crypto.EncryptField(s.cipher, string(rawCfg), store.AADProviderConfig(providerID))
	crypto.SecureZero(rawCfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt provider config")
		return "", false
	}
	return enc, true
}

func (s *Server) prepareProviderSealFn(w http.ResponseWriter, cleanCfg map[string]string) (func(int64) (string, error), func(), bool) {
	if len(cleanCfg) == 0 {
		return nil, func() {}, true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for provider credentials")
		return nil, func() {}, false
	}
	rawCfg, err := json.Marshal(cleanCfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encode provider config")
		return nil, func() {}, false
	}
	cleanup := func() { crypto.SecureZero(rawCfg) }
	sealFn := func(providerID int64) (string, error) {
		return crypto.EncryptField(s.cipher, string(rawCfg), store.AADProviderConfig(providerID))
	}
	return sealFn, cleanup, true
}

const maxAutoProviderNameAttempts = 8

func nextProviderSequenceStart(existing []store.Provider, kind string) int {
	prefix := strings.ToLower(kind) + "-"
	maxSeq := 0
	for _, p := range existing {
		lower := strings.ToLower(strings.TrimSpace(p.Name))
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		suffix := strings.TrimPrefix(lower, prefix)
		n, err := strconv.Atoi(suffix)
		if err != nil || n <= 0 || strconv.Itoa(n) != suffix {
			continue
		}
		if n > maxSeq {
			maxSeq = n
		}
	}
	return maxSeq + 1
}

func (s *Server) createProviderWithSequenceName(ctx context.Context, p *store.Provider, sealFn func(int64) (string, error)) error {
	existing, err := s.store.ListProviders(ctx)
	if err != nil {
		return err
	}
	seq := nextProviderSequenceStart(existing, p.Kind)
	for attempt := range maxAutoProviderNameAttempts {
		p.Name = fmt.Sprintf("%s-%d", p.Kind, seq+attempt)
		err = s.store.CreateProviderWithSeal(ctx, p, sealFn)
		if err == nil || !errors.Is(err, store.ErrConflict) {
			return err
		}
	}
	return err
}

func (s *Server) handleCreateProvider(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if !s.requireStepUp(w, ac) {
		return
	}
	var req createProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	desc, ok := s.catalog.GetDescriptor(kind)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported provider kind")
		return
	}

	autoName := strings.TrimSpace(req.Name) == ""
	var name string
	if !autoName {
		var nameErr error
		name, nameErr = validateSafeName(req.Name, 64, "name")
		if nameErr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", nameErr.Error())
			return
		}
	}

	cleanCfg, configuredKeys, err := s.validateAndCleanProviderConfig(r.Context(), desc, kind, req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	sealFn, zeroRaw, ok := s.prepareProviderSealFn(w, cleanCfg)
	if !ok {
		return
	}
	defer zeroRaw()

	p := &store.Provider{
		Name:     name,
		Kind:     kind,
		Category: string(desc.Category),
	}
	var createErr error
	if autoName {
		createErr = s.createProviderWithSequenceName(r.Context(), p, sealFn)
	} else {
		createErr = s.store.CreateProviderWithSeal(r.Context(), p, sealFn)
	}
	if createErr != nil {
		writeStoreError(w, createErr, "", "provider with this name already exists")
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "provider.create", "provider", strconv.FormatInt(p.ID, 10), map[string]any{
		"name":            p.Name,
		"kind":            p.Kind,
		"category":        p.Category,
		"configured_keys": configuredKeys,
	})
	writeJSON(w, http.StatusCreated, ProviderDTO{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		Category:       p.Category,
		ConfiguredKeys: configuredKeys,
		PublicConfig:   extractProviderPublicConfig(cleanCfg, s.catalog, p.Kind),
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
	})
}

func (s *Server) routeProviderByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider id")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handlePatchProvider(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteProvider(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handlePatchProvider(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if !s.requireStepUp(w, ac) {
		return
	}
	var req patchProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if req.Name == nil && !req.Config.Set {
		writeError(w, http.StatusBadRequest, "bad_request", "at least one field must be provided")
		return
	}

	ctx := r.Context()
	existing, err := s.store.GetProviderByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}

	updated := *existing
	if req.Name != nil {
		name, nameErr := validateSafeName(*req.Name, 64, "name")
		if nameErr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", nameErr.Error())
			return
		}
		updated.Name = name
	}

	var updatedDTO *ProviderDTO
	if req.Config.Set {
		dto, encCfg, configChanged, ok := s.preparePatchedProviderConfig(w, r, *existing, req.Config.Value)
		if !ok {
			return
		}
		updated.ConfigEnc = encCfg
		if configChanged {
			updated.LastTestOK = nil
			updated.LastTestAt = nil
			updated.LastTestDetail = ""
		}
		updatedDTO = &dto
	}

	if err := s.store.UpdateProvider(ctx, &updated); err != nil {
		writeStoreError(w, err, "provider not found", "provider with this name already exists")
		return
	}

	var respDTO ProviderDTO
	if updatedDTO != nil {
		respDTO = *updatedDTO
		respDTO.ID = updated.ID
		respDTO.Name = updated.Name
		respDTO.LastTestOK = updated.LastTestOK
		respDTO.LastTestAt = updated.LastTestAt
		respDTO.LastTestDetail = updated.LastTestDetail
		respDTO.CreatedAt = updated.CreatedAt
		respDTO.UpdatedAt = updated.UpdatedAt
	} else {
		respDTO = providerToDTO(updated, s.cipher, s.catalog)
	}

	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "provider.update", "provider", strconv.FormatInt(updated.ID, 10), map[string]any{
		"name":            updated.Name,
		"kind":            updated.Kind,
		"category":        updated.Category,
		"configured_keys": respDTO.ConfiguredKeys,
	})
	writeJSON(w, http.StatusOK, respDTO)
}

func (s *Server) preparePatchedProviderConfig(
	w http.ResponseWriter,
	r *http.Request,
	existing store.Provider,
	rawIncoming map[string]string,
) (ProviderDTO, string, bool, bool) {
	desc, ok := s.catalog.GetDescriptor(existing.Kind)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported provider kind")
		return ProviderDTO{}, "", false, false
	}
	incoming, err := cleanProviderConfigMap(rawIncoming)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return ProviderDTO{}, "", false, false
	}
	currentCfg, ok := s.decryptStoredProviderConfig(w, existing)
	if !ok {
		return ProviderDTO{}, "", false, false
	}
	merged, err := mergeProviderConfig(desc, currentCfg, incoming)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return ProviderDTO{}, "", false, false
	}
	if err := s.validateProviderBaseURLAllowed(desc, currentCfg["base_url"], merged["base_url"]); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return ProviderDTO{}, "", false, false
	}
	if err := s.validateProviderInstance(r.Context(), &desc, existing.Kind, merged); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return ProviderDTO{}, "", false, false
	}
	configEnc, ok := s.encryptProviderConfigForRow(w, existing.ID, merged)
	if !ok {
		return ProviderDTO{}, "", false, false
	}
	dto := ProviderDTO{
		Kind:           existing.Kind,
		Category:       existing.Category,
		ConfiguredKeys: sortedProviderConfigKeys(merged),
		PublicConfig:   extractProviderPublicConfig(merged, s.catalog, existing.Kind),
	}
	return dto, configEnc, !maps.Equal(merged, currentCfg), true
}

func (s *Server) handleDeleteProvider(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if !s.requireStepUp(w, ac) {
		return
	}
	if err := s.store.DeleteProvider(r.Context(), id); err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "provider.delete", "provider", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeProvidersTest(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requirePostAuth(w, r)
	if !ok {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	var req testProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	desc, ok := s.catalog.GetDescriptor(kind)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported provider kind")
		return
	}

	candidateCfg, existingBaseURL, matchesStored, ok := s.resolveCandidateProviderTestConfig(r.Context(), w, desc, kind, req)
	if !ok {
		return
	}
	if err := s.validateProviderBaseURLAllowed(desc, existingBaseURL, candidateCfg["base_url"]); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	secrets := collectProviderTestSecrets(&desc, candidateCfg)
	testCtx, cancel := context.WithTimeout(r.Context(), providerConnectionTestTimeout)
	defer cancel()

	prov, err := s.providerResolver.ResolveProviderConfig(testCtx, kind, candidateCfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", formatProviderConfigError(&desc, candidateCfg, err))
		return
	}
	resp, supported := executeProviderConnectionTest(testCtx, prov, secrets)
	if !supported {
		writeError(w, http.StatusBadRequest, "bad_request", "provider does not support connection testing")
		return
	}
	if req.ProviderID != nil && matchesStored {
		s.persistProviderTestStatus(r.Context(), *req.ProviderID, resp)
	}
	s.recordAdHocProviderTestAudit(r.Context(), ac.Admin.Username, kind, req.ProviderID, customProviderBaseURLForAudit(desc, candidateCfg), resp)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) routeProvidersZones(w http.ResponseWriter, r *http.Request) {
	ac, req, desc, kind, candidateCfg, ok := s.authorizeAndResolveProviderZonesRequest(w, r)
	if !ok {
		return
	}

	secrets := collectProviderTestSecrets(&desc, candidateCfg)
	customBaseURL := customProviderBaseURLForAudit(desc, candidateCfg)
	zoneCtx, cancel := context.WithTimeout(r.Context(), providerConnectionTestTimeout)
	defer cancel()

	prov, err := s.providerResolver.ResolveProviderConfig(zoneCtx, kind, candidateCfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", formatProviderConfigError(&desc, candidateCfg, err))
		return
	}
	zl, ok := prov.(ipmgmt.ZoneLister)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "provider does not support zone listing")
		return
	}
	zones, err := zl.ListZones(zoneCtx)
	if err != nil {
		s.recordProviderZonesAudit(r.Context(), ac.Admin.Username, kind, req.ProviderID, customBaseURL, false, 0)
		detail := sanitizeProviderTestText(err.Error(), 256, secrets...)
		if detail == "" || containsInternalPathFragment(detail) {
			detail = "failed to list zones from provider"
		}
		writeError(w, http.StatusBadGateway, "bad_gateway", detail)
		return
	}
	s.recordProviderZonesAudit(r.Context(), ac.Admin.Username, kind, req.ProviderID, customBaseURL, true, len(zones))
	writeJSON(w, http.StatusOK, ProviderZonesResponse{Items: dnsZonesToDTO(zones)})
}

func (s *Server) authorizeAndResolveProviderZonesRequest(
	w http.ResponseWriter,
	r *http.Request,
) (*auth.AuthContext, testProviderRequest, ipmgmt.ProviderDescriptor, string, map[string]string, bool) {
	ac, ok := s.requirePostAuth(w, r)
	if !ok {
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	if !s.checkProviderZonesRateLimit(w, ac.Admin.ID) {
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	var req testProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	adHocConfig := req.ProviderID == nil || *req.ProviderID <= 0 || req.Config.Set
	if !auth.RoleAtLeast(ac.Admin.Role, auth.RoleOwner) && adHocConfig {
		writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions for this operation")
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	if adHocConfig && !s.requireStepUp(w, ac) {
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	if s.providerResolver == nil {
		writeServiceUnavailable(w, "provider resolver is not configured")
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	desc, ok := s.catalog.GetDescriptor(kind)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported provider kind")
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}

	candidateCfg, existingBaseURL, _, ok := s.resolveCandidateProviderTestConfig(r.Context(), w, desc, kind, req)
	if !ok {
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	if err := s.validateProviderBaseURLAllowed(desc, existingBaseURL, candidateCfg["base_url"]); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return nil, testProviderRequest{}, ipmgmt.ProviderDescriptor{}, "", nil, false
	}
	return ac, req, desc, kind, candidateCfg, true
}

func (s *Server) resolveCandidateProviderTestConfig(
	ctx context.Context,
	w http.ResponseWriter,
	desc ipmgmt.ProviderDescriptor,
	kind string,
	req testProviderRequest,
) (map[string]string, string, bool, bool) {
	var incoming map[string]string
	if req.Config.Set {
		var err error
		incoming, err = cleanProviderConfigMap(req.Config.Value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return nil, "", false, false
		}
	} else {
		incoming = map[string]string{}
	}

	if req.ProviderID == nil {
		return normalizeNewProviderConfig(desc, incoming), "", false, true
	}
	if *req.ProviderID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider_id")
		return nil, "", false, false
	}
	existing, err := s.store.GetProviderByID(ctx, *req.ProviderID)
	if err != nil {
		writeStoreError(w, err, "provider not found", "")
		return nil, "", false, false
	}
	if !strings.EqualFold(existing.Kind, kind) {
		writeError(w, http.StatusBadRequest, "bad_request", "provider_id kind mismatch")
		return nil, "", false, false
	}
	storedCfg, ok := s.decryptStoredProviderConfig(w, *existing)
	if !ok {
		return nil, "", false, false
	}
	existingBaseURL := storedCfg["base_url"]
	if !req.Config.Set {
		return storedCfg, existingBaseURL, true, true
	}
	merged, err := mergeProviderConfig(desc, storedCfg, incoming)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return nil, "", false, false
	}
	return merged, existingBaseURL, maps.Equal(merged, storedCfg), true
}

func (s *Server) persistProviderTestStatus(ctx context.Context, providerID int64, resp ProviderTestResponse) {
	if err := s.store.UpdateProviderConnectionStatus(ctx, providerID, resp.OK, s.now(), resp.Detail); err != nil {
		s.logger.Warn("failed to persist provider connection status",
			slog.Int64("provider_id", providerID),
			slog.Any("error", err),
		)
	}
}

func (s *Server) routeProviderTestByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requirePostAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	ctx := r.Context()
	p, err := s.store.GetProviderByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}

	storedCfg, ok := s.decryptStoredProviderConfig(w, *p)
	if !ok {
		return
	}
	var descPtr *ipmgmt.ProviderDescriptor
	if desc, found := s.catalog.GetDescriptor(p.Kind); found {
		descPtr = &desc
	}
	secrets := collectProviderTestSecrets(descPtr, storedCfg)

	testCtx, cancel := context.WithTimeout(ctx, providerConnectionTestTimeout)
	defer cancel()

	var resp ProviderTestResponse
	prov, resErr := s.providerResolver.ResolveProvider(testCtx, *p)
	if resErr != nil {
		detail := sanitizeProviderTestText(resErr.Error(), 256, secrets...)
		if detail == "" || containsInternalPathFragment(detail) {
			detail = "provider connection test failed"
		}
		resp = ProviderTestResponse{
			OK:     false,
			Detail: detail,
		}
	} else {
		var supported bool
		resp, supported = executeProviderConnectionTest(testCtx, prov, secrets)
		if !supported {
			writeError(w, http.StatusBadRequest, "bad_request", "provider does not support connection testing")
			return
		}
	}

	var customBaseURL string
	if descPtr != nil {
		customBaseURL = customProviderBaseURLForAudit(*descPtr, storedCfg)
	}
	s.persistProviderTestStatus(ctx, p.ID, resp)
	s.recordProviderTestAudit(ctx, ac.Admin.Username, *p, customBaseURL, resp)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) recordProviderTestAudit(ctx context.Context, actor string, p store.Provider, customBaseURL string, resp ProviderTestResponse) {
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()

	meta := map[string]any{
		"provider_id":     p.ID,
		"name":            p.Name,
		"kind":            p.Kind,
		"category":        p.Category,
		"custom_base_url": customBaseURL,
		"ok":              resp.OK,
		"latency_ms":      resp.LatencyMs,
	}
	if resp.AccountHint != "" {
		meta["account_hint"] = resp.AccountHint
	}
	if !resp.OK && resp.Detail != "" {
		meta["detail"] = resp.Detail
	}
	_ = s.auth.Audit().Record(auditCtx, actor, "provider.test", "provider", strconv.FormatInt(p.ID, 10), meta)
}

func (s *Server) recordAdHocProviderTestAudit(ctx context.Context, actor, kind string, providerID *int64, customBaseURL string, resp ProviderTestResponse) {
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()

	targetID := ""
	meta := map[string]any{
		"kind":            kind,
		"custom_base_url": customBaseURL,
		"ok":              resp.OK,
		"latency_ms":      resp.LatencyMs,
	}
	if providerID != nil && *providerID > 0 {
		targetID = strconv.FormatInt(*providerID, 10)
		meta["provider_id"] = *providerID
	}
	if resp.AccountHint != "" {
		meta["account_hint"] = resp.AccountHint
	}
	if !resp.OK && resp.Detail != "" {
		meta["detail"] = resp.Detail
	}
	_ = s.auth.Audit().Record(auditCtx, actor, "provider.test", "provider", targetID, meta)
}

func (s *Server) recordProviderZonesAudit(ctx context.Context, actor, kind string, providerID *int64, customBaseURL string, ok bool, zonesCount int) {
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()

	targetID := ""
	meta := map[string]any{
		"kind":            kind,
		"custom_base_url": customBaseURL,
		"ok":              ok,
		"zones_count":     zonesCount,
	}
	if providerID != nil && *providerID > 0 {
		targetID = strconv.FormatInt(*providerID, 10)
		meta["provider_id"] = *providerID
	}
	_ = s.auth.Audit().Record(auditCtx, actor, "provider.zones.list", "provider", targetID, meta)
}

func (s *Server) routeAudit(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	limit, err := parseClampedLimit(r.URL.Query().Get("limit"), 100, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	offset, err := parseNonNegativeInt(r.URL.Query().Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "offset must be >= 0")
		return
	}

	logs, err := s.store.ListAuditLogs(r.Context(), store.AuditLogFilter{
		Actor:      strings.TrimSpace(r.URL.Query().Get("actor")),
		Action:     strings.TrimSpace(r.URL.Query().Get("action")),
		TargetKind: strings.TrimSpace(r.URL.Query().Get("target_kind")),
		TargetID:   strings.TrimSpace(r.URL.Query().Get("target_id")),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	items := make([]AuditDTO, 0, len(logs))
	for _, a := range logs {
		items = append(items, auditToDTO(a))
	}
	writeList(w, items)
}

func (s *Server) routeNotifyTest(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.checkNotifyTestRateLimit(w, ac.Admin.ID) {
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.notify == nil {
		writeServiceUnavailable(w, "telegram notifications are not enabled")
		return
	}

	sent, err := s.notify.SendTestNotification(r.Context())
	if err != nil {
		if errors.Is(err, ErrNotifyDisabled) {
			writeServiceUnavailable(w, "telegram notifications are not enabled")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "notify.test.failed", "notify", "telegram", map[string]any{
			"reason": "delivery_failed",
		})
		writeError(w, http.StatusBadGateway, "bad_gateway", "failed to deliver telegram test notification")
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "notify.test", "notify", "telegram", map[string]any{
		"sent_to": sent,
	})
	writeJSON(w, http.StatusOK, NotifyTestResponse{
		OK:     true,
		SentTo: sent,
	})
}

const systemDatabaseQueryTimeout = 2 * time.Second

func (s *Server) routeSystemDatabase(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), systemDatabaseQueryTimeout)
	defer cancel()

	info := s.store.DatabaseInfo(ctx)
	writeJSON(w, http.StatusOK, SystemDatabaseResponse{
		Engine:        info.Engine,
		Status:        info.Status,
		ServerVersion: info.ServerVersion,
		SchemaVersion: info.SchemaVersion,
		Pool: SystemDatabasePoolDTO{
			AcquiredConns: info.Pool.AcquiredConns,
			IdleConns:     info.Pool.IdleConns,
			TotalConns:    info.Pool.TotalConns,
			MaxConns:      info.Pool.MaxConns,
		},
	})
}

func (s *Server) nodeNameMap(ctx context.Context) map[int64]string {
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return map[int64]string{}
	}
	out := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n.Name
	}
	return out
}

func (s *Server) gatewayNameMap(ctx context.Context) map[int64]string {
	gateways, err := s.store.ListExternalGateways(ctx)
	if err != nil {
		return map[int64]string{}
	}
	out := make(map[int64]string, len(gateways))
	for _, gw := range gateways {
		out[gw.ID] = gw.Name
	}
	return out
}

func validateAlertRuleModel(r *store.AlertRule) error {
	if r.Name == "" || utf8.RuneCountInString(r.Name) > 128 {
		return errors.New("alert rule name must be 1..128 characters")
	}
	for _, ch := range r.Name {
		if unicode.IsControl(ch) {
			return errors.New("alert rule name contains control characters")
		}
	}
	if !metrics.IsValidMetric(r.Metric) {
		return errors.New("unsupported alert metric")
	}
	if !metrics.IsValidOperator(r.Operator) {
		return errors.New("unsupported alert operator")
	}
	if math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
		return errors.New("threshold must be finite")
	}
	if r.DurationSec < 0 {
		return errors.New("duration_sec must be >= 0")
	}
	if !metrics.IsValidSeverity(r.Severity) {
		return errors.New("severity must be info, warning, or critical")
	}
	return nil
}

func writeIPServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, ipmgmt.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, ipmgmt.ErrUnsupported):
		writeError(w, http.StatusBadRequest, "bad_request", "operation not supported by provider")
	case errors.Is(err, store.ErrInvalidInput), errors.Is(err, ipmgmt.ErrInvalidIP), errors.Is(err, ipmgmt.ErrInvalidConfig):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid DNS or IP input")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "node operation conflict")
	default:
		writeError(w, http.StatusBadGateway, "dns_sync_failed", "DNS sync operation failed")
	}
}
