-- Migration 0023: Narrow webhook delivery partial indexes to match hot worker and pruner queries.

DROP INDEX IF EXISTS idx_event_webhook_deliveries_due;
CREATE INDEX idx_event_webhook_deliveries_due
    ON event_webhook_deliveries (next_attempt_at, id)
    WHERE status IN ('pending', 'failed') AND event_type <> 'webhook.test';

DROP INDEX IF EXISTS idx_event_webhook_deliveries_created;
CREATE INDEX idx_event_webhook_deliveries_created
    ON event_webhook_deliveries (created_at, id)
    WHERE status IN ('delivered', 'dead');
