import { cn } from '@/common/cn';
import { Pill, SegmentedQuotaBar } from '@/common/ui';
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
  const { t, lang } = useI18n();

  if (!Number.isFinite(limitBytes) || limitBytes <= 0) {
    const usedLabel = t('subscriptions.usedLabel', { used: formatBytesCompact(usedBytes, lang) });
    return (
      <div className={cn('flex flex-wrap items-center gap-2', className)}>
        <span className="type-mono-sm text-fg-secondary">{usedLabel}</span>
        <Pill size="sm" data-testid="unlimited-quota-pill" className="bg-ok-tint text-ok">
          {t('subscriptions.unlimited')}
        </Pill>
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
      unitLang={lang}
      unlimitedLabel={t('subscriptions.unlimited')}
      ariaLabel={t('subscriptions.deliveryDrawer.quotaAriaLabel')}
      className={className}
    />
  );
}
