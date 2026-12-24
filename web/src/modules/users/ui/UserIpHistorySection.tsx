import { useI18n } from '@/i18n';
import { IpHistoryList } from '@/modules/subscriptions';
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

      <IpHistoryList
        items={state.items}
        isLoading={state.isLoading}
        errorMessage={state.errorMessage}
        retry={state.retry}
        hasMore={state.hasMore}
        loadingMore={state.loadingMore}
        onLoadMore={state.loadMore}
        showSubscriptionName
        itemTestId="user-ip-history-item"
        skeletonHeight="80px"
        labels={{
          empty: t('users.detail.ipHistoryEmpty'),
          retry: t('common.retry'),
          online: t('users.detail.ipHistoryOnline'),
          loadMore: t('users.detail.ipHistoryLoadMore'),
          formatSeenCount: (count) => t('users.detail.ipHistorySeenCount', { count }),
          formatTimestamps: (last, first) => t('users.detail.ipHistoryTimestamps', { last, first }),
        }}
      />
    </section>
  );
}
