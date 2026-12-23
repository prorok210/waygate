import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  buildCreateSubscriptionPayload,
  buildPatchSubscriptionPayload,
  createSubscriptionFormDefaultValues,
  createSubscriptionFormSchema,
} from './subscription.schema';

const SAMPLE_SUB: Schemas['SubscriptionDTO'] = {
  id: 5,
  user_id: 1,
  username: 'alice.ops',
  user_display_name: 'Alice Vance',
  user_status: 'active',
  name: 'laptop',
  status: 'active',
  sub_token: 'tok_example_05',
  sub_url: 'https://sub.example.com/sub/tok_example_05',
  vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
  xray_email: 'alice.ops/laptop',
  traffic_limit_bytes: 50 * 1024 ** 3,
  traffic_used_bytes: 10 * 1024 ** 3,
  traffic_reset_strategy: 'month',
  last_reset_at: null,
  expire_at: '2027-01-15T00:00:00Z',
  chain_ids: [1],
  chains: [],
  note: 'Primary laptop',
  created_at: '2026-10-01T00:00:00Z',
  updated_at: '2026-10-01T00:00:00Z',
};

describe('subscription.schema', () => {
  it('validates userId, slashes, byte length, limitGiB, and expireDate in create mode', () => {
    const schema = createSubscriptionFormSchema('create');
    const defaults = createSubscriptionFormDefaultValues('create');

    const bad = schema.safeParse({
      ...defaults,
      userIdStr: '',
      name: 'bad/name',
      limitGiB: '',
      expiryMode: 'set',
      expireDate: 'not-a-date',
    });
    expect(bad.success).toBe(false);
    if (!bad.success) {
      const byField = Object.fromEntries(bad.error.issues.map((i) => [i.path[0], i.message]));
      expect(byField).toEqual({
        userIdStr: 'selectUser',
        name: 'nameSlashes',
        limitGiB: 'limitEmpty',
        expireDate: 'expireInvalid',
      });
    }

    const tooLong = schema.safeParse({
      ...defaults,
      userIdStr: '1',
      name: 'a'.repeat(65),
      limitGiB: '-10',
    });
    expect(tooLong.success).toBe(false);
    if (!tooLong.success) {
      const byField = Object.fromEntries(tooLong.error.issues.map((i) => [i.path[0], i.message]));
      expect(byField).toEqual({
        name: 'nameLength',
        limitGiB: 'limitInvalid',
      });
    }
  });

  it('builds create payload and sparse edit patch preserving untouched vs clear vs set expire_at', () => {
    const createValues = {
      ...createSubscriptionFormDefaultValues('create', null, 7),
      name: '  phone  ',
      limitGiB: '0',
      expiryMode: 'set' as const,
      expireDate: '2027-06-01',
      selectedChainIds: [2],
      note: '  Mobile  ',
    };
    expect(createSubscriptionFormSchema('create').safeParse(createValues).success).toBe(true);
    expect(buildCreateSubscriptionPayload(createValues)).toEqual({
      user_id: 7,
      name: 'phone',
      status: 'active',
      traffic_limit_bytes: 0,
      traffic_reset_strategy: 'none',
      access_group_id: null,
      max_devices: 0,
      hwid_mode: 'off',
      chain_ids: [2],
      note: 'Mobile',
      expire_at: '2027-06-01T00:00:00Z',
    });

    const editDefaults = createSubscriptionFormDefaultValues('edit', SAMPLE_SUB);
    const untouchedPatch = buildPatchSubscriptionPayload(
      { ...editDefaults, note: 'Updated' },
      SAMPLE_SUB,
      editDefaults.limitGiB,
      editDefaults.selectedChainIds,
    );
    expect(untouchedPatch).toEqual({ note: 'Updated' });
    expect(Object.prototype.hasOwnProperty.call(untouchedPatch, 'expire_at')).toBe(false);

    const clearPatch = buildPatchSubscriptionPayload(
      { ...editDefaults, expiryMode: 'clear', expireDate: '', resetTraffic: true },
      SAMPLE_SUB,
      editDefaults.limitGiB,
      editDefaults.selectedChainIds,
    );
    expect(clearPatch).toEqual({ expire_at: null, reset_traffic: true });
  });
});
