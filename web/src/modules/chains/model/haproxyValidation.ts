import type { Schemas } from '@/api/types';
import type { ChainDraft, GraphValidationIssue } from './chainDraft';
import {
  getNodeCoreType,
  isClientTerminatingCore,
  isNodeCoreConfiguredForChain,
  parseHAProxyCoreConfig,
} from './chainDraft';
import { getEffectiveInboundSNI, getInboundAcceptProxyProtocol } from './clientInboundValidation';

export function resolveTerminatingHopIdx(
  hops: ReadonlyArray<{ kind: 'node' | 'gateway'; nodeId: number | null }>,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): number {
  for (let i = 0; i < hops.length; i += 1) {
    const hop = hops[i];
    if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
    const node = nodesById.get(hop.nodeId);
    if (isNodeCoreConfiguredForChain(node) && getNodeCoreType(node) !== 'haproxy') {
      return i;
    }
  }
  return -1;
}

export function validateHAProxySharedPorts(
  draft: ChainDraft,
  terminatingNode: Schemas['NodeDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  existingChains: readonly Schemas['ChainDTO'][],
  editingChainId: number | null | undefined,
  issues: GraphValidationIssue[],
): void {
  const trimmedName = draft.name.trim();
  for (let i = 0; i < draft.hops.length; i += 1) {
    const hop = draft.hops[i];
    if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
    const haNode = nodesById.get(hop.nodeId);
    if (!haNode || getNodeCoreType(haNode) !== 'haproxy' || haNode.config_mode === 'raw') {
      continue;
    }

    const haCfg = parseHAProxyCoreConfig(haNode);
    const effectivePort = draft.entryPort > 0 ? draft.entryPort : haCfg.defaultListenPort;

    const nextHop = draft.hops[i + 1];
    if (nextHop && nextHop.kind === 'node' && nextHop.nodeId !== null) {
      const nextNode = nodesById.get(nextHop.nodeId);
      if (nextNode && isClientTerminatingCore(getNodeCoreType(nextNode))) {
        const downstreamAccept = getInboundAcceptProxyProtocol(
          nextNode,
          draft.clientInboundTag,
          haCfg.sendProxyV2,
        );
        if (haCfg.sendProxyV2 && !downstreamAccept) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            code: 'haproxyProxyV2MismatchOn',
            vars: { hop: i, node: haNode.name, target: nextNode.name },
            message: `Hop ${i} (${haNode.name}): send_proxy_v2=true conflicts with downstream ${nextNode.name} (accept_proxy_protocol=false).`,
          });
        } else if (!haCfg.sendProxyV2 && downstreamAccept) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            code: 'haproxyProxyV2MismatchOff',
            vars: { hop: i, node: haNode.name, target: nextNode.name },
            message: `Hop ${i} (${haNode.name}): send_proxy_v2=false conflicts with downstream ${nextNode.name} (requires accept_proxy_protocol=true).`,
          });
        }
      }
    }

    let draftUpstreamProxyV2 = false;
    if (i > 0) {
      const prev = draft.hops[i - 1];
      if (prev?.kind === 'node' && prev.nodeId !== null) {
        const prevNode = nodesById.get(prev.nodeId);
        if (prevNode && getNodeCoreType(prevNode) === 'haproxy') {
          draftUpstreamProxyV2 = parseHAProxyCoreConfig(prevNode).sendProxyV2;
        }
      }
    }

    const sharedEdges: Array<{
      chainId: number | 'draft';
      chainName: string;
      sni: string;
      upstreamProxyV2: boolean;
    }> = [
      {
        chainId: 'draft',
        chainName: trimmedName || 'draft',
        sni: getEffectiveInboundSNI(terminatingNode, draft.clientInboundTag),
        upstreamProxyV2: draftUpstreamProxyV2,
      },
    ];

    for (const other of existingChains) {
      if (!other.enabled || other.egress_mode === 'blackhole' || other.id === editingChainId) continue;
      const sortedOther = [...other.hops].sort((a, b) => a.hop_order - b.hop_order);
      const otherHopIdx = sortedOther.findIndex((h) => h.kind === 'node' && h.node_id === haNode.id);
      if (otherHopIdx === -1) continue;

      const otherEffectivePort = other.entry_port > 0 ? other.entry_port : haCfg.defaultListenPort;
      if (otherEffectivePort !== effectivePort) continue;

      const otherTermIdx = resolveTerminatingHopIdx(
        sortedOther.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
        nodesById,
      );
      const otherTermNode =
        otherTermIdx >= 0 && sortedOther[otherTermIdx]?.node_id != null
          ? nodesById.get(sortedOther[otherTermIdx].node_id)
          : undefined;

      let otherUpstreamProxyV2 = false;
      if (otherHopIdx > 0) {
        const prevOther = sortedOther[otherHopIdx - 1];
        if (prevOther?.kind === 'node' && prevOther.node_id !== null) {
          const prevOtherNode = nodesById.get(prevOther.node_id);
          if (prevOtherNode && getNodeCoreType(prevOtherNode) === 'haproxy') {
            otherUpstreamProxyV2 = parseHAProxyCoreConfig(prevOtherNode).sendProxyV2;
          }
        }
      }

      sharedEdges.push({
        chainId: other.id,
        chainName: other.name,
        sni: getEffectiveInboundSNI(otherTermNode, other.client_inbound_tag),
        upstreamProxyV2: otherUpstreamProxyV2,
      });
    }

    if (sharedEdges.length > 1) {
      if (sharedEdges.some((e) => e.upstreamProxyV2 !== draftUpstreamProxyV2)) {
        issues.push({
          hopIndex: i,
          severity: 'error',
          code: 'haproxyMixedProxyV2Port',
          vars: { hop: i, node: haNode.name, port: effectivePort },
          message: `Hop ${i} (${haNode.name}): Port :${effectivePort} mixes upstream send_proxy_v2 and plain TCP chains.`,
        });
      }
      if (haCfg.sniRoutingMode === 'off') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          code: 'haproxySniRoutingDisabledPort',
          vars: { hop: i, node: haNode.name, port: effectivePort },
          message: `Hop ${i} (${haNode.name}): Port :${effectivePort} is already used by another chain and sni_routing_mode=off.`,
        });
      }
    }

    if (haCfg.sniRoutingMode === 'always' || (haCfg.sniRoutingMode === 'auto' && sharedEdges.length > 1)) {
      const draftSNI = getEffectiveInboundSNI(terminatingNode, draft.clientInboundTag);
      if (!draftSNI) {
        const targetLabel = draft.clientInboundTag.trim()
          ? `${terminatingNode.name} (${draft.clientInboundTag.trim()})`
          : terminatingNode.name;
        issues.push({
          hopIndex: i,
          severity: 'error',
          code: 'haproxySniRequired',
          vars: { hop: i, node: haNode.name, port: effectivePort, target: targetLabel },
          message: `Hop ${i} (${haNode.name}): SNI routing on :${effectivePort} requires non-empty SNI on ${terminatingNode.name}${draft.clientInboundTag.trim() ? ` (inbound "${draft.clientInboundTag.trim()}")` : ''}.`,
        });
      } else {
        const lower = draftSNI.toLowerCase();
        const duplicate = sharedEdges.find((e) => e.chainId !== 'draft' && e.sni.toLowerCase() === lower);
        if (duplicate) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            code: 'haproxyDuplicateSni',
            vars: {
              hop: i,
              node: haNode.name,
              sni: draftSNI,
              port: effectivePort,
              chain: duplicate.chainName,
            },
            message: `Hop ${i} (${haNode.name}): Duplicate SNI "${draftSNI}" on port :${effectivePort} (conflicts with chain "${duplicate.chainName}").`,
          });
        }
      }
    }
  }
}
