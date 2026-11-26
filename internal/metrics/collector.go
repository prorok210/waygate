package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// Collector defaults and polling bounds (aligned with internal/config 5..300s).
const (
	DefaultPollInterval           = 15 * time.Second
	MinPollInterval               = 5 * time.Second
	MaxPollInterval               = 300 * time.Second
	DefaultNodeTimeout            = 5 * time.Second
	DefaultMaxConcurrency         = 8
	DefaultRetention              = 14 * 24 * time.Hour
	DefaultRetentionCheckInterval = time.Hour

	defaultShutdownTrafficFlushTimeout = 2 * time.Second
	maxSnapshotErrorLen                = 512
)

// CollectorConfig configures periodic metrics collection and retention pruning.
type CollectorConfig struct {
	// PollInterval controls how often nodes are polled (default 15s, valid range 5s-300s).
	PollInterval time.Duration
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
}

// Collector periodically fetches node snapshots, persists samples, forwards traffic
// deltas, evaluates alerts, and prunes expired samples.
type Collector struct {
	cfg     CollectorConfig
	fetcher SnapshotFetcher
	samples SampleStore
	traffic TrafficHandler
	alerts  *AlertEngine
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

	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultPollInterval
	}
	if cfg.PollInterval < MinPollInterval || cfg.PollInterval > MaxPollInterval {
		return nil, fmt.Errorf("poll interval %s must be between %s and %s", cfg.PollInterval, MinPollInterval, MaxPollInterval)
	}

	if cfg.NodeTimeout == 0 {
		cfg.NodeTimeout = DefaultNodeTimeout
	}
	if cfg.NodeTimeout <= 0 {
		return nil, errors.New("node timeout must be positive")
	}
	if cfg.NodeTimeout > cfg.PollInterval {
		return nil, fmt.Errorf("node timeout %s must not exceed poll interval %s", cfg.NodeTimeout, cfg.PollInterval)
	}

	if cfg.MaxConcurrency == 0 {
		cfg.MaxConcurrency = DefaultMaxConcurrency
	}
	if cfg.MaxConcurrency < 0 {
		return nil, errors.New("max concurrency must be positive")
	}

	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.Retention < 0 {
		return nil, errors.New("retention duration must be positive")
	}

	if cfg.RetentionCheckInterval == 0 {
		cfg.RetentionCheckInterval = DefaultRetentionCheckInterval
	}
	if cfg.RetentionCheckInterval < 0 {
		return nil, errors.New("retention check interval must be positive")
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

	return &Collector{
		cfg:     cfg,
		fetcher: fetcher,
		samples: samples,
		traffic: traffic,
		alerts:  alerts,
	}, nil
}

// CollectOnce executes a single bounded-concurrency polling cycle across all enabled nodes.
func (c *Collector) CollectOnce(ctx context.Context) ([]NodeSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	nodes, err := c.fetcher.ListNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}

	enabled := make([]NodeTarget, 0, len(nodes))
	for _, n := range nodes {
		if n.Enabled {
			enabled = append(enabled, n)
		}
	}

	now := c.cfg.Clock().UTC()
	nowUnix := now.Unix()
	snapshots := make([]NodeSnapshot, len(enabled))
	fetchErrs := make([]error, len(enabled))

	sem := make(chan struct{}, c.cfg.MaxConcurrency)
	var wg sync.WaitGroup

	for i, node := range enabled {
		wg.Add(1)
		go func(idx int, target NodeTarget) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				fetchErrs[idx] = ctx.Err()
				snapshots[idx] = unreachableSnapshot(target, nowUnix, ctx.Err())
				return
			}

			nodeCtx, cancel := context.WithTimeout(ctx, c.cfg.NodeTimeout)
			defer cancel()

			snap, fetchErr := c.fetcher.FetchSnapshot(nodeCtx, target)
			if fetchErr != nil {
				fetchErrs[idx] = fmt.Errorf("fetch node %s (%d): %w", target.Name, target.ID, fetchErr)
				snapshots[idx] = unreachableSnapshot(target, nowUnix, fetchErr)
				return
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
			snapshots[idx] = snap
		}(i, node)
	}
	wg.Wait()

	var errs []error
	for _, ferr := range fetchErrs {
		if ferr != nil {
			errs = append(errs, ferr)
		}
	}

	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
		if c.traffic != nil {
			aggregated := aggregateTrafficDeltas(snapshots)
			if len(aggregated) > 0 {
				flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
				defer cancel()
				if ferr := c.traffic.ApplyTrafficDeltas(flushCtx, 0, nowUnix, aggregated); ferr != nil {
					errs = append(errs, fmt.Errorf("flush traffic deltas on shutdown: %w", ferr))
				}
			}
		}
		return snapshots, errors.Join(errs...)
	}

	for _, snap := range snapshots {
		if err := c.samples.InsertSample(ctx, snap.ToSample()); err != nil {
			errs = append(errs, fmt.Errorf("insert sample for node %d: %w", snap.NodeID, err))
		}
	}

	if c.traffic != nil {
		aggregated := aggregateTrafficDeltas(snapshots)
		trafficCtx := ctx
		var cancelTraffic context.CancelFunc
		if trafficCtx.Err() != nil && len(aggregated) > 0 {
			trafficCtx, cancelTraffic = context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTrafficFlushTimeout)
		}
		if trafficCtx.Err() == nil {
			if err := c.traffic.ApplyTrafficDeltas(trafficCtx, 0, nowUnix, aggregated); err != nil {
				errs = append(errs, fmt.Errorf("apply traffic deltas: %w", err))
			}
		}
		if cancelTraffic != nil {
			cancelTraffic()
		}
	}

	if c.alerts != nil {
		if _, err := c.alerts.Evaluate(ctx, snapshots); err != nil {
			errs = append(errs, fmt.Errorf("evaluate alerts: %w", err))
		}
	}

	return snapshots, errors.Join(errs...)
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

// Run executes the periodic polling and retention loop until ctx is cancelled.
// It returns nil on clean context cancellation.
func (c *Collector) Run(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	ticks, stop := c.cfg.TickerFactory(c.cfg.PollInterval)
	defer stop()

	var lastPrune time.Time
	runCycle := func() {
		if _, err := c.CollectOnce(ctx); err != nil && ctx.Err() == nil {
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

func (c *Collector) reportError(err error) {
	if c.cfg.OnError != nil && err != nil {
		c.cfg.OnError(err)
	}
}

func unreachableSnapshot(node NodeTarget, ts int64, err error) NodeSnapshot {
	msg := ""
	if err != nil {
		msg = truncateRunes(err.Error(), maxSnapshotErrorLen)
	}
	return NodeSnapshot{
		NodeID:    node.ID,
		NodeName:  node.Name,
		Timestamp: ts,
		Reachable: false,
		XrayUp:    false,
		TransitOK: false,
		IPHealthy: false,
		Error:     msg,
	}
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
