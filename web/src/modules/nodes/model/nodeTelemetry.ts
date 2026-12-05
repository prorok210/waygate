import type { MetricPointDTO, NodeLatestMetricsDTO } from '@/api/types';
import { clampPercent, safeNonNegative } from '@/common/numbers';

export interface NodeTelemetryPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
  total?: number | null;
}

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
