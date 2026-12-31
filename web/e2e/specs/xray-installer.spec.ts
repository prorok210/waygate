import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { apiSeed, confirmStepUpDialogIfPrompted, expect, test } from '../fixtures/waygated-harness';

const VALID_SHA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

test.describe('Core Binary Installer Lifecycle (#180)', () => {
  test('installs Xray via release catalog, gates uninstalled cores, auto-reinstalls same version, falls back to manual on GitHub error, and renders rolled_back', async ({
    harness,
    api,
    mockAgent,
    secondaryMockAgent,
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
        if (
          msg.text() === 'Failed to load resource: the server responded with a status of 502 (Bad Gateway)' &&
          msg.location().url.includes('/core/releases')
        ) {
          return;
        }
        if (
          msg.text() === 'Failed to load resource: the server responded with a status of 403 (Forbidden)' &&
          msg.location().url.includes('/core/install')
        ) {
          return;
        }
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => pageErrors.push(err.message));

    // Deterministic release catalog responses (online mode first, then simulated GitHub outage for fallback check).
    let simulateReleasesOutage = false;
    await page.route('**/api/v1/nodes/*/core/releases*', async (route) => {
      if (simulateReleasesOutage) {
        await route.fulfill({
          status: 502,
          contentType: 'application/json',
          body: JSON.stringify({
            code: 'core_releases_unavailable',
            error: 'failed to fetch official releases from GitHub',
          }),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          core_type: 'xray',
          arch: 'amd64',
          repo: 'XTLS/Xray-core',
          fetched_at: '2026-12-18T12:00:00Z',
          items: [
            {
              version: 'v25.6.0',
              tag: 'v25.6.0',
              published_at: '2026-12-10T10:00:00Z',
              latest: true,
              prerelease: false,
              asset_name: 'Xray-linux-64.zip',
              sha256: VALID_SHA,
              download_url: 'https://github.com/XTLS/Xray-core/releases/download/v25.6.0/Xray-linux-64.zip',
              size_bytes: 18_420_112,
            },
          ],
        }),
      });
    });

    // Configure primary mock agent as clean agent-only host (core_type=none, xray & singbox not installed)
    await mockAgent.setOptions({
      coreType: 'none',
      coreVersion: '',
      installedCores: [
        { type: 'xray', available: false, managed: false },
        { type: 'singbox', available: false, managed: false },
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
    await secondaryMockAgent.setOptions({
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

    await page.context().addCookies(api.toPlaywrightCookies());

    const agentOnlyNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('inst-xray'),
      core_type: 'none',
      wg_ip: RFC_NODES.alpha.wg_ip,
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_domain: 'inst-xray.example.com',
      enabled: true,
    });

    const haproxyNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('inst-haproxy'),
      core_type: 'haproxy',
      wg_ip: RFC_NODES.beta.wg_ip,
      public_ipv4: RFC_NODES.beta.public_ipv4,
      enabled: true,
    });

    // Trigger one poll via /detail reload after agent reports installed_cores, or inspect directly once polled
    await page.goto(`${harness.baseURL}/nodes/${agentOnlyNode.id}?tab=core`);
    const setupView = page.getByTestId('node-core-setup-view');
    await expect(setupView).toBeVisible();

    const xrayCard = setupView.getByTestId('core-setup-card-xray');
    await expect(xrayCard).toContainText(/Not installed|Not detected yet/);
    await expect(xrayCard.getByTestId('open-xray-install-btn')).toHaveText('Install Xray');

    // HAProxy card displays system package capability and NO binary install button
    const haproxyCard = setupView.getByTestId('core-setup-card-haproxy');
    await expect(haproxyCard).toContainText('System Package');
    await expect(haproxyCard).not.toContainText('vpn-stack');
    await expect(haproxyCard.getByRole('button', { name: /Install/i })).toHaveCount(0);

    // 1. Open dialog -> release catalog auto-selects v25.6.0 with hidden SHA-256 -> install in 1 click
    await xrayCard.getByTestId('open-xray-install-btn').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId('xray-install-submit-btn')).toHaveText('Install Xray v25.6.0');
    await expect(dialog.locator('#xray-install-sha256')).toHaveCount(0);

    await dialog.getByTestId('xray-install-submit-btn').click();
    await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
    await expect(dialog).toBeHidden();

    const banner = page.getByTestId('core-install-progress-banner');
    await expect(banner).toBeVisible();
    await expect(banner).toHaveAttribute('data-install-state', 'succeeded', { timeout: 15_000 });
    await expect(banner).toContainText('v25.6.0');

    // Node detail refreshes automatically to show installed Xray and unlocks Configure Xray; sing-box stays gated
    await expect(xrayCard).toContainText('25.6.0', { timeout: 15_000 });
    await expect(
      setupView.getByTestId('core-setup-card-singbox').getByTestId('activate-core-singbox'),
    ).toHaveCount(0);

    // Verify direct URL guard for uninstalled sing-box
    await page.goto(`${harness.baseURL}/nodes/${agentOnlyNode.id}/core/edit?driver=singbox`);
    await expect(page.getByTestId('node-core-uninstalled-guard')).toBeVisible();
    await expect(page.getByTestId('guard-install-core-btn')).toHaveText('Install sing-box');
    await page.goto(`${harness.baseURL}/nodes/${agentOnlyNode.id}?tab=core`);

    // 2. Configure & Activate Xray on /nodes/:id/core/edit, then test automatic same-version Reinstall
    await setupView.getByTestId('activate-core-xray').click();
    await expect(page.getByRole('heading', { level: 1, name: 'Configure Xray' })).toBeVisible();
    await page.getByRole('button', { name: 'Activate & Apply' }).click();
    await expect(page.getByTestId('core-more-actions-btn')).toBeVisible({ timeout: 15_000 });

    await page.getByTestId('core-more-actions-btn').click();
    await page.getByRole('menuitem', { name: 'Update Xray' }).click();
    const upgradeDialog = page.getByRole('dialog');
    await expect(upgradeDialog).toBeVisible();
    await expect(upgradeDialog.getByTestId('xray-install-submit-btn')).toHaveText('Reinstall Xray v25.6.0');
    await upgradeDialog.getByTestId('xray-install-submit-btn').click();
    await expect(upgradeDialog).toBeHidden();

    await expect(page.getByTestId('core-install-progress-banner')).toHaveAttribute(
      'data-install-state',
      'succeeded',
      { timeout: 15_000 },
    );

    // 3. Simulate GitHub catalog outage -> manual fallback validation + rollback to v25.6.0 on v25.7.0 failure
    simulateReleasesOutage = true;
    await mockAgent.setOptions({
      installOutcome: 'rolled_back',
      installError: 'candidate xray -test failed with exit status 23',
    });
    await page.getByTestId('core-more-actions-btn').click();
    await page.getByRole('menuitem', { name: 'Update Xray' }).click();
    const rollbackDialog = page.getByRole('dialog');
    await expect(rollbackDialog).toBeVisible();
    await expect(rollbackDialog).toContainText('Could not load releases from GitHub');

    await rollbackDialog.locator('#xray-install-version').fill('invalid-ver');
    await rollbackDialog.locator('#xray-install-sha256').fill('short-sha');
    await rollbackDialog.getByTestId('xray-install-submit-btn').click();
    await expect(rollbackDialog).toContainText(/Version must match semver format/i);
    await expect(rollbackDialog).toContainText(/SHA-256 must be exactly 64 hexadecimal characters/i);

    await rollbackDialog.locator('#xray-install-version').fill('v25.7.0');
    await rollbackDialog.locator('#xray-install-sha256').fill(VALID_SHA);
    await rollbackDialog.getByTestId('xray-install-submit-btn').click();
    await expect(rollbackDialog).toBeHidden();

    const rollbackBanner = page.getByTestId('core-install-progress-banner');
    await expect(rollbackBanner).toHaveAttribute('data-install-state', 'rolled_back', { timeout: 15_000 });
    await expect(rollbackBanner).toContainText('v25.6.0');
    await expect(rollbackBanner).toContainText('candidate xray -test failed with exit status 23');

    // 4. Inspect HAProxy node Core tab -> HAProxy runtime card and NO binary install menu item
    await page.goto(`${harness.baseURL}/nodes/${haproxyNode.id}?tab=core`);
    await expect(page.getByTestId('core-runtime-card')).toContainText('HAProxy');
    await expect(page.getByTestId('core-runtime-card')).not.toContainText('vpn-stack');
    await expect(page.getByTestId('core-xray-install-btn')).toHaveCount(0);
    await expect(page.getByTestId('header-xray-install-btn')).toHaveCount(0);
    await page.getByTestId('core-more-actions-btn').click();
    await expect(page.getByRole('menuitem', { name: 'Restart Core' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: /Xray/i })).toHaveCount(0);
    await page.keyboard.press('Escape');

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
  });
});
