-- Migration 0020: Add least-privilege RBAC role ceiling to scoped API tokens.
-- Existing tokens default to 'owner' for backward compatibility; new tokens can
-- be issued with 'viewer', 'operator', or 'owner' (capped at the admin's role).

ALTER TABLE api_tokens
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'owner'
    CHECK (role IN ('owner', 'operator', 'viewer'));
