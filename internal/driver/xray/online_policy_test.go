package xray_test

import (
	"encoding/json"
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateNodeConfigEnablesStatsUserOnline(t *testing.T) {
	state := sampleCluster(t)
	raw, _, err := GenerateNodeConfig(state, "node-exit-1")
	require.NoError(t, err)

	var cfg xray.Config
	require.NoError(t, json.Unmarshal(raw, &cfg))

	level0, ok := cfg.Policy.Levels["0"]
	require.True(t, ok, "policy level 0 must be present")
	assert.True(t, level0.StatsUserUplink)
	assert.True(t, level0.StatsUserDownlink)
	assert.True(t, level0.StatsUserOnline)
}
