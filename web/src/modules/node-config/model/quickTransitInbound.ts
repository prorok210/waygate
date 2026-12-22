import type { Schemas } from '@/api/types';
import { isRecord } from './nodeCoreModel';
import {
  type AnyTransitInboundConfig,
  MAX_TRANSIT_INBOUNDS,
  isReservedTransitInboundTag,
  isValidTransitInboundTag,
  parseTransitInbounds,
  suggestNextTransitPort,
  writeTransitInbounds,
} from './transitInboundsModel';

export type QuickCompatibleTransitTransport = 'grpc' | 'ws' | 'vision';

export interface QuickCompatibleTransitResult {
  inbound: Schemas['XrayTransitInboundConfig'];
  nextCoreConfig: Record<string, unknown>;
}

function asTrimmed(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function asPosInt(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.trunc(value) : undefined;
}

function pickUniqueTransitTag(
  transport: QuickCompatibleTransitTransport,
  existing: readonly AnyTransitInboundConfig[],
): string {
  const used = new Set(existing.map((item) => item.tag.trim().toLowerCase()));
  const base = `sb-${transport}`;
  for (let i = 0; i < 100; i += 1) {
    const candidate = i === 0 ? base : `${base}-${i + 1}`;
    if (
      !used.has(candidate) &&
      isValidTransitInboundTag(candidate) &&
      !isReservedTransitInboundTag(candidate)
    ) {
      return candidate;
    }
  }
  throw new Error('Could not allocate a unique transit inbound tag.');
}

function resolveInheritedSecuritySettings(
  coreConfig: Record<string, unknown>,
  node: Schemas['NodeDTO'],
): Partial<Schemas['XrayTransitInboundConfig']> {
  const transitSec = asTrimmed(coreConfig.transit_security_mode).toLowerCase();
  const clientSec = asTrimmed(coreConfig.security_mode).toLowerCase();
  const publicDomain = asTrimmed(node.public_domain);

  const hasRealityKey = asTrimmed(node.reality_public_key) !== '';
  if (transitSec === 'tls' || (transitSec === '' && !hasRealityKey && clientSec === 'tls')) {
    const fromTransit = transitSec === 'tls';
    const certSource = asTrimmed(
      fromTransit ? coreConfig.transit_tls_cert_source : coreConfig.tls_cert_source,
    ).toLowerCase();
    const challenge = asTrimmed(
      fromTransit ? coreConfig.transit_tls_acme_challenge : coreConfig.tls_acme_challenge,
    ).toLowerCase();
    const certFile = asTrimmed(fromTransit ? coreConfig.transit_tls_cert_file : coreConfig.tls_cert_file);
    const keyFile = asTrimmed(fromTransit ? coreConfig.transit_tls_key_file : coreConfig.tls_key_file);
    const tlsSni = asTrimmed(fromTransit ? coreConfig.transit_sni : coreConfig.tls_sni) || publicDomain;
    const rawAlpn = fromTransit ? coreConfig.transit_alpn : coreConfig.tls_alpn;
    const alpn = Array.isArray(rawAlpn)
      ? rawAlpn.filter((item): item is string => typeof item === 'string' && item.trim() !== '')
      : [];

    const tlsOut: Partial<Schemas['XrayTransitInboundConfig']> = { security_mode: 'tls' };
    if (certSource === 'managed_acme' || certSource === 'custom') tlsOut.tls_cert_source = certSource;
    if (certSource === 'managed_acme' && (challenge === 'dns01' || challenge === 'tls_alpn01')) {
      tlsOut.tls_acme_challenge = challenge;
    } else if (certSource !== 'managed_acme') {
      if (certFile) tlsOut.tls_cert_file = certFile;
      if (keyFile) tlsOut.tls_key_file = keyFile;
    }
    if (tlsSni) tlsOut.tls_sni = tlsSni;
    if (alpn.length > 0) tlsOut.tls_alpn = alpn;
    return tlsOut;
  }

  const cdnHost = asTrimmed(coreConfig.transit_cdn_host);
  if (transitSec === 'none' && (cdnHost || publicDomain)) {
    const noneOut: Partial<Schemas['XrayTransitInboundConfig']> = {
      security_mode: 'none',
      none_listen_addr: asTrimmed(coreConfig.transit_none_listen_addr) === '::1' ? '::1' : '127.0.0.1',
    };
    const tlsSni = asTrimmed(coreConfig.transit_sni) || publicDomain;
    if (tlsSni) noneOut.tls_sni = tlsSni;
    if (cdnHost) noneOut.cdn_host = cdnHost;
    const cdnPort = asPosInt(coreConfig.transit_cdn_port);
    if (cdnPort) noneOut.cdn_port = cdnPort;
    return noneOut;
  }

  const realityMode = asTrimmed(coreConfig.reality_mode || node.reality_mode).toLowerCase();
  const realitySni = asTrimmed(coreConfig.reality_sni || node.reality_sni);
  const realityDest = asTrimmed(coreConfig.reality_dest);
  const coverTlsPort = asPosInt(coreConfig.cover_tls_port) ?? asPosInt(node.cover_tls_port);
  const realityOut: Partial<Schemas['XrayTransitInboundConfig']> = { security_mode: 'reality' };
  if (realityMode === 'self_steal' || realityMode === 'external') realityOut.reality_mode = realityMode;
  if (realitySni) realityOut.reality_sni = realitySni;
  if (realityMode === 'external' && realityDest) realityOut.reality_dest = realityDest;
  if (realityMode !== 'external' && coverTlsPort) realityOut.cover_tls_port = coverTlsPort;
  return realityOut;
}

export function buildQuickCompatibleTransitInbound(params: {
  coreConfig: Record<string, unknown>;
  node: Schemas['NodeDTO'];
  transport?: QuickCompatibleTransitTransport;
}): QuickCompatibleTransitResult {
  const { node, transport = 'grpc' } = params;
  const safeConfig = isRecord(params.coreConfig) ? params.coreConfig : {};
  const existing = parseTransitInbounds(safeConfig, 'xray');
  if (existing.length >= MAX_TRANSIT_INBOUNDS) {
    throw new Error(`LIMIT_REACHED:${MAX_TRANSIT_INBOUNDS}`);
  }

  const tag = pickUniqueTransitTag(transport, existing);
  const port = suggestNextTransitPort(safeConfig, 'xray', node);
  const security = resolveInheritedSecuritySettings(safeConfig, node);
  const labelTransport = transport === 'grpc' ? 'gRPC' : transport === 'ws' ? 'WS' : 'Vision';

  const inbound: Schemas['XrayTransitInboundConfig'] = {
    tag,
    label: `sing-box ${labelTransport}`,
    enabled: true,
    port,
    transport,
    ...security,
  };

  const nextCoreConfig = writeTransitInbounds(safeConfig, [...existing, inbound]);
  return { inbound, nextCoreConfig };
}
