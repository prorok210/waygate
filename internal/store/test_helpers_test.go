package store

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
	"github.com/stretchr/testify/require"
)

const testEnvDatabaseURL = "WAYGATE_TEST_DATABASE_URL"

func testBaseDSN(t testing.TB) string {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(testEnvDatabaseURL))
	if dsn == "" {
		t.Fatalf("%s is not set; run 'make test-db-up' and export %s=postgres://waygate:waygate@127.0.0.1:55432/waygate_test?sslmode=disable", testEnvDatabaseURL, testEnvDatabaseURL)
	}
	return dsn
}

func newTestSchemaDSN(t testing.TB) string {
	t.Helper()
	baseDSN := testBaseDSN(t)

	var buf [8]byte
	_, err := rand.Read(buf[:])
	require.NoError(t, err)
	schema := "wg_test_" + hex.EncodeToString(buf[:])

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, baseDSN)
	require.NoError(t, err)
	defer func() { _ = conn.Close(ctx) }()

	_, err = conn.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	require.NoError(t, err)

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

	u, err := url.Parse(baseDSN)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return fmt.Sprintf("%s search_path=%s", baseDSN, schema)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

var testStoreBootstrapSem = make(chan struct{}, 4)

func openTestStore(t testing.TB) *Store {
	t.Helper()
	dsn := newTestSchemaDSN(t)
	testStoreBootstrapSem <- struct{}{}
	s, err := OpenBootstrappedForTest(context.Background(), OpenOptions{
		DSN:            dsn,
		MaxConns:       4,
		MinConns:       0,
		ConnectTimeout: 10 * time.Second,
	})
	<-testStoreBootstrapSem
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}
