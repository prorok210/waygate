package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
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

func openMemoryStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:): %v", err)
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
	if ver != 1 {
		t.Fatalf("SchemaVersion = %d, want 1", ver)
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

	// Verify metric_samples(node_id, ts) index exists.
	var idxCount int
	if err := s1.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_metric_samples_node_ts'`).Scan(&idxCount); err != nil {
		t.Fatalf("check metric index: %v", err)
	}
	if idxCount != 1 {
		t.Fatalf("idx_metric_samples_node_ts missing")
	}

	// Insert a record, close, reopen, verify idempotency and persistence.
	admin := &Admin{Username: "operator", PasswordHash: "argon2id$test-hash-value"}
	if err := s1.CreateAdmin(ctx, admin); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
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
	if gotVer != 1 {
		t.Fatalf("SchemaVersion after reopen = %d, want 1", gotVer)
	}
	gotAdmin, err := s2.GetAdminByUsername(ctx, "operator")
	if err != nil {
		t.Fatalf("GetAdminByUsername after reopen: %v", err)
	}
	if gotAdmin.ID != admin.ID {
		t.Fatalf("admin ID = %d, want %d", gotAdmin.ID, admin.ID)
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

	// Refuse backup to live DB path or :memory:.
	if err := s.Backup(ctx, dbPath); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Backup(live path) err = %v, want ErrInvalidInput", err)
	}
	if err := s.Backup(ctx, ":memory:"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Backup(:memory:) err = %v, want ErrInvalidInput", err)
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
	s := openMemoryStore(t)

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
	s := openMemoryStore(t)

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
	s := openMemoryStore(t)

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
	s := openMemoryStore(t)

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
