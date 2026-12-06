import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { SSEClient, hasDirtyGuardForNode, type SSEConnectionState } from '@/api/sseClient';
import type {
  MetricsSummaryResponse,
  SSEAlertTransitionEvent,
  SSEEventMap,
  SSEEventType,
  SSEMetricTickEvent,
  SSENodeStatusEvent,
} from '@/api/types';
import { SSEContext, type SSEContextValue } from './sseContext';

export interface SSEProviderProps {
  enabled?: boolean;
  initialPaused?: boolean;
  onUnauthorized?: () => void;
  children: ReactNode;
}

export function SSEProvider({
  enabled = true,
  initialPaused = false,
  onUnauthorized,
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
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(['metrics', 'summary'], (prev) =>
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
          } else if (eventType === 'node_status') {
            const ev = payload as SSENodeStatusEvent;
            if (!hasDirtyGuardForNode(ev.node_id)) {
              void queryClient.invalidateQueries({ queryKey: ['nodes', 'detail', ev.node_id] });
            }
            void queryClient.invalidateQueries({ queryKey: ['nodes', 'list'] });
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(['metrics', 'summary'], (prev) => {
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
            void queryClient.invalidateQueries({ queryKey: ['alerts', 'events'] });
            queryClient.setQueryData<MetricsSummaryResponse | undefined>(['metrics', 'summary'], (prev) =>
              prev ? { ...prev, active_alerts_count: ev.active_alerts_count } : undefined,
            );
          } else if (eventType === 'mirrors.updated') {
            void queryClient.invalidateQueries({ queryKey: ['mirrors'] });
            void queryClient.invalidateQueries({ queryKey: ['subscriptions'] });
          }
        },
        onPollData: (summary, firing, ts) => {
          setLastEventAt(ts);
          queryClient.setQueryData(['metrics', 'summary'], summary);
          queryClient.setQueryData(['alerts', 'events', { state: 'firing', limit: 50 }], firing);
        },
        onResume: () => {
          void queryClient.invalidateQueries({ queryKey: ['metrics', 'summary'] });
          void queryClient.invalidateQueries({ queryKey: ['nodes', 'list'] });
          void queryClient.invalidateQueries({ queryKey: ['alerts', 'events'] });
          void queryClient.invalidateQueries({ queryKey: ['mirrors'] });
        },
        onUnauthorized,
      }),
    [queryClient, onUnauthorized],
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
