ALTER TABLE nodes ADD COLUMN core_type TEXT NOT NULL DEFAULT 'xray';
ALTER TABLE nodes ADD COLUMN core_config_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE nodes ADD COLUMN config_mode TEXT NOT NULL DEFAULT 'managed' CHECK (config_mode IN ('managed', 'template', 'raw'));
ALTER TABLE nodes ADD COLUMN config_template_enc TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN last_core_version TEXT NOT NULL DEFAULT '';

UPDATE nodes SET last_core_version = last_xray_version WHERE last_core_version = '' AND last_xray_version != '';
