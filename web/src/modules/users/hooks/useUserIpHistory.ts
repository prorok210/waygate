import { usersKeys } from '@/api/queryKeys';
import { useI18n } from '@/i18n';
import { IP_HISTORY_PAGE_SIZE, usePaginatedIpHistory } from '@/modules/subscriptions';
import { usersApi } from '../api/users.queries';

export function useUserIpHistory(userId: number | null) {
  const { t } = useI18n();

  return usePaginatedIpHistory({
    queryKey: usersKeys.ipHistory(userId ?? 0, { limit: IP_HISTORY_PAGE_SIZE }),
    enabled: userId !== null && userId > 0,
    fallbackErrorMessage: t('users.detail.ipHistoryLoadError'),
    fetchPage: ({ limit, offset, signal }) => usersApi.ipHistory(userId ?? 0, { limit, offset }, { signal }),
  });
}
