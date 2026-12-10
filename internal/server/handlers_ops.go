package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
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
		items := make([]AlertRuleDTO, 0, len(rules))
		for _, rule := range rules {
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
	if err := s.store.UpdateAlertRule(r.Context(), rule); err != nil {
		writeStoreError(w, err, "alert rule not found", "alert rule with this name already exists")
		return
	}
	if req.MutedUntil.Set && req.MutedUntil.Value == nil {
		if err := s.store.DeleteRuleWideAlertMutes(r.Context(), rule.ID); err != nil {
			writeStoreError(w, err, "", "")
			return
		}
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.update", "alert_rule", strconv.FormatInt(rule.ID, 10), map[string]any{
		"name":    rule.Name,
		"enabled": rule.Enabled,
	})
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
	if category != "" && category != "vm" && category != "dns" {
		writeError(w, http.StatusBadRequest, "bad_request", "category must be 'vm' or 'dns'")
		return
	}
	descriptors := s.catalog.ListDescriptors()
	items := make([]ProviderDescriptorDTO, 0, len(descriptors))
	for _, d := range descriptors {
		if category != "" && string(d.Category) != category {
			continue
		}
		items = append(items, providerDescriptorToDTO(d))
	}
	writeList(w, items)
}

func (s *Server) routeProviders(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
		if category != "" && category != "vm" && category != "dns" {
			writeError(w, http.StatusBadRequest, "bad_request", "category must be 'vm' or 'dns'")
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

func mergeProviderConfig(desc ipmgmt.ProviderDescriptor, existing, incoming map[string]string) map[string]string {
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
	if desc.Kind == ipmgmt.ProviderKindSprintbox &&
		strings.TrimSpace(merged["auth_login"]) != "" &&
		strings.TrimSpace(merged["auth_key"]) != "" {
		for _, legacyKey := range ipmgmt.SprintboxLegacyConfigKeys() {
			if _, inIncoming := incoming[legacyKey]; !inIncoming {
				delete(merged, legacyKey)
			}
		}
	}
	return merged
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
	plain, err := s.cipher.DecryptString(p.ConfigEnc)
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

func (s *Server) encryptProviderConfig(w http.ResponseWriter, cleanCfg map[string]string) (string, bool) {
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
	enc, err := s.cipher.EncryptString(string(rawCfg))
	crypto.SecureZero(rawCfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt provider config")
		return "", false
	}
	return enc, true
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

func (s *Server) createProviderWithSequenceName(ctx context.Context, p *store.Provider) error {
	existing, err := s.store.ListProviders(ctx)
	if err != nil {
		return err
	}
	seq := nextProviderSequenceStart(existing, p.Kind)
	for attempt := range maxAutoProviderNameAttempts {
		p.Name = fmt.Sprintf("%s-%d", p.Kind, seq+attempt)
		err = s.store.CreateProvider(ctx, p)
		if err == nil || !errors.Is(err, store.ErrConflict) {
			return err
		}
	}
	return err
}

func (s *Server) handleCreateProvider(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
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
	configEnc, ok := s.encryptProviderConfig(w, cleanCfg)
	if !ok {
		return
	}

	p := &store.Provider{
		Name:      name,
		Kind:      kind,
		Category:  string(desc.Category),
		ConfigEnc: configEnc,
	}
	var createErr error
	if autoName {
		createErr = s.createProviderWithSequenceName(r.Context(), p)
	} else {
		createErr = s.store.CreateProvider(r.Context(), p)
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
	s.invalidateProviderServersCache(updated.ID)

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
	merged := mergeProviderConfig(desc, currentCfg, incoming)
	if err := s.validateProviderInstance(r.Context(), &desc, existing.Kind, merged); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return ProviderDTO{}, "", false, false
	}
	configEnc, ok := s.encryptProviderConfig(w, merged)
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
	if err := s.store.DeleteProvider(r.Context(), id); err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}
	s.invalidateProviderServersCache(id)
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "provider.delete", "provider", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeProvidersTest(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePostAuth(w, r); !ok {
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

	candidateCfg, matchesStored, ok := s.resolveCandidateProviderTestConfig(r.Context(), w, desc, kind, req)
	if !ok {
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
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) routeProvidersZones(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePostAuth(w, r); !ok {
		return
	}
	var req testProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.providerResolver == nil {
		writeServiceUnavailable(w, "provider resolver is not configured")
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	desc, ok := s.catalog.GetDescriptor(kind)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported provider kind")
		return
	}

	candidateCfg, _, ok := s.resolveCandidateProviderTestConfig(r.Context(), w, desc, kind, req)
	if !ok {
		return
	}

	secrets := collectProviderTestSecrets(&desc, candidateCfg)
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
		detail := sanitizeProviderTestText(err.Error(), 256, secrets...)
		if detail == "" || containsInternalPathFragment(detail) {
			detail = "failed to list zones from provider"
		}
		writeError(w, http.StatusBadGateway, "bad_gateway", detail)
		return
	}
	writeJSON(w, http.StatusOK, ProviderZonesResponse{Items: dnsZonesToDTO(zones)})
}

func (s *Server) resolveCandidateProviderTestConfig(
	ctx context.Context,
	w http.ResponseWriter,
	desc ipmgmt.ProviderDescriptor,
	kind string,
	req testProviderRequest,
) (map[string]string, bool, bool) {
	var incoming map[string]string
	if req.Config.Set {
		var err error
		incoming, err = cleanProviderConfigMap(req.Config.Value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return nil, false, false
		}
	} else {
		incoming = map[string]string{}
	}

	if req.ProviderID == nil {
		return normalizeNewProviderConfig(desc, incoming), false, true
	}
	if *req.ProviderID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider_id")
		return nil, false, false
	}
	existing, err := s.store.GetProviderByID(ctx, *req.ProviderID)
	if err != nil {
		writeStoreError(w, err, "provider not found", "")
		return nil, false, false
	}
	if !strings.EqualFold(existing.Kind, kind) {
		writeError(w, http.StatusBadRequest, "bad_request", "provider_id kind mismatch")
		return nil, false, false
	}
	storedCfg, ok := s.decryptStoredProviderConfig(w, *existing)
	if !ok {
		return nil, false, false
	}
	if !req.Config.Set {
		return storedCfg, true, true
	}
	merged := mergeProviderConfig(desc, storedCfg, incoming)
	return merged, maps.Equal(merged, storedCfg), true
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
	if strings.EqualFold(p.Kind, ipmgmt.ProviderKindManual) {
		writeError(w, http.StatusBadRequest, "bad_request", "provider does not support connection testing")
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

	s.persistProviderTestStatus(ctx, p.ID, resp)
	s.recordProviderTestAudit(ctx, ac.Admin.Username, *p, resp)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) recordProviderTestAudit(ctx context.Context, actor string, p store.Provider, resp ProviderTestResponse) {
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()

	meta := map[string]any{
		"name":       p.Name,
		"kind":       p.Kind,
		"category":   p.Category,
		"ok":         resp.OK,
		"latency_ms": resp.LatencyMs,
	}
	if resp.AccountHint != "" {
		meta["account_hint"] = resp.AccountHint
	}
	if !resp.OK && resp.Detail != "" {
		meta["detail"] = resp.Detail
	}
	_ = s.auth.Audit().Record(auditCtx, actor, "provider.test", "provider", strconv.FormatInt(p.ID, 10), meta)
}

const (
	providerDiscoveryCacheTTL = 30 * time.Second
	providerDiscoveryTimeout  = 15 * time.Second
)

type providerServersCacheEntry struct {
	items       []CloudServerDTO
	providerUpd time.Time
	expiresAt   time.Time
}

func (s *Server) getCachedProviderServers(providerID int64, providerUpd time.Time) ([]CloudServerDTO, bool) {
	now := s.now()
	s.serverDiscoveryMu.Lock()
	defer s.serverDiscoveryMu.Unlock()
	if s.serverDiscoveryCache == nil {
		return nil, false
	}
	entry, ok := s.serverDiscoveryCache[providerID]
	if !ok || !entry.providerUpd.Equal(providerUpd) || !now.Before(entry.expiresAt) {
		return nil, false
	}
	return slices.Clone(entry.items), true
}

func (s *Server) setCachedProviderServers(providerID int64, providerUpd time.Time, items []CloudServerDTO) {
	s.serverDiscoveryMu.Lock()
	defer s.serverDiscoveryMu.Unlock()
	if s.serverDiscoveryCache == nil {
		s.serverDiscoveryCache = make(map[int64]providerServersCacheEntry)
	}
	s.serverDiscoveryCache[providerID] = providerServersCacheEntry{
		items:       slices.Clone(items),
		providerUpd: providerUpd,
		expiresAt:   s.now().Add(providerDiscoveryCacheTTL),
	}
}

func (s *Server) invalidateProviderServersCache(providerID int64) {
	s.serverDiscoveryMu.Lock()
	defer s.serverDiscoveryMu.Unlock()
	delete(s.serverDiscoveryCache, providerID)
}

func parseBoolQueryParam(r *http.Request, name string) (bool, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return false, nil
	}
	switch strings.ToLower(raw) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid %s query parameter", name)
	}
}

func (s *Server) providerSupportsDiscovery(p store.Provider) bool {
	if p.Category != string(ipmgmt.CategoryVM) {
		return false
	}
	if desc, ok := s.catalog.GetDescriptor(p.Kind); ok && !desc.Capabilities.CanDiscoverServers {
		return false
	}
	return true
}

func (s *Server) resolveDiscoveryProvider(ctx context.Context, p store.Provider) (ipmgmt.ServerDiscoverer, error) {
	if !s.providerSupportsDiscovery(p) {
		return nil, ipmgmt.ErrUnsupported
	}
	if s.providerResolver == nil {
		return nil, errResolverUnavailable
	}
	inst, err := s.providerResolver.ResolveProvider(ctx, p)
	if err != nil {
		return nil, err
	}
	disc, ok := inst.(ipmgmt.ServerDiscoverer)
	if !ok || !inst.Capabilities().CanDiscoverServers {
		return nil, ipmgmt.ErrUnsupported
	}
	return disc, nil
}

func (s *Server) routeProviderServers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider id")
		return
	}
	refresh, err := parseBoolQueryParam(r, "refresh")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	p, err := s.store.GetProviderByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}
	if !s.providerSupportsDiscovery(*p) {
		writeError(w, http.StatusBadRequest, "discovery_unsupported", "provider does not support server discovery")
		return
	}
	if !refresh {
		if cached, ok := s.getCachedProviderServers(id, p.UpdatedAt); ok {
			enriched, bindErr := s.attachServerBindings(r.Context(), id, cached)
			if bindErr != nil {
				writeStoreError(w, bindErr, "", "")
				return
			}
			writeJSON(w, http.StatusOK, ProviderServersResponse{Items: enriched})
			return
		}
	}

	callCtx, cancel := context.WithTimeout(r.Context(), providerDiscoveryTimeout)
	defer cancel()
	disc, err := s.resolveDiscoveryProvider(callCtx, *p)
	if err != nil {
		writeProviderDiscoveryError(w, err, "failed to resolve provider for server discovery")
		return
	}
	servers, err := disc.ListServers(callCtx)
	if err != nil {
		writeProviderDiscoveryError(w, err, "failed to list servers from provider")
		return
	}
	items := cloudServersToDTO(servers)
	s.setCachedProviderServers(id, p.UpdatedAt, items)
	enriched, err := s.attachServerBindings(r.Context(), id, items)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	writeJSON(w, http.StatusOK, ProviderServersResponse{Items: enriched})
}

func (s *Server) attachServerBindings(ctx context.Context, providerID int64, items []CloudServerDTO) ([]CloudServerDTO, error) {
	out := slices.Clone(items)
	if len(out) == 0 {
		return out, nil
	}
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	boundByServerID := make(map[string]store.Node)
	for _, n := range nodes {
		if n.IPProviderID == nil || *n.IPProviderID != providerID {
			continue
		}
		meta := parseProviderMetaOrEmpty(n.IPProviderMetaJSON)
		sid := strings.TrimSpace(meta["server_id"])
		if sid == "" {
			continue
		}
		if _, exists := boundByServerID[sid]; !exists {
			boundByServerID[sid] = n
		}
	}
	for i := range out {
		if bound, ok := boundByServerID[strings.TrimSpace(out[i].ID)]; ok {
			nodeID := bound.ID
			out[i].BoundNodeID = &nodeID
			out[i].BoundNodeName = bound.Name
		}
	}
	return out, nil
}

var errResolverUnavailable = errors.New("provider resolver is not configured")

func writeProviderDiscoveryError(w http.ResponseWriter, err error, badGatewayMsg string) {
	switch {
	case errors.Is(err, errResolverUnavailable):
		writeServiceUnavailable(w, "provider resolver is not configured")
	case errors.Is(err, ipmgmt.ErrUnsupported):
		writeError(w, http.StatusBadRequest, "discovery_unsupported", "provider does not support server discovery")
	case errors.Is(err, ipmgmt.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "cloud server not found")
	case errors.Is(err, ipmgmt.ErrInvalidConfig):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid server discovery input")
	default:
		writeError(w, http.StatusBadGateway, "bad_gateway", badGatewayMsg)
	}
}

func (s *Server) routeIPRotations(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	limit, err := parseClampedLimit(r.URL.Query().Get("limit"), 50, 200)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var nodeIDPtr *int64
	if rawNode := strings.TrimSpace(r.URL.Query().Get("node_id")); rawNode != "" {
		nid, err := parsePositiveID(rawNode)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid node_id")
			return
		}
		nodeIDPtr = &nid
	}

	ctx := r.Context()
	rotations, err := s.store.ListIPRotations(ctx, nodeIDPtr, limit)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	nodeNames := s.nodeNameMap(ctx)
	items := make([]IPRotationDTO, 0, len(rotations))
	for _, rot := range rotations {
		items = append(items, ipRotationToDTO(rot, nodeNames))
	}
	writeList(w, items)
}

func validatePlanRotationIDs(req PlanRotationRequest) error {
	if req.NodeID <= 0 {
		return errors.New("node_id is required")
	}
	if req.ProviderID != nil && *req.ProviderID <= 0 {
		return errors.New("provider_id must be > 0")
	}
	if req.DNSProviderID != nil && *req.DNSProviderID <= 0 {
		return errors.New("dns_provider_id must be > 0")
	}
	return nil
}

func validatePlanRotationRequest(req *PlanRotationRequest) error {
	if err := validatePlanRotationIDs(*req); err != nil {
		return err
	}
	req.NewIPv4 = strings.TrimSpace(req.NewIPv4)
	req.NewIPv6 = strings.TrimSpace(req.NewIPv6)
	req.Domain = strings.TrimSpace(req.Domain)

	if req.NewIPv4 != "" && req.AllocateIPv4 {
		return errors.New("cannot specify both new_ipv4 and allocate_ipv4")
	}
	if req.NewIPv6 != "" && req.AllocateIPv6 {
		return errors.New("cannot specify both new_ipv6 and allocate_ipv6")
	}
	if req.NewIPv4 == "" && req.NewIPv6 == "" && !req.AllocateIPv4 && !req.AllocateIPv6 {
		return errors.New("rotation must specify new_ipv4, new_ipv6, allocate_ipv4, or allocate_ipv6")
	}
	if (req.AllocateIPv4 || req.AllocateIPv6) && req.ProviderID == nil {
		return errors.New("provider_id is required when allocating IPs")
	}
	return validatePlanRotationTargets(req)
}

func validatePlanRotationTargets(req *PlanRotationRequest) error {
	if req.NewIPv4 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(req.NewIPv4, ipmgmt.FamilyIPv4)
		if err != nil {
			return errors.New("invalid new_ipv4")
		}
		req.NewIPv4 = ip.String()
	}
	if req.NewIPv6 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(req.NewIPv6, ipmgmt.FamilyIPv6)
		if err != nil {
			return errors.New("invalid new_ipv6")
		}
		req.NewIPv6 = ip.String()
	}
	if req.Domain != "" {
		fqdn, err := ipmgmt.ValidateFQDN(req.Domain)
		if err != nil {
			return errors.New("invalid domain")
		}
		req.Domain = fqdn
	}
	return nil
}

func (s *Server) verifyPlanRotationRefs(ctx context.Context, w http.ResponseWriter, req PlanRotationRequest) bool {
	if _, err := s.store.GetNodeByID(ctx, req.NodeID); err != nil {
		writeStoreError(w, err, "node not found", "")
		return false
	}
	if req.ProviderID != nil {
		ipProv, err := s.store.GetProviderByID(ctx, *req.ProviderID)
		if err != nil {
			writeStoreError(w, err, "provider not found", "")
			return false
		}
		if (req.AllocateIPv4 || req.AllocateIPv6) && !s.providerCanAllocateIP(*ipProv) {
			writeError(w, http.StatusBadRequest, "bad_request", "provider_id must reference an IP allocation provider")
			return false
		}
	}
	if req.DNSProviderID != nil {
		dnsProv, err := s.store.GetProviderByID(ctx, *req.DNSProviderID)
		if err != nil {
			writeStoreError(w, err, "DNS provider not found", "")
			return false
		}
		if !s.providerCanManageDNS(*dnsProv) {
			writeError(w, http.StatusBadRequest, "bad_request", "dns_provider_id must reference a DNS provider")
			return false
		}
	}
	return true
}

func (s *Server) providerCanAllocateIP(p store.Provider) bool {
	if desc, ok := s.catalog.GetDescriptor(p.Kind); ok {
		return desc.Capabilities.CanAllocateIP
	}
	return p.Kind != ipmgmt.ProviderKindManual &&
		p.Kind != ipmgmt.ProviderKindCloudflare &&
		p.Kind != ipmgmt.ProviderKindSprintbox &&
		p.Category != "dns"
}

func (s *Server) providerCanManageDNS(p store.Provider) bool {
	if desc, ok := s.catalog.GetDescriptor(p.Kind); ok {
		return desc.Capabilities.CanManageDNS
	}
	return p.Kind == ipmgmt.ProviderKindCloudflare || p.Category == "dns"
}

func (s *Server) routeIPRotationsPlan(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}

	var req PlanRotationRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := validatePlanRotationRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	if !s.verifyPlanRotationRefs(ctx, w, req) {
		return
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP rotation service is not configured")
		return
	}

	// Audit recording is delegated to the wired IPService (ipmgmt.RotationManager),
	// matching GatewayService/ChainService to avoid duplicate ip.rotation.* / ip_rotation.* entries.
	rot, err := s.ip.PlanRotation(ctx, ac.Admin.Username, req)
	if err != nil {
		writeIPServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ipRotationToDTO(*rot, s.nodeNameMap(ctx)))
}

func (s *Server) routeIPRotationAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		id, err := parsePositiveID(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid rotation id")
			return
		}
		var empty struct{}
		if err := decodeStrictJSON(w, r, &empty, true); err != nil {
			handleDecodeError(w, err)
			return
		}

		ctx := r.Context()
		if _, err := s.store.GetIPRotationByID(ctx, id); err != nil {
			writeStoreError(w, err, "rotation not found", "")
			return
		}
		if s.ip == nil {
			writeServiceUnavailable(w, "IP rotation service is not configured")
			return
		}

		// Audit recording is delegated to the wired IPService (ipmgmt.RotationManager).
		var rot *store.IPRotation
		switch action {
		case "gate":
			rot, err = s.ip.GateRotation(ctx, ac.Admin.Username, id)
		case "cutover":
			rot, err = s.ip.CutoverRotation(ctx, ac.Admin.Username, id)
		case "verify":
			rot, err = s.ip.VerifyRotation(ctx, ac.Admin.Username, id)
		case "rollback":
			rot, err = s.ip.RollbackRotation(ctx, ac.Admin.Username, id)
		default:
			writeError(w, http.StatusNotFound, "not_found", "unknown rotation action")
			return
		}
		if err != nil {
			writeIPServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ipRotationToDTO(*rot, s.nodeNameMap(ctx)))
	}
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
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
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

func (s *Server) createBackupStagingDir() (string, string, error) {
	baseDir := ""
	if s.backupDir != "" {
		var err error
		baseDir, err = ensureBackupBaseDir(s.backupDir)
		if err != nil {
			return "", "failed to prepare backup directory", err
		}
	}
	tmpDir, err := os.MkdirTemp(baseDir, "waygate-backup-*")
	if err != nil {
		return "", "failed to create temporary backup directory", err
	}
	if err := checkNoSymlinkAncestors(tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "unsafe backup staging directory", err
	}
	if err := chmodDirNoFollow(tmpDir, 0o700); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "failed to secure temporary backup directory", err
	}
	return tmpDir, "", nil
}

func (s *Server) routeSystemBackup(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	tmpDir, errMsg, err := s.createBackupStagingDir()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", errMsg)
		return
	}
	var stagingCleaned bool
	cleanupStaging := func() {
		if stagingCleaned {
			return
		}
		if removeErr := os.RemoveAll(tmpDir); removeErr == nil {
			stagingCleaned = true
		}
	}
	defer cleanupStaging()

	backupPath := filepath.Join(tmpDir, "waygate-backup.db")
	if err := s.store.Backup(r.Context(), backupPath); err != nil {
		cleanupStaging()
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create database backup")
		return
	}

	f, size, err := openBackupFileNoFollow(backupPath)
	if err != nil {
		cleanupStaging()
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to open database backup")
		return
	}
	defer func() { _ = f.Close() }()

	// Remove the staging directory before writing response headers/body so
	// clients reading Content-Length over TCP never observe leftover temp dirs
	// while the handler finishes returning. The open fd continues streaming.
	cleanupStaging()

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "system.backup", "system", "sqlite", map[string]any{
		"bytes": size,
	})

	setAPISecurityHeaders(w.Header())
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="waygate-backup.db"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)

	if _, copyErr := io.Copy(w, f); copyErr != nil {
		slog.WarnContext(r.Context(), "failed to stream database backup", slog.String("error", copyErr.Error()))
	}
}

func isDarwinSystemRootSymlink(path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	var expected string
	switch path {
	case "/var":
		expected = "private/var"
	case "/tmp":
		expected = "private/tmp"
	case "/etc":
		expected = "private/etc"
	default:
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	return target == expected || target == "/"+expected
}

func checkNoSymlinkAncestors(path string) error {
	if strings.ContainsRune(path, '\x00') {
		return errors.New("path contains NUL byte")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve path: %w", err)
	}
	cleaned := filepath.Clean(absPath)
	parts := strings.Split(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator))

	cur := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("stat path component: %w", err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if isDarwinSystemRootSymlink(cur) {
				continue
			}
			return errors.New("symlink path is not permitted")
		}
	}
	return nil
}

func chmodDirNoFollow(path string, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_RDONLY|openNoFollow, 0) //nolint:gosec // G304: path is an internal backup staging dir verified by checkNoSymlinkAncestors and opened with O_NOFOLLOW
	if err != nil {
		if isSymlinkOpenErr(err) {
			return errors.New("symlink directory is not permitted")
		}
		return err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("target path is not a directory")
	}
	if err := f.Chmod(mode); err != nil {
		return err
	}
	fi, err = f.Stat()
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return errors.New("directory permissions exceed 0700")
	}
	return nil
}

func ensureBackupDirComponent(cur string) error {
	fi, err := os.Lstat(cur)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if mkErr := os.Mkdir(cur, 0o700); mkErr != nil {
			if !errors.Is(mkErr, os.ErrExist) {
				return mkErr
			}
		} else if chErr := chmodDirNoFollow(cur, 0o700); chErr != nil {
			return chErr
		}
		fi, err = os.Lstat(cur)
		if err != nil {
			return err
		}
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if isDarwinSystemRootSymlink(cur) {
			return nil
		}
		return errors.New("symlink path is not permitted")
	}
	if !fi.IsDir() {
		return errors.New("backup parent path is not a directory")
	}
	return nil
}

func ensureBackupBaseDir(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" || strings.ContainsRune(dir, '\x00') {
		return "", errors.New("invalid backup directory")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	cleaned := filepath.Clean(absDir)
	if err := checkNoSymlinkAncestors(cleaned); err != nil {
		return "", err
	}

	parts := strings.Split(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator))
	cur := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		if err := ensureBackupDirComponent(cur); err != nil {
			return "", err
		}
	}

	leafInfo, err := os.Lstat(cleaned)
	if err != nil {
		return "", err
	}
	if leafInfo.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("backup directory must not be a symlink")
	}
	if !leafInfo.IsDir() {
		return "", errors.New("backup path is not a directory")
	}
	if leafInfo.Mode().Perm()&0o077 != 0 {
		return "", errors.New("backup directory permissions exceed 0700")
	}
	return cleaned, nil
}

func openBackupFileNoFollow(path string) (*os.File, int64, error) {
	if err := checkNoSymlinkAncestors(path); err != nil {
		return nil, 0, err
	}
	lfi, err := os.Lstat(path)
	if err != nil {
		return nil, 0, err
	}
	if lfi.Mode()&os.ModeSymlink != 0 || !lfi.Mode().IsRegular() {
		return nil, 0, errors.New("backup file must be a regular non-symlink file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|openNoFollow, 0) //nolint:gosec // G304: path is an internal SQLite backup file inside a 0700 staging dir verified by checkNoSymlinkAncestors and O_NOFOLLOW
	if err != nil {
		if isSymlinkOpenErr(err) {
			return nil, 0, errors.New("symlink backup file is not permitted")
		}
		return nil, 0, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if !fi.Mode().IsRegular() || fi.Size() <= 0 {
		_ = f.Close()
		return nil, 0, errors.New("backup file is invalid or empty")
	}
	if fi.Mode().Perm()&0o077 != 0 {
		_ = f.Close()
		return nil, 0, errors.New("backup file permissions exceed 0600")
	}
	return f, fi.Size(), nil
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
		writeError(w, http.StatusBadRequest, "bad_request", "invalid rotation input")
	case errors.Is(err, store.ErrConflict), errors.Is(err, ipmgmt.ErrInvalidTransition), errors.Is(err, ipmgmt.ErrRotationBusy), errors.Is(err, ipmgmt.ErrGateFailed):
		writeError(w, http.StatusConflict, "conflict", "rotation state conflict")
	case errors.Is(err, ipmgmt.ErrVerifyFailed):
		writeError(w, http.StatusBadGateway, "ip_rotation_failed", "IP rotation verification failed")
	default:
		writeError(w, http.StatusBadGateway, "ip_rotation_failed", "IP rotation operation failed")
	}
}
