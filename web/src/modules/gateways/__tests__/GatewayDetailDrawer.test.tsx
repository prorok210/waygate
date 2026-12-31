import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { chainsApi } from '@/modules/chains';
import { nodesApi } from '@/modules/nodes';
import { GatewaysPage } from '@/pages/GatewaysPage';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { gatewaysApi } from '../api/gateways.queries';
import { GatewayDetailDrawer } from '../ui/GatewayDetailDrawer';

describe('GatewayDetailDrawer', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders deduplicated fields, omits filler Credentials/Probe Node rows, and shows Egress IP only when distinct from host', async () => {
    const user = createUser();
    const onProbe = vi.fn();
    const onEdit = vi.fn();

    const sameIpGateway = {
      ...MOCK_GATEWAYS[0]!,
      last_probe_egress_ip: MOCK_GATEWAYS[0]!.summary?.host ?? '203.0.113.55',
    };

    const { rerender } = renderWithProviders(
      <GatewayDetailDrawer
        gateway={sameIpGateway}
        linkedChains={[MOCK_CHAINS[0]!]}
        canMutate
        onClose={vi.fn()}
        onProbe={onProbe}
        onEdit={onEdit}
      />,
      { routes: [{ path: '/chains/$id', element: <div>Chain detail</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    // Endpoint appears exactly once (not duplicated in subtitle or Egress IP tile)
    expect(within(dialog).getAllByText('203.0.113.55:443')).toHaveLength(1);
    expect(within(dialog).queryByText('Egress IP')).not.toBeInTheDocument();
    expect(within(dialog).queryByText(/AES-256-GCM/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByText('Probe Node')).not.toBeInTheDocument();
    expect(within(dialog).getByText('egress.example.com')).toBeInTheDocument();
    expect(within(dialog).getByRole('link', { name: /eu-xhttp-relay/i })).toHaveAttribute(
      'href',
      '/chains/1',
    );
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    expect(onProbe).toHaveBeenCalledWith(sameIpGateway);
    await user.click(within(dialog).getByTestId('gateway-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(sameIpGateway);

    // Distinct egress IP (e.g. NATted gateway) is shown once in Connection section
    const distinctIpGateway = { ...MOCK_GATEWAYS[0]!, last_probe_egress_ip: '198.51.100.77' };
    rerender(
      <GatewayDetailDrawer
        gateway={distinctIpGateway}
        linkedChains={[]}
        canMutate={false}
        onClose={vi.fn()}
        onProbe={onProbe}
        onEdit={onEdit}
      />,
    );

    expect(within(dialog).getByText('Egress IP')).toBeInTheDocument();
    expect(within(dialog).getByText('198.51.100.77')).toBeInTheDocument();
    expect(within(dialog).queryByTestId('gateway-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Probe' })).not.toBeInTheDocument();
  });

  it('auto-opens GatewayDetailDrawer on /gateways?gateway=<id> deep-link and closes cleanly', async () => {
    const user = createUser();
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: MOCK_GATEWAYS });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: MOCK_CHAINS });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: MOCK_NODES });

    renderWithProviders(<GatewaysPage />, {
      initialEntries: ['/gateways?gateway=2'],
    });

    const drawer = await screen.findByTestId('gateway-detail-drawer');
    expect(within(drawer).getByText('[2001:db8::55]:1080')).toBeInTheDocument();
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'gw-ipv6-egress-02' })).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Close' }));
    await waitFor(() => {
      expect(screen.queryByTestId('gateway-detail-drawer')).not.toBeInTheDocument();
    });
  });

  it('surfaces live probeError over a previously healthy gateway state', async () => {
    renderWithProviders(
      <GatewayDetailDrawer
        gateway={{ ...MOCK_GATEWAYS[0]!, last_probe_ok: true, last_probe_error: '' }}
        linkedChains={[]}
        probeError="dial tcp 203.0.113.55:443: i/o timeout"
        canMutate
        onClose={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByText('Healthy')).not.toBeInTheDocument();
    expect(within(dialog).getByText('dial tcp 203.0.113.55:443: i/o timeout')).toBeInTheDocument();
  });
});
