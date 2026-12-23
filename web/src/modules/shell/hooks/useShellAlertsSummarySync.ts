import { useEffect, useRef } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { alertsKeys } from '@/modules/alerts';
import { metricsQueries } from '@/modules/overview';

export function useShellAlertsSummarySync(enabled: boolean, firingCount: number | null) {
  const queryClient = useQueryClient();
  const lastSyncedCountRef = useRef<number | null>(null);
  const { data: activeAlertsCount } = useQuery({
    ...metricsQueries.summary(),
    select: (summary) => summary.active_alerts_count,
    enabled,
    staleTime: 15_000,
  });

  useEffect(() => {
    if (!enabled || activeAlertsCount === undefined || firingCount === null) return;
    const expectedCount = Math.min(activeAlertsCount, 50);
    if (expectedCount !== firingCount && lastSyncedCountRef.current !== expectedCount) {
      lastSyncedCountRef.current = expectedCount;
      void queryClient.invalidateQueries({ queryKey: alertsKeys.events({ state: 'firing', limit: 50 }) });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
    } else if (expectedCount === firingCount) {
      lastSyncedCountRef.current = expectedCount;
    }
  }, [activeAlertsCount, enabled, firingCount, queryClient]);
}
