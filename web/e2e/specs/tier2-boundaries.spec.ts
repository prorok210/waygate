import type { Page } from '@playwright/test';
import type {
  AdminDTO,
  AlertRuleListResponse,
  AuditListResponse,
  ChainDTO,
  IPRotationDTO,
  NodeConfigSnapshotDTO,
  NodeDTO,
  TOTPSetupResponse,
} from '../../src/api/types';
import {
  dismissAllToasts,
  expectToast,
  generateInvalidTotpCode,
  generateTotpCode,
  resetRuntimeSettings,
  waitForSafeTotpWindow,
} from '../fixtures/auth';
import { selectRadixOption } from '../fixtures/radix-select';
import {
  RFC_GATEWAY_IPS,
  RFC_ROTATION_TARGETS,
  buildCreateAdminPayload,
  buildCreateChainPayload,
  buildCreateNodePayload,
  buildHaproxyNodePayload,
  buildPlanRotationPayload,
  uniqueSuffix,
} from '../fixtures/test-data';
import {
  ApiTestClient,
  type HarnessInstance,
  apiSeed,
  expect,
  confirmStepUpDialog,
  loginViaAPI,
  loginViaUI,
  startIsolatedHarness,
  stepUpViaAPI,
  test,
} from '../fixtures/waygated-harness';

async function attachAuthenticatedSession(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

async function setupTotpAdmin(baseURL: string, username: string, password: string): Promise<string> {
  const api = new ApiTestClient(baseURL);
  await loginViaAPI(api, username, password);
  await stepUpViaAPI(api, password);
  const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
  await waitForSafeTotpWindow();
  const code = generateTotpCode(setup.secret, Date.now() - 30_000);
  await api.post('/api/v1/auth/totp/enable', { code });
  return setup.secret;
}

test.describe('Tier 2 — Boundaries, Validation, Error Envelopes & Security', () => {
  // Allow Playwright --shard to distribute independent serial boundary blocks across CI runners
  // while preserving serial execution for local unsharded runs and intra-block order.
  if (
    process.env.WAYGATE_E2E_SHARDED === '1' ||
    process.argv.some((arg) => arg === '--shard' || arg.startsWith('--shard='))
  ) {
    test.describe.configure({ mode: 'parallel' });
  }

  test.describe.serial('Core apiClient & SSEClient Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('Core.B1 cleared session cookie triggers 401 redirect to /login preserving returnUrl', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/nodes`);
      await expect(page.getByRole('heading', { name: 'Nodes', exact: true })).toBeVisible();

      await page.context().clearCookies();
      await page.reload();
      await expect(page).toHaveURL(/\/login\?returnUrl=%2Fnodes/);
      await expect(page.getByText('Sign in to continue to /nodes')).toBeVisible();
    });

    test('Core.B5 SSEClient switches to Polling Fallback on /api/v1/events/stream 503 and recovers on Reconnect', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      let blockStream = true;
      await page.route('**/api/v1/events/stream', async (route) => {
        if (blockStream) {
          await route.fulfill({ status: 503, body: 'unavailable' });
          return;
        }
        await route.continue();
      });

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByText('Polling (15s)', { exact: true })).toBeVisible({ timeout: 20_000 });
      const reconnectBtn = page.getByRole('button', { name: 'Reconnect live stream' });
      await expect(reconnectBtn).toBeVisible();

      blockStream = false;
      await reconnectBtn.click();
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible({
        timeout: 15_000,
      });
    });

    test('Core.B6 CodeDiffWorkbench dirty draft is not clobbered by background node updates', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible();
      const modeGroup = page.getByRole('radiogroup', { name: 'Configuration mode' });
      await modeGroup.getByRole('radio', { name: 'Raw' }).click();
      const draftMarker = '{"inbounds":[{"tag":"local-unsaved-draft"}]}';
      await page.locator('#workbench-template-editor').fill(draftMarker);
      await expect(page.getByTestId('node-core-json-status')).toHaveAttribute('aria-label', 'Valid JSON');

      // Trigger a real background mutation that broadcasts an SSE node_update while local draft is dirty
      await api.patch(`/api/v1/nodes/${node.id}`, { host_label_base: 'BG-Draft-Guard' });
      await expect(page.getByText('Remote Status Updated')).toBeVisible({ timeout: 15_000 });
      await expect(page.locator('#workbench-template-editor')).toHaveValue(draftMarker);
    });
  });

  test.describe.serial('S00 — Unreachable Control Plane & Recovery', () => {
    test('S00.B1 503 unreachable screen renders diagnostics, retry, checklist, and recovers to /login', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/does-not-exist`);

      await expect(page.locator('#boot-error-title')).toHaveText('Control plane unreachable');
      await expect(page.getByText('Health Probe Failed')).toBeVisible();
      await expect(page.getByRole('alert')).toContainText('Health check failed:');
      await expect(page.getByRole('alert')).not.toContainText('/api/v1/');

      // Repeated Retry while still 503 stays cleanly on unreachable screen
      await page.getByRole('button', { name: /Retry/i }).click();
      await expect(page.locator('#boot-error-title')).toHaveText('Control plane unreachable');

      // Private network connectivity checklist expands without errors
      await page.getByRole('button', { name: 'Check Private Network' }).click();
      await expect(page.locator('#boot-wg-checklist')).toBeVisible();
      await expect(page.getByText('ssh -N -L 8090:127.0.0.1:8090 host')).toBeVisible();

      // Recovery transitions cleanly to /login
      await isolated.recoverFromUnreachable();
      await page.getByRole('button', { name: /Retry/i }).click();
      await expect(page).toHaveURL(/\/login/);
    });
  });

  test.describe.serial('S01 — Auth 401 & 429 Rate Limit', () => {
    test.describe.serial('S01 401 invalid credentials (shared isolated harness)', () => {
      let isolated: HarnessInstance;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S01.B1 wrong password returns 401 Invalid username or password', async ({ page }) => {
        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill('WrongPassword!2026');
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await expect(page.getByRole('alert')).toContainText('Invalid username or password');
        await expect(page).toHaveURL(/\/login$/);
      });

      test('S01.B2 unknown username returns identical 401 message preventing user enumeration', async ({
        page,
      }) => {
        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill('nonexistent-operator');
        await page.locator('#login-password').fill('WrongPassword!2026');
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await expect(page.getByRole('alert')).toContainText('Invalid username or password');
      });
    });

    test('S01.B4 exceeding 10 login requests/min triggers real 429 Retry-After countdown', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      let hit429 = false;
      for (let i = 0; i < 12; i += 1) {
        const res = await api.requestRaw('POST', '/api/v1/auth/login', {
          username: isolated.adminCredentials.username,
          password: 'WrongPassword!2026',
        });
        if (res.status === 429) {
          hit429 = true;
          break;
        }
      }
      expect(hit429).toBe(true);

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await expect(page.getByRole('button', { name: /Try again in \d+s/ })).toBeDisabled();
      await expect(page.getByText('Too many authentication attempts.')).toBeVisible();
    });
  });

  test.describe.serial('S02 — TOTP 5-Attempt Lockout & Refresh Redirect', () => {
    test.describe.serial('S02 non-lockout challenge boundaries (7/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let secret: string;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        secret = await setupTotpAdmin(
          isolated.baseURL,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
        );
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S02.B1 invalid 6-digit TOTP decrements attempts remaining', async ({ page }) => {
        const badCode = generateInvalidTotpCode(secret);

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await page.locator('#totp-code').fill(badCode);
        await page.getByRole('button', { name: 'Verify & Sign In' }).click();
        await expect(page.getByText('4 attempts remaining')).toBeVisible();
      });

      test('S02.B3 invalid recovery code returns error cleanly', async ({ page }) => {
        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await page.getByRole('button', { name: 'Use a recovery code instead' }).click();
        await page.getByLabel('Recovery Code').fill('AAAA-BBBB-CCCC-DDDD');
        await page.getByRole('button', { name: 'Verify & Sign In' }).click();
        await expect(page.getByText(/attempts remaining/i)).toBeVisible();
      });

      test('S02.B5 page reload on /login/totp redirects back to /login when challenge is absent', async ({
        page,
      }) => {
        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();
        await expect(page).toHaveURL(/\/login\/totp$/);

        await page.reload();
        await expect(page).toHaveURL(/\/login$/);
      });
    });

    test('S02.B4 5 consecutive wrong TOTP attempts lock challenge and disable inputs', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const secret = await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );
      const badCode = generateInvalidTotpCode(secret);

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      for (let i = 0; i < 5; i += 1) {
        await page.locator('#totp-code').fill(badCode);
        const totpRespPromise = page.waitForResponse(
          (res) => res.url().endsWith('/api/v1/auth/totp') && res.request().method() === 'POST',
        );
        await page.getByRole('button', { name: 'Verify & Sign In' }).click();
        const totpResp = await totpRespPromise;
        expect(totpResp.status()).toBe(401);
        if (i < 4) {
          const remaining = 4 - i;
          await expect(page.getByRole('alert')).toContainText(
            `${remaining} ${remaining === 1 ? 'attempt' : 'attempts'} remaining`,
          );
        }
      }

      await expect(
        page.getByText('Maximum verification attempts (5) reached. Return to Sign In.'),
      ).toBeVisible();
      await expect(page.locator('#totp-code')).toBeDisabled();
      await expect(page.getByRole('button', { name: 'Verify & Sign In' })).toBeDisabled();
    });
  });

  test.describe.serial('S03 — Overview Empty State & Keyboard Dismissal', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S03.B1 0-node fleet renders No nodes registered yet and 0 nodes count', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('heading', { name: 'No nodes registered yet' })).toBeVisible();
      await expect(
        page.getByRole('region', { name: 'Live Fleet Health' }).getByText('No nodes registered yet'),
      ).toBeVisible();
      await expect(page.getByText('0 nodes', { exact: true })).toBeVisible();
    });

    test('S03.B2 Add Node CTA from empty overview navigates to /nodes', async ({ page, api, harness }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/`);
      await page.getByRole('button', { name: 'Add Node', exact: true }).first().click();
      await expect(page).toHaveURL(/\/nodes/);
    });

    test('S03.B3 Configure Providers CTA from empty overview navigates to /providers', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/`);
      await page.getByRole('button', { name: 'Configure Providers' }).click();
      await expect(page).toHaveURL(/\/providers$/);
    });

    test('S03.B5 Escape dismisses Search ⌘K and NotificationsCenter cleanly', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('button', { name: /Search nodes, chains/ })).toBeVisible();

      await page.keyboard.press('Control+k');
      await expect(page.getByRole('dialog', { name: 'Command palette and search' })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog', { name: 'Command palette and search' })).toHaveCount(0);

      await page.getByRole('button', { name: /Notifications:/ }).click();
      await expect(page.getByRole('dialog', { name: 'Notifications' })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog', { name: 'Notifications' })).toHaveCount(0);
    });
  });

  test.describe.serial('S04 — Node Validation & 409 Chain Guards', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S04.B3 Check Agent blocks invalid agent_addr client-side and API rejects odd short_id / private reality_dest', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();

      await page.locator('#add-node-name').fill('bad-probe-node');
      await page.locator('#add-node-agent-addr').fill('0.0.0.0:9223');
      await page.getByRole('button', { name: 'Check Agent' }).click();
      await expect(page.locator('#add-node-agent-addr')).toHaveAttribute('aria-invalid', 'true');
      await expect(page.getByTestId('agent-probe-result')).toHaveCount(0);

      const oddShortIdRes = await api.requestRaw(
        'POST',
        '/api/v1/nodes',
        buildCreateNodePayload(harness.agentAddr, {
          name: 'bad-short-id-node',
          reality_short_id: 'abc',
        }),
      );
      expect(oddShortIdRes.status).toBe(400);

      const res = await api.requestRaw(
        'POST',
        '/api/v1/nodes',
        buildCreateNodePayload(harness.agentAddr, {
          name: 'ext-private-dest',
          reality_mode: 'external',
          reality_dest: '127.0.0.1:443',
        }),
      );
      expect(res.status).toBe(400);
    });

    test('S04.B4 duplicate node name returns 409 error inside AddNodeDrawer', async ({
      page,
      api,
      harness,
    }) => {
      const existing = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      await page.locator('#add-node-name').fill(existing.name);
      await page.locator('#add-node-agent-addr').fill(harness.secondaryAgentAddr);
      await page.getByRole('button', { name: 'Create Node' }).click();

      await expect(page.getByText(/conflict/i)).toBeVisible();
      await expect(page.locator('#add-node-name')).toHaveValue(existing.name);
    });

    test('S04.B5 409 delete and disable guards block removing or disabling chained node', async ({
      page,
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      const row = page.locator('tr', { hasText: seeded.node.name });
      await row.getByTestId(`node-actions-menu-${seeded.node.id}`).click();
      await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Node' }).click();
      await expect(page.getByRole('heading', { name: 'Cannot Delete Node · 409 Conflict' })).toBeVisible();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Close', exact: true }).click();

      await row.getByTestId(`node-actions-menu-${seeded.node.id}`).click();
      await page.getByRole('menuitem', { name: 'Disable', exact: true }).click();
      await expect(page.getByRole('heading', { name: `Cannot Disable ${seeded.node.name}` })).toBeVisible();
    });
  });

  test.describe.serial('S05 — Config Apply-Deferred, Dry-Run Fail, 502 & Secret Masking Guards', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S05.B1 PUT /config HTTP 200 applied:false surfaces Saved Without Live Apply toast and Retry Sync', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.setOptions({ failApply: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('xray-inbound-edit-primary').click();
      await selectRadixOption(
        page,
        page.getByTestId('xray-inbound-drawer-form').getByLabel('Client Transport'),
        'vision',
      );
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await page.getByRole('button', { name: 'Save & Apply' }).click();

      await expectToast(page, 'Saved Without Live Apply');
      await expect(page.getByRole('button', { name: 'Retry Sync' })).toBeVisible();
    });

    test('S05.B2 clearing failApply and clicking Retry Sync restores synced state', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.setOptions({ failApply: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('xray-inbound-edit-primary').click();
      await selectRadixOption(
        page,
        page.getByTestId('xray-inbound-drawer-form').getByLabel('Client Transport'),
        'vision',
      );
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByRole('button', { name: 'Retry Sync' })).toBeVisible();

      await mockAgent.setOptions({ failApply: false });
      await page.getByRole('button', { name: 'Retry Sync' }).click();
      await expectToast(page, 'Node synced cleanly');
    });

    test('S05.B3 failValidate:true surfaces agent_valid:false failure toast on Validate', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.setOptions({ failValidate: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByRole('button', { name: 'Validate', exact: true }).click();
      await expectToast(page, 'Validation Failed');
      await expectToast(page, /simulated agent validation failure/);
    });

    test('S05.B5 unreachable agent on Overview surfaces hostinfo 502 and Retry Host Info recovers', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.setOptions({ unreachable: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await expect(page.getByText(/Agent hostinfo probe failed \(502\)/)).toBeVisible();
      const retryBtn = page.getByRole('button', { name: 'Retry Host Info' });
      await expect(retryBtn).toBeVisible();

      await mockAgent.setOptions({ unreachable: false });
      await retryBtn.click();
      await expect(page.getByText('6.1.0-25-amd64')).toBeVisible();
    });

    test('S05.B6 Reveal Secrets triggers StepUpDialog, uses POST reveal-secrets, and emits audit entry', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      // Verify legacy GET ?reveal_secrets=true is rejected fail-closed with 400.
      const legacyGet = await api.requestRaw('GET', `/api/v1/nodes/${node.id}/config?reveal_secrets=true`);
      expect(legacyGet.status).toBe(400);

      // Use a fresh unstepped session so StepUpDialog is exercised interactively.
      const freshApi = new ApiTestClient(harness.baseURL);
      await loginViaAPI(freshApi, harness.adminUsername, harness.adminPassword);
      await attachAuthenticatedSession(page, freshApi);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('workbench-diff-btn').click();
      await page.getByRole('dialog').getByRole('button', { name: 'Reveal Secrets' }).click();
      await confirmStepUpDialog(page, harness.adminPassword);
      await expectToast(page, 'Secrets revealed for this session');

      const audit = await api.get<AuditListResponse>(`/api/v1/audit?target_kind=node&target_id=${node.id}`);
      expect(audit.items.some((entry) => entry.action.includes('reveal'))).toBe(true);
    });

    test('S05.B7 raw config mode is rejected by default with 403 raw_config_disabled', async ({
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await stepUpViaAPI(api, harness.adminPassword);
      const res = await api.requestRaw('PUT', `/api/v1/nodes/${node.id}/config`, {
        config_mode: 'raw',
        core_type: 'xray',
        core_config: node.core_config,
        config_template: '{"log":{"loglevel":"warning"}}',
        apply: false,
      });
      expect(res.status).toBe(403);
      expect(await res.text()).toContain('raw_config_disabled');
    });

    test('S05.B8 saving masked template/raw config is blocked until Reveal Secrets and preserves real secrets in DB', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ allowUnsafeRawConfig: true });
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await stepUpViaAPI(api, isolated.adminCredentials.password);

      // 1. Xray node in template mode with real privateKey
      const xrayNode = await apiSeed.createNode(api, isolated.agentAddr);
      const unmaskedXray = await api.post<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${xrayNode.id}/config/reveal-secrets`,
        {},
      );
      expect(unmaskedXray.rendered_config).not.toContain('[REDACTED]');
      await api.put(`/api/v1/nodes/${xrayNode.id}/config`, {
        config_mode: 'template',
        core_type: 'xray',
        core_config: xrayNode.core_config,
        config_template: unmaskedXray.rendered_config,
        apply: false,
      });

      // 2. HAProxy node in raw mode
      const haproxyNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(isolated.secondaryAgentAddr),
      );
      const validHaproxyRaw = [
        'global',
        '  maxconn 2048',
        '',
        'defaults',
        '  mode tcp',
        '  timeout connect 5s',
        '  timeout client 30s',
        '  timeout server 30s',
        '',
        'frontend ft_raw_test',
        '  bind *:8443',
        '  default_backend bk_raw_test',
        '',
        'backend bk_raw_test',
        '  server s1 198.51.100.20:18443',
      ].join('\n');
      await api.put(`/api/v1/nodes/${haproxyNode.id}/config`, {
        config_mode: 'raw',
        core_type: 'haproxy',
        core_config: haproxyNode.core_config,
        config_template: validHaproxyRaw,
        apply: false,
      });

      await attachAuthenticatedSession(page, api);

      // Verify Xray template mode blocks Save & Apply while secrets_masked=true via toast
      await page.goto(`${isolated.baseURL}/nodes/${xrayNode.id}/core/edit`);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expectToast(page, 'Secrets are masked');
      await dismissAllToasts(page);

      // Click Reveal Secrets -> unmasked template loads and Save & Apply preserves real secrets
      await page.getByRole('button', { name: 'Reveal Secrets' }).first().click();
      await expectToast(page, 'Secrets revealed for this session');
      await dismissAllToasts(page);
      await expect(page.locator('#workbench-template-editor')).not.toHaveValue(/\[REDACTED\]/);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expectToast(page, 'Configuration saved & applied');
      await dismissAllToasts(page);

      const afterXray = await api.post<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${xrayNode.id}/config/reveal-secrets`,
        {},
      );
      expect(afterXray.config_template).toBe(unmaskedXray.rendered_config);
      expect(afterXray.config_template).not.toContain('[REDACTED]');

      // Verify HAProxy raw mode also blocks masked [REDACTED] overwrite until Reveal Secrets
      await page.goto(`${isolated.baseURL}/nodes/${haproxyNode.id}/core/edit`);
      await expect(page.locator('#workbench-template-editor')).toHaveValue('[REDACTED]');
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expectToast(page, 'Secrets are masked');
      await dismissAllToasts(page);

      await page.getByRole('button', { name: 'Reveal Secrets' }).first().click();
      await expectToast(page, 'Secrets revealed for this session');
      await dismissAllToasts(page);
      await expect(page.locator('#workbench-template-editor')).toHaveValue(validHaproxyRaw);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expectToast(page, 'Configuration saved & applied');

      const afterHaproxy = await api.post<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${haproxyNode.id}/config/reveal-secrets`,
        {},
      );
      expect(afterHaproxy.config_template).toBe(validHaproxyRaw);
    });
  });

  test.describe.serial('S07 — Gateways SSRF, Probe Fail & 409 Guard', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S07.B1 SSRF 400 rejects loopback 127.0.0.1 gateway host', async ({ page, api, harness }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/gateways`);
      await page.getByRole('button', { name: 'Add Gateway' }).first().click();

      await page.locator('#gw-name').fill('ssrf-loopback');
      await page.locator('#gw-raw-config').fill('socks5://127.0.0.1:1080#ssrf');
      await page.getByRole('button', { name: 'Create Gateway' }).click();

      await expect(page.getByRole('alert')).toBeVisible();
      await expect(page.getByText('ssrf-loopback')).toHaveCount(0);
    });

    test('S07.B4 newly created gateway displays Not Probed badge (last_probe_at === null)', async ({
      page,
      api,
      harness,
    }) => {
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'fresh-gw-unprobed' });
      expect(gw.last_probe_at).toBeNull();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await expect(page.locator('tr', { hasText: gw.name }).getByText('Not Probed')).toBeVisible();
    });

    test('S07.B5 failProbe:true renders Probe Failed (HTTP 200 ok:false) and disabled node probe returns 409', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const disabledNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr, { enabled: false }),
      );
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'fail-probe-gw' });
      await mockAgent.setOptions({ failProbe: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=general`);
      await selectRadixOption(page, page.locator('#settings-probe-node-select'), String(node.id));
      await page.getByRole('button', { name: 'Save Probe Settings' }).click();
      await expectToast(page, 'Probe defaults saved');

      await page.goto(`${harness.baseURL}/gateways`);
      const row = page.locator('tr', { hasText: gw.name });
      await row.getByRole('button', { name: 'Probe', exact: true }).click();

      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expectToast(page, `Probe Failed · ${gw.name}`);
      await expect(row.getByText('Probe Failed')).toBeVisible();
      await expect(row.getByText(/simulated upstream probe timeout/)).toBeVisible();

      const disabledRes = await api.requestRaw('POST', `/api/v1/gateways/${gw.id}/probe`, {
        node_id: disabledNode.id,
      });
      expect(disabledRes.status).toBe(409);
    });

    test('S07.B6 409 Delete Gateway guard blocks deleting gateway referenced by chain', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'bound-chain-gw' });
      const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        egress_mode: 'gateway',
        gateway_id: gw.id,
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await page
        .locator('tr', { hasText: gw.name })
        .getByRole('button', { name: 'Delete', exact: true })
        .click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Gateway' }).click();

      await expect(page.getByRole('heading', { name: 'Cannot Delete Gateway · 409 Conflict' })).toBeVisible();
      await expect(page.getByRole('alertdialog').getByText(chain.name)).toBeVisible();
    });

    test('S07.B7 dry-run /api/v1/gateways/probe enforces SSRF/400/409 boundaries and shows pre-save errors in modal', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const disabledNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr, { enabled: false }),
      );

      const disabledNodeRes = await api.requestRaw('POST', '/api/v1/gateways/probe', {
        raw_config: `socks5://${RFC_GATEWAY_IPS.primary}:1080`,
        node_id: disabledNode.id,
      });
      expect(disabledNodeRes.status).toBe(409);

      await mockAgent.setOptions({ failProbe: true });
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/gateways`);
      await page.getByRole('button', { name: 'Add Gateway' }).first().click();

      const dialog = page.getByRole('dialog');
      await dialog.locator('#gw-raw-config').fill('socks5://127.0.0.1:1080');
      await dialog.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(dialog.getByTestId('gateway-probe-error')).toBeVisible();
      await expect(dialog.getByTestId('gateway-probe-error')).toContainText(/forbidden/i);

      await dialog.locator('#gw-raw-config').fill(`socks5://${RFC_GATEWAY_IPS.primary}:1080`);
      await dialog.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(dialog.getByTestId('gateway-probe-error')).toContainText(
        /simulated upstream probe timeout/i,
      );
      expect(node.id).toBeGreaterThan(0);
    });
  });

  test.describe.serial('S13 — Providers Unbind-on-Delete, Validation, 409 Name & SSRF Guard', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S13.B1 deleting a bound provider warns about affected nodes, returns 200 OK, and unbinds node ip_provider_id to null', async ({
      page,
      api,
      harness,
    }) => {
      const prov = await apiSeed.createProvider(api, { name: 'bound-prov', kind: 'sprintbox' });
      const node = await apiSeed.createNode(api, harness.agentAddr, { ip_provider_id: prov.id });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/providers`);
      await page
        .locator('tr', { hasText: prov.name })
        .getByRole('button', { name: 'Delete', exact: true })
        .click();

      const dialog = page.getByRole('alertdialog');
      await expect(dialog).toContainText(
        `Deleting this provider will unbind 1 node(s) (clearing their provider binding): ${node.name}`,
      );

      const delRespPromise = page.waitForResponse(
        (res) => res.url().endsWith(`/api/v1/providers/${prov.id}`) && res.request().method() === 'DELETE',
      );
      await dialog.getByRole('button', { name: 'Delete Provider' }).click();
      const delResp = await delRespPromise;
      expect(delResp.status()).toBe(200);

      await expect(page.locator('tr', { hasText: prov.name })).toHaveCount(0);
      const nodeDetail = await api.get<{ node: NodeDTO }>(`/api/v1/nodes/${node.id}/detail`);
      expect(nodeDetail.node.ip_provider_id).toBeNull();
    });

    test('S13.B2 invalid provider kind and missing required credentials fail closed with 400', async ({
      page,
      api,
      harness,
    }) => {
      const badKind = await api.requestRaw('POST', '/api/v1/providers', {
        name: 'bad-kind-prov',
        kind: 'INVALID_UPPER!',
      });
      expect(badKind.status).toBe(400);

      const manualCreate = await api.requestRaw('POST', '/api/v1/providers', {
        name: 'manual-rejected',
        kind: 'manual',
      });
      expect(manualCreate.status).toBe(400);

      const catalog = await api.get<{ items: Array<{ kind: string }> }>('/api/v1/providers/catalog');
      expect(catalog.items.some((item) => item.kind === 'manual')).toBe(false);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/providers`);
      await page.getByRole('button', { name: 'Add Provider' }).first().click();
      await expect(page).toHaveURL(/\/providers\/new$/);
      await page
        .getByTestId('provider-catalog-card-cloudflare')
        .getByRole('button', { name: 'Create' })
        .click();
      const dialog = page.getByRole('dialog');
      await dialog.locator('#add-prov-name').fill('missing-cf-secret');
      await dialog.getByRole('button', { name: 'Create Provider' }).click();

      await expect(dialog.getByText(/is required/)).toBeVisible();
    });

    test('S13.B3 duplicate provider name returns 409 inside ProviderConfigDialog', async ({
      page,
      api,
      harness,
    }) => {
      const prov = await apiSeed.createProvider(api, { name: 'dup-prov-name', kind: 'sprintbox' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/providers`);
      await page.getByRole('button', { name: 'Add Provider' }).first().click();
      await expect(page).toHaveURL(/\/providers\/new$/);
      await page
        .getByTestId('provider-catalog-card-sprintbox')
        .getByRole('button', { name: 'Create' })
        .click();
      const dialog = page.getByRole('dialog');
      await dialog.locator('#add-prov-name').fill(prov.name);
      await dialog.locator('#provider-field-auth_login').fill('a123456');
      await dialog.locator('#provider-field-auth_key').fill('synthetic-dup-sb-key');
      await dialog.getByRole('button', { name: 'Create Provider' }).click();

      await expect(dialog.getByText(/409|conflict/i)).toBeVisible();
    });

    test('S13.B4 EditProviderDrawer rejects duplicate name with 409 and unsafe SSRF base_url in Test Connection & PATCH', async ({
      page,
      api,
      harness,
    }) => {
      const provA = await apiSeed.createProvider(api, {
        name: uniqueSuffix('sb-conflict-a'),
        kind: 'sprintbox',
      });
      const provB = await apiSeed.createProvider(api, {
        name: uniqueSuffix('sb-conflict-b'),
        kind: 'sprintbox',
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/providers`);
      await page.locator('tr', { hasText: provB.name }).getByText(provB.name).click();

      const dialog = page.getByRole('dialog');
      await dialog.locator('#edit-prov-name').fill(provA.name);
      await dialog.getByRole('button', { name: 'Save Changes' }).click();
      await expect(dialog.getByText(/conflict \(409\)/i)).toBeVisible();

      await dialog.locator('#edit-prov-name').fill(`${provB.name}-ok`);
      await dialog.getByRole('button', { name: /Advanced options/i }).click();
      await dialog.locator('#edit-provider-field-base_url').fill('http://127.0.0.1:8080');

      await dialog.getByRole('button', { name: 'Test Connection' }).click();
      await expect(dialog.getByTestId('provider-test-result')).toContainText(/base_url must use https/i);

      await dialog.getByRole('button', { name: 'Save Changes' }).click();
      await expect(dialog.locator('form > [role="alert"]')).toContainText(/base_url must use https/i);

      // Clearing unsafe base_url allows clean save without touching stored secret.
      await dialog.locator('#edit-provider-field-base_url').fill('');
      await dialog.getByRole('button', { name: 'Save Changes' }).click();
      await expect(page.locator('tr', { hasText: `${provB.name}-ok` })).toBeVisible();
    });
  });

  test.describe.serial('S06 — Chains Inventory, Reconcile Rollback & Probe Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S06.B1 duplicate chain name returns 409 conflict on /chains/new and via API', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const existing = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'dup-chain-name',
      });
      await attachAuthenticatedSession(page, api);

      const apiDup = await api.requestRaw(
        'POST',
        '/api/v1/chains',
        buildCreateChainPayload([{ hop_order: 0, kind: 'node', node_id: node.id }], {
          name: existing.name,
          entry_port: 8445,
        }),
      );
      expect(apiDup.status).toBe(409);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.locator('#chain-name-input').fill(existing.name);
      await page.locator('#chain-entry-port-input').fill('8445');
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));
      await page.getByRole('button', { name: 'Save & Apply' }).click();

      await expect(page.getByTestId('chain-detail-submit-error')).toBeVisible();
      await expect(page.getByTestId('chain-detail-submit-error')).toContainText(/already exists|conflict/i);
    });

    test('S06.B2 invalid or missing chain ID returns 400/404 and deep-link /chains?chain=999999 warns cleanly', async ({
      page,
      api,
      harness,
    }) => {
      const badId = await api.requestRaw('GET', '/api/v1/chains/abc');
      expect(badId.status).toBe(400);

      const missingId = await api.requestRaw('GET', '/api/v1/chains/999999');
      expect(missingId.status).toBe(404);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/chains?chain=999999`);
      await expect(page).toHaveURL(/\/chains\/999999$/);
      await expect(page.getByText('Chain #999999 does not exist or has already been removed.')).toBeVisible();
    });

    test('S06.B3 failApply:true keeps chain saved cleanly, surfaces apply failure in modal, and retries cleanly', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.setOptions({ failApply: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.locator('#chain-name-input').fill('rollback-draft-chain');
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));
      await page.getByRole('button', { name: 'Save & Apply' }).click();

      // Explicit apply architecture: saving validates & persists DB cleanly without premature restart.
      await expect(page).toHaveURL(/\/chains\/\d+$/);
      const bar = page.getByTestId('pending-changes-bar');
      await expect(bar).toBeVisible();

      await page.getByTestId('pending-changes-open-modal').click();
      const modal = page.getByTestId('apply-changes-modal');
      await expect(modal).toBeVisible();
      await page.getByTestId('apply-changes-confirm-btn').click();
      await expect(modal).toContainText('Failed to apply pending changes');
      await expect(bar).toBeVisible();

      // Clearing failApply and retrying converges cleanly.
      await mockAgent.setOptions({ failApply: false });
      await page.getByTestId('apply-changes-confirm-btn').click();
      await expect(modal).toBeHidden();
      await expect(bar).toBeHidden();

      const chainsAfterApply = await api.get<{ items: ChainDTO[] }>('/api/v1/chains');
      expect(chainsAfterApply.items).toHaveLength(1);
    });

    test('S06.B4 failProbe:true marks hop failed in ChainProbeTable and unknown chain probe returns 404', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks');
      const created = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        egress_mode: 'gateway',
        gateway_id: gw.id,
      });
      await mockAgent.setOptions({ failProbe: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains?chain=${created.id}`);
      await expect(page).toHaveURL(new RegExp(`/chains/${created.id}$`));
      await page.getByRole('button', { name: 'Probe Chain' }).click();
      await expect(page.getByTestId('chain-probe-table')).toContainText(/failed|timeout/i);

      const missingProbe = await api.requestRaw('POST', '/api/v1/chains/999999/probe', {});
      expect(missingProbe.status).toBe(404);
    });

    test('S06.B5 empty hops, invalid entry_port, and invalid egress_mode return 400 and Probe All is disabled with 0 chains', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const emptyHops = await api.requestRaw('POST', '/api/v1/chains', buildCreateChainPayload([]));
      expect(emptyHops.status).toBe(400);

      const badPort = await api.requestRaw(
        'POST',
        '/api/v1/chains',
        buildCreateChainPayload([{ hop_order: 0, kind: 'node', node_id: node.id }], {
          entry_port: 70000,
        }),
      );
      expect(badPort.status).toBe(400);

      const badMode = await api.requestRaw('POST', '/api/v1/chains', {
        name: uniqueSuffix('bad-mode'),
        entry_port: 8443,
        egress_mode: 'invalid_mode',
        hops: [{ hop_order: 0, kind: 'node', node_id: node.id }],
      });
      expect(badMode.status).toBe(400);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/chains`);
      await expect(page.getByRole('button', { name: 'Probe Chain' })).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Probe All' })).toBeDisabled();
    });
  });

  test.describe.serial('S08 — Users List 409 & Empty Accordion Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S08.B1 duplicate username returns 409 inside UserFormModal', async ({ page, api, harness }) => {
      const user = await apiSeed.createUser(api, { username: 'dup-alice' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'New User' }).first().click();
      await page.locator('#user-username').fill(user.username);
      await page.getByRole('button', { name: 'Create User' }).click();

      await expect(page.getByRole('dialog').getByRole('alert').first()).toBeVisible();
      await expect(page.locator('#user-username')).toHaveValue(user.username);
    });

    test('S08.B5 user with 0 subscriptions opens /users/:id showing empty subscriptions state', async ({
      page,
      api,
      harness,
    }) => {
      const user = await apiSeed.createUser(api, { username: 'empty-sub-owner' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await expect(page.locator('tr', { hasText: user.username })).toContainText('0 / 0 active');
      await page.locator('tr', { hasText: user.username }).getByText('0 / 0 active').click();
      await expect(page.locator('table').getByTestId('user-expanded-subs-empty')).toBeVisible();
      await page.getByRole('link', { name: user.username, exact: true }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${user.id}$`));
      await expect(page.getByRole('heading', { name: 'No subscriptions for this user' })).toBeVisible();
    });
  });

  test.describe.serial('S09 — User Detail 409 & Suspension Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S09.B1 disabled user renders suspension banner and sub_listen returns 403', async ({
      page,
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await api.patch(`/api/v1/users/${seeded.user.id}`, { status: 'disabled' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${seeded.user.id}`);
      await expect(
        page.getByText(
          'User account is disabled — all owned subscriptions are suspended in Xray and unavailable on the public subscription listener.',
        ),
      ).toBeVisible();

      const res = await page.request.get(
        `${harness.subUrl}/sub/${seeded.subscription.sub_token}?format=vless`,
      );
      expect(res.status()).toBe(403);
    });

    test('S09.B3 Edit Profile duplicate username returns 409 and preserves original username', async ({
      page,
      api,
      harness,
    }) => {
      const existing = await apiSeed.createUser(api, { username: 'existing-peer' });
      const target = await apiSeed.createUser(api, { username: 'rename-target' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${target.id}`);
      await page.getByRole('button', { name: 'Edit Profile' }).click();
      await page.locator('#user-username').fill(existing.username);
      await page.getByRole('button', { name: 'Save Changes' }).click();

      await expect(page.getByRole('dialog').getByRole('alert').first()).toBeVisible();
      const fetched = await api.get<{ username: string }>(`/api/v1/users/${target.id}`);
      expect(fetched.username).toBe(target.username);
    });

    test('S09.B5 DELETE /api/v1/users/999999 returns 404 and re-enabling suspended user restores 200 delivery', async ({
      page,
      api,
      harness,
    }) => {
      const missingDel = await api.requestRaw('DELETE', '/api/v1/users/999999');
      expect(missingDel.status).toBe(404);

      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await api.patch(`/api/v1/users/${seeded.user.id}`, { status: 'disabled' });
      const blockedRes = await page.request.get(
        `${harness.subUrl}/sub/${seeded.subscription.sub_token}?format=vless`,
      );
      expect(blockedRes.status()).toBe(403);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/users/${seeded.user.id}`);
      await page.getByRole('button', { name: 'Enable User' }).first().click();
      await expect(page.getByRole('button', { name: 'Disable User' })).toBeVisible();

      const restoredRes = await page.request.get(
        `${harness.subUrl}/sub/${seeded.subscription.sub_token}?format=vless`,
      );
      expect(restoredRes.status()).toBe(200);
    });
  });

  test.describe.serial('S10 — Subscriptions 409, Tri-State null & Delivery Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S10.B1 duplicate subscription name for same user returns 409', async ({ page, api, harness }) => {
      const user = await apiSeed.createUser(api);
      await apiSeed.createSubscription(api, user.id, { name: 'Primary' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await page.getByRole('button', { name: 'New Subscription' }).first().click();
      await selectRadixOption(page, page.locator('#sub-user-id'), String(user.id));
      await page.locator('#sub-name').fill('Primary');
      await page.getByRole('button', { name: 'Create Subscription' }).click();

      await expect(page.getByRole('dialog').getByRole('alert').first()).toBeVisible();
    });

    test('S10.B2 inactive subscription shows Delivery Drawer warning and sub_listen returns 403; unknown token returns 404', async ({
      page,
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await api.patch(`/api/v1/subscriptions/${seeded.subscription.id}`, { status: 'disabled' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      await expect(
        page.getByText(
          'Subscription unavailable — Public listener returns 403 for client formats until reactivated',
        ),
      ).toBeVisible();

      const disabledRes = await page.request.get(
        `${harness.subUrl}/sub/${seeded.subscription.sub_token}?format=vless`,
      );
      expect(disabledRes.status()).toBe(403);

      const unknownRes = await page.request.get(`${harness.subUrl}/sub/nonexistent-token-000?format=vless`);
      expect(unknownRes.status()).toBe(404);
    });

    test('S10.B3 tri-state PATCH Clear Expiry sends explicit expire_at: null and clears expiry', async ({
      page,
      api,
      harness,
    }) => {
      const user = await apiSeed.createUser(api);
      const sub = await apiSeed.createSubscription(api, user.id, {
        name: 'expiring-sub',
        expire_at: '2028-06-15T00:00:00Z',
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await page
        .locator('tr', { hasText: sub.name })
        .getByRole('button', { name: `More actions for ${sub.name}`, exact: true })
        .click();
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();

      const patchReqPromise = page.waitForRequest(
        (req) => req.url().includes(`/api/v1/subscriptions/${sub.id}`) && req.method() === 'PATCH',
      );
      await page.getByRole('button', { name: 'Clear Expiry' }).click();
      await page.getByRole('button', { name: 'Save Changes' }).click();

      const req = await patchReqPromise;
      const body = req.postDataJSON() as { expire_at?: unknown };
      expect(body.expire_at).toBeNull();
    });

    test('S10.B4 Sing-Box tab shows XHTTP incompatibility warning and sub_listen emits X-Waygate-Format-Warning', async ({
      page,
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      await page
        .getByRole('tablist', { name: 'Subscription format tabs' })
        .getByRole('tab', { name: 'Sing-Box' })
        .click();
      await expect(
        page.getByText(/Sing-Box format does not natively support Xray XHTTP transport/),
      ).toBeVisible();

      const res = await page.request.get(
        `${harness.subUrl}/sub/${seeded.subscription.sub_token}?format=singbox`,
      );
      expect(res.status()).toBe(200);
      expect(res.headers()['x-waygate-format-warning']).toBeTruthy();
    });

    test('S10.B5 QR SVG renders inside sanitized data URI img without raw script execution', async ({
      page,
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      const img = page.locator(
        `img[alt="Subscription QR code for ${seeded.user.username} / ${seeded.subscription.name}"]`,
      );
      await expect(img).toBeVisible();
      const src = await img.getAttribute('src');
      expect(src).toMatch(/^data:image\/svg\+xml/);
      expect(src).not.toContain('<script');
    });
  });

  test.describe.serial('S11 — Alerts Built-In Rules 409 & Webhook 401/404/503', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S11.B1 built-in alert rule Delete button is disabled and API DELETE returns 409 conflict', async ({
      page,
      api,
      harness,
    }) => {
      const rules = await api.get<AlertRuleListResponse>('/api/v1/alerts/rules');
      const builtin = rules.items.find((r) => r.is_builtin);
      expect(builtin).toBeDefined();
      if (!builtin) return;

      const delRes = await api.requestRaw('DELETE', `/api/v1/alerts/rules/${builtin.id}`);
      expect(delRes.status).toBe(409);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/alerts?tab=rules`);
      const row = page.locator('tr', { hasText: builtin.name }).first();
      await expect(row.getByRole('button', { name: 'Delete', exact: true })).toBeDisabled();
    });

    test('S11.B5 Security Webhook displays disabled 503 panel and is absent (404) on subPort', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/alerts?tab=webhook`);
      await expect(page.getByRole('heading', { name: 'Security Webhook Receiver' })).toBeVisible();
      await expect(page.getByText(/503 service_unavailable/)).toBeVisible();

      const adminWebhook = await page.request.post(`${harness.adminApiUrl}/api/v1/alerts/webhook/security`, {
        headers: {
          Authorization: 'Bearer invalid-synthetic-webhook-token',
          'Content-Type': 'application/json',
        },
        data: { source: 'fail2ban', severity: 'warning', message: 'Synthetic test' },
      });
      expect([401, 503]).toContain(adminWebhook.status());

      const subWebhook = await page.request.post(`${harness.subUrl}/api/v1/alerts/webhook/security`, {
        data: { source: 'fail2ban', severity: 'warning', message: 'Synthetic test' },
      });
      expect(subWebhook.status()).toBe(404);
    });

    test('S11.B6 Events tab displays capped-window footer and empty state', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/alerts?tab=events`);
      await expect(page.getByRole('heading', { name: 'All clear — no alert events recorded' })).toBeVisible();
      await expect(page.getByText('Showing 0 alert events (window capped at 100)')).toBeVisible();
    });
  });

  test.describe.serial('S12 — IP Rotation Offline Gate 409, Rollback 409 & Concurrent Guard', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S12.B1 offline Pre-Cutover Gate fails with 409 ErrGateFailed keeping Planned state', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const rotation = await api.post<IPRotationDTO>(
        '/api/v1/ip/rotations/plan',
        buildPlanRotationPayload(node.id, { new_ipv4: RFC_ROTATION_TARGETS.newIpv4 }),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}?tab=ip&rotation=${rotation.id}`);
      await page.getByRole('button', { name: 'Run Pre-Cutover Gate' }).click();

      await expect(page.getByText('rotation_error').first()).toBeVisible();
      await expect(page.getByText('Pre-cutover gate failed').first()).toBeVisible();

      const list = await api.get<{ items: IPRotationDTO[] }>(`/api/v1/ip/rotations?node_id=${node.id}`);
      const updated = list.items.find((r) => r.id === rotation.id);
      expect(updated?.state).toBe('planned');
      expect(updated?.error).toBeTruthy();
    });

    test('S12.B2 Rollback is absent in Planned UI and returns 409 conflict on API', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const rotation = await api.post<IPRotationDTO>(
        '/api/v1/ip/rotations/plan',
        buildPlanRotationPayload(node.id),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}?tab=ip&rotation=${rotation.id}`);
      await expect(page.getByRole('button', { name: 'Rollback Rotation' })).toHaveCount(0);

      const res = await api.requestRaw('POST', `/api/v1/ip/rotations/${rotation.id}/rollback`, {});
      expect(res.status).toBe(409);
    });

    test('S12.B5 concurrent active rotation locks Change IP button and returns 409 conflict on API', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const rotation = await api.post<IPRotationDTO>(
        '/api/v1/ip/rotations/plan',
        buildPlanRotationPayload(node.id),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}?tab=ip`);
      await expect(
        page.getByText(new RegExp(`Staged rotation #${rotation.id} is currently active`)),
      ).toBeVisible();
      await expect(page.getByRole('button', { name: 'Change IP', exact: true })).toBeDisabled();

      const res = await api.requestRaw('POST', '/api/v1/ip/rotations/plan', {
        node_id: node.id,
        new_ipv4: '198.51.100.21',
      });
      expect(res.status).toBe(409);
    });
  });

  test.describe.serial('S14 — Audit limit+1 Pagination & Meta Redaction', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S14.B1 Audit pagination shows Page 1 without fabricated total count', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/audit`);
      await expect(page.getByText('Page 1', { exact: true })).toBeVisible();
      await expect(page.getByText(/Page 1 of \d+/)).toHaveCount(0);
    });

    test('S14.B2 nonexistent actor filter renders empty state and Clear restores entries', async ({
      page,
      api,
      harness,
    }) => {
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit`);
      await page.locator('#audit-filter-actor').fill('no-such-actor-999');
      await page.getByRole('button', { name: 'Apply Filters' }).click();
      await expect(page.getByRole('button', { name: 'Inspect', exact: true })).toHaveCount(0);

      await page.getByRole('button', { name: 'Clear', exact: true }).click();
      await expect(page.getByRole('button', { name: 'Inspect', exact: true }).first()).toBeVisible();
    });

    test('S14.B5 Audit meta drawer after node.create and reveal_secrets never leaks raw keys', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await stepUpViaAPI(api, harness.adminPassword);
      await api.post(`/api/v1/nodes/${node.id}/config/reveal-secrets`, {});
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit?target_kind=node&target_id=${node.id}`);
      await page.getByRole('button', { name: 'Inspect', exact: true }).first().click();
      const drawer = page.getByRole('dialog');
      await expect(drawer).toBeVisible();
      const text = await drawer.innerText();
      expect(text).not.toContain('reality_private_key');
    });
  });

  test.describe.serial('S15 — Account Security & Rate-Limit Boundaries', () => {
    test.describe.serial('S15 non-lockout password & TOTP errors (6/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let api: ApiTestClient;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await stepUpViaAPI(api, isolated.adminCredentials.password);
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S15.B1 wrong current password in Update Password returns 400 without logging user out', async ({
        page,
      }) => {
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/account`);
        await page.locator('#account-current-password').fill('WrongCurrent!2026');
        await page.locator('#account-new-password').fill('ValidNewPass!2026');
        await page.locator('#account-confirm-password').fill('ValidNewPass!2026');
        await page.getByRole('button', { name: 'Update Password' }).click();

        await expect(page.getByRole('alert').last()).toBeVisible();
        await expect(page).toHaveURL(/\/account$/);
        const meRes = await api.requestRaw('GET', '/api/v1/auth/me');
        expect(meRes.status).toBe(200);
      });

      test('S15.B5 wrong TOTP on password change returns 400 invalid_totp, duplicate setup returns 409, and invalid session ID returns 400/404', async ({
        page,
      }) => {
        await stepUpViaAPI(api, isolated.adminCredentials.password);
        const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
        await waitForSafeTotpWindow();
        const enabled = await api.post<{ totp_enabled: boolean; recovery_codes: string[] }>(
          '/api/v1/auth/totp/enable',
          {
            code: generateTotpCode(setup.secret, Date.now() - 30_000),
          },
        );
        await stepUpViaAPI(api, isolated.adminCredentials.password, enabled.recovery_codes[0]);

        const dupSetup = await api.requestRaw('POST', '/api/v1/auth/totp/setup', {});
        expect(dupSetup.status).toBe(409);

        const badSess = await api.requestRaw('DELETE', '/api/v1/auth/sessions/abc');
        expect(badSess.status).toBe(400);
        const missingSess = await api.requestRaw('DELETE', '/api/v1/auth/sessions/999999');
        expect(missingSess.status).toBe(404);

        await loginViaUI(
          page,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
          setup.secret,
          isolated.baseURL,
        );

        const badCode = generateInvalidTotpCode(setup.secret);
        await page.goto(`${isolated.baseURL}/account`);
        await page.locator('#account-current-password').fill(isolated.adminCredentials.password);
        await page.locator('#account-new-password').fill('ValidNextPass!2026');
        await page.locator('#account-confirm-password').fill('ValidNextPass!2026');
        await page.locator('#account-pw-totp-code').fill(badCode);

        const changePwPromise = page.waitForResponse(
          (res) => res.url().endsWith('/api/v1/auth/change-password') && res.request().method() === 'POST',
        );
        await page.getByRole('button', { name: 'Update Password' }).click();
        const changePwRes = await changePwPromise;
        expect(changePwRes.status()).toBe(400);
        await expect(page.getByRole('alert').last()).toContainText(/invalid_totp|invalid verification code/i);
        await expect(page).toHaveURL(/\/account$/);
      });
    });

    test('S15.B3 wrong TOTP enable code returns 400 and exceeding 10/min rate limit triggers 429 rate_limited', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/account`);
      await page.getByRole('button', { name: 'Set Up 2FA' }).click();
      await confirmStepUpDialog(page, isolated.adminCredentials.password);
      const secretText = (
        await page
          .locator('code')
          .filter({ hasText: /^[A-Z2-7]{16,}$/ })
          .first()
          .innerText()
      ).trim();
      const badCode = generateInvalidTotpCode(secretText);

      const totpSection = page.locator('section[aria-labelledby="totp-security-heading"]');
      await page.locator('#totp-enable-code').fill(badCode);
      const firstEnablePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/enable') && res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Enable 2FA' }).click();
      const firstEnableRes = await firstEnablePromise;
      expect(firstEnableRes.status()).toBe(400);
      await expect(totpSection.getByRole('alert')).toContainText('invalid verification code');

      // Exhaust remaining 7 slots of DefaultRateLimitMax (10): 1 login + 1 step-up + 1 UI + 7 API = 10
      for (let i = 0; i < 7; i += 1) {
        const res = await api.requestRaw('POST', '/api/v1/auth/totp/enable', { code: badCode });
        expect(res.status).toBe(400);
      }

      const rateLimitedPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/enable') && res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Enable 2FA' }).click();
      const rateLimitedRes = await rateLimitedPromise;
      expect(rateLimitedRes.status()).toBe(429);
      await expect(totpSection.getByRole('alert')).toContainText(
        /rate_limited|too many authentication attempts/i,
      );
      await expect(totpSection.getByRole('alert')).toContainText(/Retry in \d+s/);
    });

    test('S15.B4 wrong password or TOTP in Disable 2FA returns 400 without logging out and exceeding 10/min rate limit triggers 429', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await stepUpViaAPI(api, isolated.adminCredentials.password);
      const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
      await waitForSafeTotpWindow();
      await api.post('/api/v1/auth/totp/enable', {
        code: generateTotpCode(setup.secret, Date.now() - 30_000),
      });

      await loginViaUI(
        page,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
        setup.secret,
        isolated.baseURL,
      );

      const badCode = generateInvalidTotpCode(setup.secret);
      await page.goto(`${isolated.baseURL}/account`);
      await page.getByRole('button', { name: 'Disable 2FA' }).click();
      const dialog = page.getByRole('alertdialog');
      await page.locator('#disable-totp-password').fill('WrongDisablePass!2026');
      await page.locator('#disable-totp-code').fill(badCode);
      const firstDisablePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/disable') && res.request().method() === 'POST',
      );
      await dialog.getByRole('button', { name: 'Disable 2FA' }).click();
      const firstDisableRes = await firstDisablePromise;
      expect(firstDisableRes.status()).toBe(400);
      await expect(dialog.getByRole('alert')).toContainText('invalid current password');

      // Exhaust remaining 4 slots of DefaultRateLimitMax (10): 1 login + 1 step-up + 1 enable + 2 loginViaUI + 1 UI + 4 API = 10
      for (let i = 0; i < 4; i += 1) {
        const res = await api.requestRaw('POST', '/api/v1/auth/totp/disable', {
          password: 'WrongDisablePass!2026',
          code: badCode,
        });
        expect(res.status).toBe(400);
      }

      const rateLimitedPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/disable') && res.request().method() === 'POST',
      );
      await dialog.getByRole('button', { name: 'Disable 2FA' }).click();
      const rateLimitedRes = await rateLimitedPromise;
      expect(rateLimitedRes.status()).toBe(429);
      await expect(dialog.getByRole('alert')).toContainText(/rate_limited|too many authentication attempts/i);
      await expect(dialog).toBeVisible();
      await expect(page).toHaveURL(/\/account$/);
    });
  });

  test.describe.serial('S16 — Admin Accounts & Step-Up Boundaries', () => {
    test('S16.B1 self-delete and last-admin delete buttons are disabled and API returns 409', async ({
      page,
      api,
      harness,
      resetState,
    }) => {
      await resetState();
      const me = await api.get<{ admin: AdminDTO }>('/api/v1/auth/me');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings/admins`);
      await expect(page.getByRole('button', { name: `Delete admin ${me.admin.username}` })).toBeDisabled();

      await stepUpViaAPI(api, harness.adminPassword);
      const selfDel = await api.requestRaw('DELETE', `/api/v1/admins/${me.admin.id}`);
      expect(selfDel.status).toBe(409);
    });

    test.describe.serial('S16 step-up auth boundaries (6/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let api: ApiTestClient;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await stepUpViaAPI(api, isolated.adminCredentials.password);
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S16.B2 step-up password reset with wrong acting current_password returns 400 without logging out', async ({
        page,
      }) => {
        const second = buildCreateAdminPayload({ username: 'ops-stepup-b2' });
        await api.post<AdminDTO>('/api/v1/admins', second);
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/settings/admins`);
        await page.getByRole('button', { name: `Reset password for ${second.username}` }).click();
        await page.locator('#reset-new-password').fill('ValidTargetPass!2026');
        await page.locator('#reset-confirm-password').fill('ValidTargetPass!2026');
        await page.locator('#reset-current-password').fill('WrongActingPass!2026');
        await page.getByRole('button', { name: 'Reset Password', exact: true }).last().click();

        await expect(page.getByRole('dialog').getByRole('alert')).toBeVisible();
        const meRes = await api.requestRaw('GET', '/api/v1/auth/me');
        expect(meRes.status).toBe(200);
      });

      test('S16.B4 step-up password reset with wrong acting totp_code returns 400 invalid_totp when 2FA is enabled', async ({
        page,
      }) => {
        const second = buildCreateAdminPayload({ username: 'ops-stepup-b4' });
        const createdSecond = await api.post<AdminDTO>('/api/v1/admins', second);
        const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
        await waitForSafeTotpWindow();
        await api.post('/api/v1/auth/totp/enable', {
          code: generateTotpCode(setup.secret, Date.now() - 30_000),
        });

        await loginViaUI(
          page,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
          setup.secret,
          isolated.baseURL,
        );

        const badCode = generateInvalidTotpCode(setup.secret);
        await page.goto(`${isolated.baseURL}/settings/admins`);
        await page.getByRole('button', { name: `Reset password for ${second.username}` }).click();
        await page.locator('#reset-new-password').fill('ValidTargetPass!2026');
        await page.locator('#reset-confirm-password').fill('ValidTargetPass!2026');
        await page.locator('#reset-current-password').fill(isolated.adminCredentials.password);
        await page.locator('#reset-totp-code').fill(badCode);

        const resetPromise = page.waitForResponse(
          (res) =>
            res.url().endsWith(`/api/v1/admins/${createdSecond.id}/reset-password`) &&
            res.request().method() === 'POST',
        );
        await page.getByRole('button', { name: 'Reset Password', exact: true }).last().click();
        const resetRes = await resetPromise;
        expect(resetRes.status()).toBe(400);
        await expect(page.getByRole('dialog').getByRole('alert')).toContainText(
          /invalid_totp|invalid verification code/i,
        );
      });
    });
  });

  test.describe.serial('S17 — Sub-Page Iframe Sandbox XSS & Telegram Unconfigured Guard', () => {
    test.beforeEach(async ({ api, resetState }) => {
      await resetState();
      await resetRuntimeSettings(api);
    });

    test.afterEach(async ({ api }) => {
      await resetRuntimeSettings(api);
    });

    test('S17.B1 custom HTML rejects <script> fail-closed, previews safe template in <iframe sandbox=""> with script-src none, and rejects invalid Go template', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=sub-page`);
      await page.getByLabel('Enable Custom HTML Template').check();
      await page
        .locator('#subpage-custom-html')
        .fill('<html><body><script>window.top.__waygateXss = true;</script><h1>Safe</h1></body></html>');

      // Active <script> tag must be rejected fail-closed with 400 on both preview and save.
      const rejectedPreviewPromise = page.waitForResponse(
        (res) =>
          res.url().endsWith('/api/v1/settings/subscription-page/preview') &&
          res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Refresh Preview' }).click();
      expect((await rejectedPreviewPromise).status()).toBe(400);

      const rejectedSavePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/settings/subscription-page') && res.request().method() === 'PUT',
      );
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      expect((await rejectedSavePromise).status()).toBe(400);

      const xssAfterReject = await page.evaluate(
        () => (window as unknown as { __waygateXss?: boolean }).__waygateXss,
      );
      expect(xssAfterReject).toBeUndefined();

      // Safe custom HTML without scripts previews & saves cleanly with script-src 'none' CSP in sandboxed iframe.
      await page
        .locator('#subpage-custom-html')
        .fill('<!DOCTYPE html><html><body><h1>{{.Title}}</h1><p>Safe</p></body></html>');

      const previewPromise = page.waitForResponse(
        (res) =>
          res.url().endsWith('/api/v1/settings/subscription-page/preview') &&
          res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Refresh Preview' }).click();
      const previewRes = await previewPromise;
      expect(previewRes.status()).toBe(200);
      const previewJson = (await previewRes.json()) as { csp: string };
      expect(previewJson.csp).toContain("script-src 'none'");

      const iframe = page.locator('iframe[title="Subscription landing page preview"]');
      expect(await iframe.getAttribute('sandbox')).toBe('');

      const savePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/settings/subscription-page') && res.request().method() === 'PUT',
      );
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      expect((await savePromise).status()).toBe(200);
      await expectToast(page, 'Subscription page saved');

      await page.locator('#subpage-custom-html').fill('<html><body>{{.UndefinedField}}</body></html>');
      const invalidSavePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/settings/subscription-page') && res.request().method() === 'PUT',
      );
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      const invalidSaveRes = await invalidSavePromise;
      expect(invalidSaveRes.status()).toBe(400);
      await expect(page.getByRole('alert').first()).toBeVisible();
    });

    test('S17.B5 unconfigured Telegram Send Test Notification surfaces 503/error and invalid chat ID rejected', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=telegram`);
      await page.locator('#telegram-chat-id-input').fill('not-a-chat-id');
      await page.getByRole('button', { name: 'Add Chat ID' }).click();
      await expect(page.getByRole('alert')).toBeVisible();

      await page.getByRole('button', { name: 'Send Test Notification' }).click();
      await expect(page.getByRole('alert').first()).toBeVisible();
    });
  });
});
