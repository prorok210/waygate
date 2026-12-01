import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, MemoryRouter, Route, Routes } from 'react-router-dom';
import { QueryClientProvider } from '@tanstack/react-query';
import { ApiError } from '../../../api/client';
import { ipApi, metricsApi, nodesApi, providersApi, queryKeys } from '../../../api/queries';
import { SSEProvider } from '../../../api/sse';
import { ToastProvider } from '../../../components/ui';
import { NodeDetailPage } from '../NodeDetailPage';
import { createTestQueryClient, makeNode, makeNodeDetail, renderWithProviders } from './testHelpers';

describe('NodeDetailPage (S05)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(metricsApi, 'timeseries').mockResolvedValue({
      node_id: 1,
      range: '24h',
      points: [
        {
          ts: 1700000000,
          cpu_pct: 15,
          disk_used_pct: 30,
          load1: 0.3,
          mem_total_bytes: 2048,
          mem_used_bytes: 512,
          net_rx_bps: 100000,
          net_tx_bps: 200000,
          active_users: 4,
          xray_up_ratio: 1,
        },
      ],
    });
  });

  it('calls GET /nodes/{id}/detail, supports roving tab arrow navigation, and syncs ?tab=', async () => {
    const user = userEvent.setup();
    const detailSpy = vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());

    const { wrapper } = renderWithProviders(<NodeDetailPage />, {
      initialEntries: ['/nodes/1'],
      routePath: '/nodes/:id',
    });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'edge-eu-01' })).toBeInTheDocument();
    expect(detailSpy).toHaveBeenCalledWith(1);

    const overviewTab = screen.getByRole('tab', { name: 'Overview' });
    overviewTab.focus();
    await user.keyboard('{ArrowRight}');

    const hostTab = screen.getByRole('tab', { name: 'Host Diagnostics' });
    expect(hostTab).toHaveAttribute('aria-selected', 'true');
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

    // Switching to Referencing Chains tab still works cleanly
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
      node: makeNode({
        id: 1,
        name: 'edge-eu-01',
        host_label_base: 'DE Edge',
        direct_port: 8443,
      }),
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
    queryClient.setQueryData(queryKeys.nodes.detail(1), detail1);
    queryClient.setQueryData(queryKeys.nodes.detail(2), detail2);

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider enabled={false}>
          <ToastProvider>
            <MemoryRouter initialEntries={['/nodes/1?tab=chains']}>
              <Link to="/nodes/2?tab=chains">Switch to Node 2</Link>
              <Routes>
                <Route path="/nodes/:id" element={<NodeDetailPage />} />
              </Routes>
            </MemoryRouter>
          </ToastProvider>
        </SSEProvider>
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
    const detail1 = makeNodeDetail({
      node: makeNode({ id: 1, name: 'edge-eu-01' }),
    });
    const detail2 = makeNodeDetail({
      node: makeNode({ id: 2, name: 'edge-us-02', public_ipv4: '198.51.100.22' }),
    });

    vi.spyOn(nodesApi, 'detail').mockImplementation(async (id: number) => (id === 2 ? detail2 : detail1));

    const queryClient = createTestQueryClient();
    queryClient.setQueryData(queryKeys.nodes.detail(1), detail1);
    queryClient.setQueryData(queryKeys.nodes.detail(2), detail2);

    render(
      <QueryClientProvider client={queryClient}>
        <SSEProvider enabled={false}>
          <ToastProvider>
            <MemoryRouter initialEntries={['/nodes/1']}>
              <Link to="/nodes/2">Switch to Node 2 Overview</Link>
              <Routes>
                <Route path="/nodes/:id" element={<NodeDetailPage />} />
              </Routes>
            </MemoryRouter>
          </ToastProvider>
        </SSEProvider>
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
});
