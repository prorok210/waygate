import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { usersQueries } from '../api/users.queries';

const DEFAULT_USER_IP_HISTORY_LIMIT = 50;

export function useUserIpHistory(userId: number | null) {
  const { t } = useI18n();

  const historyQuery = useQuery({
    ...usersQueries.ipHistory(userId ?? 0, { limit: DEFAULT_USER_IP_HISTORY_LIMIT, offset: 0 }),
    enabled: userId !== null && userId > 0,
  });

  return {
    items: historyQuery.data?.items ?? [],
    total: historyQuery.data?.total ?? 0,
    isLoading: historyQuery.isLoading,
    errorMessage: historyQuery.isError
      ? historyQuery.error instanceof ApiError
        ? historyQuery.error.error
        : t('users.detail.ipHistoryLoadError')
      : null,
    retry: () => void historyQuery.refetch(),
  };
}
