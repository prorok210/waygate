import type {
  ChainDTO,
  ChainEgressMode,
  ChainHopInput,
  ChainHopKind,
  ChainHopTransitFamily,
  CreateChainRequest,
  GatewayDTO,
  NodeDTO,
  PatchChainRequest,
} from '../../api/types';

export const MAX_CHAIN_HOPS = 16;

export type ChainHopRole = 'entry_relay' | 'client_termination' | 'egress';

export interface ChainHopDraft {
  clientKey: string;
  kind: ChainHopKind;
  nodeId: number | null;
  gatewayId: number | null;
  transitFamily: ChainHopTransitFamily;
  transitUuid: string;
}

export interface ChainDraft {
  name: string;
  label: string;
  entryPort: number;
  egressMode: ChainEgressMode;
  gatewayId: number | null;
  enabled: boolean;
  hops: ChainHopDraft[];
}

export interface GraphValidationIssue {
  hopIndex?: number;
  field?: string;
  severity: 'error' | 'warning';
  message: string;
}

export interface GraphAnalysis {
  valid: boolean;
  hasErrors: boolean;
  hasWarnings: boolean;
  issues: GraphValidationIssue[];
  terminatingHopIdx: number;
  terminatingNode: NodeDTO | null;
  hopRoles: ChainHopRole[];
  summary: string;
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

export function getNodeCoreType(node: NodeDTO | null | undefined): 'xray' | 'haproxy' {
  const raw = (node?.core_type ?? 'xray').trim().toLowerCase();
  return raw === 'haproxy' ? 'haproxy' : 'xray';
}

export function parseHAProxyCoreConfig(node: NodeDTO | null | undefined): HAProxyCoreConfigView {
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

export function getEffectiveNodeSNI(node: NodeDTO | null | undefined): string {
  if (!node) return '';
  const direct = node.reality_sni.trim();
  if (direct) return direct;
  const fromCore = node.core_config?.reality_sni;
  return typeof fromCore === 'string' ? fromCore.trim() : '';
}

export function getXrayAcceptProxyProtocol(node: NodeDTO | null | undefined, fallback: boolean): boolean {
  if (!node) return fallback;
  const sockopt = node.core_config?.sockopt;
  if (typeof sockopt === 'object' && sockopt !== null && 'accept_proxy_protocol' in sockopt) {
    const val = (sockopt as { accept_proxy_protocol?: unknown }).accept_proxy_protocol;
    if (typeof val === 'boolean') return val;
  }
  return fallback;
}

export function draftFromChain(chain: ChainDTO): ChainDraft {
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  return {
    name: chain.name,
    label: chain.label ?? '',
    entryPort: chain.entry_port,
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
      transitUuid: hop.kind === 'node' ? hop.transit_uuid : '',
    })),
  };
}

export function createEmptyDraft(nodes: NodeDTO[], seq = 1): ChainDraft {
  const baseDraft: ChainDraft = {
    name: '',
    label: '',
    entryPort: 0,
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

export function isDraftDirty(draft: ChainDraft, initial: ChainDraft): boolean {
  if (
    draft.name !== initial.name ||
    draft.label !== initial.label ||
    draft.entryPort !== initial.entryPort ||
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
      a.transitUuid !== b.transitUuid
    ) {
      return true;
    }
  }
  return false;
}

export function resolveTerminatingHopIdx(
  hops: ReadonlyArray<{ kind: ChainHopKind; nodeId: number | null }>,
  nodesById: ReadonlyMap<number, NodeDTO>,
): number {
  for (let i = 0; i < hops.length; i += 1) {
    const hop = hops[i];
    if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
    const node = nodesById.get(hop.nodeId);
    if (getNodeCoreType(node) !== 'haproxy') {
      return i;
    }
  }
  return -1;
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
      return 'entry_relay';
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

export function analyzeChainDraft(draft: ChainDraft, options: AnalyzeChainOptions): GraphAnalysis {
  const issues: GraphValidationIssue[] = [];
  const nodesById = new Map<number, NodeDTO>();
  for (const node of options.nodes) {
    nodesById.set(node.id, node);
  }
  const gatewaysById = new Map<number, GatewayDTO>();
  for (const gw of options.gateways) {
    gatewaysById.set(gw.id, gw);
  }

  // 1. Metadata validation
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

  // 2. Hop count & Hop 0 invariant
  if (draft.hops.length < 1 || draft.hops.length > MAX_CHAIN_HOPS) {
    issues.push({
      field: 'hops',
      severity: 'error',
      message: `Chain must contain between 1 and ${MAX_CHAIN_HOPS} hops (currently ${draft.hops.length}).`,
    });
  }

  const seenNodes = new Map<number, number>();
  const seenGateways = new Map<number, number>();

  for (let i = 0; i < draft.hops.length; i += 1) {
    const hop = draft.hops[i];
    if (!hop) continue;

    if (i === 0 && hop.kind !== 'node') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: 'Hop 0 must be a managed node.',
      });
    }

    if (hop.kind === 'gateway') {
      if (hop.nodeId !== null) {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Gateway hop must not specify a node_id.`,
        });
      }
      if (hop.gatewayId === null || hop.gatewayId <= 0) {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Select a gateway.`,
        });
      } else {
        if (!gatewaysById.has(hop.gatewayId)) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i}: Gateway #${hop.gatewayId} was not found.`,
          });
        }
        const prevIdx = seenGateways.get(hop.gatewayId);
        if (prevIdx !== undefined) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i}: Duplicate gateway_id (already used at Hop ${prevIdx}).`,
          });
        } else {
          seenGateways.set(hop.gatewayId, i);
        }
        if (draft.egressMode === 'gateway' && draft.gatewayId === hop.gatewayId) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i}: Gateway hop cannot duplicate the chain egress gateway.`,
          });
        }
      }

      if (hop.transitFamily !== 'auto') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Gateway hop transit family must be 'auto'.`,
        });
      }
      if (hop.transitUuid.trim() !== '') {
        issues.push({
          hopIndex: i,
          severity: 'error',
          message: `Hop ${i}: Gateway hop must not set a transit_uuid.`,
        });
      }
      continue;
    }

    // Node hop
    if (hop.gatewayId !== null) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i}: Node hop must not specify a gateway_id.`,
      });
    }

    if (hop.nodeId === null || hop.nodeId <= 0) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i}: Select a managed node.`,
      });
      continue;
    }

    const prevNodeIdx = seenNodes.get(hop.nodeId);
    if (prevNodeIdx !== undefined) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i}: Duplicate node_id (already used at Hop ${prevNodeIdx}).`,
      });
    } else {
      seenNodes.set(hop.nodeId, i);
    }

    const node = nodesById.get(hop.nodeId);
    if (!node) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i}: Node #${hop.nodeId} was not found.`,
      });
      continue;
    }

    if (draft.enabled && !node.enabled) {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Node is disabled; enable the node or disable this chain.`,
      });
    }

    if (hop.transitFamily === 'auto') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): Node hop transit family must be ipv4, ipv6, or wg0.`,
      });
    }

    const prevHop = i > 0 ? draft.hops[i - 1] : undefined;
    if (i > 0 && prevHop?.kind === 'gateway' && hop.transitFamily === 'wg0') {
      issues.push({
        hopIndex: i,
        severity: 'error',
        message: `Hop ${i} (${node.name}): wg0 transit cannot immediately follow a gateway hop.`,
      });
    }

    // IP readiness checks (only enforced for enabled non-blackhole chains)
    if (draft.enabled && draft.egressMode !== 'blackhole') {
      if (i === 0) {
        if (!node.public_ipv4.trim() && !node.public_ipv6.trim()) {
          issues.push({
            hopIndex: 0,
            severity: 'error',
            message: `Hop 0 (${node.name}): Entry node requires a public IPv4 or IPv6 address.`,
          });
        }
      } else {
        if (hop.transitFamily === 'ipv4' && !node.public_ipv4.trim()) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${node.name}): ipv4 transit requires public_ipv4 on ${node.name}.`,
          });
        }
        if (hop.transitFamily === 'ipv6') {
          if (!node.public_ipv6.trim()) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${node.name}): ipv6 transit requires public_ipv6 on ${node.name}.`,
            });
          }
          if (prevHop?.kind === 'node' && prevHop.nodeId !== null) {
            const prevNode = nodesById.get(prevHop.nodeId);
            if (prevNode && !prevNode.public_ipv6.trim()) {
              issues.push({
                hopIndex: i,
                severity: 'error',
                message: `Hop ${i} (${node.name}): ipv6 transit also requires public_ipv6 on preceding node ${prevNode.name}.`,
              });
            }
          }
        }
        if (hop.transitFamily === 'wg0' && !node.wg_ip.trim()) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${node.name}): wg0 transit requires wg_ip on ${node.name}.`,
          });
        }
      }
    }
  }

  // 3. Terminating hop & HAProxy placement checks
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
        message: 'Chain requires at least one Xray node to terminate client sessions.',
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
  }

  // 4. HAProxy shared (nodeId, port) SNI & ProxyV2 consistency across enabled cluster chains
  if (
    draft.enabled &&
    draft.egressMode !== 'blackhole' &&
    terminatingNode !== null &&
    issues.every((it) => it.severity !== 'error')
  ) {
    const existingChains = options.existingChains ?? [];
    for (let i = 0; i < draft.hops.length; i += 1) {
      const hop = draft.hops[i];
      if (!hop || hop.kind !== 'node' || hop.nodeId === null) continue;
      const haNode = nodesById.get(hop.nodeId);
      if (!haNode || getNodeCoreType(haNode) !== 'haproxy' || haNode.config_mode === 'raw') {
        continue;
      }

      const haCfg = parseHAProxyCoreConfig(haNode);
      const effectivePort = draft.entryPort > 0 ? draft.entryPort : haCfg.defaultListenPort;

      // Check ProxyV2 consistency with immediate downstream node
      const nextHop = draft.hops[i + 1];
      if (nextHop && nextHop.kind === 'node' && nextHop.nodeId !== null) {
        const nextNode = nodesById.get(nextHop.nodeId);
        if (nextNode && getNodeCoreType(nextNode) === 'xray') {
          const downstreamAccept = getXrayAcceptProxyProtocol(nextNode, haCfg.sendProxyV2);
          if (haCfg.sendProxyV2 && !downstreamAccept) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${haNode.name}): send_proxy_v2=true conflicts with downstream ${nextNode.name} (accept_proxy_protocol=false).`,
            });
          } else if (!haCfg.sendProxyV2 && downstreamAccept) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${haNode.name}): send_proxy_v2=false conflicts with downstream ${nextNode.name} (requires accept_proxy_protocol=true).`,
            });
          }
        }
      }

      // Check shared (haNode.id, effectivePort) across other enabled non-blackhole chains
      interface SharedEdge {
        chainId: number | 'draft';
        chainName: string;
        sni: string;
        upstreamProxyV2: boolean;
      }

      const draftUpstreamProxyV2 = (() => {
        if (i > 0) {
          const prev = draft.hops[i - 1];
          if (prev?.kind === 'node' && prev.nodeId !== null) {
            const prevNode = nodesById.get(prev.nodeId);
            if (prevNode && getNodeCoreType(prevNode) === 'haproxy') {
              return parseHAProxyCoreConfig(prevNode).sendProxyV2;
            }
          }
        }
        return false;
      })();

      const sharedEdges: SharedEdge[] = [
        {
          chainId: 'draft',
          chainName: trimmedName || 'draft',
          sni: getEffectiveNodeSNI(terminatingNode),
          upstreamProxyV2: draftUpstreamProxyV2,
        },
      ];

      for (const other of existingChains) {
        if (!other.enabled || other.egress_mode === 'blackhole' || other.id === options.editingChainId) {
          continue;
        }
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
          sni: getEffectiveNodeSNI(otherTermNode),
          upstreamProxyV2: otherUpstreamProxyV2,
        });
      }

      if (sharedEdges.length > 1) {
        if (sharedEdges.some((e) => e.upstreamProxyV2 !== draftUpstreamProxyV2)) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${haNode.name}): Port :${effectivePort} mixes upstream send_proxy_v2 and plain TCP chains.`,
          });
        }

        if (haCfg.sniRoutingMode === 'off') {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${haNode.name}): Port :${effectivePort} is already used by another chain and sni_routing_mode=off.`,
          });
        }
      }

      if (haCfg.sniRoutingMode === 'always' || (haCfg.sniRoutingMode === 'auto' && sharedEdges.length > 1)) {
        const draftSNI = getEffectiveNodeSNI(terminatingNode);
        if (!draftSNI) {
          issues.push({
            hopIndex: i,
            severity: 'error',
            message: `Hop ${i} (${haNode.name}): SNI routing on :${effectivePort} requires non-empty reality_sni on ${terminatingNode.name}.`,
          });
        } else {
          const lower = draftSNI.toLowerCase();
          const duplicate = sharedEdges.find((e) => e.chainId !== 'draft' && e.sni.toLowerCase() === lower);
          if (duplicate) {
            issues.push({
              hopIndex: i,
              severity: 'error',
              message: `Hop ${i} (${haNode.name}): Duplicate SNI "${draftSNI}" on port :${effectivePort} (conflicts with chain "${duplicate.chainName}").`,
            });
          }
        }
      }
    }
  }

  const hasErrors = issues.some((issue) => issue.severity === 'error');
  const hasWarnings = issues.some((issue) => issue.severity === 'warning');

  let summary = '';
  if (hasErrors) {
    summary = issues.find((issue) => issue.severity === 'error')?.message ?? 'Graph validation failed.';
  } else if (!draft.enabled) {
    summary = 'Chain is disabled; structural draft verified without reconciling live nodes.';
  } else if (draft.egressMode === 'blackhole') {
    summary = 'Blackhole drop mode active · Client sessions sink at egress without forwarding.';
  } else {
    const hasHAProxyBeforeTerm = hopRoles.some((r, idx) => r === 'entry_relay' && idx < terminatingHopIdx);
    const termLabel = terminatingNode
      ? `${terminatingHopIdx} (${terminatingNode.name})`
      : `${terminatingHopIdx}`;
    summary = hasHAProxyBeforeTerm
      ? `FAIL-CLOSED GRAPH VERIFIED · HAProxy relay sits strictly upstream of TerminatingHopIdx = ${terminatingHopIdx}; rollback armed on reconcile failure.`
      : `FAIL-CLOSED GRAPH VERIFIED · TerminatingHopIdx = ${termLabel}; rollback armed on reconcile failure.`;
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
  };
}

export function analyzeChainDTO(chain: ChainDTO, options: AnalyzeChainOptions): GraphAnalysis {
  return analyzeChainDraft(draftFromChain(chain), {
    ...options,
    editingChainId: chain.id,
  });
}

export function getHopNodeOptions(
  hopIndex: number,
  draft: ChainDraft,
  nodes: NodeDTO[],
): HopTargetOption<NodeDTO>[] {
  const nodesById = new Map(nodes.map((n) => [n.id, n]));
  const usedElsewhere = new Map<number, number>();
  draft.hops.forEach((h, idx) => {
    if (idx !== hopIndex && h.kind === 'node' && h.nodeId !== null) {
      usedElsewhere.set(h.nodeId, idx);
    }
  });

  // Compute terminating index excluding the hop currently being chosen if it's after another xray
  const firstOtherXrayIdx = draft.hops.findIndex((h, idx) => {
    if (idx === hopIndex || h.kind !== 'node' || h.nodeId === null) return false;
    return getNodeCoreType(nodesById.get(h.nodeId)) !== 'haproxy';
  });

  const nextHop = hopIndex + 1 < draft.hops.length ? draft.hops[hopIndex + 1] : undefined;
  const isLastHop = hopIndex === draft.hops.length - 1;

  return nodes.map((node) => {
    const dupIdx = usedElsewhere.get(node.id);
    if (dupIdx !== undefined) {
      return {
        item: node,
        disabled: true,
        reason: `Already used at Hop ${dupIdx}`,
      };
    }

    if (draft.enabled && !node.enabled) {
      return {
        item: node,
        disabled: true,
        reason: 'Disabled — enable node before adding to enabled chain',
      };
    }

    if (draft.egressMode !== 'blackhole' && getNodeCoreType(node) === 'haproxy') {
      if (isLastHop) {
        return {
          item: node,
          disabled: true,
          reason: 'HAProxy cannot be last hop',
        };
      }
      if (firstOtherXrayIdx !== -1 && hopIndex > firstOtherXrayIdx) {
        return {
          item: node,
          disabled: true,
          reason: `HAProxy cannot follow terminating Xray Hop ${firstOtherXrayIdx}`,
        };
      }
      if (nextHop?.kind === 'gateway') {
        return {
          item: node,
          disabled: true,
          reason: 'HAProxy cannot precede gateway hop',
        };
      }
    }

    return { item: node, disabled: false };
  });
}

export function getHopGatewayOptions(
  hopIndex: number,
  draft: ChainDraft,
  gateways: GatewayDTO[],
): HopTargetOption<GatewayDTO>[] {
  const usedElsewhere = new Map<number, number>();
  draft.hops.forEach((h, idx) => {
    if (idx !== hopIndex && h.kind === 'gateway' && h.gatewayId !== null) {
      usedElsewhere.set(h.gatewayId, idx);
    }
  });

  return gateways.map((gw) => {
    const dupIdx = usedElsewhere.get(gw.id);
    if (dupIdx !== undefined) {
      return {
        item: gw,
        disabled: true,
        reason: `Already used at Hop ${dupIdx}`,
      };
    }
    if (draft.egressMode === 'gateway' && draft.gatewayId === gw.id) {
      return {
        item: gw,
        disabled: true,
        reason: 'Selected as chain egress gateway',
      };
    }
    return { item: gw, disabled: false };
  });
}

function buildHopInputs(hops: ChainHopDraft[]): ChainHopInput[] {
  return hops.map((hop, idx) => {
    if (hop.kind === 'gateway') {
      const input: ChainHopInput = {
        hop_order: idx,
        kind: 'gateway',
        gateway_id: hop.gatewayId,
        transit_family: 'auto',
      };
      return input;
    }

    const input: ChainHopInput = {
      hop_order: idx,
      kind: 'node',
      node_id: hop.nodeId,
      transit_family: hop.transitFamily === 'auto' ? 'ipv4' : hop.transitFamily,
    };
    if (idx > 0 && hop.transitUuid.trim() !== '') {
      input.transit_uuid = hop.transitUuid.trim();
    }
    return input;
  });
}

export function buildCreateChainPayload(draft: ChainDraft): CreateChainRequest {
  const payload: CreateChainRequest = {
    name: draft.name.trim(),
    label: draft.label.trim(),
    entry_port: draft.entryPort,
    egress_mode: draft.egressMode,
    enabled: draft.enabled,
    hops: buildHopInputs(draft.hops),
  };

  if (draft.egressMode === 'gateway' && draft.gatewayId !== null) {
    payload.gateway_id = draft.gatewayId;
  }

  return payload;
}

export function buildPatchChainPayload(draft: ChainDraft, initialChain: ChainDTO): PatchChainRequest {
  const payload: PatchChainRequest = {
    name: draft.name.trim(),
    label: draft.label.trim(),
    entry_port: draft.entryPort,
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
