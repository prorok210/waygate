import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { resolveChainHopProtocols } from '../model/chainProtocols';
import { ChainDetailDrawer } from '../ui/ChainDetailDrawer';

const NODES_BY_ID = new Map(MOCK_NODES.map((n) => [n.id, n]));
const GATEWAYS_BY_ID = new Map(MOCK_GATEWAYS.map((g) => [g.id, g]));

describe('resolveChainHopProtocols', () => {
  it('resolves L4 passthrough on pre-termination HAProxy hop and client/transit protocols on subsequent hops', () => {
    const relay = MOCK_CHAINS[0]!; // edge-eu-01 (HAProxy) -> core-de-02 (Xray xhttp) -> gw-egress-01
    const relayProtos = resolveChainHopProtocols(relay, NODES_BY_ID, GATEWAYS_BY_ID);
    expect(relayProtos).toEqual([
      [{ key: 'passthrough', protocol: 'passthrough' }],
      [{ key: 'xhttp', protocol: 'xhttp', baseProtocol: 'vless' }],
    ]);

    const multi = MOCK_CHAINS[3]!; // edge-nl-05 (sing-box hy2) -> exit-us-03 (Xray vision) -> core-de-02 (Xray xhttp)
    const multiProtos = resolveChainHopProtocols(multi, NODES_BY_ID, GATEWAYS_BY_ID);
    expect(multiProtos[0]?.map((p) => p.protocol)).toEqual(['hysteria2']);
    expect(multiProtos[1]?.map((p) => p.protocol)).toEqual(['vision']);
    expect(multiProtos[2]?.map((p) => p.protocol)).toEqual(['xhttp']);
  });
});

describe('ChainDetailDrawer', () => {
  it('renders vertical route diagram without step numbers, with core icons, per-hop protocols, gateway deep-link, and Last Probed in telemetry', async () => {
    const user = createUser();
    const onProbe = vi.fn();
    const onOpenEditor = vi.fn();

    renderWithProviders(
      <ChainDetailDrawer
        chain={MOCK_CHAINS[0]!}
        nodesById={NODES_BY_ID}
        gatewaysById={GATEWAYS_BY_ID}
        subCount={2}
        canMutate
        onClose={vi.fn()}
        onProbe={onProbe}
        onOpenEditor={onOpenEditor}
      />,
      {
        routes: [
          { path: '/nodes/$id', element: <div>Node target</div> },
          { path: '/gateways', element: <div>Gateways target</div> },
        ],
      },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(within(dialog).getByText('Subscriptions: 2')).toBeInTheDocument();
    expect(within(dialog).getByText('28 ms')).toBeInTheDocument();
    expect(within(dialog).getByText('2026-12-02')).toBeInTheDocument();

    const routeSection = within(dialog).getByRole('region', { name: 'Route' });
    expect(within(routeSection).getByText('edge-eu-01')).toBeInTheDocument();
    expect(within(routeSection).getByText('L4 · passthrough')).toBeInTheDocument();
    expect(within(routeSection).getByText('core-de-02')).toBeInTheDocument();
    expect(within(routeSection).getByText('xhttp')).toBeInTheDocument();
    expect(within(routeSection).queryByText('ipv4')).not.toBeInTheDocument();
    expect(within(routeSection).queryByText(/Egress:/i)).not.toBeInTheDocument();
    expect(routeSection.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    // Egress gateway links directly to /gateways?gateway=1
    const gwLink = within(routeSection).getByRole('link', { name: /gw-egress-01/i });
    expect(gwLink).toHaveAttribute('href', '/gateways?gateway=1');

    // Configuration contains only config fields (no Last Probed)
    const configSection = within(dialog).getByRole('region', { name: 'Configuration' });
    expect(within(configSection).getByText(':443')).toBeInTheDocument();
    expect(within(configSection).queryByText('Last Probed')).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    expect(onProbe).toHaveBeenCalledWith(1);

    await user.click(within(dialog).getByTestId('chain-detail-edit-button'));
    expect(onOpenEditor).toHaveBeenCalledWith(1);
  });

  it('renders Direct and Blackhole egress rows and respects viewer read-only mode', async () => {
    const user = createUser();
    const onOpenEditor = vi.fn();

    const { rerender } = renderWithProviders(
      <ChainDetailDrawer
        chain={MOCK_CHAINS[1]!}
        nodesById={NODES_BY_ID}
        gatewaysById={GATEWAYS_BY_ID}
        subCount={1}
        canMutate={false}
        onClose={vi.fn()}
        onOpenEditor={onOpenEditor}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    const routeSection = within(dialog).getByRole('region', { name: 'Route' });
    expect(within(routeSection).getByText('Direct', { selector: 'span' })).toBeInTheDocument();
    expect(within(dialog).queryByTestId('chain-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Probe' })).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Open Canvas' }));
    expect(onOpenEditor).toHaveBeenCalledWith(2);

    rerender(
      <ChainDetailDrawer
        chain={MOCK_CHAINS[2]!}
        nodesById={NODES_BY_ID}
        gatewaysById={GATEWAYS_BY_ID}
        subCount={0}
        canMutate={false}
        onClose={vi.fn()}
        onOpenEditor={onOpenEditor}
      />,
    );

    expect(await within(routeSection).findByText('Blackhole', { selector: 'span' })).toBeInTheDocument();
    expect(within(dialog).getByText('hop 1: handshake timeout')).toBeInTheDocument();
  });

  it('renders gateway egress fallback link instead of Direct when gateway_id is not yet in gatewaysById', async () => {
    renderWithProviders(
      <ChainDetailDrawer
        chain={{ ...MOCK_CHAINS[0]!, egress_mode: 'gateway', gateway_id: 99 }}
        nodesById={NODES_BY_ID}
        gatewaysById={new Map()}
        subCount={0}
        canMutate={false}
        onClose={vi.fn()}
        onOpenEditor={vi.fn()}
      />,
      { routes: [{ path: '/gateways', element: <div>Gateways target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    const routeSection = within(dialog).getByRole('region', { name: 'Route' });
    expect(within(routeSection).queryByText('Direct', { selector: 'span' })).not.toBeInTheDocument();
    expect(within(routeSection).getByRole('link', { name: /#99/ })).toHaveAttribute(
      'href',
      '/gateways?gateway=99',
    );
  });
});
