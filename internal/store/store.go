package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	// Register pure-Go SQLite database/sql driver.
	_ "modernc.org/sqlite"
)

const (
	// timeFormat stores UTC timestamps with fixed-width nanoseconds so SQLite
	// string comparisons and ORDER BY match chronological order exactly.
	timeFormat = "2006-01-02T15:04:05.000000000Z"

	// readPoolMaxOpenConns bounds the dedicated read-only WAL SQLite connection pool.
	readPoolMaxOpenConns = 4
)

var (
	// ErrNotFound is returned when a queried record does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrConflict is returned when an insert or update violates a UNIQUE constraint.
	ErrConflict = errors.New("store: conflict")
	// ErrInvalidInput is returned when a caller supplies an invalid argument.
	ErrInvalidInput = errors.New("store: invalid input")
	// ErrLastAdmin is returned when attempting to delete the sole remaining admin account.
	ErrLastAdmin = errors.New("store: cannot delete last admin")
)

// Store wraps a file-backed SQLite database configured with WAL mode, foreign keys,
// a dedicated read-only WAL connection pool, and versioned schema migrations.
type Store struct {
	db     *sql.DB
	readDB *sql.DB
	dbPath string
}

func isInMemoryDBPath(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	if lower == ":memory:" || strings.HasPrefix(lower, "file::memory:") || strings.Contains(lower, "mode=memory") {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	return isMemoryFileURI(u) || hasMemoryModeQuery(u.Query())
}

func isMemoryFileURI(u *url.URL) bool {
	if !strings.EqualFold(u.Scheme, "file") {
		return false
	}
	trimmedPath := strings.TrimPrefix(u.Path, "/")
	if strings.EqualFold(u.Opaque, ":memory:") || strings.EqualFold(u.Path, ":memory:") || strings.EqualFold(trimmedPath, ":memory:") {
		return true
	}
	unesc, err := url.PathUnescape(u.Opaque)
	return err == nil && strings.EqualFold(strings.TrimPrefix(unesc, "/"), ":memory:")
}

func hasMemoryModeQuery(q url.Values) bool {
	for k, vals := range q {
		if !strings.EqualFold(k, "mode") {
			continue
		}
		for _, v := range vals {
			if strings.EqualFold(v, "memory") {
				return true
			}
		}
	}
	return false
}

func prepareDBPath(dbPath string) (string, error) {
	if strings.TrimSpace(dbPath) == "" {
		return "", fmt.Errorf("%w: db path must not be empty", ErrInvalidInput)
	}
	if strings.ContainsRune(dbPath, '\x00') {
		return "", fmt.Errorf("%w: db path contains NUL byte", ErrInvalidInput)
	}
	if isInMemoryDBPath(dbPath) {
		return "", fmt.Errorf("%w: in-memory sqlite database is not supported", ErrInvalidInput)
	}

	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return "", fmt.Errorf("store: resolve db path: %w", err)
	}
	cleanPath := filepath.Clean(absPath)

	// Reject symlinks on ancestors, the SQLite file, and its WAL/SHM sidecar paths before opening.
	if err := checkNoSymlinkAncestors(cleanPath); err != nil {
		return "", err
	}
	for _, p := range []string{cleanPath, cleanPath + "-wal", cleanPath + "-shm"} {
		if err := rejectIfSymlinkOrNonRegular(p); err != nil {
			return "", err
		}
	}
	if err := ensureSecureParentDir(filepath.Dir(cleanPath)); err != nil {
		return "", err
	}
	if err := ensureSecureFile(cleanPath); err != nil {
		return "", err
	}
	// Harden any pre-existing WAL/SHM sidecar files BEFORE SQLite opens the database and
	// acquires POSIX fcntl record locks (closing any fd after sql.Open clears those locks).
	for _, p := range []string{cleanPath + "-wal", cleanPath + "-shm"} {
		if err := hardenExistingRegularFile(p, false); err != nil {
			return "", err
		}
	}
	return cleanPath, nil
}

// Open initializes a file-backed SQLite store at dbPath, enforces 0700 parent
// directories and 0600 file permissions while rejecting symlinks, configures
// required PRAGMAs, and applies all pending schema migrations.
func Open(dbPath string) (*Store, error) {
	cleanPath, err := prepareDBPath(dbPath)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", cleanPath)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}

	// Single writer connection guarantees consistent PRAGMA state (foreign_keys, busy_timeout)
	// and prevents SQLITE_BUSY write contention.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &Store{
		db:     db,
		dbPath: cleanPath,
	}

	if err := withStrictUmask(func() error { return s.initSchema(cleanPath) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	var readDB *sql.DB
	if err := withStrictUmask(func() error {
		var openErr error
		readDB, openErr = openReadPool(cleanPath)
		return openErr
	}); err != nil {
		_ = db.Close()
		return nil, err
	}
	s.readDB = readDB

	return s, nil
}

func (s *Store) initSchema(cleanPath string) error {
	if err := s.configurePragmas(); err != nil {
		return err
	}
	if err := s.migrate(); err != nil {
		return err
	}
	if err := s.seedDefaultAlertRules(context.Background()); err != nil {
		return err
	}
	// Verify DB and WAL/SHM sidecars created under umask 0077 have <= 0600 permissions
	// using lstat only. Never open/close these paths after sql.Open: on Unix/Linux,
	// closing any fd on waygate.db-shm strips SQLite's POSIX WAL DMS lock, allowing
	// another process closing the DB to unlink -wal/-shm and trigger SQLITE_IOERR_SHORT_READ (522).
	for _, p := range []string{cleanPath, cleanPath + "-wal", cleanPath + "-shm"} {
		if err := verifyExistingRegularFileMode(p); err != nil {
			return err
		}
	}
	return nil
}

func readOnlyWALDSN(cleanPath string) string {
	u := url.URL{
		Scheme:   "file",
		Path:     cleanPath,
		RawQuery: "mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(5000)",
	}
	return u.String()
}

func openReadPool(cleanPath string) (*sql.DB, error) {
	readDB, err := sql.Open("sqlite", readOnlyWALDSN(cleanPath))
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite read pool: %w", err)
	}
	readDB.SetMaxOpenConns(readPoolMaxOpenConns)
	readDB.SetMaxIdleConns(readPoolMaxOpenConns)

	ctx := context.Background()
	var queryOnly int
	if err := readDB.QueryRowContext(ctx, "PRAGMA query_only;").Scan(&queryOnly); err != nil {
		_ = readDB.Close()
		return nil, fmt.Errorf("store: verify read pool query_only pragma: %w", err)
	}
	if queryOnly != 1 {
		_ = readDB.Close()
		return nil, errors.New("store: read pool query_only pragma failed to enable")
	}

	var busyTimeout int
	if err := readDB.QueryRowContext(ctx, "PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
		_ = readDB.Close()
		return nil, fmt.Errorf("store: verify read pool busy_timeout pragma: %w", err)
	}
	if busyTimeout != 5000 {
		_ = readDB.Close()
		return nil, fmt.Errorf("store: expected read pool busy_timeout=5000, got %d", busyTimeout)
	}

	// Verify the read pool can actually read WAL database pages at startup rather than
	// relying solely on connection-local PRAGMAs.
	var migrationCount int
	if err := readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migrationCount); err != nil {
		_ = readDB.Close()
		return nil, fmt.Errorf("store: verify read pool table access: %w", err)
	}
	return readDB, nil
}

// reader returns the dedicated read-only WAL connection pool.
func (s *Store) reader() *sql.DB {
	if s.readDB != nil {
		return s.readDB
	}
	return s.db
}

func (s *Store) configurePragmas() error {
	ctx := context.Background()
	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, stmt := range pragmas {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("store: apply pragma %q: %w", stmt, err)
		}
	}

	var fk int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&fk); err != nil {
		return fmt.Errorf("store: verify foreign_keys pragma: %w", err)
	}
	if fk != 1 {
		return errors.New("store: foreign_keys pragma failed to enable")
	}

	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&mode); err != nil {
		return fmt.Errorf("store: verify journal_mode pragma: %w", err)
	}
	if !strings.EqualFold(mode, "wal") {
		return fmt.Errorf("store: expected journal_mode=wal, got %q", mode)
	}
	return nil
}

// Close closes the underlying SQLite read pool and primary database connection.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	var readErr, dbErr error
	if s.readDB != nil && s.readDB != s.db {
		readErr = s.readDB.Close()
	}
	if s.db != nil {
		dbErr = s.db.Close()
	}
	return errors.Join(readErr, dbErr)
}

// Ping verifies database connectivity for both the primary writer and read pool (if configured).
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("store: database is closed")
	}
	if err := s.db.PingContext(ctx); err != nil {
		return err
	}
	if s.readDB != nil && s.readDB != s.db {
		return s.readDB.PingContext(ctx)
	}
	return nil
}

func (s *Store) validateBackupDest(destPath string) (string, error) {
	if s == nil || s.db == nil {
		return "", errors.New("store: database is closed")
	}
	if strings.TrimSpace(destPath) == "" || isInMemoryDBPath(destPath) {
		return "", fmt.Errorf("%w: backup destination must be a file path", ErrInvalidInput)
	}
	if strings.ContainsRune(destPath, '\x00') {
		return "", fmt.Errorf("%w: backup path contains NUL byte", ErrInvalidInput)
	}

	absDest, err := filepath.Abs(destPath)
	if err != nil {
		return "", fmt.Errorf("store: resolve backup path: %w", err)
	}
	cleanDest := filepath.Clean(absDest)
	if cleanDest == s.dbPath {
		return "", fmt.Errorf("%w: backup destination must differ from live db path", ErrInvalidInput)
	}
	if err := verifyBackupDestNoSymlinks(cleanDest); err != nil {
		return "", err
	}
	if err := ensureSecureParentDir(filepath.Dir(cleanDest)); err != nil {
		return "", err
	}
	return cleanDest, nil
}

func verifyBackupDestNoSymlinks(cleanDest string) error {
	if err := checkNoSymlinkAncestors(cleanDest); err != nil {
		return err
	}
	return rejectIfSymlinkOrNonRegular(cleanDest)
}

// Backup writes a consistent snapshot of the SQLite database to destPath using
// VACUUM INTO a temporary file in the destination directory (0700), refuses symlinks,
// sets mode 0600, fsyncs, and atomically renames it into place.
func (s *Store) Backup(ctx context.Context, destPath string) error {
	cleanDest, err := s.validateBackupDest(destPath)
	if err != nil {
		return err
	}
	destDir := filepath.Dir(cleanDest)

	stageDir, err := os.MkdirTemp(destDir, ".waygate-backup-*")
	if err != nil {
		return fmt.Errorf("store: create backup staging dir: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()
	if err := chmodDirNoFollow(stageDir, dirMode); err != nil {
		return err
	}

	tmpPath := filepath.Join(stageDir, "snapshot.db")
	if err := withStrictUmask(func() error {
		_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", tmpPath)
		return err
	}); err != nil {
		return fmt.Errorf("store: vacuum into backup: %w", err)
	}

	if err := hardenExistingRegularFile(tmpPath, true); err != nil {
		return err
	}
	// Re-check destination immediately before atomic rename.
	if err := verifyBackupDestNoSymlinks(cleanDest); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, cleanDest); err != nil {
		return fmt.Errorf("store: atomic rename backup: %w", err)
	}

	_ = syncDir(destDir)
	return nil
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeFormat)
}

func formatNullTime(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: formatTime(*t), Valid: true}
}

func parseTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("store: parse timestamp: %w", err)
	}
	return t.UTC(), nil
}

func parseNullTime(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func intToBool(v int) bool {
	return v != 0
}

func nullInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func ptrInt64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	out := v.Int64
	return &out
}

func nullBoolToInt(v *bool) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(boolToInt(*v)), Valid: true}
}

func ptrBoolFromNullInt(v sql.NullInt64) *bool {
	if !v.Valid {
		return nil
	}
	out := v.Int64 != 0
	return &out
}

// mapDBError converts SQLite driver errors into stable sentinel errors without
// leaking sensitive column values.
func mapDBError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") {
		return fmt.Errorf("%s: %w", op, ErrConflict)
	}
	if strings.Contains(msg, "CHECK constraint failed") || strings.Contains(msg, "FOREIGN KEY constraint failed") || strings.Contains(msg, "NOT NULL constraint failed") {
		return fmt.Errorf("%s: %w", op, ErrInvalidInput)
	}
	return fmt.Errorf("%s: %w", op, err)
}
