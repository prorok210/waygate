import type {
  CreateNodeRequest,
  InstalledCoreInfoDTO,
  MetricsSummaryResponse,
  NodeConfigUpdateRequest,
  NodeDTO,
  NodeMetricSummaryDTO,
} from '@/api/types';
import { MOCK_NODES, STORY_NOW } from './fixtures';
import { MOCK_METRICS_SUMMARY } from './fixturesOps';

export interface SwitchMockCoreResult {
  node: NodeDTO;
  previousCoreType: string;
  coreVersion: string;
  installedCores: InstalledCoreInfoDTO[];
}

function cloneInstalledCores(cores?: InstalledCoreInfoDTO[]): InstalledCoreInfoDTO[] | undefined {
  return cores ? cores.map((c) => ({ ...c })) : undefined;
}

function cloneNode(node: NodeDTO): NodeDTO {
  return {
    ...node,
    core_config: node.core_config ? { ...node.core_config } : undefined,
    dns_provider_meta: { ...node.dns_provider_meta },
    ip_provider_meta: { ...node.ip_provider_meta },
    installed_cores: cloneInstalledCores(node.installed_cores),
  };
}

function defaultInstalledCores(coreType: string): InstalledCoreInfoDTO[] {
  return [
    {
      type: 'xray',
      available: true,
      version: '25.5.1',
      service_active: coreType === 'xray',
      managed: true,
    },
    {
      type: 'haproxy',
      available: true,
      version: '2.8.5',
      service_active: coreType === 'haproxy',
      managed: false,
    },
  ];
}

let nodesState: NodeDTO[] = MOCK_NODES.map(cloneNode);
let nextNodeId = Math.max(0, ...MOCK_NODES.map((n) => n.id)) + 1;

export function resetMockNodeStore(): void {
  nodesState = MOCK_NODES.map(cloneNode);
  nextNodeId = Math.max(0, ...MOCK_NODES.map((n) => n.id)) + 1;
}

export function listMockNodes(enabledParam?: string | null): NodeDTO[] {
  const filtered =
    enabledParam === 'true'
      ? nodesState.filter((n) => n.enabled)
      : enabledParam === 'false'
        ? nodesState.filter((n) => !n.enabled)
        : nodesState;
  return filtered.map(cloneNode);
}

export function getMockNode(id: number): NodeDTO | undefined {
  const found = nodesState.find((n) => n.id === id);
  return found ? cloneNode(found) : undefined;
}

export function createMockNode(body: Partial<CreateNodeRequest>): NodeDTO {
  const id = nextNodeId++;
  const coreType = (body.core_type ?? 'xray').trim().toLowerCase() || 'xray';
  const configured = coreType !== 'none';
  const defaultCoreVersion = coreType === 'xray' ? '25.5.1' : coreType === 'haproxy' ? '2.8.5' : '';
  const created: NodeDTO = {
    id,
    name: body.name?.trim() || `node-${id}`,
    agent_addr: body.agent_addr?.trim() || `10.250.0.${id}:9223`,
    agent_version: '0.5.0',
    behind_sni_mux: Boolean(body.behind_sni_mux ?? body.exit_sni_mux ?? false),
    exit_sni_mux: Boolean(body.exit_sni_mux ?? body.behind_sni_mux ?? false),
    client_transport: body.client_transport ?? 'xhttp',
    transit_transport: body.transit_transport ?? 'xhttp',
    config_mode: body.config_mode ?? 'managed',
    core_type: coreType,
    core_configured: configured,
    core_running: configured,
    core_config: configured ? { ...(body.core_config ?? {}) } : {},
    installed_cores: defaultInstalledCores(coreType),
    cover_tls_port: body.cover_tls_port ?? 9443,
    direct_port: body.direct_port ?? 8443,
    transit_port: body.transit_port ?? 8444,
    dns_provider_id: body.dns_provider_id ?? null,
    dns_provider_meta: { ...(body.dns_provider_meta ?? {}) },
    ip_provider_id: body.ip_provider_id ?? null,
    ip_provider_meta: { ...(body.ip_provider_meta ?? {}) },
    enabled: body.enabled ?? true,
    host_label_base: body.host_label_base ?? '',
    last_config_hash: configured ? '7b4e9c10a2f1d804' : '',
    last_core_version: defaultCoreVersion,
    last_xray_version: coreType === 'xray' ? defaultCoreVersion : '',
    last_error: '',
    last_seen_at: STORY_NOW,
    public_domain: body.public_domain ?? '',
    public_ipv4: body.public_ipv4 ?? `192.0.2.${Math.min(254, 90 + id)}`,
    public_ipv6: body.public_ipv6 ?? '',
    publish_ipv6: Boolean(body.publish_ipv6 ?? false),
    reality_dest: body.reality_dest ?? '',
    reality_mode: body.reality_mode ?? 'self_steal',
    reality_public_key: body.reality_public_key ?? '',
    reality_short_id: body.reality_short_id ?? '',
    reality_sni: body.reality_sni ?? '',
    wg_ip: body.wg_ip ?? `10.250.0.${Math.min(254, id)}`,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  nodesState.push(created);
  return cloneNode(created);
}

export function patchMockNode(id: number, patch: Partial<NodeDTO>): NodeDTO | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const updated: NodeDTO = {
    ...current,
    ...patch,
    id: current.id,
    dns_provider_meta: patch.dns_provider_meta
      ? { ...patch.dns_provider_meta }
      : { ...current.dns_provider_meta },
    ip_provider_meta: patch.ip_provider_meta
      ? { ...patch.ip_provider_meta }
      : { ...current.ip_provider_meta },
    core_config: patch.core_config ? { ...patch.core_config } : current.core_config,
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function deleteMockNode(id: number): boolean {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return false;
  nodesState.splice(idx, 1);
  return true;
}

export function switchMockNodeCore(id: number, targetRaw: string): SwitchMockCoreResult | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const previousCoreType = (current.core_type ?? 'none').trim().toLowerCase() || 'none';
  const target = targetRaw.trim().toLowerCase() || 'none';
  const configured = target !== 'none';

  const baseCores = current.installed_cores?.length
    ? current.installed_cores.map((c) => ({ ...c }))
    : defaultInstalledCores(previousCoreType);

  const ensureCoreEntry = (type: string, fallbackVersion: string, defaultManaged: boolean) => {
    const existing = baseCores.find((c) => c.type === type);
    if (existing) return existing;
    const added: InstalledCoreInfoDTO = {
      type,
      available: true,
      version: fallbackVersion,
      service_active: false,
      managed: defaultManaged,
    };
    baseCores.push(added);
    return added;
  };

  let coreVersion = '';
  if (target === 'xray') {
    const entry = ensureCoreEntry('xray', '25.5.1', true);
    entry.available = true;
    entry.version = entry.version || '25.5.1';
    coreVersion = entry.version;
  } else if (target === 'haproxy') {
    const entry = ensureCoreEntry('haproxy', '2.8.5', false);
    entry.available = true;
    entry.version = entry.version || '2.8.5';
    coreVersion = entry.version;
  }

  const installedCores = baseCores.map((c) => ({
    ...c,
    service_active: configured && c.type === target,
  }));

  const nextCoreConfig: Record<string, unknown> =
    target === 'xray'
      ? {
          client_transport: current.client_transport || 'xhttp',
          transit_transport: current.transit_transport || 'xhttp',
          direct_port: current.direct_port || 8443,
          transit_port: current.transit_port || 8444,
        }
      : target === 'haproxy'
        ? {
            sni_routing_mode: 'auto',
            send_proxy_v2: false,
            tcpka: true,
            splice_auto: true,
          }
        : {};

  const updated: NodeDTO = {
    ...current,
    core_type: target,
    core_configured: configured,
    core_running: configured,
    core_config: nextCoreConfig,
    installed_cores: installedCores,
    last_core_version: coreVersion,
    last_xray_version: target === 'xray' ? coreVersion : '',
    last_config_hash: configured
      ? current.last_config_hash || (target === 'haproxy' ? '3c1f5d22e904ab11' : '7b4e9c10a2f1d804')
      : '',
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return {
    node: cloneNode(updated),
    previousCoreType,
    coreVersion,
    installedCores: installedCores.map((c) => ({ ...c })),
  };
}

export function markMockNodeXrayInstalled(id: number, version: string): NodeDTO | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const cleanVersion = version.trim().replace(/^v/i, '') || '25.5.1';
  const cores = current.installed_cores?.length
    ? current.installed_cores.map((c) => ({ ...c }))
    : defaultInstalledCores(current.core_type ?? 'none');
  const xrayEntry = cores.find((c) => c.type === 'xray');
  const isActive = (current.core_type ?? '').trim().toLowerCase() === 'xray';
  if (xrayEntry) {
    xrayEntry.available = true;
    xrayEntry.version = cleanVersion;
    xrayEntry.managed = true;
    xrayEntry.service_active = isActive && Boolean(current.core_running);
  } else {
    cores.unshift({
      type: 'xray',
      available: true,
      version: cleanVersion,
      managed: true,
      service_active: isActive && Boolean(current.core_running),
    });
  }
  const updated: NodeDTO = {
    ...current,
    installed_cores: cores,
    last_core_version: isActive ? cleanVersion : current.last_core_version,
    last_xray_version: isActive ? cleanVersion : current.last_xray_version,
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function updateMockNodeConfig(id: number, body: Partial<NodeConfigUpdateRequest>): NodeDTO | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const updated: NodeDTO = {
    ...current,
    config_mode: body.config_mode ?? current.config_mode ?? 'managed',
    core_config: body.core_config ? { ...body.core_config } : current.core_config,
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function buildMockNodeMetricSummary(node: NodeDTO): NodeMetricSummaryDTO {
  const seeded = MOCK_METRICS_SUMMARY.nodes.find((m) => m.node_id === node.id);
  const configured = node.core_configured !== false && (node.core_type ?? 'xray') !== 'none';
  const coreUp = configured ? (node.core_running ?? seeded?.xray_up ?? true) : false;

  if (seeded) {
    return {
      ...seeded,
      name: node.name,
      enabled: node.enabled,
      xray_up: coreUp,
      active_users: coreUp ? seeded.active_users : 0,
      last_xray_version: configured ? node.last_xray_version || node.last_core_version || '' : '',
      last_seen_at: node.last_seen_at,
      last_error: node.last_error,
    };
  }

  return {
    node_id: node.id,
    name: node.name,
    enabled: node.enabled,
    xray_up: coreUp,
    active_users: 0,
    cpu_pct: 5.8,
    mem_used_bytes: 536_870_912,
    mem_total_bytes: 2_147_483_648,
    disk_used_pct: 12.6,
    load1: 0.09,
    net_rx_bps: 210_000,
    net_tx_bps: 185_000,
    last_xray_version: configured ? node.last_xray_version || node.last_core_version || '' : '',
    last_seen_at: node.last_seen_at,
    last_error: node.last_error,
  };
}

export function buildMockMetricsSummary(): MetricsSummaryResponse {
  return {
    ...MOCK_METRICS_SUMMARY,
    nodes: nodesState.map(buildMockNodeMetricSummary),
  };
}
