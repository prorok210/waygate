-- Migration 0014: Partial indexes for subscription expiry and quota reset scans
-- executed during periodic traffic accounting batches.

CREATE INDEX IF NOT EXISTS idx_subscriptions_active_expire_at
    ON subscriptions (expire_at)
    WHERE status NOT IN ('disabled', 'expired') AND expire_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_subscriptions_reset_strategy
    ON subscriptions (traffic_reset_strategy, (COALESCE(last_reset_at, created_at)))
    WHERE traffic_reset_strategy <> 'none';

CREATE INDEX IF NOT EXISTS idx_subscriptions_active_quota_breached
    ON subscriptions (id)
    WHERE status NOT IN ('disabled', 'expired', 'limited')
      AND traffic_limit_bytes > 0
      AND traffic_used_bytes >= traffic_limit_bytes;
