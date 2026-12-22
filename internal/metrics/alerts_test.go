package metrics

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type memAlertStore struct {
	mu     sync.Mutex
	rules  []AlertRule
	events map[int64]AlertEvent
	mutes  []AlertMute
	nextID int64
}

func newMemAlertStore(rules ...AlertRule) *memAlertStore {
	return &memAlertStore{
		rules:  append([]AlertRule(nil), rules...),
		events: make(map[int64]AlertEvent),
		nextID: 1,
	}
}

func (s *memAlertStore) SetMutes(mutes ...AlertMute) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mutes = append([]AlertMute(nil), mutes...)
}

func (s *memAlertStore) Mutes() []AlertMute {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertMute, len(s.mutes))
	copy(out, s.mutes)
	return out
}

func (s *memAlertStore) ListAlertMutes(context.Context) ([]AlertMute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertMute, len(s.mutes))
	copy(out, s.mutes)
	return out, nil
}

func (s *memAlertStore) ClearUntilResolvedMutes(_ context.Context, ruleID int64, nodeID *int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ruleStillFiring := false
	nodeStillFiring := false
	for _, ev := range s.events {
		if ev.State != AlertStateFiring {
			continue
		}
		if ev.RuleID == ruleID {
			ruleStillFiring = true
		}
		if nodeID != nil && ev.NodeID != nil && *ev.NodeID == *nodeID {
			nodeStillFiring = true
		}
	}

	kept := make([]AlertMute, 0, len(s.mutes))
	for _, m := range s.mutes {
		if m.Mode != MuteModeUntilResolved {
			kept = append(kept, m)
			continue
		}
		// Exact (ruleID, nodeID) clears immediately.
		if nodeID != nil && m.RuleID != nil && *m.RuleID == ruleID && m.NodeID != nil && *m.NodeID == *nodeID {
			continue
		}
		// Rule-wide (ruleID, nil) clears when no firing events remain for ruleID.
		if m.RuleID != nil && *m.RuleID == ruleID && m.NodeID == nil && !ruleStillFiring {
			continue
		}
		// Node-wide (nil, nodeID) clears when no firing events remain for nodeID.
		if nodeID != nil && m.RuleID == nil && m.NodeID != nil && *m.NodeID == *nodeID && !nodeStillFiring {
			continue
		}
		kept = append(kept, m)
	}
	s.mutes = kept
	return nil
}

func (s *memAlertStore) SetRules(rules ...AlertRule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = append([]AlertRule(nil), rules...)
}

func (s *memAlertStore) ListAlertRules(context.Context) ([]AlertRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertRule, len(s.rules))
	copy(out, s.rules)
	return out, nil
}

func (s *memAlertStore) ListActiveAlertEvents(context.Context) ([]AlertEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []AlertEvent
	for _, ev := range s.events {
		if ev.State == AlertStateFiring {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *memAlertStore) CreateAlertEvent(_ context.Context, ev AlertEvent) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	ev.ID = id
	s.events[id] = ev
	return id, nil
}

func (s *memAlertStore) ResolveAlertEvent(_ context.Context, eventID int64, resolvedAt time.Time, value float64, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := s.events[eventID]
	ev.State = AlertStateResolved
	ev.Value = value
	ev.Message = message
	t := resolvedAt
	ev.ResolvedAt = &t
	s.events[eventID] = ev
	return nil
}

func (s *memAlertStore) AllEvents() []AlertEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertEvent, 0, len(s.events))
	for _, ev := range s.events {
		out = append(out, ev)
	}
	return out
}

type recordingNotifier struct {
	mu     sync.Mutex
	events []AlertEvent
}

func (n *recordingNotifier) SendAlert(_ context.Context, ev AlertEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return nil
}

func (n *recordingNotifier) Events() []AlertEvent {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]AlertEvent, len(n.events))
	copy(out, n.events)
	return out
}

func TestAlertEngineDurationGraceDedupAndRecovery(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	store := newMemAlertStore(AlertRule{
		ID:          10,
		Name:        "High CPU",
		Metric:      MetricCPUPct,
		Operator:    OpGT,
		Threshold:   85.0,
		DurationSec: 60,
		Severity:    SeverityCritical,
		Enabled:     true,
	})
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	highSnap := []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 92.5}}
	normalSnap := []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 40.0}}

	// t=0: starts grace timer, must NOT fire yet.
	trans, err := engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)

	// t=30s: still below 60s grace.
	now = now.Add(30 * time.Second)
	trans, err = engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)

	// t=40s: brief recovery resets grace window!
	now = now.Add(10 * time.Second)
	trans, err = engine.Evaluate(ctx, normalSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)

	// t=50s: breach restarts from t=50s.
	now = now.Add(10 * time.Second)
	trans, err = engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)

	// t=109s (59s continuous): still must NOT fire.
	now = now.Add(59 * time.Second)
	trans, err = engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)

	// t=110s (exact 60s continuous): MUST fire once and notify once.
	now = now.Add(1 * time.Second)
	firedAt := now
	trans, err = engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateFiring, trans[0].State)
	assert.Equal(t, int64(10), trans[0].RuleID)
	require.NoError(t, engine.Flush(ctx))
	require.Len(t, notifier.Events(), 1)
	assert.Equal(t, AlertStateFiring, notifier.Events()[0].State)

	// t=140s & t=170s: still breaching -> deduplicated, zero additional events or notifications.
	now = now.Add(30 * time.Second)
	trans, err = engine.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)
	require.NoError(t, engine.Flush(ctx))
	assert.Len(t, notifier.Events(), 1)

	// Simulate process restart: a fresh AlertEngine sharing the same AlertStore must ALSO deduplicate.
	restarted, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = restarted.Close(context.Background()) })
	now = now.Add(30 * time.Second)
	trans, err = restarted.Evaluate(ctx, highSnap)
	require.NoError(t, err)
	assert.Empty(t, trans)
	require.NoError(t, restarted.Flush(ctx))
	assert.Len(t, notifier.Events(), 1)

	// t=200s: condition clears -> MUST transition to resolved and send resolved notification.
	now = now.Add(30 * time.Second)
	resolvedAt := now
	trans, err = restarted.Evaluate(ctx, normalSnap)
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateResolved, trans[0].State)
	assert.True(t, trans[0].FiredAt.Equal(firedAt))
	require.NotNil(t, trans[0].ResolvedAt)
	assert.True(t, trans[0].ResolvedAt.Equal(resolvedAt))
	require.NoError(t, restarted.Flush(ctx))
	notified := notifier.Events()
	require.Len(t, notified, 2)
	assert.Equal(t, AlertStateResolved, notified[1].State)
}

func TestAlertEngineMuteSuppression(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 13, 0, 0, 0, time.UTC)
	mutedUntil := now.Add(10 * time.Minute)
	store := newMemAlertStore(AlertRule{
		ID:          1,
		Name:        "Muted Disk",
		Metric:      MetricDiskUsedPct,
		Operator:    OpGTE,
		Threshold:   90,
		DurationSec: 0,
		Severity:    SeverityWarning,
		Enabled:     true,
		MutedUntil:  &mutedUntil,
	})
	notifier := NewMockNotifier(t)
	notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
		return ev.RuleID == 1 && ev.State == AlertStateFiring
	})).Return(nil).Once()

	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	high := []NodeSnapshot{{NodeID: 2, NodeName: "relay-1", Reachable: true, DiskUsedPct: 95}}
	okSnap := []NodeSnapshot{{NodeID: 2, NodeName: "relay-1", Reachable: true, DiskUsedPct: 50}}

	// While now < MutedUntil: event persisted, notification suppressed.
	trans, err := engine.Evaluate(ctx, high)
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateFiring, trans[0].State)
	notifier.AssertNotCalled(t, "SendAlert", mock.Anything, mock.Anything)

	// Recovery still muted -> resolved in store, notification suppressed.
	now = now.Add(5 * time.Minute)
	trans, err = engine.Evaluate(ctx, okSnap)
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateResolved, trans[0].State)
	notifier.AssertNotCalled(t, "SendAlert", mock.Anything, mock.Anything)

	// Once now == MutedUntil (not < MutedUntil), notifications resume.
	now = mutedUntil
	trans, err = engine.Evaluate(ctx, high)
	require.NoError(t, err)
	require.Len(t, trans, 1)
}

func TestAlertEngineAllMetricsAndOperators(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 14, 0, 0, 0, time.UTC)

	metricCases := []struct {
		name      string
		metric    string
		op        string
		threshold float64
		breach    NodeSnapshot
		healthy   NodeSnapshot
	}{
		{
			name: "cpu_pct_gt", metric: MetricCPUPct, op: OpGT, threshold: 80,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 80.1},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 80.0},
		},
		{
			name: "mem_used_pct_gte", metric: MetricMemUsedPct, op: OpGTE, threshold: 75,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, MemUsedBytes: 750, MemTotalBytes: 1000},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, MemUsedBytes: 749, MemTotalBytes: 1000},
		},
		{
			name: "net_rx_bps_gt", metric: MetricNetRxBps, op: OpGT, threshold: 1000000,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, NetRxBps: 1500000},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, NetRxBps: 500000},
		},
		{
			name: "net_tx_bps_lt", metric: MetricNetTxBps, op: OpLT, threshold: 100,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, NetTxBps: 99},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, NetTxBps: 100},
		},
		{
			name: "disk_used_pct_lte", metric: MetricDiskUsedPct, op: OpLTE, threshold: 10,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, DiskUsedPct: 10.0},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, DiskUsedPct: 10.1},
		},
		{
			name: "load1_eq", metric: MetricLoad1, op: OpEQ, threshold: 4.0,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, Load1: 4.0},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, Load1: 3.9},
		},
		{
			name: "node_down", metric: MetricNodeDown, op: OpEQ, threshold: 1,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: false},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true},
		},
		{
			name: "xray_down", metric: MetricXrayDown, op: OpGTE, threshold: 1,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: false},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: true},
		},
		{
			name: "transit_down", metric: MetricTransitDown, op: OpEQ, threshold: 1,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, TransitOK: false},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, TransitOK: true},
		},
		{
			name: "transit_degraded", metric: MetricTransitDegraded, op: OpEQ, threshold: 1,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, TransitOK: true, TransitDegraded: true},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, TransitOK: true, TransitDegraded: false},
		},
		{
			name: "ip_unhealthy", metric: MetricIPUnhealthy, op: OpEQ, threshold: 1,
			breach:  NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, IPHealthy: false},
			healthy: NodeSnapshot{NodeID: 1, NodeName: "relay-1", Reachable: true, IPHealthy: true},
		},
	}

	for i, tc := range metricCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := newMemAlertStore(AlertRule{
				ID:          int64(i + 1),
				Name:        tc.name,
				Metric:      tc.metric,
				Operator:    tc.op,
				Threshold:   tc.threshold,
				DurationSec: 0,
				Severity:    SeverityCritical,
				Enabled:     true,
			})
			notifier := NewMockNotifier(t)
			notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
				return ev.State == AlertStateFiring
			})).Return(nil).Once()
			notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
				return ev.State == AlertStateResolved
			})).Return(nil).Once()

			engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
			require.NoError(t, err)
			t.Cleanup(func() { _ = engine.Close(context.Background()) })

			// Healthy snapshot must not fire.
			trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{tc.healthy})
			require.NoError(t, err)
			assert.Empty(t, trans)
			// Breaching snapshot must fire.
			trans, err = engine.Evaluate(context.Background(), []NodeSnapshot{tc.breach})
			require.NoError(t, err)
			require.Len(t, trans, 1)
			assert.Equal(t, AlertStateFiring, trans[0].State)
			// Returning to healthy must resolve.
			trans, err = engine.Evaluate(context.Background(), []NodeSnapshot{tc.healthy})
			require.NoError(t, err)
			require.Len(t, trans, 1)
			assert.Equal(t, AlertStateResolved, trans[0].State)
		})
	}
}

func TestAlertEngineValidationAndDisabledRules(t *testing.T) {
	t.Parallel()

	_, err := NewAlertEngine(nil, nil)
	require.Error(t, err)

	now := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	store := newMemAlertStore(
		AlertRule{ID: 1, Name: "Disabled", Metric: MetricCPUPct, Operator: OpGT, Threshold: 10, Severity: SeverityInfo, Enabled: false},
		AlertRule{ID: 2, Name: "InvalidOp", Metric: MetricCPUPct, Operator: "!=", Threshold: 10, Severity: SeverityWarning, Enabled: true},
		AlertRule{ID: 3, Name: "ValidCPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 50, Severity: SeverityWarning, Enabled: true},
	)
	engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
	require.NoError(t, err)

	trans, evalErr := engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 90}})
	require.Error(t, evalErr)
	require.Len(t, trans, 1)
	assert.Equal(t, int64(3), trans[0].RuleID)
}

func TestAlertEngineStoreAndNotifierErrorsWithMocks(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC)
	rule := AlertRule{
		ID:          5,
		Name:        "High CPU",
		Metric:      MetricCPUPct,
		Operator:    OpGT,
		Threshold:   80,
		DurationSec: 0,
		Severity:    SeverityCritical,
		Enabled:     true,
	}

	t.Run("list_rules_fatal_error", func(t *testing.T) {
		t.Parallel()
		store := NewMockAlertStore(t)
		listErr := errors.New("db locked")
		store.EXPECT().ListAlertRules(mock.Anything).Return(nil, listErr).Once()

		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 1, CPUPct: 95}})
		require.ErrorIs(t, err, listErr)
		assert.Nil(t, trans)
	})

	t.Run("notifier_error_preserves_transition", func(t *testing.T) {
		t.Parallel()
		store := NewMockAlertStore(t)
		notifier := NewMockNotifier(t)
		notifyErr := errors.New("telegram timeout")

		store.EXPECT().ListAlertRules(mock.Anything).Return([]AlertRule{rule}, nil).Once()
		store.EXPECT().ListActiveAlertEvents(mock.Anything).Return(nil, nil).Once()
		store.EXPECT().CreateAlertEvent(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
			return ev.RuleID == 5 && ev.State == AlertStateFiring && ev.NodeID != nil && *ev.NodeID == 1
		})).Return(int64(42), nil).Once()
		notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
			return ev.ID == 42 && ev.State == AlertStateFiring
		})).Return(notifyErr).Once()

		var gotNotifyErr error
		var notifyErrMu sync.Mutex
		engine, err := NewAlertEngine(
			store,
			notifier,
			WithClock(func() time.Time { return now }),
			WithOnNotifyError(func(nerr error) {
				notifyErrMu.Lock()
				gotNotifyErr = nerr
				notifyErrMu.Unlock()
			}),
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = engine.Close(context.Background()) })

		trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 95}})
		require.NoError(t, err, "Evaluate must not block or fail on async notifier delivery errors")
		require.Len(t, trans, 1)
		assert.Equal(t, int64(42), trans[0].ID)

		require.NoError(t, engine.Flush(context.Background()))
		notifyErrMu.Lock()
		reported := gotNotifyErr
		notifyErrMu.Unlock()
		require.ErrorIs(t, reported, notifyErr)
	})
}

func TestAlertEngineConcurrentRaceSafety(t *testing.T) {
	t.Parallel()

	store := newMemAlertStore(AlertRule{
		ID: 1, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80,
		DurationSec: 0, Severity: SeverityWarning, Enabled: true,
	})
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier)
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap := []NodeSnapshot{{NodeID: 1, NodeName: "relay", Reachable: true, CPUPct: 90}}
			_, _ = engine.Evaluate(context.Background(), snap)
		}()
	}
	wg.Wait()

	// Serialization inside Evaluate must prevent duplicate firing events for the same (rule, node).
	assert.Len(t, store.AllEvents(), 1)
	require.NoError(t, engine.Flush(context.Background()))
	assert.Len(t, notifier.Events(), 1)
}

func TestAlertEngineDisabledRuleResolvesOpenFiringEvents(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	rule := AlertRule{
		ID:          7,
		Name:        "High CPU",
		Metric:      MetricCPUPct,
		Operator:    OpGT,
		Threshold:   80,
		DurationSec: 0,
		Severity:    SeverityCritical,
		Enabled:     true,
	}
	store := newMemAlertStore(rule)
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	snaps := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 95},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 91},
	}
	trans, err := engine.Evaluate(ctx, snaps)
	require.NoError(t, err)
	require.Len(t, trans, 2)

	active, err := store.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	require.Len(t, active, 2)

	// Disable the rule and evaluate (even with empty snapshots) -> both firing events MUST auto-resolve!
	rule.Enabled = false
	store.SetRules(rule)
	now = now.Add(time.Minute)
	resolvedAt := now

	trans, err = engine.Evaluate(ctx, nil)
	require.NoError(t, err)
	require.Len(t, trans, 2)
	for _, ev := range trans {
		assert.Equal(t, AlertStateResolved, ev.State)
		require.NotNil(t, ev.ResolvedAt)
		assert.True(t, ev.ResolvedAt.Equal(resolvedAt))
	}
	activeAfter, err := store.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	assert.Empty(t, activeAfter)
	// Notifications: 2 firing + 2 resolved.
	require.NoError(t, engine.Flush(ctx))
	assert.Len(t, notifier.Events(), 4)
}

type blockingNotifier struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (n *blockingNotifier) SendAlert(_ context.Context, _ AlertEvent) error {
	n.once.Do(func() { close(n.entered) })
	<-n.release
	return nil
}

func TestAlertEngineReleasesMutexBeforeSendingNotifications(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 17, 0, 0, 0, time.UTC)
	store := newMemAlertStore(AlertRule{
		ID:          1,
		Name:        "Node Down",
		Metric:      MetricNodeDown,
		Operator:    OpEQ,
		Threshold:   1,
		DurationSec: 0,
		Severity:    SeverityCritical,
		Enabled:     true,
	})
	notifier := &blockingNotifier{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	// First Evaluate must return immediately without waiting for slow/blocked SendAlert.
	firstDone := make(chan error, 1)
	go func() {
		_, err := engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: false}})
		firstDone <- err
	}()

	select {
	case err := <-firstDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		close(notifier.release)
		require.FailNow(t, "AlertEngine.Evaluate blocked on notifier.SendAlert instead of dispatching asynchronously")
	}

	select {
	case <-notifier.entered:
	case <-time.After(2 * time.Second):
		close(notifier.release)
		require.FailNow(t, "timed out waiting for async SendAlert worker to start")
	}

	// While SendAlert is blocked on the worker, a second concurrent Evaluate MUST acquire e.mu and complete immediately!
	secondDone := make(chan error, 1)
	go func() {
		_, err := engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: false}})
		secondDone <- err
	}()

	select {
	case err := <-secondDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		close(notifier.release)
		require.FailNow(t, "deadlock: AlertEngine.Evaluate held mutex across notifier.SendAlert")
	}

	close(notifier.release)
	require.NoError(t, engine.Close(ctx))
}

func TestAlertEngineAutoResolvesAbsentNodesAndPrunesBreachSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	ruleImmediate := AlertRule{
		ID:          1,
		Name:        "Node Down",
		Metric:      MetricNodeDown,
		Operator:    OpEQ,
		Threshold:   1,
		DurationSec: 0,
		Severity:    SeverityCritical,
		Enabled:     true,
	}
	ruleGrace := AlertRule{
		ID:          2,
		Name:        "Sustained CPU",
		Metric:      MetricCPUPct,
		Operator:    OpGT,
		Threshold:   80,
		DurationSec: 60,
		Severity:    SeverityWarning,
		Enabled:     true,
	}
	store := newMemAlertStore(ruleImmediate, ruleGrace)
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	ctx := context.Background()
	// Both nodes are enabled: both trigger ruleImmediate (fires immediately) and start grace window on ruleGrace.
	snapsBoth := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 95},
		{NodeID: 2, NodeName: "relay-1", Reachable: false, CPUPct: 92},
	}
	trans, err := engine.Evaluate(ctx, snapsBoth)
	require.NoError(t, err)
	require.Len(t, trans, 2)

	engine.mu.Lock()
	initialBreachCount := len(engine.breachSince)
	engine.mu.Unlock()
	require.Equal(t, 2, initialBreachCount)

	// Disable/remove node 2: next Evaluate only receives node 1.
	now = now.Add(30 * time.Second)
	resolvedAt := now
	snapsOnlyNode1 := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 95},
	}
	trans, err = engine.Evaluate(ctx, snapsOnlyNode1)
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateResolved, trans[0].State)
	require.NotNil(t, trans[0].NodeID)
	assert.Equal(t, int64(2), *trans[0].NodeID)
	require.NotNil(t, trans[0].ResolvedAt)
	assert.True(t, trans[0].ResolvedAt.Equal(resolvedAt))

	active, err := store.ListActiveAlertEvents(ctx)
	require.NoError(t, err)
	require.Len(t, active, 1)
	require.NotNil(t, active[0].NodeID)
	assert.Equal(t, int64(1), *active[0].NodeID)

	engine.mu.Lock()
	_, hasStaleNode2 := engine.breachSince[alertKey{ruleID: 2, nodeID: 2}]
	_, hasNode1 := engine.breachSince[alertKey{ruleID: 2, nodeID: 1}]
	engine.mu.Unlock()
	assert.False(t, hasStaleNode2, "breachSince for absent node 2 must be pruned")
	assert.True(t, hasNode1, "breachSince for present node 1 must be preserved")

	// Re-enable node 2 90s later: because its stale breachSince was pruned, ruleGrace (60s) must NOT fire immediately!
	now = now.Add(90 * time.Second)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 50},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 95},
	})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// Delete ruleGrace and ruleImmediate from store: breachSince for deleted ruleGrace must be pruned
	// and node 1's firing event on deleted ruleImmediate must auto-resolve.
	store.SetRules()
	now = now.Add(10 * time.Second)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 50},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 95},
	})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, AlertStateResolved, trans[0].State)
	assert.Equal(t, int64(1), trans[0].RuleID)

	engine.mu.Lock()
	remainingBreaches := len(engine.breachSince)
	engine.mu.Unlock()
	assert.Equal(t, 0, remainingBreaches)
}

func TestCollectorAutoResolvesAlertWhenNodeDisabled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 13, 0, 0, 0, time.UTC)
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "node-1", Enabled: true},
			{ID: 2, Name: "node-2", Enabled: true},
		},
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			if node.ID == 2 {
				return NodeSnapshot{}, context.DeadlineExceeded
			}
			return NodeSnapshot{NodeID: node.ID, NodeName: node.Name, Timestamp: now.Unix(), Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true}, nil
		},
	}

	samples := &memSampleStore{}
	alertStore := newMemAlertStore(AlertRule{
		ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1,
		DurationSec: 0, Severity: SeverityCritical, Enabled: true,
	})
	notifier := &recordingNotifier{}
	alerts, err := NewAlertEngine(alertStore, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = alerts.Close(context.Background()) })
	col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, nil, alerts)
	require.NoError(t, err)

	// Cycle 1: node 2 fails fetch -> firing alert opens.
	_, _ = col.CollectOnce(context.Background())
	active, err := alertStore.ListActiveAlertEvents(context.Background())
	require.NoError(t, err)
	require.Len(t, active, 1)
	require.NotNil(t, active[0].NodeID)
	assert.Equal(t, int64(2), *active[0].NodeID)

	// Cycle 2: admin disables node 2 -> CollectOnce excludes node 2 from enabled snapshots -> alert auto-resolves!
	fetcher.nodes[1].Enabled = false
	now = now.Add(time.Minute)
	_, err = col.CollectOnce(context.Background())
	require.NoError(t, err)
	active, err = alertStore.ListActiveAlertEvents(context.Background())
	require.NoError(t, err)
	assert.Empty(t, active)

	require.NoError(t, alerts.Flush(context.Background()))
	events := notifier.Events()
	require.Len(t, events, 2)
	assert.Equal(t, AlertStateFiring, events[0].State)
	assert.Equal(t, AlertStateResolved, events[1].State)
}

func TestAlertEngineFlexibleMutesAndUntilResolved(t *testing.T) {
	t.Parallel()

	int64Ptr := func(v int64) *int64 { return &v }

	t.Run("rule_node_and_pair_duration_mutes", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)
		r1 := AlertRule{ID: 1, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true}
		r2 := AlertRule{ID: 2, Name: "RAM", Metric: MetricMemUsedPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true}
		store := newMemAlertStore(r1, r2)
		until := now.Add(10 * time.Minute)
		store.SetMutes(
			// Node-wide mute on node 1 (suppresses both r1 and r2 on node 1)
			AlertMute{ID: 10, NodeID: int64Ptr(1), Mode: MuteModeDuration, MutedUntil: &until},
			// Specific (r2, node 2) mute (suppresses r2 on node 2, but NOT r1 on node 2)
			AlertMute{ID: 11, RuleID: int64Ptr(2), NodeID: int64Ptr(2), Mode: MuteModeDuration, MutedUntil: &until},
		)

		notifier := &recordingNotifier{}
		engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		snaps := []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: true, CPUPct: 95, MemUsedBytes: 90, MemTotalBytes: 100},
			{NodeID: 2, NodeName: "n2", Reachable: true, CPUPct: 95, MemUsedBytes: 90, MemTotalBytes: 100},
		}
		trans, err := engine.Evaluate(context.Background(), snaps)
		require.NoError(t, err)
		require.Len(t, trans, 4)

		// Only (r1, node 2) should notify!
		require.NoError(t, engine.Flush(context.Background()))
		notified := notifier.Events()
		require.Len(t, notified, 1)
		assert.Equal(t, int64(1), notified[0].RuleID)
		require.NotNil(t, notified[0].NodeID)
		assert.Equal(t, int64(2), *notified[0].NodeID)

		// Recover all after mute expiry -> all 4 resolve and notify.
		now = until
		okSnaps := []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: true, CPUPct: 10, MemUsedBytes: 10, MemTotalBytes: 100},
			{NodeID: 2, NodeName: "n2", Reachable: true, CPUPct: 10, MemUsedBytes: 10, MemTotalBytes: 100},
		}
		trans, err = engine.Evaluate(context.Background(), okSnaps)
		require.NoError(t, err)
		require.Len(t, trans, 4)
		require.NoError(t, engine.Flush(context.Background()))
		assert.Len(t, notifier.Events(), 5)
	})

	t.Run("until_resolved_multi_node_rule_wide", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 26, 16, 0, 0, 0, time.UTC)
		r1 := AlertRule{ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		store := newMemAlertStore(r1)
		store.SetMutes(AlertMute{ID: 1, RuleID: int64Ptr(1), Mode: MuteModeUntilResolved})
		notifier := &recordingNotifier{}
		engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		ctx := context.Background()
		// Both nodes down -> firing suppressed, mute active.
		_, err = engine.Evaluate(ctx, []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: false},
			{NodeID: 2, NodeName: "n2", Reachable: false},
		})
		require.NoError(t, err)
		assert.Empty(t, notifier.Events())

		// Node 1 recovers while node 2 is still firing -> mute MUST remain!
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: true},
			{NodeID: 2, NodeName: "n2", Reachable: false},
		})
		require.NoError(t, err)
		assert.Empty(t, notifier.Events())
		require.Len(t, store.Mutes(), 1)

		// Node 2 recovers -> resolving notification is suppressed, then mute auto-clears!
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: true},
			{NodeID: 2, NodeName: "n2", Reachable: true},
		})
		require.NoError(t, err)
		assert.Empty(t, notifier.Events())
		assert.Empty(t, store.Mutes())

		// New breach notifies normally.
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: false},
			{NodeID: 2, NodeName: "n2", Reachable: true},
		})
		require.NoError(t, err)
		require.NoError(t, engine.Flush(ctx))
		require.Len(t, notifier.Events(), 1)
	})

	t.Run("until_resolved_multi_rule_node_wide", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 26, 17, 0, 0, 0, time.UTC)
		r1 := AlertRule{ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		r2 := AlertRule{ID: 2, Name: "Xray Down", Metric: MetricXrayDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		store := newMemAlertStore(r1, r2)
		store.SetMutes(AlertMute{ID: 1, NodeID: int64Ptr(1), Mode: MuteModeUntilResolved})
		notifier := &recordingNotifier{}
		engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		ctx := context.Background()
		_, err = engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "n1", Reachable: false, XrayUp: false}})
		require.NoError(t, err)
		assert.Empty(t, notifier.Events())

		// Only Xray recovers -> Node Down still firing -> node-wide mute preserved.
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "n1", Reachable: false, XrayUp: true}})
		require.NoError(t, err)
		require.Len(t, store.Mutes(), 1)

		// Node recovers -> zero firing events remain on node 1 -> mute cleared.
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "n1", Reachable: true, XrayUp: true}})
		require.NoError(t, err)
		assert.Empty(t, store.Mutes())
		assert.Empty(t, notifier.Events())
	})

	t.Run("until_resolved_clears_on_rule_disable_and_absent_node", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
		r1 := AlertRule{ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		r2 := AlertRule{ID: 2, Name: "Xray Down", Metric: MetricXrayDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		store := newMemAlertStore(r1, r2)
		store.SetMutes(
			AlertMute{ID: 1, RuleID: int64Ptr(1), Mode: MuteModeUntilResolved},
			AlertMute{ID: 2, NodeID: int64Ptr(2), Mode: MuteModeUntilResolved},
		)
		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		ctx := context.Background()
		_, err = engine.Evaluate(ctx, []NodeSnapshot{
			{NodeID: 1, NodeName: "n1", Reachable: false, XrayUp: true},
			{NodeID: 2, NodeName: "n2", Reachable: true, XrayUp: false},
		})
		require.NoError(t, err)
		require.Len(t, store.Mutes(), 2)

		// Disable r1 and drop node 2 from snapshots -> both open events resolve and both until_resolved mutes clear!
		r1.Enabled = false
		store.SetRules(r1, r2)
		now = now.Add(time.Minute)
		_, err = engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "n1", Reachable: true, XrayUp: true}})
		require.NoError(t, err)
		assert.Empty(t, store.Mutes())
	})
}

func TestAlertEngineMuteStoreWithMocksAndDefaultSevenMetrics(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)

	t.Run("list_mutes_fatal_error", func(t *testing.T) {
		t.Parallel()
		store := NewMockAlertStore(t)
		muteStore := NewMockAlertMuteStore(t)
		listErr := errors.New("mutes table locked")

		store.EXPECT().ListAlertRules(mock.Anything).Return([]AlertRule{}, nil).Once()
		store.EXPECT().ListActiveAlertEvents(mock.Anything).Return(nil, nil).Once()
		muteStore.EXPECT().ListAlertMutes(mock.Anything).Return(nil, listErr).Once()

		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }), WithAlertMuteStore(muteStore))
		require.NoError(t, err)

		_, err = engine.Evaluate(context.Background(), nil)
		require.ErrorIs(t, err, listErr)
	})

	t.Run("clear_until_resolved_error_is_nonfatal_to_transition", func(t *testing.T) {
		t.Parallel()
		store := NewMockAlertStore(t)
		muteStore := NewMockAlertMuteStore(t)
		notifier := NewMockNotifier(t)
		clearErr := errors.New("clear failed")
		nodeID := int64(3)
		rule := AlertRule{ID: 7, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true}

		store.EXPECT().ListAlertRules(mock.Anything).Return([]AlertRule{rule}, nil).Once()
		store.EXPECT().ListActiveAlertEvents(mock.Anything).Return([]AlertEvent{{
			ID: 55, RuleID: 7, RuleName: "CPU", NodeID: &nodeID, NodeName: "n3", State: AlertStateFiring, FiredAt: now.Add(-time.Minute),
		}}, nil).Once()
		muteStore.EXPECT().ListAlertMutes(mock.Anything).Return(nil, nil).Once()
		store.EXPECT().ResolveAlertEvent(mock.Anything, int64(55), now, 20.0, mock.Anything).Return(nil).Once()
		muteStore.EXPECT().ClearUntilResolvedMutes(mock.Anything, int64(7), &nodeID).Return(clearErr).Once()
		notifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev AlertEvent) bool {
			return ev.ID == 55 && ev.State == AlertStateResolved
		})).Return(nil).Once()

		engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }), WithAlertMuteStore(muteStore))
		require.NoError(t, err)
		t.Cleanup(func() { _ = engine.Close(context.Background()) })

		trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 3, NodeName: "n3", Reachable: true, CPUPct: 20}})
		require.ErrorIs(t, err, clearErr)
		require.Len(t, trans, 1)
		assert.Equal(t, AlertStateResolved, trans[0].State)
	})

	t.Run("seven_default_metrics_and_disabled_skip", func(t *testing.T) {
		t.Parallel()
		certDays := 10.0
		rules := []AlertRule{
			{ID: 1, Name: "Node unreachable", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true},
			{ID: 2, Name: "Xray down", Metric: MetricXrayDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true},
			{ID: 3, Name: "CPU > 90%", Metric: MetricCPUPct, Operator: OpGT, Threshold: 90, Severity: SeverityWarning, Enabled: true},
			{ID: 4, Name: "RAM > 90%", Metric: MetricMemUsedPct, Operator: OpGT, Threshold: 90, Severity: SeverityWarning, Enabled: true},
			{ID: 5, Name: "Disk > 85%", Metric: MetricDiskUsedPct, Operator: OpGT, Threshold: 85, Severity: SeverityWarning, Enabled: true},
			{ID: 6, Name: "mTLS cert < 14d", Metric: MetricCertExpiryDays, Operator: OpLT, Threshold: 14, Severity: SeverityWarning, Enabled: true},
			{ID: 7, Name: "IP probe failed", Metric: MetricIPUnhealthy, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: false},
		}
		store := newMemAlertStore(rules...)
		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		snap := NodeSnapshot{
			NodeID:         1,
			NodeName:       "edge-1",
			Reachable:      false,
			XrayUp:         false,
			IPHealthy:      false,
			CPUPct:         95,
			MemUsedBytes:   950,
			MemTotalBytes:  1000,
			DiskUsedPct:    90,
			CertExpiryDays: &certDays,
		}
		trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{snap})
		require.NoError(t, err)
		require.Len(t, trans, 6)
		for _, ev := range trans {
			assert.NotEqual(t, int64(7), ev.RuleID, "disabled rule 7 must never fire")
		}
	})

	t.Run("core_unconfigured_skips_xray_down_but_fires_host_and_node_alerts", func(t *testing.T) {
		t.Parallel()
		certDays := 5.0
		rules := []AlertRule{
			{ID: 1, Name: "Node down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true},
			{ID: 2, Name: "Xray down", Metric: MetricXrayDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true},
			{ID: 3, Name: "CPU > 90%", Metric: MetricCPUPct, Operator: OpGT, Threshold: 90, Severity: SeverityWarning, Enabled: true},
			{ID: 4, Name: "RAM > 90%", Metric: MetricMemUsedPct, Operator: OpGT, Threshold: 90, Severity: SeverityWarning, Enabled: true},
			{ID: 5, Name: "Disk > 85%", Metric: MetricDiskUsedPct, Operator: OpGT, Threshold: 85, Severity: SeverityWarning, Enabled: true},
			{ID: 6, Name: "Cert < 14d", Metric: MetricCertExpiryDays, Operator: OpLT, Threshold: 14, Severity: SeverityWarning, Enabled: true},
		}
		store := newMemAlertStore(rules...)
		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		// Online unconfigured node: XrayUp=false must NOT fire xray_down, while CPU/RAM/Disk/Cert alerts DO fire.
		onlineUnconfigured := NodeSnapshot{
			NodeID:           10,
			NodeName:         "agent-only-1",
			Reachable:        true,
			XrayUp:           false,
			CoreUnconfigured: true,
			CPUPct:           95,
			MemUsedBytes:     950,
			MemTotalBytes:    1000,
			DiskUsedPct:      90,
			CertExpiryDays:   &certDays,
		}
		trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{onlineUnconfigured})
		require.NoError(t, err)
		require.Len(t, trans, 4)
		for _, ev := range trans {
			assert.NotEqual(t, int64(1), ev.RuleID, "reachable node must not fire node_down")
			assert.NotEqual(t, int64(2), ev.RuleID, "unconfigured node must never fire xray_down")
		}

		// Offline unconfigured node: node_down MUST fire, while xray_down still MUST NOT fire.
		offlineUnconfigured := onlineUnconfigured
		offlineUnconfigured.Reachable = false
		trans2, err := engine.Evaluate(context.Background(), []NodeSnapshot{offlineUnconfigured})
		require.NoError(t, err)
		require.Len(t, trans2, 1)
		assert.Equal(t, int64(1), trans2[0].RuleID)
		assert.Equal(t, AlertStateFiring, trans2[0].State)
	})

	t.Run("switching_firing_xray_down_node_to_core_unconfigured_resolves_alert", func(t *testing.T) {
		t.Parallel()
		rule := AlertRule{ID: 2, Name: "Xray down", Metric: MetricXrayDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true}
		store := newMemAlertStore(rule)
		engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		// 1. Configured node with XrayUp=false fires xray_down.
		trans1, err := engine.Evaluate(context.Background(), []NodeSnapshot{{
			NodeID: 20, NodeName: "switch-node", Reachable: true, XrayUp: false, CoreUnconfigured: false,
		}})
		require.NoError(t, err)
		require.Len(t, trans1, 1)
		assert.Equal(t, AlertStateFiring, trans1[0].State)

		// 2. Switching node to core_type="none" (CoreUnconfigured=true) resolves the open xray_down alert.
		trans2, err := engine.Evaluate(context.Background(), []NodeSnapshot{{
			NodeID: 20, NodeName: "switch-node", Reachable: true, XrayUp: false, CoreUnconfigured: true,
		}})
		require.NoError(t, err)
		require.Len(t, trans2, 1)
		assert.Equal(t, AlertStateResolved, trans2[0].State)
	})
}

type ctxAwareBlockingNotifier struct {
	entered chan struct{}
	release chan struct{}
	mu      sync.Mutex
	sent    []AlertEvent
}

func (n *ctxAwareBlockingNotifier) SendAlert(ctx context.Context, ev AlertEvent) error {
	select {
	case n.entered <- struct{}{}:
	default:
	}
	select {
	case <-n.release:
		n.mu.Lock()
		n.sent = append(n.sent, ev)
		n.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *ctxAwareBlockingNotifier) SentCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.sent)
}

func TestAlertEngineAsyncWorkerNonBlockingBackpressureAndShutdownDrain(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("non_blocking_evaluate_backpressure_and_drain", func(t *testing.T) {
		t.Parallel()
		rules := []AlertRule{
			{ID: 1, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
			{ID: 2, Name: "RAM", Metric: MetricMemUsedPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
			{ID: 3, Name: "Disk", Metric: MetricDiskUsedPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
			{ID: 4, Name: "Load", Metric: MetricLoad1, Operator: OpGT, Threshold: 5, Severity: SeverityWarning, Enabled: true},
		}
		store := newMemAlertStore(rules...)
		notifier := &ctxAwareBlockingNotifier{
			entered: make(chan struct{}, 1),
			release: make(chan struct{}),
		}
		var dropped atomic.Int32
		engine, err := NewAlertEngine(
			store,
			notifier,
			WithClock(func() time.Time { return now }),
			WithNotifyQueueSize(1),
			WithOnNotifyError(func(nerr error) {
				if nerr != nil {
					dropped.Add(1)
				}
			}),
		)
		require.NoError(t, err)

		// Fire 4 alerts at once with queue capacity 1 while worker blocks on alert #1:
		// Evaluate MUST return immediately without stalling on Telegram I/O.
		start := time.Now()
		trans, evalErr := engine.Evaluate(context.Background(), []NodeSnapshot{{
			NodeID:        1,
			NodeName:      "edge-1",
			Reachable:     true,
			CPUPct:        95,
			MemUsedBytes:  95,
			MemTotalBytes: 100,
			DiskUsedPct:   95,
			Load1:         9.0,
		}})
		require.NoError(t, evalErr)
		require.Len(t, trans, 4)
		assert.Less(t, time.Since(start), 250*time.Millisecond, "Evaluate must never stall on slow notifier I/O")

		select {
		case <-notifier.entered:
		case <-time.After(2 * time.Second):
			close(notifier.release)
			require.FailNow(t, "worker never started delivering first alert")
		}

		// Queue capacity 1 + 1 in-flight means at least 2 of the 4 burst events dropped with callback.
		assert.GreaterOrEqual(t, dropped.Load(), int32(2), "bounded queue must drop excess events and invoke onNotifyError")

		// Release worker and verify Close drains all accepted alerts cleanly.
		close(notifier.release)
		require.NoError(t, engine.Close(context.Background()))
		assert.GreaterOrEqual(t, notifier.SentCount(), 1)
		// Calling Close a second time is idempotent.
		require.NoError(t, engine.Close(context.Background()))
	})

	t.Run("close_cancels_stuck_in_flight_send_on_shutdown_timeout", func(t *testing.T) {
		t.Parallel()
		store := newMemAlertStore(AlertRule{
			ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1, Severity: SeverityCritical, Enabled: true,
		})
		notifier := &ctxAwareBlockingNotifier{
			entered: make(chan struct{}, 1),
			release: make(chan struct{}),
		}
		engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		_, err = engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 1, NodeName: "edge-1", Reachable: false}})
		require.NoError(t, err)

		select {
		case <-notifier.entered:
		case <-time.After(2 * time.Second):
			require.FailNow(t, "worker never started in-flight SendAlert")
		}

		shutCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err = engine.Close(shutCtx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("close_stops_dispatching_remaining_queued_items_after_cancel", func(t *testing.T) {
		t.Parallel()
		rules := []AlertRule{
			{ID: 1, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
			{ID: 2, Name: "RAM", Metric: MetricMemUsedPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
			{ID: 3, Name: "Disk", Metric: MetricDiskUsedPct, Operator: OpGT, Threshold: 80, Severity: SeverityWarning, Enabled: true},
		}
		store := newMemAlertStore(rules...)
		var sendCalls atomic.Int32
		entered := make(chan struct{}, 1)
		notifier := &countingBlockingNotifier{
			entered: entered,
			calls:   &sendCalls,
		}
		engine, err := NewAlertEngine(
			store,
			notifier,
			WithClock(func() time.Time { return now }),
			WithNotifyQueueSize(8),
		)
		require.NoError(t, err)

		// Queue 3 alerts; alert #1 blocks until workerCtx cancels.
		_, err = engine.Evaluate(context.Background(), []NodeSnapshot{{
			NodeID:        1,
			NodeName:      "edge-1",
			Reachable:     true,
			CPUPct:        95,
			MemUsedBytes:  95,
			MemTotalBytes: 100,
			DiskUsedPct:   95,
		}})
		require.NoError(t, err)

		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			require.FailNow(t, "worker never started alert #1")
		}

		shutCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err = engine.Close(shutCtx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, int32(1), sendCalls.Load(), "remaining queued alerts must not be dispatched after Close cancels workerCtx")
	})
}

type countingBlockingNotifier struct {
	entered chan struct{}
	calls   *atomic.Int32
}

func (n *countingBlockingNotifier) SendAlert(ctx context.Context, _ AlertEvent) error {
	n.calls.Add(1)
	select {
	case n.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}
