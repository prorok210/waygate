import type { UpstreamProtocol } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';

export interface IngressBuilderState {
  protocol: UpstreamProtocol;
  host: string;
  port: string;
  // VLESS / VMess
  uuid: string;
  // Shadowsocks / Trojan / SOCKS / HTTP
  password: string;
  username: string;
  cipher: string;
  // Transport & TLS
  security: 'none' | 'tls' | 'reality';
  transport: 'tcp' | 'ws' | 'grpc' | 'httpupgrade' | 'xhttp';
  sni: string;
  fp: string;
  alpn: string;
  path: string;
  hostHeader: string;
  serviceName: string;
  flow: string;
  pbk: string;
  sid: string;
  httpScheme: 'https' | 'http';
  // WireGuard
  wgPrivateKey: string;
  wgAddress: string;
  wgPublicKey: string;
  wgAllowedIps: string;
  wgMtu: string;
  wgPresharedKey: string;
}

export function getDefaultPortPlaceholder(protocol: UpstreamProtocol): string {
  switch (protocol) {
    case 'wireguard':
      return '51820';
    case 'shadowsocks':
      return '8388';
    case 'socks':
      return '1080';
    case 'http':
      return '8080';
    default:
      return '443';
  }
}

/**
 * Initializes protocol form state with strictly empty strings for user-supplied
 * endpoint, credential, and key fields (C3 fix: never pre-fill sample IPs, UUIDs,
 * or domains into form state; show RFC 5737 / example.com hints as placeholders only).
 */
export function createDefaultIngressState(protocol: UpstreamProtocol = 'vless'): IngressBuilderState {
  return {
    protocol,
    host: '',
    port: '',
    uuid: '',
    password: '',
    username: '',
    cipher: '2022-blake3-aes-256-gcm',
    security: protocol === 'shadowsocks' || protocol === 'socks' || protocol === 'wireguard' ? 'none' : 'tls',
    transport: protocol === 'vless' ? 'xhttp' : 'tcp',
    sni: '',
    fp: '',
    alpn: '',
    path: '',
    hostHeader: '',
    serviceName: '',
    flow: '',
    pbk: '',
    sid: '',
    httpScheme: 'https',
    wgPrivateKey: '',
    wgAddress: '',
    wgPublicKey: '',
    wgAllowedIps: '0.0.0.0/0, ::/0',
    wgMtu: '',
    wgPresharedKey: '',
  };
}

function encodeBase64Utf8(str: string): string {
  const bytes = new TextEncoder().encode(str);
  let binary = '';
  for (const b of bytes) {
    binary += String.fromCharCode(b);
  }
  return btoa(binary);
}

function formatHostForUri(host: string): string {
  const trimmed = host.trim();
  if (trimmed.includes(':') && !trimmed.startsWith('[')) {
    return `[${trimmed}]`;
  }
  return trimmed;
}

export function serializeIngressConfig(state: IngressBuilderState): { raw: string; error: string | null } {
  const host = state.host.trim();
  const portCheck = parseStrictPort(state.port, { label: 'Port', allowZero: false });
  if (!host) return { raw: '', error: 'Target host is required.' };
  if (portCheck.value === null) {
    return { raw: '', error: 'Port must be between 1 and 65535.' };
  }
  const portNum = portCheck.value;
  const uriHost = `${formatHostForUri(host)}:${portNum}`;

  switch (state.protocol) {
    case 'vless': {
      const uuid = state.uuid.trim();
      if (!uuid) return { raw: '', error: 'VLESS UUID is required.' };
      if (state.transport === 'httpupgrade') {
        return {
          raw: '',
          error: 'VLESS gateway does not support httpupgrade transport (use tcp, xhttp, ws, or grpc).',
        };
      }
      const params = new URLSearchParams();
      params.set('type', state.transport);
      params.set('security', state.security);
      if (state.security !== 'none') {
        if (state.sni.trim()) params.set('sni', state.sni.trim());
        if (state.fp.trim()) params.set('fp', state.fp.trim());
      }
      if (state.security === 'reality') {
        if (!state.pbk.trim()) return { raw: '', error: 'REALITY public key (pbk) is required.' };
        params.set('pbk', state.pbk.trim());
        if (state.sid.trim()) params.set('sid', state.sid.trim());
      }
      if (state.flow.trim()) params.set('flow', state.flow.trim());
      if (state.path.trim() && (state.transport === 'ws' || state.transport === 'xhttp')) {
        params.set('path', state.path.trim());
      }
      if (state.hostHeader.trim()) params.set('host', state.hostHeader.trim());
      if (state.transport === 'grpc' && state.serviceName.trim()) {
        params.set('serviceName', state.serviceName.trim());
      }
      return {
        raw: `vless://${encodeURIComponent(uuid)}@${uriHost}?${params.toString()}`,
        error: null,
      };
    }

    case 'shadowsocks': {
      if (!state.password.trim()) return { raw: '', error: 'Shadowsocks password/PSK is required.' };
      const creds = encodeBase64Utf8(`${state.cipher}:${state.password.trim()}`);
      return {
        raw: `ss://${creds}@${uriHost}`,
        error: null,
      };
    }

    case 'vmess': {
      const uuid = state.uuid.trim();
      if (!uuid) return { raw: '', error: 'VMess client UUID is required.' };
      const obj = {
        v: '2',
        ps: host,
        add: host,
        port: String(portNum),
        id: uuid,
        aid: '0',
        scy: 'auto',
        net: state.transport === 'xhttp' ? 'tcp' : state.transport,
        type: 'none',
        host: state.hostHeader.trim(),
        path: state.path.trim() || '/',
        tls: state.security === 'tls' ? 'tls' : '',
        sni: state.security === 'tls' ? state.sni.trim() : '',
        fp: state.security === 'tls' ? state.fp.trim() : '',
        alpn: state.security === 'tls' ? state.alpn.trim() : '',
        serviceName: state.transport === 'grpc' ? state.serviceName.trim() : '',
      };
      return {
        raw: `vmess://${encodeBase64Utf8(JSON.stringify(obj))}`,
        error: null,
      };
    }

    case 'trojan': {
      if (!state.password.trim()) return { raw: '', error: 'Trojan password is required.' };
      const params = new URLSearchParams();
      params.set('security', state.security);
      params.set('type', state.transport === 'xhttp' ? 'tcp' : state.transport);
      if (state.security !== 'none') {
        if (state.sni.trim()) params.set('sni', state.sni.trim());
        if (state.fp.trim()) params.set('fp', state.fp.trim());
        if (state.alpn.trim()) params.set('alpn', state.alpn.trim());
      }
      if (state.path.trim() && state.transport === 'ws') params.set('path', state.path.trim());
      if (state.hostHeader.trim()) params.set('host', state.hostHeader.trim());
      if (state.transport === 'grpc' && state.serviceName.trim()) {
        params.set('serviceName', state.serviceName.trim());
      }
      return {
        raw: `trojan://${encodeURIComponent(state.password.trim())}@${uriHost}?${params.toString()}`,
        error: null,
      };
    }

    case 'wireguard': {
      if (!state.wgPrivateKey.trim()) return { raw: '', error: 'WireGuard PrivateKey is required.' };
      if (!state.wgAddress.trim()) return { raw: '', error: 'WireGuard Address is required.' };
      if (!state.wgPublicKey.trim()) return { raw: '', error: 'WireGuard Peer PublicKey is required.' };
      const lines = [
        '[Interface]',
        `PrivateKey = ${state.wgPrivateKey.trim()}`,
        `Address = ${state.wgAddress.trim()}`,
        ...(state.wgMtu.trim() ? [`MTU = ${state.wgMtu.trim()}`] : []),
        '',
        '[Peer]',
        `PublicKey = ${state.wgPublicKey.trim()}`,
        ...(state.wgPresharedKey.trim() ? [`PresharedKey = ${state.wgPresharedKey.trim()}`] : []),
        `Endpoint = ${uriHost}`,
        `AllowedIPs = ${state.wgAllowedIps.trim() || '0.0.0.0/0, ::/0'}`,
      ];
      return { raw: lines.join('\n'), error: null };
    }

    case 'socks': {
      const username = state.username.trim();
      const hasUser = username.length > 0;
      const hasPass = state.password.length > 0;
      if (hasPass && !hasUser) {
        return { raw: '', error: 'SOCKS5 password requires a non-empty username.' };
      }
      if (hasUser && !hasPass) {
        return { raw: '', error: 'SOCKS5 username requires a non-empty password.' };
      }
      const auth = hasUser ? `${encodeURIComponent(username)}:${encodeURIComponent(state.password)}@` : '';
      return {
        raw: `socks5://${auth}${uriHost}`,
        error: null,
      };
    }

    case 'http': {
      const username = state.username.trim();
      const hasUser = username.length > 0;
      const hasPass = state.password.length > 0;
      if (hasPass && !hasUser) {
        return { raw: '', error: 'HTTP proxy password requires a non-empty username.' };
      }
      if (hasUser && !hasPass) {
        return { raw: '', error: 'HTTP proxy username requires a non-empty password.' };
      }
      const auth = hasUser ? `${encodeURIComponent(username)}:${encodeURIComponent(state.password)}@` : '';
      const params = new URLSearchParams();
      if (state.httpScheme === 'https') {
        if (state.sni.trim()) params.set('sni', state.sni.trim());
        if (state.fp.trim()) params.set('fp', state.fp.trim());
      }
      const qs = params.toString();
      return {
        raw: `${state.httpScheme}://${auth}${uriHost}${qs ? `?${qs}` : ''}`,
        error: null,
      };
    }
  }
}
