import type { MirrorDTO, MirrorListenMode, MirrorTLSMode } from '@/api/types';

export const MAX_MANAGED_MIRRORS = 16;

export interface MirrorFormValues {
  node_id: string;
  domain: string;
  listen_mode: MirrorListenMode;
  listen_port: string;
  tls_mode: MirrorTLSMode;
  cert_pem: string;
  key_pem: string;
  replaceCert: boolean;
  enabled: boolean;
}

export type MirrorFormField = 'node_id' | 'domain' | 'listen_port' | 'cert_pem' | 'key_pem';

export type MirrorFormErrors = Partial<Record<MirrorFormField, string>>;

export interface NodeMirrorSummary {
  total: number;
  active: number;
  degraded: number;
  error: number;
  urls: string[];
}

const DOMAIN_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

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
  domainRequired: string;
  domainInvalid: string;
  portRange: string;
  certRequired: string;
  keyRequired: string;
  certPairRequired: string;
}

export function validateMirrorForm(
  values: MirrorFormValues,
  isEdit: boolean,
  messages: MirrorValidationMessages,
): MirrorFormErrors {
  const errors: MirrorFormErrors = {};
  const nodeIdNum = Number.parseInt(values.node_id, 10);
  if (!Number.isFinite(nodeIdNum) || nodeIdNum <= 0) {
    errors.node_id = messages.nodeRequired;
  }

  const trimmedDomain = values.domain.trim();
  if (!trimmedDomain) {
    errors.domain = messages.domainRequired;
  } else if (!isValidMirrorDomain(trimmedDomain)) {
    errors.domain = messages.domainInvalid;
  }

  if (parseMirrorPort(values.listen_port) === null) {
    errors.listen_port = messages.portRange;
  }

  const hasCert = values.cert_pem.trim().length > 0;
  const hasKey = values.key_pem.trim().length > 0;
  if (!isEdit || values.replaceCert) {
    if (!hasCert) errors.cert_pem = messages.certRequired;
    if (!hasKey) errors.key_pem = messages.keyRequired;
  } else if (hasCert !== hasKey) {
    errors.cert_pem = messages.certPairRequired;
    errors.key_pem = messages.certPairRequired;
  }

  return errors;
}

export function summarizeMirrorsByNode(mirrors: readonly MirrorDTO[]): Record<number, NodeMirrorSummary> {
  const map: Record<number, NodeMirrorSummary> = {};
  for (const m of mirrors) {
    let entry = map[m.node_id];
    if (!entry) {
      entry = { total: 0, active: 0, degraded: 0, error: 0, urls: [] };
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
    entry.urls.push(m.url);
  }
  return map;
}
