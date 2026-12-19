import type { Page } from '@playwright/test';
import type { NodeDTO } from '../../src/api/types';
import { selectRadixOption, selectRadixOptionByLabel } from '../fixtures/radix-select';
import { buildCreateNodePayload, RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { ApiTestClient, apiSeed, expect, loginViaAPI, test } from '../fixtures/waygated-harness';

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

  test('serves concurrent xray -> xray (primary xhttp :8444) and sing-box -> xray (named sb-vision :8445) chains on one exit node, validates errors, and protects referenced inbound', async ({
    startIsolated,
    page,
  }) => {
    const isolated = await startIsolated();
    const extraAgent = await isolated.startAdditionalMockAgent({
      certName: 'mock-node-3',
      initialOptions: { coreType: 'xray', hostname: 'mock-node-3.example.com' },
    });
    const api = new ApiTestClient(isolated.baseURL);
    await loginViaAPI(api, isolated.adminCredentials.username, isolated.adminCredentials.password);
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const sbEntry = await apiSeed.createNode(api, isolated.agentAddr, {
      name: uniqueSuffix('sb-entry-tr'),
      core_type: 'none',
      public_domain: 'sb-tr.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const xrayExit = await apiSeed.createNode(api, isolated.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit-tr'),
      core_type: 'xray',
      public_domain: 'exit-tr.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'xhttp-exit.example.com',
    });
    const xrayEntry = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildCreateNodePayload(extraAgent.addr, {
        name: uniqueSuffix('xray-entry-tr'),
        core_type: 'xray',
        public_domain: 'xray-entry-tr.example.com',
        public_ipv4: RFC_NODES.gamma.public_ipv4,
        public_ipv6: RFC_NODES.gamma.public_ipv6,
        wg_ip: RFC_NODES.gamma.wg_ip,
        reality_sni: 'xray-entry.example.com',
      }),
    );

    // Seed concurrent xray -> xray chain over primary xhttp (:8444) targeting the same Xray exit node.
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('xray-to-xray-xhttp'),
      label: 'Xray Primary XHTTP',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: xrayEntry.id },
        { kind: 'node', node_id: xrayExit.id, transit_family: 'ipv4' },
      ],
    });

    await injectSessionCookies(page, api);

    // Activate sing-box on sbEntry via the real core-setup UI so mockAgent runs sing-box too.
    await page.goto(`${isolated.baseURL}/nodes/${sbEntry.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${sbEntry.id}/core/edit\\?driver=singbox`));
    await expect(page.getByTestId('singbox-transit-inbounds-section')).toBeVisible();
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    // 1. Before adding a named transit inbound, Chain Builder must reject sing-box -> Xray (primary xhttp).
    await page.goto(`${isolated.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(uniqueSuffix('sb-xhttp-fail'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(page.getByText(/xhttp/i).first()).toBeVisible();

    // 2. Add named transit inbound "sb-vision" (vision, :8445) on the Xray exit node.
    await page.goto(`${isolated.baseURL}/nodes/${xrayExit.id}/core/edit`);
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
    await page.goto(`${isolated.baseURL}/chains/new`);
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

    // 4. Verify rendered Xray exit config hosts BOTH primary xhttp (:8444) AND named transit-sb-vision (:8445) concurrently.
    const exitCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayExit.id}/config`);
    const parsedExit = JSON.parse(exitCfgRes.rendered_config || '{}') as {
      inbounds?: Array<{ tag?: string; port?: number; streamSettings?: { network?: string } }>;
    };
    const primaryInb = parsedExit.inbounds?.find(
      (inb) => (inb.tag === 'transit' || inb.tag === 'transit-v4') && inb.port === 8444,
    );
    const namedInb = parsedExit.inbounds?.find(
      (inb) => inb.tag?.startsWith('transit-sb-vision') && inb.port === 8445,
    );
    expect(primaryInb?.streamSettings?.network).toBe('xhttp');
    expect(namedInb?.streamSettings?.network).toBe('tcp');

    // 5. Verify reverse assembly order auto-selects compatible transit inbound without overriding explicit Primary.
    await page.goto(`${isolated.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(uniqueSuffix('sb-reverse-order'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayExit.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(sbEntry.id));

    // Reorder [xrayExit, sbEntry] -> [sbEntry, xrayExit] via Hop 1 move-left button.
    await page.getByRole('button', { name: /Move Hop 1 left/i }).click();
    const reverseSelect = page.locator('#hop-transit-inbound-1');
    await expect(reverseSelect).toBeVisible();
    await expect(reverseSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Switching Hop 1 transit family wg0 -> ipv4 auto-selects sb-vision again.
    await selectRadixOption(page, page.locator('#hop-transit-1'), 'wg0');
    await expect(reverseSelect).toHaveCount(0);
    await selectRadixOption(page, page.locator('#hop-transit-1'), 'ipv4');
    await expect(reverseSelect).toBeVisible();
    await expect(reverseSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Changing Hop 0 from xrayEntry -> sbEntry while Hop 1 is xrayExit on Primary auto-selects sb-vision.
    await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayEntry.id));
    await selectRadixOptionByLabel(page, reverseSelect, /Primary/i);
    await expect(reverseSelect).toContainText(/Primary/i);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await expect(reverseSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Explicit switch back to Primary is preserved and shows the xhttp incompatibility error.
    await selectRadixOptionByLabel(page, reverseSelect, /Primary/i);
    await expect(reverseSelect).toContainText(/Primary/i);
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(page.getByText(/xhttp/i).first()).toBeVisible();

    // 6. Verify delete button is blocked (aria-disabled) on Xray exit node while referenced by the saved chain.
    await page.goto(`${isolated.baseURL}/nodes/${xrayExit.id}/core/edit`);
    await expect(page.getByTestId('xray-transit-inbound-delete-sb-vision')).toHaveAttribute(
      'aria-disabled',
      'true',
    );

    assertNoErrors();
  });
});
