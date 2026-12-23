-- Migration 0021: Enable first-class sing-box routing profiles.
-- Extends routing_profiles.core_type CHECK constraint to allow 'singbox' alongside 'xray' and 'haproxy'.

DO $$
DECLARE
    con_name TEXT;
BEGIN
    FOR con_name IN
        SELECT c.conname
        FROM pg_constraint c
        WHERE c.conrelid = 'routing_profiles'::regclass
          AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%core_type%'
    LOOP
        EXECUTE format('ALTER TABLE routing_profiles DROP CONSTRAINT %I', con_name);
    END LOOP;

    ALTER TABLE routing_profiles
        ADD CONSTRAINT routing_profiles_core_type_check
        CHECK (core_type IN ('xray', 'haproxy', 'singbox'));
END $$;
