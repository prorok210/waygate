import type { Page } from '@playwright/test';
import { selectRadixOption, selectRadixOptionByLabel } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

test.describe('Multiple Transit Inbounds & Per-Hop Selection (#296)', () => {
  test.setTimeout(90_000);

  test('validates sing-box -> Xray(xhttp) error, adds named vision transit inbound, saves mixed chain with reload persistence, and protects referenced inbound', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const sbEntry = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-entry-tr'),
      core_type: 'none',
      public_domain: 'sb-tr.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const xrayExit = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit-tr'),
      core_type: 'xray',
      public_domain: 'exit-tr.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'xhttp-exit.example.com',
    });

    await injectSessionCookies(page, api);

    // Activate sing-box on sbEntry via the real core-setup UI so mockAgent runs sing-box too.
    await page.goto(`/nodes/${sbEntry.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${sbEntry.id}/core/edit\\?driver=singbox`));
    await expect(page.getByTestId('singbox-transit-inbounds-section')).toBeVisible();
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    // 1. Before adding a named transit inbound, Chain Builder must reject sing-box -> Xray (primary xhttp).
    await page.goto('/chains/new');
    await page.locator('#chain-name-input').fill(uniqueSuffix('sb-xhttp-fail'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(page.getByText(/xhttp/i).first()).toBeVisible();

    // 2. Add named transit inbound "sb-vision" (vision, :8445) on the Xray exit node.
    await page.goto(`/nodes/${xrayExit.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();
    await page.getByTestId('xray-add-transit-inbound-btn').click();
    const drawer = page.getByTestId('transit-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await drawer.getByTestId('transit-inbound-tag-input').fill('sb-vision');
    await drawer.getByTestId('transit-inbound-port-input').fill('8445');
    await page.getByTestId('transit-inbound-drawer-apply-btn').click();

    const row = page.getByTestId('xray-transit-inbound-row-sb-vision');
    await expect(row).toBeVisible();
    await expect(row).toContainText(':8445');
    await expect(row).toContainText('vision');

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${xrayExit.id}\\?tab=core`));
    const specCard = page.getByTestId('xray-transit-inbounds-spec-list');
    await expect(specCard).toBeVisible();
    await expect(specCard).toContainText('sb-vision');
    await expect(specCard).toContainText(':8445');

    // 3. Create sing-box -> Xray chain; smart auto-select picks "sb-vision" and graph validates cleanly.
    const chainName = uniqueSuffix('sb-to-xray-vision');
    await page.goto('/chains/new');
    await page.locator('#chain-name-input').fill(chainName);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));

    const transitSelect = page.locator('#hop-transit-inbound-1');
    await expect(transitSelect).toBeVisible();
    await expect(transitSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Switching explicitly to primary xhttp immediately shows the client-side error again.
    await selectRadixOptionByLabel(page, transitSelect, /Primary/i);
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(page.getByText(/xhttp/i).first()).toBeVisible();

    // Switch back to sb-vision, save, and reload to confirm persistence.
    await selectRadixOption(page, transitSelect, 'sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+/);
    await page.reload();
    await expect(page.locator('#hop-transit-inbound-1')).toContainText('sb-vision');

    // 4. Verify rendered Xray exit config has isolated transit-sb-vision listener on :8445.
    const exitCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayExit.id}/config`);
    const parsedExit = JSON.parse(exitCfgRes.rendered_config || '{}') as {
      inbounds?: Array<{ tag?: string; port?: number }>;
    };
    expect(
      parsedExit.inbounds?.some((inb) => inb.tag?.startsWith('transit-sb-vision') && inb.port === 8445),
    ).toBe(true);

    // 5. Verify delete button is blocked (aria-disabled) on Xray exit node while referenced by the saved chain.
    await page.goto(`/nodes/${xrayExit.id}/core/edit`);
    await expect(page.getByTestId('xray-transit-inbound-delete-sb-vision')).toHaveAttribute(
      'aria-disabled',
      'true',
    );

    assertNoErrors();
  });
});
