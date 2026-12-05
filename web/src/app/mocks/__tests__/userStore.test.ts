import { afterEach, describe, expect, it } from 'vitest';
import { resetMockState } from '../handlers';
import {
  createMockSubscription,
  createMockUser,
  deleteMockSubscription,
  deleteMockUser,
  getMockUserDetail,
  listMockSubscriptions,
  listMockUsers,
  patchMockUser,
} from '../userStore';

describe('MSW userStore', () => {
  afterEach(() => {
    resetMockState();
  });

  it('persists user create, patch, subscription add, and cascaded user delete', () => {
    expect(listMockUsers()).toHaveLength(3);

    const dup = createMockUser({ username: 'alice' });
    expect(dup.conflict).toBe('username already exists');

    const created = createMockUser({
      username: 'elena',
      display_name: 'Elena Ops',
      initial_subscription: { name: 'laptop', traffic_limit_bytes: 50 * 1024 ** 3 },
    });
    expect(created.user?.id).toBeGreaterThan(3);
    expect(created.user?.subscriptions_count).toBe(1);
    expect(listMockUsers()).toHaveLength(4);

    const patched = patchMockUser(created.user!.id, { status: 'disabled', display_name: 'Elena V.' });
    expect(patched.user?.status).toBe('disabled');
    expect(getMockUserDetail(created.user!.id)?.display_name).toBe('Elena V.');

    const addedSub = createMockSubscription({ user_id: created.user!.id, name: 'phone' });
    expect(addedSub.user_id).toBe(created.user!.id);
    expect(getMockUserDetail(created.user!.id)?.subscriptions).toHaveLength(2);

    expect(deleteMockSubscription(addedSub.id)).toBe(true);
    expect(getMockUserDetail(created.user!.id)?.subscriptions).toHaveLength(1);

    expect(deleteMockUser(created.user!.id)).toBe(true);
    expect(getMockUserDetail(created.user!.id)).toBeNull();
    expect(listMockSubscriptions({ userId: created.user!.id })).toHaveLength(0);
  });
});
