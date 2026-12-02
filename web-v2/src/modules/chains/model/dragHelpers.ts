import type { ChainHopKind, NodeDTO } from '@/api/types';
import type { ChainDraft, ChainHopDraft, PuzzleDragPayload } from './chainDraft';
import { MAX_CHAIN_HOPS, getNodeCoreType } from './chainDraft';

export const PUZZLE_MIME = 'application/x-waygate-puzzle';

export function computeSlotReorderTarget(fromIdx: number, slotIdx: number, totalHops: number): number | null {
  if (fromIdx < 0 || fromIdx >= totalHops) return null;
  if (slotIdx === fromIdx || slotIdx === fromIdx + 1) return null;
  const target = slotIdx > fromIdx ? slotIdx - 1 : slotIdx;
  if (target < 0 || target >= totalHops || target === fromIdx) return null;
  return target;
}

export function validateCatalogInsert(
  kind: ChainHopKind,
  id: number,
  targetIdx: number,
  draft: ChainDraft,
): string | null {
  if (draft.hops.length >= MAX_CHAIN_HOPS) {
    return `Maximum ${MAX_CHAIN_HOPS} hops reached.`;
  }
  if (kind === 'gateway') {
    if (targetIdx === 0) return 'Hop 0 must be a managed node.';
    if (draft.hops.some((h) => h.kind === 'gateway' && h.gatewayId === id)) {
      return 'Gateway is already used in this chain.';
    }
    if (draft.egressMode === 'gateway' && draft.gatewayId === id) {
      return 'Gateway is already selected as chain egress.';
    }
    return null;
  }
  if (draft.hops.some((h) => h.kind === 'node' && h.nodeId === id)) {
    return 'Node is already used in this chain.';
  }
  return null;
}

export function parseDragPayload(
  getData: ((type: string) => string) | undefined,
  fallback: PuzzleDragPayload | null,
): PuzzleDragPayload | null {
  try {
    const raw = getData?.(PUZZLE_MIME);
    if (raw) {
      return JSON.parse(raw) as PuzzleDragPayload;
    }
    const plain = getData?.('text/plain')?.trim();
    if (plain && /^\d+$/.test(plain)) {
      return { source: 'track', index: Number(plain) };
    }
  } catch {
    // Ignore malformed drag payload and fall back to active ref
  }
  return fallback;
}

export function buildCatalogInsertedHop(params: {
  kind: ChainHopKind;
  id: number;
  seq: number;
  targetIdx: number;
  draft: ChainDraft;
  nodesById: ReadonlyMap<number, NodeDTO>;
}): { hop: ChainHopDraft; preferIpv6: boolean } {
  const { kind, id, seq, targetIdx, draft, nodesById } = params;
  const prevHop = targetIdx > 0 ? draft.hops[targetIdx - 1] : undefined;
  const prevNode =
    prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
  const insertedNode = kind === 'node' ? nodesById.get(id) : undefined;
  const preferIpv6 =
    kind === 'node' &&
    prevNode !== undefined &&
    getNodeCoreType(prevNode) === 'haproxy' &&
    Boolean((prevNode.public_ipv6 ?? '').trim()) &&
    Boolean((insertedNode?.public_ipv6 ?? '').trim());

  const hop: ChainHopDraft =
    kind === 'gateway'
      ? {
          clientKey: `cat-gw-${seq}-${id}`,
          kind: 'gateway',
          nodeId: null,
          gatewayId: id,
          transitFamily: 'auto',
          transitUuid: '',
        }
      : {
          clientKey: `cat-node-${seq}-${id}`,
          kind: 'node',
          nodeId: id,
          gatewayId: null,
          transitFamily: preferIpv6 ? 'ipv6' : 'ipv4',
          transitUuid: '',
        };

  return { hop, preferIpv6 };
}
