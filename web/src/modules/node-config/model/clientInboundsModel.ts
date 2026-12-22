import type { Schemas } from '@/api/types';
import { cloneConfigObject, isRecord, parseShortIdsInput } from './nodeCoreModel';
import { normalizeOptionalTlsCertSource, normalizeTlsAcmeChallenge } from './tlsCertsModel';
import {
  normalizeXraySecurityMode,
  resolveXraySecurityValues,
  type XraySplitDownloadValues,
} from './xraySecurityModel';

export const MAX_XRAY_CLIENT_INBOUNDS = 16;
export const XRAY_API_PORT = 10085;

const INBOUND_TAG_RE = /^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$/;
const RESERVED_EXACT_TAGS = new Set([
  'default',
  'primary',
  'api',
  'client',
  'transit',
  'direct',
  'block',
  'blackhole',
]);
const RESERVED_TAG_PREFIXES = ['client-', 'transit', 'api-', 'egress-', 'chain-'] as const;

const SUGGESTED_PORTS = [
  2443, 2053, 2083, 2087, 2096, 8445, 8446, 8447, 8448, 8449, 2444, 2445, 2446, 2447, 2448, 2449, 10443,
  11443, 12443, 13443,
];

export type InboundAcceptProxyMode = 'auto' | 'on' | 'off';

export interface XrayClientInboundDraft {
  tag: string;
  label: string;
  enabled: boolean;
  port: string;
  transport: Schemas['ClientTransport'];
  security_mode: Schemas['XraySecurityMode'];
  behind_sni_mux: boolean;
  accept_proxy_mode: InboundAcceptProxyMode;
  reality_mode: '' | 'self_steal' | 'external';
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  short_ids: string[];
  client_fingerprint: string;
  spider_x: string;
  tls_cert_source: '' | Schemas['XrayTLSCertSource'];
  tls_acme_challenge: '' | Schemas['XrayTLSACMEChallenge'];
  tls_cert_file: string;
  tls_key_file: string;
  tls_sni: string;
  tls_alpn: string[];
  tls_reject_unknown_sni: boolean;
  none_listen_addr: '127.0.0.1' | '::1';
  cdn_host: string;
  cdn_port: string;
  xhttp_path: string;
  xhttp_mode: '' | 'auto' | 'packet-up' | 'stream-up' | 'stream-one';
  xhttp_host: string;
  x_padding_bytes: string;
  ws_path: string;
  ws_host: string;
  grpc_service_name: string;
  httpupgrade_path: string;
  httpupgrade_host: string;
  xhttp_download: XraySplitDownloadValues;
  xmux?: Record<string, unknown>;
}

export interface InboundFieldErrors {
  tag?: string;
  port?: string;
  cover_tls_port?: string;
  cdn_port?: string;
  x_padding_bytes?: string;
  transport?: string;
  behind_sni_mux?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
  tls_sni?: string;
  xhttp_download?: string;
}

function asStr(v: unknown, fallback = ''): string {
  return typeof v === 'string' ? v : fallback;
}

function asOptPosInt(v: unknown): number | undefined {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.trunc(v) : undefined;
}

function asTransport(v: unknown): Schemas['ClientTransport'] {
  const s = asStr(v, 'xhttp').trim().toLowerCase();
  if (s === 'vision' || s === 'ws' || s === 'grpc' || s === 'httpupgrade') return s;
  return 'xhttp';
}

function asXhttpMode(v: unknown): '' | 'auto' | 'packet-up' | 'stream-up' | 'stream-one' {
  const s = asStr(v).trim().toLowerCase();
  if (s === 'auto' || s === 'packet-up' || s === 'stream-up' || s === 'stream-one') return s;
  return '';
}

function asRealityMode(v: unknown): '' | 'self_steal' | 'external' {
  const s = asStr(v).trim().toLowerCase();
  if (s === 'self_steal' || s === 'external') return s;
  return '';
}

export function parseStrictPortString(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const n = Number.parseInt(trimmed, 10);
  if (!Number.isSafeInteger(n) || n < 1 || n > 65535) return null;
  return n;
}

export function isReservedInboundTag(tag: string): boolean {
  if (RESERVED_EXACT_TAGS.has(tag)) return true;
  return RESERVED_TAG_PREFIXES.some((prefix) => tag.startsWith(prefix));
}

export function isValidInboundTagFormat(tag: string): boolean {
  if (tag.length < 1 || tag.length > 32) return false;
  if (tag.includes('--')) return false;
  return INBOUND_TAG_RE.test(tag);
}

export function parseXrayClientInbounds(
  coreConfig: Record<string, unknown>,
): Schemas['XrayClientInboundConfig'][] {
  const raw = coreConfig.client_inbounds;
  if (!Array.isArray(raw)) return [];
  const items: Schemas['XrayClientInboundConfig'][] = [];
  for (const entry of raw) {
    if (!isRecord(entry)) continue;
    const enabled = typeof entry.enabled === 'boolean' ? entry.enabled : true;
    const behindSniMux = typeof entry.behind_sni_mux === 'boolean' ? entry.behind_sni_mux : false;
    const port = typeof entry.port === 'number' && Number.isFinite(entry.port) ? Math.trunc(entry.port) : 0;
    const cfg: Schemas['XrayClientInboundConfig'] = {
      ...(entry as Partial<Schemas['XrayClientInboundConfig']>),
      tag: asStr(entry.tag).trim(),
      enabled,
      behind_sni_mux: behindSniMux,
      port,
      transport: asTransport(entry.transport),
    };
    items.push(cfg);
  }
  return items;
}

export function writeXrayClientInbounds(
  coreConfig: Record<string, unknown>,
  inbounds: readonly Schemas['XrayClientInboundConfig'][],
): Record<string, unknown> {
  const next = cloneConfigObject(coreConfig);
  if (inbounds.length === 0) {
    delete next.client_inbounds;
  } else {
    next.client_inbounds = inbounds.map(
      (item) => JSON.parse(JSON.stringify(item)) as Schemas['XrayClientInboundConfig'],
    );
  }
  return next;
}

export function resolvePrimaryListenPort(
  coreConfig: Record<string, unknown>,
  node?: Schemas['NodeDTO'],
): number {
  const secMode = normalizeXraySecurityMode(coreConfig.security_mode);
  const sniMux =
    typeof coreConfig.exit_sni_mux === 'boolean'
      ? coreConfig.exit_sni_mux
      : Boolean(node?.exit_sni_mux || node?.behind_sni_mux);
  const directPort = asOptPosInt(coreConfig.direct_port) ?? node?.direct_port ?? 8443;
  return secMode === 'none' || sniMux ? directPort : 443;
}

export function isDomainHostname(host: string): boolean {
  const trimmed = host.trim();
  if (!trimmed || trimmed.includes(':')) return false;
  return !/^\d{1,3}(\.\d{1,3}){3}$/.test(trimmed);
}

export function resolveNodeOccupiedPorts(
  coreConfig: Record<string, unknown>,
  node?: Schemas['NodeDTO'],
  excludeInboundIndex?: number,
): {
  primaryPort: number | null;
  transitPort: number;
  primaryCoverPort: number | null;
  primaryUsesMux: boolean;
  otherInboundPorts: Set<number>;
  otherCoverPorts: Set<number>;
} {
  const primaryEnabled = coreConfig.primary_inbound_enabled !== false;
  const primaryPort = primaryEnabled ? resolvePrimaryListenPort(coreConfig, node) : null;
  const transitPort = asOptPosInt(coreConfig.transit_port) ?? node?.transit_port ?? 8444;
  const primarySec = normalizeXraySecurityMode(coreConfig.security_mode);
  const primaryRealityMode =
    asRealityMode(coreConfig.reality_mode) || asRealityMode(node?.reality_mode) || 'self_steal';
  const primaryUsesMux =
    primaryEnabled &&
    (typeof coreConfig.exit_sni_mux === 'boolean'
      ? coreConfig.exit_sni_mux
      : Boolean(node?.exit_sni_mux || node?.behind_sni_mux));
  const primaryCoverPort =
    primaryEnabled && primarySec === 'reality' && primaryRealityMode === 'self_steal'
      ? (asOptPosInt(coreConfig.cover_tls_port) ?? node?.cover_tls_port ?? 9443)
      : null;
  const inbounds = parseXrayClientInbounds(coreConfig);
  const otherInboundPorts = new Set<number>();
  const otherCoverPorts = new Set<number>();

  inbounds.forEach((ib, idx) => {
    if (idx === excludeInboundIndex) return;
    if (ib.port > 0) otherInboundPorts.add(ib.port);
    if (typeof ib.cover_tls_port === 'number' && ib.cover_tls_port > 0) {
      otherCoverPorts.add(ib.cover_tls_port);
    }
  });

  return { primaryPort, transitPort, primaryCoverPort, primaryUsesMux, otherInboundPorts, otherCoverPorts };
}

export function suggestNextInboundPort(
  coreConfig: Record<string, unknown>,
  node?: Schemas['NodeDTO'],
): number {
  const { primaryPort, transitPort, primaryCoverPort, otherInboundPorts, otherCoverPorts } =
    resolveNodeOccupiedPorts(coreConfig, node);
  const busy = new Set<number>([
    XRAY_API_PORT,
    ...(primaryPort !== null ? [primaryPort] : []),
    transitPort,
    ...(primaryCoverPort !== null ? [primaryCoverPort] : []),
    ...otherInboundPorts,
    ...otherCoverPorts,
  ]);
  for (const candidate of SUGGESTED_PORTS) {
    if (!busy.has(candidate)) return candidate;
  }
  for (let p = 20000; p < 60000; p += 1) {
    if (!busy.has(p)) return p;
  }
  return 2443;
}

export function createEmptyInboundDraft(suggestedPort: number): XrayClientInboundDraft {
  return {
    tag: '',
    label: '',
    enabled: true,
    port: String(suggestedPort),
    transport: 'vision',
    security_mode: 'reality',
    behind_sni_mux: false,
    accept_proxy_mode: 'auto',
    reality_mode: '',
    reality_sni: '',
    reality_dest: '',
    cover_tls_port: '',
    short_ids: [],
    client_fingerprint: '',
    spider_x: '',
    tls_cert_source: '',
    tls_acme_challenge: '',
    tls_cert_file: '',
    tls_key_file: '',
    tls_sni: '',
    tls_alpn: [],
    tls_reject_unknown_sni: false,
    none_listen_addr: '127.0.0.1',
    cdn_host: '',
    cdn_port: '',
    xhttp_path: '',
    xhttp_mode: '',
    xhttp_host: '',
    x_padding_bytes: '',
    ws_path: '',
    ws_host: '',
    grpc_service_name: '',
    httpupgrade_path: '',
    httpupgrade_host: '',
    xhttp_download: resolveXraySecurityValues({}).xhttp_download,
  };
}

export function draftFromInboundConfig(cfg: Schemas['XrayClientInboundConfig']): XrayClientInboundDraft {
  const sec = resolveXraySecurityValues(cfg as unknown as Record<string, unknown>);
  const acceptProxyMode: InboundAcceptProxyMode =
    cfg.accept_proxy_protocol === true ? 'on' : cfg.accept_proxy_protocol === false ? 'off' : 'auto';
  const shortIds = Array.isArray(cfg.short_ids)
    ? cfg.short_ids.filter((s): s is string => typeof s === 'string')
    : [];

  return {
    tag: cfg.tag,
    label: cfg.label ?? '',
    enabled: cfg.enabled !== false,
    port: cfg.port > 0 ? String(cfg.port) : '',
    transport: asTransport(cfg.transport),
    security_mode: sec.security_mode,
    behind_sni_mux: Boolean(cfg.behind_sni_mux),
    accept_proxy_mode: acceptProxyMode,
    reality_mode: asRealityMode(cfg.reality_mode),
    reality_sni: cfg.reality_sni ?? '',
    reality_dest: cfg.reality_dest ?? '',
    cover_tls_port:
      typeof cfg.cover_tls_port === 'number' && cfg.cover_tls_port > 0 ? String(cfg.cover_tls_port) : '',
    short_ids: shortIds,
    client_fingerprint: cfg.client_fingerprint ?? '',
    spider_x: cfg.spider_x ?? '',
    tls_cert_source: normalizeOptionalTlsCertSource(cfg.tls_cert_source),
    tls_acme_challenge: normalizeTlsAcmeChallenge(cfg.tls_acme_challenge),
    tls_cert_file: sec.tls_cert_file,
    tls_key_file: sec.tls_key_file,
    tls_sni: sec.tls_sni,
    tls_alpn: sec.tls_alpn,
    tls_reject_unknown_sni: sec.tls_reject_unknown_sni,
    none_listen_addr: sec.none_listen_addr,
    cdn_host: sec.cdn_host,
    cdn_port: sec.cdn_port !== undefined ? String(sec.cdn_port) : '',
    xhttp_path: cfg.xhttp_path ?? '',
    xhttp_mode: asXhttpMode(cfg.xhttp_mode),
    xhttp_host: sec.xhttp_host,
    x_padding_bytes: cfg.x_padding_bytes ?? '',
    ws_path: cfg.ws_path ?? '',
    ws_host: cfg.ws_host ?? '',
    grpc_service_name: cfg.grpc_service_name ?? '',
    httpupgrade_path: cfg.httpupgrade_path ?? '',
    httpupgrade_host: cfg.httpupgrade_host ?? '',
    xhttp_download: sec.xhttp_download,
    xmux: isRecord(cfg.xmux) ? cfg.xmux : undefined,
  };
}

export function inboundConfigFromDraft(draft: XrayClientInboundDraft): Schemas['XrayClientInboundConfig'] {
  const port = parseStrictPortString(draft.port) ?? 0;
  const out: Schemas['XrayClientInboundConfig'] = {
    tag: draft.tag.trim().toLowerCase(),
    enabled: draft.enabled,
    behind_sni_mux: draft.behind_sni_mux,
    port,
    transport: draft.transport,
    security_mode: draft.security_mode,
  };

  if (draft.label.trim()) out.label = draft.label.trim();
  if (draft.accept_proxy_mode === 'on') out.accept_proxy_protocol = true;
  if (draft.accept_proxy_mode === 'off') out.accept_proxy_protocol = false;

  const trimmedFp = draft.client_fingerprint.trim();
  if (trimmedFp) out.client_fingerprint = trimmedFp;

  if (draft.security_mode === 'reality') {
    if (draft.reality_mode) out.reality_mode = draft.reality_mode;
    if (draft.reality_sni.trim()) out.reality_sni = draft.reality_sni.trim().toLowerCase();
    if (draft.reality_dest.trim()) out.reality_dest = draft.reality_dest.trim();
    const coverPort = parseStrictPortString(draft.cover_tls_port);
    if (coverPort !== null) out.cover_tls_port = coverPort;
    const sids = parseShortIdsInput(draft.short_ids.join(', '));
    if (sids.length > 0) out.short_ids = sids;
    if (draft.spider_x.trim()) out.spider_x = draft.spider_x.trim();
  } else if (draft.security_mode === 'tls') {
    if (draft.tls_cert_source) out.tls_cert_source = draft.tls_cert_source;
    if (draft.tls_cert_source === 'managed_acme' && draft.tls_acme_challenge) {
      out.tls_acme_challenge = draft.tls_acme_challenge;
    }
    if (draft.tls_cert_file.trim()) out.tls_cert_file = draft.tls_cert_file.trim();
    if (draft.tls_key_file.trim()) out.tls_key_file = draft.tls_key_file.trim();
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim().toLowerCase();
    if (draft.tls_alpn.length > 0) {
      out.tls_alpn = draft.tls_alpn as ('h2' | 'http/1.1' | 'h3')[];
    }
    if (draft.tls_reject_unknown_sni) out.tls_reject_unknown_sni = true;
    if (draft.cdn_host.trim()) out.cdn_host = draft.cdn_host.trim();
    const cdnPort = parseStrictPortString(draft.cdn_port);
    if (cdnPort !== null) out.cdn_port = cdnPort;
  } else {
    out.none_listen_addr = draft.none_listen_addr;
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim().toLowerCase();
    if (draft.tls_alpn.length > 0) {
      out.tls_alpn = draft.tls_alpn as ('h2' | 'http/1.1' | 'h3')[];
    }
    if (draft.cdn_host.trim()) out.cdn_host = draft.cdn_host.trim();
    const cdnPort = parseStrictPortString(draft.cdn_port);
    if (cdnPort !== null) out.cdn_port = cdnPort;
  }

  if (draft.transport === 'xhttp') {
    if (draft.xhttp_path.trim()) out.xhttp_path = draft.xhttp_path.trim();
    if (draft.xhttp_mode) out.xhttp_mode = draft.xhttp_mode;
    if (draft.xhttp_host.trim()) out.xhttp_host = draft.xhttp_host.trim();
    if (draft.x_padding_bytes.trim()) out.x_padding_bytes = draft.x_padding_bytes.trim();
    if (draft.xmux && Object.keys(draft.xmux).length > 0) out.xmux = draft.xmux;
    if (draft.xhttp_download.enabled) {
      const dl = draft.xhttp_download;
      out.xhttp_download = {
        enabled: true,
        target_mode: dl.target_mode,
        ...(dl.target_mode === 'node' && dl.node_id ? { node_id: dl.node_id } : {}),
        ...(dl.target_mode === 'explicit' && dl.address.trim() ? { address: dl.address.trim() } : {}),
        ...(dl.port ? { port: dl.port } : {}),
        ...(dl.security ? { security: dl.security } : {}),
        ...(dl.sni.trim() ? { sni: dl.sni.trim() } : {}),
        ...(dl.alpn.length > 0 ? { alpn: dl.alpn as ('h2' | 'http/1.1' | 'h3')[] } : {}),
        ...(dl.fingerprint.trim() ? { fingerprint: dl.fingerprint.trim() } : {}),
        ...(dl.reality_public_key.trim() ? { reality_public_key: dl.reality_public_key.trim() } : {}),
        ...(dl.reality_short_id.trim() ? { reality_short_id: dl.reality_short_id.trim() } : {}),
        ...(dl.reality_spider_x.trim() ? { reality_spider_x: dl.reality_spider_x.trim() } : {}),
        ...(dl.xhttp_host.trim() ? { xhttp_host: dl.xhttp_host.trim() } : {}),
        ...(dl.xhttp_path.trim() ? { xhttp_path: dl.xhttp_path.trim() } : {}),
        ...(dl.xhttp_mode
          ? { xhttp_mode: dl.xhttp_mode as 'auto' | 'packet-up' | 'stream-up' | 'stream-one' }
          : {}),
      };
    }
  } else if (draft.transport === 'ws') {
    if (draft.ws_path.trim()) out.ws_path = draft.ws_path.trim();
    if (draft.ws_host.trim()) out.ws_host = draft.ws_host.trim();
  } else if (draft.transport === 'grpc') {
    if (draft.grpc_service_name.trim()) out.grpc_service_name = draft.grpc_service_name.trim();
  } else if (draft.transport === 'httpupgrade') {
    if (draft.httpupgrade_path.trim()) out.httpupgrade_path = draft.httpupgrade_path.trim();
    if (draft.httpupgrade_host.trim()) out.httpupgrade_host = draft.httpupgrade_host.trim();
  }

  return out;
}
