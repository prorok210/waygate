import { execFile } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { promisify } from 'node:util';
import type { Schemas } from '../../src/api/types';
import { selectRadixOption } from '../fixtures/radix-select';
import { buildCreateAdminPayload, uniqueSuffix } from '../fixtures/test-data';
import {
  ApiTestClient,
  confirmStepUpDialog,
  ensureWaygateAgentBinary,
  expect,
  expectToast,
  loginViaAPI,
  REPO_ROOT,
  stepUpViaAPI,
  test,
} from '../fixtures/waygated-harness';

const execFileAsync = promisify(execFile);

function unquoteShellToken(raw: string): string {
  if (raw.startsWith("'") && raw.endsWith("'")) {
    return raw.slice(1, -1).replaceAll(`'"'"'`, "'");
  }
  return raw;
}

function parseJoinCommandFlags(cmd: string): {
  server: string;
  token: string;
  caSha256: string;
  name?: string;
} {
  const tokenMatch = cmd.match(/WAYGATE_JOIN_TOKEN=('(?:[^']|'"'"')*'|[^\s]+)/);
  const extract = (flag: string): string => {
    const match = cmd.match(new RegExp(`--${flag}\\s+('(?:[^']|'"'"')*'|[^\\s]+)`));
    return match?.[1] ? unquoteShellToken(match[1]) : '';
  };
  return {
    server: extract('server'),
    token: tokenMatch?.[1] ? unquoteShellToken(tokenMatch[1]) : '',
    caSha256: extract('ca-sha256'),
    name: extract('name') || undefined,
  };
}

test.describe('R2 Security: Offline PKI Revoke UI, RBAC & Allowlisted Custom API Origins', () => {
  test('revokes offline reverse-node mTLS cert as Owner with Step-Up and launches Re-enroll join token while hiding action from Operator', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const agentBin = await ensureWaygateAgentBinary();
    const isolated = await startIsolated({ withReverseTunnel: true });

    const ownerApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(ownerApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await stepUpViaAPI(ownerApi, isolated.adminCredentials.password);

    // 1. Create an Operator admin to verify RBAC hiding of Revoke certificate.
    const opPayload = buildCreateAdminPayload({ role: 'operator' });
    await ownerApi.post('/api/v1/admins', opPayload);

    // 2. Enroll a real waygate-agent over reverse tunnel (persists last_cert_serial_hex + expiry),
    //    and do NOT keep the agent running so the reverse node is offline.
    const nodeName = uniqueSuffix('rev-offline-pki');
    const createdTok = await ownerApi.post<Schemas['CreateNodeJoinTokenResponse']>(
      '/api/v1/node-join-tokens',
      { node_name: nodeName, ttl_minutes: 15, enabled: true },
    );
    const parsed = parseJoinCommandFlags(createdTok.join_command);
    const agentDataDir = path.join(isolated.metadata.runDir, `agent-${nodeName}`);
    fs.mkdirSync(agentDataDir, { recursive: true, mode: 0o700 });

    await execFileAsync(
      agentBin,
      [
        'join',
        '--server',
        parsed.server,
        '--ca-sha256',
        parsed.caSha256,
        '--name',
        nodeName,
        '--data-dir',
        agentDataDir,
      ],
      {
        cwd: REPO_ROOT,
        timeout: 15_000,
        env: { ...process.env, WAYGATE_JOIN_TOKEN: parsed.token },
      },
    );

    const nodes = await ownerApi.get<Schemas['NodeListResponse']>('/api/v1/nodes');
    const enrolled = nodes.items.find((n) => n.name === nodeName);
    expect(enrolled).toBeDefined();
    expect(enrolled?.last_cert_serial_hex).toBeTruthy();
    expect(enrolled?.last_cert_expires_at).toBeTruthy();
    const serialHex = enrolled!.last_cert_serial_hex!;

    // 3. Operator sees active cert metadata tooltip, but MUST NOT see the Owner-only Revoke certificate menu item.
    const opApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(opApi, opPayload.username, opPayload.password);
    await page.context().clearCookies();
    await page.context().addCookies(opApi.toPlaywrightCookies());
    await page.goto(`${isolated.baseURL}/nodes/${enrolled!.id}`);
    await expect(page.getByTestId('node-cert-meta')).toHaveAttribute('title', new RegExp(serialHex));
    await page.getByTestId('node-more-actions-btn').click();
    await expect(page.getByRole('menuitem', { name: 'Delete Node' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Revoke Agent mTLS Cert' })).toHaveCount(0);
    await page.keyboard.press('Escape');

    // 4. Fresh un-stepped-up Owner session sees Revoke certificate -> confirms -> Step-Up -> Re-enroll join command.
    const freshOwnerApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(freshOwnerApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await page.context().clearCookies();
    await page.context().addCookies(freshOwnerApi.toPlaywrightCookies());
    await page.goto(`${isolated.baseURL}/nodes/${enrolled!.id}`);

    await expect(page.getByTestId('node-cert-meta')).toHaveAttribute('title', new RegExp(serialHex));
    await page.getByTestId('node-more-actions-btn').click();
    await page.getByRole('menuitem', { name: 'Revoke Agent mTLS Cert' }).click();

    const revokeDialog = page.getByRole('dialog');
    await expect(revokeDialog).toBeVisible();
    await expect(revokeDialog.getByTestId('revoke-pki-known-serial')).toContainText(serialHex);
    await revokeDialog.getByTestId('revoke-pki-reason-input').fill('e2e offline compromise drill');
    await revokeDialog.getByTestId('confirm-revoke-pki-btn').click();

    // Un-stepped-up Owner must pass Step-Up verification before revocation executes.
    await confirmStepUpDialog(page, isolated.adminCredentials.password);

    await expectToast(page, `Certificate revoked · ${nodeName}`);
    await expect(revokeDialog.getByTestId('revoke-pki-success-state')).toContainText(serialHex);

    // Clicking Create Join Token / Re-enroll immediately opens NodeJoinCommandDialog
    // without pre-pinning the conflicting revoked node name.
    await revokeDialog.getByTestId('post-revoke-reenroll-btn').click();
    await expect(page.getByRole('heading', { name: 'Node Join Command' })).toBeVisible({ timeout: 10_000 });
    await expect(page.getByTestId('revoke-join-token-btn')).toBeVisible();
    await expect(page.getByRole('dialog')).not.toContainText(`--name ${nodeName}`);
  });

  test('exposes allowed_custom_api_origins as dropdown in Telegram and Cloudflare provider UI and enforces fresh credentials + Step-Up on change', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const tgProxy = 'https://tg-proxy.example.com';
    const cfProxy = 'https://cf-proxy.example.com';
    const isolated = await startIsolated({
      allowedCustomApiOrigins: [tgProxy, cfProxy],
    });

    const freshOwnerApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(freshOwnerApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await page.context().addCookies(freshOwnerApi.toPlaywrightCookies());

    // 1. Telegram tab renders selectable API Base URL dropdown with allowlisted origins.
    await page.goto(`${isolated.baseURL}/settings?tab=telegram`);
    const tgSelect = page.locator('#telegram-api-base-url');
    await expect(tgSelect).toBeVisible();
    await selectRadixOption(page, tgSelect, tgProxy);

    // Changing origin without providing a fresh token is rejected client-side.
    await page.getByRole('button', { name: 'Save Telegram Settings' }).click();
    await expect(page.getByText(/Re-enter the Telegram bot token/i)).toBeVisible();

    // Entering fresh token + submitting triggers Step-Up, then saves cleanly.
    await page.locator('#telegram-bot-token').fill('123456:E2E_PROXY_TG_TOKEN');
    await page.getByRole('button', { name: 'Save Telegram Settings' }).click();
    await confirmStepUpDialog(page, isolated.adminCredentials.password);
    await expectToast(page, 'Telegram settings saved');

    await page.reload();
    await expect(page.locator('#telegram-api-base-url')).toContainText(tgProxy);

    // 2. Cloudflare provider Create + Edit renders selectable base_url in Advanced and forces fresh API token on change.
    const zoneRequests: Array<Record<string, unknown>> = [];
    await page.route('**/api/v1/providers/zones', async (route) => {
      const bodyText = route.request().postData() ?? '{}';
      zoneRequests.push(JSON.parse(bodyText) as Record<string, unknown>);
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          items: [{ id: 'zone-e2e-01', name: 'example.com', status: 'active' }],
        }),
      });
    });

    await page.goto(`${isolated.baseURL}/settings?tab=dns`);
    await page.getByRole('button', { name: 'Add Provider' }).first().click();
    const createDialog = page.getByRole('dialog');
    await createDialog.locator('#add-prov-name').fill('cf-proxy-e2e');
    await createDialog.locator('#provider-field-api_token').fill('synthetic-initial-cf-token');
    await createDialog.getByRole('button', { name: 'Create Provider' }).click();
    await expect(createDialog).toBeHidden();

    // Open read-only detail drawer -> EditProviderDrawer -> Advanced -> change base_url -> API Token expands as required -> Save with fresh token.
    const cfProxyBaseUrl = `${cfProxy}/client/v4`;
    zoneRequests.length = 0;
    await page.locator('tr', { hasText: 'cf-proxy-e2e' }).getByText('cf-proxy-e2e').click();
    await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
    await page.getByTestId('provider-detail-edit-button').click();
    const editDialog = page.getByRole('dialog');
    await expect(editDialog.getByTestId('saved-secret-api_token')).toBeVisible();
    await expect.poll(() => zoneRequests.length).toBe(1);
    expect(zoneRequests[0]).not.toHaveProperty('config');

    await editDialog.getByRole('button', { name: /Advanced/i }).click();
    await selectRadixOption(page, editDialog.locator('#edit-provider-field-base_url'), cfProxyBaseUrl);

    await expect(editDialog.getByTestId('saved-secret-api_token')).toHaveCount(0);
    // Changing base_url without a fresh token must not trigger a spurious zones lookup.
    expect(zoneRequests).toHaveLength(1);
    await editDialog.getByRole('button', { name: 'Save Changes' }).click();
    await expect(editDialog.getByText(/Re-enter API Token when changing the API base URL/i)).toBeVisible();

    await editDialog.locator('#edit-provider-field-api_token').fill('synthetic-rotated-cf-token');
    await editDialog.getByRole('button', { name: 'Save Changes' }).click();
    await expect(editDialog).toBeHidden();

    // Re-opening EditProviderDrawer with a saved custom base_url loads zones with provider_id only (no config -> no step-up).
    zoneRequests.length = 0;
    await page.locator('tr', { hasText: 'cf-proxy-e2e' }).getByText('cf-proxy-e2e').click();
    await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
    await page.getByTestId('provider-detail-edit-button').click();
    await expect(editDialog.getByTestId('saved-secret-api_token')).toBeVisible();
    await expect.poll(() => zoneRequests.length).toBe(1);
    expect(zoneRequests[0]).not.toHaveProperty('config');
    await page.keyboard.press('Escape');
    await expect(editDialog).toBeHidden();

    const listResp = await freshOwnerApi.get<Schemas['ProviderListResponse']>('/api/v1/providers');
    const saved = listResp.items.find((p) => p.name === 'cf-proxy-e2e');
    expect(saved?.public_config).toEqual(expect.objectContaining({ base_url: cfProxyBaseUrl }));
  });
});
