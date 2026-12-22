import type { Schemas } from '@/api/types';
import type { ChainDraft, ChainHopDraft, GraphValidationIssue } from './chainDraft';
import { getNodeCoreType } from './chainDraft';

export function validateHopFallbackTransitInbound(params: {
  hopIndex: number;
  hop: ChainHopDraft;
  node: Schemas['NodeDTO'];
  prevNode?: Schemas['NodeDTO'];
  terminatingHopIdx: number;
  primaryDescriptor: Schemas['TransitInboundDescriptor'] | null;
  resolveTransitInbound: (
    node: Schemas['NodeDTO'],
    tag: string,
  ) => Schemas['TransitInboundDescriptor'] | null;
  isCompatibleSingboxToXray: (transport: string) => boolean;
  issues: GraphValidationIssue[];
}): void {
  const {
    hopIndex,
    hop,
    node,
    prevNode,
    terminatingHopIdx,
    primaryDescriptor,
    resolveTransitInbound,
    isCompatibleSingboxToXray,
    issues,
  } = params;
  const fbTag = hop.fallbackTransitInboundTag.trim();
  if (fbTag === '') return;

  if (hopIndex === 0) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop 0 (${node.name}): Entry hop must not specify a backup transit inbound tag.`,
    });
    return;
  }
  if (hop.transitFamily === 'wg0') {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound tag must be empty when transit family is wg0.`,
    });
    return;
  }
  if (terminatingHopIdx !== -1 && hopIndex <= terminatingHopIdx) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound tag is only valid after client termination.`,
    });
    return;
  }

  const fbDesc = resolveTransitInbound(node, fbTag);
  if (!fbDesc) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbTag}" does not exist on ${node.name}.`,
    });
    return;
  }
  if (!fbDesc.enabled) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbDesc.tag}" is disabled on ${node.name}.`,
    });
    return;
  }
  if (primaryDescriptor && fbDesc.tag === primaryDescriptor.tag) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbTag}" must differ from the primary transit inbound.`,
    });
    return;
  }
  if (
    prevNode &&
    getNodeCoreType(prevNode) === 'xray' &&
    getNodeCoreType(node) === 'singbox' &&
    fbDesc.protocol.trim().toLowerCase() === 'anytls'
  ) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Xray (${prevNode.name}) → sing-box (${node.name}) cannot use backup AnyTLS transit inbound "${fbDesc.tag}". AnyTLS transit is supported only on sing-box → sing-box edges.`,
    });
    return;
  }
  if (
    prevNode &&
    getNodeCoreType(prevNode) === 'singbox' &&
    getNodeCoreType(node) === 'xray' &&
    !isCompatibleSingboxToXray(fbDesc.transport)
  ) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): sing-box (${prevNode.name}) → Xray (${node.name}) cannot use backup transit inbound "${fbDesc.tag}" (${fbDesc.transport}). Select a vision, ws, or grpc transit inbound.`,
    });
  }
}

export function validateFallbackTransitEndpoint(params: {
  draft: ChainDraft;
  hopIndex: number;
  hop: ChainHopDraft;
  node: Schemas['NodeDTO'];
  resolveTransitInbound: (
    node: Schemas['NodeDTO'],
    tag: string,
  ) => Schemas['TransitInboundDescriptor'] | null;
  issues: GraphValidationIssue[];
}): void {
  const { draft, hopIndex, hop, node, resolveTransitInbound, issues } = params;
  if (!draft.enabled || draft.egressMode === 'blackhole' || hopIndex === 0 || hop.transitFamily === 'wg0') {
    return;
  }
  const fbTag = hop.fallbackTransitInboundTag.trim();
  if (fbTag === '') return;

  const fbDesc = resolveTransitInbound(node, fbTag);
  if (!fbDesc || !fbDesc.enabled) return;

  const fbSecMode = fbDesc.security_mode ?? 'reality';
  const fbCdnHost = (fbDesc.cdn_host ?? '').trim();
  const usesDomainOrCdnDial =
    (!node.core_type || node.core_type === 'xray' || node.core_type === 'singbox') &&
    (fbSecMode === 'none' || fbCdnHost !== '');
  if (usesDomainOrCdnDial) {
    const effectiveDialHost = fbCdnHost || (node.public_domain ?? '').trim();
    if (!effectiveDialHost) {
      issues.push({
        hopIndex,
        severity: 'error',
        message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbTag}" requires transit_cdn_host or public_domain on ${node.name}.`,
      });
    }
    return;
  }
  const fbFamily =
    hop.transitFamily === 'ipv6_prefer' || hop.transitFamily === 'ipv4_prefer' ? 'ipv4' : hop.transitFamily;
  if (fbFamily === 'ipv4' && !(node.public_ipv4 ?? '').trim()) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbTag}" requires public_ipv4 on ${node.name}.`,
    });
  }
  if (fbFamily === 'ipv6' && !(node.public_ipv6 ?? '').trim()) {
    issues.push({
      hopIndex,
      severity: 'error',
      message: `Hop ${hopIndex} (${node.name}): Backup transit inbound "${fbTag}" requires public_ipv6 on ${node.name}.`,
    });
  }
}
