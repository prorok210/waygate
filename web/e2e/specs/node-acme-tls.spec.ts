import type { Page } from '@playwright/test';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

test.describe('Managed ACME TLS Certificates (#273)', () => {
  test.setTimeout(90_000);

  test('toggles Managed ACME in Xray workbench with zone-bound picker, rejects unowned domain, and displays card on Core tab', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();

    const dnsProv = (await api.post('/api/v1/providers', {
      name: uniqueSuffix('cf-acme'),
      kind: 'cloudflare',
      config: { api_token: 'cf-e2e-token', zone_id: 'zone-e2e-1' },
    })) as { id: number };

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('acme-tls-node'),
      public_domain: 'acme-edge.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      dns_provider_id: dnsProv.id,
      dns_provider_meta: { zone_id: 'zone-e2e-1', zone_name: 'example.com' },
    });

    // Backend fails closed when attempting to save a domain outside the bound zone.
    await expect(
      api.put(`/api/v1/nodes/${node.id}/config`, {
        core_type: 'xray',
        config_mode: 'managed',
        core_config: {
          client_transport: 'xhttp',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_acme_challenge: 'dns01',
          tls_sni: 'evil.outside.invalid',
        },
        apply: false,
      }),
    ).rejects.toMatchObject({ status: 400 });

    await page.route('**/api/v1/providers/zones', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          items: [
            { id: 'zone-e2e-1', name: 'example.com', status: 'active' },
            { id: 'zone-e2e-2', name: 'edge.example.com', status: 'active' },
          ],
        }),
      });
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${node.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();

    await page.getByTestId('xray-inbound-edit-primary').click();
    const drawer = page.getByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();

    await drawer.getByRole('radio', { name: 'TLS 1.3' }).click();
    await expect(drawer.getByLabel(/TLS Certificate Path/i)).toBeVisible();

    await drawer.getByRole('radio', { name: 'Managed ACME' }).click();
    await expect(drawer.getByLabel(/TLS Certificate Path/i)).toHaveCount(0);
    await expect(drawer.getByRole('combobox', { name: /ACME Challenge/i })).toBeVisible();
    await expect(drawer.getByTestId('xray-inbound-tls-acme-zone-picker')).toBeVisible();
    await expect(drawer.getByText('Issued certificate domain: acme-edge.example.com')).toBeVisible();

    await drawer.getByRole('textbox', { name: 'Certificate Domain' }).fill('tls-edge');
    await expect(drawer.getByText('Issued certificate domain: tls-edge.example.com')).toBeVisible();

    await page.getByTestId('xray-inbound-drawer-apply-btn').click();
    await expect(drawer).toBeHidden();

    // Preview confirms Managed ACME SNI propagates into rendered client Xray JSON config.
    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    await expect(previewView).toBeVisible();
    await previewView.getByRole('tab', { name: 'Xray JSON' }).click();
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText(
      '"serverName": "tls-edge.example.com"',
    );
    await previewView.getByRole('button', { name: /Close/i }).click();
    await expect(previewView).toHaveCount(0);

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page.getByText('Saved Without Live Apply')).toBeVisible({ timeout: 20_000 });

    await page.goto(`/nodes/${node.id}?tab=core`);
    const card = page.getByTestId('node-tls-certs-card');
    await expect(card).toBeVisible();
    await expect(card.getByText('tls-edge.example.com')).toBeVisible();
    await expect(card.getByText('Error', { exact: true })).toBeVisible();
    await expect(card.getByRole('button', { name: /Renew|Reissue/i })).toBeVisible();
  });
});
