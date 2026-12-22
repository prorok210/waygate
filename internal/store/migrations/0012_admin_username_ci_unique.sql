-- Enforce case-insensitive uniqueness on admin usernames (LOW-04).
CREATE UNIQUE INDEX IF NOT EXISTS uq_admins_username_lower
    ON admins (LOWER(username));
