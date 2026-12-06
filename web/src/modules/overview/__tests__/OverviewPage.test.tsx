import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useLocation } from '@tanstack/react-router';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  AlertEventListResponse,
  AlertMuteListResponse,
  AuditListResponse,
  GatewayListResponse,
  MetricsSummaryResponse,
  MetricsTimeseriesResponse,
  NodeDTO,
  NodeListResponse,
  SubscriptionListResponse,
} from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { SSEProvider } from '@/modules/live';
import { FleetHealthCard, OverviewKpiGrid } from '@/modules/overview';
import { OverviewPage } from '@/pages/OverviewPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { selectRadixOption } from '@/test/testUtils';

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
      last_error: 'agent health timed out',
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
    {
      node_id: 3,
      name: 'exit-us-03',
      enabled: true,
      // C1 regression fixture: xray_up=true alongside node.last_error
      xray_up: true,
      active_users: 0,
      cpu_pct: 12.0,
      mem_used_bytes: 400_000_000,
      mem_total_bytes: 2_000_000_000,
      net_rx_bps: 0,
      net_tx_bps: 0,
      disk_used_pct: 18,
      load1: 0.1,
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
    {
      id: 103,
      rule_id: 2,
      rule_name: 'high_cpu',
      node_id: 2,
      node_name: 'core-de-02',
      severity: 'warning',
      source: 'rule',
      state: 'resolved',
      value: 89,
      message: 'CPU recovered below threshold',
      meta: {},
      fired_at: '2026-12-01T17:10:00Z',
      resolved_at: '2026-12-01T17:35:00Z',
    },
  ],
};

const SAMPLE_AUDIT: AuditListResponse = {
  items: [
    {
      id: 501,
      actor: 'ops-admin',
      action: 'node.sync',
      target_kind: 'node',
      target_id: '2',
      meta: { config_hash: '8f3a9c12' },
      created_at: new Date(Date.now() - 90_000).toISOString(),
    },
    {
      id: 502,
      actor: 'ops-admin',
      action: 'alert.mute_create',
      target_kind: 'alert_mute',
      target_id: '14',
      meta: { preset: '1h' },
      created_at: new Date(Date.now() - 600_000).toISOString(),
    },
  ],
};

const SAMPLE_GATEWAYS: GatewayListResponse = {
  items: [
    {
      id: 11,
      name: 'gw-up-01',
      protocol: 'vless',
      summary: null,
      last_probe_ok: true,
      last_probe_at: '2026-12-01T17:55:00Z',
      last_probe_rtt_ms: 42,
      last_probe_egress_ip: '198.51.100.40',
      last_probe_error: '',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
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

const GIB = 1024 ** 3;

const SAMPLE_SUBSCRIPTIONS: SubscriptionListResponse = {
  items: [
    {
      id: 1,
      user_id: 10,
      username: 'alice',
      user_display_name: 'Alice',
      user_status: 'active',
      name: 'laptop',
      note: '',
      status: 'active',
      sub_token: 'example-token-alice',
      sub_url: 'https://sub.example.com/sub/example-token-alice',
      vless_uuid: '11111111-2222-4333-8444-555555555555',
      xray_email: 'alice/laptop',
      chain_ids: [1],
      chains: [],
      traffic_used_bytes: Math.round(32.5 * GIB),
      traffic_limit_bytes: 100 * GIB,
      traffic_reset_strategy: 'month',
      last_reset_at: null,
      expire_at: null,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    },
    {
      id: 2,
      user_id: 11,
      username: 'bob',
      user_display_name: 'Bob',
      user_status: 'active',
      name: 'phone',
      note: '',
      status: 'limited',
      sub_token: 'example-token-bob',
      sub_url: 'https://sub.example.com/sub/example-token-bob',
      vless_uuid: '22222222-2222-4333-8444-555555555555',
      xray_email: 'bob/phone',
      chain_ids: [1],
      chains: [],
      traffic_used_bytes: 50 * GIB,
      traffic_limit_bytes: 50 * GIB,
      traffic_reset_strategy: 'none',
      last_reset_at: null,
      expire_at: null,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    },
  ],
};

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="location-probe">{`${loc.pathname}${loc.searchStr}`}</div>;
}

function renderOverview(props: { onAddNode?: () => void } = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <I18nProvider initialLang="en">
        <ToastProvider>
          <SSEProvider enabled>
            <TestMemoryRouter initialEntries={['/']}>
              <LocationProbe />
              <OverviewPage {...props} />
            </TestMemoryRouter>
          </SSEProvider>
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('OverviewPage (S03)', () => {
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

  it('renders 0-node fresh cluster empty state without fake telemetry or Filters button', async () => {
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
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] } satisfies AuditListResponse);
      if (url.startsWith('/api/v1/ip/checks')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/ip/rotations')) return jsonResponse({ items: [] });
      return jsonResponse({}, 404);
    });

    renderOverview({ onAddNode });

    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 2, name: 'No nodes registered yet' })).toBeInTheDocument();
    });
    expect(screen.queryByRole('button', { name: /Filters/i })).not.toBeInTheDocument();
    expect(screen.getByText('No telemetry points recorded for this window')).toBeInTheDocument();
    expect(screen.getByText('All clear · No alerts firing')).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /\+ Add Node/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Add Node' })).toHaveLength(1);
    const fleetHealthEmpty = screen.getByRole('region', { name: 'Fleet Distribution' });
    expect(within(fleetHealthEmpty).queryByRole('img')).not.toBeInTheDocument();
    expect(within(fleetHealthEmpty).getByText('0 separate')).toBeInTheDocument();
    const emptyCard = screen
      .getByRole('heading', { name: 'No nodes registered yet' })
      .closest('.waygate-card');
    expect(emptyCard).not.toBeNull();
    const emptyAddBtn = within(emptyCard as HTMLElement).getByRole('button', { name: 'Add Node' });
    expect(emptyAddBtn.querySelector('svg')).not.toBeNull();
    await user.click(emptyAddBtn);
    expect(onAddNode).toHaveBeenCalledTimes(1);
  });

  it('enforces C1/C2/C4, nodes-only donut + separate gateways pill, and RecentAuditCard', async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse(SAMPLE_GATEWAYS);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-3')).toBeInTheDocument();
    });

    // C4: alerts/events queried with limit=15 and WITHOUT state=firing
    expect(fetchSpy).toHaveBeenCalledWith('/api/v1/alerts/events?limit=15', expect.anything());
    // Audit feed queried with limit=5
    expect(fetchSpy).toHaveBeenCalledWith('/api/v1/audit?limit=5', expect.anything());

    // C1: exit-us-03 (xray_up=true + last_error) sorts FIRST in Live Fleet Health with verbatim error box
    const liveFleet = screen.getByRole('region', { name: 'Live Fleet Health' });
    const rows = within(liveFleet).getAllByTestId(/^fleet-node-row-/);
    expect(rows[0]).toHaveAttribute('data-testid', 'fleet-node-row-3');
    expect(
      within(screen.getByTestId('node-error-box-3')).getByText('agent health timed out'),
    ).toBeInTheDocument();
    // Round-3: suppress default "managed" config_mode noise while preserving "template" override and apply_error
    expect(within(liveFleet).queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();
    expect(within(screen.getByTestId('fleet-node-row-1')).getByText('template')).toBeInTheDocument();
    expect(within(screen.getByTestId('fleet-node-row-3')).getByText('Apply Error')).toBeInTheDocument();
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();
    // C1: "All monitored services operating normally" is suppressed
    expect(screen.queryByText('All monitored services operating normally')).not.toBeInTheDocument();

    // Header must not render Run IP Checks or Add Node buttons when nodes exist
    expect(screen.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Add Node/i })).not.toBeInTheDocument();

    // Fleet Distribution shows health/sync distribution (non-zero only, zero core breakdown) with External Gateways at bottom
    const fleetHealth = screen.getByRole('region', { name: 'Fleet Distribution' });
    const fleetDonut = within(fleetHealth).getByRole('img', { name: /^3 Nodes: In Sync 2, Degraded 1$/ });
    expect(fleetDonut).toBeInTheDocument();
    expect(within(fleetHealth).queryByText(/Xray/i)).not.toBeInTheDocument();
    expect(within(fleetHealth).queryByText(/HAProxy/i)).not.toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Unreachable')).not.toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Pending Poll')).not.toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Disabled')).not.toBeInTheDocument();
    const gatewaysLink = within(fleetHealth).getByRole('link', { name: /External Gateways/i });
    expect(gatewaysLink).toBeInTheDocument();
    expect(within(fleetHealth).getByText('1 separate')).toBeInTheDocument();
    expect(fleetDonut.compareDocumentPosition(gatewaysLink) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    // Active Nodes is a concise KPI without duplicating Fleet Distribution counts or health breakdown
    const activeNodesCard = screen.getByText('Active Nodes').closest('a') as HTMLElement;
    expect(activeNodesCard).toHaveAttribute('href', '/nodes');
    expect(within(activeNodesCard).getByText('67% online')).toBeInTheDocument();
    expect(within(activeNodesCard).queryByText('Total Nodes')).not.toBeInTheDocument();
    expect(within(activeNodesCard).queryByText('Disabled')).not.toBeInTheDocument();
    expect(within(activeNodesCard).queryByText('Needs Attention')).not.toBeInTheDocument();

    // Cluster Throughput links to /nodes (never a fallback first node)
    const throughputCard = screen.getByText('Cluster Throughput').closest('a') as HTMLElement;
    expect(throughputCard).toHaveAttribute('href', '/nodes');

    // C2: TelemetryChart uses honest Window avg and is decoupled from top KPI cards (no IN CHART badge)
    expect(screen.queryByText('IN CHART')).not.toBeInTheDocument();
    expect(await screen.findByText(/Window avg/)).toBeInTheDocument();

    // U1: Overview throughput KPI converts bytes/sec -> bits/sec (*8)
    // RX: (48.1M + 64.2M) B/s * 8 = 898.4 Mbps; TX: (48.3M + 65.0M) B/s * 8 = 906.4 Mbps; Total: 1.80 Gbps
    expect(screen.getByText('1.80')).toBeInTheDocument();
    expect(screen.getByText('Gbps')).toBeInTheDocument();
    expect(screen.getByText('898.4 Mbps')).toBeInTheDocument();
    expect(screen.getByText('906.4 Mbps')).toBeInTheDocument();

    // Cluster telemetry defaults to All Nodes (Cluster) with parallel per-node timeseries fetches and no single-node Open node link
    expect(screen.getByRole('heading', { name: 'Cluster Telemetry' })).toBeInTheDocument();
    expect(screen.getByLabelText('Telemetry node')).toHaveTextContent('All Nodes (3)');
    expect(screen.queryByRole('link', { name: 'Open node telemetry workbench' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=1&range=1h',
        expect.anything(),
      );
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=2&range=1h',
        expect.anything(),
      );
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=3&range=1h',
        expect.anything(),
      );
    });

    // Switching TelemetryChart metric tabs, range, and node works directly on TelemetryChart
    await user.click(screen.getByRole('tab', { name: 'Active Users' }));
    expect(screen.getByRole('tab', { name: 'Active Users' })).toHaveAttribute('aria-selected', 'true');

    await user.click(screen.getByRole('radio', { name: '24h' }));
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=1&range=24h',
        expect.anything(),
      );
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=2&range=24h',
        expect.anything(),
      );
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=3&range=24h',
        expect.anything(),
      );
    });

    await selectRadixOption(user, screen.getByLabelText('Telemetry node'), '1');
    expect(screen.getByRole('heading', { name: 'Node Telemetry' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open node telemetry workbench' })).toHaveAttribute(
      'href',
      '/nodes/1?tab=overview',
    );
    expect(screen.getByText('Cluster Throughput').closest('a')).toHaveAttribute('href', '/nodes');
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/metrics/timeseries?node_id=1&range=24h',
        expect.anything(),
      );
    });

    await selectRadixOption(user, screen.getByLabelText('Telemetry node'), 'all');
    expect(screen.getByRole('heading', { name: 'Cluster Telemetry' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open node telemetry workbench' })).not.toBeInTheDocument();

    // C4: RecentAlertsCard shows firing first AND recently resolved below
    const alertsRegion = screen.getByRole('region', { name: 'Recent Alert Transitions' });
    expect(within(alertsRegion).getByTestId('alert-row-101')).toHaveAttribute('data-state', 'firing');
    expect(within(alertsRegion).getByTestId('alert-row-103')).toHaveAttribute('data-state', 'resolved');
    expect(within(alertsRegion).getByText('high_cpu')).toBeInTheDocument();

    // RecentAuditCard renders latest audit entries with link to /audit
    const auditRegion = screen.getByRole('region', { name: 'Recent Audit Activity' });
    expect(within(auditRegion).getByText('node.sync')).toBeInTheDocument();
    expect(within(auditRegion).getByText('alert.mute_create')).toBeInTheDocument();
    expect(within(auditRegion).getByRole('link', { name: /View full audit/i })).toHaveAttribute(
      'href',
      '/audit',
    );
  });

  it('C4: shows recently resolved alerts even when 0 alerts are firing', async () => {
    const resolvedOnly: AlertEventListResponse = {
      items: [SAMPLE_ALERTS.items[2]!],
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary')
        return jsonResponse({ ...SAMPLE_SUMMARY, active_alerts_count: 0 });
      if (url === '/api/v1/nodes')
        return jsonResponse({ items: [SAMPLE_NODES.items[0]!, SAMPLE_NODES.items[1]!] });
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(resolvedOnly);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    const alertsRegion = await screen.findByRole('region', { name: 'Recent Alert Transitions' });
    expect(within(alertsRegion).getByText('high_cpu')).toBeInTheDocument();
    expect(within(alertsRegion).getByText('Resolved')).toBeInTheDocument();
    expect(within(alertsRegion).getByText('0 firing · 1 recently resolved')).toBeInTheDocument();
    expect(within(alertsRegion).queryByText('All clear · No alerts firing')).not.toBeInTheDocument();
  });

  it('U3: excludes muted firing alerts from Overview KPI critical/warning breakdown and badge', async () => {
    const activeMuteResponse: AlertMuteListResponse = {
      items: [
        {
          id: 51,
          rule_id: 1,
          rule_name: 'xray_down',
          node_id: 3,
          node_name: 'exit-us-03',
          mode: 'duration',
          muted_until: new Date(Date.now() + 3600_000).toISOString(),
          reason: 'Maintenance',
          created_by: 'ops-admin',
          created_at: '2026-12-01T17:50:00Z',
        },
      ],
    };
    const criticalOnlyFiring: AlertEventListResponse = {
      items: [SAMPLE_ALERTS.items[0]!],
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes')
        return jsonResponse({ items: [SAMPLE_NODES.items[0]!, SAMPLE_NODES.items[1]!] });
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(criticalOnlyFiring);
      if (url === '/api/v1/alerts/mutes') return jsonResponse(activeMuteResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    const alertsCard = (await screen.findByText('Alerts & Attention')).closest(
      '.waygate-card',
    )! as HTMLElement;
    await waitFor(() => {
      expect(within(alertsCard).getByText('0 firing')).toBeInTheDocument();
    });
    expect(within(alertsCard).queryByText('1 critical')).not.toBeInTheDocument();
    const critRow = within(alertsCard).getByText('Critical').parentElement!;
    expect(within(critRow).getByText('0')).toBeInTheDocument();
    const firingValue = within(alertsCard).getByText('firing').previousElementSibling!;
    expect(firingValue).toHaveTextContent('0');
  });

  it('handles Sync (in-flight lock + 502 error), Restart ConfirmDialog, and Alert Mute 1h payload', async () => {
    const user = userEvent.setup();
    let resolveSync: ((res: Response) => void) | null = null;
    let syncCount = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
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
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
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

    await user.click(screen.getByRole('button', { name: 'Sync core-de-02' }));
    await waitFor(() => {
      expect(screen.getByText(/agent mTLS timeout on 10\.250\.0\.11:9223/)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Restart core-de-02' }));
    expect(screen.getByText('Restart core-de-02 core?')).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/nodes/2/restart', expect.anything());
    await user.click(screen.getByRole('button', { name: 'Restart Core' }));
    await waitFor(() => {
      expect(screen.getByText('Node core restarted')).toBeInTheDocument();
    });

    // Global webhook alert has disabled Mute 1h
    const webhookRow = screen.getByTestId('alert-row-102');
    expect(within(webhookRow).getByRole('button', { name: 'Mute 1h' })).toBeDisabled();

    // Node/rule alert sends exact preset: '1h' payload and swaps to Muted 1h badge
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
    });
    expect(within(ruleAlertRow).getByText('Muted 1h')).toBeInTheDocument();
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
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    const first = renderOverview();
    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();
    });

    const es1 = FakeEventSource.instances[0]!;
    act(() => {
      es1.emitOpen();
      es1.emitEvent('node_status', {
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

    const es2 = FakeEventSource.instances[0]!;
    act(() => {
      es2.emitOpen();
      es2.emitEvent('node_status', {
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

  it('renders Total Traffic KPI card (clickable to /subscriptions) in balanced 5-card grid and navigates on whole-card/node clicks without hijacking Sync/Restart/Mute', async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse(SAMPLE_GATEWAYS);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse(SAMPLE_ALERTS);
      if (url === '/api/v1/alerts/mutes' && init?.method === 'POST') return jsonResponse({ id: 9 }, 201);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions') return jsonResponse(SAMPLE_SUBSCRIPTIONS);
      if (url.startsWith('/api/v1/audit')) return jsonResponse(SAMPLE_AUDIT);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      if (url === '/api/v1/nodes/2/sync') {
        return jsonResponse({ ok: true, node_id: 2, config_hash: 'abcdef123456' });
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    await waitFor(() => {
      expect(screen.getByTestId('fleet-node-row-2')).toBeInTheDocument();
    });

    // 5 full-card clickable KPI links including Total Traffic -> /subscriptions
    const kpiGrid = screen.getByTestId('overview-kpi-grid');
    expect(within(kpiGrid).getAllByRole('link')).toHaveLength(5);

    const trafficCard = screen.getByText('Total Traffic').closest('a') as HTMLElement;
    expect(trafficCard).toHaveAttribute('href', '/subscriptions');
    expect(within(trafficCard).getByText('82.5')).toBeInTheDocument();
    expect(within(trafficCard).getByText('GiB')).toBeInTheDocument();
    expect(within(trafficCard).getByText('Active Subs')).toBeInTheDocument();
    expect(within(trafficCard).getByText('32.5 GiB')).toBeInTheDocument();
    expect(within(trafficCard).getByText('Limited / Inactive')).toBeInTheDocument();
    expect(within(trafficCard).getByText('50.0 GiB')).toBeInTheDocument();
    expect(within(trafficCard).queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    expect(within(trafficCard).queryByText(/Unlimited/i)).not.toBeInTheDocument();
    expect(within(trafficCard).queryByText(/% quota/i)).not.toBeInTheDocument();
    expect(trafficCard.querySelector('.wg-live-bar-track')).toBeNull();

    // No tiny inspect arrow button on LiveFleetList node cards
    expect(screen.queryByRole('link', { name: 'Inspect core-de-02' })).not.toBeInTheDocument();

    // Sync and Restart buttons inside LiveFleetList node card do NOT navigate away
    await user.click(screen.getByRole('button', { name: 'Sync core-de-02' }));
    await waitFor(() => expect(screen.getByText('Node synced')).toBeInTheDocument());
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/');

    await user.click(screen.getByRole('button', { name: 'Restart core-de-02' }));
    expect(screen.getByText('Restart core-de-02 core?')).toBeInTheDocument();
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/');
    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    // Mute 1h inside RecentAlertsCard does NOT navigate away
    const ruleAlertRow = screen.getByTestId('alert-row-101');
    await user.click(within(ruleAlertRow).getByRole('button', { name: 'Mute 1h' }));
    await waitFor(() => expect(within(ruleAlertRow).getByText('Muted 1h')).toBeInTheDocument());
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/');

    // Clicking LiveFleetList node card surface navigates to /nodes/2
    await user.click(screen.getByTestId('fleet-node-row-2'));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/2');

    // Keyboard Enter on LiveFleetList node card navigates to /nodes/1
    const nodeRow1 = screen.getByTestId('fleet-node-row-1');
    nodeRow1.focus();
    await user.keyboard('{Enter}');
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/1');

    // Clicking FleetHealthCard body or RingGauge slice navigates to /nodes while inner External Gateways pill goes to /gateways
    const fleetHealth = screen.getByRole('region', { name: 'Fleet Distribution' });
    await user.click(fleetHealth);
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes');

    await user.click(within(fleetHealth).getByRole('link', { name: /External Gateways/i }));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/gateways');

    await user.click(within(fleetHealth).getByRole('button', { name: /In Sync/i }));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes');

    // Clicking RecentAlertsCard body navigates to /alerts?tab=events
    const alertsRegion = screen.getByRole('region', { name: 'Recent Alert Transitions' });
    await user.click(alertsRegion);
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/alerts?tab=events');

    // Clicking RecentAuditCard body navigates to /audit
    const auditRegion = screen.getByRole('region', { name: 'Recent Audit Activity' });
    await user.click(auditRegion);
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/audit');
  });

  it('aggregates cluster timeseries across nodes and tolerates partial node timeseries errors', async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events'))
        return jsonResponse({ items: [] } satisfies AlertEventListResponse);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] } satisfies AuditListResponse);
      if (url.startsWith('/api/v1/ip/checks')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/ip/rotations')) return jsonResponse({ items: [] });
      if (url === '/api/v1/metrics/timeseries?node_id=1&range=1h') {
        return jsonResponse({
          node_id: 1,
          range: '1h',
          points: [
            {
              ts: 1733072400,
              cpu_pct: 20,
              mem_used_bytes: 1_000_000_000,
              mem_total_bytes: 4_000_000_000,
              net_rx_bps: 10_000_000,
              net_tx_bps: 5_000_000,
              disk_used_pct: 20,
              load1: 0.2,
              xray_up_ratio: 1,
              active_users: 5,
            },
          ],
        } satisfies MetricsTimeseriesResponse);
      }
      if (url === '/api/v1/metrics/timeseries?node_id=2&range=1h') {
        return jsonResponse({
          node_id: 2,
          range: '1h',
          points: [
            {
              ts: 1733072400,
              cpu_pct: 40,
              mem_used_bytes: 3_000_000_000,
              mem_total_bytes: 4_000_000_000,
              net_rx_bps: 20_000_000,
              net_tx_bps: 10_000_000,
              disk_used_pct: 40,
              load1: 0.6,
              xray_up_ratio: 1,
              active_users: 15,
            },
          ],
        } satisfies MetricsTimeseriesResponse);
      }
      if (url === '/api/v1/metrics/timeseries?node_id=3&range=1h') {
        return jsonResponse({ code: 'node_unavailable', error: 'node 3 unavailable' }, 502);
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    const chartRegion = await screen.findByRole('region', { name: 'Cluster Telemetry' });
    // Aggregated RX = (10M + 20M) B/s * 8 = 240.0 Mbps; partial node 3 failure must NOT show error banner
    await waitFor(() => {
      expect(within(chartRegion).getByTestId('telemetry-chart-tooltip')).toHaveTextContent('240.0 Mbps');
    });
    expect(within(chartRegion).queryByText('node 3 unavailable')).not.toBeInTheDocument();

    await user.click(within(chartRegion).getByRole('tab', { name: 'Active Users' }));
    expect(within(chartRegion).getByTestId('telemetry-chart-tooltip')).toHaveTextContent('20 users');

    await user.click(within(chartRegion).getByRole('tab', { name: 'CPU %' }));
    expect(within(chartRegion).getByTestId('telemetry-chart-tooltip')).toHaveTextContent('30.0%');
  });

  it('shows telemetry error banner only when all cluster node timeseries queries fail', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events'))
        return jsonResponse({ items: [] } satisfies AlertEventListResponse);
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url === '/api/v1/subscriptions')
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] } satisfies AuditListResponse);
      if (url.startsWith('/api/v1/ip/checks')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/ip/rotations')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/metrics/timeseries')) {
        return jsonResponse({ code: 'timeseries_down', error: 'metrics store unavailable' }, 503);
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    const chartRegion = await screen.findByRole('region', { name: 'Cluster Telemetry' });
    await waitFor(() => {
      expect(within(chartRegion).getByText('metrics store unavailable')).toBeInTheDocument();
    });
  });

  it('renders agent-only (core_type=none) node as healthy with Agent Only slice, Configure Core CTA, and localized selector label', async () => {
    const standbyNode = makeNode({
      id: 4,
      name: 'standby-fi-04',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      public_ipv4: '198.51.100.84',
      wg_ip: '10.250.0.4',
      last_error: '',
    });
    const standbyMetric: MetricsSummaryResponse['nodes'][number] = {
      node_id: 4,
      name: 'standby-fi-04',
      enabled: true,
      xray_up: false,
      active_users: 0,
      cpu_pct: 6.4,
      mem_used_bytes: 536_870_912,
      mem_total_bytes: 2_147_483_648,
      disk_used_pct: 14.2,
      load1: 0.12,
      net_rx_bps: 320_000,
      net_tx_bps: 280_000,
      last_xray_version: '',
      last_seen_at: '2026-12-02T14:59:55Z',
      last_error: '',
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          ...SAMPLE_SUMMARY,
          nodes: [...SAMPLE_SUMMARY.nodes, standbyMetric],
        } satisfies MetricsSummaryResponse);
      }
      if (url === '/api/v1/nodes') {
        return jsonResponse({ items: [...SAMPLE_NODES.items, standbyNode] } satisfies NodeListResponse);
      }
      if (url === '/api/v1/gateways') return jsonResponse({ items: [] } satisfies GatewayListResponse);
      if (url.startsWith('/api/v1/alerts/events'))
        return jsonResponse({ items: [] } satisfies AlertEventListResponse);
      if (url.startsWith('/api/v1/alerts/mutes'))
        return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url.startsWith('/api/v1/subscriptions'))
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] } satisfies AuditListResponse);
      if (url.startsWith('/api/v1/ip/checks')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/ip/rotations')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/metrics/timeseries')) {
        return jsonResponse({ node_id: 1, range: '1h', points: [] } satisfies MetricsTimeseriesResponse);
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    const fleetHealth = await screen.findByRole('region', { name: 'Fleet Distribution' });
    expect(
      within(fleetHealth).getByRole('img', { name: /^4 Nodes: In Sync 3, Degraded 1$/ }),
    ).toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Agent Only')).not.toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Agent Only (No Core)')).not.toBeInTheDocument();

    const standbyRow = await screen.findByTestId('fleet-node-row-4');
    expect(standbyRow).not.toHaveAttribute('data-attention', 'true');
    expect(within(standbyRow).getByText(/agent only/i)).toBeInTheDocument();
    expect(within(standbyRow).getByText('Not configured')).toBeInTheDocument();
    expect(within(standbyRow).getByRole('button', { name: 'Configure Core' })).toBeInTheDocument();
    expect(within(standbyRow).queryByRole('button', { name: /Sync standby-fi-04/i })).not.toBeInTheDocument();
    expect(
      within(standbyRow).queryByRole('button', { name: /Restart standby-fi-04/i }),
    ).not.toBeInTheDocument();

    const user = userEvent.setup();
    const chartRegion = screen.getByRole('region', { name: 'Cluster Telemetry' });
    await user.click(within(chartRegion).getByRole('combobox', { name: 'Telemetry node' }));
    expect(await screen.findByRole('option', { name: 'standby-fi-04 (agent only)' })).toBeInTheDocument();
  });

  it('renders Fleet Distribution with non-zero health slices only and External Gateways footer at bottom', async () => {
    const mixedNodes: NodeListResponse = {
      items: [
        makeNode({ id: 1, name: 'healthy-01' }),
        makeNode({ id: 2, name: 'down-02' }),
        makeNode({ id: 3, name: 'pending-03', last_seen_at: null }),
        makeNode({ id: 4, name: 'disabled-04', enabled: false }),
      ],
    };
    const mixedSummary: MetricsSummaryResponse = {
      ...SAMPLE_SUMMARY,
      nodes: [
        { ...SAMPLE_SUMMARY.nodes[0]!, node_id: 1, name: 'healthy-01', xray_up: true, last_error: '' },
        { ...SAMPLE_SUMMARY.nodes[1]!, node_id: 2, name: 'down-02', xray_up: false, last_error: '' },
      ],
    };
    const mixedGateways: GatewayListResponse = {
      items: [
        { ...SAMPLE_GATEWAYS.items[0]!, id: 11, name: 'gw-ok', last_probe_ok: true },
        {
          ...SAMPLE_GATEWAYS.items[0]!,
          id: 12,
          name: 'gw-fail',
          last_probe_ok: false,
          last_probe_error: 'dial timeout',
        },
      ],
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(mixedSummary);
      if (url === '/api/v1/nodes') return jsonResponse(mixedNodes);
      if (url === '/api/v1/gateways') return jsonResponse(mixedGateways);
      if (url.startsWith('/api/v1/alerts/events'))
        return jsonResponse({ items: [] } satisfies AlertEventListResponse);
      if (url.startsWith('/api/v1/alerts/mutes'))
        return jsonResponse({ items: [] } satisfies AlertMuteListResponse);
      if (url.startsWith('/api/v1/subscriptions'))
        return jsonResponse({ items: [] } satisfies SubscriptionListResponse);
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] } satisfies AuditListResponse);
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      return jsonResponse({}, 404);
    });

    renderOverview();

    const fleetHealth = await screen.findByRole('region', { name: 'Fleet Distribution' });
    expect(
      within(fleetHealth).getByRole('img', {
        name: /^4 Nodes: In Sync 1, Unreachable 1, Pending Poll 1, Disabled 1$/,
      }),
    ).toBeInTheDocument();
    expect(within(fleetHealth).queryByText('Degraded')).not.toBeInTheDocument();
    expect(within(fleetHealth).getByRole('link', { name: /External Gateways/i })).toBeInTheDocument();
    expect(within(fleetHealth).getByText('2 separate')).toBeInTheDocument();
  });

  it('caps onlineNodePct at 99% with warn tone when 199/200 enabled nodes are online', () => {
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <OverviewKpiGrid
            aggregates={{
              totalNodes: 200,
              enabledCount: 200,
              disabledCount: 0,
              onlineCount: 199,
              degradedCount: 1,
              unreachableCount: 0,
              pendingCount: 0,
              needsAttentionCount: 1,
              reportingNodesCount: 199,
              totalRxBps: 0,
              totalTxBps: 0,
              totalThroughput: { value: '0.0', unit: 'Mbps', formatted: '0.0 Mbps', numericMbps: 0 },
              attentionNodeNames: ['node-200'],
            }}
            traffic={{
              totalUsedBytes: 0,
              activeUsedBytes: 0,
              inactiveUsedBytes: 0,
              totalCount: 0,
              usedValue: '0',
              usedUnit: 'B',
              usedFormatted: '0 B',
              activeUsedFormatted: '0 B',
              inactiveUsedFormatted: '0 B',
            }}
            subscriptions={{
              total: 0,
              active: 0,
              limited: 0,
              expiredOrDisabled: 0,
              activeUsers: 0,
              totalUsers: 0,
            }}
            alerts={{
              unmutedFiringCount: 0,
              critical: 0,
              warning: 0,
              resolvedCount: 0,
            }}
          />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const activeNodesCard = screen.getByText('Active Nodes').closest('a') as HTMLElement;
    const badge = within(activeNodesCard).getByText('99% online');
    expect(badge).toBeInTheDocument();
    expect(badge.closest('.waygate-pill')?.className).toContain('text-warn');
    expect(within(activeNodesCard).queryByText('100% online')).not.toBeInTheDocument();
  });

  it('keeps neutral border and muted subtitle on empty FleetHealthCard even with unmuted alerts', () => {
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <FleetHealthCard
            aggregates={{
              totalNodes: 0,
              enabledCount: 0,
              disabledCount: 0,
              onlineCount: 0,
              degradedCount: 0,
              unreachableCount: 0,
              pendingCount: 0,
              needsAttentionCount: 0,
              reportingNodesCount: 0,
              totalRxBps: 0,
              totalTxBps: 0,
              totalThroughput: { value: '0.0', unit: 'Mbps', formatted: '0.0 Mbps', numericMbps: 0 },
              attentionNodeNames: [],
            }}
            gatewaysCount={0}
            unmutedFiringAlerts={2}
          />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const card = screen.getByRole('region', { name: 'Fleet Distribution' });
    expect(card.className).toContain('border-line-hairline');
    expect(card.className).not.toContain('border-crit');
    expect(within(card).getByText('No nodes registered yet')).toBeInTheDocument();
  });

  it('renders IPHealthCard showcase with reachability ratio, failing node link, and active rotation link without Run IP Checks button', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/metrics/summary') return jsonResponse(SAMPLE_SUMMARY);
      if (url === '/api/v1/nodes') return jsonResponse(SAMPLE_NODES);
      if (url === '/api/v1/gateways') return jsonResponse(SAMPLE_GATEWAYS);
      if (url.startsWith('/api/v1/alerts/events')) return jsonResponse({ items: [] });
      if (url === '/api/v1/alerts/mutes') return jsonResponse({ items: [] });
      if (url === '/api/v1/subscriptions') return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/audit')) return jsonResponse({ items: [] });
      if (url.startsWith('/api/v1/metrics/timeseries')) return jsonResponse(SAMPLE_TIMESERIES);
      if (url.startsWith('/api/v1/ip/checks')) {
        return jsonResponse({
          items: [
            {
              id: 701,
              node_id: 1,
              node_name: 'edge-eu-01',
              family: 'ipv4',
              ip: '192.0.2.10',
              port: 443,
              ok: true,
              rtt_ms: 12,
              detail: 'ok',
              checked_at: '2026-12-01T17:50:00Z',
            },
            {
              id: 703,
              node_id: 3,
              node_name: 'exit-us-03',
              family: 'ipv4',
              ip: '203.0.113.77',
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: 'timeout',
              checked_at: '2026-12-01T17:51:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/ip/rotations')) {
        return jsonResponse({
          items: [
            {
              id: 801,
              node_id: 3,
              node_name: 'exit-us-03',
              provider_id: null,
              state: 'verifying',
              old_ipv4: '203.0.113.77',
              new_ipv4: '203.0.113.88',
              old_ipv6: '',
              new_ipv6: '',
              error: '',
              plan: null,
              rollback: null,
              created_at: '2026-12-01T17:35:00Z',
              updated_at: '2026-12-01T17:52:00Z',
            },
          ],
        });
      }
      return jsonResponse({}, 404);
    });

    renderOverview();

    const ipCard = await screen.findByRole('region', { name: 'IP Health & Active Rotations' });
    expect(within(ipCard).getByText('1/2 OK (50%)')).toBeInTheDocument();
    expect(within(ipCard).getByRole('link', { name: /exit-us-03\s*ipv4/i })).toHaveAttribute(
      'href',
      '/nodes/3?tab=ip',
    );
    expect(within(ipCard).getByRole('link', { name: /#801 · exit-us-03/i })).toHaveAttribute(
      'href',
      '/nodes/3?tab=ip&rotation=801',
    );
    expect(screen.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  });
});
