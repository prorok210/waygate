import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { SSEEventMap, SSEEventType } from '@/api/types';
import { alertsKeys } from '../api/alerts.queries';

type SubscribeFn = <T extends SSEEventType>(
  eventType: T,
  handler: (payload: SSEEventMap[T]) => void,
) => () => void;

export function useAlertsLiveSync(subscribe: SubscribeFn) {
  const queryClient = useQueryClient();

  useEffect(() => {
    const unsubscribe = subscribe('alert_transition', () => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.all() });
    });
    return unsubscribe;
  }, [queryClient, subscribe]);
}
