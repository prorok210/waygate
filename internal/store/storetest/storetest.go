package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/prorok210/waygate/internal/store"
)

// EnvDatabaseURL is the environment variable pointing Go tests at a PostgreSQL test server.
const EnvDatabaseURL = "WAYGATE_TEST_DATABASE_URL"

// BaseDSN returns the configured PostgreSQL test DSN or fails the test immediately
// with instructions so database tests are never silently skipped.
func BaseDSN(t testing.TB) string {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(EnvDatabaseURL))
	if dsn == "" {
		t.Fatalf("%s is not set; run 'make test-db-up' and export %s=postgres://waygate:waygate@127.0.0.1:55432/waygate_test?sslmode=disable", EnvDatabaseURL, EnvDatabaseURL)
	}
	return dsn
}

// NewSchemaDSN creates a fresh isolated PostgreSQL schema for the current test,
// registers t.Cleanup to drop the schema with CASCADE, and returns a DSN scoped
// to that schema via search_path.
func NewSchemaDSN(t testing.TB) string {
	t.Helper()
	baseDSN := BaseDSN(t)
	schema := randomSchemaName(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, baseDSN)
	if err != nil {
		t.Fatalf("storetest: connect postgres (%s): %v", EnvDatabaseURL, err)
	}
	defer func() { _ = conn.Close(ctx) }()

	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("storetest: create schema %s: %v", schema, err)
	}

	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()
		c, cerr := pgx.Connect(dropCtx, baseDSN)
		if cerr != nil {
			return
		}
		defer func() { _ = c.Close(dropCtx) }()
		_, _ = c.Exec(dropCtx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	})

	return withSearchPath(baseDSN, schema)
}

// Bound concurrent DDL bootstraps per test binary to keep PostgreSQL's shared lock
// table well below default max_locks_per_transaction=64 under parallel test packages.
var bootstrapSem = make(chan struct{}, 4)

// Open creates an isolated schema, opens a migrated *store.Store against it
// using batched-transaction bootstrap, and registers cleanup for both the pool and schema.
func Open(t testing.TB) *store.Store {
	t.Helper()
	dsn := NewSchemaDSN(t)
	bootstrapSem <- struct{}{}
	st, err := store.OpenBootstrappedForTest(context.Background(), store.OpenOptions{
		DSN:            dsn,
		MaxConns:       4,
		MinConns:       0,
		ConnectTimeout: 10 * time.Second,
	})
	<-bootstrapSem
	if err != nil {
		t.Fatalf("storetest: open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func randomSchemaName(t testing.TB) string {
	t.Helper()
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		t.Fatalf("storetest: generate schema name: %v", err)
	}
	return "wg_test_" + hex.EncodeToString(buf[:])
}

func withSearchPath(baseDSN, schema string) string {
	u, err := url.Parse(baseDSN)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		// Keyword/value DSN fallback.
		return fmt.Sprintf("%s search_path=%s", baseDSN, schema)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
