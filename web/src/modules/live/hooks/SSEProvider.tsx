import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import {
  alertsKeys,
  clusterKeys,
  metricsKeys,
  mirrorsKeys,
  nodesKeys,
  subscriptionsKeys,
} from '@/api/queryKeys';
import { SSEClient, hasDirtyGuardForNode, type SSEConnectionState } from '@/api/sseClient';
import type {
  MetricsSummaryResponse,
  NodeDetailDTO,
  SSEAlertTransitionEvent,
  SSEEventMap,
  SSEEventType,
  SSEMetricTickEvent,
  SSENodeStatusEvent,
  SSENodeTLSCertsUpdatedEvent,
} from '@/api/types';
import { SSEContext, type SSEContextValue } from './sseContext';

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
  const [lastEventAt, setLastEventAt] = useState<number | null>(null);
  const [consecutiveErrors, setConsecutiveErrors] = useState(0);

  const client = useMemo(
    () =>
      new SSEClient({
        onStateChange: (nextState, errors) => {
          setState(nextState);
          setPausedState(nextState === 'paused');
          setConsecutiveErrors(errors);
        },
        onEvent: (eventType, payload, ts) => {
          setLastEventAt(ts);
          if (eventType === 'metric_tick') {
            const tick = payload as Partial<SSEMetricTickEvent> | null | undefined;
            if (!tick || typeof tick !== 'object') return;
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(metricsKeys.summary(), (prev) =>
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
                queryClient.setQueryData<NodeDetailDTO | undefined>(nodesKeys.detail(m.node_id), (prev) => {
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
                });
              }
            }
          } else if (eventType === 'node_status') {
            const ev = payload as SSENodeStatusEvent;
            if (!hasDirtyGuardForNode(ev.node_id)) {
              void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(ev.node_id) });
            }
            void queryClient.invalidateQueries({ queryKey: nodesKeys.lists() });
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(metricsKeys.summary(), (prev) => {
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
            });
          } else if (eventType === 'alert_transition') {
            const ev = payload as SSEAlertTransitionEvent;
            void queryClient.invalidateQueries({ queryKey: alertsKeys.eventsAll() });
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(metricsKeys.summary(), (prev) =>
              prev ? { ...prev, active_alerts_count: ev.active_alerts_count } : undefined,
            );
          } else if (eventType === 'mirrors.updated') {
            void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
            void queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() });
          } else if (eventType === 'node_tls_certs.updated') {
            const ev = payload as Partial<SSENodeTLSCertsUpdatedEvent> | null | undefined;
            if (typeof ev?.node_id === 'number' && Number.isInteger(ev.node_id) && ev.node_id > 0) {
              void queryClient.invalidateQueries({ queryKey: nodesKeys.tlsCerts(ev.node_id) });
            } else {
              void queryClient.invalidateQueries({ queryKey: nodesKeys.tlsCertsAll() });
            }
          } else if (eventType === 'cluster_pending') {
            void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
          }
        },
        onPollData: (summary, firing, ts) => {
          setLastEventAt(ts);
          queryClient.setQueryData(metricsKeys.summary(), summary);
          queryClient.setQueryData(alertsKeys.events({ state: 'firing', limit: 50 }), firing);
        },
        onResume: () => {
          void queryClient.invalidateQueries({ queryKey: metricsKeys.summary() });
          void queryClient.invalidateQueries({ queryKey: nodesKeys.lists() });
          void queryClient.invalidateQueries({ queryKey: alertsKeys.eventsAll() });
          void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
          void queryClient.invalidateQueries({ queryKey: nodesKeys.tlsCertsAll() });
          void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
        },
        onUnauthorized,
        onRoleChanged,
      }),
    [queryClient, onUnauthorized, onRoleChanged],
  );

  useEffect(() => {
    if (initialPaused) {
      client.pause();
    }
    if (!enabled) {
      client.stop();
      return;
    }
    client.start();
    return () => {
      client.stop();
    };
  }, [client, enabled, initialPaused]);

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

  const value = useMemo<SSEContextValue>(
    () => ({
      state,
      paused,
      lastEventAt,
      consecutiveErrors,
      pause,
      resume,
      setPaused,
      togglePaused,
      reconnectNow,
      subscribe,
    }),
    [
      state,
      paused,
      lastEventAt,
      consecutiveErrors,
      pause,
      resume,
      setPaused,
      togglePaused,
      reconnectNow,
      subscribe,
    ],
  );

  return <SSEContext.Provider value={value}>{children}</SSEContext.Provider>;
}
