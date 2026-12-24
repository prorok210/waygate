import { subscriptionsKeys } from '@/api/queryKeys';
import { useI18n } from '@/i18n';
import { subscriptionsApi } from '../api/subscriptions.queries';
import { IP_HISTORY_PAGE_SIZE, usePaginatedIpHistory } from './usePaginatedIpHistory';

export function useSubscriptionIpHistory(subscriptionId: number | null, enabled: boolean) {
  const { t } = useI18n();

  return usePaginatedIpHistory({
    queryKey: subscriptionsKeys.ipHistory(subscriptionId ?? 0, { limit: IP_HISTORY_PAGE_SIZE }),
    enabled: enabled && subscriptionId !== null && subscriptionId > 0,
    fallbackErrorMessage: t('subscriptions.deliveryDrawer.ipHistoryLoadError'),
    fetchPage: ({ limit, offset, signal }) =>
      subscriptionsApi.ipHistory(subscriptionId ?? 0, { limit, offset }, { signal }),
  });
}
