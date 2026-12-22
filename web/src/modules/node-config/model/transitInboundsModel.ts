import type { Schemas } from '@/api/types';

export type TransitInboundTransport = Schemas['XrayTransitInboundConfig']['transport'];
import {
  XRAY_API_PORT,
  isReservedInboundTag,
  isValidInboundTagFormat,
  parseStrictPortString,
  parseXrayClientInbounds,
  resolveNodeOccupiedPorts,
} from './clientInboundsModel';
import { cloneConfigObject, isRecord } from './nodeCoreModel';
import { parseSingboxClientInbounds, isSingboxInboundUDP, resolveSingboxGlobalValues } from './singboxModel';
import { SINGBOX_CLASH_API_PORT } from './singboxRealityValidation';
import {
  type AnytlsTransitDraftFields,
  type AnytlsTransitFieldErrors,
  anytlsDraftFieldsFromRecord,
  applyAnytlsFieldsToConfig,
  emptyAnytlsTransitDraftFields,
} from './transitInboundAnytls';
import { normalizeTlsCertSource, resolveEffectiveInboundTlsCertSource } from './tlsCertsModel';

export type TransitInboundProtocol = 'vless' | 'anytls';

export const MAX_TRANSIT_INBOUNDS = 16;
export { SINGBOX_CLASH_API_PORT };

const RESERVED_TRANSIT_EXACT = new Set(['v4', 'v6', 'wg', 'wg-tcp']);
const RESERVED_TRANSIT_SUFFIXES = ['-v4', '-v6', '-wg', '-wg-tcp'] as const;
const SUGGESTED_TRANSIT_PORTS = [
  8445, 8446, 8447, 8448, 8449, 8450, 9444, 9445, 9446, 10444, 10445, 11444, 12444, 13444, 14444, 15444,
];

export type TransitInboundCoreKind = 'xray' | 'singbox';

export interface TransitInboundDraft extends AnytlsTransitDraftFields {
  tag: string;
  label: string;
  enabled: boolean;
  protocol: TransitInboundProtocol;
  port: string;
  transport: TransitInboundTransport;
  security_mode: Schemas['XraySecurityMode'];
  reality_mode: '' | 'self_steal' | 'external';
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  client_fingerprint: string;
  tls_cert_source: '' | Schemas['XrayTLSCertSource'];
  tls_acme_challenge: '' | Schemas['XrayTLSACMEChallenge'];
  tls_cert_file: string;
  tls_key_file: string;
  tls_sni: string;
  tls_alpn: string[];
  none_listen_addr: '127.0.0.1' | '::1';
  cdn_host: string;
  cdn_port: string;
  xhttp_path: string;
  xhttp_mode: '' | 'auto' | 'packet-up' | 'stream-up' | 'stream-one';
  xhttp_host: string;
  ws_path: string;
  ws_host: string;
  grpc_service_name: string;
  httpupgrade_path: string;
  httpupgrade_host: string;
}

export interface TransitInboundFieldErrors extends AnytlsTransitFieldErrors {
  tag?: string;
  port?: string;
  transport?: string;
  cover_tls_port?: string;
  cdn_port?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
  tls_sni?: string;
}

export type AnyTransitInboundConfig =
  Schemas['XrayTransitInboundConfig'] | Schemas['SingboxTransitInboundConfig'];

function asStr(v: unknown, fallback = ''): string {
  return typeof v === 'string' ? v : fallback;
}

function asPosInt(v: unknown): number {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.trunc(v) : 0;
}

function normalizeTransport(v: unknown, coreKind: TransitInboundCoreKind): TransitInboundTransport {
  const s = asStr(v, 'vision').trim().toLowerCase();
  if (s === 'vision' || s === 'ws' || s === 'grpc') return s;
  if (coreKind === 'xray' && (s === 'xhttp' || s === 'httpupgrade')) return s;
  return 'vision';
}

function normalizeProtocol(v: unknown, coreKind: TransitInboundCoreKind): TransitInboundProtocol {
  if (coreKind === 'singbox' && asStr(v).trim().toLowerCase() === 'anytls') {
    return 'anytls';
  }
  return 'vless';
}

function normalizeSecurity(
  v: unknown,
  protocol: TransitInboundProtocol = 'vless',
): Schemas['XraySecurityMode'] {
  if (protocol === 'anytls') return 'tls';
  const s = asStr(v, 'reality').trim().toLowerCase();
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

export function isReservedTransitInboundTag(tag: string): boolean {
  if (isReservedInboundTag(tag) || RESERVED_TRANSIT_EXACT.has(tag)) return true;
  return RESERVED_TRANSIT_SUFFIXES.some((sfx) => tag.endsWith(sfx));
}

export function isValidTransitInboundTag(tag: string): boolean {
  return isValidInboundTagFormat(tag);
}

export function parseTransitInbounds(
  coreConfig: Record<string, unknown>,
  coreKind: TransitInboundCoreKind,
): AnyTransitInboundConfig[] {
  const raw = coreConfig.transit_inbounds;
  if (!Array.isArray(raw)) return [];
  const items: AnyTransitInboundConfig[] = [];
  for (const entry of raw) {
    if (!isRecord(entry)) continue;
    const tag = asStr(entry.tag).trim();
    const port = asPosInt(entry.port);
    const protocol = normalizeProtocol(entry.protocol, coreKind);
    const security_mode = normalizeSecurity(entry.security_mode, protocol);
    const base = {
      ...(entry as Partial<Schemas['XrayTransitInboundConfig'] & Schemas['SingboxTransitInboundConfig']>),
      tag,
      port,
      enabled: typeof entry.enabled === 'boolean' ? entry.enabled : true,
      security_mode,
    };
    if (coreKind === 'singbox' && protocol === 'anytls') {
      const { transport: _drop, ...rest } = base;
      items.push({ ...rest, protocol: 'anytls' } as Schemas['SingboxTransitInboundConfig']);
    } else {
      items.push({ ...base, transport: normalizeTransport(entry.transport, coreKind) });
    }
  }
  return items;
}

export function writeTransitInbounds(
  coreConfig: Record<string, unknown>,
  inbounds: readonly AnyTransitInboundConfig[],
): Record<string, unknown> {
  const next = cloneConfigObject(coreConfig);
  if (inbounds.length === 0) {
    delete next.transit_inbounds;
  } else {
    next.transit_inbounds = inbounds.map(
      (item) => JSON.parse(JSON.stringify(item)) as AnyTransitInboundConfig,
    );
  }
  return next;
}

export function createEmptyTransitInboundDraft(port: number): TransitInboundDraft {
  return {
    tag: '',
    label: '',
    enabled: true,
    protocol: 'vless',
    port: String(port),
    transport: 'vision',
    security_mode: 'reality',
    reality_mode: '',
    reality_sni: '',
    reality_dest: '',
    cover_tls_port: '',
    client_fingerprint: '',
    tls_cert_source: '',
    tls_acme_challenge: '',
    tls_cert_file: '',
    tls_key_file: '',
    tls_sni: '',
    tls_alpn: [],
    none_listen_addr: '127.0.0.1',
    cdn_host: '',
    cdn_port: '',
    xhttp_path: '',
    xhttp_mode: '',
    xhttp_host: '',
    ws_path: '',
    ws_host: '',
    grpc_service_name: '',
    httpupgrade_path: '',
    httpupgrade_host: '',
    ...emptyAnytlsTransitDraftFields(),
  };
}

export function draftFromTransitInboundConfig(
  cfg: AnyTransitInboundConfig,
  coreKind: TransitInboundCoreKind,
): TransitInboundDraft {
  const rec = cfg as Record<string, unknown>;
  const protocol = normalizeProtocol(rec.protocol, coreKind);
  const rMode = asStr(rec.reality_mode).trim().toLowerCase();
  const certSrc = asStr(rec.tls_cert_source).trim().toLowerCase();
  const challenge = asStr(rec.tls_acme_challenge).trim().toLowerCase();
  const xhttpMode = asStr(rec.xhttp_mode).trim().toLowerCase();
  return {
    tag: cfg.tag,
    label: asStr(rec.label),
    enabled: cfg.enabled !== false,
    protocol,
    port: cfg.port > 0 ? String(cfg.port) : '',
    transport: normalizeTransport(cfg.transport, coreKind),
    security_mode: normalizeSecurity(cfg.security_mode, protocol),
    reality_mode: rMode === 'self_steal' || rMode === 'external' ? rMode : '',
    reality_sni: asStr(rec.reality_sni),
    reality_dest: asStr(rec.reality_dest),
    cover_tls_port: asPosInt(rec.cover_tls_port) ? String(asPosInt(rec.cover_tls_port)) : '',
    client_fingerprint: asStr(rec.client_fingerprint),
    tls_cert_source: certSrc === 'custom' || certSrc === 'managed_acme' ? certSrc : '',
    tls_acme_challenge: challenge === 'dns01' || challenge === 'tls_alpn01' ? challenge : '',
    tls_cert_file: asStr(rec.tls_cert_file),
    tls_key_file: asStr(rec.tls_key_file),
    tls_sni: asStr(rec.tls_sni),
    tls_alpn: Array.isArray(rec.tls_alpn)
      ? rec.tls_alpn.filter((x): x is string => typeof x === 'string')
      : [],
    none_listen_addr: asStr(rec.none_listen_addr) === '::1' ? '::1' : '127.0.0.1',
    cdn_host: asStr(rec.cdn_host),
    cdn_port: asPosInt(rec.cdn_port) ? String(asPosInt(rec.cdn_port)) : '',
    xhttp_path: asStr(rec.xhttp_path),
    xhttp_mode:
      xhttpMode === 'auto' ||
      xhttpMode === 'packet-up' ||
      xhttpMode === 'stream-up' ||
      xhttpMode === 'stream-one'
        ? xhttpMode
        : '',
    xhttp_host: asStr(rec.xhttp_host),
    ws_path: asStr(rec.ws_path),
    ws_host: asStr(rec.ws_host),
    grpc_service_name: asStr(rec.grpc_service_name),
    httpupgrade_path: asStr(rec.httpupgrade_path),
    httpupgrade_host: asStr(rec.httpupgrade_host),
    ...anytlsDraftFieldsFromRecord(rec),
  };
}

export function resolveTransitInboundEffectiveTlsCertSource(
  draft: Pick<TransitInboundDraft, 'tls_cert_source' | 'tls_cert_file' | 'tls_key_file'>,
  coreKind: TransitInboundCoreKind,
  coreConfig?: Record<string, unknown>,
): Schemas['XrayTLSCertSource'] {
  const parentSource =
    coreKind === 'xray' ? normalizeTlsCertSource(coreConfig?.transit_tls_cert_source) : 'custom';
  return resolveEffectiveInboundTlsCertSource({
    inboundSource: draft.tls_cert_source,
    inboundCertFile: draft.tls_cert_file,
    inboundKeyFile: draft.tls_key_file,
    parentSource,
  });
}

export function transitInboundConfigFromDraft(
  draft: TransitInboundDraft,
  coreKind: TransitInboundCoreKind,
  existing?: AnyTransitInboundConfig,
  coreConfig?: Record<string, unknown>,
): AnyTransitInboundConfig {
  const port = parseStrictPortString(draft.port) ?? 8445;
  const prev = existing as Record<string, unknown> | undefined;
  const isAnytls = coreKind === 'singbox' && draft.protocol === 'anytls';
  const effSecMode: Schemas['XraySecurityMode'] = isAnytls ? 'tls' : draft.security_mode;
  const out: Record<string, unknown> = {
    tag: draft.tag.trim().toLowerCase(),
    enabled: draft.enabled,
    port,
    security_mode: effSecMode,
  };
  if (isAnytls) {
    out.protocol = 'anytls';
  } else {
    out.transport = draft.transport;
  }
  if (draft.label.trim()) out.label = draft.label.trim();
  if (draft.client_fingerprint.trim()) out.client_fingerprint = draft.client_fingerprint.trim();
  if (effSecMode === 'reality') {
    if (draft.reality_mode) out.reality_mode = draft.reality_mode;
    if (draft.reality_sni.trim()) out.reality_sni = draft.reality_sni.trim();
    if (draft.reality_dest.trim()) out.reality_dest = draft.reality_dest.trim();
    const cover = parseStrictPortString(draft.cover_tls_port);
    if (cover !== null) out.cover_tls_port = cover;
    if (Array.isArray(prev?.short_ids)) {
      const sids = prev.short_ids.filter((x): x is string => typeof x === 'string' && x.trim() !== '');
      if (sids.length > 0) out.short_ids = sids;
    }
    if (coreKind === 'xray' && typeof prev?.spider_x === 'string' && prev.spider_x.trim()) {
      out.spider_x = prev.spider_x.trim();
    }
  } else if (effSecMode === 'tls') {
    const effCertSource = resolveTransitInboundEffectiveTlsCertSource(draft, coreKind, coreConfig);
    if (draft.tls_cert_source) out.tls_cert_source = draft.tls_cert_source;
    if (effCertSource === 'managed_acme') {
      if (draft.tls_acme_challenge) out.tls_acme_challenge = draft.tls_acme_challenge;
    } else {
      if (draft.tls_cert_file.trim()) out.tls_cert_file = draft.tls_cert_file.trim();
      if (draft.tls_key_file.trim()) out.tls_key_file = draft.tls_key_file.trim();
    }
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim();
    if (draft.tls_alpn.length > 0) out.tls_alpn = [...draft.tls_alpn];
  } else {
    out.none_listen_addr = draft.none_listen_addr;
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim();
    if (draft.tls_alpn.length > 0) out.tls_alpn = [...draft.tls_alpn];
  }
  if (effSecMode !== 'reality') {
    if (draft.cdn_host.trim()) out.cdn_host = draft.cdn_host.trim();
    const cdnPort = parseStrictPortString(draft.cdn_port);
    if (cdnPort !== null) out.cdn_port = cdnPort;
  }
  if (isAnytls) {
    applyAnytlsFieldsToConfig(out, draft);
    return out as unknown as AnyTransitInboundConfig;
  }
  if (coreKind === 'xray' && draft.transport === 'xhttp') {
    if (draft.xhttp_path.trim()) out.xhttp_path = draft.xhttp_path.trim();
    if (draft.xhttp_mode) out.xhttp_mode = draft.xhttp_mode;
    if (draft.xhttp_host.trim()) out.xhttp_host = draft.xhttp_host.trim();
    if (isRecord(prev?.xmux) && Object.keys(prev.xmux).length > 0) {
      out.xmux = JSON.parse(JSON.stringify(prev.xmux)) as Record<string, unknown>;
    }
  } else if (draft.transport === 'ws') {
    if (draft.ws_path.trim()) out.ws_path = draft.ws_path.trim();
    if (draft.ws_host.trim()) out.ws_host = draft.ws_host.trim();
  } else if (draft.transport === 'grpc') {
    if (draft.grpc_service_name.trim()) out.grpc_service_name = draft.grpc_service_name.trim();
  } else if (coreKind === 'xray' && draft.transport === 'httpupgrade') {
    if (draft.httpupgrade_path.trim()) out.httpupgrade_path = draft.httpupgrade_path.trim();
    if (draft.httpupgrade_host.trim()) out.httpupgrade_host = draft.httpupgrade_host.trim();
  }
  return out as unknown as AnyTransitInboundConfig;
}

export function resolveTransitOccupiedPorts(
  coreConfig: Record<string, unknown>,
  coreKind: TransitInboundCoreKind,
  node?: Schemas['NodeDTO'],
  excludeIndex?: number,
): {
  primaryTransitPort: number;
  clientPorts: Set<number>;
  otherTransitPorts: Set<number>;
  coverPorts: Set<number>;
} {
  const transitList = parseTransitInbounds(coreConfig, coreKind);
  const otherTransitPorts = new Set<number>();
  const coverPorts = new Set<number>();
  const clientPorts = new Set<number>();

  transitList.forEach((item, idx) => {
    if (idx === excludeIndex) return;
    if (item.port > 0) otherTransitPorts.add(item.port);
    if (typeof item.cover_tls_port === 'number' && item.cover_tls_port > 0) {
      coverPorts.add(item.cover_tls_port);
    }
  });

  if (coreKind === 'xray') {
    const occ = resolveNodeOccupiedPorts(coreConfig, node);
    if (occ.primaryPort !== null) clientPorts.add(occ.primaryPort);
    for (const ib of parseXrayClientInbounds(coreConfig)) {
      if (ib.port > 0) clientPorts.add(ib.port);
    }
    if (occ.primaryCoverPort !== null) coverPorts.add(occ.primaryCoverPort);
    for (const cp of occ.otherCoverPorts) coverPorts.add(cp);
    return { primaryTransitPort: occ.transitPort, clientPorts, otherTransitPorts, coverPorts };
  }

  const sbGlobals = resolveSingboxGlobalValues(coreConfig, node);
  const primaryTransitPort = sbGlobals.transit_port;
  const sbClientInbounds = parseSingboxClientInbounds(coreConfig);
  if (sbClientInbounds.length === 0) {
    clientPorts.add(443);
  } else {
    for (const ib of sbClientInbounds) {
      if (ib.enabled === false) continue;
      if (!isSingboxInboundUDP(ib.protocol) && ib.port > 0) {
        clientPorts.add(ib.port);
      }
      const sec = ib.security_mode || (ib.protocol === 'vless' ? 'reality' : 'tls');
      const rMode = ib.reality_mode || '';
      if (
        sec === 'reality' &&
        (rMode === '' || rMode === 'self_steal') &&
        typeof ib.cover_tls_port === 'number' &&
        ib.cover_tls_port > 0
      ) {
        coverPorts.add(ib.cover_tls_port);
      }
    }
  }
  if (sbGlobals.reality_mode === 'self_steal' && sbGlobals.cover_tls_port > 0) {
    coverPorts.add(sbGlobals.cover_tls_port);
  }
  return { primaryTransitPort, clientPorts, otherTransitPorts, coverPorts };
}

export function suggestNextTransitPort(
  coreConfig: Record<string, unknown>,
  coreKind: TransitInboundCoreKind,
  node?: Schemas['NodeDTO'],
): number {
  const occ = resolveTransitOccupiedPorts(coreConfig, coreKind, node);
  const busy = new Set<number>([
    XRAY_API_PORT,
    ...(coreKind === 'singbox' ? [SINGBOX_CLASH_API_PORT] : []),
    occ.primaryTransitPort,
    ...occ.clientPorts,
    ...occ.otherTransitPorts,
    ...occ.coverPorts,
  ]);
  for (const p of SUGGESTED_TRANSIT_PORTS) {
    if (!busy.has(p)) return p;
  }
  for (let p = 20000; p < 60000; p += 1) {
    if (!busy.has(p)) return p;
  }
  return 8445;
}
