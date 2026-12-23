package xray

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarshalFreedomOutboundSchema(t *testing.T) {
	raw, err := marshalFreedomOutbound("egress-c7")
	require.NoError(t, err)
	assert.JSONEq(t, `{"tag":"egress-c7","protocol":"freedom","settings":{},"streamSettings":{"sockopt":{"domainStrategy":"UseIP"}}}`, string(raw))

	var parsed map[string]any
	require.NoError(t, json.Unmarshal(raw, &parsed))
	settings, ok := parsed["settings"].(map[string]any)
	require.True(t, ok)
	assert.Empty(t, settings, "freedom settings must be empty object without deprecated domainStrategy")
	ss, ok := parsed["streamSettings"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, ss, "network")
	assert.NotContains(t, ss, "security")
	sockopt, ok := ss["sockopt"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "UseIP", sockopt["domainStrategy"])
	assert.Len(t, sockopt, 1)
}
