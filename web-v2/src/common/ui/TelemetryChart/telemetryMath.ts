export type TelemetryRange = '1h' | '6h' | '24h' | '7d';

export interface TelemetrySeriesPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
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

export interface SvgPointCoord {
  x: number;
  y: number;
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

function clampY(y: number, minY: number, maxY: number): number {
  return Math.max(minY, Math.min(maxY, y));
}

export function buildSmoothSvgPath(
  coords: readonly SvgPointCoord[],
  baselineY: number,
  minY = 0,
): { linePath: string; areaPath: string } {
  const n = coords.length;
  if (n === 0) {
    return { linePath: '', areaPath: '' };
  }

  const first = coords[0];
  if (!first) {
    return { linePath: '', areaPath: '' };
  }

  if (n === 1) {
    const x = first.x.toFixed(1);
    const y = clampY(first.y, minY, baselineY).toFixed(1);
    return {
      linePath: `M${x},${y}`,
      areaPath: '',
    };
  }

  const clamped = coords.map((pt) => ({
    x: pt.x,
    y: clampY(pt.y, minY, baselineY),
  }));

  const deltas: number[] = [];
  const dxArr: number[] = [];
  for (let i = 0; i < n - 1; i += 1) {
    const cur = clamped[i];
    const nxt = clamped[i + 1];
    if (!cur || !nxt) continue;
    const dx = Math.max(1e-3, nxt.x - cur.x);
    dxArr.push(dx);
    deltas.push((nxt.y - cur.y) / dx);
  }

  const tangents = new Array<number>(n).fill(0);
  tangents[0] = deltas[0] ?? 0;
  tangents[n - 1] = deltas[deltas.length - 1] ?? 0;

  for (let i = 1; i < n - 1; i += 1) {
    const d0 = deltas[i - 1] ?? 0;
    const d1 = deltas[i] ?? 0;
    if (d0 * d1 <= 0) {
      tangents[i] = 0;
    } else {
      const dxPrev = dxArr[i - 1] ?? 1;
      const dxCurr = dxArr[i] ?? 1;
      const w1 = 2 * dxCurr + dxPrev;
      const w2 = dxCurr + 2 * dxPrev;
      tangents[i] = (w1 + w2) / (w1 / d0 + w2 / d1);
    }
  }

  const clampedFirst = clamped[0]!;
  const clampedLast = clamped[n - 1]!;
  let linePath = `M${clampedFirst.x.toFixed(1)},${clampedFirst.y.toFixed(1)}`;
  for (let i = 0; i < n - 1; i += 1) {
    const p0 = clamped[i];
    const p1 = clamped[i + 1];
    const segDx = dxArr[i] ?? 1;
    if (!p0 || !p1) continue;
    const thirdDx = segDx / 3;
    const t0 = tangents[i] ?? 0;
    const t1 = tangents[i + 1] ?? 0;
    const cp1x = p0.x + thirdDx;
    const cp1y = clampY(p0.y + t0 * thirdDx, minY, baselineY);
    const cp2x = p1.x - thirdDx;
    const cp2y = clampY(p1.y - t1 * thirdDx, minY, baselineY);
    linePath += ` C${cp1x.toFixed(1)},${cp1y.toFixed(1)} ${cp2x.toFixed(1)},${cp2y.toFixed(1)} ${p1.x.toFixed(1)},${p1.y.toFixed(1)}`;
  }

  const firstX = clampedFirst.x.toFixed(1);
  const lastX = clampedLast.x.toFixed(1);
  const baseY = baselineY.toFixed(1);
  const areaPath = `${linePath} L${lastX},${baseY} L${firstX},${baseY} Z`;

  return { linePath, areaPath };
}
