import type { SubscriptionDTO } from '@/api/types';
import { formatBytes } from '@/common/format';

export interface OverviewTrafficSummary {
  totalUsedBytes: number;
  activeUsedBytes: number;
  meteredUsedBytes: number;
  totalLimitBytes: number;
  totalCount: number;
  meteredCount: number;
  unlimitedCount: number;
  quotaPct: number | null;
  usedValue: string;
  usedUnit: string;
  usedFormatted: string;
  activeUsedFormatted: string;
  totalLimitFormatted: string | null;
}

function splitFormattedBytes(formatted: string): { value: string; unit: string } {
  const spaceIdx = formatted.lastIndexOf(' ');
  if (spaceIdx <= 0) {
    return { value: formatted, unit: '' };
  }
  return {
    value: formatted.slice(0, spaceIdx),
    unit: formatted.slice(spaceIdx + 1),
  };
}

function sanitizeBytes(raw: number): number {
  return Number.isFinite(raw) && raw > 0 ? raw : 0;
}

export function computeTrafficSummary(subscriptions: readonly SubscriptionDTO[]): OverviewTrafficSummary {
  let totalUsedBytes = 0;
  let activeUsedBytes = 0;
  let meteredUsedBytes = 0;
  let totalLimitBytes = 0;
  let meteredCount = 0;
  let unlimitedCount = 0;

  for (const sub of subscriptions) {
    const used = sanitizeBytes(sub.traffic_used_bytes);
    const limit = sanitizeBytes(sub.traffic_limit_bytes);

    totalUsedBytes += used;
    if (sub.status === 'active') {
      activeUsedBytes += used;
    }

    if (limit > 0) {
      meteredCount += 1;
      totalLimitBytes += limit;
      meteredUsedBytes += used;
    } else {
      unlimitedCount += 1;
    }
  }

  const usedFormatted = formatBytes(totalUsedBytes);
  const { value: usedValue, unit: usedUnit } = splitFormattedBytes(usedFormatted);
  const quotaPct =
    totalLimitBytes > 0 ? Math.min(999, Math.round((meteredUsedBytes / totalLimitBytes) * 100)) : null;

  return {
    totalUsedBytes,
    activeUsedBytes,
    meteredUsedBytes,
    totalLimitBytes,
    totalCount: subscriptions.length,
    meteredCount,
    unlimitedCount,
    quotaPct,
    usedValue,
    usedUnit,
    usedFormatted,
    activeUsedFormatted: formatBytes(activeUsedBytes),
    totalLimitFormatted: totalLimitBytes > 0 ? formatBytes(totalLimitBytes) : null,
  };
}
