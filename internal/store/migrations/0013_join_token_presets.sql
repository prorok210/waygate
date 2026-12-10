-- Persist optional node onboarding presets on reverse-tunnel join tokens so
-- one-command enrollment applies host label, public addresses, enabled state,
-- and cloud/DNS provider bindings atomically when the agent enrolls.
ALTER TABLE node_join_tokens ADD COLUMN host_label_base TEXT NOT NULL DEFAULT '';
ALTER TABLE node_join_tokens ADD COLUMN public_domain TEXT NOT NULL DEFAULT '';
ALTER TABLE node_join_tokens ADD COLUMN public_ipv4 TEXT NOT NULL DEFAULT '';
ALTER TABLE node_join_tokens ADD COLUMN public_ipv6 TEXT NOT NULL DEFAULT '';
ALTER TABLE node_join_tokens ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1));
ALTER TABLE node_join_tokens ADD COLUMN ip_provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL;
ALTER TABLE node_join_tokens ADD COLUMN ip_provider_meta_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE node_join_tokens ADD COLUMN dns_provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL;
ALTER TABLE node_join_tokens ADD COLUMN dns_provider_meta_json TEXT NOT NULL DEFAULT '{}';
