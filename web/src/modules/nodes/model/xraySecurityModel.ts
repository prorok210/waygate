import type {
  NodeDTO,
  ProviderZoneDTO,
  XraySecurityMode,
  XrayTLSACMEChallenge,
  XrayTLSCertSource,
  XrayXHTTPDownloadTargetMode,
} from '@/api/types';
import {
  isValidManagedTlsDomain,
  normalizeTlsAcmeChallenge,
  normalizeTlsCertSource,
  resolveEffectiveManagedTlsDomain,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';

export type XrayAlpnToken = 'h2' | 'http/1.1' | 'h3';
export type XrayDownloadSecurityOption = '' | 'tls' | 'reality';

export const XRAY_ALPN_OPTIONS: readonly XrayAlpnToken[] = ['h2', 'http/1.1', 'h3'];

export interface XraySplitDownloadValues {
  enabled: boolean;
  target_mode: XrayXHTTPDownloadTargetMode;
  node_id: number | undefined;
  address: string;
  port: number | undefined;
  security: XrayDownloadSecurityOption;
  sni: string;
  alpn: string[];
  fingerprint: string;
  reality_public_key: string;
  reality_short_id: string;
  reality_spider_x: string;
  xhttp_host: string;
  xhttp_path: string;
  xhttp_mode: string;
}

export interface XraySecurityResolvedConfig {
  security_mode: XraySecurityMode;
  tls_cert_source: XrayTLSCertSource;
  tls_acme_challenge: '' | XrayTLSACMEChallenge;
  tls_cert_file: string;
  tls_key_file: string;
  tls_sni: string;
  tls_alpn: string[];
  tls_reject_unknown_sni: boolean;
  none_listen_addr: '127.0.0.1' | '::1';
  cdn_host: string;
  cdn_port: number | undefined;
  xhttp_host: string;
  xhttp_download: XraySplitDownloadValues;
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function clonePlainObject(input: Record<string, unknown>): Record<string, unknown> {
  try {
    return JSON.parse(JSON.stringify(input)) as Record<string, unknown>;
  } catch {
    return { ...input };
  }
}

function readStr(val: unknown, fallback = ''): string {
  return typeof val === 'string' ? val : fallback;
}

function readBool(val: unknown, fallback: boolean): boolean {
  return typeof val === 'boolean' ? val : fallback;
}

function readOptionalPositiveInt(val: unknown): number | undefined {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? Math.trunc(val) : undefined;
}

function readStrArray(val: unknown): string[] {
  if (!Array.isArray(val)) return [];
  return val.filter((item): item is string => typeof item === 'string');
}

export function normalizeXraySecurityMode(raw: unknown): XraySecurityMode {
  const s = readStr(raw, 'reality').trim().toLowerCase();
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

export function resolveXraySecurityValues(coreConfig: Record<string, unknown>): XraySecurityResolvedConfig {
  const securityMode = normalizeXraySecurityMode(coreConfig.security_mode);
  const listenRaw = readStr(coreConfig.none_listen_addr, '127.0.0.1').trim();
  const noneListenAddr: '127.0.0.1' | '::1' = listenRaw === '::1' ? '::1' : '127.0.0.1';

  const dlRaw = isPlainRecord(coreConfig.xhttp_download) ? coreConfig.xhttp_download : {};
  const targetRaw = readStr(dlRaw.target_mode, 'explicit').trim().toLowerCase();
  const targetMode: XrayXHTTPDownloadTargetMode = targetRaw === 'node' ? 'node' : 'explicit';
  const secRaw = readStr(dlRaw.security, '').trim().toLowerCase();
  const dlSecurity: XrayDownloadSecurityOption =
    secRaw === 'tls' || secRaw === 'reality' ? secRaw : targetMode === 'explicit' ? 'tls' : '';

  return {
    security_mode: securityMode,
    tls_cert_source: normalizeTlsCertSource(coreConfig.tls_cert_source),
    tls_acme_challenge: normalizeTlsAcmeChallenge(coreConfig.tls_acme_challenge),
    tls_cert_file: readStr(coreConfig.tls_cert_file, ''),
    tls_key_file: readStr(coreConfig.tls_key_file, ''),
    tls_sni: readStr(coreConfig.tls_sni, ''),
    tls_alpn: readStrArray(coreConfig.tls_alpn),
    tls_reject_unknown_sni: readBool(coreConfig.tls_reject_unknown_sni, false),
    none_listen_addr: noneListenAddr,
    cdn_host: readStr(coreConfig.cdn_host, ''),
    cdn_port: readOptionalPositiveInt(coreConfig.cdn_port),
    xhttp_host: readStr(coreConfig.xhttp_host, ''),
    xhttp_download: {
      enabled: readBool(dlRaw.enabled, false),
      target_mode: targetMode,
      node_id: readOptionalPositiveInt(dlRaw.node_id),
      address: readStr(dlRaw.address, ''),
      port: readOptionalPositiveInt(dlRaw.port),
      security: dlSecurity,
      sni: readStr(dlRaw.sni, ''),
      alpn: readStrArray(dlRaw.alpn),
      fingerprint: readStr(dlRaw.fingerprint, ''),
      reality_public_key: readStr(dlRaw.reality_public_key, ''),
      reality_short_id: readStr(dlRaw.reality_short_id, ''),
      reality_spider_x: readStr(dlRaw.reality_spider_x, ''),
      xhttp_host: readStr(dlRaw.xhttp_host, ''),
      xhttp_path: readStr(dlRaw.xhttp_path, ''),
      xhttp_mode: readStr(dlRaw.xhttp_mode, ''),
    },
  };
}

export function toggleAlpnList(current: readonly string[], token: XrayAlpnToken): string[] {
  const exists = current.includes(token);
  const next = exists ? current.filter((item) => item !== token) : [...current, token];
  return XRAY_ALPN_OPTIONS.filter((opt) => next.includes(opt));
}

export function setXraySecurityModeConfig(
  coreConfig: Record<string, unknown>,
  mode: XraySecurityMode,
): Record<string, unknown> {
  const next = clonePlainObject(coreConfig);
  if (mode === 'reality') {
    next.security_mode = 'reality';
  } else {
    next.security_mode = mode;
  }
  if (mode === 'none' && !readStr(next.none_listen_addr)) {
    next.none_listen_addr = '127.0.0.1';
  }
  return next;
}

export function setXhttpDownloadEnabledConfig(
  coreConfig: Record<string, unknown>,
  enabled: boolean,
): Record<string, unknown> {
  const next = clonePlainObject(coreConfig);
  if (!enabled) {
    delete next.xhttp_download;
    return next;
  }
  const existing = isPlainRecord(next.xhttp_download) ? { ...next.xhttp_download } : {};
  const targetMode = readStr(existing.target_mode, 'explicit') === 'node' ? 'node' : 'explicit';
  next.xhttp_download = {
    ...existing,
    enabled: true,
    target_mode: targetMode,
    ...(targetMode === 'explicit' && !existing.security ? { security: 'tls' } : {}),
  };
  return next;
}

export function setXhttpDownloadTargetModeConfig(
  coreConfig: Record<string, unknown>,
  mode: XrayXHTTPDownloadTargetMode,
): Record<string, unknown> {
  const next = clonePlainObject(coreConfig);
  const existing = isPlainRecord(next.xhttp_download) ? { ...next.xhttp_download } : {};
  if (mode === 'node') {
    delete existing.address;
    if (existing.security === 'tls' && !existing.node_id) {
      delete existing.security;
    }
  } else {
    delete existing.node_id;
    if (!existing.security) {
      existing.security = 'tls';
    }
  }
  next.xhttp_download = {
    ...existing,
    enabled: true,
    target_mode: mode,
  };
  return next;
}

export function updateXhttpDownloadFieldConfig(
  coreConfig: Record<string, unknown>,
  fieldKey: string,
  value: unknown,
): Record<string, unknown> {
  const next = clonePlainObject(coreConfig);
  const existing: Record<string, unknown> = isPlainRecord(next.xhttp_download)
    ? { ...next.xhttp_download }
    : { enabled: true };
  if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) {
    delete existing[fieldKey];
  } else {
    existing[fieldKey] = value;
  }
  next.xhttp_download = existing;
  return next;
}

export type XraySecurityValidationCode =
  | 'tls_cert_required'
  | 'tls_key_required'
  | 'tls_acme_domain_required'
  | 'tls_acme_dns_provider_required'
  | 'tls_acme_domain_outside_zones'
  | 'tls_alpn_port_443_required'
  | 'none_vision_incompatible'
  | 'split_requires_xhttp'
  | 'split_address_required'
  | 'split_node_required';

export function findXraySecurityValidationCode(
  coreConfig: Record<string, unknown>,
  fallbackClientTransport = 'xhttp',
  nodePublicDomain?: string | null,
  node?: NodeDTO,
  dnsZones?: readonly ProviderZoneDTO[],
): XraySecurityValidationCode | null {
  if (coreConfig.primary_inbound_enabled === false) {
    return null;
  }
  const sec = resolveXraySecurityValues(coreConfig);
  const clientTransport = readStr(coreConfig.client_transport, fallbackClientTransport || 'xhttp');

  if (sec.security_mode === 'tls') {
    if (sec.tls_cert_source === 'managed_acme') {
      if (node !== undefined) {
        const issue = validateManagedAcmeTlsFields({
          tlsSni: sec.tls_sni,
          challenge: sec.tls_acme_challenge,
          cdnPort: sec.cdn_port,
          node,
          dnsZones,
        });
        if (issue === 'dns_provider_required') return 'tls_acme_dns_provider_required';
        if (issue === 'domain_required') return 'tls_acme_domain_required';
        if (issue === 'domain_outside_zones') return 'tls_acme_domain_outside_zones';
        if (issue === 'alpn_port_443_required') return 'tls_alpn_port_443_required';
      } else {
        const domain = resolveEffectiveManagedTlsDomain(sec.tls_sni, nodePublicDomain);
        if (!isValidManagedTlsDomain(domain)) return 'tls_acme_domain_required';
      }
    } else {
      if (!sec.tls_cert_file.trim()) return 'tls_cert_required';
      if (!sec.tls_key_file.trim()) return 'tls_key_required';
    }
  }
  if (sec.security_mode === 'none' && clientTransport === 'vision') {
    return 'none_vision_incompatible';
  }
  if (sec.xhttp_download.enabled) {
    if (clientTransport !== 'xhttp') return 'split_requires_xhttp';
    if (sec.xhttp_download.target_mode === 'explicit' && !sec.xhttp_download.address.trim()) {
      return 'split_address_required';
    }
    if (sec.xhttp_download.target_mode === 'node' && !sec.xhttp_download.node_id) {
      return 'split_node_required';
    }
  }
  return null;
}
