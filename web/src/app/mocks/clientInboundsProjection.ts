import type { Schemas } from '@/api/types';

function asStr(v: unknown, fallback = ''): string {
  return typeof v === 'string' ? v : fallback;
}

function asPosInt(v: unknown, fallback = 0): number {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.trunc(v) : fallback;
}

function asSecMode(v: unknown): Schemas['XraySecurityMode'] {
  const s = asStr(v, 'reality').trim().toLowerCase();
  if (s === 'tls' || s === 'none') return s;
  return 'reality';
}

function asStrArray(v: unknown): string[] | undefined {
  if (!Array.isArray(v)) return undefined;
  const arr = v.filter((i): i is string => typeof i === 'string' && i.length > 0);
  return arr.length > 0 ? arr : undefined;
}

export function projectMockNodeClientInbounds(
  node: Schemas['NodeDTO'],
): Schemas['ClientInboundDescriptor'][] {
  const ct = (node.core_type ?? 'xray').trim().toLowerCase();
  if (node.core_configured === false || (ct !== 'xray' && ct !== 'singbox')) {
    return [];
  }
  if (ct === 'singbox') {
    const rawList = Array.isArray(node.core_config?.client_inbounds)
      ? (node.core_config.client_inbounds as unknown[])
      : [];
    const out: Schemas['ClientInboundDescriptor'][] = [];
    for (const rawItem of rawList) {
      if (typeof rawItem !== 'object' || rawItem === null || Array.isArray(rawItem)) continue;
      const item = rawItem as Record<string, unknown>;
      const ibTag = asStr(item.tag).trim().toLowerCase();
      if (!ibTag) continue;
      const protocol = asStr(item.protocol, 'hysteria2').trim().toLowerCase();
      const port = asPosInt(item.port, 8443);
      const isUdp = protocol === 'hysteria2' || protocol === 'tuic';
      const sec = asSecMode(item.security_mode || (protocol === 'vless' ? 'reality' : 'tls'));
      out.push({
        tag: ibTag,
        label: asStr(item.label).trim() || undefined,
        is_default: out.length === 0,
        enabled: item.enabled !== false,
        protocol,
        network: isUdp ? 'udp' : 'tcp',
        transport: asStr(item.transport).trim() || protocol,
        security_mode: sec,
        listen_port: port,
        listen_scope: sec === 'none' ? 'loopback' : 'public',
        published_port: asPosInt(item.cdn_port, port),
        sni: asStr(item.tls_sni || item.reality_sni).trim() || node.public_domain || undefined,
        tls_cert_source:
          sec === 'tls'
            ? asStr(item.tls_cert_source) === 'managed_acme'
              ? 'managed_acme'
              : 'custom'
            : undefined,
        tls_acme_challenge:
          sec === 'tls' && asStr(item.tls_cert_source) === 'managed_acme'
            ? asStr(item.tls_acme_challenge) === 'tls_alpn01'
              ? 'tls_alpn01'
              : 'dns01'
            : undefined,
        behind_sni_mux: false,
        supports_l4_passthrough: !isUdp && sec !== 'none',
        sni_routable: !isUdp && sec !== 'none',
        wire_tag_prefix: `client-in-${ibTag}`,
      });
    }
    return out;
  }
  const cfg = node.core_config ?? {};
  const primarySec = asSecMode(cfg.security_mode);
  const primaryMux =
    typeof cfg.exit_sni_mux === 'boolean'
      ? cfg.exit_sni_mux
      : Boolean(node.behind_sni_mux || node.exit_sni_mux);
  const primaryDirectPort = asPosInt(cfg.direct_port, node.direct_port || 8443);
  const primaryListenPort = primaryMux || primarySec === 'none' ? primaryDirectPort : 443;
  const primaryCdnHost = asStr(cfg.cdn_host).trim();
  const primaryCdnPort = asPosInt(cfg.cdn_port, 0);
  const primaryPubPort = primaryCdnPort > 0 ? primaryCdnPort : 443;
  const primaryRealitySni = asStr(cfg.reality_sni, node.reality_sni || '').trim();
  const primaryTlsSni = asStr(cfg.tls_sni).trim();
  const primarySni =
    primarySec === 'reality'
      ? primaryRealitySni
      : primarySec === 'tls'
        ? primaryTlsSni || (node.public_domain ?? '').trim() || primaryCdnHost
        : '';

  const sockopt = cfg.sockopt;
  let primaryAcceptProxy: boolean | null = null;
  if (typeof sockopt === 'object' && sockopt !== null && 'accept_proxy_protocol' in sockopt) {
    const val = (sockopt as { accept_proxy_protocol?: unknown }).accept_proxy_protocol;
    if (typeof val === 'boolean') primaryAcceptProxy = val;
  }

  const primaryEnabled = cfg.primary_inbound_enabled !== false;
  const out: Schemas['ClientInboundDescriptor'][] = primaryEnabled
    ? [
        {
          tag: '',
          label: '',
          is_default: true,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: asStr(cfg.client_transport, node.client_transport || 'xhttp') || 'xhttp',
          security_mode: primarySec,
          listen_port: primaryListenPort,
          listen_scope: primaryMux || primarySec === 'none' ? 'loopback' : 'public',
          published_port: primaryPubPort,
          sni: primarySni || undefined,
          alpn: asStrArray(cfg.tls_alpn),
          tls_cert_source:
            primarySec === 'tls'
              ? asStr(cfg.tls_cert_source) === 'managed_acme'
                ? 'managed_acme'
                : 'custom'
              : undefined,
          tls_acme_challenge:
            primarySec === 'tls' && asStr(cfg.tls_cert_source) === 'managed_acme'
              ? asStr(cfg.tls_acme_challenge) === 'tls_alpn01'
                ? 'tls_alpn01'
                : 'dns01'
              : undefined,
          cdn_host: primaryCdnHost || undefined,
          cdn_port: primaryCdnPort || undefined,
          behind_sni_mux: primaryMux,
          accept_proxy_protocol: primaryAcceptProxy,
          supports_l4_passthrough: primarySec !== 'none',
          sni_routable: primarySec !== 'none' && primarySni.length > 0,
          wire_tag_prefix: 'client',
        },
      ]
    : [];

  const rawList = cfg.client_inbounds;
  if (!Array.isArray(rawList)) return out;

  for (const raw of rawList) {
    if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) continue;
    const rec = raw as Record<string, unknown>;
    const tag = asStr(rec.tag).trim().toLowerCase();
    if (!tag) continue;
    const sec = asSecMode(rec.security_mode);
    const enabled = typeof rec.enabled === 'boolean' ? rec.enabled : true;
    const behindMux = typeof rec.behind_sni_mux === 'boolean' ? rec.behind_sni_mux : false;
    const port = asPosInt(rec.port, 0);
    const cdnHost = asStr(rec.cdn_host).trim();
    const cdnPort = asPosInt(rec.cdn_port, 0);
    const pubPort = cdnPort > 0 ? cdnPort : sec === 'none' || behindMux ? 443 : port;
    const sni =
      sec === 'reality'
        ? asStr(rec.reality_sni).trim() || primaryRealitySni
        : sec === 'tls'
          ? asStr(rec.tls_sni).trim() || (node.public_domain ?? '').trim() || cdnHost
          : '';
    const acceptProxy = typeof rec.accept_proxy_protocol === 'boolean' ? rec.accept_proxy_protocol : null;

    out.push({
      tag,
      label: asStr(rec.label).trim() || undefined,
      is_default: false,
      enabled,
      protocol: 'vless',
      network: 'tcp',
      transport: asStr(rec.transport, 'xhttp') || 'xhttp',
      security_mode: sec,
      listen_port: port,
      listen_scope: behindMux || sec === 'none' ? 'loopback' : 'public',
      published_port: pubPort,
      sni: sni || undefined,
      alpn: asStrArray(rec.tls_alpn),
      tls_cert_source:
        sec === 'tls'
          ? asStr(rec.tls_cert_source) === 'managed_acme' ||
            (!rec.tls_cert_source &&
              !rec.tls_cert_file &&
              !rec.tls_key_file &&
              asStr(cfg.tls_cert_source) === 'managed_acme')
            ? 'managed_acme'
            : 'custom'
          : undefined,
      cdn_host: cdnHost || undefined,
      cdn_port: cdnPort || undefined,
      behind_sni_mux: behindMux,
      accept_proxy_protocol: acceptProxy,
      supports_l4_passthrough: sec !== 'none' && !behindMux,
      sni_routable: sec !== 'none' && sni.length > 0,
      wire_tag_prefix: `client-in-${tag}`,
    });
  }

  return out;
}

export function renderMockNamedInboundBlocks(
  coreConfig: Record<string, unknown>,
  defaults: { realitySni: string; tlsSni: string; fingerprint: string },
): Record<string, unknown>[] {
  const rawList = Array.isArray(coreConfig.client_inbounds) ? coreConfig.client_inbounds : [];
  return rawList
    .filter((entry): entry is Record<string, unknown> => typeof entry === 'object' && entry !== null)
    .filter((entry) => entry.enabled !== false && typeof entry.tag === 'string' && entry.tag.trim() !== '')
    .map((entry) => {
      const ibTag = String(entry.tag).trim().toLowerCase();
      const ibSec =
        entry.security_mode === 'tls' || entry.security_mode === 'none' ? entry.security_mode : 'reality';
      const ibTransport = typeof entry.transport === 'string' ? entry.transport : 'xhttp';
      const ibPort = typeof entry.port === 'number' ? Math.trunc(entry.port) : 2443;
      const ibListen =
        ibSec === 'none'
          ? entry.none_listen_addr === '::1'
            ? '::1'
            : '127.0.0.1'
          : entry.behind_sni_mux === true
            ? '127.0.0.1'
            : undefined;
      const ibSni =
        ibSec === 'reality'
          ? (typeof entry.reality_sni === 'string' && entry.reality_sni) || defaults.realitySni
          : (typeof entry.tls_sni === 'string' && entry.tls_sni) || defaults.tlsSni;
      return {
        tag: `client-in-${ibTag}`,
        ...(ibListen ? { listen: ibListen } : {}),
        port: ibPort,
        protocol: 'vless',
        settings: {
          decryption: 'none',
          clients: [
            {
              id: '00000000-0000-4000-8000-000000000001',
              email: `sample@${ibTag}`,
              ...(ibTransport === 'vision' ? { flow: 'xtls-rprx-vision' } : {}),
            },
          ],
        },
        streamSettings: {
          network: ibTransport === 'vision' ? 'tcp' : ibTransport,
          security: ibSec,
          ...(ibSec === 'reality'
            ? { realitySettings: { serverNames: [ibSni], fingerprint: defaults.fingerprint } }
            : ibSec === 'tls'
              ? { tlsSettings: { serverName: ibSni, minVersion: '1.3' } }
              : {}),
          ...(ibTransport === 'ws'
            ? { wsSettings: { path: typeof entry.ws_path === 'string' ? entry.ws_path : '/ws' } }
            : {}),
        },
      };
    });
}
