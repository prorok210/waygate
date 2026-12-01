import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../../api/client';
import { chainsApi, gatewaysApi, nodesApi, subscriptionsApi } from '../../../api/queries';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { ChainsPage } from '../ChainsPage';

const sampleNodes: NodeDTO[] = [
  {
    id: 1,
    name: 'edge-eu-01',
    agent_addr: '10.250.0.1:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: { default_listen_port: 443, sni_routing_mode: 'auto' },
    core_type: 'haproxy',
    cover_tls_port: 9443,
    created_at: '2026-01-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'edge-eu-01',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h1',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'edge.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    publish_ipv6: false,
    reality_dest: '',
    reality_mode: 'self_steal',
    reality_public_key: '',
    reality_short_id: '',
    reality_sni: '',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: '10.250.0.1',
  },
  {
    id: 2,
    name: 'core-de-02',
    agent_addr: '10.250.0.2:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'xray',
    cover_tls_port: 9443,
    created_at: '2026-01-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'core-de-02',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h2',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'core.example.com',
    public_ipv4: '198.51.100.20',
    public_ipv6: '2001:db8::2',
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'pub',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'core.example.com',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: '10.250.0.2',
  },
];

const sampleGateways: GatewayDTO[] = [
  {
    id: 10,
    name: 'gw-egress-01',
    protocol: 'vless',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_probe_at: null,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    summary: { host: '203.0.113.77', port: 443, protocol: 'vless' },
  },
];

const sampleChains: ChainDTO[] = [
  {
    id: 1,
    name: 'eu-xhttp-relay',
    label: 'EU Relay',
    entry_port: 443,
    egress_mode: 'gateway',
    gateway_id: 10,
    enabled: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    hops: [
      {
        id: 1,
        hop_order: 0,
        kind: 'node',
        node_id: 1,
        node_name: 'edge-eu-01',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'ipv4',
        transit_uuid: '',
      },
      {
        id: 2,
        hop_order: 1,
        kind: 'node',
        node_id: 2,
        node_name: 'core-de-02',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'wg0',
        transit_uuid: 'uuid-hop-1',
      },
    ],
  },
  {
    id: 2,
    name: 'apac-backup',
    label: 'APAC Standby',
    entry_port: 8444,
    egress_mode: 'direct',
    gateway_id: null,
    enabled: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    hops: [
      {
        id: 3,
        hop_order: 0,
        kind: 'node',
        node_id: 2,
        node_name: 'core-de-02',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'ipv4',
        transit_uuid: '',
      },
    ],
  },
];

function renderChainsPage(initialEntry = '/chains') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MemoryRouter initialEntries={[initialEntry]}>
          <Routes>
            <Route path="/chains" element={<ChainsPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe('ChainsPage (S06) & CreateChainModal (S06b)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: sampleNodes });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: sampleGateways });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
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

  it('renders inventory, filters by status & search, and updates selected topology on row click', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });

    renderChainsPage('/chains');

    expect(await screen.findByText('Configured Chains (2)')).toBeInTheDocument();
    expect(screen.getByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();

    // Filter to Disabled
    fireEvent.click(screen.getByRole('button', { name: 'Disabled (1)' }));
    expect(screen.queryAllByText('eu-xhttp-relay')).toHaveLength(0);
    expect(screen.getAllByText('apac-backup').length).toBeGreaterThan(0);

    // Reset filter & select second chain row
    fireEvent.click(screen.getByRole('button', { name: 'All (2)' }));
    const table = screen.getByRole('table');
    const apacCell = within(table).getByText('apac-backup');
    fireEvent.click(apacCell);

    expect(await screen.findByText('Selected Chain Topology · apac-backup')).toBeInTheDocument();
  });

  it('shows warning banner for unknown ?chain=:id and empty state when 0 chains exist', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });

    renderChainsPage('/chains?chain=999');
    expect(await screen.findByText('Chain #999 was not found in the cluster inventory.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Select First Chain' }));
    expect(await screen.findByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();

    // Now test empty state
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    renderChainsPage('/chains');
    expect(await screen.findByText('No routing chains configured')).toBeInTheDocument();
  });

  it('shows unknown-chain warning for /chains?chain=999999 even when 0 chains exist without flashing while pending', async () => {
    let resolveList: ((value: { items: ChainDTO[] }) => void) | undefined;
    vi.spyOn(chainsApi, 'list').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveList = resolve;
        }),
    );

    renderChainsPage('/chains?chain=999999');

    // Must not flash warning while initial chains query is pending
    expect(
      screen.queryByText('Chain #999999 was not found in the cluster inventory.'),
    ).not.toBeInTheDocument();

    resolveList?.({ items: [] });

    expect(
      await screen.findByText('Chain #999999 was not found in the cluster inventory.'),
    ).toBeInTheDocument();
    expect(screen.getByText('No routing chains configured')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Select First Chain' })).not.toBeInTheDocument();
  });

  it('triggers POST /chains/{id}/probe and populates Patchbay pills and ChainProbeTable', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });
    const probeResult: ChainProbeResultDTO = {
      chain_id: 1,
      ok: true,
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
          rtt_ms: 7,
          skipped: true,
        },
      ],
      gateway_probe: {
        ok: true,
        rtt_ms: 31,
        egress_ip: '203.0.113.77',
      },
    };
    const probeSpy = vi.spyOn(chainsApi, 'probe').mockResolvedValue(probeResult);

    renderChainsPage('/chains');
    await screen.findByText('Selected Chain Topology · eu-xhttp-relay');

    const urlInput = screen.getByLabelText('Probe URL override');
    fireEvent.change(urlInput, { target: { value: 'https://probe.example.com/check' } });

    const probeButtons = screen.getAllByRole('button', { name: 'Probe Selected' });
    fireEvent.click(probeButtons[probeButtons.length - 1]!);

    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith(1, {
        probe_url: 'https://probe.example.com/check',
      });
    });

    expect(await screen.findByText('wg0 · 7 ms ✓')).toBeInTheDocument();
    expect(screen.getByText('Total Probe RTT: 31 ms · Egress IP: 203.0.113.77')).toBeInTheDocument();
  });

  it('opens S06b CreateChainModal, preserves draft on 502 reconcile_failed rollback, and submits on 201', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });
    const createSpy = vi
      .spyOn(chainsApi, 'create')
      .mockRejectedValueOnce(
        new ApiError({
          status: 502,
          code: 'reconcile_failed',
          error: 'cluster reconcile failed',
        }),
      )
      .mockResolvedValueOnce({
        id: 3,
        name: 'new-direct-chain',
        label: 'New Direct',
        entry_port: 0,
        egress_mode: 'direct',
        gateway_id: null,
        enabled: true,
        hops: [
          {
            id: 10,
            hop_order: 0,
            kind: 'node',
            node_id: 2,
            node_name: 'core-de-02',
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_uuid: '',
          },
        ],
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    fireEvent.click(screen.getByRole('button', { name: 'Create Chain' }));
    const dialog = await screen.findByRole('dialog');

    const nameInput = within(dialog).getByLabelText(/Chain Name/i);
    fireEvent.change(nameInput, { target: { value: 'new-direct-chain' } });

    const labelInput = within(dialog).getByLabelText(/Display Label/i);
    fireEvent.change(labelInput, { target: { value: 'New Direct' } });

    const submitBtn = within(dialog).getByRole('button', { name: 'Create & Reconcile' });
    fireEvent.click(submitBtn);

    // 502 reconcile_failed keeps modal open, confirms rollback, and preserves draft
    expect(await within(dialog).findByText('cluster reconcile failed')).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Rollback confirmed: database changes were reverted/i),
    ).toBeInTheDocument();
    expect(nameInput).toHaveValue('new-direct-chain');

    // Retry succeeds
    fireEvent.click(submitBtn);
    await waitFor(() => {
      expect(createSpy).toHaveBeenCalledTimes(2);
    });
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('supports Edit modal dirty guard and Delete ConfirmDialog with 502 handling', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });
    const removeSpy = vi.spyOn(chainsApi, 'remove').mockResolvedValue({ ok: true });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    const table = screen.getByRole('table');
    const editButtons = within(table).getAllByRole('button', { name: 'Edit' });
    fireEvent.click(editButtons[0]!);

    const dialog = await screen.findByRole('dialog');
    const labelInput = within(dialog).getByLabelText(/Display Label/i);
    fireEvent.change(labelInput, { target: { value: 'Edited Label' } });

    fireEvent.click(within(dialog).getByRole('button', { name: 'Close chain composer' }));
    expect(
      await within(dialog).findByText('You have unsaved chain changes. Discard them?'),
    ).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    // Delete confirm dialog
    const deleteButtons = within(table).getAllByRole('button', { name: 'Delete' });
    fireEvent.click(deleteButtons[0]!);

    const alertDialog = await screen.findByRole('alertdialog');
    expect(within(alertDialog).getByText(/unlink it from 1 bound subscriptions/i)).toBeInTheDocument();
    fireEvent.click(within(alertDialog).getByRole('button', { name: 'Delete Chain' }));

    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });
  });

  it('leaves Hop 1 unassigned and disables ineligible HAProxy option when adding a hop after an Xray hop', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');

    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const dialog = await screen.findByRole('dialog');

    const hop0Select = within(dialog).getByLabelText('Managed Node') as HTMLSelectElement;
    expect(hop0Select).toHaveValue('2'); // core-de-02 (xray)

    fireEvent.click(within(dialog).getByRole('button', { name: 'Add Hop' }));

    const hop1Select = dialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(hop1Select).not.toBeNull();
    // Must not auto-select ineligible HAProxy node (id=1)
    expect(hop1Select).toHaveValue('');

    const haproxyOpt = hop1Select.querySelector('option[value="1"]') as HTMLOptionElement;
    expect(haproxyOpt).not.toBeNull();
    expect(haproxyOpt.disabled).toBe(true);

    // Clearing, placing HAProxy at Hop 0 and Xray at Hop 1, and reordering preserves values & disabled state
    const hop0 = dialog.querySelector('#hop-target-0') as HTMLSelectElement;
    fireEvent.change(hop0, { target: { value: '' } });
    fireEvent.change(hop1Select, { target: { value: '' } });
    fireEvent.change(hop0, { target: { value: '1' } });
    fireEvent.change(hop1Select, { target: { value: '2' } });
    expect(hop0).toHaveValue('1');
    expect(hop1Select).toHaveValue('2');
    expect((hop0.querySelector('option[value="1"]') as HTMLOptionElement).disabled).toBe(false);

    fireEvent.click(within(dialog).getByRole('button', { name: 'Move Hop 0 down' }));
    const reorderedHop0 = dialog.querySelector('#hop-target-0') as HTMLSelectElement;
    const reorderedHop1 = dialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(reorderedHop0).toHaveValue('2');
    expect(reorderedHop1).toHaveValue('1');
    expect((reorderedHop1.querySelector('option[value="1"]') as HTMLOptionElement).disabled).toBe(true);

    fireEvent.click(within(dialog).getByRole('button', { name: 'Move Hop 1 up' }));
    const restoredHop0 = dialog.querySelector('#hop-target-0') as HTMLSelectElement;
    const restoredHop1 = dialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(restoredHop0).toHaveValue('1');
    expect(restoredHop1).toHaveValue('2');
    expect((restoredHop0.querySelector('option[value="1"]') as HTMLOptionElement).disabled).toBe(false);
  });

  it('initializes Hop 0 unassigned in HAProxy-only cluster and leaves target unassigned when switching kind with no eligible options', async () => {
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [sampleNodes[0]!] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    const firstView = renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');

    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const dialog = await screen.findByRole('dialog');

    const haproxyOnlyHop0 = dialog.querySelector('#hop-target-0') as HTMLSelectElement;
    expect(haproxyOnlyHop0).toHaveValue('');
    const haproxyOnlyOpt = haproxyOnlyHop0.querySelector('option[value="1"]') as HTMLOptionElement;
    expect(haproxyOnlyOpt.disabled).toBe(true);
    expect(haproxyOnlyOpt.textContent).toContain('HAProxy cannot be last hop');
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeDisabled();

    firstView.unmount();

    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: sampleNodes });
    renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');
    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const activeDialog = await screen.findByRole('dialog');

    // Egress Mode = Gateway auto-selects sampleGateways[0] (id=10)
    fireEvent.click(
      within(within(activeDialog).getByRole('group', { name: 'Egress Mode' })).getByRole('button', {
        name: 'Gateway',
      }),
    );
    expect(activeDialog.querySelector('#chain-egress-gateway-select')).toHaveValue('10');

    // Add Hop 1 -> unassigned (xray id=2 used at Hop 0, haproxy id=1 disabled as last hop)
    fireEvent.click(within(activeDialog).getByRole('button', { name: 'Add Hop' }));
    const hop1Kind = activeDialog.querySelector('#hop-kind-1') as HTMLSelectElement;
    const hop1TargetBefore = activeDialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(hop1TargetBefore).toHaveValue('');

    // Switch Hop 1 to Gateway when the only gateway (id=10) is already the chain egress gateway
    fireEvent.change(hop1Kind, { target: { value: 'gateway' } });
    const hop1TargetGw = activeDialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(hop1TargetGw).toHaveValue('');
    const gwOpt = hop1TargetGw.querySelector('option[value="10"]') as HTMLOptionElement;
    expect(gwOpt.disabled).toBe(true);
    expect(gwOpt.textContent).toContain('Selected as chain egress gateway');

    // Switch Hop 1 back to Node when no eligible nodes exist (id=2 used at Hop 0, id=1 HAProxy last hop)
    fireEvent.change(hop1Kind, { target: { value: 'node' } });
    const hop1TargetNode = activeDialog.querySelector('#hop-target-1') as HTMLSelectElement;
    expect(hop1TargetNode).toHaveValue('');
    expect((hop1TargetNode.querySelector('option[value="1"]') as HTMLOptionElement).disabled).toBe(true);
    expect((hop1TargetNode.querySelector('option[value="2"]') as HTMLOptionElement).disabled).toBe(true);
  });

  it('defers Chain Name required error until blur/edit while keeping Create & Reconcile disabled', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    fireEvent.click(screen.getByRole('button', { name: 'Create Chain' }));
    const dialog = await screen.findByRole('dialog');

    const nameInput = within(dialog).getByLabelText(/Chain Name/i);
    expect(nameInput).not.toHaveAttribute('aria-invalid', 'true');
    expect(dialog.querySelector('#chain-name-input-error')).not.toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeDisabled();

    fireEvent.blur(nameInput);
    expect(nameInput).toHaveAttribute('aria-invalid', 'true');
    expect(dialog.querySelector('#chain-name-input-error')).toHaveTextContent('Chain name is required.');
  });

  it('tracks independent loading states when probing multiple chains concurrently (M-03a)', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });

    let resolveChain1: ((value: ChainProbeResultDTO) => void) | undefined;
    let resolveChain2: ((value: ChainProbeResultDTO) => void) | undefined;

    vi.spyOn(chainsApi, 'probe').mockImplementation((chainId: number) => {
      if (chainId === 1) {
        return new Promise((resolve) => {
          resolveChain1 = resolve;
        });
      }
      return new Promise((resolve) => {
        resolveChain2 = resolve;
      });
    });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    const table = screen.getByRole('table');
    const row1 = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    const row2 = within(table).getByText('apac-backup').closest('tr')!;

    const row1ProbeBtn = within(row1).getByRole('button', { name: 'Probe' });
    const row2ProbeBtn = within(row2).getByRole('button', { name: 'Probe' });

    fireEvent.click(row1ProbeBtn);
    fireEvent.click(row2ProbeBtn);

    expect(row1ProbeBtn).toBeDisabled();
    expect(row2ProbeBtn).toBeDisabled();

    // Settle Chain 1 first; Chain 2 must remain in loading/disabled state
    resolveChain1?.({
      chain_id: 1,
      ok: true,
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 12, egress_ip: '203.0.113.77' },
    });

    await waitFor(() => {
      expect(row1ProbeBtn).toBeEnabled();
    });
    expect(row2ProbeBtn).toBeDisabled();
    expect(within(row1).getByText('12 ms ✓')).toBeInTheDocument();

    // Now settle Chain 2
    resolveChain2?.({
      chain_id: 2,
      ok: true,
      hops: [],
    });

    await waitFor(() => {
      expect(row2ProbeBtn).toBeEnabled();
    });
  });

  it('rejects 1e3 and empty Entry Port in CreateChainModal without truncating to 1 or defaulting to 0', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    fireEvent.click(screen.getByRole('button', { name: 'Create Chain' }));
    const dialog = await screen.findByRole('dialog');

    fireEvent.change(within(dialog).getByLabelText(/Chain Name/i), {
      target: { value: 'strict-port-chain' },
    });

    const entryPortInput = within(dialog).getByLabelText(/Entry Port/i);
    fireEvent.change(entryPortInput, { target: { value: '1e3' } });
    expect(entryPortInput).toHaveValue('1e3');
    expect(
      within(dialog).getByText('Entry port must be a whole integer between 0 (auto) and 65535.'),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeDisabled();

    fireEvent.change(entryPortInput, { target: { value: '' } });
    expect(entryPortInput).toHaveValue('');
    expect(
      within(dialog).getByText('Entry port must be a whole integer between 0 (auto) and 65535.'),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeDisabled();

    fireEvent.change(entryPortInput, { target: { value: '2443' } });
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeEnabled();
  });
});
