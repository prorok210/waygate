import { cn } from '@/common/cn';
import { HoverPopover, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { UserIpActivityEntry } from '../model/ipActivity';

export interface UserIpActivityCellProps {
  entries: readonly UserIpActivityEntry[];
  className?: string;
}

export function UserIpActivityCell({ entries, className }: UserIpActivityCellProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  if (entries.length === 0) {
    return <span className={cn('type-meta text-fg-muted', className)}>{t('users.offline')}</span>;
  }

  const [first, ...remaining] = entries;
  if (!first) {
    return <span className={cn('type-meta text-fg-muted', className)}>{t('users.offline')}</span>;
  }

  return (
    <div data-testid="user-ip-activity" className={cn('inline-flex max-w-full items-center', className)}>
      <HoverPopover
        openDelay={120}
        closeDelay={150}
        contentTestId="user-ip-activity-popover"
        contentClassName="w-[340px] max-w-[calc(100vw-24px)]"
        onContentClick={(e) => e.stopPropagation()}
        trigger={
          <button
            type="button"
            data-testid="user-ip-activity-trigger"
            onClick={(e) => e.stopPropagation()}
            className="group/ip waygate-touch-target inline-flex max-w-full cursor-pointer flex-wrap items-center gap-1.5 rounded-full text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <span className="sr-only">{t('users.columns.ipActivity')}: </span>
            <span
              data-testid="user-ip-activity-primary"
              className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-series-teal/30 bg-teal-tint px-2.5 py-0.5 whitespace-nowrap transition-[border-color,background-color] duration-150 ease-out group-hover/ip:border-series-teal/60"
            >
              <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
              <span translate="no" className="type-mono-sm max-w-[190px] truncate text-series-teal">
                {first.ip}
              </span>
            </span>

            {remaining.length > 0 ? (
              <span
                data-testid="user-ip-activity-more"
                className="type-mono-sm inline-flex items-center rounded-full border border-line-hairline bg-input px-2 py-0.5 whitespace-nowrap text-fg-secondary transition-[border-color,color] duration-150 ease-out group-hover/ip:border-line-control group-hover/ip:text-fg"
              >
                {t('users.ipActivityMore', { count: remaining.length })}
              </span>
            ) : null}
          </button>
        }
      >
        <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
          <span className="type-header text-fg-secondary">{t('users.ipActivityPopoverHeading')}</span>
          <span className="type-mono-sm text-fg-muted">{entries.length}</span>
        </div>
        <ul
          tabIndex={entries.length > 4 ? 0 : undefined}
          className={cn(
            'flex flex-col gap-1',
            entries.length > 4 &&
              'max-h-60 overflow-y-auto rounded-sm focus-visible:outline-2 focus-visible:outline-focus-ring',
          )}
        >
          {entries.map((entry) => (
            <li
              key={`${entry.ip}-${entry.subscriptionId ?? 'user'}`}
              data-testid="user-ip-activity-popover-item"
              className="flex items-center justify-between gap-2.5 rounded-sm px-2 py-1.5 hover:bg-elevated-hover"
            >
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="inline-flex items-center gap-1.5">
                  <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
                  <span translate="no" className="type-mono-sm truncate text-series-teal">
                    {entry.ip}
                  </span>
                </span>
                <span translate="no" className="type-meta truncate pl-3 text-fg-secondary">
                  {entry.subscriptionName ?? t('users.detail.ipActivityUnattributed')}
                </span>
              </div>
              {entry.subscriptionStatus ? (
                <StatusBadge
                  variant={entry.subscriptionStatus}
                  label={statusLabel(entry.subscriptionStatus)}
                  size="sm"
                />
              ) : null}
            </li>
          ))}
        </ul>
      </HoverPopover>
    </div>
  );
}
