-- Persist per-mirror bound DNS zone identifier and root zone name for multi-zone DNS/ACME providers.
ALTER TABLE subscription_mirrors ADD COLUMN dns_zone_id TEXT NOT NULL DEFAULT '';
ALTER TABLE subscription_mirrors ADD COLUMN dns_zone_name TEXT NOT NULL DEFAULT '';
