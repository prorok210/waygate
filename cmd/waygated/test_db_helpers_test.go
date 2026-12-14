package main

import (
	"testing"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

// setTestDatabase configures cfg.Database with a fresh isolated PostgreSQL schema
// and bounded test pool sizes so concurrent suites do not exhaust server connections.
func setTestDatabase(t *testing.T, cfg *config.Config) {
	t.Helper()
	dsn := storetest.NewSchemaDSN(t)
	cfg.Database.SetURL(dsn)
	cfg.Database.MaxConns = 4
	cfg.Database.MinConns = 0
}

// testDBEnv returns a lookupEnv function injecting a fresh isolated PostgreSQL schema
// DSN and small test pool settings, merged with any extra environment variables.
func testDBEnv(t *testing.T, extra map[string]string) (func(string) (string, bool), string) {
	t.Helper()
	dsn := storetest.NewSchemaDSN(t)
	return testEnvWithDSN(dsn, extra), dsn
}

// testEnvWithDSN returns a lookupEnv function injecting the provided PostgreSQL DSN
// and small test pool settings, merged with any extra environment variables.
func testEnvWithDSN(dsn string, extra map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		if extra != nil {
			if v, ok := extra[k]; ok {
				return v, true
			}
		}
		switch k {
		case "WAYGATE_DATABASE_URL":
			return dsn, true
		case "WAYGATE_DB_MAX_CONNS":
			return "4", true
		case "WAYGATE_DB_MIN_CONNS":
			return "0", true
		default:
			return "", false
		}
	}
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	return storetest.Open(t)
}
