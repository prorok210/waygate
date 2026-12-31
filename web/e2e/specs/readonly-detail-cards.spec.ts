import { buildCreateAdminPayload, uniqueSuffix } from '../fixtures/test-data';
import {
  ApiTestClient,
  apiSeed,
  expect,
  expectToast,
  loginViaAPI,
  stepUpViaAPI,
  test,
} from '../fixtures/waygated-harness';

test.describe('Read-only entity detail cards & deep-links', () => {
  test('opens read-only detail cards, deep-links from Chain route egress to specific Gateway card, transitions to Edit, and respects Viewer RBAC', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    await stepUpViaAPI(api, harness.adminPassword);

    try {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('ro-node'),
        public_domain: 'ro-node.example.com',
        public_ipv4: '198.51.100.41',
      });
      const gateway = await apiSeed.createGateway(api, 'vless', {
        name: uniqueSuffix('ro-gw'),
        host: '203.0.113.41',
      });
      const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: uniqueSuffix('ro-chain'),
        label: 'Read-only E2E Chain',
        egress_mode: 'gateway',
        gateway_id: gateway.id,
      });
      const provider = await apiSeed.createProvider(
        api,
        {
          name: uniqueSuffix('ro-cf'),
          kind: 'cloudflare',
          config: { api_token: 'synthetic-readonly-cf-token' },
        },
        harness.adminPassword,
      );
      const routingProfile = await api.post<{ id: number; name: string }>('/api/v1/routing-profiles', {
        name: uniqueSuffix('ro-rp'),
        description: 'Read-only E2E routing profile',
        core_type: 'xray',
        enabled: true,
        rules: [
          {
            name: 'Direct ads block',
            action: 'block',
            domains: ['geosite:category-ads'],
          },
        ],
      });
      const accessGroup = await api.post<{ id: number; name: string }>('/api/v1/access-groups', {
        name: uniqueSuffix('ro-ag'),
        description: 'Read-only E2E access group',
        default_traffic_limit_bytes: 0,
        default_reset_strategy: 'none',
        chain_ids: [chain.id],
      });

      await page.context().addCookies(api.toPlaywrightCookies());

      // 1. Chains: row click opens read-only ChainDetailDrawer (stays on /chains).
      await page.goto('/chains');
      await page.locator('tbody tr', { hasText: chain.name }).click();
      const chainDialog = page.getByRole('dialog');
      await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
      await expect(page).toHaveURL(/\/chains$/);
      await expect(chainDialog).toContainText(chain.name);
      await expect(chainDialog).toContainText(node.name);
      await expect(chainDialog).toContainText(gateway.name);

      // 2. Clicking the egress gateway inside ChainDetailDrawer deep-links directly to that Gateway's detail card.
      await chainDialog.getByRole('link', { name: new RegExp(gateway.name) }).click();
      await expect(page).toHaveURL(new RegExp(`/gateways\\?gateway=${gateway.id}$`));
      const gwDialog = page.getByRole('dialog');
      await expect(page.getByTestId('gateway-detail-drawer')).toBeVisible();
      await expect(gwDialog).toContainText(gateway.name);
      await expect(gwDialog).toContainText(chain.name);

      // 3. Edit button transitions smoothly from read-only GatewayDetailDrawer to GatewayFormDrawer.
      await page.getByTestId('gateway-detail-edit-button').click();
      const editGwDialog = page.getByRole('dialog');
      await expect(editGwDialog.locator('#gw-name')).toHaveValue(gateway.name);
      const renamedGw = `${gateway.name}-edited`;
      await editGwDialog.locator('#gw-name').fill(renamedGw);
      await editGwDialog.getByRole('button', { name: 'Save Gateway' }).click();
      await expectToast(page, new RegExp(`Gateway ${renamedGw} updated`));
      await expect(page.locator('table').getByText(renamedGw)).toBeVisible();

      // 4. DNS Providers: row click opens ProviderDetailDrawer without exposing secret, Edit transitions cleanly.
      await page.goto('/settings?tab=dns');
      await page.locator('tbody tr', { hasText: provider.name }).click();
      const providerDialog = page.getByRole('dialog');
      await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
      await expect(providerDialog).toContainText(provider.name);
      await expect(providerDialog).not.toContainText('synthetic-readonly-cf-token');
      await page.getByTestId('provider-detail-edit-button').click();
      await expect(page.getByRole('dialog').locator('#edit-prov-name')).toHaveValue(provider.name);
      await page.keyboard.press('Escape');

      // 4b. Direct row Edit button opens EditProviderDrawer without going through read-only card.
      await page
        .locator('tbody tr', { hasText: provider.name })
        .getByRole('button', { name: 'Edit' })
        .click();
      await expect(page.getByRole('dialog').locator('#edit-prov-name')).toHaveValue(provider.name);
      await page.keyboard.press('Escape');

      // 4c. Routing Profiles: clicking card opens RoutingProfileDetailDrawer, Edit transitions cleanly.
      await page.goto('/settings?tab=infrastructure&section=routing');
      await page.getByTestId(`routing-profile-row-${routingProfile.name}`).click();
      await expect(page.getByTestId('routing-profile-detail-drawer')).toBeVisible();
      await page.getByTestId('routing-profile-detail-edit-button').click();
      await expect(page.getByLabel(/Profile Name/i)).toHaveValue(routingProfile.name);
      await page.keyboard.press('Escape');

      // 4d. Access Groups: clicking card opens AccessGroupDetailDrawer, Edit transitions cleanly.
      await page.goto('/subscriptions?tab=groups');
      await page.locator('article', { hasText: accessGroup.name }).click();
      await expect(page.getByTestId('access-group-detail-drawer')).toBeVisible();
      await page.getByTestId('access-group-detail-edit-button').click();
      await expect(page.getByRole('dialog').getByLabel(/Group Name/i)).toHaveValue(accessGroup.name);
      await page.keyboard.press('Escape');

      // 5. Alert Rules: row click opens read-only AlertRuleDetailDrawer.
      await page.goto('/alerts?tab=rules');
      await page.locator('tbody tr').first().click();
      await expect(page.getByTestId('alert-rule-detail-drawer')).toBeVisible();
      await expect(page.getByTestId('alert-rule-detail-edit-button')).toBeVisible();
      await page.keyboard.press('Escape');

      // 6. Admins: row click opens read-only AdminDetailDrawer.
      await page.goto('/settings?tab=access&section=admins');
      await page.locator('tbody tr', { hasText: harness.adminUsername }).click();
      await expect(page.getByTestId('admin-detail-drawer')).toBeVisible();
      await page.keyboard.press('Escape');

      // 7. Viewer role: can open read-only cards across entities, sees zero Edit controls.
      const viewerPayload = buildCreateAdminPayload({ role: 'viewer' });
      const createdViewer = await api.post<{ id: number }>('/api/v1/admins', viewerPayload);
      try {
        const viewerApi = new ApiTestClient(harness.baseURL);
        await loginViaAPI(viewerApi, viewerPayload.username, viewerPayload.password);
        await page.context().clearCookies();
        await page.context().addCookies(viewerApi.toPlaywrightCookies());

        await page.goto('/chains');
        await page.locator('tbody tr', { hasText: chain.name }).click();
        await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
        await expect(page.getByTestId('chain-detail-edit-button')).toHaveCount(0);
        await page.keyboard.press('Escape');

        await page.goto(`/gateways?gateway=${gateway.id}`);
        await expect(page.getByTestId('gateway-detail-drawer')).toBeVisible();
        await expect(page.getByTestId('gateway-detail-edit-button')).toHaveCount(0);
        await page.keyboard.press('Escape');

        await page.goto('/alerts?tab=rules');
        await page.locator('tbody tr').first().click();
        await expect(page.getByTestId('alert-rule-detail-drawer')).toBeVisible();
        await expect(page.getByTestId('alert-rule-detail-edit-button')).toHaveCount(0);
      } finally {
        await api.delete(`/api/v1/admins/${createdViewer.id}`);
      }
    } finally {
      await api.post('/api/v1/auth/step-up/lock', {}).catch(() => undefined);
    }
  });
});
