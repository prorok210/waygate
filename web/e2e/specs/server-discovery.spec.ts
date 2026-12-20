import type { Page } from '@playwright/test';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { ApiTestClient, expect, expectToast, loginViaAPI, test } from '../fixtures/waygated-harness';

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

      // 2. Open AddNodeDrawer, bind provider via Bind Provider menu, select ex-srv-1 in searchable Combobox,
      //    verify IPv4/IPv6 are auto-filled and locked by the provider, and create the node.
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

      await nodeDialog.getByTestId('add-node-bind-provider-btn').click();
      await page.getByRole('menuitem', { name: new RegExp(exampleProvName) }).click();

      const picker = nodeDialog.getByTestId('add-node-server-discovery');
      await expect(picker).toBeVisible();
      const serverInput = picker.locator('#add-node-server-picker');
      await serverInput.click();
      await page.locator('[role="option"][data-option-value="ex-srv-1"]').click();
      await expect(picker).toContainText('example-eu-edge-1');
      await expect(picker).toContainText('198.51.100.10');

      // Expand Manual settings and verify public IPv4/IPv6 are filled and locked by the VM provider.
      await nodeDialog.getByTestId('node-settings-toggle').click();
      await expect(nodeDialog.locator('#add-node-ipv4')).toHaveValue('198.51.100.10');
      await expect(nodeDialog.locator('#add-node-ipv4')).toBeDisabled();
      await expect(nodeDialog.locator('#add-node-ipv6')).toHaveValue('2001:db8::10');
      await expect(nodeDialog.locator('#add-node-ipv6')).toBeDisabled();
      await nodeDialog.locator('#add-node-wg-ip').fill(RFC_NODES.alpha.wg_ip);
      await nodeDialog.locator('#add-node-domain').fill(`${nodeName}.example.com`);

      const createResponsePromise = page.waitForResponse(
        (res) => res.url().includes('/api/v1/nodes') && res.request().method() === 'POST',
      );
      await nodeDialog.getByRole('button', { name: 'Create Node' }).click();
      const createResp = await createResponsePromise;
      expect(createResp.status()).toBe(201);
      const createdNode = (await createResp.json()) as {
        id: number;
        ip_provider_id?: number;
        ip_provider_meta?: Record<string, string>;
      };
      expect(createdNode.ip_provider_meta?.server_id).toBe('ex-srv-1');
      expect(createdNode.ip_provider_meta?.datacenter).toBe('eu-central-dc1');
      expect(createdNode.ip_provider_meta?.home_location).toBe('eu-central');
      expect(createdNode.ip_provider_meta?.primary_ip_id_ipv4).toBe('ex-ipv4-100');
      expect(createdNode.ip_provider_meta?.primary_ip_id_ipv6).toBe('ex-ipv6-100');
      await expect(nodeDialog).toBeHidden();

      // 2b. Verify bound server ex-srv-1 is disabled in Add Node Combobox and rejected with 409 via API.
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      await expect(nodeDialog).toBeVisible();
      await nodeDialog.getByTestId('add-node-bind-provider-btn').click();
      await page.getByRole('menuitem', { name: new RegExp(exampleProvName) }).click();
      await nodeDialog.locator('#add-node-server-picker').click();
      const boundOption = page.locator('[role="option"][data-option-value="ex-srv-1"]');
      await expect(boundOption).toBeVisible();
      await expect(boundOption).toHaveAttribute('aria-disabled', 'true');
      await expect(boundOption).toContainText(nodeName);
      await page.keyboard.press('Escape');
      await nodeDialog.getByRole('button', { name: 'Cancel' }).click();
      const discardBtn = page.getByRole('button', { name: 'Discard Changes' });
      if (await discardBtn.isVisible().catch(() => false)) {
        await discardBtn.click();
      }
      await expect(nodeDialog).toBeHidden();

      const dupResp = await api.requestRaw('POST', '/api/v1/nodes', {
        name: uniqueSuffix('dup-srv-node'),
        agent_addr: isolated.secondaryAgentAddr,
        core_type: 'none',
        ip_provider_id: createdNode.ip_provider_id,
        ip_provider_meta: { server_id: 'ex-srv-1' },
      });
      expect(dupResp.status).toBe(409);

      // 3. Open NodeDetailPage IP & Providers tab -> live Cloud VM card shows Running and synced IPs.
      await page.goto(`${isolated.baseURL}/nodes/${createdNode.id}?tab=ip`);
      const cloudCard = page.getByTestId('node-cloud-status-card');
      await expect(cloudCard).toBeVisible();
      await expect(cloudCard.getByText('example-eu-edge-1')).toBeVisible();
      await expect(cloudCard.getByText('Running')).toBeVisible();
      await expect(cloudCard.getByText('Node public IP differs from provider VM')).toHaveCount(0);

      // 4. Enter Providers edit mode -> switch bound server to ex-srv-2 (off, 203.0.113.200) -> save -> drift banner appears -> Sync IP clears drift.
      await page.getByTestId('node-providers-edit-btn').click();
      const tabPicker = page.getByTestId('node-detail-providers-server-discovery');
      await expect(tabPicker).toBeVisible();
      await tabPicker.locator('#node-detail-providers-server-picker').click();
      await page.locator('[role="option"][data-option-value="ex-srv-2"]').click();
      await expect(tabPicker.getByTestId('node-detail-providers-selected-server-summary')).toContainText(
        '#ex-srv-2',
      );
      await tabPicker.getByRole('button', { name: /Manual server parameters/i }).click();
      await expect(page.locator('#node-detail-providers-ip-meta-server_id')).toHaveValue('ex-srv-2');
      await page.getByTestId('node-providers-save-btn').click();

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

      // 5. Unbinding VM provider hides Cloud strip and stops calling /provider-info.
      let providerInfoCalls = 0;
      const listener = (req: { url: () => string }) => {
        if (req.url().endsWith(`/api/v1/nodes/${createdNode.id}/provider-info`)) {
          providerInfoCalls++;
        }
      };
      await page.getByTestId('node-providers-edit-btn').click();
      await page.getByTestId('node-detail-providers-unbind-vm-provider').click();
      await page.getByTestId('node-providers-save-btn').click();
      await expectToast(page, 'Provider bindings updated');
      await expect(page.getByTestId('node-providers-edit-btn')).toBeVisible();
      await expect(cloudCard).toHaveCount(0);

      page.on('request', listener);
      await page.reload();
      await page.getByTestId('node-providers-card').waitFor({ state: 'visible' });
      expect(providerInfoCalls).toBe(0);
      page.off('request', listener);
    } finally {
      verifyClean();
    }
  });

  test('Sprintbox official API provider supports Server Discovery, Find by IP, Cloud VM card, Reboot VM, and manual IP rotation', async ({
    harness,
    api,
    resetState,
    page,
  }) => {
    test.setTimeout(90_000);
    await resetState();
    const verifyClean = await attachErrorGuards(page);

    try {
      await page.context().addCookies(api.toPlaywrightCookies());

      // 1. Verify Sprintbox catalog card capabilities and create provider with AUTH-LOGIN + AUTH-KEY.
      await page.goto(`${harness.baseURL}/providers/new`);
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

      // 2. Open AddNodeDrawer, bind Sprintbox provider + select box-4869 from searchable Combobox,
      //    verify IPv4/IPv6 auto-fill & lock, and create the node.
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      const nodeDialog = page.getByRole('dialog');
      await expect(nodeDialog).toBeVisible();
      const directMode = nodeDialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }

      const nodeName = uniqueSuffix('sb-node');
      await nodeDialog.locator('#add-node-name').fill(nodeName);
      await nodeDialog.locator('#add-node-agent-addr').fill(harness.agentAddr);

      await nodeDialog.getByTestId('add-node-bind-provider-btn').click();
      await page.getByRole('menuitem', { name: new RegExp(sbProvName) }).click();

      const picker = nodeDialog.getByTestId('add-node-server-discovery');
      await expect(picker).toBeVisible();
      await picker.locator('#add-node-server-picker').click();
      await page.locator('[role="option"][data-option-value="box-4869"]').click();
      await expect(picker).toContainText('debian12-32gb-2gb-1core');

      await nodeDialog.getByTestId('node-settings-toggle').click();
      await expect(nodeDialog.locator('#add-node-ipv4')).toHaveValue('198.51.100.117');
      await expect(nodeDialog.locator('#add-node-ipv4')).toBeDisabled();
      await expect(nodeDialog.locator('#add-node-ipv6')).toHaveValue('2001:db8::4:30');
      await expect(nodeDialog.locator('#add-node-ipv6')).toBeDisabled();
      await nodeDialog.locator('#add-node-wg-ip').fill(RFC_NODES.beta.wg_ip);
      await nodeDialog.locator('#add-node-domain').fill(`${nodeName}.example.com`);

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
      await page.goto(`${harness.baseURL}/nodes/${createdNode.id}?tab=ip`);
      const cloudCard = page.getByTestId('node-cloud-status-card');
      await expect(cloudCard).toBeVisible();
      await expect(cloudCard.getByText('debian12-32gb-2gb-1core')).toBeVisible();
      await expect(cloudCard.getByText('#box-4869')).toBeVisible();
      await expect(cloudCard.getByText('box32_2gb_1core')).toBeVisible();
      await expect(cloudCard.getByText('Running')).toBeVisible();

      await page.getByRole('button', { name: 'Reboot', exact: true }).click();
      const rebootDialog = page.getByRole('alertdialog');
      await expect(rebootDialog).toBeVisible();
      await rebootDialog.getByRole('button', { name: 'Reboot', exact: true }).click();
      await expect(rebootDialog).toBeHidden();
      expect(rebootRequests).toBe(1);

      await page.getByRole('button', { name: 'Change IP', exact: true }).click();
      const changeIpDialog = page.getByRole('dialog');
      await expect(changeIpDialog.locator('#change-ip-new-ipv4')).toBeVisible();
      await expect(changeIpDialog.getByRole('radio', { name: 'Via Provider (Auto)' })).toHaveCount(0);
    } finally {
      verifyClean();
    }
  });

  test('binds DNS & VM providers by capability in AddNodeDrawer, locks Public Hostname, toggles Proxied & footer Enabled switch', async ({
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

      const vmProvName = uniqueSuffix('cap-vm');
      const dnsProvName = uniqueSuffix('cap-cf');
      await api.post('/api/v1/providers', {
        name: vmProvName,
        kind: 'example-vm',
        config: { api_token: 'example-e2e-token' },
      });
      await api.post('/api/v1/providers', {
        name: dnsProvName,
        kind: 'cloudflare',
        config: { api_token: 'cf-e2e-placeholder-token', zone_id: 'zone-e2e-1' },
      });

      await page.route('**/api/v1/providers/zones', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            items: [
              { id: 'zone-e2e-1', name: 'example.com', status: 'active' },
              { id: 'zone-e2e-2', name: 'example.net', status: 'active' },
            ],
          }),
        });
      });

      await page.goto(`${isolated.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      const nodeDialog = page.getByRole('dialog');
      await expect(nodeDialog).toBeVisible();
      const directMode = nodeDialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }

      const nodeName = uniqueSuffix('dns-cap-node');
      await nodeDialog.locator('#add-node-name').fill(nodeName);
      await nodeDialog.locator('#add-node-agent-addr').fill(isolated.agentAddr);

      // Bind VM provider + DNS provider via + Bind provider menu; button remains visible & disabled once full.
      const bindBtn = nodeDialog.getByTestId('add-node-bind-provider-btn');
      await bindBtn.click();
      await page.getByRole('menuitem', { name: new RegExp(vmProvName) }).click();
      await expect(bindBtn).toBeEnabled();

      await bindBtn.click();
      await page.getByRole('menuitem', { name: new RegExp(dnsProvName) }).click();
      await expect(bindBtn).toBeVisible();
      await expect(bindBtn).toBeDisabled();

      // Configure server in VM picker and subdomain + Cloudflare Proxied switch in DNS editor.
      await nodeDialog.locator('#add-node-server-picker').click();
      await page.locator('[role="option"][data-option-value="ex-srv-1"]').click();

      await expect(nodeDialog.locator('#add-node-dns-dns-subdomain')).toBeEnabled();
      await nodeDialog.locator('#add-node-dns-dns-subdomain').fill('fi-edge');
      await nodeDialog.getByRole('button', { name: /Advanced DNS options/i }).click();
      await nodeDialog.locator('#add-node-dns-dns-proxied').click();

      // Expand Manual settings -> verify Public Hostname, IPv4, IPv6 are synced and locked by providers.
      await nodeDialog.getByTestId('node-settings-toggle').click();
      await expect(nodeDialog.locator('#add-node-domain')).toHaveValue('fi-edge.example.com');
      await expect(nodeDialog.locator('#add-node-domain')).toBeDisabled();
      await expect(nodeDialog.locator('#add-node-ipv4')).toHaveValue('198.51.100.10');
      await expect(nodeDialog.locator('#add-node-ipv4')).toBeDisabled();

      // Toggle footer "Enabled on creation" switch OFF and create the node.
      await nodeDialog.locator('#add-node-enabled').click();

      const createRespPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/nodes') && res.request().method() === 'POST',
      );
      await nodeDialog.getByRole('button', { name: 'Create Node' }).click();
      const createResp = await createRespPromise;
      expect(createResp.status()).toBe(201);
      const created = (await createResp.json()) as {
        enabled: boolean;
        public_domain: string;
        public_ipv4: string;
        dns_provider_meta?: Record<string, string>;
      };
      expect(created.enabled).toBe(false);
      expect(created.public_domain).toBe('fi-edge.example.com');
      expect(created.public_ipv4).toBe('198.51.100.10');
      expect(created.dns_provider_meta?.zone_id).toBe('zone-e2e-1');
      expect(created.dns_provider_meta?.record_name).toBe('fi-edge.example.com');
      expect(created.dns_provider_meta?.proxied).toBe('true');
    } finally {
      verifyClean();
    }
  });

  test('SD.4 Webdock official API workflow: create provider via /providers/new, discover servers, bind node, and reboot VM', async ({
    page,
    api,
    harness,
    resetState,
  }) => {
    await resetState();
    const verifyClean = await attachErrorGuards(page);

    try {
      await page.context().addCookies(api.toPlaywrightCookies());

      // 1. Verify Webdock catalog card logo & capabilities and create provider with auto-generated name.
      await page.goto(`${harness.baseURL}/providers/new`);
      const wdCard = page.getByTestId('provider-catalog-card-webdock');
      await expect(wdCard).toBeVisible();
      await expect(wdCard.getByTestId('provider-logo-webdock')).toBeVisible();
      await expect(wdCard.getByText('Server Discovery')).toBeVisible();
      await expect(wdCard.getByText('Reboot VM')).toBeVisible();
      await expect(wdCard.getByText('Manual IP Input')).toBeVisible();
      await expect(wdCard.getByText('Allocate IP')).toHaveCount(0);

      await wdCard.getByRole('button', { name: 'Create', exact: true }).click();
      const provDialog = page.getByRole('dialog');
      await expect(provDialog.getByTestId('provider-logo-webdock')).toBeVisible();
      await expect(provDialog.getByTestId('webdock-credentials-note')).toBeVisible();

      const advToggle = provDialog.getByRole('button', { name: /Advanced options \(1\)/i });
      await expect(advToggle).toHaveAttribute('aria-expanded', 'false');
      await advToggle.click();
      await expect(provDialog.locator('#provider-field-base_url')).toHaveAttribute(
        'placeholder',
        'https://api.webdock.io/v1',
      );

      await provDialog.locator('#provider-field-api_token').fill('synthetic-webdock-e2e-token');

      const createProvRespPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/providers') && res.request().method() === 'POST',
      );
      await provDialog.getByRole('button', { name: 'Create Provider' }).click();
      const createProvResp = await createProvRespPromise;
      expect(createProvResp.status()).toBe(201);
      const createdProv = (await createProvResp.json()) as { id: number; name: string; kind: string };
      expect(createdProv.name).toBe('webdock-1');
      expect(createdProv.kind).toBe('webdock');
      await expect(provDialog).toBeHidden();
      await expect(page).toHaveURL(/\/providers$/);
      const wdRow = page.locator('tr', { hasText: 'webdock-1' });
      await expect(wdRow).toBeVisible();
      await expect(wdRow.getByTestId('provider-logo-webdock')).toBeVisible();
      await expect(page.getByText('synthetic-webdock-e2e-token')).toHaveCount(0);

      // Mock upstream Webdock server list, provider-info, and reboot responses in the browser layer
      // (production waygated enforces SSRF validation rejecting loopback base_url).
      const webdockServers = [
        {
          id: 'wd-dk-01',
          name: 'edge-dk-01',
          status: 'running',
          location: 'dk',
          server_type: 'vps-epyc-pro-2025',
          public_ipv4: '198.51.100.25',
          public_ipv6: '2001:db8::25',
        },
        {
          id: 'wd-dk-02',
          name: 'relay-dk-02',
          status: 'stopped',
          location: 'dk',
          server_type: 'webdock-g1-nano',
          public_ipv4: '203.0.113.42',
        },
      ];
      await page.route(`**/api/v1/providers/${createdProv.id}/servers*`, async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ items: webdockServers }),
        });
      });

      // 2. Open AddNodeDrawer, bind Webdock provider, select wd-dk-01, verify IPv4/IPv6 auto-fill & lock.
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      const nodeDialog = page.getByRole('dialog');
      await expect(nodeDialog).toBeVisible();
      const directMode = nodeDialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }

      const nodeName = uniqueSuffix('wd-node');
      await nodeDialog.locator('#add-node-name').fill(nodeName);
      await nodeDialog.locator('#add-node-agent-addr').fill(harness.agentAddr);

      await nodeDialog.getByTestId('add-node-bind-provider-btn').click();
      await page.getByRole('menuitem', { name: /webdock-1/i }).click();

      const picker = nodeDialog.getByTestId('add-node-server-discovery');
      await expect(picker).toBeVisible();
      await picker.locator('#add-node-server-picker').click();
      await page.locator('[role="option"][data-option-value="wd-dk-01"]').click();
      await expect(picker).toContainText('edge-dk-01');

      await nodeDialog.getByTestId('node-settings-toggle').click();
      await expect(nodeDialog.locator('#add-node-ipv4')).toHaveValue('198.51.100.25');
      await expect(nodeDialog.locator('#add-node-ipv4')).toBeDisabled();
      await expect(nodeDialog.locator('#add-node-ipv6')).toHaveValue('2001:db8::25');
      await expect(nodeDialog.locator('#add-node-ipv6')).toBeDisabled();
      await nodeDialog.locator('#add-node-wg-ip').fill(RFC_NODES.beta.wg_ip);
      await nodeDialog.locator('#add-node-domain').fill(`${nodeName}.example.com`);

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
            provider_name: createdProv.name,
            provider_kind: 'webdock',
            server_id: 'wd-dk-01',
            server: webdockServers[0],
            ipv4_drift: false,
            ipv6_drift: false,
            node_public_ipv4: '198.51.100.25',
            node_public_ipv6: '2001:db8::25',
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
            server_id: 'wd-dk-01',
            action_id: 'cb-webdock-reboot-e2e',
            status: 'finished',
            rebooted: true,
          }),
        });
      });

      // 3. Open NodeDetailPage IP & Providers tab -> verify Cloud VM card, Reboot VM action, and manual-only Change IP.
      await page.goto(`${harness.baseURL}/nodes/${createdNode.id}?tab=ip`);
      const cloudCard = page.getByTestId('node-cloud-status-card');
      await expect(cloudCard).toBeVisible();
      await expect(cloudCard.getByText('edge-dk-01')).toBeVisible();
      await expect(cloudCard.getByText('#wd-dk-01')).toBeVisible();
      await expect(cloudCard.getByText('vps-epyc-pro-2025')).toBeVisible();
      await expect(cloudCard.getByText('Running')).toBeVisible();

      await page.getByRole('button', { name: 'Reboot', exact: true }).click();
      const rebootDialog = page.getByRole('alertdialog');
      await expect(rebootDialog).toBeVisible();
      await rebootDialog.getByRole('button', { name: 'Reboot', exact: true }).click();
      await expect(rebootDialog).toBeHidden();
      expect(rebootRequests).toBe(1);

      await page.getByRole('button', { name: 'Change IP', exact: true }).click();
      const changeIpDialog = page.getByRole('dialog');
      await expect(changeIpDialog.locator('#change-ip-new-ipv4')).toBeVisible();
      await expect(changeIpDialog.getByRole('radio', { name: 'Via Provider (Auto)' })).toHaveCount(0);
    } finally {
      verifyClean();
    }
  });
});
