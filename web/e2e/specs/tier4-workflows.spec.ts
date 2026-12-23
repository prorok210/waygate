import type { Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import { buildGatewayRawConfig, RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import {
  type ApiTestClient,
  apiSeed,
  drainAndCloseContext,
  expect,
  test,
} from '../fixtures/waygated-harness';
import {
  confirmStepUpDialog,
  dismissAllToasts,
  expectToast,
  generateTotpCode,
  waitForSafeTotpWindow,
} from '../fixtures/auth';
import {
  expectRadixSelectValue,
  findRadixOptionValueByText,
  getRadixSelectValue,
  selectRadixOption,
} from '../fixtures/radix-select';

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
    await page.getByRole('button', { name: /verify|confirm|sign in/i }).click();
  }

  await page.waitForFunction(() => !window.location.pathname.startsWith('/login'), null, {
    timeout: 15_000,
  });
}

function extractSubPath(subUrl: string): string {
  const parsed = new URL(subUrl, 'http://127.0.0.1');
  return parsed.pathname;
}

test.describe('Tier 4 — Real-World Operator Workflows', () => {
  if (
    process.env.WAYGATE_E2E_SHARDED === '1' ||
    process.argv.some((arg) => arg === '--shard' || arg.startsWith('--shard='))
  ) {
    test.describe.configure({ mode: 'parallel' });
  }

  test('T4-01: Greenfield Cluster Bootstrap (S00 -> S01 -> S04 keygen -> S05 hostinfo -> S07 -> S06b 2-hop -> S06 probe -> S08 -> S10 QR)', async ({
    harness,
    resetState,
    page,
  }) => {
    test.setTimeout(90_000);
    await resetState();
    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        if (
          msg.text() ===
            'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
          msg.location().url.endsWith('/api/v1/auth/me')
        ) {
          return;
        }
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => pageErrors.push(err.message));

    await loginViaUIAt(page, harness.baseURL, harness.adminUsername, harness.adminPassword);
    await expect(page.getByRole('heading', { name: 'Cluster setup checklist' })).toBeVisible();

    // 1. Onboard agent-first relay & exit nodes, then activate HAProxy & Xray cores on NodeDetailPage
    const relayName = uniqueSuffix('boot-relay');
    const exitName = uniqueSuffix('boot-exit');

    await page.getByRole('link', { name: 'Nodes' }).first().click();
    await page.getByRole('button', { name: 'Add Node' }).first().click();
    await page.locator('#add-node-name').fill(relayName);
    await page.locator('#add-node-agent-addr').fill(harness.secondaryAgentAddr);
    await page.getByTestId('node-settings-toggle').click();
    await page.locator('#add-node-wg-ip').fill(RFC_NODES.beta.wg_ip);
    await page.locator('#add-node-ipv4').fill(RFC_NODES.beta.public_ipv4);
    await page.getByRole('button', { name: 'Create Node' }).click();
    await expectToast(page, `Node ${relayName} created`);

    await page.getByRole('button', { name: 'Add Node' }).click();
    await page.locator('#add-node-name').fill(exitName);
    await page.locator('#add-node-agent-addr').fill(harness.agentAddr);
    await page.getByTestId('node-settings-toggle').click();
    await page.locator('#add-node-wg-ip').fill(RFC_NODES.alpha.wg_ip);
    await page.locator('#add-node-domain').fill('alpha.example.com');
    await page.locator('#add-node-ipv4').fill(RFC_NODES.alpha.public_ipv4);
    await page.getByRole('button', { name: 'Create Node' }).click();
    await expectToast(page, `Node ${exitName} created`);

    // Activate HAProxy on relay node via Core Setup screen
    await page.getByRole('link', { name: relayName }).first().click();
    await page.locator('#node-tab-core').click();
    await expect(page.getByTestId('node-core-setup-view')).toBeVisible();
    await page.getByTestId('activate-core-haproxy').click();
    await expect(page).toHaveURL(/\/nodes\/\d+\/core\/edit\?driver=haproxy/);
    await expect(page.getByRole('heading', { level: 1, name: 'Configure HAProxy' })).toBeVisible();
    await page.getByRole('button', { name: 'Activate & Apply' }).click();
    await expect(page).toHaveURL(/\/nodes\/\d+\?tab=core/);
    await expect(page.getByTestId('core-runtime-card')).toContainText('HAProxy');

    // 2. Verify S05 mTLS health, live Overview host info, and activate Xray + REALITY on exit node
    await page.getByRole('link', { name: 'Nodes' }).first().click();
    await page.getByRole('link', { name: exitName }).first().click();
    await expect(page).toHaveURL(/\/nodes\/\d+/);
    await expect(page.getByText('4 vCPU').first()).toBeVisible();
    await expect(page.getByText(/6\.1\.0-25-amd64.*\(bbr\)/)).toBeVisible();
    await expect(page.getByText(/Debian GNU\/Linux 12/)).toBeVisible();

    await page.locator('#node-tab-core').click();
    await expect(page.getByTestId('node-core-setup-view')).toBeVisible();
    await page.getByTestId('activate-core-xray').click();
    await expect(page).toHaveURL(/\/nodes\/\d+\/core\/edit\?driver=xray/);
    await expect(page.getByRole('heading', { level: 1, name: 'Configure Xray' })).toBeVisible();
    const [keygenRes] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes('/api/v1/nodes/reality-keygen') && res.request().method() === 'POST',
      ),
      page.getByRole('button', { name: /Generate REALITY Keypair/i }).click(),
    ]);
    expect(keygenRes.status()).toBe(200);
    await expect(page.getByTestId('xray-reality-public-key')).toBeVisible();
    await page.locator('#core-xray-reality-sni').fill(RFC_NODES.alpha.reality_sni);
    await page.getByRole('button', { name: 'Activate & Apply' }).click();
    await expect(page).toHaveURL(/\/nodes\/\d+\?tab=core/);
    await expect(page.getByTestId('core-runtime-card')).toContainText('Xray');
    await expect(page.getByTestId('core-runtime-card')).toContainText('Running');

    // 3. Create SOCKS5 External Gateway (S07)
    const gwName = uniqueSuffix('boot-socks');
    await page.getByRole('link', { name: 'Gateways' }).first().click();
    await page.getByRole('button', { name: 'Add Gateway' }).first().click();
    await page.locator('#gw-name').fill(gwName);
    await page.locator('#gw-raw-config').fill(buildGatewayRawConfig('socks'));
    await page.getByRole('button', { name: 'Create Gateway' }).click();
    await expectToast(page, `Gateway ${gwName} created`);
    await dismissAllToasts(page);

    // 4. Compose 2-hop chain (S06b) and probe (S06)
    const chainName = uniqueSuffix('boot-chain');
    await page.getByRole('link', { name: 'Chains' }).first().click();
    await page.getByRole('button', { name: 'Create Chain' }).first().click();
    await expect(page).toHaveURL(/\/chains\/new$/);
    await page.locator('#chain-name-input').fill(chainName);
    await page.locator('#chain-entry-port-input').fill('10443');
    await page
      .getByRole('radiogroup', { name: 'Egress Mode' })
      .getByRole('radio', { name: 'Gateway' })
      .click();
    const gwOptVal = await findRadixOptionValueByText(
      page,
      page.locator('#chain-egress-gateway-select'),
      gwName,
    );
    expect(gwOptVal).toBeTruthy();
    await selectRadixOption(page, page.locator('#chain-egress-gateway-select'), gwOptVal!);

    await page.getByRole('button', { name: 'Add Hop' }).click();
    // createEmptyDraft picks the Xray exit at Hop 0 and Add Hop leaves Hop 1 unassigned (HAProxy cannot be last hop);
    // clear Hop 0 so relay becomes eligible at Hop 0, then assign relay at Hop 0 and exit at Hop 1.
    const relayOptVal = await findRadixOptionValueByText(page, page.locator('#hop-target-0'), relayName);
    const exitOptVal = await findRadixOptionValueByText(page, page.locator('#hop-target-0'), exitName);
    expect(relayOptVal).toBeTruthy();
    expect(exitOptVal).toBeTruthy();
    if ((await getRadixSelectValue(page.locator('#hop-target-0'))) !== relayOptVal) {
      await selectRadixOption(page, page.locator('#hop-target-0'), '');
      await selectRadixOption(page, page.locator('#hop-target-0'), relayOptVal!);
      await selectRadixOption(page, page.locator('#hop-target-1'), exitOptVal!);
    }
    await expectRadixSelectValue(page.locator('#hop-target-0'), relayOptVal!);
    await expectRadixSelectValue(page.locator('#hop-target-1'), exitOptVal!);

    await page.getByRole('button', { name: 'Save to plan' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+$/);
    await page.getByRole('button', { name: 'Probe Chain' }).click();
    await expect(page.locator('[data-testid="chain-probe-table"]')).toContainText('18 ms');

    // 5. Create user + initial subscription (S08) and inspect Delivery Drawer + QR (S10)
    const username = uniqueSuffix('alice.boot');
    await page.getByRole('link', { name: 'Users', exact: true }).first().click();
    await page.getByRole('button', { name: 'New User' }).first().click();
    await page.locator('#user-username').fill(username);
    await page.getByRole('button', { name: 'Create initial subscription (optional)' }).click();
    await page.locator('#init-sub-name').fill('primary-device');
    await page.locator('#init-sub-limit').fill('50');
    await selectRadixOption(page, page.locator('#init-sub-reset'), 'month');
    await page.getByLabel(chainName).check();
    await page.getByRole('button', { name: 'Create User' }).click();
    await expectToast(page, 'User created');

    await page.getByRole('link', { name: username, exact: true }).click();
    await expect(page).toHaveURL(/\/users\/\d+$/);
    await page.locator('table').getByRole('button', { name: 'Delivery & QR' }).click();
    const qrImg = page.locator(`img[alt="Subscription QR code for ${username} / primary-device"]`);
    await expect(qrImg).toBeVisible();
    const qrOk = await qrImg.evaluate(
      (img) => (img as HTMLImageElement).complete && (img as HTMLImageElement).naturalWidth > 0,
    );
    expect(qrOk).toBe(true);
    await expect(page.getByRole('button', { name: 'Copy Xray link' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Copy Xray JSON link' })).toBeVisible();

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
  });

  test('T4-04: User Lifecycle, Quota Reset, Expiry Clear (tri-state null), Disable/Re-enable & Token Rotation', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const node = await apiSeed.createNode(api, harness.agentAddr, { name: uniqueSuffix('user-node') });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: uniqueSuffix('user-chain'),
    });

    const username = uniqueSuffix('carol.ops');
    await injectSessionCookies(page, api);
    await page.goto('/users');

    // Create user with initial subscription with expiry date set
    await page.getByRole('button', { name: 'New User' }).first().click();
    await page.locator('#user-username').fill(username);
    await page.getByRole('button', { name: 'Create initial subscription (optional)' }).click();
    await page.locator('#init-sub-name').fill('workstation');
    await page.locator('#init-sub-expire').fill('2027-12-31');
    await page.getByLabel(chain.name).check();
    await page.getByRole('button', { name: 'Create User' }).click();
    await expectToast(page, 'User created');

    // Open User Detail via username link and open Delivery Drawer
    await page.getByRole('link', { name: username, exact: true }).click();
    await expect(page).toHaveURL(/\/users\/\d+$/);
    await expect(page.locator('table').getByText('workstation', { exact: true })).toBeVisible();
    await page.locator('table').getByRole('button', { name: 'Delivery & QR' }).click();

    const usersList = await api.get<{ items: Array<{ id: number; username: string }> }>('/api/v1/users');
    const createdUser = usersList.items.find((u) => u.username === username)!;
    const userDetail = await api.get<Schemas['UserDetailDTO']>(`/api/v1/users/${createdUser.id}`);
    const sub = userDetail.subscriptions[0]!;
    const originalUuid = sub.vless_uuid;

    const oldLinks = await api.get<Schemas['SubscriptionPreviewDTO']>(
      `/api/v1/subscriptions/${sub.id}/subscription`,
    );
    const oldPath = extractSubPath(oldLinks.sub_url);
    expect((await page.request.get(`${harness.subUrl}${oldPath}?format=vless`)).status()).toBe(200);

    // Rotate token inside Delivery Drawer
    await page.getByRole('dialog').getByRole('button', { name: 'Rotate Token' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke & Reissue' }).click();
    await expectToast(page, 'Subscription token rotated');

    const newLinks = await api.get<Schemas['SubscriptionPreviewDTO']>(
      `/api/v1/subscriptions/${sub.id}/subscription`,
    );
    const newPath = extractSubPath(newLinks.sub_url);
    expect(newPath).not.toBe(oldPath);
    expect((await page.request.get(`${harness.subUrl}${oldPath}?format=vless`)).status()).toBe(404);
    const activeRes = await page.request.get(`${harness.subUrl}${newPath}?format=vless`);
    expect(activeRes.status()).toBe(200);
    const refreshedAfterRotate = await api.get<{ vless_uuid: string }>(`/api/v1/subscriptions/${sub.id}`);
    expect(refreshedAfterRotate.vless_uuid).not.toBe(originalUuid);
    const decodedVless = Buffer.from((await activeRes.text()).trim(), 'base64').toString('utf8');
    expect(decodedVless).toContain(refreshedAfterRotate.vless_uuid);
    expect(decodedVless).not.toContain(originalUuid);

    // Edit subscription -> Clear Expiry (tri-state expire_at: null)
    await page.getByRole('button', { name: 'Edit Subscription' }).click();
    await page.getByRole('button', { name: 'Clear Expiry' }).click();
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expectToast(page, 'Subscription updated');
    const afterClear = await api.get<Schemas['UserDetailDTO']>(`/api/v1/users/${createdUser.id}`);
    expect(afterClear.subscriptions[0]?.expire_at).toBeNull();

    // Reload User Detail (S09) -> Disable User -> verify sub_listen blocked -> Re-enable -> Reset Traffic
    await page.reload();
    await page.getByRole('button', { name: 'Disable User' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Disable User' }).click();
    await expectToast(page, 'User disabled');

    const disabledSubRes = await page.request.get(`${harness.subUrl}${newPath}?format=vless`);
    expect([403, 404]).toContain(disabledSubRes.status());

    await page.getByRole('button', { name: 'Enable User' }).first().click();
    await expectToast(page, 'User enabled');
    expect((await page.request.get(`${harness.subUrl}${newPath}?format=vless`)).status()).toBe(200);

    await page.locator('table').getByRole('button', { name: 'More actions for workstation' }).click();
    await page.getByRole('menuitem', { name: 'Reset Traffic' }).click();
    await expectToast(page, 'Traffic counter reset');
  });

  test('T4-07: Admin 2FA Enrollment, Recovery Codes Login & Step-Up Password Reset (S15 -> S02 -> S16 -> S14)', async ({
    startIsolated,
    browser,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated();

    await loginViaUIAt(
      page,
      isolated.baseURL,
      isolated.adminCredentials.username,
      isolated.adminCredentials.password,
    );

    // 1. Enable 2FA on primary admin and capture 8 recovery codes
    await page.goto(`${isolated.baseURL}/account`);
    await page.getByRole('button', { name: 'Set Up 2FA' }).click();
    await confirmStepUpDialog(page, isolated.adminCredentials.password);
    const secret = (
      await page.locator('section[aria-labelledby="totp-security-heading"] code').first().innerText()
    ).trim();

    await waitForSafeTotpWindow(10_000);
    const enrollStepMs = Math.floor(Date.now() / 30_000) * 30_000 - 30_000;

    await page.locator('#totp-enable-code').fill(generateTotpCode(secret, enrollStepMs));
    await page.getByRole('button', { name: 'Enable 2FA' }).click();

    const recoveryDialog = page.getByRole('alertdialog');
    const codeLocators = recoveryDialog.locator('[aria-label="Single-use recovery codes"] code');
    await expect(codeLocators).toHaveCount(8);
    const recoveryCodes = await codeLocators.allInnerTexts();
    await recoveryDialog.getByRole('checkbox', { name: /I have saved these 8 recovery codes/i }).check();
    await recoveryDialog.getByRole('button', { name: 'Done' }).click();

    // 2. Sign out and sign in with TOTP code (S02)
    await page.getByRole('button', { name: `Admin menu for ${isolated.adminCredentials.username}` }).click();
    await page.getByRole('menuitem', { name: 'Sign Out' }).click();
    await expect(page.locator('#login-username')).toBeVisible();

    await page.locator('#login-username').fill(isolated.adminCredentials.username);
    await page.locator('#login-password').fill(isolated.adminCredentials.password);
    await page.getByRole('button', { name: 'Sign In' }).click();
    await expect(page.getByRole('heading', { name: 'Two-Factor Verification' })).toBeVisible();
    const loginStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, enrollStepMs + 30_000);
    await page.locator('#totp-code').fill(generateTotpCode(secret, loginStepMs));
    await page.getByRole('button', { name: 'Verify & Sign In' }).click();
    await page.waitForFunction(() => !window.location.pathname.startsWith('/login'));

    // 3. Sign in in a fresh context using single-use Recovery Code (S02)
    const ctxRec = await browser.newContext();
    const pageRec = await ctxRec.newPage();
    try {
      await pageRec.goto(isolated.baseURL);
      await pageRec.locator('#login-username').fill(isolated.adminCredentials.username);
      await pageRec.locator('#login-password').fill(isolated.adminCredentials.password);
      await pageRec.getByRole('button', { name: 'Sign In' }).click();
      await pageRec.getByRole('button', { name: 'Use a recovery code instead' }).click();
      await pageRec.locator('#totp-code').fill(recoveryCodes[0]!.trim());
      await pageRec.getByRole('button', { name: 'Verify & Sign In' }).click();
      await pageRec.waitForFunction(() => !window.location.pathname.startsWith('/login'));
    } finally {
      await drainAndCloseContext(ctxRec);
    }

    // 4. Create 2nd admin and perform step-up password reset (current_password + totp_code) -> Audit
    const secondAdmin = 'ops-stepup';
    await page.goto(`${isolated.baseURL}/settings/admins`);
    await page.getByRole('button', { name: 'Add Admin' }).click();
    await page.locator('#create-admin-username').fill(secondAdmin);
    await page.locator('#create-admin-password').fill('InitialOpsPass!2026');
    await page.locator('#create-admin-confirm-password').fill('InitialOpsPass!2026');
    await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
    await confirmStepUpDialog(page, isolated.adminCredentials.password, recoveryCodes[1]!.trim());
    await expectToast(page, 'Administrator created');

    await page.getByRole('button', { name: `Reset password for ${secondAdmin}` }).click();
    await page.locator('#reset-new-password').fill('RotatedOpsPass!2026');
    await page.locator('#reset-confirm-password').fill('RotatedOpsPass!2026');
    await page.locator('#reset-current-password').fill(isolated.adminCredentials.password);
    const stepUpStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, loginStepMs + 30_000);
    await page.locator('#reset-totp-code').fill(generateTotpCode(secret, stepUpStepMs));
    await page.getByRole('button', { name: 'Reset Password', exact: true }).click();
    await expectToast(page, `Password reset for ${secondAdmin}`);

    await page.goto(`${isolated.baseURL}/audit?action=admin.password.reset`);
    await expect(page.locator('table').getByText('admin.password.reset').first()).toBeVisible();
  });

  test('T4-08: Password Change, CSRF Rotation Sync & Session Revocation (S15 -> S17 without 403)', async ({
    startIsolated,
    browser,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated();
    const newPassword = 'UpdatedAdminPass!2026';

    // Log in primary browser
    await loginViaUIAt(
      page,
      isolated.baseURL,
      isolated.adminCredentials.username,
      isolated.adminCredentials.password,
    );

    // Log in secondary context before password change
    const ctxBefore = await browser.newContext();
    const pageBefore = await ctxBefore.newPage();
    try {
      await loginViaUIAt(
        pageBefore,
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/account`);
      await page.locator('#account-current-password').fill(isolated.adminCredentials.password);
      await page.locator('#account-new-password').fill(newPassword);
      await page.locator('#account-confirm-password').fill(newPassword);
      await page.getByRole('button', { name: 'Update Password' }).click();
      await expectToast(page, 'Password updated');

      // Secondary session must now be revoked (401)
      const meRevoked = await pageBefore.request.get(`${isolated.baseURL}/api/v1/auth/me`);
      expect(meRevoked.status()).toBe(401);
    } finally {
      await drainAndCloseContext(ctxBefore);
    }

    // Immediately perform authenticated PUT /api/v1/settings/general via SPA without reload (CSRF sync)
    await page.getByRole('link', { name: 'System Settings' }).first().click();
    await page.locator('#general-profile-title').fill('Waygate Post-Password-Rotation');
    const [settingsPut] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes('/api/v1/settings/general') && res.request().method() === 'PUT',
      ),
      page.getByRole('button', { name: 'Save General Settings' }).click(),
    ]);
    expect(settingsPut.status()).toBe(200);
    await expectToast(page, 'General settings saved');

    // Also test explicit Revoke All Other Sessions after creating a fresh second session
    const ctxAfter = await browser.newContext();
    const pageAfter = await ctxAfter.newPage();
    try {
      await loginViaUIAt(pageAfter, isolated.baseURL, isolated.adminCredentials.username, newPassword);

      await page
        .getByRole('button', {
          name: new RegExp(`Account menu for ${isolated.adminCredentials.username}|Admin menu for`, 'i'),
        })
        .first()
        .click();
      await page.getByRole('menuitem', { name: 'Account Security' }).click();
      await page.locator('#account-tab-sessions').click();
      await page.getByRole('button', { name: 'Revoke All Other Sessions' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke Other Sessions' }).click();
      await expectToast(page, 'Other sessions revoked');

      const afterRevokeRes = await pageAfter.request.get(`${isolated.baseURL}/api/v1/auth/me`);
      expect(afterRevokeRes.status()).toBe(401);
    } finally {
      await drainAndCloseContext(ctxAfter);
    }
  });

  test('T4-11: Keyboard-Only End-to-End Operator Journey (Tab/Enter/Escape/Meta+K/Arrows + ARIA)', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const node = await apiSeed.createNode(api, harness.agentAddr, { name: uniqueSuffix('kb-node') });

    // 1. Keyboard login on /login
    await page.goto('/login');
    await expect(page.locator('#login-username')).toBeFocused();
    await page.keyboard.type(harness.adminUsername);
    await page.keyboard.press('Tab');
    await page.keyboard.type(harness.adminPassword);
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => !window.location.pathname.startsWith('/login'));

    // Verify ARIA landmarks and h1 heading
    await expect(page.locator('main#main-content')).toBeVisible();
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();

    // 2. Navigate via Command Palette (Meta+k + typing + Enter)
    await page.keyboard.press('Meta+k');
    const combobox = page.locator('input[role="combobox"]');
    await expect(combobox).toBeFocused();
    await combobox.fill(node.name);
    await expect(page.getByRole('option', { name: new RegExp(node.name) }).first()).toBeVisible();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}`));

    // 3. Operate Node Detail tablist strictly with ArrowRight + Enter
    await page.locator('#node-tab-overview').focus();
    await page.keyboard.press('ArrowRight');
    await expect(page.locator('#node-tab-telemetry')).toBeFocused();
    await expect(page.locator('#node-tabpanel-telemetry')).toBeVisible();
    await page.keyboard.press('ArrowRight');
    await expect(page.locator('#node-tab-core')).toBeFocused();
    await expect(page.locator('#node-tabpanel-core')).toBeVisible();

    // 4. Open AddNodeDrawer on /nodes via keyboard, dirty form, Escape -> Discard Changes
    await page.goto('/nodes');
    const addBtn = page.getByRole('button', { name: 'Add Node' });
    await addBtn.focus();
    await page.keyboard.press('Enter');
    await expect(page.locator('#add-node-name')).toBeVisible();
    await page.locator('#add-node-name').fill('kb-dirty-node');
    await page.keyboard.press('Escape');
    await expect(page.getByText('You have unsaved changes. Discard them?')).toBeVisible();
    await page.getByRole('button', { name: 'Discard Changes' }).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('dialog')).toBeHidden();

    // Verify :focus-visible outline ring renders on keyboard-focused controls
    await addBtn.focus();
    const outlineStyle = await addBtn.evaluate((el) => window.getComputedStyle(el).outlineStyle);
    expect(outlineStyle).not.toBe('none');

    // Check cluster nodes count remained untouched
    const list = await api.get<Schemas['NodeListResponse']>('/api/v1/nodes');
    expect(list.items.some((n) => n.name === 'kb-dirty-node')).toBe(false);
  });
});
