import type { Schemas } from '@/api/types';
import type { ChainDraft, ChainHopDraft, GraphValidationIssue } from './chainDraft';
import { getNodeCoreType } from './chainDraft';
import { resolveTerminatingHopIdx } from './haproxyValidation';
import { validateFallbackTransitEndpoint, validateHopFallbackTransitInbound } from './fallbackTransitInbound';
import {
  getNodeTransitInbounds,
  resolveNodeTransitInbound,
  synthesizePrimaryTransitInbound,
} from './transitInboundDescriptors';

export { getNodeTransitInbounds, resolveNodeTransitInbound, synthesizePrimaryTransitInbound };

const SINGBOX_TO_XRAY_PRIORITY: Readonly<Record<string, number>> = {
  grpc: 0,
  ws: 1,
  vision: 2,
};

export function getSingboxToXrayTransitPriority(transport: string): number | null {
  const prio = SINGBOX_TO_XRAY_PRIORITY[transport.trim().toLowerCase()];
  return prio === undefined ? null : prio;
}

export function isCompatibleSingboxToXrayTransport(transport: string): boolean {
  return getSingboxToXrayTransitPriority(transport) !== null;
}

export function isCompatibleSingboxToXrayTransit(
  desc: Pick<Schemas['TransitInboundDescriptor'], 'protocol' | 'transport'>,
): boolean {
  const proto = desc.protocol.trim().toLowerCase();
  if (proto !== '' && proto !== 'vless') return false;
  return isCompatibleSingboxToXrayTransport(desc.transport);
}

export function isAnytlsTransit(
  desc: Pick<Schemas['TransitInboundDescriptor'], 'protocol'> | null | undefined,
): boolean {
  return Boolean(desc && desc.protocol.trim().toLowerCase() === 'anytls');
}

export interface EffectiveTransitInboundResult {
  descriptor: Schemas['TransitInboundDescriptor'] | null;
  isAutoMode: boolean;
  isAutoFallback: boolean;
  hasCompatibleTransit: boolean;
}

export function selectBestCompatibleTransitInbound(
  targetNode: Schemas['NodeDTO'] | null | undefined,
): Schemas['TransitInboundDescriptor'] | null {
  const list = getNodeTransitInbounds(targetNode);
  let best: Schemas['TransitInboundDescriptor'] | null = null;
  let bestPrio = Number.POSITIVE_INFINITY;
  for (const item of list) {
    if (!item.enabled) continue;
    const prio = getSingboxToXrayTransitPriority(item.transport);
    if (prio === null || !isCompatibleSingboxToXrayTransit(item)) continue;
    if (best === null || prio < bestPrio || (prio === bestPrio && item.tag < best.tag)) {
      best = item;
      bestPrio = prio;
    }
  }
  return best;
}

export function resolveEffectiveNodeTransitInbound(params: {
  prevNode?: Schemas['NodeDTO'] | null;
  targetNode: Schemas['NodeDTO'] | null | undefined;
  transitFamily?: Schemas['ChainHopTransitFamily'];
  tag?: string | null;
}): EffectiveTransitInboundResult {
  const { prevNode, targetNode, transitFamily, tag } = params;
  const trimmed = (tag ?? '').trim();
  if (trimmed !== '') {
    const explicit = resolveNodeTransitInbound(targetNode, trimmed);
    return {
      descriptor: explicit,
      isAutoMode: false,
      isAutoFallback: false,
      hasCompatibleTransit: Boolean(
        explicit?.enabled &&
        (getNodeCoreType(prevNode) === 'xray' &&
        getNodeCoreType(targetNode) === 'singbox' &&
        transitFamily !== 'wg0'
          ? !isAnytlsTransit(explicit)
          : getNodeCoreType(prevNode) !== 'singbox' ||
            getNodeCoreType(targetNode) !== 'xray' ||
            transitFamily === 'wg0' ||
            isCompatibleSingboxToXrayTransit(explicit)),
      ),
    };
  }
  const primary = resolveNodeTransitInbound(targetNode, '');
  const isCrossCore =
    Boolean(prevNode) &&
    getNodeCoreType(prevNode) === 'singbox' &&
    getNodeCoreType(targetNode) === 'xray' &&
    transitFamily !== 'wg0';
  if (!isCrossCore) {
    return {
      descriptor: primary,
      isAutoMode: true,
      isAutoFallback: false,
      hasCompatibleTransit: Boolean(primary?.enabled),
    };
  }
  if (primary?.enabled && isCompatibleSingboxToXrayTransport(primary.transport)) {
    return {
      descriptor: primary,
      isAutoMode: true,
      isAutoFallback: false,
      hasCompatibleTransit: true,
    };
  }
  const best = selectBestCompatibleTransitInbound(targetNode);
  if (best) {
    return {
      descriptor: best,
      isAutoMode: true,
      isAutoFallback: !best.is_default,
      hasCompatibleTransit: true,
    };
  }
  return {
    descriptor: primary,
    isAutoMode: true,
    isAutoFallback: false,
    hasCompatibleTransit: false,
  };
}

export function findFirstCompatibleTransitInboundTag(
  prevNode: Schemas['NodeDTO'] | null | undefined,
  targetNode: Schemas['NodeDTO'] | null | undefined,
): string | null {
  if (!prevNode || !targetNode) return null;
  if (getNodeCoreType(prevNode) !== 'singbox' || getNodeCoreType(targetNode) !== 'xray') return null;
  const resolved = resolveEffectiveNodeTransitInbound({
    prevNode,
    targetNode,
    transitFamily: 'ipv4',
    tag: '',
  });
  return resolved.isAutoFallback && resolved.descriptor ? resolved.descriptor.tag : null;
}

export interface AutoSelectedTransitInbound {
  hopIndex: number;
  tag: string;
  transport: string;
}

function isActiveSingboxToXrayEdge(
  hops: readonly ChainHopDraft[],
  idx: number,
  termIdx: number,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): boolean {
  if (idx <= 0 || termIdx < 0 || idx <= termIdx) return false;
  const hop = hops[idx];
  const prevHop = hops[idx - 1];
  if (!hop || !prevHop || hop.kind !== 'node' || prevHop.kind !== 'node') return false;
  if (hop.nodeId === null || prevHop.nodeId === null) return false;
  if (hop.transitFamily === 'wg0') return false;
  const prevNode = nodesById.get(prevHop.nodeId);
  const targetNode = nodesById.get(hop.nodeId);
  return getNodeCoreType(prevNode) === 'singbox' && getNodeCoreType(targetNode) === 'xray';
}

export function autoSelectCompatibleTransitInbounds(
  prevHops: readonly ChainHopDraft[],
  nextHops: ChainHopDraft[],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): { hops: ChainHopDraft[]; autoSelected: AutoSelectedTransitInbound[] } {
  const prevTermIdx = resolveTerminatingHopIdx(prevHops, nodesById);
  const nextTermIdx = resolveTerminatingHopIdx(nextHops, nodesById);

  const prevEdgeByKey = new Map<
    string,
    { prevNodeId: number | null; nodeId: number | null; active: boolean }
  >();
  prevHops.forEach((hop, idx) => {
    const prevHop = idx > 0 ? prevHops[idx - 1] : undefined;
    prevEdgeByKey.set(hop.clientKey, {
      prevNodeId: prevHop?.kind === 'node' ? prevHop.nodeId : null,
      nodeId: hop.kind === 'node' ? hop.nodeId : null,
      active: isActiveSingboxToXrayEdge(prevHops, idx, prevTermIdx, nodesById),
    });
  });

  const autoSelected: AutoSelectedTransitInbound[] = [];
  let changed = false;

  const updated = nextHops.map((hop, idx) => {
    if (hop.transitInboundTag.trim() !== '') return hop;
    if (!isActiveSingboxToXrayEdge(nextHops, idx, nextTermIdx, nodesById)) return hop;

    const prevHop = nextHops[idx - 1]!;
    const prevState = prevEdgeByKey.get(hop.clientKey);
    const edgeJustBecameActive =
      !prevState ||
      !prevState.active ||
      prevState.prevNodeId !== prevHop.nodeId ||
      prevState.nodeId !== hop.nodeId;
    if (!edgeJustBecameActive) return hop;

    const prevNode = nodesById.get(prevHop.nodeId!);
    const targetNode = nodesById.get(hop.nodeId!);
    const autoTag = findFirstCompatibleTransitInboundTag(prevNode, targetNode);
    if (!autoTag) return hop;

    const autoDesc = resolveNodeTransitInbound(targetNode, autoTag);
    changed = true;
    autoSelected.push({
      hopIndex: idx,
      tag: autoTag,
      transport: autoDesc?.transport ?? '',
    });
    return { ...hop, transitInboundTag: autoTag };
  });

  return { hops: changed ? updated : nextHops, autoSelected };
}

export function sanitizeHopTransitInboundTags(
  hops: ChainHopDraft[],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): ChainHopDraft[] {
  const termIdx = resolveTerminatingHopIdx(hops, nodesById);
  let changed = false;
  const next = hops.map((hop, idx) => {
    if (hop.transitInboundTag.trim() === '' && hop.fallbackTransitInboundTag.trim() === '') return hop;
    const mustClear =
      idx === 0 || (termIdx >= 0 && idx <= termIdx) || hop.kind === 'gateway' || hop.transitFamily === 'wg0';
    if (!mustClear) return hop;
    changed = true;
    return { ...hop, transitInboundTag: '', fallbackTransitInboundTag: '' };
  });
  return changed ? next : hops;
}

export function validateHopTransitInbounds(params: {
  draft: ChainDraft;
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  terminatingHopIdx: number;
  issues: GraphValidationIssue[];
}): void {
  const { draft, nodesById, terminatingHopIdx, issues } = params;
  for (let i = 0; i < draft.hops.length; i += 1) {
    const hop = draft.hops[i];
    if (!hop) continue;
    const tag = hop.transitInboundTag.trim();

    if (hop.kind === 'gateway') {
      if (tag !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Gateway hop must not specify a transit inbound tag.`,
        });
      }
      if (hop.fallbackTransitInboundTag.trim() !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Gateway hop must not specify a backup transit inbound tag.`,
        });
      }
      continue;
    }
    if (hop.nodeId === null) continue;
    const node = nodesById.get(hop.nodeId);
    if (!node) continue;

    if (i === 0 && tag !== '') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop 0 (${node.name}): Entry hop must not specify a transit inbound tag.`,
      });
      continue;
    }
    if (i === 0) {
      if (hop.fallbackTransitInboundTag.trim() !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop 0 (${node.name}): Entry hop must not specify a backup transit inbound tag.`,
        });
      }
      continue;
    }
    if (hop.transitFamily === 'wg0') {
      if (tag !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Transit inbound tag must be empty when transit family is wg0.`,
        });
      }
      if (hop.fallbackTransitInboundTag.trim() !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Backup transit inbound tag must be empty when transit family is wg0.`,
        });
      }
      continue;
    }
    if (terminatingHopIdx !== -1 && i <= terminatingHopIdx) {
      if (tag !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Transit inbound tag is only valid after client termination.`,
        });
      }
      if (hop.fallbackTransitInboundTag.trim() !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Backup transit inbound tag is only valid after client termination.`,
        });
      }
      continue;
    }

    const prevHop = draft.hops[i - 1];
    const prevNode =
      prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
    const effective = resolveEffectiveNodeTransitInbound({
      prevNode,
      targetNode: node,
      transitFamily: hop.transitFamily,
      tag,
    });
    const selected = effective.descriptor;
    if (tag !== '' && !selected) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Transit inbound "${tag}" does not exist on ${node.name}.`,
      });
    } else if (selected && !selected.enabled) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Transit inbound "${selected.tag}" is disabled on ${node.name}.`,
      });
    } else if (
      prevNode &&
      getNodeCoreType(prevNode) === 'xray' &&
      getNodeCoreType(node) === 'singbox' &&
      isAnytlsTransit(selected)
    ) {
      const scope = selected?.tag ? `transit inbound "${selected.tag}"` : 'primary transit inbound';
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Xray (${prevNode.name}) → sing-box (${node.name}) cannot use AnyTLS ${scope}. AnyTLS transit is supported only on sing-box → sing-box edges.`,
      });
    } else if (
      prevNode &&
      getNodeCoreType(prevNode) === 'singbox' &&
      getNodeCoreType(node) === 'xray' &&
      selected &&
      !isCompatibleSingboxToXrayTransit(selected)
    ) {
      const compat = getNodeTransitInbounds(node).filter(
        (t) => t.enabled && isCompatibleSingboxToXrayTransit(t),
      );
      const scope = selected.tag ? `transit inbound "${selected.tag}"` : 'primary transit inbound';
      const hint =
        compat.length > 0
          ? `Select a compatible transit inbound (${compat.map((c) => c.tag || 'primary').join(', ')}), or switch transit to wg0.`
          : `Add a vision, ws, or grpc transit inbound on ${node.name}, or switch transit to wg0.`;
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): sing-box (${prevNode.name}) → Xray (${node.name}) cannot use ${scope} (${selected.transport}). ${hint}`,
      });
    }
    validateHopFallbackTransitInbound({
      hopIndex: i,
      hop,
      node,
      prevNode,
      terminatingHopIdx,
      primaryDescriptor: selected,
      resolveTransitInbound: resolveNodeTransitInbound,
      isCompatibleSingboxToXray: isCompatibleSingboxToXrayTransport,
      issues,
    });
    validateFallbackTransitEndpoint({
      draft,
      hopIndex: i,
      hop,
      node,
      resolveTransitInbound: resolveNodeTransitInbound,
      issues,
    });
  }
}
