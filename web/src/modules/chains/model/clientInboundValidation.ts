import type { Schemas } from '@/api/types';
import type { ChainDraft, GraphValidationIssue } from './chainDraft';
import {
  getEffectiveNodeSNI,
  getNodeCoreType,
  getXrayAcceptProxyProtocol,
  isClientTerminatingCore,
  isNodeCoreConfiguredForChain,
  parseHAProxyCoreConfig,
} from './chainDraft';

const DEFAULT_PUBLIC_PORT = 443;
const DEFAULT_DIRECT_PORT = 8443;

function normalizeSecurityMode(raw: unknown): Schemas['XraySecurityMode'] {
  const s = typeof raw === 'string' ? raw.trim().toLowerCase() : 'reality';
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

function readOptionalPositiveInt(val: unknown): number | undefined {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? Math.trunc(val) : undefined;
}

/**
 * Synthesizes a fallback primary ClientInboundDescriptor when a NodeDTO
 * (for example in legacy test fixtures) omits `client_inbounds`.
 */
export function synthesizePrimaryInboundDescriptor(
  node: Schemas['NodeDTO'],
): Schemas['ClientInboundDescriptor'] {
  const cfg = node.core_config ?? {};
  const securityMode = normalizeSecurityMode(cfg.security_mode);
  const behindSniMux = Boolean(node.behind_sni_mux || node.exit_sni_mux || cfg.exit_sni_mux === true);
  const transport =
    (typeof cfg.client_transport === 'string' && cfg.client_transport.trim()) ||
    node.client_transport ||
    'xhttp';
  const cdnHost = typeof cfg.cdn_host === 'string' ? cfg.cdn_host.trim() : '';
  const cdnPort = readOptionalPositiveInt(cfg.cdn_port);
  const listenPort =
    securityMode === 'none' || behindSniMux ? node.direct_port || DEFAULT_DIRECT_PORT : DEFAULT_PUBLIC_PORT;
  const publishedPort =
    securityMode === 'none'
      ? (cdnPort ?? DEFAULT_PUBLIC_PORT)
      : cdnHost && cdnPort
        ? cdnPort
        : behindSniMux
          ? DEFAULT_PUBLIC_PORT
          : listenPort;
  const tlsSni = typeof cfg.tls_sni === 'string' ? cfg.tls_sni.trim() : '';
  const sni =
    securityMode === 'reality'
      ? getEffectiveNodeSNI(node)
      : securityMode === 'tls'
        ? tlsSni || (node.public_domain ?? '').trim()
        : '';
  const sockopt = cfg.sockopt;
  let acceptProxy: boolean | null = null;
  if (typeof sockopt === 'object' && sockopt !== null && 'accept_proxy_protocol' in sockopt) {
    const val = (sockopt as { accept_proxy_protocol?: unknown }).accept_proxy_protocol;
    if (typeof val === 'boolean') acceptProxy = val;
  }

  return {
    tag: '',
    label: '',
    is_default: true,
    enabled: true,
    protocol: 'vless',
    network: 'tcp',
    transport,
    security_mode: securityMode,
    listen_port: listenPort,
    listen_scope: behindSniMux || securityMode === 'none' ? 'loopback' : 'public',
    published_port: publishedPort,
    sni: sni || undefined,
    cdn_host: cdnHost || undefined,
    cdn_port: cdnPort,
    behind_sni_mux: behindSniMux,
    accept_proxy_protocol: acceptProxy,
    supports_l4_passthrough: securityMode !== 'none',
    sni_routable: securityMode !== 'none' && sni.length > 0,
    wire_tag_prefix: 'client',
  };
}

/**
 * Returns the list of client inbound descriptors available on a node.
 * Non-terminating (`haproxy`, `none`) nodes return an empty list.
 */
export function getNodeClientInbounds(
  node: Schemas['NodeDTO'] | null | undefined,
): Schemas['ClientInboundDescriptor'][] {
  if (!node || !isNodeCoreConfiguredForChain(node)) {
    return [];
  }
  const coreType = getNodeCoreType(node);
  if (!isClientTerminatingCore(coreType)) {
    return [];
  }
  if (Array.isArray(node.client_inbounds)) {
    if (node.client_inbounds.length > 0) {
      return node.client_inbounds;
    }
    if (coreType === 'xray' && node.core_config?.primary_inbound_enabled === false) {
      return [];
    }
  }
  if (coreType === 'xray' && node.core_config?.primary_inbound_enabled !== false) {
    return [synthesizePrimaryInboundDescriptor(node)];
  }
  return [];
}

/**
 * Resolves a specific client inbound descriptor by tag (`""` = primary default inbound).
 * Returns `null` when the node does not expose client inbounds or the named tag does not exist.
 */
export function resolveNodeClientInbound(
  node: Schemas['NodeDTO'] | null | undefined,
  tag?: string | null,
): Schemas['ClientInboundDescriptor'] | null {
  const inbounds = getNodeClientInbounds(node);
  if (inbounds.length === 0) return null;
  const trimmed = (tag ?? '').trim();
  if (!trimmed) {
    if (getNodeCoreType(node) === 'xray') {
      return inbounds.find((ib) => ib.is_default || ib.tag === '') ?? null;
    }
    return inbounds.find((ib) => ib.is_default || ib.tag === '') ?? inbounds[0] ?? null;
  }
  return inbounds.find((ib) => ib.tag === trimmed) ?? null;
}

export function getEffectiveInboundSNI(
  node: Schemas['NodeDTO'] | null | undefined,
  tag?: string | null,
): string {
  if (!node) return '';
  const trimmed = (tag ?? '').trim();
  const inbound = resolveNodeClientInbound(node, trimmed);
  if (inbound) {
    return (inbound.sni ?? '').trim();
  }
  return trimmed ? '' : getEffectiveNodeSNI(node);
}

function formatL4UnsupportedReason(inbound: Schemas['ClientInboundDescriptor']): string {
  if (inbound.behind_sni_mux) return 'behind_sni_mux';
  if ((inbound.network ?? '').trim().toLowerCase() === 'udp') {
    return inbound.protocol ? `network "udp", protocol "${inbound.protocol}"` : 'network "udp"';
  }
  return `security_mode "${inbound.security_mode}"`;
}

export function getInboundAcceptProxyProtocol(
  node: Schemas['NodeDTO'] | null | undefined,
  tag: string | null | undefined,
  fallback: boolean,
): boolean {
  if (!node) return fallback;
  const trimmed = (tag ?? '').trim();
  const inbound = resolveNodeClientInbound(node, trimmed);
  if (inbound && typeof inbound.accept_proxy_protocol === 'boolean') {
    return inbound.accept_proxy_protocol;
  }
  if (trimmed || getNodeCoreType(node) !== 'xray') {
    return fallback;
  }
  return getXrayAcceptProxyProtocol(node, fallback);
}

function resolveTerminatingIdxRaw(
  hops: ReadonlyArray<{ kind: 'node' | 'gateway'; nodeId: number | null }>,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): number {
  for (let i = 0; i < hops.length; i += 1) {
    const hop = hops[i];
    if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
    const node = nodesById.get(hop.nodeId);
    if (isNodeCoreConfiguredForChain(node) && isClientTerminatingCore(getNodeCoreType(node))) {
      return i;
    }
  }
  return -1;
}

export interface ValidateChainClientInboundParams {
  draft: ChainDraft;
  terminatingHopIdx: number;
  terminatingNode: Schemas['NodeDTO'] | null;
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  existingChains: readonly Schemas['ChainDTO'][];
  editingChainId?: number | null;
  issues: GraphValidationIssue[];
}

export function validateChainClientInbound({
  draft,
  terminatingHopIdx,
  terminatingNode,
  nodesById,
  existingChains,
  editingChainId,
  issues,
}: ValidateChainClientInboundParams): void {
  const tag = draft.clientInboundTag.trim();
  const supportsClientInbounds =
    terminatingNode !== null && isClientTerminatingCore(getNodeCoreType(terminatingNode));

  if (tag !== '') {
    if (!terminatingNode || !supportsClientInbounds) {
      issues.push({
        field: 'clientInboundTag',
        severity: 'error',
        message: 'Named client inbound requires an Xray or sing-box terminating node.',
      });
      return;
    }

    const inbound = resolveNodeClientInbound(terminatingNode, tag);
    if (!inbound) {
      issues.push({
        field: 'clientInboundTag',
        severity: 'error',
        message: `Client inbound "${tag}" does not exist on ${terminatingNode.name}.`,
      });
      return;
    }
    if (!inbound.enabled) {
      issues.push({
        field: 'clientInboundTag',
        severity: 'error',
        message: `Client inbound "${tag}" is disabled on ${terminatingNode.name}.`,
      });
      return;
    }

    if (terminatingHopIdx === 0 && Number.isInteger(draft.entryPort) && draft.entryPort !== 0) {
      issues.push({
        field: 'entryPort',
        severity: 'error',
        message: `Entry port must be 0 when targeting named inbound "${tag}" directly (listening on :${inbound.listen_port}).`,
      });
    }

    if (terminatingHopIdx > 0 && !inbound.supports_l4_passthrough) {
      const reason = formatL4UnsupportedReason(inbound);
      issues.push({
        field: 'clientInboundTag',
        severity: 'error',
        message: `Client inbound "${tag}" (${reason}) cannot be used behind an HAProxy relay.`,
      });
    }

    if (draft.enabled && draft.egressMode !== 'blackhole') {
      validateNamedInboundCoexistence({
        draft,
        tag,
        terminatingHopIdx,
        terminatingNode,
        nodesById,
        existingChains,
        editingChainId,
        issues,
      });
    }
    return;
  }

  // Primary inbound checks
  if (!terminatingNode || !supportsClientInbounds) return;
  const inbounds = getNodeClientInbounds(terminatingNode);
  const primary = resolveNodeClientInbound(terminatingNode, '');

  if (terminatingHopIdx > 0 && primary && !primary.supports_l4_passthrough) {
    const reason = formatL4UnsupportedReason(primary);
    issues.push({
      hopIndex: terminatingHopIdx,
      severity: 'error',
      message: `Primary inbound on ${terminatingNode.name} (${reason}) cannot be used behind an HAProxy relay.`,
    });
  }

  if (terminatingHopIdx === 0 && Number.isInteger(draft.entryPort) && draft.entryPort > 0) {
    const entryNet = (primary?.network || 'tcp').trim().toLowerCase();
    const colliding = inbounds.find((ib) => {
      if (ib.is_default || ib.tag === '' || !ib.enabled) return false;
      const ibNet = (ib.network || 'tcp').trim().toLowerCase();
      return ibNet === entryNet && ib.listen_port === draft.entryPort;
    });
    if (colliding) {
      issues.push({
        field: 'entryPort',
        severity: 'error',
        message: `Entry port ${draft.entryPort} collides with named client inbound "${colliding.tag}" on ${terminatingNode.name}.`,
      });
    }
  }
}

function validateNamedInboundCoexistence(params: {
  draft: ChainDraft;
  tag: string;
  terminatingHopIdx: number;
  terminatingNode: Schemas['NodeDTO'];
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  existingChains: readonly Schemas['ChainDTO'][];
  editingChainId?: number | null;
  issues: GraphValidationIssue[];
}): void {
  const {
    draft,
    tag,
    terminatingHopIdx,
    terminatingNode,
    nodesById,
    existingChains,
    editingChainId,
    issues,
  } = params;

  const draftDirect = terminatingHopIdx === 0;
  const draftTransitFamily = terminatingHopIdx > 0 ? draft.hops[terminatingHopIdx]?.transitFamily : undefined;
  let draftProxyV2: boolean | null = null;
  if (terminatingHopIdx > 0) {
    const prev = draft.hops[terminatingHopIdx - 1];
    if (prev?.kind === 'node' && prev.nodeId !== null) {
      const prevNode = nodesById.get(prev.nodeId);
      if (prevNode && getNodeCoreType(prevNode) === 'haproxy') {
        draftProxyV2 = parseHAProxyCoreConfig(prevNode).sendProxyV2;
      }
    }
  }

  for (const other of existingChains) {
    if (!other.enabled || other.egress_mode === 'blackhole' || other.id === editingChainId) continue;
    if ((other.client_inbound_tag ?? '').trim() !== tag) continue;

    const sorted = [...other.hops].sort((a, b) => a.hop_order - b.hop_order);
    const otherTermIdx = resolveTerminatingIdxRaw(
      sorted.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
      nodesById,
    );
    if (otherTermIdx < 0 || sorted[otherTermIdx]?.node_id !== terminatingNode.id) continue;

    const otherDirect = otherTermIdx === 0;
    const otherTransitFamily = otherTermIdx > 0 ? sorted[otherTermIdx]?.transit_family : undefined;

    if (
      (draftDirect && !otherDirect && otherTransitFamily !== 'wg0') ||
      (!draftDirect && otherDirect && draftTransitFamily !== 'wg0')
    ) {
      issues.push({
        field: 'clientInboundTag',
        severity: 'error',
        message: `Named inbound "${tag}" on ${terminatingNode.name} cannot mix direct ingress and non-wg0 HAProxy relay (conflicts with chain "${other.name}").`,
      });
      return;
    }

    if (!draftDirect && !otherDirect && draftProxyV2 !== null) {
      const otherPrev = sorted[otherTermIdx - 1];
      if (otherPrev?.kind === 'node' && otherPrev.node_id !== null) {
        const otherPrevNode = nodesById.get(otherPrev.node_id);
        if (otherPrevNode && getNodeCoreType(otherPrevNode) === 'haproxy') {
          const otherProxyV2 = parseHAProxyCoreConfig(otherPrevNode).sendProxyV2;
          if (otherProxyV2 !== draftProxyV2) {
            issues.push({
              field: 'clientInboundTag',
              severity: 'error',
              message: `Named inbound "${tag}" on ${terminatingNode.name} cannot mix HAProxy send_proxy_v2=true and false (conflicts with chain "${other.name}").`,
            });
            return;
          }
        }
      }
    }
  }
}
