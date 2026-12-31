import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { formatProbeFailureDiagnostic } from '../model/canvasProbeView';
import { summarizeDegradedProbeError } from '../model/probeStates';

function makeHop(overrides: Partial<Schemas['ChainHopProbeResultDTO']>): Schemas['ChainHopProbeResultDTO'] {
  return {
    hop_order: 1,
    from_kind: 'node',
    from_node_id: 1,
    from_node_name: 'edge-1',
    from_gateway_id: null,
    from_gateway_name: null,
    to_kind: 'node',
    to_node_id: 2,
    to_node_name: 'core-2',
    to_gateway_id: null,
    to_gateway_name: null,
    transit_family: 'ipv4',
    target: '198.51.100.2:8444',
    ok: false,
    rtt_ms: 0,
    ...overrides,
  };
}

describe('formatProbeFailureDiagnostic', () => {
  it('returns "hop N failed" when a failed hop carries no explicit error text (matching backend)', () => {
    const res: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      status: 'failed',
      hops: [makeHop({ hop_order: 2, ok: false, error: '' })],
    };
    expect(formatProbeFailureDiagnostic(res)).toBe('hop 2 failed');
  });

  it('prefixes hop error once without duplicating existing "hop N" prefix', () => {
    const raw: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      status: 'failed',
      hops: [makeHop({ hop_order: 1, ok: false, error: 'handshake timeout' })],
    };
    expect(formatProbeFailureDiagnostic(raw)).toBe('hop 1: handshake timeout');

    const alreadyPrefixed: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      status: 'failed',
      hops: [makeHop({ hop_order: 1, ok: false, error: 'hop 1: handshake timeout' })],
    };
    expect(formatProbeFailureDiagnostic(alreadyPrefixed)).toBe('hop 1: handshake timeout');
  });
});

describe('summarizeDegradedProbeError', () => {
  it('prefers degraded hop diagnostic over chain-level fallback error', () => {
    const res: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: true,
      degraded: true,
      status: 'degraded',
      error: 'chain degraded',
      hops: [
        makeHop({ hop_order: 1, ok: true, degraded: true, status: 'degraded', error: 'fallback active' }),
      ],
    };
    expect(summarizeDegradedProbeError(res)).toBe('fallback active');
  });
});
