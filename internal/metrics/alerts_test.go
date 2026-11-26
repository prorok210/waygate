package metrics

import (
	"context"
	"sync"
	"testing"
	"time"
)

type memAlertStore struct {
	mu     sync.Mutex
	rules  []AlertRule
	events map[int64]AlertEvent
	nextID int64
}

func newMemAlertStore(rules ...AlertRule) *memAlertStore {
	return &memAlertStore{
		rules:  append([]AlertRule(nil), rules...),
		events: make(map[int64]AlertEvent),
		nextID: 1,
	}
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
	if err != nil {
		t.Fatalf("NewAlertEngine error: %v", err)
	}

	ctx := context.Background()
	highSnap := []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 92.5}}
	normalSnap := []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 40.0}}

	// t=0: starts grace timer, must NOT fire yet.
	trans, err := engine.Evaluate(ctx, highSnap)
	if err != nil || len(trans) != 0 {
		t.Fatalf("t=0 transitions=(%v, %v), want empty", trans, err)
	}

	// t=30s: still below 60s grace.
	now = now.Add(30 * time.Second)
	trans, err = engine.Evaluate(ctx, highSnap)
	if err != nil || len(trans) != 0 {
		t.Fatalf("t=30s transitions=(%v, %v), want empty", trans, err)
	}

	// t=40s: brief recovery resets grace window!
	now = now.Add(10 * time.Second)
	trans, err = engine.Evaluate(ctx, normalSnap)
	if err != nil || len(trans) != 0 {
		t.Fatalf("t=40s recovery reset transitions=(%v, %v), want empty", trans, err)
	}

	// t=50s: breach restarts from t=50s.
	now = now.Add(10 * time.Second)
	if trans, err = engine.Evaluate(ctx, highSnap); err != nil || len(trans) != 0 {
		t.Fatalf("t=50s transitions=(%v, %v), want empty", trans, err)
	}

	// t=109s (59s continuous): still must NOT fire.
	now = now.Add(59 * time.Second)
	if trans, err = engine.Evaluate(ctx, highSnap); err != nil || len(trans) != 0 {
		t.Fatalf("t=109s (59s elapsed) transitions=(%v, %v), want empty", trans, err)
	}

	// t=110s (exact 60s continuous): MUST fire once and notify once.
	now = now.Add(1 * time.Second)
	firedAt := now
	trans, err = engine.Evaluate(ctx, highSnap)
	if err != nil {
		t.Fatalf("t=110s error: %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateFiring || trans[0].RuleID != 10 {
		t.Fatalf("t=110s transitions = %+v, want 1 firing event", trans)
	}
	if len(notifier.Events()) != 1 || notifier.Events()[0].State != AlertStateFiring {
		t.Fatalf("expected 1 firing notification, got %+v", notifier.Events())
	}

	// t=140s & t=170s: still breaching -> deduplicated, zero additional events or notifications.
	now = now.Add(30 * time.Second)
	if trans, err = engine.Evaluate(ctx, highSnap); err != nil || len(trans) != 0 {
		t.Fatalf("t=140s expected dedup (0 transitions), got (%+v, %v)", trans, err)
	}
	if len(notifier.Events()) != 1 {
		t.Fatalf("expected still 1 notification after dedup, got %d", len(notifier.Events()))
	}

	// Simulate process restart: a fresh AlertEngine sharing the same AlertStore must ALSO deduplicate.
	restarted, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("restarted NewAlertEngine error: %v", err)
	}
	now = now.Add(30 * time.Second)
	if trans, err = restarted.Evaluate(ctx, highSnap); err != nil || len(trans) != 0 {
		t.Fatalf("post-restart dedup failed: (%+v, %v)", trans, err)
	}
	if len(notifier.Events()) != 1 {
		t.Fatalf("post-restart dedup emitted duplicate notification: %+v", notifier.Events())
	}

	// t=200s: condition clears -> MUST transition to resolved and send resolved notification.
	now = now.Add(30 * time.Second)
	resolvedAt := now
	trans, err = restarted.Evaluate(ctx, normalSnap)
	if err != nil {
		t.Fatalf("resolve evaluate error: %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateResolved {
		t.Fatalf("expected 1 resolved transition, got %+v", trans)
	}
	if !trans[0].FiredAt.Equal(firedAt) || trans[0].ResolvedAt == nil || !trans[0].ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("resolved timestamps mismatch: fired=%v resolved=%v", trans[0].FiredAt, trans[0].ResolvedAt)
	}
	notified := notifier.Events()
	if len(notified) != 2 || notified[1].State != AlertStateResolved {
		t.Fatalf("expected 2nd notification to be resolved, got %+v", notified)
	}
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
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewAlertEngine error: %v", err)
	}

	ctx := context.Background()
	high := []NodeSnapshot{{NodeID: 2, NodeName: "relay-1", Reachable: true, DiskUsedPct: 95}}
	okSnap := []NodeSnapshot{{NodeID: 2, NodeName: "relay-1", Reachable: true, DiskUsedPct: 50}}

	// While now < MutedUntil: event persisted, notification suppressed.
	trans, err := engine.Evaluate(ctx, high)
	if err != nil || len(trans) != 1 || trans[0].State != AlertStateFiring {
		t.Fatalf("expected persisted firing event while muted, got (%+v, %v)", trans, err)
	}
	if len(notifier.Events()) != 0 {
		t.Fatalf("expected 0 notifications while muted, got %+v", notifier.Events())
	}

	// Recovery still muted -> resolved in store, notification suppressed.
	now = now.Add(5 * time.Minute)
	trans, err = engine.Evaluate(ctx, okSnap)
	if err != nil || len(trans) != 1 || trans[0].State != AlertStateResolved {
		t.Fatalf("expected resolved event while muted, got (%+v, %v)", trans, err)
	}
	if len(notifier.Events()) != 0 {
		t.Fatalf("expected 0 notifications on muted recovery, got %+v", notifier.Events())
	}

	// Once now == MutedUntil (not < MutedUntil), notifications resume.
	now = mutedUntil
	trans, err = engine.Evaluate(ctx, high)
	if err != nil || len(trans) != 1 {
		t.Fatalf("expected firing event after mute expired, got (%+v, %v)", trans, err)
	}
	if len(notifier.Events()) != 1 || notifier.Events()[0].State != AlertStateFiring {
		t.Fatalf("expected 1 firing notification after mute expiry, got %+v", notifier.Events())
	}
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
			notifier := &recordingNotifier{}
			engine, err := NewAlertEngine(store, notifier, WithClock(func() time.Time { return now }))
			if err != nil {
				t.Fatalf("NewAlertEngine error: %v", err)
			}

			// Healthy snapshot must not fire.
			trans, err := engine.Evaluate(context.Background(), []NodeSnapshot{tc.healthy})
			if err != nil || len(trans) != 0 {
				t.Fatalf("healthy snapshot triggered (%+v, %v)", trans, err)
			}
			// Breaching snapshot must fire.
			trans, err = engine.Evaluate(context.Background(), []NodeSnapshot{tc.breach})
			if err != nil || len(trans) != 1 || trans[0].State != AlertStateFiring {
				t.Fatalf("breach snapshot did not fire: (%+v, %v)", trans, err)
			}
			// Returning to healthy must resolve.
			trans, err = engine.Evaluate(context.Background(), []NodeSnapshot{tc.healthy})
			if err != nil || len(trans) != 1 || trans[0].State != AlertStateResolved {
				t.Fatalf("recovery snapshot did not resolve: (%+v, %v)", trans, err)
			}
		})
	}
}

func TestAlertEngineValidationAndDisabledRules(t *testing.T) {
	t.Parallel()

	if _, err := NewAlertEngine(nil, nil); err == nil {
		t.Fatal("expected error for nil AlertStore")
	}

	now := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	store := newMemAlertStore(
		AlertRule{ID: 1, Name: "Disabled", Metric: MetricCPUPct, Operator: OpGT, Threshold: 10, Severity: SeverityInfo, Enabled: false},
		AlertRule{ID: 2, Name: "InvalidOp", Metric: MetricCPUPct, Operator: "!=", Threshold: 10, Severity: SeverityWarning, Enabled: true},
		AlertRule{ID: 3, Name: "ValidCPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 50, Severity: SeverityWarning, Enabled: true},
	)
	engine, err := NewAlertEngine(store, nil, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewAlertEngine error: %v", err)
	}

	trans, evalErr := engine.Evaluate(context.Background(), []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 90}})
	if evalErr == nil {
		t.Fatal("expected validation error for invalid operator rule")
	}
	if len(trans) != 1 || trans[0].RuleID != 3 {
		t.Fatalf("expected valid rule 3 to still fire despite invalid rule 2, got %+v", trans)
	}
}

func TestAlertEngineConcurrentRaceSafety(t *testing.T) {
	t.Parallel()

	store := newMemAlertStore(AlertRule{
		ID: 1, Name: "CPU", Metric: MetricCPUPct, Operator: OpGT, Threshold: 80,
		DurationSec: 0, Severity: SeverityWarning, Enabled: true,
	})
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(store, notifier)
	if err != nil {
		t.Fatalf("NewAlertEngine error: %v", err)
	}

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
	if got := len(store.AllEvents()); got != 1 {
		t.Fatalf("concurrent evaluations created %d events, want exactly 1", got)
	}
	if got := len(notifier.Events()); got != 1 {
		t.Fatalf("concurrent evaluations sent %d notifications, want exactly 1", got)
	}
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
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}

	ctx := context.Background()
	snaps := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: true, CPUPct: 95},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 91},
	}
	trans, err := engine.Evaluate(ctx, snaps)
	if err != nil || len(trans) != 2 {
		t.Fatalf("initial firing evaluate = (%+v, %v), want 2 firing transitions", trans, err)
	}
	active, _ := store.ListActiveAlertEvents(ctx)
	if len(active) != 2 {
		t.Fatalf("expected 2 active firing events before disabling rule, got %d", len(active))
	}

	// Disable the rule and evaluate (even with empty snapshots) -> both firing events MUST auto-resolve!
	rule.Enabled = false
	store.SetRules(rule)
	now = now.Add(time.Minute)
	resolvedAt := now

	trans, err = engine.Evaluate(ctx, nil)
	if err != nil {
		t.Fatalf("evaluate after disabling rule failed: %v", err)
	}
	if len(trans) != 2 {
		t.Fatalf("expected 2 resolved transitions after disabling rule, got %+v", trans)
	}
	for _, ev := range trans {
		if ev.State != AlertStateResolved || ev.ResolvedAt == nil || !ev.ResolvedAt.Equal(resolvedAt) {
			t.Fatalf("unexpected resolved event after rule disable: %+v", ev)
		}
	}
	activeAfter, _ := store.ListActiveAlertEvents(ctx)
	if len(activeAfter) != 0 {
		t.Fatalf("expected 0 active firing events after disabling rule, got %+v", activeAfter)
	}
	// Notifications: 2 firing + 2 resolved.
	if got := len(notifier.Events()); got != 4 {
		t.Fatalf("expected 4 notifications (2 firing + 2 resolved), got %d", got)
	}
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
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}

	ctx := context.Background()
	firstDone := make(chan error, 1)
	go func() {
		_, err := engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: false}})
		firstDone <- err
	}()

	select {
	case <-notifier.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SendAlert to start")
	}

	// While SendAlert is blocked, a second concurrent Evaluate MUST acquire e.mu and complete immediately!
	secondDone := make(chan error, 1)
	go func() {
		_, err := engine.Evaluate(ctx, []NodeSnapshot{{NodeID: 1, NodeName: "exit-1", Reachable: false}})
		secondDone <- err
	}()

	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("concurrent Evaluate failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(notifier.release)
		t.Fatal("deadlock: AlertEngine.Evaluate held mutex across notifier.SendAlert")
	}

	close(notifier.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Evaluate failed: %v", err)
	}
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
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}

	ctx := context.Background()
	// Both nodes are enabled: both trigger ruleImmediate (fires immediately) and start grace window on ruleGrace.
	snapsBoth := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 95},
		{NodeID: 2, NodeName: "relay-1", Reachable: false, CPUPct: 92},
	}
	trans, err := engine.Evaluate(ctx, snapsBoth)
	if err != nil || len(trans) != 2 {
		t.Fatalf("initial Evaluate = (%+v, %v), want 2 firing events", trans, err)
	}
	engine.mu.Lock()
	initialBreachCount := len(engine.breachSince)
	engine.mu.Unlock()
	if initialBreachCount != 2 {
		t.Fatalf("expected 2 breachSince entries before disabling node 2, got %d", initialBreachCount)
	}

	// Disable/remove node 2: next Evaluate only receives node 1.
	now = now.Add(30 * time.Second)
	resolvedAt := now
	snapsOnlyNode1 := []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 95},
	}
	trans, err = engine.Evaluate(ctx, snapsOnlyNode1)
	if err != nil {
		t.Fatalf("Evaluate after disabling node 2: %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateResolved || trans[0].NodeID == nil || *trans[0].NodeID != 2 || trans[0].ResolvedAt == nil || !trans[0].ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("expected 1 auto-resolved transition for disabled node 2, got %+v", trans)
	}
	active, _ := store.ListActiveAlertEvents(ctx)
	if len(active) != 1 || active[0].NodeID == nil || *active[0].NodeID != 1 {
		t.Fatalf("expected only node 1 still firing, got %+v", active)
	}
	engine.mu.Lock()
	_, hasStaleNode2 := engine.breachSince[alertKey{ruleID: 2, nodeID: 2}]
	_, hasNode1 := engine.breachSince[alertKey{ruleID: 2, nodeID: 1}]
	engine.mu.Unlock()
	if hasStaleNode2 || !hasNode1 {
		t.Fatalf("expected breachSince for absent node 2 pruned and node 1 preserved (node2=%v node1=%v)", hasStaleNode2, hasNode1)
	}

	// Re-enable node 2 90s later: because its stale breachSince was pruned, ruleGrace (60s) must NOT fire immediately!
	now = now.Add(90 * time.Second)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 50},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 95},
	})
	if err != nil || len(trans) != 0 {
		t.Fatalf("re-enabled node 2 should start fresh grace window (0 transitions), got (%+v, %v)", trans, err)
	}

	// Delete ruleGrace and ruleImmediate from store: breachSince for deleted ruleGrace must be pruned
	// and node 1's firing event on deleted ruleImmediate must auto-resolve.
	store.SetRules()
	now = now.Add(10 * time.Second)
	trans, err = engine.Evaluate(ctx, []NodeSnapshot{
		{NodeID: 1, NodeName: "exit-1", Reachable: false, CPUPct: 50},
		{NodeID: 2, NodeName: "relay-1", Reachable: true, CPUPct: 95},
	})
	if err != nil {
		t.Fatalf("Evaluate after deleting rules: %v", err)
	}
	if len(trans) != 1 || trans[0].State != AlertStateResolved || trans[0].RuleID != 1 {
		t.Fatalf("expected firing event for deleted rule 1 to resolve, got %+v", trans)
	}
	engine.mu.Lock()
	remainingBreaches := len(engine.breachSince)
	engine.mu.Unlock()
	if remainingBreaches != 0 {
		t.Fatalf("expected all breachSince entries pruned after rule deletion, got %d", remainingBreaches)
	}
}

func TestCollectorAutoResolvesAlertWhenNodeDisabled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 13, 0, 0, 0, time.UTC)
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "exit-1", Role: "exit", Enabled: true},
			{ID: 2, Name: "relay-1", Role: "relay", Enabled: true},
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
	if err != nil {
		t.Fatalf("NewAlertEngine: %v", err)
	}
	col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, nil, alerts)
	if err != nil {
		t.Fatalf("NewCollector: %v", err)
	}

	// Cycle 1: node 2 fails fetch -> firing alert opens.
	_, _ = col.CollectOnce(context.Background())
	active, _ := alertStore.ListActiveAlertEvents(context.Background())
	if len(active) != 1 || active[0].NodeID == nil || *active[0].NodeID != 2 {
		t.Fatalf("expected 1 firing alert for node 2, got %+v", active)
	}

	// Cycle 2: admin disables node 2 -> CollectOnce excludes node 2 from enabled snapshots -> alert auto-resolves!
	fetcher.nodes[1].Enabled = false
	now = now.Add(time.Minute)
	if _, err := col.CollectOnce(context.Background()); err != nil {
		t.Fatalf("CollectOnce after disabling node 2: %v", err)
	}
	active, _ = alertStore.ListActiveAlertEvents(context.Background())
	if len(active) != 0 {
		t.Fatalf("expected 0 active firing alerts after disabling node 2, got %+v", active)
	}
	events := notifier.Events()
	if len(events) != 2 || events[0].State != AlertStateFiring || events[1].State != AlertStateResolved {
		t.Fatalf("expected [firing, resolved] notifications, got %+v", events)
	}
}
