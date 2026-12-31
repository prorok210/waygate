import type { Schemas } from '@/api/types';
import { getNodeCoreType } from './chainDraft';
import { resolveNodeClientInbound } from './clientInboundValidation';
import { resolveTerminatingHopIdx } from './graphValidation';
import { resolveNodeTransitInbound } from './transitInboundDescriptors';
import { resolveEffectiveNodeTransitInbound } from './transitInboundValidation';

export interface ChainProtocolBadgeItem {
  key: string;
  /** Canonical protocol/transport token passed directly to `ProtocolBadge` (matches `/nodes`). */
  protocol: string;
  /** Underlying proxy protocol when `protocol` is a VLESS transport (for search matching). */
  baseProtocol?: string;
}

export interface ChainRouteHopEntry {
  id: number;
  kind: 'node' | 'gateway';
  name: string;
}

export interface ChainRouteParts {
  hopNames: string[];
  hopEntries: ChainRouteHopEntry[];
  egressGatewayName: string | null;
  isBlackhole: boolean;
  fullText: string;
}

const VLESS_TRANSPORTS = new Set(['xhttp', 'vision', 'ws', 'grpc', 'httpupgrade']);

function resolveCanonicalProtocolToken(
  rawProtocol?: string | null,
  rawTransport?: string | null,
): { token: string; baseProtocol?: string } | null {
  const proto = (rawProtocol ?? '').trim().toLowerCase();
  const tr = (rawTransport ?? '').trim().toLowerCase();
  if (!proto && !tr) return null;

  // Match `/nodes` (NodeTransportBadges): VLESS inbounds encode their distinct transport
  // (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) directly so each gets its own color token.
  if (proto === 'vless' || !proto) {
    if (tr && VLESS_TRANSPORTS.has(tr)) {
      return { token: tr, baseProtocol: 'vless' };
    }
    return { token: proto || tr };
  }

  return { token: proto };
}

/**
 * Resolves the canonical proxy protocol/transport badges used by each individual hop
 * in hop order (`sorted[i]` -> `result[i]`): L4 passthrough on pre-termination HAProxy
 * relays, client protocol on the terminating node, primary/fallback transit protocols
 * on subsequent relay hops, and protocol on inline gateway hops.
 */
export function resolveChainHopProtocols(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): ChainProtocolBadgeItem[][] {
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const terminatingIdx = resolveTerminatingHopIdx(
    sorted.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
    nodesById,
  );

  return sorted.map((hop, i) => {
    const items: ChainProtocolBadgeItem[] = [];
    const seen = new Set<string>();
    const push = (rawProtocol?: string | null, rawTransport?: string | null) => {
      const resolved = resolveCanonicalProtocolToken(rawProtocol, rawTransport);
      if (!resolved || seen.has(resolved.token)) return;
      seen.add(resolved.token);
      items.push(
        resolved.baseProtocol
          ? { key: resolved.token, protocol: resolved.token, baseProtocol: resolved.baseProtocol }
          : { key: resolved.token, protocol: resolved.token },
      );
    };

    if (hop.kind === 'gateway') {
      const gw = hop.gateway_id !== null ? gatewaysById.get(hop.gateway_id) : undefined;
      if (gw?.protocol) {
        push(gw.protocol, gw.summary?.transport);
      }
      return items;
    }

    const node = hop.node_id !== null ? nodesById.get(hop.node_id) : undefined;

    if (terminatingIdx >= 0 && i < terminatingIdx) {
      if (node && getNodeCoreType(node) === 'haproxy') {
        items.push({ key: 'passthrough', protocol: 'passthrough' });
      }
      return items;
    }

    if (i === terminatingIdx) {
      if (!node) return items;
      const clientInbound = resolveNodeClientInbound(node, chain.client_inbound_tag);
      const hasNamedTag = Boolean(chain.client_inbound_tag?.trim());
      const primaryDisabled = node.core_config?.primary_inbound_enabled === false;
      if (clientInbound) {
        push(clientInbound.protocol || 'vless', clientInbound.transport);
      } else if (!hasNamedTag && !primaryDisabled && getNodeCoreType(node) === 'xray') {
        push('vless', node.client_transport);
      }
      return items;
    }

    const prevHop = i > 0 ? sorted[i - 1] : undefined;
    const prevNode =
      prevHop && prevHop.kind === 'node' && prevHop.node_id !== null
        ? nodesById.get(prevHop.node_id)
        : undefined;
    const explicitProto = (hop.transit_protocol ?? '').trim().toLowerCase();
    const effectiveTransit = resolveEffectiveNodeTransitInbound({
      prevNode,
      targetNode: node,
      transitFamily: hop.transit_family,
      tag: hop.transit_inbound_tag,
    }).descriptor;
    if (explicitProto) {
      push(explicitProto, explicitProto === 'vless' ? effectiveTransit?.transport : undefined);
    } else if (effectiveTransit) {
      push(effectiveTransit.protocol || 'vless', effectiveTransit.transport);
    } else if (node && !hop.transit_inbound_tag?.trim() && getNodeCoreType(node) === 'xray') {
      push('vless', node.transit_transport);
    }

    const fallbackTag = hop.fallback_transit_inbound_tag?.trim() || '';
    if (fallbackTag && node) {
      const fallbackInbound = resolveNodeTransitInbound(node, fallbackTag);
      if (fallbackInbound) {
        push(fallbackInbound.protocol || 'vless', fallbackInbound.transport);
      }
    }

    return items;
  });
}

/**
 * Extracts unique proxy protocols/transports used across a chain in hop order:
 * client entry on the terminating node, primary and backup transit hops after it,
 * and egress gateway. Uses the same canonical token encoding as `/nodes` (`ProtocolBadge`).
 */
export function getChainProtocolBadges(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): ChainProtocolBadgeItem[] {
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const terminatingIdx = resolveTerminatingHopIdx(
    sorted.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
    nodesById,
  );
  const perHop = resolveChainHopProtocols(chain, nodesById, gatewaysById);

  const items: ChainProtocolBadgeItem[] = [];
  const seen = new Set<string>();

  const pushResolved = (token: string, baseProtocol?: string) => {
    if (seen.has(token)) return;
    // Avoid emitting redundant bare `vless` when a specific VLESS transport (`xhttp`/`vision`/...) is already listed.
    if (token === 'vless' && items.some((existing) => existing.baseProtocol === 'vless')) {
      return;
    }
    if (baseProtocol === 'vless') {
      const bareVlessIdx = items.findIndex((existing) => existing.protocol === 'vless');
      if (bareVlessIdx !== -1) {
        items[bareVlessIdx] = { key: token, protocol: token, baseProtocol };
        seen.delete('vless');
        seen.add(token);
        return;
      }
    }
    seen.add(token);
    items.push(
      baseProtocol ? { key: token, protocol: token, baseProtocol } : { key: token, protocol: token },
    );
  };

  const startIdx = terminatingIdx >= 0 ? terminatingIdx : 0;
  for (let i = startIdx; i < perHop.length; i += 1) {
    for (const badge of perHop[i] ?? []) {
      if (badge.protocol === 'passthrough') continue;
      pushResolved(badge.protocol, badge.baseProtocol);
    }
  }

  if (chain.egress_mode === 'gateway' && chain.gateway_id !== null) {
    const egressGw = gatewaysById.get(chain.gateway_id);
    const resolved = egressGw?.protocol
      ? resolveCanonicalProtocolToken(egressGw.protocol, egressGw.summary?.transport)
      : null;
    if (resolved) {
      pushResolved(resolved.token, resolved.baseProtocol);
    }
  }

  return items;
}

/**
 * Resolves the human-readable node/gateway route for a chain in hop order,
 * including any trailing egress gateway or blackhole flag.
 */
export function formatChainRouteParts(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): ChainRouteParts {
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const hopEntries: ChainRouteHopEntry[] = sorted.map((hop, idx) => {
    if (hop.kind === 'gateway') {
      const gw = hop.gateway_id !== null ? gatewaysById.get(hop.gateway_id) : undefined;
      return {
        id: hop.id || idx,
        kind: 'gateway',
        name: gw?.name || hop.gateway_name || `gw#${hop.gateway_id ?? '?'}`,
      };
    }
    const node = hop.node_id !== null ? nodesById.get(hop.node_id) : undefined;
    return {
      id: hop.id || idx,
      kind: 'node',
      name: node?.name || hop.node_name || `node#${hop.node_id ?? '?'}`,
    };
  });
  const hopNames = hopEntries.map((entry) => entry.name);

  let egressGatewayName: string | null = null;
  if (chain.egress_mode === 'gateway' && chain.gateway_id !== null) {
    const egressGw = gatewaysById.get(chain.gateway_id);
    egressGatewayName = egressGw?.name || `gw#${chain.gateway_id}`;
  }

  const parts = egressGatewayName ? [...hopNames, egressGatewayName] : hopNames;
  return {
    hopNames,
    hopEntries,
    egressGatewayName,
    isBlackhole: chain.egress_mode === 'blackhole',
    fullText: parts.join(' → '),
  };
}

/**
 * Returns lowercase searchable tokens covering route nodes/gateways and protocols.
 */
export function formatChainSearchableTokens(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): string[] {
  const route = formatChainRouteParts(chain, nodesById, gatewaysById);
  const protocols = getChainProtocolBadges(chain, nodesById, gatewaysById);
  const tokens: string[] = [...route.hopNames];
  if (route.egressGatewayName) tokens.push(route.egressGatewayName);
  for (const badge of protocols) {
    tokens.push(badge.protocol);
    if (badge.baseProtocol) tokens.push(badge.baseProtocol);
  }
  return tokens.map((tok) => tok.toLowerCase());
}
