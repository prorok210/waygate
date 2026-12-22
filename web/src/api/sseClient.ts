import { ApiError, apiClient } from './client';
import type { AlertEventListResponse, MetricsSummaryResponse, SSEEventMap, SSEEventType } from './types';

export type SSEConnectionState = 'connecting' | 'live' | 'reconnecting' | 'paused' | 'polling';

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
  onRoleChanged?: () => void;
  onResume?: () => void;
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
  private manualPaused = false;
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

  isPaused(): boolean {
    return this.manualPaused;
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
    if (this.manualPaused) {
      this.setState('paused');
      return;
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

  pause(): void {
    if (this.manualPaused) return;
    this.manualPaused = true;
    this.closeEventSource();
    this.stopPolling();
    this.abortProbe();
    this.setState('paused');
  }

  resume(): void {
    if (!this.manualPaused) return;
    this.manualPaused = false;
    this.consecutiveErrors = 0;
    this.options.onResume?.();
    if (!this.started) {
      this.start();
      return;
    }
    this.connect();
  }

  setPaused(paused: boolean): void {
    if (paused) {
      this.pause();
    } else {
      this.resume();
    }
  }

  togglePaused(): void {
    this.setPaused(!this.manualPaused);
  }

  reconnectNow(): void {
    this.manualPaused = false;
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
    if (!this.started || this.manualPaused) {
      return;
    }

    if (typeof EventSource === 'undefined') {
      this.enterPollingFallback();
      return;
    }

    this.closeEventSource();
    this.setState('connecting');

    const es = new EventSource(this.streamUrl);
    this.eventSource = es;

    es.onopen = () => {
      if (this.eventSource !== es || this.manualPaused) return;
      this.consecutiveErrors = 0;
      this.stopPolling();
      this.setState('live');
    };

    es.onerror = () => {
      if (this.eventSource !== es || !this.started || this.manualPaused) return;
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
    es.addEventListener('mirrors.updated', (ev) => {
      this.dispatchEvent('mirrors.updated', ev as MessageEvent<string>);
    });
    es.addEventListener('node_tls_certs.updated', (ev) => {
      this.dispatchEvent('node_tls_certs.updated', ev as MessageEvent<string>);
    });
    es.addEventListener('cluster_pending', (ev) => {
      this.dispatchEvent('cluster_pending', ev as MessageEvent<string>);
    });
    es.addEventListener('session_expired', (ev) => {
      this.handleSessionExpired(ev as MessageEvent<string>);
    });
  }

  private handleSessionExpired(ev: MessageEvent<string>): void {
    let reason = 'session_expired';
    try {
      const parsed = JSON.parse(ev.data) as Partial<SSEEventMap['session_expired']> | null;
      if (parsed && typeof parsed.reason === 'string' && parsed.reason.length > 0) {
        reason = parsed.reason;
      }
    } catch {
      // Fall back to default session_expired reason on malformed payload.
    }
    this.dispatchEvent('session_expired', { data: JSON.stringify({ reason }) } as MessageEvent<string>);
    if (reason === 'role_changed') {
      this.options.onRoleChanged?.();
      this.reconnectNow();
      return;
    }
    this.stop();
    this.options.onUnauthorized?.();
  }

  private dispatchEvent<K extends SSEEventType>(eventType: K, ev: MessageEvent<string>): void {
    if (this.manualPaused) return;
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
    if (this.probing || !this.started || this.manualPaused) return;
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

      if (this.manualPaused || !this.started) {
        return;
      }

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
      if (this.started && !this.manualPaused && !controller.signal.aborted) {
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
    if (this.manualPaused) return;
    this.closeEventSource();
    this.setState('polling');
    this.startPolling();
  }

  private startPolling(): void {
    this.stopPolling();
    if (!this.started || this.manualPaused) return;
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
    if (!this.started || this.manualPaused || this.state !== 'polling') return;
    try {
      const [summary, firing] = await Promise.all([
        apiClient.get<MetricsSummaryResponse>('/api/v1/metrics/summary'),
        apiClient.get<AlertEventListResponse>('/api/v1/alerts/events?state=firing&limit=50'),
      ]);
      if (this.manualPaused || !this.started) return;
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
    if (!this.started || this.manualPaused || typeof document === 'undefined') return;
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
