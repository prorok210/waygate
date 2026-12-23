import type { Page } from '@playwright/test';
import { selectRadixOption } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page, allowExpected400Preview = false): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return;
    if (
      allowExpected400Preview &&
      msg.text().includes('status of 400') &&
      msg.location().url.includes('/config/preview')
    ) {
      return;
    }
    consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

test.describe('Xray TLS/CDN Security Modes & XHTTP Split (#260)', () => {
  test.setTimeout(90_000);

  test('configures TLS 1.3 + CDN + XHTTP Split (explicit and managed node), previews all subscription formats, and persists to read-only Core tab', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const primaryNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('tls-origin'),
      public_domain: 'origin-eu.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const downloadNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('split-dl'),
      public_domain: 'dl-node.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
    });
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('tls-split-chain'),
      label: 'EU TLS Edge',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [{ kind: 'node', node_id: primaryNode.id }],
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${primaryNode.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();

    // Open Primary inbound drawer and switch Security Mode -> TLS 1.3
    await page.getByTestId('xray-inbound-edit-primary').click();
    const drawer = page.getByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();

    await drawer.getByRole('radio', { name: 'TLS 1.3' }).click();
    await expect(drawer.getByLabel(/TLS Certificate Path/i)).toBeVisible();
    await expect(drawer.getByLabel(/SpiderX/i)).toHaveCount(0);

    // Client-side fail-closed validation blocks applying when cert path is empty
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();
    await expect(drawer.getByText(/TLS Certificate Path is required/i)).toBeVisible();

    // Fill TLS 1.3 + CDN + XHTTP Host fields
    await drawer.getByLabel(/XHTTP Host/i).fill('cdn-http.example.com');
    await drawer.getByLabel(/TLS Certificate Path/i).fill('/etc/ssl/certs/waygate.pem');
    await drawer.getByLabel(/TLS Private Key Path/i).fill('/etc/ssl/private/waygate.key');
    await drawer.getByLabel(/^TLS SNI$/i).fill('origin-tls.example.com');

    const advSecurity = drawer.getByTestId('xray-inbound-advanced-security');
    await advSecurity.locator('summary').click();
    await drawer.getByLabel(/CDN \/ Public Host/i).fill('edge-cdn.example.com');
    await drawer.getByLabel(/External Port/i).fill('443');
    await drawer.getByTestId('tls-alpn-h2').click();
    await drawer.getByTestId('tls-alpn-http/1.1').click();
    await drawer.getByRole('switch', { name: /Reject Unknown SNI/i }).click();

    // Enable XHTTP Split in explicit mode
    const splitDetails = drawer.getByTestId('xray-inbound-split-details');
    await splitDetails.locator('summary').click();
    await drawer.getByRole('switch', { name: /Enable XHTTP Split/i }).click();
    await expect(drawer.getByTestId('xray-split-download-panel')).toBeVisible();
    await drawer.getByLabel(/Download Address/i).fill('dl-cdn.example.com');
    await drawer.getByLabel(/Download Port/i).fill('443');
    await drawer.getByLabel(/Download SNI/i).fill('dl-cdn.example.com');
    await drawer.getByTestId('split-alpn-h2').click();

    await page.getByTestId('xray-inbound-drawer-apply-btn').click();
    await expect(drawer).toHaveCount(0);

    // Open Preview dialog and inspect real backend config.json + all 4 subscription formats
    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    await expect(previewView).toBeVisible();

    const codeBlock = previewView.getByTestId('node-config-preview-code');
    await expect(codeBlock).toContainText('"security": "tls"');
    await expect(codeBlock).toContainText('/etc/ssl/certs/waygate.pem');
    await expect(codeBlock).toContainText('"rejectUnknownSni": true');
    await expect(codeBlock).toContainText('"host": "cdn-http.example.com"');

    await previewView.getByRole('tab', { name: 'VLESS' }).click();
    await expect(previewView.getByText('1 endpoint(s)')).toBeVisible();
    await expect(codeBlock).toContainText('edge-cdn.example.com:443');
    await expect(codeBlock).toContainText('security=tls');
    await expect(codeBlock).toContainText('sni=origin-tls.example.com');
    await expect(codeBlock).toContainText('downloadSettings');

    await previewView.getByRole('tab', { name: 'Clash' }).click();
    await expect(codeBlock).toContainText('tls: true');
    await expect(codeBlock).toContainText('download-settings');
    await expect(codeBlock).toContainText('dl-cdn.example.com');

    await previewView.getByRole('tab', { name: 'Sing-box' }).click();
    await expect(codeBlock).toContainText('"outbounds"');
    await expect(codeBlock).not.toContainText('"type": "vless"');
    await expect(codeBlock).not.toContainText('origin-tls.example.com');

    await previewView.getByRole('tab', { name: 'Xray JSON' }).click();
    await expect(codeBlock).toContainText('"tlsSettings"');
    await expect(codeBlock).toContainText('"downloadSettings"');
    await expect(codeBlock).toContainText('dl-cdn.example.com');

    await previewView.getByRole('button', { name: /Close/i }).click();
    await expect(previewView).toHaveCount(0);

    // Save & Apply -> navigates to read-only Core tab with persisted TLS + CDN + Split specs
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${primaryNode.id}\\?tab=core`));

    await expect(page.getByRole('heading', { level: 3, name: 'Client Inbounds' })).toBeVisible();
    await expect(page.getByText('TLS 1.3', { exact: true })).toBeVisible();
    await expect(page.getByText('origin-tls.example.com')).toBeVisible();

    await page.getByTestId('node-spec-inbound-details-primary').click();
    const detailDrawer = page.getByTestId('node-inbound-detail-drawer');
    await expect(detailDrawer).toBeVisible();
    await expect(detailDrawer.getByText('/etc/ssl/certs/waygate.pem')).toBeVisible();
    await expect(detailDrawer.getByText('origin-tls.example.com')).toBeVisible();
    await expect(detailDrawer.getByText('h2, http/1.1')).toBeVisible();
    await expect(detailDrawer.getByText('edge-cdn.example.com:443')).toBeVisible();
    await expect(detailDrawer.getByText('cdn-http.example.com')).toBeVisible();
    await expect(detailDrawer.getByText(/dl-cdn\.example\.com:443/)).toBeVisible();

    // Switch XHTTP Split to Managed cluster node mode and verify resolution against real cluster node
    await page.goto(`/nodes/${primaryNode.id}/core/edit`);
    await page.getByTestId('xray-inbound-edit-primary').click();
    const drawer2 = page.getByTestId('xray-inbound-drawer-form');
    await expect(drawer2.getByTestId('xray-split-download-panel')).toBeVisible();
    await selectRadixOption(page, drawer2.getByLabel(/Split download target source/i), 'node');
    await selectRadixOption(page, drawer2.getByLabel(/Download Node/i), String(downloadNode.id));
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();

    await page.getByTestId('workbench-preview-btn').click();
    const previewView2 = page.getByTestId('node-config-preview-view');
    await previewView2.getByRole('tab', { name: 'Xray JSON' }).click();
    await expect(previewView2.getByTestId('node-config-preview-code')).toContainText('"downloadSettings"');
    await expect(previewView2.getByTestId('node-config-preview-code')).toContainText('dl-node.example.com');
    await previewView2.getByRole('button', { name: /Close/i }).click();

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${primaryNode.id}\\?tab=core`));
    await page.getByTestId('node-spec-inbound-details-primary').click();
    const detailDrawer2 = page.getByTestId('node-inbound-detail-drawer');
    await expect(detailDrawer2).toBeVisible();
    await expect(detailDrawer2.getByText(`Node ${downloadNode.name}`)).toBeVisible();

    assertNoErrors();
  });

  test('enforces None (Loopback) Vision & SSRF guards and publishes external TLS in subscriptions while binding loopback', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page, true);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('cf-loopback'),
      public_domain: 'cf-tunnel.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('loopback-chain'),
      label: 'CF Loopback Edge',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [{ kind: 'node', node_id: node.id }],
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${node.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();

    await page.getByTestId('xray-inbound-edit-primary').click();
    const drawer = page.getByTestId('xray-inbound-drawer-form');
    await drawer.getByRole('radio', { name: 'None (Loopback)' }).click();
    await expect(drawer.getByText(/Loopback-only plaintext listener/i)).toBeVisible();

    // Vision + none shows inline error banner and blocks applying
    await selectRadixOption(page, drawer.getByLabel('Client Transport'), 'vision');
    await expect(drawer.getByText(/VLESS Vision requires TLS or REALITY/i)).toBeVisible();
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();
    await expect(drawer.getByText(/cannot be combined with loopback security mode/i)).toBeVisible();

    // Switch back to XHTTP + ::1 loopback; verify backend rejects private RFC 1918 split address
    await selectRadixOption(page, drawer.getByLabel('Client Transport'), 'xhttp');
    await selectRadixOption(page, drawer.getByLabel(/Loopback Listen Address/i), '::1');
    await drawer.getByTestId('xray-inbound-split-details').locator('summary').click();
    await drawer.getByRole('switch', { name: /Enable XHTTP Split/i }).click();
    await drawer.getByLabel(/Download Address/i).fill('10.250.0.99');
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();

    await page.getByTestId('workbench-preview-btn').click();
    await expect(page.getByText(/private|disallowed|loopback|public/i).first()).toBeVisible();
    const closePreviewBtn = page
      .getByTestId('node-config-preview-view')
      .getByRole('button', { name: /Close/i });
    if (await closePreviewBtn.isVisible().catch(() => false)) {
      await closePreviewBtn.click();
    }

    // Disable split, set explicit CDN host, preview loopback listen + external TLS VLESS link
    await page.getByTestId('xray-inbound-edit-primary').click();
    const drawer2 = page.getByTestId('xray-inbound-drawer-form');
    await drawer2.getByRole('switch', { name: /Enable XHTTP Split/i }).click();
    await drawer2.getByLabel(/CDN \/ Public Host/i).fill('edge-proxy.example.com');
    await drawer2.getByLabel(/External Port/i).fill('443');
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();

    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    const codeBlock = previewView.getByTestId('node-config-preview-code');
    await expect(codeBlock).toContainText('"listen": "::1"');
    await expect(codeBlock).toContainText('"security": "none"');

    await previewView.getByRole('tab', { name: 'VLESS' }).click();
    await expect(codeBlock).toContainText('edge-proxy.example.com:443');
    await expect(codeBlock).toContainText('security=tls');
    await expect(codeBlock).not.toContainText('::1');

    await previewView.getByRole('button', { name: /Close/i }).click();

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));
    await expect(page.getByText('None (Loopback)')).toBeVisible();
    await page.getByTestId('node-spec-inbound-details-primary').click();
    const loopbackDrawer = page.getByTestId('node-inbound-detail-drawer');
    await expect(loopbackDrawer).toBeVisible();
    await expect(loopbackDrawer.getByText('[::1]:8443')).toBeVisible();
    await expect(loopbackDrawer.getByText('edge-proxy.example.com:443')).toBeVisible();

    assertNoErrors();
  });
});
