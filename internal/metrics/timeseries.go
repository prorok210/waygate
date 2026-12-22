package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

// ParseTimeseriesRange validates and parses a timeseries window identifier fail-closed.
func ParseTimeseriesRange(raw string) (TimeseriesRange, error) {
	r := TimeseriesRange(raw)
	if !r.Valid() {
		return "", fmt.Errorf("invalid timeseries range %q", raw)
	}
	return r, nil
}

// Valid reports whether r is one of the supported timeseries ranges.
func (r TimeseriesRange) Valid() bool {
	switch r {
	case Range1h, Range6h, Range24h, Range7d:
		return true
	default:
		return false
	}
}

// Duration returns the total lookback duration covered by r.
func (r TimeseriesRange) Duration() (time.Duration, error) {
	switch r {
	case Range1h:
		return time.Hour, nil
	case Range6h:
		return 6 * time.Hour, nil
	case Range24h:
		return 24 * time.Hour, nil
	case Range7d:
		return 7 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("invalid timeseries range %q", string(r))
	}
}

// BucketSeconds returns the downsampling bucket width in seconds for r.
func (r TimeseriesRange) BucketSeconds() (int64, error) {
	switch r {
	case Range1h:
		return 60, nil // 1m buckets -> up to 60 points
	case Range6h:
		return 300, nil // 5m buckets -> up to 72 points
	case Range24h:
		return 900, nil // 15m buckets -> up to 96 points
	case Range7d:
		return 3600, nil // 1h buckets -> up to 168 points
	default:
		return 0, fmt.Errorf("invalid timeseries range %q", string(r))
	}
}

type bucketAcc struct {
	ts            int64
	count         int
	cpuSum        float64
	memUsedSum    float64
	memTotalSum   float64
	memPctSum     float64
	netRxSum      float64
	netTxSum      float64
	diskSum       float64
	load1Sum      float64
	xrayUpCount   int
	activeUserSum float64
}

// AggregateSeries downsamples raw metric samples into sorted fixed-width buckets for rng.
func AggregateSeries(samples []Sample, rng TimeseriesRange) ([]AggregatedPoint, error) {
	bucketSec, err := rng.BucketSeconds()
	if err != nil {
		return nil, err
	}
	return AggregateSeriesWithBucket(samples, bucketSec)
}

// AggregateSeriesWithBucket downsamples raw metric samples into sorted buckets of bucketSec seconds.
func AggregateSeriesWithBucket(samples []Sample, bucketSec int64) ([]AggregatedPoint, error) {
	if bucketSec <= 0 {
		return nil, errors.New("bucket size must be positive")
	}
	if len(samples) == 0 {
		return []AggregatedPoint{}, nil
	}

	buckets := make(map[int64]*bucketAcc)
	for _, s := range samples {
		bts := alignBucket(s.Timestamp, bucketSec)
		acc := buckets[bts]
		if acc == nil {
			acc = &bucketAcc{ts: bts}
			buckets[bts] = acc
		}
		acc.count++
		acc.cpuSum += finiteOrZero(s.CPUPct)
		acc.memUsedSum += float64(s.MemUsedBytes)
		acc.memTotalSum += float64(s.MemTotalBytes)
		acc.memPctSum += memUsedPct(s.MemUsedBytes, s.MemTotalBytes)
		acc.netRxSum += float64(s.NetRxBps)
		acc.netTxSum += float64(s.NetTxBps)
		acc.diskSum += finiteOrZero(s.DiskUsedPct)
		acc.load1Sum += finiteOrZero(s.Load1)
		if s.XrayUp {
			acc.xrayUpCount++
		}
		active := s.ActiveUsers
		if active < 0 {
			active = 0
		}
		acc.activeUserSum += float64(active)
	}

	keys := make([]int64, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	out := make([]AggregatedPoint, 0, len(keys))
	for _, k := range keys {
		acc := buckets[k]
		n := float64(acc.count)
		out = append(out, AggregatedPoint{
			Timestamp:     acc.ts,
			SampleCount:   acc.count,
			CPUPct:        acc.cpuSum / n,
			MemUsedBytes:  roundUint64(acc.memUsedSum / n),
			MemTotalBytes: roundUint64(acc.memTotalSum / n),
			MemUsedPct:    acc.memPctSum / n,
			NetRxBps:      roundUint64(acc.netRxSum / n),
			NetTxBps:      roundUint64(acc.netTxSum / n),
			DiskUsedPct:   acc.diskSum / n,
			Load1:         acc.load1Sum / n,
			XrayUpRatio:   float64(acc.xrayUpCount) / n,
			ActiveUsers:   int(math.Round(acc.activeUserSum / n)),
		})
	}
	return out, nil
}

// QueryTimeseries loads downsampled metric points for nodeID covering [now-rng, now].
// When store implements AggregatedSampleStore, downsampling delegates directly to the
// database (e.g. store.QueryAggregatedMetrics) without materializing raw rows; otherwise
// it falls back to ListSamples + in-memory AggregateSeries.
func QueryTimeseries(ctx context.Context, store SampleStore, nodeID int64, rng TimeseriesRange, now time.Time) ([]AggregatedPoint, error) {
	if store == nil {
		return nil, errors.New("sample store is required")
	}
	dur, err := rng.Duration()
	if err != nil {
		return nil, err
	}
	bucketSec, err := rng.BucketSeconds()
	if err != nil {
		return nil, err
	}
	toTS := now.UTC().Unix()
	fromTS := now.UTC().Add(-dur).Unix()

	if aggStore, ok := store.(AggregatedSampleStore); ok {
		return aggStore.QueryAggregatedSamples(ctx, nodeID, fromTS, toTS, bucketSec)
	}
	samples, err := store.ListSamples(ctx, nodeID, fromTS, toTS)
	if err != nil {
		return nil, err
	}
	return AggregateSeriesWithBucket(samples, bucketSec)
}

func alignBucket(ts, bucketSec int64) int64 {
	if ts >= 0 {
		return (ts / bucketSec) * bucketSec
	}
	// Floor division for negative timestamps.
	return ((ts - bucketSec + 1) / bucketSec) * bucketSec
}

func roundUint64(v float64) uint64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v >= float64(math.MaxUint64) {
		return math.MaxUint64
	}
	return uint64(math.Round(v))
}
