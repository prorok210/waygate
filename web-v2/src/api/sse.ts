import { createContext, createElement, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { ApiError, apiClient } from './client';
import type {
  AlertEventListResponse,
  MetricsSummaryResponse,
  SSEAlertTransitionEvent,
  SSEEventMap,
  SSEEventType,
  SSEMetricTickEvent,
  SSENodeStatusEvent,
} from './types';

export type SSEConnectionState = 'connecting' | 'live' | 'reconnecting' | 'polling';

const POLL_INTERVAL_MS = 15_000;
const ERROR_FALLBACK_THRESHOLD = 3;

export interface DirtyGuardEntry {
  nodeId?: number;
  isDirty: () => boolean;
  onRemoteUpdate: () => void;
}

const dirtyGuards = new Set<DirtyGuardEntry>();

export function registerDirtyGuard(entry: DirtyGuardEntry): () => void {
  dirtyGuards.add(entry);
  return () => {
    dirtyGuards.delete(entry);
  };
}

export function hasDirtyGuardForNode(nodeId: number): boolean {
  let matched = false;
  for (const guard of dirtyGuards) {
    if (guard.isDirty() && (guard.nodeId === undefined || guard.nodeId === nodeId)) {
      guard.onRemoteUpdate();
      matched = true;
    }
  }
  return matched;
}

export interface SSEClientOptions {
  streamUrl?: string;
  pollIntervalMs?: number;
  onStateChange?: (state: SSEConnectionState, consecutiveErrors: number) => void;
  onEvent?: <K extends SSEEventType>(eventType: K, payload: SSEEventMap[K], ts: number) => void;
  onPollData?: (summary: MetricsSummaryResponse, firingAlerts: AlertEventListResponse, ts: number) => void;
  onUnauthorized?: () => void;
}

export class SSEClient {
  private readonly streamUrl: string;
  private readonly pollIntervalMs: number;
  private readonly options: SSEClientOptions;

  private eventSource: EventSource | null = null;
  private pollTimer: ReturnType<typeof setInterval> | null = null;
  private probeController: AbortController | null = null;
  private state: SSEConnectionState = 'connecting';
  private consecutiveErrors = 0;
  private lastEventAt: number | null = null;
  private started = false;
  private probing = false;
  private readonly listeners = new Map<SSEEventType, Set<(payload: never) => void>>();

  constructor(options: SSEClientOptions = {}) {
    this.streamUrl = options.streamUrl ?? '/api/v1/events/stream';
    this.pollIntervalMs = options.pollIntervalMs ?? POLL_INTERVAL_MS;
    this.options = options;
  }

  getState(): SSEConnectionState {
    return this.state;
  }

  getLastEventAt(): number | null {
    return this.lastEventAt;
  }

  getConsecutiveErrors(): number {
    return this.consecutiveErrors;
  }

  start(): void {
    if (this.started) return;
    this.started = true;
    if (typeof document !== 'undefined') {
      document.addEventListener('visibilitychange', this.handleVisibilityChange);
    }
    this.connect();
  }

  stop(): void {
    this.started = false;
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', this.handleVisibilityChange);
    }
    this.closeEventSource();
    this.stopPolling();
    this.abortProbe();
  }

  reconnectNow(): void {
    if (!this.started) {
      this.start();
      return;
    }
    this.closeEventSource();
    this.stopPolling();
    this.abortProbe();
    this.consecutiveErrors = 0;
    this.setState('connecting');
    this.connect();
  }

  subscribe<K extends SSEEventType>(eventType: K, handler: (payload: SSEEventMap[K]) => void): () => void {
    let bucket = this.listeners.get(eventType);
    if (!bucket) {
      bucket = new Set();
      this.listeners.set(eventType, bucket);
    }
    const wrapped = handler as (payload: never) => void;
    bucket.add(wrapped);
    return () => {
      bucket?.delete(wrapped);
    };
  }

  private setState(next: SSEConnectionState): void {
    this.state = next;
    this.options.onStateChange?.(next, this.consecutiveErrors);
  }

  private closeEventSource(): void {
    if (this.eventSource) {
      this.eventSource.close();
      this.eventSource = null;
    }
  }

  private abortProbe(): void {
    if (this.probeController) {
      this.probeController.abort();
      this.probeController = null;
    }
    this.probing = false;
  }

  private connect(): void {
    if (!this.started || typeof EventSource === 'undefined') {
      if (this.started) {
        this.enterPollingFallback();
      }
      return;
    }

    this.closeEventSource();
    this.setState('connecting');

    const es = new EventSource(this.streamUrl);
    this.eventSource = es;

    es.onopen = () => {
      if (this.eventSource !== es) return;
      this.consecutiveErrors = 0;
      this.stopPolling();
      this.setState('live');
    };

    es.onerror = () => {
      if (this.eventSource !== es || !this.started) return;
      this.consecutiveErrors += 1;

      if (es.readyState === EventSource.CLOSED || this.consecutiveErrors >= ERROR_FALLBACK_THRESHOLD) {
        void this.probeAndClassify(es);
      } else {
        this.setState('reconnecting');
      }
    };

    es.addEventListener('metric_tick', (ev) => {
      this.dispatchEvent('metric_tick', ev as MessageEvent<string>);
    });
    es.addEventListener('node_status', (ev) => {
      this.dispatchEvent('node_status', ev as MessageEvent<string>);
    });
    es.addEventListener('alert_transition', (ev) => {
      this.dispatchEvent('alert_transition', ev as MessageEvent<string>);
    });
  }

  private dispatchEvent<K extends SSEEventType>(eventType: K, ev: MessageEvent<string>): void {
    try {
      const payload = JSON.parse(ev.data) as SSEEventMap[K];
      const ts = Date.now();
      this.lastEventAt = ts;
      this.options.onEvent?.(eventType, payload, ts);
      const bucket = this.listeners.get(eventType);
      if (bucket) {
        for (const fn of bucket) {
          (fn as (p: SSEEventMap[K]) => void)(payload);
        }
      }
    } catch {
      // Ignore malformed SSE JSON payload
    }
  }

  private async probeAndClassify(failedEs: EventSource): Promise<void> {
    if (this.probing || !this.started) return;
    this.probing = true;
    this.abortProbe();
    this.probing = true;

    const controller = new AbortController();
    this.probeController = controller;

    try {
      const res = await fetch(this.streamUrl, {
        method: 'GET',
        credentials: 'same-origin',
        headers: { Accept: 'text/event-stream' },
        signal: controller.signal,
      });

      if (res.status === 401) {
        this.stop();
        this.options.onUnauthorized?.();
        return;
      }

      if (res.status === 429 || res.status === 503) {
        this.enterPollingFallback();
        return;
      }

      if (res.ok) {
        controller.abort();
      }

      if (failedEs.readyState === EventSource.CLOSED || this.consecutiveErrors >= ERROR_FALLBACK_THRESHOLD) {
        this.enterPollingFallback();
      } else {
        this.setState('reconnecting');
      }
    } catch {
      if (this.started && !controller.signal.aborted) {
        this.enterPollingFallback();
      }
    } finally {
      this.probing = false;
      if (this.probeController === controller) {
        this.probeController = null;
      }
    }
  }

  private enterPollingFallback(): void {
    this.closeEventSource();
    this.setState('polling');
    this.startPolling();
  }

  private startPolling(): void {
    this.stopPolling();
    if (!this.started) return;
    if (typeof document !== 'undefined' && document.hidden) return;

    void this.runPoll();
    this.pollTimer = setInterval(() => {
      if (typeof document !== 'undefined' && document.hidden) return;
      void this.runPoll();
    }, this.pollIntervalMs);
  }

  private stopPolling(): void {
    if (this.pollTimer !== null) {
      clearInterval(this.pollTimer);
      this.pollTimer = null;
    }
  }

  private async runPoll(): Promise<void> {
    if (!this.started || this.state !== 'polling') return;
    try {
      const [summary, firing] = await Promise.all([
        apiClient.get<MetricsSummaryResponse>('/api/v1/metrics/summary'),
        apiClient.get<AlertEventListResponse>('/api/v1/alerts/events?state=firing&limit=50'),
      ]);
      const ts = Date.now();
      this.lastEventAt = ts;
      this.options.onPollData?.(summary, firing, ts);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        this.stop();
        this.options.onUnauthorized?.();
      }
    }
  }

  private handleVisibilityChange = (): void => {
    if (!this.started || typeof document === 'undefined') return;
    if (document.hidden) {
      this.stopPolling();
      return;
    }

    if (this.state === 'polling') {
      this.startPolling();
      return;
    }

    if (
      this.state === 'reconnecting' ||
      !this.eventSource ||
      this.eventSource.readyState === EventSource.CLOSED
    ) {
      this.reconnectNow();
    }
  };
}

export interface SSEContextValue {
  state: SSEConnectionState;
  lastEventAt: number | null;
  consecutiveErrors: number;
  reconnectNow: () => void;
  subscribe: <K extends SSEEventType>(eventType: K, handler: (payload: SSEEventMap[K]) => void) => () => void;
}

const SSEContext = createContext<SSEContextValue | null>(null);

export interface SSEProviderProps {
  enabled?: boolean;
  onUnauthorized?: () => void;
  children: ReactNode;
}

export function SSEProvider({ enabled = true, onUnauthorized, children }: SSEProviderProps) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<SSEConnectionState>('connecting');
  const [lastEventAt, setLastEventAt] = useState<number | null>(null);
  const [consecutiveErrors, setConsecutiveErrors] = useState(0);

  const client = useMemo(
    () =>
      new SSEClient({
        onStateChange: (nextState, errors) => {
          setState(nextState);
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
          }
        },
        onPollData: (summary, firing, ts) => {
          setLastEventAt(ts);
          queryClient.setQueryData(['metrics', 'summary'], summary);
          queryClient.setQueryData(['alerts', 'events', { state: 'firing', limit: 50 }], firing);
        },
        onUnauthorized,
      }),
    [queryClient, onUnauthorized],
  );

  useEffect(() => {
    if (!enabled) {
      client.stop();
      return;
    }
    client.start();
    return () => {
      client.stop();
    };
  }, [client, enabled]);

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
      lastEventAt,
      consecutiveErrors,
      reconnectNow,
      subscribe,
    }),
    [state, lastEventAt, consecutiveErrors, reconnectNow, subscribe],
  );

  return createElement(SSEContext.Provider, { value }, children);
}

export function useSSE(): SSEContextValue {
  const ctx = useContext(SSEContext);
  if (!ctx) {
    throw new Error('useSSE must be used within an SSEProvider');
  }
  return ctx;
}
