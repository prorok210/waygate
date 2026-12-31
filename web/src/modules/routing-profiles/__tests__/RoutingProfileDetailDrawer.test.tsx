import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { createUser, renderWithProviders } from '@/test/testUtils';
import type { RoutingProfileDTO } from '../model/routingProfileModel';
import { RoutingProfileDetailDrawer } from '../ui/RoutingProfileDetailDrawer';

const SAMPLE_L7_PROFILE: RoutingProfileDTO = {
  id: 10,
  name: 'split-gateway-a',
  core_type: 'xray',
  description: 'Route geosites via external gateway',
  enabled: true,
  bound_nodes: 2,
  created_at: '2026-11-15T10:00:00Z',
  updated_at: '2026-12-01T12:00:00Z',
  rules: [
    {
      name: 'gw-split',
      action: 'gateway',
      domains: ['domain:example.com'],
      ips: ['198.51.100.0/24'],
      gateway_id: 1,
    },
  ],
};

const SAMPLE_L4_PROFILE: RoutingProfileDTO = {
  id: 11,
  name: 'edge-l4-guard',
  core_type: 'haproxy',
  description: '',
  enabled: false,
  bound_nodes: 0,
  created_at: '2026-11-16T10:00:00Z',
  updated_at: '2026-12-01T12:00:00Z',
  rules: [
    {
      name: 'route-backend',
      action: 'backend',
      sni: ['edge.example.com'],
      backend_node_id: 1,
    },
  ],
};

describe('RoutingProfileDetailDrawer', () => {
  it('renders L7 rules with gateway deep-link and triggers Edit for operators', async () => {
    const user = createUser();
    const onEdit = vi.fn();

    renderWithProviders(
      <RoutingProfileDetailDrawer
        profile={SAMPLE_L7_PROFILE}
        gateways={MOCK_GATEWAYS}
        nodes={MOCK_NODES}
        canMutate
        onClose={vi.fn()}
        onEdit={onEdit}
      />,
      { routes: [{ path: '/gateways', element: <div>Gateways target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'split-gateway-a' })).toBeInTheDocument();
    expect(within(dialog).getByText(/Bound Nodes:\s*2/i)).toBeInTheDocument();
    expect(within(dialog).getByText('domain:example.com')).toBeInTheDocument();

    const gwLink = within(dialog).getByRole('link', { name: 'gw-egress-01' });
    expect(gwLink).toHaveAttribute('href', '/gateways?gateway=1');
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByTestId('routing-profile-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(SAMPLE_L7_PROFILE);
  });

  it('renders L4 HAProxy rules with backend node link and hides Edit in viewer mode', async () => {
    renderWithProviders(
      <RoutingProfileDetailDrawer
        profile={SAMPLE_L4_PROFILE}
        gateways={MOCK_GATEWAYS}
        nodes={MOCK_NODES}
        canMutate={false}
        onClose={vi.fn()}
        onEdit={vi.fn()}
      />,
      { routes: [{ path: '/nodes/$id', element: <div>Node target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('link', { name: 'core-de-02' })).toHaveAttribute('href', '/nodes/1');
    expect(within(dialog).queryByTestId('routing-profile-detail-edit-button')).not.toBeInTheDocument();
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  });
});
