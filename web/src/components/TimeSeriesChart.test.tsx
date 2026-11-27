import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nProvider } from "../i18n";
import { formatBps, formatPercent } from "../utils/format";
import { TimeSeriesChart } from "./TimeSeriesChart";
import {
  buildSeriesSegments,
  computeChartWindow,
  computeNiceMax,
  computeSeriesStats
} from "./timeSeriesHelpers";

describe("TimeSeriesChart scaling, gap splitting, and SVG rendering", () => {
  it("computes true range-proportional windows for 1h, 6h, 24h, and 7d", () => {
    const nowSec = 1764259200;
    const recentTimestamps = [nowSec - 600, nowSec - 300, nowSec - 60];

    const w1h = computeChartWindow(recentTimestamps, "1h", nowSec);
    const w6h = computeChartWindow(recentTimestamps, "6h", nowSec);
    const w24h = computeChartWindow(recentTimestamps, "24h", nowSec);
    const w7d = computeChartWindow(recentTimestamps, "7d", nowSec);

    expect(w1h.spanSec).toBe(3600);
    expect(w6h.spanSec).toBe(21600);
    expect(w24h.spanSec).toBe(86400);
    expect(w7d.spanSec).toBe(604800);

    expect(w1h.endTs).toBe(nowSec);
    expect(w1h.startTs).toBe(nowSec - 3600);
    expect(w6h.startTs).toBe(nowSec - 21600);
    expect(w24h.startTs).toBe(nowSec - 86400);
    expect(w7d.startTs).toBe(nowSec - 604800);

    expect(w1h.xTicks).toHaveLength(5);
    expect(w1h.xTicks[0]).toBe(w1h.startTs);
    expect(w1h.xTicks[4]).toBe(w1h.endTs);
    expect(w6h.xTicks[0]).not.toBe(w1h.xTicks[0]);
  });

  it("computes nice Y-axis ticks for fixed percentage, all-zero, and dynamic throughput scales", () => {
    const pct = computeNiceMax(42, 100);
    expect(pct.maxVal).toBe(100);
    expect(pct.ticks).toEqual([0, 25, 50, 75, 100]);

    const zero = computeNiceMax(0);
    expect(zero.maxVal).toBe(1);
    expect(zero.ticks).toEqual([0, 1]);
    expect(new Set(zero.ticks.map(formatBps)).size).toBe(2);

    const dyn = computeNiceMax(720_000);
    expect(dyn.maxVal).toBeGreaterThanOrEqual(720_000 * 1.15);
    expect(dyn.ticks).toHaveLength(4);
    expect(dyn.ticks[0]).toBe(0);
    expect(dyn.ticks[3]).toBe(dyn.maxVal);
  });

  it("splits gaps, handles identical timestamps without NaN, and prevents monotone spike overshoot", () => {
    const timestamps = [1000, 1060, 1120, 2000, 2060, 4000];
    const values = [10, 25, 20, 40, 50, 30];
    const segs = buildSeriesSegments(
      timestamps,
      values,
      (ts) => (ts - 1000) / 10,
      (v) => 100 - v,
      210
    );

    expect(segs.linePaths).toHaveLength(2);
    expect(segs.areaPaths).toHaveLength(2);
    expect(segs.isolatedPoints).toHaveLength(1);
    expect(segs.linePaths[0]).toContain(" C ");
    expect(segs.linePaths[1]).toContain(" L ");

    // Identical timestamps must not produce NaN or Infinity in SVG coordinates
    const dupSegs = buildSeriesSegments(
      [1000, 1000, 1000],
      [10, 50, 20],
      () => 100,
      (v) => 100 - v,
      210
    );
    expect(dupSegs.linePaths[0]).not.toContain("NaN");
    expect(dupSegs.linePaths[0]).not.toContain("Infinity");

    // Extreme spike [0, 0, 100, 0, 0] must keep all cubic Bezier control Y values within [0, 100]
    const spikeSegs = buildSeriesSegments(
      [1000, 1060, 1120, 1180, 1240],
      [0, 0, 100, 0, 0],
      (ts) => (ts - 1000) / 2,
      (v) => 100 - v,
      210
    );
    const cubicMatches = Array.from(
      spikeSegs.linePaths[0].matchAll(
        /C ([-\d.]+) ([-\d.]+), ([-\d.]+) ([-\d.]+), ([-\d.]+) ([-\d.]+)/g
      )
    );
    expect(cubicMatches.length).toBeGreaterThan(0);
    for (const match of cubicMatches) {
      const y1 = Number(match[2]);
      const y2 = Number(match[4]);
      const yEnd = Number(match[6]);
      expect(y1).toBeGreaterThanOrEqual(0);
      expect(y1).toBeLessThanOrEqual(100);
      expect(y2).toBeGreaterThanOrEqual(0);
      expect(y2).toBeLessThanOrEqual(100);
      expect(yEnd).toBeGreaterThanOrEqual(0);
      expect(yEnd).toBeLessThanOrEqual(100);
    }

    // Non-finite values are excluded cleanly from stats
    const stats = computeSeriesStats([
      { id: "a", label: "A", color: "var(--info)", values: [10, Number.NaN, 30] }
    ]);
    expect(stats.latestPrimary).toBe(30);
    expect(stats.avg).toBe(20);
    expect(stats.peak).toBe(30);
  });

  it("renders empty state, gradient area fills, smooth curves, current readout, and stats in SSR", () => {
    const emptyHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <TimeSeriesChart
          title="CPU Usage %"
          timestamps={[]}
          range="1h"
          fixedMax={100}
          yFormatter={formatPercent}
          series={[{ id: "cpu", label: "CPU", color: "var(--info)", values: [] }]}
        />
      </I18nProvider>
    );
    expect(emptyHtml).toContain("No telemetry points for this interval.");

    const nowSec = 1764259200;
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <TimeSeriesChart
          title="CPU Usage %"
          timestamps={[nowSec - 180, nowSec - 120, nowSec - 60, nowSec]}
          range="1h"
          fixedMax={100}
          nowUnixSec={nowSec}
          yFormatter={formatPercent}
          series={[
            { id: "cpu", label: "CPU", color: "var(--info)", values: [12, 24, 18, 32] }
          ]}
        />
      </I18nProvider>
    );
    expect(html).toContain("CPU Usage %");
    expect(html).toContain("<linearGradient");
    expect(html).toContain("32.0%");
    expect(html).toContain("Peak 32.0%");
    expect(html).toContain("Avg 21.5%");

    const netHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <TimeSeriesChart
          title="Network Rx / Tx"
          timestamps={[nowSec - 60]}
          range="6h"
          nowUnixSec={nowSec}
          yFormatter={formatBps}
          series={[
            { id: "rx", label: "Rx", color: "var(--accent)", values: [102400] },
            { id: "tx", label: "Tx", color: "var(--warn)", values: [204800] }
          ]}
        />
      </I18nProvider>
    );
    expect(netHtml).toContain("<circle");
    expect(netHtml).toContain("100 KiB/s");
  });
});
