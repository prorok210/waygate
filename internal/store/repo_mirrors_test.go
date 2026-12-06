package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTestReverseNode(t *testing.T, s *Store, name string) *Node {
	t.Helper()
	n := &Node{
		Name:           name,
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-" + name,
		AgentAddr:      "192.0.2.10:9223",
		PublicIPv4:     "192.0.2.10",
		CoreType:       "xray",
		RealityMode:    "self_steal",
		RealitySNI:     "www.example.com",
		RealityDest:    "www.example.com:443",
		CoverTLSPort:   443,
		DirectPort:     443,
		TransitPort:    8443,
		HostLabelBase:  name,
		Enabled:        true,
	}
	require.NoError(t, s.CreateNode(context.Background(), n))
	return n
}

func TestMirrorsCRUDConstraintsCascadeAndLimit(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	node1 := createTestReverseNode(t, s, "rev-edge-1")
	node2 := createTestReverseNode(t, s, "rev-edge-2")

	notAfter := time.Now().UTC().Add(365 * 24 * time.Hour).Truncate(time.Second)
	created, err := s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:          node1.ID,
		Domain:          "sub1.example.com",
		ListenMode:      MirrorListenModeDedicatedPort,
		ListenPort:      2096,
		TLSMode:         MirrorTLSModeCustomPEM,
		CertPEM:         "CERT-PEM",
		KeyPEMEnc:       []byte("enc-key-bytes"),
		CertNotAfter:    &notAfter,
		CertIssuer:      "Cloudflare Origin CA",
		CertFingerprint: "abc123",
		Enabled:         true,
		Status:          MirrorStatusProvisioning,
	})
	require.NoError(t, err)
	assert.Equal(t, node1.ID, created.NodeID)
	assert.Equal(t, "rev-edge-1", created.NodeName)
	assert.Equal(t, NodeConnectionModeReverse, created.NodeConnectionMode)
	assert.True(t, created.NodeEnabled)
	assert.Equal(t, "sub1.example.com", created.Domain)
	assert.Equal(t, 2096, created.ListenPort)
	assert.Equal(t, []byte("enc-key-bytes"), created.KeyPEMEnc)
	require.NotNil(t, created.CertNotAfter)
	assert.True(t, created.CertNotAfter.Equal(notAfter))

	// Duplicate (domain, listen_port) must fail with ErrConflict.
	_, err = s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node2.ID,
		Domain:     "sub1.example.com",
		ListenPort: 2096,
		Enabled:    true,
		Status:     MirrorStatusProvisioning,
	})
	require.ErrorIs(t, err, ErrConflict)

	// Same domain on different listen_port is permitted.
	altPortMirror, err := s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node2.ID,
		Domain:     "sub1.example.com",
		ListenPort: 8443,
		Enabled:    true,
		Status:     MirrorStatusActive,
	})
	require.NoError(t, err)
	assert.Equal(t, 8443, altPortMirror.ListenPort)

	// Update runtime status and latency metrics.
	checkedAt := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, s.UpdateMirrorRuntime(ctx, created.ID, MirrorRuntimeUpdate{
		Status:              MirrorStatusActive,
		LastCheckAt:         &checkedAt,
		LastLatencyMs:       24,
		ConsecutiveFailures: 0,
	}))
	fetched, err := s.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, MirrorStatusActive, fetched.Status)
	assert.Equal(t, 24, fetched.LastLatencyMs)
	require.NotNil(t, fetched.LastCheckAt)
	assert.True(t, fetched.LastCheckAt.Equal(checkedAt))

	// List filters.
	byNode, err := s.ListMirrors(ctx, MirrorFilter{NodeID: &node1.ID})
	require.NoError(t, err)
	require.Len(t, byNode, 1)
	assert.Equal(t, created.ID, byNode[0].ID)

	byStatus, err := s.ListMirrors(ctx, MirrorFilter{Status: MirrorStatusActive})
	require.NoError(t, err)
	require.Len(t, byStatus, 2)

	// Update editable configuration.
	fetched.ListenPort = 443
	fetched.Enabled = false
	fetched.Status = MirrorStatusDisabled
	updated, err := s.UpdateMirror(ctx, fetched)
	require.NoError(t, err)
	assert.Equal(t, 443, updated.ListenPort)
	assert.False(t, updated.Enabled)
	assert.Equal(t, MirrorStatusDisabled, updated.Status)

	// Deleting node2 cascades to altPortMirror automatically.
	require.NoError(t, s.DeleteNode(ctx, node2.ID))
	_, err = s.GetMirror(ctx, altPortMirror.ID)
	require.ErrorIs(t, err, ErrNotFound)

	// Enforce MaxSubscriptionMirrors (16) globally.
	for i := 2; i <= MaxSubscriptionMirrors; i++ {
		_, err = s.CreateMirror(ctx, &SubscriptionMirror{
			NodeID:     node1.ID,
			Domain:     fmt.Sprintf("m%d.example.com", i),
			ListenPort: 2096,
			Enabled:    true,
			Status:     MirrorStatusProvisioning,
		})
		require.NoError(t, err)
	}
	_, err = s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node1.ID,
		Domain:     "overflow.example.com",
		ListenPort: 2096,
		Enabled:    true,
		Status:     MirrorStatusProvisioning,
	})
	require.ErrorIs(t, err, ErrMirrorLimitReached)

	// Delete frees capacity cleanly.
	require.NoError(t, s.DeleteMirror(ctx, created.ID))
	_, err = s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node1.ID,
		Domain:     "replacement.example.com",
		ListenPort: 2096,
		Enabled:    true,
		Status:     MirrorStatusProvisioning,
	})
	require.NoError(t, err)
}

func TestMirrorsACMEAccountsTablePresentAndSchemaConstraints(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	node := createTestReverseNode(t, s, "rev-check-node")

	// Verify acme_accounts table exists and enforces UNIQUE(provider, email).
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ('letsencrypt', 'admin@example.com', 'https://acme.example.com/acct/1', X'0102', '2026-01-01T00:00:00Z')
	`)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ('letsencrypt', 'admin@example.com', 'https://acme.example.com/acct/2', X'0304', '2026-01-01T00:00:00Z')
	`)
	require.Error(t, err)

	// Invalid listen_port CHECK fails closed.
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO subscription_mirrors (node_id, domain, listen_port, created_at, updated_at)
		VALUES (?, 'badport.example.com', 70000, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')
	`, node.ID)
	require.Error(t, err)
}
