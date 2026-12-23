import type { Schemas } from '@/api/types';

export type NodeStatusTone = 'ok' | 'warn' | 'crit' | 'info' | 'violet' | 'teal' | 'orchid' | 'muted';

export type NodeHealthStatus = 'disabled' | 'pendingFirstPoll' | 'unreachable' | 'degraded' | 'up';

export interface NodeHealthDisplay {
  status: NodeHealthStatus;
  tone: NodeStatusTone;
  label: string;
}

export type NodeAgentStatus = 'disabled' | 'pending' | 'offline' | 'online';

export type NodeAgentLinkStatus = 'pending' | 'offline' | 'online';

export interface NodeAgentStatusDisplay {
  status: NodeAgentStatus;
  tone: NodeStatusTone;
  label: string;
}

export type NodeCoreStatusKind =
  | 'none'
  | 'xray_running'
  | 'xray_down'
  | 'haproxy_running'
  | 'haproxy_down'
  | 'singbox_running'
  | 'singbox_down'
  | 'other_running'
  | 'other_down';

export interface NodeCoreStatusDisplay {
  coreType: string;
  configured: boolean;
  running: boolean;
  kind: NodeCoreStatusKind;
  tone: NodeStatusTone;
}

const OFFLINE_ERROR_FRAGMENTS = [
  'timeout',
  'timed out',
  'unreachable',
  'refused',
  'dial tcp',
  'connection reset',
  'no route',
  'eof',
] as const;

export function isNodeCoreConfigured(
  node: Pick<Schemas['NodeDTO'], 'core_type' | 'core_configured'>,
): boolean {
  if (node.core_configured === false) return false;
  const raw = (node.core_type ?? '').trim().toLowerCase();
  return raw !== 'none';
}

export function resolveActiveCoreVersion(
  node: Pick<
    Schemas['NodeDTO'],
    'core_type' | 'core_configured' | 'installed_cores' | 'last_core_version' | 'last_xray_version'
  >,
  lastXrayVersion?: string,
): string | null {
  if (!isNodeCoreConfigured(node)) return null;
  const coreType = (node.core_type ?? 'xray').trim().toLowerCase() || 'xray';
  const installedMatch = Array.isArray(node.installed_cores)
    ? node.installed_cores.find(
        (core) => core.available && core.type.trim().toLowerCase() === coreType && core.version?.trim(),
      )
    : undefined;
  const raw =
    installedMatch?.version?.trim() ||
    node.last_core_version?.trim() ||
    (coreType === 'xray' ? lastXrayVersion?.trim() || node.last_xray_version?.trim() : '') ||
    '';
  if (!raw) return null;
  return `v${raw.replace(/^v/i, '')}`;
}

export function isReverseTunnelNode(node: Pick<Schemas['NodeDTO'], 'connection_mode'>): boolean {
  return (node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse';
}

export function getNodeAgentLinkStatus(node: Schemas['NodeDTO']): NodeAgentLinkStatus {
  if (isReverseTunnelNode(node)) {
    if (node.tunnel?.connected) {
      return 'online';
    }
    if (node.last_seen_at === null) {
      return 'pending';
    }
    return 'offline';
  }
  if (node.last_seen_at === null) {
    return 'pending';
  }
  const trimmedErr = (node.last_error ?? '').trim();
  if (trimmedErr) {
    const lower = trimmedErr.toLowerCase();
    if (OFFLINE_ERROR_FRAGMENTS.some((frag) => lower.includes(frag))) {
      return 'offline';
    }
  }
  return 'online';
}

export function getNodeAgentStatus(node: Schemas['NodeDTO']): NodeAgentStatusDisplay {
  if (!node.enabled) {
    return { status: 'disabled', tone: 'muted', label: 'Disabled' };
  }
  const link = getNodeAgentLinkStatus(node);
  if (link === 'online') {
    return { status: 'online', tone: 'ok', label: 'Online' };
  }
  if (link === 'pending') {
    return { status: 'pending', tone: 'info', label: 'Pending' };
  }
  return { status: 'offline', tone: 'crit', label: 'Offline' };
}

export function getNodeCoreStatus(
  node: Schemas['NodeDTO'],
  coreRunningOverride?: boolean,
): NodeCoreStatusDisplay {
  if (!isNodeCoreConfigured(node)) {
    return { coreType: 'none', configured: false, running: false, kind: 'none', tone: 'muted' };
  }

  const coreType = (node.core_type ?? 'xray').trim().toLowerCase() || 'xray';
  const running =
    typeof node.core_running === 'boolean'
      ? node.core_running
      : typeof coreRunningOverride === 'boolean'
        ? coreRunningOverride
        : node.enabled && node.last_seen_at !== null && !node.last_error;

  const downTone: NodeStatusTone = node.enabled && node.last_seen_at !== null ? 'crit' : 'muted';

  if (coreType === 'xray') {
    return {
      coreType,
      configured: true,
      running,
      kind: running ? 'xray_running' : 'xray_down',
      tone: running ? 'teal' : downTone,
    };
  }
  if (coreType === 'haproxy') {
    return {
      coreType,
      configured: true,
      running,
      kind: running ? 'haproxy_running' : 'haproxy_down',
      tone: running ? 'orchid' : downTone,
    };
  }
  if (coreType === 'singbox') {
    return {
      coreType,
      configured: true,
      running,
      kind: running ? 'singbox_running' : 'singbox_down',
      tone: running ? 'violet' : downTone,
    };
  }
  return {
    coreType,
    configured: true,
    running,
    kind: running ? 'other_running' : 'other_down',
    tone: running ? 'ok' : downTone,
  };
}

export function getNodeHealthDisplay(node: Schemas['NodeDTO'], xrayUp?: boolean): NodeHealthDisplay {
  if (!node.enabled) {
    return { status: 'disabled', tone: 'muted', label: 'Disabled' };
  }
  if (isReverseTunnelNode(node) && !node.tunnel?.connected) {
    if (node.last_seen_at === null) {
      return { status: 'pendingFirstPoll', tone: 'info', label: 'Pending First Poll' };
    }
    return { status: 'unreachable', tone: 'crit', label: 'Unreachable' };
  }
  if (node.last_seen_at === null) {
    return { status: 'pendingFirstPoll', tone: 'info', label: 'Pending First Poll' };
  }
  if (isNodeCoreConfigured(node) && xrayUp === false) {
    return { status: 'unreachable', tone: 'crit', label: 'Unreachable' };
  }
  const trimmedErr = (node.last_error ?? '').trim();
  if (trimmedErr) {
    const lower = trimmedErr.toLowerCase();
    if (lower.includes('timeout') || lower.includes('unreachable') || lower.includes('refused')) {
      return { status: 'unreachable', tone: 'crit', label: 'Unreachable' };
    }
    return { status: 'degraded', tone: 'warn', label: 'Degraded' };
  }
  return { status: 'up', tone: 'ok', label: 'Up' };
}

export function nodeNeedsAttention(node: Schemas['NodeDTO']): boolean {
  if (!node.enabled) return false;
  if (isReverseTunnelNode(node) && !node.tunnel?.connected && node.last_seen_at !== null) {
    return true;
  }
  return Boolean((node.last_error ?? '').trim());
}

export function getNodeAttentionMessage(node: Schemas['NodeDTO'], tunnelDisconnectedLabel: string): string {
  const trimmed = (node.last_error ?? '').trim();
  if (trimmed) return trimmed;
  if (isReverseTunnelNode(node) && !node.tunnel?.connected) {
    return tunnelDisconnectedLabel;
  }
  return '';
}

export interface MTLSCertBadgeSpec {
  tone: NodeStatusTone;
  label: string;
  daysLeft?: number;
  status: Schemas['NodeMTLSCertStatus'];
}

export function getMTLSCertBadgeSpec(
  status: Schemas['NodeMTLSCertStatus'],
  daysLeft?: number,
): MTLSCertBadgeSpec {
  const safeDays = daysLeft !== undefined ? Math.max(0, Math.floor(daysLeft)) : undefined;
  switch (status) {
    case 'valid':
      return {
        status,
        daysLeft: safeDays,
        tone: 'ok',
        label: safeDays !== undefined ? `mTLS Valid · ${safeDays}d` : 'mTLS Valid',
      };
    case 'expiring_soon':
      return {
        status,
        daysLeft: safeDays,
        tone: 'warn',
        label: safeDays !== undefined ? `mTLS Expiring · ${safeDays}d` : 'mTLS Expiring Soon',
      };
    case 'expired':
      return { status, tone: 'crit', label: 'mTLS Expired' };
    case 'unavailable':
    default:
      return { status: 'unavailable', tone: 'muted', label: 'mTLS Unavailable' };
  }
}

export interface NodeBlockingChainRef {
  label: string;
  to: string;
}

export function findBlockingChainsForNode(
  chains: readonly Schemas['ChainDTO'][],
  nodeId: number,
  labels: { enabled: string; disabled: string } = { enabled: 'Enabled', disabled: 'Disabled' },
): NodeBlockingChainRef[] {
  const matches: NodeBlockingChainRef[] = [];
  for (const chain of chains) {
    const usesNode = chain.hops.some((hop) => hop.kind === 'node' && hop.node_id === nodeId);
    if (usesNode) {
      matches.push({
        label: `${chain.name} (${chain.enabled ? labels.enabled : labels.disabled})`,
        to: `/chains/${chain.id}`,
      });
    }
  }
  return matches;
}

export interface NodeCoreMetaLabels {
  modeRawConfig: string;
  realitySelfSteal: string;
  realityExternal: string;
  sniMux: string;
  formatSniMode: (mode: string) => string;
  proxyV2: string;
}

export function buildNodeCoreMetaParts(
  node: Schemas['NodeDTO'],
  coreType: string,
  labels: NodeCoreMetaLabels,
): string[] {
  const parts: string[] = [];
  if (coreType === 'xray') {
    if (node.behind_sni_mux) parts.push(labels.sniMux);
    if (node.reality_mode === 'external') {
      parts.push(labels.realityExternal);
      const sni = node.reality_sni?.trim();
      if (sni) parts.push(sni);
    } else if (node.reality_mode === 'self_steal') {
      parts.push(labels.realitySelfSteal);
    }
  } else if (coreType === 'haproxy') {
    const cfg = node.core_config ?? {};
    const sniMode =
      typeof cfg.sni_routing_mode === 'string' && cfg.sni_routing_mode ? cfg.sni_routing_mode : null;
    if (sniMode) parts.push(labels.formatSniMode(sniMode));
    if (cfg.send_proxy_v2 === true) parts.push(labels.proxyV2);
    if (cfg.tcpka === true) parts.push('TCPKA');
    if (cfg.splice_auto === true) parts.push('Splice');
  }
  if (node.config_mode === 'raw') {
    parts.push(labels.modeRawConfig);
  }
  return parts;
}

export function formatInstalledCoresSummary(node: Schemas['NodeDTO']): string {
  return (node.installed_cores ?? [])
    .filter((core) => core.available)
    .map((core) => {
      const name =
        core.type === 'xray'
          ? 'Xray'
          : core.type === 'haproxy'
            ? 'HAProxy'
            : core.type === 'singbox'
              ? 'sing-box'
              : core.type;
      const ver = core.version ? ` v${core.version.replace(/^v/i, '')}` : '';
      return `${name}${ver}`;
    })
    .join(', ');
}
