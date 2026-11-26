ALTER TABLE users RENAME TO users_legacy;
DROP INDEX IF EXISTS idx_users_status;
DROP INDEX IF EXISTS idx_users_assigned_slot;

CREATE TABLE users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL DEFAULT '',
	telegram_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_users_status ON users(status);

CREATE TABLE subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	xray_email TEXT NOT NULL UNIQUE,
	vless_uuid TEXT NOT NULL UNIQUE,
	sub_token TEXT NOT NULL UNIQUE,
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'expired', 'limited')),
	traffic_limit_bytes INTEGER NOT NULL DEFAULT 0 CHECK (traffic_limit_bytes >= 0),
	traffic_used_bytes INTEGER NOT NULL DEFAULT 0 CHECK (traffic_used_bytes >= 0),
	traffic_reset_strategy TEXT NOT NULL DEFAULT 'none' CHECK (traffic_reset_strategy IN ('none', 'day', 'week', 'month')),
	last_reset_at TEXT NULL,
	expire_at TEXT NULL,
	assigned_slot INTEGER NOT NULL DEFAULT 0 CHECK (assigned_slot >= 0),
	allow_direct INTEGER NOT NULL DEFAULT 1 CHECK (allow_direct IN (0, 1)),
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(user_id, name)
);
CREATE INDEX idx_subscriptions_user_id ON subscriptions(user_id);
CREATE INDEX idx_subscriptions_status ON subscriptions(status);
CREATE INDEX idx_subscriptions_assigned_slot ON subscriptions(assigned_slot);

INSERT INTO users(id, username, display_name, telegram_id, status, note, created_at, updated_at)
SELECT
	id,
	username,
	'',
	'',
	CASE WHEN status = 'disabled' THEN 'disabled' ELSE 'active' END,
	note,
	created_at,
	updated_at
FROM users_legacy;

INSERT INTO subscriptions(
	user_id, name, xray_email, vless_uuid, sub_token, status,
	traffic_limit_bytes, traffic_used_bytes, traffic_reset_strategy,
	last_reset_at, expire_at, assigned_slot, allow_direct,
	note, created_at, updated_at
)
SELECT
	id,
	'default',
	username,
	vless_uuid,
	sub_token,
	status,
	traffic_limit_bytes,
	traffic_used_bytes,
	traffic_reset_strategy,
	last_reset_at,
	expire_at,
	assigned_slot,
	allow_direct,
	note,
	created_at,
	updated_at
FROM users_legacy;

DELETE FROM sqlite_sequence WHERE name IN ('users', 'subscriptions');
INSERT INTO sqlite_sequence(name, seq)
SELECT 'users', MAX(
	COALESCE((SELECT MAX(id) FROM users), 0),
	COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'users_legacy'), 0)
)
WHERE EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'users_legacy');

INSERT INTO sqlite_sequence(name, seq)
SELECT 'subscriptions', COALESCE((SELECT MAX(id) FROM subscriptions), 0)
WHERE EXISTS (SELECT 1 FROM subscriptions);

DROP TABLE users_legacy;

CREATE TABLE app_settings (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL DEFAULT '{}',
	secret_enc TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);
