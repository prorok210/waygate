package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const defaultAlertRulesV1SeededKey = "default_alert_rules_v1_seeded"

type defaultAlertRuleSeed struct {
	name        string
	builtinKey  string
	metric      string
	operator    string
	threshold   float64
	durationSec int
	severity    string
	enabled     bool
}

var defaultAlertRulesV1 = []defaultAlertRuleSeed{
	{
		name:        "Node unreachable",
		builtinKey:  "node_unreachable",
		metric:      "node_down",
		operator:    "==",
		threshold:   1,
		durationSec: 30,
		severity:    "critical",
		enabled:     true,
	},
	{
		name:        "Xray down",
		builtinKey:  "xray_down",
		metric:      "xray_down",
		operator:    "==",
		threshold:   1,
		durationSec: 30,
		severity:    "critical",
		enabled:     true,
	},
	{
		name:        "CPU > 90%",
		builtinKey:  "cpu_high",
		metric:      "cpu_pct",
		operator:    ">",
		threshold:   90,
		durationSec: 120,
		severity:    "warning",
		enabled:     true,
	},
	{
		name:        "RAM > 90%",
		builtinKey:  "ram_high",
		metric:      "mem_used_pct",
		operator:    ">",
		threshold:   90,
		durationSec: 120,
		severity:    "warning",
		enabled:     true,
	},
	{
		name:        "Disk > 85%",
		builtinKey:  "disk_high",
		metric:      "disk_used_pct",
		operator:    ">",
		threshold:   85,
		durationSec: 120,
		severity:    "warning",
		enabled:     true,
	},
	{
		name:        "mTLS cert < 14d",
		builtinKey:  "mtls_cert_expiry",
		metric:      "cert_expiry_days",
		operator:    "<",
		threshold:   14,
		durationSec: 0,
		severity:    "warning",
		enabled:     true,
	},
	{
		name:        "IP probe failed",
		builtinKey:  "ip_probe_failed",
		metric:      "ip_unhealthy",
		operator:    "==",
		threshold:   1,
		durationSec: 60,
		severity:    "critical",
		enabled:     true,
	},
}

func (s *Store) seedDefaultAlertRules(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin seed default alert rules: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var marker int
	err = tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM app_settings WHERE key = ?`,
		defaultAlertRulesV1SeededKey,
	).Scan(&marker)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: check default alert rules seed marker: %w", err)
	}

	for _, rule := range defaultAlertRulesV1 {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO alert_rules(
				name, metric, operator, threshold, duration_sec, severity,
				enabled, is_builtin, builtin_key, muted_until
			) VALUES(?, ?, ?, ?, ?, ?, ?, 1, ?, NULL)`,
			rule.name,
			rule.metric,
			rule.operator,
			rule.threshold,
			rule.durationSec,
			rule.severity,
			boolToInt(rule.enabled),
			rule.builtinKey,
		); err != nil {
			return mapDBError("store: seed default alert rule", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json, secret_enc, updated_at)
		VALUES(?, ?, '', ?)`,
		defaultAlertRulesV1SeededKey,
		`{"version":1}`,
		formatTime(nowUTC()),
	); err != nil {
		return mapDBError("store: record default alert rules seed marker", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit seed default alert rules: %w", err)
	}
	committed = true
	return nil
}
