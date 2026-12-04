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

describe('NodeDetailPage (S05)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({ state: 'idle', progress_pct: 0 });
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

  it('calls GET /nodes/{id}/detail, supports roving tab arrow navigation, and demotes header Sync to Secondary', async () => {
    const user = userEvent.setup();
    const detailSpy = vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();
    expect(detailSpy).toHaveBeenCalledWith(1, expect.objectContaining({ signal: expect.any(AbortSignal) }));

    // Header and Overview KPI tile show transport/config hash without "Config Mode:" or "managed" noise
    expect(screen.getByTestId('node-transport-client')).toHaveTextContent('xhttp');
    expect(screen.getByTestId('node-transport-transit')).toHaveTextContent('xhttp');
    expect(screen.queryByText(/Config Mode:/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();

    // Header Sync must be Secondary (not Primary)
    const syncBtn = screen.getByRole('button', { name: 'Sync' });
    expect(syncBtn).toHaveAttribute('data-variant', 'secondary');

    const overviewTab = screen.getByRole('tab', { name: 'Overview' });
    overviewTab.focus();
    await user.keyboard('{ArrowRight}');

    const hostTab = screen.getByRole('tab', { name: 'Host Diagnostics' });
    await waitFor(() => {
      expect(hostTab).toHaveFocus();
      expect(hostTab).toHaveAttribute('aria-selected', 'true');
    });
  });

  it('fixes C2: Disk Utilization shows real disk metric (never rx/tx) and splits Active Users & System Load (Load1) into separate charts', async () => {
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
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();

    // Disk Utilization summary tile displays real disk usage and NEVER network rx/tx
    expect(screen.getByText('Root volume healthy')).toBeInTheDocument();
    expect(screen.queryByText(/rx \/ .* tx/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();

    // Dedicated Disk Utilization chart plots real disk_used_pct
    const diskRegion = screen.getByRole('region', { name: 'Disk Utilization' });
    expect(within(diskRegion).getByText('31.2')).toBeInTheDocument();
    expect(within(diskRegion).getByText('Disk %')).toBeInTheDocument();

    // Network Throughput chart renders headline Mbps from latest_metrics ((1.25M + 2.5M) * 8 / 1e6 = 30.00 Mbps)
    const netRegion = screen.getByRole('region', { name: 'Network Throughput' });
    expect(within(netRegion).getByText('30.00')).toBeInTheDocument();
    expect(within(netRegion).getByText('Mbps')).toBeInTheDocument();

    // Active Users and System Load (Load1) are TWO separate charts (never combined)
    expect(screen.queryByRole('region', { name: 'Active Users & Load1' })).not.toBeInTheDocument();
    const usersRegion = screen.getByRole('region', { name: 'Active Users' });
    const loadRegion = screen.getByRole('region', { name: 'System Load (Load1)' });
    expect(within(usersRegion).getByText('14')).toBeInTheDocument();
    expect(within(loadRegion).getByText('0.42')).toBeInTheDocument();

    // Consistent top-right range switcher across ALL 6 charts + honest Window avg (no fake "24h baseline")
    expect(screen.getAllByRole('radiogroup', { name: /time range$/i })).toHaveLength(6);
    expect(screen.getAllByText(/Window avg/i).length).toBeGreaterThanOrEqual(6);
    expect(screen.queryByText(/24h baseline/i)).not.toBeInTheDocument();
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

    await user.click(screen.getByRole('tab', { name: /Referencing Chains/i }));
    expect((await screen.findAllByText('eu-transit-01')).length).toBeGreaterThan(0);
    expect(hostSpy).toHaveBeenCalledTimes(1);
  });

  it('disables Reboot VM without capability and triggers IP check + rotate-ip on IP tab', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        ip_provider: {
          id: 5,
          name: 'manual-ip',
          kind: 'manual',
          category: 'vm',
          configured_keys: [],
          meta: {},
          capabilities: {
            can_allocate_ip: false,
            can_manage_dns: false,
            can_reboot_server: false,
            can_rotate_ip: true,
            requires_manual_ip: true,
          },
        },
      }),
    );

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

    const rebootBtn = await screen.findByRole('button', { name: 'Reboot VM' });
    expect(rebootBtn).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    await waitFor(() => expect(runChecksSpy).toHaveBeenCalledWith({ node_id: 1 }));

    await user.click(screen.getByRole('button', { name: 'Quick Rotate IP' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Rotate IP Now' }));
    await waitFor(() => expect(rotateIpSpy).toHaveBeenCalledWith(1, { family: 'ipv4' }));
  });

  it('uses /chains?chain= deep links in Referencing Chains tab and 409 delete conflict dialog', async () => {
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

  it('gates header Restart Core behind ConfirmDialog before calling nodesApi.restart', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    const restartSpy = vi.spyOn(nodesApi, 'restart').mockResolvedValue({
      ok: true,
      node_id: 1,
      xray_version: '25.1.1',
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Restart Core' }));
    expect(restartSpy).not.toHaveBeenCalled();

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText('Restart core on edge-eu-01?')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(restartSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Restart Core' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Restart Core' }));

    await waitFor(() => expect(restartSpy).toHaveBeenCalledTimes(1));
    expect(restartSpy).toHaveBeenCalledWith(1);
  });

  it('re-initializes stateful node tab state when navigating directly between cached nodes', async () => {
    const user = userEvent.setup();
    const detail1 = makeNodeDetail({
      node: makeNode({ id: 1, name: 'edge-eu-01', host_label_base: 'DE Edge', direct_port: 8443 }),
    });
    const detail2 = makeNodeDetail({
      node: makeNode({
        id: 2,
        name: 'edge-us-02',
        host_label_base: 'US Edge',
        direct_port: 443,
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
    expect(screen.getByLabelText(/Direct Port/i)).toHaveValue('8443');

    await user.click(screen.getByRole('link', { name: 'Switch to Node 2' }));

    expect(await screen.findByRole('heading', { name: 'edge-us-02' })).toBeInTheDocument();
    expect(screen.getByLabelText(/Host Label Base/i)).toHaveValue('US Edge');
    expect(screen.getByLabelText(/Direct Port/i)).toHaveValue('443');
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

  it('switches Core Driver via ConfirmDialog and POST /api/v1/nodes/{id}/core/switch', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail')
      .mockResolvedValueOnce(
        makeNodeDetail({
          node: makeNode({
            id: 1,
            core_type: 'xray',
            installed_cores: [
              { type: 'xray', available: true, version: '25.5.1', service_active: true, managed: false },
              { type: 'haproxy', available: false, service_active: false, managed: false },
            ],
          }),
        }),
      )
      .mockResolvedValue(makeNodeDetail({ node: makeNode({ id: 1, core_type: 'haproxy' }) }));
    const switchCoreSpy = vi.spyOn(nodesApi, 'switchCore').mockResolvedValue({
      ok: true,
      node_id: 1,
      previous_core_type: 'xray',
      core_type: 'haproxy',
      stopped_previous: true,
      active: true,
      core_version: '2.8.5',
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: false },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
      ],
      node: makeNode({ id: 1, name: 'edge-eu-01', core_type: 'haproxy', core_running: true }),
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const coreGroup = await screen.findByRole('radiogroup', { name: 'Node core driver' });
    expect(within(coreGroup).getByRole('radio', { name: 'None' })).toHaveAttribute('aria-checked', 'false');
    expect(within(coreGroup).getByRole('radio', { name: 'Xray (VLESS)' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(screen.getByTestId('header-installed-core-xray')).toHaveTextContent('Xray 25.5.1');
    expect(screen.getByTestId('header-installed-core-haproxy')).toHaveTextContent('HAProxy · not installed');

    // Selecting HAProxy opens ConfirmDialog with warning because haproxy is reported not installed
    await user.click(within(coreGroup).getByRole('radio', { name: 'HAProxy (L4)' }));
    expect(switchCoreSpy).not.toHaveBeenCalled();

    const confirmDialog = await screen.findByRole('alertdialog');
    expect(
      within(confirmDialog).getByText('Switch core driver on edge-eu-01 to HAProxy (L4)?'),
    ).toBeInTheDocument();
    expect(within(confirmDialog).getByText(/re-renders config for HAProxy \(L4\)/i)).toBeInTheDocument();
    expect(
      within(confirmDialog).getByText(/Warning: HAProxy \(L4\) is not reported as installed/i),
    ).toBeInTheDocument();

    // Cancel aborts switch cleanly
    await user.click(within(confirmDialog).getByRole('button', { name: 'Cancel' }));
    expect(switchCoreSpy).not.toHaveBeenCalled();

    // Confirm triggers POST /api/v1/nodes/1/core/switch with coreType='haproxy'
    await user.click(within(coreGroup).getByRole('radio', { name: 'HAProxy (L4)' }));
    const confirmDialog2 = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog2).getByRole('button', { name: 'Switch Core Driver' }));

    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'haproxy'));
    expect(await screen.findByText('Core driver switched')).toBeInTheDocument();
  });

  it('surfaces localized 409 Conflict dialog with blocking chain links when core driver switch is rejected', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    vi.spyOn(nodesApi, 'switchCore').mockRejectedValue(
      new ApiError({
        status: 409,
        code: 'conflict',
        error:
          'cannot switch node core_type to haproxy while referenced as direct exit in chain eu-transit-01',
      }),
    );

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
      lang: 'ru',
    });
    render(wrapper);

    const coreGroup = await screen.findByRole('radiogroup', { name: 'Драйвер ядра узла' });
    await user.click(within(coreGroup).getByRole('radio', { name: 'HAProxy (L4)' }));

    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Сменить драйвер ядра' }));

    const conflictDialog = await screen.findByRole('alertdialog');
    expect(
      within(conflictDialog).getByText('Невозможно сменить драйвер ядра · Конфликт 409'),
    ).toBeInTheDocument();
    expect(
      within(conflictDialog).getByText('Активные цепочки, блокирующие смену драйвера ядра:'),
    ).toBeInTheDocument();
    expect(
      within(conflictDialog).queryByText('Active references blocking deletion:'),
    ).not.toBeInTheDocument();
    expect(within(conflictDialog).getByRole('button', { name: 'Закрыть диалог' })).toBeInTheDocument();
    expect(within(conflictDialog).getByText(/cannot switch node core_type to haproxy/i)).toBeInTheDocument();
    const chainLink = within(conflictDialog).getByRole('link', { name: /eu-transit-01 \(Включено\)/i });
    expect(chainLink).toHaveAttribute('href', '/chains?chain=10');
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

  it('renders only a single Core Driver switcher on /nodes/:id?tab=config (header only, hidden in workbench)', async () => {
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      config_template: '',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'e4b2c109deadbeef',
      deployed_config: '{"inbounds":[]}',
      deployed_hash: 'e4b2c109deadbeef',
      in_sync: true,
      secrets_masked: true,
    });

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1?tab=config'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('radiogroup', { name: 'Configuration mode' })).toBeInTheDocument();
    expect(screen.getAllByRole('radiogroup', { name: /core driver/i })).toHaveLength(1);
    expect(screen.getByRole('radiogroup', { name: 'Node core driver' })).toBeInTheDocument();
    expect(screen.queryByRole('radiogroup', { name: 'Core driver' })).not.toBeInTheDocument();
  });

  it('renders separate Agent/Core statuses, disables Sync/Restart, and shows Core Setup activating Xray into workbench for core_type="none"', async () => {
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

    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      config_template: '',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'e4b2c109deadbeef',
      deployed_config: '',
      deployed_hash: '',
      in_sync: false,
      secrets_masked: true,
    });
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
    expect(screen.getByRole('button', { name: 'Sync' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Restart Core' })).toBeDisabled();
    expect(screen.getByTestId('core-actions-disabled-hint')).toBeInTheDocument();
    expect(screen.getByTestId('agent-only-overview-banner')).toBeInTheDocument();

    // Jump from Overview banner to Core Config tab -> Core Setup screen renders instead of workbench
    await user.click(screen.getByRole('button', { name: 'Configure Core' }));
    const setupView = await screen.findByTestId('node-core-setup-view');
    expect(within(setupView).getByTestId('core-setup-card-xray')).toHaveTextContent('Installed · 25.5.1');
    expect(within(setupView).getByTestId('core-setup-card-haproxy')).toHaveTextContent(
      'Not installed on host',
    );

    // Click Activate & Configure on Xray -> calls switchCore(1, 'xray') and renders NodeConfigWorkbench
    await user.click(within(setupView).getByTestId('activate-core-xray'));
    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'xray'));
    expect(await screen.findByRole('radiogroup', { name: 'Configuration mode' })).toBeInTheDocument();
    expect(screen.queryByTestId('node-core-setup-view')).not.toBeInTheDocument();
  });

  it('switches configured node back to None via ConfirmDialog and surfaces 409 core_unavailable cleanly', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({ node: makeNode({ id: 1, core_type: 'xray' }), chains: [] }),
    );
    const switchCoreSpy = vi
      .spyOn(nodesApi, 'switchCore')
      .mockRejectedValueOnce(
        new ApiError({
          status: 409,
          code: 'core_unavailable',
          error: 'haproxy binary not found on host',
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
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    const coreGroup = await screen.findByRole('radiogroup', { name: 'Node core driver' });

    // 1. core_unavailable 409 surfaces clean dialog without fake blocking chain list
    await user.click(within(coreGroup).getByRole('radio', { name: 'HAProxy (L4)' }));
    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Switch Core Driver' }),
    );
    const conflictDialog = await screen.findByRole('alertdialog');
    expect(within(conflictDialog).getByText(/Agent cannot activate HAProxy \(L4\)/i)).toBeInTheDocument();
    expect(within(conflictDialog).getByText(/haproxy binary not found on host/i)).toBeInTheDocument();
    await user.click(within(conflictDialog).getByRole('button', { name: 'Close' }));

    // 2. Switching to None shows disable-core confirmation and calls switchCore(1, 'none')
    await user.click(within(coreGroup).getByRole('radio', { name: 'None' }));
    const noneDialog = await screen.findByRole('alertdialog');
    expect(within(noneDialog).getByText(/switches this node to agent-only mode/i)).toBeInTheDocument();
    await user.click(within(noneDialog).getByRole('button', { name: 'Switch Core Driver' }));
    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'none'));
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
      initialEntries: ['/nodes/1?tab=config'],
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
});
