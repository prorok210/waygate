package cluster

import (
	"context"
	"math"
	"net/netip"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// MetricsStore bridges internal/store.Store to metrics.SampleStore, metrics.AlertStore,
// and metrics.AlertMuteStore.
type MetricsStore struct {
	store *store.Store
}

var (
	_ metrics.SampleStore           = (*MetricsStore)(nil)
	_ metrics.BatchSampleStore      = (*MetricsStore)(nil)
	_ metrics.AggregatedSampleStore = (*MetricsStore)(nil)
	_ metrics.AlertStore            = (*MetricsStore)(nil)
	_ metrics.AlertMuteStore        = (*MetricsStore)(nil)
)

// NewMetricsStore wraps st as a metrics/alerts store service.
func NewMetricsStore(st *store.Store) *MetricsStore {
	return &MetricsStore{store: st}
}

func toStoreMetricSample(s metrics.Sample) store.MetricSample {
	return store.MetricSample{
		NodeID:        s.NodeID,
		TS:            s.Timestamp,
		CPUPct:        s.CPUPct,
		MemUsedBytes:  clampUint64ToInt64(s.MemUsedBytes),
		MemTotalBytes: clampUint64ToInt64(s.MemTotalBytes),
		NetRxBps:      clampUint64ToInt64(s.NetRxBps),
		NetTxBps:      clampUint64ToInt64(s.NetTxBps),
		DiskUsedPct:   s.DiskUsedPct,
		Load1:         s.Load1,
		XrayUp:        s.XrayUp,
		ActiveUsers:   s.ActiveUsers,
	}
}

func (m *MetricsStore) InsertSample(ctx context.Context, s metrics.Sample) error {
	row := toStoreMetricSample(s)
	return m.store.InsertMetricSample(ctx, &row)
}

func (m *MetricsStore) InsertSamples(ctx context.Context, samples []metrics.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	rows := make([]store.MetricSample, len(samples))
	for i, s := range samples {
		rows[i] = toStoreMetricSample(s)
	}
	return m.store.InsertMetricSamples(ctx, rows)
}

func (m *MetricsStore) QueryAggregatedSamples(ctx context.Context, nodeID, fromTS, toTS, bucketSec int64) ([]metrics.AggregatedPoint, error) {
	rows, err := m.store.QueryAggregatedMetrics(ctx, nodeID, fromTS, toTS, bucketSec)
	if err != nil {
		return nil, err
	}
	pts := make([]metrics.AggregatedPoint, 0, len(rows))
	for _, r := range rows {
		memUsed := clampInt64ToUint64(r.AvgMemUsedBytes)
		memTotal := clampInt64ToUint64(r.MaxMemTotalBytes)
		memPct := 0.0
		if memTotal > 0 {
			memPct = (float64(memUsed) / float64(memTotal)) * 100.0
		}
		pts = append(pts, metrics.AggregatedPoint{
			Timestamp:     r.BucketTS,
			SampleCount:   r.SampleCount,
			CPUPct:        r.AvgCPUPct,
			MemUsedBytes:  memUsed,
			MemTotalBytes: memTotal,
			MemUsedPct:    memPct,
			NetRxBps:      clampInt64ToUint64(r.AvgNetRxBps),
			NetTxBps:      clampInt64ToUint64(r.AvgNetTxBps),
			DiskUsedPct:   r.AvgDiskUsedPct,
			Load1:         r.AvgLoad1,
			XrayUpRatio:   r.XrayUpRatio,
			ActiveUsers:   r.MaxActiveUsers,
		})
	}
	return pts, nil
}

func (m *MetricsStore) ListSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]metrics.Sample, error) {
	rows, err := m.store.ListMetricSamples(ctx, nodeID, fromTS, toTS)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.Sample, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.Sample{
			ID:            r.ID,
			NodeID:        r.NodeID,
			Timestamp:     r.TS,
			CPUPct:        r.CPUPct,
			MemUsedBytes:  clampInt64ToUint64(r.MemUsedBytes),
			MemTotalBytes: clampInt64ToUint64(r.MemTotalBytes),
			NetRxBps:      clampInt64ToUint64(r.NetRxBps),
			NetTxBps:      clampInt64ToUint64(r.NetTxBps),
			DiskUsedPct:   r.DiskUsedPct,
			Load1:         r.Load1,
			XrayUp:        r.XrayUp,
			ActiveUsers:   r.ActiveUsers,
		})
	}
	return out, nil
}

func (m *MetricsStore) DeleteSamplesBefore(ctx context.Context, cutoffTS int64) (int64, error) {
	return m.store.PruneMetricSamples(ctx, cutoffTS)
}

func (m *MetricsStore) ListAlertRules(ctx context.Context) ([]metrics.AlertRule, error) {
	rows, err := m.store.ListAlertRules(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.AlertRule, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.AlertRule{
			ID:          r.ID,
			Name:        r.Name,
			Metric:      r.Metric,
			Operator:    r.Operator,
			Threshold:   r.Threshold,
			DurationSec: r.DurationSec,
			Severity:    r.Severity,
			Enabled:     r.Enabled,
			MutedUntil:  cloneTimePtr(r.MutedUntil),
		})
	}
	return out, nil
}

func (m *MetricsStore) ListActiveAlertEvents(ctx context.Context) ([]metrics.AlertEvent, error) {
	return ListEnrichedFiringAlerts(ctx, m.store)
}

func (m *MetricsStore) CreateAlertEvent(ctx context.Context, event metrics.AlertEvent) (int64, error) {
	ev := &store.AlertEvent{
		RuleID:     event.RuleID,
		NodeID:     cloneInt64Ptr(event.NodeID),
		Source:     store.AlertSourceRule,
		RuleName:   event.RuleName,
		Severity:   event.Severity,
		State:      event.State,
		Value:      event.Value,
		Message:    event.Message,
		MetaJSON:   "{}",
		FiredAt:    event.FiredAt,
		ResolvedAt: cloneTimePtr(event.ResolvedAt),
	}
	if err := m.store.CreateAlertEvent(ctx, ev); err != nil {
		return 0, err
	}
	return ev.ID, nil
}

func (m *MetricsStore) ResolveAlertEvent(ctx context.Context, eventID int64, resolvedAt time.Time, _ float64, _ string) error {
	return m.store.ResolveAlertEvent(ctx, eventID, resolvedAt)
}

func (m *MetricsStore) ListAlertMutes(ctx context.Context) ([]metrics.AlertMute, error) {
	rows, err := m.store.ListAlertMutes(ctx, false, time.Time{})
	if err != nil {
		return nil, err
	}
	out := make([]metrics.AlertMute, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.AlertMute{
			ID:         r.ID,
			RuleID:     cloneInt64Ptr(r.RuleID),
			NodeID:     cloneInt64Ptr(r.NodeID),
			Mode:       r.Mode,
			MutedUntil: cloneTimePtr(r.MutedUntil),
		})
	}
	return out, nil
}

func (m *MetricsStore) ClearUntilResolvedMutes(ctx context.Context, ruleID int64, nodeID *int64) error {
	_, err := m.store.ClearUntilResolvedMutes(ctx, ruleID, nodeID)
	return err
}

// CollectClusterIPs returns all public IPv4/IPv6 addresses configured across cluster nodes.
func CollectClusterIPs(ctx context.Context, st *store.Store) ([]netip.Addr, error) {
	nodes, err := st.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	cfgs := make([]topology.NodeConfig, 0, len(nodes))
	for _, n := range nodes {
		cfgs = append(cfgs, topology.NodeConfig{
			PublicIPv4: n.PublicIPv4,
			PublicIPv6: n.PublicIPv6,
		})
	}
	return topology.CollectClusterIPs(cfgs), nil
}

// ListEnrichedFiringAlerts lists firing rule-based alerts hydrated with rule names, severities, and node names.
func ListEnrichedFiringAlerts(ctx context.Context, st *store.Store) ([]metrics.AlertEvent, error) {
	events, err := st.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000)
	if err != nil {
		return nil, err
	}
	rules, _ := st.ListAlertRules(ctx, false)
	ruleByID := make(map[int64]store.AlertRule, len(rules))
	for _, r := range rules {
		ruleByID[r.ID] = r
	}
	nodes, _ := st.ListNodes(ctx, store.NodeFilter{})
	nodeNameByID := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		nodeNameByID[n.ID] = n.Name
	}

	out := make([]metrics.AlertEvent, 0, len(events))
	for _, ev := range events {
		rule := ruleByID[ev.RuleID]
		ruleName := rule.Name
		if ruleName == "" {
			ruleName = ev.RuleName
		}
		severity := rule.Severity
		if severity == "" {
			severity = ev.Severity
		}
		nodeName := ""
		if ev.NodeID != nil {
			nodeName = nodeNameByID[*ev.NodeID]
		}
		out = append(out, metrics.AlertEvent{
			ID:         ev.ID,
			RuleID:     ev.RuleID,
			RuleName:   ruleName,
			NodeID:     cloneInt64Ptr(ev.NodeID),
			NodeName:   nodeName,
			State:      ev.State,
			Severity:   severity,
			Value:      ev.Value,
			Message:    ev.Message,
			FiredAt:    ev.FiredAt,
			ResolvedAt: cloneTimePtr(ev.ResolvedAt),
		})
	}
	return out, nil
}

func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func clampInt64ToUint64(v int64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneTimePtr(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
