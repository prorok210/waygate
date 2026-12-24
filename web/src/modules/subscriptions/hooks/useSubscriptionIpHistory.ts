import { useInfiniteQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { subscriptionsKeys } from '@/api/queryKeys';
import { useI18n } from '@/i18n';
import { subscriptionsApi } from '../api/subscriptions.queries';

const IP_HISTORY_PAGE_SIZE = 50;

export function useSubscriptionIpHistory(subscriptionId: number | null, enabled: boolean) {
  const { t } = useI18n();

  const historyQuery = useInfiniteQuery({
    queryKey: subscriptionsKeys.ipHistory(subscriptionId ?? 0, { limit: IP_HISTORY_PAGE_SIZE }),
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      subscriptionsApi.ipHistory(
        subscriptionId ?? 0,
        { limit: IP_HISTORY_PAGE_SIZE, offset: pageParam },
        { signal },
      ),
    getNextPageParam: (lastPage, allPages) => {
      const loaded = allPages.reduce((sum, page) => sum + page.items.length, 0);
      return loaded < lastPage.total ? loaded : undefined;
    },
    enabled: enabled && subscriptionId !== null && subscriptionId > 0,
  });

  const pages = historyQuery.data?.pages ?? [];
  const items = pages.flatMap((page) => page.items);
  const total = pages[0]?.total ?? 0;

  return {
    items,
    total,
    isLoading: historyQuery.isLoading,
    hasMore: Boolean(historyQuery.hasNextPage),
    loadingMore: historyQuery.isFetchingNextPage,
    loadMore: () => void historyQuery.fetchNextPage(),
    errorMessage: historyQuery.isError
      ? historyQuery.error instanceof ApiError
        ? historyQuery.error.error
        : t('subscriptions.deliveryDrawer.ipHistoryLoadError')
      : null,
    retry: () => void historyQuery.refetch(),
  };
}
