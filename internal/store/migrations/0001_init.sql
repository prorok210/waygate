CREATE TABLE admins (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	totp_secret_enc TEXT NOT NULL DEFAULT '',
	totp_enabled INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0, 1)),
	totp_last_step INTEGER NOT NULL DEFAULT -1,
	recovery_hashes_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	admin_id INTEGER NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	csrf_token TEXT NOT NULL,
	user_agent TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	last_seen_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_admin_id ON sessions(admin_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE nodes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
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
	client_transport TEXT NOT NULL DEFAULT 'xhttp' CHECK (client_transport IN ('xhttp', 'vision')),
	reality_private_key_enc TEXT NOT NULL DEFAULT '',
	reality_public_key TEXT NOT NULL DEFAULT '',
	reality_short_id TEXT NOT NULL DEFAULT '',
	host_label_base TEXT NOT NULL DEFAULT '',
	ip_provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL,
	ip_provider_meta_json TEXT NOT NULL DEFAULT '{}',
	dns_provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL,
	dns_provider_meta_json TEXT NOT NULL DEFAULT '{}',
	enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
	last_seen_at TEXT NULL,
	last_xray_version TEXT NOT NULL DEFAULT '',
	last_config_hash TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_nodes_ip_provider_id ON nodes(ip_provider_id);
CREATE INDEX idx_nodes_dns_provider_id ON nodes(dns_provider_id);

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
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(user_id, name)
);
CREATE INDEX idx_subscriptions_user_id ON subscriptions(user_id);
CREATE INDEX idx_subscriptions_status ON subscriptions(status);

CREATE TABLE app_settings (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL DEFAULT '{}',
	secret_enc TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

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

CREATE TABLE chains (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	label TEXT NOT NULL DEFAULT '',
	entry_port INTEGER NOT NULL DEFAULT 0 CHECK (entry_port >= 0 AND entry_port <= 65535),
	egress_mode TEXT NOT NULL DEFAULT 'direct' CHECK (egress_mode IN ('direct', 'gateway', 'blackhole')),
	gateway_id INTEGER NULL REFERENCES external_gateways(id) ON DELETE RESTRICT,
	enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX idx_chains_enabled ON chains(enabled);

CREATE TABLE chain_hops (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	chain_id INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
	hop_order INTEGER NOT NULL CHECK (hop_order >= 0 AND hop_order <= 15),
	kind TEXT NOT NULL DEFAULT 'node' CHECK (kind IN ('node', 'gateway')),
	node_id INTEGER NULL REFERENCES nodes(id) ON DELETE RESTRICT,
	gateway_id INTEGER NULL REFERENCES external_gateways(id) ON DELETE RESTRICT,
	transit_family TEXT NOT NULL DEFAULT 'ipv4' CHECK (transit_family IN ('ipv4', 'ipv6', 'wg0', 'auto')),
	transit_uuid TEXT NOT NULL DEFAULT '',
	CHECK (hop_order > 0 OR kind = 'node'),
	CHECK (
		(kind = 'node' AND node_id IS NOT NULL AND gateway_id IS NULL AND transit_family IN ('ipv4', 'ipv6', 'wg0')) OR
		(kind = 'gateway' AND gateway_id IS NOT NULL AND node_id IS NULL AND transit_family = 'auto')
	),
	UNIQUE(chain_id, hop_order)
);
CREATE UNIQUE INDEX idx_chain_hops_chain_node ON chain_hops(chain_id, node_id) WHERE node_id IS NOT NULL;
CREATE UNIQUE INDEX idx_chain_hops_chain_gateway ON chain_hops(chain_id, gateway_id) WHERE gateway_id IS NOT NULL;
CREATE INDEX idx_chain_hops_node_id ON chain_hops(node_id);
CREATE INDEX idx_chain_hops_gateway_id ON chain_hops(gateway_id);

CREATE TABLE subscription_chains (
	subscription_id INTEGER NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
	chain_id INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
	client_uuid TEXT NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY(subscription_id, chain_id)
);
CREATE INDEX idx_subscription_chains_chain_id ON subscription_chains(chain_id);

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

CREATE TABLE alert_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	metric TEXT NOT NULL,
	operator TEXT NOT NULL CHECK (operator IN ('>', '>=', '<', '<=', '==')),
	threshold REAL NOT NULL,
	duration_sec INTEGER NOT NULL DEFAULT 0 CHECK (duration_sec >= 0),
	severity TEXT NOT NULL DEFAULT 'warning' CHECK (severity IN ('info', 'warning', 'critical')),
	enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
	is_builtin INTEGER NOT NULL DEFAULT 0 CHECK (is_builtin IN (0, 1)),
	builtin_key TEXT NULL UNIQUE,
	muted_until TEXT NULL
);

CREATE TABLE alert_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id INTEGER NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
	node_id INTEGER NULL REFERENCES nodes(id) ON DELETE CASCADE,
	source TEXT NOT NULL DEFAULT 'rule' CHECK (source IN ('rule', 'webhook')),
	rule_name TEXT NOT NULL DEFAULT '',
	severity TEXT NOT NULL DEFAULT '' CHECK (severity IN ('', 'info', 'warning', 'critical')),
	state TEXT NOT NULL CHECK (state IN ('firing', 'resolved')),
	value REAL NOT NULL DEFAULT 0,
	message TEXT NOT NULL DEFAULT '',
	meta_json TEXT NOT NULL DEFAULT '{}',
	fired_at TEXT NOT NULL,
	resolved_at TEXT NULL,
	CHECK (source != 'rule' OR rule_id IS NOT NULL)
);
CREATE INDEX idx_alert_events_rule_node_state ON alert_events(rule_id, node_id, state);
CREATE INDEX idx_alert_events_source_state_fired ON alert_events(source, state, fired_at DESC, id DESC);
CREATE INDEX idx_alert_events_fired_at ON alert_events(fired_at DESC, id DESC);

CREATE TABLE alert_mutes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id INTEGER NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
	node_id INTEGER NULL REFERENCES nodes(id) ON DELETE CASCADE,
	mode TEXT NOT NULL CHECK (mode IN ('duration', 'until_resolved')),
	muted_until TEXT NULL,
	reason TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	CHECK (rule_id IS NOT NULL OR node_id IS NOT NULL),
	CHECK ((mode = 'duration' AND muted_until IS NOT NULL) OR (mode = 'until_resolved' AND muted_until IS NULL))
);
CREATE INDEX idx_alert_mutes_rule_node ON alert_mutes(rule_id, node_id);
CREATE INDEX idx_alert_mutes_until ON alert_mutes(muted_until);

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

CREATE TABLE audit_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	actor TEXT NOT NULL,
	action TEXT NOT NULL,
	target_kind TEXT NOT NULL DEFAULT '',
	target_id TEXT NOT NULL DEFAULT '',
	meta_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);
CREATE INDEX idx_audit_log_created_at ON audit_log(created_at DESC, id DESC);
CREATE INDEX idx_audit_log_target ON audit_log(target_kind, target_id);
