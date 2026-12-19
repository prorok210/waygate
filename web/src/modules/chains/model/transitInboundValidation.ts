import type { NodeDTO, TransitInboundDescriptor, XraySecurityMode } from '@/api/types';
import type { ChainDraft, ChainHopDraft, GraphValidationIssue } from './chainDraft';
import { getNodeCoreType, isClientTerminatingCore, isNodeCoreConfiguredForChain } from './chainDraft';
import { resolveTerminatingHopIdx } from './haproxyValidation';

const DEFAULT_TRANSIT_PORT = 8444;
const DEFAULT_PUBLIC_PORT = 443;
const SINGBOX_TO_XRAY_ALLOWED = new Set(['vision', 'ws', 'grpc']);

function readPosInt(val: unknown): number | undefined {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? Math.trunc(val) : undefined;
}

function normalizeSecMode(raw: unknown): XraySecurityMode {
  const s = typeof raw === 'string' ? raw.trim().toLowerCase() : 'reality';
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

export function isCompatibleSingboxToXrayTransport(transport: string): boolean {
  return SINGBOX_TO_XRAY_ALLOWED.has(transport.trim().toLowerCase());
}

export function synthesizePrimaryTransitInbound(node: NodeDTO): TransitInboundDescriptor {
  const coreType = getNodeCoreType(node);
  const cfg = (node.core_config ?? {}) as Record<string, unknown>;
  const port = readPosInt(cfg.transit_port) ?? node.transit_port ?? DEFAULT_TRANSIT_PORT;
  if (coreType === 'singbox') {
    const rawTr = typeof cfg.transit_transport === 'string' ? cfg.transit_transport.trim().toLowerCase() : '';
    return {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: rawTr || 'vision',
      security_mode: 'reality',
      listen_port: port,
      listen_scope: 'public',
      published_port: port,
      sni: (node.reality_sni ?? '').trim() || undefined,
      wire_tag_prefix: 'transit',
    };
  }
  const sec = normalizeSecMode(cfg.transit_security_mode);
  const rawTr =
    typeof cfg.transit_transport === 'string' && cfg.transit_transport.trim()
      ? cfg.transit_transport.trim().toLowerCase()
      : (node.transit_transport ?? 'xhttp').trim().toLowerCase() || 'xhttp';
  const cdnHost = typeof cfg.transit_cdn_host === 'string' ? cfg.transit_cdn_host.trim() : '';
  const cdnPort = readPosInt(cfg.transit_cdn_port);
  const tlsSni = typeof cfg.transit_sni === 'string' ? cfg.transit_sni.trim() : '';
  const sni =
    sec === 'reality'
      ? (node.reality_sni ?? '').trim()
      : tlsSni || (node.public_domain ?? '').trim() || cdnHost;
  return {
    tag: '',
    is_default: true,
    enabled: true,
    protocol: 'vless',
    network: 'tcp',
    transport: rawTr,
    security_mode: sec,
    listen_port: port,
    listen_scope: sec === 'none' ? 'loopback' : 'public',
    published_port: cdnPort ?? (sec === 'none' ? DEFAULT_PUBLIC_PORT : port),
    sni: sni || undefined,
    cdn_host: cdnHost || undefined,
    cdn_port: cdnPort,
    wire_tag_prefix: 'transit',
  };
}

export function getNodeTransitInbounds(node: NodeDTO | null | undefined): TransitInboundDescriptor[] {
  if (!node || !isNodeCoreConfiguredForChain(node)) return [];
  const coreType = getNodeCoreType(node);
  if (!isClientTerminatingCore(coreType)) return [];
  if (Array.isArray(node.transit_inbounds) && node.transit_inbounds.length > 0) {
    return node.transit_inbounds;
  }
  const out: TransitInboundDescriptor[] = [synthesizePrimaryTransitInbound(node)];
  const cfg = (node.core_config ?? {}) as Record<string, unknown>;
  const rawList = Array.isArray(cfg.transit_inbounds) ? cfg.transit_inbounds : [];
  for (const item of rawList) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = typeof rec.tag === 'string' ? rec.tag.trim() : '';
    const port = readPosInt(rec.port) ?? 0;
    if (!tag || port <= 0) continue;
    const sec = normalizeSecMode(rec.security_mode);
    const cdnHost = typeof rec.cdn_host === 'string' ? rec.cdn_host.trim() : '';
    const cdnPort = readPosInt(rec.cdn_port);
    const rawTr = typeof rec.transport === 'string' ? rec.transport.trim().toLowerCase() : 'vision';
    const tlsSni = typeof rec.tls_sni === 'string' ? rec.tls_sni.trim() : '';
    const realitySni = typeof rec.reality_sni === 'string' ? rec.reality_sni.trim() : '';
    out.push({
      tag,
      label: typeof rec.label === 'string' ? rec.label.trim() || undefined : undefined,
      is_default: false,
      enabled: rec.enabled !== false,
      protocol: 'vless',
      network: 'tcp',
      transport: rawTr || 'vision',
      security_mode: sec,
      listen_port: port,
      listen_scope: sec === 'none' ? 'loopback' : 'public',
      published_port: cdnPort ?? (sec === 'none' ? DEFAULT_PUBLIC_PORT : port),
      sni:
        sec === 'reality'
          ? realitySni || (node.reality_sni ?? '').trim() || undefined
          : tlsSni || (node.public_domain ?? '').trim() || cdnHost || undefined,
      cdn_host: cdnHost || undefined,
      cdn_port: cdnPort,
      wire_tag_prefix: `transit-${tag}`,
    });
  }
  return out;
}

export function resolveNodeTransitInbound(
  node: NodeDTO | null | undefined,
  tag?: string | null,
): TransitInboundDescriptor | null {
  const list = getNodeTransitInbounds(node);
  if (list.length === 0) return null;
  const trimmed = (tag ?? '').trim();
  if (!trimmed) {
    return list.find((t) => t.is_default || t.tag === '') ?? list[0] ?? null;
  }
  return list.find((t) => t.tag === trimmed) ?? null;
}

export function findFirstCompatibleTransitInboundTag(
  prevNode: NodeDTO | null | undefined,
  targetNode: NodeDTO | null | undefined,
): string | null {
  if (!prevNode || !targetNode) return null;
  if (getNodeCoreType(prevNode) !== 'singbox' || getNodeCoreType(targetNode) !== 'xray') return null;
  const list = getNodeTransitInbounds(targetNode);
  const primary = list.find((t) => t.is_default || t.tag === '');
  if (primary && isCompatibleSingboxToXrayTransport(primary.transport)) {
    return null;
  }
  const compat = list.find(
    (t) => !t.is_default && t.tag !== '' && t.enabled && isCompatibleSingboxToXrayTransport(t.transport),
  );
  return compat ? compat.tag : null;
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
  nodesById: ReadonlyMap<number, NodeDTO>,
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
  nodesById: ReadonlyMap<number, NodeDTO>,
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
  nodesById: ReadonlyMap<number, NodeDTO>,
): ChainHopDraft[] {
  const termIdx = resolveTerminatingHopIdx(hops, nodesById);
  let changed = false;
  const next = hops.map((hop, idx) => {
    if (hop.transitInboundTag.trim() === '') return hop;
    const mustClear =
      idx === 0 || (termIdx >= 0 && idx <= termIdx) || hop.kind === 'gateway' || hop.transitFamily === 'wg0';
    if (!mustClear) return hop;
    changed = true;
    return { ...hop, transitInboundTag: '' };
  });
  return changed ? next : hops;
}

export function validateHopTransitInbounds(params: {
  draft: ChainDraft;
  nodesById: ReadonlyMap<number, NodeDTO>;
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
    if (i === 0) continue;
    if (hop.transitFamily === 'wg0') {
      if (tag !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Transit inbound tag must be empty when transit family is wg0.`,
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
      continue;
    }

    const selected = resolveNodeTransitInbound(node, tag);
    if (tag !== '' && !selected) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Transit inbound "${tag}" does not exist on ${node.name}.`,
      });
      continue;
    }
    if (selected && !selected.enabled) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Transit inbound "${selected.tag}" is disabled on ${node.name}.`,
      });
      continue;
    }

    const prevHop = draft.hops[i - 1];
    const prevNode =
      prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
    if (
      prevNode &&
      getNodeCoreType(prevNode) === 'singbox' &&
      getNodeCoreType(node) === 'xray' &&
      selected &&
      !isCompatibleSingboxToXrayTransport(selected.transport)
    ) {
      const compat = getNodeTransitInbounds(node).filter(
        (t) => t.enabled && isCompatibleSingboxToXrayTransport(t.transport),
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
  }
}
