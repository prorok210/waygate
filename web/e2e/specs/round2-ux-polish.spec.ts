import fs from 'node:fs';
import path from 'node:path';
import type { ConsoleMessage, Page } from '@playwright/test';
import type { NodeDetailDTO, NodeDTO, SubscriptionDTO, SubscriptionListResponse } from '../../src/api/types';
import { expectRadixSelectValue, selectRadixOption } from '../fixtures/radix-select';
import { buildHaproxyNodePayload } from '../fixtures/test-data';
import {
  type ApiTestClient,
  apiSeed,
  assertNoSymlinksOnPath,
  expect,
  test,
} from '../fixtures/waygated-harness';

const R2_SCREENSHOT_DIR = process.env.WAYGATE_R2_SCREENSHOT_DIR?.trim() || '';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page, options: { allowHttp409?: boolean } = {}): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];

  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg: ConsoleMessage) => {
    if (msg.type() !== 'error') return;
    const text = msg.text();
    if (
      options.allowHttp409 &&
      text === 'Failed to load resource: the server responded with a status of 409 (Conflict)'
    ) {
      return;
    }
    consoleErrors.push(text);
  });

  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

async function maybeCaptureR2Screenshot(page: Page, filename: string): Promise<void> {
  if (!R2_SCREENSHOT_DIR) return;
  fs.mkdirSync(R2_SCREENSHOT_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(R2_SCREENSHOT_DIR);
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await page.screenshot({ path: path.join(R2_SCREENSHOT_DIR, filename), fullPage: false });
}

async function waitForNodeMetrics(api: ApiTestClient, nodeId: number): Promise<void> {
  await expect
    .poll(
      async () => {
        const detail = await api.get<NodeDetailDTO>(`/api/v1/nodes/${nodeId}/detail`);
        return detail.latest_metrics !== null;
      },
      { timeout: 20_000, intervals: [300, 500, 1_000] },
    )
    .toBe(true);
}

test.describe('Round-2 UX Polish — Shell, Radix Select, Overview, Node Core Switch, Chains Canvas & IP Activity', () => {
  test.setTimeout(90_000);

  test('R2.1 Explicit sidebar expand/collapse persists across reload, Brand W links home, Subscriptions exposed in rail', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.11',
      public_ipv6: '2001:db8::11',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.21',
        public_ipv6: '2001:db8::21',
      }),
    );
    const chain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      { name: 'eu-relay-path', label: 'DE Relay -> EU Edge', egress_mode: 'direct', entry_port: 0 },
    );
    const user = await apiSeed.createUser(api, { username: 'elena_ops', display_name: 'Elena Ops' });
    await apiSeed.createSubscription(api, user.id, {
      name: 'macbook-pro',
      chain_ids: [chain.id],
      traffic_limit_bytes: 536_870_912_000,
    });
    await waitForNodeMetrics(api, xrayNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');

    const rail = page.locator('aside[aria-label="Sidebar rail"]');
    await expect(rail).toBeVisible();

    // Docked expanded by default (232px) with explicit sidebar toggle and zero overlap on header/main
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    const toggleBtn = rail.getByTestId('sidebar-toggle');
    await expect(toggleBtn).toBeVisible();
    await expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);

    const expandedBox = await rail.boundingBox();
    const headerBoxExpanded = await page.locator('header').boundingBox();
    const searchTrigger = page
      .locator('header')
      .getByRole('button', { name: 'Search nodes, chains, and commands (Command K)' });
    const searchBoxBefore = await searchTrigger.boundingBox();
    const mainBoxExpanded = await page.locator('main#main-content').boundingBox();
    expect(expandedBox).not.toBeNull();
    expect(headerBoxExpanded).not.toBeNull();
    expect(searchBoxBefore).not.toBeNull();
    expect(mainBoxExpanded).not.toBeNull();
    expect(expandedBox!.y).toBeGreaterThanOrEqual(headerBoxExpanded!.y + headerBoxExpanded!.height - 1);
    expect(expandedBox!.x + expandedBox!.width).toBeLessThanOrEqual(mainBoxExpanded!.x + 1);

    // Subscriptions exposed directly in rail; no standalone /cores item
    await expect(rail.locator('a[href="/subscriptions"]')).toBeVisible();
    await expect(rail.getByText('Subscriptions', { exact: true })).toBeVisible();
    await expect(rail.locator('a[href="/cores"]')).toHaveCount(0);

    // Every primary nav item (including Audit Log) fits cleanly above the System tray at 1440x900
    const auditLinkBox = await rail.getByRole('link', { name: 'Audit Log', exact: true }).boundingBox();
    const systemTrayBox = await rail.getByRole('navigation', { name: 'System navigation' }).boundingBox();
    expect(auditLinkBox).not.toBeNull();
    expect(systemTrayBox).not.toBeNull();
    expect((auditLinkBox?.y ?? 0) + (auditLinkBox?.height ?? 0)).toBeLessThanOrEqual(
      (systemTrayBox?.y ?? 0) + 1,
    );

    // Capture expanded 232px sidebar QA screenshot
    await maybeCaptureR2Screenshot(page, 'sidebar-expanded-1440.png');

    // Navigate to Subscriptions via docked sidebar, then click Brand waygate home link in header -> returns to /
    await rail.getByRole('link', { name: 'Subscriptions', exact: true }).click();
    await expect(page).toHaveURL(/\/subscriptions$/);
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await page.locator('header a[href="/"]').first().click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();

    // Explicit collapse toggle collapses sidebar cleanly to 64px, widens content column, supports zero-jump hover auto-expand, and persists across reload
    await rail.getByTestId('sidebar-toggle').click();
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);
    const collapsedBox = await rail.boundingBox();
    const mainBoxCollapsed = await page.locator('main#main-content').boundingBox();
    expect(collapsedBox).not.toBeNull();
    expect(mainBoxCollapsed).not.toBeNull();
    expect(collapsedBox!.x + collapsedBox!.width).toBeLessThanOrEqual(mainBoxCollapsed!.x + 1);

    // Capture nav icon Y positions while collapsed so hover-expand is verified pixel-locked (zero vertical jump)
    const captureNavIconYs = () =>
      rail.evaluate((el) =>
        Array.from(el.querySelectorAll('a svg')).map((svg) => Math.round(svg.getBoundingClientRect().top)),
      );
    const collapsedIconYs = await captureNavIconYs();
    expect(collapsedIconYs.length).toBeGreaterThan(0);

    // Hovering collapsed rail auto-expands to 232px floating overlay strictly below header/Search without shifting main content or icons
    await rail.hover();
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
    await expect(rail.getByText('Subscriptions', { exact: true })).toBeVisible();
    const expandedIconYs = await captureNavIconYs();
    expect(expandedIconYs.length).toBe(collapsedIconYs.length);
    for (let i = 0; i < collapsedIconYs.length; i++) {
      expect(Math.abs(expandedIconYs[i]! - collapsedIconYs[i]!)).toBeLessThanOrEqual(1);
    }
    const hoverBox = await rail.boundingBox();
    const searchBoxDuringHover = await searchTrigger.boundingBox();
    const mainBoxDuringHover = await page.locator('main#main-content').boundingBox();
    expect(hoverBox).not.toBeNull();
    expect(searchBoxDuringHover).not.toBeNull();
    expect(mainBoxDuringHover).not.toBeNull();
    expect(hoverBox!.y).toBeGreaterThanOrEqual(headerBoxExpanded!.y + headerBoxExpanded!.height - 1);
    expect(hoverBox!.y).toBeGreaterThanOrEqual(searchBoxDuringHover!.y + searchBoxDuringHover!.height - 1);
    expect(Math.round(searchBoxDuringHover!.x)).toBe(Math.round(searchBoxBefore!.x));
    expect(Math.round(mainBoxDuringHover!.x)).toBe(Math.round(mainBoxCollapsed!.x));
    expect(mainBoxCollapsed!.width).toBeGreaterThanOrEqual(1360);

    // Moving pointer outside collapses cleanly back to 64px
    await page.mouse.move(700, 400);
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);

    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);

    // Re-pin via toggle and verify docked 232px
    await rail.getByTestId('sidebar-toggle').click();
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail).toHaveAttribute('data-pinned', 'true');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
    assertNoErrors();
  });

  test('R2.2 Zero duplicate top navigation, detail-only breadcrumbs, and /cores redirect to /settings?tab=core', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
    await injectSessionCookies(page, api);

    const topLevelChecks: ReadonlyArray<{ route: string; h1: string; forbiddenPill: string }> = [
      { route: '/', h1: 'Cluster Overview', forbiddenPill: 'Overview · Cluster Overview' },
      { route: '/nodes', h1: 'Nodes', forbiddenPill: 'Infrastructure · Nodes' },
      { route: '/gateways', h1: 'External Gateways', forbiddenPill: 'Infrastructure · Gateways' },
      { route: '/providers', h1: 'Cloud & DNS Providers', forbiddenPill: 'Infrastructure · Providers' },
      { route: '/chains', h1: 'Chains', forbiddenPill: 'Chains · Transit Topology' },
      { route: '/users', h1: 'Users & Subscriptions', forbiddenPill: 'Users · Users & Subscriptions' },
      { route: '/subscriptions', h1: 'Subscriptions', forbiddenPill: 'Users · Subscriptions' },
      { route: '/alerts', h1: 'Alerts & Incident Triage', forbiddenPill: 'Operations · Alerts & Triage' },
    ];

    for (const check of topLevelChecks) {
      await page.goto(check.route);
      await expect(page.getByRole('heading', { level: 1, name: check.h1 })).toBeVisible();
      await expect(page.locator('header')).not.toContainText(check.forbiddenPill);
      await expect(page.locator('nav[aria-label="Infrastructure views"]')).toHaveCount(0);
      await expect(page.locator('nav[aria-label="Breadcrumb"]')).toHaveCount(0);
    }

    // Detail routes DO display clean breadcrumbs (and still zero InfraSubContext)
    for (const detailRoute of [
      `/nodes/${seeded.node.id}`,
      '/providers/new',
      `/chains/${seeded.chain.id}`,
      '/chains/new',
      `/users/${seeded.user.id}`,
    ]) {
      await page.goto(detailRoute);
      await expect(page.locator('nav[aria-label="Breadcrumb"]')).toBeVisible();
      await expect(page.locator('nav[aria-label="Infrastructure views"]')).toHaveCount(0);
    }

    // /cores redirects cleanly to /settings?tab=core
    await page.goto('/cores');
    await expect(page).toHaveURL(/\/settings\?tab=core/);
    await expect(page.getByRole('heading', { level: 1, name: 'System Settings' })).toBeVisible();
    await expect(page.getByRole('tab', { name: 'Core & Templates' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    assertNoErrors();
  });

  test('R2.3 Custom Radix Select interactions on Overview node selector & Nodes core filter (0 native selects)', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-xray-01',
      public_ipv4: '198.51.100.31',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-haproxy-01',
        public_ipv4: '198.51.100.32',
      }),
    );
    await waitForNodeMetrics(api, xrayNode.id);
    await waitForNodeMetrics(api, haproxyNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');

    // Zero native <select> elements on Overview
    await expect(page.locator('select')).toHaveCount(0);

    // Overview Telemetry selector defaults to Cluster Telemetry ("All Nodes") and switches to a single node
    const telemetrySelect = page.getByRole('combobox', { name: 'Telemetry node' });
    await expect(telemetrySelect).toBeVisible();
    await expect(page.getByRole('heading', { level: 2, name: 'Cluster Telemetry' })).toBeVisible();
    await expectRadixSelectValue(telemetrySelect, 'all');
    await expect(telemetrySelect).toContainText('All Nodes (2)');

    // Switching to a single node reuses the cached 1h series immediately; changing range fetches single-node timeseries
    await selectRadixOption(page, telemetrySelect, String(haproxyNode.id));
    await expectRadixSelectValue(telemetrySelect, String(haproxyNode.id));
    await expect(telemetrySelect).toContainText(haproxyNode.name);
    await expect(page.getByRole('heading', { level: 2, name: 'Node Telemetry' })).toBeVisible();

    const tsResponsePromise = page.waitForResponse(
      (res) =>
        res.url().includes('/api/v1/metrics/timeseries') &&
        res.url().includes(`node_id=${haproxyNode.id}`) &&
        res.url().includes('range=6h') &&
        res.status() === 200,
    );
    await page
      .getByRole('radiogroup', { name: 'Node Telemetry time range' })
      .getByRole('radio', { name: '6h', exact: true })
      .click();
    await tsResponsePromise;

    // Nodes inventory core filter uses Radix Select + always-visible inline strip (0 native <select>)
    await page.goto('/nodes');
    await expect(page.locator('select')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^Filters(\s*\(\d+\))?$/i })).toHaveCount(0);

    const coreSelect = page.getByRole('combobox', { name: 'Filter nodes by core driver' });
    await expect(coreSelect).toBeVisible();
    await selectRadixOption(page, coreSelect, 'haproxy');
    await expect(page.locator('table').getByText(haproxyNode.name)).toBeVisible();
    await expect(page.locator('table').getByText(xrayNode.name)).toHaveCount(0);

    await selectRadixOption(page, coreSelect, 'xray');
    await expect(page.locator('table').getByText(xrayNode.name)).toBeVisible();
    await expect(page.locator('table').getByText(haproxyNode.name)).toHaveCount(0);

    await expect(page.getByRole('button', { name: 'Reset', exact: true })).toHaveCount(0);
    await selectRadixOption(page, coreSelect, 'all');
    await expect(page.locator('table').getByText(xrayNode.name)).toBeVisible();
    await expect(page.locator('table').getByText(haproxyNode.name)).toBeVisible();
    assertNoErrors();
  });

  test('R2.4 Overview 5 KPIs incl. Total Traffic, zero drill arrows, clickable KPI/panels/fleet cards, and mobile 390px', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.41',
      public_ipv6: '2001:db8::41',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.42',
        public_ipv6: '2001:db8::42',
      }),
    );
    await apiSeed.createGateway(api, 'socks', { name: 'gw-nl-01' });
    const chain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      { name: 'eu-primary-relay', label: 'DE Relay -> EU Edge', egress_mode: 'direct', entry_port: 0 },
    );
    const user = await apiSeed.createUser(api, { username: 'alex_ops', display_name: 'Alex Ops' });
    const subLimited = await apiSeed.createSubscription(api, user.id, {
      name: 'workstation',
      chain_ids: [chain.id],
      traffic_limit_bytes: 536_870_912_000, // 500 GiB
    });
    await apiSeed.createSubscription(api, user.id, {
      name: 'mobile-unlimited',
      chain_ids: [chain.id],
      traffic_limit_bytes: 0, // unlimited
    });

    // Inject real traffic delta into mockAgent so waygated persists real traffic_used_bytes
    await mockAgent.setOptions({
      userTraffic: [
        {
          email: subLimited.xray_email,
          uplink_bytes: 42_949_672_960, // 40 GiB
          downlink_bytes: 171_798_691_840, // 160 GiB => 200 GiB total
        },
      ],
    });
    await expect
      .poll(
        async () => {
          const list = await api.get<SubscriptionListResponse>('/api/v1/subscriptions');
          const found = list.items.find((s) => s.id === subLimited.id);
          return (found?.traffic_used_bytes ?? 0) > 0;
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);
    await mockAgent.setOptions({ userTraffic: [] });
    await waitForNodeMetrics(api, xrayNode.id);
    await waitForNodeMetrics(api, haproxyNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');

    // 5 clickable KPI cards including Total Traffic with factual usage (no Quota Pool / Unlimited / % quota)
    const kpiGrid = page.getByTestId('overview-kpi-grid');
    await expect(kpiGrid.locator('a')).toHaveCount(5);
    const throughputCard = kpiGrid.locator('a', { hasText: 'Cluster Throughput' });
    await expect(throughputCard).toHaveAttribute('href', '/nodes');
    const totalTrafficCard = kpiGrid.locator('a', { hasText: 'Total Traffic' });
    await expect(totalTrafficCard).toBeVisible();
    await expect(totalTrafficCard).toContainText(/GiB|TiB/);
    await expect(totalTrafficCard).toContainText('Active Subs');
    await expect(totalTrafficCard).toContainText('Limited / Inactive');
    await expect(totalTrafficCard).not.toContainText('Quota Pool');
    await expect(totalTrafficCard).not.toContainText('Unlimited');
    await expect(totalTrafficCard).not.toContainText('% quota');

    // Zero standalone ↗ BentoDrillButton controls on Overview
    await expect(page.locator('main#main-content').getByText('↗')).toHaveCount(0);

    await maybeCaptureR2Screenshot(page, 'overview-1440.png');

    // Capture Mobile 390x844 Overview screenshot and verify 0 horizontal overflow & 0 top-bar overlap
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.getByText('Total Traffic', { exact: true })).toBeVisible();
    const mobileOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    );
    expect(mobileOverflow).toBeLessThanOrEqual(0);
    const mobileBrandBox = await page.locator('header a[href="/"]').first().boundingBox();
    const mobileSearchBox = await page
      .locator('header')
      .getByRole('button', { name: /Search/ })
      .first()
      .boundingBox();
    expect(mobileBrandBox).not.toBeNull();
    expect(mobileSearchBox).not.toBeNull();
    expect((mobileBrandBox?.x ?? 0) + (mobileBrandBox?.width ?? 0)).toBeLessThanOrEqual(
      mobileSearchBox?.x ?? 0,
    );
    await maybeCaptureR2Screenshot(page, 'overview-390.png');

    // Restore 1440x900 and verify clickable KPI cards, summary panels, and Live Fleet node cards
    await page.setViewportSize({ width: 1440, height: 900 });
    await totalTrafficCard.click();
    await expect(page).toHaveURL(/\/subscriptions$/);

    await page.goto('/');
    await page.getByTestId('overview-kpi-grid').locator('a', { hasText: 'Cluster Throughput' }).click();
    await expect(page).toHaveURL(/\/nodes$/);

    await page.goto('/');
    await page.getByTestId('overview-kpi-grid').locator('a', { hasText: 'Active Nodes' }).click();
    await expect(page).toHaveURL(/\/nodes$/);

    await page.goto('/');
    await page.getByTestId('overview-kpi-grid').locator('a', { hasText: 'Alerts & Attention' }).click();
    await expect(page).toHaveURL(/\/alerts\?tab=events$/);

    // Active Nodes KPI card embeds the RingGauge donut (no duplicate Fleet Distribution or IP Health cards)
    await page.goto('/');
    await expect(page.locator('section[aria-label="Fleet Distribution"]')).toHaveCount(0);
    await expect(page.locator('section[aria-label="IP Health & Active Rotations"]')).toHaveCount(0);
    const activeNodesLink = page.getByTestId('overview-kpi-grid').locator('a', { hasText: 'Active Nodes' });
    await expect(activeNodesLink).not.toContainText(/Xray \(VLESS|HAProxy \(SNI/);
    await expect(activeNodesLink.getByRole('img')).toBeVisible();
    await expect(activeNodesLink.getByText('In Sync')).toBeVisible();
    await activeNodesLink.click();
    await expect(page).toHaveURL(/\/nodes$/);

    // Clickable Recent Audit Activity card surface -> /audit
    await page.goto('/');
    await page.locator('section[aria-label="Recent Audit Activity"] li').first().click();
    await expect(page).toHaveURL(/\/audit$/);

    // Live Fleet Health node card: Sync/Restart stop propagation; card click navigates to /nodes/:id
    await page.goto('/');
    const fleetRow = page.getByTestId(`fleet-node-row-${xrayNode.id}`);
    await fleetRow.getByRole('button', { name: `Sync ${xrayNode.name}` }).click();
    await expect(page.getByText('Node synced')).toBeVisible();
    await expect(page).toHaveURL(/\/$/);

    await fleetRow.getByRole('button', { name: `Restart ${xrayNode.name}` }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page).toHaveURL(/\/$/);

    await fleetRow.click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${xrayNode.id}$`));
    assertNoErrors();
  });

  test('R2.5 Node Detail Core Driver switch confirmation (409 blocking chain error + successful switch)', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page, { allowHttp409: true });
    await page.setViewportSize({ width: 1440, height: 900 });

    const boundNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.51',
      public_ipv6: '2001:db8::51',
    });
    const blockingChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: boundNode.id }],
      { name: 'blocking-xray-chain', egress_mode: 'direct', entry_port: 0 },
    );
    const freeNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: 'eu-spare-02',
      public_domain: 'eu-spare-02.example.com',
      public_ipv4: '198.51.100.52',
      public_ipv6: '2001:db8::52',
      wg_ip: '10.250.0.52',
    });
    await waitForNodeMetrics(api, boundNode.id);

    await injectSessionCookies(page, api);

    // Clickable Nodes table row shows IPv6 in Endpoints and navigates directly to /nodes/:id
    await page.goto('/nodes');
    const boundRow = page.locator('tr', { hasText: boundNode.name });
    await expect(boundRow.getByTestId(`node-endpoint-ipv6-${boundNode.id}`)).toContainText('2001:db8::51');
    await boundRow.click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${boundNode.id}$`));

    // Header is strictly read-only (NO Core Driver switcher) and shows IPv6 in Endpoints
    await expect(page.getByRole('radiogroup', { name: /core driver/i })).toHaveCount(0);
    await expect(page.getByTestId('node-core-status')).toContainText('Xray');
    await expect(page.getByTestId('header-endpoint-ipv6')).toContainText('2001:db8::51');
    await maybeCaptureR2Screenshot(page, 'node-detail-1440.png');

    // 1. Chain-referenced node -> open Core tab -> Deactivate Core -> 409 Conflict dialog with blocking chain link
    await page.locator('#node-tab-core').click();
    await page.getByTestId('deactivate-core-btn').click();
    const confirmDialog = page.getByRole('alertdialog');
    await expect(confirmDialog).toContainText(`Deactivate core on ${boundNode.name}?`);
    await confirmDialog.getByRole('button', { name: 'Deactivate Core' }).click();

    const conflictDialog = page.getByRole('alertdialog');
    await expect(
      conflictDialog.getByRole('heading', { name: 'Cannot Deactivate Core · 409 Conflict' }),
    ).toBeVisible();
    const blockingLink = conflictDialog.getByRole('link', { name: new RegExp(blockingChain.name) });
    await expect(blockingLink).toBeVisible();
    await blockingLink.click();
    await expect(page).toHaveURL(new RegExp(`/chains/${blockingChain.id}$`));

    // 2. Unreferenced node -> Core tab -> Deactivate Core -> Core Setup -> Activate HAProxy -> remounts HAProxy Workbench
    await page.goto(`/nodes/${freeNode.id}?tab=core`);
    await page.getByTestId('deactivate-core-btn').click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Deactivate Core' }).click();

    await expect(page.getByText('Core deactivated')).toBeVisible();
    await expect(page.getByTestId('node-core-setup-view')).toBeVisible();
    await page.getByTestId('activate-core-haproxy').click();

    await expect(page.getByRole('heading', { level: 1, name: 'Configure HAProxy' })).toBeVisible();
    await page.getByRole('button', { name: 'Activate & Apply' }).click();
    await expect(page.getByTestId('core-runtime-card')).toContainText('HAProxy');
    assertNoErrors();
  });

  test('R2.6 Chains Probe All, /chains/:id live probe break canvas, and /chains/new drag reorder + zoom/Auto-Fit', async ({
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

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.61',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.62',
      }),
    );
    const gateway = await apiSeed.createGateway(api, 'socks', { name: 'gw-exit-01' });

    const healthyChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      {
        name: 'eu-direct-healthy',
        label: 'Direct EU Edge',
        entry_port: 0,
        enabled: true,
        egress_mode: 'direct',
      },
    );
    const brokenChain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      {
        name: 'de-eu-relay-gw',
        label: 'DE Relay -> EU Edge -> Gateway',
        entry_port: 10443,
        enabled: true,
        egress_mode: 'gateway',
        gateway_id: gateway.id,
      },
    );
    const disabledChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      {
        name: 'staging-disabled',
        label: 'Standby Route',
        entry_port: 0,
        enabled: false,
        egress_mode: 'direct',
      },
    );

    // Make secondaryMockAgent fail transit probe so Probe All produces a realistic mixed pass/fail table
    await secondaryMockAgent.setOptions({ failProbe: true });
    await mockAgent.setOptions({ failProbe: false, rttMs: 22 });

    await injectSessionCookies(page, api);
    await page.goto('/chains');

    // Clean list (no bottom topology panel) + Probe All populates table live
    await expect(page.getByTestId('chain-canvas-section')).toHaveCount(0);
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

    await maybeCaptureR2Screenshot(page, 'chains-list-1440.png');

    // Row click navigates directly to /chains/:id -> Probe Chain renders live crimson break directly on canvas
    await page.locator('tr', { hasText: brokenChain.name }).click();
    await expect(page).toHaveURL(new RegExp(`/chains/${brokenChain.id}$`));
    await expect(page.getByTestId('chain-canvas-section')).toBeVisible();

    await page.getByRole('button', { name: 'Probe Chain' }).click();
    const breakBadge = page.locator('[data-testid^="canvas-edge-break-"]').first();
    await expect(breakBadge).toBeVisible();
    const breakError = page.locator('[data-testid^="canvas-edge-error-"]').first();
    await expect(breakError).toBeVisible();
    await expect(breakError).toContainText(/simulated transit probe failure/i);
    await expect(page.locator('[data-probe-state="fail"]').first()).toBeVisible();
    await expect(page.getByTestId('chain-probe-table')).toContainText(/failed/i);

    // Dismiss stacked notifications so the full interactive canvas is unobstructed in QA capture
    const dismissToastBtns = page.locator('[role="status"] button, [role="alert"] button[aria-label]');
    const toastCount = await dismissToastBtns.count();
    for (let i = toastCount - 1; i >= 0; i -= 1) {
      await dismissToastBtns
        .nth(i)
        .click()
        .catch(() => {});
    }

    await maybeCaptureR2Screenshot(page, 'chain-detail-canvas-1440.png');

    // /chains/new: full-card hop drag reorder + zoom toolbar (− / % / + / Fit · Auto)
    await page.goto('/chains/new');
    await expect(page.getByTestId('chain-canvas-section')).toBeVisible();

    // Insert 2nd hop via Resource Catalog and reorder via full-card drag
    await expectRadixSelectValue(page.locator('#hop-target-0'), String(xrayNode.id));
    await page
      .locator('main#main-content')
      .getByRole('button', { name: new RegExp(haproxyNode.name) })
      .click();
    await expectRadixSelectValue(page.locator('#hop-target-1'), String(haproxyNode.id));

    const hop1Box = await page.getByTestId('canvas-hop-node-1').boundingBox();
    const hop0Box = await page.getByTestId('canvas-hop-node-0').boundingBox();
    expect(hop1Box).not.toBeNull();
    expect(hop0Box).not.toBeNull();
    await page.mouse.move(hop1Box!.x + 24, hop1Box!.y + 18);
    await page.mouse.down();
    await page.mouse.move(hop1Box!.x + 12, hop1Box!.y + 18, { steps: 3 });
    await page.mouse.move(hop0Box!.x + 24, hop0Box!.y + 18, { steps: 10 });
    await page.mouse.up();
    await expectRadixSelectValue(page.locator('#hop-target-0'), String(haproxyNode.id));
    await expectRadixSelectValue(page.locator('#hop-target-1'), String(xrayNode.id));
    // Wait past @dnd-kit AbstractPointerSensor's 50ms document capture click-suppression detach timer.
    await page.waitForTimeout(80);

    // Zoom controls: Auto-Fit active initially -> Zoom out -> Zoom in -> Fit resets Auto-Fit
    const zoomToolbar = page.getByRole('toolbar', { name: 'Canvas zoom controls' });
    const fitBtn = zoomToolbar.getByTestId('canvas-zoom-fit-btn');
    const transformLayer = page.getByTestId('canvas-transform-layer');
    const readout = zoomToolbar.getByTestId('canvas-zoom-readout');

    await expect(fitBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(transformLayer).toHaveAttribute('data-auto-fit', 'true');
    const initialScale = Number.parseFloat((await transformLayer.getAttribute('data-zoom-scale')) ?? '1');

    await zoomToolbar.getByRole('button', { name: 'Zoom out canvas' }).click();
    await expect(fitBtn).toHaveAttribute('aria-pressed', 'false');
    await expect(transformLayer).toHaveAttribute('data-auto-fit', 'false');
    const zoomedOutScale = Number.parseFloat((await transformLayer.getAttribute('data-zoom-scale')) ?? '1');
    expect(zoomedOutScale).toBeLessThan(initialScale);
    await expect(readout).toContainText(`${Math.round(zoomedOutScale * 100)}%`);

    await zoomToolbar.getByRole('button', { name: 'Zoom in canvas' }).click();
    const zoomedInScale = Number.parseFloat((await transformLayer.getAttribute('data-zoom-scale')) ?? '1');
    expect(zoomedInScale).toBeGreaterThan(zoomedOutScale);

    await fitBtn.click();
    await expect(fitBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(transformLayer).toHaveAttribute('data-auto-fit', 'true');

    // Cleanly discard dirty draft
    await page.getByRole('button', { name: 'Cancel' }).click();
    await page.getByRole('button', { name: 'Discard Changes' }).click();
    await expect(page).toHaveURL(/\/chains$/);
    assertNoErrors();
  });

  test('R2.7 Users IP Activity, User Detail IP log, Subscriptions multi-IP Online IPs chips, and always-visible inline filters', async ({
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
      name: 'eu-edge-01',
      public_ipv4: '198.51.100.71',
    });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: 'eu-users-chain',
      egress_mode: 'direct',
      entry_port: 0,
    });
    const activeUser = await apiSeed.createUser(api, {
      username: 'elena_ops',
      display_name: 'Elena Ops',
      telegram_id: '@elena_ops',
    });
    await apiSeed.createUser(api, {
      username: 'mark_standby',
      display_name: 'Mark Standby',
      status: 'disabled',
    });
    const subLaptop = await apiSeed.createSubscription(api, activeUser.id, {
      name: 'laptop',
      chain_ids: [chain.id],
      traffic_limit_bytes: 107_374_182_400,
    });
    const subPhone = await apiSeed.createSubscription(api, activeUser.id, {
      name: 'phone',
      chain_ids: [chain.id],
      traffic_limit_bytes: 53_687_091_200,
    });

    // Report real live client IPs from mockAgent -> polled by waygated into subscription.connected_ip
    await mockAgent.setOptions({
      userOnlineIps: [
        { email: subLaptop.xray_email, ip: '198.51.100.72' },
        { email: subPhone.xray_email, ip: '198.51.100.73' },
      ],
    });
    await expect
      .poll(
        async () => {
          const list = await api.get<SubscriptionListResponse>('/api/v1/subscriptions');
          const laptop = list.items.find((s) => s.id === subLaptop.id);
          const phone = list.items.find((s) => s.id === subPhone.id);
          return laptop?.connected_ip === '198.51.100.72' && phone?.connected_ip === '198.51.100.73';
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await injectSessionCookies(page, api);
    await page.goto('/users');

    // Users IP Activity column shows compact 1 IP + "+1 more" pill and HoverPopover with full list
    await expect(page.getByRole('columnheader', { name: 'IP Activity' })).toBeVisible();
    const userRow = page.locator('tr', { hasText: activeUser.username });
    await expect(userRow.getByTestId('user-ip-activity-primary')).toContainText(/198\.51\.100\.7[23]/);
    await expect(userRow.getByTestId('user-ip-activity-primary')).not.toContainText(/laptop|phone/);
    await expect(userRow.getByTestId('user-ip-activity-more')).toContainText('+1 more');

    const ipTrigger = userRow.getByTestId('user-ip-activity-trigger');
    await ipTrigger.hover();
    const ipPopover = page.getByTestId('user-ip-activity-popover');
    await expect(ipPopover).toBeVisible();
    await expect(ipPopover).toContainText('198.51.100.72');
    await expect(ipPopover).toContainText('laptop');
    await expect(ipPopover).toContainText('198.51.100.73');
    await expect(ipPopover).toContainText('phone');

    // Keyboard accessibility: Escape closes, Enter reopens
    await page.keyboard.press('Escape');
    await expect(ipPopover).toBeHidden();
    await ipTrigger.focus();
    await page.keyboard.press('Enter');
    await expect(ipPopover).toBeVisible();
    await page.keyboard.press('Escape');

    await maybeCaptureR2Screenshot(page, 'users-1440.png');

    // Clicking username link navigates to User Detail with compact summary & IP Activity
    await page.getByRole('link', { name: activeUser.username, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/users/${activeUser.id}$`));
    const ipLog = page.getByTestId('user-ip-activity-log');
    await expect(ipLog).toBeVisible();
    await expect(ipLog).toContainText('198.51.100.72');
    await expect(ipLog).toContainText('laptop');
    await expect(ipLog).toContainText('198.51.100.73');
    await expect(ipLog).toContainText('phone');
    await expect(ipLog.getByTestId('user-ip-activity-entry')).toHaveCount(2);

    // Subscriptions page renders live Online IPs chips from backend
    await page.goto('/subscriptions');
    await expect(page.getByRole('columnheader', { name: 'Online IPs' })).toBeVisible();
    const laptopSubRow = page.locator('tr', { hasText: 'laptop' });
    await expect(laptopSubRow.getByTestId('online-ip-chip')).toContainText('198.51.100.72');
    const phoneSubRow = page.locator('tr', { hasText: 'phone' });
    await expect(phoneSubRow.getByTestId('online-ip-chip')).toContainText('198.51.100.73');

    // Verify multi-IP chip rendering + "+1" overflow badge on Subscriptions when a subscription reports 4 IPs
    await page.route('**/api/v1/subscriptions*', async (route) => {
      if (route.request().method() !== 'GET') {
        await route.continue();
        return;
      }
      const res = await route.fetch();
      const body = (await res.json()) as { items?: SubscriptionDTO[] };
      if (Array.isArray(body.items)) {
        body.items = body.items.map((item) =>
          item.id === subLaptop.id
            ? {
                ...item,
                connected_ip: '198.51.100.72, 198.51.100.74, 198.51.100.75, 198.51.100.76',
              }
            : item,
        );
      }
      await route.fulfill({ response: res, json: body });
    });
    await page.reload();
    const multiIpRow = page.locator('tr', { hasText: 'laptop' });
    await expect(multiIpRow.getByTestId('online-ip-chip')).toHaveCount(3);
    await expect(multiIpRow.getByTestId('online-ips-overflow')).toContainText('+1');
    await multiIpRow.getByTestId('online-ips-trigger').hover();
    const onlineIpsPopover = page.getByTestId('online-ips-popover');
    await expect(onlineIpsPopover).toBeVisible();
    await expect(onlineIpsPopover).toContainText('198.51.100.76');
    await page.keyboard.press('Escape');
    await expect(onlineIpsPopover).toBeHidden();
    await page.unroute('**/api/v1/subscriptions*');

    // Always-visible inline filters & zero toggleable "Filters" button across all 9 domains
    const inlineFilterDomains: ReadonlyArray<{ route: string; expectedControl: string }> = [
      { route: '/nodes', expectedControl: 'Search nodes' },
      { route: '/gateways', expectedControl: 'Search gateways' },
      { route: '/providers', expectedControl: 'Search providers' },
      { route: '/chains', expectedControl: 'Filter chains' },
      { route: '/users', expectedControl: 'Search users' },
      { route: '/subscriptions', expectedControl: 'Search subscriptions' },
      { route: '/alerts', expectedControl: 'Search alert events' },
      { route: '/audit', expectedControl: 'Actor' },
    ];

    for (const domain of inlineFilterDomains) {
      await page.goto(domain.route);
      await expect(page.getByRole('button', { name: /^Filters(\s*\(\d+\))?$/i })).toHaveCount(0);
      await expect(page.getByLabel(domain.expectedControl).first()).toBeVisible();
      await expect(page.locator('select:not([aria-hidden="true"])')).toHaveCount(0);
    }

    assertNoErrors();
  });
});
