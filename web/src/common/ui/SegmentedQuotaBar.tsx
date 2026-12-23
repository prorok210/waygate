import { cn } from '@/common/cn';
import { formatBytesGiB } from '@/common/format';

export type QuotaStatus = 'active' | 'limited' | 'expired' | 'disabled' | string;

export interface SegmentedQuotaBarProps {
  usedBytes: number;
  limitBytes: number;
  status?: QuotaStatus;
  resetPeriod?: string;
  segments?: number;
  unlimitedLabel?: string;
  usedLabel?: string;
  unitLang?: 'en' | 'ru';
  ariaLabel?: string;
  className?: string;
}

export function SegmentedQuotaBar({
  usedBytes,
  limitBytes,
  status,
  resetPeriod,
  segments = 10,
  unlimitedLabel = 'Unlimited',
  usedLabel = 'used',
  unitLang = 'en',
  ariaLabel = 'Subscription traffic quota',
  className,
}: SegmentedQuotaBarProps) {
  const safeSegments = Math.max(8, Math.min(12, segments));
  const isUnlimited = limitBytes <= 0;
  const pct = isUnlimited ? 0 : Math.max(0, Math.min(100, Math.round((usedBytes / limitBytes) * 100)));
  const filledCount = isUnlimited ? 0 : Math.min(safeSegments, Math.round((pct / 100) * safeSegments));

  const zeroLabel = unitLang === 'ru' ? '0 ГиБ' : '0 GiB';
  const usedFormatted = formatBytesGiB(usedBytes, {
    zeroLabel,
    highPrecisionUnderTen: true,
    lang: unitLang,
  });
  const limitFormatted = formatBytesGiB(limitBytes, {
    zeroLabel,
    highPrecisionUnderTen: true,
    lang: unitLang,
  });

  const valueText = isUnlimited
    ? `${usedFormatted} ${usedLabel} · ${unlimitedLabel}`
    : `${usedFormatted} / ${limitFormatted} (${pct}%)${resetPeriod ? ` · ${resetPeriod}` : ''}`;

  const getSegmentClass = (index: number): string => {
    if (isUnlimited || index >= filledCount) {
      return 'bg-elevated border border-line-divider';
    }
    if (status === 'limited' || pct >= 95) {
      return 'bg-crit';
    }
    if (pct >= 75) {
      return 'bg-warn';
    }
    return 'bg-accent-signal';
  };

  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div
        role="progressbar"
        aria-label={ariaLabel}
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
      <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5 text-[0.75rem]">
        <span className="type-mono-sm text-fg-secondary xl:whitespace-nowrap">
          {isUnlimited
            ? `${usedFormatted} · ${unlimitedLabel}`
            : `${usedFormatted} / ${limitFormatted} (${pct}%)`}
        </span>
        {resetPeriod ? (
          <span className="type-meta whitespace-nowrap text-fg-muted">{resetPeriod}</span>
        ) : null}
      </div>
    </div>
  );
}
