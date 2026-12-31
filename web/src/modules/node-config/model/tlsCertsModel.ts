import type { Schemas } from '@/api/types';
import { findMatchingZoneForDomain, normalizeDnsName } from '@/modules/nodes';

const DOMAIN_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export function normalizeTlsCertSource(raw: unknown): Schemas['XrayTLSCertSource'] {
  return typeof raw === 'string' && raw.trim().toLowerCase() === 'managed_acme' ? 'managed_acme' : 'custom';
}

export function normalizeOptionalTlsCertSource(raw: unknown): '' | Schemas['XrayTLSCertSource'] {
  if (typeof raw !== 'string') return '';
  const norm = raw.trim().toLowerCase();
  if (norm === 'managed_acme' || norm === 'custom') return norm;
  return '';
}

export function normalizeTlsAcmeChallenge(raw: unknown): '' | Schemas['XrayTLSACMEChallenge'] {
  if (typeof raw !== 'string') return '';
  const norm = raw.trim().toLowerCase();
  if (norm === 'dns01' || norm === 'tls_alpn01') return norm;
  return '';
}

export function resolveEffectiveInboundTlsCertSource(params: {
  inboundSource: '' | Schemas['XrayTLSCertSource'];
  inboundCertFile: string;
  inboundKeyFile: string;
  parentSource: Schemas['XrayTLSCertSource'];
}): Schemas['XrayTLSCertSource'] {
  if (params.inboundSource) return params.inboundSource;
  if (params.inboundCertFile.trim() || params.inboundKeyFile.trim()) return 'custom';
  return params.parentSource === 'managed_acme' ? 'managed_acme' : 'custom';
}

export function isValidManagedTlsDomain(raw: string): boolean {
  const trimmed = raw.trim().toLowerCase().replace(/\.$/, '');
  if (!trimmed || trimmed.length > 200 || !trimmed.includes('.')) return false;
  if (/[\s/\\@?#*:]/.test(trimmed)) return false;
  if (/^\d+\.\d+\.\d+\.\d+$/.test(trimmed)) return false;
  const labels = trimmed.split('.');
  return labels.every((label) => DOMAIN_LABEL_RE.test(label));
}

export function resolveEffectiveManagedTlsDomain(tlsSni: string, publicDomain?: string | null): string {
  const candidate = tlsSni.trim() || (publicDomain ?? '').trim();
  return candidate.toLowerCase();
}

function isInboundSecurityTls(entry: Record<string, unknown>, coreType?: string): boolean {
  const rawSec = typeof entry.security_mode === 'string' ? entry.security_mode.trim().toLowerCase() : '';
  if (rawSec === 'tls') return true;
  if (rawSec !== '') return false;
  if (coreType !== 'singbox') return false;
  const proto = typeof entry.protocol === 'string' ? entry.protocol.trim().toLowerCase() : '';
  return proto === 'hysteria2' || proto === 'tuic' || proto === 'anytls';
}

export function hasNodeManagedAcmeTls(
  node: Schemas['NodeDTO'],
  coreConfig?: Record<string, unknown>,
): boolean {
  if (
    node.client_inbounds?.some((ib) => ib.security_mode === 'tls' && ib.tls_cert_source === 'managed_acme')
  ) {
    return true;
  }
  if (
    node.transit_inbounds?.some((tb) => tb.security_mode === 'tls' && tb.tls_cert_source === 'managed_acme')
  ) {
    return true;
  }
  const cfg = coreConfig ?? node.core_config ?? {};
  const coreType = typeof node.core_type === 'string' ? node.core_type.trim().toLowerCase() : undefined;
  if (normalizeTlsCertSource(cfg.tls_cert_source) === 'managed_acme' && cfg.security_mode === 'tls') {
    return true;
  }
  const parentTransitSource = normalizeTlsCertSource(cfg.transit_tls_cert_source);
  if (parentTransitSource === 'managed_acme' && cfg.transit_security_mode === 'tls') {
    return true;
  }
  const inbounds = Array.isArray(cfg.client_inbounds) ? cfg.client_inbounds : [];
  if (
    inbounds.some(
      (entry) =>
        typeof entry === 'object' &&
        entry !== null &&
        isInboundSecurityTls(entry as Record<string, unknown>, coreType) &&
        normalizeTlsCertSource((entry as Record<string, unknown>).tls_cert_source) === 'managed_acme',
    )
  ) {
    return true;
  }
  const transitInbounds = Array.isArray(cfg.transit_inbounds) ? cfg.transit_inbounds : [];
  return transitInbounds.some((entry) => {
    if (typeof entry !== 'object' || entry === null) return false;
    const rec = entry as Record<string, unknown>;
    if (!isInboundSecurityTls(rec)) return false;
    const rawSrc = typeof rec.tls_cert_source === 'string' ? rec.tls_cert_source.trim().toLowerCase() : '';
    const inboundSource: '' | Schemas['XrayTLSCertSource'] =
      rawSrc === 'managed_acme' || rawSrc === 'custom' ? rawSrc : '';
    const effSource = resolveEffectiveInboundTlsCertSource({
      inboundSource,
      inboundCertFile: typeof rec.tls_cert_file === 'string' ? rec.tls_cert_file : '',
      inboundKeyFile: typeof rec.tls_key_file === 'string' ? rec.tls_key_file : '',
      parentSource: coreType === 'xray' ? parentTransitSource : 'custom',
    });
    return effSource === 'managed_acme';
  });
}

export type TlsCertStatusTone = 'ok' | 'warn' | 'info' | 'err';

export function getTlsCertStatusTone(status: Schemas['NodeTLSCertStatus']): TlsCertStatusTone {
  switch (status) {
    case 'valid':
      return 'ok';
    case 'expiring':
      return 'warn';
    case 'error':
      return 'err';
    default:
      return 'info';
  }
}

export function formatTlsChallengeLabel(challenge: Schemas['NodeTLSChallengeType']): string {
  return challenge === 'tls_alpn01' ? 'TLS-ALPN-01' : 'DNS-01';
}

export function formatTlsCertDate(iso?: string | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toISOString().slice(0, 10);
}

export function getTlsCertDaysRemaining(iso?: string | null, nowMs = Date.now()): number | null {
  if (!iso) return null;
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return null;
  return Math.max(0, Math.floor((ts - nowMs) / (24 * 60 * 60 * 1000)));
}

export function resolveNodeMetaZoneName(
  node?: Schemas['NodeDTO'],
  zones?: readonly Schemas['ProviderZoneDTO'][],
): string {
  const metaZoneId = (node?.dns_provider_meta?.zone_id ?? '').trim();
  if (metaZoneId && zones && zones.length > 0) {
    const matched = zones.find((z) => z.id === metaZoneId);
    if (matched) return normalizeDnsName(matched.name);
  }
  return normalizeDnsName(node?.dns_provider_meta?.zone_name);
}

export function isManagedTlsDomainOwned(params: {
  domain: string;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
}): boolean {
  const norm = normalizeDnsName(params.domain);
  if (!norm) return false;
  if (params.dnsZones && params.dnsZones.length > 0) {
    return findMatchingZoneForDomain(norm, params.dnsZones) !== null;
  }
  const metaZoneName = resolveNodeMetaZoneName(params.node);
  if (metaZoneName) {
    return norm === metaZoneName || norm.endsWith(`.${metaZoneName}`);
  }
  return true;
}

export function resolveDefaultManagedZone(params: {
  domain: string;
  node?: Schemas['NodeDTO'];
  dnsZones: readonly Schemas['ProviderZoneDTO'][];
}): Schemas['ProviderZoneDTO'] | null {
  if (params.dnsZones.length === 0) return null;
  const fromDomain = findMatchingZoneForDomain(params.domain, params.dnsZones);
  if (fromDomain) return fromDomain;
  const fromNodeDomain = findMatchingZoneForDomain(params.node?.public_domain ?? '', params.dnsZones);
  if (fromNodeDomain) return fromNodeDomain;
  const metaZoneId = (params.node?.dns_provider_meta?.zone_id ?? '').trim();
  if (metaZoneId) {
    const byId = params.dnsZones.find((z) => z.id === metaZoneId);
    if (byId) return byId;
  }
  return params.dnsZones[0] ?? null;
}

export type ManagedAcmeTlsValidationIssue =
  'domain_required' | 'dns_provider_required' | 'domain_outside_zones' | 'alpn_port_443_required';

export function validateManagedAcmeTlsFields(params: {
  tlsSni: string;
  challenge: '' | Schemas['XrayTLSACMEChallenge'];
  cdnPort?: number | string | null;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
}): ManagedAcmeTlsValidationIssue | null {
  const effChallenge: Schemas['XrayTLSACMEChallenge'] =
    params.challenge === 'tls_alpn01' ? 'tls_alpn01' : 'dns01';
  if (effChallenge === 'dns01' && params.node !== undefined && !params.node.dns_provider_id) {
    return 'dns_provider_required';
  }
  const domain = resolveEffectiveManagedTlsDomain(params.tlsSni, params.node?.public_domain);
  if (!isValidManagedTlsDomain(domain)) {
    return 'domain_required';
  }
  if (
    effChallenge === 'dns01' &&
    !isManagedTlsDomainOwned({ domain, node: params.node, dnsZones: params.dnsZones })
  ) {
    return 'domain_outside_zones';
  }
  if (effChallenge === 'tls_alpn01') {
    const rawPort =
      typeof params.cdnPort === 'number' ? String(params.cdnPort) : (params.cdnPort ?? '').trim();
    if (rawPort !== '' && rawPort !== '0' && rawPort !== '443') {
      return 'alpn_port_443_required';
    }
  }
  return null;
}
