package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

// Supported alert metrics evaluated by AlertEngine.
const (
	MetricCPUPct               = "cpu_pct"
	MetricMemUsedPct           = "mem_used_pct"
	MetricNetRxBps             = "net_rx_bps"
	MetricNetTxBps             = "net_tx_bps"
	MetricDiskUsedPct          = "disk_used_pct"
	MetricLoad1                = "load1"
	MetricNodeDown             = "node_down"
	MetricXrayDown             = "xray_down"
	MetricTransitDown          = "transit_down"
	MetricTransitDegraded      = "transit_degraded"
	MetricIPUnhealthy          = "ip_unhealthy"
	MetricCertExpiryDays       = "cert_expiry_days"
	MetricMirrorDown           = "mirror_down"
	MetricMirrorCertExpiryDays = "mirror_cert_expiry_days"
)

// Supported comparison operators for AlertRule.
const (
	OpGT  = ">"
	OpGTE = ">="
	OpLT  = "<"
	OpLTE = "<="
	OpEQ  = "=="
)

// Supported alert severities.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Supported alert event states.
const (
	AlertStateFiring   = "firing"
	AlertStateResolved = "resolved"
)

// Supported alert mute modes.
const (
	MuteModeDuration      = "duration"
	MuteModeUntilResolved = "until_resolved"
)

// TimeseriesRange identifies a supported chart lookback window.
type TimeseriesRange string

const (
	Range1h  TimeseriesRange = "1h"
	Range6h  TimeseriesRange = "6h"
	Range24h TimeseriesRange = "24h"
	Range7d  TimeseriesRange = "7d"
)

// NodeTarget describes a cluster node eligible for metrics polling.
type NodeTarget struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Enabled          bool   `json:"enabled"`
	CoreUnconfigured bool   `json:"core_unconfigured,omitempty"`
}

// TrafficAccountingMode identifies whether a NodeTrafficSnapshot carries stateless
// cumulative Xray counters or legacy incremental deltas.
type TrafficAccountingMode string

const (
	// TrafficAccountingModeLegacy carries incremental deltas computed by a legacy agent.
	TrafficAccountingModeLegacy TrafficAccountingMode = "legacy"
	// TrafficAccountingModeCumulative carries raw cumulative Xray counters reconciled on waygated.
	TrafficAccountingModeCumulative TrafficAccountingMode = "cumulative"
)

// TrafficDelta represents incremental per-user Xray traffic counters collected since the last poll.
type TrafficDelta struct {
	Username      string `json:"username"`
	UploadBytes   int64  `json:"upload_bytes"`
	DownloadBytes int64  `json:"download_bytes"`
}

// NodeTrafficSnapshot carries per-node traffic counters (cumulative or legacy) from a
// single polling cycle for atomic reconciliation by a NodeTrafficHandler.
type NodeTrafficSnapshot struct {
	NodeID               int64                 `json:"node_id"`
	Mode                 TrafficAccountingMode `json:"mode"`
	CoreInstanceID       string                `json:"core_instance_id,omitempty"`
	Counters             []TrafficDelta        `json:"counters,omitempty"`
	MarkBaselineSeedNeed bool                  `json:"mark_baseline_seed_need,omitempty"`
}

// UserOnlineIP represents the latest active client IP observed for an Xray user email on a node.
type UserOnlineIP struct {
	Username string `json:"username"`
	IP       string `json:"ip"`
	LastSeen int64  `json:"last_seen,omitempty"`
}

// NodeSnapshot is the point-in-time health, resource, and traffic snapshot of a single node.
type NodeSnapshot struct {
	NodeID               int64                     `json:"node_id"`
	NodeName             string                    `json:"node_name"`
	Timestamp            int64                     `json:"timestamp"`
	Reachable            bool                      `json:"reachable"`
	XrayUp               bool                      `json:"xray_up"`
	CoreRunning          bool                      `json:"core_running,omitempty"`
	CoreUnconfigured     bool                      `json:"core_unconfigured,omitempty"`
	AgentVersion         string                    `json:"agent_version,omitempty"`
	InstalledCores       []proto.InstalledCoreInfo `json:"installed_cores,omitempty"`
	TransitOK            bool                      `json:"transit_ok"`
	TransitDegraded      bool                      `json:"transit_degraded,omitempty"`
	TransitDetail        string                    `json:"transit_detail,omitempty"`
	IPHealthy            bool                      `json:"ip_healthy"`
	ActiveUsers          int                       `json:"active_users"`
	CPUPct               float64                   `json:"cpu_pct"`
	MemUsedBytes         uint64                    `json:"mem_used_bytes"`
	MemTotalBytes        uint64                    `json:"mem_total_bytes"`
	NetRxBps             uint64                    `json:"net_rx_bps"`
	NetTxBps             uint64                    `json:"net_tx_bps"`
	DiskUsedPct          float64                   `json:"disk_used_pct"`
	Load1                float64                   `json:"load1"`
	CertExpiryDays       *float64                  `json:"cert_expiry_days,omitempty"`
	MirrorsUnconfigured  bool                      `json:"mirrors_unconfigured,omitempty"`
	MirrorDown           *bool                     `json:"mirror_down,omitempty"`
	MirrorCertExpiryDays *float64                  `json:"mirror_cert_expiry_days,omitempty"`
	UserTraffic          []TrafficDelta            `json:"user_traffic,omitempty"`
	TrafficSnapshot      *NodeTrafficSnapshot      `json:"-"`
	UserOnlineIPs        []UserOnlineIP            `json:"user_online_ips,omitempty"`
	Error                string                    `json:"error,omitempty"`
}

// MemUsedPct returns memory utilization in the [0, 100] percent range.
func (s NodeSnapshot) MemUsedPct() float64 {
	return memUsedPct(s.MemUsedBytes, s.MemTotalBytes)
}

// ToSample converts a NodeSnapshot into a persistent Sample matching metric_samples.
func (s NodeSnapshot) ToSample() Sample {
	activeUsers := s.ActiveUsers
	if activeUsers < 0 {
		activeUsers = 0
	}
	return Sample{
		NodeID:        s.NodeID,
		Timestamp:     s.Timestamp,
		CPUPct:        finiteOrZero(s.CPUPct),
		MemUsedBytes:  s.MemUsedBytes,
		MemTotalBytes: s.MemTotalBytes,
		NetRxBps:      s.NetRxBps,
		NetTxBps:      s.NetTxBps,
		DiskUsedPct:   finiteOrZero(s.DiskUsedPct),
		Load1:         finiteOrZero(s.Load1),
		XrayUp:        s.XrayUp,
		ActiveUsers:   activeUsers,
	}
}

// Sample maps cleanly to the PostgreSQL metric_samples table.
type Sample struct {
	ID            int64   `json:"id,omitempty"`
	NodeID        int64   `json:"node_id"`
	Timestamp     int64   `json:"ts"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  uint64  `json:"mem_used_bytes"`
	MemTotalBytes uint64  `json:"mem_total_bytes"`
	NetRxBps      uint64  `json:"net_rx_bps"`
	NetTxBps      uint64  `json:"net_tx_bps"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Load1         float64 `json:"load1"`
	XrayUp        bool    `json:"xray_up"`
	ActiveUsers   int     `json:"active_users"`
}

// AggregatedPoint represents a downsampled time bucket of metrics for UI charts.
type AggregatedPoint struct {
	Timestamp     int64   `json:"ts"`
	SampleCount   int     `json:"sample_count"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  uint64  `json:"mem_used_bytes"`
	MemTotalBytes uint64  `json:"mem_total_bytes"`
	MemUsedPct    float64 `json:"mem_used_pct"`
	NetRxBps      uint64  `json:"net_rx_bps"`
	NetTxBps      uint64  `json:"net_tx_bps"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Load1         float64 `json:"load1"`
	XrayUpRatio   float64 `json:"xray_up_ratio"`
	ActiveUsers   int     `json:"active_users"`
}

// AlertRule defines a threshold-based alert condition persisted in alert_rules.
type AlertRule struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Metric      string     `json:"metric"`
	Operator    string     `json:"operator"`
	Threshold   float64    `json:"threshold"`
	DurationSec int        `json:"duration_sec"`
	Severity    string     `json:"severity"`
	Enabled     bool       `json:"enabled"`
	MutedUntil  *time.Time `json:"muted_until,omitempty"`
}

// IsMuted reports whether notifications for this rule are muted at now.
func (r AlertRule) IsMuted(now time.Time) bool {
	if r.MutedUntil == nil {
		return false
	}
	return now.Before(*r.MutedUntil)
}

// Validate checks AlertRule fields fail-closed.
func (r AlertRule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("alert rule name must not be empty")
	}
	if !IsValidMetric(r.Metric) {
		return fmt.Errorf("unsupported alert metric %q", r.Metric)
	}
	if !IsValidOperator(r.Operator) {
		return fmt.Errorf("unsupported alert operator %q", r.Operator)
	}
	if math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
		return errors.New("alert rule threshold must be finite")
	}
	if r.DurationSec < 0 {
		return errors.New("alert rule duration_sec must be non-negative")
	}
	if !IsValidSeverity(r.Severity) {
		return fmt.Errorf("unsupported alert severity %q", r.Severity)
	}
	return nil
}

// AlertEvent represents a firing or resolved alert occurrence persisted in alert_events.
type AlertEvent struct {
	ID         int64      `json:"id"`
	RuleID     int64      `json:"rule_id"`
	RuleName   string     `json:"rule_name"`
	NodeID     *int64     `json:"node_id,omitempty"`
	NodeName   string     `json:"node_name"`
	State      string     `json:"state"`
	Severity   string     `json:"severity"`
	Value      float64    `json:"value"`
	Message    string     `json:"message"`
	FiredAt    time.Time  `json:"fired_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

// AlertMute represents an active or expired mute targeting a rule, a node, or both.
type AlertMute struct {
	ID         int64      `json:"id"`
	RuleID     *int64     `json:"rule_id,omitempty"`
	NodeID     *int64     `json:"node_id,omitempty"`
	Mode       string     `json:"mode"`
	MutedUntil *time.Time `json:"muted_until,omitempty"`
}

// IsActive reports whether this mute suppresses notifications at now.
func (m AlertMute) IsActive(now time.Time) bool {
	if m.Mode == MuteModeUntilResolved {
		return true
	}
	if m.Mode == MuteModeDuration && m.MutedUntil != nil {
		return now.Before(*m.MutedUntil)
	}
	return false
}

// Matches reports whether this mute applies to the given ruleID and optional nodeID.
func (m AlertMute) Matches(ruleID int64, nodeID *int64) bool {
	if m.RuleID == nil && m.NodeID == nil {
		return false
	}
	if m.RuleID != nil && *m.RuleID != ruleID {
		return false
	}
	if m.NodeID != nil {
		if nodeID == nil || *m.NodeID != *nodeID {
			return false
		}
	}
	return true
}

// SnapshotFetcher lists managed nodes and retrieves point-in-time node snapshots.
type SnapshotFetcher interface {
	ListNodes(ctx context.Context) ([]NodeTarget, error)
	FetchSnapshot(ctx context.Context, node NodeTarget) (NodeSnapshot, error)
}

// CyclePreparer is an optional SnapshotFetcher extension that preloads
// cycle-scoped cluster state (such as nodes, chains, and gateways) once per
// CollectOnce pass instead of re-querying it inside each per-node FetchSnapshot.
type CyclePreparer interface {
	PrepareCycle(ctx context.Context) (context.Context, error)
}

// SampleStore persists and queries time-series metric samples.
type SampleStore interface {
	InsertSample(ctx context.Context, sample Sample) error
	ListSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]Sample, error)
	DeleteSamplesBefore(ctx context.Context, cutoffTS int64) (int64, error)
}

// BatchSampleStore is an optional SampleStore extension that persists a cycle's
// metric samples in a single batch operation (e.g., PostgreSQL COPY).
type BatchSampleStore interface {
	InsertSamples(ctx context.Context, samples []Sample) error
}

// AggregatedSampleStore is an optional SampleStore extension that computes downsampled
// timeseries buckets directly in the database instead of loading raw rows into memory.
type AggregatedSampleStore interface {
	QueryAggregatedSamples(ctx context.Context, nodeID, fromTS, toTS, bucketSec int64) ([]AggregatedPoint, error)
}

// AlertStore persists alert rules and alert event lifecycles.
type AlertStore interface {
	ListAlertRules(ctx context.Context) ([]AlertRule, error)
	ListActiveAlertEvents(ctx context.Context) ([]AlertEvent, error)
	CreateAlertEvent(ctx context.Context, event AlertEvent) (int64, error)
	ResolveAlertEvent(ctx context.Context, eventID int64, resolvedAt time.Time, value float64, message string) error
}

// AlertMuteStore persists flexible alert mutes and clears until_resolved mutes on recovery.
type AlertMuteStore interface {
	ListAlertMutes(ctx context.Context) ([]AlertMute, error)
	ClearUntilResolvedMutes(ctx context.Context, ruleID int64, nodeID *int64) error
}

// TrafficHandler consumes incremental per-user traffic counters from node snapshots.
type TrafficHandler interface {
	ApplyTrafficDeltas(ctx context.Context, nodeID int64, ts int64, deltas []TrafficDelta) error
}

// NodeTrafficHandler is an optional TrafficHandler extension that consumes per-node
// cumulative or legacy traffic snapshots for atomic baseline and quota reconciliation.
type NodeTrafficHandler interface {
	ApplyNodeTraffic(ctx context.Context, ts int64, nodes []NodeTrafficSnapshot) error
}

// Notifier delivers alert state transitions (firing / resolved) to external channels.
type Notifier interface {
	SendAlert(ctx context.Context, event AlertEvent) error
}

// IsValidMetric reports whether metric is one of the supported alert metrics.
func IsValidMetric(metric string) bool {
	switch metric {
	case MetricCPUPct,
		MetricMemUsedPct,
		MetricNetRxBps,
		MetricNetTxBps,
		MetricDiskUsedPct,
		MetricLoad1,
		MetricNodeDown,
		MetricXrayDown,
		MetricTransitDown,
		MetricTransitDegraded,
		MetricIPUnhealthy,
		MetricCertExpiryDays,
		MetricMirrorDown,
		MetricMirrorCertExpiryDays:
		return true
	default:
		return false
	}
}

// IsValidOperator reports whether op is one of the supported comparison operators.
func IsValidOperator(op string) bool {
	switch op {
	case OpGT, OpGTE, OpLT, OpLTE, OpEQ:
		return true
	default:
		return false
	}
}

// IsValidSeverity reports whether severity is a supported alert severity level.
func IsValidSeverity(severity string) bool {
	switch severity {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	default:
		return false
	}
}

func memUsedPct(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	pct := (float64(used) / float64(total)) * 100.0
	if math.IsNaN(pct) || math.IsInf(pct, 0) || pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func finiteOrZero(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
