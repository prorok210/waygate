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
		require.NoError(t, err, "ParseTimeseriesRange(%q)", tc.raw)
		assert.Equal(t, tc.wantRange, got)

		dur, err := got.Duration()
		require.NoError(t, err)
		assert.Equal(t, tc.wantDur, dur)

		bkt, err := got.BucketSeconds()
		require.NoError(t, err)
		assert.Equal(t, tc.wantBkt, bkt)
	}

	invalid := []string{"", "5m", "12h", "30d", "1H", "invalid"}
	for _, raw := range invalid {
		_, err := ParseTimeseriesRange(raw)
		require.Error(t, err, "ParseTimeseriesRange(%q)", raw)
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
		require.NoError(t, err)
		require.Len(t, pts, 2)

		p0 := pts[0]
		assert.Equal(t, base, p0.Timestamp)
		assert.Equal(t, 2, p0.SampleCount)
		assert.InDelta(t, 20.0, p0.CPUPct, 1e-6)
		assert.Equal(t, uint64(300), p0.MemUsedBytes)
		assert.Equal(t, uint64(1000), p0.MemTotalBytes)
		assert.InDelta(t, 30.0, p0.MemUsedPct, 1e-6)
		assert.Equal(t, uint64(200), p0.NetRxBps)
		assert.Equal(t, uint64(400), p0.NetTxBps)
		assert.InDelta(t, 35.0, p0.DiskUsedPct, 1e-6)
		assert.InDelta(t, 1.0, p0.Load1, 1e-6)
		assert.InDelta(t, 0.5, p0.XrayUpRatio, 1e-6)
		assert.Equal(t, 5, p0.ActiveUsers)

		p1 := pts[1]
		assert.Equal(t, base+60, p1.Timestamp)
		assert.Equal(t, 1, p1.SampleCount)
		assert.InDelta(t, 1.0, p1.XrayUpRatio, 1e-6)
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
		require.NoError(t, err)
		require.Len(t, pts6h, 4)
		assert.Equal(t, base, pts6h[0].Timestamp)
		assert.Equal(t, 2, pts6h[0].SampleCount)
		assert.InDelta(t, 15.0, pts6h[0].CPUPct, 1e-6)

		pts24h, err := AggregateSeries(samples, Range24h)
		require.NoError(t, err)
		require.Len(t, pts24h, 3)
		assert.Equal(t, base, pts24h[0].Timestamp)
		assert.Equal(t, 3, pts24h[0].SampleCount)
		assert.InDelta(t, 20.0, pts24h[0].CPUPct, 1e-6)

		pts7d, err := AggregateSeries(samples, Range7d)
		require.NoError(t, err)
		require.Len(t, pts7d, 2)
		assert.Equal(t, base, pts7d[0].Timestamp)
		assert.Equal(t, 4, pts7d[0].SampleCount)
		assert.InDelta(t, 25.0, pts7d[0].CPUPct, 1e-6)
		assert.Equal(t, base+3600, pts7d[1].Timestamp)
		assert.Equal(t, 1, pts7d[1].SampleCount)
		assert.InDelta(t, 50.0, pts7d[1].CPUPct, 1e-6)
	})

	t.Run("empty_invalid_and_edge_values", func(t *testing.T) {
		pts, err := AggregateSeries(nil, Range1h)
		require.NoError(t, err)
		require.NotNil(t, pts)
		assert.Empty(t, pts)

		_, err = AggregateSeries(nil, TimeseriesRange("bad"))
		require.Error(t, err)
		_, err = AggregateSeriesWithBucket(nil, 0)
		require.Error(t, err)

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
		require.NoError(t, err)
		require.Len(t, pts, 1)
		assert.Equal(t, large, pts[0].MemUsedBytes)
		assert.Equal(t, large, pts[0].NetRxBps)
		assert.False(t, math.IsNaN(pts[0].CPUPct))
		assert.False(t, math.IsInf(pts[0].DiskUsedPct, 0))
		assert.False(t, math.IsInf(pts[0].Load1, 0))
		assert.Equal(t, 2, pts[0].ActiveUsers)
	})
}

func TestQueryTimeseries(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700003600, 0).UTC()
	wantFrom := now.Add(-6 * time.Hour).Unix()
	wantTo := now.Unix()

	store := NewMockSampleStore(t)
	store.EXPECT().ListSamples(mock.Anything, int64(7), wantFrom, wantTo).Return([]Sample{
		{NodeID: 7, Timestamp: wantFrom + 10, CPUPct: 15},
		{NodeID: 7, Timestamp: wantFrom + 20, CPUPct: 25},
	}, nil).Once()

	pts, err := QueryTimeseries(context.Background(), store, 7, Range6h, now)
	require.NoError(t, err)
	require.Len(t, pts, 1)
	assert.InDelta(t, 20.0, pts[0].CPUPct, 1e-6)

	_, err = QueryTimeseries(context.Background(), nil, 7, Range1h, now)
	require.Error(t, err)
	_, err = QueryTimeseries(context.Background(), store, 7, TimeseriesRange("99d"), now)
	require.Error(t, err)
}

type aggregatedOnlySampleStore struct {
	listCalls int
	aggCalls  int
	gotNodeID int64
	gotFrom   int64
	gotTo     int64
	gotBucket int64
	points    []AggregatedPoint
}

func (s *aggregatedOnlySampleStore) InsertSample(context.Context, Sample) error { return nil }
func (s *aggregatedOnlySampleStore) DeleteSamplesBefore(context.Context, int64) (int64, error) {
	return 0, nil
}
func (s *aggregatedOnlySampleStore) ListSamples(context.Context, int64, int64, int64) ([]Sample, error) {
	s.listCalls++
	return nil, nil
}
func (s *aggregatedOnlySampleStore) QueryAggregatedSamples(_ context.Context, nodeID, fromTS, toTS, bucketSec int64) ([]AggregatedPoint, error) {
	s.aggCalls++
	s.gotNodeID = nodeID
	s.gotFrom = fromTS
	s.gotTo = toTS
	s.gotBucket = bucketSec
	return s.points, nil
}

func TestQueryTimeseriesDelegatesToAggregatedSampleStore(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700003600, 0).UTC()
	st := &aggregatedOnlySampleStore{
		points: []AggregatedPoint{{Timestamp: 1700000000, SampleCount: 4, CPUPct: 42.5}},
	}
	pts, err := QueryTimeseries(context.Background(), st, 11, Range24h, now)
	require.NoError(t, err)
	require.Len(t, pts, 1)
	assert.InDelta(t, 42.5, pts[0].CPUPct, 1e-6)
	assert.Equal(t, 1, st.aggCalls)
	assert.Zero(t, st.listCalls, "ListSamples must not be called when AggregatedSampleStore is available")
	assert.Equal(t, int64(11), st.gotNodeID)
	assert.Equal(t, now.Add(-24*time.Hour).Unix(), st.gotFrom)
	assert.Equal(t, now.Unix(), st.gotTo)
	assert.Equal(t, int64(900), st.gotBucket)
}
