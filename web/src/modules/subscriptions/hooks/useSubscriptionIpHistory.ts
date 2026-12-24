import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { subscriptionsQueries } from '../api/subscriptions.queries';

const DEFAULT_IP_HISTORY_LIMIT = 50;

export function useSubscriptionIpHistory(subscriptionId: number | null, enabled: boolean) {
  const { t } = useI18n();

  const historyQuery = useQuery({
    ...subscriptionsQueries.ipHistory(subscriptionId ?? 0, { limit: DEFAULT_IP_HISTORY_LIMIT, offset: 0 }),
    enabled: enabled && subscriptionId !== null && subscriptionId > 0,
  });

  return {
    items: historyQuery.data?.items ?? [],
    total: historyQuery.data?.total ?? 0,
    isLoading: historyQuery.isLoading,
    errorMessage: historyQuery.isError
      ? historyQuery.error instanceof ApiError
        ? historyQuery.error.error
        : t('subscriptions.deliveryDrawer.ipHistoryLoadError')
      : null,
    retry: () => void historyQuery.refetch(),
  };
}
