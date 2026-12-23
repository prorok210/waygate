import { buildCreateAdminPayload } from '../fixtures/test-data';
import {
  ApiTestClient,
  confirmStepUpDialog,
  dismissAllToasts,
  expect,
  expectToast,
  loginViaAPI,
  test,
} from '../fixtures/waygated-harness';

test.describe('Outbound Event Webhooks (Settings -> Integrations)', () => {
  test('creates, reveals secret once, edits, toggles, tests, inspects deliveries, rotates secret, deletes, and gates non-owners', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    try {
      await page.context().addCookies(api.toPlaywrightCookies());

      // 1. Navigate to Settings -> Integrations -> Event Webhooks.
      await page.goto('/settings?tab=integrations');
      await page.getByRole('radio', { name: 'Event Webhooks' }).click();
      await expect(page.getByRole('heading', { name: 'Outbound Event Webhooks', exact: true })).toBeVisible();
      await expect(page.getByText('No outbound webhooks yet')).toBeVisible();

      // 2. Client validation rejects http:// URLs before submit.
      await page.getByRole('button', { name: 'Add Webhook' }).first().click();
      await page.getByLabel(/Name/i).fill('e2e-ops-hook');
      await page.getByLabel(/Endpoint URL/i).fill('http://hooks.example.com/insecure');
      await page.getByRole('button', { name: 'Create Webhook' }).click();
      await expect(page.getByText('Endpoint URL must start with https://.')).toBeVisible();

      // 3. Valid HTTPS webhook triggers step-up dialog and reveals one-time secret.
      await page.getByLabel(/Endpoint URL/i).fill('https://hooks.example.com/waygate');
      await page.getByRole('button', { name: 'Create Webhook' }).click();
      await confirmStepUpDialog(page, harness.adminPassword);

      const revealed = page.getByTestId('revealed-webhook-secret');
      await expect(revealed).toBeVisible();
      const initialSecret = (await revealed.textContent())?.trim() ?? '';
      expect(initialSecret.startsWith('whsec_')).toBe(true);

      const doneBtn = page.getByRole('button', { name: 'Done' });
      await expect(doneBtn).toBeDisabled();
      await page.getByLabel(/I have stored this signing secret securely/i).check();
      await doneBtn.click();
      await expect(revealed).toHaveCount(0);
      await dismissAllToasts(page);
      await expect(page.getByText('e2e-ops-hook', { exact: true })).toBeVisible();

      // 4. Confirm GET /api/v1/webhooks never leaks the plaintext secret.
      const listResp = await api.get<{ items: Array<{ id: number; name: string }> }>('/api/v1/webhooks');
      expect(JSON.stringify(listResp)).not.toContain(initialSecret);
      const createdWebhook = listResp.items.find((w) => w.name === 'e2e-ops-hook');
      expect(createdWebhook).toBeTruthy();

      // 5. Edit webhook and verify persistence across reload.
      await page.getByRole('button', { name: 'Edit e2e-ops-hook' }).click();
      await page.getByLabel(/Timeout/i).fill('15');
      await page.getByLabel('user.created').check();
      await page.getByRole('button', { name: 'Save Changes' }).click();
      await expectToast(page, /Webhook updated/i);
      await dismissAllToasts(page);

      await page.reload();
      await page.getByRole('radio', { name: 'Event Webhooks' }).click();
      await page.getByRole('button', { name: 'Edit e2e-ops-hook' }).click();
      await expect(page.getByLabel(/Timeout/i)).toHaveValue('15');
      await expect(page.getByLabel('user.created')).toBeChecked();
      await page.getByRole('button', { name: 'Cancel' }).click();

      // 6. Toggle enabled switch off and back on.
      const toggle = page.getByRole('switch', { name: 'Toggle webhook e2e-ops-hook' });
      await expect(toggle).toBeChecked();
      await toggle.click();
      await expect(toggle).not.toBeChecked();
      await toggle.click();
      await expect(toggle).toBeChecked();
      await dismissAllToasts(page);

      // 7. Trigger test delivery and inspect it in the Delivery History drawer.
      await page.getByRole('button', { name: 'Send Test for e2e-ops-hook' }).click();
      await expectToast(page, /Test delivery/i);
      await dismissAllToasts(page);

      await page.getByRole('button', { name: 'Deliveries for e2e-ops-hook' }).click();
      await expect(page.getByRole('heading', { name: 'Delivery History' })).toBeVisible();
      await expect(page.getByText('webhook.test', { exact: true })).toBeVisible();
      await page.getByRole('button', { name: 'Close dialog' }).click();

      // 8. Rotate signing secret -> verify new secret differs from initial.
      await page.getByRole('button', { name: 'Rotate Secret for e2e-ops-hook' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Rotate Secret' }).click();
      const rotatedEl = page.getByTestId('revealed-webhook-secret');
      await expect(rotatedEl).toBeVisible();
      const rotatedSecret = (await rotatedEl.textContent())?.trim() ?? '';
      expect(rotatedSecret.startsWith('whsec_')).toBe(true);
      expect(rotatedSecret).not.toBe(initialSecret);
      await page.getByLabel(/I have stored this signing secret securely/i).check();
      await page.getByRole('button', { name: 'Done' }).click();
      await dismissAllToasts(page);

      // 9. Delete webhook via confirmation dialog.
      await page.getByRole('button', { name: 'Delete e2e-ops-hook' }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Webhook' }).click();
      await expectToast(page, /Webhook deleted/i);
      await expect(page.getByText('No outbound webhooks yet')).toBeVisible();

      // 10. Non-owner (operator) cannot see Event Webhooks segment or query API.
      const opPayload = buildCreateAdminPayload({ role: 'operator' });
      const createdOp = await api.post<{ id: number }>('/api/v1/admins', opPayload);
      try {
        const opApi = new ApiTestClient(harness.baseURL);
        await loginViaAPI(opApi, opPayload.username, opPayload.password);
        await page.context().clearCookies();
        await page.context().addCookies(opApi.toPlaywrightCookies());

        await page.goto('/settings?tab=integrations');
        await expect(page.getByRole('radio', { name: 'Event Webhooks' })).toHaveCount(0);

        await page.goto('/settings?tab=integrations&section=webhooks');
        await expect(page.getByText('Owner Access Required')).toBeVisible();

        const denied = await fetch(`${harness.baseURL}/api/v1/webhooks`, {
          headers: {
            Cookie: opApi
              .toPlaywrightCookies()
              .map((c) => `${c.name}=${c.value}`)
              .join('; '),
          },
        });
        expect(denied.status).toBe(403);
      } finally {
        await api.delete(`/api/v1/admins/${createdOp.id}`);
      }
    } finally {
      const leftover = await api.get<{ items: Array<{ id: number }> }>('/api/v1/webhooks').catch(() => null);
      for (const hook of leftover?.items ?? []) {
        await api.delete(`/api/v1/webhooks/${hook.id}`).catch(() => undefined);
      }
      await api.post('/api/v1/auth/step-up/lock', {}).catch(() => undefined);
    }
  });
});
