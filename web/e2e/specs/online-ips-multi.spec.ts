import type { Schemas } from '../../src/api/types';
import { uniqueSuffix } from '../fixtures/test-data';
import { apiSeed, expect, test } from '../fixtures/waygated-harness';

test.describe('Multi-IP online tracking & SSE live updates', () => {
  test.beforeEach(async ({ resetState }) => {
    await resetState();
  });

  test('displays multiple simultaneous online IPs on UserDetailPage and SubscriptionDeliveryDrawer', async ({
    api,
    harness,
    mockAgent,
    page,
  }) => {
    test.setTimeout(60_000);
    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('multi-ip-node'),
      public_domain: 'multi-ip.example.com',
      public_ipv4: '198.51.100.41',
      public_ipv6: '2001:db8::41',
    });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: uniqueSuffix('multi-ip-chain'),
      egress_mode: 'direct',
      entry_port: 0,
    });
    const user = await apiSeed.createUser(api, { username: uniqueSuffix('multi_ip_user') });
    const sub = await apiSeed.createSubscription(api, user.id, {
      name: 'workstation',
      chain_ids: [chain.id],
    });

    const nowSec = Math.floor(Date.now() / 1000);
    await mockAgent.setOptions({
      userOnlineIps: [
        { email: sub.xray_email, ip: '198.51.100.72', last_seen: nowSec },
        { email: sub.xray_email, ip: '203.0.113.44', last_seen: nowSec - 5 },
      ],
    });

    await expect
      .poll(
        async () => {
          const detail = await api.get<Schemas['UserDetailDTO']>(`/api/v1/users/${user.id}`);
          return detail.online_ips ?? [];
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toEqual(['198.51.100.72', '203.0.113.44']);

    await page.context().addCookies(api.toPlaywrightCookies());
    await page.goto(`${harness.baseURL}/users/${user.id}`);

    await expect(page.getByText('198.51.100.72').first()).toBeVisible();
    await expect(page.getByText('203.0.113.44').first()).toBeVisible();

    // Open Subscription Delivery Drawer and confirm both online IPs appear there too.
    await page.getByRole('button', { name: 'Delivery & QR' }).click();
    const drawerOnlineIps = page.getByRole('dialog').getByRole('region', { name: 'Online IPs' });
    await expect(drawerOnlineIps.getByText('198.51.100.72')).toBeVisible();
    await expect(drawerOnlineIps.getByText('203.0.113.44')).toBeVisible();
  });
});
