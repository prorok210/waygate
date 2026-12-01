import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '../../../api/client';
import { chainsApi, nodesApi, providersApi } from '../../../api/queries';
import { NodesInventoryPage } from '../NodesInventoryPage';
import { validateAgentAddr, validateProviderMetaEntry } from '../nodeValidation';
import { SAMPLE_CORES, makeChain, makeNode, renderWithProviders } from './testHelpers';

describe('NodesInventoryPage (S04)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [makeChain()] });
  });

  it('renders InfraSubContext, Pending First Poll, Core badges without L4 text, and filters', async () => {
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

    const { wrapper } = renderWithProviders(<NodesInventoryPage />);
    render(wrapper);

    expect(await screen.findByRole('link', { name: 'Nodes' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('link', { name: 'Gateways' })).toHaveAttribute('href', '/gateways');
    expect(screen.getByRole('link', { name: 'Providers' })).toHaveAttribute('href', '/providers');

    expect(await screen.findAllByText('Pending First Poll')).not.toHaveLength(0);
    expect(screen.getAllByText('HAProxy').length).toBeGreaterThan(0);
    expect(screen.queryByText(/\bL4\b/)).not.toBeInTheDocument();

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

  it('shows 409 conflict ConfirmDialog when deleting a node referenced by chains', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode()] });
    vi.spyOn(nodesApi, 'remove').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'node is referenced by chain eu-transit-01' }),
    );

    const { wrapper } = renderWithProviders(<NodesInventoryPage />);
    render(wrapper);

    await screen.findAllByText('edge-eu-01');
    const deleteButtons = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteButtons[0]!);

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

    const { wrapper } = renderWithProviders(<NodesInventoryPage />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Add Node/i }));

    await user.type(screen.getByLabelText(/Node Name/i), 'exit-ws-01');

    // Public RFC 5737 IP must be rejected for agent_addr
    const agentInput = screen.getByLabelText(/mTLS Agent Address/i);
    await user.type(agentInput, '198.51.100.10:9223');
    expect(screen.getByText(/must be loopback.*or RFC 1918/i)).toBeInTheDocument();

    // https:// scheme must also be rejected
    await user.clear(agentInput);
    await user.type(agentInput, 'https://10.250.0.11:9223');
    expect(screen.getByText(/without an http:\/\/ or https:\/\/ scheme/i)).toBeInTheDocument();

    // Valid RFC 1918 ip:port passes
    await user.clear(agentInput);
    await user.type(agentInput, '10.250.0.11:9223');
    expect(screen.queryByText(/must be loopback/i)).not.toBeInTheDocument();

    // REALITY keygen populates fields
    await user.click(screen.getByRole('button', { name: /Generate REALITY Keypair/i }));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText(/REALITY Public Key/i)).toHaveValue(
      'example-public-key-43chars-placeholder-0001',
    );
    expect(screen.getByLabelText(/REALITY Short ID/i)).toHaveValue('0123456789abcdef');

    // Select extended transport 'ws'
    await user.selectOptions(screen.getByLabelText(/Client Transport/i), 'ws');

    // Select VM provider and test forbidden secret meta key
    await user.selectOptions(screen.getByLabelText(/VM \/ IP Provider/i), '5');
    await user.type(screen.getByLabelText('IP Provider Metadata key'), 'api_token');
    await user.type(screen.getByLabelText('IP Provider Metadata value'), 'example-val');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.getByText(/appears secret-bearing/i)).toBeInTheDocument();

    // Submit valid form
    await user.click(screen.getByRole('button', { name: 'Create Node' }));

    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'exit-ws-01',
        agent_addr: '10.250.0.11:9223',
        client_transport: 'xhttp', // enforced create constraint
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

    const { wrapper } = renderWithProviders(<NodesInventoryPage />);
    render(wrapper);

    await screen.findAllByText('edge-confirm-01');
    await user.click(screen.getAllByRole('button', { name: 'Restart' })[0]!);

    expect(restartSpy).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/Restart core on edge-confirm-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Restart Core' }));
    await waitFor(() => expect(restartSpy).toHaveBeenCalledWith(7));
  });

  it('enforces Go parity in validateAgentAddr and validateProviderMetaEntry', () => {
    // Leading-zero port rejection
    expect(validateAgentAddr('10.250.0.11:08080')).not.toBeNull();
    expect(validateAgentAddr('[fd00:db8::1]:09223')).not.toBeNull();
    expect(validateAgentAddr('10.250.0.11:9223')).toBeNull();

    // Dot/space/control char meta keys & credential/newline/userinfo/encoded meta values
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

    const { wrapper } = renderWithProviders(<NodesInventoryPage />);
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
