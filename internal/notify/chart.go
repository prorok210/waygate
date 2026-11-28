package notify

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

const (
	chartWidth  = 800
	chartHeight = 420

	plotLeft   = 84
	plotTop    = 66
	plotRight  = 768
	plotBottom = 354
)

var (
	colBg        = color.RGBA{R: 15, G: 23, B: 42, A: 255}    // #0f172a
	colPanel     = color.RGBA{R: 30, G: 41, B: 59, A: 255}    // #1e293b
	colGrid      = color.RGBA{R: 51, G: 65, B: 85, A: 255}    // #334155
	colBorder    = color.RGBA{R: 71, G: 85, B: 105, A: 255}   // #475569
	colTextMain  = color.RGBA{R: 248, G: 250, B: 252, A: 255} // #f8fafc
	colTextMuted = color.RGBA{R: 148, G: 163, B: 184, A: 255} // #94a3b8
	colCPU       = color.RGBA{R: 56, G: 189, B: 248, A: 255}  // #38bdf8
	colRAM       = color.RGBA{R: 167, G: 139, B: 250, A: 255} // #a78bfa
	colNetRx     = color.RGBA{R: 52, G: 211, B: 153, A: 255}  // #34d399
	colNetTx     = color.RGBA{R: 251, G: 191, B: 36, A: 255}  // #fbbf24
	colBarWarn   = color.RGBA{R: 251, G: 191, B: 36, A: 255}  // #fbbf24
	colBarCrit   = color.RGBA{R: 248, G: 113, B: 113, A: 255} // #f87171
)

type chartSeries struct {
	label  string
	color  color.RGBA
	values []float64
}

type chartSpec struct {
	title      string
	rangeTag   string
	footer     string
	yMax       float64
	yLabelFn   func(float64) string
	timeStamps []int64
	series     []chartSeries
}

// RenderCPUChartPNG renders a dark-theme 800x420 PNG CPU utilization chart.
func RenderCPUChartPNG(nodeName string, rng metrics.TimeseriesRange, points []metrics.AggregatedPoint) ([]byte, error) {
	sorted := sortAggregatedPoints(points)
	vals := make([]float64, len(sorted))
	timestamps := make([]int64, len(sorted))
	for i, p := range sorted {
		vals[i] = clampPercent(p.CPUPct)
		timestamps[i] = p.Timestamp
	}
	minV, avgV, maxV, lastV := seriesStats(vals)
	footer := fmt.Sprintf("Min: %.1f%%  Avg: %.1f%%  Max: %.1f%%  Last: %.1f%%", minV, avgV, maxV, lastV)
	if len(vals) == 0 {
		footer = "No samples recorded for selected window"
	}
	return renderLineChart(chartSpec{
		title:      fmt.Sprintf("CPU - %s", chartSafeText(fallbackNodeName(nodeName), 34)),
		rangeTag:   string(rng),
		footer:     footer,
		yMax:       100,
		yLabelFn:   func(v float64) string { return fmt.Sprintf("%.0f%%", v) },
		timeStamps: timestamps,
		series:     []chartSeries{{label: "CPU %", color: colCPU, values: vals}},
	})
}

// RenderRAMChartPNG renders a dark-theme 800x420 PNG memory utilization chart.
func RenderRAMChartPNG(nodeName string, rng metrics.TimeseriesRange, points []metrics.AggregatedPoint) ([]byte, error) {
	sorted := sortAggregatedPoints(points)
	vals := make([]float64, len(sorted))
	timestamps := make([]int64, len(sorted))
	var lastUsed, lastTotal uint64
	for i, p := range sorted {
		vals[i] = clampPercent(p.MemUsedPct)
		timestamps[i] = p.Timestamp
		lastUsed = p.MemUsedBytes
		lastTotal = p.MemTotalBytes
	}
	minV, avgV, maxV, lastV := seriesStats(vals)
	footer := fmt.Sprintf("Min: %.1f%%  Avg: %.1f%%  Max: %.1f%%  Last: %.1f%%", minV, avgV, maxV, lastV)
	if lastTotal > 0 {
		footer += fmt.Sprintf(" (%s/%s)", formatRateUint64(lastUsed), formatRateUint64(lastTotal))
	}
	if len(vals) == 0 {
		footer = "No samples recorded for selected window"
	}
	return renderLineChart(chartSpec{
		title:      fmt.Sprintf("RAM - %s", chartSafeText(fallbackNodeName(nodeName), 34)),
		rangeTag:   string(rng),
		footer:     footer,
		yMax:       100,
		yLabelFn:   func(v float64) string { return fmt.Sprintf("%.0f%%", v) },
		timeStamps: timestamps,
		series:     []chartSeries{{label: "RAM %", color: colRAM, values: vals}},
	})
}

// RenderNetworkChartPNG renders a dark-theme 800x420 PNG dual-series RX/TX network chart.
func RenderNetworkChartPNG(nodeName string, rng metrics.TimeseriesRange, points []metrics.AggregatedPoint) ([]byte, error) {
	sorted := sortAggregatedPoints(points)
	rxVals := make([]float64, len(sorted))
	txVals := make([]float64, len(sorted))
	timestamps := make([]int64, len(sorted))
	maxRate := 0.0
	for i, p := range sorted {
		rx := sanitizeNonNegFloat(float64(p.NetRxBps))
		tx := sanitizeNonNegFloat(float64(p.NetTxBps))
		rxVals[i] = rx
		txVals[i] = tx
		timestamps[i] = p.Timestamp
		if rx > maxRate {
			maxRate = rx
		}
		if tx > maxRate {
			maxRate = tx
		}
	}
	yMax := niceRateCeiling(maxRate)
	_, _, rxMax, rxLast := seriesStats(rxVals)
	_, _, txMax, txLast := seriesStats(txVals)
	footer := fmt.Sprintf("RX last %s/s (peak %s/s) | TX last %s/s (peak %s/s)",
		formatRateUint64(floatToUint64(rxLast)), formatRateUint64(floatToUint64(rxMax)),
		formatRateUint64(floatToUint64(txLast)), formatRateUint64(floatToUint64(txMax)),
	)
	if len(sorted) == 0 {
		footer = "No samples recorded for selected window"
	}
	return renderLineChart(chartSpec{
		title:      fmt.Sprintf("Network - %s", chartSafeText(fallbackNodeName(nodeName), 30)),
		rangeTag:   string(rng),
		footer:     footer,
		yMax:       yMax,
		yLabelFn:   func(v float64) string { return formatRateUint64(floatToUint64(math.Round(v))) + "/s" },
		timeStamps: timestamps,
		series: []chartSeries{
			{label: "RX", color: colNetRx, values: rxVals},
			{label: "TX", color: colNetTx, values: txVals},
		},
	})
}

// RenderTrafficChartPNG renders a dark-theme 800x420 PNG horizontal bar/quota chart.
func RenderTrafficChartPNG(summary TrafficSummary) ([]byte, error) {
	img := newDarkCanvas()
	title := chartSafeText(summary.Title, 40)
	if title == "" {
		title = "Traffic Usage"
	}
	drawBitmapText(img, 24, 20, title, colTextMain, 2)

	totalLabel := fmt.Sprintf("Total: %s", formatRateBytes(maxInt64(summary.TotalUsedBytes, 0)))
	if summary.TotalLimitBytes > 0 {
		totalLabel += " / " + formatRateBytes(summary.TotalLimitBytes)
	}
	drawBitmapTextRight(img, chartWidth-24, 26, totalLabel, colTextMuted)

	fillRect(img, 20, 58, chartWidth-20, 382, colPanel)
	drawRectBorder(img, 20, 58, chartWidth-20, 382, colBorder)

	if len(summary.Items) == 0 {
		drawBitmapText(img, 280, 212, "No traffic data available", colTextMuted, 1)
		return encodePNG(img)
	}

	items := summary.Items
	const maxRows = 8
	extra := 0
	if len(items) > maxRows {
		extra = len(items) - maxRows
		items = items[:maxRows]
	}

	maxUsed := maxTrafficScale(items)
	for i, item := range items {
		drawTrafficBarRow(img, i, item, maxUsed)
	}

	footer := fmt.Sprintf("Showing %d item(s)", len(items))
	if extra > 0 {
		footer = fmt.Sprintf("Showing top %d of %d item(s)", len(items), len(items)+extra)
	}
	drawBitmapText(img, 24, 394, footer, colTextMuted, 1)
	return encodePNG(img)
}

func drawTrafficBarRow(img *image.RGBA, rowIdx int, item TrafficBarItem, maxUsed int64) {
	const (
		rowStartY = 74
		rowStepY  = 37
		barLeft   = 210
		barRight  = 610
		barHeight = 16
	)
	y := rowStartY + rowIdx*rowStepY
	label := chartSafeText(item.Label, 28)
	if label == "" {
		label = "item"
	}
	drawBitmapText(img, 32, y+4, label, colTextMain, 1)

	fillRect(img, barLeft, y, barRight, y+barHeight, colGrid)
	used := maxInt64(item.UsedBytes, 0)
	ratio := computeBarRatio(used, item.LimitBytes, maxUsed)
	barColor := selectBarColor(used, item.LimitBytes)

	fillW := int(math.Round(ratio * float64(barRight-barLeft)))
	if fillW > 0 {
		if fillW > barRight-barLeft {
			fillW = barRight - barLeft
		}
		fillRect(img, barLeft, y, barLeft+fillW, y+barHeight, barColor)
	}

	valText := formatRateBytes(used) + " / unlim"
	if item.LimitBytes > 0 {
		valText = fmt.Sprintf("%s / %s", formatRateBytes(used), formatRateBytes(item.LimitBytes))
	}
	drawBitmapTextRight(img, chartWidth-32, y+4, valText, colTextMuted)
}

func renderLineChart(spec chartSpec) ([]byte, error) {
	img := newDarkCanvas()
	drawBitmapText(img, 24, 18, spec.title, colTextMain, 2)
	if spec.rangeTag != "" {
		drawBitmapTextRight(img, plotRight, 24, "Window: "+spec.rangeTag, colTextMuted)
	}

	fillRect(img, plotLeft, plotTop, plotRight, plotBottom, colPanel)
	drawGridAndYAxis(img, spec.yMax, spec.yLabelFn)
	drawRectBorder(img, plotLeft, plotTop, plotRight, plotBottom, colBorder)
	drawLegend(img, spec.series)

	if len(spec.timeStamps) == 0 {
		drawBitmapText(img, plotLeft+210, (plotTop+plotBottom)/2-4, "No metric samples available", colTextMuted, 1)
		drawBitmapText(img, plotLeft, 392, spec.footer, colTextMuted, 1)
		return encodePNG(img)
	}

	drawXAxisLabels(img, spec.timeStamps)
	for _, s := range spec.series {
		drawSeriesLine(img, spec.timeStamps, s.values, spec.yMax, s.color)
	}
	drawBitmapText(img, plotLeft, 392, spec.footer, colTextMuted, 1)
	return encodePNG(img)
}

func drawGridAndYAxis(img *image.RGBA, yMax float64, yLabelFn func(float64) string) {
	if yMax <= 0 {
		yMax = 1
	}
	const steps = 4
	for i := 0; i <= steps; i++ {
		frac := float64(i) / float64(steps)
		y := plotBottom - int(math.Round(frac*float64(plotBottom-plotTop)))
		drawHLine(img, plotLeft, plotRight, y, colGrid)
		label := yLabelFn(frac * yMax)
		drawBitmapTextRight(img, plotLeft-8, y-3, label, colTextMuted)
	}
}

func drawLegend(img *image.RGBA, series []chartSeries) {
	if len(series) <= 1 {
		return
	}
	x := plotRight
	for i := len(series) - 1; i >= 0; i-- {
		s := series[i]
		textW := len(s.label) * glyphAdvance
		x -= textW
		drawBitmapText(img, x, 46, s.label, colTextMain, 1)
		x -= 16
		fillRect(img, x, 47, x+10, 53, s.color)
		x -= 14
	}
}

func drawXAxisLabels(img *image.RGBA, timestamps []int64) {
	n := len(timestamps)
	if n == 0 {
		return
	}
	formatTS := func(ts int64) string {
		if ts <= 0 {
			return "--:--"
		}
		return time.Unix(ts, 0).UTC().Format("01-02 15:04")
	}
	if n == 1 {
		midX := (plotLeft + plotRight) / 2
		drawBitmapText(img, midX-33, plotBottom+10, formatTS(timestamps[0]), colTextMuted, 1)
		return
	}
	drawBitmapText(img, plotLeft, plotBottom+10, formatTS(timestamps[0]), colTextMuted, 1)
	midTS := timestamps[n/2]
	drawBitmapText(img, (plotLeft+plotRight)/2-33, plotBottom+10, formatTS(midTS), colTextMuted, 1)
	drawBitmapTextRight(img, plotRight, plotBottom+10, formatTS(timestamps[n-1]), colTextMuted)
}

func drawSeriesLine(img *image.RGBA, timestamps []int64, values []float64, yMax float64, col color.RGBA) {
	n := len(values)
	if n == 0 {
		return
	}
	if yMax <= 0 {
		yMax = 1
	}
	pts := make([]image.Point, n)
	minTS, maxTS := timestamps[0], timestamps[n-1]
	spanTS := maxTS - minTS

	for i := 0; i < n; i++ {
		var x int
		switch {
		case n == 1:
			x = (plotLeft + plotRight) / 2
		case spanTS > 0:
			fracX := float64(timestamps[i]-minTS) / float64(spanTS)
			x = plotLeft + int(math.Round(fracX*float64(plotRight-plotLeft)))
		default:
			fracX := float64(i) / float64(n-1)
			x = plotLeft + int(math.Round(fracX*float64(plotRight-plotLeft)))
		}
		v := sanitizeNonNegFloat(values[i])
		if v > yMax {
			v = yMax
		}
		fracY := v / yMax
		y := plotBottom - int(math.Round(fracY*float64(plotBottom-plotTop)))
		pts[i] = image.Pt(x, y)
	}

	if n == 1 {
		drawDot(img, pts[0].X, pts[0].Y, 4, col)
		return
	}
	for i := 1; i < n; i++ {
		drawThickLine(img, pts[i-1].X, pts[i-1].Y, pts[i].X, pts[i].Y, col)
	}
	drawDot(img, pts[n-1].X, pts[n-1].Y, 3, col)
}

func newDarkCanvas() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, chartWidth, chartHeight))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: colBg}, image.Point{}, draw.Src)
	return img
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	rect := image.Rect(x0, y0, x1, y1).Intersect(img.Bounds())
	draw.Draw(img, rect, &image.Uniform{C: col}, image.Point{}, draw.Src)
}

func drawRectBorder(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	drawHLine(img, x0, x1, y0, col)
	drawHLine(img, x0, x1, y1, col)
	drawVLine(img, x0, y0, y1, col)
	drawVLine(img, x1, y0, y1, col)
}

func drawHLine(img *image.RGBA, x0, x1, y int, col color.RGBA) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	bounds := img.Bounds()
	for x := x0; x <= x1; x++ {
		if image.Pt(x, y).In(bounds) {
			img.SetRGBA(x, y, col)
		}
	}
}

func drawVLine(img *image.RGBA, x, y0, y1 int, col color.RGBA) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	bounds := img.Bounds()
	for y := y0; y <= y1; y++ {
		if image.Pt(x, y).In(bounds) {
			img.SetRGBA(x, y, col)
		}
	}
}

func drawThickLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	bounds := img.Bounds()
	for {
		for oy := 0; oy <= 1; oy++ {
			for ox := 0; ox <= 1; ox++ {
				if image.Pt(x0+ox, y0+oy).In(bounds) {
					img.SetRGBA(x0+ox, y0+oy, col)
				}
			}
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func drawDot(img *image.RGBA, cx, cy, radius int, col color.RGBA) {
	bounds := img.Bounds()
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= radius*radius {
				if image.Pt(cx+dx, cy+dy).In(bounds) {
					img.SetRGBA(cx+dx, cy+dy, col)
				}
			}
		}
	}
}

func sortAggregatedPoints(points []metrics.AggregatedPoint) []metrics.AggregatedPoint {
	if len(points) == 0 {
		return nil
	}
	out := make([]metrics.AggregatedPoint, len(points))
	copy(out, points)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Timestamp < out[j].Timestamp
	})
	return out
}

func clampPercent(v float64) float64 {
	v = sanitizeNonNegFloat(v)
	if v > 100 {
		return 100
	}
	return v
}

func sanitizeNonNegFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func seriesStats(vals []float64) (minV, avgV, maxV, lastV float64) {
	if len(vals) == 0 {
		return 0, 0, 0, 0
	}
	minV = vals[0]
	maxV = vals[0]
	sum := 0.0
	for _, v := range vals {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
	}
	return minV, sum / float64(len(vals)), maxV, vals[len(vals)-1]
}

func niceRateCeiling(maxRate float64) float64 {
	if maxRate <= 0 || math.IsNaN(maxRate) || math.IsInf(maxRate, 0) {
		return 1024
	}
	step := math.Pow(2, math.Ceil(math.Log2(maxRate)))
	if step < 1024 {
		return 1024
	}
	return step
}

func maxTrafficScale(items []TrafficBarItem) int64 {
	var m int64 = 1
	for _, item := range items {
		if item.UsedBytes > m {
			m = item.UsedBytes
		}
		if item.LimitBytes > m {
			m = item.LimitBytes
		}
	}
	return m
}

func computeBarRatio(used, limit, maxScale int64) float64 {
	if used <= 0 {
		return 0
	}
	denom := limit
	if denom <= 0 {
		denom = maxScale
	}
	if denom <= 0 {
		return 0
	}
	r := float64(used) / float64(denom)
	if r > 1 {
		return 1
	}
	return r
}

func selectBarColor(used, limit int64) color.RGBA {
	if limit <= 0 {
		return colCPU
	}
	ratio := float64(used) / float64(limit)
	if ratio >= 0.95 {
		return colBarCrit
	}
	if ratio >= 0.80 {
		return colBarWarn
	}
	return colCPU
}

func chartSafeText(s string, maxLen int) string {
	trimmed := strings.TrimSpace(s)
	var b strings.Builder
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if ch >= 0x20 && ch <= 0x7e {
			b.WriteByte(ch)
		} else {
			b.WriteByte('?')
		}
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	return b.String()
}

func fallbackNodeName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "node"
	}
	return name
}

func formatRateBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	return formatRateUint64(uint64(b))
}

func formatRateUint64(b uint64) string {
	if b == 0 {
		return "0 B"
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	prefixes := [5]string{"KB", "MB", "GB", "TB", "PB"}
	return fmt.Sprintf("%.1f %s", float64(b)/float64(div), prefixes[exp])
}

func floatToUint64(v float64) uint64 {
	if math.IsNaN(v) || math.IsInf(v, -1) || v <= 0 {
		return 0
	}
	const maxUint64Float = 18446744073709551616.0 // 2^64
	if math.IsInf(v, 1) || v >= maxUint64Float {
		return math.MaxUint64
	}
	return uint64(v)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
