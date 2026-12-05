import { StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { UserIpActivityEntry } from '../model/ipActivity';

export interface UserIpActivityEntryItemProps {
  entry: UserIpActivityEntry;
  layout: 'stacked' | 'inline';
  testId: string;
}

export function UserIpActivityEntryItem({ entry, layout, testId }: UserIpActivityEntryItemProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const subscriptionLabel = entry.subscriptionName ?? t('users.detail.ipActivityUnattributed');

  const dot = <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />;
  const statusBadge = entry.subscriptionStatus ? (
    <StatusBadge variant={entry.subscriptionStatus} label={statusLabel(entry.subscriptionStatus)} size="sm" />
  ) : null;

  if (layout === 'stacked') {
    return (
      <li
        data-testid={testId}
        className="flex items-center justify-between gap-2.5 rounded-sm px-2 py-1.5 hover:bg-elevated-hover"
      >
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="inline-flex items-center gap-1.5">
            {dot}
            <span translate="no" className="type-mono-sm truncate text-series-teal">
              {entry.ip}
            </span>
          </span>
          <span translate="no" className="type-meta truncate pl-3 text-fg-secondary">
            {subscriptionLabel}
          </span>
        </div>
        {statusBadge}
      </li>
    );
  }

  return (
    <li
      data-testid={testId}
      className="flex items-center justify-between gap-2 rounded-sm border border-line-divider bg-input px-2.5 py-1.5"
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        {dot}
        <span translate="no" className="type-mono-sm shrink-0 text-series-teal">
          {entry.ip}
        </span>
        <span translate="no" className="type-meta min-w-0 truncate text-fg-secondary">
          {subscriptionLabel}
        </span>
      </div>
      {statusBadge}
    </li>
  );
}
