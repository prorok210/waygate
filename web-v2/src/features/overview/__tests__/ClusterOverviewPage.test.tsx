import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SSEProvider } from '../../../api/sse';
import type {
  AlertEventListResponse,
  AlertMuteListResponse,
  GatewayListResponse,
  MetricsSummaryResponse,
  MetricsTimeseriesResponse,
  NodeDTO,
  NodeListResponse,
  SubscriptionListResponse,
} from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { ClusterOverviewPage } from '../ClusterOverviewPage';

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  readonly url: string;
  readyState = FakeEventSource.CONNECTING;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  private listeners = new Map<string, Set<(ev: MessageEvent<string>) => void>>();

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (ev: MessageEvent<string>) => void) {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }

  emitOpen() {
    this.readyState = FakeEventSource.OPEN;
    this.onopen?.(new Event('open'));
  }

  emitEvent(type: string, data: unknown) {
    const ev = { data: JSON.stringify(data) } as MessageEvent<string>;
    const set = this.listeners.get(type);
    if (set) {
      for (const fn of set) {
        fn(ev);
      }
    }
  }

  close() {
    this.readyState = FakeEventSource.CLOSED;
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeNode(overrides: Partial<NodeDTO>): NodeDTO {
  return {
    id: 1,
    name: 'edge-eu-01',
    core_type: 'haproxy',
    config_mode: 'template',
    enabled: true,
    behind_sni_mux: false,
    exit_sni_mux: false,
    client_transport: 'xhttp',
    cover_tls_port: 9443,
    direct_port: 8443,
    transit_port: 8444,
    transit_transport: 'xhttp',
    reality_mode: 'self_steal',
    reality_dest: '',
    reality_public_key: 'example-pubkey',
    reality_short_id: 'a1b2c3d4',
    reality_sni: 'edge.example.com',
    public_domain: 'edge.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '2001:db8::10',
    publish_ipv6: false,
    wg_ip: '10.250.0.10',
    agent_addr: '10.250.0.10:9223',
    dns_provider_id: null,
    dns_provider_meta: {},
    ip_provider_id: null,
    ip_provider_meta: {},
    host_label_base: 'Edge',
    last_config_hash: '8f3a9c12',
    last_xray_version: '25.1.1',
    last_core_version: '2.9.0',
    last_seen_at: '2026-12-01T00:00:00Z',
    last_error: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

const SAMPLE_NODES: NodeListResponse = {
  items: [
    makeNode({ id: 1, name: 'edge-eu-01', core_type: 'haproxy', config_mode: 'template' }),
    makeNode({
      id: 2,
      name: 'core-de-02',
      core_type: 'xray',
      config_mode: 'managed',
      public_ipv4: '198.51.100.42',
      wg_ip: '10.250.0.11',
      agent_addr: '10.250.0.11:9223',
    }),
    makeNode({
      id: 3,
      name: 'exit-us-03',
      core_type: 'xray',
      config_mode: 'managed',
      public_ipv4: '203.0.113.77',
      wg_ip: '10.250.0.12',
      agent_addr: '10.250.0.12:9223',
      last_seen_at: null,
    }),
  ],
};

const SAMPLE_SUMMARY: MetricsSummaryResponse = {
  active_alerts_count: 2,
  active_subscriptions: 62,
  active_users: 34,
  total_subscriptions: 68,
  total_users: 48,
  nodes: [
    {
      node_id: 1,
      name: 'edge-eu-01',
      enabled: true,
      xray_up: true,
      active_users: 0,
      cpu_pct: 14.2,
      mem_used_bytes: 600_000_000,
      mem_total_bytes: 2_000_000_000,
      net_rx_bps: 48_100_000,
      net_tx_bps: 48_300_000,
      disk_used_pct: 20,
      load1: 0.2,
      last_seen_at: '2026-12-01T00:00:00Z',
      last_xray_version: '2.9.0',
      last_error: '',
    },
    {
      node_id: 2,
      name: 'core-de-02',
      enabled: true,
      xray_up: true,
      active_users: 34,
      cpu_pct: 26.4,
      mem_used_bytes: 1_400_000_000,
      mem_total_bytes: 4_000_000_000,
      net_rx_bps: 64_200_000,
      net_tx_bps: 65_000_000,
      disk_used_pct: 32,
      load1: 0.5,
      last_seen_at: '2026-12-01T00:00:00Z',
      last_xray_version: '25.1.1',
      last_error: '',
    },
  ],
};

const SAMPLE_ALERTS: AlertEventListResponse = {
  items: [
    {
      id: 101,
      rule_id: 1,
      rule_name: 'xray_down',
      node_id: 3,
      node_name: 'exit-us-03',
      severity: 'critical',
      source: 'rule',
      state: 'firing',
      value: 1,
      message: 'xray down',
      meta: { remote_ip: '203.0.113.77' },
      fired_at: '2026-12-01T17:52:00Z',
      resolved_at: null,
    },
    {
      id: 102,
      rule_id: null,
      rule_name: 'webhook_security_burst',
      node_id: null,
      node_name: '',
      severity: 'warning',
      source: 'webhook',
      state: 'firing',
      value: 1,
      message: 'webhook anomaly',
      meta: { remote_ip: '198.51.100.99' },
      fired_at: '2026-12-01T17:50:00Z',
      resolved_at: null,
    },
  ],
};

const SAMPLE_TIMESERIES: MetricsTimeseriesResponse = {
  node_id: 2,
  range: '1h',
  points: [
    {
      ts: 1733072400,
      cpu_pct: 20,
      mem_used_bytes: 1024 ** 3,
      mem_total_bytes: 4 * 1024 ** 3,
      net_rx_bps: 50_000_000,
      net_tx_bps: 42_000_000,
      disk_used_pct: 30,
      load1: 0.4,
      xray_up_ratio: 1,
      active_users: 28,
    },
    {
      ts: 1733074200,
      cpu_pct: 32,
      mem_used_bytes: 1.5 * 1024 ** 3,
      mem_total_bytes: 4 * 1024 ** 3,
      net_rx_bps: 88_000_000,
      net_tx_bps: 70_000_000,
      disk_used_pct: 31,
      load1: 0.7,
      xray_up_ratio: 1,
      active_users: 34,
    },
  ],
};

function renderOverview(props: { onAddNode?: () => void } = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <SSEProvider enabled>
          <MemoryRouter>
            <ClusterOverviewPage {...props} />
          </MemoryRouter>
        </SSEProvider>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe('ClusterOverviewPage (S03)', () => {
  const originalEventSource = globalThis.EventSource;
  const originalMatchMedia = window.matchMedia;

  beforeEach(() => {
    FakeEventSource.instances = [];
    (globalThis as unknown as { EventSource: typeof EventSource }).EventSource =
      FakeEventSource as unknown as typeof EventSource;
    window.matchMedia = originalMatchMedia;
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.matchMedia = originalMatchMedia;
    (globalThis as unknown as { EventSource: typeof EventSource }).EventSource = originalEventSource;
  });

  it('renders loading bento skeletons while initial summary and nodes are pending', () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(() => new Promise<Response>(() => undefined));

    renderOverview();
    expect(screen.getByTestId('overview-skeleton')).toBeInTheDocument();
  });

  it('renders 0-node fresh cluster empty state with zero fake telemetry curves', async () => {
    const user = userEvent.setup();
    const onAddNode = vi.fn();

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          active_alerts_count: 0,
          active_subscriptions: 0,
          active_users: 0,
          total_subscriptions: 0,
          total_users: 0,
          nodes: [],
        } satisfies MetricsSummaryResponse);
      }
      if (url === '/api/v1/nodes') return jsonResponse({ items: [] } satisfies NodeListResponse);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events'))
        return jsonResponse({ items: [] } satisfies AlertEventListResponse);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      return jsonResponse({}, 404);
    });

    renderOverview({ onAddNode });

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'No nodes registered yet' })).toBeInTheDocument();
    });
    expect(screen.getByText('No telemetry points recorded for this window')).toBeInTheDocument();
    expect(screen.getByText('All clear · No alerts firing')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '+ Add Node' }));
    expect(onAddNode).toHaveBeenCalledTimes(1);
  });

  it('syncs KPI IN CHART selection with MetricAreaChart and refetches timeseries on node/range change', async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByText('edge-eu-01')).toBeInTheDocument();
    });

    // Default node should be node 2 (core-de-02, first enabled healthy xray node)
    expect(fetchSpy).toHaveBeenCalledWith('/api/v1/metrics/timeseries?node_id=2&range=1h', expect.anything());

    // Truthful badges: Pending Poll on node 3 (last_seen_at === null)
    const row3 = screen.getByTestId('fleet-node-row-3');
    expect(within(row3).getByText('Pending Poll')).toBeInTheDocument();

    // Clicking Active Users KPI switches IN CHART state & chart tab
    const activeUsersCardBtn = screen.getByRole('button', { name: /Active Users/i });
    await user.click(activeUsersCardBtn);
    expect(activeUsersCardBtn).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('tab', { name: 'Active Users' })).toHaveAttribute('aria-selected', 'true');

    // Change range to 24h and node to 1
    const range24hBtn = screen.getAllByRole('button', { name: '24h' })[0];
    expect(range24hBtn).toBeDefined();
    await user.click(range24hBtn!);
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=2&range=24h',
        expect.anything(),
      );
    });

    await user.selectOptions(screen.getByLabelText('Telemetry node'), '1');
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=1&range=24h',
        expect.anything(),
      );
    });
  });

  it('handles Sync (in-flight lock + 502 error), Restart ConfirmDialog, and Alert Mute 1h payload', async () => {
    const user = userEvent.setup();
    let resolveSync: ((res: Response) => void) | null = null;
    let syncCount = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      if (url === '/api/v1/nodes/2/sync') {
        syncCount += 1;
        if (syncCount === 1) {
          return new Promise<Response>((resolve) => {
            resolveSync = resolve;
          });
        }
        return jsonResponse(
          { code: 'node_unreachable', error: 'agent mTLS timeout on 10.250.0.11:9223' },
          502,
        );
      }
      if (url === '/api/v1/nodes/2/restart') {
        return jsonResponse({ ok: true, node_id: 2, xray_version: '25.1.1' });
      }
      if (url === '/api/v1/alerts/mutes') {
        return jsonResponse({ id: 9 }, 201);
      }
      return jsonResponse({}, 404);
    });

    // Ensure POST /api/v1/alerts/mutes returns 201
    fetchSpy.mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/alerts/mutes' && init?.method === 'POST') {
        return jsonResponse({ id: 9 }, 201);
      }
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      if (url === '/api/v1/nodes/2/sync') {
        syncCount += 1;
        if (syncCount === 1) {
          return new Promise<Response>((resolve) => {
            resolveSync = resolve;
          });
        }
        return jsonResponse(
          { code: 'node_unreachable', error: 'agent mTLS timeout on 10.250.0.11:9223' },
          502,
        );
      }
      if (url === '/api/v1/nodes/2/restart') {
        return jsonResponse({ ok: true, node_id: 2, xray_version: '25.1.1' });
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();
    });

    // Sync in-flight locks Restart button on same node
    const syncBtn = screen.getByRole('button', { name: 'Sync core-de-02' });
    const restartBtn = screen.getByRole('button', { name: 'Restart core-de-02' });
    await user.click(syncBtn);
    expect(restartBtn).toBeDisabled();

    await act(async () => {
      resolveSync?.(jsonResponse({ ok: true, node_id: 2, config_hash: 'abcdef123456' }));
    });
    await waitFor(() => {
      expect(screen.getByText('Node synced')).toBeInTheDocument();
    });

    // Second Sync fails with 502 and renders node-scoped InlineAlertBanner
    await user.click(screen.getByRole('button', { name: 'Sync core-de-02' }));
    await waitFor(() => {
      expect(screen.getByText(/agent mTLS timeout on 10\.250\.0\.11:9223/)).toBeInTheDocument();
    });

    // Restart requires ConfirmDialog before POST
    await user.click(screen.getByRole('button', { name: 'Restart core-de-02' }));
    expect(screen.getByText('Restart core-de-02 core?')).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/nodes/2/restart', expect.anything());
    await user.click(screen.getByRole('button', { name: 'Restart Core' }));
    await waitFor(() => {
      expect(screen.getByText('Node core restarted')).toBeInTheDocument();
    });

    // Alert Mute 1h: global webhook alert (rule_id: null, node_id: null) has disabled Mute 1h
    const webhookRow = screen.getByTestId('alert-row-102');
    expect(within(webhookRow).getByRole('button', { name: 'Mute 1h' })).toBeDisabled();

    // Node/rule alert sends exact preset: '1h' payload without duration_sec/until
    const ruleAlertRow = screen.getByTestId('alert-row-101');
    await user.click(within(ruleAlertRow).getByRole('button', { name: 'Mute 1h' }));

    await waitFor(() => {
      const muteCall = fetchSpy.mock.calls.find(
        ([url, init]) => String(url) === '/api/v1/alerts/mutes' && init?.method === 'POST',
      );
      expect(muteCall).toBeDefined();
      const body = JSON.parse(String(muteCall?.[1]?.body));
      expect(body).toEqual({
        rule_id: 1,
        node_id: 3,
        preset: '1h',
        reason: 'Muted 1h from Cluster Overview',
      });
      expect(body.duration_sec).toBeUndefined();
      expect(body.until).toBeUndefined();
    });
  });

  it('applies .animate-row-wash on SSE node_status unless prefers-reduced-motion is true', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    // Normal motion
    const first = renderOverview();
    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();
    });

    const es1 = FakeEventSource.instances[0];
    expect(es1).toBeDefined();
    act(() => {
      es1!.emitOpen();
      es1!.emitEvent('node_status', {
        action: 'updated',
        node_id: 2,
        name: 'core-de-02',
        enabled: true,
        xray_up: true,
        last_seen_at: '2026-12-01T18:00:00Z',
        last_xray_version: '25.1.1',
        last_error: '',
        ts: 1733076000,
      });
    });

    expect(screen.getByTestId('fleet-node-row-2')).toHaveClass('animate-row-wash');
    first.unmount();

    // Reduced motion enabled
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: query === '(prefers-reduced-motion: reduce)',
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })) as unknown as typeof window.matchMedia;

    FakeEventSource.instances = [];
    renderOverview();
    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();
    });

    const es2 = FakeEventSource.instances[0];
    expect(es2).toBeDefined();
    act(() => {
      es2!.emitOpen();
      es2!.emitEvent('node_status', {
        action: 'updated',
        node_id: 2,
        name: 'core-de-02',
        enabled: true,
        xray_up: true,
        last_seen_at: '2026-12-01T18:01:00Z',
        last_xray_version: '25.1.1',
        last_error: '',
        ts: 1733076060,
      });
    });

    expect(screen.getByTestId('fleet-node-row-2')).not.toHaveClass('animate-row-wash');
  });

  it('handles SSE metric_tick, alert_transition wash, and fleet Filters popover', async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-1')).toBeInTheDocument();
    });

    // Open Filters popover and filter by xray core
    await user.click(screen.getByRole('button', { name: 'Filters' }));
    await user.click(screen.getByRole('button', { name: 'xray' }));
    expect(screen.queryByTestId('fleet-node-row-1')).not.toBeInTheDocument();
    expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Reset Filters' }));
    expect(screen.getByTestId('fleet-node-row-1')).toBeInTheDocument();

    // Emit SSE metric_tick and alert_transition
    const es = FakeEventSource.instances[0];
    expect(es).toBeDefined();
    act(() => {
      es!.emitOpen();
      es!.emitEvent('metric_tick', {
        ts: 1733076000,
        active_alerts_count: 2,
        nodes: SAMPLE_SUMMARY.nodes,
      });
      es!.emitEvent('alert_transition', {
        ts: 1733076000,
        active_alerts_count: 2,
        event: SAMPLE_ALERTS.items[0]!,
      });
    });

    expect(screen.getByText(/18:00:00 UTC · SSE Live/)).toBeInTheDocument();
    expect(screen.getByTestId('alert-row-101')).toHaveClass('animate-row-wash');
  });

  it('keeps Cluster Throughput KPI Series Avg in Mbps when switching chart metric and dismisses Filters via Escape/outside click', async () => {
    const user = userEvent.setup();
    const stableSeries: MetricsTimeseriesResponse = {
      node_id: 2,
      range: '1h',
      points: [
        { ...SAMPLE_TIMESERIES.points[0]!, net_rx_bps: 100_000_000, active_users: 12 },
        { ...SAMPLE_TIMESERIES.points[1]!, net_rx_bps: 100_000_000, active_users: 12 },
      ],
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(stableSeries);
      return jsonResponse({}, 404);
    });

    renderOverview();

    const throughputCardBtn = await screen.findByRole('button', { name: /Cluster Throughput/i });
    await waitFor(() => {
      expect(within(throughputCardBtn).getByText('100.0 Mbps')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /Active Users/i }));
    expect(within(throughputCardBtn).getByText('100.0 Mbps')).toBeInTheDocument();
    expect(within(throughputCardBtn).queryByText('12.0 Mbps')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Nodes Online/i }));
    expect(within(throughputCardBtn).getByText('100.0 Mbps')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Active Subscriptions/i }));
    expect(within(throughputCardBtn).getByText('100.0 Mbps')).toBeInTheDocument();

    // Filters popover dismisses on Escape (restoring focus) and outside pointerdown
    const filtersBtn = screen.getByRole('button', { name: 'Filters' });
    await user.click(filtersBtn);
    expect(screen.getByRole('region', { name: 'Fleet filters' })).toBeInTheDocument();

    await user.keyboard('{Escape}');
    expect(screen.queryByRole('region', { name: 'Fleet filters' })).not.toBeInTheDocument();
    expect(filtersBtn).toHaveFocus();

    await user.click(filtersBtn);
    expect(screen.getByRole('region', { name: 'Fleet filters' })).toBeInTheDocument();
    await user.click(screen.getByRole('heading', { name: 'Cluster Overview' }));
    expect(screen.queryByRole('region', { name: 'Fleet filters' })).not.toBeInTheDocument();
  });

  it('tracks per-node busy state across concurrent Syncs and resets keyed SSE wash timers cleanly', async () => {
    const user = userEvent.setup();
    let resolveNode1Sync: ((res: Response) => void) | null = null;
    let resolveNode2Sync: ((res: Response) => void) | null = null;

    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return Promise.resolve(jsonResponse(SAMPLE_SUMMARY));
      if (url === '/api/v1/nodes') return Promise.resolve(jsonResponse(SAMPLE_NODES));
      if (url === '/api/v1/gateways')
        return Promise.resolve(jsonResponse({ items: [] } satisfies GatewayListResponse));
      if (url.startsWith('/api/v1/alerts/events')) return Promise.resolve(jsonResponse(SAMPLE_ALERTS));
      if (url === '/api/v1/alerts/mutes')
        return Promise.resolve(jsonResponse({ items: [] } satisfies AlertMuteListResponse));
      if (url === '/api/v1/subscriptions')
        return Promise.resolve(jsonResponse({ items: [] } satisfies SubscriptionListResponse));
      if (url.startsWith('/api/v1/metrics/timeseries'))
        return Promise.resolve(jsonResponse(SAMPLE_TIMESERIES));
      if (url === '/api/v1/nodes/1/sync') {
        return new Promise<Response>((resolve) => {
          resolveNode1Sync = resolve;
        });
      }
      if (url === '/api/v1/nodes/2/sync') {
        return new Promise<Response>((resolve) => {
          resolveNode2Sync = resolve;
        });
      }
      return Promise.resolve(jsonResponse({}, 404));
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-1')).toBeInTheDocument();
    });

    // Concurrent syncs on node 1 and node 2 must not unlock each other
    await user.click(screen.getByRole('button', { name: 'Sync edge-eu-01' }));
    await user.click(screen.getByRole('button', { name: 'Sync core-de-02' }));

    expect(screen.getByRole('button', { name: 'Restart edge-eu-01' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Restart core-de-02' })).toBeDisabled();

    await act(async () => {
      resolveNode2Sync?.(jsonResponse({ ok: true, node_id: 2, config_hash: '22222222' }));
    });

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Restart core-de-02' })).toBeEnabled();
    });
    expect(screen.getByRole('button', { name: 'Restart edge-eu-01' })).toBeDisabled();

    await act(async () => {
      resolveNode1Sync?.(jsonResponse({ ok: true, node_id: 1, config_hash: '11111111' }));
    });

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Restart edge-eu-01' })).toBeEnabled();
    });

    // Rapid same-node SSE node_status bursts extend the 600ms wash window without prematurely clearing
    vi.useFakeTimers();
    const es = FakeEventSource.instances[0]!;
    act(() => {
      es.emitOpen();
      es.emitEvent('node_status', {
        action: 'updated',
        node_id: 2,
        name: 'core-de-02',
        enabled: true,
        xray_up: true,
        last_seen_at: '2026-12-01T18:00:00Z',
        last_xray_version: '25.1.1',
        last_error: '',
        ts: 1733076000,
      });
    });

    expect(screen.getByTestId('fleet-node-row-2')).toHaveClass('animate-row-wash');

    act(() => {
      vi.advanceTimersByTime(400);
      es.emitEvent('node_status', {
        action: 'updated',
        node_id: 2,
        name: 'core-de-02',
        enabled: true,
        xray_up: true,
        last_seen_at: '2026-12-01T18:00:01Z',
        last_xray_version: '25.1.1',
        last_error: '',
        ts: 1733076001,
      });
    });

    act(() => {
      vi.advanceTimersByTime(250);
    });
    expect(screen.getByTestId('fleet-node-row-2')).toHaveClass('animate-row-wash');

    act(() => {
      vi.advanceTimersByTime(350);
    });
    expect(screen.getByTestId('fleet-node-row-2')).not.toHaveClass('animate-row-wash');
    vi.useRealTimers();
  });
});
