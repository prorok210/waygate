import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { SubscriptionDTO } from '@/api/types';
import { MOCK_SUBSCRIPTIONS, MOCK_USERS } from '@/app/mocks/fixtures';
import { UserExpandedSubscriptions } from './UserExpandedSubscriptions';

const ALICE = MOCK_USERS[0]!;
const MULTI_SUBS: SubscriptionDTO[] = [
  MOCK_SUBSCRIPTIONS[0]!,
  {
    ...MOCK_SUBSCRIPTIONS[2]!,
    id: 102,
    user_id: ALICE.id,
    username: ALICE.username,
    name: 'iphone-travel',
    xray_email: 'alice/iphone-travel',
    status: 'limited',
    traffic_limit_bytes: 50 * 1024 ** 3,
    traffic_used_bytes: 50 * 1024 ** 3,
  },
];

const meta = preview.meta({
  title: 'Users/UserExpandedSubscriptions',
  component: UserExpandedSubscriptions,
  args: {
    user: ALICE,
    subscriptions: MULTI_SUBS,
    loading: false,
    error: null,
    onRetry: fn(),
    onAddSubscription: fn(),
    onOpenDelivery: fn(),
    onEditSubscription: fn(),
  },
});

export const MultipleSubscriptions = meta.story({
  play: async ({ canvas, userEvent, args }) => {
    const firstRow = canvas.getByTestId('user-expanded-sub-1');
    await expect(firstRow).toBeVisible();
    await userEvent.click(within(firstRow).getByRole('button', { name: 'Delivery & QR' }));
    await expect(args.onOpenDelivery).toHaveBeenCalledWith(MULTI_SUBS[0]);
  },
});

const EMPTY_USER = { ...ALICE, subscriptions_count: 0, active_subscriptions_count: 0 };

export const Empty = meta.story({
  args: {
    user: EMPTY_USER,
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Add Subscription' }));
    await expect(args.onAddSubscription).toHaveBeenCalledWith(EMPTY_USER);
  },
});

export const Loading = meta.story({
  args: {
    loading: true,
    subscriptions: [],
  },
});

export const LoadError = meta.story({
  args: {
    error: 'Unable to load subscriptions.',
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Retry' }));
    await expect(args.onRetry).toHaveBeenCalled();
  },
});

export const LongStringsAndManyChains = meta.story({
  args: {
    user: {
      ...ALICE,
      username: 'alexandra.bartholomew-kowalski-eu-ops',
    },
    subscriptions: [
      {
        ...MOCK_SUBSCRIPTIONS[0]!,
        id: 201,
        name: 'engineering-corporate-workstation-eu-central-primary-node',
        traffic_limit_bytes: 0,
        traffic_used_bytes: 42.5 * 1024 ** 3,
        chains: [
          {
            chain_id: 1,
            chain_name: 'eu-central-multi-hop-prod',
            chain_label: 'EU Central Production Multi-Hop Relay',
            client_uuid: '550e8400-e29b-41d4-a716-446655440001',
          },
          {
            chain_id: 2,
            chain_name: 'de-frankfurt-failover',
            chain_label: 'Frankfurt Secondary Gateway',
            client_uuid: '550e8400-e29b-41d4-a716-446655440002',
          },
        ],
        chain_ids: [1, 2],
      },
    ],
  },
});

export const NarrowMobileContainer = meta.story({
  render: (args) => (
    <div className="max-w-[340px]">
      <UserExpandedSubscriptions {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
