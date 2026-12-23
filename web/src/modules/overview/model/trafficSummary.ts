import type { Schemas } from '@/api/types';
import { formatBytes } from '@/common/format';

export interface OverviewTrafficSummary {
  totalUsedBytes: number;
  activeUsedBytes: number;
  inactiveUsedBytes: number;
  totalCount: number;
  usedValue: string;
  usedUnit: string;
  usedFormatted: string;
  activeUsedFormatted: string;
  inactiveUsedFormatted: string;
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

export function computeTrafficSummary(
  subscriptions: readonly Schemas['SubscriptionDTO'][],
  lang: 'en' | 'ru' = 'en',
): OverviewTrafficSummary {
  let totalUsedBytes = 0;
  let activeUsedBytes = 0;
  let inactiveUsedBytes = 0;

  for (const sub of subscriptions) {
    const used = sanitizeBytes(sub.traffic_used_bytes);
    totalUsedBytes += used;

    if (sub.status === 'active') {
      activeUsedBytes += used;
    } else {
      inactiveUsedBytes += used;
    }
  }

  const usedFormatted = formatBytes(totalUsedBytes, lang);
  const { value: usedValue, unit: usedUnit } = splitFormattedBytes(usedFormatted);

  return {
    totalUsedBytes,
    activeUsedBytes,
    inactiveUsedBytes,
    totalCount: subscriptions.length,
    usedValue,
    usedUnit,
    usedFormatted,
    activeUsedFormatted: formatBytes(activeUsedBytes, lang),
    inactiveUsedFormatted: formatBytes(inactiveUsedBytes, lang),
  };
}
