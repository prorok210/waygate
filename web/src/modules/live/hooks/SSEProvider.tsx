import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { hasAnyDirtyGuard, hasDirtyGuardForNode, hasDirtyGuardForScope } from '@/api/dirtyGuards';
import {
  alertsKeys,
  clusterKeys,
  metricsKeys,
  mirrorsKeys,
  nodesKeys,
  subscriptionsKeys,
  usersKeys,
} from '@/api/queryKeys';
import { SSEClient, type SSEConnectionState } from '@/api/sseClient';
import type { Schemas, SSEEventMap, SSEEventType } from '@/api/types';
import {
  SSEConnectionStateContext,
  SSEControlsContext,
  type SSEConnectionStateValue,
  type SSEControlsValue,
} from './sseContext';

const INVALIDATION_COALESCE_MS = 150;

interface PendingInvalidation {
  queryKey: readonly unknown[];
  exact?: boolean;
  predicate?: (query: { queryKey: readonly unknown[] }) => boolean;
}

function isSubscriptionCoreQuery(query: { queryKey: readonly unknown[] }): boolean {
  const key = query.queryKey;
  if (key[0] !== 'subscriptions') return false;
  return key[2] !== 'links' && key[2] !== 'devices';
}

function createInvalidationCoalescer(
  queryClient: ReturnType<typeof useQueryClient>,
  delayMs = INVALIDATION_COALESCE_MS,
) {
  const pendingQueue = new Map<string, PendingInvalidation>();
  let flushTimer: ReturnType<typeof setTimeout> | null = null;

  const clear = () => {
    if (flushTimer !== null) {
      clearTimeout(flushTimer);
      flushTimer = null;
    }
    pendingQueue.clear();
  };

  const flush = () => {
    if (flushTimer !== null) {
      clearTimeout(flushTimer);
      flushTimer = null;
    }
    if (pendingQueue.size === 0) return;
    const entries = Array.from(pendingQueue.values());
    pendingQueue.clear();
    for (const entry of entries) {
      void queryClient.invalidateQueries({
        queryKey: entry.queryKey,
        ...(entry.exact ? { exact: true } : {}),
        ...(entry.predicate ? { predicate: entry.predicate } : {}),
      });
    }
  };

  const schedule = (
    queryKey: readonly unknown[],
    exact = false,
    predicate?: (query: { queryKey: readonly unknown[] }) => boolean,
  ) => {
    const id = `${exact ? 'E' : 'P'}:${predicate ? 'F' : 'A'}:${JSON.stringify(queryKey)}`;
    pendingQueue.set(id, { queryKey, exact, predicate });
    if (flushTimer === null) {
      flushTimer = setTimeout(flush, delayMs);
    }
  };

  return { schedule, flush, clear };
}

export interface SSEProviderProps {
  enabled?: boolean;
  initialPaused?: boolean;
  onUnauthorized?: () => void;
  onRoleChanged?: () => void;
  children: ReactNode;
}

export function SSEProvider({
  enabled = true,
  initialPaused = false,
  onUnauthorized,
  onRoleChanged,
  children,
}: SSEProviderProps) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<SSEConnectionState>(initialPaused ? 'paused' : 'connecting');
  const [paused, setPausedState] = useState(initialPaused);
  const [consecutiveErrors, setConsecutiveErrors] = useState(0);

  const { client, clearPendingInvalidations } = useMemo(() => {
    const coalescer = createInvalidationCoalescer(queryClient);

    const instance = new SSEClient({
      onStateChange: (nextState, errors) => {
        setState((prev) => (prev === nextState ? prev : nextState));
        setPausedState((prev) => (prev === (nextState === 'paused') ? prev : nextState === 'paused'));
        setConsecutiveErrors((prev) => (prev === errors ? prev : errors));
      },
      onEvent: (eventType, payload) => {
        if (eventType === 'metric_tick') {
          const tick = payload as Partial<Schemas['SSEMetricTickEvent']> | null | undefined;
          if (!tick || typeof tick !== 'object') return;
          queryClient.setQueryData<Schemas['MetricsSummaryResponse'] | undefined>(
            metricsKeys.summary(),
            (prev) =>
              prev
                ? {
                    ...prev,
                    active_alerts_count:
                      typeof tick.active_alerts_count === 'number' &&
                      Number.isFinite(tick.active_alerts_count)
                        ? tick.active_alerts_count
                        : prev.active_alerts_count,
                    nodes: Array.isArray(tick.nodes) ? tick.nodes : prev.nodes,
                  }
                : undefined,
          );
          if (Array.isArray(tick.nodes)) {
            for (const m of tick.nodes) {
              queryClient.setQueryData<Schemas['NodeDetailDTO'] | undefined>(
                nodesKeys.detail(m.node_id),
                (prev) => {
                  if (!prev) return undefined;
                  return {
                    ...prev,
                    latest_metrics: {
                      ts:
                        typeof tick.ts === 'number' && Number.isFinite(tick.ts)
                          ? tick.ts
                          : (prev.latest_metrics?.ts ?? Math.floor(Date.now() / 1000)),
                      cpu_pct: m.cpu_pct,
                      mem_used_bytes: m.mem_used_bytes,
                      mem_total_bytes: m.mem_total_bytes,
                      disk_used_pct: m.disk_used_pct,
                      net_rx_bps: m.net_rx_bps,
                      net_tx_bps: m.net_tx_bps,
                      load1: m.load1,
                      active_users: m.active_users,
                      xray_up: m.xray_up,
                    },
                    xray_status: {
                      ...prev.xray_status,
                      xray_up: m.xray_up,
                      active_users: m.active_users,
                      last_seen_at: m.last_seen_at ?? prev.xray_status.last_seen_at,
                    },
                  };
                },
              );
            }
          }
          if (!hasAnyDirtyGuard(['subscription', 'form'])) {
            coalescer.schedule(usersKeys.root());
            coalescer.schedule(subscriptionsKeys.all(), false, isSubscriptionCoreQuery);
          }
        } else if (eventType === 'node_status') {
          const ev = payload as Schemas['SSENodeStatusEvent'];
          if (!hasDirtyGuardForNode(ev.node_id)) {
            coalescer.schedule(nodesKeys.detail(ev.node_id), true);
          }
          coalescer.schedule(nodesKeys.lists());
          queryClient.setQueryData<Schemas['MetricsSummaryResponse'] | undefined>(
            metricsKeys.summary(),
            (prev) => {
              if (!prev) return undefined;
              return {
                ...prev,
                nodes: prev.nodes.map((node) =>
                  node.node_id === ev.node_id
                    ? {
                        ...node,
                        name: ev.name,
                        enabled: ev.enabled,
                        xray_up: ev.xray_up,
                        last_seen_at: ev.last_seen_at,
                      }
                    : node,
                ),
              };
            },
          );
        } else if (eventType === 'alert_transition') {
          const ev = payload as Schemas['SSEAlertTransitionEvent'];
          coalescer.schedule(alertsKeys.eventsAll());
          queryClient.setQueryData<Schemas['MetricsSummaryResponse'] | undefined>(
            metricsKeys.summary(),
            (prev) => (prev ? { ...prev, active_alerts_count: ev.active_alerts_count } : undefined),
          );
        } else if (eventType === 'mirrors.updated') {
          if (!hasDirtyGuardForScope('subscription')) {
            coalescer.schedule(mirrorsKeys.all());
            coalescer.schedule(subscriptionsKeys.all());
          }
        } else if (eventType === 'node_tls_certs.updated') {
          const ev = payload as Partial<Schemas['SSENodeTLSCertsUpdatedEvent']> | null | undefined;
          if (typeof ev?.node_id === 'number' && Number.isInteger(ev.node_id) && ev.node_id > 0) {
            if (!hasDirtyGuardForNode(ev.node_id)) {
              coalescer.schedule(nodesKeys.tlsCerts(ev.node_id), true);
            }
          } else if (!hasDirtyGuardForScope('node')) {
            coalescer.schedule(nodesKeys.tlsCertsAll());
          }
        } else if (eventType === 'cluster_pending') {
          coalescer.schedule(clusterKeys.pending(), true);
        }
      },
      onPollData: (summary, firing) => {
        queryClient.setQueryData(metricsKeys.summary(), summary);
        queryClient.setQueryData(alertsKeys.events({ state: 'firing', limit: 50 }), firing);
      },
      onResume: () => {
        coalescer.flush();
        void queryClient.invalidateQueries({ queryKey: metricsKeys.summary(), exact: true });
        void queryClient.invalidateQueries({ queryKey: nodesKeys.lists() });
        void queryClient.invalidateQueries({ queryKey: alertsKeys.eventsAll() });
        if (!hasDirtyGuardForScope('subscription')) {
          void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
        }
        if (!hasAnyDirtyGuard(['subscription', 'form'])) {
          void queryClient.invalidateQueries({ queryKey: usersKeys.root() });
          void queryClient.invalidateQueries({
            queryKey: subscriptionsKeys.all(),
            predicate: isSubscriptionCoreQuery,
          });
        }
        if (!hasDirtyGuardForScope('node')) {
          void queryClient.invalidateQueries({ queryKey: nodesKeys.tlsCertsAll() });
        }
        void queryClient.invalidateQueries({ queryKey: clusterKeys.pending(), exact: true });
      },
      onUnauthorized,
      onRoleChanged,
    });

    return { client: instance, clearPendingInvalidations: coalescer.clear };
  }, [queryClient, onUnauthorized, onRoleChanged]);

  useEffect(() => {
    if (initialPaused) {
      client.pause();
    }
    if (!enabled) {
      client.stop();
      return () => {
        clearPendingInvalidations();
      };
    }
    client.start();
    return () => {
      clearPendingInvalidations();
      client.stop();
    };
  }, [client, clearPendingInvalidations, enabled, initialPaused]);

  const pause = useCallback(() => {
    client.pause();
  }, [client]);

  const resume = useCallback(() => {
    client.resume();
  }, [client]);

  const setPaused = useCallback(
    (nextPaused: boolean) => {
      client.setPaused(nextPaused);
    },
    [client],
  );

  const togglePaused = useCallback(() => {
    client.togglePaused();
  }, [client]);

  const reconnectNow = useCallback(() => {
    client.reconnectNow();
  }, [client]);

  const subscribe = useCallback(
    <K extends SSEEventType>(eventType: K, handler: (payload: SSEEventMap[K]) => void) => {
      return client.subscribe(eventType, handler);
    },
    [client],
  );

  const controlsValue = useMemo<SSEControlsValue>(
    () => ({
      pause,
      resume,
      setPaused,
      togglePaused,
      reconnectNow,
      subscribe,
    }),
    [pause, resume, setPaused, togglePaused, reconnectNow, subscribe],
  );

  const stateValue = useMemo<SSEConnectionStateValue>(
    () => ({
      state,
      paused,
      consecutiveErrors,
    }),
    [state, paused, consecutiveErrors],
  );

  return (
    <SSEControlsContext.Provider value={controlsValue}>
      <SSEConnectionStateContext.Provider value={stateValue}>{children}</SSEConnectionStateContext.Provider>
    </SSEControlsContext.Provider>
  );
}
