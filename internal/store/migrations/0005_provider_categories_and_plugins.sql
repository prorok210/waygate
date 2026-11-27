ALTER TABLE ip_rotations RENAME TO ip_rotations_legacy;
DROP INDEX IF EXISTS idx_ip_rotations_node_state;
DROP INDEX IF EXISTS idx_ip_rotations_created_at;

ALTER TABLE providers RENAME TO providers_legacy;

CREATE TABLE providers (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL CHECK (length(kind) >= 2 AND length(kind) <= 32 AND kind GLOB '[a-z]*' AND kind NOT GLOB '*[^a-z0-9_-]*'),
	category TEXT NOT NULL CHECK (category IN ('vm', 'dns')),
	config_enc TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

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

INSERT INTO providers(id, name, kind, category, config_enc, created_at, updated_at)
SELECT
	id,
	name,
	kind,
	CASE WHEN kind = 'cloudflare' THEN 'dns' ELSE 'vm' END,
	config_enc,
	created_at,
	updated_at
FROM providers_legacy;

INSERT INTO ip_rotations(
	id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
	plan_json, rollback_json, error, created_at, updated_at
)
SELECT
	id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
	plan_json, rollback_json, error, created_at, updated_at
FROM ip_rotations_legacy;

DELETE FROM sqlite_sequence WHERE name IN ('providers', 'ip_rotations');
INSERT INTO sqlite_sequence(name, seq)
SELECT 'providers', MAX(
	COALESCE((SELECT MAX(id) FROM providers), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'providers_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM providers) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'providers_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'ip_rotations', MAX(
	COALESCE((SELECT MAX(id) FROM ip_rotations), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'ip_rotations_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM ip_rotations) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'ip_rotations_legacy');

DROP TABLE ip_rotations_legacy;
DROP TABLE providers_legacy;
