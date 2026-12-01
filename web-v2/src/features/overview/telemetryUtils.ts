import type { MetricPointDTO } from '../../api/types';

export type TelemetryMetricKey = 'throughput' | 'cpu' | 'ram' | 'users';

export interface FormattedBitsPerSec {
  value: string;
  unit: 'bps' | 'Kbps' | 'Mbps' | 'Gbps';
  numericMbps: number;
  formatted: string;
}

export interface ExtractedMetricSeries {
  metric: TelemetryMetricKey;
  unit: string;
  primaryLabel: string;
  secondaryLabel: string | null;
  primaryValues: number[];
  secondaryValues: number[] | null;
  timestamps: number[];
  xrayRatios: number[];
}

export interface SeriesStats {
  min: number;
  max: number;
  avg: number;
  latest: number;
  peakIndex: number;
  peakWindowStartIdx: number;
  peakWindowEndIdx: number;
  deltaVsBaselinePct: number;
}

export interface SvgPointCoord {
  x: number;
  y: number;
}

export function formatBitsPerSec(bps: number): FormattedBitsPerSec {
  if (!Number.isFinite(bps) || bps <= 0) {
    return { value: '0.0', unit: 'Mbps', numericMbps: 0, formatted: '0.0 Mbps' };
  }

  const numericMbps = bps / 1_000_000;

  if (bps < 1_000) {
    const val = `${Math.round(bps)}`;
    return { value: val, unit: 'bps', numericMbps, formatted: `${val} bps` };
  }

  if (bps < 1_000_000) {
    const val = (bps / 1_000).toFixed(1);
    return { value: val, unit: 'Kbps', numericMbps, formatted: `${val} Kbps` };
  }

  if (bps < 1_000_000_000) {
    const val = (bps / 1_000_000).toFixed(1);
    return { value: val, unit: 'Mbps', numericMbps, formatted: `${val} Mbps` };
  }

  const val = (bps / 1_000_000_000).toFixed(2);
  return { value: val, unit: 'Gbps', numericMbps, formatted: `${val} Gbps` };
}

const GIB = 1024 * 1024 * 1024;

export function formatBytesGiB(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0.0 GiB';
  const gib = bytes / GIB;
  if (gib >= 100) return `${Math.round(gib)} GiB`;
  return `${gib.toFixed(1)} GiB`;
}

export function formatUtcTime(tsSecOrIso: number | string, includeSeconds = false): string {
  let date: Date;
  if (typeof tsSecOrIso === 'number') {
    if (!Number.isFinite(tsSecOrIso)) return '--:-- UTC';
    const ms = tsSecOrIso < 1_000_000_000_000 ? tsSecOrIso * 1000 : tsSecOrIso;
    date = new Date(ms);
  } else {
    date = new Date(tsSecOrIso);
  }

  if (Number.isNaN(date.getTime())) {
    return '--:-- UTC';
  }

  const hh = String(date.getUTCHours()).padStart(2, '0');
  const mm = String(date.getUTCMinutes()).padStart(2, '0');
  if (!includeSeconds) {
    return `${hh}:${mm} UTC`;
  }
  const ss = String(date.getUTCSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss} UTC`;
}

export function extractMetricSeries(
  points: MetricPointDTO[],
  metric: TelemetryMetricKey,
): ExtractedMetricSeries {
  const timestamps: number[] = [];
  const xrayRatios: number[] = [];
  const primaryValues: number[] = [];
  const secondaryValues: number[] = [];
  let hasSecondary = false;

  for (const pt of points) {
    timestamps.push(pt.ts);
    xrayRatios.push(Number.isFinite(pt.xray_up_ratio) ? Math.max(0, Math.min(1, pt.xray_up_ratio)) : 0);

    if (metric === 'throughput') {
      const rx = Number.isFinite(pt.net_rx_bps) ? Math.max(0, pt.net_rx_bps) / 1_000_000 : 0;
      const tx = Number.isFinite(pt.net_tx_bps) ? Math.max(0, pt.net_tx_bps) / 1_000_000 : 0;
      primaryValues.push(rx);
      secondaryValues.push(tx);
      hasSecondary = true;
    } else if (metric === 'cpu') {
      const cpu = Number.isFinite(pt.cpu_pct) ? Math.max(0, Math.min(100, pt.cpu_pct)) : 0;
      primaryValues.push(cpu);
      if (
        Number.isFinite(pt.mem_used_bytes) &&
        Number.isFinite(pt.mem_total_bytes) &&
        pt.mem_total_bytes > 0
      ) {
        const rawMemPct = (pt.mem_used_bytes / pt.mem_total_bytes) * 100;
        const memPct = Number.isFinite(rawMemPct) ? Math.max(0, Math.min(100, rawMemPct)) : 0;
        secondaryValues.push(memPct);
        hasSecondary = true;
      } else {
        secondaryValues.push(0);
      }
    } else if (metric === 'ram') {
      const rawMemPct =
        Number.isFinite(pt.mem_used_bytes) && Number.isFinite(pt.mem_total_bytes) && pt.mem_total_bytes > 0
          ? (pt.mem_used_bytes / pt.mem_total_bytes) * 100
          : 0;
      const memPct = Number.isFinite(rawMemPct) ? Math.max(0, Math.min(100, rawMemPct)) : 0;
      const diskPct = Number.isFinite(pt.disk_used_pct) ? Math.max(0, Math.min(100, pt.disk_used_pct)) : 0;
      primaryValues.push(memPct);
      secondaryValues.push(diskPct);
      hasSecondary = true;
    } else {
      const users = Number.isFinite(pt.active_users) ? Math.max(0, pt.active_users) : 0;
      primaryValues.push(users);
    }
  }

  if (metric === 'throughput') {
    return {
      metric,
      unit: 'Mbps',
      primaryLabel: 'RX / Primary',
      secondaryLabel: 'TX (dashed)',
      primaryValues,
      secondaryValues: hasSecondary ? secondaryValues : null,
      timestamps,
      xrayRatios,
    };
  }

  if (metric === 'cpu') {
    return {
      metric,
      unit: '%',
      primaryLabel: 'CPU %',
      secondaryLabel: hasSecondary ? 'RAM %' : null,
      primaryValues,
      secondaryValues: hasSecondary ? secondaryValues : null,
      timestamps,
      xrayRatios,
    };
  }

  if (metric === 'ram') {
    return {
      metric,
      unit: '%',
      primaryLabel: 'RAM %',
      secondaryLabel: 'Disk %',
      primaryValues,
      secondaryValues: hasSecondary ? secondaryValues : null,
      timestamps,
      xrayRatios,
    };
  }

  return {
    metric,
    unit: 'users',
    primaryLabel: 'Active Users',
    secondaryLabel: null,
    primaryValues,
    secondaryValues: null,
    timestamps,
    xrayRatios,
  };
}

export function formatMetricValue(value: number, metric: TelemetryMetricKey): string {
  const safe = Number.isFinite(value) ? value : 0;
  if (metric === 'throughput') return `${safe.toFixed(1)} Mbps`;
  if (metric === 'cpu' || metric === 'ram') return `${safe.toFixed(1)}%`;
  return `${Math.round(safe)} users`;
}

export function computeSeriesStats(values: number[]): SeriesStats | null {
  const n = values.length;
  if (n === 0) return null;

  let min = Number.POSITIVE_INFINITY;
  let max = Number.NEGATIVE_INFINITY;
  let sum = 0;
  let peakIndex = 0;

  for (let i = 0; i < n; i += 1) {
    const raw = values[i] ?? 0;
    const val = Number.isFinite(raw) ? raw : 0;
    if (val < min) min = val;
    if (val > max) {
      max = val;
      peakIndex = i;
    }
    sum += val;
  }

  const avg = sum / n;
  const rawLatest = values[n - 1] ?? 0;
  const latest = Number.isFinite(rawLatest) ? rawLatest : 0;
  const deltaVsBaselinePct = avg > 0 ? ((latest - avg) / avg) * 100 : 0;

  let peakWindowStartIdx = 0;
  let peakWindowEndIdx = 0;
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
    deltaVsBaselinePct,
  };
}

function clampY(y: number, minY: number, maxY: number): number {
  return Math.max(minY, Math.min(maxY, y));
}

export function buildSmoothSvgPath(
  coords: SvgPointCoord[],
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

  // Fritsch-Carlson monotone cubic spline tangents (no overshoot past bounds)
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
