import type { Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import { buildHaproxyNodePayload, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, expectToast, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page, options: { allowHttp409?: boolean } = {}): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return;
    if (options.allowHttp409 && msg.text().includes('409 (Conflict)')) return;
    consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

async function waitForNodeMetrics(api: ApiTestClient, nodeId: number): Promise<void> {
  await expect
    .poll(
      async () => {
        const detail = await api.get<Schemas['NodeDetailDTO']>(`/api/v1/nodes/${nodeId}/detail`);
        return Boolean(detail.latest_metrics);
      },
      { timeout: 20_000, intervals: [250, 500, 1_000] },
    )
    .toBe(true);
}

test.describe('Live Cluster Telemetry, Core Switching, Probes & Localization', () => {
  if (
    process.env.WAYGATE_E2E_SHARDED === '1' ||
    process.argv.some((arg) => arg === '--shard' || arg.startsWith('--shard='))
  ) {
    test.describe.configure({ mode: 'parallel' });
  }

  test.beforeEach(async ({ resetState }) => {
    await resetState();
  });

  test('reflects live mockAgent traffic delta in Overview Total Traffic KPI and handles Live Fleet row actions', async ({
    api,
    harness,
    mockAgent,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('live-eu'),
      public_domain: 'live-eu.example.com',
      public_ipv4: '198.51.100.41',
      public_ipv6: '2001:db8::41',
    });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }], {
      name: uniqueSuffix('live-chain'),
      egress_mode: 'direct',
      entry_port: 0,
    });
    const user = await apiSeed.createUser(api, { username: uniqueSuffix('alex_ops') });
    const sub = await apiSeed.createSubscription(api, user.id, {
      name: 'workstation',
      chain_ids: [chain.id],
      traffic_limit_bytes: 536_870_912_000,
    });

    await mockAgent.setOptions({
      userTraffic: [
        {
          email: sub.xray_email,
          uplink_bytes: 42_949_672_960,
          downlink_bytes: 171_798_691_840,
        },
      ],
    });
    await expect
      .poll(
        async () => {
          const list = await api.get<Schemas['SubscriptionListResponse']>('/api/v1/subscriptions');
          return (list.items.find((s) => s.id === sub.id)?.traffic_used_bytes ?? 0) > 0;
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);
    await mockAgent.setOptions({ userTraffic: [] });
    await waitForNodeMetrics(api, xrayNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');

    const kpiGrid = page.getByTestId('overview-kpi-grid');
    await expect(kpiGrid.locator('a')).toHaveCount(5);
    const totalTrafficCard = kpiGrid.locator('a', { hasText: 'Total Traffic' });
    await expect(totalTrafficCard).toContainText(/GiB|TiB/);

    const fleetRow = page.getByTestId(`fleet-node-row-${xrayNode.id}`);
    await fleetRow.getByRole('button', { name: `Sync ${xrayNode.name}` }).click();
    await expectToast(page, 'Node synced');
    await expect(page).toHaveURL(/\/$/);

    await fleetRow.click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${xrayNode.id}$`));
    assertNoErrors();
  });

  test('guards core deactivation with 409 blocking chain dialog and switches unreferenced node to HAProxy', async ({
    api,
    harness,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page, { allowHttp409: true });
    const boundNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('bound-core'),
      public_domain: 'bound-core.example.com',
      public_ipv4: '198.51.100.51',
      public_ipv6: '2001:db8::51',
    });
    const blockingChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: boundNode.id }],
      { name: uniqueSuffix('blocking-chain'), egress_mode: 'direct', entry_port: 0 },
    );
    const freeNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('spare-core'),
      public_domain: 'spare-core.example.com',
      public_ipv4: '198.51.100.52',
      public_ipv6: '2001:db8::52',
      wg_ip: '10.250.0.52',
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${boundNode.id}?tab=core`);

    await page.getByTestId('core-more-actions-btn').click();
    await page.getByRole('menuitem', { name: 'Deactivate Core' }).click();
    const confirmDialog = page.getByRole('alertdialog');
    await expect(confirmDialog).toContainText(`Deactivate core on ${boundNode.name}?`);
    await confirmDialog.getByRole('button', { name: 'Deactivate Core' }).click();

    const conflictDialog = page.getByRole('alertdialog');
    await expect(conflictDialog.getByRole('heading', { name: 'Cannot Deactivate Core' })).toBeVisible();
    const blockingLink = conflictDialog.getByRole('link', { name: new RegExp(blockingChain.name) });
    await blockingLink.click();
    await expect(page).toHaveURL(new RegExp(`/chains/${blockingChain.id}$`));

    await page.goto(`/nodes/${freeNode.id}?tab=core`);
    await page.getByTestId('core-more-actions-btn').click();
    await page.getByRole('menuitem', { name: 'Deactivate Core' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Deactivate Core' }).click();
    await expectToast(page, 'Core deactivated');
    await expect(page.getByTestId('node-core-setup-view')).toBeVisible();

    await page.getByTestId('activate-core-haproxy').click();
    await expect(page.getByRole('heading', { level: 1, name: 'Configure HAProxy' })).toBeVisible();
    await page.getByRole('button', { name: 'Activate & Apply' }).click();
    await expect(page.getByTestId('core-runtime-card')).toContainText('HAProxy');
    assertNoErrors();
  });

  test('runs live Probe All across mixed ok/fail/idle chains and renders canvas edge break error', async ({
    api,
    harness,
    mockAgent,
    secondaryMockAgent,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('probe-xray'),
      public_domain: 'probe-xray.example.com',
      public_ipv4: '198.51.100.61',
    });
    const haproxyNode = await api.post<Schemas['NodeDTO']>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: uniqueSuffix('probe-hp'),
        public_domain: 'probe-hp.example.com',
        public_ipv4: '198.51.100.62',
      }),
    );
    const gateway = await apiSeed.createGateway(api, 'socks', { name: uniqueSuffix('probe-gw') });

    const healthyChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      { name: uniqueSuffix('healthy-chain'), entry_port: 0, enabled: true, egress_mode: 'direct' },
    );
    const brokenChain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      {
        name: uniqueSuffix('broken-chain'),
        entry_port: 10443,
        enabled: true,
        egress_mode: 'gateway',
        gateway_id: gateway.id,
      },
    );
    const disabledChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      { name: uniqueSuffix('disabled-chain'), entry_port: 0, enabled: false, egress_mode: 'direct' },
    );

    await secondaryMockAgent.setOptions({ failProbe: true });
    await mockAgent.setOptions({ failProbe: false, rttMs: 22 });

    await injectSessionCookies(page, api);
    await page.goto('/chains');
    await page.getByRole('button', { name: 'Probe All' }).click();

    const chainsTable = page.locator('table');
    await expect(chainsTable.getByTestId(`chain-last-probe-${healthyChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'ok',
    );
    await expect(chainsTable.getByTestId(`chain-last-probe-${brokenChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'fail',
    );
    await expect(chainsTable.getByTestId(`chain-last-probe-${disabledChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'idle',
    );

    // Reload /chains to verify Last Probe results persist in PostgreSQL across full page reload,
    // alongside Route, Protocols, and digit-only Hops cells.
    await page.reload();
    await expect(chainsTable.getByTestId(`chain-last-probe-${healthyChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'ok',
    );
    await expect(chainsTable.getByTestId(`chain-last-probe-${brokenChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'fail',
    );
    await expect(chainsTable.getByTestId(`chain-last-probe-${disabledChain.id}`)).toHaveAttribute(
      'data-probe-status',
      'idle',
    );
    await expect(chainsTable.getByTestId(`chain-hops-${brokenChain.id}`)).toHaveText('2');
    await expect(chainsTable.getByTestId(`chain-hops-${brokenChain.id}`)).toHaveAttribute(
      'aria-label',
      new RegExp(`${haproxyNode.name} → ${xrayNode.name}`),
    );
    await expect(chainsTable.getByTestId(`chain-protocols-${healthyChain.id}`)).toContainText(
      /xhttp|vision|vless/,
    );

    await page.locator('tr', { hasText: brokenChain.name }).click();
    await expect(page.getByTestId('chain-detail-drawer')).toBeVisible();
    await page.getByTestId('chain-detail-edit-button').click();
    await expect(page).toHaveURL(new RegExp(`/chains/${brokenChain.id}$`));
    await page.getByRole('button', { name: 'Probe Chain' }).click();
    await expect(page.locator('[data-testid^="canvas-edge-break-"]').first()).toBeVisible();
    await expect(page.locator('[data-testid^="canvas-edge-error-"]').first()).toContainText(
      /simulated transit probe failure/i,
    );
    assertNoErrors();
  });

  test('detects mid-stream payload stall via Chain Detail payload probe toggle', async ({
    api,
    harness,
    mockAgent,
    secondaryMockAgent,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    await mockAgent.setOptions({ coreType: 'xray', failProbe: false, stallPayloadBytes: 0, rttMs: 14 });
    await secondaryMockAgent.setOptions({ coreType: 'xray', failProbe: false, stallPayloadBytes: 0 });

    const entryNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('pl-entry'),
      core_type: 'xray',
      public_ipv4: '192.0.2.81',
      reality_sni: 'pl-entry.example.com',
    });
    const exitNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('pl-exit'),
      core_type: 'xray',
      public_ipv4: '198.51.100.82',
      reality_sni: 'pl-exit.example.com',
    });
    const chain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: entryNode.id },
        { hop_order: 1, kind: 'node', node_id: exitNode.id, transit_family: 'ipv4' },
      ],
      { name: uniqueSuffix('pl-chain'), entry_port: 0, enabled: true, egress_mode: 'direct' },
    );

    try {
      await mockAgent.setOptions({ stallPayloadBytes: 16384 });
      await injectSessionCookies(page, api);
      await page.goto(`/chains/${chain.id}`);

      // Handshake-only probe reports healthy OK even when stream stalls after 16 KiB.
      await page.getByRole('button', { name: 'Probe Chain' }).click();
      await expect(page.getByTestId('chain-probe-table')).toContainText(/Total Probe RTT/i);

      // Enabling the 64 KiB payload probe surfaces the mid-stream stall distinctly.
      await page.getByTestId('chain-payload-probe-toggle').click();
      await page.getByRole('button', { name: 'Probe Chain' }).click();
      const probeTable = page.getByTestId('chain-probe-table');
      await expect(probeTable).toContainText(/Payload 64 KiB/i);
      await expect(probeTable).toContainText(/Payload stream stalled \(16384 B\)/i);
      assertNoErrors();
    } finally {
      await mockAgent.setOptions({ stallPayloadBytes: 0 });
    }
  });

  test('displays live mockAgent multi-IP activity in Users popover', async ({
    api,
    harness,
    mockAgent,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('ip-node'),
      public_ipv4: '198.51.100.71',
    });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: uniqueSuffix('ip-chain'),
      egress_mode: 'direct',
      entry_port: 0,
    });
    const user = await apiSeed.createUser(api, { username: uniqueSuffix('elena_ops') });
    const subLaptop = await apiSeed.createSubscription(api, user.id, {
      name: 'laptop',
      chain_ids: [chain.id],
    });
    const subPhone = await apiSeed.createSubscription(api, user.id, {
      name: 'phone',
      chain_ids: [chain.id],
    });

    await mockAgent.setOptions({
      userOnlineIps: [
        { email: subLaptop.xray_email, ip: '198.51.100.72' },
        { email: subPhone.xray_email, ip: '198.51.100.73' },
      ],
    });
    await expect
      .poll(
        async () => {
          const list = await api.get<Schemas['SubscriptionListResponse']>('/api/v1/subscriptions');
          const laptop = list.items.find((s) => s.id === subLaptop.id);
          const phone = list.items.find((s) => s.id === subPhone.id);
          return laptop?.connected_ip === '198.51.100.72' && phone?.connected_ip === '198.51.100.73';
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await injectSessionCookies(page, api);
    await page.goto('/users');
    const userRow = page.locator('tr', { hasText: user.username });
    await expect(userRow.getByTestId('user-ip-activity-primary')).toContainText(/198\.51\.100\.7[23]/);
    await expect(userRow.getByTestId('user-ip-activity-more')).toContainText('+1 more');

    await userRow.getByTestId('user-ip-activity-trigger').hover();
    const popover = page.getByTestId('user-ip-activity-popover');
    await expect(popover).toBeVisible();
    await expect(popover).toContainText('198.51.100.72');
    await expect(popover).toContainText('198.51.100.73');
    assertNoErrors();
  });

  test('surfaces real agent Apply Error suppressing All clear and renders live firing-to-resolved alert transition on Overview', async ({
    api,
    harness,
    mockAgent,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('err-node'),
      public_domain: 'err-node.example.com',
      public_ipv4: '198.51.100.11',
    });
    await waitForNodeMetrics(api, xrayNode.id);

    await mockAgent.setOptions({ failApply: true });
    const failedSync = await api.requestRaw('POST', `/api/v1/nodes/${xrayNode.id}/sync`);
    expect(failedSync.status).toBeGreaterThanOrEqual(400);

    await injectSessionCookies(page, api);
    await page.goto('/');

    const fleetRow = page.getByTestId(`fleet-node-row-${xrayNode.id}`);
    await expect(fleetRow).toHaveAttribute('data-attention', 'true');
    await expect(fleetRow.getByText('Apply Error')).toBeVisible();
    await expect(page.getByText('All clear · No alerts firing')).toHaveCount(0);
    await expect(page.getByText('1 node err')).toBeVisible();

    await mockAgent.setOptions({ failApply: false });
    expect((await api.requestRaw('POST', `/api/v1/nodes/${xrayNode.id}/sync`)).status).toBe(200);

    const ruleName = uniqueSuffix('LiveHighCPU');
    const rule = await api.post<{ id: number }>('/api/v1/alerts/rules', {
      name: ruleName,
      metric: 'cpu_pct',
      operator: '>',
      threshold: 80,
      duration_sec: 0,
      severity: 'warning',
      enabled: true,
    });

    await mockAgent.setOptions({ cpuPct: 94 });
    await expect
      .poll(
        async () => {
          const evs = await api.get<Schemas['AlertEventListResponse']>(
            '/api/v1/alerts/events?state=firing&limit=50',
          );
          return evs.items.some((e) => e.rule_name === ruleName && e.state === 'firing');
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await mockAgent.setOptions({ cpuPct: 19.5 });
    await expect
      .poll(
        async () => {
          const evs = await api.get<Schemas['AlertEventListResponse']>(
            '/api/v1/alerts/events?state=resolved&limit=50',
          );
          return evs.items.some((e) => e.rule_name === ruleName && e.state === 'resolved');
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await page.reload();
    const recentAlertsSection = page.locator('section[aria-label="Recent Alert Transitions"]');
    const resolvedRow = recentAlertsSection
      .locator('[data-testid^="alert-row-"][data-state="resolved"]', { hasText: ruleName })
      .first();
    await expect(resolvedRow).toBeVisible();
    await expect(resolvedRow.getByText('Resolved')).toBeVisible();
    await api.delete(`/api/v1/alerts/rules/${rule.id}`);
    assertNoErrors();
  });

  test('switches EN/RU via LangSwitcher and toggles SSE LiveStatusPill Live/Paused', async ({
    api,
    page,
  }) => {
    const assertNoErrors = attachPageErrorGuards(page);
    await injectSessionCookies(page, api);
    await page.goto('/settings?tab=core');

    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('heading', { level: 1, name: 'System Settings' })).toBeVisible();

    await page.getByRole('radiogroup', { name: 'Language' }).getByRole('radio', { name: 'Русский' }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
    await expect(page.getByRole('heading', { level: 1, name: 'Настройки системы' })).toBeVisible();

    await page
      .getByRole('radiogroup', { name: 'Язык интерфейса' })
      .getByRole('radio', { name: 'English' })
      .click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');

    const header = page.locator('header');
    const pauseBtn = header.getByRole('button', { name: 'Pause live updates' });
    await expect(header.getByText('Live', { exact: true })).toBeVisible();
    await pauseBtn.click();
    await expect(header.getByText('Paused', { exact: true })).toBeVisible();
    await header.getByRole('button', { name: 'Resume live updates' }).click();
    await expect(header.getByText('Live', { exact: true })).toBeVisible();
    assertNoErrors();
  });
});
