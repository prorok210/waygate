import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import type { ToastInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsApi, alertsKeys, alertsQueries } from '@/modules/alerts';
import { metricsKeys, metricsQueries } from '@/modules/overview';
import type { CommandPaletteEntity } from '../model/shellTypes';

export interface UseShellLiveDataOptions {
  commandOpen?: boolean;
  hasFiringAlertsOverride: boolean;
  hasActiveMutesOverride?: boolean;
  hasCommandEntitiesOverride?: boolean;
  firingAlertsOverride?: Schemas['AlertEventDTO'][];
  activeMutesOverride?: Schemas['AlertMuteDTO'][];
  onToast?: (input: ToastInput) => void;
}

export interface ShellLiveDataResult {
  firingAlerts: Schemas['AlertEventDTO'][];
  activeMutes: Schemas['AlertMuteDTO'][];
  commandEntities: CommandPaletteEntity[];
  commandPaletteLoading: boolean;
  mutingAlertIds: ReadonlySet<number>;
  mutedAlertIds: ReadonlySet<number>;
  muteError: string | null;
  dismissMuteError: () => void;
  muteAlert1h: (alertEvent: Schemas['AlertEventDTO']) => void;
}

const EMPTY_COMMAND_ENTITIES: CommandPaletteEntity[] = [];

export function useShellLiveData({
  hasFiringAlertsOverride,
  hasActiveMutesOverride = false,
  firingAlertsOverride,
  activeMutesOverride,
  onToast,
}: UseShellLiveDataOptions): ShellLiveDataResult {
  const queryClient = useQueryClient();
  const { t } = useI18n();
  const [mutingAlertIds, setMutingAlertIds] = useState<Set<number>>(() => new Set());
  const [mutedAlertIds, setMutedAlertIds] = useState<Set<number>>(() => new Set());
  const [muteError, setMuteError] = useState<string | null>(null);
  const lastSyncedSummaryAtRef = useRef<number>(0);

  const pruneMutedAlertIds = useCallback((items: ReadonlyArray<Schemas['AlertEventDTO']>) => {
    const activeIds = new Set(items.map((ev) => ev.id));
    setMutedAlertIds((prev) => {
      if (prev.size === 0) return prev;
      let changed = false;
      for (const id of prev) {
        if (!activeIds.has(id)) {
          changed = true;
          break;
        }
      }
      if (!changed) return prev;
      const next = new Set<number>();
      for (const id of prev) {
        if (activeIds.has(id)) {
          next.add(id);
        }
      }
      return next;
    });
  }, []);

  const firingAlertsQuery = useQuery({
    queryKey: alertsKeys.events({ state: 'firing', limit: 50 }),
    queryFn: async ({ signal }) => {
      const res = await alertsApi.listEvents({ state: 'firing', limit: 50 }, { signal });
      pruneMutedAlertIds(res.items);
      return res;
    },
    enabled: !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  const mutesQuery = useQuery({
    ...alertsQueries.mutes(),
    enabled: !hasActiveMutesOverride && !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  useEffect(() => {
    if (hasFiringAlertsOverride) return;
    return queryClient.getQueryCache().subscribe((event) => {
      if (event.type !== 'updated' || event.action.type !== 'success') return;
      const key = event.query.queryKey;
      if (key[0] !== 'alerts' || key[1] !== 'events') return;
      const params = key[2] as { state?: string; limit?: number } | undefined;
      if (params?.state !== 'firing' || params?.limit !== 50) return;
      const data = event.query.state.data as { items?: Schemas['AlertEventDTO'][] } | undefined;
      if (data?.items) {
        pruneMutedAlertIds(data.items);
      }
    });
  }, [hasFiringAlertsOverride, queryClient, pruneMutedAlertIds]);

  const summaryQuery = useQuery({
    ...metricsQueries.summary(),
    enabled: !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  useEffect(() => {
    if (hasFiringAlertsOverride || !summaryQuery.data || !firingAlertsQuery.data) return;
    if (summaryQuery.dataUpdatedAt === lastSyncedSummaryAtRef.current) return;
    const expectedCount = Math.min(summaryQuery.data.active_alerts_count, 50);
    if (expectedCount !== firingAlertsQuery.data.items.length) {
      lastSyncedSummaryAtRef.current = summaryQuery.dataUpdatedAt;
      void queryClient.invalidateQueries({
        queryKey: alertsKeys.events({ state: 'firing', limit: 50 }),
      });
      void queryClient.invalidateQueries({
        queryKey: alertsKeys.mutes(),
      });
    }
  }, [
    hasFiringAlertsOverride,
    summaryQuery.data,
    summaryQuery.dataUpdatedAt,
    firingAlertsQuery.data,
    queryClient,
  ]);

  const firingAlerts = useMemo(
    () => firingAlertsOverride ?? firingAlertsQuery.data?.items ?? [],
    [firingAlertsOverride, firingAlertsQuery.data],
  );
  const activeMutes = useMemo(
    () => activeMutesOverride ?? mutesQuery.data?.items ?? [],
    [activeMutesOverride, mutesQuery.data],
  );

  const muteMutation = useMutation({
    mutationFn: async (ev: Schemas['AlertEventDTO']) => {
      return alertsApi.createMute({
        ...(ev.rule_id !== null ? { rule_id: ev.rule_id } : {}),
        ...(ev.node_id !== null ? { node_id: ev.node_id } : {}),
        preset: '1h',
        reason: t('nav.notificationsMuteReason1h'),
      });
    },
    onMutate: (ev) => {
      setMuteError(null);
      setMutingAlertIds((prev) => {
        if (prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.add(ev.id);
        return next;
      });
    },
    onSuccess: (_res, ev) => {
      setMutingAlertIds((prev) => {
        if (!prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.delete(ev.id);
        return next;
      });
      setMutedAlertIds((prev) => {
        if (prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.add(ev.id);
        return next;
      });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.eventsAll() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      void queryClient.invalidateQueries({ queryKey: metricsKeys.summary(), exact: true });
      const target = `${ev.rule_name || t('nav.commandEntityAlertFallback', { id: ev.id })}${ev.node_name ? ` (${ev.node_name})` : ''}`;
      onToast?.({
        severity: 'info',
        title: t('nav.notificationsMuteToastTitle'),
        description: t('nav.notificationsMuteToastDesc', { target }),
      });
    },
    onError: (err, ev) => {
      setMutingAlertIds((prev) => {
        if (!prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.delete(ev.id);
        return next;
      });
      const message =
        err instanceof ApiError
          ? `${err.code}: ${err.error}`
          : err instanceof Error
            ? err.message
            : t('nav.notificationsMuteFailed');
      setMuteError(message);
    },
  });

  const muteAlert1h = useCallback(
    (ev: Schemas['AlertEventDTO']) => {
      if (ev.rule_id === null && ev.node_id === null) return;
      if (mutingAlertIds.has(ev.id) || mutedAlertIds.has(ev.id)) return;
      muteMutation.mutate(ev);
    },
    [mutingAlertIds, mutedAlertIds, muteMutation],
  );

  const dismissMuteError = useCallback(() => {
    setMuteError(null);
  }, []);

  return {
    firingAlerts,
    activeMutes,
    commandEntities: EMPTY_COMMAND_ENTITIES,
    commandPaletteLoading: false,
    mutingAlertIds,
    mutedAlertIds,
    muteError,
    dismissMuteError,
    muteAlert1h,
  };
}
