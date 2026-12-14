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

    // Switch Security Mode -> TLS 1.3
    await page.getByRole('radio', { name: 'TLS 1.3' }).click();
    await expect(page.locator('#core-xray-tls-cert-file')).toBeVisible();
    await expect(page.locator('#core-xray-spider-x')).toHaveCount(0);

    // Client-side fail-closed validation blocks Save when cert path is empty
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page.getByText(/TLS Certificate Path is required/i)).toBeVisible();

    // Fill TLS 1.3 + CDN + XHTTP Host fields
    await page.locator('#core-xray-tls-cert-file').fill('/etc/ssl/certs/waygate.pem');
    await page.locator('#core-xray-tls-key-file').fill('/etc/ssl/private/waygate.key');
    await page.locator('#core-xray-cdn-host').fill('edge-cdn.example.com');
    await page.locator('#core-xray-cdn-port').fill('443');
    await page.locator('#core-xray-tls-sni').fill('origin-tls.example.com');
    await page.locator('#core-xray-xhttp-host').fill('cdn-http.example.com');
    await page.getByTestId('tls-alpn-h2').click();
    await page.getByTestId('tls-alpn-http/1.1').click();
    await page.locator('#core-xray-tls-reject-unknown-sni').click();

    // Enable XHTTP Split in explicit mode
    await page.locator('#core-xray-xhttp-split-enabled').click();
    await expect(page.getByTestId('xray-split-download-panel')).toBeVisible();
    await page.locator('#core-xray-split-address').fill('dl-cdn.example.com');
    await page.locator('#core-xray-split-port').fill('443');
    await page.locator('#core-xray-split-sni').fill('dl-cdn.example.com');
    await page.getByTestId('split-alpn-h2').click();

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
    await expect(codeBlock).toContainText('"tls"');
    await expect(codeBlock).toContainText('"server_name": "origin-tls.example.com"');
    await expect(codeBlock).toContainText('"alpn"');

    await previewView.getByRole('tab', { name: 'Xray JSON' }).click();
    await expect(codeBlock).toContainText('"tlsSettings"');
    await expect(codeBlock).toContainText('"downloadSettings"');
    await expect(codeBlock).toContainText('dl-cdn.example.com');

    await previewView.getByRole('button', { name: /Close/i }).click();
    await expect(previewView).toHaveCount(0);

    // Save & Apply -> navigates to read-only Core tab with persisted TLS + CDN + Split specs
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${primaryNode.id}\\?tab=core`));

    await expect(page.getByText('Security & Inbound Ports')).toBeVisible();
    await expect(page.getByText('TLS 1.3', { exact: true })).toBeVisible();
    await expect(page.getByText('/etc/ssl/certs/waygate.pem')).toBeVisible();
    await expect(page.getByText('origin-tls.example.com')).toBeVisible();
    await expect(page.getByText('h2, http/1.1')).toBeVisible();
    await expect(page.getByText('edge-cdn.example.com:443')).toBeVisible();
    await expect(page.getByText('cdn-http.example.com')).toBeVisible();
    await expect(page.getByText('dl-cdn.example.com:443')).toBeVisible();

    // Switch XHTTP Split to Managed cluster node mode and verify resolution against real cluster node
    await page.goto(`/nodes/${primaryNode.id}/core/edit`);
    await expect(page.getByTestId('xray-split-download-panel')).toBeVisible();
    await page.getByRole('radio', { name: 'Managed cluster node' }).click();
    await selectRadixOption(page, page.locator('#core-xray-split-node-id'), String(downloadNode.id));

    await page.getByTestId('workbench-preview-btn').click();
    const previewView2 = page.getByTestId('node-config-preview-view');
    await previewView2.getByRole('tab', { name: 'Xray JSON' }).click();
    await expect(previewView2.getByTestId('node-config-preview-code')).toContainText('"downloadSettings"');
    await expect(previewView2.getByTestId('node-config-preview-code')).toContainText('dl-node.example.com');
    await previewView2.getByRole('button', { name: /Close/i }).click();

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${primaryNode.id}\\?tab=core`));
    await expect(page.getByText(`Node ${downloadNode.name}`)).toBeVisible();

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

    await page.getByRole('radio', { name: 'None (Loopback)' }).click();
    await expect(page.getByText(/Loopback-only plaintext listener/i)).toBeVisible();

    // Vision + none shows inline error banner and blocks Save
    await selectRadixOption(page, page.locator('#core-xray-client-transport'), 'vision');
    await expect(page.getByText(/VLESS Vision requires TLS or REALITY/i)).toBeVisible();
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page.getByText(/cannot be combined with loopback security mode/i)).toBeVisible();

    // Switch back to XHTTP + ::1 loopback; verify backend rejects private RFC 1918 split address
    await selectRadixOption(page, page.locator('#core-xray-client-transport'), 'xhttp');
    await selectRadixOption(page, page.locator('#core-xray-none-listen-addr'), '::1');
    await page.locator('#core-xray-xhttp-split-enabled').click();
    await page.locator('#core-xray-split-address').fill('10.250.0.99');

    await page.getByTestId('workbench-preview-btn').click();
    await expect(page.getByText(/private|disallowed|loopback|public/i).first()).toBeVisible();
    const closePreviewBtn = page
      .getByTestId('node-config-preview-view')
      .getByRole('button', { name: /Close/i });
    if (await closePreviewBtn.isVisible().catch(() => false)) {
      await closePreviewBtn.click();
    }

    // Disable split, set explicit CDN host, preview loopback listen + external TLS VLESS link
    await page.locator('#core-xray-xhttp-split-enabled').click();
    await page.locator('#core-xray-cdn-host').fill('edge-proxy.example.com');
    await page.locator('#core-xray-cdn-port').fill('443');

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
    await expect(page.getByText('[::1]:8443')).toBeVisible();
    await expect(page.getByText('edge-proxy.example.com:443')).toBeVisible();

    assertNoErrors();
  });
});
