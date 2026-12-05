import type { MetricPointDTO, NodeLatestMetricsDTO } from '@/api/types';
import {
  formatBitsPerSec,
  formatBytes,
  formatBytesParts,
  formatSignedUnitDelta,
  formatThroughputBitsPerSec,
  type FormattedBitsPerSec,
  type FormattedBytesParts,
} from '@/common/format';
import { clampPercent, finiteOrNull, safeNonNegative } from '@/common/numbers';
import {
  resolveTelemetryAxisScale,
  type TelemetryAxisScale,
  type TelemetryPoint,
} from '@/common/telemetryScale';

export type NodeTelemetryPoint = TelemetryPoint;

export interface NodeTelemetrySeriesBundle {
  cpu: NodeTelemetryPoint[];
  memory: NodeTelemetryPoint[];
  network: NodeTelemetryPoint[];
  disk: NodeTelemetryPoint[];
  activeUsers: NodeTelemetryPoint[];
  load1: NodeTelemetryPoint[];
}

export function buildNodeTelemetrySeries(points: readonly MetricPointDTO[]): NodeTelemetrySeriesBundle {
  const sorted = [...points].filter((p) => Number.isFinite(p.ts)).sort((a, b) => a.ts - b.ts);
  const cpu: NodeTelemetryPoint[] = [];
  const memory: NodeTelemetryPoint[] = [];
  const network: NodeTelemetryPoint[] = [];
  const disk: NodeTelemetryPoint[] = [];
  const activeUsers: NodeTelemetryPoint[] = [];
  const load1: NodeTelemetryPoint[] = [];

  for (const p of sorted) {
    cpu.push({ ts: p.ts, primary: clampPercent(p.cpu_pct) });
    memory.push({
      ts: p.ts,
      primary: safeNonNegative(p.mem_used_bytes),
      total: p.mem_total_bytes > 0 && Number.isFinite(p.mem_total_bytes) ? p.mem_total_bytes : null,
    });
    network.push({
      ts: p.ts,
      primary: safeNonNegative(p.net_rx_bps) * 8,
      secondary: safeNonNegative(p.net_tx_bps) * 8,
    });
    disk.push({
      ts: p.ts,
      primary: clampPercent(p.disk_used_pct),
    });
    activeUsers.push({ ts: p.ts, primary: safeNonNegative(p.active_users) });
    load1.push({ ts: p.ts, primary: safeNonNegative(p.load1) });
  }

  return { cpu, memory, network, disk, activeUsers, load1 };
}

export type DiskHealthLevel = 'none' | 'healthy' | 'elevated' | 'critical';

export function classifyDiskUsage(metrics: NodeLatestMetricsDTO | null | undefined): {
  value: string;
  level: DiskHealthLevel;
  tone: 'default' | 'ok' | 'warn' | 'crit';
} {
  if (!metrics || !Number.isFinite(metrics.disk_used_pct)) {
    return { value: '—', level: 'none', tone: 'default' };
  }
  const pct = metrics.disk_used_pct;
  const value = `${pct.toFixed(1)}%`;
  if (pct >= 90) {
    return { value, level: 'critical', tone: 'crit' };
  }
  if (pct >= 75) {
    return { value, level: 'elevated', tone: 'warn' };
  }
  return { value, level: 'healthy', tone: 'default' };
}

export interface NodeTelemetryScales {
  cpu: TelemetryAxisScale;
  memory: TelemetryAxisScale;
  network: TelemetryAxisScale;
  disk: TelemetryAxisScale;
  activeUsers: TelemetryAxisScale;
  load1: TelemetryAxisScale;
}

export interface NodeTelemetryViewModel {
  series: NodeTelemetrySeriesBundle;
  scales: NodeTelemetryScales;
  memParts: FormattedBytesParts | null;
  memTotalFormatted: string | null;
  netRxBps: number | null;
  netTxBps: number | null;
  netTotalParts: FormattedBitsPerSec | null;
  netHeadlineDelta: { value: number; formatted: string } | null;
}

export function buildNodeTelemetryViewModel(
  latestMetrics: NodeLatestMetricsDTO | null | undefined,
  points: readonly MetricPointDTO[],
  usersUnit = 'users',
): NodeTelemetryViewModel {
  const series = buildNodeTelemetrySeries(points);

  const scales: NodeTelemetryScales = {
    cpu: resolveTelemetryAxisScale('percent', series.cpu, { fixedYAxisMax: 100 }),
    memory: resolveTelemetryAxisScale('bytes', series.memory, {
      initialMaxTotal: latestMetrics?.mem_total_bytes ?? 0,
    }),
    network: resolveTelemetryAxisScale('throughput', series.network),
    disk: resolveTelemetryAxisScale('percent', series.disk, { fixedYAxisMax: 100 }),
    activeUsers: resolveTelemetryAxisScale('integer', series.activeUsers, { unitLabel: usersUnit }),
    load1: resolveTelemetryAxisScale('decimal', series.load1, { unitLabel: 'load1', decimals: 2 }),
  };

  const memParts = latestMetrics ? formatBytesParts(safeNonNegative(latestMetrics.mem_used_bytes)) : null;
  const memTotalFormatted =
    latestMetrics && Number.isFinite(latestMetrics.mem_total_bytes) && latestMetrics.mem_total_bytes > 0
      ? formatBytes(latestMetrics.mem_total_bytes)
      : null;

  const hasNetworkMetrics =
    Boolean(latestMetrics) &&
    Number.isFinite(latestMetrics?.net_rx_bps) &&
    Number.isFinite(latestMetrics?.net_tx_bps);
  const netRxBps = hasNetworkMetrics ? safeNonNegative(latestMetrics!.net_rx_bps) : 0;
  const netTxBps = hasNetworkMetrics ? safeNonNegative(latestMetrics!.net_tx_bps) : 0;
  const netTotalBitsPerSec = hasNetworkMetrics ? (netRxBps + netTxBps) * 8 : null;
  const netTotalParts = netTotalBitsPerSec !== null ? formatBitsPerSec(netTotalBitsPerSec) : null;

  let netTotalSum = 0;
  let netFiniteCount = 0;
  for (const p of series.network) {
    const rx = finiteOrNull(p.primary);
    const tx = finiteOrNull(p.secondary);
    if (rx !== null || tx !== null) {
      netTotalSum += (rx ?? 0) + (tx ?? 0);
      netFiniteCount += 1;
    }
  }
  const netTotalAvg = netFiniteCount > 0 ? netTotalSum / netFiniteCount : null;
  const netHeadlineDelta =
    netTotalBitsPerSec !== null && netTotalAvg !== null
      ? {
          value: netTotalBitsPerSec - netTotalAvg,
          formatted: formatSignedUnitDelta(netTotalBitsPerSec - netTotalAvg, formatThroughputBitsPerSec),
        }
      : null;

  return {
    series,
    scales,
    memParts,
    memTotalFormatted,
    netRxBps: hasNetworkMetrics ? netRxBps : null,
    netTxBps: hasNetworkMetrics ? netTxBps : null,
    netTotalParts,
    netHeadlineDelta,
  };
}
