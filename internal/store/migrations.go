package store

import (
	"context"
	"fmt"
)

type migration struct {
	version    int
	statements []string
}

var migrations = []migration{
	{
		version: 1,
		statements: []string{
			`CREATE TABLE admins (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				username TEXT NOT NULL UNIQUE,
				password_hash TEXT NOT NULL,
				totp_secret_enc TEXT NOT NULL DEFAULT '',
				totp_enabled INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0, 1)),
				recovery_hashes_json TEXT NOT NULL DEFAULT '[]',
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			);`,
			`CREATE TABLE sessions (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				admin_id INTEGER NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
				token_hash TEXT NOT NULL UNIQUE,
				csrf_token TEXT NOT NULL,
				expires_at TEXT NOT NULL,
				last_seen_at TEXT NOT NULL,
				created_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_sessions_admin_id ON sessions(admin_id);`,
			`CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);`,

			`CREATE TABLE nodes (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL UNIQUE,
				role TEXT NOT NULL CHECK (role IN ('exit', 'relay')),
				agent_addr TEXT NOT NULL,
				public_ipv4 TEXT NOT NULL DEFAULT '',
				public_ipv6 TEXT NOT NULL DEFAULT '',
				reality_mode TEXT NOT NULL DEFAULT 'self_steal' CHECK (reality_mode IN ('self_steal', 'external')),
				reality_sni TEXT NOT NULL DEFAULT '',
				reality_dest TEXT NOT NULL DEFAULT '',
				cover_tls_port INTEGER NOT NULL DEFAULT 9443 CHECK (cover_tls_port >= 0 AND cover_tls_port <= 65535),
				exit_sni_mux INTEGER NOT NULL DEFAULT 0 CHECK (exit_sni_mux IN (0, 1)),
				direct_port INTEGER NOT NULL DEFAULT 8443 CHECK (direct_port >= 0 AND direct_port <= 65535),
				transit_port INTEGER NOT NULL DEFAULT 8444 CHECK (transit_port >= 0 AND transit_port <= 65535),
				relay_slot_ports_json TEXT NOT NULL DEFAULT '{}',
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
			);`,
			`CREATE INDEX idx_nodes_role_enabled ON nodes(role, enabled);`,

			`CREATE TABLE users (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				username TEXT NOT NULL UNIQUE,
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
				updated_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_users_status ON users(status);`,
			`CREATE INDEX idx_users_assigned_slot ON users(assigned_slot);`,

			`CREATE TABLE upstreams (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				slot INTEGER NOT NULL CHECK (slot >= 0),
				name TEXT NOT NULL,
				protocol TEXT NOT NULL CHECK (protocol IN ('vless', 'vmess', 'trojan', 'shadowsocks', 'socks', 'http', 'wireguard')),
				config_enc TEXT NOT NULL,
				summary_json TEXT NOT NULL DEFAULT '{}',
				last_probe_ok INTEGER NULL CHECK (last_probe_ok IS NULL OR last_probe_ok IN (0, 1)),
				last_probe_rtt_ms INTEGER NOT NULL DEFAULT 0,
				last_probe_egress_ip TEXT NOT NULL DEFAULT '',
				last_probe_at TEXT NULL,
				last_probe_error TEXT NOT NULL DEFAULT '',
				created_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_upstreams_slot ON upstreams(slot);`,

			`CREATE TABLE egress_slots (
				slot INTEGER PRIMARY KEY CHECK (slot >= 0),
				mode TEXT NOT NULL CHECK (mode IN ('direct', 'upstream', 'blackhole')),
				active_upstream_id INTEGER NULL REFERENCES upstreams(id) ON DELETE SET NULL,
				transit_uuid TEXT NOT NULL UNIQUE,
				label TEXT NOT NULL DEFAULT '',
				updated_at TEXT NOT NULL
			);`,

			`CREATE TABLE upstream_history (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				slot INTEGER NOT NULL CHECK (slot >= 0),
				upstream_id INTEGER NULL REFERENCES upstreams(id) ON DELETE SET NULL,
				mode TEXT NOT NULL CHECK (mode IN ('direct', 'upstream', 'blackhole')),
				applied_by TEXT NOT NULL,
				applied_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_upstream_history_slot_applied ON upstream_history(slot, applied_at DESC, id DESC);`,

			`CREATE TABLE metric_samples (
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
			);`,
			`CREATE INDEX idx_metric_samples_node_ts ON metric_samples(node_id, ts);`,
			`CREATE INDEX idx_metric_samples_ts ON metric_samples(ts);`,

			`CREATE TABLE alert_rules (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL UNIQUE,
				metric TEXT NOT NULL,
				operator TEXT NOT NULL CHECK (operator IN ('>', '>=', '<', '<=', '==')),
				threshold REAL NOT NULL,
				duration_sec INTEGER NOT NULL DEFAULT 0 CHECK (duration_sec >= 0),
				severity TEXT NOT NULL DEFAULT 'warning' CHECK (severity IN ('info', 'warning', 'critical')),
				enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
				muted_until TEXT NULL
			);`,

			`CREATE TABLE alert_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				rule_id INTEGER NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
				node_id INTEGER NULL REFERENCES nodes(id) ON DELETE CASCADE,
				state TEXT NOT NULL CHECK (state IN ('firing', 'resolved')),
				value REAL NOT NULL DEFAULT 0,
				message TEXT NOT NULL DEFAULT '',
				fired_at TEXT NOT NULL,
				resolved_at TEXT NULL
			);`,
			`CREATE INDEX idx_alert_events_rule_node_state ON alert_events(rule_id, node_id, state);`,
			`CREATE INDEX idx_alert_events_fired_at ON alert_events(fired_at DESC, id DESC);`,

			`CREATE TABLE ip_checks (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
				ip TEXT NOT NULL,
				family TEXT NOT NULL CHECK (family IN ('ipv4', 'ipv6')),
				port INTEGER NOT NULL CHECK (port >= 1 AND port <= 65535),
				ok INTEGER NOT NULL CHECK (ok IN (0, 1)),
				rtt_ms INTEGER NOT NULL DEFAULT 0,
				detail TEXT NOT NULL DEFAULT '',
				checked_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_ip_checks_node_checked ON ip_checks(node_id, checked_at DESC, id DESC);`,

			`CREATE TABLE providers (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL UNIQUE,
				kind TEXT NOT NULL CHECK (kind IN ('manual', 'hetzner', 'sprintbox', 'cloudflare')),
				config_enc TEXT NOT NULL DEFAULT '',
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			);`,

			`CREATE TABLE ip_rotations (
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
			);`,
			`CREATE INDEX idx_ip_rotations_node_state ON ip_rotations(node_id, state);`,
			`CREATE INDEX idx_ip_rotations_created_at ON ip_rotations(created_at DESC, id DESC);`,

			`CREATE TABLE audit_log (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				actor TEXT NOT NULL,
				action TEXT NOT NULL,
				target_kind TEXT NOT NULL DEFAULT '',
				target_id TEXT NOT NULL DEFAULT '',
				meta_json TEXT NOT NULL DEFAULT '{}',
				created_at TEXT NOT NULL
			);`,
			`CREATE INDEX idx_audit_log_created_at ON audit_log(created_at DESC, id DESC);`,
			`CREATE INDEX idx_audit_log_target ON audit_log(target_kind, target_id);`,
		},
	},
	{
		version: 2,
		statements: []string{
			`ALTER TABLE admins ADD COLUMN totp_last_step INTEGER NOT NULL DEFAULT -1;`,
			`CREATE INDEX idx_ip_checks_node_ip_family_time ON ip_checks(node_id, ip, family, checked_at DESC, id DESC);`,
			`CREATE INDEX idx_ip_checks_checked_at ON ip_checks(checked_at DESC, id DESC);`,
		},
	},
	{
		version: 3,
		statements: []string{
			`ALTER TABLE sessions ADD COLUMN user_agent TEXT NOT NULL DEFAULT '';`,
			`ALTER TABLE nodes ADD COLUMN client_transport TEXT NOT NULL DEFAULT 'xhttp' CHECK (client_transport IN ('xhttp', 'vision'));`,
			`ALTER TABLE nodes ADD COLUMN target_exit_node_id INTEGER NULL REFERENCES nodes(id) ON DELETE SET NULL;`,
		},
	},
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	);`); err != nil {
		return fmt.Errorf("store: ensure schema_migrations: %w", err)
	}

	applied := make(map[int]bool)
	maxApplied := 0
	rows, err := s.db.Query(`SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan schema_migrations: %w", err)
		}
		applied[v] = true
		if v > maxApplied {
			maxApplied = v
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("store: iterate schema_migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close schema_migrations rows: %w", err)
	}

	latestKnown := 0
	if len(migrations) > 0 {
		latestKnown = migrations[len(migrations)-1].version
	}
	if maxApplied > latestKnown {
		return fmt.Errorf("store: database schema version %d is newer than supported version %d", maxApplied, latestKnown)
	}

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		if err := s.applyMigration(m); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) applyMigration(m migration) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("store: begin migration %d: %w", m.version, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	for i, stmt := range m.statements {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("store: migration %d statement %d: %w", m.version, i+1, err)
		}
	}
	if _, err := tx.Exec(
		`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`,
		m.version, formatTime(nowUTC()),
	); err != nil {
		return fmt.Errorf("store: record migration %d: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit migration %d: %w", m.version, err)
	}
	committed = true
	return nil
}

// SchemaVersion returns the highest applied migration version (0 if none).
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: query schema version: %w", err)
	}
	return v, nil
}
