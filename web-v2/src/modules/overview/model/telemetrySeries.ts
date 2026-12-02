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
