package config

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Default and bounding constants for PostgreSQL connection pool configuration.
const (
	DefaultDBMaxConns           = 25
	DefaultDBMinConns           = 2
	DefaultDBMaxConnLifetimeSec = 1800
	DefaultDBMaxConnIdleSec     = 300
	DefaultDBConnectTimeoutSec  = 10

	// MinDBMaxConns is 2 because control-plane leader election pins one session-level
	// advisory-lock connection on the shared pool; max_conns=1 would deadlock background loops.
	// Multi-replica leader election requires direct/session-mode PostgreSQL (not transaction pooling).
	MinDBMaxConns           = 2
	MaxDBMaxConns           = 500
	MinDBMaxConnLifetimeSec = 30
	MaxDBMaxConnLifetimeSec = 86400
	MinDBMaxConnIdleSec     = 10
	MaxDBMaxConnIdleSec     = 86400
	MinDBConnectTimeoutSec  = 1
	MaxDBConnectTimeoutSec  = 120
)

// DatabaseConfig holds PostgreSQL connection and pool settings.
// The resolved DSN is stored unexported and is strictly omitted from JSON,
// String(), GoString(), LogValue(), and error messages.
type DatabaseConfig struct {
	URLFile            string `json:"url_file"`
	MaxConns           int    `json:"max_conns"`
	MinConns           int    `json:"min_conns"`
	MaxConnLifetimeSec int    `json:"max_conn_lifetime_sec"`
	MaxConnIdleSec     int    `json:"max_conn_idle_sec"`
	ConnectTimeoutSec  int    `json:"connect_timeout_sec"`
	AutoMigrate        bool   `json:"auto_migrate"`

	url         string
	urlFromFile bool
}

// DefaultDatabaseConfig returns safe PostgreSQL pool defaults with auto-migrate enabled.
func DefaultDatabaseConfig() DatabaseConfig {
	return DatabaseConfig{
		MaxConns:           DefaultDBMaxConns,
		MinConns:           DefaultDBMinConns,
		MaxConnLifetimeSec: DefaultDBMaxConnLifetimeSec,
		MaxConnIdleSec:     DefaultDBMaxConnIdleSec,
		ConnectTimeoutSec:  DefaultDBConnectTimeoutSec,
		AutoMigrate:        true,
	}
}

// URL returns the configured or loaded PostgreSQL connection DSN.
func (d *DatabaseConfig) URL() string {
	if d == nil {
		return ""
	}
	return d.url
}

// SetURL sets the unexported inline PostgreSQL DSN programmatically.
func (d *DatabaseConfig) SetURL(dsn string) {
	if d == nil {
		return
	}
	d.url = dsn
	d.urlFromFile = false
}

// LoadURL reads URLFile symlink-safely (Lstat + O_NOFOLLOW, regular file,
// mode <= 0600, bounded read <= 4 KiB), validates DSN syntax without leaking
// credentials in errors, caches it internally, and returns it.
func (d *DatabaseConfig) LoadURL() (string, error) {
	if d == nil {
		return "", fmt.Errorf("%w: database config is nil", ErrInvalidConfig)
	}
	if strings.TrimSpace(d.URLFile) == "" {
		return "", fmt.Errorf("%w: database.url_file is required", ErrInvalidConfig)
	}
	raw, err := readFileNoSymlink(d.URLFile, MaxDatabaseURLFileBytes, true)
	if err != nil {
		return "", fmt.Errorf("config: load database url file: %w", err)
	}
	dsn := strings.TrimRight(string(raw), "\r\n")
	if err := validateDatabaseURL(dsn); err != nil {
		return "", err
	}
	d.url = dsn
	d.urlFromFile = true
	return dsn, nil
}

// MaxConnLifetime returns MaxConnLifetimeSec as a time.Duration.
func (d *DatabaseConfig) MaxConnLifetime() time.Duration {
	return time.Duration(d.MaxConnLifetimeSec) * time.Second
}

// MaxConnIdleTime returns MaxConnIdleSec as a time.Duration.
func (d *DatabaseConfig) MaxConnIdleTime() time.Duration {
	return time.Duration(d.MaxConnIdleSec) * time.Second
}

// ConnectTimeout returns ConnectTimeoutSec as a time.Duration.
func (d *DatabaseConfig) ConnectTimeout() time.Duration {
	return time.Duration(d.ConnectTimeoutSec) * time.Second
}

// String formats DatabaseConfig safely with the connection URL redacted.
func (d DatabaseConfig) String() string {
	return fmt.Sprintf(
		"DatabaseConfig{URLFile:%q, URL:%s, MaxConns:%d, MinConns:%d, MaxConnLifetimeSec:%d, MaxConnIdleSec:%d, ConnectTimeoutSec:%d, AutoMigrate:%t}",
		d.URLFile, redactedValue, d.MaxConns, d.MinConns, d.MaxConnLifetimeSec, d.MaxConnIdleSec, d.ConnectTimeoutSec, d.AutoMigrate,
	)
}

// GoString formats DatabaseConfig safely for %#v without exposing credentials.
func (d DatabaseConfig) GoString() string {
	return d.String()
}

// LogValue implements slog.LogValuer with credential redaction.
func (d DatabaseConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("url_file", d.URLFile),
		slog.String("url", redactedValue),
		slog.Int("max_conns", d.MaxConns),
		slog.Int("min_conns", d.MinConns),
		slog.Int("max_conn_lifetime_sec", d.MaxConnLifetimeSec),
		slog.Int("max_conn_idle_sec", d.MaxConnIdleSec),
		slog.Int("connect_timeout_sec", d.ConnectTimeoutSec),
		slog.Bool("auto_migrate", d.AutoMigrate),
	)
}

type rawDatabaseConfig struct {
	URL                *string `json:"url"`
	URLFile            *string `json:"url_file"`
	MaxConns           *int    `json:"max_conns"`
	MinConns           *int    `json:"min_conns"`
	MaxConnLifetimeSec *int    `json:"max_conn_lifetime_sec"`
	MaxConnIdleSec     *int    `json:"max_conn_idle_sec"`
	ConnectTimeoutSec  *int    `json:"connect_timeout_sec"`
	AutoMigrate        *bool   `json:"auto_migrate"`
}

func validateDatabaseURL(dsn string) error {
	if strings.TrimSpace(dsn) == "" || strings.TrimSpace(dsn) != dsn || containsControl(dsn) || strings.ContainsRune(dsn, 0) {
		return fmt.Errorf("%w: database.url must be non-empty without surrounding whitespace or control characters", ErrInvalidConfig)
	}
	if _, err := pgxpool.ParseConfig(dsn); err != nil {
		// Never include the raw pgx parse error or DSN because it may echo credentials.
		return fmt.Errorf("%w: database.url is not a valid PostgreSQL connection string", ErrInvalidConfig)
	}
	return nil
}

func validateDatabasePool(d *DatabaseConfig) error {
	if err := validateIntRange("database.max_conns", d.MaxConns, MinDBMaxConns, MaxDBMaxConns); err != nil {
		return err
	}
	if err := validateIntRange("database.min_conns", d.MinConns, 0, d.MaxConns); err != nil {
		return err
	}
	if err := validateIntRange("database.max_conn_lifetime_sec", d.MaxConnLifetimeSec, MinDBMaxConnLifetimeSec, MaxDBMaxConnLifetimeSec); err != nil {
		return err
	}
	if err := validateIntRange("database.max_conn_idle_sec", d.MaxConnIdleSec, MinDBMaxConnIdleSec, MaxDBMaxConnIdleSec); err != nil {
		return err
	}
	return validateIntRange("database.connect_timeout_sec", d.ConnectTimeoutSec, MinDBConnectTimeoutSec, MaxDBConnectTimeoutSec)
}

func (c *Config) validateDatabase() error {
	d := &c.Database
	if err := validateDatabasePool(d); err != nil {
		return err
	}

	hasFile := strings.TrimSpace(d.URLFile) != ""
	if !hasFile && d.urlFromFile {
		d.url = ""
		d.urlFromFile = false
	}
	hasInline := d.url != "" && !d.urlFromFile
	if hasFile && hasInline {
		return fmt.Errorf("%w: database.url and database.url_file are mutually exclusive", ErrInvalidConfig)
	}
	if !hasFile && !hasInline {
		return fmt.Errorf("%w: database.url or database.url_file is required", ErrInvalidConfig)
	}
	if hasFile {
		if err := validateConfigPathField("database.url_file", d.URLFile); err != nil {
			return err
		}
		if filepath.Clean(d.URLFile) == filepath.Clean(c.MasterKeyPath) {
			return fmt.Errorf("%w: database.url_file must not equal master_key_path", ErrInvalidConfig)
		}
		return nil
	}
	return validateDatabaseURL(d.url)
}

func applyDatabaseEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	ensureDB := func() *rawDatabaseConfig {
		if raw.Database == nil {
			raw.Database = &rawDatabaseConfig{}
		}
		return raw.Database
	}

	urlVal, hasWaygateURL := lookup("WAYGATE_DATABASE_URL")
	fileVal, hasWaygateFile := lookup("WAYGATE_DATABASE_URL_FILE")
	fallbackURL, hasFallbackURL := lookup("DATABASE_URL")

	switch {
	case hasWaygateURL && hasWaygateFile:
		db := ensureDB()
		u, f := urlVal, fileVal
		db.URL = &u
		db.URLFile = &f
	case hasWaygateURL:
		db := ensureDB()
		u := urlVal
		db.URL = &u
		db.URLFile = nil
	case hasWaygateFile:
		db := ensureDB()
		f := fileVal
		db.URLFile = &f
		db.URL = nil
	case hasFallbackURL:
		db := ensureDB()
		u := fallbackURL
		db.URL = &u
		db.URLFile = nil
	}

	return applyDatabasePoolEnvOverrides(ensureDB, lookup)
}

func applyDatabasePoolEnvOverrides(ensureDB func() *rawDatabaseConfig, lookup func(string) (string, bool)) error {
	intBindings := []struct {
		env    string
		assign func(*rawDatabaseConfig, *int)
	}{
		{"WAYGATE_DB_MAX_CONNS", func(d *rawDatabaseConfig, v *int) { d.MaxConns = v }},
		{"WAYGATE_DB_MIN_CONNS", func(d *rawDatabaseConfig, v *int) { d.MinConns = v }},
		{"WAYGATE_DB_MAX_CONN_LIFETIME_SEC", func(d *rawDatabaseConfig, v *int) { d.MaxConnLifetimeSec = v }},
		{"WAYGATE_DB_MAX_CONN_IDLE_SEC", func(d *rawDatabaseConfig, v *int) { d.MaxConnIdleSec = v }},
		{"WAYGATE_DB_CONNECT_TIMEOUT_SEC", func(d *rawDatabaseConfig, v *int) { d.ConnectTimeoutSec = v }},
	}
	for _, b := range intBindings {
		v, ok := lookup(b.env)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid integer in %s", ErrInvalidConfig, b.env)
		}
		b.assign(ensureDB(), &n)
	}
	if v, ok := lookup("WAYGATE_DB_AUTO_MIGRATE"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid boolean in WAYGATE_DB_AUTO_MIGRATE", ErrInvalidConfig)
		}
		ensureDB().AutoMigrate = &b
	}
	return nil
}

func applyDatabaseRaw(dst *DatabaseConfig, src *rawDatabaseConfig) {
	if src.URL != nil {
		dst.SetURL(*src.URL)
	}
	applyOpt(&dst.URLFile, src.URLFile)
	applyOpt(&dst.MaxConns, src.MaxConns)
	applyOpt(&dst.MinConns, src.MinConns)
	applyOpt(&dst.MaxConnLifetimeSec, src.MaxConnLifetimeSec)
	applyOpt(&dst.MaxConnIdleSec, src.MaxConnIdleSec)
	applyOpt(&dst.ConnectTimeoutSec, src.ConnectTimeoutSec)
	applyOpt(&dst.AutoMigrate, src.AutoMigrate)
}
