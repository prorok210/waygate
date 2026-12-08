package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// InsertMetricSample persists a single node metric snapshot.
func (s *Store) InsertMetricSample(ctx context.Context, m *MetricSample) error {
	if m == nil || m.NodeID <= 0 || m.TS <= 0 {
		return fmt.Errorf("%w: metric sample node_id and ts > 0 are required", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO metric_samples(
			node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
			net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.NodeID, m.TS, m.CPUPct, m.MemUsedBytes, m.MemTotalBytes,
		m.NetRxBps, m.NetTxBps, m.DiskUsedPct, m.Load1, boolToInt(m.XrayUp), m.ActiveUsers,
	)
	if err != nil {
		return mapDBError("store: insert metric sample", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: insert metric sample last insert id: %w", err)
	}
	m.ID = id
	return nil
}

// ListMetricSamples fetches raw metric samples for a node within [fromTS, toTS] ordered by ts ASC.
func (s *Store) ListMetricSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]MetricSample, error) {
	if toTS < fromTS {
		return nil, fmt.Errorf("%w: toTS must be >= fromTS", ErrInvalidInput)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
		       net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		FROM metric_samples
		WHERE node_id = ? AND ts >= ? AND ts <= ?
		ORDER BY ts ASC, id ASC`,
		nodeID, fromTS, toTS)
	if err != nil {
		return nil, mapDBError("store: list metric samples", err)
	}
	defer func() { _ = rows.Close() }()

	var out []MetricSample
	for rows.Next() {
		var (
			m         MetricSample
			xrayUpInt int
		)
		if err := rows.Scan(
			&m.ID, &m.NodeID, &m.TS, &m.CPUPct, &m.MemUsedBytes, &m.MemTotalBytes,
			&m.NetRxBps, &m.NetTxBps, &m.DiskUsedPct, &m.Load1, &xrayUpInt, &m.ActiveUsers,
		); err != nil {
			return nil, fmt.Errorf("store: scan metric sample: %w", err)
		}
		m.XrayUp = intToBool(xrayUpInt)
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
	var (
		m         MetricSample
		xrayUpInt int
	)
	err := s.reader().QueryRowContext(ctx, `
		SELECT id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
		       net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
		FROM metric_samples
		WHERE node_id = ?
		ORDER BY ts DESC, id DESC
		LIMIT 1`, nodeID).Scan(
		&m.ID, &m.NodeID, &m.TS, &m.CPUPct, &m.MemUsedBytes, &m.MemTotalBytes,
		&m.NetRxBps, &m.NetTxBps, &m.DiskUsedPct, &m.Load1, &xrayUpInt, &m.ActiveUsers,
	)
	if err != nil {
		return nil, mapDBError("store: get latest metric sample", err)
	}
	m.XrayUp = intToBool(xrayUpInt)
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
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			node_id,
			(ts / ?) * ? AS bucket_ts,
			COUNT(*) AS sample_count,
			AVG(cpu_pct) AS avg_cpu_pct,
			MAX(cpu_pct) AS max_cpu_pct,
			CAST(ROUND(AVG(mem_used_bytes)) AS INTEGER) AS avg_mem_used_bytes,
			MAX(mem_total_bytes) AS max_mem_total_bytes,
			CAST(ROUND(AVG(net_rx_bps)) AS INTEGER) AS avg_net_rx_bps,
			CAST(ROUND(AVG(net_tx_bps)) AS INTEGER) AS avg_net_tx_bps,
			AVG(disk_used_pct) AS avg_disk_used_pct,
			AVG(load1) AS avg_load1,
			AVG(xray_up) AS xray_up_ratio,
			MAX(active_users) AS max_active_users
		FROM metric_samples
		WHERE node_id = ? AND ts >= ? AND ts <= ?
		GROUP BY node_id, bucket_ts
		ORDER BY bucket_ts ASC`,
		bucketSec, bucketSec, nodeID, fromTS, toTS)
	if err != nil {
		return nil, mapDBError("store: query aggregated metrics", err)
	}
	defer func() { _ = rows.Close() }()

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

// PruneMetricSamples deletes samples with ts < beforeTS and returns the number removed.
func (s *Store) PruneMetricSamples(ctx context.Context, beforeTS int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM metric_samples WHERE ts < ?`, beforeTS)
	if err != nil {
		return 0, mapDBError("store: prune metric samples", err)
	}
	return res.RowsAffected()
}

// CreateAlertRule inserts a new alert rule.
func (s *Store) CreateAlertRule(ctx context.Context, r *AlertRule) error {
	if r == nil || r.Name == "" || r.Metric == "" || r.Operator == "" {
		return fmt.Errorf("%w: alert rule name, metric, and operator are required", ErrInvalidInput)
	}
	if r.Severity == "" {
		r.Severity = "warning"
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_rules(
			name, metric, operator, threshold, duration_sec, severity,
			enabled, is_builtin, builtin_key, muted_until
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Name, r.Metric, r.Operator, r.Threshold, r.DurationSec, r.Severity,
		boolToInt(r.Enabled), boolToInt(r.IsBuiltin), nullString(r.BuiltinKey), formatNullTime(r.MutedUntil),
	)
	if err != nil {
		return mapDBError("store: create alert rule", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create alert rule last insert id: %w", err)
	}
	r.ID = id
	return nil
}

func scanAlertRule(scanner interface{ Scan(...any) error }) (*AlertRule, error) {
	var (
		r            AlertRule
		enabledInt   int
		isBuiltinInt int
		builtinKeyNS sql.NullString
		mutedNS      sql.NullString
	)
	if err := scanner.Scan(
		&r.ID, &r.Name, &r.Metric, &r.Operator, &r.Threshold,
		&r.DurationSec, &r.Severity, &enabledInt, &isBuiltinInt, &builtinKeyNS, &mutedNS,
	); err != nil {
		return nil, err
	}
	var err error
	r.Enabled = intToBool(enabledInt)
	r.IsBuiltin = intToBool(isBuiltinInt)
	r.BuiltinKey = builtinKeyNS.String
	if r.MutedUntil, err = parseNullTime(mutedNS); err != nil {
		return nil, err
	}
	return &r, nil
}

// GetAlertRuleByID fetches an alert rule by ID.
func (s *Store) GetAlertRuleByID(ctx context.Context, id int64) (*AlertRule, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, metric, operator, threshold, duration_sec, severity,
		       enabled, is_builtin, builtin_key, muted_until
		FROM alert_rules WHERE id = ?`, id)
	r, err := scanAlertRule(row)
	if err != nil {
		return nil, mapDBError("store: get alert rule by id", err)
	}
	return r, nil
}

// GetAlertRuleByName fetches an alert rule by unique name.
func (s *Store) GetAlertRuleByName(ctx context.Context, name string) (*AlertRule, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, metric, operator, threshold, duration_sec, severity,
		       enabled, is_builtin, builtin_key, muted_until
		FROM alert_rules WHERE name = ?`, name)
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
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, metric, operator, threshold, duration_sec, severity,
		       enabled, is_builtin, builtin_key, muted_until
		FROM alert_rules WHERE builtin_key = ?`, key)
	r, err := scanAlertRule(row)
	if err != nil {
		return nil, mapDBError("store: get alert rule by builtin key", err)
	}
	return r, nil
}

// ListAlertRules returns all alert rules (optionally only enabled ones) ordered by id ASC.
func (s *Store) ListAlertRules(ctx context.Context, enabledOnly bool) ([]AlertRule, error) {
	query := `SELECT id, name, metric, operator, threshold, duration_sec, severity, enabled, is_builtin, builtin_key, muted_until FROM alert_rules`
	if enabledOnly {
		query += ` WHERE enabled = 1`
	}
	query += ` ORDER BY id ASC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, mapDBError("store: list alert rules", err)
	}
	defer func() { _ = rows.Close() }()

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

// UpdateAlertRule updates an existing alert rule.
func (s *Store) UpdateAlertRule(ctx context.Context, r *AlertRule) error {
	if r == nil || r.ID <= 0 {
		return fmt.Errorf("%w: alert rule id is required", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE alert_rules SET
			name = ?, metric = ?, operator = ?, threshold = ?,
			duration_sec = ?, severity = ?, enabled = ?, muted_until = ?
		WHERE id = ?`,
		r.Name, r.Metric, r.Operator, r.Threshold,
		r.DurationSec, r.Severity, boolToInt(r.Enabled), formatNullTime(r.MutedUntil), r.ID,
	)
	if err != nil {
		return mapDBError("store: update alert rule", err)
	}
	return requireAffected(res)
}

// SetAlertRuleMute sets or clears muted_until on an alert rule.
func (s *Store) SetAlertRuleMute(ctx context.Context, id int64, mutedUntil *time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE alert_rules SET muted_until = ? WHERE id = ?`, formatNullTime(mutedUntil), id)
	if err != nil {
		return mapDBError("store: mute alert rule", err)
	}
	return requireAffected(res)
}

// DeleteAlertRule deletes an alert rule by ID (cascading to alert_events).
func (s *Store) DeleteAlertRule(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete alert rule", err)
	}
	return requireAffected(res)
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullPositiveInt64(v int64) sql.NullInt64 {
	if v <= 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: v, Valid: true}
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
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_events(
			rule_id, node_id, source, rule_name, severity, state,
			value, message, meta_json, fired_at, resolved_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullPositiveInt64(e.RuleID), nullInt64(e.NodeID), e.Source, e.RuleName, e.Severity, e.State,
		e.Value, e.Message, e.MetaJSON, formatTime(e.FiredAt), formatNullTime(e.ResolvedAt),
	)
	if err != nil {
		return mapDBError("store: create alert event", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create alert event last insert id: %w", err)
	}
	e.ID = id
	return nil
}

func scanAlertEvent(scanner interface{ Scan(...any) error }) (*AlertEvent, error) {
	var (
		e          AlertEvent
		ruleID     sql.NullInt64
		nodeID     sql.NullInt64
		firedRaw   string
		resolvedNS sql.NullString
	)
	if err := scanner.Scan(
		&e.ID, &ruleID, &nodeID, &e.Source, &e.RuleName, &e.Severity,
		&e.State, &e.Value, &e.Message, &e.MetaJSON, &firedRaw, &resolvedNS,
	); err != nil {
		return nil, err
	}
	var err error
	if ruleID.Valid {
		e.RuleID = ruleID.Int64
	}
	e.NodeID = ptrInt64(nodeID)
	if e.FiredAt, err = parseTime(firedRaw); err != nil {
		return nil, err
	}
	if e.ResolvedAt, err = parseNullTime(resolvedNS); err != nil {
		return nil, err
	}
	return &e, nil
}

// GetAlertEventByID fetches an alert event by ID.
func (s *Store) GetAlertEventByID(ctx context.Context, id int64) (*AlertEvent, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, rule_id, node_id, source, rule_name, severity, state, value, message, meta_json, fired_at, resolved_at
		FROM alert_events WHERE id = ?`, id)
	e, err := scanAlertEvent(row)
	if err != nil {
		return nil, mapDBError("store: get alert event by id", err)
	}
	return e, nil
}

// GetFiringAlertEvent returns the active firing event for (ruleID, nodeID), if any.
func (s *Store) GetFiringAlertEvent(ctx context.Context, ruleID int64, nodeID *int64) (*AlertEvent, error) {
	var row *sql.Row
	if nodeID == nil {
		row = s.db.QueryRowContext(ctx, `
			SELECT id, rule_id, node_id, source, rule_name, severity, state, value, message, meta_json, fired_at, resolved_at
			FROM alert_events
			WHERE rule_id = ? AND node_id IS NULL AND source = 'rule' AND state = 'firing'
			ORDER BY fired_at DESC, id DESC LIMIT 1`, ruleID)
	} else {
		row = s.db.QueryRowContext(ctx, `
			SELECT id, rule_id, node_id, source, rule_name, severity, state, value, message, meta_json, fired_at, resolved_at
			FROM alert_events
			WHERE rule_id = ? AND node_id = ? AND source = 'rule' AND state = 'firing'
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
	b.WriteString(`SELECT id, rule_id, node_id, source, rule_name, severity, state, value, message, meta_json, fired_at, resolved_at FROM alert_events`)
	addClause := func(clause string, val any) {
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		b.WriteString(clause)
		args = append(args, val)
	}
	if state != "" {
		addClause(`state = ?`, state)
	}
	if source != "" {
		addClause(`source = ?`, source)
	}
	b.WriteString(` ORDER BY fired_at DESC, id DESC LIMIT ?`)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, mapDBError("store: list alert events", err)
	}
	defer func() { _ = rows.Close() }()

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
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE alert_events SET state = 'resolved', resolved_at = ? WHERE id = ?`,
		formatTime(resolvedAt), id)
	if err != nil {
		return mapDBError("store: resolve alert event", err)
	}
	return requireAffected(res)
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
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_mutes(rule_id, node_id, mode, muted_until, reason, created_by, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)`,
		nullInt64(m.RuleID), nullInt64(m.NodeID), m.Mode, formatNullTime(m.MutedUntil),
		m.Reason, m.CreatedBy, formatTime(m.CreatedAt),
	)
	if err != nil {
		return mapDBError("store: create alert mute", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create alert mute last insert id: %w", err)
	}
	m.ID = id
	return nil
}

func scanAlertMute(scanner interface{ Scan(...any) error }) (*AlertMute, error) {
	var (
		m          AlertMute
		ruleID     sql.NullInt64
		nodeID     sql.NullInt64
		mutedNS    sql.NullString
		createdRaw string
	)
	if err := scanner.Scan(
		&m.ID, &ruleID, &nodeID, &m.Mode, &mutedNS, &m.Reason, &m.CreatedBy, &createdRaw,
	); err != nil {
		return nil, err
	}
	var err error
	m.RuleID = ptrInt64(ruleID)
	m.NodeID = ptrInt64(nodeID)
	if m.MutedUntil, err = parseNullTime(mutedNS); err != nil {
		return nil, err
	}
	if m.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	return &m, nil
}

// GetAlertMuteByID fetches an alert mute by ID.
func (s *Store) GetAlertMuteByID(ctx context.Context, id int64) (*AlertMute, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, rule_id, node_id, mode, muted_until, reason, created_by, created_at
		FROM alert_mutes WHERE id = ?`, id)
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
	}
	query := `SELECT id, rule_id, node_id, mode, muted_until, reason, created_by, created_at FROM alert_mutes`
	var args []any
	if activeOnly {
		query += ` WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > ?))`
		args = append(args, formatTime(now))
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list alert mutes", err)
	}
	defer func() { _ = rows.Close() }()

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
	res, err := s.db.ExecContext(ctx, `DELETE FROM alert_mutes WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete alert mute", err)
	}
	return requireAffected(res)
}

// DeleteRuleWideAlertMutes removes all rule-wide (node_id IS NULL) alert_mutes rows for ruleID.
func (s *Store) DeleteRuleWideAlertMutes(ctx context.Context, ruleID int64) error {
	if ruleID <= 0 {
		return fmt.Errorf("%w: rule_id must be > 0", ErrInvalidInput)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM alert_mutes WHERE rule_id = ? AND node_id IS NULL`, ruleID); err != nil {
		return mapDBError("store: delete rule-wide alert mutes", err)
	}
	return nil
}

// IsAlertMuted checks whether (ruleID, nodeID) is muted at now via alert_rules.muted_until
// or any active alert_mutes row matching (ruleID, nil), (nil, nodeID), or (ruleID, nodeID).
func (s *Store) IsAlertMuted(ctx context.Context, ruleID *int64, nodeID *int64, now time.Time) (bool, error) {
	if now.IsZero() {
		now = nowUTC()
	}
	if ruleID == nil && nodeID == nil {
		return false, nil
	}
	nowStr := formatTime(now)

	if ruleID != nil {
		var ruleMuted int
		err := s.db.QueryRowContext(ctx, `
			SELECT 1 FROM alert_rules
			WHERE id = ? AND muted_until IS NOT NULL AND muted_until > ?
			LIMIT 1`, *ruleID, nowStr,
		).Scan(&ruleMuted)
		if err == nil {
			return true, nil
		}
		if err != sql.ErrNoRows {
			return false, mapDBError("store: check alert rule mute", err)
		}
	}

	var (
		query string
		args  []any
	)
	switch {
	case ruleID != nil && nodeID != nil:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > ?))
			  AND ((rule_id = ? AND node_id IS NULL) OR (rule_id IS NULL AND node_id = ?) OR (rule_id = ? AND node_id = ?))
			LIMIT 1`
		args = []any{nowStr, *ruleID, *nodeID, *ruleID, *nodeID}
	case ruleID != nil:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > ?))
			  AND rule_id = ? AND node_id IS NULL
			LIMIT 1`
		args = []any{nowStr, *ruleID}
	default:
		query = `
			SELECT 1 FROM alert_mutes
			WHERE (mode = 'until_resolved' OR (mode = 'duration' AND muted_until > ?))
			  AND rule_id IS NULL AND node_id = ?
			LIMIT 1`
		args = []any{nowStr, *nodeID}
	}

	var muted int
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&muted)
	if err == nil {
		return true, nil
	}
	if err == sql.ErrNoRows {
		return false, nil
	}
	return false, mapDBError("store: check alert mutes", err)
}

// ClearUntilResolvedMutes removes mode='until_resolved' mutes cleared by an incident resolution.
// Exact (ruleID, nodeID) mutes are removed immediately; rule-wide (ruleID, nil) mutes are
// removed only when no firing rule events remain for ruleID; node-wide (nil, nodeID) mutes
// are removed only when no firing rule events remain for nodeID.
func (s *Store) ClearUntilResolvedMutes(ctx context.Context, ruleID int64, nodeID *int64) (int64, error) {
	if ruleID <= 0 {
		return 0, fmt.Errorf("%w: rule_id must be > 0", ErrInvalidInput)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: begin clear until_resolved mutes: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var total int64
	if nodeID != nil {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM alert_mutes
			WHERE mode = 'until_resolved' AND rule_id = ? AND node_id = ?`,
			ruleID, *nodeID,
		)
		if err != nil {
			return 0, mapDBError("store: clear exact until_resolved mute", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: clear exact until_resolved mute rows: %w", err)
		}
		total += n

		res, err = tx.ExecContext(ctx, `
			DELETE FROM alert_mutes
			WHERE mode = 'until_resolved' AND rule_id IS NULL AND node_id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM alert_events
				WHERE node_id = ? AND source = 'rule' AND state = 'firing'
			  )`,
			*nodeID, *nodeID,
		)
		if err != nil {
			return 0, mapDBError("store: clear node until_resolved mute", err)
		}
		n, err = res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: clear node until_resolved mute rows: %w", err)
		}
		total += n
	}

	res, err := tx.ExecContext(ctx, `
		DELETE FROM alert_mutes
		WHERE mode = 'until_resolved' AND rule_id = ? AND node_id IS NULL
		  AND NOT EXISTS (
			SELECT 1 FROM alert_events
			WHERE rule_id = ? AND source = 'rule' AND state = 'firing'
		  )`,
		ruleID, ruleID,
	)
	if err != nil {
		return 0, mapDBError("store: clear rule until_resolved mute", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: clear rule until_resolved mute rows: %w", err)
	}
	total += n

	if err := tx.Commit(); err != nil {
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
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO ip_checks(node_id, ip, family, port, ok, rtt_ms, detail, checked_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		c.NodeID, c.IP, c.Family, c.Port, boolToInt(c.OK),
		c.RTTMs, c.Detail, formatTime(c.CheckedAt),
	)
	if err != nil {
		return mapDBError("store: insert ip check", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: insert ip check last insert id: %w", err)
	}
	c.ID = id
	return nil
}

func scanIPCheck(scanner interface{ Scan(...any) error }) (*IPCheck, error) {
	var (
		c          IPCheck
		okInt      int
		checkedRaw string
	)
	if err := scanner.Scan(
		&c.ID, &c.NodeID, &c.IP, &c.Family, &c.Port, &okInt, &c.RTTMs, &c.Detail, &checkedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	c.OK = intToBool(okInt)
	if c.CheckedAt, err = parseTime(checkedRaw); err != nil {
		return nil, err
	}
	return &c, nil
}

// ListIPChecks returns recent IP checks for a node ordered by checked_at DESC.
func (s *Store) ListIPChecks(ctx context.Context, nodeID int64, limit int) ([]IPCheck, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM ip_checks
		WHERE node_id = ?
		ORDER BY checked_at DESC, id DESC
		LIMIT ?`, nodeID, limit)
	if err != nil {
		return nil, mapDBError("store: list ip checks", err)
	}
	defer func() { _ = rows.Close() }()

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
	rows, err := s.reader().QueryContext(ctx, `
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM ip_checks
		ORDER BY checked_at DESC, id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, mapDBError("store: list all ip checks", err)
	}
	defer func() { _ = rows.Close() }()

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

// GetLatestIPChecks returns the single most recent check per (ip, family) for a node,
// leveraging idx_ip_checks_node_ip_family_time for indexed per-key seeks.
func (s *Store) GetLatestIPChecks(ctx context.Context, nodeID int64) ([]IPCheck, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT c.id, c.node_id, c.ip, c.family, c.port, c.ok, c.rtt_ms, c.detail, c.checked_at
		FROM (
			SELECT DISTINCT ip, family
			FROM ip_checks
			WHERE node_id = ?
		) AS keys
		JOIN ip_checks AS c
		  ON c.id = (
			SELECT ic.id
			FROM ip_checks AS ic
			WHERE ic.node_id = ? AND ic.ip = keys.ip AND ic.family = keys.family
			ORDER BY ic.checked_at DESC, ic.id DESC
			LIMIT 1
		  )
		ORDER BY c.family ASC, c.ip ASC`, nodeID, nodeID)
	if err != nil {
		return nil, mapDBError("store: get latest ip checks", err)
	}
	defer func() { _ = rows.Close() }()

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

// PruneIPChecks removes IP check records older than before.
func (s *Store) PruneIPChecks(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ip_checks WHERE checked_at < ?`, formatTime(before))
	if err != nil {
		return 0, mapDBError("store: prune ip checks", err)
	}
	return res.RowsAffected()
}

func normalizeProviderCategory(kind, category string) (string, error) {
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		if strings.EqualFold(strings.TrimSpace(kind), "cloudflare") {
			return "dns", nil
		}
		return "vm", nil
	}
	if cat != "vm" && cat != "dns" {
		return "", fmt.Errorf("%w: provider category must be 'vm' or 'dns'", ErrInvalidInput)
	}
	return cat, nil
}

// CreateProvider inserts a new IP/DNS provider configuration.
func (s *Store) CreateProvider(ctx context.Context, p *Provider) error {
	if p == nil || p.Name == "" || p.Kind == "" {
		return fmt.Errorf("%w: provider name and kind are required", ErrInvalidInput)
	}
	category, err := normalizeProviderCategory(p.Kind, p.Category)
	if err != nil {
		return err
	}
	p.Category = category

	now := nowUTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO providers(name, kind, category, config_enc, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?)`,
		p.Name, p.Kind, p.Category, p.ConfigEnc, formatTime(p.CreatedAt), formatTime(p.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: create provider", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create provider last insert id: %w", err)
	}
	p.ID = id
	return nil
}

const providerSelectColumns = `
	id, name, kind, category, config_enc, last_test_ok, last_test_at, last_test_detail, created_at, updated_at`

func scanProvider(scanner interface{ Scan(...any) error }) (*Provider, error) {
	var (
		p          Provider
		testOK     sql.NullInt64
		testAtNS   sql.NullString
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&p.ID, &p.Name, &p.Kind, &p.Category, &p.ConfigEnc,
		&testOK, &testAtNS, &p.LastTestDetail, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	p.LastTestOK = ptrBoolFromNullInt(testOK)
	if p.LastTestAt, err = parseNullTime(testAtNS); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if p.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetProviderByID fetches a provider by ID.
func (s *Store) GetProviderByID(ctx context.Context, id int64) (*Provider, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+providerSelectColumns+` FROM providers WHERE id = ?`, id)
	p, err := scanProvider(row)
	if err != nil {
		return nil, mapDBError("store: get provider by id", err)
	}
	return p, nil
}

// GetProviderByName fetches a provider by unique name.
func (s *Store) GetProviderByName(ctx context.Context, name string) (*Provider, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+providerSelectColumns+` FROM providers WHERE name = ?`, name)
	p, err := scanProvider(row)
	if err != nil {
		return nil, mapDBError("store: get provider by name", err)
	}
	return p, nil
}

// ListProviders returns all providers ordered by name ASC.
func (s *Store) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+providerSelectColumns+` FROM providers ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, mapDBError("store: list providers", err)
	}
	defer func() { _ = rows.Close() }()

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

// UpdateProvider updates an existing provider's name, kind, category, encrypted config,
// and persisted connection test fields.
func (s *Store) UpdateProvider(ctx context.Context, p *Provider) error {
	if p == nil || p.ID <= 0 || p.Name == "" || p.Kind == "" {
		return fmt.Errorf("%w: provider id, name, and kind are required", ErrInvalidInput)
	}
	category, err := normalizeProviderCategory(p.Kind, p.Category)
	if err != nil {
		return err
	}
	p.Category = category
	p.UpdatedAt = nowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin update provider: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var existingCategory string
	if err := tx.QueryRowContext(ctx, `SELECT category FROM providers WHERE id = ?`, p.ID).Scan(&existingCategory); err != nil {
		return mapDBError("store: update provider lookup", err)
	}
	if existingCategory != p.Category {
		var refCount int
		if err := tx.QueryRowContext(
			ctx,
			`SELECT (
				(SELECT COUNT(*) FROM nodes WHERE ip_provider_id = ? OR dns_provider_id = ?) +
				(SELECT COUNT(*) FROM subscription_mirrors WHERE dns_provider_id = ?)
			)`,
			p.ID, p.ID, p.ID,
		).Scan(&refCount); err != nil {
			return mapDBError("store: update provider ref check", err)
		}
		if refCount > 0 {
			return fmt.Errorf(
				"store: update provider: %w: cannot change category from %q to %q while referenced by %d resource(s)",
				ErrConflict,
				existingCategory,
				p.Category,
				refCount,
			)
		}
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE providers
		SET name = ?, kind = ?, category = ?, config_enc = ?,
		    last_test_ok = ?, last_test_at = ?, last_test_detail = ?, updated_at = ?
		WHERE id = ?`,
		p.Name, p.Kind, p.Category, p.ConfigEnc,
		nullBoolToInt(p.LastTestOK), formatNullTime(p.LastTestAt), p.LastTestDetail,
		formatTime(p.UpdatedAt), p.ID)
	if err != nil {
		return mapDBError("store: update provider", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit update provider: %w", err)
	}
	committed = true
	return nil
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
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE providers
		SET last_test_ok = ?, last_test_at = ?, last_test_detail = ?
		WHERE id = ?`,
		boolToInt(ok), formatTime(testedAt), detail, id,
	)
	if err != nil {
		return mapDBError("store: update provider connection status", err)
	}
	return requireAffected(res)
}

// DeleteProvider deletes a provider by ID.
func (s *Store) DeleteProvider(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete provider", err)
	}
	return requireAffected(res)
}

// CreateIPRotation inserts a new IP rotation state machine record.
func (s *Store) CreateIPRotation(ctx context.Context, r *IPRotation) error {
	if r == nil || r.NodeID <= 0 || r.State == "" {
		return fmt.Errorf("%w: ip rotation node_id and state are required", ErrInvalidInput)
	}
	now := nowUTC()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	if r.UpdatedAt.IsZero() {
		r.UpdatedAt = r.CreatedAt
	}
	if r.PlanJSON == "" {
		r.PlanJSON = "{}"
	}
	if r.RollbackJSON == "" {
		r.RollbackJSON = "{}"
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO ip_rotations(
			node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
			plan_json, rollback_json, error, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.NodeID, nullInt64(r.ProviderID), r.State, r.OldIPv4, r.NewIPv4, r.OldIPv6, r.NewIPv6,
		r.PlanJSON, r.RollbackJSON, r.Error, formatTime(r.CreatedAt), formatTime(r.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: create ip rotation", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create ip rotation last insert id: %w", err)
	}
	r.ID = id
	return nil
}

func scanIPRotation(scanner interface{ Scan(...any) error }) (*IPRotation, error) {
	var (
		r          IPRotation
		provID     sql.NullInt64
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&r.ID, &r.NodeID, &provID, &r.State, &r.OldIPv4, &r.NewIPv4, &r.OldIPv6, &r.NewIPv6,
		&r.PlanJSON, &r.RollbackJSON, &r.Error, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	r.ProviderID = ptrInt64(provID)
	if r.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &r, nil
}

// GetIPRotationByID fetches an IP rotation record by ID.
func (s *Store) GetIPRotationByID(ctx context.Context, id int64) (*IPRotation, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
		       plan_json, rollback_json, error, created_at, updated_at
		FROM ip_rotations WHERE id = ?`, id)
	r, err := scanIPRotation(row)
	if err != nil {
		return nil, mapDBError("store: get ip rotation by id", err)
	}
	return r, nil
}

// ListIPRotations returns IP rotations optionally filtered by nodeID, newest first.
func (s *Store) ListIPRotations(ctx context.Context, nodeID *int64, limit int) ([]IPRotation, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
		       plan_json, rollback_json, error, created_at, updated_at
		FROM ip_rotations`
	var args []any
	if nodeID != nil {
		query += ` WHERE node_id = ?`
		args = append(args, *nodeID)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list ip rotations", err)
	}
	defer func() { _ = rows.Close() }()

	var out []IPRotation
	for rows.Next() {
		r, err := scanIPRotation(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan ip rotation: %w", err)
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate ip rotations: %w", err)
	}
	return out, nil
}

// UpdateIPRotation persists state, IPs, plans, and error updates for an IP rotation.
func (s *Store) UpdateIPRotation(ctx context.Context, r *IPRotation) error {
	if r == nil || r.ID <= 0 {
		return fmt.Errorf("%w: ip rotation id is required", ErrInvalidInput)
	}
	if r.PlanJSON == "" {
		r.PlanJSON = "{}"
	}
	if r.RollbackJSON == "" {
		r.RollbackJSON = "{}"
	}
	r.UpdatedAt = nowUTC()

	res, err := s.db.ExecContext(ctx, `
		UPDATE ip_rotations SET
			provider_id = ?, state = ?, old_ipv4 = ?, new_ipv4 = ?, old_ipv6 = ?, new_ipv6 = ?,
			plan_json = ?, rollback_json = ?, error = ?, updated_at = ?
		WHERE id = ?`,
		nullInt64(r.ProviderID), r.State, r.OldIPv4, r.NewIPv4, r.OldIPv6, r.NewIPv6,
		r.PlanJSON, r.RollbackJSON, r.Error, formatTime(r.UpdatedAt), r.ID,
	)
	if err != nil {
		return mapDBError("store: update ip rotation", err)
	}
	return requireAffected(res)
}

// AppendAuditLog inserts an immutable audit log entry.
func (s *Store) AppendAuditLog(ctx context.Context, a *AuditLog) error {
	if a == nil || a.Actor == "" || a.Action == "" {
		return fmt.Errorf("%w: audit_log actor and action are required", ErrInvalidInput)
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = nowUTC()
	}
	if a.MetaJSON == "" {
		a.MetaJSON = "{}"
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_log(actor, action, target_kind, target_id, meta_json, created_at)
		VALUES(?, ?, ?, ?, ?, ?)`,
		a.Actor, a.Action, a.TargetKind, a.TargetID, a.MetaJSON, formatTime(a.CreatedAt),
	)
	if err != nil {
		return mapDBError("store: append audit log", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: append audit log last insert id: %w", err)
	}
	a.ID = id
	return nil
}

func buildAuditLogQuery(filter AuditLogFilter, limit, offset int) (string, []any) {
	var (
		b    strings.Builder
		args []any
	)
	b.WriteString(`SELECT id, actor, action, target_kind, target_id, meta_json, created_at FROM audit_log`)
	hasWhere := false
	addFilter := func(clause string, val string) {
		if val == "" {
			return
		}
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		b.WriteString(clause)
		args = append(args, val)
	}
	addFilter("actor = ?", filter.Actor)
	addFilter("action = ?", filter.Action)
	addFilter("target_kind = ?", filter.TargetKind)
	addFilter("target_id = ?", filter.TargetID)
	b.WriteString(` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`)
	args = append(args, limit, offset)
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

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list audit logs", err)
	}
	defer func() { _ = rows.Close() }()

	var out []AuditLog
	for rows.Next() {
		var (
			a          AuditLog
			createdRaw string
		)
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.TargetKind, &a.TargetID, &a.MetaJSON, &createdRaw); err != nil {
			return nil, fmt.Errorf("store: scan audit log: %w", err)
		}
		var err error
		if a.CreatedAt, err = parseTime(createdRaw); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate audit logs: %w", err)
	}
	return out, nil
}
