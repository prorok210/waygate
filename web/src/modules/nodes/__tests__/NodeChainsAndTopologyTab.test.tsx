import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import { NodeChainsAndTopologyTab, nodesApi } from '@/modules/nodes';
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

  it('renders streamlined Host & Network Settings without duplicated Core/Xray fields and links to Core tab', async () => {
    const user = userEvent.setup();
    const onOpenCoreTab = vi.fn();
    const { wrapper } = renderWithProviders(
      <NodeChainsAndTopologyTab node={makeNode()} chains={[]} onOpenCoreTab={onOpenCoreTab} />,
    );
    render(wrapper);

    expect(screen.getByRole('heading', { name: 'Host & Network Settings' })).toBeInTheDocument();
    expect(
      screen.getByText(/Core transport, ports, and REALITY keys are configured in the Core tab/i),
    ).toBeInTheDocument();

    // All 13 duplicated Core/Xray fields must NOT appear in Host & Network Settings
    expect(screen.queryByRole('button', { name: /Generate New Keypair/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Direct Port/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Transit Port/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Cover TLS Port/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Client Transport/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Transit Transport/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY Mode/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY SNI/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY Short ID/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY Public Key/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY Private Key/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Behind SNI Mux/i)).not.toBeInTheDocument();

    await user.click(screen.getByTestId('host-settings-open-core-btn'));
    expect(onOpenCoreTab).toHaveBeenCalledTimes(1);
  });

  it('validates name and agent_addr, surfaces 409 errors, and patches ONLY host/network fields', async () => {
    const user = userEvent.setup();
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(
        new ApiError({
          status: 409,
          code: 'conflict',
          error: 'cannot clear public_ipv4 while referenced by ipv4 chain',
        }),
      )
      .mockResolvedValueOnce(
        makeNode({
          host_label_base: 'DE Edge Updated',
          public_ipv6: '2001:db8::99',
          publish_ipv6: true,
        }),
      );

    const { wrapper } = renderWithProviders(<NodeChainsAndTopologyTab node={makeNode()} chains={[]} />);
    render(wrapper);

    // Client-side validation rejects invalid agent_addr
    const agentInput = screen.getByLabelText(/mTLS Agent Address/i);
    await user.clear(agentInput);
    await user.type(agentInput, 'not-valid-addr');
    await user.click(screen.getByRole('button', { name: 'Save Settings' }));
    expect(await screen.findByText(/Use host:port syntax/i)).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    await user.clear(agentInput);
    await user.type(agentInput, '10.250.0.11:9223');

    const labelInput = screen.getByLabelText(/Host Label Base/i);
    await user.clear(labelInput);
    await user.type(labelInput, 'DE Edge Updated');

    const ipv6Input = screen.getByLabelText(/Public IPv6/i);
    await user.clear(ipv6Input);
    await user.type(ipv6Input, '2001:db8::99');
    await user.click(screen.getByLabelText(/Advertise IPv6 in subscriptions/i));

    // First submit surfaces 409 Conflict inline
    await user.click(screen.getByRole('button', { name: 'Save Settings' }));
    expect(
      await screen.findByText(/conflict \(409\): cannot clear public_ipv4 while referenced by ipv4 chain/i),
    ).toBeInTheDocument();

    // Second submit succeeds and sends strictly host/network fields
    await user.click(screen.getByRole('button', { name: 'Save Settings' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));
    const sentPatch = patchSpy.mock.calls[1]![1];
    expect(sentPatch).toEqual({
      name: 'edge-eu-01',
      host_label_base: 'DE Edge Updated',
      enabled: true,
      agent_addr: '10.250.0.11:9223',
      wg_ip: '10.250.0.11',
      public_ipv4: '198.51.100.11',
      public_ipv6: '2001:db8::99',
      publish_ipv6: true,
      public_domain: 'edge-eu-01.example.com',
    });
    expect(sentPatch).not.toHaveProperty('direct_port');
    expect(sentPatch).not.toHaveProperty('transit_port');
    expect(sentPatch).not.toHaveProperty('cover_tls_port');
    expect(sentPatch).not.toHaveProperty('client_transport');
    expect(sentPatch).not.toHaveProperty('reality_mode');
    expect(sentPatch).not.toHaveProperty('behind_sni_mux');
  });
});
