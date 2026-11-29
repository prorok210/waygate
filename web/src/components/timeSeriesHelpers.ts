export interface ChartSeries {
  id: string;
  label: string;
  color: string;
  values: number[];
}

export const CHART_WIDTH = 560;
export const CHART_HEIGHT = 196;
export const CHART_PAD_LEFT = 78;
export const CHART_PAD_RIGHT = 14;
export const CHART_PAD_TOP = 14;
export const CHART_PAD_BOTTOM = 28;
export const CHART_PLOT_W = CHART_WIDTH - CHART_PAD_LEFT - CHART_PAD_RIGHT;
export const CHART_PLOT_H = CHART_HEIGHT - CHART_PAD_TOP - CHART_PAD_BOTTOM;

const RANGE_SECONDS: Record<string, number> = {
  "1h": 3600,
  "6h": 21600,
  "24h": 86400,
  "7d": 604800
};

const BUCKET_SECONDS: Record<string, number> = {
  "1h": 60,
  "6h": 300,
  "24h": 900,
  "7d": 3600
};

export interface ChartWindow {
  startTs: number;
  endTs: number;
  spanSec: number;
  gapThresholdSec: number;
  xTicks: number[];
}

export function computeChartWindow(
  timestamps: number[],
  range: string,
  nowUnixSec: number = Math.floor(Date.now() / 1000)
): ChartWindow {
  const durationSec = RANGE_SECONDS[range] ?? 3600;
  const bucketSec = BUCKET_SECONDS[range] ?? 60;
  const gapThresholdSec = bucketSec * 3.5;

  let endTs = nowUnixSec;
  let startTs = endTs - durationSec;

  if (timestamps.length > 0) {
    const minTs = timestamps[0];
    const maxTs = timestamps[timestamps.length - 1];
    const isRecent = nowUnixSec - maxTs <= durationSec * 1.5 && nowUnixSec >= maxTs - 120;
    if (isRecent) {
      endTs = Math.max(nowUnixSec, maxTs);
      startTs = endTs - durationSec;
    } else {
      endTs = maxTs;
      startTs = Math.min(minTs, maxTs - durationSec);
    }
  }

  const spanSec = Math.max(60, endTs - startTs);
  const xTicks = [0, 0.25, 0.5, 0.75, 1].map((r) => Math.round(startTs + r * spanSec));
  return { startTs, endTs, spanSec, gapThresholdSec, xTicks };
}

export function computeNiceMax(
  rawMax: number,
  fixedMax?: number
): { maxVal: number; ticks: number[] } {
  if (fixedMax !== undefined) {
    const ticks =
      fixedMax === 100
        ? [0, 25, 50, 75, 100]
        : [0, fixedMax * 0.25, fixedMax * 0.5, fixedMax * 0.75, fixedMax];
    return { maxVal: fixedMax, ticks };
  }
  if (!Number.isFinite(rawMax) || rawMax <= 0) {
    return { maxVal: 1, ticks: [0, 1] };
  }
  const target = rawMax * 1.15;
  const magnitude = Math.pow(10, Math.floor(Math.log10(target)));
  const normalized = target / magnitude;
  const niceSteps = [1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10];
  const niceFactor = niceSteps.find((step) => normalized <= step) ?? 10;
  const maxVal = niceFactor * magnitude;
  return { maxVal, ticks: [0, maxVal / 3, (maxVal * 2) / 3, maxVal] };
}

export interface PlotPoint {
  x: number;
  y: number;
}

export interface SeriesPathSegments {
  linePaths: string[];
  areaPaths: string[];
  isolatedPoints: PlotPoint[];
}

function buildMonotoneSegmentPath(pts: PlotPoint[]): string {
  if (pts.length === 0) {
    return "";
  }
  if (pts.length === 1) {
    return `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
  }
  if (pts.length === 2) {
    return `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)} L ${pts[1].x.toFixed(1)} ${pts[1].y.toFixed(1)}`;
  }

  const n = pts.length;
  const dx: number[] = [];
  const slopes: number[] = [];
  for (let i = 0; i < n - 1; i += 1) {
    const stepX = Math.max(0.001, pts[i + 1].x - pts[i].x);
    dx.push(stepX);
    slopes.push((pts[i + 1].y - pts[i].y) / stepX);
  }

  const tangents: number[] = new Array<number>(n).fill(0);
  tangents[0] = slopes[0];
  tangents[n - 1] = slopes[n - 2];
  for (let i = 1; i < n - 1; i += 1) {
    if (slopes[i - 1] * slopes[i] <= 0) {
      tangents[i] = 0;
    } else {
      const w1 = 2 * dx[i] + dx[i - 1];
      const w2 = dx[i] + 2 * dx[i - 1];
      tangents[i] = (w1 + w2) / (w1 / slopes[i - 1] + w2 / slopes[i]);
    }
  }

  const parts: string[] = [`M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`];
  for (let i = 0; i < n - 1; i += 1) {
    const p0 = pts[i];
    const p1 = pts[i + 1];
    const h = dx[i];
    const c1x = p0.x + h / 3;
    const c1y = p0.y + (tangents[i] * h) / 3;
    const c2x = p1.x - h / 3;
    const c2y = p1.y - (tangents[i + 1] * h) / 3;
    parts.push(
      `C ${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${p1.x.toFixed(1)} ${p1.y.toFixed(1)}`
    );
  }
  return parts.join(" ");
}

export function buildSeriesSegments(
  timestamps: number[],
  values: number[],
  xForTs: (ts: number) => number,
  yForVal: (v: number) => number,
  gapThresholdSec: number
): SeriesPathSegments {
  const groups: PlotPoint[][] = [];
  let current: PlotPoint[] = [];
  let prevTs: number | null = null;

  for (let i = 0; i < timestamps.length; i += 1) {
    const ts = timestamps[i];
    const val = values[i];
    if (!Number.isFinite(ts) || val === undefined || !Number.isFinite(val)) {
      if (current.length > 0) {
        groups.push(current);
        current = [];
      }
      prevTs = null;
      continue;
    }
    if (prevTs !== null && ts - prevTs > gapThresholdSec && current.length > 0) {
      groups.push(current);
      current = [];
    }
    current.push({ x: xForTs(ts), y: yForVal(val) });
    prevTs = ts;
  }
  if (current.length > 0) {
    groups.push(current);
  }

  const baseY = (CHART_PAD_TOP + CHART_PLOT_H).toFixed(1);
  const linePaths: string[] = [];
  const areaPaths: string[] = [];
  const isolatedPoints: PlotPoint[] = [];

  for (const grp of groups) {
    if (grp.length === 1) {
      isolatedPoints.push(grp[0]);
      continue;
    }
    const linePath = buildMonotoneSegmentPath(grp);
    linePaths.push(linePath);
    const firstX = grp[0].x.toFixed(1);
    const lastX = grp[grp.length - 1].x.toFixed(1);
    areaPaths.push(`${linePath} L ${lastX} ${baseY} L ${firstX} ${baseY} Z`);
  }

  return { linePaths, areaPaths, isolatedPoints };
}

export function findNearestIndex(
  timestamps: number[],
  xForTs: (ts: number) => number,
  targetX: number
): number | null {
  if (timestamps.length === 0) {
    return null;
  }
  let bestIdx = 0;
  let bestDist = Math.abs(xForTs(timestamps[0]) - targetX);
  for (let i = 1; i < timestamps.length; i += 1) {
    const dist = Math.abs(xForTs(timestamps[i]) - targetX);
    if (dist < bestDist) {
      bestDist = dist;
      bestIdx = i;
    }
  }
  return bestIdx;
}

export function computeSeriesStats(series: ChartSeries[]): {
  latestPrimary: number | null;
  peak: number | null;
  avg: number | null;
} {
  const primaryFinite = (series[0]?.values ?? []).filter((v) => Number.isFinite(v));
  const latestPrimary =
    primaryFinite.length > 0 ? primaryFinite[primaryFinite.length - 1] : null;
  const allVals = series.flatMap((s) => s.values.filter((v) => Number.isFinite(v)));
  if (allVals.length === 0) {
    return { latestPrimary: null, peak: null, avg: null };
  }
  const peak = Math.max(...allVals);
  const sum = primaryFinite.reduce((acc, v) => acc + v, 0);
  const avg = primaryFinite.length > 0 ? sum / primaryFinite.length : null;
  return { latestPrimary, peak, avg };
}
