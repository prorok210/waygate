-- Persist per-node cumulative traffic epoch state and per-email baselines in SQLite
-- so waygate-agent remains stateless and baseline updates commit atomically with
-- subscriptions.traffic_used_bytes and quota status transitions.
CREATE TABLE node_traffic_state (
	node_id INTEGER PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
	instance_id TEXT NOT NULL DEFAULT '',
	needs_baseline_seed INTEGER NOT NULL DEFAULT 0 CHECK (needs_baseline_seed IN (0, 1)),
	updated_at TEXT NOT NULL
);

CREATE TABLE node_traffic_baselines (
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	xray_email TEXT NOT NULL,
	uplink_bytes INTEGER NOT NULL DEFAULT 0 CHECK (uplink_bytes >= 0),
	downlink_bytes INTEGER NOT NULL DEFAULT 0 CHECK (downlink_bytes >= 0),
	updated_at TEXT NOT NULL,
	PRIMARY KEY (node_id, xray_email)
);

-- Seed existing Xray nodes that were previously polled under the legacy delta
-- protocol so their first cumulative poll after a zero-downtime upgrade records
-- existing in-memory Xray counters as baselines (delta = 0) without double-billing.
INSERT INTO node_traffic_state(node_id, instance_id, needs_baseline_seed, updated_at)
SELECT id, '', 1, updated_at
FROM nodes
WHERE last_seen_at IS NOT NULL AND core_type = 'xray';
