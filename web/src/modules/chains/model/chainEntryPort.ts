import type { ChainHopKind, NodeDTO } from '@/api/types';
import { getNodeCoreType, parseHAProxyCoreConfig } from './chainDraft';

export const DEFAULT_PUBLIC_PORT = 443;
export const DEFAULT_DIRECT_PORT = 8443;
export const DEFAULT_TRANSIT_PORT = 8444;

export type ChainEntryPortSource = 'custom' | 'xray_default' | 'haproxy_default';

export interface EntryHopLike {
  hop_order?: number;
  kind: ChainHopKind;
  node_id?: number | null;
  nodeId?: number | null;
}

export interface ResolveChainEntryPortInput {
  entryPort: number;
  hops: readonly EntryHopLike[];
  nodesById: ReadonlyMap<number, NodeDTO>;
}

export interface ChainEntryPortInfo {
  port: number;
  isDefault: boolean;
  source: ChainEntryPortSource;
  entryNodeName: string | null;
}

export interface ResolveHopDisplayPortInput {
  node: NodeDTO;
  hopIndex: number;
  entryPort: number;
  role?: 'entry_relay' | 'client_termination' | 'egress';
}

export interface HopDisplayPortInfo {
  port: number;
  isDefault: boolean;
}

function findEntryHop(hops: readonly EntryHopLike[]): EntryHopLike | undefined {
  if (hops.length === 0) return undefined;
  let first = hops[0];
  let bestOrder = first?.hop_order ?? 0;
  for (let i = 1; i < hops.length; i += 1) {
    const candidate = hops[i];
    if (!candidate) continue;
    const order = candidate.hop_order ?? i;
    if (order < bestOrder) {
      bestOrder = order;
      first = candidate;
    }
  }
  return first;
}

/**
 * Resolves the effective client entry port and whether it relies on hop-0 defaults (`entry_port === 0`).
 * For `0`, Xray defaults to `443` and HAProxy defaults to its configured `default_listen_port` (443 fallback).
 */
export function resolveChainEntryPort({
  entryPort,
  hops,
  nodesById,
}: ResolveChainEntryPortInput): ChainEntryPortInfo {
  const entryHop = findEntryHop(hops);
  const entryNodeId = entryHop?.kind === 'node' ? (entryHop.node_id ?? entryHop.nodeId ?? null) : null;
  const entryNode = entryNodeId !== null ? nodesById.get(entryNodeId) : undefined;
  const entryNodeName = entryNode?.name ?? null;

  if (Number.isFinite(entryPort) && entryPort > 0) {
    return {
      port: entryPort,
      isDefault: false,
      source: 'custom',
      entryNodeName,
    };
  }

  if (entryNode && getNodeCoreType(entryNode) === 'haproxy') {
    const haCfg = parseHAProxyCoreConfig(entryNode);
    return {
      port: haCfg.defaultListenPort,
      isDefault: true,
      source: 'haproxy_default',
      entryNodeName,
    };
  }

  return {
    port: DEFAULT_PUBLIC_PORT,
    isDefault: true,
    source: 'xray_default',
    entryNodeName,
  };
}

/**
 * Resolves the effective display port for a node hop on the interactive canvas, patchbay, or probe summary,
 * matching Go listener rules for HAProxy entry relays, SNI-mux `direct_port` (default 8443), and transit ports.
 */
export function resolveHopDisplayPort({
  node,
  hopIndex,
  entryPort,
  role,
}: ResolveHopDisplayPortInput): HopDisplayPortInfo {
  if (getNodeCoreType(node) === 'haproxy') {
    const haCfg = parseHAProxyCoreConfig(node);
    if (hopIndex === 0 || role === 'entry_relay') {
      if (Number.isFinite(entryPort) && entryPort > 0) {
        return { port: entryPort, isDefault: false };
      }
      return { port: haCfg.defaultListenPort, isDefault: true };
    }
    return { port: haCfg.defaultListenPort, isDefault: true };
  }

  if (hopIndex === 0 || role === 'client_termination') {
    const usesSniMux = Boolean(node.exit_sni_mux || node.behind_sni_mux);
    if (usesSniMux && (entryPort === 0 || (hopIndex === 0 && entryPort === DEFAULT_PUBLIC_PORT))) {
      return { port: node.direct_port || DEFAULT_DIRECT_PORT, isDefault: false };
    }
    if (Number.isFinite(entryPort) && entryPort > 0) {
      return { port: entryPort, isDefault: false };
    }
    return { port: DEFAULT_PUBLIC_PORT, isDefault: hopIndex === 0 };
  }

  return { port: node.transit_port || DEFAULT_TRANSIT_PORT, isDefault: false };
}

/**
 * Formats an entry port summary label (e.g. `:443 (default)` or `:8443`) for subtitles and cards.
 */
export function formatChainEntryPortSummary(
  info: Pick<ChainEntryPortInfo, 'port' | 'isDefault'>,
  defaultTag: string,
): string {
  return info.isDefault ? `:${info.port} (${defaultTag})` : `:${info.port}`;
}
