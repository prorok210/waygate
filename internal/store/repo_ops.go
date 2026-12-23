package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var metricSampleCopyColumns = []string{
	"node_id", "ts", "cpu_pct", "mem_used_bytes", "mem_total_bytes",
	"net_rx_bps", "net_tx_bps", "disk_used_pct", "load1", "xray_up", "active_users",
}

// InsertMetricSample persists a single node metric snapshot.
func (s *Store) InsertMetricSample(ctx context.Context, m *MetricSample) error {
	if m == nil || m.NodeID <= 0 || m.TS <= 0 {
		return fmt.Errorf("%w: metric sample node_id and ts > 0 are required", ErrInvalidInput)
	}
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO metric_samples(
			node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
			net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		m.NodeID, m.TS, m.CPUPct, m.MemUsedBytes, m.MemTotalBytes,
		m.NetRxBps, m.NetTxBps, m.DiskUsedPct, m.Load1, m.XrayUp, m.ActiveUsers,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: insert metric sample", err)
	}
	m.ID = id
	return nil
}

// InsertMetricSamples persists a batch of node metric snapshots using PostgreSQL COPY.
func (s *Store) InsertMetricSamples(ctx context.Context, samples []MetricSample) error {
	if len(samples) == 0 {
		return nil
	}
	for i := range samples {
		if samples[i].NodeID <= 0 || samples[i].TS <= 0 {
			return fmt.Errorf("%w: metric sample[%d] node_id and ts > 0 are required", ErrInvalidInput, i)
		}
	}
	_, err := s.pool.CopyFrom(
		ctx,
		pgx.Identifier{"metric_samples"},
		metricSampleCopyColumns,
		pgx.CopyFromSlice(len(samples), func(i int) ([]any, error) {
			m := samples[i]
			return []any{
				m.NodeID, m.TS, m.CPUPct, m.MemUsedBytes, m.MemTotalBytes,
				m.NetRxBps, m.NetTxBps, m.DiskUsedPct, m.Load1, m.XrayUp, m.ActiveUsers,
			}, nil
		}),
	)
	if err != nil {
		return mapDBError("store: insert metric samples", err)
	}
	return nil
}

// ListMetricSamples fetches raw metric samples for a node within [fromTS, toTS] ordered by ts ASC.
func (s *Store) ListMetricSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]MetricSample, error) {
	if toTS < fromTS {
		return nil, fmt.Errorf("%w: toTS must be >= fromTS", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
		       net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		FROM metric_samples
		WHERE node_id = $1 AND ts >= $2 AND ts <= $3
		ORDER BY ts ASC, id ASC`,
		nodeID, fromTS, toTS)
	if err != nil {
		return nil, mapDBError("store: list metric samples", err)
	}
	defer rows.Close()

	var out []MetricSample
	for rows.Next() {
		var m MetricSample
		if err := rows.Scan(
			&m.ID, &m.NodeID, &m.TS, &m.CPUPct, &m.MemUsedBytes, &m.MemTotalBytes,
			&m.NetRxBps, &m.NetTxBps, &m.DiskUsedPct, &m.Load1, &m.XrayUp, &m.ActiveUsers,
		); err != nil {
			return nil, fmt.Errorf("store: scan metric sample: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate metric samples: %w", err)
	}
	return out, nil
}

// GetLatestMetricSample returns the single most recent metric sample for a node
// ordered by (ts DESC, id DESC), or ErrNotFound when no samples exist.
func (s *Store) GetLatestMetricSample(ctx context.Context, nodeID int64) (*MetricSample, error) {
	var m MetricSample
	err := s.pool.QueryRow(ctx, `
		SELECT id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
		       net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		FROM metric_samples
		WHERE node_id = $1
		ORDER BY ts DESC, id DESC
		LIMIT 1`, nodeID).Scan(
		&m.ID, &m.NodeID, &m.TS, &m.CPUPct, &m.MemUsedBytes, &m.MemTotalBytes,
		&m.NetRxBps, &m.NetTxBps, &m.DiskUsedPct, &m.Load1, &m.XrayUp, &m.ActiveUsers,
	)
	if err != nil {
		return nil, mapDBError("store: get latest metric sample", err)
	}
	return &m, nil
}

// QueryAggregatedMetrics downsamples metric_samples for a node over [fromTS, toTS]
// into fixed-size buckets of bucketSec seconds.
func (s *Store) QueryAggregatedMetrics(ctx context.Context, nodeID int64, fromTS, toTS, bucketSec int64) ([]AggregatedMetricBucket, error) {
	if bucketSec <= 0 {
		return nil, fmt.Errorf("%w: bucketSec must be > 0", ErrInvalidInput)
	}
	if toTS < fromTS {
		return nil, fmt.Errorf("%w: toTS must be >= fromTS", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT
			node_id,
			(ts / $1::bigint) * $1::bigint AS bucket_ts,
			COUNT(*) AS sample_count,
			AVG(cpu_pct) AS avg_cpu_pct,
			MAX(cpu_pct) AS max_cpu_pct,
			CAST(ROUND(AVG(mem_used_bytes)) AS BIGINT) AS avg_mem_used_bytes,
			MAX(mem_total_bytes) AS max_mem_total_bytes,
			CAST(ROUND(AVG(net_rx_bps)) AS BIGINT) AS avg_net_rx_bps,
			CAST(ROUND(AVG(net_tx_bps)) AS BIGINT) AS avg_net_tx_bps,
			AVG(disk_used_pct) AS avg_disk_used_pct,
			AVG(load1) AS avg_load1,
			AVG(CASE WHEN xray_up THEN 1.0 ELSE 0.0 END)::double precision AS xray_up_ratio,
			MAX(active_users) AS max_active_users
		FROM metric_samples
		WHERE node_id = $2 AND ts >= $3 AND ts <= $4
		GROUP BY node_id, (ts / $1::bigint) * $1::bigint
		ORDER BY bucket_ts ASC`,
		bucketSec, nodeID, fromTS, toTS)
	if err != nil {
		return nil, mapDBError("store: query aggregated metrics", err)
	}
	defer rows.Close()

	var out []AggregatedMetricBucket
	for rows.Next() {
		var b AggregatedMetricBucket
		if err := rows.Scan(
			&b.NodeID, &b.BucketTS, &b.SampleCount,
			&b.AvgCPUPct, &b.MaxCPUPct,
			&b.AvgMemUsedBytes, &b.MaxMemTotalBytes,
			&b.AvgNetRxBps, &b.AvgNetTxBps,
			&b.AvgDiskUsedPct, &b.AvgLoad1,
			&b.XrayUpRatio, &b.MaxActiveUsers,
		); err != nil {
			return nil, fmt.Errorf("store: scan aggregated metric bucket: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate aggregated metrics: %w", err)
	}
	return out, nil
}

// DefaultPruneBatchSize bounds the number of rows deleted per SQL statement
// during retention pruning to avoid long locks, WAL bursts, and autovacuum stalls.
const DefaultPruneBatchSize = 5000

func normalizePruneBatchSize(batchSize int) int {
	if batchSize <= 0 {
		return DefaultPruneBatchSize
	}
	return batchSize
}

func (s *Store) execBatchedDelete(ctx context.Context, op, query string, cutoff any, batchSize int) (int64, error) {
	limit := normalizePruneBatchSize(batchSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		tag, err := s.pool.Exec(ctx, query, cutoff, limit)
		if err != nil {
			return total, mapDBError(op, err)
		}
		n := tag.RowsAffected()
		total += n
		if n < int64(limit) {
			return total, nil
		}
	}
}

// PruneMetricSamples deletes samples with ts < beforeTS in bounded chunks and returns the total removed.
func (s *Store) PruneMetricSamples(ctx context.Context, beforeTS int64) (int64, error) {
	return s.PruneMetricSamplesBatched(ctx, beforeTS, DefaultPruneBatchSize)
}

// PruneMetricSamplesBeforeTime deletes metric samples with sampled_at < before (UTC) in bounded chunks.
func (s *Store) PruneMetricSamplesBeforeTime(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneMetricSamples(ctx, utcTime(before).Unix())
}

// PruneMetricSamplesBatched deletes samples with ts < beforeTS using at most batchSize rows per SQL statement.
func (s *Store) PruneMetricSamplesBatched(ctx context.Context, beforeTS int64, batchSize int) (int64, error) {
	return s.execBatchedDelete(
		ctx,
		"store: prune metric samples",
		`DELETE FROM metric_samples
		 WHERE id IN (
			 SELECT id FROM metric_samples
			 WHERE ts < $1
			 ORDER BY ts ASC, id ASC
			 LIMIT $2
		 )`,
		beforeTS,
		batchSize,
	)
}

func ptrNonEmptyString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptrPositiveInt64(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

const alertRuleSelectColumns = `
	r.id, r.name, r.metric, r.operator, r.threshold, r.duration_sec, r.severity,
	r.enabled, r.is_builtin, r.builtin_key,
	(
		SELECT MAX(am.muted_until)
		FROM alert_mutes am
		WHERE am.rule_id = r.id
		  AND am.node_id IS NULL
		  AND am.mode = 'duration'
		  AND am.muted_until > NOW()
	) AS muted_until`

// CreateAlertRule inserts a new alert rule and, when MutedUntil is set, records
// a matching rule-wide duration mute in alert_mutes as the single source of truth.
func (s *Store) CreateAlertRule(ctx context.Context, r *AlertRule) error {
	if r == nil || r.Name == "" || r.Metric == "" || r.Operator == "" {
		return fmt.Errorf("%w: alert rule name, metric, and operator are required", ErrInvalidInput)
	}
	if r.Severity == "" {
		r.Severity = "warning"
	}
	r.MutedUntil = utcPtrTime(r.MutedUntil)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create alert rule tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO alert_rules(
			name, metric, operator, threshold, duration_sec, severity,
			enabled, is_builtin, builtin_key
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		r.Name, r.Metric, r.Operator, r.Threshold, r.DurationSec, r.Severity,
		r.Enabled, r.IsBuiltin, ptrNonEmptyString(r.BuiltinKey),
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create alert rule", err)
	}
	if r.MutedUntil != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO alert_mutes(rule_id, node_id, mode, muted_until, reason, created_by, created_at)
			VALUES($1, NULL, 'duration', $2, 'Rule mute', 'rule_api', $3)`,
			id, *r.MutedUntil, nowUTC()); err != nil {
			return mapDBError("store: create alert rule mute", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit create alert rule tx: %w", err)
	}
	committed = true
	r.ID = id
	return nil
}

func scanAlertRule(scanner pgx.Row) (*AlertRule, error) {
	var (
		r          AlertRule
		builtinKey *string
	)
	if err := scanner.Scan(
		&r.ID, &r.Name, &r.Metric, &r.Operator, &r.Threshold,
		&r.DurationSec, &r.Severity, &r.Enabled, &r.IsBuiltin, &builtinKey, &r.MutedUntil,
	); err != nil {
		return nil, err
	}
	if builtinKey != nil {
		r.BuiltinKey = *builtinKey
	}
	r.MutedUntil = utcPtrTime(r.MutedUntil)
	return &r, nil
}

// GetAlertRuleByID fetches an alert rule by ID.
func (s *Store) GetAlertRuleByID(ctx context.Context, id int64) (*AlertRule, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+alertRuleSelectColumns+`
		FROM alert_rules r WHERE r.id = $1`, id)
	r, err := scanAlertRule(row)
	if err != nil {
		return nil, mapDBError("store: get alert rule by id", err)
	}
	return r, nil
}

// GetAlertRuleByName fetches an alert rule by unique name.
func (s *Store) GetAlertRuleByName(ctx context.Context, name string) (*AlertRule, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+alertRuleSelectColumns+`
		FROM alert_rules r WHERE r.name = $1`, name)
	r, err := scanAlertRule(row)
	if err != nil {
		return nil, mapDBError("store: get alert rule by name", err)
	}
	return r, nil
}

// GetAlertRuleByBuiltinKey fetches a built-in alert rule by its unique builtin_key.
func (s *Store) GetAlertRuleByBuiltinKey(ctx context.Context, key string) (*AlertRule, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("%w: builtin_key is required", ErrInvalidInput)
	}
	row := s.pool.QueryRow(ctx, `
		SELECT `+alertRuleSelectColumns+`
		FROM alert_rules r WHERE r.builtin_key = $1`, key)
	r, err := scanAlertRule(row)
	if err != nil {
		return nil, mapDBError("store: get alert rule by builtin key", err)
	}
	return r, nil
}

// ListAlertRules returns all alert rules (optionally only enabled ones) ordered by id ASC.
func (s *Store) ListAlertRules(ctx context.Context, enabledOnly bool) ([]AlertRule, error) {
	query := `SELECT ` + alertRuleSelectColumns + ` FROM alert_rules r`
	if enabledOnly {
		query += ` WHERE r.enabled = TRUE`
	}
	query += ` ORDER BY r.id ASC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, mapDBError("store: list alert rules", err)
	}
	defer rows.Close()

	var out []AlertRule
	for rows.Next() {
		r, err := scanAlertRule(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan alert rule: %w", err)
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate alert rules: %w", err)
	}
	return out, nil
}

// UpdateAlertRule updates an existing alert rule's definition without altering alert_mutes.
func (s *Store) UpdateAlertRule(ctx context.Context, r *AlertRule) error {
	if r == nil || r.ID <= 0 {
		return fmt.Errorf("%w: alert rule id is required", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE alert_rules SET
			name = $1, metric = $2, operator = $3, threshold = $4,
			duration_sec = $5, severity = $6, enabled = $7
		WHERE id = $8`,
		r.Name, r.Metric, r.Operator, r.Threshold,
		r.DurationSec, r.Severity, r.Enabled, r.ID,
	)
	if err != nil {
		return mapDBError("store: update alert rule", err)
	}
	return requireAffected(tag)
}

// UpdateAlertRuleWithMute updates an alert rule definition and, when setMute is true,
// atomically replaces or clears its rule-wide duration mutes in the same transaction.
func (s *Store) UpdateAlertRuleWithMute(ctx context.Context, r *AlertRule, setMute bool, mutedUntil *time.Time) error {
	if r == nil || r.ID <= 0 {
		return fmt.Errorf("%w: alert rule id is required", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin update alert rule tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE alert_rules SET
			name = $1, metric = $2, operator = $3, threshold = $4,
			duration_sec = $5, severity = $6, enabled = $7
		WHERE id = $8`,
		r.Name, r.Metric, r.Operator, r.Threshold,
		r.DurationSec, r.Severity, r.Enabled, r.ID,
	)
	if err != nil {
		return mapDBError("store: update alert rule", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if setMute {
		if err := setAlertRuleMuteTx(ctx, tx, r.ID, mutedUntil); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit update alert rule tx: %w", err)
	}
	committed = true
	return nil
}

func setAlertRuleMuteTx(ctx context.Context, tx pgx.Tx, id int64, mutedUntil *time.Time) error {
	if _, err := tx.Exec(ctx, `DELETE FROM alert_mutes WHERE rule_id = $1 AND node_id IS NULL AND mode = 'duration'`, id); err != nil {
		return mapDBError("store: replace alert rule duration mute", err)
	}
	if mutedUntil == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO alert_mutes(rule_id, node_id, mode, muted_until, reason, created_by, created_at)
		VALUES($1, NULL, 'duration', $2, 'Rule mute', 'rule_api', $3)`,
		id, utcTime(*mutedUntil), nowUTC()); err != nil {
		return mapDBError("store: insert alert rule duration mute", err)
	}
	return nil
}

// SetAlertRuleMute replaces or clears rule-wide duration mutes for id in alert_mutes.
func (s *Store) SetAlertRuleMute(ctx context.Context, id int64, mutedUntil *time.Time) error {
	if id <= 0 {
		return fmt.Errorf("%w: alert rule id is required", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin set alert rule mute tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM alert_rules WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return mapDBError("store: lock alert rule for mute", err)
	}
	if err := setAlertRuleMuteTx(ctx, tx, id, mutedUntil); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit set alert rule mute tx: %w", err)
	}
	committed = true
	return nil
}

// DeleteAlertRule deletes an alert rule by ID (cascading to alert_events).
func (s *Store) DeleteAlertRule(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete alert rule", err)
	}
	return requireAffected(tag)
}

// CreateAlertEvent inserts a new alert event.
func (s *Store) CreateAlertEvent(ctx context.Context, e *AlertEvent) error {
	if e == nil || e.State == "" {
		return fmt.Errorf("%w: alert event state is required", ErrInvalidInput)
	}
	if e.Source == "" {
		e.Source = AlertSourceRule
	}
	if e.Source != AlertSourceRule && e.Source != AlertSourceWebhook {
		return fmt.Errorf("%w: alert event source must be 'rule' or 'webhook'", ErrInvalidInput)
	}
	if e.Source == AlertSourceRule && e.RuleID <= 0 {
		return fmt.Errorf("%w: alert event rule_id > 0 is required for rule events", ErrInvalidInput)
	}
	if e.Source == AlertSourceWebhook && e.RuleID < 0 {
		return fmt.Errorf("%w: alert event rule_id must be >= 0", ErrInvalidInput)
	}
	if e.MetaJSON == "" {
		e.MetaJSON = "{}"
	}
	if e.FiredAt.IsZero() {
		e.FiredAt = nowUTC()
	} else {
		e.FiredAt = utcTime(e.FiredAt)
	}
	e.ResolvedAt = utcPtrTime(e.ResolvedAt)

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO alert_events(
			rule_id, node_id, source, rule_name, severity, state,
			value, message, meta_json, fired_at, resolved_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11)
		RETURNING id`,
		ptrPositiveInt64(e.RuleID), e.NodeID, e.Source, e.RuleName, e.Severity, e.State,
		e.Value, e.Message, e.MetaJSON, e.FiredAt, e.ResolvedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create alert event", err)
	}
	e.ID = id
	return nil
}

const alertEventSelectColumns = `id, rule_id, node_id, source, rule_name, severity, state, value, message, meta_json::text, fired_at, resolved_at`

func scanAlertEvent(scanner pgx.Row) (*AlertEvent, error) {
	var (
		e      AlertEvent
		ruleID *int64
	)
	if err := scanner.Scan(
		&e.ID, &ruleID, &e.NodeID, &e.Source, &e.RuleName, &e.Severity,
		&e.State, &e.Value, &e.Message, &e.MetaJSON, &e.FiredAt, &e.ResolvedAt,
	); err != nil {
		return nil, err
	}
	if ruleID != nil {
		e.RuleID = *ruleID
	}
	e.MetaJSON = compactJSON(e.MetaJSON)
	e.FiredAt = utcTime(e.FiredAt)
	e.ResolvedAt = utcPtrTime(e.ResolvedAt)
	return &e, nil
}

// GetAlertEventByID fetches an alert event by ID.
func (s *Store) GetAlertEventByID(ctx context.Context, id int64) (*AlertEvent, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+alertEventSelectColumns+` FROM alert_events WHERE id = $1`, id)
	e, err := scanAlertEvent(row)
	if err != nil {
		return nil, mapDBError("store: get alert event by id", err)
	}
	return e, nil
}

// GetFiringAlertEvent returns the active firing event for (ruleID, nodeID), if any.
func (s *Store) GetFiringAlertEvent(ctx context.Context, ruleID int64, nodeID *int64) (*AlertEvent, error) {
	var row pgx.Row
	if nodeID == nil {
		row = s.pool.QueryRow(ctx, `
			SELECT `+alertEventSelectColumns+`
			FROM alert_events
			WHERE rule_id = $1 AND node_id IS NULL AND source = 'rule' AND state = 'firing'
			ORDER BY fired_at DESC, id DESC LIMIT 1`, ruleID)
	} else {
		row = s.pool.QueryRow(ctx, `
			SELECT `+alertEventSelectColumns+`
			FROM alert_events
			WHERE rule_id = $1 AND node_id = $2 AND source = 'rule' AND state = 'firing'
			ORDER BY fired_at DESC, id DESC LIMIT 1`, ruleID, *nodeID)
	}
	e, err := scanAlertEvent(row)
	if err != nil {
		return nil, mapDBError("store: get firing alert event", err)
	}
	return e, nil
}

// ListAlertEvents lists alert events optionally filtered by state ("firing" | "resolved").
func (s *Store) ListAlertEvents(ctx context.Context, state string, limit int) ([]AlertEvent, error) {
	return s.ListAlertEventsFiltered(ctx, state, "", limit)
}

// ListAlertEventsFiltered lists alert events optionally filtered by state ("firing" | "resolved")
// and source ("rule" | "webhook").
func (s *Store) ListAlertEventsFiltered(ctx context.Context, state, source string, limit int) ([]AlertEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	if source != "" && source != AlertSourceRule && source != AlertSourceWebhook {
		return nil, fmt.Errorf("%w: alert event source must be 'rule' or 'webhook'", ErrInvalidInput)
	}

	var (
		b        strings.Builder
		args     []any
		hasWhere bool
	)
	b.WriteString(`SELECT ` + alertEventSelectColumns + ` FROM alert_events`)
	addClause := func(col string, val any) {
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		args = append(args, val)
		fmt.Fprintf(&b, `%s = $%d`, col, len(args))
	}
	if state != "" {
		addClause("state", state)
	}
	if source != "" {
		addClause("source", source)
	}
	args = append(args, limit)
	fmt.Fprintf(&b, ` ORDER BY fired_at DESC, id DESC LIMIT $%d`, len(args))

	rows, err := s.pool.Query(ctx, b.String(), args...)
	if err != nil {
		return nil, mapDBError("store: list alert events", err)
	}
	defer rows.Close()

	var out []AlertEvent
	for rows.Next() {
		e, err := scanAlertEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan alert event: %w", err)
		}
		out = append(out, *e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate alert events: %w", err)
	}
	return out, nil
}

// ResolveAlertEvent marks an alert event as resolved.
func (s *Store) ResolveAlertEvent(ctx context.Context, id int64, resolvedAt time.Time) error {
	if resolvedAt.IsZero() {
		resolvedAt = nowUTC()
	} else {
		resolvedAt = utcTime(resolvedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE alert_events SET state = 'resolved', resolved_at = $1 WHERE id = $2`,
		resolvedAt, id)
	if err != nil {
		return mapDBError("store: resolve alert event", err)
	}
	return requireAffected(tag)
}

// PruneResolvedAlertEvents deletes resolved alert_events older than before in bounded chunks,
// preserving all currently firing alert events regardless of age.
func (s *Store) PruneResolvedAlertEvents(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneResolvedAlertEventsBatched(ctx, before, DefaultPruneBatchSize)
}

// PruneResolvedAlertEventsBatched deletes resolved alert_events with COALESCE(resolved_at, fired_at) < before
// using at most batchSize rows per SQL statement. Active firing alerts are never deleted.
func (s *Store) PruneResolvedAlertEventsBatched(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	return s.execBatchedDelete(
		ctx,
		"store: prune resolved alert events",
		`DELETE FROM alert_events
		 WHERE id IN (
			 SELECT id FROM alert_events
			 WHERE state = 'resolved' AND COALESCE(resolved_at, fired_at) < $1
			 ORDER BY COALESCE(resolved_at, fired_at) ASC, id ASC
			 LIMIT $2
		 )`,
		utcTime(before),
		batchSize,
	)
}

func validateAlertMute(m *AlertMute) error {
	if m == nil || (m.RuleID == nil && m.NodeID == nil) {
		return fmt.Errorf("%w: alert mute requires rule_id or node_id", ErrInvalidInput)
	}
	if m.RuleID != nil && *m.RuleID <= 0 {
		return fmt.Errorf("%w: alert mute rule_id must be > 0", ErrInvalidInput)
	}
	if m.NodeID != nil && *m.NodeID <= 0 {
		return fmt.Errorf("%w: alert mute node_id must be > 0", ErrInvalidInput)
	}
	switch m.Mode {
	case AlertMuteModeDuration:
		if m.MutedUntil == nil || m.MutedUntil.IsZero() {
			return fmt.Errorf("%w: muted_until is required for duration mute", ErrInvalidInput)
		}
	case AlertMuteModeUntilResolved:
		if m.MutedUntil != nil {
			return fmt.Errorf("%w: muted_until must be nil for until_resolved mute", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: alert mute mode must be 'duration' or 'until_resolved'", ErrInvalidInput)
	}
	return nil
}

// CreateAlertMute inserts a new alert mute for a rule, node, or (rule, node) pair.
func (s *Store) CreateAlertMute(ctx context.Context, m *AlertMute) error {
	if err := validateAlertMute(m); err != nil {
		return err
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = nowUTC()
	} else {
		m.CreatedAt = utcTime(m.CreatedAt)
	}
	m.MutedUntil = utcPtrTime(m.MutedUntil)

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO alert_mutes(rule_id, node_id, mode, muted_until, reason, created_by, created_at)
		VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		m.RuleID, m.NodeID, m.Mode, m.MutedUntil,
		m.Reason, m.CreatedBy, m.CreatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create alert mute", err)
	}
	m.ID = id
	return nil
}

func scanAlertMute(scanner pgx.Row) (*AlertMute, error) {
	var m AlertMute
	if err := scanner.Scan(
		&m.ID, &m.RuleID, &m.NodeID, &m.Mode, &m.MutedUntil, &m.Reason, &m.CreatedBy, &m.CreatedAt,
	); err != nil {
		return nil, err
	}
	m.MutedUntil = utcPtrTime(m.MutedUntil)
	m.CreatedAt = utcTime(m.CreatedAt)
	return &m, nil
}

// GetAlertMuteByID fetches an alert mute by ID.
func (s *Store) GetAlertMuteByID(ctx context.Context, id int64) (*AlertMute, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, rule_id, node_id, mode, muted_until, reason, created_by, created_at
		FROM alert_mutes WHERE id = $1`, id)
	m, err := scanAlertMute(row)
	if err != nil {
		return nil, mapDBError("store: get alert mute by id", err)
	}
	return m, nil
}

// ListAlertMutes returns alert mutes, optionally filtered to only mutes active at now.
func (s *Store) ListAlertMutes(ctx context.Context, activeOnly bool, now time.Time) ([]AlertMute, error) {
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	query := `SELECT id, rule_id, node_id, mode, muted_until, reason, created_by, created_at FROM alert_mutes`
	var args []any
	if activeOnly {
		query += ` WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > $1))`
		args = append(args, now)
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list alert mutes", err)
	}
	defer rows.Close()

	var out []AlertMute
	for rows.Next() {
		m, err := scanAlertMute(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan alert mute: %w", err)
		}
		out = append(out, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate alert mutes: %w", err)
	}
	return out, nil
}

// DeleteAlertMute deletes an alert mute by ID.
func (s *Store) DeleteAlertMute(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM alert_mutes WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete alert mute", err)
	}
	return requireAffected(tag)
}

// DeleteRuleWideAlertMutes removes all rule-wide (node_id IS NULL) alert_mutes rows for ruleID.
func (s *Store) DeleteRuleWideAlertMutes(ctx context.Context, ruleID int64) error {
	if ruleID <= 0 {
		return fmt.Errorf("%w: rule_id must be > 0", ErrInvalidInput)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM alert_mutes WHERE rule_id = $1 AND node_id IS NULL`, ruleID); err != nil {
		return mapDBError("store: delete rule-wide alert mutes", err)
	}
	return nil
}

// IsAlertMuted checks whether (ruleID, nodeID) is muted at now via any active
// alert_mutes row matching (ruleID, nil), (nil, nodeID), or (ruleID, nodeID).
func (s *Store) IsAlertMuted(ctx context.Context, ruleID *int64, nodeID *int64, now time.Time) (bool, error) {
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	if ruleID == nil && nodeID == nil {
		return false, nil
	}

	var (
		query string
		args  []any
	)
	switch {
	case ruleID != nil && nodeID != nil:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > $1))
			  AND ((rule_id = $2 AND node_id IS NULL) OR (rule_id IS NULL AND node_id = $3) OR (rule_id = $2 AND node_id = $3))
			LIMIT 1`
		args = []any{now, *ruleID, *nodeID}
	case ruleID != nil:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > $1))
			  AND rule_id = $2 AND node_id IS NULL
			LIMIT 1`
		args = []any{now, *ruleID}
	default:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > $1))
			  AND rule_id IS NULL AND node_id = $2
			LIMIT 1`
		args = []any{now, *nodeID}
	}

	var muted int
	err := s.pool.QueryRow(ctx, query, args...).Scan(&muted)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return false, mapDBError("store: check alert mutes", err)
}

// ClearUntilResolvedMutes removes mode='until_resolved' mutes cleared by an incident resolution.
func (s *Store) ClearUntilResolvedMutes(ctx context.Context, ruleID int64, nodeID *int64) (int64, error) {
	if ruleID <= 0 {
		return 0, fmt.Errorf("%w: rule_id must be > 0", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("store: begin clear until_resolved mutes: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var total int64
	if nodeID != nil {
		tag, err := tx.Exec(ctx, `
			DELETE FROM alert_mutes
			WHERE mode = 'until_resolved' AND rule_id = $1 AND node_id = $2`,
			ruleID, *nodeID,
		)
		if err != nil {
			return 0, mapDBError("store: clear exact until_resolved mute", err)
		}
		total += tag.RowsAffected()

		tag, err = tx.Exec(ctx, `
			DELETE FROM alert_mutes
			WHERE mode = 'until_resolved' AND rule_id IS NULL AND node_id = $1
			  AND NOT EXISTS (
				SELECT 1 FROM alert_events
				WHERE node_id = $1 AND source = 'rule' AND state = 'firing'
			  )`,
			*nodeID,
		)
		if err != nil {
			return 0, mapDBError("store: clear node until_resolved mute", err)
		}
		total += tag.RowsAffected()
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM alert_mutes
		WHERE mode = 'until_resolved' AND rule_id = $1 AND node_id IS NULL
		  AND NOT EXISTS (
			SELECT 1 FROM alert_events
			WHERE rule_id = $1 AND source = 'rule' AND state = 'firing'
		  )`,
		ruleID,
	)
	if err != nil {
		return 0, mapDBError("store: clear rule until_resolved mute", err)
	}
	total += tag.RowsAffected()

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("store: commit clear until_resolved mutes: %w", err)
	}
	committed = true
	return total, nil
}

// InsertIPCheck records a node IP probe result.
func (s *Store) InsertIPCheck(ctx context.Context, c *IPCheck) error {
	if c == nil || c.NodeID <= 0 || c.IP == "" || c.Family == "" || c.Port <= 0 {
		return fmt.Errorf("%w: ip check node_id, ip, family, and port are required", ErrInvalidInput)
	}
	if c.CheckedAt.IsZero() {
		c.CheckedAt = nowUTC()
	} else {
		c.CheckedAt = utcTime(c.CheckedAt)
	}

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO ip_checks(node_id, ip, family, port, ok, rtt_ms, detail, checked_at)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		c.NodeID, c.IP, c.Family, c.Port, c.OK,
		c.RTTMs, c.Detail, c.CheckedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: insert ip check", err)
	}
	c.ID = id
	return nil
}

func scanIPCheck(scanner pgx.Row) (*IPCheck, error) {
	var c IPCheck
	if err := scanner.Scan(
		&c.ID, &c.NodeID, &c.IP, &c.Family, &c.Port, &c.OK, &c.RTTMs, &c.Detail, &c.CheckedAt,
	); err != nil {
		return nil, err
	}
	c.CheckedAt = utcTime(c.CheckedAt)
	return &c, nil
}

// ListIPChecks returns recent IP checks for a node ordered by checked_at DESC.
func (s *Store) ListIPChecks(ctx context.Context, nodeID int64, limit int) ([]IPCheck, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM ip_checks
		WHERE node_id = $1
		ORDER BY checked_at DESC, id DESC
		LIMIT $2`, nodeID, limit)
	if err != nil {
		return nil, mapDBError("store: list ip checks", err)
	}
	defer rows.Close()

	var out []IPCheck
	for rows.Next() {
		c, err := scanIPCheck(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan ip check: %w", err)
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate ip checks: %w", err)
	}
	return out, nil
}

// ListAllIPChecks returns recent IP checks across all nodes ordered by checked_at DESC, id DESC.
func (s *Store) ListAllIPChecks(ctx context.Context, limit int) ([]IPCheck, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM ip_checks
		ORDER BY checked_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, mapDBError("store: list all ip checks", err)
	}
	defer rows.Close()

	var out []IPCheck
	for rows.Next() {
		c, err := scanIPCheck(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan ip check: %w", err)
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate all ip checks: %w", err)
	}
	return out, nil
}

// GetLatestIPChecks returns the single most recent check per (ip, family) for a node.
func (s *Store) GetLatestIPChecks(ctx context.Context, nodeID int64) ([]IPCheck, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM (
			SELECT DISTINCT ON (ip, family)
				id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
			FROM ip_checks
			WHERE node_id = $1
			ORDER BY ip ASC, family ASC, checked_at DESC, id DESC
		) AS latest
		ORDER BY family ASC, ip ASC`, nodeID)
	if err != nil {
		return nil, mapDBError("store: get latest ip checks", err)
	}
	defer rows.Close()

	var out []IPCheck
	for rows.Next() {
		c, err := scanIPCheck(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan latest ip check: %w", err)
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate latest ip checks: %w", err)
	}
	return out, nil
}

// PruneIPChecks removes IP check records older than before in bounded chunks.
func (s *Store) PruneIPChecks(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneIPChecksBatched(ctx, before, DefaultPruneBatchSize)
}

// PruneIPChecksBatched deletes ip_checks with checked_at < before using at most
// batchSize rows per SQL statement.
func (s *Store) PruneIPChecksBatched(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	return s.execBatchedDelete(
		ctx,
		"store: prune ip checks",
		`DELETE FROM ip_checks
		 WHERE id IN (
			 SELECT id FROM ip_checks
			 WHERE checked_at < $1
			 ORDER BY checked_at ASC, id ASC
			 LIMIT $2
		 )`,
		utcTime(before),
		batchSize,
	)
}

func normalizeProviderCategory(category string) (string, error) {
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		return "dns", nil
	}
	if cat != "dns" {
		return "", fmt.Errorf("%w: provider category must be 'dns'", ErrInvalidInput)
	}
	return cat, nil
}

// CreateProvider inserts a new DNS provider configuration.
func (s *Store) CreateProvider(ctx context.Context, p *Provider) error {
	if p == nil || p.Name == "" || p.Kind == "" {
		return fmt.Errorf("%w: provider name and kind are required", ErrInvalidInput)
	}
	category, err := normalizeProviderCategory(p.Category)
	if err != nil {
		return err
	}
	p.Category = category

	now := nowUTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	} else {
		p.CreatedAt = utcTime(p.CreatedAt)
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	} else {
		p.UpdatedAt = utcTime(p.UpdatedAt)
	}

	var id int64
	err = s.pool.QueryRow(ctx, `
		INSERT INTO providers(name, kind, config_enc, created_at, updated_at)
		VALUES($1, $2, $3, $4, $5)
		RETURNING id`,
		p.Name, p.Kind, p.ConfigEnc, p.CreatedAt, p.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create provider", err)
	}
	p.ID = id
	return nil
}

// CreateProviderWithSeal inserts a provider and, when sealConfig is non-nil, seals config_enc
// using the assigned provider ID within the same transaction.
func (s *Store) CreateProviderWithSeal(ctx context.Context, p *Provider, sealConfig func(providerID int64) (string, error)) error {
	if sealConfig == nil {
		return s.CreateProvider(ctx, p)
	}
	if p == nil || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Kind) == "" {
		return fmt.Errorf("%w: provider name and kind are required", ErrInvalidInput)
	}
	category, err := normalizeProviderCategory(p.Category)
	if err != nil {
		return err
	}
	p.Category = category

	now := nowUTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	} else {
		p.CreatedAt = utcTime(p.CreatedAt)
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	} else {
		p.UpdatedAt = utcTime(p.UpdatedAt)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin create provider", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO providers(name, kind, config_enc, created_at, updated_at)
		VALUES($1, $2, '', $3, $4)
		RETURNING id`,
		p.Name, p.Kind, p.CreatedAt, p.UpdatedAt,
	).Scan(&id); err != nil {
		return mapDBError("store: create provider", err)
	}
	enc, err := sealConfig(id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE providers SET config_enc = $1 WHERE id = $2`, enc, id); err != nil {
		return mapDBError("store: seal provider config", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit create provider", err)
	}
	p.ID = id
	p.ConfigEnc = enc
	return nil
}

const providerSelectColumns = `
	id, name, kind, config_enc, last_test_ok, last_test_at, last_test_detail, created_at, updated_at`

func scanProvider(scanner pgx.Row) (*Provider, error) {
	var p Provider
	if err := scanner.Scan(
		&p.ID, &p.Name, &p.Kind, &p.ConfigEnc,
		&p.LastTestOK, &p.LastTestAt, &p.LastTestDetail, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	p.Category = "dns"
	p.LastTestAt = utcPtrTime(p.LastTestAt)
	p.CreatedAt = utcTime(p.CreatedAt)
	p.UpdatedAt = utcTime(p.UpdatedAt)
	return &p, nil
}

// GetProviderByID fetches a provider by ID.
func (s *Store) GetProviderByID(ctx context.Context, id int64) (*Provider, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+providerSelectColumns+` FROM providers WHERE id = $1`, id)
	p, err := scanProvider(row)
	if err != nil {
		return nil, mapDBError("store: get provider by id", err)
	}
	return p, nil
}

// GetProviderByName fetches a provider by unique name.
func (s *Store) GetProviderByName(ctx context.Context, name string) (*Provider, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+providerSelectColumns+` FROM providers WHERE name = $1`, name)
	p, err := scanProvider(row)
	if err != nil {
		return nil, mapDBError("store: get provider by name", err)
	}
	return p, nil
}

// ListProviders returns all providers ordered by name ASC.
func (s *Store) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+providerSelectColumns+` FROM providers ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, mapDBError("store: list providers", err)
	}
	defer rows.Close()

	var out []Provider
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan provider: %w", err)
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate providers: %w", err)
	}
	return out, nil
}

// UpdateProvider updates an existing DNS provider's name, kind, encrypted config,
// and persisted connection test fields.
func (s *Store) UpdateProvider(ctx context.Context, p *Provider) error {
	if p == nil || p.ID <= 0 || p.Name == "" || p.Kind == "" {
		return fmt.Errorf("%w: provider id, name, and kind are required", ErrInvalidInput)
	}
	category, err := normalizeProviderCategory(p.Category)
	if err != nil {
		return err
	}
	p.Category = category
	p.UpdatedAt = nowUTC()
	p.LastTestAt = utcPtrTime(p.LastTestAt)

	tag, err := s.pool.Exec(ctx, `
		UPDATE providers
		SET name = $1, kind = $2, config_enc = $3,
		    last_test_ok = $4, last_test_at = $5, last_test_detail = $6, updated_at = $7
		WHERE id = $8`,
		p.Name, p.Kind, p.ConfigEnc,
		p.LastTestOK, p.LastTestAt, p.LastTestDetail,
		p.UpdatedAt, p.ID)
	if err != nil {
		return mapDBError("store: update provider", err)
	}
	return requireAffected(tag)
}

// UpdateProviderConnectionStatus records the latest connection test result for a provider
// without altering its configuration updated_at timestamp.
func (s *Store) UpdateProviderConnectionStatus(
	ctx context.Context,
	id int64,
	ok bool,
	testedAt time.Time,
	detail string,
) error {
	if id <= 0 {
		return fmt.Errorf("%w: provider id is required", ErrInvalidInput)
	}
	if testedAt.IsZero() {
		testedAt = nowUTC()
	} else {
		testedAt = utcTime(testedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE providers
		SET last_test_ok = $1, last_test_at = $2, last_test_detail = $3
		WHERE id = $4`,
		ok, testedAt, detail, id,
	)
	if err != nil {
		return mapDBError("store: update provider connection status", err)
	}
	return requireAffected(tag)
}

// DeleteProvider deletes a provider by ID.
func (s *Store) DeleteProvider(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM providers WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete provider", err)
	}
	return requireAffected(tag)
}

// AppendAuditLog inserts an immutable audit log entry.
func (s *Store) AppendAuditLog(ctx context.Context, a *AuditLog) error {
	if a == nil || a.Actor == "" || a.Action == "" {
		return fmt.Errorf("%w: audit_log actor and action are required", ErrInvalidInput)
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = nowUTC()
	} else {
		a.CreatedAt = utcTime(a.CreatedAt)
	}
	if a.MetaJSON == "" {
		a.MetaJSON = "{}"
	}

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO audit_log(actor, action, target_kind, target_id, meta_json, created_at)
		VALUES($1, $2, $3, $4, $5::jsonb, $6)
		RETURNING id`,
		a.Actor, a.Action, a.TargetKind, a.TargetID, a.MetaJSON, a.CreatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: append audit log", err)
	}
	a.ID = id
	return nil
}

func buildAuditLogQuery(filter AuditLogFilter, limit, offset int) (string, []any) {
	var (
		b    strings.Builder
		args []any
	)
	b.WriteString(`SELECT id, actor, action, target_kind, target_id, meta_json::text, created_at FROM audit_log`)
	hasWhere := false
	addFilter := func(col string, val string) {
		if val == "" {
			return
		}
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		args = append(args, val)
		fmt.Fprintf(&b, `%s = $%d`, col, len(args))
	}
	addFilter("actor", filter.Actor)
	addFilter("action", filter.Action)
	addFilter("target_kind", filter.TargetKind)
	addFilter("target_id", filter.TargetID)
	args = append(args, limit, offset)
	fmt.Fprintf(&b, ` ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	return b.String(), args
}

// ListAuditLogs returns audit log entries matching optional filter, newest first.
func (s *Store) ListAuditLogs(ctx context.Context, filter AuditLogFilter) ([]AuditLog, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query, args := buildAuditLogQuery(filter, limit, offset)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list audit logs", err)
	}
	defer rows.Close()

	var out []AuditLog
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.TargetKind, &a.TargetID, &a.MetaJSON, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: scan audit log: %w", err)
		}
		a.MetaJSON = compactJSON(a.MetaJSON)
		a.CreatedAt = utcTime(a.CreatedAt)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate audit logs: %w", err)
	}
	return out, nil
}

// PruneAuditLog deletes audit_log entries older than before in bounded chunks.
func (s *Store) PruneAuditLog(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneAuditLogBatched(ctx, before, DefaultPruneBatchSize)
}

// PruneAuditLogBatched deletes audit_log entries with created_at < before using at most
// batchSize rows per SQL statement.
func (s *Store) PruneAuditLogBatched(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	return s.execBatchedDelete(
		ctx,
		"store: prune audit log",
		`DELETE FROM audit_log
		 WHERE id IN (
			 SELECT id FROM audit_log
			 WHERE created_at < $1
			 ORDER BY created_at ASC, id ASC
			 LIMIT $2
		 )`,
		utcTime(before),
		batchSize,
	)
}
