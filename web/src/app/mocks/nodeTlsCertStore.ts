import type { Schemas } from '@/api/types';
import { getMockNode } from './nodeStore';

let nextCertId = 100;

const certsByNode = new Map<number, Schemas['NodeTLSCertDTO'][]>();

function asChallenge(raw: unknown): Schemas['NodeTLSChallengeType'] {
  return typeof raw === 'string' && raw.trim().toLowerCase() === 'tls_alpn01' ? 'tls_alpn01' : 'dns01';
}

function asCertSource(raw: unknown): 'custom' | 'managed_acme' {
  return typeof raw === 'string' && raw.trim().toLowerCase() === 'managed_acme' ? 'managed_acme' : 'custom';
}

function extractDomainsFromNode(
  node: Schemas['NodeDTO'],
): Array<{ domain: string; challenge_type: Schemas['NodeTLSChallengeType'] }> {
  const cfg = node.core_config ?? {};
  const specs = new Map<string, Schemas['NodeTLSChallengeType']>();
  const parentSource = asCertSource(cfg.tls_cert_source);
  const parentChallenge = asChallenge(cfg.tls_acme_challenge);
  const fallbackDomain = (node.public_domain ?? '').trim().toLowerCase();

  if (cfg.security_mode === 'tls' && parentSource === 'managed_acme') {
    const dom = (typeof cfg.tls_sni === 'string' ? cfg.tls_sni : '').trim().toLowerCase() || fallbackDomain;
    if (dom) specs.set(dom, parentChallenge);
  }

  const coreType = typeof node.core_type === 'string' ? node.core_type.trim().toLowerCase() : '';
  const rawList = Array.isArray(cfg.client_inbounds) ? cfg.client_inbounds : [];
  for (const item of rawList) {
    if (typeof item !== 'object' || item === null) continue;
    const rec = item as Record<string, unknown>;
    const rawSec = typeof rec.security_mode === 'string' ? rec.security_mode.trim().toLowerCase() : '';
    const proto = typeof rec.protocol === 'string' ? rec.protocol.trim().toLowerCase() : '';
    const isTls =
      rawSec === 'tls' ||
      (rawSec === '' &&
        coreType === 'singbox' &&
        (proto === 'hysteria2' || proto === 'tuic' || proto === 'anytls'));
    if (rec.enabled === false || !isTls) continue;
    const hasCustomPaths =
      (typeof rec.tls_cert_file === 'string' && rec.tls_cert_file.trim() !== '') ||
      (typeof rec.tls_key_file === 'string' && rec.tls_key_file.trim() !== '');
    const effSource = rec.tls_cert_source
      ? asCertSource(rec.tls_cert_source)
      : hasCustomPaths
        ? 'custom'
        : parentSource;
    if (effSource !== 'managed_acme') continue;
    const dom = (typeof rec.tls_sni === 'string' ? rec.tls_sni : '').trim().toLowerCase() || fallbackDomain;
    if (!dom) continue;
    const ch = rec.tls_acme_challenge ? asChallenge(rec.tls_acme_challenge) : parentChallenge;
    specs.set(dom, ch);
  }

  return Array.from(specs.entries()).map(([domain, challenge_type]) => ({ domain, challenge_type }));
}

export function listMockNodeTlsCerts(nodeId: number): Schemas['NodeTLSCertDTO'][] | null {
  const node = getMockNode(nodeId);
  if (!node) return null;
  const specs = extractDomainsFromNode(node);
  const existing = certsByNode.get(nodeId) ?? [];
  const byDomain = new Map(existing.map((c) => [c.domain, c]));
  const now = new Date().toISOString();
  const notAfter = new Date(Date.now() + 89 * 86_400_000).toISOString();

  const merged: Schemas['NodeTLSCertDTO'][] = specs.map((spec) => {
    const prev = byDomain.get(spec.domain);
    if (prev) {
      return {
        ...prev,
        challenge_type: spec.challenge_type,
        dns_provider_id: spec.challenge_type === 'dns01' ? (node.dns_provider_id ?? null) : null,
      };
    }
    return {
      id: nextCertId++,
      node_id: nodeId,
      domain: spec.domain,
      challenge_type: spec.challenge_type,
      dns_provider_id: spec.challenge_type === 'dns01' ? (node.dns_provider_id ?? null) : null,
      status: 'valid',
      not_before: now,
      not_after: notAfter,
      issuer: "Let's Encrypt",
      fingerprint_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      last_renewed_at: now,
      has_cert: true,
      created_at: now,
      updated_at: now,
    };
  });

  certsByNode.set(nodeId, merged);
  return merged;
}

export function renewMockNodeTlsCert(nodeId: number, certId: number): Schemas['NodeTLSCertDTO'] | null {
  const list = listMockNodeTlsCerts(nodeId);
  if (!list) return null;
  const idx = list.findIndex((c) => c.id === certId);
  if (idx < 0) return null;
  const now = new Date().toISOString();
  const notAfter = new Date(Date.now() + 90 * 86_400_000).toISOString();
  const updated: Schemas['NodeTLSCertDTO'] = {
    ...list[idx]!,
    status: 'valid',
    last_error: undefined,
    not_before: now,
    not_after: notAfter,
    issuer: "Let's Encrypt",
    last_renewed_at: now,
    has_cert: true,
    updated_at: now,
  };
  list[idx] = updated;
  certsByNode.set(nodeId, [...list]);
  return updated;
}
