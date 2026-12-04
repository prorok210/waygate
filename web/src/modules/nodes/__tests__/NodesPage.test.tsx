import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useLocation } from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import { chainsApi } from '@/modules/chains';
import { nodesApi, validateAgentAddr, validateProviderMetaEntry } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { NodesPage } from '@/pages/NodesPage';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeChain, makeNode, renderWithProviders } from './testHelpers';

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="location-probe">{`${loc.pathname}${loc.searchStr}`}</div>;
}

describe('NodesPage (S04)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [makeChain()] });
  });

  it('renders clean SubHeaderStrip, Pending First Poll, Core badges, Transport badges without managed noise, and filters', async () => {
    const user = userEvent.setup();
    const nodes = [
      makeNode({ id: 1, name: 'edge-eu-01', core_type: 'xray', last_seen_at: null, enabled: true }),
      makeNode({
        id: 2,
        name: 'relay-ha-01',
        core_type: 'haproxy',
        agent_addr: '10.250.0.12:9223',
        public_ipv4: '198.51.100.12',
        public_domain: 'relay-ha-01.example.com',
        enabled: false,
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Infrastructure views' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Cores' })).not.toBeInTheDocument();

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Transport' })).toBeInTheDocument();
    expect(
      within(table).queryByRole('columnheader', { name: /Config \/ Transport/i }),
    ).not.toBeInTheDocument();

    expect(await screen.findAllByText('Pending First Poll')).not.toHaveLength(0);
    expect(screen.getAllByText('HAProxy').length).toBeGreaterThan(0);
    expect(screen.queryByText(/HAProxy \(L4\)/i)).not.toBeInTheDocument();
    expect(screen.getAllByText('L4 · passthrough').length).toBeGreaterThan(0);
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();

    // Filter to Disabled
    await user.click(screen.getByRole('button', { name: /Disabled \(1\)/i }));
    expect(screen.queryByText('edge-eu-01')).not.toBeInTheDocument();
    expect(screen.getAllByText('relay-ha-01').length).toBeGreaterThan(0);

    // Reset to All and search
    await user.click(screen.getByRole('button', { name: /All \(2\)/i }));
    await user.type(screen.getByLabelText('Search nodes'), 'edge-eu');
    expect(screen.getAllByText('edge-eu-01').length).toBeGreaterThan(0);
    expect(screen.queryByText('relay-ha-01')).not.toBeInTheDocument();
  });

  it('renders always-visible inline filters (no Filters toggle button), conditional Reset, and clickable desktop rows + mobile cards without hijacking inline actions', async () => {
    const user = userEvent.setup();
    const nodes = [
      makeNode({
        id: 3,
        name: 'exit-us-03',
        core_type: 'xray',
        public_ipv4: '203.0.113.77',
        wg_ip: '10.250.0.13',
        last_error: 'agent health check timed out (10s)',
      }),
      makeNode({
        id: 4,
        name: 'edge-ha-04',
        core_type: 'haproxy',
        public_ipv4: '192.0.2.10',
        wg_ip: '10.250.0.10',
        last_error: '',
      }),
      makeNode({
        id: 5,
        name: 'relay-off-05',
        core_type: 'xray',
        public_ipv4: '198.51.100.55',
        wg_ip: '10.250.0.15',
        enabled: false,
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });
    const syncSpy = vi.spyOn(nodesApi, 'sync').mockResolvedValue({
      ok: true,
      node_id: 3,
      config_hash: 'abcd1234',
    });

    const { wrapper } = renderWithProviders(
      <>
        <LocationProbe />
        <NodesPage />
      </>,
      { initialEntries: ['/nodes'] },
    );
    render(wrapper);

    const mobileCard = await screen.findByTestId('mobile-node-card-3');
    expect(within(mobileCard).getByText('exit-us-03')).toBeInTheDocument();
    expect(within(mobileCard).getByText('agent health check timed out (10s)')).toBeInTheDocument();
    // Standalone arrow link removed; node name remains a semantic link while whole card navigates
    expect(within(mobileCard).queryByRole('link', { name: 'Open exit-us-03' })).not.toBeInTheDocument();

    // No toggleable Filters button and no toolbar Reset button; status pills and Core Select are always visible
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'All (3)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Up (1)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Attention (1)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disabled (1)' })).toBeInTheDocument();

    // Filter by Up status pill -> Reset button stays absent; restore via All pill
    await user.click(screen.getByRole('button', { name: 'Up (1)' }));
    expect(screen.getAllByText('edge-ha-04').length).toBeGreaterThan(0);
    expect(screen.queryByText('exit-us-03')).not.toBeInTheDocument();
    expect(screen.queryByText('relay-off-05')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'All (3)' }));
    expect(screen.getAllByText('exit-us-03').length).toBeGreaterThan(0);

    // Filter by Core driver directly via always-visible Radix Select
    await selectRadixOption(user, screen.getByLabelText('Filter nodes by core driver'), 'haproxy');
    expect(screen.getAllByText('edge-ha-04').length).toBeGreaterThan(0);
    expect(screen.queryByText('exit-us-03')).not.toBeInTheDocument();
    await selectRadixOption(user, screen.getByLabelText('Filter nodes by core driver'), 'all');

    // Inline Sync button inside desktop row stops propagation (never navigates away)
    const table = await screen.findByRole('table');
    const row3 = within(table).getByText('exit-us-03').closest('tr') as HTMLElement;
    await user.click(within(row3).getByRole('button', { name: 'Sync' }));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(3));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes');

    // Clicking desktop table row navigates to /nodes/3
    await user.click(row3);
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/3');

    // Clicking mobile summary card navigates to /nodes/4
    await user.click(screen.getByTestId('mobile-node-card-4'));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/4');
  });

  it('shows 409 conflict ConfirmDialog when deleting a node referenced by chains', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode()] });
    vi.spyOn(nodesApi, 'remove').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'node is referenced by chain eu-transit-01' }),
    );

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await screen.findAllByText('edge-eu-01');
    await user.click(screen.getByRole('button', { name: 'More actions for edge-eu-01' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));

    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete Node' }));

    expect(await screen.findByText(/409 Conflict/i)).toBeInTheDocument();
    const chainLink = screen.getByRole('link', { name: /eu-transit-01/i });
    expect(chainLink).toBeInTheDocument();
    expect(chainLink).toHaveAttribute('href', '/chains?chain=10');
  });

  it('validates agent_addr, provider meta keys, generates REALITY keypair, and chains extended ws transport', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          id: 5,
          name: 'hetzner-main',
          kind: 'hetzner',
          category: 'vm',
          configured_keys: ['api_token'],
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });

    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-private-key-43chars-placeholder-001',
      public_key: 'example-public-key-43chars-placeholder-0001',
      short_id: '0123456789abcdef',
    });

    const createSpy = vi
      .spyOn(nodesApi, 'create')
      .mockResolvedValue(makeNode({ id: 42, name: 'exit-ws-01' }));
    const updateConfigSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: { client_transport: 'ws' },
      node: makeNode({ id: 42, name: 'exit-ws-01', client_transport: 'ws' }),
      rendered_hash: 'abcd1234',
    });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Add Node/i }));

    await user.type(screen.getByLabelText(/Node Name/i), 'exit-ws-01');

    const agentInput = screen.getByLabelText(/mTLS Agent Address/i);
    await user.type(agentInput, '0.0.0.0:9223');
    expect(screen.getByText(/cannot be wildcard/i)).toBeInTheDocument();

    await user.clear(agentInput);
    await user.type(agentInput, 'https://10.250.0.11:9223');
    expect(screen.getByText(/without an http:\/\/ or https:\/\/ scheme/i)).toBeInTheDocument();

    await user.clear(agentInput);
    await user.type(agentInput, '10.250.0.11:9223');
    expect(screen.queryByText(/cannot be wildcard/i)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Generate REALITY Keypair/i }));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText(/REALITY Public Key/i)).toHaveValue(
      'example-public-key-43chars-placeholder-0001',
    );
    expect(screen.getByLabelText(/REALITY Short ID/i)).toHaveValue('0123456789abcdef');

    await selectRadixOption(user, screen.getByLabelText(/Client Transport/i), 'ws');

    await selectRadixOption(user, screen.getByLabelText(/VM \/ IP Provider/i), '5');
    await user.type(screen.getByLabelText('IP Provider Metadata key'), 'api_token');
    await user.type(screen.getByLabelText('IP Provider Metadata value'), 'example-val');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.getByText(/appears secret-bearing/i)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Create Node' }));

    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'exit-ws-01',
        agent_addr: '10.250.0.11:9223',
        client_transport: 'xhttp',
      }),
    );

    await waitFor(() => expect(updateConfigSpy).toHaveBeenCalledTimes(1));
    expect(updateConfigSpy).toHaveBeenCalledWith(
      42,
      expect.objectContaining({
        core_type: 'xray',
        config_mode: 'managed',
        apply: false,
        core_config: expect.objectContaining({ client_transport: 'ws' }),
      }),
    );
  });

  it('requires ConfirmDialog before restarting node core from inventory row', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode({ id: 7, name: 'edge-confirm-01' })] });
    const restartSpy = vi.spyOn(nodesApi, 'restart').mockResolvedValue({
      ok: true,
      node_id: 7,
      xray_version: '25.1.1',
    });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await screen.findAllByText('edge-confirm-01');
    await user.click(screen.getByRole('button', { name: 'More actions for edge-confirm-01' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Restart' }));

    expect(restartSpy).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/Restart core on edge-confirm-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Restart Core' }));
    await waitFor(() => expect(restartSpy).toHaveBeenCalledWith(7));
  });

  it('enforces Go parity in validateAgentAddr and validateProviderMetaEntry', () => {
    expect(validateAgentAddr('10.250.0.11:08080')).not.toBeNull();
    expect(validateAgentAddr('[fd00:db8::1]:09223')).not.toBeNull();
    expect(validateAgentAddr('0.0.0.0:9223')).not.toBeNull();
    expect(validateAgentAddr('[::]:9223')).not.toBeNull();
    expect(validateAgentAddr('169.254.1.1:9223')).not.toBeNull();
    expect(validateAgentAddr('[fe80::1]:9223')).not.toBeNull();
    expect(validateAgentAddr('224.0.0.1:9223')).not.toBeNull();
    expect(validateAgentAddr('[::ffff:7f00:1]:9223')).not.toBeNull();
    expect(validateAgentAddr('[0:0:0:0:0:ffff:c000:201]:9223')).not.toBeNull();
    expect(validateAgentAddr('[2001:db8::192.0.2.1]:9223')).not.toBeNull();
    expect(validateAgentAddr('exit.\u212A.example.com:9223')).not.toBeNull();
    expect(validateAgentAddr('0177.0.0.1:9223')).not.toBeNull();
    expect(validateAgentAddr('0x7f000001:9223')).not.toBeNull();
    expect(validateAgentAddr('0x7f0000000000000001:9223')).not.toBeNull();
    expect(validateAgentAddr('10.250.0.11:9223')).toBeNull();
    expect(validateAgentAddr('198.51.100.10:9223')).toBeNull();
    expect(validateAgentAddr('[2001:db8::1]:9223')).toBeNull();
    expect(validateAgentAddr('exit.example.com:9223')).toBeNull();
    expect(validateAgentAddr('agent-1:9223')).toBeNull();

    expect(validateProviderMetaEntry('api.key', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('my-secret', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('my key', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('zone', 'line1\n-----BEGIN PRIVATE KEY-----')).not.toBeNull();
    expect(validateProviderMetaEntry('endpoint', 'https://user:pass@example.com')).not.toBeNull();
    expect(validateProviderMetaEntry('hdr', 'basic dXNlcjpwYXNz')).not.toBeNull();
    expect(validateProviderMetaEntry('ref', 'foo&token=123')).not.toBeNull();
    expect(validateProviderMetaEntry('ref', 'foo?token=123')).not.toBeNull();
    expect(validateProviderMetaEntry('hdr', 'Bearer%20xxx')).not.toBeNull();
    expect(validateProviderMetaEntry('server_id', '12345')).toBeNull();
    expect(validateProviderMetaEntry('region', 'eu-central-1')).toBeNull();
  });

  it('rejects 1e3 in AddNodeDrawer port inputs with inline error and blocks node creation', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    const createSpy = vi.spyOn(nodesApi, 'create').mockResolvedValue(makeNode());

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Add Node/i }));
    await user.type(screen.getByLabelText(/Node Name/i), 'edge-port-check');
    await user.type(screen.getByLabelText(/mTLS Agent Address/i), '10.250.0.15:9223');

    const directPortInput = screen.getByLabelText(/Direct Port/i);
    await user.clear(directPortInput);
    await user.type(directPortInput, '1e3');
    expect(directPortInput).toHaveValue('1e3');
    expect(
      screen.getByText(/Direct Port must be a whole integer between 1 and 65535\./i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Create Node' }));
    expect(createSpy).not.toHaveBeenCalled();

    await user.clear(directPortInput);
    await user.type(directPortInput, '8443');
    await user.click(screen.getByRole('button', { name: 'Create Node' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith(expect.objectContaining({ direct_port: 8443 })),
    );
  });
});
