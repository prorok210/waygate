import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { UserExpandedSubscriptions } from '../ui/UserExpandedSubscriptions';

const sampleUser: Schemas['UserDTO'] = {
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
    const user = userEvent.setup({ delay: null });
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
    const user = userEvent.setup({ delay: null });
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

  it('renders multiple subscriptions inside a shared responsive subgrid layout', () => {
    const subA = {
      id: 11,
      user_id: sampleUser.id,
      username: sampleUser.username,
      user_display_name: sampleUser.display_name,
      user_status: sampleUser.status,
      name: 'mac',
      note: '',
      status: 'active' as const,
      vless_uuid: '11111111-2222-4333-8444-555555555511',
      xray_email: 'alice.ops/mac',
      sub_token: 'tok-mac',
      sub_url: 'https://sub.example.com/sub/tok-mac',
      chain_ids: [1, 2, 3],
      chains: [
        { chain_id: 1, chain_name: 'relay-tcp-exit', chain_label: 'Relay TCP', client_uuid: 'u-1' },
        { chain_id: 2, chain_name: 'relay-xhttp-exit', chain_label: 'Relay XHTTP', client_uuid: 'u-2' },
        { chain_id: 3, chain_name: 'backup-exit', chain_label: 'Backup', client_uuid: 'u-3' },
      ],
      connected_ip: null,
      traffic_limit_bytes: 0,
      traffic_used_bytes: 64 * 1024 ** 3,
      traffic_reset_strategy: 'none' as const,
      last_reset_at: null,
      expire_at: null,
      created_at: '2026-10-01T00:00:00Z',
      updated_at: '2026-11-10T00:00:00Z',
    };
    const subB = {
      ...subA,
      id: 12,
      name: 'win',
      xray_email: 'alice.ops/win',
      sub_token: 'tok-win',
      sub_url: 'https://sub.example.com/sub/tok-win',
      chain_ids: [1, 2],
      chains: subA.chains.slice(0, 2),
      traffic_used_bytes: 2 * 1024 ** 3,
    };

    renderWithProviders(
      <UserExpandedSubscriptions
        user={sampleUser}
        subscriptions={[subA, subB]}
        onAddSubscription={vi.fn()}
        onOpenDelivery={vi.fn()}
        onEditSubscription={vi.fn()}
      />,
    );

    const list = screen.getByTestId('user-expanded-subscriptions').querySelector('ul');
    expect(list).toHaveClass('grid');
    expect(screen.getByTestId('user-expanded-sub-11')).toHaveClass('lg:grid-cols-subgrid');
    expect(screen.getByTestId('user-expanded-sub-12')).toHaveClass('lg:grid-cols-subgrid');
    expect(screen.getAllByTestId('user-expanded-sub-quota')).toHaveLength(2);
    expect(screen.getAllByTestId('user-expanded-sub-chains')).toHaveLength(2);
  });

  it('uses feminine Russian subscription status label (Активна) in RU locale', () => {
    renderWithProviders(
      <UserExpandedSubscriptions
        user={sampleUser}
        subscriptions={[
          {
            id: 21,
            user_id: sampleUser.id,
            username: sampleUser.username,
            user_display_name: sampleUser.display_name,
            user_status: sampleUser.status,
            name: 'ru-profile',
            note: '',
            sub_token: 'tok-ru',
            sub_url: 'https://sub.example.com/sub/tok-ru',
            vless_uuid: '00000000-0000-0000-0000-000000000021',
            xray_email: 'alice.ops/ru-profile',
            status: 'active',
            chain_ids: [],
            chains: [],
            traffic_limit_bytes: 0,
            traffic_used_bytes: 0,
            traffic_reset_strategy: 'none',
            last_reset_at: null,
            expire_at: null,
            created_at: '2026-10-01T00:00:00Z',
            updated_at: '2026-11-10T00:00:00Z',
          },
        ]}
        onAddSubscription={vi.fn()}
        onOpenDelivery={vi.fn()}
        onEditSubscription={vi.fn()}
      />,
      { lang: 'ru' },
    );

    expect(screen.getByTestId('user-expanded-sub-status')).toHaveTextContent('Активна');
  });
});
