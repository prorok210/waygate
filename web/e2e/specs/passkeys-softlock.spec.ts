import type { Schemas } from '../../src/api/types';
import {
  ApiTestClient,
  confirmStepUpDialog,
  expect,
  expectToast,
  loginViaAPI,
  test,
} from '../fixtures/waygated-harness';

test.describe('PR-9 Passkeys / WebAuthn & Soft Lock Re-Auth Modal', () => {
  test('registers passkey, unlocks Soft Lock preserving unsaved draft, signs in passwordlessly, and deletes with 1-touch passkey step-up', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const isolated = await startIsolated({ withPasskeys: true });
    const localhostBase = `http://localhost:${isolated.metadata.adminPort}`;

    // Attach Chrome DevTools Protocol virtual CTAP2 resident-key authenticator.
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', {
      options: {
        protocol: 'ctap2',
        transport: 'internal',
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    });

    // 1. Log in as primary owner on localhost origin and open /account.
    const browserApi = new ApiTestClient(localhostBase);
    await loginViaAPI(browserApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await page.context().addCookies(browserApi.toPlaywrightCookies());
    await page.goto(`${localhostBase}/account`);
    await expect(page.getByRole('heading', { name: 'Passkeys (FIDO2 / WebAuthn)' })).toBeVisible();

    // 2. Register a passkey (triggers StepUpDialog first).
    await page.getByLabel('Passkey Label').fill('E2E Virtual Key');
    await page.getByRole('button', { name: 'Add Passkey' }).click();
    await confirmStepUpDialog(page, isolated.adminCredentials.password);

    await expectToast(page, 'Passkey added');
    await expect(page.getByText('E2E Virtual Key', { exact: true })).toBeVisible();
    await expect(page.getByText('Device-bound', { exact: true })).toBeVisible();

    // 3. Enter an unsaved draft inside Change Password form on /account.
    const currentPwdInput = page.locator('#account-current-password');
    await currentPwdInput.fill('unsaved-draft-value');
    await expect(currentPwdInput).toHaveValue('unsaved-draft-value');

    // 4. Revoke browser session from a separate API session -> triggers 401 via UI action.
    const externalApi = new ApiTestClient(localhostBase);
    await loginViaAPI(externalApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    await externalApi.post('/api/v1/auth/sessions/revoke-others', {});

    // Trigger authenticated API call through the SPA client to open SoftLockDialog.
    await page.getByRole('button', { name: 'Remove passkey E2E Virtual Key' }).click();
    await page.getByRole('button', { name: 'Remove Passkey' }).click();

    await expect(page.getByRole('heading', { name: 'Session Locked' })).toBeVisible();
    // Unsaved draft stays mounted under the blurred Soft Lock overlay.
    await expect(currentPwdInput).toHaveValue('unsaved-draft-value');

    // 5. Unlock Soft Lock in 1 click using the registered Passkey!
    await page.getByRole('button', { name: 'Verify with Passkey' }).click();
    await expect(page.getByRole('heading', { name: 'Session Locked' })).toHaveCount(0);
    await expect(currentPwdInput).toHaveValue('unsaved-draft-value');

    // 6. Verify passwordless sign-in from /login works cleanly.
    await page.context().clearCookies();
    await page.goto(`${localhostBase}/login`);
    const passkeySignInBtn = page.getByRole('button', { name: 'Sign in with Passkey' });
    await expect(passkeySignInBtn).toBeVisible();
    await passkeySignInBtn.click();
    await expect(page).toHaveURL(`${localhostBase}/`);

    // 7. Passwordless UV=true passkey sign-in grants an immediate step-up grace window (no double prompt).
    const meAfterPasskeyLogin = await page.evaluate(async () => {
      const res = await fetch('/api/v1/auth/me', { credentials: 'include' });
      return { status: res.status, body: (await res.json()) as { elevated_seconds_remaining?: number } };
    });
    expect(meAfterPasskeyLogin.status).toBe(200);
    expect(meAfterPasskeyLogin.body.elevated_seconds_remaining ?? 0).toBeGreaterThan(0);

    // Explicitly lock step-up so we still verify 1-touch passkey re-elevation when removing a passkey.
    const lockStatus = await page.evaluate(async () => {
      const match = document.cookie.match(/(?:^|;\s*)waygate_csrf=([^;]+)/);
      const csrf = match?.[1] ? decodeURIComponent(match[1]) : '';
      const res = await fetch('/api/v1/auth/step-up/lock', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json', 'X-Waygate-CSRF': csrf },
        body: '{}',
      });
      return res.status;
    });
    expect(lockStatus).toBe(200);

    await page.goto(`${localhostBase}/account`);
    await expect(page.getByText('E2E Virtual Key', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Remove passkey E2E Virtual Key' }).click();
    await page.getByRole('button', { name: 'Remove Passkey' }).click();

    await expect(page.getByRole('heading', { name: 'Confirm Operator Identity' })).toBeVisible();
    await page.getByRole('button', { name: 'Verify with Passkey' }).click();
    await expectToast(page, 'Passkey removed');
    await expect(page.getByText('No passkeys registered')).toBeVisible();

    // Sanity check /api/v1/auth/me exposes passkeys_enabled and updated passkeys_count = 0.
    const checkApi = new ApiTestClient(localhostBase);
    await loginViaAPI(checkApi, isolated.adminCredentials.username, isolated.adminCredentials.password);
    const me = await checkApi.get<Schemas['MeResponse']>('/api/v1/auth/me');
    expect(me.passkeys_enabled).toBe(true);
    expect(me.passkeys_count).toBe(0);
  });
});
