import type { Schemas } from '@/api/types';
import { formatBinaryUnit, formatUtcTimestamp } from '@/common/format';

const KIB = 1024;
const MIB = 1024 * KIB;
const GIB = 1024 * MIB;

const DATE_SHORT_FORMATTER = new Intl.DateTimeFormat('en-CA', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  timeZone: 'UTC',
});

export function bytesToGiBValue(bytes: number): number {
  if (!Number.isFinite(bytes) || bytes <= 0) return 0;
  return bytes / GIB;
}

export function gibToBytes(gib: number): number {
  if (!Number.isFinite(gib) || gib <= 0) return 0;
  return Math.round(gib * GIB);
}

export function formatBytesGiBNumber(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0';
  const gib = bytes / GIB;
  const digits = gib >= 100 ? 0 : gib >= 10 ? 1 : 2;
  return new Intl.NumberFormat('en-US', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  }).format(gib);
}

export function formatBytesCompact(bytes: number, lang: 'en' | 'ru' = 'en'): string {
  const unit = formatBinaryUnit('GiB', lang);
  if (!Number.isFinite(bytes) || bytes <= 0) return `0 ${unit}`;
  return `${formatBytesGiBNumber(bytes)} ${unit}`;
}

export function formatLimitDisplay(
  limitBytes: number,
  unlimitedLabel = 'Unlimited',
  lang: 'en' | 'ru' = 'en',
): string {
  if (!Number.isFinite(limitBytes) || limitBytes <= 0) return unlimitedLabel;
  return `${formatBytesGiBNumber(limitBytes)} ${formatBinaryUnit('GiB', lang)}`;
}

export function formatDateShortUTC(iso: string | null | undefined, neverLabel = 'Never'): string {
  if (!iso) return neverLabel;
  const parsed = Date.parse(iso);
  if (Number.isNaN(parsed)) return neverLabel;
  return DATE_SHORT_FORMATTER.format(new Date(parsed));
}

export function formatDateTimeUTC(iso: string | null | undefined): string {
  if (!iso) return '—';
  const parsed = Date.parse(iso);
  if (Number.isNaN(parsed)) return '—';
  return formatUtcTimestamp(iso);
}

export function toDateInputValueUTC(iso: string | null | undefined): string {
  if (!iso) return '';
  const parsed = Date.parse(iso);
  if (Number.isNaN(parsed)) return '';
  return DATE_SHORT_FORMATTER.format(new Date(parsed));
}

export function dateInputValueToRFC3339(dateStr: string): string | null {
  const trimmed = dateStr.trim();
  if (!trimmed) return null;
  if (!/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) return null;
  const parsed = Date.parse(`${trimmed}T00:00:00Z`);
  if (Number.isNaN(parsed)) return null;
  return `${trimmed}T00:00:00Z`;
}

export function formatResetStrategy(strategy: Schemas['TrafficResetStrategy']): string {
  switch (strategy) {
    case 'day':
      return 'Resets daily';
    case 'week':
      return 'Resets weekly';
    case 'month':
      return 'Resets monthly (UTC 1st)';
    case 'none':
    default:
      return 'No auto reset';
  }
}

export function buildDerivedFormatUrl(subUrl: string, format: 'xray' | 'xray-json'): string {
  if (!subUrl) return '';
  const hashIndex = subUrl.indexOf('#');
  const base = hashIndex >= 0 ? subUrl.slice(0, hashIndex) : subUrl;
  const fragment = hashIndex >= 0 ? subUrl.slice(hashIndex) : '';
  const sep = base.includes('?') ? '&' : '?';
  return `${base}${sep}format=${format}${fragment}`;
}

export function areIdArraysEqual(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) return false;
  const sortedA = [...a].sort((x, y) => x - y);
  const sortedB = [...b].sort((x, y) => x - y);
  return sortedA.every((val, idx) => val === sortedB[idx]);
}

export type SubscriptionIpSource =
  | {
      connected_ip?: string | readonly string[] | null;
      connected_ips?: readonly string[] | string | null;
      online_ips?: readonly string[] | string | null;
    }
  | string
  | readonly string[]
  | null
  | undefined;

function isStringList(value: unknown): value is readonly string[] {
  return Array.isArray(value);
}

function appendIpTokens(
  raw: string | readonly string[] | null | undefined,
  out: string[],
  seen: Set<string>,
) {
  if (!raw) return;
  const parts = isStringList(raw) ? raw : [raw];
  for (const part of parts) {
    if (typeof part !== 'string') continue;
    for (const token of part.split(/[,;\s]+/)) {
      const cleaned = token.trim();
      if (!cleaned) continue;
      const key = cleaned.toLowerCase();
      if (!seen.has(key)) {
        seen.add(key);
        out.push(cleaned);
      }
    }
  }
}

/**
 * Normalizes a subscription's observed online IP(s) into a deduplicated string array.
 * Handles single `connected_ip`, comma/whitespace-separated multi-IP strings, and
 * future array fields (`online_ips` / `connected_ips`).
 */
export function extractSubscriptionOnlineIps(sub: SubscriptionIpSource): string[] {
  if (!sub) return [];
  const ips: string[] = [];
  const seen = new Set<string>();

  if (typeof sub === 'string' || isStringList(sub)) {
    appendIpTokens(sub, ips, seen);
    return ips;
  }

  appendIpTokens(sub.online_ips, ips, seen);
  appendIpTokens(sub.connected_ips, ips, seen);
  appendIpTokens(sub.connected_ip, ips, seen);
  return ips;
}

export function detectBoundChainUsesXhttp(
  sub: Schemas['SubscriptionDTO'] | undefined,
  chains: readonly Schemas['ChainDTO'][] | undefined,
  nodes: readonly Schemas['NodeDTO'][] | undefined,
): boolean {
  if (!sub || !chains || !nodes || sub.chain_ids.length === 0) return false;
  const boundChainIds = new Set(sub.chain_ids);
  const nodeById = new Map<number, Schemas['NodeDTO']>();
  for (const node of nodes) {
    nodeById.set(node.id, node);
  }

  for (const chain of chains) {
    if (!boundChainIds.has(chain.id)) continue;
    for (const hop of chain.hops) {
      if (hop.kind === 'node' && hop.node_id !== null) {
        const node = nodeById.get(hop.node_id);
        if (node && node.client_transport === 'xhttp') {
          return true;
        }
      }
    }
  }
  return false;
}
