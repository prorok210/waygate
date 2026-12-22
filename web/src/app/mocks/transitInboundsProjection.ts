import type { Schemas } from '@/api/types';

function asStr(v: unknown, fallback = ''): string {
  return typeof v === 'string' ? v : fallback;
}

function asPosInt(v: unknown): number | undefined {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.trunc(v) : undefined;
}

function normalizeSecMode(raw: unknown): Schemas['XraySecurityMode'] {
  const s = asStr(raw, 'reality').trim().toLowerCase();
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

function isDomainHost(host: string): boolean {
  const t = host.trim();
  if (!t || t.includes(':')) return false;
  return !/^\d{1,3}(\.\d{1,3}){3}$/.test(t);
}

function resolveSni(
  sec: Schemas['XraySecurityMode'],
  realitySni: string,
  tlsSni: string,
  publicDomain: string,
  cdnHost: string,
): string | undefined {
  if (sec === 'tls' || sec === 'none') {
    const cdnDomain = cdnHost && isDomainHost(cdnHost) ? cdnHost : '';
    const v = tlsSni || publicDomain || cdnDomain;
    return v || undefined;
  }
  return realitySni || undefined;
}

function projectXrayTransitInbounds(
  node: Schemas['NodeDTO'],
  cfg: Record<string, unknown>,
): Schemas['TransitInboundDescriptor'][] {
  const primaryPort = asPosInt(cfg.transit_port) ?? node.transit_port ?? 8444;
  const primarySec = normalizeSecMode(cfg.transit_security_mode);
  const primaryTransport = asStr(cfg.transit_transport, node.transit_transport || 'xhttp')
    .trim()
    .toLowerCase();
  const primaryCdnHost = asStr(cfg.transit_cdn_host).trim();
  const primaryCdnPort = asPosInt(cfg.transit_cdn_port);
  const publicDomain = (node.public_domain ?? '').trim().toLowerCase();
  const primaryRealitySni = asStr(cfg.reality_sni, node.reality_sni || '').trim();
  const primaryTlsSni = asStr(cfg.transit_sni).trim().toLowerCase();
  const primaryCertSrc =
    primarySec === 'tls'
      ? asStr(cfg.transit_tls_cert_source, 'custom').trim().toLowerCase() === 'managed_acme'
        ? 'managed_acme'
        : 'custom'
      : undefined;
  const primaryChallenge =
    primaryCertSrc === 'managed_acme'
      ? asStr(cfg.transit_tls_acme_challenge, 'dns01').trim().toLowerCase() === 'tls_alpn01'
        ? 'tls_alpn01'
        : 'dns01'
      : undefined;

  const out: Schemas['TransitInboundDescriptor'][] = [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: primaryTransport || 'xhttp',
      security_mode: primarySec,
      listen_port: primaryPort,
      listen_scope: primarySec === 'none' ? 'loopback' : 'public',
      published_port: primaryCdnPort ?? (primarySec === 'none' ? 443 : primaryPort),
      sni: resolveSni(primarySec, primaryRealitySni, primaryTlsSni, publicDomain, primaryCdnHost),
      ...(primaryCertSrc ? { tls_cert_source: primaryCertSrc } : {}),
      ...(primaryChallenge ? { tls_acme_challenge: primaryChallenge } : {}),
      ...(primaryCdnHost ? { cdn_host: primaryCdnHost } : {}),
      ...(primaryCdnPort ? { cdn_port: primaryCdnPort } : {}),
      wire_tag_prefix: 'transit',
    },
  ];

  const rawList = Array.isArray(cfg.transit_inbounds) ? cfg.transit_inbounds : [];
  for (const item of rawList) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = asStr(rec.tag).trim();
    const port = asPosInt(rec.port) ?? 0;
    if (!tag || port <= 0) continue;
    const sec = normalizeSecMode(rec.security_mode);
    const cdnHost = asStr(rec.cdn_host).trim();
    const cdnPort = asPosInt(rec.cdn_port);
    const realitySni = asStr(rec.reality_sni, primaryRealitySni).trim();
    const tlsSni = asStr(rec.tls_sni).trim().toLowerCase();
    const certSrc =
      sec === 'tls'
        ? asStr(rec.tls_cert_source).trim().toLowerCase() === 'managed_acme' ||
          (!rec.tls_cert_source &&
            !rec.tls_cert_file &&
            !rec.tls_key_file &&
            primaryCertSrc === 'managed_acme')
          ? 'managed_acme'
          : 'custom'
        : undefined;
    const challenge =
      certSrc === 'managed_acme'
        ? asStr(rec.tls_acme_challenge, primaryChallenge || 'dns01')
            .trim()
            .toLowerCase() === 'tls_alpn01'
          ? 'tls_alpn01'
          : 'dns01'
        : undefined;
    out.push({
      tag,
      label: asStr(rec.label).trim() || undefined,
      is_default: false,
      enabled: rec.enabled !== false,
      protocol: 'vless',
      network: 'tcp',
      transport: asStr(rec.transport, 'vision').trim().toLowerCase() || 'vision',
      security_mode: sec,
      listen_port: port,
      listen_scope: sec === 'none' ? 'loopback' : 'public',
      published_port: cdnPort ?? (sec === 'none' ? 443 : port),
      sni: resolveSni(sec, realitySni, tlsSni, publicDomain, cdnHost),
      ...(certSrc ? { tls_cert_source: certSrc } : {}),
      ...(challenge ? { tls_acme_challenge: challenge } : {}),
      ...(cdnHost ? { cdn_host: cdnHost } : {}),
      ...(cdnPort ? { cdn_port: cdnPort } : {}),
      wire_tag_prefix: `transit-${tag}`,
    });
  }
  return out;
}

function projectSingboxTransitInbounds(
  node: Schemas['NodeDTO'],
  cfg: Record<string, unknown>,
): Schemas['TransitInboundDescriptor'][] {
  const primaryPort = asPosInt(cfg.transit_port) ?? node.transit_port ?? 8444;
  const primaryTransport = asStr(cfg.transit_transport, 'vision').trim().toLowerCase() || 'vision';
  const publicDomain = (node.public_domain ?? '').trim().toLowerCase();
  const primaryRealitySni = (node.reality_sni ?? '').trim();

  const out: Schemas['TransitInboundDescriptor'][] = [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: primaryTransport,
      security_mode: 'reality',
      listen_port: primaryPort,
      listen_scope: 'public',
      published_port: primaryPort,
      ...(primaryRealitySni ? { sni: primaryRealitySni } : {}),
      wire_tag_prefix: 'transit',
    },
  ];

  const rawList = Array.isArray(cfg.transit_inbounds) ? cfg.transit_inbounds : [];
  for (const item of rawList) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = asStr(rec.tag).trim();
    const port = asPosInt(rec.port) ?? 0;
    if (!tag || port <= 0) continue;
    const sec = normalizeSecMode(rec.security_mode);
    const cdnHost = asStr(rec.cdn_host).trim();
    const cdnPort = asPosInt(rec.cdn_port);
    const realitySni = asStr(rec.reality_sni, primaryRealitySni).trim();
    const tlsSni = asStr(rec.tls_sni).trim().toLowerCase();
    out.push({
      tag,
      label: asStr(rec.label).trim() || undefined,
      is_default: false,
      enabled: rec.enabled !== false,
      protocol: 'vless',
      network: 'tcp',
      transport: asStr(rec.transport, 'vision').trim().toLowerCase() || 'vision',
      security_mode: sec,
      listen_port: port,
      listen_scope: sec === 'none' ? 'loopback' : 'public',
      published_port: cdnPort ?? (sec === 'none' ? 443 : port),
      sni: resolveSni(sec, realitySni, tlsSni, publicDomain, cdnHost),
      ...(cdnHost ? { cdn_host: cdnHost } : {}),
      ...(cdnPort ? { cdn_port: cdnPort } : {}),
      wire_tag_prefix: `transit-${tag}`,
    });
  }
  return out;
}

export function projectMockNodeTransitInbounds(
  node: Schemas['NodeDTO'],
): Schemas['TransitInboundDescriptor'][] {
  const coreType = (node.core_type ?? 'xray').trim().toLowerCase();
  const cfg = (node.core_config ?? {}) as Record<string, unknown>;
  if (coreType === 'xray') return projectXrayTransitInbounds(node, cfg);
  if (coreType === 'singbox') return projectSingboxTransitInbounds(node, cfg);
  return [];
}
