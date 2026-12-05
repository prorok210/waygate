import { finiteOrNull } from '@/common/numbers';

export type TelemetryRange = '1h' | '6h' | '24h' | '7d';

export interface TelemetrySeriesPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
  total?: number | null;
}

export interface PlotSeriesDatum {
  ts: number;
  primary: number | null;
  secondary: number | null;
  total: number | null;
  isGap: boolean;
  sourceIndex: number | null;
}

export interface BuiltPlotSeries {
  sourcePoints: TelemetrySeriesPoint[];
  plotPoints: PlotSeriesDatum[];
  minTs: number;
  maxTs: number;
  gapThresholdSec: number;
}

export interface InterpolatedTelemetrySample {
  ts: number;
  val: number | null;
  secVal: number | null;
  total: number | null;
  inGap: boolean;
  nearestSourceIndex: number;
  snappedSourceIndex: number | null;
}

export interface SeriesExtent {
  maxVal: number;
  maxTotal: number;
}

export interface SeriesStats {
  min: number;
  max: number;
  avg: number;
  latest: number;
  peakIndex: number;
  peakWindowStartIdx: number;
  peakWindowEndIdx: number;
  deltaVsAvgPct: number;
}

function toDateFromUnix(tsSec: number): Date | null {
  if (!Number.isFinite(tsSec)) return null;
  const ms = tsSec < 1_000_000_000_000 ? tsSec * 1000 : tsSec;
  const d = new Date(ms);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function formatChartAxisTimestamp(tsSec: number, range: TelemetryRange = '1h'): string {
  const d = toDateFromUnix(tsSec);
  if (!d) return '--:--';
  const hh = String(d.getUTCHours()).padStart(2, '0');
  const mm = String(d.getUTCMinutes()).padStart(2, '0');
  if (range === '24h' || range === '7d') {
    const mon = String(d.getUTCMonth() + 1).padStart(2, '0');
    const day = String(d.getUTCDate()).padStart(2, '0');
    return `${mon}-${day} ${hh}:${mm}`;
  }
  return `${hh}:${mm}`;
}

export function formatChartTooltipTimestamp(tsSec: number, range: TelemetryRange = '1h'): string {
  const label = formatChartAxisTimestamp(tsSec, range);
  return label === '--:--' ? '--:-- UTC' : `${label} UTC`;
}

export function selectXAxisTickIndices(length: number, maxTicks = 4): number[] {
  if (length <= 0) return [];
  if (length === 1) return [0];
  if (length <= maxTicks) return Array.from({ length }, (_, idx) => idx);
  const steps = Math.max(2, maxTicks) - 1;
  const indices: number[] = [];
  for (let i = 0; i <= steps; i += 1) {
    const idx = i === steps ? length - 1 : Math.floor(((length - 1) * i) / steps);
    if (indices[indices.length - 1] !== idx) {
      indices.push(idx);
    }
  }
  return indices;
}

export function selectXAxisTickTimestamps(minTs: number, maxTs: number, maxTicks = 4): number[] {
  if (!Number.isFinite(minTs) || !Number.isFinite(maxTs)) return [];
  if (maxTs <= minTs) return [minTs];
  const steps = Math.max(2, maxTicks) - 1;
  const ticks: number[] = [];
  for (let i = 0; i <= steps; i += 1) {
    const tick = i === steps ? maxTs : Math.round(minTs + ((maxTs - minTs) * i) / steps);
    if (ticks[ticks.length - 1] !== tick) {
      ticks.push(tick);
    }
  }
  return ticks;
}

export function niceIntegerMax(maxVal: number): number {
  if (!Number.isFinite(maxVal) || maxVal <= 0) return 2;
  const target = Math.ceil(maxVal * 1.15);
  const minEven = Math.max(2, target % 2 === 0 ? target : target + 1);
  if (minEven <= 10) return minEven;
  const mag = 10 ** Math.floor(Math.log10(minEven));
  const steps = [1, 1.2, 1.4, 1.6, 2, 2.5, 3, 4, 5, 6, 8, 10];
  for (const step of steps) {
    const candidate = Math.round(step * mag);
    if (candidate >= minEven && candidate % 2 === 0) {
      return candidate;
    }
  }
  return minEven;
}

export function niceDecimalMax(maxVal: number): number {
  if (!Number.isFinite(maxVal) || maxVal <= 0) return 1;
  const padded = maxVal * 1.15;
  const mag = 10 ** Math.floor(Math.log10(padded));
  const norm = padded / mag;
  const steps = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10];
  for (const step of steps) {
    if (norm <= step + 1e-9) {
      return Number((step * mag).toPrecision(6));
    }
  }
  return Number((10 * mag).toPrecision(6));
}

export function niceBinaryBytesMax(maxVal: number, totalBytes?: number | null): number {
  const safeTotal =
    totalBytes !== null && totalBytes !== undefined && Number.isFinite(totalBytes) ? totalBytes : 0;
  const safeMax = Number.isFinite(maxVal) && maxVal > 0 ? maxVal : 0;
  if (safeTotal > 0 && (safeMax === 0 || safeMax >= safeTotal * 0.12)) {
    return Math.max(safeTotal, safeMax);
  }
  if (safeMax <= 0) return 1024 ** 2;
  const padded = safeMax * 1.15;
  const exp = Math.floor(Math.log(padded) / Math.log(1024));
  const base = 1024 ** Math.max(0, exp);
  const norm = padded / base;
  const steps = [1, 1.5, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 256, 512, 768, 1024];
  for (const step of steps) {
    if (norm <= step + 1e-9) {
      return Math.round(step * base);
    }
  }
  return Math.round(1024 * base);
}

export function measureSeriesExtent(
  points: readonly TelemetrySeriesPoint[],
  initialMaxTotal = 0,
): SeriesExtent {
  let maxVal = 0;
  let maxTotal = Number.isFinite(initialMaxTotal) && initialMaxTotal > 0 ? initialMaxTotal : 0;
  for (const pt of points) {
    const p = finiteOrNull(pt.primary);
    if (p !== null && p > maxVal) maxVal = p;
    const s = finiteOrNull(pt.secondary);
    if (s !== null && s > maxVal) maxVal = s;
    const total = finiteOrNull(pt.total);
    if (total !== null && total > maxTotal) maxTotal = total;
  }
  return { maxVal, maxTotal };
}

export function buildPlotSeries(points: readonly TelemetrySeriesPoint[]): BuiltPlotSeries {
  const byTs = new Map<number, TelemetrySeriesPoint>();
  for (const pt of points) {
    if (!Number.isFinite(pt.ts)) continue;
    byTs.set(pt.ts, {
      ts: pt.ts,
      primary: pt.primary,
      secondary: pt.secondary ?? null,
      total: pt.total ?? null,
    });
  }

  const sourcePoints = [...byTs.values()].sort((a, b) => a.ts - b.ts);
  if (sourcePoints.length === 0) {
    return {
      sourcePoints: [],
      plotPoints: [],
      minTs: 0,
      maxTs: 0,
      gapThresholdSec: Number.POSITIVE_INFINITY,
    };
  }

  const positiveDeltas: number[] = [];
  for (let i = 1; i < sourcePoints.length; i += 1) {
    const dt = sourcePoints[i]!.ts - sourcePoints[i - 1]!.ts;
    if (dt > 0) positiveDeltas.push(dt);
  }
  positiveDeltas.sort((a, b) => a - b);
  // Lower middle handles 3-point gap series (e.g. [60, 600]) where length is even.
  const medianDt =
    positiveDeltas.length >= 2 ? positiveDeltas[Math.floor((positiveDeltas.length - 1) / 2)]! : 0;
  const gapThresholdSec = medianDt > 0 ? medianDt * 2.5 : Number.POSITIVE_INFINITY;

  const plotPoints: PlotSeriesDatum[] = [];
  for (let i = 0; i < sourcePoints.length; i += 1) {
    const curr = sourcePoints[i]!;
    if (i > 0) {
      const prev = sourcePoints[i - 1]!;
      const dt = curr.ts - prev.ts;
      if (dt > gapThresholdSec) {
        plotPoints.push({
          ts: Math.round((prev.ts + curr.ts) / 2),
          primary: null,
          secondary: null,
          total: null,
          isGap: true,
          sourceIndex: null,
        });
      }
    }
    plotPoints.push({
      ts: curr.ts,
      primary: finiteOrNull(curr.primary),
      secondary: finiteOrNull(curr.secondary),
      total: finiteOrNull(curr.total),
      isGap: false,
      sourceIndex: i,
    });
  }

  return {
    sourcePoints,
    plotPoints,
    minTs: sourcePoints[0]!.ts,
    maxTs: sourcePoints[sourcePoints.length - 1]!.ts,
    gapThresholdSec,
  };
}

export { interpolateSeriesAtTs } from './telemetryInterpolation';

export function computeSeriesStats(values: readonly number[]): SeriesStats | null {
  const n = values.length;
  if (n === 0) return null;

  let min = Number.POSITIVE_INFINITY;
  let max = Number.NEGATIVE_INFINITY;
  let sum = 0;
  let finiteCount = 0;
  let peakIndex = -1;
  let latest = 0;

  for (let i = 0; i < n; i += 1) {
    const val = values[i];
    if (val === undefined || !Number.isFinite(val)) continue;
    finiteCount += 1;
    sum += val;
    latest = val;
    if (val < min) min = val;
    if (val > max) {
      max = val;
      peakIndex = i;
    }
  }

  if (finiteCount === 0 || peakIndex === -1) {
    return null;
  }

  const avg = sum / finiteCount;
  const deltaVsAvgPct = avg > 0 ? ((latest - avg) / avg) * 100 : 0;

  let peakWindowStartIdx = peakIndex;
  let peakWindowEndIdx = peakIndex;
  if (n >= 2) {
    const halfSpan = Math.max(1, Math.floor(n * 0.14));
    peakWindowStartIdx = Math.max(0, peakIndex - halfSpan);
    peakWindowEndIdx = Math.min(n - 1, peakIndex + halfSpan);
    if (peakWindowEndIdx === peakWindowStartIdx) {
      if (peakWindowEndIdx < n - 1) {
        peakWindowEndIdx += 1;
      } else {
        peakWindowStartIdx = Math.max(0, peakWindowStartIdx - 1);
      }
    }
  }

  return {
    min,
    max,
    avg,
    latest,
    peakIndex,
    peakWindowStartIdx,
    peakWindowEndIdx,
    deltaVsAvgPct,
  };
}
