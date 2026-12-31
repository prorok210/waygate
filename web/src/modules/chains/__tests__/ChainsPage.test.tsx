import { useLocation } from '@tanstack/react-router';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { ChainsPage } from '@/pages/ChainsPage';
import { createUser, mockMatchMedia, renderWithRoutes } from '@/test/testUtils';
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

describe('ChainsPage (redesigned inventory list, protocols, route, persisted Last Probe)', () => {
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

  it('renders clean inventory table with Route, Protocols, digit-only Hops, and no Cores/Egress columns', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const { container } = renderChainsPage('/chains');

    expect(await screen.findByText('Configured Chains (2)')).toBeInTheDocument();
    expect(screen.queryByTestId('transit-patchbay')).not.toBeInTheDocument();
    expect(screen.queryByTestId('chain-probe-table')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Filters$/i })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Probe All' })).toHaveAttribute('data-variant', 'secondary');
    expect(screen.getByRole('button', { name: 'Create Chain' })).toHaveAttribute('data-variant', 'primary');
    expect(container.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);

    const table = screen.getByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Protocols' })).toBeInTheDocument();
    expect(within(table).getByRole('columnheader', { name: 'Hops' })).toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Route' })).not.toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Cores' })).not.toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Egress' })).not.toBeInTheDocument();

    const row1 = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    expect(within(row1).getByTestId('chain-protocols-1')).toHaveTextContent('xhttp');
    const hops1 = within(row1).getByTestId('chain-hops-1');
    expect(hops1).toHaveTextContent(/^2$/);
    expect(hops1).toHaveAttribute('aria-label', '2 — Route: edge-eu-01 → core-de-02 → gw-egress-01');

    const row2 = within(table).getByText('apac-backup').closest('tr')!;
    expect(within(row2).getByTestId('chain-hops-2')).toHaveTextContent(/^1$/);
    expect(within(row2).getByTestId('chain-hops-2')).toHaveAttribute('aria-label', '1 — Route: core-de-02');

    // Click desktop row -> opens read-only ChainDetailDrawer, then Edit Chain navigates to /chains/1
    fireEvent.click(row1);
    expect(await screen.findByTestId('chain-detail-drawer')).toBeInTheDocument();
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains');
    fireEvent.click(screen.getByTestId('chain-detail-edit-button'));
    expect(await screen.findByTestId('chain-detail-route')).toBeInTheDocument();
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/1');
  });

  it('opens read-only card on mobile card tap and keyboard Enter, transitions to editor, and opens /chains/new from Create Chain button', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const restoreMedia = mockMatchMedia(true);
    let view1: ReturnType<typeof renderChainsPage>;
    try {
      view1 = renderChainsPage('/chains');
      await screen.findByText('Configured Chains (2)');
      fireEvent.click(screen.getByTestId('chain-mobile-card-2'));
      expect(await screen.findByTestId('chain-detail-drawer')).toBeInTheDocument();
      fireEvent.click(screen.getByTestId('chain-detail-edit-button'));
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
    expect(await screen.findByTestId('chain-detail-drawer')).toBeInTheDocument();
    fireEvent.click(screen.getByTestId('chain-detail-edit-button'));
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/2');
    view2.unmount();

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');
    fireEvent.click(screen.getByRole('button', { name: 'Create Chain' }));
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/new');
  });

  it('supports inline status filter, route/protocol search, and empty state', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const firstView = renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Disabled (1)' }));
    const table = screen.getByRole('table');
    expect(within(table).queryByText('eu-xhttp-relay')).not.toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'All (2)' }));
    expect(within(table).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();

    // Search by route node name
    fireEvent.change(screen.getByLabelText('Filter chains'), { target: { value: 'edge-eu-01' } });
    expect(within(table).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(table).queryByText('apac-backup')).not.toBeInTheDocument();

    // Search by protocol
    fireEvent.change(screen.getByLabelText('Filter chains'), { target: { value: 'xhttp' } });
    expect(within(table).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Filter chains'), { target: { value: 'no-match-chain' } });
    fireEvent.click(await screen.findByRole('button', { name: 'Clear Filters' }));
    expect(within(screen.getByRole('table')).getByText('eu-xhttp-relay')).toBeInTheDocument();
    firstView.unmount();

    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    renderChainsPage('/chains');
    expect(await screen.findByText('No routing chains configured')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Probe All' })).toBeDisabled();
  });

  it('renders persisted Last Probe states directly from ChainDTO across ok, degraded, failed, and idle', async () => {
    const persistedChains: Schemas['ChainDTO'][] = [
      {
        ...SAMPLE_CHAINS[0]!,
        id: 1,
        name: 'persisted-ok',
        last_probe_ok: true,
        last_probe_status: 'ok',
        last_probe_rtt_ms: 31,
        last_probe_error: '',
        last_probe_at: '2026-12-02T14:58:00Z',
      },
      {
        ...SAMPLE_CHAINS[1]!,
        id: 2,
        name: 'persisted-degraded',
        enabled: true,
        last_probe_ok: true,
        last_probe_status: 'degraded',
        last_probe_rtt_ms: 88,
        last_probe_error: 'fallback transit used',
        last_probe_at: '2026-12-02T14:55:00Z',
      },
      {
        ...SAMPLE_CHAINS[1]!,
        id: 3,
        name: 'persisted-fail',
        enabled: true,
        last_probe_ok: false,
        last_probe_status: 'failed',
        last_probe_rtt_ms: 0,
        last_probe_error: 'hop 1: handshake timeout',
        last_probe_at: '2026-12-02T14:50:00Z',
      },
      {
        ...SAMPLE_CHAINS[1]!,
        id: 4,
        name: 'persisted-idle',
        enabled: false,
        last_probe_ok: null,
        last_probe_status: '',
        last_probe_rtt_ms: 0,
        last_probe_error: '',
        last_probe_at: null,
      },
    ];
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: persistedChains });

    renderChainsPage('/chains');
    expect(await screen.findByText('Configured Chains (4)')).toBeInTheDocument();

    const table = screen.getByRole('table');
    const okCell = within(table).getByTestId('chain-last-probe-1');
    expect(okCell).toHaveAttribute('data-probe-status', 'ok');
    expect(okCell).toHaveTextContent('31 ms ✓');

    const degradedCell = within(table).getByTestId('chain-last-probe-2');
    expect(degradedCell).toHaveAttribute('data-probe-status', 'degraded');
    expect(degradedCell).toHaveTextContent('88 ms ⚠');

    const failCell = within(table).getByTestId('chain-last-probe-3');
    expect(failCell).toHaveAttribute('data-probe-status', 'fail');
    expect(failCell).toHaveTextContent('Failed ✗');

    // Clicking the Last Probe trigger & clicking inside its popover must NOT trigger row navigation.
    const user = createUser();
    await user.click(within(failCell).getByRole('button'));
    const failPopover = await screen.findByTestId('chain-last-probe-popover-3');
    expect(failPopover).toHaveTextContent('hop 1: handshake timeout');
    await user.click(failPopover);
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains');

    const idleCell = within(table).getByTestId('chain-last-probe-4');
    expect(idleCell).toHaveAttribute('data-probe-status', 'idle');
    expect(idleCell).toHaveTextContent('Not Probed');
  });

  it('collapses 3+ chain protocols into +N overflow pill with HoverPopover showing all protocols', async () => {
    const user = createUser();
    const singboxNode: Schemas['NodeDTO'] = {
      ...SAMPLE_NODES[1]!,
      id: 20,
      name: 'relay-sb',
      core_type: 'singbox',
      client_inbounds: [
        {
          tag: 'hy2-443',
          is_default: true,
          enabled: true,
          protocol: 'hysteria2',
          network: 'udp',
          transport: 'hysteria2',
          security_mode: 'tls',
          listen_port: 443,
          listen_scope: 'public',
          published_port: 443,
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-hy2-443',
        },
      ],
    };
    const socksGw: Schemas['GatewayDTO'] = {
      ...SAMPLE_GATEWAYS[0]!,
      id: 21,
      name: 'gw-socks',
      protocol: 'socks',
      summary: { host: '203.0.113.80', port: 1080, protocol: 'socks', transport: 'tcp', security: 'none' },
    };
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [...SAMPLE_NODES, singboxNode] });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, socksGw] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({
      items: [
        {
          ...SAMPLE_CHAINS[0]!,
          id: 9,
          name: 'multi-proto-3',
          client_inbound_tag: 'hy2-443',
          egress_mode: 'gateway',
          gateway_id: socksGw.id,
          hops: [
            {
              id: 91,
              hop_order: 0,
              kind: 'node',
              node_id: singboxNode.id,
              node_name: singboxNode.name,
              gateway_id: null,
              gateway_name: '',
              transit_family: 'ipv4',
              transit_inbound_tag: '',
              fallback_transit_inbound_tag: '',
              transit_uuid: '',
            },
            {
              id: 92,
              hop_order: 1,
              kind: 'node',
              node_id: SAMPLE_NODES[1]!.id,
              node_name: SAMPLE_NODES[1]!.name,
              gateway_id: null,
              gateway_name: '',
              transit_family: 'ipv4',
              transit_inbound_tag: '',
              fallback_transit_inbound_tag: '',
              transit_uuid: 'uuid-92',
            },
          ],
        },
      ],
    });

    renderChainsPage('/chains');
    expect(await screen.findByText('Configured Chains (1)')).toBeInTheDocument();

    const cell = screen.getByTestId('chain-protocols-9');
    expect(cell).toHaveTextContent('hysteria2');
    expect(cell).toHaveTextContent('xhttp');
    const overflowBtn = within(cell).getByTestId('chain-protocols-overflow-9');
    expect(overflowBtn).toHaveTextContent('+1');

    await user.click(overflowBtn);
    const popover = await screen.findByTestId('chain-protocols-popover-9');
    expect(popover).toHaveTextContent('hysteria2');
    expect(popover).toHaveTextContent('xhttp');
    expect(popover).toHaveTextContent('socks');
  });

  it('probes all enabled chains via Probe All with live progress and updates Last Probe cells in-place', async () => {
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

    expect(await screen.findByRole('button', { name: 'Probing 1/2…' })).toBeInTheDocument();
    expect(within(row1).getByTestId('chain-last-probe-1')).toHaveTextContent('Probing…');
    expect(within(row3).getByTestId('chain-last-probe-3')).toHaveTextContent('Probing…');
    expect(within(row2).getByTestId('chain-last-probe-2')).toHaveTextContent('Not Probed');

    resolveChain1?.({
      chain_id: 1,
      ok: true,
      status: 'ok',
      probed_at: '2026-12-02T14:58:00Z',
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 42, egress_ip: '203.0.113.77' },
    });

    await waitFor(() => {
      expect(within(row1).getByTestId('chain-last-probe-1')).toHaveTextContent('42 ms ✓');
    });
    expect(screen.getByRole('button', { name: 'Probing 2/2…' })).toBeInTheDocument();

    resolveChain3?.({
      chain_id: 3,
      ok: false,
      status: 'failed',
      probed_at: '2026-12-02T14:58:05Z',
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
      expect(within(row3).getByTestId('chain-last-probe-3')).toHaveTextContent('Failed ✗');
    });
    expect(within(row3).getByTestId('chain-last-probe-3')).toHaveAttribute('data-probe-status', 'fail');
    const user = createUser();
    await user.click(within(within(row3).getByTestId('chain-last-probe-3')).getByRole('button'));
    expect(await screen.findByTestId('chain-last-probe-popover-3')).toHaveTextContent(
      'hop 1: connection refused',
    );
    expect(await screen.findByRole('button', { name: 'Probe All' })).toBeEnabled();

    expect(probeSpy).toHaveBeenCalledTimes(2);
    expect(probeSpy).toHaveBeenCalledWith(1, undefined);
    expect(probeSpy).toHaveBeenCalledWith(3, undefined);
    expect(probeSpy).not.toHaveBeenCalledWith(2, expect.anything());
  });

  it('supports direct inline Probe and Delete -> ConfirmDialog without row navigation, while clicking row opens canvas', async () => {
    const user = createUser();
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    const probeSpy = vi.spyOn(chainsApi, 'probe').mockResolvedValue({
      chain_id: 1,
      ok: true,
      status: 'ok',
      probed_at: '2026-12-02T14:58:00Z',
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 18, egress_ip: '203.0.113.77' },
    });
    const removeSpy = vi.spyOn(chainsApi, 'remove').mockResolvedValue({ ok: true });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    const table = screen.getByRole('table');
    const row = within(table).getByText('eu-xhttp-relay').closest('tr')!;

    expect(within(row).queryByRole('button', { name: /More actions/i })).not.toBeInTheDocument();
    expect(within(row).getByRole('button', { name: 'Edit chain' })).toBeInTheDocument();

    await user.click(within(row).getByRole('button', { name: 'Probe' }));
    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith(1, undefined);
    });
    expect(within(table).getByTestId('chain-last-probe-1')).toHaveTextContent('18 ms ✓');
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains');

    await user.click(within(row).getByRole('button', { name: 'Delete' }));
    const alertDialog = await screen.findByRole('alertdialog');
    expect(within(alertDialog).getByText(/unlinks it from 1 bound subscription\./i)).toBeInTheDocument();
    fireEvent.click(within(alertDialog).getByRole('button', { name: 'Delete Chain' }));
    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });

    await user.click(within(row).getByText('eu-xhttp-relay'));
    expect(await screen.findByTestId('chain-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('chain-detail-edit-button'));
    expect(await screen.findByTestId('chain-detail-route')).toBeInTheDocument();
    expect(screen.getByTestId('current-pathname')).toHaveTextContent('/chains/1');
  });

  it('localizes Route blackhole pill, column headers, and fallback probe errors in RU mode (desktop + mobile)', async () => {
    const user = createUser();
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
    expect(within(table).getByRole('columnheader', { name: 'Протоколы' })).toBeInTheDocument();
    expect(within(table).getByRole('columnheader', { name: 'Хопы' })).toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Маршрут' })).not.toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Ядра' })).not.toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Выход' })).not.toBeInTheDocument();

    expect(within(table).getByTestId('chain-hops-1')).toHaveTextContent(/^2$/);
    expect(within(table).getByTestId('chain-hops-1')).toHaveAttribute(
      'aria-label',
      '2 — Маршрут: edge-eu-01 → core-de-02 → gw-egress-01',
    );
    expect(within(table).getByTestId('chain-hops-3')).toHaveAttribute(
      'aria-label',
      '1 — Маршрут: core-de-02 → Блокировка',
    );

    // Localized egress search still matches blackhole/direct in RU
    fireEvent.change(screen.getByLabelText('Поиск цепочек'), { target: { value: 'Блокировка' } });
    expect(within(table).getByText('drop-blackhole')).toBeInTheDocument();
    expect(within(table).queryByText('eu-xhttp-relay')).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Поиск цепочек'), { target: { value: '' } });

    const row = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Проверить' }));
    expect(await screen.findByText('Не удалось выполнить проверку цепочки.')).toBeInTheDocument();
    ruDesktop.unmount();

    const restoreMedia = mockMatchMedia(true);
    try {
      renderChainsPage('/chains', 'ru');
      await screen.findByText('Настроенные цепочки (3)');
      const card1 = screen.getByTestId('chain-mobile-card-1');
      expect(card1).not.toHaveTextContent('edge-eu-01 → core-de-02');
      expect(within(card1).getByTestId('chain-hops-1')).toHaveTextContent(/^2$/);
      expect(within(card1).getByTestId('chain-hops-1')).toHaveAttribute(
        'aria-label',
        '2 — Маршрут: edge-eu-01 → core-de-02 → gw-egress-01',
      );
      const card3 = screen.getByTestId('chain-mobile-card-3');
      await user.click(within(card3).getByTestId('chain-hops-3'));
      expect(await screen.findByTestId('chain-hops-popover-3')).toHaveTextContent('Блокировка');
      expect(screen.getByTestId('chain-mobile-card-2')).toHaveTextContent('Хопы:1');
    } finally {
      restoreMedia();
    }
  });

  it('keeps all non-action columns consistently left-aligned without text-center', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');
    const table = screen.getByRole('table');
    const headers = within(table).getAllByRole('columnheader');
    for (const th of headers.slice(0, -1)) {
      expect(th.className).not.toContain('text-center');
      expect(th.className).not.toContain('text-right');
    }
    expect(headers.at(-1)?.className).toContain('text-right');

    const firstRowCells = within(within(table).getAllByRole('row')[1]!).getAllByRole('cell');
    for (const td of firstRowCells.slice(0, -1)) {
      expect(td.className).not.toContain('text-center');
      expect(td.className).not.toContain('text-right');
    }
    expect(firstRowCells.at(-1)?.className).toContain('text-right');
  });
});
