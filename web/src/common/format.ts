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

export interface FormattedBytesParts {
  value: string;
  unit: 'B' | 'KiB' | 'MiB' | 'GiB' | 'TiB';
  formatted: string;
}

export function formatBytesParts(bytes: number): FormattedBytesParts {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return { value: '0', unit: 'B', formatted: '0 B' };
  }
  if (bytes < 1024) {
    const val = `${Math.round(bytes)}`;
    return { value: val, unit: 'B', formatted: `${val} B` };
  }
  const units: readonly ('KiB' | 'MiB' | 'GiB' | 'TiB')[] = ['KiB', 'MiB', 'GiB', 'TiB'];
  let val = bytes / 1024;
  let unitIdx = 0;
  while (val >= 1024 && unitIdx < units.length - 1) {
    val /= 1024;
    unitIdx += 1;
  }
  const valueStr = val.toFixed(val >= 100 ? 0 : 1);
  const unit = units[unitIdx]!;
  return { value: valueStr, unit, formatted: `${valueStr} ${unit}` };
}

export function formatBytes(bytes: number): string {
  return formatBytesParts(bytes).formatted;
}

export function formatBytesAxisTick(bytes: number, scaleMaxBytes?: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0';
  }
  const ref =
    scaleMaxBytes !== undefined && Number.isFinite(scaleMaxBytes) && scaleMaxBytes > 0
      ? scaleMaxBytes
      : bytes;
  const k = 1024;
  if (ref < k) {
    return `${Math.round(bytes)} B`;
  }
  const tiers: readonly { unit: 'KiB' | 'MiB' | 'GiB' | 'TiB'; base: number; next: number }[] = [
    { unit: 'KiB', base: k, next: k ** 2 },
    { unit: 'MiB', base: k ** 2, next: k ** 3 },
    { unit: 'GiB', base: k ** 3, next: k ** 4 },
    { unit: 'TiB', base: k ** 4, next: Number.POSITIVE_INFINITY },
  ];
  const tier = tiers.find((entry) => ref < entry.next) ?? tiers[tiers.length - 1]!;
  const val = bytes / tier.base;
  return `${val >= 100 ? Math.round(val) : val.toFixed(1)} ${tier.unit}`;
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
  options?: { zeroLabel?: string; highPrecisionUnderTen?: boolean },
): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return options?.zeroLabel ?? '0.0 GiB';
  }
  const gib = bytes / GIB;
  if (gib >= 100) return `${Math.round(gib)} GiB`;
  if (options?.highPrecisionUnderTen && gib < 10) return `${gib.toFixed(2)} GiB`;
  return `${gib.toFixed(1)} GiB`;
}

export function formatBps(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec < 0) return '0 bps';
  const mbps = (bytesPerSec * 8) / 1_000_000;
  if (mbps >= 1000) return `${(mbps / 1000).toFixed(2)} Gbps`;
  if (mbps >= 1) return `${mbps.toFixed(1)} Mbps`;
  const kbps = (bytesPerSec * 8) / 1000;
  return `${kbps.toFixed(0)} Kbps`;
}

export function formatUptime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '—';
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${mins}m`;
  return `${mins}m`;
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

export function formatDateTime(iso: string | null | undefined): string {
  return formatUtcTimestamp(iso);
}

export function formatRelativeTime(
  tsSecOrIso: number | string | null | undefined,
  nowMs: number = Date.now(),
): string {
  const date = toValidDate(tsSecOrIso);
  if (!date) return '—';

  const diffSec = Math.max(0, Math.floor((nowMs - date.getTime()) / 1000));
  if (diffSec < 10) return 'just now';
  if (diffSec < 60) return `${diffSec}s ago`;
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDays = Math.floor(diffHr / 24);
  return `${diffDays}d ago`;
}
