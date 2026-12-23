import { useLocation } from '@tanstack/react-router';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { ChainsPage } from '@/pages/ChainsPage';
import { mockMatchMedia, renderWithRoutes } from '@/test/testUtils';
import { chainsApi } from '../api/chains.queries';
import { SAMPLE_CHAINS, SAMPLE_GATEWAYS, SAMPLE_NODES } from './fixtures';

const FORBIDDEN_DEV_JARGON_RE =
  /POST \/api\/v1\/chains|PATCH \/api\/v1\/chains|TerminatingHopIdx|\[TERM\]|FAIL-CLOSED GRAPH VERIFIED|Reverse-topological|egress-first|\bL4\b/i;

function LocationProbe() {
  const { pathname } = useLocation();
  return <span data-testid="current-pathname">{pathname}</span>;
}

function renderChainsPage(initialEntry = '/chains', lang: 'en' | 'ru' = 'en') {
  return renderWithRoutes(
    [
      { path: '/chains', element: <ChainsPage /> },
      { path: '/chains/new', element: <div data-testid="chain-new-route">New Chain Route</div> },
      { path: '/chains/$id', element: <div data-testid="chain-detail-route">Chain Detail Route</div> },
    ],
    { initialEntries: [initialEntry], lang, extra: <LocationProbe /> },
  );
}

describe('ChainsPage (clean inventory list + Probe All)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: SAMPLE_NODES });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: SAMPLE_GATEWAYS });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
      total: 1,
      items: [
        {
          id: 1,
          user_id: 1,
          name: 'sub-1',
          status: 'active',
          sub_token: 'example-sub-token',
          sub_url: 'https://sub.example.com/sub/example-sub-token',
          user_display_name: 'Alice',
          user_status: 'active',
          username: 'alice',
          vless_uuid: '11111111-2222-4333-8444-555555555555',
          xray_email: 'alice/sub-1',
          chain_ids: [1],
          chains: [],
          traffic_limit_bytes: 0,
          traffic_used_bytes: 0,
          traffic_reset_strategy: 'none',
          last_reset_at: null,
          expire_at: null,
          note: '',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
    });
  });

  it('renders clean inventory table without bottom expanded topology, navigates to /chains/:id on row/card click and /chains/new on Create Chain', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const { container } = renderChainsPage('/chains');

    expect(await screen.findByText('Configured Chains (2)')).toBeInTheDocument();
    // Bottom expanded topology & probe table must NOT appear on /chains
    expect(screen.queryByTestId('transit-patchbay')).not.toBeInTheDocument();
    expect(screen.queryByTestId('chain-probe-table')).not.toBeInTheDocument();
    // No useless Filters toggle button
    expect(screen.queryByRole('button', { name: /^Filters$/i })).not.toBeInTheDocument();
    // Header has Probe All (Secondary) + Create Chain (Primary)
    expect(screen.getByRole('button', { name: 'Probe All' })).toHaveAttribute('data-variant', 'secondary');
    expect(screen.getByRole('button', { name: 'Create Chain' })).toHaveAttribute('data-variant', 'primary');
    // Zero dev jargon
    expect(container.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);

    // Click desktop row -> navigates directly to /chains/1
    const table = screen.getByRole('table');
    const row1 = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    fireEvent.click(row1);
    expect(await screen.findByTestId('chain-detail-route')).toBeInTheDocument();
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/1');
  });

  it('navigates on mobile card tap and keyboard Enter, and opens /chains/new from Create Chain button', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const restoreMedia = mockMatchMedia(true);
    let view1: ReturnType<typeof renderChainsPage>;
    try {
      view1 = renderChainsPage('/chains');
      await screen.findByText('Configured Chains (2)');
      fireEvent.click(screen.getByTestId('chain-mobile-card-2'));
      expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/2');
      view1.unmount();
    } finally {
      restoreMedia();
    }

    const view2 = renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');
    const table = screen.getByRole('table');
    const row2 = within(table).getByText('apac-backup').closest('tr')!;
    fireEvent.keyDown(row2, { key: 'Enter' });
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/2');
    view2.unmount();

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');
    fireEvent.click(screen.getByRole('button', { name: 'Create Chain' }));
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/new');
  });

  it('supports always-visible inline filter bar without toolbar Reset button and empty state', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const firstView = renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    // Reset button is absent from inline toolbar
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    // Filter to Disabled
    fireEvent.click(screen.getByRole('button', { name: 'Disabled (1)' }));
    const table = screen.getByRole('table');
    expect(within(table).queryByText('eu-xhttp-relay')).not.toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    // Switch back to All pill
    fireEvent.click(screen.getByRole('button', { name: 'All (2)' }));
    expect(within(table).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();

    // Search filter + filtered empty state Clear Filters
    fireEvent.change(screen.getByLabelText('Filter chains'), { target: { value: 'eu-xhttp' } });
    expect(within(table).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(table).queryByText('apac-backup')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Filter chains'), { target: { value: 'no-match-chain' } });
    fireEvent.click(await screen.findByRole('button', { name: 'Clear Filters' }));
    expect(within(screen.getByRole('table')).getByText('eu-xhttp-relay')).toBeInTheDocument();
    firstView.unmount();

    // Empty state when 0 chains configured
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    renderChainsPage('/chains');
    expect(await screen.findByText('No routing chains configured')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Probe All' })).toBeDisabled();
  });

  it('probes all enabled chains via Probe All with live progress and updates Last Probe cells in-place (RTT & Failed at Hop N)', async () => {
    const enabledChain2: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      id: 3,
      name: 'us-transit-west',
      label: 'US West',
      enabled: true,
    };
    const allChains: Schemas['ChainDTO'][] = [SAMPLE_CHAINS[0]!, SAMPLE_CHAINS[1]!, enabledChain2];
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: allChains });

    let resolveChain1: ((val: Schemas['ChainProbeResultDTO']) => void) | undefined;
    let resolveChain3: ((val: Schemas['ChainProbeResultDTO']) => void) | undefined;

    const probeSpy = vi.spyOn(chainsApi, 'probe').mockImplementation((chainId: number) => {
      if (chainId === 1) {
        return new Promise((resolve) => {
          resolveChain1 = resolve;
        });
      }
      return new Promise((resolve) => {
        resolveChain3 = resolve;
      });
    });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (3)');

    const table = screen.getByRole('table');
    const row1 = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    const row2 = within(table).getByText('apac-backup').closest('tr')!;
    const row3 = within(table).getByText('us-transit-west').closest('tr')!;

    fireEvent.click(screen.getByRole('button', { name: 'Probe All' }));

    // Shows live progress and marks active enabled chains as Probing…, skips disabled chain 2
    expect(await screen.findByRole('button', { name: 'Probing 1/2…' })).toBeInTheDocument();
    expect(within(row1).getByTestId('chain-last-probe-1')).toHaveTextContent('Probing…');
    expect(within(row3).getByTestId('chain-last-probe-3')).toHaveTextContent('Probing…');
    expect(within(row2).getByTestId('chain-last-probe-2')).toHaveTextContent('Not Probed');

    // Resolve Chain 1 healthy -> updates in-place to 42 ms ✓, progress moves to 2/2
    resolveChain1?.({
      chain_id: 1,
      ok: true,
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 42, egress_ip: '203.0.113.77' },
    });

    await waitFor(() => {
      expect(within(row1).getByTestId('chain-last-probe-1')).toHaveTextContent('42 ms ✓');
    });
    expect(screen.getByRole('button', { name: 'Probing 2/2…' })).toBeInTheDocument();

    // Resolve Chain 3 failing at Hop 1 -> updates in-place to Failed at Hop 1 ✗
    resolveChain3?.({
      chain_id: 3,
      ok: false,
      error: 'hop 1 timeout',
      hops: [
        {
          hop_order: 0,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
          target: '10.250.0.2:8444',
          ok: true,
          rtt_ms: 8,
        },
        {
          hop_order: 1,
          from_kind: 'node',
          from_node_id: 2,
          from_node_name: 'core-de-02',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'gateway',
          to_node_id: null,
          to_node_name: null,
          to_gateway_id: 10,
          to_gateway_name: 'gw-egress-01',
          transit_family: 'auto',
          target: '203.0.113.77:443',
          ok: false,
          rtt_ms: 0,
          error: 'connection refused',
        },
      ],
    });

    await waitFor(() => {
      expect(within(row3).getByTestId('chain-last-probe-3')).toHaveTextContent('Failed at Hop 1 ✗');
    });
    expect(within(row3).getByTestId('chain-last-probe-3')).toHaveAttribute('title', 'connection refused');
    expect(await screen.findByRole('button', { name: 'Probe All' })).toBeEnabled();

    // Only the 2 enabled chains were probed (disabled chain id=2 was skipped)
    expect(probeSpy).toHaveBeenCalledTimes(2);
    expect(probeSpy).toHaveBeenCalledWith(1, undefined);
    expect(probeSpy).toHaveBeenCalledWith(3, undefined);
    expect(probeSpy).not.toHaveBeenCalledWith(2, expect.anything());
  });

  it('supports direct inline Probe and Delete -> ConfirmDialog without row navigation, while clicking row opens canvas', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    const probeSpy = vi.spyOn(chainsApi, 'probe').mockResolvedValue({
      chain_id: 1,
      ok: true,
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 18, egress_ip: '203.0.113.77' },
    });
    const removeSpy = vi.spyOn(chainsApi, 'remove').mockResolvedValue({ ok: true });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    const table = screen.getByRole('table');
    const row = within(table).getByText('eu-xhttp-relay').closest('tr')!;

    // No Edit button or More actions overflow menu on the row
    expect(within(row).queryByRole('button', { name: /More actions/i })).not.toBeInTheDocument();
    expect(within(row).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();

    // Direct inline Probe (stays on /chains and updates Last Probe in-place)
    await user.click(within(row).getByRole('button', { name: 'Probe' }));
    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith(1, undefined);
    });
    expect(within(table).getByTestId('chain-last-probe-1')).toHaveTextContent('18 ms ✓');
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains');

    // Direct inline Delete -> ConfirmDialog
    await user.click(within(row).getByRole('button', { name: 'Delete' }));
    const alertDialog = await screen.findByRole('alertdialog');
    expect(within(alertDialog).getByText(/unlinks it from 1 bound subscription\./i)).toBeInTheDocument();
    fireEvent.click(within(alertDialog).getByRole('button', { name: 'Delete Chain' }));
    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });

    // Clicking the chain row navigates to /chains/1
    await user.click(within(row).getByText('eu-xhttp-relay'));
    expect(await screen.findByTestId('chain-detail-route')).toBeInTheDocument();
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/1');
  });

  it('localizes EGRESS column (desktop + mobile) and fallback probe errors in RU mode', async () => {
    const user = userEvent.setup({ delay: null });
    const blackholeChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[1]!,
      id: 3,
      name: 'drop-blackhole',
      egress_mode: 'blackhole',
      gateway_id: null,
    };
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [...SAMPLE_CHAINS, blackholeChain] });
    vi.spyOn(chainsApi, 'probe').mockRejectedValue('unexpected non-error rejection');

    const ruDesktop = renderChainsPage('/chains', 'ru');
    expect(await screen.findByText('Настроенные цепочки (3)')).toBeInTheDocument();

    const table = screen.getByRole('table');
    expect(within(table).getByText('Шлюз (gw-egress-01)')).toBeInTheDocument();
    expect(within(table).getByText('Прямой')).toBeInTheDocument();
    expect(within(table).getByText('Блокировка')).toBeInTheDocument();
    expect(within(table).queryByText('Gateway (gw-egress-01)')).not.toBeInTheDocument();
    expect(within(table).queryByText('Direct')).not.toBeInTheDocument();

    // Localized egress search works in RU without toolbar Reset button
    fireEvent.change(screen.getByLabelText('Поиск цепочек'), { target: { value: 'Прямой' } });
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();
    expect(within(table).queryByText('eu-xhttp-relay')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Сбросить' })).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Поиск цепочек'), { target: { value: '' } });

    // Triggering a non-Error probe failure shows RU fallback message (not English)
    const row = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Проверить' }));

    expect(await screen.findByText('Не удалось выполнить проверку цепочки.')).toBeInTheDocument();
    ruDesktop.unmount();

    // Mobile cards also render localized egress labels
    const restoreMedia = mockMatchMedia(true);
    try {
      renderChainsPage('/chains', 'ru');
      await screen.findByText('Настроенные цепочки (3)');
      expect(screen.getByTestId('chain-mobile-card-1')).toHaveTextContent('Шлюз (gw-egress-01)');
      expect(screen.getByTestId('chain-mobile-card-2')).toHaveTextContent('Прямой');
      expect(screen.getByTestId('chain-mobile-card-3')).toHaveTextContent('Блокировка');
    } finally {
      restoreMedia();
    }
  });

  it('renders hop counts cleanly in HOPS without ENTRY PORT or :Auto across desktop and mobile cards in EN/RU', async () => {
    const customDefaultHaNode = {
      ...SAMPLE_NODES[0]!,
      id: 3,
      name: 'relay-ha-8443',
      core_type: 'haproxy' as const,
      core_config: { default_listen_port: 8443, sni_routing_mode: 'auto' },
    };
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [...SAMPLE_NODES, customDefaultHaNode] });

    const autoXrayChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[1]!,
      id: 10,
      name: 'xray-default-entry',
      entry_port: 0,
      enabled: true,
    };
    const autoHaChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      id: 11,
      name: 'ha-default-8443',
      entry_port: 0,
      hops: [
        { ...SAMPLE_CHAINS[0]!.hops[0]!, node_id: 3, node_name: 'relay-ha-8443' },
        SAMPLE_CHAINS[0]!.hops[1]!,
      ],
    };
    const customPortChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[1]!,
      id: 12,
      name: 'custom-9443',
      entry_port: 9443,
      enabled: true,
    };
    vi.spyOn(chainsApi, 'list').mockResolvedValue({
      items: [autoXrayChain, autoHaChain, customPortChain],
    });

    const enView = renderChainsPage('/chains', 'en');
    expect(await screen.findByText('Configured Chains (3)')).toBeInTheDocument();

    const enTable = screen.getByRole('table');
    expect(enTable.textContent).not.toMatch(/:Auto\b/i);
    expect(within(enTable).getByRole('columnheader', { name: 'Hops' })).toBeInTheDocument();
    expect(within(enTable).queryByRole('columnheader', { name: 'ENTRY PORT' })).not.toBeInTheDocument();

    const rowAutoXray = within(enTable).getByText('xray-default-entry').closest('tr')!;
    expect(within(rowAutoXray).getByText('1 hop')).toBeInTheDocument();
    expect(rowAutoXray.textContent).not.toContain(':443');

    const rowAutoHa = within(enTable).getByText('ha-default-8443').closest('tr')!;
    expect(within(rowAutoHa).getByText('2 hops')).toBeInTheDocument();
    expect(rowAutoHa.textContent).not.toContain(':8443');

    const rowCustom = within(enTable).getByText('custom-9443').closest('tr')!;
    expect(within(rowCustom).getByText('1 hop')).toBeInTheDocument();
    expect(rowCustom.textContent).not.toContain(':9443');

    enView.unmount();

    // Mobile cards (EN) show clean hop counts without port clutter or :Auto
    const restoreEnMobile = mockMatchMedia(true);
    try {
      const enMobileView = renderChainsPage('/chains', 'en');
      await screen.findByText('Configured Chains (3)');
      const mobileAuto = screen.getByTestId('chain-mobile-card-10');
      expect(mobileAuto).toHaveTextContent('1 hop');
      expect(mobileAuto.textContent).not.toMatch(/:Auto\b|:443/i);
      enMobileView.unmount();
    } finally {
      restoreEnMobile();
    }

    // RU localization check (desktop + mobile)
    const ruDesktopView = renderChainsPage('/chains', 'ru');
    expect(await screen.findByText('Настроенные цепочки (3)')).toBeInTheDocument();
    const ruTable = screen.getByRole('table');
    expect(within(ruTable).getByRole('columnheader', { name: 'Хопы' })).toBeInTheDocument();
    expect(within(ruTable).queryByRole('columnheader', { name: 'ПОРТ ВХОДА' })).not.toBeInTheDocument();
    ruDesktopView.unmount();

    const restoreRuMobile = mockMatchMedia(true);
    try {
      renderChainsPage('/chains', 'ru');
      await screen.findByText('Настроенные цепочки (3)');
      expect(screen.getByTestId('chain-mobile-card-10')).toHaveTextContent('1 хоп');
      expect(screen.getByTestId('chain-mobile-card-10').textContent).not.toContain(':443');
    } finally {
      restoreRuMobile();
    }
  });
});
