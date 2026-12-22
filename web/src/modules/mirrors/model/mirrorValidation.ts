import type { Schemas } from '@/api/types';
import { isValidSubdomainLabel } from './subdomainGenerator';

export const MAX_MANAGED_MIRRORS = 64;
export const MIRROR_CERT_EXPIRING_DAYS = 14;
export const SYSTEMD_CAP_NET_BIND_DROPIN_SNIPPET = `[Service]
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
AmbientCapabilities=CAP_NET_BIND_SERVICE`;

export type MirrorDomainInputMode = 'zone' | 'manual';

export interface MirrorFormValues {
  node_id: string;
  domain_mode: MirrorDomainInputMode;
  selected_zone_key: string;
  subdomain: string;
  dns_zone_id: string;
  dns_zone_name: string;
  domain: string;
  listen_mode: Schemas['MirrorListenMode'];
  listen_port: string;
  tls_mode: Schemas['MirrorTLSMode'];
  acme_provider: Schemas['MirrorACMEProvider'];
  acme_email: string;
  dns_provider_id: string;
  auto_dns: boolean;
  dns_proxied: boolean;
  cert_pem: string;
  key_pem: string;
  replaceCert: boolean;
  enabled: boolean;
}

export type MirrorFormField =
  | 'node_id'
  | 'subdomain'
  | 'domain'
  | 'listen_port'
  | 'acme_email'
  | 'dns_provider_id'
  | 'cert_pem'
  | 'key_pem';

export type MirrorFormErrors = Partial<Record<MirrorFormField, string>>;

export interface NodeMirrorSummary {
  total: number;
  active: number;
  degraded: number;
  error: number;
  expiringSoon: number;
  urls: string[];
}

export interface MirrorCertExpiryStatus {
  daysLeft: number | null;
  level: 'none' | 'expired' | 'expiring' | 'ok';
}

export function isACMETLSMode(tlsMode: Schemas['MirrorTLSMode']): boolean {
  return tlsMode === 'acme_dns01' || tlsMode === 'acme_alpn01';
}

export function isShared443Mode(listenMode: Schemas['MirrorListenMode']): boolean {
  return listenMode === 'haproxy_sni';
}

export function nodeHasExitSniMux(node?: Schemas['NodeDTO']): boolean {
  if (!node) return false;
  if (node.exit_sni_mux || node.behind_sni_mux) return true;
  if (node.core_config && typeof node.core_config === 'object') {
    return (node.core_config as Record<string, unknown>)['exit_sni_mux'] === true;
  }
  return false;
}

export function recommendedListenModeForNode(node?: Schemas['NodeDTO']): {
  listen_mode: Schemas['MirrorListenMode'];
  listen_port: string;
} {
  const coreType = (node?.core_type ?? '').trim().toLowerCase();
  if (coreType === 'haproxy') {
    return { listen_mode: 'haproxy_sni', listen_port: '443' };
  }
  if (coreType === 'none') {
    return { listen_mode: 'dedicated_port', listen_port: '443' };
  }
  if (coreType === 'xray' && nodeHasExitSniMux(node)) {
    return { listen_mode: 'dedicated_port', listen_port: '2096' };
  }
  return { listen_mode: 'dedicated_port', listen_port: '8443' };
}

export function getMirrorCertExpiryStatus(certNotAfter?: string, nowMs = Date.now()): MirrorCertExpiryStatus {
  if (!certNotAfter) {
    return { daysLeft: null, level: 'none' };
  }
  const expiresAt = Date.parse(certNotAfter);
  if (!Number.isFinite(expiresAt)) {
    return { daysLeft: null, level: 'none' };
  }
  const diffMs = expiresAt - nowMs;
  if (diffMs <= 0) {
    return { daysLeft: 0, level: 'expired' };
  }
  const daysLeft = Math.floor(diffMs / 86_400_000);
  return {
    daysLeft,
    level: daysLeft < MIRROR_CERT_EXPIRING_DAYS ? 'expiring' : 'ok',
  };
}

const DOMAIN_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function isValidMirrorDomain(raw: string): boolean {
  const trimmed = raw.trim().toLowerCase().replace(/\.$/, '');
  if (!trimmed || trimmed.length > 253 || !trimmed.includes('.')) return false;
  if (/[\s/*:?#\\]/.test(trimmed)) return false;
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(trimmed)) return false;
  const labels = trimmed.split('.');
  const last = labels[labels.length - 1] ?? '';
  if (!/[a-z]/.test(last)) return false;
  return labels.every((lbl) => DOMAIN_LABEL_RE.test(lbl));
}

export function parseMirrorPort(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d{1,5}$/.test(trimmed)) return null;
  const parsed = Number.parseInt(trimmed, 10);
  if (!Number.isFinite(parsed) || parsed < 1 || parsed > 65535) return null;
  return parsed;
}

export interface MirrorValidationMessages {
  nodeRequired: string;
  subdomainRequired?: string;
  subdomainInvalid?: string;
  domainRequired: string;
  domainInvalid: string;
  portRange: string;
  alpnPort443: string;
  sharedModePort443?: string;
  acmeEmailInvalid: string;
  dnsProviderRequired: string;
  dnsProviderTxtUnsupported: string;
  certRequired: string;
  keyRequired: string;
  certPairRequired: string;
}

export interface ValidateMirrorFormOptions {
  dnsProviderSupportsTxt?: boolean;
}

export function validateMirrorForm(
  values: MirrorFormValues,
  isEdit: boolean,
  messages: MirrorValidationMessages,
  options?: ValidateMirrorFormOptions,
): MirrorFormErrors {
  const errors: MirrorFormErrors = {};
  const nodeIdNum = Number.parseInt(values.node_id, 10);
  if (!Number.isFinite(nodeIdNum) || nodeIdNum <= 0) {
    errors.node_id = messages.nodeRequired;
  }

  if (values.domain_mode === 'zone') {
    const trimmedSub = values.subdomain.trim();
    if (!trimmedSub) {
      errors.subdomain = messages.subdomainRequired ?? messages.domainRequired;
    } else if (!isValidSubdomainLabel(trimmedSub)) {
      errors.subdomain = messages.subdomainInvalid ?? messages.domainInvalid;
    }
  } else {
    const trimmedDomain = values.domain.trim();
    if (!trimmedDomain) {
      errors.domain = messages.domainRequired;
    } else if (!isValidMirrorDomain(trimmedDomain)) {
      errors.domain = messages.domainInvalid;
    }
  }

  const parsedPort = parseMirrorPort(values.listen_port);
  if (parsedPort === null) {
    errors.listen_port = messages.portRange;
  } else if (isShared443Mode(values.listen_mode) && parsedPort !== 443) {
    errors.listen_port = messages.sharedModePort443 ?? messages.alpnPort443;
  } else if (values.tls_mode === 'acme_alpn01' && parsedPort !== 443) {
    errors.listen_port = messages.alpnPort443;
  }

  const dnsProviderIdNum = Number.parseInt(values.dns_provider_id, 10);
  const hasDnsProvider = Number.isFinite(dnsProviderIdNum) && dnsProviderIdNum > 0;

  if (isACMETLSMode(values.tls_mode)) {
    const email = values.acme_email.trim();
    if (email && !EMAIL_RE.test(email)) {
      errors.acme_email = messages.acmeEmailInvalid;
    }
    if (values.tls_mode === 'acme_dns01') {
      if (!hasDnsProvider) {
        errors.dns_provider_id = messages.dnsProviderRequired;
      } else if (options?.dnsProviderSupportsTxt === false) {
        errors.dns_provider_id = messages.dnsProviderTxtUnsupported;
      }
    }
  } else {
    const hasCert = values.cert_pem.trim().length > 0;
    const hasKey = values.key_pem.trim().length > 0;
    const switchedToCustomPem = isEdit && values.replaceCert;
    if (!isEdit || switchedToCustomPem) {
      if (!hasCert) errors.cert_pem = messages.certRequired;
      if (!hasKey) errors.key_pem = messages.keyRequired;
    } else if (hasCert !== hasKey) {
      errors.cert_pem = messages.certPairRequired;
      errors.key_pem = messages.certPairRequired;
    }
  }

  if (values.auto_dns && !hasDnsProvider && !errors.dns_provider_id) {
    errors.dns_provider_id = messages.dnsProviderRequired;
  }

  return errors;
}

export function summarizeMirrorsByNode(
  mirrors: readonly Schemas['MirrorDTO'][],
): Record<number, NodeMirrorSummary> {
  const map: Record<number, NodeMirrorSummary> = {};
  for (const m of mirrors) {
    let entry = map[m.node_id];
    if (!entry) {
      entry = { total: 0, active: 0, degraded: 0, error: 0, expiringSoon: 0, urls: [] };
      map[m.node_id] = entry;
    }
    entry.total += 1;
    if (m.enabled && m.status === 'active') {
      entry.active += 1;
    } else if (m.enabled && m.status === 'degraded') {
      entry.degraded += 1;
    } else if (m.enabled && m.status === 'error') {
      entry.error += 1;
    }
    if (m.enabled) {
      const certLevel = getMirrorCertExpiryStatus(m.cert_not_after).level;
      if (certLevel === 'expired' || certLevel === 'expiring') {
        entry.expiringSoon += 1;
      }
    }
    entry.urls.push(m.url);
  }
  return map;
}
