-- Migration 0010: Missing FK indexes, partial unique deduplication indexes,
-- metric_samples TIMESTAMPTZ helper column, alert_events retention index,
-- nodes.observed_config_hash separation, and redundant/dead column cleanup.

-- 1. Missing foreign-key indexes (prevents sequential scans on parent deletes/updates).
CREATE INDEX IF NOT EXISTS idx_chains_gateway_id
    ON chains (gateway_id);

CREATE INDEX IF NOT EXISTS idx_alert_events_node_id
    ON alert_events (node_id);

CREATE INDEX IF NOT EXISTS idx_alert_mutes_node_id
    ON alert_mutes (node_id);

CREATE INDEX IF NOT EXISTS idx_node_join_tokens_dns_provider_id
    ON node_join_tokens (dns_provider_id);

CREATE INDEX IF NOT EXISTS idx_node_join_tokens_used_node_id
    ON node_join_tokens (used_node_id);

CREATE INDEX IF NOT EXISTS idx_node_tls_certs_dns_provider_id
    ON node_tls_certs (dns_provider_id);

-- Guarded FK indexes for legacy IP-provider tables/columns that may be dropped by migration 0009.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'ip_rotations'
          AND column_name = 'provider_id'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_ip_rotations_provider_id ON ip_rotations (provider_id)';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'node_join_tokens'
          AND column_name = 'ip_provider_id'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_node_join_tokens_ip_provider_id ON node_join_tokens (ip_provider_id)';
    END IF;
END $$;

-- 2. Partial unique index preventing duplicate concurrent firing rule alerts per (rule_id, node_id).
-- Resolve older duplicate firing rows first so upgrading existing databases never fails.
WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY rule_id, COALESCE(node_id, 0)
               ORDER BY fired_at DESC, id DESC
           ) AS rn
    FROM alert_events
    WHERE state = 'firing' AND source = 'rule' AND rule_id IS NOT NULL
)
UPDATE alert_events ae
SET state = 'resolved',
    resolved_at = COALESCE(ae.resolved_at, NOW())
FROM ranked r
WHERE ae.id = r.id AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS uq_alert_events_firing_rule_node
    ON alert_events (rule_id, node_id) NULLS NOT DISTINCT
    WHERE state = 'firing' AND source = 'rule' AND rule_id IS NOT NULL;

-- Guarded partial unique index preventing concurrent active IP rotations per node if ip_rotations exists.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = current_schema()
          AND table_name = 'ip_rotations'
    ) THEN
        WITH ranked AS (
            SELECT id,
                   ROW_NUMBER() OVER (
                       PARTITION BY node_id
                       ORDER BY created_at DESC, id DESC
                   ) AS rn
            FROM ip_rotations
            WHERE state NOT IN ('completed', 'rolled_back', 'failed')
        )
        UPDATE ip_rotations r
        SET state = 'failed',
            error = CASE WHEN r.error = '' THEN 'superseded during migration 0010 deduplication' ELSE r.error END,
            updated_at = NOW()
        FROM ranked k
        WHERE r.id = k.id AND k.rn > 1;

        EXECUTE 'CREATE UNIQUE INDEX IF NOT EXISTS uq_ip_rotations_active_node ON ip_rotations (node_id) WHERE state NOT IN (''completed'', ''rolled_back'', ''failed'')';
    END IF;
END $$;

-- 3. Retention helper column and indexes for metric_samples & resolved alert_events.
ALTER TABLE metric_samples
    ADD COLUMN IF NOT EXISTS sampled_at TIMESTAMPTZ
    GENERATED ALWAYS AS (to_timestamp(ts::double precision)) STORED;

CREATE INDEX IF NOT EXISTS idx_metric_samples_sampled_at
    ON metric_samples (sampled_at);

CREATE INDEX IF NOT EXISTS idx_alert_events_resolved_retention
    ON alert_events (COALESCE(resolved_at, fired_at), id)
    WHERE state = 'resolved';

-- 4. Separate observed agent config hash from control-plane pushed last_config_hash
-- to eliminate ABA races between background health polling and config pushes.
ALTER TABLE nodes
    ADD COLUMN IF NOT EXISTS observed_config_hash TEXT NOT NULL DEFAULT '';

UPDATE nodes
SET observed_config_hash = last_config_hash
WHERE observed_config_hash = '' AND last_config_hash <> '';

-- 5. Clean up redundant/dead columns with zero behavioral breakage.
-- nodes.last_xray_version duplicated nodes.last_core_version; backfill before drop.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'nodes'
          AND column_name = 'last_xray_version'
    ) THEN
        UPDATE nodes
        SET last_core_version = last_xray_version
        WHERE last_core_version = '' AND last_xray_version <> '';

        ALTER TABLE nodes DROP COLUMN last_xray_version;
    END IF;
END $$;

-- subscription_mirrors.acme_dns_creds_enc was never read or written by any runtime path.
ALTER TABLE subscription_mirrors
    DROP COLUMN IF EXISTS acme_dns_creds_enc;
