import type { Page } from '@playwright/test';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { ApiTestClient, apiSeed, expect, loginViaAPI, test } from '../fixtures/waygated-harness';

const VALID_SHA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

async function openAuthedPage(
  page: Page,
  baseURL: string,
  username: string,
  password: string,
  urlPath: string,
) {
  const api = new ApiTestClient(baseURL);
  await loginViaAPI(api, username, password);
  await page.context().addCookies(api.toPlaywrightCookies());
  await page.goto(`${baseURL}${urlPath}`);
  return api;
}

test.describe('Xray Binary Installer Lifecycle (#180)', () => {
  test('installs Xray on agent-only node, handles 409 reinstall, renders rolled_back, and shows HAProxy system-package badge', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated({ withAgentControlServer: true });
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
        if (
          msg.text() === 'Failed to load resource: the server responded with a status of 409 (Conflict)' &&
          msg.location().url.endsWith('/core/install')
        ) {
          return;
        }
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => pageErrors.push(err.message));

    // Configure primary mock agent as clean agent-only host (core_type=none, xray not installed)
    await isolated.mockAgent.setOptions({
      coreType: 'none',
      coreVersion: '',
      installedCores: [
        { type: 'xray', available: false, managed: false },
        {
          type: 'haproxy',
          available: true,
          version: '2.8.5',
          binary_path: '/usr/sbin/haproxy',
          managed: false,
        },
      ],
    });

    // Configure secondary mock agent as HAProxy node
    await isolated.secondaryMockAgent.setOptions({
      coreType: 'haproxy',
      coreVersion: '2.8.5',
      installedCores: [
        {
          type: 'haproxy',
          available: true,
          version: '2.8.5',
          binary_path: '/usr/sbin/haproxy',
          managed: false,
        },
      ],
    });

    const api = await openAuthedPage(
      page,
      isolated.baseURL,
      isolated.adminCredentials.username,
      isolated.adminCredentials.password,
      '/nodes',
    );

    // Seed agent-only node and HAProxy node
    const agentOnlyNode = await apiSeed.createNode(api, isolated.agentAddr, {
      name: uniqueSuffix('inst-xray'),
      core_type: 'none',
      wg_ip: RFC_NODES.alpha.wg_ip,
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_domain: 'inst-xray.example.com',
      enabled: true,
    });

    const haproxyNode = await apiSeed.createNode(api, isolated.secondaryAgentAddr, {
      name: uniqueSuffix('inst-haproxy'),
      core_type: 'haproxy',
      wg_ip: RFC_NODES.beta.wg_ip,
      public_ipv4: RFC_NODES.beta.public_ipv4,
      enabled: true,
    });

    // 1. Navigate to agent-only node Core tab -> NodeCoreSetupView
    await page.goto(`${isolated.baseURL}/nodes/${agentOnlyNode.id}?tab=core`);
    const setupView = page.getByTestId('node-core-setup-view');
    await expect(setupView).toBeVisible();

    const xrayCard = setupView.getByTestId('core-setup-card-xray');
    await expect(xrayCard).toContainText(/Not installed on host|Not detected yet/);
    await expect(xrayCard.getByTestId('open-xray-install-btn')).toHaveText('Install Xray');

    // HAProxy card displays system package badge and NO binary install button
    const haproxyCard = setupView.getByTestId('core-setup-card-haproxy');
    await expect(haproxyCard.getByTestId('haproxy-system-package-badge')).toContainText(
      'Managed via system package (vpn-stack)',
    );
    await expect(haproxyCard.getByRole('button', { name: /Install/i })).toHaveCount(0);

    // 2. Open XrayInstallDialog, verify client-side validation, then install v25.6.0
    await xrayCard.getByTestId('open-xray-install-btn').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();

    await dialog.locator('#xray-install-version').fill('invalid-ver');
    await dialog.locator('#xray-install-sha256').fill('short-sha');
    await dialog.getByTestId('xray-install-submit-btn').click();
    await expect(dialog).toContainText(/Version must match semver format/i);
    await expect(dialog).toContainText(/SHA-256 must be exactly 64 hexadecimal characters/i);

    await dialog.locator('#xray-install-version').fill('v25.6.0');
    await dialog.locator('#xray-install-sha256').fill(VALID_SHA);
    await dialog.getByTestId('xray-install-submit-btn').click();

    // Dialog closes and progress banner transitions to succeeded
    await expect(dialog).toBeHidden();
    const banner = page.getByTestId('core-install-progress-banner');
    await expect(banner).toBeVisible();
    await expect(banner).toHaveAttribute('data-install-state', 'succeeded', { timeout: 15_000 });
    await expect(banner).toContainText('v25.6.0');

    // Node detail refreshes automatically to show installed + managed Xray
    await expect(xrayCard).toContainText('25.6.0', { timeout: 15_000 });
    await expect(xrayCard.getByTestId('setup-xray-managed-badge')).toContainText('Managed by agent');

    // 3. Activate Xray, then test 409 version_already_installed & Reinstall from Core Runtime card
    await setupView.getByTestId('activate-core-xray').click();
    await expect(page.getByTestId('core-xray-install-btn')).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId('core-xray-managed-badge')).toContainText('Managed by agent');

    await page.getByTestId('core-xray-install-btn').click();
    const upgradeDialog = page.getByRole('dialog');
    await expect(upgradeDialog).toBeVisible();
    await upgradeDialog.locator('#xray-install-version').fill('v25.6.0');
    await expect(upgradeDialog.getByTestId('xray-install-same-version-hint')).toBeVisible();
    await upgradeDialog.locator('#xray-install-sha256').fill(VALID_SHA);

    // Submit without reinstall -> 409 version_already_installed inline error
    await upgradeDialog.getByTestId('xray-install-submit-btn').click();
    await expect(upgradeDialog).toContainText('Version already installed');

    // Click one-click Enable Reinstall and resubmit -> transitions to succeeded
    await upgradeDialog.getByRole('button', { name: 'Enable Reinstall' }).click();
    await expect(upgradeDialog.locator('#xray-install-reinstall')).toBeChecked();
    await upgradeDialog.getByTestId('xray-install-submit-btn').click();
    await expect(upgradeDialog).toBeHidden();

    await expect(page.getByTestId('core-install-progress-banner')).toHaveAttribute(
      'data-install-state',
      'succeeded',
      { timeout: 15_000 },
    );

    // 4. Simulate automatic rollback to v25.6.0 on v25.7.0 failure
    await isolated.mockAgent.setOptions({
      installOutcome: 'rolled_back',
      installError: 'candidate xray -test failed with exit status 23',
    });
    await page.getByTestId('core-xray-install-btn').click();
    const rollbackDialog = page.getByRole('dialog');
    await expect(rollbackDialog).toBeVisible();
    await rollbackDialog.locator('#xray-install-version').fill('v25.7.0');
    await rollbackDialog.locator('#xray-install-sha256').fill(VALID_SHA);
    await rollbackDialog.getByTestId('xray-install-submit-btn').click();
    await expect(rollbackDialog).toBeHidden();

    const rollbackBanner = page.getByTestId('core-install-progress-banner');
    await expect(rollbackBanner).toHaveAttribute('data-install-state', 'rolled_back', { timeout: 15_000 });
    await expect(rollbackBanner).toContainText('v25.6.0');
    await expect(rollbackBanner).toContainText('candidate xray -test failed with exit status 23');

    // 5. Inspect HAProxy node Core tab -> System package badge and NO binary install button
    await page.goto(`${isolated.baseURL}/nodes/${haproxyNode.id}?tab=core`);
    await expect(page.getByTestId('core-haproxy-system-package-badge')).toContainText(
      'System package (vpn-stack)',
    );
    await expect(page.getByTestId('core-xray-install-btn')).toHaveCount(0);
    await expect(page.getByTestId('header-xray-install-btn')).toHaveCount(0);

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
  });
});
