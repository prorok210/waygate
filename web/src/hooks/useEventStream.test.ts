import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  SSEAlertTransitionEvent,
  SSEMetricTickEvent,
  SSENodeStatusEvent
} from "../api/types";
import { NOOP_EVENT_STREAM, useEventStreamContext } from "./eventStreamContext";
import {
  computeReconnectDelayMs,
  createEventStreamController,
  DEFAULT_SSE_BASE_RECONNECT_MS,
  DEFAULT_SSE_MAX_RECONNECT_MS,
  deriveStreamStatus,
  isDocumentHidden,
  parseSSEJson,
  type DocumentVisibilityLike,
  type EventSourceLike,
  type EventSourceMessageLike,
  type EventStreamState,
  type WindowLifecycleLike
} from "./eventStreamHelpers";
import { useEventStream } from "./useEventStream";

class MockEventSource implements EventSourceLike {
  readonly url: string;
  onopen: ((ev: unknown) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  closed = false;
  readonly listeners = new Map<string, Set<(ev: EventSourceMessageLike) => void>>();
  readonly removedEvents: string[] = [];

  constructor(url: string) {
    this.url = url;
  }

  addEventListener(type: string, listener: (ev: EventSourceMessageLike) => void): void {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }

  removeEventListener(type: string, listener: (ev: EventSourceMessageLike) => void): void {
    this.removedEvents.push(type);
    this.listeners.get(type)?.delete(listener);
  }

  close(): void {
    this.closed = true;
  }

  emitOpen(): void {
    this.onopen?.({});
  }

  emitError(): void {
    this.onerror?.({});
  }

  emitNamed(type: string, data: string): void {
    const set = this.listeners.get(type);
    if (!set) {
      return;
    }
    for (const fn of set) {
      fn({ data });
    }
  }
}

function createMockDocument(initialHidden = false): DocumentVisibilityLike & {
  hidden: boolean;
  visibilityState: string;
  triggerVisibilityChange: (hidden: boolean) => void;
  listenerCount: () => number;
} {
  const listeners = new Set<() => void>();
  const doc = {
    hidden: initialHidden,
    visibilityState: initialHidden ? "hidden" : "visible",
    addEventListener: (_type: string, fn: () => void) => {
      listeners.add(fn);
    },
    removeEventListener: (_type: string, fn: () => void) => {
      listeners.delete(fn);
    },
    triggerVisibilityChange: (hidden: boolean) => {
      doc.hidden = hidden;
      doc.visibilityState = hidden ? "hidden" : "visible";
      for (const fn of listeners) {
        fn();
      }
    },
    listenerCount: () => listeners.size
  };
  return doc;
}

function createMockWindow(): WindowLifecycleLike & {
  trigger: (type: "pagehide" | "pageshow") => void;
  listenerCount: (type: string) => number;
} {
  const listeners = new Map<string, Set<() => void>>();
  return {
    addEventListener: (type: string, fn: () => void) => {
      let set = listeners.get(type);
      if (!set) {
        set = new Set();
        listeners.set(type, set);
      }
      set.add(fn);
    },
    removeEventListener: (type: string, fn: () => void) => {
      listeners.get(type)?.delete(fn);
    },
    trigger: (type: "pagehide" | "pageshow") => {
      for (const fn of listeners.get(type) ?? []) {
        fn();
      }
    },
    listenerCount: (type: string) => listeners.get(type)?.size ?? 0
  };
}

describe("eventStreamHelpers & useEventStream", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("computes bounded exponential reconnect backoff and derives stream status safely", () => {
    expect(computeReconnectDelayMs(0)).toBe(DEFAULT_SSE_BASE_RECONNECT_MS);
    expect(computeReconnectDelayMs(1)).toBe(2000);
    expect(computeReconnectDelayMs(2)).toBe(4000);
    expect(computeReconnectDelayMs(5)).toBe(DEFAULT_SSE_MAX_RECONNECT_MS);
    expect(computeReconnectDelayMs(20)).toBe(DEFAULT_SSE_MAX_RECONNECT_MS);
    expect(computeReconnectDelayMs(-3)).toBe(DEFAULT_SSE_BASE_RECONNECT_MS);
    expect(computeReconnectDelayMs(Number.NaN)).toBe(DEFAULT_SSE_BASE_RECONNECT_MS);

    expect(
      deriveStreamStatus({
        enabled: false,
        manualPaused: false,
        visibilityPaused: false,
        connected: true
      })
    ).toBe("paused");
    expect(
      deriveStreamStatus({
        enabled: true,
        manualPaused: true,
        visibilityPaused: false,
        connected: true
      })
    ).toBe("paused");
    expect(
      deriveStreamStatus({
        enabled: true,
        manualPaused: false,
        visibilityPaused: true,
        connected: true
      })
    ).toBe("paused");
    expect(
      deriveStreamStatus({
        enabled: true,
        manualPaused: false,
        visibilityPaused: false,
        connected: true
      })
    ).toBe("live");
    expect(
      deriveStreamStatus({
        enabled: true,
        manualPaused: false,
        visibilityPaused: false,
        connected: false
      })
    ).toBe("reconnecting");

    expect(isDocumentHidden(null)).toBe(false);
    expect(isDocumentHidden({ hidden: true, visibilityState: "visible" })).toBe(true);
    expect(isDocumentHidden({ hidden: false, visibilityState: "hidden" })).toBe(true);
    expect(isDocumentHidden({ hidden: false, visibilityState: "visible" })).toBe(false);
  });

  it("parses SSE JSON safely without console.error on invalid payloads", () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    expect(parseSSEJson<{ ok: boolean }>('{"ok":true}')).toEqual({ ok: true });
    expect(parseSSEJson("")).toBeNull();
    expect(parseSSEJson("   ")).toBeNull();
    expect(parseSSEJson("{bad-json")).toBeNull();
    expect(parseSSEJson('"primitive"')).toBeNull();
    expect(parseSSEJson(123)).toBeNull();
    expect(errorSpy).not.toHaveBeenCalled();
  });

  it("safely no-ops in Node SSR when EventSource is undefined", () => {
    const states: EventStreamState[] = [];
    const controller = createEventStreamController({
      url: "/api/v1/events/stream",
      enabled: true,
      getDocument: () => null,
      getWindow: () => null,
      onStateChange: (s) => states.push(s)
    });
    controller.start();
    expect(controller.getState().status).toBe("reconnecting");
    controller.toggleManualPaused();
    expect(controller.getState().status).toBe("paused");
    controller.dispose();

    function HookProbe() {
      const ctx = useEventStreamContext();
      const stream = useEventStream({ url: "/api/v1/events/stream", enabled: true });
      return createElement(
        "div",
        null,
        `${ctx.status}:${stream.status}:${String(NOOP_EVENT_STREAM.liveEnabled)}`
      );
    }

    const html = renderToStaticMarkup(createElement(HookProbe));
    expect(html).toContain("live:paused:true");
  });

  it("connects, dispatches named SSE events, ignores malformed JSON, and closes cleanly on dispose", () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const sources: MockEventSource[] = [];
    const doc = createMockDocument(false);
    const win = createMockWindow();
    const metricTicks: SSEMetricTickEvent[] = [];
    const nodeStatuses: SSENodeStatusEvent[] = [];
    const alertTransitions: SSEAlertTransitionEvent[] = [];
    const states: EventStreamState[] = [];

    const controller = createEventStreamController({
      url: "/api/v1/events/stream",
      enabled: true,
      now: () => 1700000123000,
      createEventSource: (u) => {
        const es = new MockEventSource(u);
        sources.push(es);
        return es;
      },
      getDocument: () => doc,
      getWindow: () => win,
      onStateChange: (s) => states.push(s),
      onMetricTick: (ev) => metricTicks.push(ev),
      onNodeStatus: (ev) => nodeStatuses.push(ev),
      onAlertTransition: (ev) => alertTransitions.push(ev)
    });

    controller.start();
    expect(sources).toHaveLength(1);
    expect(sources[0].url).toBe("/api/v1/events/stream");
    expect(controller.getState().status).toBe("reconnecting");

    sources[0].emitOpen();
    expect(controller.getState().status).toBe("live");
    expect(controller.getState().connected).toBe(true);

    // Malformed JSON, missing data, and incomplete objects are silently ignored
    sources[0].emitNamed("metric_tick", "{invalid");
    for (const fn of sources[0].listeners.get("metric_tick") ?? []) {
      fn(undefined as unknown as EventSourceMessageLike);
      fn({} as EventSourceMessageLike);
    }
    sources[0].emitNamed("node_status", '{"ts":1700000000}');
    sources[0].emitNamed("alert_transition", "null");
    expect(metricTicks).toHaveLength(0);
    expect(nodeStatuses).toHaveLength(0);
    expect(alertTransitions).toHaveLength(0);

    const tickPayload: SSEMetricTickEvent = {
      ts: 1700000010,
      active_alerts_count: 2,
      nodes: [
        {
          node_id: 1,
          name: "eu-1",
          enabled: true,
          xray_up: true,
          active_users: 5,
          cpu_pct: 32.5,
          mem_used_bytes: 512,
          mem_total_bytes: 1024,
          net_rx_bps: 1000,
          net_tx_bps: 2000,
          disk_used_pct: 22.1,
          load1: 0.35,
          last_seen_at: "2026-11-28T21:20:00Z",
          last_xray_version: "1.8.24",
          last_error: ""
        }
      ]
    };
    sources[0].emitNamed("metric_tick", JSON.stringify(tickPayload));
    expect(metricTicks).toEqual([tickPayload]);
    expect(controller.getState().lastEventAt).toBe(1700000123000);

    const statusPayload: SSENodeStatusEvent = {
      ts: 1700000011,
      action: "updated",
      node_id: 2,
      name: "eu-2",
      enabled: true,
      xray_up: false,
      last_seen_at: null,
      last_xray_version: "",
      last_error: "dial timeout"
    };
    sources[0].emitNamed("node_status", JSON.stringify(statusPayload));
    expect(nodeStatuses).toEqual([statusPayload]);

    const alertPayload: SSEAlertTransitionEvent = {
      ts: 1700000012,
      active_alerts_count: 1,
      event: {
        id: 42,
        rule_id: 3,
        rule_name: "High CPU",
        node_id: 1,
        node_name: "eu-1",
        source: "rule",
        state: "firing",
        severity: "warning",
        value: 91.5,
        message: "CPU >= 85%",
        meta: {},
        fired_at: "2026-11-28T21:20:00Z",
        resolved_at: null
      }
    };
    sources[0].emitNamed("alert_transition", JSON.stringify(alertPayload));
    expect(alertTransitions).toEqual([alertPayload]);
    expect(states.some((s) => s.status === "live")).toBe(true);

    controller.dispose();
    expect(sources[0].closed).toBe(true);
    expect(sources[0].removedEvents.sort()).toEqual([
      "alert_transition",
      "metric_tick",
      "node_status"
    ]);
    expect(doc.listenerCount()).toBe(0);
    expect(win.listenerCount("pagehide")).toBe(0);
    expect(win.listenerCount("pageshow")).toBe(0);
    expect(errorSpy).not.toHaveBeenCalled();
  });

  it("handles bounded exponential backoff reconnect, manual Live/Pause, visibilitychange, pagehide, and logout disable", () => {
    vi.useFakeTimers();
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const sources: MockEventSource[] = [];
    const doc = createMockDocument(false);
    const win = createMockWindow();

    const controller = createEventStreamController({
      url: "/api/v1/events/stream",
      enabled: true,
      baseReconnectMs: 1000,
      maxReconnectMs: 4000,
      createEventSource: (u) => {
        const es = new MockEventSource(u);
        sources.push(es);
        return es;
      },
      getDocument: () => doc,
      getWindow: () => win
    });

    controller.start();
    expect(sources).toHaveLength(1);
    sources[0].emitOpen();
    expect(controller.getState().status).toBe("live");

    // 1st error -> closes broken source, waits 1000ms
    sources[0].emitError();
    expect(sources[0].closed).toBe(true);
    expect(controller.getState().status).toBe("reconnecting");

    vi.advanceTimersByTime(999);
    expect(sources).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(sources).toHaveLength(2);

    // 2nd error -> waits 2000ms
    sources[1].emitError();
    vi.advanceTimersByTime(1999);
    expect(sources).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(sources).toHaveLength(3);

    // 3rd error -> waits capped 4000ms
    sources[2].emitError();
    vi.advanceTimersByTime(4000);
    expect(sources).toHaveLength(4);
    sources[3].emitOpen();
    expect(controller.getState().status).toBe("live");

    // visibilitychange hidden -> auto-pauses & closes without marking manualPaused
    doc.triggerVisibilityChange(true);
    expect(sources[3].closed).toBe(true);
    expect(controller.getState().status).toBe("paused");
    expect(controller.getState().manualPaused).toBe(false);
    expect(controller.getState().liveEnabled).toBe(true);

    // Returning visible auto-resumes when not manually paused
    doc.triggerVisibilityChange(false);
    expect(sources).toHaveLength(5);
    sources[4].emitOpen();
    expect(controller.getState().status).toBe("live");

    // Duplicate visible visibilitychange while already connected does not recreate EventSource
    doc.triggerVisibilityChange(false);
    expect(sources).toHaveLength(5);
    expect(sources[4].closed).toBe(false);
    expect(controller.getState().status).toBe("live");

    // Manual pause blocks visibilitychange auto-resume
    controller.toggleManualPaused();
    expect(sources[4].closed).toBe(true);
    expect(controller.getState().status).toBe("paused");
    expect(controller.getState().manualPaused).toBe(true);
    expect(controller.getState().liveEnabled).toBe(false);

    doc.triggerVisibilityChange(true);
    doc.triggerVisibilityChange(false);
    expect(sources).toHaveLength(5);
    expect(controller.getState().status).toBe("paused");

    // Manual resume reconnects
    controller.toggleManualPaused();
    expect(sources).toHaveLength(6);
    sources[5].emitOpen();
    expect(controller.getState().status).toBe("live");

    // pagehide closes active source cleanly
    win.trigger("pagehide");
    expect(sources[5].closed).toBe(true);
    win.trigger("pageshow");
    expect(sources).toHaveLength(7);

    // Logout / 401 disable closes source immediately and blocks reconnects
    controller.setEnabled(false);
    expect(sources[6].closed).toBe(true);
    expect(controller.getState().status).toBe("paused");
    vi.advanceTimersByTime(10_000);
    expect(sources).toHaveLength(7);

    controller.dispose();
    expect(errorSpy).not.toHaveBeenCalled();
  });
});
