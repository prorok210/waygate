import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { UserDTO } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { UserExpandedSubscriptions } from '../ui/UserExpandedSubscriptions';

const sampleUser: UserDTO = {
  id: 1,
  username: 'alice.ops',
  display_name: 'Alice Vance',
  telegram_id: '@alice_ops',
  status: 'active',
  note: '',
  subscriptions_count: 0,
  active_subscriptions_count: 0,
  total_traffic_used_bytes: 0,
  total_traffic_limit_bytes: 0,
  connected_ip: null,
  created_at: '2026-10-01T00:00:00Z',
  updated_at: '2026-11-10T00:00:00Z',
};

describe('UserExpandedSubscriptions', () => {
  it('renders loading skeletons when loading is true', () => {
    renderWithProviders(
      <UserExpandedSubscriptions
        user={sampleUser}
        subscriptions={[]}
        loading
        onAddSubscription={vi.fn()}
        onOpenDelivery={vi.fn()}
        onEditSubscription={vi.fn()}
      />,
    );

    expect(screen.getByTestId('user-expanded-subs-loading')).toBeInTheDocument();
  });

  it('renders error alert banner and triggers onRetry when Retry is clicked', async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();

    renderWithProviders(
      <UserExpandedSubscriptions
        user={sampleUser}
        subscriptions={[]}
        error="Unable to load subscriptions."
        onRetry={onRetry}
        onAddSubscription={vi.fn()}
        onOpenDelivery={vi.fn()}
        onEditSubscription={vi.fn()}
      />,
    );

    expect(screen.getByRole('alert')).toHaveTextContent('Unable to load subscriptions.');
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('renders empty state CTA and triggers onAddSubscription with owner user', async () => {
    const user = userEvent.setup();
    const onAddSubscription = vi.fn();

    renderWithProviders(
      <UserExpandedSubscriptions
        user={sampleUser}
        subscriptions={[]}
        onAddSubscription={onAddSubscription}
        onOpenDelivery={vi.fn()}
        onEditSubscription={vi.fn()}
      />,
    );

    expect(screen.getByTestId('user-expanded-subs-empty')).toHaveTextContent(
      'No subscriptions configured for alice.ops yet.',
    );
    await user.click(screen.getByRole('button', { name: 'Add Subscription' }));
    expect(onAddSubscription).toHaveBeenCalledWith(sampleUser);
  });
});
