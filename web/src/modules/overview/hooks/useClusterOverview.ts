import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  alertsApi,
  alertsKeys,
  alertsQueries,
  countUnmutedFiringAlerts,
  isAlertEventMuted,
  isMuteActive,
} from '@/modules/alerts';
import { auditKeys, auditQueries } from '@/modules/audit';
import { chainsQueries } from '@/modules/chains';
import { isNodeCoreConfigured, nodesApi, nodesKeys, nodesQueries } from '@/modules/nodes';
import { subscriptionsQueries } from '@/modules/subscriptions';
import { metricsKeys, metricsQueries } from '../api/metrics.queries';
import { buildSortedFleetRows, computeFleetAggregates } from '../model/fleetStatus';
import { computeTrafficSummary } from '../model/trafficSummary';
import { useOverviewLiveWash } from './useOverviewLiveWash';
import { useOverviewTelemetry } from './useOverviewTelemetry';
import type { TelemetryTarget } from './useOverviewTelemetry';

const ONBOARDING_DISMISS_KEY = 'waygate.onboarding.dismissed';

function readOnboardingDismissed(): boolean {
  try {
    return typeof window !== 'undefined' && window.localStorage.getItem(ONBOARDING_DISMISS_KEY) === '1';
  } catch {
    return false;
  }
}

export type QuickFleetScope = 'all' | 'enabled';
export type { TelemetryTarget };

export function useClusterOverview() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t, lang } = useI18n();
  const {
    reducedMotion,
    sseState: effectiveSseState,
    freshTs,
    washedNodeIds,
    washedAlertIds,
  } = useOverviewLiveWash();

  const [fleetScope, setFleetScope] = useState<QuickFleetScope>('all');
  const [onboardingDismissed, setOnboardingDismissed] = useState<boolean>(readOnboardingDismissed);

  const dismissOnboarding = () => {
    setOnboardingDismissed(true);
    try {
      window.localStorage.setItem(ONBOARDING_DISMISS_KEY, '1');
    } catch {
      // ignore storage errors in restricted contexts
    }
  };

  const [nodeBusyActions, setNodeBusyActions] = useState<Record<number, 'sync' | 'restart'>>({});
  const [nodeRowErrors, setNodeRowErrors] = useState<Record<number, string>>({});
  const [restartTarget, setRestartTarget] = useState<Schemas['NodeDTO'] | null>(null);
  const [mutingAlertId, setMutingAlertId] = useState<number | null>(null);
  const [mutedAlertIds, setMutedAlertIds] = useState<Set<number>>(() => new Set());

  const summaryQuery = useQuery(metricsQueries.summary());
  const nodesQuery = useQuery(nodesQueries.list());
  const hasNodesFromCache = (nodesQuery.data?.items.length ?? 0) > 0;
  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: !onboardingDismissed || (nodesQuery.isSuccess && !hasNodesFromCache),
  });
  // C4: omit state=firing so both firing and recently resolved alerts appear in RecentAlertsCard
  const alertsQuery = useQuery(alertsQueries.events({ limit: 15 }));
  const mutesQuery = useQuery(alertsQueries.mutes());
  const subscriptionsQuery = useQuery(subscriptionsQueries.list());
  const auditQuery = useQuery(auditQueries.list({ limit: 5 }));

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);
  const chains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data?.items]);
  const summary = summaryQuery.data;
  const recentAlerts = useMemo(() => alertsQuery.data?.items ?? [], [alertsQuery.data?.items]);
  const activeMutes = useMemo(
    () => (mutesQuery.data?.items ?? []).filter((m) => isMuteActive(m)),
    [mutesQuery.data?.items],
  );
  const subscriptions = useMemo(() => subscriptionsQuery.data?.items ?? [], [subscriptionsQuery.data?.items]);
  const recentAudit = useMemo(() => auditQuery.data?.items ?? [], [auditQuery.data?.items]);

  const metricsById = useMemo(() => {
    const map = new Map<number, Schemas['NodeMetricSummaryDTO']>();
    for (const m of summary?.nodes ?? []) {
      map.set(m.node_id, m);
    }
    return map;
  }, [summary?.nodes]);

  const telemetry = useOverviewTelemetry(nodes);

  const sortedFleetRows = useMemo(() => buildSortedFleetRows(nodes, metricsById), [metricsById, nodes]);
  const fleetAggregates = useMemo(() => computeFleetAggregates(sortedFleetRows), [sortedFleetRows]);

  const visibleFleetRows = useMemo(
    () => (fleetScope === 'enabled' ? sortedFleetRows.filter((row) => row.node.enabled) : sortedFleetRows),
    [fleetScope, sortedFleetRows],
  );

  const subCounts = useMemo(() => {
    let limited = 0;
    let expiredOrDisabled = 0;
    for (const sub of subscriptions) {
      if (sub.status === 'limited') {
        limited += 1;
      } else if (sub.status === 'expired' || sub.status === 'disabled') {
        expiredOrDisabled += 1;
      }
    }
    const total = summary?.total_subscriptions ?? subscriptions.length;
    const active = summary?.active_subscriptions ?? subscriptions.filter((s) => s.status === 'active').length;
    return {
      total,
      active,
      limited,
      expiredOrDisabled,
      activeUsers: summary?.active_users ?? 0,
      totalUsers: summary?.total_users ?? 0,
    };
  }, [
    subscriptions,
    summary?.active_subscriptions,
    summary?.active_users,
    summary?.total_subscriptions,
    summary?.total_users,
  ]);

  const trafficSummary = useMemo(() => computeTrafficSummary(subscriptions, lang), [subscriptions, lang]);

  const alertSummary = useMemo(() => {
    const firing: Schemas['AlertEventDTO'][] = [];
    const resolved: Schemas['AlertEventDTO'][] = [];
    let critical = 0;
    let warning = 0;

    for (const ev of recentAlerts) {
      if (ev.state === 'firing') {
        firing.push(ev);
        if (!isAlertEventMuted(ev, activeMutes, mutedAlertIds)) {
          if (ev.severity === 'critical') critical += 1;
          else if (ev.severity === 'warning') warning += 1;
        }
      } else {
        resolved.push(ev);
      }
    }

    const unmutedFiringCount = alertsQuery.isSuccess
      ? countUnmutedFiringAlerts(firing, activeMutes, mutedAlertIds)
      : (summary?.active_alerts_count ?? 0);

    return {
      firing,
      resolved,
      unmutedFiringCount,
      critical,
      warning,
      resolvedCount: resolved.length,
    };
  }, [activeMutes, alertsQuery.isSuccess, mutedAlertIds, recentAlerts, summary?.active_alerts_count]);

  const syncMutation = useMutation({
    mutationFn: (nodeId: number) => nodesApi.sync(nodeId),
    onMutate: (nodeId) => {
      setNodeBusyActions((prev) => ({ ...prev, [nodeId]: 'sync' }));
      setNodeRowErrors((prev) => {
        const next = { ...prev };
        delete next[nodeId];
        return next;
      });
    },
    onSuccess: (res) => {
      toast({
        severity: 'success',
        title: t('overview.toastSyncedTitle'),
        description: t('overview.toastSyncedDesc', {
          hash: res.config_hash.slice(0, 8),
          id: res.node_id,
        }),
      });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: metricsKeys.all });
      void queryClient.invalidateQueries({ queryKey: auditKeys.all() });
    },
    onError: (err, nodeId) => {
      const msg = err instanceof ApiError ? err.error : t('overview.toastSyncFailed');
      setNodeRowErrors((prev) => ({ ...prev, [nodeId]: msg }));
    },
    onSettled: (_data, _err, nodeId) => {
      setNodeBusyActions((prev) => {
        const next = { ...prev };
        delete next[nodeId];
        return next;
      });
    },
  });

  const restartMutation = useMutation({
    mutationFn: (nodeId: number) => nodesApi.restart(nodeId),
    onMutate: (nodeId) => {
      setNodeBusyActions((prev) => ({ ...prev, [nodeId]: 'restart' }));
      setNodeRowErrors((prev) => {
        const next = { ...prev };
        delete next[nodeId];
        return next;
      });
    },
    onSuccess: (res) => {
      toast({
        severity: 'success',
        title: t('overview.toastRestartedTitle'),
        description: t('overview.toastRestartedDesc', {
          id: res.node_id,
          version: res.xray_version || 'core',
        }),
      });
      setRestartTarget(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: metricsKeys.all });
      void queryClient.invalidateQueries({ queryKey: auditKeys.all() });
    },
    onError: (err, nodeId) => {
      const msg = err instanceof ApiError ? err.error : t('overview.toastRestartFailed');
      setNodeRowErrors((prev) => ({ ...prev, [nodeId]: msg }));
      setRestartTarget(null);
    },
    onSettled: (_data, _err, nodeId) => {
      setNodeBusyActions((prev) => {
        const next = { ...prev };
        delete next[nodeId];
        return next;
      });
    },
  });

  const muteAlertMutation = useMutation({
    mutationFn: async (ev: Schemas['AlertEventDTO']) => {
      setMutingAlertId(ev.id);
      return alertsApi.createMute({
        ...(ev.rule_id !== null ? { rule_id: ev.rule_id } : {}),
        ...(ev.node_id !== null ? { node_id: ev.node_id } : {}),
        preset: '1h',
        reason: t('overview.recentAlerts.muteReason1h'),
      });
    },
    onSuccess: (_res, ev) => {
      setMutedAlertIds((prev) => {
        const next = new Set(prev);
        next.add(ev.id);
        return next;
      });
      toast({
        severity: 'info',
        title: t('overview.toastMutedTitle'),
        description: t('overview.toastMutedDesc', {
          rule: ev.rule_name,
          target: ev.node_name || t('overview.recentAlerts.globalTarget'),
        }),
      });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: auditKeys.all() });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('overview.toastMuteFailedTitle'),
        description: err instanceof ApiError ? err.error : t('overview.toastMuteFailedDesc'),
      });
    },
    onSettled: () => {
      setMutingAlertId(null);
    },
  });

  const sseStatusLabel =
    effectiveSseState === 'live'
      ? t('overview.sseLive')
      : effectiveSseState === 'paused'
        ? t('overview.ssePaused')
        : effectiveSseState === 'polling'
          ? t('overview.ssePolling')
          : effectiveSseState === 'reconnecting'
            ? t('overview.sseReconnecting')
            : t('overview.sseConnecting');

  const isInitialLoading = summaryQuery.isLoading || nodesQuery.isLoading;
  const hasNodes = nodes.length > 0;
  const hasConfiguredCore = useMemo(() => nodes.some((n) => isNodeCoreConfigured(n)), [nodes]);
  const firstUnconfiguredNodeId = useMemo(
    () => nodes.find((n) => !isNodeCoreConfigured(n))?.id ?? null,
    [nodes],
  );
  const hasChains = chains.length > 0;
  const hasSubscriptions = subCounts.total > 0;
  const onboardingCompleted = hasNodes && hasConfiguredCore && hasChains && hasSubscriptions;
  const showOnboarding = !onboardingDismissed && !onboardingCompleted && (!hasNodes || chainsQuery.isSuccess);
  const overviewError =
    summaryQuery.isError || nodesQuery.isError
      ? (summaryQuery.error instanceof Error ? summaryQuery.error.message : null) ||
        (nodesQuery.error instanceof Error ? nodesQuery.error.message : null) ||
        t('overview.fetchErrorFallback')
      : null;

  return {
    sseState: effectiveSseState,
    sseStatusLabel,
    freshTs,
    reducedMotion,
    isInitialLoading,
    overviewError,
    refetchOverview: () => {
      void summaryQuery.refetch();
      void nodesQuery.refetch();
    },
    nodes,
    sortedFleetRows,
    visibleFleetRows,
    fleetAggregates,
    trafficSummary,
    subCounts,
    alertSummary,
    activeMutes,
    recentAudit,
    auditLoading: auditQuery.isLoading,
    auditError: auditQuery.isError
      ? auditQuery.error instanceof Error
        ? auditQuery.error.message
        : t('overview.recentAudit.errorFallback')
      : null,
    refetchAudit: () => void auditQuery.refetch(),
    ...telemetry,
    fleetScope,
    setFleetScope,
    onboarding: {
      show: showOnboarding,
      hasNodes,
      hasConfiguredCore,
      hasChains,
      hasSubscriptions,
      firstUnconfiguredNodeId,
      dismiss: dismissOnboarding,
    },
    washedNodeIds,
    washedAlertIds,
    nodeBusyActions,
    nodeRowErrors,
    restartTarget,
    setRestartTarget,
    mutingAlertId,
    mutedAlertIds,
    syncNode: (nodeId: number) => syncMutation.mutate(nodeId),
    confirmRestartNode: () => {
      if (restartTarget) {
        restartMutation.mutate(restartTarget.id);
      }
    },
    restarting: restartMutation.isPending,
    muteAlert1h: (ev: Schemas['AlertEventDTO']) => muteAlertMutation.mutate(ev),
  };
}
