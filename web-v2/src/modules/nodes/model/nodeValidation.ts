import type { ChainDTO, NodeDTO, NodeMTLSCertStatus } from '@/api/types';

export type NodeStatusTone = 'ok' | 'warn' | 'crit' | 'info' | 'violet' | 'teal' | 'orchid' | 'muted';

const SAFE_NAME_RE = /^[A-Za-z0-9_.@-]+$/;
const SHORT_ID_RE = /^[0-9a-fA-F]{2,16}$/;

const FORBIDDEN_META_KEY_FRAGMENTS = [
  'apitoken',
  'token',
  'secret',
  'password',
  'passwd',
  'privatekey',
  'privkey',
  'apikey',
  'accesskey',
  'secretkey',
  'credential',
  'passphrase',
  'bearer',
  'authorization',
  'cookie',
  'totp',
  'recovery',
  'preshared',
  'seed',
] as const;

const FORBIDDEN_META_VALUE_PREFIXES = [
  'bearer ',
  'basic ',
  '$argon2id$',
  '$argon2i$',
  'v1:',
  'otpauth://',
  'vless://',
  'vmess://',
  'trojan://',
  'ss://',
  'socks://',
  'socks5://',
] as const;

const FORBIDDEN_META_VALUE_SUBSTRINGS = [
  '-----begin ',
  'privatekey',
  'presharedkey',
  'bearer ',
  'basic ',
  'api_key=',
  'apikey=',
  'access_key=',
  'accesskey=',
  'secret=',
  'token=',
  'password=',
  'auth=',
] as const;

function hasStrictControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

function matchesForbiddenMetaValue(val: string): boolean {
  const lower = val.trim().toLowerCase();
  if (!lower) return false;
  for (const prefix of FORBIDDEN_META_VALUE_PREFIXES) {
    if (lower.startsWith(prefix)) return true;
  }
  for (const sub of FORBIDDEN_META_VALUE_SUBSTRINGS) {
    if (lower.includes(sub)) return true;
  }
  return lower.includes('://') && lower.includes('@');
}

function isForbiddenMetaValue(val: string): boolean {
  if (matchesForbiddenMetaValue(val)) return true;
  try {
    const queryUnescaped = decodeURIComponent(val.replaceAll('+', ' '));
    if (queryUnescaped !== val && matchesForbiddenMetaValue(queryUnescaped)) return true;
  } catch {
    // Ignore malformed percent-encoding just like Go's url.QueryUnescape.
  }
  try {
    const pathUnescaped = decodeURIComponent(val);
    if (pathUnescaped !== val && matchesForbiddenMetaValue(pathUnescaped)) return true;
  } catch {
    // Ignore malformed percent-encoding just like Go's url.PathUnescape.
  }
  return false;
}

export function validateSafeName(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return 'Node name is required.';
  if (trimmed.length > 128) return 'Node name must be 128 characters or fewer.';
  if (!SAFE_NAME_RE.test(trimmed)) {
    return 'Node name may only contain letters, digits, "_", ".", "-", and "@".';
  }
  return null;
}

function parseIPv4Octets(ip: string): [number, number, number, number] | null {
  const parts = ip.split('.');
  if (parts.length !== 4) return null;
  const nums: number[] = [];
  for (const part of parts) {
    if (!/^\d{1,3}$/.test(part)) return null;
    if (part.length > 1 && part.startsWith('0')) return null;
    const n = Number(part);
    if (n < 0 || n > 255) return null;
    nums.push(n);
  }
  return [nums[0]!, nums[1]!, nums[2]!, nums[3]!];
}

function isPrivateOrLoopbackIPv4(octets: [number, number, number, number]): boolean {
  const [a, b] = octets;
  if (a === 127) return true;
  if (a === 10) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  if (a === 192 && b === 168) return true;
  return false;
}

function isValidIPv6Syntax(ip: string): boolean {
  if (!ip || ip.includes('%') || ip.includes('.')) return false;
  const halves = ip.split('::');
  if (halves.length > 2) return false;
  const left = halves[0] ? halves[0].split(':') : [];
  const right = halves[1] ? halves[1].split(':') : [];
  const hexGroup = /^[0-9a-fA-F]{1,4}$/;
  if (!left.every((g) => hexGroup.test(g)) || !right.every((g) => hexGroup.test(g))) {
    return false;
  }
  if (halves.length === 1) {
    return left.length === 8;
  }
  return left.length + right.length < 8;
}

function isLoopbackOrUlaIPv6(ip: string): boolean {
  const lower = ip.toLowerCase();
  if (lower === '::1' || lower === '0:0:0:0:0:0:0:1') return true;
  const firstGroup = lower.split(':')[0] ?? '';
  if (firstGroup.length >= 2) {
    const padded = firstGroup.padStart(4, '0');
    const firstByte = Number.parseInt(padded.slice(0, 2), 16);
    if (firstByte === 0xfc || firstByte === 0xfd) return true;
  }
  return false;
}

export function validateAgentAddr(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return 'Agent address is required.';
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(trimmed)) {
    return 'Enter raw ip:port without an http:// or https:// scheme.';
  }
  if (trimmed.includes('/') || trimmed.includes('?') || trimmed.includes('#') || trimmed.includes('%')) {
    return 'Agent address must not contain paths, queries, or zone IDs.';
  }

  let host = '';
  let portStr = '';

  if (trimmed.startsWith('[')) {
    const closeIdx = trimmed.indexOf(']');
    if (closeIdx < 0 || trimmed[closeIdx + 1] !== ':') {
      return 'IPv6 agent address must use [ip]:port syntax (e.g. [fd00:db8::1]:9223).';
    }
    host = trimmed.slice(1, closeIdx);
    portStr = trimmed.slice(closeIdx + 2);
    if (parseIPv4Octets(host)) {
      return 'IPv4 addresses must not be bracketed.';
    }
    if (!isValidIPv6Syntax(host)) {
      return 'Invalid IPv6 address literal.';
    }
    if (!isLoopbackOrUlaIPv6(host)) {
      return 'Agent IPv6 address must be loopback (::1) or ULA (fc00::/7).';
    }
  } else {
    const colonIdx = trimmed.indexOf(':');
    if (colonIdx <= 0 || trimmed.indexOf(':', colonIdx + 1) !== -1) {
      return 'Use ip:port syntax (e.g. 10.250.0.11:9223 or [fd00:db8::1]:9223).';
    }
    host = trimmed.slice(0, colonIdx);
    portStr = trimmed.slice(colonIdx + 1);
    const octets = parseIPv4Octets(host);
    if (!octets) {
      return 'Agent address must be a literal IPv4 or [IPv6]:port (hostnames are not allowed).';
    }
    if (!isPrivateOrLoopbackIPv4(octets)) {
      return 'Agent IPv4 address must be loopback (127.0.0.0/8) or RFC 1918 (10/8, 172.16/12, 192.168/16).';
    }
  }

  if (!/^[1-9]\d{0,4}$/.test(portStr)) {
    return 'Agent port must be a valid integer between 1 and 65535 without leading zeros.';
  }
  const port = Number.parseInt(portStr, 10);
  if (port < 1 || port > 65535) {
    return 'Agent port must be between 1 and 65535.';
  }
  return null;
}

export function validateShortId(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  if (!SHORT_ID_RE.test(trimmed) || trimmed.length % 2 !== 0) {
    return 'Short ID must be an even-length hex string up to 16 characters (e.g. a1b2c3d4).';
  }
  return null;
}

export function validateProviderMetaEntry(key: string, value: string): string | null {
  const trimmedKey = key.trim();
  if (!trimmedKey) return 'Metadata key cannot be empty.';
  if (key !== trimmedKey || hasStrictControlChars(key)) {
    return 'Metadata key must not contain leading/trailing spaces or control characters.';
  }
  if (trimmedKey.length > 64) return 'Metadata key must be 64 characters or fewer.';
  if (!SAFE_NAME_RE.test(trimmedKey)) {
    return 'Metadata key may only contain letters, digits, "_", ".", "-", and "@".';
  }

  const normalizedKey = trimmedKey.toLowerCase().replaceAll(/[_\-.]/g, '');
  for (const frag of FORBIDDEN_META_KEY_FRAGMENTS) {
    if (normalizedKey.includes(frag)) {
      return `Metadata key "${trimmedKey}" appears secret-bearing ("${frag}"). Store credentials in the Provider record instead.`;
    }
  }

  if (hasStrictControlChars(value)) {
    return 'Metadata value must not contain control characters or newlines.';
  }
  if (Array.from(value).length > 512) return 'Metadata value must be 512 characters or fewer.';
  if (isForbiddenMetaValue(value)) {
    return 'Metadata value appears to contain a credential or URI secret, which is forbidden.';
  }
  return null;
}

export type NodeHealthStatus = 'disabled' | 'pendingFirstPoll' | 'unreachable' | 'degraded' | 'up';

export interface NodeHealthDisplay {
  status: NodeHealthStatus;
  tone: NodeStatusTone;
  label: string;
}

export function getNodeHealthDisplay(node: NodeDTO, xrayUp?: boolean): NodeHealthDisplay {
  if (!node.enabled) {
    return { status: 'disabled', tone: 'muted', label: 'Disabled' };
  }
  if (node.last_seen_at === null) {
    return { status: 'pendingFirstPoll', tone: 'info', label: 'Pending First Poll' };
  }
  if (xrayUp === false) {
    return { status: 'unreachable', tone: 'crit', label: 'Unreachable' };
  }
  if (node.last_error) {
    const lower = node.last_error.toLowerCase();
    if (lower.includes('timeout') || lower.includes('unreachable') || lower.includes('refused')) {
      return { status: 'unreachable', tone: 'crit', label: 'Unreachable' };
    }
    return { status: 'degraded', tone: 'warn', label: 'Degraded' };
  }
  return { status: 'up', tone: 'ok', label: 'Up' };
}

export function nodeNeedsAttention(node: NodeDTO): boolean {
  if (!node.enabled) return false;
  return Boolean(node.last_error);
}

export interface MTLSCertBadgeSpec {
  tone: NodeStatusTone;
  label: string;
  daysLeft?: number;
  status: NodeMTLSCertStatus;
}

export function getMTLSCertBadgeSpec(status: NodeMTLSCertStatus, daysLeft?: number): MTLSCertBadgeSpec {
  const safeDays = daysLeft !== undefined ? Math.max(0, Math.floor(daysLeft)) : undefined;
  switch (status) {
    case 'valid':
      return {
        status,
        daysLeft: safeDays,
        tone: 'ok',
        label: safeDays !== undefined ? `mTLS Valid · ${safeDays}d` : 'mTLS Valid',
      };
    case 'expiring_soon':
      return {
        status,
        daysLeft: safeDays,
        tone: 'warn',
        label: safeDays !== undefined ? `mTLS Expiring · ${safeDays}d` : 'mTLS Expiring Soon',
      };
    case 'expired':
      return { status, tone: 'crit', label: 'mTLS Expired' };
    case 'unavailable':
    default:
      return { status: 'unavailable', tone: 'muted', label: 'mTLS Unavailable' };
  }
}

export interface NodeBlockingChainRef {
  label: string;
  to: string;
}

export function findBlockingChainsForNode(
  chains: readonly ChainDTO[],
  nodeId: number,
  labels: { enabled: string; disabled: string } = { enabled: 'Enabled', disabled: 'Disabled' },
): NodeBlockingChainRef[] {
  const matches: NodeBlockingChainRef[] = [];
  for (const chain of chains) {
    const usesNode = chain.hops.some((hop) => hop.kind === 'node' && hop.node_id === nodeId);
    if (usesNode) {
      matches.push({
        label: `${chain.name} (${chain.enabled ? labels.enabled : labels.disabled})`,
        to: `/chains?chain=${chain.id}`,
      });
    }
  }
  return matches;
}
