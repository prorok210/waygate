package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns        = 25
	defaultMinConns        = 2
	defaultMaxConnLifetime = 30 * time.Minute
	defaultMaxConnIdleTime = 5 * time.Minute
	defaultConnectTimeout  = 10 * time.Second
)

var (
	// ErrNotFound is returned when a queried record does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrConflict is returned when an insert or update violates a UNIQUE constraint.
	ErrConflict = errors.New("store: conflict")
	// ErrRoutingProfileCoreTypeConflict is returned when changing a node's core_type
	// while routing profiles are still bound to that node.
	ErrRoutingProfileCoreTypeConflict = errors.New("store: cannot change core_type while routing profiles are bound")
	// ErrInvalidInput is returned when a caller supplies an invalid argument.
	ErrInvalidInput = errors.New("store: invalid input")
	// ErrLastAdmin is returned when attempting to delete the sole remaining admin account.
	ErrLastAdmin = errors.New("store: cannot delete last admin")
	// ErrLastOwner is returned when attempting to delete or demote the sole remaining owner account.
	ErrLastOwner = errors.New("store: cannot remove or demote last owner")
	// ErrSchemaOutOfDate is returned when AutoMigrate is false and pending migrations exist.
	ErrSchemaOutOfDate = errors.New("store: database schema is out of date; run 'waygated migrate'")
)

// OpenOptions configures a PostgreSQL-backed Store.
type OpenOptions struct {
	DSN             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	ConnectTimeout  time.Duration
	AutoMigrate     bool
}

// PoolStats describes current pgxpool connection counts.
type PoolStats struct {
	AcquiredConns int32
	IdleConns     int32
	TotalConns    int32
	MaxConns      int32
}

// DatabaseInfo summarizes runtime PostgreSQL health, version, schema, and pool state.
type DatabaseInfo struct {
	Engine        string
	Status        string
	ServerVersion string
	SchemaVersion int
	Pool          PoolStats
}

// Store wraps a PostgreSQL pgxpool connection pool and versioned schema migrations.
type Store struct {
	pool *pgxpool.Pool
}

func openPool(ctx context.Context, opts OpenOptions) (*pgxpool.Pool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	poolCfg, connectTimeout, err := buildPoolConfig(opts)
	if err != nil {
		return nil, err
	}

	initCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(initCtx, poolCfg)
	if err != nil {
		return nil, errors.New("store: initialize postgres pool failed")
	}

	if err := pool.Ping(initCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping postgres: %w", err)
	}
	return pool, nil
}

// Open initializes a PostgreSQL connection pool, verifies connectivity, and either
// applies pending schema migrations (when opts.AutoMigrate is true) or verifies
// that the schema matches the binary's expected migration version.
func Open(ctx context.Context, opts OpenOptions) (*Store, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	pool, err := openPool(ctx, opts)
	if err != nil {
		return nil, err
	}

	s := &Store{pool: pool}
	if opts.AutoMigrate {
		if err := s.Migrate(ctx); err != nil {
			pool.Close()
			return nil, err
		}
	} else {
		if err := s.verifySchemaCurrent(ctx); err != nil {
			pool.Close()
			return nil, err
		}
	}
	return s, nil
}

func buildPoolConfig(opts OpenOptions) (*pgxpool.Config, time.Duration, error) {
	dsn := strings.TrimSpace(opts.DSN)
	if dsn == "" {
		return nil, 0, fmt.Errorf("%w: postgres DSN must not be empty", ErrInvalidInput)
	}
	if strings.ContainsRune(dsn, '\x00') {
		return nil, 0, fmt.Errorf("%w: postgres DSN contains NUL byte", ErrInvalidInput)
	}

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Never leak raw DSN credentials in parse errors.
		return nil, 0, fmt.Errorf("%w: invalid postgres DSN", ErrInvalidInput)
	}

	maxConns := opts.MaxConns
	if maxConns <= 0 {
		maxConns = defaultMaxConns
	}
	minConns := opts.MinConns
	if minConns < 0 {
		minConns = defaultMinConns
	}
	if minConns > maxConns {
		minConns = maxConns
	}
	maxLifetime := opts.MaxConnLifetime
	if maxLifetime <= 0 {
		maxLifetime = defaultMaxConnLifetime
	}
	maxIdle := opts.MaxConnIdleTime
	if maxIdle <= 0 {
		maxIdle = defaultMaxConnIdleTime
	}
	connectTimeout := opts.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = defaultConnectTimeout
	}

	poolCfg.MaxConns = maxConns
	poolCfg.MinConns = minConns
	poolCfg.MaxConnLifetime = maxLifetime
	poolCfg.MaxConnIdleTime = maxIdle
	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	poolCfg.ConnConfig.RuntimeParams["TimeZone"] = "UTC"
	if poolCfg.ConnConfig.ConnectTimeout <= 0 || opts.ConnectTimeout > 0 {
		poolCfg.ConnConfig.ConnectTimeout = connectTimeout
	}
	return poolCfg, connectTimeout, nil
}

// Close closes the underlying PostgreSQL connection pool.
func (s *Store) Close() error {
	if s == nil || s.pool == nil {
		return nil
	}
	s.pool.Close()
	return nil
}

// Ping verifies PostgreSQL connectivity.
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("store: database is closed")
	}
	return s.pool.Ping(ctx)
}

// PoolStats returns a snapshot of the pgxpool connection statistics.
func (s *Store) PoolStats() PoolStats {
	if s == nil || s.pool == nil {
		return PoolStats{}
	}
	st := s.pool.Stat()
	return PoolStats{
		AcquiredConns: st.AcquiredConns(),
		IdleConns:     st.IdleConns(),
		TotalConns:    st.TotalConns(),
		MaxConns:      st.MaxConns(),
	}
}

// DatabaseInfo queries live PostgreSQL status, server version, schema version, and pool stats.
// When the database is unreachable or queries fail, it returns Status="degraded" without
// exposing raw database errors.
func (s *Store) DatabaseInfo(ctx context.Context) DatabaseInfo {
	info := DatabaseInfo{
		Engine: "postgresql",
		Status: "degraded",
		Pool:   s.PoolStats(),
	}
	if s == nil || s.pool == nil {
		return info
	}
	if err := s.pool.Ping(ctx); err != nil {
		return info
	}

	var serverVersion string
	if err := s.pool.QueryRow(ctx, `SELECT current_setting('server_version')`).Scan(&serverVersion); err != nil {
		return info
	}
	schemaVersion, err := s.SchemaVersion(ctx)
	if err != nil {
		return info
	}

	info.Status = "ok"
	info.ServerVersion = normalizeServerVersion(serverVersion)
	info.SchemaVersion = schemaVersion
	info.Pool = s.PoolStats()
	return info
}

func normalizeServerVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.IndexByte(trimmed, ' '); idx > 0 {
		return trimmed[:idx]
	}
	return trimmed
}

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

func utcTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

func utcPtrTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC().Truncate(time.Microsecond)
	return &v
}

// compactJSON removes insignificant whitespace inserted by PostgreSQL JSONB::text
// so scanned JSON strings stay compact and consistent with encoding/json.Marshal.
func compactJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "[]" {
		return trimmed
	}
	var buf bytes.Buffer
	buf.Grow(len(trimmed))
	if err := json.Compact(&buf, []byte(trimmed)); err != nil {
		return trimmed
	}
	return buf.String()
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func requireAffected(tag pgconn.CommandTag) error {
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// mapDBError converts pgx/PostgreSQL errors into stable sentinel errors without
// leaking sensitive column values or raw SQL details.
func mapDBError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%s: %w", op, ErrConflict)
		case "23502", "23503", "23514", "22P02": // not_null, foreign_key, check, invalid_text_representation
			return fmt.Errorf("%s: %w", op, ErrInvalidInput)
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

// mapDeleteDBError maps PostgreSQL ON DELETE RESTRICT violations (23503) to
// ErrConflict so concurrent reference races on DELETE return 409 instead of 400.
func mapDeleteDBError(op string, err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return fmt.Errorf("%s: %w", op, ErrConflict)
	}
	return mapDBError(op, err)
}

// Pool exposes the underlying pgx connection pool for cluster coordination such as leader election.
func (s *Store) Pool() *pgxpool.Pool {
	if s == nil {
		return nil
	}
	return s.pool
}
