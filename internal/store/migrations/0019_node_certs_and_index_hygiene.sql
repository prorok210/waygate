-- Migration 0019: node_certificates ledger, missing FK index on webauthn_challenges,
-- redundant index/constraint cleanup, vestigial providers.category removal, and
-- alert_rules.muted_until consolidation into alert_mutes.

-- 1. Certificate ledger for per-node mTLS serial history, renewal monotonicity, and revocation.
CREATE TABLE IF NOT EXISTS node_certificates (
    serial_hex TEXT PRIMARY KEY,
    node_id BIGINT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_node_certificates_node_revoked
    ON node_certificates (node_id, revoked_at);

INSERT INTO node_certificates (serial_hex, node_id, issued_at, expires_at, revoked_at)
SELECT
    norm.serial_hex,
    norm.node_id,
    norm.issued_at,
    norm.expires_at,
    rcs.revoked_at
FROM (
    SELECT
        LTRIM(REGEXP_REPLACE(REPLACE(REPLACE(LOWER(TRIM(n.last_cert_serial_hex)), ':', ''), '-', ''), '^0x', ''), '0') AS serial_hex,
        n.id AS node_id,
        COALESCE(n.created_at, NOW()) AS issued_at,
        n.last_cert_expires_at AS expires_at
    FROM nodes n
    WHERE n.last_cert_serial_hex IS NOT NULL
      AND TRIM(n.last_cert_serial_hex) <> ''
      AND n.last_cert_expires_at IS NOT NULL
) norm
LEFT JOIN revoked_cert_serials rcs ON rcs.serial_hex = norm.serial_hex
WHERE norm.serial_hex <> ''
ORDER BY norm.node_id ASC, norm.serial_hex ASC
ON CONFLICT (serial_hex) DO NOTHING;

-- 2. Missing partial FK index on webauthn_challenges(session_id) for session cascade deletes.
CREATE INDEX IF NOT EXISTS idx_webauthn_challenges_session_id
    ON webauthn_challenges (session_id)
    WHERE session_id IS NOT NULL;

-- 3. Drop unused index on metric_samples.sampled_at (all queries and retention filter on ts).
DROP INDEX IF EXISTS idx_metric_samples_sampled_at;

-- 4. Drop redundant case-sensitive UNIQUE constraint on admins(username);
-- case-insensitive uniqueness is enforced by uq_admins_username_lower (migration 0012).
DO $$
DECLARE
    con_name TEXT;
BEGIN
    SELECT c.conname
    INTO con_name
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace ns ON ns.oid = t.relnamespace
    JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = c.conkey[1]
    WHERE ns.nspname = current_schema()
      AND t.relname = 'admins'
      AND c.contype = 'u'
      AND array_length(c.conkey, 1) = 1
      AND a.attname = 'username'
    LIMIT 1;

    IF con_name IS NOT NULL THEN
        EXECUTE format('ALTER TABLE admins DROP CONSTRAINT %I', con_name);
    END IF;
END $$;

-- 5. Drop vestigial single-value providers.category column and check constraint.
ALTER TABLE providers
    DROP CONSTRAINT IF EXISTS providers_category_check,
    DROP COLUMN IF EXISTS category;

-- 6. Consolidate alert_rules.muted_until into alert_mutes and drop legacy column.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'alert_rules'
          AND column_name = 'muted_until'
    ) THEN
        INSERT INTO alert_mutes (rule_id, node_id, mode, muted_until, reason, created_by, created_at)
        SELECT ar.id, NULL, 'duration', ar.muted_until, 'Migrated from alert_rules.muted_until', 'migration-0019', NOW()
        FROM alert_rules ar
        WHERE ar.muted_until IS NOT NULL
          AND ar.muted_until > NOW()
          AND NOT EXISTS (
              SELECT 1
              FROM alert_mutes am
              WHERE am.rule_id = ar.id
                AND am.node_id IS NULL
                AND am.mode = 'duration'
                AND am.muted_until = ar.muted_until
          );

        ALTER TABLE alert_rules DROP COLUMN muted_until;
    END IF;
END $$;
