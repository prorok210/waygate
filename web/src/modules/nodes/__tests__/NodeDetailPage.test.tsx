import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QueryClientProvider } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { chainsApi } from '@/modules/chains';
import { ipApi } from '@/modules/ip';
import { SSEProvider } from '@/modules/live';
import { mirrorsApi } from '@/modules/mirrors';
import { nodesApi, nodesKeys } from '@/modules/nodes';
import { metricsApi } from '@/modules/overview';
import { providersApi } from '@/modules/providers';
import { NodeDetailPage } from '@/pages/NodeDetailPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import {
  SAMPLE_CORES,
  createTestQueryClient,
  makeNode,
  makeNodeDetail,
  renderWithProviders,
} from './testHelpers';

const DEFAULT_CONFIG_SNAPSHOT = {
  node_id: 1,
  core_type: 'xray',
  config_mode: 'managed' as const,
  config_template: '',
  core_config: { client_transport: 'xhttp' },
  rendered_config: '{"inbounds":[]}',
  rendered_hash: 'e4b2c109deadbeef',
  deployed_config: '{"inbounds":[]}',
  deployed_hash: 'e4b2c109deadbeef',
  in_sync: true,
  secrets_masked: true,
};

describe('NodeDetailPage (S05)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(DEFAULT_CONFIG_SNAPSHOT);
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({ state: 'idle', progress_pct: 0 });
    vi.spyOn(nodesApi, 'providerInfo').mockResolvedValue({
      node_id: 1,
      supported: false,
      server: null,
      ipv4_drift: false,
      ipv6_drift: false,
    });
    vi.spyOn(metricsApi, 'timeseries').mockResolvedValue({
      node_id: 1,
      range: '24h',
      points: [
        {
          ts: 1700000000,
          cpu_pct: 15,
          disk_used_pct: 31.2,
          load1: 0.42,
          mem_total_bytes: 2048,
          mem_used_bytes: 512,
          net_rx_bps: 100000,
          net_tx_bps: 200000,
          active_users: 14,
          xray_up_ratio: 1,
        },
        {
          ts: 1700003600,
          cpu_pct: 22,
          disk_used_pct: 31.8,
          load1: 0.55,
          mem_total_bytes: 2048,
          mem_used_bytes: 768,
          net_rx_bps: 150000,
          net_tx_bps: 250000,
          active_users: 16,
          xray_up_ratio: 1,
        },
      ],
    });
  });

  it('renders read-only 4-column header with IPv6 and single mTLS addr, host-only SubHeaderStrip actions, and roving tab order', async () => {
    const user = userEvent.setup();
    const detailSpy = vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          agent_version: '0.5.0',
          public_ipv6: '2001:db8::11',
          publish_ipv6: true,
        }),
      }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();
    expect(detailSpy).toHaveBeenCalledWith(1, expect.objectContaining({ signal: expect.any(AbortSignal) }));

    // Read-only header: NO Core Driver switcher, NO installed-cores strip, NO Xray install button
    expect(screen.queryByRole('radiogroup', { name: /core driver/i })).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-installed-cores')).not.toBeInTheDocument();
    expect(screen.queryByTestId('header-xray-install-btn')).not.toBeInTheDocument();

    // 4-column summary strip shows Agent, read-only Core + Running + version, Endpoints (IPv4 + IPv6 + Private + mTLS once), Transport
    expect(screen.getByTestId('node-agent-status')).toHaveTextContent('Online');
    expect(screen.getByTestId('node-agent-status')).toHaveTextContent('v0.5.0');
    const agentDot = screen.getByTestId('node-agent-status').querySelector('.wg-live-dot');
    expect(agentDot).toHaveAttribute('data-tone', 'ok');
    expect(agentDot).toHaveAttribute('data-live', 'true');
    expect(agentDot).toHaveClass('wg-live-dot-pulse');
    expect(screen.getByTestId('node-core-status')).toHaveTextContent('Xray (VLESS)');
    expect(screen.getByTestId('node-core-status')).toHaveTextContent('Running');
    expect(screen.getByTestId('node-core-status')).toHaveTextContent('v25.1.1');
    const coreDot = screen.getByTestId('node-core-status').querySelector('.wg-live-dot');
    expect(coreDot).toHaveAttribute('data-tone', 'ok');
    expect(coreDot).toHaveAttribute('data-live', 'true');
    expect(coreDot).toHaveClass('wg-live-dot-pulse');
    expect(screen.getByTestId('header-endpoint-ipv6')).toHaveTextContent('2001:db8::11');
    expect(screen.getByTestId('header-endpoint-ipv6-mode')).toHaveTextContent('published');
    expect(screen.getByTestId('node-header-endpoints')).toHaveTextContent('Private');
    expect(screen.getByTestId('node-header-endpoints')).not.toHaveTextContent('wg0');
    expect(screen.getAllByText('10.250.0.11:9223')).toHaveLength(1);
    expect(screen.getByTestId('node-transport-client')).toHaveTextContent('xhttp');
    expect(screen.getByTestId('node-transport-transit')).toHaveTextContent('xhttp');

    // SubHeaderStrip keeps ONLY host actions (no Sync/Restart Core on Overview)
    expect(screen.queryByRole('button', { name: 'Sync' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Restart Core' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();

    // 5-tab IA order: Overview -> Core -> Host Diagnostics -> Chains (1) -> IP & Providers
    const tabs = screen.getAllByRole('tab');
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      'Overview',
      'Core',
      'Host Diagnostics',
      'Chains (1)',
      'IP & Providers',
    ]);

    const overviewTab = screen.getByRole('tab', { name: 'Overview' });
    overviewTab.focus();
    await user.keyboard('{ArrowRight}');

    const coreTab = screen.getByRole('tab', { name: 'Core' });
    await waitFor(() => {
      expect(coreTab).toHaveFocus();
      expect(coreTab).toHaveAttribute('aria-selected', 'true');
    });
  });

  it('renders crisp 4-tile live vitals without Config Hash/Core version noise and hides Active Users chart on HAProxy/agent-only nodes', async () => {
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        latest_metrics: {
          ts: 1700003600,
          cpu_pct: 18.4,
          mem_used_bytes: 536870912,
          mem_total_bytes: 2147483648,
          disk_used_pct: 31.2,
          load1: 0.42,
          net_rx_bps: 1250000,
          net_tx_bps: 2500000,
          active_users: 14,
          xray_up: true,
        },
      }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    const { unmount } = render(wrapper);

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();

    const vitals = screen.getByTestId('node-overview-vitals');
    expect(within(vitals).getByText('CPU & Load1')).toBeInTheDocument();
    expect(within(vitals).getByText('Memory')).toBeInTheDocument();
    expect(within(vitals).getByText('Network')).toBeInTheDocument();
    expect(within(vitals).getByText('Active Users')).toBeInTheDocument();
    expect(within(vitals).queryByText('Config Hash')).not.toBeInTheDocument();
    expect(within(vitals).queryByText(/Core 25\.1\.1/i)).not.toBeInTheDocument();

    // Memory Usage chart renders real bytes + capacity (MiB / GiB) instead of %
    const memRegion = screen.getByRole('region', { name: 'Memory Usage' });
    expect(within(memRegion).getByText('512')).toBeInTheDocument();
    expect(within(memRegion).getByText('MiB / 2.0 GiB')).toBeInTheDocument();
    expect(within(memRegion).getByTestId('telemetry-chart-tooltip')).not.toHaveTextContent('% vs avg');

    // Dedicated Disk Utilization chart plots real disk_used_pct
    const diskRegion = screen.getByRole('region', { name: 'Disk Utilization' });
    expect(within(diskRegion).getByText('31.2')).toBeInTheDocument();
    expect(within(diskRegion).getByText('Disk %')).toBeInTheDocument();

    // Network Throughput chart renders auto-scaled headline from latest_metrics ((1.25M + 2.5M) * 8 / 1e6 = 30.0 Mbps)
    const netRegion = screen.getByRole('region', { name: 'Network Throughput' });
    expect(within(netRegion).getByText('30.0')).toBeInTheDocument();
    expect(within(netRegion).getByText('Mbps')).toBeInTheDocument();

    // Active Users and System Load (Load1) are TWO separate charts for Xray (6 charts total) with explicit units and zero % vs avg
    const usersRegion = screen.getByRole('region', { name: 'Active Users' });
    const loadRegion = screen.getByRole('region', { name: 'System Load (Load1)' });
    expect(within(usersRegion).getByText('14')).toBeInTheDocument();
    expect(within(usersRegion).getByTestId('telemetry-chart-tooltip')).not.toHaveTextContent('% vs avg');
    expect(within(loadRegion).getByText('0.42')).toBeInTheDocument();
    expect(within(loadRegion).getByTestId('telemetry-chart-tooltip')).not.toHaveTextContent('% vs avg');
    expect(screen.getAllByRole('radiogroup', { name: /time range$/i })).toHaveLength(6);
    expect(screen.getAllByText(/Window avg/i).length).toBeGreaterThanOrEqual(6);
    expect(screen.queryByText(/24h baseline/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();
    unmount();

    // HAProxy node: 4th tile is Disk (not Active Users), and Active Users chart is hidden (5 charts total)
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({ id: 2, name: 'relay-ha-02', core_type: 'haproxy' }),
      }),
    );
    render(
      renderWithProviders(<NodeDetailPage />, {
        initialEntries: ['/nodes/2'],
        routePath: '/nodes/:id',
      }).wrapper,
    );
    expect(await screen.findByRole('heading', { name: 'relay-ha-02' })).toBeInTheDocument();
    const haVitals = screen.getByTestId('node-overview-vitals');
    expect(within(haVitals).getByText('Disk')).toBeInTheDocument();
    expect(within(haVitals).queryByText('Active Users')).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Active Users' })).not.toBeInTheDocument();
    expect(screen.getAllByRole('radiogroup', { name: /time range$/i })).toHaveLength(5);
  });

  it('renders 404 fallback when node does not exist', async () => {
    vi.spyOn(nodesApi, 'detail').mockRejectedValue(
      new ApiError({ status: 404, code: 'not_found', error: 'node not found' }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/999'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByText(/Node not found \(404\)/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to Nodes' })).toBeInTheDocument();
  });

  it('degrades host tab gracefully on 502 with Retry Host Info while keeping other tabs working', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    const hostSpy = vi.spyOn(nodesApi, 'hostinfo').mockRejectedValueOnce(
      new ApiError({
        status: 502,
        code: 'node_hostinfo_failed',
        error: 'dial tcp 10.250.0.11:9223: timeout',
      }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=host'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByText(/node_hostinfo_failed/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retry Host Info' })).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: /Chains \(1\)/i }));
    expect((await screen.findAllByText('eu-transit-01')).length).toBeGreaterThan(0);
    expect(hostSpy).toHaveBeenCalledTimes(1);
  });

  it('shows Reboot VM solely in SubHeaderStrip when provider supports it and triggers IP check + rotate-ip on IP tab', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        ip_provider: {
          id: 5,
          name: 'custom-rotatable-vm',
          kind: 'example-vm',
          category: 'vm',
          configured_keys: ['api_token'],
          meta: {},
          capabilities: {
            can_allocate_ip: true,
            can_manage_dns: false,
            can_reboot_server: false,
            can_rotate_ip: true,
            can_discover_servers: false,
            requires_manual_ip: false,
          },
        },
      }),
    );

    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [] });
    const runChecksSpy = vi.spyOn(ipApi, 'runChecks').mockResolvedValue({ items: [] });
    const rotateIpSpy = vi.spyOn(nodesApi, 'rotateIp').mockResolvedValue({
      ok: true,
      node_id: 1,
      family: 'ipv4',
      old_ip: '198.51.100.11',
      new_ip: '203.0.113.21',
      dns_updated: false,
      reconciled: true,
      steps_completed: ['allocate', 'reconcile'],
      node: makeNode({ public_ipv4: '203.0.113.21' }),
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=ip'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    // Without can_reboot_server capability, Reboot VM is not shown anywhere
    expect(await screen.findByRole('button', { name: 'Run IP Check' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reboot VM' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    await waitFor(() => expect(runChecksSpy).toHaveBeenCalledWith({ node_id: 1 }));

    await user.click(screen.getByRole('button', { name: 'Change IP' }));
    const drawer = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    await user.click(within(drawer).getByRole('button', { name: 'Rotate IP Now' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Execute Rotate' }));
    await waitFor(() => expect(rotateIpSpy).toHaveBeenCalledWith(1, { family: 'ipv4' }));
  });

  it('renders a single Reboot VM button solely in SubHeaderStrip when can_reboot_server is true and gates reboot behind ConfirmDialog', async () => {
    const user = userEvent.setup();
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        ip_provider: {
          id: 5,
          name: 'hetzner-eu',
          kind: 'hetzner',
          category: 'vm',
          configured_keys: ['api_token'],
          meta: {},
          capabilities: {
            can_allocate_ip: true,
            can_manage_dns: false,
            can_reboot_server: true,
            can_rotate_ip: true,
            can_discover_servers: true,
            requires_manual_ip: false,
          },
        },
      }),
    );
    const rebootSpy = vi.spyOn(nodesApi, 'reboot').mockResolvedValue({
      ok: true,
      node_id: 1,
      rebooted: true,
      server_id: 'srv-01',
      status: 'rebooting',
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=ip'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('button', { name: 'Run IP Check' })).toBeInTheDocument();

    // Exactly ONE Reboot VM button on the entire page, located in SubHeaderStrip (not inside the IP tabpanel)
    const rebootButtons = screen.getAllByRole('button', { name: 'Reboot VM' });
    expect(rebootButtons).toHaveLength(1);
    const ipTabPanel = screen.getByRole('tabpanel');
    expect(within(ipTabPanel).queryByRole('button', { name: 'Reboot VM' })).not.toBeInTheDocument();

    // Opening and canceling ConfirmDialog must not call reboot API
    await user.click(rebootButtons[0]!);
    expect(rebootSpy).not.toHaveBeenCalled();
    const cancelDialog = await screen.findByRole('alertdialog');
    expect(within(cancelDialog).getByText('Reboot VM for edge-eu-01?')).toBeInTheDocument();
    await user.click(within(cancelDialog).getByRole('button', { name: 'Cancel' }));
    expect(rebootSpy).not.toHaveBeenCalled();

    // Confirming calls nodesApi.reboot(1) and shows success toast
    await user.click(rebootButtons[0]!);
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Reboot VM' }));
    await waitFor(() => expect(rebootSpy).toHaveBeenCalledWith(1));
    expect(await screen.findByText('VM reboot triggered')).toBeInTheDocument();
  });

  it('uses /chains?chain= deep links in Chains tab and 409 delete conflict dialog', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    vi.spyOn(nodesApi, 'remove').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'node referenced by chain eu-transit-01' }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=chains'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const tabLinks = await screen.findAllByRole('link', { name: 'eu-transit-01' });
    expect(tabLinks.length).toBeGreaterThan(0);
    for (const link of tabLinks) {
      expect(link).toHaveAttribute('href', '/chains?chain=10');
    }

    await user.click(screen.getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete Node' }));

    const conflictDialog = await screen.findByRole('alertdialog');
    const conflictLink = within(conflictDialog).getByRole('link', { name: /eu-transit-01/i });
    expect(conflictLink).toHaveAttribute('href', '/chains?chain=10');
  });

  it('hosts Sync and Restart Core inside the Core tab and gates Restart Core behind ConfirmDialog', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    const syncSpy = vi.spyOn(nodesApi, 'sync').mockResolvedValue({
      ok: true,
      node_id: 1,
      config_hash: 'e4b2c109deadbeef',
    });
    const restartSpy = vi.spyOn(nodesApi, 'restart').mockResolvedValue({
      ok: true,
      node_id: 1,
      xray_version: '25.1.1',
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=core'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const runtimeCard = await screen.findByTestId('core-runtime-card');
    const syncBtn = within(runtimeCard).getByRole('button', { name: 'Sync' });
    expect(syncBtn).toHaveAttribute('data-variant', 'secondary');
    await user.click(syncBtn);
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));

    await user.click(within(runtimeCard).getByRole('button', { name: 'Restart Core' }));
    expect(restartSpy).not.toHaveBeenCalled();

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText('Restart core on edge-eu-01?')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(restartSpy).not.toHaveBeenCalled();

    await user.click(within(runtimeCard).getByRole('button', { name: 'Restart Core' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Restart Core' }));

    await waitFor(() => expect(restartSpy).toHaveBeenCalledTimes(1));
    expect(restartSpy).toHaveBeenCalledWith(1);
  });

  it('re-initializes stateful node tab state when navigating directly between cached nodes', async () => {
    const user = userEvent.setup();
    const detail1 = makeNodeDetail({
      node: makeNode({ id: 1, name: 'edge-eu-01', host_label_base: 'DE Edge', public_ipv4: '198.51.100.11' }),
    });
    const detail2 = makeNodeDetail({
      node: makeNode({
        id: 2,
        name: 'edge-us-02',
        host_label_base: 'US Edge',
        public_ipv4: '198.51.100.22',
      }),
    });

    vi.spyOn(nodesApi, 'detail').mockImplementation(async (id: number) => (id === 2 ? detail2 : detail1));

    const queryClient = createTestQueryClient();
    queryClient.setQueryData(nodesKeys.detail(1), detail1);
    queryClient.setQueryData(nodesKeys.detail(2), detail2);

    render(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <SSEProvider enabled={false}>
            <ToastProvider>
              <TestMemoryRouter
                initialEntries={['/nodes/1?tab=chains']}
                routes={[{ path: '/nodes/$id', element: <NodeDetailPage /> }]}
              >
                <Link to="/nodes/$id" params={{ id: '2' }} search={{ tab: 'chains' }}>
                  Switch to Node 2
                </Link>
              </TestMemoryRouter>
            </ToastProvider>
          </SSEProvider>
        </I18nProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByLabelText(/Host Label Base/i)).toHaveValue('DE Edge');
    expect(screen.getByLabelText(/Public IPv4/i)).toHaveValue('198.51.100.11');

    await user.click(screen.getByRole('link', { name: 'Switch to Node 2' }));

    expect(await screen.findByRole('heading', { name: 'edge-us-02' })).toBeInTheDocument();
    expect(screen.getByLabelText(/Host Label Base/i)).toHaveValue('US Edge');
    expect(screen.getByLabelText(/Public IPv4/i)).toHaveValue('198.51.100.22');
  });

  it('rejects non-numeric trailing route identifiers like /nodes/1abc without fetching node 1', () => {
    const detailSpy = vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1abc'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(screen.getByText('Invalid node identifier')).toBeInTheDocument();
    expect(detailSpy).not.toHaveBeenCalled();
  });

  it('resets Overview telemetry chart view mode when switching directly between cached nodes', async () => {
    const user = userEvent.setup();
    const detail1 = makeNodeDetail({ node: makeNode({ id: 1, name: 'edge-eu-01' }) });
    const detail2 = makeNodeDetail({
      node: makeNode({ id: 2, name: 'edge-us-02', public_ipv4: '198.51.100.22' }),
    });

    vi.spyOn(nodesApi, 'detail').mockImplementation(async (id: number) => (id === 2 ? detail2 : detail1));

    const queryClient = createTestQueryClient();
    queryClient.setQueryData(nodesKeys.detail(1), detail1);
    queryClient.setQueryData(nodesKeys.detail(2), detail2);

    render(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <SSEProvider enabled={false}>
            <ToastProvider>
              <TestMemoryRouter
                initialEntries={['/nodes/1']}
                routes={[{ path: '/nodes/$id', element: <NodeDetailPage /> }]}
              >
                <Link to="/nodes/$id" params={{ id: '2' }}>
                  Switch to Node 2 Overview
                </Link>
              </TestMemoryRouter>
            </ToastProvider>
          </SSEProvider>
        </I18nProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();
    const dataTableButtons = screen.getAllByRole('button', { name: 'View Data Table' });
    expect(dataTableButtons.length).toBeGreaterThan(0);

    await user.click(dataTableButtons[0]!);
    expect(screen.getByRole('button', { name: 'View Chart' })).toHaveAttribute('aria-pressed', 'true');

    await user.click(screen.getByRole('link', { name: 'Switch to Node 2 Overview' }));

    expect(await screen.findByRole('heading', { name: 'edge-us-02' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'View Chart' })).not.toBeInTheDocument();
  });

  it('supports backward-compatible ?tab=config alias, shows zero core switchers, and displays Core Runtime & Lifecycle card', async () => {
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          installed_cores: [
            { type: 'xray', available: true, version: '25.5.1', service_active: true, managed: true },
            { type: 'haproxy', available: false, service_active: false, managed: false },
          ],
        }),
      }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=config'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('radiogroup', { name: 'Configuration mode' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Core' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.queryByRole('radiogroup', { name: /core driver/i })).not.toBeInTheDocument();

    const runtimeCard = screen.getByTestId('core-runtime-card');
    expect(within(runtimeCard).getByText('Xray (VLESS)')).toBeInTheDocument();
    expect(within(runtimeCard).getByText('Running')).toBeInTheDocument();
    expect(within(runtimeCard).getByTestId('core-xray-managed-badge')).toHaveTextContent('Managed by agent');
    expect(within(runtimeCard).getByTestId('core-config-hash')).toHaveTextContent('e4b2c109');
    expect(within(runtimeCard).getByTestId('core-installed-binary-xray')).toHaveTextContent('Xray 25.5.1');
    expect(within(runtimeCard).getByTestId('core-installed-binary-haproxy')).toHaveTextContent(
      'HAProxy · not installed',
    );
    expect(within(runtimeCard).getByTestId('core-xray-install-btn')).toBeInTheDocument();
    expect(within(runtimeCard).getByTestId('deactivate-core-btn')).toBeInTheDocument();
  });

  it('deactivates active core via ConfirmDialog and surfaces localized 409 Conflict dialog with blocking chain links', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    const switchCoreSpy = vi
      .spyOn(nodesApi, 'switchCore')
      .mockRejectedValueOnce(
        new ApiError({
          status: 409,
          code: 'conflict',
          error: 'cannot deactivate core while referenced by chain eu-transit-01',
        }),
      )
      .mockResolvedValueOnce({
        ok: true,
        node_id: 1,
        previous_core_type: 'xray',
        core_type: 'none',
        stopped_previous: true,
        active: false,
        installed_cores: [],
        node: makeNode({ id: 1, core_type: 'none', core_configured: false, core_running: false }),
      });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=core'],
      routePath: '/nodes/:id',
      lang: 'ru',
    });
    render(wrapper);

    const deactivateBtn = await screen.findByTestId('deactivate-core-btn');
    await user.click(deactivateBtn);
    expect(switchCoreSpy).not.toHaveBeenCalled();

    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Деактивировать ядро' }));

    const conflictDialog = await screen.findByRole('alertdialog');
    expect(
      within(conflictDialog).getByText('Невозможно деактивировать ядро · Конфликт 409'),
    ).toBeInTheDocument();
    expect(
      within(conflictDialog).getByText('Активные цепочки, блокирующие деактивацию ядра:'),
    ).toBeInTheDocument();
    const chainLink = within(conflictDialog).getByRole('link', { name: /eu-transit-01 \(Включено\)/i });
    expect(chainLink).toHaveAttribute('href', '/chains?chain=10');
    await user.click(within(conflictDialog).getByRole('button', { name: 'Закрыть' }));

    // Second confirmation succeeds and switches to core_type="none"
    await user.click(deactivateBtn);
    const confirmDialog2 = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog2).getByRole('button', { name: 'Деактивировать ядро' }));

    await waitFor(() => expect(switchCoreSpy).toHaveBeenLastCalledWith(1, 'none'));
    expect(await screen.findByText('Ядро деактивировано')).toBeInTheDocument();
  });

  it('uses distinct localized deletion heading, close label, and chain enabled/disabled labels in RU delete 409 dialog', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        chains: [
          {
            id: 10,
            name: 'eu-transit-01',
            label: 'EU Transit',
            entry_port: 443,
            egress_mode: 'direct',
            gateway_id: null,
            enabled: true,
            hops: [],
            created_at: '2026-01-01T00:00:00Z',
            updated_at: '2026-01-01T00:00:00Z',
          },
          {
            id: 11,
            name: 'eu-backup-02',
            label: 'EU Backup',
            entry_port: 8443,
            egress_mode: 'direct',
            gateway_id: null,
            enabled: false,
            hops: [],
            created_at: '2026-01-01T00:00:00Z',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
      }),
    );
    vi.spyOn(nodesApi, 'remove').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'node referenced by active chains' }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
      lang: 'ru',
    });
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Удалить' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Удалить узел' }));

    const conflictDialog = await screen.findByRole('alertdialog');
    expect(within(conflictDialog).getByText('Активные ссылки, блокирующие удаление:')).toBeInTheDocument();
    expect(within(conflictDialog).getByRole('button', { name: 'Закрыть диалог' })).toBeInTheDocument();
    expect(within(conflictDialog).getByRole('link', { name: 'eu-transit-01 (Включено)' })).toHaveAttribute(
      'href',
      '/chains?chain=10',
    );
    expect(within(conflictDialog).getByRole('link', { name: 'eu-backup-02 (Отключено)' })).toHaveAttribute(
      'href',
      '/chains?chain=11',
    );
  });

  it('shows Core Setup on core_type="none" node and activates Xray into Core Runtime & Workbench', async () => {
    const user = userEvent.setup();
    const unconfiguredNode = makeNode({
      id: 1,
      name: 'agent-only-01',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      agent_version: '0.5.0',
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: false, service_active: false, managed: false },
      ],
    });
    const configuredXrayNode = makeNode({
      id: 1,
      name: 'agent-only-01',
      core_type: 'xray',
      core_configured: true,
      core_running: true,
      agent_version: '0.5.0',
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: true, managed: true },
        { type: 'haproxy', available: false, service_active: false, managed: false },
      ],
    });

    vi.spyOn(nodesApi, 'detail')
      .mockResolvedValueOnce(
        makeNodeDetail({
          node: unconfiguredNode,
          chains: [],
          xray_status: {
            xray_up: false,
            active_users: 0,
            last_config_hash: '',
            last_error: '',
            last_seen_at: '2026-12-01T00:10:00Z',
            last_xray_version: '',
          },
        }),
      )
      .mockResolvedValue(makeNodeDetail({ node: configuredXrayNode, chains: [] }));

    const switchCoreSpy = vi.spyOn(nodesApi, 'switchCore').mockResolvedValue({
      ok: true,
      node_id: 1,
      previous_core_type: 'none',
      core_type: 'xray',
      stopped_previous: false,
      active: true,
      core_version: '25.5.1',
      installed_cores: configuredXrayNode.installed_cores!,
      node: configuredXrayNode,
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'agent-only-01' })).toBeInTheDocument();
    expect(screen.getByTestId('node-agent-status')).toHaveTextContent('Online');
    expect(screen.getByTestId('node-agent-status')).toHaveTextContent('v0.5.0');
    expect(screen.getByTestId('node-core-status')).toHaveTextContent('Not configured');
    expect(screen.queryByTestId('core-actions-disabled-hint')).not.toBeInTheDocument();
    expect(screen.getByTestId('agent-only-overview-banner')).toBeInTheDocument();

    // Jump from Overview banner to Core tab -> Core Setup screen renders
    await user.click(screen.getByRole('button', { name: 'Configure Core' }));
    const setupView = await screen.findByTestId('node-core-setup-view');
    expect(within(setupView).getByTestId('core-setup-card-xray')).toHaveTextContent('Installed · 25.5.1');
    expect(within(setupView).getByTestId('core-setup-card-haproxy')).toHaveTextContent(
      'Not installed on host',
    );

    // Click Activate & Configure on Xray -> calls switchCore(1, 'xray') and renders Core Runtime + Workbench
    await user.click(within(setupView).getByTestId('activate-core-xray'));
    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'xray'));
    expect(await screen.findByTestId('core-runtime-card')).toBeInTheDocument();
    expect(await screen.findByRole('radiogroup', { name: 'Configuration mode' })).toBeInTheDocument();
    expect(screen.queryByTestId('node-core-setup-view')).not.toBeInTheDocument();
  });

  it('shows clickable active install notice in header when viewing Overview and switches to Core tab on click', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({
      job_id: 'inst-active-1',
      core_type: 'xray',
      state: 'downloading',
      version: 'v25.6.0',
      progress_pct: 42,
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const notice = await screen.findByTestId('header-install-active-notice');
    expect(notice).toHaveTextContent('42%');

    await user.click(notice);
    expect(screen.getByRole('tab', { name: 'Core' })).toHaveAttribute('aria-selected', 'true');
    expect(await screen.findByTestId('core-install-progress-banner')).toBeInTheDocument();
    expect(screen.queryByTestId('header-install-active-notice')).not.toBeInTheDocument();
  });

  it('stays fail-closed on 409 core_unavailable when activating xray on core_type="none" node without mutating REALITY keys', async () => {
    const user = userEvent.setup();
    const freshNoneNode = makeNode({
      id: 1,
      name: 'agent-fresh-01',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      reality_sni: '',
      reality_public_key: '',
      reality_short_id: '',
    });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail({ node: freshNoneNode, chains: [] }));
    const switchCoreSpy = vi.spyOn(nodesApi, 'switchCore').mockRejectedValue(
      new ApiError({
        status: 409,
        code: 'core_unavailable',
        error: 'xray binary not installed on host',
      }),
    );
    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen');
    const patchSpy = vi.spyOn(nodesApi, 'patch');

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=core'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const setupView = await screen.findByTestId('node-core-setup-view');
    await user.click(within(setupView).getByTestId('activate-core-xray'));

    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'xray'));
    const conflictDialog = await screen.findByRole('alertdialog');
    expect(within(conflictDialog).getByText(/xray binary not installed on host/i)).toBeInTheDocument();
    expect(keygenSpy).not.toHaveBeenCalled();
    expect(patchSpy).not.toHaveBeenCalled();
  });

  it('keeps 5 clean tabs on reverse-tunnel nodes and exposes Make Subscription Mirror action in header', async () => {
    const user = userEvent.setup();
    const reverseNode = makeNode({
      id: 4,
      name: 'standby-fi-04',
      connection_mode: 'reverse',
      tunnel: {
        connected: true,
        transport: 'mtls',
        remote_addr: '198.51.100.84:51234',
        uptime_sec: 3600,
      },
    });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail({ node: reverseNode, chains: [] }));

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/4'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'standby-fi-04' })).toBeInTheDocument();
    const tabs = screen.getAllByRole('tab');
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      'Overview',
      'Core',
      'Host Diagnostics',
      'Chains (0)',
      'IP & Providers',
    ]);

    const makeMirrorBtn = screen.getByTestId('node-make-mirror-button');
    expect(makeMirrorBtn).toHaveTextContent('Make Subscription Mirror');
    expect(await screen.findByTestId('node-mirrors-card')).toBeInTheDocument();
    await user.click(makeMirrorBtn);
    expect(await screen.findByRole('heading', { name: 'Deploy Subscription Mirror' })).toBeInTheDocument();
  });
});
