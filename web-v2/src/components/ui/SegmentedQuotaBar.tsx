import type { SubscriptionStatus } from '../../api/types';
import { cn } from '../../lib/cn';

export interface SegmentedQuotaBarProps {
  usedBytes: number;
  limitBytes: number;
  status?: SubscriptionStatus;
  resetPeriod?: string;
  segments?: number;
  className?: string;
}

const GIB = 1024 * 1024 * 1024;

function formatBytesGiB(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 GiB';
  const gib = bytes / GIB;
  if (gib >= 100) return `${Math.round(gib)} GiB`;
  if (gib >= 10) return `${gib.toFixed(1)} GiB`;
  return `${gib.toFixed(2)} GiB`;
}

export function SegmentedQuotaBar({
  usedBytes,
  limitBytes,
  status,
  resetPeriod,
  segments = 10,
  className,
}: SegmentedQuotaBarProps) {
  const safeSegments = Math.max(8, Math.min(12, segments));
  const isUnlimited = limitBytes <= 0;
  const pct = isUnlimited ? 0 : Math.max(0, Math.min(100, Math.round((usedBytes / limitBytes) * 100)));
  const filledCount = isUnlimited ? 0 : Math.min(safeSegments, Math.round((pct / 100) * safeSegments));

  const valueText = isUnlimited
    ? `${formatBytesGiB(usedBytes)} used · Unlimited`
    : `${formatBytesGiB(usedBytes)} / ${formatBytesGiB(limitBytes)} (${pct}%)${resetPeriod ? ` · ${resetPeriod}` : ''}`;

  const getSegmentClass = (index: number): string => {
    if (isUnlimited || index >= filledCount) {
      return 'bg-[#171721] border border-white/6';
    }
    if (status === 'limited' || pct >= 95) {
      return 'bg-[#F87171]';
    }
    if (pct >= 75) {
      return 'bg-[#FBBF24]';
    }
    return index % 2 === 0 ? 'bg-[#8B6EFF]' : 'bg-[#4FD1C5]';
  };

  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div
        role="progressbar"
        aria-label="Subscription traffic quota"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct}
        aria-valuetext={valueText}
        className="grid gap-1"
        style={{ gridTemplateColumns: `repeat(${safeSegments}, minmax(0, 1fr))` }}
      >
        {Array.from({ length: safeSegments }, (_, idx) => (
          <span key={idx} className={cn('h-1.5 rounded-full', getSegmentClass(idx))} />
        ))}
      </div>
      <div className="flex items-center justify-between gap-2 text-[0.75rem]">
        <span className="type-mono-sm text-[#A0A4B8]">
          {isUnlimited
            ? `${formatBytesGiB(usedBytes)} · Unlimited`
            : `${formatBytesGiB(usedBytes)} / ${formatBytesGiB(limitBytes)} (${pct}%)`}
        </span>
        {resetPeriod ? <span className="type-meta text-[#8B8FA3]">{resetPeriod}</span> : null}
      </div>
    </div>
  );
}
