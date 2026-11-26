package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func testUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func testHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return hex.EncodeToString(b)
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "data", "test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%q): %v", dbPath, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenFilePermissionsPragmasAndSymlinkRefusal(t *testing.T) {
	base := t.TempDir()
	nestedDir := filepath.Join(base, "state", "db")
	dbPath := filepath.Join(nestedDir, "waygate.db")

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%q): %v", dbPath, err)
	}

	// Verify parent directories created with 0700.
	for _, dir := range []string{filepath.Join(base, "state"), nestedDir} {
		fi, err := os.Lstat(dir)
		if err != nil {
			t.Fatalf("Lstat(%q): %v", dir, err)
		}
		if got := fi.Mode().Perm(); got != 0o700 {
			t.Fatalf("dir %q mode = %04o, want 0700", dir, got)
		}
	}

	// Verify DB file created with 0600.
	fi, err := os.Lstat(dbPath)
	if err != nil {
		t.Fatalf("Lstat(%q): %v", dbPath, err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Fatalf("db file mode = %04o, want 0600", got)
	}

	// Verify WAL, foreign_keys, busy_timeout, synchronous PRAGMAs.
	var journalMode string
	if err := s.db.QueryRow("PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var fk int
	if err := s.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}

	var busyTimeout int
	if err := s.db.QueryRow("PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
		t.Fatalf("PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}

	if err := s.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Refuse symlink as DB path.
	realTarget := filepath.Join(base, "real.db")
	if err := os.WriteFile(realTarget, nil, 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	linkDB := filepath.Join(base, "link.db")
	if err := os.Symlink(realTarget, linkDB); err != nil {
		t.Fatalf("symlink db: %v", err)
	}
	if _, err := Open(linkDB); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Open(symlink db) err = %v, want ErrSymlinkRejected", err)
	}

	// Refuse symlink as parent directory.
	realDir := filepath.Join(base, "realdir")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatalf("mkdir realdir: %v", err)
	}
	linkDir := filepath.Join(base, "linkdir")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if _, err := Open(filepath.Join(linkDir, "waygate.db")); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Open(symlink parent) err = %v, want ErrSymlinkRejected", err)
	}
	if _, err := Open(filepath.Join(linkDir, "sub", "waygate.db")); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Open(symlink ancestor) err = %v, want ErrSymlinkRejected", err)
	}

	// Refuse symlink on -wal sidecar file.
	walTestDir := filepath.Join(base, "walcheck")
	if err := os.Mkdir(walTestDir, 0o700); err != nil {
		t.Fatalf("mkdir walcheck: %v", err)
	}
	walDBPath := filepath.Join(walTestDir, "waygate.db")
	if err := os.Symlink(realTarget, walDBPath+"-wal"); err != nil {
		t.Fatalf("symlink wal: %v", err)
	}
	if _, err := Open(walDBPath); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Open(symlink wal) err = %v, want ErrSymlinkRejected", err)
	}

	// Refuse empty path, NUL byte, and directory target.
	if _, err := Open(""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Open(\"\") err = %v, want ErrInvalidInput", err)
	}
	if _, err := Open("bad\x00path.db"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Open(NUL) err = %v, want ErrInvalidInput", err)
	}
	if _, err := Open(realDir); err == nil {
		t.Fatalf("Open(directory) succeeded, want error")
	}

	// Refuse pre-existing leaf secret directory with mode looser than 0700.
	for _, badMode := range []os.FileMode{0o750, 0o755, 0o777} {
		looseDir := filepath.Join(base, fmt.Sprintf("loose-%04o", badMode))
		if err := os.Mkdir(looseDir, 0o700); err != nil {
			t.Fatalf("mkdir loose: %v", err)
		}
		if err := os.Chmod(looseDir, badMode); err != nil {
			t.Fatalf("chmod %04o: %v", badMode, err)
		}
		if _, err := Open(filepath.Join(looseDir, "waygate.db")); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("Open(dir mode %04o) err = %v, want ErrInsecurePermissions", badMode, err)
		}
	}

	// Verify WAL/SHM sidecar files (when active) have 0600 permissions and hardenExistingRegularFile rejects symlink ancestors.
	walPermDir := filepath.Join(base, "walperms")
	walPermDB := filepath.Join(walPermDir, "waygate.db")
	ws, err := Open(walPermDB)
	if err != nil {
		t.Fatalf("Open(walPermDB): %v", err)
	}
	if err := ws.CreateAdmin(context.Background(), &Admin{Username: "walcheck", PasswordHash: "argon2id$test"}); err != nil {
		t.Fatalf("CreateAdmin walcheck: %v", err)
	}
	for _, sidecar := range []string{walPermDB, walPermDB + "-wal", walPermDB + "-shm"} {
		if sfi, serr := os.Lstat(sidecar); serr == nil {
			if got := sfi.Mode().Perm(); got != 0o600 {
				t.Fatalf("sidecar %s mode = %04o, want 0600", filepath.Base(sidecar), got)
			}
		}
	}
	_ = ws.Close()

	// hardenExistingRegularFile must reject paths traversing a symlink ancestor.
	if err := hardenExistingRegularFile(filepath.Join(linkDir, "real.db"), false); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("hardenExistingRegularFile(symlink ancestor) err = %v, want ErrSymlinkRejected", err)
	}
}

func TestMigrationsSchemaAll15TablesAndReopenIdempotency(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "db", "reopen.db")

	s1, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open #1: %v", err)
	}

	ver, err := s1.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if ver != 3 {
		t.Fatalf("SchemaVersion = %d, want 3", ver)
	}

	expectedTables := []string{
		"schema_migrations",
		"admins",
		"sessions",
		"nodes",
		"users",
		"egress_slots",
		"upstreams",
		"upstream_history",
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
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		existing[name] = true
	}
	_ = rows.Close()

	for _, tbl := range expectedTables {
		if !existing[tbl] {
			t.Errorf("missing expected table %q", tbl)
		}
	}

	// Verify metric_samples(node_id, ts) and v2 ip_checks composite indexes exist.
	for _, idxName := range []string{
		"idx_metric_samples_node_ts",
		"idx_ip_checks_node_ip_family_time",
		"idx_ip_checks_checked_at",
	} {
		var idxCount int
		if err := s1.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idxName).Scan(&idxCount); err != nil {
			t.Fatalf("check index %s: %v", idxName, err)
		}
		if idxCount != 1 {
			t.Fatalf("index %s missing", idxName)
		}
	}

	// Insert a record, close, reopen, verify idempotency and persistence.
	admin := &Admin{Username: "operator", PasswordHash: "argon2id$test-hash-value"}
	if err := s1.CreateAdmin(ctx, admin); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if admin.TOTPLastStep != -1 {
		t.Fatalf("newly created admin TOTPLastStep = %d, want -1", admin.TOTPLastStep)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close #1: %v", err)
	}

	s2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open #2 (reopen): %v", err)
	}
	gotVer, err := s2.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion #2: %v", err)
	}
	if gotVer != 3 {
		t.Fatalf("SchemaVersion after reopen = %d, want 3", gotVer)
	}
	gotAdmin, err := s2.GetAdminByUsername(ctx, "operator")
	if err != nil {
		t.Fatalf("GetAdminByUsername after reopen: %v", err)
	}
	if gotAdmin.ID != admin.ID || gotAdmin.TOTPLastStep != -1 {
		t.Fatalf("admin after reopen = %+v, want ID=%d TOTPLastStep=-1", gotAdmin, admin.ID)
	}

	// Simulate a future migration version and ensure Open fails closed.
	if _, err := s2.db.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(999, ?)`, formatTime(nowUTC())); err != nil {
		t.Fatalf("insert future version: %v", err)
	}
	_ = s2.Close()

	if _, err := Open(dbPath); err == nil {
		t.Fatalf("Open with future schema version succeeded, want error")
	}
}

func TestBackupAtomicVacuumIntoAndSecurity(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	dbPath := filepath.Join(base, "live", "waygate.db")

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	u := &User{
		Username:  "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testHex(t, 16),
		Status:    "active",
	}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	backupDir := filepath.Join(base, "backups", "daily")
	backupPath := filepath.Join(backupDir, "waygate-snap.db")
	if err := s.Backup(ctx, backupPath); err != nil {
		t.Fatalf("Backup #1: %v", err)
	}

	// Verify backup directory is 0700 and backup file is 0600.
	dirInfo, err := os.Lstat(backupDir)
	if err != nil {
		t.Fatalf("Lstat backupDir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("backupDir mode = %04o, want 0700", got)
	}
	fileInfo, err := os.Lstat(backupPath)
	if err != nil {
		t.Fatalf("Lstat backupPath: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("backup file mode = %04o, want 0600", got)
	}

	// Open the backup snapshot independently and verify data integrity.
	snap, err := Open(backupPath)
	if err != nil {
		t.Fatalf("Open backup snapshot: %v", err)
	}
	gotUser, err := snap.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername in backup: %v", err)
	}
	if gotUser.VLESSUUID != u.VLESSUUID {
		t.Fatalf("backup user VLESSUUID = %q, want %q", gotUser.VLESSUUID, u.VLESSUUID)
	}
	_ = snap.Close()

	// Overwrite existing backup atomically after modifying live DB.
	if err := s.AddUserTraffic(ctx, u.ID, 4096); err != nil {
		t.Fatalf("AddUserTraffic: %v", err)
	}
	if err := s.Backup(ctx, backupPath); err != nil {
		t.Fatalf("Backup #2 overwrite: %v", err)
	}
	snap2, err := Open(backupPath)
	if err != nil {
		t.Fatalf("Open backup #2: %v", err)
	}
	gotUser2, err := snap2.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername in backup #2: %v", err)
	}
	if gotUser2.TrafficUsedBytes != 4096 {
		t.Fatalf("backup #2 traffic = %d, want 4096", gotUser2.TrafficUsedBytes)
	}
	_ = snap2.Close()

	// Refuse backup to live DB path or in-memory SQLite targets.
	if err := s.Backup(ctx, dbPath); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Backup(live path) err = %v, want ErrInvalidInput", err)
	}
	for _, memDest := range []string{":memory:", "file::memory:?cache=shared", "snap.db?mode=memory"} {
		if err := s.Backup(ctx, memDest); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Backup(%q) err = %v, want ErrInvalidInput", memDest, err)
		}
	}

	// Refuse backup to symlink file or symlink directory.
	target := filepath.Join(base, "victim.db")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write victim: %v", err)
	}
	symFile := filepath.Join(base, "sym-backup.db")
	if err := os.Symlink(target, symFile); err != nil {
		t.Fatalf("symlink file: %v", err)
	}
	if err := s.Backup(ctx, symFile); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Backup(symlink file) err = %v, want ErrSymlinkRejected", err)
	}

	symDir := filepath.Join(base, "sym-dir")
	if err := os.Symlink(backupDir, symDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if err := s.Backup(ctx, filepath.Join(symDir, "out.db")); !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("Backup(symlink dir) err = %v, want ErrSymlinkRejected", err)
	}

	// Refuse backup into pre-existing 0755 leaf directory.
	looseBackupDir := filepath.Join(base, "loose-backup")
	if err := os.Mkdir(looseBackupDir, 0o700); err != nil {
		t.Fatalf("mkdir looseBackupDir: %v", err)
	}
	if err := os.Chmod(looseBackupDir, 0o755); err != nil {
		t.Fatalf("chmod looseBackupDir: %v", err)
	}
	if err := s.Backup(ctx, filepath.Join(looseBackupDir, "out.db")); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("Backup(0755 dir) err = %v, want ErrInsecurePermissions", err)
	}
}

func TestAdminsAndSessionsCRUD(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	admin := &Admin{
		Username:      "admin",
		PasswordHash:  "argon2id$v19$placeholder",
		TOTPSecretEnc: "v1:opaque-encrypted-totp-payload",
		TOTPEnabled:   false,
	}
	if err := s.CreateAdmin(ctx, admin); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if err := s.CreateAdmin(ctx, &Admin{Username: "admin", PasswordHash: "other"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate admin err = %v, want ErrConflict", err)
	}

	got, err := s.GetAdminByID(ctx, admin.ID)
	if err != nil || got.TOTPSecretEnc != "v1:opaque-encrypted-totp-payload" {
		t.Fatalf("GetAdminByID = (%+v, %v)", got, err)
	}
	if err := s.UpdateAdminPassword(ctx, admin.ID, "argon2id$v19$updated"); err != nil {
		t.Fatalf("UpdateAdminPassword: %v", err)
	}
	if err := s.UpdateAdminTOTP(ctx, admin.ID, "v1:rotated-totp", true, `["h1","h2"]`); err != nil {
		t.Fatalf("UpdateAdminTOTP: %v", err)
	}
	admins, err := s.ListAdmins(ctx)
	if err != nil || len(admins) != 1 || !admins[0].TOTPEnabled || admins[0].PasswordHash != "argon2id$v19$updated" {
		t.Fatalf("ListAdmins = (%+v, %v)", admins, err)
	}

	// Sessions CRUD + FK enforcement + expired cleanup.
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	expiredSess := &Session{
		AdminID:    admin.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		ExpiresAt:  baseTime.Add(-time.Minute),
		LastSeenAt: baseTime.Add(-time.Hour),
		CreatedAt:  baseTime.Add(-time.Hour),
	}
	activeSess := &Session{
		AdminID:    admin.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		ExpiresAt:  baseTime.Add(time.Hour),
		LastSeenAt: baseTime,
		CreatedAt:  baseTime,
	}
	if err := s.CreateSession(ctx, expiredSess); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}
	if err := s.CreateSession(ctx, activeSess); err != nil {
		t.Fatalf("CreateSession active: %v", err)
	}
	// FK check: non-existent admin must fail.
	if err := s.CreateSession(ctx, &Session{
		AdminID:   9999,
		TokenHash: testHex(t, 32),
		CSRFToken: testHex(t, 16),
		ExpiresAt: baseTime.Add(time.Hour),
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("session with bad FK err = %v, want ErrInvalidInput", err)
	}

	gotSess, err := s.GetSessionByTokenHash(ctx, activeSess.TokenHash)
	if err != nil || gotSess.ID != activeSess.ID {
		t.Fatalf("GetSessionByTokenHash = (%+v, %v)", gotSess, err)
	}
	newSeen := baseTime.Add(5 * time.Minute)
	if err := s.TouchSession(ctx, activeSess.ID, newSeen); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	gotSess, err = s.GetSessionByTokenHash(ctx, activeSess.TokenHash)
	if err != nil || !gotSess.LastSeenAt.Equal(newSeen) {
		t.Fatalf("LastSeenAt = %v, want %v (err=%v)", gotSess.LastSeenAt, newSeen, err)
	}

	deleted, err := s.DeleteExpiredSessions(ctx, baseTime)
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteExpiredSessions = (%d, %v), want (1, nil)", deleted, err)
	}
	remaining, err := s.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(remaining) != 1 || remaining[0].ID != activeSess.ID {
		t.Fatalf("ListSessionsByAdminID = (%+v, %v)", remaining, err)
	}

	// Deleting admin cascades to sessions.
	if err := s.DeleteAdmin(ctx, admin.ID); err != nil {
		t.Fatalf("DeleteAdmin: %v", err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, activeSess.TokenHash); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session after admin delete err = %v, want ErrNotFound", err)
	}
}

func TestNodesUsersSlotsUpstreamsAndHistoryCRUD(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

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
	if err := s.CreateNode(ctx, exitNode); err != nil {
		t.Fatalf("CreateNode exit: %v", err)
	}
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
	if err := s.CreateNode(ctx, relayNode); err != nil {
		t.Fatalf("CreateNode relay: %v", err)
	}
	// CHECK constraint: invalid role rejected.
	if err := s.CreateNode(ctx, &Node{Name: "bad", Role: "gateway", AgentAddr: "10.250.0.9:9223"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid role err = %v, want ErrInvalidInput", err)
	}

	relays, err := s.ListNodes(ctx, NodeFilter{Role: "relay", EnabledOnly: true})
	if err != nil || len(relays) != 1 || relays[0].Name != "relay-1" {
		t.Fatalf("ListNodes(relay) = (%+v, %v)", relays, err)
	}
	seenAt := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	if err := s.UpdateNodeStatus(ctx, exitNode.ID, seenAt, "25.1.0", "abc123", ""); err != nil {
		t.Fatalf("UpdateNodeStatus: %v", err)
	}
	if err := s.UpdateNodeIPs(ctx, relayNode.ID, "192.0.2.20", "2001:db8::20"); err != nil {
		t.Fatalf("UpdateNodeIPs: %v", err)
	}
	gotRelay, err := s.GetNodeByName(ctx, "relay-1")
	if err != nil || gotRelay.PublicIPv4 != "192.0.2.20" || gotRelay.PublicIPv6 != "2001:db8::20" {
		t.Fatalf("GetNodeByName after IP update = (%+v, %v)", gotRelay, err)
	}

	// Users CRUD + lookups + traffic add/reset + token rotation.
	exp := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	u := &User{
		Username:             "bob",
		VLESSUUID:            testUUID(t),
		SubToken:             testHex(t, 16),
		Status:               "active",
		TrafficLimitBytes:    1024 * 1024,
		TrafficResetStrategy: "month",
		ExpireAt:             &exp,
		AssignedSlot:         1,
		AllowDirect:          true,
		Note:                 "primary device",
	}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := s.GetUserBySubToken(ctx, u.SubToken); err != nil {
		t.Fatalf("GetUserBySubToken: %v", err)
	}
	if _, err := s.GetUserByVLESSUUID(ctx, u.VLESSUUID); err != nil {
		t.Fatalf("GetUserByVLESSUUID: %v", err)
	}
	if err := s.AddUserTraffic(ctx, u.ID, 500); err != nil {
		t.Fatalf("AddUserTraffic: %v", err)
	}
	if err := s.AddUserTrafficByUsername(ctx, "bob", 700); err != nil {
		t.Fatalf("AddUserTrafficByUsername: %v", err)
	}
	if err := s.AddUserTraffic(ctx, u.ID, -1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("negative traffic err = %v, want ErrInvalidInput", err)
	}
	gotUser, err := s.GetUserByID(ctx, u.ID)
	if err != nil || gotUser.TrafficUsedBytes != 1200 {
		t.Fatalf("traffic_used_bytes = %d (err=%v), want 1200", gotUser.TrafficUsedBytes, err)
	}
	resetAt := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	if err := s.ResetUserTraffic(ctx, u.ID, resetAt); err != nil {
		t.Fatalf("ResetUserTraffic: %v", err)
	}
	newTok := testHex(t, 16)
	if err := s.RotateUserSubToken(ctx, u.ID, newTok); err != nil {
		t.Fatalf("RotateUserSubToken: %v", err)
	}
	gotUser, err = s.GetUserBySubToken(ctx, newTok)
	if err != nil || gotUser.TrafficUsedBytes != 0 || gotUser.LastResetAt == nil || !gotUser.LastResetAt.Equal(resetAt) {
		t.Fatalf("user after reset+rotate = (%+v, %v)", gotUser, err)
	}
	slotOne := 1
	listedUsers, err := s.ListUsers(ctx, UserFilter{Status: "active", AssignedSlot: &slotOne})
	if err != nil || len(listedUsers) != 1 {
		t.Fatalf("ListUsers = (%+v, %v)", listedUsers, err)
	}

	// Upstreams, EgressSlots, and UpstreamHistory.
	up := &Upstream{
		Slot:        1,
		Name:        "eu-socks",
		Protocol:    "socks",
		ConfigEnc:   "v1:opaque-upstream-config",
		SummaryJSON: `{"protocol":"socks","host":"203.0.113.50","port":1080}`,
	}
	if err := s.CreateUpstream(ctx, up); err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	if err := s.CreateUpstream(ctx, &Upstream{Slot: 1, Name: "bad", Protocol: "ftp", ConfigEnc: "v1:x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid upstream protocol err = %v, want ErrInvalidInput", err)
	}
	probeAt := time.Date(2026, 6, 1, 16, 0, 0, 0, time.UTC)
	if err := s.UpdateUpstreamProbe(ctx, up.ID, true, 42, "203.0.113.99", probeAt, ""); err != nil {
		t.Fatalf("UpdateUpstreamProbe: %v", err)
	}
	gotUp, err := s.GetUpstreamByID(ctx, up.ID)
	if err != nil || gotUp.LastProbeOK == nil || !*gotUp.LastProbeOK || gotUp.LastProbeRTTMs != 42 {
		t.Fatalf("GetUpstreamByID = (%+v, %v)", gotUp, err)
	}

	slot0 := &EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}
	slot1 := &EgressSlot{Slot: 1, Mode: "upstream", ActiveUpstreamID: &up.ID, TransitUUID: testUUID(t), Label: "EU"}
	if err := s.UpsertEgressSlot(ctx, slot0); err != nil {
		t.Fatalf("UpsertEgressSlot 0: %v", err)
	}
	if err := s.UpsertEgressSlot(ctx, slot1); err != nil {
		t.Fatalf("UpsertEgressSlot 1: %v", err)
	}
	// Upsert update works cleanly.
	slot1.Label = "EU Updated"
	if err := s.UpsertEgressSlot(ctx, slot1); err != nil {
		t.Fatalf("UpsertEgressSlot 1 update: %v", err)
	}
	slots, err := s.ListEgressSlots(ctx)
	if err != nil || len(slots) != 2 || slots[1].Label != "EU Updated" {
		t.Fatalf("ListEgressSlots = (%+v, %v)", slots, err)
	}

	hist1 := &UpstreamHistory{Slot: 1, UpstreamID: nil, Mode: "blackhole", AppliedBy: "admin", AppliedAt: probeAt}
	hist2 := &UpstreamHistory{Slot: 1, UpstreamID: &up.ID, Mode: "upstream", AppliedBy: "admin", AppliedAt: probeAt.Add(time.Minute)}
	if err := s.AppendUpstreamHistory(ctx, hist1); err != nil {
		t.Fatalf("AppendUpstreamHistory #1: %v", err)
	}
	if err := s.AppendUpstreamHistory(ctx, hist2); err != nil {
		t.Fatalf("AppendUpstreamHistory #2: %v", err)
	}
	hist, err := s.ListUpstreamHistory(ctx, 1, 10)
	if err != nil || len(hist) != 2 || hist[0].Mode != "upstream" || hist[1].Mode != "blackhole" {
		t.Fatalf("ListUpstreamHistory = (%+v, %v)", hist, err)
	}

	// Deleting upstream sets egress_slots.active_upstream_id to NULL (ON DELETE SET NULL).
	if err := s.DeleteUpstream(ctx, up.ID); err != nil {
		t.Fatalf("DeleteUpstream: %v", err)
	}
	gotSlot1, err := s.GetEgressSlot(ctx, 1)
	if err != nil || gotSlot1.ActiveUpstreamID != nil {
		t.Fatalf("slot 1 after upstream delete = (%+v, %v), want nil ActiveUpstreamID", gotSlot1, err)
	}
}

func TestMetricsAlertsIPChecksProvidersRotationsAndAuditCRUD(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	node := &Node{
		Name:       "exit-ops",
		Role:       "exit",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.20",
		PublicIPv6: "2001:db8::20",
		Enabled:    true,
	}
	if err := s.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	// Metric samples: insert across 2 buckets (bucket=60s: 1020..1079 and 1080..1139), query raw + aggregated + prune.
	samples := []MetricSample{
		{NodeID: node.ID, TS: 1020, CPUPct: 20, MemUsedBytes: 100, MemTotalBytes: 1000, NetRxBps: 500, NetTxBps: 300, DiskUsedPct: 40, Load1: 0.5, XrayUp: true, ActiveUsers: 3},
		{NodeID: node.ID, TS: 1040, CPUPct: 40, MemUsedBytes: 300, MemTotalBytes: 1000, NetRxBps: 700, NetTxBps: 500, DiskUsedPct: 40, Load1: 1.5, XrayUp: true, ActiveUsers: 5},
		{NodeID: node.ID, TS: 1080, CPUPct: 80, MemUsedBytes: 500, MemTotalBytes: 1000, NetRxBps: 900, NetTxBps: 700, DiskUsedPct: 42, Load1: 2.0, XrayUp: false, ActiveUsers: 1},
	}
	for i := range samples {
		if err := s.InsertMetricSample(ctx, &samples[i]); err != nil {
			t.Fatalf("InsertMetricSample[%d]: %v", i, err)
		}
	}
	raw, err := s.ListMetricSamples(ctx, node.ID, 1020, 1100)
	if err != nil || len(raw) != 3 {
		t.Fatalf("ListMetricSamples = (%d, %v), want 3", len(raw), err)
	}
	buckets, err := s.QueryAggregatedMetrics(ctx, node.ID, 1020, 1100, 60)
	if err != nil || len(buckets) != 2 {
		t.Fatalf("QueryAggregatedMetrics = (%+v, %v), want 2 buckets", buckets, err)
	}
	if buckets[0].BucketTS != 1020 || buckets[0].SampleCount != 2 || buckets[0].AvgCPUPct != 30 || buckets[0].MaxCPUPct != 40 || buckets[0].MaxActiveUsers != 5 {
		t.Fatalf("unexpected bucket[0]: %+v", buckets[0])
	}
	if buckets[1].BucketTS != 1080 || buckets[1].SampleCount != 1 || buckets[1].XrayUpRatio != 0 {
		t.Fatalf("unexpected bucket[1]: %+v", buckets[1])
	}
	pruned, err := s.PruneMetricSamples(ctx, 1060)
	if err != nil || pruned != 2 {
		t.Fatalf("PruneMetricSamples = (%d, %v), want 2", pruned, err)
	}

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
	if err := s.CreateAlertRule(ctx, rule); err != nil {
		t.Fatalf("CreateAlertRule: %v", err)
	}
	if err := s.CreateAlertRule(ctx, &AlertRule{Name: "bad-op", Metric: "cpu_pct", Operator: "!="}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad alert operator err = %v, want ErrInvalidInput", err)
	}
	muteUntil := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	if err := s.SetAlertRuleMute(ctx, rule.ID, &muteUntil); err != nil {
		t.Fatalf("SetAlertRuleMute: %v", err)
	}
	gotRule, err := s.GetAlertRuleByName(ctx, "high-cpu")
	if err != nil || gotRule.MutedUntil == nil || !gotRule.MutedUntil.Equal(muteUntil) {
		t.Fatalf("GetAlertRuleByName = (%+v, %v)", gotRule, err)
	}

	ev := &AlertEvent{
		RuleID:  rule.ID,
		NodeID:  &node.ID,
		State:   "firing",
		Value:   92.5,
		Message: "CPU above threshold",
	}
	if err := s.CreateAlertEvent(ctx, ev); err != nil {
		t.Fatalf("CreateAlertEvent: %v", err)
	}
	firing, err := s.GetFiringAlertEvent(ctx, rule.ID, &node.ID)
	if err != nil || firing.ID != ev.ID {
		t.Fatalf("GetFiringAlertEvent = (%+v, %v)", firing, err)
	}
	resAt := time.Now().UTC()
	if err := s.ResolveAlertEvent(ctx, ev.ID, resAt); err != nil {
		t.Fatalf("ResolveAlertEvent: %v", err)
	}
	if _, err := s.GetFiringAlertEvent(ctx, rule.ID, &node.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetFiringAlertEvent after resolve err = %v, want ErrNotFound", err)
	}
	resolved, err := s.ListAlertEvents(ctx, "resolved", 10)
	if err != nil || len(resolved) != 1 || resolved[0].ResolvedAt == nil {
		t.Fatalf("ListAlertEvents(resolved) = (%+v, %v)", resolved, err)
	}

	// IP checks (list + latest per family + prune).
	t1 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	checks := []IPCheck{
		{NodeID: node.ID, IP: "198.51.100.20", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "timeout", CheckedAt: t1},
		{NodeID: node.ID, IP: "198.51.100.20", Family: "ipv4", Port: 443, OK: true, RTTMs: 18, Detail: "ok", CheckedAt: t2},
		{NodeID: node.ID, IP: "2001:db8::20", Family: "ipv6", Port: 443, OK: true, RTTMs: 22, Detail: "ok", CheckedAt: t1},
	}
	for i := range checks {
		if err := s.InsertIPCheck(ctx, &checks[i]); err != nil {
			t.Fatalf("InsertIPCheck[%d]: %v", i, err)
		}
	}
	latest, err := s.GetLatestIPChecks(ctx, node.ID)
	if err != nil || len(latest) != 2 {
		t.Fatalf("GetLatestIPChecks = (%+v, %v), want 2", latest, err)
	}
	if latest[0].Family != "ipv4" || !latest[0].OK || latest[0].RTTMs != 18 {
		t.Fatalf("latest ipv4 = %+v, want ok=true rtt=18", latest[0])
	}
	prunedChecks, err := s.PruneIPChecks(ctx, t2)
	if err != nil || prunedChecks != 2 {
		t.Fatalf("PruneIPChecks = (%d, %v), want 2", prunedChecks, err)
	}

	// Providers & IP rotations.
	prov := &Provider{
		Name:      "cf-dns",
		Kind:      "cloudflare",
		ConfigEnc: "v1:opaque-provider-config",
	}
	if err := s.CreateProvider(ctx, prov); err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if err := s.CreateProvider(ctx, &Provider{Name: "bad", Kind: "unknown"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid provider kind err = %v, want ErrInvalidInput", err)
	}
	prov.ConfigEnc = "v1:opaque-provider-config-v2"
	if err := s.UpdateProvider(ctx, prov); err != nil {
		t.Fatalf("UpdateProvider: %v", err)
	}

	rot := &IPRotation{
		NodeID:       node.ID,
		ProviderID:   &prov.ID,
		State:        "planned",
		OldIPv4:      "198.51.100.20",
		NewIPv4:      "198.51.100.21",
		PlanJSON:     `{"step":"gate"}`,
		RollbackJSON: `{"old_ipv4":"198.51.100.20"}`,
	}
	if err := s.CreateIPRotation(ctx, rot); err != nil {
		t.Fatalf("CreateIPRotation: %v", err)
	}
	rot.State = "completed"
	if err := s.UpdateIPRotation(ctx, rot); err != nil {
		t.Fatalf("UpdateIPRotation: %v", err)
	}
	gotRot, err := s.GetIPRotationByID(ctx, rot.ID)
	if err != nil || gotRot.State != "completed" || gotRot.NewIPv4 != "198.51.100.21" {
		t.Fatalf("GetIPRotationByID = (%+v, %v)", gotRot, err)
	}
	rots, err := s.ListIPRotations(ctx, &node.ID, 10)
	if err != nil || len(rots) != 1 {
		t.Fatalf("ListIPRotations = (%+v, %v)", rots, err)
	}

	// Audit log.
	if err := s.AppendAuditLog(ctx, &AuditLog{
		Actor:      "admin",
		Action:     "ip.rotate",
		TargetKind: "node",
		TargetID:   "exit-ops",
		MetaJSON:   `{"new_ipv4":"198.51.100.21"}`,
	}); err != nil {
		t.Fatalf("AppendAuditLog: %v", err)
	}
	audits, err := s.ListAuditLogs(ctx, AuditLogFilter{Actor: "admin", TargetKind: "node", Limit: 10})
	if err != nil || len(audits) != 1 || audits[0].Action != "ip.rotate" {
		t.Fatalf("ListAuditLogs = (%+v, %v)", audits, err)
	}
}

func TestStoreConcurrentAccessRaceSafe(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "db", "concurrent.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if err := s.AppendAuditLog(ctx, &AuditLog{
					Actor:      "worker",
					Action:     "ping",
					TargetKind: "test",
					TargetID:   fmt.Sprintf("%d-%d", idx, j),
				}); err != nil {
					errs <- err
					return
				}
				if _, err := s.ListAuditLogs(ctx, AuditLogFilter{Limit: 10}); err != nil {
					errs <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent store error: %v", err)
	}
	all, err := s.ListAuditLogs(ctx, AuditLogFilter{Limit: 100})
	if err != nil || len(all) != 40 {
		t.Fatalf("total audit rows = (%d, %v), want 40", len(all), err)
	}
}

func TestGetLatestMetricSample(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	node1 := &Node{Name: "exit-m1", Role: "exit", AgentAddr: "10.250.0.11:9223", PublicIPv4: "198.51.100.11", Enabled: true}
	node2 := &Node{Name: "exit-m2", Role: "exit", AgentAddr: "10.250.0.12:9223", PublicIPv4: "198.51.100.12", Enabled: true}
	if err := s.CreateNode(ctx, node1); err != nil {
		t.Fatalf("CreateNode node1: %v", err)
	}
	if err := s.CreateNode(ctx, node2); err != nil {
		t.Fatalf("CreateNode node2: %v", err)
	}

	// Empty table and non-existent node return ErrNotFound.
	if _, err := s.GetLatestMetricSample(ctx, node1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetLatestMetricSample(empty) err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetLatestMetricSample(ctx, 99999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetLatestMetricSample(missing node) err = %v, want ErrNotFound", err)
	}

	// Insert out-of-order timestamps + tie-break on identical ts + newer sample on another node.
	s1 := &MetricSample{NodeID: node1.ID, TS: 2000, CPUPct: 25.5, MemUsedBytes: 1024, MemTotalBytes: 4096, NetRxBps: 100, NetTxBps: 200, DiskUsedPct: 30.0, Load1: 0.4, XrayUp: true, ActiveUsers: 2}
	s2 := &MetricSample{NodeID: node1.ID, TS: 1500, CPUPct: 10.0, MemUsedBytes: 512, MemTotalBytes: 4096, NetRxBps: 50, NetTxBps: 60, DiskUsedPct: 29.0, Load1: 0.2, XrayUp: false, ActiveUsers: 0}
	s3 := &MetricSample{NodeID: node1.ID, TS: 2000, CPUPct: 55.25, MemUsedBytes: 2048, MemTotalBytes: 4096, NetRxBps: 300, NetTxBps: 400, DiskUsedPct: 31.5, Load1: 1.2, XrayUp: true, ActiveUsers: 7}
	sOther := &MetricSample{NodeID: node2.ID, TS: 9000, CPUPct: 99.0, MemUsedBytes: 3900, MemTotalBytes: 4096, NetRxBps: 999, NetTxBps: 999, DiskUsedPct: 90.0, Load1: 4.5, XrayUp: false, ActiveUsers: 15}
	for _, sample := range []*MetricSample{s1, s2, s3, sOther} {
		if err := s.InsertMetricSample(ctx, sample); err != nil {
			t.Fatalf("InsertMetricSample: %v", err)
		}
	}

	// Tie-break on TS=2000 must select s3 (higher ID) and ignore node2's TS=9000.
	latest1, err := s.GetLatestMetricSample(ctx, node1.ID)
	if err != nil {
		t.Fatalf("GetLatestMetricSample(node1): %v", err)
	}
	if latest1.ID != s3.ID || latest1.NodeID != node1.ID || latest1.TS != 2000 ||
		latest1.CPUPct != 55.25 || latest1.MemUsedBytes != 2048 || latest1.MemTotalBytes != 4096 ||
		latest1.NetRxBps != 300 || latest1.NetTxBps != 400 || latest1.DiskUsedPct != 31.5 ||
		latest1.Load1 != 1.2 || !latest1.XrayUp || latest1.ActiveUsers != 7 {
		t.Fatalf("unexpected latest1: %+v, want %+v", latest1, s3)
	}

	latest2, err := s.GetLatestMetricSample(ctx, node2.ID)
	if err != nil {
		t.Fatalf("GetLatestMetricSample(node2): %v", err)
	}
	if latest2.ID != sOther.ID || latest2.TS != 9000 || latest2.XrayUp {
		t.Fatalf("unexpected latest2: %+v, want %+v", latest2, sOther)
	}
}

func TestMigrationV1ToV2UpgradeAndAdvanceAdminTOTPLastStep(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "upgrade")
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbPath := filepath.Join(dbDir, "v1.db")

	// Bootstrap a v1-only SQLite database to verify clean live upgrade from v1 -> v2.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open v1: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		t.Fatalf("loadEmbeddedMigrations: %v", err)
	}
	if _, err := rawDB.Exec(migs[0].sql); err != nil {
		t.Fatalf("v1 sql: %v", err)
	}
	nowStr := formatTime(nowUTC())
	if _, err := rawDB.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?)`, nowStr); err != nil {
		t.Fatalf("record v1: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO admins(username, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at) VALUES('legacy', 'argon2id$test', 'v1:sec', 1, '[]', ?, ?)`,
		nowStr, nowStr,
	); err != nil {
		t.Fatalf("insert v1 admin: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw v1 db: %v", err)
	}
	if err := os.Chmod(dbPath, 0o600); err != nil {
		t.Fatalf("chmod v1 db: %v", err)
	}

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(v1 db): %v", err)
	}
	defer s.Close()

	ver, err := s.SchemaVersion(ctx)
	if err != nil || ver != 3 {
		t.Fatalf("SchemaVersion after upgrade = (%d, %v), want (3, nil)", ver, err)
	}
	adm, err := s.GetAdminByUsername(ctx, "legacy")
	if err != nil {
		t.Fatalf("GetAdminByUsername(legacy): %v", err)
	}
	if adm.TOTPLastStep != -1 {
		t.Fatalf("upgraded admin TOTPLastStep = %d, want -1", adm.TOTPLastStep)
	}

	// Input validation & unknown admin checks.
	if _, err := s.AdvanceAdminTOTPLastStep(ctx, 0, 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("adminID=0 err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, -1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("step=-1 err = %v, want ErrInvalidInput", err)
	}
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, 99999, 10); err != nil || ok {
		t.Fatalf("unknown admin = (%v, %v), want (false, nil)", ok, err)
	}

	// Step 0 advances from -1; replay of 0 fails; step 500 advances; replay of 500 or 499 fails.
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 0); err != nil || !ok {
		t.Fatalf("advance to 0 = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 0); err != nil || ok {
		t.Fatalf("replay 0 = (%v, %v), want (false, nil)", ok, err)
	}
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 500); err != nil || !ok {
		t.Fatalf("advance to 500 = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 500); err != nil || ok {
		t.Fatalf("replay 500 = (%v, %v), want (false, nil)", ok, err)
	}
	if ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 499); err != nil || ok {
		t.Fatalf("earlier step 499 = (%v, %v), want (false, nil)", ok, err)
	}

	// Concurrent race on the same step: strictly ONE caller may succeed.
	const workers = 10
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := s.AdvanceAdminTOTPLastStep(ctx, adm.ID, 600)
			if err != nil {
				t.Errorf("concurrent AdvanceAdminTOTPLastStep: %v", err)
				return
			}
			if ok {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("concurrent wins for step 600 = %d, want exactly 1", wins.Load())
	}

	// UpdateAdminTOTP with enabled=true preserves totp_last_step; enabled=false resets it to -1.
	if err := s.UpdateAdminTOTP(ctx, adm.ID, "v1:sec", true, "v1:hashes"); err != nil {
		t.Fatalf("UpdateAdminTOTP enabled=true: %v", err)
	}
	afterKeep, err := s.GetAdminByID(ctx, adm.ID)
	if err != nil || afterKeep.TOTPLastStep != 600 {
		t.Fatalf("TOTPLastStep after enabled=true update = %d (err=%v), want 600", afterKeep.TOTPLastStep, err)
	}
	if err := s.UpdateAdminTOTP(ctx, adm.ID, "", false, "[]"); err != nil {
		t.Fatalf("UpdateAdminTOTP enabled=false: %v", err)
	}
	afterReset, err := s.GetAdminByID(ctx, adm.ID)
	if err != nil || afterReset.TOTPLastStep != -1 {
		t.Fatalf("TOTPLastStep after enabled=false update = %d (err=%v), want -1", afterReset.TOTPLastStep, err)
	}
}

func TestNodeTargetedStatusAndErrorUpdates(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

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
	if err := s.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	// UpdateNodeRuntimeStatus must update runtime metadata WITHOUT touching last_error or admin config.
	seenAt := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	if err := s.UpdateNodeRuntimeStatus(ctx, node.ID, seenAt, "25.2.0", "hash-v2"); err != nil {
		t.Fatalf("UpdateNodeRuntimeStatus: %v", err)
	}
	got, err := s.GetNodeByID(ctx, node.ID)
	if err != nil {
		t.Fatalf("GetNodeByID: %v", err)
	}
	if got.LastSeenAt == nil || !got.LastSeenAt.Equal(seenAt) || got.LastXrayVersion != "25.2.0" || got.LastConfigHash != "hash-v2" {
		t.Fatalf("runtime fields not updated: %+v", got)
	}
	if got.LastError != "initial-error" {
		t.Fatalf("UpdateNodeRuntimeStatus clobbered last_error: got %q, want %q", got.LastError, "initial-error")
	}
	if got.PublicIPv4 != "198.51.100.50" || got.RealitySNI != "target.example.com" || !got.Enabled {
		t.Fatalf("UpdateNodeRuntimeStatus modified admin config columns: %+v", got)
	}

	// UpdateNodeLastError must update ONLY last_error without touching runtime or admin columns.
	if err := s.UpdateNodeLastError(ctx, node.ID, "dial tcp 10.250.0.50:9223: timeout"); err != nil {
		t.Fatalf("UpdateNodeLastError set: %v", err)
	}
	got, err = s.GetNodeByID(ctx, node.ID)
	if err != nil {
		t.Fatalf("GetNodeByID after error: %v", err)
	}
	if got.LastError != "dial tcp 10.250.0.50:9223: timeout" {
		t.Fatalf("LastError = %q", got.LastError)
	}
	if got.LastSeenAt == nil || !got.LastSeenAt.Equal(seenAt) || got.LastXrayVersion != "25.2.0" || got.LastConfigHash != "hash-v2" || !got.Enabled {
		t.Fatalf("UpdateNodeLastError clobbered runtime/config fields: %+v", got)
	}

	// Clearing last_error works cleanly.
	if err := s.UpdateNodeLastError(ctx, node.ID, ""); err != nil {
		t.Fatalf("UpdateNodeLastError clear: %v", err)
	}
	got, err = s.GetNodeByID(ctx, node.ID)
	if err != nil || got.LastError != "" || got.LastConfigHash != "hash-v2" {
		t.Fatalf("after clear: node=%+v err=%v", got, err)
	}

	// Non-existent node ID fails closed with ErrNotFound.
	if err := s.UpdateNodeLastError(ctx, 99999, "err"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateNodeLastError missing err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateNodeRuntimeStatus(ctx, 99999, seenAt, "25.2.0", "h"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateNodeRuntimeStatus missing err = %v, want ErrNotFound", err)
	}
}

func TestListAllIPChecksAndLatestIndexPlan(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	n1 := &Node{Name: "exit-ip1", Role: "exit", AgentAddr: "10.250.0.61:9223", PublicIPv4: "198.51.100.61", Enabled: true}
	n2 := &Node{Name: "exit-ip2", Role: "exit", AgentAddr: "10.250.0.62:9223", PublicIPv4: "198.51.100.62", Enabled: true}
	if err := s.CreateNode(ctx, n1); err != nil {
		t.Fatalf("CreateNode n1: %v", err)
	}
	if err := s.CreateNode(ctx, n2); err != nil {
		t.Fatalf("CreateNode n2: %v", err)
	}

	base := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	seed := []IPCheck{
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "old", CheckedAt: base},
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: true, RTTMs: 11, Detail: "tie-first", CheckedAt: base.Add(time.Minute)},
		{NodeID: n1.ID, IP: "198.51.100.61", Family: "ipv4", Port: 443, OK: true, RTTMs: 12, Detail: "tie-winner", CheckedAt: base.Add(time.Minute)},
		{NodeID: n1.ID, IP: "2001:db8::61", Family: "ipv6", Port: 443, OK: true, RTTMs: 25, Detail: "v6-ok", CheckedAt: base.Add(30 * time.Second)},
		{NodeID: n2.ID, IP: "198.51.100.62", Family: "ipv4", Port: 443, OK: false, RTTMs: 0, Detail: "n2-fail", CheckedAt: base.Add(2 * time.Minute)},
	}
	for i := range seed {
		if err := s.InsertIPCheck(ctx, &seed[i]); err != nil {
			t.Fatalf("InsertIPCheck[%d]: %v", i, err)
		}
	}

	// Verify GetLatestIPChecks tie-breaks by (checked_at DESC, id DESC) and orders by (family ASC, ip ASC).
	latest, err := s.GetLatestIPChecks(ctx, n1.ID)
	if err != nil || len(latest) != 2 {
		t.Fatalf("GetLatestIPChecks = (%+v, %v), want 2", latest, err)
	}
	if latest[0].Family != "ipv4" || latest[0].Detail != "tie-winner" || latest[0].RTTMs != 12 {
		t.Fatalf("latest[0] = %+v, want ipv4 tie-winner rtt=12", latest[0])
	}
	if latest[1].Family != "ipv6" || latest[1].IP != "2001:db8::61" {
		t.Fatalf("latest[1] = %+v, want ipv6 2001:db8::61", latest[1])
	}

	// Verify SQLite query planner uses idx_ip_checks_node_ip_family_time for GetLatestIPChecks.
	rows, err := s.db.QueryContext(ctx, `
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
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	var planLines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			_ = rows.Close()
			t.Fatalf("scan query plan: %v", err)
		}
		planLines = append(planLines, detail)
	}
	_ = rows.Close()
	joinedPlan := strings.Join(planLines, "\n")
	if !strings.Contains(joinedPlan, "idx_ip_checks_node_ip_family_time") {
		t.Fatalf("expected GetLatestIPChecks plan to use idx_ip_checks_node_ip_family_time, got:\n%s", joinedPlan)
	}

	// Verify ListAllIPChecks returns rows across ALL nodes sorted by (checked_at DESC, id DESC).
	allTop3, err := s.ListAllIPChecks(ctx, 3)
	if err != nil || len(allTop3) != 3 {
		t.Fatalf("ListAllIPChecks(3) = (%d, %v), want 3", len(allTop3), err)
	}
	if allTop3[0].NodeID != n2.ID || allTop3[0].Detail != "n2-fail" {
		t.Fatalf("allTop3[0] = %+v, want n2-fail", allTop3[0])
	}
	if allTop3[1].Detail != "tie-winner" || allTop3[2].Detail != "tie-first" {
		t.Fatalf("unexpected tie order in ListAllIPChecks: [1]=%+v [2]=%+v", allTop3[1], allTop3[2])
	}
	allDefault, err := s.ListAllIPChecks(ctx, 0)
	if err != nil || len(allDefault) != 5 {
		t.Fatalf("ListAllIPChecks(0) = (%d, %v), want 5", len(allDefault), err)
	}
}

func TestWALReadOnlyPoolAndConcurrentSubscriptionReads(t *testing.T) {
	ctx := context.Background()

	// File-backed WAL store opens a dedicated read-only connection pool.
	dbPath := filepath.Join(t.TempDir(), "walpool", "waygate.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.readDB == nil || s.readDB == s.db || s.reader() != s.readDB {
		_ = s.Close()
		t.Fatal("file-backed WAL store must open dedicated readDB pool")
	}

	// Attempting any write on readDB must fail closed (mode=ro + query_only=ON).
	if _, err := s.readDB.ExecContext(ctx, `INSERT INTO audit_log(actor, action, target_kind, target_id, meta_json, created_at) VALUES('x','y','','','{}','2026-01-01T00:00:00.000000000Z')`); err == nil {
		_ = s.Close()
		t.Fatal("expected write through readDB to fail")
	}

	// Seed records through writer and confirm immediate WAL read-after-write visibility through readDB.
	node := &Node{Name: "exit-wal", Role: "exit", AgentAddr: "10.250.0.70:9223", PublicIPv4: "198.51.100.70", Enabled: true}
	if err := s.CreateNode(ctx, node); err != nil {
		_ = s.Close()
		t.Fatalf("CreateNode: %v", err)
	}
	user := &User{Username: "subreader", VLESSUUID: testUUID(t), SubToken: testHex(t, 16), Status: "active"}
	if err := s.CreateUser(ctx, user); err != nil {
		_ = s.Close()
		t.Fatalf("CreateUser: %v", err)
	}
	if err := s.UpsertEgressSlot(ctx, &EgressSlot{Slot: 0, Mode: "direct", TransitUUID: testUUID(t), Label: "Direct"}); err != nil {
		_ = s.Close()
		t.Fatalf("UpsertEgressSlot: %v", err)
	}
	if err := s.InsertMetricSample(ctx, &MetricSample{NodeID: node.ID, TS: 3000, CPUPct: 15, XrayUp: true}); err != nil {
		_ = s.Close()
		t.Fatalf("InsertMetricSample: %v", err)
	}
	if err := s.InsertIPCheck(ctx, &IPCheck{NodeID: node.ID, IP: "198.51.100.70", Family: "ipv4", Port: 443, OK: true, RTTMs: 10}); err != nil {
		_ = s.Close()
		t.Fatalf("InsertIPCheck: %v", err)
	}

	// Stress concurrent reads through readDB alongside concurrent writes on db under -race.
	var wg sync.WaitGroup
	errCh := make(chan error, 64)

	for w := range 2 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 20 {
				if err := s.AddUserTraffic(ctx, user.ID, 100); err != nil {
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
				u, err := s.GetUserBySubToken(ctx, user.SubToken)
				if err != nil || u.Username != "subreader" {
					errCh <- fmt.Errorf("GetUserBySubToken: %v", err)
					return
				}
				if nodes, err := s.ListNodes(ctx, NodeFilter{EnabledOnly: true}); err != nil || len(nodes) != 1 {
					errCh <- fmt.Errorf("ListNodes: len=%d err=%v", len(nodes), err)
					return
				}
				if slots, err := s.ListEgressSlots(ctx); err != nil || len(slots) != 1 {
					errCh <- fmt.Errorf("ListEgressSlots: len=%d err=%v", len(slots), err)
					return
				}
				if _, err := s.GetLatestMetricSample(ctx, node.ID); err != nil {
					errCh <- fmt.Errorf("GetLatestMetricSample: %v", err)
					return
				}
				if checks, err := s.GetLatestIPChecks(ctx, node.ID); err != nil || len(checks) != 1 {
					errCh <- fmt.Errorf("GetLatestIPChecks: len=%d err=%v", len(checks), err)
					return
				}
				if all, err := s.ListAllIPChecks(ctx, 10); err != nil || len(all) == 0 {
					errCh <- fmt.Errorf("ListAllIPChecks: len=%d err=%v", len(all), err)
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		_ = s.Close()
		t.Fatalf("concurrent WAL pool error: %v", err)
	}

	// Close must cleanly close both readDB and db.
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := s.Ping(ctx); err == nil {
		t.Fatal("expected Ping after Close to fail")
	}
	if err := s.readDB.PingContext(ctx); err == nil {
		t.Fatal("expected readDB.Ping after Close to fail")
	}
}

func TestMigrationV2ToV3UpgradePreservesRowsAndDefaults(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "upgrade-v2-v3")
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbPath := filepath.Join(dbDir, "v2.db")

	// Bootstrap a v2-only SQLite database using untouched v1 + v2 migrations.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open v2: %v", err)
	}
	if _, err := rawDB.Exec(`PRAGMA foreign_keys=ON;`); err != nil {
		t.Fatalf("pragma fk: %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	nowStr := formatTime(now)
	expStr := formatTime(now.Add(2 * time.Hour))
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		t.Fatalf("loadEmbeddedMigrations: %v", err)
	}
	for _, m := range migs[:2] {
		if _, err := rawDB.Exec(m.sql); err != nil {
			t.Fatalf("v%d sql: %v", m.version, err)
		}
		if _, err := rawDB.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, nowStr); err != nil {
			t.Fatalf("record v%d: %v", m.version, err)
		}
	}

	// Seed v2 rows in admins, sessions, and nodes before upgrading.
	if _, err := rawDB.Exec(
		`INSERT INTO admins(username, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at) VALUES('v2admin', 'argon2id$test', '', 0, '[]', ?, ?)`,
		nowStr, nowStr,
	); err != nil {
		t.Fatalf("insert v2 admin: %v", err)
	}
	var adminID int64
	if err := rawDB.QueryRow(`SELECT id FROM admins WHERE username = 'v2admin'`).Scan(&adminID); err != nil {
		t.Fatalf("select admin id: %v", err)
	}
	tokHash := testHex(t, 32)
	csrfTok := testHex(t, 16)
	if _, err := rawDB.Exec(
		`INSERT INTO sessions(admin_id, token_hash, csrf_token, expires_at, last_seen_at, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		adminID, tokHash, csrfTok, expStr, nowStr, nowStr,
	); err != nil {
		t.Fatalf("insert v2 session: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO nodes(name, role, agent_addr, public_ipv4, enabled, created_at, updated_at) VALUES('v2-exit', 'exit', '10.250.0.1:9223', '198.51.100.1', 1, ?, ?)`,
		nowStr, nowStr,
	); err != nil {
		t.Fatalf("insert v2 exit node: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO nodes(name, role, agent_addr, public_ipv4, enabled, created_at, updated_at) VALUES('v2-relay', 'relay', '10.250.0.2:9223', '192.0.2.2', 1, ?, ?)`,
		nowStr, nowStr,
	); err != nil {
		t.Fatalf("insert v2 relay node: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw v2 db: %v", err)
	}
	if err := os.Chmod(dbPath, 0o600); err != nil {
		t.Fatalf("chmod v2 db: %v", err)
	}

	// Open with Store to trigger v2 -> v3 upgrade.
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(v2 db): %v", err)
	}
	defer s.Close()

	ver, err := s.SchemaVersion(ctx)
	if err != nil || ver != 3 {
		t.Fatalf("SchemaVersion after v2->v3 upgrade = (%d, %v), want (3, nil)", ver, err)
	}

	// Verify existing session row preserved with default user_agent == "".
	gotSess, err := s.GetSessionByTokenHash(ctx, tokHash)
	if err != nil {
		t.Fatalf("GetSessionByTokenHash after upgrade: %v", err)
	}
	if gotSess.AdminID != adminID || gotSess.CSRFToken != csrfTok || gotSess.UserAgent != "" {
		t.Fatalf("upgraded session = %+v, want AdminID=%d UserAgent=\"\"", gotSess, adminID)
	}

	// Verify existing nodes preserved with client_transport == "xhttp" and target_exit_node_id == nil.
	gotExit, err := s.GetNodeByName(ctx, "v2-exit")
	if err != nil {
		t.Fatalf("GetNodeByName(v2-exit): %v", err)
	}
	if gotExit.ClientTransport != "xhttp" || gotExit.TargetExitNodeID != nil {
		t.Fatalf("upgraded exit node = %+v, want ClientTransport=xhttp TargetExitNodeID=nil", gotExit)
	}
	gotRelay, err := s.GetNodeByName(ctx, "v2-relay")
	if err != nil {
		t.Fatalf("GetNodeByName(v2-relay): %v", err)
	}
	if gotRelay.ClientTransport != "xhttp" || gotRelay.TargetExitNodeID != nil {
		t.Fatalf("upgraded relay node = %+v, want ClientTransport=xhttp TargetExitNodeID=nil", gotRelay)
	}

	// Verify DB-level CHECK constraint on client_transport and FK ON DELETE SET NULL work post-upgrade.
	if _, err := s.db.ExecContext(ctx, `UPDATE nodes SET client_transport = 'invalid' WHERE id = ?`, gotExit.ID); err == nil {
		t.Fatal("expected SQLite CHECK constraint to reject invalid client_transport")
	}
	gotRelay.TargetExitNodeID = &gotExit.ID
	gotRelay.ClientTransport = "vision"
	if err := s.UpdateNode(ctx, gotRelay); err != nil {
		t.Fatalf("UpdateNode bind relay to exit: %v", err)
	}
	if err := s.DeleteNode(ctx, gotExit.ID); err != nil {
		t.Fatalf("DeleteNode exit: %v", err)
	}
	reloadedRelay, err := s.GetNodeByID(ctx, gotRelay.ID)
	if err != nil {
		t.Fatalf("GetNodeByID relay after exit delete: %v", err)
	}
	if reloadedRelay.TargetExitNodeID != nil {
		t.Fatalf("relay TargetExitNodeID after exit delete = %v, want nil (ON DELETE SET NULL)", *reloadedRelay.TargetExitNodeID)
	}
	if reloadedRelay.ClientTransport != "vision" {
		t.Fatalf("relay ClientTransport = %q, want vision", reloadedRelay.ClientTransport)
	}
}

func TestSessionsUserAgentListActiveAndScopedDeletion(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	adminA := &Admin{Username: "admin-a", PasswordHash: "argon2id$test-a"}
	adminB := &Admin{Username: "admin-b", PasswordHash: "argon2id$test-b"}
	if err := s.CreateAdmin(ctx, adminA); err != nil {
		t.Fatalf("CreateAdmin A: %v", err)
	}
	if err := s.CreateAdmin(ctx, adminB); err != nil {
		t.Fatalf("CreateAdmin B: %v", err)
	}

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	sessExpiredPast := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "ExpiredPast/1.0",
		ExpiresAt:  now.Add(-time.Second),
		LastSeenAt: now.Add(-time.Hour),
		CreatedAt:  now.Add(-2 * time.Hour),
	}
	sessExpiredExact := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "ExpiredExact/1.0",
		ExpiresAt:  now,
		LastSeenAt: now.Add(-time.Minute),
		CreatedAt:  now.Add(-time.Hour),
	}
	sessA1 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Mozilla/5.0 Alpha",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now.Add(-5 * time.Minute),
		CreatedAt:  now.Add(-30 * time.Minute),
	}
	sessA2 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Mozilla/5.0 Beta",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now.Add(-20 * time.Minute),
	}
	sessA3Tie := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Mozilla/5.0 Gamma",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now, // tie with sessA2 -> higher ID must sort first
		CreatedAt:  now.Add(-10 * time.Minute),
	}
	sessB := &Session{
		AdminID:    adminB.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "AdminB/2.0",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now.Add(time.Minute),
		CreatedAt:  now,
	}

	for _, sess := range []*Session{sessExpiredPast, sessExpiredExact, sessA1, sessA2, sessA3Tie, sessB} {
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatalf("CreateSession(%s): %v", sess.UserAgent, err)
		}
	}

	// GetSessionByTokenHash persists and scans user_agent.
	gotA2, err := s.GetSessionByTokenHash(ctx, sessA2.TokenHash)
	if err != nil || gotA2.UserAgent != "Mozilla/5.0 Beta" {
		t.Fatalf("GetSessionByTokenHash = (%+v, %v), want UserAgent=%q", gotA2, err, "Mozilla/5.0 Beta")
	}

	// ListActiveSessionsByAdminID excludes expired (<= now) and other admins, ordered by last_seen_at DESC, id DESC.
	activeA, err := s.ListActiveSessionsByAdminID(ctx, adminA.ID, now)
	if err != nil {
		t.Fatalf("ListActiveSessionsByAdminID: %v", err)
	}
	if len(activeA) != 3 {
		t.Fatalf("len(activeA) = %d, want 3: %+v", len(activeA), activeA)
	}
	if activeA[0].ID != sessA3Tie.ID || activeA[0].UserAgent != "Mozilla/5.0 Gamma" {
		t.Fatalf("activeA[0] = %+v, want sessA3Tie (id=%d)", activeA[0], sessA3Tie.ID)
	}
	if activeA[1].ID != sessA2.ID || activeA[1].UserAgent != "Mozilla/5.0 Beta" {
		t.Fatalf("activeA[1] = %+v, want sessA2 (id=%d)", activeA[1], sessA2.ID)
	}
	if activeA[2].ID != sessA1.ID || activeA[2].UserAgent != "Mozilla/5.0 Alpha" {
		t.Fatalf("activeA[2] = %+v, want sessA1 (id=%d)", activeA[2], sessA1.ID)
	}

	// DeleteSessionByIDForAdmin enforces ownership (cross-admin returns ErrNotFound).
	if err := s.DeleteSessionByIDForAdmin(ctx, sessB.ID, adminA.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-admin DeleteSessionByIDForAdmin err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, sessB.TokenHash); err != nil {
		t.Fatalf("adminB session should remain intact after failed cross-admin delete: %v", err)
	}
	if err := s.DeleteSessionByIDForAdmin(ctx, 999999, adminA.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing session DeleteSessionByIDForAdmin err = %v, want ErrNotFound", err)
	}
	if err := s.DeleteSessionByIDForAdmin(ctx, sessA1.ID, adminA.ID); err != nil {
		t.Fatalf("DeleteSessionByIDForAdmin own session: %v", err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, sessA1.TokenHash); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session still found: err=%v", err)
	}

	// DeleteOtherSessionsByAdminID validates inputs, deletes all other sessions for adminA, and preserves adminB.
	if _, err := s.DeleteOtherSessionsByAdminID(ctx, 0, sessA3Tie.ID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("DeleteOtherSessionsByAdminID adminID=0 err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.DeleteOtherSessionsByAdminID(ctx, adminA.ID, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("DeleteOtherSessionsByAdminID keepSessionID=0 err = %v, want ErrInvalidInput", err)
	}
	deleted, err := s.DeleteOtherSessionsByAdminID(ctx, adminA.ID, sessA3Tie.ID)
	if err != nil || deleted != 3 { // sessExpiredPast, sessExpiredExact, sessA2
		t.Fatalf("DeleteOtherSessionsByAdminID = (%d, %v), want (3, nil)", deleted, err)
	}
	remainingA, err := s.ListSessionsByAdminID(ctx, adminA.ID)
	if err != nil || len(remainingA) != 1 || remainingA[0].ID != sessA3Tie.ID || remainingA[0].UserAgent != "Mozilla/5.0 Gamma" {
		t.Fatalf("remainingA = (%+v, %v), want only sessA3Tie", remainingA, err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, sessB.TokenHash); err != nil {
		t.Fatalf("adminB session should remain untouched: %v", err)
	}
}

func TestNodeClientTransportAndTargetExitNodeID(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	// Empty client_transport defaults to "xhttp".
	exit1 := &Node{
		Name:       "exit-primary",
		Role:       "exit",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.10",
		Enabled:    true,
	}
	if err := s.CreateNode(ctx, exit1); err != nil {
		t.Fatalf("CreateNode exit1: %v", err)
	}
	if exit1.ClientTransport != "xhttp" {
		t.Fatalf("exit1.ClientTransport = %q, want xhttp", exit1.ClientTransport)
	}

	// Explicit "vision" transport persists across GetNodeByID, GetNodeByName, ListNodes.
	exit2 := &Node{
		Name:            "exit-vision",
		Role:            "exit",
		AgentAddr:       "10.250.0.11:9223",
		PublicIPv4:      "198.51.100.11",
		ClientTransport: "vision",
		Enabled:         true,
	}
	if err := s.CreateNode(ctx, exit2); err != nil {
		t.Fatalf("CreateNode exit2: %v", err)
	}
	gotExit2, err := s.GetNodeByID(ctx, exit2.ID)
	if err != nil || gotExit2.ClientTransport != "vision" || gotExit2.TargetExitNodeID != nil {
		t.Fatalf("GetNodeByID(exit2) = (%+v, %v)", gotExit2, err)
	}

	// Invalid client_transport rejected fail-closed.
	for _, badTransport := range []string{"tcp", "grpc", "Vision", " xhttp "} {
		err := s.CreateNode(ctx, &Node{
			Name:            "bad-ct-" + badTransport,
			Role:            "exit",
			AgentAddr:       "10.250.0.99:9223",
			ClientTransport: badTransport,
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("CreateNode(client_transport=%q) err = %v, want ErrInvalidInput", badTransport, err)
		}
	}

	// Exit node with non-nil target_exit_node_id rejected.
	if err := s.CreateNode(ctx, &Node{
		Name:             "exit-with-target",
		Role:             "exit",
		AgentAddr:        "10.250.0.12:9223",
		TargetExitNodeID: &exit1.ID,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("CreateNode exit with TargetExitNodeID err = %v, want ErrInvalidInput", err)
	}

	// Relay with invalid target_exit_node_id (0, negative, missing) rejected.
	for _, badID := range []int64{0, -1, 99999} {
		tid := badID
		if err := s.CreateNode(ctx, &Node{
			Name:             fmt.Sprintf("relay-bad-%d", badID),
			Role:             "relay",
			AgentAddr:        "10.250.0.20:9223",
			TargetExitNodeID: &tid,
		}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("CreateNode relay target=%d err = %v, want ErrInvalidInput", badID, err)
		}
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
	if err := s.CreateNode(ctx, relay1); err != nil {
		t.Fatalf("CreateNode relay1: %v", err)
	}
	byName, err := s.GetNodeByName(ctx, "relay-a")
	if err != nil || byName.ClientTransport != "vision" || byName.TargetExitNodeID == nil || *byName.TargetExitNodeID != exit1.ID {
		t.Fatalf("GetNodeByName(relay-a) = (%+v, %v)", byName, err)
	}
	listed, err := s.ListNodes(ctx, NodeFilter{Role: "relay"})
	if err != nil || len(listed) != 1 || listed[0].ClientTransport != "vision" || listed[0].TargetExitNodeID == nil || *listed[0].TargetExitNodeID != exit1.ID {
		t.Fatalf("ListNodes(relay) = (%+v, %v)", listed, err)
	}

	// Relay referencing another relay (not exit) rejected.
	if err := s.CreateNode(ctx, &Node{
		Name:             "relay-pointing-to-relay",
		Role:             "relay",
		AgentAddr:        "10.250.0.22:9223",
		TargetExitNodeID: &relay1.ID,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("CreateNode relay->relay err = %v, want ErrInvalidInput", err)
	}

	// UpdateNode validation: self-reference, invalid transport, relay->relay, exit with target all rejected.
	selfCopy := *byName
	selfCopy.TargetExitNodeID = &byName.ID
	if err := s.UpdateNode(ctx, &selfCopy); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateNode self-reference err = %v, want ErrInvalidInput", err)
	}

	badCTCopy := *byName
	badCTCopy.ClientTransport = "tcp"
	if err := s.UpdateNode(ctx, &badCTCopy); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateNode invalid client_transport err = %v, want ErrInvalidInput", err)
	}

	exitWithTarget := *gotExit2
	exitWithTarget.TargetExitNodeID = &exit1.ID
	if err := s.UpdateNode(ctx, &exitWithTarget); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateNode exit with target err = %v, want ErrInvalidInput", err)
	}

	// UpdateNode defaults empty ClientTransport to "xhttp" and retargets exit1 -> exit2.
	retarget := *byName
	retarget.ClientTransport = ""
	retarget.TargetExitNodeID = &exit2.ID
	if err := s.UpdateNode(ctx, &retarget); err != nil {
		t.Fatalf("UpdateNode retarget relay1 -> exit2: %v", err)
	}
	afterRetarget, err := s.GetNodeByID(ctx, relay1.ID)
	if err != nil || afterRetarget.ClientTransport != "xhttp" || afterRetarget.TargetExitNodeID == nil || *afterRetarget.TargetExitNodeID != exit2.ID {
		t.Fatalf("afterRetarget = (%+v, %v), want ClientTransport=xhttp TargetExitNodeID=%d", afterRetarget, err, exit2.ID)
	}

	// Targeted status/IP updates preserve client_transport and target_exit_node_id.
	if err := s.UpdateNodeRuntimeStatus(ctx, relay1.ID, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), "25.3.0", "h1"); err != nil {
		t.Fatalf("UpdateNodeRuntimeStatus: %v", err)
	}
	if err := s.UpdateNodeIPs(ctx, relay1.ID, "192.0.2.25", "2001:db8::25"); err != nil {
		t.Fatalf("UpdateNodeIPs: %v", err)
	}
	afterTargeted, err := s.GetNodeByID(ctx, relay1.ID)
	if err != nil || afterTargeted.ClientTransport != "xhttp" || afterTargeted.TargetExitNodeID == nil || *afterTargeted.TargetExitNodeID != exit2.ID {
		t.Fatalf("afterTargeted = (%+v, %v), want preserved transport and target", afterTargeted, err)
	}

	// Changing exit2's role to relay while relay1 references it must fail closed with ErrInvalidInput.
	demoteExit := *gotExit2
	demoteExit.Role = "relay"
	if err := s.UpdateNode(ctx, &demoteExit); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateNode demote referenced exit err = %v, want ErrInvalidInput", err)
	}

	// Deleting exit2 sets relay1.target_exit_node_id to NULL (ON DELETE SET NULL).
	if err := s.DeleteNode(ctx, exit2.ID); err != nil {
		t.Fatalf("DeleteNode(exit2): %v", err)
	}
	afterDeleteExit, err := s.GetNodeByID(ctx, relay1.ID)
	if err != nil || afterDeleteExit.TargetExitNodeID != nil {
		t.Fatalf("afterDeleteExit = (%+v, %v), want nil TargetExitNodeID", afterDeleteExit, err)
	}
}

func TestChangeAdminPasswordAndRotateSessionAtomicity(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	oldHashA := "argon2id$v19$admin-a-old"
	otherHashB := "argon2id$v19$admin-b-keep"
	adminA := &Admin{Username: "rotate-a", PasswordHash: oldHashA}
	adminB := &Admin{Username: "rotate-b", PasswordHash: otherHashB}
	if err := s.CreateAdmin(ctx, adminA); err != nil {
		t.Fatalf("CreateAdmin A: %v", err)
	}
	if err := s.CreateAdmin(ctx, adminB); err != nil {
		t.Fatalf("CreateAdmin B: %v", err)
	}

	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	sessA1 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Device-A1",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	sessA2 := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Device-A2",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	sessB := &Session{
		AdminID:    adminB.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Device-B",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	for _, sess := range []*Session{sessA1, sessA2, sessB} {
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatalf("CreateSession(%s): %v", sess.UserAgent, err)
		}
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
		{"mismatched session adminID", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminB.ID, TokenHash: testHex(t, 32), CSRFToken: testHex(t, 16), ExpiresAt: now.Add(time.Hour)}},
		{"missing token_hash", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, CSRFToken: testHex(t, 16), ExpiresAt: now.Add(time.Hour)}},
		{"missing csrf_token", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, TokenHash: testHex(t, 32), ExpiresAt: now.Add(time.Hour)}},
		{"missing expires_at", adminA.ID, "argon2id$v19$new", &Session{AdminID: adminA.ID, TokenHash: testHex(t, 32), CSRFToken: testHex(t, 16)}},
	}
	for _, tc := range badInputs {
		if err := s.ChangeAdminPasswordAndRotateSession(ctx, tc.adminID, tc.hash, tc.sess); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: err = %v, want ErrInvalidInput", tc.name, err)
		}
	}

	// 2. Non-existent admin returns ErrNotFound.
	if err := s.ChangeAdminPasswordAndRotateSession(ctx, 999999, "argon2id$v19$ghost", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown admin err = %v, want ErrNotFound", err)
	}

	// 3. SQLite-level failure during session INSERT (UNIQUE token_hash collision with adminB)
	// MUST roll back BOTH the password UPDATE and the DELETE FROM sessions!
	collidingSess := &Session{
		AdminID:    adminA.ID,
		TokenHash:  sessB.TokenHash, // collides with adminB's active session inside SQLite
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Colliding-UA",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	if err := s.ChangeAdminPasswordAndRotateSession(ctx, adminA.ID, "argon2id$v19$must-rollback", collidingSess); !errors.Is(err, ErrConflict) {
		t.Fatalf("colliding session insert err = %v, want ErrConflict", err)
	}
	if collidingSess.ID != 0 {
		t.Fatalf("collidingSess.ID mutated to %d on rollback, want 0", collidingSess.ID)
	}
	gotA, err := s.GetAdminByID(ctx, adminA.ID)
	if err != nil || gotA.PasswordHash != oldHashA {
		t.Fatalf("adminA after rollback = (%+v, %v), want PasswordHash=%q", gotA, err, oldHashA)
	}
	sessionsA, err := s.ListSessionsByAdminID(ctx, adminA.ID)
	if err != nil || len(sessionsA) != 2 {
		t.Fatalf("adminA sessions after rollback = (%d, %v), want 2 preserved sessions", len(sessionsA), err)
	}

	// 4. Atomic password change + session rotation (newSess != nil) updates password,
	// removes all old sessions for adminA, inserts newSess, and leaves adminB untouched.
	newHash1 := "argon2id$v19$admin-a-rotated-1"
	rotatedSess := &Session{
		AdminID:    adminA.ID,
		TokenHash:  testHex(t, 32),
		CSRFToken:  testHex(t, 16),
		UserAgent:  "Rotated-UA/1.0",
		ExpiresAt:  now.Add(2 * time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	if err := s.ChangeAdminPasswordAndRotateSession(ctx, adminA.ID, newHash1, rotatedSess); err != nil {
		t.Fatalf("ChangeAdminPasswordAndRotateSession (rotate): %v", err)
	}
	if rotatedSess.ID <= 0 {
		t.Fatalf("expected rotatedSess.ID populated, got %d", rotatedSess.ID)
	}
	gotA, err = s.GetAdminByID(ctx, adminA.ID)
	if err != nil || gotA.PasswordHash != newHash1 {
		t.Fatalf("adminA after rotate = (%+v, %v), want PasswordHash=%q", gotA, err, newHash1)
	}
	sessionsA, err = s.ListSessionsByAdminID(ctx, adminA.ID)
	if err != nil || len(sessionsA) != 1 || sessionsA[0].ID != rotatedSess.ID || sessionsA[0].TokenHash != rotatedSess.TokenHash || sessionsA[0].UserAgent != "Rotated-UA/1.0" {
		t.Fatalf("adminA sessions after rotate = (%+v, %v), want only rotatedSess", sessionsA, err)
	}
	for _, revokedTok := range []string{sessA1.TokenHash, sessA2.TokenHash} {
		if _, err := s.GetSessionByTokenHash(ctx, revokedTok); !errors.Is(err, ErrNotFound) {
			t.Fatalf("old session %s still exists after rotate: err=%v", revokedTok, err)
		}
	}

	// 5. Atomic password reset (newSess == nil) updates password and removes all sessions for adminA,
	// while preserving adminB's password and sessions.
	newHash2 := "argon2id$v19$admin-a-reset-2"
	if err := s.ChangeAdminPasswordAndRotateSession(ctx, adminA.ID, newHash2, nil); err != nil {
		t.Fatalf("ChangeAdminPasswordAndRotateSession (reset): %v", err)
	}
	gotA, err = s.GetAdminByID(ctx, adminA.ID)
	if err != nil || gotA.PasswordHash != newHash2 {
		t.Fatalf("adminA after reset = (%+v, %v), want PasswordHash=%q", gotA, err, newHash2)
	}
	sessionsA, err = s.ListSessionsByAdminID(ctx, adminA.ID)
	if err != nil || len(sessionsA) != 0 {
		t.Fatalf("adminA sessions after reset = (%+v, %v), want 0", sessionsA, err)
	}
	gotB, err := s.GetAdminByID(ctx, adminB.ID)
	if err != nil || gotB.PasswordHash != otherHashB {
		t.Fatalf("adminB altered unexpectedly = (%+v, %v)", gotB, err)
	}
	if _, err := s.GetSessionByTokenHash(ctx, sessB.TokenHash); err != nil {
		t.Fatalf("adminB session should remain intact: %v", err)
	}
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
		if _, err := Open(tc); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Open(%q) err = %v, want ErrInvalidInput", tc, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "data")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected in-memory Open unexpectedly created directory under temp dir (err=%v)", err)
	}
}

func TestEmbeddedSQLMigrationsDiscoveryOrderingAndValidation(t *testing.T) {
	ctx := context.Background()

	// Verify embedded migrations are discovered in strict ascending order.
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		t.Fatalf("loadEmbeddedMigrations: %v", err)
	}
	wantFiles := []struct {
		version int
		name    string
	}{
		{1, "0001_init.sql"},
		{2, "0002_totp_replay_and_ip_indexes.sql"},
		{3, "0003_sessions_ua_and_node_transport.sql"},
	}
	if len(migs) != len(wantFiles) {
		t.Fatalf("embedded migration count = %d, want %d", len(migs), len(wantFiles))
	}
	for i, want := range wantFiles {
		if migs[i].version != want.version || migs[i].name != want.name {
			t.Fatalf("migration[%d] = (%d, %q), want (%d, %q)", i, migs[i].version, migs[i].name, want.version, want.name)
		}
		if strings.TrimSpace(migs[i].sql) == "" {
			t.Fatalf("migration[%d] (%s) has empty SQL", i, migs[i].name)
		}
	}

	// Verify fresh DB reaches the latest embedded SQL migration version.
	s := openTestStore(t)
	ver, err := s.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	latest := migs[len(migs)-1].version
	if ver != latest || ver != 3 {
		t.Fatalf("SchemaVersion = %d, want latest embedded version %d (3)", ver, latest)
	}

	// Verify deterministic sorting on synthetic FS.
	validFS := fstest.MapFS{
		"migrations/0003_third.sql":  {Data: []byte("CREATE TABLE t3 (id INTEGER PRIMARY KEY);")},
		"migrations/0001_first.sql":  {Data: []byte("-- header comment\nCREATE TABLE t1 (id INTEGER PRIMARY KEY);")},
		"migrations/0002_second.sql": {Data: []byte("/* block */\nCREATE TABLE t2 (id INTEGER PRIMARY KEY);")},
	}
	sorted, err := loadMigrationsFromFS(validFS, "migrations")
	if err != nil {
		t.Fatalf("loadMigrationsFromFS(validFS): %v", err)
	}
	if len(sorted) != 3 || sorted[0].version != 1 || sorted[1].version != 2 || sorted[2].version != 3 {
		t.Fatalf("unexpected sorted migrations: %+v", sorted)
	}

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
		if _, err := loadMigrationsFromFS(tc.fsys, "migrations"); err == nil {
			t.Errorf("loadMigrationsFromFS(%s) succeeded, want fail-closed error", tc.name)
		}
	}
}

func TestApplyMigrationTransactionAtomicity(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	badMig := migration{
		version: 4,
		name:    "0004_broken.sql",
		sql:     "CREATE TABLE tmp_atomic_rollback (id INTEGER PRIMARY KEY);\nNOT VALID SQLITE SYNTAX;",
	}
	if err := s.applyMigration(badMig); err == nil {
		t.Fatal("applyMigration with invalid second statement succeeded, want error")
	}

	// Table created by first statement must have been rolled back.
	var tblCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'tmp_atomic_rollback'`).Scan(&tblCount); err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if tblCount != 0 {
		t.Fatalf("tmp_atomic_rollback table count = %d after failed migration, want 0 (rollback)", tblCount)
	}

	// SchemaVersion must remain at 3.
	ver, err := s.SchemaVersion(ctx)
	if err != nil || ver != 3 {
		t.Fatalf("SchemaVersion after failed migration = (%d, %v), want (3, nil)", ver, err)
	}
}
