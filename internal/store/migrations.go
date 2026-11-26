package store

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

var migrationFilenameRe = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)

type migration struct {
	version int
	name    string
	sql     string
}

func loadEmbeddedMigrations() ([]migration, error) {
	return loadMigrationsFromFS(migrationsFS, "migrations")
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
			// Unclosed block comment: let SQLite reject as a syntax error.
			return false
		}
		return false
	}
	return true
}

func (s *Store) migrate() error {
	ctx := context.Background()
	migs, err := loadEmbeddedMigrations()
	if err != nil {
		return err
	}

	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	);`); err != nil {
		return fmt.Errorf("store: ensure schema_migrations: %w", err)
	}

	applied := make(map[int]bool)
	maxApplied := 0
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan schema_migrations: %w", err)
		}
		if v <= 0 {
			_ = rows.Close()
			return fmt.Errorf("store: invalid applied schema migration version %d", v)
		}
		applied[v] = true
		if v > maxApplied {
			maxApplied = v
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("store: iterate schema_migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close schema_migrations rows: %w", err)
	}

	latestKnown := migs[len(migs)-1].version
	if maxApplied > latestKnown {
		return fmt.Errorf("store: database schema version %d is newer than supported version %d", maxApplied, latestKnown)
	}

	for _, m := range migs {
		if applied[m.version] {
			continue
		}
		if err := s.applyMigration(m); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) applyMigration(m migration) error {
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin migration %d (%s): %w", m.version, m.name, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return fmt.Errorf("store: migration %d (%s): %w", m.version, m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`,
		m.version, formatTime(nowUTC()),
	); err != nil {
		return fmt.Errorf("store: record migration %d (%s): %w", m.version, m.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit migration %d (%s): %w", m.version, m.name, err)
	}
	committed = true
	return nil
}

// SchemaVersion returns the highest applied migration version (0 if none).
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: query schema version: %w", err)
	}
	return v, nil
}
