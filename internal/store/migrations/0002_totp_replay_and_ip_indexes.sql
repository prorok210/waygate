ALTER TABLE admins ADD COLUMN totp_last_step INTEGER NOT NULL DEFAULT -1;
CREATE INDEX idx_ip_checks_node_ip_family_time ON ip_checks(node_id, ip, family, checked_at DESC, id DESC);
CREATE INDEX idx_ip_checks_checked_at ON ip_checks(checked_at DESC, id DESC);
