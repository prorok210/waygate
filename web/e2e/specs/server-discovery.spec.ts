import type { Page } from '@playwright/test';
import { selectRadixOption, selectRadixOptionByLabel } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { ApiTestClient, expect, loginViaAPI, test } from '../fixtures/waygated-harness';

async function attachErrorGuards(page: Page): Promise<() => void> {
  const errors: string[] = [];
  const onPageError = (err: Error) => errors.push(`pageerror: ${err.message}`);
  const onConsole = (msg: { type: () => string; text: () => string; location: () => { url: string } }) => {
    if (msg.type() !== 'error') return;
    if (
      msg.text() === 'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
      msg.location().url.endsWith('/api/v1/auth/me')
    ) {
      return;
    }
    errors.push(`console.error: ${msg.text()}`);
  };
  page.on('pageerror', onPageError);
  page.on('console', onConsole);
  return () => {
    page.off('pageerror', onPageError);
    page.off('console', onConsole);
    expect(errors, `Unexpected browser errors:\n${errors.join('\n')}`).toEqual([]);
  };
}

test.describe('Server Discovery & Cloud VM Status (#223)', () => {
  test('discovers servers in AddNodeDrawer with Find by IP, displays live Cloud VM card, handles IP drift sync, and skips non-discovery providers', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated({ withExamplePlugins: true });
    const verifyClean = await attachErrorGuards(page);

    try {
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await page.context().addCookies(api.toPlaywrightCookies());

      // Seed a DNS provider (can_discover_servers=false) and verify /servers returns 400 discovery_unsupported.
      const cfDnsProv = await api.post<{ id: number; name: string }>('/api/v1/providers', {
        name: uniqueSuffix('cf-nodisc'),
        kind: 'cloudflare',
        config: { api_token: 'example-cloudflare-token' },
      });

      await expect(api.get(`/api/v1/providers/${cfDnsProv.id}/servers`)).rejects.toMatchObject({
        status: 400,
        code: 'discovery_unsupported',
      });

      // 1. Create example-vm provider via /providers/new card and confirm Server Discovery capability badge.
      await page.goto(`${isolated.baseURL}/providers`);
      await page.getByRole('button', { name: 'Add Provider' }).click();
      await expect(page).toHaveURL(/\/providers\/new$/);

      const exampleCard = page.getByTestId('provider-catalog-card-example-vm');
      await expect(exampleCard).toBeVisible();
      await expect(exampleCard.getByText('Server Discovery')).toBeVisible();
      await exampleCard.getByRole('button', { name: 'Create', exact: true }).click();

      const provDialog = page.getByRole('dialog');
      await expect(provDialog).toBeVisible();

      const exampleProvName = uniqueSuffix('example-cloud');
      await provDialog.locator('#add-prov-name').fill(exampleProvName);
      await expect(provDialog.getByText('Server Discovery')).toBeVisible();
      await provDialog.locator('#provider-field-api_token').fill('example-e2e-token');
      await provDialog.getByRole('button', { name: 'Create Provider' }).click();
      await expect(provDialog).toBeHidden();
      await expect(page).toHaveURL(/\/providers$/);
      await expect(page.getByRole('table').getByText(exampleProvName)).toBeVisible();

      // 2. Open AddNodeDrawer, enter RFC public IP matching ex-srv-1 (198.51.100.10), pick provider, and Find by IP.
      await page.goto(`${isolated.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      const nodeDialog = page.getByRole('dialog');
      await expect(nodeDialog).toBeVisible();
      const directMode = nodeDialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }

      const nodeName = uniqueSuffix('disc-node');
      await nodeDialog.locator('#add-node-name').fill(nodeName);
      await nodeDialog.locator('#add-node-agent-addr').fill(isolated.agentAddr);
      await nodeDialog.locator('#add-node-wg-ip').fill(RFC_NODES.alpha.wg_ip);
      await nodeDialog.locator('#add-node-domain').fill(`${nodeName}.example.com`);
      await nodeDialog.locator('#add-node-ipv4').fill('198.51.100.10');
      await nodeDialog.locator('#add-node-ipv6').fill('2001:db8::10');

      const ipProviderSelect = nodeDialog.locator('#add-node-ip-provider');
      await ipProviderSelect.scrollIntoViewIfNeeded();
      await selectRadixOptionByLabel(page, ipProviderSelect, exampleProvName);

      const picker = nodeDialog.getByTestId('add-node-server-discovery');
      await expect(picker).toBeVisible();
      await picker.getByRole('button', { name: 'Select server from provider' }).click();
      await expect(picker.getByText('Matches node IP')).toBeVisible();

      await picker.getByRole('button', { name: 'Find by IP' }).click();
      await expect(nodeDialog.locator('#add-ip-meta-server_id')).toHaveValue('ex-srv-1');

      // Expand Advanced options inside AddNodeDrawer and verify datacenter/location/primary_ip_id_* autofilled.
      await nodeDialog.getByRole('button', { name: /Advanced options/i }).click();
      await expect(nodeDialog.locator('#add-ip-meta-datacenter')).toHaveValue('eu-central-dc1');
      await expect(nodeDialog.locator('#add-ip-meta-home_location')).toHaveValue('eu-central');
      await expect(nodeDialog.locator('#add-ip-meta-primary_ip_id_ipv4')).toHaveValue('ex-ipv4-100');
      await expect(nodeDialog.locator('#add-ip-meta-primary_ip_id_ipv6')).toHaveValue('ex-ipv6-100');

      const createResponsePromise = page.waitForResponse(
        (res) => res.url().includes('/api/v1/nodes') && res.request().method() === 'POST',
      );
      await nodeDialog.getByRole('button', { name: 'Create Node' }).click();
      const createResp = await createResponsePromise;
      expect(createResp.status()).toBe(201);
      const createdNode = (await createResp.json()) as { id: number };
      await expect(nodeDialog).toBeHidden();

      // 3. Open NodeDetailPage IP & Providers tab -> live Cloud VM card shows Running and synced IPs.
      await page.goto(`${isolated.baseURL}/nodes/${createdNode.id}?tab=ip`);
      const cloudCard = page.getByTestId('node-cloud-status-card');
      await expect(cloudCard).toBeVisible();
      await expect(cloudCard.getByText('example-eu-edge-1')).toBeVisible();
      await expect(cloudCard.getByText('Running')).toBeVisible();
      await expect(cloudCard.getByText('Node public IP differs from provider VM')).toHaveCount(0);

      // 4. Switch bound server to ex-srv-2 (off, 203.0.113.200) -> save -> drift banner appears -> Sync IP clears drift.
      const tabPicker = page.getByTestId('node-ip-tab-server-discovery');
      await expect(tabPicker).toBeVisible();
      await tabPicker.getByRole('button', { name: 'Select server from provider' }).click();
      await selectRadixOption(page, tabPicker.locator('#node-ip-tab-server-picker'), 'ex-srv-2');
      await expect(page.locator('#node-ip-meta-server_id')).toHaveValue('ex-srv-2');
      await page.getByRole('button', { name: 'Save Bindings' }).click();

      await expect(cloudCard.getByText('example-us-edge-2')).toBeVisible();
      await expect(cloudCard.getByText('Off')).toBeVisible();
      await expect(cloudCard.getByText('Node public IP differs from provider VM')).toBeVisible();

      const patchRespPromise = page.waitForResponse(
        (res) => res.url().endsWith(`/api/v1/nodes/${createdNode.id}`) && res.request().method() === 'PATCH',
      );
      await cloudCard.getByRole('button', { name: 'Sync IP from provider' }).click();
      const patchResp = await patchRespPromise;
      expect(patchResp.status()).toBe(200);

      await expect(cloudCard.getByText('Node public IP differs from provider VM')).toHaveCount(0);

      // 5. Unbinding VM provider hides Cloud card and stops calling /provider-info.
      let providerInfoCalls = 0;
      const listener = (req: { url: () => string }) => {
        if (req.url().endsWith(`/api/v1/nodes/${createdNode.id}/provider-info`)) {
          providerInfoCalls++;
        }
      };
      await selectRadixOption(page, page.locator('#node-ip-provider'), '');
      await page.getByRole('button', { name: 'Save Bindings' }).click();
      await expect(cloudCard).toHaveCount(0);

      page.on('request', listener);
      await page.reload();
      await page.locator('#node-ip-provider').waitFor({ state: 'visible' });
      expect(providerInfoCalls).toBe(0);
      page.off('request', listener);
    } finally {
      verifyClean();
      await isolated.stop();
    }
  });

  test('Sprintbox official API provider supports Server Discovery, Find by IP, Cloud VM card, Reboot VM, and manual IP rotation', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated();
    const verifyClean = await attachErrorGuards(page);

    try {
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await page.context().addCookies(api.toPlaywrightCookies());

      // 1. Verify Sprintbox catalog card capabilities and create provider with AUTH-LOGIN + AUTH-KEY.
      await page.goto(`${isolated.baseURL}/providers/new`);
      const sbCard = page.getByTestId('provider-catalog-card-sprintbox');
      await expect(sbCard).toBeVisible();
      await expect(sbCard.getByText('Server Discovery')).toBeVisible();
      await expect(sbCard.getByText('Reboot VM')).toBeVisible();
      await expect(sbCard.getByText('Manual IP Input')).toBeVisible();
      await expect(sbCard.getByText('Allocate IP')).toHaveCount(0);

      await sbCard.getByRole('button', { name: 'Create', exact: true }).click();
      const provDialog = page.getByRole('dialog');
      await expect(provDialog.getByTestId('sprintbox-credentials-note')).toBeVisible();

      const sbProvName = uniqueSuffix('sprintbox-e2e');
      await provDialog.locator('#add-prov-name').fill(sbProvName);
      await provDialog.locator('#provider-field-auth_login').fill('a123456');
      await provDialog.locator('#provider-field-auth_key').fill('synthetic-sprintbox-key');

      const createProvRespPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/providers') && res.request().method() === 'POST',
      );
      await provDialog.getByRole('button', { name: 'Create Provider' }).click();
      const createProvResp = await createProvRespPromise;
      expect(createProvResp.status()).toBe(201);
      const createdProv = (await createProvResp.json()) as { id: number; name: string };
      await expect(provDialog).toBeHidden();

      // Mock upstream Sprintbox server list, provider-info, and reboot responses in the browser layer
      // (production waygated enforces SSRF validation rejecting loopback base_url).
      const sprintboxBoxes = [
        {
          id: 'box-4869',
          name: 'debian12-32gb-2gb-1core',
          status: 'running',
          server_type: 'box32_2gb_1core',
          public_ipv4: '198.51.100.117',
          public_ipv6: '2001:db8::4:30',
        },
        {
          id: 'box-5467',
          name: 'debian12-32gb-2gb-2core',
          status: 'stopped',
          server_type: 'box32_2gb_2cores',
          public_ipv4: '203.0.113.90',
        },
      ];
      await page.route(`**/api/v1/providers/${createdProv.id}/servers*`, async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ items: sprintboxBoxes }),
        });
      });

      // 2. Open AddNodeDrawer, enter IPv4 matching box-4869, select Sprintbox, and Find by IP.
      await page.goto(`${isolated.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      const nodeDialog = page.getByRole('dialog');
      await expect(nodeDialog).toBeVisible();
      const directMode = nodeDialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }

      const nodeName = uniqueSuffix('sb-node');
      await nodeDialog.locator('#add-node-name').fill(nodeName);
      await nodeDialog.locator('#add-node-agent-addr').fill(isolated.agentAddr);
      await nodeDialog.locator('#add-node-wg-ip').fill(RFC_NODES.beta.wg_ip);
      await nodeDialog.locator('#add-node-domain').fill(`${nodeName}.example.com`);
      await nodeDialog.locator('#add-node-ipv4').fill('198.51.100.117');
      await nodeDialog.locator('#add-node-ipv6').fill('2001:db8::4:30');

      const ipProviderSelect = nodeDialog.locator('#add-node-ip-provider');
      await ipProviderSelect.scrollIntoViewIfNeeded();
      await selectRadixOptionByLabel(page, ipProviderSelect, sbProvName);

      const picker = nodeDialog.getByTestId('add-node-server-discovery');
      await expect(picker).toBeVisible();
      await picker.getByRole('button', { name: 'Select server from provider' }).click();
      await expect(picker.getByText('Matches node IP')).toBeVisible();
      await picker.getByRole('button', { name: 'Find by IP' }).click();
      await expect(nodeDialog.locator('#add-ip-meta-server_id')).toHaveValue('box-4869');

      const createNodePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/nodes') && res.request().method() === 'POST',
      );
      await nodeDialog.getByRole('button', { name: 'Create Node' }).click();
      const createNodeResp = await createNodePromise;
      expect(createNodeResp.status()).toBe(201);
      const createdNode = (await createNodeResp.json()) as { id: number };
      await expect(nodeDialog).toBeHidden();

      let rebootRequests = 0;
      await page.route(`**/api/v1/nodes/${createdNode.id}/provider-info`, async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            node_id: createdNode.id,
            supported: true,
            provider_id: createdProv.id,
            provider_name: sbProvName,
            provider_kind: 'sprintbox',
            server_id: 'box-4869',
            server: sprintboxBoxes[0],
            ipv4_drift: false,
            ipv6_drift: false,
            node_public_ipv4: '198.51.100.117',
            node_public_ipv6: '2001:db8::4:30',
          }),
        });
      });
      await page.route(`**/api/v1/nodes/${createdNode.id}/reboot`, async (route) => {
        rebootRequests++;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            node_id: createdNode.id,
            server_id: 'box-4869',
            action_id: 'a7890c4b-7a75-480f-b7fd-014272728ac0',
            status: 'finished',
            rebooted: true,
          }),
        });
      });

      // 3. Open NodeDetailPage IP & Providers tab -> verify Cloud VM card, Reboot VM action, and manual-only Change IP.
      await page.goto(`${isolated.baseURL}/nodes/${createdNode.id}?tab=ip`);
      const cloudCard = page.getByTestId('node-cloud-status-card');
      await expect(cloudCard).toBeVisible();
      await expect(cloudCard.getByText('debian12-32gb-2gb-1core')).toBeVisible();
      await expect(cloudCard.getByText('#box-4869')).toBeVisible();
      await expect(cloudCard.getByText('box32_2gb_1core')).toBeVisible();
      await expect(cloudCard.getByText('Running')).toBeVisible();

      await page.getByRole('button', { name: 'Reboot VM' }).click();
      const rebootDialog = page.getByRole('alertdialog');
      await expect(rebootDialog).toBeVisible();
      await rebootDialog.getByRole('button', { name: 'Reboot VM' }).click();
      await expect(rebootDialog).toBeHidden();
      expect(rebootRequests).toBe(1);

      await page.getByRole('button', { name: 'Change IP', exact: true }).click();
      const changeIpDialog = page.getByRole('dialog');
      await expect(changeIpDialog.locator('#change-ip-new-ipv4')).toBeVisible();
      await expect(changeIpDialog.getByRole('radio', { name: 'Via Provider (Auto)' })).toHaveCount(0);
    } finally {
      verifyClean();
      await isolated.stop();
    }
  });
});
