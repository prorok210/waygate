package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

func testUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func testHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	_, err := rand.Read(b)
	require.NoError(t, err)
	return hex.EncodeToString(b)
}

// StoreSuite exercises Store repository operations against a fresh per-test
// isolated PostgreSQL schema.
type StoreSuite struct {
	suite.Suite
	ctx   context.Context
	dsn   string
	store *Store
}

func (s *StoreSuite) SetupTest() {
	s.ctx = context.Background()
	s.dsn = newTestSchemaDSN(s.T())
	st, err := OpenBootstrappedForTest(s.ctx, OpenOptions{
		DSN:            s.dsn,
		MaxConns:       4,
		MinConns:       0,
		ConnectTimeout: 10 * time.Second,
	})
	s.Require().NoError(err)
	s.store = st
}

func (s *StoreSuite) TearDownTest() {
	if s.store != nil {
		s.Require().NoError(s.store.Close())
		s.store = nil
	}
}

func TestStoreSuite(t *testing.T) {
	suite.Run(t, new(StoreSuite))
}

func TestOpenValidationPoolAndDatabaseInfo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Reject empty, NUL-containing, and malformed DSNs without echoing secrets.
	_, err := Open(ctx, OpenOptions{DSN: ""})
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = Open(ctx, OpenOptions{DSN: "postgres://user:pass@127.0.0.1:5432/db\x00"})
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = Open(ctx, OpenOptions{DSN: "postgres://user:super-secret-pw@127.0.0.1:badport/db"})
	require.ErrorIs(t, err, ErrInvalidInput)
	require.NotContains(t, err.Error(), "super-secret-pw")

	s := openTestStore(t)
	require.NoError(t, s.Ping(ctx))

	info := s.DatabaseInfo(ctx)
	assert.Equal(t, "postgresql", info.Engine)
	assert.Equal(t, "ok", info.Status)
	assert.NotEmpty(t, info.ServerVersion)
	assert.Equal(t, 25, info.SchemaVersion)
	assert.Equal(t, int32(4), info.Pool.MaxConns)

	// Verify session TimeZone is normalized to UTC.
	var tz string
	require.NoError(t, s.pool.QueryRow(ctx, `SHOW TimeZone`).Scan(&tz))
	assert.Equal(t, "UTC", tz)

	require.NoError(t, s.Close())
	degraded := s.DatabaseInfo(ctx)
	assert.Equal(t, "postgresql", degraded.Engine)
	assert.Equal(t, "degraded", degraded.Status)
}

func TestOpenBootstrappedForTestParityAndFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	stdDSN := newTestSchemaDSN(t)
	stdStore, err := Open(ctx, OpenOptions{DSN: stdDSN, MaxConns: 2, AutoMigrate: true})
	require.NoError(t, err)
	defer func() { _ = stdStore.Close() }()

	fastDSN := newTestSchemaDSN(t)
	fastStore, err := OpenBootstrappedForTest(ctx, OpenOptions{DSN: fastDSN, MaxConns: 2})
	require.NoError(t, err)
	defer func() { _ = fastStore.Close() }()

	stdVer, err := stdStore.SchemaVersion(ctx)
	require.NoError(t, err)
	fastVer, err := fastStore.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, stdVer, fastVer)

	listTables := func(st *Store) []string {
		rows, qerr := st.pool.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() ORDER BY tablename`)
		require.NoError(t, qerr)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			require.NoError(t, rows.Scan(&name))
			out = append(out, name)
		}
		require.NoError(t, rows.Err())
		return out
	}
	assert.Equal(t, listTables(stdStore), listTables(fastStore))

	stdRules, err := stdStore.ListAlertRules(ctx, false)
	require.NoError(t, err)
	fastRules, err := fastStore.ListAlertRules(ctx, false)
	require.NoError(t, err)
	require.Len(t, fastRules, len(stdRules))
	for i := range stdRules {
		assert.Equal(t, stdRules[i].BuiltinKey, fastRules[i].BuiltinKey)
		assert.Equal(t, stdRules[i].Metric, fastRules[i].Metric)
		assert.InDelta(t, stdRules[i].Threshold, fastRules[i].Threshold, 1e-9)
	}

	// Reopening the bootstrapped schema with AutoMigrate=false must pass verifySchemaCurrent.
	reopened, err := Open(ctx, OpenOptions{DSN: fastDSN, MaxConns: 2, AutoMigrate: false})
	require.NoError(t, err)
	require.NoError(t, reopened.Close())

	// Calling OpenBootstrappedForTest on an already-migrated schema must fail closed.
	_, err = OpenBootstrappedForTest(ctx, OpenOptions{DSN: fastDSN, MaxConns: 2})
	require.Error(t, err)

	// Calling OpenBootstrappedForTest on a non-wg_test_ schema (e.g. public) must fail closed.
	_, err = OpenBootstrappedForTest(ctx, OpenOptions{DSN: testBaseDSN(t), MaxConns: 2})
	require.ErrorIs(t, err, ErrInvalidInput)
}

func TestMigrationsSchemaAllTablesReopenAutoMigrateAndConcurrency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dsn := newTestSchemaDSN(t)

	// Opening with AutoMigrate=false against an empty schema fails closed with ErrSchemaOutOfDate.
	_, err := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: false})
	require.ErrorIs(t, err, ErrSchemaOutOfDate)

	// Concurrent startup migrations across 8 instances on the same schema serialize via pg_advisory_lock.
	const replicas = 8
	var wg sync.WaitGroup
	errCh := make(chan error, replicas)
	for range replicas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, oerr := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: true})
			if oerr != nil {
				errCh <- oerr
				return
			}
			_ = st.Close()
		}()
	}
	wg.Wait()
	close(errCh)
	for oerr := range errCh {
		require.NoError(t, oerr)
	}

	// Opening with AutoMigrate=false now succeeds cleanly.
	s1, err := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 4, AutoMigrate: false})
	require.NoError(t, err)

	ver, err := s1.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 25, ver)

	expectedTables := []string{
		"schema_migrations",
		"admins",
		"sessions",
		"nodes",
		"node_join_tokens",
		"node_traffic_state",
		"node_traffic_baselines",
		"users",
		"subscriptions",
		"app_settings",
		"external_gateways",
		"chains",
		"chain_hops",
		"subscription_chains",
		"metric_samples",
		"alert_rules",
		"alert_events",
		"alert_mutes",
		"ip_checks",
		"providers",
		"audit_log",
		"subscription_mirrors",
		"acme_accounts",
		"node_tls_certs",
		"revoked_cert_serials",
		"api_tokens",
		"admin_webauthn_credentials",
		"webauthn_challenges",
		"routing_profiles",
		"node_routing_profiles",
		"node_certificates",
		"event_webhooks",
		"event_webhook_deliveries",
		"subscription_ip_history",
	}

	existing := make(map[string]bool)
	rows, err := s1.pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()`)
	require.NoError(t, err)
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		existing[name] = true
	}
	rows.Close()
	require.NoError(t, rows.Err())

	for _, tbl := range expectedTables {
		assert.True(t, existing[tbl], "missing expected table %q", tbl)
	}
	for _, removedTbl := range []string{"egress_slots", "upstreams", "upstream_history", "ip_rotations"} {
		assert.False(t, existing[removedTbl], "legacy table %q should not exist", removedTbl)
	}

	// Verify active indexes exist and legacy indexes are absent.
	for _, idxName := range []string{
		"idx_sessions_admin_id",
		"idx_sessions_expires_at",
		"idx_nodes_dns_provider_id",
		"idx_nodes_agent_id",
		"idx_metric_samples_node_ts",
		"idx_metric_samples_ts",
		"idx_alert_events_rule_node_state",
		"idx_alert_events_source_state_fired",
		"idx_alert_events_fired_at",
		"idx_alert_mutes_rule_node",
		"idx_alert_mutes_until",
		"idx_ip_checks_node_checked",
		"idx_ip_checks_node_ip_family_time",
		"idx_ip_checks_checked_at",
		"idx_audit_log_created_at",
		"idx_audit_log_target",
		"idx_users_status",
		"idx_subscriptions_user_id",
		"idx_subscriptions_status",
		"idx_chains_enabled",
		"idx_chain_hops_chain_node",
		"idx_chain_hops_chain_gateway",
		"idx_chain_hops_node_id",
		"idx_chain_hops_gateway_id",
		"idx_subscription_chains_chain_id",
		"idx_node_join_tokens_expires_at",
		"idx_subscription_mirrors_node",
		"idx_subscription_mirrors_status",
		"idx_subscription_mirrors_dns_provider",
		"idx_node_tls_certs_node_id",
		"idx_node_tls_certs_status_not_after",
		"idx_chains_gateway_id",
		"idx_alert_events_node_id",
		"idx_alert_mutes_node_id",
		"idx_node_join_tokens_dns_provider_id",
		"idx_node_join_tokens_used_node_id",
		"idx_node_tls_certs_dns_provider_id",
		"uq_alert_events_firing_rule_node",
		"idx_alert_events_resolved_retention",
		"idx_node_certificates_node_revoked",
		"idx_webauthn_challenges_session_id",
		"idx_event_webhooks_name_ci",
		"idx_event_webhooks_enabled",
		"idx_event_webhook_deliveries_due",
		"idx_event_webhook_deliveries_webhook_created",
		"idx_event_webhook_deliveries_created",
	} {
		var idxCount int
		require.NoError(t, s1.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`, idxName).Scan(&idxCount))
		require.Equal(t, 1, idxCount, "index %s missing", idxName)
	}
	var droppedIdxCount int
	require.NoError(t, s1.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'idx_metric_samples_sampled_at'`).Scan(&droppedIdxCount))
	assert.Zero(t, droppedIdxCount, "idx_metric_samples_sampled_at should be dropped by migration 0019")

	// Insert a record, close, reopen, verify idempotency and persistence.
	admin := &Admin{Username: "operator", PasswordHash: "argon2id$test-hash-value"}
	require.NoError(t, s1.CreateAdmin(ctx, admin))
	require.Equal(t, int64(-1), admin.TOTPLastStep)
	require.NoError(t, s1.Close())

	s2, err := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 4, AutoMigrate: true})
	require.NoError(t, err)
	gotVer, err := s2.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 25, gotVer)
	gotAdmin, err := s2.GetAdminByUsername(ctx, "operator")
	require.NoError(t, err)
	require.Equal(t, admin.ID, gotAdmin.ID)
	require.Equal(t, int64(-1), gotAdmin.TOTPLastStep)

	// Simulate a future migration version and ensure Open fails closed (both AutoMigrate modes).
	_, err = s2.pool.Exec(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(999, $1)`, nowUTC())
	require.NoError(t, err)
	require.NoError(t, s2.Close())

	_, err = Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: true})
	require.Error(t, err)
	_, err = Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: false})
	require.Error(t, err)
}

func (s *StoreSuite) TestConcurrentDeleteAdminIfNotLastAndServerBindingUniqueness() {
	// 1. Two concurrent DeleteAdminIfNotLast calls on a 2-admin cluster must never leave 0 admins.
	a1 := &Admin{Username: "race-admin-1", PasswordHash: "argon2id$h1"}
	a2 := &Admin{Username: "race-admin-2", PasswordHash: "argon2id$h2"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a1))
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a2))

	var (
		wg         sync.WaitGroup
		deletedCnt atomic.Int32
		lastErrCnt atomic.Int32
	)
	for _, id := range []int64{a1.ID, a2.ID} {
		wg.Add(1)
		go func(targetID int64) {
			defer wg.Done()
			err := s.store.DeleteAdminIfNotLast(s.ctx, targetID)
			switch {
			case err == nil:
				deletedCnt.Add(1)
			case strings.Contains(err.Error(), ErrLastAdmin.Error()):
				lastErrCnt.Add(1)
			default:
				s.T().Errorf("unexpected error deleting admin %d: %v", targetID, err)
			}
		}(id)
	}
	wg.Wait()
	s.Equal(int32(1), deletedCnt.Load())
	s.Equal(int32(1), lastErrCnt.Load())

	remaining, err := s.store.ListAdmins(s.ctx)
	s.Require().NoError(err)
	s.Len(remaining, 1)
}

func (s *StoreSuite) TestAdminsAndSessionsCRUD() {
	admin := &Admin{
		Username:      "admin",
		PasswordHash:  "argon2id$v19$placeholder",
		TOTPSecretEnc: "v1:opaque-encrypted-totp-payload",
		TOTPEnabled:   false,
	}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, admin))
	s.Require().ErrorIs(s.store.CreateAdmin(s.ctx, &Admin{Username: "admin", PasswordHash: "other"}), ErrConflict)

	got, err := s.store.GetAdminByID(s.ctx, admin.ID)
	s.Require().NoError(err)
	s.Equal("v1:opaque-encrypted-totp-payload", got.TOTPSecretEnc)

	s.Require().NoError(s.store.UpdateAdminPassword(s.ctx, admin.ID, "argon2id$v19$updated"))
	s.Require().NoError(s.store.UpdateAdminTOTP(s.ctx, admin.ID, "v1:rotated-totp", true, `["h1","h2"]`))
	admins, err := s.store.ListAdmins(s.ctx)
	s.Require().NoError(err)
	s.Require().Len(admins, 1)
	s.True(admins[0].TOTPEnabled)
	s.Equal("argon2id$v19$updated", admins[0].PasswordHash)

	// Sessions CRUD + FK enforcement + expired cleanup.
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	expiredSess := &Session{
		AdminID:    admin.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		ExpiresAt:  baseTime.Add(-time.Minute),
		LastSeenAt: baseTime.Add(-time.Hour),
		CreatedAt:  baseTime.Add(-time.Hour),
	}
	activeSess := &Session{
		AdminID:    admin.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		ExpiresAt:  baseTime.Add(time.Hour),
		LastSeenAt: baseTime,
		CreatedAt:  baseTime,
	}
	s.Require().NoError(s.store.CreateSession(s.ctx, expiredSess))
	s.Require().NoError(s.store.CreateSession(s.ctx, activeSess))

	// FK check: non-existent admin must fail.
	s.Require().ErrorIs(s.store.CreateSession(s.ctx, &Session{
		AdminID:   9999,
		TokenHash: testHex(s.T(), 32),
		CSRFToken: testHex(s.T(), 16),
		ExpiresAt: baseTime.Add(time.Hour),
	}), ErrInvalidInput)

	gotSess, err := s.store.GetSessionByTokenHash(s.ctx, activeSess.TokenHash)
	s.Require().NoError(err)
	s.Equal(activeSess.ID, gotSess.ID)
	s.Nil(gotSess.StepUpExpiresAt, "fresh session must have nil step_up_expires_at")

	stepUpUntil := baseTime.Add(10 * time.Minute)
	s.Require().ErrorIs(s.store.SetSessionStepUpExpiresAt(s.ctx, activeSess.ID, admin.ID+999, stepUpUntil), ErrNotFound)
	s.Require().ErrorIs(s.store.SetSessionStepUpExpiresAt(s.ctx, 0, admin.ID, stepUpUntil), ErrInvalidInput)
	s.Require().NoError(s.store.SetSessionStepUpExpiresAt(s.ctx, activeSess.ID, admin.ID, stepUpUntil))

	newSeen := baseTime.Add(5 * time.Minute)
	s.Require().NoError(s.store.TouchSession(s.ctx, activeSess.ID, newSeen))
	gotSess, err = s.store.GetSessionByTokenHash(s.ctx, activeSess.TokenHash)
	s.Require().NoError(err)
	s.True(gotSess.LastSeenAt.Equal(newSeen))
	s.Require().NotNil(gotSess.StepUpExpiresAt)
	s.True(gotSess.StepUpExpiresAt.Equal(stepUpUntil))

	deleted, err := s.store.DeleteExpiredSessions(s.ctx, baseTime)
	s.Require().NoError(err)
	s.Equal(int64(1), deleted)

	remaining, err := s.store.ListSessionsByAdminID(s.ctx, admin.ID)
	s.Require().NoError(err)
	s.Require().Len(remaining, 1)
	s.Equal(activeSess.ID, remaining[0].ID)

	// Deleting admin cascades to sessions.
	s.Require().NoError(s.store.DeleteAdmin(s.ctx, admin.ID))
	_, err = s.store.GetSessionByTokenHash(s.ctx, activeSess.TokenHash)
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestNodesUsersAndSubscriptionsCRUD() {
	node1 := &Node{
		Name:                 "node-1",
		AgentAddr:            "10.250.0.1:9223",
		PublicIPv4:           "198.51.100.10",
		PublicIPv6:           "2001:db8::10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: "v1:opaque-privkey-1",
		RealityPublicKey:     "pub-1-placeholder",
		RealityShortID:       "01020304",
		HostLabelBase:        "EU",
		Enabled:              true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node1))

	node2 := &Node{
		Name:                 "node-2",
		AgentAddr:            "10.250.0.2:9223",
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: "v1:opaque-privkey-2",
		RealityPublicKey:     "pub-2-placeholder",
		RealityShortID:       "aabbccdd",
		Enabled:              false,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node2))

	enabledNodes, err := s.store.ListNodes(s.ctx, NodeFilter{EnabledOnly: true})
	s.Require().NoError(err)
	s.Require().Len(enabledNodes, 1)
	s.Equal("node-1", enabledNodes[0].Name)

	seenAt := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateNodeStatus(s.ctx, node1.ID, seenAt, "25.1.0", "abc123", ""))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, node2.ID, "192.0.2.20", "2001:db8::20"))
	gotNode2, err := s.store.GetNodeByName(s.ctx, "node-2")
	s.Require().NoError(err)
	s.Equal("192.0.2.20", gotNode2.PublicIPv4)
	s.Equal("2001:db8::20", gotNode2.PublicIPv6)

	// Users & Subscriptions CRUD + lookups + traffic add/reset + token rotation.
	exp := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	u := &User{
		Username:    "bob",
		DisplayName: "Bob Builder",
		TelegramID:  "@bob",
		Status:      "active",
		Note:        "VIP account",
	}
	sub := &Subscription{
		Name:                 "phone",
		XrayEmail:            "bob/phone",
		VLESSUUID:            testUUID(s.T()),
		SubToken:             testHex(s.T(), 16),
		Status:               "active",
		TrafficLimitBytes:    1024 * 1024,
		TrafficResetStrategy: "month",
		ExpireAt:             &exp,
		Note:                 "primary device",
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, u, sub))
	_, err = s.store.GetSubscriptionBySubToken(s.ctx, sub.SubToken)
	s.Require().NoError(err)
	_, err = s.store.GetSubscriptionByXrayEmail(s.ctx, sub.XrayEmail)
	s.Require().NoError(err)
	s.Require().NoError(s.store.AddSubscriptionTraffic(s.ctx, sub.ID, 500))
	s.Require().NoError(s.store.AddSubscriptionTrafficByXrayEmail(s.ctx, "bob/phone", 700))
	s.Require().ErrorIs(s.store.AddSubscriptionTraffic(s.ctx, sub.ID, -1), ErrInvalidInput)

	gotSub, err := s.store.GetSubscriptionByID(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Equal(int64(1200), gotSub.TrafficUsedBytes)
	s.Equal("bob", gotSub.Username)
	s.Equal("Bob Builder", gotSub.UserDisplayName)
	s.Equal("active", gotSub.UserStatus)

	resetAt := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.ResetSubscriptionTraffic(s.ctx, sub.ID, resetAt))
	newTok := testHex(s.T(), 16)
	s.Require().NoError(s.store.RotateSubscriptionToken(s.ctx, sub.ID, newTok))
	gotSub, err = s.store.GetSubscriptionBySubToken(s.ctx, newTok)
	s.Require().NoError(err)
	s.Equal(int64(0), gotSub.TrafficUsedBytes)
	s.Require().NotNil(gotSub.LastResetAt)
	s.True(gotSub.LastResetAt.Equal(resetAt))

	listedSubs, err := s.store.ListSubscriptions(s.ctx, SubscriptionFilter{UserID: &u.ID, Status: "active"})
	s.Require().NoError(err)
	s.Len(listedSubs, 1)

	listedUsers, err := s.store.ListUsers(s.ctx, UserFilter{Status: "active"})
	s.Require().NoError(err)
	s.Len(listedUsers, 1)
	s.Equal(1, listedUsers[0].SubscriptionsCount)
	s.Equal(1, listedUsers[0].ActiveSubscriptionsCount)
	s.Equal(int64(1024*1024), listedUsers[0].TotalTrafficLimitBytes)
}

func (s *StoreSuite) TestMetricsAlertsIPChecksProvidersRotationsAndAuditCRUD() {
	node := &Node{
		Name:       "ops-1",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.20",
		PublicIPv6: "2001:db8::20",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// Metric samples: insert across 2 buckets (bucket=60s: 1020..1079 and 1080..1139), query raw + aggregated + prune.
	samples := []MetricSample{
		{NodeID: node.ID, TS: 1020, CPUPct: 20, MemUsedBytes: 100, MemTotalBytes: 1000, NetRxBps: 500, NetTxBps: 300, DiskUsedPct: 40, Load1: 0.5, XrayUp: true, ActiveUsers: 3},
		{NodeID: node.ID, TS: 1040, CPUPct: 40, MemUsedBytes: 300, MemTotalBytes: 1000, NetRxBps: 700, NetTxBps: 500, DiskUsedPct: 40, Load1: 1.5, XrayUp: true, ActiveUsers: 5},
		{NodeID: node.ID, TS: 1080, CPUPct: 80, MemUsedBytes: 500, MemTotalBytes: 1000, NetRxBps: 900, NetTxBps: 700, DiskUsedPct: 42, Load1: 2.0, XrayUp: false, ActiveUsers: 1},
	}
	for i := range samples {
		s.Require().NoError(s.store.InsertMetricSample(s.ctx, &samples[i]))
	}
	raw, err := s.store.ListMetricSamples(s.ctx, node.ID, 1020, 1100)
	s.Require().NoError(err)
	s.Len(raw, 3)

	buckets, err := s.store.QueryAggregatedMetrics(s.ctx, node.ID, 1020, 1100, 60)
	s.Require().NoError(err)
	s.Require().Len(buckets, 2)
	s.Equal(int64(1020), buckets[0].BucketTS)
	s.Equal(2, buckets[0].SampleCount)
	s.InDelta(30.0, buckets[0].AvgCPUPct, 1e-9)
	s.InDelta(40.0, buckets[0].MaxCPUPct, 1e-9)
	s.Equal(5, buckets[0].MaxActiveUsers)
	s.Equal(int64(1080), buckets[1].BucketTS)
	s.Equal(1, buckets[1].SampleCount)
	s.Zero(buckets[1].XrayUpRatio)

	pruned, err := s.store.PruneMetricSamples(s.ctx, 1060)
	s.Require().NoError(err)
	s.Equal(int64(2), pruned)

	// Alert rules & events.
	rule := &AlertRule{
		Name:        "high-cpu",
		Metric:      "cpu_pct",
		Operator:    ">=",
		Threshold:   85.0,
		DurationSec: 120,
		Severity:    "critical",
		Enabled:     true,
	}
	s.Require().NoError(s.store.CreateAlertRule(s.ctx, rule))
	s.Require().ErrorIs(s.store.CreateAlertRule(s.ctx, &AlertRule{Name: "bad-op", Metric: "cpu_pct", Operator: "!="}), ErrInvalidInput)

	muteUntil := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.SetAlertRuleMute(s.ctx, rule.ID, &muteUntil))
	gotRule, err := s.store.GetAlertRuleByName(s.ctx, "high-cpu")
	s.Require().NoError(err)
	s.Require().NotNil(gotRule.MutedUntil)
	s.True(gotRule.MutedUntil.Equal(muteUntil))

	ev := &AlertEvent{
		RuleID:  rule.ID,
		NodeID:  &node.ID,
		State:   "firing",
		Value:   92.5,
		Message: "CPU above threshold",
	}
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, ev))
	firing, err := s.store.GetFiringAlertEvent(s.ctx, rule.ID, &node.ID)
	s.Require().NoError(err)
	s.Equal(ev.ID, firing.ID)

	resAt := time.Now().UTC()
	s.Require().NoError(s.store.ResolveAlertEvent(s.ctx, ev.ID, resAt))
	_, err = s.store.GetFiringAlertEvent(s.ctx, rule.ID, &node.ID)
	s.Require().ErrorIs(err, ErrNotFound)

	resolved, err := s.store.ListAlertEvents(s.ctx, "resolved", 10)
	s.Require().NoError(err)
	s.Require().Len(resolved, 1)
	s.NotNil(resolved[0].ResolvedAt)

	// IP checks (list + latest per family + prune).
	t1 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	checks := []IPCheck{
		{NodeID: node.ID, IP: "198.51.100.20", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "timeout", CheckedAt: t1},
		{NodeID: node.ID, IP: "198.51.100.20", Family: "ipv4", Port: 443, OK: true, RTTMs: 18, Detail: "ok", CheckedAt: t2},
		{NodeID: node.ID, IP: "2001:db8::20", Family: "ipv6", Port: 443, OK: true, RTTMs: 22, Detail: "ok", CheckedAt: t1},
	}
	for i := range checks {
		s.Require().NoError(s.store.InsertIPCheck(s.ctx, &checks[i]))
	}
	latest, err := s.store.GetLatestIPChecks(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Require().Len(latest, 2)
	s.Equal("ipv4", latest[0].Family)
	s.True(latest[0].OK)
	s.Equal(int64(18), latest[0].RTTMs)

	prunedChecks, err := s.store.PruneIPChecks(s.ctx, t2)
	s.Require().NoError(err)
	s.Equal(int64(2), prunedChecks)

	// DNS Providers.
	prov := &Provider{
		Name:      "cf-dns",
		Kind:      "cloudflare",
		ConfigEnc: "v1:opaque-provider-config",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, prov))
	s.Equal("dns", prov.Category)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-cat", Kind: "cloudflare", Category: "vm"}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-cat-2", Kind: "cloudflare", Category: "invalid"}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-len", Kind: "x"}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-fmt", Kind: "Bad_Kind"}), ErrInvalidInput)
	prov.ConfigEnc = "v1:opaque-provider-config-v2"
	s.Require().NoError(s.store.UpdateProvider(s.ctx, prov))

	// Audit log.
	s.Require().NoError(s.store.AppendAuditLog(s.ctx, &AuditLog{
		Actor:      "admin",
		Action:     "node.dns.sync",
		TargetKind: "node",
		TargetID:   "exit-ops",
		MetaJSON:   `{"ipv4":"198.51.100.21"}`,
	}))
	audits, err := s.store.ListAuditLogs(s.ctx, AuditLogFilter{Actor: "admin", TargetKind: "node", Limit: 10})
	s.Require().NoError(err)
	s.Require().Len(audits, 1)
	s.Equal("node.dns.sync", audits[0].Action)
}

func (s *StoreSuite) TestStoreConcurrentAccessRaceSafe() {
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if err := s.store.AppendAuditLog(s.ctx, &AuditLog{
					Actor:      "worker",
					Action:     "ping",
					TargetKind: "test",
					TargetID:   fmt.Sprintf("%d-%d", idx, j),
				}); err != nil {
					errs <- err
					return
				}
				if _, err := s.store.ListAuditLogs(s.ctx, AuditLogFilter{Limit: 10}); err != nil {
					errs <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		s.Require().NoError(err)
	}
	all, err := s.store.ListAuditLogs(s.ctx, AuditLogFilter{Limit: 100})
	s.Require().NoError(err)
	s.Len(all, 40)
}

func (s *StoreSuite) TestGetLatestMetricSample() {
	node1 := &Node{Name: "node-m1", AgentAddr: "10.250.0.11:9223", PublicIPv4: "198.51.100.11", Enabled: true}
	node2 := &Node{Name: "node-m2", AgentAddr: "10.250.0.12:9223", PublicIPv4: "198.51.100.12", Enabled: true}
	s.Require().NoError(s.store.CreateNode(s.ctx, node1))
	s.Require().NoError(s.store.CreateNode(s.ctx, node2))

	// Empty table and non-existent node return ErrNotFound.
	_, err := s.store.GetLatestMetricSample(s.ctx, node1.ID)
	s.Require().ErrorIs(err, ErrNotFound)
	_, err = s.store.GetLatestMetricSample(s.ctx, 99999)
	s.Require().ErrorIs(err, ErrNotFound)

	// Insert out-of-order timestamps + tie-break on identical ts + newer sample on another node.
	s1 := &MetricSample{NodeID: node1.ID, TS: 2000, CPUPct: 25.5, MemUsedBytes: 1024, MemTotalBytes: 4096, NetRxBps: 100, NetTxBps: 200, DiskUsedPct: 30.0, Load1: 0.4, XrayUp: true, ActiveUsers: 2}
	s2 := &MetricSample{NodeID: node1.ID, TS: 1500, CPUPct: 10.0, MemUsedBytes: 512, MemTotalBytes: 4096, NetRxBps: 50, NetTxBps: 60, DiskUsedPct: 29.0, Load1: 0.2, XrayUp: false, ActiveUsers: 0}
	s3 := &MetricSample{NodeID: node1.ID, TS: 2000, CPUPct: 55.25, MemUsedBytes: 2048, MemTotalBytes: 4096, NetRxBps: 300, NetTxBps: 400, DiskUsedPct: 31.5, Load1: 1.2, XrayUp: true, ActiveUsers: 7}
	sOther := &MetricSample{NodeID: node2.ID, TS: 9000, CPUPct: 99.0, MemUsedBytes: 3900, MemTotalBytes: 4096, NetRxBps: 999, NetTxBps: 999, DiskUsedPct: 90.0, Load1: 4.5, XrayUp: false, ActiveUsers: 15}
	for _, sample := range []*MetricSample{s1, s2, s3, sOther} {
		s.Require().NoError(s.store.InsertMetricSample(s.ctx, sample))
	}

	// Tie-break on TS=2000 must select s3 (higher ID) and ignore node2's TS=9000.
	latest1, err := s.store.GetLatestMetricSample(s.ctx, node1.ID)
	s.Require().NoError(err)
	s.Equal(s3.ID, latest1.ID)
	s.Equal(node1.ID, latest1.NodeID)
	s.Equal(int64(2000), latest1.TS)
	s.InDelta(55.25, latest1.CPUPct, 1e-9)
	s.Equal(int64(2048), latest1.MemUsedBytes)
	s.Equal(int64(4096), latest1.MemTotalBytes)
	s.Equal(int64(300), latest1.NetRxBps)
	s.Equal(int64(400), latest1.NetTxBps)
	s.InDelta(31.5, latest1.DiskUsedPct, 1e-9)
	s.InDelta(1.2, latest1.Load1, 1e-9)
	s.True(latest1.XrayUp)
	s.Equal(7, latest1.ActiveUsers)

	latest2, err := s.store.GetLatestMetricSample(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal(sOther.ID, latest2.ID)
	s.Equal(int64(9000), latest2.TS)
	s.False(latest2.XrayUp)
}

func (s *StoreSuite) TestAdvanceAdminTOTPLastStep() {
	adm := &Admin{
		Username:           "totp-admin",
		PasswordHash:       "argon2id$test",
		TOTPSecretEnc:      "v1:sec",
		TOTPEnabled:        true,
		RecoveryHashesJSON: "[]",
	}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, adm))
	s.Require().Equal(int64(-1), adm.TOTPLastStep)

	// Input validation & unknown admin checks.
	_, err := s.store.AdvanceAdminTOTPLastStep(s.ctx, 0, 10)
	s.Require().ErrorIs(err, ErrInvalidInput)
	_, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, -1)
	s.Require().ErrorIs(err, ErrInvalidInput)
	ok, err := s.store.AdvanceAdminTOTPLastStep(s.ctx, 99999, 10)
	s.Require().NoError(err)
	s.Require().False(ok)

	// Step 0 advances from -1; replay of 0 fails; step 500 advances; replay of 500 or 499 fails.
	ok, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 0)
	s.Require().NoError(err)
	s.Require().True(ok)
	ok, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 0)
	s.Require().NoError(err)
	s.Require().False(ok)
	ok, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 500)
	s.Require().NoError(err)
	s.Require().True(ok)
	ok, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 500)
	s.Require().NoError(err)
	s.Require().False(ok)
	ok, err = s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 499)
	s.Require().NoError(err)
	s.Require().False(ok)

	// Concurrent race on the same step: strictly ONE caller may succeed.
	const workers = 10
	var wins atomic.Int32
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			advanced, advErr := s.store.AdvanceAdminTOTPLastStep(s.ctx, adm.ID, 600)
			if advErr != nil {
				errCh <- advErr
				return
			}
			if advanced {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)
	for advErr := range errCh {
		s.Require().NoError(advErr)
	}
	s.Require().Equal(int32(1), wins.Load())

	// UpdateAdminTOTP with enabled=true preserves totp_last_step; enabled=false resets it to -1.
	s.Require().NoError(s.store.UpdateAdminTOTP(s.ctx, adm.ID, "v1:sec", true, "v1:hashes"))
	afterKeep, err := s.store.GetAdminByID(s.ctx, adm.ID)
	s.Require().NoError(err)
	s.Require().Equal(int64(600), afterKeep.TOTPLastStep)

	s.Require().NoError(s.store.UpdateAdminTOTP(s.ctx, adm.ID, "", false, "[]"))
	afterReset, err := s.store.GetAdminByID(s.ctx, adm.ID)
	s.Require().NoError(err)
	s.Require().Equal(int64(-1), afterReset.TOTPLastStep)
}

func (s *StoreSuite) TestNodeTargetedStatusAndErrorUpdates() {
	node := &Node{
		Name:            "node-target",
		AgentAddr:       "10.250.0.50:9223",
		PublicIPv4:      "198.51.100.50",
		PublicIPv6:      "2001:db8::50",
		RealitySNI:      "target.example.com",
		Enabled:         true,
		LastXrayVersion: "25.0.0",
		LastConfigHash:  "hash-v1",
		LastError:       "initial-error",
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// UpdateNodeRuntimeStatus must update runtime metadata WITHOUT touching last_error or admin config.
	seenAt := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, node.ID, seenAt, "25.2.0", "hash-v2"))
	got, err := s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Require().NotNil(got.LastSeenAt)
	s.True(got.LastSeenAt.Equal(seenAt))
	s.Equal("25.2.0", got.LastXrayVersion)
	s.Equal("hash-v2", got.LastConfigHash)
	s.Equal("initial-error", got.LastError)
	s.Equal("198.51.100.50", got.PublicIPv4)
	s.Equal("target.example.com", got.RealitySNI)
	s.True(got.Enabled)

	// UpdateNodeLastError must update ONLY last_error without touching runtime or admin columns.
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, "dial tcp 10.250.0.50:9223: timeout"))
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("dial tcp 10.250.0.50:9223: timeout", got.LastError)
	s.Require().NotNil(got.LastSeenAt)
	s.True(got.LastSeenAt.Equal(seenAt))
	s.Equal("25.2.0", got.LastXrayVersion)
	s.Equal("hash-v2", got.LastConfigHash)
	s.True(got.Enabled)

	// Clearing last_error works cleanly.
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, ""))
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Empty(got.LastError)
	s.Equal("hash-v2", got.LastConfigHash)

	// ClearNodeLastErrorIfMatches clears only when expectedLastError matches exactly.
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, "transport timeout"))
	cleared, err := s.store.ClearNodeLastErrorIfMatches(s.ctx, node.ID, "")
	s.Require().NoError(err)
	s.False(cleared)
	cleared, err = s.store.ClearNodeLastErrorIfMatches(s.ctx, node.ID, "different error")
	s.Require().NoError(err)
	s.False(cleared)
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("transport timeout", got.LastError)

	cleared, err = s.store.ClearNodeLastErrorIfMatches(s.ctx, node.ID, "transport timeout")
	s.Require().NoError(err)
	s.True(cleared)
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Empty(got.LastError)
	s.Equal("hash-v2", got.LastConfigHash)

	cleared, err = s.store.ClearNodeLastErrorIfMatches(s.ctx, 99999, "transport timeout")
	s.Require().NoError(err)
	s.False(cleared)

	// SetNodeLastErrorIfEmptyOrMatches writes when empty or replaceable, and preserves non-matching sync errors.
	updated, err := s.store.SetNodeLastErrorIfEmptyOrMatches(s.ctx, node.ID, "health blip 1", "", []string{"proto: agent request GET /agent/v1/health "})
	s.Require().NoError(err)
	s.True(updated)
	updated, err = s.store.SetNodeLastErrorIfEmptyOrMatches(s.ctx, node.ID, "health blip 2", "health blip 1", nil)
	s.Require().NoError(err)
	s.True(updated)
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, "agent rejected xray config"))
	updated, err = s.store.SetNodeLastErrorIfEmptyOrMatches(s.ctx, node.ID, "health blip 3", "health blip 2", []string{"proto: agent request GET /agent/v1/health "})
	s.Require().NoError(err)
	s.False(updated)
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("agent rejected xray config", got.LastError)
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, ""))

	// UpdateNodeAppliedStatus and UpdateNodeStructuralHash persist last_structural_hash.
	s.Require().NoError(s.store.UpdateNodeAppliedStatus(s.ctx, node.ID, seenAt.Add(time.Minute), "25.3.0", "hash-v3", "struct-v3", ""))
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("hash-v3", got.LastConfigHash)
	s.Equal("struct-v3", got.LastStructuralHash)
	s.Equal("25.3.0", got.LastCoreVersion)

	s.Require().NoError(s.store.UpdateNodeStructuralHash(s.ctx, node.ID, "struct-v4"))
	got, err = s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("struct-v4", got.LastStructuralHash)
	s.Equal("hash-v3", got.LastConfigHash)

	// Non-existent node ID fails closed with ErrNotFound.
	s.Require().ErrorIs(s.store.UpdateNodeLastError(s.ctx, 99999, "err"), ErrNotFound)
	s.Require().ErrorIs(s.store.UpdateNodeRuntimeStatus(s.ctx, 99999, seenAt, "25.2.0", "h"), ErrNotFound)
	s.Require().ErrorIs(s.store.UpdateNodeAppliedStatus(s.ctx, 99999, seenAt, "25.2.0", "h", "s", ""), ErrNotFound)
	s.Require().ErrorIs(s.store.UpdateNodeStructuralHash(s.ctx, 99999, "s"), ErrNotFound)
}

func (s *StoreSuite) TestListAllIPChecksAndLatestIndexPlan() {
	n1 := &Node{Name: "node-ip1", AgentAddr: "10.250.0.61:9223", PublicIPv4: "198.51.100.61", Enabled: true}
	n2 := &Node{Name: "node-ip2", AgentAddr: "10.250.0.62:9223", PublicIPv4: "198.51.100.62", Enabled: true}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))

	base := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	seed := []IPCheck{
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "old", CheckedAt: base},
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: true, RTTMs: 11, Detail: "tie-first", CheckedAt: base.Add(time.Minute)},
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: true, RTTMs: 12, Detail: "tie-winner", CheckedAt: base.Add(time.Minute)},
		{NodeID: n1.ID, IP: "2001:db8::61", Family: "ipv6", Port: 443, OK: true, RTTMs: 25, Detail: "v6-ok", CheckedAt: base.Add(30 * time.Second)},
		{NodeID: n2.ID, IP: "198.51.100.62", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "n2-fail", CheckedAt: base.Add(2 * time.Minute)},
	}
	for i := range seed {
		s.Require().NoError(s.store.InsertIPCheck(s.ctx, &seed[i]))
	}

	// Verify GetLatestIPChecks tie-breaks by (checked_at DESC, id DESC) and orders by (family ASC, ip ASC).
	latest, err := s.store.GetLatestIPChecks(s.ctx, n1.ID)
	s.Require().NoError(err)
	s.Require().Len(latest, 2)
	s.Equal("ipv4", latest[0].Family)
	s.Equal("tie-winner", latest[0].Detail)
	s.Equal(int64(12), latest[0].RTTMs)
	s.Equal("ipv6", latest[1].Family)
	s.Equal("2001:db8::61", latest[1].IP)

	// Verify PostgreSQL query planner can use idx_ip_checks_node_ip_family_time for GetLatestIPChecks.
	tx, err := s.store.pool.Begin(s.ctx)
	s.Require().NoError(err)
	defer func() { _ = tx.Rollback(s.ctx) }()
	_, err = tx.Exec(s.ctx, `SET LOCAL enable_seqscan = off`)
	s.Require().NoError(err)
	rows, err := tx.Query(s.ctx, `
		EXPLAIN
		SELECT id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
		FROM (
			SELECT DISTINCT ON (ip, family)
				id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at
			FROM ip_checks
			WHERE node_id = $1
			ORDER BY ip ASC, family ASC, checked_at DESC, id DESC
		) AS latest
		ORDER BY family ASC, ip ASC`, n1.ID)
	s.Require().NoError(err)
	var planLines []string
	for rows.Next() {
		var line string
		s.Require().NoError(rows.Scan(&line))
		planLines = append(planLines, line)
	}
	s.Require().NoError(rows.Err())
	rows.Close()
	joinedPlan := strings.Join(planLines, "\n")
	s.Contains(joinedPlan, "idx_ip_checks_node_ip_family_time")

	// Verify ListAllIPChecks returns rows across ALL nodes sorted by (checked_at DESC, id DESC).
	allTop3, err := s.store.ListAllIPChecks(s.ctx, 3)
	s.Require().NoError(err)
	s.Require().Len(allTop3, 3)
	s.Equal(n2.ID, allTop3[0].NodeID)
	s.Equal("n2-fail", allTop3[0].Detail)
	s.Equal("tie-winner", allTop3[1].Detail)
	s.Equal("tie-first", allTop3[2].Detail)

	allDefault, err := s.store.ListAllIPChecks(s.ctx, 0)
	s.Require().NoError(err)
	s.Len(allDefault, 5)
}

func TestConcurrentReadsAndWritesUnderPostgresPool(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	s := openTestStore(t)
	closed := false
	defer func() {
		if !closed {
			_ = s.Close()
		}
	}()

	// Seed records and confirm immediate read-after-write visibility across pooled connections.
	node := &Node{Name: "node-pool", AgentAddr: "10.250.0.70:9223", PublicIPv4: "198.51.100.70", Enabled: true}
	require.NoError(t, s.CreateNode(ctx, node))
	user := &User{Username: "subreader", Status: "active"}
	sub := &Subscription{Name: "default", XrayEmail: "subreader/default", VLESSUUID: testUUID(t), SubToken: testHex(t, 16), Status: "active"}
	require.NoError(t, s.CreateUserWithSubscription(ctx, user, sub))
	require.NoError(t, s.InsertMetricSample(ctx, &MetricSample{NodeID: node.ID, TS: 3000, CPUPct: 15, XrayUp: true}))
	require.NoError(t, s.InsertIPCheck(ctx, &IPCheck{NodeID: node.ID, IP: "198.51.100.70", Family: "ipv4", Port: 443, OK: true, RTTMs: 10}))

	var wg sync.WaitGroup
	errCh := make(chan error, 64)

	for w := range 2 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 20 {
				if err := s.AddSubscriptionTraffic(ctx, sub.ID, 100); err != nil {
					errCh <- err
					return
				}
				if err := s.InsertMetricSample(ctx, &MetricSample{NodeID: node.ID, TS: int64(3001 + id*100 + i), CPUPct: 20, XrayUp: true}); err != nil {
					errCh <- err
					return
				}
				if err := s.InsertIPCheck(ctx, &IPCheck{NodeID: node.ID, IP: "198.51.100.70", Family: "ipv4", Port: 443, OK: true, RTTMs: int64(10 + i)}); err != nil {
					errCh <- err
					return
				}
			}
		}(w)
	}

	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				gotSub, err := s.GetSubscriptionBySubToken(ctx, sub.SubToken)
				if err != nil {
					errCh <- fmt.Errorf("GetSubscriptionBySubToken: %w", err)
					return
				}
				if gotSub.Username != "subreader" {
					errCh <- fmt.Errorf("GetSubscriptionBySubToken username = %q, want subreader", gotSub.Username)
					return
				}
				if nodes, err := s.ListNodes(ctx, NodeFilter{EnabledOnly: true}); err != nil {
					errCh <- fmt.Errorf("ListNodes: %w", err)
					return
				} else if len(nodes) != 1 {
					errCh <- fmt.Errorf("ListNodes len=%d, want 1", len(nodes))
					return
				}
				if _, err := s.GetLatestMetricSample(ctx, node.ID); err != nil {
					errCh <- fmt.Errorf("GetLatestMetricSample: %w", err)
					return
				}
				if checks, err := s.GetLatestIPChecks(ctx, node.ID); err != nil {
					errCh <- fmt.Errorf("GetLatestIPChecks: %w", err)
					return
				} else if len(checks) != 1 {
					errCh <- fmt.Errorf("GetLatestIPChecks len=%d, want 1", len(checks))
					return
				}
				if all, err := s.ListAllIPChecks(ctx, 10); err != nil {
					errCh <- fmt.Errorf("ListAllIPChecks: %w", err)
					return
				} else if len(all) == 0 {
					errCh <- fmt.Errorf("ListAllIPChecks len=0, want >0")
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	closed = true
	require.NoError(t, s.Close())
	require.Error(t, s.Ping(ctx))
}

func (s *StoreSuite) TestSessionsUserAgentListActiveAndScopedDeletion() {
	adminA := &Admin{Username: "admin-a", PasswordHash: "argon2id$test-a"}
	adminB := &Admin{Username: "admin-b", PasswordHash: "argon2id$test-b"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, adminA))
	s.Require().NoError(s.store.CreateAdmin(s.ctx, adminB))

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	sessExpiredPast := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "ExpiredPast/1.0",
		ExpiresAt:  now.Add(-time.Second),
		LastSeenAt: now.Add(-time.Hour),
		CreatedAt:  now.Add(-2 * time.Hour),
	}
	sessExpiredExact := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "ExpiredExact/1.0",
		ExpiresAt:  now,
		LastSeenAt: now.Add(-time.Minute),
		CreatedAt:  now.Add(-time.Hour),
	}
	sessA1 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Mozilla/5.0 Alpha",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now.Add(-5 * time.Minute),
		CreatedAt:  now.Add(-30 * time.Minute),
	}
	sessA2 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Mozilla/5.0 Beta",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now.Add(-20 * time.Minute),
	}
	sessA3Tie := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Mozilla/5.0 Gamma",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now, // tie with sessA2 -> higher ID must sort first
		CreatedAt:  now.Add(-10 * time.Minute),
	}
	sessB := &Session{
		AdminID:    adminB.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "AdminB/2.0",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now.Add(time.Minute),
		CreatedAt:  now,
	}

	for _, sess := range []*Session{sessExpiredPast, sessExpiredExact, sessA1, sessA2, sessA3Tie, sessB} {
		s.Require().NoError(s.store.CreateSession(s.ctx, sess))
	}

	// GetSessionByTokenHash persists and scans user_agent.
	gotA2, err := s.store.GetSessionByTokenHash(s.ctx, sessA2.TokenHash)
	s.Require().NoError(err)
	s.Equal("Mozilla/5.0 Beta", gotA2.UserAgent)

	// ListActiveSessionsByAdminID excludes expired (<= now) and other admins, ordered by last_seen_at DESC, id DESC.
	activeA, err := s.store.ListActiveSessionsByAdminID(s.ctx, adminA.ID, now)
	s.Require().NoError(err)
	s.Require().Len(activeA, 3)
	s.Equal(sessA3Tie.ID, activeA[0].ID)
	s.Equal("Mozilla/5.0 Gamma", activeA[0].UserAgent)
	s.Equal(sessA2.ID, activeA[1].ID)
	s.Equal("Mozilla/5.0 Beta", activeA[1].UserAgent)
	s.Equal(sessA1.ID, activeA[2].ID)
	s.Equal("Mozilla/5.0 Alpha", activeA[2].UserAgent)

	// DeleteSessionByIDForAdmin enforces ownership (cross-admin returns ErrNotFound).
	s.Require().ErrorIs(s.store.DeleteSessionByIDForAdmin(s.ctx, sessB.ID, adminA.ID), ErrNotFound)
	_, err = s.store.GetSessionByTokenHash(s.ctx, sessB.TokenHash)
	s.Require().NoError(err)
	s.Require().ErrorIs(s.store.DeleteSessionByIDForAdmin(s.ctx, 999999, adminA.ID), ErrNotFound)
	s.Require().NoError(s.store.DeleteSessionByIDForAdmin(s.ctx, sessA1.ID, adminA.ID))
	_, err = s.store.GetSessionByTokenHash(s.ctx, sessA1.TokenHash)
	s.Require().ErrorIs(err, ErrNotFound)

	// DeleteOtherSessionsByAdminID validates inputs, deletes all other sessions for adminA, and preserves adminB.
	_, err = s.store.DeleteOtherSessionsByAdminID(s.ctx, 0, sessA3Tie.ID)
	s.Require().ErrorIs(err, ErrInvalidInput)
	_, err = s.store.DeleteOtherSessionsByAdminID(s.ctx, adminA.ID, 0)
	s.Require().ErrorIs(err, ErrInvalidInput)
	deleted, err := s.store.DeleteOtherSessionsByAdminID(s.ctx, adminA.ID, sessA3Tie.ID)
	s.Require().NoError(err)
	s.Equal(int64(3), deleted) // sessExpiredPast, sessExpiredExact, sessA2

	remainingA, err := s.store.ListSessionsByAdminID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Require().Len(remainingA, 1)
	s.Equal(sessA3Tie.ID, remainingA[0].ID)
	s.Equal("Mozilla/5.0 Gamma", remainingA[0].UserAgent)

	_, err = s.store.GetSessionByTokenHash(s.ctx, sessB.TokenHash)
	s.Require().NoError(err)
}

func (s *StoreSuite) TestNodeClientTransportCRUD() {
	// Empty client_transport defaults to "xhttp".
	node1 := &Node{
		Name:       "node-primary",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.10",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node1))
	s.Equal("xhttp", node1.ClientTransport)

	// Explicit "vision" transport persists across GetNodeByID, GetNodeByName, ListNodes.
	node2 := &Node{
		Name:            "node-vision",
		AgentAddr:       "10.250.0.11:9223",
		PublicIPv4:      "198.51.100.11",
		ClientTransport: "vision",
		Enabled:         true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node2))
	gotNode2, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("vision", gotNode2.ClientTransport)

	// Invalid client_transport rejected fail-closed.
	for _, badTransport := range []string{"tcp", "grpc", "Vision", " xhttp "} {
		err := s.store.CreateNode(s.ctx, &Node{
			Name:            "bad-ct-" + badTransport,
			AgentAddr:       "10.250.0.99:9223",
			ClientTransport: badTransport,
		})
		s.Require().ErrorIs(err, ErrInvalidInput)
	}

	byName, err := s.store.GetNodeByName(s.ctx, "node-vision")
	s.Require().NoError(err)
	s.Equal("vision", byName.ClientTransport)

	// UpdateNode validation: invalid transport rejected.
	badCTCopy := *byName
	badCTCopy.ClientTransport = "tcp"
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &badCTCopy), ErrInvalidInput)

	// UpdateNode defaults empty ClientTransport to "xhttp".
	resetCT := *byName
	resetCT.ClientTransport = ""
	s.Require().NoError(s.store.UpdateNode(s.ctx, &resetCT))
	afterReset, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("xhttp", afterReset.ClientTransport)

	// Targeted status/IP updates preserve client_transport.
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, node2.ID, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), "25.3.0", "h1"))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, node2.ID, "192.0.2.25", "2001:db8::25"))
	afterTargeted, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("xhttp", afterTargeted.ClientTransport)

	// DeleteNode removes node cleanly.
	s.Require().NoError(s.store.DeleteNode(s.ctx, node2.ID))
	_, err = s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestNodeTransitTransportCRUD() {
	// Empty transit_transport defaults to "xhttp".
	node1 := &Node{
		Name:       "node-tt-default",
		AgentAddr:  "10.250.0.20:9223",
		PublicIPv4: "198.51.100.20",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node1))
	s.Equal("xhttp", node1.TransitTransport)

	// Explicit "vision" transit_transport persists independently from client_transport.
	node2 := &Node{
		Name:             "node-tt-vision",
		AgentAddr:        "10.250.0.21:9223",
		PublicIPv4:       "198.51.100.21",
		ClientTransport:  "xhttp",
		TransitTransport: "vision",
		Enabled:          true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node2))
	gotNode2, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("xhttp", gotNode2.ClientTransport)
	s.Equal("vision", gotNode2.TransitTransport)

	byName, err := s.store.GetNodeByName(s.ctx, "node-tt-vision")
	s.Require().NoError(err)
	s.Equal("vision", byName.TransitTransport)

	listed, err := s.store.ListNodes(s.ctx, NodeFilter{})
	s.Require().NoError(err)
	foundVision := false
	for _, item := range listed {
		if item.ID == node2.ID {
			s.Equal("vision", item.TransitTransport)
			foundVision = true
		}
	}
	s.True(foundVision)

	// Invalid transit_transport rejected fail-closed on CreateNode and UpdateNode.
	for _, badTransport := range []string{"tcp", "grpc", "Vision", " xhttp "} {
		err := s.store.CreateNode(s.ctx, &Node{
			Name:             "bad-tt-" + badTransport,
			AgentAddr:        "10.250.0.98:9223",
			TransitTransport: badTransport,
		})
		s.Require().ErrorIs(err, ErrInvalidInput)
	}
	badTTCopy := *byName
	badTTCopy.TransitTransport = "tcp"
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &badTTCopy), ErrInvalidInput)

	// UpdateNode toggles transit_transport and defaults empty string to "xhttp".
	toggleTT := *byName
	toggleTT.ClientTransport = "vision"
	toggleTT.TransitTransport = ""
	s.Require().NoError(s.store.UpdateNode(s.ctx, &toggleTT))
	afterReset, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("vision", afterReset.ClientTransport)
	s.Equal("xhttp", afterReset.TransitTransport)

	setVision := *afterReset
	setVision.TransitTransport = "vision"
	s.Require().NoError(s.store.UpdateNode(s.ctx, &setVision))

	// Targeted status/IP updates preserve transit_transport.
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, node2.ID, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), "25.3.0", "h2"))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, node2.ID, "192.0.2.26", "2001:db8::26"))
	afterTargeted, err := s.store.GetNodeByID(s.ctx, node2.ID)
	s.Require().NoError(err)
	s.Equal("vision", afterTargeted.TransitTransport)
}

func (s *StoreSuite) TestNodeMulticoreCRUDAndValidation() {
	// 1. Fresh DB defaults: core_type='xray', core_config_json='{}', config_mode='managed'.
	defNode := &Node{
		Name:       "node-mc-default",
		AgentAddr:  "10.250.0.30:9223",
		PublicIPv4: "198.51.100.30",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, defNode))
	s.Equal("xray", defNode.CoreType)
	s.Equal("{}", defNode.CoreConfigJSON)
	s.Equal("managed", defNode.ConfigMode)
	s.Empty(defNode.ConfigTemplateEnc)
	s.Empty(defNode.LastCoreVersion)
	s.Empty(defNode.LastXrayVersion)

	gotDef, err := s.store.GetNodeByID(s.ctx, defNode.ID)
	s.Require().NoError(err)
	s.Equal("xray", gotDef.CoreType)
	s.Equal("{}", gotDef.CoreConfigJSON)
	s.Equal("managed", gotDef.ConfigMode)
	s.Empty(gotDef.ConfigTemplateEnc)

	// 2. Explicit multicore fields (haproxy + raw + encrypted template + version sync) round-trip across GetNodeByID, GetNodeByName, ListNodes.
	haNode := &Node{
		Name:              "node-mc-haproxy",
		AgentAddr:         "10.250.0.31:9223",
		PublicIPv4:        "198.51.100.31",
		CoreType:          "haproxy",
		CoreConfigJSON:    `  {"bind_ipv4":true,"sni_routing_mode":"always"}  `,
		ConfigMode:        "raw",
		ConfigTemplateEnc: "v1:opaque-haproxy-raw-cfg",
		LastCoreVersion:   "3.0.8",
		Enabled:           true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, haNode))
	s.Equal("haproxy", haNode.CoreType)
	s.JSONEq(`{"bind_ipv4":true,"sni_routing_mode":"always"}`, haNode.CoreConfigJSON)
	s.Equal("raw", haNode.ConfigMode)
	s.Equal("v1:opaque-haproxy-raw-cfg", haNode.ConfigTemplateEnc)
	s.Equal("3.0.8", haNode.LastCoreVersion)
	s.Equal("3.0.8", haNode.LastXrayVersion)

	gotHA, err := s.store.GetNodeByID(s.ctx, haNode.ID)
	s.Require().NoError(err)
	s.Equal("haproxy", gotHA.CoreType)
	s.JSONEq(`{"bind_ipv4":true,"sni_routing_mode":"always"}`, gotHA.CoreConfigJSON)
	s.Equal("raw", gotHA.ConfigMode)
	s.Equal("v1:opaque-haproxy-raw-cfg", gotHA.ConfigTemplateEnc)
	s.Equal("3.0.8", gotHA.LastCoreVersion)
	s.Equal("3.0.8", gotHA.LastXrayVersion)

	byNameHA, err := s.store.GetNodeByName(s.ctx, "node-mc-haproxy")
	s.Require().NoError(err)
	s.Equal("haproxy", byNameHA.CoreType)
	s.Equal("raw", byNameHA.ConfigMode)
	s.Equal("v1:opaque-haproxy-raw-cfg", byNameHA.ConfigTemplateEnc)
	s.Equal("3.0.8", byNameHA.LastCoreVersion)

	listed, err := s.store.ListNodes(s.ctx, NodeFilter{})
	s.Require().NoError(err)
	var foundHA bool
	for _, item := range listed {
		if item.ID == haNode.ID {
			foundHA = true
			s.Equal("haproxy", item.CoreType)
			s.Equal("raw", item.ConfigMode)
			s.Equal("v1:opaque-haproxy-raw-cfg", item.ConfigTemplateEnc)
			s.JSONEq(`{"bind_ipv4":true,"sni_routing_mode":"always"}`, item.CoreConfigJSON)
			s.Equal("3.0.8", item.LastCoreVersion)
			s.Equal("3.0.8", item.LastXrayVersion)
		}
	}
	s.True(foundHA)

	// 3. Backward compatibility: CreateNode with only LastXrayVersion syncs LastCoreVersion.
	legacyVerNode := &Node{
		Name:            "node-mc-legacy-ver",
		AgentAddr:       "10.250.0.32:9223",
		PublicIPv4:      "198.51.100.32",
		LastXrayVersion: "25.4.0",
		Enabled:         true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, legacyVerNode))
	s.Equal("25.4.0", legacyVerNode.LastCoreVersion)
	gotLegacyVer, err := s.store.GetNodeByID(s.ctx, legacyVerNode.ID)
	s.Require().NoError(err)
	s.Equal("25.4.0", gotLegacyVer.LastXrayVersion)
	s.Equal("25.4.0", gotLegacyVer.LastCoreVersion)

	// 4. UpdateNodeRuntimeStatus & UpdateNodeStatus update both last_xray_version and last_core_version while preserving multicore config fields.
	seenAt := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateNodeStatus(s.ctx, haNode.ID, seenAt, "3.0.9", "hash-a", "warn"))
	afterStatus, err := s.store.GetNodeByID(s.ctx, haNode.ID)
	s.Require().NoError(err)
	s.Equal("3.0.9", afterStatus.LastXrayVersion)
	s.Equal("3.0.9", afterStatus.LastCoreVersion)
	s.Equal("haproxy", afterStatus.CoreType)
	s.Equal("raw", afterStatus.ConfigMode)
	s.Equal("v1:opaque-haproxy-raw-cfg", afterStatus.ConfigTemplateEnc)

	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, haNode.ID, seenAt.Add(time.Minute), "3.1.0", "hash-b"))
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, haNode.ID, ""))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, haNode.ID, "192.0.2.31", "2001:db8::31"))
	afterRuntime, err := s.store.GetNodeByID(s.ctx, haNode.ID)
	s.Require().NoError(err)
	s.Equal("3.1.0", afterRuntime.LastXrayVersion)
	s.Equal("3.1.0", afterRuntime.LastCoreVersion)
	s.Equal("haproxy", afterRuntime.CoreType)
	s.Equal("raw", afterRuntime.ConfigMode)
	s.Equal("v1:opaque-haproxy-raw-cfg", afterRuntime.ConfigTemplateEnc)

	// 5. UpdateNode validation & default reset when empty.
	badCases := []struct {
		name string
		mut  func(*Node)
	}{
		{"core_type space", func(n *Node) { n.CoreType = " xray " }},
		{"core_type whitespace", func(n *Node) { n.CoreType = "   " }},
		{"core_type uppercase", func(n *Node) { n.CoreType = "HAProxy" }},
		{"core_type short", func(n *Node) { n.CoreType = "x" }},
		{"core_type digit start", func(n *Node) { n.CoreType = "1xray" }},
		{"core_type bad char", func(n *Node) { n.CoreType = "xray;drop" }},
		{"config_mode invalid", func(n *Node) { n.ConfigMode = "custom" }},
		{"config_mode case", func(n *Node) { n.ConfigMode = "Template" }},
		{"config_mode space", func(n *Node) { n.ConfigMode = " raw " }},
		{"core_config_json malformed", func(n *Node) { n.CoreConfigJSON = "{" }},
		{"core_config_json array", func(n *Node) { n.CoreConfigJSON = "[]" }},
		{"core_config_json null", func(n *Node) { n.CoreConfigJSON = "null" }},
		{"core_config_json scalar", func(n *Node) { n.CoreConfigJSON = `"str"` }},
	}
	for i, tc := range badCases {
		cand := &Node{
			Name:      fmt.Sprintf("bad-mc-%d", i),
			AgentAddr: "10.250.0.97:9223",
		}
		tc.mut(cand)
		s.Require().ErrorIs(s.store.CreateNode(s.ctx, cand), ErrInvalidInput, "CreateNode case: %s", tc.name)

		upd := *afterRuntime
		tc.mut(&upd)
		s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &upd), ErrInvalidInput, "UpdateNode case: %s", tc.name)
	}

	// Resetting CoreType, CoreConfigJSON, ConfigMode to empty applies defaults cleanly.
	resetCopy := *afterRuntime
	resetCopy.CoreType = ""
	resetCopy.CoreConfigJSON = "   "
	resetCopy.ConfigMode = ""
	resetCopy.ConfigTemplateEnc = ""
	s.Require().NoError(s.store.UpdateNode(s.ctx, &resetCopy))
	s.Equal("xray", resetCopy.CoreType)
	s.Equal("{}", resetCopy.CoreConfigJSON)
	s.Equal("managed", resetCopy.ConfigMode)

	afterReset, err := s.store.GetNodeByID(s.ctx, haNode.ID)
	s.Require().NoError(err)
	s.Equal("xray", afterReset.CoreType)
	s.Equal("{}", afterReset.CoreConfigJSON)
	s.Equal("managed", afterReset.ConfigMode)
	s.Empty(afterReset.ConfigTemplateEnc)

	// DB CHECK constraint also rejects invalid config_mode directly.
	_, err = s.store.pool.Exec(s.ctx, `UPDATE nodes SET config_mode = 'yaml' WHERE id = $1`, haNode.ID)
	s.Require().Error(err)
}

func (s *StoreSuite) TestNodeProviderBindingsCRUDAndValidation() {
	dnsProv1 := &Provider{
		Name:      "cf-dns-1",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:opaque-dns-1",
	}
	dnsProv2 := &Provider{
		Name:      "cf-dns-2",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:opaque-dns-2",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv1))
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv2))

	// 1. CreateNode without DNS provider binding defaults metadata to "{}" and ID to nil.
	unbound := &Node{
		Name:         "node-unbound",
		AgentAddr:    "10.250.0.20:9223",
		PublicIPv4:   "198.51.100.20",
		PublicDomain: "unbound.example.com",
		Enabled:      true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, unbound))
	s.Nil(unbound.DNSProviderID)
	s.Equal("{}", unbound.DNSProviderMetaJSON)

	gotUnbound, err := s.store.GetNodeByID(s.ctx, unbound.ID)
	s.Require().NoError(err)
	s.Nil(gotUnbound.DNSProviderID)
	s.Equal("{}", gotUnbound.DNSProviderMetaJSON)

	byNameUnbound, err := s.store.GetNodeByName(s.ctx, "node-unbound")
	s.Require().NoError(err)
	s.Nil(byNameUnbound.DNSProviderID)
	s.Equal("{}", byNameUnbound.DNSProviderMetaJSON)

	// 2. CreateNode with valid DNS binding + JSON object metadata.
	bound := &Node{
		Name:                "node-bound",
		AgentAddr:           "10.250.0.21:9223",
		PublicIPv4:          "198.51.100.21",
		PublicDomain:        "bound.example.com",
		DNSProviderID:       &dnsProv1.ID,
		DNSProviderMetaJSON: `{"zone_id":"zone-1","record":"bound.example.com"}`,
		Enabled:             true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, bound))

	gotBound, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(gotBound.DNSProviderID)
	s.Equal(dnsProv1.ID, *gotBound.DNSProviderID)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, gotBound.DNSProviderMetaJSON)

	byNameBound, err := s.store.GetNodeByName(s.ctx, "node-bound")
	s.Require().NoError(err)
	s.Require().NotNil(byNameBound.DNSProviderID)
	s.Equal(dnsProv1.ID, *byNameBound.DNSProviderID)

	listed, err := s.store.ListNodes(s.ctx, NodeFilter{})
	s.Require().NoError(err)
	s.Require().Len(listed, 2)
	s.Equal("node-bound", listed[0].Name)
	s.Require().NotNil(listed[0].DNSProviderID)
	s.Equal(dnsProv1.ID, *listed[0].DNSProviderID)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, listed[0].DNSProviderMetaJSON)
	s.Equal("node-unbound", listed[1].Name)
	s.Nil(listed[1].DNSProviderID)
	s.Equal("{}", listed[1].DNSProviderMetaJSON)

	// 3. Targeted updates preserve DNS provider bindings & metadata.
	s.Require().NoError(s.store.UpdateNodeStatus(s.ctx, bound.ID, time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC), "25.4.0", "hash-1", ""))
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, bound.ID, time.Date(2026, 11, 10, 1, 0, 0, 0, time.UTC), "25.4.1", "hash-2"))
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, bound.ID, "transient err"))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, bound.ID, "203.0.113.21", "2001:db8::21"))

	afterTargeted, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(afterTargeted.DNSProviderID)
	s.Equal(dnsProv1.ID, *afterTargeted.DNSProviderID)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, afterTargeted.DNSProviderMetaJSON)

	// 4. UpdateNode swaps DNS binding & metadata, then clears binding back to nil + "{}".
	afterTargeted.DNSProviderID = &dnsProv2.ID
	afterTargeted.DNSProviderMetaJSON = `{"record":"edge.example.com"}`
	s.Require().NoError(s.store.UpdateNode(s.ctx, afterTargeted))

	afterSwap, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(afterSwap.DNSProviderID)
	s.Equal(dnsProv2.ID, *afterSwap.DNSProviderID)
	s.JSONEq(`{"record":"edge.example.com"}`, afterSwap.DNSProviderMetaJSON)

	// Clear bindings via UpdateNode.
	cleared := *afterSwap
	cleared.DNSProviderID = nil
	cleared.DNSProviderMetaJSON = "   "
	s.Require().NoError(s.store.UpdateNode(s.ctx, &cleared))
	s.Equal("{}", cleared.DNSProviderMetaJSON)

	afterClear, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Nil(afterClear.DNSProviderID)
	s.Equal("{}", afterClear.DNSProviderMetaJSON)

	// 5. Validation rejections (ErrInvalidInput) on CreateNode and UpdateNode.
	zeroID := int64(0)
	negID := int64(-5)
	missingID := int64(999999)

	badCreateCases := []struct {
		name string
		mut  func(*Node)
	}{
		{"dns_provider_id zero", func(n *Node) { n.DNSProviderID = &zeroID }},
		{"dns_provider_id negative", func(n *Node) { n.DNSProviderID = &negID }},
		{"dns_provider_id missing", func(n *Node) { n.DNSProviderID = &missingID }},
		{"dns_meta malformed", func(n *Node) { n.DNSProviderMetaJSON = "{bad" }},
		{"dns_meta array", func(n *Node) { n.DNSProviderMetaJSON = "[]" }},
		{"dns_meta null", func(n *Node) { n.DNSProviderMetaJSON = "null" }},
		{"dns_meta number", func(n *Node) { n.DNSProviderMetaJSON = "123" }},
		{"dns_meta string", func(n *Node) { n.DNSProviderMetaJSON = `"str"` }},
	}

	for i, tc := range badCreateCases {
		cand := &Node{
			Name:      fmt.Sprintf("bad-create-%d", i),
			AgentAddr: "10.250.0.99:9223",
		}
		tc.mut(cand)
		s.Require().ErrorIs(s.store.CreateNode(s.ctx, cand), ErrInvalidInput, "CreateNode case: %s", tc.name)

		upd := *afterClear
		tc.mut(&upd)
		s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &upd), ErrInvalidInput, "UpdateNode case: %s", tc.name)
	}

	// Updating non-existent node ID with valid bindings returns ErrNotFound.
	nonExistent := *afterClear
	nonExistent.ID = 999999
	nonExistent.Name = "missing-node"
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &nonExistent), ErrNotFound)

	// 6. DeleteProvider on bound DNS provider sets node FK to NULL while preserving row & metadata.
	rebound := *afterClear
	rebound.DNSProviderID = &dnsProv1.ID
	rebound.DNSProviderMetaJSON = `{"record":"keep.example.com"}`
	s.Require().NoError(s.store.UpdateNode(s.ctx, &rebound))

	s.Require().NoError(s.store.DeleteProvider(s.ctx, dnsProv1.ID))
	afterDNSDelete, err := s.store.GetNodeByID(s.ctx, rebound.ID)
	s.Require().NoError(err)
	s.Nil(afterDNSDelete.DNSProviderID)
	s.JSONEq(`{"record":"keep.example.com"}`, afterDNSDelete.DNSProviderMetaJSON)
}

func (s *StoreSuite) TestChangeAdminPasswordAndRotateSessionAtomicity() {
	oldHashA := "argon2id$v19$admin-a-old"
	otherHashB := "argon2id$v19$admin-b-keep"
	adminA := &Admin{Username: "rotate-a", PasswordHash: oldHashA}
	adminB := &Admin{Username: "rotate-b", PasswordHash: otherHashB}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, adminA))
	s.Require().NoError(s.store.CreateAdmin(s.ctx, adminB))

	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	sessA1 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Device-A1",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	sessA2 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Device-A2",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	sessB := &Session{
		AdminID:    adminB.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Device-B",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	for _, sess := range []*Session{sessA1, sessA2, sessB} {
		s.Require().NoError(s.store.CreateSession(s.ctx, sess))
	}

	// 1. Input validation failures must leave password and sessions untouched.
	badInputs := []struct {
		name    string
		adminID int64
		hash    string
		sess    *Session
	}{
		{"invalid adminID", 0, "argon2id$v19$new", nil},
		{"empty hash", adminA.ID, "", nil},
		{"mismatched session adminID", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminB.ID, TokenHash: testHex(s.T(), 32), CSRFToken: testHex(s.T(), 16), ExpiresAt: now.Add(time.Hour)}},
		{"missing token_hash", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, CSRFToken: testHex(s.T(), 16), ExpiresAt: now.Add(time.Hour)}},
		{"missing csrf_token", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, TokenHash: testHex(s.T(), 32), ExpiresAt: now.Add(time.Hour)}},
		{"missing expires_at", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, TokenHash: testHex(s.T(), 32), CSRFToken: testHex(s.T(), 16)}},
	}
	for _, tc := range badInputs {
		s.Require().ErrorIs(s.store.ChangeAdminPasswordAndRotateSession(s.ctx, tc.adminID, tc.hash, tc.sess), ErrInvalidInput, tc.name)
	}

	// 2. Non-existent admin returns ErrNotFound.
	s.Require().ErrorIs(s.store.ChangeAdminPasswordAndRotateSession(s.ctx, 999999, "argon2id$v19$ghost", nil), ErrNotFound)

	// 3. PostgreSQL constraint failure during session INSERT (UNIQUE token_hash collision with adminB)
	// MUST roll back BOTH the password UPDATE and the DELETE FROM sessions!
	collidingSess := &Session{
		AdminID:    adminA.ID,
		TokenHash:  sessB.TokenHash, // collides with adminB's active session in PostgreSQL
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Colliding-UA",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	s.Require().ErrorIs(s.store.ChangeAdminPasswordAndRotateSession(s.ctx, adminA.ID, "argon2id$v19$must-rollback", collidingSess), ErrConflict)
	s.Zero(collidingSess.ID)

	gotA, err := s.store.GetAdminByID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Equal(oldHashA, gotA.PasswordHash)

	sessionsA, err := s.store.ListSessionsByAdminID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Len(sessionsA, 2)

	// 4. Atomic password change + session rotation (newSess != nil) updates password,
	// removes all old sessions for adminA, inserts newSess, and leaves adminB untouched.
	newHash1 := "argon2id$v19$admin-a-rotated-1"
	rotatedSess := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(s.T(), 32),
		CSRFToken:  testHex(s.T(), 16),
		UserAgent:  "Rotated-UA/1.0",
		ExpiresAt:  now.Add(2 * time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	s.Require().NoError(s.store.ChangeAdminPasswordAndRotateSession(s.ctx, adminA.ID, newHash1, rotatedSess))
	s.Positive(rotatedSess.ID)

	gotA, err = s.store.GetAdminByID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Equal(newHash1, gotA.PasswordHash)

	sessionsA, err = s.store.ListSessionsByAdminID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Require().Len(sessionsA, 1)
	s.Equal(rotatedSess.ID, sessionsA[0].ID)
	s.Equal(rotatedSess.TokenHash, sessionsA[0].TokenHash)
	s.Equal("Rotated-UA/1.0", sessionsA[0].UserAgent)

	for _, revokedTok := range []string{sessA1.TokenHash, sessA2.TokenHash} {
		_, err = s.store.GetSessionByTokenHash(s.ctx, revokedTok)
		s.Require().ErrorIs(err, ErrNotFound)
	}

	// 5. Atomic password reset (newSess == nil) updates password and removes all sessions for adminA,
	// while preserving adminB's password and sessions.
	newHash2 := "argon2id$v19$admin-a-reset-2"
	s.Require().NoError(s.store.ChangeAdminPasswordAndRotateSession(s.ctx, adminA.ID, newHash2, nil))
	gotA, err = s.store.GetAdminByID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Equal(newHash2, gotA.PasswordHash)

	sessionsA, err = s.store.ListSessionsByAdminID(s.ctx, adminA.ID)
	s.Require().NoError(err)
	s.Empty(sessionsA)

	gotB, err := s.store.GetAdminByID(s.ctx, adminB.ID)
	s.Require().NoError(err)
	s.Equal(otherHashB, gotB.PasswordHash)

	_, err = s.store.GetSessionByTokenHash(s.ctx, sessB.TokenHash)
	s.Require().NoError(err)
}

func TestEmbeddedSQLMigrationsDiscoveryOrderingAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Verify embedded migrations are discovered in strict ascending order.
	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	wantFiles := []struct {
		version int
		name    string
	}{
		{1, "0001_init.sql"},
		{2, "0002_chain_client_inbound.sql"},
		{3, "0003_node_tls_certs.sql"},
		{4, "0004_node_applied_structural_hash.sql"},
		{5, "0005_chain_hop_transit_inbound.sql"},
		{6, "0006_chain_hop_fallback_transit_inbound.sql"},
		{7, "0007_node_traffic_stats_mode.sql"},
		{8, "0008_session_step_up.sql"},
		{9, "0009_host_ip_remove_vm_providers.sql"},
		{10, "0010_indexes_metrics_retention_cleanup.sql"},
		{11, "0011_admin_rbac_and_crypto_v2.sql"},
		{12, "0012_admin_username_ci_unique.sql"},
		{13, "0013_node_cert_serial.sql"},
		{14, "0014_traffic_indexes.sql"},
		{15, "0015_api_tokens.sql"},
		{16, "0016_squads_hwid.sql"},
		{17, "0017_passkeys_webauthn.sql"},
		{18, "0018_topology_nextgen.sql"},
		{19, "0019_node_certs_and_index_hygiene.sql"},
		{20, "0020_api_tokens_role.sql"},
		{21, "0021_singbox_routing_profiles.sql"},
		{22, "0022_event_webhooks.sql"},
		{23, "0023_webhook_index_hygiene.sql"},
		{24, "0024_subscription_ip_history.sql"},
		{25, "0025_chain_last_probe.sql"},
	}
	require.Len(t, migs, len(wantFiles))
	for i, want := range wantFiles {
		require.Equal(t, want.version, migs[i].version)
		require.Equal(t, want.name, migs[i].name)
		require.NotEmpty(t, strings.TrimSpace(migs[i].sql))
	}

	// Verify fresh DB reaches the latest embedded SQL migration version.
	s := openTestStore(t)
	ver, err := s.SchemaVersion(ctx)
	require.NoError(t, err)
	latest := migs[len(migs)-1].version
	require.Equal(t, latest, ver)
	require.Equal(t, 25, ver)

	// Verify deterministic sorting on synthetic FS.
	validFS := fstest.MapFS{
		"migrations/0003_third.sql":  {Data: []byte("CREATE TABLE t3 (id INTEGER PRIMARY KEY);")},
		"migrations/0001_first.sql":  {Data: []byte("-- header comment\nCREATE TABLE t1 (id INTEGER PRIMARY KEY);")},
		"migrations/0002_second.sql": {Data: []byte("/* block */\nCREATE TABLE t2 (id INTEGER PRIMARY KEY);")},
	}
	sorted, err := loadMigrationsFromFS(validFS, "migrations")
	require.NoError(t, err)
	require.Len(t, sorted, 3)
	require.Equal(t, 1, sorted[0].version)
	require.Equal(t, 2, sorted[1].version)
	require.Equal(t, 3, sorted[2].version)

	// Verify invalid filenames, duplicates, gaps, zero versions, empty/comment-only files, and empty dirs fail closed.
	invalidCases := []struct {
		name string
		fsys fstest.MapFS
	}{
		{
			name: "empty dir",
			fsys: fstest.MapFS{"migrations": {Mode: os.ModeDir | 0o755}},
		},
		{
			name: "subdirectory inside migrations",
			fsys: fstest.MapFS{
				"migrations/0001_init.sql": {Data: []byte("CREATE TABLE t (id INT);")},
				"migrations/subdir":        {Mode: os.ModeDir | 0o755},
			},
		},
		{
			name: "invalid filename without version",
			fsys: fstest.MapFS{"migrations/init.sql": {Data: []byte("CREATE TABLE t (id INT);")}},
		},
		{
			name: "short 3-digit prefix",
			fsys: fstest.MapFS{"migrations/001_init.sql": {Data: []byte("CREATE TABLE t (id INT);")}},
		},
		{
			name: "uppercase filename",
			fsys: fstest.MapFS{"migrations/0001_Init.sql": {Data: []byte("CREATE TABLE t (id INT);")}},
		},
		{
			name: "hyphen in filename",
			fsys: fstest.MapFS{"migrations/0001_init-db.sql": {Data: []byte("CREATE TABLE t (id INT);")}},
		},
		{
			name: "version zero",
			fsys: fstest.MapFS{"migrations/0000_zero.sql": {Data: []byte("CREATE TABLE t (id INT);")}},
		},
		{
			name: "duplicate version",
			fsys: fstest.MapFS{
				"migrations/0001_a.sql": {Data: []byte("CREATE TABLE a (id INT);")},
				"migrations/0001_b.sql": {Data: []byte("CREATE TABLE b (id INT);")},
			},
		},
		{
			name: "non-monotonic gap",
			fsys: fstest.MapFS{
				"migrations/0001_a.sql": {Data: []byte("CREATE TABLE a (id INT);")},
				"migrations/0003_c.sql": {Data: []byte("CREATE TABLE c (id INT);")},
			},
		},
		{
			name: "does not start at version 1",
			fsys: fstest.MapFS{
				"migrations/0002_b.sql": {Data: []byte("CREATE TABLE b (id INT);")},
			},
		},
		{
			name: "empty file",
			fsys: fstest.MapFS{"migrations/0001_empty.sql": {Data: []byte("")}},
		},
		{
			name: "whitespace only file",
			fsys: fstest.MapFS{"migrations/0001_ws.sql": {Data: []byte("   \n\t  \n")}},
		},
		{
			name: "comment only file",
			fsys: fstest.MapFS{"migrations/0001_comment.sql": {Data: []byte("-- comment\n/* block */\n;")}},
		},
	}

	for _, tc := range invalidCases {
		_, err := loadMigrationsFromFS(tc.fsys, "migrations")
		assert.Error(t, err, "loadMigrationsFromFS(%s)", tc.name)
	}
}

func TestPostgresSchemaConstraintsAndNodeRuntimeStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	// DB-level CHECK constraints reject invalid transport, config_mode, and chain transit_family.
	node := &Node{
		Name:            "constraint-node",
		AgentAddr:       "10.250.0.51:9223",
		PublicIPv4:      "198.51.100.51",
		ClientTransport: "vision",
		LastXrayVersion: "25.3.6",
		Enabled:         true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	_, err := st.pool.Exec(ctx, `UPDATE nodes SET transit_transport = 'grpc' WHERE id = $1`, node.ID)
	require.Error(t, err)
	for _, badMode := range []string{"custom", "MANAGED", " managed ", ""} {
		_, err = st.pool.Exec(ctx, `UPDATE nodes SET config_mode = $1 WHERE id = $2`, badMode, node.ID)
		require.Error(t, err, "config_mode=%q should fail CHECK constraint", badMode)
	}

	// Multi-core update persists cleanly.
	node.CoreType = "haproxy"
	node.ConfigMode = "template"
	node.CoreConfigJSON = `{"bind_ipv4":true,"default_listen_port":443}`
	node.ConfigTemplateEnc = "v1:opaque-template-cipher"
	node.TransitTransport = "vision"
	require.NoError(t, st.UpdateNode(ctx, node))
	reloaded, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	require.Equal(t, "haproxy", reloaded.CoreType)
	require.Equal(t, "template", reloaded.ConfigMode)
	require.JSONEq(t, `{"bind_ipv4":true,"default_listen_port":443}`, reloaded.CoreConfigJSON)
	require.Equal(t, "vision", reloaded.TransitTransport)

	// Agent-first node with core_type = 'none' and UpdateNodeAgentRuntimeStatus.
	noneNode := &Node{
		Name:               "agent-first-1",
		AgentAddr:          "10.250.0.11:8445",
		CoreType:           "none",
		AgentVersion:       "0.9.0",
		InstalledCoresJSON: `[{"type":"xray","available":true,"version":"25.5.1"}]`,
		CoreRunning:        false,
		Enabled:            true,
	}
	require.NoError(t, st.CreateNode(ctx, noneNode))
	require.NoError(t, st.UpdateNodeLastError(ctx, noneNode.ID, "keep-me"))
	seenAt := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	require.NoError(t, st.UpdateNodeAgentRuntimeStatus(ctx, noneNode.ID, NodeRuntimeStatus{
		LastSeenAt:         seenAt,
		AgentVersion:       "0.9.1",
		InstalledCoresJSON: `[{"type":"xray","available":true},{"type":"haproxy","available":false}]`,
		HasInstalledCores:  true,
		CoreRunning:        false,
	}))
	afterRuntime, err := st.GetNodeByID(ctx, noneNode.ID)
	require.NoError(t, err)
	require.Equal(t, "0.9.1", afterRuntime.AgentVersion)
	require.Equal(t, "keep-me", afterRuntime.LastError)
	require.JSONEq(t, `[{"type":"xray","available":true},{"type":"haproxy","available":false}]`, afterRuntime.InstalledCoresJSON)
	require.NotNil(t, afterRuntime.LastSeenAt)
	require.True(t, afterRuntime.LastSeenAt.Equal(seenAt))

	// Invalid installed_cores_json is rejected fail-closed.
	require.ErrorIs(t, st.UpdateNodeAgentRuntimeStatus(ctx, noneNode.ID, NodeRuntimeStatus{
		InstalledCoresJSON: `{"not":"an-array"}`,
		HasInstalledCores:  true,
	}), ErrInvalidInput)

	// Prefer transit families persist cleanly and invalid values fail DB CHECK.
	n1ID, n2ID := node.ID, noneNode.ID
	c := &Chain{
		Name:       "prefer-chain",
		Label:      "P",
		EntryPort:  8443,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2ID, TransitFamily: "ipv6_prefer", TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, c))
	_, err = st.pool.Exec(ctx, `UPDATE chain_hops SET transit_family = 'dual' WHERE chain_id = $1 AND hop_order = 1`, c.ID)
	require.Error(t, err)
}

func (s *StoreSuite) TestApplyMigrationTransactionAtomicity() {
	beforeVer, err := s.store.SchemaVersion(s.ctx)
	s.Require().NoError(err)
	badMig := migration{
		version: beforeVer + 1,
		name:    fmt.Sprintf("%04d_broken.sql", beforeVer+1),
		sql:     "CREATE TABLE tmp_atomic_rollback (id INTEGER PRIMARY KEY);\nNOT VALID POSTGRES SYNTAX;",
	}
	conn, err := s.store.pool.Acquire(s.ctx)
	s.Require().NoError(err)
	defer conn.Release()

	s.Require().Error(applyMigrationOnConn(s.ctx, conn, badMig))

	// Table created by first statement must have been rolled back.
	var tblCount int
	s.Require().NoError(s.store.pool.QueryRow(s.ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'tmp_atomic_rollback'`).Scan(&tblCount))
	s.Zero(tblCount)

	// SchemaVersion must remain unchanged.
	ver, err := s.store.SchemaVersion(s.ctx)
	s.Require().NoError(err)
	s.Equal(beforeVer, ver)
}

func (s *StoreSuite) TestProviderConnectionStatusPersistence() {
	p := &Provider{
		Name:      "cf-status",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:enc",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, p))
	origUpdated := p.UpdatedAt

	got, err := s.store.GetProviderByID(s.ctx, p.ID)
	s.Require().NoError(err)
	s.Nil(got.LastTestOK)
	s.Nil(got.LastTestAt)
	s.Empty(got.LastTestDetail)

	testedAt := time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateProviderConnectionStatus(s.ctx, p.ID, true, testedAt, "Cloudflare API token verified"))

	got, err = s.store.GetProviderByID(s.ctx, p.ID)
	s.Require().NoError(err)
	s.Require().NotNil(got.LastTestOK)
	s.True(*got.LastTestOK)
	s.Require().NotNil(got.LastTestAt)
	s.True(got.LastTestAt.Equal(testedAt))
	s.Equal("Cloudflare API token verified", got.LastTestDetail)
	s.True(got.UpdatedAt.Equal(origUpdated))

	failedAt := testedAt.Add(time.Minute)
	s.Require().NoError(s.store.UpdateProviderConnectionStatus(s.ctx, p.ID, false, failedAt, "HTTP 401 unauthorized"))
	listed, err := s.store.ListProviders(s.ctx)
	s.Require().NoError(err)
	s.Require().Len(listed, 1)
	s.Require().NotNil(listed[0].LastTestOK)
	s.False(*listed[0].LastTestOK)
	s.Equal("HTTP 401 unauthorized", listed[0].LastTestDetail)
}

func (s *StoreSuite) TestUsersSubscriptionsAggregatesSettingsAndLastAdmin() {
	// 1. DeleteAdminIfNotLast: ErrNotFound for unknown ID, ErrLastAdmin for sole admin, success with 2 admins.
	a1 := &Admin{Username: "adm1", PasswordHash: "argon2id$1"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a1))
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, 999999), ErrNotFound)
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, a1.ID), ErrLastAdmin)

	a2 := &Admin{Username: "adm2", PasswordHash: "argon2id$2"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a2))
	s.Require().NoError(s.store.DeleteAdminIfNotLast(s.ctx, a2.ID))
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, a1.ID), ErrLastAdmin)

	// 2. AppSetting CRUD.
	_, err := s.store.GetAppSetting(s.ctx, "general")
	s.Require().ErrorIs(err, ErrNotFound)
	s.Require().ErrorIs(s.store.UpsertAppSetting(s.ctx, &AppSetting{Key: ""}), ErrInvalidInput)
	s.Require().NoError(s.store.UpsertAppSetting(s.ctx, &AppSetting{
		Key:       "telegram",
		ValueJSON: `{"enabled":true}`,
		SecretEnc: "v1:cipher",
	}))
	gotSetting, err := s.store.GetAppSetting(s.ctx, "telegram")
	s.Require().NoError(err)
	s.JSONEq(`{"enabled":true}`, gotSetting.ValueJSON)
	s.Equal("v1:cipher", gotSetting.SecretEnc)
	s.Require().NoError(s.store.UpsertAppSetting(s.ctx, &AppSetting{
		Key:       "telegram",
		ValueJSON: `{"enabled":false}`,
		SecretEnc: "",
	}))
	gotSetting, err = s.store.GetAppSetting(s.ctx, "telegram")
	s.Require().NoError(err)
	s.JSONEq(`{"enabled":false}`, gotSetting.ValueJSON)
	s.Empty(gotSetting.SecretEnc)
	s.Require().NoError(s.store.DeleteAppSetting(s.ctx, "telegram"))
	s.Require().ErrorIs(s.store.DeleteAppSetting(s.ctx, "telegram"), ErrNotFound)

	// 3. CreateUserWithSubscription rollback on duplicate constraint + 1:N subscriptions + ListUsers aggregates.
	u := &User{Username: "multi", DisplayName: "Multi User", Status: "active"}
	sub1 := &Subscription{
		Name: "phone", XrayEmail: "multi/phone", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16),
		Status: "active", TrafficLimitBytes: 1000, TrafficUsedBytes: 250,
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, u, sub1))

	// Atomic rollback: failing subscription insert must not leave user behind.
	uFail := &User{Username: "rollback-user", Status: "active"}
	subDup := &Subscription{
		Name: "phone", XrayEmail: "multi/phone", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16),
		Status: "active",
	}
	s.Require().ErrorIs(s.store.CreateUserWithSubscription(s.ctx, uFail, subDup), ErrConflict)
	_, err = s.store.GetUserByUsername(s.ctx, "rollback-user")
	s.Require().ErrorIs(err, ErrNotFound)

	sub2 := &Subscription{
		UserID: u.ID, Name: "laptop", XrayEmail: "multi/laptop", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16),
		Status: "limited", TrafficLimitBytes: 2000, TrafficUsedBytes: 2000,
	}
	s.Require().NoError(s.store.CreateSubscription(s.ctx, sub2))
	// Duplicate (user_id, name) rejected.
	s.Require().ErrorIs(s.store.CreateSubscription(s.ctx, &Subscription{
		UserID: u.ID, Name: "laptop", XrayEmail: "multi/laptop-2", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16),
	}), ErrConflict)

	summaries, err := s.store.ListUsers(s.ctx, UserFilter{})
	s.Require().NoError(err)
	s.Require().Len(summaries, 1)
	s.Equal(2, summaries[0].SubscriptionsCount)
	s.Equal(1, summaries[0].ActiveSubscriptionsCount)
	s.Equal(int64(2250), summaries[0].TotalTrafficUsedBytes)
	s.Equal(int64(3000), summaries[0].TotalTrafficLimitBytes)

	// Disabling parent user drops ActiveSubscriptionsCount to 0.
	u.Status = "disabled"
	s.Require().NoError(s.store.UpdateUser(s.ctx, u))
	summaries, err = s.store.ListUsers(s.ctx, UserFilter{Status: "disabled"})
	s.Require().NoError(err)
	s.Require().Len(summaries, 1)
	s.Equal(2, summaries[0].SubscriptionsCount)
	s.Equal(0, summaries[0].ActiveSubscriptionsCount)

	// DeleteSubscription + cascade on DeleteUser.
	s.Require().NoError(s.store.DeleteSubscription(s.ctx, sub2.ID))
	subsLeft, err := s.store.ListSubscriptions(s.ctx, SubscriptionFilter{UserID: &u.ID})
	s.Require().NoError(err)
	s.Len(subsLeft, 1)
	s.Require().NoError(s.store.DeleteUser(s.ctx, u.ID))
	_, err = s.store.GetSubscriptionByID(s.ctx, sub1.ID)
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestUpdateProviderDNSOnlyGuard() {
	dnsProv := &Provider{
		Name:      "guard-dns",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: "v1:dns-cfg",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv))

	// Updating unknown provider returns ErrNotFound.
	s.Require().ErrorIs(s.store.UpdateProvider(s.ctx, &Provider{
		ID:       999999,
		Name:     "missing",
		Kind:     "cloudflare",
		Category: "dns",
	}), ErrNotFound)

	node := &Node{
		Name:          "guard-node",
		AgentAddr:     "10.250.0.44:9223",
		PublicIPv4:    "198.51.100.44",
		DNSProviderID: &dnsProv.ID,
		Enabled:       true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// DNS updates succeed while referenced.
	dnsProv.Name = "guard-dns-renamed"
	dnsProv.ConfigEnc = "v1:dns-cfg-2"
	s.Require().NoError(s.store.UpdateProvider(s.ctx, dnsProv))

	// Non-DNS category updates fail fail-closed.
	dnsToVM := *dnsProv
	dnsToVM.Category = "vm"
	s.Require().ErrorIs(s.store.UpdateProvider(s.ctx, &dnsToVM), ErrInvalidInput)

	// Vestigial providers.category column is dropped in migration 0019.
	var catColExists int
	s.Require().NoError(s.store.pool.QueryRow(s.ctx, `
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'providers' AND column_name = 'category'`).Scan(&catColExists))
	s.Zero(catColExists)
}

func (s *StoreSuite) TestNodeDetectedIPAutoFillAndDriftPreservation() {
	n := &Node{
		Name:           "detect-node",
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-detect-1",
		CoreType:       "none",
		Enabled:        true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, n))
	s.Empty(n.PublicIPv4)
	s.Empty(n.PublicIPv6)
	s.Empty(n.DetectedIPv4)
	s.Empty(n.DetectedIPv6)
	s.Nil(n.DetectedIPAt)

	t1 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	// 1. Tunnel peer observation auto-fills public_ipv4 when empty.
	s.Require().NoError(s.store.RecordNodeDetectedIPs(s.ctx, n.ID, "198.51.100.10", "", NodeDetectedIPSourceTunnelPeer, t1))
	got, err := s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("198.51.100.10", got.PublicIPv4)
	s.Equal("198.51.100.10", got.DetectedIPv4)
	s.Empty(got.DetectedIPv6)
	s.Equal(NodeDetectedIPSourceTunnelPeer, got.DetectedIPSource)
	s.Require().NotNil(got.DetectedIPAt)
	s.True(got.DetectedIPAt.Equal(t1))

	// 2. Host interface report with IPv4 + IPv6 auto-fills empty public_ipv6, does NOT overwrite existing public_ipv4 on drift.
	t2 := t1.Add(time.Minute)
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, n.ID, NodeRuntimeStatus{
		LastSeenAt:       t2,
		AgentVersion:     "1.0.0",
		DetectedIPv4:     "203.0.113.55",
		DetectedIPv6:     "2001:db8::55",
		DetectedIPSource: NodeDetectedIPSourceHostInterface,
		HasDetectedIPs:   true,
	}))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("198.51.100.10", got.PublicIPv4)  // Configured IPv4 preserved so drift is visible.
	s.Equal("2001:db8::55", got.PublicIPv6)   // Empty IPv6 auto-filled.
	s.Equal("203.0.113.55", got.DetectedIPv4) // Detected IPv4 updated.
	s.Equal("2001:db8::55", got.DetectedIPv6) // Detected IPv6 updated.
	s.Equal(NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	s.Require().NotNil(got.DetectedIPAt)
	s.True(got.DetectedIPAt.Equal(t2))

	// 3. Tunnel peer reconnect MUST NOT clobber authoritative host_interface IPs, source, or timestamp.
	t3 := t2.Add(time.Minute)
	s.Require().NoError(s.store.RecordNodeDetectedIPs(s.ctx, n.ID, "192.0.2.77", "", NodeDetectedIPSourceTunnelPeer, t3))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", got.DetectedIPv4)
	s.Equal("2001:db8::55", got.DetectedIPv6)
	s.Equal(NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	s.Require().NotNil(got.DetectedIPAt)
	s.True(got.DetectedIPAt.Equal(t2))

	// Same non-overwriting guarantee via UpdateNodeAgentRuntimeStatus.
	t3b := t3.Add(15 * time.Second)
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, n.ID, NodeRuntimeStatus{
		LastSeenAt:       t3b,
		AgentVersion:     "1.0.0",
		DetectedIPv4:     "192.0.2.88",
		DetectedIPSource: NodeDetectedIPSourceTunnelPeer,
		HasDetectedIPs:   true,
	}))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", got.DetectedIPv4)
	s.Equal("2001:db8::55", got.DetectedIPv6)
	s.Equal(NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	s.Require().NotNil(got.DetectedIPAt)
	s.True(got.DetectedIPAt.Equal(t2))

	// 4. Health update with HasDetectedIPs=false preserves detected_* columns.
	t4 := t3.Add(time.Minute)
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, n.ID, NodeRuntimeStatus{
		LastSeenAt:     t4,
		AgentVersion:   "1.0.1",
		HasDetectedIPs: false,
	}))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", got.DetectedIPv4)
	s.Equal("2001:db8::55", got.DetectedIPv6)

	// 5. Host interface report dropping IPv6 clears detected_ipv6 cleanly.
	t5 := t4.Add(time.Minute)
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, n.ID, NodeRuntimeStatus{
		LastSeenAt:       t5,
		DetectedIPv4:     "203.0.113.55",
		DetectedIPv6:     "",
		DetectedIPSource: NodeDetectedIPSourceHostInterface,
		HasDetectedIPs:   true,
	}))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", got.DetectedIPv4)
	s.Empty(got.DetectedIPv6)

	// 5b. When host_interface left IPv6 empty, tunnel_peer may fill the missing IPv6
	// without overwriting detected_ipv4 or downgrading detected_ip_source.
	t5b := t5.Add(15 * time.Second)
	s.Require().NoError(s.store.RecordNodeDetectedIPs(s.ctx, n.ID, "192.0.2.99", "2001:db8::99", NodeDetectedIPSourceTunnelPeer, t5b))
	got, err = s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", got.DetectedIPv4)
	s.Equal("2001:db8::99", got.DetectedIPv6)
	s.Equal(NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	s.Require().NotNil(got.DetectedIPAt)
	s.True(got.DetectedIPAt.Equal(t5b))

	// 5c. On a node whose source is strictly tunnel_peer, subsequent tunnel_peer updates that family while preserving the other family.
	peerOnly := &Node{
		Name:           "detect-peer-only",
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-detect-peer-only",
		CoreType:       "none",
		Enabled:        true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, peerOnly))
	s.Require().NoError(s.store.RecordNodeDetectedIPs(s.ctx, peerOnly.ID, "198.51.100.21", "2001:db8::21", NodeDetectedIPSourceTunnelPeer, t1))
	s.Require().NoError(s.store.RecordNodeDetectedIPs(s.ctx, peerOnly.ID, "198.51.100.22", "", NodeDetectedIPSourceTunnelPeer, t2))
	gotPeer, err := s.store.GetNodeByID(s.ctx, peerOnly.ID)
	s.Require().NoError(err)
	s.Equal("198.51.100.22", gotPeer.DetectedIPv4)
	s.Equal("2001:db8::21", gotPeer.DetectedIPv6)
	s.Equal(NodeDetectedIPSourceTunnelPeer, gotPeer.DetectedIPSource)

	// 6. UpdateNode does not clobber detected_* columns when updating configured IPs.
	got.PublicIPv4 = "203.0.113.55"
	got.DetectedIPv4 = "stale-ignored"
	s.Require().NoError(s.store.UpdateNode(s.ctx, got))
	reloaded, err := s.store.GetNodeByID(s.ctx, n.ID)
	s.Require().NoError(err)
	s.Equal("203.0.113.55", reloaded.PublicIPv4)
	s.Equal("203.0.113.55", reloaded.DetectedIPv4)

	// 7. Invalid detected_ip_source rejected.
	s.Require().ErrorIs(s.store.RecordNodeDetectedIPs(s.ctx, n.ID, "198.51.100.1", "", "invalid_src", t5), ErrInvalidInput)
	s.Require().ErrorIs(s.store.RecordNodeDetectedIPs(s.ctx, n.ID, "", "", NodeDetectedIPSourceHostInterface, t5), ErrInvalidInput)
}

func TestMigration0009UpgradeFromLegacyVMProviders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dsn := newTestSchemaDSN(t)

	// Open raw pool without auto-migrate, apply migrations 1..8 manually, seed legacy VM rows, then run Migrate().
	st, err := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: false})
	require.ErrorIs(t, err, ErrSchemaOutOfDate)
	_ = st

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL)`)
	require.NoError(t, err)

	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range migs {
		if m.version >= 9 {
			break
		}
		require.NoError(t, applyMigrationOnConn(ctx, conn, m))
	}

	// Seed legacy VM provider, DNS provider, node referencing both, join token referencing both, and ip_rotations row.
	var vmID, dnsID, nodeID int64
	require.NoError(t, conn.QueryRow(ctx, `
		INSERT INTO providers(name, kind, category, config_enc, created_at, updated_at)
		VALUES('legacy-vm', 'legacy', 'vm', 'v1:vm', NOW(), NOW()) RETURNING id`).Scan(&vmID))
	require.NoError(t, conn.QueryRow(ctx, `
		INSERT INTO providers(name, kind, category, config_enc, created_at, updated_at)
		VALUES('keep-cf', 'cloudflare', 'dns', 'v1:cf', NOW(), NOW()) RETURNING id`).Scan(&dnsID))
	require.NoError(t, conn.QueryRow(ctx, `
		INSERT INTO nodes(name, agent_addr, public_ipv4, ip_provider_id, ip_provider_meta_json, dns_provider_id, dns_provider_meta_json, created_at, updated_at)
		VALUES('legacy-node', '10.250.0.10:9223', '198.51.100.10', $1, '{"server_id":"42"}'::jsonb, $2, '{"zone_id":"z1"}'::jsonb, NOW(), NOW())
		RETURNING id`, vmID, dnsID).Scan(&nodeID))
	_, err = conn.Exec(ctx, `
		INSERT INTO node_join_tokens(token_hash, node_name, ip_provider_id, dns_provider_id, expires_at, created_at)
		VALUES('0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef', 'tok-node', $1, $2, NOW() + interval '1 hour', NOW())`,
		vmID, dnsID)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `
		INSERT INTO ip_rotations(node_id, provider_id, state, old_ipv4, new_ipv4, created_at, updated_at)
		VALUES($1, $2, 'completed', '198.51.100.10', '203.0.113.10', NOW(), NOW())`, nodeID, vmID)
	require.NoError(t, err)
	conn.Release()
	pool.Close()

	// Now run standard Open(..., AutoMigrate: true) which applies migrations 0009+.
	upgraded, err := Open(ctx, OpenOptions{DSN: dsn, MaxConns: 2, AutoMigrate: true})
	require.NoError(t, err)
	defer func() { _ = upgraded.Close() }()

	ver, err := upgraded.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 25, ver)

	// Legacy VM provider deleted, DNS provider preserved.
	provs, err := upgraded.ListProviders(ctx)
	require.NoError(t, err)
	require.Len(t, provs, 1)
	assert.Equal(t, dnsID, provs[0].ID)
	assert.Equal(t, "dns", provs[0].Category)

	// Node preserved with DNS binding intact and empty detected IP defaults.
	gotNode, err := upgraded.GetNodeByID(ctx, nodeID)
	require.NoError(t, err)
	require.NotNil(t, gotNode.DNSProviderID)
	assert.Equal(t, dnsID, *gotNode.DNSProviderID)
	assert.JSONEq(t, `{"zone_id":"z1"}`, gotNode.DNSProviderMetaJSON)
	assert.Empty(t, gotNode.DetectedIPv4)
	assert.Empty(t, gotNode.DetectedIPSource)

	// Join token preserved with DNS binding intact.
	toks, err := upgraded.ListNodeJoinTokens(ctx, 10)
	require.NoError(t, err)
	require.Len(t, toks, 1)
	require.NotNil(t, toks[0].DNSProviderID)
	assert.Equal(t, dnsID, *toks[0].DNSProviderID)

	// ip_rotations table is gone.
	var rotExists bool
	require.NoError(t, upgraded.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'ip_rotations')`).Scan(&rotExists))
	assert.False(t, rotExists)
}

func (s *StoreSuite) TestDefaultAlertRulesSeedingIdempotencyAndPreservation() {
	rules, err := s.store.ListAlertRules(s.ctx, false)
	s.Require().NoError(err)
	s.Require().Len(rules, 9)

	expected := []struct {
		key      string
		name     string
		metric   string
		op       string
		thresh   float64
		duration int
		severity string
	}{
		{"node_unreachable", "Node unreachable", "node_down", "==", 1, 30, "critical"},
		{"xray_down", "Xray down", "xray_down", "==", 1, 30, "critical"},
		{"cpu_high", "CPU > 90%", "cpu_pct", ">", 90, 120, "warning"},
		{"ram_high", "RAM > 90%", "mem_used_pct", ">", 90, 120, "warning"},
		{"disk_high", "Disk > 85%", "disk_used_pct", ">", 85, 120, "warning"},
		{"mtls_cert_expiry", "mTLS cert < 14d", "cert_expiry_days", "<", 14, 0, "warning"},
		{"ip_probe_failed", "IP probe failed", "ip_unhealthy", "==", 1, 60, "critical"},
		{"mirror_down", "Mirror down", "mirror_down", "==", 1, 60, "critical"},
		{"mirror_cert_expiry", "Mirror TLS cert < 14d", "mirror_cert_expiry_days", "<", 14, 0, "warning"},
	}

	byKey := make(map[string]AlertRule, len(rules))
	for _, r := range rules {
		s.True(r.IsBuiltin)
		s.True(r.Enabled)
		s.NotEmpty(r.BuiltinKey)
		byKey[r.BuiltinKey] = r
	}
	for _, exp := range expected {
		got, ok := byKey[exp.key]
		s.Require().True(ok, "missing seeded rule %q", exp.key)
		s.Equal(exp.name, got.Name)
		s.Equal(exp.metric, got.Metric)
		s.Equal(exp.op, got.Operator)
		s.InDelta(exp.thresh, got.Threshold, 1e-9)
		s.Equal(exp.duration, got.DurationSec)
		s.Equal(exp.severity, got.Severity)
	}

	// Edit one built-in rule and delete another; reopen store and verify edits/deletions persist.
	cpuRule, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "cpu_high")
	s.Require().NoError(err)
	cpuRule.Enabled = false
	cpuRule.Threshold = 95
	s.Require().NoError(s.store.UpdateAlertRule(s.ctx, cpuRule))

	diskRule, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "disk_high")
	s.Require().NoError(err)
	s.Require().NoError(s.store.DeleteAlertRule(s.ctx, diskRule.ID))

	s.Require().NoError(s.store.Close())

	reopened, err := Open(s.ctx, OpenOptions{DSN: s.dsn, MaxConns: 4, AutoMigrate: true})
	s.Require().NoError(err)
	s.store = reopened

	afterRules, err := s.store.ListAlertRules(s.ctx, false)
	s.Require().NoError(err)
	s.Require().Len(afterRules, 8)

	gotCPU, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "cpu_high")
	s.Require().NoError(err)
	s.False(gotCPU.Enabled)
	s.InDelta(95.0, gotCPU.Threshold, 1e-9)
	s.True(gotCPU.IsBuiltin)

	_, err = s.store.GetAlertRuleByBuiltinKey(s.ctx, "disk_high")
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestWebhookAlertEventsAndFiltering() {
	node := &Node{
		Name:       "sec-node",
		AgentAddr:  "10.250.0.55:9223",
		PublicIPv4: "198.51.100.55",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// Source='rule' without RuleID must fail validation / DB CHECK.
	s.Require().ErrorIs(s.store.CreateAlertEvent(s.ctx, &AlertEvent{
		Source:  AlertSourceRule,
		State:   "firing",
		Message: "missing rule id",
	}), ErrInvalidInput)

	// Invalid source must fail.
	s.Require().ErrorIs(s.store.CreateAlertEvent(s.ctx, &AlertEvent{
		Source:  "unknown",
		State:   "firing",
		Message: "bad source",
	}), ErrInvalidInput)

	// Webhook event with RuleID == 0 stores NULL rule_id and custom metadata.
	whEvent := &AlertEvent{
		RuleID:   0,
		NodeID:   &node.ID,
		Source:   AlertSourceWebhook,
		RuleName: "ssh_login",
		Severity: "warning",
		State:    "firing",
		Message:  "SSH login for root from 203.0.113.10",
		MetaJSON: `{"username":"root","remote_ip":"203.0.113.10"}`,
	}
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, whEvent))
	s.Positive(whEvent.ID)

	gotWH, err := s.store.GetAlertEventByID(s.ctx, whEvent.ID)
	s.Require().NoError(err)
	s.Equal(int64(0), gotWH.RuleID)
	s.Equal(AlertSourceWebhook, gotWH.Source)
	s.Equal("ssh_login", gotWH.RuleName)
	s.Equal("warning", gotWH.Severity)
	s.JSONEq(`{"username":"root","remote_ip":"203.0.113.10"}`, gotWH.MetaJSON)

	// Also create a rule event.
	rule, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "node_unreachable")
	s.Require().NoError(err)
	ruleEv := &AlertEvent{
		RuleID:   rule.ID,
		NodeID:   &node.ID,
		Source:   AlertSourceRule,
		RuleName: rule.Name,
		Severity: rule.Severity,
		State:    "firing",
		Value:    1,
		Message:  "node down",
	}
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, ruleEv))

	allFiring, err := s.store.ListAlertEvents(s.ctx, "firing", 10)
	s.Require().NoError(err)
	s.Len(allFiring, 2)

	onlyWebhook, err := s.store.ListAlertEventsFiltered(s.ctx, "firing", AlertSourceWebhook, 10)
	s.Require().NoError(err)
	s.Require().Len(onlyWebhook, 1)
	s.Equal(whEvent.ID, onlyWebhook[0].ID)

	onlyRule, err := s.store.ListAlertEventsFiltered(s.ctx, "firing", AlertSourceRule, 10)
	s.Require().NoError(err)
	s.Require().Len(onlyRule, 1)
	s.Equal(ruleEv.ID, onlyRule[0].ID)
}

func (s *StoreSuite) TestAlertMutesCRUDMatchingAndUntilResolved() {
	n1 := &Node{Name: "mute-n1", AgentAddr: "10.250.0.61:9223", PublicIPv4: "198.51.100.61", Enabled: true}
	n2 := &Node{Name: "mute-n2", AgentAddr: "10.250.0.62:9223", PublicIPv4: "198.51.100.62", Enabled: true}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))

	r1, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "node_unreachable")
	s.Require().NoError(err)
	r2, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "xray_down")
	s.Require().NoError(err)

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// Invalid inputs rejected.
	s.Require().ErrorIs(s.store.CreateAlertMute(s.ctx, &AlertMute{Mode: AlertMuteModeUntilResolved}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateAlertMute(s.ctx, &AlertMute{RuleID: &r1.ID, Mode: AlertMuteModeDuration}), ErrInvalidInput)
	badUntil := now.Add(time.Hour)
	s.Require().ErrorIs(s.store.CreateAlertMute(s.ctx, &AlertMute{
		RuleID: &r1.ID, Mode: AlertMuteModeUntilResolved, MutedUntil: &badUntil,
	}), ErrInvalidInput)

	// Duration mute (expired vs active).
	expiredAt := now.Add(-5 * time.Minute)
	expiredMute := &AlertMute{
		RuleID:     &r1.ID,
		NodeID:     &n1.ID,
		Mode:       AlertMuteModeDuration,
		MutedUntil: &expiredAt,
		Reason:     "expired maintenance",
		CreatedBy:  "admin",
	}
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, expiredMute))

	activeUntil := now.Add(30 * time.Minute)
	nodeMute := &AlertMute{
		NodeID:     &n2.ID,
		Mode:       AlertMuteModeDuration,
		MutedUntil: &activeUntil,
		Reason:     "rebooting node 2",
		CreatedBy:  "admin",
	}
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, nodeMute))

	gotNodeMute, err := s.store.GetAlertMuteByID(s.ctx, nodeMute.ID)
	s.Require().NoError(err)
	s.Equal("rebooting node 2", gotNodeMute.Reason)
	s.Nil(gotNodeMute.RuleID)
	s.Require().NotNil(gotNodeMute.NodeID)
	s.Equal(n2.ID, *gotNodeMute.NodeID)

	allMutes, err := s.store.ListAlertMutes(s.ctx, false, now)
	s.Require().NoError(err)
	s.Len(allMutes, 2)

	activeMutes, err := s.store.ListAlertMutes(s.ctx, true, now)
	s.Require().NoError(err)
	s.Require().Len(activeMutes, 1)
	s.Equal(nodeMute.ID, activeMutes[0].ID)

	muted, err := s.store.IsAlertMuted(s.ctx, &r1.ID, &n1.ID, now)
	s.Require().NoError(err)
	s.False(muted)

	muted, err = s.store.IsAlertMuted(s.ctx, &r1.ID, &n2.ID, now)
	s.Require().NoError(err)
	s.True(muted)

	// Until-resolved mutes: multi-node rule-wide + multi-rule node-wide + exact pair.
	ruleWideUR := &AlertMute{RuleID: &r1.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "admin"}
	nodeWideUR := &AlertMute{NodeID: &n1.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "admin"}
	pairUR := &AlertMute{RuleID: &r1.ID, NodeID: &n1.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "admin"}
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, ruleWideUR))
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, nodeWideUR))
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, pairUR))

	// Firing events: (r1, n1), (r1, n2), (r2, n1).
	ev11 := &AlertEvent{RuleID: r1.ID, NodeID: &n1.ID, State: "firing"}
	ev12 := &AlertEvent{RuleID: r1.ID, NodeID: &n2.ID, State: "firing"}
	ev21 := &AlertEvent{RuleID: r2.ID, NodeID: &n1.ID, State: "firing"}
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, ev11))
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, ev12))
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, ev21))

	// Resolve (r1, n1): exact pairUR is cleared, but ruleWideUR (ev12 firing) and nodeWideUR (ev21 firing) remain!
	s.Require().NoError(s.store.ResolveAlertEvent(s.ctx, ev11.ID, now))
	cleared, err := s.store.ClearUntilResolvedMutes(s.ctx, r1.ID, &n1.ID)
	s.Require().NoError(err)
	s.Equal(int64(1), cleared)
	_, err = s.store.GetAlertMuteByID(s.ctx, pairUR.ID)
	s.Require().ErrorIs(err, ErrNotFound)
	_, err = s.store.GetAlertMuteByID(s.ctx, ruleWideUR.ID)
	s.Require().NoError(err)
	_, err = s.store.GetAlertMuteByID(s.ctx, nodeWideUR.ID)
	s.Require().NoError(err)

	// Resolve (r1, n2): ruleWideUR now clears because zero firing events remain for r1.
	s.Require().NoError(s.store.ResolveAlertEvent(s.ctx, ev12.ID, now))
	cleared, err = s.store.ClearUntilResolvedMutes(s.ctx, r1.ID, &n2.ID)
	s.Require().NoError(err)
	s.Equal(int64(1), cleared)
	_, err = s.store.GetAlertMuteByID(s.ctx, ruleWideUR.ID)
	s.Require().ErrorIs(err, ErrNotFound)

	// Resolve (r2, n1): nodeWideUR now clears because zero firing events remain for n1.
	s.Require().NoError(s.store.ResolveAlertEvent(s.ctx, ev21.ID, now))
	cleared, err = s.store.ClearUntilResolvedMutes(s.ctx, r2.ID, &n1.ID)
	s.Require().NoError(err)
	s.Equal(int64(1), cleared)
	_, err = s.store.GetAlertMuteByID(s.ctx, nodeWideUR.ID)
	s.Require().ErrorIs(err, ErrNotFound)

	// DeleteRuleWideAlertMutes & DeleteAlertMute + FK cascade on node deletion.
	r1Wide := &AlertMute{RuleID: &r1.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "telegram:1"}
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, r1Wide))
	s.Require().NoError(s.store.DeleteRuleWideAlertMutes(s.ctx, r1.ID))
	_, err = s.store.GetAlertMuteByID(s.ctx, r1Wide.ID)
	s.Require().ErrorIs(err, ErrNotFound)

	s.Require().NoError(s.store.DeleteAlertMute(s.ctx, nodeMute.ID))
	s.Require().ErrorIs(s.store.DeleteAlertMute(s.ctx, nodeMute.ID), ErrNotFound)

	s.Require().NoError(s.store.DeleteNode(s.ctx, n1.ID))
	_, err = s.store.GetAlertMuteByID(s.ctx, expiredMute.ID)
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestDeleteNodeClearsOrphanedRuleWideUntilResolvedMutes() {
	n1 := &Node{Name: "del-n1", AgentAddr: "10.250.0.71:9223", PublicIPv4: "198.51.100.71", Enabled: true}
	n2 := &Node{Name: "del-n2", AgentAddr: "10.250.0.72:9223", PublicIPv4: "198.51.100.72", Enabled: true}
	n3 := &Node{Name: "del-n3", AgentAddr: "10.250.0.73:9223", PublicIPv4: "198.51.100.73", Enabled: true}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))
	s.Require().NoError(s.store.CreateNode(s.ctx, n3))

	r1, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "node_unreachable")
	s.Require().NoError(err)
	r2, err := s.store.GetAlertRuleByBuiltinKey(s.ctx, "xray_down")
	s.Require().NoError(err)

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	durUntil := now.Add(time.Hour)

	// Case 1: n1 is the sole firing node for r1; rule-wide until_resolved mute must clear on DeleteNode(n1),
	// while a rule-wide duration mute on r1 and unrelated rule-wide until_resolved mute on r2 stay intact.
	r1UntilResolved := &AlertMute{RuleID: &r1.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "admin"}
	r1Duration := &AlertMute{RuleID: &r1.ID, Mode: AlertMuteModeDuration, MutedUntil: &durUntil, CreatedBy: "admin"}
	r2UntilResolved := &AlertMute{RuleID: &r2.ID, Mode: AlertMuteModeUntilResolved, CreatedBy: "admin"}
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, r1UntilResolved))
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, r1Duration))
	s.Require().NoError(s.store.CreateAlertMute(s.ctx, r2UntilResolved))

	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, &AlertEvent{RuleID: r1.ID, NodeID: &n1.ID, State: "firing"}))
	// Case 2 setup: r2 is firing on both n2 and n3.
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, &AlertEvent{RuleID: r2.ID, NodeID: &n2.ID, State: "firing"}))
	s.Require().NoError(s.store.CreateAlertEvent(s.ctx, &AlertEvent{RuleID: r2.ID, NodeID: &n3.ID, State: "firing"}))

	// Delete sole firing node for r1 -> r1UntilResolved is cleared; r1Duration and r2UntilResolved remain.
	s.Require().NoError(s.store.DeleteNode(s.ctx, n1.ID))
	_, err = s.store.GetAlertMuteByID(s.ctx, r1UntilResolved.ID)
	s.Require().ErrorIs(err, ErrNotFound)
	_, err = s.store.GetAlertMuteByID(s.ctx, r1Duration.ID)
	s.Require().NoError(err)
	_, err = s.store.GetAlertMuteByID(s.ctx, r2UntilResolved.ID)
	s.Require().NoError(err)

	// Delete 1 of 2 firing nodes for r2 (n2) -> r2UntilResolved is preserved because n3 is still firing.
	s.Require().NoError(s.store.DeleteNode(s.ctx, n2.ID))
	_, err = s.store.GetAlertMuteByID(s.ctx, r2UntilResolved.ID)
	s.Require().NoError(err)

	// Delete remaining firing node for r2 (n3) -> r2UntilResolved now clears.
	s.Require().NoError(s.store.DeleteNode(s.ctx, n3.ID))
	_, err = s.store.GetAlertMuteByID(s.ctx, r2UntilResolved.ID)
	s.Require().ErrorIs(err, ErrNotFound)
}

func (s *StoreSuite) TestUpdateNodePreservesConcurrentAgentRuntimeTelemetry() {
	node := &Node{
		Name:          "telemetry-race-node",
		AgentAddr:     "10.250.0.77:9223",
		PublicIPv4:    "198.51.100.77",
		HostLabelBase: "ams",
		Enabled:       true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// Snapshot a stale struct (as an API PATCH handler would load before concurrent metrics/sync writes).
	stale := *node

	appliedAt := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	seenAt := appliedAt.Add(30 * time.Second)
	s.Require().NoError(s.store.UpdateNodeAppliedStatus(s.ctx, node.ID, appliedAt, "25.4.0", "applied-hash-v1", "struct-hash-v1", ""))
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, node.ID, NodeRuntimeStatus{
		LastSeenAt:          seenAt,
		AgentVersion:        "0.9.5",
		LastCoreVersion:     "25.5.0",
		ObservedConfigHash:  "observed-hash-v2",
		InstalledCoresJSON:  `[{"type":"xray","available":true,"version":"25.5.0"}]`,
		HasInstalledCores:   true,
		CoreRunning:         true,
		TrafficStatsMode:    "v2ray_api",
		HasTrafficStatsMode: true,
	}))
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, node.ID, "transient probe timeout"))

	// Mutate spec fields on stale copy while deliberately carrying stale/bogus runtime telemetry values.
	stale.PublicIPv4 = "203.0.113.77"
	stale.HostLabelBase = "fra"
	stale.Enabled = false
	stale.LastSeenAt = nil
	stale.AgentVersion = "0.1.0"
	stale.LastCoreVersion = "1.0.0"
	stale.LastXrayVersion = "1.0.0"
	stale.LastConfigHash = "stale-applied-hash"
	stale.ObservedConfigHash = "stale-observed-hash"
	stale.LastStructuralHash = "stale-struct-hash"
	stale.InstalledCoresJSON = "[]"
	stale.CoreRunning = false
	stale.TrafficStatsMode = "unavailable"
	stale.LastError = ""

	s.Require().NoError(s.store.UpdateNode(s.ctx, &stale))

	got, err := s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)

	// Spec updates must be persisted.
	s.Equal("203.0.113.77", got.PublicIPv4)
	s.Equal("fra", got.HostLabelBase)
	s.False(got.Enabled)

	// Concurrent runtime telemetry columns must remain completely intact.
	s.Require().NotNil(got.LastSeenAt)
	s.True(got.LastSeenAt.Equal(seenAt), "expected last_seen_at %v, got %v", seenAt, got.LastSeenAt)
	s.Equal("0.9.5", got.AgentVersion)
	s.Equal("25.5.0", got.LastCoreVersion)
	s.Equal("25.5.0", got.LastXrayVersion)
	s.Equal("applied-hash-v1", got.LastConfigHash)
	s.Equal("observed-hash-v2", got.ObservedConfigHash)
	s.Equal("struct-hash-v1", got.LastStructuralHash)
	s.JSONEq(`[{"type":"xray","available":true,"version":"25.5.0"}]`, got.InstalledCoresJSON)
	s.True(got.CoreRunning)
	s.Equal("v2ray_api", got.TrafficStatsMode)
	s.Equal("transient probe timeout", got.LastError)
}

func (s *StoreSuite) TestPersistNodeCoreSwitchAtomicCommitAndRollback() {
	other := &Node{
		Name:      "switch-tx-peer",
		AgentAddr: "10.250.0.91:9223",
		CoreType:  "none",
		Enabled:   true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, other))

	node := &Node{
		Name:      "switch-tx-main",
		AgentAddr: "10.250.0.92:9223",
		CoreType:  "xray",
		Enabled:   true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	seenBefore := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateNodeAppliedStatus(s.ctx, node.ID, seenBefore, "25.5.0", "hash-before", "struct-before", "old-err"))
	s.Require().NoError(s.store.UpdateNodeAgentRuntimeStatus(s.ctx, node.ID, NodeRuntimeStatus{
		LastSeenAt:         seenBefore,
		LastCoreVersion:    "25.5.0",
		ObservedConfigHash: "obs-before",
		CoreRunning:        true,
	}))

	// 1. Constraint violation (duplicate name) rolls back ALL columns inside the single transaction.
	bad := *node
	bad.Name = other.Name
	bad.CoreType = "haproxy"
	bad.CoreConfigJSON = "{}"
	bad.ConfigMode = "managed"
	_, err := s.store.PersistNodeCoreSwitch(s.ctx, &bad, NodeRuntimeStatus{
		LastSeenAt:         seenBefore.Add(time.Minute),
		LastCoreVersion:    "3.0.9",
		ObservedConfigHash: "",
		CoreRunning:        false,
	})
	s.Require().ErrorIs(err, ErrConflict)

	afterFail, err := s.store.GetNodeByID(s.ctx, node.ID)
	s.Require().NoError(err)
	s.Equal("switch-tx-main", afterFail.Name)
	s.Equal("xray", afterFail.CoreType)
	s.Equal("hash-before", afterFail.LastConfigHash)
	s.Equal("struct-before", afterFail.LastStructuralHash)
	s.Equal("obs-before", afterFail.ObservedConfigHash)
	s.Equal("old-err", afterFail.LastError)
	s.True(afterFail.CoreRunning)

	// 2. Valid PersistNodeCoreSwitch commits spec, clears applied hashes, and persists runtime status atomically.
	okNode := *node
	okNode.CoreType = "haproxy"
	okNode.CoreConfigJSON = "{}"
	okNode.ConfigMode = "managed"
	seenAfter := seenBefore.Add(2 * time.Minute)
	persisted, err := s.store.PersistNodeCoreSwitch(s.ctx, &okNode, NodeRuntimeStatus{
		LastSeenAt:         seenAfter,
		LastCoreVersion:    "3.0.9",
		ObservedConfigHash: "",
		InstalledCoresJSON: `[{"type":"haproxy","available":true,"version":"3.0.9"}]`,
		HasInstalledCores:  true,
		CoreRunning:        false,
	})
	s.Require().NoError(err)
	s.Equal("haproxy", persisted.CoreType)
	s.Empty(persisted.LastConfigHash)
	s.Empty(persisted.LastStructuralHash)
	s.Empty(persisted.ObservedConfigHash)
	s.Empty(persisted.LastError)
	s.Equal("3.0.9", persisted.LastCoreVersion)
	s.False(persisted.CoreRunning)
}

func TestMapDBErrorAndSchemaVersionGuards(t *testing.T) {
	t.Parallel()

	require.NoError(t, mapDBError("op", nil))
	require.NoError(t, mapDeleteDBError("op", nil))
	require.ErrorIs(t, mapDBError("op", pgx.ErrNoRows), ErrNotFound)

	for _, tc := range []struct {
		code string
		want error
	}{
		{"23505", ErrConflict},
		{"23502", ErrInvalidInput},
		{"23503", ErrInvalidInput},
		{"23514", ErrInvalidInput},
		{"22P02", ErrInvalidInput},
	} {
		err := mapDBError("op", &pgconn.PgError{Code: tc.code})
		require.ErrorIs(t, err, tc.want, "SQLSTATE %s", tc.code)
	}

	require.ErrorIs(t, mapDeleteDBError("delete op", &pgconn.PgError{Code: "23503"}), ErrConflict)
	require.ErrorIs(t, mapDeleteDBError("delete op", &pgconn.PgError{Code: "23505"}), ErrConflict)
	require.ErrorIs(t, mapDeleteDBError("delete op", &pgconn.PgError{Code: "23514"}), ErrInvalidInput)

	sentinel := errors.New("driver failure")
	require.ErrorIs(t, mapDBError("op", sentinel), sentinel)

	var nilStore *Store
	_, err := nilStore.SchemaVersion(context.Background())
	require.Error(t, err)
	_, err = (&Store{}).SchemaVersion(context.Background())
	require.Error(t, err)
}
