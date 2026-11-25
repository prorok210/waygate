package metrics

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestParseTimeseriesRange(t *testing.T) {
	t.Parallel()

	valid := []struct {
		raw       string
		wantRange TimeseriesRange
		wantDur   time.Duration
		wantBkt   int64
	}{
		{"1h", Range1h, time.Hour, 60},
		{"6h", Range6h, 6 * time.Hour, 300},
		{"24h", Range24h, 24 * time.Hour, 900},
		{"7d", Range7d, 7 * 24 * time.Hour, 3600},
	}

	for _, tc := range valid {
		got, err := ParseTimeseriesRange(tc.raw)
		if err != nil {
			t.Fatalf("ParseTimeseriesRange(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.wantRange {
			t.Fatalf("ParseTimeseriesRange(%q) = %q, want %q", tc.raw, got, tc.wantRange)
		}
		dur, err := got.Duration()
		if err != nil || dur != tc.wantDur {
			t.Fatalf("range %q Duration() = (%v, %v), want (%v, nil)", got, dur, err, tc.wantDur)
		}
		bkt, err := got.BucketSeconds()
		if err != nil || bkt != tc.wantBkt {
			t.Fatalf("range %q BucketSeconds() = (%d, %v), want (%d, nil)", got, bkt, err, tc.wantBkt)
		}
	}

	invalid := []string{"", "5m", "12h", "30d", "1H", "invalid"}
	for _, raw := range invalid {
		if _, err := ParseTimeseriesRange(raw); err == nil {
			t.Fatalf("ParseTimeseriesRange(%q) expected error, got nil", raw)
		}
	}
}

func TestAggregateSeriesRanges(t *testing.T) {
	t.Parallel()

	base := int64(1700002800) // divisible by 3600 (and therefore 900, 300, 60)

	t.Run("1h_60s_buckets_unsorted", func(t *testing.T) {
		samples := []Sample{
			// Second bucket (base + 60)
			{
				NodeID: 1, Timestamp: base + 75, CPUPct: 40,
				MemUsedBytes: 500, MemTotalBytes: 1000,
				NetRxBps: 1000, NetTxBps: 2000,
				DiskUsedPct: 50, Load1: 1.5, XrayUp: true, ActiveUsers: 10,
			},
			// First bucket (base)
			{
				NodeID: 1, Timestamp: base + 15, CPUPct: 10,
				MemUsedBytes: 200, MemTotalBytes: 1000,
				NetRxBps: 100, NetTxBps: 200,
				DiskUsedPct: 30, Load1: 0.5, XrayUp: true, ActiveUsers: 4,
			},
			{
				NodeID: 1, Timestamp: base + 45, CPUPct: 30,
				MemUsedBytes: 400, MemTotalBytes: 1000,
				NetRxBps: 300, NetTxBps: 600,
				DiskUsedPct: 40, Load1: 1.5, XrayUp: false, ActiveUsers: 6,
			},
		}

		pts, err := AggregateSeries(samples, Range1h)
		if err != nil {
			t.Fatalf("AggregateSeries(1h) error: %v", err)
		}
		if len(pts) != 2 {
			t.Fatalf("got %d buckets, want 2", len(pts))
		}

		p0 := pts[0]
		if p0.Timestamp != base || p0.SampleCount != 2 {
			t.Fatalf("bucket 0 header = (ts=%d, count=%d), want (ts=%d, count=2)", p0.Timestamp, p0.SampleCount, base)
		}
		if !almostEqual(p0.CPUPct, 20.0) {
			t.Fatalf("bucket 0 CPUPct = %v, want 20", p0.CPUPct)
		}
		if p0.MemUsedBytes != 300 || p0.MemTotalBytes != 1000 || !almostEqual(p0.MemUsedPct, 30.0) {
			t.Fatalf("bucket 0 mem = (%d/%d, %v%%), want (300/1000, 30%%)", p0.MemUsedBytes, p0.MemTotalBytes, p0.MemUsedPct)
		}
		if p0.NetRxBps != 200 || p0.NetTxBps != 400 {
			t.Fatalf("bucket 0 net = (%d, %d), want (200, 400)", p0.NetRxBps, p0.NetTxBps)
		}
		if !almostEqual(p0.DiskUsedPct, 35.0) || !almostEqual(p0.Load1, 1.0) {
			t.Fatalf("bucket 0 disk/load = (%v, %v), want (35, 1)", p0.DiskUsedPct, p0.Load1)
		}
		if !almostEqual(p0.XrayUpRatio, 0.5) || p0.ActiveUsers != 5 {
			t.Fatalf("bucket 0 xray/users = (%v, %d), want (0.5, 5)", p0.XrayUpRatio, p0.ActiveUsers)
		}

		p1 := pts[1]
		if p1.Timestamp != base+60 || p1.SampleCount != 1 || !almostEqual(p1.XrayUpRatio, 1.0) {
			t.Fatalf("bucket 1 unexpected: %+v", p1)
		}
	})

	t.Run("6h_24h_7d_bucketing", func(t *testing.T) {
		samples := []Sample{
			{NodeID: 1, Timestamp: base + 10, CPUPct: 10},
			{NodeID: 1, Timestamp: base + 250, CPUPct: 20},  // same 5m bucket (300s)
			{NodeID: 1, Timestamp: base + 400, CPUPct: 30},  // next 5m bucket, same 15m bucket (900s)
			{NodeID: 1, Timestamp: base + 1200, CPUPct: 40}, // next 15m bucket, same 1h bucket (3600s)
			{NodeID: 1, Timestamp: base + 3700, CPUPct: 50}, // next 1h bucket
		}

		pts6h, err := AggregateSeries(samples, Range6h)
		if err != nil {
			t.Fatalf("6h error: %v", err)
		}
		if len(pts6h) != 4 {
			t.Fatalf("6h got %d buckets, want 4", len(pts6h))
		}
		if pts6h[0].Timestamp != base || pts6h[0].SampleCount != 2 || !almostEqual(pts6h[0].CPUPct, 15) {
			t.Fatalf("6h bucket 0 unexpected: %+v", pts6h[0])
		}

		pts24h, err := AggregateSeries(samples, Range24h)
		if err != nil {
			t.Fatalf("24h error: %v", err)
		}
		if len(pts24h) != 3 {
			t.Fatalf("24h got %d buckets, want 3", len(pts24h))
		}
		if pts24h[0].Timestamp != base || pts24h[0].SampleCount != 3 || !almostEqual(pts24h[0].CPUPct, 20) {
			t.Fatalf("24h bucket 0 unexpected: %+v", pts24h[0])
		}

		pts7d, err := AggregateSeries(samples, Range7d)
		if err != nil {
			t.Fatalf("7d error: %v", err)
		}
		if len(pts7d) != 2 {
			t.Fatalf("7d got %d buckets, want 2", len(pts7d))
		}
		if pts7d[0].Timestamp != base || pts7d[0].SampleCount != 4 || !almostEqual(pts7d[0].CPUPct, 25) {
			t.Fatalf("7d bucket 0 unexpected: %+v", pts7d[0])
		}
		if pts7d[1].Timestamp != base+3600 || pts7d[1].SampleCount != 1 || !almostEqual(pts7d[1].CPUPct, 50) {
			t.Fatalf("7d bucket 1 unexpected: %+v", pts7d[1])
		}
	})

	t.Run("empty_invalid_and_edge_values", func(t *testing.T) {
		pts, err := AggregateSeries(nil, Range1h)
		if err != nil {
			t.Fatalf("empty samples error: %v", err)
		}
		if pts == nil || len(pts) != 0 {
			t.Fatalf("want non-nil empty slice, got %#v", pts)
		}

		if _, err := AggregateSeries(nil, TimeseriesRange("bad")); err == nil {
			t.Fatal("expected error for invalid range")
		}
		if _, err := AggregateSeriesWithBucket(nil, 0); err == nil {
			t.Fatal("expected error for zero bucket")
		}

		// Large uint64 values must not overflow sum; NaN/Inf must sanitize cleanly.
		large := uint64(1) << 62
		pts, err = AggregateSeries([]Sample{
			{
				NodeID: 1, Timestamp: base + 1,
				CPUPct: math.NaN(), DiskUsedPct: math.Inf(1), Load1: math.Inf(-1),
				MemUsedBytes: large, MemTotalBytes: large,
				NetRxBps: large, NetTxBps: large,
				ActiveUsers: -5,
			},
			{
				NodeID: 1, Timestamp: base + 2,
				CPUPct: 20, DiskUsedPct: 40, Load1: 2,
				MemUsedBytes: large, MemTotalBytes: large,
				NetRxBps: large, NetTxBps: large,
				ActiveUsers: 4,
			},
		}, Range1h)
		if err != nil {
			t.Fatalf("edge sample aggregation error: %v", err)
		}
		if len(pts) != 1 {
			t.Fatalf("want 1 bucket, got %d", len(pts))
		}
		if pts[0].MemUsedBytes != large || pts[0].NetRxBps != large {
			t.Fatalf("large uint64 average overflowed: %+v", pts[0])
		}
		if math.IsNaN(pts[0].CPUPct) || math.IsInf(pts[0].DiskUsedPct, 0) || math.IsInf(pts[0].Load1, 0) {
			t.Fatalf("non-finite values leaked into point: %+v", pts[0])
		}
		if pts[0].ActiveUsers != 2 {
			t.Fatalf("active users average = %d, want 2", pts[0].ActiveUsers)
		}
	})
}

func TestQueryTimeseries(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700003600, 0).UTC()
	var gotNodeID, gotFrom, gotTo int64
	store := &memSampleStore{
		listFn: func(_ context.Context, nodeID, fromTS, toTS int64) ([]Sample, error) {
			gotNodeID, gotFrom, gotTo = nodeID, fromTS, toTS
			return []Sample{
				{NodeID: nodeID, Timestamp: fromTS + 10, CPUPct: 15},
				{NodeID: nodeID, Timestamp: fromTS + 20, CPUPct: 25},
			}, nil
		},
	}

	pts, err := QueryTimeseries(context.Background(), store, 7, Range6h, now)
	if err != nil {
		t.Fatalf("QueryTimeseries error: %v", err)
	}
	if gotNodeID != 7 || gotFrom != now.Add(-6*time.Hour).Unix() || gotTo != now.Unix() {
		t.Fatalf("ListSamples args = (%d, %d, %d), want (7, %d, %d)",
			gotNodeID, gotFrom, gotTo, now.Add(-6*time.Hour).Unix(), now.Unix())
	}
	if len(pts) != 1 || !almostEqual(pts[0].CPUPct, 20.0) {
		t.Fatalf("unexpected points: %+v", pts)
	}

	if _, err := QueryTimeseries(context.Background(), nil, 7, Range1h, now); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := QueryTimeseries(context.Background(), store, 7, TimeseriesRange("99d"), now); err == nil {
		t.Fatal("expected error for invalid range")
	}
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}
