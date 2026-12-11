package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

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

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "data", "test.db")
	s, err := Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// StoreSuite exercises Store repository operations against a fresh per-test
// file-backed WAL SQLite database created under t.TempDir().
type StoreSuite struct {
	suite.Suite
	ctx     context.Context
	baseDir string
	dbPath  string
	store   *Store
}

func (s *StoreSuite) SetupTest() {
	s.ctx = context.Background()
	s.baseDir = s.T().TempDir()
	s.dbPath = filepath.Join(s.baseDir, "live", "waygate.db")
	st, err := Open(s.dbPath)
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

func TestOpenFilePermissionsPragmasAndSymlinkRefusal(t *testing.T) {
	base := t.TempDir()
	nestedDir := filepath.Join(base, "state", "db")
	dbPath := filepath.Join(nestedDir, "waygate.db")

	s, err := Open(dbPath)
	require.NoError(t, err)

	// Verify parent directories created with 0700.
	for _, dir := range []string{filepath.Join(base, "state"), nestedDir} {
		fi, err := os.Lstat(dir)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o700), fi.Mode().Perm())
	}

	// Verify DB file created with 0600.
	fi, err := os.Lstat(dbPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	// Verify WAL, foreign_keys, busy_timeout, synchronous PRAGMAs.
	var journalMode string
	require.NoError(t, s.db.QueryRow("PRAGMA journal_mode;").Scan(&journalMode))
	require.Equal(t, "wal", journalMode)

	var fk int
	require.NoError(t, s.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk))
	require.Equal(t, 1, fk)

	var busyTimeout int
	require.NoError(t, s.db.QueryRow("PRAGMA busy_timeout;").Scan(&busyTimeout))
	require.Equal(t, 5000, busyTimeout)

	require.NoError(t, s.Ping(context.Background()))
	require.NoError(t, s.Close())

	// Refuse symlink as DB path.
	realTarget := filepath.Join(base, "real.db")
	require.NoError(t, os.WriteFile(realTarget, nil, 0o600))
	linkDB := filepath.Join(base, "link.db")
	require.NoError(t, os.Symlink(realTarget, linkDB))
	_, err = Open(linkDB)
	require.ErrorIs(t, err, ErrSymlinkRejected)

	// Refuse symlink as parent directory.
	realDir := filepath.Join(base, "realdir")
	require.NoError(t, os.Mkdir(realDir, 0o700))
	linkDir := filepath.Join(base, "linkdir")
	require.NoError(t, os.Symlink(realDir, linkDir))
	_, err = Open(filepath.Join(linkDir, "waygate.db"))
	require.ErrorIs(t, err, ErrSymlinkRejected)
	_, err = Open(filepath.Join(linkDir, "sub", "waygate.db"))
	require.ErrorIs(t, err, ErrSymlinkRejected)

	// Refuse symlink on -wal sidecar file.
	walTestDir := filepath.Join(base, "walcheck")
	require.NoError(t, os.Mkdir(walTestDir, 0o700))
	walDBPath := filepath.Join(walTestDir, "waygate.db")
	require.NoError(t, os.Symlink(realTarget, walDBPath+"-wal"))
	_, err = Open(walDBPath)
	require.ErrorIs(t, err, ErrSymlinkRejected)

	// Refuse empty path, NUL byte, and directory target.
	_, err = Open("")
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = Open("bad\x00path.db")
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = Open(realDir)
	require.Error(t, err)

	// Refuse pre-existing leaf secret directory with mode looser than 0700.
	for _, badMode := range []os.FileMode{0o750, 0o755, 0o777} {
		looseDir := filepath.Join(base, fmt.Sprintf("loose-%04o", badMode))
		require.NoError(t, os.Mkdir(looseDir, 0o700))
		require.NoError(t, os.Chmod(looseDir, badMode))
		_, err = Open(filepath.Join(looseDir, "waygate.db"))
		require.ErrorIs(t, err, ErrInsecurePermissions)
	}

	// Verify WAL/SHM sidecar files (when active) have 0600 permissions and hardenExistingRegularFile rejects symlink ancestors.
	walPermDir := filepath.Join(base, "walperms")
	walPermDB := filepath.Join(walPermDir, "waygate.db")
	ws, err := Open(walPermDB)
	require.NoError(t, err)
	require.NoError(t, ws.CreateAdmin(context.Background(), &Admin{Username: "walcheck", PasswordHash: "argon2id$test"}))
	for _, sidecar := range []string{walPermDB, walPermDB + "-wal", walPermDB + "-shm"} {
		if sfi, serr := os.Lstat(sidecar); serr == nil {
			require.Equal(t, os.FileMode(0o600), sfi.Mode().Perm(), "sidecar %s", filepath.Base(sidecar))
		}
	}
	require.NoError(t, ws.Close())

	// hardenExistingRegularFile must reject paths traversing a symlink ancestor.
	err = hardenExistingRegularFile(filepath.Join(linkDir, "real.db"), false)
	require.ErrorIs(t, err, ErrSymlinkRejected)
}

func TestMigrationsSchemaAllTablesAndReopenIdempotency(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "db", "reopen.db")

	s1, err := Open(dbPath)
	require.NoError(t, err)

	ver, err := s1.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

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
		"ip_rotations",
		"audit_log",
		"subscription_mirrors",
		"acme_accounts",
	}

	existing := make(map[string]bool)
	rows, err := s1.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	require.NoError(t, err)
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		existing[name] = true
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())

	for _, tbl := range expectedTables {
		assert.True(t, existing[tbl], "missing expected table %q", tbl)
	}
	for _, removedTbl := range []string{"egress_slots", "upstreams", "upstream_history"} {
		assert.False(t, existing[removedTbl], "legacy table %q should not exist", removedTbl)
	}

	// Verify active indexes exist and legacy indexes are absent.
	for _, idxName := range []string{
		"idx_sessions_admin_id",
		"idx_sessions_expires_at",
		"idx_nodes_ip_provider_id",
		"idx_nodes_dns_provider_id",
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
		"idx_ip_rotations_node_state",
		"idx_ip_rotations_created_at",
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
	} {
		var idxCount int
		require.NoError(t, s1.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idxName).Scan(&idxCount))
		require.Equal(t, 1, idxCount, "index %s missing", idxName)
	}
	for _, removedIdx := range []string{
		"idx_nodes_role_enabled",
		"idx_subscriptions_assigned_slot",
		"idx_chains_legacy_slot",
	} {
		var idxCount int
		require.NoError(t, s1.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, removedIdx).Scan(&idxCount))
		require.Equal(t, 0, idxCount, "legacy index %s should not exist", removedIdx)
	}

	// Verify WAL journal mode is active.
	var journalMode string
	require.NoError(t, s1.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode))
	require.Equal(t, "wal", strings.ToLower(journalMode))

	// Insert a record, close, reopen, verify idempotency and persistence.
	admin := &Admin{Username: "operator", PasswordHash: "argon2id$test-hash-value"}
	require.NoError(t, s1.CreateAdmin(ctx, admin))
	require.Equal(t, int64(-1), admin.TOTPLastStep)
	require.NoError(t, s1.Close())

	s2, err := Open(dbPath)
	require.NoError(t, err)
	gotVer, err := s2.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, gotVer)
	gotAdmin, err := s2.GetAdminByUsername(ctx, "operator")
	require.NoError(t, err)
	require.Equal(t, admin.ID, gotAdmin.ID)
	require.Equal(t, int64(-1), gotAdmin.TOTPLastStep)

	// Simulate a future migration version and ensure Open fails closed.
	_, err = s2.db.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(999, ?)`, formatTime(nowUTC()))
	require.NoError(t, err)
	require.NoError(t, s2.Close())

	_, err = Open(dbPath)
	require.Error(t, err)
}

func (s *StoreSuite) TestBackupAtomicVacuumIntoAndSecurity() {
	u := &User{
		Username:    "alice",
		DisplayName: "Alice Example",
		Status:      "active",
	}
	sub := &Subscription{
		Name:      "default",
		XrayEmail: "alice/default",
		VLESSUUID: testUUID(s.T()),
		SubToken:  testHex(s.T(), 16),
		Status:    "active",
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, u, sub))

	backupDir := filepath.Join(s.baseDir, "backups", "daily")
	backupPath := filepath.Join(backupDir, "waygate-snap.db")
	s.Require().NoError(s.store.Backup(s.ctx, backupPath))

	// Verify backup directory is 0700 and backup file is 0600.
	dirInfo, err := os.Lstat(backupDir)
	s.Require().NoError(err)
	s.Equal(os.FileMode(0o700), dirInfo.Mode().Perm())

	fileInfo, err := os.Lstat(backupPath)
	s.Require().NoError(err)
	s.Equal(os.FileMode(0o600), fileInfo.Mode().Perm())

	// Open the backup snapshot independently and verify data integrity.
	snap, err := Open(backupPath)
	s.Require().NoError(err)
	gotSub, err := snap.GetSubscriptionByXrayEmail(s.ctx, "alice/default")
	s.Require().NoError(err)
	s.Equal(sub.VLESSUUID, gotSub.VLESSUUID)
	s.Equal("Alice Example", gotSub.UserDisplayName)
	s.Require().NoError(snap.Close())

	// Overwrite existing backup atomically after modifying live DB.
	s.Require().NoError(s.store.AddSubscriptionTraffic(s.ctx, sub.ID, 4096))
	s.Require().NoError(s.store.Backup(s.ctx, backupPath))
	snap2, err := Open(backupPath)
	s.Require().NoError(err)
	gotSub2, err := snap2.GetSubscriptionByXrayEmail(s.ctx, "alice/default")
	s.Require().NoError(err)
	s.Equal(int64(4096), gotSub2.TrafficUsedBytes)
	s.Require().NoError(snap2.Close())

	// Refuse backup to live DB path or in-memory SQLite targets.
	s.Require().ErrorIs(s.store.Backup(s.ctx, s.dbPath), ErrInvalidInput)
	for _, memDest := range []string{":memory:", "file::memory:?cache=shared", "snap.db?mode=memory"} {
		s.Require().ErrorIs(s.store.Backup(s.ctx, memDest), ErrInvalidInput)
	}

	// Refuse backup to symlink file or symlink directory.
	target := filepath.Join(s.baseDir, "victim.db")
	s.Require().NoError(os.WriteFile(target, []byte("keep"), 0o600))
	symFile := filepath.Join(s.baseDir, "sym-backup.db")
	s.Require().NoError(os.Symlink(target, symFile))
	s.Require().ErrorIs(s.store.Backup(s.ctx, symFile), ErrSymlinkRejected)

	symDir := filepath.Join(s.baseDir, "sym-dir")
	s.Require().NoError(os.Symlink(backupDir, symDir))
	s.Require().ErrorIs(s.store.Backup(s.ctx, filepath.Join(symDir, "out.db")), ErrSymlinkRejected)

	// Refuse backup into pre-existing 0755 leaf directory.
	looseBackupDir := filepath.Join(s.baseDir, "loose-backup")
	s.Require().NoError(os.Mkdir(looseBackupDir, 0o700))
	s.Require().NoError(os.Chmod(looseBackupDir, 0o755))
	s.Require().ErrorIs(s.store.Backup(s.ctx, filepath.Join(looseBackupDir, "out.db")), ErrInsecurePermissions)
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

	newSeen := baseTime.Add(5 * time.Minute)
	s.Require().NoError(s.store.TouchSession(s.ctx, activeSess.ID, newSeen))
	gotSess, err = s.store.GetSessionByTokenHash(s.ctx, activeSess.TokenHash)
	s.Require().NoError(err)
	s.True(gotSess.LastSeenAt.Equal(newSeen))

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

	// Providers & IP rotations.
	prov := &Provider{
		Name:      "cf-dns",
		Kind:      "cloudflare",
		ConfigEnc: "v1:opaque-provider-config",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, prov))
	s.Equal("dns", prov.Category)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-cat", Kind: "custom-vm", Category: "invalid"}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-len", Kind: "x"}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.CreateProvider(s.ctx, &Provider{Name: "bad-fmt", Kind: "Bad_Kind"}), ErrInvalidInput)
	pluginProv := &Provider{
		Name:      "plugin-vm",
		Kind:      "example-vm",
		Category:  "vm",
		ConfigEnc: "v1:opaque-plugin-config",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, pluginProv))
	gotPlugin, err := s.store.GetProviderByID(s.ctx, pluginProv.ID)
	s.Require().NoError(err)
	s.Equal("vm", gotPlugin.Category)
	s.Equal("example-vm", gotPlugin.Kind)
	prov.ConfigEnc = "v1:opaque-provider-config-v2"
	s.Require().NoError(s.store.UpdateProvider(s.ctx, prov))

	rot := &IPRotation{
		NodeID:       node.ID,
		ProviderID:   &prov.ID,
		State:        "planned",
		OldIPv4:      "198.51.100.20",
		NewIPv4:      "198.51.100.21",
		PlanJSON:     `{"step":"gate"}`,
		RollbackJSON: `{"old_ipv4":"198.51.100.20"}`,
	}
	s.Require().NoError(s.store.CreateIPRotation(s.ctx, rot))
	rot.State = "completed"
	s.Require().NoError(s.store.UpdateIPRotation(s.ctx, rot))
	gotRot, err := s.store.GetIPRotationByID(s.ctx, rot.ID)
	s.Require().NoError(err)
	s.Equal("completed", gotRot.State)
	s.Equal("198.51.100.21", gotRot.NewIPv4)

	rots, err := s.store.ListIPRotations(s.ctx, &node.ID, 10)
	s.Require().NoError(err)
	s.Len(rots, 1)

	// Audit log.
	s.Require().NoError(s.store.AppendAuditLog(s.ctx, &AuditLog{
		Actor:      "admin",
		Action:     "ip.rotate",
		TargetKind: "node",
		TargetID:   "exit-ops",
		MetaJSON:   `{"new_ipv4":"198.51.100.21"}`,
	}))
	audits, err := s.store.ListAuditLogs(s.ctx, AuditLogFilter{Actor: "admin", TargetKind: "node", Limit: 10})
	s.Require().NoError(err)
	s.Require().Len(audits, 1)
	s.Equal("ip.rotate", audits[0].Action)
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

	// Non-existent node ID fails closed with ErrNotFound.
	s.Require().ErrorIs(s.store.UpdateNodeLastError(s.ctx, 99999, "err"), ErrNotFound)
	s.Require().ErrorIs(s.store.UpdateNodeRuntimeStatus(s.ctx, 99999, seenAt, "25.2.0", "h"), ErrNotFound)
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

	// Verify SQLite query planner uses idx_ip_checks_node_ip_family_time for GetLatestIPChecks.
	rows, err := s.store.db.QueryContext(s.ctx, `
		EXPLAIN QUERY PLAN
		SELECT c.id, c.node_id, c.ip, c.family, c.port, c.ok, c.rtt_ms, c.detail, c.checked_at
		FROM (
			SELECT DISTINCT ip, family FROM ip_checks WHERE node_id = ?
		) AS keys
		JOIN ip_checks AS c
		  ON c.id = (
			SELECT ic.id FROM ip_checks AS ic
			WHERE ic.node_id = ? AND ic.ip = keys.ip AND ic.family = keys.family
			ORDER BY ic.checked_at DESC, ic.id DESC
			LIMIT 1
		  )
		ORDER BY c.family ASC, c.ip ASC`, n1.ID, n1.ID)
	s.Require().NoError(err)
	var planLines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		s.Require().NoError(rows.Scan(&id, &parent, &notused, &detail))
		planLines = append(planLines, detail)
	}
	s.Require().NoError(rows.Err())
	s.Require().NoError(rows.Close())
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

func TestWALReadOnlyPoolAndConcurrentSubscriptionReads(t *testing.T) {
	ctx := context.Background()

	// File-backed WAL store opens a dedicated read-only connection pool.
	dbPath := filepath.Join(t.TempDir(), "walpool", "waygate.db")
	s, err := Open(dbPath)
	require.NoError(t, err)
	closed := false
	defer func() {
		if !closed {
			_ = s.Close()
		}
	}()

	require.NotNil(t, s.readDB)
	require.NotSame(t, s.db, s.readDB)
	require.Same(t, s.readDB, s.reader())

	// Attempting any write on readDB must fail closed (mode=ro + query_only=ON).
	_, err = s.readDB.ExecContext(ctx, `INSERT INTO audit_log(actor, action, target_kind, target_id, meta_json, created_at) VALUES('x','y','','','{}','2026-01-01T00:00:00.000000000Z')`)
	require.Error(t, err)

	// Seed records through writer and confirm immediate WAL read-after-write visibility through readDB.
	node := &Node{Name: "node-wal", AgentAddr: "10.250.0.70:9223", PublicIPv4: "198.51.100.70", Enabled: true}
	require.NoError(t, s.CreateNode(ctx, node))
	user := &User{Username: "subreader", Status: "active"}
	sub := &Subscription{Name: "default", XrayEmail: "subreader/default", VLESSUUID: testUUID(t), SubToken: testHex(t, 16), Status: "active"}
	require.NoError(t, s.CreateUserWithSubscription(ctx, user, sub))
	require.NoError(t, s.InsertMetricSample(ctx, &MetricSample{NodeID: node.ID, TS: 3000, CPUPct: 15, XrayUp: true}))
	require.NoError(t, s.InsertIPCheck(ctx, &IPCheck{NodeID: node.ID, IP: "198.51.100.70", Family: "ipv4", Port: 443, OK: true, RTTMs: 10}))

	// Stress concurrent reads through readDB alongside concurrent writes on db under -race.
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

	// Close must cleanly close both readDB and db.
	closed = true
	require.NoError(t, s.Close())
	require.Error(t, s.Ping(ctx))
	require.Error(t, s.readDB.PingContext(ctx))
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
	_, err = s.store.db.ExecContext(s.ctx, `UPDATE nodes SET config_mode = 'yaml' WHERE id = ?`, haNode.ID)
	s.Require().Error(err)
}

func (s *StoreSuite) TestNodeProviderBindingsCRUDAndValidation() {
	vmProv1 := &Provider{
		Name:      "hetzner-vm-1",
		Kind:      "hetzner",
		Category:  "vm",
		ConfigEnc: "v1:opaque-vm-1",
	}
	vmProv2 := &Provider{
		Name:      "hetzner-vm-2",
		Kind:      "hetzner",
		Category:  "vm",
		ConfigEnc: "v1:opaque-vm-2",
	}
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
	s.Require().NoError(s.store.CreateProvider(s.ctx, vmProv1))
	s.Require().NoError(s.store.CreateProvider(s.ctx, vmProv2))
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv1))
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv2))

	// 1. CreateNode without provider bindings defaults metadata to "{}" and IDs to nil.
	unbound := &Node{
		Name:         "node-unbound",
		AgentAddr:    "10.250.0.20:9223",
		PublicIPv4:   "198.51.100.20",
		PublicDomain: "unbound.example.com",
		Enabled:      true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, unbound))
	s.Nil(unbound.IPProviderID)
	s.Nil(unbound.DNSProviderID)
	s.Equal("{}", unbound.IPProviderMetaJSON)
	s.Equal("{}", unbound.DNSProviderMetaJSON)

	gotUnbound, err := s.store.GetNodeByID(s.ctx, unbound.ID)
	s.Require().NoError(err)
	s.Nil(gotUnbound.IPProviderID)
	s.Nil(gotUnbound.DNSProviderID)
	s.Equal("{}", gotUnbound.IPProviderMetaJSON)
	s.Equal("{}", gotUnbound.DNSProviderMetaJSON)

	byNameUnbound, err := s.store.GetNodeByName(s.ctx, "node-unbound")
	s.Require().NoError(err)
	s.Nil(byNameUnbound.IPProviderID)
	s.Nil(byNameUnbound.DNSProviderID)
	s.Equal("{}", byNameUnbound.IPProviderMetaJSON)
	s.Equal("{}", byNameUnbound.DNSProviderMetaJSON)

	// 2. CreateNode with valid vm and dns bindings + JSON object metadata.
	bound := &Node{
		Name:                "node-bound",
		AgentAddr:           "10.250.0.21:9223",
		PublicIPv4:          "198.51.100.21",
		PublicDomain:        "bound.example.com",
		IPProviderID:        &vmProv1.ID,
		IPProviderMetaJSON:  `  {"server_id":"101","location":"fsn1"}  `,
		DNSProviderID:       &dnsProv1.ID,
		DNSProviderMetaJSON: `{"zone_id":"zone-1","record":"bound.example.com"}`,
		Enabled:             true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, bound))
	s.JSONEq(`{"server_id":"101","location":"fsn1"}`, bound.IPProviderMetaJSON)
	s.Equal(byte('{'), bound.IPProviderMetaJSON[0])
	s.Equal(byte('}'), bound.IPProviderMetaJSON[len(bound.IPProviderMetaJSON)-1])

	gotBound, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(gotBound.IPProviderID)
	s.Equal(vmProv1.ID, *gotBound.IPProviderID)
	s.JSONEq(`{"server_id":"101","location":"fsn1"}`, gotBound.IPProviderMetaJSON)
	s.Require().NotNil(gotBound.DNSProviderID)
	s.Equal(dnsProv1.ID, *gotBound.DNSProviderID)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, gotBound.DNSProviderMetaJSON)

	byNameBound, err := s.store.GetNodeByName(s.ctx, "node-bound")
	s.Require().NoError(err)
	s.Require().NotNil(byNameBound.IPProviderID)
	s.Equal(vmProv1.ID, *byNameBound.IPProviderID)
	s.Require().NotNil(byNameBound.DNSProviderID)
	s.Equal(dnsProv1.ID, *byNameBound.DNSProviderID)

	listed, err := s.store.ListNodes(s.ctx, NodeFilter{})
	s.Require().NoError(err)
	s.Require().Len(listed, 2)
	s.Equal("node-bound", listed[0].Name)
	s.Require().NotNil(listed[0].IPProviderID)
	s.Equal(vmProv1.ID, *listed[0].IPProviderID)
	s.Require().NotNil(listed[0].DNSProviderID)
	s.Equal(dnsProv1.ID, *listed[0].DNSProviderID)
	s.JSONEq(`{"server_id":"101","location":"fsn1"}`, listed[0].IPProviderMetaJSON)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, listed[0].DNSProviderMetaJSON)
	s.Equal("node-unbound", listed[1].Name)
	s.Nil(listed[1].IPProviderID)
	s.Nil(listed[1].DNSProviderID)
	s.Equal("{}", listed[1].IPProviderMetaJSON)
	s.Equal("{}", listed[1].DNSProviderMetaJSON)

	// 3. Targeted updates preserve provider bindings & metadata.
	s.Require().NoError(s.store.UpdateNodeStatus(s.ctx, bound.ID, time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC), "25.4.0", "hash-1", ""))
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, bound.ID, time.Date(2026, 11, 10, 1, 0, 0, 0, time.UTC), "25.4.1", "hash-2"))
	s.Require().NoError(s.store.UpdateNodeLastError(s.ctx, bound.ID, "transient err"))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, bound.ID, "203.0.113.21", "2001:db8::21"))

	afterTargeted, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(afterTargeted.IPProviderID)
	s.Equal(vmProv1.ID, *afterTargeted.IPProviderID)
	s.JSONEq(`{"server_id":"101","location":"fsn1"}`, afterTargeted.IPProviderMetaJSON)
	s.Require().NotNil(afterTargeted.DNSProviderID)
	s.Equal(dnsProv1.ID, *afterTargeted.DNSProviderID)
	s.JSONEq(`{"zone_id":"zone-1","record":"bound.example.com"}`, afterTargeted.DNSProviderMetaJSON)

	// 4. UpdateNode swaps bindings & metadata, then clears bindings back to nil + "{}".
	afterTargeted.IPProviderID = &vmProv2.ID
	afterTargeted.IPProviderMetaJSON = `{"server_id":"202","primary_ip_id":"999"}`
	afterTargeted.DNSProviderID = &dnsProv2.ID
	afterTargeted.DNSProviderMetaJSON = `{"record":"edge.example.com"}`
	s.Require().NoError(s.store.UpdateNode(s.ctx, afterTargeted))

	afterSwap, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Require().NotNil(afterSwap.IPProviderID)
	s.Equal(vmProv2.ID, *afterSwap.IPProviderID)
	s.JSONEq(`{"server_id":"202","primary_ip_id":"999"}`, afterSwap.IPProviderMetaJSON)
	s.Require().NotNil(afterSwap.DNSProviderID)
	s.Equal(dnsProv2.ID, *afterSwap.DNSProviderID)
	s.JSONEq(`{"record":"edge.example.com"}`, afterSwap.DNSProviderMetaJSON)

	// Clear bindings via UpdateNode.
	cleared := *afterSwap
	cleared.IPProviderID = nil
	cleared.IPProviderMetaJSON = ""
	cleared.DNSProviderID = nil
	cleared.DNSProviderMetaJSON = "   "
	s.Require().NoError(s.store.UpdateNode(s.ctx, &cleared))
	s.Equal("{}", cleared.IPProviderMetaJSON)
	s.Equal("{}", cleared.DNSProviderMetaJSON)

	afterClear, err := s.store.GetNodeByID(s.ctx, bound.ID)
	s.Require().NoError(err)
	s.Nil(afterClear.IPProviderID)
	s.Nil(afterClear.DNSProviderID)
	s.Equal("{}", afterClear.IPProviderMetaJSON)
	s.Equal("{}", afterClear.DNSProviderMetaJSON)

	// 5. Validation rejections (ErrInvalidInput) on CreateNode and UpdateNode.
	zeroID := int64(0)
	negID := int64(-5)
	missingID := int64(999999)

	badCreateCases := []struct {
		name string
		mut  func(*Node)
	}{
		{"ip_provider_id zero", func(n *Node) { n.IPProviderID = &zeroID }},
		{"ip_provider_id negative", func(n *Node) { n.IPProviderID = &negID }},
		{"ip_provider_id missing", func(n *Node) { n.IPProviderID = &missingID }},
		{"ip_provider_id wrong category", func(n *Node) { n.IPProviderID = &dnsProv1.ID }},
		{"dns_provider_id zero", func(n *Node) { n.DNSProviderID = &zeroID }},
		{"dns_provider_id negative", func(n *Node) { n.DNSProviderID = &negID }},
		{"dns_provider_id missing", func(n *Node) { n.DNSProviderID = &missingID }},
		{"dns_provider_id wrong category", func(n *Node) { n.DNSProviderID = &vmProv1.ID }},
		{"ip_meta malformed", func(n *Node) { n.IPProviderMetaJSON = "{" }},
		{"ip_meta array", func(n *Node) { n.IPProviderMetaJSON = "[]" }},
		{"ip_meta null", func(n *Node) { n.IPProviderMetaJSON = "null" }},
		{"ip_meta number", func(n *Node) { n.IPProviderMetaJSON = "123" }},
		{"ip_meta string", func(n *Node) { n.IPProviderMetaJSON = `"str"` }},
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

	// 6. DeleteProvider on bound providers sets node FKs to NULL while preserving row & metadata.
	rebound := *afterClear
	rebound.IPProviderID = &vmProv1.ID
	rebound.IPProviderMetaJSON = `{"server_id":"303"}`
	rebound.DNSProviderID = &dnsProv1.ID
	rebound.DNSProviderMetaJSON = `{"record":"keep.example.com"}`
	s.Require().NoError(s.store.UpdateNode(s.ctx, &rebound))

	s.Require().NoError(s.store.DeleteProvider(s.ctx, vmProv1.ID))
	afterVMDelete, err := s.store.GetNodeByID(s.ctx, rebound.ID)
	s.Require().NoError(err)
	s.Nil(afterVMDelete.IPProviderID)
	s.JSONEq(`{"server_id":"303"}`, afterVMDelete.IPProviderMetaJSON)
	s.Require().NotNil(afterVMDelete.DNSProviderID)
	s.Equal(dnsProv1.ID, *afterVMDelete.DNSProviderID)

	s.Require().NoError(s.store.DeleteProvider(s.ctx, dnsProv1.ID))
	afterDNSDelete, err := s.store.GetNodeByID(s.ctx, rebound.ID)
	s.Require().NoError(err)
	s.Nil(afterDNSDelete.IPProviderID)
	s.Nil(afterDNSDelete.DNSProviderID)
	s.JSONEq(`{"server_id":"303"}`, afterDNSDelete.IPProviderMetaJSON)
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

	// 3. SQLite-level failure during session INSERT (UNIQUE token_hash collision with adminB)
	// MUST roll back BOTH the password UPDATE and the DELETE FROM sessions!
	collidingSess := &Session{
		AdminID:    adminA.ID,
		TokenHash:  sessB.TokenHash, // collides with adminB's active session inside SQLite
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

func TestOpenRejectsInMemoryDatabases(t *testing.T) {
	base := t.TempDir()
	cases := []string{
		":memory:",
		":MEMORY:",
		" :memory: ",
		"file::memory:",
		"file::memory:?cache=shared",
		"FILE::MEMORY:?cache=shared",
		"file:///:memory:",
		"file:/:memory:",
		"foo.db?mode=memory",
		"foo.db?cache=shared&mode=memory",
		"foo.db?MODE=MEMORY",
		"file:memdb1?mode=memory&cache=shared",
		"foo.db?mode=%6demory",
		"file:%3Amemory%3A",
		filepath.Join(base, "data", "foo.db?mode=memory"),
	}
	for _, tc := range cases {
		_, err := Open(tc)
		require.ErrorIs(t, err, ErrInvalidInput, "Open(%q)", tc)
	}
	_, err := os.Stat(filepath.Join(base, "data"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestEmbeddedSQLMigrationsDiscoveryOrderingAndValidation(t *testing.T) {
	ctx := context.Background()

	// Verify embedded migrations are discovered in strict ascending order.
	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	wantFiles := []struct {
		version int
		name    string
	}{
		{1, "0001_init.sql"},
		{2, "0002_node_transit_transport.sql"},
		{3, "0003_node_multicore.sql"},
		{4, "0004_chain_transit_prefer.sql"},
		{5, "0005_agent_first_nodes.sql"},
		{6, "0006_reverse_tunnel_enrollment.sql"},
		{7, "0007_subscription_mirrors.sql"},
		{8, "0008_mirrors_acme_autodns.sql"},
		{9, "0009_mirrors_sni_mux_modes.sql"},
		{10, "0010_provider_connection_status.sql"},
		{11, "0011_mirrors_dns_zone.sql"},
		{12, "0012_remove_agent_sni_mux.sql"},
		{13, "0013_join_token_presets.sql"},
		{14, "0014_node_traffic_baselines.sql"},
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
	require.Equal(t, 14, ver)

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

func TestMigration0002UpgradeFromV1(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "v1db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "waygate.db")

	// Bootstrap a genuine v1 database using only 0001_init.sql.
	initSQL, err := fs.ReadFile(migrationsFS, "migrations/0001_init.sql")
	require.NoError(t, err)

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(initSQL))
	require.NoError(t, err)
	now := formatTime(nowUTC())
	_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?)`, now)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(name, agent_addr, public_ipv4, client_transport, created_at, updated_at)
		VALUES('legacy-node', '10.250.0.50:9223', '198.51.100.50', 'vision', ?, ?)`, now, now)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	// Opening via store.Open must upgrade v1 -> v2 -> v3 -> v4 cleanly and backfill defaults.
	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

	legacy, err := st.GetNodeByName(ctx, "legacy-node")
	require.NoError(t, err)
	require.Equal(t, "vision", legacy.ClientTransport)
	require.Equal(t, "xhttp", legacy.TransitTransport)
	require.Equal(t, "xray", legacy.CoreType)
	require.Equal(t, "{}", legacy.CoreConfigJSON)
	require.Equal(t, "managed", legacy.ConfigMode)

	// DB-level CHECK constraint rejects invalid transit_transport even on direct SQL writes.
	_, err = st.db.ExecContext(ctx, `UPDATE nodes SET transit_transport = 'grpc' WHERE id = ?`, legacy.ID)
	require.Error(t, err)

	// Store update to "vision" persists cleanly and survives reopen.
	legacy.TransitTransport = "vision"
	require.NoError(t, st.UpdateNode(ctx, legacy))
	require.NoError(t, st.Close())

	st2, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st2.Close() }()
	ver2, err := st2.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver2)
	reloaded, err := st2.GetNodeByName(ctx, "legacy-node")
	require.NoError(t, err)
	require.Equal(t, "vision", reloaded.TransitTransport)
}

func TestMigration0003UpgradeFromV2(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "v2db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "waygate.db")

	// Bootstrap a genuine v2 database using only 0001_init.sql + 0002_node_transit_transport.sql.
	initSQL, err := fs.ReadFile(migrationsFS, "migrations/0001_init.sql")
	require.NoError(t, err)
	mig2SQL, err := fs.ReadFile(migrationsFS, "migrations/0002_node_transit_transport.sql")
	require.NoError(t, err)

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(initSQL))
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(mig2SQL))
	require.NoError(t, err)
	now := formatTime(nowUTC())
	_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?), (2, ?)`, now, now)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(name, agent_addr, public_ipv4, client_transport, transit_transport, last_xray_version, created_at, updated_at)
		VALUES
			('v2-with-ver', '10.250.0.51:9223', '198.51.100.51', 'vision', 'vision', '25.3.6', ?, ?),
			('v2-no-ver', '10.250.0.52:9223', '198.51.100.52', 'xhttp', 'xhttp', '', ?, ?)`,
		now, now, now, now)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	// Opening via store.Open must upgrade v2 -> v3 -> v4 cleanly, apply defaults, and backfill last_core_version.
	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

	withVer, err := st.GetNodeByName(ctx, "v2-with-ver")
	require.NoError(t, err)
	require.Equal(t, "xray", withVer.CoreType)
	require.Equal(t, "{}", withVer.CoreConfigJSON)
	require.Equal(t, "managed", withVer.ConfigMode)
	require.Empty(t, withVer.ConfigTemplateEnc)
	require.Equal(t, "25.3.6", withVer.LastXrayVersion)
	require.Equal(t, "25.3.6", withVer.LastCoreVersion)
	require.Equal(t, "vision", withVer.TransitTransport)

	noVer, err := st.GetNodeByName(ctx, "v2-no-ver")
	require.NoError(t, err)
	require.Equal(t, "xray", noVer.CoreType)
	require.Equal(t, "{}", noVer.CoreConfigJSON)
	require.Equal(t, "managed", noVer.ConfigMode)
	require.Empty(t, noVer.ConfigTemplateEnc)
	require.Empty(t, noVer.LastXrayVersion)
	require.Empty(t, noVer.LastCoreVersion)

	// DB-level CHECK constraint rejects invalid config_mode even on direct SQL writes.
	for _, badMode := range []string{"custom", "MANAGED", " managed ", ""} {
		_, err = st.db.ExecContext(ctx, `UPDATE nodes SET config_mode = ? WHERE id = ?`, badMode, withVer.ID)
		require.Error(t, err, "config_mode=%q should fail CHECK constraint", badMode)
	}

	// Updating to haproxy + template mode persists cleanly across reopen.
	withVer.CoreType = "haproxy"
	withVer.ConfigMode = "template"
	withVer.CoreConfigJSON = `{"bind_ipv4":true,"default_listen_port":443}`
	withVer.ConfigTemplateEnc = "v1:opaque-template-cipher"
	withVer.LastCoreVersion = "3.0.8"
	withVer.LastXrayVersion = "3.0.8"
	require.NoError(t, st.UpdateNode(ctx, withVer))
	require.NoError(t, st.Close())

	st2, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st2.Close() }()
	ver2, err := st2.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver2)

	reloaded, err := st2.GetNodeByName(ctx, "v2-with-ver")
	require.NoError(t, err)
	require.Equal(t, "haproxy", reloaded.CoreType)
	require.Equal(t, "template", reloaded.ConfigMode)
	require.JSONEq(t, `{"bind_ipv4":true,"default_listen_port":443}`, reloaded.CoreConfigJSON)
	require.Equal(t, "v1:opaque-template-cipher", reloaded.ConfigTemplateEnc)
	require.Equal(t, "3.0.8", reloaded.LastCoreVersion)
	require.Equal(t, "3.0.8", reloaded.LastXrayVersion)
}

func TestMigration0004UpgradeFromV3(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "v3db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "waygate.db")

	initSQL, err := fs.ReadFile(migrationsFS, "migrations/0001_init.sql")
	require.NoError(t, err)
	mig2SQL, err := fs.ReadFile(migrationsFS, "migrations/0002_node_transit_transport.sql")
	require.NoError(t, err)
	mig3SQL, err := fs.ReadFile(migrationsFS, "migrations/0003_node_multicore.sql")
	require.NoError(t, err)

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `PRAGMA foreign_keys=ON;`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(initSQL))
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(mig2SQL))
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, string(mig3SQL))
	require.NoError(t, err)
	now := formatTime(nowUTC())
	_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?), (2, ?), (3, ?)`, now, now, now)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, agent_addr, public_ipv4, public_ipv6, created_at, updated_at)
		VALUES
			(1, 'v3-entry', '10.250.0.61:9223', '198.51.100.61', '2001:db8::61', ?, ?),
			(2, 'v3-exit', '10.250.0.62:9223', '198.51.100.62', '2001:db8::62', ?, ?)`,
		now, now, now, now)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO chains(id, name, label, entry_port, egress_mode, enabled, created_at, updated_at)
		VALUES(1, 'v3-chain', 'V3', 443, 'direct', 1, ?, ?)`, now, now)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid)
		VALUES
			(1, 0, 'node', 1, NULL, 'ipv4', ''),
			(1, 1, 'node', 2, NULL, 'ipv6', '11111111-1111-4111-8111-111111111111')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

	existing, err := st.GetChainByID(ctx, 1)
	require.NoError(t, err)
	require.Len(t, existing.Hops, 2)
	require.Equal(t, "ipv6", existing.Hops[1].TransitFamily)

	// Prefer modes persist cleanly via Store API and survive reopen.
	n1ID, n2ID := int64(1), int64(2)
	existing.Hops[1].TransitFamily = "ipv6_prefer"
	require.NoError(t, st.UpdateChain(ctx, existing))

	c2 := &Chain{
		Name:       "v4-prefer-v4",
		Label:      "V4P",
		EntryPort:  8443,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2ID, TransitFamily: "ipv4_prefer", TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, c2))

	// DB-level CHECK constraint still rejects invalid transit_family and gateway non-auto.
	_, err = st.db.ExecContext(ctx, `UPDATE chain_hops SET transit_family = 'dual' WHERE chain_id = 1 AND hop_order = 1`)
	require.Error(t, err)

	// Reopened store preserves prefer hops.
	require.NoError(t, st.Close())
	st2, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st2.Close() }()

	reloaded1, err := st2.GetChainByID(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "ipv6_prefer", reloaded1.Hops[1].TransitFamily)

	reloaded2, err := st2.GetChainByID(ctx, c2.ID)
	require.NoError(t, err)
	require.Equal(t, "ipv4_prefer", reloaded2.Hops[1].TransitFamily)
}

func TestMigration0005UpgradeFromV4(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v4-upgrade.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	for v, name := range []string{
		"migrations/0001_init.sql",
		"migrations/0002_node_transit_transport.sql",
		"migrations/0003_node_multicore.sql",
		"migrations/0004_chain_transit_prefer.sql",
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
		INSERT INTO nodes(name, agent_addr, public_ipv4, core_type, enabled, created_at, updated_at)
		VALUES('v4-node', '10.250.0.10:8445', '198.51.100.10', 'xray', 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

	existing, err := st.GetNodeByName(ctx, "v4-node")
	require.NoError(t, err)
	require.Equal(t, "xray", existing.CoreType)
	require.Empty(t, existing.AgentVersion)
	require.Equal(t, "[]", existing.InstalledCoresJSON)
	require.False(t, existing.CoreRunning)

	// DB-level CHECK constraint rejects invalid core_running values.
	_, err = st.db.ExecContext(ctx, `UPDATE nodes SET core_running = 2 WHERE id = ?`, existing.ID)
	require.Error(t, err)

	// Agent-first node with core_type = 'none' persists cleanly.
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
	gotNone, err := st.GetNodeByID(ctx, noneNode.ID)
	require.NoError(t, err)
	require.Equal(t, "none", gotNone.CoreType)
	require.Equal(t, "0.9.0", gotNone.AgentVersion)
	require.JSONEq(t, `[{"type":"xray","available":true,"version":"25.5.1"}]`, gotNone.InstalledCoresJSON)
	require.False(t, gotNone.CoreRunning)

	// UpdateNodeAgentRuntimeStatus persists runtime fields without overwriting last_error or admin config.
	require.NoError(t, st.UpdateNodeLastError(ctx, noneNode.ID, "keep-me"))
	seenAt := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	require.NoError(t, st.UpdateNodeAgentRuntimeStatus(ctx, noneNode.ID, NodeRuntimeStatus{
		LastSeenAt:         seenAt,
		AgentVersion:       "0.9.1",
		LastXrayVersion:    "",
		LastCoreVersion:    "",
		LastConfigHash:     "",
		InstalledCoresJSON: `[{"type":"xray","available":true},{"type":"haproxy","available":false}]`,
		HasInstalledCores:  true,
		CoreRunning:        false,
	}))
	afterRuntime, err := st.GetNodeByID(ctx, noneNode.ID)
	require.NoError(t, err)
	require.Equal(t, "0.9.1", afterRuntime.AgentVersion)
	require.Equal(t, "none", afterRuntime.CoreType)
	require.Equal(t, "keep-me", afterRuntime.LastError)
	require.JSONEq(t, `[{"type":"xray","available":true},{"type":"haproxy","available":false}]`, afterRuntime.InstalledCoresJSON)
	require.False(t, afterRuntime.CoreRunning)
	require.NotNil(t, afterRuntime.LastSeenAt)
	require.True(t, afterRuntime.LastSeenAt.Equal(seenAt))

	// Invalid installed_cores_json is rejected fail-closed.
	require.ErrorIs(t, st.UpdateNodeAgentRuntimeStatus(ctx, noneNode.ID, NodeRuntimeStatus{
		InstalledCoresJSON: `{"not":"an-array"}`,
		HasInstalledCores:  true,
	}), ErrInvalidInput)
}

func (s *StoreSuite) TestApplyMigrationTransactionAtomicity() {
	badMig := migration{
		version: 15,
		name:    "0015_broken.sql",
		sql:     "CREATE TABLE tmp_atomic_rollback (id INTEGER PRIMARY KEY);\nNOT VALID SQLITE SYNTAX;",
	}
	s.Require().Error(s.store.applyMigration(badMig))

	// Table created by first statement must have been rolled back.
	var tblCount int
	s.Require().NoError(s.store.db.QueryRowContext(s.ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'tmp_atomic_rollback'`).Scan(&tblCount))
	s.Zero(tblCount)

	// SchemaVersion must remain at 14.
	ver, err := s.store.SchemaVersion(s.ctx)
	s.Require().NoError(err)
	s.Equal(14, ver)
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
	s.Equal(`{"enabled":true}`, gotSetting.ValueJSON)
	s.Equal("v1:cipher", gotSetting.SecretEnc)
	s.Require().NoError(s.store.UpsertAppSetting(s.ctx, &AppSetting{
		Key:       "telegram",
		ValueJSON: `{"enabled":false}`,
		SecretEnc: "",
	}))
	gotSetting, err = s.store.GetAppSetting(s.ctx, "telegram")
	s.Require().NoError(err)
	s.Equal(`{"enabled":false}`, gotSetting.ValueJSON)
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

func (s *StoreSuite) TestUpdateProviderCategoryGuard() {
	vmProv := &Provider{
		Name:      "guard-vm",
		Kind:      "example-vm",
		Category:  "vm",
		ConfigEnc: "v1:vm-cfg",
	}
	dnsProv := &Provider{
		Name:      "guard-dns",
		Kind:      "example-dns",
		Category:  "dns",
		ConfigEnc: "v1:dns-cfg",
	}
	s.Require().NoError(s.store.CreateProvider(s.ctx, vmProv))
	s.Require().NoError(s.store.CreateProvider(s.ctx, dnsProv))

	// Updating unknown provider returns ErrNotFound.
	s.Require().ErrorIs(s.store.UpdateProvider(s.ctx, &Provider{
		ID:       999999,
		Name:     "missing",
		Kind:     "example-vm",
		Category: "vm",
	}), ErrNotFound)

	node := &Node{
		Name:          "guard-node",
		AgentAddr:     "10.250.0.44:9223",
		PublicIPv4:    "198.51.100.44",
		IPProviderID:  &vmProv.ID,
		DNSProviderID: &dnsProv.ID,
		Enabled:       true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, node))

	// Same-category updates succeed while referenced.
	vmProv.Name = "guard-vm-renamed"
	vmProv.ConfigEnc = "v1:vm-cfg-2"
	s.Require().NoError(s.store.UpdateProvider(s.ctx, vmProv))

	dnsProv.Name = "guard-dns-renamed"
	dnsProv.ConfigEnc = "v1:dns-cfg-2"
	s.Require().NoError(s.store.UpdateProvider(s.ctx, dnsProv))

	// Cross-category mutation fails with ErrConflict while referenced via ip_provider_id or dns_provider_id.
	vmToDNS := *vmProv
	vmToDNS.Category = "dns"
	s.Require().ErrorIs(s.store.UpdateProvider(s.ctx, &vmToDNS), ErrConflict)

	dnsToVM := *dnsProv
	dnsToVM.Category = "vm"
	s.Require().ErrorIs(s.store.UpdateProvider(s.ctx, &dnsToVM), ErrConflict)

	// Verify DB categories were not mutated.
	gotVM, err := s.store.GetProviderByID(s.ctx, vmProv.ID)
	s.Require().NoError(err)
	s.Equal("vm", gotVM.Category)
	gotDNS, err := s.store.GetProviderByID(s.ctx, dnsProv.ID)
	s.Require().NoError(err)
	s.Equal("dns", gotDNS.Category)

	// Unbind both providers from the node -> cross-category updates now succeed.
	node.IPProviderID = nil
	node.DNSProviderID = nil
	s.Require().NoError(s.store.UpdateNode(s.ctx, node))

	s.Require().NoError(s.store.UpdateProvider(s.ctx, &vmToDNS))
	s.Require().NoError(s.store.UpdateProvider(s.ctx, &dnsToVM))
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

	dbPath := s.store.dbPath
	s.Require().NoError(s.store.Close())

	reopened, err := Open(dbPath)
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

const envExternalSQLiteReaderDB = "WAYGATE_TEST_EXT_SQLITE_DB"

// TestHelperExternalSQLiteReader is a subprocess entrypoint invoked by
// TestOpenPreservesWALPOSIXLocksAcrossExternalProcess to simulate an external
// process (such as sqlite3 or `waygated backup`) opening and cleanly closing
// the live WAL database while Store holds it open.
func TestHelperExternalSQLiteReader(t *testing.T) {
	dbPath := os.Getenv(envExternalSQLiteReaderDB)
	if dbPath == "" {
		return
	}
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	var count int
	require.NoError(t, db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM nodes`).Scan(&count))
	require.NoError(t, db.Close())
}

func TestOpenPreservesWALPOSIXLocksAcrossExternalProcess(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "state", "waygate.db")

	s, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = s.Close() }()

	// Seed a node so WAL/SHM sidecars are active and warm connection #1 of readDB.
	n1 := &Node{Name: "lock-n1", AgentAddr: "10.250.0.81:9223", PublicIPv4: "198.51.100.81", Enabled: true}
	require.NoError(t, s.CreateNode(ctx, n1))
	nodes, err := s.ListNodes(ctx, NodeFilter{})
	require.NoError(t, err)
	require.Len(t, nodes, 1)

	// Verify sidecars exist with 0600 before external opener runs.
	for _, sidecar := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		fi, statErr := os.Lstat(sidecar)
		require.NoError(t, statErr, "expected %s to exist", filepath.Base(sidecar))
		require.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "sidecar %s mode", filepath.Base(sidecar))
	}

	// Simulate an external process opening and cleanly closing the same WAL database.
	// If Open() accidentally stripped its own POSIX locks on waygate.db-shm (e.g. by
	// opening/closing the -shm file after sql.Open), the external process thinks it is
	// the sole connection and unlinks waygate.db-wal and waygate.db-shm on close.
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperExternalSQLiteReader$")
	cmd.Env = append(os.Environ(), envExternalSQLiteReaderDB+"="+dbPath)
	out, cmdErr := cmd.CombinedOutput()
	require.NoError(t, cmdErr, "external sqlite reader failed: %s", string(out))

	// Both -wal and -shm must remain intact on disk while Store is open.
	_, walStatErr := os.Lstat(dbPath + "-wal")
	require.NoError(t, walStatErr, "external process must not unlink live waygate.db-wal")
	_, shmStatErr := os.Lstat(dbPath + "-shm")
	require.NoError(t, shmStatErr, "external process must not unlink live waygate.db-shm")

	// Append fresh uncheckpointed WAL frames through the writer.
	for i := range 20 {
		require.NoError(t, s.InsertIPCheck(ctx, &IPCheck{
			NodeID: n1.ID,
			IP:     "198.51.100.81",
			Family: "ipv4",
			Port:   443,
			OK:     true,
			RTTMs:  int64(10 + i),
		}))
	}

	// Fan out concurrent reads across all readDB pool connections. If -wal/-shm were
	// unlinked, newly opened readDB connections open a fresh 0-byte -wal while reading
	// the deleted in-process -shm WAL index and fail with SQLITE_IOERR_SHORT_READ (522).
	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				gotNodes, qErr := s.ListNodes(ctx, NodeFilter{})
				if qErr != nil {
					errCh <- qErr
					return
				}
				if len(gotNodes) != 1 {
					errCh <- fmt.Errorf("ListNodes len=%d, want 1", len(gotNodes))
					return
				}
				checks, qErr := s.ListAllIPChecks(ctx, 50)
				if qErr != nil {
					errCh <- qErr
					return
				}
				if len(checks) != 20 {
					errCh <- fmt.Errorf("ListAllIPChecks len=%d, want 20", len(checks))
					return
				}
				if _, qErr := s.ListExternalGateways(ctx); qErr != nil {
					errCh <- qErr
					return
				}
				if _, qErr := s.ListChains(ctx); qErr != nil {
					errCh <- qErr
					return
				}
				if _, qErr := s.ListSubscriptions(ctx, SubscriptionFilter{}); qErr != nil {
					errCh <- qErr
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for rErr := range errCh {
		require.NoError(t, rErr)
	}
}

func TestOpenHardensPreExistingLooseSidecarPermissions(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "state")
	dbPath := filepath.Join(dbDir, "waygate.db")

	s1, err := Open(dbPath)
	require.NoError(t, err)
	require.NoError(t, s1.Close())

	// Simulate pre-existing looser sidecar permissions (e.g. from an external copy/crash).
	require.NoError(t, os.WriteFile(dbPath+"-wal", nil, 0o600))
	require.NoError(t, os.Chmod(dbPath+"-wal", 0o644))
	require.NoError(t, os.WriteFile(dbPath+"-shm", nil, 0o600))
	require.NoError(t, os.Chmod(dbPath+"-shm", 0o644))

	s2, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = s2.Close() }()

	n := &Node{Name: "perm-n1", AgentAddr: "10.250.0.82:9223", PublicIPv4: "198.51.100.82", Enabled: true}
	require.NoError(t, s2.CreateNode(ctx, n))
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		fi, statErr := os.Lstat(p)
		require.NoError(t, statErr)
		require.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "file %s must be hardened to 0600", filepath.Base(p))
	}

	// Confirm POSIX WAL locks are still intact after hardening pre-existing loose sidecars.
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperExternalSQLiteReader$")
	cmd.Env = append(os.Environ(), envExternalSQLiteReaderDB+"="+dbPath)
	out, cmdErr := cmd.CombinedOutput()
	require.NoError(t, cmdErr, "external sqlite reader failed: %s", string(out))
	_, shmStatErr := os.Lstat(dbPath + "-shm")
	require.NoError(t, shmStatErr, "external process must not unlink waygate.db-shm after sidecar hardening")
}

func TestVerifyExistingRegularFileMode(t *testing.T) {
	base := t.TempDir()

	// Missing file is allowed (SQLite may not have created -wal/-shm yet).
	require.NoError(t, verifyExistingRegularFileMode(filepath.Join(base, "absent.db-wal")))

	// Regular 0600 file passes.
	okFile := filepath.Join(base, "ok.db-shm")
	require.NoError(t, os.WriteFile(okFile, nil, 0o600))
	require.NoError(t, verifyExistingRegularFileMode(okFile))

	// Regular file looser than 0600 fails closed with ErrInsecurePermissions.
	looseFile := filepath.Join(base, "loose.db-shm")
	require.NoError(t, os.WriteFile(looseFile, nil, 0o600))
	require.NoError(t, os.Chmod(looseFile, 0o644))
	require.ErrorIs(t, verifyExistingRegularFileMode(looseFile), ErrInsecurePermissions)

	// Symlink file fails closed with ErrSymlinkRejected.
	linkFile := filepath.Join(base, "link.db-shm")
	require.NoError(t, os.Symlink(okFile, linkFile))
	require.ErrorIs(t, verifyExistingRegularFileMode(linkFile), ErrSymlinkRejected)

	// Symlink ancestor fails closed with ErrSymlinkRejected.
	realDir := filepath.Join(base, "realdir")
	require.NoError(t, os.Mkdir(realDir, 0o700))
	linkDir := filepath.Join(base, "linkdir")
	require.NoError(t, os.Symlink(realDir, linkDir))
	require.ErrorIs(t, verifyExistingRegularFileMode(filepath.Join(linkDir, "sidecar.db-shm")), ErrSymlinkRejected)

	// Directory target fails closed.
	require.Error(t, verifyExistingRegularFileMode(realDir))
}
