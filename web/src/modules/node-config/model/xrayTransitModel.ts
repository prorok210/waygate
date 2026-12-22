import type { Schemas } from '@/api/types';
import {
  isValidManagedTlsDomain,
  normalizeTlsAcmeChallenge,
  normalizeTlsCertSource,
  resolveEffectiveManagedTlsDomain,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';
import { normalizeXraySecurityMode } from './xraySecurityModel';

export type XrayTransitTransport = 'xhttp' | 'vision' | 'ws' | 'grpc' | 'httpupgrade';

export interface XrayTransitResolvedConfig {
  transit_transport: XrayTransitTransport;
  transit_port: number;
  transit_security_mode: Schemas['XraySecurityMode'];
  transit_tls_cert_source: Schemas['XrayTLSCertSource'];
  transit_tls_acme_challenge: '' | Schemas['XrayTLSACMEChallenge'];
  transit_tls_cert_file: string;
  transit_tls_key_file: string;
  transit_sni: string;
  transit_alpn: string[];
  transit_none_listen_addr: '127.0.0.1' | '::1';
  transit_cdn_host: string;
  transit_cdn_port: number | undefined;
  transit_xhttp_path: string;
  transit_xhttp_mode: string;
  transit_xhttp_host: string;
  transit_ws_path: string;
  transit_ws_host: string;
  transit_grpc_service_name: string;
  transit_httpupgrade_path: string;
  transit_httpupgrade_host: string;
}

function readStr(val: unknown, fallback = ''): string {
  return typeof val === 'string' ? val : fallback;
}

function readOptionalPositiveInt(val: unknown): number | undefined {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? Math.trunc(val) : undefined;
}

function readNumber(val: unknown, fallback: number): number {
  return typeof val === 'number' && Number.isFinite(val) ? val : fallback;
}

function readStrArray(val: unknown): string[] {
  if (!Array.isArray(val)) return [];
  return val.filter((item): item is string => typeof item === 'string');
}

export function normalizeXrayTransitTransport(raw: unknown, fallback = 'xhttp'): XrayTransitTransport {
  const s = readStr(raw, fallback).trim().toLowerCase();
  if (s === 'vision' || s === 'ws' || s === 'grpc' || s === 'httpupgrade') {
    return s;
  }
  return 'xhttp';
}

export function resolveXrayTransitValues(
  node: Schemas['NodeDTO'] | undefined,
  coreConfig: Record<string, unknown>,
): XrayTransitResolvedConfig {
  const listenRaw = readStr(coreConfig.transit_none_listen_addr, '127.0.0.1').trim();
  const noneListenAddr: '127.0.0.1' | '::1' = listenRaw === '::1' ? '::1' : '127.0.0.1';

  return {
    transit_transport: normalizeXrayTransitTransport(
      coreConfig.transit_transport,
      node?.transit_transport || 'xhttp',
    ),
    transit_port: readNumber(coreConfig.transit_port, node?.transit_port || 8444),
    transit_security_mode: normalizeXraySecurityMode(coreConfig.transit_security_mode),
    transit_tls_cert_source: normalizeTlsCertSource(coreConfig.transit_tls_cert_source),
    transit_tls_acme_challenge: normalizeTlsAcmeChallenge(coreConfig.transit_tls_acme_challenge),
    transit_tls_cert_file: readStr(coreConfig.transit_tls_cert_file, ''),
    transit_tls_key_file: readStr(coreConfig.transit_tls_key_file, ''),
    transit_sni: readStr(coreConfig.transit_sni, ''),
    transit_alpn: readStrArray(coreConfig.transit_alpn),
    transit_none_listen_addr: noneListenAddr,
    transit_cdn_host: readStr(coreConfig.transit_cdn_host, ''),
    transit_cdn_port: readOptionalPositiveInt(coreConfig.transit_cdn_port),
    transit_xhttp_path: readStr(coreConfig.transit_xhttp_path, ''),
    transit_xhttp_mode: readStr(coreConfig.transit_xhttp_mode, ''),
    transit_xhttp_host: readStr(coreConfig.transit_xhttp_host, ''),
    transit_ws_path: readStr(coreConfig.transit_ws_path, ''),
    transit_ws_host: readStr(coreConfig.transit_ws_host, ''),
    transit_grpc_service_name: readStr(coreConfig.transit_grpc_service_name, ''),
    transit_httpupgrade_path: readStr(coreConfig.transit_httpupgrade_path, ''),
    transit_httpupgrade_host: readStr(coreConfig.transit_httpupgrade_host, ''),
  };
}

export function setXrayTransitSecurityModeConfig(
  coreConfig: Record<string, unknown>,
  mode: Schemas['XraySecurityMode'],
): Record<string, unknown> {
  const next = JSON.parse(JSON.stringify(coreConfig)) as Record<string, unknown>;
  next.transit_security_mode = mode;
  if (mode === 'none') {
    if (!readStr(next.transit_none_listen_addr)) {
      next.transit_none_listen_addr = '127.0.0.1';
    }
  } else {
    delete next.transit_none_listen_addr;
  }
  return next;
}

export type XrayTransitValidationCode =
  | 'transit_tls_cert_required'
  | 'transit_tls_key_required'
  | 'transit_tls_acme_domain_required'
  | 'transit_tls_acme_dns_provider_required'
  | 'transit_tls_acme_domain_outside_zones'
  | 'transit_tls_alpn_port_443_required'
  | 'transit_none_vision_incompatible';

export function findXrayTransitValidationCode(
  coreConfig: Record<string, unknown>,
  fallbackTransitTransport = 'xhttp',
  nodePublicDomain?: string | null,
  node?: Schemas['NodeDTO'],
  dnsZones?: readonly Schemas['ProviderZoneDTO'][],
): XrayTransitValidationCode | null {
  const tr = resolveXrayTransitValues(
    { transit_transport: fallbackTransitTransport } as Schemas['NodeDTO'],
    coreConfig,
  );

  if (tr.transit_security_mode === 'tls') {
    if (tr.transit_tls_cert_source === 'managed_acme') {
      if (node !== undefined) {
        const issue = validateManagedAcmeTlsFields({
          tlsSni: tr.transit_sni,
          challenge: tr.transit_tls_acme_challenge,
          cdnPort: tr.transit_cdn_port,
          node,
          dnsZones,
        });
        if (issue === 'dns_provider_required') return 'transit_tls_acme_dns_provider_required';
        if (issue === 'domain_required') return 'transit_tls_acme_domain_required';
        if (issue === 'domain_outside_zones') return 'transit_tls_acme_domain_outside_zones';
        if (issue === 'alpn_port_443_required') return 'transit_tls_alpn_port_443_required';
      } else {
        const domain = resolveEffectiveManagedTlsDomain(tr.transit_sni, nodePublicDomain);
        if (!isValidManagedTlsDomain(domain)) return 'transit_tls_acme_domain_required';
      }
    } else {
      if (!tr.transit_tls_cert_file.trim()) return 'transit_tls_cert_required';
      if (!tr.transit_tls_key_file.trim()) return 'transit_tls_key_required';
    }
  }
  if (tr.transit_security_mode === 'none' && tr.transit_transport === 'vision') {
    return 'transit_none_vision_incompatible';
  }
  return null;
}
