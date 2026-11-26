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
