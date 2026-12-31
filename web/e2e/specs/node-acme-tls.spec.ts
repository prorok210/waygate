import type { Page } from '@playwright/test';
import { selectRadixOption } from '../fixtures/radix-select';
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

    const dnsProv = await apiSeed.createProvider(api, {
      name: uniqueSuffix('cf-acme'),
      kind: 'cloudflare',
      config: { api_token: 'cf-e2e-token', zone_id: 'zone-e2e-1' },
    });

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

    await page.getByRole('button', { name: 'Apply Now' }).click();
    await expect(page.getByText('Saved Without Live Apply')).toBeVisible({ timeout: 20_000 });

    await page.goto(`/nodes/${node.id}`);
    const compactRow = page.getByTestId('node-tls-certs-compact-row');
    await expect(compactRow).toBeVisible();
    await expect(compactRow.getByText('tls-edge.example.com')).toBeVisible();
    await compactRow.getByRole('button', { name: /tls-edge\.example\.com/i }).click();

    const card = page.getByTestId('node-tls-certs-card');
    await expect(card).toBeVisible();
    await expect(card.getByText('tls-edge.example.com')).toBeVisible();
    await expect(card.getByText('Error', { exact: true })).toBeVisible();
    const reissueBtn = card.getByRole('button', { name: /Retry issuance|Renew now|Force reissue/i });
    await expect(reissueBtn).toBeVisible();
    await reissueBtn.click();
    const confirmDialog = page.getByRole('alertdialog');
    await expect(confirmDialog).toContainText(/restarts the active proxy core/i);
    await confirmDialog.getByRole('button', { name: 'Cancel' }).click();
  });

  test('configures Managed ACME TLS on sing-box hysteria2 inbound, shows UDP ALPN notice, rejects invalid payloads, and renders cert chip + drawer on Overview', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();

    const dnsProv = await apiSeed.createProvider(api, {
      name: uniqueSuffix('cf-sb-acme'),
      kind: 'cloudflare',
      config: { api_token: 'cf-e2e-token', zone_id: 'zone-e2e-sb' },
    });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-acme-node'),
      core_type: 'singbox',
      public_domain: 'sb-edge.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      dns_provider_id: dnsProv.id,
      dns_provider_meta: { zone_id: 'zone-e2e-sb', zone_name: 'example.com' },
    });

    // Fail-closed backend guards for sing-box managed_acme.
    await expect(
      api.put(`/api/v1/nodes/${node.id}/config`, {
        core_type: 'singbox',
        config_mode: 'managed',
        core_config: {
          client_inbounds: [
            {
              tag: 'hy2-bad-zone',
              protocol: 'hysteria2',
              port: 443,
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'dns01',
              tls_sni: 'evil.outside.invalid',
            },
          ],
        },
        apply: false,
      }),
    ).rejects.toMatchObject({ status: 400 });

    await expect(
      api.put(`/api/v1/nodes/${node.id}/config`, {
        core_type: 'singbox',
        config_mode: 'managed',
        core_config: {
          client_inbounds: [
            {
              tag: 'hy2-mixed',
              protocol: 'hysteria2',
              port: 443,
              tls_cert_source: 'managed_acme',
              tls_cert_file: '/etc/sing-box/cert.pem',
            },
          ],
        },
        apply: false,
      }),
    ).rejects.toMatchObject({ status: 400 });

    await page.route('**/api/v1/providers/zones', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          items: [{ id: 'zone-e2e-sb', name: 'example.com', status: 'active' }],
        }),
      });
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${node.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure sing-box' })).toBeVisible();

    await page.getByTestId('singbox-add-inbound-btn').click();
    const drawer = page.getByTestId('singbox-inbound-drawer-form');
    await expect(drawer).toBeVisible();

    await drawer.getByRole('radio', { name: 'Managed ACME' }).click();
    await expect(drawer.getByLabel(/TLS Certificate Path/i)).toHaveCount(0);
    await expect(drawer.getByTestId('singbox-inbound-tls-acme-zone-picker')).toBeVisible();

    // Switching challenge to TLS-ALPN-01 on UDP Hysteria2 shows the UDP/TCP-443 notice.
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /ACME Challenge/i }), 'tls_alpn01');
    await expect(drawer.getByText(/This inbound runs over UDP/i)).toBeVisible();

    // Switch back to DNS-01 and set a subdomain within the bound zone.
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /ACME Challenge/i }), 'dns01');
    await drawer.getByRole('textbox', { name: 'Certificate Domain' }).fill('hy2-edge');
    await expect(drawer.getByText('Issued certificate domain: hy2-edge.example.com')).toBeVisible();

    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(drawer).toBeHidden();
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toContainText('ACME');

    await page.getByRole('button', { name: 'Apply Now' }).click();
    await expect(page.getByText('Saved Without Live Apply')).toBeVisible({ timeout: 20_000 });

    // Bind a chain to hy2-8443 so rendered sing-box JSON emits the inbound listener.
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('sb-acme-hy2'),
      label: 'Hy2 ACME',
      entry_port: 0,
      client_inbound_tag: 'hy2-8443',
      enabled: true,
      egress_mode: 'direct',
      hops: [{ kind: 'node', node_id: node.id }],
    });

    // Preview confirms managed PEM path and SNI propagate into rendered sing-box JSON.
    await page.goto(`/nodes/${node.id}/core/edit`);
    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    await expect(previewView).toBeVisible();
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText(
      '"server_name": "hy2-edge.example.com"',
    );
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText(
      'hy2-edge.example.com.crt',
    );
    await previewView.getByRole('button', { name: /Close/i }).click();
    await expect(previewView).toHaveCount(0);

    await page.goto(`/nodes/${node.id}?tab=core`);
    await expect(page.getByTestId('singbox-spec-inbound-hy2-8443')).toContainText('ACME');
    await page.getByTestId('singbox-spec-inbound-hy2-8443').click();
    await expect(page.getByTestId('node-singbox-inbound-detail-drawer')).toContainText(
      'managed_acme (dns01)',
    );
    await page.keyboard.press('Escape');

    await page.locator('#node-tab-overview').click();
    const compactRow = page.getByTestId('node-tls-certs-compact-row');
    await expect(compactRow).toBeVisible();
    await expect(compactRow.getByText('hy2-edge.example.com')).toBeVisible();
    await compactRow.getByRole('button', { name: /hy2-edge\.example\.com/i }).click();

    const card = page.getByTestId('node-tls-certs-card');
    await expect(card).toBeVisible();
    await expect(card.getByText('hy2-edge.example.com')).toBeVisible();
    await expect(card.getByText('DNS-01')).toBeVisible();
    await expect(card.getByRole('button', { name: /Retry issuance|Renew now|Force reissue/i })).toBeVisible();
  });
});
