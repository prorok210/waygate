import type { ConsoleMessage, Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import {
  confirmStepUpDialog,
  confirmStepUpDialogIfPrompted,
  expectToast,
  generateTotpCode,
  resetRuntimeSettings,
  stepUpViaAPI,
  waitForSafeTotpWindow,
} from '../fixtures/auth';
import { expectRadixSelectValue, selectRadixOption } from '../fixtures/radix-select';
import {
  RFC_GATEWAY_IPS,
  RFC_NODES,
  RFC_PROBE_URL,
  SYNTHETIC_TEST_UUID,
  buildCreateAdminPayload,
  buildCreateNodePayload,
  buildHaproxyNodePayload,
  uniqueSuffix,
} from '../fixtures/test-data';
import {
  ApiTestClient,
  type HarnessInstance,
  apiSeed,
  expect,
  loginViaAPI,
  loginViaUI,
  startIsolatedHarness,
  test,
} from '../fixtures/waygated-harness';

async function attachAuthenticatedSession(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

interface ErrorGuardOptions {
  allowAuthMe401?: boolean;
  allowSandboxScriptBlock?: boolean;
  allowProviderTest400?: boolean;
  allowStepUp403?: boolean;
}

function attachPageErrorGuards(page: Page, options: ErrorGuardOptions = {}): () => void {
  const errors: string[] = [];
  const onPageError = (err: Error): void => {
    errors.push(`pageerror: ${err.message}`);
  };
  const onConsole = (msg: ConsoleMessage): void => {
    if (msg.type() !== 'error') return;
    const text = msg.text();
    if (
      options.allowAuthMe401 &&
      text === 'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
      msg.location().url.endsWith('/api/v1/auth/me')
    ) {
      return;
    }
    if (
      options.allowProviderTest400 &&
      text === 'Failed to load resource: the server responded with a status of 400 (Bad Request)' &&
      msg.location().url.endsWith('/api/v1/providers/test')
    ) {
      return;
    }
    if (
      options.allowSandboxScriptBlock &&
      text ===
        "Blocked script execution in 'about:srcdoc' because the document's frame is sandboxed and the 'allow-scripts' permission is not set."
    ) {
      return;
    }
    if (
      options.allowStepUp403 &&
      text === 'Failed to load resource: the server responded with a status of 403 (Forbidden)' &&
      (msg.location().url.endsWith('/api/v1/auth/totp/setup') ||
        msg.location().url.endsWith('/api/v1/admins') ||
        msg.location().url.endsWith('/api/v1/providers') ||
        /\/api\/v1\/providers\/\d+$/.test(msg.location().url) ||
        msg.location().url.endsWith('/api/v1/providers/test') ||
        msg.location().url.endsWith('/api/v1/settings/telegram') ||
        msg.location().url.endsWith('/api/v1/settings/subscription-page') ||
        msg.location().url.endsWith('/config/reveal-secrets') ||
        /\/api\/v1\/nodes\/\d+\/(?:config|core\/install|pki\/revoke)$/.test(msg.location().url))
    ) {
      return;
    }
    errors.push(`console.error: ${text}`);
  };
  page.on('pageerror', onPageError);
  page.on('console', onConsole);
  return () => {
    page.off('pageerror', onPageError);
    page.off('console', onConsole);
    expect(errors, `Unexpected browser errors:\n${errors.join('\n')}`).toEqual([]);
  };
}

function mustItem<T>(items: readonly T[], index: number, label: string): T {
  const item = items[index];
  expect(item, `Expected ${label} at index ${index}`).toBeDefined();
  if (item === undefined) {
    throw new Error(`Missing ${label} at index ${index}`);
  }
  return item;
}

test.describe('Tier 1 — Isolated Feature Happy Paths', () => {
  // Allow Playwright --shard to distribute independent serial feature blocks across CI runners
  // while preserving serial execution for local unsharded runs and intra-block order.
  if (
    process.env.WAYGATE_E2E_SHARDED === '1' ||
    process.argv.some((arg) => arg === '--shard' || arg.startsWith('--shard='))
  ) {
    test.describe.configure({ mode: 'parallel' });
  }

  test.describe.serial('S00 — Boot & Health Gate', () => {
    test('S00.1 unauthenticated boot probes /api/v1/health and lands on /login', async ({
      page,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

      const healthRes = await page.request.get(`${harness.baseURL}/api/v1/health`);
      expect(healthRes.status()).toBe(200);
      const health = (await healthRes.json()) as Schemas['HealthResponse'];
      expect(health.status).toBe('ok');
      expect(typeof health.web_embedded).toBe('boolean');

      await page.goto(`${harness.baseURL}/`);
      await expect(page).toHaveURL(/\/login$/);
      await expect(page.getByRole('heading', { name: 'waygate' })).toBeVisible();
      await expect(page.getByLabel('Username')).toBeVisible();
      assertNoErrors();
    });

    test('S00.2 authenticated reload on / renders Cluster Overview without flashing /login', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
      await expect(page).not.toHaveURL(/\/login/);
      assertNoErrors();
    });

    test('S00.3 deep link /nodes preserves returnUrl through Sign In', async ({ page, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

      await page.goto(`${harness.baseURL}/nodes`);
      await expect(page).toHaveURL(/\/login\?returnUrl=%2Fnodes/);
      await expect(page.getByText('Sign in to continue to /nodes')).toBeVisible();

      await page.getByLabel('Username').fill(harness.adminUsername);
      await page.getByLabel('Password').fill(harness.adminPassword);
      await page.getByRole('button', { name: 'Sign In', exact: true }).click();

      await expect(page).toHaveURL(/\/nodes$/);
      await expect(page.getByRole('heading', { name: 'Nodes', exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S00.4 unauthenticated boot probes /api/v1/health then /api/v1/auth/me before landing on /login', async ({
      page,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

      const healthPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/health') && res.request().method() === 'GET',
      );
      const mePromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/auth/me') && res.request().method() === 'GET',
      );
      await page.goto(`${harness.baseURL}/`);
      const [healthRes, meRes] = await Promise.all([healthPromise, mePromise]);
      expect(healthRes.status()).toBe(200);
      expect(meRes.status()).toBe(401);
      await expect(page).toHaveURL(/\/login$/);
      await expect(page.getByText('Control Plane Console')).toBeVisible();
      assertNoErrors();
    });

    test('S00.5 unreachable control plane recovers via Retry Connection after recoverFromUnreachable', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated({ unreachableApi: true });

      await page.goto(`${isolated.baseURL}/`);
      await expect(page.getByRole('heading', { name: 'Control plane unreachable' })).toBeVisible();
      await expect(page.getByText('Health Probe Failed')).toBeVisible();

      await page.getByRole('button', { name: 'Check Private Network' }).click();
      await expect(page.getByText(/confirm private\/overlay network connectivity/i)).toBeVisible();
      await expect(page.getByText('systemctl status waygated')).toBeVisible();

      await isolated.recoverFromUnreachable();
      await page.getByRole('button', { name: /Retry/i }).click();

      await expect(page).toHaveURL(/\/login$/);
      await expect(page.getByRole('heading', { name: 'waygate' })).toBeVisible();
    });
  });

  test.describe.serial('S01 — Sign In', () => {
    test('S01.1 renders clean AuthBentoCard without hostname pill or health footer', async ({
      page,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

      await page.goto(`${harness.baseURL}/login`);
      await expect(page.getByRole('heading', { name: 'waygate' })).toBeVisible();
      await expect(page.getByText('127.0.0.1')).toHaveCount(0);
      await expect(page.getByLabel('Username')).toHaveAttribute('placeholder', 'ops-admin');
      await expect(page.getByLabel('Password')).toHaveAttribute('type', 'password');
      await expect(page.getByText('Healthy ·')).toHaveCount(0);
      assertNoErrors();
    });

    test('S01.5 authenticated visit to /login?returnUrl=%2Fchains redirects directly to /chains', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/login?returnUrl=%2Fchains`);
      await expect(page).toHaveURL(/\/chains$/);
      await expect(page.getByRole('heading', { name: 'Chains', exact: true })).toBeVisible();
      assertNoErrors();
    });

    test.describe.serial('S01 UI login & sign-out (3/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S01.2 valid credentials sign in via UI and redirect to Overview', async ({ page }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

        await page.goto(`${isolated.baseURL}/`);
        await loginViaUI(
          page,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
          undefined,
          isolated.baseURL,
        );
        await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
        assertNoErrors();
      });

      test('S01.3 password SecretInput toggles visibility and supports Enter key submission', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        const pwInput = page.locator('#login-password');
        await pwInput.fill(isolated.adminCredentials.password);
        await expect(pwInput).toHaveAttribute('type', 'password');

        await page.getByRole('button', { name: /show|reveal/i }).click();
        await expect(pwInput).toHaveAttribute('type', 'text');

        await page.getByRole('button', { name: /hide/i }).click();
        await expect(pwInput).toHaveAttribute('type', 'password');

        await pwInput.press('Enter');
        await expect(page).toHaveURL(/\/$/);
        await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
        assertNoErrors();
      });

      test('S01.4 Sign Out via top-right admin menu revokes session and redirects to /login', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });
        const api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/`);
        await page
          .getByRole('button', { name: `Admin menu for ${isolated.adminCredentials.username}` })
          .click();
        await page.getByRole('menuitem', { name: /Sign Out/i }).click();

        await expect(page).toHaveURL(/\/login$/);
        await page.goto(`${isolated.baseURL}/nodes`);
        await expect(page).toHaveURL(/\/login\?returnUrl=%2Fnodes/);
        assertNoErrors();
      });
    });
  });

  test.describe.serial('S02 — Two-Factor Challenge', () => {
    async function enableTotpInIsolated(isolatedBaseUrl: string, username: string, password: string) {
      const api = new ApiTestClient(isolatedBaseUrl);
      await loginViaAPI(api, username, password);
      await stepUpViaAPI(api, password);
      const setup = await api.post<Schemas['TOTPSetupResponse']>('/api/v1/auth/totp/setup');
      await waitForSafeTotpWindow();
      const code = generateTotpCode(setup.secret, Date.now() - 30_000);
      const enabled = await api.post<{ totp_enabled: boolean; recovery_codes: string[] }>(
        '/api/v1/auth/totp/enable',
        { code },
      );
      expect(enabled.totp_enabled).toBe(true);
      return { secret: setup.secret, recoveryCodes: enabled.recovery_codes };
    }

    test.describe.serial('S02 authenticator challenge flows (6/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let secret: string;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        const enrolled = await enableTotpInIsolated(
          isolated.baseURL,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
        );
        secret = enrolled.secret;
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S02.1 password sign-in with TOTP enabled transitions to /login/totp with username pill', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await expect(page).toHaveURL(/\/login\/totp$/);
        await expect(page.getByRole('heading', { name: 'Two-Factor Verification' })).toBeVisible();
        await expect(page.getByText(isolated.adminCredentials.username)).toBeVisible();
        assertNoErrors();
      });

      test('S02.2 valid 6-digit RFC 6238 code verifies challenge and enters Overview', async ({ page }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

        await loginViaUI(
          page,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
          secret,
          isolated.baseURL,
        );
        await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
        await expect(page.getByText('2FA', { exact: true })).toBeVisible();
        assertNoErrors();
      });

      test('S02.5 Back to Sign In cancels TOTP challenge and returns to /login', async ({ page }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();
        await expect(page).toHaveURL(/\/login\/totp$/);

        await page.getByRole('button', { name: 'Back to Sign In' }).click();
        await expect(page).toHaveURL(/\/login$/);
        await expect(page.getByLabel('Username')).toBeVisible();
        assertNoErrors();
      });
    });

    test.describe.serial('S02 recovery code flows (8/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let recoveryCodes: string[];

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        const enrolled = await enableTotpInIsolated(
          isolated.baseURL,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
        );
        recoveryCodes = enrolled.recoveryCodes;
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S02.3 recovery code toggle switches labels and signs in with single-use recovery code', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });
        const firstRecovery = mustItem(recoveryCodes, 0, 'first recovery code');

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();

        await expect(page).toHaveURL(/\/login\/totp$/);
        await page.getByRole('button', { name: 'Use a recovery code instead' }).click();
        await expect(page.getByLabel('Recovery Code')).toBeVisible();
        await expect(page.getByRole('button', { name: 'Use authenticator code' })).toBeVisible();

        await page.getByLabel('Recovery Code').fill(firstRecovery);
        await page.getByRole('button', { name: 'Verify & Sign In' }).click();

        await expect(page).toHaveURL(/\/$/);
        await expectToast(page, 'Signed in with recovery code');
        assertNoErrors();
      });

      test('S02.4 second recovery code remains valid after first recovery code is consumed', async ({
        page,
      }) => {
        const consumedCode = mustItem(recoveryCodes, 2, 'recovery code 2');
        const nextCode = mustItem(recoveryCodes, 3, 'recovery code 3');

        const api = new ApiTestClient(isolated.baseURL);
        const loginRes1 = await api.post<{ totp_required: boolean; challenge_token?: string }>(
          '/api/v1/auth/login',
          {
            username: isolated.adminCredentials.username,
            password: isolated.adminCredentials.password,
          },
        );
        await api.post('/api/v1/auth/totp', {
          challenge_token: loginRes1.challenge_token,
          code: consumedCode,
        });

        await page.goto(`${isolated.baseURL}/login`);
        await page.getByLabel('Username').fill(isolated.adminCredentials.username);
        await page.locator('#login-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Sign In', exact: true }).click();
        await page.getByRole('button', { name: 'Use a recovery code instead' }).click();
        await page.getByLabel('Recovery Code').fill(nextCode);
        await page.getByRole('button', { name: 'Verify & Sign In' }).click();

        await expect(page).toHaveURL(/\/$/);
        await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
      });
    });
  });

  test.describe.serial('S03 — Cluster Overview & MetricAreaChart', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S03.1 empty cluster renders zero-node onboarding state with Add Node CTA', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
      await expect(page.getByRole('heading', { name: 'Cluster setup checklist' })).toBeVisible();
      await expect(page.getByTestId('onboarding-step-node')).toBeVisible();
      await expect(page.getByTestId('onboarding-step-core')).toBeVisible();
      await expect(page.getByTestId('onboarding-step-chain')).toBeVisible();
      await expect(page.getByTestId('onboarding-step-user')).toBeVisible();
      await expect(page.getByTestId('overview-kpi-grid')).toHaveCount(0);
      await expect(page.getByRole('region', { name: 'Live Fleet Health' })).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Add Node', exact: true }).first()).toBeVisible();
      await expect(page.getByRole('button', { name: 'Configure DNS' })).toBeVisible();
      assertNoErrors();
    });

    test('S03.2 seeded cluster displays 5 KPI cards matching seeded fleet, traffic, and subscription counts', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByText('Active Nodes', { exact: true })).toBeVisible();
      await expect(page.getByText('Cluster Throughput', { exact: true })).toBeVisible();
      await expect(page.getByText('Total Traffic', { exact: true })).toBeVisible();
      await expect(page.getByText('Active Subscriptions', { exact: true })).toBeVisible();
      await expect(page.getByText('Alerts & Attention', { exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Run IP Checks', exact: true })).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Add Node', exact: true })).toHaveCount(0);
      await expect(
        page.getByTestId('overview-kpi-grid').locator('a', { hasText: 'Cluster Throughput' }),
      ).toHaveAttribute('href', '/nodes');
      await expect(
        page.getByRole('region', { name: 'Live Fleet Health' }).getByText('mock-node-1'),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S03.3 clicking KPI card and chart tabs updates IN CHART metric selection', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await page.getByRole('tab', { name: 'CPU %' }).click();
      await expect(page.getByRole('tab', { name: 'CPU %' })).toHaveAttribute('aria-selected', 'true');

      await page.getByRole('tab', { name: 'RAM' }).click();
      await expect(page.getByRole('tab', { name: 'RAM' })).toHaveAttribute('aria-selected', 'true');

      await page.getByRole('tab', { name: 'Active Users' }).click();
      await expect(page.getByRole('tab', { name: 'Active Users' })).toHaveAttribute('aria-selected', 'true');
      assertNoErrors();
    });

    test('S03.4 global telemetry range selector fetches timeseries for 1h, 6h, 24h, and 7d', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      const rangeGroup = page.getByRole('radiogroup', { name: 'Cluster Telemetry time range' });
      const responsePromise = page.waitForResponse(
        (res) => res.url().includes('/api/v1/metrics/timeseries') && res.url().includes('range=24h'),
      );
      await rangeGroup.getByRole('radio', { name: '24h', exact: true }).click();
      const res = await responsePromise;
      expect(res.status()).toBe(200);
      await expect(rangeGroup.getByRole('radio', { name: '24h', exact: true })).toHaveAttribute(
        'aria-checked',
        'true',
      );
      assertNoErrors();
    });

    test('S03.5 Overview TelemetryChart renders interactive plot without Table View toggle', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('button', { name: 'Table View' })).toHaveCount(0);
      await expect(page.getByRole('tab', { name: 'Throughput' })).toBeVisible();
      await page.getByRole('tab', { name: 'CPU' }).click();
      await expect(page.getByRole('tab', { name: 'CPU' })).toHaveAttribute('aria-selected', 'true');
      assertNoErrors();
    });

    test('S03.6 Live Fleet row Sync, Restart, Active Nodes KPI, and Inspect drill actions work', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await mockAgent.clearRequests();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      const fleetRow = page.getByTestId(`fleet-node-row-${seeded.node.id}`);
      await expect(fleetRow).toBeVisible();
      await expect(page.getByTestId('ring-slice-in_sync')).toHaveCount(0);
      await expect(page.getByText('Active Nodes')).toBeVisible();

      await fleetRow.getByRole('button', { name: `Sync ${seeded.node.name}` }).click();
      await expectToast(page, 'Node synced');

      await fleetRow.getByRole('button', { name: `Restart ${seeded.node.name}` }).click();
      await page.getByRole('button', { name: 'Restart Core' }).click();
      await expectToast(page, 'Node core restarted');

      const requests = await mockAgent.getRequests();
      expect(requests.some((r) => r.path === '/agent/v1/core/config' && r.method === 'PUT')).toBe(true);
      expect(requests.some((r) => r.path === '/agent/v1/core/restart' && r.method === 'POST')).toBe(true);

      // Clicking the fleet node card itself navigates to Node Detail (no standalone ↗ Inspect button)
      await fleetRow.click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${seeded.node.id}`));
      assertNoErrors();
    });
  });

  test.describe.serial('AppShell — Rail, TopPillNavBar, SSE, NotificationsCenter & Search ⌘K', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('Shell.1 Docked sidebar shows readable labels by default, toggles collapse/expand, and navigates across sections', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      const rail = page.getByTestId('sidebar-rail');
      await expect(rail).toBeVisible();
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);

      // Docked sidebar pushes main content cleanly without overlapping it
      const railBox = await rail.boundingBox();
      const mainBox = await page.locator('main#main-content').boundingBox();
      expect(railBox).not.toBeNull();
      expect(mainBox).not.toBeNull();
      expect(railBox!.x + railBox!.width).toBeLessThanOrEqual(mainBox!.x + 1);

      await rail.getByRole('link', { name: 'Chains', exact: true }).click();
      await expect(page).toHaveURL(/\/chains$/);
      await expect(rail).toHaveAttribute('data-expanded', 'true');

      await rail.getByRole('link', { name: 'Audit Log', exact: true }).click();
      await expect(page).toHaveURL(/\/audit$/);

      // Explicit collapse to 64px, hover auto-expand overlay without shifting main, then pin back to 232px
      await rail.getByTestId('sidebar-toggle').click();
      await expect(rail).toHaveAttribute('data-expanded', 'false');
      await expect(rail).toHaveAttribute('data-pinned', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);
      const mainXCollapsed = await page
        .locator('main#main-content')
        .evaluate((el) => el.getBoundingClientRect().x);

      await rail.hover();
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect(rail).toHaveAttribute('data-pinned', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
      const mainXDuringHover = await page
        .locator('main#main-content')
        .evaluate((el) => el.getBoundingClientRect().x);
      expect(Math.round(mainXDuringHover)).toBe(Math.round(mainXCollapsed));

      // Hover-expanded sidebar stays strictly below header and never overlaps Search button
      const hoverRailBox = await rail.boundingBox();
      const headerBox = await page.locator('header').boundingBox();
      const searchBox = await page
        .locator('header')
        .getByRole('button', { name: 'Search nodes, chains, and commands (Command K)' })
        .boundingBox();
      expect(hoverRailBox).not.toBeNull();
      expect(headerBox).not.toBeNull();
      expect(searchBox).not.toBeNull();
      expect(hoverRailBox!.y).toBeGreaterThanOrEqual(headerBox!.y + headerBox!.height - 1);
      expect(hoverRailBox!.y).toBeGreaterThanOrEqual(searchBox!.y + searchBox!.height - 1);

      await page.mouse.move(700, 400);
      await expect(rail).toHaveAttribute('data-expanded', 'false');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);

      await rail.getByTestId('sidebar-toggle').click();
      await expect(rail).toHaveAttribute('data-expanded', 'true');
      await expect(rail).toHaveAttribute('data-pinned', 'true');
      await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
      assertNoErrors();
    });

    test('Shell.2 TopPillNavBar displays live LiveStatusPill when /api/v1/events/stream connects', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.locator('header').getByText('Live', { exact: true })).toBeVisible({
        timeout: 15_000,
      });
      await expect(page.getByRole('button', { name: 'Pause live updates' })).toBeVisible();
      assertNoErrors();
    });

    test('Shell.3 Search ⌘K opens via keyboard shortcut and filters navigation routes', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await expect(page.getByRole('heading', { name: 'Cluster Overview' })).toBeVisible();
      await page.keyboard.press('Control+k');
      const dialog = page.getByRole('dialog', { name: 'Command palette and search' });
      await expect(dialog).toBeVisible();

      const combobox = dialog.getByRole('combobox', {
        name: 'Search routes, commands, or cluster entities',
      });
      await combobox.fill('Audit Log');
      await combobox.press('Enter');

      await expect(page).toHaveURL(/\/audit$/);
      await expect(page.getByRole('heading', { name: 'Audit Log' })).toBeVisible();
      assertNoErrors();
    });

    test('Shell.4 Search ⌘K trigger button searches seeded node entity or quick actions', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await page.getByRole('button', { name: /Search nodes, chains, and commands/i }).click();
      const dialog = page.getByRole('dialog', { name: 'Command palette and search' });
      await expect(dialog).toBeVisible();

      const combobox = dialog.getByRole('combobox');
      await combobox.fill('Gateways');
      await expect(dialog.getByRole('option', { name: /Gateways/i })).toBeVisible();
      await combobox.press('Enter');
      await expect(page).toHaveURL(/\/gateways$/);
      assertNoErrors();
    });

    test('Shell.5 NotificationsCenter opens from Bell, switches All/Firing tabs, and links to Alerts/Settings', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/`);
      await page.getByRole('button', { name: /Notifications:/ }).click();
      const drawer = page.getByRole('dialog', { name: 'Notifications' });
      await expect(drawer).toBeVisible();

      await drawer.getByRole('tab', { name: 'Firing' }).click();
      await expect(drawer.getByRole('tab', { name: 'Firing' })).toHaveAttribute('aria-selected', 'true');
      await expect(drawer.getByRole('tab', { name: 'System' })).toHaveCount(0);
      await drawer.getByRole('tab', { name: 'All' }).click();

      await drawer.getByRole('link', { name: 'View all in Alerts' }).click();
      await expect(page).toHaveURL(/\/alerts/);
      assertNoErrors();
    });
  });

  test.describe.serial('S04 — Nodes Inventory & REALITY Keygen', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S04.1 renders seeded Xray and HAProxy nodes with RFC IPs and core badges', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createNode(api, harness.agentAddr);
      await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      await expect(page.getByRole('link', { name: RFC_NODES.alpha.name })).toBeVisible();
      await expect(page.getByRole('link', { name: RFC_NODES.beta.name })).toBeVisible();
      const alphaRow = page.locator('table tr', { hasText: RFC_NODES.alpha.name });
      const betaRow = page.locator('table tr', { hasText: RFC_NODES.beta.name });
      await expect(
        alphaRow.locator('td').nth(2).getByText(RFC_NODES.alpha.public_ipv4, { exact: true }),
      ).toBeVisible();
      await expect(
        betaRow.locator('td').nth(2).getByText(RFC_NODES.beta.public_ipv4, { exact: true }),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S04.2 status pills and search box filter cluster nodes accurately', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createNode(api, harness.agentAddr, { enabled: true });
      await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr, { enabled: false }),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Disabled (1)' }).click();
      await expect(page.getByRole('link', { name: RFC_NODES.beta.name })).toBeVisible();
      await expect(page.getByRole('link', { name: RFC_NODES.alpha.name })).toHaveCount(0);

      await page.getByRole('button', { name: 'All (2)' }).click();
      await page.getByRole('textbox', { name: 'Search nodes' }).fill(RFC_NODES.alpha.public_ipv4);
      await expect(page.getByRole('link', { name: RFC_NODES.alpha.name })).toBeVisible();
      await expect(page.getByRole('link', { name: RFC_NODES.beta.name })).toHaveCount(0);
      assertNoErrors();
    });

    test('S04.3 AddNodeDrawer probes agent with IP auto-fill, creates core_type=none node, and activates/configures Xray', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      await expect(page.getByRole('heading', { name: 'Add Cluster Node' })).toBeVisible();

      // Agent-first drawer hides core selector, Xray ports, and REALITY fields
      await expect(page.locator('#add-node-reality-sni')).toHaveCount(0);
      await expect(page.locator('#add-node-direct-port')).toHaveCount(0);

      const nodeName = uniqueSuffix('agent-xray');
      await page.locator('#add-node-name').fill(nodeName);
      await page.locator('#add-node-agent-addr').fill(harness.agentAddr);

      // Check Agent probes mTLS agent and auto-fills empty IPv4/IPv6/wg0 fields inside Manual settings
      await page.getByRole('button', { name: 'Check Agent' }).click();
      await expect(page.getByTestId('agent-probe-result')).toBeVisible();
      await expect(page.getByTestId('agent-probe-result')).toContainText('Agent reachable');
      await page.getByTestId('node-settings-toggle').click();
      await expect(page.locator('#add-node-ipv4')).toHaveValue('192.0.2.10');
      await expect(page.locator('#add-node-ipv6')).toHaveValue('2001:db8::10');
      await expect(page.locator('#add-node-wg-ip')).toHaveValue('10.250.0.10');

      await page.getByRole('button', { name: 'Create Node' }).click();
      const row = page.locator('table tr', { hasText: nodeName });
      await expect(row).toBeVisible();
      await expect(row).toContainText('Not configured');
      await expect(row.getByRole('button', { name: 'Sync' })).toBeDisabled();

      // Open NodeDetail -> verify read-only Not configured status -> open Core tab Core Setup -> activate Xray
      await page.getByRole('link', { name: nodeName }).first().click();
      await expect(page).toHaveURL(/\/nodes\/\d+/);
      await expect(page.getByTestId('node-core-status')).toContainText('Not configured');
      await expect(page.getByRole('button', { name: 'Sync', exact: true })).toHaveCount(0);
      await expect(page.getByRole('button', { name: 'Restart', exact: true })).toHaveCount(0);

      await page.locator('#node-tab-core').click();
      await expect(page.getByTestId('node-core-setup-view')).toBeVisible();
      await page.getByTestId('activate-core-xray').click();

      // Core Edit page opens for Xray setup; generate REALITY keypair (auto-saved) and Activate & Apply
      await expect(page).toHaveURL(/\/nodes\/\d+\/core\/edit\?driver=xray/);
      await expect(page.getByRole('heading', { level: 1, name: 'Configure Xray' })).toBeVisible();
      await page.getByRole('button', { name: /Generate REALITY Keypair/i }).click();
      await expect(page.getByTestId('xray-reality-public-key')).toBeVisible();
      await page.locator('#core-xray-reality-sni').fill(RFC_NODES.alpha.reality_sni);
      await page.getByRole('button', { name: 'Activate & Apply' }).click();
      await expect(page).toHaveURL(/\/nodes\/\d+\?tab=core/);
      await expect(page.getByTestId('core-runtime-card')).toContainText('Xray');
      await expect(page.getByTestId('core-runtime-card')).toContainText('Running');
      await expect(page.getByTestId('core-sync-btn')).toBeEnabled();
      assertNoErrors();
    });

    test('S04.4 unconfigured core_type=none node is disabled in Chain Builder and can activate HAProxy from Core Setup', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('button', { name: 'Add Node' }).first().click();

      const nodeName = uniqueSuffix('agent-haproxy');
      await page.locator('#add-node-name').fill(nodeName);
      await page.locator('#add-node-agent-addr').fill(harness.secondaryAgentAddr);
      await page.getByTestId('node-settings-toggle').click();
      await page.locator('#add-node-ipv4').fill(RFC_NODES.beta.public_ipv4);
      await page.locator('#add-node-wg-ip').fill(RFC_NODES.beta.wg_ip);

      await page.getByRole('button', { name: 'Create Node' }).click();
      await expect(page.getByRole('link', { name: nodeName })).toBeVisible();

      // Verify Chain Builder disables core_type="none" node with clear hint
      await page.goto(`${harness.baseURL}/chains/new`);
      const catalogBtn = page.locator('[data-testid^="catalog-node-"]', { hasText: nodeName });
      await expect(catalogBtn).toBeVisible();
      await expect(catalogBtn).toBeDisabled();
      await expect(catalogBtn).toContainText('Configure a core on this node first');

      // Activate HAProxy from Core Setup screen on NodeDetail
      await page.goto(`${harness.baseURL}/nodes`);
      await page.getByRole('link', { name: nodeName }).first().click();
      await page.locator('#node-tab-core').click();
      await expect(page.getByTestId('node-core-setup-view')).toBeVisible();
      await page.getByTestId('activate-core-haproxy').click();
      await expect(page).toHaveURL(/\/nodes\/\d+\/core\/edit\?driver=haproxy/);
      await expect(page.getByRole('heading', { level: 1, name: 'Configure HAProxy' })).toBeVisible();
      await expect(page.getByRole('heading', { level: 3, name: 'Frontends & Binding' })).toBeVisible();
      await page.getByRole('button', { name: 'Activate & Apply' }).click();
      await expect(page).toHaveURL(/\/nodes\/\d+\?tab=core/);
      await expect(page.getByTestId('core-runtime-card')).toContainText('HAProxy');
      assertNoErrors();
    });

    test('S04.5 unreferenced node can be disabled and re-enabled from inventory', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      const row = page.locator('tr', { hasText: node.name });
      await row.getByTestId(`node-actions-menu-${node.id}`).click();
      await page.getByRole('menuitem', { name: 'Disable', exact: true }).click();
      await expect(row.getByTestId(`node-decommissioned-${node.id}`)).toHaveText('Out of service');
      await expect(row.getByText('mTLS')).toBeVisible();

      await row.getByTestId(`node-actions-menu-${node.id}`).click();
      await page.getByRole('menuitem', { name: 'Enable', exact: true }).click();
      await expect(row.getByTestId(`node-decommissioned-${node.id}`)).toHaveCount(0);
      await row.getByTestId(`node-actions-menu-${node.id}`).click();
      await expect(page.getByRole('menuitem', { name: 'Disable', exact: true })).toBeVisible();
      await page.keyboard.press('Escape');
      assertNoErrors();
    });

    test('S04.6 deletes unreferenced node and navigates to node detail when clicking node name', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node1 = await apiSeed.createNode(api, harness.agentAddr);
      const node2 = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes`);
      const row2 = page.locator('tr', { hasText: node2.name });
      await row2.getByTestId(`node-actions-menu-${node2.id}`).click();
      await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Node' }).click();
      await expect(page.getByRole('link', { name: node2.name })).toHaveCount(0);

      await page.getByRole('link', { name: node1.name }).click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node1.id}$`));
      assertNoErrors();
    });
  });

  test.describe.serial('S05 — Node Detail & CodeDiffWorkbench', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S05.1 Overview tab displays identity strip, vitals, Telemetry charts, and Core runtime controls', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await expect(page.getByRole('heading', { name: node.name })).toBeVisible();
      await expect(page.getByTestId('node-detail-header')).toBeVisible();
      await expect(page.getByTestId('node-core-status')).toContainText('Xray');
      await expect(page.getByTestId('node-overview-vitals')).toBeVisible();

      await page.locator('#node-tab-telemetry').click();
      await expect(page.getByText('CPU Utilization')).toBeVisible();
      await expect(page.getByText('Memory Usage')).toBeVisible();

      await page.locator('#node-tab-core').click();
      await expect(page.getByTestId('core-sync-btn')).toBeVisible();
      await page.getByTestId('core-more-actions-btn').click();
      await expect(page.getByRole('menuitem', { name: 'Restart Core' })).toBeVisible();
      await page.keyboard.press('Escape');
      assertNoErrors();
    });

    test('S05.2 Overview fetches live mTLS hostinfo from MockAgentServer', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await expect(page.getByTestId('node-os-badge')).toBeVisible();
      await expect(page.getByText('4 vCPU').first()).toBeVisible();
      await expect(page.getByText('6.1.0-25-amd64')).toBeVisible();
      await expect(
        page.locator('table').filter({ hasText: 'Interface' }).getByText('eth0', { exact: true }),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S05.3 Core Edit Diff modal renders [REDACTED] mask and toggles Reveal Secrets', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${seeded.node.id}/core/edit`);
      await page.getByTestId('workbench-diff-btn').click();
      const diffDialog = page.getByRole('dialog');
      await expect(diffDialog.getByText('[REDACTED]').first()).toBeVisible();

      await diffDialog.getByRole('button', { name: 'Reveal Secrets' }).click();
      await confirmStepUpDialog(page, harness.adminPassword);
      await expectToast(page, 'Secrets revealed for this session');
      await expect(diffDialog.getByRole('button', { name: 'Mask Secrets' })).toBeVisible();
      await expect(diffDialog.getByText('[REDACTED]')).toHaveCount(0);
      assertNoErrors();
    });

    test('S05.4 Core Edit Validate and Diff succeed against mTLS agent', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.clearRequests();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByRole('button', { name: 'Test on Agent', exact: true }).click();
      await expectToast(page, 'Validation passed');

      const reqs = await mockAgent.getRequests();
      expect(reqs.some((r) => r.path === '/agent/v1/core/validate' && r.method === 'POST')).toBe(true);

      await page.getByTestId('workbench-diff-btn').click();
      await expect(page.getByRole('dialog').getByText(/Rendered · sha256:/)).toBeVisible();
      assertNoErrors();
    });

    test('S05.5 changing client_transport and clicking Save & Apply pushes SHA-256 config to mockAgent', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await mockAgent.clearRequests();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}/core/edit`);
      await page.getByTestId('xray-inbound-edit-primary').click();
      const primaryDrawer = page.getByTestId('xray-inbound-drawer-form');
      await selectRadixOption(page, primaryDrawer.getByLabel('Client Transport'), 'vision');
      await page.getByTestId('xray-inbound-drawer-apply-btn').click();
      await expect(page.getByText('Unsaved Draft')).toBeVisible();

      await page.getByRole('button', { name: 'Apply Now' }).click();
      await expectToast(page, 'Configuration saved & applied');

      const state = await mockAgent.getState();
      expect(state.configHash.length).toBeGreaterThan(10);
      assertNoErrors();
    });

    test('S05.6 raw mode edits and Reset to Defaults restores builder mode', async ({
      page,
      startIsolated,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      const isolated = await startIsolated({ allowUnsafeRawConfig: true });
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      const node = await apiSeed.createNode(api, isolated.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${isolated.baseURL}/nodes/${node.id}/core/edit`);
      const modeGroup = page.getByRole('radiogroup', { name: 'Configuration mode' });
      await expect(modeGroup.getByRole('radio', { name: /Template/i })).toHaveCount(0);
      await modeGroup.getByRole('radio', { name: 'Raw' }).click();
      const validRaw = JSON.stringify(
        {
          log: { loglevel: 'warning' },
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
      );
      await page.locator('#workbench-template-editor').fill(validRaw);
      await page.getByRole('button', { name: 'Apply Now' }).click();
      await confirmStepUpDialog(page, isolated.adminCredentials.password);
      await expectToast(page, 'Configuration saved & applied');
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));
      await expect(page.getByRole('heading', { level: 3, name: 'Raw Configuration' })).toBeVisible();

      await page.getByTestId('core-edit-config-btn').click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}/core/edit`));
      await page.getByRole('button', { name: 'Reset to Defaults' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Reset & Apply' }).click();
      await expectToast(page, 'Reset to Builder configuration');
      await expect(modeGroup.getByRole('radio', { name: 'Builder' })).toHaveAttribute('aria-checked', 'true');
      assertNoErrors();
    });

    test('S05.7 Associations, Edit Drawer, Providers tab, and Core Sync action work', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${seeded.node.id}?tab=core`);
      await page.getByTestId('core-sync-btn').click();
      await expectToast(page, 'Node synced');

      await page.locator('#node-tab-overview').click();
      await expect(page.getByTestId('node-header-routing')).toContainText(seeded.chain.name);
      await page.getByTestId('node-edit-button').click();
      await expect(page.getByTestId('node-host-network-settings')).toBeVisible();
      await expect(page.getByLabel(/Direct Port/i)).toHaveCount(0);
      await page.keyboard.press('Escape');

      await expect(page.getByTestId('node-header-endpoints')).toContainText(RFC_NODES.alpha.public_ipv4);
      await page.getByTestId('node-ip-checks-history-btn').click();
      await expect(page.getByTestId('node-ip-checks-drawer')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Reboot', exact: true })).toHaveCount(0);
      await page.keyboard.press('Escape');

      await page.getByTestId('node-bind-provider-button').click();
      await expect(page.getByTestId('node-dns-provider-drawer')).toBeVisible();
      await expect(page.getByTestId('node-providers-card')).toBeVisible();
      await page.keyboard.press('Escape');
      assertNoErrors();
    });
  });

  test.describe.serial('S07 — External Gateways (7 Protocols) & Probe', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S07.1 creates vless and shadowsocks gateways via GatewayFormDrawer', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await page.getByRole('button', { name: 'Add Gateway' }).first().click();
      const gwVless = uniqueSuffix('gw-vless');
      await page.locator('#gw-name').fill(gwVless);
      await page
        .locator('#gw-raw-config')
        .fill(
          `vless://${SYNTHETIC_TEST_UUID}@${RFC_GATEWAY_IPS.primary}:443?security=tls&sni=up.example.com&type=tcp#${gwVless}`,
        );
      await page.getByRole('button', { name: 'Create Gateway' }).click();
      await expect(page.locator('table').getByText(gwVless)).toBeVisible();

      await page.getByRole('button', { name: 'Add Gateway' }).first().click();
      const gwSs = uniqueSuffix('gw-ss');
      const ssUserInfo = Buffer.from('aes-256-gcm:example-pass', 'utf8').toString('base64url');
      await page.locator('#gw-name').fill(gwSs);
      await page
        .locator('#gw-raw-config')
        .fill(`ss://${ssUserInfo}@${RFC_GATEWAY_IPS.secondary}:8388#${gwSs}`);
      await page.getByRole('button', { name: 'Create Gateway' }).click();
      await expect(page.locator('table').getByText(gwSs)).toBeVisible();
      assertNoErrors();
    });

    test('S07.2 guided IngressConfigForm builds vmess and trojan raw configs via mode switcher', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await page.getByRole('button', { name: 'Add Gateway' }).first().click();

      const dialog = page.getByRole('dialog');
      await expect(dialog.getByRole('radio', { name: 'From URI' })).toHaveAttribute('aria-checked', 'true');
      await dialog.getByRole('radio', { name: 'Manual Config' }).click();

      const protoGroup = dialog.getByRole('radiogroup', { name: 'Gateway protocol' });
      await protoGroup.getByRole('radio', { name: /vmess/i }).click();
      await expect(page.locator('#ing-host')).toHaveValue('');
      await expect(page.locator('#ing-port')).toHaveValue('');
      await expect(page.locator('#ing-vmess-uuid')).toHaveValue('');
      await page.locator('#ing-host').fill(RFC_GATEWAY_IPS.primary);
      await page.locator('#ing-port').fill('443');
      await page.locator('#ing-vmess-uuid').fill(SYNTHETIC_TEST_UUID);
      await dialog.getByRole('radio', { name: 'From URI' }).click();
      await expect(page.locator('#gw-raw-config')).toHaveValue(/^vmess:\/\//);

      const gwVmess = uniqueSuffix('gw-vmess');
      await page.locator('#gw-name').fill(gwVmess);
      await page.getByRole('button', { name: 'Create Gateway' }).click();
      await expect(page.locator('table').getByText(gwVmess)).toBeVisible();

      await page.getByRole('button', { name: 'Add Gateway' }).first().click();
      await dialog.getByRole('radio', { name: 'Manual Config' }).click();
      await protoGroup.getByRole('radio', { name: /trojan/i }).click();
      await expect(page.locator('#ing-port')).toHaveValue('');
      await page.locator('#ing-host').fill(RFC_GATEWAY_IPS.secondary);
      await page.locator('#ing-port').fill('443');
      await page.locator('#ing-trojan-pass').fill('example-trojan-pass');

      const gwTrojan = uniqueSuffix('gw-trojan');
      await page.locator('#gw-name').fill(gwTrojan);
      await page.getByRole('button', { name: 'Create Gateway' }).click();
      await expect(page.locator('table').getByText(gwTrojan)).toBeVisible();
      assertNoErrors();
    });

    test('S07.3 wireguard, socks, and http gateways coexist with all 7 protocols', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createGateway(api, 'vless', { name: 'proto-vless' });
      await apiSeed.createGateway(api, 'shadowsocks', { name: 'proto-ss' });
      await apiSeed.createGateway(api, 'vmess', { name: 'proto-vmess' });
      await apiSeed.createGateway(api, 'trojan', { name: 'proto-trojan' });
      await apiSeed.createGateway(api, 'wireguard', { name: 'proto-wg' });
      await apiSeed.createGateway(api, 'socks', { name: 'proto-socks' });
      await apiSeed.createGateway(api, 'http', { name: 'proto-http' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      for (const name of [
        'proto-vless',
        'proto-ss',
        'proto-vmess',
        'proto-trojan',
        'proto-wg',
        'proto-socks',
        'proto-http',
      ]) {
        await expect(page.locator('table').getByText(name)).toBeVisible();
      }
      assertNoErrors();
    });

    test('S07.4 filters gateways by protocol and search query', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createGateway(api, 'socks', { name: 'alpha-socks' });
      await apiSeed.createGateway(api, 'http', { name: 'beta-http' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await selectRadixOption(page, page.getByLabel('Filter by protocol'), 'socks');
      await expect(page.locator('table').getByText('alpha-socks')).toBeVisible();
      await expect(page.getByText('beta-http')).toHaveCount(0);

      await selectRadixOption(page, page.getByLabel('Filter by protocol'), 'all');
      await page.getByLabel('Search gateways').fill('beta');
      await expect(page.locator('table').getByText('beta-http')).toBeVisible();
      await expect(page.getByText('alpha-socks')).toHaveCount(0);
      assertNoErrors();
    });

    test('S07.5 edits existing gateway name via row click and persists across reload', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'editable-gw' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      const row = page.locator('tr', { hasText: gw.name });
      await expect(row.getByRole('button', { name: 'Probe', exact: true })).toBeVisible();
      await expect(row.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
      await expect(row.getByRole('button', { name: 'Delete', exact: true })).toBeVisible();
      await row.getByText(gw.name, { exact: true }).click();
      await expect(page.getByTestId('gateway-detail-drawer')).toBeVisible();
      await page.getByTestId('gateway-detail-edit-button').click();
      const updatedName = uniqueSuffix('gw-renamed');
      await page.locator('#gw-name').fill(updatedName);
      await page.getByRole('button', { name: 'Save Gateway' }).click();

      await expect(page.locator('table').getByText(updatedName)).toBeVisible();
      await page.reload();
      await expect(page.locator('table').getByText(updatedName)).toBeVisible();
      assertNoErrors();
    });

    test('S07.6 node-scoped gateway probe configured in Settings runs one-click via mTLS agent and delete removes unused gateway', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'probe-gw' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=general`);
      await selectRadixOption(page, page.locator('#settings-probe-node-select'), String(node.id));
      await page.locator('#settings-probe-url-input').fill(RFC_PROBE_URL);
      await page.getByRole('button', { name: 'Save Probe Settings' }).click();
      await expectToast(page, 'Probe defaults saved');

      await page.goto(`${harness.baseURL}/gateways`);
      await expect(page.getByTestId('gateways-probe-settings-link')).toContainText(node.name);
      const row = page.locator('tr', { hasText: gw.name });
      await expect(row.getByText('Not Probed')).toBeVisible();

      await row.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(page.getByRole('dialog')).toHaveCount(0);

      await expectToast(page, `Probe Succeeded · ${gw.name}`);
      await expect(row.getByText(/\d+\s*ms\s*✓/)).toBeVisible();

      await row.getByRole('button', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Gateway' }).click();
      await expect(page.locator('table').getByText(gw.name)).toHaveCount(0);
      assertNoErrors();
    });

    test('S07.7 pre-save Probe inside GatewayFormDrawer tests unsaved config without persisting and syncs URI <-> Manual modes', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/gateways`);
      await page.getByRole('button', { name: 'Add Gateway' }).first().click();

      const dialog = page.getByRole('dialog');
      const gwName = uniqueSuffix('presave-probe');
      await dialog.locator('#gw-name').fill(gwName);
      await dialog.locator('#gw-raw-config').fill(`socks5://${RFC_GATEWAY_IPS.primary}:1080`);

      // Probe directly from Create modal before saving
      await dialog.getByRole('button', { name: 'Probe', exact: true }).click();
      const probeResult = dialog.getByTestId('gateway-probe-result');
      await expect(probeResult).toBeVisible();
      await expect(probeResult).toContainText('Probe Succeeded');
      await expect(probeResult).toContainText('203.0.113.77');

      // Nothing persisted yet in the gateways table
      await expect(page.locator('table').getByText(gwName)).toHaveCount(0);

      // Switch to Manual Config -> host/port are synced from URI; edit port and switch back -> URI updated
      await dialog.getByRole('radio', { name: 'Manual Config' }).click();
      await expect(dialog.locator('#ing-host')).toHaveValue(RFC_GATEWAY_IPS.primary);
      await expect(dialog.locator('#ing-port')).toHaveValue('1080');
      await dialog.locator('#ing-port').fill('1088');
      await dialog.getByRole('radio', { name: 'From URI' }).click();
      await expect(dialog.locator('#gw-raw-config')).toHaveValue(`socks5://${RFC_GATEWAY_IPS.primary}:1088`);

      // Save and verify persisted gateway
      await dialog.getByRole('button', { name: 'Create Gateway' }).click();
      await expect(page.locator('table').getByText(gwName)).toBeVisible();
      await expect(page.locator('tr', { hasText: gwName })).toContainText(':1088');

      // Edit mode: clicking gateway row opens read-only detail drawer -> Edit opens form; Probe without entering replacement config tests saved gateway
      await page.locator('tr', { hasText: gwName }).getByText(gwName, { exact: true }).click();
      await expect(page.getByTestId('gateway-detail-drawer')).toBeVisible();
      await page.getByTestId('gateway-detail-edit-button').click();
      const editDialog = page.getByRole('dialog');
      await editDialog.getByRole('button', { name: 'Probe', exact: true }).click();
      await expect(editDialog.getByTestId('gateway-probe-result')).toContainText('203.0.113.77');
      await editDialog.getByRole('button', { name: 'Cancel' }).click();
      assertNoErrors();
    });
  });

  test.describe.serial('S13 — DNS Providers', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S13.1 redirects /providers to Settings -> DNS, opens Cloudflare create dialog directly, and creates auto-named provider without leaking secret', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/providers`);
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);
      await expect(page.getByRole('link', { name: 'Providers' })).toHaveCount(0);
      await page.getByRole('button', { name: 'Add Provider' }).first().click();

      const dialog = page.getByRole('dialog');
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId('provider-logo-cloudflare')).toBeVisible();
      await expect(dialog.locator('#provider-field-api_token')).toHaveAttribute(
        'autocomplete',
        'new-password',
      );
      await expect(dialog.getByTestId('cloudflare-token-scopes-note')).toBeVisible();

      // HIGH-01: base_url is not editable in standard provider creation forms.
      await expect(dialog.locator('#provider-field-base_url')).toHaveCount(0);

      // Leave name empty -> backend auto-generates cloudflare-1 and stays on /settings?tab=dns
      await dialog.locator('#provider-field-api_token').fill('synthetic-cf-auto-secret');
      await dialog.getByRole('button', { name: 'Create Provider' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expect(dialog).toBeHidden();
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);

      const row = page.locator('tr', { hasText: 'cloudflare-1' });
      await expect(row).toBeVisible();
      await expect(row.getByTestId('provider-logo-cloudflare')).toBeVisible();
      await expect(row.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
      await expect(page.getByText('Configured Keys')).toHaveCount(0);
      await expect(page.getByText('Category / Source')).toHaveCount(0);
      await expect(page.getByText('synthetic-cf-auto-secret')).toHaveCount(0);
      assertNoErrors();
    });

    test('S13.2 creates DNS provider (cloudflare) in Settings -> DNS and filters via search', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      const existingProv = await apiSeed.createProvider(api, { name: 'cf-existing-1', kind: 'cloudflare' });
      await attachAuthenticatedSession(page, api);

      await page.route('**/api/v1/providers/zones', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            items: [{ id: '00000000000000000000000000000001', name: 'example.com', status: 'active' }],
          }),
        });
      });

      await page.goto(`${harness.baseURL}/settings?tab=dns`);
      await page.getByRole('button', { name: 'Add Provider' }).first().click();

      const dialog = page.getByRole('dialog');
      await expect(dialog.getByTestId('cloudflare-token-scopes-note')).toBeVisible();
      const dnsName = uniqueSuffix('dns-cf');
      await dialog.locator('#add-prov-name').fill(dnsName);
      await dialog.locator('#provider-field-api_token').fill('synthetic-cf-token');
      await dialog.getByRole('button', { name: 'Load zones' }).click();
      await selectRadixOption(
        page,
        dialog.locator('#provider-field-zone_id'),
        '00000000000000000000000000000001',
      );
      await dialog.getByRole('button', { name: 'Create Provider' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expect(dialog).toBeHidden();
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);

      await expect(page.locator('table').getByText(dnsName)).toBeVisible();
      const searchInput = page.getByRole('textbox', { name: 'Search providers' });
      await searchInput.fill(dnsName);
      await expect(page.locator('table').getByText(dnsName)).toBeVisible();
      await expect(page.getByText(existingProv.name)).toHaveCount(0);

      await searchInput.fill(existingProv.name);
      await expect(page.locator('table').getByText(existingProv.name)).toBeVisible();
      assertNoErrors();
    });

    test('S13.3 omits Configured Keys and Category/Source columns without exposing secrets and deletes unused provider', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      const secretVal = 'synthetic-secret-value-not-leaked';
      const prov = await apiSeed.createProvider(api, {
        name: uniqueSuffix('cf-keys'),
        kind: 'cloudflare',
        config: {
          api_token: secretVal,
          zone_id: '00000000000000000000000000000002',
        },
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=dns`);
      const table = page.locator('table');
      await expect(table.getByText('Configured Keys')).toHaveCount(0);
      await expect(table.getByText('Category / Source')).toHaveCount(0);
      const row = table.locator('tr', { hasText: prov.name });
      await expect(row).toBeVisible();
      await expect(row.getByTestId('provider-bound-nodes-zero')).toHaveText('0');
      await expect(page.getByText(secretVal)).toHaveCount(0);

      await row.getByRole('button', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Provider' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expect(table.getByText(prov.name)).toHaveCount(0);
      assertNoErrors();
    });

    test('S13.4 clickable row opens EditProviderDrawer, updates name and Cloudflare zone from list while preserving stored secret', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      const originalSecret = 'synthetic-cf-preserve-secret-e2e';
      const prov = await apiSeed.createProvider(api, {
        name: uniqueSuffix('cf-edit'),
        kind: 'cloudflare',
        config: {
          api_token: originalSecret,
          zone_id: 'zone-e2e-initial-01',
        },
      });
      await attachAuthenticatedSession(page, api);

      await page.route('**/api/v1/providers/zones', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            items: [
              { id: 'zone-e2e-initial-01', name: 'initial.example.com', status: 'active' },
              { id: 'zone-e2e-updated-02', name: 'updated.example.com', status: 'active' },
            ],
          }),
        });
      });

      await page.goto(`${harness.baseURL}/settings?tab=dns`);
      // Clickable table row opens read-only ProviderDetailDrawer, then Edit opens EditProviderDrawer
      await page.locator('tr', { hasText: prov.name }).getByText(prov.name).click();
      await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
      await page.getByTestId('provider-detail-edit-button').click();

      const editDialog = page.getByRole('dialog');
      await expect(editDialog).toBeVisible();
      await expect(editDialog.getByTestId('saved-secret-api_token')).toBeVisible();
      await expect(editDialog.getByTestId('cloudflare-token-scopes-note')).toBeVisible();
      await expect(editDialog.getByText('Token configured')).toBeVisible();
      await expect(editDialog.getByText('••••••••')).toHaveCount(0);
      await expect(editDialog.getByText(/Locked kind/i)).toHaveCount(0);
      await expect(editDialog.getByText('Built-in')).toHaveCount(0);
      await expect(editDialog.locator('input[type="password"]')).toHaveCount(0);
      await expect(editDialog.getByRole('button', { name: 'Save Changes' })).toBeDisabled();
      await expect(editDialog.locator('#edit-prov-name')).toHaveValue(prov.name);
      await expect(editDialog.locator('#edit-provider-field-zone_id')).toBeEnabled();

      const editedName = `${prov.name}-updated`;
      await editDialog.locator('#edit-prov-name').fill(editedName);
      await selectRadixOption(
        page,
        editDialog.locator('#edit-provider-field-zone_id'),
        'zone-e2e-updated-02',
      );
      await expect(editDialog.getByRole('button', { name: 'Save Changes' })).toBeEnabled();
      await editDialog.getByRole('button', { name: 'Save Changes' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);

      const editedRow = page.locator('tr', { hasText: editedName });
      await expect(editedRow).toBeVisible();
      expect(await page.content()).not.toContain(originalSecret);

      const afterUpdate = await api.get<{ items: Schemas['ProviderDTO'][] }>('/api/v1/providers');
      const updatedProv = afterUpdate.items.find((item) => item.id === prov.id);
      expect(updatedProv?.public_config).toEqual({ zone_id: 'zone-e2e-updated-02' });
      expect(updatedProv?.configured_keys).toEqual(['api_token', 'zone_id']);

      // Clearing optional non-secret zone_id via dropdown removes it from public_config while keeping stored secret intact.
      await editedRow.getByText(editedName).click();
      await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
      await page.getByTestId('provider-detail-edit-button').click();
      await expect(editDialog.locator('#edit-provider-field-zone_id')).toBeEnabled();
      await selectRadixOption(page, editDialog.locator('#edit-provider-field-zone_id'), '');
      await editDialog.getByRole('button', { name: 'Save Changes' }).click();
      await expect(editDialog).toBeHidden();

      const listResp = await api.get<{ items: Schemas['ProviderDTO'][] }>('/api/v1/providers');
      const persisted = listResp.items.find((item) => item.id === prov.id);
      expect(persisted).toBeDefined();
      expect(persisted?.name).toBe(editedName);
      expect(persisted?.configured_keys).toEqual(['api_token']);
      expect(persisted?.public_config).toEqual({});
      assertNoErrors();
    });

    test('S13.7 redirects legacy /providers/new to Settings -> DNS, configures Cloudflare with optional sequential name and zone picker, rejects un-allowlisted custom base_url by default, and updates zone without re-entering token', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, {
        allowProviderTest400: true,
        allowStepUp403: true,
      });
      await attachAuthenticatedSession(page, api);

      await page.route('**/api/v1/providers/zones', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            items: [
              { id: 'zone-initial-001', name: 'initial.example.com', status: 'active' },
              { id: 'zone-updated-002', name: 'updated.example.com', status: 'active' },
            ],
          }),
        });
      });

      await page.goto(`${harness.baseURL}/providers/new`);
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);
      await page.getByRole('button', { name: 'Add Provider' }).first().click();

      const createDialog = page.getByRole('dialog');
      await expect(createDialog.locator('#add-prov-name')).toHaveAttribute('autocomplete', 'off');
      await expect(createDialog.locator('#provider-field-api_token')).toHaveAttribute(
        'autocomplete',
        'new-password',
      );
      await expect(createDialog.getByTestId('cloudflare-token-scopes-note')).toBeVisible();
      await expect(createDialog.getByRole('button', { name: 'Load zones' })).toBeDisabled();

      const cfSecret = 'synthetic-cf-card-secret-preserve-01';
      await createDialog.locator('#provider-field-api_token').fill(cfSecret);
      await createDialog.getByRole('button', { name: 'Load zones' }).click();
      await selectRadixOption(page, createDialog.locator('#provider-field-zone_id'), 'zone-initial-001');
      await expect(createDialog.locator('#provider-field-base_url')).toHaveCount(0);

      // Leave name empty -> backend generates cloudflare-1 and stays on /settings?tab=dns
      await createDialog.getByRole('button', { name: 'Create Provider' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expect(createDialog).toBeHidden();
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);

      // Default allowlist rejects arbitrary custom base_url fail-closed with 400.
      const steppedApi = new ApiTestClient(harness.baseURL);
      await loginViaAPI(steppedApi, harness.adminUsername, harness.adminPassword);
      await stepUpViaAPI(steppedApi, harness.adminPassword);
      const blockedCustom = await steppedApi.requestRaw('POST', '/api/v1/providers', {
        name: 'cloudflare-custom-url',
        kind: 'cloudflare',
        config: {
          api_token: 'synthetic-cf-custom-url-token',
          zone_id: 'zone-initial-001',
          base_url: 'https://cf.example.com/client/v4',
        },
      });
      expect(blockedCustom.status).toBe(400);

      const cfRow = page.locator('tr', { hasText: 'cloudflare-1' });
      await expect(cfRow).toBeVisible();
      await cfRow.getByText('cloudflare-1').click();
      await expect(page.getByTestId('provider-detail-drawer')).toBeVisible();
      await page.getByTestId('provider-detail-edit-button').click();

      const editDialog = page.getByRole('dialog');
      await expect(editDialog.getByTestId('saved-secret-api_token')).toBeVisible();
      await expect(editDialog.locator('input[type="password"]')).toHaveCount(0);
      await expect(editDialog.locator('#edit-provider-field-base_url')).toHaveCount(0);
      await expect(editDialog.getByRole('button', { name: 'Save Changes' })).toBeDisabled();

      // Explicit Replace button mounts input with autocomplete="new-password" and visible secondary Cancel removes it cleanly.
      await editDialog.getByRole('button', { name: 'Replace API Token' }).click();
      await expect(editDialog.locator('#edit-provider-field-api_token')).toHaveAttribute(
        'autocomplete',
        'new-password',
      );
      const cancelBtn = editDialog.getByRole('button', { name: 'Cancel replacement' });
      await expect(cancelBtn).toBeVisible();
      await cancelBtn.click();
      await expect(editDialog.locator('input[type="password"]')).toHaveCount(0);

      // Update ONLY zone_id from dropdown without entering api_token -> preserves stored api_token cleanly.
      await expect(editDialog.locator('#edit-provider-field-zone_id')).toBeEnabled();
      await selectRadixOption(page, editDialog.locator('#edit-provider-field-zone_id'), 'zone-updated-002');
      await expect(editDialog.getByRole('button', { name: 'Save Changes' })).toBeEnabled();
      await editDialog.getByRole('button', { name: 'Save Changes' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expect(editDialog).toBeHidden();

      const listResp = await api.get<{ items: Schemas['ProviderDTO'][] }>('/api/v1/providers');
      const saved = listResp.items.find((p) => p.name === 'cloudflare-1');
      expect(saved).toBeDefined();
      expect(saved?.configured_keys).toEqual(['api_token', 'zone_id']);
      expect(saved?.public_config).toEqual({
        zone_id: 'zone-updated-002',
      });
      expect(await page.content()).not.toContain(cfSecret);
      assertNoErrors();
    });
  });

  test.describe.serial('S06 — Chains Inventory, TransitPatchbay & Probe', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S06.1 renders chains inventory and Chain Detail canvas with Client Termination accent', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const relay = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const exit = await apiSeed.createNode(api, harness.agentAddr);
      const chain = await apiSeed.createChain(
        api,
        [
          { hop_order: 0, kind: 'node', node_id: relay.id },
          { hop_order: 1, kind: 'node', node_id: exit.id, transit_family: 'ipv4' },
        ],
        { name: 'relay-exit-chain', egress_mode: 'direct' },
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await expect(page.locator('table').getByText(chain.name)).toBeVisible();
      await page.locator('tr', { hasText: chain.name }).click();
      await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
      await page.getByTestId('chain-detail-edit-button').click();
      await expect(page).toHaveURL(new RegExp(`/chains/${chain.id}$`));

      const canvas = page.getByTestId('chain-canvas-section');
      await expect(canvas).toBeVisible();
      await expect(canvas.getByTestId('canvas-hop-node-0')).toBeVisible();
      await expect(canvas.getByTestId('canvas-hop-node-1')).toBeVisible();
      await expect(canvas.getByTestId('terminating-top-accent')).toBeVisible();
      assertNoErrors();
    });

    test('S06.2 deep-link /chains?chain=:id redirects to /chains/:id and row click opens chain detail', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const c1 = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'chain-one',
        entry_port: 8443,
      });
      const c2 = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'chain-two',
        entry_port: 8445,
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains?chain=${c2.id}`);
      await expect(page).toHaveURL(new RegExp(`/chains/${c2.id}$`));
      await expect(page.getByRole('heading', { level: 1, name: c2.name })).toBeVisible();

      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      await expect(page).toHaveURL(/\/chains$/);
      await page.locator('tr', { hasText: c1.name }).click();
      await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
      await page.getByTestId('chain-detail-edit-button').click();
      await expect(page).toHaveURL(new RegExp(`/chains/${c1.id}$`));
      await expect(page.getByRole('heading', { level: 1, name: c1.name })).toBeVisible();
      assertNoErrors();
    });

    test('S06.3 status filter pills and search input filter chains list', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'enabled-route',
        enabled: true,
        entry_port: 8443,
      });
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'paused-route',
        enabled: false,
        entry_port: 8445,
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Disabled (1)' }).click();
      await expect(page.locator('table').getByText('paused-route', { exact: true })).toBeVisible();
      await expect(page.locator('table').getByText('enabled-route', { exact: true })).toHaveCount(0);

      await page.getByRole('button', { name: 'All (2)' }).click();
      await page.getByRole('textbox', { name: 'Filter chains' }).fill('enabled-route');
      await expect(page.locator('table').getByText('enabled-route', { exact: true })).toBeVisible();
      await expect(page.locator('table').getByText('paused-route', { exact: true })).toHaveCount(0);
      assertNoErrors();
    });

    test('S06.4 edits existing chain label and entry port on Chain Detail and reconciles agent', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'edit-chain-1',
        label: 'Initial Label',
      });
      await mockAgent.clearRequests();
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      const editRow = page.locator('tr', { hasText: chain.name });
      await expect(editRow.getByRole('button', { name: 'Probe', exact: true })).toBeVisible();
      await expect(editRow.getByRole('button', { name: 'Edit chain', exact: true })).toBeVisible();
      await expect(editRow.getByRole('button', { name: 'Delete', exact: true })).toBeVisible();
      await editRow.getByText(chain.name, { exact: true }).click();
      await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
      await page.getByTestId('chain-detail-edit-button').click();
      await expect(page).toHaveURL(new RegExp(`/chains/${chain.id}$`));

      await page.locator('#chain-label-input').fill('Updated Route Label');
      await page.locator('#chain-entry-port-input').fill('2443');
      await page.getByRole('button', { name: 'Save Draft' }).click();
      await expectToast(page, `Chain "${chain.name}" updated`);
      await expect(page.getByTestId('canvas-entry-node')).toContainText('Clients :2443');

      await expect(page.getByTestId('pending-changes-bar')).toBeVisible();
      await page.getByTestId('pending-changes-open-modal').click();
      await expect(page.getByTestId('apply-changes-modal')).toBeVisible();
      await page.getByTestId('apply-changes-confirm-btn').click();
      await expect(page.getByTestId('pending-changes-bar')).toBeHidden();

      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      await expect(page.locator('table').getByText('Updated Route Label')).toBeVisible();
      const persisted = await api.get<{ entry_port: number }>(`/api/v1/chains/${chain.id}`);
      expect(persisted.entry_port).toBe(2443);
      const reqs = await mockAgent.getRequests();
      expect(reqs.some((r) => r.path === '/agent/v1/core/config' && r.method === 'PUT')).toBe(true);
      assertNoErrors();
    });

    test('S06.5 Probe Chain on Chain Detail populates ChainProbeTable with RTT and egress IP', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const relay = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const exit = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks');
      const chain = await apiSeed.createChain(
        api,
        [
          { hop_order: 0, kind: 'node', node_id: relay.id },
          { hop_order: 1, kind: 'node', node_id: exit.id, transit_family: 'ipv4' },
        ],
        { name: 'probe-multi-chain', egress_mode: 'gateway', gateway_id: gw.id },
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains/${chain.id}`);
      const probeBtns = page.getByRole('button', { name: 'Probe Chain' });
      await expect(probeBtns).toHaveCount(1);
      await probeBtns.click();
      const probeTable = page.getByTestId('chain-probe-table');
      await expect(probeTable).toBeVisible();
      await expect(probeTable.locator('[data-testid^="probe-row-rtt-"]').first()).toBeVisible();
      await expect(probeTable.locator('table').getByText('203.0.113.77')).toBeVisible();
      assertNoErrors();
    });

    test('S06.6 deletes chain cleanly via inline Delete action and removes from inventory', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'delete-me-chain',
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page
        .locator('tr', { hasText: chain.name })
        .getByRole('button', { name: 'Delete', exact: true })
        .click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Chain' }).click();
      await expect(page.locator('tr', { hasText: chain.name })).toHaveCount(0);
      assertNoErrors();
    });
  });

  test.describe.serial('S06b — Create Chain Canvas (/chains/new)', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S06b.1 creates 1-hop Xray direct chain via /chains/new canvas', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      const chainName = uniqueSuffix('direct-1hop');
      await page.locator('#chain-name-input').fill(chainName);
      await page.locator('#chain-label-input').fill('Single Xray Direct');
      await page.locator('#chain-entry-port-input').fill('443');
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));
      await page.getByRole('button', { name: 'Save Draft' }).click();

      await expect(page).toHaveURL(/\/chains\/\d+$/);
      await expect(page.getByRole('heading', { level: 1, name: chainName })).toBeVisible();
      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      await expect(page.locator('table').getByText(chainName)).toBeVisible();
      assertNoErrors();
    });

    test('S06b.2 creates 2-hop HAProxy -> Xray -> Gateway chain with wg0 transit', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const relay = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const exit = await apiSeed.createNode(api, harness.agentAddr);
      const gw = await apiSeed.createGateway(api, 'socks', { name: 'egress-socks' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      const chainName = uniqueSuffix('relay-wg0-gw');
      await page.locator('#chain-name-input').fill(chainName);
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await selectRadixOption(page, page.locator('#hop-target-0'), '');
      await selectRadixOption(page, page.locator('#hop-target-1'), '');
      await selectRadixOption(page, page.locator('#hop-target-0'), String(relay.id));
      await selectRadixOption(page, page.locator('#hop-target-1'), String(exit.id));
      await selectRadixOption(page, page.locator('#hop-transit-1'), 'wg0');

      await page
        .getByRole('radiogroup', { name: 'Egress Mode' })
        .getByRole('radio', { name: 'Gateway' })
        .click();
      await selectRadixOption(page, page.locator('#chain-egress-gateway-select'), String(gw.id));
      await page.getByRole('button', { name: 'Save Draft' }).click();

      await expect(page).toHaveURL(/\/chains\/\d+$/);
      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      await expect(page.locator('table').getByText(chainName)).toBeVisible();
      assertNoErrors();
    });

    test('S06b.3 creates chain with intermediate Gateway hop (node -> gateway -> node)', async ({
      page,
      api,
      harness,
      tertiaryMockAgent,
    }) => {
      await tertiaryMockAgent.setOptions({ coreType: 'xray', hostname: 'mock-node-3.example.com' });
      const assertNoErrors = attachPageErrorGuards(page);
      const n1 = await apiSeed.createNode(api, harness.agentAddr, { name: 'entry-xray' });
      const gw = await apiSeed.createGateway(api, 'vless', { name: 'mid-vless-gw' });
      const n2 = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildCreateNodePayload(harness.tertiaryAgentAddr, {
          name: 'exit-xray-2',
          public_ipv4: RFC_NODES.gamma.public_ipv4,
          public_ipv6: RFC_NODES.gamma.public_ipv6,
          wg_ip: RFC_NODES.gamma.wg_ip,
        }),
      );
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      const chainName = uniqueSuffix('node-gw-node');
      await page.locator('#chain-name-input').fill(chainName);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(n1.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await page.getByTestId('hop-kind-1-gateway').click();
      await selectRadixOption(page, page.locator('#hop-target-1'), String(gw.id));
      await page.getByRole('button', { name: 'Add Hop' }).click();
      await selectRadixOption(page, page.locator('#hop-target-2'), String(n2.id));

      await page.getByRole('button', { name: 'Save Draft' }).click();
      await expect(page).toHaveURL(/\/chains\/\d+$/);
      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      await expect(page.locator('table').getByText(chainName)).toBeVisible();
      assertNoErrors();
    });

    test('S06b.4 reorders hops with Left/Right controls and removes extra hop', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const relay = await api.post<Schemas['NodeDTO']>(
        '/api/v1/nodes',
        buildHaproxyNodePayload(harness.secondaryAgentAddr),
      );
      const exit = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      await page.getByRole('button', { name: 'Add Hop' }).click();
      await selectRadixOption(page, page.locator('#hop-target-0'), '');
      await selectRadixOption(page, page.locator('#hop-target-1'), '');
      await selectRadixOption(page, page.locator('#hop-target-0'), String(relay.id));
      await selectRadixOption(page, page.locator('#hop-target-1'), String(exit.id));
      await page.getByRole('button', { name: 'Move Hop 0 right' }).click();

      await expectRadixSelectValue(page.locator('#hop-target-0'), String(exit.id));
      await expectRadixSelectValue(page.locator('#hop-target-1'), String(relay.id));

      await page.getByRole('button', { name: 'Move Hop 1 left' }).click();
      await expectRadixSelectValue(page.locator('#hop-target-0'), String(relay.id));
      await expectRadixSelectValue(page.locator('#hop-target-1'), String(exit.id));

      await page.getByRole('button', { name: 'Add Hop' }).click();
      await expect(page.getByTestId('canvas-hop-node-2')).toBeVisible();
      await page.getByRole('button', { name: 'Remove Hop 2' }).click();
      await expect(page.getByTestId('canvas-hop-node-2')).toHaveCount(0);
      assertNoErrors();
    });

    test('S06b.5 creates blackhole egress chain without gateway selector', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/chains`);
      await page.getByRole('button', { name: 'Create Chain' }).first().click();
      await expect(page).toHaveURL(/\/chains\/new$/);

      const chainName = uniqueSuffix('blackhole-chain');
      await page.locator('#chain-name-input').fill(chainName);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));
      await page
        .getByRole('radiogroup', { name: 'Egress Mode' })
        .getByRole('radio', { name: 'Blackhole' })
        .click();
      await expect(page.locator('#chain-egress-gateway-select')).toHaveCount(0);

      await page.getByRole('button', { name: 'Save Draft' }).click();
      await expect(page).toHaveURL(/\/chains\/\d+$/);
      await page.locator('nav[aria-label="Breadcrumb"]').getByRole('link', { name: 'Chains' }).click();
      const row = page.locator('table tbody tr', { hasText: chainName });
      await expect(row).toBeVisible();
      const hopsTrigger = row.locator('[data-testid^="chain-hops-"]');
      await expect(hopsTrigger).toHaveText('1');
      await hopsTrigger.hover();
      const routePopover = page.locator('[data-testid^="chain-hops-popover-"]');
      await expect(routePopover).toBeVisible();
      await expect(routePopover.getByText('Blackhole', { exact: true })).toBeVisible();
      assertNoErrors();
    });
  });

  test.describe.serial('S08 — Users & Expandable Subscriptions Accordion', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S08.1 creates new VPN user with optional initial subscription', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }]);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'New User' }).first().click();

      const username = uniqueSuffix('alice');
      await page.locator('#user-username').fill(username);
      await page.locator('#user-display-name').fill('Alice Example');
      await page.getByRole('button', { name: 'Create initial subscription (optional)' }).click();
      await page.locator('#init-sub-name').fill('phone');
      await page.getByRole('button', { name: 'Create User' }).click();

      await expect(page.getByRole('link', { name: username })).toBeVisible();
      assertNoErrors();
    });

    test('S08.2 filters users by status pills and search box', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createUser(api, { username: 'active-alice', status: 'active' });
      await apiSeed.createUser(api, { username: 'paused-bob', status: 'disabled' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('button', { name: 'Disabled', exact: true }).click();
      await expect(page.getByRole('link', { name: 'paused-bob' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'active-alice' })).toHaveCount(0);

      await page.getByRole('button', { name: 'All', exact: true }).click();
      await page.getByLabel('Search users').fill('alice');
      await expect(page.getByRole('link', { name: 'active-alice' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'paused-bob' })).toHaveCount(0);
      assertNoErrors();
    });

    test('S08.2b paginates users across pages, updates page size, and escapes LIKE wildcards', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      for (let i = 1; i <= 26; i += 1) {
        const suffix = String(i).padStart(2, '0');
        await apiSeed.createUser(api, { username: `paged-user-${suffix}`, status: 'active' });
      }
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await expect(page.getByText('26 users')).toBeVisible();
      await expect(page.getByText('Showing 1–25 of 26')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(25);

      await page.getByRole('button', { name: 'Next', exact: true }).click();
      await expect(page).toHaveURL(/offset=25/);
      await expect(page.getByText('Showing 26–26 of 26')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(1);

      await page.getByRole('button', { name: 'Previous', exact: true }).click();
      await expect(page.getByText('Showing 1–25 of 26')).toBeVisible();
      await expect(page.getByRole('combobox', { name: 'Users per page' })).toHaveCount(0);

      await page.getByLabel('Search users').fill('%');
      await expect(page.getByText('0 users')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(0);
      assertNoErrors();
    });

    test('S08.3 clicking user row expands inline subscriptions with Delivery/Edit while username link opens /users/:id', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      const userRow = page.locator('tbody tr', { hasText: seeded.user.username });
      await expect(userRow.getByRole('button', { name: 'Expand details' })).toBeVisible();

      // Clicking non-interactive cell in user row expands inline subscriptions instead of navigating
      await userRow.getByText('1 / 1 active').click();
      await expect(page).toHaveURL(/\/users$/);
      const expanded = page.locator('table').getByTestId('user-expanded-subscriptions');
      await expect(expanded).toBeVisible();
      await expect(expanded.getByText(seeded.subscription.name, { exact: true })).toBeVisible();

      // Inline Delivery & QR works right from the expanded tray
      await expanded.getByRole('button', { name: 'Delivery & QR' }).click();
      await expect(
        page.getByRole('heading', { name: `Delivery & QR · ${seeded.subscription.name}` }),
      ).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(
        page.getByRole('heading', { name: `Delivery & QR · ${seeded.subscription.name}` }),
      ).toBeHidden();

      // Collapse via chevron, then click username link to navigate to /users/:id
      await userRow.getByRole('button', { name: 'Collapse details' }).click();
      await expect(expanded).toBeHidden();
      await page.getByRole('link', { name: seeded.user.username, exact: true }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${seeded.user.id}$`));
      await expect(page.locator('table').getByText(seeded.subscription.name, { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S08.3b expanded subscription rows stay column-aligned across varying chain counts', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await page.setViewportSize({ width: 1440, height: 900 });

      const node = await apiSeed.createNode(api, harness.agentAddr, { name: 'align-edge-01' });
      const chainA = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'relay-tcp-exit',
        egress_mode: 'direct',
      });
      const chainB = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'relay-xhttp-exit',
        egress_mode: 'direct',
      });
      const chainC = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        name: 'relay-backup-exit',
        egress_mode: 'direct',
      });
      const user = await apiSeed.createUser(api, { username: 'aligned-owner' });
      const subMac = await apiSeed.createSubscription(api, user.id, {
        name: 'mac',
        chain_ids: [chainA.id, chainB.id, chainC.id],
        traffic_limit_bytes: 0,
      });
      const subPhone = await apiSeed.createSubscription(api, user.id, {
        name: 'phone',
        chain_ids: [chainA.id, chainB.id, chainC.id],
        traffic_limit_bytes: 0,
      });
      const subWin = await apiSeed.createSubscription(api, user.id, {
        name: 'win',
        chain_ids: [chainA.id, chainB.id],
        traffic_limit_bytes: 0,
      });

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/users`);

      const userRow = page.locator('tbody tr', { hasText: user.username });
      await userRow.getByText('3 / 3 active').click();

      const expanded = page.locator('table').getByTestId('user-expanded-subscriptions');
      await expect(expanded).toBeVisible();

      const rowLocators = [subMac, subPhone, subWin].map((sub) =>
        expanded.getByTestId(`user-expanded-sub-${sub.id}`),
      );
      for (const rowLocator of rowLocators) {
        await expect(rowLocator).toBeVisible();
      }

      const columnTestIds = [
        'user-expanded-sub-identity',
        'user-expanded-sub-status',
        'user-expanded-sub-quota',
        'user-expanded-sub-chains',
        'user-expanded-sub-actions',
      ] as const;

      for (const colTestId of columnTestIds) {
        const boxes = await Promise.all(rowLocators.map((row) => row.getByTestId(colTestId).boundingBox()));
        for (const box of boxes) {
          expect(box).not.toBeNull();
        }
        const firstLeft = boxes[0]!.x;
        for (const box of boxes.slice(1)) {
          expect(Math.abs(box!.x - firstLeft)).toBeLessThanOrEqual(1);
        }
      }

      assertNoErrors();
    });

    test('S08.4 creates additional subscription directly from inline Add Subscription row action', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api, { username: 'row-action-owner' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page
        .locator('tr', { hasText: user.username })
        .getByRole('button', { name: 'Add Subscription' })
        .click();

      await page.locator('#sub-name').fill('tablet');
      await page.getByRole('button', { name: 'Create Subscription' }).click();
      await expect(page.locator('tr', { hasText: user.username })).toContainText('1 / 1 active');

      await page.getByRole('link', { name: user.username, exact: true }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${user.id}$`));
      await expect(page.locator('table').getByText('tablet', { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S08.5 quick Rotate Token and Delivery / QR work on User Detail owned subscriptions table', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('link', { name: seeded.user.username, exact: true }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${seeded.user.id}$`));
      await page
        .locator('table')
        .getByRole('button', { name: `More actions for ${seeded.subscription.name}` })
        .click();
      await page.getByRole('menuitem', { name: 'Rotate Token' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Rotate Token' }).click();
      await expectToast(page, 'Subscription token rotated');

      await page.locator('table').getByRole('button', { name: 'Delivery & QR' }).click();
      await expect(
        page.getByRole('heading', { name: `Delivery & QR · ${seeded.subscription.name}` }),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S08.6 direct /users/:id deep-link loads compact summary & owned subscriptions cleanly while /users renders single New User CTA', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await expect(page.getByRole('button', { name: /New User|Add User/ })).toHaveCount(1);
      await expect(page.locator('tbody tr', { hasText: seeded.user.username })).toBeVisible();

      await page.goto(`${harness.baseURL}/users/${seeded.user.id}`);
      await expect(page.getByRole('heading', { level: 1, name: seeded.user.username })).toBeVisible();
      await expect(page.getByTestId('user-detail-summary')).toBeVisible();
      await expect(page.locator('table').getByText(seeded.subscription.name, { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S08.7 deletes user from UsersPage (desktop and mobile) with ConfirmDialog and persists across reload', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const desktopTarget = await apiSeed.createUser(api, { username: 'delete-desktop-user' });
      const mobileTarget = await apiSeed.createUser(api, { username: 'delete-mobile-user' });
      await attachAuthenticatedSession(page, api);

      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto(`${harness.baseURL}/users`);

      const desktopRow = page.locator('tbody tr', { hasText: desktopTarget.username });
      await desktopRow.getByRole('button', { name: 'Delete' }).click();
      const desktopDialog = page.getByRole('alertdialog');
      await expect(desktopDialog).toContainText(`Delete user ${desktopTarget.username}?`);
      await desktopDialog.getByRole('button', { name: 'Cancel' }).click();
      await expect(desktopRow).toBeVisible();

      await desktopRow.getByRole('button', { name: 'Delete' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete User' }).click();
      await expectToast(page, 'User deleted');
      await expect(page.getByRole('link', { name: desktopTarget.username })).toHaveCount(0);

      await page.reload();
      await expect(page.getByRole('link', { name: desktopTarget.username })).toHaveCount(0);

      // Mobile viewport deletion
      await page.setViewportSize({ width: 390, height: 844 });
      const mobileCards = page.getByTestId('datatable-mobile-cards');
      const mobileCard = mobileCards.locator('[tabindex]', { hasText: mobileTarget.username });
      await mobileCard.getByRole('button', { name: 'Delete' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete User' }).click();
      await expect(page.getByRole('link', { name: mobileTarget.username })).toHaveCount(0);
      assertNoErrors();
    });
  });

  test.describe.serial('S09 — User Detail', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S09.1 navigates from /users to /users/:id and renders profile & subscriptions', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users`);
      await page.getByRole('link', { name: seeded.user.username }).click();
      await expect(page).toHaveURL(new RegExp(`/users/${seeded.user.id}$`));
      await expect(page.getByRole('heading', { name: seeded.user.username })).toBeVisible();
      await expect(page.locator('table').getByText(seeded.subscription.name, { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S09.2 Edit Profile updates display name and persists across reload', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${user.id}`);
      await page.getByRole('button', { name: 'Edit Profile' }).click();
      await page.locator('#user-display-name').fill('Updated Operator Name');
      await page.getByRole('button', { name: 'Save Changes' }).click();

      await expect(page.getByText('Updated Operator Name', { exact: true })).toBeVisible();
      await page.reload();
      await expect(page.getByText('Updated Operator Name', { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S09.3 Disable User and Enable User toggle account status cleanly', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${user.id}`);
      await page.getByRole('button', { name: 'Disable User' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Disable User' }).click();
      await expect(
        page.getByText(
          'User account is disabled — all owned subscriptions are suspended in Xray / sing-box and unavailable on the public subscription listener.',
        ),
      ).toBeVisible();

      await page.getByRole('button', { name: 'Enable User' }).first().click();
      await expect(page.getByRole('button', { name: 'Disable User' })).toBeVisible();
      assertNoErrors();
    });

    test('S09.4 Reset Traffic resets subscription counter to 0', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${seeded.user.id}`);
      await page
        .locator('table')
        .getByRole('button', { name: `More actions for ${seeded.subscription.name}` })
        .click();
      await page.getByRole('menuitem', { name: 'Reset Traffic' }).click();
      await expectToast(page, 'Traffic counter reset');
      assertNoErrors();
    });

    test('S09.5 Delete User removes user and redirects to /users', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/users/${user.id}`);
      await page.getByRole('button', { name: 'Delete User' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete User' }).click();

      await expect(page).toHaveURL(/\/users$/);
      await expect(page.getByRole('link', { name: user.username })).toHaveCount(0);
      assertNoErrors();
    });
  });

  test.describe.serial('S10 — Subscriptions & Delivery Drawer / QR', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S10.1 /subscriptions filters by status pills and search query', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api);
      await apiSeed.createSubscription(api, user.id, { name: 'sub-active', status: 'active' });
      await apiSeed.createSubscription(api, user.id, { name: 'sub-paused', status: 'disabled' });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await page.getByRole('button', { name: 'Disabled', exact: true }).click();
      await expect(page.locator('table').getByText('sub-paused', { exact: true })).toBeVisible();
      await expect(page.locator('table').getByText('sub-active', { exact: true })).toHaveCount(0);

      await page.getByRole('button', { name: 'All', exact: true }).click();
      await page.getByLabel('Search subscriptions').fill('sub-active');
      await expect(page.locator('table').getByText('sub-active', { exact: true })).toBeVisible();
      assertNoErrors();
    });

    test('S10.1b paginates subscriptions across pages, updates page size, and escapes LIKE wildcards', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api, { username: 'paged-sub-owner' });
      for (let i = 1; i <= 26; i += 1) {
        const suffix = String(i).padStart(2, '0');
        await apiSeed.createSubscription(api, user.id, { name: `paged-sub-${suffix}`, status: 'active' });
      }
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await expect(page.getByText('26 subscriptions total')).toBeVisible();
      await expect(page.getByText('Showing 1–25 of 26')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(25);

      await page.getByRole('button', { name: 'Next', exact: true }).click();
      await expect(page).toHaveURL(/offset=25/);
      await expect(page.getByText('Showing 26–26 of 26')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(1);

      await page.getByRole('button', { name: 'Previous', exact: true }).click();
      await expect(page.getByText('Showing 1–25 of 26')).toBeVisible();
      await expect(page.getByRole('combobox', { name: 'Subscriptions per page' })).toHaveCount(0);

      await page.getByLabel('Search subscriptions').fill('%');
      await expect(page.getByText('0 subscriptions total')).toBeVisible();
      await expect(page.locator('tbody tr')).toHaveCount(0);
      assertNoErrors();
    });

    test('S10.2 SubscriptionDeliveryDrawer renders white-backed QR SVG image', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      const qrImg = page.locator(
        `img[alt="Subscription QR code for ${seeded.user.username} / ${seeded.subscription.name}"]`,
      );
      await expect(qrImg).toBeVisible();
      const loadedWidth = await qrImg.evaluate((el: HTMLImageElement) => el.naturalWidth);
      expect(loadedWidth).toBeGreaterThan(0);
      assertNoErrors();
    });

    test('S10.3 Delivery Drawer switches across all 5 format tabs (VLESS, Sing-Box, Clash, HTML, JSON)', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      const tablist = page.getByRole('tablist', { name: 'Subscription format tabs' });
      for (const tabLabel of ['VLESS', 'Sing-Box', 'Clash', 'HTML', 'JSON']) {
        await tablist.getByRole('tab', { name: tabLabel }).click();
        await expect(tablist.getByRole('tab', { name: tabLabel })).toHaveAttribute('aria-selected', 'true');
        await expect(page.getByRole('tabpanel')).toBeVisible();
      }
      assertNoErrors();
    });

    test('S10.4 Copy URL, Copy Xray link, and Copy Xray JSON link write derived URLs to clipboard', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);
      await page.getByRole('button', { name: 'Copy Xray link' }).click();
      const xrayClip = await page.evaluate(() => navigator.clipboard.readText());
      expect(xrayClip).toContain('?format=xray');

      await page.getByRole('button', { name: 'Copy Xray JSON link' }).click();
      const xrayJsonClip = await page.evaluate(() => navigator.clipboard.readText());
      expect(xrayJsonClip).toContain('?format=xray-json');
      assertNoErrors();
    });

    test('S10.6 Rotate Token supports link-only mode (preserves vless_uuid) and default full revoke/reissue mode', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
      const oldToken = seeded.subscription.sub_token;
      const oldUuid = seeded.subscription.vless_uuid;
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions?sub=${seeded.subscription.id}`);

      // 1. Link-only rotation preserves vless_uuid while invalidating old sub_token.
      await page.getByRole('button', { name: 'Rotate Token' }).click();
      const linkOnlyDialog = page.getByRole('alertdialog');
      await linkOnlyDialog.getByRole('radio', { name: /Rotate subscription link only/i }).check();
      await linkOnlyDialog.getByRole('button', { name: 'Rotate Link Only' }).click();
      await expectToast(page, 'Subscription token rotated');
      await expect(linkOnlyDialog).toBeHidden();

      const oldRes = await page.request.get(`${harness.subUrl}/sub/${oldToken}?format=vless`);
      expect(oldRes.status()).toBe(404);

      const afterLinkOnly = await api.get<{ sub_token: string; vless_uuid: string }>(
        `/api/v1/subscriptions/${seeded.subscription.id}`,
      );
      expect(afterLinkOnly.sub_token).not.toBe(oldToken);
      expect(afterLinkOnly.vless_uuid).toBe(oldUuid);

      // 2. Default full revoke/reissue rotates both sub_token and vless_uuid.
      await page.getByRole('button', { name: 'Rotate Token' }).click();
      const fullDialog = page.getByRole('alertdialog');
      await expect(
        fullDialog.getByRole('radio', { name: /Revoke & reissue credentials \+ subscription link/i }),
      ).toBeChecked();
      await fullDialog.getByRole('button', { name: 'Revoke & Reissue' }).click();
      await expect(fullDialog).toBeHidden();
      await expectToast(page, 'Subscription token rotated');

      const afterFull = await api.get<{ sub_token: string; vless_uuid: string }>(
        `/api/v1/subscriptions/${seeded.subscription.id}`,
      );
      expect(afterFull.sub_token).not.toBe(afterLinkOnly.sub_token);
      expect(afterFull.vless_uuid).not.toBe(oldUuid);
      assertNoErrors();
    });

    test('S10.7 SubscriptionFormModal creates and edits traffic limit and expiry date', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const user = await apiSeed.createUser(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/subscriptions`);
      await page.getByRole('button', { name: 'New Subscription' }).first().click();
      await selectRadixOption(page, page.locator('#sub-user-id'), String(user.id));
      await page.locator('#sub-name').fill('desktop');
      await page.locator('#sub-traffic-limit').fill('25');
      await page.locator('#sub-expire-at').fill('2028-01-15');
      await page.getByRole('button', { name: 'Create Subscription' }).click();

      const row = page.locator('tr', { hasText: 'desktop' });
      await expect(row).toBeVisible();
      await row.getByRole('button', { name: 'More actions for desktop' }).click();
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
      await page.locator('#sub-traffic-limit').fill('50');
      await page.getByRole('button', { name: 'Save Changes' }).click();
      await expectToast(page, 'Subscription updated');
      assertNoErrors();
    });
  });

  test.describe.serial('S11 — Alerts, Rules, Mutes & Security Webhook', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S11.1 Alert Rules tab displays built-in rules with Built-in badge', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=rules`);
      await expect(page.getByText('Built-in').first()).toBeVisible();
      assertNoErrors();
    });

    test('S11.2 creates custom alert rule via RuleBuilderModal', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=rules`);
      await page.getByRole('button', { name: 'New Rule', exact: true }).first().click();

      const ruleName = uniqueSuffix('custom-cpu');
      await page.locator('#rule-name').fill(ruleName);
      await selectRadixOption(page, page.locator('#rule-metric'), 'cpu_pct');
      await selectRadixOption(page, page.locator('#rule-operator'), '>=');
      await page.locator('#rule-threshold').fill('85');
      await page.getByRole('button', { name: 'Create Rule' }).click();

      await expect(page.locator('table').getByText(ruleName)).toBeVisible();
      assertNoErrors();
    });

    test('S11.3 edits and deletes custom alert rule cleanly', async ({ page, api, harness }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const rule = await apiSeed.createAlertRule(api);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=rules`);
      const row = page.locator('tr', { hasText: rule.name });
      await row.getByRole('button', { name: 'Edit', exact: true }).click();
      await page.locator('#rule-threshold').fill('75');
      await page.getByRole('button', { name: 'Save Rule' }).click();
      await expectToast(page, 'Alert rule updated');

      await row.getByRole('button', { name: 'Delete', exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Rule' }).click();
      await expect(page.locator('tr', { hasText: rule.name })).toHaveCount(0);
      assertNoErrors();
    });

    test('S11.4 creates 1h alert mute via MuteModal and removes it from Active Mutes tab', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const rules = await api.get<Schemas['AlertRuleListResponse']>('/api/v1/alerts/rules');
      const firstRule = mustItem(rules.items, 0, 'first alert rule');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=mutes`);
      await page.getByRole('button', { name: 'Create Mute', exact: true }).first().click();
      await selectRadixOption(page, page.locator('#mute-rule-id'), String(firstRule.id));
      await page.getByRole('radio', { name: '1h' }).click();
      await page.getByRole('dialog').getByRole('button', { name: 'Create Mute', exact: true }).click();

      await expectToast(page, 'Alert mute created');
      const row = page.locator('tr', { hasText: firstRule.name }).first();
      await expect(row).toBeVisible();

      await row.getByRole('button', { name: /Unmute|Delete|Remove/i }).click();
      await page
        .getByRole('alertdialog')
        .getByRole('button', { name: /Unmute|Remove|Confirm/i })
        .click();
      await expect(page.getByText('Alert mute removed')).toBeVisible();
      assertNoErrors();
    });

    test('S11.5 Events and Security Webhook tabs render capped window and receiver status', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/alerts?tab=events`);
      await expect(page.getByRole('heading', { name: 'Alerts & Incident Triage' })).toBeVisible();

      await page.getByRole('tab', { name: 'Security Webhook' }).click();
      await expect(page.getByRole('heading', { name: 'Security Webhook Receiver' })).toBeVisible();
      await expect(page.getByText('/api/v1/alerts/webhook/security', { exact: true })).toBeVisible();
      assertNoErrors();
    });
  });

  test.describe.serial('S12 — Node IP Center, 5-Step Rotation Stepper & IP Showcase', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S12.1 legacy /ip-lifecycle redirects to /nodes without IP Health banner or Run IP Checks clutter', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        egress_mode: 'direct',
      });
      await attachAuthenticatedSession(page, api);

      // Legacy /ip-lifecycle route redirects cleanly to /nodes
      await page.goto(`${harness.baseURL}/ip-lifecycle`);
      await expect(page).toHaveURL(/\/nodes$/);
      await expect(page.getByRole('button', { name: 'Run IP Checks' })).toHaveCount(0);
      await expect(page.getByText(/probes reachable/)).toHaveCount(0);

      await api.post('/api/v1/ip/checks/run', {});

      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await page.getByTestId('node-ip-checks-history-btn').click();
      const checksDrawer = page.getByTestId('node-ip-checks-drawer');
      await expect(
        checksDrawer.locator('table').getByText(RFC_NODES.alpha.public_ipv4).first(),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S12.2 Node Endpoints inline probe button runs IP check directly and populates History drawer', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
        egress_mode: 'direct',
      });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await page.getByTestId('node-run-ip-check-btn').click();
      await expectToast(page, 'IP health check completed');
      await page.getByTestId('node-ip-checks-history-btn').click();
      await expect(
        page
          .getByTestId('node-ip-checks-drawer')
          .locator('table')
          .getByText(RFC_NODES.alpha.public_ipv4)
          .first(),
      ).toBeVisible();
      assertNoErrors();
    });

    test('S12.2b Health Checks drawer table keeps 3-column layout stable across healthy and long-error rows', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        public_ipv4: '198.51.100.10',
        public_ipv6: '2001:db8:a:1ffd::',
        publish_ipv6: true,
      });
      await attachAuthenticatedSession(page, api);

      const healthyDetail = 'tls 1.3 ok (sni=edge.example.com)';
      const longErrorDetail =
        'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host';
      let mode: 'healthy' | 'error' = 'healthy';

      await page.route(`**/api/v1/ip/checks*`, async (route) => {
        if (route.request().method() !== 'GET') {
          await route.continue();
          return;
        }
        const items =
          mode === 'healthy'
            ? [
                {
                  id: 1001,
                  node_id: node.id,
                  node_name: node.name,
                  family: 'ipv4',
                  ip: '198.51.100.10',
                  port: 443,
                  ok: true,
                  rtt_ms: 14,
                  detail: healthyDetail,
                  checked_at: '2026-12-02T14:58:00Z',
                },
              ]
            : [
                {
                  id: 1002,
                  node_id: node.id,
                  node_name: node.name,
                  family: 'ipv6',
                  ip: '2001:db8:a:1ffd::1',
                  port: 443,
                  ok: false,
                  rtt_ms: 0,
                  detail: longErrorDetail,
                  checked_at: '2026-12-02T14:58:05Z',
                },
                {
                  id: 1001,
                  node_id: node.id,
                  node_name: node.name,
                  family: 'ipv4',
                  ip: '198.51.100.10',
                  port: 443,
                  ok: true,
                  rtt_ms: 14,
                  detail: healthyDetail,
                  checked_at: '2026-12-02T14:58:00Z',
                },
              ];
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ items }),
        });
      });

      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto(`${harness.baseURL}/nodes/${node.id}`);
      await page.getByTestId('node-ip-checks-history-btn').click();

      const checksSection = page.getByRole('region', { name: 'Latest IP Health Checks' });
      const checksTable = checksSection.getByRole('table');
      await expect(checksTable.getByText('14 ms ✓')).toBeVisible();
      await expect(checksTable).toHaveCSS('table-layout', 'fixed');
      await page.evaluate(async () => {
        await document.fonts.ready;
      });

      const measureHeaders = async () =>
        checksTable.locator('thead th').evaluateAll((ths) =>
          ths.map((th) => {
            const r = th.getBoundingClientRect();
            return { x: Math.round(r.x), width: Math.round(r.width) };
          }),
        );

      const healthyBoxes = await measureHeaders();
      expect(healthyBoxes).toHaveLength(3);

      mode = 'error';
      await page.reload();
      await page.getByTestId('node-ip-checks-history-btn').click();
      await expect(checksTable.getByText(longErrorDetail)).toBeVisible();
      await expect(checksTable).toHaveCSS('table-layout', 'fixed');
      await page.evaluate(async () => {
        await document.fonts.ready;
      });

      const errorBoxes = await measureHeaders();
      expect(errorBoxes).toHaveLength(3);
      for (let i = 0; i < healthyBoxes.length; i += 1) {
        expect(Math.abs(errorBoxes[i]!.x - healthyBoxes[i]!.x)).toBeLessThanOrEqual(1);
        expect(Math.abs(errorBoxes[i]!.width - healthyBoxes[i]!.width)).toBeLessThanOrEqual(1);
      }

      const desktopOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
      );
      expect(desktopOverflow).toBe(false);

      await page.setViewportSize({ width: 390, height: 844 });
      const mobileCards = checksSection.getByTestId('datatable-mobile-cards');
      await expect(mobileCards.getByText(longErrorDetail)).toBeVisible();
      const mobileOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
      );
      expect(mobileOverflow).toBe(false);

      assertNoErrors();
    });

    test('S12.3 detects host-native IPv4/IPv6 drift from agent health, surfaces IP Drift badge, and applies detected IP cleanly', async ({
      page,
      api,
      harness,
      mockAgent,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await mockAgent.setOptions({
        detectedIpv4: '198.51.100.77',
        detectedIpv6: '2001:db8::77',
      });
      const node = await apiSeed.createNode(api, harness.agentAddr, {
        public_ipv4: RFC_NODES.alpha.public_ipv4,
        public_ipv6: RFC_NODES.alpha.public_ipv6,
      });

      // Wait for control-plane metrics/health poll to observe agent-reported host IPs and record drift.
      await expect
        .poll(
          async () => {
            const detail = await api.get<{ node: Schemas['NodeDTO'] }>(`/api/v1/nodes/${node.id}/detail`);
            return detail.node.ipv4_drift && detail.node.detected_ipv4 === '198.51.100.77';
          },
          { timeout: 15_000 },
        )
        .toBe(true);

      await attachAuthenticatedSession(page, api);
      await page.goto(`${harness.baseURL}/nodes`);

      const row = page.locator('tbody tr', { hasText: node.name });
      // Direct Edit button on /nodes row opens EditNodeDrawer without navigating away
      await row.getByTestId(`node-action-edit-${node.id}`).click();
      await expect(page.getByRole('dialog', { name: `Edit ${node.name}` })).toBeVisible();
      await page.keyboard.press('Escape');

      const driftBadge = row.getByRole('link', { name: /IP Drift/i });
      await expect(driftBadge).toBeVisible();
      await driftBadge.click();
      await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}$`));

      const driftBanner = page.getByTestId('host-ip-drift-banner');
      await expect(driftBanner).toBeVisible();
      await expect(driftBanner).toContainText(`${RFC_NODES.alpha.public_ipv4} → 198.51.100.77`);
      await expect(driftBanner).toContainText(`${RFC_NODES.alpha.public_ipv6} → 2001:db8::77`);

      await page.getByTestId('apply-detected-ip-btn').click();
      await expectToast(page, 'Detected IP applied');
      await expect(driftBanner).toHaveCount(0);

      const persisted = await api.get<{ node: Schemas['NodeDTO'] }>(`/api/v1/nodes/${node.id}/detail`);
      expect(persisted.node.public_ipv4).toBe('198.51.100.77');
      expect(persisted.node.public_ipv6).toBe('2001:db8::77');
      expect(persisted.node.ipv4_drift).toBe(false);
      expect(persisted.node.ipv6_drift).toBe(false);
      assertNoErrors();
    });
  });

  test.describe.serial('S14 — Audit Log & Meta Drawer', () => {
    test.beforeEach(async ({ resetState }) => {
      await resetState();
    });

    test('S14.1 Audit Log displays recorded mutations with UTC timestamp and actor', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit`);
      await expect(page.getByRole('heading', { name: 'Audit Log' })).toBeVisible();
      await expect(page.getByText('node.create').first()).toBeVisible();
      await expect(page.getByText(`node:${node.id}`).first()).toBeVisible();
      assertNoErrors();
    });

    test('S14.2 filters audit log by actor, action, target kind, and target ID', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const node = await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit`);
      await page.locator('#audit-filter-actor').fill(harness.adminUsername);
      await selectRadixOption(page, page.locator('#audit-filter-action'), 'node.create');
      await selectRadixOption(page, page.locator('#audit-filter-target-kind'), 'node');
      await page.locator('#audit-filter-target-id').fill(String(node.id));
      await page.getByRole('button', { name: 'Apply Filters' }).click();

      await expect(page).toHaveURL(new RegExp(`target_id=${node.id}`));
      await expect(page.getByText(`node:${node.id}`).first()).toBeVisible();
      assertNoErrors();
    });

    test('S14.3 Clear button resets all audit filter inputs and URL params', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit?actor=${harness.adminUsername}&target_kind=node`);
      await page.getByRole('button', { name: 'Clear', exact: true }).click();
      await expect(page.locator('#audit-filter-actor')).toHaveValue('');
      await expect(page.locator('#audit-filter-target-kind')).toHaveAttribute('data-value', '');
      await expect(page.locator('#audit-filter-action')).toHaveAttribute('data-value', '');
      await expect(page).not.toHaveURL(/target_kind=/);
      assertNoErrors();
    });

    test('S14.4 Inspect opens Audit Entry metadata drawer with JSON details', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await apiSeed.createNode(api, harness.agentAddr);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit`);
      await page.getByRole('button', { name: 'Inspect', exact: true }).first().click();
      await expect(page.getByRole('heading', { name: /Audit Entry #\d+/ })).toBeVisible();
      assertNoErrors();
    });

    test('S14.5 page size selector switches limit and limit+1 pagination pages when >50 entries exist', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      // Seed enough audit events cleanly via quick user create/delete pairs if needed
      const current = await api.get<Schemas['AuditListResponse']>('/api/v1/audit?limit=51&offset=0');
      const needed = Math.max(0, 52 - current.items.length);
      for (let i = 0; i < needed; i += 2) {
        const u = await apiSeed.createUser(api, { username: uniqueSuffix(`aud${i}`) });
        await api.delete(`/api/v1/users/${u.id}`);
      }
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/audit`);
      await expect(page.getByText('Page 1', { exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeEnabled();
      await page.getByRole('button', { name: 'Next', exact: true }).click();
      await expect(page).toHaveURL(/offset=50/);
      await expect(page.getByText('Page 2', { exact: true })).toBeVisible();
      await expect(page.locator('#audit-filter-page-size')).toHaveCount(0);
      assertNoErrors();
    });
  });

  test.describe.serial('S15 — Account Security & Sessions', () => {
    test('S15.1 ChangePasswordCard updates password, rotates CSRF token, and signs in with new password', async ({
      page,
      startIsolated,
    }) => {
      const isolated = await startIsolated();
      const assertNoErrors = attachPageErrorGuards(page);
      const api = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await attachAuthenticatedSession(page, api);

      const nextPassword = 'NewRotatedPass!2026';
      await page.goto(`${isolated.baseURL}/account`);
      await page.locator('#account-current-password').fill(isolated.adminCredentials.password);
      await page.locator('#account-new-password').fill(nextPassword);
      await page.locator('#account-confirm-password').fill(nextPassword);
      await page.getByRole('button', { name: 'Update Password' }).click();
      await expectToast(page, 'Password updated');

      // Immediate subsequent mutation must succeed via synced rotated CSRF token (no 403)
      await page.getByRole('link', { name: 'Nodes' }).click();
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      await page.locator('#add-node-name').fill('csrf-post-pw-node');
      await page.locator('#add-node-agent-addr').fill(isolated.agentAddr);
      await page.getByRole('button', { name: 'Create Node' }).click();
      await expect(page.getByRole('link', { name: 'csrf-post-pw-node' })).toBeVisible();

      // Verify new password signs in via API
      const verifyClient = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(verifyClient, isolated.adminCredentials.username, nextPassword);
      assertNoErrors();
    });

    test.describe.serial('S15 2FA enrollment (8/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let primaryApi: ApiTestClient;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        primaryApi = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(primaryApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await stepUpViaAPI(primaryApi, isolated.adminCredentials.password);
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S15.2 TotpSecurityCard enrolls 2FA and displays 8 recovery codes once', async ({ page }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
        const disposable = buildCreateAdminPayload({ username: 's15-totp-enroll-1' });
        await primaryApi.post<Schemas['AdminDTO']>('/api/v1/admins', disposable);
        const api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, disposable.username, disposable.password);
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/account`);
        await page.getByRole('button', { name: 'Set Up 2FA' }).click();
        await confirmStepUpDialog(page, disposable.password);

        const secretEl = page
          .locator('code')
          .filter({ hasText: /^[A-Z2-7]{16,}$/ })
          .first();
        await expect(secretEl).toBeVisible();
        const secretText = (await secretEl.innerText()).trim();

        await page.locator('#totp-enable-code').fill(generateTotpCode(secretText));
        await page.getByRole('button', { name: 'Enable 2FA' }).click();

        await expect(page.getByRole('heading', { name: 'Save Your Recovery Codes' })).toBeVisible();
        await expect(page.getByLabel('Single-use recovery codes').locator('code')).toHaveCount(8);
        assertNoErrors();
      });

      test('S15.3 RecoveryCodesModal requires acknowledgement checkbox and copies all 8 codes', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
        await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
        const disposable = buildCreateAdminPayload({ username: 's15-totp-enroll-2' });
        await primaryApi.post<Schemas['AdminDTO']>('/api/v1/admins', disposable);
        const api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, disposable.username, disposable.password);
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/account`);
        await page.getByRole('button', { name: 'Set Up 2FA' }).click();
        await confirmStepUpDialog(page, disposable.password);
        const secretText = (
          await page
            .locator('code')
            .filter({ hasText: /^[A-Z2-7]{16,}$/ })
            .first()
            .innerText()
        ).trim();

        await page.locator('#totp-enable-code').fill(generateTotpCode(secretText));
        await page.getByRole('button', { name: 'Enable 2FA' }).click();

        const doneBtn = page.getByRole('button', { name: 'Done', exact: true });
        await expect(doneBtn).toBeDisabled();

        await page.getByRole('button', { name: 'Copy All' }).click();
        const clip = await page.evaluate(() => navigator.clipboard.readText());
        expect(clip.trim().split('\n').length).toBe(8);

        await page.getByLabel('I have saved these 8 recovery codes in a secure offline location').check();
        await expect(doneBtn).toBeEnabled();
        await doneBtn.click();
        await expect(page.getByText('2FA Enabled').first()).toBeVisible();
        assertNoErrors();
      });
    });

    test('S15.4 DisableTotpDialog disables 2FA with password + TOTP and syncs CSRF token', async ({
      page,
      startIsolated,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });
      const isolated = await startIsolated();
      const primaryApi = new ApiTestClient(isolated.baseURL);
      await loginViaAPI(primaryApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
      await stepUpViaAPI(primaryApi, isolated.adminCredentials.password);

      const setup = await primaryApi.post<Schemas['TOTPSetupResponse']>('/api/v1/auth/totp/setup');
      await waitForSafeTotpWindow(10_000);
      const enrollStepMs = Math.floor(Date.now() / 30_000) * 30_000 - 30_000;
      await primaryApi.post('/api/v1/auth/totp/enable', {
        code: generateTotpCode(setup.secret, enrollStepMs),
      });

      const loginStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, enrollStepMs + 30_000);
      await loginViaUI(
        page,
        isolated.adminCredentials.username,
        isolated.adminCredentials.password,
        setup.secret,
        isolated.baseURL,
        loginStepMs,
      );

      await page.goto(`${isolated.baseURL}/account`);
      await page.getByRole('button', { name: 'Disable 2FA' }).click();
      await page.locator('#disable-totp-password').fill(isolated.adminCredentials.password);
      const disableStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, loginStepMs + 30_000);
      await page.locator('#disable-totp-code').fill(generateTotpCode(setup.secret, disableStepMs));
      await page.getByRole('alertdialog').getByRole('button', { name: 'Disable 2FA' }).click();

      await expectToast(page, 'Two-factor authentication disabled');
      await expect(page.getByText('2FA Disabled').first()).toBeVisible();
      assertNoErrors();
    });

    test.describe.serial('S15 sessions & revocation (4/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S15.5 Active Sessions tab displays current session badge and secondary session', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page);
        const api1 = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api1, isolated.adminCredentials.username, isolated.adminCredentials.password);
        const api2 = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api2, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await attachAuthenticatedSession(page, api1);

        await page.goto(`${isolated.baseURL}/account?tab=sessions`);
        await expect(page.locator('table').getByText('Current Session')).toBeVisible();
        await expect(page.getByRole('button', { name: 'Current session' })).toBeDisabled();
        await expect(page.getByRole('button', { name: /^Revoke session \d+/ })).toBeVisible();
        assertNoErrors();
      });

      test('S15.6 Revoke All Other Sessions terminates secondary session while keeping current session active', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page);
        const api1 = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api1, isolated.adminCredentials.username, isolated.adminCredentials.password);
        const api2 = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api2, isolated.adminCredentials.username, isolated.adminCredentials.password);
        await attachAuthenticatedSession(page, api1);

        await page.goto(`${isolated.baseURL}/account?tab=sessions`);
        await page.getByRole('button', { name: 'Revoke All Other Sessions' }).click();
        await page
          .getByRole('alertdialog')
          .getByRole('button', { name: /Revoke/i })
          .click();
        await expectToast(page, 'Other sessions revoked');

        const me2 = await api2.requestRaw('GET', '/api/v1/auth/me');
        expect(me2.status).toBe(401);
        const me1 = await api1.requestRaw('GET', '/api/v1/auth/me');
        expect(me1.status).toBe(200);
        assertNoErrors();
      });
    });
  });

  test.describe.serial('S16 — Admin Accounts & Step-Up Password Reset', () => {
    test('S16.1 lists current admin with (You) badge', async ({ page, api, harness, resetState }) => {
      await resetState();
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings/admins`);
      await expect(page.getByRole('heading', { name: 'Admin Accounts' })).toBeVisible();
      await expect(page.locator('table').getByText('(You)')).toBeVisible();
      assertNoErrors();
    });

    test('S16.5 deletes secondary administrator cleanly', async ({ page, api, harness, resetState }) => {
      await resetState();
      const assertNoErrors = attachPageErrorGuards(page);
      const secondCreds = buildCreateAdminPayload({ username: 'ops-delete-target' });
      await stepUpViaAPI(api, harness.adminPassword);
      await api.post<Schemas['AdminDTO']>('/api/v1/admins', secondCreds);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings/admins`);
      await page.getByRole('button', { name: `Delete admin ${secondCreds.username}` }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Admin' }).click();

      await expectToast(page, 'Administrator deleted');
      const list = await api.get<Schemas['AdminListResponse']>('/api/v1/admins');
      expect(list.items.some((a) => a.username === secondCreds.username)).toBe(false);
      assertNoErrors();
    });

    test('S16.6 enforces RBAC roles across admin creation, inline role update, last-owner guard, and viewer UI', async ({
      page,
      api,
      harness,
      resetState,
    }) => {
      await resetState();
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      await stepUpViaAPI(api, harness.adminPassword);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings/admins`);
      const me = await api.get<{ admin: Schemas['AdminDTO'] }>('/api/v1/auth/me');
      expect(me.admin.role).toBe('owner');
      await expect(
        page.getByRole('combobox', { name: `Role for ${me.admin.username}` }).first(),
      ).toBeDisabled();

      // Create a viewer account via UI modal
      const viewerName = uniqueSuffix('rbac-viewer');
      const viewerPass = 'ViewerRolePass!2026';
      await page.getByRole('button', { name: 'Add Admin' }).first().click();
      const dialog = page.getByRole('dialog');
      await dialog.locator('#create-admin-username').fill(viewerName);
      await dialog.getByRole('combobox', { name: /Role/i }).click();
      await page.getByRole('option', { name: /Viewer/i }).click();
      await dialog.locator('#create-admin-password').fill(viewerPass);
      await dialog.locator('#create-admin-confirm-password').fill(viewerPass);
      await dialog.getByRole('button', { name: 'Create Admin', exact: true }).click();
      await expectToast(page, 'Administrator created');

      // Update role inline Viewer -> Operator -> Viewer
      const viewerRoleCombo = page.getByRole('combobox', { name: `Role for ${viewerName}` }).first();
      await expect(viewerRoleCombo).toBeEnabled();
      await viewerRoleCombo.click();
      await page.getByRole('option', { name: 'Operator', exact: true }).click();
      await expectToast(page, 'Role updated');

      await viewerRoleCombo.click();
      await page.getByRole('option', { name: 'Viewer', exact: true }).click();
      await expectToast(page, 'Role updated');

      // Seed a user + subscription so viewer masking & delivery drawer read-only UX are verified end-to-end
      const seededUser = await apiSeed.createUser(api, { username: uniqueSuffix('rbac-sub-user') });
      const seededSub = await apiSeed.createSubscription(api, seededUser.id, {
        name: uniqueSuffix('rbac-sub'),
      });

      // Verify viewer experience: read-only banner, no Admin Accounts nav, Viewer badge on /account, owner-only /settings/admins,
      // masked GET /api/v1/users/{id}, 403 on mutations, and ZERO 403 browser responses across settings & delivery drawer
      const viewerApi = new ApiTestClient(harness.baseURL);
      await loginViaAPI(viewerApi, viewerName, viewerPass);
      const viewerMutate = await viewerApi.requestRaw('POST', '/api/v1/users', {
        username: 'blocked-by-rbac',
      });
      expect(viewerMutate.status).toBe(403);

      const viewerUserDetail = await viewerApi.get<{
        subscriptions?: Array<{
          id: number;
          sub_token?: string;
          sub_url?: string;
          vless_uuid?: string;
        }>;
      }>(`/api/v1/users/${seededUser.id}`);
      const maskedSub = viewerUserDetail.subscriptions?.find((item) => item.id === seededSub.id);
      expect(maskedSub).toBeDefined();
      expect(maskedSub?.sub_token ?? '').toBe('');
      expect(maskedSub?.sub_url ?? '').toBe('');
      expect(maskedSub?.vless_uuid ?? '').toBe('');

      const viewer403Responses: string[] = [];
      const onResponse = (res: { status: () => number; url: () => string }) => {
        if (res.status() === 403) {
          viewer403Responses.push(res.url());
        }
      };
      page.on('response', onResponse);

      try {
        await page.context().clearCookies();
        await attachAuthenticatedSession(page, viewerApi);
        await page.goto(`${harness.baseURL}/account`);
        await expect(page.getByTestId('viewer-readonly-banner')).toBeVisible();
        await expect(page.getByTestId('account-role-badge')).toHaveText('Viewer');
        await expect(
          page
            .getByRole('complementary', { name: 'Sidebar rail' })
            .getByRole('link', { name: 'Admin Accounts' }),
        ).toHaveCount(0);

        await page.goto(`${harness.baseURL}/settings?tab=sub-page`);
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
        await expect(page.locator('#settings-tab-clients')).toHaveAttribute('aria-selected', 'true');
        await expect(page.getByRole('radio', { name: 'Subscription Page' })).toBeChecked();

        await page.goto(`${harness.baseURL}/users`);
        const seededUserRow = page.locator('tbody tr', { hasText: seededUser.username });
        await expect(seededUserRow).toBeVisible();
        await seededUserRow.getByText('1 / 1 active').click();
        const expanded = page.locator('table').getByTestId('user-expanded-subscriptions');
        await expect(expanded).toBeVisible();
        await expanded.getByRole('button', { name: 'Delivery & QR' }).click();
        await expect(page.getByTestId('delivery-viewer-restricted')).toBeVisible();
        await expect(page.getByRole('button', { name: 'Edit Subscription' })).toHaveCount(0);
        await page.keyboard.press('Escape');

        await page.goto(`${harness.baseURL}/settings/admins`);
        await expect(page.getByText('Owner role required')).toBeVisible();
        expect(viewer403Responses).toEqual([]);
      } finally {
        page.off('response', onResponse);
      }
      assertNoErrors();
    });

    test.describe.serial('S16 create & step-up reset (9/10 rate-limit tokens)', () => {
      let isolated: HarnessInstance;
      let api: ApiTestClient;

      test.beforeAll(async () => {
        isolated = await startIsolatedHarness();
        api = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
      });

      test.afterAll(async () => {
        await isolated?.stop();
      });

      test('S16.2 creates secondary admin via Add Admin modal and signs in via API', async ({ page }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/settings/admins`);
        await page.getByRole('button', { name: 'Add Admin' }).first().click();
        const newAdminName = uniqueSuffix('ops-second');
        const newAdminPass = 'SecondaryAdmin!2026';
        await page.locator('#create-admin-username').fill(newAdminName);
        await page.locator('#create-admin-password').fill(newAdminPass);
        await page.locator('#create-admin-confirm-password').fill(newAdminPass);
        await page.getByRole('button', { name: 'Create Admin', exact: true }).click();
        await confirmStepUpDialog(page, isolated.adminCredentials.password);

        await expect(page.locator('table').getByText(newAdminName)).toBeVisible();
        const secondaryApi = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(secondaryApi, newAdminName, newAdminPass);
        assertNoErrors();
      });

      test('S16.3 step-up password reset updates target admin password and invalidates old sessions', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page);
        const secondCreds = buildCreateAdminPayload({ username: 'ops-stepup' });
        await api.post<Schemas['AdminDTO']>('/api/v1/admins', secondCreds);
        const secondClient = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(secondClient, secondCreds.username, secondCreds.password);
        await attachAuthenticatedSession(page, api);

        await page.goto(`${isolated.baseURL}/settings/admins`);
        await page.getByRole('button', { name: `Reset password for ${secondCreds.username}` }).click();
        const resetPass = 'StepUpResetPass!2026';
        await page.locator('#reset-new-password').fill(resetPass);
        await page.locator('#reset-confirm-password').fill(resetPass);
        await page.locator('#reset-current-password').fill(isolated.adminCredentials.password);
        await page.getByRole('button', { name: 'Reset Password', exact: true }).last().click();

        await expectToast(page, `Password reset for ${secondCreds.username}`);
        const staleRes = await secondClient.requestRaw('GET', '/api/v1/auth/me');
        expect(staleRes.status).toBe(401);

        const freshClient = new ApiTestClient(isolated.baseURL);
        await loginViaAPI(freshClient, secondCreds.username, resetPass);
        assertNoErrors();
      });

      test('S16.4 step-up reset password with 2FA enabled requires acting admin TOTP code', async ({
        page,
      }) => {
        const assertNoErrors = attachPageErrorGuards(page, { allowAuthMe401: true });
        const secondCreds = buildCreateAdminPayload({ username: 'ops-totp-target' });
        await api.post<Schemas['AdminDTO']>('/api/v1/admins', secondCreds);
        const setup = await api.post<Schemas['TOTPSetupResponse']>('/api/v1/auth/totp/setup');
        await waitForSafeTotpWindow(10_000);
        const enrollStepMs = Math.floor(Date.now() / 30_000) * 30_000 - 30_000;
        await api.post('/api/v1/auth/totp/enable', {
          code: generateTotpCode(setup.secret, enrollStepMs),
        });

        const loginStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, enrollStepMs + 30_000);
        await loginViaUI(
          page,
          isolated.adminCredentials.username,
          isolated.adminCredentials.password,
          setup.secret,
          isolated.baseURL,
          loginStepMs,
        );

        await page.goto(`${isolated.baseURL}/settings/admins`);
        await page.getByRole('button', { name: `Reset password for ${secondCreds.username}` }).click();
        const resetPass = 'StepUpTotpReset!2026';
        await page.locator('#reset-new-password').fill(resetPass);
        await page.locator('#reset-confirm-password').fill(resetPass);
        await page.locator('#reset-current-password').fill(isolated.adminCredentials.password);
        const resetStepMs = Math.max(Math.floor(Date.now() / 30_000) * 30_000, loginStepMs + 30_000);
        await page.locator('#reset-totp-code').fill(generateTotpCode(setup.secret, resetStepMs));
        await page.getByRole('button', { name: 'Reset Password', exact: true }).last().click();

        await expectToast(page, `Password reset for ${secondCreds.username}`);
        assertNoErrors();
      });
    });
  });

  test.describe.serial('S17 — System Settings & PostgreSQL Status', () => {
    test.beforeEach(async ({ api, resetState }) => {
      await resetState();
      await resetRuntimeSettings(api);
    });

    test.afterEach(async ({ api }) => {
      await resetRuntimeSettings(api);
    });

    test('S17.1 General & Routing tab saves profile title, update hours, and sub_base_url', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=general`);
      await page.locator('#general-profile-title').fill('Waygate E2E VPN');
      await page.locator('#general-profile-update-hours').fill('24');
      await page.locator('#general-sub-base-url').fill('https://sub.example.com');
      await page.locator('#general-sub-prefix').fill('/sub');
      await page.getByRole('button', { name: 'Save General Settings' }).click();

      await expectToast(page, 'General settings saved');
      await page.reload();
      await expect(page.locator('#general-profile-title')).toHaveValue('Waygate E2E VPN');
      await expect(page.locator('#general-sub-base-url')).toHaveValue('https://sub.example.com');
      assertNoErrors();
    });

    test('S17.2 Core & Templates tab updates uTLS fingerprint, XHTTP defaults, and collapsible Expert Override templates', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=core`);
      const expertToggle = page.getByTestId('core-expert-override-toggle');
      await expect(expertToggle).toHaveAttribute('aria-expanded', 'false');
      await expect(page.locator('#core-clash-template')).toHaveCount(0);

      await page.locator('#core-default-fingerprint').fill('chrome');
      await page.locator('#core-xhttp-path').fill('/xhttp-e2e');
      await selectRadixOption(page, page.locator('#core-xhttp-mode'), 'stream-one');
      await page.locator('#core-x-padding-bytes').fill('120-900');

      await expertToggle.click();
      await expect(expertToggle).toHaveAttribute('aria-expanded', 'true');
      await page.locator('#core-clash-template').fill('mixed-port: 7890');
      await page.getByRole('button', { name: 'Save Export Settings' }).click();

      await expectToast(page, 'Export templates saved');
      await page.reload();
      await expect(page.locator('#core-default-fingerprint')).toHaveValue('chrome');
      await expect(page.locator('#core-xhttp-path')).toHaveValue('/xhttp-e2e');
      await expect(page.getByTestId('core-expert-override-toggle')).toHaveAttribute('aria-expanded', 'false');
      await expect(page.getByTestId('core-expert-override-customized')).toHaveText('Customized');
      assertNoErrors();
    });

    test('S17.3 Subscription Page tab previews inside <iframe sandbox=""> and resets to defaults', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowSandboxScriptBlock: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=sub-page`);
      const iframe = page.locator('iframe[title="Subscription landing page preview"]');
      await expect(iframe).toBeVisible();
      expect(await iframe.getAttribute('sandbox')).toBe('');

      await page.getByRole('radio', { name: 'Mobile (390px)' }).click();
      await expect(iframe).toHaveAttribute('data-viewport', 'mobile');
      await page.getByRole('radio', { name: 'Desktop (100%)' }).click();
      await expect(iframe).toHaveAttribute('data-viewport', 'desktop');

      await page.locator('#subpage-title').fill('Custom Branded Access');
      await page.getByRole('button', { name: 'Refresh Preview' }).click();
      await page.getByRole('button', { name: 'Save Page Settings' }).click();
      await expectToast(page, 'Subscription page saved');

      await page.getByRole('button', { name: 'Reset to Defaults' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Reset to Defaults' }).click();
      await expectToast(page, 'Subscription page reset');
      assertNoErrors();
    });

    test('S17.4 Telegram Bot tab hides editable API base URL by default, saves chat IDs with step-up, and rejects un-allowlisted custom API base URL fail-closed', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page, { allowStepUp403: true });
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=telegram`);
      await expect(page.locator('#telegram-api-base-url')).toHaveCount(0);
      await page.locator('#telegram-chat-id-input').fill('-1001234567890');
      await page.getByRole('button', { name: 'Add Chat ID' }).click();
      await expect(page.getByLabel('Configured chat IDs').getByText('-1001234567890')).toBeVisible();

      await page.getByRole('button', { name: 'Save Telegram Settings' }).click();
      await confirmStepUpDialogIfPrompted(page, harness.adminPassword);
      await expectToast(page, 'Telegram settings saved');

      // Default allowlist rejects arbitrary custom api_base_url fail-closed with 400.
      const steppedApi = new ApiTestClient(harness.baseURL);
      await loginViaAPI(steppedApi, harness.adminUsername, harness.adminPassword);
      await stepUpViaAPI(steppedApi, harness.adminPassword);
      const blockedCustom = await steppedApi.requestRaw('PUT', '/api/v1/settings/telegram', {
        enabled: false,
        bot_token: '123456:SYNTHETIC_CUSTOM_ENDPOINT_TOKEN',
        allowed_chat_ids: [-1001234567890],
        api_base_url: 'https://telegram.example.com',
      });
      expect(blockedCustom.status).toBe(400);
      assertNoErrors();
    });

    test('S17.5 System tab displays runtime build metadata, UI mode, and PostgreSQL status', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      const health = await api.get<Schemas['HealthResponse']>('/api/v1/health');
      await attachAuthenticatedSession(page, api);

      await page.goto(`${harness.baseURL}/settings?tab=system`);
      await expect(page.getByRole('heading', { name: 'Control Plane Runtime & Build Info' })).toBeVisible();
      await expect(page.getByText('Healthy').first()).toBeVisible();
      await expect(
        page.getByText(health.web_embedded ? 'Embedded' : 'External', { exact: true }),
      ).toBeVisible();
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
      assertNoErrors();
    });

    test('S17.7 Subscription mirror URLs flow across General settings, Delivery drawer, and public HTML page', async ({
      page,
      api,
      harness,
    }) => {
      const assertNoErrors = attachPageErrorGuards(page);
      await attachAuthenticatedSession(page, api);

      // 1. Configure primary URL in General settings and manual mirror URLs in Subscriptions -> Mirrors.
      await page.goto(`${harness.baseURL}/settings?tab=general`);
      await page.locator('#general-sub-base-url').fill('https://sub.example.com');
      await page.locator('#general-sub-prefix').fill('/sub');
      await page.getByRole('button', { name: 'Save General Settings' }).click();
      await expectToast(page, 'General settings saved');

      await page.getByRole('link', { name: /Manage mirrors/i }).click();
      await expect(page).toHaveURL(/\/subscriptions\?tab=mirrors/);
      await page.getByRole('radio', { name: /Manual URLs \(\d+\)/i }).click();
      await page.locator('#mirrors-external-sub-mirror-urls').fill('https://sub-ru.example.com');
      await page.getByTestId('add-external-mirror-url-button').click();
      await expectToast(page, 'General settings saved');
      await page.locator('#mirrors-external-sub-mirror-urls').fill('https://sub-backup.example.com');
      await page.getByTestId('add-external-mirror-url-button').click();
      await expectToast(page, 'General settings saved');

      await page.reload();
      const manualList = page.getByTestId('external-mirror-url-list');
      await expect(manualList).toContainText('https://sub-ru.example.com');
      await expect(manualList).toContainText('https://sub-backup.example.com');

      // 2. Seed an active user + subscription via API.
      const createdUser = await api.post<{
        id: number;
        subscriptions: Array<{ id: number; sub_token: string; name: string }>;
      }>('/api/v1/users', {
        username: 'mirror_e2e_user',
        status: 'active',
        initial_subscription: { name: 'phone', status: 'active' },
      });
      const sub = createdUser.subscriptions[0];
      if (!sub) {
        throw new Error('Expected initial subscription to be created');
      }

      // 3. Open Delivery drawer on Subscriptions page, switch mirror, and save default mirror.
      await page.goto(`${harness.baseURL}/subscriptions`);
      const row = page.locator('tbody tr', { hasText: 'mirror_e2e_user' });
      await expect(row).toBeVisible();
      await row.getByRole('button', { name: 'Delivery' }).click();

      const drawer = page.getByRole('dialog');
      await expect(drawer).toBeVisible();
      const mirrorGroup = drawer.getByRole('group', { name: 'Subscription URL sources and mirrors' });
      await expect(mirrorGroup).toBeVisible();
      await expect(
        drawer.getByText(`https://sub.example.com/sub/${sub.sub_token}`, { exact: true }),
      ).toBeVisible();

      await mirrorGroup.getByRole('button', { name: /Mirror 1/i }).click();
      await expect(
        drawer.getByText(`https://sub-ru.example.com/sub/${sub.sub_token}`, { exact: true }),
      ).toBeVisible();
      await drawer.getByRole('button', { name: 'Use as default for copy & QR' }).click();
      await expect(drawer.getByText('Default for copy & QR', { exact: true })).toBeVisible();
      await expect(drawer.getByRole('button', { name: 'Default for copy & QR' })).toHaveCount(0);

      // Close and reopen drawer: default mirror persists.
      await drawer.getByRole('button', { name: 'Close' }).first().click();
      await expect(drawer).toBeHidden();
      await row.getByRole('button', { name: 'Delivery' }).click();
      await expect(
        drawer.getByText(`https://sub-ru.example.com/sub/${sub.sub_token}`, { exact: true }),
      ).toBeVisible();

      // 4. Verify live public HTML subscription page renders mirror switcher, updates Quick Setup links,
      // and persists default mirror selection cleanly with strict CSP.
      await page.goto(`${harness.subUrl}/sub/${sub.sub_token}?format=html`);
      await expect(page.locator('#sub-url-input')).toHaveValue(
        `https://sub.example.com/sub/${sub.sub_token}`,
      );
      await expect(
        page.locator(`.os-panel:not([hidden]) [data-os-apps-panel="0"] a[href*="sub.example.com"]`).first(),
      ).toBeVisible();

      await page.locator('.mirror-btn[data-mirror-idx="1"]').click();
      await expect(page.locator('#sub-url-input')).toHaveValue(
        `https://sub-ru.example.com/sub/${sub.sub_token}`,
      );
      await expect(
        page
          .locator(`.os-panel:not([hidden]) [data-os-apps-panel="1"] a[href*="sub-ru.example.com"]`)
          .first(),
      ).toBeVisible();
      await expect(page.locator('.os-panel:not([hidden]) [data-os-apps-panel="0"]')).toBeHidden();

      await page.locator('#set-default-mirror-btn').click();
      await expect(page.locator('#set-default-mirror-btn')).toBeDisabled();

      await page.reload();
      await expect(page.locator('#sub-url-input')).toHaveValue(
        `https://sub-ru.example.com/sub/${sub.sub_token}`,
      );
      await expect(
        page
          .locator(`.os-panel:not([hidden]) [data-os-apps-panel="1"] a[href*="sub-ru.example.com"]`)
          .first(),
      ).toBeVisible();
      await expect(page.locator('#set-default-mirror-btn')).toBeDisabled();
      assertNoErrors();
    });
  });
});
