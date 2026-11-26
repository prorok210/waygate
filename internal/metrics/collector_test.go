package metrics

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memSampleStore struct {
	mu           sync.Mutex
	samples      []Sample
	prunedBefore []int64
	listFn       func(ctx context.Context, nodeID, fromTS, toTS int64) ([]Sample, error)
}

func (s *memSampleStore) InsertSample(_ context.Context, sample Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.samples = append(s.samples, sample)
	return nil
}

func (s *memSampleStore) ListSamples(ctx context.Context, nodeID, fromTS, toTS int64) ([]Sample, error) {
	if s.listFn != nil {
		return s.listFn(ctx, nodeID, fromTS, toTS)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Sample
	for _, sm := range s.samples {
		if sm.NodeID == nodeID && sm.Timestamp >= fromTS && sm.Timestamp <= toTS {
			out = append(out, sm)
		}
	}
	return out, nil
}

func (s *memSampleStore) DeleteSamplesBefore(_ context.Context, cutoffTS int64) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prunedBefore = append(s.prunedBefore, cutoffTS)
	kept := s.samples[:0]
	var deleted int64
	for _, sm := range s.samples {
		if sm.Timestamp < cutoffTS {
			deleted++
		} else {
			kept = append(kept, sm)
		}
	}
	s.samples = kept
	return deleted, nil
}

func (s *memSampleStore) Samples() []Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Sample, len(s.samples))
	copy(out, s.samples)
	return out
}

func (s *memSampleStore) PrunedCutoffs() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int64, len(s.prunedBefore))
	copy(out, s.prunedBefore)
	return out
}

type fakeFetcher struct {
	nodes   []NodeTarget
	fetchFn func(ctx context.Context, node NodeTarget) (NodeSnapshot, error)
}

func (f *fakeFetcher) ListNodes(context.Context) ([]NodeTarget, error) {
	out := make([]NodeTarget, len(f.nodes))
	copy(out, f.nodes)
	return out, nil
}

func (f *fakeFetcher) FetchSnapshot(ctx context.Context, node NodeTarget) (NodeSnapshot, error) {
	return f.fetchFn(ctx, node)
}

type recordingTraffic struct {
	mu      sync.Mutex
	calls   int
	applied map[int64][]TrafficDelta
	history []trafficCall
	onCall  func(ctx context.Context)
}

type trafficCall struct {
	nodeID int64
	ts     int64
	deltas []TrafficDelta
}

func (r *recordingTraffic) ApplyTrafficDeltas(ctx context.Context, nodeID int64, ts int64, deltas []TrafficDelta) error {
	r.mu.Lock()
	r.calls++
	if r.applied == nil {
		r.applied = make(map[int64][]TrafficDelta)
	}
	copied := append([]TrafficDelta(nil), deltas...)
	r.applied[nodeID] = append(r.applied[nodeID], copied...)
	r.history = append(r.history, trafficCall{nodeID: nodeID, ts: ts, deltas: copied})
	cb := r.onCall
	r.mu.Unlock()
	if cb != nil {
		cb(ctx)
	}
	return nil
}

func TestNewCollectorConfigValidation(t *testing.T) {
	t.Parallel()

	fetcher := &fakeFetcher{}
	store := &memSampleStore{}

	if _, err := NewCollector(CollectorConfig{}, nil, store, nil, nil); err == nil {
		t.Fatal("expected error for nil fetcher")
	}
	if _, err := NewCollector(CollectorConfig{}, fetcher, nil, nil, nil); err == nil {
		t.Fatal("expected error for nil sample store")
	}
	if _, err := NewCollector(CollectorConfig{PollInterval: 4 * time.Second}, fetcher, store, nil, nil); err == nil {
		t.Fatal("expected error for poll interval < 5s")
	}
	if _, err := NewCollector(CollectorConfig{PollInterval: 301 * time.Second}, fetcher, store, nil, nil); err == nil {
		t.Fatal("expected error for poll interval > 300s")
	}
	if _, err := NewCollector(CollectorConfig{PollInterval: 15 * time.Second, NodeTimeout: 20 * time.Second}, fetcher, store, nil, nil); err == nil {
		t.Fatal("expected error when NodeTimeout > PollInterval")
	}
	if _, err := NewCollector(CollectorConfig{Retention: -time.Hour}, fetcher, store, nil, nil); err == nil {
		t.Fatal("expected error for negative retention")
	}

	// Defaults must work cleanly.
	c, err := NewCollector(CollectorConfig{}, fetcher, store, nil, nil)
	if err != nil {
		t.Fatalf("default NewCollector error: %v", err)
	}
	if c.cfg.PollInterval != DefaultPollInterval || c.cfg.Retention != DefaultRetention {
		t.Fatalf("unexpected defaults: %+v", c.cfg)
	}
	// Aligned 5s..300s poll interval boundaries must be accepted.
	for _, iv := range []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second, 300 * time.Second} {
		if _, err := NewCollector(CollectorConfig{PollInterval: iv}, fetcher, store, nil, nil); err != nil {
			t.Fatalf("%s poll interval rejected: %v", iv, err)
		}
	}
	if _, err := NewCollector(CollectorConfig{PollInterval: 300 * time.Second, NodeTimeout: 60 * time.Second}, fetcher, store, nil, nil); err != nil {
		t.Fatalf("300s poll / 60s timeout rejected: %v", err)
	}
}

func TestCollectorCollectOnceConcurrencyTimeoutAndPipeline(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	var active atomic.Int32
	var maxObserved atomic.Int32

	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "exit-1", Role: "exit", Enabled: true},
			{ID: 2, Name: "relay-1", Role: "relay", Enabled: true},
			{ID: 3, Name: "relay-slow", Role: "relay", Enabled: true},
			{ID: 4, Name: "relay-disabled", Role: "relay", Enabled: false},
		},
		fetchFn: func(ctx context.Context, node NodeTarget) (NodeSnapshot, error) {
			cur := active.Add(1)
			defer active.Add(-1)
			for {
				prev := maxObserved.Load()
				if cur <= prev || maxObserved.CompareAndSwap(prev, cur) {
					break
				}
			}

			if node.ID == 3 {
				// Simulate hung node exceeding per-node timeout.
				<-ctx.Done()
				return NodeSnapshot{}, ctx.Err()
			}
			time.Sleep(15 * time.Millisecond)
			return NodeSnapshot{
				NodeID:        node.ID,
				NodeName:      node.Name,
				Timestamp:     now.Unix(),
				Reachable:     true,
				XrayUp:        true,
				TransitOK:     true,
				IPHealthy:     true,
				ActiveUsers:   int(node.ID * 3),
				CPUPct:        float64(node.ID) * 35.0,
				MemUsedBytes:  512,
				MemTotalBytes: 1024,
				UserTraffic: []TrafficDelta{
					{Username: "alice", UploadBytes: 100, DownloadBytes: 500},
				},
			}, nil
		},
	}

	samples := &memSampleStore{}
	traffic := &recordingTraffic{}
	alertStore := newMemAlertStore(AlertRule{
		ID: 1, Name: "Node Down", Metric: MetricNodeDown, Operator: OpEQ, Threshold: 1,
		DurationSec: 0, Severity: SeverityCritical, Enabled: true,
	})
	notifier := &recordingNotifier{}
	alerts, err := NewAlertEngine(alertStore, notifier, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewAlertEngine error: %v", err)
	}

	col, err := NewCollector(
		CollectorConfig{
			PollInterval:   15 * time.Second,
			NodeTimeout:    60 * time.Millisecond,
			MaxConcurrency: 2,
			Clock:          func() time.Time { return now },
		},
		fetcher, samples, traffic, alerts,
	)
	if err != nil {
		t.Fatalf("NewCollector error: %v", err)
	}

	snaps, collectErr := col.CollectOnce(context.Background())
	if collectErr == nil {
		t.Fatal("expected error from timed-out node 3")
	}
	if !errors.Is(collectErr, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded in joined error, got %v", collectErr)
	}
	// Disabled node 4 must be skipped -> exactly 3 snapshots in deterministic order.
	if len(snaps) != 3 {
		t.Fatalf("got %d snapshots, want 3", len(snaps))
	}
	if snaps[0].NodeID != 1 || snaps[1].NodeID != 2 || snaps[2].NodeID != 3 {
		t.Fatalf("snapshot order mismatch: %+v", snaps)
	}
	if !snaps[0].Reachable || !snaps[1].Reachable || snaps[2].Reachable {
		t.Fatalf("reachability mismatch: %+v", snaps)
	}
	if maxObserved.Load() > 2 {
		t.Fatalf("concurrency exceeded MaxConcurrency=2: observed %d", maxObserved.Load())
	}

	// All 3 enabled nodes persisted as samples.
	if got := len(samples.Samples()); got != 3 {
		t.Fatalf("persisted samples = %d, want 3", got)
	}
	// Traffic handler invoked ONCE per poll cycle with aggregated deltas from reachable nodes 1 & 2 only.
	if traffic.calls != 1 || len(traffic.history) != 1 {
		t.Fatalf("expected ApplyTrafficDeltas called once per cycle, got calls=%d", traffic.calls)
	}
	call := traffic.history[0]
	if call.nodeID != 0 || call.ts != now.Unix() {
		t.Fatalf("unexpected aggregated traffic call metadata: nodeID=%d ts=%d want (0, %d)", call.nodeID, call.ts, now.Unix())
	}
	if len(call.deltas) != 1 || call.deltas[0].Username != "alice" || call.deltas[0].UploadBytes != 200 || call.deltas[0].DownloadBytes != 1000 {
		t.Fatalf("unexpected aggregated traffic deltas: %+v", call.deltas)
	}
	// Node Down alert fired specifically for node 3.
	notified := notifier.Events()
	if len(notified) != 1 || notified[0].NodeID == nil || *notified[0].NodeID != 3 || notified[0].State != AlertStateFiring {
		t.Fatalf("expected firing node_down alert for node 3, got %+v", notified)
	}
}

func TestCollectorCollectOnceRunsTrafficHandlerOnZeroDeltas(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 0, 1, 0, 0, time.UTC)

	t.Run("reachable_nodes_with_zero_traffic", func(t *testing.T) {
		t.Parallel()
		fetcher := &fakeFetcher{
			nodes: []NodeTarget{
				{ID: 1, Name: "exit-1", Role: "exit", Enabled: true},
				{ID: 2, Name: "relay-1", Role: "relay", Enabled: true},
			},
			fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
				return NodeSnapshot{
					NodeID:    node.ID,
					NodeName:  node.Name,
					Timestamp: now.Unix(),
					Reachable: true,
					XrayUp:    true,
					TransitOK: true,
					IPHealthy: true,
				}, nil
			},
		}
		samples := &memSampleStore{}
		traffic := &recordingTraffic{}
		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, traffic, nil)
		if err != nil {
			t.Fatalf("NewCollector: %v", err)
		}
		if _, err := col.CollectOnce(context.Background()); err != nil {
			t.Fatalf("CollectOnce: %v", err)
		}
		if traffic.calls != 1 {
			t.Fatalf("expected ApplyTrafficDeltas invoked once even with 0 traffic deltas, got %d", traffic.calls)
		}
		if len(traffic.history[0].deltas) != 0 || traffic.history[0].ts != now.Unix() {
			t.Fatalf("unexpected empty-delta call: %+v", traffic.history[0])
		}
	})

	t.Run("no_enabled_nodes_still_runs_quota_reconciliation", func(t *testing.T) {
		t.Parallel()
		fetcher := &fakeFetcher{nodes: nil}
		samples := &memSampleStore{}
		traffic := &recordingTraffic{}
		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, traffic, nil)
		if err != nil {
			t.Fatalf("NewCollector: %v", err)
		}
		if _, err := col.CollectOnce(context.Background()); err != nil {
			t.Fatalf("CollectOnce: %v", err)
		}
		if traffic.calls != 1 || len(traffic.history[0].deltas) != 0 {
			t.Fatalf("expected 1 empty-delta call even with 0 enabled nodes, got calls=%d history=%+v", traffic.calls, traffic.history)
		}
	})
}

func TestCollectorPruneRetentionAndRunShutdown(t *testing.T) {
	t.Parallel()

	var clockMu sync.Mutex
	now := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	samples := &memSampleStore{}
	// Insert an old sample (15 days old) and a recent sample (1 day old).
	_ = samples.InsertSample(context.Background(), Sample{NodeID: 1, Timestamp: now.Add(-15 * 24 * time.Hour).Unix()})
	_ = samples.InsertSample(context.Background(), Sample{NodeID: 1, Timestamp: now.Add(-24 * time.Hour).Unix()})

	var polls atomic.Int32
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{{ID: 1, Name: "exit-1", Role: "exit", Enabled: true}},
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			polls.Add(1)
			return NodeSnapshot{NodeID: node.ID, NodeName: node.Name, Timestamp: getNow().Unix(), Reachable: true, XrayUp: true}, nil
		},
	}

	tickCh := make(chan time.Time)
	stopped := make(chan struct{})
	var stopOnce sync.Once

	col, err := NewCollector(
		CollectorConfig{
			PollInterval:           15 * time.Second,
			Retention:              14 * 24 * time.Hour,
			RetentionCheckInterval: time.Hour,
			Clock:                  getNow,
			TickerFactory: func(time.Duration) (<-chan time.Time, func()) {
				return tickCh, func() { stopOnce.Do(func() { close(stopped) }) }
			},
		},
		fetcher, samples, nil, nil,
	)
	if err != nil {
		t.Fatalf("NewCollector error: %v", err)
	}

	// Deterministic PruneRetention check before Run.
	deleted, err := col.PruneRetention(context.Background(), now)
	if err != nil {
		t.Fatalf("PruneRetention error: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("PruneRetention deleted = %d, want 1", deleted)
	}
	if got := len(samples.Samples()); got != 1 {
		t.Fatalf("remaining samples = %d, want 1", got)
	}

	beforeGoroutines := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- col.Run(ctx)
	}()

	// Wait for initial cycle.
	deadline := time.Now().Add(2 * time.Second)
	for polls.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if polls.Load() < 1 {
		t.Fatal("initial poll did not run")
	}

	// Trigger a second tick after advancing clock by 2 hours to also trigger periodic retention prune.
	advance(2 * time.Hour)
	tickCh <- getNow()

	deadline = time.Now().Add(2 * time.Second)
	for polls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if polls.Load() < 2 {
		t.Fatal("second poll did not run")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop on context cancel")
	}

	select {
	case <-stopped:
	default:
		t.Fatal("ticker stop function was not invoked")
	}

	// At least 3 prune calls: explicit test call + initial Run cycle + post-2h tick.
	if got := len(samples.PrunedCutoffs()); got < 3 {
		t.Fatalf("expected >= 3 prune cutoffs, got %d", got)
	}

	// Allow runtime scheduler to settle and confirm no leaked worker goroutines.
	time.Sleep(20 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > beforeGoroutines+2 {
		t.Fatalf("possible goroutine leak: before=%d after=%d", beforeGoroutines, after)
	}
}

func TestCollectorCollectOnceFlushesPartialTrafficOnShutdownCancel(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node1Done := make(chan struct{})
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "exit-1", Role: "exit", Enabled: true},
			{ID: 2, Name: "relay-1", Role: "relay", Enabled: true},
		},
		fetchFn: func(fctx context.Context, node NodeTarget) (NodeSnapshot, error) {
			if node.ID == 1 {
				defer close(node1Done)
				return NodeSnapshot{
					NodeID:    1,
					NodeName:  "exit-1",
					Timestamp: now.Unix(),
					Reachable: true,
					XrayUp:    true,
					UserTraffic: []TrafficDelta{
						{Username: "alice", UploadBytes: 1000, DownloadBytes: 2500},
					},
				}, nil
			}
			// Wait for node 1 to finish fetching, then trigger shutdown cancellation.
			<-node1Done
			cancel()
			<-fctx.Done()
			return NodeSnapshot{}, fctx.Err()
		},
	}

	var (
		flushCtxErr         error
		flushHasDeadline    bool
		flushDeadlineBounds bool
	)
	traffic := &recordingTraffic{
		onCall: func(tctx context.Context) {
			flushCtxErr = tctx.Err()
			if dl, ok := tctx.Deadline(); ok {
				flushHasDeadline = true
				rem := time.Until(dl)
				flushDeadlineBounds = rem > 0 && rem <= defaultShutdownTrafficFlushTimeout+time.Second
			}
		},
	}
	samples := &memSampleStore{}
	col, err := NewCollector(
		CollectorConfig{
			PollInterval:   15 * time.Second,
			NodeTimeout:    2 * time.Second,
			MaxConcurrency: 2,
			Clock:          func() time.Time { return now },
		},
		fetcher, samples, traffic, nil,
	)
	if err != nil {
		t.Fatalf("NewCollector: %v", err)
	}

	_, collectErr := col.CollectOnce(ctx)
	if !errors.Is(collectErr, context.Canceled) {
		t.Fatalf("expected context.Canceled in CollectOnce error, got %v", collectErr)
	}
	if traffic.calls != 1 || len(traffic.history) != 1 {
		t.Fatalf("expected already-fetched traffic to be flushed once on shutdown, got calls=%d", traffic.calls)
	}
	got := traffic.history[0].deltas
	if len(got) != 1 || got[0].Username != "alice" || got[0].UploadBytes != 1000 || got[0].DownloadBytes != 2500 {
		t.Fatalf("unexpected flushed traffic deltas: %+v", got)
	}
	if flushCtxErr != nil {
		t.Fatalf("shutdown traffic flush received cancelled context: %v", flushCtxErr)
	}
	if !flushHasDeadline || !flushDeadlineBounds {
		t.Fatalf("expected bounded cleanup deadline on shutdown traffic flush (has=%v bounded=%v)", flushHasDeadline, flushDeadlineBounds)
	}
}
