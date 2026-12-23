package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
)

func TestMigration0022EventWebhooks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := openStoreThroughMigration(t, 21)
	require.NoError(t, st.Migrate(ctx))

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 23, ver)

	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	now := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	wh := &EventWebhook{
		Name:           "ops-webhook",
		URL:            "https://hooks.example.com/waygate",
		Events:         []string{"node.offline", "alert.fired"},
		Enabled:        true,
		TimeoutSeconds: 10,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = st.CreateEventWebhookWithSeal(ctx, wh, func(id int64) (string, error) {
		return box.EncryptStringV2("secret-value-for-test", AADEventWebhookSecret(id))
	})
	require.NoError(t, err)
	require.Positive(t, wh.ID)

	// Duplicate case-insensitive name fails with ErrConflict.
	dup := &EventWebhook{
		Name:           "OPS-WEBHOOK",
		URL:            "https://hooks2.example.com/waygate",
		Events:         []string{"node.online"},
		Enabled:        true,
		TimeoutSeconds: 10,
	}
	err = st.CreateEventWebhookWithSeal(ctx, dup, nil)
	require.ErrorIs(t, err, ErrConflict)

	// Timeout constraint fails for out-of-range values.
	_, dbErr := st.pool.Exec(ctx, `
		INSERT INTO event_webhooks(name, url, events, enabled, timeout_seconds, created_at, updated_at)
		VALUES('bad-timeout', 'https://hooks.example.com/t', '{}'::text[], TRUE, 60, $1, $1)`, now)
	require.Error(t, dbErr, "CHECK constraint must reject timeout_seconds > 30")

	// Enqueue only matches enabled webhooks subscribed to the event type.
	count, err := st.EnqueueEventWebhookDeliveries(ctx, "evt-1", "node.offline", `{"id":"evt-1","type":"node.offline"}`, now)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	countNone, err := st.EnqueueEventWebhookDeliveries(ctx, "evt-2", "user.created", `{"id":"evt-2","type":"user.created"}`, now)
	require.NoError(t, err)
	assert.Equal(t, 0, countNone)

	// Claim bumps attempts and extends next_attempt_at lease.
	claimed, err := st.ClaimDueEventWebhookDeliveries(ctx, now, 2*time.Minute, 10)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	assert.Equal(t, 1, claimed[0].Delivery.Attempts)
	assert.Equal(t, wh.ID, claimed[0].Webhook.ID)

	// Second claim at same instant sees zero rows due to lease.
	claimedAgain, err := st.ClaimDueEventWebhookDeliveries(ctx, now, 2*time.Minute, 10)
	require.NoError(t, err)
	assert.Empty(t, claimedAgain)

	// Record delivered updates both delivery and parent webhook summary atomically.
	status200 := 200
	deliveredAt := now.Add(time.Second)
	require.NoError(t, st.RecordEventWebhookDeliveryResult(
		ctx, claimed[0].Delivery.ID, wh.ID,
		WebhookDeliveryDelivered, 1, deliveredAt, &status200, "", &deliveredAt, deliveredAt,
	))

	gotWH, err := st.GetEventWebhookByID(ctx, wh.ID)
	require.NoError(t, err)
	require.NotNil(t, gotWH.LastStatusCode)
	assert.Equal(t, 200, *gotWH.LastStatusCode)
	require.NotNil(t, gotWH.LastDeliveryAt)
	assert.True(t, gotWH.LastDeliveryAt.Equal(deliveredAt))

	// Prune removes old terminal rows but retains pending/failed retries.
	oldTime := now.Add(-40 * 24 * time.Hour)
	oldDelivered := &EventWebhookDelivery{
		WebhookID: wh.ID, EventID: "evt-old-del", EventType: "node.offline",
		PayloadJSON: `{}`, Status: WebhookDeliveryDelivered, CreatedAt: oldTime, NextAttemptAt: oldTime,
	}
	oldPending := &EventWebhookDelivery{
		WebhookID: wh.ID, EventID: "evt-old-pend", EventType: "node.offline",
		PayloadJSON: `{}`, Status: WebhookDeliveryPending, CreatedAt: oldTime, NextAttemptAt: oldTime,
	}
	require.NoError(t, st.CreateEventWebhookDelivery(ctx, oldDelivered))
	require.NoError(t, st.CreateEventWebhookDelivery(ctx, oldPending))

	pruned, err := st.PruneEventWebhookDeliveriesBatched(ctx, now.Add(-30*24*time.Hour), 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), pruned)

	remaining, total, err := st.ListEventWebhookDeliveries(ctx, EventWebhookDeliveryFilter{WebhookID: wh.ID, Limit: 20})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	eventIDs := []string{remaining[0].EventID, remaining[1].EventID}
	assert.ElementsMatch(t, []string{"evt-1", "evt-old-pend"}, eventIDs)

	// Invalid delivery status rejected by DB CHECK constraint.
	_, dbStatusErr := st.pool.Exec(ctx, `
		INSERT INTO event_webhook_deliveries(webhook_id, event_id, event_type, payload_json, status, attempts, next_attempt_at, created_at)
		VALUES($1, 'evt-bad', 'node.offline', '{}'::jsonb, 'bogus', 0, $2, $2)`, wh.ID, now)
	require.Error(t, dbStatusErr)

	// Deleting webhook cascades deliveries.
	require.NoError(t, st.DeleteEventWebhook(ctx, wh.ID))
	var cnt int
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT COUNT(*) FROM event_webhook_deliveries WHERE webhook_id = $1`, wh.ID).Scan(&cnt))
	assert.Zero(t, cnt)
}
