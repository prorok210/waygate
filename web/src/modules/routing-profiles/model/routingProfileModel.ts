import type { Schemas } from '@/api/types';

export type RoutingCoreType = 'xray' | 'haproxy' | 'singbox';
export type RoutingProfileDTO = Schemas['RoutingProfileDTO'];
export type RoutingRuleConfig = Schemas['RoutingRuleConfig'];
export type NodeRoutingProfileBindingDTO = Schemas['NodeRoutingProfileBindingDTO'];

export function isL7RoutingCoreType(coreType: RoutingCoreType): boolean {
  return coreType === 'xray' || coreType === 'singbox';
}

export function formatRoutingCoreName(coreType?: string): string {
  if (!coreType) return '';
  switch (coreType.trim().toLowerCase()) {
    case 'xray':
      return 'Xray';
    case 'singbox':
      return 'sing-box';
    case 'haproxy':
      return 'HAProxy';
    default:
      return coreType;
  }
}

export interface RoutingRuleDraft {
  clientKey: string;
  name: string;
  action: RoutingRuleConfig['action'];
  domainsText: string;
  ipsText: string;
  ruleSetsText: string;
  ports: string;
  protocolsText: string;
  network: string;
  gatewayId: string;
  sniText: string;
  sourceCidrsText: string;
  maxConn: string;
  rateLimitPerSec: string;
  rateLimitWindowSec: string;
  backendNodeId: string;
}

export interface RoutingProfileDraft {
  name: string;
  coreType: RoutingCoreType;
  description: string;
  enabled: boolean;
  rules: RoutingRuleDraft[];
}

const NAME_RE = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/;
let nextRuleDraftKey = 1;

function nextClientKey(): string {
  return `rp-rule-${nextRuleDraftKey++}`;
}

export function splitCommaList(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

export function createEmptyRuleDraft(coreType: RoutingCoreType): RoutingRuleDraft {
  return {
    clientKey: nextClientKey(),
    name: '',
    action: isL7RoutingCoreType(coreType) ? 'block' : 'reject',
    domainsText: '',
    ipsText: '',
    ruleSetsText: '',
    ports: '',
    protocolsText: '',
    network: '',
    gatewayId: '',
    sniText: '',
    sourceCidrsText: '',
    maxConn: '',
    rateLimitPerSec: '',
    rateLimitWindowSec: coreType === 'haproxy' ? '10' : '',
    backendNodeId: '',
  };
}

export function draftFromRoutingProfile(profile: RoutingProfileDTO): RoutingProfileDraft {
  return {
    name: profile.name,
    coreType: profile.core_type,
    description: profile.description,
    enabled: profile.enabled,
    rules: profile.rules.map((r) => ({
      clientKey: nextClientKey(),
      name: r.name ?? '',
      action: r.action,
      domainsText: (r.domains ?? []).join(', '),
      ipsText: (r.ips ?? []).join(', '),
      ruleSetsText: (r.rule_sets ?? []).join(', '),
      ports: r.ports ?? '',
      protocolsText: (r.protocols ?? []).join(', '),
      network: r.network ?? '',
      gatewayId: r.gateway_id ? String(r.gateway_id) : '',
      sniText: (r.sni ?? []).join(', '),
      sourceCidrsText: (r.source_cidrs ?? []).join(', '),
      maxConn: r.max_conn ? String(r.max_conn) : '',
      rateLimitPerSec: r.rate_limit_per_sec ? String(r.rate_limit_per_sec) : '',
      rateLimitWindowSec: r.rate_limit_window_sec ? String(r.rate_limit_window_sec) : '',
      backendNodeId: r.backend_node_id ? String(r.backend_node_id) : '',
    })),
  };
}

function parsePositiveInt(raw: string): number | undefined {
  const t = raw.trim();
  if (!/^\d+$/.test(t)) return undefined;
  const n = Number.parseInt(t, 10);
  return n > 0 ? n : undefined;
}

export function toRoutingRuleConfig(coreType: RoutingCoreType, r: RoutingRuleDraft): RoutingRuleConfig {
  const out: RoutingRuleConfig = { action: r.action };
  if (r.name.trim()) out.name = r.name.trim();
  if (isL7RoutingCoreType(coreType)) {
    const domains = splitCommaList(r.domainsText);
    const ips = splitCommaList(r.ipsText);
    const protocols = splitCommaList(r.protocolsText);
    if (domains.length > 0) out.domains = domains;
    if (ips.length > 0) out.ips = ips;
    if (coreType === 'singbox') {
      const ruleSets = splitCommaList(r.ruleSetsText);
      if (ruleSets.length > 0) out.rule_sets = ruleSets;
    }
    if (r.ports.trim()) out.ports = r.ports.trim();
    if (protocols.length > 0) out.protocols = protocols;
    if (r.network.trim()) out.network = r.network.trim();
    const gwId = parsePositiveInt(r.gatewayId);
    if (r.action === 'gateway' && gwId) out.gateway_id = gwId;
    return out;
  }
  const sni = splitCommaList(r.sniText);
  const cidrs = splitCommaList(r.sourceCidrsText);
  if (sni.length > 0) out.sni = sni;
  if (cidrs.length > 0) out.source_cidrs = cidrs;
  const maxConn = parsePositiveInt(r.maxConn);
  const rl = parsePositiveInt(r.rateLimitPerSec);
  const win = parsePositiveInt(r.rateLimitWindowSec);
  const backendId = parsePositiveInt(r.backendNodeId);
  if (maxConn) out.max_conn = maxConn;
  if (rl) out.rate_limit_per_sec = rl;
  if (win) out.rate_limit_window_sec = win;
  if (r.action === 'backend' && backendId) out.backend_node_id = backendId;
  return out;
}

export function validateRoutingProfileDraft(
  draft: RoutingProfileDraft,
): 'name' | 'rules' | 'gateway' | 'backend' | null {
  if (!NAME_RE.test(draft.name.trim())) return 'name';
  if (draft.rules.length === 0) return 'rules';
  for (const r of draft.rules) {
    if (isL7RoutingCoreType(draft.coreType) && r.action === 'gateway' && !parsePositiveInt(r.gatewayId)) {
      return 'gateway';
    }
    if (
      draft.coreType === 'haproxy' &&
      r.action === 'backend' &&
      (splitCommaList(r.sniText).length === 0 || !parsePositiveInt(r.backendNodeId))
    ) {
      return 'backend';
    }
  }
  return null;
}

export function getAllowedActions(coreType: RoutingCoreType): RoutingRuleConfig['action'][] {
  return isL7RoutingCoreType(coreType) ? ['block', 'gateway', 'direct'] : ['reject', 'rate_limit', 'backend'];
}
