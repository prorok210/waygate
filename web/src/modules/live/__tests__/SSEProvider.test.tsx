import { useEffect } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { SSEProvider, useDirtyGuard, useSSE, useSSEConnectionState, useSSESubscribe } from '@/modules/live';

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

  emitOpen() {
    this.readyState = MockProviderEventSource.OPEN;
    this.onopen?.(new Event('open'));
  }

  emitNamed(type: string, data: unknown) {
    const ev = new MessageEvent<string>(type, { data: JSON.stringify(data) });
    for (const cb of this.listeners.get(type) ?? []) {
      cb(ev);
    }
  }
}

function LiveControlsHarness() {
  const { state, paused, togglePaused, pause, resume } = useSSE();
  return (
    <div>
      <span data-testid="sse-state">{state}</span>
      <span data-testid="sse-paused">{String(paused)}</span>
      <button type="button" onClick={togglePaused}>
        Toggle
      </button>
      <button type="button" onClick={pause}>
        Pause
      </button>
      <button type="button" onClick={resume}>
        Resume
      </button>
    </div>
  );
}

describe('SSEProvider', () => {
  beforeEach(() => {
    MockProviderEventSource.instances = [];
    vi.stubGlobal('EventSource', MockProviderEventSource);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('ignores missing or non-array nodes and invalid active_alerts_count in metric_tick', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
    const initialSummary: Schemas['MetricsSummaryResponse'] = {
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
    act(() => {
      es?.emitNamed('metric_tick', { ts: 1796083210, active_alerts_count: 3 });
    });
    const afterMissing = queryClient.getQueryData<Schemas['MetricsSummaryResponse']>(['metrics', 'summary']);
    expect(Array.isArray(afterMissing?.nodes)).toBe(true);
    expect(afterMissing?.nodes).toHaveLength(1);
    expect(afterMissing?.active_alerts_count).toBe(3);

    // Malformed metric_tick with non-array nodes and non-number active_alerts_count
    act(() => {
      es?.emitNamed('metric_tick', { ts: 1796083220, active_alerts_count: 'bad', nodes: 'not-an-array' });
    });
    const afterInvalid = queryClient.getQueryData<Schemas['MetricsSummaryResponse']>(['metrics', 'summary']);
    expect(Array.isArray(afterInvalid?.nodes)).toBe(true);
    expect(afterInvalid?.nodes).toHaveLength(1);
    expect(afterInvalid?.active_alerts_count).toBe(3);
  });

  it('supports pause/resume toggle, drops events while paused, and invalidates queries on resume', async () => {
    const user = userEvent.setup({ delay: null });
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider>
          <LiveControlsHarness />
        </SSEProvider>
      </QueryClientProvider>,
    );

    const firstEs = MockProviderEventSource.instances[0];
    expect(firstEs).toBeDefined();
    act(() => {
      firstEs?.emitOpen();
    });

    expect(screen.getByTestId('sse-state')).toHaveTextContent('live');
    expect(screen.getByTestId('sse-paused')).toHaveTextContent('false');

    await user.click(screen.getByRole('button', { name: 'Toggle' }));
    expect(screen.getByTestId('sse-state')).toHaveTextContent('paused');
    expect(screen.getByTestId('sse-paused')).toHaveTextContent('true');
    expect(firstEs?.readyState).toBe(MockProviderEventSource.CLOSED);

    await user.click(screen.getByRole('button', { name: 'Toggle' }));
    expect(screen.getByTestId('sse-paused')).toHaveTextContent('false');
    expect(MockProviderEventSource.instances).toHaveLength(2);
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['metrics', 'summary'], exact: true });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'list'] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['alerts', 'events'] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['cluster', 'pending'], exact: true });

    act(() => {
      MockProviderEventSource.instances[1]?.emitOpen();
    });
    expect(screen.getByTestId('sse-state')).toHaveTextContent('live');
  });

  it('starts paused without opening EventSource when initialPaused is true', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider initialPaused>
          <LiveControlsHarness />
        </SSEProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByTestId('sse-state')).toHaveTextContent('paused');
    expect(screen.getByTestId('sse-paused')).toHaveTextContent('true');
    expect(MockProviderEventSource.instances).toHaveLength(0);
  });

  it('invalidates mirrors and subscriptions queries on mirrors.updated event after coalescing', () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

      render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <div>child</div>
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      act(() => {
        es?.emitNamed('mirrors.updated', { ts: 1796083250, mirror_id: 1 });
        es?.emitNamed('mirrors.updated', { ts: 1796083251, mirror_id: 2 });
      });

      expect(invalidateSpy).not.toHaveBeenCalled();

      act(() => {
        vi.advanceTimersByTime(150);
      });

      expect(invalidateSpy).toHaveBeenCalledTimes(2);
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['mirrors'] });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['subscriptions'] });
    } finally {
      vi.useRealTimers();
    }
  });

  it('invalidates node tlsCerts query on node_tls_certs.updated event with exact key', () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

      render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <div>child</div>
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      act(() => {
        es?.emitNamed('node_tls_certs.updated', { node_id: 7, timestamp: 1796083250 });
      });

      act(() => {
        vi.advanceTimersByTime(150);
      });

      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'tlsCerts', 7], exact: true });
    } finally {
      vi.useRealTimers();
    }
  });

  it('closes stream and triggers onUnauthorized on session_expired revocation event', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
    const onUnauthorized = vi.fn();

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider onUnauthorized={onUnauthorized}>
          <div>child</div>
        </SSEProvider>
      </QueryClientProvider>,
    );

    const es = MockProviderEventSource.instances[0];
    expect(es).toBeDefined();

    act(() => {
      es?.emitNamed('session_expired', { reason: 'logout' });
    });

    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(es?.readyState).toBe(2);
  });

  it('invokes onRoleChanged and reconnects on session_expired role_changed event', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
    const onUnauthorized = vi.fn();
    const onRoleChanged = vi.fn();

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider onUnauthorized={onUnauthorized} onRoleChanged={onRoleChanged}>
          <div>child</div>
        </SSEProvider>
      </QueryClientProvider>,
    );

    const es = MockProviderEventSource.instances[0];
    expect(es).toBeDefined();

    act(() => {
      es?.emitNamed('session_expired', { reason: 'role_changed' });
    });

    expect(onRoleChanged).toHaveBeenCalledTimes(1);
    expect(onUnauthorized).not.toHaveBeenCalled();
    expect(MockProviderEventSource.instances.length).toBeGreaterThanOrEqual(2);
  });

  it('reconnects without signing out on session_expired session_rotated event', () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
      const onUnauthorized = vi.fn();

      render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider onUnauthorized={onUnauthorized}>
            <div>child</div>
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      act(() => {
        es?.emitNamed('session_expired', { reason: 'session_rotated' });
      });

      expect(onUnauthorized).not.toHaveBeenCalled();
      expect(es?.readyState).toBe(2);

      act(() => {
        vi.advanceTimersByTime(200);
      });

      expect(MockProviderEventSource.instances.length).toBeGreaterThanOrEqual(2);
      expect(onUnauthorized).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it('scopes dirtyGuards so editing a chain never suppresses node_status updates, while a dirty node guard scopes strictly to its nodeId', () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

      function DirtyGuardHarness({ chainDirty, nodeDirtyId }: { chainDirty: boolean; nodeDirtyId?: number }) {
        const chainGuard = useDirtyGuard({ isDirty: chainDirty, scope: 'chain' });
        const nodeGuard = useDirtyGuard({
          isDirty: nodeDirtyId !== undefined,
          scope: 'node',
          nodeId: nodeDirtyId,
        });
        return (
          <div>
            <span data-testid="chain-remote-update">{String(chainGuard.hasRemoteUpdate)}</span>
            <span data-testid="node-remote-update">{String(nodeGuard.hasRemoteUpdate)}</span>
          </div>
        );
      }

      const { rerender } = render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <DirtyGuardHarness chainDirty />
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      // Chain dirty guard must NOT suppress node_status invalidation for node 7
      act(() => {
        es?.emitNamed('node_status', {
          ts: 1796083260,
          action: 'updated',
          node_id: 7,
          name: 'edge-de-07',
          enabled: true,
          xray_up: true,
          last_seen_at: '2026-12-01T00:01:00Z',
          last_xray_version: '25.1.1',
          last_error: '',
        });
        vi.advanceTimersByTime(150);
      });

      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'list'] });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'detail', 7], exact: true });
      expect(screen.getByTestId('chain-remote-update')).toHaveTextContent('false');

      invalidateSpy.mockClear();

      // Activate node-scoped dirty guard for node 7 only
      rerender(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <DirtyGuardHarness chainDirty={false} nodeDirtyId={7} />
          </SSEProvider>
        </QueryClientProvider>,
      );

      act(() => {
        es?.emitNamed('node_status', {
          ts: 1796083270,
          action: 'updated',
          node_id: 7,
          name: 'edge-de-07',
          enabled: true,
          xray_up: true,
          last_seen_at: '2026-12-01T00:01:10Z',
          last_xray_version: '25.1.1',
          last_error: '',
        });
        vi.advanceTimersByTime(150);
      });
      expect(invalidateSpy).not.toHaveBeenCalledWith({ queryKey: ['nodes', 'detail', 7], exact: true });
      expect(screen.getByTestId('node-remote-update')).toHaveTextContent('true');

      // Unrelated node 8 must STILL invalidate even while node 7 is dirty
      act(() => {
        es?.emitNamed('node_status', {
          ts: 1796083280,
          action: 'updated',
          node_id: 8,
          name: 'exit-nl-08',
          enabled: true,
          xray_up: true,
          last_seen_at: '2026-12-01T00:01:20Z',
          last_xray_version: '25.1.1',
          last_error: '',
        });
        vi.advanceTimersByTime(150);
      });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'detail', 8], exact: true });
    } finally {
      vi.useRealTimers();
    }
  });

  it('coalesces a burst of 10 rapid node_status events into 1 invalidation per unique key', () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

      render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <div>child</div>
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      act(() => {
        for (let i = 0; i < 10; i += 1) {
          es?.emitNamed('node_status', {
            ts: 1796083400 + i,
            action: 'updated',
            node_id: 7,
            name: 'edge-de-07',
            enabled: true,
            xray_up: true,
            last_seen_at: '2026-12-01T00:01:00Z',
            last_xray_version: '25.1.1',
            last_error: '',
          });
        }
      });

      expect(invalidateSpy).not.toHaveBeenCalled();

      act(() => {
        vi.advanceTimersByTime(150);
      });

      expect(invalidateSpy).toHaveBeenCalledTimes(2);
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'detail', 7], exact: true });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'list'] });
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not re-render SSE consumers on metric_tick and keeps useSSESubscribe isolated from connectionState changes', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { gcTime: 0 } } });
    const onStateRender = vi.fn();
    const onSubscribeRender = vi.fn();
    const tickHandler = vi.fn();

    function StateConsumer() {
      const { state } = useSSEConnectionState();
      useEffect(() => {
        onStateRender();
      });
      return <span data-testid="state-only">{state}</span>;
    }

    function SubscribeOnlyConsumer() {
      const subscribe = useSSESubscribe();
      useEffect(() => {
        onSubscribeRender();
      });
      useEffect(() => subscribe('metric_tick', tickHandler), [subscribe]);
      return <span data-testid="sub-only">{typeof subscribe}</span>;
    }

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider>
          <StateConsumer />
          <SubscribeOnlyConsumer />
        </SSEProvider>
      </QueryClientProvider>,
    );

    const es = MockProviderEventSource.instances[0];
    expect(es).toBeDefined();

    // Open connection -> state consumer re-renders, subscribe-only consumer does NOT re-render
    const subRendersBeforeOpen = onSubscribeRender.mock.calls.length;
    act(() => {
      es?.emitOpen();
    });
    expect(screen.getByTestId('state-only')).toHaveTextContent('live');
    expect(onSubscribeRender).toHaveBeenCalledTimes(subRendersBeforeOpen);

    // Emit 10 metric_tick events -> subscriber receives all 10 ticks while NEITHER consumer re-renders
    const stateRendersBeforeTicks = onStateRender.mock.calls.length;
    const subRendersBeforeTicks = onSubscribeRender.mock.calls.length;
    act(() => {
      for (let i = 0; i < 10; i += 1) {
        es?.emitNamed('metric_tick', { ts: 1796083300 + i, active_alerts_count: 0, nodes: [] });
      }
    });
    expect(tickHandler).toHaveBeenCalledTimes(10);
    expect(onStateRender).toHaveBeenCalledTimes(stateRendersBeforeTicks);
    expect(onSubscribeRender).toHaveBeenCalledTimes(subRendersBeforeTicks);
  });

  it('invalidates users and subscriptions queries on metric_tick unless a subscription/form dirty guard is active', async () => {
    vi.useFakeTimers();
    try {
      const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
      const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

      function GuardHarness({ isDirty }: { isDirty: boolean }) {
        useDirtyGuard({
          scope: 'subscription',
          isDirty,
        });
        return null;
      }

      const { rerender } = render(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <GuardHarness isDirty={false} />
          </SSEProvider>
        </QueryClientProvider>,
      );

      const es = MockProviderEventSource.instances[0];
      expect(es).toBeDefined();

      act(() => {
        es?.emitNamed('metric_tick', { ts: 1796083400, active_alerts_count: 0, nodes: [] });
        vi.advanceTimersByTime(200);
      });

      const invalidatedKeys = invalidateSpy.mock.calls.map((call) => call[0]?.queryKey);
      expect(invalidatedKeys).toContainEqual(['users']);
      expect(invalidatedKeys).toContainEqual(['subscriptions']);
      const subCall = invalidateSpy.mock.calls.find(
        (call) => JSON.stringify(call[0]?.queryKey) === JSON.stringify(['subscriptions']),
      );
      const predicate = subCall?.[0]?.predicate;
      expect(predicate).toBeDefined();
      expect(predicate?.({ queryKey: ['subscriptions', {}] } as never)).toBe(true);
      expect(predicate?.({ queryKey: ['subscriptions', 1] } as never)).toBe(true);
      expect(predicate?.({ queryKey: ['subscriptions', 1, 'links'] } as never)).toBe(false);
      expect(predicate?.({ queryKey: ['subscriptions', 1, 'devices'] } as never)).toBe(false);

      invalidateSpy.mockClear();
      rerender(
        <QueryClientProvider client={queryClient}>
          <SSEProvider>
            <GuardHarness isDirty={true} />
          </SSEProvider>
        </QueryClientProvider>,
      );

      act(() => {
        es?.emitNamed('metric_tick', { ts: 1796083415, active_alerts_count: 0, nodes: [] });
        vi.advanceTimersByTime(200);
      });

      expect(invalidateSpy).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });
});
