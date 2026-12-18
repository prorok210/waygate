import type { Page } from '@playwright/test';
import { selectRadixOption } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

test.describe('Xray Flexible Inter-Node Transit (#278)', () => {
  test.setTimeout(90_000);

  test('configures gRPC + TLS transit on downstream hop in multi-hop chain, validates fail-closed guards, and renders matching inbound/outbound JSON', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const pageErrors: string[] = [];
    const consoleErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(err.message));
    page.on('console', (msg) => {
      if (msg.type() === 'error') consoleErrors.push(msg.text());
    });
    await page.setViewportSize({ width: 1440, height: 900 });

    const entryNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('flex-entry'),
      public_domain: 'entry.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const exitNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('flex-exit'),
      public_domain: 'exit-tr.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
    });
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('flex-chain'),
      label: 'EU Flex Transit',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: entryNode.id },
        { kind: 'node', node_id: exitNode.id, transit_family: 'ipv4' },
      ],
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${exitNode.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();

    const transitSec = page.locator('#sec-transit-identity');

    // 1. Fail-closed check: Vision + None loopback is rejected before save.
    await selectRadixOption(page, transitSec.getByLabel('Transit Transport'), 'vision');
    await transitSec.getByRole('radio', { name: /Plaintext \(Loopback\)/i }).click();
    await expect(transitSec.getByText(/cannot be combined with loopback/i)).toBeVisible();
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page.getByText(/cannot be combined with loopback/i).first()).toBeVisible();

    // 2. Configure gRPC + TLS 1.3 (Custom certs + SNI + ALPN h2 + CDN host).
    await selectRadixOption(page, transitSec.getByLabel('Transit Transport'), 'grpc');
    await expect(transitSec.getByTestId('xray-transit-transport-grpc')).toBeVisible();
    await transitSec.getByLabel(/Transit gRPC Service Name/i).fill('FlexTransitSvc');

    await transitSec.getByRole('radio', { name: 'TLS 1.3' }).click();
    await expect(transitSec.getByTestId('xray-transit-tls-fields')).toBeVisible();
    await transitSec.getByLabel(/Transit TLS SNI/i).fill('tr.exit-tr.example.com');
    await transitSec.getByLabel(/Transit TLS Certificate File/i).fill('/etc/ssl/waygate/tr.pem');
    await transitSec.getByLabel(/Transit TLS Private Key File/i).fill('/etc/ssl/waygate/tr.key');
    await transitSec.getByLabel(/Transit CDN \/ Edge Host/i).fill('cdn-tr.example.com');
    await transitSec.getByLabel(/Transit CDN \/ Edge Port/i).fill('8443');
    await transitSec.getByRole('button', { name: 'h2', exact: true }).click();

    // 3. Preview rendered exit config -> verifies gRPC + TLS transit inbound.
    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    await expect(previewView).toBeVisible();
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText('"network": "grpc"');
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText('"security": "tls"');
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText('FlexTransitSvc');
    await previewView.getByRole('button', { name: /Close/i }).click();

    // 4. Save & Apply -> persists to read-only Core spec card and updates upstream entry node!
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${exitNode.id}\\?tab=core`));
    await expect(page.getByText('FlexTransitSvc')).toBeVisible();
    await expect(page.getByText('tr.exit-tr.example.com')).toBeVisible();
    await expect(page.getByText('cdn-tr.example.com:8443')).toBeVisible();

    // 5. Inspect upstream entry node rendered config to verify paired outbound matches gRPC + TLS + CDN!
    const entryCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${entryNode.id}/config`);
    const parsedEntryCfg = JSON.parse(entryCfgRes.rendered_config || '{}') as {
      outbounds?: Array<{
        tag?: string;
        settings?: { vnext?: Array<{ address?: string; port?: number }> };
        streamSettings?: {
          network?: string;
          security?: string;
          grpcSettings?: { serviceName?: string };
          tlsSettings?: { serverName?: string; alpn?: string[] };
        };
      }>;
    };
    const hopOut = parsedEntryCfg.outbounds?.find((ob) => ob.tag?.startsWith('hop-'));
    expect(hopOut).toBeDefined();
    expect(hopOut?.settings?.vnext?.[0]?.address).toBe('cdn-tr.example.com');
    expect(hopOut?.settings?.vnext?.[0]?.port).toBe(8443);
    expect(hopOut?.streamSettings?.network).toBe('grpc');
    expect(hopOut?.streamSettings?.security).toBe('tls');
    expect(hopOut?.streamSettings?.grpcSettings?.serviceName).toBe('FlexTransitSvc');
    expect(hopOut?.streamSettings?.tlsSettings?.serverName).toBe('tr.exit-tr.example.com');
    expect(hopOut?.streamSettings?.tlsSettings?.alpn).toEqual(['h2']);

    expect(pageErrors).toEqual([]);
    expect(consoleErrors).toEqual([]);
  });
});
