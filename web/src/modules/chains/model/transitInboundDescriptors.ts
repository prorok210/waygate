import type { Schemas } from '@/api/types';
import { getNodeCoreType, isClientTerminatingCore, isNodeCoreConfiguredForChain } from './chainDraft';

const DEFAULT_TRANSIT_PORT = 8444;
const DEFAULT_PUBLIC_PORT = 443;

function readPosInt(val: unknown): number | undefined {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? Math.trunc(val) : undefined;
}

function normalizeSecMode(raw: unknown): Schemas['XraySecurityMode'] {
  const s = typeof raw === 'string' ? raw.trim().toLowerCase() : 'reality';
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

export function synthesizePrimaryTransitInbound(
  node: Schemas['NodeDTO'],
): Schemas['TransitInboundDescriptor'] {
  const coreType = getNodeCoreType(node);
  const cfg = (node.core_config ?? {}) as Record<string, unknown>;
  const port = readPosInt(cfg.transit_port) ?? node.transit_port ?? DEFAULT_TRANSIT_PORT;
  if (coreType === 'singbox') {
    const rawTr = typeof cfg.transit_transport === 'string' ? cfg.transit_transport.trim().toLowerCase() : '';
    return {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: rawTr || 'vision',
      security_mode: 'reality',
      listen_port: port,
      listen_scope: 'public',
      published_port: port,
      sni: (node.reality_sni ?? '').trim() || undefined,
      wire_tag_prefix: 'transit',
    };
  }
  const sec = normalizeSecMode(cfg.transit_security_mode);
  const rawTr =
    typeof cfg.transit_transport === 'string' && cfg.transit_transport.trim()
      ? cfg.transit_transport.trim().toLowerCase()
      : (node.transit_transport ?? 'xhttp').trim().toLowerCase() || 'xhttp';
  const cdnHost = typeof cfg.transit_cdn_host === 'string' ? cfg.transit_cdn_host.trim() : '';
  const cdnPort = readPosInt(cfg.transit_cdn_port);
  const tlsSni = typeof cfg.transit_sni === 'string' ? cfg.transit_sni.trim() : '';
  const sni =
    sec === 'reality'
      ? (node.reality_sni ?? '').trim()
      : tlsSni || (node.public_domain ?? '').trim() || cdnHost;
  return {
    tag: '',
    is_default: true,
    enabled: true,
    protocol: 'vless',
    network: 'tcp',
    transport: rawTr,
    security_mode: sec,
    listen_port: port,
    listen_scope: sec === 'none' ? 'loopback' : 'public',
    published_port: cdnPort ?? (sec === 'none' ? DEFAULT_PUBLIC_PORT : port),
    sni: sni || undefined,
    cdn_host: cdnHost || undefined,
    cdn_port: cdnPort,
    wire_tag_prefix: 'transit',
  };
}

export function getNodeTransitInbounds(
  node: Schemas['NodeDTO'] | null | undefined,
): Schemas['TransitInboundDescriptor'][] {
  if (!node || !isNodeCoreConfiguredForChain(node)) return [];
  const coreType = getNodeCoreType(node);
  if (!isClientTerminatingCore(coreType)) return [];
  if (Array.isArray(node.transit_inbounds) && node.transit_inbounds.length > 0) {
    return node.transit_inbounds;
  }
  const out: Schemas['TransitInboundDescriptor'][] = [synthesizePrimaryTransitInbound(node)];
  const cfg = (node.core_config ?? {}) as Record<string, unknown>;
  const rawList = Array.isArray(cfg.transit_inbounds) ? cfg.transit_inbounds : [];
  for (const item of rawList) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = typeof rec.tag === 'string' ? rec.tag.trim() : '';
    const port = readPosInt(rec.port) ?? 0;
    if (!tag || port <= 0) continue;
    const rawProto = typeof rec.protocol === 'string' ? rec.protocol.trim().toLowerCase() : 'vless';
    const proto = coreType === 'singbox' && rawProto === 'anytls' ? 'anytls' : 'vless';
    const sec = proto === 'anytls' ? 'tls' : normalizeSecMode(rec.security_mode);
    const cdnHost = typeof rec.cdn_host === 'string' ? rec.cdn_host.trim() : '';
    const cdnPort = readPosInt(rec.cdn_port);
    const rawTr = typeof rec.transport === 'string' ? rec.transport.trim().toLowerCase() : 'vision';
    const tlsSni = typeof rec.tls_sni === 'string' ? rec.tls_sni.trim() : '';
    const realitySni = typeof rec.reality_sni === 'string' ? rec.reality_sni.trim() : '';
    out.push({
      tag,
      label: typeof rec.label === 'string' ? rec.label.trim() || undefined : undefined,
      is_default: false,
      enabled: rec.enabled !== false,
      protocol: proto,
      network: 'tcp',
      transport: proto === 'anytls' ? 'anytls' : rawTr || 'vision',
      security_mode: sec,
      listen_port: port,
      listen_scope: sec === 'none' ? 'loopback' : 'public',
      published_port: cdnPort ?? (sec === 'none' ? DEFAULT_PUBLIC_PORT : port),
      sni:
        sec === 'reality'
          ? realitySni || (node.reality_sni ?? '').trim() || undefined
          : tlsSni || (node.public_domain ?? '').trim() || cdnHost || undefined,
      cdn_host: cdnHost || undefined,
      cdn_port: cdnPort,
      wire_tag_prefix: `transit-${tag}`,
    });
  }
  return out;
}

export function resolveNodeTransitInbound(
  node: Schemas['NodeDTO'] | null | undefined,
  tag?: string | null,
): Schemas['TransitInboundDescriptor'] | null {
  const list = getNodeTransitInbounds(node);
  if (list.length === 0) return null;
  const trimmed = (tag ?? '').trim();
  if (!trimmed) {
    return list.find((t) => t.is_default || t.tag === '') ?? list[0] ?? null;
  }
  return list.find((t) => t.tag === trimmed) ?? null;
}
