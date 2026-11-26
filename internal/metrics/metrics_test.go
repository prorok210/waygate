package metrics

import (
	"context"
	"math"
	"testing"
	"time"
)

func float64Ptr(v float64) *float64 {
	return &v
}

func TestCertExpiryDaysAlertMetric(t *testing.T) {
	t.Parallel()

	if !IsValidMetric(MetricCertExpiryDays) {
		t.Fatalf("IsValidMetric(%q) = false, want true", MetricCertExpiryDays)
	}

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
	if err := rule.Validate(); err != nil {
		t.Fatalf("rule.Validate() failed: %v", err)
	}

	now := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)
	store := newMemAlertStore(rule)
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}

	ctx := context.Background()

	// 1. Nil CertExpiryDays (unknown) MUST be skipped without firing.
	trans, err := engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: nil,
	}})
	if err != nil || len(trans) != 0 {
		t.Fatalf("nil CertExpiryDays should be ignored, got (%+v, %v)", trans, err)
	}

	// 2. Non-finite CertExpiryDays (NaN/Inf) MUST also be skipped safely.
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(math.NaN()),
	}})
	if err != nil || len(trans) != 0 {
		t.Fatalf("NaN CertExpiryDays should be ignored, got (%+v, %v)", trans, err)
	}

	// 3. CertExpiryDays = 14.0 (< 30) MUST fire and notify once.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(14.0),
	}})
	if err != nil {
		t.Fatalf("Evaluate(14.0): %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateFiring || trans[0].Value != 14.0 {
		t.Fatalf("expected 1 firing event with value=14.0, got %+v", trans)
	}

	// 4. Subsequent nil CertExpiryDays (temporary unknown) skips without falsely resolving.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: nil,
	}})
	if err != nil || len(trans) != 0 {
		t.Fatalf("nil CertExpiryDays while firing should skip without resolving, got (%+v, %v)", trans, err)
	}

	// 5. Renewed certificate (CertExpiryDays = 365.0) MUST resolve the alert.
	now = now.Add(time.Minute)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{{
		NodeID:         1,
		NodeName:       "exit-1",
		Reachable:      true,
		CertExpiryDays: float64Ptr(365.0),
	}})
	if err != nil {
		t.Fatalf("Evaluate(365.0): %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateResolved || trans[0].Value != 365.0 {
		t.Fatalf("expected 1 resolved event with value=365.0, got %+v", trans)
	}

	events := notifier.Events()
	if len(events) != 2 || events[0].State != AlertStateFiring || events[1].State != AlertStateResolved {
		t.Fatalf("expected [firing, resolved] notifications, got %+v", events)
	}
}
