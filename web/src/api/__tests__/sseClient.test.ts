import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SSEClient } from '../sseClient';
import type { Schemas } from '../types';

class MockEventSource {
  static instances: MockEventSource[] = [];
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  readonly url: string;
  readyState = MockEventSource.CONNECTING;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  private listeners = new Map<string, Set<(ev: MessageEvent<string>) => void>>();

  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);
  }

  addEventListener(type: string, cb: (ev: MessageEvent<string>) => void) {
    const set = this.listeners.get(type) ?? new Set();
    set.add(cb);
    this.listeners.set(type, set);
  }

  close() {
    this.readyState = MockEventSource.CLOSED;
  }

  emitOpen() {
    this.readyState = MockEventSource.OPEN;
    this.onopen?.(new Event('open'));
  }

  emitError(closed = false) {
    if (closed) {
      this.readyState = MockEventSource.CLOSED;
    }
    this.onerror?.(new Event('error'));
  }

  emitNamed(type: string, data: unknown) {
    const ev = new MessageEvent<string>(type, { data: JSON.stringify(data) });
    for (const cb of this.listeners.get(type) ?? []) {
      cb(ev);
    }
  }
}

describe('SSEClient', () => {
  beforeEach(() => {
    MockEventSource.instances = [];
    vi.stubGlobal('EventSource', MockEventSource);
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('connects and dispatches metric_tick, node_status, and alert_transition events', () => {
    const onMetric = vi.fn();
    const onNode = vi.fn();
    const onAlert = vi.fn();
    const onStateChange = vi.fn();

    const client = new SSEClient({ onStateChange });
    client.subscribe('metric_tick', onMetric);
    client.subscribe('node_status', onNode);
    client.subscribe('alert_transition', onAlert);
    client.start();

    const es = MockEventSource.instances[0];
    expect(es?.url).toBe('/api/v1/events/stream');
    es?.emitOpen();
    expect(client.getState()).toBe('live');

    const tick: Schemas['SSEMetricTickEvent'] = {
      ts: 1796083200,
      active_alerts_count: 1,
      nodes: [],
    };
    es?.emitNamed('metric_tick', tick);
    es?.emitNamed('node_status', {
      ts: 1796083205,
      action: 'updated',
      node_id: 1,
      name: 'edge-eu-01',
      enabled: true,
      xray_up: true,
      last_seen_at: '2026-12-01T00:00:05Z',
      last_xray_version: '1.8.24',
      last_error: '',
    });
    es?.emitNamed('alert_transition', {
      ts: 1796083210,
      active_alerts_count: 1,
      event: {
        id: 10,
        rule_id: 2,
        rule_name: 'xray_down',
        node_id: 3,
        node_name: 'exit-us-03',
        source: 'rule',
        severity: 'critical',
        state: 'firing',
        value: 1,
        message: 'Agent unreachable on 203.0.113.77',
        meta: {},
        fired_at: '2026-12-01T00:00:10Z',
        resolved_at: null,
      },
    });

    expect(onMetric).toHaveBeenCalledWith(tick);
    expect(onNode).toHaveBeenCalledTimes(1);
    expect(onAlert).toHaveBeenCalledTimes(1);
    expect(client.getLastEventAt()).not.toBeNull();
    client.stop();
  });

  it('falls back to 15s polling on 503/429 or 3 errors and pauses when document.hidden', async () => {
    const onPollData = vi.fn();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/events/stream') {
        return new Response('rate limited', { status: 429 });
      }
      if (url === '/api/v1/metrics/summary') {
        return new Response(
          JSON.stringify({
            total_nodes: 1,
            enabled_nodes: 1,
            xray_up_nodes: 1,
            total_users: 2,
            active_users: 2,
            total_subscriptions: 2,
            active_subscriptions: 2,
            active_alerts_count: 0,
            nodes: [],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    });

    const client = new SSEClient({ onPollData, pollIntervalMs: 15_000 });
    client.start();

    const es = MockEventSource.instances[0];
    es?.emitError(false);
    expect(client.getState()).toBe('reconnecting');
    es?.emitError(false);
    es?.emitError(true);

    await vi.waitFor(() => {
      expect(client.getState()).toBe('polling');
      expect(onPollData).toHaveBeenCalledTimes(1);
    });

    Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
    document.dispatchEvent(new Event('visibilitychange'));
    const callsBeforeHidden = fetchSpy.mock.calls.length;
    await vi.advanceTimersByTimeAsync(30_000);
    expect(fetchSpy.mock.calls.length).toBe(callsBeforeHidden);

    Object.defineProperty(document, 'hidden', { configurable: true, get: () => false });
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.waitFor(() => {
      expect(onPollData).toHaveBeenCalledTimes(2);
    });

    client.reconnectNow();
    expect(MockEventSource.instances.length).toBe(2);
    expect(client.getState()).toBe('connecting');
    client.stop();
  });

  it('invokes onUnauthorized when stream probe returns 401 and stays stopped on visibilitychange', async () => {
    const onUnauthorized = vi.fn();
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 'unauthorized', error: 'Expired' }), { status: 401 }),
    );

    const client = new SSEClient({ onUnauthorized });
    client.start();
    const es = MockEventSource.instances[0];
    es?.emitError(true);

    await vi.waitFor(() => {
      expect(onUnauthorized).toHaveBeenCalledTimes(1);
    });

    Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
    document.dispatchEvent(new Event('visibilitychange'));
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => false });
    document.dispatchEvent(new Event('visibilitychange'));

    expect(MockEventSource.instances.length).toBe(1);
    client.stop();
  });

  it('supports manual pause/resume without reconnecting on visibilitychange while paused', () => {
    const onResume = vi.fn();
    const client = new SSEClient({ onResume });
    client.start();

    const firstEs = MockEventSource.instances[0];
    firstEs?.emitOpen();
    expect(client.getState()).toBe('live');

    client.pause();
    expect(client.getState()).toBe('paused');
    expect(client.isPaused()).toBe(true);
    expect(firstEs?.readyState).toBe(MockEventSource.CLOSED);

    // Visibility changes must not wake a manually paused stream
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
    document.dispatchEvent(new Event('visibilitychange'));
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => false });
    document.dispatchEvent(new Event('visibilitychange'));
    expect(MockEventSource.instances).toHaveLength(1);
    expect(client.getState()).toBe('paused');

    client.resume();
    expect(client.isPaused()).toBe(false);
    expect(onResume).toHaveBeenCalledTimes(1);
    expect(MockEventSource.instances).toHaveLength(2);
    MockEventSource.instances[1]?.emitOpen();
    expect(client.getState()).toBe('live');

    client.stop();
  });

  it('escapes polling fallback via exponential backoff retry back to live SSE and calls onResume', async () => {
    const onPollData = vi.fn();
    const onResume = vi.fn();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/events/stream') {
        return new Response('service unavailable', { status: 503 });
      }
      if (url === '/api/v1/metrics/summary') {
        return new Response(
          JSON.stringify({
            total_users: 1,
            active_users: 1,
            total_subscriptions: 1,
            active_subscriptions: 1,
            active_alerts_count: 0,
            nodes: [],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    });

    const client = new SSEClient({
      onPollData,
      onResume,
      pollIntervalMs: 15_000,
      sseRetryBaseMs: 30_000,
      sseRetryMaxMs: 120_000,
    });
    client.start();

    // Force immediate fallback to polling via 503 stream probe (flush async probe microtasks without advancing timers)
    MockEventSource.instances[0]?.emitError(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(client.getState()).toBe('polling');

    // First recovery attempt fires after sseRetryBaseMs (30s)
    await vi.advanceTimersByTimeAsync(29_999);
    expect(MockEventSource.instances).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(MockEventSource.instances).toHaveLength(2);
    expect(client.getState()).toBe('connecting');

    // First recovery attempt fails -> falls back to polling with doubled backoff (60s)
    MockEventSource.instances[1]?.emitError(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(client.getState()).toBe('polling');

    await vi.advanceTimersByTimeAsync(59_999);
    expect(MockEventSource.instances).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(MockEventSource.instances).toHaveLength(3);

    // Second recovery attempt succeeds -> returns to live and triggers onResume
    MockEventSource.instances[2]?.emitOpen();
    expect(client.getState()).toBe('live');
    expect(onResume).toHaveBeenCalledTimes(1);

    client.stop();
  });
});
