-- Migration 0025: Persist latest chain probe result on chains.
ALTER TABLE chains
    ADD COLUMN IF NOT EXISTS last_probe_ok BOOLEAN NULL,
    ADD COLUMN IF NOT EXISTS last_probe_status TEXT NOT NULL DEFAULT '' CHECK (last_probe_status IN ('', 'ok', 'degraded', 'failed')),
    ADD COLUMN IF NOT EXISTS last_probe_rtt_ms BIGINT NOT NULL DEFAULT 0 CHECK (last_probe_rtt_ms >= 0),
    ADD COLUMN IF NOT EXISTS last_probe_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_probe_at TIMESTAMPTZ NULL;
