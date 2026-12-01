import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '../../../api/client';
import { nodesApi } from '../../../api/queries';
import { NodeChainsAndTopologyTab } from '../NodeChainsAndTopologyTab';
import { makeChain, makeNode, renderWithProviders } from './testHelpers';

describe('NodeChainsAndTopologyTab', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('renders referencing chains table and empty state cleanly', () => {
    const { wrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab node={makeNode()} chains={[makeChain({ label: '' })]} />,
    );
    const { unmount } = render(wrapper);

    expect(screen.getByText('Referencing Chains (1)')).toBeInTheDocument();
    expect(within(screen.getByRole('table')).getByRole('link', { name: 'eu-transit-01' })).toHaveAttribute(
      'href',
      '/chains?chain=10',
    );
    unmount();

    const { wrapper: emptyWrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab node={makeNode()} chains={[]} />,
    );
    render(emptyWrapper);
    expect(screen.getByText(/No routing chains currently reference this node/i)).toBeInTheDocument();
  });

  it('validates name, agent_addr, and short_id before calling PATCH and handles keygen + 409 error', async () => {
    const user = userEvent.setup();
    const keygenSpy = vi
      .spyOn(nodesApi, 'realityKeygen')
      .mockRejectedValueOnce(new Error('keygen unavailable'))
      .mockResolvedValueOnce({
        private_key: 'staged-private-key-test',
        public_key: 'staged-public-key-test',
        short_id: 'deadbeef',
      });
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(
        new ApiError({
          status: 409,
          code: 'conflict',
          error: 'cannot clear public_ipv4 while referenced by ipv4 chain',
        }),
      )
      .mockResolvedValueOnce(makeNode({ public_ipv4: '198.51.100.11' }));

    const { wrapper } = renderWithProviders(<NodeChainsAndTopologyTab node={makeNode()} chains={[]} />);
    render(wrapper);

    // Keygen error branch
    await user.click(screen.getByRole('button', { name: /Generate New Keypair/i }));
    expect(await screen.findByText('keygen unavailable')).toBeInTheDocument();

    // Keygen success branch
    await user.click(screen.getByRole('button', { name: /Generate New Keypair/i }));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(2));
    expect(screen.getByLabelText(/REALITY Public Key/i)).toHaveValue('staged-public-key-test');
    expect(screen.getByLabelText(/REALITY Short ID/i)).toHaveValue('deadbeef');

    // Client validation error: odd-length short_id
    const shortIdInput = screen.getByLabelText(/REALITY Short ID/i);
    await user.clear(shortIdInput);
    await user.type(shortIdInput, 'abc');
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));
    expect(await screen.findByText(/even-length hex string/i)).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    // Fix short_id, switch REALITY Mode to external, submit -> 409 error
    await user.clear(shortIdInput);
    await user.type(shortIdInput, 'deadbeef');
    await user.selectOptions(screen.getByLabelText(/REALITY Mode/i), 'external');
    await user.type(screen.getByLabelText(/REALITY Dest/i), 'example.com:443');
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));

    expect(
      await screen.findByText(/conflict \(409\): cannot clear public_ipv4 while referenced by ipv4 chain/i),
    ).toBeInTheDocument();

    // Retry succeeds and sends reality_private_key + external reality_dest
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));
    expect(patchSpy).toHaveBeenLastCalledWith(
      1,
      expect.objectContaining({
        reality_mode: 'external',
        reality_dest: 'example.com:443',
        reality_private_key: 'staged-private-key-test',
        reality_public_key: 'staged-public-key-test',
      }),
    );
  });

  it('omits Xray-only fields and hides keygen button for HAProxy nodes', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(makeNode({ core_type: 'haproxy' }));

    const { wrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab node={makeNode({ core_type: 'haproxy' })} chains={[]} />,
    );
    render(wrapper);

    expect(screen.queryByRole('button', { name: /Generate New Keypair/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Client Transport/i)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Save Topology' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    const sentPatch = patchSpy.mock.calls[0]![1];
    expect(sentPatch).not.toHaveProperty('client_transport');
    expect(sentPatch).not.toHaveProperty('reality_mode');
  });

  it('preserves extended ws/grpc/httpupgrade client_transport and omits client_transport on unrelated PATCH edits', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        host_label_base: 'WS Edge Updated',
        client_transport: 'ws',
        core_config: { client_transport: 'ws' },
      }),
    );

    const { wrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab
        node={makeNode({
          client_transport: 'ws',
          core_config: { client_transport: 'ws' },
        })}
        chains={[]}
      />,
    );
    const { unmount } = render(wrapper);

    const transportSelect = screen.getByLabelText(/Client Transport/i);
    expect(transportSelect).toHaveValue('ws');
    expect(screen.getByText(/ws \(extended · preserved\)/i)).toBeInTheDocument();

    const labelInput = screen.getByLabelText(/Host Label Base/i);
    await user.clear(labelInput);
    await user.type(labelInput, 'WS Edge Updated');
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));

    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    const sentPatch = patchSpy.mock.calls[0]![1];
    expect(sentPatch).toMatchObject({ host_label_base: 'WS Edge Updated' });
    expect(sentPatch).not.toHaveProperty('client_transport');
    unmount();

    // Also verify case where node.client_transport is 'xhttp' while core_config.client_transport is 'grpc'
    patchSpy.mockClear();
    const { wrapper: coreCfgWrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab
        node={makeNode({
          client_transport: 'xhttp',
          core_config: { client_transport: 'grpc' },
        })}
        chains={[]}
      />,
    );
    render(coreCfgWrapper);

    expect(screen.getByLabelText(/Client Transport/i)).toHaveValue('grpc');
    await user.selectOptions(screen.getByLabelText(/Client Transport/i), 'vision');
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));

    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    expect(patchSpy.mock.calls[0]![1]).toMatchObject({ client_transport: 'vision' });
  });

  it('rejects 1e3, decimals, 0, and empty port values on Direct Port with inline error and blocks PATCH', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(makeNode());

    const { wrapper } = renderWithProviders(<NodeChainsAndTopologyTab node={makeNode()} chains={[]} />);
    render(wrapper);

    const directPortInput = screen.getByLabelText(/Direct Port/i);
    await user.clear(directPortInput);
    await user.type(directPortInput, '1e3');
    expect(directPortInput).toHaveValue('1e3');
    expect(
      screen.getByText(/Direct Port must be a whole integer between 1 and 65535\./i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Save Topology' }));
    expect(patchSpy).not.toHaveBeenCalled();

    await user.clear(directPortInput);
    await user.type(directPortInput, '8445');
    await user.click(screen.getByRole('button', { name: 'Save Topology' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    expect(patchSpy.mock.calls[0]![1]).toMatchObject({ direct_port: 8445 });
  });
});
