import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router-dom';
import { ApiError } from '../../api/client';
import {
  alertsApi,
  gatewaysApi,
  ipApi,
  metricsApi,
  nodesApi,
  queryKeys,
  subscriptionsApi,
} from '../../api/queries';
import { useSSE } from '../../api/sse';
import type { AlertEventDTO, NodeDTO, NodeMetricSummaryDTO, TimeseriesRange } from '../../api/types';
import {
  CoreHaproxy,
  CoreXray,
  GatewayHex,
  NavNodes,
  Plus,
  Probe,
  Refresh,
  StatusOk,
} from '../../components/icons';
import {
  BentoDrillButton,
  Button,
  ConfirmDialog,
  EmptyState,
  InlineAlertBanner,
  InsetMiniTile,
  KPICard,
  ProportionalBar,
  Skeleton,
  StatusBadge,
  SubHeaderStrip,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { cn } from '../../lib/cn';
import { MetricAreaChart } from './MetricAreaChart';
import type { MetricAreaChartTab } from './MetricAreaChart';
import { RingGauge } from './RingGauge';
import { computeSeriesStats, extractMetricSeries, formatBitsPerSec, formatUtcTime } from './telemetryUtils';
import type { TelemetryMetricKey } from './telemetryUtils';

export interface ClusterOverviewPageProps {
  onAddNode?: () => void;
}

type CoreFilter = 'all' | 'xray' | 'haproxy';
type HealthFilter = 'all' | 'up' | 'attention';
type QuickFleetMode = 'all' | 'enabled';

const CHART_TABS: MetricAreaChartTab[] = [
  { id: 'throughput', label: 'Throughput' },
  { id: 'cpu', label: 'CPU %' },
  { id: 'ram', label: 'RAM' },
  { id: 'users', label: 'Active Users' },
];

const RANGE_OPTIONS: TimeseriesRange[] = ['1h', '6h', '24h', '7d'];

function getCoreType(node: NodeDTO): 'xray' | 'haproxy' {
  return node.core_type === 'haproxy' ? 'haproxy' : 'xray';
}

function isNodeOnline(node: NodeDTO, metric?: NodeMetricSummaryDTO): boolean {
  if (!node.enabled) return false;
  if (metric) return metric.xray_up;
  return node.last_seen_at !== null && node.last_error === '';
}

function getNodeHealthStatus(
  node: NodeDTO,
  metric?: NodeMetricSummaryDTO,
): { variant?: 'up' | 'degraded' | 'unreachable' | 'disabled'; label?: string; tone?: 'info' } {
  if (!node.enabled) {
    return { variant: 'disabled' };
  }
  const lastSeen = metric?.last_seen_at ?? node.last_seen_at;
  if (lastSeen === null) {
    return { tone: 'info', label: 'Pending Poll' };
  }
  const xrayUp = metric?.xray_up ?? true;
  const lastErr = metric?.last_error || node.last_error;
  if (!xrayUp) {
    return { variant: 'unreachable' };
  }
  if (lastErr) {
    return { variant: 'degraded' };
  }
  return { variant: 'up' };
}

function pickDefaultNodeId(nodes: NodeDTO[], metricsById: Map<number, NodeMetricSummaryDTO>): number | null {
  if (nodes.length === 0) return null;

  const healthyEnabledXray = nodes.find(
    (n) => n.enabled && getCoreType(n) === 'xray' && isNodeOnline(n, metricsById.get(n.id)),
  );
  if (healthyEnabledXray) return healthyEnabledXray.id;

  const enabledXray = nodes.find((n) => n.enabled && getCoreType(n) === 'xray');
  if (enabledXray) return enabledXray.id;

  const anyEnabled = nodes.find((n) => n.enabled);
  if (anyEnabled) return anyEnabled.id;

  return nodes[0]?.id ?? null;
}

export function ClusterOverviewPage({ onAddNode }: ClusterOverviewPageProps) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const reducedMotion = useReducedMotion();
  const { state: sseState, lastEventAt, subscribe } = useSSE();

  const [activeMetric, setActiveMetric] = useState<TelemetryMetricKey>('throughput');
  const [range, setRange] = useState<TimeseriesRange>('1h');
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(null);
  const [showFilters, setShowFilters] = useState(false);
  const [coreFilter, setCoreFilter] = useState<CoreFilter>('all');
  const [healthFilter, setHealthFilter] = useState<HealthFilter>('all');
  const [quickFleetMode, setQuickFleetMode] = useState<QuickFleetMode>('all');

  const [washedNodeIds, setWashedNodeIds] = useState<Set<number>>(() => new Set());
  const [washedAlertIds, setWashedAlertIds] = useState<Set<number>>(() => new Set());
  const [lastTickTs, setLastTickTs] = useState<number | null>(null);
  const [mountTs] = useState<number>(() => Date.now());

  const [nodeBusyActions, setNodeBusyActions] = useState<Record<number, 'sync' | 'restart'>>({});
  const [nodeRowErrors, setNodeRowErrors] = useState<Record<number, string>>({});
  const [restartTarget, setRestartTarget] = useState<NodeDTO | null>(null);
  const [mutingAlertId, setMutingAlertId] = useState<number | null>(null);

  const nodeWashTimersRef = useRef<Map<number, number>>(new Map());
  const alertWashTimersRef = useRef<Map<number, number>>(new Map());
  const filterContainerRef = useRef<HTMLDivElement | null>(null);
  const filterButtonRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    const nodeTimers = nodeWashTimersRef.current;
    const alertTimers = alertWashTimersRef.current;
    return () => {
      for (const timerId of nodeTimers.values()) {
        window.clearTimeout(timerId);
      }
      nodeTimers.clear();
      for (const timerId of alertTimers.values()) {
        window.clearTimeout(timerId);
      }
      alertTimers.clear();
    };
  }, []);

  useEffect(() => {
    if (!showFilters) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        setShowFilters(false);
        filterButtonRef.current?.focus();
      }
    };

    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target;
      if (target instanceof Node && !filterContainerRef.current?.contains(target)) {
        setShowFilters(false);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    document.addEventListener('pointerdown', handlePointerDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
      document.removeEventListener('pointerdown', handlePointerDown);
    };
  }, [showFilters]);

  useEffect(() => {
    const unsubTick = subscribe('metric_tick', (ev) => {
      if (typeof ev.ts === 'number') {
        setLastTickTs(ev.ts);
      }
    });

    const unsubNode = subscribe('node_status', (ev) => {
      if (reducedMotion) return;
      const existingTimer = nodeWashTimersRef.current.get(ev.node_id);
      if (existingTimer !== undefined) {
        window.clearTimeout(existingTimer);
      }
      setWashedNodeIds((prev) => {
        const next = new Set(prev);
        next.add(ev.node_id);
        return next;
      });
      const timerId = window.setTimeout(() => {
        nodeWashTimersRef.current.delete(ev.node_id);
        setWashedNodeIds((prev) => {
          const next = new Set(prev);
          next.delete(ev.node_id);
          return next;
        });
      }, 600);
      nodeWashTimersRef.current.set(ev.node_id, timerId);
    });

    const unsubAlert = subscribe('alert_transition', (ev) => {
      if (reducedMotion) return;
      const alertId = ev.event.id;
      const existingTimer = alertWashTimersRef.current.get(alertId);
      if (existingTimer !== undefined) {
        window.clearTimeout(existingTimer);
      }
      setWashedAlertIds((prev) => {
        const next = new Set(prev);
        next.add(alertId);
        return next;
      });
      const timerId = window.setTimeout(() => {
        alertWashTimersRef.current.delete(alertId);
        setWashedAlertIds((prev) => {
          const next = new Set(prev);
          next.delete(alertId);
          return next;
        });
      }, 600);
      alertWashTimersRef.current.set(alertId, timerId);
    });

    return () => {
      unsubTick();
      unsubNode();
      unsubAlert();
    };
  }, [reducedMotion, subscribe]);

  const summaryQuery = useQuery({
    queryKey: queryKeys.metrics.summary(),
    queryFn: () => metricsApi.summary(),
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(),
    queryFn: () => nodesApi.list(),
  });

  const gatewaysQuery = useQuery({
    queryKey: queryKeys.gateways.all(),
    queryFn: () => gatewaysApi.list(),
  });

  const alertsQuery = useQuery({
    queryKey: queryKeys.alerts.events({ state: 'firing', limit: 50 }),
    queryFn: () => alertsApi.listEvents({ state: 'firing', limit: 50 }),
  });

  const mutesQuery = useQuery({
    queryKey: queryKeys.alerts.mutes(),
    queryFn: () => alertsApi.listMutes(),
  });

  const subscriptionsQuery = useQuery({
    queryKey: queryKeys.subscriptions.list(),
    queryFn: () => subscriptionsApi.list(),
  });

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);
  const summary = summaryQuery.data;
  const gateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data?.items]);
  const firingAlerts = useMemo(() => alertsQuery.data?.items ?? [], [alertsQuery.data?.items]);
  const mutes = useMemo(() => mutesQuery.data?.items ?? [], [mutesQuery.data?.items]);
  const subscriptions = useMemo(() => subscriptionsQuery.data?.items ?? [], [subscriptionsQuery.data?.items]);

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
    queryKey: queryKeys.metrics.timeseries(effectiveNodeId ?? 0, range),
    queryFn: () => metricsApi.timeseries(effectiveNodeId!, range),
    enabled: effectiveNodeId !== null,
  });

  const tsPoints = useMemo(() => timeseriesQuery.data?.points ?? [], [timeseriesQuery.data?.points]);
  const throughputSeries = useMemo(() => {
    const extracted = extractMetricSeries(tsPoints, 'throughput');
    return computeSeriesStats(extracted.primaryValues);
  }, [tsPoints]);

  // Aggregate fleet calculations
  const fleetAggregates = useMemo(() => {
    let onlineCount = 0;
    let xrayTotal = 0;
    let xrayUp = 0;
    let haproxyTotal = 0;
    let haproxyUp = 0;
    let attentionCount = 0;
    let totalRxBps = 0;
    let totalTxBps = 0;

    for (const node of nodes) {
      const m = metricsById.get(node.id);
      const core = getCoreType(node);
      const up = isNodeOnline(node, m);
      if (core === 'xray') {
        xrayTotal += 1;
        if (up) xrayUp += 1;
      } else {
        haproxyTotal += 1;
        if (up) haproxyUp += 1;
      }
      if (up) {
        onlineCount += 1;
      } else {
        attentionCount += 1;
      }
      if (m) {
        totalRxBps += Number.isFinite(m.net_rx_bps) ? Math.max(0, m.net_rx_bps) : 0;
        totalTxBps += Number.isFinite(m.net_tx_bps) ? Math.max(0, m.net_tx_bps) : 0;
      }
    }

    return {
      onlineCount,
      xrayTotal,
      xrayUp,
      haproxyTotal,
      haproxyUp,
      attentionCount,
      totalRxBps,
      totalTxBps,
      totalThroughput: formatBitsPerSec(totalRxBps + totalTxBps),
    };
  }, [metricsById, nodes]);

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
    return { total, active, limited, expiredOrDisabled };
  }, [subscriptions, summary?.active_subscriptions, summary?.total_subscriptions]);

  const alertCounts = useMemo(() => {
    let critical = 0;
    let warning = 0;
    for (const ev of firingAlerts) {
      if (ev.severity === 'critical') critical += 1;
      else if (ev.severity === 'warning') warning += 1;
    }
    return { critical, warning, total: summary?.active_alerts_count ?? firingAlerts.length };
  }, [firingAlerts, summary?.active_alerts_count]);

  const filteredFleetNodes = useMemo(() => {
    return nodes.filter((node) => {
      if (quickFleetMode === 'enabled' && !node.enabled) return false;
      const core = getCoreType(node);
      if (coreFilter !== 'all' && core !== coreFilter) return false;
      const up = isNodeOnline(node, metricsById.get(node.id));
      if (healthFilter === 'up' && !up) return false;
      if (healthFilter === 'attention' && up) return false;
      return true;
    });
  }, [coreFilter, healthFilter, metricsById, nodes, quickFleetMode]);

  const activeFilterCount = (coreFilter !== 'all' ? 1 : 0) + (healthFilter !== 'all' ? 1 : 0);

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
        title: 'Node synced',
        description: `Applied config hash ${res.config_hash.slice(0, 8)} to node #${res.node_id}.`,
      });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.list() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.metrics.summary() });
    },
    onError: (err, nodeId) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to sync node.';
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
        title: 'Node core restarted',
        description: `Node #${res.node_id} running ${res.xray_version || 'core'}.`,
      });
      setRestartTarget(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.list() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.metrics.summary() });
    },
    onError: (err, nodeId) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to restart core.';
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
      toast({
        severity: 'info',
        title: 'Alert muted for 1 hour',
        description: `${ev.rule_name} on ${ev.node_name || 'cluster'} muted.`,
      });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
      void queryClient.invalidateQueries({
        queryKey: queryKeys.alerts.events({ state: 'firing', limit: 50 }),
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: 'Unable to mute alert',
        description: err instanceof ApiError ? err.error : 'Mute request failed.',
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
        title: 'IP health checks completed',
        description: `Evaluated ${res.items.length} IP endpoint checks.`,
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: 'IP health checks failed',
        description: err instanceof ApiError ? err.error : 'Unable to run IP checks.',
      });
    },
  });

  const handleAddNode = () => {
    if (onAddNode) {
      onAddNode();
      return;
    }
    navigate('/nodes?action=new');
  };

  const sseStatusLabel =
    sseState === 'live'
      ? 'SSE Live'
      : sseState === 'polling'
        ? 'Polling Fallback'
        : sseState === 'reconnecting'
          ? 'Reconnecting…'
          : 'Connecting…';

  const freshTs = lastTickTs ?? lastEventAt ?? mountTs;
  const isInitialLoading = summaryQuery.isLoading || nodesQuery.isLoading;

  const onlinePct = nodes.length > 0 ? Math.round((fleetAggregates.onlineCount / nodes.length) * 100) : 0;
  const activeUserPct =
    summary && summary.total_users > 0 ? Math.round((summary.active_users / summary.total_users) * 100) : 0;
  const activeSubPct = subCounts.total > 0 ? Math.round((subCounts.active / subCounts.total) * 100) : 0;

  const subActiveBarPct = subCounts.total > 0 ? (subCounts.active / subCounts.total) * 100 : 0;
  const subLimitedBarPct = subCounts.total > 0 ? (subCounts.limited / subCounts.total) * 100 : 0;
  const subExpiredBarPct = subCounts.total > 0 ? (subCounts.expiredOrDisabled / subCounts.total) * 100 : 0;

  const filledSubSegments = subCounts.total > 0 ? Math.round((activeSubPct / 100) * 10) : 0;

  const ringSlices = useMemo(
    () => [
      {
        id: 'xray',
        label: 'Xray Nodes',
        value: fleetAggregates.xrayTotal,
        color: 'violet' as const,
        icon: <CoreXray size={14} />,
      },
      {
        id: 'haproxy',
        label: 'HAProxy Relay',
        value: fleetAggregates.haproxyTotal,
        color: 'teal' as const,
        icon: <CoreHaproxy size={14} />,
      },
      {
        id: 'gateways',
        label: 'Gateways',
        value: gateways.length,
        color: 'orchid' as const,
        icon: <GatewayHex size={14} />,
      },
    ],
    [fleetAggregates.haproxyTotal, fleetAggregates.xrayTotal, gateways.length],
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Overview' }, { label: 'Cluster Overview' }]}
        title="Cluster Overview"
        freshness={`Updated ${formatUtcTime(freshTs, true)} · ${sseStatusLabel}`}
        actions={
          <>
            <div ref={filterContainerRef} className="relative">
              <Button
                ref={filterButtonRef}
                variant={activeFilterCount > 0 ? 'primary' : 'secondary'}
                size="sm"
                aria-expanded={showFilters}
                onClick={() => setShowFilters((prev) => !prev)}
              >
                {activeFilterCount > 0 ? `Filters (${activeFilterCount})` : 'Filters'}
              </Button>

              {showFilters ? (
                <div
                  role="region"
                  aria-label="Fleet filters"
                  className="absolute right-0 z-20 mt-2 flex w-64 flex-col gap-3 rounded-[16px] border border-white/14 bg-[#171721] p-4 shadow-[0_16px_40px_rgba(0,0,0,0.68)]"
                >
                  <div className="flex flex-col gap-1.5">
                    <span className="type-meta text-[#A0A4B8]">Core Driver</span>
                    <div className="flex flex-wrap gap-1">
                      {(['all', 'xray', 'haproxy'] as CoreFilter[]).map((opt) => (
                        <button
                          key={opt}
                          type="button"
                          aria-pressed={coreFilter === opt}
                          onClick={() => setCoreFilter(opt)}
                          className={cn(
                            'type-meta rounded-full border px-2.5 py-1 capitalize',
                            coreFilter === opt
                              ? 'waygate-pill-active border-[#9D86FF]/35 text-[#F8FAFC]'
                              : 'border-white/8 bg-[#0D0D14] text-[#A0A4B8]',
                          )}
                        >
                          {opt}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="flex flex-col gap-1.5">
                    <span className="type-meta text-[#A0A4B8]">Health Status</span>
                    <div className="flex flex-wrap gap-1">
                      {(
                        [
                          { id: 'all', label: 'All' },
                          { id: 'up', label: 'Online' },
                          { id: 'attention', label: 'Attention' },
                        ] as const
                      ).map((opt) => (
                        <button
                          key={opt.id}
                          type="button"
                          aria-pressed={healthFilter === opt.id}
                          onClick={() => setHealthFilter(opt.id)}
                          className={cn(
                            'type-meta rounded-full border px-2.5 py-1',
                            healthFilter === opt.id
                              ? 'waygate-pill-active border-[#9D86FF]/35 text-[#F8FAFC]'
                              : 'border-white/8 bg-[#0D0D14] text-[#A0A4B8]',
                          )}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  </div>

                  {activeFilterCount > 0 ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setCoreFilter('all');
                        setHealthFilter('all');
                      }}
                    >
                      Reset Filters
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </div>

            <div
              role="group"
              aria-label="Global telemetry range"
              className="inline-flex items-center gap-0.5 rounded-full border border-white/8 bg-[#0E0E15] p-0.5"
            >
              {RANGE_OPTIONS.map((opt) => (
                <button
                  key={opt}
                  type="button"
                  aria-pressed={range === opt}
                  onClick={() => setRange(opt)}
                  className={cn(
                    'type-mono-sm rounded-full px-2.5 py-1 transition-[background-color,color] duration-150 ease-out',
                    range === opt
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'border border-transparent text-[#8B8FA3] hover:text-[#F8FAFC]',
                  )}
                >
                  {opt}
                </button>
              ))}
            </div>

            <Button
              variant="secondary"
              size="sm"
              loading={ipCheckMutation.isPending}
              leftIcon={<Probe size={14} />}
              onClick={() => ipCheckMutation.mutate()}
            >
              Run IP Checks
            </Button>

            <Button variant="primary" size="sm" leftIcon={<Plus size={14} />} onClick={handleAddNode}>
              Add Node
            </Button>
          </>
        }
      />

      {summaryQuery.isError || nodesQuery.isError ? (
        <InlineAlertBanner
          severity="error"
          code="OVERVIEW FETCH ERROR"
          message={
            (summaryQuery.error instanceof Error ? summaryQuery.error.message : null) ||
            (nodesQuery.error instanceof Error ? nodesQuery.error.message : null) ||
            'Unable to load cluster summary.'
          }
          action={{
            label: 'Retry',
            onClick: () => {
              void summaryQuery.refetch();
              void nodesQuery.refetch();
            },
          }}
        />
      ) : null}

      {isInitialLoading ? (
        <div
          data-testid="overview-skeleton"
          className="grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12"
        >
          <Skeleton variant="card" className="col-span-1 md:col-span-4 xl:col-span-3" />
          <Skeleton variant="card" className="col-span-1 md:col-span-4 xl:col-span-3" />
          <Skeleton variant="card" className="col-span-1 md:col-span-4 xl:col-span-3" />
          <Skeleton variant="card" className="col-span-1 md:col-span-4 xl:col-span-3" />
          <Skeleton variant="chart" className="col-span-1 md:col-span-8 xl:col-span-8" />
          <Skeleton variant="chart" className="col-span-1 md:col-span-4 xl:col-span-4" />
          <Skeleton variant="row" className="col-span-1 h-44 md:col-span-8 xl:col-span-5" />
          <Skeleton variant="row" className="col-span-1 h-44 md:col-span-4 xl:col-span-3" />
          <Skeleton variant="row" className="col-span-1 h-44 md:col-span-8 xl:col-span-4" />
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12">
          {/* Row 1: 4x KPI Cards */}
          <KPICard
            className="col-span-1 md:col-span-4 xl:col-span-3"
            title="Nodes Online"
            valueInteger={fleetAggregates.onlineCount}
            valueSuffix={`/ ${nodes.length}`}
            delta={{
              label: nodes.length > 0 ? `${onlinePct}% online` : '0 nodes',
              tone:
                nodes.length === 0 ? 'muted' : fleetAggregates.onlineCount === nodes.length ? 'ok' : 'warn',
            }}
            breakdownRows={[
              {
                label: 'Xray Up',
                value: `${fleetAggregates.xrayUp} / ${fleetAggregates.xrayTotal}`,
              },
              {
                label: 'HAProxy Up',
                value: `${fleetAggregates.haproxyUp} / ${fleetAggregates.haproxyTotal}`,
              },
              {
                label: 'Attention',
                value: `${fleetAggregates.attentionCount}`,
                tone: fleetAggregates.attentionCount > 0 ? 'crit' : 'default',
              },
            ]}
            inChart={activeMetric === 'cpu'}
            onSelectChart={() => setActiveMetric('cpu')}
            drillTo="/nodes"
            drillLabel="Open Nodes inventory"
          />

          <KPICard
            className="col-span-1 md:col-span-4 xl:col-span-3"
            title="Cluster Throughput"
            valueInteger={fleetAggregates.totalThroughput.value}
            valueSuffix={fleetAggregates.totalThroughput.unit}
            delta={{
              label: throughputSeries
                ? `${throughputSeries.deltaVsBaselinePct >= 0 ? '+' : ''}${throughputSeries.deltaVsBaselinePct.toFixed(1)}%`
                : '0.0%',
              tone: throughputSeries && throughputSeries.deltaVsBaselinePct >= 0 ? 'ok' : 'muted',
            }}
            breakdownRows={[
              { label: 'RX Live', value: formatBitsPerSec(fleetAggregates.totalRxBps).formatted },
              { label: 'TX Live', value: formatBitsPerSec(fleetAggregates.totalTxBps).formatted },
              {
                label: 'Series Avg',
                value: throughputSeries ? `${throughputSeries.avg.toFixed(1)} Mbps` : '—',
              },
            ]}
            inChart={activeMetric === 'throughput'}
            onSelectChart={() => setActiveMetric('throughput')}
            drillTo={effectiveNodeId ? `/nodes/${effectiveNodeId}?tab=overview` : '/nodes'}
            drillLabel="Open node telemetry"
          />

          <KPICard
            className="col-span-1 md:col-span-4 xl:col-span-3"
            title="Active Users"
            valueInteger={summary?.active_users ?? 0}
            valueSuffix="active"
            delta={{
              label:
                summary && summary.total_users > 0
                  ? `${activeUserPct}% of ${summary.total_users}`
                  : '0 total',
              tone: summary && summary.active_users > 0 ? 'ok' : 'muted',
            }}
            breakdownRows={[
              { label: 'Registered Users', value: `${summary?.total_users ?? 0}` },
              { label: 'Active Subs', value: `${summary?.active_subscriptions ?? 0}` },
              {
                label: 'Firing Alerts',
                value: `${alertCounts.total}`,
                tone: alertCounts.total > 0 ? 'crit' : 'ok',
              },
            ]}
            inChart={activeMetric === 'users'}
            onSelectChart={() => setActiveMetric('users')}
            drillTo="/users"
            drillLabel="Open Users & Subscriptions"
          />

          <KPICard
            className="col-span-1 md:col-span-4 xl:col-span-3"
            title="Active Subscriptions"
            valueInteger={subCounts.active}
            valueSuffix={`/ ${subCounts.total}`}
            delta={{
              label: subCounts.total > 0 ? `${activeSubPct}% active` : '0 total',
              tone: subCounts.total === 0 ? 'muted' : activeSubPct >= 80 ? 'ok' : 'warn',
            }}
            breakdownRows={[
              {
                label: 'Limited',
                value: `${subCounts.limited}`,
                tone: subCounts.limited > 0 ? 'warn' : 'default',
              },
              {
                label: 'Expired / Disabled',
                value: `${subCounts.expiredOrDisabled}`,
              },
            ]}
            footerExtra={
              <div
                role="progressbar"
                aria-label="Active subscription ratio"
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={activeSubPct}
                className="grid grid-cols-10 gap-1 pt-1"
              >
                {Array.from({ length: 10 }, (_, idx) => (
                  <span
                    key={idx}
                    className={cn(
                      'h-1.5 rounded-full',
                      idx < filledSubSegments
                        ? idx % 2 === 0
                          ? 'bg-[#8B6EFF]'
                          : 'bg-[#4FD1C5]'
                        : 'border border-white/6 bg-[#171721]',
                    )}
                  />
                ))}
              </div>
            }
            inChart={activeMetric === 'ram'}
            onSelectChart={() => setActiveMetric('ram')}
            drillTo="/subscriptions"
            drillLabel="Open Subscriptions"
          />

          {/* Fresh Cluster 0-Node Onboarding Empty State */}
          {nodes.length === 0 ? (
            <EmptyState
              className="col-span-1 md:col-span-8 xl:col-span-12"
              icon={<NavNodes size={20} />}
              title="No nodes registered yet"
              description="Add your first Xray or HAProxy host running waygate-agent to begin monitoring and routing traffic."
              primaryAction={{
                label: '+ Add Node',
                onClick: handleAddNode,
              }}
              secondaryAction={{
                label: 'Configure Providers',
                onClick: () => navigate('/providers'),
              }}
            />
          ) : null}

          {/* Row 2: MetricAreaChart (span 8) + Cluster Health & Delivery Hero Card (span 4) */}
          <MetricAreaChart
            className="col-span-1 md:col-span-8 xl:col-span-8"
            title="Cluster Telemetry"
            nodeSelector={
              nodes.length > 0 ? (
                <select
                  aria-label="Telemetry node"
                  value={effectiveNodeId ?? ''}
                  onChange={(e) => setSelectedNodeId(Number(e.target.value))}
                  className="type-mono-sm h-7 rounded-full border border-white/12 bg-[#0D0D14] px-3 text-[#F8FAFC]"
                >
                  {nodes.map((node) => (
                    <option key={node.id} value={node.id}>
                      {node.name} ({getCoreType(node)})
                    </option>
                  ))}
                </select>
              ) : null
            }
            points={tsPoints}
            metric={activeMetric}
            onMetricChange={setActiveMetric}
            tabs={CHART_TABS}
            range={range}
            onRangeChange={setRange}
            loading={effectiveNodeId !== null && timeseriesQuery.isLoading}
            error={
              timeseriesQuery.isError
                ? timeseriesQuery.error instanceof Error
                  ? timeseriesQuery.error.message
                  : 'Failed to load node telemetry.'
                : null
            }
            onRetry={() => void timeseriesQuery.refetch()}
            drillTo={effectiveNodeId ? `/nodes/${effectiveNodeId}?tab=overview` : '/nodes'}
            drillLabel="Open node telemetry workbench"
          />

          <section
            aria-label="Cluster Health & Delivery"
            style={{ backgroundImage: 'var(--bg-hero-gradient)' }}
            className="waygate-card col-span-1 flex flex-col justify-between gap-4 rounded-[20px] border border-[#8B6EFF]/35 p-5 md:col-span-4 xl:col-span-4"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex flex-col gap-0.5">
                <h2 className="type-heading text-[#F8FAFC]">Cluster Health & Delivery</h2>
                <span className="type-meta text-[#A0A4B8]">
                  {alertCounts.total > 0
                    ? `${alertCounts.total} active incident${alertCounts.total === 1 ? '' : 's'} requiring triage`
                    : 'All monitored services operating normally'}
                </span>
              </div>
              <BentoDrillButton to="/alerts?tab=events&state=firing" aria-label="Open firing alerts" />
            </div>

            <div className="grid grid-cols-2 gap-2.5">
              <InsetMiniTile
                label="Critical Alerts"
                value={`${alertCounts.critical}`}
                tone={alertCounts.critical > 0 ? 'crit' : 'ok'}
              />
              <InsetMiniTile
                label="Warning & Mutes"
                value={`${alertCounts.warning}`}
                secondary={`${mutes.length} muted`}
                tone={alertCounts.warning > 0 ? 'warn' : 'default'}
              />
            </div>

            <div className="flex flex-col gap-2.5">
              <ProportionalBar
                label="Active Subscriptions"
                percent={subActiveBarPct}
                countLabel={`${subCounts.active} (${Math.round(subActiveBarPct)}%)`}
                color="violet"
              />
              <ProportionalBar
                label="Quota Limited"
                percent={subLimitedBarPct}
                countLabel={`${subCounts.limited}`}
                color="warn"
              />
              <ProportionalBar
                label="Expired / Disabled"
                percent={subExpiredBarPct}
                countLabel={`${subCounts.expiredOrDisabled}`}
                color="muted"
              />
            </div>

            <Link
              to="/alerts?tab=events&state=firing"
              className="waygate-cta-primary inline-flex min-h-10 w-full items-center justify-center rounded-full border border-white/20 px-4 text-[0.8125rem] font-medium text-white"
            >
              {alertCounts.total > 0 ? 'Triage Firing Alerts' : 'Review Alert Rules'}
            </Link>
          </section>

          {/* Row 3 Left (span 5): Live Fleet Health */}
          <section
            aria-label="Live Fleet Health"
            className="waygate-card col-span-1 flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4 md:col-span-8 xl:col-span-5"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2.5">
                <h2 className="type-heading text-[#F8FAFC]">Live Fleet Health</h2>
                <div
                  role="group"
                  aria-label="Fleet row scope"
                  className="inline-flex items-center gap-0.5 rounded-full border border-white/8 bg-[#0D0D14] p-0.5"
                >
                  <button
                    type="button"
                    aria-pressed={quickFleetMode === 'all'}
                    onClick={() => setQuickFleetMode('all')}
                    className={cn(
                      'type-meta rounded-full px-2.5 py-0.5',
                      quickFleetMode === 'all'
                        ? 'waygate-pill-active text-[#F8FAFC]'
                        : 'text-[#8B8FA3] hover:text-[#F8FAFC]',
                    )}
                  >
                    All ({nodes.length})
                  </button>
                  <button
                    type="button"
                    aria-pressed={quickFleetMode === 'enabled'}
                    onClick={() => setQuickFleetMode('enabled')}
                    className={cn(
                      'type-meta rounded-full px-2.5 py-0.5',
                      quickFleetMode === 'enabled'
                        ? 'waygate-pill-active text-[#F8FAFC]'
                        : 'text-[#8B8FA3] hover:text-[#F8FAFC]',
                    )}
                  >
                    Enabled ({nodes.filter((n) => n.enabled).length})
                  </button>
                </div>
              </div>
              <BentoDrillButton to="/nodes" aria-label="Open all nodes" />
            </div>

            {filteredFleetNodes.length === 0 ? (
              <div className="flex min-h-[120px] flex-col items-center justify-center gap-2 rounded-[12px] border border-white/6 bg-[#0D0D14] p-4 text-center">
                <p className="type-table text-[#A0A4B8]">
                  {nodes.length === 0 ? 'No nodes registered yet' : 'No nodes match the active filters'}
                </p>
                {activeFilterCount > 0 || quickFleetMode !== 'all' ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setCoreFilter('all');
                      setHealthFilter('all');
                      setQuickFleetMode('all');
                    }}
                  >
                    Reset Filters
                  </Button>
                ) : null}
              </div>
            ) : (
              <div className="flex flex-col gap-2">
                {filteredFleetNodes.map((node) => {
                  const metric = metricsById.get(node.id);
                  const coreType = getCoreType(node);
                  const healthSpec = getNodeHealthStatus(node, metric);
                  const cpuPct = metric && node.enabled ? metric.cpu_pct : null;
                  const cpuTone =
                    cpuPct === null ? 'teal' : cpuPct >= 90 ? 'crit' : cpuPct >= 75 ? 'warn' : 'teal';
                  const displayIp = node.public_ipv4 || node.public_ipv6 || node.wg_ip || node.agent_addr;
                  const subtitle = node.wg_ip
                    ? `${displayIp} · wg0 ${node.wg_ip} · ${coreType}`
                    : `${displayIp} · ${coreType}`;
                  const busyKind = nodeBusyActions[node.id] ?? null;
                  const isBusy = busyKind !== null;
                  const isSyncing = busyKind === 'sync';
                  const isRestarting = busyKind === 'restart';
                  const rowError = nodeRowErrors[node.id];
                  const configMode = node.config_mode ?? 'managed';

                  return (
                    <div
                      key={node.id}
                      data-testid={`fleet-node-row-${node.id}`}
                      className={cn(
                        'flex flex-col gap-2 rounded-[12px] border border-white/6 bg-[#171721] px-3 py-2.5',
                        !reducedMotion && washedNodeIds.has(node.id) && 'animate-row-wash',
                      )}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <TwoLineEntityCell
                          className="min-w-[200px] flex-1"
                          title={node.name}
                          subtitle={subtitle}
                          icon={
                            coreType === 'haproxy' ? (
                              <CoreHaproxy size={14} className="text-[#D67BE8]" />
                            ) : (
                              <CoreXray size={14} className="text-[#4FD1C5]" />
                            )
                          }
                          to={`/nodes/${node.id}`}
                          meter={{
                            label: 'CPU',
                            percent: cpuPct,
                            tone: cpuTone,
                          }}
                        />

                        <div className="flex flex-wrap items-center gap-1.5">
                          {node.last_error ? (
                            <StatusBadge variant="apply_error" size="sm" />
                          ) : (
                            <StatusBadge
                              tone={configMode === 'managed' ? 'violet' : 'muted'}
                              label={configMode}
                              size="sm"
                            />
                          )}

                          <StatusBadge
                            variant={healthSpec.variant}
                            tone={healthSpec.tone}
                            label={healthSpec.label}
                            size="sm"
                          />

                          <Button
                            variant="secondary"
                            size="sm"
                            loading={isSyncing}
                            disabled={isBusy}
                            aria-label={`Sync ${node.name}`}
                            leftIcon={!isSyncing ? <Refresh size={12} /> : undefined}
                            onClick={() => syncMutation.mutate(node.id)}
                          >
                            {isSyncing ? 'Syncing…' : 'Sync'}
                          </Button>

                          <Button
                            variant="ghost"
                            size="sm"
                            loading={isRestarting}
                            disabled={isBusy}
                            aria-label={`Restart ${node.name}`}
                            onClick={() => setRestartTarget(node)}
                          >
                            {isRestarting ? 'Restarting…' : 'Restart'}
                          </Button>

                          <BentoDrillButton to={`/nodes/${node.id}`} aria-label={`Inspect ${node.name}`} />
                        </div>
                      </div>

                      {rowError ? (
                        <InlineAlertBanner severity="error" code="NODE ACTION FAILED" message={rowError} />
                      ) : null}
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Row 3 Center (span 3): Fleet Distribution (RingGauge) */}
          <section
            aria-label="Fleet Distribution"
            className="waygate-card col-span-1 flex flex-col justify-between gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-4 md:col-span-4 xl:col-span-3"
          >
            <div className="flex items-center justify-between gap-2">
              <h2 className="type-heading text-[#F8FAFC]">Fleet Distribution</h2>
              <BentoDrillButton to="/nodes" aria-label="Open fleet inventory" />
            </div>

            <RingGauge centerValue={nodes.length + gateways.length} centerLabel="Fleet" slices={ringSlices} />

            <div className="flex flex-col gap-2">
              <ProportionalBar
                label="xray (VLESS + REALITY)"
                percent={nodes.length > 0 ? (fleetAggregates.xrayTotal / nodes.length) * 100 : 0}
                color="violet"
              />
              <ProportionalBar
                label="haproxy (SNI Relay)"
                percent={nodes.length > 0 ? (fleetAggregates.haproxyTotal / nodes.length) * 100 : 0}
                color="teal"
              />
            </div>

            <div className="grid grid-cols-2 gap-2">
              <InsetMiniTile
                label="Online Nodes"
                value={`${fleetAggregates.onlineCount} / ${nodes.length}`}
                tone={nodes.length > 0 && fleetAggregates.onlineCount === nodes.length ? 'ok' : 'default'}
              />
              <InsetMiniTile
                label="Needs Attention"
                value={`${fleetAggregates.attentionCount}`}
                secondary={fleetAggregates.attentionCount === 1 ? 'node' : 'nodes'}
                tone={fleetAggregates.attentionCount > 0 ? 'warn' : 'ok'}
              />
            </div>
          </section>

          {/* Row 3 Right (span 4): Recent Alert Transitions (SSE) */}
          <section
            aria-label="Recent Alert Transitions"
            className="waygate-card col-span-1 flex flex-col justify-between gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4 md:col-span-8 xl:col-span-4"
          >
            <div className="flex items-center justify-between gap-2">
              <h2 className="type-heading text-[#F8FAFC]">Recent Alert Transitions (SSE)</h2>
              <BentoDrillButton to="/alerts?tab=events" aria-label="Open alert events" />
            </div>

            {firingAlerts.length === 0 ? (
              <div className="flex min-h-[140px] flex-col items-center justify-center gap-2 rounded-[12px] border border-[#34D399]/25 bg-[#102C26]/40 p-5 text-center">
                <StatusOk size={20} className="text-[#34D399]" />
                <p className="type-table text-[#F8FAFC]">All clear · No alerts firing</p>
                <p className="type-meta text-[#A0A4B8]">
                  0 firing across {nodes.length} {nodes.length === 1 ? 'node' : 'nodes'}
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-2">
                {firingAlerts.slice(0, 5).map((ev) => {
                  const canMute = ev.rule_id !== null || ev.node_id !== null;
                  const metaIp = ev.meta?.remote_ip || ev.meta?.ip || '';
                  const subtitleParts = [ev.node_name || 'Global', metaIp, formatUtcTime(ev.fired_at)].filter(
                    Boolean,
                  );

                  return (
                    <div
                      key={ev.id}
                      data-testid={`alert-row-${ev.id}`}
                      className={cn(
                        'flex items-center justify-between gap-3 rounded-[12px] border border-white/6 bg-[#171721] px-3 py-2.5',
                        !reducedMotion && washedAlertIds.has(ev.id) && 'animate-row-wash',
                      )}
                    >
                      <div className="flex min-w-0 flex-1 items-center gap-2.5">
                        <StatusBadge
                          variant={
                            ev.severity === 'critical'
                              ? 'critical'
                              : ev.severity === 'warning'
                                ? 'warning'
                                : 'info'
                          }
                          size="sm"
                        />
                        <div className="flex min-w-0 flex-col gap-0.5">
                          <span translate="no" className="type-table truncate text-[#F8FAFC]">
                            {ev.rule_name}
                          </span>
                          <span className="type-mono-sm truncate text-[#A0A4B8]">
                            {subtitleParts.join(' · ')}
                          </span>
                        </div>
                      </div>

                      <Button
                        variant="secondary"
                        size="sm"
                        loading={mutingAlertId === ev.id}
                        disabled={!canMute || mutingAlertId === ev.id}
                        title={
                          canMute
                            ? 'Mute this alert for 1 hour'
                            : 'Global webhook alerts without a rule or node target cannot be muted'
                        }
                        onClick={() => muteAlertMutation.mutate(ev)}
                      >
                        Mute 1h
                      </Button>
                    </div>
                  );
                })}
              </div>
            )}

            <p className="type-mono-sm border-t border-white/6 pt-2 text-[#8B8FA3]">
              SSE 15s tick · {firingAlerts.length} firing across {nodes.length}{' '}
              {nodes.length === 1 ? 'node' : 'nodes'}
            </p>
          </section>
        </div>
      )}

      <ConfirmDialog
        open={restartTarget !== null}
        onOpenChange={(open) => {
          if (!open && !restartMutation.isPending) {
            setRestartTarget(null);
          }
        }}
        variant="destructive"
        title={restartTarget ? `Restart ${restartTarget.name} core?` : 'Restart core?'}
        description="Restarting the proxy core temporarily drops active client connections on this node for a few seconds."
        confirmLabel="Restart Core"
        loading={restartMutation.isPending}
        onConfirm={() => {
          if (restartTarget) {
            restartMutation.mutate(restartTarget.id);
          }
        }}
      />
    </div>
  );
}
