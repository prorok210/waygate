ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS step_up_expires_at TIMESTAMPTZ;
