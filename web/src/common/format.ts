const GIB = 1024 * 1024 * 1024;

export interface FormattedBitsPerSec {
  value: string;
  unit: 'bps' | 'Kbps' | 'Mbps' | 'Gbps';
  numericMbps: number;
  formatted: string;
}

export function formatBitsPerSec(bps: number): FormattedBitsPerSec {
  if (!Number.isFinite(bps) || bps <= 0) {
    return { value: '0.0', unit: 'Mbps', numericMbps: 0, formatted: '0.0 Mbps' };
  }

  const numericMbps = bps / 1_000_000;

  if (bps < 1_000) {
    const val = `${Math.round(bps)}`;
    return { value: val, unit: 'bps', numericMbps, formatted: `${val} bps` };
  }

  if (bps < 1_000_000) {
    const val = (bps / 1_000).toFixed(1);
    return { value: val, unit: 'Kbps', numericMbps, formatted: `${val} Kbps` };
  }

  if (bps < 1_000_000_000) {
    const val = (bps / 1_000_000).toFixed(1);
    return { value: val, unit: 'Mbps', numericMbps, formatted: `${val} Mbps` };
  }

  const val = (bps / 1_000_000_000).toFixed(2);
  return { value: val, unit: 'Gbps', numericMbps, formatted: `${val} Gbps` };
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let val = bytes / 1024;
  let unitIdx = 0;
  while (val >= 1024 && unitIdx < units.length - 1) {
    val /= 1024;
    unitIdx += 1;
  }
  return `${val.toFixed(val >= 100 ? 0 : 1)} ${units[unitIdx]}`;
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
