import type { Page } from '@playwright/test';
import type {
  AdminDTO,
  AlertRuleListResponse,
  AuditListResponse,
  ChainDTO,
  IPRotationDTO,
  NodeConfigSnapshotDTO,
  NodeDTO,
  SubscriptionListResponse,
  TOTPSetupResponse,
} from '../../src/api/types';
import { generateTotpCode } from '../fixtures/auth';
import { expectRadixOptionState, selectRadixOption } from '../fixtures/radix-select';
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
import { ApiTestClient, apiSeed, expect, loginViaAPI, loginViaUI, test } from '../fixtures/waygated-harness';

async function attachAuthenticatedSession(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function mustItem<T>(items: readonly T[], index: number, label: string): T {
  const item = items[index];
  expect(item, `Expected ${label} at index ${index}`).toBeDefined();
  if (item === undefined) {
    throw new Error(`Missing ${label} at index ${index}`);
  }
  return item;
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

    test('Core.B2 stale CSRF token triggers single 403 csrf_failed refresh retry and succeeds', async ({
      harness,
      workerApi,
    }) => {
      const client = workerApi.cloneSession();
      client.setCsrfToken('stale-invalid-csrf-token');

      const created = await client.post<NodeDTO>(
        '/api/v1/nodes',
        buildCreateNodePayload(harness.agentAddr, { name: uniqueSuffix('csrf-retry') }),
      );
      expect(created.id).toBeGreaterThan(0);
    });

    test('Core.B3 DisallowUnknownFields rejects unknown JSON keys with 400 bad_request', async ({ api }) => {
      const res = await api.requestRaw('POST', '/api/v1/users', {
        username: uniqueSuffix('unknown-key'),
        unexpected_unknown_field: true,
      });
      expect(res.status).toBe(400);
      const body = (await res.json()) as { code: string };
      expect(body.code).toBe('bad_request');
    });

    test('Core.B4 1 MiB JSON body limit returns 413 payload_too_large from waygated', async ({
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const oversizedPayload = {
        config_mode: 'managed',
        core_type: 'xray',
        core_config: {
          padding_blob: 'a'.repeat(1_048_600),
        },
        apply: false,
      };
      const res = await api.requestRaw('PUT', `/api/v1/nodes/${node.id}/config`, oversizedPayload);
      expect(res.status).toBe(413);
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
      const modeGroup = page.getByRole('radiogroup', { name: 'Configuration mode' });
      await modeGroup.getByRole('radio', { name: 'Raw' }).click();
      const draftMarker = '{"inbounds":[{"tag":"local-unsaved-draft"}]}';
      await page.locator('#workbench-template-editor').fill(draftMarker);
      await expect(page.getByTestId('node-core-json-status')).toHaveAttribute('aria-label', 'Valid JSON');

      // Trigger real backend node sync while local draft is dirty
      await api.post(`/api/v1/nodes/${node.id}/sync`);
      await page.waitForTimeout(500);
      await expect(page.locator('#workbench-template-editor')).toHaveValue(draftMarker);
    });
  });

  test.describe.serial('S00 — Unreachable Control Plane & Recovery', () => {
    test('S00.B1 503 unreachable backend renders Control plane unreachable and Health Probe Failed', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/`);
      await expect(page.locator('#boot-error-title')).toHaveText('Control plane unreachable');
      await expect(page.getByText('Health Probe Failed')).toBeVisible();
    });

    test('S00.B2 unreachable screen displays role="alert" diagnostic without raw /api/v1/ paths', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/`);
      await expect(page.getByRole('alert')).toContainText('Health check failed:');
      await expect(page.getByRole('alert')).not.toContainText('/api/v1/');
    });

    test('S00.B3 repeated Retry Connection while still 503 stays cleanly on unreachable screen', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/`);
      await page.getByRole('button', { name: /Retry/i }).click();
      await expect(page.locator('#boot-error-title')).toHaveText('Control plane unreachable');
    });

    test('S00.B4 Check Private Network expands connectivity guidance without errors', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/`);
      await page.getByRole('button', { name: 'Check Private Network' }).click();
      await expect(page.locator('#boot-wg-checklist')).toBeVisible();
      await expect(page.getByText('ssh -N -L 8090:127.0.0.1:8090 host')).toBeVisible();
    });

    test('S00.B5 recoverFromUnreachable transitions to /login and unknown unauthenticated routes redirect', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });
      await page.goto(`${isolated.baseURL}/does-not-exist`);
      await expect(page.locator('#boot-error-title')).toHaveText('Control plane unreachable');

      await isolated.recoverFromUnreachable();
      await page.getByRole('button', { name: /Retry/i }).click();
      await expect(page).toHaveURL(/\/login/);
    });
  });

  test.describe.serial('S01 — Auth 401, Validation, 429 Rate Limit & 415', () => {
    test('S01.B1 wrong password returns 401 Invalid username or password', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill('WrongPassword!2026');
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await expect(page.getByRole('alert')).toContainText('Invalid username or password');
      await expect(page).toHaveURL(/\/login$/);
    });

    test('S01.B2 unknown username returns identical 401 message preventing user enumeration', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill('nonexistent-operator');
      await page.locator('#login-password').fill('WrongPassword!2026');
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await expect(page.getByRole('alert')).toContainText('Invalid username or password');
    });

    test('S01.B3 empty username and password trigger client-side validation without API call', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      let loginCalls = 0;
      page.on('request', (req) => {
        if (req.url().includes('/api/v1/auth/login')) loginCalls += 1;
      });

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await expect(page.getByLabel('Username')).toHaveAttribute('aria-invalid', 'true');
      await expect(page.getByText('Enter a username (2–64 characters).')).toBeVisible();
      expect(loginCalls).toBe(0);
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

    test('S01.B5 non-JSON Content-Type on /api/v1/auth/login returns 415 unsupported_media_type', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const res = await page.request.post(`${isolated.baseURL}/api/v1/auth/login`, {
        headers: { 'Content-Type': 'text/plain', Origin: isolated.baseURL },
        data: 'username=e2eadmin&password=bad',
      });
      expect(res.status()).toBe(415);
    });
  });

  test.describe.serial('S02 — TOTP 5-Attempt Lockout, Replay & Refresh Redirect', () => {
    async function setupTotpAdmin(baseURL: string, username: string, password: string) {
      const api = new ApiTestClient(baseURL);
      await loginViaAPI(api, username, password);
      const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
      const code = generateTotpCode(setup.secret, Date.now() - 30_000);
      await api.post('/api/v1/auth/totp/enable', { code });
      return setup.secret;
    }

    test('S02.B1 invalid 6-digit TOTP decrements attempts remaining', async ({ page, startIsolated }) => {
      const isolated = await startIsolated();
      const secret = await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );
      const badCode = generateTotpCode(secret) === '000000' ? '111111' : '000000';

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await page.locator('#totp-code').fill(badCode);
      await page.getByRole('button', { name: 'Verify & Sign In' }).click();
      await expect(page.getByText('4 attempts remaining')).toBeVisible();
    });

    test('S02.B2 invalid TOTP format blocks submit with validation error', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await page.locator('#totp-code').fill('abc12');
      await page.getByRole('button', { name: 'Verify & Sign In' }).click();
      await expect(page.getByText('Enter a 6-digit verification code.')).toBeVisible();
    });

    test('S02.B3 invalid recovery code returns error cleanly', async ({ page, startIsolated }) => {
      const isolated = await startIsolated();
      await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await page.getByRole('button', { name: 'Use a recovery code instead' }).click();
      await page.getByLabel('Recovery Code').fill('AAAA-BBBB-CCCC-DDDD');
      await page.getByRole('button', { name: 'Verify & Sign In' }).click();
      await expect(page.getByText(/attempts remaining/i)).toBeVisible();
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
      const badCode = generateTotpCode(secret) === '000000' ? '111111' : '000000';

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

    test('S02.B5 page reload on /login/totp redirects back to /login when challenge is absent', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      await page.goto(`${isolated.baseURL}/login`);
      await page.getByLabel('Username').fill(isolated.adminCredentials.username);
      await page.locator('#login-password').fill(isolated.adminCredentials.password);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();
      await expect(page).toHaveURL(/\/login\/totp$/);

      await page.reload();
      await expect(page).toHaveURL(/\/login$/);
    });

    test('S02.B6 forged challenge_token returns 401 invalid_challenge and replayed TOTP returns 401', async ({
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const secret = await setupTotpAdmin(
        isolated.baseURL,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
      );

      const client = new ApiTestClient(isolated.baseURL);
      const forged = await client.requestRaw('POST', '/api/v1/auth/totp', {
        challenge_token: 'forged-invalid-challenge-token',
        code: '123456',
      });
      expect(forged.status).toBe(401);

      const usedCode = generateTotpCode(secret, Date.now());
      const login1 = await client.post<{ challenge_token?: string }>('/api/v1/auth/login', {
        username: isolated.adminCredentials.username,
        password: isolated.adminCredentials.password,
      });
      await client.post('/api/v1/auth/totp', {
        challenge_token: login1.challenge_token,
        code: usedCode,
      });

      const client2 = new ApiTestClient(isolated.baseURL);
      const login2 = await client2.post<{ challenge_token?: string }>('/api/v1/auth/login', {
        username: isolated.adminCredentials.username,
        password: isolated.adminCredentials.password,
      });
      const replayRes = await client2.requestRaw('POST', '/api/v1/auth/totp', {
        challenge_token: login2.challenge_token,
        code: usedCode,
      });
      expect(replayRes.status).toBe(401);
      const replayBody = (await replayRes.json()) as { code: string };
      expect(replayBody.code).toBe('totp_replayed');
    });
  });

  test.describe.serial('S03 — Overview Empty State & Search ⌘K Empty Query', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S03.B1 0-node fleet renders No nodes registered yet and 0 / 0 Nodes Online', async ({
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

    test('S03.B4 Search ⌘K unmatched query renders empty state cleanly', async ({ page, api, harness }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('button', { name: /Search nodes, chains/ })).toBeVisible();
      await page.keyboard.press('Control+k');
      const combobox = page.getByRole('combobox', {
        name: 'Search routes, commands, or cluster entities',
      });
      await combobox.fill('zz-nonexistent-query-999');
      await expect(page.getByText('No matching routes, commands, or entities')).toBeVisible();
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

    test('S04.B1 agent_addr with https:// scheme is rejected client-side', async ({ page, api, harness }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();

      await page.locator('#add-node-name').fill('bad-scheme-node');
      await page.locator('#add-node-agent-addr').fill('https://10.250.0.10:9223');
      await page.getByRole('button', { name: 'Create Node' }).click();

      await expect(
        page.getByText('Enter raw host:port without an http:// or https:// scheme.').first(),
      ).toBeVisible();
    });

    test('S04.B2 agent_addr rejects wildcard/IPv4-mapped/obfuscated hosts and accepts public IP and DNS', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();

      await page.locator('#add-node-name').fill('bad-wildcard-agent');
      const agentInput = page.locator('#add-node-agent-addr');

      for (const badAddr of ['0.0.0.0:9223', '[::ffff:7f00:1]:9223', '0x7f000001:9223']) {
        await agentInput.fill(badAddr);
        await page.getByRole('button', { name: 'Create Node' }).click();
        await expect(agentInput).toHaveAttribute('aria-invalid', 'true');
      }

      // Public IP and DNS hostnames are valid agent_addr values (verified by mTLS SAN).
      await agentInput.fill('203.0.113.10:9223');
      await expect(agentInput).not.toHaveAttribute('aria-invalid', 'true');
      await agentInput.fill('exit.example.com:9223');
      await expect(agentInput).not.toHaveAttribute('aria-invalid', 'true');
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
      await row.getByRole('button', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Node' }).click();
      await expect(page.getByRole('heading', { name: 'Cannot Delete Node · 409 Conflict' })).toBeVisible();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Close', exact: true }).click();

      await row.getByRole('button', { name: 'Disable', exact: true }).click();
      await expect(page.getByRole('heading', { name: `Cannot Disable ${seeded.node.name}` })).toBeVisible();
    });

    test('S04.B6 clearing required public_ipv4 on node in ipv4 chain returns 409 conflict', async ({
      api,
      harness,
    }) => {
      const hop0 = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const hop1 = await apiSeed.createNode(api, harness.agentAddr);
      await apiSeed.createChain(
        api,
        [
          { hop_order: 0, kind: 'node', node_id: hop0.id },
          { hop_order: 1, kind: 'node', node_id: hop1.id, transit_family: 'ipv4' },
        ],
        { egress_mode: 'direct' },
      );
      const res = await api.requestRaw('PATCH', `/api/v1/nodes/${hop1.id}`, {
        public_ipv4: '',
      });
      expect(res.status).toBe(409);
    });
  });

  test.describe.serial('S05 — Config Apply-Deferred, Dry-Run Fail, Byte Budget, 502 & Dirty Guard', () => {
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

      await expect(page.getByText('Saved Without Live Apply')).toBeVisible();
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
      await expect(page.getByText('Node synced cleanly')).toBeVisible();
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
      await expect(page.getByText('Validation Failed')).toBeVisible();
      await expect(page.getByText(/simulated agent validation failure/)).toBeVisible();
    });

    test('S05.B4 template exceeding 256 KiB triggers Size limit exceeded toast and blocks API mutation', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.clearRequests();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page
        .getByRole('radiogroup', { name: 'Configuration mode' })
        .getByRole('radio', { name: 'Raw' })
        .click();
      const bigJson = JSON.stringify({ pad: 'x'.repeat(262_200) });
      await page.locator('#workbench-template-editor').fill(bigJson);

      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Size limit exceeded')).toBeVisible();

      const reqs = await mockAgent.getRequests();
      expect(reqs.some((r) => r.path === '/agent/v1/core/config' && r.method === 'PUT')).toBe(false);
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

    test('S05.B6 Reveal Secrets emits node.config.reveal_secrets audit entry', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('workbench-diff-btn').click();
      await page.getByRole('dialog').getByRole('button', { name: 'Reveal Secrets' }).click();
      await expect(page.getByText('Secrets revealed for this session')).toBeVisible();

      const audit = await api.get<AuditListResponse>(`/api/v1/audit?target_kind=node&target_id=${node.id}`);
      expect(audit.items.some((entry) => entry.action.includes('reveal'))).toBe(true);
    });

    test('S05.B7 unsaved config edit triggers Discard unsaved core changes guard on Back navigation', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('xray-inbound-edit-primary').click();
      await selectRadixOption(
        page,
        page.getByTestId('xray-inbound-drawer-form').getByLabel('Client Transport'),
        'vision',
      );
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await page.getByTestId('core-edit-back-btn').click();

      await expect(page.getByRole('heading', { name: 'Discard unsaved core changes?' })).toBeVisible();
      await page.getByRole('button', { name: 'Keep Editing', exact: true }).click();
      await expect(page.getByText('Unsaved Draft')).toBeVisible();

      await page.getByTestId('core-edit-back-btn').click();
      await page.getByRole('button', { name: 'Discard & Leave' }).click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));
      await expect(page.getByTestId('core-runtime-card')).toBeVisible();
    });

    test('S05.B8 saving masked template/raw config is blocked until Reveal Secrets and preserves real secrets in DB', async ({
      page,
      api,
      harness,
    }) => {
      // 1. Xray node in template mode with real privateKey
      const xrayNode = await apiSeed.createNode(api, harness.agentAddr);
      const unmaskedXray = await api.get<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${xrayNode.id}/config?reveal_secrets=true`,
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
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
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
        '  server s1 127.0.0.1:18443',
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
      await page.goto(`${harness.baseURL}/nodes/${xrayNode.id}/core/edit`);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Secrets are masked', { exact: true })).toBeVisible();

      // Click Reveal Secrets -> unmasked template loads and Save & Apply preserves real secrets
      await page.getByRole('button', { name: 'Reveal Secrets' }).first().click();
      await expect(page.getByText('Secrets revealed for this session')).toBeVisible();
      await page.getByRole('button', { name: 'Dismiss notification' }).first().click();
      await expect(page.locator('#workbench-template-editor')).not.toHaveValue(/\[REDACTED\]/);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Configuration saved & applied')).toBeVisible();

      const afterXray = await api.get<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${xrayNode.id}/config?reveal_secrets=true`,
      );
      expect(afterXray.config_template).toBe(unmaskedXray.rendered_config);
      expect(afterXray.config_template).not.toContain('[REDACTED]');

      // Verify HAProxy raw mode also blocks masked [REDACTED] overwrite until Reveal Secrets
      await page.goto(`${harness.baseURL}/nodes/${haproxyNode.id}/core/edit`);
      await expect(page.locator('#workbench-template-editor')).toHaveValue('[REDACTED]');
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Secrets are masked', { exact: true }).first()).toBeVisible();

      await page.getByRole('button', { name: 'Reveal Secrets' }).first().click();
      await expect(page.getByText('Secrets revealed for this session')).toBeVisible();
      await page.getByRole('button', { name: 'Dismiss notification' }).first().click();
      await expect(page.locator('#workbench-template-editor')).toHaveValue(validHaproxyRaw);
      await page.getByRole('button', { name: 'Save & Apply' }).click();
      await expect(page.getByText('Configuration saved & applied').first()).toBeVisible();

      const afterHaproxy = await api.get<NodeConfigSnapshotDTO>(
        `/api/v1/nodes/${haproxyNode.id}/config?reveal_secrets=true`,
      );
      expect(afterHaproxy.config_template).toBe(validHaproxyRaw);
    });
  });

  test.describe.serial('S07 — Gateways SSRF, Malformed URI, Probe Fail & 409 Guard', () => {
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

    test('S07.B2 SSRF 400 rejects RFC 1918 and link-local 169.254.169.254 hosts', async ({ api }) => {
      for (const blockedHost of ['10.250.0.5', '172.28.240.5', '169.254.169.254']) {
        const res = await api.requestRaw('POST', '/api/v1/gateways', {
          name: uniqueSuffix('ssrf'),
          raw_config: `socks5://${blockedHost}:1080#blocked`,
        });
        expect(res.status).toBe(400);
      }
    });

    test('S07.B3 malformed proxy URI and incomplete WireGuard INI return 400', async ({ api }) => {
      const badUri = await api.requestRaw('POST', '/api/v1/gateways', {
        name: 'bad-uri',
        raw_config: 'not-a-valid-proxy-uri',
      });
      expect(badUri.status).toBe(400);

      const badWg = await api.requestRaw('POST', '/api/v1/gateways', {
        name: 'bad-wg',
        raw_config: '[Interface]\nAddress = 10.250.0.2/32\n',
      });
      expect(badWg.status).toBe(400);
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
      await expect(page.getByText('Probe defaults saved')).toBeVisible();

      await page.goto(`${harness.baseURL}/gateways`);
      const row = page.locator('tr', { hasText: gw.name });
      await row.getByRole('button', { name: 'Probe', exact: true }).click();

      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expect(page.getByText(`Probe Failed · ${gw.name}`)).toBeVisible();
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

      for (const badRaw of [
        'socks5://127.0.0.1:1080',
        'socks5://10.250.0.5:1080',
        'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?security=tls&allowInsecure=1',
        'not-a-valid-uri',
      ]) {
        const res = await api.requestRaw('POST', '/api/v1/gateways/probe', {
          raw_config: badRaw,
          node_id: node.id,
        });
        expect(res.status).toBe(400);
      }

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
    });
  });

  test.describe.serial('S13 — Providers Unbind-on-Delete, Validation, 409 Name & Step 2 Failure', () => {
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

    test('S13.B5 configured_keys never exposes raw credentials in API responses', async ({ api }) => {
      const secretToken = 'synthetic-do-not-leak-secret';
      const created = await apiSeed.createProvider(api, {
        name: uniqueSuffix('cf-redacted'),
        kind: 'cloudflare',
        config: {
          api_token: secretToken,
          zone_id: '00000000000000000000000000000003',
        },
      });
      expect(created.configured_keys).toEqual(['api_token', 'zone_id']);
      expect(JSON.stringify(created)).not.toContain(secretToken);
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

  test.describe.serial('S06b — Multi-Hop Transit, HAProxy Rules & wg0 Boundaries', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S06b.B1 minimum 1-hop limit disables Remove Hop 0 and rejects 0 hops on API', async ({
      page,
      api,
      harness,
    }) => {
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await expect(page.getByRole('button', { name: 'Remove Hop 0' })).toBeDisabled();

      const res = await api.requestRaw('POST', '/api/v1/chains', buildCreateChainPayload([]));
      expect(res.status).toBe(400);
    });

    test('S06b.B2 maximum 16-hop limit disables Add Hop at 16 hops', async ({ page, api, harness }) => {
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      const addHopBtn = page.getByRole('button', { name: 'Add Hop' });

      for (let i = 1; i < 16; i += 1) {
        await addHopBtn.click();
      }
      await expect(page.getByTestId('canvas-hop-node-15')).toBeVisible();
      await expect(addHopBtn).toBeDisabled();
    });

    test('S06b.B3 HAProxy cannot be final hop without downstream Xray/gateway', async ({
      page,
      api,
      harness,
    }) => {
      const haproxyNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.locator('#chain-name-input').fill('invalid-haproxy-only');

      await expectRadixOptionState(page, page.locator('#hop-target-0'), String(haproxyNode.id), {
        disabled: true,
        text: 'HAProxy cannot be last hop',
      });
      await expect(page.getByRole('button', { name: 'Save & Apply' })).toBeDisabled();

      // Also verify graph validation when removing downstream Xray turns HAProxy into the final hop
      await page.getByRole('button', { name: 'Cancel' }).click();
      await page.getByRole('button', { name: 'Discard Changes' }).click();
      await expect(page).toHaveURL(/\/chains$/);

      const xrayNode = await apiSeed.createNode(api, harness.agentAddr);
      await page.reload();
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.locator('#chain-name-input').fill('invalid-haproxy-last');
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await selectRadixOption(page, page.locator('#hop-target-0'), String(haproxyNode.id));
      await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayNode.id));
      await expect(page.getByRole('button', { name: 'Save & Apply' })).toBeEnabled();

      await page.getByRole('button', { name: 'Remove Hop 1' }).click();
      await expect(page.getByTestId('canvas-hop-node-0').getByRole('alert')).toContainText(
        'HAProxy passthrough node cannot be the egress/last hop.',
      );
      await expectRadixOptionState(page, page.locator('#hop-target-0'), String(haproxyNode.id), {
        disabled: true,
      });
      await expect(page.getByRole('button', { name: 'Save & Apply' })).toBeDisabled();
    });

    test('S06b.B4 HAProxy cannot follow terminating Xray hop', async ({ page, api, harness }) => {
      const xrayNode = await apiSeed.createNode(api, harness.agentAddr);
      const haproxyNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayNode.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();

      await expectRadixOptionState(page, page.locator('#hop-target-1'), String(haproxyNode.id), {
        disabled: true,
      });
    });

    test('S06b.B5 HAProxy cannot precede a gateway hop', async ({ page, api, harness }) => {
      await apiSeed.createNode(api, harness.agentAddr);
      const haproxyNode = await api.post<NodeDTO>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const gw = await apiSeed.createGateway(api, 'socks');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await page.getByTestId('hop-kind-1-gateway').click();
      await selectRadixOption(page, page.locator('#hop-target-1'), String(gw.id));

      await expectRadixOptionState(page, page.locator('#hop-target-0'), String(haproxyNode.id), {
        disabled: true,
        text: 'HAProxy cannot precede gateway hop',
      });
    });

    test('S06b.B6 unique node and gateway IDs enforced across hops and egress', async ({
      page,
      api,
      harness,
    }) => {
      const xrayNode = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks');
      await apiSeed.createGateway(api, 'socks', { host: RFC_GATEWAY_IPS.secondary });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayNode.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();

      await expectRadixOptionState(page, page.locator('#hop-target-1'), String(xrayNode.id), {
        disabled: true,
        text: 'Already used at Hop 0',
      });

      await page.getByRole('group', { name: 'Egress Mode' }).getByRole('button', { name: 'Gateway' }).click();
      await selectRadixOption(page, page.locator('#chain-egress-gateway-select'), String(gw.id));
      await page.getByTestId('hop-kind-1-gateway').click();
      await expectRadixOptionState(page, page.locator('#hop-target-1'), String(gw.id), {
        disabled: true,
        text: 'Selected as chain egress gateway',
      });
    });

    test('S06b.B7 wg0 transit family is disabled immediately after a gateway hop', async ({
      page,
      api,
      harness,
    }) => {
      const xray1 = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'vless');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(xray1.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await page.getByTestId('hop-kind-1-gateway').click();
      await selectRadixOption(page, page.locator('#hop-target-1'), String(gw.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();

      await expectRadixOptionState(page, page.locator('#hop-transit-2'), 'wg0', { disabled: true });
    });
  });

  test.describe.serial('S08 — Users List, Username Validation & Accordion Boundaries', () => {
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

    test('S08.B2 reserved transit usernames (egress, transit-1, chain-a) rejected client-side and 400 API', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'New User' }).first().click();
      await page.locator('#user-username').fill('transit-relay');
      await page.getByRole('button', { name: 'Create User' }).click();

      await expect(page.getByText('Username is reserved for transit accounts')).toBeVisible();

      for (const reserved of ['egress', 'transit-1', 'chain-a']) {
        const res = await api.requestRaw('POST', '/api/v1/users', { username: reserved });
        expect(res.status).toBe(400);
      }
    });

    test('S08.B3 username 64-byte boundary and invalid character validation reject >64 bytes and spaces', async ({
      page,
      api,
      harness,
    }) => {
      const maxValid = 'u'.repeat(64);
      const validRes = await api.requestRaw('POST', '/api/v1/users', { username: maxValid });
      expect(validRes.status).toBe(201);

      const overLimit = 'u'.repeat(65);
      const overRes = await api.requestRaw('POST', '/api/v1/users', { username: overLimit });
      expect(overRes.status).toBe(400);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'New User' }).first().click();
      await page.locator('#user-username').fill(overLimit);
      await page.getByRole('button', { name: 'Create User' }).click();
      await expect(page.getByText('Username must be 1 to 64 characters')).toBeVisible();

      await page.locator('#user-username').fill('bad user!');
      await page.getByRole('button', { name: 'Create User' }).click();
      await expect(page.getByText('Username must not contain spaces or control characters')).toBeVisible();
    });

    test('S08.B4 empty username blocks submit without API call and unmatched search renders empty state', async ({
      page,
      api,
      harness,
    }) => {
      await apiSeed.createUser(api, { username: 'search-target-user' });
      await attachAuthenticatedSession(page, api);

      let createCalls = 0;
      page.on('request', (req) => {
        if (req.url().endsWith('/api/v1/users') && req.method() === 'POST') {
          createCalls += 1;
        }
      });

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'New User' }).first().click();
      await page.getByRole('button', { name: 'Create User' }).click();
      await expect(page.getByText('Username must be 1 to 64 characters')).toBeVisible();
      expect(createCalls).toBe(0);

      await page.getByRole('button', { name: 'Cancel', exact: true }).click();
      await page.getByLabel('Search users').fill('nonexistent-vpn-user-999');
      await expect(page.getByText('No users match current filters')).toBeVisible();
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

  test.describe.serial('S09 — User Detail, Profile Validation & Suspension Boundaries', () => {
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

    test('S09.B2 invalid or nonexistent user ID renders Invalid user ID / User not found without crash', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/abc`);
      await expect(page.getByRole('heading', { name: 'Invalid user ID' })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Back to Users' })).toBeVisible();

      await page.goto(`${harness.baseURL}/users/999999`);
      await expect(page.getByRole('heading', { name: 'User #999999 not found' })).toBeVisible();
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

    test('S09.B4 Edit Profile reserved/invalid username blocked client-side and 400 on PATCH API', async ({
      page,
      api,
      harness,
    }) => {
      const user = await apiSeed.createUser(api, { username: 'edit-valid-user' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${user.id}`);
      await page.getByRole('button', { name: 'Edit Profile' }).click();
      await page.locator('#user-username').fill('transit-test');
      await page.getByRole('button', { name: 'Save Changes' }).click();
      await expect(page.getByText('Username is reserved for transit accounts')).toBeVisible();

      const badPatch = await api.requestRaw('PATCH', `/api/v1/users/${user.id}`, {
        username: 'bad user!',
      });
      expect(badPatch.status).toBe(400);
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

  test.describe.serial('S10 — Subscriptions, Chain IDs, Tri-State null & Delivery Boundaries', () => {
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

    test('S10.B6 invalid chain_ids, invalid user_id, and missing subscription ID return 400/404', async ({
      api,
      harness,
    }) => {
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);

      const badUser = await api.requestRaw('POST', '/api/v1/subscriptions', {
        user_id: 0,
        name: 'bad-user-sub',
      });
      expect(badUser.status).toBe(400);

      for (const badChainIds of [[-1], [seeded.chain.id, seeded.chain.id], [999999]]) {
        const res = await api.requestRaw('POST', '/api/v1/subscriptions', {
          user_id: seeded.user.id,
          name: uniqueSuffix('bad-chains'),
          chain_ids: badChainIds,
        });
        expect(res.status).toBe(400);
      }

      const missingSub = await api.requestRaw('GET', '/api/v1/subscriptions/999999');
      expect(missingSub.status).toBe(404);
    });

    test('S10.B7 clearing Traffic Limit (GiB) requires explicit 0 or positive number instead of submitting Unlimited', async ({
      page,
      api,
      harness,
    }) => {
      const user = await apiSeed.createUser(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await page.getByRole('button', { name: 'New Subscription' }).first().click();
      await selectRadixOption(page, page.locator('#sub-user-id'), String(user.id));
      await page.locator('#sub-name').fill('cleared-limit-check');
      await page.locator('#sub-traffic-limit').fill('');
      await page.getByRole('button', { name: 'Create Subscription' }).click();

      await expect(page.getByText('Enter 0 for unlimited or a positive GiB limit.')).toBeVisible();
      const subsAfterInvalid = await api.get<SubscriptionListResponse>(
        `/api/v1/subscriptions?user_id=${user.id}`,
      );
      expect(subsAfterInvalid.items).toHaveLength(0);

      await page.getByRole('button', { name: 'Unlimited', exact: true }).click();
      await page.getByRole('button', { name: 'Create Subscription' }).click();
      await expect(page.getByText('Subscription created')).toBeVisible();

      const subsAfterUnlimited = await api.get<SubscriptionListResponse>(
        `/api/v1/subscriptions?user_id=${user.id}`,
      );
      expect(subsAfterUnlimited.items).toHaveLength(1);
      expect(subsAfterUnlimited.items[0]?.traffic_limit_bytes).toBe(0);
    });
  });

  test.describe.serial('S11 — Alerts Built-In Rules 409, Mute 30d Cap & Webhook 401/404/503', () => {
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

    test('S11.B2 built-in rule Edit modal locks metric and operator fields', async ({
      page,
      api,
      harness,
    }) => {
      const rules = await api.get<AlertRuleListResponse>('/api/v1/alerts/rules');
      const builtin = mustItem(
        rules.items.filter((r) => r.is_builtin),
        0,
        'built-in alert rule',
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=rules`);
      await page
        .locator('tr', { hasText: builtin.name })
        .first()
        .getByRole('button', { name: 'Edit', exact: true })
        .click();
      await expect(page.locator('#rule-metric')).toBeDisabled();
      await expect(page.locator('#rule-operator')).toBeDisabled();
    });

    test('S11.B3 custom mute > 30d (2,592,000s) is rejected client-side and 400 on API', async ({
      page,
      api,
      harness,
    }) => {
      const rules = await api.get<AlertRuleListResponse>('/api/v1/alerts/rules');
      const firstRule = mustItem(rules.items, 0, 'first alert rule');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=mutes`);
      await page.getByRole('button', { name: 'Create Mute', exact: true }).first().click();
      await selectRadixOption(page, page.locator('#mute-rule-id'), String(firstRule.id));
      await page.getByRole('radio', { name: 'Custom' }).click();
      await page.locator('#mute-duration-sec').fill('2592001');
      await page.getByRole('dialog').getByRole('button', { name: 'Create Mute', exact: true }).click();

      await expect(page.getByText(/2,592,000 seconds \(30 days\)/)).toBeVisible();

      const apiRes = await api.requestRaw('POST', '/api/v1/alerts/mutes', {
        rule_id: firstRule.id,
        preset: 'custom',
        duration_sec: 2_592_001,
      });
      expect(apiRes.status).toBe(400);
    });

    test('S11.B4 mute without rule or node target is rejected client-side and 400 on API', async ({
      page,
      api,
      harness,
    }) => {
      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/alerts?tab=mutes`);
      await page.getByRole('button', { name: 'Create Mute', exact: true }).first().click();
      await page.getByRole('dialog').getByRole('button', { name: 'Create Mute', exact: true }).click();

      await expect(
        page.getByText('Select at least one target: an alert rule, a node, or both.'),
      ).toBeVisible();

      const res = await api.requestRaw('POST', '/api/v1/alerts/mutes', { preset: '1h' });
      expect(res.status).toBe(400);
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

    test('S12.B3 missing target or invalid IPv4 is rejected in ChangeNodeIPDrawer and 400 on API', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}?tab=ip`);
      await page.getByRole('button', { name: 'Change IP', exact: true }).click();
      await page.getByRole('button', { name: 'Create Rotation Plan' }).click();

      await expect(page.getByText('Specify at least one new IPv4 or IPv6 address.')).toBeVisible();

      await page.locator('#change-ip-new-ipv4').fill('999.999.1.1');
      await page.getByRole('button', { name: 'Create Rotation Plan' }).click();
      await expect(page.getByText('Enter a valid IPv4 address.')).toBeVisible();
    });

    test('S12.B4 mutually exclusive new_ipv4 and allocate_ipv4 returns 400 bad_request', async ({
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const res = await api.requestRaw('POST', '/api/v1/ip/rotations/plan', {
        node_id: node.id,
        new_ipv4: RFC_ROTATION_TARGETS.newIpv4,
        allocate_ipv4: true,
      });
      expect(res.status).toBe(400);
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

  test.describe.serial('S14 — Audit limit+1 Pagination, Invalid Params & Meta Redaction', () => {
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

    test('S14.B3 negative offset and limit=0 return 400 bad_request', async ({ api }) => {
      const negOffset = await api.requestRaw('GET', '/api/v1/audit?offset=-1');
      expect(negOffset.status).toBe(400);

      const zeroLimit = await api.requestRaw('GET', '/api/v1/audit?limit=0');
      expect(zeroLimit.status).toBe(400);
    });

    test('S14.B4 limit > 500 clamps cleanly without error', async ({ api }) => {
      const res = await api.get<AuditListResponse>('/api/v1/audit?limit=999&offset=0');
      expect(Array.isArray(res.items)).toBe(true);
    });

    test('S14.B5 Audit meta drawer after node.create and reveal_secrets never leaks raw keys', async ({
      page,
      api,
      harness,
    }) => {
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await api.get(`/api/v1/nodes/${node.id}/config?reveal_secrets=true`);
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
    test('S15.B1 wrong current password in Update Password returns 400 without logging user out', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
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

    test('S15.B2 short (<12 chars) and mismatched new passwords blocked client-side and 400 weak_password via API', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/account`);
      await page.locator('#account-current-password').fill(isolated.adminCredentials.password);
      await page.locator('#account-new-password').fill('short');
      await page.locator('#account-confirm-password').fill('mismatch');
      await page.getByRole('button', { name: 'Update Password' }).click();

      await expect(page.getByText('Passwords do not match.')).toBeVisible();

      const weakRes = await api.requestRaw('POST', '/api/v1/auth/change-password', {
        current_password: isolated.adminCredentials.password,
        new_password: 'short',
      });
      expect(weakRes.status).toBe(400);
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
      const secretText = (
        await page
          .locator('code')
          .filter({ hasText: /^[A-Z2-7]{16,}$/ })
          .first()
          .innerText()
      ).trim();
      const badCode = generateTotpCode(secretText) === '000000' ? '111111' : '000000';

      const totpSection = page.locator('section[aria-labelledby="totp-security-heading"]');
      await page.locator('#totp-enable-code').fill(badCode);
      const firstEnablePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/enable') && res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Enable 2FA' }).click();
      const firstEnableRes = await firstEnablePromise;
      expect(firstEnableRes.status()).toBe(400);
      await expect(totpSection.getByRole('alert')).toContainText('invalid verification code');

      // Exhaust remaining 8 slots of DefaultRateLimitMax (10): 1 login + 1 UI + 8 API = 10
      for (let i = 0; i < 8; i += 1) {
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
      const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
      await api.post('/api/v1/auth/totp/enable', {
        code: generateTotpCode(setup.secret, Date.now() - 30_000),
      });

      await page.goto(`${isolated.baseURL}/login`);
      await loginViaUI(
        page,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
        setup.secret,
        isolated.baseURL,
        Date.now(),
      );

      await page.goto(`${isolated.baseURL}/account`);
      await page.getByRole('button', { name: 'Disable 2FA' }).click();
      const dialog = page.getByRole('alertdialog');
      await page.locator('#disable-totp-password').fill('WrongDisablePass!2026');
      await page.locator('#disable-totp-code').fill('000000');
      const firstDisablePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/totp/disable') && res.request().method() === 'POST',
      );
      await dialog.getByRole('button', { name: 'Disable 2FA' }).click();
      const firstDisableRes = await firstDisablePromise;
      expect(firstDisableRes.status()).toBe(400);
      await expect(dialog.getByRole('alert')).toContainText('invalid current password');

      // Exhaust remaining 5 slots of DefaultRateLimitMax (10): 1 login + 1 enable + 2 loginViaUI + 1 UI + 5 API = 10
      for (let i = 0; i < 5; i += 1) {
        const res = await api.requestRaw('POST', '/api/v1/auth/totp/disable', {
          password: 'WrongDisablePass!2026',
          code: '000000',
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

    test('S15.B5 wrong TOTP on password change returns 400 invalid_totp, duplicate setup returns 409, and invalid session ID returns 400/404', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
      await api.post('/api/v1/auth/totp/enable', {
        code: generateTotpCode(setup.secret, Date.now() - 30_000),
      });

      const dupSetup = await api.requestRaw('POST', '/api/v1/auth/totp/setup', {});
      expect(dupSetup.status).toBe(409);

      const badSess = await api.requestRaw('DELETE', '/api/v1/auth/sessions/abc');
      expect(badSess.status).toBe(400);
      const missingSess = await api.requestRaw('DELETE', '/api/v1/auth/sessions/999999');
      expect(missingSess.status).toBe(404);

      await page.goto(`${isolated.baseURL}/login`);
      await loginViaUI(
        page,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
        setup.secret,
        isolated.baseURL,
        Date.now(),
      );

      const badCode = generateTotpCode(setup.secret) === '000000' ? '111111' : '000000';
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

  test.describe.serial('S16 — Admin Accounts & Step-Up Boundaries', () => {
    test('S16.B1 self-delete and last-admin delete buttons are disabled and API returns 409', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      const me = await api.get<{ admin: AdminDTO }>('/api/v1/auth/me');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings/admins`);
      await expect(page.getByRole('button', { name: `Delete admin ${me.admin.username}` })).toBeDisabled();

      const selfDel = await api.requestRaw('DELETE', `/api/v1/admins/${me.admin.id}`);
      expect(selfDel.status).toBe(409);
    });

    test('S16.B2 step-up password reset with wrong acting current_password returns 400 without logging out', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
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

    test('S16.B3 duplicate admin username returns 409 and mismatched confirmation blocked client-side', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings/admins`);
      await page.getByRole('button', { name: 'Add Admin' }).first().click();
      await page.locator('#create-admin-username').fill(isolated.adminCredentials.username);
      await page.locator('#create-admin-password').fill('ValidAdminPass!2026');
      await page.locator('#create-admin-confirm-password').fill('MismatchAdminPass!2026');
      await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
      await expect(page.getByText('Passwords do not match.')).toBeVisible();

      await page.locator('#create-admin-confirm-password').fill('ValidAdminPass!2026');
      await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
      await expect(page.getByText(/conflict|already exists/i).first()).toBeVisible();
    });

    test('S16.B4 step-up password reset with wrong acting totp_code returns 400 invalid_totp when 2FA is enabled', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      const setup = await api.post<TOTPSetupResponse>('/api/v1/auth/totp/setup');
      await api.post('/api/v1/auth/totp/enable', {
        code: generateTotpCode(setup.secret, Date.now() - 30_000),
      });
      const second = buildCreateAdminPayload({ username: 'ops-stepup-b4' });
      const createdSecond = await api.post<AdminDTO>('/api/v1/admins', second);

      await page.goto(`${isolated.baseURL}/login`);
      await loginViaUI(
        page,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
        setup.secret,
        isolated.baseURL,
        Date.now(),
      );

      const badCode = generateTotpCode(setup.secret) === '000000' ? '111111' : '000000';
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

    test('S16.B5 short (<12 byte) password and invalid admin username blocked client-side and 400/404 via API', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      const badUserApi = await api.requestRaw('POST', '/api/v1/admins', {
        username: 'a',
        password: 'ValidAdminPass!2026',
      });
      expect(badUserApi.status).toBe(400);

      const weakPassApi = await api.requestRaw('POST', '/api/v1/admins', {
        username: 'valid-ops-b5',
        password: 'short',
      });
      expect(weakPassApi.status).toBe(400);

      const missingDel = await api.requestRaw('DELETE', '/api/v1/admins/999999');
      expect(missingDel.status).toBe(404);

      await page.goto(`${isolated.baseURL}/settings/admins`);
      await page.getByRole('button', { name: 'Add Admin' }).first().click();
      await page.locator('#create-admin-username').fill('a');
      await page.locator('#create-admin-password').fill('short');
      await page.locator('#create-admin-confirm-password').fill('short');
      await page.getByRole('button', { name: 'Create Admin', exact: true }).click();

      await expect(page.getByText('Username must be between 2 and 64 characters.')).toBeVisible();
      await expect(page.getByText(/Password must be at least 12 bytes/)).toBeVisible();
    });
  });

  test.describe
    .serial('S17 — Sub-Page Iframe Sandbox XSS, >256 KiB Reject & Telegram/General Validation', () => {
    test('S17.B1 sub-page <iframe sandbox=""> isolates script tags across preview/save and rejects invalid Go template on save', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=sub-page`);
      await page.getByLabel('Enable Custom HTML Template').check();
      await page
        .locator('#subpage-custom-html')
        .fill('<html><body><script>window.top.__waygateXss = true;</script><h1>Safe</h1></body></html>');

      const previewPromise = page.waitForResponse(
        (res) =>
          res.url().endsWith('/api/v1/settings/subscription-page/preview') &&
          res.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Refresh Preview' }).click();
      const previewRes = await previewPromise;
      expect(previewRes.status()).toBe(200);

      const iframe = page.locator('iframe[title="Subscription landing page preview"]');
      expect(await iframe.getAttribute('sandbox')).toBe('');
      const xssAfterPreview = await page.evaluate(
        () => (window as unknown as { __waygateXss?: boolean }).__waygateXss,
      );
      expect(xssAfterPreview).toBeUndefined();

      const savePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/settings/subscription-page') && res.request().method() === 'PUT',
      );
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      const saveRes = await savePromise;
      expect(saveRes.status()).toBe(200);
      await expect(page.getByText('Subscription page saved')).toBeVisible();
      const xssAfterSave = await page.evaluate(
        () => (window as unknown as { __waygateXss?: boolean }).__waygateXss,
      );
      expect(xssAfterSave).toBeUndefined();

      await page.locator('#subpage-custom-html').fill('<html><body>{{.UndefinedField}}</body></html>');
      const invalidSavePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/settings/subscription-page') && res.request().method() === 'PUT',
      );
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      const invalidSaveRes = await invalidSavePromise;
      expect(invalidSaveRes.status()).toBe(400);
      await expect(page.getByRole('alert').first()).toBeVisible();
    });

    test('S17.B2 > 256 KiB custom template rejected in Subscription Page tab', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=sub-page`);
      await page.getByLabel('Enable Custom HTML Template').check();
      await page.locator('#subpage-custom-html').fill('a'.repeat(263_000));
      await page.getByRole('button', { name: 'Save Page Settings' }).click();

      await expect(page.getByText(/256 KiB|262,144/)).toBeVisible();
    });

    test('S17.B3 > 256 KiB template rejected in Core & Templates tab', async ({ page, startIsolated }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=core`);
      await page.locator('#core-clash-template').fill('y'.repeat(263_000));
      await page.getByRole('button', { name: 'Save Core Settings' }).click();

      await expect(page.getByText(/256 KiB|262,144|payload_too_large/i).first()).toBeVisible();
    });

    test('S17.B4 unsafe javascript: support_url and control characters rejected in sub-page settings', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=sub-page`);
      await page.locator('#subpage-support-url').fill('javascript:alert(1)');
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      await expect(page.locator('#subpage-support-url')).toHaveAttribute('aria-invalid', 'true');

      const ctrlRes = await api.requestRaw('PUT', '/api/v1/settings/subscription-page', {
        title: 'Bad\x07Title',
      });
      expect(ctrlRes.status).toBe(400);
    });

    test('S17.B5 unconfigured Telegram Send Test Notification surfaces 503/error and invalid chat ID rejected', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=telegram`);
      await page.locator('#telegram-chat-id-input').fill('not-a-chat-id');
      await page.getByRole('button', { name: 'Add Chat ID' }).click();
      await expect(page.getByRole('alert')).toBeVisible();

      await page.getByRole('button', { name: 'Send Test Notification' }).click();
      await expect(page.getByRole('alert').first()).toBeVisible();
    });

    test('S17.B6 invalid sub_base_url and out-of-range profile_update_hours rejected in General settings', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/settings?tab=general`);
      await page.locator('#general-sub-base-url').fill('not-a-valid-url');
      await page.locator('#general-profile-update-hours').fill('0');
      await page.getByRole('button', { name: 'Save General Settings' }).click();

      await expect(page.locator('#general-sub-base-url')).toHaveAttribute('aria-invalid', 'true');
      await expect(page.locator('#general-profile-update-hours')).toHaveAttribute('aria-invalid', 'true');
    });
  });
});
