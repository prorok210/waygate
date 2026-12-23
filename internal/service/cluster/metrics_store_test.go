package cluster

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func TestMetricsStoreAggregationsAlertsAndMutes(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()

	node := &store.Node{Name: "ms-1", AgentAddr: "198.51.100.20:9223", PublicIPv4: "198.51.100.20", Enabled: true}
	require.NoError(t, st.CreateNode(ctx, node))

	ms := NewMetricsStore(st)
	now := time.Now().UTC().Truncate(time.Minute)
	require.NoError(t, ms.InsertSamples(ctx, nil))
	require.NoError(t, ms.InsertSample(ctx, metrics.Sample{
		NodeID:        node.ID,
		Timestamp:     now.Unix(),
		CPUPct:        40,
		MemUsedBytes:  512,
		MemTotalBytes: 1024,
		NetRxBps:      100,
		NetTxBps:      200,
		XrayUp:        true,
		ActiveUsers:   4,
	}))

	agg, err := ms.QueryAggregatedSamples(ctx, node.ID, now.Unix()-60, now.Unix()+60, 60)
	require.NoError(t, err)
	require.Len(t, agg, 1)
	assert.InDelta(t, 50.0, agg[0].MemUsedPct, 1e-6)

	rule := &store.AlertRule{Name: "High CPU", Metric: metrics.MetricCPUPct, Operator: ">", Threshold: 80, DurationSec: 60, Severity: "warning", Enabled: true}
	require.NoError(t, st.CreateAlertRule(ctx, rule))
	rules, err := ms.ListAlertRules(ctx)
	require.NoError(t, err)
	foundRule := false
	for _, r := range rules {
		if r.ID == rule.ID && r.Name == "High CPU" {
			foundRule = true
		}
	}
	assert.True(t, foundRule, "expected created alert rule in ListAlertRules result")

	evID, err := ms.CreateAlertEvent(ctx, metrics.AlertEvent{
		RuleID:   rule.ID,
		NodeID:   &node.ID,
		RuleName: rule.Name,
		Severity: "warning",
		State:    metrics.AlertStateFiring,
		Value:    95,
		Message:  "cpu high",
		FiredAt:  now,
	})
	require.NoError(t, err)

	firing, err := ms.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	require.Len(t, firing, 1)
	assert.Equal(t, node.Name, firing[0].NodeName)
	assert.Equal(t, rule.Name, firing[0].RuleName)

	mute := &store.AlertMute{RuleID: &rule.ID, NodeID: &node.ID, Mode: "until_resolved", Reason: "maint"}
	require.NoError(t, st.CreateAlertMute(ctx, mute))
	mutes, err := ms.ListAlertMutes(ctx)
	require.NoError(t, err)
	require.Len(t, mutes, 1)
	require.NoError(t, ms.ClearUntilResolvedMutes(ctx, rule.ID, &node.ID))
	require.NoError(t, ms.ResolveAlertEvent(ctx, evID, now.Add(time.Minute), 10, "ok"))

	assert.Equal(t, int64(math.MaxInt64), clampUint64ToInt64(math.MaxUint64))
	assert.Equal(t, uint64(0), clampInt64ToUint64(-5))
	assert.Nil(t, cloneInt64Ptr(nil))
	assert.Nil(t, cloneTimePtr(nil))
}
