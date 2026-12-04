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

function isForbiddenAgentIPv4(octets: [number, number, number, number]): boolean {
  const [a, b, c, d] = octets;
  if (a === 0 && b === 0 && c === 0 && d === 0) return true; // unspecified 0.0.0.0
  if (a === 169 && b === 254) return true; // link-local 169.254.0.0/16
  if (a >= 224 && a <= 239) return true; // multicast 224.0.0.0/4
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

function expandIPv6Groups(ip: string): number[] | null {
  if (!isValidIPv6Syntax(ip)) return null;
  const halves = ip.split('::');
  const left = halves[0] ? halves[0].split(':').map((g) => Number.parseInt(g, 16)) : [];
  const right = halves[1] ? halves[1].split(':').map((g) => Number.parseInt(g, 16)) : [];
  if (halves.length === 1) {
    return left.length === 8 ? left : null;
  }
  const missing = 8 - (left.length + right.length);
  if (missing < 1) return null;
  return [...left, ...Array<number>(missing).fill(0), ...right];
}

function isForbiddenAgentIPv6(ip: string): boolean {
  const groups = expandIPv6Groups(ip);
  if (!groups) return true;
  if (groups.every((g) => g === 0)) return true; // unspecified ::
  if (
    groups[0] === 0 &&
    groups[1] === 0 &&
    groups[2] === 0 &&
    groups[3] === 0 &&
    groups[4] === 0 &&
    groups[5] === 0xffff
  ) {
    return true; // IPv4-mapped IPv6 ::ffff:0:0/96
  }
  const first = groups[0]!;
  if ((first & 0xffc0) === 0xfe80) return true; // link-local fe80::/10
  if ((first & 0xff00) === 0xff00) return true; // multicast ff00::/8
  return false;
}

function isNumericHostnameToken(label: string): boolean {
  return /^(?:\d+|0[xX][0-9a-fA-F]+|0[oO][0-7]+|0[bB][01]+)$/.test(label);
}

function isValidAgentDNSName(host: string): boolean {
  if (!host || host.length > 253) return false;
  if (host.startsWith('.') || host.endsWith('.')) return false;
  const labels = host.split('.');
  let allNumeric = true;
  for (const label of labels) {
    if (!label || label.length > 63) return false;
    if (label.startsWith('-') || label.endsWith('-')) return false;
    if (!/^[a-zA-Z0-9-]+$/.test(label)) return false;
    if (!isNumericHostnameToken(label)) {
      allNumeric = false;
    }
  }
  if (allNumeric) return false;
  const last = labels[labels.length - 1]!;
  if (isNumericHostnameToken(last) || !/[a-zA-Z]/.test(last)) return false;
  return true;
}

export function validateAgentAddr(value: string): string | null {
  if (hasStrictControlChars(value)) {
    return 'Agent address must not contain control characters.';
  }
  const trimmed = value.trim();
  if (!trimmed) return 'Agent address is required.';
  if (/\s/.test(trimmed)) {
    return 'Agent address must not contain spaces or control characters.';
  }
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(trimmed)) {
    return 'Enter raw host:port without an http:// or https:// scheme.';
  }
  if (
    trimmed.includes('/') ||
    trimmed.includes('\\') ||
    trimmed.includes('?') ||
    trimmed.includes('#') ||
    trimmed.includes('@') ||
    trimmed.includes('%')
  ) {
    return 'Agent address must not contain paths, queries, credentials, or zone IDs.';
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
    if (isForbiddenAgentIPv6(host)) {
      return 'Agent IPv6 address cannot be wildcard (::), IPv4-mapped, link-local, or multicast.';
    }
  } else {
    const colonIdx = trimmed.indexOf(':');
    if (colonIdx <= 0 || trimmed.indexOf(':', colonIdx + 1) !== -1) {
      return 'Use host:port syntax (e.g. 10.250.0.11:9223, 198.51.100.10:9223, or exit.example.com:9223).';
    }
    host = trimmed.slice(0, colonIdx);
    portStr = trimmed.slice(colonIdx + 1);
    const octets = parseIPv4Octets(host);
    if (octets) {
      if (isForbiddenAgentIPv4(octets)) {
        return 'Agent IPv4 address cannot be wildcard (0.0.0.0), link-local, or multicast.';
      }
    } else if (!isValidAgentDNSName(host)) {
      return 'Agent host must be a valid IPv4/IPv6 address or RFC 1123 DNS hostname.';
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
