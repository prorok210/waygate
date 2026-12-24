import { useInfiniteQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';

export const IP_HISTORY_PAGE_SIZE = 50;

export interface UsePaginatedIpHistoryOptions {
  queryKey: readonly unknown[];
  enabled: boolean;
  fallbackErrorMessage: string;
  fetchPage: (params: {
    limit: number;
    offset: number;
    signal?: AbortSignal;
  }) => Promise<Schemas['SubscriptionIPHistoryListResponse']>;
}

export function usePaginatedIpHistory({
  queryKey,
  enabled,
  fallbackErrorMessage,
  fetchPage,
}: UsePaginatedIpHistoryOptions) {
  const historyQuery = useInfiniteQuery({
    queryKey,
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => fetchPage({ limit: IP_HISTORY_PAGE_SIZE, offset: pageParam, signal }),
    getNextPageParam: (lastPage, allPages) => {
      const loaded = allPages.reduce((sum, page) => sum + page.items.length, 0);
      return loaded < lastPage.total ? loaded : undefined;
    },
    enabled,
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
        : fallbackErrorMessage
      : null,
    retry: () => void historyQuery.refetch(),
  };
}
