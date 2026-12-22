import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  buildCreateUserPayload,
  buildPatchUserPayload,
  createUserFormDefaultValues,
  createUserFormSchema,
} from './user.schema';

const SAMPLE_USER: Schemas['UserDTO'] = {
  id: 1,
  username: 'alice.ops',
  display_name: 'Alice Vance',
  telegram_id: '@alice',
  status: 'active',
  note: 'Core ops',
  subscriptions_count: 1,
  active_subscriptions_count: 1,
  total_traffic_used_bytes: 0,
  total_traffic_limit_bytes: 0,
  created_at: '2026-10-01T00:00:00Z',
  updated_at: '2026-10-01T00:00:00Z',
};

describe('user.schema', () => {
  it('rejects reserved VPN usernames and invalid initial subscription fields', () => {
    const schema = createUserFormSchema('create');
    const defaults = createUserFormDefaultValues('create');

    const reserved = schema.safeParse({ ...defaults, username: 'transit-eu' });
    expect(reserved.success).toBe(false);
    if (!reserved.success) {
      expect(reserved.error.issues).toEqual([
        expect.objectContaining({
          path: ['username'],
          message: 'Username is reserved for transit accounts',
        }),
      ]);
    }

    const badSub = schema.safeParse({
      ...defaults,
      username: 'bob.ops',
      includeInitialSub: true,
      subName: 'a/b',
      subLimitGiB: '',
    });
    expect(badSub.success).toBe(false);
    if (!badSub.success) {
      const byField = Object.fromEntries(badSub.error.issues.map((i) => [i.path[0], i.message]));
      expect(byField).toEqual({
        subName: 'subNameSlashes',
        subLimitGiB: 'subLimitEmpty',
      });
    }

    const negLimit = schema.safeParse({
      ...defaults,
      username: 'bob.ops',
      includeInitialSub: true,
      subLimitGiB: '-5',
    });
    expect(negLimit.success).toBe(false);
    if (!negLimit.success) {
      expect(negLimit.error.issues[0]?.message).toBe('subLimitInvalid');
    }
  });

  it('builds create payload with initial_subscription and sparse edit patch', () => {
    const createSchema = createUserFormSchema('create');
    const createRes = createSchema.safeParse({
      ...createUserFormDefaultValues('create'),
      username: '  carol.ops  ',
      displayName: ' Carol ',
      telegramId: ' @carol ',
      includeInitialSub: true,
      subName: ' phone ',
      subLimitGiB: '0',
      subExpireDate: '2027-06-01',
      subChainIds: [2, 3],
      subNote: ' Primary ',
    });
    expect(createRes.success).toBe(true);
    if (createRes.success) {
      expect(buildCreateUserPayload(createRes.data)).toEqual({
        username: 'carol.ops',
        display_name: 'Carol',
        telegram_id: '@carol',
        status: 'active',
        note: '',
        initial_subscription: {
          name: 'phone',
          status: 'active',
          traffic_limit_bytes: 0,
          traffic_reset_strategy: 'none',
          chain_ids: [2, 3],
          note: 'Primary',
          expire_at: '2027-06-01T00:00:00Z',
        },
      });
    }

    const editDefaults = createUserFormDefaultValues('edit', SAMPLE_USER);
    const editRes = createUserFormSchema('edit').safeParse({
      ...editDefaults,
      note: 'Updated note',
    });
    expect(editRes.success).toBe(true);
    if (editRes.success) {
      expect(buildPatchUserPayload(editRes.data, SAMPLE_USER)).toEqual({
        note: 'Updated note',
      });
    }
  });
});
