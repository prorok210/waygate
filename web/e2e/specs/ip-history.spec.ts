import type { Schemas } from '../../src/api/types';
import { uniqueSuffix } from '../fixtures/test-data';
import { apiSeed, expect, test } from '../fixtures/waygated-harness';

test.describe('Persisted subscription IP history log', () => {
  test.beforeEach(async ({ resetState }) => {
    await resetState();
  });

  test('persists observed client IPs across disconnect and displays them in UserDetailPage and SubscriptionDeliveryDrawer', async ({
    api,
    harness,
    mockAgent,
    page,
  }) => {
    test.setTimeout(60_000);
    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('ip-hist-node'),
      public_domain: 'ip-hist.example.com',
      public_ipv4: '198.51.100.51',
      public_ipv6: '2001:db8::51',
    });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: uniqueSuffix('ip-hist-chain'),
      egress_mode: 'direct',
      entry_port: 0,
    });
    const user = await apiSeed.createUser(api, { username: uniqueSuffix('hist_user') });
    const sub = await apiSeed.createSubscription(api, user.id, {
      name: 'phone',
      chain_ids: [chain.id],
    });

    const nowSec = Math.floor(Date.now() / 1000);
    await mockAgent.setOptions({
      userOnlineIps: [{ email: sub.xray_email, ip: '198.51.100.72', last_seen: nowSec }],
    });

    // Wait for waygated collector cycle to persist the observation.
    await expect
      .poll(
        async () => {
          const hist = await api.get<Schemas['SubscriptionIPHistoryListResponse']>(
            `/api/v1/subscriptions/${sub.id}/ip-history`,
          );
          return hist.items.map((item) => item.ip);
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toContain('198.51.100.72');

    // Clear live online IPs (client disconnects) -> persisted history must survive!
    await mockAgent.setOptions({ userOnlineIps: [] });
    await expect
      .poll(
        async () => {
          const hist = await api.get<Schemas['SubscriptionIPHistoryListResponse']>(
            `/api/v1/subscriptions/${sub.id}/ip-history`,
          );
          return hist.items[0]?.online ?? true;
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(false);

    await page.context().addCookies(api.toPlaywrightCookies());
    await page.goto(`${harness.baseURL}/users/${user.id}`);

    const userHistory = page.getByTestId('user-ip-history');
    await expect(userHistory).toBeVisible();
    await expect(userHistory.getByText('198.51.100.72')).toBeVisible();
    await expect(userHistory.getByText(node.name)).toBeVisible();

    await page.getByRole('button', { name: 'Delivery & QR' }).click();
    const subHistory = page.getByTestId('subscription-ip-history');
    await expect(subHistory).toBeVisible();
    await expect(subHistory.getByText('198.51.100.72')).toBeVisible();
  });
});
