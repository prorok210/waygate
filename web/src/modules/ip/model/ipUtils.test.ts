import { describe, expect, it } from 'vitest';
import type { IPCheckDTO, IPRotationDTO } from '@/api/types';
import { buildRotationStepStates, findActiveRotation, summarizeClusterIPStatus } from './ipUtils';

function makeCheck(overrides: Partial<IPCheckDTO>): IPCheckDTO {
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

function makeRotation(overrides: Partial<IPRotationDTO>): IPRotationDTO {
  return {
    id: 10,
    node_id: 3,
    node_name: 'exit-us-03',
    provider_id: null,
    state: 'planned',
    old_ipv4: '203.0.113.77',
    new_ipv4: '203.0.113.88',
    old_ipv6: '',
    new_ipv6: '',
    error: '',
    plan: null,
    rollback: null,
    created_at: '2026-12-02T14:00:00Z',
    updated_at: '2026-12-02T14:30:00Z',
    ...overrides,
  };
}

describe('ipUtils', () => {
  it('summarizes latest checks deduplicated per node + family and highlights failing nodes and active rotations', () => {
    const checks: IPCheckDTO[] = [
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

    const rotations: IPRotationDTO[] = [
      makeRotation({ id: 11, node_id: 1, node_name: 'core-de-02', state: 'completed' }),
      makeRotation({ id: 14, node_id: 3, node_name: 'exit-us-03', state: 'verifying' }),
    ];

    const summary = summarizeClusterIPStatus(checks, rotations);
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

    expect(summary.activeRotations.map((r) => r.id)).toEqual([14]);
    expect(summary.nodeSummaryById.get(1)?.hasFailure).toBe(false);
    expect(summary.nodeSummaryById.get(1)?.activeRotation).toBeNull();
    expect(summary.nodeSummaryById.get(3)?.hasFailure).toBe(true);
    expect(summary.nodeSummaryById.get(3)?.activeRotation?.id).toBe(14);
  });

  it('finds newest active non-terminal rotation and computes step states', () => {
    const rotations: IPRotationDTO[] = [
      makeRotation({ id: 1, state: 'completed', updated_at: '2026-12-02T16:00:00Z' }),
      makeRotation({ id: 2, state: 'planned', updated_at: '2026-12-02T14:00:00Z' }),
      makeRotation({ id: 3, state: 'verifying', updated_at: '2026-12-02T15:00:00Z' }),
    ];
    expect(findActiveRotation(rotations)?.id).toBe(3);
    expect(findActiveRotation([rotations[0]!])).toBeNull();

    expect(buildRotationStepStates('verifying').find((s) => s.number === 4)?.status).toBe('current');
    expect(buildRotationStepStates('failed').find((s) => s.number === 4)?.status).toBe('failed');
  });
});
