import type { Schemas } from '@/api/types';
import type { ChainDraft, ChainHopDraft, HopTargetOption } from './chainDraft';
import {
  formatNodeCoreLabel,
  getNodeCoreType,
  isClientTerminatingCore,
  isNodeCoreConfiguredForChain,
} from './chainDraft';

export interface HopNodeOptionLabels {
  unconfiguredCoreReason?: string;
}

export function getHopNodeOptions(
  hopIndex: number,
  draft: ChainDraft,
  nodes: Schemas['NodeDTO'][],
  labels?: HopNodeOptionLabels,
): HopTargetOption<Schemas['NodeDTO']>[] {
  const nodesById = new Map(nodes.map((n) => [n.id, n]));
  const usedElsewhere = new Map<number, number>();
  draft.hops.forEach((h, idx) => {
    if (idx !== hopIndex && h.kind === 'node' && h.nodeId !== null) {
      usedElsewhere.set(h.nodeId, idx);
    }
  });

  const firstOtherTermIdx = draft.hops.findIndex((h, idx) => {
    if (idx === hopIndex || h.kind !== 'node' || h.nodeId === null) return false;
    const otherNode = nodesById.get(h.nodeId);
    return isNodeCoreConfiguredForChain(otherNode) && isClientTerminatingCore(getNodeCoreType(otherNode));
  });
  const firstOtherTermHop = firstOtherTermIdx !== -1 ? draft.hops[firstOtherTermIdx] : undefined;
  const firstOtherTermNode =
    firstOtherTermHop && firstOtherTermHop.nodeId !== null
      ? nodesById.get(firstOtherTermHop.nodeId)
      : undefined;
  const firstOtherTermLabel = formatNodeCoreLabel(getNodeCoreType(firstOtherTermNode));

  const nextHop = hopIndex + 1 < draft.hops.length ? draft.hops[hopIndex + 1] : undefined;
  const isLastHop = hopIndex === draft.hops.length - 1;

  return nodes.map((node) => {
    if (!isNodeCoreConfiguredForChain(node)) {
      return {
        item: node,
        disabled: true,
        reason: labels?.unconfiguredCoreReason ?? 'Configure a core on this node first',
      };
    }
    const dupIdx = usedElsewhere.get(node.id);
    if (dupIdx !== undefined) {
      return { item: node, disabled: true, reason: `Already used at Hop ${dupIdx}` };
    }
    if (draft.enabled && !node.enabled) {
      return { item: node, disabled: true, reason: 'Disabled — enable node before adding to enabled chain' };
    }
    if (draft.egressMode !== 'blackhole' && getNodeCoreType(node) === 'haproxy') {
      if (isLastHop) {
        return { item: node, disabled: true, reason: 'HAProxy cannot be last hop' };
      }
      if (firstOtherTermIdx !== -1 && hopIndex > firstOtherTermIdx) {
        return {
          item: node,
          disabled: true,
          reason: `HAProxy cannot follow terminating ${firstOtherTermLabel} Hop ${firstOtherTermIdx}`,
        };
      }
      if (nextHop?.kind === 'gateway') {
        return { item: node, disabled: true, reason: 'HAProxy cannot precede gateway hop' };
      }
    }
    return { item: node, disabled: false };
  });
}

export function getHopGatewayOptions(
  hopIndex: number,
  draft: ChainDraft,
  gateways: Schemas['GatewayDTO'][],
): HopTargetOption<Schemas['GatewayDTO']>[] {
  const usedElsewhere = new Map<number, number>();
  draft.hops.forEach((h, idx) => {
    if (idx !== hopIndex && h.kind === 'gateway' && h.gatewayId !== null) {
      usedElsewhere.set(h.gatewayId, idx);
    }
  });

  return gateways.map((gw) => {
    const dupIdx = usedElsewhere.get(gw.id);
    if (dupIdx !== undefined) {
      return { item: gw, disabled: true, reason: `Already used at Hop ${dupIdx}` };
    }
    if (draft.egressMode === 'gateway' && draft.gatewayId === gw.id) {
      return { item: gw, disabled: true, reason: 'Selected as chain egress gateway' };
    }
    return { item: gw, disabled: false };
  });
}

export function buildHopAfterKindChange(
  hop: ChainHopDraft,
  nextKind: Schemas['ChainHopKind'],
  nodeOptions: HopTargetOption<Schemas['NodeDTO']>[],
  gatewayOptions: HopTargetOption<Schemas['GatewayDTO']>[],
): ChainHopDraft {
  if (nextKind === 'gateway') {
    const firstGw = gatewayOptions.find((o) => !o.disabled)?.item ?? null;
    return {
      ...hop,
      kind: 'gateway',
      nodeId: null,
      gatewayId: firstGw ? firstGw.id : null,
      transitFamily: 'auto',
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    };
  }
  const firstNode = nodeOptions.find((o) => !o.disabled)?.item ?? null;
  return {
    ...hop,
    kind: 'node',
    nodeId: firstNode ? firstNode.id : null,
    gatewayId: null,
    transitFamily: 'ipv4',
    transitInboundTag: '',
    fallbackTransitInboundTag: '',
    transitUuid: '',
  };
}

export function createEmptyDraft(nodes: Schemas['NodeDTO'][], seq = 1): ChainDraft {
  const baseDraft: ChainDraft = {
    name: '',
    label: '',
    entryPort: 0,
    clientInboundTag: '',
    egressMode: 'direct',
    gatewayId: null,
    enabled: true,
    hops: [
      {
        clientKey: `new-hop-${seq}-0`,
        kind: 'node',
        nodeId: null,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
    ],
  };

  const eligibleNodes = getHopNodeOptions(0, baseDraft, nodes)
    .filter((option) => !option.disabled)
    .map((option) => option.item);

  const firstPreferred = eligibleNodes.find((n) => getNodeCoreType(n) === 'xray') ?? eligibleNodes[0] ?? null;

  return {
    ...baseDraft,
    hops: [
      {
        ...baseDraft.hops[0]!,
        nodeId: firstPreferred ? firstPreferred.id : null,
      },
    ],
  };
}
