const GIB = 1024 * 1024 * 1024;

export interface FormattedBitsPerSec {
  value: string;
  unit: 'bps' | 'Kbps' | 'Mbps' | 'Gbps';
  numericMbps: number;
  formatted: string;
}

const THROUGHPUT_TIERS: readonly {
  unit: 'bps' | 'Kbps' | 'Mbps' | 'Gbps';
  divisor: number;
  nextMin: number;
  decimals: number;
}[] = [
  { unit: 'bps', divisor: 1, nextMin: 1_000, decimals: 0 },
  { unit: 'Kbps', divisor: 1_000, nextMin: 1_000_000, decimals: 1 },
  { unit: 'Mbps', divisor: 1_000_000, nextMin: 1_000_000_000, decimals: 1 },
  { unit: 'Gbps', divisor: 1_000_000_000, nextMin: Number.POSITIVE_INFINITY, decimals: 2 },
];

function selectThroughputTier(bpsRef: number) {
  return (
    THROUGHPUT_TIERS.find((tier) => bpsRef < tier.nextMin) ?? THROUGHPUT_TIERS[THROUGHPUT_TIERS.length - 1]!
  );
}

export function formatBitsPerSec(bps: number): FormattedBitsPerSec {
  if (!Number.isFinite(bps) || bps <= 0) {
    return { value: '0.0', unit: 'Mbps', numericMbps: 0, formatted: '0.0 Mbps' };
  }

  const numericMbps = bps / 1_000_000;
  const tier = selectThroughputTier(bps);
  const val = tier.decimals === 0 ? `${Math.round(bps)}` : (bps / tier.divisor).toFixed(tier.decimals);
  return { value: val, unit: tier.unit, numericMbps, formatted: `${val} ${tier.unit}` };
}

export function formatThroughputBitsPerSec(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) {
    return '0 bps';
  }
  return formatBitsPerSec(bps).formatted;
}

export function formatThroughputAxisTick(bps: number, scaleMaxBps?: number): string {
  if (!Number.isFinite(bps) || bps <= 0) {
    return '0';
  }
  const ref =
    scaleMaxBps !== undefined && Number.isFinite(scaleMaxBps) && scaleMaxBps > 0 ? scaleMaxBps : bps;
  const tier = selectThroughputTier(ref);
  if (tier.decimals === 0) {
    return `${Math.round(bps)} bps`;
  }
  const val = bps / tier.divisor;
  return `${val >= 100 ? Math.round(val) : val.toFixed(tier.decimals)} ${tier.unit}`;
}

export type BinaryByteUnit = 'B' | 'KiB' | 'MiB' | 'GiB' | 'TiB';

export interface FormattedBytesParts {
  value: string;
  unit: string;
  formatted: string;
}

const BYTES_TIERS: readonly {
  unit: BinaryByteUnit;
  ruUnit: string;
  base: number;
  nextMin: number;
}[] = [
  { unit: 'B', ruUnit: 'Б', base: 1, nextMin: 1024 },
  { unit: 'KiB', ruUnit: 'КиБ', base: 1024, nextMin: 1024 ** 2 },
  { unit: 'MiB', ruUnit: 'МиБ', base: 1024 ** 2, nextMin: 1024 ** 3 },
  { unit: 'GiB', ruUnit: 'ГиБ', base: 1024 ** 3, nextMin: 1024 ** 4 },
  { unit: 'TiB', ruUnit: 'ТиБ', base: 1024 ** 4, nextMin: Number.POSITIVE_INFINITY },
];

export function formatBinaryUnit(unit: BinaryByteUnit, lang: 'en' | 'ru' = 'en'): string {
  if (lang !== 'ru') return unit;
  return BYTES_TIERS.find((t) => t.unit === unit)?.ruUnit ?? unit;
}

function selectBinaryBytesTier(bytesRef: number) {
  return BYTES_TIERS.find((tier) => bytesRef < tier.nextMin) ?? BYTES_TIERS[BYTES_TIERS.length - 1]!;
}

function formatScaledBinaryValue(bytes: number, tier: (typeof BYTES_TIERS)[number]): string {
  if (tier.base === 1) {
    return `${Math.round(bytes)}`;
  }
  const val = bytes / tier.base;
  return val >= 100 ? `${Math.round(val)}` : val.toFixed(1);
}

export function formatBytesParts(bytes: number, lang: 'en' | 'ru' = 'en'): FormattedBytesParts {
  const zeroUnit = formatBinaryUnit('B', lang);
  if (!Number.isFinite(bytes) || bytes < 0) {
    return { value: '0', unit: zeroUnit, formatted: `0 ${zeroUnit}` };
  }
  const tier = selectBinaryBytesTier(bytes);
  const value = formatScaledBinaryValue(bytes, tier);
  const unit = formatBinaryUnit(tier.unit, lang);
  return { value, unit, formatted: `${value} ${unit}` };
}

export function formatBytes(bytes: number, lang: 'en' | 'ru' = 'en'): string {
  return formatBytesParts(bytes, lang).formatted;
}

export function formatBytesAxisTick(bytes: number, scaleMaxBytes?: number, lang: 'en' | 'ru' = 'en'): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0';
  }
  const ref =
    scaleMaxBytes !== undefined && Number.isFinite(scaleMaxBytes) && scaleMaxBytes > 0
      ? scaleMaxBytes
      : bytes;
  const tier = selectBinaryBytesTier(ref);
  return `${formatScaledBinaryValue(bytes, tier)} ${formatBinaryUnit(tier.unit, lang)}`;
}

export function formatPercentAxisTick(value: number): string {
  return !Number.isFinite(value) || value === 0 ? '0' : `${Math.round(value)}%`;
}

export interface SignedDeltaSummary {
  text: string;
  direction: 'up' | 'down' | 'flat';
}

export function formatSignedUnitDelta(delta: number, formatMagnitude: (absValue: number) => string): string {
  if (!Number.isFinite(delta)) {
    return '—';
  }
  const absFormatted = formatMagnitude(Math.abs(delta));
  const zeroFormatted = formatMagnitude(0);
  if (delta === 0 || absFormatted === zeroFormatted) {
    return zeroFormatted;
  }
  return delta > 0 ? `+${absFormatted}` : `-${absFormatted}`;
}

export function classifySignedDelta(
  delta: number | null | undefined,
  deltaFormatter: (delta: number) => string,
): SignedDeltaSummary | null {
  if (delta === null || delta === undefined || !Number.isFinite(delta)) {
    return null;
  }
  const text = deltaFormatter(delta);
  if (delta > 0 && text.startsWith('+')) {
    return { text, direction: 'up' };
  }
  if (delta < 0 && text.startsWith('-')) {
    return { text, direction: 'down' };
  }
  return { text, direction: 'flat' };
}

export function formatBytesGiB(
  bytes: number,
  options?: { zeroLabel?: string; highPrecisionUnderTen?: boolean; lang?: 'en' | 'ru' },
): string {
  const unit = formatBinaryUnit('GiB', options?.lang ?? 'en');
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return options?.zeroLabel ?? `0.0 ${unit}`;
  }
  const gib = bytes / GIB;
  if (gib >= 100) return `${Math.round(gib)} ${unit}`;
  if (options?.highPrecisionUnderTen && gib < 10) return `${gib.toFixed(2)} ${unit}`;
  return `${gib.toFixed(1)} ${unit}`;
}

export function formatBps(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec < 0) return '0 bps';
  const mbps = (bytesPerSec * 8) / 1_000_000;
  if (mbps >= 1000) return `${(mbps / 1000).toFixed(2)} Gbps`;
  if (mbps >= 1) return `${mbps.toFixed(1)} Mbps`;
  const kbps = (bytesPerSec * 8) / 1000;
  return `${kbps.toFixed(0)} Kbps`;
}

export function formatUptime(seconds: number, lang: 'en' | 'ru' = 'en'): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '—';
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const dUnit = lang === 'ru' ? 'д' : 'd';
  const hUnit = lang === 'ru' ? 'ч' : 'h';
  const mUnit = lang === 'ru' ? 'м' : 'm';
  if (days > 0) return `${days}${dUnit} ${hours}${hUnit}`;
  if (hours > 0) return `${hours}${hUnit} ${mins}${mUnit}`;
  return `${mins}${mUnit}`;
}

function toValidDate(tsSecOrIso: number | string | null | undefined): Date | null {
  if (tsSecOrIso === null || tsSecOrIso === undefined || tsSecOrIso === '') {
    return null;
  }
  let date: Date;
  if (typeof tsSecOrIso === 'number') {
    if (!Number.isFinite(tsSecOrIso)) return null;
    const ms = tsSecOrIso < 1_000_000_000_000 ? tsSecOrIso * 1000 : tsSecOrIso;
    date = new Date(ms);
  } else {
    date = new Date(tsSecOrIso);
  }
  return Number.isNaN(date.getTime()) ? null : date;
}

export function formatUtcTime(tsSecOrIso: number | string, includeSeconds = false): string {
  const date = toValidDate(tsSecOrIso);
  if (!date) return '--:-- UTC';

  const hh = String(date.getUTCHours()).padStart(2, '0');
  const mm = String(date.getUTCMinutes()).padStart(2, '0');
  if (!includeSeconds) {
    return `${hh}:${mm} UTC`;
  }
  const ss = String(date.getUTCSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss} UTC`;
}

export function formatUtcTimestamp(iso: string | null | undefined): string {
  if (!iso) return '—';
  const d = toValidDate(iso);
  if (!d) return iso;
  return `${d.toISOString().replace('T', ' ').slice(0, 19)} UTC`;
}

export interface SplitUtcTimestamp {
  date: string;
  time?: string;
}

export function splitUtcTimestamp(iso: string | null | undefined, fallback = '—'): SplitUtcTimestamp {
  if (!iso) return { date: fallback };
  const d = toValidDate(iso);
  if (!d) return { date: iso };
  const str = d.toISOString();
  return {
    date: str.slice(0, 10),
    time: `${str.slice(11, 19)} UTC`,
  };
}

export function formatDateTime(iso: string | null | undefined): string {
  return formatUtcTimestamp(iso);
}

export function formatRelativeTime(
  tsSecOrIso: number | string | null | undefined,
  nowMs: number = Date.now(),
  lang: 'en' | 'ru' = 'en',
): string {
  const date = toValidDate(tsSecOrIso);
  if (!date) return '—';

  const diffSec = Math.max(0, Math.floor((nowMs - date.getTime()) / 1000));
  if (lang === 'ru') {
    if (diffSec < 10) return 'только что';
    if (diffSec < 60) return `${diffSec}с назад`;
    const diffMin = Math.floor(diffSec / 60);
    if (diffMin < 60) return `${diffMin}м назад`;
    const diffHr = Math.floor(diffMin / 60);
    if (diffHr < 24) return `${diffHr}ч назад`;
    const diffDays = Math.floor(diffHr / 24);
    return `${diffDays}д назад`;
  }
  if (diffSec < 10) return 'just now';
  if (diffSec < 60) return `${diffSec}s ago`;
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDays = Math.floor(diffHr / 24);
  return `${diffDays}d ago`;
}

/**
 * Formats a host and optional port following RFC 3986 / Go `net.JoinHostPort` semantics.
 * Bare IPv6 literals (containing `:` and not already wrapped in `[...]`) are enclosed in
 * square brackets when a port is present; IPv4 addresses and hostnames remain unbracketed.
 */
export function formatHostPort(
  host: string | null | undefined,
  port?: number | string | null | undefined,
): string {
  const trimmedHost = (host ?? '').trim();
  if (!trimmedHost) return '';

  const rawPort =
    typeof port === 'number'
      ? Number.isInteger(port) && port > 0 && port <= 65535
        ? String(port)
        : ''
      : typeof port === 'string'
        ? (() => {
            const trimmedPort = port.trim();
            if (!/^[1-9]\d{0,4}$/.test(trimmedPort)) return '';
            const parsed = Number(trimmedPort);
            return parsed >= 1 && parsed <= 65535 ? trimmedPort : '';
          })()
        : '';

  if (!rawPort) {
    return trimmedHost;
  }

  const alreadyBracketed = trimmedHost.startsWith('[') && trimmedHost.endsWith(']');
  const formattedHost = trimmedHost.includes(':') && !alreadyBracketed ? `[${trimmedHost}]` : trimmedHost;
  return `${formattedHost}:${rawPort}`;
}
