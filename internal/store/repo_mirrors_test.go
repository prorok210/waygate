package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

func TestMigration0008UpgradeFromV7PreservesMirrors(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v7-upgrade.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	for v, name := range []string{
		"migrations/0001_init.sql",
		"migrations/0002_node_transit_transport.sql",
		"migrations/0003_node_multicore.sql",
		"migrations/0004_chain_transit_prefer.sql",
		"migrations/0005_agent_first_nodes.sql",
		"migrations/0006_reverse_tunnel_enrollment.sql",
		"migrations/0007_subscription_mirrors.sql",
	} {
		migSQL, readErr := fs.ReadFile(migrationsFS, name)
		require.NoError(t, readErr)
		_, execErr := rawDB.ExecContext(ctx, string(migSQL))
		require.NoError(t, execErr)
		if v == 0 {
			_, execErr = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
			require.NoError(t, execErr)
		}
		_, execErr = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, v+1, "2026-12-01T00:00:00Z")
		require.NoError(t, execErr)
	}
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, connection_mode, agent_addr, public_ipv4, core_type, enabled, created_at, updated_at)
		VALUES(1, 'v7-rev', 'reverse', '10.250.0.10:9223', '198.51.100.10', 'xray', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO subscription_mirrors(id, node_id, domain, listen_mode, listen_port, tls_mode, enabled, status, created_at, updated_at)
		VALUES(1, 1, 'legacy-mirror.example.com', 'dedicated_port', 2096, 'custom_pem', 1, 'active', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 13, ver)

	existing, err := st.GetMirror(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, "legacy-mirror.example.com", existing.Domain)
	assert.Nil(t, existing.DNSProviderID)
	assert.Empty(t, existing.DNSZoneID)
	assert.Empty(t, existing.DNSZoneName)
	assert.False(t, existing.AutoDNS)
	assert.False(t, existing.DNSProxied)

	// New acme_alpn01 CHECK constraint succeeds after upgrade.
	alpn, err := st.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     1,
		Domain:     "alpn-upgraded.example.com",
		ListenPort: 443,
		TLSMode:    MirrorTLSModeACMEALPN01,
		Enabled:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, MirrorTLSModeACMEALPN01, alpn.TLSMode)

	// Removed agent_sni_mux listen_mode fails CHECK constraint after v12.
	_, err = st.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     1,
		Domain:     "mux.example.com",
		ListenMode: "agent_sni_mux",
		ListenPort: 443,
		TLSMode:    MirrorTLSModeACMEALPN01,
		Enabled:    true,
	})
	require.Error(t, err)

	haMirror, err := st.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     1,
		Domain:     "ha.example.com",
		ListenMode: MirrorListenModeHAProxySNI,
		ListenPort: 443,
		TLSMode:    MirrorTLSModeCustomPEM,
		Enabled:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeHAProxySNI, haMirror.ListenMode)
}

func TestMigration0009UpgradeFromV8PreservesAutoDNSFields(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v8-upgrade.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	for v, name := range []string{
		"migrations/0001_init.sql",
		"migrations/0002_node_transit_transport.sql",
		"migrations/0003_node_multicore.sql",
		"migrations/0004_chain_transit_prefer.sql",
		"migrations/0005_agent_first_nodes.sql",
		"migrations/0006_reverse_tunnel_enrollment.sql",
		"migrations/0007_subscription_mirrors.sql",
		"migrations/0008_mirrors_acme_autodns.sql",
	} {
		migSQL, readErr := fs.ReadFile(migrationsFS, name)
		require.NoError(t, readErr)
		_, execErr := rawDB.ExecContext(ctx, string(migSQL))
		require.NoError(t, execErr)
		if v == 0 {
			_, execErr = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
			require.NoError(t, execErr)
		}
		_, execErr = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, v+1, "2026-12-01T00:00:00Z")
		require.NoError(t, execErr)
	}
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, connection_mode, agent_addr, public_ipv4, core_type, enabled, created_at, updated_at)
		VALUES(1, 'v8-rev', 'reverse', '10.250.0.10:9223', '198.51.100.10', 'xray', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO providers(id, name, kind, category, config_enc, created_at, updated_at)
		VALUES(10, 'cf-dns', 'cloudflare', 'dns', '{}', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO subscription_mirrors(id, node_id, domain, listen_mode, listen_port, tls_mode, dns_provider_id, auto_dns, dns_proxied, enabled, status, created_at, updated_at)
		VALUES(1, 1, 'v8-mirror.example.com', 'dedicated_port', 2096, 'acme_alpn01', 10, 1, 1, 1, 'active', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 13, ver)

	preserved, err := st.GetMirror(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, preserved.DNSProviderID)
	assert.Equal(t, int64(10), *preserved.DNSProviderID)
	assert.True(t, preserved.AutoDNS)
	assert.True(t, preserved.DNSProxied)
}

func TestMigration0012RemoveAgentSNIMuxUpgradeFromV11(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v11-upgrade.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	for v, name := range []string{
		"migrations/0001_init.sql",
		"migrations/0002_node_transit_transport.sql",
		"migrations/0003_node_multicore.sql",
		"migrations/0004_chain_transit_prefer.sql",
		"migrations/0005_agent_first_nodes.sql",
		"migrations/0006_reverse_tunnel_enrollment.sql",
		"migrations/0007_subscription_mirrors.sql",
		"migrations/0008_mirrors_acme_autodns.sql",
		"migrations/0009_mirrors_sni_mux_modes.sql",
		"migrations/0010_provider_connection_status.sql",
		"migrations/0011_mirrors_dns_zone.sql",
	} {
		migSQL, readErr := fs.ReadFile(migrationsFS, name)
		require.NoError(t, readErr)
		_, execErr := rawDB.ExecContext(ctx, string(migSQL))
		require.NoError(t, execErr)
		if v == 0 {
			_, execErr = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
			require.NoError(t, execErr)
		}
		_, execErr = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, v+1, "2026-12-01T00:00:00Z")
		require.NoError(t, execErr)
	}

	// Seed nodes with core_type: none, xray, haproxy.
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, connection_mode, agent_addr, public_ipv4, core_type, enabled, created_at, updated_at) VALUES
		(1, 'none-edge', 'reverse', '10.250.0.11:9223', '198.51.100.11', 'none', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(2, 'xray-edge', 'reverse', '10.250.0.12:9223', '198.51.100.12', 'xray', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(3, 'ha-edge', 'reverse', '10.250.0.13:9223', '198.51.100.13', 'haproxy', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)

	// Seed agent_sni_mux rows across all core types plus existing dedicated_port and haproxy_sni rows.
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO subscription_mirrors(id, node_id, domain, listen_mode, listen_port, tls_mode, dns_zone_id, dns_zone_name, enabled, status, last_error, created_at, updated_at) VALUES
		(1, 1, 'none-mux.example.com', 'agent_sni_mux', 443, 'acme_alpn01', 'z1', 'example.com', 1, 'active', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(2, 2, 'xray-mux.example.com', 'agent_sni_mux', 443, 'acme_dns01', 'z2', 'example.com', 1, 'active', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(3, 3, 'ha-mux.example.com', 'agent_sni_mux', 443, 'custom_pem', '', '', 1, 'active', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(4, 2, 'xray-ded.example.com', 'dedicated_port', 8443, 'custom_pem', '', '', 1, 'active', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		(5, 3, 'ha-sni.example.com', 'haproxy_sni', 443, 'acme_alpn01', '', '', 1, 'active', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 13, ver)

	// 1. core_type=none agent_sni_mux -> dedicated_port:443, remains enabled/active with zone preserved.
	noneMir, err := st.GetMirror(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeDedicatedPort, noneMir.ListenMode)
	assert.Equal(t, 443, noneMir.ListenPort)
	assert.True(t, noneMir.Enabled)
	assert.Equal(t, MirrorStatusActive, noneMir.Status)
	assert.Empty(t, noneMir.LastError)
	assert.Equal(t, "z1", noneMir.DNSZoneID)
	assert.Equal(t, "example.com", noneMir.DNSZoneName)

	// 2. core_type=xray agent_sni_mux -> converted to dedicated_port, disabled with clear migration error.
	xrayMir, err := st.GetMirror(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeDedicatedPort, xrayMir.ListenMode)
	assert.Equal(t, 443, xrayMir.ListenPort)
	assert.False(t, xrayMir.Enabled)
	assert.Equal(t, MirrorStatusDisabled, xrayMir.Status)
	assert.Contains(t, xrayMir.LastError, "dedicated_port")
	assert.Equal(t, "z2", xrayMir.DNSZoneID)

	// 3. core_type=haproxy agent_sni_mux -> disabled with haproxy_sni/dedicated_port guidance.
	haMuxMir, err := st.GetMirror(ctx, 3)
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeDedicatedPort, haMuxMir.ListenMode)
	assert.False(t, haMuxMir.Enabled)
	assert.Equal(t, MirrorStatusDisabled, haMuxMir.Status)
	assert.Contains(t, haMuxMir.LastError, "haproxy_sni")

	// 4 & 5. Existing dedicated_port and haproxy_sni mirrors untouched.
	dedMir, err := st.GetMirror(ctx, 4)
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeDedicatedPort, dedMir.ListenMode)
	assert.Equal(t, 8443, dedMir.ListenPort)
	assert.True(t, dedMir.Enabled)

	haSNIMir, err := st.GetMirror(ctx, 5)
	require.NoError(t, err)
	assert.Equal(t, MirrorListenModeHAProxySNI, haSNIMir.ListenMode)
	assert.Equal(t, 443, haSNIMir.ListenPort)
	assert.True(t, haSNIMir.Enabled)
}
