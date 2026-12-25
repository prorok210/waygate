package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultAlertRulesV1SeededKey = "default_alert_rules_v1_seeded"
	defaultAlertRulesV2SeededKey = "default_alert_rules_v2_seeded"
)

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

var defaultAlertRulesV2 = []defaultAlertRuleSeed{
	{
		name:        "Mirror down",
		builtinKey:  "mirror_down",
		metric:      "mirror_down",
		operator:    "==",
		threshold:   1,
		durationSec: 60,
		severity:    "critical",
		enabled:     true,
	},
	{
		name:        "Mirror TLS cert < 14d",
		builtinKey:  "mirror_cert_expiry",
		metric:      "mirror_cert_expiry_days",
		operator:    "<",
		threshold:   14,
		durationSec: 0,
		severity:    "warning",
		enabled:     true,
	},
}

func (s *Store) seedDefaultAlertRulesOnConn(ctx context.Context, conn *pgxpool.Conn) error {
	if err := seedAlertRuleBatch(ctx, conn, defaultAlertRulesV1SeededKey, 1, defaultAlertRulesV1); err != nil {
		return err
	}
	return seedAlertRuleBatch(ctx, conn, defaultAlertRulesV2SeededKey, 2, defaultAlertRulesV2)
}

func seedDefaultAlertRulesOnTx(ctx context.Context, tx pgx.Tx) error {
	if _, err := seedAlertRuleBatchTx(ctx, tx, defaultAlertRulesV1SeededKey, 1, defaultAlertRulesV1); err != nil {
		return err
	}
	_, err := seedAlertRuleBatchTx(ctx, tx, defaultAlertRulesV2SeededKey, 2, defaultAlertRulesV2)
	return err
}

func seedAlertRuleBatch(
	ctx context.Context,
	conn *pgxpool.Conn,
	seededKey string,
	version int,
	rules []defaultAlertRuleSeed,
) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin seed default alert rules v%d: %w", version, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	seeded, err := seedAlertRuleBatchTx(ctx, tx, seededKey, version, rules)
	if err != nil {
		return err
	}
	if !seeded {
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit seed default alert rules v%d: %w", version, err)
	}
	committed = true
	return nil
}

func seedAlertRuleBatchTx(
	ctx context.Context,
	tx pgx.Tx,
	seededKey string,
	version int,
	rules []defaultAlertRuleSeed,
) (bool, error) {
	var marker int
	err := tx.QueryRow(ctx, `SELECT 1 FROM app_settings WHERE key = $1`, seededKey).Scan(&marker)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("store: check default alert rules v%d seed marker: %w", version, err)
	}

	for _, rule := range rules {
		if _, err := tx.Exec(ctx, `
			INSERT INTO alert_rules(
				name, metric, operator, threshold, duration_sec, severity,
				enabled, is_builtin, builtin_key
			) VALUES($1, $2, $3, $4, $5, $6, $7, TRUE, $8)
			ON CONFLICT DO NOTHING`,
			rule.name,
			rule.metric,
			rule.operator,
			rule.threshold,
			rule.durationSec,
			rule.severity,
			rule.enabled,
			rule.builtinKey,
		); err != nil {
			return false, mapDBError("store: seed default alert rule", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO app_settings(key, value_json, secret_enc, updated_at)
		VALUES($1, $2::jsonb, '', $3)
		ON CONFLICT (key) DO NOTHING`,
		seededKey,
		fmt.Sprintf(`{"version":%d}`, version),
		nowUTC(),
	); err != nil {
		return false, mapDBError("store: record default alert rules seed marker", err)
	}

	return true, nil
}
