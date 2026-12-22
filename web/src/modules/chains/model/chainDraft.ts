import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import type { GraphValidationIssueCode } from './graphSummary';

export const MAX_CHAIN_HOPS = 16;

export type ChainHopRole = 'entry_relay' | 'client_termination' | 'egress';
export type CatalogQuickFilter = 'all' | 'online' | 'wg0';

export type PuzzleDragPayload =
  { source: 'palette'; kind: Schemas['ChainHopKind']; id: number } | { source: 'track'; index: number };

export interface ChainHopDraft {
  clientKey: string;
  kind: Schemas['ChainHopKind'];
  nodeId: number | null;
  gatewayId: number | null;
  transitFamily: Schemas['ChainHopTransitFamily'];
  transitInboundTag: string;
  fallbackTransitInboundTag: string;
  transitUuid: string;
}

export interface ChainDraft {
  name: string;
  label: string;
  entryPort: number;
  clientInboundTag: string;
  egressMode: Schemas['ChainEgressMode'];
  gatewayId: number | null;
  enabled: boolean;
  hops: ChainHopDraft[];
}

export interface GraphValidationIssue {
  hopIndex?: number;
  field?: string;
  severity: 'error' | 'warning';
  code?: GraphValidationIssueCode;
  vars?: Record<string, string | number>;
  message: string;
}

export type GraphSummaryDescriptor =
  | { kind: 'error'; message?: string; issue?: GraphValidationIssue }
  | { kind: 'disabled' }
  | { kind: 'blackhole' }
  | { kind: 'valid_with_relay'; relayName?: string; relayIndex: number; termName?: string; termIndex: number }
  | { kind: 'valid_direct'; termName?: string; termIndex: number };

export interface GraphAnalysis {
  valid: boolean;
  hasErrors: boolean;
  hasWarnings: boolean;
  issues: GraphValidationIssue[];
  terminatingHopIdx: number;
  terminatingNode: Schemas['NodeDTO'] | null;
  hopRoles: ChainHopRole[];
  summary: string;
  summaryDescriptor: GraphSummaryDescriptor;
}

export interface HopTargetOption<T> {
  item: T;
  disabled: boolean;
  reason?: string;
}

export interface HAProxyCoreConfigView {
  defaultListenPort: number;
  sniRoutingMode: 'off' | 'auto' | 'always';
  sendProxyV2: boolean;
}

export function isNodeCoreConfiguredForChain(node: Schemas['NodeDTO'] | null | undefined): boolean {
  if (!node) return false;
  if (node.core_configured === false) return false;
  return (node.core_type ?? '').trim().toLowerCase() !== 'none';
}

export function getNodeCoreType(node: Schemas['NodeDTO'] | null | undefined): 'xray' | 'haproxy' | 'singbox' {
  const raw = (node?.core_type ?? 'xray').trim().toLowerCase();
  if (raw === 'haproxy') return 'haproxy';
  if (raw === 'singbox') return 'singbox';
  return 'xray';
}

export function isClientTerminatingCore(coreType: 'xray' | 'haproxy' | 'singbox'): boolean {
  return coreType === 'xray' || coreType === 'singbox';
}

export function formatNodeCoreLabel(coreType: 'xray' | 'haproxy' | 'singbox'): string {
  if (coreType === 'haproxy') return 'HAProxy';
  if (coreType === 'singbox') return 'sing-box';
  return 'Xray';
}

export function parseHAProxyCoreConfig(node: Schemas['NodeDTO'] | null | undefined): HAProxyCoreConfigView {
  const cfg = node?.core_config ?? {};
  const rawPort = typeof cfg.default_listen_port === 'number' ? cfg.default_listen_port : 443;
  const defaultListenPort = Number.isInteger(rawPort) && rawPort > 0 && rawPort <= 65535 ? rawPort : 443;

  const rawSniMode =
    typeof cfg.sni_routing_mode === 'string' ? cfg.sni_routing_mode.trim().toLowerCase() : 'auto';
  const sniRoutingMode: 'off' | 'auto' | 'always' =
    rawSniMode === 'off' || rawSniMode === 'always' ? rawSniMode : 'auto';

  const sendProxyV2 = typeof cfg.send_proxy_v2 === 'boolean' ? cfg.send_proxy_v2 : false;

  return {
    defaultListenPort,
    sniRoutingMode,
    sendProxyV2,
  };
}

export function getEffectiveNodeSNI(node: Schemas['NodeDTO'] | null | undefined): string {
  if (!node) return '';
  const direct = (node.reality_sni ?? '').trim();
  if (direct) return direct;
  const fromCore = node.core_config?.reality_sni;
  return typeof fromCore === 'string' ? fromCore.trim() : '';
}

export function getXrayAcceptProxyProtocol(
  node: Schemas['NodeDTO'] | null | undefined,
  fallback: boolean,
): boolean {
  if (!node) return fallback;
  const sockopt = node.core_config?.sockopt;
  if (typeof sockopt === 'object' && sockopt !== null && 'accept_proxy_protocol' in sockopt) {
    const val = (sockopt as { accept_proxy_protocol?: unknown }).accept_proxy_protocol;
    if (typeof val === 'boolean') return val;
  }
  return fallback;
}

export function draftFromChain(chain: Schemas['ChainDTO']): ChainDraft {
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  return {
    name: chain.name,
    label: chain.label ?? '',
    entryPort: chain.entry_port,
    clientInboundTag: chain.client_inbound_tag ?? '',
    egressMode: chain.egress_mode,
    gatewayId: chain.egress_mode === 'gateway' ? chain.gateway_id : null,
    enabled: chain.enabled,
    hops: sortedHops.map((hop, idx) => ({
      clientKey: `hop-${hop.id || idx}-${idx}`,
      kind: hop.kind,
      nodeId: hop.kind === 'node' ? hop.node_id : null,
      gatewayId: hop.kind === 'gateway' ? hop.gateway_id : null,
      transitFamily:
        hop.kind === 'gateway' ? 'auto' : hop.transit_family === 'auto' ? 'ipv4' : hop.transit_family,
      transitInboundTag: hop.kind === 'node' ? (hop.transit_inbound_tag ?? '') : '',
      fallbackTransitInboundTag: hop.kind === 'node' ? (hop.fallback_transit_inbound_tag ?? '') : '',
      transitUuid: hop.kind === 'node' ? hop.transit_uuid : '',
    })),
  };
}

export function isDraftDirty(draft: ChainDraft, initial: ChainDraft): boolean {
  if (
    draft.name !== initial.name ||
    draft.label !== initial.label ||
    draft.entryPort !== initial.entryPort ||
    draft.clientInboundTag !== initial.clientInboundTag ||
    draft.egressMode !== initial.egressMode ||
    draft.gatewayId !== initial.gatewayId ||
    draft.enabled !== initial.enabled ||
    draft.hops.length !== initial.hops.length
  ) {
    return true;
  }

  for (let i = 0; i < draft.hops.length; i += 1) {
    const a = draft.hops[i];
    const b = initial.hops[i];
    if (!a || !b) return true;
    if (
      a.kind !== b.kind ||
      a.nodeId !== b.nodeId ||
      a.gatewayId !== b.gatewayId ||
      a.transitFamily !== b.transitFamily ||
      a.transitInboundTag !== b.transitInboundTag ||
      a.fallbackTransitInboundTag !== b.fallbackTransitInboundTag ||
      a.transitUuid !== b.transitUuid
    ) {
      return true;
    }
  }
  return false;
}

function buildHopInputs(hops: ChainHopDraft[]): Schemas['ChainHopInput'][] {
  return hops.map((hop, idx) => {
    if (hop.kind === 'gateway') {
      const input: Schemas['ChainHopInput'] = {
        hop_order: idx,
        kind: 'gateway',
        gateway_id: hop.gatewayId,
      };
      if (idx > 0) {
        input.transit_family = 'auto';
      }
      return input;
    }

    const input: Schemas['ChainHopInput'] = {
      hop_order: idx,
      kind: 'node',
      node_id: hop.nodeId,
    };
    if (idx > 0) {
      input.transit_family = hop.transitFamily === 'auto' ? 'ipv4' : hop.transitFamily;
      if (hop.transitFamily !== 'wg0' && hop.transitInboundTag.trim() !== '') {
        input.transit_inbound_tag = hop.transitInboundTag.trim();
      }
      if (hop.transitFamily !== 'wg0' && hop.fallbackTransitInboundTag.trim() !== '') {
        input.fallback_transit_inbound_tag = hop.fallbackTransitInboundTag.trim();
      }
      if (hop.transitUuid.trim() !== '') {
        input.transit_uuid = hop.transitUuid.trim();
      }
    }
    return input;
  });
}

export function buildCreateChainPayload(draft: ChainDraft): Schemas['CreateChainRequest'] {
  const payload: Schemas['CreateChainRequest'] = {
    name: draft.name.trim(),
    label: draft.label.trim(),
    entry_port: draft.entryPort,
    egress_mode: draft.egressMode,
    enabled: draft.enabled,
    hops: buildHopInputs(draft.hops),
  };

  if (draft.clientInboundTag.trim() !== '') {
    payload.client_inbound_tag = draft.clientInboundTag.trim();
  }

  if (draft.egressMode === 'gateway' && draft.gatewayId !== null) {
    payload.gateway_id = draft.gatewayId;
  }

  return payload;
}

export function buildPatchChainPayload(
  draft: ChainDraft,
  initialChain: Schemas['ChainDTO'],
): Schemas['PatchChainRequest'] {
  const payload: Schemas['PatchChainRequest'] = {
    name: draft.name.trim(),
    label: draft.label.trim(),
    entry_port: draft.entryPort,
    client_inbound_tag: draft.clientInboundTag.trim(),
    egress_mode: draft.egressMode,
    enabled: draft.enabled,
    hops: buildHopInputs(draft.hops),
  };

  if (draft.egressMode === 'gateway') {
    payload.gateway_id = draft.gatewayId;
  } else if (initialChain.gateway_id !== null) {
    // Tri-state explicit null clears stored gateway_id when switching away from 'gateway'
    payload.gateway_id = null;
  }

  return payload;
}

export function getChainCoreBadges(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): Array<'haproxy' | 'xray' | 'singbox' | 'gateway'> {
  const seen = new Set<'haproxy' | 'xray' | 'singbox' | 'gateway'>();
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);

  for (const hop of sorted) {
    if (hop.kind === 'gateway') {
      seen.add('gateway');
    } else if (hop.node_id !== null) {
      const node = nodesById.get(hop.node_id);
      seen.add(getNodeCoreType(node));
    }
  }
  return Array.from(seen);
}

export function formatEgressLabel(
  chain: Schemas['ChainDTO'],
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): string {
  if (chain.egress_mode === 'blackhole') return 'Blackhole';
  if (chain.egress_mode === 'gateway') {
    const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
    return gw ? `Gateway (${gw.name})` : `Gateway (#${chain.gateway_id ?? '?'})`;
  }
  return 'Direct';
}

export function formatLocalizedEgressLabel(
  chain: Schemas['ChainDTO'],
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
  t: TranslateFn,
): string {
  if (chain.egress_mode === 'blackhole') return t('chains.egressBlackhole');
  if (chain.egress_mode === 'gateway') {
    const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
    return t('chains.egressGatewayNamed', { name: gw ? gw.name : `#${chain.gateway_id ?? '?'}` });
  }
  return t('chains.egressDirect');
}

export function getUsedNodeIds(hops: readonly ChainHopDraft[]): Set<number> {
  const ids = new Set<number>();
  for (const h of hops) {
    if (h.kind === 'node' && h.nodeId !== null) ids.add(h.nodeId);
  }
  return ids;
}

export function getUsedGatewayIds(
  hops: readonly ChainHopDraft[],
  egressMode: Schemas['ChainEgressMode'],
  egressGatewayId: number | null,
): { hopIds: Set<number>; egressId: number | null } {
  const hopIds = new Set<number>();
  for (const h of hops) {
    if (h.kind === 'gateway' && h.gatewayId !== null) hopIds.add(h.gatewayId);
  }
  return {
    hopIds,
    egressId: egressMode === 'gateway' ? egressGatewayId : null,
  };
}

export function filterCatalogNodes(
  nodes: readonly Schemas['NodeDTO'][],
  filterText: string,
  quickFilter: CatalogQuickFilter,
): Schemas['NodeDTO'][] {
  const q = filterText.trim().toLowerCase();
  return nodes.filter((node) => {
    if (
      quickFilter === 'online' &&
      (!node.enabled ||
        (node.last_error ?? '').trim().length > 0 ||
        ((node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse' &&
          !node.tunnel?.connected &&
          node.last_seen_at !== null))
    ) {
      return false;
    }
    if (quickFilter === 'wg0' && !(node.wg_ip ?? '').trim()) {
      return false;
    }
    if (!q) return true;
    return (
      (node.name ?? '').toLowerCase().includes(q) ||
      (node.public_ipv4 ?? '').toLowerCase().includes(q) ||
      (node.public_ipv6 ?? '').toLowerCase().includes(q) ||
      (node.wg_ip ?? '').toLowerCase().includes(q) ||
      (node.public_domain ?? '').toLowerCase().includes(q) ||
      (node.core_type ?? 'xray').toLowerCase().includes(q)
    );
  });
}

export function filterCatalogGateways(
  gateways: readonly Schemas['GatewayDTO'][],
  filterText: string,
  quickFilter: CatalogQuickFilter,
): Schemas['GatewayDTO'][] {
  const q = filterText.trim().toLowerCase();
  return gateways.filter((gw) => {
    if (quickFilter === 'online' && gw.last_probe_ok !== true) {
      return false;
    }
    if (quickFilter === 'wg0') {
      return false;
    }
    if (!q) return true;
    const host = (gw.summary?.host ?? '').toLowerCase();
    return (
      (gw.name ?? '').toLowerCase().includes(q) ||
      (gw.protocol ?? '').toLowerCase().includes(q) ||
      host.includes(q) ||
      (gw.last_probe_egress_ip ?? '').toLowerCase().includes(q)
    );
  });
}

export function isWg0ForbiddenAt(hops: readonly ChainHopDraft[], idx: number): boolean {
  return idx > 0 && hops[idx - 1]?.kind === 'gateway';
}

export function isHAProxySourceHop(
  hops: readonly ChainHopDraft[],
  idx: number,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): boolean {
  if (idx <= 0) return false;
  const prev = hops[idx - 1];
  if (!prev || prev.kind !== 'node' || prev.nodeId === null) return false;
  return getNodeCoreType(nodesById.get(prev.nodeId)) === 'haproxy';
}

export function isDropInvalidForIndex(
  payload: PuzzleDragPayload | null,
  targetIdx: number,
  draft: ChainDraft,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): boolean {
  if (!payload) return false;
  if (payload.source === 'palette') {
    if (payload.kind === 'gateway' && targetIdx === 0) return true;
    if (payload.kind === 'gateway') {
      const prev = draft.hops[targetIdx - 1];
      if (
        prev?.kind === 'node' &&
        prev.nodeId !== null &&
        getNodeCoreType(nodesById.get(prev.nodeId)) === 'haproxy'
      ) {
        return true;
      }
      if (draft.egressMode === 'gateway' && draft.gatewayId === payload.id) return true;
      if (draft.hops.some((h) => h.kind === 'gateway' && h.gatewayId === payload.id)) return true;
    } else {
      const targetNode = nodesById.get(payload.id);
      if (targetNode && !isNodeCoreConfiguredForChain(targetNode)) return true;
      if (draft.hops.some((h) => h.kind === 'node' && h.nodeId === payload.id)) return true;
    }
    return false;
  }
  const dragged = draft.hops[payload.index];
  if (!dragged) return false;
  if (targetIdx === 0 && dragged.kind === 'gateway') return true;
  return false;
}
