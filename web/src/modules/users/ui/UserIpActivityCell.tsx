import { cn } from '@/common/cn';
import { Pill, PillLabel } from '@/common/ui';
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
      <Pill
        size="md"
        data-testid="user-ip-activity-primary"
        truncate
        icon={<span className="size-1.5 rounded-full bg-series-teal" />}
        className="max-w-[260px] border-series-teal/30 bg-teal-tint"
      >
        <PillLabel translate="no" className="mono text-series-teal">
          {first.ip}
        </PillLabel>
        {first.subscriptionName ? (
          <>
            <span aria-hidden="true" className="text-fg-muted">
              —
            </span>
            <PillLabel translate="no" truncate className="text-fg">
              {first.subscriptionName}
            </PillLabel>
          </>
        ) : null}
      </Pill>

      {remaining.length > 0 ? (
        <Pill
          size="md"
          data-testid="user-ip-activity-more"
          title={remainingSummary}
          className="mono border-line-hairline bg-input px-2 text-fg-secondary"
        >
          {moreLabel}
        </Pill>
      ) : null}
    </div>
  );
}
