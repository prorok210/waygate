import { cn } from '@/common/cn';
import { SegmentedQuotaBar, getPillLabelClass } from '@/common/ui';
import type { QuotaStatus } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatBytesCompact } from '../model/formatters';

export interface QuotaDisplayProps {
  usedBytes: number;
  limitBytes: number;
  status?: QuotaStatus;
  resetPeriod?: string;
  className?: string;
}

export function QuotaDisplay({ usedBytes, limitBytes, status, resetPeriod, className }: QuotaDisplayProps) {
  const { t } = useI18n();

  if (!Number.isFinite(limitBytes) || limitBytes <= 0) {
    const usedLabel = t('subscriptions.usedLabel', { used: formatBytesCompact(usedBytes) });
    return (
      <div className={cn('flex flex-wrap items-center gap-2', className)}>
        <span className="type-mono-sm text-fg-secondary">{usedLabel}</span>
        <span
          data-testid="unlimited-quota-pill"
          className="waygate-pill inline-flex h-5 shrink-0 items-center rounded-full border border-ok/35 bg-ok-tint px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-ok"
        >
          <span className={getPillLabelClass(t('subscriptions.unlimited'))}>
            {t('subscriptions.unlimited')}
          </span>
        </span>
        {resetPeriod ? <span className="type-meta text-fg-muted">{resetPeriod}</span> : null}
      </div>
    );
  }

  return (
    <SegmentedQuotaBar
      usedBytes={usedBytes}
      limitBytes={limitBytes}
      status={status}
      resetPeriod={resetPeriod}
      unlimitedLabel={t('subscriptions.unlimited')}
      className={className}
    />
  );
}
