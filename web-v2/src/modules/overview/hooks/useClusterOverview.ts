import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { AlertEventDTO, NodeDTO, NodeMetricSummaryDTO, TimeseriesRange } from '@/api/types';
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
import { gatewaysQueries } from '@/modules/gateways';
import { ipApi } from '@/modules/ip';
import { nodesApi, nodesKeys, nodesQueries } from '@/modules/nodes';
import { subscriptionsQueries } from '@/modules/subscriptions';
import { metricsKeys, metricsQueries } from '../api/metrics.queries';
import { buildSortedFleetRows, computeFleetAggregates, pickDefaultNodeId } from '../model/fleetStatus';
import { extractOverviewTelemetrySeries } from '../model/telemetrySeries';
import type { TelemetryMetricKey } from '../model/telemetrySeries';
import { computeTrafficSummary } from '../model/trafficSummary';
import { useOverviewLiveWash } from './useOverviewLiveWash';

export type QuickFleetScope = 'all' | 'enabled';

export function useClusterOverview() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const {
    reducedMotion,
    sseState: effectiveSseState,
    freshTs,
    washedNodeIds,
    washedAlertIds,
  } = useOverviewLiveWash();

  const [activeMetric, setActiveMetric] = useState<TelemetryMetricKey>('throughput');
  const [range, setRange] = useState<TimeseriesRange>('1h');
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(null);
  const [fleetScope, setFleetScope] = useState<QuickFleetScope>('all');

  const [nodeBusyActions, setNodeBusyActions] = useState<Record<number, 'sync' | 'restart'>>({});
  const [nodeRowErrors, setNodeRowErrors] = useState<Record<number, string>>({});
  const [restartTarget, setRestartTarget] = useState<NodeDTO | null>(null);
  const [mutingAlertId, setMutingAlertId] = useState<number | null>(null);
  const [mutedAlertIds, setMutedAlertIds] = useState<Set<number>>(() => new Set());

  const summaryQuery = useQuery(metricsQueries.summary());
  const nodesQuery = useQuery(nodesQueries.list());
  const gatewaysQuery = useQuery(gatewaysQueries.list());
  // C4: omit state=firing so both firing and recently resolved alerts appear in RecentAlertsCard
  const alertsQuery = useQuery(alertsQueries.events({ limit: 15 }));
  const mutesQuery = useQuery(alertsQueries.mutes());
  const subscriptionsQuery = useQuery(subscriptionsQueries.list());
  const auditQuery = useQuery(auditQueries.list({ limit: 5 }));

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);
  const summary = summaryQuery.data;
  const gateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data?.items]);
  const recentAlerts = useMemo(() => alertsQuery.data?.items ?? [], [alertsQuery.data?.items]);
  const activeMutes = useMemo(
    () => (mutesQuery.data?.items ?? []).filter((m) => isMuteActive(m)),
    [mutesQuery.data?.items],
  );
  const subscriptions = useMemo(() => subscriptionsQuery.data?.items ?? [], [subscriptionsQuery.data?.items]);
  const recentAudit = useMemo(() => auditQuery.data?.items ?? [], [auditQuery.data?.items]);

  const metricsById = useMemo(() => {
    const map = new Map<number, NodeMetricSummaryDTO>();
    for (const m of summary?.nodes ?? []) {
      map.set(m.node_id, m);
    }
    return map;
  }, [summary?.nodes]);

  const defaultNodeId = useMemo(() => pickDefaultNodeId(nodes, metricsById), [nodes, metricsById]);

  const effectiveNodeId = useMemo(() => {
    if (selectedNodeId !== null && nodes.some((n) => n.id === selectedNodeId)) {
      return selectedNodeId;
    }
    return defaultNodeId;
  }, [defaultNodeId, nodes, selectedNodeId]);

  const timeseriesQuery = useQuery({
    ...metricsQueries.timeseries(effectiveNodeId ?? 0, range),
    enabled: effectiveNodeId !== null,
  });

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

  const trafficSummary = useMemo(() => computeTrafficSummary(subscriptions), [subscriptions]);

  const alertSummary = useMemo(() => {
    const firing: AlertEventDTO[] = [];
    const resolved: AlertEventDTO[] = [];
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
    mutationFn: async (ev: AlertEventDTO) => {
      setMutingAlertId(ev.id);
      return alertsApi.createMute({
        ...(ev.rule_id !== null ? { rule_id: ev.rule_id } : {}),
        ...(ev.node_id !== null ? { node_id: ev.node_id } : {}),
        preset: '1h',
        reason: 'Muted 1h from Cluster Overview',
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

  const ipCheckMutation = useMutation({
    mutationFn: () => ipApi.runChecks(),
    onSuccess: (res) => {
      toast({
        severity: 'success',
        title: t('overview.toastIpChecksTitle'),
        description: t('overview.toastIpChecksDesc', { count: res.items.length }),
      });
      void queryClient.invalidateQueries({ queryKey: auditKeys.all() });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('overview.toastIpChecksFailedTitle'),
        description: err instanceof ApiError ? err.error : t('overview.toastIpChecksFailedDesc'),
      });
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

  const rawTimeseriesPoints = timeseriesQuery.data?.points;
  const chartSeries = useMemo(
    () => extractOverviewTelemetrySeries(rawTimeseriesPoints ?? [], activeMetric),
    [activeMetric, rawTimeseriesPoints],
  );

  const chartLabels = useMemo(() => {
    if (activeMetric === 'throughput') {
      return {
        primary: t('overview.telemetryPrimaryThroughput'),
        secondary: t('overview.telemetrySecondaryThroughput'),
      };
    }
    if (activeMetric === 'cpu') {
      return {
        primary: t('overview.telemetryPrimaryCpu'),
        secondary: chartSeries.hasSecondary ? t('overview.telemetrySecondaryRam') : null,
      };
    }
    if (activeMetric === 'ram') {
      return {
        primary: t('overview.telemetryPrimaryRam'),
        secondary: t('overview.telemetrySecondaryDisk'),
      };
    }
    return {
      primary: t('overview.telemetryPrimaryUsers'),
      secondary: null,
    };
  }, [activeMetric, chartSeries.hasSecondary, t]);

  const chartTabs = useMemo(
    () => [
      { value: 'throughput', label: t('overview.telemetryTabThroughput') },
      { value: 'cpu', label: t('overview.telemetryTabCpu') },
      { value: 'ram', label: t('overview.telemetryTabRam') },
      { value: 'users', label: t('overview.telemetryTabUsers') },
    ],
    [t],
  );

  const isInitialLoading = summaryQuery.isLoading || nodesQuery.isLoading;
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
    gateways,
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
    activeMetric,
    setActiveMetric,
    range,
    setRange,
    effectiveNodeId,
    setSelectedNodeId,
    chartSeries,
    chartLabels,
    chartTabs,
    timeseriesLoading: effectiveNodeId !== null && timeseriesQuery.isLoading,
    timeseriesError: timeseriesQuery.isError
      ? timeseriesQuery.error instanceof Error
        ? timeseriesQuery.error.message
        : t('overview.telemetryErrorFallback')
      : null,
    refetchTimeseries: () => void timeseriesQuery.refetch(),
    fleetScope,
    setFleetScope,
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
    muteAlert1h: (ev: AlertEventDTO) => muteAlertMutation.mutate(ev),
    runIpChecks: () => ipCheckMutation.mutate(),
    runningIpChecks: ipCheckMutation.isPending,
  };
}
