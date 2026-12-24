import { InlineAlertBanner, Pill, PillLabel, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSubscriptionIpHistory } from '../hooks/useSubscriptionIpHistory';
import { formatDateTimeUTC } from '../model/formatters';

export interface SubscriptionIpHistorySectionProps {
  subscriptionId: number | null;
  open: boolean;
}

export function SubscriptionIpHistorySection({ subscriptionId, open }: SubscriptionIpHistorySectionProps) {
  const { t } = useI18n();
  const state = useSubscriptionIpHistory(subscriptionId, open);

  return (
    <section
      aria-label={t('subscriptions.deliveryDrawer.ipHistoryAria')}
      data-testid="subscription-ip-history"
      className="rounded-lg border border-line-hairline bg-surface p-4"
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="type-heading text-fg">
          {t('subscriptions.deliveryDrawer.ipHistoryHeading', { count: state.total })}
        </h3>
      </div>

      {state.isLoading ? (
        <Skeleton variant="card" height="72px" />
      ) : state.errorMessage ? (
        <InlineAlertBanner
          severity="error"
          message={state.errorMessage}
          action={{ label: t('common.retry'), onClick: state.retry }}
        />
      ) : state.items.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('subscriptions.deliveryDrawer.ipHistoryEmpty')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {state.items.map((entry) => (
            <li
              key={entry.id}
              data-testid="subscription-ip-history-item"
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
                      <PillLabel>{t('subscriptions.deliveryDrawer.ipHistoryOnline')}</PillLabel>
                    </Pill>
                  ) : null}
                  {entry.last_node_name ? (
                    <span translate="no" className="type-meta text-fg-secondary">
                      {t('subscriptions.deliveryDrawer.ipHistoryNodeLabel', { node: entry.last_node_name })}
                    </span>
                  ) : null}
                </div>
                <span className="type-meta text-fg-muted">
                  {t('subscriptions.deliveryDrawer.ipHistoryTimestamps', {
                    last: formatDateTimeUTC(entry.last_seen_at),
                    first: formatDateTimeUTC(entry.first_seen_at),
                  })}
                </span>
              </div>
              <span className="type-mono-sm shrink-0 text-fg-secondary">
                {t('subscriptions.deliveryDrawer.ipHistorySeenCount', { count: entry.seen_count })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
