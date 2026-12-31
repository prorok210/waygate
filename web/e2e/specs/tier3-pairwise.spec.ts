import type { Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import {
  buildCreateNodePayload,
  buildGatewayRawConfig,
  buildHaproxyNodePayload,
  RFC_NODES,
  RFC_PROBE_URL,
  uniqueSuffix,
} from '../fixtures/test-data';
import {
  ApiTestClient,
  apiSeed,
  confirmStepUpDialog,
  confirmStepUpDialogIfPrompted,
  drainAndCloseContext,
  expect,
  loginViaAPI,
  test,
} from '../fixtures/waygated-harness';
import { expectToast, resetRuntimeSettings } from '../fixtures/auth';
import { expectRadixSelectValue, selectRadixOption } from '../fixtures/radix-select';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function extractSubPath(subUrl: string): string {
  const parsed = new URL(subUrl, 'http://127.0.0.1');
  return `${parsed.pathname}${parsed.search}`;
}

test.describe('Tier 3 — Cross-Feature Pairwise Matrix', () => {
  if (
    process.env.WAYGATE_E2E_SHARDED === '1' ||
    process.argv.some((arg) => arg === '--shard' || arg.startsWith('--shard='))
  ) {
    test.describe.configure({ mode: 'parallel' });
  }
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
      await page
        .getByRole('radiogroup', { name: 'Egress Mode' })
        .getByRole('radio', { name: 'Gateway' })
        .click();
      await selectRadixOption(page, page.locator('#chain-egress-gateway-select'), String(gateway.id));
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));

      await page.getByRole('button', { name: 'Save Draft' }).click();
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
      api,
      harness,
      tertiaryMockAgent,
      page,
    }) => {
      await tertiaryMockAgent.setOptions({
        coreType: 'xray',
        egressIp: '198.51.100.88',
        rttMs: 24,
      });

      const nodeAlpha = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('xray-mid'),
      });
      const nodeBeta = await api.post<{ id: number; name: string }>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr, {
          name: uniqueSuffix('hp-entry'),
        }),
      );
      const nodeGamma = await api.post<{ id: number; name: string }>(
        '/api/v1/nodes',
        buildCreateNodePayload(harness.tertiaryAgentAddr, {
          name: uniqueSuffix('xray-exit'),
          public_ipv4: RFC_NODES.gamma.public_ipv4,
          public_ipv6: RFC_NODES.gamma.public_ipv6,
          wg_ip: RFC_NODES.gamma.wg_ip,
          reality_sni: RFC_NODES.gamma.reality_sni,
        }),
      );

      await injectSessionCookies(page, api);
      await page.goto('/chains');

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

      await page.getByRole('button', { name: 'Save Draft' }).click();
      await expect(page.locator('[data-testid="chain-detail-submit-error"]')).toHaveCount(0);
      await expect(page).toHaveURL(/\/chains\/\d+$/);

      await page.getByRole('button', { name: 'Probe Chain' }).click();
      const probeTable = page.locator('[data-testid="chain-probe-table"]');
      await expect(probeTable.locator('[data-testid^="probe-row-rtt-"]').first()).toBeVisible();

      const audit = await api.get<Schemas['AuditListResponse']>('/api/v1/audit?action=chain.create&limit=10');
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

      const links = await api.get<Schemas['SubscriptionPreviewDTO']>(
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
      const oldLinks = await api.get<Schemas['SubscriptionPreviewDTO']>(
        `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
      );
      const oldPath = extractSubPath(oldLinks.sub_url);

      await injectSessionCookies(page, api);
      await page.goto(`/subscriptions?sub=${seed.subscription.id}`);

      await expect(page.getByRole('button', { name: 'Copy Xray link' })).toBeVisible();
      await page.getByRole('button', { name: 'Rotate Token' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke & Reissue' }).click();

      await expectToast(page, 'Subscription token rotated');

      const newLinks = await api.get<Schemas['SubscriptionPreviewDTO']>(
        `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
      );
      const newPath = extractSubPath(newLinks.sub_url);
      expect(newPath).not.toBe(oldPath);

      const oldFetch = await page.request.get(`${harness.subUrl}${oldPath}?format=vless`);
      expect(oldFetch.status()).toBe(404);

      const newFetch = await page.request.get(`${harness.subUrl}${newPath}?format=vless`);
      expect(newFetch.status()).toBe(200);
      const refreshedSub = await api.get<{ vless_uuid: string }>(
        `/api/v1/subscriptions/${seed.subscription.id}`,
      );
      expect(refreshedSub.vless_uuid).not.toBe(seed.subscription.vless_uuid);
      const newBody = (await newFetch.text()).trim();
      const decodedNewBody = Buffer.from(newBody, 'base64').toString('utf8');
      expect(decodedNewBody).toContain(refreshedSub.vless_uuid);
      expect(decodedNewBody).not.toContain(seed.subscription.vless_uuid);

      await page.goto('/audit');
      await selectRadixOption(page, page.locator('#audit-filter-action'), 'subscription.rotate_token');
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
      await expectToast(page, 'Probe defaults saved');

      await page.goto('/gateways');

      const gwRow = page.locator('tr', { hasText: seed.gateway.name });
      await gwRow.getByRole('button', { name: 'Probe', exact: true }).click();
      await expectToast(page, `Probe Succeeded · ${seed.gateway.name}`);
      await expect(gwRow.getByText(/\d+\s*ms\s*✓/)).toBeVisible();

      await mockAgent.setOptions({ failProbe: true });
      await gwRow.getByRole('button', { name: 'Probe', exact: true }).click();
      await expectToast(page, `Probe Failed · ${seed.gateway.name}`);
      await expect(gwRow.getByText('Probe Failed')).toBeVisible();

      await mockAgent.setOptions({ failProbe: false });
      await expect(gwRow.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
      await gwRow.getByText(seed.gateway.name, { exact: true }).click();
      await expect(page.getByTestId('gateway-detail-drawer')).toBeVisible();
      await page.getByTestId('gateway-detail-edit-button').click();
      await page.locator('#gw-raw-config').fill(buildGatewayRawConfig('socks', '203.0.113.55'));
      await page.getByRole('button', { name: 'Save Gateway' }).click();
      await expectToast(page, `Gateway ${seed.gateway.name} updated`);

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

  test.describe('Cluster B: DNS Provider + Node -> Edit -> IP Check & Host IP Auto-Detection / Drift', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-06: DNS Provider + Node binding -> S13 EditProviderDrawer Secret Rotation -> S05 IP & DNS tab', async ({
      api,
      harness,
      page,
    }) => {
      const legacySecret = 'example-cf-token-v1';
      const rotatedSecret = 'example-cf-token-v2';
      const provider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('cf-v1'),
        kind: 'cloudflare',
        config: { api_token: legacySecret },
      });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-prov'),
        dns_provider_id: provider.id,
      });
      const updatedProvName = uniqueSuffix('cf-v2');

      await injectSessionCookies(page, api);
      await page.goto('/settings?tab=dns');

      const provRow = page.locator('tr', { hasText: provider.name });
      await expect(provRow.getByTestId('provider-bound-nodes-trigger')).toHaveText('1');
      await provRow.getByTestId('provider-bound-nodes-trigger').click();
      await expect(page.getByTestId('provider-bound-nodes-popover')).toContainText(node.name);
      await page.keyboard.press('Escape');
      await provRow.getByText(provider.name).click();
      await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
      await page.getByTestId('provider-detail-edit-button').click();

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

      await page.goto(`/nodes/${node.id}`);
      const dnsChip = page.getByTestId('node-dns-provider-chip');
      await expect(dnsChip).toContainText(updatedProvName);
      await dnsChip.click();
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

      await page.goto(`/nodes/${node.id}`);
      await page.getByTestId('node-run-ip-check-btn').click();
      await expectToast(page, 'IP health check completed');
      await page.getByTestId('node-ip-checks-history-btn').click();
      await expect(
        page.getByTestId('node-ip-checks-drawer').locator('table').getByText('198.51.100.10:8443').first(),
      ).toBeVisible();

      await page.goto('/');
      await expect(page.getByRole('button', { name: 'Run IP Checks' })).toHaveCount(0);
      await expect(
        page.getByRole('region', { name: 'Live Fleet Health' }).getByText(node.name),
      ).toBeVisible();
      await expect(page.getByRole('region', { name: 'IP Health & Active Rotations' })).toHaveCount(0);

      await page.keyboard.press('Control+k');
      const paletteCombo = page
        .getByRole('dialog', { name: 'Command palette and search' })
        .getByRole('combobox');
      await paletteCombo.fill('Run IP Checks');
      await expect(page.getByRole('option', { name: /Run IP Checks/i })).toHaveCount(0);
      await paletteCombo.fill('Add Node');
      await page
        .getByRole('option', { name: /Add Node/i })
        .first()
        .click();
      await expect(page).toHaveURL(/\/nodes/);
    });

    test('T3-08: Host-native IP auto-fill when unspecified -> drift detection on IP change -> one-click Apply & Edit IP drawer', async ({
      api,
      harness,
      mockAgent,
      page,
    }) => {
      await mockAgent.setOptions({ detectedIpv4: '198.51.100.44' });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-autofill'),
        public_ipv4: '',
        public_ipv6: '',
      });

      // Control plane auto-fills empty public_ipv4 from agent /health without flagging drift.
      await expect
        .poll(
          async () => {
            const detail = await api.get<{ node: Schemas['NodeDTO'] }>(`/api/v1/nodes/${node.id}/detail`);
            return detail.node.public_ipv4 === '198.51.100.44' && !detail.node.ipv4_drift;
          },
          { timeout: 15_000 },
        )
        .toBe(true);

      // Simulate host IP change -> waygated preserves configured IP and flags drift.
      await mockAgent.setOptions({ detectedIpv4: '203.0.113.44' });
      await expect
        .poll(
          async () => {
            const detail = await api.get<{ node: Schemas['NodeDTO'] }>(`/api/v1/nodes/${node.id}/detail`);
            return detail.node.ipv4_drift && detail.node.detected_ipv4 === '203.0.113.44';
          },
          { timeout: 15_000 },
        )
        .toBe(true);

      await injectSessionCookies(page, api);
      await page.goto(`/nodes/${node.id}`);

      await expect(page.getByTestId('host-ip-drift-banner')).toContainText('198.51.100.44 → 203.0.113.44');
      await page.getByTestId('apply-detected-ip-btn').click();
      await expectToast(page, 'Detected IP applied');
      await expect(page.getByTestId('host-ip-drift-banner')).toHaveCount(0);

      // Duplicate Edit IP button is removed; header Edit Node opens EditNodeDrawer with updated IP.
      await expect(page.getByTestId('node-edit-ip-btn')).toHaveCount(0);
      await page.getByTestId('node-edit-button').click();
      const editDialog = page.getByRole('dialog');
      await expect(editDialog.getByLabel(/Public IPv4/i)).toHaveValue('203.0.113.44');
      await editDialog.getByRole('button', { name: 'Cancel' }).click();
    });

    test('T3-09: DNS provider delete bound-node warning -> Node unbind (S05) -> Provider cleanup (S13)', async ({
      api,
      harness,
      page,
    }) => {
      const provider = await apiSeed.createProvider(api, {
        name: uniqueSuffix('prov-unbind'),
        kind: 'cloudflare',
      });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        name: uniqueSuffix('node-unbind'),
        dns_provider_id: provider.id,
      });

      await injectSessionCookies(page, api);
      await page.goto('/settings?tab=dns');

      const row = page.locator('tr', { hasText: provider.name });
      const nonZeroTrigger = row.getByTestId('provider-bound-nodes-trigger');
      await expect(nonZeroTrigger).toHaveText('1');
      const nonZeroPillBox = await nonZeroTrigger.locator('.waygate-pill').boundingBox();
      expect(nonZeroPillBox).not.toBeNull();
      await row.getByRole('button', { name: 'Delete' }).click();
      await expect(page.getByRole('alertdialog')).toContainText(node.name);
      await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click();

      await page.goto(`/nodes/${node.id}`);
      await page.getByTestId('node-dns-provider-chip').click();
      await page.getByTestId('node-providers-edit-btn').click();
      await page.getByTestId('node-detail-providers-unbind-dns-provider').click();
      await page.getByTestId('node-providers-save-btn').click();
      await expectToast(page, 'DNS provider binding updated');

      await page.reload();
      await expect(page.getByTestId('node-dns-provider-chip')).toHaveCount(0);
      await expect(page.getByTestId('node-bind-provider-button')).toBeVisible();

      await page.goto('/settings?tab=dns');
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
      await expectToast(page, `Provider ${provider.name} deleted`);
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
      await page.getByRole('button', { name: 'New Rule', exact: true }).first().click();

      await page.locator('#rule-name').fill(ruleName);
      await selectRadixOption(page, page.locator('#rule-metric'), 'cpu_pct');
      await selectRadixOption(page, page.locator('#rule-operator'), '>');
      await page.locator('#rule-threshold').fill('80');
      await page.locator('#rule-duration-sec').fill('0');
      await selectRadixOption(page, page.locator('#rule-severity'), 'critical');
      await page.getByRole('button', { name: 'Create Rule' }).click();
      await expectToast(page, 'Custom alert rule created');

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
      await expectToast(page, 'Alert muted for 1 hour');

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
      await expectToast(page, 'Alert mute removed');

      await mockAgent.setOptions({ cpuPct: 14.2 });
      await expect
        .poll(
          async () => {
            const evs = await api.get<Schemas['AlertEventListResponse']>(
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
      await page.getByRole('button', { name: 'Test on Agent', exact: true }).click();
      await expectToast(page, 'Validation passed');

      await page.getByRole('button', { name: 'Apply Now' }).click();
      await expectToast(page, 'Configuration saved & applied');

      await page.goto('/');
      const fleetRow = page.locator(`[data-testid="fleet-node-row-${node.id}"]`);
      await expect(fleetRow).toBeVisible();
      await fleetRow.getByRole('button', { name: `Sync ${node.name}` }).click();
      await expectToast(page, 'Node synced');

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
      await page.getByRole('button', { name: 'Apply Now' }).click();

      await expect(page.getByText('Saved Without Live Apply')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Retry Sync' })).toBeVisible();

      await mockAgent.setOptions({ failApply: false });
      await page.getByRole('button', { name: 'Retry Sync' }).click();
      await expectToast(page, 'Node synced cleanly');

      await page.goto('/');
      const fleetRow = page.locator(`[data-testid="fleet-node-row-${node.id}"]`);
      await fleetRow.getByRole('button', { name: `Restart ${node.name}` }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Restart Core' }).click();
      await expectToast(page, 'Node core restarted');
    });

    test('T3-16: S05 concurrent Remote Status Updated banner + Reset to Defaults + AddNodeDrawer dirty discard guard', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ allowUnsafeRawConfig: true });
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      const node = await apiSeed.createNode(api, isolated.agentAddr, {
        name: uniqueSuffix('node-remote'),
      });

      await injectSessionCookies(page, api);
      await page.goto(`${isolated.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).click();
      await page.locator('#add-node-name').fill('unsaved-node-draft');
      await page.keyboard.press('Escape');
      await expect(page.getByText('You have unsaved changes. Discard them?')).toBeVisible();
      await page.getByRole('button', { name: 'Keep Editing' }).click();
      await expect(page.locator('#add-node-name')).toHaveValue('unsaved-node-draft');
      await page.keyboard.press('Escape');
      await page.getByRole('button', { name: 'Discard Changes' }).click();
      await expect(page.getByRole('dialog')).toBeHidden();

      await page.goto(`${isolated.baseURL}/nodes/${node.id}/core/edit`);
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

      // Switch to raw mode, confirm StepUpDialog, save valid raw config, and Reset to Defaults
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
      await page.getByRole('button', { name: 'Apply Now' }).click();
      await confirmStepUpDialog(page, isolated.adminCredentials.password);
      await expectToast(page, 'Configuration saved & applied');
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));

      await page.getByTestId('core-edit-config-btn').click();
      await page.getByRole('button', { name: 'Reset to Defaults' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Reset & Apply' }).click();
      await expectToast(page, 'Reset to Builder configuration');
    });
  });

  test.describe('Cluster E: Settings Persistence, Sandboxed XSS Isolation & Diagnostics (S17 -> sub_listen -> S14)', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('T3-19: Cross-tab settings persistence, sandboxed sub-page XSS isolation & audit logging (S17 -> sub_listen -> S14)', async ({
      api,
      harness,
      browser,
    }) => {
      const ctx = await browser.newContext({ baseURL: harness.baseURL });
      await ctx.addCookies(api.toPlaywrightCookies());
      const page1 = await ctx.newPage();
      const page2 = await ctx.newPage();

      try {
        const seed = await apiSeed.seedClusterBaseline(api, harness.agentAddr);

        await page2.goto('/nodes');
        await expect(page2.getByRole('heading', { name: 'Nodes', exact: true })).toBeVisible();

        // Update General, Core, and SubPage settings in Page 1
        await page1.goto('/settings');
        await page1.locator('#general-profile-title').fill('Waygate Edge Lab');
        await page1.locator('#general-sub-prefix').fill('/edge-sub');
        await page1.getByRole('button', { name: 'Save General Settings' }).click();
        await expectToast(page1, 'General settings saved');

        await page1.locator('#settings-tab-clients').click();
        await page1.getByRole('radio', { name: 'Export Templates' }).click();
        await page1.locator('#core-default-fingerprint').fill('safari');
        await page1.getByRole('button', { name: 'Save Export Settings' }).click();
        await expectToast(page1, 'Export templates saved');

        await page1.getByRole('radio', { name: 'Subscription Page' }).click();
        await page1.locator('#subpage-title').fill('Edge Access Portal');
        await page1.getByRole('button', { name: 'Save Page Settings' }).click();
        await expectToast(page1, 'Subscription page saved');
        await expect(
          page1.locator('iframe[sandbox=""][title="Subscription landing page preview"]'),
        ).toBeVisible();

        // Without reloading Page 2, perform a mutating create node via UI while Page 1 updates settings (T4-08 verifies CSRF rotation sync on password change)
        await page2.getByRole('button', { name: 'Add Node' }).click();
        const extraNodeName = uniqueSuffix('csrf-node');
        await page2.locator('#add-node-name').fill(extraNodeName);
        await page2.locator('#add-node-agent-addr').fill(harness.secondaryAgentAddr);
        await page2.getByRole('button', { name: 'Create Node' }).click();
        await expectToast(page2, `Node ${extraNodeName} created`);

        const links = await api.get<Schemas['SubscriptionPreviewDTO']>(
          `/api/v1/subscriptions/${seed.subscription.id}/subscription`,
        );
        const subPath = extractSubPath(links.sub_url);
        expect(subPath.startsWith('/edge-sub/')).toBe(true);

        const htmlRes = await page1.request.get(`${harness.subUrl}${subPath}?format=html`);
        expect(htmlRes.status()).toBe(200);
        expect(await htmlRes.text()).toContain('Edge Access Portal');

        // Active <script> tags are rejected fail-closed; safe custom HTML previews inside sandboxed iframe + Reset to Defaults
        await page1.getByLabel('Enable Custom HTML Template').check();
        await page1
          .locator('#subpage-custom-html')
          .fill(
            '<!DOCTYPE html><html><body><h1>{{.Title}}</h1><script>window.parent.__xss=1</script></body></html>',
          );
        const badPreview = page1.waitForResponse(
          (res) =>
            res.url().endsWith('/api/v1/settings/subscription-page/preview') &&
            res.request().method() === 'POST',
        );
        await page1.getByRole('button', { name: 'Refresh Preview' }).click();
        expect((await badPreview).status()).toBe(400);
        const parentXss = await page1.evaluate(() => (window as unknown as { __xss?: unknown }).__xss);
        expect(parentXss).toBeUndefined();

        await page1
          .locator('#subpage-custom-html')
          .fill('<!DOCTYPE html><html><body><h1>{{.Title}}</h1><p>Static Safe Portal</p></body></html>');
        const safePreview = page1.waitForResponse(
          (res) =>
            res.url().endsWith('/api/v1/settings/subscription-page/preview') &&
            res.request().method() === 'POST',
        );
        await page1.getByRole('button', { name: 'Refresh Preview' }).click();
        expect((await safePreview).status()).toBe(200);

        const iframe = page1.locator('iframe[sandbox=""][title="Subscription landing page preview"]');
        await expect(iframe).toBeVisible();
        await expect(iframe).toHaveAttribute('srcdoc', /Static Safe Portal/);

        await page1.getByRole('button', { name: 'Reset to Defaults' }).click();
        await page1.getByRole('alertdialog').getByRole('button', { name: 'Reset to Defaults' }).click();
        await expectToast(page1, 'Subscription page reset');

        await page1.goto('/audit?target_kind=settings');
        await expect(
          page1
            .locator('table')
            .getByText(/^settings(?::.*)?$/)
            .first(),
        ).toBeVisible();
      } finally {
        await drainAndCloseContext(ctx);
        await resetRuntimeSettings(api);
      }
    });

    test('T3-20: Settings Telegram (write-only token) & System PostgreSQL Status (S17) -> Audit (S14)', async ({
      api,
      harness,
      page,
    }) => {
      const syntheticToken = '123456:SYNTHETIC_TEST_TOKEN';

      try {
        await injectSessionCookies(page, api);
        await page.goto('/settings?tab=telegram');

        await page.getByLabel('Enable Telegram Alert Delivery').check();
        await page.locator('#telegram-bot-token').fill(syntheticToken);
        await expect(page.locator('#telegram-api-base-url')).toHaveCount(0);
        await page.locator('#telegram-chat-id-input').fill('-1001234567890');
        await page.getByRole('button', { name: 'Add Chat ID' }).click();
        await page.getByRole('button', { name: 'Save Telegram Settings' }).click();
        await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
        await expectToast(page, 'Telegram settings saved');
        await expect(page.getByText('Token Configured')).toBeVisible();

        const domSnapshot = await page.content();
        expect(domSnapshot).not.toContain(syntheticToken);

        await page.locator('#settings-tab-access').click();
        await page.getByRole('radio', { name: 'System Diagnostics' }).click();
        const dbSection = page.locator('section', {
          has: page.getByRole('heading', { name: 'PostgreSQL Database' }),
        });
        await expect(dbSection).toBeVisible();
        await expect(dbSection.getByText('Healthy')).toBeVisible();
        await expect(dbSection.getByText('PostgreSQL', { exact: true })).toBeVisible();
        await expect(dbSection.getByText(/^v\d+$/)).toBeVisible();
        await expect(dbSection.getByText(/pg_dump/i)).toBeVisible();
        await dbSection.getByRole('button', { name: 'Refresh' }).click();
        await expect(dbSection.getByText('Healthy')).toBeVisible();

        await page.goto('/audit');
        await expect(page.getByText('settings.telegram.update').first()).toBeVisible();
      } finally {
        await resetRuntimeSettings(api);
      }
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
