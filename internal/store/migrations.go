package store

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

var migrationFilenameRe = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)

const migrationAdvisoryLockNamespace = "waygate:schema_migrations"

type migration struct {
	version int
	name    string
	sql     string
}

var (
	embeddedMigrationsOnce sync.Once
	embeddedMigrations     []migration
	embeddedMigrationsErr  error
)

const (
	testBootstrapBatchSize    = 4
	testBootstrapSchemaPrefix = "wg_test_"
)

func loadEmbeddedMigrations() ([]migration, error) {
	embeddedMigrationsOnce.Do(func() {
		embeddedMigrations, embeddedMigrationsErr = loadMigrationsFromFS(migrationsFS, "migrations")
	})
	if embeddedMigrationsErr != nil {
		return nil, embeddedMigrationsErr
	}
	return embeddedMigrations, nil
}

func loadMigrationsFromFS(fsys fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("store: read migrations dir %q: %w", dir, err)
	}

	seen := make(map[int]string, len(entries))
	list := make([]migration, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			return nil, fmt.Errorf("store: unexpected directory %q in migrations", name)
		}
		matches := migrationFilenameRe.FindStringSubmatch(name)
		if matches == nil {
			return nil, fmt.Errorf("store: invalid migration filename %q", name)
		}
		version, err := strconv.Atoi(matches[1])
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("store: invalid migration version in %q", name)
		}
		if prev, exists := seen[version]; exists {
			return nil, fmt.Errorf("store: duplicate migration version %d (%q and %q)", version, prev, name)
		}
		seen[version] = name

		raw, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("store: read migration %q: %w", name, err)
		}
		sqlText := strings.TrimSpace(string(raw))
		if isEmptySQL(sqlText) {
			return nil, fmt.Errorf("store: migration %q is empty", name)
		}
		list = append(list, migration{
			version: version,
			name:    name,
			sql:     sqlText,
		})
	}

	if len(list) == 0 {
		return nil, fmt.Errorf("store: no migration files found in %q", dir)
	}

	slices.SortFunc(list, func(a, b migration) int {
		if c := cmp.Compare(a.version, b.version); c != 0 {
			return c
		}
		return cmp.Compare(a.name, b.name)
	})

	for i, m := range list {
		want := i + 1
		if m.version != want {
			return nil, fmt.Errorf("store: non-monotonic migration version in %q: got %d, want %d", m.name, m.version, want)
		}
	}

	return list, nil
}

func isEmptySQL(sqlText string) bool {
	s := sqlText
	for len(s) > 0 {
		s = strings.TrimSpace(s)
		if s == "" {
			return true
		}
		if strings.HasPrefix(s, ";") {
			s = s[1:]
			continue
		}
		if strings.HasPrefix(s, "--") {
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = s[idx+1:]
				continue
			}
			return true
		}
		if strings.HasPrefix(s, "/*") {
			if idx := strings.Index(s[2:], "*/"); idx >= 0 {
				s = s[2+idx+2:]
				continue
			}
			// Unclosed block comment: let PostgreSQL reject as a syntax error.
			return false
		}
		return false
	}
	return true
}

// Migrate acquires a schema-scoped PostgreSQL advisory lock, applies all pending
// embedded SQL migrations in version order, and idempotently seeds built-in alert rules.
func (s *Store) Migrate(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("store: database is closed")
	}
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		return err
	}

	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("store: acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx,
		`SELECT pg_advisory_lock(hashtext($1), hashtext(current_schema()))`,
		migrationAdvisoryLockNamespace,
	); err != nil {
		return fmt.Errorf("store: acquire migration advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var unlocked bool
		unlockErr := conn.QueryRow(unlockCtx,
			`SELECT pg_advisory_unlock(hashtext($1), hashtext(current_schema()))`,
			migrationAdvisoryLockNamespace,
		).Scan(&unlocked)
		if unlockErr != nil || !unlocked {
			// Drop the physical session so pgxpool never reuses a connection holding an advisory lock.
			_ = conn.Conn().Close(unlockCtx)
		}
	}()

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL
	)`); err != nil {
		return fmt.Errorf("store: ensure schema_migrations: %w", err)
	}

	applied, maxApplied, err := readAppliedMigrations(ctx, conn)
	if err != nil {
		return err
	}

	latestKnown := migs[len(migs)-1].version
	if maxApplied > latestKnown {
		return fmt.Errorf("store: database schema version %d is newer than supported version %d", maxApplied, latestKnown)
	}

	for _, m := range migs {
		if applied[m.version] {
			continue
		}
		if err := applyMigrationOnConn(ctx, conn, m); err != nil {
			return err
		}
	}
	return s.seedDefaultAlertRulesOnConn(ctx, conn)
}

// OpenBootstrappedForTest opens a Store against a fresh empty isolated test schema
// (current_schema() must start with "wg_test_") and applies all embedded migrations
// plus built-in alert rule seeds in small batched transactions to stay well within
// PostgreSQL's default max_locks_per_transaction=64. It fails closed if the schema
// is not a wg_test_* schema or if schema_migrations already exists.
func OpenBootstrappedForTest(ctx context.Context, opts OpenOptions) (*Store, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	pool, err := openPool(ctx, opts)
	if err != nil {
		return nil, err
	}

	s := &Store{pool: pool}
	if err := s.bootstrapFreshSchemaBatched(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) bootstrapFreshSchemaBatched(ctx context.Context) error {
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		return err
	}

	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("store: acquire bootstrap connection: %w", err)
	}
	defer conn.Release()

	var schemaName string
	if err := conn.QueryRow(ctx, `SELECT current_schema()`).Scan(&schemaName); err != nil {
		return fmt.Errorf("store: inspect current_schema for test bootstrap: %w", err)
	}
	if !strings.HasPrefix(schemaName, testBootstrapSchemaPrefix) {
		return fmt.Errorf("%w: OpenBootstrappedForTest requires a %s* schema, got %q", ErrInvalidInput, testBootstrapSchemaPrefix, schemaName)
	}

	appliedAt := nowUTC()
	for start := 0; start < len(migs); start += testBootstrapBatchSize {
		end := min(start+testBootstrapBatchSize, len(migs))
		isFirst := start == 0
		isLast := end == len(migs)
		if err := applyBootstrapBatch(ctx, conn, migs[start:end], appliedAt, isFirst, isLast); err != nil {
			return err
		}
	}
	return nil
}

func applyBootstrapBatch(
	ctx context.Context,
	conn *pgxpool.Conn,
	batch []migration,
	appliedAt time.Time,
	isFirst bool,
	isLast bool,
) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin test schema bootstrap batch: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if isFirst {
		// Fail closed if schema_migrations already exists (not a fresh empty test schema).
		if _, err := tx.Exec(ctx, `CREATE TABLE schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL
		)`); err != nil {
			return fmt.Errorf("store: create schema_migrations in fresh test schema: %w", err)
		}
	}

	for _, m := range batch {
		if _, err := tx.Exec(ctx, m.sql); err != nil {
			return fmt.Errorf("store: bootstrap migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES($1, $2)`,
			m.version, appliedAt,
		); err != nil {
			return fmt.Errorf("store: record bootstrap migration %d (%s): %w", m.version, m.name, err)
		}
	}

	if isLast {
		if err := seedDefaultAlertRulesOnTx(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit test schema bootstrap batch: %w", err)
	}
	committed = true
	return nil
}

func (s *Store) verifySchemaCurrent(ctx context.Context) error {
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		return err
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("store: acquire schema check connection: %w", err)
	}
	defer conn.Release()

	applied, maxApplied, err := readAppliedMigrations(ctx, conn)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return fmt.Errorf("%w: schema_migrations table missing", ErrSchemaOutOfDate)
		}
		return err
	}

	latestKnown := migs[len(migs)-1].version
	if maxApplied > latestKnown {
		return fmt.Errorf("store: database schema version %d is newer than supported version %d", maxApplied, latestKnown)
	}
	for _, m := range migs {
		if !applied[m.version] {
			return fmt.Errorf("%w: missing migration %d (%s)", ErrSchemaOutOfDate, m.version, m.name)
		}
	}
	return nil
}

func readAppliedMigrations(ctx context.Context, conn *pgxpool.Conn) (map[int]bool, int, error) {
	applied := make(map[int]bool)
	maxApplied := 0
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, 0, fmt.Errorf("store: read schema_migrations: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, 0, fmt.Errorf("store: scan schema_migrations: %w", err)
		}
		if v <= 0 {
			return nil, 0, fmt.Errorf("store: invalid applied schema migration version %d", v)
		}
		applied[v] = true
		if v > maxApplied {
			maxApplied = v
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate schema_migrations: %w", err)
	}
	return applied, maxApplied, nil
}

func applyMigrationOnConn(ctx context.Context, conn *pgxpool.Conn, m migration) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin migration %d (%s): %w", m.version, m.name, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err := tx.Exec(ctx, m.sql); err != nil {
		return fmt.Errorf("store: migration %d (%s): %w", m.version, m.name, err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO schema_migrations(version, applied_at) VALUES($1, $2)`,
		m.version, nowUTC(),
	); err != nil {
		return fmt.Errorf("store: record migration %d (%s): %w", m.version, m.name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit migration %d (%s): %w", m.version, m.name, err)
	}
	committed = true
	return nil
}

// SchemaVersion returns the highest applied migration version (0 if none).
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	if s == nil || s.pool == nil {
		return 0, errors.New("store: postgres store is not initialized")
	}
	var v int
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: query schema version: %w", err)
	}
	return v, nil
}
