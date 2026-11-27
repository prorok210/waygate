-- Upgrade schema from v6 to v7:
-- 1. Rebuild nodes (universal role='node' default, publish_ipv6, wg_ip) and all FK-referencing
--    tables cleanly under PRAGMA foreign_keys = ON.
-- 2. Create external_gateways (migrated from upstreams while keeping legacy tables for Phase 1 compat).
-- 3. Create chains, chain_hops, and subscription_chains, and losslessly migrate v6 relays/exits/slots/subscriptions.

ALTER TABLE metric_samples RENAME TO metric_samples_legacy;
DROP INDEX IF EXISTS idx_metric_samples_node_ts;
DROP INDEX IF EXISTS idx_metric_samples_ts;

ALTER TABLE alert_events RENAME TO alert_events_legacy;
DROP INDEX IF EXISTS idx_alert_events_rule_node_state;
DROP INDEX IF EXISTS idx_alert_events_fired_at;

ALTER TABLE ip_checks RENAME TO ip_checks_legacy;
DROP INDEX IF EXISTS idx_ip_checks_node_checked;
DROP INDEX IF EXISTS idx_ip_checks_node_ip_family_time;
DROP INDEX IF EXISTS idx_ip_checks_checked_at;

ALTER TABLE ip_rotations RENAME TO ip_rotations_legacy;
DROP INDEX IF EXISTS idx_ip_rotations_node_state;
DROP INDEX IF EXISTS idx_ip_rotations_created_at;

ALTER TABLE nodes RENAME TO nodes_legacy;
DROP INDEX IF EXISTS idx_nodes_role_enabled;

CREATE TABLE nodes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	role TEXT NOT NULL DEFAULT 'node' CHECK (role IN ('node', 'exit', 'relay')),
	agent_addr TEXT NOT NULL,
	public_ipv4 TEXT NOT NULL DEFAULT '',
	public_ipv6 TEXT NOT NULL DEFAULT '',
	public_domain TEXT NOT NULL DEFAULT '',
	publish_ipv6 INTEGER NOT NULL DEFAULT 0 CHECK (publish_ipv6 IN (0, 1)),
	wg_ip TEXT NOT NULL DEFAULT '',
	reality_mode TEXT NOT NULL DEFAULT 'self_steal' CHECK (reality_mode IN ('self_steal', 'external')),
	reality_sni TEXT NOT NULL DEFAULT '',
	reality_dest TEXT NOT NULL DEFAULT '',
	cover_tls_port INTEGER NOT NULL DEFAULT 9443 CHECK (cover_tls_port >= 0 AND cover_tls_port <= 65535),
	exit_sni_mux INTEGER NOT NULL DEFAULT 0 CHECK (exit_sni_mux IN (0, 1)),
	direct_port INTEGER NOT NULL DEFAULT 8443 CHECK (direct_port >= 0 AND direct_port <= 65535),
	transit_port INTEGER NOT NULL DEFAULT 8444 CHECK (transit_port >= 0 AND transit_port <= 65535),
	relay_slot_ports_json TEXT NOT NULL DEFAULT '{}',
	client_transport TEXT NOT NULL DEFAULT 'xhttp' CHECK (client_transport IN ('xhttp', 'vision')),
	target_exit_node_id INTEGER NULL REFERENCES nodes(id) ON DELETE SET NULL,
	reality_private_key_enc TEXT NOT NULL DEFAULT '',
	reality_public_key TEXT NOT NULL DEFAULT '',
	reality_short_id TEXT NOT NULL DEFAULT '',
	host_label_base TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
	last_seen_at TEXT NULL,
	last_xray_version TEXT NOT NULL DEFAULT '',
	last_config_hash TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_nodes_role_enabled ON nodes(role, enabled);

CREATE TABLE metric_samples (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	ts INTEGER NOT NULL,
	cpu_pct REAL NOT NULL DEFAULT 0,
	mem_used_bytes INTEGER NOT NULL DEFAULT 0,
	mem_total_bytes INTEGER NOT NULL DEFAULT 0,
	net_rx_bps INTEGER NOT NULL DEFAULT 0,
	net_tx_bps INTEGER NOT NULL DEFAULT 0,
	disk_used_pct REAL NOT NULL DEFAULT 0,
	load1 REAL NOT NULL DEFAULT 0,
	xray_up INTEGER NOT NULL DEFAULT 0 CHECK (xray_up IN (0, 1)),
	active_users INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_metric_samples_node_ts ON metric_samples(node_id, ts);
CREATE INDEX idx_metric_samples_ts ON metric_samples(ts);

CREATE TABLE alert_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id INTEGER NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
	node_id INTEGER NULL REFERENCES nodes(id) ON DELETE CASCADE,
	state TEXT NOT NULL CHECK (state IN ('firing', 'resolved')),
	value REAL NOT NULL DEFAULT 0,
	message TEXT NOT NULL DEFAULT '',
	fired_at TEXT NOT NULL,
	resolved_at TEXT NULL
);
CREATE INDEX idx_alert_events_rule_node_state ON alert_events(rule_id, node_id, state);
CREATE INDEX idx_alert_events_fired_at ON alert_events(fired_at DESC, id DESC);

CREATE TABLE ip_checks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	ip TEXT NOT NULL,
	family TEXT NOT NULL CHECK (family IN ('ipv4', 'ipv6')),
	port INTEGER NOT NULL CHECK (port >= 1 AND port <= 65535),
	ok INTEGER NOT NULL CHECK (ok IN (0, 1)),
	rtt_ms INTEGER NOT NULL DEFAULT 0,
	detail TEXT NOT NULL DEFAULT '',
	checked_at TEXT NOT NULL
);
CREATE INDEX idx_ip_checks_node_checked ON ip_checks(node_id, checked_at DESC, id DESC);
CREATE INDEX idx_ip_checks_node_ip_family_time ON ip_checks(node_id, ip, family, checked_at DESC, id DESC);
CREATE INDEX idx_ip_checks_checked_at ON ip_checks(checked_at DESC, id DESC);

CREATE TABLE ip_rotations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL,
	state TEXT NOT NULL CHECK (state IN ('planned', 'gated', 'cutting_over', 'verifying', 'completed', 'rolling_back', 'rolled_back', 'failed')),
	old_ipv4 TEXT NOT NULL DEFAULT '',
	new_ipv4 TEXT NOT NULL DEFAULT '',
	old_ipv6 TEXT NOT NULL DEFAULT '',
	new_ipv6 TEXT NOT NULL DEFAULT '',
	plan_json TEXT NOT NULL DEFAULT '{}',
	rollback_json TEXT NOT NULL DEFAULT '{}',
	error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_ip_rotations_node_state ON ip_rotations(node_id, state);
CREATE INDEX idx_ip_rotations_created_at ON ip_rotations(created_at DESC, id DESC);

-- Insert nodes with NULL target_exit_node_id first so self-referential FK always resolves
-- cleanly under PRAGMA foreign_keys = ON even when a relay id < exit id.
INSERT INTO nodes(
	id, name, role, agent_addr, public_ipv4, public_ipv6, public_domain,
	publish_ipv6, wg_ip,
	reality_mode, reality_sni, reality_dest, cover_tls_port,
	exit_sni_mux, direct_port, transit_port, relay_slot_ports_json,
	client_transport, target_exit_node_id,
	reality_private_key_enc, reality_public_key, reality_short_id,
	host_label_base, enabled, last_seen_at, last_xray_version,
	last_config_hash, last_error, created_at, updated_at
)
SELECT
	id, name, role, agent_addr, public_ipv4, public_ipv6, public_domain,
	0, '',
	reality_mode, reality_sni, reality_dest, cover_tls_port,
	exit_sni_mux, direct_port, transit_port, relay_slot_ports_json,
	client_transport, target_exit_node_id,
	reality_private_key_enc, reality_public_key, reality_short_id,
	host_label_base, enabled, last_seen_at, last_xray_version,
	last_config_hash, last_error, created_at, updated_at
FROM nodes_legacy
ORDER BY CASE WHEN target_exit_node_id IS NULL THEN 0 ELSE 1 END, id ASC;

INSERT INTO metric_samples(
	id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
	net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
)
SELECT
	id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes,
	net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users
FROM metric_samples_legacy;

INSERT INTO alert_events(id, rule_id, node_id, state, value, message, fired_at, resolved_at)
SELECT id, rule_id, node_id, state, value, message, fired_at, resolved_at
FROM alert_events_legacy;

INSERT INTO ip_checks(id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at)
SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
FROM ip_checks_legacy;

INSERT INTO ip_rotations(
	id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
	plan_json, rollback_json, error, created_at, updated_at
)
SELECT
	id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
	plan_json, rollback_json, error, created_at, updated_at
FROM ip_rotations_legacy;

DELETE FROM sqlite_sequence WHERE name IN ('nodes', 'metric_samples', 'alert_events', 'ip_checks', 'ip_rotations');
INSERT INTO sqlite_sequence(name, seq)
SELECT 'nodes', MAX(
	COALESCE((SELECT MAX(id) FROM nodes), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'nodes_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM nodes) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'nodes_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'metric_samples', MAX(
	COALESCE((SELECT MAX(id) FROM metric_samples), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'metric_samples_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM metric_samples) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'metric_samples_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'alert_events', MAX(
	COALESCE((SELECT MAX(id) FROM alert_events), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'alert_events_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM alert_events) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'alert_events_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'ip_checks', MAX(
	COALESCE((SELECT MAX(id) FROM ip_checks), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'ip_checks_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM ip_checks) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'ip_checks_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'ip_rotations', MAX(
	COALESCE((SELECT MAX(id) FROM ip_rotations), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'ip_rotations_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM ip_rotations) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'ip_rotations_legacy');

DROP TABLE ip_rotations_legacy;
DROP TABLE ip_checks_legacy;
DROP TABLE alert_events_legacy;
DROP TABLE metric_samples_legacy;
DROP TABLE nodes_legacy;

-- 2. Create external_gateways and migrate existing upstreams losslessly.
CREATE TABLE external_gateways (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	protocol TEXT NOT NULL CHECK (protocol IN ('vless', 'vmess', 'trojan', 'shadowsocks', 'socks', 'http', 'wireguard')),
	config_enc TEXT NOT NULL,
	summary_json TEXT NOT NULL DEFAULT '{}',
	last_probe_ok INTEGER NULL CHECK (last_probe_ok IS NULL OR last_probe_ok IN (0, 1)),
	last_probe_rtt_ms INTEGER NOT NULL DEFAULT 0,
	last_probe_egress_ip TEXT NOT NULL DEFAULT '',
	last_probe_at TEXT NULL,
	last_probe_error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

INSERT INTO external_gateways(
	id, name, protocol, config_enc, summary_json,
	last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
	last_probe_at, last_probe_error, created_at, updated_at
)
SELECT
	u.id,
	CASE
		WHEN (SELECT COUNT(*) FROM upstreams u2 WHERE u2.name = u.name) > 1 THEN u.name || ' #' || u.id
		ELSE u.name
	END,
	u.protocol, u.config_enc, u.summary_json,
	u.last_probe_ok, u.last_probe_rtt_ms, u.last_probe_egress_ip,
	u.last_probe_at, u.last_probe_error, u.created_at, u.created_at
FROM upstreams u;

DELETE FROM sqlite_sequence WHERE name = 'external_gateways';
INSERT INTO sqlite_sequence(name, seq)
SELECT 'external_gateways', MAX(
	COALESCE((SELECT MAX(id) FROM external_gateways), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'upstreams'), 0)
)
WHERE EXISTS (SELECT 1 FROM external_gateways) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'upstreams');

-- 3. Create chains, chain_hops, and subscription_chains.
CREATE TABLE chains (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	label TEXT NOT NULL DEFAULT '',
	entry_port INTEGER NOT NULL DEFAULT 0 CHECK (entry_port >= 0 AND entry_port <= 65535),
	egress_mode TEXT NOT NULL DEFAULT 'direct' CHECK (egress_mode IN ('direct', 'gateway', 'blackhole')),
	gateway_id INTEGER NULL REFERENCES external_gateways(id) ON DELETE RESTRICT,
	enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
	legacy_slot INTEGER NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_chains_enabled ON chains(enabled);
CREATE INDEX idx_chains_legacy_slot ON chains(legacy_slot);

CREATE TABLE chain_hops (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	chain_id INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
	hop_order INTEGER NOT NULL CHECK (hop_order >= 0 AND hop_order <= 3),
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
	transit_family TEXT NOT NULL DEFAULT 'ipv4' CHECK (transit_family IN ('ipv4', 'ipv6', 'wg0')),
	transit_uuid TEXT NOT NULL DEFAULT '',
	UNIQUE(chain_id, hop_order),
	UNIQUE(chain_id, node_id)
);
CREATE INDEX idx_chain_hops_node_id ON chain_hops(node_id);

CREATE TABLE subscription_chains (
	subscription_id INTEGER NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
	chain_id INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
	client_uuid TEXT NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY(subscription_id, chain_id)
);
CREATE INDEX idx_subscription_chains_chain_id ON subscription_chains(chain_id);

-- 4. Migrate v6 relay -> exit slot topologies into 2-hop chains (legacy_slot = es.slot).
INSERT INTO chains(
	name, label, entry_port, egress_mode, gateway_id, enabled, legacy_slot, created_at, updated_at
)
SELECT
	lower(r.name || '-to-' || e.name || '-s' || es.slot) ||
	CASE
		WHEN (SELECT COUNT(*) FROM nodes n2 WHERE lower(n2.name) = lower(r.name)) > 1
		  OR (SELECT COUNT(*) FROM nodes n3 WHERE lower(n3.name) = lower(e.name)) > 1
		THEN '-r' || r.id || '-e' || e.id
		ELSE ''
	END,
	CASE WHEN TRIM(es.label) != '' THEN es.label ELSE r.name || ' -> ' || e.name END,
	CASE
		WHEN es.slot = 0 THEN 0
		ELSE CAST(COALESCE(CASE WHEN json_valid(r.relay_slot_ports_json) THEN json_extract(r.relay_slot_ports_json, '$."' || es.slot || '"') END, 0) AS INTEGER)
	END,
	CASE
		WHEN es.mode = 'upstream' AND es.active_upstream_id IS NOT NULL THEN 'gateway'
		WHEN es.mode = 'upstream' THEN 'blackhole'
		ELSE es.mode
	END,
	CASE WHEN es.mode = 'upstream' THEN es.active_upstream_id ELSE NULL END,
	CASE WHEN r.enabled = 1 AND e.enabled = 1 THEN 1 ELSE 0 END,
	es.slot,
	r.created_at,
	es.updated_at
FROM nodes r
JOIN nodes e ON e.id = COALESCE(
	r.target_exit_node_id,
	(SELECT id FROM nodes WHERE role = 'exit' ORDER BY enabled DESC, name ASC, id ASC LIMIT 1)
)
JOIN egress_slots es ON (
	es.slot = 0
	OR CAST(COALESCE(CASE WHEN json_valid(r.relay_slot_ports_json) THEN json_extract(r.relay_slot_ports_json, '$."' || es.slot || '"') END, 0) AS INTEGER) > 0
)
WHERE r.role = 'relay';

-- Hop 0 (relay entry) for migrated 2-hop chains.
INSERT INTO chain_hops(chain_id, hop_order, node_id, transit_family, transit_uuid)
SELECT
	c.id,
	0,
	r.id,
	'ipv4',
	''
FROM nodes r
JOIN nodes e ON e.id = COALESCE(
	r.target_exit_node_id,
	(SELECT id FROM nodes WHERE role = 'exit' ORDER BY enabled DESC, name ASC, id ASC LIMIT 1)
)
JOIN egress_slots es ON (
	es.slot = 0
	OR CAST(COALESCE(CASE WHEN json_valid(r.relay_slot_ports_json) THEN json_extract(r.relay_slot_ports_json, '$."' || es.slot || '"') END, 0) AS INTEGER) > 0
)
JOIN chains c ON c.name = (
	lower(r.name || '-to-' || e.name || '-s' || es.slot) ||
	CASE
		WHEN (SELECT COUNT(*) FROM nodes n2 WHERE lower(n2.name) = lower(r.name)) > 1
		  OR (SELECT COUNT(*) FROM nodes n3 WHERE lower(n3.name) = lower(e.name)) > 1
		THEN '-r' || r.id || '-e' || e.id
		ELSE ''
	END
)
WHERE r.role = 'relay';

-- Hop 1 (exit egress) with generated RFC 4122 UUIDv4 transit_uuid for migrated 2-hop chains.
INSERT INTO chain_hops(chain_id, hop_order, node_id, transit_family, transit_uuid)
SELECT
	c.id,
	1,
	e.id,
	'ipv4',
	lower(
		hex(randomblob(4)) || '-' ||
		hex(randomblob(2)) || '-4' ||
		substr(hex(randomblob(2)), 2, 3) || '-' ||
		substr('89ab', abs(random() % 4) + 1, 1) ||
		substr(hex(randomblob(2)), 2, 3) || '-' ||
		hex(randomblob(6))
	)
FROM nodes r
JOIN nodes e ON e.id = COALESCE(
	r.target_exit_node_id,
	(SELECT id FROM nodes WHERE role = 'exit' ORDER BY enabled DESC, name ASC, id ASC LIMIT 1)
)
JOIN egress_slots es ON (
	es.slot = 0
	OR CAST(COALESCE(CASE WHEN json_valid(r.relay_slot_ports_json) THEN json_extract(r.relay_slot_ports_json, '$."' || es.slot || '"') END, 0) AS INTEGER) > 0
)
JOIN chains c ON c.name = (
	lower(r.name || '-to-' || e.name || '-s' || es.slot) ||
	CASE
		WHEN (SELECT COUNT(*) FROM nodes n2 WHERE lower(n2.name) = lower(r.name)) > 1
		  OR (SELECT COUNT(*) FROM nodes n3 WHERE lower(n3.name) = lower(e.name)) > 1
		THEN '-r' || r.id || '-e' || e.id
		ELSE ''
	END
)
WHERE r.role = 'relay';

-- 5. Migrate each exit node into a 1-hop direct chain (legacy_slot IS NULL).
INSERT INTO chains(
	name, label, entry_port, egress_mode, gateway_id, enabled, legacy_slot, created_at, updated_at
)
SELECT
	lower(e.name || '-direct') ||
	CASE
		WHEN (SELECT COUNT(*) FROM nodes n2 WHERE lower(n2.name) = lower(e.name)) > 1
		  OR EXISTS (SELECT 1 FROM chains c2 WHERE c2.legacy_slot IS NOT NULL AND c2.name = lower(e.name || '-direct'))
		THEN '-n' || e.id
		ELSE ''
	END,
	CASE
		WHEN es.slot IS NOT NULL AND TRIM(es.label) != '' THEN es.label || ' (' || e.name || ')'
		ELSE e.name || ' Direct'
	END,
	0,
	CASE
		WHEN es.slot IS NULL THEN 'direct'
		WHEN es.mode = 'upstream' AND es.active_upstream_id IS NOT NULL THEN 'gateway'
		WHEN es.mode = 'upstream' THEN 'blackhole'
		ELSE es.mode
	END,
	CASE WHEN es.mode = 'upstream' THEN es.active_upstream_id ELSE NULL END,
	e.enabled,
	NULL,
	e.created_at,
	COALESCE(es.updated_at, e.updated_at)
FROM nodes e
LEFT JOIN egress_slots es ON es.slot = 0
WHERE e.role = 'exit';

INSERT INTO chain_hops(chain_id, hop_order, node_id, transit_family, transit_uuid)
SELECT
	c.id,
	0,
	e.id,
	'ipv4',
	''
FROM nodes e
JOIN chains c ON c.legacy_slot IS NULL AND c.name = (
	lower(e.name || '-direct') ||
	CASE
		WHEN (SELECT COUNT(*) FROM nodes n2 WHERE lower(n2.name) = lower(e.name)) > 1
		  OR EXISTS (SELECT 1 FROM chains c2 WHERE c2.legacy_slot IS NOT NULL AND c2.name = lower(e.name || '-direct'))
		THEN '-n' || e.id
		ELSE ''
	END
)
WHERE e.role = 'exit';

-- 6. Bind existing subscriptions to migrated chains preserving vless_uuid.
INSERT OR IGNORE INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
SELECT s.id, c.id, s.vless_uuid, s.created_at
FROM subscriptions s
JOIN chains c ON c.legacy_slot = s.assigned_slot;

INSERT OR IGNORE INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
SELECT s.id, c.id, s.vless_uuid, s.created_at
FROM subscriptions s
JOIN chains c ON c.legacy_slot IS NULL
WHERE s.allow_direct = 1
  AND (SELECT COUNT(*) FROM chain_hops ch WHERE ch.chain_id = c.id) = 1;
