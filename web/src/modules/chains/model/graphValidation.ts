import type { ChainDTO, ChainHopKind, GatewayDTO, NodeDTO } from '@/api/types';
import type {
  ChainDraft,
  ChainHopRole,
  GraphAnalysis,
  GraphSummaryDescriptor,
  GraphValidationIssue,
} from './chainDraft';
import { MAX_CHAIN_HOPS, draftFromChain, getNodeCoreType, isNodeCoreConfiguredForChain } from './chainDraft';
import { validateChainClientInbound } from './clientInboundValidation';
import { resolveTerminatingHopIdx, validateHAProxySharedPorts } from './haproxyValidation';
import { validateSNIMuxEntryPort } from './sniMuxValidation';
import { resolveEffectiveNodeTransitInbound, validateHopTransitInbounds } from './transitInboundValidation';

export { resolveTerminatingHopIdx } from './haproxyValidation';
export { createEmptyDraft, getHopGatewayOptions, getHopNodeOptions } from './hopOptions';

const SAFE_CHAIN_NAME_RE = /^[A-Za-z0-9_.-]+$/;

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function computeHopRoles(
  hops: ReadonlyArray<{ kind: ChainHopKind; nodeId: number | null }>,
  nodesById: ReadonlyMap<number, NodeDTO>,
  terminatingHopIdx: number,
): ChainHopRole[] {
  return hops.map((hop, idx) => {
    if (hop.kind === 'gateway') {
      return 'egress';
    }
    const node = hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
    if (getNodeCoreType(node) === 'haproxy') {
      return terminatingHopIdx < 0 || idx < terminatingHopIdx ? 'entry_relay' : 'egress';
    }
    if (idx === terminatingHopIdx) {
      return 'client_termination';
    }
    return 'egress';
  });
}

export interface AnalyzeChainOptions {
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains?: ChainDTO[];
  editingChainId?: number | null;
}

function validateMetadata(
  draft: ChainDraft,
  gatewaysById: ReadonlyMap<number, GatewayDTO>,
  issues: GraphValidationIssue[],
): void {
  const trimmedName = draft.name.trim();
  if (!trimmedName) {
    issues.push({ field: 'name', severity: 'error', message: 'Chain name is required.' });
  } else if (trimmedName.length > 128) {
    issues.push({
      field: 'name',
      severity: 'error',
      message: 'Chain name must be 128 characters or fewer.',
    });
  } else if (!SAFE_CHAIN_NAME_RE.test(trimmedName) || hasControlChars(trimmedName)) {
    issues.push({
      field: 'name',
      severity: 'error',
      message: 'Chain name may only contain letters, digits, ".", "_", and "-" (no spaces or slashes).',
    });
  }

  const trimmedLabel = draft.label.trim();
  if (trimmedLabel.length > 64 || hasControlChars(trimmedLabel) || /[\r\n\t]/.test(trimmedLabel)) {
    issues.push({
      field: 'label',
      severity: 'error',
      message: 'Display label must be 64 printable characters or fewer.',
    });
  }

  if (!Number.isInteger(draft.entryPort) || draft.entryPort < 0 || draft.entryPort > 65535) {
    issues.push({
      field: 'entryPort',
      severity: 'error',
      message: 'Entry port must be an integer between 0 (auto) and 65535.',
    });
  }

  if (draft.egressMode === 'gateway') {
    if (draft.gatewayId === null || draft.gatewayId <= 0) {
      issues.push({
        field: 'gatewayId',
        severity: 'error',
        message: 'Select an egress gateway when Egress Mode is Gateway.',
      });
    } else if (!gatewaysById.has(draft.gatewayId)) {
      issues.push({
        field: 'gatewayId',
        severity: 'error',
        message: `Egress gateway #${draft.gatewayId} was not found.`,
      });
    }
  } else if (draft.gatewayId !== null) {
    issues.push({
      field: 'gatewayId',
      severity: 'error',
      message: 'Chain-level gateway_id is only permitted when Egress Mode is Gateway.',
    });
  }
}

function validateHops(
  draft: ChainDraft,
  nodesById: ReadonlyMap<number, NodeDTO>,
  gatewaysById: ReadonlyMap<number, GatewayDTO>,
  issues: GraphValidationIssue[],
): void {
  const pushError = (message: string, target: { hopIndex?: number; field?: string }) =>
    issues.push({ ...target, severity: 'error', message });

  if (draft.hops.length < 1 || draft.hops.length > MAX_CHAIN_HOPS) {
    pushError(`Chain must contain between 1 and ${MAX_CHAIN_HOPS} hops (currently ${draft.hops.length}).`, {
      field: 'hops',
    });
  }

  const seenNodes = new Map<number, number>();
  const seenGateways = new Map<number, number>();

  for (let i = 0; i < draft.hops.length; i += 1) {
    const hop = draft.hops[i];
    if (!hop) continue;

    if (i === 0 && hop.kind !== 'node') {
      pushError('Hop 0 must be a managed node.', { hopIndex: i });
    }

    if (hop.kind === 'gateway') {
      if (hop.nodeId !== null)
        pushError(`Hop ${i}: Gateway hop must not specify a node_id.`, { hopIndex: i });
      if (hop.gatewayId === null || hop.gatewayId <= 0) {
        pushError(`Hop ${i}: Select a gateway.`, { hopIndex: i });
      } else {
        if (!gatewaysById.has(hop.gatewayId)) {
          pushError(`Hop ${i}: Gateway #${hop.gatewayId} was not found.`, { hopIndex: i });
        }
        const prevIdx = seenGateways.get(hop.gatewayId);
        if (prevIdx !== undefined) {
          pushError(`Hop ${i}: Duplicate gateway_id (already used at Hop ${prevIdx}).`, { hopIndex: i });
        } else {
          seenGateways.set(hop.gatewayId, i);
        }
        if (draft.egressMode === 'gateway' && draft.gatewayId === hop.gatewayId) {
          pushError(`Hop ${i}: Gateway hop cannot duplicate the chain egress gateway.`, { hopIndex: i });
        }
      }
      if (hop.transitFamily !== 'auto') {
        pushError(`Hop ${i}: Gateway hop transit family must be 'auto'.`, { hopIndex: i });
      }
      if (hop.transitUuid.trim() !== '') {
        pushError(`Hop ${i}: Gateway hop must not set a transit_uuid.`, { hopIndex: i });
      }
      continue;
    }

    if (hop.gatewayId !== null) {
      pushError(`Hop ${i}: Node hop must not specify a gateway_id.`, { hopIndex: i });
    }
    if (hop.nodeId === null || hop.nodeId <= 0) {
      pushError(`Hop ${i}: Select a managed node.`, { hopIndex: i });
      continue;
    }

    const prevNodeIdx = seenNodes.get(hop.nodeId);
    if (prevNodeIdx !== undefined) {
      pushError(`Hop ${i}: Duplicate node_id (already used at Hop ${prevNodeIdx}).`, { hopIndex: i });
    } else {
      seenNodes.set(hop.nodeId, i);
    }

    const node = nodesById.get(hop.nodeId);
    if (!node) {
      pushError(`Hop ${i}: Node #${hop.nodeId} was not found.`, { hopIndex: i });
      continue;
    }

    if (!isNodeCoreConfiguredForChain(node)) {
      pushError(`Hop ${i} (${node.name}): Configure a core on this node first (core_type is none).`, {
        hopIndex: i,
      });
    }

    if (draft.enabled && !node.enabled) {
      pushError(`Hop ${i} (${node.name}): Node is disabled; enable the node or disable this chain.`, {
        hopIndex: i,
      });
    }

    if (hop.transitFamily === 'auto') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Node hop transit family must be ipv4, ipv6, ipv6_prefer, ipv4_prefer, or Private / Overlay (wg0).`,
      });
    }

    const prevHop = i > 0 ? draft.hops[i - 1] : undefined;
    if (i > 0 && prevHop?.kind === 'gateway' && hop.transitFamily === 'wg0') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Private / Overlay transit cannot immediately follow a gateway hop.`,
      });
    }

    if (draft.enabled && draft.egressMode !== 'blackhole') {
      if (i === 0) {
        if (!(node.public_ipv4 ?? '').trim() && !(node.public_ipv6 ?? '').trim()) {
          issues.push({
            hopIndex: 0,
            severity: 'error',
            message: `Hop 0 (${node.name}): Entry node requires a public IPv4 or IPv6 address.`,
          });
        }
      } else {
        const tf = hop.transitFamily;
        const needV4 = tf === 'ipv4' || tf === 'ipv6_prefer' || tf === 'ipv4_prefer';
        const needV6 = tf === 'ipv6' || tf === 'ipv6_prefer' || tf === 'ipv4_prefer';
        const prevNode =
          prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
        const selectedTransit = resolveEffectiveNodeTransitInbound({
          prevNode,
          targetNode: node,
          transitFamily: tf,
          tag: hop.transitInboundTag,
        }).descriptor;
        const transitSecMode = selectedTransit?.security_mode ?? 'reality';
        const transitCdnHost = (selectedTransit?.cdn_host ?? '').trim();
        const usesDomainOrCdnDial =
          (!node.core_type || node.core_type === 'xray' || node.core_type === 'singbox') &&
          (transitSecMode === 'none' || transitCdnHost !== '');
        const effectiveDialHost = transitCdnHost || (node.public_domain ?? '').trim();

        if (usesDomainOrCdnDial && tf !== 'wg0') {
          if (!effectiveDialHost) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ${transitSecMode === 'none' ? 'none' : 'CDN'} transit requires transit_cdn_host or public_domain on ${node.name}.`,
            });
          }
        } else {
          if (needV4 && !(node.public_ipv4 ?? '').trim()) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ${tf} transit requires public_ipv4 on ${node.name}.`,
            });
          }
          if (needV6 && !(node.public_ipv6 ?? '').trim()) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ${tf} transit requires public_ipv6 on ${node.name}.`,
            });
          }
        }
        if (prevHop?.kind === 'node' && prevHop.nodeId !== null) {
          const prevNode = nodesById.get(prevHop.nodeId);
          if (
            prevNode &&
            (tf === 'ipv6_prefer' || tf === 'ipv4_prefer') &&
            !(prevNode.public_ipv4 ?? '').trim()
          ) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ${tf} transit also requires public_ipv4 on preceding node ${prevNode.name}.`,
            });
          }
          if (prevNode && needV6 && !(prevNode.public_ipv6 ?? '').trim()) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ${tf} transit also requires public_ipv6 on preceding node ${prevNode.name}.`,
            });
          }
        }
        if (tf === 'wg0' && !(node.wg_ip ?? '').trim()) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${node.name}): Private / Overlay transit requires a Private / Overlay IP on ${node.name}.`,
          });
        }
      }
    }
  }
}

export function analyzeChainDraft(draft: ChainDraft, options: AnalyzeChainOptions): GraphAnalysis {
  const issues: GraphValidationIssue[] = [];
  const nodesById = new Map<number, NodeDTO>(options.nodes.map((n) => [n.id, n]));
  const gatewaysById = new Map<number, GatewayDTO>(options.gateways.map((g) => [g.id, g]));

  validateMetadata(draft, gatewaysById, issues);
  validateHops(draft, nodesById, gatewaysById, issues);

  const terminatingHopIdx = resolveTerminatingHopIdx(draft.hops, nodesById);
  const hopRoles = computeHopRoles(draft.hops, nodesById, terminatingHopIdx);
  const terminatingHop = terminatingHopIdx >= 0 ? draft.hops[terminatingHopIdx] : undefined;
  const terminatingNode =
    terminatingHop && terminatingHop.nodeId !== null ? (nodesById.get(terminatingHop.nodeId) ?? null) : null;

  if (draft.egressMode !== 'blackhole') {
    if (draft.hops.length > 0 && terminatingHopIdx === -1) {
      issues.push({
        field: 'hops',
        severity: 'error',
        message: 'Chain requires at least one Xray or sing-box node to terminate client sessions.',
      });
    }

    for (let i = 0; i < draft.hops.length; i += 1) {
      const hop = draft.hops[i];
      if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
      const node = nodesById.get(hop.nodeId);
      if (!node || getNodeCoreType(node) !== 'haproxy') continue;

      if (i === draft.hops.length - 1) {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): HAProxy passthrough node cannot be the egress/last hop.`,
        });
      }
      if (terminatingHopIdx !== -1 && i > terminatingHopIdx) {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): HAProxy node cannot follow terminating hop ${terminatingHopIdx}.`,
        });
      }
      const nextHop = i + 1 < draft.hops.length ? draft.hops[i + 1] : undefined;
      if (nextHop && nextHop.kind === 'gateway') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i} (${node.name}): Gateway hop cannot immediately follow an HAProxy node.`,
        });
      }
    }

    validateSNIMuxEntryPort(draft, terminatingHopIdx, terminatingNode, issues);
    validateHopTransitInbounds({ draft, nodesById, terminatingHopIdx, issues });
    validateChainClientInbound({
      draft,
      terminatingHopIdx,
      terminatingNode,
      nodesById,
      existingChains: options.existingChains ?? [],
      editingChainId: options.editingChainId,
      issues,
    });
  }

  if (
    draft.enabled &&
    draft.egressMode !== 'blackhole' &&
    terminatingNode !== null &&
    issues.every((it) => it.severity !== 'error')
  ) {
    validateHAProxySharedPorts(
      draft,
      terminatingNode,
      nodesById,
      options.existingChains ?? [],
      options.editingChainId,
      issues,
    );
  }

  const hasErrors = issues.some((issue) => issue.severity === 'error');
  const hasWarnings = issues.some((issue) => issue.severity === 'warning');

  let summary = '';
  let summaryDescriptor: GraphSummaryDescriptor;
  if (hasErrors) {
    const firstError = issues.find((issue) => issue.severity === 'error')?.message;
    summary = firstError ?? 'Routing graph validation failed.';
    summaryDescriptor = { kind: 'error', message: firstError };
  } else if (!draft.enabled) {
    summary = 'Chain is disabled; structural draft verified without updating live nodes.';
    summaryDescriptor = { kind: 'disabled' };
  } else if (draft.egressMode === 'blackhole') {
    summary = 'Blackhole drop mode active · Client sessions sink at egress without forwarding.';
    summaryDescriptor = { kind: 'blackhole' };
  } else {
    const relayIdx = hopRoles.findIndex((r, idx) => r === 'entry_relay' && idx < terminatingHopIdx);
    const relayHop = relayIdx >= 0 ? draft.hops[relayIdx] : undefined;
    const relayNode = relayHop?.nodeId != null ? nodesById.get(relayHop.nodeId) : undefined;
    const termName = terminatingNode ? terminatingNode.name : `Hop ${terminatingHopIdx}`;
    summary =
      relayIdx >= 0
        ? `Routing graph valid · Entry relay ${relayNode?.name ?? `Hop ${relayIdx}`} feeds client termination ${termName} · Automatic rollback ready`
        : `Routing graph valid · Client traffic terminates at ${termName} · Automatic rollback ready`;
    summaryDescriptor =
      relayIdx >= 0
        ? {
            kind: 'valid_with_relay',
            relayName: relayNode?.name,
            relayIndex: relayIdx,
            termName: terminatingNode?.name,
            termIndex: terminatingHopIdx,
          }
        : {
            kind: 'valid_direct',
            termName: terminatingNode?.name,
            termIndex: terminatingHopIdx,
          };
  }

  return {
    valid: !hasErrors,
    hasErrors,
    hasWarnings,
    issues,
    terminatingHopIdx,
    terminatingNode,
    hopRoles,
    summary,
    summaryDescriptor,
  };
}

export function analyzeChainDTO(chain: ChainDTO, options: AnalyzeChainOptions): GraphAnalysis {
  return analyzeChainDraft(draftFromChain(chain), {
    ...options,
    editingChainId: chain.id,
  });
}
