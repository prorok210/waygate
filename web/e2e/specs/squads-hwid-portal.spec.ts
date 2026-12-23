import type { Schemas } from '../../src/api/types';
import { selectRadixOption } from '../fixtures/radix-select';
import { buildCreateUserPayload } from '../fixtures/test-data';
import { ApiTestClient, expect, loginViaAPI, test } from '../fixtures/waygated-harness';

test.describe('PR-11 Access Groups, Bulk Ops, HWID, Portal & Search', () => {
  test('manages access groups, bulk updates, HWID enforcement, portal deep links, and command palette search', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated();

    const api = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);

    // Configure safe page metadata so response headers are populated deterministically.
    await api.put('/api/v1/settings/subscription-page', {
      title: 'Waygate E2E',
      subtitle: 'Cluster portal',
      announcement: 'Maintenance window UTC 02:00',
      announce_url: 'https://status.example.com/notice',
      support_url: 'https://support.example.com/help',
      default_lang: 'en',
      default_theme: 'system',
      enabled_apps: ['happ', 'v2rayng', 'v2raytun', 'hiddify', 'streisand', 'clash', 'singbox'],
      custom_template_enabled: false,
      custom_template_html: '',
    });

    await page.context().addCookies(api.toPlaywrightCookies());

    // 1. Create an Access Group via the Subscriptions -> Access Groups UI tab.
    await page.goto(`${isolated.baseURL}/subscriptions?tab=groups`);
    await page.getByRole('button', { name: 'New Access Group' }).first().click();
    await page.getByLabel(/Group Name/i).fill('e2e-squad');
    await page.getByLabel(/Description/i).fill('Reusable group for E2E');
    await page.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByRole('heading', { name: 'e2e-squad' })).toBeVisible();

    const groupsResp = await api.get<{ items: Schemas['AccessGroupDTO'][] }>('/api/v1/access-groups');
    const group = groupsResp.items.find((g) => g.name === 'e2e-squad');
    expect(group).toBeDefined();

    // 2. Create a user + two subscriptions (first assigned to e2e-squad with enforce HWID limit 1).
    const user = await api.post<Schemas['UserDTO']>(
      '/api/v1/users',
      buildCreateUserPayload({ username: 'squad-user', display_name: 'Squad User' }),
    );
    const sub1 = await api.post<Schemas['SubscriptionDTO']>('/api/v1/subscriptions', {
      user_id: user.id,
      name: 'phone-main',
      status: 'active',
      traffic_limit_bytes: 0,
      traffic_reset_strategy: 'none',
      access_group_id: group!.id,
      max_devices: 1,
      hwid_mode: 'enforce',
      chain_ids: [],
      note: '',
    });
    await api.post<Schemas['SubscriptionDTO']>('/api/v1/subscriptions', {
      user_id: user.id,
      name: 'laptop-spare',
      status: 'active',
      traffic_limit_bytes: 0,
      traffic_reset_strategy: 'none',
      access_group_id: null,
      max_devices: 0,
      hwid_mode: 'off',
      chain_ids: [],
      note: '',
    });

    // 3. Delete protection: assigned access group returns 409 conflict.
    await page.reload();
    await page.getByRole('button', { name: 'Delete' }).click();
    const deleteDialog = page.getByRole('alertdialog');
    await deleteDialog.getByRole('button', { name: 'Delete' }).click();
    await expect(
      page.getByText(/Detach all subscriptions from this access group before deleting it\./i),
    ).toBeVisible();
    await deleteDialog.getByRole('button', { name: 'Cancel' }).click();

    // 4. Bulk select both subscriptions on the main tab and assign e2e-squad atomically.
    await page.goto(`${isolated.baseURL}/subscriptions`);
    await expect(page.getByText('phone-main', { exact: true })).toBeVisible();
    await expect(page.getByText('laptop-spare', { exact: true })).toBeVisible();
    await page.getByLabel('Select all visible subscriptions').check();
    await expect(page.getByText(/2 selected/i)).toBeVisible();
    await page.getByRole('button', { name: 'Assign Group' }).click();
    const bulkDialog = page.getByRole('dialog');
    await selectRadixOption(page, bulkDialog.getByRole('combobox'), String(group!.id));
    await bulkDialog.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByText(/Updated 2 subscriptions/i)).toBeVisible();

    // 5. Subscription fetch enforces HWID limit & exposes safe response headers.
    const rawHWID1 = 'e2e-device-alpha-secret-token';
    const rawHWID2 = 'e2e-device-beta-secret-token';
    const subFetchUrl = `${isolated.subUrl}/sub/${sub1.sub_token}`;

    const resp1 = await fetch(`${subFetchUrl}?format=vless`, {
      headers: {
        'X-HWID': rawHWID1,
        'User-Agent': 'Happ/1.0',
        Host: 'untrusted.invalid',
      },
    });
    expect(resp1.status).toBe(200);
    expect(resp1.headers.get('x-robots-tag')).toBe('noindex, nofollow');
    expect(resp1.headers.get('support-url')).toBe('https://support.example.com/help');
    expect(resp1.headers.get('announce-url')).toBe('https://status.example.com/notice');
    expect(resp1.headers.get('announce') ?? '').toMatch(/^base64:/);
    expect(resp1.headers.get('profile-web-page-url') ?? '').not.toContain('untrusted.invalid');

    const resp2 = await fetch(`${subFetchUrl}?format=vless`, {
      headers: { 'X-HWID': rawHWID2, 'User-Agent': 'Hiddify/2.0' },
    });
    expect(resp2.status).toBe(403);

    // HTML portal exposes 1-tap deep-link import buttons.
    const htmlResp = await fetch(`${subFetchUrl}?format=html`);
    expect(htmlResp.status).toBe(200);
    const html = await htmlResp.text();
    for (const label of ['Happ', 'Hiddify', 'v2rayTun', 'Streisand', 'Clash Verge / Mihomo', 'sing-box']) {
      expect(html).toContain(label);
    }

    // 6. Delivery Drawer displays bound device prefix (never raw HWID) and revoking frees the slot.
    await page.goto(`${isolated.baseURL}/subscriptions?user_id=${user.id}&sub=${sub1.id}`);
    const devicesSection = page.getByRole('region', { name: 'Bound HWID devices' });
    await expect(devicesSection.getByText('Bound Devices (1 / 1)')).toBeVisible();
    expect(await devicesSection.textContent()).not.toContain(rawHWID1);
    await devicesSection.getByRole('button', { name: 'Revoke' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke' }).click();
    await expect(devicesSection.getByText('Bound Devices (0 / 1)')).toBeVisible();

    const resp2AfterRevoke = await fetch(`${subFetchUrl}?format=vless`, {
      headers: { 'X-HWID': rawHWID2, 'User-Agent': 'Hiddify/2.0' },
    });
    expect(resp2AfterRevoke.status).toBe(200);

    // 7. CommandPalette uses server-side /api/v1/search.
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await page.keyboard.press('ControlOrMeta+k');
    const combo = page.getByRole('combobox', { name: 'Search routes, commands, or cluster entities' });
    await combo.fill('phone-main');
    await expect(page.getByRole('option', { name: /phone-main/ })).toBeVisible();
  });
});
