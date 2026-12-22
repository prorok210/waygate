-- Admin RBAC roles (owner / operator / viewer) and mTLS certificate serial revocation list.
-- Existing admins safely default to 'owner' so upgrades never cause administrative lockout.

ALTER TABLE admins
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'owner'
    CHECK (role IN ('owner', 'operator', 'viewer'));

CREATE INDEX IF NOT EXISTS idx_admins_role ON admins(role);

CREATE TABLE IF NOT EXISTS revoked_cert_serials (
    serial_hex  TEXT PRIMARY KEY,
    subject_cn  TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    revoked_by  TEXT NOT NULL DEFAULT 'system',
    revoked_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_revoked_cert_serials_revoked_at
    ON revoked_cert_serials(revoked_at DESC);
