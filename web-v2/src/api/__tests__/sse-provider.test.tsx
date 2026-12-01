import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SSEProvider } from '../sse';
import type { MetricsSummaryResponse } from '../types';

class MockProviderEventSource {
  static instances: MockProviderEventSource[] = [];
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  readonly url: string;
  readyState = MockProviderEventSource.CONNECTING;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  private listeners = new Map<string, Set<(ev: MessageEvent<string>) => void>>();

  constructor(url: string) {
    this.url = url;
    MockProviderEventSource.instances.push(this);
  }

  addEventListener(type: string, cb: (ev: MessageEvent<string>) => void) {
    const set = this.listeners.get(type) ?? new Set();
    set.add(cb);
    this.listeners.set(type, set);
  }

  close() {
    this.readyState = MockProviderEventSource.CLOSED;
  }

  emitNamed(type: string, data: unknown) {
    const ev = new MessageEvent<string>(type, { data: JSON.stringify(data) });
    for (const cb of this.listeners.get(type) ?? []) {
      cb(ev);
    }
  }
}

describe('SSEProvider metric_tick resilience', () => {
  beforeEach(() => {
    MockProviderEventSource.instances = [];
    vi.stubGlobal('EventSource', MockProviderEventSource);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('ignores missing or non-array nodes and invalid active_alerts_count in metric_tick', () => {
    const queryClient = new QueryClient();
    const initialSummary: MetricsSummaryResponse = {
      total_users: 2,
      active_users: 2,
      total_subscriptions: 2,
      active_subscriptions: 2,
      active_alerts_count: 1,
      nodes: [
        {
          node_id: 1,
          name: 'edge-eu-01',
          enabled: true,
          xray_up: true,
          last_seen_at: '2026-12-01T00:00:00Z',
          last_xray_version: '25.1.1',
          last_error: '',
          cpu_pct: 12,
          load1: 0.4,
          mem_total_bytes: 2147483648,
          mem_used_bytes: 536870912,
          disk_used_pct: 25,
          net_rx_bps: 1000,
          net_tx_bps: 2000,
          active_users: 5,
        },
      ],
    };
    queryClient.setQueryData(['metrics', 'summary'], initialSummary);

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider>
          <div>child</div>
        </SSEProvider>
      </QueryClientProvider>,
    );

    const es = MockProviderEventSource.instances[0];
    expect(es).toBeDefined();

    // Partial metric_tick missing nodes
    es?.emitNamed('metric_tick', { ts: 1796083210, active_alerts_count: 3 });
    const afterMissing = queryClient.getQueryData<MetricsSummaryResponse>(['metrics', 'summary']);
    expect(Array.isArray(afterMissing?.nodes)).toBe(true);
    expect(afterMissing?.nodes).toHaveLength(1);
    expect(afterMissing?.active_alerts_count).toBe(3);

    // Malformed metric_tick with non-array nodes and non-number active_alerts_count
    es?.emitNamed('metric_tick', { ts: 1796083220, active_alerts_count: 'bad', nodes: 'not-an-array' });
    const afterInvalid = queryClient.getQueryData<MetricsSummaryResponse>(['metrics', 'summary']);
    expect(Array.isArray(afterInvalid?.nodes)).toBe(true);
    expect(afterInvalid?.nodes).toHaveLength(1);
    expect(afterInvalid?.active_alerts_count).toBe(3);
  });
});
