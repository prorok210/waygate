package metrics

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func float64Ptr(v float64) *float64 {
	return &v
}

func TestCertExpiryDaysAlertMetric(t *testing.T) {
	t.Parallel()

	require.True(t, IsValidMetric(MetricCertExpiryDays))

	rule := AlertRule{
		ID:          41,
		Name:        "mTLS Certificate Expiring Soon",
		Metric:      MetricCertExpiryDays,
		Operator:    OpLT,
		Threshold:   30.0,
		DurationSec: 0,
		Severity:    SeverityWarning,
		Enabled:     true,
	}
	require.NoError(t, rule.Validate())

	now := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)
	store := newMemAlertStore(rule)
	notifier := NewMockNotifier(t)
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 41 && ev.State == AlertStateFiring && ev.Value == 14.0
	})).Return(nil).Once()
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 41 && ev.State == AlertStateResolved && ev.Value == 365.0
	})).Return(nil).Once()

	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()

	// 1. Nil CertExpiryDays (unknown) MUST be skipped without firing.
	trans, err := engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: nil,
	}})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// 2. Non-finite CertExpiryDays (NaN/Inf) MUST also be skipped safely.
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(math.NaN()),
	}})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// 3. CertExpiryDays = 14.0 (< 30) MUST fire and notify once.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(14.0),
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateFiring, trans[0].State)
	assert.InDelta(t, 14.0, trans[0].Value, 1e-9)

	// 4. Subsequent nil CertExpiryDays (temporary unknown) skips without falsely resolving.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: nil,
	}})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// 5. Renewed certificate (CertExpiryDays = 365.0) MUST resolve the alert.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(365.0),
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateResolved, trans[0].State)
	assert.InDelta(t, 365.0, trans[0].Value, 1e-9)
}

func TestMirrorAlertMetrics_FiringRecoveryAndUnconfiguredCleanup(t *testing.T) {
	t.Parallel()

	require.True(t, IsValidMetric(MetricMirrorDown))
	require.True(t, IsValidMetric(MetricMirrorCertExpiryDays))

	downRule := AlertRule{
		ID:          51,
		Name:        "Mirror down",
		Metric:      MetricMirrorDown,
		Operator:    OpEQ,
		Threshold:   1,
		DurationSec: 60,
		Severity:    SeverityCritical,
		Enabled:     true,
	}
	certRule := AlertRule{
		ID:          52,
		Name:        "Mirror TLS cert < 14d",
		Metric:      MetricMirrorCertExpiryDays,
		Operator:    OpLT,
		Threshold:   14,
		DurationSec: 0,
		Severity:    SeverityWarning,
		Enabled:     true,
	}
	require.NoError(t, downRule.Validate())
	require.NoError(t, certRule.Validate())

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	store := newMemAlertStore(downRule, certRule)
	notifier := NewMockNotifier(t)
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 52 && ev.State == AlertStateFiring
	})).Return(nil).Once()
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 51 && ev.State == AlertStateFiring
	})).Return(nil).Once()
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 51 && ev.State == AlertStateResolved
	})).Return(nil).Once()
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 52 && ev.State == AlertStateResolved
	})).Return(nil).Once()

	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	boolTrue, boolFalse := true, false

	// 1. Node without mirrors (MirrorsUnconfigured) never fires.
	trans, err := engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID: 1, NodeName: "direct-1", Reachable: true, MirrorsUnconfigured: true,
	}})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// 2. Mirror down starts pending (duration 60s), expiring cert (10d) fires immediately.
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:               2,
		NodeName:             "rev-1",
		Reachable:            true,
		MirrorDown:           &boolTrue,
		MirrorCertExpiryDays: float64Ptr(10.0),
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, int64(52), trans[0].RuleID)
	assert.Equal(t, AlertStateFiring, trans[0].State)

	// 3. Advance 61s -> mirror_down crosses duration threshold and fires.
	now = now.Add(61 * time.Second)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:               2,
		NodeName:             "rev-1",
		Reachable:            true,
		MirrorDown:           &boolTrue,
		MirrorCertExpiryDays: float64Ptr(10.0),
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, int64(51), trans[0].RuleID)
	assert.Equal(t, AlertStateFiring, trans[0].State)

	// 4. Removing/disabling mirrors (MirrorsUnconfigured) resolves stale alerts;
	// OR explicit MirrorDown=false resolves mirror_down cleanly.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:     2,
		NodeName:   "rev-1",
		Reachable:  true,
		MirrorDown: &boolFalse,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, int64(51), trans[0].RuleID)
	assert.Equal(t, AlertStateResolved, trans[0].State)

	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:              2,
		NodeName:            "rev-1",
		Reachable:           true,
		MirrorsUnconfigured: true,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, int64(52), trans[0].RuleID)
	assert.Equal(t, AlertStateResolved, trans[0].State)
}
