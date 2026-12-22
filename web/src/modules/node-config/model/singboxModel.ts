import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { isDomainHostname } from './clientInboundsModel';
import { cloneConfigObject, isRecord } from './nodeCoreModel';
import { validateSingboxMasqueradeValue } from './singboxMasquerade';
import { validateSingboxNodeReality } from './singboxRealityValidation';
import {
  normalizeOptionalTlsCertSource,
  normalizeTlsAcmeChallenge,
  resolveEffectiveInboundTlsCertSource,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';

export type SingboxProtocol = 'hysteria2' | 'tuic' | 'anytls' | 'vless';

export const SINGBOX_ALPN_OPTIONS = ['h3', 'h2', 'http/1.1'] as const;
export type SingboxAlpnToken = (typeof SINGBOX_ALPN_OPTIONS)[number];

export function toggleSingboxAlpn(
  current: readonly SingboxAlpnToken[],
  token: SingboxAlpnToken,
): SingboxAlpnToken[] {
  const next = new Set(current);
  if (next.has(token)) {
    next.delete(token);
  } else {
    next.add(token);
  }
  return SINGBOX_ALPN_OPTIONS.filter((opt) => next.has(opt));
}

export interface SingboxResolvedGlobal {
  log_level: string;
  transit_port: number;
  transit_transport: 'vision' | 'ws' | 'grpc';
  transit_ws_path: string;
  transit_grpc_service_name: string;
  reality_mode: 'self_steal' | 'external';
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: number;
  domain_strategy: string;
  block_private_ips: 'auto' | 'true' | 'false';
  sniff: boolean;
}

export type SingboxRealityNodeDefaults = Pick<
  Schemas['NodeDTO'],
  'reality_mode' | 'reality_sni' | 'reality_dest' | 'cover_tls_port'
>;

const SLUG_RE = /^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$/;
const PORT_DIGITS_RE = /^[0-9]+$/;

export function isValidSingboxPortHopping(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed) {
    return true;
  }
  const sep = trimmed.includes(':') && !trimmed.includes('-') ? ':' : '-';
  const parts = trimmed.split(sep);
  if (parts.length !== 2 || !PORT_DIGITS_RE.test(parts[0]!) || !PORT_DIGITS_RE.test(parts[1]!)) {
    return false;
  }
  const start = Number(parts[0]);
  const end = Number(parts[1]);
  return Number.isInteger(start) && Number.isInteger(end) && start >= 1 && start < end && end <= 65535;
}

function asStr(val: unknown, fallback = ''): string {
  return typeof val === 'string' ? val : fallback;
}

function asNum(val: unknown, fallback: number): number {
  return typeof val === 'number' && Number.isFinite(val) ? Math.trunc(val) : fallback;
}

function asBool(val: unknown, fallback: boolean): boolean {
  return typeof val === 'boolean' ? val : fallback;
}

function normalizeBlockPrivate(val: unknown): 'auto' | 'true' | 'false' {
  if (typeof val === 'boolean') return val ? 'true' : 'false';
  const s = asStr(val, 'auto').trim().toLowerCase();
  if (s === 'true' || s === 'false') return s;
  return 'auto';
}

function hasOwn(obj: Record<string, unknown>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

export function resolveSingboxGlobalValues(
  coreConfig: Record<string, unknown>,
  node?: Partial<SingboxRealityNodeDefaults>,
): SingboxResolvedGlobal {
  const ttRaw = asStr(coreConfig.transit_transport, 'vision').trim().toLowerCase();
  const transit_transport = ttRaw === 'ws' || ttRaw === 'grpc' ? ttRaw : 'vision';

  const modeRaw = hasOwn(coreConfig, 'reality_mode')
    ? asStr(coreConfig.reality_mode, '').trim().toLowerCase()
    : (node?.reality_mode ?? '').trim().toLowerCase();
  const reality_mode: 'self_steal' | 'external' = modeRaw === 'external' ? 'external' : 'self_steal';

  const reality_sni = hasOwn(coreConfig, 'reality_sni')
    ? asStr(coreConfig.reality_sni, '')
    : (node?.reality_sni ?? '');
  const reality_dest = hasOwn(coreConfig, 'reality_dest')
    ? asStr(coreConfig.reality_dest, '')
    : (node?.reality_dest ?? '');
  const cover_tls_port = hasOwn(coreConfig, 'cover_tls_port')
    ? asNum(coreConfig.cover_tls_port, 0)
    : (node?.cover_tls_port ?? 0);

  return {
    log_level: asStr(coreConfig.log_level, 'warn') || 'warn',
    transit_port: asNum(coreConfig.transit_port, 8444) || 8444,
    transit_transport,
    transit_ws_path: asStr(coreConfig.transit_ws_path, '/transit-ws') || '/transit-ws',
    transit_grpc_service_name: asStr(coreConfig.transit_grpc_service_name, 'transit-grpc') || 'transit-grpc',
    reality_mode,
    reality_sni,
    reality_dest,
    cover_tls_port,
    domain_strategy: asStr(coreConfig.domain_strategy, 'auto') || 'auto',
    block_private_ips: normalizeBlockPrivate(coreConfig.block_private_ips),
    sniff: asBool(coreConfig.sniff, true),
  };
}

export function parseSingboxClientInbounds(
  coreConfig: Record<string, unknown> | undefined,
): Schemas['SingboxInboundConfig'][] {
  if (!coreConfig || !Array.isArray(coreConfig.client_inbounds)) return [];
  const out: Schemas['SingboxInboundConfig'][] = [];
  for (const item of coreConfig.client_inbounds) {
    if (!isRecord(item)) continue;
    const protocolRaw = asStr(item.protocol, 'hysteria2').trim().toLowerCase();
    const protocol: SingboxProtocol =
      protocolRaw === 'tuic' || protocolRaw === 'anytls' || protocolRaw === 'vless'
        ? protocolRaw
        : 'hysteria2';
    out.push({
      ...(item as unknown as Schemas['SingboxInboundConfig']),
      tag: asStr(item.tag, ''),
      protocol,
      port: asNum(item.port, 8443),
    });
  }
  return out;
}

export function updateSingboxClientInbounds(
  coreConfig: Record<string, unknown>,
  inbounds: Schemas['SingboxInboundConfig'][],
): Record<string, unknown> {
  const next = cloneConfigObject(coreConfig);
  if (inbounds.length === 0) {
    next.client_inbounds = [];
  } else {
    next.client_inbounds = inbounds.map((ib) => ({ ...ib }));
  }
  return next;
}

export function withStarterSingboxInbound(coreConfig: Record<string, unknown>): Record<string, unknown> {
  if (parseSingboxClientInbounds(coreConfig).length > 0) {
    return coreConfig;
  }
  return updateSingboxClientInbounds(coreConfig, [createDefaultSingboxInbound('hysteria2', [])]);
}

export function createDefaultSingboxInbound(
  protocol: SingboxProtocol,
  existing: readonly Schemas['SingboxInboundConfig'][],
): Schemas['SingboxInboundConfig'] {
  const usedTags = new Set(existing.map((i) => i.tag));
  const usedPorts = new Set(existing.map((i) => i.port));

  const prefixMap: Record<SingboxProtocol, string> = {
    hysteria2: 'hy2',
    tuic: 'tuic',
    anytls: 'anytls',
    vless: 'vless',
  };
  const defaultPorts: Record<SingboxProtocol, number> = {
    hysteria2: 8443,
    tuic: 9443,
    anytls: 10443,
    vless: 443,
  };

  let port = defaultPorts[protocol];
  while (usedPorts.has(port) && port < 65535) {
    port += 1;
  }

  const basePrefix = prefixMap[protocol];
  let tag = `${basePrefix}-${port}`;
  let idx = 2;
  while (usedTags.has(tag)) {
    tag = `${basePrefix}-${port}-${idx}`;
    idx += 1;
  }

  const base: Schemas['SingboxInboundConfig'] = {
    tag,
    enabled: true,
    protocol,
    port,
    security_mode: protocol === 'vless' ? 'reality' : 'tls',
  };

  switch (protocol) {
    case 'hysteria2':
      return { ...base, tls_cert_file: '/etc/sing-box/cert.pem', tls_key_file: '/etc/sing-box/key.pem' };
    case 'tuic':
      return {
        ...base,
        tls_cert_file: '/etc/sing-box/cert.pem',
        tls_key_file: '/etc/sing-box/key.pem',
        congestion_control: 'bbr',
      };
    case 'anytls':
      return {
        ...base,
        tls_cert_file: '/etc/sing-box/cert.pem',
        tls_key_file: '/etc/sing-box/key.pem',
        idle_session_check_interval: '30s',
        idle_session_timeout: '30s',
        min_idle_session: 5,
      };
    case 'vless':
      return {
        ...base,
        transport: 'vision',
        reality_mode: 'self_steal',
        cover_tls_port: 9443,
      };
  }
}

export function isSingboxInboundUDP(protocol: string): boolean {
  const p = protocol.trim().toLowerCase();
  return p === 'hysteria2' || p === 'tuic';
}

export interface SingboxInboundDisplayMeta {
  secMode: 'reality' | 'tls' | 'none';
  primarySni: string;
  cdnHost: string;
  isUdp: boolean;
}

export function resolveSingboxInboundDisplay(
  inbound: Schemas['SingboxInboundConfig'],
  node?: Pick<Schemas['NodeDTO'], 'public_domain' | 'reality_sni'>,
): SingboxInboundDisplayMeta {
  const secRaw = inbound.protocol === 'vless' ? (inbound.security_mode || 'reality').toLowerCase() : 'tls';
  const secMode: 'reality' | 'tls' | 'none' =
    secRaw === 'tls' ? 'tls' : secRaw === 'none' ? 'none' : 'reality';
  const cdnHost = (inbound.cdn_host ?? '').trim();

  let primarySni = '';
  if (secMode === 'reality') {
    primarySni = (inbound.reality_sni || node?.reality_sni || '').trim();
  } else if (secMode === 'tls') {
    const cdnDomainFallback = isDomainHostname(cdnHost) ? cdnHost : '';
    primarySni = (inbound.tls_sni ?? '').trim() || node?.public_domain?.trim() || cdnDomainFallback;
  } else {
    primarySni = cdnHost || node?.public_domain?.trim() || '';
  }

  return {
    secMode,
    primarySni,
    cdnHost,
    isUdp: isSingboxInboundUDP(inbound.protocol),
  };
}

export function validateSingboxConfig(
  coreConfig: Record<string, unknown>,
  t: TranslateFn,
  options?: { node?: Schemas['NodeDTO']; dnsZones?: readonly Schemas['ProviderZoneDTO'][] },
): string | null {
  const global = resolveSingboxGlobalValues(coreConfig, options?.node);
  if (!Number.isInteger(global.transit_port) || global.transit_port < 1 || global.transit_port > 65535) {
    return t('cores.singboxForm.validationTransitPort');
  }

  const inbounds = parseSingboxClientInbounds(coreConfig);
  const realityErr = validateSingboxNodeReality(global, inbounds, coreConfig, t);
  if (realityErr) {
    return realityErr;
  }
  if (inbounds.length > 16) {
    return t('cores.singboxForm.validationMaxInbounds');
  }

  const seenTags = new Set<string>();
  const seenNetPorts = new Set<string>();

  for (const ib of inbounds) {
    const tag = ib.tag.trim();
    if (!tag || tag.length > 32 || !SLUG_RE.test(tag)) {
      return t('cores.singboxForm.validationInvalidTag', { tag: ib.tag || '(empty)' });
    }
    if (seenTags.has(tag)) {
      return t('cores.singboxForm.validationDuplicateTag', { tag });
    }
    seenTags.add(tag);

    if (!Number.isInteger(ib.port) || ib.port < 1 || ib.port > 65535) {
      return t('cores.singboxForm.validationInvalidPort', { tag });
    }
    const net = isSingboxInboundUDP(ib.protocol) ? 'udp' : 'tcp';
    const netPortKey = `${net}:${ib.port}`;
    if (seenNetPorts.has(netPortKey)) {
      return t('cores.singboxForm.validationDuplicatePort', { tag, port: ib.port });
    }
    seenNetPorts.add(netPortKey);

    if (ib.port === global.transit_port && net === 'tcp') {
      return t('cores.singboxForm.validationTransitPortCollision', { tag, port: ib.port });
    }
    if (
      net === 'tcp' &&
      ib.enabled !== false &&
      Array.isArray(coreConfig.transit_inbounds) &&
      coreConfig.transit_inbounds.some(
        (tin) =>
          typeof tin === 'object' &&
          tin !== null &&
          (tin as { enabled?: unknown }).enabled !== false &&
          (tin as { port?: unknown }).port === ib.port,
      )
    ) {
      return t('cores.singboxForm.validationTransitPortCollision', { tag, port: ib.port });
    }

    const sec = (ib.security_mode || (ib.protocol === 'vless' ? 'reality' : 'tls')).toLowerCase();
    if (ib.protocol !== 'vless' && sec !== 'tls') {
      return t('cores.singboxForm.validationProtocolRequiresTls', { tag, protocol: ib.protocol });
    }
    if (sec === 'tls') {
      const effSource = resolveEffectiveInboundTlsCertSource({
        inboundSource: normalizeOptionalTlsCertSource(ib.tls_cert_source),
        inboundCertFile: ib.tls_cert_file ?? '',
        inboundKeyFile: ib.tls_key_file ?? '',
        parentSource: 'custom',
      });
      if (effSource === 'managed_acme') {
        const issue = validateManagedAcmeTlsFields({
          tlsSni: ib.tls_sni ?? '',
          challenge: normalizeTlsAcmeChallenge(ib.tls_acme_challenge),
          cdnPort: ib.cdn_port,
          node: options?.node,
          dnsZones: options?.dnsZones,
        });
        if (issue === 'dns_provider_required') {
          return t('cores.xrayForm.validationTlsAcmeDnsProviderRequired');
        }
        if (issue === 'domain_required') {
          return t('cores.xrayForm.validationTlsAcmeDomainRequired');
        }
        if (issue === 'domain_outside_zones') {
          return t('cores.xrayForm.validationTlsAcmeDomainOutsideZones');
        }
        if (issue === 'alpn_port_443_required') {
          return t('cores.xrayForm.validationTlsAlpnPort443Required');
        }
      } else {
        if (!ib.tls_cert_file?.trim()) {
          return t('cores.singboxForm.validationTlsCertRequired', { tag });
        }
        if (!ib.tls_key_file?.trim()) {
          return t('cores.singboxForm.validationTlsKeyRequired', { tag });
        }
      }
    }
    if (
      ib.protocol === 'hysteria2' &&
      ib.port_hopping?.trim() &&
      !isValidSingboxPortHopping(ib.port_hopping)
    ) {
      return t('cores.singboxForm.validationInvalidPortHopping', { tag });
    }
    if (ib.protocol === 'hysteria2' && ib.obfs === 'salamander' && !ib.obfs_password?.trim()) {
      return t('cores.singboxForm.validationObfsPasswordRequired', { tag });
    }
    if (ib.protocol === 'hysteria2') {
      const masqErr = validateSingboxMasqueradeValue(ib.masquerade, t);
      if (masqErr) return masqErr;
    }
  }

  return null;
}
