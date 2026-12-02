import type { MetricPointDTO } from '@/api/types';

export type TelemetryMetricKey = 'throughput' | 'cpu' | 'ram' | 'users';

export interface OverviewChartPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
}

export interface OverviewChartSeries {
  metric: TelemetryMetricKey;
  unit: string;
  yAxisMax?: number;
  points: OverviewChartPoint[];
  hasSecondary: boolean;
}

function safeNonNegative(value: number): number {
  return Number.isFinite(value) && value > 0 ? value : 0;
}

function safePercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

function computeMemPct(used: number, total: number): number | null {
  if (!Number.isFinite(used) || !Number.isFinite(total) || total <= 0) {
    return null;
  }
  const raw = (used / total) * 100;
  return Number.isFinite(raw) ? Math.max(0, Math.min(100, raw)) : null;
}

interface ClusterBucketAcc {
  ts: number;
  netRxBps: number;
  netTxBps: number;
  activeUsers: number;
  memUsedBytes: number;
  memTotalBytes: number;
  cpuSum: number;
  cpuCount: number;
  diskSum: number;
  diskCount: number;
  load1Sum: number;
  load1Count: number;
  xrayUpSum: number;
  xrayUpCount: number;
}

export function aggregateClusterTimeseries(
  perNodeSeries: readonly (readonly MetricPointDTO[])[],
): MetricPointDTO[] {
  const buckets = new Map<number, ClusterBucketAcc>();

  for (const series of perNodeSeries) {
    for (const pt of series) {
      if (!Number.isFinite(pt.ts)) continue;
      let acc = buckets.get(pt.ts);
      if (!acc) {
        acc = {
          ts: pt.ts,
          netRxBps: 0,
          netTxBps: 0,
          activeUsers: 0,
          memUsedBytes: 0,
          memTotalBytes: 0,
          cpuSum: 0,
          cpuCount: 0,
          diskSum: 0,
          diskCount: 0,
          load1Sum: 0,
          load1Count: 0,
          xrayUpSum: 0,
          xrayUpCount: 0,
        };
        buckets.set(pt.ts, acc);
      }

      acc.netRxBps += safeNonNegative(pt.net_rx_bps);
      acc.netTxBps += safeNonNegative(pt.net_tx_bps);
      acc.activeUsers += safeNonNegative(pt.active_users);
      acc.memUsedBytes += safeNonNegative(pt.mem_used_bytes);
      acc.memTotalBytes += safeNonNegative(pt.mem_total_bytes);

      if (Number.isFinite(pt.cpu_pct)) {
        acc.cpuSum += safePercent(pt.cpu_pct);
        acc.cpuCount += 1;
      }
      if (Number.isFinite(pt.disk_used_pct)) {
        acc.diskSum += safePercent(pt.disk_used_pct);
        acc.diskCount += 1;
      }
      if (Number.isFinite(pt.load1)) {
        acc.load1Sum += safeNonNegative(pt.load1);
        acc.load1Count += 1;
      }
      if (Number.isFinite(pt.xray_up_ratio)) {
        acc.xrayUpSum += Math.max(0, Math.min(1, pt.xray_up_ratio));
        acc.xrayUpCount += 1;
      }
    }
  }

  return [...buckets.values()]
    .sort((a, b) => a.ts - b.ts)
    .map((acc) => ({
      ts: acc.ts,
      net_rx_bps: acc.netRxBps,
      net_tx_bps: acc.netTxBps,
      active_users: acc.activeUsers,
      mem_used_bytes: acc.memUsedBytes,
      mem_total_bytes: acc.memTotalBytes,
      cpu_pct: acc.cpuCount > 0 ? acc.cpuSum / acc.cpuCount : 0,
      disk_used_pct: acc.diskCount > 0 ? acc.diskSum / acc.diskCount : 0,
      load1: acc.load1Count > 0 ? acc.load1Sum / acc.load1Count : 0,
      xray_up_ratio: acc.xrayUpCount > 0 ? acc.xrayUpSum / acc.xrayUpCount : 0,
    }));
}

export function extractOverviewTelemetrySeries(
  rawPoints: readonly MetricPointDTO[],
  metric: TelemetryMetricKey,
): OverviewChartSeries {
  const points: OverviewChartPoint[] = [];
  let hasSecondary = false;

  for (const pt of rawPoints) {
    if (!Number.isFinite(pt.ts)) continue;

    if (metric === 'throughput') {
      const rxMbps = (safeNonNegative(pt.net_rx_bps) * 8) / 1_000_000;
      const txMbps = (safeNonNegative(pt.net_tx_bps) * 8) / 1_000_000;
      points.push({ ts: pt.ts, primary: rxMbps, secondary: txMbps });
      hasSecondary = true;
    } else if (metric === 'cpu') {
      const cpu = safePercent(pt.cpu_pct);
      const memPct = computeMemPct(pt.mem_used_bytes, pt.mem_total_bytes);
      if (memPct !== null) {
        hasSecondary = true;
      }
      points.push({ ts: pt.ts, primary: cpu, secondary: memPct ?? 0 });
    } else if (metric === 'ram') {
      const memPct = computeMemPct(pt.mem_used_bytes, pt.mem_total_bytes) ?? 0;
      const diskPct = safePercent(pt.disk_used_pct);
      points.push({ ts: pt.ts, primary: memPct, secondary: diskPct });
      hasSecondary = true;
    } else {
      const users = safeNonNegative(pt.active_users);
      points.push({ ts: pt.ts, primary: users, secondary: null });
    }
  }

  if (metric === 'throughput') {
    return { metric, unit: 'Mbps', points, hasSecondary };
  }
  if (metric === 'cpu' || metric === 'ram') {
    return { metric, unit: '%', yAxisMax: 100, points, hasSecondary };
  }
  return { metric, unit: 'users', points, hasSecondary: false };
}

export function formatOverviewMetricValue(
  value: number,
  metric: TelemetryMetricKey,
  usersUnit = 'users',
): string {
  const safe = Number.isFinite(value) ? value : 0;
  if (metric === 'throughput') return `${safe.toFixed(1)} Mbps`;
  if (metric === 'cpu' || metric === 'ram') return `${safe.toFixed(1)}%`;
  return `${Math.round(safe)} ${usersUnit}`;
}
