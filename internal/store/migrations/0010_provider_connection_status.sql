-- Persist last provider connectivity test outcome across reloads and restarts.
ALTER TABLE providers ADD COLUMN last_test_ok INTEGER NULL CHECK (last_test_ok IS NULL OR last_test_ok IN (0, 1));
ALTER TABLE providers ADD COLUMN last_test_at TEXT NULL;
ALTER TABLE providers ADD COLUMN last_test_detail TEXT NOT NULL DEFAULT '';
