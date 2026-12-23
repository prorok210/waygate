import { formatBytes, formatBytesAxisTick, formatPercentAxisTick, formatThroughputAxisTick } from './format';
import { finiteOrNull } from './numbers';

export interface TelemetryPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
  total?: number | null;
}

export interface SeriesExtent {
  maxVal: number;
  maxTotal: number;
}

export type TelemetryAxisKind = 'throughput' | 'bytes' | 'percent' | 'integer' | 'decimal';

export interface TelemetryAxisScale {
  yAxisMax: number;
  formatAxisTick: (value: number) => string;
  formatTotal?: (total: number) => string;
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

export function measureSeriesExtent(points: readonly TelemetryPoint[], initialMaxTotal = 0): SeriesExtent {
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

export function resolveTelemetryAxisScale(
  kind: TelemetryAxisKind,
  points: readonly TelemetryPoint[],
  options?: {
    initialMaxTotal?: number;
    fixedYAxisMax?: number;
    unitLabel?: string;
    decimals?: number;
    lang?: 'en' | 'ru';
  },
): TelemetryAxisScale {
  if (kind === 'percent') {
    return {
      yAxisMax: options?.fixedYAxisMax ?? 100,
      formatAxisTick: formatPercentAxisTick,
    };
  }

  const { maxVal, maxTotal } = measureSeriesExtent(points, options?.initialMaxTotal ?? 0);

  if (kind === 'throughput') {
    // Sub-Kbps ticks format as integer bps, so enforce an even >= 2 ceiling to prevent [1, 0.5, 0] -> "1 bps / 1 bps / 0".
    const yAxisMax = maxVal < 1_000 ? niceIntegerMax(maxVal) : niceDecimalMax(maxVal);
    return {
      yAxisMax,
      formatAxisTick: (v) => formatThroughputAxisTick(v, yAxisMax),
    };
  }
  if (kind === 'bytes') {
    const yAxisMax = niceBinaryBytesMax(maxVal, maxTotal);
    const lang = options?.lang ?? 'en';
    return {
      yAxisMax,
      formatAxisTick: (v) => formatBytesAxisTick(v, yAxisMax, lang),
      formatTotal: (v) => formatBytes(v, lang),
    };
  }
  const unitSuffix = options?.unitLabel ? ` ${options.unitLabel}` : '';
  if (kind === 'integer') {
    const yAxisMax = niceIntegerMax(maxVal);
    return {
      yAxisMax,
      formatAxisTick: (v) => (v === 0 ? '0' : `${Math.round(v)}${unitSuffix}`),
    };
  }
  const decimals = options?.decimals ?? 2;
  const yAxisMax = niceDecimalMax(maxVal);
  return {
    yAxisMax,
    formatAxisTick: (v) => (v === 0 ? '0' : `${v.toFixed(decimals)}${unitSuffix}`),
  };
}
