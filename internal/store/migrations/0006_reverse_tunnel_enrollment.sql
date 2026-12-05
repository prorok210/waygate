ALTER TABLE nodes ADD COLUMN connection_mode TEXT NOT NULL DEFAULT 'direct' CHECK (connection_mode IN ('direct', 'reverse'));
ALTER TABLE nodes ADD COLUMN agent_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX idx_nodes_agent_id ON nodes(agent_id) WHERE agent_id != '';

CREATE TABLE node_join_tokens (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	token_hash TEXT NOT NULL UNIQUE,
	node_name TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	used_at TEXT NULL,
	used_node_id INTEGER NULL REFERENCES nodes(id) ON DELETE SET NULL,
	revoked_at TEXT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX idx_node_join_tokens_expires_at ON node_join_tokens(expires_at);
