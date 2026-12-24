import { InlineAlertBanner, Pill, PillLabel, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatDateTimeUTC } from '@/modules/subscriptions';
import { useUserIpHistory } from '../hooks/useUserIpHistory';

export interface UserIpHistorySectionProps {
  userId: number;
}

export function UserIpHistorySection({ userId }: UserIpHistorySectionProps) {
  const { t } = useI18n();
  const state = useUserIpHistory(userId);

  return (
    <section
      aria-label={t('users.detail.ipHistoryAria')}
      data-testid="user-ip-history"
      className="rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 className="type-heading text-fg">{t('users.detail.ipHistoryHeading')}</h2>
        <span className="type-meta rounded-full border border-line-divider bg-elevated px-2.5 py-0.5 text-fg-secondary">
          {t('users.detail.ipHistoryCount', { count: state.total })}
        </span>
      </div>

      {state.isLoading ? (
        <Skeleton variant="card" height="80px" />
      ) : state.errorMessage ? (
        <InlineAlertBanner
          severity="error"
          message={state.errorMessage}
          action={{ label: t('common.retry'), onClick: state.retry }}
        />
      ) : state.items.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('users.detail.ipHistoryEmpty')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {state.items.map((entry) => (
            <li
              key={entry.id}
              data-testid="user-ip-history-item"
              className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-divider bg-input px-3 py-2.5"
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span translate="no" className="type-mono-sm text-fg">
                    {entry.ip}
                  </span>
                  {entry.online ? (
                    <Pill
                      size="sm"
                      icon={<span className="size-1.5 rounded-full bg-series-teal" />}
                      className="bg-teal-tint px-2 text-series-teal"
                    >
                      <PillLabel>{t('users.detail.ipHistoryOnline')}</PillLabel>
                    </Pill>
                  ) : null}
                  <span translate="no" className="type-meta text-fg-secondary">
                    {entry.subscription_name}
                  </span>
                  {entry.last_node_name ? (
                    <span translate="no" className="type-meta text-fg-muted">
                      · {entry.last_node_name}
                    </span>
                  ) : null}
                </div>
                <span className="type-meta text-fg-muted">
                  {t('users.detail.ipHistoryTimestamps', {
                    last: formatDateTimeUTC(entry.last_seen_at),
                    first: formatDateTimeUTC(entry.first_seen_at),
                  })}
                </span>
              </div>
              <span className="type-mono-sm shrink-0 text-fg-secondary">
                {t('users.detail.ipHistorySeenCount', { count: entry.seen_count })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
