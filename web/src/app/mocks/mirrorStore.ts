import type {
  MirrorListenMode,
  MirrorPreflightHint,
  MirrorPreflightResult,
  MirrorTLSMode,
  NodeDTO,
} from '@/api/types';
import {
  type CreateMirrorPayload,
  type MirrorPreflightPayload,
  type MirrorRecordDTO,
  type UpdateMirrorPayload,
  isValidMirrorDomain,
} from '@/modules/mirrors';
import { STORY_NOW } from './fixtures';
import { resetMockMirrorSettingsStore } from './mirrorSettingsStore';
import { getMockNode } from './nodeStore';

export const MOCK_MIRRORS: MirrorRecordDTO[] = [
  {
    id: 1,
    node_id: 4,
    node_name: 'standby-fi-04',
    node_connection_mode: 'reverse',
    domain: 'sub-fi.example.com',
    url: 'https://sub-fi.example.com',
    listen_mode: 'dedicated_port',
    listen_port: 443,
    tls_mode: 'custom_pem',
    cert_not_after: '2027-06-01T00:00:00Z',
    cert_issuer: 'Cloudflare Origin CA',
    cert_fingerprint: 'a1b2c3d4e5f60708901234567890abcd',
    has_cert: true,
    dns_provider_id: 2,
    dns_zone_id: 'zone-example-001',
    dns_zone_name: 'example.com',
    auto_dns: true,
    dns_proxied: true,
    enabled: true,
    status: 'active',
    last_check_at: STORY_NOW,
    last_latency_ms: 21,
    consecutive_failures: 0,
    last_error: '',
    created_at: '2026-12-01T12:00:00Z',
    updated_at: STORY_NOW,
  },
  {
    id: 2,
    node_id: 4,
    node_name: 'standby-fi-04',
    node_connection_mode: 'reverse',
    domain: 'backup-fi.example.com',
    url: 'https://backup-fi.example.com',
    listen_mode: 'dedicated_port',
    listen_port: 443,
    tls_mode: 'acme_dns01',
    acme_provider: 'letsencrypt_staging',
    acme_email: 'ops@example.com',
    acme_dns_provider: 'cloudflare',
    acme_last_renew_at: STORY_NOW,
    dns_provider_id: 2,
    dns_zone_id: 'zone-example-001',
    dns_zone_name: 'example.com',
    auto_dns: true,
    dns_proxied: false,
    cert_not_after: '2027-04-15T00:00:00Z',
    cert_issuer: "Let's Encrypt Staging",
    cert_fingerprint: '00112233445566778899aabbccddeeff',
    has_cert: true,
    enabled: true,
    status: 'degraded',
    last_check_at: STORY_NOW,
    last_latency_ms: 482,
    consecutive_failures: 3,
    last_error: 'healthcheck returned HTTP 502',
    created_at: '2026-12-01T14:00:00Z',
    updated_at: STORY_NOW,
  },
];

let mirrorsState: MirrorRecordDTO[] = MOCK_MIRRORS.map((m) => ({ ...m }));
let nextMirrorId = 100;

export function resetMockMirrorStore(): void {
  mirrorsState = MOCK_MIRRORS.map((m) => ({ ...m }));
  resetMockMirrorSettingsStore();
  nextMirrorId = 100;
}

export function listMockMirrors(nodeId?: number, status?: string): MirrorRecordDTO[] {
  return mirrorsState
    .filter((m) => (nodeId !== undefined ? m.node_id === nodeId : true))
    .filter((m) => (status ? m.status === status : true))
    .map((m) => ({ ...m }));
}

export function getMockMirror(id: number): MirrorRecordDTO | undefined {
  const m = mirrorsState.find((item) => item.id === id);
  return m ? { ...m } : undefined;
}

function buildMirrorOrigin(domain: string, port: number): string {
  const clean = domain.trim().toLowerCase().replace(/\.$/, '');
  return port === 443 ? `https://${clean}` : `https://${clean}:${port}`;
}

function nodeCoreType(node?: NodeDTO): 'none' | 'xray' | 'haproxy' {
  const c = (node?.core_type ?? '').trim().toLowerCase();
  if (c === 'none' || c === 'haproxy') return c;
  return 'xray';
}

function nodeHasExitMux(node?: NodeDTO): boolean {
  if (!node) return false;
  if (node.exit_sni_mux || node.behind_sni_mux) return true;
  if (node.core_config && typeof node.core_config === 'object') {
    return (node.core_config as Record<string, unknown>)['exit_sni_mux'] === true;
  }
  return false;
}

export function preflightMockMirror(req: Partial<MirrorPreflightPayload>): MirrorPreflightResult {
  const errors: string[] = [];
  const warnings: string[] = [];
  const hints: MirrorPreflightHint[] = [];
  const domain = (req.domain ?? '').trim().toLowerCase().replace(/\.$/, '');
  const listenMode = (req.listen_mode ?? 'dedicated_port') as MirrorListenMode;
  const port = req.listen_port ?? 443;
  const node = req.node_id ? getMockNode(req.node_id) : undefined;
  const coreType = node ? nodeCoreType(node) : undefined;
  const exitMux = node && coreType === 'xray' ? nodeHasExitMux(node) : undefined;
  if (!domain || !isValidMirrorDomain(domain)) {
    errors.push('invalid mirror domain');
  }
  if (req.dns_zone_name) {
    const cleanZone = req.dns_zone_name
      .trim()
      .toLowerCase()
      .replace(/^\.+|\.+$/g, '');
    if (cleanZone && domain && domain !== cleanZone && !domain.endsWith(`.${cleanZone}`)) {
      errors.push(`domain ${domain} does not belong to zone ${cleanZone}`);
    }
  }
  if (!node) {
    errors.push('target node not found');
  }
  let portConflict = Boolean(
    domain &&
    mirrorsState.some((m) => m.id !== req.exclude_mirror_id && m.domain === domain && m.listen_port === port),
  );
  if (portConflict) {
    errors.push(`domain ${domain} on port ${port} is already configured`);
  }
  const canPriv = node ? node.id !== 3 : false;
  if (node && listenMode === 'dedicated_port') {
    if (coreType === 'xray') {
      const directPort = node.direct_port || 8443;
      const transitPort = node.transit_port || 8444;
      const coverTlsPort = node.cover_tls_port || 0;
      if (port === 443) {
        portConflict = true;
        const msg = exitMux
          ? `port 443 on xray node "${node.name}" is reserved for the external SNI proxy (exit_sni_mux=true)`
          : `port 443 on xray node "${node.name}" is occupied by Xray`;
        errors.push(msg);
        hints.push({
          code: 'port_conflicts_xray_443',
          severity: 'error',
          message: msg,
          hint: 'Choose a free dedicated_port (e.g. 8443 or 2096).',
        });
      } else if (exitMux && port === directPort) {
        portConflict = true;
        const msg = `port ${port} on xray node "${node.name}" conflicts with Xray direct_port (exit_sni_mux=true)`;
        errors.push(msg);
        hints.push({
          code: 'port_conflicts_xray_direct_port',
          severity: 'error',
          message: msg,
          hint: 'Choose another dedicated_port (e.g. 2096).',
        });
      } else if (transitPort > 0 && port === transitPort) {
        portConflict = true;
        const msg = `port ${port} on xray node "${node.name}" conflicts with Xray transit_port`;
        errors.push(msg);
        hints.push({ code: 'port_conflicts_xray_transit_port', severity: 'error', message: msg });
      } else if (coverTlsPort > 0 && port === coverTlsPort) {
        portConflict = true;
        const msg = `port ${port} on xray node "${node.name}" conflicts with Xray cover_tls_port`;
        errors.push(msg);
        hints.push({ code: 'port_conflicts_xray_cover_tls_port', severity: 'error', message: msg });
      }
    } else if (coreType === 'haproxy' && port === 443) {
      portConflict = true;
      const msg = `port 443 on haproxy node "${node.name}" is occupied by HAProxy`;
      errors.push(msg);
      hints.push({
        code: 'port_conflicts_haproxy_port',
        severity: 'error',
        message: msg,
        hint: 'Use haproxy_sni for :443 or choose another dedicated_port.',
      });
    }
  } else if (node && listenMode === 'haproxy_sni' && coreType !== 'haproxy') {
    const msg = `haproxy_sni requires core_type=haproxy (node uses ${coreType})`;
    errors.push(msg);
    hints.push({ code: 'haproxy_required', severity: 'error', message: msg });
  }
  const needsPriv = port < 1024 && listenMode !== 'haproxy_sni';
  if (needsPriv && !canPriv) {
    if (coreType === 'none') {
      const msg = `node agent lacks CAP_NET_BIND_SERVICE permission to bind privileged port ${port}`;
      errors.push(msg);
      hints.push({
        code: 'missing_cap_net_bind_service',
        severity: 'error',
        message: msg,
        snippet:
          '[Service]\nCapabilityBoundingSet=CAP_NET_BIND_SERVICE\nAmbientCapabilities=CAP_NET_BIND_SERVICE',
      });
    } else if (!portConflict) {
      const msg = `node agent lacks permission to bind privileged port ${port}`;
      errors.push(msg);
      hints.push({
        code: 'privileged_port_unprivileged_agent',
        severity: 'error',
        message: msg,
        hint: 'Choose an unprivileged dedicated_port (1024-65535, e.g. 8443 or 2096).',
      });
    }
  }
  const nodeOnline = Boolean(node?.enabled);
  const mirrorSupported = Boolean(node);
  return {
    ok: errors.length === 0 && nodeOnline && mirrorSupported && (!needsPriv || canPriv),
    node_online: nodeOnline,
    ...(coreType ? { node_core_type: coreType } : {}),
    ...(exitMux !== undefined ? { exit_sni_mux: exitMux } : {}),
    mirror_supported: mirrorSupported,
    can_bind_privileged_port: canPriv,
    resolved_ips: domain && !req.auto_dns ? ['198.51.100.84'] : [],
    port_conflict: portConflict,
    errors,
    warnings,
    ...(hints.length > 0 ? { hints } : {}),
  };
}

export function createMockMirror(req: Partial<CreateMirrorPayload>): {
  mirror?: MirrorRecordDTO;
  status?: number;
  code?: string;
  error?: string;
} {
  if (!req.node_id || !req.domain?.trim() || !isValidMirrorDomain(req.domain)) {
    return { status: 400, code: 'bad_request', error: 'node_id and valid domain are required' };
  }
  const tlsMode = (req.tls_mode ?? 'custom_pem') as MirrorTLSMode;
  const listenMode = (req.listen_mode ?? 'dedicated_port') as MirrorListenMode;
  const port = req.listen_port ?? (tlsMode === 'acme_alpn01' || listenMode !== 'dedicated_port' ? 443 : 2096);
  if (listenMode === 'haproxy_sni' && port !== 443) {
    return { status: 400, code: 'bad_request', error: `${listenMode} requires listen_port 443` };
  }
  const domain = req.domain.trim().toLowerCase().replace(/\.$/, '');
  if (mirrorsState.some((m) => m.domain === domain && m.listen_port === port)) {
    return { status: 409, code: 'conflict', error: 'mirror already exists for this domain and port' };
  }
  const isAcme = tlsMode === 'acme_dns01' || tlsMode === 'acme_alpn01';
  if (tlsMode === 'acme_dns01' && !req.dns_provider_id) {
    return { status: 400, code: 'bad_request', error: 'dns_provider_id is required for acme_dns01' };
  }
  if (tlsMode === 'acme_alpn01' && port !== 443) {
    return { status: 400, code: 'bad_request', error: 'acme_alpn01 requires listen_port 443' };
  }
  if (req.auto_dns && !req.dns_provider_id) {
    return { status: 400, code: 'bad_request', error: 'dns_provider_id is required for auto_dns' };
  }
  if (!isAcme && (!req.cert_pem?.trim() || !req.key_pem?.trim())) {
    return { status: 400, code: 'bad_request', error: 'cert_pem and key_pem are required' };
  }
  const node = getMockNode(req.node_id);
  if (!node) {
    return { status: 404, code: 'not_found', error: 'target node not found' };
  }
  const enabled = req.enabled ?? true;
  const created: MirrorRecordDTO = {
    id: nextMirrorId++,
    node_id: node.id,
    node_name: node.name,
    node_connection_mode: (node.connection_mode as 'direct' | 'reverse') ?? 'reverse',
    domain,
    url: buildMirrorOrigin(domain, port),
    listen_mode: listenMode,
    listen_port: port,
    tls_mode: tlsMode,
    ...(isAcme
      ? {
          acme_provider: req.acme_provider ?? 'letsencrypt',
          ...(req.acme_email ? { acme_email: req.acme_email } : {}),
          ...(tlsMode === 'acme_dns01' ? { acme_dns_provider: 'cloudflare' } : {}),
        }
      : {
          cert_not_after: '2027-12-01T00:00:00Z',
          cert_issuer: 'Example Origin CA',
          cert_fingerprint: 'deadbeef00112233445566778899',
        }),
    ...(req.dns_provider_id ? { dns_provider_id: req.dns_provider_id } : {}),
    ...(req.dns_zone_id ? { dns_zone_id: req.dns_zone_id } : {}),
    ...(req.dns_zone_name ? { dns_zone_name: req.dns_zone_name } : {}),
    auto_dns: Boolean(req.auto_dns),
    dns_proxied: Boolean(req.auto_dns && tlsMode !== 'acme_alpn01' && req.dns_proxied),
    has_cert: !isAcme,
    enabled,
    status: enabled ? 'provisioning' : 'disabled',
    last_latency_ms: 0,
    consecutive_failures: 0,
    last_error: '',
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  mirrorsState.push(created);
  return { mirror: { ...created } };
}

export function patchMockMirror(
  id: number,
  patch: Partial<UpdateMirrorPayload>,
): { mirror?: MirrorRecordDTO; status?: number; code?: string; error?: string } {
  const idx = mirrorsState.findIndex((m) => m.id === id);
  if (idx < 0) return { status: 404, code: 'not_found', error: 'mirror not found' };
  const cur = mirrorsState[idx]!;
  const nextDomain = (patch.domain ?? cur.domain).trim().toLowerCase().replace(/\.$/, '');
  const nextPort = patch.listen_port ?? cur.listen_port;
  const nextTlsMode = (patch.tls_mode ?? cur.tls_mode) as MirrorTLSMode;
  const dup = mirrorsState.some((m) => m.id !== id && m.domain === nextDomain && m.listen_port === nextPort);
  if (dup) {
    return { status: 409, code: 'conflict', error: 'mirror already exists for this domain and port' };
  }
  const enabled = patch.enabled ?? cur.enabled;
  const nextDnsProviderId = patch.clear_dns_provider
    ? undefined
    : (patch.dns_provider_id ?? cur.dns_provider_id);
  const nextAutoDns = patch.auto_dns ?? cur.auto_dns;
  const nextProxied =
    nextAutoDns && nextTlsMode !== 'acme_alpn01' ? (patch.dns_proxied ?? cur.dns_proxied) : false;
  const nextListenMode = (patch.listen_mode ?? cur.listen_mode) as MirrorListenMode;
  const needsReprovision =
    enabled &&
    (cur.status !== 'active' ||
      nextDomain !== cur.domain ||
      nextPort !== cur.listen_port ||
      nextListenMode !== cur.listen_mode ||
      nextTlsMode !== cur.tls_mode ||
      nextAutoDns !== cur.auto_dns ||
      nextProxied !== cur.dns_proxied ||
      !cur.enabled);
  const updated: MirrorRecordDTO = {
    ...cur,
    domain: nextDomain,
    listen_mode: nextListenMode,
    listen_port: nextPort,
    tls_mode: nextTlsMode,
    acme_provider: patch.acme_provider ?? cur.acme_provider,
    acme_email: patch.acme_email ?? cur.acme_email,
    dns_provider_id: nextDnsProviderId,
    dns_zone_id: patch.clear_dns_provider ? undefined : (patch.dns_zone_id ?? cur.dns_zone_id),
    dns_zone_name: patch.clear_dns_provider ? undefined : (patch.dns_zone_name ?? cur.dns_zone_name),
    auto_dns: nextAutoDns,
    dns_proxied: nextProxied,
    url: buildMirrorOrigin(nextDomain, nextPort),
    enabled,
    status: enabled ? (needsReprovision ? 'provisioning' : cur.status) : 'disabled',
    last_error: enabled && !needsReprovision ? cur.last_error : '',
    updated_at: STORY_NOW,
  };
  mirrorsState[idx] = updated;
  return { mirror: { ...updated } };
}

export function deleteMockMirror(id: number): boolean {
  const before = mirrorsState.length;
  mirrorsState = mirrorsState.filter((m) => m.id !== id);
  return mirrorsState.length < before;
}

export function checkMockMirror(id: number): MirrorRecordDTO | undefined {
  const idx = mirrorsState.findIndex((m) => m.id === id);
  if (idx < 0) return undefined;
  const cur = mirrorsState[idx]!;
  const updated: MirrorRecordDTO = {
    ...cur,
    status: cur.enabled ? 'active' : 'disabled',
    last_check_at: STORY_NOW,
    last_latency_ms: cur.enabled ? 19 : 0,
    consecutive_failures: 0,
    last_error: '',
    updated_at: STORY_NOW,
  };
  mirrorsState[idx] = updated;
  return { ...updated };
}

export function renewMockMirror(id: number): {
  mirror?: MirrorRecordDTO;
  status?: number;
  code?: string;
  error?: string;
} {
  const idx = mirrorsState.findIndex((m) => m.id === id);
  if (idx < 0) return { status: 404, code: 'not_found', error: 'mirror not found' };
  const cur = mirrorsState[idx]!;
  if (cur.tls_mode !== 'acme_dns01' && cur.tls_mode !== 'acme_alpn01') {
    return { status: 400, code: 'bad_request', error: 'manual renewal is only available for ACME mirrors' };
  }
  const updated: MirrorRecordDTO = {
    ...cur,
    cert_not_after: '2027-07-01T00:00:00Z',
    cert_issuer: cur.acme_provider === 'letsencrypt_staging' ? "Let's Encrypt Staging" : "Let's Encrypt",
    acme_last_renew_at: STORY_NOW,
    acme_last_error: '',
    status: cur.enabled ? 'active' : 'disabled',
    last_error: '',
    updated_at: STORY_NOW,
  };
  mirrorsState[idx] = updated;
  return { mirror: { ...updated } };
}
