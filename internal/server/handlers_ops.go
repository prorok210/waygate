package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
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
	"github.com/prorok210/waygate/internal/upstream"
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

type createUpstreamRequest struct {
	Name      string `json:"name"`
	RawConfig string `json:"raw_config"`
}

type probeUpstreamRequest struct {
	ProbeURL string `json:"probe_url"`
}

type applySlotRequest struct {
	Mode       string  `json:"mode"`
	UpstreamID *int64  `json:"upstream_id"`
	RunProbe   bool    `json:"run_probe"`
	ProbeURL   string  `json:"probe_url"`
	Label      *string `json:"label"`
}

type runIPChecksRequest struct {
	NodeID int64 `json:"node_id"`
}

type createProviderRequest struct {
	Name   string            `json:"name"`
	Kind   string            `json:"kind"`
	Config map[string]string `json:"config"`
}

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
	firing, err := s.store.ListAlertEvents(ctx, metrics.AlertStateFiring, 1000)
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

	now := s.now()
	nodeSummaries := make([]NodeMetricSummaryDTO, 0, len(nodes))
	for _, n := range nodes {
		dto := NodeMetricSummaryDTO{
			NodeID:          n.ID,
			Name:            n.Name,
			Role:            n.Role,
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
		nodeSummaries = append(nodeSummaries, dto)
	}

	writeJSON(w, http.StatusOK, MetricsSummaryResponse{
		Nodes:             nodeSummaries,
		ActiveAlertsCount: len(firing),
		TotalUsers:        len(users),
		ActiveUsers:       activeUsers,
	})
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
		if req.Name != nil {
			rule.Name = strings.TrimSpace(*req.Name)
		}
		if req.Metric != nil {
			rule.Metric = strings.TrimSpace(*req.Metric)
		}
		if req.Operator != nil {
			rule.Operator = strings.TrimSpace(*req.Operator)
		}
		if req.Threshold != nil {
			rule.Threshold = *req.Threshold
		}
		if req.DurationSec != nil {
			rule.DurationSec = *req.DurationSec
		}
		if req.Severity != nil {
			rule.Severity = strings.TrimSpace(*req.Severity)
		}
		if req.Enabled != nil {
			rule.Enabled = *req.Enabled
		}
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
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.update", "alert_rule", strconv.FormatInt(rule.ID, 10), map[string]any{
			"name":    rule.Name,
			"enabled": rule.Enabled,
		})
		writeJSON(w, http.StatusOK, alertRuleToDTO(*rule))
	case http.MethodDelete:
		if err := s.store.DeleteAlertRule(r.Context(), id); err != nil {
			writeStoreError(w, err, "alert rule not found", "")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "alert_rule.delete", "alert_rule", strconv.FormatInt(id, 10), nil)
		writeJSON(w, http.StatusOK, OKResponse{OK: true})
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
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
	limit, err := parseClampedLimit(r.URL.Query().Get("limit"), 100, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	ctx := r.Context()
	events, err := s.store.ListAlertEvents(ctx, state, limit)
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
		rule := ruleByID[ev.RuleID]
		nodeName := ""
		if ev.NodeID != nil {
			nodeName = nodeNames[*ev.NodeID]
		}
		items = append(items, AlertEventDTO{
			ID:         ev.ID,
			RuleID:     ev.RuleID,
			RuleName:   rule.Name,
			NodeID:     ev.NodeID,
			NodeName:   nodeName,
			State:      ev.State,
			Severity:   rule.Severity,
			Value:      ev.Value,
			Message:    ev.Message,
			FiredAt:    ev.FiredAt,
			ResolvedAt: ev.ResolvedAt,
		})
	}
	writeList(w, items)
}

func (s *Server) routeSlots(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	ctx := r.Context()
	slots, err := s.store.ListEgressSlots(ctx)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	items := make([]SlotDTO, 0, len(slots))
	for _, sl := range slots {
		dto, err := s.buildSlotDTO(ctx, sl)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		items = append(items, dto)
	}
	writeList(w, items)
}

func (s *Server) buildSlotDTO(ctx context.Context, sl store.EgressSlot) (SlotDTO, error) {
	slotNum := sl.Slot
	ups, err := s.store.ListUpstreams(ctx, &slotNum)
	if err != nil {
		return SlotDTO{}, err
	}
	hist, err := s.store.ListUpstreamHistory(ctx, slotNum, 20)
	if err != nil {
		return SlotDTO{}, err
	}

	upDTOs := make([]UpstreamDTO, 0, len(ups))
	for _, u := range ups {
		upDTOs = append(upDTOs, upstreamToDTO(u))
	}
	histDTOs := make([]UpstreamHistoryDTO, 0, len(hist))
	for _, h := range hist {
		histDTOs = append(histDTOs, upstreamHistoryToDTO(h))
	}

	return SlotDTO{
		Slot:             sl.Slot,
		Mode:             sl.Mode,
		ActiveUpstreamID: sl.ActiveUpstreamID,
		TransitUUID:      sl.TransitUUID,
		Label:            sl.Label,
		UpdatedAt:        sl.UpdatedAt,
		Upstreams:        upDTOs,
		History:          histDTOs,
	}, nil
}

func (s *Server) routeSlotUpstreams(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	slot, err := parseSlotParam(r.PathValue("slot"))
	if err != nil || slot < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "slot must be an integer >= 1")
		return
	}

	var req createUpstreamRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if strings.TrimSpace(req.RawConfig) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "raw_config is required")
		return
	}

	ctx := r.Context()
	if s.upstreams != nil {
		created, err := s.upstreams.CreateUpstream(ctx, ac.Admin.Username, slot, req.Name, req.RawConfig)
		if err != nil {
			writeUpstreamError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, upstreamToDTO(*created))
		return
	}

	// Default DB CRUD path when runtime UpstreamService is not wired.
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for upstream storage")
		return
	}
	clusterIPs, err := s.collectClusterIPs(ctx, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to collect cluster IPs")
		return
	}
	valOpts := upstream.ValidateOptions{
		ClusterIPs: clusterIPs,
	}
	if s.resolveIPs != nil {
		valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return s.resolveIPs(ctx, host)
		}
	}
	parsed, err := upstream.ParseAndValidate(req.RawConfig, valOpts)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = parsed.Name
	}
	if name == "" {
		name = parsed.Protocol + "-" + parsed.Summary.Host
	}
	if len(name) > upstream.MaxNameRunes || hasControlChars(name) {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream name")
		return
	}

	enc, err := s.cipher.EncryptString(parsed.NormalizedConfig)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt upstream config")
		return
	}
	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to serialize upstream summary")
		return
	}

	// Ensure egress_slots row exists fail-closed in blackhole mode if not yet created.
	if _, err := s.store.GetEgressSlot(ctx, slot); errors.Is(err, store.ErrNotFound) {
		tuuid, uErr := generateUUIDv4()
		if uErr == nil {
			_ = s.store.UpsertEgressSlot(ctx, &store.EgressSlot{
				Slot:        slot,
				Mode:        upstream.SlotModeBlackhole,
				TransitUUID: tuuid,
				Label:       "Slot " + strconv.Itoa(slot),
				UpdatedAt:   s.now(),
			})
		}
	}

	u := &store.Upstream{
		Slot:        slot,
		Name:        name,
		Protocol:    parsed.Protocol,
		ConfigEnc:   enc,
		SummaryJSON: string(summaryBytes),
		CreatedAt:   s.now(),
	}
	if err := s.store.CreateUpstream(ctx, u); err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "upstream.create", "upstream", strconv.FormatInt(u.ID, 10), map[string]any{
		"slot":     slot,
		"name":     u.Name,
		"protocol": parsed.Summary.Protocol,
		"host":     parsed.Summary.Host,
		"port":     parsed.Summary.Port,
	})
	writeJSON(w, http.StatusCreated, upstreamToDTO(*u))
}

func (s *Server) routeSlotUpstreamByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	slot, err := parseSlotParam(r.PathValue("slot"))
	if err != nil || slot < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "slot must be an integer >= 1")
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream id")
		return
	}

	ctx := r.Context()
	u, err := s.store.GetUpstreamByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "upstream not found", "")
		return
	}
	if u.Slot != slot {
		writeError(w, http.StatusNotFound, "not_found", "upstream not found in this slot")
		return
	}
	if es, err := s.store.GetEgressSlot(ctx, slot); err == nil {
		if es.ActiveUpstreamID != nil && *es.ActiveUpstreamID == id {
			writeError(w, http.StatusConflict, "conflict", "cannot delete currently active upstream")
			return
		}
	}

	if s.upstreams != nil {
		if err := s.upstreams.DeleteUpstream(ctx, ac.Admin.Username, slot, id); err != nil {
			writeUpstreamError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, OKResponse{OK: true})
		return
	}

	if err := s.store.DeleteUpstream(ctx, id); err != nil {
		writeStoreError(w, err, "upstream not found", "")
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "upstream.delete", "upstream", strconv.FormatInt(id, 10), map[string]any{
		"slot": slot,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeSlotUpstreamProbe(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	slot, err := parseSlotParam(r.PathValue("slot"))
	if err != nil || slot < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "slot must be an integer >= 1")
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream id")
		return
	}

	var req probeUpstreamRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	ctx := r.Context()
	u, err := s.store.GetUpstreamByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "upstream not found", "")
		return
	}
	if u.Slot != slot {
		writeError(w, http.StatusNotFound, "not_found", "upstream not found in this slot")
		return
	}
	if s.upstreams == nil {
		writeServiceUnavailable(w, "upstream probe service is not configured")
		return
	}

	res, err := s.upstreams.ProbeUpstream(ctx, slot, id, strings.TrimSpace(req.ProbeURL))
	if err != nil && !errors.Is(err, upstream.ErrProbeFailed) {
		writeUpstreamError(w, err)
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "upstream.probe", "upstream", strconv.FormatInt(id, 10), map[string]any{
		"slot":   slot,
		"ok":     res.OK,
		"rtt_ms": res.RTTMs,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) routeSlotApply(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	slot, err := parseSlotParam(r.PathValue("slot"))
	if err != nil || slot < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "slot must be an integer >= 1")
		return
	}

	var req applySlotRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" && req.UpstreamID != nil && *req.UpstreamID > 0 {
		mode = upstream.SlotModeUpstream
	}
	if mode != upstream.SlotModeUpstream && mode != upstream.SlotModeDirect && mode != upstream.SlotModeBlackhole {
		writeError(w, http.StatusBadRequest, "bad_request", "mode must be 'upstream', 'direct', or 'blackhole'")
		return
	}
	if mode == upstream.SlotModeUpstream && (req.UpstreamID == nil || *req.UpstreamID <= 0) {
		writeError(w, http.StatusBadRequest, "bad_request", "upstream_id is required when mode is 'upstream'")
		return
	}
	if req.Label != nil && (utf8.RuneCountInString(*req.Label) > 64 || hasControlChars(*req.Label) || strings.ContainsAny(*req.Label, "\r\n\t")) {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid slot label")
		return
	}
	if s.upstreams == nil {
		writeServiceUnavailable(w, "upstream service is not configured")
		return
	}

	ctx := r.Context()
	var updatedSlot *store.EgressSlot
	if mode == upstream.SlotModeUpstream {
		updatedSlot, err = s.upstreams.ApplyUpstream(ctx, ac.Admin.Username, slot, *req.UpstreamID, upstream.ApplyOptions{
			RunProbe: req.RunProbe,
			ProbeURL: strings.TrimSpace(req.ProbeURL),
			Label:    req.Label,
		})
	} else {
		updatedSlot, err = s.upstreams.SetSlotModeWithOptions(ctx, ac.Admin.Username, slot, mode, upstream.SetModeOptions{
			Label: req.Label,
		})
	}
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	sl, err := s.store.GetEgressSlot(ctx, slot)
	if err != nil {
		if updatedSlot != nil {
			sl = updatedSlot
		} else {
			writeStoreError(w, err, "slot not found", "")
			return
		}
	}
	dto, err := s.buildSlotDTO(ctx, *sl)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) routeSlotRollback(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	slot, err := parseSlotParam(r.PathValue("slot"))
	if err != nil || slot < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "slot must be an integer >= 1")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.upstreams == nil {
		writeServiceUnavailable(w, "upstream service is not configured")
		return
	}

	ctx := r.Context()
	rolled, err := s.upstreams.RollbackSlot(ctx, ac.Admin.Username, slot)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	sl, err := s.store.GetEgressSlot(ctx, slot)
	if err != nil {
		if rolled != nil {
			sl = rolled
		} else {
			writeStoreError(w, err, "slot not found", "")
			return
		}
	}
	dto, err := s.buildSlotDTO(ctx, *sl)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	writeJSON(w, http.StatusOK, dto)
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

func (s *Server) routeProviders(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		providers, err := s.store.ListProviders(r.Context())
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		items := make([]ProviderDTO, 0, len(providers))
		for _, p := range providers {
			items = append(items, providerToDTO(p, s.cipher))
		}
		writeList(w, items)
	case http.MethodPost:
		s.handleCreateProvider(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleCreateProvider(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createProviderRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	name, err := validateSafeName(req.Name, 1, 64, "name")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if !isValidProviderKind(kind) {
		writeError(w, http.StatusBadRequest, "bad_request", "kind must be manual, hetzner, sprintbox, or cloudflare")
		return
	}
	if len(req.Config) > 32 {
		writeError(w, http.StatusBadRequest, "bad_request", "too many provider config keys")
		return
	}

	cleanCfg := make(map[string]string, len(req.Config))
	configuredKeys := make([]string, 0, len(req.Config))
	for k, v := range req.Config {
		ck, err := validateSafeName(k, 1, 64, "config key")
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		if len(v) > 4096 || strings.ContainsRune(v, '\x00') {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid provider config value")
			return
		}
		cleanCfg[ck] = v
		configuredKeys = append(configuredKeys, ck)
	}
	sort.Strings(configuredKeys)

	// Fail-closed validation of provider kind, keys, URLs, tokens, and IDs via internal/ipmgmt.
	if _, err := ipmgmt.NewProvider(kind, cleanCfg); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider configuration")
		return
	}

	var configEnc string
	if len(cleanCfg) > 0 {
		if s.cipher == nil {
			writeServiceUnavailable(w, "encryption key is not configured for provider credentials")
			return
		}
		rawCfg, err := json.Marshal(cleanCfg)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to encode provider config")
			return
		}
		enc, err := s.cipher.EncryptString(string(rawCfg))
		crypto.SecureZero(rawCfg)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt provider config")
			return
		}
		configEnc = enc
	}

	p := &store.Provider{
		Name:      name,
		Kind:      kind,
		ConfigEnc: configEnc,
	}
	if err := s.store.CreateProvider(r.Context(), p); err != nil {
		writeStoreError(w, err, "", "provider with this name already exists")
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "provider.create", "provider", strconv.FormatInt(p.ID, 10), map[string]any{
		"name":            p.Name,
		"kind":            p.Kind,
		"configured_keys": configuredKeys,
	})
	writeJSON(w, http.StatusCreated, ProviderDTO{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		ConfiguredKeys: configuredKeys,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
	})
}

func (s *Server) routeProviderByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid provider id")
		return
	}
	if err := s.store.DeleteProvider(r.Context(), id); err != nil {
		writeStoreError(w, err, "provider not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "provider.delete", "provider", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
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
	if req.NodeID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "node_id is required")
		return
	}
	if req.ProviderID != nil && *req.ProviderID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "provider_id must be > 0")
		return
	}
	if req.DNSProviderID != nil && *req.DNSProviderID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "dns_provider_id must be > 0")
		return
	}
	req.NewIPv4 = strings.TrimSpace(req.NewIPv4)
	req.NewIPv6 = strings.TrimSpace(req.NewIPv6)
	req.Domain = strings.TrimSpace(req.Domain)

	if req.NewIPv4 != "" && req.AllocateIPv4 {
		writeError(w, http.StatusBadRequest, "bad_request", "cannot specify both new_ipv4 and allocate_ipv4")
		return
	}
	if req.NewIPv6 != "" && req.AllocateIPv6 {
		writeError(w, http.StatusBadRequest, "bad_request", "cannot specify both new_ipv6 and allocate_ipv6")
		return
	}
	if req.NewIPv4 == "" && req.NewIPv6 == "" && !req.AllocateIPv4 && !req.AllocateIPv6 {
		writeError(w, http.StatusBadRequest, "bad_request", "rotation must specify new_ipv4, new_ipv6, allocate_ipv4, or allocate_ipv6")
		return
	}
	if (req.AllocateIPv4 || req.AllocateIPv6) && req.ProviderID == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "provider_id is required when allocating IPs")
		return
	}
	if req.NewIPv4 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(req.NewIPv4, ipmgmt.FamilyIPv4)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid new_ipv4")
			return
		}
		req.NewIPv4 = ip.String()
	}
	if req.NewIPv6 != "" {
		ip, err := ipmgmt.ValidatePublicIPFamily(req.NewIPv6, ipmgmt.FamilyIPv6)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid new_ipv6")
			return
		}
		req.NewIPv6 = ip.String()
	}
	if req.Domain != "" {
		fqdn, err := ipmgmt.ValidateFQDN(req.Domain)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid domain")
			return
		}
		req.Domain = fqdn
	}
	ctx := r.Context()
	if _, err := s.store.GetNodeByID(ctx, req.NodeID); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if req.ProviderID != nil {
		ipProv, err := s.store.GetProviderByID(ctx, *req.ProviderID)
		if err != nil {
			writeStoreError(w, err, "provider not found", "")
			return
		}
		if (req.AllocateIPv4 || req.AllocateIPv6) &&
			(ipProv.Kind == ipmgmt.ProviderKindManual || ipProv.Kind == ipmgmt.ProviderKindCloudflare) {
			writeError(w, http.StatusBadRequest, "bad_request", "provider_id must reference an IP allocation provider")
			return
		}
	}
	if req.DNSProviderID != nil {
		dnsProv, err := s.store.GetProviderByID(ctx, *req.DNSProviderID)
		if err != nil {
			writeStoreError(w, err, "DNS provider not found", "")
			return
		}
		if dnsProv.Kind != ipmgmt.ProviderKindCloudflare {
			writeError(w, http.StatusBadRequest, "bad_request", "dns_provider_id must reference a cloudflare provider")
			return
		}
	}
	if s.ip == nil {
		writeServiceUnavailable(w, "IP rotation service is not configured")
		return
	}

	// Audit recording is delegated to the wired IPService (ipmgmt.RotationManager),
	// matching UpstreamService to avoid duplicate ip.rotation.* / ip_rotation.* entries.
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

	var (
		tmpDir string
		err    error
	)
	if s.backupDir != "" {
		baseDir, bErr := ensureBackupBaseDir(s.backupDir)
		if bErr != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to prepare backup directory")
			return
		}
		tmpDir, err = os.MkdirTemp(baseDir, "waygate-backup-*")
	} else {
		tmpDir, err = os.MkdirTemp("", "waygate-backup-*")
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create temporary backup directory")
		return
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	if err := checkNoSymlinkAncestors(tmpDir); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unsafe backup staging directory")
		return
	}
	if err := chmodDirNoFollow(tmpDir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to secure temporary backup directory")
		return
	}

	backupPath := filepath.Join(tmpDir, "waygate-backup.db")
	if err := s.store.Backup(r.Context(), backupPath); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create database backup")
		return
	}

	f, size, err := openBackupFileNoFollow(backupPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to open database backup")
		return
	}
	defer f.Close()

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
	f, err := os.OpenFile(path, os.O_RDONLY|openNoFollow, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return errors.New("symlink directory is not permitted")
		}
		return err
	}
	defer f.Close()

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
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if mkErr := os.Mkdir(cur, 0o700); mkErr != nil {
					if !errors.Is(mkErr, os.ErrExist) {
						return "", mkErr
					}
				} else if chErr := chmodDirNoFollow(cur, 0o700); chErr != nil {
					return "", chErr
				}
				fi, err = os.Lstat(cur)
				if err != nil {
					return "", err
				}
			} else {
				return "", err
			}
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if isDarwinSystemRootSymlink(cur) {
				continue
			}
			return "", errors.New("symlink path is not permitted")
		}
		if !fi.IsDir() {
			return "", errors.New("backup parent path is not a directory")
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
	f, err := os.OpenFile(path, os.O_RDONLY|openNoFollow, 0)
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

func validateAlertRuleModel(r *store.AlertRule) error {
	if r.Name == "" || len(r.Name) > 128 {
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

func isValidProviderKind(kind string) bool {
	switch kind {
	case "manual", "hetzner", "sprintbox", "cloudflare":
		return true
	default:
		return false
	}
}

func writeUpstreamError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, upstream.ErrNotFound), errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "upstream or slot not found")
	case errors.Is(err, upstream.ErrUnsupportedProtocol):
		writeError(w, http.StatusBadRequest, "bad_request", "unsupported upstream protocol")
	case errors.Is(err, upstream.ErrForbiddenAddress):
		writeError(w, http.StatusBadRequest, "bad_request", "upstream target address is forbidden")
	case errors.Is(err, upstream.ErrClusterIPForbidden):
		writeError(w, http.StatusBadRequest, "bad_request", "upstream target cannot point to a cluster node IP")
	case errors.Is(err, upstream.ErrNestedProxyChain):
		writeError(w, http.StatusBadRequest, "bad_request", "nested proxy chains are forbidden")
	case errors.Is(err, upstream.ErrInvalidCredentials):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream credentials")
	case errors.Is(err, upstream.ErrInvalidPort):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream port")
	case errors.Is(err, upstream.ErrInvalidTag):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream tag")
	case errors.Is(err, upstream.ErrReservedSlot):
		writeError(w, http.StatusBadRequest, "bad_request", "slot 0 is reserved for direct egress")
	case errors.Is(err, upstream.ErrInvalidSlotMode):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid egress slot mode")
	case errors.Is(err, upstream.ErrSlotMismatch):
		writeError(w, http.StatusBadRequest, "bad_request", "upstream does not belong to this slot")
	case errors.Is(err, upstream.ErrInvalidConfig), errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid upstream configuration")
	case errors.Is(err, upstream.ErrProbeRequired):
		writeError(w, http.StatusConflict, "conflict", "passing upstream probe is required before apply")
	case errors.Is(err, upstream.ErrProbeFailed):
		writeError(w, http.StatusConflict, "conflict", "upstream exit probe failed")
	case errors.Is(err, upstream.ErrProbeStale):
		writeError(w, http.StatusConflict, "conflict", "last passing upstream probe is stale")
	case errors.Is(err, upstream.ErrNoRollbackTarget):
		writeError(w, http.StatusConflict, "conflict", "no previous slot state available for rollback")
	case errors.Is(err, upstream.ErrRevertFailed):
		writeError(w, http.StatusBadGateway, "reconcile_failed", "cluster reconcile failed and automatic rollback failed")
	case errors.Is(err, upstream.ErrReconcileFailed):
		writeError(w, http.StatusBadGateway, "reconcile_failed", "cluster reconcile failed")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "upstream operation failed")
	}
}

func writeIPServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, ipmgmt.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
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
