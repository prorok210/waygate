package store

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0023WebhookIndexHygiene(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := openStoreThroughMigration(t, 22)
	require.NoError(t, st.Migrate(ctx))

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 23, ver)

	var dueDef, createdDef string
	require.NoError(t, st.pool.QueryRow(ctx, `
		SELECT indexdef FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname = 'idx_event_webhook_deliveries_due'`,
	).Scan(&dueDef))
	require.NoError(t, st.pool.QueryRow(ctx, `
		SELECT indexdef FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname = 'idx_event_webhook_deliveries_created'`,
	).Scan(&createdDef))

	assert.Contains(t, dueDef, "next_attempt_at, id")
	assert.NotContains(t, strings.ToLower(dueDef), "(status, next_attempt_at")
	assert.Contains(t, dueDef, "webhook.test")
	assert.Contains(t, dueDef, "pending")
	assert.Contains(t, dueDef, "failed")

	assert.Contains(t, createdDef, "created_at, id")
	assert.Contains(t, createdDef, "delivered")
	assert.Contains(t, createdDef, "dead")
}
