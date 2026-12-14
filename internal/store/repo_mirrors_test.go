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
		DNSZoneID:       "zone-001",
		DNSZoneName:     "example.com",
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
	assert.Equal(t, "zone-001", created.DNSZoneID)
	assert.Equal(t, "example.com", created.DNSZoneName)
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
	fetched.DNSZoneID = "zone-002"
	fetched.DNSZoneName = "edge.example.com"
	fetched.Enabled = false
	fetched.Status = MirrorStatusDisabled
	updated, err := s.UpdateMirror(ctx, fetched)
	require.NoError(t, err)
	assert.Equal(t, 443, updated.ListenPort)
	assert.Equal(t, "zone-002", updated.DNSZoneID)
	assert.Equal(t, "edge.example.com", updated.DNSZoneName)
	assert.False(t, updated.Enabled)
	assert.Equal(t, MirrorStatusDisabled, updated.Status)

	// Deleting node2 cascades to altPortMirror automatically.
	require.NoError(t, s.DeleteNode(ctx, node2.ID))
	_, err = s.GetMirror(ctx, altPortMirror.ID)
	require.ErrorIs(t, err, ErrNotFound)

	// Enforce MaxSubscriptionMirrors (64) globally.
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
	_, err := s.pool.Exec(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ('letsencrypt', 'admin@example.com', 'https://acme.example.com/acct/1', E'\\x0102'::bytea, '2026-01-01T00:00:00Z'::timestamptz)
	`)
	require.NoError(t, err)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ('letsencrypt', 'admin@example.com', 'https://acme.example.com/acct/2', E'\\x0304'::bytea, '2026-01-01T00:00:00Z'::timestamptz)
	`)
	require.Error(t, err)

	// Invalid listen_port CHECK fails closed.
	_, err = s.pool.Exec(ctx, `
		INSERT INTO subscription_mirrors (node_id, domain, listen_port, created_at, updated_at)
		VALUES ($1, 'badport.example.com', 70000, '2026-01-01T00:00:00Z'::timestamptz, '2026-01-01T00:00:00Z'::timestamptz)
	`, node.ID)
	require.Error(t, err)

	// Removed agent_sni_mux listen_mode fails CHECK constraint.
	_, err = s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node.ID,
		Domain:     "mux.example.com",
		ListenMode: "agent_sni_mux",
		ListenPort: 443,
		TLSMode:    MirrorTLSModeACMEALPN01,
		Enabled:    true,
	})
	require.ErrorIs(t, err, ErrInvalidInput)

	// Supported haproxy_sni + acme_alpn01 persist cleanly.
	haMirror, err := s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node.ID,
		Domain:     "ha.example.com",
		ListenMode: MirrorListenModeHAProxySNI,
		ListenPort: 443,
		TLSMode:    MirrorTLSModeACMEALPN01,
		Enabled:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeHAProxySNI, haMirror.ListenMode)
	assert.Equal(t, MirrorTLSModeACMEALPN01, haMirror.TLSMode)
}

func TestMirrorsACMEAccountsCRUDAndAutoDNSFields(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	node := createTestReverseNode(t, s, "rev-autodns-node")

	dnsProv := &Provider{
		Name:      "cf-dns",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:cipher",
	}
	require.NoError(t, s.CreateProvider(ctx, dnsProv))
	vmProv := &Provider{
		Name:      "hetzner-vm",
		Kind:      "hetzner",
		Category:  "vm",
		ConfigEnc: "v1:cipher",
	}
	require.NoError(t, s.CreateProvider(ctx, vmProv))

	// Wrong category provider rejected.
	_, err := s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:        node.ID,
		Domain:        "badcat.example.com",
		ListenPort:    443,
		TLSMode:       MirrorTLSModeACMEDNS01,
		DNSProviderID: &vmProv.ID,
		AutoDNS:       true,
		Enabled:       true,
	})
	require.ErrorIs(t, err, ErrInvalidInput)

	// Valid acme_alpn01 + auto_dns + dns_provider_id persists and clears cleanly on provider delete.
	m, err := s.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:        node.ID,
		Domain:        "alpn.example.com",
		ListenPort:    443,
		TLSMode:       MirrorTLSModeACMEALPN01,
		ACMEProvider:  "letsencrypt",
		ACMEEmail:     "ops@example.com",
		DNSProviderID: &dnsProv.ID,
		AutoDNS:       true,
		DNSProxied:    false,
		Enabled:       true,
	})
	require.NoError(t, err)
	require.NotNil(t, m.DNSProviderID)
	assert.Equal(t, dnsProv.ID, *m.DNSProviderID)
	assert.True(t, m.AutoDNS)
	assert.False(t, m.DNSProxied)
	assert.Equal(t, MirrorTLSModeACMEALPN01, m.TLSMode)

	// ACME account upsert and retrieval.
	_, err = s.GetACMEAccount(ctx, "letsencrypt", "ops@example.com")
	require.ErrorIs(t, err, ErrNotFound)

	createdAcct, err := s.UpsertACMEAccount(ctx, &ACMEAccount{
		Provider:      "LetsEncrypt",
		Email:         "OPS@example.com",
		AccountURL:    "https://acme.example.com/acct/100",
		AccountKeyEnc: []byte("enc-key-v1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "letsencrypt", createdAcct.Provider)
	assert.Equal(t, "ops@example.com", createdAcct.Email)
	assert.Equal(t, "https://acme.example.com/acct/100", createdAcct.AccountURL)
	assert.Equal(t, []byte("enc-key-v1"), createdAcct.AccountKeyEnc)

	updatedAcct, err := s.UpsertACMEAccount(ctx, &ACMEAccount{
		Provider:      "letsencrypt",
		Email:         "ops@example.com",
		AccountURL:    "https://acme.example.com/acct/200",
		AccountKeyEnc: []byte("enc-key-v2"),
	})
	require.NoError(t, err)
	assert.Equal(t, createdAcct.ID, updatedAcct.ID)
	assert.Equal(t, "https://acme.example.com/acct/200", updatedAcct.AccountURL)
	assert.Equal(t, []byte("enc-key-v2"), updatedAcct.AccountKeyEnc)

	// Deleting DNS provider nulls mirror's dns_provider_id cleanly.
	require.NoError(t, s.DeleteProvider(ctx, dnsProv.ID))
	reloaded, err := s.GetMirror(ctx, m.ID)
	require.NoError(t, err)
	assert.Nil(t, reloaded.DNSProviderID)
}
