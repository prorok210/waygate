import type { Schemas } from '@/api/types';
import { projectMockNodeClientInbounds } from './clientInboundsProjection';
import { projectMockNodeTransitInbounds } from './transitInboundsProjection';
import { MOCK_NODES, STORY_NOW } from './fixtures';
import { MOCK_METRICS_SUMMARY } from './fixturesOps';

export type MockCoreType = 'none' | 'xray' | 'haproxy' | 'singbox';

export const DEFAULT_MOCK_CORE_VERSIONS = {
  xray: '25.5.1',
  haproxy: '2.8.5',
  singbox: '1.12.0',
} as const;

export interface SwitchMockCoreResult {
  node: Schemas['NodeDTO'];
  previousCoreType: MockCoreType;
  coreVersion: string;
  installedCores: Schemas['InstalledCoreInfoDTO'][];
}

export function normalizeMockVersion(raw: string | undefined | null): string {
  return (raw ?? '').trim().replace(/^v/i, '');
}

export function normalizeMockCoreType(raw?: string | null): MockCoreType {
  const normalized = (raw ?? '').trim().toLowerCase();
  if (normalized === 'none') return 'none';
  if (normalized === 'haproxy') return 'haproxy';
  if (normalized === 'singbox') return 'singbox';
  return 'xray';
}

export function isMockNodeConfigured(
  node: Pick<Schemas['NodeDTO'], 'core_type' | 'core_configured'>,
): boolean {
  if (node.core_configured === false) return false;
  return (node.core_type ?? '').trim().toLowerCase() !== 'none';
}

function cloneInstalledCores(
  cores?: Schemas['InstalledCoreInfoDTO'][],
): Schemas['InstalledCoreInfoDTO'][] | undefined {
  return cores ? cores.map((c) => ({ ...c })) : undefined;
}

function withComputedDrift(node: Schemas['NodeDTO']): Schemas['NodeDTO'] {
  const pub4 = (node.public_ipv4 ?? '').trim();
  const det4 = (node.detected_ipv4 ?? '').trim();
  const pub6 = (node.public_ipv6 ?? '').trim();
  const det6 = (node.detected_ipv6 ?? '').trim();
  return {
    ...node,
    ipv4_drift: Boolean(det4 && pub4 !== det4),
    ipv6_drift: Boolean(det6 && pub6 !== det6),
  };
}

function cloneNode(node: Schemas['NodeDTO']): Schemas['NodeDTO'] {
  const clonedCoreConfig = node.core_config
    ? (JSON.parse(JSON.stringify(node.core_config)) as Record<string, unknown>)
    : undefined;
  const base: Schemas['NodeDTO'] = withComputedDrift({
    ...node,
    core_config: clonedCoreConfig,
    dns_provider_meta: { ...node.dns_provider_meta },
    installed_cores: cloneInstalledCores(node.installed_cores),
  });
  return {
    ...base,
    client_inbounds: projectMockNodeClientInbounds(base),
    transit_inbounds: projectMockNodeTransitInbounds(base),
  };
}

function defaultInstalledCores(coreType: MockCoreType, running: boolean): Schemas['InstalledCoreInfoDTO'][] {
  return [
    {
      type: 'xray',
      available: true,
      version: DEFAULT_MOCK_CORE_VERSIONS.xray,
      service_active: running && coreType === 'xray',
      managed: true,
    },
    {
      type: 'haproxy',
      available: true,
      version: DEFAULT_MOCK_CORE_VERSIONS.haproxy,
      service_active: running && coreType === 'haproxy',
      managed: false,
    },
    {
      type: 'singbox',
      available: true,
      version: DEFAULT_MOCK_CORE_VERSIONS.singbox,
      service_active: running && coreType === 'singbox',
      managed: true,
    },
  ];
}

function defaultCoreConfig(node: Schemas['NodeDTO'], coreType: MockCoreType): Record<string, unknown> {
  if (coreType === 'xray') {
    return {
      client_transport: node.client_transport || 'xhttp',
      transit_transport: node.transit_transport || 'xhttp',
      direct_port: node.direct_port || 8443,
      transit_port: node.transit_port || 8444,
    };
  }
  if (coreType === 'haproxy') {
    return {
      sni_routing_mode: 'auto',
      send_proxy_v2: false,
      tcpka: true,
      splice_auto: true,
    };
  }
  if (coreType === 'singbox') {
    return {
      log_level: 'warn',
      transit_port: node.transit_port || 8444,
      transit_transport: 'vision',
      domain_strategy: 'auto',
      block_private_ips: 'auto',
      sniff: true,
      client_inbounds: [],
      transit_inbounds: [],
    };
  }
  return {};
}

function applyCoreTransition(current: Schemas['NodeDTO'], target: MockCoreType): SwitchMockCoreResult {
  const previousCoreType = isMockNodeConfigured(current) ? normalizeMockCoreType(current.core_type) : 'none';
  const configured = target !== 'none';
  const running = configured && current.enabled;

  const baseCores = current.installed_cores?.length
    ? current.installed_cores.map((c) => ({ ...c }))
    : defaultInstalledCores(previousCoreType, Boolean(current.core_running));

  const ensureCoreEntry = (type: 'xray' | 'haproxy' | 'singbox', defaultManaged: boolean) => {
    const existing = baseCores.find((c) => c.type === type);
    if (existing) return existing;
    const added: Schemas['InstalledCoreInfoDTO'] = {
      type,
      available: true,
      version: DEFAULT_MOCK_CORE_VERSIONS[type],
      service_active: false,
      managed: defaultManaged,
    };
    baseCores.push(added);
    return added;
  };

  let coreVersion = '';
  if (target === 'xray') {
    const entry = ensureCoreEntry('xray', true);
    entry.available = true;
    entry.version = normalizeMockVersion(entry.version) || DEFAULT_MOCK_CORE_VERSIONS.xray;
    coreVersion = entry.version;
  } else if (target === 'haproxy') {
    const entry = ensureCoreEntry('haproxy', false);
    entry.available = true;
    entry.version = normalizeMockVersion(entry.version) || DEFAULT_MOCK_CORE_VERSIONS.haproxy;
    coreVersion = entry.version;
  } else if (target === 'singbox') {
    const entry = ensureCoreEntry('singbox', true);
    entry.available = true;
    entry.version = normalizeMockVersion(entry.version) || DEFAULT_MOCK_CORE_VERSIONS.singbox;
    coreVersion = entry.version;
  }

  const installedCores = baseCores.map((c) => ({
    ...c,
    service_active: running && c.type === target,
  }));

  const updated: Schemas['NodeDTO'] = {
    ...current,
    core_type: target,
    core_configured: configured,
    core_running: running,
    core_config: defaultCoreConfig(current, target),
    installed_cores: installedCores,
    last_core_version: coreVersion,
    last_xray_version: target === 'xray' ? coreVersion : '',
    last_config_hash: configured
      ? current.last_config_hash || (target === 'haproxy' ? '3c1f5d22e904ab11' : '7b4e9c10a2f1d804')
      : '',
    updated_at: STORY_NOW,
  };

  return {
    node: updated,
    previousCoreType,
    coreVersion,
    installedCores,
  };
}

let nodesState: Schemas['NodeDTO'][] = MOCK_NODES.map(cloneNode);
let nextNodeId = Math.max(0, ...MOCK_NODES.map((n) => n.id)) + 1;

export function resetMockNodeStore(): void {
  nodesState = MOCK_NODES.map(cloneNode);
  nextNodeId = Math.max(0, ...MOCK_NODES.map((n) => n.id)) + 1;
}

export function listMockNodes(enabled?: boolean): Schemas['NodeDTO'][] {
  const filtered =
    typeof enabled === 'boolean' ? nodesState.filter((n) => n.enabled === enabled) : nodesState;
  return filtered.map(cloneNode);
}

export function getMockNode(id: number): Schemas['NodeDTO'] | undefined {
  const found = nodesState.find((n) => n.id === id);
  return found ? cloneNode(found) : undefined;
}

export function createMockNode(body: Partial<Schemas['CreateNodeRequest']>): Schemas['NodeDTO'] {
  const id = nextNodeId++;
  const coreType = normalizeMockCoreType(body.core_type);
  const configured = coreType !== 'none';
  const enabled = body.enabled ?? true;
  const running = enabled && configured;
  const defaultCoreVersion =
    coreType === 'xray'
      ? DEFAULT_MOCK_CORE_VERSIONS.xray
      : coreType === 'haproxy'
        ? DEFAULT_MOCK_CORE_VERSIONS.haproxy
        : coreType === 'singbox'
          ? DEFAULT_MOCK_CORE_VERSIONS.singbox
          : '';
  const created: Schemas['NodeDTO'] = {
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
    core_running: running,
    core_config: configured ? { ...(body.core_config ?? {}) } : {},
    installed_cores: defaultInstalledCores(coreType, running),
    cover_tls_port: body.cover_tls_port ?? 9443,
    direct_port: body.direct_port ?? 8443,
    transit_port: body.transit_port ?? 8444,
    dns_provider_id: body.dns_provider_id ?? null,
    dns_provider_meta: { ...(body.dns_provider_meta ?? {}) },
    enabled,
    host_label_base: body.host_label_base ?? '',
    ipv4_drift: false,
    ipv6_drift: false,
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

export function patchMockNode(id: number, patch: Partial<Schemas['NodeDTO']>): Schemas['NodeDTO'] | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  let updated: Schemas['NodeDTO'] = withComputedDrift({
    ...current,
    ...patch,
    id: current.id,
    dns_provider_meta: patch.dns_provider_meta
      ? { ...patch.dns_provider_meta }
      : { ...current.dns_provider_meta },
    core_config: patch.core_config ? { ...patch.core_config } : current.core_config,
    updated_at: STORY_NOW,
  });

  if (patch.core_type !== undefined) {
    updated = applyCoreTransition(updated, normalizeMockCoreType(patch.core_type)).node;
  } else if (patch.enabled !== undefined) {
    const configured = isMockNodeConfigured(updated);
    const running = updated.enabled && configured && (patch.core_running ?? true);
    const activeCore = configured ? normalizeMockCoreType(updated.core_type) : 'none';
    updated = {
      ...updated,
      core_running: running,
      installed_cores: updated.installed_cores?.map((c) => ({
        ...c,
        service_active: running && c.type === activeCore,
      })),
    };
  }

  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function deleteMockNode(id: number): boolean {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return false;
  nodesState.splice(idx, 1);
  return true;
}

export function switchMockNodeCore(id: number, target: MockCoreType): SwitchMockCoreResult | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const transition = applyCoreTransition(nodesState[idx]!, target);
  nodesState[idx] = transition.node;
  return {
    node: cloneNode(transition.node),
    previousCoreType: transition.previousCoreType,
    coreVersion: transition.coreVersion,
    installedCores: transition.installedCores.map((c) => ({ ...c })),
  };
}

export function markMockNodeCoreInstalled(
  id: number,
  coreType: 'xray' | 'singbox',
  version: string,
): Schemas['NodeDTO'] | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const cleanVersion = normalizeMockVersion(version) || DEFAULT_MOCK_CORE_VERSIONS[coreType];
  const currentCoreType = isMockNodeConfigured(current) ? normalizeMockCoreType(current.core_type) : 'none';
  const cores = current.installed_cores?.length
    ? current.installed_cores.map((c) => ({ ...c }))
    : defaultInstalledCores(currentCoreType, Boolean(current.core_running));
  const entry = cores.find((c) => c.type === coreType);
  const isActive = currentCoreType === coreType;
  if (entry) {
    entry.available = true;
    entry.version = cleanVersion;
    entry.managed = true;
    entry.service_active = isActive && Boolean(current.core_running);
  } else {
    cores.unshift({
      type: coreType,
      available: true,
      version: cleanVersion,
      managed: true,
      service_active: isActive && Boolean(current.core_running),
    });
  }
  const updated: Schemas['NodeDTO'] = {
    ...current,
    installed_cores: cores,
    last_core_version: isActive ? cleanVersion : current.last_core_version,
    last_xray_version: coreType === 'xray' && isActive ? cleanVersion : current.last_xray_version,
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function markMockNodeXrayInstalled(id: number, version: string): Schemas['NodeDTO'] | null {
  return markMockNodeCoreInstalled(id, 'xray', version);
}

export function updateMockNodeConfig(
  id: number,
  body: Partial<Schemas['NodeConfigUpdateRequest']>,
): Schemas['NodeDTO'] | null {
  const idx = nodesState.findIndex((n) => n.id === id);
  if (idx === -1) return null;
  const current = nodesState[idx]!;
  const updated: Schemas['NodeDTO'] = {
    ...current,
    config_mode: body.config_mode ?? current.config_mode ?? 'managed',
    core_config: body.core_config ? { ...body.core_config } : current.core_config,
    updated_at: STORY_NOW,
  };
  nodesState[idx] = updated;
  return cloneNode(updated);
}

export function buildMockNodeMetricSummary(node: Schemas['NodeDTO']): Schemas['NodeMetricSummaryDTO'] {
  const seeded = MOCK_METRICS_SUMMARY.nodes.find((m) => m.node_id === node.id);
  const configured = isMockNodeConfigured(node);
  const coreUp = node.enabled && configured ? (node.core_running ?? seeded?.xray_up ?? true) : false;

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

export function buildMockMetricsSummary(): Schemas['MetricsSummaryResponse'] {
  return {
    ...MOCK_METRICS_SUMMARY,
    nodes: nodesState.map(buildMockNodeMetricSummary),
  };
}
