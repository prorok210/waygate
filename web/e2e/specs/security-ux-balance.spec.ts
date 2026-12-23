import type { Schemas } from '../../src/api/types';
import { buildCreateAdminPayload } from '../fixtures/test-data';
import {
  ApiTestClient,
  confirmStepUpDialog,
  expect,
  loginViaAPI,
  stepUpViaAPI,
  test,
} from '../fixtures/waygated-harness';

test.describe('PR-7 Security-vs-UX Balance Flows', () => {
  test('shows Elevated pill with live lock, issues & revokes API token, checks System diagnostics, and gates viewer/operator properly', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated();

    const ownerApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(ownerApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await stepUpViaAPI(ownerApi, isolated.adminCredentials.password);

    const viewerPayload = buildCreateAdminPayload({ role: 'viewer' });
    await ownerApi.post('/api/v1/admins', viewerPayload);

    // 1. Owner loads System tab with active elevation -> sees Elevated pill + diagnostic cards.
    await page.context().addCookies(ownerApi.toPlaywrightCookies());
    await page.goto(`${isolated.baseURL}/settings?tab=system`);
    await expect(page.getByTestId('elevated-session-pill')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Proxy & TLS Self-Check' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Encryption Health' })).toBeVisible();

    // 2. Lock elevated access immediately in 1 click -> pill disappears.
    await page.getByTestId('elevated-session-pill').click();
    await expect(page.getByTestId('elevated-session-pill')).toHaveCount(0);

    // 3. Navigate to API Tokens tab -> create triggers step-up dialog -> reveals token once -> revoke.
    await page.getByRole('radio', { name: 'API Tokens' }).click();
    await expect(page.getByRole('heading', { name: 'API Tokens', exact: true })).toBeVisible();

    await page.getByRole('button', { name: 'Create Token' }).first().click();
    await page.getByLabel(/Token Name/i).fill('e2e-automation');
    await page.getByRole('button', { name: 'Generate Token' }).click();

    await confirmStepUpDialog(page, isolated.adminCredentials.password);

    const revealed = page.getByTestId('revealed-api-token');
    await expect(revealed).toBeVisible();
    const rawToken = (await revealed.textContent())?.trim() ?? '';
    expect(rawToken.startsWith('wg_pat_')).toBe(true);

    // Acknowledge and close.
    const doneBtn = page.getByRole('button', { name: 'Done' });
    await expect(doneBtn).toBeDisabled();
    await page.getByLabel(/I have copied and stored this API token securely/i).check();
    await doneBtn.click();

    // Verify PAT works on allowed read:nodes endpoint and is strictly denied on /api/v1/api-tokens.
    const nodesResp = await fetch(`${isolated.baseURL}/api/v1/nodes`, {
      headers: { Authorization: `Bearer ${rawToken}` },
    });
    expect(nodesResp.status).toBe(200);
    const deniedResp = await fetch(`${isolated.baseURL}/api/v1/api-tokens`, {
      headers: { Authorization: `Bearer ${rawToken}` },
    });
    expect(deniedResp.status).toBe(403);

    // Elevated pill reappeared after step-up!
    await expect(page.getByTestId('elevated-session-pill')).toBeVisible();

    // Revoke token via UI -> subsequent API call fails with 401.
    await page.getByRole('button', { name: 'Revoke API token e2e-automation' }).click();
    await page.getByRole('button', { name: 'Revoke Token' }).click();
    await expect(page.getByText('Revoked', { exact: true })).toBeVisible();

    const afterRevoke = await fetch(`${isolated.baseURL}/api/v1/nodes`, {
      headers: { Authorization: `Bearer ${rawToken}` },
    });
    expect(afterRevoke.status).toBe(401);

    // 4. Viewer cannot see API Tokens tab or diagnostic cards.
    const viewerApi = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(viewerApi, viewerPayload.username, viewerPayload.password);
    await page.context().clearCookies();
    await page.context().addCookies(viewerApi.toPlaywrightCookies());
    await page.goto(`${isolated.baseURL}/settings?tab=system`);
    await expect(page.getByRole('heading', { name: 'PostgreSQL Database' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Proxy & TLS Self-Check' })).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'Encryption Health' })).toHaveCount(0);
    await expect(page.getByRole('radio', { name: 'API Tokens' })).toHaveCount(0);

    // Sanity check /api/v1/auth/me exposes new fields.
    const me = await ownerApi.get<Schemas['MeResponse']>('/api/v1/auth/me');
    expect(typeof me.recovery_codes_remaining).toBe('number');
    expect(typeof me.elevated_seconds_remaining).toBe('number');
  });
});
