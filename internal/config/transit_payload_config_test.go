package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func TestTransitPayloadProbeConfigValidationAndEnv(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.Database.SetURL("postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable")
		return &cfg
	}

	// Disabled by default (zero interval).
	cfg := base()
	assert.Zero(t, cfg.TransitPayloadProbeIntervalSec)
	assert.Zero(t, cfg.TransitPayloadProbeBytes)
	assert.Empty(t, cfg.TransitPayloadProbeURL)
	require.NoError(t, cfg.Validate())

	// Valid enabled configuration.
	cfg.TransitPayloadProbeIntervalSec = 600
	cfg.TransitPayloadProbeBytes = proto.DefaultTransitPayloadBytes
	cfg.TransitPayloadProbeURL = "https://probe.example.com/payload.bin"
	require.NoError(t, cfg.Validate())
	assert.Equal(t, 600, cfg.TransitPayloadProbeIntervalSec)

	// Invalid interval bounds.
	badInterval := base()
	badInterval.TransitPayloadProbeIntervalSec = MinTransitPayloadProbeIntervalSec - 1
	require.ErrorIs(t, badInterval.Validate(), ErrInvalidConfig)

	badInterval.TransitPayloadProbeIntervalSec = MaxTransitPayloadProbeIntervalSec + 1
	require.ErrorIs(t, badInterval.Validate(), ErrInvalidConfig)

	// Invalid payload byte bounds.
	badBytes := base()
	badBytes.TransitPayloadProbeBytes = proto.MinTransitPayloadBytes - 1
	require.ErrorIs(t, badBytes.Validate(), ErrInvalidConfig)

	badBytes.TransitPayloadProbeBytes = proto.MaxTransitPayloadBytes + 1
	require.ErrorIs(t, badBytes.Validate(), ErrInvalidConfig)

	// SSRF-blocked URL rejected.
	badURL := base()
	badURL.TransitPayloadProbeURL = "https://127.0.0.1/payload.bin"
	require.ErrorIs(t, badURL.Validate(), ErrInvalidConfig)

	// Env overrides parse cleanly.
	env := map[string]string{
		"WAYGATE_DATABASE_URL":                       "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable",
		"WAYGATE_TRANSIT_PAYLOAD_PROBE_INTERVAL_SEC": "300",
		"WAYGATE_TRANSIT_PAYLOAD_PROBE_BYTES":        "32768",
		"WAYGATE_TRANSIT_PAYLOAD_PROBE_URL":          "https://probe.example.com/32k",
	}
	loaded, err := LoadWithEnv("", func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	require.NoError(t, err)
	assert.Equal(t, 300, loaded.TransitPayloadProbeIntervalSec)
	assert.Equal(t, 32768, loaded.TransitPayloadProbeBytes)
	assert.Equal(t, "https://probe.example.com/32k", loaded.TransitPayloadProbeURL)
}
