import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { summarizeClusterIPStatus } from './ipUtils';

function makeCheck(overrides: Partial<Schemas['IPCheckDTO']>): Schemas['IPCheckDTO'] {
  return {
    id: 1,
    node_id: 1,
    node_name: 'core-de-02',
    family: 'ipv4',
    ip: '192.0.2.10',
    port: 443,
    ok: true,
    rtt_ms: 14,
    detail: 'ok',
    checked_at: '2026-12-02T14:00:00Z',
    ...overrides,
  };
}

describe('ipUtils', () => {
  it('summarizes latest checks deduplicated per node + family and highlights failing nodes', () => {
    const checks: Schemas['IPCheckDTO'][] = [
      // Stale failing check on node 1 ipv4 — superseded by newer passing check id=2
      makeCheck({
        id: 1,
        node_id: 1,
        node_name: 'core-de-02',
        family: 'ipv4',
        ok: false,
        checked_at: '2026-12-02T10:00:00Z',
      }),
      makeCheck({
        id: 2,
        node_id: 1,
        node_name: 'core-de-02',
        family: 'ipv4',
        ok: true,
        checked_at: '2026-12-02T15:00:00Z',
      }),
      // Passing ipv6 on node 1
      makeCheck({
        id: 3,
        node_id: 1,
        node_name: 'core-de-02',
        family: 'ipv6',
        ok: true,
        ip: '2001:db8::10',
        checked_at: '2026-12-02T15:00:00Z',
      }),
      // Node 3 failing on both ipv4 and ipv6
      makeCheck({
        id: 4,
        node_id: 3,
        node_name: 'exit-us-03',
        family: 'ipv4',
        ok: false,
        ip: '203.0.113.77',
        checked_at: '2026-12-02T15:05:00Z',
      }),
      makeCheck({
        id: 5,
        node_id: 3,
        node_name: 'exit-us-03',
        family: 'ipv6',
        ok: false,
        ip: '2001:db8::77',
        checked_at: '2026-12-02T15:06:00Z',
      }),
    ];

    const summary = summarizeClusterIPStatus(checks);
    expect(summary.totalLatestChecks).toBe(4);
    expect(summary.passingLatestChecks).toBe(2);
    expect(summary.failingLatestChecks).toBe(2);
    expect(summary.healthPct).toBe(50);

    expect(summary.failingNodes).toEqual([
      {
        nodeId: 3,
        nodeName: 'exit-us-03',
        failingFamilies: ['ipv4', 'ipv6'],
        latestFailedAt: '2026-12-02T15:06:00Z',
      },
    ]);

    expect(summary.nodeSummaryById.get(1)?.hasFailure).toBe(false);
    expect(summary.nodeSummaryById.get(3)?.hasFailure).toBe(true);
  });
});
