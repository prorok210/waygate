import fs from 'node:fs';
import path from 'node:path';
import type { ConsoleMessage, Locator, Page } from '@playwright/test';
import type {
  NodeConfigSnapshotDTO,
  NodeDetailDTO,
  NodeDTO,
  SubscriptionListResponse,
} from '../../src/api/types';
import { expectRadixSelectValue, selectRadixOption } from '../fixtures/radix-select';
import { buildHaproxyNodePayload } from '../fixtures/test-data';
import {
  type ApiTestClient,
  apiSeed,
  assertNoSymlinksOnPath,
  expect,
  test,
} from '../fixtures/waygated-harness';

const R3_SCREENSHOT_DIR = process.env.WAYGATE_R3_SCREENSHOT_DIR?.trim() || '';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];

  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg: ConsoleMessage) => {
    if (msg.type() !== 'error') return;
    consoleErrors.push(msg.text());
  });

  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

async function maybeCaptureR3Screenshot(page: Page, filename: string): Promise<void> {
  if (!R3_SCREENSHOT_DIR) return;
  fs.mkdirSync(R3_SCREENSHOT_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(R3_SCREENSHOT_DIR);
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await page.screenshot({ path: path.join(R3_SCREENSHOT_DIR, filename), fullPage: false });
}

async function assertVisiblePillsAligned(page: Page, routeLabel: string, minPills = 1): Promise<void> {
  await page.evaluate(async () => {
    await document.fonts.ready;
  });

  type PillMetric = {
    text: string;
    lineHeightPx: number;
    fontSizePx: number;
    height: number;
    hasLabel: boolean;
    deltaY: number;
  };

  let pillMetrics: PillMetric[] = [];
  await expect
    .poll(
      async () => {
        pillMetrics = await page.evaluate(() => {
          const pills = Array.from(
            document.querySelectorAll('header .waygate-pill, aside .waygate-pill, main .waygate-pill'),
          ).filter((el) => {
            const cs = getComputedStyle(el);
            const rect = el.getBoundingClientRect();
            return (
              el.getClientRects().length > 0 &&
              rect.width > 0 &&
              rect.height > 0 &&
              cs.visibility !== 'hidden'
            );
          });
          return pills.map((el) => {
            const cs = getComputedStyle(el);
            const rect = el.getBoundingClientRect();
            const labels = Array.from(el.querySelectorAll('.waygate-pill-label, .waygate-pill-label-lower'));
            if (labels.length === 0) {
              return {
                text: (el.textContent ?? '').trim(),
                lineHeightPx: Number.parseFloat(cs.lineHeight),
                fontSizePx: Number.parseFloat(cs.fontSize),
                height: Math.round(rect.height),
                hasLabel: false,
                deltaY: Number.POSITIVE_INFINITY,
              };
            }
            const rects = labels.map((label) => label.getBoundingClientRect());
            const top = Math.min(...rects.map((r) => r.top));
            const bottom = Math.max(...rects.map((r) => r.bottom));
            return {
              text: (el.textContent ?? '').trim(),
              lineHeightPx: Number.parseFloat(cs.lineHeight),
              fontSizePx: Number.parseFloat(cs.fontSize),
              height: Math.round(rect.height),
              hasLabel: true,
              deltaY: Math.abs(top - rect.top - (rect.bottom - bottom)),
            };
          });
        });
        return pillMetrics.length;
      },
      { timeout: 10_000, message: `Expected >= ${minPills} visible .waygate-pill on ${routeLabel}` },
    )
    .toBeGreaterThanOrEqual(minPills);
  for (const metric of pillMetrics) {
    expect(
      metric.hasLabel,
      `Pill "${metric.text}" on ${routeLabel} missing .waygate-pill-label* wrapper`,
    ).toBe(true);
    expect(
      Math.abs(metric.lineHeightPx - metric.fontSizePx),
      `Unexpected line-height (${metric.lineHeightPx}px vs ${metric.fontSizePx}px) for pill "${metric.text}" on ${routeLabel}`,
    ).toBeLessThanOrEqual(0.5);
    expect(
      metric.height,
      `Pill "${metric.text}" on ${routeLabel} unexpectedly tall (${metric.height}px)`,
    ).toBeLessThanOrEqual(46);
    expect(
      metric.deltaY,
      `Pill "${metric.text}" on ${routeLabel} off-center vertically (${metric.deltaY}px)`,
    ).toBeLessThanOrEqual(2);
  }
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

async function assertZeroDoublePlusButtons(page: Page, routeLabel: string): Promise<void> {
  const violations = await page.evaluate(() => {
    const issues: string[] = [];
    for (const btn of Array.from(document.querySelectorAll('button'))) {
      const rect = btn.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const style = getComputedStyle(btn);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      const text = (btn.innerText || btn.textContent || '').trim();
      const hasSvg = btn.querySelector('svg') !== null;
      if (/\+\s*\+/.test(text)) {
        issues.push(`double-plus text: "${text}"`);
      }
      if (hasSvg && /^\+\s+\S/.test(text)) {
        issues.push(`icon + leading plus text: "${text}"`);
      }
    }
    return issues;
  });

  expect(violations, `Double-plus button violations on ${routeLabel}`).toEqual([]);
}

async function assertCenteredDialog(dialog: Locator, viewportWidth: number, label: string): Promise<void> {
  await expect(dialog).toBeVisible();
  const box = await dialog.boundingBox();
  expect(box, `${label} boundingBox should exist`).not.toBeNull();
  if (!box) return;
  const centerX = box.x + box.width / 2;
  expect(
    Math.abs(centerX - viewportWidth / 2),
    `${label} should be horizontally centered (centerX=${centerX}, viewportCenter=${viewportWidth / 2})`,
  ).toBeLessThanOrEqual(24);
  expect(
    box.x + box.width,
    `${label} should not be right-edge pinned (right=${box.x + box.width})`,
  ).toBeLessThan(viewportWidth - 40);
}

async function assertRightSideDrawer(drawer: Locator, viewportWidth: number, label: string): Promise<void> {
  await expect(drawer).toBeVisible();
  await expect
    .poll(async () => {
      const current = await drawer.boundingBox();
      if (!current) return Number.POSITIVE_INFINITY;
      return Math.abs(current.x + current.width - viewportWidth);
    })
    .toBeLessThanOrEqual(24);
  const box = await drawer.boundingBox();
  expect(box, `${label} boundingBox should exist`).not.toBeNull();
  if (!box) return;
  const rightEdge = box.x + box.width;
  expect(
    Math.abs(rightEdge - viewportWidth),
    `${label} should be pinned to right edge (rightEdge=${rightEdge}, viewportWidth=${viewportWidth})`,
  ).toBeLessThanOrEqual(24);
  const centerX = box.x + box.width / 2;
  expect(
    Math.abs(centerX - viewportWidth / 2),
    `${label} should not be centered (centerX=${centerX})`,
  ).toBeGreaterThan(100);
}

test.describe('Round-3 UX Polish — Shell, Uniform Hover, Cluster Telemetry, Users, Chains Popover & Unified Dialogs', () => {
  test.setTimeout(90_000);

  test('R3.1 Zero double-+ buttons across Alerts, Users, Overview, IP Lifecycle, and Command Palette', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_ipv4: '198.51.100.11',
    });
    const user = await apiSeed.createUser(api, { username: 'elena_ops', display_name: 'Elena Ops' });
    await apiSeed.createAlertRule(api, {
      name: 'High CPU Triage',
      metric: 'cpu_pct',
      operator: '>',
      threshold: 85,
      duration_sec: 60,
      severity: 'warning',
    });
    await apiSeed.createAlertMute(api, { node_id: node.id, preset: '1h', reason: 'Maintenance window' });

    await injectSessionCookies(page, api);

    // Overview (seeded): header omits Add Node & Run IP Checks
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Add Node', exact: true })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Run IP Checks', exact: true })).toHaveCount(0);
    await assertZeroDoublePlusButtons(page, '/ (seeded)');

    // Alerts: Events, Rules, Mutes
    await page.goto('/alerts?tab=rules');
    await expect(page.getByRole('heading', { level: 1, name: 'Alerts & Incident Triage' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Create Mute', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'New Rule', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'New Custom Rule', exact: true })).toBeVisible();
    await assertZeroDoublePlusButtons(page, '/alerts?tab=rules');
    await maybeCaptureR3Screenshot(page, 'alerts-buttons-1440.png');

    await page.goto('/alerts?tab=mutes');
    await expect(page.locator('table').getByText('Maintenance window')).toBeVisible();
    await assertZeroDoublePlusButtons(page, '/alerts?tab=mutes');

    // Users
    await page.goto('/users');
    await expect(page.getByRole('link', { name: user.username })).toBeVisible();
    await expect(page.getByRole('button', { name: 'New User', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Add Subscription', exact: true })).toBeVisible();
    await assertZeroDoublePlusButtons(page, '/users');

    // Node IP Center
    await page.goto(`/nodes/${node.id}?tab=ip`);
    await expect(page.getByRole('heading', { name: 'Node IP Center & Providers' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Change IP', exact: true })).toBeVisible();
    await assertZeroDoublePlusButtons(page, `/nodes/${node.id}?tab=ip`);

    // Command Palette quick actions contain no leading "+ "
    await page.keyboard.press('Control+k');
    const palette = page.getByRole('dialog', { name: 'Command palette and search' });
    await expect(palette).toBeVisible();
    const quickActionTexts = await palette.getByRole('option').allInnerTexts();
    for (const optionText of quickActionTexts) {
      expect(optionText.trim()).not.toMatch(/^\+\s+/);
    }
    await page.keyboard.press('Escape');

    assertNoErrors();
  });

  test('R3.2 Single desktop logo and top-left sidebar toggle at 1440x900; mobile top bar brand at 390x844', async ({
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
      public_ipv4: '198.51.100.12',
    });
    await waitForNodeMetrics(api, xrayNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();

    const getVisibleBrandLogos = () =>
      page.evaluate(() =>
        Array.from(document.querySelectorAll('a[aria-label="waygate"]'))
          .filter((el) => {
            const rect = el.getBoundingClientRect();
            const style = getComputedStyle(el);
            return (
              rect.width > 0 && rect.height > 0 && style.display !== 'none' && style.visibility !== 'hidden'
            );
          })
          .map((el) => ({
            container: el.closest('header, aside')?.tagName.toLowerCase() ?? 'other',
            text: (el.textContent ?? '').trim(),
          })),
      );

    // Desktop expanded by default: single visible brand link in full-width header with wordmark, zero logo in aside
    const expandedLogos = await getVisibleBrandLogos();
    expect(expandedLogos).toEqual([{ container: 'header', text: 'waygate' }]);

    const rail = page.locator('aside[aria-label="Sidebar rail"]');
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail.getByTestId('sidebar-toggle')).toBeVisible();
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);

    // Collapse via explicit toggle -> 64px rail, still 1 logo total in header
    await rail.getByTestId('sidebar-toggle').click();
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);
    const collapsedLogos = await getVisibleBrandLogos();
    expect(collapsedLogos).toEqual([{ container: 'header', text: 'waygate' }]);

    // Hover collapsed rail -> auto-expands to 232px overlay below header, still 1 logo total in header
    await rail.hover();
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
    expect(await getVisibleBrandLogos()).toEqual([{ container: 'header', text: 'waygate' }]);

    await page.mouse.move(700, 400);
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(64);

    // Pin back via explicit toggle -> 232px docked sidebar, single brand remains in header
    await rail.getByTestId('sidebar-toggle').click();
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail).toHaveAttribute('data-pinned', 'true');
    await expect.poll(async () => Math.round((await rail.boundingBox())?.width ?? 0)).toBe(232);
    expect(await getVisibleBrandLogos()).toEqual([{ container: 'header', text: 'waygate' }]);

    // Mobile 390x844: top bar shows single visible brand link and responsive layout has zero overflow
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
    const mobileLogos = await getVisibleBrandLogos();
    expect(mobileLogos).toHaveLength(1);
    expect(mobileLogos[0]?.container).toBe('header');

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow).toBeLessThanOrEqual(0);
    await maybeCaptureR3Screenshot(page, 'overview-390.png');

    assertNoErrors();
  });

  test('R3.3 Nodes uniform row hover across sticky/middle cells and Transport pills with zero managed noise', async ({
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
      public_ipv4: '198.51.100.21',
      client_transport: 'xhttp',
      transit_transport: 'vision',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.22',
      }),
    );
    await waitForNodeMetrics(api, xrayNode.id);
    await waitForNodeMetrics(api, haproxyNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/nodes');

    await expect(page.getByRole('columnheader', { name: 'Transport' })).toBeVisible();

    const xrayRow = page.locator('tbody tr', { hasText: xrayNode.name });
    const haproxyRow = page.locator('tbody tr', { hasText: haproxyNode.name });
    await expect(xrayRow.getByTestId('node-transport-client')).toContainText(/client.*xhttp/i);
    await expect(xrayRow.getByTestId('node-transport-transit')).toContainText(/transit.*vision/i);
    await expect(haproxyRow.getByTestId('node-transport-l4')).toContainText('L4 · passthrough');

    // Zero "managed" config-mode noise anywhere on Nodes inventory
    const mainText = await page.locator('main#main-content').innerText();
    expect(mainText).not.toMatch(/\bmanaged\b/i);

    // Record idle background color on first cell, then hover row and wait for 150ms transition to settle
    const idleBg = await xrayRow
      .locator('td')
      .first()
      .evaluate((el) => getComputedStyle(el).backgroundColor);

    await xrayRow.locator('td').nth(2).hover();
    await expect
      .poll(
        async () => {
          const bgs = await xrayRow.evaluate((row) => {
            const cells = Array.from(row.querySelectorAll('td'));
            if (cells.length < 3) return null;
            const first = getComputedStyle(cells[0]!).backgroundColor;
            const middle = getComputedStyle(cells[Math.floor(cells.length / 2)]!).backgroundColor;
            const last = getComputedStyle(cells[cells.length - 1]!).backgroundColor;
            return { first, middle, last };
          });
          if (!bgs) return false;
          return bgs.first !== idleBg && bgs.first === bgs.middle && bgs.last === bgs.middle;
        },
        { timeout: 3_000, intervals: [100, 150, 200] },
      )
      .toBe(true);

    const hoveredCellBgs = await xrayRow.evaluate((row) => {
      const cells = Array.from(row.querySelectorAll('td'));
      return {
        first: getComputedStyle(cells[0]!).backgroundColor,
        middle: getComputedStyle(cells[Math.floor(cells.length / 2)]!).backgroundColor,
        last: getComputedStyle(cells[cells.length - 1]!).backgroundColor,
      };
    });
    expect(hoveredCellBgs.first).toBe(hoveredCellBgs.middle);
    expect(hoveredCellBgs.last).toBe(hoveredCellBgs.middle);
    expect(hoveredCellBgs.first).not.toBe('rgba(0, 0, 0, 0)');
    expect(hoveredCellBgs.first).not.toBe(idleBg);

    await maybeCaptureR3Screenshot(page, 'nodes-transport-hover-1440.png');

    // Also verify zero "managed" config-mode noise and clean live vitals on Node Detail Overview (/nodes/:id?tab=overview)
    await page.goto(`/nodes/${xrayNode.id}?tab=overview`);
    await expect(page.getByRole('heading', { level: 1, name: xrayNode.name })).toBeVisible();
    await expect(page.getByTestId('node-overview-vitals')).toBeVisible();
    await expect(page.getByText('Config Hash')).toHaveCount(0);
    const nodeDetailText = await page.locator('main#main-content').innerText();
    expect(nodeDetailText).not.toMatch(/\bmanaged\b/i);
    assertNoErrors();
  });

  test('R3.4 Overview Cluster Telemetry defaults to All Nodes, switches to single node, and chart SVG fills >=90% width', async ({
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
      public_ipv4: '198.51.100.31',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.32',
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
    const user = await apiSeed.createUser(api, { username: 'alex_ops', display_name: 'Alex Ops' });
    const sub = await apiSeed.createSubscription(api, user.id, {
      name: 'macbook-pro',
      chain_ids: [chain.id],
      traffic_limit_bytes: 536_870_912_000,
    });
    await mockAgent.setOptions({
      userTraffic: [{ email: sub.xray_email, uplink_bytes: 21_474_836_480, downlink_bytes: 85_899_345_920 }],
    });
    await expect
      .poll(
        async () => {
          const list = await api.get<SubscriptionListResponse>('/api/v1/subscriptions');
          return (list.items.find((s) => s.id === sub.id)?.traffic_used_bytes ?? 0) > 0;
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);
    await mockAgent.setOptions({ userTraffic: [] });

    await waitForNodeMetrics(api, xrayNode.id);
    await waitForNodeMetrics(api, haproxyNode.id);

    await injectSessionCookies(page, api);
    await page.goto('/');

    const clusterSection = page.locator('section[aria-label="Cluster Telemetry"]');
    await expect(clusterSection).toBeVisible();
    const targetSelect = page.getByRole('combobox', { name: 'Telemetry node' });
    await expectRadixSelectValue(targetSelect, 'all');
    await expect(targetSelect).toContainText('All Nodes (2)');

    // Wait for Recharts SVG plot to render and verify full-width ResponsiveContainer geometry (>=90% of card width)
    const chartImg = clusterSection.locator('[role="img"]');
    await expect(chartImg).toBeVisible();
    const chartSvg = chartImg.locator('svg.recharts-surface').first();
    await expect(chartSvg).toBeVisible();
    await expect
      .poll(async () => {
        const [cardBox, svgBox] = await Promise.all([clusterSection.boundingBox(), chartSvg.boundingBox()]);
        if (!cardBox || !svgBox || cardBox.width <= 0) return 0;
        return svgBox.width / cardBox.width;
      })
      .toBeGreaterThanOrEqual(0.9);

    const viewBoxAttr = await chartSvg.getAttribute('viewBox');
    expect(viewBoxAttr).toBeTruthy();
    const viewBoxWidth = Number.parseFloat((viewBoxAttr ?? '0 0 0 0').split(/\s+/)[2] ?? '0');
    expect(viewBoxWidth).toBeGreaterThan(680);

    // Verify stable readout position (no jump on hover) and real units on Overview tabs
    const clusterReadout = clusterSection.getByTestId('telemetry-chart-tooltip');
    await expect(clusterReadout).toBeVisible();
    const readoutBeforeHover = await clusterReadout.boundingBox();
    const plotSurface = clusterSection.getByTestId('telemetry-plot-surface');
    const plotBox = await plotSurface.boundingBox();
    expect(readoutBeforeHover).not.toBeNull();
    expect(plotBox).not.toBeNull();
    if (readoutBeforeHover && plotBox) {
      await page.mouse.move(plotBox.x + plotBox.width * 0.35, plotBox.y + plotBox.height * 0.5);
      const readoutDuringHover = await clusterReadout.boundingBox();
      expect(readoutDuringHover).not.toBeNull();
      expect(Math.abs(readoutDuringHover!.y - readoutBeforeHover.y)).toBeLessThanOrEqual(4);
      await expect(clusterReadout).not.toContainText('% vs avg');
      await page.mouse.move(plotBox.x - 12, plotBox.y - 12);
    }

    await clusterSection.getByRole('tab', { name: 'RAM' }).click();
    await expect(clusterReadout).toContainText(/MiB|GiB/);
    await expect(clusterReadout).not.toContainText('% vs avg');

    await clusterSection.getByRole('tab', { name: 'Active Users' }).click();
    await expect(clusterReadout).toContainText(/users/);
    await expect(clusterReadout).not.toContainText('% vs avg');
    await clusterSection.getByRole('tab', { name: 'Throughput' }).click();

    await maybeCaptureR3Screenshot(page, 'overview-cluster-1440.png');

    // Switch to specific single node -> updates heading to Node Telemetry & shows Open node link
    await selectRadixOption(page, targetSelect, String(xrayNode.id));
    const singleNodeSection = page.locator('section[aria-label="Node Telemetry"]');
    await expect(singleNodeSection).toBeVisible();
    await expect(singleNodeSection.getByRole('link', { name: 'Open node' })).toHaveAttribute(
      'href',
      `/nodes/${xrayNode.id}?tab=overview`,
    );

    const singleSvg = singleNodeSection.locator('[role="img"] svg.recharts-surface').first();
    await expect(singleSvg).toBeVisible();
    await expect
      .poll(async () => {
        const [singleCardBox, singleSvgBox] = await Promise.all([
          singleNodeSection.boundingBox(),
          singleSvg.boundingBox(),
        ]);
        if (!singleCardBox || !singleSvgBox || singleCardBox.width <= 0) return 0;
        return singleSvgBox.width / singleCardBox.width;
      })
      .toBeGreaterThanOrEqual(0.9);

    // Switch back to All Nodes and verify zero "managed" noise across Cluster Overview (including Live Fleet)
    await selectRadixOption(page, targetSelect, 'all');
    await expect(clusterSection).toBeVisible();
    await expect(page.getByTestId(`fleet-node-row-${xrayNode.id}`)).toBeVisible();
    const overviewText = await page.locator('main#main-content').innerText();
    expect(overviewText).not.toMatch(/\bmanaged\b/i);
    assertNoErrors();
  });

  test('R3.9 Smooth TelemetryChart scrubbing, gap handling, real units, keyboard & Table View on Overview and Node Detail', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node1 = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-smooth-01',
      public_domain: 'eu-smooth-01.example.com',
      public_ipv4: '198.51.100.41',
    });
    const node2 = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-smooth-02',
        public_domain: 'de-smooth-02.example.com',
        public_ipv4: '198.51.100.42',
      }),
    );

    const baseTs = 1_733_072_400; // 2024-12-01 17:00 UTC
    const node1Points = [
      {
        ts: baseTs + 6,
        cpu_pct: 18,
        mem_used_bytes: 1.2 * 1024 ** 3,
        mem_total_bytes: 4 * 1024 ** 3,
        net_rx_bps: 20_000_000,
        net_tx_bps: 12_000_000,
        disk_used_pct: 32,
        load1: 0.35,
        xray_up_ratio: 1,
        active_users: 10,
      },
      {
        ts: baseTs + 60,
        cpu_pct: 28,
        mem_used_bytes: 1.6 * 1024 ** 3,
        mem_total_bytes: 4 * 1024 ** 3,
        net_rx_bps: 50_000_000,
        net_tx_bps: 35_000_000,
        disk_used_pct: 32.4,
        load1: 0.62,
        xray_up_ratio: 1,
        active_users: 16,
      },
      {
        ts: baseTs + 120,
        cpu_pct: 24,
        mem_used_bytes: 1.5 * 1024 ** 3,
        mem_total_bytes: 4 * 1024 ** 3,
        net_rx_bps: 42_000_000,
        net_tx_bps: 28_000_000,
        disk_used_pct: 32.6,
        load1: 0.54,
        xray_up_ratio: 1,
        active_users: 14,
      },
      // Gap from +120s to +720s (10 minutes)
      {
        ts: baseTs + 720,
        cpu_pct: 46,
        mem_used_bytes: 2.3 * 1024 ** 3,
        mem_total_bytes: 4 * 1024 ** 3,
        net_rx_bps: 95_000_000,
        net_tx_bps: 64_000_000,
        disk_used_pct: 33.1,
        load1: 1.12,
        xray_up_ratio: 1,
        active_users: 28,
      },
      {
        ts: baseTs + 780,
        cpu_pct: 38,
        mem_used_bytes: 2.1 * 1024 ** 3,
        mem_total_bytes: 4 * 1024 ** 3,
        net_rx_bps: 75_000_000,
        net_tx_bps: 48_000_000,
        disk_used_pct: 33.2,
        load1: 0.88,
        xray_up_ratio: 1,
        active_users: 22,
      },
    ];
    const node2Points = node1Points.map((pt) => ({
      ...pt,
      // Staggered timestamp (+45s within the same 60s bucket)
      ts: pt.ts + 39,
      net_rx_bps: Math.round(pt.net_rx_bps * 0.5),
      net_tx_bps: Math.round(pt.net_tx_bps * 0.5),
      active_users: 0,
    }));

    await page.route('**/api/v1/metrics/timeseries*', async (route) => {
      const url = new URL(route.request().url());
      const reqNodeId = Number(url.searchParams.get('node_id'));
      const reqRange = url.searchParams.get('range') || '1h';
      const points = reqNodeId === node2.id ? node2Points : node1Points;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ node_id: reqNodeId, range: reqRange, points }),
      });
    });

    await injectSessionCookies(page, api);
    await page.goto('/');

    const clusterSection = page.locator('section[aria-label="Cluster Telemetry"]');
    const readout = clusterSection.getByTestId('telemetry-chart-tooltip');
    const plotSurface = clusterSection.getByTestId('telemetry-plot-surface');
    await expect(readout).toBeVisible();
    await expect(readout).toContainText(/Mbps|Gbps/);
    await expect(readout).not.toContainText('% vs avg');

    // Verify Y-axis ticks carry units on Throughput
    const yTicksText = await clusterSection.getByTestId('telemetry-chart-ytick').allTextContents();
    expect(yTicksText.some((txt) => /(?:bps|Kbps|Mbps|Gbps)/.test(txt))).toBe(true);

    // Smooth pointer scrub at multiple positions: readout box stays anchored (no jump) and updates intermediate timestamp
    const initialReadoutBox = await readout.boundingBox();
    const gridBox = await plotSurface.locator('.recharts-cartesian-grid').boundingBox();
    expect(initialReadoutBox).not.toBeNull();
    expect(gridBox).not.toBeNull();
    if (initialReadoutBox && gridBox) {
      await page.mouse.move(gridBox.x + gridBox.width * 0.08, gridBox.y + gridBox.height * 0.5);
      await expect(readout).toContainText('17:01 UTC');
      const hoverBox = await readout.boundingBox();
      expect(hoverBox).not.toBeNull();
      expect(Math.abs(hoverBox!.y - initialReadoutBox.y)).toBeLessThanOrEqual(2);
      expect(
        Math.abs(hoverBox!.x + hoverBox!.width - (initialReadoutBox.x + initialReadoutBox.width)),
      ).toBeLessThanOrEqual(8);

      // Scrubbing inside the 10-minute collector gap displays No sample
      await page.mouse.move(gridBox.x + gridBox.width * 0.5, gridBox.y + gridBox.height * 0.5);
      await expect(readout).toContainText('No sample');

      await page.mouse.move(gridBox.x + gridBox.width * 0.96, gridBox.y + gridBox.height * 0.5);
      await expect(readout).toContainText('17:12 UTC');
    }

    // Keyboard scrubbing & Table View remain functional
    const chartImg = clusterSection.locator('[role="img"]');
    await chartImg.focus();
    await page.keyboard.press('Home');
    await expect(readout).toContainText('17:00 UTC');
    await page.keyboard.press('ArrowRight');
    await expect(readout).toContainText('17:01 UTC');

    await clusterSection.getByRole('button', { name: 'Table View' }).click();
    await expect(clusterSection.getByRole('table')).toBeVisible();
    await expect(clusterSection.getByRole('table')).not.toContainText('%');
    await clusterSection.getByRole('button', { name: 'Chart View' }).click();

    // Switch to RAM tab -> displays GiB + total capacity, zero % vs avg
    await clusterSection.getByRole('tab', { name: 'RAM' }).click();
    await expect(readout).toContainText(/GiB.*\/.*GiB/);
    await expect(readout).not.toContainText('% vs avg');

    // Navigate to Node Detail Overview and verify real units across Memory, Network, Active Users, Load1
    await page.goto(`/nodes/${node1.id}`);
    const memoryChart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'Memory Usage' }),
    });
    await expect(memoryChart.getByTestId('telemetry-chart-tooltip')).toContainText(/GiB\s*\/\s*4\.0 GiB/);
    await expect(memoryChart.getByTestId('telemetry-chart-tooltip')).not.toContainText('% vs avg');

    const networkChart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'Network Throughput' }),
    });
    await expect(networkChart.getByTestId('telemetry-chart-tooltip')).toContainText(/Mbps/);

    const usersChart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'Active Users' }),
    });
    await expect(usersChart.getByTestId('telemetry-chart-tooltip')).toContainText(/users/);
    await expect(usersChart.getByTestId('telemetry-chart-tooltip')).not.toContainText('% vs avg');

    const load1Chart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'System Load (Load1)' }),
    });
    await expect(load1Chart.getByTestId('telemetry-chart-tooltip')).toContainText(/load1/);
    await expect(load1Chart.getByTestId('telemetry-chart-tooltip')).not.toContainText('% vs avg');

    assertNoErrors();
  });

  test('R3.5 Users page expands subscriptions on row click, opens /users/:id via username link, and keeps User Detail above the fold', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, { name: 'eu-edge-01' });
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      name: 'eu-direct-chain',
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
    const sub = await apiSeed.createSubscription(api, activeUser.id, {
      name: 'macbook-pro',
      chain_ids: [chain.id],
      traffic_limit_bytes: 214_748_364_800,
    });
    await mockAgent.setOptions({ userOnlineIps: [{ email: sub.xray_email, ip: '198.51.100.72' }] });
    await expect
      .poll(
        async () => {
          const list = await api.get<SubscriptionListResponse>('/api/v1/subscriptions');
          return list.items.find((s) => s.id === sub.id)?.connected_ip === '198.51.100.72';
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await injectSessionCookies(page, api);
    await page.goto('/users');

    // Only 1 create-user CTA visible, expandable rows enabled
    await expect(page.getByRole('button', { name: /New User|Add User/i })).toHaveCount(1);
    await expect(page.getByRole('button', { name: 'New User', exact: true })).toBeVisible();

    const activeRow = page.locator('tbody tr', { hasText: activeUser.username });
    await activeRow.getByText('1 / 1 active').click();
    await expect(page).toHaveURL(/\/users$/);
    await expect(page.locator('table').getByTestId('user-expanded-subscriptions')).toContainText(
      'macbook-pro',
    );

    await maybeCaptureR3Screenshot(page, 'users-clean-1440.png');

    // Username link navigates to /users/:id with compact summary keeping Owned Subscriptions above the fold
    await page.getByRole('link', { name: activeUser.username, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/users/${activeUser.id}$`));
    await expect(page.getByRole('heading', { level: 1, name: activeUser.username })).toBeVisible();
    await expect(page.getByTestId('user-detail-summary')).toBeVisible();
    const subsTableBox = await page.locator('table').boundingBox();
    expect(subsTableBox).not.toBeNull();
    expect(subsTableBox!.y).toBeLessThan(480);
    assertNoErrors();
  });

  test('R3.6 Subscriptions N chains badge hover/focus popover lists bound chains and navigates to /chains/:id', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, { name: 'eu-edge-01' });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, { name: 'de-relay-01' }),
    );
    const chainA = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      { name: 'eu-relay-path', label: 'DE -> EU', egress_mode: 'direct', entry_port: 0 },
    );
    const chainB = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }], {
      name: 'eu-direct-fast',
      label: 'Direct EU',
      egress_mode: 'direct',
      entry_port: 10443,
    });
    const chainC = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }], {
      name: 'us-backup-edge',
      label: 'Backup US',
      egress_mode: 'direct',
      entry_port: 11443,
    });
    const chainD = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }], {
      name: 'sg-low-latency',
      label: 'Edge SG',
      egress_mode: 'direct',
      entry_port: 12443,
    });
    const user = await apiSeed.createUser(api, { username: 'elena_ops', display_name: 'Elena Ops' });
    await apiSeed.createSubscription(api, user.id, {
      name: 'macbook-pro',
      chain_ids: [chainA.id, chainB.id, chainC.id, chainD.id],
      traffic_limit_bytes: 536_870_912_000,
    });

    await injectSessionCookies(page, api);
    await page.goto('/subscriptions');

    const subRow = page.locator('tbody tr', { hasText: 'macbook-pro' });
    await expect(subRow.getByRole('link', { name: chainA.name, exact: true })).toHaveAttribute(
      'href',
      `/chains/${chainA.id}`,
    );
    await expect(subRow.getByRole('link', { name: chainB.name, exact: true })).toHaveAttribute(
      'href',
      `/chains/${chainB.id}`,
    );

    const chainsTrigger = subRow.getByTestId('subscription-chains-trigger');
    await expect(chainsTrigger).toBeVisible();
    await expect(chainsTrigger).toContainText('+2 more');
    await expect(chainsTrigger).toHaveAttribute('aria-expanded', 'false');

    // Hover over +N more pill -> popover opens listing remaining chains with links and no UUIDs
    await chainsTrigger.hover();
    const popover = page.getByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
    await expect(chainsTrigger).toHaveAttribute('aria-expanded', 'true');
    await expect(popover.getByRole('link')).toHaveCount(2);
    await expect(popover.getByRole('link', { name: chainC.name, exact: true })).toHaveAttribute(
      'href',
      `/chains/${chainC.id}`,
    );
    await expect(popover.getByRole('link', { name: chainD.name, exact: true })).toHaveAttribute(
      'href',
      `/chains/${chainD.id}`,
    );

    await maybeCaptureR3Screenshot(page, 'subscriptions-chains-hover-1440.png');

    // Dismiss via Escape, then verify click toggle and keyboard Enter + Tab navigation to remaining chain links
    await page.keyboard.press('Escape');
    await expect(popover).toBeHidden();
    await expect(chainsTrigger).toHaveAttribute('aria-expanded', 'false');

    await chainsTrigger.click();
    await expect(popover).toBeVisible();
    await expect(chainsTrigger).toHaveAttribute('aria-expanded', 'true');
    await chainsTrigger.click();
    await expect(popover).toBeHidden();

    await chainsTrigger.focus();
    await page.keyboard.press('Enter');
    await expect(popover).toBeVisible();
    await expect(popover).toBeFocused();
    const firstHiddenLink = popover.getByRole('link', { name: chainC.name, exact: true });
    const secondHiddenLink = popover.getByRole('link', { name: chainD.name, exact: true });
    await page.keyboard.press('Tab');
    await expect(firstHiddenLink).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(secondHiddenLink).toBeFocused();

    // Click bound chain link inside popover -> navigates to /chains/:id
    await firstHiddenLink.click();
    await expect(page).toHaveURL(new RegExp(`/chains/${chainC.id}$`));
    await expect(page.getByTestId('chain-canvas-section')).toBeVisible();
    assertNoErrors();
  });

  test('R3.7 Unified centered Dialogs for all create forms vs right-side Drawers for Notifications & Delivery', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    const viewportWidth = 1440;
    await page.setViewportSize({ width: viewportWidth, height: 900 });

    const seeded = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
    await injectSessionCookies(page, api);

    // 1. Add Node -> centered Dialog
    await page.goto('/nodes');
    await page.getByRole('button', { name: 'Add Node', exact: true }).first().click();
    await assertCenteredDialog(page.getByRole('dialog'), viewportWidth, 'Add Node Dialog');
    await maybeCaptureR3Screenshot(page, 'add-node-dialog-1440.png');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    // 2. New User -> centered Dialog
    await page.goto('/users');
    await page.getByRole('button', { name: 'New User', exact: true }).click();
    await assertCenteredDialog(page.getByRole('dialog'), viewportWidth, 'New User Dialog');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    // 3. New Subscription -> centered Dialog
    await page.goto('/subscriptions');
    await page.getByRole('button', { name: 'New Subscription', exact: true }).first().click();
    await assertCenteredDialog(page.getByRole('dialog'), viewportWidth, 'New Subscription Dialog');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    // 4. New Rule -> centered Dialog
    await page.goto('/alerts?tab=rules');
    await page.getByRole('button', { name: 'New Rule', exact: true }).click();
    await assertCenteredDialog(page.getByRole('dialog'), viewportWidth, 'New Rule Dialog');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    // 5. Create Admin -> centered Dialog
    await page.goto('/settings/admins');
    await page.getByRole('button', { name: 'Add Admin', exact: true }).first().click();
    await assertCenteredDialog(page.getByRole('dialog'), viewportWidth, 'Create Admin Dialog');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    // 6. NotificationsCenter -> remains right-side Drawer
    await page.locator('button[aria-controls="notifications-center"]').click();
    await assertRightSideDrawer(
      page.locator('#notifications-center'),
      viewportWidth,
      'NotificationsCenter Drawer',
    );
    await page.keyboard.press('Escape');
    await expect(page.locator('#notifications-center')).toBeHidden();

    // 7. Subscription Delivery & QR -> remains right-side Drawer
    await page.goto('/subscriptions');
    await page
      .locator('tbody tr', { hasText: seeded.subscription.name })
      .getByRole('button', { name: 'Delivery & QR' })
      .click();
    await assertRightSideDrawer(page.getByRole('dialog'), viewportWidth, 'Subscription Delivery Drawer');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();

    assertNoErrors();
  });

  test('R3.10 Chains HOPS listing without ENTRY PORT or :Auto, detail port resolution, EN/RU, mobile, and pill alignment', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'us-xray-01',
      public_domain: 'us-xray-01.example.com',
      public_ipv4: '198.51.100.81',
    });
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'eu-ha-8443',
        public_domain: 'eu-ha-8443.example.com',
        public_ipv4: '198.51.100.82',
        core_config: {
          default_listen_port: 8443,
          sni_routing_mode: 'auto',
          tcpka: true,
        },
      }),
    );

    const chainAutoXray = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      {
        name: 'xray-default-chain',
        label: 'Xray Auto Port',
        egress_mode: 'direct',
        entry_port: 0,
        enabled: false,
      },
    );
    const chainAutoHa = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
      {
        name: 'ha-custom-default-chain',
        label: 'HAProxy Auto Port',
        egress_mode: 'direct',
        entry_port: 0,
        enabled: true,
      },
    );
    const chainCustom = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayNode.id }],
      {
        name: 'xray-explicit-10443',
        label: 'Explicit 10443',
        egress_mode: 'direct',
        entry_port: 10443,
        enabled: true,
      },
    );
    const seedUser = await apiSeed.createUser(api, {
      username: 'r38_ops',
      display_name: 'R38 Ops',
    });
    await apiSeed.createSubscription(api, seedUser.id, {
      name: 'r38-device',
      chain_ids: [chainAutoHa.id],
      status: 'active',
    });

    await injectSessionCookies(page, api);
    await page.goto('/chains');
    await page.evaluate(async () => {
      await document.fonts.ready;
    });

    const table = page.getByRole('table');
    await expect(table).toBeVisible();
    await expect(table.getByRole('columnheader', { name: 'HOPS' })).toBeVisible();
    await expect(table.getByRole('columnheader', { name: 'ENTRY PORT' })).toHaveCount(0);
    await expect(page.locator('main')).not.toContainText(/:Auto\b/i);

    const xrayRow = table.locator('tbody tr', { hasText: chainAutoXray.name });
    await expect(xrayRow).toContainText('1 hop');
    await expect(xrayRow).not.toContainText(':443');

    const haRow = table.locator('tbody tr', { hasText: chainAutoHa.name });
    await expect(haRow).toContainText('2 hops');
    await expect(haRow).not.toContainText(':8443');

    const customRow = table.locator('tbody tr', { hasText: chainCustom.name });
    await expect(customRow).toContainText('1 hop');
    await expect(customRow).not.toContainText(':10443');

    // Verify pill typography, line-height, and vertical centering across /chains and audited routes
    await assertVisiblePillsAligned(page, '/chains', 8);

    // Verify Chain Detail canvas & header resolve HAProxy custom default listen port cleanly without :Auto
    await haRow.click();
    await expect(page).toHaveURL(new RegExp(`/chains/${chainAutoHa.id}$`));
    const entryNode = page.getByTestId('canvas-entry-node');
    await expect(entryNode).toContainText('Clients :8443');
    await expect(entryNode).toContainText('(default)');
    await expect(entryNode).toHaveAttribute('title', /\(8443;/);
    await expect(page.locator('main')).not.toContainText(/:Auto\b/i);
    await assertVisiblePillsAligned(page, `/chains/${chainAutoHa.id}`, 4);

    // Verify explicit entry_port on Chain Detail without default tag
    await page.goto(`/chains/${chainCustom.id}`);
    const customEntryNode = page.getByTestId('canvas-entry-node');
    await expect(customEntryNode).toContainText('Clients :10443');
    await expect(customEntryNode).not.toContainText('(default)');
    await expect(customEntryNode).toHaveAttribute('title', /port 10443/);

    // Verify RU localization on /chains
    await page.goto('/chains');
    await page.getByRole('radio', { name: 'Русский' }).click();
    await expect(page.getByRole('table').getByRole('columnheader', { name: 'ХОПЫ' })).toBeVisible();
    await expect(page.getByRole('table').getByRole('columnheader', { name: 'ПОРТ ВХОДА' })).toHaveCount(0);
    await expect(page.getByRole('table').locator('tbody tr', { hasText: chainAutoXray.name })).toContainText(
      '1 хоп',
    );
    await page.getByRole('radio', { name: 'English' }).click();

    // Verify mobile card layout at 390x844
    await page.setViewportSize({ width: 390, height: 844 });
    const mobileXrayCard = page.getByTestId(`chain-mobile-card-${chainAutoXray.id}`);
    await expect(mobileXrayCard).toBeVisible();
    await expect(mobileXrayCard).toContainText('1 hop');
    await expect(mobileXrayCard).not.toContainText(/:Auto\b|:443/i);
    const hasHorizontalOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    );
    expect(hasHorizontalOverflow).toBe(false);

    // Verify HAProxy node with omitted default_listen_port falls back to :443 (default) on Chain Detail
    await page.setViewportSize({ width: 1440, height: 900 });
    await api.patch<NodeDTO>(`/api/v1/nodes/${haproxyNode.id}`, {
      core_config: { sni_routing_mode: 'auto', tcpka: true },
    });
    await page.goto(`/chains/${chainAutoHa.id}`);
    await expect(page.getByTestId('canvas-entry-node')).toContainText('Clients :443');
    await expect(page.getByTestId('canvas-entry-node')).toContainText('(default)');

    // Verify visible .waygate-pill alignment across other primary routes (Overview, Nodes, Gateways, Users, Subscriptions, Alerts, Settings)
    for (const [routePath, minCount] of [
      ['/nodes', 4],
      ['/gateways', 1],
      ['/users', 2],
      ['/subscriptions', 2],
      ['/alerts', 2],
      ['/settings', 0],
      ['/settings?tab=core', 3],
      ['/', 2],
    ] as const) {
      await page.goto(routePath);
      await assertVisiblePillsAligned(page, routePath, minCount);
    }

    assertNoErrors();
  });

  test('R3.8 Nodes table places FQDN in Endpoints, aligns Core/Agent/Transport grid, and right-aligns Actions across breakpoints', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);

    const fqdnNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-fqdn-01',
      public_domain: 'eu-fqdn-01.example.com',
      public_ipv4: '198.51.100.91',
      public_ipv6: '2001:db8::91',
      client_transport: 'vision',
      transit_transport: 'xhttp',
    });
    const unmasked = await api.get<NodeConfigSnapshotDTO>(
      `/api/v1/nodes/${fqdnNode.id}/config?reveal_secrets=true`,
    );
    await api.put(`/api/v1/nodes/${fqdnNode.id}/config`, {
      config_mode: 'template',
      core_type: 'xray',
      core_config: fqdnNode.core_config,
      config_template: unmasked.rendered_config,
      apply: false,
    });

    const noDomainNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-nodomain-02',
        public_domain: '',
        public_ipv4: '203.0.113.92',
        public_ipv6: '',
      }),
    );

    await waitForNodeMetrics(api, fqdnNode.id);
    await waitForNodeMetrics(api, noDomainNode.id);

    await injectSessionCookies(page, api);
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/nodes');

    const fqdnRow = page.locator('tbody tr', { hasText: fqdnNode.name });
    const noDomainRow = page.locator('tbody tr', { hasText: noDomainNode.name });
    await expect(fqdnRow).toBeVisible();
    await expect(noDomainRow).toBeVisible();

    // 1. No FQDN/IP/mTLS duplication under node name; FQDN lives solely in Endpoints when present
    const fqdnNodeCell = fqdnRow.locator('td').first();
    await expect(fqdnNodeCell).not.toContainText('eu-fqdn-01.example.com');
    await expect(fqdnNodeCell).not.toContainText('198.51.100.91');
    await expect(fqdnNodeCell).not.toContainText(harness.agentAddr);
    await expect(fqdnRow.getByTestId(`node-endpoint-domain-${fqdnNode.id}`)).toHaveText(
      'eu-fqdn-01.example.com',
    );

    const noDomainNodeCell = noDomainRow.locator('td').first();
    await expect(noDomainNodeCell).not.toContainText('203.0.113.92');
    await expect(noDomainNodeCell).not.toContainText(harness.secondaryAgentAddr);
    await expect(noDomainRow.getByTestId(`node-endpoint-domain-${noDomainNode.id}`)).toHaveCount(0);

    // 2. Vertically centered row cells, aligned Core/Agent stacks & compact stacked Transport
    const alignment = await fqdnRow.evaluate((row) => {
      const cells = Array.from(row.querySelectorAll('td'));
      const rowRect = row.getBoundingClientRect();
      const rowCenterY = (rowRect.top + rowRect.bottom) / 2;
      const centerOf = (el: Element | null | undefined) => {
        if (!el) return Number.NaN;
        const r = el.getBoundingClientRect();
        return (r.top + r.bottom) / 2;
      };
      const nodeContent = cells[0]?.firstElementChild;
      const coreStack = cells[1]?.firstElementChild;
      const coreItems = Array.from(coreStack?.children ?? []).map((el) => el.getBoundingClientRect());
      const endpointsStack = cells[2]?.firstElementChild;
      const agentStack = cells[3]?.firstElementChild;
      const agentPrimary = agentStack?.firstElementChild?.getBoundingClientRect();
      const transportStack = cells[4]?.firstElementChild;
      const actionsStack = cells[5]?.firstElementChild;
      const clientRow = cells[4]
        ?.querySelector('[data-testid="node-transport-client"]')
        ?.getBoundingClientRect();
      const transitRow = cells[4]
        ?.querySelector('[data-testid="node-transport-transit"]')
        ?.getBoundingClientRect();
      const overrideTag = cells[4]
        ?.querySelector('[data-testid="node-config-override"]')
        ?.getBoundingClientRect();
      return {
        rowCenterY,
        nodeCenterY: centerOf(nodeContent),
        coreCenterY: centerOf(coreStack),
        endpointsCenterY: centerOf(endpointsStack),
        agentCenterY: centerOf(agentStack),
        transportCenterY: centerOf(transportStack),
        actionsCenterY: centerOf(actionsStack),
        coreTop: coreItems[0]?.top ?? 0,
        corePillLeftDiff:
          coreItems.length === 2 ? Math.abs(coreItems[0]!.left - coreItems[1]!.left) : Number.NaN,
        agentTop: agentPrimary?.top ?? 0,
        clientBottom: clientRow?.bottom ?? 0,
        transitTop: transitRow?.top ?? 0,
        transitBottom: transitRow?.bottom ?? 0,
        overrideTop: overrideTag?.top ?? 0,
      };
    });

    expect(Math.abs(alignment.nodeCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.coreCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.endpointsCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.agentCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.transportCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.actionsCenterY - alignment.rowCenterY)).toBeLessThanOrEqual(2);
    expect(Math.abs(alignment.coreTop - alignment.agentTop)).toBeLessThanOrEqual(2);
    expect(alignment.corePillLeftDiff).toBeLessThanOrEqual(1);
    expect(alignment.transitTop).toBeGreaterThanOrEqual(alignment.clientBottom - 1);
    expect(alignment.overrideTop).toBeGreaterThanOrEqual(alignment.transitBottom - 1);

    // 3. Actions header & row buttons strictly right-aligned at 1440px and narrow 900px desktop
    const assertActionsRightAligned = async () => {
      const metrics = await page.evaluate((nodeId) => {
        const th = document.querySelector('table thead th:last-child') as HTMLElement | null;
        const container = document.querySelector(
          `[data-testid="node-actions-${nodeId}"]`,
        ) as HTMLElement | null;
        const buttons = container ? Array.from(container.querySelectorAll('button')) : [];
        const lastBtn = buttons[buttons.length - 1] as HTMLElement | undefined;
        if (!th || !container || !lastBtn) return null;
        const thStyle = getComputedStyle(th);
        const td = container.closest('td') as HTMLElement | null;
        const tdStyle = td ? getComputedStyle(td) : null;
        const thContentRight =
          th.getBoundingClientRect().right - Number.parseFloat(thStyle.paddingRight || '0');
        const tdContentRight =
          (td?.getBoundingClientRect().right ?? 0) - Number.parseFloat(tdStyle?.paddingRight || '0');
        return {
          thContentRight,
          tdContentRight,
          lastBtnRight: lastBtn.getBoundingClientRect().right,
        };
      }, fqdnNode.id);

      expect(metrics).not.toBeNull();
      expect(Math.abs(metrics!.thContentRight - metrics!.tdContentRight)).toBeLessThanOrEqual(2);
      expect(Math.abs(metrics!.tdContentRight - metrics!.lastBtnRight)).toBeLessThanOrEqual(2);
    };

    await assertActionsRightAligned();

    await page.setViewportSize({ width: 900, height: 800 });
    await assertActionsRightAligned();

    // 4. Mobile 390x844: domain appears in mobile endpoints when set, omitted otherwise, zero overflow
    await page.setViewportSize({ width: 390, height: 844 });
    const fqdnMobileCard = page.getByTestId(`mobile-node-card-${fqdnNode.id}`);
    const noDomainMobileCard = page.getByTestId(`mobile-node-card-${noDomainNode.id}`);
    await expect(fqdnMobileCard).toBeVisible();
    await expect(fqdnMobileCard.getByTestId(`mobile-node-endpoint-domain-${fqdnNode.id}`)).toHaveText(
      'eu-fqdn-01.example.com',
    );
    await expect(
      noDomainMobileCard.getByTestId(`mobile-node-endpoint-domain-${noDomainNode.id}`),
    ).toHaveCount(0);
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow).toBeLessThanOrEqual(0);

    assertNoErrors();
  });
});
