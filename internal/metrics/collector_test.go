package metrics

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type memSampleStore struct {
	mu           sync.Mutex
	samples      []Sample
	prunedBefore []int64
}

func (s *memSampleStore) InsertSample(_ context.Context, sample Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.samples = append(s.samples, sample)
	return nil
}

func (s *memSampleStore) ListSamples(_ context.Context, nodeID, fromTS, toTS int64) ([]Sample, error) {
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

	fetcher := NewMockSnapshotFetcher(t)
	store := NewMockSampleStore(t)

	_, err := NewCollector(CollectorConfig{}, nil, store, nil, nil)
	require.Error(t, err)
	_, err = NewCollector(CollectorConfig{}, fetcher, nil, nil, nil)
	require.Error(t, err)
	_, err = NewCollector(CollectorConfig{PollInterval: 4 * time.Second}, fetcher, store, nil, nil)
	require.Error(t, err)
	_, err = NewCollector(CollectorConfig{PollInterval: 301 * time.Second}, fetcher, store, nil, nil)
	require.Error(t, err)
	_, err = NewCollector(CollectorConfig{PollInterval: 15 * time.Second, NodeTimeout: 20 * time.Second}, fetcher, store, nil, nil)
	require.Error(t, err)
	_, err = NewCollector(CollectorConfig{Retention: -time.Hour}, fetcher, store, nil, nil)
	require.Error(t, err)

	// Defaults must work cleanly.
	c, err := NewCollector(CollectorConfig{}, fetcher, store, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, DefaultPollInterval, c.cfg.PollInterval)
	assert.Equal(t, DefaultRetention, c.cfg.Retention)

	// Aligned 5s..300s poll interval boundaries must be accepted.
	for _, iv := range []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second, 300 * time.Second} {
		_, err := NewCollector(CollectorConfig{PollInterval: iv}, fetcher, store, nil, nil)
		require.NoError(t, err, "%s poll interval", iv)
	}
	_, err = NewCollector(CollectorConfig{PollInterval: 300 * time.Second, NodeTimeout: 60 * time.Second}, fetcher, store, nil, nil)
	require.NoError(t, err)
}

func TestCollectorCollectOnceConcurrencyTimeoutAndPipeline(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	var active atomic.Int32
	var maxObserved atomic.Int32

	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "node-1", Enabled: true},
			{ID: 2, Name: "node-2", Enabled: true},
			{ID: 3, Name: "node-slow", Enabled: true},
			{ID: 4, Name: "node-disabled", Enabled: false},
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
	require.NoError(t, err)
	t.Cleanup(func() { _ = alerts.Close(context.Background()) })

	col, err := NewCollector(
		CollectorConfig{
			PollInterval:   15 * time.Second,
			NodeTimeout:    60 * time.Millisecond,
			MaxConcurrency: 2,
			Clock:          func() time.Time { return now },
		},
		fetcher, samples, traffic, alerts,
	)
	require.NoError(t, err)

	snaps, collectErr := col.CollectOnce(context.Background())
	require.ErrorIs(t, collectErr, context.DeadlineExceeded)
	// Disabled node 4 must be skipped -> exactly 3 snapshots in deterministic order.
	require.Len(t, snaps, 3)
	assert.Equal(t, int64(1), snaps[0].NodeID)
	assert.Equal(t, int64(2), snaps[1].NodeID)
	assert.Equal(t, int64(3), snaps[2].NodeID)
	assert.True(t, snaps[0].Reachable)
	assert.True(t, snaps[1].Reachable)
	assert.False(t, snaps[2].Reachable)
	assert.LessOrEqual(t, maxObserved.Load(), int32(2), "concurrency exceeded MaxConcurrency=2")

	// All 3 enabled nodes persisted as samples.
	assert.Len(t, samples.Samples(), 3)
	// Traffic handler invoked ONCE per poll cycle with aggregated deltas from reachable nodes 1 & 2 only.
	require.Equal(t, 1, traffic.calls)
	require.Len(t, traffic.history, 1)
	call := traffic.history[0]
	assert.Equal(t, int64(0), call.nodeID)
	assert.Equal(t, now.Unix(), call.ts)
	require.Len(t, call.deltas, 1)
	assert.Equal(t, TrafficDelta{Username: "alice", UploadBytes: 200, DownloadBytes: 1000}, call.deltas[0])

	// Node Down alert fired specifically for node 3.
	require.NoError(t, alerts.Flush(context.Background()))
	notified := notifier.Events()
	require.Len(t, notified, 1)
	require.NotNil(t, notified[0].NodeID)
	assert.Equal(t, int64(3), *notified[0].NodeID)
	assert.Equal(t, AlertStateFiring, notified[0].State)
}

func TestCollectorCollectOnceRunsTrafficHandlerOnZeroDeltas(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 0, 1, 0, 0, time.UTC)

	t.Run("reachable_nodes_with_zero_traffic", func(t *testing.T) {
		t.Parallel()
		fetcher := NewMockSnapshotFetcher(t)
		samples := NewMockSampleStore(t)
		traffic := NewMockTrafficHandler(t)

		nodes := []NodeTarget{
			{ID: 1, Name: "node-1", Enabled: true},
			{ID: 2, Name: "node-2", Enabled: true},
		}
		fetcher.EXPECT().ListNodes(mock.Anything).Return(nodes, nil).Once()
		for _, n := range nodes {
			node := n
			fetcher.EXPECT().FetchSnapshot(mock.Anything, node).Return(NodeSnapshot{
				NodeID:    node.ID,
				NodeName:  node.Name,
				Timestamp: now.Unix(),
				Reachable: true,
				XrayUp:    true,
				TransitOK: true,
				IPHealthy: true,
			}, nil).Once()
			samples.EXPECT().InsertSample(mock.Anything, mock.MatchedBy(func(s Sample) bool {
				return s.NodeID == node.ID && s.Timestamp == now.Unix()
			})).Return(nil).Once()
		}
		traffic.EXPECT().ApplyTrafficDeltas(mock.Anything, int64(0), now.Unix(), []TrafficDelta{}).Return(nil).Once()

		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, traffic, nil)
		require.NoError(t, err)
		_, err = col.CollectOnce(context.Background())
		require.NoError(t, err)
	})

	t.Run("no_enabled_nodes_still_runs_quota_reconciliation", func(t *testing.T) {
		t.Parallel()
		fetcher := NewMockSnapshotFetcher(t)
		samples := NewMockSampleStore(t)
		traffic := NewMockTrafficHandler(t)

		fetcher.EXPECT().ListNodes(mock.Anything).Return(nil, nil).Once()
		traffic.EXPECT().ApplyTrafficDeltas(mock.Anything, int64(0), now.Unix(), []TrafficDelta{}).Return(nil).Once()

		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, traffic, nil)
		require.NoError(t, err)
		_, err = col.CollectOnce(context.Background())
		require.NoError(t, err)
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
	require.NoError(t, samples.InsertSample(context.Background(), Sample{NodeID: 1, Timestamp: now.Add(-15 * 24 * time.Hour).Unix()}))
	require.NoError(t, samples.InsertSample(context.Background(), Sample{NodeID: 1, Timestamp: now.Add(-24 * time.Hour).Unix()}))

	var (
		polls         atomic.Int32
		activeFetches atomic.Int32
		pollDoneCh    = make(chan int32, 8)
	)
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{{ID: 1, Name: "node-1", Enabled: true}},
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			activeFetches.Add(1)
			defer activeFetches.Add(-1)
			n := polls.Add(1)
			select {
			case pollDoneCh <- n:
			default:
			}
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
	require.NoError(t, err)

	// Deterministic PruneRetention check before Run.
	deleted, err := col.PruneRetention(context.Background(), now)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	assert.Len(t, samples.Samples(), 1)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var runWG sync.WaitGroup
	runWG.Add(1)
	go func() {
		defer runWG.Done()
		done <- col.Run(ctx)
	}()

	// Wait for initial cycle (fetch + initial retention prune) before advancing clock.
	select {
	case n := <-pollDoneCh:
		require.GreaterOrEqual(t, n, int32(1))
	case <-time.After(2 * time.Second):
		require.FailNow(t, "initial poll did not run")
	}
	require.Eventually(t, func() bool {
		return len(samples.PrunedCutoffs()) >= 2
	}, 2*time.Second, 5*time.Millisecond, "initial Run retention prune did not complete")

	// Trigger a second tick after advancing clock by 2 hours to also trigger periodic retention prune.
	advance(2 * time.Hour)
	tickCh <- getNow()

	select {
	case n := <-pollDoneCh:
		require.GreaterOrEqual(t, n, int32(2))
	case <-time.After(2 * time.Second):
		require.FailNow(t, "second poll did not run")
	}
	require.Eventually(t, func() bool {
		return len(samples.PrunedCutoffs()) >= 3
	}, 2*time.Second, 5*time.Millisecond, "post-2h periodic retention prune did not complete")

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		require.FailNow(t, "Run did not stop on context cancel")
	}
	runWG.Wait()

	select {
	case <-stopped:
	default:
		require.FailNow(t, "ticker stop function was not invoked")
	}

	// Confirm zero active fetch workers remain and closing tickCh triggers no further polls.
	assert.Zero(t, activeFetches.Load(), "all fetch workers must exit before Run returns")
	pollsAtExit := polls.Load()
	close(tickCh)
	assert.Equal(t, pollsAtExit, polls.Load(), "closed ticker must not trigger additional polls after Run exits")

	// At least 3 prune calls: explicit test call + initial Run cycle + post-2h tick.
	assert.GreaterOrEqual(t, len(samples.PrunedCutoffs()), 3)
}

func TestCollectorCollectOnceFlushesPartialTrafficOnShutdownCancel(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node1Done := make(chan struct{})
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "exit-1", Enabled: true},
			{ID: 2, Name: "relay-1", Enabled: true},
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
	require.NoError(t, err)

	_, collectErr := col.CollectOnce(ctx)
	require.ErrorIs(t, collectErr, context.Canceled)
	require.Equal(t, 1, traffic.calls)
	require.Len(t, traffic.history, 1)
	require.Len(t, traffic.history[0].deltas, 1)
	assert.Equal(t, TrafficDelta{Username: "alice", UploadBytes: 1000, DownloadBytes: 2500}, traffic.history[0].deltas[0])
	require.NoError(t, flushCtxErr, "shutdown traffic flush received canceled context")
	assert.True(t, flushHasDeadline, "expected bounded cleanup deadline on shutdown traffic flush")
	assert.True(t, flushDeadlineBounds, "expected bounded cleanup deadline within timeout")
}

func TestCollectorOnCycleCompleteReceivesSnapshotsAndTransitions(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 28, 22, 0, 0, 0, time.UTC)
	alertStore := newMemAlertStore(AlertRule{
		ID:        1,
		Name:      "Node unreachable",
		Metric:    MetricNodeDown,
		Operator:  OpGTE,
		Threshold: 1,
		Severity:  SeverityCritical,
		Enabled:   true,
	})
	engine, err := NewAlertEngine(alertStore, nil, WithClock(func() time.Time { return now }))
	require.NoError(t, err)

	var failNode atomic.Bool
	failNode.Store(true)
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{{ID: 1, Name: "eu-1", Enabled: true}},
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			if failNode.Load() {
				return NodeSnapshot{}, errors.New("Bearer leaked-token")
			}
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

	type cycleRecord struct {
		ts          int64
		snapshots   []NodeSnapshot
		transitions []AlertEvent
	}
	var cycles []cycleRecord
	col, err := NewCollector(
		CollectorConfig{
			PollInterval: 15 * time.Second,
			NodeTimeout:  2 * time.Second,
			Clock:        func() time.Time { return now },
			OnCycleComplete: func(_ context.Context, ts int64, snapshots []NodeSnapshot, transitions []AlertEvent) {
				cycles = append(cycles, cycleRecord{
					ts:          ts,
					snapshots:   snapshots,
					transitions: transitions,
				})
			},
		},
		fetcher,
		&memSampleStore{},
		nil,
		engine,
	)
	require.NoError(t, err)

	// Cycle 1: unreachable -> error sanitized and firing alert transition delivered.
	_, err = col.CollectOnce(context.Background())
	require.Error(t, err)
	require.Len(t, cycles, 1)
	assert.Equal(t, now.Unix(), cycles[0].ts)
	require.Len(t, cycles[0].snapshots, 1)
	assert.Equal(t, "[redacted]", cycles[0].snapshots[0].Error)
	require.Len(t, cycles[0].transitions, 1)
	assert.Equal(t, AlertStateFiring, cycles[0].transitions[0].State)

	// Canceled context must NOT invoke OnCycleComplete.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = col.CollectOnce(canceledCtx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Len(t, cycles, 1)
}

func TestCollectorCollectOnceSanitizesNaNInfAndSecretErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 28, 22, 30, 0, 0, time.UTC)
	alertStore := newMemAlertStore(AlertRule{
		ID:        1,
		Name:      "High CPU",
		Metric:    MetricCPUPct,
		Operator:  OpGT,
		Threshold: 50,
		Severity:  SeverityWarning,
		Enabled:   true,
	})
	notifier := &recordingNotifier{}
	engine, err := NewAlertEngine(alertStore, notifier, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close(context.Background()) })

	var secretMode atomic.Int32
	fetcher := &fakeFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "nan-node", Enabled: true},
			{ID: 2, Name: "err-node", Enabled: true},
		},
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			if node.ID == 1 {
				nan := math.NaN()
				return NodeSnapshot{
					NodeID:         node.ID,
					NodeName:       node.Name,
					Timestamp:      now.Unix(),
					Reachable:      true,
					XrayUp:         true,
					TransitOK:      true,
					IPHealthy:      true,
					CPUPct:         math.NaN(),
					DiskUsedPct:    math.Inf(1),
					Load1:          math.Inf(-1),
					CertExpiryDays: &nan,
				}, nil
			}
			switch secretMode.Load() {
			case 0:
				return NodeSnapshot{}, errors.New("rpc error: code = Unauthenticated desc = Bearer secret-grpc-token")
			case 1:
				return NodeSnapshot{}, errors.New("tls: -----BEGIN PRIVATE KEY-----\nsecret-pem-body")
			default:
				return NodeSnapshot{}, errors.New("rpc error: Bearer\nsplit-secret-token")
			}
		},
	}

	samples := &memSampleStore{}
	col, err := NewCollector(
		CollectorConfig{
			PollInterval: 15 * time.Second,
			NodeTimeout:  2 * time.Second,
			Clock:        func() time.Time { return now },
		},
		fetcher, samples, nil, engine,
	)
	require.NoError(t, err)

	wantErrs := []string{
		"rpc error: code = Unauthenticated desc = Bearer [redacted]",
		"tls: [redacted]",
		"rpc error: Bearer [redacted]",
	}
	for mode := int32(0); mode < 3; mode++ {
		secretMode.Store(mode)
		snaps, collectErr := col.CollectOnce(context.Background())
		require.Error(t, collectErr)
		require.Len(t, snaps, 2)
		assert.Equal(t, wantErrs[mode], snaps[1].Error)
		for _, sub := range []string{"secret-grpc-token", "secret-pem-body", "split-secret-token", "PRIVATE KEY"} {
			assert.NotContains(t, snaps[1].Error, sub)
		}
	}

	allSamples := samples.Samples()
	require.GreaterOrEqual(t, len(allSamples), 1)
	var node1Samples []Sample
	for _, sm := range allSamples {
		if sm.NodeID == 1 {
			node1Samples = append(node1Samples, sm)
		}
	}
	require.Len(t, node1Samples, 3)
	for _, sm := range node1Samples {
		assert.Zero(t, sm.CPUPct)
		assert.Zero(t, sm.DiskUsedPct)
		assert.Zero(t, sm.Load1)
	}
	assert.Empty(t, notifier.Events(), "NaN/Inf metrics must not trigger threshold alerts")
}

func TestSanitizeSnapshotErrorURLUserinfoBoundaries(t *testing.T) {
	t.Parallel()

	// Real URL credentials must be surgically masked while preserving host/path diagnostics.
	assert.Equal(t, "dial https://[redacted]@example.com/path failed", sanitizeSnapshotError("dial https://user:pass@example.com/path failed"))
	assert.Equal(t, "dial https://[redacted]@example.com failed", sanitizeSnapshotError("dial https://user@example.com failed"))
	assert.Equal(t, "dial https://[redacted]@[2001:db8::1]:8443/path failed", sanitizeSnapshotError("dial https://user:pass@[2001:db8::1]:8443/path failed"))

	// Separate URL and email address or '@' outside authority must be preserved.
	acmeMsg := "acme register account: invalid contact admin@example.com for https://acme-v02.api.letsencrypt.org/acme/new-acct"
	assert.Equal(t, acmeMsg, sanitizeSnapshotError(acmeMsg))
	pathEmail := "GET https://example.com/users/admin@example.com returned 404"
	assert.Equal(t, pathEmail, sanitizeSnapshotError(pathEmail))
}

type recordingNodeTrafficHandler struct {
	mu           sync.Mutex
	legacyCalls  int
	nodeCalls    []nodeTrafficCall
	onNodeCalled func(ctx context.Context, ts int64, nodes []NodeTrafficSnapshot)
}

type nodeTrafficCall struct {
	ts    int64
	nodes []NodeTrafficSnapshot
}

func (h *recordingNodeTrafficHandler) ApplyTrafficDeltas(_ context.Context, _ int64, _ int64, _ []TrafficDelta) error {
	h.mu.Lock()
	h.legacyCalls++
	h.mu.Unlock()
	return nil
}

func (h *recordingNodeTrafficHandler) ApplyNodeTraffic(ctx context.Context, ts int64, nodes []NodeTrafficSnapshot) error {
	h.mu.Lock()
	h.nodeCalls = append(h.nodeCalls, nodeTrafficCall{ts: ts, nodes: append([]NodeTrafficSnapshot(nil), nodes...)})
	fn := h.onNodeCalled
	h.mu.Unlock()
	if fn != nil {
		fn(ctx, ts, nodes)
	}
	return nil
}

func TestCollectorNodeTrafficHandlerNormalEmptyAndShutdownFlush(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	t.Run("normal cycle forwards per-node cumulative snapshots and skips legacy ApplyTrafficDeltas", func(t *testing.T) {
		t.Parallel()
		handler := &recordingNodeTrafficHandler{}
		fetcher := &fakeFetcher{
			nodes: []NodeTarget{{ID: 7, Name: "exit-7", Enabled: true}},
			fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
				return NodeSnapshot{
					NodeID:      node.ID,
					NodeName:    node.Name,
					Timestamp:   now.Unix(),
					Reachable:   true,
					XrayUp:      true,
					ActiveUsers: 1,
					UserTraffic: []TrafficDelta{{Username: "alice/main#c1", UploadBytes: 50, DownloadBytes: 75}},
					TrafficSnapshot: &NodeTrafficSnapshot{
						NodeID:         node.ID,
						Mode:           TrafficAccountingModeCumulative,
						CoreInstanceID: "inv-7",
						Counters:       []TrafficDelta{{Username: "alice/main#c1", UploadBytes: 550, DownloadBytes: 1075}},
					},
				}, nil
			},
		}

		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, &memSampleStore{}, handler, nil)
		require.NoError(t, err)
		_, err = col.CollectOnce(context.Background())
		require.NoError(t, err)

		assert.Zero(t, handler.legacyCalls, "NodeTrafficHandler must be preferred over legacy ApplyTrafficDeltas")
		require.Len(t, handler.nodeCalls, 1)
		require.Len(t, handler.nodeCalls[0].nodes, 1)
		assert.Equal(t, TrafficAccountingModeCumulative, handler.nodeCalls[0].nodes[0].Mode)
		assert.Equal(t, "inv-7", handler.nodeCalls[0].nodes[0].CoreInstanceID)
	})

	t.Run("empty node list still invokes NodeTrafficHandler for scheduled UTC quota resets", func(t *testing.T) {
		t.Parallel()
		handler := &recordingNodeTrafficHandler{}
		fetcher := &fakeFetcher{nodes: nil}
		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, &memSampleStore{}, handler, nil)
		require.NoError(t, err)

		_, err = col.CollectOnce(context.Background())
		require.NoError(t, err)
		assert.Zero(t, handler.legacyCalls)
		require.Len(t, handler.nodeCalls, 1)
		assert.Empty(t, handler.nodeCalls[0].nodes)
	})

	t.Run("shutdown flush uses NodeTrafficHandler with bounded non-canceled context instead of legacy deltas", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		var flushCtxErr error
		var flushHasDeadline bool

		handler := &recordingNodeTrafficHandler{
			onNodeCalled: func(fctx context.Context, _ int64, _ []NodeTrafficSnapshot) {
				flushCtxErr = fctx.Err()
				_, flushHasDeadline = fctx.Deadline()
			},
		}
		fetcher := &fakeFetcher{
			nodes: []NodeTarget{{ID: 9, Name: "exit-9", Enabled: true}},
			fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
				cancel()
				return NodeSnapshot{
					NodeID:      node.ID,
					NodeName:    node.Name,
					Timestamp:   now.Unix(),
					Reachable:   true,
					XrayUp:      true,
					ActiveUsers: 1,
					UserTraffic: []TrafficDelta{{Username: "alice/main#c1", UploadBytes: 100, DownloadBytes: 200}},
					TrafficSnapshot: &NodeTrafficSnapshot{
						NodeID:         node.ID,
						Mode:           TrafficAccountingModeCumulative,
						CoreInstanceID: "inv-9",
						Counters:       []TrafficDelta{{Username: "alice/main#c1", UploadBytes: 1100, DownloadBytes: 2200}},
					},
				}, nil
			},
		}

		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, &memSampleStore{}, handler, nil)
		require.NoError(t, err)
		_, err = col.CollectOnce(ctx)
		require.ErrorIs(t, err, context.Canceled)

		assert.Zero(t, handler.legacyCalls, "shutdown flush must never bypass baseline updates via ApplyTrafficDeltas")
		require.Len(t, handler.nodeCalls, 1)
		require.NoError(t, flushCtxErr)
		assert.True(t, flushHasDeadline)
	})
}

type batchRecordingSampleStore struct {
	memSampleStore
	batchCalls   int
	singleCalls  int
	failBatchErr error
	failSingleID int64
}

func (s *batchRecordingSampleStore) InsertSample(ctx context.Context, sample Sample) error {
	s.mu.Lock()
	s.singleCalls++
	failID := s.failSingleID
	s.mu.Unlock()
	if failID != 0 && sample.NodeID == failID {
		return errors.New("foreign key violation for deleted node")
	}
	return s.memSampleStore.InsertSample(ctx, sample)
}

func (s *batchRecordingSampleStore) InsertSamples(_ context.Context, samples []Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batchCalls++
	if s.failBatchErr != nil {
		return s.failBatchErr
	}
	s.samples = append(s.samples, samples...)
	return nil
}

func TestCollectorBatchSampleStoreAndPartialFallback(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700001000, 0).UTC()
	nodes := []NodeTarget{
		{ID: 1, Name: "edge-1", Enabled: true},
		{ID: 2, Name: "edge-2", Enabled: true},
		{ID: 3, Name: "edge-3", Enabled: true},
	}
	fetcher := &fakeFetcher{
		nodes: nodes,
		fetchFn: func(_ context.Context, node NodeTarget) (NodeSnapshot, error) {
			return NodeSnapshot{
				NodeID:      node.ID,
				NodeName:    node.Name,
				Timestamp:   now.Unix(),
				Reachable:   true,
				XrayUp:      true,
				CPUPct:      float64(node.ID * 10),
				ActiveUsers: int(node.ID),
			}, nil
		},
	}

	t.Run("batches all samples in one InsertSamples call per cycle", func(t *testing.T) {
		t.Parallel()
		st := &batchRecordingSampleStore{}
		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, st, nil, nil)
		require.NoError(t, err)

		snaps, err := col.CollectOnce(context.Background())
		require.NoError(t, err)
		require.Len(t, snaps, 3)

		assert.Equal(t, 1, st.batchCalls, "expected single batch InsertSamples call per collection cycle")
		assert.Zero(t, st.singleCalls, "expected zero per-row InsertSample calls when batch succeeds")
		assert.Len(t, st.Samples(), 3)
	})

	t.Run("falls back to per-sample inserts when multi-row batch fails", func(t *testing.T) {
		t.Parallel()
		st := &batchRecordingSampleStore{
			failBatchErr: errors.New("copy failed: fk violation"),
			failSingleID: 2,
		}
		col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, st, nil, nil)
		require.NoError(t, err)

		_, err = col.CollectOnce(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "node 2")

		assert.Equal(t, 1, st.batchCalls)
		assert.Equal(t, 3, st.singleCalls)
		saved := st.Samples()
		require.Len(t, saved, 2, "healthy nodes 1 and 3 must still be persisted")
		gotIDs := []int64{saved[0].NodeID, saved[1].NodeID}
		assert.ElementsMatch(t, []int64{1, 3}, gotIDs)
	})
}

type cyclePrepContextKey struct{}

type cyclePreparingFetcher struct {
	nodes         []NodeTarget
	prepareCalls  atomic.Int32
	listSawMarker atomic.Int32
	fetchMarkers  atomic.Int32
}

func (f *cyclePreparingFetcher) PrepareCycle(ctx context.Context) (context.Context, error) {
	n := f.prepareCalls.Add(1)
	return context.WithValue(ctx, cyclePrepContextKey{}, n), nil
}

func (f *cyclePreparingFetcher) ListNodes(ctx context.Context) ([]NodeTarget, error) {
	if v, ok := ctx.Value(cyclePrepContextKey{}).(int32); ok && v > 0 {
		f.listSawMarker.Add(1)
	}
	return f.nodes, nil
}

func (f *cyclePreparingFetcher) FetchSnapshot(ctx context.Context, node NodeTarget) (NodeSnapshot, error) {
	if v, ok := ctx.Value(cyclePrepContextKey{}).(int32); ok && v > 0 {
		f.fetchMarkers.Add(1)
	}
	return NodeSnapshot{
		NodeID:    node.ID,
		NodeName:  node.Name,
		Reachable: true,
		XrayUp:    true,
		TransitOK: true,
		IPHealthy: true,
	}, nil
}

func TestCollectorCollectOnceCallsCyclePreparerOncePerCycle(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	fetcher := &cyclePreparingFetcher{
		nodes: []NodeTarget{
			{ID: 1, Name: "n1", Enabled: true},
			{ID: 2, Name: "n2", Enabled: true},
			{ID: 3, Name: "n3", Enabled: true},
			{ID: 4, Name: "n4", Enabled: false},
		},
	}
	samples := &memSampleStore{}
	col, err := NewCollector(CollectorConfig{Clock: func() time.Time { return now }}, fetcher, samples, nil, nil)
	require.NoError(t, err)

	snaps, err := col.CollectOnce(context.Background())
	require.NoError(t, err)
	require.Len(t, snaps, 3)

	assert.Equal(t, int32(1), fetcher.prepareCalls.Load(), "PrepareCycle must execute once per CollectOnce cycle")
	assert.Equal(t, int32(1), fetcher.listSawMarker.Load(), "ListNodes must receive the prepared cycle context")
	assert.Equal(t, int32(3), fetcher.fetchMarkers.Load(), "all enabled FetchSnapshot calls must receive the same prepared cycle context")
}
