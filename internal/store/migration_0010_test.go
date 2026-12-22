package store

import (
	"context"
	"io/fs"
	"path"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openStoreThroughMigration(t *testing.T, maxVersion int) (*Store, string) {
	t.Helper()
	ctx := context.Background()
	dsn := newTestSchemaDSN(t)
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	st := &Store{pool: pool}
	t.Cleanup(func() { _ = st.Close() })

	_, err = st.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL
	)`)
	require.NoError(t, err)

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	require.NoError(t, err)

	conn, err := st.pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()

	for _, entry := range entries {
		name := entry.Name()
		matches := migrationFilenameRe.FindStringSubmatch(name)
		require.NotNil(t, matches)
		var v int
		for _, ch := range matches[1] {
			v = v*10 + int(ch-'0')
		}
		if v > maxVersion {
			continue
		}
		raw, rerr := fs.ReadFile(migrationsFS, path.Join("migrations", name))
		require.NoError(t, rerr)
		require.NoError(t, applyMigrationOnConn(ctx, conn, migration{
			version: v,
			name:    name,
			sql:     string(raw),
		}))
	}
	require.NoError(t, st.seedDefaultAlertRulesOnConn(ctx, conn))
	return st, dsn
}

func applySingleEmbeddedMigration(t *testing.T, st *Store, filename string, version int) {
	t.Helper()
	ctx := context.Background()
	raw, err := fs.ReadFile(migrationsFS, path.Join("migrations", filename))
	require.NoError(t, err)
	conn, err := st.pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	require.NoError(t, applyMigrationOnConn(ctx, conn, migration{
		version: version,
		name:    filename,
		sql:     string(raw),
	}))
}

func TestMigration0010UpgradeDedupIndexesAndRetention(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Start at schema v8 and seed pre-migration data (including duplicates & legacy columns).
	st, _ := openStoreThroughMigration(t, 8)
	baseTime := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	var nodeID int64
	err := st.pool.QueryRow(ctx, `
		INSERT INTO nodes(
			name, agent_addr, public_ipv4, enabled,
			last_xray_version, last_core_version, last_config_hash,
			created_at, updated_at
		) VALUES('legacy-node', '10.250.0.91:9223', '198.51.100.91', TRUE,
			'25.4.0', '', 'pushed-hash-1', $1, $1)
		RETURNING id`, baseTime).Scan(&nodeID)
	require.NoError(t, err)

	var ruleID int64
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT id FROM alert_rules WHERE builtin_key = 'node_unreachable'`).Scan(&ruleID))

	// Seed duplicate firing alerts for (ruleID, nodeID) and for cluster-wide (ruleID, NULL).
	var dupNodeOldID, dupNodeNewID, dupClusterOldID, dupClusterNewID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO alert_events(rule_id, node_id, source, rule_name, severity, state, value, message, fired_at)
		VALUES($1, $2, 'rule', 'Node unreachable', 'critical', 'firing', 1, 'old dup', $3) RETURNING id`,
		ruleID, nodeID, baseTime.Add(-10*time.Minute)).Scan(&dupNodeOldID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO alert_events(rule_id, node_id, source, rule_name, severity, state, value, message, fired_at)
		VALUES($1, $2, 'rule', 'Node unreachable', 'critical', 'firing', 1, 'new dup', $3) RETURNING id`,
		ruleID, nodeID, baseTime).Scan(&dupNodeNewID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO alert_events(rule_id, node_id, source, rule_name, severity, state, value, message, fired_at)
		VALUES($1, NULL, 'rule', 'Node unreachable', 'critical', 'firing', 1, 'old cluster dup', $2) RETURNING id`,
		ruleID, baseTime.Add(-10*time.Minute)).Scan(&dupClusterOldID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO alert_events(rule_id, node_id, source, rule_name, severity, state, value, message, fired_at)
		VALUES($1, NULL, 'rule', 'Node unreachable', 'critical', 'firing', 1, 'new cluster dup', $2) RETURNING id`,
		ruleID, baseTime).Scan(&dupClusterNewID))

	// Seed duplicate active IP rotations on the same node.
	var rotOldID, rotNewID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO ip_rotations(node_id, state, created_at, updated_at)
		VALUES($1, 'planned', $2, $2) RETURNING id`,
		nodeID, baseTime.Add(-5*time.Minute)).Scan(&rotOldID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO ip_rotations(node_id, state, created_at, updated_at)
		VALUES($1, 'cutting_over', $2, $2) RETURNING id`,
		nodeID, baseTime).Scan(&rotNewID))

	// Seed pre-migration metric sample for sampled_at backfill verification.
	_, err = st.pool.Exec(ctx, `
		INSERT INTO metric_samples(node_id, ts, cpu_pct, xray_up)
		VALUES($1, 1700000000, 12.5, TRUE)`, nodeID)
	require.NoError(t, err)

	// 2. Apply migration 0010.
	applySingleEmbeddedMigration(t, st, "0010_indexes_metrics_retention_cleanup.sql", 10)

	// 3. Verify all expected indexes exist.
	for _, idxName := range []string{
		"idx_chains_gateway_id",
		"idx_alert_events_node_id",
		"idx_alert_mutes_node_id",
		"idx_node_join_tokens_dns_provider_id",
		"idx_node_join_tokens_used_node_id",
		"idx_node_tls_certs_dns_provider_id",
		"idx_ip_rotations_provider_id",
		"idx_node_join_tokens_ip_provider_id",
		"uq_alert_events_firing_rule_node",
		"uq_ip_rotations_active_node",
		"idx_alert_events_resolved_retention",
		"idx_metric_samples_sampled_at",
	} {
		var count int
		require.NoError(t, st.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`,
			idxName).Scan(&count))
		assert.Equal(t, 1, count, "expected index %s to exist after migration 0010", idxName)
	}

	// 4. Verify deduplication and partial unique constraints.
	oldNodeEv, err := st.GetAlertEventByID(ctx, dupNodeOldID)
	require.NoError(t, err)
	assert.Equal(t, "resolved", oldNodeEv.State)
	assert.NotNil(t, oldNodeEv.ResolvedAt)
	newNodeEv, err := st.GetAlertEventByID(ctx, dupNodeNewID)
	require.NoError(t, err)
	assert.Equal(t, "firing", newNodeEv.State)

	oldClusterEv, err := st.GetAlertEventByID(ctx, dupClusterOldID)
	require.NoError(t, err)
	assert.Equal(t, "resolved", oldClusterEv.State)
	newClusterEv, err := st.GetAlertEventByID(ctx, dupClusterNewID)
	require.NoError(t, err)
	assert.Equal(t, "firing", newClusterEv.State)

	// Duplicate firing alert for same (rule, node) or (rule, NULL) must be rejected with ErrConflict.
	err = st.CreateAlertEvent(ctx, &AlertEvent{RuleID: ruleID, NodeID: &nodeID, Source: AlertSourceRule, State: "firing"})
	require.ErrorIs(t, err, ErrConflict)
	err = st.CreateAlertEvent(ctx, &AlertEvent{RuleID: ruleID, NodeID: nil, Source: AlertSourceRule, State: "firing"})
	require.ErrorIs(t, err, ErrConflict)
	// Webhook and resolved events are not blocked by the firing-rule unique index.
	require.NoError(t, st.CreateAlertEvent(ctx, &AlertEvent{RuleID: 0, NodeID: &nodeID, Source: AlertSourceWebhook, RuleName: "ssh", State: "firing"}))
	require.NoError(t, st.CreateAlertEvent(ctx, &AlertEvent{RuleID: ruleID, NodeID: &nodeID, Source: AlertSourceRule, State: "resolved"}))

	// Duplicate active IP rotation was marked failed, and a new concurrent active rotation conflicts.
	var oldRotState, newRotState string
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT state FROM ip_rotations WHERE id = $1`, rotOldID).Scan(&oldRotState))
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT state FROM ip_rotations WHERE id = $1`, rotNewID).Scan(&newRotState))
	assert.Equal(t, "failed", oldRotState)
	assert.Equal(t, "cutting_over", newRotState)
	_, err = st.pool.Exec(ctx, `INSERT INTO ip_rotations(node_id, state, created_at, updated_at) VALUES($1, 'planned', $2, $2)`, nodeID, baseTime)
	require.Error(t, err)

	// 5. Verify column cleanup & backfills: last_xray_version dropped, acme_dns_creds_enc dropped, observed_config_hash backfilled.
	for _, dropped := range []struct{ tbl, col string }{
		{"nodes", "last_xray_version"},
		{"subscription_mirrors", "acme_dns_creds_enc"},
	} {
		var exists int
		require.NoError(t, st.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2`,
			dropped.tbl, dropped.col).Scan(&exists))
		assert.Zero(t, exists, "%s.%s should be dropped by migration 0010", dropped.tbl, dropped.col)
	}

	gotNode, err := st.GetNodeByID(ctx, nodeID)
	require.NoError(t, err)
	assert.Equal(t, "25.4.0", gotNode.LastCoreVersion)
	assert.Equal(t, "25.4.0", gotNode.LastXrayVersion)
	assert.Equal(t, "pushed-hash-1", gotNode.LastConfigHash)
	assert.Equal(t, "pushed-hash-1", gotNode.ObservedConfigHash)

	// UpdateNodeAgentRuntimeStatus updates observed_config_hash WITHOUT touching last_config_hash.
	require.NoError(t, st.UpdateNodeAgentRuntimeStatus(ctx, nodeID, NodeRuntimeStatus{
		LastSeenAt:         baseTime.Add(time.Minute),
		AgentVersion:       "0.12.0",
		LastCoreVersion:    "25.5.0",
		ObservedConfigHash: "stale-observed-hash",
		CoreRunning:        true,
	}))
	afterTelemetry, err := st.GetNodeByID(ctx, nodeID)
	require.NoError(t, err)
	assert.Equal(t, "pushed-hash-1", afterTelemetry.LastConfigHash, "telemetry must never overwrite pushed last_config_hash")
	assert.Equal(t, "stale-observed-hash", afterTelemetry.ObservedConfigHash)
	assert.Equal(t, "25.5.0", afterTelemetry.LastCoreVersion)
	assert.Equal(t, "25.5.0", afterTelemetry.LastXrayVersion)

	// 6. Verify metric_samples.sampled_at generated TIMESTAMPTZ column works with backfill & pgx.CopyFrom.
	var sampledAt time.Time
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT sampled_at FROM metric_samples WHERE node_id = $1 AND ts = 1700000000`, nodeID).Scan(&sampledAt))
	assert.True(t, sampledAt.UTC().Equal(time.Unix(1700000000, 0).UTC()))

	batchSamples := make([]MetricSample, 0, 7)
	for i := int64(1); i <= 7; i++ {
		batchSamples = append(batchSamples, MetricSample{
			NodeID: nodeID,
			TS:     1700000000 + i*60,
			CPUPct: float64(i * 10),
			XrayUp: true,
		})
	}
	require.NoError(t, st.InsertMetricSamples(ctx, batchSamples))

	// Prune in small chunks (batchSize=2) across 5 matching rows (ts < 1700000300 -> 1700000000 + 60,120,180,240).
	prunedMetrics, err := st.PruneMetricSamplesBatched(ctx, 1700000300, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(5), prunedMetrics)

	// PruneMetricSamplesBeforeTime removes the next row (ts = 1700000300) when cutoff is 1700000360.
	prunedByTime, err := st.PruneMetricSamplesBeforeTime(ctx, time.Unix(1700000360, 0).UTC())
	require.NoError(t, err)
	assert.Equal(t, int64(1), prunedByTime)

	remMetrics, err := st.ListMetricSamples(ctx, nodeID, 0, 1800000000)
	require.NoError(t, err)
	assert.Len(t, remMetrics, 2)

	// 7. Verify chunked PruneAuditLogBatched and PruneResolvedAlertEventsBatched (preserving firing alerts!).
	for i := 0; i < 5; i++ {
		require.NoError(t, st.AppendAuditLog(ctx, &AuditLog{
			Actor:     "admin",
			Action:    "old.action",
			CreatedAt: baseTime.Add(-time.Duration(100+i) * 24 * time.Hour),
		}))
	}
	require.NoError(t, st.AppendAuditLog(ctx, &AuditLog{
		Actor:     "admin",
		Action:    "recent.action",
		CreatedAt: baseTime.Add(-5 * 24 * time.Hour),
	}))
	prunedAudit, err := st.PruneAuditLogBatched(ctx, baseTime.Add(-90*24*time.Hour), 2)
	require.NoError(t, err)
	assert.Equal(t, int64(5), prunedAudit)
	remAudit, err := st.ListAuditLogs(ctx, AuditLogFilter{Limit: 20})
	require.NoError(t, err)
	require.Len(t, remAudit, 1)
	assert.Equal(t, "recent.action", remAudit[0].Action)

	// Add 5 old resolved alert events + 1 recent resolved + keep existing old firing alerts.
	oldResolvedAt := baseTime.Add(-45 * 24 * time.Hour)
	for i := 0; i < 5; i++ {
		require.NoError(t, st.CreateAlertEvent(ctx, &AlertEvent{
			RuleID:     ruleID,
			NodeID:     &nodeID,
			Source:     AlertSourceRule,
			RuleName:   "old-resolved",
			Severity:   "warning",
			State:      "resolved",
			FiredAt:    oldResolvedAt.Add(-time.Hour),
			ResolvedAt: &oldResolvedAt,
		}))
	}
	recentResolvedAt := baseTime.Add(-2 * 24 * time.Hour)
	require.NoError(t, st.CreateAlertEvent(ctx, &AlertEvent{
		RuleID:     ruleID,
		NodeID:     &nodeID,
		Source:     AlertSourceRule,
		RuleName:   "recent-resolved",
		Severity:   "warning",
		State:      "resolved",
		FiredAt:    recentResolvedAt.Add(-time.Hour),
		ResolvedAt: &recentResolvedAt,
	}))

	// Backdate a firing event well past retention cutoff — it MUST NOT be pruned.
	_, err = st.pool.Exec(ctx, `UPDATE alert_events SET fired_at = $1 WHERE id = $2`,
		baseTime.Add(-120*24*time.Hour), dupNodeNewID)
	require.NoError(t, err)

	prunedAlerts, err := st.PruneResolvedAlertEventsBatched(ctx, baseTime.Add(-30*24*time.Hour), 2)
	require.NoError(t, err)
	assert.Equal(t, int64(5), prunedAlerts)

	stillFiring, err := st.GetAlertEventByID(ctx, dupNodeNewID)
	require.NoError(t, err)
	assert.Equal(t, "firing", stillFiring.State, "firing alerts must never be pruned by retention")
}
