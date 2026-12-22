DROP TABLE IF EXISTS ip_rotations;

DROP INDEX IF EXISTS idx_nodes_ip_provider_id;

ALTER TABLE nodes
	DROP COLUMN IF EXISTS ip_provider_id,
	DROP COLUMN IF EXISTS ip_provider_meta_json,
	ADD COLUMN detected_ipv4 TEXT NOT NULL DEFAULT '',
	ADD COLUMN detected_ipv6 TEXT NOT NULL DEFAULT '',
	ADD COLUMN detected_ip_source TEXT NOT NULL DEFAULT '' CHECK (detected_ip_source IN ('', 'host_interface', 'tunnel_peer')),
	ADD COLUMN detected_ip_at TIMESTAMPTZ NULL;

ALTER TABLE node_join_tokens
	DROP COLUMN IF EXISTS ip_provider_id,
	DROP COLUMN IF EXISTS ip_provider_meta_json;

DELETE FROM providers WHERE category <> 'dns';

ALTER TABLE providers
	DROP CONSTRAINT IF EXISTS providers_category_check,
	ADD CONSTRAINT providers_category_check CHECK (category = 'dns');
