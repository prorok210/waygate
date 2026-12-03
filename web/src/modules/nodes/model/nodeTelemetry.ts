import type { MetricPointDTO, NodeLatestMetricsDTO } from '@/api/types';

export interface NodeTelemetryPoint {
  ts: number;
  primary: number;
  secondary?: number | null;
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
  const cpu: NodeTelemetryPoint[] = [];
  const memory: NodeTelemetryPoint[] = [];
  const network: NodeTelemetryPoint[] = [];
  const disk: NodeTelemetryPoint[] = [];
  const activeUsers: NodeTelemetryPoint[] = [];
  const load1: NodeTelemetryPoint[] = [];

  for (const p of points) {
    cpu.push({ ts: p.ts, primary: p.cpu_pct });
    memory.push({
      ts: p.ts,
      primary: p.mem_total_bytes > 0 ? (p.mem_used_bytes / p.mem_total_bytes) * 100 : 0,
    });
    network.push({
      ts: p.ts,
      primary: (p.net_rx_bps * 8) / 1_000_000,
      secondary: (p.net_tx_bps * 8) / 1_000_000,
    });
    disk.push({ ts: p.ts, primary: p.disk_used_pct });
    activeUsers.push({ ts: p.ts, primary: p.active_users });
    load1.push({ ts: p.ts, primary: p.load1 });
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
