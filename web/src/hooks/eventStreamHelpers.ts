import type {
  SSEAlertTransitionEvent,
  SSEEventName,
  SSEMetricTickEvent,
  SSENodeStatusEvent,
  SSEStreamStatus
} from "../api/types";

export const DEFAULT_SSE_BASE_RECONNECT_MS = 1000;
export const DEFAULT_SSE_MAX_RECONNECT_MS = 30_000;
export const SSE_EVENT_NAMES: readonly SSEEventName[] = [
  "metric_tick",
  "node_status",
  "alert_transition"
];

export interface EventSourceMessageLike {
  data: string;
}

export interface EventSourceLike {
  readonly readyState?: number;
  onopen: ((ev: unknown) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  addEventListener: (type: string, listener: (ev: EventSourceMessageLike) => void) => void;
  removeEventListener: (type: string, listener: (ev: EventSourceMessageLike) => void) => void;
  close: () => void;
}

export interface DocumentVisibilityLike {
  hidden?: boolean;
  visibilityState?: string;
  addEventListener?: (type: string, listener: () => void) => void;
  removeEventListener?: (type: string, listener: () => void) => void;
}

export interface WindowLifecycleLike {
  addEventListener?: (type: string, listener: () => void) => void;
  removeEventListener?: (type: string, listener: () => void) => void;
}

export interface EventStreamState {
  status: SSEStreamStatus;
  manualPaused: boolean;
  liveEnabled: boolean;
  visibilityPaused: boolean;
  connected: boolean;
  lastEventAt: number | null;
}

export interface EventStreamHandlers {
  onMetricTick?: (event: SSEMetricTickEvent) => void;
  onNodeStatus?: (event: SSENodeStatusEvent) => void;
  onAlertTransition?: (event: SSEAlertTransitionEvent) => void;
}

export interface EventStreamControllerOptions extends EventStreamHandlers {
  url: string;
  enabled?: boolean;
  baseReconnectMs?: number;
  maxReconnectMs?: number;
  now?: () => number;
  createEventSource?: (url: string) => EventSourceLike | null;
  getDocument?: () => DocumentVisibilityLike | null | undefined;
  getWindow?: () => WindowLifecycleLike | null | undefined;
  setTimer?: (fn: () => void, ms: number) => ReturnType<typeof setTimeout>;
  clearTimer?: (id: ReturnType<typeof setTimeout>) => void;
  onStateChange?: (state: EventStreamState) => void;
}

export interface EventStreamController {
  start: () => void;
  getState: () => EventStreamState;
  setEnabled: (enabled: boolean) => void;
  setUrl: (url: string) => void;
  setManualPaused: (paused: boolean) => void;
  toggleManualPaused: () => void;
  dispose: () => void;
}

export function computeReconnectDelayMs(
  attempt: number,
  baseMs: number = DEFAULT_SSE_BASE_RECONNECT_MS,
  maxMs: number = DEFAULT_SSE_MAX_RECONNECT_MS
): number {
  const safeBase =
    Number.isFinite(baseMs) && baseMs > 0 ? baseMs : DEFAULT_SSE_BASE_RECONNECT_MS;
  const safeMax =
    Number.isFinite(maxMs) && maxMs >= safeBase
      ? maxMs
      : Math.max(safeBase, DEFAULT_SSE_MAX_RECONNECT_MS);
  const safeAttempt = Number.isFinite(attempt) ? Math.max(0, Math.floor(attempt)) : 0;
  return Math.min(safeMax, safeBase * 2 ** Math.min(safeAttempt, 10));
}

export function parseSSEJson<T>(rawData: unknown): T | null {
  if (typeof rawData !== "string" || !rawData.trim()) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(rawData);
    return parsed && typeof parsed === "object" ? (parsed as T) : null;
  } catch {
    return null;
  }
}

export function isDocumentHidden(
  doc?: Pick<DocumentVisibilityLike, "hidden" | "visibilityState"> | null
): boolean {
  return Boolean(doc?.hidden || doc?.visibilityState === "hidden");
}

export function deriveStreamStatus(params: {
  enabled: boolean;
  manualPaused: boolean;
  visibilityPaused: boolean;
  connected: boolean;
}): SSEStreamStatus {
  if (!params.enabled || params.manualPaused || params.visibilityPaused) {
    return "paused";
  }
  if (params.connected) {
    return "live";
  }
  return "reconnecting";
}

function isValidMetricTickEvent(value: unknown): value is SSEMetricTickEvent {
  if (!value || typeof value !== "object") {
    return false;
  }
  const obj = value as Partial<SSEMetricTickEvent>;
  return (
    typeof obj.ts === "number" &&
    typeof obj.active_alerts_count === "number" &&
    Array.isArray(obj.nodes)
  );
}

function isValidNodeStatusEvent(value: unknown): value is SSENodeStatusEvent {
  if (!value || typeof value !== "object") {
    return false;
  }
  const obj = value as Partial<SSENodeStatusEvent>;
  return (
    typeof obj.ts === "number" &&
    typeof obj.node_id === "number" &&
    typeof obj.action === "string"
  );
}

function isValidAlertTransitionEvent(value: unknown): value is SSEAlertTransitionEvent {
  if (!value || typeof value !== "object") {
    return false;
  }
  const obj = value as Partial<SSEAlertTransitionEvent>;
  return (
    typeof obj.ts === "number" &&
    typeof obj.active_alerts_count === "number" &&
    Boolean(obj.event && typeof obj.event === "object")
  );
}

function defaultCreateEventSource(url: string): EventSourceLike | null {
  if (typeof EventSource === "undefined") {
    return null;
  }
  return new EventSource(url) as unknown as EventSourceLike;
}

function defaultGetDocument(): DocumentVisibilityLike | null {
  return typeof document !== "undefined" ? document : null;
}

function defaultGetWindow(): WindowLifecycleLike | null {
  return typeof window !== "undefined" ? window : null;
}

function statesEqual(a: EventStreamState | null, b: EventStreamState): boolean {
  return (
    a !== null &&
    a.status === b.status &&
    a.manualPaused === b.manualPaused &&
    a.liveEnabled === b.liveEnabled &&
    a.visibilityPaused === b.visibilityPaused &&
    a.connected === b.connected &&
    a.lastEventAt === b.lastEventAt
  );
}

type BoundListeners = Array<[SSEEventName, (ev: EventSourceMessageLike) => void]>;

function detachAndCloseSource(
  source: EventSourceLike | null,
  listeners: BoundListeners
): void {
  if (!source) {
    return;
  }
  source.onopen = null;
  source.onerror = null;
  for (const [eventName, fn] of listeners) {
    source.removeEventListener(eventName, fn);
  }
  try {
    source.close();
  } catch {
    // Ignore close errors from already-closed or synthetic sources.
  }
}

class EventStreamControllerImpl implements EventStreamController {
  private readonly options: EventStreamControllerOptions;
  private readonly createES: (url: string) => EventSourceLike | null;
  private readonly getDoc: () => DocumentVisibilityLike | null | undefined;
  private readonly getWin: () => WindowLifecycleLike | null | undefined;
  private readonly setTimer: (fn: () => void, ms: number) => ReturnType<typeof setTimeout>;
  private readonly clearTimer: (id: ReturnType<typeof setTimeout>) => void;
  private readonly now: () => number;
  private readonly baseReconnectMs: number;
  private readonly maxReconnectMs: number;

  private url: string;
  private enabled: boolean;
  private manualPaused = false;
  private visibilityPaused: boolean;
  private connected = false;
  private lastEventAt: number | null = null;
  private attempt = 0;
  private disposed = false;
  private started = false;
  private activeSource: EventSourceLike | null = null;
  private activeListeners: BoundListeners = [];
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private lastEmitted: EventStreamState | null = null;

  constructor(options: EventStreamControllerOptions) {
    this.options = options;
    this.createES = options.createEventSource ?? defaultCreateEventSource;
    this.getDoc = options.getDocument ?? defaultGetDocument;
    this.getWin = options.getWindow ?? defaultGetWindow;
    this.setTimer = options.setTimer ?? ((fn, ms) => globalThis.setTimeout(fn, ms));
    this.clearTimer = options.clearTimer ?? ((id) => globalThis.clearTimeout(id));
    this.now = options.now ?? (() => Date.now());
    this.baseReconnectMs = options.baseReconnectMs ?? DEFAULT_SSE_BASE_RECONNECT_MS;
    this.maxReconnectMs = options.maxReconnectMs ?? DEFAULT_SSE_MAX_RECONNECT_MS;
    this.url = options.url;
    this.enabled = options.enabled ?? true;
    this.visibilityPaused = isDocumentHidden(this.getDoc());
  }

  getState = (): EventStreamState => ({
    status: deriveStreamStatus({
      enabled: this.enabled,
      manualPaused: this.manualPaused,
      visibilityPaused: this.visibilityPaused,
      connected: this.connected
    }),
    manualPaused: this.manualPaused,
    liveEnabled: !this.manualPaused,
    visibilityPaused: this.visibilityPaused,
    connected: this.connected,
    lastEventAt: this.lastEventAt
  });

  start = (): void => {
    if (this.disposed || this.started) {
      return;
    }
    this.started = true;
    this.visibilityPaused = isDocumentHidden(this.getDoc());
    this.getDoc()?.addEventListener?.("visibilitychange", this.onVisibilityChange);
    this.getWin()?.addEventListener?.("pagehide", this.onPageHide);
    this.getWin()?.addEventListener?.("pageshow", this.onPageShow);
    this.emitState();
    this.connect();
  };

  setEnabled = (nextEnabled: boolean): void => {
    if (this.disposed || this.enabled === nextEnabled) {
      return;
    }
    this.enabled = nextEnabled;
    if (!this.enabled) {
      this.haltConnection();
      return;
    }
    this.resumeConnection();
  };

  setUrl = (nextUrl: string): void => {
    if (this.disposed || this.url === nextUrl) {
      return;
    }
    this.url = nextUrl;
    this.closeActiveSource();
    this.clearReconnectTimer();
    this.connected = false;
    this.attempt = 0;
    this.emitState();
    this.connect();
  };

  setManualPaused = (paused: boolean): void => {
    if (this.disposed || this.manualPaused === paused) {
      return;
    }
    this.manualPaused = paused;
    if (this.manualPaused) {
      this.haltConnection();
      return;
    }
    this.resumeConnection();
  };

  toggleManualPaused = (): void => {
    this.setManualPaused(!this.manualPaused);
  };

  dispose = (): void => {
    if (this.disposed) {
      return;
    }
    this.disposed = true;
    this.getDoc()?.removeEventListener?.("visibilitychange", this.onVisibilityChange);
    this.getWin()?.removeEventListener?.("pagehide", this.onPageHide);
    this.getWin()?.removeEventListener?.("pageshow", this.onPageShow);
    this.clearReconnectTimer();
    this.closeActiveSource();
    this.connected = false;
  };

  private emitState(): void {
    if (this.disposed) {
      return;
    }
    const next = this.getState();
    if (statesEqual(this.lastEmitted, next)) {
      return;
    }
    this.lastEmitted = next;
    this.options.onStateChange?.(next);
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer !== null) {
      this.clearTimer(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  private closeActiveSource(): void {
    const source = this.activeSource;
    const listeners = this.activeListeners;
    this.activeSource = null;
    this.activeListeners = [];
    detachAndCloseSource(source, listeners);
  }

  private haltConnection(): void {
    this.closeActiveSource();
    this.clearReconnectTimer();
    this.connected = false;
    this.emitState();
  }

  private resumeConnection(): void {
    this.attempt = 0;
    this.visibilityPaused = isDocumentHidden(this.getDoc());
    this.emitState();
    this.connect();
  }

  private canConnect(): boolean {
    return (
      !this.disposed &&
      this.started &&
      this.enabled &&
      !this.manualPaused &&
      !this.visibilityPaused &&
      Boolean(this.url)
    );
  }

  private scheduleReconnect(): void {
    this.clearReconnectTimer();
    if (!this.canConnect()) {
      return;
    }
    const delay = computeReconnectDelayMs(
      this.attempt,
      this.baseReconnectMs,
      this.maxReconnectMs
    );
    this.attempt += 1;
    this.reconnectTimer = this.setTimer(() => {
      this.reconnectTimer = null;
      this.connect();
    }, delay);
  }

  private handleIncomingEvent<T>(
    source: EventSourceLike,
    raw: EventSourceMessageLike | null | undefined,
    guard: (val: unknown) => val is T,
    cb?: (parsed: T) => void
  ): void {
    if (this.disposed || source !== this.activeSource) {
      return;
    }
    const parsed = parseSSEJson<unknown>(raw?.data);
    if (!guard(parsed)) {
      return;
    }
    this.connected = true;
    this.lastEventAt = this.now();
    this.emitState();
    cb?.(parsed);
  }

  private connect(): void {
    if (!this.canConnect()) {
      return;
    }
    this.clearReconnectTimer();
    this.closeActiveSource();
    const source = this.createES(this.url);
    if (!source) {
      return;
    }
    this.activeSource = source;
    source.onopen = () => {
      if (this.disposed || source !== this.activeSource) {
        return;
      }
      this.attempt = 0;
      this.connected = true;
      this.emitState();
    };
    source.onerror = () => {
      if (this.disposed || source !== this.activeSource) {
        return;
      }
      this.closeActiveSource();
      this.connected = false;
      this.emitState();
      this.scheduleReconnect();
    };
    this.activeListeners = [
      [
        "metric_tick",
        (ev) =>
          this.handleIncomingEvent(
            source,
            ev,
            isValidMetricTickEvent,
            this.options.onMetricTick
          )
      ],
      [
        "node_status",
        (ev) =>
          this.handleIncomingEvent(
            source,
            ev,
            isValidNodeStatusEvent,
            this.options.onNodeStatus
          )
      ],
      [
        "alert_transition",
        (ev) =>
          this.handleIncomingEvent(
            source,
            ev,
            isValidAlertTransitionEvent,
            this.options.onAlertTransition
          )
      ]
    ];
    for (const [name, fn] of this.activeListeners) {
      source.addEventListener(name, fn);
    }
  }

  private readonly onVisibilityChange = (): void => {
    if (this.disposed) {
      return;
    }
    this.visibilityPaused = isDocumentHidden(this.getDoc());
    if (this.visibilityPaused) {
      this.haltConnection();
      return;
    }
    this.emitState();
    if (this.canConnect() && !this.activeSource) {
      this.attempt = 0;
      this.connect();
    }
  };

  private readonly onPageHide = (): void => {
    if (!this.disposed) {
      this.haltConnection();
    }
  };

  private readonly onPageShow = (): void => {
    if (this.disposed) {
      return;
    }
    this.visibilityPaused = isDocumentHidden(this.getDoc());
    if (this.canConnect() && !this.activeSource) {
      this.attempt = 0;
      this.emitState();
      this.connect();
    }
  };
}

export function createEventStreamController(
  options: EventStreamControllerOptions
): EventStreamController {
  return new EventStreamControllerImpl(options);
}
