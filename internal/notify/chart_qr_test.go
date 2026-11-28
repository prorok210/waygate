package notify

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/sub"
)

func TestRenderChartsPNGAndEdgeCases(t *testing.T) {
	t.Parallel()

	baseTS := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).Unix()
	normalPoints := []metrics.AggregatedPoint{
		{Timestamp: baseTS, CPUPct: 15.2, MemUsedPct: 40.0, MemUsedBytes: 512 << 20, MemTotalBytes: 1024 << 20, NetRxBps: 100 << 10, NetTxBps: 50 << 10},
		{Timestamp: baseTS + 60, CPUPct: 55.8, MemUsedPct: 62.5, MemUsedBytes: 640 << 20, MemTotalBytes: 1024 << 20, NetRxBps: 500 << 10, NetTxBps: 250 << 10},
		{Timestamp: baseTS + 120, CPUPct: 82.4, MemUsedPct: 71.0, MemUsedBytes: 727 << 20, MemTotalBytes: 1024 << 20, NetRxBps: 1200 << 10, NetTxBps: 800 << 10},
	}

	datasets := []struct {
		name string
		pts  []metrics.AggregatedPoint
	}{
		{"normal", normalPoints},
		{"empty", nil},
		{"single_point", normalPoints[:1]},
		{"zero_range", []metrics.AggregatedPoint{
			{Timestamp: baseTS, CPUPct: 0, MemUsedPct: 0, NetRxBps: 0, NetTxBps: 0},
			{Timestamp: baseTS, CPUPct: 0, MemUsedPct: 0, NetRxBps: 0, NetTxBps: 0},
		}},
		{"nan_and_inf", []metrics.AggregatedPoint{
			{Timestamp: baseTS, CPUPct: math.NaN(), MemUsedPct: math.Inf(1)},
			{Timestamp: baseTS + 60, CPUPct: math.Inf(-1), MemUsedPct: math.NaN()},
		}},
		{"large_uint64_rates", []metrics.AggregatedPoint{
			{Timestamp: baseTS, CPUPct: 10, MemUsedPct: 20, NetRxBps: (uint64(1) << 62) + 123, NetTxBps: uint64(1) << 63},
			{Timestamp: baseTS + 60, CPUPct: 20, MemUsedPct: 30, NetRxBps: math.MaxUint64, NetTxBps: (uint64(1) << 63) + 456},
		}},
	}

	for _, ds := range datasets {
		t.Run("cpu_"+ds.name, func(t *testing.T) {
			t.Parallel()
			raw, err := RenderCPUChartPNG("node-1", metrics.Range1h, ds.pts)
			require.NoError(t, err)
			assertValidDarkChartPNG(t, raw)
		})
		t.Run("ram_"+ds.name, func(t *testing.T) {
			t.Parallel()
			raw, err := RenderRAMChartPNG("node-1", metrics.Range6h, ds.pts)
			require.NoError(t, err)
			assertValidDarkChartPNG(t, raw)
		})
		t.Run("net_"+ds.name, func(t *testing.T) {
			t.Parallel()
			raw, err := RenderNetworkChartPNG("node-1", metrics.Range24h, ds.pts)
			require.NoError(t, err)
			assertValidDarkChartPNG(t, raw)
		})
	}

	t.Run("traffic_empty", func(t *testing.T) {
		t.Parallel()
		raw, err := RenderTrafficChartPNG(TrafficSummary{Title: "Cluster Traffic"})
		require.NoError(t, err)
		assertValidDarkChartPNG(t, raw)
	})

	t.Run("uint64_rate_conversion_avoids_int64_overflow", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, uint64(0), floatToUint64(math.NaN()))
		assert.Equal(t, uint64(0), floatToUint64(-10))
		assert.Equal(t, uint64(math.MaxUint64), floatToUint64(math.Inf(1)))
		assert.Equal(t, uint64(math.MaxUint64), floatToUint64(math.Pow(2, 64)))
		assert.Contains(t, formatRateUint64(floatToUint64(float64(uint64(1)<<63))), "PB")
		assert.Contains(t, formatRateUint64(floatToUint64(float64(uint64(math.MaxUint64)))), "PB")
	})

	t.Run("traffic_many_bars_and_thresholds", func(t *testing.T) {
		t.Parallel()
		items := make([]TrafficBarItem, 10)
		for i := range items {
			items[i] = TrafficBarItem{
				Label:      fmt.Sprintf("user-%02d", i+1),
				UsedBytes:  int64((i + 1) * 100 << 20),
				LimitBytes: int64(1000 << 20),
			}
		}
		items[0].LimitBytes = 0 // unlimited
		raw, err := RenderTrafficChartPNG(TrafficSummary{
			Title:           "Cluster Traffic",
			Items:           items,
			TotalUsedBytes:  5500 << 20,
			TotalLimitBytes: 9000 << 20,
		})
		require.NoError(t, err)
		assertValidDarkChartPNG(t, raw)
	})
}

func assertValidDarkChartPNG(t *testing.T, raw []byte) {
	t.Helper()
	require.NotEmpty(t, raw)
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	require.NoError(t, err)
	assert.Equal(t, chartWidth, cfg.Width)
	assert.Equal(t, chartHeight, cfg.Height)

	img, err := png.Decode(bytes.NewReader(raw))
	require.NoError(t, err)
	r, g, b, a := img.At(0, 0).RGBA()
	assert.Equal(t, uint32(colBg.R)<<8|uint32(colBg.R), r)
	assert.Equal(t, uint32(colBg.G)<<8|uint32(colBg.G), g)
	assert.Equal(t, uint32(colBg.B)<<8|uint32(colBg.B), b)
	assert.Equal(t, uint32(colBg.A)<<8|uint32(colBg.A), a)

	// Verify non-uniform pixel content inside plot/panel region.
	bgRGBA := color.RGBAModel.Convert(img.At(0, 0))
	nonBg := false
	for y := 20; y < 380 && !nonBg; y += 5 {
		for x := 30; x < 760; x += 5 {
			if color.RGBAModel.Convert(img.At(x, y)) != bgRGBA {
				nonBg = true
				break
			}
		}
	}
	assert.True(t, nonBg, "expected chart PNG to contain drawn elements")
}

func TestRenderSubscriptionQRPNG(t *testing.T) {
	t.Parallel()

	t.Run("valid_https_url_matches_qr_matrix", func(t *testing.T) {
		t.Parallel()
		subURL := "https://sub.example.com/sub/test-token-rfc-safe"
		pngBytes, err := RenderSubscriptionQRPNG(subURL)
		require.NoError(t, err)

		img, err := png.Decode(bytes.NewReader(pngBytes))
		require.NoError(t, err)
		bounds := img.Bounds()
		assert.Equal(t, bounds.Dx(), bounds.Dy(), "QR PNG must be square")

		qr, err := sub.EncodeQR([]byte(subURL))
		require.NoError(t, err)
		totalModules := qr.Size + 2*qrQuietZoneModules
		require.Equal(t, 0, bounds.Dx()%totalModules, "QR PNG width must be integer multiple of modules+quiet zone")
		scale := bounds.Dx() / totalModules
		require.GreaterOrEqual(t, scale, qrMinModuleScale)

		// Quiet zone corners must be white.
		r, g, b, _ := img.At(0, 0).RGBA()
		assert.Equal(t, uint32(0xffff), r)
		assert.Equal(t, uint32(0xffff), g)
		assert.Equal(t, uint32(0xffff), b)

		// Verify module centers match sub.EncodeQR matrix.
		for row := 0; row < qr.Size; row++ {
			for col := 0; col < qr.Size; col++ {
				px := (col+qrQuietZoneModules)*scale + scale/2
				py := (row+qrQuietZoneModules)*scale + scale/2
				pr, _, _, _ := img.At(px, py).RGBA()
				isDark := pr == 0
				assert.Equal(t, qr.At(row, col), isDark, "module mismatch at (%d,%d)", row, col)
			}
		}
	})

	t.Run("relative_path_supported", func(t *testing.T) {
		t.Parallel()
		pngBytes, err := RenderSubscriptionQRPNG("/sub/relative-token")
		require.NoError(t, err)
		cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
		require.NoError(t, err)
		assert.Positive(t, cfg.Width)
		assert.Equal(t, cfg.Width, cfg.Height)
	})

	t.Run("empty_rejected", func(t *testing.T) {
		t.Parallel()
		_, err := RenderSubscriptionQRPNG("   ")
		require.Error(t, err)
	})

	t.Run("oversized_rejected", func(t *testing.T) {
		t.Parallel()
		_, err := RenderSubscriptionQRPNG("https://sub.example.com/" + strings.Repeat("a", 700))
		require.ErrorIs(t, err, sub.ErrQRDataTooLong)
	})
}
