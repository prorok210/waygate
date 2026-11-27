package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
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
	require.Equal(t, 7, ver)

	expectedTables := []string{
		"schema_migrations",
		"admins",
		"sessions",
		"nodes",
		"users",
		"subscriptions",
		"app_settings",
		"egress_slots",
		"upstreams",
		"upstream_history",
		"external_gateways",
		"chains",
		"chain_hops",
		"subscription_chains",
		"metric_samples",
		"alert_rules",
		"alert_events",
		"ip_checks",
		"providers",
		"ip_rotations",
		"audit_log",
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

	// Verify metric_samples(node_id, ts), v2 ip_checks, v4 users/subscriptions, and v7 chains indexes exist.
	for _, idxName := range []string{
		"idx_nodes_role_enabled",
		"idx_metric_samples_node_ts",
		"idx_ip_checks_node_ip_family_time",
		"idx_ip_checks_checked_at",
		"idx_users_status",
		"idx_subscriptions_user_id",
		"idx_subscriptions_status",
		"idx_subscriptions_assigned_slot",
		"idx_chains_enabled",
		"idx_chains_legacy_slot",
		"idx_chain_hops_node_id",
		"idx_subscription_chains_chain_id",
	} {
		var idxCount int
		require.NoError(t, s1.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idxName).Scan(&idxCount))
		require.Equal(t, 1, idxCount, "index %s missing", idxName)
	}

	// Insert a record, close, reopen, verify idempotency and persistence.
	admin := &Admin{Username: "operator", PasswordHash: "argon2id$test-hash-value"}
	require.NoError(t, s1.CreateAdmin(ctx, admin))
	require.Equal(t, int64(-1), admin.TOTPLastStep)
	require.NoError(t, s1.Close())

	s2, err := Open(dbPath)
	require.NoError(t, err)
	gotVer, err := s2.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, gotVer)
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

func (s *StoreSuite) TestNodesUsersSlotsUpstreamsAndHistoryCRUD() {
	exitNode := &Node{
		Name:                 "exit-1",
		Role:                 "exit",
		AgentAddr:            "10.250.0.1:9223",
		PublicIPv4:           "198.51.100.10",
		PublicIPv6:           "2001:db8::10",
		RealityMode:          "self_steal",
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		ExitSNIMux:           true,
		DirectPort:           8443,
		TransitPort:          8444,
		RealityPrivateKeyEnc: "v1:opaque-privkey-exit",
		RealityPublicKey:     "pub-exit-placeholder",
		RealityShortID:       "01020304",
		HostLabelBase:        "Exit",
		Enabled:              true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, exitNode))

	relayNode := &Node{
		Name:                 "relay-1",
		Role:                 "relay",
		AgentAddr:            "10.250.0.2:9223",
		PublicIPv4:           "192.0.2.10",
		RealityMode:          "self_steal",
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RelaySlotPortsJSON:   `{"1":4443}`,
		RealityPrivateKeyEnc: "v1:opaque-privkey-relay",
		RealityPublicKey:     "pub-relay-placeholder",
		RealityShortID:       "aabbccdd",
		Enabled:              true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, relayNode))

	// CHECK constraint: invalid role rejected.
	s.Require().ErrorIs(s.store.CreateNode(s.ctx, &Node{Name: "bad", Role: "gateway", AgentAddr: "10.250.0.9:9223"}), ErrInvalidInput)

	relays, err := s.store.ListNodes(s.ctx, NodeFilter{Role: "relay", EnabledOnly: true})
	s.Require().NoError(err)
	s.Require().Len(relays, 1)
	s.Equal("relay-1", relays[0].Name)

	seenAt := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateNodeStatus(s.ctx, exitNode.ID, seenAt, "25.1.0", "abc123", ""))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, relayNode.ID, "192.0.2.20", "2001:db8::20"))
	gotRelay, err := s.store.GetNodeByName(s.ctx, "relay-1")
	s.Require().NoError(err)
	s.Equal("192.0.2.20", gotRelay.PublicIPv4)
	s.Equal("2001:db8::20", gotRelay.PublicIPv6)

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
		AssignedSlot:         1,
		AllowDirect:          true,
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

	slotOne := 1
	listedSubs, err := s.store.ListSubscriptions(s.ctx, SubscriptionFilter{UserID: &u.ID, Status: "active", AssignedSlot: &slotOne})
	s.Require().NoError(err)
	s.Len(listedSubs, 1)

	listedUsers, err := s.store.ListUsers(s.ctx, UserFilter{Status: "active"})
	s.Require().NoError(err)
	s.Len(listedUsers, 1)
	s.Equal(1, listedUsers[0].SubscriptionsCount)
	s.Equal(1, listedUsers[0].ActiveSubscriptionsCount)
	s.Equal(int64(1024*1024), listedUsers[0].TotalTrafficLimitBytes)

	// Upstreams, EgressSlots, and UpstreamHistory.
	up := &Upstream{
		Slot:        1,
		Name:        "eu-socks",
		Protocol:    "socks",
		ConfigEnc:   "v1:opaque-upstream-config",
		SummaryJSON: `{"protocol":"socks","host":"203.0.113.50","port":1080}`,
	}
	s.Require().NoError(s.store.CreateUpstream(s.ctx, up))
	s.Require().ErrorIs(s.store.CreateUpstream(s.ctx, &Upstream{Slot: 1, Name: "bad", Protocol: "ftp", ConfigEnc: "v1:x"}), ErrInvalidInput)

	probeAt := time.Date(2026, 6, 1, 16, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateUpstreamProbe(s.ctx, up.ID, true, 42, "203.0.113.99", probeAt, ""))
	gotUp, err := s.store.GetUpstreamByID(s.ctx, up.ID)
	s.Require().NoError(err)
	s.Require().NotNil(gotUp.LastProbeOK)
	s.True(*gotUp.LastProbeOK)
	s.Equal(int64(42), gotUp.LastProbeRTTMs)

	slot0 := &EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(s.T()), Label: "Direct"}
	slot1 := &EgressSlot{Slot: 1, Mode: "upstream", ActiveUpstreamID: &up.ID, TransitUUID: testUUID(s.T()), Label: "EU"}
	s.Require().NoError(s.store.UpsertEgressSlot(s.ctx, slot0))
	s.Require().NoError(s.store.UpsertEgressSlot(s.ctx, slot1))
	// Upsert update works cleanly.
	slot1.Label = "EU Updated"
	s.Require().NoError(s.store.UpsertEgressSlot(s.ctx, slot1))
	slots, err := s.store.ListEgressSlots(s.ctx)
	s.Require().NoError(err)
	s.Require().Len(slots, 2)
	s.Equal("EU Updated", slots[1].Label)

	hist1 := &UpstreamHistory{Slot: 1, UpstreamID: nil, Mode: "blackhole", AppliedBy: "admin", AppliedAt: probeAt}
	hist2 := &UpstreamHistory{Slot: 1, UpstreamID: &up.ID, Mode: "upstream", AppliedBy: "admin", AppliedAt: probeAt.Add(time.Minute)}
	s.Require().NoError(s.store.AppendUpstreamHistory(s.ctx, hist1))
	s.Require().NoError(s.store.AppendUpstreamHistory(s.ctx, hist2))
	hist, err := s.store.ListUpstreamHistory(s.ctx, 1, 10)
	s.Require().NoError(err)
	s.Require().Len(hist, 2)
	s.Equal("upstream", hist[0].Mode)
	s.Equal("blackhole", hist[1].Mode)

	// Deleting upstream sets egress_slots.active_upstream_id to NULL (ON DELETE SET NULL).
	s.Require().NoError(s.store.DeleteUpstream(s.ctx, up.ID))
	gotSlot1, err := s.store.GetEgressSlot(s.ctx, 1)
	s.Require().NoError(err)
	s.Nil(gotSlot1.ActiveUpstreamID)
}

func (s *StoreSuite) TestMetricsAlertsIPChecksProvidersRotationsAndAuditCRUD() {
	node := &Node{
		Name:       "exit-ops",
		Role:       "exit",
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
	node1 := &Node{Name: "exit-m1", Role: "exit", AgentAddr: "10.250.0.11:9223", PublicIPv4: "198.51.100.11", Enabled: true}
	node2 := &Node{Name: "exit-m2", Role: "exit", AgentAddr: "10.250.0.12:9223", PublicIPv4: "198.51.100.12", Enabled: true}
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

func TestMigrationV1ToV2UpgradeAndAdvanceAdminTOTPLastStep(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "upgrade")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v1.db")

	// Bootstrap a v1-only SQLite database to verify clean live upgrade from v1 -> v2.
	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)
	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	_, err = rawDB.Exec(migs[0].sql)
	require.NoError(t, err)
	nowStr := formatTime(nowUTC())
	_, err = rawDB.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?)`, nowStr)
	require.NoError(t, err)
	_, err = rawDB.Exec(
		`INSERT INTO admins(username, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at) VALUES('legacy', 'argon2id$test', 'v1:sec', 1, '[]', ?, ?)`,
		nowStr, nowStr,
	)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	s, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = s.Close() }()

	ver, err := s.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	adm, err := s.GetAdminByUsername(ctx, "legacy")
	require.NoError(t, err)
	require.Equal(t, int64(-1), adm.TOTPLastStep)

	// Input validation & unknown admin checks.
	_, err = s.AdvanceAdminTOTPLastStep(ctx, 0, 10)
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, -1)
	require.ErrorIs(t, err, ErrInvalidInput)
	ok, err := s.AdvanceAdminTOTPLastStep(ctx, 99999, 10)
	require.NoError(t, err)
	require.False(t, ok)

	// Step 0 advances from -1; replay of 0 fails; step 500 advances; replay of 500 or 499 fails.
	ok, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 0)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 0)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 500)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 500)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 499)
	require.NoError(t, err)
	require.False(t, ok)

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
			advanced, advErr := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 600)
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
		require.NoError(t, advErr)
	}
	require.Equal(t, int32(1), wins.Load())

	// UpdateAdminTOTP with enabled=true preserves totp_last_step; enabled=false resets it to -1.
	require.NoError(t, s.UpdateAdminTOTP(ctx, adm.ID, "v1:sec", true, "v1:hashes"))
	afterKeep, err := s.GetAdminByID(ctx, adm.ID)
	require.NoError(t, err)
	require.Equal(t, int64(600), afterKeep.TOTPLastStep)

	require.NoError(t, s.UpdateAdminTOTP(ctx, adm.ID, "", false, "[]"))
	afterReset, err := s.GetAdminByID(ctx, adm.ID)
	require.NoError(t, err)
	require.Equal(t, int64(-1), afterReset.TOTPLastStep)
}

func (s *StoreSuite) TestNodeTargetedStatusAndErrorUpdates() {
	node := &Node{
		Name:            "exit-target",
		Role:            "exit",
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
	n1 := &Node{Name: "exit-ip1", Role: "exit", AgentAddr: "10.250.0.61:9223", PublicIPv4: "198.51.100.61", Enabled: true}
	n2 := &Node{Name: "exit-ip2", Role: "exit", AgentAddr: "10.250.0.62:9223", PublicIPv4: "198.51.100.62", Enabled: true}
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
	node := &Node{Name: "exit-wal", Role: "exit", AgentAddr: "10.250.0.70:9223", PublicIPv4: "198.51.100.70", Enabled: true}
	require.NoError(t, s.CreateNode(ctx, node))
	user := &User{Username: "subreader", Status: "active"}
	sub := &Subscription{Name: "default", XrayEmail: "subreader/default", VLESSUUID: testUUID(t), SubToken: testHex(t, 16), Status: "active"}
	require.NoError(t, s.CreateUserWithSubscription(ctx, user, sub))
	require.NoError(t, s.UpsertEgressSlot(ctx, &EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}))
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
				if slots, err := s.ListEgressSlots(ctx); err != nil {
					errCh <- fmt.Errorf("ListEgressSlots: %w", err)
					return
				} else if len(slots) != 1 {
					errCh <- fmt.Errorf("ListEgressSlots len=%d, want 1", len(slots))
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

func TestMigrationV2ToV3UpgradePreservesRowsAndDefaults(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "upgrade-v2-v3")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v2.db")

	// Bootstrap a v2-only SQLite database using untouched v1 + v2 migrations.
	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.Exec(`PRAGMA foreign_keys=ON;`)
	require.NoError(t, err)
	_, err = rawDB.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)

	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	nowStr := formatTime(now)
	expStr := formatTime(now.Add(2 * time.Hour))
	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range migs[:2] {
		_, err = rawDB.Exec(m.sql)
		require.NoError(t, err)
		_, err = rawDB.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, nowStr)
		require.NoError(t, err)
	}

	// Seed v2 rows in admins, sessions, and nodes before upgrading.
	_, err = rawDB.Exec(
		`INSERT INTO admins(username, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at) VALUES('v2admin', 'argon2id$test', '', 0, '[]', ?, ?)`,
		nowStr, nowStr,
	)
	require.NoError(t, err)
	var adminID int64
	require.NoError(t, rawDB.QueryRow(`SELECT id FROM admins WHERE username = 'v2admin'`).Scan(&adminID))

	tokHash := testHex(t, 32)
	csrfTok := testHex(t, 16)
	_, err = rawDB.Exec(
		`INSERT INTO sessions(admin_id, token_hash, csrf_token, expires_at, last_seen_at, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		adminID, tokHash, csrfTok, expStr, nowStr, nowStr,
	)
	require.NoError(t, err)
	_, err = rawDB.Exec(
		`INSERT INTO nodes(name, role, agent_addr, public_ipv4, enabled, created_at, updated_at) VALUES('v2-exit', 'exit', '10.250.0.1:9223', '198.51.100.1', 1, ?, ?)`,
		nowStr, nowStr,
	)
	require.NoError(t, err)
	_, err = rawDB.Exec(
		`INSERT INTO nodes(name, role, agent_addr, public_ipv4, enabled, created_at, updated_at) VALUES('v2-relay', 'relay', '10.250.0.2:9223', '192.0.2.2', 1, ?, ?)`,
		nowStr, nowStr,
	)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	// Open with Store to trigger v2 -> v3 upgrade.
	s, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = s.Close() }()

	ver, err := s.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	// Verify existing session row preserved with default user_agent == "".
	gotSess, err := s.GetSessionByTokenHash(ctx, tokHash)
	require.NoError(t, err)
	require.Equal(t, adminID, gotSess.AdminID)
	require.Equal(t, csrfTok, gotSess.CSRFToken)
	require.Empty(t, gotSess.UserAgent)

	// Verify existing nodes preserved with client_transport == "xhttp" and target_exit_node_id == nil.
	gotExit, err := s.GetNodeByName(ctx, "v2-exit")
	require.NoError(t, err)
	require.Equal(t, "xhttp", gotExit.ClientTransport)
	require.Nil(t, gotExit.TargetExitNodeID)

	gotRelay, err := s.GetNodeByName(ctx, "v2-relay")
	require.NoError(t, err)
	require.Equal(t, "xhttp", gotRelay.ClientTransport)
	require.Nil(t, gotRelay.TargetExitNodeID)

	// Verify DB-level CHECK constraint on client_transport and FK ON DELETE SET NULL work post-upgrade.
	_, err = s.db.ExecContext(ctx, `UPDATE nodes SET client_transport = 'invalid' WHERE id = ?`, gotExit.ID)
	require.Error(t, err)

	gotRelay.TargetExitNodeID = &gotExit.ID
	gotRelay.ClientTransport = "vision"
	require.NoError(t, s.UpdateNode(ctx, gotRelay))

	// Migration 0007 created a 1-hop chain referencing gotExit; deleting gotExit fails with ErrConflict
	// until chains referencing it are removed, after which ON DELETE SET NULL clears target_exit_node_id.
	require.ErrorIs(t, s.DeleteNode(ctx, gotExit.ID), ErrConflict)
	exitChains, err := s.ListChainsUsingNode(ctx, gotExit.ID, false)
	require.NoError(t, err)
	for _, ch := range exitChains {
		require.NoError(t, s.DeleteChain(ctx, ch.ID))
	}
	require.NoError(t, s.DeleteNode(ctx, gotExit.ID))

	reloadedRelay, err := s.GetNodeByID(ctx, gotRelay.ID)
	require.NoError(t, err)
	require.Nil(t, reloadedRelay.TargetExitNodeID)
	require.Equal(t, "vision", reloadedRelay.ClientTransport)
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

func (s *StoreSuite) TestNodeClientTransportAndTargetExitNodeID() {
	// Empty client_transport defaults to "xhttp".
	exit1 := &Node{
		Name:       "exit-primary",
		Role:       "exit",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.10",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, exit1))
	s.Equal("xhttp", exit1.ClientTransport)

	// Explicit "vision" transport persists across GetNodeByID, GetNodeByName, ListNodes.
	exit2 := &Node{
		Name:            "exit-vision",
		Role:            "exit",
		AgentAddr:       "10.250.0.11:9223",
		PublicIPv4:      "198.51.100.11",
		ClientTransport: "vision",
		Enabled:         true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, exit2))
	gotExit2, err := s.store.GetNodeByID(s.ctx, exit2.ID)
	s.Require().NoError(err)
	s.Equal("vision", gotExit2.ClientTransport)
	s.Nil(gotExit2.TargetExitNodeID)

	// Invalid client_transport rejected fail-closed.
	for _, badTransport := range []string{"tcp", "grpc", "Vision", " xhttp "} {
		err := s.store.CreateNode(s.ctx, &Node{
			Name:            "bad-ct-" + badTransport,
			Role:            "exit",
			AgentAddr:       "10.250.0.99:9223",
			ClientTransport: badTransport,
		})
		s.Require().ErrorIs(err, ErrInvalidInput)
	}

	// Exit node with non-nil target_exit_node_id rejected.
	s.Require().ErrorIs(s.store.CreateNode(s.ctx, &Node{
		Name:             "exit-with-target",
		Role:             "exit",
		AgentAddr:        "10.250.0.12:9223",
		TargetExitNodeID: &exit1.ID,
	}), ErrInvalidInput)

	// Relay with invalid target_exit_node_id (0, negative, missing) rejected.
	for _, badID := range []int64{0, -1, 99999} {
		tid := badID
		s.Require().ErrorIs(s.store.CreateNode(s.ctx, &Node{
			Name:             fmt.Sprintf("relay-bad-%d", badID),
			Role:             "relay",
			AgentAddr:        "10.250.0.20:9223",
			TargetExitNodeID: &tid,
		}), ErrInvalidInput)
	}

	// Valid relay referencing exit1 with vision transport.
	relay1 := &Node{
		Name:             "relay-a",
		Role:             "relay",
		AgentAddr:        "10.250.0.21:9223",
		PublicIPv4:       "192.0.2.21",
		ClientTransport:  "vision",
		TargetExitNodeID: &exit1.ID,
		Enabled:          true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, relay1))

	byName, err := s.store.GetNodeByName(s.ctx, "relay-a")
	s.Require().NoError(err)
	s.Equal("vision", byName.ClientTransport)
	s.Require().NotNil(byName.TargetExitNodeID)
	s.Equal(exit1.ID, *byName.TargetExitNodeID)

	listed, err := s.store.ListNodes(s.ctx, NodeFilter{Role: "relay"})
	s.Require().NoError(err)
	s.Require().Len(listed, 1)
	s.Equal("vision", listed[0].ClientTransport)
	s.Require().NotNil(listed[0].TargetExitNodeID)
	s.Equal(exit1.ID, *listed[0].TargetExitNodeID)

	// Relay referencing another relay (not exit) rejected.
	s.Require().ErrorIs(s.store.CreateNode(s.ctx, &Node{
		Name:             "relay-pointing-to-relay",
		Role:             "relay",
		AgentAddr:        "10.250.0.22:9223",
		TargetExitNodeID: &relay1.ID,
	}), ErrInvalidInput)

	// UpdateNode validation: self-reference, invalid transport, relay->relay, exit with target all rejected.
	selfCopy := *byName
	selfCopy.TargetExitNodeID = &byName.ID
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &selfCopy), ErrInvalidInput)

	badCTCopy := *byName
	badCTCopy.ClientTransport = "tcp"
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &badCTCopy), ErrInvalidInput)

	exitWithTarget := *gotExit2
	exitWithTarget.TargetExitNodeID = &exit1.ID
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &exitWithTarget), ErrInvalidInput)

	// UpdateNode defaults empty ClientTransport to "xhttp" and retargets exit1 -> exit2.
	retarget := *byName
	retarget.ClientTransport = ""
	retarget.TargetExitNodeID = &exit2.ID
	s.Require().NoError(s.store.UpdateNode(s.ctx, &retarget))
	afterRetarget, err := s.store.GetNodeByID(s.ctx, relay1.ID)
	s.Require().NoError(err)
	s.Equal("xhttp", afterRetarget.ClientTransport)
	s.Require().NotNil(afterRetarget.TargetExitNodeID)
	s.Equal(exit2.ID, *afterRetarget.TargetExitNodeID)

	// Targeted status/IP updates preserve client_transport and target_exit_node_id.
	s.Require().NoError(s.store.UpdateNodeRuntimeStatus(s.ctx, relay1.ID, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), "25.3.0", "h1"))
	s.Require().NoError(s.store.UpdateNodeIPs(s.ctx, relay1.ID, "192.0.2.25", "2001:db8::25"))
	afterTargeted, err := s.store.GetNodeByID(s.ctx, relay1.ID)
	s.Require().NoError(err)
	s.Equal("xhttp", afterTargeted.ClientTransport)
	s.Require().NotNil(afterTargeted.TargetExitNodeID)
	s.Equal(exit2.ID, *afterTargeted.TargetExitNodeID)

	// Changing exit2's role to relay while relay1 references it must fail closed with ErrInvalidInput.
	demoteExit := *gotExit2
	demoteExit.Role = "relay"
	s.Require().ErrorIs(s.store.UpdateNode(s.ctx, &demoteExit), ErrInvalidInput)

	// Deleting exit2 sets relay1.target_exit_node_id to NULL (ON DELETE SET NULL).
	s.Require().NoError(s.store.DeleteNode(s.ctx, exit2.ID))
	afterDeleteExit, err := s.store.GetNodeByID(s.ctx, relay1.ID)
	s.Require().NoError(err)
	s.Nil(afterDeleteExit.TargetExitNodeID)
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
		{2, "0002_totp_replay_and_ip_indexes.sql"},
		{3, "0003_sessions_ua_and_node_transport.sql"},
		{4, "0004_users_subscriptions_settings.sql"},
		{5, "0005_provider_categories_and_plugins.sql"},
		{6, "0006_node_public_domain.sql"},
		{7, "0007_universal_nodes_and_chains.sql"},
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
	require.Equal(t, 7, ver)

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

func (s *StoreSuite) TestApplyMigrationTransactionAtomicity() {
	badMig := migration{
		version: 8,
		name:    "0008_broken.sql",
		sql:     "CREATE TABLE tmp_atomic_rollback (id INTEGER PRIMARY KEY);\nNOT VALID SQLITE SYNTAX;",
	}
	s.Require().Error(s.store.applyMigration(badMig))

	// Table created by first statement must have been rolled back.
	var tblCount int
	s.Require().NoError(s.store.db.QueryRowContext(s.ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'tmp_atomic_rollback'`).Scan(&tblCount))
	s.Zero(tblCount)

	// SchemaVersion must remain at 7.
	ver, err := s.store.SchemaVersion(s.ctx)
	s.Require().NoError(err)
	s.Equal(7, ver)
}

func TestMigrationV3ToV4LosslessUpgrade(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "upgrade", "v3.db")
	require.NoError(t, ensureSecureParentDir(filepath.Dir(dbPath)))

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, "PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;")
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)

	allMigs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range allMigs {
		if m.version >= 4 {
			continue
		}
		_, err := rawDB.ExecContext(ctx, m.sql)
		require.NoError(t, err, "apply v%d", m.version)
		_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, "2026-01-01T00:00:00.000000000Z")
		require.NoError(t, err)
	}

	type legacyUser struct {
		id         int64
		username   string
		uuid       string
		subRef     string
		status     string
		limit      int64
		used       int64
		strategy   string
		lastReset  *string
		expireAt   *string
		slot       int
		allowDir   int
		note       string
		createdAt  string
		updatedAt  string
		wantUserSt string
	}
	r1 := "2026-03-01T00:00:00.000000000Z"
	e1 := "2027-01-01T00:00:00.000000000Z"
	r2 := "2026-02-15T12:00:00.000000000Z"
	fixtures := []legacyUser{
		{
			id: 2, username: "alice", uuid: testUUID(t), subRef: "sub-ref-alice-0001",
			status: "active", limit: 100 << 30, used: 12 << 30, strategy: "month",
			lastReset: &r1, expireAt: &e1, slot: 2, allowDir: 1, note: "alice note",
			createdAt: "2026-01-10T01:02:03.000000000Z", updatedAt: "2026-03-10T04:05:06.000000000Z",
			wantUserSt: "active",
		},
		{
			id: 5, username: "bob", uuid: testUUID(t), subRef: "sub-ref-bob-0002",
			status: "disabled", limit: 50 << 30, used: 5 << 30, strategy: "week",
			lastReset: &r2, expireAt: nil, slot: 0, allowDir: 0, note: "bob disabled",
			createdAt: "2026-01-11T01:02:03.000000000Z", updatedAt: "2026-03-11T04:05:06.000000000Z",
			wantUserSt: "disabled",
		},
		{
			id: 9, username: "carol", uuid: testUUID(t), subRef: "sub-ref-carol-0003",
			status: "limited", limit: 10 << 30, used: 10 << 30, strategy: "day",
			lastReset: nil, expireAt: &e1, slot: 1, allowDir: 1, note: "carol limited",
			createdAt: "2026-01-12T01:02:03.000000000Z", updatedAt: "2026-03-12T04:05:06.000000000Z",
			wantUserSt: "active",
		},
	}

	for _, f := range fixtures {
		_, err := rawDB.ExecContext(ctx, `
			INSERT INTO users(
				id, username, vless_uuid, sub_token, status,
				traffic_limit_bytes, traffic_used_bytes, traffic_reset_strategy,
				last_reset_at, expire_at, assigned_slot, allow_direct,
				note, created_at, updated_at
			) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.id, f.username, f.uuid, f.subRef, f.status,
			f.limit, f.used, f.strategy,
			f.lastReset, f.expireAt, f.slot, f.allowDir,
			f.note, f.createdAt, f.updatedAt,
		)
		require.NoError(t, err)
	}
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	for _, f := range fixtures {
		u, err := st.GetUserByID(ctx, f.id)
		require.NoError(t, err)
		assert.Equal(t, f.username, u.Username)
		assert.Equal(t, f.wantUserSt, u.Status)
		assert.Equal(t, f.note, u.Note)
		assert.Equal(t, f.createdAt, formatTime(u.CreatedAt))
		assert.Equal(t, f.updatedAt, formatTime(u.UpdatedAt))

		sub, err := st.GetSubscriptionBySubToken(ctx, f.subRef)
		require.NoError(t, err)
		assert.Equal(t, f.id, sub.UserID)
		assert.Equal(t, "default", sub.Name)
		assert.Equal(t, f.username, sub.XrayEmail)
		assert.Equal(t, f.uuid, sub.VLESSUUID)
		assert.Equal(t, f.status, sub.Status)
		assert.Equal(t, f.limit, sub.TrafficLimitBytes)
		assert.Equal(t, f.used, sub.TrafficUsedBytes)
		assert.Equal(t, f.strategy, sub.TrafficResetStrategy)
		assert.Equal(t, f.slot, sub.AssignedSlot)
		assert.Equal(t, f.allowDir == 1, sub.AllowDirect)
		assert.Equal(t, f.note, sub.Note)
		assert.Equal(t, f.wantUserSt, sub.UserStatus)
		if f.lastReset != nil {
			require.NotNil(t, sub.LastResetAt)
			assert.Equal(t, *f.lastReset, formatTime(*sub.LastResetAt))
		} else {
			assert.Nil(t, sub.LastResetAt)
		}
		if f.expireAt != nil {
			require.NotNil(t, sub.ExpireAt)
			assert.Equal(t, *f.expireAt, formatTime(*sub.ExpireAt))
		} else {
			assert.Nil(t, sub.ExpireAt)
		}
	}

	// Verify sqlite_sequence allows inserting new users and subscriptions cleanly above max legacy ID.
	newUser := &User{Username: "dave", Status: "active"}
	newSub := &Subscription{Name: "laptop", XrayEmail: "dave/laptop", VLESSUUID: testUUID(t), SubToken: testHex(t, 16), Status: "active"}
	require.NoError(t, st.CreateUserWithSubscription(ctx, newUser, newSub))
	assert.Greater(t, newUser.ID, int64(9))
	assert.Greater(t, newSub.ID, int64(3))
}

func (s *StoreSuite) TestUsersSubscriptionsAggregatesSettingsSlotLabelAndLastAdmin() {
	// 1. DeleteAdminIfNotLast: ErrNotFound for unknown ID, ErrLastAdmin for sole admin, success with 2 admins.
	a1 := &Admin{Username: "adm1", PasswordHash: "argon2id$1"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a1))
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, 999999), ErrNotFound)
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, a1.ID), ErrLastAdmin)

	a2 := &Admin{Username: "adm2", PasswordHash: "argon2id$2"}
	s.Require().NoError(s.store.CreateAdmin(s.ctx, a2))
	s.Require().NoError(s.store.DeleteAdminIfNotLast(s.ctx, a2.ID))
	s.Require().ErrorIs(s.store.DeleteAdminIfNotLast(s.ctx, a1.ID), ErrLastAdmin)

	// 2. UpdateEgressSlotLabel.
	s.Require().ErrorIs(s.store.UpdateEgressSlotLabel(s.ctx, -1, "bad"), ErrInvalidInput)
	s.Require().ErrorIs(s.store.UpdateEgressSlotLabel(s.ctx, 5, "missing"), ErrNotFound)
	s.Require().NoError(s.store.UpsertEgressSlot(s.ctx, &EgressSlot{Slot: 1, Mode: "direct", TransitUUID: testUUID(s.T()), Label: "Old"}))
	s.Require().NoError(s.store.UpdateEgressSlotLabel(s.ctx, 1, "New Label"))
	gotSlot, err := s.store.GetEgressSlot(s.ctx, 1)
	s.Require().NoError(err)
	s.Equal("New Label", gotSlot.Label)

	// 3. AppSetting CRUD.
	_, err = s.store.GetAppSetting(s.ctx, "general")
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

	// 4. CreateUserWithSubscription rollback on duplicate constraint + 1:N subscriptions + ListUsers aggregates.
	u := &User{Username: "multi", DisplayName: "Multi User", Status: "active"}
	sub1 := &Subscription{
		Name: "phone", XrayEmail: "multi/phone", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16),
		Status: "active", TrafficLimitBytes: 1000, TrafficUsedBytes: 250, AssignedSlot: 0, AllowDirect: true,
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
		Status: "limited", TrafficLimitBytes: 2000, TrafficUsedBytes: 2000, AssignedSlot: 1, AllowDirect: false,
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

func TestMigrationV4ToV5PreservesProviderReferences(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "upgrade", "v4.db")
	require.NoError(t, ensureSecureParentDir(filepath.Dir(dbPath)))

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, "PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;")
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)

	allMigs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range allMigs {
		if m.version >= 5 {
			continue
		}
		_, err := rawDB.ExecContext(ctx, m.sql)
		require.NoError(t, err, "apply v%d", m.version)
		_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, "2026-01-01T00:00:00.000000000Z")
		require.NoError(t, err)
	}

	ts1 := "2026-04-01T10:00:00.000000000Z"
	ts2 := "2026-04-02T11:30:00.000000000Z"
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, role, agent_addr, public_ipv4, enabled, created_at, updated_at)
		VALUES(10, 'exit-v4', 'exit', '10.250.0.10:9223', '198.51.100.10', 1, ?, ?)`,
		ts1, ts1,
	)
	require.NoError(t, err)

	type legacyProv struct {
		id           int64
		name         string
		kind         string
		configEnc    string
		wantCategory string
	}
	provFixtures := []legacyProv{
		{id: 2, name: "manual-main", kind: "manual", configEnc: "v1:man", wantCategory: "vm"},
		{id: 4, name: "hetzner-eu", kind: "hetzner", configEnc: "v1:hz", wantCategory: "vm"},
		{id: 7, name: "sprintbox-ru", kind: "sprintbox", configEnc: "v1:sb", wantCategory: "vm"},
		{id: 11, name: "cloudflare-dns", kind: "cloudflare", configEnc: "v1:cf", wantCategory: "dns"},
	}
	for _, pf := range provFixtures {
		_, err := rawDB.ExecContext(ctx, `
			INSERT INTO providers(id, name, kind, config_enc, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?)`,
			pf.id, pf.name, pf.kind, pf.configEnc, ts1, ts2,
		)
		require.NoError(t, err)
	}

	type legacyRot struct {
		id         int64
		providerID *int64
		state      string
		oldIPv4    string
		newIPv4    string
		planJSON   string
		rbJSON     string
		errText    string
	}
	p2, p4, p11 := int64(2), int64(4), int64(11)
	rotFixtures := []legacyRot{
		{id: 3, providerID: &p2, state: "completed", oldIPv4: "198.51.100.10", newIPv4: "203.0.113.10", planJSON: `{"p":1}`, rbJSON: `{"r":1}`},
		{id: 8, providerID: &p4, state: "planned", oldIPv4: "203.0.113.10", newIPv4: "203.0.113.11", planJSON: `{"p":2}`, rbJSON: `{}`},
		{id: 12, providerID: &p11, state: "failed", oldIPv4: "203.0.113.10", newIPv4: "203.0.113.12", planJSON: `{"p":3}`, rbJSON: `{"r":3}`, errText: "timeout"},
		{id: 15, providerID: nil, state: "rolled_back", oldIPv4: "203.0.113.10", newIPv4: "203.0.113.13", planJSON: `{}`, rbJSON: `{}`},
	}
	for _, rf := range rotFixtures {
		_, err := rawDB.ExecContext(ctx, `
			INSERT INTO ip_rotations(
				id, node_id, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6,
				plan_json, rollback_json, error, created_at, updated_at
			) VALUES(?, 10, ?, ?, ?, ?, '', '', ?, ?, ?, ?, ?)`,
			rf.id, rf.providerID, rf.state, rf.oldIPv4, rf.newIPv4,
			rf.planJSON, rf.rbJSON, rf.errText, ts1, ts2,
		)
		require.NoError(t, err)
	}
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	// Open with Store to run v4 -> v5 migration with PRAGMA foreign_keys = ON.
	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	// Verify zero foreign-key violations and zero leftover *_legacy tables.
	fkRows, err := st.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	require.NoError(t, err)
	require.False(t, fkRows.Next(), "expected zero foreign_key_check violations")
	require.NoError(t, fkRows.Err())
	require.NoError(t, fkRows.Close())

	for _, legacyTbl := range []string{"providers_legacy", "ip_rotations_legacy"} {
		var cnt int
		require.NoError(t, st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, legacyTbl).Scan(&cnt))
		assert.Zero(t, cnt, "legacy table %s should have been dropped", legacyTbl)
	}
	for _, idxName := range []string{"idx_ip_rotations_node_state", "idx_ip_rotations_created_at"} {
		var cnt int
		require.NoError(t, st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idxName).Scan(&cnt))
		assert.Equal(t, 1, cnt, "index %s should be recreated", idxName)
	}

	// Verify all providers preserved IDs, names, kinds, encrypted configs, timestamps, and backfilled categories.
	for _, pf := range provFixtures {
		got, gErr := st.GetProviderByID(ctx, pf.id)
		require.NoError(t, gErr)
		assert.Equal(t, pf.id, got.ID)
		assert.Equal(t, pf.name, got.Name)
		assert.Equal(t, pf.kind, got.Kind)
		assert.Equal(t, pf.wantCategory, got.Category)
		assert.Equal(t, pf.configEnc, got.ConfigEnc)
		assert.Equal(t, ts1, formatTime(got.CreatedAt))
		assert.Equal(t, ts2, formatTime(got.UpdatedAt))
	}

	// Verify all ip_rotations preserved IDs and provider_id foreign keys losslessly.
	for _, rf := range rotFixtures {
		gotRot, rErr := st.GetIPRotationByID(ctx, rf.id)
		require.NoError(t, rErr)
		assert.Equal(t, rf.id, gotRot.ID)
		assert.Equal(t, int64(10), gotRot.NodeID)
		assert.Equal(t, rf.providerID, gotRot.ProviderID)
		assert.Equal(t, rf.state, gotRot.State)
		assert.Equal(t, rf.oldIPv4, gotRot.OldIPv4)
		assert.Equal(t, rf.newIPv4, gotRot.NewIPv4)
		assert.Equal(t, rf.planJSON, gotRot.PlanJSON)
		assert.Equal(t, rf.rbJSON, gotRot.RollbackJSON)
		assert.Equal(t, rf.errText, gotRot.Error)
		assert.Equal(t, ts1, formatTime(gotRot.CreatedAt))
		assert.Equal(t, ts2, formatTime(gotRot.UpdatedAt))
	}

	// Verify new plugin kinds persist cleanly above max legacy ID and ON DELETE SET NULL still works.
	pluginProv := &Provider{
		Name:      "example-plugin",
		Kind:      "example-vm",
		Category:  "vm",
		ConfigEnc: "v1:plugin",
	}
	require.NoError(t, st.CreateProvider(ctx, pluginProv))
	assert.Greater(t, pluginProv.ID, int64(11))

	pluginRot := &IPRotation{
		NodeID:     10,
		ProviderID: &pluginProv.ID,
		State:      "planned",
		OldIPv4:    "198.51.100.10",
		NewIPv4:    "203.0.113.200",
	}
	require.NoError(t, st.CreateIPRotation(ctx, pluginRot))
	assert.Greater(t, pluginRot.ID, int64(15))

	require.NoError(t, st.DeleteProvider(ctx, pluginProv.ID))
	reloadedRot, err := st.GetIPRotationByID(ctx, pluginRot.ID)
	require.NoError(t, err)
	assert.Nil(t, reloadedRot.ProviderID)
}

func TestMigrationV5ToV6PreservesNodesAndDefaultsPublicDomain(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "upgrade", "v5.db")
	require.NoError(t, ensureSecureParentDir(filepath.Dir(dbPath)))

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, "PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;")
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)

	allMigs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range allMigs {
		if m.version >= 6 {
			continue
		}
		_, err := rawDB.ExecContext(ctx, m.sql)
		require.NoError(t, err, "apply v%d", m.version)
		_, err = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, "2026-01-01T00:00:00.000000000Z")
		require.NoError(t, err)
	}

	ts := "2026-05-01T12:00:00.000000000Z"
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, role, agent_addr, public_ipv4, public_ipv6, reality_sni, enabled, created_at, updated_at)
		VALUES(21, 'relay-v5', 'relay', '10.250.0.21:9223', '198.51.100.21', '2001:db8::21', 'relay.example.com', 1, ?, ?)`,
		ts, ts,
	)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	node, err := st.GetNodeByID(ctx, 21)
	require.NoError(t, err)
	assert.Equal(t, "relay-v5", node.Name)
	assert.Equal(t, "198.51.100.21", node.PublicIPv4)
	assert.Equal(t, "2001:db8::21", node.PublicIPv6)
	assert.Empty(t, node.PublicDomain)

	node.PublicDomain = "relay.example.com"
	require.NoError(t, st.UpdateNode(ctx, node))
	reloaded, err := st.GetNodeByID(ctx, 21)
	require.NoError(t, err)
	assert.Equal(t, "relay.example.com", reloaded.PublicDomain)
}
