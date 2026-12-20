import type { CloudServerDTO, NodeDTO } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import type { NodeStatusTone } from './nodeValidation';

export interface BoundServerInfo {
  nodeId: number;
  nodeName: string;
}

export const DERIVED_VM_META_KEYS = [
  'server_id',
  'datacenter',
  'home_location',
  'primary_ip_id_ipv4',
  'primary_ip_id_ipv6',
] as const;

export const DERIVED_VM_META_KEY_SET: ReadonlySet<string> = new Set(DERIVED_VM_META_KEYS);

function normalizeIpForMatch(raw?: string | null): string {
  return (raw ?? '').trim().toLowerCase();
}

export function buildBoundServerMap(
  nodes: readonly NodeDTO[],
  providerId: number | null | undefined,
  excludeNodeId?: number,
  servers?: readonly CloudServerDTO[],
): ReadonlyMap<string, BoundServerInfo> {
  const map = new Map<string, BoundServerInfo>();
  if (servers) {
    for (const srv of servers) {
      if (typeof srv.bound_node_id !== 'number' || srv.bound_node_id <= 0) continue;
      if (excludeNodeId !== undefined && srv.bound_node_id === excludeNodeId) continue;
      map.set(srv.id, {
        nodeId: srv.bound_node_id,
        nodeName: (srv.bound_node_name ?? '').trim() || `#${srv.bound_node_id}`,
      });
    }
  }
  if (typeof providerId !== 'number' || providerId <= 0) return map;
  for (const node of nodes) {
    if (excludeNodeId !== undefined && node.id === excludeNodeId) continue;
    if (node.ip_provider_id !== providerId) continue;
    const serverId = (node.ip_provider_meta?.server_id ?? '').trim();
    if (!serverId) continue;
    map.set(serverId, { nodeId: node.id, nodeName: node.name });
  }
  return map;
}

export function findMatchingCloudServerByIP(
  servers: readonly CloudServerDTO[],
  publicIpv4?: string | null,
  publicIpv6?: string | null,
  boundServers?: ReadonlyMap<string, BoundServerInfo>,
): CloudServerDTO | null {
  const isAvailable = (srv: CloudServerDTO) => !boundServers?.has(srv.id);
  const targetV4 = normalizeIpForMatch(publicIpv4);
  if (targetV4) {
    const v4Match = servers.find((s) => isAvailable(s) && normalizeIpForMatch(s.public_ipv4) === targetV4);
    if (v4Match) return v4Match;
  }
  const targetV6 = normalizeIpForMatch(publicIpv6);
  if (targetV6) {
    const v6Match = servers.find((s) => isAvailable(s) && normalizeIpForMatch(s.public_ipv6) === targetV6);
    if (v6Match) return v6Match;
  }
  return null;
}

export function applyCloudServerToMeta(
  currentMeta: Record<string, string>,
  server: CloudServerDTO,
): Record<string, string> {
  const next: Record<string, string> = { ...currentMeta };
  for (const k of DERIVED_VM_META_KEYS) {
    delete next[k];
  }
  if (server.id.trim()) next.server_id = server.id.trim();
  if (server.datacenter?.trim()) next.datacenter = server.datacenter.trim();
  if (server.location?.trim()) next.home_location = server.location.trim();
  if (server.primary_ipv4_id?.trim()) next.primary_ip_id_ipv4 = server.primary_ipv4_id.trim();
  if (server.primary_ipv6_id?.trim()) next.primary_ip_id_ipv6 = server.primary_ipv6_id.trim();
  return next;
}

export function clearCloudServerFromMeta(currentMeta: Record<string, string>): Record<string, string> {
  const next: Record<string, string> = { ...currentMeta };
  for (const k of DERIVED_VM_META_KEYS) {
    delete next[k];
  }
  return next;
}

export function filterCloudServers(servers: readonly CloudServerDTO[], query: string): CloudServerDTO[] {
  const q = query.trim().toLowerCase();
  if (!q) return [...servers];
  return servers.filter((srv) => {
    const fields = [
      srv.name,
      srv.id,
      srv.public_ipv4,
      srv.public_ipv6,
      srv.datacenter,
      srv.location,
      srv.server_type,
      srv.status,
    ];
    return fields.some((f) => (f ?? '').toLowerCase().includes(q));
  });
}

export function getMissingServerIpsPatch(
  server: CloudServerDTO | null | undefined,
  nodePublicIpv4?: string | null,
  nodePublicIpv6?: string | null,
): { public_ipv4?: string; public_ipv6?: string } | null {
  if (!server) return null;
  const patch: { public_ipv4?: string; public_ipv6?: string } = {};
  if (!(nodePublicIpv4 ?? '').trim() && server.public_ipv4?.trim()) {
    patch.public_ipv4 = server.public_ipv4.trim();
  }
  if (!(nodePublicIpv6 ?? '').trim() && server.public_ipv6?.trim()) {
    patch.public_ipv6 = server.public_ipv6.trim();
  }
  return Object.keys(patch).length > 0 ? patch : null;
}

const KNOWN_VM_STATUS_KEYS = new Set([
  'running',
  'active',
  'off',
  'stopped',
  'starting',
  'stopping',
  'rebooting',
  'rebuilding',
  'reinstalling',
  'initializing',
  'provisioning',
  'migrating',
  'deleting',
  'suspended',
  'archived',
  'error',
  'unknown',
]);

export function formatCloudVmStatusLabel(status: string | undefined, t: TranslateFn): string {
  const raw = (status ?? 'unknown').trim().toLowerCase();
  const key = KNOWN_VM_STATUS_KEYS.has(raw) ? raw : 'unknown';
  if (key === 'unknown' && status?.trim()) {
    return status.trim();
  }
  return t(`nodes.cloudStatus.statusLabels.${key}` as 'nodes.cloudStatus.statusLabels.running');
}

export function getCloudVmStatusTone(status: string | undefined): NodeStatusTone {
  switch ((status ?? '').trim().toLowerCase()) {
    case 'running':
    case 'active':
      return 'ok';
    case 'starting':
    case 'initializing':
    case 'provisioning':
    case 'rebuilding':
    case 'reinstalling':
      return 'info';
    case 'stopping':
    case 'rebooting':
    case 'migrating':
      return 'warn';
    case 'off':
    case 'stopped':
    case 'suspended':
    case 'archived':
    case 'deleting':
    case 'error':
      return 'crit';
    default:
      return 'muted';
  }
}
