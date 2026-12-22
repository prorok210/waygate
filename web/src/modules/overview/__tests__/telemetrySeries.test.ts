import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  aggregateClusterTimeseries,
  extractOverviewTelemetrySeries,
  formatOverviewMetricValue,
} from '../index';

function makePoint(overrides: Partial<Schemas['MetricPointDTO']> = {}): Schemas['MetricPointDTO'] {
  return {
    ts: 1733072400,
    cpu_pct: 20,
    mem_used_bytes: 1_000_000_000,
    mem_total_bytes: 4_000_000_000,
    net_rx_bps: 10_000_000,
    net_tx_bps: 5_000_000,
    disk_used_pct: 30,
    load1: 0.4,
    xray_up_ratio: 1,
    active_users: 10,
    ...overrides,
  };
}

describe('aggregateClusterTimeseries', () => {
  it('returns an empty array for empty inputs', () => {
    expect(aggregateClusterTimeseries([])).toEqual([]);
    expect(aggregateClusterTimeseries([[], []])).toEqual([]);
  });

  it('aligns points by ts, sums throughput/users/memory, averages cpu/disk/load/xray_up, and sorts ascending', () => {
    const node1: Schemas['MetricPointDTO'][] = [
      makePoint({
        ts: 1733073000,
        net_rx_bps: 20_000_000,
        net_tx_bps: 10_000_000,
        active_users: 12,
        mem_used_bytes: 1_000_000_000,
        mem_total_bytes: 4_000_000_000,
        cpu_pct: 20,
        disk_used_pct: 30,
        load1: 0.4,
        xray_up_ratio: 1,
      }),
      makePoint({
        ts: 1733072400,
        net_rx_bps: 5_000_000,
        net_tx_bps: 2_000_000,
        active_users: 4,
        mem_used_bytes: 500_000_000,
        mem_total_bytes: 2_000_000_000,
        cpu_pct: 15,
        disk_used_pct: 25,
        load1: 0.2,
        xray_up_ratio: 1,
      }),
    ];

    const node2: Schemas['MetricPointDTO'][] = [
      makePoint({
        ts: 1733073000,
        net_rx_bps: 30_000_000,
        net_tx_bps: 15_000_000,
        active_users: 18,
        mem_used_bytes: 3_000_000_000,
        mem_total_bytes: 4_000_000_000,
        cpu_pct: 40,
        disk_used_pct: 50,
        load1: 0.8,
        xray_up_ratio: 0.5,
      }),
      makePoint({
        ts: 1733073600,
        net_rx_bps: 12_000_000,
        net_tx_bps: 8_000_000,
        active_users: 7,
        mem_used_bytes: 2_000_000_000,
        mem_total_bytes: 4_000_000_000,
        cpu_pct: 36,
        disk_used_pct: 52,
        load1: 0.6,
        xray_up_ratio: 1,
      }),
    ];

    const aggregated = aggregateClusterTimeseries([node1, node2]);
    expect(aggregated.map((p) => p.ts)).toEqual([1733072400, 1733073000, 1733073600]);

    // Bucket 1733072400: only node1 reported
    expect(aggregated[0]).toEqual({
      ts: 1733072400,
      net_rx_bps: 5_000_000,
      net_tx_bps: 2_000_000,
      active_users: 4,
      mem_used_bytes: 500_000_000,
      mem_total_bytes: 2_000_000_000,
      cpu_pct: 15,
      disk_used_pct: 25,
      load1: 0.2,
      xray_up_ratio: 1,
    });

    // Bucket 1733073000: both node1 and node2 reported
    expect(aggregated[1]).toEqual({
      ts: 1733073000,
      net_rx_bps: 50_000_000,
      net_tx_bps: 25_000_000,
      active_users: 30,
      mem_used_bytes: 4_000_000_000,
      mem_total_bytes: 8_000_000_000,
      cpu_pct: 30,
      disk_used_pct: 40,
      load1: 0.6000000000000001,
      xray_up_ratio: 0.75,
    });

    // Bucket 1733073600: only node2 reported
    expect(aggregated[2]).toEqual({
      ts: 1733073600,
      net_rx_bps: 12_000_000,
      net_tx_bps: 8_000_000,
      active_users: 7,
      mem_used_bytes: 2_000_000_000,
      mem_total_bytes: 4_000_000_000,
      cpu_pct: 36,
      disk_used_pct: 52,
      load1: 0.6,
      xray_up_ratio: 1,
    });

    // Verify downstream extraction outputs auto-scaled bps for throughput, real bytes + capacity for RAM, and pure % for CPU
    const throughput = extractOverviewTelemetrySeries(aggregated, 'throughput');
    expect(throughput.unit).toBe('bps');
    expect(throughput.points[1]).toEqual({
      ts: 1733073000,
      primary: 400_000_000,
      secondary: 200_000_000,
    });

    const ram = extractOverviewTelemetrySeries(aggregated, 'ram');
    expect(ram.unit).toBe('bytes');
    expect(ram.hasSecondary).toBe(false);
    expect(ram.points[1]).toEqual({
      ts: 1733073000,
      primary: 4_000_000_000,
      secondary: null,
      total: 8_000_000_000,
    });

    const cpu = extractOverviewTelemetrySeries(aggregated, 'cpu');
    expect(cpu.unit).toBe('%');
    expect(cpu.hasSecondary).toBe(false);
    expect(cpu.points[1]).toEqual({ ts: 1733073000, primary: 30, secondary: null });
  });

  it('merges staggered per-node timestamps into aligned range buckets without double-counting intra-bucket samples', () => {
    const node1: Schemas['MetricPointDTO'][] = [
      makePoint({ ts: 1733072408, net_rx_bps: 10_000_000, mem_used_bytes: 1_000_000_000, active_users: 5 }),
      makePoint({ ts: 1733072442, net_rx_bps: 20_000_000, mem_used_bytes: 2_000_000_000, active_users: 7 }),
    ];
    const node2: Schemas['MetricPointDTO'][] = [
      makePoint({ ts: 1733072451, net_rx_bps: 5_000_000, mem_used_bytes: 1_000_000_000, active_users: 3 }),
    ];

    const merged = aggregateClusterTimeseries([node1, node2], '1h');
    expect(merged).toHaveLength(1);
    expect(merged[0]!.ts).toBe(1733072400);
    expect(merged[0]!.net_rx_bps).toBe(20_000_000);
    expect(merged[0]!.mem_used_bytes).toBe(2_500_000_000);
    expect(merged[0]!.active_users).toBe(10);

    const merged6h = aggregateClusterTimeseries(
      [[makePoint({ ts: 1733072410 })], [makePoint({ ts: 1733072680 })]],
      '6h',
    );
    expect(merged6h).toHaveLength(1);
    expect(merged6h[0]!.ts).toBe(1733072400);
  });

  it('formats overview metrics in real units (Kbps/Mbps/Gbps, MiB/GiB, %, users)', () => {
    expect(formatOverviewMetricValue(400_000, 'throughput')).toBe('400.0 Kbps');
    expect(formatOverviewMetricValue(148_200_000, 'throughput')).toBe('148.2 Mbps');
    expect(formatOverviewMetricValue(1_500_000_000, 'throughput')).toBe('1.50 Gbps');
    expect(formatOverviewMetricValue(512 * 1024 ** 2, 'ram')).toBe('512 MiB');
    expect(formatOverviewMetricValue(2.5 * 1024 ** 3, 'ram')).toBe('2.5 GiB');
    expect(formatOverviewMetricValue(28.4, 'cpu')).toBe('28.4%');
    expect(formatOverviewMetricValue(14, 'users', 'польз.')).toBe('14 польз.');
  });

  it('skips non-finite timestamps and clamps negative/NaN fields safely', () => {
    const res = aggregateClusterTimeseries([
      [
        makePoint({ ts: Number.NaN }),
        makePoint({
          ts: 1733072400,
          net_rx_bps: -100,
          net_tx_bps: Number.NaN,
          active_users: -5,
          cpu_pct: Number.NaN,
          disk_used_pct: 120,
        }),
      ],
      [
        makePoint({
          ts: 1733072400,
          net_rx_bps: 1_000_000,
          net_tx_bps: 500_000,
          active_users: 9,
          cpu_pct: 44,
          disk_used_pct: 60,
        }),
      ],
    ]);

    expect(res).toHaveLength(1);
    expect(res[0]).toMatchObject({
      ts: 1733072400,
      net_rx_bps: 1_000_000,
      net_tx_bps: 500_000,
      active_users: 9,
      cpu_pct: 44,
      disk_used_pct: 80,
    });
  });
});
