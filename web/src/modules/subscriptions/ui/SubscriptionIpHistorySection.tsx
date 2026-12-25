import { useI18n } from '@/i18n';
import { useSubscriptionIpHistory } from '../hooks/useSubscriptionIpHistory';
import { IpHistoryList } from './IpHistoryList';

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

      <IpHistoryList
        items={state.items}
        isLoading={state.isLoading}
        errorMessage={state.errorMessage}
        retry={state.retry}
        hasMore={state.hasMore}
        loadingMore={state.loadingMore}
        onLoadMore={state.loadMore}
        itemTestId="subscription-ip-history-item"
        skeletonHeight="72px"
        labels={{
          empty: t('subscriptions.deliveryDrawer.ipHistoryEmpty'),
          retry: t('common.retry'),
          online: t('subscriptions.deliveryDrawer.ipHistoryOnline'),
          loadMore: t('subscriptions.deliveryDrawer.ipHistoryLoadMore'),
          formatNode: (node) => t('subscriptions.deliveryDrawer.ipHistoryNodeLabel', { node }),
          formatSeenCount: (count) => t('subscriptions.deliveryDrawer.ipHistorySeenCount', { count }),
          formatTimestamps: (last, first) =>
            t('subscriptions.deliveryDrawer.ipHistoryTimestamps', { last, first }),
        }}
      />
    </section>
  );
}
