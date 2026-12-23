package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validBaseConfig() Config {
	cfg := Default()
	cfg.Database.SetURL("postgres://waygate:pass@127.0.0.1:5432/waygate?sslmode=disable")
	return cfg
}

func TestWebAuthnConfigValidationAndEnv(t *testing.T) {
	t.Run("disabled by default when both empty", func(t *testing.T) {
		cfg := validBaseConfig()
		require.NoError(t, cfg.Validate())
		assert.Empty(t, cfg.WebAuthnRPID)
		assert.Empty(t, cfg.WebAuthnRPOrigins)
		assert.Equal(t, DefaultWebAuthnRPName, cfg.WebAuthnRPName)
	})

	t.Run("accepts canonical https domain and subdomains", func(t *testing.T) {
		cfg := validBaseConfig()
		cfg.WebAuthnRPID = "Example.COM"
		cfg.WebAuthnRPOrigins = []string{"https://example.com/", "https://panel.example.com:8443"}
		cfg.WebAuthnRPName = "Waygate Ops"
		require.NoError(t, cfg.Validate())
		assert.Equal(t, "example.com", cfg.WebAuthnRPID)
		assert.Equal(t, []string{"https://example.com", "https://panel.example.com:8443"}, cfg.WebAuthnRPOrigins)
		assert.Equal(t, "Waygate Ops", cfg.WebAuthnRPName)
	})

	t.Run("accepts http localhost for local development and E2E", func(t *testing.T) {
		cfg := validBaseConfig()
		cfg.WebAuthnRPID = "localhost"
		cfg.WebAuthnRPOrigins = []string{"http://localhost:8090", "https://localhost:8443"}
		require.NoError(t, cfg.Validate())
		assert.Equal(t, "localhost", cfg.WebAuthnRPID)
		assert.Equal(t, []string{"http://localhost:8090", "https://localhost:8443"}, cfg.WebAuthnRPOrigins)
	})

	t.Run("rejects invalid RP ID and origin combinations fail-closed", func(t *testing.T) {
		cases := []struct {
			name    string
			rpID    string
			origins []string
			rpName  string
		}{
			{name: "rp_id without origins", rpID: "example.com"},
			{name: "origins without rp_id", origins: []string{"https://example.com"}},
			{name: "wildcard origin", rpID: "example.com", origins: []string{"*"}},
			{name: "wildcard subdomain origin", rpID: "example.com", origins: []string{"https://*.example.com"}},
			{name: "wildcard rp_id", rpID: "*.example.com", origins: []string{"https://panel.example.com"}},
			{name: "ip rp_id", rpID: "127.0.0.1", origins: []string{"http://127.0.0.1:8090"}},
			{name: "ip origin", rpID: "example.com", origins: []string{"https://192.0.2.1"}},
			{name: "http non-localhost origin", rpID: "example.com", origins: []string{"http://example.com"}},
			{name: "mismatched origin domain", rpID: "example.com", origins: []string{"https://other.example.net"}},
			{name: "suffix spoofing domain", rpID: "example.com", origins: []string{"https://badexample.com"}},
			{name: "origin with path", rpID: "example.com", origins: []string{"https://example.com/login"}},
			{name: "origin with query", rpID: "example.com", origins: []string{"https://example.com?a=1"}},
			{name: "origin with fragment", rpID: "example.com", origins: []string{"https://example.com#x"}},
			{name: "origin with userinfo", rpID: "example.com", origins: []string{"https://user@example.com"}},
			{name: "origin with trailing dot", rpID: "example.com", origins: []string{"https://example.com."}},
			{name: "rp_id with scheme", rpID: "https://example.com", origins: []string{"https://example.com"}},
			{name: "rp_id with port", rpID: "example.com:443", origins: []string{"https://example.com"}},
			{name: "single-label non-localhost", rpID: "intranet", origins: []string{"https://intranet"}},
			{name: "duplicate origins after normalization", rpID: "example.com", origins: []string{"https://example.com", "https://example.com:443/"}},
			{name: "control character in rp_name", rpID: "example.com", origins: []string{"https://example.com"}, rpName: "Way\ngate"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := validBaseConfig()
				cfg.WebAuthnRPID = tc.rpID
				cfg.WebAuthnRPOrigins = tc.origins
				if tc.rpName != "" {
					cfg.WebAuthnRPName = tc.rpName
				}
				err := cfg.Validate()
				require.ErrorIs(t, err, ErrInvalidConfig)
			})
		}
	})

	t.Run("loads WAYGATE_WEBAUTHN env overrides", func(t *testing.T) {
		dir := t.TempDir()
		cfgPath := filepath.Join(dir, "waygated.json")
		require.NoError(t, os.WriteFile(cfgPath, []byte(`{"database":{"url":"postgres://waygate:pass@127.0.0.1:5432/waygate?sslmode=disable"}}`), 0o600))
		t.Setenv("WAYGATE_WEBAUTHN_RP_ID", "panel.example.com")
		t.Setenv("WAYGATE_WEBAUTHN_RP_ORIGINS", "https://panel.example.com,https://sub.panel.example.com:8443")
		t.Setenv("WAYGATE_WEBAUTHN_RP_NAME", "Waygate Prod")
		cfg, err := Load(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "panel.example.com", cfg.WebAuthnRPID)
		assert.Equal(t, []string{"https://panel.example.com", "https://sub.panel.example.com:8443"}, cfg.WebAuthnRPOrigins)
		assert.Equal(t, "Waygate Prod", cfg.WebAuthnRPName)
	})
}
