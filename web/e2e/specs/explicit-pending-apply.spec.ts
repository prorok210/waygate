import type { Page } from '@playwright/test';
import { selectRadixOption } from '../fixtures/radix-select';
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
    if (msg.type() !== 'error') return;
    consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    const unexpected = consoleErrors.filter(
      (txt) => !txt.includes('Failed to load resource: the server responded with a status of 502'),
    );
    expect(unexpected, `Unexpected console.error(s): ${unexpected.join('; ')}`).toEqual([]);
  };
}

test.describe('Explicit Pending Changes & Apply Workflow', () => {
  test.setTimeout(90_000);

  test('defers structural restarts to explicit Apply modal, shows badges across pages, and preserves queue on retry', async ({
    api,
    harness,
    mockAgent,
    secondaryMockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const entryNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('pending-entry-ha'),
      core_type: 'haproxy',
      public_domain: 'entry-ha.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const exitNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('pending-exit-xr'),
      core_type: 'xray',
      public_domain: 'exit-xr.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
    });

    await mockAgent.clearRequests();
    await secondaryMockAgent.clearRequests();

    const chainName = uniqueSuffix('pending-2hop');
    const createdChain = await api.post<{ id: number; name: string }>('/api/v1/chains', {
      name: chainName,
      label: 'HA to Xray Explicit Apply',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: entryNode.id },
        { kind: 'node', node_id: exitNode.id, transit_family: 'ipv4' },
      ],
    });

    // Creating a chain must NEVER push config or restart agents before explicit Apply.
    const entryPreApplyReqs = (await mockAgent.getRequests()).filter(
      (r) => r.path.includes('/config') || r.path.includes('/restart'),
    );
    const exitPreApplyReqs = (await secondaryMockAgent.getRequests()).filter(
      (r) => r.path.includes('/config') || r.path.includes('/restart'),
    );
    expect(entryPreApplyReqs).toEqual([]);
    expect(exitPreApplyReqs).toEqual([]);

    await injectSessionCookies(page, api);

    // 1. Nodes inventory displays global sticky bar and per-node "Pending apply" badges.
    await page.goto('/nodes');
    const bar = page.getByTestId('pending-changes-bar');
    await expect(bar).toBeVisible();
    await expect(bar).toContainText(exitNode.name);
    await expect(bar).toContainText(entryNode.name);
    await expect(
      page
        .getByRole('row', { name: new RegExp(entryNode.name) })
        .getByTestId(`node-pending-badge-${entryNode.id}`),
    ).toBeVisible();
    await expect(
      page
        .getByRole('row', { name: new RegExp(exitNode.name) })
        .getByTestId(`node-pending-badge-${exitNode.id}`),
    ).toBeVisible();

    // 2. Navigating to Node Detail preserves the sticky bar and shows the header pending badge.
    await page.goto(`/nodes/${exitNode.id}`);
    await expect(bar).toBeVisible();
    await expect(page.getByTestId('node-pending-apply-badge')).toBeVisible();

    // 3. Open Apply Changes modal -> reverse-topo order (exit -> entry) with per-core impact labels.
    await page.getByTestId('pending-changes-open-modal').click();
    const modal = page.getByTestId('apply-changes-modal');
    await expect(modal).toBeVisible();

    const rows = modal.locator('li');
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0)).toContainText(exitNode.name);
    await expect(rows.nth(0)).toContainText('Full core restart');
    await expect(rows.nth(1)).toContainText(entryNode.name);
    await expect(rows.nth(1)).toContainText('Graceful reload');

    // 4. Simulate apply failure on exit node -> modal remains open with error for retry.
    await secondaryMockAgent.setOptions({ failApply: true });
    await page.getByTestId('apply-changes-confirm-btn').click();
    await expect(modal).toBeVisible();
    await expect(modal).toContainText('Failed to apply pending changes');
    await expect(bar).toBeVisible();
    await expect(rows.nth(0)).toContainText('Last failure:');

    // 5. Clear fault and retry -> converges both nodes, closes modal, clears bar & header badge.
    await secondaryMockAgent.setOptions({ failApply: false });
    await page.getByTestId('apply-changes-confirm-btn').click();
    await expect(modal).toBeHidden();
    await expect(bar).toBeHidden();
    await expect(page.getByTestId('node-pending-apply-badge')).toBeHidden();

    const entryAppliedReqs = (await mockAgent.getRequests()).filter((r) => r.path.includes('/config'));
    const exitAppliedReqs = (await secondaryMockAgent.getRequests()).filter((r) =>
      r.path.includes('/config'),
    );
    expect(entryAppliedReqs.length).toBeGreaterThan(0);
    expect(exitAppliedReqs.length).toBeGreaterThan(0);

    // 6. Deleting the chain later queues pending apply cleanly without premature apply until confirmed.
    await mockAgent.clearRequests();
    await secondaryMockAgent.clearRequests();
    await api.delete(`/api/v1/chains/${createdChain.id}`);

    const entryPostDeleteReqs = (await mockAgent.getRequests()).filter((r) => r.path.includes('/config'));
    const exitPostDeleteReqs = (await secondaryMockAgent.getRequests()).filter((r) =>
      r.path.includes('/config'),
    );
    expect(entryPostDeleteReqs).toEqual([]);
    expect(exitPostDeleteReqs).toEqual([]);

    await page.goto('/chains');
    await expect(bar).toBeVisible();

    assertNoErrors();
  });

  test('saves node core config edits as pending without pushing until explicit Apply modal confirmation', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('pending-core-edit'),
      core_type: 'xray',
      public_domain: 'core-edit.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });

    await mockAgent.clearRequests();
    await injectSessionCookies(page, api);

    await page.goto(`/nodes/${node.id}/core/edit`);
    await page.getByTestId('xray-inbound-edit-primary').click();
    const primaryDrawer = page.getByTestId('xray-inbound-drawer-form');
    await selectRadixOption(page, primaryDrawer.getByLabel('Client Transport'), 'vision');
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();
    await expect(page.getByText('Unsaved Draft')).toBeVisible();

    await page.getByTestId('workbench-save-btn').click();
    await expect(page.getByText('Configuration saved — awaiting Apply')).toBeVisible();

    const preApplyReqs = (await mockAgent.getRequests()).filter(
      (r) => r.method !== 'GET' && (r.path.includes('/config') || r.path.includes('/restart')),
    );
    expect(preApplyReqs).toEqual([]);

    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}\\?tab=core`));
    const bar = page.getByTestId('pending-changes-bar');
    await expect(bar).toBeVisible();
    await expect(bar).toContainText(node.name);
    await expect(page.getByTestId('node-pending-apply-badge')).toBeVisible();

    await page.getByTestId('pending-changes-open-modal').click();
    const modal = page.getByTestId('apply-changes-modal');
    await expect(modal).toBeVisible();
    await expect(modal).toContainText(node.name);

    await page.getByTestId('apply-changes-confirm-btn').click();
    await expect(modal).toBeHidden();
    await expect(bar).toBeHidden();
    await expect(page.getByTestId('node-pending-apply-badge')).toBeHidden();

    const appliedReqs = (await mockAgent.getRequests()).filter(
      (r) => r.method !== 'GET' && r.path.includes('/config'),
    );
    expect(appliedReqs.length).toBeGreaterThan(0);

    assertNoErrors();
  });

  test('ChainDetailPage separates Save to plan (queued draft) from Save & Apply (opens ApplyChangesModal)', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('chain-save-modes'),
      core_type: 'xray',
      public_domain: 'chain-save-modes.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });

    await mockAgent.clearRequests();
    await injectSessionCookies(page, api);

    // 1. Save to plan queues the new chain without opening ApplyChangesModal or restarting the agent.
    await page.goto('/chains/new');
    const chainName = uniqueSuffix('plan-vs-apply');
    await page.locator('#chain-name-input').fill(chainName);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(node.id));
    await page.getByTestId('chain-save-plan-btn').click();

    await expect(page).toHaveURL(/\/chains\/\d+$/);
    await expect(
      page.getByText('Queued in Pending Changes. Active sessions remain untouched until applied.'),
    ).toBeVisible();
    await expect(page.getByTestId('pending-changes-bar')).toBeVisible();
    await expect(page.getByTestId('apply-changes-modal')).toBeHidden();

    const preApplyReqs = (await mockAgent.getRequests()).filter(
      (r) => r.method !== 'GET' && (r.path.includes('/config') || r.path.includes('/restart')),
    );
    expect(preApplyReqs).toEqual([]);

    // 2. Save & Apply persists the edit and opens ApplyChangesModal immediately.
    await page.locator('#chain-label-input').fill('Apply Immediately');
    await page.getByTestId('chain-save-apply-btn').click();

    const modal = page.getByTestId('apply-changes-modal');
    await expect(modal).toBeVisible();
    await expect(modal).toContainText(node.name);
    await page.getByTestId('apply-changes-confirm-btn').click();
    await expect(modal).toBeHidden();
    await expect(page.getByTestId('pending-changes-bar')).toBeHidden();

    const appliedReqs = (await mockAgent.getRequests()).filter(
      (r) => r.method !== 'GET' && r.path.includes('/config'),
    );
    expect(appliedReqs.length).toBeGreaterThan(0);

    // 3. Starting from a clean cluster state (pending_count === 0), Save & Apply must
    //    refetch pending changes before opening ApplyChangesModal without flashing the empty state.
    await mockAgent.clearRequests();
    await page.locator('#chain-entry-port-input').fill('2443');
    await page.getByTestId('chain-save-apply-btn').click();

    await expect(modal).toBeVisible();
    await expect(modal.getByText('All enabled nodes are up to date.')).toHaveCount(0);
    await expect(modal).toContainText(node.name);
    await expect(page.getByTestId('apply-changes-confirm-btn')).toBeEnabled();
    await page.getByTestId('apply-changes-confirm-btn').click();
    await expect(modal).toBeHidden();
    await expect(page.getByTestId('pending-changes-bar')).toBeHidden();

    const cleanStateAppliedReqs = (await mockAgent.getRequests()).filter(
      (r) => r.method !== 'GET' && r.path.includes('/config'),
    );
    expect(cleanStateAppliedReqs.length).toBeGreaterThan(0);

    assertNoErrors();
  });
});
