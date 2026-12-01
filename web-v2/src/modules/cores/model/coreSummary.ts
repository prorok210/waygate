import type { ChainDTO, CoreSettingsDTO, CoreSpecDTO, NodeDTO } from '@/api/types';
import { formatBytes } from '@/common/format';

export type NodeCoreSyncStatus = 'in_sync' | 'apply_error' | 'pending' | 'disabled';

export interface NodeCoreRowSummary {
  node: NodeDTO;
  coreType: string;
  coreDisplayName: string;
  configMode: string;
  syncStatus: NodeCoreSyncStatus;
  needsAttention: boolean;
  transportLabel: string;
}

export interface CoreDriverSummary {
  spec: CoreSpecDTO;
  boundNodes: NodeDTO[];
  upCount: number;
  attentionNodes: NodeDTO[];
  activeRoutesCount: number;
}

export interface ClientTemplateSummary {
  id: 'clash' | 'singbox' | 'xray';
  custom: boolean;
  sizeLabel: string | null;
}

export function resolveNodeCoreType(node: NodeDTO): string {
  return node.core_type || 'xray';
}

export function resolveNodeCoreSyncStatus(node: NodeDTO): NodeCoreSyncStatus {
  if (!node.enabled) return 'disabled';
  if (node.last_error) return 'apply_error';
  if (node.last_seen_at === null) return 'pending';
  return 'in_sync';
}

export function summarizeDriver(
  spec: CoreSpecDTO,
  nodes: readonly NodeDTO[],
  chains: readonly ChainDTO[] = [],
): CoreDriverSummary {
  const boundNodes = nodes.filter((n) => resolveNodeCoreType(n) === spec.type);
  const upCount = boundNodes.filter((n) => n.enabled && n.last_seen_at !== null && !n.last_error).length;
  const attentionNodes = boundNodes.filter((n) => n.enabled && Boolean(n.last_error));

  let activeRoutesCount = 0;
  if (spec.type === 'haproxy' && boundNodes.length > 0 && chains.length > 0) {
    const boundIds = new Set(boundNodes.map((n) => n.id));
    for (const chain of chains) {
      if (!chain.enabled || chain.egress_mode === 'blackhole') continue;
      const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
      for (let i = 0; i < sorted.length - 1; i += 1) {
        const hop = sorted[i];
        if (hop?.kind === 'node' && hop.node_id !== null && boundIds.has(hop.node_id)) {
          activeRoutesCount += 1;
        }
      }
    }
  }

  return {
    spec,
    boundNodes,
    upCount,
    attentionNodes,
    activeRoutesCount,
  };
}

export function buildNodeCoreMatrixRows(
  nodes: readonly NodeDTO[],
  cores: readonly CoreSpecDTO[],
): NodeCoreRowSummary[] {
  const coreNameMap = new Map<string, string>();
  for (const spec of cores) {
    coreNameMap.set(spec.type, spec.display_name);
  }

  return nodes.map((node) => {
    const coreType = resolveNodeCoreType(node);
    const coreDisplayName =
      coreNameMap.get(coreType) ?? (coreType === 'haproxy' ? 'HAProxy' : 'Xray (VLESS)');
    const syncStatus = resolveNodeCoreSyncStatus(node);
    const rawTransport =
      typeof node.core_config?.client_transport === 'string' && node.core_config.client_transport
        ? node.core_config.client_transport
        : node.client_transport || 'xhttp';
    const listenPort =
      typeof node.core_config?.default_listen_port === 'number' &&
      Number.isFinite(node.core_config.default_listen_port)
        ? node.core_config.default_listen_port
        : 443;

    return {
      node,
      coreType,
      coreDisplayName,
      configMode: node.config_mode ?? 'managed',
      syncStatus,
      needsAttention: syncStatus === 'apply_error',
      transportLabel: coreType === 'haproxy' ? String(listenPort) : rawTransport,
    };
  });
}

function getUtf8Size(text: string): number {
  return new TextEncoder().encode(text).byteLength;
}

export function summarizeClientTemplates(
  settings: CoreSettingsDTO | null | undefined,
): ClientTemplateSummary[] {
  const entries: Array<{ id: 'clash' | 'singbox' | 'xray'; raw: string }> = [
    { id: 'clash', raw: settings?.clash_template ?? '' },
    { id: 'singbox', raw: settings?.singbox_template ?? '' },
    { id: 'xray', raw: settings?.xray_json_template ?? '' },
  ];

  return entries.map(({ id, raw }) => {
    const trimmed = raw.trim();
    if (!trimmed) {
      return { id, custom: false, sizeLabel: null };
    }
    return {
      id,
      custom: true,
      sizeLabel: formatBytes(getUtf8Size(raw)),
    };
  });
}
