import type { ChainHopKind, NodeDTO } from '@/api/types';
import type { ChainDraft, ChainHopDraft, PuzzleDragPayload } from './chainDraft';
import {
  MAX_CHAIN_HOPS,
  getNodeCoreType,
  isDropInvalidForIndex,
  isNodeCoreConfiguredForChain,
} from './chainDraft';
import { findFirstCompatibleTransitInboundTag, resolveNodeTransitInbound } from './transitInboundValidation';

export const CANVAS_DROPZONE_ID = 'canvas-dropzone';
const CATALOG_NODE_PREFIX = 'catalog-node-';
const CATALOG_GATEWAY_PREFIX = 'catalog-gw-';
const DROP_SLOT_PREFIX = 'slot-';

export function makeCatalogNodeDragId(nodeId: number): string {
  return `${CATALOG_NODE_PREFIX}${nodeId}`;
}

export function makeCatalogGatewayDragId(gatewayId: number): string {
  return `${CATALOG_GATEWAY_PREFIX}${gatewayId}`;
}

export function makeDropSlotId(slotIndex: number): string {
  return `${DROP_SLOT_PREFIX}${slotIndex}`;
}

export function parseDropSlotId(id: string): number | null {
  if (!id.startsWith(DROP_SLOT_PREFIX)) return null;
  const parsed = Number.parseInt(id.slice(DROP_SLOT_PREFIX.length), 10);
  return Number.isInteger(parsed) && parsed >= 0 ? parsed : null;
}

export type ChainDragItemData =
  | { source: 'palette'; kind: ChainHopKind; id: number }
  | { source: 'track'; type: 'hop'; hopKey: string; index: number };

export type ChainDropTargetData =
  | { type: 'slot'; slotIndex: number }
  | { type: 'hop'; source: 'track'; hopKey: string; index: number }
  | { type: 'canvas' };

export interface DropHighlight {
  index: number;
  state: 'valid' | 'invalid';
}

export interface ResolvedDropFeedback {
  dropSlot: DropHighlight | null;
  dropCardIdx: DropHighlight | null;
}

export type ResolvedDropAction =
  | { type: 'insert'; kind: ChainHopKind; id: number; insertAt: number }
  | { type: 'reorder'; fromIdx: number; toIdx: number }
  | null;

export interface SortableTransformLike {
  x: number;
  y: number;
  scaleX: number;
  scaleY: number;
}

/**
 * Converts viewport-pixel sortable transform deltas into the unscaled local
 * coordinate system of `canvas-transform-layer` (`transform: scale(canvasScale)`).
 */
export function scaleSortableTransform(
  transform: SortableTransformLike | null,
  canvasScale: number,
): SortableTransformLike | null {
  if (!transform) return null;
  const safeScale = Number.isFinite(canvasScale) && canvasScale > 0 ? canvasScale : 1;
  if (Math.abs(safeScale - 1) < 0.001) {
    return transform;
  }
  return {
    ...transform,
    x: transform.x / safeScale,
    y: transform.y / safeScale,
  };
}

export function computeSlotReorderTarget(fromIdx: number, slotIdx: number, totalHops: number): number | null {
  if (fromIdx < 0 || fromIdx >= totalHops) return null;
  if (slotIdx === fromIdx || slotIdx === fromIdx + 1) return null;
  const target = slotIdx > fromIdx ? slotIdx - 1 : slotIdx;
  if (target < 0 || target >= totalHops || target === fromIdx) return null;
  return target;
}

export interface CatalogInsertBlockedReason {
  key:
    | 'chains.catalogInsertMaxHops'
    | 'chains.catalogInsertHop0MustBeNode'
    | 'chains.catalogInsertGatewayUsed'
    | 'chains.catalogInsertGatewayEgress'
    | 'chains.catalogInsertNodeUsed'
    | 'chains.nodeCoreNotConfiguredHint';
  vars?: Record<string, string | number>;
}

export function validateCatalogInsert(
  kind: ChainHopKind,
  id: number,
  targetIdx: number,
  draft: ChainDraft,
  nodesById?: ReadonlyMap<number, NodeDTO>,
): CatalogInsertBlockedReason | null {
  if (draft.hops.length >= MAX_CHAIN_HOPS) {
    return { key: 'chains.catalogInsertMaxHops', vars: { max: MAX_CHAIN_HOPS } };
  }
  if (kind === 'gateway') {
    if (targetIdx === 0) return { key: 'chains.catalogInsertHop0MustBeNode' };
    if (draft.hops.some((h) => h.kind === 'gateway' && h.gatewayId === id)) {
      return { key: 'chains.catalogInsertGatewayUsed' };
    }
    if (draft.egressMode === 'gateway' && draft.gatewayId === id) {
      return { key: 'chains.catalogInsertGatewayEgress' };
    }
    return null;
  }
  const candidateNode = nodesById?.get(id);
  if (candidateNode && !isNodeCoreConfiguredForChain(candidateNode)) {
    return { key: 'chains.nodeCoreNotConfiguredHint' };
  }
  if (draft.hops.some((h) => h.kind === 'node' && h.nodeId === id)) {
    return { key: 'chains.catalogInsertNodeUsed' };
  }
  return null;
}

export function buildCatalogInsertedHop(params: {
  kind: ChainHopKind;
  id: number;
  seq: number;
  targetIdx: number;
  draft: ChainDraft;
  nodesById: ReadonlyMap<number, NodeDTO>;
}): {
  hop: ChainHopDraft;
  preferIpv6: boolean;
  autoSelectedTransitInbound: { tag: string; transport: string } | null;
} {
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
  const autoTag =
    kind === 'node' && targetIdx > 0 ? findFirstCompatibleTransitInboundTag(prevNode, insertedNode) : null;
  const autoDesc = autoTag ? resolveNodeTransitInbound(insertedNode, autoTag) : null;
  const autoSelectedTransitInbound =
    autoTag && autoDesc ? { tag: autoTag, transport: autoDesc.transport } : null;

  const hop: ChainHopDraft =
    kind === 'gateway'
      ? {
          clientKey: `cat-gw-${seq}-${id}`,
          kind: 'gateway',
          nodeId: null,
          gatewayId: id,
          transitFamily: 'auto',
          transitInboundTag: '',
          transitUuid: '',
        }
      : {
          clientKey: `cat-node-${seq}-${id}`,
          kind: 'node',
          nodeId: id,
          gatewayId: null,
          transitFamily: preferIpv6 ? 'ipv6' : 'ipv4',
          transitInboundTag: autoTag ?? '',
          transitUuid: '',
        };

  return { hop, preferIpv6, autoSelectedTransitInbound };
}

function toValidationPayload(activeData: ChainDragItemData, draft: ChainDraft): PuzzleDragPayload | null {
  if (activeData.source === 'palette') {
    return { source: 'palette', kind: activeData.kind, id: activeData.id };
  }
  const fromIdx = draft.hops.findIndex((h) => h.clientKey === activeData.hopKey);
  if (fromIdx < 0) return null;
  return { source: 'track', index: fromIdx };
}

export function resolveDropFeedback(
  activeData: ChainDragItemData | null,
  overId: string | null,
  overData: Partial<ChainDropTargetData> | undefined,
  draft: ChainDraft,
  nodesById: ReadonlyMap<number, NodeDTO>,
): ResolvedDropFeedback {
  const empty: ResolvedDropFeedback = { dropSlot: null, dropCardIdx: null };
  if (!activeData || !overId) return empty;

  const payload = toValidationPayload(activeData, draft);
  if (!payload) return empty;

  const slotIndex =
    overData?.type === 'slot' && typeof overData.slotIndex === 'number'
      ? overData.slotIndex
      : parseDropSlotId(overId);
  if (slotIndex !== null) {
    const invalid = isDropInvalidForIndex(payload, slotIndex, draft, nodesById);
    return { dropSlot: { index: slotIndex, state: invalid ? 'invalid' : 'valid' }, dropCardIdx: null };
  }

  if (overData?.type === 'canvas' || overId === CANVAS_DROPZONE_ID) {
    if (payload.source !== 'palette') return empty;
    const appendIdx = draft.hops.length;
    const invalid = isDropInvalidForIndex(payload, appendIdx, draft, nodesById);
    return { dropSlot: { index: appendIdx, state: invalid ? 'invalid' : 'valid' }, dropCardIdx: null };
  }

  const hopIdx = draft.hops.findIndex((h) => h.clientKey === overId);
  if (hopIdx < 0) return empty;
  if (payload.source === 'track' && payload.index === hopIdx) return empty;

  const invalid = isDropInvalidForIndex(payload, hopIdx, draft, nodesById);
  return { dropSlot: null, dropCardIdx: { index: hopIdx, state: invalid ? 'invalid' : 'valid' } };
}

export function resolveDropAction(
  activeData: ChainDragItemData | null,
  overId: string | null,
  overData: Partial<ChainDropTargetData> | undefined,
  draft: ChainDraft,
): ResolvedDropAction {
  if (!activeData || !overId) return null;

  const slotIndex =
    overData?.type === 'slot' && typeof overData.slotIndex === 'number'
      ? overData.slotIndex
      : parseDropSlotId(overId);
  if (slotIndex !== null) {
    if (activeData.source === 'palette') {
      return { type: 'insert', kind: activeData.kind, id: activeData.id, insertAt: slotIndex };
    }
    const fromIdx = draft.hops.findIndex((h) => h.clientKey === activeData.hopKey);
    const toIdx = computeSlotReorderTarget(fromIdx, slotIndex, draft.hops.length);
    return toIdx !== null ? { type: 'reorder', fromIdx, toIdx } : null;
  }

  if (overData?.type === 'canvas' || overId === CANVAS_DROPZONE_ID) {
    if (activeData.source !== 'palette') return null;
    return { type: 'insert', kind: activeData.kind, id: activeData.id, insertAt: draft.hops.length };
  }

  const hopIdx = draft.hops.findIndex((h) => h.clientKey === overId);
  if (hopIdx < 0) return null;

  if (activeData.source === 'palette') {
    return { type: 'insert', kind: activeData.kind, id: activeData.id, insertAt: hopIdx };
  }

  const fromIdx = draft.hops.findIndex((h) => h.clientKey === activeData.hopKey);
  if (fromIdx < 0 || fromIdx === hopIdx) return null;
  return { type: 'reorder', fromIdx, toIdx: hopIdx };
}
