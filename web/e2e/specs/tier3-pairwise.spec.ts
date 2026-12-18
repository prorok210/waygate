import type { Page } from '@playwright/test';
import type {
  AlertEventListResponse,
  AuditListResponse,
  IPRotationListResponse,
  SubscriptionPreviewDTO,
} from '../../src/api/types';
import {
  buildCreateNodePayload,
  buildGatewayRawConfig,
  buildHaproxyNodePayload,
  RFC_NODES,
  RFC_PROBE_URL,
  RFC_ROTATION_TARGETS,
  uniqueSuffix,
} from '../fixtures/test-data';
import { ApiTestClient, apiSeed, expect, loginViaAPI, test } from '../fixtures/waygated-harness';
import { generateTotpCode } from '../fixtures/auth';
import { expectRadixSelectValue, selectRadixOption } from '../fixtures/radix-select';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

async function loginViaUIAt(
  page: Page,
  baseURL: string,
  username: string,
  password: string,
  totpSecret?: string,
): Promise<void> {
  await page.goto(`${baseURL}/`);
  const usernameInput = page.locator('input[name="username"], input[autocomplete="username"]').first();
  await usernameInput.waitFor({ state: 'visible', timeout: 10_000 });
  await usernameInput.fill(username);

  const passwordInput = page
    .locator('input[name="password"], input[type="password"][autocomplete="current-password"]')
    .first();
  await passwordInput.fill(password);

  await page.getByRole('button', { name: /sign in/i }).click();

  if (totpSecret) {
    const totpInput = page
      .locator('input[name="code"], input[inputmode="numeric"], input[autocomplete="one-time-code"]')
      .first();
    await totpInput.waitFor({ state: 'visible', timeout: 10_000 });
    await totpInput.fill(generateTotpCode(totpSecret));
    await page.getByRole('button', { name: /^(verify & sign in|verify|confirm|sign in)$/i }).click();
  }

  await page.waitForFunction(() => !window.location.pathname.startsWith('/login'), null, {
    timeout: 15_000,
  });
}

function extractSubPath(subUrl: string): string {
  const parsed = new URL(subUrl, 'http://127.0.0.1');
  return `${parsed.pathname}${parsed.search}`;
}

test.describe('Tier 3 — Cross-Feature Pairwise Matrix', () => {
  test.describe('Cluster A: Node + Gateway -> Chain -> Probe -> Subscription -> Delivery QR & sub_listen', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-01: Node + Gateway -> Chain compose & reconcile -> Probe RTT & TransitPatchbay', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-a'),
      });
      const gateway = await apiSeed.createGateway(api, 'socks', {
        name: uniqueSuffix('gw-a'),
      });
      const chainName = uniqueSuffix('gw-chain');

      await mockAgent.clearRequests();
      await injectSessionCookies(page, api);
      await page.goto('/chains');

      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      await page.locator('#chain-name-input').fill(chainName);
      await page.locator('#chain-label-input').fill('Gateway Egress Pair');
      await page.locator('#chain-entry-port-input').fill('10443');
      await page.getByRole('group', { name: 'Egress Mode' }).getByRole('button', { name: 'Gateway' }).click();
      await selectRadixOption(page, page.locator('#chain-egress-gateway-select'), String(gateway.id));
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));

      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.locator('[data-testid="chain-detail-submit-error"]')).toHaveCount(0);
      await expect(page).toHaveURL(/\/chains\/\d+$/);

      await expect(page.getByRole('heading', { level: 1, name: chainName })).toBeVisible();
      const canvas = page.getByTestId('chain-canvas-section');
      await expect(canvas).toBeVisible();
      await expect(canvas.getByTestId('canvas-egress-node')).toContainText(gateway.name);

      await expect(page.getByTestId('pending-changes-bar')).toBeVisible();
      await page.getByTestId('pending-changes-open-modal').click();
      await expect(page.getByTestId('apply-changes-modal')).toBeVisible();
      await page.getByTestId('apply-changes-confirm-btn').click();
      await expect(page.getByTestId('pending-changes-bar')).toBeHidden();

      await page.getByRole('button', { name: 'Probe Chain' }).click();
      const probeTable = page.locator('[data-testid="chain-probe-table"]');
      await expect(probeTable).toBeVisible();
      await expect(probeTable.locator('[data-testid^="probe-row-rtt-"]').first()).toContainText('18 ms');

      const requests = await mockAgent.getRequests();
      expect(requests.some((r) => r.method === 'PUT' && r.path === '/agent/v1/core/config')).toBe(true);
      expect(requests.some((r) => r.method === 'POST' && r.path === '/agent/v1/probe/upstream')).toBe(true);
    });

    test('T3-02: Mixed HAProxy + Xray multi-hop chain across 3 nodes + hop reorder -> Probe -> Audit', async ({
      startIsolated,
      page,
    }) => {
      test.setTimeout(90_000);
      const isolated = await startIsolated({ withAgentControlServer: true });
      const mockNode3 = await isolated.startAdditionalMockAgent({
        certName: 'mock-node-3',
        initialOptions: {
          coreType: 'xray',
          egressIp: '198.51.100.88',
          rttMs: 24,
        },
      });

      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);

      const nodeAlpha = await apiSeed.createNode(api, isolated.agentAddr, {
        name: uniqueSuffix('xray-mid'),
      });
      const nodeBeta = await api.post<{ id: number; name: string }>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(isolated.secondaryAgentAddr, {
          name: uniqueSuffix('hp-entry'),
        }),
      );
      const nodeGamma = await api.post<{ id: number; name: string }>(
        '/api/v1/nodes',
        buildCreateNodePayload(mockNode3.addr, {
          name: uniqueSuffix('xray-exit'),
          public_ipv4: RFC_NODES.gamma.public_ipv4,
          public_ipv6: RFC_NODES.gamma.public_ipv6,
          wg_ip: RFC_NODES.gamma.wg_ip,
          reality_sni: RFC_NODES.gamma.reality_sni,
        }),
      );

      await injectSessionCookies(page, api);
      await page.goto(`${isolated.baseURL}/chains`);

      const chainName = uniqueSuffix('mix3-chain');
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.locator('#chain-name-input').fill(chainName);
      await page.locator('#chain-entry-port-input').fill('11443');

      // Add 2 more hops so we have 3 hops total
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await page.getByRole('button', { name: 'Add Hop' }).click();

      // Clear auto-assigned hops so no option is disabled as "Already used at Hop N" before reassigning
      await selectRadixOption(page, page.locator('#hop-target-0'), '');
      await selectRadixOption(page, page.locator('#hop-target-1'), '');
      await selectRadixOption(page, page.locator('#hop-target-2'), '');

      // Configure Hop 0 (HAProxy), Hop 1 (Xray exit temporarily), Hop 2 (Xray mid), then reorder Hop 2 left
      await selectRadixOption(page, page.locator('#hop-target-0'), String(nodeBeta.id));
      await selectRadixOption(page, page.locator('#hop-target-1'), String(nodeGamma.id));
      await selectRadixOption(page, page.locator('#hop-target-2'), String(nodeAlpha.id));
      await page.getByRole('button', { name: 'Move Hop 2 left' }).click();

      await expectRadixSelectValue(page.locator('#hop-target-0'), String(nodeBeta.id));
      await expectRadixSelectValue(page.locator('#hop-target-1'), String(nodeAlpha.id));
      await expectRadixSelectValue(page.locator('#hop-target-2'), String(nodeGamma.id));

      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.locator('[data-testid="chain-detail-submit-error"]')).toHaveCount(0);
      await expect(page).toHaveURL(/\/chains\/\d+$/);

      await page.getByRole('button', { name: 'Probe Chain' }).click();
      const probeTable = page.locator('[data-testid="chain-probe-table"]');
      await expect(probeTable.locator('[data-testid^="probe-row-rtt-"]').first()).toBeVisible();

      const audit = await api.get<AuditListResponse>('/api/v1/audit?action=chain.create&limit=10');
      expect(audit.items.some((e) => e.target_kind === 'chain')).toBe(true);
    });

    test('T3-03: User + Subscription -> User Detail -> Delivery QR & 5 Formats -> direct sub_listen', async ({
      api,
      harness,
      page,
    }) => {
      const seed = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await injectSessionCookies(page, api);
      await page.goto('/users');

      await page.getByRole('link', { name: seed.user.username, exact: true }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${seed.user.id}$`));
      await expect(page.locator('table').getByText(seed.subscription.name, { exact: true })).toBeVisible();

      await page.locator('table').getByRole('button', { name: 'Delivery & QR' }).click();
      const qrImg = page.locator(
        `img[alt="Subscription QR code for ${seed.user.username} / ${seed.subscription.name}"]`,
      );
      await expect(qrImg).toBeVisible();
      const qrLoaded = await qrImg.evaluate(
        (img) => (img as HTMLImageElement).complete && (img as HTMLImageElement).naturalWidth > 0,
      );
      expect(qrLoaded).toBe(true);

      // Verify all 5 format tabs render payloads
      for (const fmt of ['vless', 'singbox', 'clash', 'html', 'json'] as const) {
        await page.locator(`#sub-format-tab-${fmt}`).click();
        await expect(page.locator(`#sub-format-panel-${fmt}`)).toBeVisible();
      }

      const links = await api.get<SubscriptionPreviewDTO>(
        `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
      );
      const subPath = extractSubPath(links.sub_url);

      const vlessRes = await page.request.get(`${harness.subUrl}${subPath}?format=vless`);
      expect(vlessRes.status()).toBe(200);
      const vlessBody = (await vlessRes.text()).trim();
      const decodedVless = Buffer.from(vlessBody, 'base64').toString('utf8');
      expect(decodedVless).toContain('vless://');

      const clashRes = await page.request.get(`${harness.subUrl}${subPath}?format=clash`);
      expect(clashRes.status()).toBe(200);
      const clashBody = await clashRes.text();
      expect(clashBody).toContain('proxies:');

      // Listener isolation: admin routes must return 404 on sub_listen
      const isolatedRes = await page.request.get(`${harness.subUrl}/api/v1/health`);
      expect(isolatedRes.status()).toBe(404);
    });

    test('T3-04: Delivery Drawer token rotation -> old token 404 / new token 200 on sub_listen -> Audit', async ({
      api,
      harness,
      page,
    }) => {
      const seed = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      const oldLinks = await api.get<SubscriptionPreviewDTO>(
        `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
      );
      const oldPath = extractSubPath(oldLinks.sub_url);

      await injectSessionCookies(page, api);
      await page.goto(`/subscriptions?sub=${seed.subscription.id}`);

      await expect(page.getByRole('button', { name: 'Copy Xray link' })).toBeVisible();
      await page.getByRole('button', { name: 'Rotate Token' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Rotate Token' }).click();

      await expect(page.getByText('Subscription token rotated')).toBeVisible();

      const newLinks = await api.get<SubscriptionPreviewDTO>(
        `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
      );
      const newPath = extractSubPath(newLinks.sub_url);
      expect(newPath).not.toBe(oldPath);

      const oldFetch = await page.request.get(`${harness.subUrl}${oldPath}?format=vless`);
      expect(oldFetch.status()).toBe(404);

      const newFetch = await page.request.get(`${harness.subUrl}${newPath}?format=vless`);
      expect(newFetch.status()).toBe(200);
      const newBody = (await newFetch.text()).trim();
      const decodedNewBody = Buffer.from(newBody, 'base64').toString('utf8');
      expect(decodedNewBody).toContain(seed.subscription.vless_uuid);

      await page.goto('/audit');
      await page.locator('#audit-filter-action').fill('subscription.rotate_token');
      await page.getByRole('button', { name: 'Apply Filters' }).click();
      await expect(page.locator('table').getByText('subscription.rotate_token').first()).toBeVisible();
    });

    test('T3-05: Gateway Probe Dialog pass/fail -> Gateway Edit -> Chain remains reconcilable', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const seed = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: seed.node.id }], {
        name: uniqueSuffix('gw-edit-chain'),
        egress_mode: 'gateway',
        gateway_id: seed.gateway.id,
      });

      await injectSessionCookies(page, api);
      await page.goto('/settings?tab=general');
      await selectRadixOption(page, page.locator('#settings-probe-node-select'), String(seed.node.id));
      await page.locator('#settings-probe-url-input').fill(RFC_PROBE_URL);
      await page.getByRole('button', { name: 'Save Probe Settings' }).click();
      await expect(page.getByText('Probe defaults saved')).toBeVisible();

      await page.goto('/gateways');

      const gwRow = page.locator('tr', { hasText: seed.gateway.name });
      await gwRow.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(page.getByText(`Probe Succeeded · ${seed.gateway.name}`)).toBeVisible();
      await expect(gwRow.getByText('Healthy')).toBeVisible();

      await mockAgent.setOptions({ failProbe: true });
      await gwRow.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(page.getByText(`Probe Failed · ${seed.gateway.name}`)).toBeVisible();
      await expect(gwRow.getByText('Probe Failed')).toBeVisible();

      await mockAgent.setOptions({ failProbe: false });
      await expect(gwRow.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
      await gwRow.getByText(seed.gateway.name, { exact: true }).click();
      await page.locator('#gw-raw-config').fill(buildGatewayRawConfig('socks', '203.0.113.55'));
      await page.getByRole('button', { name: 'Save Gateway' }).click();
      await expect(page.getByText(`Gateway ${seed.gateway.name} updated`)).toBeVisible();

      await expect(page.getByTestId('pending-changes-bar')).toBeVisible();
      await page.getByTestId('pending-changes-open-modal').click();
      await expect(page.getByTestId('apply-changes-modal')).toBeVisible();
      await page.getByTestId('apply-changes-confirm-btn').click();
      await expect(page.getByTestId('pending-changes-bar')).toBeHidden();

      const requests = await mockAgent.getRequests();
      expect(requests.some((r) => r.path === '/agent/v1/probe/upstream')).toBe(true);
      expect(requests.some((r) => r.path === '/agent/v1/core/config' && r.method === 'PUT')).toBe(true);
    });
  });

  test.describe('Cluster B: Provider + Node -> Edit -> IP Check / Rotation -> ActiveRotationChip', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-06: Provider + Node binding -> S13 EditProviderDrawer Secret Rotation -> S05 IP tab', async ({
      api,
      harness,
      page,
    }) => {
      const legacySecret = 'synthetic-hetzner-v1-secret';
      const rotatedSecret = 'synthetic-hetzner-v2-secret';
      const provider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('hetzner-v1'),
        kind: 'hetzner',
        config: { api_token: legacySecret, ip_type: 'primary' },
      });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-prov'),
        ip_provider_id: provider.id,
      });
      const updatedProvName = uniqueSuffix('hetzner-v2');

      await injectSessionCookies(page, api);
      await page.goto('/providers');

      const provRow = page.locator('tr', { hasText: provider.name });
      await expect(provRow.getByTestId('provider-bound-nodes-trigger')).toHaveText('1');
      await provRow.getByTestId('provider-bound-nodes-trigger').click();
      await expect(page.getByTestId('provider-bound-nodes-popover')).toContainText(node.name);
      await page.keyboard.press('Escape');
      await provRow.getByText(provider.name).click();

      const editDialog = page.getByRole('dialog');
      await editDialog.locator('#edit-prov-name').fill(updatedProvName);
      await editDialog.getByRole('button', { name: 'Replace API Token' }).click();
      await editDialog.locator('#edit-provider-field-api_token').fill(rotatedSecret);
      await editDialog.getByRole('button', { name: 'Save Changes' }).click();

      const updatedRow = page.locator('tr', { hasText: updatedProvName });
      await expect(updatedRow).toBeVisible();
      await expect(updatedRow.getByTestId('provider-bound-nodes-trigger')).toHaveText('1');
      await expect(page.locator('table').getByText(provider.name, { exact: true })).toHaveCount(0);

      const bodyHtml = await page.content();
      expect(bodyHtml).not.toContain(legacySecret);
      expect(bodyHtml).not.toContain(rotatedSecret);

      await page.goto(`/nodes/${node.id}?tab=ip`);
      await expect(page.getByTestId('node-providers-card')).toContainText(updatedProvName);
    });

    test('T3-07: IP Check on S12 -> S05 Node IP tab -> S03 clean header & Command Palette consistency', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-ipchk'),
        public_ipv4: '198.51.100.10',
      });
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        egress_mode: 'direct',
        entry_port: 8443,
      });
      await mockAgent.setOptions({ egressIp: '203.0.113.77' });

      await injectSessionCookies(page, api);
      await page.goto('/nodes');
      await expect(page.getByRole('button', { name: 'Run IP Checks' })).toHaveCount(0);
      await expect(page.getByText(/probes reachable/)).toHaveCount(0);

      await page.goto(`/nodes/${node.id}?tab=ip`);
      await page.getByRole('button', { name: 'Run IP Check' }).click();
      await expect(page.getByText('IP health check completed')).toBeVisible();
      await expect(page.locator('table').getByText('198.51.100.10:8443').first()).toBeVisible();

      await page.goto('/');
      await expect(page.getByRole('button', { name: 'Run IP Checks' })).toHaveCount(0);
      await expect(
        page.getByRole('region', { name: 'Live Fleet Health' }).getByText(node.name),
      ).toBeVisible();
      await expect(page.getByRole('region', { name: 'IP Health & Active Rotations' })).toHaveCount(0);

      await page.keyboard.press('Control+k');
      await page.getByRole('combobox').fill('Run IP Checks');
      await expect(page.getByRole('option', { name: /Run IP Checks/i })).toHaveCount(0);
      await page.getByRole('combobox').fill('Add Node');
      await page
        .getByRole('option', { name: /Add Node/i })
        .first()
        .click();
      await expect(page).toHaveURL(/\/nodes/);
    });

    test('T3-08: Staged IP Rotation -> ActiveRotationChip -> offline 409 NetProber gate & rollback guard', async ({
      startIsolated,
      page,
    }) => {
      test.setTimeout(60_000);
      const isolated = await startIsolated({ withAgentControlServer: true });
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);

      const ipProvider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('ip-prov'),
        kind: 'sprintbox',
      });
      const dnsProvider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('dns-prov'),
        kind: 'cloudflare',
        config: {
          api_token: 'synthetic-cf-token-e2e',
          zone_id: '0123456789abcdef0123456789abcdef',
        },
      });
      const node = await apiSeed.createNode(api, isolated.agentAddr, {
        name: uniqueSuffix('node-rot'),
        public_ipv4: '198.51.100.10',
        ip_provider_id: ipProvider.id,
        dns_provider_id: dnsProvider.id,
      });

      await injectSessionCookies(page, api);
      await page.goto(`${isolated.baseURL}/nodes/${node.id}?tab=ip`);

      await page.getByRole('button', { name: 'Change IP', exact: true }).click();
      // Sprintbox uses manual IP input (can_allocate_ip=false), so Change IP opens directly in manual mode.
      await expect(page.locator('#change-ip-new-ipv4')).toBeVisible();
      await page.locator('#change-ip-domain').fill('edge.example.com');
      await page.locator('#change-ip-new-ipv4').fill(RFC_ROTATION_TARGETS.newIpv4);
      await page.getByRole('button', { name: 'Create Rotation Plan' }).click();

      const headerChip = page.locator(`header a[href^="/nodes/${node.id}?tab=ip"]`);
      await expect(headerChip).toBeVisible();
      await expect(headerChip).toHaveAttribute('href', /rotation=\d+/);
      await expect(headerChip).toContainText('Planned');

      // Offline NetProber gate fails with 409 ErrGateFailed; state stays planned; rollback unavailable
      await page.getByRole('button', { name: 'Run Pre-Cutover Gate' }).click();
      await expect(page.getByText('Pre-cutover gate failed').first()).toBeVisible();
      await expect(page.getByRole('button', { name: 'Rollback Rotation' })).toHaveCount(0);

      await page.getByRole('button', { name: 'Inspect Plan & Rollback JSON' }).click();
      await expect(page.getByText('Plan Snapshot')).toBeVisible();
      await expect(page.getByText('Rollback Snapshot')).toBeVisible();

      const rotations = await api.get<IPRotationListResponse>(`/api/v1/ip/rotations?node_id=${node.id}`);
      expect(rotations.items[0]?.state).toBe('planned');
      expect(rotations.items[0]?.error).toBeTruthy();
    });

    test('T3-09: Provider delete bound-node warning -> Node unbind (S05) -> Provider cleanup (S13)', async ({
      api,
      harness,
      page,
    }) => {
      const provider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('prov-unbind'),
        kind: 'sprintbox',
      });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-unbind'),
        ip_provider_id: provider.id,
      });

      await injectSessionCookies(page, api);
      await page.goto('/providers');

      const row = page.locator('tr', { hasText: provider.name });
      const nonZeroTrigger = row.getByTestId('provider-bound-nodes-trigger');
      await expect(nonZeroTrigger).toHaveText('1');
      const nonZeroPillBox = await nonZeroTrigger.locator('.waygate-pill').boundingBox();
      expect(nonZeroPillBox).not.toBeNull();
      await row.getByRole('button', { name: 'Delete' }).click();
      await expect(page.getByRole('alertdialog')).toContainText(node.name);
      await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click();

      await page.goto(`/nodes/${node.id}?tab=ip`);
      await page.getByTestId('node-providers-edit-btn').click();
      await page.getByTestId('node-detail-providers-unbind-vm-provider').click();
      await page.getByTestId('node-providers-save-btn').click();
      await expect(page.getByText('Provider bindings updated')).toBeVisible();

      await page.reload();
      await expect(page.getByTestId('node-providers-card')).toContainText(
        'No providers bound to this node yet.',
      );

      await page.goto('/providers');
      const unboundRow = page.locator('tr', { hasText: provider.name });
      const zeroPill = unboundRow.getByTestId('provider-bound-nodes-zero');
      await expect(zeroPill).toHaveText('0');
      await expect(zeroPill).toHaveClass(/waygate-pill/);
      await expect(zeroPill).toHaveClass(/mono/);
      const zeroMeta = await zeroPill.evaluate((el) => ({ tag: el.tagName, cls: el.className }));
      expect(zeroMeta.tag).toBe('SPAN');
      expect(zeroMeta.cls).not.toContain('cursor-pointer');
      const zeroPillBox = await zeroPill.boundingBox();
      expect(zeroPillBox).not.toBeNull();
      expect(Math.abs(zeroPillBox!.x - nonZeroPillBox!.x)).toBeLessThanOrEqual(1);
      expect(Math.abs(zeroPillBox!.height - nonZeroPillBox!.height)).toBeLessThanOrEqual(1);
      await expect(unboundRow.getByTestId('provider-bound-nodes-trigger')).toHaveCount(0);
      await expect(page.getByTestId('provider-bound-nodes-popover')).toHaveCount(0);
      await unboundRow.getByRole('button', { name: 'Delete' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Provider' }).click();
      await expect(page.getByText(`Provider ${provider.name} deleted`)).toBeVisible();
    });
  });

  test.describe('Cluster C: Alert Rule + Webhook -> SSE alert_transition -> NotificationsCenter -> S03', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-10: Custom rule (duration_sec: 0) + high CPU on mockAgent -> live SSE alert_transition in NotificationsCenter + S03', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-alert'),
      });
      const ruleName = uniqueSuffix('HighCPUImmediate');

      await injectSessionCookies(page, api);
      await page.goto('/alerts');
      await page.locator('#alerts-tab-rules').click();
      await page.getByRole('button', { name: 'New Custom Rule', exact: true }).first().click();

      await page.locator('#rule-name').fill(ruleName);
      await selectRadixOption(page, page.locator('#rule-metric'), 'cpu_pct');
      await selectRadixOption(page, page.locator('#rule-operator'), '>');
      await page.locator('#rule-threshold').fill('80');
      await page.locator('#rule-duration-sec').fill('0');
      await selectRadixOption(page, page.locator('#rule-severity'), 'critical');
      await page.getByRole('button', { name: 'Create Rule' }).click();
      await expect(page.getByText('Custom alert rule created')).toBeVisible();

      await page.goto('/');
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible();

      // Trigger 5s collector tick with cpuPct: 95 (no reload!)
      await mockAgent.setOptions({ cpuPct: 95 });
      const alertRow = page.locator('[data-testid^="alert-row-"]', { hasText: ruleName });
      await expect(alertRow).toBeVisible({ timeout: 20_000 });
      await expect(alertRow).toContainText(node.name);

      const bellBtn = page.locator('button[aria-controls="notifications-center"]');
      await expect(bellBtn).toHaveAttribute('aria-label', /Notifications: [1-9]\d* active/);
      await bellBtn.click();

      const popover = page.locator('#notifications-center');
      await expect(popover).toBeVisible();
      await popover.getByRole('tab', { name: 'Firing' }).click();
      await expect(popover).toContainText(ruleName);
    });

    test('T3-11: NotificationsCenter Mute 1h & Inspect -> S11 Active Mutes Unmute -> resolution', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-mute'),
      });
      const ruleName = uniqueSuffix('CpuMuteRule');
      await apiSeed.createAlertRule(api, {
        name: ruleName,
        metric: 'cpu_pct',
        operator: '>',
        threshold: 80,
        duration_sec: 0,
        severity: 'critical',
        enabled: true,
      });

      await injectSessionCookies(page, api);
      await page.goto('/');
      await mockAgent.setOptions({ cpuPct: 95 });

      const alertRow = page.locator('[data-testid^="alert-row-"]', { hasText: ruleName });
      await expect(alertRow).toBeVisible({ timeout: 20_000 });

      await page.locator('button[aria-controls="notifications-center"]').click();
      const popover = page.locator('#notifications-center');
      const card = popover.locator('article', { hasText: ruleName }).first();
      await expect(card).toBeVisible();

      await card.getByRole('button', { name: 'Mute 1h' }).click();
      await expect(page.getByText('Alert muted for 1 hour')).toBeVisible();

      await card.getByRole('link', { name: 'Inspect' }).click();
      await expect(page).toHaveURL(/\/alerts\?tab=events&event=\d+/);
      await expect(page.getByRole('dialog').getByText(ruleName).first()).toBeVisible();

      await page.getByRole('button', { name: 'Done' }).click();
      await page
        .locator('tr', { hasText: ruleName })
        .first()
        .getByRole('link', { name: 'Inspect Node' })
        .click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}`));

      await page.goto('/alerts?tab=mutes');
      const muteRow = page.locator('tr', { hasText: ruleName });
      await expect(muteRow).toBeVisible();
      await muteRow.getByRole('button', { name: 'Unmute Now' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Unmute Now' }).click();
      await expect(page.getByText('Alert mute removed')).toBeVisible();

      await mockAgent.setOptions({ cpuPct: 14.2 });
      await expect
        .poll(
          async () => {
            const evs = await api.get<AlertEventListResponse>(
              '/api/v1/alerts/events?state=resolved&limit=50',
            );
            return evs.items.some((e) => e.rule_name === ruleName && e.state === 'resolved');
          },
          { timeout: 20_000 },
        )
        .toBe(true);
    });

    test('T3-12: Alert rule edit/disable + manual MuteModal (24h) -> Events filters -> Audit', async ({
      api,
      harness,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-r-edit'),
      });
      const rule = await apiSeed.createAlertRule(api, {
        name: uniqueSuffix('RuleEditPair'),
        metric: 'cpu_pct',
        operator: '>',
        threshold: 88,
        duration_sec: 30,
      });

      await injectSessionCookies(page, api);
      await page.goto('/alerts?tab=rules');

      const ruleRow = page.locator('tr', { hasText: rule.name });
      await ruleRow.getByRole('button', { name: 'Edit' }).click();
      await page.locator('#rule-threshold').fill('93');
      await page.getByRole('button', { name: 'Save Rule' }).click();
      await expect(ruleRow).toContainText('> 93');

      await ruleRow.getByRole('button', { name: 'Disable' }).click();
      await expect(ruleRow).toContainText('Disabled');

      await page.getByRole('button', { name: 'Create Mute', exact: true }).first().click();
      await selectRadixOption(page, page.locator('#mute-rule-id'), String(rule.id));
      await selectRadixOption(page, page.locator('#mute-node-id'), String(node.id));
      await page
        .getByRole('radiogroup', { name: 'Mute duration preset' })
        .getByRole('radio', { name: '24h' })
        .click();
      await page.locator('#mute-reason').fill('Planned maintenance window');
      await page.getByRole('dialog').getByRole('button', { name: 'Create Mute', exact: true }).click();

      await page.locator('#alerts-tab-mutes').click();
      await expect(page.locator('table').getByText('Planned maintenance window')).toBeVisible();

      await page.locator('#alerts-tab-events').click();
      await selectRadixOption(page, page.locator('#events-state-filter'), 'firing');
      await selectRadixOption(page, page.locator('#events-limit-select'), '50');
      await expect(page).toHaveURL(/state=firing/);

      await page.goto('/audit?target_kind=alert_mute');
      await expect(
        page
          .locator('table')
          .getByText(/^alert_mute(?::.*)?$/)
          .first(),
      ).toBeVisible();
    });

    test('T3-13: Security Webhook panel (S11) & 503 disabled-mode/auth handling', async ({
      api,
      harness,
      page,
    }) => {
      await injectSessionCookies(page, api);
      await page.goto('/alerts');
      await page.locator('#alerts-tab-webhook').click();

      await expect(page.getByText('Security Webhook Receiver')).toBeVisible();
      await expect(page.getByText('Disabled').first()).toBeVisible();
      await expect(page.getByText('/api/v1/alerts/webhook/security').first()).toBeVisible();

      const res = await page.request.post(`${harness.baseURL}/api/v1/alerts/webhook/security`, {
        headers: {
          Authorization: 'Bearer synthetic-webhook-token',
          'Content-Type': 'application/json',
        },
        data: {
          event_type: 'ssh_ban',
          host: 'edge-01.example.com',
          remote_ip: '203.0.113.99',
          severity: 'warning',
          message: 'Blocked brute-force SSH attempt',
        },
      });
      expect(res.status()).toBe(503);
    });
  });

  test.describe('Cluster D: Node Config Edit (S05) -> Drift/Apply -> Live Fleet (S03) -> Audit (S14)', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-14: S05 Validate & Save & Apply -> S03 Live Fleet Sync -> mockAgent PUT -> S14 Audit meta', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-cfg'),
      });
      await mockAgent.clearRequests();

      await injectSessionCookies(page, api);
      await page.goto(`/nodes/${node.id}/core/edit`);

      await page.getByTestId('xray-inbound-edit-primary').click();
      await selectRadixOption(
        page,
        page.getByTestId('xray-inbound-drawer-form').getByLabel('Client Transport'),
        'vision',
      );
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await page.getByRole('button', { name: 'Validate', exact: true }).click();
      await expect(page.getByText('Validation passed')).toBeVisible();

      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Configuration saved & applied')).toBeVisible();

      await page.goto('/');
      const fleetRow = page.locator(`[data-testid="fleet-node-row-${node.id}"]`);
      await expect(fleetRow).toBeVisible();
      await fleetRow.getByRole('button', { name: `Sync ${node.name}` }).click();
      await expect(page.getByText('Node synced')).toBeVisible();

      const requests = await mockAgent.getRequests();
      expect(requests.some((r) => r.method === 'POST' && r.path === '/agent/v1/core/validate')).toBe(true);
      expect(requests.some((r) => r.method === 'PUT' && r.path === '/agent/v1/core/config')).toBe(true);

      await page.goto('/audit?target_kind=node');
      await expect(
        page
          .locator('table')
          .getByText(/^node(?::\d+)?$/)
          .first(),
      ).toBeVisible();
      await page.locator('table').getByRole('button', { name: 'Inspect' }).first().click();
      await expect(page.getByRole('button', { name: 'Copy Meta JSON' })).toBeVisible();
    });

    test('T3-15: failApply -> S05 Saved Without Live Apply Retry Sync -> S03 Restart Core', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-defer'),
      });
      await mockAgent.setOptions({ failApply: true });

      await injectSessionCookies(page, api);
      await page.goto(`/nodes/${node.id}/core/edit`);

      await page.getByTestId('xray-inbound-edit-primary').click();
      await selectRadixOption(
        page,
        page.getByTestId('xray-inbound-drawer-form').getByLabel('Client Transport'),
        'vision',
      );
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await page.getByRole('button', { name: 'Save & Apply' }).click();

      await expect(page.getByText('Saved Without Live Apply')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Retry Sync' })).toBeVisible();

      await mockAgent.setOptions({ failApply: false });
      await page.getByRole('button', { name: 'Retry Sync' }).click();
      await expect(page.getByText('Node synced cleanly')).toBeVisible();

      await page.goto('/');
      const fleetRow = page.locator(`[data-testid="fleet-node-row-${node.id}"]`);
      await fleetRow.getByRole('button', { name: `Restart ${node.name}` }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Restart Core' }).click();
      await expect(page.getByText('Node core restarted')).toBeVisible();
    });

    test('T3-16: S05 concurrent Remote Status Updated banner + Reset to Defaults + AddNodeDrawer dirty discard guard', async ({
      api,
      harness,
      page,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-remote'),
      });

      await injectSessionCookies(page, api);
      await page.goto('/nodes');
      await page.getByRole('button', { name: 'Add Node' }).click();
      await page.locator('#add-node-name').fill('unsaved-node-draft');
      await page.keyboard.press('Escape');
      await expect(page.getByText('You have unsaved changes. Discard them?')).toBeVisible();
      await page.getByRole('button', { name: 'Keep Editing' }).click();
      await expect(page.locator('#add-node-name')).toHaveValue('unsaved-node-draft');
      await page.keyboard.press('Escape');
      await page.getByRole('button', { name: 'Discard Changes' }).click();
      await expect(page.getByRole('dialog')).toBeHidden();

      await page.goto(`/nodes/${node.id}/core/edit`);
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible();
      await page
        .getByRole('radiogroup', { name: 'Configuration mode' })
        .getByRole('radio', { name: 'Raw' })
        .click();
      await page.locator('#workbench-template-editor').fill('{"log":{"loglevel":"warning"}}');

      // Mutate node in background to trigger SSE node_update while dirty
      await api.patch(`/api/v1/nodes/${node.id}`, { host_label_base: 'Updated-BG' });
      await expect(page.getByText('Remote Status Updated')).toBeVisible({ timeout: 15_000 });

      await page.getByRole('button', { name: 'Reload Latest' }).click();
      await expect(page.getByText('Remote Status Updated')).toBeHidden();

      // Switch to raw mode, save valid raw config, and Reset to Defaults
      await page
        .getByRole('radiogroup', { name: 'Configuration mode' })
        .getByRole('radio', { name: 'Raw' })
        .click();
      await page.locator('#workbench-template-editor').fill(
        JSON.stringify(
          {
            log: { loglevel: 'info' },
            inbounds: [
              {
                tag: 'api',
                listen: '127.0.0.1',
                port: 10085,
                protocol: 'dokodemo-door',
                settings: { address: '127.0.0.1' },
              },
              {
                tag: 'client',
                listen: '127.0.0.1',
                port: 8443,
                protocol: 'vless',
                settings: { clients: [], decryption: 'none' },
              },
            ],
            outbounds: [{ tag: 'direct', protocol: 'freedom' }],
          },
          null,
          2,
        ),
      );
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Configuration saved & applied')).toBeVisible();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));

      await page.getByTestId('core-edit-config-btn').click();
      await page.getByRole('button', { name: 'Reset to Defaults' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Reset & Apply' }).click();
      await expect(page.getByText('Reset to Builder configuration')).toBeVisible();
    });
  });

  test.describe('Cluster E: Admin Create (S16) -> Login & TOTP (S15/S02) -> CSRF Sync -> Settings (S17) -> Audit (S14)', () => {
    test('T3-17: Create 2nd admin (S16) -> Login (S01) -> Enroll TOTP (S15) -> Re-login with TOTP (S02)', async ({
      startIsolated,
      browser,
      page,
    }) => {
      test.setTimeout(90_000);
      const isolated = await startIsolated();
      const secondUser = 'secops';
      const secondPass = 'SecOpsPass!2026';

      await loginViaUIAt(
        page,
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/settings/admins`);
      await page.getByRole('button', { name: 'Add Admin' }).click();
      await page.locator('#create-admin-username').fill(secondUser);
      await page.locator('#create-admin-password').fill(secondPass);
      await page.locator('#create-admin-confirm-password').fill(secondPass);
      await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
      await expect(page.getByText('Administrator created')).toBeVisible();

      // Second admin logs in, enrolls 2FA, saves recovery codes, then re-authenticates via S02
      const ctx2 = await browser.newContext();
      const page2 = await ctx2.newPage();
      try {
        await loginViaUIAt(page2, isolated.baseURL, secondUser, secondPass);
        await page2.goto(`${isolated.baseURL}/account`);
        await page2.getByRole('button', { name: 'Set Up 2FA' }).click();

        const secretEl = page2.locator('section[aria-labelledby="totp-security-heading"] code').first();
        await expect(secretEl).toBeVisible();
        const secret = (await secretEl.innerText()).trim();

        // Keep >= 3s before 30s window boundary so step-1 (enroll) and step-0 (re-login) stay monotonic within ±1 skew
        const msIntoStep = Date.now() % 30_000;
        if (msIntoStep > 27_000) {
          await page2.waitForTimeout(30_500 - msIntoStep);
        }
        const enrollStepMs = Math.floor(Date.now() / 30_000) * 30_000 - 30_000;

        await page2.locator('#totp-enable-code').fill(generateTotpCode(secret, enrollStepMs));
        await page2.getByRole('button', { name: 'Enable 2FA' }).click();

        const recoveryDialog = page2.getByRole('alertdialog');
        await expect(recoveryDialog).toBeVisible();
        const codesCount = await recoveryDialog
          .locator('[aria-label="Single-use recovery codes"] code')
          .count();
        expect(codesCount).toBe(8);

        await recoveryDialog.getByRole('checkbox', { name: /I have saved these 8 recovery codes/i }).check();
        await recoveryDialog.getByRole('button', { name: 'Done' }).click();

        const ctx3 = await browser.newContext();
        const page3 = await ctx3.newPage();
        try {
          await page3.goto(isolated.baseURL);
          await page3.locator('#login-username').fill(secondUser);
          await page3.locator('#login-password').fill(secondPass);
          await page3.getByRole('button', { name: 'Sign In' }).click();

          await expect(page3.getByRole('heading', { name: 'Two-Factor Verification' })).toBeVisible();
          const loginStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, enrollStepMs + 30_000);
          await page3.locator('#totp-code').fill(generateTotpCode(secret, loginStepMs));
          await page3.getByRole('button', { name: 'Verify & Sign In' }).click();
          await page3.waitForFunction(() => !window.location.pathname.startsWith('/login'));
        } finally {
          await ctx3.close();
        }
      } finally {
        await ctx2.close();
      }
    });

    test('T3-18: Password change (S15) + session revocation + Admin step-up reset (S16) -> Audit (S14)', async ({
      startIsolated,
      browser,
      page,
    }) => {
      test.setTimeout(90_000);
      const isolated = await startIsolated();
      const targetUser = 'ops-target';
      const targetPass = 'TargetPass!2026';

      await loginViaUIAt(
        page,
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/settings/admins`);
      await page.getByRole('button', { name: 'Add Admin' }).click();
      await page.locator('#create-admin-username').fill(targetUser);
      await page.locator('#create-admin-password').fill(targetPass);
      await page.locator('#create-admin-confirm-password').fill(targetPass);
      await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
      await expect(page.getByText('Administrator created')).toBeVisible();

      // Open two sessions for primary admin so Revoke All Other Sessions can revoke the 2nd session
      const ctxOther = await browser.newContext();
      const pageOther = await ctxOther.newPage();
      try {
        await loginViaUIAt(
          pageOther,
          isolated.baseURL,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
        );

        await page.goto(`${isolated.baseURL}/account?tab=sessions`);
        await expect(page.getByRole('button', { name: 'Revoke All Other Sessions' })).toBeEnabled();
        await page.getByRole('button', { name: 'Revoke All Other Sessions' }).click();
        await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke Other Sessions' }).click();
        await expect(page.getByText('Other sessions revoked')).toBeVisible();

        const meRes = await pageOther.request.get(`${isolated.baseURL}/api/v1/auth/me`);
        expect(meRes.status()).toBe(401);
      } finally {
        await ctxOther.close();
      }

      // Step-up password reset on targetUser from S16
      await page.goto(`${isolated.baseURL}/settings/admins`);
      await page.getByRole('button', { name: `Reset password for ${targetUser}` }).click();
      await page.locator('#reset-new-password').fill('TargetNewPass!2026');
      await page.locator('#reset-confirm-password').fill('TargetNewPass!2026');
      await page.locator('#reset-current-password').fill(isolated.adminCredentials.password);
      await page.getByRole('dialog').getByRole('button', { name: 'Reset Password', exact: true }).click();
      await expect(page.getByText(`Password reset for ${targetUser}`)).toBeVisible();

      await page.goto(`${isolated.baseURL}/audit?action=admin.password.reset`);
      await expect(page.locator('table').getByText('admin.password.reset').first()).toBeVisible();
    });

    test('T3-19: Cross-tab settings persistence & audit logging (S17 General/Core/SubPage) -> sub_listen -> S14', async ({
      startIsolated,
      browser,
    }) => {
      test.setTimeout(90_000);
      const isolated = await startIsolated({ withAgentControlServer: true });
      const ctx = await browser.newContext();
      const page1 = await ctx.newPage();
      const page2 = await ctx.newPage();

      try {
        await loginViaUIAt(
          page1,
          isolated.baseURL,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
        );

        // Seed node/chain/sub via API using admin credentials
        const api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
        const seed = await apiSeed.seedClusterBaseline(api, isolated.agentAddr);

        await page2.goto(`${isolated.baseURL}/nodes`);
        await expect(page2.getByRole('heading', { name: 'Nodes', exact: true })).toBeVisible();

        // Update General, Core, and SubPage settings in Page 1
        await page1.goto(`${isolated.baseURL}/settings`);
        await page1.locator('#general-profile-title').fill('Waygate Edge Lab');
        await page1.locator('#general-sub-prefix').fill('/edge-sub');
        await page1.getByRole('button', { name: 'Save General Settings' }).click();
        await expect(page1.getByText('General settings saved')).toBeVisible();

        await page1.locator('#settings-tab-core').click();
        await page1.locator('#core-default-fingerprint').fill('safari');
        await page1.getByRole('button', { name: 'Save Core Settings' }).click();
        await expect(page1.getByText('Core & templates saved')).toBeVisible();

        await page1.locator('#settings-tab-sub-page').click();
        await page1.locator('#subpage-title').fill('Edge Access Portal');
        await page1.getByRole('button', { name: 'Save Page Settings' }).click();
        await expect(page1.getByText('Subscription page saved')).toBeVisible();
        await expect(
          page1.locator('iframe[sandbox=""][title="Subscription landing page preview"]'),
        ).toBeVisible();

        // Without reloading Page 2, perform a mutating create node via UI while Page 1 updates settings (T4-08 verifies CSRF rotation sync on password change)
        await page2.getByRole('button', { name: 'Add Node' }).click();
        const extraNodeName = uniqueSuffix('csrf-node');
        await page2.locator('#add-node-name').fill(extraNodeName);
        await page2.locator('#add-node-agent-addr').fill(isolated.secondaryAgentAddr);
        await page2.getByRole('button', { name: 'Create Node' }).click();
        await expect(page2.getByText(`Node ${extraNodeName} created`)).toBeVisible();

        const links = await api.get<SubscriptionPreviewDTO>(
          `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
        );
        const subPath = extractSubPath(links.sub_url);
        expect(subPath.startsWith('/edge-sub/')).toBe(true);

        const htmlRes = await page1.request.get(`${isolated.subUrl}${subPath}?format=html`);
        expect(htmlRes.status()).toBe(200);
        expect(await htmlRes.text()).toContain('Edge Access Portal');

        await page1.goto(`${isolated.baseURL}/audit?target_kind=settings`);
        await expect(
          page1
            .locator('table')
            .getByText(/^settings(?::.*)?$/)
            .first(),
        ).toBeVisible();
      } finally {
        await ctx.close();
      }
    });

    test('T3-20: Settings Telegram (write-only token) & System PostgreSQL Status (S17) -> Audit (S14)', async ({
      startIsolated,
      page,
    }) => {
      test.setTimeout(90_000);
      const isolated = await startIsolated();
      const syntheticToken = '123456:SYNTHETIC_TEST_TOKEN';

      await loginViaUIAt(
        page,
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );
      await page.goto(`${isolated.baseURL}/settings?tab=telegram`);

      await page.getByLabel('Enable Telegram Alert Delivery').check();
      await page.locator('#telegram-bot-token').fill(syntheticToken);
      await page.locator('#telegram-api-base-url').fill('https://203.0.113.250:8443');
      await page.locator('#telegram-chat-id-input').fill('-1001234567890');
      await page.getByRole('button', { name: 'Add Chat ID' }).click();
      await page.getByRole('button', { name: 'Save Telegram Settings' }).click();
      await expect(page.getByText('Telegram settings saved')).toBeVisible();
      await expect(page.getByText('Token Configured')).toBeVisible();

      const domSnapshot = await page.content();
      expect(domSnapshot).not.toContain(syntheticToken);

      await page.locator('#settings-tab-system').click();
      const dbSection = page.locator('section', {
        has: page.getByRole('heading', { name: 'PostgreSQL Database' }),
      });
      await expect(dbSection).toBeVisible();
      await expect(dbSection.getByText('Healthy')).toBeVisible();
      await expect(dbSection.getByText('PostgreSQL', { exact: true })).toBeVisible();
      await expect(dbSection.getByText(/^v\d+$/)).toBeVisible();
      await dbSection.getByRole('button', { name: 'Refresh' }).click();
      await expect(dbSection.getByText('Healthy')).toBeVisible();

      await page.goto(`${isolated.baseURL}/audit`);
      await expect(page.getByText('settings.telegram.update').first()).toBeVisible();
    });
  });

  test.describe('Cluster F: Search ⌘K Cross-Entity Navigation & FloatingIconRail & SSE Reconnect', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-21: Search ⌘K cross-entity navigation across Nodes, Chains, Users/Subscriptions, and Alerts', async ({
      api,
      harness,
      page,
    }) => {
      const nodeName = uniqueSuffix('cmd-node');
      const chainName = uniqueSuffix('cmd-chain');
      const userName = uniqueSuffix('bob.example');
      const subName = 'bob-mobile';
      const ruleName = uniqueSuffix('rule-latency');

      const node = await apiSeed.createNode(api, harness.agentAddr, { name: nodeName });
      const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: chainName,
      });
      const user = await apiSeed.createUser(api, { username: userName });
      await apiSeed.createSubscription(api, user.id, { name: subName, chain_ids: [chain.id] });
      await apiSeed.createAlertRule(api, { name: ruleName });

      await injectSessionCookies(page, api);
      await page.goto('/');
      await expect(page.getByRole('button', { name: /Search nodes, chains/ })).toBeVisible();

      // 1. Node entity via Meta+k
      await page.keyboard.press('Meta+k');
      const combobox = page.locator(
        'input[role="combobox"][aria-label="Search routes, commands, or cluster entities"]',
      );
      await expect(combobox).toBeFocused();
      await combobox.fill(nodeName);
      await page
        .getByRole('option', { name: new RegExp(nodeName) })
        .first()
        .click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}`));

      // 2. Chain entity
      await page.keyboard.press('Meta+k');
      await expect(combobox).toBeFocused();
      await combobox.fill(chainName);
      await page
        .getByRole('option', { name: new RegExp(chainName) })
        .first()
        .click();
      await expect(page).toHaveURL(/\/chains/);

      // 3. User entity -> UserDetailPage showing bob-mobile subscription
      await page.keyboard.press('Meta+k');
      await expect(combobox).toBeFocused();
      await combobox.fill(userName);
      await page
        .getByRole('option', { name: new RegExp(userName) })
        .first()
        .click();
      await expect(page).toHaveURL(new RegExp(`/users/${user.id}`));
      await expect(page.locator('table').getByText(subName, { exact: true })).toBeVisible();

      // 4. Alerts rule / route
      await page.keyboard.press('Meta+k');
      await expect(combobox).toBeFocused();
      await combobox.fill('Alerts');
      await page
        .getByRole('option', { name: /Alerts/i })
        .first()
        .click();
      await expect(page).toHaveURL(/\/alerts/);
    });

    test('T3-22: Docked sidebar toggle + ⌘K Quick Action + SSE Polling Fallback & Reconnect', async ({
      api,
      page,
    }) => {
      await injectSessionCookies(page, api);
      await page.goto('/');

      const rail = page.getByTestId('sidebar-rail');
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect(rail).toHaveAttribute('data-pinned', 'true');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
      await rail.getByTestId('sidebar-toggle').click();
      await expect(rail).toHaveAttribute('data-expanded', 'false');
      await expect(rail).toHaveAttribute('data-pinned', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);
      await rail.hover();
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect(rail).toHaveAttribute('data-pinned', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
      const hoverRailBox = await rail.boundingBox();
      const headerBox = await page.locator('header').boundingBox();
      expect(hoverRailBox).not.toBeNull();
      expect(headerBox).not.toBeNull();
      expect(hoverRailBox!.y).toBeGreaterThanOrEqual(headerBox!.y + headerBox!.height - 1);
      await page.mouse.move(700, 400);
      await expect(rail).toHaveAttribute('data-expanded', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);
      await rail.getByTestId('sidebar-toggle').click();
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect(rail).toHaveAttribute('data-pinned', 'true');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);

      // Quick Action via Command Palette
      await page.getByRole('button', { name: 'Search nodes, chains, and commands (Command K)' }).click();
      const combobox = page.locator('input[role="combobox"]');
      await combobox.fill('Create Chain');
      await page
        .getByRole('option', { name: /Create Chain/i })
        .first()
        .click();
      await expect(page).toHaveURL(/\/chains\/new/);

      // Simulate SSE stream failure -> Polling Fallback -> unroute & Reconnect
      await page.route('**/api/v1/events/stream', async (route) => {
        await route.fulfill({
          status: 503,
          contentType: 'application/json',
          body: JSON.stringify({ code: 'service_unavailable', error: 'simulated stream outage' }),
        });
      });

      await page.goto('/');
      await expect(page.getByText('Polling (15s)', { exact: true })).toBeVisible({ timeout: 20_000 });
      await page.unroute('**/api/v1/events/stream');
      await page.getByRole('button', { name: 'Reconnect live stream' }).click();
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible({
        timeout: 15_000,
      });
    });
  });
});
