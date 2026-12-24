import { useInfiniteQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { usersKeys } from '@/api/queryKeys';
import { useI18n } from '@/i18n';
import { usersApi } from '../api/users.queries';

const USER_IP_HISTORY_PAGE_SIZE = 50;

export function useUserIpHistory(userId: number | null) {
  const { t } = useI18n();

  const historyQuery = useInfiniteQuery({
    queryKey: usersKeys.ipHistory(userId ?? 0, { limit: USER_IP_HISTORY_PAGE_SIZE }),
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      usersApi.ipHistory(userId ?? 0, { limit: USER_IP_HISTORY_PAGE_SIZE, offset: pageParam }, { signal }),
    getNextPageParam: (lastPage, allPages) => {
      const loaded = allPages.reduce((sum, page) => sum + page.items.length, 0);
      return loaded < lastPage.total ? loaded : undefined;
    },
    enabled: userId !== null && userId > 0,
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
        : t('users.detail.ipHistoryLoadError')
      : null,
    retry: () => void historyQuery.refetch(),
  };
}
