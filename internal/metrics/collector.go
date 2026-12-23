package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/redact"
)

// Collector defaults and polling bounds (aligned with internal/config 5..300s).
const (
	DefaultPollInterval           = 15 * time.Second
	DefaultTransitProbeInterval   = 60 * time.Second
	MinPollInterval               = 5 * time.Second
	MaxPollInterval               = 300 * time.Second
	DefaultNodeTimeout            = 5 * time.Second
	DefaultMaxConcurrency         = 8
	DefaultRetention              = 14 * 24 * time.Hour
	DefaultRetentionCheckInterval = time.Hour

	defaultShutdownTrafficFlushTimeout = 2 * time.Second
	maxSnapshotErrorLen                = 512
)

// TransitProbeCycleRunner is an optional SnapshotFetcher extension that executes
// active transit reachability probes on its own cadence outside the 15s metrics poll loop.
type TransitProbeCycleRunner interface {
	RunTransitProbeCycle(ctx context.Context) error
}

type skipInlineTransitProbesKey struct{}

// WithSkipInlineTransitProbes marks ctx so SnapshotFetcher implementations that support
// background transit probing return cached transit state instead of blocking 15s telemetry.
func WithSkipInlineTransitProbes(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipInlineTransitProbesKey{}, true)
}

// SkipInlineTransitProbes reports whether ctx instructs snapshot collection to skip inline transit probes.
func SkipInlineTransitProbes(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	skip, _ := ctx.Value(skipInlineTransitProbesKey{}).(bool)
	return skip
}

// CollectorConfig configures periodic metrics collection and retention pruning.
type CollectorConfig struct {
	// PollInterval controls how often nodes are polled (default 15s, valid range 5s-300s).
	PollInterval time.Duration
	// TransitProbeInterval controls the decoupled active transit probe cadence when the
	// fetcher implements TransitProbeCycleRunner (default 60s).
	TransitProbeInterval time.Duration
	// NodeTimeout bounds each individual node fetch (default 5s).
	NodeTimeout time.Duration
	// MaxConcurrency bounds concurrent node fetches per cycle (default 8).
	MaxConcurrency int
	// Retention is how long raw metric samples are kept (default 14 days).
	Retention time.Duration
	// RetentionCheckInterval controls how often Run triggers retention pruning (default 1h).
	RetentionCheckInterval time.Duration
	// Clock overrides time.Now for deterministic testing.
	Clock func() time.Time
	// TickerFactory overrides time.NewTicker for deterministic testing of Run.
	TickerFactory func(time.Duration) (<-chan time.Time, func())
	// OnError receives non-fatal errors encountered during Run cycles.
	OnError func(error)
	// OnCycleComplete is an optional hook invoked at the end of each non-canceled
	// CollectOnce cycle with the cycle timestamp, node snapshots, and alert transitions.
	OnCycleComplete func(ctx context.Context, ts int64, snapshots []NodeSnapshot, alertTransitions []AlertEvent)
	// SnapshotEnricher optionally amends each collected NodeSnapshot (including
	// unreachable snapshots) with control-plane health signals such as managed mirrors.
	SnapshotEnricher func(ctx context.Context, snap *NodeSnapshot)
}

// Collector periodically fetches node snapshots, persists samples, forwards traffic
// deltas, evaluates alerts, and prunes expired samples.
type Collector struct {
	cfg     CollectorConfig
	fetcher SnapshotFetcher
	samples SampleStore
	traffic TrafficHandler
	alerts  *AlertEngine

	latestMu sync.RWMutex
	latest   map[int64]NodeSnapshot
}

// NewCollector validates cfg and constructs a Collector.
// traffic and alerts are optional and may be nil.
func NewCollector(
	cfg CollectorConfig,
	fetcher SnapshotFetcher,
	samples SampleStore,
	traffic TrafficHandler,
	alerts *AlertEngine,
) (*Collector, error) {
	if fetcher == nil {
		return nil, errors.New("snapshot fetcher is required")
	}
	if samples == nil {
		return nil, errors.New("sample store is required")
	}
	normalized, err := normalizeCollectorConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Collector{
		cfg:     normalized,
		fetcher: fetcher,
		samples: samples,
		traffic: traffic,
		alerts:  alerts,
	}, nil
}

func normalizeCollectorConfig(cfg CollectorConfig) (CollectorConfig, error) {
	if err := validateCollectorTimeouts(&cfg); err != nil {
		return CollectorConfig{}, err
	}
	if err := validateCollectorRetentionAndConcurrency(&cfg); err != nil {
		return CollectorConfig{}, err
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.TickerFactory == nil {
		cfg.TickerFactory = func(d time.Duration) (<-chan time.Time, func()) {
			t := time.NewTicker(d)
			return t.C, t.Stop
		}
	}
	return cfg, nil
}

func validateCollectorTimeouts(cfg *CollectorConfig) error {
	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultPollInterval
	}
	if cfg.TransitProbeInterval == 0 {
		cfg.TransitProbeInterval = DefaultTransitProbeInterval
	}
	if cfg.TransitProbeInterval < 0 {
		return errors.New("transit probe interval must be positive")
	}
	if cfg.PollInterval < MinPollInterval || cfg.PollInterval > MaxPollInterval {
		return fmt.Errorf("poll interval %s must be between %s and %s", cfg.PollInterval, MinPollInterval, MaxPollInterval)
	}
	if cfg.NodeTimeout == 0 {
		cfg.NodeTimeout = DefaultNodeTimeout
	}
	if cfg.NodeTimeout <= 0 {
		return errors.New("node timeout must be positive")
	}
	if cfg.NodeTimeout > cfg.PollInterval {
		return fmt.Errorf("node timeout %s must not exceed poll interval %s", cfg.NodeTimeout, cfg.PollInterval)
	}
	return nil
}

func validateCollectorRetentionAndConcurrency(cfg *CollectorConfig) error {
	if cfg.MaxConcurrency == 0 {
		cfg.MaxConcurrency = DefaultMaxConcurrency
	}
	if cfg.MaxConcurrency < 0 {
		return errors.New("max concurrency must be positive")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.Retention < 0 {
		return errors.New("retention duration must be positive")
	}
	if cfg.RetentionCheckInterval == 0 {
		cfg.RetentionCheckInterval = DefaultRetentionCheckInterval
	}
	if cfg.RetentionCheckInterval < 0 {
		return errors.New("retention check interval must be positive")
	}
	return nil
}

// CollectOnce executes a single bounded-concurrency polling cycle across all enabled nodes.
func (c *Collector) CollectOnce(ctx context.Context) ([]NodeSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cycleCtx := ctx
	if prep, ok := c.fetcher.(CyclePreparer); ok {
		var err error
		cycleCtx, err = prep.PrepareCycle(ctx)
		if err != nil {
			return nil, fmt.Errorf("prepare cycle: %w", err)
		}
	}

	nodes, err := c.fetcher.ListNodes(cycleCtx)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	enabled := filterEnabledNodes(nodes)

	nowUnix := c.cfg.Clock().UTC().Unix()
	snapshots, errs := c.fetchEnabledSnapshots(cycleCtx, enabled, nowUnix)

	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
		if ferr := c.flushTrafficOnShutdown(ctx, snapshots, nowUnix); ferr != nil {
			errs = append(errs, ferr)
		}
		return snapshots, errors.Join(errs...)
	}

	c.storeLatestSnapshots(snapshots)
	transitions, persistErrs := c.persistAndEvaluateSnapshots(ctx, snapshots, nowUnix)
	errs = append(errs, persistErrs...)
	if c.cfg.OnCycleComplete != nil && ctx.Err() == nil {
		c.cfg.OnCycleComplete(ctx, nowUnix, slices.Clone(snapshots), slices.Clone(transitions))
	}
	return snapshots, errors.Join(errs...)
}

func (c *Collector) storeLatestSnapshots(snapshots []NodeSnapshot) {
	next := make(map[int64]NodeSnapshot, len(snapshots))
	for _, snap := range snapshots {
		next[snap.NodeID] = snap
	}
	c.latestMu.Lock()
	c.latest = next
	c.latestMu.Unlock()
}

// LatestSnapshot returns the most recent collected NodeSnapshot for nodeID, if available.
func (c *Collector) LatestSnapshot(nodeID int64) (NodeSnapshot, bool) {
	if c == nil {
		return NodeSnapshot{}, false
	}
	c.latestMu.RLock()
	snap, ok := c.latest[nodeID]
	c.latestMu.RUnlock()
	return snap, ok
}

func filterEnabledNodes(nodes []NodeTarget) []NodeTarget {
	enabled := make([]NodeTarget, 0, len(nodes))
	for _, n := range nodes {
		if n.Enabled {
			enabled = append(enabled, n)
		}
	}
	return enabled
}

func (c *Collector) fetchEnabledSnapshots(ctx context.Context, enabled []NodeTarget, nowUnix int64) ([]NodeSnapshot, []error) {
	snapshots := make([]NodeSnapshot, len(enabled))
	fetchErrs := make([]error, len(enabled))

	sem := make(chan struct{}, c.cfg.MaxConcurrency)
	var wg sync.WaitGroup
	for i, node := range enabled {
		wg.Add(1)
		go func(idx int, target NodeTarget) {
			defer wg.Done()
			snapshots[idx], fetchErrs[idx] = c.fetchOneNode(ctx, sem, target, nowUnix)
		}(i, node)
	}
	wg.Wait()

	var errs []error
	for _, ferr := range fetchErrs {
		if ferr != nil {
			errs = append(errs, ferr)
		}
	}
	return snapshots, errs
}

func (c *Collector) fetchOneNode(ctx context.Context, sem chan struct{}, target NodeTarget, nowUnix int64) (NodeSnapshot, error) {
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return unreachableSnapshot(target, nowUnix, ctx.Err()), ctx.Err()
	}

	nodeCtx, cancel := context.WithTimeout(ctx, c.cfg.NodeTimeout)
	defer cancel()

	snap, fetchErr := c.fetcher.FetchSnapshot(nodeCtx, target)
	if fetchErr != nil {
		snap = unreachableSnapshot(target, nowUnix, fetchErr)
		if c.cfg.SnapshotEnricher != nil {
			c.cfg.SnapshotEnricher(nodeCtx, &snap)
		}
		return snap, fmt.Errorf("fetch node %s (%d): %w", target.Name, target.ID, fetchErr)
	}
	if snap.NodeID == 0 {
		snap.NodeID = target.ID
	}
	if snap.NodeName == "" {
		snap.NodeName = target.Name
	}
	if snap.Timestamp <= 0 {
		snap.Timestamp = nowUnix
	}
	if c.cfg.SnapshotEnricher != nil {
		c.cfg.SnapshotEnricher(nodeCtx, &snap)
	}
	return snap, nil
}

func (c *Collector) flushTrafficOnShutdown(ctx context.Context, snapshots []NodeSnapshot, nowUnix int64) error {
	if c.traffic == nil {
		return nil
	}
	if nth, ok := c.traffic.(NodeTrafficHandler); ok {
		nodePayloads := collectNodeTrafficSnapshots(snapshots)
		if !hasPendingShutdownNodeTraffic(snapshots, nodePayloads) {
			return nil
		}
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
		defer cancel()
		if ferr := nth.ApplyNodeTraffic(flushCtx, nowUnix, nodePayloads); ferr != nil {
			return fmt.Errorf("flush node traffic on shutdown: %w", ferr)
		}
		return nil
	}
	aggregated := aggregateTrafficDeltas(snapshots)
	if len(aggregated) == 0 {
		return nil
	}
	flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
	defer cancel()
	if ferr := c.traffic.ApplyTrafficDeltas(flushCtx, 0, nowUnix, aggregated); ferr != nil {
		return fmt.Errorf("flush traffic deltas on shutdown: %w", ferr)
	}
	return nil
}

func (c *Collector) persistAndEvaluateSnapshots(ctx context.Context, snapshots []NodeSnapshot, nowUnix int64) ([]AlertEvent, []error) {
	errs := c.persistSamples(ctx, snapshots)
	if err := c.applyTrafficDeltas(ctx, snapshots, nowUnix); err != nil {
		errs = append(errs, err)
	}
	var transitions []AlertEvent
	if c.alerts != nil {
		evaluated, err := c.alerts.Evaluate(ctx, snapshots)
		if err != nil {
			errs = append(errs, fmt.Errorf("evaluate alerts: %w", err))
		} else {
			transitions = evaluated
		}
	}
	return transitions, errs
}

func (c *Collector) persistSamples(ctx context.Context, snapshots []NodeSnapshot) []error {
	if len(snapshots) == 0 {
		return nil
	}
	if batchStore, ok := c.samples.(BatchSampleStore); ok {
		batch := make([]Sample, len(snapshots))
		for i, snap := range snapshots {
			batch[i] = snap.ToSample()
		}
		err := batchStore.InsertSamples(ctx, batch)
		if err == nil {
			return nil
		}
		if len(batch) == 1 || ctx.Err() != nil {
			return []error{fmt.Errorf("insert sample for node %d: %w", batch[0].NodeID, err)}
		}
		// Fall back to per-sample inserts when a multi-node COPY fails (e.g. one
		// concurrently deleted node violating FK) so healthy nodes are still recorded.
		return c.persistSamplesIndividually(ctx, batch)
	}
	batch := make([]Sample, len(snapshots))
	for i, snap := range snapshots {
		batch[i] = snap.ToSample()
	}
	return c.persistSamplesIndividually(ctx, batch)
}

func (c *Collector) persistSamplesIndividually(ctx context.Context, samples []Sample) []error {
	var errs []error
	for _, sample := range samples {
		if err := c.samples.InsertSample(ctx, sample); err != nil {
			errs = append(errs, fmt.Errorf("insert sample for node %d: %w", sample.NodeID, err))
		}
	}
	return errs
}

func (c *Collector) applyTrafficDeltas(ctx context.Context, snapshots []NodeSnapshot, nowUnix int64) error {
	if c.traffic == nil {
		return nil
	}
	if nth, ok := c.traffic.(NodeTrafficHandler); ok {
		return c.applyNodeTraffic(ctx, nth, snapshots, nowUnix)
	}
	aggregated := aggregateTrafficDeltas(snapshots)
	trafficCtx := ctx
	var cancelTraffic context.CancelFunc
	if trafficCtx.Err() != nil && len(aggregated) > 0 {
		trafficCtx, cancelTraffic = context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
	}
	if cancelTraffic != nil {
		defer cancelTraffic()
	}
	if trafficCtx.Err() != nil {
		return nil
	}
	if err := c.traffic.ApplyTrafficDeltas(trafficCtx, 0, nowUnix, aggregated); err != nil {
		return fmt.Errorf("apply traffic deltas: %w", err)
	}
	return nil
}

func (c *Collector) applyNodeTraffic(
	ctx context.Context,
	nth NodeTrafficHandler,
	snapshots []NodeSnapshot,
	nowUnix int64,
) error {
	nodePayloads := collectNodeTrafficSnapshots(snapshots)
	trafficCtx := ctx
	var cancelTraffic context.CancelFunc
	if trafficCtx.Err() != nil && hasPendingShutdownNodeTraffic(snapshots, nodePayloads) {
		trafficCtx, cancelTraffic = context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
	}
	if cancelTraffic != nil {
		defer cancelTraffic()
	}
	if trafficCtx.Err() != nil {
		return nil
	}
	if err := nth.ApplyNodeTraffic(trafficCtx, nowUnix, nodePayloads); err != nil {
		return fmt.Errorf("apply node traffic: %w", err)
	}
	return nil
}

func collectNodeTrafficSnapshots(snapshots []NodeSnapshot) []NodeTrafficSnapshot {
	out := make([]NodeTrafficSnapshot, 0, len(snapshots))
	for _, snap := range snapshots {
		if !snap.Reachable {
			continue
		}
		if snap.TrafficSnapshot != nil {
			item := *snap.TrafficSnapshot
			if item.NodeID == 0 {
				item.NodeID = snap.NodeID
			}
			item.Counters = slices.Clone(item.Counters)
			out = append(out, item)
			continue
		}
		if len(snap.UserTraffic) > 0 {
			out = append(out, NodeTrafficSnapshot{
				NodeID:   snap.NodeID,
				Mode:     TrafficAccountingModeLegacy,
				Counters: slices.Clone(snap.UserTraffic),
			})
		}
	}
	return out
}

func hasPendingShutdownNodeTraffic(snapshots []NodeSnapshot, payloads []NodeTrafficSnapshot) bool {
	if len(payloads) == 0 {
		return false
	}
	if len(aggregateTrafficDeltas(snapshots)) > 0 {
		return true
	}
	for _, p := range payloads {
		if p.Mode == TrafficAccountingModeLegacy && hasPositiveTrafficCounter(p.Counters) {
			return true
		}
	}
	return false
}

func hasPositiveTrafficCounter(counters []TrafficDelta) bool {
	for _, c := range counters {
		if c.Username != "" && (c.UploadBytes > 0 || c.DownloadBytes > 0) {
			return true
		}
	}
	return false
}

func aggregateTrafficDeltas(snapshots []NodeSnapshot) []TrafficDelta {
	byUser := make(map[string]*TrafficDelta)
	order := make([]string, 0)
	for _, snap := range snapshots {
		if !snap.Reachable {
			continue
		}
		for _, d := range snap.UserTraffic {
			if d.Username == "" {
				continue
			}
			up := d.UploadBytes
			if up < 0 {
				up = 0
			}
			down := d.DownloadBytes
			if down < 0 {
				down = 0
			}
			if up == 0 && down == 0 {
				continue
			}
			agg, exists := byUser[d.Username]
			if !exists {
				agg = &TrafficDelta{Username: d.Username}
				byUser[d.Username] = agg
				order = append(order, d.Username)
			}
			agg.UploadBytes = saturatingAddInt64(agg.UploadBytes, up)
			agg.DownloadBytes = saturatingAddInt64(agg.DownloadBytes, down)
		}
	}
	if len(order) == 0 {
		return []TrafficDelta{}
	}
	out := make([]TrafficDelta, 0, len(order))
	for _, username := range order {
		out = append(out, *byUser[username])
	}
	return out
}

func saturatingAddInt64(a, b int64) int64 {
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// PruneRetention deletes metric samples older than now minus the configured retention window.
func (c *Collector) PruneRetention(ctx context.Context, now time.Time) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	cutoffTS := now.UTC().Add(-c.cfg.Retention).Unix()
	deleted, err := c.samples.DeleteSamplesBefore(ctx, cutoffTS)
	if err != nil {
		return 0, fmt.Errorf("prune samples before %d: %w", cutoffTS, err)
	}
	return deleted, nil
}

// Run executes the periodic polling and retention loop until ctx is canceled.
// When the configured fetcher implements TransitProbeCycleRunner, active transit probes
// run on a separate decoupled goroutine (default 60s cadence) so slow probes never stall telemetry.
// It returns nil on clean context cancellation.
func (c *Collector) Run(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	collectCtx := ctx
	var probeWG sync.WaitGroup
	if runner, ok := c.fetcher.(TransitProbeCycleRunner); ok {
		collectCtx = WithSkipInlineTransitProbes(ctx)
		probeWG.Add(1)
		go func() {
			defer probeWG.Done()
			c.runTransitProbeLoop(ctx, runner)
		}()
		defer probeWG.Wait()
	}

	ticks, stop := c.cfg.TickerFactory(c.cfg.PollInterval)
	defer stop()

	var lastPrune time.Time
	runCycle := func() {
		if _, err := c.CollectOnce(collectCtx); err != nil && ctx.Err() == nil {
			c.reportError(err)
		}
		now := c.cfg.Clock().UTC()
		if lastPrune.IsZero() || now.Sub(lastPrune) >= c.cfg.RetentionCheckInterval {
			if _, err := c.PruneRetention(ctx, now); err != nil && ctx.Err() == nil {
				c.reportError(err)
			} else if err == nil {
				lastPrune = now
			}
		}
	}

	runCycle()

	for {
		select {
		case <-ctx.Done():
			return nil
		case _, ok := <-ticks:
			if !ok {
				return nil
			}
			if ctx.Err() != nil {
				return nil
			}
			runCycle()
		}
	}
}

func (c *Collector) runTransitProbeLoop(ctx context.Context, runner TransitProbeCycleRunner) {
	ticks, stop := c.cfg.TickerFactory(c.cfg.TransitProbeInterval)
	defer stop()

	runOnce := func() {
		if err := runner.RunTransitProbeCycle(ctx); err != nil && ctx.Err() == nil {
			c.reportError(fmt.Errorf("transit probe cycle: %w", err))
		}
	}
	runOnce()

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticks:
			if !ok || ctx.Err() != nil {
				return
			}
			runOnce()
		}
	}
}

func (c *Collector) reportError(err error) {
	if c.cfg.OnError != nil && err != nil {
		c.cfg.OnError(err)
	}
}

func unreachableSnapshot(node NodeTarget, ts int64, err error) NodeSnapshot {
	msg := ""
	if err != nil {
		msg = sanitizeSnapshotError(err.Error())
	}
	return NodeSnapshot{
		NodeID:           node.ID,
		NodeName:         node.Name,
		Timestamp:        ts,
		Reachable:        false,
		XrayUp:           false,
		CoreRunning:      false,
		CoreUnconfigured: node.CoreUnconfigured,
		TransitOK:        false,
		IPHealthy:        false,
		Error:            msg,
	}
}

func sanitizeSnapshotError(raw string) string {
	if raw == "" {
		return ""
	}
	return redact.MaskDiagnostic(raw, maxSnapshotErrorLen)
}
