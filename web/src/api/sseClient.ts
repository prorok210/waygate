import { ApiError, openapiClient, unwrapOpenApi } from './client';
import type { AlertEventListResponse, MetricsSummaryResponse, SSEEventMap, SSEEventType } from './types';

export type SSEConnectionState = 'connecting' | 'live' | 'reconnecting' | 'paused' | 'polling';

const POLL_INTERVAL_MS = 15_000;
const ERROR_FALLBACK_THRESHOLD = 3;
const SSE_RETRY_BASE_MS = 30_000;
const SSE_RETRY_MAX_MS = 300_000;

export {
  hasDirtyGuardForNode,
  registerDirtyGuard,
  type DirtyGuardEntry,
  type DirtyGuardScope,
} from './dirtyGuards';

export interface SSEClientOptions {
  streamUrl?: string;
  pollIntervalMs?: number;
  sseRetryBaseMs?: number;
  sseRetryMaxMs?: number;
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
  private readonly sseRetryBaseMs: number;
  private readonly sseRetryMaxMs: number;
  private readonly options: SSEClientOptions;

  private eventSource: EventSource | null = null;
  private pollTimer: ReturnType<typeof setInterval> | null = null;
  private sseRetryTimer: ReturnType<typeof setTimeout> | null = null;
  private probeController: AbortController | null = null;
  private state: SSEConnectionState = 'connecting';
  private consecutiveErrors = 0;
  private sseRetryAttempt = 0;
  private recoveringFromPolling = false;
  private lastEventAt: number | null = null;
  private started = false;
  private manualPaused = false;
  private probing = false;
  private readonly listeners = new Map<SSEEventType, Set<(payload: never) => void>>();

  constructor(options: SSEClientOptions = {}) {
    this.streamUrl = options.streamUrl ?? '/api/v1/events/stream';
    this.pollIntervalMs = options.pollIntervalMs ?? POLL_INTERVAL_MS;
    this.sseRetryBaseMs = options.sseRetryBaseMs ?? SSE_RETRY_BASE_MS;
    this.sseRetryMaxMs = options.sseRetryMaxMs ?? SSE_RETRY_MAX_MS;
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

  getSseRetryAttempt(): number {
    return this.sseRetryAttempt;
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
    this.clearSseRetryTimer();
    this.abortProbe();
    this.recoveringFromPolling = false;
  }

  pause(): void {
    if (this.manualPaused) return;
    this.manualPaused = true;
    this.closeEventSource();
    this.stopPolling();
    this.clearSseRetryTimer();
    this.abortProbe();
    this.recoveringFromPolling = false;
    this.setState('paused');
  }

  resume(): void {
    if (!this.manualPaused) return;
    this.manualPaused = false;
    this.consecutiveErrors = 0;
    this.sseRetryAttempt = 0;
    this.recoveringFromPolling = false;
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
    this.clearSseRetryTimer();
    this.abortProbe();
    this.consecutiveErrors = 0;
    this.sseRetryAttempt = 0;
    this.recoveringFromPolling = false;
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

  private clearSseRetryTimer(): void {
    if (this.sseRetryTimer !== null) {
      clearTimeout(this.sseRetryTimer);
      this.sseRetryTimer = null;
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
    this.clearSseRetryTimer();
    this.setState('connecting');

    const es = new EventSource(this.streamUrl);
    this.eventSource = es;

    es.onopen = () => {
      if (this.eventSource !== es || this.manualPaused) return;
      const recovered = this.recoveringFromPolling;
      this.recoveringFromPolling = false;
      this.consecutiveErrors = 0;
      this.sseRetryAttempt = 0;
      this.stopPolling();
      this.clearSseRetryTimer();
      this.setState('live');
      if (recovered) {
        this.options.onResume?.();
      }
    };

    es.onerror = () => {
      if (this.eventSource !== es || !this.started || this.manualPaused) return;
      this.consecutiveErrors += 1;

      if (
        this.recoveringFromPolling ||
        es.readyState === EventSource.CLOSED ||
        this.consecutiveErrors >= ERROR_FALLBACK_THRESHOLD
      ) {
        void this.probeAndClassify(es);
      } else {
        this.setState('reconnecting');
      }
    };

    const dataEvents: readonly Exclude<SSEEventType, 'session_expired'>[] = [
      'metric_tick',
      'node_status',
      'alert_transition',
      'mirrors.updated',
      'node_tls_certs.updated',
      'cluster_pending',
    ];
    for (const eventType of dataEvents) {
      es.addEventListener(eventType, (ev) => this.dispatchEvent(eventType, ev as MessageEvent<string>));
    }
    es.addEventListener('session_expired', (ev) => this.handleSessionExpired(ev as MessageEvent<string>));
  }

  private handleSessionExpired(ev: MessageEvent<string>): void {
    let reason = 'session_expired';
    try {
      const parsed = JSON.parse(ev.data) as Partial<SSEEventMap['session_expired']> | null;
      if (parsed && typeof parsed.reason === 'string' && parsed.reason.length > 0) reason = parsed.reason;
    } catch {
      /* default reason */
    }
    this.dispatchEvent('session_expired', { data: JSON.stringify({ reason }) } as MessageEvent<string>);
    if (reason === 'role_changed') {
      this.options.onRoleChanged?.();
      this.reconnectNow();
      return;
    }
    if (reason === 'session_rotated') {
      this.closeEventSource();
      this.clearSseRetryTimer();
      this.setState('reconnecting');
      this.sseRetryTimer = setTimeout(() => this.reconnectNow(), 150);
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

      if (
        this.recoveringFromPolling ||
        failedEs.readyState === EventSource.CLOSED ||
        this.consecutiveErrors >= ERROR_FALLBACK_THRESHOLD
      ) {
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

  private scheduleSseRetry(): void {
    this.clearSseRetryTimer();
    if (!this.started || this.manualPaused || this.state !== 'polling') return;
    if (typeof EventSource === 'undefined') return;
    if (typeof document !== 'undefined' && document.hidden) return;

    const delayMs = Math.min(this.sseRetryMaxMs, this.sseRetryBaseMs * 2 ** this.sseRetryAttempt);
    this.sseRetryTimer = setTimeout(() => {
      this.sseRetryTimer = null;
      if (!this.started || this.manualPaused || this.state !== 'polling') return;
      if (typeof document !== 'undefined' && document.hidden) return;
      this.sseRetryAttempt += 1;
      this.recoveringFromPolling = true;
      this.stopPolling();
      this.connect();
    }, delayMs);
  }

  private enterPollingFallback(): void {
    if (this.manualPaused) return;
    this.recoveringFromPolling = false;
    this.closeEventSource();
    this.setState('polling');
    this.startPolling();
    this.scheduleSseRetry();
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
        unwrapOpenApi(openapiClient.GET('/api/v1/metrics/summary')),
        unwrapOpenApi(
          openapiClient.GET('/api/v1/alerts/events', {
            params: { query: { state: 'firing', limit: 50 } },
          }),
        ),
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
      this.clearSseRetryTimer();
      return;
    }

    if (this.state === 'polling') {
      this.startPolling();
      this.scheduleSseRetry();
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
