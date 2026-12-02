import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { ChainDTO, ChainProbeResultDTO } from '@/api/types';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { ChainsPage } from '@/pages/ChainsPage';
import { getRadixSelectOptions, renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { chainsApi } from '../api/chains.queries';
import { SAMPLE_CHAINS, SAMPLE_GATEWAYS, SAMPLE_NODES, makeGateway, makeNode } from './fixtures';

const FORBIDDEN_DEV_JARGON_RE =
  /POST \/api\/v1\/chains|PATCH \/api\/v1\/chains|TerminatingHopIdx|\[TERM\]|FAIL-CLOSED GRAPH VERIFIED|Reverse-topological|egress-first|\bL4\b/i;

function renderChainsPage(initialEntry = '/chains') {
  return renderWithProviders(
    <Routes>
      <Route path="/chains" element={<ChainsPage />} />
    </Routes>,
    { initialEntries: [initialEntry] },
  );
}

describe('ChainsPage & CreateChainDialog', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: SAMPLE_NODES });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: SAMPLE_GATEWAYS });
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

  it('renders a single Secondary Probe Chain CTA in Selected Chain Topology and supports probe-free row selection via click, keyboard Enter/Space, and mobile tap', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    const probeSpy = vi.spyOn(chainsApi, 'probe');

    const { container } = renderChainsPage('/chains');

    expect(await screen.findByText('Configured Chains (2)')).toBeInTheDocument();
    expect(screen.getByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();
    expect(screen.getByTestId('chain-selected-badge-1')).toHaveTextContent('Selected');

    // Exactly ONE Probe button on the entire page, Secondary variant inside Selected Chain Topology
    const allProbeButtons = screen.getAllByRole('button', { name: /Probe/i });
    expect(allProbeButtons).toHaveLength(1);
    const probeBtn = allProbeButtons[0]!;
    expect(probeBtn).toHaveTextContent('Probe Chain');
    expect(probeBtn).toHaveAttribute('data-variant', 'secondary');
    expect(within(screen.getByTestId('transit-patchbay')).getByRole('button', { name: 'Probe Chain' })).toBe(
      probeBtn,
    );

    // Filter to Disabled
    fireEvent.click(screen.getByRole('button', { name: 'Disabled (1)' }));
    const table = screen.getByRole('table');
    expect(within(table).queryByText('eu-xhttp-relay')).not.toBeInTheDocument();
    expect(within(table).getByText('apac-backup')).toBeInTheDocument();

    // Reset filter & select second chain by desktop row click
    fireEvent.click(screen.getByRole('button', { name: 'All (2)' }));
    const row1 = within(table).getByText('eu-xhttp-relay').closest('tr')!;
    const row2 = within(table).getByText('apac-backup').closest('tr')!;
    fireEvent.click(row2);
    expect(await screen.findByText('Selected Chain Topology · apac-backup')).toBeInTheDocument();
    expect(screen.getByTestId('chain-selected-badge-2')).toHaveTextContent('Selected');

    // Select first chain via keyboard Enter on row
    fireEvent.keyDown(row1, { key: 'Enter' });
    expect(await screen.findByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();

    // Select second chain via keyboard Space on row
    fireEvent.keyDown(row2, { key: ' ' });
    expect(await screen.findByText('Selected Chain Topology · apac-backup')).toBeInTheDocument();

    // Select first chain via mobile summary card tap
    fireEvent.click(screen.getByTestId('chain-mobile-card-1'));
    expect(await screen.findByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();

    // Selecting chains never fires a probe
    expect(probeSpy).not.toHaveBeenCalled();

    // Zero developer jargon anywhere on ChainsPage
    expect(container.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);
  });

  it('shows warning banner for unknown ?chain=:id and empty state when 0 chains exist', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

    const firstView = renderChainsPage('/chains?chain=999');
    expect(await screen.findByText('Chain #999 was not found in the cluster inventory.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Select First Chain' }));
    expect(await screen.findByText('Selected Chain Topology · eu-xhttp-relay')).toBeInTheDocument();
    firstView.unmount();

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

  it('triggers POST /chains/{id}/probe via single Probe Chain button and populates Patchbay pills, inline bar, and ChainProbeTable', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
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

    fireEvent.click(screen.getByRole('button', { name: 'Probe Chain' }));

    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith(1, {
        probe_url: 'https://probe.example.com/check',
      });
    });

    expect(await screen.findByText('wg0 · 7 ms ✓')).toBeInTheDocument();
    expect(screen.getByText('All hops reachable')).toBeInTheDocument();
    expect(screen.getByText('Total Probe RTT: 31 ms · Egress IP: 203.0.113.77')).toBeInTheDocument();
    // Skipped (Relay) row shows em-dash RTT in table
    expect(screen.getByTestId('probe-row-rtt-hop-edge-0')).toHaveTextContent('—');

    // Clear probe via inline bar
    fireEvent.click(screen.getByRole('button', { name: 'Clear probe results for eu-xhttp-relay' }));
    expect(screen.getByText('No probe run recorded for this chain yet')).toBeInTheDocument();
  });

  it('tracks independent concurrent probes when switching selected chain mid-probe', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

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

    // Start probe on Chain 1
    fireEvent.click(screen.getByRole('button', { name: 'Probe Chain' }));
    expect(within(row1).getByText('Probing…')).toBeInTheDocument();

    // Switch selection to Chain 2 and start its probe concurrently
    fireEvent.click(row2);
    await screen.findByText('Selected Chain Topology · apac-backup');
    fireEvent.click(screen.getByRole('button', { name: 'Probe Chain' }));
    expect(within(row2).getByText('Probing…')).toBeInTheDocument();

    // Resolve Chain 1 first; Chain 2 stays probing
    resolveChain1?.({
      chain_id: 1,
      ok: true,
      hops: [],
      gateway_probe: { ok: true, rtt_ms: 12, egress_ip: '203.0.113.77' },
    });

    await waitFor(() => {
      expect(within(row1).getByText('12 ms ✓')).toBeInTheDocument();
    });
    expect(within(row2).getByText('Probing…')).toBeInTheDocument();

    // Resolve Chain 2
    resolveChain2?.({
      chain_id: 2,
      ok: true,
      hops: [],
    });

    await waitFor(() => {
      expect(within(row2).getByText('0 ms ✓')).toBeInTheDocument();
    });
  });

  it('opens CreateChainDialog without dev jargon, preserves draft on 502 rollback, and submits on 201', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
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
    expect(dialog.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);

    const nameInput = within(dialog).getByLabelText(/Chain Name/i);
    fireEvent.change(nameInput, { target: { value: 'new-direct-chain' } });

    const labelInput = within(dialog).getByLabelText(/Display Label/i);
    fireEvent.change(labelInput, { target: { value: 'New Direct' } });

    const submitBtn = within(dialog).getByRole('button', { name: 'Create & Reconcile' });
    fireEvent.click(submitBtn);

    expect(await within(dialog).findByText('cluster reconcile failed')).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Rollback confirmed: database changes were reverted/i),
    ).toBeInTheDocument();
    expect(nameInput).toHaveValue('new-direct-chain');

    fireEvent.click(submitBtn);
    await waitFor(() => {
      expect(createSpy).toHaveBeenCalledTimes(2);
    });
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('supports Edit dialog dirty guard and overflow DropdownMenu Delete -> ConfirmDialog', async () => {
    const user = userEvent.setup();
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    const removeSpy = vi.spyOn(chainsApi, 'remove').mockResolvedValue({ ok: true });

    renderChainsPage('/chains');
    await screen.findByText('Configured Chains (2)');

    const table = screen.getByRole('table');
    // Delete must not sit exposed directly in the row; it lives inside overflow menu
    expect(within(table).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();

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

    // Open row overflow menu and click Delete
    const moreBtn = within(table).getByRole('button', { name: 'More actions for eu-xhttp-relay' });
    await user.click(moreBtn);
    const deleteMenuItem = await screen.findByRole('menuitem', { name: 'Delete' });
    await user.click(deleteMenuItem);

    const alertDialog = await screen.findByRole('alertdialog');
    expect(within(alertDialog).getByText(/unlinks it from 1 bound subscriptions/i)).toBeInTheDocument();
    fireEvent.click(within(alertDialog).getByRole('button', { name: 'Delete Chain' }));

    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });
  });

  it('supports ChainPuzzleBuilder catalog search/insert, drag-reorder, and keyboard Arrow reorder', async () => {
    const user = userEvent.setup();
    const extraXray = makeNode({ id: 3, name: 'exit-nl-03', core_type: 'xray' });
    const extraGw = makeGateway({ id: 11, name: 'gw-transit-02', protocol: 'trojan' });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [...SAMPLE_NODES, extraXray] });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, extraGw] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');

    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const dialog = await screen.findByRole('dialog');

    // Hop 0 starts on core-de-02 (id=2). Search Resource Catalog and click exit-nl-03 to insert Hop 1.
    const catalogSearch = within(dialog).getByLabelText('Search resource catalog');
    fireEvent.change(catalogSearch, { target: { value: 'exit-nl' } });
    fireEvent.click(within(dialog).getByTestId('catalog-node-3'));

    expect(dialog.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(dialog.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // Drag-reorder Hop 0 onto Hop 1
    const row0 = within(dialog).getByTestId('hop-builder-row-0');
    const row1 = within(dialog).getByTestId('hop-builder-row-1');
    const dataStore: Record<string, string> = {};
    const dataTransfer = {
      effectAllowed: 'move',
      setData: (k: string, v: string) => {
        dataStore[k] = v;
      },
      getData: (k: string) => dataStore[k] ?? '',
    };

    fireEvent.dragStart(row0, { dataTransfer });
    fireEvent.dragOver(row1, { dataTransfer });
    fireEvent.drop(row1, { dataTransfer });
    fireEvent.dragEnd(row0);

    expect(dialog.querySelector('#hop-target-0')).toHaveAttribute('data-value', '3');
    expect(dialog.querySelector('#hop-target-1')).toHaveAttribute('data-value', '2');

    // Keyboard ArrowDown on Hop 0 drag handle swaps back to [2, 3]
    const handle0 = within(dialog).getByRole('button', { name: 'Drag to reorder Hop 0' });
    fireEvent.keyDown(handle0, { key: 'ArrowDown' });
    expect(dialog.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(dialog.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // Switch catalog tab to Gateways and insert gw-transit-02
    fireEvent.change(catalogSearch, { target: { value: '' } });
    await user.click(within(dialog).getByRole('tab', { name: /Gateways/i }));
    fireEvent.click(await within(dialog).findByTestId('catalog-gateway-11'));
    expect(dialog.querySelector('#hop-kind-2')).toHaveAttribute('data-value', 'gateway');
    expect(dialog.querySelector('#hop-target-2')).toHaveAttribute('data-value', '11');
  });

  it('leaves Hop 1 unassigned and disables ineligible HAProxy option when adding a hop after an Xray hop', async () => {
    const user = userEvent.setup();
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');

    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const dialog = await screen.findByRole('dialog');

    const hop0Select = within(dialog).getByLabelText('Managed Node');
    expect(hop0Select).toHaveAttribute('data-value', '2');

    fireEvent.click(within(dialog).getByRole('button', { name: 'Add Hop' }));

    const hop1Select = dialog.querySelector('#hop-target-1') as HTMLElement;
    expect(hop1Select).not.toBeNull();
    expect(hop1Select).toHaveAttribute('data-value', '');

    const hop1Opts = await getRadixSelectOptions(user, hop1Select);
    const haproxyOpt = hop1Opts.find((o) => o.value === '1');
    expect(haproxyOpt).toBeDefined();
    expect(haproxyOpt?.disabled).toBe(true);

    const hop0 = dialog.querySelector('#hop-target-0') as HTMLElement;
    await selectRadixOption(user, hop0, '');
    await selectRadixOption(user, hop1Select, '');
    await selectRadixOption(user, hop0, '1');
    await selectRadixOption(user, hop1Select, '2');
    expect(hop0).toHaveAttribute('data-value', '1');
    expect(hop1Select).toHaveAttribute('data-value', '2');
    const hop0Opts = await getRadixSelectOptions(user, hop0);
    expect(hop0Opts.find((o) => o.value === '1')?.disabled).toBe(false);

    fireEvent.click(within(dialog).getByRole('button', { name: 'Move Hop 0 down' }));
    const reorderedHop0 = dialog.querySelector('#hop-target-0') as HTMLElement;
    const reorderedHop1 = dialog.querySelector('#hop-target-1') as HTMLElement;
    expect(reorderedHop0).toHaveAttribute('data-value', '2');
    expect(reorderedHop1).toHaveAttribute('data-value', '1');
    const reorderedHop1Opts = await getRadixSelectOptions(user, reorderedHop1);
    expect(reorderedHop1Opts.find((o) => o.value === '1')?.disabled).toBe(true);

    fireEvent.click(within(dialog).getByRole('button', { name: 'Move Hop 1 up' }));
    const restoredHop0 = dialog.querySelector('#hop-target-0') as HTMLElement;
    const restoredHop1 = dialog.querySelector('#hop-target-1') as HTMLElement;
    expect(restoredHop0).toHaveAttribute('data-value', '1');
    expect(restoredHop1).toHaveAttribute('data-value', '2');
    const restoredHop0Opts = await getRadixSelectOptions(user, restoredHop0);
    expect(restoredHop0Opts.find((o) => o.value === '1')?.disabled).toBe(false);
  });

  it('initializes Hop 0 unassigned in HAProxy-only cluster and leaves target unassigned when switching kind with no eligible options', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [SAMPLE_NODES[0]!] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    const firstView = renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');

    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const dialog = await screen.findByRole('dialog');

    const haproxyOnlyHop0 = dialog.querySelector('#hop-target-0') as HTMLElement;
    expect(haproxyOnlyHop0).toHaveAttribute('data-value', '');
    const haproxyOnlyOpts = await getRadixSelectOptions(user, haproxyOnlyHop0);
    const haproxyOnlyOpt = haproxyOnlyOpts.find((o) => o.value === '1');
    expect(haproxyOnlyOpt?.disabled).toBe(true);
    expect(haproxyOnlyOpt?.text).toContain('HAProxy cannot be last hop');
    expect(within(dialog).getByRole('button', { name: 'Create & Reconcile' })).toBeDisabled();

    firstView.unmount();

    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: SAMPLE_NODES });
    renderChainsPage('/chains');
    await screen.findByText('No routing chains configured');
    fireEvent.click(screen.getAllByRole('button', { name: 'Create Chain' })[0]!);
    const activeDialog = await screen.findByRole('dialog');

    fireEvent.click(
      within(within(activeDialog).getByRole('group', { name: 'Egress Mode' })).getByRole('button', {
        name: 'Gateway',
      }),
    );
    expect(activeDialog.querySelector('#chain-egress-gateway-select')).toHaveAttribute('data-value', '10');

    fireEvent.click(within(activeDialog).getByRole('button', { name: 'Add Hop' }));
    const hop1Kind = activeDialog.querySelector('#hop-kind-1') as HTMLElement;
    const hop1TargetBefore = activeDialog.querySelector('#hop-target-1') as HTMLElement;
    expect(hop1TargetBefore).toHaveAttribute('data-value', '');

    await selectRadixOption(user, hop1Kind, 'gateway');
    const hop1TargetGw = activeDialog.querySelector('#hop-target-1') as HTMLElement;
    expect(hop1TargetGw).toHaveAttribute('data-value', '');
    const gwOpts = await getRadixSelectOptions(user, hop1TargetGw);
    const gwOpt = gwOpts.find((o) => o.value === '10');
    expect(gwOpt?.disabled).toBe(true);
    expect(gwOpt?.text).toContain('Selected as chain egress gateway');

    await selectRadixOption(user, hop1Kind, 'node');
    const hop1TargetNode = activeDialog.querySelector('#hop-target-1') as HTMLElement;
    expect(hop1TargetNode).toHaveAttribute('data-value', '');
    const nodeOpts = await getRadixSelectOptions(user, hop1TargetNode);
    expect(nodeOpts.find((o) => o.value === '1')?.disabled).toBe(true);
    expect(nodeOpts.find((o) => o.value === '2')?.disabled).toBe(true);
  });

  it('defers Chain Name required error until blur/edit while keeping Create & Reconcile disabled', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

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

  it('rejects 1e3 and empty Entry Port in CreateChainDialog without truncating to 1 or defaulting to 0', async () => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });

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
