import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { buildUserIpActivity, groupSubscriptionsByUserId } from '../model/ipActivity';

function makeSub(overrides: Partial<Schemas['SubscriptionDTO']> = {}): Schemas['SubscriptionDTO'] {
  return {
    id: 1,
    user_id: 10,
    username: 'alice.ops',
    user_display_name: 'Alice Vance',
    user_status: 'active',
    name: 'laptop',
    status: 'active',
    sub_token: 'tok_example_01',
    sub_url: 'https://sub.example.com/sub/tok_example_01',
    vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
    xray_email: 'alice.ops/laptop',
    traffic_limit_bytes: 0,
    traffic_used_bytes: 0,
    traffic_reset_strategy: 'none',
    last_reset_at: null,
    expire_at: null,
    connected_ip: null,
    chain_ids: [],
    chains: [],
    note: '',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
    ...overrides,
  };
}

describe('users ipActivity helpers', () => {
  it('groups subscriptions by user_id cleanly', () => {
    const grouped = groupSubscriptionsByUserId([
      makeSub({ id: 1, user_id: 10, name: 'laptop' }),
      makeSub({ id: 2, user_id: 20, name: 'phone' }),
      makeSub({ id: 3, user_id: 10, name: 'tablet' }),
    ]);

    expect(grouped.get(10)?.map((s) => s.name)).toEqual(['laptop', 'tablet']);
    expect(grouped.get(20)?.map((s) => s.name)).toEqual(['phone']);
  });

  it('aggregates paired IP — subscription entries including multi-IP subscriptions and ignores other users', () => {
    const entries = buildUserIpActivity({ id: 10, connected_ip: '192.0.2.84' }, [
      makeSub({ id: 1, user_id: 10, name: 'alice-laptop', connected_ip: '192.0.2.84, 198.51.100.12' }),
      makeSub({ id: 2, user_id: 10, name: 'alice-phone', connected_ip: '203.0.113.5' }),
      makeSub({ id: 3, user_id: 99, name: 'other-user', connected_ip: '203.0.113.99' }),
    ]);

    expect(entries).toEqual([
      { ip: '192.0.2.84', subscriptionId: 1, subscriptionName: 'alice-laptop', subscriptionStatus: 'active' },
      {
        ip: '198.51.100.12',
        subscriptionId: 1,
        subscriptionName: 'alice-laptop',
        subscriptionStatus: 'active',
      },
      { ip: '203.0.113.5', subscriptionId: 2, subscriptionName: 'alice-phone', subscriptionStatus: 'active' },
    ]);
  });

  it('falls back to user.online_ips and user.connected_ip when subscription-level IPs are absent and returns empty when offline', () => {
    expect(
      buildUserIpActivity(
        { id: 10, connected_ip: '192.0.2.84', online_ips: ['192.0.2.84', '198.51.100.12'] },
        [],
      ),
    ).toEqual([
      { ip: '192.0.2.84', subscriptionId: null, subscriptionName: null, subscriptionStatus: null },
      { ip: '198.51.100.12', subscriptionId: null, subscriptionName: null, subscriptionStatus: null },
    ]);

    expect(buildUserIpActivity({ id: 10, connected_ip: '192.0.2.84' }, [])).toEqual([
      { ip: '192.0.2.84', subscriptionId: null, subscriptionName: null, subscriptionStatus: null },
    ]);

    expect(buildUserIpActivity({ id: 10, connected_ip: null }, [makeSub({ connected_ip: null })])).toEqual(
      [],
    );
  });
});
