ALTER TABLE nodes ADD COLUMN agent_version TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN installed_cores_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE nodes ADD COLUMN core_running INTEGER NOT NULL DEFAULT 0 CHECK (core_running IN (0, 1));
