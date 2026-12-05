import type { UpstreamProtocol } from '@/api/types';
import {
  decodeBase64Utf8,
  hasExtraQueryKeys,
  safeDecodeURIComponent,
  splitHostPort,
  splitUriParts,
  splitUserInfoHostPort,
} from './ingressParserUtils';
import { createDefaultIngressState } from './ingressSerializer';
import type { IngressBuilderState } from './ingressSerializer';

export interface ParsedIngressResult {
  ok: boolean;
  state?: IngressBuilderState;
  fragmentName?: string;
  hasUnsupportedParams?: boolean;
  error?: 'empty' | 'unsupportedFormat' | 'invalidConfig';
}

const SS_CIPHER_SET = new Set([
  '2022-blake3-aes-256-gcm',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-chacha20-poly1305',
  'aes-256-gcm',
  'aes-128-gcm',
  'chacha20-ietf-poly1305',
]);

const VLESS_ALLOWED_KEYS = new Set([
  'type',
  'security',
  'sni',
  'fp',
  'alpn',
  'pbk',
  'sid',
  'flow',
  'path',
  'host',
  'serviceName',
  'encryption',
  'headerType',
]);

const TROJAN_ALLOWED_KEYS = new Set([
  'security',
  'type',
  'sni',
  'fp',
  'alpn',
  'path',
  'host',
  'serviceName',
  'headerType',
]);

function parseVlessUri(rest: string): ParsedIngressResult {
  const parts = splitUriParts(rest);
  if (!parts) return { ok: false, error: 'invalidConfig' };
  const split = splitUserInfoHostPort(parts.authority);
  if (!split || !split.userInfo || split.userInfo.includes(':')) {
    return { ok: false, error: 'invalidConfig' };
  }

  const state = createDefaultIngressState('vless');
  state.uuid = safeDecodeURIComponent(split.userInfo);
  state.host = split.host;
  state.port = split.port;

  const q = parts.query;
  const rawType = (q.get('type') ?? 'tcp').toLowerCase();
  const rawSec = (q.get('security') ?? 'none').toLowerCase();
  let hasUnsupported = hasExtraQueryKeys(q, VLESS_ALLOWED_KEYS);

  if (rawType === 'xhttp' || rawType === 'tcp' || rawType === 'ws' || rawType === 'grpc') {
    state.transport = rawType;
  } else {
    hasUnsupported = true;
  }
  if (rawSec === 'none' || rawSec === 'tls' || rawSec === 'reality') {
    state.security = rawSec;
  } else {
    hasUnsupported = true;
  }

  state.sni = q.get('sni') ?? '';
  state.fp = q.get('fp') ?? '';
  state.alpn = q.get('alpn') ?? '';
  state.pbk = q.get('pbk') ?? '';
  state.sid = q.get('sid') ?? '';
  const flow = q.get('flow') ?? '';
  if (flow && flow !== 'xtls-rprx-vision') hasUnsupported = true;
  state.flow = flow === 'xtls-rprx-vision' ? flow : '';
  state.path = q.get('path') ?? '';
  state.hostHeader = q.get('host') ?? '';
  state.serviceName = q.get('serviceName') ?? '';

  const enc = (q.get('encryption') ?? '').toLowerCase();
  const ht = (q.get('headerType') ?? '').toLowerCase();
  if ((enc && enc !== 'none') || (ht && ht !== 'none')) hasUnsupported = true;

  return {
    ok: true,
    state,
    fragmentName: parts.fragmentName,
    hasUnsupportedParams: hasUnsupported || undefined,
  };
}

function parseTrojanUri(rest: string): ParsedIngressResult {
  const parts = splitUriParts(rest);
  if (!parts) return { ok: false, error: 'invalidConfig' };
  const split = splitUserInfoHostPort(parts.authority);
  if (!split || !split.userInfo) return { ok: false, error: 'invalidConfig' };

  const state = createDefaultIngressState('trojan');
  state.password = safeDecodeURIComponent(split.userInfo);
  state.host = split.host;
  state.port = split.port;

  const q = parts.query;
  const rawType = (q.get('type') ?? 'tcp').toLowerCase();
  const rawSec = (q.get('security') ?? 'tls').toLowerCase();
  let hasUnsupported = hasExtraQueryKeys(q, TROJAN_ALLOWED_KEYS);

  if (rawType === 'tcp' || rawType === 'ws' || rawType === 'grpc') {
    state.transport = rawType;
  } else {
    hasUnsupported = true;
  }
  if (rawSec === 'none' || rawSec === 'tls') {
    state.security = rawSec;
  } else {
    hasUnsupported = true;
  }

  state.sni = q.get('sni') ?? '';
  state.fp = q.get('fp') ?? '';
  state.alpn = q.get('alpn') ?? '';
  state.path = q.get('path') ?? '';
  state.hostHeader = q.get('host') ?? '';
  state.serviceName = q.get('serviceName') ?? '';

  if (state.fp || state.path || state.hostHeader || state.serviceName || state.transport !== 'tcp') {
    hasUnsupported = true;
  }

  return {
    ok: true,
    state,
    fragmentName: parts.fragmentName,
    hasUnsupportedParams: hasUnsupported || undefined,
  };
}

function parseShadowsocksUri(rest: string): ParsedIngressResult {
  const parts = splitUriParts(rest);
  if (!parts) return { ok: false, error: 'invalidConfig' };
  const hasUnsupported = Array.from(parts.query.keys()).length > 0;

  let method = '';
  let password = '';
  let host = '';
  let port = '';

  const atIdx = parts.authority.lastIndexOf('@');
  if (atIdx >= 0) {
    const rawUser = safeDecodeURIComponent(parts.authority.slice(0, atIdx));
    const hp = splitHostPort(parts.authority.slice(atIdx + 1));
    if (!hp) return { ok: false, error: 'invalidConfig' };
    host = hp.host;
    port = hp.port;

    const colonIdx = rawUser.indexOf(':');
    if (colonIdx > 0 && SS_CIPHER_SET.has(rawUser.slice(0, colonIdx).toLowerCase())) {
      method = rawUser.slice(0, colonIdx).toLowerCase();
      password = rawUser.slice(colonIdx + 1);
    } else {
      const decoded = decodeBase64Utf8(rawUser);
      if (!decoded) return { ok: false, error: 'invalidConfig' };
      const decColon = decoded.indexOf(':');
      if (decColon <= 0) return { ok: false, error: 'invalidConfig' };
      method = decoded.slice(0, decColon).toLowerCase();
      password = decoded.slice(decColon + 1);
    }
  } else {
    const decoded = decodeBase64Utf8(parts.authority);
    if (!decoded) return { ok: false, error: 'invalidConfig' };
    const decAt = decoded.lastIndexOf('@');
    if (decAt <= 0) return { ok: false, error: 'invalidConfig' };
    const creds = decoded.slice(0, decAt);
    const hp = splitHostPort(decoded.slice(decAt + 1));
    const decColon = creds.indexOf(':');
    if (!hp || decColon <= 0) return { ok: false, error: 'invalidConfig' };
    method = creds.slice(0, decColon).toLowerCase();
    password = creds.slice(decColon + 1);
    host = hp.host;
    port = hp.port;
  }

  if (!SS_CIPHER_SET.has(method)) return { ok: false, error: 'unsupportedFormat' };

  const state = createDefaultIngressState('shadowsocks');
  state.cipher = method;
  state.password = password;
  state.host = host;
  state.port = port;

  return {
    ok: true,
    state,
    fragmentName: parts.fragmentName,
    hasUnsupportedParams: hasUnsupported || undefined,
  };
}

function parseVmessUri(rest: string): ParsedIngressResult {
  const trimmed = rest.trim();
  if (!trimmed || /[?@#\s]/.test(trimmed)) return { ok: false, error: 'invalidConfig' };
  const decoded = decodeBase64Utf8(trimmed);
  if (!decoded) return { ok: false, error: 'invalidConfig' };

  let obj: Record<string, unknown>;
  try {
    const parsed = JSON.parse(decoded) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { ok: false, error: 'invalidConfig' };
    }
    obj = parsed as Record<string, unknown>;
  } catch {
    return { ok: false, error: 'invalidConfig' };
  }

  const state = createDefaultIngressState('vmess');
  state.host = typeof obj.add === 'string' ? obj.add.trim() : '';
  if (typeof obj.port === 'number' && Number.isInteger(obj.port) && obj.port > 0) {
    state.port = String(obj.port);
  } else if (typeof obj.port === 'string') {
    state.port = obj.port.trim();
  }
  state.uuid = typeof obj.id === 'string' ? obj.id.trim() : '';

  const net = typeof obj.net === 'string' ? obj.net.trim().toLowerCase() : 'tcp';
  let hasUnsupported = false;
  if (net === 'tcp' || net === 'ws' || net === 'grpc') {
    state.transport = net;
  } else {
    hasUnsupported = true;
  }

  const tls = typeof obj.tls === 'string' ? obj.tls.trim().toLowerCase() : '';
  state.security = tls === 'tls' ? 'tls' : 'none';
  state.sni = typeof obj.sni === 'string' ? obj.sni.trim() : '';
  state.fp = typeof obj.fp === 'string' ? obj.fp.trim() : '';
  state.alpn = typeof obj.alpn === 'string' ? obj.alpn.trim() : '';
  state.hostHeader = typeof obj.host === 'string' ? obj.host.trim() : '';
  state.path = typeof obj.path === 'string' ? obj.path.trim() : '';
  state.serviceName = typeof obj.serviceName === 'string' ? obj.serviceName.trim() : '';

  if (obj.aid !== undefined && String(obj.aid) !== '0' && String(obj.aid) !== '') hasUnsupported = true;
  if (typeof obj.scy === 'string' && obj.scy && obj.scy !== 'auto') hasUnsupported = true;
  if (!state.host || !state.uuid) return { ok: false, error: 'invalidConfig' };

  const fragmentName = typeof obj.ps === 'string' && obj.ps.trim() ? obj.ps.trim() : undefined;
  return {
    ok: true,
    state,
    fragmentName,
    hasUnsupportedParams: hasUnsupported || undefined,
  };
}

function parseProxyUri(protocol: 'socks' | 'http', scheme: string, rest: string): ParsedIngressResult {
  const parts = splitUriParts(rest);
  if (!parts) return { ok: false, error: 'invalidConfig' };
  const split = splitUserInfoHostPort(parts.authority);
  if (!split) return { ok: false, error: 'invalidConfig' };

  const state = createDefaultIngressState(protocol);
  state.host = split.host;
  state.port = split.port;

  if (split.userInfo !== null) {
    const colonIdx = split.userInfo.indexOf(':');
    if (colonIdx === -1) return { ok: false, error: 'invalidConfig' };
    state.username = safeDecodeURIComponent(split.userInfo.slice(0, colonIdx));
    state.password = safeDecodeURIComponent(split.userInfo.slice(colonIdx + 1));
  }

  let hasUnsupported = false;
  if (protocol === 'http') {
    state.httpScheme = scheme === 'https' ? 'https' : 'http';
    if (scheme === 'https') {
      state.sni = parts.query.get('sni') ?? '';
      state.fp = parts.query.get('fp') ?? '';
      hasUnsupported = hasExtraQueryKeys(parts.query, new Set(['sni', 'fp']));
    } else if (Array.from(parts.query.keys()).length > 0) {
      hasUnsupported = true;
    }
  } else if (Array.from(parts.query.keys()).length > 0) {
    hasUnsupported = true;
  }

  return {
    ok: true,
    state,
    fragmentName: parts.fragmentName,
    hasUnsupportedParams: hasUnsupported || undefined,
  };
}

function looksLikeWireGuardIni(raw: string): boolean {
  let hasIf = false;
  let hasPeer = false;
  for (const line of raw.split('\n')) {
    const clean = line.trim().toLowerCase();
    if (clean === '[interface]') hasIf = true;
    if (clean === '[peer]') hasPeer = true;
  }
  return hasIf && hasPeer;
}

function parseWireGuardIni(raw: string): ParsedIngressResult {
  const state = createDefaultIngressState('wireguard');
  let section: '' | 'interface' | 'peer' = '';
  let hasUnsupported = false;

  for (const rawLine of raw.split('\n')) {
    const line = rawLine.trim();
    if (!line || line.startsWith('#') || line.startsWith(';')) continue;
    const lower = line.toLowerCase();
    if (lower === '[interface]') {
      section = 'interface';
      continue;
    }
    if (lower === '[peer]') {
      section = 'peer';
      continue;
    }
    if (line.startsWith('[') && line.endsWith(']')) return { ok: false, error: 'invalidConfig' };
    const eqIdx = line.indexOf('=');
    if (eqIdx <= 0 || !section) return { ok: false, error: 'invalidConfig' };
    const key = line.slice(0, eqIdx).trim().toLowerCase();
    const val = line.slice(eqIdx + 1).trim();

    if (section === 'interface') {
      if (key === 'privatekey') state.wgPrivateKey = val;
      else if (key === 'address') state.wgAddress = val;
      else if (key === 'mtu') state.wgMtu = val;
      else hasUnsupported = true;
    } else if (key === 'publickey') {
      state.wgPublicKey = val;
    } else if (key === 'presharedkey') {
      state.wgPresharedKey = val;
    } else if (key === 'allowedips') {
      state.wgAllowedIps = val;
    } else if (key === 'endpoint') {
      const hp = splitHostPort(val);
      if (!hp) return { ok: false, error: 'invalidConfig' };
      state.host = hp.host;
      state.port = hp.port;
    } else {
      hasUnsupported = true;
    }
  }

  return { ok: true, state, hasUnsupportedParams: hasUnsupported || undefined };
}

export function parseIngressConfig(rawConfig: string): ParsedIngressResult {
  const trimmed = rawConfig.trim();
  if (!trimmed) return { ok: false, error: 'empty' };
  if (looksLikeWireGuardIni(trimmed)) return parseWireGuardIni(trimmed);
  if (/[\r\n]/.test(trimmed)) return { ok: false, error: 'invalidConfig' };

  const sepIdx = trimmed.indexOf('://');
  if (sepIdx <= 0) return { ok: false, error: 'unsupportedFormat' };
  const scheme = trimmed.slice(0, sepIdx).toLowerCase();
  const rest = trimmed.slice(sepIdx + 3);

  switch (scheme) {
    case 'vless':
      return parseVlessUri(rest);
    case 'trojan':
      return parseTrojanUri(rest);
    case 'ss':
      return parseShadowsocksUri(rest);
    case 'vmess':
      return parseVmessUri(rest);
    case 'socks5':
    case 'socks':
      return parseProxyUri('socks', scheme, rest);
    case 'http':
    case 'https':
      return parseProxyUri('http', scheme, rest);
    default:
      return { ok: false, error: 'unsupportedFormat' };
  }
}

export function isSupportedProtocol(value: string): value is UpstreamProtocol {
  return (
    value === 'vless' ||
    value === 'shadowsocks' ||
    value === 'vmess' ||
    value === 'trojan' ||
    value === 'wireguard' ||
    value === 'socks' ||
    value === 'http'
  );
}
