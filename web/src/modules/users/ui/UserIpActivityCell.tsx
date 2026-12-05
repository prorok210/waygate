import { cn } from '@/common/cn';
import { getPillLabelClass } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { UserIpActivityEntry } from '../model/ipActivity';

export interface UserIpActivityCellProps {
  entries: readonly UserIpActivityEntry[];
  className?: string;
}

export function UserIpActivityCell({ entries, className }: UserIpActivityCellProps) {
  const { t } = useI18n();

  if (entries.length === 0) {
    return <span className={cn('type-meta text-fg-muted', className)}>{t('users.offline')}</span>;
  }

  const [first, ...remaining] = entries;
  if (!first) {
    return <span className={cn('type-meta text-fg-muted', className)}>{t('users.offline')}</span>;
  }

  const remainingSummary = remaining
    .map((entry) => (entry.subscriptionName ? `${entry.ip} — ${entry.subscriptionName}` : entry.ip))
    .join(', ');

  const moreLabel = remaining.length > 0 ? t('users.ipActivityMore', { count: remaining.length }) : '';

  return (
    <div data-testid="user-ip-activity" className={cn('flex flex-wrap items-center gap-1.5', className)}>
      <span
        data-testid="user-ip-activity-primary"
        className="waygate-pill inline-flex h-6 max-w-[260px] items-center gap-1.5 rounded-full border border-series-teal/30 bg-teal-tint px-2.5 leading-none whitespace-nowrap"
      >
        <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
        <span
          translate="no"
          className={cn(
            'mono text-[0.75rem] leading-none font-medium text-series-teal',
            getPillLabelClass(first.ip),
          )}
        >
          {first.ip}
        </span>
        {first.subscriptionName ? (
          <>
            <span aria-hidden="true" className="text-[0.75rem] leading-none font-medium text-fg-muted">
              —
            </span>
            <span
              translate="no"
              className={cn(
                'truncate text-[0.75rem] leading-none font-medium text-fg',
                getPillLabelClass(first.subscriptionName),
              )}
            >
              {first.subscriptionName}
            </span>
          </>
        ) : null}
      </span>

      {remaining.length > 0 ? (
        <span
          data-testid="user-ip-activity-more"
          title={remainingSummary}
          className="waygate-pill mono inline-flex h-6 items-center rounded-full border border-line-hairline bg-input px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary"
        >
          <span className={getPillLabelClass(moreLabel)}>{moreLabel}</span>
        </span>
      ) : null}
    </div>
  );
}
