import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_SUBSCRIPTIONS, MOCK_USERS } from '@/app/mocks/fixtures';
import { UserExpandedSubscriptions } from './UserExpandedSubscriptions';

const ALICE = MOCK_USERS[0]!;
const MULTI_SUBS: Schemas['SubscriptionDTO'][] = [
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

const THREE_CHAINS = MOCK_SUBSCRIPTIONS[0]!.chains;

const MIXED_ALIGNMENT_SUBS: Schemas['SubscriptionDTO'][] = [
  {
    ...MOCK_SUBSCRIPTIONS[0]!,
    id: 301,
    name: 'mac',
    xray_email: 'alice/mac',
    status: 'active',
    traffic_limit_bytes: 0,
    traffic_used_bytes: 64.9 * 1024 ** 3,
    traffic_reset_strategy: 'none',
    expire_at: null,
    chains: THREE_CHAINS,
    chain_ids: THREE_CHAINS.map((c) => c.chain_id),
  },
  {
    ...MOCK_SUBSCRIPTIONS[0]!,
    id: 302,
    name: 'phone',
    xray_email: 'alice/phone',
    status: 'active',
    traffic_limit_bytes: 0,
    traffic_used_bytes: 12.9 * 1024 ** 3,
    traffic_reset_strategy: 'none',
    expire_at: null,
    chains: THREE_CHAINS,
    chain_ids: THREE_CHAINS.map((c) => c.chain_id),
  },
  {
    ...MOCK_SUBSCRIPTIONS[0]!,
    id: 303,
    name: 'win',
    xray_email: 'alice/win',
    status: 'active',
    traffic_limit_bytes: 0,
    traffic_used_bytes: 2.27 * 1024 ** 3,
    traffic_reset_strategy: 'none',
    expire_at: null,
    chains: THREE_CHAINS.slice(0, 2),
    chain_ids: THREE_CHAINS.slice(0, 2).map((c) => c.chain_id),
  },
  {
    ...MOCK_SUBSCRIPTIONS[0]!,
    id: 304,
    name: 'tablet-long-profile-name',
    xray_email: 'alice/tablet-long-profile-name',
    status: 'disabled',
    traffic_limit_bytes: 100 * 1024 ** 3,
    traffic_used_bytes: 25 * 1024 ** 3,
    traffic_reset_strategy: 'month',
    expire_at: null,
    chains: [],
    chain_ids: [],
  },
];

export const MixedChainCountsAlignment = meta.story({
  args: {
    subscriptions: MIXED_ALIGNMENT_SUBS,
  },
  play: async ({ canvas }) => {
    const rows = MIXED_ALIGNMENT_SUBS.map((sub) => canvas.getByTestId(`user-expanded-sub-${sub.id}`));
    const columnTestIds = [
      'user-expanded-sub-identity',
      'user-expanded-sub-status',
      'user-expanded-sub-quota',
      'user-expanded-sub-chains',
      'user-expanded-sub-actions',
    ] as const;

    if (window.innerWidth >= 1024) {
      for (const colTestId of columnTestIds) {
        const lefts = rows.map((row) =>
          Math.round(within(row).getByTestId(colTestId).getBoundingClientRect().left),
        );
        for (const left of lefts.slice(1)) {
          await expect(Math.abs(left - lefts[0]!)).toBeLessThanOrEqual(1);
        }
      }
    }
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
