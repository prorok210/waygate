import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { buildNodeTelemetrySeries } from '../model/nodeTelemetry';

function makePoint(overrides: Partial<Schemas['MetricPointDTO']> = {}): Schemas['MetricPointDTO'] {
  return {
    ts: 1700000000,
    cpu_pct: 20,
    mem_used_bytes: 512 * 1024 ** 2,
    mem_total_bytes: 2 * 1024 ** 3,
    net_rx_bps: 125_000,
    net_tx_bps: 250_000,
    disk_used_pct: 31.2,
    load1: 0.42,
    xray_up_ratio: 1,
    active_users: 14,
    ...overrides,
  };
}

describe('buildNodeTelemetrySeries', () => {
  it('sorts points by ts and emits real bytes for RAM and bits/sec for Network', () => {
    const bundle = buildNodeTelemetrySeries([
      makePoint({ ts: 1700000120, mem_used_bytes: 1024 ** 3, net_rx_bps: 1_000_000, net_tx_bps: 2_000_000 }),
      makePoint({ ts: 1700000000 }),
    ]);

    expect(bundle.cpu.map((p) => p.ts)).toEqual([1700000000, 1700000120]);
    expect(bundle.memory).toEqual([
      { ts: 1700000000, primary: 512 * 1024 ** 2, total: 2 * 1024 ** 3 },
      { ts: 1700000120, primary: 1024 ** 3, total: 2 * 1024 ** 3 },
    ]);
    expect(bundle.network).toEqual([
      { ts: 1700000000, primary: 1_000_000, secondary: 2_000_000 },
      { ts: 1700000120, primary: 8_000_000, secondary: 16_000_000 },
    ]);
    expect(bundle.disk[0]).toEqual({ ts: 1700000000, primary: 31.2 });
    expect(bundle.activeUsers[0]).toEqual({ ts: 1700000000, primary: 14 });
    expect(bundle.load1[0]).toEqual({ ts: 1700000000, primary: 0.42 });
  });
});
