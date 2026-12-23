package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
)

type captureAuditStore struct {
	entries []*store.AuditLog
}

func (s *captureAuditStore) AppendAuditLog(_ context.Context, entry *store.AuditLog) error {
	s.entries = append(s.entries, entry)
	return nil
}

func TestAuditLoggerRedactsSecretsInActor(t *testing.T) {
	t.Parallel()

	cs := &captureAuditStore{}
	logger := NewAuditLogger(cs, func() time.Time { return time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC) })

	require.NoError(t, logger.RecordAudit(context.Background(), "Bearer superSecretTokenValue", "auth.login.failed", "auth", "", nil))
	require.NoError(t, logger.RecordAudit(context.Background(), "vless://11111111-1111-4111-8111-111111111111@198.51.100.1:443", "auth.login.failed", "auth", "", nil))
	require.NoError(t, logger.RecordAudit(context.Background(), "admin", "auth.login.success", "admin", "1", nil))

	require.Len(t, cs.entries, 3)
	assert.NotContains(t, cs.entries[0].Actor, "superSecretTokenValue")
	assert.Contains(t, cs.entries[0].Actor, redactedPlaceholder)
	assert.NotContains(t, cs.entries[1].Actor, "11111111-1111-4111-8111-111111111111")
	assert.Contains(t, cs.entries[1].Actor, redactedPlaceholder)
	assert.Equal(t, "admin", cs.entries[2].Actor)
}
