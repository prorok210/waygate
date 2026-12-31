import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS } from '@/app/mocks/fixtures';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { AccessGroupDetailDrawer } from '../ui/AccessGroupDetailDrawer';

const SAMPLE_GROUP: Schemas['AccessGroupDTO'] = {
  id: 1,
  name: 'eu-standard',
  description: 'Standard European relay squad',
  default_traffic_limit_bytes: 100 * 1024 ** 3,
  default_reset_strategy: 'month',
  chain_ids: [1, 2],
  subscription_count: 3,
  created_at: '2026-11-10T09:00:00Z',
  updated_at: '2026-12-01T12:00:00Z',
};

describe('AccessGroupDetailDrawer', () => {
  it('renders subscriptions count, merged limit+reset tile, inherited chains without arrows, and Edit action', async () => {
    const user = createUser();
    const onEdit = vi.fn();

    renderWithProviders(
      <AccessGroupDetailDrawer
        group={SAMPLE_GROUP}
        chains={MOCK_CHAINS}
        canMutate
        onClose={vi.fn()}
        onEdit={onEdit}
      />,
      { routes: [{ path: '/chains/$id', element: <div>Chain target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'eu-standard' })).toBeInTheDocument();
    expect(within(dialog).getByText('Standard European relay squad')).toBeInTheDocument();
    expect(within(dialog).getByText('100 GiB')).toBeInTheDocument();
    expect(within(dialog).getByRole('link', { name: /eu-xhttp-relay/i })).toHaveAttribute(
      'href',
      '/chains/1',
    );
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByTestId('access-group-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(SAMPLE_GROUP);
  });

  it('hides Edit button in viewer read-only mode', async () => {
    renderWithProviders(
      <AccessGroupDetailDrawer
        group={{ ...SAMPLE_GROUP, chain_ids: [], default_traffic_limit_bytes: 0 }}
        chains={MOCK_CHAINS}
        canMutate={false}
        onClose={vi.fn()}
        onEdit={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByTestId('access-group-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).getByText('Unlimited')).toBeInTheDocument();
  });
});
